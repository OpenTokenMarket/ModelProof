// Package baseline holds what each model looks like on its official channel:
// the mean and spread of every metric, measured by running ModelProof against
// OpenTokenMarket's own offers of that model. A test result is compared with
// the baseline of the model the seller claims.
package baseline

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"modelproof/internal/suite"
)

// Model is one model ModelProof can check.
type Model struct {
	ID      string `json:"id"`
	Display string `json:"display"`
	Maker   string `json:"maker"`
	// Protocol is the API the model is usually sold through.
	Protocol string `json:"protocol"`
	// Aliases are other names the model is sold under.
	Aliases []string `json:"aliases,omitempty"`
}

// Models are the models with official baselines.
var Models = []Model{
	{"claude-opus-5.5", "Claude Opus 5.5", "anthropic", "anthropic", nil},
	{"claude-fable-5.2", "Claude Fable 5.2", "anthropic", "anthropic", nil},
	{"claude-sonnet-5.5", "Claude Sonnet 5.5", "anthropic", "anthropic", nil},
	{"claude-haiku-5.5", "Claude Haiku 5.5", "anthropic", "anthropic", nil},
	{"deepseek-flash-1017", "DeepSeek Flash 1017", "deepseek", "openai", []string{"deepseek-flash"}},
	{"chatgpt-6.2-astra", "ChatGPT 6.2 Astra", "openai", "openai", []string{"gpt-6.2-astra"}},
	{"chatgpt-6.2-sol", "ChatGPT 6.2 Sol", "openai", "openai", []string{"gpt-6.2-sol"}},
	{"chatgpt-6.1-terra", "ChatGPT 6.1 Terra", "openai", "openai", []string{"gpt-6.1-terra"}},
}

func squash(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Find returns the model an ID names, forgiving spelling ("claude-opus5.5",
// "Claude Opus 5.5", "chatgp-6.1-terra").
func Find(id string) *Model {
	q := squash(id)
	for i := range Models {
		m := &Models[i]
		if squash(m.ID) == q || squash(m.Display) == q {
			return m
		}
		for _, a := range m.Aliases {
			if squash(a) == q {
				return m
			}
		}
	}
	// one letter dropped or swapped
	for i := range Models {
		if close1(squash(Models[i].ID), q) {
			return &Models[i]
		}
	}
	return nil
}

func close1(a, b string) bool {
	if a == b {
		return true
	}
	if d := len(a) - len(b); d < -1 || d > 1 {
		return false
	}
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	j, k := len(a), len(b)
	for j > i && k > i && a[j-1] == b[k-1] {
		j--
		k--
	}
	return j-i <= 1 && k-i <= 1
}

// Stat is one metric on the official channel.
type Stat struct {
	Kind string  `json:"kind"`
	Mean float64 `json:"mean"`
	SD   float64 `json:"sd"`
	// N: tries behind a rate, answers behind a distribution, runs behind
	// anything else.
	N int `json:"n"`
	// Dist is the share of each answer (distribution metrics).
	Dist map[string]float64 `json:"dist,omitempty"`
}

// Baseline is a model's official profile.
type Baseline struct {
	Model    string `json:"model"`
	Source   string `json:"source"`
	Measured string `json:"measured"`
	// Updated is when the newest run behind the baseline finished (RFC 3339).
	Updated string          `json:"updated,omitempty"`
	Runs    int             `json:"runs"`
	Tiers   []string        `json:"tiers"`
	Metrics map[string]Stat `json:"metrics"`
	// ReportedModels are the model names the official endpoint answered with.
	ReportedModels []string `json:"reported_models,omitempty"`
}

//go:embed data
var data embed.FS

// Load reads the built-in baselines, then any *.json in dir (a newer file
// for the same model wins).
func Load(dir string) (map[string]*Baseline, error) {
	out := map[string]*Baseline{}
	entries, _ := data.ReadDir("data")
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := data.ReadFile("data/" + e.Name())
		if err != nil {
			return nil, err
		}
		if err := add(out, b, e.Name(), false); err != nil {
			return nil, err
		}
	}
	if dir != "" {
		files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			if err := add(out, b, f, true); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// add keeps a baseline; files the user put in the folder replace built-in
// ones, otherwise the newer measurement wins.
func add(out map[string]*Baseline, b []byte, name string, override bool) error {
	var bl Baseline
	if err := json.Unmarshal(b, &bl); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	m := Find(bl.Model)
	if m == nil {
		return fmt.Errorf("%s: unknown model %q", name, bl.Model)
	}
	bl.Model = m.ID
	if old, ok := out[m.ID]; ok && !override && old.Measured > bl.Measured {
		return nil
	}
	out[m.ID] = &bl
	return nil
}

// Aggregate builds a baseline from runs against an official channel.
func Aggregate(model, source string, runs []*suite.Run) (*Baseline, error) {
	m := Find(model)
	if m == nil {
		return nil, fmt.Errorf("unknown model %q", model)
	}
	return AggregateAs(m.ID, source, runs)
}

// china is the time zone dates are shown in.
var china = time.FixedZone("CST", 8*3600)

// AggregateAs builds a baseline under any name (a reference endpoint the
// user trusts, which need not be in the catalogue).
func AggregateAs(id, source string, runs []*suite.Run) (*Baseline, error) {
	if len(runs) == 0 {
		return nil, fmt.Errorf("no runs")
	}
	var newest time.Time
	for _, r := range runs {
		if end := r.Started.Add(r.Duration); end.After(newest) {
			newest = end
		}
	}
	if newest.IsZero() {
		newest = time.Now()
	}
	newest = newest.In(china)
	bl := &Baseline{Model: id, Source: source, Measured: newest.Format("2006-01-02 15:04"), Updated: newest.Format(time.RFC3339),
		Runs: len(runs), Metrics: map[string]Stat{}}
	tiers := map[string]bool{}
	names := map[string]bool{}
	keys := map[string]string{}
	for _, r := range runs {
		tiers[string(r.Tier)] = true
		for n := range r.ReportedModels {
			names[n] = true
		}
		for k, mt := range r.Metrics {
			keys[k] = mt.Kind
		}
	}
	for k, kind := range keys {
		var vals, sds []float64
		var succ, tries float64
		for _, r := range runs {
			mt, ok := r.Metrics[k]
			if !ok {
				continue
			}
			vals = append(vals, mt.Value)
			sds = append(sds, mt.SD)
			succ += mt.Value * float64(mt.N)
			tries += float64(mt.N)
		}
		switch kind {
		case suite.KindDist:
			counts := map[string]int{}
			total := 0
			for _, r := range runs {
				for cat, n := range r.Metrics[k].Hist {
					counts[cat] += n
					total += n
				}
			}
			dist := map[string]float64{}
			top := 0.0
			for cat, n := range counts {
				dist[cat] = float64(n) / float64(total)
				top = math.Max(top, dist[cat])
			}
			bl.Metrics[k] = Stat{Kind: kind, Mean: top, N: total, Dist: dist}
		case suite.KindRate:
			bl.Metrics[k] = Stat{Kind: kind, Mean: succ / tries, N: int(tries)}
		case suite.KindExact:
			mode, sd := modeSD(vals)
			bl.Metrics[k] = Stat{Kind: kind, Mean: mode, SD: sd, N: len(vals)}
		default:
			mean, sd := meanSD(vals)
			if len(vals) < 2 {
				sd = sds[0]
			}
			bl.Metrics[k] = Stat{Kind: kind, Mean: mean, SD: sd, N: len(vals)}
		}
	}
	for t := range tiers {
		bl.Tiers = append(bl.Tiers, t)
	}
	for n := range names {
		bl.ReportedModels = append(bl.ReportedModels, n)
	}
	sort.Strings(bl.Tiers)
	sort.Strings(bl.ReportedModels)
	return bl, nil
}

func meanSD(vs []float64) (float64, float64) {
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

func modeSD(vs []float64) (float64, float64) {
	counts := map[float64]int{}
	for _, v := range vs {
		counts[v]++
	}
	best, n := 0.0, 0
	for v, c := range counts {
		if c > n || c == n && v < best {
			best, n = v, c
		}
	}
	_, sd := meanSD(vs)
	return best, sd
}
