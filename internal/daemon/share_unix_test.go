//go:build unix

package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"claimtag/internal/identity"
	"claimtag/internal/paths"
)

// The folder that a container may have is as open as it has to be, whatever
// the umask of the service: the owner has to get in, also when the service
// runs as a user of its own.
func TestShareFolder(t *testing.T) {
	old := unix.Umask(0o077) // as in the packaged service
	defer unix.Umask(old)
	another := identity.CurrentUID() + 1
	for name, c := range map[string]struct {
		owner *int
		want  os.FileMode
	}{
		"the service runs as the owner":      {nil, 0o700},
		"the service answers another person": {&another, 0o755},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			srv, err := New(Config{Owner: c.owner, Paths: paths.Paths{Socket: filepath.Join(dir, "s"), Vault: filepath.Join(dir, "vault.json"), Audit: filepath.Join(dir, "audit.jsonl")}})
			if err != nil {
				t.Fatal(err)
			}
			defer srv.Close()
			share := filepath.Join(dir, "share")
			for range 2 { // the second time it is there already
				if err := srv.ShareFolder(share); err != nil {
					t.Fatal(err)
				}
			}
			if info, err := os.Stat(share); err != nil || info.Mode().Perm() != c.want {
				t.Errorf("the folder's mode is %v, want %v (%v)", info.Mode().Perm(), c.want, err)
			}
			if err := srv.ShareFolder(filepath.Join(dir, "none", "share")); err == nil {
				t.Error("a folder in a place that does not exist")
			}
		})
	}
}
