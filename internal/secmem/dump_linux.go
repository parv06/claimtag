package secmem

import "golang.org/x/sys/unix"

// noDump keeps the mapping out of core dumps.
func noDump(m []byte) { _ = unix.Madvise(m, unix.MADV_DONTDUMP) }
