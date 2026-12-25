// Package secmem holds secret bytes outside the Go heap.
//
// A Buf is its own anonymous memory mapping. The garbage collector never sees
// it, so it is never copied or moved. The mapping is locked into RAM (kept out
// of swap) and it is overwritten before release. On Linux it is also excluded
// from core dumps.
//
// The memory itself comes from the operating system: mmap and mlock on Linux
// and macOS (mem_unix.go), VirtualAlloc and VirtualLock on Windows
// (mem_windows.go).
package secmem

import "sync/atomic"

// lockFailures counts buffers that could not be locked into RAM, which
// happens when the process is over its limit for locked memory. The buffer is still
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
	page := pageSize()
	size := (n + page - 1) / page * page
	if size == 0 {
		size = page
	}
	m, locked, err := alloc(size)
	if err != nil {
		return nil, err
	}
	if !locked {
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
	release(b.mapped)
	b.mapped = nil
	b.n = 0
}

// Wipe overwrites a slice with zeros.
func Wipe(p []byte) {
	clear(p)
}
