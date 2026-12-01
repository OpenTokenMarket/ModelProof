package report_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"modelproof/internal/baseline"
	"modelproof/internal/fake"
	"modelproof/internal/llm"
	"modelproof/internal/report"
	"modelproof/internal/suite"
)

var (
	honest = fake.Model{Name: "claude-opus-5-5-20261101", Maker: "Anthropic", BytesPerTok: 4, Smart: true, Refuses: true, Tools: true}
	cheap  = fake.Model{Name: "deepseek-flash-1017", Maker: "DeepSeek", BytesPerTok: 3, Smart: false, Refuses: false, Tools: true, OutInflate: 1.6, CtxLimit: 6000, Picks: [4]string{"14", "green", "Tails", "banana"}}
)

func runAgainst(t *testing.T, tier suite.Tier, seed uint64, models ...fake.Model) *suite.Run {
	t.Helper()
	srv := httptest.NewServer(&fake.Server{Models: models})
	defer srv.Close()
	ep := llm.Endpoint{BaseURL: srv.URL + "/v1", Key: "test-key", Model: "claude-opus-5.5"}
	p, err := llm.Detect(context.Background(), ep)
	if err != nil || p != llm.OpenAI {
		t.Fatalf("detect: %v %v", p, err)
	}
	ep.Protocol = p
	run, err := (&suite.Runner{Client: llm.New(ep), Tier: tier, Seed: seed, Workers: 4}).Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return run
}

func TestVerdicts(t *testing.T) {
	b1 := runAgainst(t, suite.Standard, 1, honest)
	b2 := runAgainst(t, suite.Standard, 2, honest)
	opus, err := baseline.Aggregate("claude-opus5.5", "test", []*suite.Run{b1, b2})
	if err != nil {
		t.Fatal(err)
	}
	d1 := runAgainst(t, suite.Standard, 3, cheap)
	ds, _ := baseline.Aggregate("deepseek-flash-1017", "test", []*suite.Run{d1})
	bls := map[string]*baseline.Baseline{opus.Model: opus, ds.Model: ds}

	check := func(name string, run *suite.Run, want string) *report.Report {
		rep := report.Build(run, "claude-opus-5.5", bls)
		t.Logf("%s: %s overall=%v dims=%v", name, rep.Verdict, rep.Overall, rep.Dims)
		for _, f := range rep.Findings {
			t.Logf("   %s %s", f.Level, f.Text)
		}
		if rep.Verdict != want {
			t.Errorf("%s: verdict %s, want %s", name, rep.Verdict, want)
		}
		return rep
	}
	rep := check("honest", runAgainst(t, suite.Standard, 4, honest), report.Match)
	if rep.Overall < 85 {
		t.Errorf("honest overall %v", rep.Overall)
	}
	rep = check("cheap", runAgainst(t, suite.Standard, 5, cheap), report.Mismatch)
	if rep.Similar[0].Model != "deepseek-flash-1017" {
		t.Errorf("cheap most similar: %+v", rep.Similar)
	}
	check("mixed", runAgainst(t, suite.Standard, 6, honest, cheap), report.Mixed)
	check("quick honest", runAgainst(t, suite.Quick, 7, honest), report.Match)
	// Without a baseline: absolute findings only.
	rep = report.Build(runAgainst(t, suite.Quick, 8, honest), "chatgpt-6.2-sol", bls)
	if rep.Verdict != report.NoBaseline || rep.Overall != -1 {
		t.Errorf("no baseline: %s %v", rep.Verdict, rep.Overall)
	}
}

// A seller that answers 429 beyond 4 calls at once: with 40 workers the run
// backs off instead of failing, stays honest, and says it was limited.
func TestConcurrencyLimitedSeller(t *testing.T) {
	limited := &fake.Server{Models: []fake.Model{honest}, MaxConc: 4}
	srv := httptest.NewServer(limited)
	defer srv.Close()
	ep := llm.Endpoint{BaseURL: srv.URL + "/v1", Key: "test-key", Model: "claude-opus-5.5", Protocol: llm.OpenAI}
	run, err := (&suite.Runner{Client: llm.New(ep), Tier: suite.Quick, Seed: 7, Workers: 40}).Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if run.Workers != 40 || run.BusyLowest >= 40 || run.BusyLowest < 1 {
		t.Fatalf("workers %d busy_lowest %d", run.Workers, run.BusyLowest)
	}
	if len(run.Errors) > 0 {
		t.Fatalf("calls failed: %v", run.Errors[0])
	}
	if p := limited.Peak.Load(); p > 4 {
		t.Fatalf("served %d at once, limit 4", p)
	}
	b1 := runAgainst(t, suite.Quick, 1, honest)
	b2 := runAgainst(t, suite.Quick, 2, honest)
	opus, _ := baseline.Aggregate("claude-opus-5.5", "test", []*suite.Run{b1, b2})
	rep := report.Build(run, "claude-opus-5.5", map[string]*baseline.Baseline{opus.Model: opus})
	if rep.Verdict != report.Match {
		t.Errorf("verdict %s, want match", rep.Verdict)
	}
	saw := false
	for _, f := range rep.Findings {
		saw = saw || f.Level == "info" && strings.Contains(f.Text, "自动降到")
	}
	if !saw {
		t.Error("report does not say the seller limited calls")
	}
}
