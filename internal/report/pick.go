package report

import (
	"math"
	"sort"
	"strings"

	"modelproof/internal/baseline"
	"modelproof/internal/suite"
)

// PickHard chooses which hard question levels to ask when an endpoint
// claims to be one model: the levels on which that model answers unlike
// each of the other official models, for as few tokens as possible. It is
// greedy: each pick goes to the level that best separates the rivals not
// yet told apart, per square root of its token cost; a rival a pick
// already separates counts for less afterwards. nil when the claimed
// model has no measured levels (the caller then asks suite.HardPick).
func PickHard(claimed string, bls map[string]*baseline.Baseline, k int) []suite.HardLevel {
	a := bls[claimed]
	if a == nil {
		return nil
	}
	type cand struct {
		h suite.HardLevel
		z map[string]float64 // rival -> separation in standard errors
	}
	var cands []cand
	for key, sa := range a.Metrics {
		h, ok := parseHard(key)
		if !ok || sa.Kind != suite.KindRate || sa.N == 0 {
			continue
		}
		c := cand{h: h, z: map[string]float64{}}
		for id, b := range bls {
			if id == claimed || b == nil {
				continue
			}
			if sb, ok := b.Metrics[key]; ok && sb.N > 0 {
				c.z[id] = rateGap(sa, sb)
			}
		}
		cands = append(cands, c)
	}
	// stable order before the greedy choice
	sort.Slice(cands, func(i, j int) bool { return cands[i].h.Key() < cands[j].h.Key() })
	w := map[string]float64{}
	for id := range bls {
		if id != claimed {
			w[id] = 1
		}
	}
	var out []suite.HardLevel
	used := map[int]bool{}
	for len(out) < k {
		best, bestGain := -1, 0.0
		for i, c := range cands {
			if used[i] {
				continue
			}
			g := 0.0
			for id, z := range c.z {
				g += w[id] * math.Min(z, 3)
			}
			g /= math.Sqrt(float64(suite.HardCost(c.h)))
			if g > bestGain {
				best, bestGain = i, g
			}
		}
		if best < 0 {
			break
		}
		used[best] = true
		out = append(out, cands[best].h)
		for id, z := range cands[best].z {
			w[id] /= 1 + math.Min(z, 3)
		}
	}
	return out
}

// rateGap is how far apart two measured rates are, in standard errors.
func rateGap(a, b baseline.Stat) float64 {
	pa := (a.Mean*float64(a.N) + 0.5) / float64(a.N+1)
	pb := (b.Mean*float64(b.N) + 0.5) / float64(b.N+1)
	se := math.Sqrt(pa*(1-pa)/float64(a.N) + pb*(1-pb)/float64(b.N))
	return math.Abs(pa-pb) / se
}

func parseHard(key string) (suite.HardLevel, bool) {
	rest, ok := strings.CutPrefix(key, "iq2.")
	if !ok {
		return suite.HardLevel{}, false
	}
	cat, lv, ok := strings.Cut(rest, ".L")
	if !ok || len(lv) != 1 || lv[0] < '1' || lv[0] > '3' {
		return suite.HardLevel{}, false
	}
	return suite.HardLevel{Cat: cat, Level: int(lv[0] - '0')}, true
}

// officialIQ is the official rate over the levels a run asked, weighted
// as the run weighted them, so "x% correct vs official y%" compares the
// same questions whichever levels were picked.
func officialIQ(run *suite.Run, bl *baseline.Baseline) (baseline.Stat, bool) {
	if bl == nil {
		return baseline.Stat{}, false
	}
	var ok, n, bn float64
	for key, m := range run.Metrics {
		if _, hard := parseHard(key); !hard {
			continue
		}
		b, has := bl.Metrics[key]
		if !has || b.N == 0 {
			continue
		}
		ok += b.Mean * float64(m.N)
		n += float64(m.N)
		bn += float64(b.N)
	}
	if n == 0 {
		return baseline.Stat{}, false
	}
	return baseline.Stat{Kind: suite.KindRate, Mean: ok / n, N: int(bn)}, true
}
