package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"claimtag/internal/ipc"

	"claimtag/plugins"
)

// The module itself, in Node, with the answers of claimtag to random requests:
// as it is in the plugin, and as it is written for people without the plugin.
func TestModuleForClaudeCodeInNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("there is no node")
	}
	inPlugin, err := os.ReadFile("../../plugins/claude-code/hooks/register.js")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var lines bytes.Buffer
	bodies, answers, want := randomRequests(t, 300)
	for i := range bodies {
		lines.Write(inJSON(t, record{"body": string(bodies[i]), "answer": string(inJSON(t, answers[i])), "want": want[i]}))
		lines.WriteByte('\n')
	}
	requests := filepath.Join(dir, "requests")
	if err := os.WriteFile(requests, lines.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	const odd = "/it's \"odd\"\\n\n\u2028*/</script>/claimtag"
	written, err := moduleMaker(odd, "claimtag agents remove claude-code --user")()
	if err != nil {
		t.Fatal(err)
	}
	for program, raw := range map[string][]byte{"claimtag": inPlugin, odd: written} {
		// Claude Code reads a .js file as a module, and an older Node only an .mjs.
		module := filepath.Join(dir, "register.mjs")
		if err := os.WriteFile(module, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(node, "--test", "--test-reporter=tap", "pluginfiles/test/claude-code.module.mjs")
		cmd.Env = append(os.Environ(), "CLAIMTAG_MODULE="+module, "CLAIMTAG_PROGRAM="+program, "CLAIMTAG_REQUESTS="+requests, "NODE_OPTIONS=")
		out, err := cmd.CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte("\n# fail 0\n")) {
			t.Fatalf("%q: %v\n%s", program, err, out)
		}
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(line, "# pass") {
				t.Log(line)
			}
		}
	}
}

// What is written for people without the plugin is the plugin's own module. It
// differs in its first lines and in the program that it starts.
func TestModuleAsItIsWritten(t *testing.T) {
	for _, program := range []string{"claimtag", "/usr/bin/claimtag", `C:\Program Files\claimtag\claimtag.exe`} {
		raw, err := moduleMaker(program, "claimtag agents remove claude-code --user")()
		if err != nil {
			t.Fatal(err)
		}
		if got, ours := pluginProgram(raw); !ours || got != program {
			t.Errorf("it starts %q (%v)", got, ours)
		}
		head, rest, _ := strings.Cut(string(raw), "\n//\n")
		if head != pluginMark+" To take it out of Claude Code, run: claimtag agents remove claude-code --user" {
			t.Errorf("it begins %q", head)
		}
		if rest != strings.Replace(plugins.ClaudeModule, "\nconst PROGRAM = \"claimtag\"\n", "\nconst PROGRAM = "+scriptText(program)+"\n", 1) {
			t.Errorf("with %s it is another module:\n%s", program, rest)
		}
	}
	if strings.Count(plugins.ClaudeModule, "\nconst PROGRAM = \"claimtag\"\n") != 1 {
		t.Error("the line with the program is not there, or more than once")
	}
}

// A file of somebody else is not written over, and not deleted either.
func TestModuleBesideFilesOfOthers(t *testing.T) {
	home := atHome(t)
	theirs := filepath.Join(home, ".claude", "skills", "claimtag", "hooks", "hooks.json")
	os.MkdirAll(filepath.Dir(theirs), 0o755)
	const text = `{"description": "mine", "hooks": {}}`
	os.WriteFile(theirs, []byte(text), 0o600)
	changes, _, err := toolChanges("claude-code", installOpts{user: true})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := quiet(t, func() error { return applyChanges(changes, true) }); err == nil || !strings.Contains(err.Error()+out, "it is not claimtag's") {
		t.Errorf("%v\n%s", err, out)
	}
	out, err := removals("claude-code", installOpts{user: true})
	if err != nil {
		t.Fatal(err)
	}
	quiet(t, func() error { return applyChanges(out, true) })
	if raw, _ := os.ReadFile(theirs); string(raw) != text {
		t.Errorf("it now holds %s", raw)
	}
}

// What doctor says about the way to the service agrees with what it said about
// the module.
func TestDoctorOnTheWayToTheService(t *testing.T) {
	home := atHome(t)
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	t.Setenv("ANTHROPIC_BASE_URL", "")
	st := &ipc.Status{Broker: "127.0.0.1:7777", Gates: []ipc.Gate{{Name: "anthropic", Upstream: "https://api.anthropic.com"}}}
	for module, want := range map[bool]string{true: "its module look at what goes there", false: "goes out unchecked"} {
		d := &doctor{home: home, project: home, module: module, lookup: func(string) (string, error) { return "", os.ErrNotExist }}
		d.gates(st)
		if len(d.checks) != 1 || d.checks[0].Level != "info" || !strings.HasSuffix(d.checks[0].What, want) || !strings.Contains(d.checks[0].Fix, "claimtag run --gate -- claude") {
			t.Errorf("with the module %v: %v", module, d.checks)
		}
	}
}

// doctor says whether anything looks at the requests that no hook is told of.
func TestDoctorOnTheModule(t *testing.T) {
	home, machine := atHome(t), t.TempDir()
	file := filepath.Join(machine, "managed-settings.d", "50-claimtag.json")
	at(t, "claude-code", file)
	program := filepath.Join(home, "claimtag")
	os.WriteFile(program, nil, 0o755)
	write := func(changes []change, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if out, err := quiet(t, func() error { return applyChanges(changes, true) }); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	says := func(settings string, plugin, user, system bool, level, text string) {
		t.Helper()
		d := &doctor{home: home, project: home}
		var doc map[string]any
		json.Unmarshal([]byte(settings), &doc)
		if looks := d.claudeModule(doc, plugin, user, system); looks != (level == "ok") {
			t.Errorf("%s: doctor goes on as if the module looked: %v", d.checks, looks)
		}
		if level == "" && len(d.checks) == 0 {
			return
		}
		if len(d.checks) != 1 || d.checks[0].Level != level || !strings.Contains(d.checks[0].What, text) || (level == "ok") != (d.checks[0].Fix == "") {
			t.Errorf("%v, and not %s: %s", d.checks, level, text)
		}
	}
	own := scope{user: true, dir: home}
	module := moduleOfUser(runner{program: program}, own)

	says(``, false, false, false, "", "")
	says(``, true, false, false, "ok", "the module of the plugin")
	says(``, false, true, false, "warn", module[0].path)
	write(changesFor(module, own), nil)
	says(``, false, true, false, "ok", "Team or Enterprise login")
	says(`{"enabledPlugins": {"claimtag@skills-dir": true}}`, false, true, false, "ok", "")
	says(`{"enabledPlugins": {"claimtag@skills-dir": false}}`, false, true, false, "warn", "switched off")
	for _, f := range module {
		raw, _ := os.ReadFile(f.path)
		os.Remove(f.path)
		says(``, false, true, false, "warn", f.path)
		os.WriteFile(f.path, []byte(strings.Replace(string(raw), "claimtag", "claimtag ", 1)), 0o600)
		says(``, false, true, false, "warn", f.path)
		os.WriteFile(f.path, raw, 0o600)
	}
	says(``, false, true, false, "ok", "")
	os.Remove(program)
	says(``, false, true, false, "warn", "a program that is gone")
	os.WriteFile(program, nil, 0o755)

	// With settings of an administrator Claude Code asks no module of a user.
	for _, name := range []string{"managed-settings.json", "managed-mcp.json", "managed-settings.d/10-company.json"} {
		path := filepath.Join(machine, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte("{}"), 0o644)
		says(``, false, true, false, "warn", path)
		says(``, true, false, false, "warn", path)
		says(``, false, false, false, "", "")
		os.Remove(path)
	}
	says(``, false, true, false, "ok", "")

	write(systemChanges("claude-code", program))
	says(``, true, true, true, "ok", systemModuleDir(file))
	for _, f := range moduleOfSystem(runner{program: program}, file) {
		raw, _ := os.ReadFile(f.path)
		os.Remove(f.path)
		says(``, false, false, true, "warn", f.path)
		os.WriteFile(f.path, raw, 0o644)
	}
	says(``, false, false, true, "ok", "")
}
