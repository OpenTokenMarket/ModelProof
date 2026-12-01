package report

import "testing"

func TestDistScore(t *testing.T) {
	base := map[string]float64{"7": 0.5, "13": 0.2, "17": 0.2, "3": 0.1}
	same := map[string]int{"7": 8, "13": 3, "17": 3, "3": 2}
	if s, p := distScore(same, base, 100); s < 0.9 {
		t.Errorf("same spread scored %.2f (p %.3f)", s, p)
	}
	other := map[string]int{"14": 9, "12": 5, "7": 2}
	if s, p := distScore(other, base, 100); s > 0.1 {
		t.Errorf("other spread scored %.2f (p %.3f)", s, p)
	}
}
