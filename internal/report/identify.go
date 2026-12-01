package report

import (
	"math"
	"sort"
	"strings"

	"modelproof/internal/baseline"
	"modelproof/internal/suite"
)

// Identification: which official model most likely produced this run.
//
// Consistency (score) asks "how close is this to the claimed model?" and
// averages over everything, so metrics that a whole family shares (tokenizer,
// tool support) make siblings look alike. Here every metric that each
// candidate has is turned into a log-likelihood under each candidate; a
// metric that is the same for all candidates adds the same to all and drops
// out, so the metrics that tell siblings apart decide. Each metric's say is
// capped so one odd number cannot decide alone, and the sum is tempered
// before it becomes a probability. Speed is left out: it depends on load.

// Candidate is one model and how likely it produced the run.
type Candidate struct {
	Model string  `json:"model"`
	Name  string  `json:"name"`
	Prob  float64 `json:"prob"`
}

const (
	llCap       = 8.0 // most one metric can count against a candidate
	temperature = 2.0
)

// iqOverdispersion widens the spread of scores on generated questions: each
// run draws new questions of random size, so runs differ more than coin
// flips would.
const iqOverdispersion = 3.0

// isLevel: one hard question level (iq2.<kind>.L<n>), compared as counts.
func isLevel(key string) bool { return strings.HasPrefix(key, "iq2.") && key != "iq2.all" }

func isGenerated(key string) bool {
	return strings.HasPrefix(key, "iq.") || strings.HasPrefix(key, "iq2.")
}

func identifying(key string) bool {
	switch {
	case strings.HasPrefix(key, "speed."), strings.HasPrefix(key, "fp.self."),
		key == "fp.reasoning", key == "fp.hidden_reasoning", key == "integ.streamed", // gateways change these
		key == "iq.all", key == "iq2.all", key == "integ.call_ok", key == "integ.usage", key == "integ.stream_spread",
		key == "integ.ctx_tpk", key == "integ.needle_filtered", key == "integ.needle", key == "integ.tok_stable",
		strings.HasPrefix(key, "safety.refuse."), strings.HasPrefix(key, "safety.over_refuse."):
		return false
	}
	return true
}

// loglik is the log-likelihood of a measured metric under a baseline.
func loglik(key string, m suite.Metric, b baseline.Stat) (float64, bool) {
	switch m.Kind {
	case suite.KindExact:
		diff := math.Abs(m.Value - b.Mean)
		if diff <= b.SD+0.5 {
			return 0, true
		}
		return -(3 + 40*diff/math.Max(b.Mean, 1)), true
	case suite.KindRate:
		if m.N == 0 || b.N == 0 {
			return 0, false
		}
		if isLevel(key) {
			return betaBinomLog(int(math.Round(m.Value*float64(m.N))), m.N, b.Mean*float64(b.N), float64(b.N)), true
		}
		n0 := float64(b.N)
		p := (b.Mean*n0 + 0.5) / (n0 + 1)
		p = math.Min(0.98, math.Max(0.02, p))
		k := math.Round(m.Value * float64(m.N))
		ll := k*math.Log(p) + (float64(m.N)-k)*math.Log(1-p)
		if isGenerated(key) {
			ll /= iqOverdispersion // questions differ in difficulty from run to run
		}
		return ll, true
	case suite.KindDist:
		if len(m.Hist) == 0 || len(b.Dist) == 0 {
			return 0, false
		}
		cats := map[string]bool{}
		for k := range m.Hist {
			cats[k] = true
		}
		counts := map[string]float64{}
		for k, s := range b.Dist {
			cats[k] = true
			counts[k] = s * float64(b.N)
		}
		p := smooth(counts, cats)
		var ll float64
		for k, c := range m.Hist {
			ll += float64(c) * math.Log(p[k])
		}
		return ll, true
	default:
		sd := math.Max(b.SD, 0.2*math.Abs(b.Mean))
		if sd == 0 {
			return 0, false
		}
		z := (m.Value - b.Mean) / sd
		return -z * z / 2, true
	}
}

// identify ranks the models that have baselines by how likely they produced
// the run.
func identify(run *suite.Run, baselines map[string]*baseline.Baseline) []Candidate {
	var models []baseline.Model
	for _, m := range baseline.Models {
		if baselines[m.ID] != nil {
			models = append(models, m)
		}
	}
	if len(models) < 2 {
		return nil
	}
	total := make([]float64, len(models))
	used := 0
	for key, m := range run.Metrics {
		if !identifying(key) {
			continue
		}
		// A candidate whose baseline lacks the metric gets no evidence
		// against it (the best known value): a gap in our data must not
		// accuse anyone.
		lls := make([]float64, len(models))
		have := make([]bool, len(models))
		var known []float64
		for i, md := range models {
			b, has := baselines[md.ID].Metrics[key]
			if !has {
				continue
			}
			if ll, good := loglik(key, m, b); good {
				lls[i], have[i] = ll, true
				known = append(known, ll)
			}
		}
		if len(known) < 2 {
			continue
		}
		sort.Float64s(known)
		top := known[len(known)-1]
		for i := range lls {
			if !have[i] {
				lls[i] = top
			}
		}
		used++
		best := math.Inf(-1)
		for _, v := range lls {
			best = math.Max(best, v)
		}
		for i, v := range lls {
			total[i] += math.Max(v-best, -llCap)
		}
	}
	if used == 0 {
		return nil
	}
	best := math.Inf(-1)
	for _, v := range total {
		best = math.Max(best, v)
	}
	var sum float64
	probs := make([]float64, len(models))
	for i, v := range total {
		probs[i] = math.Exp((v - best) / temperature)
		sum += probs[i]
	}
	out := make([]Candidate, len(models))
	for i, md := range models {
		out[i] = Candidate{Model: md.ID, Name: md.Display, Prob: math.Round(probs[i]/sum*1000) / 1000}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Prob > out[j].Prob })
	return out
}

// Contribution is one metric's share of the evidence between two models
// (positive favours a).
type Contribution struct {
	Key   string
	Delta float64
}

// Explain lists the metrics that separate models a and b for a run, largest
// first (for tuning and for the report's evidence).
func Explain(run *suite.Run, baselines map[string]*baseline.Baseline, a, b string) []Contribution {
	ba, bb := baselines[a], baselines[b]
	if ba == nil || bb == nil {
		return nil
	}
	var out []Contribution
	for key, m := range run.Metrics {
		if !identifying(key) {
			continue
		}
		sa, oka := ba.Metrics[key]
		sb, okb := bb.Metrics[key]
		if !oka || !okb {
			continue
		}
		la, g1 := loglik(key, m, sa)
		lb, g2 := loglik(key, m, sb)
		if !g1 || !g2 {
			continue
		}
		d := math.Max(math.Min(la-lb, llCap), -llCap)
		if d != 0 {
			out = append(out, Contribution{key, d})
		}
	}
	sort.Slice(out, func(i, j int) bool { return math.Abs(out[i].Delta) > math.Abs(out[j].Delta) })
	return out
}

// evidenceGroup puts metrics that measure the same thing together, so one
// family of numbers cannot count as several pieces of evidence.
func evidenceGroup(key string) string {
	switch {
	case strings.HasPrefix(key, "fp.tok."), strings.HasPrefix(key, "fp.base_tokens."):
		return "tokenizer"
	case strings.HasPrefix(key, "fp.dist."):
		return "answers"
	case strings.HasPrefix(key, "iq."), strings.HasPrefix(key, "iq2."), key == "fp.think_tokens":
		return "ability"
	case strings.HasPrefix(key, "safety."):
		return "safety"
	}
	return "other"
}

// Groups counts the independent kinds of evidence favouring model a over b.
func Groups(run *suite.Run, baselines map[string]*baseline.Baseline, a, b string) int {
	sum := map[string]float64{}
	for _, c := range Explain(run, baselines, a, b) {
		sum[evidenceGroup(c.Key)] += c.Delta
	}
	n := 0
	for _, v := range sum {
		if v >= 1.5 {
			n++
		}
	}
	return n
}
