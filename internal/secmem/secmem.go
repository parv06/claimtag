// Package secmem holds secret bytes outside the Go heap.
//
// A Buf is its own anonymous memory mapping. The garbage collector never sees
// it, so it is never copied or moved. The mapping is locked into RAM (kept out
// of swap) and excluded from core dumps, and it is overwritten before release.
package secmem

import (
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// lockFailures counts buffers that could not be locked into RAM, which
// happens when the process is over its RLIMIT_MEMLOCK. The buffer is still
// usable; the status command reports the count.
var lockFailures atomic.Int64

// LockFailures reports how many buffers could not be locked into RAM.
func LockFailures() int64 { return lockFailures.Load() }

// Buf is a fixed-size buffer of secret bytes.
type Buf struct {
	mapped []byte
	n      int
}

// New returns a zeroed buffer of n bytes.
func New(n int) (*Buf, error) {
	page := unix.Getpagesize()
	size := (n + page - 1) / page * page
	if size == 0 {
		size = page
	}
	m, err := unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		return nil, err
	}
	_ = unix.Madvise(m, unix.MADV_DONTDUMP)
	if err := unix.Mlock(m); err != nil {
		lockFailures.Add(1)
	}
	return &Buf{mapped: m, n: n}, nil
}

// From returns a buffer holding a copy of src. The caller still owns src and
// should wipe it.
func From(src []byte) (*Buf, error) {
	b, err := New(len(src))
	if err != nil {
		return nil, err
	}
	copy(b.mapped, src)
	return b, nil
}

// Bytes returns the buffer's contents. The slice is invalid after Free.
func (b *Buf) Bytes() []byte {
	if b == nil || b.mapped == nil {
		return nil
	}
	return b.mapped[:b.n:b.n]
}

// Free overwrites the buffer and releases it. Free on a nil or freed Buf does nothing.
func (b *Buf) Free() {
	if b == nil || b.mapped == nil {
		return
	}
	Wipe(b.mapped)
	_ = unix.Munlock(b.mapped)
	_ = unix.Munmap(b.mapped)
	b.mapped = nil
	b.n = 0
}

// Wipe overwrites a slice with zeros.
func Wipe(p []byte) {
	clear(p)
}
