// Package audit writes the local log: who asked for which secret, and what
// they received. An entry never holds a value.
package audit

import (
	"encoding/json"
	"time"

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
