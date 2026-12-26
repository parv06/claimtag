package hook

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// shortName is the name of a path under the short names that Windows keeps
// beside the long ones, or "" where the volume keeps none.
func shortName(path string) string {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 1024)
	n, err := windows.GetShortPathName(p, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) >= len(buf) {
		return ""
	}
	if s := windows.UTF16ToString(buf[:n]); !strings.EqualFold(s, path) {
		return s
	}
	return ""
}

// One file, written in every way Windows has for it. Each must be seen as
// the protected file that it is. The first run on a real Windows machine
// showed that a short name was not.
func TestWindowsNamesForTheSameFile(t *testing.T) {
	home := t.TempDir()
	make := func(parts ...string) string {
		t.Helper()
		p := filepath.Join(append([]string{home}, parts...)...)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("FAKE-EXAMPLE, not a key"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	key := make(".ssh", "id_ed25519")
	token := make("tokens", "service token for tests.txt") // a registered file, with a name that needs a short one
	make("projects", "notes.txt")
	p := NewPolicy(home, []string{token})
	protected := func(path string) bool { return p.protects(p.expand(path, home)) != "" }
	must := func(what, path string) {
		t.Helper()
		if !protected(path) {
			t.Errorf("%s: %s was not seen as protected", what, path)
		}
	}

	must("the plain path", key)
	must("the plain path of the registered file", token)
	must("upper case", strings.ToUpper(key))

	ssh := filepath.Join(home, ".ssh")
	shorts := map[string]string{}
	if s := shortName(key); s != "" {
		shorts["the file under its short name"] = s
	}
	if s := shortName(token); s != "" {
		shorts["the registered file under its short name"] = s
	}
	if s := shortName(ssh); s != "" {
		shorts["the folder under its short name"] = s + `\id_ed25519`
	}
	if s := shortName(home); s != "" {
		shorts["the home folder under its short name"] = s + key[len(home):]
	}
	for what, path := range shorts {
		must(what, path)
		if p.commandTouches("cat '"+path+"'", home) == "" {
			t.Errorf("%s: a command that names it was not refused: %s", what, path)
		}
	}
	if len(shorts) == 0 {
		t.Log("this volume keeps no short names: that part was not tested")
	}

	must("a dot after the folder's name", ssh+`.\id_ed25519`)
	must("a dot after the file's name", key+".")
	must("a space after the file's name", key+" ")
	must("the content under its stream's name", token+"::$DATA")
	must("the folder under its index's name", ssh+":$I30:$INDEX_ALLOCATION")
	must(`the prefix \\?\`, `\\?\`+key)
	must(`the prefix \\.\`, `\\.\`+key)
	must("forward slashes", strings.ReplaceAll(key, `\`, "/"))
	if vol := filepath.VolumeName(key); len(vol) == 2 {
		must("this machine's own share", `\\localhost\`+vol[:1]+`$`+key[2:])
		must("this machine's own share, by address", `\\127.0.0.1\`+vol[:1]+`$`+key[2:])
	}

	// A junction is a link that any user may make.
	link := filepath.Join(home, "elsewhere")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, ssh).CombinedOutput(); err != nil {
		t.Logf("no junction could be made (%v: %s): that part was not tested", err, strings.TrimSpace(string(out)))
	} else if _, err := os.ReadFile(filepath.Join(link, "id_ed25519")); err != nil {
		// Seen under Wine, where the command reports success and makes nothing.
		t.Logf("the junction that was made leads nowhere (%v): that part was not tested", err)
	} else {
		must("through a junction", filepath.Join(link, "id_ed25519"))
	}

	for what, path := range map[string]string{
		"a file that is not protected":           filepath.Join(home, "projects", "notes.txt"),
		"a folder with a longer name":            filepath.Join(home, ".sshx", "file"),
		"another file beside the registered one": filepath.Join(home, "tokens", "other.txt"),
		"the same names on another machine":      `\\server.invalid\share\.ssh\id_ed25519`,
		"a pipe":                                 `\\.\pipe\claimtag-test-none`,
		"a device's name":                        filepath.Join(home, "projects", "NUL"),
	} {
		if protected(path) {
			t.Errorf("%s was taken for a protected one: %s", what, path)
		}
	}
}

// A path on another machine is compared as text and never opened: opening
// it would log this user in there.
func TestWindowsOpensNothingOnAnotherMachine(t *testing.T) {
	for _, path := range []string{`\\server.invalid\share\x`, `\\.\pipe\x`, `\\?\GLOBALROOT\Device\X`, `C:\x\NUL`, `C:\x\com1.txt`, `relative`, ``} {
		if r, ok := whole(path); ok {
			t.Errorf("whole(%q) asked the system and got %q", path, r)
		}
	}
}
