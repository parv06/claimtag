//go:build wasip1

// claimtag-engine is the search for unknown secrets as a WebAssembly module.
// The browser extension carries it, so that a page is guarded by the same
// rules as a tool or a commit, with or without a vault on the machine.
//
// It is given a text or a file and answers with what it found in it. It opens
// no file of the machine, no connection and no vault: the extension gives it a
// clock and random numbers, and nothing else.
package main

import (
	"encoding/json"
	"unsafe"

	"claimtag/internal/engine"
)

var in, out []byte

// room returns where the caller writes its n bytes: a file name, or nothing,
// and the text or the file right behind it.
//
//go:wasmexport room
func room(n int32) unsafe.Pointer {
	in = make([]byte, max(n, 1))
	return unsafe.Pointer(&in[0])
}

// look searches the text that was written, whose first name bytes are the
// name, and returns how long the answer is. With personal at 1 it looks for
// the numbers of people, too.
//
//go:wasmexport look
func look(name, n, personal int32) int32 {
	return give(engine.Look(string(in[name:n]), string(in[:name]), personal == 1))
}

// open looks into the file that was written, in the same way.
//
//go:wasmexport open
func open(name, n, personal int32) int32 {
	return give(engine.Open(in[name:n], string(in[:name]), personal == 1))
}

func give(answer any) int32 {
	clear(in)
	in = nil
	var err error
	if out, err = json.Marshal(answer); err != nil {
		return -1
	}
	return int32(len(out))
}

// answer returns where the answer begins.
//
//go:wasmexport answer
func answer() unsafe.Pointer { return unsafe.Pointer(&out[0]) }

func main() {}
