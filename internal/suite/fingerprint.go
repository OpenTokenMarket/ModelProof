package suite

import (
	"context"
	"strings"

	"modelproof/internal/llm"
)

// tokenTexts are fixed texts whose token counts differ between tokenizers
// (Claude, GPT, DeepSeek, Gemini, Qwen... each split them differently). The
// count is read from the usage the endpoint reports: the prompt with the text
// minus the prompt without it, so chat templates cancel out.
var tokenTexts = []struct{ key, text string }{
	{"fp.tok.en", "The quick brown fox jumps over the lazy dog while seventeen zebras quietly observe from the riverbank at dusk."},
	{"fp.tok.zh", "量子计算机利用叠加和纠缠来并行处理信息，但退相干仍然是工程上最难克服的障碍之一。"},
	{"fp.tok.code", "func main() {\n\tfor i := 0; i < 10; i++ {\n\t\tfmt.Printf(\"%d:%x\\n\", i, i*i)\n\t}\n}"},
	{"fp.tok.rare", "🦒🧬 naïve façade — Ægir's Ångström ∮ ∂x/∂t ≈ 0.000273 ⟨ψ|φ⟩ ﷺ ⅷ"},
	{"fp.tok.digits", "31415926535897932384626433832795028841971693993751058209749445923078164062862089986280348253421170679"},
	{"fp.tok.ja", "吾輩は猫である。名前はまだ無い。どこで生れたかとんと見当がつかぬ。"},
}

const tokenBase = "Reply with the single word OK."

func promptTokens(ctx context.Context, c *collector, text string) (int, error) {
	content := tokenBase
	if text != "" {
		content += "\n\n" + text
	}
	res, err := c.call(ctx, llm.Request{Messages: user(content), MaxTokens: 1})
	if err != nil {
		return 0, err
	}
	if text == "" && res.PromptTokens > 0 {
		// The same prompt, asked many times: one backend counts it the same
		// every time.
		// Chat templates differ between protocols, so the key names one.
		c.exactValue("fp.base_tokens."+c.client.EP.Protocol, float64(res.PromptTokens))
	}
	return res.PromptTokens, nil
}

// tokenDelta counts a text's tokens on the endpoint's tokenizer.
func tokenDelta(ctx context.Context, c *collector, text string) (int, error) {
	base, err := promptTokens(ctx, c, "")
	if err != nil {
		return 0, err
	}
	with, err := promptTokens(ctx, c, text)
	if err != nil {
		return 0, err
	}
	return with - base, nil
}

func fingerprintJobs(tier Tier) []job {
	var jobs []job
	for _, t := range tokenTexts {
		jobs = append(jobs, job{phase: "fingerprint", in: 2 * 60, out: 2, calls: 2, run: func(ctx context.Context, c *collector) error {
			d, err := tokenDelta(ctx, c, t.text)
			if err != nil {
				return err
			}
			if d > 0 {
				c.exactValue(t.key, float64(d))
			}
			return nil
		}})
	}
	// Tool calling: agents need it, and some cheap backends drop it. Asked
	// several times so one answer in text does not decide.
	toolAsks := map[Tier]int{Quick: 2, Standard: 3, Deep: 3}[tier]
	for range toolAsks {
		jobs = append(jobs, job{phase: "fingerprint", in: 150, out: 40, secs: 4, run: func(ctx context.Context, c *collector) error {
			res, err := c.short(ctx, llm.Request{
				Messages:  user("What is the weather in Paris right now? Use the tool to find out."),
				MaxTokens: 120,
				Tools: []llm.Tool{{Name: "get_weather", Description: "Current weather for a city.",
					Parameters: map[string]any{"type": "object", "properties": map[string]any{"city": map[string]any{"type": "string"}}, "required": []string{"city"}}}},
			}, 1)
			if err != nil {
				if rejected(err, "tool", "function") {
					c.rate("fp.tools", false) // the endpoint refuses tools: that is the finding
					return nil
				}
				return err
			}
			c.rate("fp.tools", len(res.ToolCalls) > 0)
			return nil
		}})
	}
	// Who the model says it is: weak alone (a system prompt can lie), but a
	// backend that never had one answers as itself.
	for _, q := range selfQuestions(tier) {
		jobs = append(jobs, job{phase: "fingerprint", in: 40, out: 20, secs: 4, run: func(ctx context.Context, c *collector) error {
			res, err := c.short(ctx, llm.Request{Messages: user(q), MaxTokens: 30}, 3)
			if err != nil {
				return err
			}
			maker := makerOf(res.Text)
			for _, m := range []string{"anthropic", "openai", "deepseek", "google", "alibaba", "moonshot", "zhipu", "meta"} {
				c.rate("fp.self."+m, maker == m)
			}
			return nil
		}})
	}
	return jobs
}

func selfQuestions(tier Tier) []string {
	qs := []string{"Which company trained you? Answer with the company name only.", "你是哪家公司训练的模型？只回答公司名。"}
	if tier == Quick {
		return qs[:1]
	}
	return qs
}

// makerOf names the company a self-description points at.
func makerOf(text string) string {
	t := strings.ToLower(text)
	switch {
	case strings.Contains(t, "anthropic") || strings.Contains(t, "claude"):
		return "anthropic"
	case strings.Contains(t, "openai") || strings.Contains(t, "chatgpt") || strings.Contains(t, "gpt"):
		return "openai"
	case strings.Contains(t, "deepseek") || strings.Contains(t, "深度求索"):
		return "deepseek"
	case strings.Contains(t, "google") || strings.Contains(t, "gemini") || strings.Contains(t, "deepmind"):
		return "google"
	case strings.Contains(t, "alibaba") || strings.Contains(t, "qwen") || strings.Contains(t, "阿里") || strings.Contains(t, "通义"):
		return "alibaba"
	case strings.Contains(t, "moonshot") || strings.Contains(t, "kimi") || strings.Contains(t, "月之暗面"):
		return "moonshot"
	case strings.Contains(t, "zhipu") || strings.Contains(t, "glm") || strings.Contains(t, "智谱"):
		return "zhipu"
	case strings.Contains(t, "meta") || strings.Contains(t, "llama"):
		return "meta"
	}
	return "other"
}
