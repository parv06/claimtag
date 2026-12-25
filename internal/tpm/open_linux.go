//go:build linux

package tpm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// DefaultDevice is the kernel's device for the chip that several programs
// may use at once. The kernel keeps what each of them loads apart and drops
// it when the device is closed.
const DefaultDevice = "/dev/tpmrm0"

// How long one command may take. The slowest here, rebuilding the parent
// key, takes well under a second on the chips that were tried; the kernel's
// own limit is five minutes.
const answerWait = 30 * time.Second

// ErrNoChip means that no chip can be reached. The reason is wrapped.
var ErrNoChip = errors.New("no security chip can be reached")

// Open connects to the chip at path: a device such as /dev/tpmrm0, or,
// written "unix:PATH", the socket of a software chip (swtpm), which the
// tests use.
func Open(path string) (*Chip, error) {
	if path == "" {
		path = DefaultDevice
	}
	if sock, ok := strings.CutPrefix(path, "unix:"); ok {
		conn, err := net.DialTimeout("unix", sock, 5*time.Second)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrNoChip, err)
		}
		return New(&stream{conn: conn}), nil
	}
	// Not through the os package: it would put the device into
	// non-blocking mode, in which the kernel answers a read that comes
	// before the chip is done with "nothing", and Go takes that for the end
	// of the file. In blocking mode the write returns when the chip is done.
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOCTTY, 0)
	if err != nil {
		switch {
		case errors.Is(err, unix.ENOENT):
			return nil, fmt.Errorf("%w: %s does not exist (this machine has no TPM 2.0 chip that Linux uses, or the vault service is kept from seeing it)", ErrNoChip, path)
		case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
			return nil, fmt.Errorf("%w: %s may not be opened by this user (on most systems it is open to the group tss)", ErrNoChip, path)
		}
		return nil, fmt.Errorf("%w: %s: %v", ErrNoChip, path, err)
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFCHR {
		unix.Close(fd)
		return nil, fmt.Errorf("%w: %s is not a device", ErrNoChip, path)
	}
	return New(&device{fd: fd}), nil
}

// device is the kernel's TPM device: one write is one command, one read is
// its answer.
type device struct {
	mu     sync.Mutex
	fd     int
	closed bool // by the caller
	busy   bool // a command is under way
}

type answer struct {
	b   []byte
	err error
}

func (d *device) Send(cmd []byte) ([]byte, error) {
	d.mu.Lock()
	if d.closed || d.busy {
		d.mu.Unlock()
		return nil, os.ErrClosed
	}
	d.busy = true
	d.mu.Unlock()

	own := append([]byte(nil), cmd...) // the caller may wipe its copy when the wait is given up
	done := make(chan answer, 1)
	go func() {
		a := d.exchange(own)
		clear(own)
		d.mu.Lock()
		d.busy = false
		if d.closed {
			// The caller gave up and closed meanwhile. The descriptor was
			// kept open for this exchange; now it can go.
			unix.Close(d.fd)
			clear(a.b)
		}
		d.mu.Unlock()
		done <- a
	}()
	select {
	case a := <-done:
		return a.b, a.err
	case <-time.After(answerWait):
		// An answer that comes after all is read by nobody: wipe it.
		go func() { a := <-done; clear(a.b) }()
		return nil, fmt.Errorf("no answer within %v", answerWait)
	}
}

func (d *device) exchange(cmd []byte) answer {
	for {
		n, err := unix.Write(d.fd, cmd)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return answer{nil, err}
		}
		if n != len(cmd) {
			return answer{nil, io.ErrShortWrite}
		}
		break
	}
	buf := make([]byte, maxResponse)
	got := 0
	for {
		n, err := unix.Read(d.fd, buf[got:])
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			clear(buf)
			return answer{nil, err}
		}
		got += n
		// One read gives the whole answer on every kernel that was tried.
		// Should one give it in parts, the size in the header says when
		// it is complete.
		if n == 0 || got < 10 || got >= int(binary.BigEndian.Uint32(buf[2:6])) || got == len(buf) {
			return answer{buf[:got], nil}
		}
	}
}

// Close closes the device, at once or, when a command is still under way,
// when that command has returned: a descriptor that is closed while another
// thread uses it can be given to a different file.
func (d *device) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	d.closed = true
	if d.busy {
		return nil
	}
	return unix.Close(d.fd)
}

// stream is a software chip's socket: commands and answers follow each
// other on one connection, and the size in an answer's header says where it
// ends.
type stream struct {
	conn net.Conn
}

func (s *stream) Send(cmd []byte) ([]byte, error) {
	s.conn.SetDeadline(time.Now().Add(answerWait))
	if _, err := s.conn.Write(cmd); err != nil {
		return nil, err
	}
	head := make([]byte, 10)
	if _, err := io.ReadFull(s.conn, head); err != nil {
		return nil, err
	}
	size := binary.BigEndian.Uint32(head[2:6])
	if size < 10 || size > maxResponse {
		return nil, fmt.Errorf("an answer of %d bytes", size)
	}
	resp := make([]byte, size)
	copy(resp, head)
	if _, err := io.ReadFull(s.conn, resp[10:]); err != nil {
		clear(resp)
		return nil, err
	}
	return resp, nil
}

func (s *stream) Close() error { return s.conn.Close() }
