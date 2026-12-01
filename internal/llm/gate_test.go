package llm

import (
	"context"
	"testing"
	"time"
)

func TestGateAdapts(t *testing.T) {
	g := NewGate(8)
	ctx := context.Background()
	for range 8 {
		if err := g.Acquire(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// a burst of busy answers is one cut
	for range 8 {
		g.Release(true, false)
	}
	if g.Limit() != 4 || g.Lowest() != 4 {
		t.Fatalf("after burst: limit %d lowest %d, want 4 4", g.Limit(), g.Lowest())
	}
	// successes climb back one step per limit-many answers, up to the max
	for range 200 {
		_ = g.Acquire(ctx)
		g.Release(false, true)
	}
	if g.Limit() != 8 || g.Lowest() != 4 {
		t.Fatalf("after successes: limit %d lowest %d, want 8 4", g.Limit(), g.Lowest())
	}
	// failures that are not busy leave the cap alone
	_ = g.Acquire(ctx)
	g.Release(false, false)
	if g.Limit() != 8 {
		t.Fatalf("plain failure moved the cap to %d", g.Limit())
	}
}

func TestGateWaitsAndCancels(t *testing.T) {
	g := NewGate(1)
	ctx := context.Background()
	_ = g.Acquire(ctx)
	got := make(chan error, 1)
	go func() { got <- g.Acquire(ctx) }()
	select {
	case <-got:
		t.Fatal("second call did not wait")
	case <-time.After(50 * time.Millisecond):
	}
	g.Release(false, true)
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	if err := g.Acquire(cctx); err == nil {
		t.Fatal("acquire past a full gate should fail when the context ends")
	}
}
