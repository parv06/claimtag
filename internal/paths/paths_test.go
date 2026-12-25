package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestClientSocket(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the packaged service and its fixed socket exist on Linux only")
	}
	dir := t.TempDir()
	system := filepath.Join(dir, "system.sock")
	old := SystemSocket
	SystemSocket = system
	defer func() { SystemSocket = old }()

	t.Setenv("CLAIMTAG_HOME", "")
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(dir, "run"))
	own := filepath.Join(dir, "run", "claimtag", "claimtagd.sock")

	if got := ClientSocket(); got != own {
		t.Errorf("neither exists: %s", got)
	}
	os.WriteFile(system, nil, 0o600)
	if got := ClientSocket(); got != system {
		t.Errorf("only the packaged service exists: %s", got)
	}
	os.MkdirAll(filepath.Dir(own), 0o700)
	os.WriteFile(own, nil, 0o600)
	if got := ClientSocket(); got != own {
		t.Errorf("the user's own service must win: %s", got)
	}
	t.Setenv("CLAIMTAG_HOME", filepath.Join(dir, "home"))
	if got := ClientSocket(); got != filepath.Join(dir, "home", "claimtagd.sock") {
		t.Errorf("CLAIMTAG_HOME must win: %s", got)
	}
}

func TestFoldersPerSystem(t *testing.T) {
	none := func(string) string { return "" }
	j := filepath.Join

	// The expected paths are written with '/', and compared in the form of
	// the system the test runs on: the code joins with that system's separator.
	f := filepath.FromSlash
	l := resolveFor("linux", none, "/home/u", 1000)
	if l.Socket != f("/run/user/1000/claimtag/claimtagd.sock") || l.Vault != f("/home/u/.local/share/claimtag/vault.json") ||
		l.Audit != f("/home/u/.local/state/claimtag/audit.jsonl") || l.Protected != f("/home/u/.config/claimtag/protected-paths") {
		t.Errorf("linux: %+v", l)
	}

	m := resolveFor("darwin", none, "/Users/u", 501)
	base := j("/Users/u", "Library", "Application Support", "claimtag")
	if m.Socket != j(base, "claimtagd.sock") || m.Vault != j(base, "vault.json") || m.Protected != j(base, "protected-paths") ||
		m.Audit != j("/Users/u", "Library", "Logs", "claimtag", "audit.jsonl") {
		t.Errorf("macOS: %+v", m)
	}

	w := resolveFor("windows", none, "C:/Users/u", -1)
	local := j("C:/Users/u", "AppData", "Local", "claimtag")
	if w.Socket != j(local, "claimtagd.sock") || w.Vault != j(local, "vault.json") || w.Audit != j(local, "audit.jsonl") ||
		w.Protected != j("C:/Users/u", "AppData", "Roaming", "claimtag", "protected-paths") {
		t.Errorf("windows, no variables: %+v", w)
	}
	env := func(k string) string {
		return map[string]string{"LOCALAPPDATA": "D:/local", "APPDATA": "D:/roaming"}[k]
	}
	w = resolveFor("windows", env, "C:/Users/u", -1)
	if w.Vault != j("D:/local", "claimtag", "vault.json") || w.Protected != j("D:/roaming", "claimtag", "protected-paths") {
		t.Errorf("windows, with variables: %+v", w)
	}

	// One folder for everything wins on every system.
	home := func(k string) string { return map[string]string{"CLAIMTAG_HOME": "/x"}[k] }
	for _, goos := range []string{"linux", "darwin", "windows"} {
		if p := resolveFor(goos, home, "/home/u", 1); p.Socket != j("/x", "claimtagd.sock") || p.Vault != j("/x", "vault.json") {
			t.Errorf("%s with CLAIMTAG_HOME: %+v", goos, p)
		}
	}
}
