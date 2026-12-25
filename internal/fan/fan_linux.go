// Package fan asks the Linux kernel to check with this program before a
// marked file is opened or read. It wraps fanotify permission events and
// nothing more. Opening a watch needs root.
//
// While a question is open the asking program waits in the kernel. If this
// program ends, the kernel lets every waiting program through and drops the
// marks: a watch fails open.
package fan

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sync"

	"golang.org/x/sys/unix"
)

// asked is what the kernel asks about: an open, and a read through a file
// that is already open. The second covers a file opened before the mark was
// set and one whose open file was handed over by another program.
const asked = unix.FAN_OPEN_PERM | unix.FAN_ACCESS_PERM

// Event is one question from the kernel.
type Event struct {
	// Fd is the file being opened or read, opened for this program by the
	// kernel. It is for asking which file it is; nothing is read from it.
	// Close it after the answer.
	Fd int
	// Pid is the process that asks, or 0 when it cannot be seen from here.
	Pid int
	// Pidfd is a handle on that process, or -1. With it a process number
	// that was given to a new process meanwhile is not mistaken for the old
	// one. Close it after use.
	Pidfd int
	// Read says that this is a read through an open file, not an open.
	Read bool
}

// Watch is an open fanotify group.
type Watch struct {
	f  *os.File
	mu sync.Mutex // marks against Close: the number of a closed file is given out again
	fd int        // -1 once closed
	// Pidfds says whether the kernel gives process handles (Linux 5.15 on).
	Pidfds bool
}

// Open starts a watch. The event queue has no limit: with one, a flood of
// opens would overflow it, and the kernel lets through what does not fit.
func Open() (*Watch, error) {
	const (
		base = unix.FAN_CLASS_CONTENT | unix.FAN_CLOEXEC | unix.FAN_NONBLOCK | unix.FAN_UNLIMITED_QUEUE | unix.FAN_UNLIMITED_MARKS
		// O_NONBLOCK: the kernel opens the file for us inside our read. A
		// named pipe put into a watched folder must not make that wait.
		files = unix.O_RDONLY | unix.O_LARGEFILE | unix.O_CLOEXEC | unix.O_NONBLOCK | unix.O_NOATIME
	)
	w := &Watch{Pidfds: true}
	fd, err := unix.FanotifyInit(base|unix.FAN_REPORT_PIDFD, files)
	if errors.Is(err, unix.EINVAL) {
		w.Pidfds = false
		fd, err = unix.FanotifyInit(base, files)
	}
	if err != nil {
		if errors.Is(err, unix.EPERM) {
			return nil, fmt.Errorf("the kernel refused (fanotify needs root with CAP_SYS_ADMIN): %w", err)
		}
		return nil, fmt.Errorf("fanotify: %w", err)
	}
	w.fd, w.f = fd, os.NewFile(uintptr(fd), "fanotify")
	return w, nil
}

func (w *Watch) mark(flags uint, mask uint64, dirFd int, path string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fd < 0 {
		return os.ErrClosed
	}
	return unix.FanotifyMark(w.fd, unix.FAN_MARK_ADD|flags, mask, dirFd, path)
}

// MarkFile asks to be asked about one file. A link is followed, so the file
// it points to is marked. The mark is on the file itself, not on its name:
// it stays when the file is renamed, and it covers every other name the file
// has.
func (w *Watch) MarkFile(path string) error {
	return w.mark(0, asked, unix.AT_FDCWD, path)
}

// MarkDir asks to be asked about every file directly inside a folder, also
// one that is made later. Folders inside it are not covered.
func (w *Watch) MarkDir(path string) error {
	return w.mark(unix.FAN_MARK_ONLYDIR, asked|unix.FAN_EVENT_ON_CHILD, unix.AT_FDCWD, path)
}

// MarkOpen marks the file behind an event.
func (w *Watch) MarkOpen(fd int) error {
	return w.mark(0, asked, fd, "")
}

const (
	metaLen     = 24 // struct fanotify_event_metadata
	metaVersion = 3
)

// Read waits for questions. buf should hold a few thousand bytes or more.
func (w *Watch) Read(buf []byte) ([]Event, error) {
	n, err := w.f.Read(buf)
	if err != nil {
		return nil, err
	}
	return parse(buf[:n])
}

// parse splits what the kernel wrote into events. A record that makes no
// sense ends the watch: answering the wrong file would be worse.
func parse(b []byte) ([]Event, error) {
	var out []Event
	le := binary.NativeEndian
	for len(b) > 0 {
		if len(b) < metaLen {
			return out, fmt.Errorf("fanotify: a record of %d bytes is too short", len(b))
		}
		size, vers, meta := int(le.Uint32(b[0:])), b[4], int(le.Uint16(b[6:]))
		if vers != metaVersion || meta < metaLen || size < meta || size > len(b) {
			return out, fmt.Errorf("fanotify: a record this program does not understand (version %d, %d of %d bytes)", vers, size, len(b))
		}
		mask := le.Uint64(b[8:])
		ev := Event{Fd: int(int32(le.Uint32(b[16:]))), Pid: int(int32(le.Uint32(b[20:]))), Pidfd: -1,
			Read: mask&unix.FAN_ACCESS_PERM != 0 && mask&unix.FAN_OPEN_PERM == 0}
		// Further records follow the first one: a kind, a length, a body.
		for info := b[meta:size]; len(info) >= 4; {
			kind, l := info[0], int(le.Uint16(info[2:]))
			if l < 4 || l > len(info) {
				break
			}
			if kind == unix.FAN_EVENT_INFO_TYPE_PIDFD && l >= 8 {
				ev.Pidfd = int(int32(le.Uint32(info[4:]))) // negative: the process was gone already
			}
			info = info[l:]
		}
		if ev.Pidfd < 0 {
			ev.Pidfd = -1
		}
		if ev.Fd >= 0 && mask&asked != 0 {
			out = append(out, ev)
		} else if ev.Fd >= 0 {
			unix.Close(ev.Fd) // not a question: nothing waits for an answer
		}
		b = b[size:]
	}
	return out, nil
}

// Answer lets the asking program go on, or makes its open or read fail with
// "operation not permitted".
func (w *Watch) Answer(ev Event, allow bool) error {
	var b [8]byte
	binary.NativeEndian.PutUint32(b[0:], uint32(int32(ev.Fd)))
	binary.NativeEndian.PutUint32(b[4:], unix.FAN_DENY)
	if allow {
		binary.NativeEndian.PutUint32(b[4:], unix.FAN_ALLOW)
	}
	_, err := w.f.Write(b[:])
	return err
}

// Close ends the watch. Every program that waits for an answer is let
// through by the kernel, and all marks are dropped.
func (w *Watch) Close() error {
	w.mu.Lock()
	w.fd = -1
	w.mu.Unlock()
	return w.f.Close()
}
