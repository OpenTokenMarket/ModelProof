package report

import "math"

// Hard question levels rest on a handful of questions per model (five in a
// calibration run, a few more per test), so rates are compared as counts:
// the baseline's x0 right out of n0 is a Beta(x0+1, n0-x0+1) belief about
// the model's rate, and a run's k right out of n is judged by how likely
// that belief makes it (the beta-binomial). Few questions then mean wide
// tolerance, and only a gap that is really unlikely costs points.

func lbeta(a, b float64) float64 {
	la, _ := math.Lgamma(a)
	lb, _ := math.Lgamma(b)
	lab, _ := math.Lgamma(a + b)
	return la + lb - lab
}

func lchoose(n, k int) float64 {
	ln, _ := math.Lgamma(float64(n + 1))
	lk, _ := math.Lgamma(float64(k + 1))
	lnk, _ := math.Lgamma(float64(n - k + 1))
	return ln - lk - lnk
}

// betaBinomLog is the log chance of k right out of n.
func betaBinomLog(k, n int, x0, n0 float64) float64 {
	a, b := x0+1, n0-x0+1
	return lchoose(n, k) + lbeta(float64(k)+a, float64(n-k)+b) - lbeta(a, b)
}

// countP is the two-sided chance of a result at least as unusual as k of n.
func countP(k, n int, x0, n0 float64) float64 {
	pk := betaBinomLog(k, n, x0, n0)
	var p float64
	for j := 0; j <= n; j++ {
		if l := betaBinomLog(j, n, x0, n0); l <= pk+1e-9 {
			p += math.Exp(l)
		}
	}
	return math.Min(1, p)
}

// countScore turns that chance into a 0..1 score: 1 down to p = 0.10,
// 0 at p = 0.005, log-linear between.
func countScore(p float64) float64 {
	const hi, lo = 0.10, 0.005
	if p >= hi {
		return 1
	}
	if p <= lo {
		return 0
	}
	return (math.Log(p) - math.Log(lo)) / (math.Log(hi) - math.Log(lo))
}
