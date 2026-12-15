// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"errors"
	"net"

	"golang.org/x/sys/unix"
)

// LinuxPeerCredGetter reads kernel-verified peer credentials using SO_PEERCRED.
type LinuxPeerCredGetter struct{}

func (LinuxPeerCredGetter) GetPeerCred(conn net.Conn) (PeerCred, error) {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return PeerCred{}, errors.New("bukan koneksi Unix domain socket")
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return PeerCred{}, err
	}
	var cred *unix.Ucred
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		cred, sockErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return PeerCred{}, err
	}
	if sockErr != nil {
		return PeerCred{}, sockErr
	}
	return PeerCred{UID: cred.Uid, GID: cred.Gid, PID: cred.Pid}, nil
}
