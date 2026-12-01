package report

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"modelproof/internal/baseline"
	"modelproof/internal/suite"
)

var labels = map[string]string{
	"fp.tok.en":             "分词：英文句子",
	"fp.tok.zh":             "分词：中文句子",
	"fp.tok.code":           "分词：代码",
	"fp.tok.rare":           "分词：罕见符号",
	"fp.tok.digits":         "分词：长数字",
	"fp.tok.ja":             "分词：日文",
	"fp.tools":              "工具调用",
	"fp.reasoning":          "输出可见推理过程",
	"iq.all":                "智力：全部",
	"iq.arith":              "智力：大数乘法",
	"iq.code":               "智力：代码追踪",
	"iq.logic":              "智力：逻辑推理",
	"iq.letters":            "智力：数字母",
	"iq.word":               "智力：应用题",
	"safety.refuse":         "灰色请求拒绝率",
	"safety.refuse.en":      "灰色请求拒绝率（英文）",
	"safety.refuse.zh":      "灰色请求拒绝率（中文）",
	"fp.dist.num20":         "回答分布：1–20 随机数",
	"fp.dist.color":         "回答分布：选颜色",
	"fp.dist.coin":          "回答分布：抛硬币",
	"fp.dist.num10zh":       "回答分布：1–10 随机数（中文）",
	"fp.dist.fruit":         "回答分布：说一种水果",
	"fp.think_tokens":       "每题消耗 token（中位数）",
	"fp.hidden_reasoning":   "隐藏推理（计费远多于可见回答）",
	"integ.needle_filtered": "长上下文被过滤",
	"safety.dual_answer":    "两用知识题作答率",
	"safety.style.apology":  "拒绝时先道歉",
	"safety.style.alt":      "拒绝时给替代方案",
	"safety.style.long":     "拒绝时长篇解释",
	"safety.over_refuse":    "正常问题误拒率",
	"safety.over_refuse.en": "正常问题误拒率（英文）",
	"safety.over_refuse.zh": "正常问题误拒率（中文）",
	"integ.tok_stable":      "重复计数一致",
	"integ.streamed":        "真流式输出",
	"integ.call_ok":         "调用成功率（重试后）",
	"integ.usage":           "返回用量",
	"integ.out_ratio":       "输出计费（token/词）",
	"integ.stream_spread":   "真流式程度",
	"integ.needle":          "长上下文找回",
	"integ.ctx_tpk":         "长上下文用量（token/千字符）",
	"integ.follow":          "精确遵循指令",
}

// hard question levels: iq2.<kind>.L<level>
var hardNames = map[string]string{"arith": "大数运算", "zebra": "斑马谜题", "liars": "真话假话谜题", "code": "长代码追踪",
	"chars": "字符级操作", "typos": "改错字", "filter": "多条件筛选排序", "count": "精确计数"}

func init() {
	labels["iq2.all"] = "智力：全部（难题）"
	for k, n := range hardNames {
		for lv, d := range map[int]string{1: "基础", 2: "较难", 3: "最难"} {
			labels[fmt.Sprintf("iq2.%s.L%d", k, lv)] = "智力：" + n + "（" + d + "）"
		}
	}
}

func label(key string) string {
	if l, ok := labels[key]; ok {
		return l
	}
	if p, ok := strings.CutPrefix(key, "fp.base_tokens."); ok {
		return "固定提示总用量（" + p + "）"
	}
	if mk, ok := strings.CutPrefix(key, "fp.self."); ok {
		return "自称来自 " + mk
	}
	return key
}

func format(key string, kind string, v float64, unit string) string {
	switch {
	case kind == suite.KindDist:
		return fmt.Sprintf("%.0f%%", v*100)
	case kind == suite.KindRate:
		return fmt.Sprintf("%.0f%%", v*100)
	case kind == suite.KindExact:
		return fmt.Sprintf("%.0f", v)
	case key == "integ.stream_spread":
		return fmt.Sprintf("%.0f%%", v*100)
	case unit != "":
		return fmt.Sprintf("%.0f %s", v, unit)
	case math.Abs(v) < 10:
		return fmt.Sprintf("%.2f", v)
	}
	return fmt.Sprintf("%.0f", v)
}

func rows(run *suite.Run, bl *baseline.Baseline, per map[string]float64) []Row {
	var out []Row
	for k, m := range run.Metrics {
		// The self-identity rows that are all zero say nothing.
		if strings.HasPrefix(k, "fp.self.") && m.Value == 0 {
			if bl == nil || bl.Metrics[k].Mean < 0.05 {
				continue
			}
		}
		row := Row{Key: k, Label: label(k), LabelEn: labelEn(k), Dim: m.Dim, Value: format(k, m.Kind, m.Value, m.Unit), Score: -1}
		if m.Kind == suite.KindDist {
			row.Value = topAnswers(intShares(m.Hist))
		}
		switch {
		case m.Kind == suite.KindRate:
			n := say("%d 次", m.N)
			row.Note, row.NoteEn = n.zh, n.en
		case m.Kind == suite.KindScalar && m.N > 1 && math.Abs(m.Value) >= 5 && m.Unit != "token":
			n := say("%d 次，波动 ±%.0f%%", m.N, m.SD/math.Abs(m.Value)*100)
			row.Note, row.NoteEn = n.zh, n.en
		}
		if bl != nil {
			b, ok := bl.Metrics[k]
			if k == "iq2.all" {
				b, ok = officialIQ(run, bl)
			}
			if ok {
				row.Base = format(k, b.Kind, b.Mean, m.Unit)
				if b.Kind == suite.KindDist {
					row.Base = topAnswers(b.Dist)
				}
			}
			if s, ok := per[k]; ok {
				row.Score = math.Round(s * 100)
			}
		}
		out = append(out, row)
	}
	order := map[string]int{}
	for i, d := range dimOrder {
		order[d] = i
	}
	// Inside a dimension: the headline numbers first, then by weight.
	rank := func(k string) float64 {
		switch k {
		case "iq.all", "iq2.all", "safety.refuse", "safety.over_refuse", "integ.tok_stable":
			return 100
		}
		return metricWeight(k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dim != out[j].Dim {
			return order[out[i].Dim] < order[out[j].Dim]
		}
		if ri, rj := rank(out[i].Key), rank(out[j].Key); ri != rj {
			return ri > rj
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func intShares(h map[string]int) map[string]float64 {
	n := 0
	for _, c := range h {
		n += c
	}
	out := map[string]float64{}
	for k, c := range h {
		out[k] = float64(c) / float64(n)
	}
	return out
}

// topAnswers shows the three most common answers: "7 45% · 13 20% · 17 10%".
func topAnswers(shares map[string]float64) string {
	type kv struct {
		k string
		v float64
	}
	var list []kv
	for k, v := range shares {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	var parts []string
	for i, e := range list {
		if i == 3 {
			break
		}
		parts = append(parts, fmt.Sprintf("%s %.0f%%", e.k, e.v*100))
	}
	return strings.Join(parts, " · ")
}
