//go:build !linux

package identity

import "net"

// Not written for this system yet: see docs/PLATFORMS.md.
func listeners(net.IP, int) ([]Peer, bool) { return nil, false }
