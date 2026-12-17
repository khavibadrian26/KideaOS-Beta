// SPDX-License-Identifier: Apache-2.0

package system

import (
	"sync"
	"testing"
)

func TestCollectorSubscribeAndLogSeq(t *testing.T) {
	c := &Collector{
		subs:   make(map[chan SystemMetrics]struct{}),
		wakeCh: make(chan struct{}, 1),
	}

	if c.hasSubscribers() {
		t.Fatal("expected no subscribers initially")
	}

	ch := c.Subscribe()
	if !c.hasSubscribers() {
		t.Fatal("expected active subscriber after Subscribe")
	}
	select {
	case <-c.wakeCh:
	default:
		t.Fatal("expected wakeCh signal on first subscriber")
	}

	c.Unsubscribe(ch)
	if c.hasSubscribers() {
		t.Fatal("expected no subscribers after Unsubscribe")
	}

	seq0 := c.LogSeq()
	c.AddLog("INFO", "test", "entry one")
	c.AddLog("WARN", "test", "entry two")
	if got := c.LogSeq(); got != seq0+2 {
		t.Fatalf("expected LogSeq=%d, got %d", seq0+2, got)
	}
	if logs := c.GetLogs(); len(logs) != 2 {
		t.Fatalf("expected 2 log entries, got %d", len(logs))
	}
}

func TestCollectorConcurrentMetricsAccess(t *testing.T) {
	c := &Collector{
		hostname: "test-node",
		subs:     make(map[chan SystemMetrics]struct{}),
		wakeCh:   make(chan struct{}, 1),
	}
	c.sample()

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_ = c.GetMetrics()
				c.AddLog("INFO", "worker", "ping")
				_ = c.LogSeq()
			}
		}(i)
	}
	wg.Wait()

	if m := c.GetMetrics(); m.Hostname != "test-node" {
		t.Fatalf("unexpected hostname %q", m.Hostname)
	}
}
