package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The module itself, in Node, with the answers of claimtag to random requests.
func TestModuleForClaudeCodeInNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("there is no node")
	}
	module, err := filepath.Abs("../../plugins/claude-code/hooks/register.js")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(module)
	if err != nil {
		t.Fatal(err)
	}
	// Claude Code reads a .js file as a module, and an older Node only an .mjs.
	dir := t.TempDir()
	module = filepath.Join(dir, "register.mjs")
	if err := os.WriteFile(module, raw, 0o600); err != nil {
		t.Fatal(err)
	}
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
	cmd := exec.Command(node, "--test", "--test-reporter=tap", "pluginfiles/test/claude-code.module.mjs")
	cmd.Env = append(os.Environ(), "CLAIMTAG_MODULE="+module, "CLAIMTAG_REQUESTS="+requests, "NODE_OPTIONS=")
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("\n# fail 0\n")) {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "# pass") {
			t.Log(line)
		}
	}
}
