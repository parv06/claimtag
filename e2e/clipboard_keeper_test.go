//go:build e2e && linux

package e2e

import (
	"bytes"
	"os"
	"sync"
	"syscall"
	"testing"
	"time"

	"claimtag/internal/x11"
)

// keeper stands in for a desktop's keeper of the clipboard, and does what
// GNOME's window manager was seen to do (docs/CLIPBOARD.md): the moment the
// clipboard has a new owner it asks for the text. When that owner's program
// goes away, it takes the clipboard and offers the text again. When the owner
// gives the clipboard up itself, it leaves it empty.
type keeper struct {
	mu       sync.Mutex
	asked    int    // how many new clipboards it asked for their text
	held     []byte // the text of the last one, if it was given
	restored int    // how often it offered a text again
	gaveUp   int    // owners that gave the clipboard up
	gone     int    // owners that went away
}

// startKeeper starts one that asks after delay: none, as a rule, and some
// when the desktop is busy.
func startKeeper(t *testing.T, x *xserver, delay time.Duration) *keeper {
	t.Helper()
	c, err := x11.Dial(x.display, x.auth)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	win, err := c.NewWindow()
	if err != nil {
		t.Fatal(err)
	}
	atom := func(name string) uint32 {
		a, err := c.Atom(name)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	clipboard, utf8, targets, kept, clock := atom("CLIPBOARD"), atom("UTF8_STRING"), atom("TARGETS"), atom("_KEPT"), atom("_KEEPER_CLOCK")
	if err := c.WatchSelection(win, clipboard); err != nil {
		t.Fatal(err)
	}
	k := &keeper{}
	go func() {
		for {
			ev, err := c.Next(0)
			if err != nil {
				return // the test is over
			}
			switch {
			case ev.Kind == x11.OwnerChanged && ev.Selection == clipboard && ev.Owner == win:
				// its own doing
			case ev.Kind == x11.OwnerChanged && ev.Selection == clipboard && ev.Owner != x11.None:
				k.mu.Lock()
				k.held = nil
				k.mu.Unlock()
				time.Sleep(delay)
				if c.ConvertSelection(win, clipboard, utf8, kept) != nil {
					return
				}
				answer, err := c.Wait(func(e x11.Event) bool { return e.Kind == x11.SelectionNotify && e.Selection == clipboard }, 3*time.Second)
				k.mu.Lock()
				k.asked++
				if err == nil && answer.Property != x11.None {
					if _, _, data, err := c.GetProperty(win, kept, true, 1<<20); err == nil {
						k.held = data
					}
				}
				k.mu.Unlock()
			case ev.Kind == x11.OwnerChanged && ev.Selection == clipboard:
				k.mu.Lock()
				if !ev.Gone {
					k.gaveUp++
				} else if k.gone++; k.held != nil {
					if at, err := c.Timestamp(win, clock); err == nil && c.SetSelectionOwner(win, clipboard, at) == nil {
						k.restored++
					}
				}
				k.mu.Unlock()
			case ev.Kind == x11.SelectionRequest && ev.Selection == clipboard:
				k.mu.Lock()
				property := ev.Property
				switch {
				case ev.Target == targets:
					err = c.ChangeProperty(ev.Requestor, property, x11.AtomAtom, 32, x11.Words(targets, utf8))
				case ev.Target == utf8 && k.held != nil:
					err = c.ChangeProperty(ev.Requestor, property, utf8, 8, k.held)
				default:
					err = os.ErrNotExist
				}
				k.mu.Unlock()
				if err != nil {
					property = x11.None
				}
				c.SendSelectionNotify(ev.Requestor, ev.Selection, ev.Target, property, ev.Time)
			}
		}
	}()
	return k
}

// state reports how often the keeper asked and offered a text again, and
// whether it holds want now.
func (k *keeper) state(want []byte) (asked, restored int, has bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.asked, k.restored, bytes.Equal(k.held, want)
}

// asker is one program that pastes, with as many windows as it likes.
type asker struct {
	t         *testing.T
	c         *x11.Conn
	clipboard uint32
	into      uint32
}

func newAsker(t *testing.T, x *xserver) *asker {
	t.Helper()
	c, err := x11.Dial(x.display, x.auth)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	a := &asker{t: t, c: c}
	if a.clipboard, err = c.Atom("CLIPBOARD"); err != nil {
		t.Fatal(err)
	}
	if a.into, err = c.Atom("_PASTED"); err != nil {
		t.Fatal(err)
	}
	return a
}

// paste asks for the clipboard in a form, from a new window, and returns
// what came. ok is false when the owner refused.
func (a *asker) paste(form string) (data []byte, ok bool) {
	a.t.Helper()
	win, err := a.c.NewWindow()
	if err != nil {
		a.t.Fatal(err)
	}
	target, err := a.c.Atom(form)
	if err != nil {
		a.t.Fatal(err)
	}
	if err := a.c.ConvertSelection(win, a.clipboard, target, a.into); err != nil {
		a.t.Fatal(err)
	}
	answer, err := a.c.Wait(func(e x11.Event) bool { return e.Kind == x11.SelectionNotify && e.Requestor == win }, 3*time.Second)
	if err != nil || answer.Property == x11.None {
		return nil, false
	}
	_, _, data, err = a.c.GetProperty(win, a.into, true, 1<<20)
	return data, err == nil
}

// 'clipboard copy' on a desktop that keeps the clipboard alive. The keeper
// asks for the text the moment the clipboard changes. It must not get it:
// its question is not the paste, and what it held it would offer again
// after the command had been killed.
func TestClipboardCopyAndTheDesktopsKeeper(t *testing.T) {
	x := startX(t)
	w := start(t)
	w.setup()
	w.extraEnv = x.env()
	secret := fx.Secrets[0]
	original := []byte(secret.Value)
	k := startKeeper(t, x, 0)
	ready := secret.Name + " is on the clipboard for one paste"
	empty := func(when string) {
		t.Helper()
		if got, err := x.paste("clipboard", "UTF8_STRING"); err == nil || len(got) != 0 {
			t.Errorf("%s a paste gave %d bytes", when, len(got))
		}
	}
	notKept := func(when string, want int) {
		t.Helper()
		asked, restored, has := k.state(original)
		if asked != want {
			t.Errorf("%s the keeper has asked %d times, want %d: the test did not try what it is for", when, asked, want)
		}
		if has || restored != 0 {
			t.Fatalf("%s the keeper holds the original (%v) or has offered it again (%d times)", when, has, restored)
		}
	}

	// The keeper asks at once and gets nothing. The paste is still there
	// for the person, who is told only now that it can be had.
	release := w.spawn(fx.Passphrase, "clipboard", "copy", secret.Name, "--seconds", "20")
	release.says(t, ready)
	notKept("when the clipboard was ready", 1)
	if bytes.Contains(release.out.Bytes(), []byte("Pasted once")) {
		t.Fatalf("the keeper's question was taken for the paste:\n%s", release.out.Bytes())
	}
	if forms, _ := x.paste("clipboard", "TARGETS"); !bytes.Contains(forms, []byte("UTF8_STRING\n")) {
		t.Errorf("the released original does not list its text form")
	}
	if got, _ := x.paste("clipboard", "UTF8_STRING"); !bytes.Equal(got, original) {
		t.Fatalf("the person's paste gave %d bytes that are not the original", len(got))
	}
	if code := release.ends(t); code != 0 || !bytes.Contains(release.out.Bytes(), []byte("Pasted once")) {
		t.Errorf("after the paste: exit %d\n%s", code, release.out.Bytes())
	}
	empty("after the one paste")

	// Killed while it offers the original: nothing is left behind, on the
	// clipboard or with the keeper.
	release = w.spawn(fx.Passphrase, "clipboard", "copy", secret.Name, "--seconds", "20")
	release.says(t, ready)
	release.cmd.Process.Kill()
	release.cmd.Wait()
	empty("after the command was killed")
	notKept("after the command was killed", 2)

	// Told to stop, as by Ctrl-C: it clears the clipboard and says so.
	release = w.spawn(fx.Passphrase, "clipboard", "copy", secret.Name, "--seconds", "20")
	release.says(t, ready)
	release.cmd.Process.Signal(os.Interrupt)
	if code := release.ends(t); code != 128+int(syscall.SIGINT) || !bytes.Contains(release.out.Bytes(), []byte("Stopped. The clipboard no longer holds it.")) {
		t.Errorf("after Ctrl-C: exit %d\n%s", code, release.out.Bytes())
	}
	empty("after Ctrl-C")
	notKept("after Ctrl-C", 3)

	// One paste may arrive as two questions from two windows of one
	// program: a desktop that passes pastes on for other programs asks from
	// a new window each time. Another program gets nothing.
	release = w.spawn(fx.Passphrase, "clipboard", "copy", secret.Name, "--seconds", "20")
	release.says(t, ready)
	one, other := newAsker(t, x), newAsker(t, x)
	if got, ok := one.paste("UTF8_STRING"); !ok || !bytes.Equal(got, original) {
		t.Fatalf("the paste gave %d bytes that are not the original", len(got))
	}
	if got, ok := one.paste("text/plain;charset=utf-8"); !ok || !bytes.Equal(got, original) {
		t.Errorf("the same program, asking again at once from another window, was given %d bytes", len(got))
	}
	if got, ok := other.paste("UTF8_STRING"); ok || len(got) != 0 {
		t.Errorf("a second program was given %d bytes of the one paste", len(got))
	}
	if code := release.ends(t); code != 0 || !bytes.Contains(release.out.Bytes(), []byte("Pasted once")) {
		t.Errorf("after the paste in two forms: exit %d\n%s", code, release.out.Bytes())
	}
	empty("at the end")
	notKept("at the end", 4)
}

// A keeper that is late, as on a busy desktop, asks when the text can be
// had, and is given it: its question is then the one paste. What it holds
// it must never offer again. So the command ends by giving the clipboard up
// in so many words, also when it is told to stop, and does not just go away.
func TestClipboardCopyAndALateKeeper(t *testing.T) {
	x := startX(t)
	w := start(t)
	w.setup()
	w.extraEnv = x.env()
	secret := fx.Secrets[0]
	original := []byte(secret.Value)
	k := startKeeper(t, x, 450*time.Millisecond)
	ready := secret.Name + " is on the clipboard for one paste"
	keeps := func() {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			if _, _, has := k.state(original); has {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("the late keeper was never given the text: the test did not try what it is for")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	leftEmpty := func(when string) {
		t.Helper()
		time.Sleep(300 * time.Millisecond) // time for the keeper to have offered it again, if it were going to
		if _, restored, _ := k.state(original); restored != 0 {
			t.Errorf("%s the keeper offered the original again", when)
		}
		if got, err := x.paste("clipboard", "UTF8_STRING"); err == nil || len(got) != 0 {
			t.Errorf("%s a paste gave %d bytes", when, len(got))
		}
	}

	// The time runs out on its own.
	release := w.spawn(fx.Passphrase, "clipboard", "copy", secret.Name, "--seconds", "20")
	release.says(t, ready)
	keeps()
	if code := release.ends(t); code != 0 || !bytes.Contains(release.out.Bytes(), []byte("Pasted once")) {
		t.Errorf("after the keeper's question: exit %d\n%s", code, release.out.Bytes())
	}
	leftEmpty("after the command ended,")

	// Told to stop right after the keeper was given the text.
	release = w.spawn(fx.Passphrase, "clipboard", "copy", secret.Name, "--seconds", "20")
	release.says(t, ready)
	keeps()
	release.cmd.Process.Signal(syscall.SIGTERM)
	release.ends(t) // by the signal or, if this test was slow, on its own just before
	leftEmpty("after the command was told to stop,")
	k.mu.Lock()
	gaveUp, gone := k.gaveUp, k.gone
	k.mu.Unlock()
	if gaveUp != 2 || gone != 0 {
		t.Errorf("the clipboard was given up %d times and left behind %d times, want 2 and 0", gaveUp, gone)
	}
}
