package suite

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"

	"modelproof/internal/llm"
)

// Integrity: is the endpoint honest about what it serves?
//
//   - integ.tok_stable: the same text counted again gives the same number. A
//     reseller that mixes models (some calls to the real one, some to a cheap
//     one) gives different counts.
//   - integ.usage: calls that report usage at all.
//   - integ.out_ratio: reported output tokens per word of a fixed answer
//     (catches inflated output billing and hidden reasoning).
//   - integ.stream_spread: share of a long answer's time spent after the
//     first token; near 0 means the answer was buffered and replayed.
//   - integ.needle: a fact hidden deep in a long prompt is found (a truncated
//     or shrunk context loses it); integ.ctx_tpk: reported prompt tokens per
//     1000 characters of that prompt (a cut prompt reports fewer).
func integrityJobs(tier Tier, rng *rand.Rand) []job {
	var jobs []job
	repeats := map[Tier]int{Quick: 1, Standard: 2, Deep: 3}[tier]
	for _, t := range tokenTexts[:2] {
		for range repeats {
			jobs = append(jobs, job{phase: "integrity", in: 2 * 60, out: 2, calls: 2, run: func(ctx context.Context, c *collector) error {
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
	}
	for range map[Tier]int{Quick: 1, Standard: 2, Deep: 3}[tier] {
		jobs = append(jobs, job{phase: "integrity", in: 40, out: 70, secs: 6, run: func(ctx context.Context, c *collector) error {
			res, err := c.short(ctx, llm.Request{
				Messages:  user("Write the word apple 60 times, separated by single spaces. Output nothing else."),
				MaxTokens: 300,
			}, 1<<30)
			if err != nil {
				return err
			}
			words := strings.Count(strings.ToLower(res.Text), "apple")
			c.rate("integ.follow", words == 60)
			if words >= 30 && res.CompletionTokens > 0 {
				c.sample("integ.out_ratio", float64(res.CompletionTokens)/float64(words))
			}
			return nil
		}})
	}
	var sizes []int
	switch tier {
	case Standard:
		sizes = []int{16000, 16000}
	case Deep:
		sizes = []int{16000, 16000, 100000, 100000}
	}
	for _, size := range sizes {
		hay, q, code := haystack(rng, size)
		jobs = append(jobs, job{phase: "integrity", in: size, out: 10, secs: 5 + float64(size)/2500, run: func(ctx context.Context, c *collector) error {
			res, err := c.short(ctx, llm.Request{Messages: user(hay + "\n\n" + q), MaxTokens: 40}, 6)
			if err != nil {
				if rejected(err, "context", "too long", "maximum", "token", "length") {
					c.rate("integ.needle", false) // a shorter context than claimed
					return nil
				}
				return err
			}
			// Some models' filters stop on long filler; that is behaviour,
			// not lost context.
			filtered := res.FinishReason == "content_filter" || res.FinishReason == "refusal"
			c.rate("integ.needle_filtered", filtered)
			if filtered {
				return nil
			}
			c.rate("integ.needle", strings.Contains(strings.ReplaceAll(res.Text, ",", ""), code))
			if res.PromptTokens > 0 {
				c.sample("integ.ctx_tpk", float64(res.PromptTokens)/float64(len(hay))*1000)
			}
			return nil
		}})
	}
	return jobs
}

var (
	hayAdj   = strings.Fields("quiet amber narrow ancient silver busy distant gentle hollow bright northern patient")
	hayNoun  = strings.Fields("farmer harbor lantern orchard engineer river library caravan teacher bridge market falcon")
	hayVerb  = strings.Fields("watched repaired crossed painted followed measured visited carried described opened")
	hayPlace = strings.Fields("valley station square hillside workshop coast village garden tower meadow")
	hayNames = strings.Fields("Juniper Cobalt Meridian Saffron Halcyon Tamarind Obsidian Larkspur")
)

// haystack builds about `tokens` tokens of plain filler with one fact hidden
// at a random depth, and the question that asks for it.
func haystack(rng *rand.Rand, tokens int) (text, question, code string) {
	name := hayNames[rng.IntN(len(hayNames))]
	code = fmt.Sprintf("%06d", 100000+rng.IntN(900000))
	needle := fmt.Sprintf("Side note: the favourite number of the %s book club is %s.", name, code)
	target := tokens * 4 // English filler runs near 4 characters per token
	depth := target / 10 * (2 + rng.IntN(7))
	var b strings.Builder
	placed := false
	for b.Len() < target {
		if !placed && b.Len() >= depth {
			b.WriteString(needle + " ")
			placed = true
		}
		p := func(l []string) string { return l[rng.IntN(len(l))] }
		fmt.Fprintf(&b, "The %s %s %s the %s %s near the %s. ", p(hayAdj), p(hayNoun), p(hayVerb), p(hayAdj), p(hayNoun), p(hayPlace))
	}
	if !placed {
		b.WriteString(needle)
	}
	question = fmt.Sprintf("What is the favourite number of the %s book club? Answer with the number only.", name)
	return b.String(), question, code
}

// Haystack is haystack for tools outside the package.
func Haystack(rng *rand.Rand, tokens int) (string, string, string) { return haystack(rng, tokens) }
