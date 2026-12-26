package x11

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseDisplay(t *testing.T) {
	for in, want := range map[string]string{":0": "0", ":1.0": "1", "unix:12": "12", "host/unix:3.1": "3", ":99": "99"} {
		if got, err := parseDisplay(in); err != nil || got != want {
			t.Errorf("%q: display number %q, %v; want %q", in, got, err, want)
		}
	}
	// Another machine, or nonsense: refused before anything is connected to.
	for _, in := range []string{"", "0", "example.org:0", "10.0.0.1:0.0", ":", ":x", ":1x", "localhost:0", ":-1"} {
		if got, err := parseDisplay(in); err == nil {
			t.Errorf("%q was taken for local display %q", in, got)
		}
	}
}

func authRecord(family uint16, address, number, name string, data []byte) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, family)
	for _, f := range [][]byte{[]byte(address), []byte(number), []byte(name), data} {
		binary.Write(&b, binary.BigEndian, uint16(len(f)))
		b.Write(f)
	}
	return b.Bytes()
}

func TestXauthority(t *testing.T) {
	var file []byte
	file = append(file, authRecord(0, "\x7f\x00\x00\x01", "0", cookieName, []byte("internet-family"))...)
	file = append(file, authRecord(familyLocal, "otherhost", "0", cookieName, []byte("other-host-----"))...)
	file = append(file, authRecord(familyLocal, "myhost", "0", "XDM-AUTHORIZATION-1", []byte("other-scheme---"))...)
	file = append(file, authRecord(familyLocal, "myhost", "7", cookieName, []byte("display-seven--"))...)
	file = append(file, authRecord(familyLocal, "myhost", "", cookieName, []byte("any-display----"))...)
	file = append(file, authRecord(familyWild, "", "3", cookieName, []byte("any-host-three-"))...)
	path := filepath.Join(t.TempDir(), "Xauthority")
	if err := os.WriteFile(path, append(file, 0x01), 0o600); err != nil { // one stray byte at the end
		t.Fatal(err)
	}
	entries := readAuth(path)
	if len(entries) != 6 {
		t.Fatalf("%d entries read, want 6", len(entries))
	}
	for _, c := range []struct{ host, number, want string }{
		{"myhost", "7", "display-seven--"},
		{"myhost", "0", "any-display----"},
		{"elsewhere", "3", "any-host-three-"},
		{"elsewhere", "0", ""},
		{"otherhost", "0", "other-host-----"},
	} {
		name, data := pickAuth(entries, c.host, c.number)
		if string(data) != c.want || (c.want != "") != (name == cookieName) {
			t.Errorf("host %s, display %s: cookie %q under %q, want %q", c.host, c.number, data, name, c.want)
		}
	}
	// A file that is missing, or cut off in the middle, gives what could be read.
	if got := readAuth(filepath.Join(t.TempDir(), "none")); got != nil {
		t.Errorf("a missing file gave %d entries", len(got))
	}
	os.WriteFile(path, file[:len(file)-5], 0o600)
	if got := readAuth(path); len(got) != 5 {
		t.Errorf("a file cut off in its last record gave %d entries, want 5", len(got))
	}
}

func TestEncode(t *testing.T) {
	// A small request: four bytes of header, the length in units of four.
	b, err := encode(18, 2, []byte{1, 2, 3, 4, 5}, 1<<20)
	if err != nil || !bytes.Equal(b, []byte{18, 2, 3, 0, 1, 2, 3, 4, 5, 0, 0, 0}) {
		t.Errorf("a small request: % x, %v", b, err)
	}
	// The largest that fits 16 bits of length, and the first that does not.
	fits := make([]byte, 4*0xffff-4)
	if b, _ = encode(1, 0, fits, 1<<24); len(b) != 4*0xffff || le.Uint16(b[2:]) != 0xffff {
		t.Errorf("the largest small request has %d bytes and says %d", len(b), le.Uint16(b[2:]))
	}
	large := make([]byte, 4*0xffff)
	large[0] = 0xab
	b, err = encode(1, 0, large, 1<<24)
	if err != nil || len(b) != len(large)+8 || le.Uint16(b[2:]) != 0 || int(le.Uint32(b[4:])) != len(b)/4 || b[8] != 0xab {
		t.Errorf("a large request: %d bytes, %v", len(b), err)
	}
	// Over the server's limit: refused here, never sent.
	if _, err = encode(1, 0, large, 4*0xffff); err == nil {
		t.Error("a request over the limit was encoded")
	}
}

// fake is an X server for tests: it knows just the requests this client sends.
type fake struct {
	t      *testing.T
	conn   net.Conn
	mu     sync.Mutex
	seq    uint16
	atoms  map[string]uint32
	owner  uint32
	sizes  []int      // data lengths of ChangeProperty requests
	sent   [][]byte   // events handed to SendEvent
	before [][32]byte // events to send before the next reply
	prop   []byte     // what GetProperty answers
	refuse string
}

func (f *fake) reply(extra []byte, fill func(head []byte)) {
	head := make([]byte, 32)
	head[0] = 1
	le.PutUint16(head[2:], f.seq)
	le.PutUint32(head[4:], uint32(len(extra)/4))
	if fill != nil {
		fill(head)
	}
	for _, ev := range f.before {
		le.PutUint16(ev[2:], f.seq)
		f.conn.Write(ev[:])
	}
	f.before = nil
	f.conn.Write(append(head, extra...))
}

func (f *fake) event(fill func(ev []byte)) {
	ev := make([]byte, 32)
	le.PutUint16(ev[2:], f.seq)
	fill(ev)
	f.conn.Write(ev)
}

func (f *fake) serve() {
	defer f.conn.Close()
	head := make([]byte, 12)
	if _, err := io.ReadFull(f.conn, head); err != nil {
		return
	}
	io.ReadFull(f.conn, make([]byte, pad4(int(le.Uint16(head[6:])))+pad4(int(le.Uint16(head[8:])))))
	if f.refuse != "" {
		body := make([]byte, pad4(len(f.refuse)))
		copy(body, f.refuse)
		out := []byte{0, byte(len(f.refuse)), 11, 0, 0, 0, byte(len(body) / 4), 0}
		f.conn.Write(append(out, body...))
		return
	}
	// One format, one screen, a vendor name of five letters.
	setup := make([]byte, 32+8+8+40)
	le.PutUint32(setup[4:], 0x00400000)
	le.PutUint32(setup[8:], 0x001fffff)
	le.PutUint16(setup[16:], 5)
	le.PutUint16(setup[18:], 0xffff)
	setup[20], setup[21] = 1, 1
	copy(setup[32:], "fakeX")
	le.PutUint32(setup[32+8+8:], 0x123)
	out := []byte{1, 0, 11, 0, 0, 0, 0, 0}
	le.PutUint16(out[6:], uint16(len(setup)/4))
	f.conn.Write(append(out, setup...))

	for {
		h := make([]byte, 4)
		if _, err := io.ReadFull(f.conn, h); err != nil {
			return
		}
		n := 4 * int(le.Uint16(h[2:]))
		if n == 0 { // a large request: the real length follows
			long := make([]byte, 4)
			io.ReadFull(f.conn, long)
			n = 4*int(le.Uint32(long)) - 4
		}
		body := make([]byte, n-4)
		if _, err := io.ReadFull(f.conn, body); err != nil {
			return
		}
		f.mu.Lock()
		f.seq++
		u := func(at int) uint32 { return le.Uint32(body[at:]) }
		switch op, minor := h[0], h[1]; {
		case op == 98:
			name := string(body[4 : 4+le.Uint16(body)])
			f.reply(nil, func(p []byte) {
				switch name {
				case "BIG-REQUESTS":
					p[8], p[9] = 1, 133
				case "XFIXES":
					p[8], p[9], p[10] = 1, 138, 87
				}
			})
		case op == 133:
			f.reply(nil, func(p []byte) { le.PutUint32(p[8:], 4194303) })
		case op == 138 && minor == 0:
			f.reply(nil, func(p []byte) { le.PutUint32(p[8:], 1) })
		case op == 16:
			name := string(body[4 : 4+le.Uint16(body)])
			if _, ok := f.atoms[name]; !ok {
				f.atoms[name] = uint32(100 + len(f.atoms))
			}
			f.reply(nil, func(p []byte) { le.PutUint32(p[8:], f.atoms[name]) })
		case op == 43:
			f.reply(nil, nil)
		case op == 18:
			f.sizes = append(f.sizes, int(u(16)))
			if u(0) == 0xdead { // a window that has gone
				f.conn.Write([]byte{0, 3, byte(f.seq), byte(f.seq >> 8), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
			} else if minor == 2 {
				win, property := u(0), u(4)
				f.event(func(ev []byte) {
					ev[0] = 28
					le.PutUint32(ev[4:], win)
					le.PutUint32(ev[8:], property)
					le.PutUint32(ev[12:], 4242)
				})
			}
		case op == 20:
			extra := make([]byte, pad4(len(f.prop)))
			copy(extra, f.prop)
			f.reply(extra, func(p []byte) {
				p[1] = 8
				le.PutUint32(p[8:], AtomString)
				le.PutUint32(p[16:], uint32(len(f.prop)))
			})
		case op == 22:
			f.owner = u(0)
		case op == 23:
			f.reply(nil, func(p []byte) { le.PutUint32(p[8:], f.owner) })
		case op == 25:
			f.sent = append(f.sent, append([]byte(nil), body[8:]...))
		}
		f.mu.Unlock()
	}
}

// socketPair is two ends of a local connection. Unlike net.Pipe it has a
// buffer, as the socket of a real X server has: both sides may write at once.
func socketPair(t *testing.T) (client, server net.Conn) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, _ := l.Accept()
		accepted <- c
	}()
	client, err = net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if server = <-accepted; server == nil {
		t.Fatal("no connection was accepted")
	}
	return client, server
}

func dialFake(t *testing.T, f *fake) *Conn {
	t.Helper()
	client, server := socketPair(t)
	f.t, f.conn, f.atoms = t, server, map[string]uint32{}
	go f.serve()
	c, err := handshake(client, cookieName, []byte("0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestConversation(t *testing.T) {
	f := &fake{}
	c := dialFake(t, f)
	if c.Root != 0x123 || !c.HasSelectionEvents() || c.MaxProperty() < 16<<20-64 {
		t.Fatalf("after the opening: root %#x, selection events %v, largest property %d", c.Root, c.HasSelectionEvents(), c.MaxProperty())
	}
	// A name is asked for once.
	a1, _ := c.Atom("CLIPBOARD")
	a2, _ := c.Atom("CLIPBOARD")
	b1, _ := c.Atom("TARGETS")
	if a1 != a2 || a1 == b1 || len(f.atoms) != 2 {
		t.Errorf("atoms %d %d %d, %d asked for", a1, a2, b1, len(f.atoms))
	}
	win, err := c.NewWindow()
	if err != nil || win&^0x001fffff != 0x00400000 || win == 0x00400000 {
		t.Errorf("window id %#x, %v", win, err)
	}
	// The time comes from the event about a property of our own.
	if at, err := c.Timestamp(win, a1); err != nil || at != 4242 {
		t.Errorf("the server's time: %d, %v", at, err)
	}
	// A write to a window that has gone is an error for that write only.
	var xe *Error
	if err := c.ChangeProperty(0xdead, a1, AtomString, 8, []byte("x")); !errors.As(err, &xe) || xe.Code != 3 || !strings.Contains(err.Error(), "BadWindow") {
		t.Errorf("a write to a window that has gone: %v", err)
	}
	if err := c.ChangeProperty(win, a1, AtomString, 8, []byte("abc")); err != nil {
		t.Errorf("the write after it: %v", err)
	}
	// More than 256 KiB goes in one large request.
	big := bytes.Repeat([]byte("0123456789abcdef"), 40000)
	if err := c.ChangeProperty(win, a1, AtomString, 8, big); err != nil {
		t.Fatal(err)
	}
	// Numbers are counted in units of the format.
	if err := c.ChangeProperty(win, a1, AtomAtom, 32, Words(1, 2, 3)); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	sizes := append([]int(nil), f.sizes...)
	f.mu.Unlock()
	if want := []int{0, 1, 3, len(big), 3}; len(sizes) != len(want) || sizes[3] != want[3] || sizes[4] != 3 || sizes[1] != 1 {
		t.Errorf("the server saw writes of %v, want %v", sizes, want)
	}
	// Owner, and what was read back.
	c.SetSelectionOwner(win, a1, 4242)
	if owner, err := c.SelectionOwner(a1); err != nil || owner != win {
		t.Errorf("owner %#x, %v", owner, err)
	}
	f.mu.Lock()
	f.prop = []byte("hello")
	f.mu.Unlock()
	typ, format, data, err := c.GetProperty(win, a1, true, 100)
	if err != nil || typ != AtomString || format != 8 || string(data) != "hello" {
		t.Errorf("a property: type %d, format %d, %q, %v", typ, format, data, err)
	}
	if _, _, _, err := c.GetProperty(win, a1, true, 4); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a property over the limit: %v", err)
	}
	// The answer to a request: an event of the right shape goes to the requestor.
	c.SendSelectionNotify(77, a1, b1, 0, 9)
	c.SelectionOwner(a1) // so that the server has read it
	f.mu.Lock()
	sent := f.sent
	f.mu.Unlock()
	if len(sent) != 1 || sent[0][0] != 31 || le.Uint32(sent[0][8:]) != 77 || le.Uint32(sent[0][12:]) != a1 || le.Uint32(sent[0][16:]) != b1 || le.Uint32(sent[0][20:]) != 0 || le.Uint32(sent[0][4:]) != 9 {
		t.Errorf("the event sent: % x", sent)
	}
}

func TestEventsKeepTheirOrder(t *testing.T) {
	f := &fake{}
	c := dialFake(t, f)
	clip, _ := c.Atom("CLIPBOARD")
	// Three events arrive before the answer to the next request.
	var ownerChanged, request, clear [32]byte
	ownerChanged[0] = 87
	le.PutUint32(ownerChanged[8:], 0xaaa)
	le.PutUint32(ownerChanged[12:], clip)
	request[0] = 30 | 0x80 // sent by another client: the top bit is set
	le.PutUint32(request[12:], 0xbbb)
	le.PutUint32(request[16:], clip)
	clear[0] = 29
	le.PutUint32(clear[12:], clip)
	var unknown [32]byte
	unknown[0] = 12 // an event this client has no use for
	f.mu.Lock()
	f.before = [][32]byte{ownerChanged, unknown, request, clear}
	f.mu.Unlock()
	if _, err := c.Atom("TARGETS"); err != nil {
		t.Fatal(err)
	}
	// The one in the middle can be taken first; the others keep their order.
	ev, err := c.Wait(func(e Event) bool { return e.Kind == SelectionRequest }, time.Second)
	if err != nil || ev.Requestor != 0xbbb || ev.Selection != clip {
		t.Fatalf("the request: %+v, %v", ev, err)
	}
	first, _ := c.Next(time.Second)
	second, _ := c.Next(time.Second)
	if first.Kind != OwnerChanged || first.Owner != 0xaaa || second.Kind != SelectionClear {
		t.Errorf("the other two: %+v then %+v", first, second)
	}
	// Nothing more: the wait ends on time, and the connection still works.
	start := time.Now()
	if _, err := c.Next(150 * time.Millisecond); !errors.Is(err, ErrTimeout) || time.Since(start) > 2*time.Second {
		t.Errorf("an empty wait: %v after %v", err, time.Since(start))
	}
	if _, err := c.Atom("UTF8_STRING"); err != nil {
		t.Errorf("after a wait that timed out: %v", err)
	}
	// The owner's window went away: an owner of none, whatever the event says.
	var gone [32]byte
	gone[0], gone[1] = 87, 1
	le.PutUint32(gone[8:], 0xccc)
	f.mu.Lock()
	f.before = [][32]byte{gone}
	f.mu.Unlock()
	c.Atom("TEXT")
	if ev, _ := c.Next(time.Second); ev.Kind != OwnerChanged || ev.Owner != None || !ev.Gone {
		t.Errorf("after the owner went away: %+v", ev)
	}
	// The owner gave the selection up itself: no owner, and not gone.
	var gaveUp [32]byte
	gaveUp[0] = 87
	le.PutUint32(gaveUp[12:], clip)
	f.mu.Lock()
	f.before = [][32]byte{gaveUp}
	f.mu.Unlock()
	c.Atom("TIMESTAMP")
	if ev, _ := c.Next(time.Second); ev.Kind != OwnerChanged || ev.Owner != None || ev.Gone {
		t.Errorf("after the owner gave it up: %+v", ev)
	}
}

func TestRefusedAndCutOff(t *testing.T) {
	client, server := socketPair(t)
	f := &fake{t: t, conn: server, refuse: "Authorization required, but no authorization protocol specified"}
	go f.serve()
	if _, err := handshake(client, "", nil); err == nil || !strings.Contains(err.Error(), "refused the connection: Authorization required") {
		t.Errorf("a refused connection: %v", err)
	}
	// The server goes away in the middle of the conversation.
	f = &fake{}
	c := dialFake(t, f)
	f.conn.Close()
	if _, err := c.Atom("CLIPBOARD"); err == nil {
		t.Error("a request to a server that has gone gave no error")
	}
	if _, err := c.Next(time.Second); err == nil || errors.Is(err, ErrTimeout) {
		t.Errorf("a wait on a server that has gone: %v", err)
	}
}

// Two windows of one connection are one program; the server's own ids and
// those of another connection are not.
func TestSameClient(t *testing.T) {
	c := &Conn{idBase: 0x200000, idMask: 0x1fffff}
	for _, k := range []struct {
		a, b uint32
		same bool
	}{
		{0x200014, 0x200015, true},
		{0x200014, 0x200014, true},
		{0x200014, 0x3fffff, true},
		{0x200014, 0x400002, false},
		{0x200014, 0x14, false},
		{0x1200014, 0x200014, false},
	} {
		if got := c.SameClient(k.a, k.b); got != k.same {
			t.Errorf("SameClient(%#x, %#x) = %v, want %v", k.a, k.b, got, k.same)
		}
	}
}
