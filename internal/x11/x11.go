// Package x11 is a small X11 client: just enough of the protocol to watch a
// selection (the clipboard), read it and own it. It speaks to the server over
// its local socket and uses no C library.
//
// Everything here follows the X Window System Protocol, version 11, the
// XFIXES extension (for the "selection has a new owner" event) and the
// BIG-REQUESTS extension (for a clipboard larger than 256 KiB). The meaning
// of the selection requests is laid down in the ICCCM, section 2.
//
// A Conn is used from one goroutine.
package x11

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

var le = binary.LittleEndian

// Atoms that every server knows under a fixed number.
const (
	None        uint32 = 0
	AtomPrimary uint32 = 1
	AtomAtom    uint32 = 4
	AtomInteger uint32 = 19
	AtomString  uint32 = 31
)

// Kind says what an Event is about.
type Kind int

const (
	// OwnerChanged: a watched selection has a new owner, or none any more
	// (Owner is None). From XFIXES.
	OwnerChanged Kind = iota + 1
	// SelectionNotify: the answer to ConvertSelection. Property is None when
	// the owner refused.
	SelectionNotify
	// SelectionRequest: somebody asks this client, as owner, for the selection.
	SelectionRequest
	// SelectionClear: this client is no longer the owner.
	SelectionClear
	// PropertyNotify: a property on a window of this client was written or deleted.
	PropertyNotify
)

// Event is one of the few events this client understands.
type Event struct {
	Kind      Kind
	Window    uint32 // PropertyNotify, OwnerChanged
	Owner     uint32 // OwnerChanged, SelectionRequest, SelectionClear
	Requestor uint32 // SelectionRequest, SelectionNotify
	Selection uint32
	Target    uint32
	Property  uint32
	Time      uint32
	Deleted   bool // PropertyNotify: the property was deleted, not written
	// Gone, for OwnerChanged without an owner: the owner's window or program
	// went away. Otherwise the owner gave the selection up itself.
	Gone bool
}

// ErrTimeout is returned when nothing arrived in the time given.
var ErrTimeout = errors.New("the X server sent nothing in the time given")

// Error is an error packet from the server.
type Error struct {
	Code byte
}

func (e *Error) Error() string {
	names := map[byte]string{1: "BadRequest", 2: "BadValue", 3: "BadWindow", 5: "BadAtom", 8: "BadMatch", 10: "BadAccess", 11: "BadAlloc", 16: "BadLength", 17: "BadImplementation"}
	if n, ok := names[e.Code]; ok {
		return fmt.Sprintf("X error %d (%s)", e.Code, n)
	}
	return fmt.Sprintf("X error %d", e.Code)
}

const (
	replyWait  = 10 * time.Second // a server that takes longer to answer is taken for gone
	maxPacket  = 64 << 20         // more than this in one packet from the server is refused
	maxPending = 10000            // events kept while something else is waited for
)

// Conn is a connection to an X server.
type Conn struct {
	c       net.Conn
	seq     uint16
	Root    uint32
	idBase  uint32
	idMask  uint32
	idNext  uint32
	maxReq  int // the largest request the server takes, in bytes
	pending []Event
	atoms   map[string]uint32

	hasXFixes  bool
	xfixesOp   byte
	xfixesEvnt byte
}

var errOtherUser = errors.New("its socket is held by another user of this machine")

// allowedServer says whether a display whose socket is held by user uid may
// be used by user self. A real X server runs as the user or as root. Root
// itself may use anybody's display.
func allowedServer(uid, self int) error {
	if uid == self || uid == 0 || self == 0 {
		return nil
	}
	return fmt.Errorf("%w (user id %d), not by you and not by root", errOtherUser, uid)
}

// Dial connects to a local display such as ":0". authFile is the Xauthority
// file; when it is empty, $XAUTHORITY and then ~/.Xauthority are used.
func Dial(display, authFile string) (*Conn, error) {
	number, err := parseDisplay(display)
	if err != nil {
		return nil, err
	}
	var sock net.Conn
	var refused error
	// The socket in /tmp, then the one with an abstract name (Linux).
	for _, addr := range []string{"/tmp/.X11-unix/X" + number, "@/tmp/.X11-unix/X" + number} {
		c, dialErr := net.DialTimeout("unix", addr, 5*time.Second)
		if dialErr != nil {
			err = dialErr
			continue
		}
		// Before a byte is sent: the first thing sent is the authorisation.
		if checkErr := checkServer(c); checkErr != nil {
			c.Close()
			refused = fmt.Errorf("display %s is not used: %w", display, checkErr)
			continue
		}
		sock = c
		break
	}
	if sock == nil && refused != nil {
		return nil, refused
	}
	if sock == nil {
		return nil, fmt.Errorf("no X server answers on display %s: %w", display, err)
	}
	host, _ := os.Hostname()
	name, data := pickAuth(readAuth(authPath(authFile)), host, number)
	return handshake(sock, name, data)
}

// handshake opens the conversation on a connected socket.
func handshake(sock net.Conn, authName string, authData []byte) (*Conn, error) {
	c := &Conn{c: sock, atoms: map[string]uint32{}}
	if err := c.setup(authName, authData); err != nil {
		sock.Close()
		return nil, err
	}
	if err := c.extensions(); err != nil {
		sock.Close()
		return nil, err
	}
	return c, nil
}

// Close ends the connection. The server then drops this client's windows and
// any selection it owned.
func (c *Conn) Close() error { return c.c.Close() }

func pad4(n int) int { return (n + 3) &^ 3 }

// setup is the opening exchange: byte order, protocol version and the
// authorisation, then the server's description of itself.
func (c *Conn) setup(authName string, authData []byte) error {
	req := make([]byte, 12+pad4(len(authName))+pad4(len(authData)))
	req[0] = 'l' // least significant byte first
	le.PutUint16(req[2:], 11)
	le.PutUint16(req[6:], uint16(len(authName)))
	le.PutUint16(req[8:], uint16(len(authData)))
	copy(req[12:], authName)
	copy(req[12+pad4(len(authName)):], authData)
	c.c.SetDeadline(time.Now().Add(replyWait))
	defer c.c.SetDeadline(time.Time{})
	_, err := c.c.Write(req)
	clear(req)
	if err != nil {
		return err
	}
	head := make([]byte, 8)
	if _, err := io.ReadFull(c.c, head); err != nil {
		return fmt.Errorf("the X server closed the connection during set-up: %w", err)
	}
	rest := make([]byte, 4*int(le.Uint16(head[6:])))
	if _, err := io.ReadFull(c.c, rest); err != nil {
		return fmt.Errorf("the X server closed the connection during set-up: %w", err)
	}
	switch head[0] {
	case 1:
		return c.parseSetup(rest)
	case 0:
		reason := rest
		if n := int(head[1]); n < len(reason) {
			reason = reason[:n]
		}
		return fmt.Errorf("the X server refused the connection: %s", printable(reason))
	}
	return errors.New("the X server asks for an authorisation step that is not supported")
}

// parseSetup reads what is needed from the server's description: the range
// of ids this client may use, the largest request, and the root window of
// the first screen.
func (c *Conn) parseSetup(b []byte) error {
	if len(b) < 32 {
		return errors.New("the X server's set-up message is too short")
	}
	c.idBase = le.Uint32(b[4:])
	c.idMask = le.Uint32(b[8:])
	vendor := int(le.Uint16(b[16:]))
	c.maxReq = 4 * int(le.Uint16(b[18:]))
	screens, formats := int(b[20]), int(b[21])
	root := 32 + pad4(vendor) + 8*formats
	if screens < 1 || len(b) < root+4 || c.idMask == 0 {
		return errors.New("the X server's set-up message is not as expected")
	}
	c.Root = le.Uint32(b[root:])
	return nil
}

// extensions switches on large requests where the server has them, and
// finds XFIXES.
func (c *Conn) extensions() error {
	if ok, op, _, err := c.extension("BIG-REQUESTS"); err != nil {
		return err
	} else if ok {
		seq, err := c.request(op, 0, nil)
		if err != nil {
			return err
		}
		p, err := c.reply(seq)
		if err != nil {
			return err
		}
		if n := int64(le.Uint32(p[8:])) * 4; n > int64(c.maxReq) {
			c.maxReq = int(min(n, maxPacket))
		}
	}
	ok, op, ev, err := c.extension("XFIXES")
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	// The version has to be agreed before any other XFIXES request.
	// Version 1 is enough: it has the selection events.
	body := make([]byte, 8)
	le.PutUint32(body, 1)
	seq, err := c.request(op, 0, body)
	if err != nil {
		return err
	}
	if _, err := c.reply(seq); err != nil {
		return err
	}
	c.hasXFixes, c.xfixesOp, c.xfixesEvnt = true, op, ev
	return nil
}

func (c *Conn) extension(name string) (present bool, opcode, firstEvent byte, err error) {
	seq, err := c.request(98, 0, named(name))
	if err != nil {
		return false, 0, 0, err
	}
	p, err := c.reply(seq)
	if err != nil {
		return false, 0, 0, err
	}
	return p[8] != 0, p[9], p[10], nil
}

// named is the body of the two requests that carry one name.
func named(name string) []byte {
	body := make([]byte, 4+pad4(len(name)))
	le.PutUint16(body, uint16(len(name)))
	copy(body[4:], name)
	return body
}

// encode builds a request. One that does not fit the 16-bit length of the
// core protocol is written the BIG-REQUESTS way: a zero there, and the real
// length in four more bytes.
func encode(opcode, data byte, body []byte, maxReq int) ([]byte, error) {
	n := 4 + pad4(len(body))
	big := n/4 > 0xffff
	if big {
		n += 4
	}
	if n > maxReq {
		return nil, fmt.Errorf("a request of %d bytes is more than the X server takes (%d)", n, maxReq)
	}
	buf := make([]byte, n)
	buf[0], buf[1] = opcode, data
	if big {
		le.PutUint32(buf[4:], uint32(n/4))
		copy(buf[8:], body)
	} else {
		le.PutUint16(buf[2:], uint16(n/4))
		copy(buf[4:], body)
	}
	return buf, nil
}

// request sends one request and returns its sequence number.
func (c *Conn) request(opcode, data byte, body []byte) (uint16, error) {
	buf, err := encode(opcode, data, body, c.maxReq)
	if err != nil {
		return 0, err
	}
	c.seq++
	_, err = c.c.Write(buf)
	clear(buf) // it may hold what was on the clipboard
	return c.seq, err
}

// read returns the next packet: 32 bytes, and what follows them for a reply
// or a generic event. The deadline counts only until the packet begins, so
// that a packet is never left half read.
func (c *Conn) read(deadline time.Time) ([]byte, error) {
	head := make([]byte, 32)
	c.c.SetReadDeadline(deadline)
	n, err := c.c.Read(head)
	if n == 0 {
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return nil, ErrTimeout
		}
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return nil, fmt.Errorf("the connection to the X server ended: %w", err)
	}
	c.c.SetReadDeadline(time.Time{})
	if _, err := io.ReadFull(c.c, head[n:]); err != nil {
		return nil, fmt.Errorf("the connection to the X server ended: %w", err)
	}
	if head[0] != 1 && head[0]&0x7f != 35 {
		return head, nil
	}
	extra := 4 * int64(le.Uint32(head[4:]))
	if extra == 0 {
		return head, nil
	}
	if extra > maxPacket {
		return nil, errors.New("the X server sent a message that is too large")
	}
	full := make([]byte, 32+extra)
	copy(full, head)
	if _, err := io.ReadFull(c.c, full[32:]); err != nil {
		return nil, fmt.Errorf("the connection to the X server ended: %w", err)
	}
	return full, nil
}

// reply reads until the answer to request seq arrives. Events on the way are
// kept for Wait. An error for another request is one that nobody asked
// about, such as a write to a window that has gone, and is passed over.
func (c *Conn) reply(seq uint16) ([]byte, error) {
	for {
		p, err := c.read(time.Now().Add(replyWait))
		if err != nil {
			return nil, err
		}
		switch {
		case p[0] == 0:
			if le.Uint16(p[2:]) == seq {
				return nil, &Error{Code: p[1]}
			}
		case p[0] == 1:
			if le.Uint16(p[2:]) == seq {
				return p, nil
			}
		default:
			c.keep(p)
		}
	}
}

// check waits until the server has handled request seq, which has no answer
// of its own, and returns the error the server raised for it, if any. It
// does so by asking a question that always has an answer (GetInputFocus).
func (c *Conn) check(seq uint16) error {
	probe, err := c.request(43, 0, nil)
	if err != nil {
		return err
	}
	var failed error
	for {
		p, err := c.read(time.Now().Add(replyWait))
		if err != nil {
			return err
		}
		switch {
		case p[0] == 0 && le.Uint16(p[2:]) == seq:
			failed = &Error{Code: p[1]}
		case p[0] == 0 && le.Uint16(p[2:]) == probe:
			return &Error{Code: p[1]}
		case p[0] == 1 && le.Uint16(p[2:]) == probe:
			return failed
		case p[0] > 1:
			c.keep(p)
		}
	}
}

// keep turns an event packet into an Event and queues it. Events this
// client has no use for are dropped.
func (c *Conn) keep(p []byte) {
	var e Event
	u := func(at int) uint32 { return le.Uint32(p[at:]) }
	switch code := p[0] & 0x7f; { // the top bit marks an event another client sent
	case code == 28:
		e = Event{Kind: PropertyNotify, Window: u(4), Property: u(8), Time: u(12), Deleted: p[16] == 1}
	case code == 29:
		e = Event{Kind: SelectionClear, Time: u(4), Owner: u(8), Selection: u(12)}
	case code == 30:
		e = Event{Kind: SelectionRequest, Time: u(4), Owner: u(8), Requestor: u(12), Selection: u(16), Target: u(20), Property: u(24)}
	case code == 31:
		e = Event{Kind: SelectionNotify, Time: u(4), Requestor: u(8), Selection: u(12), Target: u(16), Property: u(20)}
	case c.hasXFixes && code == c.xfixesEvnt:
		// Subtype 0 is a new owner; 1 and 2 say the owner's window or
		// client has gone, and carry no owner.
		e = Event{Kind: OwnerChanged, Window: u(4), Owner: u(8), Selection: u(12), Time: u(16)}
		if p[1] != 0 {
			e.Owner, e.Gone = None, true
		}
	default:
		return
	}
	if len(c.pending) < maxPending {
		c.pending = append(c.pending, e)
	}
}

// Wait returns the first event that match accepts, and leaves the others,
// in order, for later calls. A timeout of zero waits without end.
func (c *Conn) Wait(match func(Event) bool, timeout time.Duration) (Event, error) {
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	seen := 0
	for {
		for i := seen; i < len(c.pending); i++ {
			if match(c.pending[i]) {
				e := c.pending[i]
				c.pending = append(c.pending[:i], c.pending[i+1:]...)
				return e, nil
			}
		}
		seen = len(c.pending)
		if timeout > 0 && !time.Now().Before(deadline) {
			return Event{}, ErrTimeout
		}
		p, err := c.read(deadline)
		if err != nil {
			return Event{}, err
		}
		if p[0] > 1 {
			c.keep(p)
		}
	}
}

// Next returns the next event.
func (c *Conn) Next(timeout time.Duration) (Event, error) {
	return c.Wait(func(Event) bool { return true }, timeout)
}

// Atom returns the number the server gives to a name.
func (c *Conn) Atom(name string) (uint32, error) {
	if a, ok := c.atoms[name]; ok {
		return a, nil
	}
	seq, err := c.request(16, 0, named(name))
	if err != nil {
		return 0, err
	}
	p, err := c.reply(seq)
	if err != nil {
		return 0, err
	}
	a := le.Uint32(p[8:])
	c.atoms[name] = a
	return a, nil
}

func words(v ...uint32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		le.PutUint32(b[4*i:], x)
	}
	return b
}

// Words is a property value of format 32 that holds these numbers.
func Words(v ...uint32) []byte { return words(v...) }

// Numbers reads a property value of format 32.
func Numbers(data []byte) []uint32 {
	out := make([]uint32, len(data)/4)
	for i := range out {
		out[i] = le.Uint32(data[4*i:])
	}
	return out
}

// NewWindow makes a window that is never shown. A client needs one to ask
// for a selection, to own one and to be told about its own properties.
func (c *Conn) NewWindow() (uint32, error) {
	// Ids are counted in the lowest bits the server left to this client.
	shift := 0
	for c.idMask>>shift&1 == 0 {
		shift++
	}
	c.idNext++
	id := c.idBase | (c.idNext<<shift)&c.idMask
	const (
		eventMask      = 0x00000800 // the value that follows is the event mask
		propertyChange = 0x00400000
	)
	// After the id and the parent: x and y (0, 0), width and height (1, 1),
	// border width and class (0: as the parent), the visual (0: as the
	// parent), then which values follow and the one value.
	body := words(id, c.Root, 0, 1|1<<16, 0, 0, eventMask, propertyChange)
	seq, err := c.request(1, 0, body)
	if err != nil {
		return 0, err
	}
	return id, c.check(seq)
}

// HasSelectionEvents says whether the server can tell this client when a
// selection gets a new owner (the XFIXES extension).
func (c *Conn) HasSelectionEvents() bool { return c.hasXFixes }

// WatchSelection asks for an OwnerChanged event on win whenever selection
// gets a new owner or loses it.
func (c *Conn) WatchSelection(win, selection uint32) error {
	if !c.hasXFixes {
		return errors.New("this X server has no XFIXES extension, so a change of the clipboard cannot be seen")
	}
	seq, err := c.request(c.xfixesOp, 2, words(win, selection, 1|2|4))
	if err != nil {
		return err
	}
	return c.check(seq)
}

// ConvertSelection asks the owner of selection to write it, as target, into
// property of win. The answer is a SelectionNotify event.
func (c *Conn) ConvertSelection(win, selection, target, property uint32) error {
	_, err := c.request(24, 0, words(win, selection, target, property, 0)) // time 0: now
	return err
}

// ErrTooLarge is returned by GetProperty for a value over the limit given.
var ErrTooLarge = errors.New("the value is larger than the limit")

// GetProperty reads a property of a window whole, and deletes it when asked
// to. A property that does not exist has type None. The caller owns data
// and wipes it if it may hold a secret.
func (c *Conn) GetProperty(win, property uint32, remove bool, limit int) (typ uint32, format byte, data []byte, err error) {
	del := byte(0)
	if remove {
		del = 1
	}
	// The length is asked for in units of four bytes.
	seq, err := c.request(20, del, words(win, property, 0, 0, uint32(limit/4+1)))
	if err != nil {
		return 0, 0, nil, err
	}
	p, err := c.reply(seq)
	if err != nil {
		return 0, 0, nil, err
	}
	defer clear(p)
	typ, format = le.Uint32(p[8:]), p[1]
	after := le.Uint32(p[12:])
	n := int(le.Uint32(p[16:])) * int(format) / 8
	if n > len(p)-32 {
		return 0, 0, nil, errors.New("the X server's answer is shorter than it says")
	}
	if after > 0 || n > limit {
		// The server deletes a property only when all of it was read.
		if remove {
			c.DeleteProperty(win, property)
		}
		return typ, format, nil, ErrTooLarge
	}
	data = make([]byte, n)
	copy(data, p[32:])
	return typ, format, data, nil
}

// DeleteProperty removes a property from a window.
func (c *Conn) DeleteProperty(win, property uint32) error {
	_, err := c.request(19, 0, words(win, property))
	return err
}

// ChangeProperty writes a property and reports whether the server took it:
// the window may belong to a client that has gone. format is 8 or 32.
func (c *Conn) ChangeProperty(win, property, typ uint32, format byte, data []byte) error {
	return c.changeProperty(0, win, property, typ, format, data)
}

func (c *Conn) changeProperty(mode byte, win, property, typ uint32, format byte, data []byte) error {
	body := make([]byte, 20+pad4(len(data)))
	defer clear(body)
	le.PutUint32(body, win)
	le.PutUint32(body[4:], property)
	le.PutUint32(body[8:], typ)
	body[12] = format
	le.PutUint32(body[16:], uint32(len(data)/(int(format)/8)))
	copy(body[20:], data)
	seq, err := c.request(18, mode, body)
	if err != nil {
		return err
	}
	return c.check(seq)
}

// SameClient reports whether two ids, such as two windows, belong to one
// connection. The server gives every connection a range of ids of its own,
// and a program may ask for a selection from a new window each time.
func (c *Conn) SameClient(a, b uint32) bool { return a&^c.idMask == b&^c.idMask }

// MaxProperty is the largest value ChangeProperty can write in one request.
func (c *Conn) MaxProperty() int { return c.maxReq - 32 }

// Timestamp returns the server's time now. A property of win is appended to
// with nothing, and the event the server sends about it carries the time;
// this is the way the ICCCM prescribes.
func (c *Conn) Timestamp(win, property uint32) (uint32, error) {
	const appendMode = 2
	if err := c.changeProperty(appendMode, win, property, AtomString, 8, nil); err != nil {
		return 0, err
	}
	e, err := c.Wait(func(e Event) bool {
		return e.Kind == PropertyNotify && e.Window == win && e.Property == property && !e.Deleted
	}, replyWait)
	return e.Time, err
}

// SetSelectionOwner makes win the owner of selection from time on. An owner
// of None leaves the selection without one. The server takes no notice when
// the selection changed hands after time, so ask SelectionOwner afterwards.
func (c *Conn) SetSelectionOwner(win, selection, at uint32) error {
	_, err := c.request(22, 0, words(win, selection, at))
	return err
}

// SelectionOwner returns the window that owns selection, or None.
func (c *Conn) SelectionOwner(selection uint32) (uint32, error) {
	seq, err := c.request(23, 0, words(selection))
	if err != nil {
		return 0, err
	}
	p, err := c.reply(seq)
	if err != nil {
		return 0, err
	}
	return le.Uint32(p[8:]), nil
}

// SendSelectionNotify answers a SelectionRequest. A property of None says
// the request was refused.
func (c *Conn) SendSelectionNotify(requestor, selection, target, property, at uint32) error {
	body := make([]byte, 8+32)
	le.PutUint32(body, requestor) // the window the event goes to; no event mask
	ev := body[8:]
	ev[0] = 31
	le.PutUint32(ev[4:], at)
	le.PutUint32(ev[8:], requestor)
	le.PutUint32(ev[12:], selection)
	le.PutUint32(ev[16:], target)
	le.PutUint32(ev[20:], property)
	_, err := c.request(25, 0, body)
	return err
}

func printable(b []byte) string {
	out := make([]byte, 0, len(b))
	for _, ch := range b {
		if ch >= 0x20 && ch < 0x7f {
			out = append(out, ch)
		}
	}
	return string(out)
}
