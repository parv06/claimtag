package broker

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Not a test: the program that TestListenerToolFindsTheToolAboveAListener
// starts below a pretended AI tool. It listens, says where, and waits.
func TestHelperListener(t *testing.T) {
	if os.Getenv("CLAIMTAG_TEST_LISTEN") != "1" {
		t.Skip("a helper of another test")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	fmt.Printf("PORT %d\n", ln.Addr().(*net.TCPAddr).Port)
	io.Copy(io.Discard, os.Stdin) // until the test lets go
}

// The real lookup, with nothing pretended: a program that listens and was
// started by a program called claude is found, by its port alone.
func TestListenerToolFindsTheToolAboveAListener(t *testing.T) {
	raw, err := os.ReadFile("/bin/sh")
	if err != nil {
		t.Skip("no /bin/sh to copy: ", err)
	}
	tool := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(tool, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	// Two commands, so that the shell stays above the program it runs.
	cmd := exec.Command(tool, "-c", `"$0" "$@"; exit $?`, os.Args[0], "-test.run=^TestHelperListener$", "-test.v")
	cmd.Env = append(os.Environ(), "CLAIMTAG_TEST_LISTEN=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stdin.Close()
		cmd.Wait()
	}()
	port := 0
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "PORT "); ok {
			port, _ = strconv.Atoi(rest)
			break
		}
	}
	if port == 0 {
		t.Fatal("the helper did not say where it listens")
	}
	if got := listenerTool(net.ParseIP("127.0.0.1"), port); got != "Claude Code" {
		t.Fatalf("the tool above the listener: %q, want Claude Code", got)
	}
	// A port nobody listens on belongs to no tool.
	free, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freePort := free.Addr().(*net.TCPAddr).Port
	free.Close()
	if got := listenerTool(net.ParseIP("127.0.0.1"), freePort); got != "" {
		t.Fatalf("a port without a listener is said to belong to %q", got)
	}
}
