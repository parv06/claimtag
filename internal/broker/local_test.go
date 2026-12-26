package broker

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claimtag/internal/daemon"
	"claimtag/internal/ipc"
	"claimtag/internal/vault"
)

// pretendListener makes the broker believe that the program listening on a
// port was started by the AI tool that tool names; "" for none.
func pretendListener(t *testing.T, tool func(port int) string) {
	t.Helper()
	old := listenerTool
	listenerTool = func(_ net.IP, port int) string { return tool(port) }
	t.Cleanup(func() { listenerTool = old })
}

func portOf(t *testing.T, hostport string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(hostport)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(p)
	return n
}

// On this machine a port belongs to whoever listens on it first. When that
// is a program an AI tool started, the original does not go there: the tool
// would only have to listen on the port of a service that is not running.
func TestOriginalIsNotSentToAProgramAnAIToolStarted(t *testing.T) {
	var apiPort atomic.Int64
	var tool atomic.Value
	tool.Store("Claude Code")
	pretendListener(t, func(port int) string {
		if int64(port) == apiPort.Load() {
			return tool.Load().(string)
		}
		return ""
	})
	w := setupWith(t, nil, daemon.Config{AllowAgentCallers: true}, Config{})
	apiPort.Store(int64(portOf(t, strings.TrimPrefix(w.api.URL, "https://"))))

	got := w.send("GET", "/api/v1/x", "Bearer "+w.mask, nil)
	if got.status != http.StatusBadGateway || !strings.Contains(got.body, "was started by Claude Code") {
		t.Fatalf("status %d, body %q", got.status, got.body)
	}
	if n := len(w.api.requests()); n != 0 {
		t.Fatalf("%d requests reached a program that an AI tool started", n)
	}
	if l := w.brokerLog(); len(l) != 1 || l[0].Result != "error" || !strings.Contains(l[0].Reason, "was started by Claude Code") {
		t.Fatalf("audit log: %+v", l)
	}

	// The same destination, served by a program that no AI tool started.
	tool.Store("")
	if got := w.send("GET", "/api/v1/x", "Bearer "+w.mask, nil); got.status != 200 {
		t.Fatalf("status %d, body %q", got.status, got.body)
	}
	if seen := w.api.requests(); len(seen) != 1 || !seen[0].hadKey {
		t.Fatalf("the API saw %+v", seen)
	}
}

// The same for a key that a gate puts in. A request that brings its own key
// may go to such a program (a model that runs on this machine, started by an
// AI tool, is nothing unusual), and the connection it leaves open must not be
// the one on which the key from the vault goes out.
func TestGateKeyIsNotSentToAProgramAnAIToolStarted(t *testing.T) {
	var tool atomic.Value
	tool.Store("Claude Code")
	pretendListener(t, func(int) string { return tool.Load().(string) })
	ai := newAIService(t, "https://elsewhere.test")
	w := setupWith(t, nil, daemon.Config{AllowAgentCallers: true}, Config{Gates: MergeGates(true, []GateSpec{{Name: "ai", Upstream: ai.URL}})})
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "OTHER", Binding: &vault.Binding{Alias: "aikey", Scheme: "https",
		Host: strings.TrimPrefix(ai.URL, "https://"), Methods: []string{"POST"}, PathPrefix: "/v1", Header: "X-Api-Key"}})
	withMask := func(r *http.Request) { r.Header.Set("X-Api-Key", w.otherMask) }

	if got := w.ask("/v1/messages", `{}`, nil); got.status != 200 {
		t.Fatalf("a request with the tool's own key: %d %s", got.status, got.body)
	}
	before := ai.count()
	got := w.ask("/v1/messages", `{}`, withMask)
	if got.status != http.StatusBadGateway || !strings.Contains(got.body, "was started by Claude Code") {
		t.Errorf("status %d, body %q", got.status, got.body)
	}
	if n := ai.count(); n != before {
		t.Fatalf("%d request(s) reached a program that an AI tool started", n-before)
	}
	if l := w.lastLog(); l.Result != "error" || !strings.Contains(l.Reason, "was started by Claude Code") {
		t.Errorf("the log: %+v", l)
	}
	tool.Store("")
	if got := w.ask("/v1/messages", `{}`, withMask); got.status != 200 {
		t.Fatalf("status %d, body %q", got.status, got.body)
	}
	if req, _ := ai.last(t); req.Header.Get("X-Api-Key") != otherValue {
		t.Error("the key did not arrive")
	}
}

func TestPGOriginalIsNotSentToAProgramAnAIToolStarted(t *testing.T) {
	var dbPort atomic.Int64
	pretendListener(t, func(port int) string {
		if int64(port) == dbPort.Load() {
			return "Codex"
		}
		return ""
	})
	w := setupWith(t, nil, daemon.Config{AllowAgentCallers: true}, Config{})
	db, pool := newFakePG(t, "scram", false)
	dbPort.Store(int64(portOf(t, db.ln.Addr().String())))
	pg, err := StartPG(w.srv, PGConfig{Addr: "127.0.0.1:0", RootCAs: pool})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	p := &pgWorld{world: w, pg: pg, db: db}
	p.mask = w.call(&ipc.Request{Op: ipc.OpAdd, Name: "DB_PASSWORD", Value: []byte(dbPassword)}).Secret.Mask
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "DB_PASSWORD", Binding: &vault.Binding{
		Alias: "db", Scheme: "postgres", Host: db.ln.Addr().String(), Database: "shop", User: "app"}})
	if c, refusal := p.connect("app", "shop", p.mask); c != nil || !strings.Contains(refusal, "was started by Codex") {
		t.Fatalf("answer: %q", refusal)
	}
	if n := len(db.seen()); n != 0 {
		t.Fatalf("%d connections reached a database that an AI tool started", n)
	}
	if l := p.pgLogN(1); len(l) != 1 || l[0].Result != "error" || !strings.Contains(l[0].Reason, "was started by Codex") {
		t.Fatalf("audit log: %+v", l)
	}
}

// With --agent-listeners allow nobody is asked who listens.
func TestListenerIsNotLookedAtWhenTheOwnerSaidSo(t *testing.T) {
	asked := atomic.Int64{}
	pretendListener(t, func(int) string { asked.Add(1); return "Claude Code" })
	w := setup(t, nil)
	if got := w.send("GET", "/api/v1/x", "Bearer "+w.mask, nil); got.status != 200 {
		t.Fatalf("status %d, body %q", got.status, got.body)
	}
	if asked.Load() != 0 {
		t.Fatal("the listener was looked at although the service was told not to")
	}
}

// The rules of the check that runs when a connection is made.
func TestUpstreamGuard(t *testing.T) {
	pretendListener(t, func(port int) string {
		if port == 7001 {
			return "Claude Code"
		}
		return ""
	})
	for _, tc := range []struct {
		name                                  string
		allowPrivate, v6Loopback, agentListen bool
		addr                                  string
		want                                  error
		wantAgent, wantSkipped                bool
	}{
		{name: "a public address", addr: "93.184.216.34:443"},
		{name: "a private address without the owner's word", addr: "10.0.0.5:443", want: errPrivateAddr},
		{name: "a private address with it", allowPrivate: true, addr: "10.0.0.5:443"},
		{name: "loopback without the owner's word", addr: "127.0.0.1:8080", want: errPrivateAddr},
		{name: "IPv4 loopback reached through a name", allowPrivate: true, addr: "127.0.0.1:8080"},
		{name: "IPv6 loopback reached through a name", allowPrivate: true, addr: "[::1]:8080", want: errV6Loopback, wantSkipped: true},
		{name: "IPv6 loopback named by the binding", allowPrivate: true, v6Loopback: true, addr: "[::1]:8080"},
		{name: "another IPv6 address reached through a name", addr: "[2606:4700::1111]:443"},
		{name: "a listener that an AI tool started", allowPrivate: true, addr: "127.0.0.1:7001", wantAgent: true},
		{name: "the same on the IPv6 loopback address", allowPrivate: true, v6Loopback: true, addr: "[::1]:7001", wantAgent: true},
		{name: "the same when the owner allowed it", allowPrivate: true, agentListen: true, addr: "127.0.0.1:7001"},
		{name: "the same port on another machine", addr: "93.184.216.34:7001"},
	} {
		var skipped atomic.Bool
		err := upstreamGuard(tc.allowPrivate, tc.v6Loopback, tc.agentListen, &skipped)(context.Background(), "tcp", tc.addr, nil)
		var agent *agentListenerError
		switch {
		case tc.wantAgent:
			if !errors.As(err, &agent) || agent.tool != "Claude Code" {
				t.Errorf("%s: %v, want the refusal of a listener an AI tool started", tc.name, err)
			}
		case !errors.Is(err, tc.want) || (tc.want == nil && err != nil):
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
		if skipped.Load() != tc.wantSkipped {
			t.Errorf("%s: skipped = %v", tc.name, skipped.Load())
		}
	}
}

// accepts counts the connections a listener takes.
func accepts(ln net.Listener) *atomic.Int64 {
	var n atomic.Int64
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			n.Add(1)
			c.Close()
		}
	}()
	return &n
}

// A name such as localhost stands for 127.0.0.1 and for ::1, and which of
// them is tried first differs from one system to the next. A program that
// listens on the one the real service does not use must not be handed the
// connection.
func TestANameNeverLeadsToTheIPv6Loopback(t *testing.T) {
	var v6, v4 net.Listener
	for try := 0; try < 20 && v4 == nil; try++ {
		var err error
		if v6, err = net.Listen("tcp6", "[::1]:0"); err != nil {
			t.Skip("no IPv6 loopback address here: ", err)
		}
		port := v6.Addr().(*net.TCPAddr).Port
		if v4, err = net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port)); err != nil {
			v6.Close() // the port is taken on the other address: another one
			v4 = nil
		}
	}
	if v4 == nil {
		t.Skip("no port that is free on both loopback addresses")
	}
	defer v4.Close()
	defer v6.Close()
	on6, on4 := accepts(v6), accepts(v4)
	port := strconv.Itoa(v4.Addr().(*net.TCPAddr).Port)
	dial := upstreamDialer(true, true)

	for i := 0; i < 5; i++ {
		c, err := dial(context.Background(), "tcp", "localhost:"+port)
		if err != nil {
			t.Fatalf("localhost: %v", err)
		}
		c.Close()
	}
	// A name that stands for ::1 alone, where the system knows one.
	only6 := ""
	for _, name := range []string{"ip6-localhost", "ip6-loopback", "localhost6"} {
		if addrs, err := net.LookupHost(name); err == nil && len(addrs) > 0 && addrs[0] == "::1" {
			only6 = name
			break
		}
	}
	if only6 != "" {
		_, err := dial(context.Background(), "tcp", only6+":"+port)
		var skipped *v6SkippedError
		if !errors.As(err, &skipped) {
			t.Fatalf("%s: %v, want the refusal of the IPv6 loopback address", only6, err)
		}
		if !strings.Contains(upstreamError(err), "bind the host as [::1]:PORT") {
			t.Errorf("the refusal does not say what to do: %q", upstreamError(err))
		}
	}
	time.Sleep(100 * time.Millisecond)
	if n := on6.Load(); n != 0 {
		t.Fatalf("%d connections went to the IPv6 loopback address through a name", n)
	}
	if n := on4.Load(); n != 5 {
		t.Fatalf("%d of 5 connections reached 127.0.0.1", n)
	}
	// Named in so many words, it is where the connection goes.
	c, err := dial(context.Background(), "tcp", "[::1]:"+port)
	if err != nil {
		t.Fatalf("[::1]: %v", err)
	}
	c.Close()
	time.Sleep(100 * time.Millisecond)
	if on6.Load() != 1 {
		t.Fatal("a connection to [::1] did not reach the IPv6 loopback address")
	}
}

// The binding may name the IPv6 loopback address, and no other IPv6 address.
func TestBindingMayNameTheIPv6Loopback(t *testing.T) {
	for host, want := range map[string]bool{
		"[::1]:8080": true, "[::1]": true, "127.0.0.1:8080": true, "localhost:8080": true,
		"[2001:db8::1]:443": false, "::1": false, "[::1": false, "[::1]:": false, "[::1]x:80": false, "[localhost]:80": false,
	} {
		b := vault.Binding{Alias: "local", Scheme: "http", Host: host, Methods: []string{"GET"}, PathPrefix: "/", Header: "Authorization", HeaderScheme: "Bearer"}
		if err := b.Validate(); (err == nil) != want {
			t.Errorf("http://%s: %v, want accepted = %v", host, err, want)
		}
	}
	pg := vault.Binding{Alias: "db", Scheme: "postgres", Host: "[::1]:5432", TLS: "off"}
	if err := pg.Validate(); err != nil {
		t.Errorf("postgres at [::1] without TLS: %v", err)
	}
	if !literalPrivate("[::1]:8080") || !literalPrivate("[::1]") {
		t.Error("literalPrivate does not know [::1]")
	}
}

// A request through the broker to a service on the IPv6 loopback address.
func TestBoundIPv6LoopbackIsReached(t *testing.T) {
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skip("no IPv6 loopback address here: ", err)
	}
	gotKey := atomic.Bool{}
	local := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		gotKey.Store(r.Header.Get("Authorization") == "Bearer "+otherValue)
	}))
	local.Listener.Close()
	local.Listener = ln
	local.Start()
	defer local.Close()
	w := setup(t, nil)
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "OTHER", Binding: &vault.Binding{
		Alias: "local6", Scheme: "http", Host: ln.Addr().String(), Methods: []string{"GET"}, PathPrefix: "/", Header: "Authorization", HeaderScheme: "Bearer"}})
	if got := w.send("GET", "/local6/x", "Bearer "+w.otherMask, nil); got.status != 200 {
		t.Fatalf("status %d, body %q", got.status, got.body)
	}
	if !gotKey.Load() {
		t.Fatal("the service on [::1] did not receive the original")
	}
}
