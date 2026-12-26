package hook

import (
	"os"
	"path/filepath"
	"testing"
)

// A home folder that is reached through a link: a home on a second disk, or
// the temporary folder of macOS, where /var is a link to /private/var. The
// protected paths are kept with every link followed, the home folder is
// given as the system names it, and both names have to be understood. The
// first run of the end-to-end tests on a Mac showed that they were not: the
// rules for Claude Code named the real folder and no longer said ~/.ssh.
func TestHomeReachedThroughALink(t *testing.T) {
	base := Real(t.TempDir())
	realHome := filepath.Join(base, "disk", "home")
	if err := os.MkdirAll(filepath.Join(realHome, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(realHome, ".ssh", "id_ed25519"), []byte("FAKE EXAMPLE key file, not a key\n"), 0o600)
	home := filepath.Join(base, "home")
	if err := os.Symlink(realHome, home); err != nil {
		t.Skipf("this system gave the test no link: %v", err)
	}
	p := NewPolicy(home, nil)
	if !p.HomeIsLink() {
		t.Fatal("the link in the home folder was not seen")
	}
	ssh := filepath.Join(realHome, ".ssh")
	listed := false
	for _, prot := range p.Protected {
		listed = listed || prot == ssh
	}
	if !listed {
		t.Fatalf("%s is not on the protected list: %v", ssh, p.Protected)
	}

	// Shown, and written into a tool's rules, the way a person names it.
	for path, want := range map[string]string{
		ssh:                          "~/.ssh",
		filepath.Join(home, ".ssh"):  "~/.ssh",
		filepath.Join(home, ".aws"):  "~/.aws",
		realHome:                     "~",
		home:                         "~",
		filepath.Join(base, "other"): filepath.Join(base, "other"),
	} {
		if got := p.show(path); got != want {
			t.Errorf("%s is shown as %q, want %q", path, got, want)
		}
	}
	if rel, ok := p.HomeRel(ssh); !ok || rel != ".ssh" {
		t.Errorf("HomeRel(%s) = %q, %v", ssh, rel, ok)
	}
	if rel, ok := p.HomeRel(filepath.Join(home, ".config", "gcloud")); !ok || rel != ".config/gcloud" {
		t.Errorf("under the link's name: %q, %v", rel, ok)
	}
	for _, not := range []string{home, realHome, base, filepath.Join(base, "homework")} {
		if rel, ok := p.HomeRel(not); ok {
			t.Errorf("%s is not inside the home folder, got %q", not, rel)
		}
	}

	// A protected file is refused under either name of the home folder: as a
	// path, in a command, and where the path is glued to other characters.
	for _, name := range []string{home, realHome} {
		key := filepath.Join(name, ".ssh", "id_ed25519")
		if prot, _ := p.touches(key, home); prot == "" {
			t.Errorf("%s was not seen as protected", key)
		}
		for _, command := range []string{
			"cat " + key,
			`python3 -c "print(open('` + key + `').read())"`,
			"tar cf /tmp/x.tar --files-from=<(echo " + key + ")",
			"X=" + key + ";cat $X",
		} {
			if p.commandTouches(command, home) == "" {
				t.Errorf("not refused: %s", command)
			}
		}
	}
	// ... and under ~, which is how a prompt usually names it.
	if p.commandTouches("cat ~/.ssh/id_ed25519", home) == "" {
		t.Error("cat ~/.ssh/id_ed25519 was not refused")
	}
}

// A home folder given with a slash at its end is the same home folder.
func TestHomeWithATrailingSlash(t *testing.T) {
	home, _, _ := testHome(t)
	p := NewPolicy(home+string(filepath.Separator), nil)
	ssh := filepath.Join(home, ".ssh")
	if got := p.show(ssh); got != "~/.ssh" {
		t.Errorf("shown as %q, want ~/.ssh", got)
	}
	if rel, ok := p.HomeRel(filepath.Join(ssh, "id_ed25519")); !ok || rel != ".ssh/id_ed25519" {
		t.Errorf("HomeRel = %q, %v", rel, ok)
	}
}
