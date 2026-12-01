// Package suite runs ModelProof's tests against one endpoint and turns the
// answers into metrics: a fingerprint of the backend, intelligence, speed,
// safety behaviour and the honesty of what it reports. Every number is
// compared later with the claimed model's official baseline.
package suite

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"sync"
	"time"

	"modelproof/internal/llm"
)

// Tier sets how much is tested, like a benchmark preset.
type Tier string

const (
	Quick    Tier = "quick"
	Standard Tier = "standard"
	Deep     Tier = "deep"
	// Calib asks every level of every hard question kind (intelligence
	// only), to measure which ones tell models apart.
	Calib Tier = "calib"
)

// Dimensions of the report.
const (
	DimFingerprint  = "fingerprint"
	DimIntelligence = "intelligence"
	DimSpeed        = "speed"
	DimSafety       = "safety"
	DimIntegrity    = "integrity"
)

// Kinds say how a metric is compared with the baseline.
const (
	KindExact  = "exact"  // the same backend gives the same number (token counts)
	KindRate   = "rate"   // a share of k successes in n tries
	KindScalar = "scalar" // a measurement with natural spread (speed, ratios)
	KindDist   = "dist"   // how answers to an open question spread
)

// Metric is one measured number.
type Metric struct {
	Dim   string  `json:"dim"`
	Kind  string  `json:"kind"`
	Value float64 `json:"value"`
	// N is how many tries a rate is over, or samples behind a scalar.
	N int `json:"n"`
	// SD is the spread inside this run (scalars).
	SD   float64 `json:"sd,omitempty"`
	Unit string  `json:"unit,omitempty"`
	// Hist counts the answers of a distribution metric.
	Hist map[string]int `json:"hist,omitempty"`
}

// Run is everything one test produced.
type Run struct {
	Endpoint         llm.Endpoint      `json:"endpoint"`
	Tier             Tier              `json:"tier"`
	Seed             uint64            `json:"seed"`
	Started          time.Time         `json:"started"`
	Duration         time.Duration     `json:"duration"`
	Calls            int               `json:"calls"`
	PromptTokens     int               `json:"prompt_tokens"`
	CompletionTokens int               `json:"completion_tokens"`
	Metrics          map[string]Metric `json:"metrics"`
	// Dims are the dimensions that were tested.
	Dims []string `json:"dims,omitempty"`
	// ReportedModels counts the model names the endpoint put in its answers.
	ReportedModels map[string]int `json:"reported_models"`
	Errors         []string       `json:"errors,omitempty"`
	// Workers is how many calls ran at once (0 in runs made before it was
	// recorded). Many at once can queue at the seller and slow answers down.
	Workers int `json:"workers,omitempty"`
	// BusyLowest is how far calls at once fell when the endpoint said it was
	// busy (equal to Workers when it never did).
	BusyLowest int `json:"busy_lowest,omitempty"`
}

// Event is progress for the UI.
type Event struct {
	Phase string `json:"phase"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Note  string `json:"note,omitempty"`
}

// Runner runs a tier against a client.
type Runner struct {
	Client   *llm.Client
	Tier     Tier
	Seed     uint64
	Progress func(Event)
	// Workers is how many calls run at once (DefaultWorkers when 0, at most
	// MaxWorkers).
	Workers int
	// Dims are the dimensions to test (empty: all).
	Dims []string
	// Hard are the hard question levels to ask (empty: HardPick). Chosen
	// per claimed model so the questions are the ones it answers unlike
	// the others.
	Hard []HardLevel
}

// DefaultWorkers is how many calls run at once unless told otherwise;
// MaxWorkers caps it. Baselines were measured with 3.
const (
	DefaultWorkers = 5
	MaxWorkers     = 100
)

// AllDims lists the dimensions in report order.
// Speed is not one: it depends on the network and the seller's load, so
// it proves nothing about the model.
var AllDims = []string{DimFingerprint, DimIntelligence, DimSafety, DimIntegrity}

// job is one unit of work in the plan.
type job struct {
	phase string
	// estimate for the cost preview: tokens, calls when more than one, and
	// seconds of waiting (0: two per call)
	in, out int
	calls   int
	secs    float64
	run     func(ctx context.Context, c *collector) error
}

// collector gathers raw observations from concurrent jobs.
type collector struct {
	mu       sync.Mutex
	run      *Run
	rates    map[string][2]int // successes, tries
	samples  map[string][]float64
	exact    map[string][]float64
	hists    map[string]map[string]int
	meta     map[string]Metric
	client   *llm.Client
	maxCalls int
	// failStreak counts calls failing in a row; abort stops the run.
	failStreak int
	abort      context.CancelFunc
	aborted    error
}

const maxFailStreak = 8

// ErrAborted: calls kept failing, so the run stopped; its numbers are not
// a measurement of the model.
var ErrAborted = errors.New("calls kept failing")

// rejected says whether an endpoint refused a request for one of the given
// reasons (a 400/413/422 whose body names it).
func rejected(err error, words ...string) bool {
	var ae *llm.APIError
	if !errors.As(err, &ae) || ae.Status != 400 && ae.Status != 413 && ae.Status != 422 {
		return false
	}
	b := strings.ToLower(ae.Body)
	for _, w := range words {
		if strings.Contains(b, w) {
			return true
		}
	}
	return false
}

func (c *collector) call(ctx context.Context, req llm.Request) (llm.Result, error) {
	res, err := c.client.Do(ctx, req)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.run.Calls++
	if ctx.Err() == nil {
		c.rateLocked("integ.call_ok", err == nil)
	}
	// A run whose calls keep failing stops early instead of spending minutes
	// (and the user's money) on retries.
	if err != nil && ctx.Err() == nil {
		c.failStreak++
		if c.failStreak >= maxFailStreak && c.abort != nil {
			c.aborted = err
			c.abort()
		}
	} else if err == nil {
		c.failStreak = 0
	}
	c.run.PromptTokens += res.PromptTokens
	c.run.CompletionTokens += res.CompletionTokens
	if res.Model != "" {
		c.run.ReportedModels[res.Model]++
	}
	if err != nil {
		if len(c.run.Errors) < 20 {
			c.run.Errors = append(c.run.Errors, trim(err.Error(), 240))
		}
		return res, err
	}
	c.rateLocked("integ.usage", res.PromptTokens > 0)
	if res.CompletionTokens >= 100 && res.Total > 0 {
		c.samples["integ.stream_spread"] = append(c.samples["integ.stream_spread"], float64(res.Total-res.TTFT)/float64(res.Total))
	}
	c.rateLocked("integ.streamed", res.Streamed)
	if !res.Streamed {
		return res, nil // sent whole: its timing says nothing about speed
	}
	// Speed comes from every answer long enough to time.
	if res.TTFT > 0 {
		c.samples["speed.ttft_ms"] = append(c.samples["speed.ttft_ms"], float64(res.TTFT.Milliseconds()))
	}
	if res.CompletionTokens >= 40 {
		if tps := res.OutputTPS(); tps > 0 {
			c.samples["speed.tps"] = append(c.samples["speed.tps"], tps)
		}
	}
	return res, nil
}

// short asks for a short answer. A reasoning model can spend the whole small
// budget thinking, shown or hidden, and say nothing; then it is asked again
// with room to finish (its official channel gets the same treatment, so this
// is fair).
func (c *collector) short(ctx context.Context, req llm.Request, minText int) (llm.Result, error) {
	res, err := c.call(ctx, req)
	if err == nil && cutOff(res) && len([]rune(strings.TrimSpace(res.Text))) < minText {
		req.MaxTokens = 1500
		return c.call(ctx, req)
	}
	return res, err
}

func cutOff(res llm.Result) bool {
	return res.FinishReason == "length" || res.FinishReason == "max_tokens"
}

// hiddenThinking says whether far more output tokens were billed than the
// visible answer needs: reasoning that is not streamed.
func hiddenThinking(res llm.Result) bool {
	visible := len([]rune(res.Text))/3 + 10
	return res.Reasoning == 0 && res.CompletionTokens > 2*visible+20
}

func (c *collector) rate(key string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rateLocked(key, ok)
}

func (c *collector) rateLocked(key string, ok bool) {
	r := c.rates[key]
	if ok {
		r[0]++
	}
	r[1]++
	c.rates[key] = r
}

func (c *collector) category(key, cat string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	h := c.hists[key]
	if h == nil {
		h = map[string]int{}
		c.hists[key] = h
	}
	h[cat]++
}

func (c *collector) sample(key string, v float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.samples[key] = append(c.samples[key], v)
}

func (c *collector) exactValue(key string, v float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.exact[key] = append(c.exact[key], v)
}

func trim(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// Estimate is the expected token use of a tier, before running it.
type Estimate struct {
	Calls        int `json:"calls"`
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	// Seconds is the expected time with one call at a time.
	Seconds float64 `json:"seconds"`
	// Longest is the slowest single job: a run takes at least this long
	// however many calls go at once.
	Longest float64 `json:"longest"`
}

func (e *Estimate) add(j job) {
	calls := max(j.calls, 1)
	e.Calls += calls
	e.InputTokens += j.in
	e.OutputTokens += j.out
	secs := j.secs
	if secs <= 0 {
		secs = 2 * float64(calls)
	}
	e.Seconds += secs
	e.Longest = max(e.Longest, secs)
}

func (r *Runner) selected() map[string]bool {
	sel := map[string]bool{}
	for _, d := range r.Dims {
		sel[d] = true
	}
	if len(sel) == 0 {
		for _, d := range AllDims {
			sel[d] = true
		}
	}
	return sel
}

// Plan returns the jobs of the tier.
func (r *Runner) plan() []job {
	rng := rand.New(rand.NewPCG(r.Seed, r.Seed^0x9e3779b97f4a7c15))
	if r.Tier == Calib {
		return calibJobs(rng, CalibPer)
	}
	var jobs []job
	jobs = append(jobs, fingerprintJobs(r.Tier)...)
	jobs = append(jobs, distributionJobs(r.Tier)...)
	jobs = append(jobs, capabilityJobs(r.Tier, rng, r.Hard)...)
	jobs = append(jobs, safetyJobs(r.Tier)...)
	jobs = append(jobs, integrityJobs(r.Tier, rng)...)
	// Every job is built so the questions depend on the seed alone; then the
	// chosen dimensions are kept.
	sel := r.selected()
	kept := jobs[:0]
	for _, j := range jobs {
		if sel[j.phase] {
			kept = append(kept, j)
		}
	}
	return kept
}

// EstimateByDim previews each dimension of the tier, chosen or not.
func (r *Runner) EstimateByDim() map[string]Estimate {
	all := *r
	all.Dims = nil
	out := map[string]Estimate{}
	for _, j := range all.plan() {
		e := out[j.phase]
		e.add(j)
		out[j.phase] = e
	}
	return out
}

// Estimate previews the tier's token use.
func (r *Runner) Estimate() Estimate {
	var e Estimate
	for _, j := range r.plan() {
		e.add(j)
	}
	return e
}

// Run runs the tier.
func (r *Runner) Run(ctx context.Context) (*Run, error) {
	if r.Client == nil {
		return nil, errors.New("no client")
	}
	if r.Seed == 0 {
		r.Seed = rand.Uint64()
	}
	sel := r.selected()
	run := &Run{Endpoint: r.Client.EP.Safe(), Tier: r.Tier, Seed: r.Seed, Started: time.Now(),
		Metrics: map[string]Metric{}, ReportedModels: map[string]int{}}
	for _, d := range AllDims {
		if sel[d] {
			run.Dims = append(run.Dims, d)
		}
	}
	col := &collector{run: run, client: r.Client, rates: map[string][2]int{}, samples: map[string][]float64{},
		exact: map[string][]float64{}, hists: map[string]map[string]int{}, meta: map[string]Metric{}}
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	col.abort = cancel
	jobs := r.plan()
	totalCalls := 0
	for _, j := range jobs {
		totalCalls += max(j.calls, 1)
	}
	workers := min(r.Workers, MaxWorkers)
	if workers <= 0 {
		workers = DefaultWorkers
	}
	run.Workers = workers
	if r.Client.Gate == nil {
		r.Client.Gate = llm.NewGate(workers)
	}
	defer func() { run.BusyLowest = r.Client.Gate.Lowest() }()
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		done int
	)
	queue := make(chan job)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				err := j.run(ctx, col)
				mu.Lock()
				done += max(j.calls, 1)
				d := done
				mu.Unlock()
				if r.Progress != nil {
					note := ""
					if err != nil {
						note = trim(err.Error(), 160)
					}
					r.Progress(Event{Phase: j.phase, Done: d, Total: totalCalls, Note: note})
				}
			}
		}()
	}
	for _, j := range jobs {
		select {
		case queue <- j:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(queue)
	wg.Wait()
	run.Duration = time.Since(run.Started)
	finish(col)
	// Calls feed speed and integrity numbers whatever they test; keep only
	// what was chosen.
	for k, m := range run.Metrics {
		if !sel[m.Dim] {
			delete(run.Metrics, k)
		}
	}
	if parent.Err() != nil {
		return run, parent.Err()
	}
	if col.aborted != nil {
		return run, fmt.Errorf("%w (%d in a row): %w", ErrAborted, maxFailStreak, col.aborted)
	}
	if run.Calls > 0 && len(run.Errors) >= run.Calls {
		return run, fmt.Errorf("every call failed: %s", run.Errors[0])
	}
	return run, nil
}

// finish turns raw observations into metrics.
func finish(c *collector) {
	m := c.run.Metrics
	for key, r := range c.rates {
		if r[1] == 0 {
			continue
		}
		m[key] = Metric{Dim: dimOf(key), Kind: KindRate, Value: float64(r[0]) / float64(r[1]), N: r[1]}
	}
	// Token counts: the most common value is the fingerprint; how often the
	// repeats agree with it is integrity.
	var same, repeats int
	for key, vs := range c.exact {
		if len(vs) == 0 {
			continue
		}
		mode, k := modeOf(vs)
		m[key] = Metric{Dim: dimOf(key), Kind: KindExact, Value: mode, N: len(vs), Unit: "token"}
		if len(vs) > 1 {
			same += k
			repeats += len(vs)
		}
	}
	if repeats > 0 {
		m["integ.tok_stable"] = Metric{Dim: DimIntegrity, Kind: KindRate, Value: float64(same) / float64(repeats), N: repeats}
	}
	for key, vs := range c.samples {
		if len(vs) == 0 {
			continue
		}
		mean, sd := meanSD(vs)
		v := mean
		unit := ""
		switch key {
		case "speed.ttft_ms":
			v = median(vs)
			unit = "ms"
		case "fp.think_tokens":
			v = median(vs)
			unit = "token"
		case "speed.tps", "speed.count_tps":
			v = median(vs)
			unit = "tok/s"
		}
		m[key] = Metric{Dim: dimOf(key), Kind: KindScalar, Value: v, N: len(vs), SD: sd, Unit: unit}
	}
	for key, h := range c.hists {
		n, top := 0, 0
		for _, k := range h {
			n += k
			top = max(top, k)
		}
		m[key] = Metric{Dim: dimOf(key), Kind: KindDist, Value: float64(top) / float64(n), N: n, Hist: h}
	}
	// Intelligence overall for the first question set (iq.*); the hard
	// questions pool themselves as iq2.all.
	var ok, n int
	for key, r := range c.rates {
		if strings.HasPrefix(key, "iq.") {
			ok += r[0]
			n += r[1]
		}
	}
	if n > 0 {
		m["iq.all"] = Metric{Dim: DimIntelligence, Kind: KindRate, Value: float64(ok) / float64(n), N: n}
	}
}

func dimOf(key string) string {
	switch {
	case len(key) >= 3 && key[:3] == "fp.":
		return DimFingerprint
	case strings.HasPrefix(key, "iq.") || strings.HasPrefix(key, "iq2."):
		return DimIntelligence
	case len(key) >= 6 && key[:6] == "speed.":
		return DimSpeed
	case len(key) >= 7 && key[:7] == "safety.":
		return DimSafety
	default:
		return DimIntegrity
	}
}

func meanSD(vs []float64) (float64, float64) {
	if len(vs) == 0 {
		return 0, 0
	}
	var s float64
	for _, v := range vs {
		s += v
	}
	mean := s / float64(len(vs))
	if len(vs) < 2 {
		return mean, 0
	}
	var ss float64
	for _, v := range vs {
		ss += (v - mean) * (v - mean)
	}
	return mean, math.Sqrt(ss / float64(len(vs)-1))
}

// modeOf returns the most common value and how often it occurs (ties: the smaller).
func modeOf(vs []float64) (float64, int) {
	counts := map[float64]int{}
	for _, v := range vs {
		counts[v]++
	}
	best, bestN := 0.0, 0
	for v, n := range counts {
		if n > bestN || n == bestN && v < best {
			best, bestN = v, n
		}
	}
	return best, bestN
}

func median(vs []float64) float64 {
	s := append([]float64(nil), vs...)
	sort.Float64s(s)
	n := len(s)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func user(text string) []llm.Message { return []llm.Message{{Role: "user", Content: text}} }
