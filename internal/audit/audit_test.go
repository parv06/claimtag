package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func ops(t *testing.T, lines []json.RawMessage) []string {
	t.Helper()
	var out []string
	for _, raw := range lines {
		var e Entry
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatalf("a line of the log is not an entry: %v", err)
		}
		if e.Time == "" || e.Received == "" {
			t.Errorf("an entry without a time or without what was received: %s", raw)
		}
		out = append(out, e.Op)
	}
	return out
}

func TestWriteAndTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "audit.log")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for i := 1; i <= 5; i++ {
		if err := l.Write(Entry{Op: fmt.Sprint("op", i), Result: OK}); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
			t.Errorf("the log's mode is %o, want 600", info.Mode().Perm())
		}
	}
	all, err := l.Tail(0)
	if err != nil || strings.Join(ops(t, all), " ") != "op1 op2 op3 op4 op5" {
		t.Errorf("all entries: %v %v", ops(t, all), err)
	}
	last, _ := l.Tail(2)
	if strings.Join(ops(t, last), " ") != "op4 op5" {
		t.Errorf("the last two: %v", ops(t, last))
	}
	// A log that is opened again is carried on with, not begun anew.
	l.Close()
	l2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()
	l2.Write(Entry{Op: "op6", Result: OK})
	if all, _ = l2.Tail(0); len(all) != 6 {
		t.Errorf("%d entries after the log was opened again, want 6", len(all))
	}
}

// A full file is put aside under a second name and a new one begun. One old
// file is kept, so the log never takes more than about twice its limit.
func TestTheLogDoesNotGrowWithoutEnd(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.log")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.maxSize = 2000
	// Entries are written until the file has been put aside a few times and
	// the new one holds just three, so that the last twenty have to come
	// from both files.
	total := 0
	for {
		total++
		if err := l.Write(Entry{Op: fmt.Sprint("op", total), Result: OK}); err != nil {
			t.Fatal(err)
		}
		if now, _ := tail(path, 0); total > 100 && len(now) == 3 {
			break
		}
		if total > 1000 {
			t.Fatal("the file was never put aside")
		}
	}
	names, _ := os.ReadDir(dir)
	if len(names) != 2 {
		t.Fatalf("%d files in the log's folder, want the log and one older file", len(names))
	}
	for _, n := range names {
		info, _ := n.Info()
		if info.Size() > l.maxSize {
			t.Errorf("%s is %d bytes, over the limit of %d", n.Name(), info.Size(), l.maxSize)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %o, want 600", n.Name(), info.Mode().Perm())
		}
	}
	// The newest entries, oldest first, across the two files.
	const want = 20
	last, err := l.Tail(want)
	if err != nil || len(last) != want {
		t.Fatalf("%d entries, %v", len(last), err)
	}
	got := ops(t, last)
	for i, op := range got {
		if w := fmt.Sprint("op", total-want+1+i); op != w {
			t.Fatalf("entry %d is %s, want %s (%v)", i, op, w, got)
		}
	}
	// More is asked for than is kept: what there is comes back, in order.
	if all, _ := l.Tail(500); len(all) < want || len(all) >= total || ops(t, all)[len(all)-1] != fmt.Sprint("op", total) {
		t.Errorf("%d entries kept of %d written", len(all), total)
	}
	// An entry larger than the limit is still written.
	l.maxSize = 10
	if err := l.Write(Entry{Op: "large", Result: OK, Reason: strings.Repeat("x", 100)}); err != nil {
		t.Fatal(err)
	}
	if last, _ = l.Tail(1); strings.Join(ops(t, last), "") != "large" {
		t.Errorf("an entry over the limit was not kept: %v", ops(t, last))
	}
}
