// Package audit writes the local log: who asked for which secret, and what
// they received. An entry never holds a value.
package audit

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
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

// Logger appends entries to a file.
type Logger struct {
	mu   sync.Mutex
	path string
	f    *os.File
}

// Open opens the log for appending and creates it with mode 0600.
func Open(path string) (*Logger, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Logger{path: path, f: f}, nil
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
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.f.Write(append(line, '\n'))
	return err
}

// Tail returns the last n entries as raw JSON lines, oldest first.
func (l *Logger) Tail(n int) ([]json.RawMessage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.Open(l.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var lines []json.RawMessage
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		lines = append(lines, append(json.RawMessage(nil), sc.Bytes()...))
		if n > 0 && len(lines) > n {
			lines = lines[1:]
		}
	}
	return lines, sc.Err()
}

// Close closes the file.
func (l *Logger) Close() error { return l.f.Close() }
