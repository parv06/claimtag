package x11

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// parseDisplay returns the number of a local display: "0" for ":0", ":0.0"
// or "unix:0". A display on another machine is refused: the clipboard would
// cross the network in clear.
func parseDisplay(display string) (string, error) {
	if display == "" {
		return "", errors.New("no display is set (DISPLAY is empty)")
	}
	i := strings.LastIndexByte(display, ':')
	if i < 0 {
		return "", fmt.Errorf("display %q is not understood", display)
	}
	if host := display[:i]; host != "" && host != "unix" && !strings.HasSuffix(host, "/unix") {
		return "", fmt.Errorf("display %q is on another machine; only a display of this machine is supported", display)
	}
	number, _, _ := strings.Cut(display[i+1:], ".")
	if number == "" || strings.Trim(number, "0123456789") != "" {
		return "", fmt.Errorf("display %q is not understood", display)
	}
	return number, nil
}

// authPath returns the Xauthority file to read.
func authPath(given string) string {
	if given != "" {
		return given
	}
	if p := os.Getenv("XAUTHORITY"); p != "" {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".Xauthority")
	}
	return ""
}

// authEntry is one record of an Xauthority file.
type authEntry struct {
	family  uint16
	address string
	number  string
	name    string
	data    []byte
}

const (
	familyLocal = 256
	familyWild  = 65535
	cookieName  = "MIT-MAGIC-COOKIE-1"
)

// readAuth reads an Xauthority file. Each record is five fields: a 16-bit
// family, then address, display number, name and data, each with a 16-bit
// length before it, most significant byte first. A file that is missing or
// broken gives no entries: the connection is then tried without one, which
// is right for a server that asks for none.
func readAuth(path string) []authEntry {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 1<<20 {
		return nil
	}
	var out []authEntry
	field := func() ([]byte, bool) {
		if len(b) < 2 {
			return nil, false
		}
		n := int(binary.BigEndian.Uint16(b))
		if len(b) < 2+n {
			return nil, false
		}
		f := b[2 : 2+n]
		b = b[2+n:]
		return f, true
	}
	for len(b) >= 2 {
		e := authEntry{family: binary.BigEndian.Uint16(b)}
		b = b[2:]
		address, ok1 := field()
		number, ok2 := field()
		name, ok3 := field()
		data, ok4 := field()
		if !ok1 || !ok2 || !ok3 || !ok4 {
			break
		}
		e.address, e.number, e.name, e.data = string(address), string(number), string(name), data
		out = append(out, e)
	}
	return out
}

// pickAuth returns the cookie for a local display: the first entry for this
// host (or for any host) whose display number is the same or is left open.
// This is what the X library does.
func pickAuth(entries []authEntry, host, number string) (name string, data []byte) {
	for _, e := range entries {
		if e.name != cookieName {
			continue
		}
		if e.family != familyWild && !(e.family == familyLocal && e.address == host) {
			continue
		}
		if e.number != "" && e.number != number {
			continue
		}
		return e.name, e.data
	}
	return "", nil
}
