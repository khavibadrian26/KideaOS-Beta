// SPDX-License-Identifier: Apache-2.0

package helper

import "net"

// PeerCred represents OS-authenticated client process identity over a Unix domain socket.
type PeerCred struct {
	UID uint32
	GID uint32
	PID int32
}

// PeerCredGetter allows unit tests to supply fake credentials cross-platform.
type PeerCredGetter interface {
	GetPeerCred(conn net.Conn) (PeerCred, error)
}
