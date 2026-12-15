// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"sync"
	"time"
)

// RateLimiter implements a simple per-UID sliding window limit.
type RateLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	now    func() time.Time
	hits   map[uint32][]time.Time
}

func NewRateLimiter(max int, window time.Duration) *RateLimiter {
	if max <= 0 {
		max = 20
	}
	if window <= 0 {
		window = 10 * time.Second
	}
	return &RateLimiter{
		max:    max,
		window: window,
		now:    time.Now,
		hits:   make(map[uint32][]time.Time),
	}
}

func (r *RateLimiter) Allow(uid uint32) bool {
	if r == nil {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	cutoff := now.Add(-r.window)
	prev := r.hits[uid]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= r.max {
		r.hits[uid] = kept
		return false
	}
	kept = append(kept, now)
	r.hits[uid] = kept
	return true
}
