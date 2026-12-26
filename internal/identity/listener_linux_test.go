package identity

import (
	"net"
	"os"
	"testing"
)

func TestProcAddr6(t *testing.T) {
	// As the kernel prints them on a machine that stores the low byte first.
	if os.Getenv("GOARCH") != "" && os.Getenv("GOARCH") != "amd64" && os.Getenv("GOARCH") != "arm64" {
		t.Skip("written for a little-endian machine")
	}
	for in, want := range map[string]string{
		"::1":              "00000000000000000000000001000000:1F90",
		"::":               "00000000000000000000000000000000:1F90",
		"::ffff:127.0.0.1": "0000000000000000FFFF00000100007F:1F90",
	} {
		if got := procAddr6(net.ParseIP(in), 8080); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

// has reports whether this process is among the listeners.
func has(procs []Peer) bool {
	for _, p := range procs {
		if p.PID == os.Getpid() {
			if p.UID != os.Getuid() || p.Exe == "" {
				return false
			}
			return true
		}
	}
	return false
}

func TestListenersFindsThisProcess(t *testing.T) {
	for _, c := range []struct{ name, network, addr, dial string }{
		{"bound to 127.0.0.1", "tcp4", "127.0.0.1:0", "127.0.0.1"},
		{"bound to every IPv4 address", "tcp4", "0.0.0.0:0", "127.0.0.1"},
		{"bound to ::1", "tcp6", "[::1]:0", "::1"},
		{"bound to every address, both kinds", "tcp", ":0", "127.0.0.1"},
		{"bound to every address, asked for ::1", "tcp", ":0", "::1"},
	} {
		ln, err := net.Listen(c.network, c.addr)
		if err != nil {
			t.Logf("%s: cannot listen here: %v", c.name, err)
			continue
		}
		port := ln.Addr().(*net.TCPAddr).Port
		procs, known := Listeners(net.ParseIP(c.dial), port)
		if !known || !has(procs) {
			t.Errorf("%s: this process was not found among %+v (known %v)", c.name, procs, known)
		}
		// A connection that waits to be taken changes nothing.
		conn, err := net.Dial("tcp", net.JoinHostPort(c.dial, itoa(port)))
		if err == nil {
			if procs, _ := Listeners(net.ParseIP(c.dial), port); !has(procs) {
				t.Errorf("%s: not found while a connection waits", c.name)
			}
			conn.Close()
		}
		ln.Close()
		if procs, _ := Listeners(net.ParseIP(c.dial), port); has(procs) {
			t.Errorf("%s: still found after the socket was closed", c.name)
		}
	}
}

func itoa(n int) string {
	b := []byte{}
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestListenersOnOtherPortsAndAddresses(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	// Bound to 127.0.0.1 only: a connection to ::1 would not reach it.
	if procs, _ := Listeners(net.ParseIP("::1"), port); has(procs) {
		t.Error("a socket bound to 127.0.0.1 was reported for ::1")
	}
	if procs, _ := Listeners(net.ParseIP("127.0.0.2"), port); has(procs) {
		t.Error("a socket bound to 127.0.0.1 was reported for 127.0.0.2")
	}
	// A connection that goes out from a port is not a listener on it.
	conn, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if procs, _ := Listeners(net.ParseIP("127.0.0.1"), conn.LocalAddr().(*net.TCPAddr).Port); has(procs) {
		t.Error("the near end of a connection was taken for a listener")
	}
	if _, known := Listeners(net.ParseIP("127.0.0.1"), 0); known {
		t.Error("port 0 has no listener to look for")
	}
	if !ThisMachine(net.ParseIP("127.0.0.1")) || !ThisMachine(net.ParseIP("::1")) || ThisMachine(net.ParseIP("192.0.2.1")) {
		t.Error("ThisMachine is wrong about a loopback address or about 192.0.2.1")
	}
}
