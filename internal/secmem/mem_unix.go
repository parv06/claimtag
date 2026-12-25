//go:build unix

package secmem

import "golang.org/x/sys/unix"

func pageSize() int { return unix.Getpagesize() }

// alloc maps size bytes outside the Go heap and locks them into RAM.
func alloc(size int) (m []byte, locked bool, err error) {
	m, err = unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		return nil, false, err
	}
	noDump(m)
	return m, unix.Mlock(m) == nil, nil
}

func release(m []byte) {
	_ = unix.Munlock(m)
	_ = unix.Munmap(m)
}
