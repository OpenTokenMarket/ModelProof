package suite

import "testing"

func TestEstimateByDim(t *testing.T) {
	for _, tier := range []Tier{Quick, Standard, Deep} {
		r := &Runner{Tier: tier, Seed: 1}
		by := r.EstimateByDim()
		var sum Estimate
		for _, d := range AllDims {
			e, ok := by[d]
			if !ok || e.Calls == 0 {
				t.Fatalf("%s: no jobs for %s", tier, d)
			}
			sum.Calls += e.Calls
			sum.Seconds += e.Seconds
		}
		all := r.Estimate()
		if all.Calls != sum.Calls {
			t.Fatalf("%s: %d calls, by dim %d", tier, all.Calls, sum.Calls)
		}
		only := (&Runner{Tier: tier, Seed: 1, Dims: []string{DimSafety}}).Estimate()
		if only.Calls != by[DimSafety].Calls {
			t.Fatalf("safety only: %d vs %d", only.Calls, by[DimSafety].Calls)
		}
		t.Logf("%s: %+v total %.0fs", tier, by, all.Seconds)
	}
}
