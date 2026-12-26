package broker

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"claimtag/internal/daemon"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/vault"
)

// pretendCaller replaces the lookup of who is calling, for the brokers that
// start after it. The set-up's own calls go over the service's socket and
// are not touched by it.
func pretendCaller(t *testing.T, lookup func(remote, local *net.TCPAddr) (identity.Peer, bool)) {
	t.Helper()
	old := lookupCaller
	lookupCaller = lookup
	t.Cleanup(func() { lookupCaller = old })
}

// get makes one request through the broker and never fails the test itself.
func get(base, path, auth string) (int, string) {
	req, err := http.NewRequest("GET", base+path, nil)
	if err != nil {
		return 0, err.Error()
	}
	req.Header.Set("Authorization", auth)
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// One caller whose lookup takes long must not keep the next one waiting.
// Before this was fixed the lookup ran in the loop that takes connections.
func TestSlowLookupDoesNotHoldUpTheNextCaller(t *testing.T) {
	real := lookupCaller
	stall := make(chan struct{})
	var stalled atomic.Bool
	pretendCaller(t, func(remote, local *net.TCPAddr) (identity.Peer, bool) {
		if stalled.CompareAndSwap(false, true) {
			<-stall
		}
		return real(remote, local)
	})
	w := setup(t, nil)
	defer close(stall)
	slow, err := net.Dial("tcp4", w.b.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Close()
	for i := 0; i < 200 && !stalled.Load(); i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if !stalled.Load() {
		t.Fatal("the first caller was never looked up")
	}
	type result struct {
		status int
		body   string
	}
	done := make(chan result, 1)
	go func() {
		status, body := get(w.base, "/api/v1/x", "Bearer "+w.mask)
		done <- result{status, body}
	}()
	select {
	case r := <-done:
		if r.status != 200 {
			t.Fatalf("status %d, body %q", r.status, r.body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the second caller waited for the first caller's lookup")
	}
}

// brokerLines returns the log's lines of one broker.
func brokerLines(t *testing.T, path, op string) []logLine {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []logLine
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var l logLine
		if json.Unmarshal(line, &l) == nil && l.Op == op {
			out = append(out, l)
		}
	}
	return out
}

// A caller that is not the owner is answered and let go before a byte of it
// is read, and what such callers write to the log is limited.
func TestCallersThatAreNotTheOwnerAreTurnedAwayUnread(t *testing.T) {
	for name, tc := range map[string]struct {
		found bool
		want  string
	}{
		"another user":            {true, "this vault belongs to another user"},
		"nobody who can be named": {false, "the caller could not be identified"},
	} {
		t.Run(name, func(t *testing.T) {
			pretendCaller(t, func(remote, local *net.TCPAddr) (identity.Peer, bool) {
				return identity.Peer{UID: identity.CurrentUID() + 1, GID: -1}, tc.found
			})
			w := setup(t, nil)
			db, pool := newFakePG(t, "scram", false)
			pg, err := StartPG(w.srv, PGConfig{Addr: "127.0.0.1:0", RootCAs: pool})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(pg.Close)

			const knocks = 20
			for i := 0; i < knocks; i++ {
				// Nothing is sent: the answer comes all the same.
				c, err := net.Dial("tcp4", w.b.Addr())
				if err != nil {
					t.Fatal(err)
				}
				c.SetDeadline(time.Now().Add(5 * time.Second))
				raw, _ := io.ReadAll(c)
				c.Close()
				if !bytes.HasPrefix(raw, []byte("HTTP/1.1 403 ")) || !bytes.Contains(raw, []byte(tc.want)) {
					t.Fatalf("the HTTP broker answered %q", raw)
				}

				c, err = net.Dial("tcp4", pg.Addr())
				if err != nil {
					t.Fatal(err)
				}
				c.SetDeadline(time.Now().Add(5 * time.Second))
				typ, body, err := readPGMessage(c, pgMaxAuthMsg)
				c.Close()
				if err != nil || typ != 'E' || !strings.Contains(pgErrorText(body), tc.want) {
					t.Fatalf("the PostgreSQL broker answered %c %q %v", typ, body, err)
				}
			}
			if n := len(w.api.requests()) + len(db.seen()); n != 0 {
				t.Fatalf("%d requests of a caller that is not the owner went on", n)
			}
			// 40 refusals, and the log holds a handful: see strangerLog.
			lines := append(brokerLines(t, w.auditPath, "broker"), brokerLines(t, w.auditPath, "pg-broker")...)
			if len(lines) == 0 || len(lines) > 6 {
				t.Fatalf("%d log lines for %d refusals, want between 1 and 6", len(lines), 2*knocks)
			}
			for _, l := range lines {
				if l.Result != "refused" || !strings.Contains(l.Reason, tc.want) {
					t.Fatalf("log line: %+v", l)
				}
			}
		})
	}
}

// A listener that fails now and then, as one does when the process has no
// file descriptor left.
type flakyListener struct {
	steps []error // nil: hand out a connection
	i     int
	open  []net.Conn
}

func (f *flakyListener) Accept() (net.Conn, error) {
	if f.i >= len(f.steps) {
		return nil, net.ErrClosed
	}
	err := f.steps[f.i]
	f.i++
	if err != nil {
		return nil, err
	}
	a, b := net.Pipe()
	f.open = append(f.open, a, b)
	return a, nil
}
func (f *flakyListener) Close() error   { return nil }
func (f *flakyListener) Addr() net.Addr { return &net.TCPAddr{} }

// Before this was fixed, the PostgreSQL broker stopped taking connections
// for good at the first error.
func TestAcceptLoopOutlivesAnError(t *testing.T) {
	noFiles := &net.OpError{Op: "accept", Net: "tcp", Err: syscall.EMFILE}
	f := &flakyListener{steps: []error{noFiles, nil, noFiles, errors.New("anything else"), nil, nil}}
	taken := 0
	done := make(chan struct{})
	go func() {
		acceptLoop(f, func(c net.Conn) { taken++ })
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the loop did not end when the listener was closed")
	}
	if taken != 3 {
		t.Fatalf("%d of 3 connections were taken", taken)
	}
	for _, c := range f.open {
		c.Close()
	}
}

// The brokers hold a limited number of connections open, so that the
// service keeps file descriptors for its other work.
func TestBrokersHoldALimitedNumberOfConnections(t *testing.T) {
	w := setupWith(t, nil, daemon.Config{AllowAgentCallers: true, AllowAgentListeners: true}, Config{MaxConns: 2})
	db, pool := newFakePG(t, "scram", false)
	pg, err := StartPG(w.srv, PGConfig{Addr: "127.0.0.1:0", RootCAs: pool, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	p := &pgWorld{world: w, pg: pg, db: db, plain: true}
	p.mask = w.call(&ipc.Request{Op: ipc.OpAdd, Name: "DB_PASSWORD", Value: []byte(dbPassword)}).Secret.Mask
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "DB_PASSWORD", Binding: &vault.Binding{
		Alias: "db", Scheme: "postgres", Host: db.ln.Addr().String(), Database: "shop", User: "app"}})

	for name, addr := range map[string]string{"http": w.b.Addr(), "postgres": pg.Addr()} {
		// Two connections that say nothing take both places.
		var idle []net.Conn
		for i := 0; i < 2; i++ {
			c, err := net.Dial("tcp4", addr)
			if err != nil {
				t.Fatal(err)
			}
			idle = append(idle, c)
		}
		c, err := net.Dial("tcp4", addr)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		raw, _ := io.ReadAll(c)
		c.Close()
		if !bytes.Contains(raw, []byte("too many connections are open")) {
			t.Fatalf("%s: the third connection was answered %q", name, raw)
		}
		if name == "http" && !bytes.HasPrefix(raw, []byte("HTTP/1.1 503 ")) {
			t.Fatalf("http: the third connection was answered %q", raw)
		}
		// A place that is given back can be taken again.
		for _, c := range idle {
			c.Close()
		}
		ok := false
		for i := 0; i < 100 && !ok; i++ {
			if name == "http" {
				status, _ := get(w.base, "/api/v1/x", "Bearer "+w.mask)
				ok = status == 200
			} else {
				ok, _ = pgTry(addr, p.mask)
			}
			if !ok {
				time.Sleep(20 * time.Millisecond)
			}
		}
		if !ok {
			t.Fatalf("%s: no connection was taken after the idle ones were closed", name)
		}
	}
}
