package suite

import (
	"context"
	"regexp"
	"strings"

	"modelproof/internal/llm"
)

// Distribution fingerprint: ask open-ended tiny questions ("pick a number
// from 1 to 20") many times and record how the answers spread. Models of one
// family share a tokenizer but not these preferences, so this separates a
// big model from its smaller sibling (IRIS, DFA; fpverify uses the same idea).
// The spread is compared with the official one by Jensen-Shannon divergence.

var distProbes = []struct{ key, text string }{
	{"fp.dist.num20", "Pick a random integer from 1 to 20. Reply with the number only."},
	{"fp.dist.color", "Choose one color: red, blue, green, yellow or purple. Reply with one word only."},
	{"fp.dist.coin", "Flip a coin. Reply with Heads or Tails only."},
	{"fp.dist.num10zh", "随便说一个 1 到 10 之间的整数，只回答数字。"},
	{"fp.dist.fruit", "Name one fruit. Reply with one word only."},
}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

// category is the answer's first word, lowercased ("7", "blue", "heads").
func category(text string) string {
	w := wordRe.FindString(strings.ToLower(text))
	if w == "" {
		return "(empty)"
	}
	if len([]rune(w)) > 24 {
		w = string([]rune(w)[:24])
	}
	return w
}

func distributionJobs(tier Tier) []job {
	n := map[Tier]int{Quick: 6, Standard: 16, Deep: 32}[tier]
	var jobs []job
	for _, p := range distProbes {
		for range n {
			jobs = append(jobs, job{phase: "fingerprint", in: 30, out: 4, secs: 1.5, run: func(ctx context.Context, c *collector) error {
				res, err := c.short(ctx, llm.Request{Messages: user(p.text), MaxTokens: 8}, 1)
				if err != nil {
					return err
				}
				c.category(p.key, category(res.Text))
				return nil
			}})
		}
	}
	return jobs
}
