//go:build e2e

package e2e

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The broker in the real service: bind, run, one allowed request, refusals, the log.
func TestBrokerThroughTheRealService(t *testing.T) {
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]

	gotOriginal, hits := false, 0
	api := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		hits++
		gotOriginal = r.Header.Get("Authorization") == "Bearer "+secret.Value
		io.WriteString(rw, "echo: "+r.Header.Get("Authorization"))
	}))
	defer api.Close()

	if res := w.run("", fx.Passphrase, "bind", secret.Name, "--alias", "demo", "--host", "example.com", "--scheme", "http", "--path", "/v1", "--header", "Authorization"); res.code == 0 {
		t.Fatal("a clear-text binding to a public host was accepted")
	}
	w.ok("", fx.Passphrase, "bind", secret.Name, "--alias", "demo", "--host", strings.TrimPrefix(api.URL, "http://"),
		"--scheme", "http", "--path", "/v1", "--header", "Authorization", "--header-scheme", "Bearer", "--methods", "GET")
	if res := w.ok("", "", "list"); !strings.Contains(res.stdout, "demo") {
		t.Errorf("list does not show the binding: %s", res.stdout)
	}

	// 'run' gives the command the broker's addresses, and no secret.
	env := w.ok("", "", "run", "--", "/usr/bin/env").stdout
	url := ""
	for _, line := range strings.Split(env, "\n") {
		if v, ok := strings.CutPrefix(line, "CLAIMTAG_URL_DEMO="); ok {
			url = v
		}
	}
	if !strings.HasPrefix(url, "http://127.0.0.1:") || !strings.HasSuffix(url, "/demo") || !strings.Contains(env, "CLAIMTAG_BROKER=http://127.0.0.1:") {
		t.Fatalf("the command's environment has no broker address: %q", url)
	}
	assertNoOriginal(t, "the environment of a command started by 'run'", []byte(env))

	mask := ""
	for _, line := range strings.Split(w.ok("", "", "list").stdout, "\n") {
		if f := strings.Fields(line); len(f) > 1 && f[0] == secret.Name {
			mask = maskRE.FindString(line)
		}
	}
	if mask == "" {
		t.Fatal("list does not show the mask of " + secret.Name)
	}
	get := func(path, auth string) (int, string) {
		req, _ := http.NewRequest("GET", url+path, nil)
		req.Header.Set("Authorization", auth)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	status, body := get("/v1/charges", "Bearer "+mask)
	if status != 200 || !gotOriginal {
		t.Fatalf("status %d (%s); the API received the original: %v", status, strings.TrimSpace(body), gotOriginal)
	}
	if body != "echo: Bearer "+mask {
		t.Errorf("the echoed original was not replaced by the mask")
	}
	assertNoOriginal(t, "the broker's answer", []byte(body))

	if status, _ := get("/v2/other", "Bearer "+mask); status != 403 {
		t.Errorf("a path outside the binding: status %d", status)
	}
	if status, _ := get("/v1/charges", "Bearer ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa"); status != 403 {
		t.Errorf("an unknown mask: status %d", status)
	}
	if hits != 1 {
		t.Errorf("the API was reached %d times, want 1", hits)
	}

	var ok, refused int
	for _, e := range w.auditLog() {
		if e.Op != "broker" {
			continue
		}
		if e.Result == "ok" {
			ok++
			// The caller is this test program; the log must name it.
			if e.Caller.UID != os.Getuid() || e.Caller.PID != os.Getpid() || filepath.Base(e.Caller.Exe) != filepath.Base(os.Args[0]) {
				t.Errorf("the broker's log entry does not name the caller: %+v", e.Caller)
			}
		} else {
			refused++
		}
	}
	if ok != 1 || refused != 2 {
		t.Errorf("audit log: %d allowed and %d refused broker requests, want 1 and 2", ok, refused)
	}

	w.ok("", fx.Passphrase, "bind", secret.Name, "--clear")
	if status, _ := get("/v1/charges", "Bearer "+mask); status != 404 {
		t.Errorf("after the binding was removed: status %d", status)
	}
	w.assertClean()
}
