//go:build !linux

// claimtag-guard is the file-open guard. It needs Linux: it is built on the
// kernel's fanotify permission events.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "claimtag-guard works on Linux only.")
	os.Exit(1)
}
