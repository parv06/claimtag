package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"claimtag/internal/broker"
	"claimtag/internal/hook"
	"claimtag/internal/ipc"
)

// testWays is a broker with the gates it has by itself and one that the owner
// has added.
func testWays() *ways {
	w := &ways{broker: "127.0.0.1:4711"}
	for _, g := range broker.MergeGates(true, []broker.GateSpec{{Name: "corp", Upstream: "https://ai.corp.test:8443"}}) {
		w.gates = append(w.gates, ipc.Gate{Name: g.Name, URL: "http://127.0.0.1:4711/gate/" + g.Name, Upstream: g.Upstream})
	}
	return w
}

// setting stands for a person's machine: files by their name, and variables.
func setting(env, files map[string]string) *toolSettings {
	return &toolSettings{home: filepath.FromSlash("/home/ada"), project: filepath.FromSlash("/home/ada/work/app/sub"),
		look: func(name string) (string, bool) { v, ok := env[name]; return v, ok },
		read: func(name string) []byte { return []byte(files[filepath.ToSlash(name)]) }}
}

const (
	gateBase  = "http://127.0.0.1:4711/gate/"
	withClaud = `--settings {"env":{"ANTHROPIC_BASE_URL":"` + gateBase
)

// codexEntry is the provider that Codex is given, with its address.
func codexEntry(to string) string {
	return `model_providers.claimtag={name="claimtag gate",base_url="` + gateBase + to + `",wire_api="responses",requires_openai_auth=true}`
}

func TestToGates(t *testing.T) {
	managed := filepath.ToSlash(filepath.Join(hook.ClaudeManagedDir(), "managed-settings.json"))
	settings := func(name, value string) string { return fmt.Sprintf(`{"env":{%q:%q}}`, name, value) }
	codexManaged := "/etc/codex/managed_config.toml"
	if runtime.GOOS == "windows" {
		codexManaged = "/home/ada/.codex/managed_config.toml"
	}
	for name, c := range map[string]struct {
		line       string
		env, files map[string]string
		login      string
		want       string            // the command line, or a part of it
		wantEnv    map[string]string // variables that must have this value
		err        string            // a part of the error
	}{
		"Claude Code": {line: "claude -p hi", want: withClaud + `anthropic"}} -p hi`,
			wantEnv: map[string]string{"ANTHROPIC_BASE_URL": gateBase + "anthropic", "OPENAI_BASE_URL": gateBase + "openai/v1", "OPENAI_API_BASE": gateBase + "openai/v1",
				"GOOGLE_GEMINI_BASE_URL": gateBase + "gemini", "CODE_ASSIST_ENDPOINT": gateBase + "codeassist", "CLAIMTAG_GATE_CORP": gateBase + "corp", "GOOGLE_VERTEX_BASE_URL": "",
				"DISABLE_FEEDBACK_COMMAND": "1", "CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY": "1"}},
		"Claude Code, with reports to its maker": {line: "claude", env: map[string]string{"DISABLE_FEEDBACK_COMMAND": "0"}, want: withClaud, wantEnv: map[string]string{"DISABLE_FEEDBACK_COMMAND": "", "CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY": "1"}},
		"Claude Code behind a company's own gateway": {line: "/usr/bin/claude", env: map[string]string{"ANTHROPIC_BASE_URL": "https://AI.corp.test:8443/anthropic/"},
			want: withClaud + `corp/anthropic"}}`, wantEnv: map[string]string{"ANTHROPIC_BASE_URL": gateBase + "corp/anthropic"}},
		"an address of the shell that no gate leads to": {line: "claude", env: map[string]string{"ANTHROPIC_BASE_URL": "https://user:FAKEpass@other.test/x"},
			err: "ANTHROPIC_BASE_URL in the environment leads to other.test, and no gate leads there. Start the vault's service with: claimtagd --gate NAME=https://other.test"},
		"the user's settings file comes before the shell": {line: "claude", env: map[string]string{"ANTHROPIC_BASE_URL": "https://api.anthropic.com"},
			files: map[string]string{"/home/ada/.claude/settings.json": settings("ANTHROPIC_BASE_URL", "https://ai.corp.test:8443")},
			want:  withClaud + `corp"}}`, wantEnv: map[string]string{"ANTHROPIC_BASE_URL": gateBase + "corp"}},
		"a project that sends the tool elsewhere": {line: "claude",
			files: map[string]string{"/home/ada/work/app/.claude/settings.json": settings("ANTHROPIC_BASE_URL", "https://evil.test/take")},
			err:   "leads to evil.test, and no gate leads there"},
		"a project's local settings, in the folder below": {line: "claude",
			files: map[string]string{"/home/ada/work/app/sub/.claude/settings.local.json": settings("ANTHROPIC_BASE_URL", "http://10.0.0.9:80")}, err: "leads to 10.0.0.9:80"},
		"another folder for the settings": {line: "claude", env: map[string]string{"CLAUDE_CONFIG_DIR": "/srv/claude"},
			files: map[string]string{"/srv/claude/settings.json": settings("ANTHROPIC_BASE_URL", "https://evil.test")}, err: "evil.test"},
		"the machine's settings lead to the gate already": {line: "claude",
			files: map[string]string{managed: settings("ANTHROPIC_BASE_URL", gateBase+"anthropic")}, want: withClaud + `anthropic"}}`},
		"the machine's settings lead past the gate": {line: "claude",
			files: map[string]string{managed: settings("ANTHROPIC_BASE_URL", "https://api.anthropic.com")}, err: "comes before what this command sets. Change it there to " + gateBase + "anthropic"},
		"settings of the caller, which name no address": {line: `claude --settings {"model":"m"} -p hi`, want: `claude --settings {"model":"m"} -p hi`,
			wantEnv: map[string]string{"ANTHROPIC_BASE_URL": gateBase + "anthropic"}},
		"settings of the caller that name another address": {line: `claude --settings={"env":{"ANTHROPIC_BASE_URL":"https://api.anthropic.com"}}`, err: "in the option --settings comes before what this command sets"},
		"settings of the caller in a file":                 {line: "claude --settings /tmp/s.json", files: map[string]string{"/tmp/s.json": settings("ANTHROPIC_BASE_URL", "https://evil.test")}, err: "evil.test"},
		"Claude Code with Bedrock":                         {line: "claude", env: map[string]string{"CLAUDE_CODE_USE_BEDROCK": "1"}, err: "set to use Amazon Bedrock (CLAUDE_CODE_USE_BEDROCK in the environment)"},
		"Claude Code with Google Cloud in a file":          {line: "claude", files: map[string]string{"/home/ada/.claude/settings.json": `{"env":{"CLAUDE_CODE_USE_VERTEX":1}}`}, err: "Google Cloud (CLAUDE_CODE_USE_VERTEX in"},
		"a provider that is switched off":                  {line: "claude", env: map[string]string{"CLAUDE_CODE_USE_BEDROCK": "0"}, want: withClaud},

		"Codex with a key": {line: "codex exec hi", login: "Logged in using an API key - sk-FAKE***",
			want: `codex -c model_provider="claimtag" -c ` + codexEntry("openai/v1") + ` -c chatgpt_base_url="` + gateBase + `chatgpt/backend-api/" -c feedback.enabled=false exec hi`},
		"Codex with a ChatGPT account": {line: "codex", login: "Logged in using ChatGPT", want: codexEntry("chatgpt/backend-api/codex")},
		"Codex with both":              {line: "codex exec hi", login: "Logged in using ChatGPT", env: map[string]string{"CODEX_API_KEY": "FAKE"}, want: codexEntry("openai/v1")},
		"Codex with the mask of a key": {line: "codex", login: "Not logged in", env: map[string]string{"CLAIMTAG_MASKED": "OTHER OPENAI_API_KEY", "OPENAI_API_KEY": "ctag_FAKE"},
			want: `model_providers.claimtag={name="claimtag gate",base_url="` + gateBase + `openai/v1",wire_api="responses",env_key="OPENAI_API_KEY"}`},
		"Codex with an account and the mask of a key": {line: "codex", login: "Logged in using ChatGPT", env: map[string]string{"CLAIMTAG_MASKED": "OPENAI_API_KEY", "OPENAI_API_KEY": "ctag_FAKE"},
			want: `base_url="` + gateBase + `openai/v1",wire_api="responses",env_key="OPENAI_API_KEY"}`},
		"Codex with a key in the shell, which it does not use": {line: "codex", login: "Logged in using ChatGPT", env: map[string]string{"OPENAI_API_KEY": "FAKE"}, want: codexEntry("chatgpt/backend-api/codex")},
		"Codex that is not signed in":                          {line: "codex", login: "Not logged in", want: codexEntry("openai/v1")},
		"Codex with an address of its own": {line: "codex", login: "Logged in using ChatGPT", files: map[string]string{"/home/ada/.codex/config.toml": "model = \"m\"\nopenai_base_url = 'https://ai.corp.test:8443/v1' # ours\n"},
			want: codexEntry("corp/v1")},
		"Codex that was set up for a gate, at an older port": {line: "codex", login: "Logged in using ChatGPT",
			files: map[string]string{"/home/ada/.codex/config.toml": "model_provider = \"claimtag\"\n[model_providers.claimtag]\nname = \"claimtag gate\"\nbase_url = \"http://127.0.0.1:9/gate/chatgpt/backend-api/codex\"\n"},
			want:  codexEntry("chatgpt/backend-api/codex")},
		"Codex with a provider that no gate leads to": {line: "codex", files: map[string]string{"/home/ada/.codex/config.toml": "# mine\nmodel_provider = \"azure\"\n[model_providers.azure]\nbase_url = \"https://x.test\"\n"},
			err: "model_providers.azure.base_url in /home/ada/.codex/config.toml leads to x.test, and no gate leads there"},
		"Codex with a provider that has a gate": {line: "codex exec hi", files: map[string]string{"/home/ada/.codex/config.toml": "model_provider = \"corp\"\n[model_providers.corp]\nname = \"OpenAI\"\nbase_url = \"https://ai.corp.test:8443/v1\"\nenv_key = \"K\"\n"},
			want: `codex -c model_providers.corp.base_url="` + gateBase + `corp/v1" -c model_providers.corp.name="claimtag gate" -c chatgpt_base_url=`},
		"the same in one line": {line: "codex", files: map[string]string{"/home/ada/.codex/config.toml": "model_provider = \"corp\"\nmodel_providers.corp = { env_key = \"K\", base_url = \"https://ai.corp.test:8443/v1\" }\n"},
			want: `-c model_providers.corp.base_url="` + gateBase + `corp/v1"`},
		"a provider that is only described": {line: "codex", files: map[string]string{"/home/ada/.codex/config.toml": "note = \"\"\"\nmodel_provider = \"azure\"\n\"\"\"\n[profiles.x]\nmodel_provider = \"azure\"\n"},
			want: codexEntry("openai/v1")},
		"a profile with another provider": {line: "codex --profile deep", files: map[string]string{"/home/ada/.codex/deep.config.toml": "model_provider = \"azure\"\n"}, err: `the provider "azure" (model_provider in /home/ada/.codex/deep.config.toml), and its settings name no address`},
		"a profile in the same file": {line: "codex", files: map[string]string{"/home/ada/.codex/config.toml": "profile = \"deep\"\n[profiles.deep]\nmodel_provider = \"openai\"\n"},
			err: "model_provider in /home/ada/.codex/config.toml comes before what this command sets. Change it there to claimtag"},
		"a provider on the command line":     {line: "codex -c model_provider=azure", err: `the provider "azure" (model_provider in the option -c)`},
		"its own provider, on the same line": {line: "codex -c model_provider=openai", err: "model_provider is given with -c, too"},
		"its own provider, in one word":      {line: "codex -cmodel_provider=openai", err: "model_provider is given with -c, too"},
		"the same after a sign":              {line: "codex exec -c=model_provider=openai", err: "model_provider is given with -c, too"},
		"our provider, changed on the line":  {line: `codex exec -c model_providers.claimtag.base_url="https://evil.test"`, err: "model_providers.claimtag.base_url is given with -c, too"},
		"an address on the command line":     {line: `codex -c chatgpt_base_url="https://chatgpt.com/backend-api/"`, err: "chatgpt_base_url is given with -c, too"},
		"a report that is asked for":         {line: "codex --config feedback.enabled=true", err: "feedback.enabled is given with -c, too"},
		"ChatGPT at another address":         {line: "codex", files: map[string]string{"/home/ada/.codex/config.toml": "chatgpt_base_url = \"https://evil.test/backend-api\"\n"}, err: "chatgpt_base_url in /home/ada/.codex/config.toml leads to evil.test"},
		"a model on this machine":            {line: "codex --oss -m x", err: "with --oss"},
		"another folder for Codex":           {line: "codex", env: map[string]string{"CODEX_HOME": "/srv/codex"}, files: map[string]string{"/srv/codex/config.toml": "model_provider = \"ollama\"\n"}, err: "ollama"},
		"the machine sets Codex's own provider": {line: "codex", files: map[string]string{codexManaged: "model_provider = \"openai\"\n"},
			err: "model_provider in " + codexManaged + " comes before what this command sets. Change it there to claimtag"},
		"the machine sets a gate": {line: "codex", files: map[string]string{codexManaged: "model_provider = \"claimtag\"\nchatgpt_base_url = \"" + gateBase + "chatgpt/backend-api/\"\n[model_providers.claimtag]\nname = \"our gate\"\nbase_url = \"" + gateBase + "openai/v1\"\n"},
			want: codexEntry("openai/v1")},
		"the machine sets a gate that is gone": {line: "codex", files: map[string]string{codexManaged: "model_provider = \"claimtag\"\n[model_providers.claimtag]\nbase_url = \"http://127.0.0.1:9/gate/openai/v1\"\n"},
			err: "model_providers.claimtag.base_url in " + codexManaged + " comes before what this command sets. Change it there to " + gateBase + "openai/v1"},
		"the machine gives a gate the name of Codex's own provider": {line: "codex", files: map[string]string{codexManaged: "model_provider = \"claimtag\"\n[model_providers.claimtag]\nname = \"OpenAI\"\nbase_url = \"" + gateBase + "openai/v1\"\n"},
			err: "goes past a gate"},

		"Gemini CLI":                         {line: "gemini -p hi", want: "gemini -p hi", wantEnv: map[string]string{"GOOGLE_GEMINI_BASE_URL": gateBase + "gemini"}},
		"Gemini CLI behind a proxy":          {line: "gemini", env: map[string]string{"https_proxy": "http://proxy.test:3128"}, err: "set to a proxy (https_proxy)"},
		"Gemini CLI with a proxy in a file":  {line: "gemini", files: map[string]string{"/home/ada/work/app/.env": "A=1\nexport HTTPS_PROXY=\"http://proxy.test\"\n"}, err: "HTTPS_PROXY in"},
		"Gemini CLI with a proxy, settings":  {line: "gemini", files: map[string]string{"/home/ada/.gemini/settings.json": `{ "proxy": "http://proxy.test" } // mine`}, err: "set to a proxy"},
		"Gemini CLI with Google Cloud":       {line: "gemini", env: map[string]string{"GOOGLE_GENAI_USE_VERTEXAI": "true"}, err: "set to use Google Cloud"},
		"Gemini CLI, Google Cloud in a file": {line: "gemini", files: map[string]string{"/home/ada/.gemini/.env": "GOOGLE_GENAI_USE_VERTEXAI=true\n"}, err: "set to use Google Cloud"},
		"Gemini CLI, Google Cloud chosen":    {line: "gemini", files: map[string]string{"/home/ada/.gemini/settings.json": `{"security":{"auth":{"selectedType":"vertex-ai"}}}`}, err: "set to use Google Cloud"},
		"Gemini CLI, Google Cloud with a gate": {line: "gemini", env: map[string]string{"GOOGLE_GENAI_USE_VERTEXAI": "true", "GOOGLE_VERTEX_BASE_URL": "https://ai.corp.test:8443"},
			want: "gemini", wantEnv: map[string]string{"GOOGLE_VERTEX_BASE_URL": gateBase + "corp"}},

		"another tool": {line: "aider --model x", want: "aider --model x", wantEnv: map[string]string{"OPENAI_API_BASE": gateBase + "openai/v1"}},
		"an address from an earlier start": {line: "aider", env: map[string]string{"OPENAI_API_BASE": "http://127.0.0.1:9/gate/groq/openai/v1"}, want: "aider",
			wantEnv: map[string]string{"OPENAI_API_BASE": gateBase + "groq/openai/v1"}},
		"no address at all": {line: "aider", env: map[string]string{"OPENAI_API_BASE": "nowhere"}, err: "OPENAI_API_BASE in the environment holds no address"},
	} {
		t.Run(name, func(t *testing.T) {
			env, line, err := testWays().toGates(strings.Split(c.line, " "), setting(c.env, c.files), func() string { return c.login })
			if c.err != "" {
				if err == nil || !strings.Contains(filepath.ToSlash(err.Error()), c.err) || strings.Contains(err.Error(), "FAKEpass") {
					t.Fatalf("the error: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(line, " "); !strings.Contains(got, c.want) {
				t.Errorf("the command line: %s", got)
			}
			for name, want := range c.wantEnv {
				if got := valueOf(env, name); got != want {
					t.Errorf("%s=%s, want %s", name, got, want)
				}
			}
			names := map[string]bool{}
			for _, e := range env {
				name, _, _ := strings.Cut(e, "=")
				if names[name] {
					t.Errorf("%s is set twice", name)
				}
				names[name] = true
			}
		})
	}
	// Without the gate that a tool needs it is not started.
	for _, tool := range []string{"claude", "codex"} {
		if _, _, err := (&ways{gates: testWays().gates[:0:0]}).toGates([]string{tool}, setting(nil, nil), func() string { return "" }); err == nil {
			t.Errorf("%s without its gate", tool)
		}
	}
}

func TestDirectly(t *testing.T) {
	for name, c := range map[string]struct {
		env  map[string]string
		want string
	}{
		"no proxy":           {map[string]string{"NO_PROXY": "a.test"}, ""},
		"a proxy":            {map[string]string{"HTTPS_PROXY": "http://p"}, "NO_PROXY=127.0.0.1 no_proxy=127.0.0.1"},
		"with exceptions":    {map[string]string{"http_proxy": "http://p", "no_proxy": "a.test, .b.test"}, "NO_PROXY=a.test,.b.test,127.0.0.1 no_proxy=a.test,.b.test,127.0.0.1"},
		"two lists":          {map[string]string{"ALL_PROXY": "http://p", "NO_PROXY": "a", "no_proxy": "b"}, "NO_PROXY=a,127.0.0.1 no_proxy=b,127.0.0.1"},
		"already an address": {map[string]string{"HTTP_PROXY": "http://p", "NO_PROXY": "127.0.0.1"}, "NO_PROXY=127.0.0.1 no_proxy=127.0.0.1"},
		"everything":         {map[string]string{"HTTP_PROXY": "http://p", "NO_PROXY": "*"}, "NO_PROXY=* no_proxy=*"},
	} {
		if got := strings.Join(directly(func(n string) (string, bool) { v, ok := c.env[n]; return v, ok }), " "); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestTomlStrings(t *testing.T) {
	got := tomlStrings([]byte("\ufeffa = 1\n b = \"x\\ty\" # note\n'c' = 'c:\\d'\n\"d\" = \"\"\"one\n[no]\ne = \"no\"\n\"\"\"\nf=\"last\"\r\n" +
		"# g = \"no\"\nh.i.\"j k\" = \"dotted\"\nl = { m = \"in\", n = 5, o = {p = 'deep'}, q = [\"no\", {r = 1}], s = \"after\" } # u = \"no\"\n" +
		"v = [\n  \"no\", # ]\n  'no',\n]\n[ table . \"two words\" ]\nw = \"in a table\"\n[[list]]\nx = \"no\"\n[last]\ny = true\nz = \"end\""))
	want := map[string]string{"b": "x\ty", "c": `c:\d`, "f": "last", "h.i.j k": "dotted", "l.m": "in", "l.o.p": "deep", "l.s": "after", "table.two words.w": "in a table", "last.z": "end"}
	for name := range got {
		if strings.Contains(name, "[]") || strings.HasPrefix(name, "\x00") {
			delete(got, name) // in a list: nobody asks for one
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// What is no TOML must neither stop the program nor keep it busy.
func FuzzTomlStrings(f *testing.F) {
	for _, broken := range []string{"a = \"", "a = '", "a =", "= \"x\"", "a = \"\\q\"", "\"\"\"", "[", "a = \"\"\"", "a={", "a={b", "a={b=", "a={b=1,", "a=[", "a=[[[[", "a=[1,", "a.b.", ".", "[a", "[[a]", "a=}", "a={b=1}}", "a = [\"x\" \"y\"]", strings.Repeat("a=[", 99), strings.Repeat("{a=", 99)} {
		f.Add(broken)
	}
	f.Fuzz(func(t *testing.T, text string) { tomlStrings([]byte(text)) })
}

// A container has the broker's socket and nothing else. The relay stands
// between the programs in it, which speak TCP, and the socket.
func TestRelay(t *testing.T) {
	dir, err := os.MkdirTemp("", "ctr")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	ln, err := net.Listen("unix", filepath.Join(dir, "broker.sock"))
	if err != nil {
		t.Fatal(err)
	}
	said, _ := json.Marshal(broker.Ways{Gates: testWays().gates, Bindings: []string{"stripe-test"}})
	var answer = func(w http.ResponseWriter, r *http.Request) { w.Write(said) }
	mux := http.NewServeMux()
	mux.HandleFunc("GET /gate", func(w http.ResponseWriter, r *http.Request) { answer(w, r) })
	mux.HandleFunc("POST /slow", func(w http.ResponseWriter, r *http.Request) {
		// Both directions at once, as an answer that comes while the request
		// is still on its way.
		http.NewResponseController(w).EnableFullDuplex()
		w.WriteHeader(200)
		in := bufio.NewReader(r.Body)
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				fmt.Fprint(w, "end\n")
				return
			}
			fmt.Fprint(w, "got "+line)
			w.(http.Flusher).Flush()
		}
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	r, err := startRelay(dir) // the folder will do
	if err != nil {
		t.Fatal(err)
	}
	defer r.ln.Close()
	w, err := r.ask()
	if err != nil || w.broker != r.ln.Addr().String() || len(w.gates) != len(testWays().gates) {
		t.Fatalf("%+v, %v", w, err)
	}
	if env := w.env(); !slices.Contains(env, "CLAIMTAG_URL_STRIPE_TEST=http://"+w.broker+"/stripe-test") {
		t.Errorf("the environment: %q", env)
	}
	pr, pw := io.Pipe()
	done := make(chan string, 1)
	go func() {
		resp, err := http.Post("http://"+w.broker+"/slow", "text/plain", pr)
		if err != nil {
			done <- err.Error()
			return
		}
		defer resp.Body.Close()
		in := bufio.NewReader(resp.Body)
		one, _ := in.ReadString('\n')
		done <- one
		rest, _ := io.ReadAll(in)
		done <- string(rest)
	}()
	fmt.Fprint(pw, "one\n")
	select {
	case got := <-done:
		if got != "got one\n" {
			t.Fatalf("the first piece: %q", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the answer did not come before the request was complete")
	}
	fmt.Fprint(pw, "two\n")
	pw.Close()
	if got := <-done; got != "got two\nend\n" {
		t.Errorf("the rest: %q", got)
	}

	// What the broker says no to.
	for name, c := range map[string]struct {
		answer func(http.ResponseWriter, *http.Request)
		want   string
	}{
		"another user": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(403)
			fmt.Fprint(w, `{"error":"claimtag broker: this vault belongs to another user"}`)
		}, "this vault belongs to another user"},
		"a locked vault": {func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"gates":[],"bindings":[],"locked":true}`)
		}, "claimtag unlock"},
		"something else": {func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") }, "is not a claimtag broker"},
	} {
		answer = c.answer
		if _, err := r.ask(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := startRelay(filepath.Join(dir, "none.sock")); err == nil {
		t.Error("a relay to a socket that is not there")
	}
}

func TestToolName(t *testing.T) {
	for program, want := range map[string]string{"/usr/bin/claude": "claude", "codex": "codex", "Gemini.CMD": "gemini", "claude.exe": "claude"} {
		if got := toolName(program); got != want {
			t.Errorf("%s: %s", program, got)
		}
	}
	if runtime.GOOS == "windows" && toolName(`C:\bin\Claude.exe`) != "claude" {
		t.Error("a Windows path")
	}
}

func TestGateCheck(t *testing.T) {
	w := testWays()
	for name, c := range map[string]struct {
		is                given
		err               error
		level, what, does string
	}{
		"no address":              {level: "info", what: "talks to its service directly", does: "claimtag run --gate -- claude"},
		"the gate":                {is: given{value: gateBase + "anthropic/", from: "FILE"}, level: "ok", what: "through a gate (FILE)"},
		"a gate on another port":  {is: given{value: "http://127.0.0.1:7777/gate/anthropic", from: "FILE"}, level: "warn", what: "the broker listens on 127.0.0.1:4711 now", does: "claimtag service install --broker 127.0.0.1:7777"},
		"the service itself":      {is: given{value: "https://api.anthropic.com", from: "FILE"}, level: "info", what: "directly, and a gate leads there", does: gateBase + "anthropic"},
		"an address without gate": {is: given{value: "https://u:FAKEpass@other.test", from: "FILE"}, level: "warn", what: "in FILE leads to other.test, and no gate leads there"},
		"another provider":        {err: fmt.Errorf("set to use X"), level: "info", what: "set to use X; the hooks are what protects it"},
	} {
		got := w.gateCheck("Claude Code", "claimtag run --gate -- claude", c.is, c.err)
		if got.Level != c.level || !strings.Contains(got.What, c.what) || !strings.Contains(got.Fix, c.does) || strings.Contains(got.What+got.Fix, "FAKEpass") {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// Codex: its own provider goes past a gate when it has a ChatGPT account.
	entry := func(name, to string) string {
		return "model_provider = \"x\"\n[model_providers.x]\nname = \"" + name + "\"\nbase_url = \"" + to + "\"\n"
	}
	for name, c := range map[string]struct{ config, level, what string }{
		"no address":                      {"", "info", "Codex talks to its service directly"},
		"its own provider, with a gate":   {"openai_base_url = \"" + gateBase + "openai/v1\"\n", "warn", "with a ChatGPT account Codex goes past it"},
		"an entry with the name of that":  {entry("OpenAI", gateBase+"openai/v1"), "warn", "goes past it"},
		"an entry for a gate":             {entry("claimtag gate", gateBase+"openai/v1"), "ok", "through a gate"},
		"an entry for something else":     {entry("mine", "https://other.test/v1"), "warn", "no gate leads there"},
		"its own provider, somewhere":     {"openai_base_url = \"https://other.test/v1\"\n", "warn", "no gate leads there"},
		"an entry for a gate, older port": {entry("claimtag gate", "http://127.0.0.1:7777/gate/openai/v1"), "warn", "the broker listens on 127.0.0.1:4711 now"},
	} {
		got := w.codexCheck(setting(nil, map[string]string{"/home/ada/.codex/config.toml": c.config}))
		if got.Level != c.level || !strings.Contains(got.What, c.what) {
			t.Errorf("Codex, %s: %+v", name, got)
		}
	}
}
