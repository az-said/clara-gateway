// Package ratelimit is a token-bucket per key for clara-gateway (§4.1).
package ratelimit

import (
	"sync"
	"time"
)

// Window allows n events per key per period.
type Window struct {
	mu     sync.Mutex
	n      int
	period time.Duration
	hits   map[string][]time.Time
	now    func() time.Time
}

func New(n int, period time.Duration) *Window {
	if n <= 0 {
		n = 120
	}
	if period <= 0 {
		period = time.Minute
	}
	return &Window{n: n, period: period, hits: map[string][]time.Time{}, now: time.Now}
}

func (w *Window) Allow(key string) bool {
	if w == nil {
		return true
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	cut := now.Add(-w.period)
	cur := w.hits[key]
	alive := cur[:0]
	for _, t := range cur {
		if t.After(cut) {
			alive = append(alive, t)
		}
	}
	if len(alive) >= w.n {
		w.hits[key] = alive
		return false
	}
	w.hits[key] = append(alive, now)
	return true
}
