//go:build e2e && linux

package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"claimtag/internal/clip"
	"claimtag/internal/x11"
)

// program stands in for a program that copies. It takes the clipboard when
// it is told to, and answers whoever asks for it. In its slow way it sends
// its text in pieces and never comes to the end.
type program struct {
	take chan chan bool
	mu   sync.Mutex
	text []byte
	slow bool
}

func startProgram(t *testing.T, x *xserver) *program {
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
	clipboard, utf8, targets, incr, clock := atom("CLIPBOARD"), atom("UTF8_STRING"), atom("TARGETS"), atom("INCR"), atom("_PROGRAM_CLOCK")
	p := &program{take: make(chan chan bool)}
	// One goroutine does all of it: the connection is not for two.
	go func() {
		var dripTo, dripInto uint32 // where a transfer in pieces is under way
		for {
			select {
			case done := <-p.take:
				at, err := c.Timestamp(win, clock)
				if err == nil {
					err = c.SetSelectionOwner(win, clipboard, at)
				}
				owner, _ := c.SelectionOwner(clipboard) // the server has done it when this is answered
				done <- err == nil && owner == win
			default:
			}
			ev, err := c.Next(20 * time.Millisecond)
			if errors.Is(err, x11.ErrTimeout) {
				if dripTo != 0 {
					// One more piece, whether the last one was read or not.
					c.ChangeProperty(dripTo, dripInto, utf8, 8, []byte("a piece of a copy that never ends "))
				}
				continue
			}
			if err != nil {
				return // the test is over
			}
			if ev.Kind != x11.SelectionRequest || ev.Selection != clipboard {
				continue
			}
			p.mu.Lock()
			text, slow := p.text, p.slow
			p.mu.Unlock()
			property := ev.Property
			switch {
			case ev.Target == targets:
				err = c.ChangeProperty(ev.Requestor, property, x11.AtomAtom, 32, x11.Words(targets, utf8))
			case ev.Target == utf8 && slow:
				// The beginning of a transfer in pieces: the type INCR,
				// with a size that is a guess.
				err = c.ChangeProperty(ev.Requestor, property, incr, 32, x11.Words(1<<20))
				dripTo, dripInto = ev.Requestor, property
			case ev.Target == utf8:
				err = c.ChangeProperty(ev.Requestor, property, utf8, 8, text)
			default:
				err = os.ErrNotExist
			}
			if err != nil {
				property = x11.None
			}
			c.SendSelectionNotify(ev.Requestor, ev.Selection, ev.Target, property, ev.Time)
		}
	}()
	return p
}

// copy takes the clipboard with text. It returns when the server has made
// this program the owner.
func (p *program) copy(t *testing.T, text []byte, slow bool) {
	p.mu.Lock()
	p.text, p.slow = text, slow
	p.mu.Unlock()
	done := make(chan bool)
	select {
	case p.take <- done:
	case <-time.After(5 * time.Second):
		t.Error("the stand-in program did not take the clipboard")
		return
	}
	if !<-done {
		t.Error("the stand-in program could not take the clipboard")
	}
}

// log collects what a guard says.
type guardLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *guardLog) logf(format string, a ...any) {
	l.mu.Lock()
	l.lines = append(l.lines, fmt.Sprintf(format, a...))
	l.mu.Unlock()
}

func (l *guardLog) count(part string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, line := range l.lines {
		if strings.Contains(line, part) {
			n++
		}
	}
	return n
}

func (l *guardLog) says(t *testing.T, part string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); l.count(part) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			l.mu.Lock()
			defer l.mu.Unlock()
			t.Fatalf("the guard did not say %q. It said:\n%s", part, strings.Join(l.lines, "\n"))
		}
	}
}

// A copy made while the guard reads and checks the one before it is the
// newer one. The guard must not put the older text over it: that would
// undo what the person did last.
func TestClipboardGuardLeavesANewerCopyAlone(t *testing.T) {
	x := startX(t)
	other := startProgram(t, x)
	original, mask, newer := []byte("FAKE-race-original-0001"), []byte("ctag_race0001race0001"), []byte("copied a moment later")
	said := &guardLog{}
	var between sync.Once
	g := &clip.Guard{Display: x.display, AuthFile: x.auth, Logf: said.logf,
		Mask: func(text []byte) ([]byte, int, error) {
			found := bytes.Count(text, original)
			if found > 0 {
				// The guard has read the copy and has not swapped it yet.
				// In this moment another program copies.
				between.Do(func() { other.copy(t, newer, false) })
			}
			return bytes.ReplaceAll(text, original, mask), found, nil
		}}
	go g.Run() // ends when the test's X server does
	said.says(t, "watching the clipboard")

	x.copy("clipboard", original)
	x.becomes("clipboard", newer, "the copy that was made during the check")
	x.stays("clipboard", newer, "the copy that was made during the check")
	if n := said.count("now holds the mask"); n != 0 {
		t.Errorf("the guard says it swapped %d time(s); the newer copy held no secret", n)
	}

	// The guard goes on: the same original, copied again, is swapped.
	x.copy("clipboard", original)
	x.becomes("clipboard", mask, "a later copy of the original")
	said.says(t, "now holds the mask")
}

// A program that sends its copy in pieces without end must not keep the
// guard: while one copy is read, no other is checked. The guard gives up,
// says so, and checks the next copy, into which no late piece is mixed.
func TestClipboardGuardGivesUpOnASlowCopy(t *testing.T) {
	x := startX(t)
	slow := startProgram(t, x)
	original, mask := []byte("FAKE-slow-original-0002"), []byte("ctag_slow0002slow0002")
	said := &guardLog{}
	g := &clip.Guard{Display: x.display, AuthFile: x.auth, Logf: said.logf, Patience: 700 * time.Millisecond,
		Mask: func(text []byte) ([]byte, int, error) {
			return bytes.ReplaceAll(text, original, mask), bytes.Count(text, original), nil
		}}
	go g.Run()
	said.says(t, "watching the clipboard")

	began := time.Now()
	slow.copy(t, nil, true)
	said.says(t, "a copy was not checked: the program that holds it did not send it in time")
	if took := time.Since(began); took < 600*time.Millisecond || took > 5*time.Second {
		t.Errorf("the guard gave up after %v, with a patience of 700 ms", took.Round(time.Millisecond))
	}

	// The slow program goes on sending pieces. The next copy is checked
	// all the same, and comes out whole.
	for i := 0; i < 5; i++ {
		text := append([]byte(fmt.Sprintf("line %d: ", i)), original...)
		x.copy("clipboard", text)
		x.becomes("clipboard", append([]byte(fmt.Sprintf("line %d: ", i)), mask...), "a copy made after the slow one")
	}
	if n := said.count("now holds the mask"); n != 5 {
		t.Errorf("the guard says it swapped %d time(s), want 5", n)
	}
	if n := said.count("was not checked"); n != 1 {
		t.Errorf("%d copies were not checked, want the slow one only", n)
	}
}
