// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"

	"golang.org/x/sys/unix"
)

var umaskMu sync.Mutex

// ListenUnixSocket prepares the parent directory (0750) and binds the Unix socket (0660).
func ListenUnixSocket(socketPath, groupName string) (*net.UnixListener, int, error) {
	if !filepath.IsAbs(socketPath) {
		return nil, -1, fmt.Errorf("path socket harus absolut: %s", socketPath)
	}
	dir := filepath.Dir(socketPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, -1, fmt.Errorf("gagal membuat direktori socket %s: %w", dir, err)
	}

	gid := -1
	if groupName != "" {
		if grp, err := user.LookupGroup(groupName); err == nil {
			if parsed, perr := strconv.Atoi(grp.Gid); perr == nil {
				gid = parsed
			}
		} else if os.Geteuid() == 0 {
			return nil, -1, fmt.Errorf("grup %q tidak ditemukan di sistem: %w", groupName, err)
		}
	}

	if err := os.Chmod(dir, 0o750); err != nil {
		return nil, -1, fmt.Errorf("gagal mengatur izin direktori %s: %w", dir, err)
	}
	if os.Geteuid() == 0 && gid >= 0 {
		if err := os.Chown(dir, 0, gid); err != nil {
			return nil, -1, fmt.Errorf("gagal mengatur pemilik direktori %s: %w", dir, err)
		}
	}

	if info, err := os.Lstat(socketPath); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, -1, fmt.Errorf("path %s sudah ada dan bukan Unix socket", socketPath)
		}
		if err := os.Remove(socketPath); err != nil {
			return nil, -1, fmt.Errorf("gagal menghapus socket lama %s: %w", socketPath, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, -1, fmt.Errorf("gagal memeriksa socket %s: %w", socketPath, err)
	}

	umaskMu.Lock()
	oldMask := unix.Umask(0o117)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	unix.Umask(oldMask)
	umaskMu.Unlock()
	if err != nil {
		return nil, -1, fmt.Errorf("gagal listen di %s: %w", socketPath, err)
	}

	if err := os.Chmod(socketPath, 0o660); err != nil {
		_ = ln.Close()
		return nil, -1, fmt.Errorf("gagal mengatur izin socket %s: %w", socketPath, err)
	}
	if os.Geteuid() == 0 && gid >= 0 {
		if err := os.Chown(socketPath, 0, gid); err != nil {
			_ = ln.Close()
			return nil, -1, fmt.Errorf("gagal mengatur kepemilikan socket %s: %w", socketPath, err)
		}
	}
	return ln, gid, nil
}

// Serve accepts Unix socket connections and dispatches each to h until ctx is cancelled.
func Serve(ctx context.Context, ln *net.UnixListener, socketPath string, h *Handler) error {
	ln.SetUnlinkOnClose(false)
	var wg sync.WaitGroup
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				break
			}
			continue
		}
		wg.Add(1)
		go func(c net.Conn) {
			defer wg.Done()
			h.HandleConn(ctx, c)
		}(conn)
	}

	wg.Wait()
	if socketPath != "" {
		_ = os.Remove(socketPath)
	}
	return nil
}
