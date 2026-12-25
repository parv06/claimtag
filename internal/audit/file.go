package audit

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// File is a log file of JSON lines that is limited in size. When the next
// line would pass the limit, the file is renamed to end in ".1", in place of
// the one that had that name before, and a new file is begun. So the log
// takes at most twice the limit, and at least the limit's worth of history
// is kept.
type File struct {
	mu      sync.Mutex
	path    string
	mode    os.FileMode
	f       *os.File
	size    int64
	maxSize int64
}

// OpenFile opens a log for appending. A new file gets the given mode, and a
// missing folder is made with dirMode.
func OpenFile(path string, mode, dirMode os.FileMode, maxSize int64) (*File, error) {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return nil, err
	}
	l := &File{path: path, mode: mode, maxSize: maxSize}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *File) open() error {
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, l.mode)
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
func (l *File) older() string { return l.path + ".1" }

// rotate puts the full file aside and begins a new one. The file is closed
// first, because Windows does not rename an open file. If the rename fails
// the old file is simply carried on with: a line is never dropped to keep
// the file small.
func (l *File) rotate() error {
	l.f.Close()
	_ = os.Rename(l.path, l.older())
	return l.open()
}

// Append writes one line. A line feed is added.
func (l *File) Append(line []byte) error {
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

// Tail returns the last n lines as raw JSON, oldest first.
func (l *File) Tail(n int) ([]json.RawMessage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return TailOf(l.path, n)
}

// TailOf returns the last n lines of the log at path, oldest first, or all
// of them when n is 0. It is for a reader that does not write the log.
func TailOf(path string, n int) ([]json.RawMessage, error) {
	lines, err := tail(path, n)
	if err != nil {
		return nil, err
	}
	// Just after the file was put aside the new one is short: the rest
	// comes from the one before it.
	if n > 0 && len(lines) < n {
		if before, err := tail(path+".1", n-len(lines)); err == nil {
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
func (l *File) Close() error { return l.f.Close() }
