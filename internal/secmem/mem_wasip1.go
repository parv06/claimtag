package secmem

// The browser extension runs the search for unknown secrets as WebAssembly.
// There is no memory there that could be locked, and that program keeps no
// secret: it has no vault. This is here so that the packages it shares with
// the vault can be built.

func pageSize() int { return 4096 }

func alloc(size int) (mem []byte, locked bool, err error) { return make([]byte, size), false, nil }

func release([]byte) {}
