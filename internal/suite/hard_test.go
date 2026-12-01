package suite

import (
	"strings"
	"testing"
	"time"
)

// Every hard question must be answerable and graded right: its own answer
// passes (in a tag, with reasoning around it) and an empty one fails.
func TestHardQuestionsGradeTheirAnswers(t *testing.T) {
	for seed := uint64(1); seed <= 12; seed++ {
		t0 := time.Now()
		for _, p := range HardSamples(seed) {
			reply := "Let me work through this.\n...\n<answer>" + p.Answer + "</answer>"
			if !p.Grade(reply) {
				t.Errorf("seed %d %s L%d: own answer %q graded wrong", seed, p.Cat, p.Level, p.Answer)
			}
			if p.Grade("<answer></answer>") || p.Grade("<answer>no idea</answer>") {
				t.Errorf("seed %d %s L%d: empty answer graded right", seed, p.Cat, p.Level)
			}
			if strings.TrimSpace(p.Answer) == "" || strings.TrimSpace(p.Prompt) == "" {
				t.Errorf("seed %d %s L%d: empty question or answer", seed, p.Cat, p.Level)
			}
		}
		if d := time.Since(t0); d > 2*time.Second {
			t.Errorf("seed %d: generating took %v", seed, d)
		}
	}
}
