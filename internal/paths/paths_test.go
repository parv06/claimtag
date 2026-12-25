package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClientSocket(t *testing.T) {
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
