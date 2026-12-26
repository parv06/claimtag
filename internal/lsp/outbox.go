package lsp

import (
	"io"
	"sync"
	"time"
)

// An outbox writes messages in the order in which they were put in. Nobody who
// puts one in has to wait: an editor can be busy writing to the server when the
// server has something to say, and neither may block the other.
type outbox struct {
	mu   sync.Mutex
	more *sync.Cond
	list [][]byte
	last bool // no message will follow
	done chan struct{}
}

func newOutbox(w io.Writer) *outbox {
	o := &outbox{done: make(chan struct{})}
	o.more = sync.NewCond(&o.mu)
	go o.write(w)
	return o
}

func (o *outbox) write(w io.Writer) {
	defer close(o.done)
	for {
		o.mu.Lock()
		for len(o.list) == 0 && !o.last {
			o.more.Wait()
		}
		list := o.list
		o.list = nil
		o.mu.Unlock()
		if len(list) == 0 {
			return
		}
		for _, m := range list {
			if _, err := w.Write(m); err != nil {
				o.mu.Lock()
				o.list, o.last = nil, true // the editor is gone, and reading ends, too
				o.mu.Unlock()
				return
			}
		}
	}
}

func (o *outbox) add(m []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.last {
		o.list = append(o.list, m)
		o.more.Signal()
	}
}

// end waits for what was put in to be written, and not for ever.
func (o *outbox) end() {
	o.mu.Lock()
	o.last = true
	o.more.Signal()
	o.mu.Unlock()
	select {
	case <-o.done:
	case <-time.After(2 * time.Second):
	}
}
