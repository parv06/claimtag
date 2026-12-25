//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The git hook: installed after a yes, it stops a real 'git commit' that
// holds a secret, lets a clean one through, and comes out again.
func TestPrecommitHook(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh to run a git hook")
	}
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]
	repo := t.TempDir()
	// git runs the hook, and the hook runs 'claimtag': it has to be on PATH
	// and has to find this test's vault.
	env := append(w.env(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	for i, v := range env {
		if strings.HasPrefix(v, "PATH=") {
			env[i] = "PATH=" + binDir + string(os.PathListSeparator) + strings.TrimPrefix(v, "PATH=")
		}
	}
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		w.mu.Lock()
		w.output.Write(out) // what the hook printed is checked for originals too
		w.mu.Unlock()
		return string(out), err
	}
	if out, err := git("init", "-q"); err != nil {
		t.Fatal(out)
	}

	// Nothing is written without a yes.
	hook := filepath.Join(repo, ".git", "hooks", "pre-commit")
	res := w.ok("", "", "precommit", "install", "--project", repo)
	if _, err := os.Stat(hook); err == nil || !strings.Contains(res.stdout, "Nothing was written") || !strings.Contains(res.stdout, "claimtag scan --staged") {
		t.Fatalf("install without a yes: %s", res.stdout)
	}
	w.ok("", "", "precommit", "install", "--project", repo, "--yes")
	if info, err := os.Stat(hook); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("the hook is missing or cannot be run: %v", err)
	}
	if res := w.ok("", "", "precommit", "status", "--project", repo); !strings.HasPrefix(res.stdout, "installed") {
		t.Errorf("status: %s", res.stdout)
	}

	// A clean commit goes through.
	tree(t, repo, map[string]string{"README.md": "hello\n"})
	git("add", ".")
	if out, err := git("commit", "-q", "-m", "first"); err != nil {
		t.Fatalf("a clean commit was stopped: %s", out)
	}
	// A commit with an original is stopped, and nothing is recorded.
	tree(t, repo, map[string]string{"config.yaml": "key: " + secret.Value + "\n"})
	git("add", ".")
	out, err := git("commit", "-q", "-m", "second")
	if err == nil || !strings.Contains(out, "config.yaml: holds 1 original(s): "+secret.Name) {
		t.Fatalf("a commit with an original went through: %v\n%s", err, out)
	}
	if log, _ := git("log", "--oneline"); strings.Count(strings.TrimSpace(log), "\n") != 0 {
		t.Fatalf("the stopped commit was recorded:\n%s", log)
	}
	// With the mask in its place the commit goes through.
	w.ok("", "", "mask-file", filepath.Join(repo, "config.yaml"))
	git("add", ".")
	if out, err := git("commit", "-q", "-m", "second"); err != nil {
		t.Fatalf("a commit with a mask was stopped: %s", out)
	}

	// An existing hook keeps its lines; claimtag's come out again cleanly.
	w.ok("", "", "precommit", "uninstall", "--project", repo, "--yes")
	if _, err := os.Stat(hook); err == nil {
		t.Fatal("uninstall left the hook file behind")
	}
	mine := "#!/bin/sh\necho my-own-hook\n"
	os.WriteFile(hook, []byte(mine), 0o755)
	w.ok("", "", "precommit", "install", "--project", repo, "--yes")
	tree(t, repo, map[string]string{"more.txt": "more\n"})
	git("add", ".")
	if out, err := git("commit", "-m", "third"); err != nil || !strings.Contains(out, "my-own-hook") {
		t.Fatalf("the hook that was there no longer runs: %v\n%s", err, out)
	}
	w.ok("", "", "precommit", "uninstall", "--project", repo, "--yes")
	if after, _ := os.ReadFile(hook); string(after) != mine {
		t.Errorf("uninstall did not give the old hook back:\n%s", after)
	}
	w.assertClean()
}
