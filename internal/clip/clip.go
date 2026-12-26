// Package clip looks after the clipboard of an X11 display.
//
// A Guard swaps a copied secret for its mask: when the clipboard gets new
// content it reads the text, has the vault mask it, and if a known secret
// was in it, takes the clipboard over with the masked text.
//
// A Release does the opposite, once, when the owner asks: it puts an
// original on the clipboard, serves it to one paste, and clears it. It does
// not serve the program that asks in the very first moment: that is the
// desktop's own keeper of the clipboard, not a paste.
//
// Both work on any X11 display. On a Wayland desktop they work through
// XWayland where the compositor keeps the two clipboards in step, as GNOME's
// does; see docs/CLIPBOARD.md for what was tested.
//
// What cannot be had: the swap comes after the copy. A program that reads
// the clipboard in the moment between the two, as a clipboard history tool
// does, gets the original.
package clip

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"claimtag/internal/secmem"
	"claimtag/internal/x11"
)

// DefaultLimit is the largest copy that is checked.
const DefaultLimit = 8 << 20

// DefaultPatience is how long the reading of one copy may take, from the
// question to the last piece.
const DefaultPatience = 30 * time.Second

const (
	answerWait = 2 * time.Second // how long the clipboard's owner has to answer
	pieceWait  = 5 * time.Second // and for each piece of a large value
)

// atoms are the names used on the wire, as the server numbers them.
type atoms struct {
	clipboard, targets, timestamp, incr  uint32
	utf8, text, plainUTF8, plainUTF8Caps uint32
	plain, released, hint                uint32
	transfer, clock                      uint32 // properties on our own window
}

// session is a connection with a window to work from.
type session struct {
	x   *x11.Conn
	win uint32
	a   atoms
	// serve, when set, answers a request for a selection this client owns
	// that arrives while it waits for something else. Without it, two
	// programs that each wait for the other's answer would both stand
	// still until one gives up.
	serve func(x11.Event)
	// transfers are the properties on our window that an owner writes its
	// answer to: a.transfer is the one in use, and after a transfer that did
	// not come to its end the next of them is.
	transfers []uint32
	turn      int
}

// transferNames is how many properties take turns. An owner that was given
// up on may still write to the one it was asked to use.
const transferNames = 4

// abandon leaves a transfer that did not come to its end. The next one uses
// another property, so that a late piece of this one is not taken for a
// piece of that one.
func (s *session) abandon() {
	if len(s.transfers) == 0 {
		s.transfers = []uint32{s.a.transfer}
	}
	s.turn = (s.turn + 1) % transferNames
	if s.turn == len(s.transfers) {
		a, err := s.x.Atom("_CLAIMTAG_TRANSFER_" + strconv.Itoa(s.turn))
		if err != nil {
			s.turn = 0
		} else {
			s.transfers = append(s.transfers, a)
		}
	}
	s.a.transfer = s.transfers[s.turn]
}

// isTransfer reports whether property is one that answers are written to.
func (s *session) isTransfer(property uint32) bool {
	if property == s.a.transfer {
		return true
	}
	for _, p := range s.transfers {
		if p == property {
			return true
		}
	}
	return false
}

// wait returns the first event that match accepts, and serves requests
// that arrive before it.
func (s *session) wait(match func(x11.Event) bool, timeout time.Duration) (x11.Event, error) {
	end := time.Now().Add(timeout)
	for {
		left := time.Until(end)
		if left <= 0 {
			return x11.Event{}, x11.ErrTimeout
		}
		ev, err := s.x.Wait(func(e x11.Event) bool {
			return match(e) || s.serve != nil && e.Kind == x11.SelectionRequest
		}, left)
		if err != nil || match(ev) {
			return ev, err
		}
		s.serve(ev)
	}
}

func open(display, authFile string) (*session, error) {
	x, err := x11.Dial(display, authFile)
	if err != nil {
		return nil, err
	}
	s := &session{x: x}
	for name, where := range map[string]*uint32{
		"CLIPBOARD": &s.a.clipboard, "TARGETS": &s.a.targets, "TIMESTAMP": &s.a.timestamp, "INCR": &s.a.incr,
		"UTF8_STRING": &s.a.utf8, "TEXT": &s.a.text,
		"text/plain;charset=utf-8": &s.a.plainUTF8, "text/plain;charset=UTF-8": &s.a.plainUTF8Caps, "text/plain": &s.a.plain,
		// Offered by 'claimtag clipboard copy': the guard leaves such a
		// clipboard alone. It is no secret and needs none: a program that
		// sets it holds the original already.
		"_CLAIMTAG_RELEASED": &s.a.released,
		// Read by clipboard history tools: "secret" asks them not to keep it.
		"x-kde-passwordManagerHint": &s.a.hint,
		"_CLAIMTAG_TRANSFER":        &s.a.transfer, "_CLAIMTAG_CLOCK": &s.a.clock,
	} {
		if *where, err = x.Atom(name); err != nil {
			x.Close()
			return nil, err
		}
	}
	if s.win, err = x.NewWindow(); err != nil {
		x.Close()
		return nil, err
	}
	return s, nil
}

var errRefused = errors.New("the owner of the clipboard gave no answer for this form")

// convert asks the owner of selection for it in the form target and returns
// what came, with its type. The whole of it has to arrive within the time
// given. The caller wipes data.
func (s *session) convert(selection, target uint32, limit int, within time.Duration) (typ uint32, data []byte, err error) {
	end := time.Now().Add(within)
	// left is the time for one answer: its own limit, and no more than is
	// left of the whole.
	left := func(one time.Duration) time.Duration { return min(one, time.Until(end)) }
	into := s.a.transfer
	if err := s.x.ConvertSelection(s.win, selection, target, into); err != nil {
		return 0, nil, err
	}
	ev, err := s.wait(func(e x11.Event) bool {
		return e.Kind == x11.SelectionNotify && e.Requestor == s.win && e.Selection == selection && e.Target == target &&
			(e.Property == x11.None || e.Property == into)
	}, left(answerWait))
	if err != nil {
		s.abandon() // the answer may still come, and is then not this one's
		return 0, nil, err
	}
	if ev.Property == x11.None {
		return 0, nil, errRefused
	}
	typ, _, data, err = s.x.GetProperty(s.win, into, true, limit)
	if err != nil || typ != s.a.incr {
		return typ, data, err
	}
	// A large value comes in pieces (ICCCM 2.7.2). Deleting the property,
	// as the read above did, tells the owner to begin. Each piece is then
	// written to the same property, and one of no length ends it.
	var all []byte
	tooLarge := false
	for {
		_, err := s.wait(func(e x11.Event) bool {
			return e.Kind == x11.PropertyNotify && e.Window == s.win && e.Property == into && !e.Deleted
		}, left(pieceWait))
		if err != nil {
			secmem.Wipe(all)
			s.abandon()
			return 0, nil, err
		}
		pieceType, _, piece, err := s.x.GetProperty(s.win, into, true, limit)
		if errors.Is(err, x11.ErrTooLarge) {
			tooLarge = true
			continue
		}
		if err != nil {
			secmem.Wipe(all)
			s.abandon()
			return 0, nil, err
		}
		if pieceType == x11.None {
			continue // word of an earlier write; the property is not there now
		}
		if len(piece) == 0 {
			if tooLarge {
				secmem.Wipe(all)
				return 0, nil, x11.ErrTooLarge
			}
			return pieceType, all, nil
		}
		if tooLarge || len(all)+len(piece) > limit {
			// The rest is still read, so that the owner is not left
			// waiting, and thrown away.
			tooLarge = true
			secmem.Wipe(piece)
			continue
		}
		all = grow(all, piece)
		secmem.Wipe(piece)
	}
}

// grow appends without leaving a copy of the old content behind.
func grow(all, piece []byte) []byte {
	if len(all)+len(piece) <= cap(all) {
		return append(all, piece...)
	}
	bigger := make([]byte, len(all), 2*cap(all)+len(piece))
	copy(bigger, all)
	secmem.Wipe(all)
	return append(bigger, piece...)
}

// own makes this client the owner of selection and says whether it now is.
func (s *session) own(selection uint32) (at uint32, ok bool, err error) {
	if at, err = s.x.Timestamp(s.win, s.a.clock); err != nil {
		return 0, false, err
	}
	ok, err = s.ownAt(selection, at)
	return at, ok, err
}

// ownAt takes selection as of the server's time at. The server passes the
// request over when the selection changed hands after that time: whoever
// took it then keeps it, and ok is false.
func (s *session) ownAt(selection, at uint32) (ok bool, err error) {
	if err = s.x.SetSelectionOwner(s.win, selection, at); err != nil {
		return false, err
	}
	owner, err := s.x.SelectionOwner(selection)
	return owner == s.win, err
}

// offer is what this client, as owner, gives to those who ask.
type offer struct {
	text  []byte            // UTF-8
	at    uint32            // since when
	marks map[uint32][]byte // further forms with a fixed answer
	// notYet lists the text among the forms and refuses the text itself.
	notYet bool
}

// answer serves one request for a selection this client owns. An offer of
// nil refuses. It reports whether the text itself was given.
func (s *session) answer(ev x11.Event, o *offer) (gaveText bool) {
	property := ev.Property
	if property == x11.None {
		property = ev.Target // a requestor from before the ICCCM
	}
	err := errRefused
	if o != nil {
		switch t := ev.Target; {
		case t == s.a.targets:
			forms := []uint32{s.a.targets, s.a.timestamp, s.a.utf8, s.a.plainUTF8, s.a.plain, s.a.text}
			if isLatin1(o.text) {
				forms = append(forms, x11.AtomString)
			}
			for mark := range o.marks {
				forms = append(forms, mark)
			}
			err = s.x.ChangeProperty(ev.Requestor, property, x11.AtomAtom, 32, x11.Words(forms...))
		case t == s.a.timestamp:
			err = s.x.ChangeProperty(ev.Requestor, property, x11.AtomInteger, 32, x11.Words(o.at))
		case o.notYet && (t == s.a.utf8 || t == s.a.plainUTF8 || t == s.a.plainUTF8Caps || t == s.a.plain || t == s.a.text || t == x11.AtomString):
			// refused: err stays as it is
		case t == s.a.utf8 || t == s.a.plainUTF8 || t == s.a.plainUTF8Caps || t == s.a.plain:
			err = s.give(ev.Requestor, property, t, o.text)
			gaveText = err == nil
		case t == s.a.text:
			// TEXT lets the owner pick the encoding.
			err = s.give(ev.Requestor, property, s.a.utf8, o.text)
			gaveText = err == nil
		case t == x11.AtomString:
			// STRING is Latin-1 by definition.
			if latin, ok := toLatin1(o.text); ok {
				err = s.give(ev.Requestor, property, x11.AtomString, latin)
				secmem.Wipe(latin)
				gaveText = err == nil
			}
		default:
			if value, ok := o.marks[t]; ok {
				err = s.x.ChangeProperty(ev.Requestor, property, x11.AtomString, 8, value)
			}
		}
	}
	if err != nil {
		property = x11.None
		gaveText = false
	}
	s.x.SendSelectionNotify(ev.Requestor, ev.Selection, ev.Target, property, ev.Time)
	return gaveText
}

func (s *session) give(requestor, property, typ uint32, text []byte) error {
	if len(text) > s.x.MaxProperty() {
		return errors.New("too large for one request")
	}
	return s.x.ChangeProperty(requestor, property, typ, 8, text)
}

// isLatin1 says whether all characters of UTF-8 text exist in Latin-1.
func isLatin1(text []byte) bool {
	for len(text) > 0 {
		r, n := utf8.DecodeRune(text)
		if r > 0xff || r == utf8.RuneError && n == 1 {
			return false
		}
		text = text[n:]
	}
	return true
}

// toLatin1 converts UTF-8 text whose characters all exist in Latin-1.
func toLatin1(text []byte) ([]byte, bool) {
	out := make([]byte, 0, len(text))
	for len(text) > 0 {
		r, n := utf8.DecodeRune(text)
		if r > 0xff || r == utf8.RuneError && n == 1 {
			secmem.Wipe(out)
			return nil, false
		}
		out = append(out, byte(r))
		text = text[n:]
	}
	return out, true
}

// fromLatin1 converts Latin-1 text to UTF-8.
func fromLatin1(text []byte) []byte {
	out := make([]byte, 0, len(text)+len(text)/8)
	for _, b := range text {
		out = utf8.AppendRune(out, rune(b))
	}
	return out
}

// Guard swaps a copied secret for its mask.
type Guard struct {
	Display  string
	AuthFile string
	// Primary also guards what is marked with the mouse and pasted with
	// the middle button.
	Primary bool
	// Mask returns text with each known original replaced by its mask, and
	// how many were found. An error means the vault could not be asked.
	Mask func(text []byte) (masked []byte, found int, err error)
	// Logf gets one line for each thing worth telling. It is never given
	// anything that was on the clipboard.
	Logf func(format string, args ...any)
	// Limit is the largest copy that is checked; DefaultLimit when zero.
	Limit int
	// Patience is how long the reading of one copy may take, the pieces of
	// a large one included; DefaultPatience when zero. A program that sends
	// its copy slower than that is given up on, and the log says so: while
	// one copy is read, no other is checked.
	Patience time.Duration
	// onlyPrimary leaves the clipboard itself alone. It is for the check on
	// a person's own desktop (live_test.go), which must not touch what they
	// have copied.
	onlyPrimary bool

	s        *session
	held     map[uint32]*offer
	again    map[uint32]*repeat
	paused   map[uint32]time.Time
	lastFail string
	key      []byte // for the fingerprints in again; made at start, never stored
}

// A program that puts the same text back whenever its copy is swapped would
// have the two take the clipboard from each other without end. So the guard
// counts how often in a row it swapped the very same text.
const (
	swapsAllowed = 5
	swapsWithin  = 3 * time.Second
	pauseFor     = 10 * time.Second
)

// repeat remembers the last text that was swapped on a selection, as a keyed
// fingerprint, and how often it has come back.
type repeat struct {
	print [sha256.Size]byte
	times []time.Time
}

// comesBack reports whether this very text has now been swapped more often,
// in a short time, than a person copying it could account for.
func (g *Guard) comesBack(selection uint32, text []byte, now time.Time) bool {
	mac := hmac.New(sha256.New, g.key)
	mac.Write(text)
	var print [sha256.Size]byte
	mac.Sum(print[:0])
	r := g.again[selection]
	if r == nil || r.print != print {
		g.again[selection] = &repeat{print: print, times: []time.Time{now}}
		return false
	}
	recent := r.times[:0]
	for _, t := range r.times {
		if now.Sub(t) < swapsWithin {
			recent = append(recent, t)
		}
	}
	r.times = append(recent, now)
	return len(r.times) > swapsAllowed
}

// Run guards the clipboard until the connection to the display ends, and
// returns why it ended.
func (g *Guard) Run() error {
	s, err := open(g.Display, g.AuthFile)
	if err != nil {
		return err
	}
	defer s.x.Close()
	g.s, g.held, g.again, g.paused = s, map[uint32]*offer{}, map[uint32]*repeat{}, map[uint32]time.Time{}
	g.key = make([]byte, 32)
	if _, err := rand.Read(g.key); err != nil {
		return err
	}
	s.serve = func(ev x11.Event) { s.answer(ev, g.held[ev.Selection]) }
	if g.Limit <= 0 {
		g.Limit = DefaultLimit
	}
	if g.Patience <= 0 {
		g.Patience = DefaultPatience
	}
	if g.Logf == nil {
		g.Logf = func(string, ...any) {}
	}
	watched := []uint32{s.a.clipboard}
	if g.Primary {
		watched = append(watched, x11.AtomPrimary)
	}
	if g.onlyPrimary {
		watched = []uint32{x11.AtomPrimary}
	}
	for _, selection := range watched {
		if err := s.x.WatchSelection(s.win, selection); err != nil {
			return err
		}
	}
	g.Logf("watching the clipboard of display %s", g.Display)
	// What is there now was copied before this program started.
	for _, selection := range watched {
		g.check(selection)
	}
	for {
		ev, err := s.x.Next(0)
		if err != nil {
			return err
		}
		switch ev.Kind {
		case x11.OwnerChanged:
			// The event may be old by now: two copies can follow each
			// other faster than one is checked. The server is asked who
			// the owner is at this moment.
			owner, err := s.x.SelectionOwner(ev.Selection)
			if err != nil {
				return err
			}
			if owner == s.win {
				continue // our own swap
			}
			delete(g.held, ev.Selection)
			if owner != x11.None {
				g.check(ev.Selection)
			}
		case x11.SelectionClear:
			delete(g.held, ev.Selection)
		case x11.SelectionRequest:
			s.answer(ev, g.held[ev.Selection])
		case x11.PropertyNotify:
			// Something was written to a property that answers arrive in,
			// and no answer is being read now: a late piece from a program
			// that was given up on. It may be a copy's text. It is not
			// left on the window for others to read.
			if ev.Window == s.win && !ev.Deleted && s.isTransfer(ev.Property) {
				s.x.DeleteProperty(s.win, ev.Property)
			}
		}
	}
}

// unread says that a copy was not checked because its owner did not send it
// in time. A refusal is not worth a line: a program may offer a picture and
// no text, or have gone.
func (g *Guard) unread(err error) {
	if errors.Is(err, x11.ErrTimeout) {
		g.Logf("a copy was not checked: the program that holds it did not send it in time")
	}
}

// check reads a selection and takes it over if a known secret is in it.
func (g *Guard) check(selection uint32) {
	s := g.s
	seen := time.Now()
	if until, ok := g.paused[selection]; ok {
		if time.Now().Before(until) {
			return
		}
		delete(g.paused, selection)
	}
	// The server's time, before the copy is read. The clipboard is taken as
	// of this time: if somebody copies while this copy is read and checked,
	// the server passes the request over, and the newer copy is not
	// replaced by the older text.
	at, err := s.x.Timestamp(s.win, s.a.clock)
	if err != nil {
		return
	}
	_, list, err := s.convert(selection, s.a.targets, 64<<10, g.Patience)
	if err != nil {
		// No owner any more, or one that does not say what it has.
		g.unread(err)
		return
	}
	forms := x11.Numbers(list)
	has := func(form uint32) bool {
		for _, f := range forms {
			if f == form {
				return true
			}
		}
		return false
	}
	if has(s.a.released) {
		return // put there on purpose by 'claimtag clipboard copy'
	}
	target := x11.None
	for _, form := range []uint32{s.a.utf8, s.a.plainUTF8, s.a.plainUTF8Caps, x11.AtomString, s.a.text, s.a.plain} {
		if has(form) {
			target = form
			break
		}
	}
	if target == x11.None {
		return // a picture, a file, anything but text
	}
	_, text, err := s.convert(selection, target, g.Limit, g.Patience)
	if errors.Is(err, x11.ErrTooLarge) {
		g.Logf("a copy of more than %d MiB was not checked", g.Limit>>20)
		return
	}
	if err != nil {
		g.unread(err)
		return
	}
	defer func() { secmem.Wipe(text) }()
	if target == x11.AtomString && !utf8.Valid(text) {
		latin := text
		text = fromLatin1(latin)
		secmem.Wipe(latin)
	}
	masked, found, err := g.Mask(text)
	if err != nil {
		if msg := err.Error(); msg != g.lastFail {
			g.lastFail = msg
			g.Logf("copies are not checked for now: %s", msg)
		}
		return
	}
	if g.lastFail != "" {
		g.lastFail = ""
		g.Logf("copies are checked again")
	}
	if found == 0 {
		return
	}
	if len(masked) > s.x.MaxProperty() {
		g.Logf("a copy with a secret in it is too large to be replaced on this display")
		return
	}
	if now := time.Now(); g.comesBack(selection, text, now) {
		delete(g.again, selection)
		g.paused[selection] = now.Add(pauseFor)
		g.Logf("another program puts the original back each time it is swapped; the clipboard is left alone for %d seconds", int(pauseFor.Seconds()))
		return
	}
	ok, err := s.ownAt(selection, at)
	if err != nil || !ok {
		return // somebody copied again meanwhile; that copy is checked next
	}
	g.held[selection] = &offer{text: masked, at: at}
	// The time says how long the original was there for others to read,
	// counted from the moment this program learned of the copy.
	g.Logf("a copy held %s; the clipboard now holds the mask (%.1f ms after the copy was seen)", plural(found, "known secret"), float64(time.Since(seen).Microseconds())/1000)
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// Release puts an original on the clipboard for one paste.
type Release struct {
	Display  string
	AuthFile string
	// Value is the original. The caller wipes it when Run returns.
	Value []byte
	// For is how long the original stays at most.
	For time.Duration
	// Ready is called once the clipboard gives the value to a paste.
	Ready func()
	// Stop, when closed, ends Run: the clipboard is given up first.
	Stop <-chan struct{}
}

// ErrStopped is what Run returns when Stop ended it.
var ErrStopped = errors.New("stopped")

// How long after the first paste the same program may ask again. Some ask
// twice for one paste, in two forms.
const pasteGrace = 400 * time.Millisecond

// How long after taking the clipboard a request for the text itself is
// refused. A desktop's keeper of the clipboard reads a new clipboard at once,
// to offer it again when the program that owned it has gone. GNOME's window
// manager does this 1 to 2 ms after the copy, and takes no notice of the
// hint for history tools. Served, that read would use up the one paste, and
// the keeper would put the original back on the clipboard if this program
// were killed. Refused, the keeper has nothing to keep. A person needs far
// longer than this to paste, and is told only afterwards that it can be done.
const settle = 250 * time.Millisecond

// How often Run looks whether it was told to stop.
const stopCheck = 100 * time.Millisecond

var errTaken = errors.New("another program took the clipboard in the same moment; nothing was put on it")

// Run serves the value until it was pasted once, the time is over, Stop was
// closed, or another program took the clipboard. Then the clipboard is
// cleared, unless it already belongs to someone else. It reports whether a
// paste happened.
func (r *Release) Run() (pasted bool, err error) {
	s, err := open(r.Display, r.AuthFile)
	if err != nil {
		return false, err
	}
	defer s.x.Close()
	at, ok, err := s.own(s.a.clipboard)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, errTaken
	}
	// Give the clipboard up: it then holds nothing. The time is the one
	// this client took it at, so the server does nothing if another program
	// has taken the clipboard since. The question after it makes sure the
	// server has acted before the connection closes. Giving it up in so
	// many words matters: a keeper offers again what it holds of a program
	// that just went away, and not what a program took back itself.
	giveUp := func() {
		s.x.SetSelectionOwner(x11.None, s.a.clipboard, at)
		s.x.SelectionOwner(s.a.clipboard)
	}
	o := &offer{text: r.Value, at: at, notYet: true, marks: map[uint32][]byte{
		s.a.released: []byte("1"),
		s.a.hint:     []byte("secret"),
	}}
	from := time.Now().Add(settle) // from when a paste gets the text
	end := from.Add(r.For)
	var first uint32
	for {
		select {
		case <-r.Stop:
			giveUp()
			return pasted, ErrStopped
		default:
		}
		wait := time.Until(end)
		if o.notYet {
			if wait = time.Until(from); wait <= 0 {
				o.notYet = false
				if r.Ready != nil {
					r.Ready()
				}
				continue
			}
		}
		if wait <= 0 {
			break
		}
		ev, err := s.x.Next(min(wait, stopCheck))
		if errors.Is(err, x11.ErrTimeout) {
			continue
		}
		if err != nil {
			return pasted, err
		}
		switch ev.Kind {
		case x11.SelectionClear:
			if ev.Selection != s.a.clipboard {
				continue
			}
			if o.notYet {
				return false, errTaken
			}
			return pasted, nil // somebody copied something else: nothing to clear
		case x11.SelectionRequest:
			// One paste is one program: it may ask again for a moment,
			// from the same window or, as a desktop does that passes a
			// paste on for other programs, from a new one each time.
			if ev.Selection != s.a.clipboard || pasted && !s.x.SameClient(ev.Requestor, first) {
				s.answer(ev, nil)
				continue
			}
			if s.answer(ev, o) && !pasted {
				pasted, first = true, ev.Requestor
				if grace := time.Now().Add(pasteGrace); grace.Before(end) {
					end = grace
				}
			}
		}
	}
	giveUp()
	return pasted, nil
}
