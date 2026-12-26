//go:build wasip1

// claimtag-engine is the search for unknown secrets as a WebAssembly module.
// The browser extension carries it, so that a page is guarded by the same
// rules as a tool or a commit, with or without a vault on the machine.
//
// It is given a text and answers with what to put where. It opens no file,
// no connection and no vault: the extension gives it a clock and random
// numbers, and nothing else.
package main

import (
	"encoding/json"
	"unsafe"

	"claimtag/internal/detect"
	"claimtag/internal/edits"
)

var in, out []byte

// room returns where the caller writes its n bytes: a file name, or nothing,
// and the text right behind it.
//
//go:wasmexport room
func room(n int32) unsafe.Pointer {
	in = make([]byte, max(n, 1))
	return unsafe.Pointer(&in[0])
}

// look searches what was written, whose first name bytes are the name, and
// returns how long the answer is.
//
//go:wasmexport look
func look(name, n int32) int32 {
	text := string(in[name:n])
	found := detect.Edits(text, detect.Options{Name: string(in[:name]), Depth: detect.DefaultDepth}, nil)
	clear(in)
	in = nil
	if len(found) == 0 {
		found = []edits.Edit{} // an empty list, and not null
	}
	edits.ToUTF16(text, found)
	var err error
	if out, err = json.Marshal(found); err != nil {
		return -1
	}
	return int32(len(out))
}

// answer returns where the answer begins.
//
//go:wasmexport answer
func answer() unsafe.Pointer { return unsafe.Pointer(&out[0]) }

func main() {}
