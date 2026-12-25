package tpmtest

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Swtpm starts swtpm, a complete software TPM 2.0, with a fresh state of
// its own, and returns the address to give to tpm.Open. The chip is stopped
// when the test ends. Where swtpm is not installed the test is skipped:
// packaging/test-tpm.sh runs these tests in a container that has it.
//
// swtpm keeps what is loaded across connections, as a chip does without the
// kernel in between: a client that forgets to flush fills it up, and the
// tests would show that.
func Swtpm(t testing.TB) string {
	t.Helper()
	bin, err := exec.LookPath("swtpm")
	if err != nil {
		t.Skip("swtpm is not installed here; packaging/test-tpm.sh runs this test in a container")
	}
	// Not t.TempDir: a socket's path has a short limit.
	dir, err := os.MkdirTemp("", "swtpm")
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "tpm.sock")
	cmd := exec.Command(bin, "socket", "--tpm2",
		"--tpmstate", "dir="+dir,
		"--server", "type=unixio,path="+sock,
		"--ctrl", "type=unixio,path="+filepath.Join(dir, "ctrl.sock"),
		"--flags", "not-need-init,startup-clear")
	out := &limited{}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		os.RemoveAll(dir)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
		os.RemoveAll(dir)
	})
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if conn, err := net.Dial("unix", sock); err == nil {
			conn.Close()
			return "unix:" + sock
		}
		if time.Now().After(end) {
			t.Fatalf("swtpm did not open its socket: %s", out.b)
		}
	}
}

// limited keeps the first few kilobytes of what a program printed.
type limited struct{ b []byte }

func (l *limited) Write(p []byte) (int, error) {
	if room := 4096 - len(l.b); room > 0 {
		l.b = append(l.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}
