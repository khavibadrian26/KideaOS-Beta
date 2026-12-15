// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"encoding/json"
	"io"
	"os"
	"sync"
	"time"
)

// AuditEntry records one privileged helper connection/action outcome without secrets.
type AuditEntry struct {
	Timestamp    time.Time `json:"timestamp"`
	PeerUID      uint32    `json:"peerUid"`
	PeerPID      int32     `json:"peerPid"`
	Action       string    `json:"action"`
	ParamSummary string    `json:"paramSummary"`
	OK           bool      `json:"ok"`
	Error        string    `json:"error,omitempty"`
	DryRun       bool      `json:"dryRun,omitempty"`
	DurationMS   int64     `json:"durationMs"`
}

// AuditLogger abstracts audit emission so a SQLite sink can replace stderr later.
type AuditLogger interface {
	Log(entry AuditEntry)
}

// StderrAuditLogger writes one structured JSON audit record per line to stderr (journald).
type StderrAuditLogger struct {
	mu  sync.Mutex
	out io.Writer
}

// NewStderrAuditLogger constructs an AuditLogger writing to out (defaults to os.Stderr).
func NewStderrAuditLogger(out io.Writer) *StderrAuditLogger {
	if out == nil {
		out = os.Stderr
	}
	return &StderrAuditLogger{out: out}
}

func (l *StderrAuditLogger) Log(entry AuditEntry) {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.out.Write(append(raw, '\n'))
}
