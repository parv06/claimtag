//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitRunner runs git in a folder, with this test's programs on PATH, no
// settings of whoever runs the test, and this test's vault. What git and the
// hooks print is checked for originals at the end, like all other output.
func gitRunner(t *testing.T, w *world) func(dir string, args ...string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh to run a git hook")
	}
	env := append(w.env(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	for i, v := range env {
		if strings.HasPrefix(v, "PATH=") {
			env[i] = "PATH=" + binDir + string(os.PathListSeparator) + strings.TrimPrefix(v, "PATH=")
		}
	}
	return func(dir string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		w.mu.Lock()
		w.output.Write(out)
		w.mu.Unlock()
		return string(out), err
	}
}

// shapeOnly has the shape of a well-known key and is not in any vault.
var shapeOnly = "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"

// The message of a commit, and a commit that went around the first check:
// both are stopped before they leave the machine.
func TestVCSGitMessageAndPushHooks(t *testing.T) {
	w := start(t)
	w.setup()
	git := gitRunner(t, w)
	secret := fx.Secrets[0]
	base := t.TempDir()
	repo, remote := filepath.Join(base, "work"), filepath.Join(base, "remote.git")
	must := func(dir string, args ...string) string {
		t.Helper()
		out, err := git(dir, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	must(base, "init", "-q", "--bare", "-b", "main", remote)
	must(base, "init", "-q", "-b", "main", repo)
	must(repo, "remote", "add", "origin", remote)

	res := w.ok("", "", "precommit", "install", "--project", repo, "--yes")
	for _, name := range []string{"pre-commit", "commit-msg", "pre-push"} {
		file := filepath.Join(repo, ".git", "hooks", name)
		if info, err := os.Stat(file); err != nil || info.Mode().Perm()&0o100 == 0 {
			t.Fatalf("%s is missing or cannot be run: %v\n%s", name, err, res.stdout)
		}
	}
	if res := w.ok("", "", "precommit", "status", "--project", repo); strings.Count(res.stdout, "installed: ") != 3 || strings.Contains(res.stdout, "not installed") {
		t.Errorf("status:\n%s", res.stdout)
	}

	tree(t, repo, map[string]string{"README.md": "hello\n"})
	must(repo, "add", ".")
	must(repo, "commit", "-q", "-m", "first")
	must(repo, "push", "-q", "origin", "main")

	// An original in the message.
	tree(t, repo, map[string]string{"a.txt": "a\n"})
	must(repo, "add", ".")
	out, err := git(repo, "commit", "-m", "use "+secret.Value+" for the shop")
	if err == nil || !strings.Contains(out, "(commit message): holds 1 original(s): "+secret.Name) {
		t.Fatalf("a message with an original went through: %v\n%s", err, out)
	}
	if n := strings.TrimSpace(must(repo, "rev-list", "--count", "HEAD")); n != "1" {
		t.Fatalf("the stopped commit was recorded: %s commits", n)
	}
	must(repo, "commit", "-q", "-m", "second")

	// An original committed with --no-verify and taken out again in the next
	// commit: no file holds it any more, and the push would still send it.
	tree(t, repo, map[string]string{"config/app.yaml": "key: " + secret.Value + "\n"})
	must(repo, "add", ".")
	must(repo, "commit", "-q", "--no-verify", "-m", "third")
	bad := strings.TrimSpace(must(repo, "rev-parse", "HEAD"))
	tree(t, repo, map[string]string{"config/app.yaml": "key: none\n"})
	must(repo, "add", ".")
	must(repo, "commit", "-q", "-m", "fourth")
	if res := w.ok("", "", "scan", "--project", repo); !strings.Contains(res.stdout, "0 original(s)") {
		t.Errorf("the files as they are now hold no original:\n%s", res.stdout)
	}
	out, err = git(repo, "push", "origin", "main")
	if err == nil || !strings.Contains(out, "config/app.yaml (commit "+bad[:10]+"): holds 1 original(s): "+secret.Name) {
		t.Fatalf("a push with an original in its history went through: %v\n%s", err, out)
	}
	if n := strings.TrimSpace(must(remote, "rev-list", "--count", "main")); n != "1" {
		t.Fatalf("the stopped push arrived: the other side has %s commits", n)
	}

	// The same, by hand, over the whole history and over a part of it.
	res = w.run("", "", "scan", "--commits")
	if res.code == 0 {
		t.Errorf("a scan of commits outside a repository succeeded:\n%s", res.stdout)
	}
	scan := func(args ...string) (string, int) {
		cmd := exec.Command(filepath.Join(binDir, "claimtag"), append([]string{"scan"}, args...)...)
		cmd.Env, cmd.Dir = w.env(), repo
		out, _ := cmd.CombinedOutput()
		w.mu.Lock()
		w.output.Write(out)
		w.mu.Unlock()
		return string(out), cmd.ProcessState.ExitCode()
	}
	if out, code := scan("--commits"); code == 0 || !strings.Contains(out, "config/app.yaml (commit "+bad[:10]+")") || !strings.Contains(out, "4 commit(s)") {
		t.Errorf("the whole history: exit %d\n%s", code, out)
	}
	if out, code := scan("--commits", "HEAD~1..HEAD"); code != 0 || !strings.Contains(out, "1 commit(s)") {
		t.Errorf("the last commit alone is clean: exit %d\n%s", code, out)
	}
	jsonOut, _ := scan("--commits", "--json", bad+"~1.."+bad)
	var doc struct {
		Commits  int
		Findings []struct{ Path, Kind, Name, Commit string }
	}
	if err := json.Unmarshal([]byte(jsonOut[:strings.LastIndex(jsonOut, "}")+1]), &doc); err != nil || doc.Commits != 1 || len(doc.Findings) != 1 || doc.Findings[0].Commit != bad[:10] || doc.Findings[0].Kind != "original" {
		t.Errorf("as JSON: %v %+v\n%s", err, doc, jsonOut)
	}

	// The two commits become one that never held the original: it goes out.
	must(repo, "reset", "-q", "--soft", "HEAD~2")
	must(repo, "commit", "-q", "-m", "third, without the key")
	must(repo, "push", "-q", "origin", "main")
	// Deleting a branch on the other side sends nothing and is not stopped.
	must(repo, "push", "-q", "origin", "main:refs/heads/extra")
	must(repo, "push", "-q", "origin", "--delete", "extra")
	w.assertClean()
}

// A repository on a server: its hook refuses a push from a clone that has no
// hooks of its own. The server has no vault, and goes by shapes.
func TestVCSGitServerHook(t *testing.T) {
	w := start(t)
	w.setup()
	git := gitRunner(t, w)
	base := t.TempDir()
	repo, remote := filepath.Join(base, "work"), filepath.Join(base, "remote.git")
	must := func(dir string, args ...string) string {
		t.Helper()
		out, err := git(dir, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	must(base, "init", "-q", "--bare", "-b", "main", remote)
	must(base, "init", "-q", "-b", "main", repo)
	must(repo, "remote", "add", "origin", remote)
	// As on a server: another home folder, so no vault answers.
	home := t.TempDir()
	hook := "#!/bin/sh\nCLAIMTAG_HOME='" + home + "' exec claimtag scan --received >&2\n"
	if err := os.WriteFile(filepath.Join(remote, "hooks", "pre-receive"), []byte(hook), 0o755); err != nil {
		if err := os.MkdirAll(filepath.Join(remote, "hooks"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(remote, "hooks", "pre-receive"), []byte(hook), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	tree(t, repo, map[string]string{"README.md": "hello\n"})
	must(repo, "add", ".")
	must(repo, "commit", "-q", "-m", "first")
	must(repo, "push", "-q", "origin", "main")

	tree(t, repo, map[string]string{"ci.txt": "token " + shapeOnly + "\n"})
	must(repo, "add", ".")
	must(repo, "commit", "-q", "-m", "second")
	out, err := git(repo, "push", "origin", "main")
	if err == nil || !strings.Contains(out, "ci.txt (commit ") || !strings.Contains(out, "No vault answered") {
		t.Fatalf("the server took a push with a key: %v\n%s", err, out)
	}
	if strings.Contains(out, shapeOnly) {
		t.Errorf("the server's answer holds the key:\n%s", out)
	}
	if n := strings.TrimSpace(must(remote, "rev-list", "--count", "main")); n != "1" {
		t.Fatalf("the refused push arrived: %s commits", n)
	}
	// What the server has already is not looked at again.
	must(repo, "reset", "-q", "--hard", "HEAD~1")
	tree(t, repo, map[string]string{"b.txt": "b\n"})
	must(repo, "add", ".")
	must(repo, "commit", "-q", "-m", "clean")
	out = must(repo, "push", "origin", "main", "main:refs/heads/other")
	if !strings.Contains(out, "1 commit(s) and the 1 version(s)") {
		t.Errorf("a clean push:\n%s", out)
	}
	must(repo, "push", "origin", "--delete", "other")
	w.assertClean()
}

// The files the next commit would hold: what is staged as it is staged, and
// what is changed and not staged as it is on disk.
func TestVCSGitChangedFiles(t *testing.T) {
	w := start(t)
	w.setup()
	git := gitRunner(t, w)
	secret := fx.Secrets[0]
	repo := t.TempDir()
	tree(t, repo, map[string]string{"one.txt": "1\n", "two.txt": "2\n", "sub/three.txt": "3\n"})
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-q", "-m", "first"}} {
		if out, err := git(repo, args...); err != nil {
			t.Fatal(out)
		}
	}
	if res := w.ok("", "", "scan", "--changed", filepath.Join(repo, "sub")); !strings.Contains(res.stdout, "0 staged file(s) as staged, 0 changed") {
		t.Errorf("nothing changed:\n%s", res.stdout)
	}
	// Changed on disk and not staged.
	tree(t, repo, map[string]string{"two.txt": "2 " + secret.Value + "\n", "new.txt": "not tracked\n"})
	res := w.run("", "", "scan", "--changed", repo)
	if res.code == 0 || !strings.Contains(res.stdout, "two.txt: holds 1 original(s): "+secret.Name) || !strings.Contains(res.stdout, "1 file(s) that git does not track yet were not looked at") {
		t.Errorf("a change that is not staged: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	// Staged with the original, then cleaned on disk: the commit would
	// still hold it.
	git(repo, "add", "two.txt")
	tree(t, repo, map[string]string{"two.txt": "2\n"})
	if res := w.run("", "", "scan", "--changed", repo); res.code == 0 || !strings.Contains(res.stdout, "two.txt: holds 1 original(s)") {
		t.Errorf("staged with the original: exit %d\n%s", res.code, res.stdout)
	}
	// A folder under no version control.
	if res := w.run("", "", "scan", "--changed", t.TempDir()); res.code == 0 || !strings.Contains(res.stderr, "not under git, Mercurial or Subversion") {
		t.Errorf("no version control: exit %d\n%s", res.code, res.stderr)
	}
	w.assertClean()
}

// With Git LFS, git holds a pointer and LFS sends the file itself, from a
// push hook of its own. The check reads the file, comes before that hook,
// and leaves it what it needs.
func TestVCSGitLFS(t *testing.T) {
	w := start(t)
	w.setup()
	git := gitRunner(t, w)
	if _, err := exec.LookPath("git-lfs"); err != nil {
		if os.Getenv("CLAIMTAG_E2E_REQUIRE_VCS") != "" {
			t.Fatal("git-lfs is missing")
		}
		t.Skip("git-lfs is not installed; packaging/test-vcs.sh runs this in a container")
	}
	secret := fx.Secrets[0]
	base := t.TempDir()
	repo, remote := filepath.Join(base, "work"), filepath.Join(base, "remote.git")
	must := func(dir string, args ...string) string {
		t.Helper()
		out, err := git(dir, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	must(base, "init", "-q", "--bare", "-b", "main", remote)
	must(base, "init", "-q", "-b", "main", repo)
	must(repo, "remote", "add", "origin", "file://"+filepath.ToSlash(remote))
	must(repo, "lfs", "install", "--local")
	hook := filepath.Join(repo, ".git", "hooks", "pre-push")
	theirs, err := os.ReadFile(hook)
	if err != nil {
		t.Fatal(err)
	}
	w.ok("", "", "precommit", "install", "--project", repo, "--yes")
	if raw, _ := os.ReadFile(hook); !strings.Contains(string(raw), "git lfs pre-push") || !strings.Contains(string(raw), "claimtag scan --pushed") {
		t.Fatalf("the push hook:\n%s", raw)
	}
	must(repo, "lfs", "track", "*.dat")

	// A file of LFS with an original in it. git itself would record only a
	// pointer.
	tree(t, repo, map[string]string{"model.dat": "\x00\x01" + secret.Value + "\x00\n"})
	must(repo, "add", ".")
	if p := must(repo, "show", ":model.dat"); !strings.HasPrefix(p, "version https://git-lfs") {
		t.Fatalf("the file is not kept by LFS: %q", p)
	}
	out, err := git(repo, "commit", "-m", "a model")
	if err == nil || !strings.Contains(out, "model.dat: holds 1 original(s): "+secret.Name) {
		t.Fatalf("a commit with an original in a file of LFS went through: %v\n%s", err, out)
	}
	must(repo, "commit", "-q", "--no-verify", "-m", "a model")
	out, err = git(repo, "push", "origin", "main")
	if err == nil || !strings.Contains(out, "model.dat (commit ") {
		t.Fatalf("a push with an original in a file of LFS went through: %v\n%s", err, out)
	}
	stored := func() (n int) {
		filepath.WalkDir(filepath.Join(remote, "lfs", "objects"), func(_ string, e os.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				n++
			}
			return nil
		})
		return n
	}
	if n := stored(); n != 0 {
		t.Fatalf("the stopped push sent %d file(s) of LFS", n)
	}

	// A clean one goes out, and LFS sends its file: it got its input.
	must(repo, "update-ref", "-d", "HEAD")
	tree(t, repo, map[string]string{"model.dat": "\x00\x01clean\x00\n"})
	must(repo, "add", ".")
	must(repo, "commit", "-q", "-m", "a clean model")
	must(repo, "push", "-q", "origin", "main")
	if n := stored(); n != 1 {
		t.Errorf("after a clean push the other side has %d file(s) of LFS, not 1", n)
	}

	w.ok("", "", "precommit", "uninstall", "--project", repo, "--yes")
	if raw, _ := os.ReadFile(hook); string(raw) != string(theirs) {
		t.Errorf("after uninstall the hook of LFS is\n%s\nit was\n%s", raw, theirs)
	}
	w.assertClean()
}
