// loo checks ModelProof's verdicts on real runs without letting a run judge
// itself: each full run is compared with baselines built from the other
// runs (leave one out), once claiming its true model and once claiming every
// other model (a swap). Prints how often honest runs pass and swaps are
// caught.
//
//	go run ./cmd/loo [runs-dir]
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"modelproof/internal/baseline"
	"modelproof/internal/report"
	"modelproof/internal/suite"
)

type file struct {
	model string
	full  bool
	path  string
	run   *suite.Run
}

var (
	otmRe = regexp.MustCompile(`^(otm|fp)-(.+)-\d+\.json$`)
	dsRe  = regexp.MustCompile(`^ds-official-std-\d+\.json$`)
)

func main() {
	dir := "runs"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	var files []file
	for _, p := range paths {
		base := filepath.Base(p)
		f := file{path: p}
		if m := otmRe.FindStringSubmatch(base); m != nil {
			f.model, f.full = m[2], m[1] == "otm"
		} else if dsRe.MatchString(base) {
			f.model, f.full = "deepseek-flash-1017", true
		} else {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			panic(err)
		}
		var r suite.Run
		if json.Unmarshal(b, &r) != nil {
			continue
		}
		f.run = &r
		files = append(files, f)
	}
	models := map[string]bool{}
	for _, f := range files {
		models[f.model] = true
	}
	var ids []string
	for id := range models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	build := func(id string, skip string) *baseline.Baseline {
		var runs []*suite.Run
		for _, f := range files {
			if f.model == id && f.path != skip {
				runs = append(runs, f.run)
			}
		}
		if len(runs) == 0 {
			return nil
		}
		b, err := baseline.Aggregate(id, "loo", runs)
		if err != nil {
			panic(err)
		}
		return b
	}
	short := map[string]string{report.Match: "✓", report.Suspect: "?", report.Mismatch: "✗", report.Mixed: "≈", report.NoBaseline: "-"}
	honestPass, honest, swapCaught, swaps := 0, 0, 0, 0
	fmt.Printf("%-24s %-6s %s\n", "run (true model)", "self", "claiming each model: verdict score | most likely")
	for _, f := range files {
		if !f.full {
			continue
		}
		bls := map[string]*baseline.Baseline{}
		for _, id := range ids {
			if b := build(id, f.path); b != nil {
				bls[id] = b
			}
		}
		if bls[f.model] == nil {
			continue
		}
		var cells []string
		self := ""
		for _, id := range ids {
			if bls[id] == nil {
				continue
			}
			rep := report.Build(f.run, id, bls)
			cell := fmt.Sprintf("%s%-3.0f", short[rep.Verdict], rep.Overall)
			if id == f.model {
				self = cell
				if os.Getenv("DETAIL") != "" && rep.Verdict != report.Match {
					for _, x := range rep.Findings {
						if x.Level == "bad" || x.Level == "warn" {
							fmt.Printf("    [%s] %s %s\n", f.model, x.Level, x.Text)
						}
					}
				}
				honest++
				if rep.Verdict == report.Match {
					honestPass++
				}
			} else {
				swaps++
				if rep.Verdict != report.Match {
					swapCaught++
				}
				cells = append(cells, abbrev(id)+":"+cell)
			}
		}
		rep := report.Build(f.run, f.model, bls)
		likely := ""
		for i, c := range rep.Likely {
			if i == 2 {
				break
			}
			likely += fmt.Sprintf(" %s %.0f%%", abbrev(c.Model), c.Prob*100)
		}
		fmt.Printf("%-24s %-6s %s |%s\n", strings.TrimSuffix(filepath.Base(f.path), ".json"), self, strings.Join(cells, " "), likely)
	}
	fmt.Printf("\nhonest runs judged consistent: %d/%d\nswaps caught (not consistent): %d/%d\n", honestPass, honest, swapCaught, swaps)
}

func abbrev(id string) string {
	r := strings.NewReplacer("claude-", "c-", "chatgpt-", "g-", "deepseek-flash-1017", "ds", "-5.5", "", "-5.2", "")
	return r.Replace(id)
}
