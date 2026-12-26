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

// tree writes files below dir; each name uses forward slashes.
func tree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

type scanReport struct {
	Vault    string
	Files    int
	Skipped  []string
	Findings []struct {
		Path, Kind, What, Form string
		Line                   int
		Tool                   string `json:"ai_tool"`
	}
}

func (r scanReport) has(path, kind, what string, line int) bool {
	for _, f := range r.Findings {
		if f.Path == path && f.Kind == kind && strings.Contains(f.What, what) && (line == 0 || f.Line == line) {
			return true
		}
	}
	return false
}

func readReport(t *testing.T, res result) scanReport {
	t.Helper()
	var r scanReport
	if err := json.Unmarshal([]byte(res.stdout), &r); err != nil {
		t.Fatalf("the report is not JSON: %v\n%s", err, res.stdout)
	}
	return r
}

// A whole project: every text file is looked at, with the three kinds of
// finding, the files AI tools write, the ignore file and the allow word.
func TestScanProject(t *testing.T) {
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000" // the shape of a token; not in the vault
	proj := t.TempDir()
	tree(t, proj, map[string]string{
		"src/app.py":                  "print('hello')\n# nothing here\n",
		"config/prod.yaml":            "name: shop\nkey: " + secret.Value + "\n",
		".env":                        "APP_NAME=shop\nDB_PASSWORD=aB3dE6gH9jK2mN5p\nAUTH_URL=https://login.internal/oauth\nDATABASE_URL=postgres://app:Zx9-long-real-pass@db.internal/shop\n",
		".env.example":                "DB_PASSWORD=aB3dE6gH9jK2mN5p\n",
		".claude/settings.local.json": `{"permissions":{"allow":["Bash(curl -H 'Authorization: Bearer ` + token + `' https://api.example.com)"]}}` + "\n",
		"docs/guide.md":               "Use a token such as " + token + " <!-- claimtag:allow -->\n",
		"fixtures/keys.txt":           token + "\n",
		"node_modules/pkg/index.js":   "const k = '" + token + "'\n",
		".git/config":                 "[remote]\n\turl = https://x:" + token + "@example.com/r.git\n",
		"bin/tool":                    "\x7fELF\x00\x00" + token,
		".claimtagignore":             "# fake values for tests\nfixtures/\n",
	})
	res := w.run("", "", "scan", "--project", proj, "--json")
	if res.code == 0 {
		t.Fatal("a project that holds an original passed")
	}
	assertNoOriginal(t, "the report", []byte(res.stdout+res.stderr))
	if strings.Contains(res.stdout+res.stderr, token) || strings.Contains(res.stdout, "aB3dE6gH9jK2mN5p") {
		t.Fatal("the report repeats a string it found")
	}
	r := readReport(t, res)
	if r.Vault != "unlocked" {
		t.Errorf("vault: %q", r.Vault)
	}
	for _, want := range []struct {
		path, kind, what string
		line             int
	}{
		{"config/prod.yaml", "original", secret.Name, 2},
		{".env", "secret-name", "DB_PASSWORD", 2},
		{".env", "secret-name", "DATABASE_URL (a password inside an address)", 4},
		{".claude/settings.local.json", "key-shape", "GitHub token", 1},
		{"bin/tool", "key-shape", "GitHub token", 1},
	} {
		if !r.has(want.path, want.kind, want.what, want.line) {
			t.Errorf("missing: %s line %d, %s %s\n%s", want.path, want.line, want.kind, want.what, res.stdout)
		}
	}
	for _, f := range r.Findings {
		switch {
		case f.Path == ".claude/settings.local.json" && f.Tool != "Claude Code":
			t.Errorf("the tool's file is not marked as such: %+v", f)
		case f.Path == ".env.example", f.Path == "docs/guide.md", strings.HasPrefix(f.Path, "fixtures/"),
			strings.HasPrefix(f.Path, "node_modules/"), strings.HasPrefix(f.Path, ".git/"), f.Path == "src/app.py":
			t.Errorf("a finding where none belongs: %+v", f)
		case f.Path == ".env" && (f.What == "APP_NAME" || f.What == "AUTH_URL"):
			t.Errorf("a name that holds no secret was reported: %+v", f)
		}
	}
	if len(r.Findings) != 5 {
		t.Errorf("%d findings, want 5:\n%s", len(r.Findings), res.stdout)
	}

	// The report for people: the same findings, a count, and a note on the tool's file.
	res = w.run("", "", "scan", "--project", proj)
	if !strings.Contains(res.stdout, "config/prod.yaml: holds 1 original(s): "+secret.Name) ||
		!strings.Contains(res.stderr, ".env:2: warning:") || !strings.Contains(res.stderr, "Claude Code writes this file") ||
		!strings.Contains(res.stdout, "1 original(s), 4 string(s) that look like secrets") {
		t.Errorf("the report for people:\n%s%s", res.stdout, res.stderr)
	}
	// SARIF for a code scanning service.
	res = w.run("", "", "scan", "--project", proj, "--sarif")
	var sarif struct {
		Runs []struct{ Results []struct{ RuleID string } }
	}
	if err := json.Unmarshal([]byte(res.stdout), &sarif); err != nil || len(sarif.Runs) != 1 || len(sarif.Runs[0].Results) != 5 {
		t.Errorf("SARIF: %v\n%s", err, res.stdout)
	}

	// Without the original the project passes, unless --strict is given.
	os.Remove(filepath.Join(proj, "config", "prod.yaml"))
	if res := w.run("", "", "scan", "--project", proj); res.code != 0 {
		t.Errorf("warnings alone failed the scan: %s", res.stderr)
	}
	if res := w.run("", "", "scan", "--project", proj, "--strict"); res.code == 0 {
		t.Error("--strict passed a project with warnings")
	}
	if res := w.run("", "", "scan", "--project", proj, "--strict", "--exclude", ".env", "--exclude", ".claude/", "--exclude", "bin/"); res.code != 0 {
		t.Errorf("--exclude did not skip the files: %s%s", res.stdout, res.stderr)
	}

	// A locked vault cannot recognise an original: shapes and names are
	// still checked, and the report says what was left out.
	tree(t, proj, map[string]string{"config/prod.yaml": "key: " + secret.Value + "\n"})
	w.ok("", "", "lock")
	res = w.run("", "", "scan", "--project", proj, "--json")
	r = readReport(t, res)
	if r.Vault != "locked" || r.has("config/prod.yaml", "original", "", 0) || !r.has(".env", "secret-name", "DB_PASSWORD", 2) || res.code != 0 ||
		!strings.Contains(res.stderr, "The vault is locked") {
		t.Errorf("with a locked vault: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	if res := w.run("", "", "scan", "--project", proj, "--require-vault"); res.code == 0 {
		t.Error("--require-vault passed with a locked vault")
	}
	// Named files keep their strict meaning: a check that could not see
	// originals is an error.
	if res := w.run("", "", "scan", filepath.Join(proj, "src", "app.py")); res.code == 0 {
		t.Error("a scan of a named file passed with a locked vault")
	}
	os.Remove(filepath.Join(proj, "config", "prod.yaml"))
	w.assertClean()
}

// What 'git commit' would record: the staged content, not the file on disk.
func TestScanStaged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(w.env(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	tree(t, repo, map[string]string{"README.md": "hello\n", "notes.txt": "nothing\n"})
	git("add", ".")
	if res := w.run("", "", "scan", "--staged", repo); res.code != 0 || !strings.Contains(res.stdout, "2 file(s) checked") {
		t.Fatalf("a clean index: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}

	// Staged with an original, then the file on disk is cleaned up without
	// staging again: the commit would still record the original.
	tree(t, repo, map[string]string{"notes.txt": "key=" + secret.Value + "\n"})
	git("add", "notes.txt")
	tree(t, repo, map[string]string{"notes.txt": "nothing\n"})
	res := w.run("", "", "scan", "--staged", repo)
	if res.code == 0 || !strings.Contains(res.stdout, "notes.txt: holds 1 original(s): "+secret.Name) {
		t.Fatalf("the staged original was missed: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	assertNoOriginal(t, "the report", []byte(res.stdout+res.stderr))

	// A key the vault does not know stops the commit too, and an unstaged
	// file is not looked at.
	git("add", "notes.txt")
	tree(t, repo, map[string]string{"deploy.sh": "TOKEN=" + token + "\n", "scratch.txt": "key=" + secret.Value + "\n"})
	git("add", "deploy.sh")
	res = w.run("", "", "scan", "--staged", repo, "--json")
	r := readReport(t, res)
	if res.code == 0 || len(r.Findings) != 1 || !r.has("deploy.sh", "key-shape", "GitHub token", 1) {
		t.Fatalf("staged key shape: exit %d\n%s", res.code, res.stdout)
	}
	// The ignore file at the top of the repository is honoured.
	tree(t, repo, map[string]string{".claimtagignore": "deploy.sh\n"})
	if res := w.run("", "", "scan", "--staged", repo); res.code != 0 {
		t.Errorf("the ignore file was not honoured: %s%s", res.stdout, res.stderr)
	}
	os.Remove(filepath.Join(repo, "scratch.txt"))
	// Outside a repository the command says so.
	if res := w.run("", "", "scan", "--staged", t.TempDir()); res.code == 0 || !strings.Contains(res.stderr, "git") {
		t.Errorf("outside a repository: exit %d, %s", res.code, res.stderr)
	}
	w.assertClean()
}

// The settings files AI tools keep in the home folder and the project.
func TestScanAITools(t *testing.T) {
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	proj := t.TempDir()
	tree(t, w.home, map[string]string{
		".claude.json":       `{"mcpServers":{"github":{"env":{"GITHUB_TOKEN":"` + token + `"}}}}` + "\n",
		".codex/config.toml": "[mcp_servers.pay]\nenv = { KEY = \"" + secret.Value + "\" }\n",
		"unrelated.txt":      token + "\n",
	})
	tree(t, proj, map[string]string{".mcp.json": `{"mcpServers":{"x":{"env":{"T":"` + token + `"}}}}` + "\n", "other.txt": token + "\n"})
	res := w.run("", "", "scan", "--ai-tools", proj, "--json")
	r := readReport(t, res)
	if res.code == 0 || len(r.Findings) != 3 || !r.has("~/.claude.json", "key-shape", "GitHub token", 1) ||
		!r.has("~/.codex/config.toml", "original", secret.Name, 2) || !r.has(".mcp.json", "key-shape", "GitHub token", 1) {
		t.Fatalf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	for _, f := range r.Findings {
		if f.Tool == "" {
			t.Errorf("no tool named for %s", f.Path)
		}
	}
	assertNoOriginal(t, "the report", []byte(res.stdout+res.stderr))
	os.Remove(filepath.Join(w.home, ".codex", "config.toml"))
	w.assertClean()
}
