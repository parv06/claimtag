package hook

import (
	"os"
	"path/filepath"
	"testing"
)

// On macOS and Windows a file name written in another case is the same file.
func TestProtectedPathsIgnoreCaseWhereTheFileSystemDoes(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	unfinished.Wait()
	old := foldCase
	defer func() { foldCase = old }()

	foldCase = true
	p := NewPolicy(home, nil)
	if p.protects(p.expand(filepath.Join(home, ".SSH", "id_ed25519"), home)) == "" {
		t.Error("~/.SSH/id_ed25519 was not seen as protected")
	}
	for _, cmd := range []string{"cat ~/.SSH/id_ed25519", "cat $HOME/.Ssh/id_ed25519", "x=1;tar czf /tmp/a.tgz ~/.AWS", "cat '" + filepath.Join(home, ".SSH") + "/config'"} {
		if p.commandTouches(cmd, home) == "" {
			t.Errorf("not refused: %s", cmd)
		}
	}
	if p.commandTouches("cat ~/.sshx/file", home) != "" || p.commandTouches("ls ~/projects", home) != "" {
		t.Error("a path that is not protected was refused")
	}

	// Where case matters, ~/.SSH is a different folder and stays open. This
	// can only be shown on a file system where case matters: on the others
	// the system itself resolves .SSH to the folder .ssh.
	if _, err := os.Stat(filepath.Join(home, ".SSH")); err == nil {
		return
	}
	foldCase = false
	p = NewPolicy(home, nil)
	if p.protects(p.expand(filepath.Join(home, ".SSH", "id_ed25519"), home)) != "" {
		t.Error("on a case-sensitive file system ~/.SSH was taken for ~/.ssh")
	}
}

// Windows paths: either slash, any case.
func TestUnderWithWindowsPaths(t *testing.T) {
	unfinished.Wait()
	oldB, oldF := backslashes, foldCase
	defer func() { backslashes, foldCase = oldB, oldF }()
	backslashes, foldCase = true, true
	for _, c := range []struct {
		path, dir string
		want      bool
	}{
		{`C:\Users\U\.ssh\id_ed25519`, `C:\Users\U\.ssh`, true},
		{`c:/users/u/.SSH/config`, `C:\Users\U\.ssh`, true},
		{`C:\Users\U\.ssh`, `C:\Users\U\.ssh`, true},
		{`C:\Users\U\.sshx\id`, `C:\Users\U\.ssh`, false},
		{`C:\Users\Other\.ssh\id`, `C:\Users\U\.ssh`, false},
	} {
		if got := under(c.path, c.dir); got != c.want {
			t.Errorf("under(%s, %s) = %v", c.path, c.dir, got)
		}
	}
	if got := defaultProtected("windows"); len(got) != 4 {
		t.Errorf("windows defaults: %v", got)
	}
	if len(homeVariables()) < 5 {
		t.Error("the Windows names for the home folder are missing")
	}
}
