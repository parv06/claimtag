//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The hook, the MCP server and 'agents install' through the real binaries.
func TestHookAndMCPThroughTheRealService(t *testing.T) {
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]
	event := func(v map[string]any) string { b, _ := json.Marshal(v); return string(b) }

	// A prompt that carries an original is stopped, and the answer names the mask.
	res := w.ok(event(map[string]any{"hook_event_name": "UserPromptSubmit", "cwd": w.home, "prompt": "why is " + secret.Value + " rejected?"}), "", "hook", "--agent", "claude-code")
	var block struct {
		Decision, Reason string
	}
	if err := json.Unmarshal([]byte(res.stdout), &block); err != nil || block.Decision != "block" {
		t.Fatalf("prompt hook answer: %q", res.stdout)
	}
	if !strings.Contains(block.Reason, secret.Name) || !maskRE.MatchString(block.Reason) {
		t.Errorf("the reason does not name the secret and its mask: %s", block.Reason)
	}

	// Tool output: the original is replaced inside the tool's own structure, also when it is encoded.
	res = w.ok(event(map[string]any{"hook_event_name": "PostToolUse", "cwd": w.home, "tool_name": "Bash", "tool_input": map[string]any{"command": "printenv"},
		"tool_response": map[string]any{"stdout": "KEY=" + secret.Value + "\n", "stderr": "", "interrupted": false, "isImage": false}}), "", "hook", "--agent", "claude-code")
	var post struct {
		HSO struct {
			Updated struct{ Stdout string } `json:"updatedToolOutput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &post); err != nil || !strings.HasPrefix(post.HSO.Updated.Stdout, "KEY=ctag_") {
		t.Fatalf("output hook answer: %q", res.stdout)
	}

	// Codex gets the masked output inside a message.
	res = w.ok(event(map[string]any{"hook_event_name": "PostToolUse", "cwd": w.home, "tool_name": "Bash", "tool_input": map[string]any{"command": "env"},
		"tool_response": "KEY=" + secret.Value}), "", "hook", "--agent", "codex")
	if !strings.Contains(res.stdout, `"decision":"block"`) || !strings.Contains(res.stdout, "KEY=ctag_") {
		t.Fatalf("codex output hook answer: %q", res.stdout)
	}

	// A registered path is refused, and so is a default one.
	w.ok("", "", "protect", w.path("keys"))
	for _, cmd := range []string{"cat " + w.path("keys") + "/prod.pem", "cat ~/.ssh/id_ed25519"} {
		res = w.ok(event(map[string]any{"hook_event_name": "PreToolUse", "cwd": w.home, "tool_name": "Bash", "tool_input": map[string]any{"command": cmd}}), "", "hook", "--agent", "claude-code")
		if !strings.Contains(res.stdout, `"permissionDecision":"deny"`) {
			t.Errorf("%q was not refused: %q", cmd, res.stdout)
		}
	}
	// Session start says that claimtag has joined, with the live state.
	res = w.ok(event(map[string]any{"hook_event_name": "SessionStart", "cwd": w.home, "source": "startup"}), "", "hook", "--agent", "claude-code")
	if !strings.Contains(res.stdout, "claimtag has joined this session") || !strings.Contains(res.stdout, "3 secret(s) protected") {
		t.Errorf("session note: %q", res.stdout)
	}
	// Garbage in, nothing out, exit 0.
	if res = w.ok("not an event", "", "hook", "--agent", "claude-code"); res.stdout != "" {
		t.Errorf("a broken event gave output: %q", res.stdout)
	}

	// The log shows what the hook did, with the tool's name as a claim.
	seen := map[string]bool{}
	for _, e := range w.auditLog() {
		if strings.HasPrefix(e.Op, "hook:") && e.Claimed != nil && (e.Claimed.Agent == "claude-code" || e.Claimed.Agent == "codex") {
			seen[e.Op] = true
		}
	}
	for _, op := range []string{"hook:block-prompt", "hook:deny-command", "hook:mask-output", "hook:session-start"} {
		if !seen[op] {
			t.Errorf("the audit log has no %s entry (have %v)", op, seen)
		}
	}

	// MCP: lists masks, never an original, and has no tool that reveals.
	res = w.ok(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`+"\n"+
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`+"\n"+
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"claimtag_list_secrets","arguments":{}}}`+"\n", "", "mcp")
	if !strings.Contains(res.stdout, secret.Name) || !strings.Contains(res.stdout, "ctag_") || strings.Contains(strings.ToLower(res.stdout), "reveal") {
		t.Errorf("mcp answers: %s", res.stdout)
	}

	// A secret nobody told the vault about is taken out as well, and a mask in
	// the shape of a key is known for a mask by the vault.
	unknown := "Zq7Lk2" + "FAKE" + "Xw9Rt4Vn8Pc3Bh6Md"
	_, shape, _ := strings.Cut(w.ok("sk_"+"test_FAKEshapedKEY9wQ2ZxW7pLm8TnR3bY6cHd5vJ", "", "add", "SHAPED_KEY", "--shape").stdout, "Same-shape mask:\n")
	if shape = strings.TrimSpace(shape); !strings.HasPrefix(shape, "sk_") {
		t.Fatalf("the mask in the shape of a key is %q", shape)
	}
	output := func(text string) string {
		return w.ok(event(map[string]any{"hook_event_name": "PostToolUse", "cwd": w.home, "tool_name": "Bash", "tool_input": map[string]any{"command": "cat x"},
			"tool_response": map[string]any{"stdout": text, "stderr": "", "interrupted": false, "isImage": false}}), "", "hook", "--agent", "claude-code").stdout
	}
	if out := output("SHAPED_KEY=" + shape + "\nAPI_TOKEN=" + unknown + "\n"); strings.Contains(out, unknown) || !strings.Contains(out, "API_TOKEN=[hidden by claimtag: a value (1)]") || !strings.Contains(out, "SHAPED_KEY="+shape) {
		t.Errorf("an unknown secret beside the mask %q: %s", shape, out)
	}
	prompt := event(map[string]any{"hook_event_name": "UserPromptSubmit", "cwd": w.home, "prompt": "my password is " + unknown})
	if out := w.ok(prompt, "", "hook", "--agent", "claude-code").stdout; !strings.Contains(out, `"block"`) || strings.Contains(out, unknown) {
		t.Errorf("a prompt with an unknown secret: %s", out)
	}
	was := w.extraEnv
	w.extraEnv = append(was[:len(was):len(was)], "CLAIMTAG_HIDE_UNKNOWN=off")
	if out := w.ok(prompt, "", "hook", "--agent", "claude-code").stdout; out != "" {
		t.Errorf("the guessing was switched off, and the prompt was stopped: %s", out)
	}
	w.extraEnv = was

	// With the vault locked the hook still refuses protected paths, still
	// hides what looks like a secret, and says that it no longer knows the
	// vault's own.
	w.ok("", "", "lock")
	if out := output("API_TOKEN=" + unknown + "\n"); strings.Contains(out, unknown) || !strings.Contains(out, "[hidden by claimtag: a value (1)]") {
		t.Errorf("an unknown secret while locked: %s", out)
	}
	res = w.ok(event(map[string]any{"hook_event_name": "PreToolUse", "cwd": w.home, "tool_name": "Read", "tool_input": map[string]any{"file_path": w.path("keys") + "/prod.pem"}}), "", "hook", "--agent", "claude-code")
	if !strings.Contains(res.stdout, `"deny"`) {
		t.Errorf("a protected path was not refused while locked: %q", res.stdout)
	}
	res = w.ok(event(map[string]any{"hook_event_name": "SessionStart", "cwd": w.home, "source": "startup"}), "", "hook", "--agent", "claude-code")
	if !strings.Contains(res.stdout, "its secrets are NOT recognised for now, in prompts or in tool output") {
		t.Errorf("session note while locked: %q", res.stdout)
	}
	w.assertClean()
}

func TestAgentsInstallShowsThenWrites(t *testing.T) {
	w := start(t)
	settings := w.path("claude-settings.json")
	before := `{"model":"x","permissions":{"allow":["Bash(ls)"],"deny":["Read(./.env)"]}}`
	os.WriteFile(settings, []byte(before), 0o600)

	res := w.ok("", "", "agents", "install", "claude-code", "--settings", settings)
	if !strings.Contains(res.stdout, "+ Read(~/.ssh/**)") || !strings.Contains(res.stdout, "Nothing was written") {
		t.Fatalf("the change was not shown first: %s", res.stdout)
	}
	if now, _ := os.ReadFile(settings); string(now) != before {
		t.Fatal("the file was changed without --yes")
	}
	w.ok("", "", "agents", "install", "claude-code", "--settings", settings, "--yes")
	var doc struct {
		Model       string
		Permissions struct{ Allow, Deny []string }
	}
	raw, _ := os.ReadFile(settings)
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	deny := strings.Join(doc.Permissions.Deny, " ")
	if doc.Model != "x" || len(doc.Permissions.Allow) != 1 || !strings.Contains(deny, "Read(./.env)") ||
		!strings.Contains(deny, "Read(~/.ssh/**)") || !strings.Contains(deny, "Edit(~/.aws/**)") || !strings.Contains(deny, "Read(~/.config/gcloud/**)") {
		t.Fatalf("the settings were not merged: %s", raw)
	}
	if res := w.ok("", "", "agents", "install", "claude-code", "--settings", settings, "--yes"); !strings.Contains(res.stdout, "Nothing to write") {
		t.Errorf("a second run changed the file again: %s", res.stdout)
	}
	if res := w.ok("", "", "agents"); !strings.Contains(res.stdout, "codex") {
		t.Errorf("agents list: %s", res.stdout)
	}
}
