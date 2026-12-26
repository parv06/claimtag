//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tools runs programs of a version-control system with this test's programs
// on PATH, this test's vault and no settings of whoever runs the test. The
// test is skipped where a program is missing; packaging/test-vcs.sh has them
// all, and says so with CLAIMTAG_E2E_REQUIRE_VCS.
func tools(t *testing.T, w *world, names ...string) func(dir string, name string, args ...string) (string, error) {
	t.Helper()
	for _, name := range names {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("CLAIMTAG_E2E_REQUIRE_VCS") != "" {
				t.Fatalf("%s is missing", name)
			}
			t.Skip(name + " is not installed; packaging/test-vcs.sh runs this in a container")
		}
	}
	env := append(w.env(), "HGRCPATH=", "HGUSER=Test <test@example.invalid>")
	for i, v := range env {
		if strings.HasPrefix(v, "PATH=") {
			env[i] = "PATH=" + binDir + string(os.PathListSeparator) + strings.TrimPrefix(v, "PATH=")
		}
	}
	return func(dir, name string, args ...string) (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.CombinedOutput()
		w.mu.Lock()
		w.output.Write(out)
		w.mu.Unlock()
		return string(out), err
	}
}

// A repository of Mercurial: the hook sees what a commit holds, and the
// commit is taken back when that is a secret.
func TestVCSMercurial(t *testing.T) {
	w := start(t)
	w.setup()
	run := tools(t, w, "hg")
	secret := fx.Secrets[0]
	repo := filepath.Join(t.TempDir(), "work")
	must := func(args ...string) string {
		t.Helper()
		out, err := run(repo, "hg", args...)
		if err != nil {
			t.Fatalf("hg %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	count := func() string { return strings.TrimSpace(must("log", "--template", "x")) }
	if out, err := run(t.TempDir(), "hg", "init", repo); err != nil {
		t.Fatal(out)
	}
	hgrc := filepath.Join(repo, ".hg", "hgrc")
	own := "[ui]\nmerge = internal:merge\n"
	if err := os.WriteFile(hgrc, []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}

	if res := w.ok("", "", "precommit", "status", "--project", repo); !strings.HasPrefix(res.stdout, "not installed: "+hgrc) {
		t.Errorf("status before:\n%s", res.stdout)
	}
	if res := w.ok("", "", "precommit", "install", "--project", repo); !strings.Contains(res.stdout, "Nothing was written") || !strings.Contains(res.stdout, "claimtag scan --hg-commit") {
		t.Errorf("without a yes:\n%s", res.stdout)
	}
	if raw, _ := os.ReadFile(hgrc); string(raw) != own {
		t.Fatalf("written without a yes:\n%s", raw)
	}
	w.ok("", "", "precommit", "install", "--project", repo, "--yes")
	if res := w.ok("", "", "precommit", "status", "--project", repo); !strings.HasPrefix(res.stdout, "installed: ") {
		t.Errorf("status after:\n%s", res.stdout)
	}
	if res := w.run("", "", "precommit", "install", "--project", repo, "--hooks", "pre-push"); res.code == 0 || !strings.Contains(res.stderr, "--hooks is for git") {
		t.Errorf("--hooks in a Mercurial repository: %d %s", res.code, res.stderr)
	}

	tree(t, repo, map[string]string{"README.md": "hello\n", "sub/a b.txt": "a\n", "sub/ä.txt": "ä\n"})
	must("add")
	must("commit", "-m", "first")
	if count() != "x" {
		t.Fatalf("a clean commit was not recorded")
	}

	// An original in one of several files.
	files := map[string]string{"config/app.yaml": "key: " + secret.Value + "\n", "bin/data.bin": "\x00\x01" + secret.Value + "\x00"}
	for _, n := range []string{"1", "2", "3", "4", "5", "6"} {
		files["many/file number "+n+".txt"] = "nothing here\n"
	}
	tree(t, repo, files)
	must("add")
	out, err := run(repo, "hg", "commit", "-m", "second")
	if err == nil || !strings.Contains(out, "config/app.yaml: holds 1 original(s): "+secret.Name) || !strings.Contains(out, "bin/data.bin: holds 1 original(s): "+secret.Name) {
		t.Fatalf("a commit with an original went through: %v\n%s", err, out)
	}
	if count() != "x" {
		t.Fatal("the stopped commit was recorded")
	}
	// Only a chosen file goes into the commit, and that one is clean: the
	// original in the others does not stop it.
	must("commit", "-m", "second, one file", "many/file number 1.txt")

	// The message.
	out, err = run(repo, "hg", "commit", "-m", "use "+secret.Value, "many/file number 2.txt")
	if err == nil || !strings.Contains(out, "(commit message): holds 1 original(s): "+secret.Name) {
		t.Fatalf("a message with an original went through: %v\n%s", err, out)
	}
	if count() != "xx" {
		t.Fatalf("recorded: %s", count())
	}

	// By hand, before the commit: the files as they are on disk.
	res := w.run("", "", "scan", "--changed", repo)
	if res.code == 0 || !strings.Contains(res.stdout, "config/app.yaml: holds 1 original(s)") || !strings.Contains(res.stdout, "Mercurial, ") {
		t.Errorf("--changed: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	tree(t, repo, map[string]string{"config/app.yaml": "key: none\n", "bin/data.bin": "\x00\x01\x00"})
	must("commit", "-m", "third")
	if res := w.ok("", "", "scan", "--changed", repo); !strings.Contains(res.stdout, "0 modified or added file(s)") {
		t.Errorf("--changed after the commit:\n%s", res.stdout)
	}
	// Its exit status speaks for the whole machine, not only for this.
	if res := w.run("", "", "doctor", "--project", repo); !strings.Contains(res.stdout, "commits are checked by a Mercurial hook") {
		t.Errorf("doctor:\n%s", res.stdout)
	}

	// The way around it, which nobody can close on this side.
	tree(t, repo, map[string]string{"config/app.yaml": "key: " + shapeOnly + "\n"})
	if out, err := run(repo, "hg", "commit", "-m", "x"); err == nil {
		t.Errorf("a key by its shape went through:\n%s", out)
	}
	must("commit", "-m", "around it", "--config", "hooks.pretxncommit.claimtag=")

	w.ok("", "", "precommit", "uninstall", "--project", repo, "--yes")
	if raw, _ := os.ReadFile(hgrc); string(raw) != own {
		t.Errorf("after uninstall the settings are\n%s", raw)
	}
	w.assertClean()
}

// A repository of Subversion: a server's hook, and the check by hand on the
// other side.
func TestVCSSubversion(t *testing.T) {
	w := start(t)
	w.setup()
	run := tools(t, w, "svn", "svnadmin", "svnlook")
	secret := fx.Secrets[0]
	base := t.TempDir()
	repo, wc := filepath.Join(base, "server repo"), filepath.Join(base, "work")
	svn := func(args ...string) (string, error) {
		return run(base, "svn", append([]string{"--non-interactive", "--config-dir", filepath.Join(base, "conf")}, args...)...)
	}
	must := func(out string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return out
	}
	must(run(base, "svnadmin", "create", repo))
	must(svn("checkout", "file://"+filepath.ToSlash(repo), wc))

	// The hook as it is shipped, with this test's folder in its PATH.
	raw, err := os.ReadFile(filepath.Join("..", "packaging", "vcs", "svn-pre-commit"))
	if err != nil {
		t.Fatal(err)
	}
	hook := strings.Replace(string(raw), "PATH=/usr/local/bin", "PATH='"+binDir+"':/usr/local/bin", 1)
	hook = strings.Replace(hook, `"$1" "$2"`, `--exclude 'trunk/testdata/*' "$1" "$2"`, 1)
	if hook == string(raw) || os.WriteFile(filepath.Join(repo, "hooks", "pre-commit"), []byte(hook), 0o755) != nil {
		t.Fatal("the hook could not be set up")
	}

	tree(t, wc, map[string]string{"trunk/README.md": "hello\n", "trunk/a b.txt": "a\n", "trunk/ä@1.txt": "ä\n"})
	must(svn("add", filepath.Join(wc, "trunk")))
	must(svn("commit", "-m", "first", wc))

	// The server goes by shapes: it has no vault.
	tree(t, wc, map[string]string{"trunk/a b.txt": "a " + shapeOnly + "\n", "trunk/ä@1.txt": "ä " + shapeOnly + "\n"})
	out, err := svn("commit", "-m", "second", wc)
	if err == nil || !strings.Contains(out, "trunk/a b.txt:1: ") || !strings.Contains(out, "trunk/ä@1.txt:1: ") || !strings.Contains(out, "No vault answered") {
		t.Fatalf("the server took a commit with a key: %v\n%s", err, out)
	}
	if strings.Contains(out, shapeOnly) {
		t.Errorf("the server's answer holds the key:\n%s", out)
	}
	out, err = svn("commit", "-m", "token "+shapeOnly, filepath.Join(wc, "trunk", "README.md"))
	if err != nil {
		t.Errorf("nothing changed in that file, so nothing is committed: %v\n%s", err, out)
	}
	tree(t, wc, map[string]string{"trunk/README.md": "hello again\n"})
	out, err = svn("commit", "-m", "token "+shapeOnly, filepath.Join(wc, "trunk", "README.md"))
	if err == nil || !strings.Contains(out, "(commit message):1: ") {
		t.Fatalf("the server took a message with a key: %v\n%s", err, out)
	}
	must(svn("commit", "-m", "clean", filepath.Join(wc, "trunk", "README.md")))
	// A folder that the server's hook leaves alone.
	tree(t, wc, map[string]string{"trunk/testdata/keys.txt": shapeOnly + "\n"})
	must(svn("add", filepath.Join(wc, "trunk", "testdata")))
	must(svn("commit", "-m", "test data", filepath.Join(wc, "trunk", "testdata")))

	// On this side there is a vault, and no hook: the check is a command.
	tree(t, wc, map[string]string{"trunk/a b.txt": "a " + secret.Value + "\n", "trunk/ä@1.txt": "ä\n", "trunk/new.txt": "not added\n"})
	res := w.run("", "", "scan", "--changed", wc)
	if res.code == 0 || !strings.Contains(res.stdout, "trunk/a b.txt: holds 1 original(s): "+secret.Name) || !strings.Contains(res.stdout, "Subversion, ") {
		t.Errorf("--changed: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	res = w.run("", "", "precommit", "install", "--project", wc, "--yes")
	if res.code == 0 || !strings.Contains(res.stderr, "claimtag scan --changed && svn commit") {
		t.Errorf("precommit install in a working copy: exit %d\n%s", res.code, res.stderr)
	}
	tree(t, wc, map[string]string{"trunk/a b.txt": "a\n"})
	must(svn("revert", filepath.Join(wc, "trunk", "ä@1.txt")+"@"))
	w.ok("", "", "scan", "--changed", wc)

	// TortoiseSVN's hook, called the way its documentation says.
	tree(t, wc, map[string]string{"trunk/a b.txt": "a " + secret.Value + "\n"})
	paths, message := filepath.Join(base, "paths.txt"), filepath.Join(base, "message.txt")
	put := func(file, content string) {
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(paths, filepath.Join(wc, "trunk", "README.md")+"\r\n"+filepath.Join(wc, "trunk", "deleted.txt")+"\r\n")
	put(message, "clean\n")
	w.ok("", "", "scan", "--tortoise-svn", paths, "0", message, wc)
	put(paths, filepath.Join(wc, "trunk", "a b.txt")+"\n")
	if res := w.run("", "", "scan", "--tortoise-svn", paths, "0", message, wc); res.code == 0 || !strings.Contains(res.stdout, "trunk/a b.txt: holds 1 original(s)") {
		t.Errorf("TortoiseSVN, a file: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	put(paths, filepath.Join(wc, "trunk")+"\n")
	if res := w.run("", "", "scan", "--tortoise-svn", paths, "3", message, wc); res.code == 0 || !strings.Contains(res.stdout, "trunk/a b.txt: holds 1 original(s)") {
		t.Errorf("TortoiseSVN, a whole folder: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	put(paths, filepath.Join(wc, "trunk", "README.md")+"\n")
	put(message, "use "+secret.Value+"\n")
	if res := w.run("", "", "scan", "--tortoise-svn", paths, "0", message, wc); res.code == 0 || !strings.Contains(res.stdout, "(commit message): holds 1 original(s)") {
		t.Errorf("TortoiseSVN, the message: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	w.assertClean()
}
