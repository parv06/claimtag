package identity

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestPeerIsThisProcess(t *testing.T) {
	dir, err := os.MkdirTemp("", "id")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := net.Dial("unix", path)
		if err == nil {
			defer c.Close()
			// The caller may say anything; it is not read.
			c.Write([]byte(`{"pid":1,"uid":0,"exe":"/usr/bin/approved"}`))
		}
	}()
	conn, err := ln.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, err := FromConn(conn)
	if err != nil {
		t.Fatal(err)
	}
	self, _ := os.Readlink("/proc/self/exe")
	if p.PID != os.Getpid() || p.UID != os.Getuid() || p.Exe != self {
		t.Fatalf("peer = %+v, want pid %d uid %d exe %s", p, os.Getpid(), os.Getuid(), self)
	}
	if !p.Verified {
		t.Error("peer not verified: the kernel gave no process handle (needs Linux 6.5)")
	}
	if len(p.Parents) == 0 || p.Parents[0].PID != os.Getppid() {
		t.Errorf("parents = %+v, want first %d", p.Parents, os.Getppid())
	}
}
