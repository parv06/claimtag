package identity

import (
	"bytes"
	"encoding/binary"
)

// procargs reads what macOS keeps about how a process was started (sysctl
// kern.procargs2): a 4-byte count of the arguments, the path of the program,
// zero bytes up to the next word, then the arguments, each ended by a zero
// byte. The environment follows and is not read. Only the first arguments
// are returned: nothing here looks further, and what comes later can be
// anything the user typed.
func procargs(raw []byte) (exe string, args []string) {
	if len(raw) <= 4 {
		return "", nil
	}
	count := binary.LittleEndian.Uint32(raw[:4]) // every Mac is little-endian
	raw = raw[4:]
	i := bytes.IndexByte(raw, 0)
	if i < 0 {
		return string(raw), nil
	}
	exe, raw = string(raw[:i]), raw[i:]
	for len(raw) > 0 && raw[0] == 0 {
		raw = raw[1:]
	}
	for ; count > 0 && len(raw) > 0 && len(args) < 4; count-- {
		i := bytes.IndexByte(raw, 0)
		if i < 0 {
			args = append(args, string(raw))
			break
		}
		args = append(args, string(raw[:i]))
		raw = raw[i+1:]
	}
	return exe, args
}
