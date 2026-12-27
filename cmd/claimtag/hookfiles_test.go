package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"claimtag/internal/hook"
	"claimtag/internal/identity"
)

// quiet keeps what a command prints out of the test's output.
func quiet(t *testing.T, do func() error) (string, error) {
	t.Helper()
	was := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	done := make(chan string)
	go func() {
		var b strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		done <- b.String()
	}()
	err = do()
	w.Close()
	os.Stdout = was
	return <-done, err
}

// atHome gives the test a home folder of its own, with nothing that a
// variable moves elsewhere.
func atHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	for _, v := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "COPILOT_HOME", "GEMINI_CLI_HOME", "QWEN_HOME", "CRUSH_GLOBAL_CONFIG", "XDG_CONFIG_HOME", "CLINE_DIR", "CLINE_DATA_DIR", "CLINE_GLOBAL_SETTINGS_PATH"} {
		t.Setenv(v, "")
	}
	return home
}

// filesIn returns every file below a folder with its content.
func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if !d.IsDir() {
			raw, _ := os.ReadFile(path)
			rel, _ := filepath.Rel(dir, path)
			out[filepath.ToSlash(rel)] = string(raw)
		}
		return nil
	})
	return out
}

func places(t *testing.T) (project, home scope) {
	return scope{dir: t.TempDir()}, scope{user: true, dir: atHome(t)}
}

// Every adapter has a set-up, texts and a word on what happens without claimtag.
func TestEveryToolIsComplete(t *testing.T) {
	for _, name := range hook.AdapterNames() {
		if _, ok := hookSetups[name]; !ok {
			t.Errorf("%s has no hook file", name)
		}
		if installers[name].title == "" || installers[name].how == "" {
			t.Errorf("%s has no text", name)
		}
		if closing[name].stops == "" {
			t.Errorf("%s: what stops when claimtag fails?", name)
		}
	}
	for name, s := range hookSetups {
		if _, ok := hook.Adapters[name]; !ok {
			t.Errorf("%s has a hook file and no adapter", name)
		}
		// The vault has to know the tool too: some commands are the owner's.
		for _, program := range s.programs {
			if identity.AITool(identity.Peer{PID: -1, Exe: "/usr/bin/" + program}) == "" {
				t.Errorf("%s: the vault takes %s for an ordinary program", name, program)
			}
		}
	}
	if len(installers) != len(hookSetups) || len(closing) != len(hookSetups) {
		t.Errorf("%d set-ups, %d texts, %d words on failing", len(hookSetups), len(installers), len(closing))
	}
}

// eachHook calls look with every hook of a file: its event and its handler.
func eachHook(f hookFile, look func(event string, h *object)) {
	switch hooks := f.hooks.(type) {
	case []any:
		for _, h := range hooks {
			action := h.(*object).get("action").(*object)
			look(h.(*object).get("trigger").(string), obj("command", action.get("command"), "timeout", h.(*object).get("timeout")))
		}
	case *object:
		for _, event := range hooks.keys {
			entries, ok := hooks.get(event).([]any)
			if !ok {
				eachHook(hookFile{hooks: hooks.get(event)}, look)
				continue
			}
			for _, e := range entries {
				if inner, ok := e.(*object).get("hooks").([]any); ok {
					for _, h := range inner {
						look(event, h.(*object))
					}
				} else {
					look(event, e.(*object))
				}
			}
		}
	}
}

// commandOf returns the program and its arguments, or the line for a shell.
func commandOf(h *object) (line string, argv []string) {
	if args, ok := h.get("args").([]string); ok {
		program, _ := h.get("command").(string)
		if program == "" {
			program, _ = h.get("exec").(string)
		}
		return "", append([]string{program}, args...)
	}
	for _, k := range []string{"command", "bash"} {
		if s, ok := h.get(k).(string); ok {
			return s, nil
		}
	}
	return "", nil
}

// The adapter knows every event that the hook file names, by the name in the
// file.
func TestEveryEventInAHookFileIsKnown(t *testing.T) {
	project, home := places(t)
	for name := range hookSetups {
		for _, at := range []scope{project, home} {
			n := 0
			files := setupFiles(name, "claimtag", at)
			if files[0].whole != nil {
				continue // a plugin names no hooks: plugins_test.go
			}
			for _, f := range files {
				eachHook(f, func(event string, h *object) {
					n++
					for _, field := range []string{"hook_event_name", "hookEventName", "event"} {
						if name == "claude-code" && field == "hookEventName" {
							continue // that is Grok Build, which has fewer events
						}
						raw, _ := json.Marshal(map[string]string{field: event})
						ev, err := hook.Adapters[name].Parse(raw, hook.Hint{Event: event, Getenv: func(string) string { return "" }})
						if err != nil || ev.Kind == 0 {
							t.Errorf("%s does not know its own event %s (%s): %v", name, event, field, err)
						}
					}
					if s, ok := h.get("timeout").(int); !ok && h.get("timeoutSec") == nil || ok && (s < 10 || s > 20 && s < 10000) {
						t.Errorf("%s %s: a time limit of %v", name, event, h.get("timeout"))
					}
				})
			}
			if n < 3 {
				t.Errorf("%s: %d hooks", name, n)
			}
		}
	}
}

// standIn puts a program into a folder with a blank in its name, which writes
// down how it was called and what it was given, prints the text of a file and
// ends with the status in another.
func standIn(t *testing.T) (program string, called func() (args, input string)) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	dir := filepath.Join(t.TempDir(), "it's a folder")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	program = filepath.Join(dir, "claimtag")
	script := "#!/bin/sh\nd=$(dirname \"$0\")\nprintf '%s\\n' \"$*\" >\"$d/args\"\ncat >\"$d/input\"\ncat \"$d/says\" 2>/dev/null\nif [ -f \"$d/ends\" ]; then exit \"$(cat \"$d/ends\")\"; fi\n"
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return program, func() (string, string) {
		args, _ := os.ReadFile(filepath.Join(dir, "args"))
		input, _ := os.ReadFile(filepath.Join(dir, "input"))
		return strings.TrimSpace(string(args)), string(input)
	}
}

type ran struct {
	stdout, stderr string
	status         int
}

func start(t *testing.T, h *object, input string) ran {
	t.Helper()
	line, argv := commandOf(h)
	if argv == nil {
		argv = []string{"sh", "-c", line}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = strings.NewReader(input)
	var out, errs strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	r := ran{out.String(), errs.String(), 0}
	if exit := new(exec.ExitError); errors.As(err, &exit) {
		r.status = exit.ExitCode()
	} else if err != nil {
		r.status = -1 // could not be started
	}
	return r
}

// Every hook in the owner's settings starts the program by its full path,
// with an event on its input. When the program answers, the tool gets the
// answer as it is. When it is gone or fails, the tool is told to stop, in the
// one way that the tool understands.
func TestHooksOfAUserFailClosed(t *testing.T) {
	program, called := standIn(t)
	dir := filepath.Dir(program)
	_, home := places(t)
	// How each tool is told: by a field in the file, by status 2, or by an
	// answer. The tools carry on for the events that are not named.
	told := map[string]map[string]string{
		"claude-code": {"UserPromptSubmit": "onFailure", "PreToolUse": "onFailure", "PreSkillShellCommand": "onFailure", "PostToolUse": "onFailure", "PostToolBatch": "onFailure", "PreCompact": "onFailure"},
		"codex":       {"UserPromptSubmit": "2", "PreToolUse": "2", "PostToolUse": "2"},
		"copilot":     {"preToolUse": "always"},
		"grok-build":  {"beforeSubmitPrompt": "failClosed", "preToolUse": "failClosed", "beforeReadFile": "failClosed", "beforeTabFileRead": "failClosed"},
		"gemini-cli":  {"BeforeAgent": "2", "BeforeTool": "2", "AfterTool": "2", "BeforeModel": "2"},
		"windsurf":    {"UserPromptSubmit": "2", "PreToolUse": "2"},
		"kiro":        {"UserPromptSubmit": "2", "PreToolUse": "2"},
		"antigravity": {"PreInvocation": "terminationBehavior", "PreToolUse": "deny", "PostToolUse": "overwriteResult"},
		"qwen-code":   {"UserPromptSubmit": "onFailure", "UserPromptExpansion": "onFailure", "PreToolUse": "onFailure", "PostToolUse": "onFailure", "PostToolBatch": "onFailure"},
		"droid":       {"UserPromptSubmit": "onFailure", "PreToolUse": "onFailure", "PostToolUse": "onFailure"},
		"goose":       {"PreToolUse": "on_failure"},
		"crush":       {"PreToolUse": "on_error"},
		"auggie":      {"PreToolUse": "2"},
		"trae":        {"UserPromptSubmit": "2", "PreToolUse": "2"},
	}
	plugins := 0
	for name := range hookSetups {
		seen := map[string]bool{}
		if setupFiles(name, program, home)[0].whole != nil {
			plugins++ // stops by itself what claimtag cannot check: plugins_test.go
			continue
		}
		for _, f := range setupFiles(name, program, home) {
			eachHook(f, func(event string, h *object) {
				what := name + " " + event
				how := told[name][event]
				seen[event] = true

				// It answers.
				os.WriteFile(filepath.Join(dir, "says"), []byte(`{"a":"it's & <so>"}`), 0o644)
				r := start(t, h, `{"in":"put"}`)
				args, input := called()
				if r.status != 0 || r.stdout != `{"a":"it's & <so>"}` || input != `{"in":"put"}` || !strings.HasPrefix(args, "hook --agent "+name) || !strings.HasSuffix(args, " --strict") {
					t.Errorf("%s: status %d, printed %q, called with %q and %q", what, r.status, r.stdout, args, input)
				}
				os.Remove(filepath.Join(dir, "says"))

				// It fails, and then it is not there.
				os.WriteFile(filepath.Join(dir, "ends"), []byte("1"), 0o644)
				failed := start(t, h, "{}")
				os.Remove(filepath.Join(dir, "ends"))
				os.Rename(program, program+".gone")
				gone := start(t, h, "{}")
				os.Rename(program+".gone", program)
				for _, r := range []ran{failed, gone} {
					switch how {
					case "2":
						if r.status != 2 || strings.TrimSpace(r.stderr) == "" && !(name == "kiro" && r == failed) {
							t.Errorf("%s: status %d with %q", what, r.status, r.stderr)
						}
					case "deny", "terminationBehavior", "overwriteResult":
						var answer map[string]any
						if r.status != 0 || json.Unmarshal([]byte(r.stdout), &answer) != nil || answer["decision"] != how && answer[how] == nil {
							t.Errorf("%s: status %d, answer %q", what, r.status, r.stdout)
						}
					default:
						if r.status == 0 || r.stdout != "" {
							t.Errorf("%s: a hook that fails ends with status %d and %q", what, r.status, r.stdout)
						}
						if r.status == 2 {
							t.Errorf("%s: status 2, which this tool was not said to need", what)
						}
					}
				}
				for _, field := range []string{"onFailure", "failClosed", "on_failure", "on_error"} {
					if h.has(field) != (how == field) {
						t.Errorf("%s: %s is %v", what, field, h.get(field))
					}
				}
				if name == "kiro" && how == "2" { // its own refusal goes through as it is
					os.WriteFile(filepath.Join(dir, "ends"), []byte("2"), 0o644)
					if r := start(t, h, "{}"); r.status != 2 || r.stderr != "" {
						t.Errorf("%s: a refusal ends with status %d and %q", what, r.status, r.stderr)
					}
					os.Remove(filepath.Join(dir, "ends"))
				}
			})
		}
		for event := range told[name] {
			if !seen[event] {
				t.Errorf("%s has no hook for %s", name, event)
			}
		}
	}
	if len(told)+plugins != len(hookSetups) || plugins != 4 {
		t.Errorf("%d tools in this test and %d with a plugin, %d in the program", len(told), plugins, len(hookSetups))
	}
}

// A project's hooks belong to everybody: they call claimtag by its name and
// ask for nothing to be stopped where it is missing.
func TestHooksOfAProjectCarryOn(t *testing.T) {
	project, _ := places(t)
	for name, s := range hookSetups {
		if s.pluginOnly {
			continue
		}
		for _, f := range setupFiles(name, "claimtag", project) {
			eachHook(f, func(event string, h *object) {
				line, argv := commandOf(h)
				if argv != nil || !strings.HasPrefix(line, "claimtag hook --agent "+name) || strings.Contains(line, "--strict") || strings.ContainsAny(line, "|&;'\"") {
					t.Errorf("%s %s: %q %v", name, event, line, argv)
				}
				for _, field := range []string{"onFailure", "failClosed", "on_failure", "on_error"} {
					if h.has(field) {
						t.Errorf("%s %s has %s", name, event, field)
					}
				}
			})
		}
	}
}

// Each tool, in a project and at home: the hooks go in, a second run finds
// nothing to do, and they come out without a trace.
func TestHooksGoInAndOut(t *testing.T) {
	project, home := places(t)
	for name := range hookSetups {
		for _, at := range []scope{project, home} {
			if !at.user && hookSetups[name].pluginOnly {
				continue
			}
			files := setupFiles(name, "/opt/claimtag/bin/claimtag", at)
			in := changesFor(files, at)
			if len(in) != len(files) {
				t.Fatalf("%s: %d changes for %d files", name, len(in), len(files))
			}
			if out, err := quiet(t, func() error { return applyChanges(in, true) }); err != nil {
				t.Fatalf("%s: %v\n%s", name, err, out)
			}
			for path, text := range filesIn(t, at.dir) {
				if ext := filepath.Ext(path); ext == ".js" || ext == ".mjs" || ext == ".ts" {
					continue
				}
				if !json.Valid([]byte(text)) || !strings.HasSuffix(text, "}\n") {
					t.Errorf("%s: %s is no JSON:\n%s", name, path, text)
				}
			}
			if again := changesFor(files, at); len(again) != 0 {
				t.Errorf("%s: a second run would change %v", name, again[0].summary)
			}
			// claimtag moved: its hooks are brought up to date, not doubled.
			moved := setupFiles(name, "/usr/bin/claimtag", at)
			quiet(t, func() error { return applyChanges(changesFor(moved, at), true) })
			for path, text := range filesIn(t, at.dir) {
				if strings.Contains(text, "/opt/claimtag") || len(changesFor(moved, at)) != 0 {
					t.Errorf("%s: after a move %s says\n%s", name, path, text)
				}
			}
			starts := map[string]int{}
			for _, f := range moved {
				if program, ok := f.startedBy(); ok {
					starts[program]++
				}
			}
			want := 1
			if name == "claude-code" { // the hooks, and the module beside them
				want = 2
			}
			if !maps.Equal(starts, map[string]int{"/usr/bin/claimtag": want}) {
				t.Errorf("%s: the hooks are said to start %v", name, starts)
			}
			quiet(t, func() error { return applyChanges(removalsFor(moved, at), true) })
			if left := filesIn(t, at.dir); len(left) != 0 {
				t.Errorf("%s left behind %v", name, left)
			}
			for _, folder := range []string{".agents/plugins/claimtag", ".claude/skills/claimtag"} {
				if _, err := os.Stat(at.in(folder)); err == nil {
					t.Errorf("%s: the folder of the plugin is still there: %s", name, folder)
				}
			}
		}
	}
}

// A file that holds the hooks and settings of others keeps all of them, in
// their order, and is the same text again once claimtag's part is out.
func TestHooksOfOthersStay(t *testing.T) {
	project, home := places(t)
	for name := range hookSetups {
		for _, at := range []scope{project, home} {
			if !at.user && hookSetups[name].pluginOnly {
				continue
			}
			files := setupFiles(name, "claimtag", at)
			f := files[len(files)-1]
			if f.whole != nil {
				continue // nothing of others is in the file: plugins_test.go
			}
			theirs := obj("zz", obj("n", json.Number("12345678901234567890")), "command", "a && b")
			if f.beside != nil {
				theirs.set(f.beside.keys[0], f.beside.get(f.beside.keys[0]))
			}
			other := obj("command", "./theirs.sh > log && true")
			switch hooks := f.hooks.(type) {
			case []any:
				theirs.set(f.key, []any{other})
			case *object:
				into := theirs
				if f.key != "" {
					into = newObject()
				}
				into.set("SomeOtherEvent", []any{other})
				if event := hooks.keys[len(hooks.keys)-1]; name != "antigravity" {
					into.set(event, []any{other})
				}
				if f.key != "" {
					theirs.set(f.key, into)
				}
			}
			before, err := writeObject(theirs, []byte("{\n\t\"tabs\""))
			if err != nil {
				t.Fatal(err)
			}
			os.MkdirAll(filepath.Dir(f.path), 0o755)
			os.WriteFile(f.path, before, 0o600)

			out, err := quiet(t, func() error { return applyChanges(changesFor(files, at), true) })
			if err != nil || !strings.Contains(out, "everything else in the file stays as it is") {
				t.Fatalf("%s: %v\n%s", name, err, out)
			}
			after, _ := os.ReadFile(f.path)
			if !strings.Contains(string(after), "claimtag hook --agent "+name) && !strings.Contains(string(after), `"claimtag"`) {
				t.Errorf("%s: no hook in\n%s", name, after)
			}
			if n := strings.Count(string(after), "./theirs.sh > log && true"); n != strings.Count(string(before), "./theirs.sh") {
				t.Errorf("%s: the hooks of others are there %d times:\n%s", name, n, after)
			}
			quiet(t, func() error { return applyChanges(removalsFor(files, at), true) })
			if now, _ := os.ReadFile(f.path); string(now) != string(before) {
				t.Errorf("%s: taking the hooks out leaves\n%s\nwhere there was\n%s", name, now, before)
			}
			os.RemoveAll(filepath.Dir(f.path))
		}
	}
}

// A file with comments is not touched: the text to put in is shown.
func TestSettingsWithCommentsAreLeftAlone(t *testing.T) {
	_, home := places(t)
	files := setupFiles("gemini-cli", "claimtag", home)
	text := "{\n  // my theme\n  \"theme\": \"dark\"\n}\n"
	os.MkdirAll(filepath.Dir(files[0].path), 0o755)
	os.WriteFile(files[0].path, []byte(text), 0o600)
	files = append(files, setupFiles("trae", "claimtag", home)...)
	out, err := quiet(t, func() error { return applyChanges(changesFor(files, home), true) })
	if !errors.Is(err, errNotWritten) || !strings.Contains(out, "NOT written") || !strings.Contains(out, `"BeforeTool"`) {
		t.Errorf("%v\n%s", err, out)
	}
	if now, _ := os.ReadFile(files[0].path); string(now) != text {
		t.Errorf("the file is now\n%s", now)
	}
	if _, ok := files[1].startedBy(); !ok {
		t.Error("the other tool was not set up")
	}
	// Taking out: the file never held a hook of claimtag, so nothing is said.
	if c := removalsFor(files[:1], home); len(c) != 0 {
		t.Errorf("%v", c[0].refused)
	}
	os.WriteFile(files[0].path, []byte("{\n  // mine\n  \"hooks\": \"claimtag hook --agent gemini-cli\"\n}\n"), 0o600)
	if c := removalsFor(files[:1], home); len(c) != 1 || c[0].refused == nil {
		t.Errorf("a file with a hook that cannot be taken out: %v", c)
	}
	// Something else than hooks under the key.
	os.WriteFile(files[0].path, []byte(`{"hooks": "none"}`), 0o600)
	if c := changesFor(files[:1], home); len(c) != 1 || c[0].refused == nil {
		t.Errorf("a file with a text in place of the hooks: %v", c)
	}
}

// The line for each shell.
func TestCommandLines(t *testing.T) {
	for _, c := range []struct {
		shell         shell
		program, want string
	}{
		{posix, "claimtag", "claimtag hook --agent x --event E"},
		{posix, "/usr/local/bin/claimtag", "/usr/local/bin/claimtag hook --agent x --event E"},
		{posix, "/home/o'neil/my tools/claimtag", `'/home/o'\''neil/my tools/claimtag' hook --agent x --event E`},
		{posix, `C:\Users\me\claimtag.exe`, `'C:\Users\me\claimtag.exe' hook --agent x --event E`},
		{posix, "/opt/$(id)/`x`/claimtag", "'/opt/$(id)/`x`/claimtag' hook --agent x --event E"},
		{cmdExe, `C:\Users\me\claimtag.exe`, `C:\Users\me\claimtag.exe hook --agent x --event E`},
		{cmdExe, `C:\Program Files (x86)\claimtag.exe`, `"C:\Program Files (x86)\claimtag.exe" hook --agent x --event E`},
		{powerShell, `C:\Users\me\claimtag.exe`, `C:\Users\me\claimtag.exe hook --agent x --event E`},
		{powerShell, `C:\Users\Jan O'Neil\claimtag.exe`, `& 'C:\Users\Jan O''Neil\claimtag.exe' hook --agent x --event E`},
	} {
		r := runner{agent: "x", program: c.program, shell: c.shell}
		if got := r.line("E"); got != c.want {
			t.Errorf("%q in shell %d: %s, want %s", c.program, c.shell, got, c.want)
		}
		if got, ok := programOf(obj("command", r.line("E"))); !ok || got != c.program {
			t.Errorf("%q in shell %d is read back as %q (%v)", c.program, c.shell, got, ok)
		}
	}
}

// npx, uvx and their like start a program from a store that is emptied some
// day, and one in a project is gone when its packages are fetched anew.
func TestAProgramThatWillNotLast(t *testing.T) {
	home := atHome(t)
	shop := filepath.Join(home, "shop")
	for _, dir := range []string{home, shop, filepath.Join(home, "pnpm", "global", "5")} {
		os.MkdirAll(filepath.Join(dir, ".venv"), 0o755)
		os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0o644)
	}
	for path, ok := range map[string]bool{
		"/usr/bin/claimtag": true, "/home/me/.local/bin/claimtag": true,
		"/home/me/.npm-global/lib/node_modules/claimtag/vendor/claimtag":                        true,
		"/home/me/.local/share/uv/tools/claimtag/lib/python3.12/bin/claimtag":                   true,
		"/home/me/.npm/_npx/0a1b2c/node_modules/claimtag/vendor/claimtag":                       false,
		"/home/me/.cache/uv/archive-v0/abc/lib/python3.12/site-packages/x/bin":                  false,
		"/Users/me/Library/Caches/uv/archive-v0/abc/bin/claimtag":                               false,
		"/home/me/.local/pipx/.cache/0a1b2c3d/lib/python3.12/site-packages/bin":                 false,
		"/home/me/.cache/pnpm/dlx/0a1b2c/18f/node_modules/claimtag/vendor/linux-amd64/claimtag": false,
		"/tmp/bunx-1000-claimtag@latest/node_modules/claimtag/vendor/linux-amd64/claimtag":      false,
		"/tmp/xfs-0a1b2c/dlx-4711/node_modules/claimtag/vendor/linux-amd64/claimtag":            false,
		`C:\Users\me\AppData\Local\uv\cache\archive-v0\abc\Scripts\claimtag.exe`:                runtime.GOOS != "windows",
		"/mnt/cache/archive-v0/abc/bin/claimtag":                                                false, "/Users/me/Library/Caches/pipx/0a1b/bin/claimtag": false, "/tmp/go-build123/b001/exe/claimtag": false,
		filepath.Join(shop, ".venv", "bin", "claimtag"): false, filepath.Join(home, ".venv", "bin", "claimtag"): true,
		filepath.Join(home, "node_modules", "claimtag", "vendor", "linux-amd64", "claimtag"):              true,
		filepath.Join(shop, "node_modules", "claimtag", "vendor", "linux-amd64", "claimtag"):              false,
		filepath.Join(home, "pnpm", "global", "5", "node_modules", "claimtag", "vendor", "x", "claimtag"): true,
		// Hooks that start it under another name would not be found again, and
		// a name that JSON cannot hold would be written as another one.
		"/home/me/bin/ct": false, "/home/me/claimtag/ct": false, `C:\Tools\Claimtag.exe`: true, "/opt/claimtag_0.2.0_linux_amd64": true,
		"/home/me/\xe9t\xe9/claimtag": false, "/home/me/été/claimtag": true,
	} {
		if err := lasting(path); (err == nil) != ok {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// The rules and settings of Claude Code go in with the hooks, and the hooks
// stay out where the plugin is switched on.
func TestUserSettingsOfClaudeCode(t *testing.T) {
	home := atHome(t)
	path := filepath.Join(home, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("{\n  \"model\": \"x\",\n  \"hooks\": {\n    \"Stop\": [\n      {\n        \"hooks\": []\n      }\n    ]\n  }\n}\n"), 0o600)
	changes, more, err := toolChanges("claude-code", installOpts{user: true})
	if err != nil || len(changes) != 1+3 || len(more) != 0 { // the settings, and the module in three files
		t.Fatal(changes, more, err)
	}
	quiet(t, func() error { return applyChanges(changes, true) })
	doc := readDoc(t, path)
	hooks := doc["hooks"].(map[string]any)
	if len(hooks) != 9 || doc["model"] != "x" || doc[hook.NoShellReply] != false || doc["env"].(map[string]any)[hook.NoFileMentions] != "1" {
		t.Errorf("%v", doc)
	}
	raw, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(raw), "{\n  \"model\": \"x\",\n  \"hooks\": {\n    \"Stop\"") {
		t.Errorf("the order of the file changed:\n%s", raw)
	}
	if c, _, err := toolChanges("claude-code", installOpts{user: true}); err != nil || c != nil {
		t.Errorf("a second run: %v %v", c, err)
	}

	// Taking out: the hooks and the module go, the rules stay.
	out, err := removals("claude-code", installOpts{user: true})
	if err != nil || len(out) != 1+3 || out[0].gone || !out[1].gone || !out[2].gone || !out[3].gone {
		t.Fatal(out, err)
	}
	quiet(t, func() error { return applyChanges(out, true) })
	doc = readDoc(t, path)
	if !reflect.DeepEqual(doc["hooks"], map[string]any{"Stop": []any{map[string]any{"hooks": []any{}}}}) || doc["permissions"] == nil {
		t.Errorf("%v", doc)
	}

	// With the plugin.
	os.WriteFile(path, []byte(`{"enabledPlugins":{"claimtag@claimtag":true}}`), 0o600)
	changes, more, err = toolChanges("claude-code", installOpts{user: true})
	if err != nil || len(changes) != 1 || len(more) != 1 || strings.Contains(string(changes[0].content), `"PreToolUse"`) {
		t.Errorf("%v %v %v", changes, more, err)
	}
	// That entry is about the module alone: the hooks are needed.
	os.WriteFile(path, []byte(`{"enabledPlugins":{"claimtag@skills-dir":true}}`), 0o600)
	changes, more, err = toolChanges("claude-code", installOpts{user: true})
	if err != nil || len(changes) != 1+3 || len(more) != 0 || !strings.Contains(string(changes[0].content), `"PreToolUse"`) {
		t.Errorf("%v %v %v", changes, more, err)
	}
	// Another folder for its settings.
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "elsewhere"))
	changes, _, _ = toolChanges("claude-code", installOpts{user: true})
	if len(changes) != 1+3 || changes[0].path != filepath.Join(home, "elsewhere", "settings.json") {
		t.Fatalf("%v", changes)
	}
	for _, c := range changes[1:] {
		if !strings.HasPrefix(c.path, filepath.Join(home, "elsewhere", "skills", "claimtag")+string(filepath.Separator)) {
			t.Errorf("the module goes to %s", c.path)
		}
	}
}

// Where the hooks go is said wrongly: nothing is written, and no "done".
func TestAPlaceThatIsNoProject(t *testing.T) {
	home := atHome(t)
	yes := []string{"--yes"}
	if _, err := quiet(t, func() error { return cmdAgents(append([]string{"install", "gemini-cli", "--user"}, yes...)) }); err != nil {
		t.Fatal(err)
	}
	before := filesIn(t, home)
	if len(before) != 1 || !strings.Contains(before[".gemini/settings.json"], "--strict") {
		t.Fatalf("%v", before)
	}
	file := filepath.Join(home, ".gemini", "settings.json")
	for says, args := range map[string][]string{
		"is your home folder":      {"install", "gemini-cli", "--project", home},
		"your home folder, and":    {"install", "kiro", "--project", filepath.Join(home, ".gemini", "..")},
		"no such file":             {"install", "gemini-cli", "--project", filepath.Join(home, "no", "such")},
		"is not a folder":          {"install", "gemini-cli", "--project", file},
		"goes with claude-code":    {"install", "gemini-cli", "--user", "--settings", filepath.Join(home, "x.json")},
		"and without --system":     {"install", "claude-code", "--system", "--settings", filepath.Join(home, "x.json")},
		"it goes with claude-code": {"install", "all", "--user", "--settings", filepath.Join(home, "x.json")},
	} {
		out, err := quiet(t, func() error { return cmdAgents(append(args, yes...)) })
		if runtime.GOOS == "windows" && says == "no such file" {
			says = "cannot find"
		}
		if err == nil || !strings.Contains(err.Error(), says) || strings.Contains(out, "wrote") {
			t.Errorf("%v: %v\n%s", args, err, out)
		}
	}
	if after := filesIn(t, home); !reflect.DeepEqual(before, after) {
		t.Errorf("the home folder now holds %v", after)
	}
	// The rules for Claude Code go into the settings of the owner from any
	// folder.
	if _, err := quiet(t, func() error { return cmdAgents([]string{"install", "claude-code", "--project", home, "--yes"}) }); err != nil {
		t.Error(err)
	}
}

// Antigravity keeps hooks in groups that have a name. A hook that somebody has
// put into claimtag's group is theirs still, and claimtag's hooks are found in
// a group that got another name.
func TestTheirHookInOurGroup(t *testing.T) {
	_, home := places(t)
	files := setupFiles("antigravity", "/opt/claimtag", home)
	path := files[0].path
	os.MkdirAll(filepath.Dir(path), 0o755)
	const old = `{"command": "claimtag hook --agent antigravity"}`
	os.WriteFile(path, []byte(`{"claimtag": {"enabled": false, "SessionStart": [{"command": "/a.sh"}, `+old+`], "Stop": [{"command": "/b.sh"}, `+old+`]}, "mine": {"Stop": [`+old+`]}}`), 0o600)
	if _, err := quiet(t, func() error { return applyChanges(changesFor(files, home), true) }); err != nil {
		t.Fatal(err)
	}
	now, _ := os.ReadFile(path)
	doc, err := readObject(now)
	if err != nil {
		t.Fatal(err)
	}
	group := doc.get("claimtag").(*object)
	if start := group.get("SessionStart").([]any); len(start) != 2 || group.get("enabled") != false || len(group.get("Stop").([]any)) != 1 || !group.has("PreToolUse") {
		t.Errorf("%s", now)
	}
	if again := changesFor(files, home); len(again) != 0 {
		t.Errorf("a second run would change %v", again[0].summary)
	}
	if _, err := quiet(t, func() error { return applyChanges(removalsFor(files, home), true) }); err != nil {
		t.Fatal(err)
	}
	now, _ = os.ReadFile(path)
	if doc, err = readObject(now); err != nil || !sameJSON(doc, obj("claimtag", obj("enabled", false, "SessionStart", []any{obj("command", "/a.sh")}, "Stop", []any{obj("command", "/b.sh")}))) {
		t.Errorf("%v\n%s", err, now)
	}
}

// Hooks of a project that find no claimtag guard nothing, and nobody would see
// it.
func TestHooksOfAProjectWithoutTheProgram(t *testing.T) {
	atHome(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	install := func() string {
		out, err := quiet(t, func() error { return cmdAgents([]string{"install", "trae", "--project", t.TempDir(), "--yes"}) })
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	const says = "is not on your PATH"
	if out := install(); !strings.Contains(out, says) {
		t.Errorf("without it:\n%s", out)
	}
	name := "claimtag"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out := install(); strings.Contains(out, says) {
		t.Errorf("with it:\n%s", out)
	}
}

// The administrator of the machine may allow only hooks for every user. Those
// of a user are read then and never run.
func TestWhereOnlyHooksOfTheMachineRun(t *testing.T) {
	home := atHome(t)
	machine := filepath.Join(home, "etc")
	at(t, "claude-code", filepath.Join(machine, "claude-code", "managed-settings.d", "50-claimtag.json"))
	at(t, "codex", filepath.Join(machine, "codex", "hooks.json"))
	const says = "hooks for the whole machine run"
	for _, c := range []struct{ tool, file, content string }{
		{"claude-code", "claude-code/managed-settings.json", `{"allowManagedHooksOnly": true}`},
		{"claude-code", "claude-code/managed-settings.d/10-company.json", `{"allowManagedHooksOnly": true}`},
		{"codex", "codex/requirements.toml", "allow_managed_hooks_only = true\n[features]\nhooks = true\n"},
	} {
		path := filepath.Join(machine, filepath.FromSlash(c.file))
		os.MkdirAll(filepath.Dir(path), 0o755)
		for content, want := range map[string]int{c.content: 1, strings.Replace(c.content, "true", "false", 1): 0} {
			os.WriteFile(path, []byte(content), 0o644)
			out, err := quiet(t, func() error { return cmdAgents([]string{"install", c.tool, "--user", "--yes"}) })
			if err != nil || strings.Count(out, says) != want {
				t.Errorf("%s with %s: %v\n%s", c.tool, content, err, out)
			}
			d := &doctor{home: home, project: t.TempDir()}
			if d.managedOnly(c.tool); len(d.checks) != want {
				t.Errorf("doctor on %s with %s: %+v", c.tool, content, d.checks)
			}
		}
		os.Remove(path)
	}
}

// Hooks that a setting switches off guard nothing, however well they were set
// up. The command that writes them says so, not only doctor.
func TestAnInstallWhereHooksAreSwitchedOff(t *testing.T) {
	home := atHome(t)
	for file, content := range map[string]string{
		".claude/settings.json": `{"disableAllHooks": true}`, ".gemini/settings.json": `{"hooksConfig": {"enabled": false}}`,
		".qwen/settings.json": `{"disableAllHooks": true}`, ".codex/config.toml": "[features]\nhooks = false\n", ".copilot/settings.json": `{"disableAllHooks": true}`,
		".config/opencode/opencode.jsonc": "{\"plugins\": [\"-*\"]} // none", ".cline/data/settings/global-settings.json": `{"disabledPlugins": ["/x/plugins/claimtag.js"]}`,
	} {
		path := filepath.Join(home, filepath.FromSlash(file))
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(content), 0o600)
	}
	project := t.TempDir()
	for _, args := range [][]string{
		{"claude-code", "--user"}, {"gemini-cli", "--user"}, {"qwen-code", "--user"}, {"codex", "--user"}, {"copilot", "--user"}, {"copilot", "--project", project},
		{"gemini-cli", "--user"}, // nothing to write any more, and still switched off
		{"opencode", "--user"}, {"opencode", "--project", project}, {"cline", "--user"},
	} {
		out, err := quiet(t, func() error { return cmdAgents(append([]string{"install", "--yes"}, args...)) })
		if err != nil || strings.Count(out, "keeps claimtag's hooks from running") != 1 {
			t.Errorf("%v: %v\n%s", args, err, out)
		}
	}
	out, err := quiet(t, func() error { return installAll(installOpts{user: true}, true) })
	if err != nil || strings.Count(out, "keeps claimtag's hooks from running") != 7 {
		t.Errorf("all: %v\n%s", err, out)
	}
	if out, _ := quiet(t, func() error { return cmdAgents([]string{"install", "trae", "--user", "--yes"}) }); strings.Contains(out, "keeps claimtag's hooks") {
		t.Errorf("where nothing is switched off:\n%s", out)
	}
}

// The owner has put the hooks into a file with comments by hand, as claimtag
// told them to. "No hooks" would send them round in a circle.
func TestDoctorOnHooksPutInByHand(t *testing.T) {
	home := atHome(t)
	d := &doctor{home: home, project: t.TempDir()}
	f := setupFiles("gemini-cli", "/opt/claimtag", scope{user: true, dir: home})[0]
	os.MkdirAll(filepath.Dir(f.path), 0o755)
	os.WriteFile(f.path, []byte("{\n  // mine\n"+strings.TrimPrefix(f.part(), "{\n")), 0o600)
	if !d.hooked("gemini-cli") || len(d.checks) != 1 || d.checks[0].Level != "warn" || !strings.Contains(d.checks[0].What, "not plain JSON") {
		t.Errorf("%+v", d.checks)
	}
	os.WriteFile(f.path, []byte("{\n  // mine\n  \"theme\": \"dark\"\n}\n"), 0o600)
	if d.checks = nil; d.hooked("gemini-cli") || len(d.checks) != 0 {
		t.Errorf("without them: %+v", d.checks)
	}
}

// One file that has to be changed by hand hides nothing of what is left to do
// for the others, and the text for it is shown.
func TestWhatIsLeftForTheOwner(t *testing.T) {
	home := atHome(t)
	t.Setenv("PATH", t.TempDir())
	settings := filepath.Join(home, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(settings), 0o755)
	os.MkdirAll(filepath.Join(home, ".codex"), 0o755)
	os.WriteFile(settings, []byte("{\n  // mine\n  \"model\": \"x\"\n}\n"), 0o600)
	out, err := quiet(t, func() error { return installAll(installOpts{user: true}, true) })
	if !errors.Is(err, errNotWritten) || !strings.Contains(out, "Codex: Approve the hooks with /hooks") {
		t.Errorf("%v\n%s", err, out)
	}
	for _, part := range []string{"by hand", `"PreToolUse"`, `"deny"`, hook.NoFileMentions, hook.NoShellReply} {
		if !strings.Contains(out, part) {
			t.Errorf("no %s in\n%s", part, out)
		}
	}
}

// A hook in which somebody starts their own program with claimtag stays, and
// the owner is told: a removal took their part with it.
func TestTheirCommandWithOurs(t *testing.T) {
	_, home := places(t)
	for _, name := range []string{"gemini-cli", "claude-code", "grok-build", "kiro"} {
		files := setupFiles(name, "/opt/claimtag", home)
		os.MkdirAll(filepath.Dir(files[0].path), 0o755)
		theirs := `{"hooks": {"PreToolUse": [{"hooks": [{"command": "./fmt.sh; claimtag hook --agent x"}]}], "Stop": [{"command": "./fmt.sh; claimtag hook --agent x"}]}}`
		if name == "kiro" {
			theirs = `{"version": "v1", "hooks": [{"trigger": "Stop", "action": {"command": "./fmt.sh; claimtag hook --agent x"}}]}`
		}
		os.WriteFile(files[0].path, []byte(theirs), 0o600)
		out, err := quiet(t, func() error { return applyChanges(changesFor(files, home), true) })
		if err != nil || !strings.Contains(out, "starts claimtag together with something else") {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
		if again := changesFor(files, home); len(again) != 0 {
			t.Errorf("%s: a second run would change %v", name, again[0].summary)
		}
		out, err = quiet(t, func() error { return applyChanges(removalsFor(files, home), true) })
		now, _ := os.ReadFile(files[0].path)
		if !errors.Is(err, errNotWritten) || !strings.Contains(out, "it was left alone. Take claimtag out of it by hand") || strings.Count(string(now), "./fmt.sh; claimtag") != strings.Count(theirs, "./fmt.sh") || strings.Contains(string(now), "/opt/") {
			t.Errorf("%s: %v\n%s\nleaves\n%s", name, err, out, now)
		}
	}
}

// A variable can put the settings of a tool into another folder. Hooks in the
// usual one would never run then.
func TestSettingsInAnotherFolder(t *testing.T) {
	project, home := places(t)
	dir := t.TempDir()
	for variable, want := range map[string][2]string{
		"CLAUDE_CONFIG_DIR": {"claude-code", "settings.json"}, "CODEX_HOME": {"codex", "hooks.json"},
		"COPILOT_HOME": {"copilot", "hooks/claimtag.json"}, "GEMINI_CLI_HOME": {"gemini-cli", ".gemini/settings.json"},
		"QWEN_HOME": {"qwen-code", "settings.json"}, "XDG_CONFIG_HOME": {"crush", "crush/crush.json"}, "CRUSH_GLOBAL_CONFIG": {"crush", "crush.json"},
	} {
		was, inProject := setupFiles(want[0], "claimtag", home)[0].path, setupFiles(want[0], "claimtag", project)[0].path
		t.Setenv(variable, dir)
		if got := setupFiles(want[0], "claimtag", home)[0].path; got != filepath.Join(dir, filepath.FromSlash(want[1])) {
			t.Errorf("%s: the hooks go into %s", variable, got)
		}
		if got := setupFiles(want[0], "claimtag", project)[0].path; got != inProject {
			t.Errorf("%s: the hooks of a project go into %s", variable, got)
		}
		t.Setenv(variable, "")
		if got := setupFiles(want[0], "claimtag", home)[0].path; got != was {
			t.Errorf("%s is empty: %s", variable, got)
		}
	}
	// Crush reads its own variable first.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("CRUSH_GLOBAL_CONFIG", dir)
	if got := setupFiles("crush", "claimtag", home)[0].path; got != filepath.Join(dir, "crush.json") {
		t.Errorf("both variables of Crush: %s", got)
	}
}

// "all" finds the tools by their programs and by their folders in the home.
func TestSetUpEveryTool(t *testing.T) {
	home := atHome(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if out, err := quiet(t, func() error { return installAll(installOpts{user: true}, true) }); err != nil || !strings.Contains(out, "No AI tool was found") || len(filesIn(t, home)) != 0 {
		t.Errorf("an empty machine: %v\n%s", err, out)
	}
	name := "codex"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	os.WriteFile(filepath.Join(bin, name), nil, 0o755)
	os.MkdirAll(filepath.Join(home, ".qwen"), 0o755)
	os.MkdirAll(filepath.Join(home, ".config", "crush"), 0o755)
	out, err := quiet(t, func() error { return installAll(installOpts{user: true}, true) })
	if err != nil || !strings.Contains(out, "On this machine: Codex, Crush and Qwen Code.") || !strings.Contains(out, "Codex: Approve the hooks with /hooks") {
		t.Errorf("%v\n%s", err, out)
	}
	var files []string
	for f := range filesIn(t, home) {
		files = append(files, f)
	}
	slices.Sort(files)
	if !reflect.DeepEqual(files, []string{".codex/config.toml", ".codex/hooks.json", ".config/crush/crush.json", ".qwen/settings.json"}) {
		t.Errorf("%v", files)
	}
	if out, _ := quiet(t, func() error { return installAll(installOpts{user: true}, true) }); !strings.Contains(out, "every tool is set up already") {
		t.Errorf("a second run:\n%s", out)
	}
	changes, err := removals("all", installOpts{user: true})
	if err != nil || len(changes) != 4 {
		t.Fatal(changes, err)
	}
	quiet(t, func() error { return applyChanges(changes, true) })
	if left := filesIn(t, home); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	if err := installAll(installOpts{}, true); err == nil {
		t.Error("all without --user")
	}
}

// doctor says when the hooks start a program that is gone.
func TestDoctorOnHooksOfAUser(t *testing.T) {
	home := atHome(t)
	project := t.TempDir()
	at := scope{user: true, dir: home}
	program := filepath.Join(home, "bin", "claimtag")
	for name := range hookSetups {
		d := &doctor{home: home, project: project}
		if d.hooked(name) || len(d.checks) != 0 {
			t.Errorf("%s: nothing is there: %v", name, d.checks)
		}
		quiet(t, func() error { return applyChanges(changesFor(setupFiles(name, program, at), at), true) })
		if !d.hooked(name) || len(d.checks) != 1 || d.checks[0].Level != "fail" {
			t.Errorf("%s: the program is gone: %v", name, d.checks)
		}
		os.MkdirAll(filepath.Dir(program), 0o755)
		os.WriteFile(program, nil, 0o755)
		d.checks = nil
		if !d.hooked(name) || len(d.checks) != 1 || d.checks[0].Level != "ok" {
			t.Errorf("%s: all is there: %v", name, d.checks)
		}
		os.Remove(program)
	}
}

// A setting can switch every hook off, and a project can hold one.
func TestHooksThatAreSwitchedOff(t *testing.T) {
	for _, c := range []struct {
		tool, file, text string
		off              bool
	}{
		{"claude-code", ".claude/settings.json", `{"disableAllHooks": true}`, true},
		{"claude-code", ".claude/settings.local.json", `{"model": "x", "disableAllHooks": true}`, true},
		{"claude-code", ".claude/settings.json", `{"disableAllHooks": false}`, false},
		{"claude-code", ".claude/settings.json", `{"hooks": {"disableAllHooks": true}}`, false},
		{"codex", ".codex/config.toml", "model = \"x\"\n[features]\nhooks = false # for now\n", true},
		{"codex", ".codex/config.toml", "features = { codex_hooks = false }\n", true},
		{"codex", ".codex/config.toml", "[features]\nhooks = true\n[other]\nhooks = false\n", false},
		{"copilot", ".github/hooks/claimtag.json", `{"version": 1, "disableAllHooks": true, "hooks": {}}`, true},
		{"copilot", ".github/copilot/settings.local.json", `{"disableAllHooks": true}`, true},
		{"gemini-cli", ".gemini/settings.json", `{"hooksConfig": {"enabled": false}}`, true},
		{"gemini-cli", ".gemini/settings.json", `{"hooksConfig": {"disabled": ["other", "claimtag"]}}`, true},
		{"gemini-cli", ".gemini/settings.json", `{"hooksConfig": {"enabled": true, "disabled": ["other"]}}`, false},
		{"qwen-code", ".qwen/settings.json", `{"disableAllHooks": true}`, true},
		{"qwen-code", ".qwen/settings.json", `{"hooks": {"disabled": ["claimtag"]}}`, true},
		{"droid", ".factory/hooks.json", `{"hooksDisabled": true}`, true},
		{"droid", ".factory/settings.local.json", `{"hooks": {"hooksDisabled": true}}`, true},
		{"droid", ".factory/settings.json", `{"hooks": {"hooksDisabled": false}}`, false},
		{"goose", ".config/goose/settings.json", `{"disabledPlugins": ["claimtag"]}`, true},
		{"goose", ".config/goose/settings.json", `{"disabledPlugins": []}`, false},
		{"goose", ".config/goose/settings.json", `[1`, false},
		{"codex", ".codex/config.toml", "[plugins.\"claimtag@claimtag\"]\nenabled = false\n", true},
		{"claude-code", ".claude/settings.json", `{"env": {"NODE_ENV": "test", "CLAIMTAG_PERSONAL": "on"}}`, false},
		{"opencode", "opencode.json", `{"plugins": ["-claimtag"]}`, true},
		{"opencode", ".opencode/opencode.jsonc", "{\n  // none of them\n  \"plugins\": [\"-*\", \"@acme/lint\",],\n}", true},
		{"opencode", "opencode.jsonc", `{"plugins": ["-claimtag", "@acme/lint", "claimtag"]}`, false}, // on again
		{"opencode", "opencode.json", `{"plugins": ["-*", "*"]}`, false},
		{"opencode", "opencode.json", `{"plugins": ["*", "-*"]}`, true},
		{"opencode", "opencode.json", `{"plugins": ["-acme.*", {"package": "./x"}], "model": "x"}`, false},
		{"cline", ".cline/data/settings/global-settings.json", `{"disabledPlugins": ["/home/x/.cline/plugins/claimtag.js"]}`, true},
		{"cline", ".cline/data/settings/global-settings.json", `{"disabledPlugins": ["C:\\Users\\x\\.cline\\plugins\\claimtag.js"]}`, true},
		{"cline", ".cline/data/settings/global-settings.json", `{"disabledPlugins": ["/home/x/.cline/plugins/other.js"]}`, false},
	} {
		for _, inProject := range []bool{true, false} {
			d := &doctor{home: t.TempDir(), project: t.TempDir()}
			path := filepath.Join(d.home, filepath.FromSlash(c.file))
			if inProject {
				path = filepath.Join(d.project, filepath.FromSlash(c.file))
			}
			os.MkdirAll(filepath.Dir(path), 0o755)
			os.WriteFile(path, []byte(c.text), 0o600)
			if d.switches(c.tool); (len(d.checks) == 1 && d.checks[0].Level == "warn" && strings.Contains(d.checks[0].What, path)) != c.off || !c.off && len(d.checks) != 0 {
				t.Errorf("%s with %s in %s: %v", c.tool, c.text, path, d.checks)
			}
		}
	}

	// The same setting in the home folder, and in a project.
	for text, want := range map[string][2]string{
		`{"env": {"CLAIMTAG_HIDE_UNKNOWN": "FAKEvalue"}}`:  {"info go by it", "info do not go by it"},
		`{"env": {"PATH": "/FAKEvalue"}}`:                  {"warn PATH", "warn PATH"},
		`{"enabledPlugins": {"claimtag@claimtag": false}}`: {"", "warn plugin off"},
	} {
		d := &doctor{home: t.TempDir(), project: t.TempDir()}
		for _, dir := range []string{d.home, d.project} {
			os.MkdirAll(filepath.Join(dir, ".claude"), 0o755)
			os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(text), 0o600)
		}
		d.switches("claude-code")
		var got [2]string
		for _, c := range d.checks {
			i := 0
			if strings.Contains(c.What, d.project) {
				i = 1
			}
			level, says, _ := strings.Cut(want[i], " ")
			if got[i] = want[i]; c.Level != level || !strings.Contains(c.What, says) || strings.Contains(c.What+c.Fix, "FAKEvalue") {
				t.Errorf("%s: %v", text, c)
			}
		}
		if got != want {
			t.Errorf("%s: %v", text, d.checks)
		}
	}
}

// Droid lets one file of a folder put another out of force. claimtag's hooks
// must not switch off those of somebody else.
func TestDroidFiles(t *testing.T) {
	theirs := func(events ...string) string {
		var b strings.Builder
		for i, e := range events {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, `"%s": [{"hooks": [{"type": "command", "command": "./theirs.sh"}]}]`, e)
		}
		return "{" + b.String() + "}"
	}
	all := "SessionStart UserPromptSubmit PreToolUse PostToolUse"
	for name, c := range map[string]struct {
		files map[string]string
		want  map[string]string // the events with a hook of claimtag, by file
		no    bool              // one file cannot be changed
	}{
		"nothing there":        {nil, map[string]string{"hooks.json": all}, false},
		"other settings":       {map[string]string{"settings.json": `{"model": "x"}`}, map[string]string{"hooks.json": all}, false},
		"hooks in settings":    {map[string]string{"settings.json": `{"hooks": ` + theirs("PreToolUse", "Stop") + `}`}, map[string]string{"settings.json": "PreToolUse", "hooks.json": "SessionStart UserPromptSubmit PostToolUse"}, false},
		"hooks in both":        {map[string]string{"settings.json": `{"hooks": ` + theirs("PreToolUse", "PostToolUse") + `}`, "hooks.json": theirs("PreToolUse")}, map[string]string{"settings.json": "PostToolUse", "hooks.json": "SessionStart UserPromptSubmit PreToolUse"}, false},
		"the older file":       {map[string]string{"hooks/hooks.json": theirs("Stop")}, map[string]string{"hooks/hooks.json": all}, false},
		"both, the newer wins": {map[string]string{"hooks/hooks.json": theirs("Stop"), "hooks.json": theirs("Stop")}, map[string]string{"hooks.json": all}, false},
		"settings with notes":  {map[string]string{"settings.json": "{\n// mine\n\"hooks\": " + theirs("PreToolUse") + "}"}, map[string]string{"hooks.json": "SessionStart UserPromptSubmit PostToolUse"}, true},
	} {
		at := scope{dir: t.TempDir()}
		for file, text := range c.files {
			path := at.in(".factory/" + file)
			os.MkdirAll(filepath.Dir(path), 0o755)
			os.WriteFile(path, []byte(text), 0o600)
		}
		out, err := quiet(t, func() error { return applyChanges(changesFor(setupFiles("droid", "claimtag", at), at), true) })
		if c.no != errors.Is(err, errNotWritten) || !c.no && err != nil {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
		got := map[string]string{}
		for file, text := range filesIn(t, at.in(".factory")) {
			doc, err := readObject([]byte(text))
			if err != nil {
				continue
			}
			if inner, ok := doc.get("hooks").(*object); ok {
				doc = inner
			}
			var with []string
			for _, event := range doc.keys {
				list, _ := doc.get(event).([]any)
				if _, had := renew(list, nil); had {
					with = append(with, event)
				}
			}
			slices.SortFunc(with, func(a, b string) int { return strings.Index(all, a) - strings.Index(all, b) })
			if len(with) > 0 {
				got[file] = strings.Join(with, " ")
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
		if again := changesFor(setupFiles("droid", "claimtag", at), at); len(again) != 0 && !c.no {
			t.Errorf("%s: a second run would change %v", name, again[0].summary)
		}
		// All of it comes out again, also after the files have changed places.
		if _, err := os.Stat(at.in(".factory/hooks.json")); name == "the older file" && err != nil {
			os.WriteFile(at.in(".factory/hooks.json"), []byte("{}"), 0o600)
		}
		quiet(t, func() error { return applyChanges(removalsFor(hookPlaces("droid", at), at), true) })
		for file, text := range filesIn(t, at.in(".factory")) {
			if strings.Contains(text, "claimtag") {
				t.Errorf("%s: %s still says\n%s", name, file, text)
			}
			if want := strings.Count(c.files[file], "theirs.sh"); strings.Count(text, "theirs.sh") != want {
				t.Errorf("%s: %s has lost a hook of somebody else:\n%s", name, file, text)
			}
		}
	}
	home := scope{user: true, dir: t.TempDir()}
	if files := setupFiles("droid", "claimtag", home); len(files) != 1 || filepath.Base(files[0].path) != "settings.local.json" {
		t.Errorf("for a user: %v", files)
	}
}
