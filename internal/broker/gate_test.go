package broker

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"claimtag/internal/daemon"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/vault"
)

// Made up, and put together so that no scanner takes this file for a leak.
var unknownKey = "ghp_" + "FAKEgateTEST4f8Kq2ZxW7pLm9QrS3tUvXy12"

// aiService stands in for an AI service. It keeps what it was sent.
type aiService struct {
	*httptest.Server
	mu   sync.Mutex
	got  []*http.Request
	body []string
	more chan struct{} // lets the answer to /v1/stream go on
}

func newAIService(t *testing.T, elsewhere string) *aiService {
	s := &aiService{more: make(chan struct{})}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.got, s.body = append(s.got, r), append(s.body, string(body))
		s.mu.Unlock()
		w.Header().Set("Request-Id", "req_1")
		switch r.URL.Path {
		case "/v1/stream":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: message_start\ndata: {}\n\n")
			w.(http.Flusher).Flush()
			<-s.more
			fmt.Fprint(w, "event: message_stop\ndata: {}\n\n")
		case "/v1/moved":
			http.Redirect(w, r, "/v1/messages?x=1", http.StatusTemporaryRedirect)
		case "/v1/away":
			http.Redirect(w, r, elsewhere+"/v1/messages", http.StatusTemporaryRedirect)
		case "/v1/repeat":
			_, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
			w.Header().Set("X-Echo", key)
			fmt.Fprint(w, "you sent "+r.Header.Get("Authorization"))
		case "/v1/busy":
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"type":"error"}`)
		default:
			fmt.Fprint(w, `{"ok":true}`)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *aiService) last(t *testing.T) (*http.Request, string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.got) == 0 {
		t.Fatal("nothing arrived at the service")
	}
	return s.got[len(s.got)-1], s.body[len(s.body)-1]
}

func (s *aiService) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.got)
}

func gateWorld(t *testing.T, change func(*Config)) (*world, *aiService) {
	t.Helper()
	ai := newAIService(t, "https://elsewhere.test")
	cfg := Config{Gates: MergeGates(true, []GateSpec{{Name: "ai", Upstream: ai.URL}})}
	if change != nil {
		change(&cfg)
	}
	return setupWith(t, nil, daemon.Config{AllowAgentCallers: true, AllowAgentListeners: true}, cfg), ai
}

// ask sends one request to the gate named ai.
func (w *world) ask(path, body string, change func(*http.Request)) answer {
	w.t.Helper()
	return w.send("POST", "/gate/ai"+path, "", func(r *http.Request) {
		r.Body, r.ContentLength = io.NopCloser(strings.NewReader(body)), int64(len(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Api-Key", "FAKE-the-tools-own-key")
		if change != nil {
			change(r)
		}
	})
}

func (w *world) lastLog() logLine {
	w.t.Helper()
	log := w.logOf("gate")
	if len(log) == 0 {
		w.t.Fatal("no line for a gate in the log")
	}
	return log[len(log)-1]
}

func TestGateTakesSecretsOut(t *testing.T) {
	w, ai := gateWorld(t, nil)
	clean := `{ "model":"m" , "messages":[{"role":"user","content":"nothing to see"}] }`
	got := w.ask("/v1/messages?beta=true", clean, func(r *http.Request) {
		r.Header.Set("Anthropic-Beta", "a-1,b-2")
		r.Header.Set("Authorization", "Bearer FAKE-login")
	})
	req, body := ai.last(t)
	if got.status != 200 || got.body != `{"ok":true}` || got.header.Get("Request-Id") != "req_1" || got.header.Get("X-Claimtag-Masked") != "" {
		t.Errorf("the answer: %+v", got)
	}
	if body != clean || req.Method != "POST" || req.URL.String() != "/v1/messages?beta=true" || req.ContentLength != int64(len(clean)) ||
		req.Header.Get("Anthropic-Beta") != "a-1,b-2" || req.Header.Get("X-Api-Key") != "FAKE-the-tools-own-key" ||
		req.Header.Get("Authorization") != "Bearer FAKE-login" || req.Host != strings.TrimPrefix(ai.URL, "https://") {
		t.Errorf("what arrived: %s %s %s\n%v\n%s", req.Method, req.Host, req.URL, req.Header, body)
	}

	got = w.ask("/v1/messages", `{"messages":[{"role":"user","content":"use `+otherValue+` and `+unknownKey+`"}]}`, nil)
	_, body = ai.last(t)
	if want := `{"messages":[{"role":"user","content":"use ` + w.otherMask + ` and [hidden by claimtag: GitHub token (1)]"}]}`; body != want {
		t.Errorf("arrived %s\nwant    %s", body, want)
	}
	if got.header.Get("X-Claimtag-Masked") != "2" {
		t.Errorf("the answer's headers: %v", got.header)
	}
	l := w.lastLog()
	if l.Op != "gate" || l.Result != "ok" || l.Received != "upstream-response" || len(l.SecretIDs) != 1 || l.Dest == nil || l.Dest.Alias != "ai" || l.Dest.Status != 200 ||
		!strings.Contains(l.Reason, "1 original(s), 1 value(s)") || strings.Contains(l.Reason, "FAKE") {
		t.Errorf("the log: %+v %+v", l, l.Dest)
	}

	// The tool sees the service's own errors.
	if got := w.ask("/v1/busy", `{}`, nil); got.status != 429 || got.header.Get("Retry-After") != "7" || got.body != `{"type":"error"}` {
		t.Errorf("an error of the service: %+v", got)
	}
}

// The tool has a mask in place of its key for the service, and the gate puts
// the key in.
func TestGateKeyFromTheVault(t *testing.T) {
	w, ai := gateWorld(t, nil)
	bind := func(host, header, scheme string) {
		w.call(&ipc.Request{Op: ipc.OpBind, Name: "OTHER", Binding: &vault.Binding{Alias: "aikey", Scheme: "https", Host: host,
			Methods: []string{"POST"}, PathPrefix: "/v1", Header: header, HeaderScheme: scheme}})
	}
	with := func(name, value string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Del("X-Api-Key"); r.Header.Set(name, value) }
	}
	host := strings.TrimPrefix(ai.URL, "https://")
	before := ai.count()
	if got := w.ask("/v1/messages", `{}`, with("X-Api-Key", w.otherMask)); got.status != 403 || !strings.Contains(got.body, "is not bound") {
		t.Errorf("a secret that is bound to nothing: %d %s", got.status, got.body)
	}
	bind("elsewhere.test", "X-Api-Key", "")
	if got := w.ask("/v1/messages", `{}`, with("X-Api-Key", w.otherMask)); got.status != 403 || !strings.Contains(got.body, "is not bound") {
		t.Errorf("a secret that is bound to another host: %d %s", got.status, got.body)
	}
	bind(host, "X-Api-Key", "")
	for name, c := range map[string]struct {
		path   string
		change func(*http.Request)
		status int
	}{
		"in another header":        {"/v1/messages", with("Authorization", "Bearer "+w.otherMask), 403},
		"a path that is not bound": {"/v2/messages", with("X-Api-Key", w.otherMask), 403},
		"a path with two readings": {"/v1/%2e%2e/x", with("X-Api-Key", w.otherMask), 400},
		"in the address":           {"/v1/messages?key=" + w.otherMask, nil, 403},
		"with a method that is not bound": {"/v1/messages", func(r *http.Request) {
			with("X-Api-Key", w.otherMask)(r)
			r.Header.Set("X-Http-Method-Override", "DELETE")
		}, 405},
	} {
		if got := w.ask(c.path, `{}`, c.change); got.status != c.status {
			t.Errorf("%s: %d %s", name, got.status, got.body)
		}
	}
	if n := ai.count(); n != before {
		t.Fatalf("%d request(s) went out", n-before)
	}

	got := w.ask("/v1/messages", `{"a":"the key is `+otherValue+`"}`, with("X-Api-Key", w.otherMask))
	req, body := ai.last(t)
	if got.status != 200 || req.Header.Get("X-Api-Key") != otherValue || body != `{"a":"the key is `+w.otherMask+`"}` || req.Header.Get("Accept-Encoding") != "identity" {
		t.Errorf("%d %s, arrived %v with %s", got.status, got.body, req.Header, body)
	}
	if l := w.lastLog(); len(l.SecretIDs) == 0 || !strings.Contains(l.Reason, "the tool's key came from the vault") {
		t.Errorf("the log: %+v", l)
	}
	bind(host, "Authorization", "Bearer")
	w.ask("/v1/messages", `{}`, with("Authorization", "bearer "+w.otherMask))
	if req, _ := ai.last(t); req.Header.Get("Authorization") != "Bearer "+otherValue {
		t.Error("the key did not arrive in the header Authorization")
	}
	// An answer that repeats the key does not carry it back, and is still
	// passed on as it comes.
	if got := w.ask("/v1/repeat", `{}`, with("Authorization", "Bearer "+w.otherMask)); got.body != "you sent Bearer "+w.otherMask || got.header.Get("X-Echo") != w.otherMask {
		t.Errorf("the answer: %q %v", got.body, got.header)
	}
	if l := w.lastLog(); !strings.Contains(l.Reason, "the answer held an original") {
		t.Errorf("the log: %+v", l)
	}
	streams(t, w, ai, map[string]string{"Authorization": "Bearer " + w.otherMask})
}

// Where a tool shows its own key, an original of the vault may stand: the key
// can be in both places. One that belongs somewhere else may not.
func TestGateOriginalAsKey(t *testing.T) {
	w, ai := gateWorld(t, nil)
	if got := w.ask("/v1/messages", `{}`, func(r *http.Request) { r.Header.Set("X-Api-Key", otherValue) }); got.status != 200 {
		t.Errorf("a key that is in the vault, too: %d %s", got.status, got.body)
	}
	before := ai.count()
	for name, change := range map[string]func(*http.Request){
		"X-Api-Key":     func(r *http.Request) { r.Header.Set("X-Api-Key", apiKey) },
		"Authorization": func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+apiKey) },
		"Cookie":        func(r *http.Request) { r.Header.Set("Cookie", "a=1; session="+apiKey) },
		"the address":   func(r *http.Request) { r.URL.RawQuery = "key=" + apiKey },
	} {
		got := w.ask("/v1/messages", `{}`, change)
		if got.status != 422 || !strings.Contains(got.body, "bound to another host") || strings.Contains(got.body, apiKey) {
			t.Errorf("the original of another service in %s: %d %s", name, got.status, got.body)
		}
	}
	if n := ai.count(); n != before {
		t.Errorf("%d request(s) went out", n-before)
	}
}

// With --gate-keys vault nothing goes to another account at the service: a tool
// that was talked into it could send texts there with somebody else's key.
func TestGateVaultKeys(t *testing.T) {
	w, ai := gateWorld(t, func(c *Config) { c.GateKeys = KeysVault })
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "OTHER", Binding: &vault.Binding{Alias: "aikey", Scheme: "https",
		Host: strings.TrimPrefix(ai.URL, "https://"), Methods: []string{"POST"}, PathPrefix: "/v1", Header: "X-Api-Key"}})
	for name, change := range map[string]func(*http.Request){
		"another key": nil, // the one that ask sends by itself
		"another key beside the mask": func(r *http.Request) {
			r.Header.Set("X-Api-Key", w.otherMask)
			r.Header.Set("Authorization", "Bearer FAKE")
		},
		"a key in the address":         func(r *http.Request) { r.Header.Set("X-Api-Key", w.otherMask); r.URL.RawQuery = "access_token=FAKE" },
		"a key in a header of its own": func(r *http.Request) { r.Header.Set("X-Api-Key", w.otherMask); r.Header.Set("X-Other-Token", "FAKE") },
		"a cookie":                     func(r *http.Request) { r.Header.Del("X-Api-Key"); r.Header.Set("Cookie", "a=FAKE") },
		"a bundle of requests": func(r *http.Request) {
			r.Header.Set("X-Api-Key", w.otherMask)
			r.Header.Set("Content-Type", "multipart/mixed; boundary=b")
		},
	} {
		if got := w.ask("/v1/messages", `{}`, change); got.status != 403 || !strings.Contains(got.body, "from the vault only") {
			t.Errorf("%s: %d %s", name, got.status, got.body)
		}
	}
	if n := ai.count(); n != 0 {
		t.Fatalf("%d request(s) went out", n)
	}
	for name, change := range map[string]func(*http.Request){
		"the mask": func(r *http.Request) {
			r.Header.Set("X-Api-Key", w.otherMask)
			r.Header.Set("Idempotency-Key", "FAKE-1")
		},
		"no key":       func(r *http.Request) { r.Header.Del("X-Api-Key") },
		"an empty key": func(r *http.Request) { r.Header.Set("X-Api-Key", "") },
	} {
		if got := w.ask("/v1/messages", `{}`, change); got.status != 200 {
			t.Errorf("%s: %d %s", name, got.status, got.body)
		}
	}
	if st := w.call(&ipc.Request{Op: ipc.OpStatus}).Status; st.GateKeys != "vault" {
		t.Errorf("the status says %q", st.GateKeys)
	}
}

// The rule for containers can be lifted, and then holds for nobody.
func TestGateAnyKey(t *testing.T) {
	sock := filepath.Join(shortDir(t), "broker.sock")
	w, _ := gateWorld(t, func(c *Config) { c.Socket, c.GateKeys = sock, KeysAny })
	client := overSocket(t, sock)
	req, _ := http.NewRequest("POST", "http://127.0.0.1:4711/gate/ai/v1/messages", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer FAKE")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("a key of its own with --gate-keys any: %d", resp.StatusCode)
	}
	if st := w.call(&ipc.Request{Op: ipc.OpStatus}).Status; st.GateKeys != "any" {
		t.Errorf("the status says %q", st.GateKeys)
	}
}

// shortDir is a folder with a path that a socket can have.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ctb")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// overSocket is a client whose every connection goes to a socket.
func overSocket(t *testing.T, sock string) *http.Client {
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	t.Cleanup(client.CloseIdleConnections)
	return client
}

func TestGateKnownOnly(t *testing.T) {
	w, ai := gateWorld(t, func(c *Config) { c.GateKnownOnly = true })
	w.ask("/v1/messages", `{"a":"`+otherValue+`","b":"`+unknownKey+`"}`, nil)
	if _, body := ai.last(t); body != `{"a":"`+w.otherMask+`","b":"`+unknownKey+`"}` {
		t.Errorf("arrived %s", body)
	}
}

// Nothing goes out that could not be looked at.
func TestGateRefuses(t *testing.T) {
	w, ai := gateWorld(t, nil)
	defer func(was int) { gateLimit = was }(gateLimit)
	gateLimit = 4 << 10
	zipped := func(s string) string {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		io.WriteString(z, s)
		z.Close()
		return b.String()
	}
	encoding := func(e string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Content-Encoding", e) }
	}
	before := ai.count()
	for _, c := range []struct {
		name, path, body string
		change           func(*http.Request)
		status           int
		says             string
	}{
		{"not JSON", "/v1/messages", `{"a":`, nil, 400, "not valid JSON"},
		{"too large", "/v1/messages", `"` + strings.Repeat("a ", 3<<10) + `"`, nil, 413, "larger than"},
		{"too large once it is unpacked", "/v1/messages", zipped(`"` + strings.Repeat("a ", 3<<10) + `"`), encoding("gzip"), 413, "larger than"},
		{"zstd", "/v1/messages", "(\xb5/\xfd", encoding("zstd"), 415, "cannot read"},
		{"packed twice", "/v1/messages", zipped(zipped(`{}`)), encoding("gzip, gzip"), 415, "twice"},
		{"no gzip", "/v1/messages", `{}`, encoding("gzip"), 400, "is not"},
		{"an original in the path", "/v1/" + otherValue, `{}`, nil, 422, "address or a header"},
		{"an original in the query", "/v1/messages?q=" + otherValue, `{}`, nil, 422, "address or a header"},
		{"an original in a header", "/v1/messages", `{}`, func(r *http.Request) { r.Header.Set("X-Note", otherValue) }, 422, "address or a header"},
		{"a WebSocket", "/v1/responses", ``, func(r *http.Request) {
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", "websocket")
		}, 426, "WebSocket"},
		{"a web page", "/v1/messages", `{}`, func(r *http.Request) { r.Header.Set("Origin", "https://evil.test") }, 403, "web page"},
		{"another name for this machine", "/v1/messages", `{}`, func(r *http.Request) { r.Host = "evil.test:80" }, 421, "Host"},
	} {
		got := w.ask(c.path, c.body, c.change)
		if got.status != c.status || !strings.Contains(got.body, c.says) || !strings.Contains(got.body, `"claimtag_gate"`) || strings.Contains(got.body, otherValue) {
			t.Errorf("%s: %d %s", c.name, got.status, got.body)
		}
		if retry := got.header.Get("X-Should-Retry"); (retry == "false") != (c.status < 500) {
			t.Errorf("%s: X-Should-Retry is %q", c.name, retry)
		}
		if l := w.lastLog(); l.Op != "gate" || l.Result != "refused" || l.Received != "nothing" {
			t.Errorf("%s: the log has %+v", c.name, l)
		}
	}
	for _, path := range []string{"/gate/none/v1/messages", "/gate/AI/v1", "/gate/%61i/v1", "/gate//v1", "/gate", "/gate/"} {
		if got := w.send("POST", path, "", nil); got.status != 404 || !strings.Contains(got.body, "claimtag status --gates") {
			t.Errorf("%s: %d %s", path, got.status, got.body)
		}
	}
	w.call(&ipc.Request{Op: ipc.OpLock})
	if got := w.ask("/v1/messages", `{}`, nil); got.status != 423 || !strings.Contains(got.body, "claimtag unlock") || got.header.Get("X-Should-Retry") != "false" {
		t.Errorf("a locked vault: %d %s", got.status, got.body)
	}
	if n := ai.count(); n != before {
		t.Errorf("%d request(s) went out", n-before)
	}
}

func TestGateReadsGzipAndOtherBodies(t *testing.T) {
	w, ai := gateWorld(t, nil)
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	io.WriteString(z, `{"a":"`+otherValue+`"}`)
	z.Close()
	w.ask("/v1/messages", b.String(), func(r *http.Request) { r.Header.Set("Content-Encoding", "gzip") })
	req, body := ai.last(t)
	if body != `{"a":"`+w.otherMask+`"}` || req.Header.Get("Content-Encoding") != "" {
		t.Errorf("gzip: %q arrived with %v", body, req.Header)
	}
	// The key that Google takes in the query is the tool's own.
	w.ask("/v1/messages?key="+otherValue, `{}`, nil)
	if req, _ := ai.last(t); req.URL.Query().Get("key") != otherValue {
		t.Error("the tool's own key in the query was changed")
	}
	if got := w.send("GET", "/gate/ai/v1/models?limit=5", "", func(r *http.Request) { r.Body, r.ContentLength = nil, 0 }); got.status != 200 {
		t.Errorf("a request without a body: %+v", got)
	}
	var ways Ways
	got := w.send("GET", "/gate", "", nil)
	if err := json.Unmarshal([]byte(got.body), &ways); err != nil || got.status != 200 || len(ways.Gates) != len(BuiltinGates())+1 || ways.Locked ||
		ways.Gates[0].Name != "ai" || ways.Gates[0].URL != w.base+"/gate/ai" || ways.Gates[0].Upstream != ai.URL || !ways.Gates[0].Given || strings.Join(ways.Bindings, " ") != "api" {
		t.Errorf("the list of gates: %+v %+v", got, ways)
	}
}

func TestGateAnswersAsTheyCome(t *testing.T) {
	w, ai := gateWorld(t, nil)
	streams(t, w, ai, nil)
}

func streams(t *testing.T, w *world, ai *aiService, header map[string]string) {
	t.Helper()
	req, _ := http.NewRequest("POST", w.base+"/gate/ai/v1/stream", strings.NewReader(`{"stream":true}`))
	req.Header.Set("Content-Type", "application/json")
	for name, value := range header {
		req.Header.Set(name, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	first := make(chan string, 1)
	lines := bufio.NewReader(resp.Body)
	go func() {
		line, _ := lines.ReadString('\n')
		first <- line
	}()
	select {
	case line := <-first:
		if line != "event: message_start\n" || resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Errorf("first came %q", line)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the first event was held back until the answer's end")
	}
	close(ai.more)
	if rest, err := io.ReadAll(lines); err != nil || !strings.HasSuffix(string(rest), "event: message_stop\ndata: {}\n\n") {
		t.Errorf("the rest: %q %v", rest, err)
	}
}

// The same broker on a socket, as a container without a network has it. The
// address in front of the socket is not known to the broker, but it is one of
// the container's own.
func TestBrokerSocket(t *testing.T) {
	dir := shortDir(t)
	sock := filepath.Join(dir, "broker.sock")
	w, ai := gateWorld(t, func(c *Config) { c.Socket = sock })
	client := overSocket(t, sock)
	do := func(method, url, auth, body string) answer {
		req, _ := http.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		got, _ := io.ReadAll(resp.Body)
		return answer{resp.StatusCode, resp.Header, string(got)}
	}
	if got := do("POST", "http://127.0.0.1:4711/gate/ai/v1/messages", "", `{"a":"`+otherValue+`"}`); got.status != 200 {
		t.Errorf("a gate: %+v", got)
	}
	if _, body := ai.last(t); body != `{"a":"`+w.otherMask+`"}` {
		t.Errorf("arrived %s", body)
	}
	// A key of its own: who knows whose account that is.
	before := ai.count()
	if got := do("POST", "http://127.0.0.1:4711/gate/ai/v1/messages", "Bearer FAKE", `{}`); got.status != 403 || !strings.Contains(got.body, "for a program in a container the gates take the key from the vault only") {
		t.Errorf("a key that is not from the vault: %+v", got)
	}
	if n := ai.count(); n != before {
		t.Errorf("%d request(s) with it went out", n-before)
	}
	if got := do("GET", "http://127.0.0.1:4711/gate/ai/v1/moved", "", ""); got.header.Get("Location") != "http://127.0.0.1:4711/gate/ai/v1/messages?x=1" {
		t.Errorf("a redirect leads to %q", got.header.Get("Location"))
	}
	if got := do("GET", "http://127.0.0.1:4711/api/v1/charges", "Bearer "+w.mask, ""); got.status != 200 || !w.api.requests()[0].hadKey {
		t.Errorf("a binding: %+v", got)
	}
	if got := do("POST", "http://evil.test/gate/ai/v1/messages", "", `{}`); got.status != 421 {
		t.Errorf("a name that only leads here: %+v", got)
	}
	if l := w.lastLog(); l.Caller.PID != os.Getpid() || l.Caller.UID != identity.CurrentUID() {
		t.Errorf("the log names %+v", l.Caller)
	}
	if st := w.call(&ipc.Request{Op: ipc.OpStatus}).Status; st.BrokerSocket != sock {
		t.Errorf("the status says %q", st.BrokerSocket)
	}
	if fi, err := os.Stat(sock); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("the socket is open to others (%v)", err)
	}
	// Docker leaves an empty folder where a socket should have been. It is no
	// loss; a folder with something in it is.
	left := filepath.Join(dir, "left.sock")
	os.Mkdir(left, 0o700)
	if ln, err := w.srv.OpenSocket(left); err != nil {
		t.Errorf("an empty folder in the way: %v", err)
	} else {
		ln.Close()
	}
	os.Mkdir(left, 0o700)
	os.WriteFile(filepath.Join(left, "notes"), nil, 0o600)
	if _, err := w.srv.OpenSocket(left); err == nil {
		t.Error("a socket took the place of a folder with files")
	}
	// A file that is there and is none of ours stays.
	mine := filepath.Join(dir, "notes")
	os.WriteFile(mine, []byte("notes"), 0o600)
	if _, err := w.srv.OpenSocket(mine); err == nil {
		t.Error("a socket took the place of a file")
	}
	if _, err := w.srv.OpenSocket(sock); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Errorf("a second service on the same socket: %v", err)
	}
	w.b.Close()
	if _, err := os.Stat(sock); err == nil {
		t.Error("the socket is left behind")
	}
}

func TestGateRedirects(t *testing.T) {
	w, _ := gateWorld(t, nil)
	if got := w.ask("/v1/moved", `{}`, nil); got.status != 307 || got.header.Get("Location") != w.base+"/gate/ai/v1/messages?x=1" {
		t.Errorf("to the same service: %d %v", got.status, got.header)
	}
	if got := w.ask("/v1/away", `{}`, nil); got.status != 502 || got.header.Get("Location") != "" || !strings.Contains(got.body, "another host") {
		t.Errorf("to another host: %d %v %s", got.status, got.header, got.body)
	}
}

func TestGateSpecs(t *testing.T) {
	for _, g := range BuiltinGates() {
		if _, err := newGate(g); err != nil || !strings.HasPrefix(g.Upstream, "https://") {
			t.Errorf("%s: %v", g.Name, err)
		}
	}
	for text, ok := range map[string]bool{
		"shop=https://ai.shop.test": true, "shop=https://ai.shop.test:8443/": true, "local=http://127.0.0.1:11434": true, "local=http://[::1]:11434": true,
		"local=http://localhost:11434": true, "shop": false, "=https://a.test": false, "Shop=https://a.test": false, "shop=http://ai.shop.test": false,
		"shop=https://ai.shop.test/v1": false, "shop=https://user:pw@ai.shop.test": false, "shop=https://ai.shop.test?x=1": false, "shop=ftp://ai.shop.test": false,
		"shop=http://10.0.0.5:80": false, "shop=https://": false, "a/b=https://a.test": false,
	} {
		if g, err := ParseGate(text); (err == nil) != ok || ok && !g.Given {
			t.Errorf("%s: %+v, %v", text, g, err)
		}
	}
	merged := MergeGates(true, []GateSpec{{Name: "openai", Upstream: "https://eu.api.openai.com"}, {Name: "a", Upstream: "https://a.test"}})
	if merged[0].Name != "a" || len(merged) != len(BuiltinGates())+1 {
		t.Errorf("merged: %+v", merged)
	}
	for _, g := range merged {
		if g.Name == "openai" && g.Upstream != "https://eu.api.openai.com" {
			t.Error("an option does not take the place of a built-in gate")
		}
	}
	if len(MergeGates(false, nil)) != 0 {
		t.Error("there are gates although none was asked for")
	}
	bd := vault.Binding{Alias: "gate", Scheme: "https", Host: "a.test", Methods: []string{"GET"}, PathPrefix: "/", Header: "Authorization"}
	if err := bd.Validate(); err == nil || !strings.Contains(err.Error(), "'gate' is taken") {
		t.Errorf("a binding with the alias gate: %v", err)
	}
}

// A name that leads to an address of this machine or of the network next to it
// is not followed, unless the option named such an address in so many words.
func TestGateDoesNotLeadInside(t *testing.T) {
	defer func(was *net.Resolver) { net.DefaultResolver = was }(net.DefaultResolver)
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return nil, fmt.Errorf("no DNS in this test")
	}}
	w, _ := gateWorld(t, func(c *Config) {
		c.Gates = append(c.Gates, GateSpec{Name: "inside", Upstream: "https://localhost.localdomain:1"})
	})
	got := w.send("GET", "/gate/inside/", "", func(r *http.Request) { r.Body, r.ContentLength = nil, 0 })
	if got.status != 502 {
		t.Errorf("%d %s", got.status, got.body)
	}
}
