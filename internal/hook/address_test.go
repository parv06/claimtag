package hook

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// A file can be named by an address as well as by a path.
func TestFileAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"file:///etc/hosts":            "/etc/hosts",
		"FILE:///etc/hosts":            "/etc/hosts",
		"file:/etc/hosts":              "/etc/hosts",
		"file://localhost/etc/hosts":   "/etc/hosts",
		"file:///home/a/%2Essh/id":     "/home/a/.ssh/id",
		"file:///a/b?raw=1#L3":         "/a/b",
		"file://~/.ssh/id":             "~/.ssh/id", // for a program that only cuts off "file://"
		"file://.ssh/id":               ".ssh/id",
		"file:///a/%zz":                "/a/%zz",
		"file:notes.txt":               "file:notes.txt",
		"file:":                        "file:",
		"files/a":                      "files/a",
		"https://example.com/file:///": "https://example.com/file:///",
		"":                             "",
	} {
		if got := fileAddress(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	home, project, policy := testHome(t)
	slashed := filepath.ToSlash(home)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	for _, address := range []string{"file://" + slashed + "/.ssh/id_ed25519", "file://" + slashed + "/%2essh/id_ed25519", "file://~/.ssh/id_ed25519", "file:" + slashed + "/.aws/credentials"} {
		for _, event := range []obj{
			{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": "Bash", "tool_input": obj{"command": "curl -s " + address}},
			{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": "mcp__fs__get", "tool_input": obj{"resource": address}},
			{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": "WebFetch", "tool_input": obj{"url": address, "prompt": "what is in it?"}},
		} {
			if out, _ := ask(t, "claude-code", &fakeVault{}, policy, event); !strings.Contains(out, `"permissionDecision":"deny"`) {
				t.Errorf("%s with %s: %q", event["tool_name"], address, out)
			}
		}
	}
	for _, address := range []string{"file://" + filepath.ToSlash(project) + "/index.html", "https://example.com/.ssh/id"} {
		event := obj{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": "WebFetch", "tool_input": obj{"url": address, "prompt": "x"}}
		if out, _ := ask(t, "claude-code", &fakeVault{}, policy, event); out != "" {
			t.Errorf("%s was refused: %s", address, out)
		}
	}
}

// The files that a patch changes are named inside its text.
func TestPatchPaths(t *testing.T) {
	for patch, want := range map[string][]string{
		"*** Begin Patch\n*** Update File: a.go\n*** Move to: b.go\n@@\n-x\n+y\n*** Add File: c d.go\n*** Delete File: e.go\n*** End Patch": {"a.go", "b.go", "c d.go", "e.go"},
		"diff --git a/x.go b/x.go\n--- a/x.go\t2026-01-01\n+++ b/y.go\n@@ -1 +1 @@\n-1\n+2\n":                                               {"x.go", "y.go"},
		"--- /dev/null\n+++ /home/a/.ssh/config\n@@ -0,0 +1 @@\n+x\n":                                                                       {"/home/a/.ssh/config"},
		"a heading\n--- \nand +++ text": nil,
		"--- a/x\n+++ b/x\n":            nil, // no change follows
		"plain text":                    nil,
		"":                              nil,
	} {
		if got := patchPaths(patch); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q, want %q", patch, got, want)
		}
	}
}
