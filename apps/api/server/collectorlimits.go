package server

import (
	"context"
	"sync"
	"time"
)

type collectorLimits struct {
	perMinute   int
	concurrency int
	budget      int
	maxWait     time.Duration
}

type callGate struct {
	slots    chan struct{}
	interval time.Duration
	mu       sync.Mutex
	next     time.Time
	active   int
	peak     int
}

func newCallGate(limits collectorLimits) *callGate {
	return &callGate{slots: make(chan struct{}, limits.concurrency), interval: time.Minute / time.Duration(limits.perMinute)}
}

func (g *callGate) enter(ctx context.Context, now func() time.Time, sleep func(context.Context, time.Duration) error) error {
	select {
	case g.slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	g.mu.Lock()
	at := now()
	if g.next.Before(at) {
		g.next = at
	}
	wait := g.next.Sub(at)
	g.next = g.next.Add(g.interval)
	g.mu.Unlock()
	if wait > 0 {
		if err := sleep(ctx, wait); err != nil {
			<-g.slots
			return err
		}
	}
	g.mu.Lock()
	g.active++
	g.peak = max(g.peak, g.active)
	g.mu.Unlock()
	return nil
}

func (g *callGate) leave() {
	g.mu.Lock()
	g.active--
	g.mu.Unlock()
	<-g.slots
}

func (g *callGate) highest() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.peak
}

func (g *callGate) idle(at time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.active == 0 && len(g.slots) == 0 && !g.next.After(at)
}
