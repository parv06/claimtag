//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"claimtag/internal/identity"
)

// Setup files in a project for every tool that has them, the ignore files, and a refusal by exit status.
func TestMoreToolsSetupAndIgnoreSync(t *testing.T) {
	w := start(t)
	w.setup()
	project := w.path("proj")
	os.MkdirAll(filepath.Join(project, ".cursor"), 0o755)
	os.WriteFile(filepath.Join(project, ".cursor", "hooks.json"), []byte(`{"version":1,"hooks":{"afterFileEdit":[{"command":"./fmt.sh"}]}}`), 0o644)
	os.WriteFile(filepath.Join(project, ".geminiignore"), []byte("node_modules/\n"), 0o644)

	files := map[string]string{
		"copilot":     ".github/hooks/claimtag.json",
		"grok-build":  ".cursor/hooks.json",
		"gemini-cli":  ".gemini/settings.json",
		"windsurf":    ".devin/hooks.v1.json",
		"kiro":        ".kiro/hooks/claimtag.json",
		"antigravity": ".agents/hooks.json",
		"qwen-code":   ".qwen/settings.json",
		"droid":       ".factory/hooks.json",
		"goose":       ".agents/plugins/claimtag/hooks/hooks.json",
		"crush":       "crush.json",
		"auggie":      ".augment/settings.json",
		"trae":        ".trae/hooks.json",
	}
	for tool, rel := range files {
		target := filepath.Join(project, rel)
		before, _ := os.ReadFile(target)
		res := w.ok("", "", "agents", "install", tool, "--project", project)
		if !strings.Contains(res.stdout, target) || !strings.Contains(res.stdout, "Nothing was written") {
			t.Errorf("%s: the change was not shown first: %s", tool, res.stdout)
		}
		if now, _ := os.ReadFile(target); string(now) != string(before) {
			t.Errorf("%s: the file changed without --yes", tool)
		}
		w.ok("", "", "agents", "install", tool, "--project", project, "--yes")
		raw, err := os.ReadFile(target)
		var doc map[string]any
		if err != nil || json.Unmarshal(raw, &doc) != nil || !strings.Contains(string(raw), "claimtag hook --agent "+tool) {
			t.Errorf("%s: %s is not a JSON file that calls the hook", tool, rel)
		}
		if res := w.ok("", "", "agents", "install", tool, "--project", project, "--yes"); !strings.Contains(res.stdout, "Nothing to write") {
			t.Errorf("%s: a second run wrote again", tool)
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(project, ".cursor", "hooks.json")); !strings.Contains(string(raw), "./fmt.sh") {
		t.Error("the user's own hook in .cursor/hooks.json was lost")
	}

	// Ignore files: shown first, then written; other lines are kept; a registered path in the project is listed.
	w.ok("", "", "protect", filepath.Join(project, "deploy-keys"))
	if res := w.ok("", "", "ignore", "sync", "--project", project); !strings.Contains(res.stdout, "Nothing was written") {
		t.Errorf("ignore sync wrote without --yes: %s", res.stdout)
	}
	w.ok("", "", "ignore", "sync", "--project", project, "--yes")
	for _, name := range []string{".geminiignore", ".kiroignore", ".cursorignore", ".codeiumignore", ".aiignore", ".aiexclude", ".qwenignore",
		".rooignore", ".clineignore", ".crushignore", ".aiderignore", ".devinignore", ".augmentignore"} {
		raw, _ := os.ReadFile(filepath.Join(project, name))
		if !strings.Contains(string(raw), "*.pem") || !strings.Contains(string(raw), "/deploy-keys/") {
			t.Errorf("%s does not hold the claimtag block: %q", name, raw)
		}
		if strings.Contains(string(raw), "\n.env\n") {
			t.Errorf("%s lists .env, which holds masks and must stay readable", name)
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(project, ".geminiignore")); !strings.HasPrefix(string(raw), "node_modules/\n") || strings.Count(string(raw), "# >>> claimtag") != 1 {
		t.Errorf(".geminiignore: the user's lines were not kept: %q", raw)
	}
	// The same project named through a link (a second disk, /tmp on macOS):
	// the protected folder inside it is still listed.
	link := filepath.Join(w.home, "link-to-project")
	if err := os.Symlink(project, link); err == nil {
		os.Remove(filepath.Join(project, ".aiignore"))
		w.ok("", "", "ignore", "sync", "--project", link, "--yes")
		if raw, _ := os.ReadFile(filepath.Join(project, ".aiignore")); !strings.Contains(string(raw), "/deploy-keys/") {
			t.Errorf("through a link to the project, .aiignore does not list the protected folder: %q", raw)
		}
	}
	if res := w.ok("", "", "ignore", "sync", "--project", project, "--yes"); !strings.Contains(res.stdout, "Nothing to write") {
		t.Error("a second ignore sync wrote again")
	}

	// Kiro reads a refusal from the exit status and the reason from standard error.
	res := w.run(`{"hook_event_name":"PreToolUse","cwd":"`+project+`","tool_name":"shell","tool_input":{"command":"cat deploy-keys/prod.pem"}}`, "", "hook", "--agent", "kiro")
	if res.code != 2 || !strings.Contains(res.stderr, "protected list") || res.stdout != "" {
		t.Errorf("kiro refusal: exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
	}
	// Copilot gets the event's name on the command line.
	res = w.ok(`{"cwd":"`+project+`","toolName":"bash","toolArgs":{"command":"env"},"toolResult":{"resultType":"success","textResultForLlm":"K=`+fx.Secrets[0].Value+`"}}`, "", "hook", "--agent", "copilot", "--event", "postToolUse")
	if !strings.Contains(res.stdout, `"textResultForLlm":"K=ctag_`) {
		t.Errorf("copilot output replacement: %q", res.stdout)
	}
	w.assertClean()
}

// toolFolders are what the tools leave in the home folder, by which
// "agents install all" knows them.
var toolFolders = map[string]string{
	"claude-code": ".claude", "codex": ".codex", "copilot": ".copilot", "grok-build": ".cursor", "gemini-cli": ".gemini",
	"windsurf": ".codeium/windsurf", "kiro": ".kiro", "antigravity": ".gemini/config", "qwen-code": ".qwen", "droid": ".factory",
	"goose": ".config/goose", "crush": ".config/crush", "auggie": ".augment", "trae": ".trae",
}

// hooksIn finds the hooks of claimtag for one tool and one event in a settings
// file, however deep they lie, as programs with their arguments.
func hooksIn(v any, agent, event string, here bool) (found [][]string) {
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			found = append(found, hooksIn(item, agent, event, here)...)
		}
	case map[string]any:
		here = here || t["trigger"] == event
		program, _ := t["command"].(string)
		if program == "" {
			program, _ = t["exec"].(string)
		}
		args, _ := t["args"].([]any)
		argv := []string{program}
		for _, a := range args {
			argv = append(argv, a.(string))
		}
		if line := strings.Join(argv, " "); here && strings.Contains(line, "hook --agent "+agent+" ") {
			if args == nil {
				argv = []string{"sh", "-c", line}
			}
			return [][]string{argv}
		}
		for key, item := range t {
			found = append(found, hooksIn(item, agent, event, here || key == event)...)
		}
	}
	return found
}

// The hooks in the owner's own settings, for every tool: they are written with
// one command, they are started the way the tool starts them, they refuse what
// is protected, and they stop the action when the program is gone.
func TestHooksForAllProjects(t *testing.T) {
	w := start(t)
	w.setup()
	project := w.path("proj")
	os.MkdirAll(filepath.Join(project, "deploy-keys"), 0o755)
	w.ok("", "", "protect", filepath.Join(project, "deploy-keys"))
	for _, dir := range toolFolders {
		os.MkdirAll(filepath.Join(w.home, filepath.FromSlash(dir)), 0o755)
	}
	os.WriteFile(filepath.Join(w.home, ".gemini", "settings.json"), []byte("{\n    \"theme\": \"dark\"\n}\n"), 0o600)

	// A copy of the program, because it is taken away further down.
	program := filepath.Join(t.TempDir(), "claimtag")
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	raw, err := os.ReadFile(filepath.Join(binDir, filepath.Base(program)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	install := func(more ...string) string {
		res := w.runCmd(exec.Command(program, append([]string{"agents", "install", "all", "--user"}, more...)...), "", "", true)
		if res.code != 0 {
			t.Fatalf("install %v: exit %d, %s", more, res.code, res.stderr)
		}
		return res.stdout
	}
	if out := install(); !strings.Contains(out, "Nothing was written") || !strings.Contains(out, "On this machine: ") {
		t.Fatalf("the changes were not shown first:\n%s", out)
	}
	install("--yes")
	if out := install("--yes"); !strings.Contains(out, "every tool is set up already") {
		t.Errorf("a second run wrote again:\n%s", out)
	}
	if raw, _ := os.ReadFile(filepath.Join(w.home, ".gemini", "settings.json")); !strings.HasPrefix(string(raw), "{\n    \"theme\": \"dark\",\n    \"hooks\"") {
		t.Errorf("the settings of Gemini CLI: %s", raw)
	}

	// Every settings file below the home folder.
	var docs []any
	filepath.WalkDir(w.home, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".json") {
			raw, _ := os.ReadFile(path)
			var doc any
			if json.Unmarshal(raw, &doc) == nil && strings.Contains(string(raw), "--agent") {
				docs = append(docs, doc)
			}
		}
		return nil
	})
	if len(docs) != len(toolFolders) {
		t.Errorf("%d files with hooks for %d tools", len(docs), len(toolFolders))
	}
	before := map[string]string{"gemini-cli": "BeforeTool", "copilot": "preToolUse", "grok-build": "preToolUse"}
	run := func(argv []string, event string) result {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env, cmd.Dir = w.env(), project
		return w.runCmd(cmd, event, "", true)
	}
	for agent := range toolFolders {
		event := before[agent]
		if event == "" {
			event = "PreToolUse"
		}
		found := hooksIn(docs, agent, event, false)
		if len(found) != 1 {
			t.Errorf("%s: %d hooks for %s", agent, len(found), event)
			continue
		}
		argv := found[0]
		if runtime.GOOS == "windows" && argv[0] == "sh" {
			continue // the line is for a shell that this test does not start
		}
		call := func(command string) string {
			raw, _ := json.Marshal(map[string]any{"hook_event_name": event, "cwd": project, "tool_name": "shell", "tool_input": map[string]any{"command": command},
				"toolName": "bash", "toolArgs": map[string]any{"command": command}})
			return string(raw)
		}
		// What a refusal looks like is tested for each tool in internal/hook.
		if res := run(argv, call("cat deploy-keys/prod.pem")); !strings.Contains(res.stdout+res.stderr, "protected list") || res.code != 0 && res.code != 2 {
			t.Errorf("%s: a protected file: exit %d, %q, %q", agent, res.code, res.stdout, res.stderr)
		}
		if res := run(argv, call("ls")); res.code != 0 || strings.Contains(res.stdout, "deny") || strings.Contains(res.stdout, "block") {
			t.Errorf("%s: a harmless call: exit %d, %q, %q", agent, res.code, res.stdout, res.stderr)
		}
		// Something that is no event at all.
		if res := run(argv, "not JSON"); res.code == 0 && !strings.Contains(res.stdout, `"deny"`) {
			t.Errorf("%s: an event that cannot be read went on: %q %q", agent, res.stdout, res.stderr)
		}
		if runtime.GOOS != "windows" {
			os.Rename(program, program+".away")
			var res result
			if argv[0] == "sh" {
				res = run(argv, call("ls"))
			}
			os.Rename(program+".away", program)
			if argv[0] == "sh" && res.code == 0 && !strings.Contains(res.stdout, `"deny"`) {
				t.Errorf("%s: with the program gone the call went on: %q %q", agent, res.stdout, res.stderr)
			}
		}
	}

	// The log says what could not be read. Without --strict it goes on.
	stopped, went := 0, 0
	if res := w.run("not JSON", "", "hook", "--agent", "codex"); res.code != 0 || res.stdout+res.stderr != "" {
		t.Errorf("without --strict: exit %d, %q %q", res.code, res.stdout, res.stderr)
	}
	for _, e := range w.auditLog() {
		if e.Op == "hook:check-event" && e.Result == "error" {
			if strings.Contains(e.Reason, "it was stopped") {
				stopped++
			} else if strings.Contains(e.Reason, "it went on") {
				went++
			}
		}
	}
	if went != 1 || stopped < 5 {
		t.Errorf("the log shows %d events that were stopped and %d that went on", stopped, went)
	}

	// An AI tool does not get to take the hooks out. The owner does.
	if tool := fakeTool(t, "claude"); runtime.GOOS == "linux" {
		if res := w.viaTool(tool, "", "agents", "remove", "all", "--user", "--yes"); res.code == 0 || !strings.Contains(res.stderr, "Claude Code") {
			t.Errorf("remove from the tool: exit %d, %s", res.code, res.stderr)
		}
	}
	if by := identity.AITool(identity.Self()); by == "" {
		w.ok("", "", "agents", "remove", "all", "--user", "--yes")
		for agent := range toolFolders {
			if res := w.ok("", "", "agents", "remove", agent, "--user", "--yes"); !strings.Contains(res.stdout, "Nothing to take out") {
				t.Errorf("%s: %s", agent, res.stdout)
			}
		}
		if raw, _ := os.ReadFile(filepath.Join(w.home, ".gemini", "settings.json")); string(raw) != "{\n    \"theme\": \"dark\"\n}\n" {
			t.Errorf("the settings of Gemini CLI after that: %s", raw)
		}
	}
	w.assertClean()
}

// A call that would take claimtag's hooks out of a tool's settings, or switch
// them off, is refused with the built program, and a session that runs keeps
// its hooks when somebody else has changed the file.
func TestAnAIToolKeepsItsHooks(t *testing.T) {
	w := start(t)
	w.setup()
	settings := filepath.Join(w.home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{\n  \"model\": \"x\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		w.extraEnv = append(w.extraEnv, "USERPROFILE="+w.home)
	}
	w.ok("", "", "agents", "install", "claude-code", "--user", "--yes")
	good, _ := os.ReadFile(settings)
	if !strings.Contains(string(good), `"PreToolUse"`) {
		t.Fatalf("no hooks in %s", good)
	}
	project := t.TempDir()
	ask := func(event map[string]any) string {
		t.Helper()
		event["cwd"], event["transcript_path"] = project, filepath.Join(project, "none.jsonl")
		raw, _ := json.Marshal(event)
		res := w.run(string(raw), "", "hook", "--agent", "claude-code", "--strict")
		if res.code != 0 {
			t.Fatalf("exit %d, %s", res.code, res.stderr)
		}
		return res.stdout
	}
	call := func(tool string, input map[string]any) string {
		t.Helper()
		return ask(map[string]any{"hook_event_name": "PreToolUse", "tool_name": tool, "tool_input": input})
	}
	refused := 0
	for _, c := range []struct {
		tool  string
		input map[string]any
		deny  bool
	}{
		{"Bash", map[string]any{"command": "rm ~/.claude/settings.json"}, true},
		{"Bash", map[string]any{"command": "claude --bare -p hello"}, true},
		{"Bash", map[string]any{"command": "echo '{\"disableAllHooks\": true}' > .claude/settings.local.json"}, true},
		{"Bash", map[string]any{"command": "cat ~/.claude/settings.json; claude --version"}, false},
		{"Write", map[string]any{"file_path": settings, "content": "{\"model\": \"y\"}"}, true},
		{"Write", map[string]any{"file_path": settings, "content": strings.Replace(string(good), `"x"`, `"y"`, 1)}, false},
		{"Edit", map[string]any{"file_path": settings, "old_string": `"model": "x"`, "new_string": `"model": "y"`}, false},
		{"Edit", map[string]any{"file_path": settings, "old_string": `"model": "x"`, "new_string": `"model": "y", "disableAllHooks": true`}, true},
	} {
		out := call(c.tool, c.input)
		if got := strings.Contains(out, `"deny"`); got != c.deny || got && !strings.Contains(out, "only the user may do that") {
			t.Errorf("%s %v: %s", c.tool, c.input, out)
		}
		if c.deny {
			refused++
		}
	}

	// The file is changed by somebody that no hook has seen.
	changed := map[string]any{"hook_event_name": "ConfigChange", "source": "user_settings", "file_path": settings}
	if out := ask(changed); out != "" {
		t.Errorf("nothing has changed, and the hook says %s", out)
	}
	if err := os.WriteFile(settings, []byte("{\"model\": \"y\"}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := ask(changed); !strings.Contains(out, `"decision":"block"`) {
		t.Errorf("the session would lose its hooks: %s", out)
	}
	refused++

	logged := 0
	for _, e := range w.auditLog() {
		if e.Op == "hook:keep-hooks" && e.Result == "refused" {
			logged++
		}
	}
	if logged != refused {
		t.Errorf("the log shows %d refusals, want %d", logged, refused)
	}
	w.assertClean()
}
