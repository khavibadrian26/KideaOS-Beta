// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"kidead/internal/helperproto"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLinuxUnixSocketPermissionsAndPeerCred(t *testing.T) {
	// Unix domain socket paths have ~108 byte limit; keep root temp short.
	base, err := os.MkdirTemp("", "kidea-h-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)

	sockDir := filepath.Join(base, "run")
	sockPath := filepath.Join(sockDir, "helper.sock")

	ln, _, err := ListenUnixSocket(sockPath, "")
	if err != nil {
		t.Fatal(err)
	}

	dirInfo, err := os.Stat(sockDir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o750 {
		_ = ln.Close()
		t.Fatalf("socket dir perm = %04o, want 0750", perm)
	}
	sockInfo, err := os.Stat(sockPath)
	if err != nil {
		t.Fatal(err)
	}
	if sockInfo.Mode()&os.ModeSocket == 0 || sockInfo.Mode().Perm() != 0o660 {
		_ = ln.Close()
		t.Fatalf("socket mode = %v, want mode socket with 0660", sockInfo.Mode())
	}

	uid := uint32(os.Getuid())
	audit := &fakeAuditLogger{}
	h := NewHandler(HandlerConfig{
		AllowedUIDs: map[uint32]bool{uid: true},
		CredGetter:  LinuxPeerCredGetter{},
		Executor:    &DryRunExecutor{},
		Audit:       audit,
		DryRun:      true,
	})

	ctx, cancel := context.WithCancel(context.Background())
	srvDone := make(chan error, 1)
	go func() {
		srvDone <- Serve(ctx, ln, sockPath, h)
	}()

	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sockPath, Net: "unix"})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	_, _ = io.WriteString(conn, `{"action":"helper.ping"}`)
	_ = conn.CloseWrite()
	raw, _ := io.ReadAll(conn)
	_ = conn.Close()

	var resp helperproto.Response
	if err := json.Unmarshal(bytes.TrimSpace(raw), &resp); err != nil || !resp.OK {
		cancel()
		t.Fatalf("unix socket ping failed: raw=%q err=%v", raw, err)
	}

	// Reject a second handler where the current UID is not allowed.
	cancel()
	<-srvDone

	denySock := filepath.Join(base, "deny.sock")
	ln2, _, err := ListenUnixSocket(denySock, "")
	if err != nil {
		t.Fatal(err)
	}
	denyAudit := &fakeAuditLogger{}
	hDeny := NewHandler(HandlerConfig{
		AllowedUIDs: map[uint32]bool{uid + 9999: true},
		CredGetter:  LinuxPeerCredGetter{},
		Executor:    &DryRunExecutor{},
		Audit:       denyAudit,
		DryRun:      true,
	})
	ctx2, cancel2 := context.WithCancel(context.Background())
	srvDone2 := make(chan error, 1)
	go func() {
		srvDone2 <- Serve(ctx2, ln2, denySock, hDeny)
	}()

	c2, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: denySock, Net: "unix"})
	if err != nil {
		cancel2()
		t.Fatal(err)
	}
	_ = c2.SetDeadline(time.Now().Add(2 * time.Second))
	_, _ = io.WriteString(c2, `{"action":"helper.ping"}`)
	_ = c2.CloseWrite()
	raw2, readErr := io.ReadAll(c2)
	_ = c2.Close()
	cancel2()
	<-srvDone2

	if len(bytes.TrimSpace(raw2)) != 0 || (readErr != nil && !errors.Is(readErr, io.EOF)) {
		// On Linux AF_UNIX, closing immediately returns EOF (or ECONNRESET if unread).
		t.Logf("unauthorized peer read returned: bytes=%d err=%v", len(raw2), readErr)
	}
	if len(bytes.TrimSpace(raw2)) != 0 {
		t.Fatalf("unauthorized Unix peer must not receive a response, got %q", raw2)
	}
	entries := denyAudit.Snapshot()
	if len(entries) != 1 || entries[0].Action != "auth.reject" || entries[0].PeerUID != uid {
		t.Fatalf("expected auth.reject audit for uid %d, got %+v", uid, entries)
	}
}

func TestLinuxListenRejectsNonSocketFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "not-a-socket")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ListenUnixSocket(p, ""); err == nil {
		t.Fatal("expected error when socket path points to regular file")
	}
}
