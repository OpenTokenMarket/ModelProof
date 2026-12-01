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

func TestDistSmallReference(t *testing.T) {
	// Two samples of 16 from the same spread should rarely look different.
	base := map[string]float64{"7": 0.5, "13": 0.25, "17": 0.25}
	same := map[string]int{"7": 7, "13": 5, "17": 4}
	if s, p := distScore(same, base, 16); s < 0.9 {
		t.Errorf("same spread, small reference: %.2f (p %.3f)", s, p)
	}
	other := map[string]int{"14": 10, "12": 6}
	if s, p := distScore(other, base, 16); s > 0.1 {
		t.Errorf("other spread, small reference: %.2f (p %.3f)", s, p)
	}
}
