package broker

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"claimtag/internal/daemon"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/leakscan"
	"claimtag/internal/paths"
	"claimtag/internal/vault"
)

// All values are made up.
const (
	testPass   = "FAKE-test-passphrase-not-real"
	apiKey     = "sk_" + "test_FAKEbrokerTEST4f8Kq2ZxW7pLm9Tn3Rb6"
	otherValue = "FAKE-broker-other-secret-0001"
)

// fakeAPI stands in for the service a key belongs to.
type fakeAPI struct {
	*httptest.Server
	mu   sync.Mutex
	seen []seenRequest
	// release lets the answer to /v1/slow come to its end.
	release chan struct{}
}

type seenRequest struct {
	method, path, query, host string
	hadKey                    bool // the Authorization header held "Bearer <original>"
	hadMask                   bool
	acceptEncoding            string
	body                      string
	ranges                    string // the Range and If-Range headers, as they arrived
}

func (f *fakeAPI) requests() []seenRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]seenRequest(nil), f.seen...)
}

func newFakeAPI(t *testing.T, elsewhere string) *fakeAPI {
	f := &fakeAPI{release: make(chan struct{})}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		auth := r.Header.Get("Authorization")
		f.mu.Lock()
		f.seen = append(f.seen, seenRequest{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, host: r.Host,
			hadKey: auth == "Bearer "+apiKey, hadMask: strings.Contains(auth, "ctag_"),
			acceptEncoding: r.Header.Get("Accept-Encoding"), body: string(body),
			ranges: r.Header.Get("Range") + r.Header.Get("If-Range")})
		f.mu.Unlock()
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/echo"):
			// A careless API that repeats the key it was given.
			w.Header().Set("X-Debug-Auth", auth)
			fmt.Fprintf(w, `{"you_sent":%q,"padding":%q}`, auth, strings.Repeat("x", 9000))
		case strings.HasPrefix(r.URL.Path, "/v1/redirect"):
			http.Redirect(w, r, elsewhere+"/stolen", http.StatusFound)
		case strings.HasPrefix(r.URL.Path, "/v1/odd-status"):
			// A status that is no HTTP status, written by hand: the
			// server's own WriteHeader would not send it.
			conn, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			buf.WriteString("HTTP/1.1 099 Odd\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
			buf.Flush()
			conn.Close()
		case strings.HasPrefix(r.URL.Path, "/v1/slow"):
			// An answer that starts and then takes its time.
			fmt.Fprint(w, "first\n")
			w.(http.Flusher).Flush()
			<-f.release
			fmt.Fprint(w, "last\n")
		default:
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"ok":true}`)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

type world struct {
	t               *testing.T
	sock, auditPath string
	srv             *daemon.Server
	b               *Broker
	api             *fakeAPI
	elsewhereHits   *int
	mask, otherMask string
	base            string
}

func setup(t *testing.T, roots func(api *fakeAPI) *x509.CertPool) *world {
	t.Helper()
	// AllowAgentCallers: this test may itself be run by an AI tool, and its
	// binds are the owner's. The refusal has its own tests in internal/daemon.
	// AllowAgentListeners, for the same reason: the servers that stand in
	// for an API or a database run inside this test. That refusal has its
	// own tests in local_test.go.
	return setupWith(t, roots, daemon.Config{AllowAgentCallers: true, AllowAgentListeners: true}, Config{})
}

// setupWith is setup with the service's and the broker's settings given.
func setupWith(t *testing.T, roots func(api *fakeAPI) *x509.CertPool, dcfg daemon.Config, bcfg Config) *world {
	t.Helper()
	dir, err := os.MkdirTemp("", "ctb")
	if err != nil {
		t.Fatal(err)
	}
	p := paths.Paths{Socket: filepath.Join(dir, "s"), Vault: filepath.Join(dir, "vault.json"), Audit: filepath.Join(dir, "audit.jsonl")}
	dcfg.Paths = p
	srv, err := daemon.New(dcfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go srv.Serve()

	hits := 0
	var hitsMu sync.Mutex
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitsMu.Lock()
		hits++
		hitsMu.Unlock()
	}))
	api := newFakeAPI(t, elsewhere.URL)
	pool := x509.NewCertPool()
	pool.AddCert(api.Certificate())
	if roots != nil {
		pool = roots(api)
	}
	bcfg.Addr, bcfg.RootCAs = "127.0.0.1:0", pool
	b, err := Start(srv, bcfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close(); srv.Close(); elsewhere.Close(); os.RemoveAll(dir) })

	w := &world{t: t, sock: p.Socket, auditPath: p.Audit, srv: srv, b: b, api: api, elsewhereHits: &hits, base: "http://" + b.Addr()}
	w.call(&ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	w.mask = w.call(&ipc.Request{Op: ipc.OpAdd, Name: "API_KEY", Value: []byte(apiKey)}).Secret.Mask
	w.otherMask = w.call(&ipc.Request{Op: ipc.OpAdd, Name: "OTHER", Value: []byte(otherValue)}).Secret.Mask
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "API_KEY", Binding: &vault.Binding{
		Alias: "api", Scheme: "https", Host: strings.TrimPrefix(api.URL, "https://"),
		Methods: []string{"GET", "POST"}, PathPrefix: "/v1", Header: "Authorization", HeaderScheme: "Bearer"}})
	return w
}

func (w *world) call(req *ipc.Request) *ipc.Response {
	w.t.Helper()
	if req.Op == ipc.OpBind && req.Passphrase == nil {
		req.Passphrase = []byte(testPass) // the owner approves the destination
	}
	resp, err := ipc.Call(w.sock, req)
	if err != nil || !resp.OK {
		w.t.Fatalf("%s: %v %+v", req.Op, err, resp)
	}
	return resp
}

type answer struct {
	status int
	header http.Header
	body   string
}

// send makes one request to the broker. change may alter it before it goes out.
func (w *world) send(method, path, auth string, change func(*http.Request)) answer {
	w.t.Helper()
	req, err := http.NewRequest(method, w.base+path, strings.NewReader("payload"))
	if err != nil {
		w.t.Fatal(err)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if change != nil {
		change(req)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return answer{resp.StatusCode, resp.Header, string(body)}
}

type logLine struct {
	Op, Result, Reason, Received string
	Caller                       struct{ PID, UID int }
	SecretIDs                    []string `json:"secret_ids"`
	Dest                         *struct {
		Alias, Host, Method string
		PathPrefix          string `json:"path_prefix"`
		Status              int
	}
}

func (w *world) brokerLog() []logLine { return w.logOf("broker") }

// logOf returns the lines of the audit log for one kind of work.
func (w *world) logOf(op string) []logLine {
	w.t.Helper()
	raw, err := os.ReadFile(w.auditPath)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, s := range []string{apiKey, otherValue, testPass} {
		if found := leakscan.Find(raw, []byte(s)); len(found) > 0 {
			w.t.Fatalf("the audit log holds an original or the passphrase (as %v)", found)
		}
	}
	var out []logLine
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var l logLine
		if err := json.Unmarshal(line, &l); err != nil {
			w.t.Fatalf("audit line is not JSON: %v", err)
		}
		if l.Op == op {
			out = append(out, l)
		}
	}
	return out
}

func TestAllowedRequestReachesTheBoundHostWithTheOriginal(t *testing.T) {
	w := setup(t, nil)
	got := w.send("POST", "/api/v1/charges/ch_1?limit=3&q=a%20b", "Bearer "+w.mask, nil)
	if got.status != 200 || got.body != `{"ok":true}` {
		t.Fatalf("status %d, body %q", got.status, got.body)
	}
	seen := w.api.requests()
	if len(seen) != 1 {
		t.Fatalf("the API saw %d requests", len(seen))
	}
	s := seen[0]
	if !s.hadKey || s.hadMask {
		t.Error("the API did not receive the original in the bound header")
	}
	if s.method != "POST" || s.path != "/v1/charges/ch_1" || s.query != "limit=3&q=a%20b" || s.body != "payload" {
		t.Errorf("the request was changed on the way: %+v", s)
	}
	if s.host != strings.TrimPrefix(w.api.URL, "https://") {
		t.Errorf("Host sent upstream: %q", s.host)
	}
	if s.acceptEncoding != "identity" {
		t.Errorf("Accept-Encoding sent upstream: %q", s.acceptEncoding)
	}
	log := w.brokerLog()
	if len(log) != 1 || log[0].Result != "ok" || log[0].Received != "upstream-response" || log[0].Dest == nil ||
		log[0].Dest.Alias != "api" || log[0].Dest.Status != 200 || log[0].Dest.Method != "POST" || len(log[0].SecretIDs) != 1 {
		t.Fatalf("audit entry: %+v", log)
	}
	// identity.CurrentUID, not os.Getuid: Windows has no numeric user id, and
	// the service uses the last part of the user's identifier in its place.
	if log[0].Caller.UID != identity.CurrentUID() {
		t.Errorf("the log names uid %d as the caller, want %d", log[0].Caller.UID, identity.CurrentUID())
	}
	if log[0].Caller.PID != os.Getpid() {
		t.Errorf("the log names pid %d as the caller, want this test, %d (best effort)", log[0].Caller.PID, os.Getpid())
	}
	// The same-shape mask is accepted too.
	shaped := w.call(&ipc.Request{Op: ipc.OpAdd, Name: "SHAPED", Value: []byte("sk_" + "test_FAKEbrokerSHAPE0000aaaa1111bbbb22"), Shape: true}).Secret
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "SHAPED", Binding: &vault.Binding{Alias: "shaped", Scheme: "https",
		Host: strings.TrimPrefix(w.api.URL, "https://"), Methods: []string{"GET"}, PathPrefix: "/", Header: "X-Api-Key"}})
	if got := w.send("GET", "/shaped/anything", "", func(r *http.Request) { r.Header.Set("X-Api-Key", shaped.ShapeMask) }); got.status != 200 {
		t.Errorf("a same-shape mask in a header without a scheme: status %d %s", got.status, got.body)
	}
}

func TestEveryRefusal(t *testing.T) {
	w := setup(t, nil)
	good := "Bearer " + w.mask
	cases := []struct {
		name, method, path, auth string
		change                   func(*http.Request)
		status                   int
		reason                   string
	}{
		{"foreign Host header", "GET", "/api/v1/x", good, func(r *http.Request) { r.Host = "evil.example" }, 421, "Host header"},
		{"Host header with another port", "GET", "/api/v1/x", good, func(r *http.Request) { r.Host = "127.0.0.1:1" }, 421, "Host header"},
		{"Host header naming localhost", "GET", "/api/v1/x", good, func(r *http.Request) { r.Host = "localhost:" + strings.Split(r.Host, ":")[1] }, 421, "Host header"},
		{"Origin header", "GET", "/api/v1/x", good, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, 403, "Origin"},
		{"Origin: null", "GET", "/api/v1/x", good, func(r *http.Request) { r.Header.Set("Origin", "null") }, 403, "Origin"},
		{"browser fetch metadata", "GET", "/api/v1/x", good, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403, "web page"},
		{"path outside the prefix", "GET", "/api/v2/x", good, nil, 403, "outside the binding's prefix"},
		{"path that only shares letters with the prefix", "GET", "/api/v10/x", good, nil, 403, "outside the binding's prefix"},
		{"no path at all", "GET", "/api", good, nil, 403, "outside the binding's prefix"},
		{"dot-dot segment", "GET", "/api/v1/../v2/x", good, func(r *http.Request) { r.URL.Path = "/api/v1/../v2/x" }, 400, "segment"},
		{"encoded dot-dot", "GET", "/api/v1/x", good, func(r *http.Request) { r.URL.Opaque = "/api/v1/%2e%2e/v2/x" }, 400, "encoded"},
		{"encoded slash", "GET", "/api/v1/x", good, func(r *http.Request) { r.URL.Opaque = "/api/v1%2f..%2fv2" }, 400, "encoded"},
		{"method not in the binding", "DELETE", "/api/v1/x", good, nil, 405, "method DELETE"},
		{"unknown alias", "GET", "/nope/v1/x", good, nil, 404, "alias"},
		{"unknown mask", "GET", "/api/v1/x", "Bearer ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa", nil, 403, "does not hold a mask"},
		{"the original itself", "GET", "/api/v1/x", "Bearer " + apiKey, nil, 403, "does not hold a mask"},
		{"the mask of another secret", "GET", "/api/v1/x", "Bearer " + w.otherMask, nil, 403, "another secret"},
		{"no header", "GET", "/api/v1/x", "", nil, 403, "must be present once"},
		{"header given twice", "GET", "/api/v1/x", good, func(r *http.Request) { r.Header.Add("Authorization", good) }, 403, "must be present once"},
		{"wrong header scheme", "GET", "/api/v1/x", "Basic " + w.mask, nil, 403, "must read"},
		{"mask without the scheme", "GET", "/api/v1/x", w.mask, nil, 403, "must read"},
	}
	for _, c := range cases {
		got := w.send(c.method, c.path, c.auth, c.change)
		if got.status != c.status || !strings.Contains(got.body, c.reason) || got.header.Get("X-Claimtag-Refused") != "1" {
			t.Errorf("%s: status %d, body %s; want %d with %q", c.name, got.status, strings.TrimSpace(got.body), c.status, c.reason)
		}
		if strings.Contains(got.body, apiKey) {
			t.Errorf("%s: the refusal repeats the original", c.name)
		}
	}
	if n := len(w.api.requests()); n != 0 {
		t.Fatalf("%d refused requests reached the API", n)
	}
	log := w.brokerLog()
	if len(log) != len(cases) {
		t.Fatalf("%d audit entries for %d refusals", len(log), len(cases))
	}
	for i, l := range log {
		if l.Result != "refused" || l.Received != "nothing" || !strings.Contains(l.Reason, cases[i].reason) {
			t.Errorf("%s: audit entry %+v", cases[i].name, l)
		}
	}
}

func TestProxyStyleRequestIsRefused(t *testing.T) {
	w := setup(t, nil)
	conn, err := net.Dial("tcp", w.b.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET http://evil.example/api/v1/x HTTP/1.1\r\nHost: %s\r\nAuthorization: Bearer %s\r\nConnection: close\r\n\r\n", w.b.Addr(), w.mask)
	raw, _ := io.ReadAll(conn)
	if !strings.HasPrefix(string(raw), "HTTP/1.1 400") || !strings.Contains(string(raw), "not a proxy") {
		t.Fatalf("answer: %.200s", raw)
	}
	if len(w.api.requests()) != 0 {
		t.Fatal("the request went upstream")
	}
}

func TestRedirectToAnotherHostIsNotFollowed(t *testing.T) {
	w := setup(t, nil)
	got := w.send("GET", "/api/v1/redirect", "Bearer "+w.mask, nil)
	if got.status != 302 || !strings.HasSuffix(got.header.Get("Location"), "/stolen") {
		t.Fatalf("status %d, Location %q: the redirect must be handed back as it is", got.status, got.header.Get("Location"))
	}
	if *w.elsewhereHits != 0 {
		t.Fatal("the broker followed a redirect to another host")
	}
	if log := w.brokerLog(); len(log) != 1 || log[0].Dest.Status != 302 {
		t.Fatalf("audit: %+v", log)
	}
}

func TestEchoedOriginalIsReplacedInHeadersAndBody(t *testing.T) {
	w := setup(t, nil)
	got := w.send("GET", "/api/v1/echo", "Bearer "+w.mask, nil)
	if got.status != 200 {
		t.Fatalf("status %d", got.status)
	}
	all := []byte(got.body + "\n" + fmt.Sprint(got.header))
	if found := leakscan.Find(all, []byte(apiKey)); len(found) > 0 {
		t.Fatalf("the answer holds the original (as %v)", found)
	}
	if !strings.Contains(got.body, `"you_sent":"Bearer `+w.mask+`"`) || got.header.Get("X-Debug-Auth") != "Bearer "+w.mask {
		t.Errorf("the mask is not where the original was: header %q", got.header.Get("X-Debug-Auth"))
	}
	if !strings.HasSuffix(got.body, strings.Repeat("x", 100)+`"}`) || len(got.body) < 9000 {
		t.Error("the rest of the answer was changed")
	}
	if log := w.brokerLog(); len(log) != 1 || !strings.Contains(log[0].Reason, "replaced by the mask") {
		t.Errorf("audit: %+v", log)
	}
}

func TestUntrustedCertificateStopsTheRequest(t *testing.T) {
	w := setup(t, func(*fakeAPI) *x509.CertPool { return x509.NewCertPool() }) // trusts nobody
	got := w.send("GET", "/api/v1/x", "Bearer "+w.mask, nil)
	if got.status != 502 || !strings.Contains(got.body, "certificate was not accepted") {
		t.Fatalf("status %d, body %s", got.status, got.body)
	}
	for _, s := range w.api.requests() {
		if s.hadKey {
			t.Fatal("the original was sent over a connection whose certificate was not accepted")
		}
	}
	if log := w.brokerLog(); len(log) != 1 || log[0].Result != "error" {
		t.Fatalf("audit: %+v", log)
	}
}

func TestLockedVaultRefuses(t *testing.T) {
	w := setup(t, nil)
	w.call(&ipc.Request{Op: ipc.OpLock})
	got := w.send("GET", "/api/v1/x", "Bearer "+w.mask, nil)
	if got.status != 503 || !strings.Contains(got.body, "locked") {
		t.Fatalf("status %d, body %s", got.status, got.body)
	}
	if len(w.api.requests()) != 0 {
		t.Fatal("a request went upstream from a locked vault")
	}
}

func TestPrivateAddressesNeedTheOwnersWord(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1": true, "10.1.2.3": true, "192.168.1.1": true, "172.16.0.1": true, "169.254.169.254": true,
		"100.64.0.1": true, "0.0.0.0": true, "::1": true, "fe80::1": true, "fd00::1": true, "::ffff:127.0.0.1": true,
		"8.8.8.8": false, "1.1.1.1": false, "2606:4700::1111": false,
	} {
		if got := privateAddr(net.ParseIP(addr)); got != want {
			t.Errorf("privateAddr(%s) = %v", addr, got)
		}
	}
	// The public client refuses to connect to this machine, whatever name led there.
	w := setup(t, nil)
	_, err := w.b.public.Get(w.api.URL + "/v1/x")
	if err == nil || !strings.Contains(err.Error(), errPrivateAddr.Error()) {
		t.Fatalf("the public client connected to a loopback address: %v", err)
	}
	if !literalPrivate("127.0.0.1:8443") || !literalPrivate("localhost") || literalPrivate("api.example.com:443") {
		t.Error("literalPrivate")
	}
}

func TestBrokerListensOnLoopbackOnly(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0", "192.168.1.5:0", "[::]:0", "example.com:80"} {
		if b, err := Start(nil, Config{Addr: addr}); err == nil {
			b.Close()
			t.Errorf("the broker agreed to listen on %s", addr)
		}
	}
}

func TestUnderPrefix(t *testing.T) {
	for _, c := range []struct {
		path, prefix string
		want         bool
	}{
		{"/v1", "/v1", true}, {"/v1/x", "/v1", true}, {"/v10", "/v1", false}, {"/v1x", "/v1", false},
		{"/v1/x", "/v1/", true}, {"/v1", "/v1/", false}, {"/anything", "/", true}, {"/", "/", true},
	} {
		if got := underPrefix(c.path, c.prefix); got != c.want {
			t.Errorf("underPrefix(%q, %q) = %v", c.path, c.prefix, got)
		}
	}
}
