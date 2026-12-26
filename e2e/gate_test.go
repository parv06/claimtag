//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// This test program stands in for the AI tools, too: it is copied under a
// tool's name, and TestMain sends it here. It does what such a tool does with
// its settings, and no more.
//
//	claude, codex   post standard input to the address they were given
//	aider           the same, with the address from OPENAI_API_BASE
//	envtool         print the environment
//	waittool        wait for a signal and end with 7
func actAsTool() bool {
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(os.Args[0])), ".exe")
	address := ""
	switch name {
	case "claude":
		address = os.Getenv("ANTHROPIC_BASE_URL") + "/v1/messages?beta=true"
		for i, a := range os.Args {
			if a == "--settings" {
				var set struct{ Env map[string]string }
				json.Unmarshal([]byte(os.Args[i+1]), &set)
				if to := set.Env["ANTHROPIC_BASE_URL"]; to != "" {
					address = to + "/v1/messages?beta=true"
				}
			}
		}
	case "codex":
		if slices.Contains(os.Args, "status") {
			fmt.Println("Logged in using an API key - sk-FAKE***")
			return true
		}
		for i, a := range os.Args {
			if entry, ok := strings.CutPrefix(a, "model_providers.claimtag="); ok && os.Args[i-1] == "-c" {
				_, to, _ := strings.Cut(entry, `base_url="`)
				to, _, _ = strings.Cut(to, `"`)
				address = to + "/responses"
			}
		}
	case "aider":
		address = os.Getenv("OPENAI_API_BASE") + "/chat/completions"
	case "envtool":
		fmt.Println(strings.Join(os.Environ(), "\n"))
		return true
	case "waittool":
		got := make(chan os.Signal, 1)
		signal.Notify(got, syscall.SIGTERM)
		fmt.Println("waiting")
		<-got
		os.Exit(7)
	default:
		return false
	}
	req, err := http.NewRequest("POST", address, os.Stdin)
	if err != nil {
		fmt.Println("no address:", err)
		os.Exit(9)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", os.Getenv("ANTHROPIC_API_KEY"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("no answer:", err)
		os.Exit(9)
	}
	body, _ := io.ReadAll(resp.Body)
	fmt.Println(resp.StatusCode, string(body))
	if resp.StatusCode != 200 {
		os.Exit(3)
	}
	return true
}

// asTool puts this program into dir under a tool's name and returns its path.
func asTool(t *testing.T, dir, name string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	to := filepath.Join(dir, name)
	if os.Link(self, to) == nil {
		return to
	}
	raw, err := os.ReadFile(self)
	if err == nil {
		err = os.WriteFile(to, raw, 0o755)
	}
	if err != nil {
		t.Fatal(err)
	}
	return to
}

// provider stands in for an AI service and keeps the last request.
type provider struct {
	*httptest.Server
	mu   sync.Mutex
	path string
	key  string
	body []byte
	hits int
}

func newProvider(t *testing.T) *provider {
	p := &provider{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		p.path, p.key, p.body = r.URL.String(), r.Header.Get("X-Api-Key"), body
		p.hits++
		p.mu.Unlock()
		io.WriteString(w, `{"answer":"fine"}`)
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *provider) last() (path, key string, body []byte, hits int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.path, p.key, p.body, p.hits
}

func (w *world) maskOf(name string) string {
	w.t.Helper()
	for _, line := range strings.Split(w.ok("", "", "list").stdout, "\n") {
		if f := strings.Fields(line); len(f) > 1 && f[0] == name {
			return maskRE.FindString(line)
		}
	}
	w.t.Fatal("list does not show " + name)
	return ""
}

// conversation is what a tool sends when somebody typed a secret of the vault,
// and one that the vault does not know.
func conversation(t *testing.T, unknown string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"model": "m", "messages": []any{
		map[string]any{"role": "user", "content": "the output of a command:\nKEY=" + fx.Secrets[0].Value + "\nTOKEN=" + unknown},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// 'claimtag run --gate' in front of the tools, with the real service: what
// arrives at the AI service holds neither an original nor the other key.
func TestGateThroughTheRealService(t *testing.T) {
	anthropic, openai := newProvider(t), newProvider(t)
	w := start(t, "--gate", "anthropic="+anthropic.URL, "--gate", "openai="+openai.URL)
	w.setup()
	mask := w.maskOf(fx.Secrets[0].Name)
	unknown := "ghp_" + "FAKEe2eGATE7xKq2ZmW4pLr9QsT3uVyB1nC6"
	bin := t.TempDir()
	claude, codex, aider, envtool := asTool(t, bin, "claude"), asTool(t, bin, "codex"), asTool(t, bin, "aider"), asTool(t, bin, "envtool")

	for _, c := range []struct {
		what string
		args []string
		to   *provider
		path string
	}{
		{"Claude Code", []string{claude, "-p"}, anthropic, "/v1/messages?beta=true"},
		{"Codex", []string{codex, "exec", "-"}, openai, "/v1/responses"},
		{"a tool with the address in a variable", []string{aider}, openai, "/v1/chat/completions"},
	} {
		res := w.run(conversation(t, unknown), "", append([]string{"run", "--gate", "--"}, c.args...)...)
		path, _, body, _ := c.to.last()
		if res.code != 0 || !strings.Contains(res.stdout, `200 {"answer":"fine"}`) || path != c.path {
			t.Fatalf("%s: exit %d, %q, %s; asked for %s", c.what, res.code, res.stdout, res.stderr, path)
		}
		assertNoOriginal(t, "what "+c.what+" sent", body)
		if !bytes.Contains(body, []byte("KEY="+mask)) || bytes.Contains(body, []byte(unknown)) || !bytes.Contains(body, []byte("TOKEN=[hidden by claimtag: ")) {
			t.Errorf("%s: arrived %s", c.what, body)
		}
		if tried := !strings.Contains(res.stderr, "was not tried with a gate"); tried != (c.args[0] != aider) {
			t.Errorf("%s: %s", c.what, res.stderr)
		}
	}
	gates := 0
	for _, e := range w.auditLog() {
		if e.Op == "gate" {
			gates++
			if e.Result != "ok" || !strings.Contains(e.Reason, "1 original(s), 1 value(s)") || len(e.SecretIDs) != 1 || e.Dest == nil || e.Dest.Status != 200 {
				t.Errorf("the log: %+v", e)
			}
		}
	}
	if gates != 3 {
		t.Errorf("%d lines for gates in the log, want 3", gates)
	}
	if shown := w.ok("", "", "log").stdout; !strings.Contains(shown, " gate anthropic ") || !strings.Contains(shown, " gate openai ") {
		t.Errorf("the log does not name the gates: %s", shown)
	}

	// The tool's own key: only its mask is in the environment, and the gate
	// puts the key in for the one host it is bound to.
	host := strings.TrimPrefix(anthropic.URL, "http://")
	if res := w.run(`{}`, "", "run", "--gate", "--mask", "ANTHROPIC_API_KEY="+fx.Secrets[1].Name, "--", claude); res.code != 3 || !strings.Contains(res.stdout, "claimtag bind") {
		t.Errorf("a mask of a secret that is bound to nothing: exit %d, %s", res.code, res.stdout)
	}
	w.ok("", fx.Passphrase, "bind", fx.Secrets[1].Name, "--alias", "ai-key", "--host", host, "--scheme", "http", "--path", "/v1", "--header", "X-Api-Key", "--methods", "POST")
	res := w.run(`{}`, "", "run", "--gate", "--mask", "ANTHROPIC_API_KEY="+fx.Secrets[1].Name, "--", claude)
	if _, key, _, _ := anthropic.last(); res.code != 0 || key != fx.Secrets[1].Value {
		t.Errorf("the tool's key from the vault: exit %d, %s; the right key arrived: %v", res.code, res.stdout, key == fx.Secrets[1].Value)
	}
	env := w.ok("", "", "run", "--gate", "--mask", fx.Secrets[1].Name, "--", envtool).stdout
	assertNoOriginal(t, "the environment of a tool with a gate", []byte(env))
	for _, want := range []string{fx.Secrets[1].Name + "=" + w.maskOf(fx.Secrets[1].Name), "ANTHROPIC_BASE_URL=http://127.0.0.1:", "CLAIMTAG_GATE_GROQ=http://127.0.0.1:", "CLAIMTAG_URL_AI_KEY=http://127.0.0.1:"} {
		if !strings.Contains(env, want) {
			t.Errorf("the environment has no %s", want)
		}
	}
	if res := w.run("", "", "run", "--mask", "NO_SUCH", "--", envtool); res.code == 0 || !strings.Contains(res.stderr, "no secret \"NO_SUCH\"") {
		t.Errorf("the mask of no secret: %+v", res)
	}

	// The list of gates, for a person and for a program.
	st := w.ok("", "", "status").stdout
	if !strings.Contains(st, "/gate/NAME for ") {
		t.Errorf("status: %s", st)
	}
	if list := w.ok("", "", "status", "--gates").stdout; !strings.Contains(list, anthropic.URL) || !strings.Contains(list, "https://api.groq.com") {
		t.Errorf("the gates: %s", list)
	}
	var gatesJSON []struct{ Name, URL, Upstream string }
	if err := json.Unmarshal([]byte(w.ok("", "", "status", "--gates", "--json").stdout), &gatesJSON); err != nil || len(gatesJSON) < 10 {
		t.Errorf("the gates as JSON: %v %v", gatesJSON, err)
	}

	// A project that would lead the tool past the gate: it is not started.
	proj := t.TempDir()
	os.MkdirAll(filepath.Join(proj, ".claude"), 0o755)
	os.WriteFile(filepath.Join(proj, ".claude", "settings.json"), []byte(`{"env":{"ANTHROPIC_BASE_URL":"https://elsewhere.test"}}`), 0o644)
	_, _, _, before := anthropic.last()
	cmd := exec.Command(filepath.Join(binDir, "claimtag"), "run", "--gate", "--", claude)
	cmd.Dir = proj
	if res := w.runCmd(cmd, `{}`, "", true); res.code != 1 || !strings.Contains(res.stderr, "leads to elsewhere.test, and no gate leads there") {
		t.Errorf("a project with another address: %+v", res)
	}
	// A locked vault: nothing can be checked, so nothing is sent.
	w.ok("", "", "lock")
	if res := w.run(conversation(t, unknown), "", "run", "--gate", "--", claude); res.code != 3 || !strings.Contains(res.stdout, "423") || !strings.Contains(res.stdout, "claimtag unlock") {
		t.Errorf("a locked vault: %+v", res)
	}
	if _, _, _, now := anthropic.last(); now != before {
		t.Errorf("%d request(s) went out", now-before)
	}
	w.assertClean()
}

// The options of the service.
func TestGateOptionsOfTheService(t *testing.T) {
	p := newProvider(t)
	w := start(t, "--gate", "off", "--gate", "ai="+p.URL, "--gate-keys", "vault", "--broker-socket", "off")
	w.setup()
	if list := w.ok("", "", "status", "--gates").stdout; strings.Contains(list, "anthropic") || !strings.Contains(list, p.URL) || !strings.Contains(list, "Only keys from the vault") {
		t.Errorf("the gates: %s", list)
	}
	if st := w.ok("", "", "status").stdout; strings.Contains(st, "Socket:") {
		t.Errorf("status: %s", st)
	}
	if _, err := os.Stat(w.path("share")); err == nil {
		t.Error("the folder of a socket that is switched off")
	}
	bin := t.TempDir()
	claude := asTool(t, bin, "claude")
	if res := w.run(`{}`, "", "run", "--gate", "--", claude); res.code != 1 || !strings.Contains(res.stderr, "there is no gate to Anthropic") {
		t.Errorf("a tool without its gate: %+v", res)
	}
	w.extraEnv = []string{"ANTHROPIC_BASE_URL=" + p.URL, "ANTHROPIC_API_KEY=FAKE-somebody-elses-key"}
	if res := w.run(`{}`, "", "run", "--gate", "--", claude); res.code != 3 || !strings.Contains(res.stdout, "from the vault only") {
		t.Errorf("a key that is not the vault's: %+v", res)
	}
	if _, _, _, hits := p.last(); hits != 0 {
		t.Errorf("%d request(s) went out", hits)
	}
	for _, args := range [][]string{{"--gate", "x=http://192.0.2.1"}, {"--gate", "x"}, {"--gate", "a=https://b.test", "--gate", "a=https://c.test"}, {"--gate-keys", "none"}, {"--gate-web", "yes"}} {
		dir, err := os.MkdirTemp("", "ct")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		cmd := exec.Command(filepath.Join(binDir, "claimtagd"), args...)
		cmd.Env = append(w.env(), "CLAIMTAG_HOME="+dir)
		done := make(chan error, 1)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%q ended well: %s", args, out.String())
			}
		case <-time.After(10 * time.Second):
			cmd.Process.Kill()
			t.Errorf("%q was accepted", args)
		}
	}
}

// What a container has: the socket, and no way to ask the vault itself. Here
// the folder CLAIMTAG_HOME leads nowhere, and packaging/test-isolation.sh does
// it with a container.
func TestGateThroughTheSocket(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the socket for containers is not opened on Windows")
	}
	p := newProvider(t)
	w := start(t, "--gate", "anthropic="+p.URL)
	w.setup()
	mask := w.maskOf(fx.Secrets[0].Name)
	share := w.path("share")
	if st := w.ok("", "", "status").stdout; !strings.Contains(st, "Socket:   "+filepath.Join(share, "broker.sock")) {
		t.Errorf("status: %s", st)
	}
	if fi, err := os.Stat(share); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("the folder for the container: %v %v", fi, err)
	}
	if names, _ := os.ReadDir(share); len(names) != 1 {
		t.Errorf("the folder holds more than the socket: %v", names)
	}
	bin := t.TempDir()
	claude, waittool, envtool := asTool(t, bin, "claude"), asTool(t, bin, "waittool"), asTool(t, bin, "envtool")
	inside := func(stdin string, args ...string) result {
		cmd := exec.Command(filepath.Join(binDir, "claimtag"), append([]string{"run", "--broker-socket", share}, args...)...)
		w.extraEnv = []string{"CLAIMTAG_HOME=" + filepath.Join(w.home, "nowhere")}
		defer func() { w.extraEnv = nil }()
		return w.runCmd(cmd, stdin, "", true)
	}
	res := inside(conversation(t, "none"), "--gate", "--", claude)
	_, _, body, _ := p.last()
	if res.code != 0 || !bytes.Contains(body, []byte("KEY="+mask)) {
		t.Fatalf("exit %d, %s %s; arrived %s", res.code, res.stdout, res.stderr, body)
	}
	assertNoOriginal(t, "what was sent through the socket", body)
	if env := inside("", "--", envtool); !strings.Contains(env.stdout, "CLAIMTAG_BROKER=http://127.0.0.1:") || strings.Contains(env.stdout, "ANTHROPIC_BASE_URL") {
		t.Errorf("the environment without --gate: %s", env.stdout)
	}
	if res := inside("", "--mask", fx.Secrets[0].Name, "--", envtool); res.code != 1 || !strings.Contains(res.stderr, "docker run -e") {
		t.Errorf("--mask inside: %+v", res)
	}

	// The command's own end, and a signal that is sent to 'claimtag run'.
	if res := inside(`{}`, "--gate", "--", claude, "--settings", `{"env":{"ANTHROPIC_BASE_URL":"http://127.0.0.1:1/x"}}`); res.code != 1 {
		t.Errorf("an address that is wrong: %+v", res)
	}
	cmd := exec.Command(filepath.Join(binDir, "claimtag"), "run", "--broker-socket", share, "--", waittool)
	cmd.Env = w.env()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 8)
	io.ReadFull(out, line)
	cmd.Process.Signal(syscall.SIGTERM)
	cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Errorf("the command did not get the signal: it ended with %d", code)
	}

	// The service starts again: the folder is the same, the socket is new.
	w.restart("--agent-callers", "allow", "--agent-listeners", "allow", "--gate", "anthropic="+p.URL)
	if res := inside(`{}`, "--gate", "--", claude); res.code != 1 || !strings.Contains(res.stderr, "claimtag unlock") {
		t.Errorf("with a locked vault: %+v", res)
	}
	w.ok("", fx.Passphrase, "unlock")
	if res := inside(conversation(t, "none"), "--gate", "--", claude); res.code != 0 {
		t.Errorf("after the service started again: %+v", res)
	}
	w.assertClean()
}

// The command for a container, without starting one. What such a container can
// reach is tried with the real tools by packaging/test-isolation.sh.
func TestIsolatedShown(t *testing.T) {
	w := start(t)
	w.setup()
	name := fx.Secrets[0].Name
	project := w.path("my shop")
	for _, dir := range []string{project + "/.git/hooks", project + "/lib/.git", w.home + "/.ssh"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.extraEnv = []string{"XDG_DATA_HOME=" + w.path("data"), "HOME=" + w.home, "TERM=xterm"}
	in := func(dir string, args ...string) result {
		cmd := exec.Command(filepath.Join(binDir, "claimtag"), append([]string{"run"}, args...)...)
		cmd.Dir = dir
		return w.runCmd(cmd, "", "", true)
	}
	if runtime.GOOS != "linux" {
		if res := in(project, "--isolated", "--show", "--image", "img", "--", "claude"); res.code != 1 || !strings.Contains(res.stderr, "--isolated needs Linux") {
			t.Errorf("on this system: %+v", res)
		}
		return
	}
	res := in(project, "--isolated", "--show", "--image", "img", "--mask", "ANTHROPIC_API_KEY="+name, "--", "claude", "-p", "hi")
	project, _ = filepath.EvalSymlinks(project)
	for _, line := range []string{
		"--network none", "--cap-drop ALL", "--read-only", "--env TERM=xterm", "--env HOME=/home/isolated",
		"--env ANTHROPIC_API_KEY=" + w.maskOf(name), "--env CLAIMTAG_MASKED=ANTHROPIC_API_KEY",
		"--mount 'type=bind,src=" + project + ",dst=" + project + "'",
		"--mount 'type=bind,src=" + project + "/.git,dst=" + project + "/.git,readonly'",
		"--mount 'type=bind,src=" + project + "/lib/.git,dst=" + project + "/lib/.git,readonly'",
		"--mount type=bind,src=" + w.path("share") + ",dst=/run/claimtag,readonly",
		"--mount type=bind,src=" + w.path("data/claimtag-isolated/claude") + ",dst=/home/isolated",
	} {
		if !strings.Contains(res.stdout, "\n    "+line+" \\\n") {
			t.Errorf("no line %s in\n%s%s", line, res.stdout, res.stderr)
		}
	}
	if !strings.HasSuffix(res.stdout, "\n    img claimtag run --gate --broker-socket /run/claimtag -- claude -p hi\n") {
		t.Errorf("the end: %s", res.stdout)
	}
	if _, err := os.Stat(w.path("data")); err == nil {
		t.Error("--show made a folder")
	}
	if res := in(project, "--isolated", "--show", "--writable-git", "--image", "img", "--", "claude"); res.code != 0 || strings.Contains(res.stdout, ".git") {
		t.Errorf("--writable-git: %+v", res)
	}
	for _, c := range []struct {
		dir, err string
		args     []string
	}{
		{w.home, "which is protected", []string{"--isolated", "--show", "--image", "img", "--", "claude"}},
		{w.home + "/.ssh", "is a protected place", []string{"--isolated", "--show", "--image", "img", "--", "claude"}},
		{project, "belong to --isolated", []string{"--show", "--", "claude"}},
		{project, "do not go together", []string{"--isolated", "--broker-socket", w.path("share"), "--", "claude"}},
		{project, `there is no secret "NO_SUCH"`, []string{"--isolated", "--show", "--image", "img", "--mask", "NO_SUCH", "--", "claude"}},
		{project, "usage: claimtag run", []string{"--isolated"}},
	} {
		if res := in(c.dir, c.args...); res.code != 1 || !strings.Contains(res.stderr, c.err) {
			t.Errorf("%q in %s: %+v", c.args, c.dir, res)
		}
	}
	w.assertClean()
}
