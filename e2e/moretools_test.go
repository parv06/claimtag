//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Setup files for the five further tools, the ignore files, and a refusal by exit status.
func TestMoreToolsSetupAndIgnoreSync(t *testing.T) {
	w := start(t)
	w.setup()
	project := w.path("proj")
	os.MkdirAll(filepath.Join(project, ".cursor"), 0o755)
	os.WriteFile(filepath.Join(project, ".cursor", "hooks.json"), []byte(`{"version":1,"hooks":{"afterFileEdit":[{"command":"./fmt.sh"}]}}`), 0o644)
	os.WriteFile(filepath.Join(project, ".geminiignore"), []byte("node_modules/\n"), 0o644)

	files := map[string]string{
		"copilot":    ".github/hooks/claimtag.json",
		"grok-build": ".cursor/hooks.json",
		"gemini-cli": ".gemini/settings.json",
		"windsurf":   ".devin/hooks.v1.json",
		"kiro":       ".kiro/hooks/claimtag.json",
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
	for _, name := range []string{".geminiignore", ".kiroignore", ".cursorignore", ".codeiumignore", ".aiignore"} {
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
