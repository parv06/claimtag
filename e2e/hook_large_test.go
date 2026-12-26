//go:build e2e

package e2e

import (
	"strings"
	"testing"
)

// The hook command with an event that is too large to read: before a tool
// runs it is refused, since nothing in it was judged. One that fits is judged
// as always, and a text in it that the vault cannot take in one call is noted.
func TestHookAndEventsTooLargeToCheck(t *testing.T) {
	w := start(t)
	w.setup()
	event := func(megabytes int) string {
		return `{"hook_event_name":"PreToolUse","cwd":"/tmp","tool_name":"Write","tool_input":{"file_path":"/tmp/claimtag-e2e-never-written","content":"` +
			strings.Repeat("a", megabytes<<20) + `"}}`
	}
	res := w.ok(event(33), "", "hook", "--agent", "claude-code")
	if !strings.Contains(res.stdout, `"permissionDecision":"deny"`) || !strings.Contains(res.stdout, "larger than 32 MiB") {
		t.Fatalf("an event of 33 MiB: %.300s", res.stdout)
	}
	res = w.ok(event(20), "", "hook", "--agent", "claude-code")
	if strings.TrimSpace(res.stdout) != "" {
		t.Fatalf("an event of 20 MiB that names no protected path was answered: %.300s", res.stdout)
	}
	var refused, unchecked bool
	for _, e := range w.auditLog() {
		refused = refused || e.Op == "hook:deny-oversize" && e.Result == "refused" && strings.Contains(e.Reason, "Write of more than 32 MiB")
		unchecked = unchecked || e.Op == "hook:check-input" && e.Result == "error" && strings.Contains(e.Reason, "1 part(s) of more than 8 MiB were not checked")
	}
	if !refused || !unchecked {
		t.Errorf("the audit log: refusal noted %v, unchecked text noted %v", refused, unchecked)
	}
	w.assertClean()
}
