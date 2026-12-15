// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"kidead/internal/helperproto"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeCredGetter struct {
	cred PeerCred
	err  error
}

func (f fakeCredGetter) GetPeerCred(conn net.Conn) (PeerCred, error) {
	return f.cred, f.err
}

type fakeAuditLogger struct {
	mu      sync.Mutex
	entries []AuditEntry
}

func (a *fakeAuditLogger) Log(entry AuditEntry) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, entry)
}

func (a *fakeAuditLogger) Snapshot() []AuditEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]AuditEntry, len(a.entries))
	copy(out, a.entries)
	return out
}

type fakeExecutor struct {
	mu          sync.Mutex
	calls       []string
	blockCh     chan struct{}
	enteredCh   chan struct{}
	rebootErr   error
	restartErr  error
	pingVersion string
}

func (f *fakeExecutor) record(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, name)
}

func (f *fakeExecutor) waitIfBlocked(ctx context.Context) error {
	if f.enteredCh != nil {
		select {
		case f.enteredCh <- struct{}{}:
		default:
		}
	}
	if f.blockCh == nil {
		return nil
	}
	select {
	case <-f.blockCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *fakeExecutor) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *fakeExecutor) Ping(ctx context.Context) (helperproto.PingData, error) {
	f.record("ping")
	if err := f.waitIfBlocked(ctx); err != nil {
		return helperproto.PingData{}, err
	}
	v := f.pingVersion
	if v == "" {
		v = "0.3.0"
	}
	return helperproto.PingData{Version: v, Commit: "test", ServerTime: "2026-12-15T00:00:00Z"}, nil
}

func (f *fakeExecutor) PrivilegedInfo(ctx context.Context) (helperproto.PrivilegedInfoData, error) {
	f.record("privileged")
	return helperproto.PrivilegedInfoData{Version: "0.3.0", Commit: "test", UptimeSeconds: 120, RunningAsRoot: true, EffectiveUID: 0}, nil
}

func (f *fakeExecutor) Reboot(ctx context.Context) (helperproto.PowerResult, error) {
	f.record("reboot")
	if f.rebootErr != nil {
		return helperproto.PowerResult{}, f.rebootErr
	}
	return helperproto.PowerResult{Action: "reboot", Scheduled: true, DelaySeconds: 2}, nil
}

func (f *fakeExecutor) Shutdown(ctx context.Context) (helperproto.PowerResult, error) {
	f.record("shutdown")
	return helperproto.PowerResult{Action: "shutdown", Scheduled: true, DelaySeconds: 2}, nil
}

func (f *fakeExecutor) RestartService(ctx context.Context, unit string) (helperproto.ServiceRestartResult, error) {
	f.record("restart:" + unit)
	if f.restartErr != nil {
		return helperproto.ServiceRestartResult{}, f.restartErr
	}
	return helperproto.ServiceRestartResult{Unit: unit, Restarted: true, Scheduled: unit == helperproto.UnitKidead}, nil
}

func sendHalfCloseRequest(t *testing.T, h *Handler, payload string) (helperproto.Response, bool) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		conn, err := ln.Accept()
		if err == nil {
			h.HandleConn(context.Background(), conn)
		}
	}()

	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tc := c.(*net.TCPConn)
	if payload != "" {
		_, _ = io.WriteString(tc, payload)
	}
	_ = tc.CloseWrite()

	raw, _ := io.ReadAll(io.LimitReader(tc, helperproto.MaxResponseBytes))
	<-srvDone
	if len(bytes.TrimSpace(raw)) == 0 {
		return helperproto.Response{}, false
	}
	var resp helperproto.Response
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("invalid helper response %q: %v", raw, err)
	}
	return resp, true
}

func TestHandlerRejectsUnauthorizedPeerUID(t *testing.T) {
	audit := &fakeAuditLogger{}
	exec := &fakeExecutor{}
	h := NewHandler(HandlerConfig{
		AllowedUIDs: map[uint32]bool{0: true, 999: true},
		CredGetter:  fakeCredGetter{cred: PeerCred{UID: 1001, GID: 1001, PID: 4242}},
		Executor:    exec,
		Audit:       audit,
	})

	resp, gotBody := sendHalfCloseRequest(t, h, `{"action":"helper.ping"}`)
	if gotBody {
		t.Fatalf("expected immediate silent close without response, got %+v", resp)
	}
	if len(exec.Calls()) != 0 {
		t.Fatalf("executor must not run for unauthorized UID, got %v", exec.Calls())
	}
	entries := audit.Snapshot()
	if len(entries) != 1 || entries[0].Action != "auth.reject" || entries[0].PeerUID != 1001 || entries[0].OK {
		t.Fatalf("unexpected audit entries: %+v", entries)
	}
}

func TestHandlerRejectsCredError(t *testing.T) {
	audit := &fakeAuditLogger{}
	h := NewHandler(HandlerConfig{
		AllowedUIDs: map[uint32]bool{999: true},
		CredGetter:  fakeCredGetter{err: errors.New("so_peercred failure")},
		Executor:    &fakeExecutor{},
		Audit:       audit,
	})
	_, gotBody := sendHalfCloseRequest(t, h, `{"action":"helper.ping"}`)
	if gotBody {
		t.Fatal("expected silent close on credential read error")
	}
	entries := audit.Snapshot()
	if len(entries) != 1 || entries[0].Action != "auth.reject" {
		t.Fatalf("unexpected audit: %+v", entries)
	}
}

func TestHandlerAllowlistActionsAndAudit(t *testing.T) {
	audit := &fakeAuditLogger{}
	exec := &fakeExecutor{}
	h := NewHandler(HandlerConfig{
		AllowedUIDs: map[uint32]bool{0: true, 998: true},
		CredGetter:  fakeCredGetter{cred: PeerCred{UID: 998, PID: 123}},
		Executor:    exec,
		Audit:       audit,
	})

	cases := []struct {
		payload string
		summary string
	}{
		{`{"action":"helper.ping"}`, "-"},
		{`{"action":"system.info.privileged"}`, "-"},
		{`{"action":"power.reboot"}`, "-"},
		{`{"action":"power.shutdown"}`, "-"},
		{`{"action":"service.restart","params":{"unit":"kidead"}}`, "unit=kidead"},
		{`{"action":"service.restart","params":{"unit":"smbd"}}`, "unit=smbd"},
	}

	for _, tc := range cases {
		resp, ok := sendHalfCloseRequest(t, h, tc.payload)
		if !ok || !resp.OK || resp.Error != "" {
			t.Fatalf("payload %s failed: ok=%v resp=%+v", tc.payload, ok, resp)
		}
	}

	entries := audit.Snapshot()
	if len(entries) != len(cases) {
		t.Fatalf("audit count mismatch: got %d want %d", len(entries), len(cases))
	}
	for i, e := range entries {
		if !e.OK || e.PeerUID != 998 || e.ParamSummary != cases[i].summary {
			t.Fatalf("unexpected audit entry %d: %+v", i, e)
		}
	}
}

func TestHandlerValidationAndTimeout(t *testing.T) {
	audit := &fakeAuditLogger{}
	block := make(chan struct{})
	exec := &fakeExecutor{blockCh: block}
	h := NewHandler(HandlerConfig{
		AllowedUIDs:   map[uint32]bool{998: true},
		CredGetter:    fakeCredGetter{cred: PeerCred{UID: 998, PID: 77}},
		Executor:      exec,
		Audit:         audit,
		ActionTimeout: 40 * time.Millisecond,
	})

	resp, ok := sendHalfCloseRequest(t, h, `{"action":"service.restart","params":{"unit":"kidead;reboot"}}`)
	if !ok || resp.OK || !strings.Contains(resp.Error, "unit layanan tidak diizinkan") {
		t.Fatalf("expected invalid unit error, got %+v", resp)
	}

	resp, ok = sendHalfCloseRequest(t, h, `{"action":"helper.ping"}`)
	close(block)
	if !ok || resp.OK || !strings.Contains(resp.Error, context.DeadlineExceeded.Error()) {
		t.Fatalf("expected timeout error, got %+v", resp)
	}
}

func TestHandlerConcurrencyLimitAndRateLimit(t *testing.T) {
	block := make(chan struct{})
	entered := make(chan struct{}, 2)
	exec := &fakeExecutor{blockCh: block, enteredCh: entered}
	h := NewHandler(HandlerConfig{
		AllowedUIDs:   map[uint32]bool{998: true},
		CredGetter:    fakeCredGetter{cred: PeerCred{UID: 998, PID: 88}},
		Executor:      exec,
		Audit:         &fakeAuditLogger{},
		MaxConcurrent: 2,
		ActionTimeout: 2 * time.Second,
		RateLimiter:   NewRateLimiter(50, time.Minute),
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var wg sync.WaitGroup
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func(conn net.Conn) {
				defer wg.Done()
				h.HandleConn(context.Background(), conn)
			}(c)
		}
	}()

	// Fill both concurrency slots.
	conns := make([]net.Conn, 2)
	for i := 0; i < 2; i++ {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		conns[i] = c
		_, _ = io.WriteString(c, `{"action":"helper.ping"}`)
		_ = c.(*net.TCPConn).CloseWrite()
	}
	<-entered
	<-entered

	// 3rd concurrent request must fail immediately without blocking.
	third, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(third, `{"action":"helper.ping"}`)
	_ = third.(*net.TCPConn).CloseWrite()
	raw3, _ := io.ReadAll(third)
	_ = third.Close()

	var resp3 helperproto.Response
	if err := json.Unmarshal(raw3, &resp3); err != nil || resp3.OK || !strings.Contains(resp3.Error, "sibuk") {
		close(block)
		t.Fatalf("expected concurrency rejection, got %q (%v)", raw3, err)
	}

	close(block)
	for _, c := range conns {
		raw, _ := io.ReadAll(c)
		_ = c.Close()
		var r helperproto.Response
		if err := json.Unmarshal(raw, &r); err != nil || !r.OK {
			t.Fatalf("expected blocked conn success after release, got %q (%v)", raw, err)
		}
	}
	_ = ln.Close()
	wg.Wait()

	// Verify per-UID rate limiter.
	rlH := NewHandler(HandlerConfig{
		AllowedUIDs: map[uint32]bool{998: true},
		CredGetter:  fakeCredGetter{cred: PeerCred{UID: 998}},
		Executor:    &DryRunExecutor{},
		Audit:       &fakeAuditLogger{},
		RateLimiter: NewRateLimiter(2, time.Minute),
	})
	for i := 0; i < 2; i++ {
		r, ok := sendHalfCloseRequest(t, rlH, `{"action":"helper.ping"}`)
		if !ok || !r.OK {
			t.Fatalf("expected request %d to pass rate limit, got %+v", i, r)
		}
	}
	r3, ok := sendHalfCloseRequest(t, rlH, `{"action":"helper.ping"}`)
	if !ok || r3.OK || !strings.Contains(r3.Error, "terlalu banyak") {
		t.Fatalf("expected rate limit rejection on 3rd request, got %+v", r3)
	}
}

func TestDryRunAndAuditLogger(t *testing.T) {
	var buf bytes.Buffer
	audit := NewStderrAuditLogger(&buf)
	h := NewHandler(HandlerConfig{
		AllowedUIDs: map[uint32]bool{1000: true},
		CredGetter:  fakeCredGetter{cred: PeerCred{UID: 1000, PID: 1}},
		Executor:    &DryRunExecutor{},
		Audit:       audit,
		DryRun:      true,
	})

	resp, ok := sendHalfCloseRequest(t, h, `{"action":"power.reboot"}`)
	if !ok || !resp.OK {
		t.Fatalf("dry-run reboot failed: %+v", resp)
	}
	if !strings.Contains(buf.String(), `"action":"power.reboot"`) || !strings.Contains(buf.String(), `"dryRun":true`) {
		t.Fatalf("unexpected audit log line: %s", buf.String())
	}
}
