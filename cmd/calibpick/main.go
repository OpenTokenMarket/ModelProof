// calibpick reads calibration runs (runs/calib-<model>-N.json, made by
// dev/calib-runs.sh) and ranks the hard question levels by how well they
// tell the models apart: for every pair of models, how far apart their
// correct rates are, beyond what chance would give with this many tries.
//
//	go run ./cmd/calibpick [runs-dir]
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"modelproof/internal/suite"
)

type cell struct{ ok, n float64 }

func main() {
	dir := "runs"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	re := regexp.MustCompile(`^calib-(.+)-\d+\.json$`)
	paths, _ := filepath.Glob(filepath.Join(dir, "calib-*.json"))
	rates := map[string]map[string]*cell{} // key -> model -> tally
	var models []string
	seen := map[string]bool{}
	for _, p := range paths {
		m := re.FindStringSubmatch(filepath.Base(p))
		if m == nil {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			panic(err)
		}
		var run suite.Run
		if json.Unmarshal(b, &run) != nil {
			continue
		}
		if !seen[m[1]] {
			seen[m[1]] = true
			models = append(models, m[1])
		}
		for k, v := range run.Metrics {
			if !strings.HasPrefix(k, "iq2.") || v.Kind != suite.KindRate {
				continue
			}
			if rates[k] == nil {
				rates[k] = map[string]*cell{}
			}
			c := rates[k][m[1]]
			if c == nil {
				c = &cell{}
				rates[k][m[1]] = c
			}
			c.ok += v.Value * float64(v.N)
			c.n += float64(v.N)
		}
	}
	sort.Strings(models)
	type row struct {
		key  string
		sep  float64 // mean over pairs of the gap in standard errors, capped
		gap  float64 // mean absolute gap in correct rate
		best string
	}
	var rows []row
	for k, by := range rates {
		var sum, gsum, pairs float64
		bestGap, best := 0.0, ""
		for i, a := range models {
			for _, b := range models[i+1:] {
				ca, cb := by[a], by[b]
				if ca == nil || cb == nil || ca.n == 0 || cb.n == 0 {
					continue
				}
				pa, pb := (ca.ok+0.5)/(ca.n+1), (cb.ok+0.5)/(cb.n+1)
				se := math.Sqrt(pa*(1-pa)/ca.n + pb*(1-pb)/cb.n)
				z := math.Abs(pa-pb) / se
				sum += math.Min(z, 4)
				g := math.Abs(ca.ok/ca.n - cb.ok/cb.n)
				gsum += g
				pairs++
				if g > bestGap {
					bestGap, best = g, short(a)+"/"+short(b)
				}
			}
		}
		if pairs > 0 {
			rows = append(rows, row{k, sum / pairs, gsum / pairs, best})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].sep > rows[j].sep })
	fmt.Printf("%-18s %5s %5s ", "level", "sep", "gap")
	for _, m := range models {
		fmt.Printf("%7s", short(m))
	}
	fmt.Println("  widest pair")
	for _, r := range rows {
		fmt.Printf("%-18s %5.2f %5.2f ", r.key, r.sep, r.gap)
		for _, m := range models {
			if c := rates[r.key][m]; c != nil && c.n > 0 {
				fmt.Printf("%7.2f", c.ok/c.n)
			} else {
				fmt.Printf("%7s", "-")
			}
		}
		fmt.Printf("  %s\n", r.best)
	}
}

func short(id string) string {
	return strings.NewReplacer("claude-", "c-", "chatgpt-", "g-", "deepseek-flash-1017", "ds", "-5.5", "", "-5.2", "", "6.2-", "", "6.1-", "").Replace(id)
}
