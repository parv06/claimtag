package guard

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"
)

// Results of an attempt.
const (
	Allowed   = "allowed"
	Denied    = "denied"
	WouldDeny = "would-deny" // observe mode: logged, not refused
)

// Entry is one line of the guard's log. It says who tried to open or read
// which file. It never holds anything from the file.
type Entry struct {
	Time   string `json:"time"`
	Event  string `json:"event"` // "open", or "read" through a file that was open already
	Path   string `json:"path"`
	Result string `json:"result"`
	PID    int    `json:"pid"`
	UID    int    `json:"uid"`
	// Program is the program file of the process that tried.
	Program string `json:"program"`
	// StartedBy are the programs above it as they are now, nearest first.
	StartedBy []string `json:"started_by,omitempty"`
	// Tool is the AI tool it was started by, with that tool's process and
	// program file. They are kept also when the tool has since ended.
	Tool        string `json:"tool,omitempty"`
	ToolPID     int    `json:"tool_pid,omitempty"`
	ToolProgram string `json:"tool_program,omitempty"`
	Reason      string `json:"reason,omitempty"`
	// More counts the same attempt repeated within a few seconds.
	More int `json:"more,omitempty"`
}

// sink is where lines go: a log file, or a test's slice.
type sink interface{ Append(line []byte) error }

// recorder writes entries without holding up the answer to the kernel. The
// same attempt repeated at once (a program that reads a file in pieces, or
// tries again and again) is written once, then counted.
type recorder struct {
	out     sink
	ch      chan Entry
	dropped atomic.Int64
	done    chan struct{}
	wg      sync.WaitGroup
	window  time.Duration
}

type repKey struct {
	pid                 int
	event, result, path string
}

type rep struct {
	last  time.Time
	more  int
	entry Entry
}

// queue is how many entries may wait to be written.
func newRecorder(out sink, window time.Duration, queue int) *recorder {
	r := &recorder{out: out, ch: make(chan Entry, queue), done: make(chan struct{}), window: window}
	r.wg.Add(1)
	go r.loop()
	return r
}

// add queues an entry. It never waits: when the queue is full the entry is
// counted as lost, and the count is written to the log.
func (r *recorder) add(e Entry) {
	select {
	case r.ch <- e:
	default:
		r.dropped.Add(1)
	}
}

func (r *recorder) write(e Entry) {
	if line, err := json.Marshal(&e); err == nil {
		r.out.Append(line)
	}
}

func (r *recorder) loop() {
	defer r.wg.Done()
	reps := map[repKey]*rep{}
	tick := time.NewTicker(r.window)
	defer tick.Stop()
	flush := func(all bool) {
		now := time.Now()
		for k, p := range reps {
			if p.more > 0 {
				e := p.entry
				e.Time, e.More = now.UTC().Format(time.RFC3339Nano), p.more
				r.write(e)
				p.more, p.last = 0, now
			} else if all || now.Sub(p.last) >= r.window {
				delete(reps, k)
			}
		}
		if n := r.dropped.Swap(0); n > 0 {
			r.write(Entry{Time: now.UTC().Format(time.RFC3339Nano), Event: "note", Result: Allowed,
				Reason: "the log could not keep up", More: int(n)})
		}
	}
	take := func(e Entry) {
		k := repKey{e.PID, e.Event, e.Result, e.Path}
		if p := reps[k]; p != nil && time.Since(p.last) < r.window {
			p.more++
			return
		}
		reps[k] = &rep{last: time.Now(), entry: e}
		r.write(e)
	}
	for {
		select {
		case e := <-r.ch:
			take(e)
		case <-tick.C:
			flush(false)
		case <-r.done:
			for {
				select {
				case e := <-r.ch:
					take(e)
					continue
				default:
				}
				break
			}
			flush(true)
			return
		}
	}
}

func (r *recorder) close() {
	close(r.done)
	r.wg.Wait()
}
