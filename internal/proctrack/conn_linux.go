package proctrack

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// The kernel's process events ("proc connector") arrive on a netlink socket:
// one message for each process that is started, each program that is run
// and each process that ends. The numbers below are from
// include/uapi/linux/connector.h and cn_proc.h; they are part of the
// kernel's fixed interface.
const (
	cnIdxProc = 1
	cnValProc = 1
	cnListen  = 1 // PROC_CN_MCAST_LISTEN

	evNone = 0
	evFork = 0x1
	evExec = 0x2
	evExit = 0x80000000

	nlHeader = 16 // struct nlmsghdr
	cnHeader = 20 // struct cn_msg
	evHeader = 16 // what, cpu, timestamp
)

// event is one process event. For a fork, a and b are the parent's thread
// and process numbers and c and d the child's. For the others, a and b are
// the thread and process numbers of the process itself.
type event struct {
	what       uint32
	a, b, c, d int
	ack        uint32 // of the message, to recognise the answer to "listen"
}

type conn struct{ fd int }

// dial opens the socket and asks for events. It fails where they cannot be
// had: in a container with its own process numbers or its own network, the
// kernel does not answer.
func dial() (*conn, error) {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, unix.NETLINK_CONNECTOR)
	if err != nil {
		return nil, fmt.Errorf("no socket for process events: %w", err)
	}
	c := &conn{fd: fd}
	// Room for a burst: when the buffer is full the kernel drops events.
	// The first call is for an ordinary user, the second lifts root above
	// the system's limit.
	_ = unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUF, 16<<20)
	_ = unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUFFORCE, 16<<20)
	if err := unix.Bind(fd, &unix.SockaddrNetlink{Family: unix.AF_NETLINK, Groups: cnIdxProc}); err != nil {
		c.close()
		return nil, fmt.Errorf("process events were refused: %w", err)
	}
	// The kernel answers "listen" with an empty event whose ack field is
	// ours plus one. (The sequence number it replaces with its own count.)
	var nonce [4]byte
	rand.Read(nonce[:])
	ack := binary.NativeEndian.Uint32(nonce[:])
	le := binary.NativeEndian
	msg := make([]byte, nlHeader+cnHeader+4)
	le.PutUint32(msg[0:], uint32(len(msg)))
	le.PutUint16(msg[4:], unix.NLMSG_DONE)
	le.PutUint32(msg[12:], uint32(os.Getpid()))
	le.PutUint32(msg[nlHeader+0:], cnIdxProc)
	le.PutUint32(msg[nlHeader+4:], cnValProc)
	le.PutUint32(msg[nlHeader+12:], ack)
	le.PutUint16(msg[nlHeader+16:], 4)
	le.PutUint32(msg[nlHeader+cnHeader:], cnListen)
	if err := unix.Sendto(fd, msg, 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		c.close()
		return nil, fmt.Errorf("process events were refused: %w", err)
	}
	// No answer means that the kernel ignored the request.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, 100)
		evs, err := c.read()
		if err != nil && !errors.Is(err, unix.EAGAIN) && !errors.Is(err, unix.ENOBUFS) {
			c.close()
			return nil, err
		}
		for _, ev := range evs {
			if ev.what == evNone && ev.ack == ack+1 {
				return c, nil
			}
		}
	}
	c.close()
	return nil, errors.New("the kernel did not answer (inside a container it does not)")
}

// read takes one message off the socket. It gives unix.EAGAIN when there is
// none and unix.ENOBUFS when the kernel had to drop events.
func (c *conn) read() ([]event, error) {
	var buf [4096]byte
	n, from, err := unix.Recvfrom(c.fd, buf[:], 0)
	if err != nil {
		return nil, err
	}
	if nl, ok := from.(*unix.SockaddrNetlink); !ok || nl.Pid != 0 {
		return nil, nil // not from the kernel
	}
	return parse(buf[:n]), nil
}

// parse reads the events out of one message. What it does not know it skips.
func parse(b []byte) []event {
	var out []event
	le := binary.NativeEndian
	for len(b) >= nlHeader {
		size := int(le.Uint32(b[0:]))
		if size < nlHeader || size > len(b) {
			break
		}
		body := b[nlHeader:size]
		b = b[(size+3)&^3:] // messages are padded to four bytes
		if len(body) < cnHeader+evHeader {
			if len(b) < nlHeader {
				break
			}
			continue
		}
		if le.Uint32(body[0:]) != cnIdxProc || le.Uint32(body[4:]) != cnValProc {
			continue
		}
		ev := event{ack: le.Uint32(body[12:]), what: le.Uint32(body[cnHeader:])}
		data := body[cnHeader+evHeader:]
		num := func(i int) int {
			if len(data) < 4*(i+1) {
				return 0
			}
			return int(int32(le.Uint32(data[4*i:])))
		}
		switch ev.what {
		case evFork:
			ev.a, ev.b, ev.c, ev.d = num(0), num(1), num(2), num(3)
		case evExec, evExit:
			ev.a, ev.b = num(0), num(1)
		}
		out = append(out, ev)
		if len(b) < nlHeader {
			break
		}
	}
	return out
}

func (c *conn) close() { unix.Close(c.fd) }
