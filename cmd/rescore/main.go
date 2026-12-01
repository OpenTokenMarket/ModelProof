// rescore rebuilds a report from a saved run or report JSON (no API calls),
// for checking scoring changes against real data.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"modelproof/internal/baseline"
	"modelproof/internal/report"
	"modelproof/internal/suite"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: rescore <claimed-model> <run-or-report.json>...")
		os.Exit(2)
	}
	bls, err := baseline.Load("")
	if err != nil {
		panic(err)
	}
	for _, f := range os.Args[2:] {
		b, err := os.ReadFile(f)
		if err != nil {
			panic(err)
		}
		var wrap struct {
			Run *suite.Run `json:"run"`
		}
		_ = json.Unmarshal(b, &wrap)
		run := wrap.Run
		if run == nil {
			run = &suite.Run{}
			if err := json.Unmarshal(b, run); err != nil {
				panic(err)
			}
		}
		rep := report.Build(run, os.Args[1], bls)
		fmt.Printf("%s: %s %v\n", f, rep.VerdictText, rep.Overall)
		if os.Getenv("BRIEF") == "" {
			for _, d := range rep.Dims {
				fmt.Printf("   %s %v\n", d.Label, d.Score)
			}
		}
		if os.Getenv("BRIEF") == "" {
			for _, x := range rep.Findings {
				fmt.Printf("   %s %s\n", x.Level, x.Text)
			}
		}
		fmt.Print("   most similar:")
		for i, s := range rep.Similar {
			if i == 3 {
				break
			}
			fmt.Printf(" %s %.0f", s.Model, s.Score)
		}
		fmt.Println()
	}
}
