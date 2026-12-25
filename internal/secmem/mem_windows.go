package secmem

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func pageSize() int { return 4096 }

// alloc commits size bytes outside the Go heap and locks them into RAM.
func alloc(size int) (m []byte, locked bool, err error) {
	addr, err := windows.VirtualAlloc(0, uintptr(size), windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
	if err != nil {
		return nil, false, err
	}
	// The address is not Go memory, so the garbage collector never moves or
	// frees it. It is turned into a slice without pointer arithmetic.
	m = unsafe.Slice(*(**byte)(unsafe.Pointer(&addr)), size)
	return m, windows.VirtualLock(addr, uintptr(size)) == nil, nil
}

func release(m []byte) {
	addr := uintptr(unsafe.Pointer(unsafe.SliceData(m)))
	_ = windows.VirtualUnlock(addr, uintptr(len(m)))
	_ = windows.VirtualFree(addr, 0, windows.MEM_RELEASE)
}
