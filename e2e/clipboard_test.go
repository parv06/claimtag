//go:build e2e && linux

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// xserver is an X server without a screen (Xvfb), started for one test,
// with an authorisation file so that the cookie is tried as well.
type xserver struct {
	t       *testing.T
	display string
	auth    string
	cmd     *exec.Cmd
	said    bytes.Buffer // what the server wrote; to be read once it has ended
}

// startX starts Xvfb, or skips the test where it is not installed. The
// clipboard is then read and written with xclip, as another program would.
func startX(t *testing.T) *xserver {
	t.Helper()
	for _, tool := range []string{"Xvfb", "xclip"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("CLAIMTAG_E2E_REQUIRE_X") != "" {
				t.Fatalf("%s is not installed, and CLAIMTAG_E2E_REQUIRE_X says this test must run", tool)
			}
			t.Skipf("%s is not installed; packaging/test-clipboard.sh runs this test in a container that has it", tool)
		}
	}
	x := &xserver{t: t, auth: filepath.Join(t.TempDir(), "Xauthority")}
	cookie := make([]byte, 16)
	rand.Read(cookie)
	host, _ := os.Hostname()
	writeXauthority(t, x.auth, host, cookie)

	// The server picks a free display number and writes it to descriptor 3.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	x.cmd = exec.Command("Xvfb", "-displayfd", "3", "-auth", x.auth, "-nolisten", "tcp", "-screen", "0", "64x64x24")
	x.cmd.ExtraFiles, x.cmd.Stderr = []*os.File{w}, &x.said
	if err := x.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w.Close()
	t.Cleanup(x.stop)
	got := make(chan string, 1)
	go func() {
		// The number and the line end come in two writes. The server gives up
		// when it cannot make the second one, so the whole line is read
		// before this end is closed.
		line, _ := bufio.NewReader(r).ReadString('\n')
		got <- strings.TrimSpace(line)
	}()
	select {
	case number := <-got:
		if number == "" {
			t.Fatal("Xvfb did not start")
		}
		x.display = ":" + number
	case <-time.After(20 * time.Second):
		t.Fatal("Xvfb did not say which display it took")
	}
	r.Close()
	return x
}

// stop ends the server the polite way, so that it takes its socket and its
// lock file out of /tmp, and by force only if that does not work.
func (x *xserver) stop() {
	if x.cmd.Process == nil || x.cmd.ProcessState != nil {
		return
	}
	early := x.cmd.Process.Signal(syscall.Signal(0)) != nil
	x.cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan struct{})
	go func() { x.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		x.cmd.Process.Kill()
		<-done
	}
	if x.t.Failed() {
		x.t.Logf("the X server on %s: ended before the test did: %v, %v, and wrote:\n%s", x.display, early, x.cmd.ProcessState, x.said.String())
	}
}

func (x *xserver) env() []string { return []string{"DISPLAY=" + x.display, "XAUTHORITY=" + x.auth} }

// writeXauthority writes one record in the format of the X library: family,
// address, display number, name and data, the last four with a length.
func writeXauthority(t *testing.T, path, host string, cookie []byte) {
	t.Helper()
	var b bytes.Buffer
	field := func(v []byte) {
		binary.Write(&b, binary.BigEndian, uint16(len(v)))
		b.Write(v)
	}
	binary.Write(&b, binary.BigEndian, uint16(256)) // a local connection
	field([]byte(host))
	field(nil) // any display number
	field([]byte("MIT-MAGIC-COOKIE-1"))
	field(cookie)
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (x *xserver) xclip(stdin []byte, args ...string) ([]byte, error) {
	// xclip waits without end for an answer. One that never comes must not
	// hold the test up: while xclip sends a large value in pieces to one
	// program, it drops a second program's request. So each call has a
	// time limit, and the caller asks again.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "xclip", args...)
	cmd.Env = append(os.Environ(), x.env()...)
	if stdin != nil {
		// xclip stays behind to serve what it was given, so its output
		// must not be waited for.
		cmd.Stdin = bytes.NewReader(stdin)
		return nil, cmd.Run()
	}
	return cmd.Output()
}

// copy puts text on a selection, as a program does when you copy.
func (x *xserver) copy(selection string, text []byte, form ...string) {
	x.t.Helper()
	args := []string{"-selection", selection, "-i"}
	if len(form) > 0 {
		args = append(args, "-t", form[0])
	}
	if _, err := x.xclip(text, args...); err != nil {
		x.t.Fatalf("xclip could not copy: %v", err)
	}
}

// paste reads a selection in a form. An empty selection gives an error.
func (x *xserver) paste(selection, form string) ([]byte, error) {
	return x.xclip(nil, "-selection", selection, "-o", "-t", form)
}

// becomes waits until the clipboard holds want. What it held instead is
// not printed: it may be an original.
func (x *xserver) becomes(selection string, want []byte, what string) {
	x.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, _ := x.paste(selection, "UTF8_STRING")
		if bytes.Equal(got, want) {
			return
		}
		if time.Now().After(deadline) {
			x.t.Fatalf("%s: after 10 seconds the %s selection holds %d bytes that are not the %d expected", what, selection, len(got), len(want))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// stays checks that the selection still holds want after a while.
func (x *xserver) stays(selection string, want []byte, what string) {
	x.t.Helper()
	time.Sleep(400 * time.Millisecond)
	if got, _ := x.paste(selection, "UTF8_STRING"); !bytes.Equal(got, want) {
		x.t.Fatalf("%s: the %s selection was changed (%d bytes, %d expected)", what, selection, len(got), len(want))
	}
}

// background is a command that keeps running.
type background struct {
	cmd *exec.Cmd
	out *lockedBuf
}

func (w *world) spawn(pass string, args ...string) *background {
	w.t.Helper()
	b := &background{cmd: exec.Command(filepath.Join(binDir, "claimtag"), args...), out: &lockedBuf{}}
	b.cmd.Env = w.env()
	b.cmd.Stdout, b.cmd.Stderr = b.out, b.out
	if pass != "" {
		r, wr, err := os.Pipe()
		if err != nil {
			w.t.Fatal(err)
		}
		wr.WriteString(pass + "\n")
		wr.Close()
		defer r.Close()
		b.cmd.ExtraFiles = []*os.File{r}
		b.cmd.Args = append(b.cmd.Args, "--passphrase-fd", "3")
	}
	if err := b.cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() {
		b.cmd.Process.Kill()
		b.cmd.Wait()
		w.mu.Lock()
		w.output.Write(b.out.Bytes())
		w.mu.Unlock()
	})
	return b
}

func (b *background) says(t *testing.T, text string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !bytes.Contains(b.out.Bytes(), []byte(text)) {
		if time.Now().After(deadline) {
			t.Fatalf("the command never said %q; it said:\n%s", text, b.out.Bytes())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// ends waits for the command to finish and returns its exit status.
func (b *background) ends(t *testing.T) int {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- b.cmd.Wait() }()
	select {
	case err := <-done:
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		return 0
	case <-time.After(15 * time.Second):
		t.Fatalf("the command did not end; it said:\n%s", b.out.Bytes())
	}
	return -1
}

// The clipboard guard against a real X server. Text is copied with xclip as
// any program would copy it, and read back the same way.
func TestClipboardGuard(t *testing.T) {
	x := startX(t)
	w := start(t)
	w.setup()
	w.extraEnv = x.env()
	secret := fx.Secrets[0]
	original := []byte(secret.Value)
	masked := func(text []byte) []byte { return []byte(w.ok(string(text), "", "filter").stdout) }
	mask := masked(original)
	if !maskRE.Match(mask) || bytes.Contains(mask, original) {
		t.Fatal("the vault did not give a mask for the fixture secret")
	}

	guard := w.spawn("", "clipboard", "watch")
	guard.says(t, "watching the clipboard of display "+x.display)

	// Text without a secret is left alone, and so is its owner.
	plain := []byte("an ordinary sentence, with nothing to hide")
	x.copy("clipboard", plain)
	x.stays("clipboard", plain, "text without a secret")

	// A secret alone, in a sentence, and encoded: each ends as the same
	// text 'claimtag filter' gives.
	for what, text := range map[string][]byte{
		"a secret alone":      original,
		"a secret in a line":  []byte("export API_KEY=" + secret.Value + "  # for the deploy\nsecond line, höher\n"),
		"a secret in base64":  []byte("Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("user:"+secret.Value))),
		"two different ones":  []byte(fx.Secrets[1].Value + " and " + secret.Value),
		"the same one, twice": []byte(secret.Value + "\n" + secret.Value),
	} {
		want := masked(text)
		if bytes.Equal(want, text) {
			t.Fatalf("%s: the vault did not mask it, so the test would prove nothing", what)
		}
		x.copy("clipboard", text)
		x.becomes("clipboard", want, what)
	}

	// The forms the guard offers, and each of them holds the mask.
	x.copy("clipboard", original)
	x.becomes("clipboard", mask, "before the forms are read")
	forms, err := x.paste("clipboard", "TARGETS")
	if err != nil {
		t.Fatal(err)
	}
	for _, form := range []string{"TARGETS", "TIMESTAMP", "UTF8_STRING", "STRING", "TEXT", "text/plain", "text/plain;charset=utf-8"} {
		if !bytes.Contains(forms, []byte(form+"\n")) {
			t.Errorf("the guard does not offer the form %s; it offers:\n%s", form, forms)
		}
	}
	for _, form := range []string{"STRING", "TEXT", "text/plain", "text/plain;charset=utf-8"} {
		if got, _ := x.paste("clipboard", form); !bytes.Equal(got, mask) {
			t.Errorf("as %s the clipboard holds %d bytes that are not the mask", form, len(got))
		}
	}
	if got, err := x.paste("clipboard", "image/png"); err == nil && len(got) > 0 {
		t.Errorf("the guard answered a request for a picture with %d bytes", len(got))
	}

	// A copy larger than one X request: it arrives in pieces and is put
	// back in one large request.
	filler := strings.Repeat("0123456789 the quick brown fox jumps over the lazy dog\n", 12000) // about 650 KiB
	large := []byte(filler + "KEY=" + secret.Value + "\n" + filler)
	want := masked(large)
	if len(want) != len(large)-len(original)+len(mask) {
		t.Fatalf("the large text was masked to %d bytes", len(want))
	}
	x.copy("clipboard", large)
	x.becomes("clipboard", want, "a large copy")

	// The next copy is somebody else's again.
	x.copy("clipboard", plain)
	x.stays("clipboard", plain, "a copy after a swap")

	// Something that is not text is not touched, even with a secret in it.
	picture := append([]byte("\x89PNG\r\n\x1a\n"), original...)
	x.copy("clipboard", picture, "image/png")
	time.Sleep(400 * time.Millisecond)
	if got, _ := x.paste("clipboard", "image/png"); !bytes.Equal(got, picture) {
		t.Error("a copy that is not text was changed")
	}

	// What is marked with the mouse is not guarded unless asked for.
	x.copy("primary", original)
	x.stays("primary", original, "the primary selection, not asked for")

	// A locked vault cannot check a copy. The guard says so once, keeps
	// running, and checks again after the unlock.
	w.ok("", "", "lock")
	x.copy("clipboard", original)
	guard.says(t, "copies are not checked for now: the vault is locked")
	x.stays("clipboard", original, "a copy while the vault is locked")
	w.ok("", fx.Passphrase, "unlock")
	x.copy("clipboard", original)
	x.becomes("clipboard", mask, "a copy after the unlock")
	guard.says(t, "copies are checked again")

	// 'clipboard copy' puts the original there on purpose, for one paste.
	// The guard is running all the while and leaves it alone.
	release := w.spawn(fx.Passphrase, "clipboard", "copy", secret.Name, "--seconds", "20")
	release.says(t, secret.Name+" is on the clipboard for one paste")
	forms, _ = x.paste("clipboard", "TARGETS")
	for _, form := range []string{"_CLAIMTAG_RELEASED", "x-kde-passwordManagerHint", "UTF8_STRING"} {
		if !bytes.Contains(forms, []byte(form+"\n")) {
			t.Errorf("a released original does not offer %s", form)
		}
	}
	if hint, _ := x.paste("clipboard", "x-kde-passwordManagerHint"); string(hint) != "secret" {
		t.Errorf("the hint for clipboard history tools is %q, want \"secret\"", hint)
	}
	time.Sleep(300 * time.Millisecond) // time for the guard to have swapped it, if it were going to
	if got, _ := x.paste("clipboard", "UTF8_STRING"); !bytes.Equal(got, original) {
		t.Fatalf("the one paste gave %d bytes that are not the original", len(got))
	}
	if code := release.ends(t); code != 0 || !bytes.Contains(release.out.Bytes(), []byte("Pasted once")) {
		t.Errorf("after the paste: exit %d\n%s", code, release.out.Bytes())
	}
	if got, err := x.paste("clipboard", "UTF8_STRING"); err == nil || len(got) != 0 {
		t.Errorf("a second paste gave %d bytes", len(got))
	}

	// Not pasted in time: cleared all the same.
	release = w.spawn(fx.Passphrase, "clipboard", "copy", secret.Name, "--seconds", "1")
	release.says(t, "is on the clipboard for one paste")
	if code := release.ends(t); code != 0 || !bytes.Contains(release.out.Bytes(), []byte("Not pasted")) {
		t.Errorf("after the time ran out: exit %d\n%s", code, release.out.Bytes())
	}
	if got, err := x.paste("clipboard", "UTF8_STRING"); err == nil || len(got) != 0 {
		t.Errorf("after the time ran out the clipboard still gives %d bytes", len(got))
	}

	// Something else is copied before the paste: that copy is not cleared.
	release = w.spawn(fx.Passphrase, "clipboard", "copy", secret.Name, "--seconds", "20")
	release.says(t, "is on the clipboard for one paste")
	x.copy("clipboard", plain)
	if code := release.ends(t); code != 0 || !bytes.Contains(release.out.Bytes(), []byte("Not pasted")) {
		t.Errorf("after another copy: exit %d\n%s", code, release.out.Bytes())
	}
	x.stays("clipboard", plain, "a copy made while an original was on offer")

	// The wrong passphrase puts nothing on the clipboard.
	if res := w.run("", "not the passphrase", "clipboard", "copy", secret.Name); res.code == 0 || strings.Contains(res.stderr, "is on the clipboard") {
		t.Errorf("a wrong passphrase: exit %d: %s", res.code, res.stderr)
	}
	x.stays("clipboard", plain, "after a wrong passphrase")

	// A program that puts the original back each time: after a few swaps
	// the guard stops taking the clipboard from it, and says so.
	for i := 0; i < 12 && !bytes.Contains(guard.out.Bytes(), []byte("puts the original back")); i++ {
		x.copy("clipboard", original)
		time.Sleep(120 * time.Millisecond)
	}
	guard.says(t, "another program puts the original back each time it is swapped")

	// The log names the guard, and what it found, without any content.
	found := 0
	for _, e := range w.auditLog() {
		if e.Op == "mask-text" && e.Claimed != nil && e.Claimed.Agent == "clipboard" && len(e.SecretIDs) > 0 {
			found++
		}
	}
	if found < 5 {
		t.Errorf("%d log entries from the clipboard guard with a secret in them, want at least 5", found)
	}
	assertNoOriginal(t, "what the guard printed", guard.out.Bytes())
	// How long each swap took, for the record: the guard's own figures.
	for _, line := range strings.Split(string(guard.out.Bytes()), "\n") {
		if i := strings.Index(line, "ms after the copy was seen"); i > 0 {
			t.Log(line[strings.LastIndex(line[:i], "(")+1 : i+2])
		}
	}

	// The display goes away: the guard ends with an error, so that the
	// session's service manager starts it again.
	x.stop()
	if code := guard.ends(t); code != 1 || !bytes.Contains(guard.out.Bytes(), []byte("the connection to the X server ended")) {
		t.Errorf("after the display went away: exit %d\n%s", code, guard.out.Bytes())
	}
	w.assertClean()
}

// With --primary, what is marked with the mouse is guarded too.
func TestClipboardGuardPrimary(t *testing.T) {
	x := startX(t)
	w := start(t)
	w.setup()
	w.extraEnv = x.env()
	original := []byte(fx.Secrets[0].Value)
	mask := []byte(w.ok(string(original), "", "filter").stdout)

	// A secret that was copied before the guard started is swapped as
	// soon as it starts.
	x.copy("clipboard", original)
	guard := w.spawn("", "clipboard", "watch", "--primary")
	guard.says(t, "watching the clipboard")
	x.becomes("clipboard", mask, "a copy made before the guard started")

	x.copy("primary", original)
	x.becomes("primary", mask, "the primary selection")
	// The two selections are served side by side.
	if got, _ := x.paste("clipboard", "UTF8_STRING"); !bytes.Equal(got, mask) {
		t.Error("the clipboard lost its mask when the primary selection was swapped")
	}
	w.assertClean()
}

// Without a display, or with the wrong cookie, the command says what is
// wrong, and nothing is read.
func TestClipboardWithoutDisplay(t *testing.T) {
	w := start(t)
	w.setup()
	res := w.run("", "", "clipboard", "watch")
	if res.code != 3 || !strings.Contains(res.stderr, "no X11 display is set") {
		t.Errorf("no display: exit %d: %s", res.code, res.stderr)
	}
	if res := w.run("", fx.Passphrase, "clipboard", "copy", fx.Secrets[0].Name); res.code != 1 || !strings.Contains(res.stderr, "no X11 display is set") {
		t.Errorf("copy with no display: exit %d: %s", res.code, res.stderr)
	}
	if res := w.run("", "", "clipboard", "copy", fx.Secrets[0].Name, "--seconds", "999"); res.code != 1 || !strings.Contains(res.stderr, "from 1 to 300") {
		t.Errorf("too many seconds: exit %d: %s", res.code, res.stderr)
	}

	x := startX(t)
	wrong := filepath.Join(t.TempDir(), "Xauthority")
	host, _ := os.Hostname()
	writeXauthority(t, wrong, host, bytes.Repeat([]byte{7}, 16))
	w.extraEnv = []string{"DISPLAY=" + x.display, "XAUTHORITY=" + wrong}
	if res := w.run("", "", "clipboard", "watch"); res.code != 1 || !strings.Contains(res.stderr, "the X server refused the connection") {
		t.Errorf("the wrong cookie: exit %d: %s", res.code, res.stderr)
	}
	// 'status' tries the connection and says so.
	if res := w.run("", "", "clipboard", "status"); !strings.Contains(res.stdout, "can be watched:       no") {
		t.Errorf("status with the wrong cookie:\n%s", res.stdout)
	}
	w.extraEnv = x.env()
	if res := w.run("", "", "clipboard", "status"); !strings.Contains(res.stdout, "can be watched:       yes") || !strings.Contains(res.stdout, x.display+" (X11)") {
		t.Errorf("status:\n%s", res.stdout)
	}
	// The unit is shown and nothing is written without a yes.
	res = w.run("", "", "clipboard", "install", "--primary")
	if !strings.Contains(res.stdout, "clipboard watch --primary") || !strings.Contains(res.stdout, "WantedBy=graphical-session.target") {
		t.Errorf("the unit was not shown:\n%s", res.stdout)
	}
	if _, err := os.Stat(filepath.Join(w.home, ".config", "systemd", "user", "claimtag-clipboard.service")); err == nil {
		t.Error("the unit was written without a yes")
	}
}
