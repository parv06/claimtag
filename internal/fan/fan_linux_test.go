package fan

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/unix"
)

// record builds what the kernel writes for one event. The file number is
// one that is not open, so that closing it does nothing.
func record(mask uint64, fd, pid int32, pidfd *int32) []byte {
	le := binary.NativeEndian
	b := make([]byte, metaLen)
	b[4] = metaVersion
	le.PutUint16(b[6:], metaLen)
	le.PutUint64(b[8:], mask)
	le.PutUint32(b[16:], uint32(fd))
	le.PutUint32(b[20:], uint32(pid))
	if pidfd != nil {
		info := make([]byte, 8)
		info[0] = unix.FAN_EVENT_INFO_TYPE_PIDFD
		le.PutUint16(info[2:], 8)
		le.PutUint32(info[4:], uint32(*pidfd))
		b = append(b, info...)
	}
	le.PutUint32(b[0:], uint32(len(b)))
	return b
}

func TestParse(t *testing.T) {
	const noFile = 1 << 20 // far above any open file of this test
	handle, gone := int32(noFile+7), int32(unix.FAN_NOPIDFD)
	var b []byte
	b = append(b, record(unix.FAN_OPEN_PERM, noFile+1, 4242, &handle)...)
	b = append(b, record(unix.FAN_ACCESS_PERM, noFile+2, 4243, nil)...)
	b = append(b, record(unix.FAN_OPEN_PERM, noFile+3, 0, &gone)...)
	b = append(b, record(unix.FAN_Q_OVERFLOW, -1, 0, nil)...) // not a question
	evs, err := parse(b)
	if err != nil {
		t.Fatal(err)
	}
	want := []Event{
		{Fd: noFile + 1, Pid: 4242, Pidfd: noFile + 7},
		{Fd: noFile + 2, Pid: 4243, Pidfd: -1, Read: true},
		{Fd: noFile + 3, Pid: 0, Pidfd: -1},
	}
	if len(evs) != len(want) {
		t.Fatalf("got %d events, want %d: %+v", len(evs), len(want), evs)
	}
	for i := range want {
		if evs[i] != want[i] {
			t.Errorf("event %d: got %+v, want %+v", i, evs[i], want[i])
		}
	}
}

func TestParseRefusesWhatItDoesNotUnderstand(t *testing.T) {
	good := record(unix.FAN_OPEN_PERM, 1<<20, 1, nil)
	for name, b := range map[string][]byte{
		"cut short":         good[:10],
		"another version":   func() []byte { c := append([]byte(nil), good...); c[4] = 2; return c }(),
		"longer than given": func() []byte { c := append([]byte(nil), good...); binary.NativeEndian.PutUint32(c, 400); return c }(),
		"shorter than a record": func() []byte {
			c := append([]byte(nil), good...)
			binary.NativeEndian.PutUint32(c, 8)
			return c
		}(),
	} {
		if evs, err := parse(b); err == nil {
			t.Errorf("%s: accepted as %+v", name, evs)
		}
	}
}
