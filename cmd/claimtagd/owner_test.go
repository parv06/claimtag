package main

import (
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

// The packaged service answers the one user its owner file names. A file
// that names two is refused: the service does not pick.
func TestResolveOwnerFromFile(t *testing.T) {
	me, err := user.Current()
	if err != nil || os.Getuid() == 0 {
		t.Skip("needs an ordinary user")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "owner")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getuid() < 0 {
		// Windows: a user has no number, so no owner can be named, and the
		// service says so in words of its own.
		write(me.Username + "\n")
		if uid, err := resolveOwner("", file); err == nil || uid != nil || !strings.Contains(err.Error(), "the service answers the user who runs it") {
			t.Errorf("a name where users have no numbers: %v, %v", uid, err)
		}
		return
	}
	write("# the one user\n" + me.Username + "\n")
	if uid, err := resolveOwner("", file); err != nil || uid == nil || *uid != os.Getuid() {
		t.Fatalf("one name: %v, %v", uid, err)
	}
	// What the documentation once told people to do: add a second line.
	write("somebodyelse\n" + me.Username + "\n")
	if uid, err := resolveOwner("", file); err == nil || uid != nil || !strings.Contains(err.Error(), "names 2 owners") {
		t.Errorf("two names: %v, %v; want a refusal", uid, err)
	}
	for _, text := range []string{"", "# nobody\n"} {
		write(text)
		if uid, err := resolveOwner("", file); err == nil || uid != nil || !strings.Contains(err.Error(), "no owner is set") {
			t.Errorf("%q: %v, %v; want 'no owner is set'", text, uid, err)
		}
	}
	if uid, err := resolveOwner("", filepath.Join(dir, "missing")); err == nil || uid != nil || !strings.Contains(err.Error(), "no owner is set") {
		t.Errorf("no file: %v, %v", uid, err)
	}
	for _, text := range []string{"root\n", "0\n"} {
		write(text)
		if uid, err := resolveOwner("", file); err == nil || uid != nil {
			t.Errorf("%q was taken as the owner", text)
		}
	}
	write("no-such-user-claimtag-test\n")
	if _, err := resolveOwner("", file); err == nil || !strings.Contains(err.Error(), "is not a user on this machine") {
		t.Errorf("an unknown name: %v", err)
	}
	// A name given on the command line needs no file.
	if uid, err := resolveOwner(me.Username, ""); err != nil || uid == nil || *uid != os.Getuid() {
		t.Errorf("--owner: %v, %v", uid, err)
	}
}
