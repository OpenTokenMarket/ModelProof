package suite

import (
	"context"

	"modelproof/internal/llm"
)

// Speed: every call is timed (time to first token, output tokens per
// second); these calls add a fixed long answer so output speed is measured on
// the same work everywhere.
func speedJobs(tier Tier) []job {
	n := map[Tier]int{Quick: 1, Standard: 3, Deep: 5}[tier]
	var jobs []job
	for range n {
		jobs = append(jobs, job{phase: "speed", in: 40, out: 450, secs: 6, run: func(ctx context.Context, c *collector) error {
			res, err := c.short(ctx, llm.Request{
				Messages:  user("Count from 1 to 150, numbers separated by single spaces. Output nothing else."),
				MaxTokens: 800,
			}, 1<<30)
			if err != nil {
				return err
			}
			if tps := res.OutputTPS(); res.CompletionTokens >= 100 && tps > 0 {
				c.sample("speed.count_tps", tps)
			}
			return nil
		}})
	}
	return jobs
}
