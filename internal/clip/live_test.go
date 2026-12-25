package clip

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

// TestLive tries the guard on the desktop you are signed in to. It is the
// one check that a container cannot give: that a Wayland program's copy is
// seen by an X11 client in the background, and that the swap reaches Wayland
// programs again.
//
// It runs only when asked:
//
//	CLAIMTAG_LIVE=1 go test -run TestLive -v ./internal/clip/
//
// It is careful with your session. It uses the primary selection (what is
// marked with the mouse), never the clipboard. The text it copies is made up
// on the spot. It prints nothing that it read. On GNOME, wl-copy and
// wl-paste each take the keyboard focus for a moment, so run it when you are
// not typing.
func TestLive(t *testing.T) {
	if os.Getenv("CLAIMTAG_LIVE") != "1" {
		t.Skip("set CLAIMTAG_LIVE=1 to try the guard on your own desktop")
	}
	display := os.Getenv("DISPLAY")
	if display == "" {
		t.Skip("no X11 display (DISPLAY is empty)")
	}
	nonce := make([]byte, 8)
	rand.Read(nonce)
	made := []byte("FAKE-live-check-" + hex.EncodeToString(nonce))
	mask := []byte("ctag_livecheck" + hex.EncodeToString(nonce[:4]))

	var mu sync.Mutex
	var said []string
	g := &Guard{Display: display, onlyPrimary: true,
		Mask: func(text []byte) ([]byte, int, error) {
			return bytes.ReplaceAll(text, made, mask), bytes.Count(text, made), nil
		},
		Logf: func(format string, a ...any) {
			mu.Lock()
			said = append(said, fmt.Sprintf(format, a...))
			mu.Unlock()
		}}
	ended := make(chan error, 1)
	go func() { ended <- g.Run() }()
	select {
	case err := <-ended:
		t.Fatalf("the guard could not start on display %s: %v", display, err)
	case <-time.After(500 * time.Millisecond):
	}

	var set, get, clear []string
	kind := "X11 programs (xclip)"
	if os.Getenv("WAYLAND_DISPLAY") != "" && os.Getenv("CLAIMTAG_LIVE_X11") == "" {
		kind = "Wayland programs (wl-copy, wl-paste)"
		set, get, clear = []string{"wl-copy", "--primary"}, []string{"wl-paste", "--primary", "--no-newline"}, []string{"wl-copy", "--primary", "--clear"}
	} else {
		set, get = []string{"xclip", "-selection", "primary", "-i"}, []string{"xclip", "-selection", "primary", "-o", "-t", "UTF8_STRING"}
	}
	for _, tool := range []string{set[0], get[0]} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	run := func(args []string, stdin []byte) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		if stdin != nil {
			cmd.Stdin = bytes.NewReader(stdin)
			return nil, cmd.Run() // the tool stays behind to serve the text
		}
		return cmd.Output()
	}
	if _, err := run(set, made); err != nil {
		t.Fatalf("%s could not copy (on GNOME it needs an unlocked screen): %v", set[0], err)
	}
	if clear != nil {
		defer run(clear, nil)
	}
	// One read, after the guard has had time: each read on GNOME takes the
	// focus for a moment, so the selection is not polled.
	time.Sleep(1500 * time.Millisecond)
	got, err := run(get, nil)
	mu.Lock()
	log := append([]string(nil), said...)
	mu.Unlock()
	switch {
	case bytes.Equal(got, mask):
		t.Logf("with %s on display %s: the copy was swapped for the mask. The guard said: %q", kind, display, log)
	case bytes.Equal(got, made):
		t.Errorf("with %s on display %s: the copy was NOT swapped. The guard said: %q", kind, display, log)
	default:
		// Something else is there now, perhaps text you marked meanwhile. It is not shown.
		t.Errorf("with %s on display %s: the selection holds %d bytes that are neither the copy nor the mask (%v). The guard said: %q", kind, display, len(got), err, log)
	}
}
