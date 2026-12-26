// Package audit writes the local log: who asked for which secret, and what
// they received. An entry never holds a value.
package audit

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"claimtag/internal/identity"
)

// What a caller received.
const (
	GotNothing  = "nothing"
	GotMask     = "mask"
	GotMasked   = "masked-text"
	GotOriginal = "original"
	GotUpstream = "upstream-response"
	GotMetadata = "metadata"
	GotRecovery = "recovery-key" // a new recovery key, made by the service
)

// Results of a request.
const (
	OK      = "ok"
	Refused = "refused"
	Failed  = "error"
)

// Claimed is what a caller said about itself. It is logged next to the
// kernel's facts and is never used for a decision.
type Claimed struct {
	Agent string `json:"agent,omitempty"`
	Event string `json:"event,omitempty"`
	PID   int    `json:"pid,omitempty"`
	Exe   string `json:"exe,omitempty"`
}

// Dest is where the broker sent a request.
type Dest struct {
	Alias      string `json:"alias,omitempty"`
	Host       string `json:"host,omitempty"`
	Method     string `json:"method,omitempty"`
	PathPrefix string `json:"path_prefix,omitempty"`
	Status     int    `json:"status,omitempty"`
}

// Entry is one line of the log.
type Entry struct {
	Time      string         `json:"time"`
	Op        string         `json:"op"`
	Result    string         `json:"result"`
	Reason    string         `json:"reason,omitempty"`
	Caller    *identity.Peer `json:"caller,omitempty"`
	Claimed   *Claimed       `json:"claimed,omitempty"`
	SecretIDs []string       `json:"secret_ids,omitempty"`
	Received  string         `json:"received"`
	Dest      *Dest          `json:"dest,omitempty"`
}

// Printable makes text fit to be shown in a terminal. Text in the log comes
// from callers and from the names of their programs, and a character that
// moves the cursor, starts an escape sequence or turns the direction of the
// text could make an entry look like another one. Every character that is
// not a visible one becomes a question mark.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || (unicode.IsGraphic(r) && r != unicode.ReplacementChar) {
			return r
		}
		return '?'
	}, s)
}

// PrintableJSON does the same for a line of the log that is shown as JSON:
// such a character is written as its \u escape, which means the same to a
// program that reads the line.
func PrintableJSON(line []byte) []byte {
	out := make([]byte, 0, len(line))
	for len(line) > 0 {
		r, n := utf8.DecodeRune(line)
		switch {
		case r < utf8.RuneSelf && (r >= ' ' && r != 0x7f || r == '\t'):
			out = append(out, line[0])
		case r >= utf8.RuneSelf && unicode.IsGraphic(r) && r != unicode.ReplacementChar:
			out = append(out, line[:n]...)
		case r > 0xffff:
			hi, lo := utf16.EncodeRune(r)
			out = fmt.Appendf(out, "\\u%04x\\u%04x", hi, lo)
		default:
			out = fmt.Appendf(out, "\\u%04x", r)
		}
		line = line[n:]
	}
	return out
}

// MaxSize is how large the log file may grow before it is put aside; see
// File. The log takes at most twice this much room.
const MaxSize = 16 << 20

// Logger appends entries to a file.
type Logger struct{ *File }

// Open opens the log for appending and creates it with mode 0600.
func Open(path string) (*Logger, error) {
	f, err := OpenFile(path, 0o600, 0o700, MaxSize)
	if err != nil {
		return nil, err
	}
	return &Logger{f}, nil
}

// Write appends one entry. The time is set here.
func (l *Logger) Write(e Entry) error {
	e.Time = time.Now().UTC().Format(time.RFC3339Nano)
	if e.Received == "" {
		e.Received = GotNothing
	}
	line, err := json.Marshal(&e)
	if err != nil {
		return err
	}
	return l.Append(line)
}
