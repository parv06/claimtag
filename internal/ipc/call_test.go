package ipc

import (
	"bytes"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// listen starts a service of one connection that does what serve says.
func listen(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "cti") // a short path: a socket's path has a length limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		serve(conn)
	}()
	return sock
}

// A service that turns a caller away answers and hangs up without reading
// the request. The request then cannot be written, and the caller must be
// told what the service said all the same, not that a pipe broke.
func TestCallReadsAnAnswerThatCameBeforeTheRequestWasSent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("what a write to a closed socket gives on Windows is not relied on")
	}
	hungUp := make(chan struct{})
	sock := listen(t, func(conn net.Conn) {
		Write(conn, &Response{Code: CodeRefused, Error: "this vault belongs to another user"})
		conn.Close()
		close(hungUp)
	})
	// A request that is far longer than what a socket takes in while nobody
	// reads: writing it fails for certain once the service has hung up.
	req := &Request{Op: OpMaskText, Text: bytes.Repeat([]byte("x"), 4<<20)}
	resp, err := Call(sock, req)
	<-hungUp
	if err != nil || resp.OK || resp.Code != CodeRefused || resp.Error != "this vault belongs to another user" {
		t.Fatalf("%+v, %v", resp, err)
	}
}

// When the request could not be sent and no answer is there either, the
// caller hears why the request could not be sent, and soon.
func TestCallSaysWhyARequestWasNotSent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("what a write to a closed socket gives on Windows is not relied on")
	}
	sock := listen(t, func(conn net.Conn) {}) // hangs up at once
	began := time.Now()
	resp, err := Call(sock, &Request{Op: OpMaskText, Text: bytes.Repeat([]byte("x"), 4<<20)})
	var sent *net.OpError
	if resp != nil || err == nil || errors.Is(err, ErrNoAnswer) || !errors.As(err, &sent) {
		t.Fatalf("%+v, %v", resp, err)
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Fatalf("it took %v to say so", took)
	}
}

// A request that was sent and not answered: whether the service acted on it
// is not known, and the error says that it is this case.
func TestCallSaysWhenNoAnswerCame(t *testing.T) {
	sock := listen(t, func(conn net.Conn) {
		var req Request
		Read(conn, &req) // the whole request, and then nothing
	})
	resp, err := Call(sock, &Request{Op: OpSeal})
	if resp != nil || !errors.Is(err, ErrNoAnswer) {
		t.Fatalf("%+v, %v", resp, err)
	}
	// Nothing listens: that is another case, and nothing was sent.
	if _, err := Call(filepath.Join(t.TempDir(), "none"), &Request{Op: OpStatus}); !errors.Is(err, ErrNotRunning) || errors.Is(err, ErrNoAnswer) {
		t.Fatalf("with no service: %v", err)
	}
	// A request that is too long is not sent at all, and nothing is waited for.
	sock = listen(t, func(conn net.Conn) { time.Sleep(3 * time.Second) })
	began := time.Now()
	_, err = Call(sock, &Request{Op: OpMaskText, Text: bytes.Repeat([]byte("x"), MaxFrame)})
	if err == nil || errors.Is(err, ErrNoAnswer) || time.Since(began) > 2*time.Second {
		t.Fatalf("a request over the limit: %v after %v", err, time.Since(began))
	}
}

// A caller that has to answer somebody else in time gives up on a service
// that does not answer.
func TestCallWithinGivesUpInTime(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the service's socket is not a file on this system")
	}
	held := make(chan struct{})
	sock := listen(t, func(conn net.Conn) { <-held }) // takes the connection and says nothing
	defer close(held)
	start := time.Now()
	_, err := CallWithin(sock, &Request{Op: OpStatus}, 300*time.Millisecond)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("gave up after %v, with a limit of 300ms", took)
	}
	if !errors.Is(err, ErrNoAnswer) {
		t.Errorf("err = %v, want ErrNoAnswer", err)
	}
}
