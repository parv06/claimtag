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
}

// Server is one running service.
type Server struct {
	cfg Config
	uid int
	log *audit.Logger
	ln  *net.UnixListener

	mu      sync.Mutex
	v       *vault.Vault   // nil until a vault file exists
	m       *match.Matcher // replaces originals with standard masks
	mShape  *match.Matcher // the same, preferring same-shape masks
	timer   *time.Timer
	closed  bool
	extra   []Extension
	wg      sync.WaitGroup
	brokerA string
	pgA     string

	warnings []string // about this machine's set-up; fixed at start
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
	s := &Server{cfg: cfg, uid: identity.CurrentUID(), log: log}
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

// Listen opens the socket. A socket file left by a service that is gone is replaced.
func (s *Server) Listen() error {
	sock := s.cfg.Paths.Socket
	if _, err := os.Lstat(sock); err == nil {
		if c, err := net.DialTimeout("unix", sock, time.Second); err == nil {
			c.Close()
			return errors.New("claimtagd is already running on " + sock)
		}
		if err := os.Remove(sock); err != nil {
			return err
		}
	}
	if len(sock) > paths.MaxSocketPath() {
		return fmt.Errorf("the socket's path is too long for this system (%d characters, at most %d): set CLAIMTAG_HOME to a shorter folder", len(sock), paths.MaxSocketPath())
	}
	// The socket is for the service's own user only. When the service
	// answers another user, that user must be able to connect, so the
	// socket is open to all; every caller is still checked by its user,
	// which comes from the operating system.
	ln, err := listenSocket(sock, s.uid != identity.CurrentUID())
	if err != nil {
		return err
	}
	ln.SetUnlinkOnClose(true)
	s.ln = ln
	return nil
}

// Serve answers requests until Close.
func (s *Server) Serve() error {
	for {
		conn, err := s.ln.AcceptUnix()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return nil
			}
			return err
		}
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
	conn.SetDeadline(time.Now().Add(60 * time.Second))
	peer, perr := identity.FromConn(conn)
	var req ipc.Request
	if err := ipc.Read(conn, &req); err != nil {
		s.log.Write(audit.Entry{Op: "unreadable-request", Result: audit.Refused, Reason: "the request could not be read", Caller: &peer})
		ipc.Write(conn, &ipc.Response{Code: ipc.CodeBadRequest, Error: "the request could not be read"})
		return
	}
	var (
		resp  *ipc.Response
		entry audit.Entry
	)
	switch {
	case perr != nil:
		resp, entry = refuse(ipc.CodeRefused, "the caller could not be identified")
	case peer.UID != s.uid:
		resp, entry = refuse(ipc.CodeRefused, "this vault belongs to another user")
	default:
		resp, entry = s.dispatch(&req)
	}
	secmem.Wipe(req.Value)
	secmem.Wipe(req.Passphrase)
	if entry.Op == "" {
		entry.Op = req.Op
	}
	entry.Caller = &peer
	entry.Claimed = limitClaim(req.Claimed)
	s.log.Write(entry)
	ipc.Write(conn, resp)
	secmem.Wipe(resp.Value)
}

func limitClaim(c *audit.Claimed) *audit.Claimed {
	if c == nil {
		return nil
	}
	return &audit.Claimed{Agent: short(c.Agent), Event: short(c.Event), PID: c.PID, Exe: short(c.Exe)}
}

func short(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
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

// fromVaultErr turns a vault error into a response. Vault errors never hold a value.
func fromVaultErr(err error) (*ipc.Response, audit.Entry) {
	switch {
	case errors.Is(err, vault.ErrLocked):
		return refuse(ipc.CodeLocked, "the vault is locked")
	case errors.Is(err, vault.ErrNotFound):
		return refuse(ipc.CodeNotFound, err.Error())
	case errors.Is(err, keyseal.ErrWrongKey):
		return refuse(ipc.CodeWrongPass, "wrong passphrase")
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
		st := &ipc.Status{Version: Version, Initialized: s.v != nil, Locked: true, Broker: s.brokerA, PGBroker: s.pgA,
			LockFailures: secmem.LockFailures(), Dumpable: dumpable(), Warnings: s.warnings}
		if s.v != nil {
			st.Locked, st.Secrets = s.v.Locked(), s.v.Count()
		}
		return &ipc.Response{OK: true, Status: st}, okEntry(audit.GotMetadata)

	case ipc.OpInit:
		if s.v != nil {
			return refuse(ipc.CodeBadRequest, "a vault already exists")
		}
		if len(req.Passphrase) < MinPassphraseLen {
			return refuse(ipc.CodeBadRequest, fmt.Sprintf("the passphrase must have at least %d characters", MinPassphraseLen))
		}
		v, err := vault.Create(s.cfg.Paths.Vault, keyseal.NewPassphrase(req.Passphrase))
		if err != nil {
			return refuse(ipc.CodeError, err.Error())
		}
		s.v = v
		if err := s.rebuild(); err != nil {
			return refuse(ipc.CodeError, err.Error())
		}
		s.touch()
		return &ipc.Response{OK: true}, okEntry(audit.GotNothing)
	}

	if s.v == nil {
		if req.Op == ipc.OpNote {
			return s.note(req)
		}
		return refuse(ipc.CodeNotInitialized, "no vault yet: run 'claimtag init'")
	}

	switch req.Op {
	case ipc.OpUnlock:
		if err := s.v.Unlock(keyseal.NewPassphrase(req.Passphrase)); err != nil {
			return fromVaultErr(err)
		}
		if err := s.rebuild(); err != nil {
			s.lockNow()
			return fromVaultErr(err)
		}
		s.touch()
		return &ipc.Response{OK: true}, okEntry(audit.GotNothing)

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
		n := req.Limit
		if n <= 0 || n > 10000 {
			n = 50
		}
		entries, err := s.log.Tail(n)
		if err != nil {
			return refuse(ipc.CodeError, "the audit log could not be read")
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
			return fromVaultErr(err)
		}
		if err := s.rebuild(); err != nil {
			return fromVaultErr(err)
		}
		s.touch()
		return &ipc.Response{OK: true, Secret: &m}, okEntry(audit.GotMask, m.ID)

	case ipc.OpRemove:
		m, err := s.v.Remove(req.Name)
		if err != nil {
			return fromVaultErr(err)
		}
		if err := s.rebuild(); err != nil {
			return fromVaultErr(err)
		}
		s.touch()
		return &ipc.Response{OK: true, Secret: &m}, okEntry(audit.GotNothing, m.ID)

	case ipc.OpBind:
		if req.Binding != nil {
			if err := req.Binding.Validate(); err != nil {
				return refuse(ipc.CodeBadRequest, err.Error())
			}
		}
		m, err := s.v.SetBinding(req.Name, req.Binding)
		if err != nil {
			return fromVaultErr(err)
		}
		if err := s.rebuild(); err != nil {
			return fromVaultErr(err)
		}
		s.touch()
		return &ipc.Response{OK: true, Secret: &m}, okEntry(audit.GotMetadata, m.ID)

	case ipc.OpMaskText:
		m := s.m
		if req.Shape {
			m = s.mShape
		}
		if m == nil {
			return refuse(ipc.CodeLocked, "the vault is locked")
		}
		out, hits, ok := m.TryMask(req.Text)
		if !ok {
			return refuse(ipc.CodeLocked, "the vault is locked")
		}
		s.touch()
		return &ipc.Response{OK: true, Text: out, Hits: hits}, okEntry(audit.GotMasked, uniqueIDs(hits)...)

	case ipc.OpReveal:
		if s.v.Locked() {
			return refuse(ipc.CodeLocked, "the vault is locked")
		}
		// The passphrase is asked for again: an unlocked vault is not enough to see an original.
		if err := s.v.Check(keyseal.NewPassphrase(req.Passphrase)); err != nil {
			return fromVaultErr(err)
		}
		resp := &ipc.Response{OK: true}
		var id string
		err := s.v.WithValue(req.Name, func(m vault.Meta, value []byte) error {
			id = m.ID
			resp.Value = append([]byte(nil), value...) // wiped by handle after it is sent
			return nil
		})
		if err != nil {
			return fromVaultErr(err)
		}
		s.touch()
		return resp, okEntry(audit.GotOriginal, id)
	}
	return refuse(ipc.CodeBadRequest, "unknown operation")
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
	return &ipc.Response{OK: true}, audit.Entry{Op: "hook:" + short(req.Note.Op), Result: result,
		Reason: short(req.Note.Reason), Received: audit.GotNothing}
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
