package daemon

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
)

// A request from another user is refused before a byte of it is read. What
// such requests write to the log is limited too: the log is of a fixed size,
// and another user of this machine must not be able to fill it and push the
// owner's own history out.
const (
	strangerBurst = 5                // entries that may be written at once
	strangerEvery = 30 * time.Second // then one more each time this has passed
)

type strangerLog struct {
	mu      sync.Mutex
	room    float64 // entries that may be written now
	last    time.Time
	skipped int // refusals since the last entry that was written
}

// take reports whether a refusal may be written to the log now, and how
// many were not written since the last one that was.
func (l *strangerLog) take(now time.Time) (ok bool, skipped int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last.IsZero() {
		l.room = strangerBurst
	} else if d := now.Sub(l.last); d > 0 {
		l.room = min(strangerBurst, l.room+float64(d)/float64(strangerEvery))
	}
	l.last = now
	if l.room < 1 {
		l.skipped++
		return false, 0
	}
	l.room--
	skipped, l.skipped = l.skipped, 0
	return true, skipped
}

// turnAway answers a caller that is not the owner. Nothing is read from it.
func (s *Server) turnAway(conn *net.UnixConn, peer *identity.Peer, perr error) {
	msg := "this vault belongs to another user"
	if perr != nil {
		// The reason comes from the lookup itself and names no content.
		msg = "the caller could not be identified: " + perr.Error()
	}
	if ok, skipped := s.strangers.take(s.now()); ok {
		e := audit.Entry{Op: "request", Result: audit.Refused, Reason: msg, Caller: peer}
		if skipped > 0 {
			e.Reason += fmt.Sprintf(" (%d more such requests since the last entry are not listed)", skipped)
		}
		s.log.Write(e)
	}
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	ipc.Write(conn, &ipc.Response{Code: ipc.CodeRefused, Error: msg})
}

// TurnedAway records that one of the brokers refused a caller that is not
// the owner, and returns the sentence to answer with. The entry falls under
// the same limit as the refusals at the service's own socket. op names the
// broker in the log.
func (s *Server) TurnedAway(op string, peer *identity.Peer, found bool) string {
	msg := "this vault belongs to another user"
	if !found {
		msg = "the caller could not be identified"
	}
	if ok, skipped := s.strangers.take(s.now()); ok {
		e := audit.Entry{Op: op, Result: audit.Refused, Reason: msg, Caller: peer, Received: audit.GotNothing}
		if skipped > 0 {
			e.Reason += fmt.Sprintf(" (%d more such requests since the last entry are not listed)", skipped)
		}
		s.log.Write(e)
	}
	return msg
}

// opName is what a request is called in the log. A name that the service
// does not know is the caller's own text, and is not copied there.
func opName(op string) string {
	switch op {
	case ipc.OpStatus, ipc.OpInit, ipc.OpUnlock, ipc.OpLock, ipc.OpAdd, ipc.OpList, ipc.OpRemove, ipc.OpBind,
		ipc.OpMaskText, ipc.OpLookupMask, ipc.OpReveal, ipc.OpLog, ipc.OpNote, ipc.OpChip, ipc.OpSeal, ipc.OpRecover:
		return op
	}
	return "unknown-request"
}

// clean makes a caller's text fit for the log: one line, of limited length,
// without characters that move the cursor or change the direction of text
// when the log is shown.
func clean(s string) string {
	if len(s) > 200 {
		s = s[:200]
	}
	return audit.Printable(s)
}

// sealOp is the name in the log of a request that sealed the vault anew:
// binding, releasing and a new passphrase must not look alike there.
func sealOp(was, now string, newPass bool) string {
	var parts []string
	if newPass {
		parts = append(parts, "passphrase-change")
	}
	switch {
	case was == now:
	case now == ipc.SealChip:
		parts = append(parts, "tpm-bind")
	default:
		parts = append(parts, "tpm-unbind")
	}
	if len(parts) == 0 {
		// The same passphrase and the same kind: a bound vault that was
		// bound again, which gives it a new seal and a new recovery key.
		parts = append(parts, "seal-again")
	}
	return strings.Join(parts, "+")
}
