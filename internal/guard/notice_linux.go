package guard

import (
	"bytes"
	"encoding/binary"
	"os"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// The kernel asks the guard about opens. Two things happen without an open
// and decide what must be asked about next: a file is moved or linked into
// a protected place, and a folder is made in a protected folder or on the
// way to a listed path. inotify reports both, with the name, as they
// happen; the guard then marks what appeared.
//
// This is a notice after the fact, not a question: between the moment a
// file is moved into place and the moment it is marked lies about a
// millisecond. docs/GUARD.md says what that leaves open.

type notices struct {
	f  *os.File
	fd int

	mu   sync.Mutex
	by   map[int32]Place // by watch number: the folder, and its name in the settings
	full atomic.Bool     // the system's limit on watched folders was reached
}

func openNotices() (*notices, error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	return &notices{f: os.NewFile(uintptr(fd), "inotify"), fd: fd, by: map[int32]Place{}}, nil
}

// add watches a folder for what is made in it or moved into it. via is a
// path that leads to exactly that folder.
func (n *notices) add(via string, p Place) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.fd < 0 {
		return os.ErrClosed
	}
	wd, err := unix.InotifyAddWatch(n.fd, via, unix.IN_CREATE|unix.IN_MOVED_TO|unix.IN_ONLYDIR)
	if err != nil {
		return err
	}
	if _, known := n.by[int32(wd)]; !known {
		n.by[int32(wd)] = p
	}
	return nil
}

func (n *notices) place(wd int32) (Place, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	p, ok := n.by[wd]
	return p, ok
}

func (n *notices) close() {
	n.mu.Lock()
	n.fd = -1
	n.mu.Unlock()
	n.f.Close()
}

// A noticed is one thing that appeared in a watched folder.
type noticed struct {
	wd   int32
	name string
	dir  bool
	lost bool // the kernel dropped notices: look through everything
}

// read waits for notices.
func (n *notices) read(buf []byte) ([]noticed, error) {
	c, err := n.f.Read(buf)
	if err != nil {
		return nil, err
	}
	return n.parse(buf[:c]), nil
}

const noticeLen = 16 // struct inotify_event without the name

func (n *notices) parse(b []byte) []noticed {
	var out []noticed
	le := binary.NativeEndian
	for len(b) >= noticeLen {
		wd, mask, l := int32(le.Uint32(b[0:])), le.Uint32(b[4:]), int(le.Uint32(b[12:]))
		if l < 0 || noticeLen+l > len(b) {
			break
		}
		name := b[noticeLen : noticeLen+l]
		if i := bytes.IndexByte(name, 0); i >= 0 {
			name = name[:i]
		}
		switch {
		case mask&unix.IN_Q_OVERFLOW != 0:
			out = append(out, noticed{lost: true})
		case mask&unix.IN_IGNORED != 0:
			// The folder is gone, and the number may be given out again.
			n.mu.Lock()
			delete(n.by, wd)
			n.mu.Unlock()
		case len(name) > 0:
			out = append(out, noticed{wd: wd, name: string(name), dir: mask&unix.IN_ISDIR != 0})
		}
		b = b[noticeLen+l:]
	}
	return out
}
