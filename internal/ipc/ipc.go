// Package ipc is the protocol between claimtagd and its clients.
//
// A client connects to the Unix socket, sends one request, reads one response
// and closes. Each message is a 4-byte big-endian length followed by one JSON
// object. The full description is in docs/PROTOCOL.md.
package ipc

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/match"
	"claimtag/internal/vault"
)

// MaxFrame is the largest message either side accepts.
const MaxFrame = 16 << 20

// Operations.
const (
	OpStatus     = "status"
	OpInit       = "init"
	OpUnlock     = "unlock"
	OpLock       = "lock"
	OpAdd        = "add"
	OpList       = "list"
	OpRemove     = "remove"
	OpBind       = "bind"
	OpMaskText   = "mask-text"
	OpLookupMask = "lookup-mask"
	OpReveal     = "reveal"
	OpLog        = "log"
	OpNote       = "note"
	OpChip       = "chip"    // what the security chip says, and whether the vault is bound to it
	OpSeal       = "seal"    // change the passphrase, bind the vault to the chip or release it
	OpRecover    = "recover" // open a bound vault with the recovery key and seal it anew
)

// Values of Request.Seal.
const (
	SealChip       = "chip"       // the passphrase and this machine's security chip
	SealPassphrase = "passphrase" // the passphrase alone
)

// Response codes for a request that did not succeed.
const (
	CodeLocked         = "locked"
	CodeNotInitialized = "not-initialized"
	CodeWrongPass      = "wrong-passphrase"
	CodeTooManyTries   = "too-many-tries"
	CodeNotFound       = "not-found"
	CodeRefused        = "refused"
	CodeBadRequest     = "bad-request"
	CodeError          = "error"
)

// Request is one message from a client. Which fields matter depends on Op.
type Request struct {
	Op         string `json:"op"`
	Name       string `json:"name,omitempty"`
	Value      []byte `json:"value,omitempty"`      // add: the original
	Passphrase []byte `json:"passphrase,omitempty"` // init, unlock, reveal, bind, seal, recover
	// NewPassphrase, for seal, replaces the passphrase. Absent keeps it.
	NewPassphrase []byte `json:"new_passphrase,omitempty"`
	// Seal says how the vault is to be locked from now on: SealChip or
	// SealPassphrase. For init, absent means SealPassphrase; for seal,
	// absent keeps what the vault has.
	Seal string `json:"seal,omitempty"`
	// NoRecovery, with SealChip, makes no recovery key: when the chip is
	// gone, so is the vault.
	NoRecovery bool `json:"no_recovery,omitempty"`
	// Recovery, for recover, is the recovery key as the owner typed it.
	Recovery []byte `json:"recovery,omitempty"`
	// Check, for init, seal and recover, asks whether the request would be
	// accepted, and changes nothing: the passphrase and the recovery key are
	// looked at, and the chip is asked whether it can be used. The command
	// line asks this before it shows a new recovery key, so that a command
	// that fails shows none.
	Check bool `json:"check,omitempty"`
	// NewRecovery is a recovery key that the client made and has shown to
	// the owner, as it was shown. With SealChip the vault is sealed with it,
	// and the answer carries no key. A key that the service makes and sends
	// back is lost when the answer does not arrive.
	NewRecovery []byte         `json:"new_recovery,omitempty"`
	Shape       bool           `json:"shape,omitempty"`   // add: also make a same-shape mask
	Text        []byte         `json:"text,omitempty"`    // mask-text
	Mask        string         `json:"mask,omitempty"`    // lookup-mask
	Limit       int            `json:"limit,omitempty"`   // log
	Binding     *vault.Binding `json:"binding,omitempty"` // bind; absent clears it
	// Claimed is what the caller says about itself. It is logged as a claim
	// and never used for a decision.
	Claimed *audit.Claimed `json:"claimed,omitempty"`
	// Note carries the outcome of something a client decided by itself, such
	// as a hook that denied a file read, so that it appears in the log.
	Note *Note `json:"note,omitempty"`
}

// Note is a client's report for the log.
type Note struct {
	Op     string `json:"op"`
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
}

// Status describes the service.
type Status struct {
	Version     string `json:"version"`
	Initialized bool   `json:"initialized"`
	Locked      bool   `json:"locked"`
	Secrets     int    `json:"secrets"`
	Broker      string `json:"broker,omitempty"`
	// BrokerSocket is a socket on which the same broker answers, for a
	// program in a container that has no network.
	BrokerSocket string `json:"broker_socket,omitempty"`
	PGBroker     string `json:"pg_broker,omitempty"`
	// Gates are the ways to AI services on which originals are taken out
	// of what is sent. They hold addresses and never a secret.
	Gates []Gate `json:"gates,omitempty"`
	// GateKeys is "vault" when the gates pass on no other key than one that
	// they put in themselves, "any" when a program in a container may show a
	// key of its own, and empty when only one outside may.
	GateKeys string `json:"gate_keys,omitempty"`
	// GateWeb is "off" when the gates pass nothing on that has a service go
	// out by itself, "on" when they always do, and empty when they do it for
	// a program outside a container.
	GateWeb      string `json:"gate_web,omitempty"`
	LockFailures int64  `json:"memory_lock_failures"`
	Dumpable     bool   `json:"dumpable"`
	// Seal says what opens the vault: "passphrase", or "chip" for the
	// passphrase together with this machine's security chip.
	Seal string `json:"seal,omitempty"`
	// Warnings are things about this machine's set-up that weaken the vault,
	// each as one sentence.
	Warnings []string `json:"warnings,omitempty"`
}

// Gate is one way to an AI service through the broker's address.
type Gate struct {
	Name string `json:"name"`
	// URL is the address a tool is given in place of the service's own.
	URL string `json:"url"`
	// Upstream is where the gate sends what it was given.
	Upstream string `json:"upstream"`
	// Given says that an option of the service named this gate; the others
	// are the well-known services the program knows by itself.
	Given bool `json:"given,omitempty"`
}

// Chip describes the machine's security chip and the vault's tie to it.
type Chip struct {
	Bound       bool `json:"bound"`        // the vault needs the chip, or the recovery key
	HasRecovery bool `json:"has_recovery"` // a bound vault can be opened with a recovery key
	// Device is where the service looks for the chip.
	Device string `json:"device,omitempty"`
	// Usable says that a chip answered and can hold the vault's key.
	// Problem says why not.
	Usable       bool   `json:"usable"`
	Problem      string `json:"problem,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
}

// Response is the service's answer.
type Response struct {
	OK      bool         `json:"ok"`
	Code    string       `json:"code,omitempty"`
	Error   string       `json:"error,omitempty"`
	Status  *Status      `json:"status,omitempty"`
	Secret  *vault.Meta  `json:"secret,omitempty"`
	Secrets []vault.Meta `json:"secrets,omitempty"`
	Text    []byte       `json:"text,omitempty"`
	Hits    []match.Hit  `json:"hits,omitempty"`
	Value   []byte       `json:"value,omitempty"` // reveal only
	Chip    *Chip        `json:"chip,omitempty"`
	// Recovery is a new recovery key, as it is shown to the owner. It is
	// sent once, by init, seal and recover, and kept nowhere.
	Recovery []byte            `json:"recovery,omitempty"`
	Entries  []json.RawMessage `json:"entries,omitempty"`
}

// Write sends one message.
func Write(w io.Writer, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(body) > MaxFrame {
		return fmt.Errorf("message of %d bytes is over the limit of %d", len(body), MaxFrame)
	}
	frame := make([]byte, 4, 4+len(body))
	binary.BigEndian.PutUint32(frame, uint32(len(body)))
	frame = append(frame, body...)
	_, err = w.Write(frame)
	clear(frame)
	clear(body)
	return err
}

// Read receives one message into v.
func Read(r io.Reader, v any) error {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(head[:])
	if n > MaxFrame {
		return fmt.Errorf("message of %d bytes is over the limit of %d", n, MaxFrame)
	}
	body := make([]byte, n)
	defer clear(body)
	if _, err := io.ReadFull(r, body); err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

// ErrNotRunning means nothing is listening on the socket.
var ErrNotRunning = errors.New("claimtagd is not running")

// ErrNoAnswer means the request was sent and no answer came: whether the
// service acted on it is not known.
var ErrNoAnswer = errors.New("no answer from claimtagd")

// Call sends one request to the service at socket and returns its response.
func Call(socket string, req *Request) (*Response, error) {
	return CallWithin(socket, req, 60*time.Second)
}

// CallWithin is Call with a limit on the whole exchange, for a caller that
// has to answer somebody else in time.
func CallWithin(socket string, req *Request, limit time.Duration) (*Response, error) {
	// A request that cannot fit is refused before anything is encoded or
	// sent. In JSON every 3 bytes of a text become 4, so a text near the
	// limit would be encoded in full, at some cost, only to be thrown away.
	if n := base64.StdEncoding.EncodedLen(len(req.Text)) + base64.StdEncoding.EncodedLen(len(req.Value)); n > MaxFrame {
		return nil, fmt.Errorf("message of more than %d bytes is over the limit of %d", n, MaxFrame)
	}
	conn, err := net.DialTimeout("unix", socket, min(limit, 3*time.Second))
	if err != nil {
		return nil, fmt.Errorf("%w (socket %s)", ErrNotRunning, socket)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(limit))
	werr := Write(conn, req)
	if werr != nil {
		// The service turns some callers away without reading what they
		// send, and then the request cannot be written. Its answer is
		// there all the same, and says why.
		var sent *net.OpError
		if !errors.As(werr, &sent) {
			return nil, werr // nothing was sent: the request itself is at fault
		}
		conn.SetReadDeadline(time.Now().Add(min(limit, 2*time.Second)))
	}
	var resp Response
	if err := Read(conn, &resp); err != nil {
		if werr != nil {
			return nil, werr
		}
		return nil, fmt.Errorf("%w: %v", ErrNoAnswer, err)
	}
	return &resp, nil
}
