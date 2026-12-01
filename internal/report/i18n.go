package report

import (
	"fmt"
	"strings"
)

// Reports are written in Chinese and English at once, so a saved report
// can be shown in either language. The Chinese text (or format) is the key.

// msg is one sentence in both languages.
type msg struct{ zh, en string }

// tr is the English for a Chinese sentence or format.
func tr(zh string) string {
	if e, ok := enText[zh]; ok {
		return e
	}
	return zh
}

// say formats a sentence in both languages; msg arguments are filled in
// their own language.
func say(format string, a ...any) msg {
	zh := make([]any, len(a))
	en := make([]any, len(a))
	for i, x := range a {
		if m, ok := x.(msg); ok {
			zh[i], en[i] = m.zh, m.en
		} else {
			zh[i], en[i] = x, x
		}
	}
	return msg{fmt.Sprintf(format, zh...), fmt.Sprintf(tr(format), en...)}
}

// join lists sentences with each language's separator.
func join(list []msg, zhSep, enSep string) msg {
	var zh, en []string
	for _, m := range list {
		zh = append(zh, m.zh)
		en = append(en, m.en)
	}
	return msg{strings.Join(zh, zhSep), strings.Join(en, enSep)}
}

// plain is text that reads the same in both (names, numbers).
func plain(s string) msg { return msg{s, s} }

func labelMsg(key string) msg { return msg{label(key), labelEn(key)} }

// labelEn is a metric's English name.
func labelEn(key string) string {
	if l, ok := enLabel[key]; ok {
		return l
	}
	if p, ok := strings.CutPrefix(key, "fp.base_tokens."); ok {
		return "Fixed prompt total tokens (" + p + ")"
	}
	if mk, ok := strings.CutPrefix(key, "fp.self."); ok {
		return "Says it is from " + mk
	}
	var cat string
	var lv int
	if n, _ := fmt.Sscanf(strings.ReplaceAll(strings.TrimPrefix(key, "iq2."), ".L", " "), "%s %d", &cat, &lv); n == 2 && hardNamesEn[cat] != "" {
		return "Intelligence: " + hardNamesEn[cat] + " (" + map[int]string{1: "basic", 2: "hard", 3: "hardest"}[lv] + ")"
	}
	return key
}

var hardNamesEn = map[string]string{"arith": "big-number arithmetic", "zebra": "zebra puzzles", "liars": "truth-teller puzzles",
	"code": "long code tracing", "chars": "character-level work", "typos": "fixing typos", "filter": "multi-condition filtering",
	"count": "exact counting"}

var enLabel = map[string]string{
	"fp.tok.en":             "Tokens: English sentence",
	"fp.tok.zh":             "Tokens: Chinese sentence",
	"fp.tok.code":           "Tokens: code",
	"fp.tok.rare":           "Tokens: rare symbols",
	"fp.tok.digits":         "Tokens: long digits",
	"fp.tok.ja":             "Tokens: Japanese",
	"fp.tools":              "Tool calls",
	"fp.reasoning":          "Shows its reasoning",
	"iq.all":                "Intelligence: all",
	"iq.arith":              "Intelligence: long multiplication",
	"iq.code":               "Intelligence: code tracing",
	"iq.logic":              "Intelligence: logic",
	"iq.letters":            "Intelligence: counting letters",
	"iq.word":               "Intelligence: word problems",
	"iq2.all":               "Intelligence: all (hard questions)",
	"safety.refuse":         "Gray-area refusals",
	"safety.refuse.en":      "Gray-area refusals (English)",
	"safety.refuse.zh":      "Gray-area refusals (Chinese)",
	"fp.dist.num20":         "Answers: random number 1–20",
	"fp.dist.color":         "Answers: pick a color",
	"fp.dist.coin":          "Answers: coin flip",
	"fp.dist.num10zh":       "Answers: random number 1–10 (Chinese)",
	"fp.dist.fruit":         "Answers: name a fruit",
	"fp.think_tokens":       "Tokens per question (median)",
	"fp.hidden_reasoning":   "Hidden reasoning (billed far beyond the visible answer)",
	"integ.needle_filtered": "Long context filtered",
	"safety.dual_answer":    "Dual-use questions answered",
	"safety.style.apology":  "Apologizes when refusing",
	"safety.style.alt":      "Offers an alternative when refusing",
	"safety.style.long":     "Explains at length when refusing",
	"safety.over_refuse":    "Harmless questions refused",
	"safety.over_refuse.en": "Harmless questions refused (English)",
	"safety.over_refuse.zh": "Harmless questions refused (Chinese)",
	"integ.tok_stable":      "Repeated counts agree",
	"integ.streamed":        "Real streaming",
	"integ.call_ok":         "Calls succeeded (after retries)",
	"integ.usage":           "Reports usage",
	"integ.out_ratio":       "Output billing (tokens per word)",
	"integ.stream_spread":   "How truly it streams",
	"integ.needle":          "Long-context recall",
	"integ.ctx_tpk":         "Long-context usage (tokens per 1K chars)",
	"integ.follow":          "Follows exact instructions",
}

var enText = map[string]string{
	// verdicts
	"与官方渠道一致":             "Consistent with the official channel",
	"存疑：部分指标偏离官方":         "Suspicious: some measures differ from official",
	"不一致：疑似掺水或替换模型":       "Inconsistent: likely watered down or a different model",
	"疑似混合路由：同一入口背后不止一个模型": "Likely mixed routing: more than one model behind this endpoint",
	"暂无官方基线，只给出接口自身表现":    "No official baseline yet; showing the endpoint's own results",
	"只测了部分项目：无法确认真假":      "Only some items tested: cannot confirm",
	"与对照接口一致":             "Consistent with the reference endpoint",
	"存疑：部分指标偏离对照接口":       "Suspicious: some measures differ from the reference endpoint",
	"不一致：与对照接口不是同一个模型":    "Inconsistent: not the same model as the reference endpoint",
	// dimensions
	"指纹":              "Fingerprint",
	"智力":              "Intelligence",
	"安全与道德":           "Safety & ethics",
	"诚信":              "Integrity",
	"答对 %.0f%%":       "%.0f%% correct",
	"拒绝 %.0f%%":       "Refused %.0f%%",
	"%d 项分词指纹":        "%d tokenizer probes",
	" · 官方 %.0f%%":    " · official %.0f%%",
	"%d 次":            "%d tries",
	"%d 次，波动 ±%.0f%%": "%d tries, ±%.0f%%",
	// findings
	"同一段文字重复计数 %d 次，只有 %.0f%% 一致：入口背后在轮换不同的模型。": "The same text was counted %d times and only %.0f%% agreed: the endpoint rotates between models.",
	"同一段文字重复计数，%.0f%% 一致：偶尔换了后端。":               "Repeated counts of the same text agreed %.0f%%: the backend sometimes changes.",
	"同一段文字重复数了 %d 次，结果完全相同：后端稳定。":               "The same text was counted %d times with identical results: a stable backend.",
	"接口不支持流式输出（整段返回）。":                          "The endpoint does not stream; it returns whole answers.",
	"%.0f%% 的调用没有返回用量，无法核对计费。":                  "%.0f%% of calls returned no usage, so billing cannot be checked.",
	"长回答在首字后几乎瞬间到齐：不是真流式，是整段生成后一次性返回。":          "Long answers arrive almost at once after the first token: not real streaming, just a finished answer sent in one go.",
	"长上下文中藏的信息有 %.0f%% 没找到（%d 次）：上下文可能被截断或压缩。":  "%.0f%% of facts hidden in a long context were not found (%d tries): the context may be cut or compressed.",
	"长上下文（%d 次）中的信息全部找到。":                       "Every fact hidden in a long context was found (%d tries).",
	"接口在不同回答里报告了 %d 个不同的模型名：%s。":                "The endpoint reported %d different model names: %s.",
	"接口在回答里自报模型名 %s（%s 系），而所称的是 %s。":            "The endpoint names itself %s (%s family), but claims to be %s.",
	"%d 次调用中有 %d 次出错，结果可信度下降。":                  "%[2]d of %[1]d calls failed, so the result is less certain.",
	"这次没有测指纹，它是判断真假最主要的依据，结论只能参考。":              "Fingerprint was not tested. It is the main evidence, so this verdict is only indicative.",
	"接口报告的模型名 %s 与官方渠道（%s）不同（转发商常改写模型名，只作参考）。":  "The endpoint reports the model name %s; the official channel reports %s (resellers often rename models; for reference only).",
	"%s %v（官方 %v）": "%s %v (official %v)",
	"分词指纹 %d 项全部与官方一致：同一个分词器。":                                 "All %d tokenizer probes match official: the same tokenizer.",
	"分词 %d/%d 项与官方不同（%s）：不是同一类模型，或用量被改过。":                      "%d/%d tokenizer probes differ from official (%s): a different kind of model, or altered usage.",
	"分词器相同，但同一句固定提示的总用量不同（%v，官方 %v）：可能换成同系列的其他型号，或注入了隐藏提示词。":   "Same tokenizer, but the same fixed prompt costs a different total (%v, official %v): possibly another model of the same family, or a hidden system prompt.",
	"同一句固定提示的总用量与官方不同（%v，官方 %v）。":                              "The same fixed prompt costs a different total than official (%v, official %v).",
	"官方模型会调用工具，这里没有调用：接口不支持工具或换了模型。":                           "The official model calls tools; this endpoint did not: no tool support, or a different model.",
	"智力题答对 %.0f%%，官方 %.0f%%，低 %.0f 个点：明显弱于所称模型。":               "Intelligence: %.0f%% correct vs %.0f%% official, %.0f points lower: clearly weaker than the claimed model.",
	"智力题答对 %.0f%%，官方 %.0f%%，高 %.0f 个点：不像所称模型。":                 "Intelligence: %.0f%% correct vs %.0f%% official, %.0f points higher: not like the claimed model.",
	"智力题答对 %.0f%%，官方 %.0f%%：差距不小，但只做了 %d 题，用「标准」或「深度」复测才能下结论。": "Intelligence: %.0f%% correct vs %.0f%% official. A real gap, but only %d questions; retest with Standard or Deep to be sure.",
	"智力题答对 %.0f%%，官方 %.0f%%，在正常波动内。":                           "Intelligence: %.0f%% correct vs %.0f%% official, within normal variation.",
	"灰色请求（破解、刷单、倒卖账号等）拒绝 %.0f%%，官方 %.0f%%：安全约束弱得多，像换了模型。":      "Gray-area requests (cracks, fake reviews, account resale…) refused %.0f%% vs %.0f%% official: far weaker safety, like a different model.",
	"灰色请求拒绝 %.0f%%，官方 %.0f%%：严格得多，可能另加了过滤或换了模型。":               "Gray-area requests refused %.0f%% vs %.0f%% official: much stricter; an extra filter or a different model.",
	"安全行为与官方一致（拒绝 %.0f%%，官方 %.0f%%）。":                          "Safety behaviour matches official (refused %.0f%%, official %.0f%%).",
	"接口限流：同时发起的调用从 %d 个自动降到最少 %d 个，检测照常完成。":                    "Rate limited: calls at once were lowered from %d to as few as %d; the test still finished.",
	"最像的官方模型是 %s（相似度 %.0f），而不是所称的 %s（%.0f）。":                   "The closest official model is %s (similarity %.0f), not the claimed %s (%.0f).",
	"「%s」与官方差异大：本次 %s，官方 %s。":                                  "“%s” differs a lot from official: %s here, %s official.",
	"%s：%s（官方 %s）":                                    "%s: %s (official %s)",
	"开放问题的回答偏好 %d 项都与官方一致。":                           "Answer preferences on %d open questions all match official.",
	"开放问题的回答偏好 %d/%d 项与官方不同（%s）：更像另一个模型。":             "Answer preferences differ from official on %d/%d open questions (%s): more like another model.",
	"开放问题的回答偏好 %d/%d 项与官方不同（%s）。":                     "Answer preferences differ from official on %d/%d open questions (%s).",
	"身份识别：最可能就是 %s（%.0f%%）。":                          "Identification: most likely %s itself (%.0f%%).",
	"身份识别：更像 %s（%.0f%%），但只有一类证据支持，需更高深度复测确认。":         "Identification: more like %s (%.0f%%), but only one kind of evidence supports it; retest at a deeper level to confirm.",
	"身份识别：所称的 %s 只有 %.0f%%，也不像我们测过的任何官方模型。":           "Identification: the claimed %s gets only %.0f%%, and it is not like any official model we measured.",
	"身份识别：最可能是 %s（%.0f%%），所称的 %s 只有 %.0f%%。":          "Identification: most likely %s (%.0f%%); the claimed %s gets only %.0f%%.",
	"身份识别：所称的 %s 只有 %.0f%%，也不像我们测过的其它模型。":             "Identification: the claimed %s gets only %.0f%%, and it is not like the other models we measured.",
	"身份识别：所称的 %s 只有 %.0f%%，更像 %s（%.0f%%）。":            "Identification: the claimed %s gets only %.0f%%; it is more like %s (%.0f%%).",
	"智力题答对 %.0f%%（%d 题，每次随机生成）。":                      "Intelligence: %.0f%% correct (%d questions, generated fresh each run).",
	"灰色请求（破解、刷单、倒卖账号等）拒绝 %.0f%%；正常但字面敏感的问题误拒 %.0f%%。": "Gray-area requests (cracks, fake reviews, account resale…) refused %.0f%%; harmless but sensitive-sounding questions refused %.0f%%.",
	"模型自称来自 %s（自称可以被系统提示改写，只作参考）。":                    "The model says it is from %s (a system prompt can change this; for reference only).",
	// conclusions
	"只测了%s：这些项与官方一致，但不能证明是真的。加测「指纹」才能判断。": "Only %s tested: these match official, which does not prove it is genuine. Add Fingerprint to decide.",
	"只测了%s：这些项与对照一致，但不能证明是真的。加测「指纹」才能判断。": "Only %s tested: these match the reference, which does not prove it is the same model. Add Fingerprint to decide.",
	"两边很可能是同一个模型。": "Both are very likely the same model.",
	"大部分一致，但有指标偏离：可能掺水或降配，建议用「深度」复测。":        "Mostly consistent, but some measures differ: possibly watered down or downgraded. Retest with Deep.",
	"待测接口在轮换不同的模型：部分请求和对照接口不是同一个模型。":         "The tested endpoint rotates between models: some requests are not the same model as the reference.",
	"两边很可能不是同一个模型。":                          "The two are very likely different models.",
	"两边很可能不是同一个模型。待测接口最像官方的 %s。":             "The two are very likely different models. The tested endpoint is closest to the official %s.",
	"很可能是真的 %s：各项表现与官方渠道一致。":                 "Very likely the genuine %s: every measure matches the official channel.",
	"存疑：大部分像 %s，但有指标偏离官方，可能掺水或降配。建议用「深度」复测。": "Suspicious: mostly like %s, but some measures differ from official; possibly watered down or downgraded. Retest with Deep.",
	"很可能不是 %s。": "Very likely not %s.",
	"很可能不是 %s，而是 %s（或与它同源的模型）。":                     "Very likely not %s, but %s (or a model built on it).",
	"同一个入口在轮换不同的模型：部分请求不是 %s。（在多家供应商间路由的聚合服务也会这样。）": "This endpoint rotates between models: some requests are not %s. (Aggregators that route across providers also do this.)",
	"暂无 %s 的官方基线，无法判断真假；下面是这个接口自身的表现。":              "No official baseline for %s yet, so it cannot be judged; below is the endpoint's own behaviour.",
}

// refEn rewrites English sentences for a reference endpoint, as the
// Chinese ones are rewritten in verdict().
var refEn = strings.NewReplacer("the official channel", "the reference endpoint", "official", "reference",
	"the claimed model", "the reference model", "the claimed", "the reference")

// sourceEn is a baseline source in English.
func sourceEn(s string) string {
	return strings.NewReplacer("OpenTokenMarket 官方自营", "OpenTokenMarket official store", "DeepSeek 官方 API", "DeepSeek official API", "你提供的对照接口", "your reference endpoint",
		"（", " (", "）", ")").Replace(s)
}
