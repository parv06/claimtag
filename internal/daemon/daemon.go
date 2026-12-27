// Package daemon is the vault service: it owns the vault file, answers
// requests on a Unix socket and writes the audit log.
package daemon

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/keyseal"
	"claimtag/internal/match"
	"claimtag/internal/paths"
	"claimtag/internal/secmem"
	"claimtag/internal/tpm"
	"claimtag/internal/vault"
	"claimtag/rules"
)

// Version is reported by status.
// Version is set at build time for a release.
var Version = "0.1.0-dev"

// MinPassphraseLen is the shortest passphrase init accepts.
const MinPassphraseLen = 12

// Config says where the service keeps its files and when it locks itself.
type Config struct {
	Paths paths.Paths
	// Idle is how long the vault stays unlocked without a request that needs
	// the key. Zero means it never locks by itself.
	Idle time.Duration
	// Owner is the user id the service answers. Nil means the user the
	// service runs as. The packaged service runs as its own system user and
	// answers the one owner named in its configuration.
	Owner *int
	// AllowAgentCallers switches off the refusal of owner-only requests
	// (reveal, bind, remove) from a program that an AI tool started. It is
	// for tests and for a machine where every terminal is an AI tool's. The
	// passphrase is still asked for where it was before.
	AllowAgentCallers bool
	// AllowAgentListeners lets the brokers send an original to a
	// destination on this machine when the program that listens there was
	// started by an AI tool. It is for tests, which run their own servers,
	// and for a machine where every terminal is an AI tool's.
	AllowAgentListeners bool
	// Chip is where the machine's security chip is found: empty for the
	// kernel's device, or "unix:PATH" for the socket of a software chip,
	// which the tests use. Nothing is asked of the chip until a vault is
	// bound to it.
	Chip string
}

// Server is one running service.
type Server struct {
	cfg Config
	uid int
	log *audit.Logger
	ln  *net.UnixListener

	mu       sync.Mutex
	v        *vault.Vault   // nil until a vault file exists
	m        *match.Matcher // replaces originals with standard masks
	mShape   *match.Matcher // the same, preferring same-shape masks
	timer    *time.Timer
	closed   bool
	extra    []Extension
	wg       sync.WaitGroup
	brokerA  string
	pgA      string
	brokerS  string
	gates    []ipc.Gate
	gateKeys string
	gateWeb  string

	warnings []string // about this machine's set-up; fixed at start

	// aiTool names the AI tool a caller is or was started by, or "".
	// Tests replace it.
	aiTool func(identity.Peer) string

	pass passGate         // guarded by mu
	now  func() time.Time // tests replace it

	strangers strangerLog
	// accept takes the next connection. Tests replace it.
	accept func() (*net.UnixConn, error)
	// beforeSearch, when set, runs just before a text is searched, outside
	// the lock. Tests set it.
	beforeSearch func()
	// slots bounds how many requests of the owner's programs are read and
	// answered at one time: each may be 16 MiB long.
	slots chan struct{}

	// openChip connects to the security chip. Tests replace it.
	openChip func() (*tpm.Chip, error)
}

// Guessing the passphrase through the socket is slowed down. Three wrong
// tries in a row are free. After that every try has to wait: one second,
// then twice as long each time, up to half a minute. The right passphrase
// ends it. The count is kept in memory only.
const (
	freeTries   = 3
	maxPassWait = 30 * time.Second
)

const (
	// maxRequests is how many requests are handled at one time.
	maxRequests = 32
	// readWait is how long a caller has to send its request.
	readWait = 10 * time.Second
)

type passGate struct {
	fails int
	next  time.Time // no passphrase is looked at before this moment
}

// wait is how long a caller still has to wait before the next try.
func (g *passGate) wait(now time.Time) time.Duration {
	if now.Before(g.next) {
		return g.next.Sub(now)
	}
	return 0
}

func (g *passGate) record(right bool, now time.Time) {
	if right {
		*g = passGate{}
		return
	}
	g.fails++
	if g.fails < freeTries {
		return
	}
	d := maxPassWait
	if shift := g.fails - freeTries; shift < 5 {
		d = time.Second << shift
	}
	g.next = now.Add(d)
}

// errTooManyTries is returned in place of looking at a passphrase.
type errTooManyTries struct{ wait time.Duration }

func (e errTooManyTries) Error() string {
	sec := int((e.wait + time.Second - 1) / time.Second)
	unit := "seconds"
	if sec == 1 {
		unit = "second"
	}
	return fmt.Sprintf("too many wrong passphrases: wait %d %s and try again", sec, unit)
}

// tryPass runs check, which tests a passphrase against the vault, unless too
// many wrong ones came just before. The caller holds mu.
func (s *Server) tryPass(check func() error) error {
	if w := s.pass.wait(s.now()); w > 0 {
		return errTooManyTries{w}
	}
	err := check()
	if err == nil || errors.Is(err, keyseal.ErrWrongKey) {
		s.pass.record(err == nil, s.now())
	}
	return err
}

// ownerOnly are the requests that only the owner may make: they let an
// original out, say where one may go, destroy one, or keep the hooks from
// recognising them.
var ownerOnly = map[string]string{
	ipc.OpInit:    "creating the vault and choosing its passphrase",
	ipc.OpReveal:  "seeing an original",
	ipc.OpBind:    "saying where a secret may be sent",
	ipc.OpRemove:  "deleting a secret",
	ipc.OpLock:    "locking the vault, without which claimtag's hooks do not know your secrets,",
	ipc.OpSeal:    "changing what opens the vault",
	ipc.OpRecover: "opening the vault with the recovery key",
}

// Extension is a part of the service that needs to know when the vault locks
// or its contents change. The broker is one.
type Extension interface {
	VaultChanged()
}

// New prepares the service: folders, the audit log, and the vault file if one exists.
func New(cfg Config) (*Server, error) {
	for _, p := range []string{cfg.Paths.Socket, cfg.Paths.Vault, cfg.Paths.Audit} {
		if err := paths.MakePrivateDir(filepath.Dir(p)); err != nil {
			return nil, err
		}
	}
	log, err := audit.Open(cfg.Paths.Audit)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, uid: identity.CurrentUID(), log: log, aiTool: identity.AITool, now: time.Now,
		slots: make(chan struct{}, maxRequests)}
	s.openChip = func() (*tpm.Chip, error) { return tpm.Open(cfg.Chip) }
	// A folder that was there before is not changed, only reported.
	if dir := filepath.Dir(cfg.Paths.Vault); paths.PrivateProblem(dir) != "" {
		s.warnings = append(s.warnings, "the vault's folder "+dir+" is not private: "+paths.PrivateProblem(dir))
	}
	if cfg.Owner != nil {
		s.uid = *cfg.Owner
	}
	if vault.Exists(cfg.Paths.Vault) {
		if s.v, err = vault.Load(cfg.Paths.Vault); err != nil {
			log.Close()
			return nil, err
		}
	}
	return s, nil
}

// OwnerUID is the user id the service answers.
func (s *Server) OwnerUID() int { return s.uid }

// AgentListenersAllowed reports whether a destination on this machine may
// be a program that an AI tool started.
func (s *Server) AgentListenersAllowed() bool { return s.cfg.AllowAgentListeners }

// Listen opens the socket.
func (s *Server) Listen() error {
	ln, err := s.OpenSocket(s.cfg.Paths.Socket)
	if err != nil {
		return err
	}
	s.ln = ln
	if s.accept == nil {
		s.accept = ln.AcceptUnix
	}
	return nil
}

// OpenSocket opens a socket that the owner can reach. A socket file left by a
// service that is gone is replaced; any other file stays, and is an error.
func (s *Server) OpenSocket(sock string) (*net.UnixListener, error) {
	if there, err := os.Lstat(sock); err == nil {
		if there.Mode().IsRegular() && there.Size() > 0 {
			return nil, fmt.Errorf("%s is there already and is no socket", sock)
		}
		if c, err := net.DialTimeout("unix", sock, time.Second); err == nil {
			c.Close()
			return nil, errors.New("claimtagd is already running on " + sock)
		}
		// A folder goes only when it is empty. Docker makes one when a
		// container asks for the socket while the service is not running.
		if err := os.Remove(sock); err != nil {
			return nil, fmt.Errorf("%s is there already and is no socket: %w", sock, err)
		}
	}
	if len(sock) > paths.MaxSocketPath() {
		return nil, fmt.Errorf("the socket's path is too long for this system (%d characters, at most %d): set CLAIMTAG_HOME to a shorter folder", len(sock), paths.MaxSocketPath())
	}
	// The socket is for the service's own user only. When the service
	// answers another user, that user must be able to connect, so the
	// socket is open to all; every caller is still checked by its user,
	// which comes from the operating system.
	ln, err := listenSocket(sock, s.uid != identity.CurrentUID())
	if err != nil {
		return nil, err
	}
	ln.SetUnlinkOnClose(true)
	return ln, nil
}

// ShareFolder makes the folder for a socket that a container may have. It
// holds nothing else, so the folder as a whole can be given to a container, and
// the container finds the new socket there when the service starts again.
func (s *Server) ShareFolder(dir string) error {
	mode := os.FileMode(0o700)
	if s.uid != identity.CurrentUID() {
		mode = 0o755 // the owner is another user, and has to get in
	}
	switch err := os.Mkdir(dir, mode); {
	case errors.Is(err, os.ErrExist):
		return nil
	case err != nil:
		return err
	}
	return os.Chmod(dir, mode) // whatever the service's umask is
}

// Serve answers requests until Close.
func (s *Server) Serve() error {
	var wait time.Duration
	for {
		conn, err := s.accept()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return nil
			}
			if errors.Is(err, net.ErrClosed) {
				return err
			}
			// Out of file descriptors, or a caller that went away while it
			// waited: that passes. The service does not end because of what
			// its callers do.
			wait = min(max(2*wait, 5*time.Millisecond), time.Second)
			time.Sleep(wait)
			continue
		}
		wait = 0
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handle(conn)
		}()
	}
}

// Close stops the service and drops the keys.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	s.lockNow()
	s.mu.Unlock()
	if s.ln != nil {
		s.ln.Close()
	}
	s.wg.Wait()
	s.log.Close()
}

// Audit lets other parts of the service (the broker) write to the same log.
func (s *Server) Audit() *audit.Logger { return s.log }

// AddExtension registers a part of the service that follows the vault's state.
func (s *Server) AddExtension(e Extension) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extra = append(s.extra, e)
}

// SetBrokerAddr records the broker's address for status.
func (s *Server) SetBrokerAddr(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.brokerA = addr
}

// SetBrokerSocket records the path of the broker's socket for status.
func (s *Server) SetBrokerSocket(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.brokerS = path
}

// SetGates records the broker's gates for status, with the rules for all of
// them: whose keys they pass on, and whether a service may go out by itself.
func (s *Server) SetGates(gates []ipc.Gate, keys, web string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gates, s.gateKeys, s.gateWeb = gates, keys, web
}

// SetPGBrokerAddr records the PostgreSQL broker's address for status.
func (s *Server) SetPGBrokerAddr(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pgA = addr
}

// Vault returns the vault, or nil when none exists yet.
func (s *Server) Vault() *vault.Vault {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.v
}

// MaskBytes replaces known originals in text. It reports false when the vault is locked.
func (s *Server) MaskBytes(text []byte) ([]byte, []match.Hit, bool) {
	s.mu.Lock()
	m := s.m
	s.mu.Unlock()
	if m == nil {
		return nil, nil, false
	}
	return m.TryMask(text)
}

// MaskWriter returns a writer that masks a stream on its way to w. It reports
// false when the vault is locked.
func (s *Server) MaskWriter(w io.Writer) (*match.Writer, bool) {
	s.mu.Lock()
	m := s.m
	s.mu.Unlock()
	if m == nil {
		return nil, false
	}
	return m.NewWriter(w), true
}

// Touch counts as a use of the vault, for the idle lock.
func (s *Server) Touch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.v != nil && !s.v.Locked() {
		s.touch()
	}
}

// lockNow drops keys and matchers. The caller holds s.mu.
func (s *Server) lockNow() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.m.Close()
	s.mShape.Close()
	s.m, s.mShape = nil, nil
	if s.v != nil {
		s.v.Lock()
	}
	for _, e := range s.extra {
		e.VaultChanged()
	}
}

// touch restarts the idle timer. The caller holds s.mu.
func (s *Server) touch() {
	if s.cfg.Idle <= 0 {
		return
	}
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(s.cfg.Idle, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.v != nil && !s.v.Locked() {
			s.lockNow()
			s.log.Write(audit.Entry{Op: "auto-lock", Result: audit.OK, Reason: "idle"})
		}
	})
}

// rebuild makes new matchers from the vault. The caller holds s.mu.
func (s *Server) rebuild() error {
	var std, shape match.Builder
	err := s.v.Each(func(m vault.Meta, value []byte) error {
		if err := std.Add(m.ID, m.Mask, value); err != nil {
			return err
		}
		preferred := m.Mask
		if m.ShapeMask != "" {
			preferred = m.ShapeMask
		}
		return shape.Add(m.ID, preferred, value)
	})
	if err != nil {
		std.Build().Close()
		shape.Build().Close()
		return err
	}
	s.m.Close()
	s.mShape.Close()
	s.m, s.mShape = std.Build(), shape.Build()
	for _, e := range s.extra {
		e.VaultChanged()
	}
	return nil
}

func (s *Server) handle(conn *net.UnixConn) {
	defer conn.Close()
	// Who is calling comes first, and from the operating system. Nothing is
	// read from a caller that is not the owner.
	peer, perr := identity.FromConn(conn)
	if perr != nil || peer.UID != s.uid {
		s.turnAway(conn, &peer, perr)
		return
	}
	s.slots <- struct{}{}
	defer func() { <-s.slots }()
	conn.SetDeadline(time.Now().Add(readWait))
	var req ipc.Request
	if err := ipc.Read(conn, &req); err != nil {
		s.log.Write(audit.Entry{Op: "unreadable-request", Result: audit.Refused, Reason: "the request could not be read", Caller: &peer})
		ipc.Write(conn, &ipc.Response{Code: ipc.CodeBadRequest, Error: "the request could not be read"})
		return
	}
	conn.SetDeadline(time.Now().Add(60 * time.Second))
	var (
		resp  *ipc.Response
		entry audit.Entry
	)
	switch {
	case ownerOnly[req.Op] != "" && !s.cfg.AllowAgentCallers && s.aiTool(peer) != "":
		// Best effort, and a second line only: see identity.AITool.
		resp, entry = refuse(ipc.CodeRefused, fmt.Sprintf("this request comes from a program that %s started, and %s is for the owner alone. Run the command yourself, in a terminal that no AI tool controls.", s.aiTool(peer), ownerOnly[req.Op]))
	case req.Op == ipc.OpMaskText:
		resp, entry = s.maskText(&req)
	default:
		resp, entry = s.dispatch(&req)
	}
	secmem.Wipe(req.Value)
	secmem.Wipe(req.Passphrase)
	secmem.Wipe(req.NewPassphrase)
	secmem.Wipe(req.Recovery)
	secmem.Wipe(req.NewRecovery)
	secmem.Wipe(req.Text) // it may hold originals: it came to have them masked
	if entry.Op == "" {
		entry.Op = opName(req.Op)
		if req.Check && (req.Op == ipc.OpInit || req.Op == ipc.OpSeal || req.Op == ipc.OpRecover) {
			entry.Op += "-check" // a question that was refused is still only a question
		}
	}
	entry.Caller = &peer
	entry.Claimed = limitClaim(req.Claimed)
	if err := s.log.Write(entry); err != nil && len(resp.Value) > 0 {
		// No original leaves without a line in the log.
		secmem.Wipe(resp.Value)
		resp = &ipc.Response{Code: ipc.CodeError, Error: "the request could not be written to the log, so the original was not given out"}
	}
	ipc.Write(conn, resp)
	secmem.Wipe(resp.Value)
	secmem.Wipe(resp.Recovery)
}

// maskText replaces known originals in a text. The search runs outside the
// service's lock: a long text must not hold up every other request.
func (s *Server) maskText(req *ipc.Request) (*ipc.Response, audit.Entry) {
	for try := 0; try < 2; try++ {
		s.mu.Lock()
		m, none := s.m, s.v == nil
		if req.Shape {
			m = s.mShape
		}
		s.mu.Unlock()
		if none {
			return refuse(ipc.CodeNotInitialized, "no vault yet: run 'claimtag init'")
		}
		if m == nil {
			break
		}
		if s.beforeSearch != nil {
			s.beforeSearch()
		}
		out, hits, ok := m.TryMask(req.Text)
		if !ok {
			continue // the vault's contents changed just now, or it locked: look again
		}
		s.mu.Lock()
		s.touch()
		s.mu.Unlock()
		return &ipc.Response{OK: true, Text: out, Hits: hits}, okEntry(audit.GotMasked, uniqueIDs(hits)...)
	}
	return refuse(ipc.CodeLocked, "the vault is locked")
}

func limitClaim(c *audit.Claimed) *audit.Claimed {
	if c == nil {
		return nil
	}
	return &audit.Claimed{Agent: clean(c.Agent), Event: clean(c.Event), PID: c.PID, Exe: clean(c.Exe)}
}

func refuse(code, msg string) (*ipc.Response, audit.Entry) {
	result := audit.Refused
	if code == ipc.CodeError {
		result = audit.Failed
	}
	return &ipc.Response{Code: code, Error: msg}, audit.Entry{Result: result, Reason: msg}
}

func okEntry(received string, ids ...string) audit.Entry {
	return audit.Entry{Result: audit.OK, Received: received, SecretIDs: ids}
}

// vaultErr turns a vault error into a response. Vault errors never hold a value.
func (s *Server) vaultErr(err error) (*ipc.Response, audit.Entry) {
	var wait errTooManyTries
	switch {
	case errors.As(err, &wait):
		return refuse(ipc.CodeTooManyTries, wait.Error())
	case errors.Is(err, vault.ErrLocked):
		return refuse(ipc.CodeLocked, "the vault is locked")
	case errors.Is(err, vault.ErrNotFound):
		return refuse(ipc.CodeNotFound, err.Error())
	case errors.Is(err, keyseal.ErrWrongRecovery):
		return refuse(ipc.CodeWrongPass, "wrong passphrase or recovery key")
	case errors.Is(err, keyseal.ErrWrongKey):
		return refuse(ipc.CodeWrongPass, "wrong passphrase")
	case errors.Is(err, keyseal.ErrNoChip):
		// The chip may only be out of reach for now. Opening the vault with
		// the recovery key is for a chip that is gone for good.
		msg := err.Error() + ". See what the chip says: claimtag tpm status"
		if s.v != nil && s.v.HasRecovery() {
			msg += ". If the chip is gone for good, the vault still opens with the recovery key: claimtag recover"
		}
		return refuse(ipc.CodeError, msg)
	case errors.Is(err, keyseal.ErrOtherChip):
		if s.v != nil && s.v.HasRecovery() {
			return refuse(ipc.CodeError, err.Error()+". With the recovery key the vault still opens: claimtag recover")
		}
		return refuse(ipc.CodeError, err.Error()+". No recovery key was made for this vault: without the chip it was bound to, it cannot be opened")
	case errors.Is(err, vault.ErrTampered):
		return refuse(ipc.CodeError, err.Error())
	}
	return refuse(ipc.CodeBadRequest, err.Error())
}

func (s *Server) dispatch(req *ipc.Request) (*ipc.Response, audit.Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch req.Op {
	case ipc.OpStatus:
		st := &ipc.Status{Version: Version, Initialized: s.v != nil, Locked: true, Broker: s.brokerA, BrokerSocket: s.brokerS, PGBroker: s.pgA, Gates: s.gates, GateKeys: s.gateKeys, GateWeb: s.gateWeb,
			LockFailures: secmem.LockFailures(), Dumpable: dumpable(), Warnings: s.warnings}
		if s.v != nil {
			st.Locked, st.Secrets, st.Seal = s.v.Locked(), s.v.Count(), sealName(s.v.SealKind())
		}
		return &ipc.Response{OK: true, Status: st}, okEntry(audit.GotMetadata)

	case ipc.OpInit:
		if s.v != nil {
			return refuse(ipc.CodeBadRequest, "a vault already exists")
		}
		if len(req.Passphrase) < MinPassphraseLen {
			return refuse(ipc.CodeBadRequest, fmt.Sprintf("the passphrase must have at least %d characters", MinPassphraseLen))
		}
		sealer, issued, err := s.newSealer(req.Seal, req.Passphrase, !req.NoRecovery, req.NewRecovery)
		if err != nil {
			return refuse(ipc.CodeBadRequest, err.Error())
		}
		defer issued.wipe()
		if req.Check {
			return s.checked(ipc.OpInit, req.Seal)
		}
		v, err := vault.Create(s.cfg.Paths.Vault, sealer)
		if err != nil {
			return refuse(ipc.CodeError, err.Error())
		}
		s.v = v
		if err := s.rebuild(); err != nil {
			return refuse(ipc.CodeError, err.Error())
		}
		s.touch()
		if sealName(v.SealKind()) == ipc.SealChip {
			return issued.answer("init+tpm-bind")
		}
		return issued.answer(ipc.OpInit)

	case ipc.OpChip:
		return &ipc.Response{OK: true, Chip: s.chip()}, okEntry(audit.GotMetadata)
	}

	if s.v == nil {
		if req.Op == ipc.OpNote {
			return s.note(req)
		}
		return refuse(ipc.CodeNotInitialized, "no vault yet: run 'claimtag init'")
	}

	switch req.Op {
	case ipc.OpUnlock:
		if err := s.tryPass(func() error { return s.v.Unlock(s.sealer(req.Passphrase)) }); err != nil {
			return s.vaultErr(err)
		}
		if err := s.rebuild(); err != nil {
			s.lockNow()
			return s.vaultErr(err)
		}
		s.touch()
		return &ipc.Response{OK: true}, okEntry(audit.GotNothing)

	case ipc.OpSeal:
		// The passphrase is changed, or the vault is bound to the security
		// chip or released from it. Whoever may do that decides what opens
		// the vault from now on, so the passphrase is asked for again.
		if s.v.Locked() {
			return refuse(ipc.CodeLocked, "the vault is locked")
		}
		pass := req.Passphrase
		if len(req.NewPassphrase) > 0 {
			if len(req.NewPassphrase) < MinPassphraseLen {
				return refuse(ipc.CodeBadRequest, fmt.Sprintf("the passphrase must have at least %d characters", MinPassphraseLen))
			}
			pass = req.NewPassphrase
		}
		kind := req.Seal
		if kind == "" {
			kind = sealName(s.v.SealKind())
		}
		sealer, issued, err := s.newSealer(kind, pass, !req.NoRecovery, req.NewRecovery)
		if err != nil {
			return refuse(ipc.CodeBadRequest, err.Error())
		}
		defer issued.wipe()
		if err := s.tryPass(func() error { return s.v.Check(s.sealer(req.Passphrase)) }); err != nil {
			return s.vaultErr(err)
		}
		if req.Check {
			return s.checked(ipc.OpSeal, kind)
		}
		was := sealName(s.v.SealKind())
		if err := s.v.Rekey(sealer); err != nil {
			return refuse(ipc.CodeError, "nothing was changed: "+err.Error())
		}
		s.touch()
		// The log says what the vault opened with before and what it opens
		// with now: binding and releasing must not look alike there.
		return issued.answer(sealOp(was, kind, len(req.NewPassphrase) > 0))

	case ipc.OpRecover:
		// The chip that the vault is bound to is gone. The recovery key
		// stands in for it once: the vault is opened and sealed anew at
		// once, for this machine's chip or for the passphrase alone, so
		// that it is never left in a state that only the old key opens.
		if s.v.SealKind() != keyseal.KindChip {
			return refuse(ipc.CodeBadRequest, "this vault is not bound to a security chip: it opens with the passphrase alone")
		}
		key, err := keyseal.ParseRecovery(req.Recovery)
		if err != nil {
			return refuse(ipc.CodeBadRequest, err.Error())
		}
		defer secmem.Wipe(key)
		sealer, issued, err := s.newSealer(req.Seal, req.Passphrase, !req.NoRecovery, req.NewRecovery)
		if err != nil {
			return refuse(ipc.CodeBadRequest, err.Error())
		}
		defer issued.wipe()
		with := keyseal.NewChipRecovery(req.Passphrase, key)
		if req.Check {
			if err := s.tryPass(func() error { return s.v.Probe(with) }); err != nil {
				return s.vaultErr(err)
			}
			return s.checked(ipc.OpRecover, req.Seal)
		}
		wasLocked := s.v.Locked()
		if err := s.tryPass(func() error {
			if wasLocked {
				return s.v.Unlock(with)
			}
			return s.v.Check(with)
		}); err != nil {
			return s.vaultErr(err)
		}
		if err := s.v.Rekey(sealer); err != nil {
			if wasLocked {
				s.lockNow()
			}
			return refuse(ipc.CodeError, "the recovery key is right, but the vault could not be sealed anew, so nothing was changed: "+err.Error())
		}
		if err := s.rebuild(); err != nil {
			s.lockNow()
			return s.vaultErr(err)
		}
		s.touch()
		if sealName(s.v.SealKind()) == ipc.SealChip {
			return issued.answer("recover+tpm-bind")
		}
		return issued.answer("recover+tpm-unbind")

	case ipc.OpLock:
		s.lockNow()
		return &ipc.Response{OK: true}, okEntry(audit.GotNothing)

	case ipc.OpList:
		return &ipc.Response{OK: true, Secrets: s.v.List()}, okEntry(audit.GotMetadata)

	case ipc.OpLookupMask:
		m, ok := s.v.ByMask(req.Mask)
		if !ok {
			return refuse(ipc.CodeNotFound, "that mask is not in the vault")
		}
		return &ipc.Response{OK: true, Secret: &m}, okEntry(audit.GotMetadata, m.ID)

	case ipc.OpLog:
		n := min(req.Limit, 10000)
		if n <= 0 {
			n = 50
		}
		entries, err := s.log.Tail(n)
		if err != nil {
			return refuse(ipc.CodeError, "the audit log could not be read")
		}
		for i, size := len(entries)-1, 0; i >= 0; i-- { // the newest, as many as fit into one answer
			if size += len(entries[i]) + 1; size > ipc.MaxFrame/2 {
				entries = entries[i+1:]
				break
			}
		}
		return &ipc.Response{OK: true, Entries: entries}, okEntry(audit.GotMetadata)

	case ipc.OpNote:
		return s.note(req)

	case ipc.OpAdd:
		keep := -1
		if req.Shape {
			keep = rules.PublicPrefixLen(req.Value)
		}
		m, err := s.v.Add(req.Name, req.Value, keep)
		if err != nil {
			return s.vaultErr(err)
		}
		if err := s.rebuild(); err != nil {
			return s.vaultErr(err)
		}
		s.touch()
		return &ipc.Response{OK: true, Secret: &m}, okEntry(audit.GotMask, m.ID)

	case ipc.OpRemove:
		m, err := s.v.Remove(req.Name)
		if err != nil {
			return s.vaultErr(err)
		}
		if err := s.rebuild(); err != nil {
			return s.vaultErr(err)
		}
		s.touch()
		return &ipc.Response{OK: true, Secret: &m}, okEntry(audit.GotNothing, m.ID)

	case ipc.OpBind:
		if s.v.Locked() {
			return refuse(ipc.CodeLocked, "the vault is locked")
		}
		if req.Binding != nil {
			if err := req.Binding.Validate(); err != nil {
				return refuse(ipc.CodeBadRequest, err.Error())
			}
		}
		// A binding is the owner's approval of a destination, so it is asked
		// for the way an original is: with the passphrase again. An unlocked
		// vault is not enough, because every program of the user can reach it.
		if len(req.Passphrase) == 0 {
			return refuse(ipc.CodeWrongPass, "changing where a secret may be sent needs the passphrase again")
		}
		if err := s.tryPass(func() error { return s.v.Check(s.sealer(req.Passphrase)) }); err != nil {
			return s.vaultErr(err)
		}
		m, err := s.v.SetBinding(req.Name, req.Binding)
		if err != nil {
			return s.vaultErr(err)
		}
		if err := s.rebuild(); err != nil {
			return s.vaultErr(err)
		}
		s.touch()
		return &ipc.Response{OK: true, Secret: &m}, okEntry(audit.GotMetadata, m.ID)

	case ipc.OpReveal:
		if s.v.Locked() {
			return refuse(ipc.CodeLocked, "the vault is locked")
		}
		// The passphrase is asked for again: an unlocked vault is not enough to see an original.
		if err := s.tryPass(func() error { return s.v.Check(s.sealer(req.Passphrase)) }); err != nil {
			return s.vaultErr(err)
		}
		resp := &ipc.Response{OK: true}
		var id string
		err := s.v.WithValue(req.Name, func(m vault.Meta, value []byte) error {
			id = m.ID
			resp.Value = append([]byte(nil), value...) // wiped by handle after it is sent
			return nil
		})
		if err != nil {
			return s.vaultErr(err)
		}
		s.touch()
		return resp, okEntry(audit.GotOriginal, id)
	}
	return refuse(ipc.CodeBadRequest, "unknown operation")
}

// sealer returns what opens the vault as it is now, for passphrase.
func (s *Server) sealer(passphrase []byte) keyseal.Sealer {
	if s.v.SealKind() == keyseal.KindChip {
		return keyseal.NewChip(passphrase, s.openChip)
	}
	return keyseal.NewPassphrase(passphrase)
}

func sealName(kind string) string {
	if kind == keyseal.KindChip {
		return ipc.SealChip
	}
	return ipc.SealPassphrase
}

// checked answers a request that only asked whether it would be accepted.
// What could be looked at without changing anything was: the last thing is
// the chip, when the vault is to be bound to it.
func (s *Server) checked(op, seal string) (*ipc.Response, audit.Entry) {
	if seal == ipc.SealChip {
		if c := s.chip(); !c.Usable {
			return refuse(ipc.CodeError, "this machine's security chip cannot be used: "+c.Problem)
		}
	}
	entry := okEntry(audit.GotNothing)
	entry.Op = op + "-check"
	return &ipc.Response{OK: true}, entry
}

// newKey is the recovery key that belongs to a new seal.
type newKey struct {
	chip  *keyseal.Chip // nil: the new seal has no recovery key
	given []byte        // the key the caller made, parsed; nil when the service makes it
}

// answer is the response to a request that sealed the vault anew, and its
// line in the log, which says whether a recovery key now exists. A key that
// the caller made is not sent back: the caller has it.
func (k *newKey) answer(op string) (*ipc.Response, audit.Entry) {
	resp, entry := &ipc.Response{OK: true}, okEntry(audit.GotNothing)
	entry.Op = op
	switch {
	case k.chip == nil:
	case k.given != nil:
		entry.Op += "+recovery-key"
	case k.chip.RecoveryKey() != nil:
		entry.Op += "+recovery-key"
		entry.Received = audit.GotRecovery
		resp.Recovery = keyseal.FormatRecovery(k.chip.RecoveryKey())
	}
	return resp, entry
}

func (k *newKey) wipe() {
	secmem.Wipe(k.given)
	if k.chip != nil {
		secmem.Wipe(k.chip.RecoveryKey())
	}
}

// newSealer returns what a vault is to be sealed with from now on. given is
// a recovery key that the caller made and has shown to the owner already;
// without one, and with recovery set, the sealer makes a key itself.
func (s *Server) newSealer(seal string, passphrase []byte, recovery bool, given []byte) (keyseal.Sealer, *newKey, error) {
	switch seal {
	case "", ipc.SealPassphrase:
		if len(given) > 0 {
			// The owner was shown a key that would open nothing.
			return nil, nil, errors.New("a recovery key belongs to a vault that is bound to the security chip, and this one will not be")
		}
		return keyseal.NewPassphrase(passphrase), &newKey{}, nil
	case ipc.SealChip:
		if len(given) > 0 && !recovery {
			return nil, nil, errors.New("the request asks for no recovery key and brings one")
		}
		c := keyseal.NewChip(passphrase, s.openChip)
		k := &newKey{}
		switch {
		case len(given) > 0:
			key, err := keyseal.ParseRecovery(given)
			if err != nil {
				return nil, nil, err
			}
			c.WithRecovery(key)
			k.chip, k.given = c, key
		case recovery:
			c.WithRecoveryKey()
			k.chip = c
		}
		return c, k, nil
	}
	return nil, nil, fmt.Errorf("a vault can be sealed with %q or %q", ipc.SealPassphrase, ipc.SealChip)
}

// chip asks the security chip about itself. It changes nothing in the chip.
func (s *Server) chip() *ipc.Chip {
	out := &ipc.Chip{Device: s.cfg.Chip}
	if out.Device == "" {
		out.Device = tpm.DefaultDevice
	}
	if s.v != nil {
		out.Bound = s.v.SealKind() == keyseal.KindChip
		out.HasRecovery = s.v.HasRecovery()
	}
	chip, err := s.openChip()
	if err != nil {
		out.Problem = err.Error()
		return out
	}
	defer chip.Close()
	info, err := chip.Info()
	switch {
	case err != nil:
		out.Problem = err.Error()
	case info.Family != "2.0":
		out.Problem = "the chip is not a TPM 2.0"
	case info.OwnerPassword:
		out.Problem = tpm.ErrOwnerPassword.Error()
	case !info.StorageEnabled:
		out.Problem = tpm.ErrDisabled.Error()
	default:
		out.Usable = true
	}
	out.Manufacturer = info.Manufacturer
	return out
}

// note writes a client's own report to the log. Only hook events may be reported this way.
func (s *Server) note(req *ipc.Request) (*ipc.Response, audit.Entry) {
	if req.Note == nil {
		return refuse(ipc.CodeBadRequest, "a note needs content")
	}
	result := req.Note.Result
	if result != audit.OK && result != audit.Refused && result != audit.Failed {
		return refuse(ipc.CodeBadRequest, "unknown result in note")
	}
	return &ipc.Response{OK: true}, audit.Entry{Op: "hook:" + clean(req.Note.Op), Result: result,
		Reason: clean(req.Note.Reason), Received: audit.GotNothing}
}

func uniqueIDs(hits []match.Hit) []string {
	seen := map[string]bool{}
	var ids []string
	for _, h := range hits {
		if !seen[h.ID] {
			seen[h.ID] = true
			ids = append(ids, h.ID)
		}
	}
	return ids
}
