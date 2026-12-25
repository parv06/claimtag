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

// MaxSize is how large the log file may grow. When the next entry would pass
// it, the file is renamed to end in ".1", in place of the one that had that
// name before, and a new file is begun. So the log takes at most twice this
// much room, and at least this much history is kept.
const MaxSize = 16 << 20

// Logger appends entries to a file.
type Logger struct {
	mu      sync.Mutex
	path    string
	f       *os.File
	size    int64
	maxSize int64
}

// Open opens the log for appending and creates it with mode 0600.
func Open(path string) (*Logger, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	l := &Logger{path: path, maxSize: MaxSize}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Logger) open() error {
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, info.Size()
	return nil
}

// older is the name the full file is kept under.
func (l *Logger) older() string { return l.path + ".1" }

// rotate puts the full file aside and begins a new one. The file is closed
// first, because Windows does not rename an open file. If the rename fails
// the old file is simply carried on with: an entry is never dropped to keep
// the file small.
func (l *Logger) rotate() error {
	l.f.Close()
	_ = os.Rename(l.path, l.older())
	return l.open()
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
	line = append(line, '\n')
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size > 0 && l.size+int64(len(line)) > l.maxSize {
		if err := l.rotate(); err != nil {
			return err
		}
	}
	n, err := l.f.Write(line)
	l.size += int64(n)
	return err
}

// Tail returns the last n entries as raw JSON lines, oldest first.
func (l *Logger) Tail(n int) ([]json.RawMessage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	lines, err := tail(l.path, n)
	if err != nil {
		return nil, err
	}
	// Just after the file was put aside the new one is short: the rest
	// comes from the one before it.
	if n > 0 && len(lines) < n {
		if before, err := tail(l.older(), n-len(lines)); err == nil {
			lines = append(before, lines...)
		}
	}
	return lines, nil
}

// tail returns the last n lines of a file, or all of them when n is 0.
func tail(path string, n int) ([]json.RawMessage, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var lines []json.RawMessage
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		lines = append(lines, append(json.RawMessage(nil), sc.Bytes()...))
		if n > 0 && len(lines) > 2*n {
			lines = append(lines[:0], lines[len(lines)-n:]...)
		}
	}
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines, sc.Err()
}

// Close closes the file.
func (l *Logger) Close() error { return l.f.Close() }
