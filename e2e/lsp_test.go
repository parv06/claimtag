//go:build e2e

package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// lspClient is an editor in few words: it starts "claimtag lsp" and talks to it.
type lspClient struct {
	w    *world
	in   io.WriteCloser
	got  chan map[string]any
	done chan error
	id   int
	told []string // the messages for the user that nobody has asked for yet
}

func (w *world) editor(args ...string) *lspClient {
	w.t.Helper()
	cmd := exec.Command(filepath.Join(binDir, "claimtag"), append([]string{"lsp"}, args...)...)
	cmd.Env = w.env()
	in, err := cmd.StdinPipe()
	if err != nil {
		w.t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		w.t.Fatal(err)
	}
	cmd.Stderr = &lockedWriter{w}
	if err := cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	c := &lspClient{w: w, in: in, got: make(chan map[string]any, 100), done: make(chan error, 1)}
	go func() {
		defer func() { close(c.got); c.done <- cmd.Wait() }()
		for r := bufio.NewReader(out); ; {
			length := 0
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if line = strings.TrimSpace(line); line == "" {
					break
				}
				if n, ok := strings.CutPrefix(line, "Content-Length: "); ok {
					length, _ = strconv.Atoi(n)
				}
			}
			body := make([]byte, length)
			if _, err := io.ReadFull(r, body); err != nil {
				return
			}
			(&lockedWriter{w}).Write(body) // looked through for originals at the end
			var m map[string]any
			json.Unmarshal(body, &m)
			c.got <- m
		}
	}()
	w.t.Cleanup(func() { in.Close() })
	c.ask("initialize", `{"capabilities":{"workspace":{"applyEdit":true},"textDocument":{"codeAction":{"codeActionLiteralSupport":{}}}}}`)
	c.say("", "initialized", `{}`)
	return c
}

// lockedWriter adds to what the programs of a test printed.
type lockedWriter struct{ w *world }

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.w.mu.Lock()
	defer l.w.mu.Unlock()
	return l.w.output.Write(p)
}

func (c *lspClient) say(id, method, params string) {
	c.w.t.Helper()
	if id != "" {
		id = `"id":` + id + `,`
	}
	body := fmt.Sprintf(`{"jsonrpc":"2.0",%s"method":%q,"params":%s}`, id, method, params)
	if _, err := fmt.Fprintf(c.in, "Content-Length: %d\r\n\r\n%s", len(body), body); err != nil {
		c.w.t.Fatal(err)
	}
}

// wait returns the first message that fits.
func (c *lspClient) wait(fits func(map[string]any) bool) map[string]any {
	c.w.t.Helper()
	for {
		select {
		case m, open := <-c.got:
			if !open {
				c.w.t.Fatal("the language server has ended")
			}
			if p, _ := m["params"].(map[string]any); m["method"] == "window/showMessage" {
				c.told = append(c.told, p["message"].(string))
			}
			if fits(m) {
				return m
			}
		case <-time.After(20 * time.Second):
			c.w.t.Fatal("the language server says nothing")
		}
	}
}

func (c *lspClient) ask(method, params string) any {
	c.w.t.Helper()
	c.id++
	c.say(strconv.Itoa(c.id), method, params)
	m := c.wait(func(m map[string]any) bool { return m["id"] == float64(c.id) && m["method"] == nil })
	if m["error"] != nil {
		c.w.t.Fatalf("%s: %v", method, m["error"])
	}
	return m["result"]
}

func (c *lspClient) open(uri, text string) []any {
	c.w.t.Helper()
	raw, _ := json.Marshal(text)
	c.say("", "textDocument/didOpen", fmt.Sprintf(`{"textDocument":{"uri":%q,"languageId":"x","version":1,"text":%s}}`, uri, raw))
	return c.marks(uri)
}

func (c *lspClient) marks(uri string) []any {
	c.w.t.Helper()
	m := c.wait(func(m map[string]any) bool {
		p, _ := m["params"].(map[string]any)
		return m["method"] == "textDocument/publishDiagnostics" && p["uri"] == uri
	})
	return m["params"].(map[string]any)["diagnostics"].([]any)
}

// message waits until the user has been told this, once.
func (c *lspClient) message(part string) {
	c.w.t.Helper()
	for {
		for i, text := range c.told {
			if strings.Contains(text, part) {
				c.told = c.told[i+1:]
				return
			}
		}
		c.wait(func(m map[string]any) bool { return m["method"] == "window/showMessage" })
	}
}

func TestLanguageServer(t *testing.T) {
	w := start(t)
	c := w.editor()
	one := fx.Secrets[0]
	const uri = "file:///work/shop/config.js"

	// Before there is a vault, what looks like a secret is marked all the same.
	unknown := "Zq81mPx4Lm2Xw9Tn" + "FAKE"
	if marks := c.open("file:///work/a.js", "db_password = '"+unknown+"'\n"); len(marks) != 1 {
		t.Errorf("without a vault: %v", marks)
	}
	c.message("there is no vault yet")

	w.setup()
	marks := c.open(uri, "// é😀\nconst key = "+strconv.Quote(one.Value)+";\n")
	if len(marks) != 1 || marks[0].(map[string]any)["code"] != "claimtag.original" || !strings.Contains(marks[0].(map[string]any)["message"].(string), one.Name) {
		t.Fatalf("the original is not marked: %v", marks)
	}
	at, _ := json.Marshal(marks[0].(map[string]any)["range"])
	if want := fmt.Sprintf(`{"end":{"character":%d,"line":1},"start":{"character":13,"line":1}}`, 13+len(one.Value)); string(at) != want {
		t.Errorf("it is marked at %s, want %s", at, want)
	}
	fixes := c.ask("textDocument/codeAction", fmt.Sprintf(`{"textDocument":{"uri":%q},"range":%s,"context":{"diagnostics":[]}}`, uri, at)).([]any)
	raw, _ := json.Marshal(fixes)
	if len(fixes) != 1 || !strings.Contains(string(raw), `"newText":"`+w.maskOf(one.Name)+`"`) {
		t.Errorf("the fixes: %s", raw)
	}
	c.message("the vault is open")

	// A value that the vault does not know goes into it on a click. Only its
	// place travels.
	const other = "file:///work/b.js"
	marks = c.open(other, "db_password = '"+unknown+"'\n")
	if len(marks) != 1 {
		t.Fatalf("%v", marks)
	}
	at, _ = json.Marshal(marks[0].(map[string]any)["range"])
	fixes = c.ask("textDocument/codeAction", fmt.Sprintf(`{"textDocument":{"uri":%q},"range":%s,"context":{"diagnostics":[]}}`, other, at)).([]any)
	if len(fixes) != 1 {
		t.Fatalf("the fixes: %v", fixes)
	}
	run, _ := json.Marshal(fixes[0].(map[string]any)["command"])
	c.ask("workspace/executeCommand", string(run))
	made := c.wait(func(m map[string]any) bool { return m["method"] == "workspace/applyEdit" })
	mask := w.maskOf("db_password")
	if raw, _ := json.Marshal(made); mask == "" || !strings.Contains(string(raw), `"newText":"`+mask+`"`) {
		t.Errorf("the edit: %s, the mask: %s", raw, mask)
	}
	if out := w.ok("password "+unknown+"\n", "", "filter").stdout; out != "password "+mask+"\n" {
		t.Errorf("the vault does not know the value: %q", out)
	}
	hover := c.ask("textDocument/hover", fmt.Sprintf(`{"textDocument":{"uri":%q},"position":{"line":0,"character":0}}`, other))
	if hover != nil {
		t.Errorf("there is no mask: %v", hover)
	}
	c.open("file:///work/c.js", mask)
	if hover, _ := json.Marshal(c.ask("textDocument/hover", `{"textDocument":{"uri":"file:///work/c.js"},"position":{"line":0,"character":9}}`)); !strings.Contains(string(hover), "db_password") {
		t.Errorf("what the mask stands for: %s", hover)
	}

	w.ok("", "", "lock")
	c.say("", "textDocument/didSave", fmt.Sprintf(`{"textDocument":{"uri":%q}}`, uri))
	c.message("the vault is locked")

	c.ask("shutdown", "null")
	c.say("", "exit", "null")
	select {
	case err := <-c.done:
		if err != nil {
			t.Errorf("the end: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the language server does not end")
	}

	// The log says who put the secret into the vault.
	added := false
	for _, e := range w.auditLog() {
		added = added || e.Op == "add" && e.Result == "ok" && e.Caller.PID != 0 && strings.HasPrefix(filepath.Base(e.Caller.Exe), "claimtag")
		if unknownIn, _ := json.Marshal(e); strings.Contains(string(unknownIn), unknown) {
			t.Error("the log holds the value")
		}
	}
	if !added {
		t.Error("the log has no line for the secret that was added")
	}
	w.mu.Lock()
	if strings.Contains(w.output.String(), unknown) && !strings.Contains(w.output.String(), "password "+unknown) {
		t.Error("the server said the value")
	}
	w.mu.Unlock()
	w.assertClean()

	// An editor that goes away without a word leaves nothing behind.
	c = w.editor("--stdio", "--mask-on-save")
	c.in.Close()
	select {
	case <-c.done:
	case <-time.After(10 * time.Second):
		t.Error("the language server goes on without its editor")
	}
	for args, code := range map[string]int{"--help": 0, "file.txt": 1, "--port=1": 1} {
		if r := w.run("", "", "lsp", args); r.code != code {
			t.Errorf("lsp %s ends with %d: %s%s", args, r.code, r.stdout, r.stderr)
		}
	}
}
