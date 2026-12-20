package main

import (
	"context"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"sync/atomic"
	"time"
)

type snapshot struct {
	data    []byte
	created time.Time
}

var pending atomic.Pointer[snapshot]
var recent atomic.Pointer[snapshot]
var writes = promauto.NewCounter(prometheus.CounterOpts{Name: "pulse_redis_writes_total", Help: "Successful Redis snapshots"})
var failures = promauto.NewCounter(prometheus.CounterOpts{Name: "pulse_redis_errors_total", Help: "Failed Redis snapshots"})
var hits = promauto.NewCounter(prometheus.CounterOpts{Name: "pulse_local_hits_total", Help: "Local reads"})

func save(data []byte) {
	s := &snapshot{data, time.Now()}
	recent.Store(s)
	pending.Store(s)
}

// Only the latest result is required. Retry failed writes unless superseded.
func flush() {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		s := pending.Swap(nil)
		if s == nil || time.Since(s.created) >= time.Minute {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		err := cache.Set(ctx, "pulse:last", s.data, time.Minute-time.Since(s.created)).Err()
		cancel()
		if err != nil {
			failures.Inc()
			pending.CompareAndSwap(nil, s)
		} else {
			writes.Inc()
		}
	}
}
