//go:build !windows

package paths

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewFolderIsPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "claimtag")
	if err := MakePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("mode %v, error %v", info.Mode().Perm(), err)
	}
	if p := PrivateProblem(dir); p != "" {
		t.Errorf("a folder claimtag created is reported as not private: %s", p)
	}
}

// A folder that was there before is not claimtag's to change, and is reported.
func TestExistingFolderIsLeftAloneAndReported(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chmod(dir, 0o755) // whatever the umask did
	if err := MakePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o755 {
		t.Errorf("the mode of an existing folder was changed to %04o", info.Mode().Perm())
	}
	if p := PrivateProblem(dir); !strings.Contains(p, "0755") {
		t.Errorf("an open folder was not reported: %q", p)
	}
	if p := PrivateProblem(filepath.Join(dir, "missing")); p == "" {
		t.Error("a missing folder was reported as private")
	}
}
