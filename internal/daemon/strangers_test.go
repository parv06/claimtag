package daemon

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"claimtag/internal/audit"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/paths"
	"claimtag/internal/vault"
)

// otherUsersService is a service that belongs to another user than the one
// who runs the test, as the packaged install is for every user but its
// owner. It is returned before it serves, so that a test can set its clock.
func otherUsersService(t *testing.T) (paths.Paths, *Server) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("a service that answers another user is the packaged Linux install")
	}
	dir, err := os.MkdirTemp("", "ctd")
	if err != nil {
		t.Fatal(err)
	}
	p := paths.Paths{Socket: filepath.Join(dir, "s.sock"), Vault: filepath.Join(dir, "vault.json"), Audit: filepath.Join(dir, "audit.jsonl")}
	other := os.Getuid() + 1
	srv, err := New(Config{Paths: p, Owner: &other})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close(); os.RemoveAll(dir) })
	return p, srv
}

func logLines(t *testing.T, p paths.Paths) []audit.Entry {
	t.Helper()
	raw, err := os.ReadFile(p.Audit)
	if err != nil {
		t.Fatal(err)
	}
	var out []audit.Entry
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var e audit.Entry
		if err := json.Unmarshal(line, &e); err != nil {
			t.Fatalf("a line of the log is not JSON: %q", line)
		}
		out = append(out, e)
	}
	return out
}

// Another user is told no before the service has read a byte from it: it
// need not send anything to get the answer, and what it does send, however
// long it says it is, is not waited for.
func TestAnotherUserIsRefusedBeforeAnythingIsRead(t *testing.T) {
	p, srv := otherUsersService(t)
	go srv.Serve()
	for _, c := range []struct {
		what string
		send []byte
	}{
		{"nothing at all", nil},
		{"the start of a request of 16 MiB", binary.BigEndian.AppendUint32(nil, ipc.MaxFrame)},
		{"half a length", []byte{0, 0}},
	} {
		conn, err := net.Dial("unix", p.Socket)
		if err != nil {
			t.Fatal(err)
		}
		conn.Write(c.send) // the service may have hung up already
		began := time.Now()
		conn.SetReadDeadline(began.Add(5 * time.Second))
		var resp ipc.Response
		err = ipc.Read(conn, &resp)
		conn.Close()
		if err != nil || resp.OK || resp.Code != ipc.CodeRefused || !strings.Contains(resp.Error, "another user") {
			t.Errorf("after sending %s: %+v, %v", c.what, resp, err)
		}
		if took := time.Since(began); took > 2*time.Second {
			t.Errorf("after sending %s the answer took %v: the service waited for the rest", c.what, took)
		}
	}
	// A whole request is not looked at either: its name is not in the log.
	if _, err := ipc.Call(p.Socket, &ipc.Request{Op: "a-name-of-the-callers-own"}); err != nil {
		t.Fatal(err)
	}
	for _, e := range logLines(t, p) {
		if e.Op != "request" || e.Result != audit.Refused || e.Caller == nil || e.Caller.UID != os.Getuid() {
			t.Errorf("log entry %+v", e)
		}
	}
}

// What other users make the service write to its log is limited: the log is
// of a fixed size, and they must not be able to push the owner's own
// history out of it.
func TestOtherUsersCannotFillTheLog(t *testing.T) {
	p, srv := otherUsersService(t)
	var mu sync.Mutex
	clock := time.Unix(1_800_000_000, 0)
	srv.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	pass := func(d time.Duration) { mu.Lock(); clock = clock.Add(d); mu.Unlock() }
	go srv.Serve()
	knock := func(n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			resp, err := ipc.Call(p.Socket, &ipc.Request{Op: ipc.OpStatus})
			if err != nil || resp.OK || resp.Code != ipc.CodeRefused {
				t.Fatalf("request %d: %+v, %v", i, resp, err)
			}
		}
	}
	knock(200)
	if got := len(logLines(t, p)); got != strangerBurst {
		t.Fatalf("200 refused requests wrote %d entries, want %d", got, strangerBurst)
	}
	// Later one more is written, and it says how many were not.
	pass(strangerEvery)
	knock(3)
	lines := logLines(t, p)
	if len(lines) != strangerBurst+1 {
		t.Fatalf("after the wait %d entries, want %d", len(lines), strangerBurst+1)
	}
	if last := lines[len(lines)-1]; !strings.Contains(last.Reason, fmt.Sprintf("%d more such requests", 200-strangerBurst)) {
		t.Errorf("the entry does not say how many were left out: %q", last.Reason)
	}
	// A long quiet time does not save up more than the first allowance.
	pass(1000 * strangerEvery)
	knock(50)
	lines = logLines(t, p)
	if len(lines) != 2*strangerBurst+1 {
		t.Fatalf("after a long quiet time %d entries, want %d", len(lines), 2*strangerBurst+1)
	}
	if next := lines[strangerBurst+1]; !strings.Contains(next.Reason, "2 more such requests") {
		t.Errorf("the first entry after the quiet time: %q", next.Reason)
	}
	// Time that runs backwards gives nothing.
	pass(-time.Hour)
	knock(5)
	if got := len(logLines(t, p)); got != 2*strangerBurst+1 {
		t.Fatalf("with the clock set back %d entries, want %d", got, 2*strangerBurst+1)
	}
}

// Creating the vault means choosing its passphrase, and the passphrase is
// the one thing that the owner has and the owner's programs do not.
func TestCreatingTheVaultIsForTheOwnerAlone(t *testing.T) {
	sock, srv := startServer(t, 0)
	srv.aiTool = func(identity.Peer) string { return "Claude Code" }
	r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	if r.OK || r.Code != ipc.CodeRefused || !strings.Contains(r.Error, "Claude Code") || !strings.Contains(r.Error, "passphrase") {
		t.Fatalf("init from a program an AI tool started: %+v", r)
	}
	if vault.Exists(srv.cfg.Paths.Vault) {
		t.Fatal("a refused init made a vault file")
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Initialized {
		t.Fatal("a refused init made a vault")
	}
	srv.aiTool = func(identity.Peer) string { return "" }
	if r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("init by the owner: %+v", r)
	}
}

// fit reports whether a text can be shown in a terminal as it is.
func fit(s string) bool {
	for _, r := range s {
		if r != ' ' && (!unicode.IsGraphic(r) || r == unicode.ReplacementChar) {
			return false
		}
	}
	return true
}

// What a caller says about itself and its request goes into the log, and
// the log is shown in a terminal. Nothing of it may start a new line there,
// move the cursor or turn the text around.
func TestCallersTextIsMadeFitForTheLog(t *testing.T) {
	sock, _ := startServer(t, 0)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	nasty := "A\nB\rC\x1b[2K\x1b]0;title\x07D\x00E\u202eF\u2066G\u200bH\x7fI\xffJ\tK"
	if r := do(t, sock, &ipc.Request{Op: "reveal\n" + nasty}); r.OK || r.Code != ipc.CodeBadRequest || !fit(r.Error) {
		t.Fatalf("a request with a name of the caller's own: %+v", r)
	}
	claimed := &audit.Claimed{Agent: "agent " + nasty, Event: "event " + nasty, Exe: "/bin/" + nasty, PID: 4}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpNote, Claimed: claimed, Note: &ipc.Note{Op: "Read " + nasty, Result: audit.Refused, Reason: "why " + nasty}}); !r.OK {
		t.Fatalf("note: %+v", r)
	}
	long := strings.Repeat("é", 300) // cut in the middle of a character
	if r := do(t, sock, &ipc.Request{Op: ipc.OpNote, Note: &ipc.Note{Op: long, Result: audit.Refused, Reason: long}}); !r.OK {
		t.Fatalf("a long note: %+v", r)
	}
	entries := do(t, sock, &ipc.Request{Op: ipc.OpLog, Limit: 10}).Entries
	var seen []audit.Entry
	for _, raw := range entries {
		var e audit.Entry
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		seen = append(seen, e)
		texts := []string{e.Op, e.Result, e.Reason, e.Received}
		if e.Claimed != nil {
			texts = append(texts, e.Claimed.Agent, e.Claimed.Event, e.Claimed.Exe)
		}
		for _, s := range texts {
			if !fit(s) {
				t.Errorf("the log holds text that is not fit to be shown: %q", s)
			}
			if len(s) > 210 {
				t.Errorf("the log holds a text of %d bytes from a caller", len(s))
			}
		}
		// The line as it is shown by 'claimtag log --json'.
		if shown := audit.PrintableJSON(raw); !fit(string(shown)) || !json.Valid(shown) {
			t.Errorf("the line is not fit to be shown as JSON: %q", shown)
		}
	}
	if len(seen) != 4 {
		t.Fatalf("%d entries, want 4: %+v", len(seen), seen)
	}
	if seen[1].Op != "unknown-request" {
		t.Errorf("a name the service does not know is in the log as %q", seen[1].Op)
	}
	if want := "hook:Read A?B?C?[2K?]0;title?D?E?F?G?H?I?J?K"; seen[2].Op != want {
		t.Errorf("the note's name is in the log as %q, want %q", seen[2].Op, want)
	}
	if seen[2].Claimed == nil || seen[2].Claimed.PID != 4 || !strings.HasPrefix(seen[2].Claimed.Agent, "agent A?B?C") {
		t.Errorf("what the caller said about itself: %+v", seen[2].Claimed)
	}
	if !strings.HasPrefix(seen[3].Reason, strings.Repeat("é", 100)) || !strings.HasSuffix(seen[3].Reason, "é") && !strings.HasSuffix(seen[3].Reason, "?") {
		t.Errorf("a long reason: %q", seen[3].Reason)
	}
}

func TestPrintable(t *testing.T) {
	for in, want := range map[string]string{
		"plain text, with ümläuts and 日本語 and ₹": "plain text, with ümläuts and 日本語 and ₹",
		"a\tb\nc\rd":             "a?b?c?d",
		"\x1b[31mred\x1b[0m":     "?[31mred?[0m",
		"left\u202eright":        "left?right",
		"zero\u200bwidth\ufeff":  "zero?width?",
		"bad \xff\xfe bytes":     "bad ?? bytes",
		"\u0085next line\u2028x": "?next line?x",
		"":                       "",
	} {
		if got := audit.Printable(in); got != want {
			t.Errorf("Printable(%q) = %q, want %q", in, got, want)
		}
	}
	// As JSON every such character is written as its escape, and the line
	// means what it meant.
	type line struct{ A, B string }
	in := line{A: "x\u202ey\U000e0001z\u200d", B: "ok é 日本 \U0001f600"}
	raw, _ := json.Marshal(in)
	shown := audit.PrintableJSON(raw)
	if !fit(string(shown)) {
		t.Fatalf("not fit to be shown: %q", shown)
	}
	if !bytes.Contains(shown, []byte(`\u202e`)) || !bytes.Contains(shown, []byte(`\udb40\udc01`)) || !bytes.Contains(shown, []byte("é 日本 \U0001f600")) {
		t.Errorf("shown as %s", shown)
	}
	var back line
	if err := json.Unmarshal(shown, &back); err != nil || back != in {
		t.Fatalf("the line reads back as %+v, %v", back, err)
	}
	if got := audit.PrintableJSON([]byte("{\"a\":\"\xff\x01\"}")); !bytes.Equal(got, []byte(`{"a":"\ufffd\u0001"}`)) {
		t.Errorf("a line that is not valid: %s", got)
	}
}

// A search through a long text does not hold up the other requests.
func TestALongSearchDoesNotHoldUpOtherRequests(t *testing.T) {
	sock, srv := startServer(t, 0)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte("FAKE-value-for-the-long-search-0005")})
	// Text that is one long run of base64 is the slowest kind to search:
	// it is decoded, at each of four starts, and searched again.
	raw := make([]byte, 2<<20)
	state := uint64(20261226)
	for i := range raw {
		state = state*6364136223846793005 + 1442695040888963407
		raw[i] = byte(state >> 56)
	}
	text := []byte(`{"attachment":"` + base64.StdEncoding.EncodeToString(raw) + `"}`)
	began := make(chan struct{})
	var once sync.Once
	srv.beforeSearch = func() { once.Do(func() { close(began) }) }
	done := make(chan *ipc.Response, 1)
	go func() {
		resp, _ := ipc.Call(sock, &ipc.Request{Op: ipc.OpMaskText, Text: text})
		done <- resp
	}()
	select {
	case <-began:
	case <-time.After(20 * time.Second):
		t.Fatal("the long search did not begin")
	}
	start := time.Now()
	for i := 0; i < 3; i++ {
		if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}); !st.OK {
			t.Fatalf("status: %+v", st)
		}
		if r := do(t, sock, &ipc.Request{Op: ipc.OpList}); !r.OK || len(r.Secrets) != 1 {
			t.Fatalf("list: %+v", r)
		}
	}
	short := time.Since(start)
	resp := <-done
	long := time.Since(start)
	if resp == nil || !resp.OK || len(resp.Text) != len(text) {
		t.Fatalf("the long search: %+v", resp)
	}
	// Had the short requests waited for the search, they would have taken
	// as long as it did.
	if 2*short > long {
		t.Fatalf("six short requests took %v while a search of %v was running: they waited for it", short, long)
	}
}

// A search that was about to begin when the vault's contents changed is
// done with the new contents, and when that keeps happening, or the vault
// locked, the request is refused: no text comes back that was searched with
// a list of secrets that is no longer the vault's.
func TestSearchWhileTheVaultChanges(t *testing.T) {
	sock, srv := startServer(t, 0)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte("FAKE-value-for-the-changing-vault-0006")})
	text := []byte("x FAKE-value-for-the-changing-vault-0006 y")
	// swap does what a request that changes the vault does: it closes the
	// list of secrets that a search holds and puts a new one in its place.
	swaps := 0
	swap := func() {
		swaps++
		srv.mu.Lock()
		defer srv.mu.Unlock()
		if err := srv.rebuild(); err != nil {
			t.Error(err)
		}
	}
	left := 1
	srv.beforeSearch = func() {
		if left > 0 {
			left--
			swap()
		}
	}
	r := do(t, sock, &ipc.Request{Op: ipc.OpMaskText, Text: text})
	if !r.OK || strings.Contains(string(r.Text), "FAKE-value") || len(r.Hits) != 1 || swaps != 1 {
		t.Fatalf("a search during which the vault changed once: ok %v, %q, %d swaps", r.OK, r.Text, swaps)
	}
	left = 1000
	r = do(t, sock, &ipc.Request{Op: ipc.OpMaskText, Text: text})
	if r.OK || r.Code != ipc.CodeLocked || len(r.Text) != 0 || swaps != 3 {
		t.Fatalf("a search during which the vault keeps changing: ok %v, code %q, %q, %d swaps", r.OK, r.Code, r.Text, swaps)
	}
	left = 0
	if r := do(t, sock, &ipc.Request{Op: ipc.OpMaskText, Text: text, Shape: true}); !r.OK || strings.Contains(string(r.Text), "FAKE-value") {
		t.Fatalf("a search afterwards: %+v", r)
	}
	do(t, sock, &ipc.Request{Op: ipc.OpLock})
	if r := do(t, sock, &ipc.Request{Op: ipc.OpMaskText, Text: text}); r.OK || r.Code != ipc.CodeLocked || len(r.Text) != 0 {
		t.Fatalf("a search in a locked vault: %+v", r)
	}
}

// The service does not end because taking a connection failed: that happens
// when the machine is out of file descriptors, and it passes.
func TestTheServiceGoesOnAfterAcceptErrors(t *testing.T) {
	dir, err := os.MkdirTemp("", "ctd")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	p := paths.Paths{Socket: filepath.Join(dir, "s"), Vault: filepath.Join(dir, "vault.json"), Audit: filepath.Join(dir, "audit.jsonl")}
	srv, err := New(Config{Paths: p})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	real, failed := srv.accept, 0
	srv.accept = func() (*net.UnixConn, error) {
		if failed < 4 {
			failed++
			return nil, errors.New("accept: too many open files")
		}
		return real()
	}
	ended := make(chan error, 1)
	go func() { ended <- srv.Serve() }()
	if st := do(t, p.Socket, &ipc.Request{Op: ipc.OpStatus}); !st.OK {
		t.Fatalf("status after accept errors: %+v", st)
	}
	select {
	case err := <-ended:
		t.Fatalf("the service ended: %v", err)
	default:
	}
	srv.Close()
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("the service ended with %v when it was closed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the service did not end when it was closed")
	}
}

// An original is not given out when the request cannot be written to the
// log: every original that leaves the vault has its line there.
func TestNoOriginalWithoutALineInTheLog(t *testing.T) {
	sock, srv := startServer(t, 0)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte("FAKE-value-for-the-log-test-0008")})
	if r := do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte(testPass)}); !r.OK || string(r.Value) != "FAKE-value-for-the-log-test-0008" {
		t.Fatalf("reveal with a working log: ok %v", r.OK)
	}
	srv.log.Close() // from here nothing can be written to it
	r := do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte(testPass)})
	if r.OK || len(r.Value) != 0 || r.Code != ipc.CodeError || !strings.Contains(r.Error, "log") {
		t.Fatalf("reveal when the log cannot be written: ok %v, %d bytes, code %q, error %q", r.OK, len(r.Value), r.Code, r.Error)
	}
	// What gives out no original is still answered: the owner must be able
	// to see the status and lock the vault.
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}); !st.OK {
		t.Fatalf("status when the log cannot be written: %+v", st)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpLock}); !r.OK {
		t.Fatalf("lock when the log cannot be written: %+v", r)
	}
}

// No more than a fixed number of requests are read and answered at a time.
func TestRequestsAtOneTimeAreLimited(t *testing.T) {
	sock, srv := startServer(t, 0)
	var conns []net.Conn
	defer func() {
		for _, c := range conns {
			c.Close()
		}
	}()
	// Callers that connect and send nothing each hold a place until the
	// service gives up on them.
	for i := 0; i < maxRequests; i++ {
		c, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(srv.slots) < maxRequests {
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d places are taken", len(srv.slots), maxRequests)
		}
		time.Sleep(5 * time.Millisecond)
	}
	answered := make(chan *ipc.Response, 1)
	go func() {
		resp, _ := ipc.Call(sock, &ipc.Request{Op: ipc.OpStatus})
		answered <- resp
	}()
	select {
	case <-answered:
		t.Fatal("a request was answered while every place was taken")
	case <-time.After(300 * time.Millisecond):
	}
	if n := len(srv.slots); n != maxRequests {
		t.Fatalf("%d places are taken, want %d", n, maxRequests)
	}
	// One of them goes away, and the waiting request is answered.
	conns[0].Close()
	select {
	case resp := <-answered:
		if resp == nil || !resp.OK {
			t.Fatalf("the waiting request: %+v", resp)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting request was not answered when a place came free")
	}
}
