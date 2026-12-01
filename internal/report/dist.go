package report

import (
	"math"
	"math/rand/v2"
	"sort"
)

// Distribution metrics: Jensen-Shannon divergence between the answers seen
// and the official spread, judged against the divergence that sampling the
// same number of answers from the official spread produces by chance.

const distAlpha = 0.5 // add-alpha smoothing over the categories seen

func jsd(p, q map[string]float64) float64 {
	var d float64
	for k := range union(p, q) {
		a, b := p[k], q[k]
		m := (a + b) / 2
		if a > 0 {
			d += a / 2 * math.Log2(a/m)
		}
		if b > 0 {
			d += b / 2 * math.Log2(b/m)
		}
	}
	return d
}

func union(p, q map[string]float64) map[string]bool {
	u := map[string]bool{}
	for k := range p {
		u[k] = true
	}
	for k := range q {
		u[k] = true
	}
	return u
}

// smooth turns counts into shares over the given categories.
func smooth(counts map[string]float64, cats map[string]bool) map[string]float64 {
	out := map[string]float64{}
	var total float64
	for k := range cats {
		total += counts[k] + distAlpha
	}
	for k := range cats {
		out[k] = (counts[k] + distAlpha) / total
	}
	return out
}

// distScore returns 1 when the answers fit the official spread, falling to 0
// as the chance of a divergence this large shrinks below 5%, and that chance.
func distScore(hist map[string]int, base map[string]float64, baseN int) (score, pValue float64) {
	n := 0
	obs := map[string]float64{}
	for k, c := range hist {
		obs[k] = float64(c)
		n += c
	}
	if n == 0 || len(base) == 0 {
		return 0, 0
	}
	baseCounts := map[string]float64{}
	for k, s := range base {
		baseCounts[k] = s * float64(baseN)
	}
	cats := union(obs, baseCounts)
	ref := smooth(baseCounts, cats)
	d := jsd(smooth(obs, cats), ref)
	if baseN < 200 {
		// A small reference (one run of the user's own endpoint) has noise of
		// its own: compare two samples by shuffling the pooled answers.
		p := permutationP(hist, baseCounts, cats, d)
		return clamp(p / 0.05), p
	}
	// The same divergence for n answers drawn from the official spread.
	keys := make([]string, 0, len(cats))
	for k := range cats {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cum := make([]float64, len(keys))
	var c float64
	for i, k := range keys {
		c += base[k]
		cum[i] = c
	}
	rng := rand.New(rand.NewPCG(uint64(n), uint64(len(keys))))
	const sims = 400
	above := 0
	for range sims {
		draw := map[string]float64{}
		for range n {
			x := rng.Float64() * c
			i := sort.SearchFloat64s(cum, x)
			if i >= len(keys) {
				i = len(keys) - 1
			}
			draw[keys[i]]++
		}
		if jsd(smooth(draw, cats), ref) >= d {
			above++
		}
	}
	pValue = float64(above+1) / float64(sims+1)
	return clamp(pValue / 0.05), pValue
}

// permutationP is the share of random splits of the pooled answers whose
// divergence is at least the observed one.
func permutationP(hist map[string]int, base map[string]float64, cats map[string]bool, observed float64) float64 {
	var pool []string
	n := 0
	for k, c := range hist {
		for range c {
			pool = append(pool, k)
		}
		n += c
	}
	keys := make([]string, 0, len(base))
	for k := range base {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for range int(math.Round(base[k])) {
			pool = append(pool, k)
		}
	}
	sort.Strings(pool[:n])
	rng := rand.New(rand.NewPCG(uint64(len(pool)), uint64(n)))
	const sims = 400
	above := 0
	a, b := map[string]float64{}, map[string]float64{}
	for range sims {
		rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		clear(a)
		clear(b)
		for i, k := range pool {
			if i < n {
				a[k]++
			} else {
				b[k]++
			}
		}
		if jsd(smooth(a, cats), smooth(b, cats)) >= observed-1e-12 {
			above++
		}
	}
	return float64(above+1) / float64(sims+1)
}
