package broker

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"claimtag/internal/ipc"
	"claimtag/internal/vault"
)

// post sends a body through the binding "api", with the mask of its key.
func (w *world) post(path string, body io.Reader, size int64) answer {
	w.t.Helper()
	return w.send("POST", path, "Bearer "+w.mask, func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(body), size })
}

func TestNoOtherOriginalGoesThroughABinding(t *testing.T) {
	w := setup(t, nil)
	inBase64 := base64.StdEncoding.EncodeToString([]byte("user:" + otherValue))
	for name, body := range map[string]string{
		"in JSON":              `{"note":"` + otherValue + `"}`,
		"in base64":            "x=" + inBase64,
		"with nothing around":  otherValue,
		"in a text with lines": "a\nb\n" + otherValue + "\nc\n",
	} {
		for _, size := range []int64{int64(len(body)), -1} {
			got := w.post("/api/v1/issues", strings.NewReader(body), size)
			if got.status != 422 || !strings.Contains(got.body, "not bound to this host; nothing was sent") {
				t.Errorf("%s: %+v", name, got)
			}
		}
	}
	for name, change := range map[string]func(*http.Request){
		"in the query":  func(r *http.Request) { r.URL.RawQuery = "q=" + url.QueryEscape(otherValue) },
		"in the path":   func(r *http.Request) { r.URL.Path += "/" + otherValue },
		"in a header":   func(r *http.Request) { r.Header.Set("X-Note", otherValue) },
		"in basic auth": func(r *http.Request) { r.Header.Set("X-Forward", "Basic "+inBase64) },
	} {
		if got := w.send("POST", "/api/v1/issues", "Bearer "+w.mask, change); got.status != 422 || !strings.Contains(got.body, "nothing was sent") {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if n := len(w.api.requests()); n != 0 {
		t.Fatalf("%d request(s) went out", n)
	}
	log := w.brokerLog()
	if l := log[len(log)-1]; l.Result != "refused" || len(l.SecretIDs) != 2 || l.SecretIDs[0] == l.SecretIDs[1] || l.Received != "nothing" {
		t.Errorf("the log: %+v", l)
	}

	// One that is bound to this host as well may be sent there, and is not
	// changed on its way.
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "OTHER", Binding: &vault.Binding{Alias: "second", Scheme: "https",
		Host: strings.TrimPrefix(w.api.URL, "https://"), Methods: []string{"POST"}, PathPrefix: "/v1", Header: "X-Second-Key"}})
	body := `{"revoke":"` + otherValue + `"}`
	if got := w.post("/api/v1/keys", strings.NewReader(body), int64(len(body))); got.status != 200 || w.api.requests()[0].body != body {
		t.Errorf("a secret of the same host: %+v", got)
	}
}

// Large bodies are passed on while they are read.
func TestLargeBodiesThroughABinding(t *testing.T) {
	w := setup(t, nil)
	random := make([]byte, 3<<20)
	rand.New(rand.NewSource(1)).Read(random)
	lines := []byte(strings.Repeat("a line of text, and another\n", 100000))
	for name, body := range map[string][]byte{"random": random, "lines": lines, "exactly what is read first": random[:readFirst], "one more": random[:readFirst+1], "one less": random[:readFirst-1], "empty": {}} {
		for _, size := range []int64{int64(len(body)), -1} {
			if got := w.post("/api/v1/upload", bytes.NewReader(body), size); got.status != 200 {
				t.Fatalf("%s: %+v", name, got)
			}
			seen := w.api.requests()
			if arrived := seen[len(seen)-1].body; sha256.Sum256([]byte(arrived)) != sha256.Sum256(body) {
				t.Errorf("%s: %d bytes were sent and %d others arrived", name, len(body), len(arrived))
			}
		}
	}
	for name, body := range map[string][]byte{
		"at the end":    append(append([]byte{}, random...), otherValue...),
		"in the middle": append(append(append([]byte{}, lines...), otherValue...), lines...),
	} {
		for _, size := range []int64{int64(len(body)), -1} {
			was := len(w.api.requests())
			got := w.post("/api/v1/upload", bytes.NewReader(body), size)
			if got.status != 422 || !strings.Contains(got.body, "broken off before it") {
				t.Errorf("%s: %+v", name, got)
			}
			for _, r := range w.api.requests()[was:] {
				if strings.Contains(r.body, otherValue) || strings.Contains(r.body, otherValue[:12]) {
					t.Errorf("%s: the original arrived", name)
				}
			}
		}
	}
	w.brokerLog() // reads the log for originals
}

func TestLockedMeanwhile(t *testing.T) {
	w := setup(t, nil)
	slow, feed := io.Pipe()
	done := make(chan answer, 1)
	go func() { done <- w.post("/api/v1/upload", slow, -1) }()
	feed.Write([]byte("the beginning"))
	w.call(&ipc.Request{Op: ipc.OpLock})
	feed.Write([]byte("\nthe rest\n"))
	feed.Close()
	if got := <-done; got.status != 503 || !strings.Contains(got.body, "lock") {
		t.Errorf("%+v", got)
	}
	if n := len(w.api.requests()); n != 0 {
		t.Errorf("%d request(s) went out", n)
	}
}

const fetchIt = `{"tools":[{"type":"web_fetch_20260318","name":"web_fetch"}],"messages":[{"role":"user","content":"open https://x.test/?a=b"}]}`

// A program in a container has no network, and must not get one through the
// service: neither at a gate nor through a binding to the same host.
func TestNoWayAroundTheGateFromAContainer(t *testing.T) {
	sock := filepath.Join(shortDir(t), "broker.sock")
	for _, web := range []string{WebUsual, WebOn, WebOff} {
		w, ai := gateWorld(t, func(c *Config) { c.Socket, c.GateWeb = sock, web })
		w.call(&ipc.Request{Op: ipc.OpBind, Name: "OTHER", Binding: &vault.Binding{Alias: "aikey", Scheme: "https",
			Host: strings.TrimPrefix(ai.URL, "https://"), Methods: []string{"POST"}, PathPrefix: "/", Header: "X-Api-Key"}})
		client := overSocket(t, sock)
		inside := func(path, body string) answer {
			req, _ := http.NewRequest("POST", "http://127.0.0.1:4711"+path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Api-Key", w.otherMask)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			got, _ := io.ReadAll(resp.Body)
			return answer{resp.StatusCode, resp.Header, string(got)}
		}
		if got := inside("/gate/ai/v1/messages", `{"messages":[]}`); got.status != 200 {
			t.Errorf("%q: an ordinary request: %+v", web, got)
		}
		refuse := func(name string, got answer, words string, want bool) {
			t.Helper()
			if want && (got.status != 403 || !strings.Contains(got.body, words)) || !want && got.status != 200 {
				t.Errorf("gate-web %q, %s: %+v", web, name, got)
			}
		}
		before := ai.count()
		refuse("a page to open, from a container", inside("/gate/ai/v1/messages", fetchIt), "a tool of the service that opens web pages", web != WebOn)
		refuse("an upload, from a container", inside("/gate/ai/v1/files", `{}`), "something else to do", web != WebOn)
		refuse("a page to open", w.ask("/v1/messages", fetchIt, nil), "a tool of the service that opens web pages", web == WebOff)
		if n, want := ai.count()-before, map[string]int{WebUsual: 1, WebOn: 3, WebOff: 0}[web]; n != want {
			t.Errorf("gate-web %q: %d request(s) went out, not %d", web, n, want)
		}
		if l := w.lastLog(); web == WebOff && (l.Result != "refused" || !strings.Contains(l.Reason, "--gate-web off")) {
			t.Errorf("the log: %+v", l)
		}
		if st := w.call(&ipc.Request{Op: ipc.OpStatus}).Status; st.GateWeb != web {
			t.Errorf("the status says %q", st.GateWeb)
		}

		// The binding leads to the same host, and reads nothing of what is sent.
		before = ai.count()
		got := inside("/aikey/v1/messages", `{}`)
		if got.status != 403 || !strings.Contains(got.body, "through its gate and not through a binding. Its address is http://127.0.0.1:4711/gate/ai,") {
			t.Errorf("a binding to the host of a gate, from a container: %+v", got)
		}
		if ai.count() != before {
			t.Error("it went out")
		}
		here(t, w, ai, web == WebOff)
		w.b.Close()
	}

	// The same holds on this machine where no key but the vault's is taken:
	// beside the mask such a request could carry the key of somebody else.
	w, ai := gateWorld(t, func(c *Config) { c.GateKeys = KeysVault })
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "OTHER", Binding: &vault.Binding{Alias: "aikey", Scheme: "https",
		Host: strings.TrimPrefix(ai.URL, "https://"), Methods: []string{"POST"}, PathPrefix: "/", Header: "X-Api-Key"}})
	here(t, w, ai, true)
	if got := w.post("/api/v1/things", strings.NewReader("{}"), 2); got.status != 200 {
		t.Errorf("a binding to a host without a gate: %+v", got)
	}
}

// here asks for the host of a gate through a binding, from this machine.
func here(t *testing.T, w *world, ai *aiService, refused bool) {
	t.Helper()
	before := ai.count()
	got := w.send("POST", "/aikey/v1/messages", "", func(r *http.Request) { r.Header.Set("X-Api-Key", w.otherMask) })
	went := ai.count() - before
	if refused && (got.status != 403 || went != 0 || !strings.Contains(got.body, "every program reaches ") || !strings.Contains(got.body, "/gate/ai, and it takes the mask as the key")) {
		t.Errorf("a binding to the host of a gate that is strict for all: %+v, %d request(s) went out", got, went)
	}
	if !refused && (got.status != 200 || went != 1) {
		t.Errorf("a binding to the host of a gate, from this machine: %+v, %d request(s) went out", got, went)
	}
}
