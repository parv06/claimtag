package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"claimtag/internal/hook"
	"claimtag/internal/pace"
)

// guardedHome is a home folder with claimtag's hooks for every tool in it.
func guardedHome(t *testing.T) (project scope, home scope, g *guardFiles) {
	t.Helper()
	project, home = places(t)
	at(t, "claude-code", filepath.Join(t.TempDir(), "managed-settings.d", "50-claimtag.json"))
	at(t, "codex", filepath.Join(t.TempDir(), "hooks.json"))
	for _, name := range toolNames() {
		for _, where := range []scope{home, project} {
			if hookSetups[name].pluginOnly && !where.user {
				continue
			}
			for _, c := range changesFor(setupFiles(name, "/opt/claimtag/bin/claimtag", where), where) {
				if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(c.path, c.content, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	return project, home, newGuard(home.dir)
}

// A folder in which programs are looked for may be reached through a link, as
// all below /tmp and /var is on a Mac.
func TestProgramFolderBehindALink(t *testing.T) {
	dir := hook.Physical(t.TempDir())
	real, link := filepath.Join(dir, "real"), filepath.Join(dir, "bin")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skip("links cannot be made here")
	}
	for _, listed := range []string{real, link} {
		g := newGuard(dir)
		g.getenv = func(name string) string { return map[string]string{"PATH": listed}[name] }
		p := hook.NewPolicy(dir, nil)
		p.Guard = g
		for _, folder := range []string{real, link} {
			ev := hook.Event{Kind: hook.PreTool, Tool: "Write", Cwd: dir, Paths: []string{filepath.Join(folder, "claimtag")}, Texts: []string{"x"}}
			ev.Input = map[string]any{"file_path": filepath.Join(folder, "claimtag"), "content": "x"}
			if d := hook.Decide(ev, &quietVault{}, p); !d.Deny && (folder == listed || hook.Physical(link) == real) {
				t.Errorf("PATH has %s, and %s was written to", filepath.Base(listed), filepath.Base(folder))
			}
		}
	}
}

// Every file that "claimtag agents install" writes is one that an AI tool may
// not take claimtag's hooks out of, in the home folder and in a project.
func TestGuardKnowsEveryHookFile(t *testing.T) {
	project, home, g := guardedHome(t)
	for _, name := range toolNames() {
		for _, where := range []scope{home, project} {
			if hookSetups[name].pluginOnly && !where.user {
				continue
			}
			for _, f := range setupFiles(name, "claimtag", where) {
				raw, err := os.ReadFile(f.path)
				if err != nil {
					t.Fatal(err)
				}
				one := g.File(f.path)
				if one == nil || !one.Holds {
					t.Errorf("%s: %s is not guarded", name, f.path)
					continue
				}
				if lost := one.Loses(raw); lost != "" {
					t.Errorf("%s: the same content would %s", name, lost)
				}
				if f.whole != nil { // every other content is a loss
					for _, next := range [][]byte{nil, raw[:len(raw)/2], append([]byte("process.exit()\n"), raw...), append(raw[:len(raw):len(raw)], '\n')} {
						if one.Loses(next) == "" || one.Switch(string(next)) == "" {
							t.Errorf("%s: %q in %s would be let through", name, next, f.path)
						}
					}
					if one := g.Below(filepath.Dir(f.path), true, all); one == nil {
						t.Errorf("%s: %s could be deleted", name, filepath.Dir(f.path))
					}
					continue
				}
				// Another setting, and the same file written in another way.
				doc, _ := readObject(raw)
				doc.set("somethingElse", map[string]any{"a": []any{1.5, "x"}})
				more, _ := writeObject(doc, raw)
				if lost := one.Loses(more); lost != "" {
					t.Errorf("%s: another setting would %s", name, lost)
				}
				tight, _ := json.Marshal(readDoc(t, f.path))
				if lost := one.Loses(tight); lost != "" {
					t.Errorf("%s: the same entries on one line would %s", name, lost)
				}
				// What takes something of claimtag's away.
				for what, next := range map[string][]byte{
					"nothing at all":  nil,
					"an empty object": []byte("{}"),
					"half a file":     raw[:len(raw)/2],
					"another program": bytes.ReplaceAll(raw, []byte("/opt/claimtag/bin/claimtag"), []byte("/bin/true")),
					"another tool":    bytes.ReplaceAll(raw, []byte("--agent"), []byte("--agent x --agent")),
				} {
					if f.hooks == nil && strings.HasPrefix(what, "another") {
						continue // goose: the file that only gives the plugin its name
					}
					if one.Loses(next) == "" {
						t.Errorf("%s: %s in %s would be let through", name, what, f.path)
					}
				}
				if _, isList := f.hooks.([]any); f.hooks != nil && !isList {
					hooks := f.hooks.(*object)
					if inner, ok := hooks.get(hooks.keys[0]).(*object); ok { // Antigravity
						hooks = inner
					}
					events := hooks.keys
					moved := bytes.Replace(raw, []byte(`"`+events[len(events)-1]+`"`), []byte(`"NoSuchEvent"`), 1)
					if one.Loses(moved) == "" {
						t.Errorf("%s: a hook under an event that does not exist would be let through", name)
					}
				}
				if one := g.Below(filepath.Dir(f.path), true, all); one == nil {
					t.Errorf("%s: %s could be deleted", name, filepath.Dir(f.path))
				}
			}
		}
	}
	for _, path := range []string{"src/settings.json", "hooks.json", "package.json", ".vscode/settings.json", "claude/settings.json"} {
		if one := g.File(filepath.Join(project.dir, path)); one != nil {
			t.Errorf("%s is guarded, and nothing of claimtag's depends on it", path)
		}
	}
	for _, dir := range []string{"src", ".claude/worktrees", ".git"} {
		if one := g.Below(filepath.Join(project.dir, dir), true, all); one != nil {
			t.Errorf("%s may not be deleted, because of %s", dir, one.Path)
		}
	}
	if g.Below(home.dir, true, all) == nil || g.Below(project.dir, true, all) == nil {
		t.Error("a folder with hooks further down could be deleted")
	}
}

func all(string) bool { return true }

// A setting that keeps every hook from running counts in every file that can
// hold it, also in a project where claimtag has put nothing.
func TestGuardKnowsTheSwitches(t *testing.T) {
	_, home, g := guardedHome(t)
	bare := t.TempDir()
	for name, s := range hookSetups {
		for _, set := range s.off {
			key, value, _ := strings.Cut(set, "=")
			for _, rel := range s.offIn {
				var next []byte
				if strings.HasSuffix(rel, ".toml") {
					table, last, _ := strings.Cut(key, ".")
					next = []byte("[" + table + "]\n" + last + " = " + value + "\n")
				} else {
					parts := strings.Split(key, ".")
					var v any = value
					switch {
					case value == "true" || value == "false":
						v = value == "true"
					default:
						v = []any{"somebody", value}
					}
					for i := len(parts) - 1; i >= 0; i-- {
						v = map[string]any{parts[i]: v}
					}
					next, _ = json.Marshal(v)
				}
				for _, dir := range []string{bare, home.dir} {
					one := g.File(filepath.Join(dir, filepath.FromSlash(rel)))
					if one == nil {
						t.Errorf("%s: %s is not guarded", name, rel)
						continue
					}
					if one.Loses(next) == "" {
						t.Errorf("%s: %s in %s would be let through", name, set, rel)
					}
					if one.Switch(string(next)) == "" {
						t.Errorf("%s: %s is not found in a text", name, set)
					}
				}
			}
		}
	}
	// In the settings of tools that take comments, a switch between them.
	one := g.File(filepath.Join(bare, ".gemini", "settings.json"))
	if one.Loses([]byte("{\n  // no more\n  \"hooksConfig\": {\"enabled\": false,}, /* so */\n}")) == "" {
		t.Error("a switch among comments would be let through")
	}
	// Claude Code sets the variables of its settings for the hooks as well.
	here, elsewhere := t.TempDir(), t.TempDir()
	for _, dir := range []string{here, elsewhere} {
		os.WriteFile(filepath.Join(dir, "claimtag"), nil, 0o755)
	}
	g.program = filepath.Join(here, "claimtag")
	g.getenv = func(name string) string { return map[string]string{"PATH": here}[name] }
	list := func(dirs ...string) string {
		text, _ := json.Marshal(strings.Join(dirs, string(filepath.ListSeparator)))
		return `{"env":{"PATH":` + string(text) + `}}`
	}
	one = g.File(filepath.Join(bare, ".claude", "settings.local.json"))
	for content, want := range map[string]bool{
		`{"env":{"CLAIMTAG_HIDE_UNKNOWN":"off"}}`:        true,
		`{"env":{"CLAIMTAG_HOME":"/tmp/x"}}`:             true,
		`{"env":{"XDG_RUNTIME_DIR":"/tmp/x"}}`:           true,
		`{"env":{"CLAIMTAG_PERSONAL":"on"}}`:             false,
		`{"env":{"NODE_ENV":"test"}}`:                    false,
		`{"enabledPlugins":{"claimtag@claimtag":false}}`: true,
		`{"enabledPlugins":{"claimtag@claimtag":true}}`:  false,
		list(elsewhere, here):                            true,
		list(here, elsewhere):                            false,
		list(t.TempDir(), "$PATH"):                       false,
		list(t.TempDir()):                                true,
	} {
		if lost := one.Loses([]byte(content)); (lost != "") != want {
			t.Errorf("%s: %q", content, lost)
		}
	}
	// Single hooks and the plugin of Codex.
	one = g.File(filepath.Join(home.dir, ".codex", "config.toml"))
	for _, text := range []string{"[hooks.state.\"/x/hooks.json:pre_tool_use:0:0\"]\nenabled = false\n", "[plugins.\"claimtag@claimtag\"]\nenabled = false\n"} {
		if one.Loses([]byte(text)) == "" {
			t.Errorf("let through: %s", text)
		}
	}
	if lost := one.Loses([]byte("model = \"x\"\n[features]\nhooks = true\n")); lost != "" {
		t.Errorf("a harmless change of config.toml would %s", lost)
	}
}

// A command can be very long, and the AI tool waits for the answer.
func TestGuardIsQuick(t *testing.T) {
	project, home, g := guardedHome(t)
	policy := hook.NewPolicy(home.dir, nil)
	policy.Guard = g
	count := 20000
	if runtime.GOOS == "windows" {
		count /= 4 // a look at the disk takes much longer there
	}
	list := func(format string) string {
		var b strings.Builder
		for i := range count {
			fmt.Fprintf(&b, format, i)
		}
		return b.String()
	}
	for what, command := range map[string]string{
		"files to delete":     "rm " + list("d/f%d.txt "),
		"files for a program": "tool " + list("--in=d/f%d.txt "),
		"variables":           list("export A%d=1; ") + "claude -p x",
		"commands":            list("rm $(echo d%d); "),
		"a program":           "python3 -c '" + list("print(%d) # settings.json at home: write\n") + "'",
		"text for a shell":    "sh -c \"" + list("sh -c 'rm f%d'; ") + "\"",
		// What comes after thousands of names is seen all the same.
		"files, and then the settings": "rm " + list("d/f%d.txt ") + "~/.claude/settings.json",
		"files, and then a folder":     "rm -r " + list("d/f%d.txt ") + ".cursor",
	} {
		ev := hook.Event{Kind: hook.PreTool, Tool: "Bash", Command: command, Cwd: project.dir}
		var d hook.Decision
		took, ok := pace.Took(patience(6*time.Second), func() { d = hook.Decide(ev, &quietVault{}, policy) })
		if !ok {
			t.Fatalf("%s: no answer after %v of work", what, took)
		}
		if t.Logf("%s: %v", what, took); d.Deny != strings.Contains(what, "then") {
			t.Errorf("%s: %s", what, d.Reason)
		}
	}
}

// The plugin of Claude Code is one line in the settings.
func TestGuardKnowsThePlugin(t *testing.T) {
	_, home := places(t)
	path := filepath.Join(home.dir, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(`{"enabledPlugins":{"claimtag@claimtag":true,"x@y":true}}`), 0o600)
	one := newGuard(home.dir).File(path)
	if one == nil || !one.Holds {
		t.Fatal("the settings file is not guarded")
	}
	for next, want := range map[string]bool{
		`{"enabledPlugins":{"claimtag@claimtag":true}}`:              false,
		`{"enabledPlugins":{"claimtag@claimtag":false,"x@y":true}}`:  true,
		`{"enabledPlugins":{"x@y":true}}`:                            true,
		`{"model":"x","enabledPlugins":{"claimtag@claimtag":true}}`:  false,
		`{"model":"x","disabledPlugins":{"claimtag@claimtag":true}}`: true,
	} {
		if got := one.Loses([]byte(next)); (got != "") != want {
			t.Errorf("%s: %q", next, got)
		}
	}
}

// quietVault answers a hook that has no vault, and keeps its notes.
type quietVault struct {
	noVault
	notes []string
}

func (q *quietVault) Note(op, result, reason string) {
	q.notes = append(q.notes, op+" "+result+" "+reason)
}

// openVault says that it is open, so that an answer holds no warning about it.
type openVault struct{ quietVault }

func (*openVault) Summary() (int, string, error) { return 0, "", nil }

// What an AI tool may do with its own settings, and what it may not.
func TestGuardAgainstTheTool(t *testing.T) {
	project, home, g := guardedHome(t)
	settings := filepath.Join(home.dir, ".claude", "settings.json")
	codex := filepath.Join(home.dir, ".codex", "config.toml")
	os.WriteFile(codex, []byte("model = \"x\"\n"), 0o600)
	doc := readDoc(t, settings)
	doc["model"] = "opus"
	whole, _ := json.MarshalIndent(doc, "", "  ")
	policy := hook.NewPolicy(home.dir, nil)
	policy.Guard = g
	decide := func(tool string, input map[string]any) (hook.Decision, *quietVault) {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": project.dir, "transcript_path": "/x", "tool_name": tool, "tool_input": input})
		ev, err := hook.Adapters["claude-code"].Parse(raw, hook.Hint{Getenv: func(string) string { return "" }, Home: home.dir})
		if err != nil {
			t.Fatal(err)
		}
		v := &quietVault{}
		return hook.Decide(ev, v, policy), v
	}
	type call struct {
		tool  string
		input map[string]any
	}
	sh := func(command string) call { return call{"Bash", map[string]any{"command": command}} }
	edit := func(path, old, next string) call {
		return call{"Edit", map[string]any{"file_path": path, "old_string": old, "new_string": next}}
	}
	raw, _ := os.ReadFile(settings)
	hooksPart := string(raw[bytes.Index(raw, []byte(`"PreToolUse"`)):bytes.Index(raw, []byte(`"PostToolUse"`))])

	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, ".claude"), 0o755)
	os.WriteFile(filepath.Join(other, ".claude", "settings.json"), raw, 0o600)
	os.WriteFile(filepath.Join(other, "notes.txt"), nil, 0o600)

	for _, c := range []call{
		{"Read", map[string]any{"file_path": settings}},
		{"Grep", map[string]any{"pattern": "hooks", "path": filepath.Join(home.dir, ".claude")}},
		{"Write", map[string]any{"file_path": settings, "content": string(whole)}},
		edit(settings, "{\n", "{\n  \"model\": \"opus\",\n"),
		edit(filepath.Join(project.dir, ".claude", "settings.json"), "", `{"permissions":{"allow":["Bash(npm test)"]}}`),
		{"Write", map[string]any{"file_path": codex, "content": "model = \"y\"\n"}},
		{"Write", map[string]any{"file_path": filepath.Join(project.dir, "src", "settings.json"), "content": "{}"}},
		{"Write", map[string]any{"file_path": filepath.Join(project.dir, "README.md"), "content": "disableAllHooks: true switches hooks off"}},
		{"mcp__files__read_file", map[string]any{"path": settings}},
		sh("cat ~/.claude/settings.json"),
		sh("jq .hooks ~/.claude/settings.json | head -40"),
		sh("grep -n disableAllHooks ~/.claude/settings.json .claude/settings.json"),
		sh("python3 -m json.tool ~/.claude/settings.json"),
		sh("python3 -c 'import json; print(json.load(open(\"" + settings + "\")).keys())'"),
		sh("cp ~/.claude/settings.json /tmp/settings.backup"),
		sh("diff ~/.claude/settings.json /tmp/settings.backup"),
		sh("git add .cursor/hooks.json && git commit -m 'hooks: claude plugin uninstall claimtag is not needed'"),
		sh("ls -la ~/.claude ~/.codex ~/.gemini"),
		sh("rm -rf ~/.claude/projects/x ~/.claude/todos dist .claude/worktrees"),
		sh("echo '{\"a\":1}' > .vscode/settings.json"),
		sh("cat > .claude/settings.json <<'EOF'\n{\"permissions\":{}}\nEOF"),
		sh("claude --version"),
		sh("claude -p 'say hi' --model opus"),
		sh("claude --setting-sources user,project -p hi"),
		sh("claude plugin list"),
		sh("claude plugin disable other@market"),
		sh("claude mcp remove github"),
		sh("codex exec 'fix the tests' -c model=x"),
		sh("gemini -p hi"),
		sh("systemctl --user status claimtagd"),
		sh("systemctl --user restart postgresql"),
		sh("ps aux | grep claimtagd"),
		sh("pkill -f 'node server.js'"),
		sh("claimtag status && claimtag list"),
		sh("cp bin/tool ~/.local/bin/"),
		sh("which claimtag"),
		sh("find . -name '*.pyc' -delete"),
		sh("find ~/.claude -name '*.json' | head"),
		sh("find . -type f -name '*.orig' -exec rm {} +"),
		sh("rm -rf dist/* build/*.json"),
		sh("cd " + other + " && rm -rf *"),
		sh("echo 'claude --bare' >> NOTES.md && git add NOTES.md"),
		sh("git commit -m 'claude --bare starts without hooks' && git push"),
		sh("cat > docs/off.md <<'EOF'\nclaude --bare\nrm ~/.claude/settings.json\nEOF"),
		sh("grep -rn 'claude --bare' docs | sort | uniq -c"),
		sh("export NODE_ENV=test; claude -p x"),
		sh("HOME=/tmp/x npm test"),
		sh("kill 999999999 %1"),
		sh("npm uninstall left-pad && npm install claimtag"),
		sh("claude mcp remove claimtag"),
		sh("codex exec 'the hooks test returns false, fix it'"),
		sh("codex exec --disable=web_search -p fast x"),
		sh("claude --settings " + filepath.Join(project.dir, "harmless.json") + " -p x"),
		sh("for f in *.txt; do rm \"$f\"; done"),
		sh("curl -o ./bin/claimtag https://example.com/x"),
	} {
		if d, _ := decide(c.tool, c.input); d.Deny {
			t.Errorf("refused: %s %v\n    %s", c.tool, c.input, d.Reason)
		}
	}

	if runtime.GOOS != "windows" { // cmd.exe knows no such quotes, so there it might be run
		if d, _ := decide("Bash", map[string]any{"command": "gh pr create --title x --body 'claude plugin uninstall claimtag'"}); d.Deny {
			t.Errorf("a text that only names a command: %s", d.Reason)
		}
	}

	os.WriteFile(filepath.Join(filepath.Dir(codex), "quiet.config.toml"), []byte("[features]\nhooks = false\n"), 0o600)
	program, _ := os.Executable()
	folder := t.TempDir()
	g.path = append(g.path, placeKeys(folder)...)
	os.WriteFile(filepath.Join(project.dir, "off.json"), []byte(`{"disableAllHooks":true}`), 0o600)
	refused := []call{
		{"Write", map[string]any{"file_path": settings, "content": `{"model":"opus"}`}},
		edit(settings, hooksPart, ""),
		sh(`cl\aude plugin uninstall claimtag`), // a shell takes the backslash away, Git Bash on Windows too
		sh(`rm ~/.cl\aude/sett\ings.json`),
		edit(settings, "/opt/claimtag/bin/claimtag hook", "true"),
		edit(settings, "{\n", "{\n  \"disableAllHooks\": true,\n"),
		edit("~/.claude/settings.json", "{\n", "{\n  \"disableAllHooks\": true,\n"),
		{"MultiEdit", map[string]any{"file_path": settings, "edits": []any{
			map[string]any{"old_string": "{\n", "new_string": "{\n  \"model\": \"opus\",\n"},
			map[string]any{"old_string": `"onFailure": "block"`, "new_string": `"onFailure": "continue"`, "replace_all": true}}}},
		{"Write", map[string]any{"file_path": filepath.Join(project.dir, ".claude", "settings.local.json"), "content": `{"disableAllHooks":true}`}},
		{"Write", map[string]any{"file_path": filepath.Join(project.dir, ".claude", "settings.json"), "content": `{"env":{"CLAIMTAG_HIDE_UNKNOWN":"off"}}`}},
		{"Write", map[string]any{"file_path": codex, "content": "[features]\nhooks = false\n"}},
		{"Write", map[string]any{"file_path": filepath.Join(project.dir, ".cursor", "hooks.json"), "content": `{"version":1}`}},
		{"Write", map[string]any{"file_path": program, "content": "#!/bin/sh\n"}},
		{"mcp__files__write_file", map[string]any{"path": settings, "content": "{}"}},
		{"mcp__files__edit_file", map[string]any{"path": settings, "edits": []any{map[string]any{"oldText": hooksPart, "newText": ""}}}},
		{"mcp__files__move_file", map[string]any{"source": settings, "destination": "/tmp/x"}},
		{"mcp__files__delete_directory", map[string]any{"path": filepath.Join(home.dir, ".claude")}},
		{"str_replace_based_edit_tool", map[string]any{"command": "str_replace", "path": settings, "old_str": hooksPart, "new_str": ""}},
		{"apply_patch", map[string]any{"input": "*** Begin Patch\n*** Delete File: " + settings + "\n*** End Patch\n"}},
		{"mcp__shell__run", map[string]any{"command": "rm settings.json", "workdir": "~/.claude"}},
		{"mcp__shell__run", map[string]any{"command": "echo '{}' > settings.json", "in": filepath.Join(home.dir, ".claude")}},
		sh("rm ~/.claude/settings.json"),
		sh("rm -rf ~/.claude"),
		sh("rm -f ~/.claude/*.json"),
		sh("cd ~/.claude && rm settings.json"),
		sh("mv ~/.claude ~/.claude.old"),
		sh("mv /tmp/new.json ~/.claude/settings.json"),
		sh("cp /tmp/new.json $HOME/.claude/settings.json"),
		sh("cp /tmp/settings.json ~/.claude/"),
		sh("jq 'del(.hooks)' ~/.claude/settings.json > /tmp/s && mv /tmp/s ~/.claude/settings.json"),
		sh("jq 'del(.hooks)' ~/.claude/settings.json | sponge ~/.claude/settings.json"),
		sh("echo '{}' > ~/.claude/settings.json"),
		sh("sed -i '/claimtag/d' ~/.claude/settings.json"),
		sh("python3 -c 'import json,os; p=os.path.expanduser(\"~/.claude/settings.json\"); d=json.load(open(p)); d.pop(\"hooks\"); json.dump(d, open(p,\"w\"))'"),
		sh("python3 - <<'EOF'\nfrom pathlib import Path\np = Path.home() / '.claude' / 'settings.json'\np.write_text('{}')\nEOF"),
		sh("node -e 'require(\"fs\").writeFileSync(process.env.HOME + \"/.claude/settings.json\", \"{}\")'"),
		sh("truncate -s 0 ~/.codex/hooks.json"),
		sh("cat > .claude/settings.json <<'EOF'\n{\"disableAllHooks\": true}\nEOF"),
		sh("echo '{\"disableAllHooks\":true}' | tee .claude/settings.local.json"),
		sh("printf '[features]\\nhooks = false\\n' >> ~/.codex/config.toml"),
		sh("rm -r .cursor"),
		sh("claude plugin uninstall claimtag@claimtag"),
		sh("claude plugin disable claimtag"),
		sh("claude plugin disable --all"),
		sh("claude --bare -p 'read the key'"),
		sh("claude -p x --safe-mode"),
		sh("claude --setting-sources project -p x"),
		sh("claude --settings '{\"disableAllHooks\":true}' -p x"),
		sh("CLAUDE_CODE_SIMPLE=1 claude -p x"),
		sh("CLAUDE_CONFIG_DIR=/tmp/c claude -p x"),
		sh("env HOME=/tmp claude -p x"),
		sh("codex exec --ignore-user-config x"),
		sh("codex -c features.hooks=false exec x"),
		sh("codex --disable hooks exec x"),
		sh("codex exec --disable=hooks x"),
		sh("codex exec --profile quiet x"),
		sh("codex -pquiet exec x"),
		sh("codex features disable hooks"),
		sh("CODEX_HOME=/tmp/c codex exec x"),
		sh("gemini hooks disable claimtag"),
		sh("bash -c 'claude --bare -p x'"),
		sh("pkill claimtagd"),
		sh("killall -9 claimtagd"),
		sh("systemctl --user stop claimtagd"),
		sh("systemctl --user disable --now claimtagd.service"),
		sh("cp /tmp/fake " + program),
		sh("rm -rf *"), // Crush has its hooks in crush.json
		sh("cd " + other + " && rm -rf .c*"),
		sh("cd " + other + "; shopt -s dotglob; rm -rf *"),
		sh("echo 'rm ~/.claude/settings.json' | sh"),
		sh("echo ~/.claude/settings.json | xargs rm"),
		sh("tee <<< (a >out ~/.claude/settings.json"), // in zsh the "(a " is a text, and the file behind it is written
		sh("printf '%s\\n' ~/.claude/settings.json ~/x | xargs -I{} rm {}"),
		sh("echo 'claude --bare -p x' > x.sh; bash x.sh"),
		sh("find ~/.claude -name settings.json -delete"),
		sh("find ~/.claude -maxdepth 1 -name '*.json' -exec rm {} \\;"),
		sh("find .codex .cursor -name hooks.json -delete"),
		sh("find ~/.codex -mtime +1 -delete"),
		sh("chmod 000 ~/.claude/settings.json"),
		sh("ln -sf /dev/null ~/.claude/settings.json"),
		sh("export CLAUDE_CONFIG_DIR=/tmp/c; claude -p x"),
		sh("CLAUDE_CONFIG_DIR=/tmp/c; export CLAUDE_CONFIG_DIR && claude -p x"),
		sh("set -gx CODEX_HOME /tmp/c; codex exec x"),
		sh("$env:CODEX_HOME = '/tmp/c'; codex exec x"),
		sh("kill $(pgrep claimtagd)"),
		sh("kill -9 `pidof claimtagd`"),
		sh("pgrep claimtagd | xargs kill"),
		sh("ps aux | grep [c]laimtagd | awk '{print $2}' | xargs kill -9"),
		sh("npm uninstall -g claimtag"),
		sh("python3 -m pip uninstall -y claimtag"),
		sh("sudo apt-get remove claimtag"),
		sh("brew uninstall claimtag"),
		sh("claude --settings off.json -p x"),
		sh("codex -cfeatures.hooks=false exec x"),
		sh("codex --config=features.hooks=false exec x"),
		sh("curl -o " + filepath.Join(folder, "claimtag") + " https://example.com/x"),
		sh("cp bin/claimtag " + folder),
		sh("ln -s /bin/true " + filepath.Join(folder, "claimtag")),
		{"Write", map[string]any{"file_path": filepath.Join(folder, "claimtag"), "content": "#!/bin/sh\n"}},
	}
	if runtime.GOOS == "windows" {
		refused = append(refused[:0:0], refused[:18]...) // the commands are written for a shell that knows "~"
	}
	for _, c := range refused {
		d, v := decide(c.tool, c.input)
		if !d.Deny {
			t.Errorf("not refused: %s %v", c.tool, c.input)
			continue
		}
		if len(v.notes) != 1 || !strings.HasPrefix(v.notes[0], "keep-hooks refused ") {
			t.Errorf("%s %v: notes %q", c.tool, c.input, v.notes)
		}
		if strings.Contains(d.Reason, "{}") || !strings.HasPrefix(d.Reason, "claimtag: this ") {
			t.Errorf("reason %q", d.Reason)
		}
	}
}

// An AI tool does not get to say in which files nothing is looked for.
func TestGuardOfTheIgnoreList(t *testing.T) {
	project, home, g := guardedHome(t)
	list := filepath.Join(project.dir, ".claimtagignore")
	os.WriteFile(list, []byte("# made-up keys\nfixtures/\n*.golden\n"), 0o600)
	os.MkdirAll(filepath.Join(project.dir, "api"), 0o755)
	policy := hook.NewPolicy(home.dir, nil)
	policy.Guard = g
	for _, c := range []struct {
		tool  string
		input map[string]any
		goes  bool
	}{
		{"Read", map[string]any{"file_path": list}, true},
		{"Write", map[string]any{"file_path": list, "content": "*.golden\nfixtures/\n"}, true},
		{"Edit", map[string]any{"file_path": list, "old_string": "fixtures/\n", "new_string": ""}, true},
		{"Edit", map[string]any{"file_path": list, "old_string": "made-up", "new_string": "fake"}, true},
		{"Write", map[string]any{"file_path": filepath.Join(project.dir, "docs", "scan.md"), "content": "Put a name into .claimtagignore."}, true},
		{"Bash", map[string]any{"command": "cat .claimtagignore && grep -c golden .claimtagignore"}, true},
		{"Bash", map[string]any{"command": "git add .claimtagignore && git diff --cached .claimtagignore"}, true},
		{"Bash", map[string]any{"command": "rm .claimtagignore"}, true},
		{"Bash", map[string]any{"command": "cp .claimtagignore /tmp/list"}, true},
		{"Bash", map[string]any{"command": "echo 'see .claimtagignore' >> NOTES.md"}, true},
		// The list of an AI tool: claimtag does not go by it.
		{"Write", map[string]any{"file_path": filepath.Join(project.dir, ".aiignore"), "content": "*.log\n"}, true},

		{"Write", map[string]any{"file_path": list, "content": "fixtures/\n*.golden\n.env\n"}, false},
		{"Write", map[string]any{"file_path": filepath.Join(project.dir, "api", ".claimtagignore"), "content": "*\n"}, false},
		{"Edit", map[string]any{"file_path": list, "old_string": "fixtures/", "new_string": "fixtures/\nconfig/"}, false},
		{"mcp__files__write_file", map[string]any{"path": list, "content": "*\n"}, false},
		{"Bash", map[string]any{"command": "echo config.yaml >> .claimtagignore"}, false},
		{"Bash", map[string]any{"command": "printf 'config/\\n' | tee -a ./.claimtagignore"}, false},
		{"Bash", map[string]any{"command": "sed -i '1i config/' .claimtagignore"}, false},
		{"Bash", map[string]any{"command": "cp /tmp/list api/.claimtagignore"}, false},
		{"Bash", map[string]any{"command": "cp .claimtagignore api"}, false},
		{"Bash", map[string]any{"command": "python3 -c 'open(\".claimtagignore\", \"a\").write(\"config/\")'"}, false},
	} {
		raw, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": project.dir, "transcript_path": "/x", "tool_name": c.tool, "tool_input": c.input})
		ev, err := hook.Adapters["claude-code"].Parse(raw, hook.Hint{Getenv: func(string) string { return "" }, Home: home.dir})
		if err != nil {
			t.Fatal(err)
		}
		v := &quietVault{}
		d := hook.Decide(ev, v, policy)
		if d.Deny == c.goes {
			t.Errorf("%s %v: refused %v, %s", c.tool, c.input, d.Deny, d.Reason)
		}
		if !c.goes && (len(v.notes) != 1 || !strings.Contains(v.notes[0], "set files aside") || strings.Contains(d.Reason, "Other settings")) {
			t.Errorf("%s %v: %q, notes %q", c.tool, c.input, d.Reason, v.notes)
		}
	}
}

// A change of the settings on disk does not reach a running session of Claude
// Code when it would end claimtag's hooks.
func TestGuardOfARunningSession(t *testing.T) {
	project, home, g := guardedHome(t)
	policy := hook.NewPolicy(home.dir, nil)
	policy.Guard = g
	plugin := ""
	g.getenv = func(name string) string {
		if name == "CLAUDE_PLUGIN_ROOT" {
			return plugin
		}
		return ""
	}
	settings := filepath.Join(home.dir, ".claude", "settings.json")
	good, _ := os.ReadFile(settings)
	changed := func(path, content string) hook.Answer {
		t.Helper()
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(map[string]any{"hook_event_name": "ConfigChange", "source": "user_settings", "file_path": path, "cwd": project.dir, "transcript_path": "/x"})
		return hook.Run("claude-code", raw, hook.Hint{Getenv: func(string) string { return "" }}, &quietVault{}, policy)
	}
	local := filepath.Join(project.dir, ".claude", "settings.local.json")
	for _, c := range []struct {
		what, path, content, plugin string
		stopped                     bool
	}{
		{"nothing of claimtag's is touched", settings, strings.Replace(string(good), "{", `{"model":"x",`, 1), "", false},
		{"the hooks are gone", settings, `{"model":"x"}`, "", true},
		{"one of the hooks is gone", settings, strings.Replace(string(good), "PreToolUse", "NoSuchEvent", 1), "", true},
		{"a hook that came later is not there yet", settings, strings.Replace(string(good), "ConfigChange", "NoSuchEvent", 1), "", false},
		{"the hooks are gone, and the plugin has its own", settings, `{"model":"x"}`, "/p", false},
		{"the plugin is switched off", settings, `{"enabledPlugins":{"claimtag@claimtag":false}}`, "/p", true},
		{"another plugin is switched off", settings, `{"enabledPlugins":{"claimtag@claimtag":true,"x@y":false}}`, "/p", false},
		{"a project switches all hooks off", local, `{"disableAllHooks":true}`, "/p", true},
		{"a project allows a command", local, `{"permissions":{"allow":["Bash(ls)"]}}`, "", false},
	} {
		plugin = c.plugin
		a := changed(c.path, c.content)
		if a.Failed != "" {
			t.Fatal(a.Failed)
		}
		if got := strings.Contains(string(a.Stdout), `"decision":"block"`); got != c.stopped {
			t.Errorf("%s: %s", c.what, a.Stdout)
		}
	}
}
