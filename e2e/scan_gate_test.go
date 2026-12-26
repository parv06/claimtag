//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"
)

// gateReport is the part of the JSON report these tests read on top of
// what scanReport holds.
type gateReport struct {
	scanReport
	Ignored []string
}

func readGate(t *testing.T, res result) gateReport {
	t.Helper()
	var r gateReport
	if err := json.Unmarshal([]byte(res.stdout), &r); err != nil {
		t.Fatalf("the report is not JSON: %v\n%s", err, res.stdout)
	}
	if err := json.Unmarshal([]byte(res.stdout), &r.scanReport); err != nil {
		t.Fatal(err)
	}
	return r
}

// newRepo makes an empty repository and returns a function that runs git in it.
func newRepo(t *testing.T, w *world) (string, func(args ...string) string) {
	t.Helper()
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid"}, args...)...)
		cmd.Env = append(w.env(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	return repo, git
}

// largeLines returns more than 8 MiB of text in lines of 100 bytes. plant
// gives the text of some lines, by their number.
func largeLines(plant map[int]string) string {
	var b strings.Builder
	for n := 1; n <= 95000; n++ {
		line := plant[n]
		if line == "" {
			line = "nothing on this line"
		}
		b.WriteString(line + strings.Repeat(".", 99-len(line)) + "\n")
	}
	return b.String()
}

// The scan that a commit waits for leaves no staged file out: not one that
// the ignore file names, not one that is not text, not a large one.
func TestScanStagedLeavesNothingOut(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000" // the shape of a token; not in the vault

	t.Run("a file that the ignore file names", func(t *testing.T) {
		repo, git := newRepo(t, w)
		tree(t, repo, map[string]string{
			".claimtagignore":   "fixtures/\n*.snap\n",
			"fixtures/keys.txt": token + "\n",                 // a shape: set aside
			"fixtures/real.txt": "key=" + secret.Value + "\n", // an original: reported all the same
			"ui.snap":           "nothing\n",
			"README.md":         "hello\n",
		})
		git("add", ".")
		res := w.run("", "", "scan", "--staged", repo, "--json")
		r := readGate(t, res)
		if res.code == 0 || len(r.Findings) != 1 || !r.has("fixtures/real.txt", "original", secret.Name, 1) {
			t.Fatalf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
		if strings.Join(r.Ignored, " ") != "fixtures/keys.txt fixtures/real.txt ui.snap" {
			t.Errorf("the paths that were set aside: %v", r.Ignored)
		}
		if r.Files != 2 { // .claimtagignore and README.md
			t.Errorf("%d files checked in full, want 2", r.Files)
		}
		assertNoOriginal(t, "the report", []byte(res.stdout+res.stderr))
		// The report for people names what was set aside.
		res = w.run("", "", "scan", "--staged", repo)
		if !strings.Contains(res.stderr, "set aside by .claimtagignore or --exclude: fixtures/keys.txt, fixtures/real.txt, ui.snap.") ||
			!strings.Contains(res.stderr, "still compared with the originals the vault knows") ||
			!strings.Contains(res.stdout, "fixtures/real.txt: holds 1 original(s): "+secret.Name) {
			t.Errorf("the report for people:\n%s%s", res.stdout, res.stderr)
		}
		// --exclude is the same list.
		git("rm", "-q", "--cached", "fixtures/real.txt")
		tree(t, repo, map[string]string{"deploy.sh": "TOKEN=" + token + "\n", "notes.txt": "key=" + secret.Value + "\n"})
		git("add", "deploy.sh", "notes.txt")
		res = w.run("", "", "scan", "--staged", repo, "--json", "--exclude", "deploy.sh", "--exclude", "notes.txt")
		r = readGate(t, res)
		if res.code == 0 || len(r.Findings) != 1 || !r.has("notes.txt", "original", secret.Name, 1) {
			t.Errorf("--exclude: exit %d\n%s", res.code, res.stdout)
		}
	})

	t.Run("a file that is not text", func(t *testing.T) {
		repo, git := newRepo(t, w)
		var wide []byte // UTF-16, as PowerShell writes a file
		for _, u := range utf16.Encode([]rune("key=" + secret.Value + "\r\n")) {
			wide = append(wide, byte(u), byte(u>>8))
		}
		tree(t, repo, map[string]string{
			"logo.png":   "\x89PNG\x00\x00\x01\x02" + strings.Repeat("\xfe\x00\x7f", 500) + secret.Value + "\x00\x00",
			"db.sqlite3": "SQLite format 3\x00" + strings.Repeat("\x00", 100) + token + "\x00", // a shape is found in such a file, too
			"out.txt":    "\xff\xfe" + string(wide),
			"empty.bin":  "\x00\x00\x00\x00",
		})
		git("add", ".")
		res := w.run("", "", "scan", "--staged", repo, "--json")
		r := readGate(t, res)
		if res.code == 0 || len(r.Findings) != 3 || !r.has("logo.png", "original", secret.Name, 0) || !r.has("out.txt", "original", secret.Name, 0) ||
			!r.has("db.sqlite3", "key-shape", "GitHub token", 1) {
			t.Fatalf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
		for _, f := range r.Findings {
			if f.Path == "out.txt" && f.Form != "utf16" {
				t.Errorf("the wide text was found as %q", f.Form)
			}
		}
		if r.Files != 4 || len(r.Skipped) != 0 {
			t.Errorf("files %d, skipped %v", r.Files, r.Skipped)
		}
		assertNoOriginal(t, "the report", []byte(res.stdout+res.stderr))
		// Without the two originals and the token the commit passes.
		git("rm", "-q", "--cached", "logo.png", "out.txt")
		if res := w.run("", "", "scan", "--staged", repo, "--strict"); res.code == 0 || !strings.Contains(res.stderr, "db.sqlite3:1: warning: looks like a GitHub token") {
			t.Errorf("a token in a database: exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
		git("rm", "-q", "--cached", "db.sqlite3")
		if res := w.run("", "", "scan", "--staged", repo, "--strict"); res.code != 0 {
			t.Errorf("files that are not text and hold no original: exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
	})

	t.Run("a file over 8 MiB", func(t *testing.T) {
		repo, git := newRepo(t, w)
		// The first piece of 4 MiB ends four bytes into line 41,944: the
		// original lies across that border.
		tree(t, repo, map[string]string{"dump.sql": largeLines(map[int]string{
			5:     "k=" + secret.Value,
			6:     "k=" + secret.Value + " claimtag:allow", // the word allows a shape, never an original
			41944: "k=" + secret.Value,
			90001: "t=" + token,
			90002: "t=" + token + " claimtag:allow",
		})})
		git("add", ".")
		res := w.run("", "", "scan", "--staged", repo, "--json")
		r := readGate(t, res)
		if res.code == 0 || len(r.Findings) != 4 || !r.has("dump.sql", "original", secret.Name, 5) || !r.has("dump.sql", "original", secret.Name, 6) ||
			!r.has("dump.sql", "original", secret.Name, 41944) || !r.has("dump.sql", "key-shape", "GitHub token", 90001) {
			t.Fatalf("exit %d, %d findings\n%.2000s%s", res.code, len(r.Findings), res.stdout, res.stderr)
		}
		if r.Files != 1 || len(r.Skipped) != 0 {
			t.Errorf("files %d, skipped %v", r.Files, r.Skipped)
		}
		assertNoOriginal(t, "the report", []byte(res.stdout+res.stderr))

		// Not text, and large: compared with the vault from end to end.
		repo, git = newRepo(t, w)
		big := "\x00\x01\x02" + strings.Repeat("\xfe\x00\x7f\x10", 9<<18) + secret.Value + strings.Repeat("\x00", 1000)
		tree(t, repo, map[string]string{"backup.tar": big})
		git("add", ".")
		res = w.run("", "", "scan", "--staged", repo, "--json")
		r = readGate(t, res)
		if res.code == 0 || len(r.Findings) != 1 || !r.has("backup.tar", "original", secret.Name, 0) {
			t.Fatalf("a large file that is not text: exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
		// A walk through the folder lists such a file and does not read it.
		res = w.run("", "", "scan", "--project", repo, "--json")
		r = readGate(t, res)
		if res.code != 0 || len(r.Findings) != 0 || len(r.Skipped) != 1 || !strings.Contains(r.Skipped[0], "backup.tar: not text, and larger than 8 MiB") {
			t.Errorf("--project on a large file that is not text: exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
	})

	t.Run("a file that takes the place of a link", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("needs symbolic links")
		}
		repo, git := newRepo(t, w)
		tree(t, repo, map[string]string{"README.md": "hello\n"})
		if err := os.Symlink("README.md", filepath.Join(repo, "conf")); err != nil {
			t.Fatal(err)
		}
		git("add", ".")
		git("commit", "-q", "-m", "one")
		os.Remove(filepath.Join(repo, "conf"))
		tree(t, repo, map[string]string{"conf": "key=" + secret.Value + "\n"})
		git("add", "conf")
		res := w.run("", "", "scan", "--staged", repo)
		if res.code == 0 || !strings.Contains(res.stdout, "conf: holds 1 original(s): "+secret.Name) {
			t.Fatalf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
	})

	t.Run("another repository inside this one", func(t *testing.T) {
		repo, git := newRepo(t, w)
		tree(t, repo, map[string]string{"README.md": "hello\n"})
		git("add", ".")
		git("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1234567890", 4)+",vendor/lib")
		res := w.run("", "", "scan", "--staged", repo, "--json")
		r := readGate(t, res)
		if res.code != 0 || r.Files != 1 || len(r.Skipped) != 0 || len(r.Findings) != 0 {
			t.Errorf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
	})

	t.Run("a staged file that cannot be read", func(t *testing.T) {
		repo, git := newRepo(t, w)
		tree(t, repo, map[string]string{"README.md": "hello\n", "gone.txt": "this text is staged and then lost\n", "deploy.sh": "TOKEN=" + token + "\n"})
		git("add", "README.md", "gone.txt")
		id := git("rev-parse", ":gone.txt")
		if err := os.Remove(filepath.Join(repo, ".git", "objects", id[:2], id[2:])); err != nil {
			t.Fatal(err)
		}
		res := w.run("", "", "scan", "--staged", repo)
		if res.code == 0 || !strings.Contains(res.stderr, "skipped gone.txt: git cat-file") || !strings.Contains(res.stderr, "1 staged file(s) could not be checked") {
			t.Fatalf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
		if !strings.Contains(res.stdout, "1 file(s) checked") {
			t.Errorf("the other staged file was not checked:\n%s", res.stdout)
		}
		// The finding in another file is still reported, and named first.
		git("add", "deploy.sh")
		res = w.run("", "", "scan", "--staged", repo, "--json")
		r := readGate(t, res)
		if res.code == 0 || !r.has("deploy.sh", "key-shape", "GitHub token", 1) || len(r.Skipped) != 1 {
			t.Errorf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
	})
	w.assertClean()
}

// With a locked vault no original can be recognised, and the report says
// so. Shapes are still found, in a large file as in a small one.
func TestScanStagedWithALockedVault(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	w := start(t)
	w.setup()
	w.ok("", "", "lock")
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	repo, git := newRepo(t, w)
	tree(t, repo, map[string]string{
		"dump.sql":  largeLines(map[int]string{41944: "t=" + token}),
		"logo.png":  "\x89PNG\x00\x00\x01\x02",
		"README.md": "hello\n",
	})
	git("add", ".")
	res := w.run("", "", "scan", "--staged", repo, "--json")
	r := readGate(t, res)
	if res.code == 0 || r.Vault != "locked" || len(r.Findings) != 1 || !r.has("dump.sql", "key-shape", "GitHub token", 41944) {
		t.Fatalf("exit %d\n%.2000s%s", res.code, res.stdout, res.stderr)
	}
	if r.Files != 3 || len(r.Skipped) != 0 { // shapes are looked for in the picture, too
		t.Errorf("files %d, skipped %v", r.Files, r.Skipped)
	}
	git("rm", "-q", "--cached", "dump.sql")
	res = w.run("", "", "scan", "--staged", repo)
	if res.code != 0 || !strings.Contains(res.stderr, "The vault is locked") {
		t.Errorf("clean files with a locked vault: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	if res := w.run("", "", "scan", "--staged", repo, "--require-vault"); res.code == 0 {
		t.Error("--require-vault passed with a locked vault")
	}
	// A walk through the folder compares nothing with a locked vault, so
	// a large file that is not text is not one it failed to compare.
	tree(t, repo, map[string]string{"backup.tar": "\x00\x01" + strings.Repeat("\xfe\x00\x7f\x10", 9<<18)})
	res = w.run("", "", "scan", "--project", repo, "--json")
	r = readGate(t, res)
	if len(r.Skipped) != 0 || !r.has("dump.sql", "key-shape", "GitHub token", 41944) {
		t.Errorf("--project with a locked vault: skipped %v\n%.1000s", r.Skipped, res.stdout)
	}
	w.assertClean()
}

// A walk through a folder: named by a link, with files that are set aside
// and files that are not text.
func TestScanProjectThroughALinkAndPastTheIgnoreFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symbolic links and a file name with a control character")
	}
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	proj := t.TempDir()
	tree(t, proj, map[string]string{
		".claimtagignore":      "*.snap\nvendor/\n",
		"ui.snap":              "key=" + secret.Value + "\n" + token + "\n", // set aside: the original is reported, the shape is not
		"vendor/lib/keys.txt":  "key=" + secret.Value + "\n",                // a folder that is set aside is not walked
		"data/app.db":          "SQLite format 3\x00\x00\x00" + secret.Value + "\x00",
		"src/app.py":           "print('hello')\n",
		"a\x1b[2K\x1b[1Ab.txt": "TOKEN=" + token + "\n", // a name that would clear the line above it in a terminal
	})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(proj, link); err != nil {
		t.Fatal(err)
	}
	res := w.run("", "", "scan", "--project", link, "--json")
	r := readGate(t, res)
	if res.code == 0 || len(r.Findings) != 3 || !r.has("ui.snap", "original", secret.Name, 1) || !r.has("data/app.db", "original", secret.Name, 0) ||
		!r.has("a\x1b[2K\x1b[1Ab.txt", "key-shape", "GitHub token", 1) {
		t.Fatalf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	if strings.Join(r.Ignored, " ") != "ui.snap vendor/" {
		t.Errorf("the paths that were set aside: %v", r.Ignored)
	}
	if r.Files != 4 { // .claimtagignore, data/app.db, src/app.py and the file with the odd name
		t.Errorf("%d files checked, want 4", r.Files)
	}
	assertNoOriginal(t, "the report", []byte(res.stdout+res.stderr))
	// The report for people never passes a control character on.
	res = w.run("", "", "scan", "--project", link)
	if bytes.ContainsAny([]byte(res.stdout+res.stderr), "\x1b\x07\x08\r") {
		t.Errorf("the report passes a control character from a file name to the terminal: %q", res.stdout+res.stderr)
	}
	if !strings.Contains(res.stderr, "a?[2K?[1Ab.txt:1: warning:") || !strings.Contains(res.stderr, "set aside by .claimtagignore or --exclude: ui.snap, vendor/.") {
		t.Errorf("the report for people:\n%s%s", res.stdout, res.stderr)
	}
	w.assertClean()
}
