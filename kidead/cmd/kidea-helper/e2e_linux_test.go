// SPDX-License-Identifier: Apache-2.0

//go:build linux

package main

import (
	"bytes"
	"context"
	"fmt"
	"kidead/internal/helperclient"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func init() {
	if os.Getenv("KIDEA_HELPER_PROBE_MODE") == "client" {
		sock := os.Getenv("KIDEA_HELPER_SOCKET")
		c := helperclient.New(sock)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		ping, err := c.Ping(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "PROBE_ERR=%v\n", err)
			os.Exit(2)
		}
		reb, err := c.Reboot(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "PROBE_REBOOT_ERR=%v\n", err)
			os.Exit(3)
		}
		fmt.Printf("PROBE_OK version=%s reboot_action=%s scheduled=%v\n", ping.Version, reb.Action, reb.Scheduled)
		os.Exit(0)
	}
}

func runProbeAsUID(t *testing.T, uid, gid uint32, sockPath string) (string, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(),
		"KIDEA_HELPER_PROBE_MODE=client",
		"KIDEA_HELPER_SOCKET="+sockPath,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uid, Gid: gid},
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestQEMUHelperBinaryPeerCred(t *testing.T) {
	if os.Getenv("KIDEA_TEST_HELPER_QEMU") != "1" {
		t.Skip("QEMU Linux helper binary test skipped outside isolated VM")
	}

	helperBin := os.Getenv("KIDEA_HELPER_BIN")
	if helperBin == "" {
		helperBin = "/kidead/kidea-helper"
	}
	sockPath := "/run/kidea/helper.sock"

	var stderrBuf bytes.Buffer
	helperCmd := exec.Command(helperBin, "--socket", sockPath, "--group", "kidea-svc", "--dry-run")
	helperCmd.Stderr = &stderrBuf
	if err := helperCmd.Start(); err != nil {
		t.Fatalf("start kidea-helper: %v", err)
	}
	defer func() {
		if helperCmd.Process != nil {
			_ = helperCmd.Process.Signal(syscall.SIGTERM)
			_, _ = helperCmd.Process.Wait()
		}
	}()

	// Wait up to 3s for helper socket creation.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if st, err := os.Stat(sockPath); err == nil && st.Mode()&os.ModeSocket != 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	dirInfo, err := os.Stat(filepath.Dir(sockPath))
	if err != nil {
		t.Fatal(err)
	}
	dirSys := dirInfo.Sys().(*syscall.Stat_t)
	if dirInfo.Mode().Perm() != 0o750 || dirSys.Uid != 0 || dirSys.Gid != 999 {
		t.Fatalf("dir %s meta mismatch: perm=%04o uid=%d gid=%d", filepath.Dir(sockPath), dirInfo.Mode().Perm(), dirSys.Uid, dirSys.Gid)
	}

	sockInfo, err := os.Stat(sockPath)
	if err != nil {
		t.Fatal(err)
	}
	sockSys := sockInfo.Sys().(*syscall.Stat_t)
	if sockInfo.Mode()&os.ModeSocket == 0 || sockInfo.Mode().Perm() != 0o660 || sockSys.Uid != 0 || sockSys.Gid != 999 {
		t.Fatalf("socket %s meta mismatch: mode=%v uid=%d gid=%d", sockPath, sockInfo.Mode(), sockSys.Uid, sockSys.Gid)
	}

	// Ensure socket accepts connections cleanly.
	if probeConn, derr := net.DialUnix("unix", nil, &net.UnixAddr{Name: sockPath, Net: "unix"}); derr == nil {
		_ = probeConn.Close()
	}

	// UID 999 (kidea-svc) must succeed.
	outOK, err := runProbeAsUID(t, 999, 999, sockPath)
	if err != nil || !strings.Contains(outOK, "PROBE_OK") {
		t.Fatalf("expected UID 999 (kidea-svc) success, err=%v out=%s", err, outOK)
	}

	// UID 1001 even inside group 999 must be rejected by SO_PEERCRED.
	outDeny, err := runProbeAsUID(t, 1001, 999, sockPath)
	if err == nil || !strings.Contains(outDeny, "helper tidak tersedia") {
		t.Fatalf("expected UID 1001 rejection with ErrUnavailable, err=%v out=%s", err, outDeny)
	}

	_ = helperCmd.Process.Signal(syscall.SIGTERM)
	if err := helperCmd.Wait(); err != nil {
		t.Fatalf("kidea-helper clean shutdown failed: %v stderr=%s", err, stderrBuf.String())
	}
	if _, err := os.Stat(sockPath); !os.IsNotExist(err) {
		t.Fatalf("expected socket unlinked on exit, stat err=%v", err)
	}

	auditText := stderrBuf.String()
	if !strings.Contains(auditText, `"action":"helper.ping"`) ||
		!strings.Contains(auditText, `"peerUid":999`) ||
		!strings.Contains(auditText, `"action":"auth.reject"`) ||
		!strings.Contains(auditText, `"peerUid":1001`) {
		t.Fatalf("audit log missing expected records:\n%s", auditText)
	}
}
