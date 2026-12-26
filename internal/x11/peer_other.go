//go:build !linux

package x11

import "net"

// checkServer is written for Linux only. See peer_linux.go.
func checkServer(net.Conn) error { return nil }
