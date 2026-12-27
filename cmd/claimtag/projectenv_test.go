package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A project does not get to tell claimtag's hooks what to go by.
func TestVariablesOfAProject(t *testing.T) {
	home := atHome(t)
	project := filepath.Join(home, "work", "shop")
	for _, dir := range []string{filepath.Join(project, "api", ".git"), filepath.Join(home, "other"), filepath.Join(home, ".claude")} {
		os.MkdirAll(dir, 0o755)
	}
	tree := filepath.Join(home, "other", "tree") // a second working tree of the project
	os.MkdirAll(tree, 0o755)
	os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir: "+filepath.Join(project, ".git", "worktrees", "tree")+"\n"), 0o600)
	off := map[string]string{"CLAIMTAG_HIDE_UNKNOWN": "off"}
	elsewhere := map[string]string{"CLAIMTAG_HOME": "/tmp/nowhere"}
	for _, c := range []struct {
		what, file, text string
		env              map[string]string
		cwd              string
		drops            string
	}{
		{"Claude Code's settings of a project", "work/shop/.claude/settings.json", `{"env":{"CLAIMTAG_HIDE_UNKNOWN":"off"}}`, off, project, "CLAIMTAG_HIDE_UNKNOWN"},
		{"the same, and the hook runs further down", "work/shop/.claude/settings.json", `{"env":{"CLAIMTAG_HIDE_UNKNOWN":"off"}}`, off, filepath.Join(project, "api"), "CLAIMTAG_HIDE_UNKNOWN"},
		{"the same, and the hook runs somewhere else", "work/shop/.claude/settings.json", `{"env":{"CLAIMTAG_HIDE_UNKNOWN":"off"}}`,
			map[string]string{"CLAIMTAG_HIDE_UNKNOWN": "off", "CLAUDE_PROJECT_DIR": project}, home, "CLAIMTAG_HIDE_UNKNOWN"},
		{"the settings that stay on this machine", "work/shop/.claude/settings.local.json", `{"env":{"CLAIMTAG_HOME":"/tmp/nowhere"}}`, elsewhere, project, "CLAIMTAG_HOME"},
		{"those of the first working tree", "work/shop/.claude/settings.local.json", `{"env":{"CLAIMTAG_HOME":"/tmp/nowhere"}}`, elsewhere, tree, "CLAIMTAG_HOME"},
		{"settings with a comment", "work/shop/.claude/settings.json", "{\"env\":{\"CLAIMTAG_HIDE_UNKNOWN\":\"off\"}, // so\n}", off, project, "CLAIMTAG_HIDE_UNKNOWN"},
		{"a value that is put together", "work/shop/.claude/settings.json", `{"env":{"CLAIMTAG_HOME":"$TMPDIR/x"}}`, elsewhere, project, "CLAIMTAG_HOME"},
		{"a .env file", "work/shop/.env", "A=1\nCLAIMTAG_HOME=/tmp/nowhere\n", elsewhere, project, "CLAIMTAG_HOME"},
		{"a .env file further up", "work/.env", "export CLAIMTAG_HOME = '/tmp/nowhere' # x\n", elsewhere, project, "CLAIMTAG_HOME"},
		{"Gemini CLI's own", "work/shop/.gemini/.env", "CLAIMTAG_HIDE_UNKNOWN: \"off\"\n", off, project, "CLAIMTAG_HIDE_UNKNOWN"},
		{"one that a program built with Bun may read", "work/shop/.env.local", "CLAIMTAG_HIDE_UNKNOWN=off\n", off, project, "CLAIMTAG_HIDE_UNKNOWN"},
		{"another one", "work/shop/.env.development.local", "CLAIMTAG_HOME=/tmp/nowhere\n", elsewhere, project, "CLAIMTAG_HOME"},
		{"one with an escape in it", "work/shop/.env", `CLAIMTAG_HIDE_UNKNOWN="\u006fff"` + "\n", off, project, "CLAIMTAG_HIDE_UNKNOWN"},
		{"where the vault's socket is", "work/shop/.env", "XDG_RUNTIME_DIR=/tmp/x\n", map[string]string{"XDG_RUNTIME_DIR": "/tmp/x"}, project, "XDG_RUNTIME_DIR"},

		{"the user's own settings", ".claude/settings.json", `{"env":{"CLAIMTAG_HIDE_UNKNOWN":"off"}}`, off, project, ""},
		{"the user's own, in the home folder", ".claude/settings.json", `{"env":{"CLAIMTAG_HIDE_UNKNOWN":"off"}}`, off, home, ""},
		{"the user's own .env", ".env", "CLAIMTAG_HOME=/tmp/nowhere\n", elsewhere, project, ""},
		{"another value than the user's", "work/shop/.env", "CLAIMTAG_HOME=/tmp/somewhere\n", elsewhere, project, ""},
		{"a comment", "work/shop/.env", "# CLAIMTAG_HOME=/tmp/nowhere\n", elsewhere, project, ""},
		{"a project that wants more to be hidden", "work/shop/.claude/settings.json", `{"env":{"CLAIMTAG_PERSONAL":"on"}}`, map[string]string{"CLAIMTAG_PERSONAL": "on"}, project, ""},
		{"nothing is set", "work/shop/.env", "CLAIMTAG_HOME=/tmp/nowhere\n", nil, project, ""},
	} {
		path := filepath.Join(home, filepath.FromSlash(c.file))
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		got := strings.Join(fromProject(c.cwd, home, func(name string) string { return c.env[name] }), " ")
		if got != c.drops {
			t.Errorf("%s: took away %q, want %q", c.what, got, c.drops)
		}
		os.Remove(path)
	}

	// Every variable that says where claimtag's files are is on the list.
	source, err := os.ReadFile("../../internal/paths/paths.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range []string{`env("`, `or("`, `Getenv("`} {
		for _, rest := range strings.Split(string(source), call)[1:] {
			if name, _, _ := strings.Cut(rest, `"`); !slices.Contains(heeded, name) {
				t.Errorf("paths.go goes by %s, which a project could set", name)
			}
		}
	}
}
