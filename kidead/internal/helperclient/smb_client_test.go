// SPDX-License-Identifier: Apache-2.0

package helperclient

import (
	"context"
	"errors"
	"kidead/internal/helper"
	"kidead/internal/helperproto"
	"net"
	"path/filepath"
	"testing"
)

func TestUnixClientSMBRoundTripAndUnavailable(t *testing.T) {
	ctx := context.Background()

	missing := New(filepath.Join(t.TempDir(), "missing.sock"))
	if _, err := missing.SMBStatus(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on SMBStatus, got %v", err)
	}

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
			conn, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go h.HandleConn(ctx, conn)
		}
	}()

	c := New("")
	c.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", ln.Addr().String())
	}

	st, err := c.SMBStatus(ctx)
	if err != nil {
		t.Fatalf("SMBStatus failed: %v", err)
	}
	if st.Installed {
		t.Fatalf("expected DryRunExecutor Installed=false, got true")
	}

	syncRes, err := c.SMBSync(ctx, helperproto.SMBSyncParams{
		Shares: []helperproto.SMBShareSpec{{
			ID:           "s1",
			Name:         "Keluarga",
			Path:         "/Keluarga",
			Access:       "Read/Write",
			Enabled:      true,
			AllowedUsers: []string{"admin"},
		}},
	})
	if err != nil {
		t.Fatalf("SMBSync failed: %v", err)
	}
	if len(syncRes.AppliedShares) != 1 || syncRes.AppliedShares[0] != "Keluarga" {
		t.Fatalf("unexpected sync result: %+v", syncRes)
	}

	setRes, err := c.SMBSetUser(ctx, helperproto.SMBUserSetParams{
		Username: "admin",
		Password: "PasswordAman123",
	})
	if err != nil || setRes.Username != "admin" {
		t.Fatalf("SMBSetUser failed: res=%+v err=%v", setRes, err)
	}

	rmRes, err := c.SMBRemoveUser(ctx, helperproto.SMBUserRemoveParams{Username: "admin"})
	if err != nil || !rmRes.Removed {
		t.Fatalf("SMBRemoveUser failed: res=%+v err=%v", rmRes, err)
	}
}
