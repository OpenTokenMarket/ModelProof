package llm

import (
	"context"
	"sync"
	"time"
)

// Gate caps how many calls run at once and adapts to the endpoint: a busy
// answer (429/529) halves the cap, a run of successes raises it by one, up
// to the maximum the user chose. Sellers that limit concurrency are then
// measured at the pace they allow instead of failing every extra call.
type Gate struct {
	mu      sync.Mutex
	max     int
	limit   int
	inUse   int
	okRun   int
	lastCut time.Time
	wake    chan struct{}
	low     int // lowest cap reached
}

// NewGate allows up to n calls at once.
func NewGate(n int) *Gate {
	n = max(n, 1)
	return &Gate{max: n, limit: n, low: n, wake: make(chan struct{})}
}

// Acquire waits for a free slot.
func (g *Gate) Acquire(ctx context.Context) error {
	for {
		g.mu.Lock()
		if g.inUse < g.limit {
			g.inUse++
			g.mu.Unlock()
			return nil
		}
		wake := g.wake
		g.mu.Unlock()
		select {
		case <-wake:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Release frees a slot; busy says the endpoint answered 429/529, ok that
// the call got an answer. It reports whether calling less often can still
// help: false once the cap was already one call at a time.
func (g *Gate) Release(busy, ok bool) (canSlow bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.inUse--
	canSlow = g.limit > 1 || time.Since(g.lastCut) < time.Second
	defer func() {
		close(g.wake)
		g.wake = make(chan struct{})
	}()
	switch {
	case busy:
		g.okRun = 0
		// One burst of 429s is one signal: cut at most once a second.
		if time.Since(g.lastCut) >= time.Second && g.limit > 1 {
			g.limit = max(1, g.limit/2)
			g.lastCut = time.Now()
			g.low = min(g.low, g.limit)
		}
	case ok:
		g.okRun++
		if g.okRun >= g.limit && g.limit < g.max {
			g.limit++
			g.okRun = 0
		}
	}
	return canSlow
}

// Limit is the current cap.
func (g *Gate) Limit() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.limit
}

// Lowest is the lowest cap the gate fell to.
func (g *Gate) Lowest() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.low
}
