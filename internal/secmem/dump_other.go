//go:build unix && !linux

package secmem

// noDump does nothing here: macOS has no per-mapping switch for core dumps.
// The service switches core dumps off for the whole process instead.
func noDump([]byte) {}
