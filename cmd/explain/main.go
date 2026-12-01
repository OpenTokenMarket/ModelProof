// explain shows which metrics separate two models for a run (tuning aid).
//
//	go run ./cmd/explain run.json modelA modelB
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
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var run suite.Run
	if err := json.Unmarshal(b, &run); err != nil {
		panic(err)
	}
	bls, err := baseline.Load("")
	if err != nil {
		panic(err)
	}
	for _, c := range report.Explain(&run, bls, os.Args[2], os.Args[3]) {
		m := run.Metrics[c.Key]
		fmt.Printf("%+7.2f  %-26s run=%.3f n=%d  %s=%.3f  %s=%.3f\n", c.Delta, c.Key, m.Value, m.N,
			os.Args[2], bls[os.Args[2]].Metrics[c.Key].Mean, os.Args[3], bls[os.Args[3]].Metrics[c.Key].Mean)
	}
}
