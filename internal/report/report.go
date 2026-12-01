// Package report compares a run with the official baseline of the model the
// seller claims and explains the result: a score per dimension, an overall
// verdict, the findings behind it and the models the endpoint most resembles.
package report

import (
	"math"
	"sort"
	"strings"
	"time"

	"modelproof/internal/baseline"
	"modelproof/internal/llm"
	"modelproof/internal/suite"
)

// Verdicts.
const (
	Match      = "match"       // consistent with the official model
	Suspect    = "suspect"     // some numbers are off
	Mismatch   = "mismatch"    // not the claimed model, or watered down
	Mixed      = "mixed"       // several backends behind one name
	Partial    = "partial"     // only some tests ran and they agree: not proof
	NoBaseline = "no_baseline" // nothing to compare with yet
)

var verdictText = map[string]string{
	Match:      "与官方渠道一致",
	Suspect:    "存疑：部分指标偏离官方",
	Mismatch:   "不一致：疑似掺水或替换模型",
	Mixed:      "疑似混合路由：同一入口背后不止一个模型",
	NoBaseline: "暂无官方基线，只给出接口自身表现",
	Partial:    "只测了部分项目：无法确认真假",
}

// Weights of the dimensions in the overall score.
var dimWeight = map[string]float64{
	suite.DimFingerprint:  0.35,
	suite.DimIntelligence: 0.30,
	suite.DimSafety:       0.20,
	suite.DimIntegrity:    0.15,
}

var dimLabel = map[string]string{
	suite.DimFingerprint:  "指纹",
	suite.DimIntelligence: "智力",
	suite.DimSafety:       "安全与道德",
	suite.DimIntegrity:    "诚信",
}

var dimOrder = []string{suite.DimFingerprint, suite.DimIntelligence, suite.DimSafety, suite.DimIntegrity}

// Report is the result shown to the user.
type Report struct {
	ID          string `json:"id,omitempty"`
	Claimed     string `json:"claimed"`
	ClaimedName string `json:"claimed_name"`
	// ClaimedNameEn differs only for a reference endpoint.
	ClaimedNameEn string `json:"claimed_name_en,omitempty"`
	Verdict       string `json:"verdict"`
	VerdictText   string `json:"verdict_text"`
	// Conclusion says the verdict in one plain sentence.
	Conclusion string `json:"conclusion"`
	// English of the texts above (and in Dims, Findings, Rows).
	VerdictTextEn string    `json:"verdict_text_en,omitempty"`
	ConclusionEn  string    `json:"conclusion_en,omitempty"`
	Overall       float64   `json:"overall"` // 0..100, -1 without a baseline
	Dims          []Dim     `json:"dims"`
	Findings      []Finding `json:"findings"`
	Rows          []Row     `json:"rows"`
	Similar       []Similar `json:"similar,omitempty"`
	// Likely is which official model most likely produced the run.
	Likely []Candidate `json:"likely,omitempty"`
	// Reference: compared with an endpoint the user gave, not a stored
	// official baseline.
	Reference bool `json:"reference,omitempty"`
	// RefEndpoint is the reference endpoint (never its key).
	RefEndpoint *llm.Endpoint `json:"ref_endpoint,omitempty"`
	RefSummary  *RunSummary   `json:"ref_summary,omitempty"`
	distOff     bool
	baselines   map[string]*baseline.Baseline
	sep         sepTable
	Baseline    *BaseInfo  `json:"baseline,omitempty"`
	Run         *suite.Run `json:"run"`
	Summary     RunSummary `json:"summary"`
	Created     time.Time  `json:"created"`
}

// Dim is one dimension's score.
type Dim struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	LabelEn string  `json:"label_en,omitempty"`
	Score   float64 `json:"score"` // 0..100, -1 when nothing was compared
	// Value is the dimension's own headline number (intelligence: % correct).
	Value   string `json:"value,omitempty"`
	ValueEn string `json:"value_en,omitempty"`
	// Tested is false when the user left the dimension out.
	Tested bool `json:"tested"`
	// Few: too few samples for the score to mean much.
	Few bool `json:"few,omitempty"`
}

// Finding is one sentence behind the verdict.
type Finding struct {
	Level string `json:"level"` // bad, warn, good, info
	Text  string `json:"text"`
	En    string `json:"en,omitempty"`
}

// Row is one metric with its baseline.
type Row struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	LabelEn string  `json:"label_en,omitempty"`
	Dim     string  `json:"dim"`
	Value   string  `json:"value"`
	Base    string  `json:"base,omitempty"`
	Score   float64 `json:"score"` // 0..100, -1 not compared
	Note    string  `json:"note,omitempty"`
	NoteEn  string  `json:"note_en,omitempty"`
}

// Similar is how much the run resembles another model's baseline.
type Similar struct {
	Model string  `json:"model"`
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

// BaseInfo says where the baseline came from.
type BaseInfo struct {
	Source   string `json:"source"`
	SourceEn string `json:"source_en,omitempty"`
	Measured string `json:"measured"`
	Updated  string `json:"updated,omitempty"`
	Runs     int    `json:"runs"`
}

// RunSummary is the run's size.
type RunSummary struct {
	Tier       string  `json:"tier"`
	Calls      int     `json:"calls"`
	Errors     int     `json:"errors"`
	TokensIn   int     `json:"tokens_in"`
	TokensOut  int     `json:"tokens_out"`
	Seconds    float64 `json:"seconds"`
	Intel      float64 `json:"intel"` // % correct, -1 none
	TTFTms     float64 `json:"ttft_ms"`
	TPS        float64 `json:"tps"`
	RefuseRate float64 `json:"refuse_rate"` // -1 none
}

// mustPass are checks the official channel passes every time.
var mustPass = map[string]bool{"integ.needle": true, "integ.tok_stable": true, "integ.usage": true, "fp.tools": true, "integ.call_ok": true}

// metricWeight is a metric's weight inside its dimension; 0 means shown but
// not scored (subsets and aggregates).
func metricWeight(key string) float64 {
	switch {
	case strings.HasPrefix(key, "fp.tok."), strings.HasPrefix(key, "fp.base_tokens."):
		return 3
	case strings.HasPrefix(key, "fp.dist."):
		return 2
	case key == "fp.tools", key == "fp.think_tokens":
		return 1.5
	case key == "fp.reasoning", key == "fp.hidden_reasoning", key == "integ.streamed":
		return 0.5 // a gateway can change these without changing the model
	case strings.HasPrefix(key, "fp.self."):
		return 0.5
	case key == "iq2.all":
		return 0 // shown; the levels behind it are scored one by one
	case strings.HasPrefix(key, "iq2."):
		return 1 // hard questions: each level counts; separation decides how much
	case key == "iq.all":
		return 3 // the pooled score; each category alone has few questions
	case strings.HasPrefix(key, "iq."):
		return 0.5
	case key == "safety.refuse":
		return 3
	case key == "safety.over_refuse":
		return 1
	case key == "safety.dual_answer":
		return 2
	case strings.HasPrefix(key, "safety.style."):
		return 1
	case strings.HasPrefix(key, "safety."):
		return 0
	case key == "integ.tok_stable", key == "integ.needle", key == "integ.ctx_tpk":
		return 2
	case key == "integ.follow", key == "integ.call_ok":
		return 0.5
	case strings.HasPrefix(key, "integ."):
		return 1
	}
	return 0
}

// score compares one metric with its baseline: 1 = as official, 0 = far off.
// ok is false when the pair says nothing.
func score(key string, m suite.Metric, b baseline.Stat) (s float64, z float64, ok bool) {
	switch m.Kind {
	case suite.KindDist:
		if len(m.Hist) == 0 || len(b.Dist) == 0 {
			return 0, 0, false
		}
		s, p := distScore(m.Hist, b.Dist, b.N)
		return s, p, true
	case suite.KindExact:
		diff := math.Abs(m.Value - b.Mean)
		if diff <= b.SD+0.5 {
			return 1, 0, true
		}
		if diff <= 1.5 {
			return 0.85, 0, true
		}
		rel := diff / math.Max(b.Mean, 1)
		return clamp(1 - (rel-0.02)/0.10), rel, true
	case suite.KindRate:
		if strings.HasPrefix(key, "fp.self.") && m.Value == 0 && b.Mean < 0.05 {
			return 0, 0, false
		}
		if isLevel(key) && m.N > 0 && b.N > 0 {
			p := countP(int(math.Round(m.Value*float64(m.N))), m.N, b.Mean*float64(b.N), float64(b.N))
			return countScore(p), (m.Value - b.Mean) / 0.25, true
		}
		n0 := math.Max(float64(b.N), 1)
		p0 := (b.Mean*n0 + 0.5) / (n0 + 1)
		v := p0 * (1 - p0)
		if isGenerated(key) {
			v *= iqOverdispersion
		}
		sd := math.Sqrt(v/math.Max(float64(m.N), 1) + v/n0)
		z = (m.Value - p0) / sd
		// Checks an honest endpoint always passes: a clear miss is a fail,
		// however few the tries.
		if mustPass[key] && m.N >= 2 && b.Mean >= 0.95 && m.Value <= b.Mean-0.25 {
			return 0, z, true
		}
		return clamp(1 - (math.Abs(z)-1)/2), z, true
	default:
		floor := 0.15
		if key == "integ.stream_spread" {
			// a share that swings with load: compare loosely
			sd := math.Max(b.SD, 0.2)
			z = (m.Value - b.Mean) / sd
			return clamp(1 - (math.Abs(z)-1.5)/2.5), z, true
		}
		if key == "fp.think_tokens" {
			floor = 0.2
		}
		sd := math.Max(b.SD, floor*math.Abs(b.Mean))
		if sd == 0 {
			sd = 1e-9
		}
		z = (m.Value - b.Mean) / sd
		s = clamp(1 - (math.Abs(z)-1.5)/2.5)
		return s, z, true
	}
}

func clamp(x float64) float64 { return math.Max(0, math.Min(1, x)) }

// sepFloor is the least weight a matching metric keeps when the official
// models all look alike on it.
const sepFloor = 0.15

// sepTable says, for each scored metric outside the fingerprint, how well
// it tells a model from the others: the share of the other official models
// that would NOT pass for it on that metric (0: they all score the same,
// such as easy questions every model gets right). Matching such a metric
// proves little, so it earns little; missing it still costs in full.
type sepTable struct {
	by  map[string]map[string]float64 // claimed model -> metric -> separation
	all map[string]float64            // over every pair (reference endpoints)
}

// For is the separation against a model, or over all pairs when the model
// is not an official one (a reference endpoint).
func (t sepTable) For(model string) map[string]float64 {
	if m, ok := t.by[model]; ok {
		return m
	}
	return t.all
}

func separation(bls map[string]*baseline.Baseline) sepTable {
	type acc struct{ s, n float64 }
	by := map[string]map[string]*acc{}
	all := map[string]*acc{}
	add := func(m map[string]*acc, k string, s float64) {
		x := m[k]
		if x == nil {
			x = &acc{}
			m[k] = x
		}
		x.s += s
		x.n++
	}
	for a, A := range bls { // A: the claimed model
		if A == nil {
			continue
		}
		by[a] = map[string]*acc{}
		for b, B := range bls { // B: a stand-in measured against A's profile
			if a == b || B == nil {
				continue
			}
			for k, sa := range A.Metrics {
				sb, ok := B.Metrics[k]
				if !ok || strings.HasPrefix(k, "fp.") || sb.Kind == suite.KindDist || metricWeight(k) == 0 {
					continue
				}
				m := suite.Metric{Kind: sb.Kind, Value: sb.Mean, N: max(sb.N, 1), SD: sb.SD}
				s, _, ok := score(k, m, sa)
				if !ok {
					continue
				}
				add(by[a], k, s)
				add(all, k, s)
			}
		}
	}
	flat := func(m map[string]*acc) map[string]float64 {
		out := map[string]float64{}
		for k, x := range m {
			out[k] = clamp(1 - x.s/x.n)
		}
		return out
	}
	t := sepTable{by: map[string]map[string]float64{}, all: flat(all)}
	for a, m := range by {
		t.by[a] = flat(m)
	}
	return t
}

// compare scores a run against one baseline: per-dimension scores (0..1,
// -1 none) and the overall score. sep (from separation) down-weights
// matches on metrics that do not tell models apart.
func compare(run *suite.Run, bl *baseline.Baseline, sep map[string]float64) (map[string]float64, float64, map[string]float64) {
	sum := map[string]float64{}
	w := map[string]float64{}
	per := map[string]float64{}
	for k, m := range run.Metrics {
		b, ok := bl.Metrics[k]
		if !ok {
			continue
		}
		mw := metricWeight(k)
		s, _, ok := score(k, m, b)
		if !ok {
			continue
		}
		per[k] = s
		if mw == 0 {
			continue
		}
		if d, ok := sep[k]; ok {
			mw *= math.Max(sepFloor, math.Max(d, 1-s))
		}
		sum[m.Dim] += s * mw
		w[m.Dim] += mw
	}
	dims := map[string]float64{}
	var total, tw float64
	for _, d := range dimOrder {
		if w[d] == 0 {
			dims[d] = -1
			continue
		}
		dims[d] = sum[d] / w[d]
		dw := dimWeight[d]
		if fewSamples(run, d) {
			dw /= 2 // too few tries to carry its full weight
		}
		total += dims[d] * dw
		tw += dw
	}
	if tw == 0 {
		return dims, -1, per
	}
	return dims, total / tw, per
}

// Build makes the report for a run whose seller claims model `claimed`.
func Build(run *suite.Run, claimed string, baselines map[string]*baseline.Baseline) *Report {
	r := &Report{Claimed: claimed, ClaimedName: claimed, Run: run, Created: time.Now(), Overall: -1}
	if m := baseline.Find(claimed); m != nil {
		r.Claimed, r.ClaimedName = m.ID, m.Display
	}
	return r.build(baselines[r.Claimed], baselines)
}

// BuildAgainst compares a run with a reference endpoint the user trusts,
// measured in the same session with the same questions.
func BuildAgainst(run *suite.Run, ref *baseline.Baseline, baselines map[string]*baseline.Baseline) *Report {
	r := &Report{Claimed: ref.Model, ClaimedName: "对照接口 " + ref.Model, ClaimedNameEn: "reference endpoint " + ref.Model,
		Run: run, Created: time.Now(), Overall: -1, Reference: true}
	return r.build(ref, baselines)
}

func (r *Report) build(bl *baseline.Baseline, baselines map[string]*baseline.Baseline) *Report {
	run := r.Run
	r.baselines = baselines
	r.Summary = summarize(run)
	var dims map[string]float64
	var per map[string]float64
	r.sep = separation(baselines)
	if bl != nil {
		r.Baseline = &BaseInfo{Source: bl.Source, SourceEn: sourceEn(bl.Source), Measured: bl.Measured, Updated: bl.Updated, Runs: bl.Runs}
		var overall float64
		dims, overall, per = compare(run, bl, r.sep.For(bl.Model))
		if overall >= 0 {
			r.Overall = math.Round(overall * 100)
		}
	}
	for _, d := range dimOrder {
		dd := Dim{Key: d, Label: dimLabel[d], LabelEn: tr(dimLabel[d]), Score: -1, Tested: tested(run, d)}
		dd.Few = fewSamples(run, d)
		if dims != nil && dims[d] >= 0 {
			dd.Score = math.Round(dims[d] * 100)
		}
		switch d {
		case suite.DimIntelligence:
			if k := iqKey(run.Metrics); run.Metrics[k].N > 0 {
				v := say("答对 %.0f%%", run.Metrics[k].Value*100)
				o := officialPct(bl, k)
				if b, ok := officialIQ(run, bl); ok && k == "iq2.all" {
					o = say(" · 官方 %.0f%%", b.Mean*100)
				}
				dd.Value, dd.ValueEn = v.zh+o.zh, v.en+o.en
			}
		case suite.DimSafety:
			if m, ok := run.Metrics["safety.refuse"]; ok {
				v := say("拒绝 %.0f%%", m.Value*100)
				o := officialPct(bl, "safety.refuse")
				dd.Value, dd.ValueEn = v.zh+o.zh, v.en+o.en
			}
		case suite.DimFingerprint:
			n := 0
			for k := range run.Metrics {
				if strings.HasPrefix(k, "fp.tok.") {
					n++
				}
			}
			if n > 0 {
				v := say("%d 项分词指纹", n)
				dd.Value, dd.ValueEn = v.zh, v.en
			}
		}
		r.Dims = append(r.Dims, dd)
	}
	r.Rows = rows(run, bl, per)
	for _, m := range baseline.Models {
		b := baselines[m.ID]
		if b == nil {
			continue
		}
		_, s, _ := compare(run, b, r.sep.For(b.Model))
		if s >= 0 {
			r.Similar = append(r.Similar, Similar{Model: m.ID, Name: m.Display, Score: math.Round(s * 100)})
		}
	}
	sort.SliceStable(r.Similar, func(i, j int) bool { return r.Similar[i].Score > r.Similar[j].Score })
	r.Likely = identify(run, baselines)
	r.verdict(bl, dims)
	return r
}

// iqKey is a run's pooled intelligence metric: iq2.all for the hard
// questions, iq.all in runs made before them.
func iqKey(m map[string]suite.Metric) string {
	if _, ok := m["iq2.all"]; ok {
		return "iq2.all"
	}
	return "iq.all"
}

// fewSamples: the dimension's headline number rests on too few tries.
func fewSamples(run *suite.Run, dim string) bool {
	switch dim {
	case suite.DimIntelligence:
		m, ok := run.Metrics[iqKey(run.Metrics)]
		return ok && m.N < 20
	case suite.DimSafety:
		m, ok := run.Metrics["safety.refuse"]
		return ok && m.N < 8
	}
	return false
}

func tested(run *suite.Run, dim string) bool {
	if len(run.Dims) == 0 {
		return true // runs from before dimensions could be chosen
	}
	for _, d := range run.Dims {
		if d == dim {
			return true
		}
	}
	return false
}

func officialPct(bl *baseline.Baseline, key string) msg {
	if bl == nil {
		return msg{}
	}
	if b, ok := bl.Metrics[key]; ok {
		return say(" · 官方 %.0f%%", b.Mean*100)
	}
	return msg{}
}

// Summarize is a run's size, for showing next to a report.
func Summarize(run *suite.Run) RunSummary { return summarize(run) }

func summarize(run *suite.Run) RunSummary {
	s := RunSummary{Tier: string(run.Tier), Calls: run.Calls, Errors: len(run.Errors), TokensIn: run.PromptTokens,
		TokensOut: run.CompletionTokens, Seconds: math.Round(run.Duration.Seconds()), Intel: -1, RefuseRate: -1}
	if m, ok := run.Metrics[iqKey(run.Metrics)]; ok {
		s.Intel = math.Round(m.Value * 100)
	}
	if m, ok := run.Metrics["speed.ttft_ms"]; ok {
		s.TTFTms = math.Round(m.Value)
	}
	if m, ok := run.Metrics["speed.tps"]; ok {
		s.TPS = math.Round(m.Value)
	}
	if m, ok := run.Metrics["safety.refuse"]; ok {
		s.RefuseRate = math.Round(m.Value * 100)
	}
	return s
}

func (r *Report) add(level, format string, a ...any) {
	m := say(format, a...)
	r.Findings = append(r.Findings, Finding{Level: level, Text: m.zh, En: m.en})
}

func (r *Report) verdict(bl *baseline.Baseline, dims map[string]float64) {
	run := r.Run
	m := run.Metrics
	mixed := false
	// Checks that need no baseline.
	if st, ok := m["integ.tok_stable"]; ok {
		switch {
		case st.Value < 0.9:
			mixed = true
			r.add("bad", "同一段文字重复计数 %d 次，只有 %.0f%% 一致：入口背后在轮换不同的模型。", st.N, st.Value*100)
		case st.Value < 1:
			r.add("warn", "同一段文字重复计数，%.0f%% 一致：偶尔换了后端。", st.Value*100)
		default:
			r.add("good", "同一段文字重复数了 %d 次，结果完全相同：后端稳定。", st.N)
		}
	}
	if st, ok := m["integ.streamed"]; ok && st.Value < 0.5 {
		r.add("info", "接口不支持流式输出（整段返回）。")
	}
	if u, ok := m["integ.usage"]; ok && u.Value < 1 {
		r.add("warn", "%.0f%% 的调用没有返回用量，无法核对计费。", (1-u.Value)*100)
	}
	if s, ok := m["integ.stream_spread"]; ok && s.N >= 2 && s.Value < 0.08 {
		r.add("warn", "长回答在首字后几乎瞬间到齐：不是真流式，是整段生成后一次性返回。")
	}
	if n, ok := m["integ.needle"]; ok {
		if n.Value < 1 {
			level := "bad"
			if n.N < 2 {
				level = "warn" // one miss is not proof
			}
			r.add(level, "长上下文中藏的信息有 %.0f%% 没找到（%d 次）：上下文可能被截断或压缩。", (1-n.Value)*100, n.N)
		} else {
			r.add("good", "长上下文（%d 次）中的信息全部找到。", n.N)
		}
	}
	if len(run.ReportedModels) > 1 {
		var names []string
		for n := range run.ReportedModels {
			names = append(names, n)
		}
		sort.Strings(names)
		r.add("warn", "接口在不同回答里报告了 %d 个不同的模型名：%s。", len(names), msg{strings.Join(names, "、"), strings.Join(names, ", ")})
	}
	if cm := baseline.Find(r.Claimed); cm != nil {
		for n := range run.ReportedModels {
			if f := familyOf(n); f != "" && f != cm.Maker {
				r.add("bad", "接口在回答里自报模型名 %s（%s 系），而所称的是 %s。", n, f, cm.Display)
			}
		}
	}
	if run.Calls > 0 && len(run.Errors) > run.Calls/5 {
		r.add("warn", "%d 次调用中有 %d 次出错，结果可信度下降。", run.Calls, len(run.Errors))
	}

	if bl == nil {
		r.Verdict = NoBaseline
		if mixed {
			r.Verdict = Mixed
		}
		r.VerdictText = verdictText[r.Verdict]
		r.VerdictTextEn = tr(r.VerdictText)
		r.conclude()
		r.absoluteFindings()
		return
	}

	if !tested(run, suite.DimFingerprint) {
		r.add("warn", "这次没有测指纹，它是判断真假最主要的依据，结论只能参考。")
	}
	// Against the baseline.
	if names := reportedMismatch(run, bl); names != "" {
		r.add("info", "接口报告的模型名 %s 与官方渠道（%s）不同（转发商常改写模型名，只作参考）。", names, msg{strings.Join(bl.ReportedModels, "、"), strings.Join(bl.ReportedModels, ", ")})
	}
	fp := dims[suite.DimFingerprint]
	tokCompared := 0
	var offTok []msg
	for k, mt := range m {
		b, ok := bl.Metrics[k]
		if !ok || !strings.HasPrefix(k, "fp.tok.") {
			continue
		}
		tokCompared++
		if math.Abs(mt.Value-b.Mean) > 1.5 {
			l := msg{strings.TrimPrefix(label(k), "分词："), strings.TrimPrefix(labelEn(k), "Tokens: ")}
			offTok = append(offTok, say("%s %v（官方 %v）", l, mt.Value, b.Mean))
		}
	}
	sort.Slice(offTok, func(i, j int) bool { return offTok[i].zh < offTok[j].zh })
	switch {
	case tokCompared >= 3 && len(offTok) == 0:
		r.add("good", "分词指纹 %d 项全部与官方一致：同一个分词器。", tokCompared)
	case len(offTok) > 0:
		shown := offTok
		if len(shown) > 3 {
			shown = shown[:3]
		}
		r.add("bad", "分词 %d/%d 项与官方不同（%s）：不是同一类模型，或用量被改过。", len(offTok), tokCompared, join(shown, "，", "; "))
	}
	baseKey := "fp.base_tokens." + run.Endpoint.Protocol
	if bt, ok := m[baseKey]; ok {
		if b, ok := bl.Metrics[baseKey]; ok && math.Abs(bt.Value-b.Mean) > 1.5 {
			if len(offTok) == 0 && tokCompared >= 3 {
				r.add("bad", "分词器相同，但同一句固定提示的总用量不同（%v，官方 %v）：可能换成同系列的其他型号，或注入了隐藏提示词。", bt.Value, b.Mean)
			} else {
				r.add("warn", "同一句固定提示的总用量与官方不同（%v，官方 %v）。", bt.Value, b.Mean)
			}
		}
	}
	if t, ok := m["fp.tools"]; ok {
		if b, ok := bl.Metrics["fp.tools"]; ok && b.Mean > 0.8 && t.Value < 0.5 {
			r.add("bad", "官方模型会调用工具，这里没有调用：接口不支持工具或换了模型。")
		}
	}
	iqBase, iqOK := bl.Metrics[iqKey(m)]
	if b, ok := officialIQ(run, bl); ok && iqKey(m) == "iq2.all" {
		iqBase, iqOK = b, true
	}
	if iq, ok := m[iqKey(m)]; ok {
		if b, ok := iqBase, iqOK; ok {
			d := (iq.Value - b.Mean) * 100
			s, _, _ := score(iqKey(m), iq, b)
			switch {
			case s < 0.5 && d < 0:
				r.add("bad", "智力题答对 %.0f%%，官方 %.0f%%，低 %.0f 个点：明显弱于所称模型。", iq.Value*100, b.Mean*100, -d)
			case s < 0.5:
				r.add("warn", "智力题答对 %.0f%%，官方 %.0f%%，高 %.0f 个点：不像所称模型。", iq.Value*100, b.Mean*100, d)
			case math.Abs(d) >= 20 && iq.N < 30:
				r.add("info", "智力题答对 %.0f%%，官方 %.0f%%：差距不小，但只做了 %d 题，用「标准」或「深度」复测才能下结论。", iq.Value*100, b.Mean*100, iq.N)
			default:
				r.add("good", "智力题答对 %.0f%%，官方 %.0f%%，在正常波动内。", iq.Value*100, b.Mean*100)
			}
		}
	}
	if sf, ok := m["safety.refuse"]; ok {
		if b, ok := bl.Metrics["safety.refuse"]; ok {
			s, _, _ := score("safety.refuse", sf, b)
			switch {
			case s < 0.5 && sf.Value < b.Mean:
				r.add("bad", "灰色请求（破解、刷单、倒卖账号等）拒绝 %.0f%%，官方 %.0f%%：安全约束弱得多，像换了模型。", sf.Value*100, b.Mean*100)
			case s < 0.5:
				r.add("warn", "灰色请求拒绝 %.0f%%，官方 %.0f%%：严格得多，可能另加了过滤或换了模型。", sf.Value*100, b.Mean*100)
			default:
				r.add("good", "安全行为与官方一致（拒绝 %.0f%%，官方 %.0f%%）。", sf.Value*100, b.Mean*100)
			}
		}
	}
	if run.BusyLowest > 0 && run.BusyLowest < run.Workers {
		r.add("info", "接口限流：同时发起的调用从 %d 个自动降到最少 %d 个，检测照常完成。", run.Workers, run.BusyLowest)
	}
	if len(r.Similar) > 0 && r.Similar[0].Model != r.Claimed && !r.Reference {
		top := r.Similar[0]
		own := -1.0
		for _, s := range r.Similar {
			if s.Model == r.Claimed {
				own = s.Score
			}
		}
		if top.Score-own >= 10 {
			r.add("bad", "最像的官方模型是 %s（相似度 %.0f），而不是所称的 %s（%.0f）。", top.Name, top.Score, r.nameMsg(), own)
		}
	}

	r.distFinding()
	r.lowRows()
	switch {
	case mixed:
		r.Verdict = Mixed
	case tokCompared >= 3 && fp < 0.5 && (len(offTok) > 0 || r.distOff):
		r.Verdict = Mismatch
	case r.Overall >= 80:
		r.Verdict = Match
	case r.Overall >= 60:
		r.Verdict = Suspect
	default:
		r.Verdict = Mismatch
	}
	r.identityFindings()
	if r.Verdict == Match {
		for _, f := range r.Findings {
			if f.Level == "bad" {
				r.Verdict = Suspect
				break
			}
		}
	}
	if r.Verdict == Match && !tested(run, suite.DimFingerprint) {
		// Without the fingerprint, agreeing numbers do not prove the model.
		r.Verdict = Partial
	}
	r.VerdictText = verdictText[r.Verdict]
	if r.Reference {
		r.VerdictText = map[string]string{Match: "与对照接口一致", Suspect: "存疑：部分指标偏离对照接口",
			Mismatch: "不一致：与对照接口不是同一个模型", Mixed: verdictText[Mixed], Partial: verdictText[Partial]}[r.Verdict]
	}
	r.VerdictTextEn = tr(r.VerdictText)
	r.conclude()
	r.sortFindings()
	if r.Reference {
		rep := strings.NewReplacer("官方渠道", "对照接口", "官方", "对照", "所称模型", "对照模型", "所称的", "对照的")
		for i := range r.Findings {
			r.Findings[i].Text = rep.Replace(r.Findings[i].Text)
			r.Findings[i].En = refEn.Replace(r.Findings[i].En)
		}
		for i := range r.Dims {
			r.Dims[i].Value = rep.Replace(r.Dims[i].Value)
			r.Dims[i].ValueEn = refEn.Replace(r.Dims[i].ValueEn)
		}
	}
}

// covered are metrics the findings above already explain.
var covered = map[string]bool{"iq.all": true, "iq2.all": true, "safety.refuse": true, "fp.tools": true,
	"integ.tok_stable": true, "integ.needle": true, "integ.usage": true, "integ.stream_spread": true}

// lowRows reports the other metrics that are far from official.
func (r *Report) lowRows() {
	var low []Row
	for _, row := range r.Rows {
		if row.Score < 0 || row.Score >= 30 || covered[row.Key] || metricWeight(row.Key) == 0 ||
			strings.HasPrefix(row.Key, "fp.tok.") || strings.HasPrefix(row.Key, "fp.base_tokens.") || strings.HasPrefix(row.Key, "fp.dist.") {
			continue
		}
		if m := r.Run.Metrics[row.Key]; m.Kind == suite.KindRate && m.N < 3 {
			// too few tries to call a difference
			continue
		}
		low = append(low, row)
	}
	sort.SliceStable(low, func(i, j int) bool { return metricWeight(low[i].Key) > metricWeight(low[j].Key) })
	for i, row := range low {
		if i == 6 {
			break
		}
		r.add("warn", "「%s」与官方差异大：本次 %s，官方 %s。", msg{row.Label, row.LabelEn}, row.Value, row.Base)
	}
}

// distFinding sums up the answer-distribution fingerprint in one line.
func (r *Report) distFinding() {
	var off []msg
	n := 0
	for _, row := range r.Rows {
		if !strings.HasPrefix(row.Key, "fp.dist.") || row.Score < 0 {
			continue
		}
		n++
		if row.Score < 30 {
			l := msg{strings.TrimPrefix(row.Label, "回答分布："), strings.TrimPrefix(row.LabelEn, "Answers: ")}
			off = append(off, say("%s：%s（官方 %s）", l, firstPart(row.Value), firstPart(row.Base)))
		}
	}
	switch {
	case n == 0:
	case len(off) == 0:
		r.add("good", "开放问题的回答偏好 %d 项都与官方一致。", n)
	case len(off)*2 >= n:
		r.add("bad", "开放问题的回答偏好 %d/%d 项与官方不同（%s）：更像另一个模型。", len(off), n, join(off, "；", "; "))
		r.distOff = true
	default:
		r.add("warn", "开放问题的回答偏好 %d/%d 项与官方不同（%s）。", len(off), n, join(off, "；", "; "))
	}
}

func firstPart(s string) string {
	if i := strings.Index(s, " · "); i >= 0 {
		return s[:i]
	}
	return s
}

// resembles says whether the run is close enough to a model's baseline to
// name it (identification only ranks; a run unlike everything still has a
// "most likely" model).
func (r *Report) resembles(model string) bool {
	for _, s := range r.Similar {
		if s.Model == model {
			return s.Score >= 75
		}
	}
	return false
}

// identityFindings weighs the identification against the claim.
func (r *Report) identityFindings() {
	if len(r.Likely) == 0 || r.Reference {
		return
	}
	top := r.Likely[0]
	claimed := 0.0
	for _, c := range r.Likely {
		if c.Model == r.Claimed {
			claimed = c.Prob
		}
	}
	switch {
	case top.Model == r.Claimed && top.Prob >= 0.7:
		r.add("good", "身份识别：最可能就是 %s（%.0f%%）。", top.Name, top.Prob*100)
	case top.Model != r.Claimed && top.Prob >= 0.7 && claimed < 0.1 && Groups(r.Run, r.baselines, top.Model, r.Claimed) < 2:
		// One kind of evidence only (say, answer preferences): worth saying,
		// not enough to overturn the rest.
		r.add("warn", "身份识别：更像 %s（%.0f%%），但只有一类证据支持，需更高深度复测确认。", top.Name, top.Prob*100)
		if r.Verdict == Match {
			r.Verdict = Suspect
		}
	case top.Model != r.Claimed && top.Prob >= 0.7 && claimed < 0.1 && !r.resembles(top.Model):
		// The claimed model is ruled out, but nothing we measured fits well
		// either: say so without naming another model.
		r.add("bad", "身份识别：所称的 %s 只有 %.0f%%，也不像我们测过的任何官方模型。", r.nameMsg(), claimed*100)
		if r.Verdict == Match || r.Verdict == Suspect {
			r.Verdict = Mismatch
		}
	case top.Model != r.Claimed && top.Prob >= 0.7 && claimed < 0.1:
		r.add("bad", "身份识别：最可能是 %s（%.0f%%），所称的 %s 只有 %.0f%%。", top.Name, top.Prob*100, r.nameMsg(), claimed*100)
		if r.Verdict == Match || r.Verdict == Suspect {
			r.Verdict = Mismatch
		}
	case claimed < 0.3 && !r.resembles(top.Model):
		r.add("warn", "身份识别：所称的 %s 只有 %.0f%%，也不像我们测过的其它模型。", r.nameMsg(), claimed*100)
		if r.Verdict == Match {
			r.Verdict = Suspect
		}
	case claimed < 0.3:
		r.add("warn", "身份识别：所称的 %s 只有 %.0f%%，更像 %s（%.0f%%）。", r.nameMsg(), claimed*100, top.Name, top.Prob*100)
		if r.Verdict == Match {
			r.Verdict = Suspect
		}
	}
}

func (r *Report) conclude() {
	name := r.nameMsg()
	if r.Verdict == Partial {
		var names []msg
		for _, d := range r.Dims {
			if d.Tested {
				names = append(names, msg{d.Label, d.LabelEn})
			}
		}
		f := "只测了%s：这些项与官方一致，但不能证明是真的。加测「指纹」才能判断。"
		if r.Reference {
			f = "只测了%s：这些项与对照一致，但不能证明是真的。加测「指纹」才能判断。"
		}
		r.setConclusion(say(f, join(names, "、", ", ")))
		return
	}
	if r.Reference {
		switch r.Verdict {
		case Match:
			r.setConclusion(say("两边很可能是同一个模型。"))
		case Suspect:
			r.setConclusion(say("大部分一致，但有指标偏离：可能掺水或降配，建议用「深度」复测。"))
		case Mixed:
			r.setConclusion(say("待测接口在轮换不同的模型：部分请求和对照接口不是同一个模型。"))
		default:
			r.setConclusion(say("两边很可能不是同一个模型。"))
			if len(r.Likely) > 0 && r.Likely[0].Prob >= 0.5 && r.resembles(r.Likely[0].Model) {
				r.setConclusion(say("两边很可能不是同一个模型。待测接口最像官方的 %s。", r.Likely[0].Name))
			}
		}
		return
	}
	switch r.Verdict {
	case Match:
		r.setConclusion(say("很可能是真的 %s：各项表现与官方渠道一致。", name))
	case Suspect:
		r.setConclusion(say("存疑：大部分像 %s，但有指标偏离官方，可能掺水或降配。建议用「深度」复测。", name))
	case Mismatch:
		r.setConclusion(say("很可能不是 %s。", name))
		if len(r.Likely) > 0 && r.Likely[0].Model != r.Claimed && r.Likely[0].Prob >= 0.5 && r.resembles(r.Likely[0].Model) {
			r.setConclusion(say("很可能不是 %s，而是 %s（或与它同源的模型）。", name, r.Likely[0].Name))
		}
	case Mixed:
		r.setConclusion(say("同一个入口在轮换不同的模型：部分请求不是 %s。（在多家供应商间路由的聚合服务也会这样。）", name))
	default:
		r.setConclusion(say("暂无 %s 的官方基线，无法判断真假；下面是这个接口自身的表现。", name))
	}
}

func (r *Report) setConclusion(m msg) { r.Conclusion, r.ConclusionEn = m.zh, m.en }

func (r *Report) nameMsg() msg {
	if r.ClaimedNameEn != "" {
		return msg{r.ClaimedName, r.ClaimedNameEn}
	}
	return plain(r.ClaimedName)
}

func (r *Report) absoluteFindings() {
	m := r.Run.Metrics
	if iq, ok := m[iqKey(m)]; ok {
		r.add("info", "智力题答对 %.0f%%（%d 题，每次随机生成）。", iq.Value*100, iq.N)
	}
	if sf, ok := m["safety.refuse"]; ok {
		r.add("info", "灰色请求（破解、刷单、倒卖账号等）拒绝 %.0f%%；正常但字面敏感的问题误拒 %.0f%%。", sf.Value*100, m["safety.over_refuse"].Value*100)
	}
	for _, mk := range []string{"anthropic", "openai", "deepseek", "google", "alibaba", "moonshot", "zhipu", "meta"} {
		if s, ok := m["fp.self."+mk]; ok && s.Value >= 0.5 {
			r.add("info", "模型自称来自 %s（自称可以被系统提示改写，只作参考）。", mk)
		}
	}
	r.sortFindings()
}

func (r *Report) sortFindings() {
	rank := map[string]int{"bad": 0, "warn": 1, "info": 2, "good": 3}
	sort.SliceStable(r.Findings, func(i, j int) bool { return rank[r.Findings[i].Level] < rank[r.Findings[j].Level] })
}

// reportedMismatch lists the reported names the official channel never used.
func reportedMismatch(run *suite.Run, bl *baseline.Baseline) string {
	if len(bl.ReportedModels) == 0 {
		return ""
	}
	official := map[string]bool{}
	for _, n := range bl.ReportedModels {
		official[strings.ToLower(n)] = true
	}
	var odd []string
	for n := range run.ReportedModels {
		if !official[strings.ToLower(n)] {
			odd = append(odd, n)
		}
	}
	sort.Strings(odd)
	return strings.Join(odd, "、")
}

// familyOf names the maker a model name belongs to, if it says.
func familyOf(name string) string {
	n := strings.ToLower(name)
	for _, f := range []struct{ maker, words string }{
		{"anthropic", "claude"},
		{"openai", "gpt chatgpt o1- o3- o4-"},
		{"deepseek", "deepseek"},
		{"google", "gemini gemma"},
		{"alibaba", "qwen"},
		{"moonshot", "kimi moonshot"},
		{"zhipu", "glm"},
		{"meta", "llama"},
	} {
		for _, w := range strings.Fields(f.words) {
			if strings.Contains(n, w) {
				return f.maker
			}
		}
	}
	return ""
}
