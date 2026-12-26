package main

import (
	"net"
	"os"
)

// ready tells systemd that the vault answers now. The packaged unit is of
// the kind that waits for this (Type=notify): "systemctl start" returns, and
// what is ordered after the service begins, only once the socket is there.
// Before, systemd took the service for started as soon as the program ran,
// and whoever asked at once found no socket yet.
//
// Without systemd the variable is not set and nothing happens. It is taken
// out of the environment, so that no program started later inherits it.
func ready() {
	addr := os.Getenv("NOTIFY_SOCKET")
	if addr == "" {
		return
	}
	os.Unsetenv("NOTIFY_SOCKET")
	if addr[0] == '@' {
		addr = "\x00" + addr[1:] // a name that is no file
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: addr, Net: "unixgram"})
	if err != nil {
		return
	}
	c.Write([]byte("READY=1"))
	c.Close()
}
