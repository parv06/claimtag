//go:build e2e

package e2e

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Not a test: the server that the test below starts under a pretended AI
// tool. It says where it listens, and for every request whether it carried
// the original. It never prints what it received.
func TestHelperLocalAPI(t *testing.T) {
	name := os.Getenv("CLAIMTAG_E2E_LOCAL_API")
	if name == "" {
		t.Skip("a helper of another test")
	}
	want := ""
	for _, s := range fx.Secrets {
		if s.Name == name {
			want = "Bearer " + s.Value
		}
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	fmt.Printf("PORT %d\n", ln.Addr().(*net.TCPAddr).Port)
	go http.Serve(ln, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == want {
			fmt.Println("HIT original")
		} else {
			fmt.Println("HIT other")
		}
	}))
	io.Copy(io.Discard, os.Stdin) // until the test lets go
}

// On this machine a port belongs to whoever listens on it first. The real
// service, the real lookup and a real server below a program called claude:
// the original does not go there, unless the owner said that it may.
func TestOriginalDoesNotGoToAServerThatAnAIToolStarted(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("who listens on a port is looked up on Linux only so far")
	}
	tool := fakeTool(t, "claude")
	w := startStrict(t, "--agent-callers", "allow") // this test binds; the listener's refusal stays on
	w.setup()
	secret := fx.Secrets[0]

	// Two commands, so that the shell stays above the server it runs.
	helper := exec.Command(tool, "-c", `"$0" "$@"; exit $?`, os.Args[0], "-test.run=^TestHelperLocalAPI$", "-test.v")
	helper.Env = append(os.Environ(), "CLAIMTAG_E2E_LOCAL_API="+secret.Name, "CLAIMTAG_E2E_BIN="+binDir)
	stdin, err := helper.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := helper.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var hits []string
	port := make(chan string, 1)
	read := make(chan struct{})
	go func() {
		defer close(read)
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if p, ok := strings.CutPrefix(sc.Text(), "PORT "); ok {
				port <- p
			}
			if strings.HasPrefix(sc.Text(), "HIT ") {
				mu.Lock()
				hits = append(hits, sc.Text())
				mu.Unlock()
			}
		}
	}()
	defer func() {
		stdin.Close()
		helper.Wait()
		<-read
	}()
	seen := func() []string {
		time.Sleep(150 * time.Millisecond) // a line is on its way a moment after the request
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), hits...)
	}
	var where string
	select {
	case where = <-port:
	case <-time.After(20 * time.Second):
		t.Fatal("the helper did not say where it listens")
	}

	w.ok("", fx.Passphrase, "bind", secret.Name, "--alias", "local", "--host", "127.0.0.1:"+where,
		"--scheme", "http", "--path", "/v1", "--header", "Authorization", "--header-scheme", "Bearer", "--methods", "GET")
	mask := ""
	for _, line := range strings.Split(w.ok("", "", "list").stdout, "\n") {
		if f := strings.Fields(line); len(f) > 1 && f[0] == secret.Name {
			mask = maskRE.FindString(line)
		}
	}
	if mask == "" {
		t.Fatal("list does not show the mask of " + secret.Name)
	}
	get := func() (int, string) {
		url := ""
		for _, line := range strings.Split(w.ok("", "", "run", "--", "/usr/bin/env").stdout, "\n") {
			if v, ok := strings.CutPrefix(line, "CLAIMTAG_URL_LOCAL="); ok {
				url = v
			}
		}
		req, _ := http.NewRequest("GET", url+"/v1/x", nil)
		req.Header.Set("Authorization", "Bearer "+mask)
		resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}

	status, body := get()
	if status != http.StatusBadGateway || !strings.Contains(body, "was started by Claude Code") {
		t.Fatalf("status %d, body %q", status, body)
	}
	if h := seen(); len(h) != 0 {
		t.Fatalf("the server that an AI tool started was reached: %v", h)
	}
	refused := 0
	for _, e := range w.auditLog() {
		if e.Op == "broker" && e.Result == "error" && strings.Contains(e.Reason, "was started by Claude Code") {
			refused++
		}
	}
	if refused != 1 {
		t.Fatalf("the log has %d entries for the refusal, want 1", refused)
	}

	// The owner may say that such a server is fine.
	w.restart("--agent-callers", "allow", "--agent-listeners", "allow")
	w.ok("", fx.Passphrase, "unlock")
	if status, body := get(); status != 200 {
		t.Fatalf("with --agent-listeners allow: status %d, body %q", status, body)
	}
	if h := seen(); len(h) != 1 || h[0] != "HIT original" {
		t.Fatalf("with --agent-listeners allow the server saw %v", h)
	}
	w.assertClean()
}
