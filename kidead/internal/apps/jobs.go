// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const (
	maxJobHistoryEvents = 200
	maxRetainedJobs     = 50
)

type AppJob struct {
	mu          sync.Mutex
	snapshot    AppJobSnapshot
	history     []AppJobEvent
	subscribers map[chan AppJobEvent]bool
	done        bool
}

type JobManager struct {
	mu    sync.RWMutex
	jobs  map[string]*AppJob
	order []string
}

func NewJobManager() *JobManager {
	return &JobManager{
		jobs: make(map[string]*AppJob),
	}
}

func newJobID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return "job-" + time.Now().Format("20060102150405") + "-" + hex.EncodeToString(b[:])
}

func (jm *JobManager) StartJob(appID, action string) AppJobSnapshot {
	id := newJobID()
	now := time.Now().UTC().Format(time.RFC3339)
	job := &AppJob{
		snapshot: AppJobSnapshot{
			JobID:     id,
			AppID:     appID,
			Action:    action,
			Status:    "running",
			Phase:     "queued",
			Percent:   0,
			StartedAt: now,
		},
		subscribers: make(map[chan AppJobEvent]bool),
	}

	jm.mu.Lock()
	jm.jobs[id] = job
	jm.order = append(jm.order, id)
	for len(jm.order) > maxRetainedJobs {
		oldestID := jm.order[0]
		jm.order = jm.order[1:]
		if old, ok := jm.jobs[oldestID]; ok {
			old.mu.Lock()
			finished := old.done
			old.mu.Unlock()
			if finished {
				delete(jm.jobs, oldestID)
			} else {
				jm.order = append(jm.order, oldestID)
				break
			}
		}
	}
	snap := job.snapshot
	jm.mu.Unlock()
	return snap
}

func (jm *JobManager) Publish(jobID string, ev AppJobEvent) {
	jm.mu.RLock()
	job, ok := jm.jobs[jobID]
	jm.mu.RUnlock()
	if !ok {
		return
	}

	job.mu.Lock()
	ev.JobID = job.snapshot.JobID
	ev.AppID = job.snapshot.AppID
	ev.Action = job.snapshot.Action
	if ev.Status == "" {
		ev.Status = "running"
	}
	if ev.Timestamp == "" {
		ev.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	if ev.ResolvedPort > 0 {
		job.snapshot.ResolvedPort = ev.ResolvedPort
	}
	if ev.Phase != "" {
		job.snapshot.Phase = ev.Phase
	}
	if ev.Percent > job.snapshot.Percent {
		job.snapshot.Percent = ev.Percent
	}
	if ev.Error != "" {
		job.snapshot.Error = ev.Error
	}
	job.snapshot.Status = ev.Status

	job.history = append(job.history, ev)
	if len(job.history) > maxJobHistoryEvents {
		job.history = job.history[len(job.history)-maxJobHistoryEvents:]
	}

	terminal := ev.Status == "done" || ev.Status == "error"
	if terminal {
		job.snapshot.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		if ev.Status == "done" {
			job.snapshot.Percent = 100
		}
		job.done = true
	}

	for ch := range job.subscribers {
		select {
		case ch <- ev:
		default:
			// Drop intermediate log tick if subscriber buffer is saturated; keep latest updates flowing.
		}
		if terminal {
			close(ch)
			delete(job.subscribers, ch)
		}
	}
	job.mu.Unlock()
}

func (jm *JobManager) Subscribe(jobID string) (history []AppJobEvent, ch <-chan AppJobEvent, done bool, unsubscribe func(), ok bool) {
	jm.mu.RLock()
	job, exists := jm.jobs[jobID]
	jm.mu.RUnlock()
	if !exists {
		return nil, nil, false, func() {}, false
	}

	job.mu.Lock()
	defer job.mu.Unlock()

	history = make([]AppJobEvent, len(job.history))
	copy(history, job.history)
	if job.done {
		return history, nil, true, func() {}, true
	}

	sub := make(chan AppJobEvent, 64)
	job.subscribers[sub] = true
	unsub := func() {
		job.mu.Lock()
		if job.subscribers[sub] {
			delete(job.subscribers, sub)
			close(sub)
		}
		job.mu.Unlock()
	}
	return history, sub, false, unsub, true
}

func (jm *JobManager) Get(jobID string) (AppJobSnapshot, bool) {
	jm.mu.RLock()
	job, ok := jm.jobs[jobID]
	jm.mu.RUnlock()
	if !ok {
		return AppJobSnapshot{}, false
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	return job.snapshot, true
}

func (jm *JobManager) List() []AppJobSnapshot {
	jm.mu.RLock()
	ids := append([]string(nil), jm.order...)
	jm.mu.RUnlock()

	out := make([]AppJobSnapshot, 0, len(ids))
	for i := len(ids) - 1; i >= 0; i-- {
		if snap, ok := jm.Get(ids[i]); ok {
			out = append(out, snap)
		}
	}
	return out
}
