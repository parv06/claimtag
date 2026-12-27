//go:build e2e

package e2e

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"claimtag/internal/identity"
)

// Four tools start no program for a hook. They load a file of JavaScript from a
// folder of theirs: here it is for a project, and in the home folder.
var pluginFiles = map[string][2]string{
	"opencode": {".opencode/plugins/claimtag.js", ".config/opencode/plugins/claimtag.js"},
	"kilo":     {".kilo/plugin/claimtag.js", ".config/kilo/plugin/claimtag.js"},
	"amp":      {".amp/plugins/claimtag-project.js", ".config/amp/plugins/claimtag.js"},
	"cline":    {".cline/plugins/claimtag.js", ".cline/plugins/claimtag.js"},
}

// The plugins go in and out with the commands that set up every tool.
func TestPluginsGoInAndOut(t *testing.T) {
	w := start(t)
	if runtime.GOOS == "windows" {
		w.extraEnv = append(w.extraEnv, "USERPROFILE="+w.home)
	}
	project := w.path("proj")
	os.MkdirAll(project, 0o755)
	for _, dir := range []string{".config/opencode", ".config/kilo", ".config/amp", ".cline"} {
		os.MkdirAll(filepath.Join(w.home, filepath.FromSlash(dir)), 0o755)
	}
	const theirs = "export default () => {}\n"
	other := filepath.Join(w.home, ".config", "amp", "plugins", "lint.ts")
	os.MkdirAll(filepath.Dir(other), 0o755)
	os.WriteFile(other, []byte(theirs), 0o600)

	res := w.ok("", "", "agents", "install", "all", "--user")
	for _, title := range []string{"OpenCode", "Kilo Code", "Amp", "Cline"} {
		if !strings.Contains(res.stdout, title) {
			t.Errorf("%s is not found on this machine:\n%s", title, res.stdout)
		}
	}
	w.ok("", "", "agents", "install", "all", "--user", "--yes")
	if res := w.ok("", "", "agents", "install", "all", "--user", "--yes"); !strings.Contains(res.stdout, "every tool is set up already") {
		t.Errorf("a second run wrote again:\n%s", res.stdout)
	}
	program, _ := json.Marshal(filepath.Join(binDir, "claimtag"+filepath.Ext(os.Args[0])))
	if runtime.GOOS != "windows" {
		program, _ = json.Marshal(filepath.Join(binDir, "claimtag"))
	}
	for name, at := range pluginFiles {
		w.ok("", "", "agents", "install", name, "--project", project, "--yes")
		shared, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(at[0])))
		if err != nil || !strings.Contains(string(shared), "\nconst PROGRAM = \"claimtag\";\n") || !strings.Contains(string(shared), "\nconst STRICT = false;\n") {
			t.Errorf("%s in a project: %v\n%.600s", name, err, shared)
		}
		own, err := os.ReadFile(filepath.Join(w.home, filepath.FromSlash(at[1])))
		if err != nil || !strings.Contains(string(own), "\nconst PROGRAM = "+string(program)+";\n") || !strings.Contains(string(own), "\nconst STRICT = true;\n") {
			t.Errorf("%s in the home folder: %v\n%.600s", name, err, own)
		}
	}

	report, _ := w.doctor(t, project)
	for _, title := range []string{"OpenCode", "Kilo Code", "Amp", "Cline"} {
		n := 0
		for _, c := range report.Checks {
			if c.Level == "ok" && strings.HasPrefix(c.What, title+": hooks are set up ") {
				n++
			}
		}
		if n != 2 {
			t.Errorf("doctor names %d plugins of %s, want one in the project and one for all", n, title)
		}
	}
	// A project can switch the plugins of OpenCode off, those of the user too.
	os.WriteFile(filepath.Join(project, "opencode.json"), []byte(`{"plugins": ["-*"]}`), 0o600)
	report, _ = w.doctor(t, project)
	if report.find("OpenCode: the setting plugins=-* in ") != "warn" {
		t.Error("doctor does not name the setting that switches the plugins off")
	}

	// An AI tool does not get to take the plugins out. The owner does.
	if tool := fakeTool(t, "opencode"); runtime.GOOS == "linux" {
		if res := w.viaTool(tool, "", "agents", "remove", "all", "--user", "--yes"); res.code == 0 || !strings.Contains(res.stderr, "OpenCode") {
			t.Errorf("remove from the tool: exit %d, %s", res.code, res.stderr)
		}
	}
	if by := identity.AITool(identity.Self()); by != "" {
		t.Logf("this test was started by %s, so the plugins stay where they are", by)
		return
	}
	w.ok("", "", "agents", "remove", "all", "--user", "--yes")
	w.ok("", "", "agents", "remove", "all", "--project", project, "--yes")
	for name, at := range pluginFiles {
		for i, dir := range []string{project, w.home} {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(at[i]))); !os.IsNotExist(err) {
				t.Errorf("%s: %s is still there (%v)", name, at[i], err)
			}
		}
	}
	if raw, _ := os.ReadFile(other); string(raw) != theirs {
		t.Errorf("a plugin of somebody else says now %q", raw)
	}
}

// What the plugins ask, and what the program answers.
func TestPluginsAsk(t *testing.T) {
	w := start(t)
	w.setup()
	project := w.path("proj")
	os.MkdirAll(filepath.Join(project, "deploy-keys"), 0o755)
	w.ok("", "", "protect", filepath.Join(project, "deploy-keys"))
	original := fx.Secrets[0].Value
	mask := w.maskOf(fx.Secrets[0].Name)
	env := filepath.Join(project, ".env")
	os.WriteFile(env, []byte("KEY="+original+"\n"), 0o600)
	os.WriteFile(filepath.Join(project, "deploy-keys", "prod.pem"), []byte("FAKE EXAMPLE\n"), 0o600)

	ask := func(agent string, question map[string]any) map[string]any {
		t.Helper()
		question["cwd"] = project
		raw, _ := json.Marshal(question)
		res := w.run(string(raw), "", "hook", "--agent", agent, "--strict")
		if res.code != 0 || res.stderr != "" {
			t.Fatalf("%s, %s: exit %d, %s", agent, question["event"], res.code, res.stderr)
		}
		answer := map[string]any{}
		if res.stdout != "" {
			if err := json.Unmarshal([]byte(res.stdout), &answer); err != nil {
				t.Fatalf("%s, %s: %v in %q", agent, question["event"], err, res.stdout)
			}
		}
		return answer
	}
	has := func(what string, answer map[string]any, field, text string) {
		t.Helper()
		raw, _ := json.Marshal(answer[field])
		if want, _ := json.Marshal(text); answer[field] == nil || !strings.Contains(string(raw), strings.Trim(string(want), `"`)) {
			t.Errorf("%s: no %q in %s of %v", what, text, field, answer)
		}
	}
	type m = map[string]any
	for agent := range pluginFiles {
		has(agent, ask(agent, m{"event": "session"}), "context", "claimtag has joined")
		has(agent, ask(agent, m{"event": "before", "tool": "bash", "input": m{"command": "cat deploy-keys/prod.pem"}}), "deny", "protected list")
		if answer := ask(agent, m{"event": "before", "tool": "bash", "input": m{"command": "ls -la"}}); len(answer) != 0 {
			t.Errorf("%s: a harmless command: %v", agent, answer)
		}
		answer := ask(agent, m{"event": "after", "tool": "bash", "input": m{"command": "cat .env"}, "output": m{"title": "cat", "output": "KEY=" + original + "\n", "metadata": m{"exit": 0}}})
		has(agent, answer, "output", "title")
		has(agent, answer, "output", "KEY="+mask)
		has(agent, answer, "note", "claimtag")
	}

	// A prompt: changed where the tool takes that, and stopped elsewhere.
	answer := ask("opencode", m{"event": "prompt", "text": "use " + original, "files": []string{"file://" + filepath.ToSlash(env), filepath.Join(project, "deploy-keys", "prod.pem")}})
	has("opencode", answer, "text", "use "+mask)
	has("opencode", answer, "text", "out of this prompt: it holds the original of "+fx.Secrets[0].Name)
	has("opencode", answer, "text", "it is on the protected list")
	if files, ok := answer["files"].([]any); !ok || len(files) != 0 {
		t.Errorf("files that stay: %v", answer["files"])
	}
	answer = ask("kilo", m{"event": "prompt", "parts": []m{{"id": "1", "type": "text", "text": "look"},
		{"id": "2", "type": "text", "synthetic": true, "text": "1: KEY=" + original}, {"id": "3", "type": "file", "mime": "text/plain", "url": "file://" + filepath.ToSlash(env)}}})
	if parts, _ := answer["parts"].([]any); len(parts) != 3 {
		t.Errorf("kilo: %v", answer)
	}
	has("kilo", answer, "parts", "1: KEY="+mask)
	has("amp", ask("amp", m{"event": "prompt", "text": "use " + original, "files": []string{}}), "deny", mask)

	// A whole request, as a body and in its parts.
	body, _ := json.Marshal(m{"model": "x", "messages": []m{{"role": "user", "content": "use " + original}, {"role": "assistant", "content": "ok"}}})
	answer = ask("opencode", m{"event": "request", "body": string(body), "type": "application/json"})
	has("opencode", answer, "body", "use "+mask)
	// As it comes, Cline has the model write a summary of a long conversation, in a
	// request that no plugin sees. So one with a secret in it stops, until Cline is
	// set to cut it by itself.
	messages := []m{{"role": "user", "content": []m{{"type": "text", "text": "use " + original}}}}
	answer = ask("cline", m{"event": "request", "messages": messages, "system": "be good"})
	has("cline", answer, "deny", "Truncation")
	has("cline", answer, "deny", mask)
	settings := filepath.Join(w.home, ".cline", "data", "settings")
	os.MkdirAll(settings, 0o755)
	os.WriteFile(filepath.Join(settings, "global-settings.json"), []byte(`{"compactionStrategy": "basic"}`), 0o600)
	answer = ask("cline", m{"event": "request", "messages": messages, "system": "be good"})
	has("cline", answer, "messages", "use "+mask)
	if _, changed := answer["system"]; changed {
		t.Errorf("cline: %v", answer)
	}
	has("cline", ask("cline", m{"event": "request", "messages": []m{}, "system": "use " + original}), "deny", fx.Secrets[0].Name)
	if answer := ask("opencode", m{"event": "request", "body": strings.ReplaceAll(string(body), original, mask), "type": "application/json"}); len(answer) != 0 {
		t.Errorf("a request with masks: %v", answer)
	}

	// With the vault closed the originals are not known, and what looks like a
	// secret still goes nowhere.
	w.ok("", "", "lock")
	unknown := "Zq7Lk2" + "FAKE" + "Xw9Rt4Vn8Pc3Bh6Md"
	body, _ = json.Marshal(m{"messages": []m{{"role": "user", "content": "API_KEY=" + unknown}}})
	if raw, _ := json.Marshal(ask("opencode", m{"event": "request", "body": string(body), "type": "application/json"})); strings.Contains(string(raw), unknown) || !strings.Contains(string(raw), "hidden by claimtag") {
		t.Errorf("with the vault closed: %s", raw)
	}

	// The log says what happened, without a value.
	seen := map[string]bool{}
	for _, e := range w.auditLog() {
		if e.Claimed != nil && pluginFiles[e.Claimed.Agent] != [2]string{} {
			seen[e.Op+" "+e.Result] = true
		}
	}
	for _, want := range []string{"hook:deny-command refused", "hook:mask-output ok", "hook:mask-prompt ok", "hook:mask-request ok", "hook:stop-request refused", "hook:block-prompt refused"} {
		if !seen[want] {
			t.Errorf("the log has no %q, only %v", want, seen)
		}
	}
	w.assertClean()
}

// steps drives a plugin through the stand-ins for the four tools that the tests
// of the plugin files use. They are no proof that the tools themselves do the
// same. It prints what the tool would go on with after each step.
const steps = `
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [, , tools, tool, file] = process.argv;
const { amp, cline, opencode1, opencode2 } = await import(pathToFileURL(tools).href);
const plugin = await import(pathToFileURL(file).href);
const { original, refused, attached } = JSON.parse(readFileSync(0, 'utf8'));
const cwd = process.cwd();
const said = 'use ' + original;
const output = 'KEY=' + original + '\\n';
const seen = {};
const step = async (name, action) => {
  try {
    seen[name] = await action();
  } catch (error) {
    seen[name] = { refused: error.message };
  }
};
if (tool === 'opencode') {
  const host = await opencode2(plugin, cwd);
  await step('2 call', () => host.before('shell', { command: refused }));
  await step('2 output', () => host.after('shell', { command: 'env' }, { output, content: [{ type: 'text', text: output }] }));
  await step('2 prompt', () => host.prompt({ text: said, files: [{ uri: pathToFileURL(attached).href }] }));
  await step('2 request', async () => (await host.http(JSON.stringify({ messages: [{ role: 'user', content: said }] }))).sent);
}
if (tool === 'opencode' || tool === 'kilo') {
  const host = await opencode1(plugin, cwd);
  const part = (id, text) => ({ id, sessionID: 's1', messageID: 'm1', type: 'text', text });
  await step('call', () => host.before('bash', { command: refused }));
  await step('output', () => host.after('bash', { command: 'env' }, { title: 'env', output, metadata: {} }));
  await step('prompt', () => host.message([part('p1', said)]));
  await step('request', () => host.messages([{ info: { id: 'm1', role: 'user' }, parts: [part('p1', said)] }]));
  await step('instructions', () => host.system(['Rules', said]));
}
if (tool === 'amp') {
  const host = amp(plugin, cwd);
  await step('call', () => host.before('shell_command', { command: refused }));
  await step('output', () => host.after('shell_command', { command: 'env' }, { output }));
  await step('prompt', () => host.start(said));
}
if (tool === 'cline') {
  const host = await cline(plugin, cwd);
  await step('call', () => host.before('run_commands', { commands: ['ls', refused] }));
  await step('output', () => host.after('run_commands', { commands: ['env'] }, { output: [{ query: 'env', result: output, success: true }] }));
  await step('request', () => host.model({ systemPrompt: 'Rules', messages: [{ role: 'user', content: [{ type: 'text', text: said }] }] }));
  await step('instructions', () => host.model({ systemPrompt: said, messages: [] }));
}
console.log(JSON.stringify(seen));
`

// From the file that is installed to the vault and back: the plugin is loaded,
// starts the program, and hands the tool what it answers.
func TestPluginsStartTheProgram(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not here")
	}
	tools, _ := filepath.Abs("../cmd/claimtag/pluginfiles/test/hosts.mjs")
	if _, err := os.Stat(tools); err != nil {
		t.Skip("the stand-ins for the tools are not here")
	}
	w := start(t)
	w.setup()
	if runtime.GOOS == "windows" {
		w.extraEnv = append(w.extraEnv, "USERPROFILE="+w.home)
	}
	project := w.path("proj")
	os.MkdirAll(filepath.Join(project, "deploy-keys"), 0o755)
	w.ok("", "", "protect", filepath.Join(project, "deploy-keys"))
	script := filepath.Join(t.TempDir(), "steps.mjs")
	os.WriteFile(script, []byte(steps), 0o600)
	original, mask := fx.Secrets[0].Value, w.maskOf(fx.Secrets[0].Name)
	env := filepath.Join(project, ".env")
	os.WriteFile(env, []byte("KEY="+original+"\n"), 0o600)
	question, _ := json.Marshal(map[string]string{"original": original, "refused": "cat deploy-keys/prod.pem", "attached": env})

	const protected = "protected list"
	inOpenCode1 := map[string]string{"call": protected, "output": "KEY=" + mask, "prompt": "use " + mask, "request": "use " + mask, "instructions": "use " + mask}
	want := map[string]map[string]string{
		"opencode": {"2 call": protected, "2 output": "KEY=" + mask, "2 prompt": "out of this prompt", "2 request": "use " + mask},
		"kilo":     inOpenCode1,
		"amp":      {"call": protected, "output": "KEY=" + mask, "prompt": `"started":false`},
		"cline":    {"call": protected, "output": "KEY=" + mask, "request": "use " + mask, "instructions": fx.Secrets[0].Name},
	}
	maps.Copy(want["opencode"], inOpenCode1)
	for name, at := range pluginFiles {
		w.ok("", "", "agents", "install", name, "--user", "--yes")
		cmd := exec.Command(node, script, tools, name, filepath.Join(w.home, filepath.FromSlash(at[1])))
		cmd.Env, cmd.Dir = append(w.env(), "CLAIMTAG_PLUGIN_FILES="+t.TempDir()), project
		res := w.runCmd(cmd, string(question), "", false)
		seen := map[string]json.RawMessage{}
		if err := json.Unmarshal([]byte(res.stdout), &seen); err != nil || res.code != 0 {
			t.Errorf("%s: exit %d, %v\n%s", name, res.code, err, res.stderr)
			continue
		}
		if len(seen) != len(want[name]) {
			t.Errorf("%s: %d steps, want %d", name, len(seen), len(want[name]))
		}
		for step, text := range want[name] {
			if got := string(seen[step]); !strings.Contains(got, text) || strings.Contains(got, original) {
				t.Errorf("%s, %s: no %q in %s", name, step, text, strings.ReplaceAll(got, original, "(the original)"))
			}
		}
	}
	w.assertClean()
}
