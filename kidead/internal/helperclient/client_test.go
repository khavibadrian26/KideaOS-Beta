// SPDX-License-Identifier: Apache-2.0

package helperclient

import (
	"context"
	"errors"
	"kidead/internal/helper"
	"kidead/internal/helperproto"
	"net"
	"path/filepath"
	"strings"
	"testing"
)

type staticCredGetter struct{ uid uint32 }

func (s staticCredGetter) GetPeerCred(net.Conn) (helper.PeerCred, error) {
	return helper.PeerCred{UID: s.uid, PID: 101}, nil
}

func TestUnixClientMissingSocketReturnsErrUnavailable(t *testing.T) {
	c := New(filepath.Join(t.TempDir(), "does-not-exist.sock"))
	if c.Available(context.Background()) {
		t.Fatal("expected Available() == false for missing socket")
	}
	if _, err := c.Ping(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
	if _, err := c.Reboot(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on Reboot, got %v", err)
	}
}

func TestUnixClientTypedRoundTripWithDryRunHandler(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	h := helper.NewHandler(helper.HandlerConfig{
		AllowedUIDs: map[uint32]bool{998: true},
		CredGetter:  staticCredGetter{uid: 998},
		Executor:    &helper.DryRunExecutor{},
		DryRun:      true,
	})

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go h.HandleConn(context.Background(), conn)
		}
	}()

	c := New("")
	c.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", ln.Addr().String())
	}

	ctx := context.Background()
	if !c.Available(ctx) {
		t.Fatal("expected Available() == true")
	}

	ping, err := c.Ping(ctx)
	if err != nil || ping.Version == "" {
		t.Fatalf("Ping failed: %+v, err=%v", ping, err)
	}

	info, err := c.PrivilegedInfo(ctx)
	if err != nil || info.Version == "" {
		t.Fatalf("PrivilegedInfo failed: %+v, err=%v", info, err)
	}

	reb, err := c.Reboot(ctx)
	if err != nil || reb.Action != "reboot" || reb.DelaySeconds != 2 {
		t.Fatalf("Reboot failed: %+v, err=%v", reb, err)
	}

	sht, err := c.Shutdown(ctx)
	if err != nil || sht.Action != "shutdown" {
		t.Fatalf("Shutdown failed: %+v, err=%v", sht, err)
	}

	rst, err := c.RestartService(ctx, helperproto.UnitKidead)
	if err != nil || rst.Unit != "kidead" {
		t.Fatalf("RestartService failed: %+v, err=%v", rst, err)
	}

	if _, err := c.RestartService(ctx, "nginx"); err == nil || !strings.Contains(err.Error(), "unit layanan tidak diizinkan") {
		t.Fatalf("expected invalid unit error, got %v", err)
	}
}

func TestUnixClientRejectedPeerCloseReturnsErrUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	h := helper.NewHandler(helper.HandlerConfig{
		AllowedUIDs: map[uint32]bool{998: true},
		CredGetter:  staticCredGetter{uid: 1001},
		Executor:    &helper.DryRunExecutor{},
		DryRun:      true,
	})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go h.HandleConn(context.Background(), conn)
		}
	}()

	c := New("")
	c.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", ln.Addr().String())
	}

	if _, err := c.Ping(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on immediate peer rejection, got %v", err)
	}
}
