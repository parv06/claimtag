package broker

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/daemon"
	"claimtag/internal/identity"
	"claimtag/internal/vault"
)

// The PostgreSQL broker.
//
// An app connects to 127.0.0.1:<port> as it would to its database, and gives
// the mask as its password. The broker finds the secret behind the mask,
// checks the binding the owner approved, connects to the bound server itself
// (over TLS with normal certificate checks), logs in there with the original,
// and then passes bytes both ways. The app never holds the password.
//
// After the login the broker passes messages on as they are, with one
// exception: a statement that sets a role's password in so many words is not
// passed on, because it would hand the app a password that works. That check
// is a guard against accidents and not a boundary; see docs/BROKER.md.

// PGConfig says where the PostgreSQL broker listens.
type PGConfig struct {
	Addr     string         // a loopback address; port 0 lets the system choose
	RootCAs  *x509.CertPool // tests only; nil means the system's store
	MaxConns int            // connections held open at one time; zero means the usual number
}

// PGBroker is the running PostgreSQL broker.
type PGBroker struct {
	srv   *daemon.Server
	ln    net.Listener
	tcp   *net.TCPAddr
	uid   int
	roots *x509.CertPool
	// local is the certificate the broker shows to apps that insist on an
	// encrypted connection. It is made at start, signed by nobody, and
	// protects nothing that needs protecting: the hop is inside this machine
	// and carries a mask. It exists so that a connection string that says
	// sslmode=require keeps working.
	local  *tls.Config
	mu     sync.Mutex
	conns  map[net.Conn]pgSession
	slots  chan struct{} // one token for every open connection
	looks  chan struct{} // one token for every lookup of a caller under way
	lookup func(remote, local *net.TCPAddr) (identity.Peer, bool)
}

// pgSession remembers which permission a running connection rests on.
type pgSession struct {
	secretID string
	binding  vault.Binding
	// cancelKey is what the server gave this connection for cancelling a
	// query: its process id and a key, as sent in BackendKeyData.
	cancelKey string
}

const (
	pgProtocol3     = 3 << 16
	pgSSLRequest    = 80877103
	pgGSSRequest    = 80877104
	pgCancelRequest = 80877102
	pgMaxStartup    = 10000
	pgMaxAuthMsg    = 64 << 10
	pgMaxCancelKey  = 4 + 256  // process id, then a key of up to 256 bytes (protocol 3.2)
	pgScanLimit     = 64 << 10 // how much of a statement is looked at
)

// StartPG opens the listener and serves in the background.
func StartPG(srv *daemon.Server, cfg PGConfig) (*PGBroker, error) {
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("postgres broker address: %w", err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() || ip.To4() == nil {
		return nil, errors.New("the postgres broker listens only on an IPv4 loopback address such as 127.0.0.1")
	}
	ln, err := net.Listen("tcp4", cfg.Addr)
	if err != nil {
		return nil, err
	}
	local, err := localCertificate()
	if err != nil {
		ln.Close()
		return nil, fmt.Errorf("postgres broker certificate: %w", err)
	}
	if cfg.MaxConns <= 0 {
		cfg.MaxConns = maxConns
	}
	b := &PGBroker{srv: srv, ln: ln, tcp: ln.Addr().(*net.TCPAddr), uid: srv.OwnerUID(), roots: cfg.RootCAs,
		local: local, conns: map[net.Conn]pgSession{}, slots: make(chan struct{}, cfg.MaxConns),
		looks: make(chan struct{}, lookups), lookup: lookupCaller}
	srv.SetPGBrokerAddr(ln.Addr().String())
	srv.AddExtension(b)
	go b.accept()
	return b, nil
}

// localCertificate makes a throwaway certificate for 127.0.0.1 and localhost.
func localCertificate() (*tls.Config, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "claimtag local broker"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(2, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}, nil
}

// Addr returns the address the broker listens on, as host:port.
func (b *PGBroker) Addr() string { return b.ln.Addr().String() }

// Close stops the broker and every connection that runs through it.
func (b *PGBroker) Close() {
	b.ln.Close()
	b.dropAll()
}

// VaultChanged closes the running connections whose permission is gone: all
// of them when the vault locks, and otherwise those whose secret was removed
// or bound differently. The service calls this while it holds its own lock,
// so the check runs on its own.
func (b *PGBroker) VaultChanged() { go b.recheck() }

func (b *PGBroker) recheck() {
	v := b.srv.Vault()
	if v == nil || v.Locked() {
		b.dropAll()
		return
	}
	now := map[string]*vault.Binding{}
	for _, m := range v.List() {
		now[m.ID] = m.Binding
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for c, sess := range b.conns {
		if bd := now[sess.secretID]; bd == nil || !reflect.DeepEqual(*bd, sess.binding) {
			c.Close()
		}
	}
}

func (b *PGBroker) dropAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for c := range b.conns {
		c.Close()
	}
}

func (b *PGBroker) track(c net.Conn, sess *pgSession) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if sess != nil {
		b.conns[c] = *sess
	} else {
		delete(b.conns, c)
	}
}

func (b *PGBroker) setCancelKey(c net.Conn, key []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if sess, ok := b.conns[c]; ok {
		sess.cancelKey = string(key)
		b.conns[c] = sess
	}
}

// cancelQuery passes a request to cancel a running query on to the server of
// the connection it names. The key in the request is the proof that the
// caller owns that connection; a request with an unknown key goes nowhere.
func (b *PGBroker) cancelQuery(key []byte, peer identity.Peer, found bool) {
	if !found || peer.UID != b.uid || len(key) < 8 || len(key) > pgMaxCancelKey {
		return
	}
	var bd *vault.Binding
	b.mu.Lock()
	for _, sess := range b.conns {
		if sess.cancelKey != "" && subtle.ConstantTimeCompare([]byte(sess.cancelKey), key) == 1 {
			copied := sess.binding
			bd = &copied
			break
		}
	}
	b.mu.Unlock()
	if bd == nil {
		return
	}
	upstream, ref := b.dial(bd)
	if ref != nil {
		return
	}
	defer upstream.Close()
	upstream.SetDeadline(time.Now().Add(10 * time.Second))
	msg := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, uint32(8+len(key))), pgCancelRequest)
	if _, err := upstream.Write(append(msg, key...)); err == nil {
		io.Copy(io.Discard, upstream) // the server answers by closing
	}
}

// A statement that gives a role a password, as plain SQL: ALTER or CREATE,
// then ROLE, USER or GROUP, then PASSWORD before the statement ends. Comments
// between the words are allowed for. "USER MAPPING" is something else.
var pgRolePassword = regexp.MustCompile(`(?is)\b(?:alter|create)\b(?:\s|/\*.*?\*/|--[^\n]*\n)+(?:role|user|group)\b(?:\s|/\*.*?\*/|--[^\n]*\n)+(\S+)[^;]*\bpassword\b`)

func pgSetsRolePassword(statement []byte) bool {
	for _, m := range pgRolePassword.FindAllSubmatch(statement, -1) {
		if !strings.EqualFold(string(m[1]), "mapping") {
			return true
		}
	}
	return false
}

// clientToServer passes the app's messages on. It reports true when it
// stopped because of a statement it would not pass on.
func (b *PGBroker) clientToServer(client io.Reader, upstream io.Writer) bool {
	r := bufio.NewReaderSize(client, 32<<10)
	w := bufio.NewWriterSize(upstream, 32<<10)
	var head [5]byte
	var buf []byte
	var last time.Time
	for {
		if _, err := io.ReadFull(r, head[:]); err != nil {
			return false
		}
		n := binary.BigEndian.Uint32(head[1:])
		if n < 4 {
			return false
		}
		rest := int64(n - 4)
		if now := time.Now(); now.Sub(last) > 15*time.Second {
			// A connection in use keeps the vault from locking for idleness.
			last = now
			b.srv.Touch()
		}
		var first []byte
		if head[0] == 'Q' || head[0] == 'P' { // a statement, simple or prepared
			take := min(rest, pgScanLimit)
			if int64(cap(buf)) < take {
				buf = make([]byte, take)
			}
			first = buf[:take]
			if _, err := io.ReadFull(r, first); err != nil {
				return false
			}
			rest -= take
			if pgSetsRolePassword(first) {
				return true
			}
		}
		if _, err := w.Write(head[:]); err != nil {
			return false
		}
		if _, err := w.Write(first); err != nil {
			return false
		}
		if rest > 0 {
			if _, err := io.CopyN(w, r, rest); err != nil {
				return false
			}
		}
		// Messages that arrived together leave together.
		if r.Buffered() == 0 {
			if err := w.Flush(); err != nil {
				return false
			}
		}
	}
}

// serverToClient passes the server's messages on. Up to the first
// ReadyForQuery it reads them one by one, to learn the key for cancelling a
// query; after that it copies bytes.
func (b *PGBroker) serverToClient(client net.Conn, upstream io.Reader) {
	r := bufio.NewReaderSize(upstream, 32<<10)
	w := bufio.NewWriterSize(client, 32<<10)
	var head [5]byte
	for {
		if _, err := io.ReadFull(r, head[:]); err != nil {
			w.Flush()
			return
		}
		n := binary.BigEndian.Uint32(head[1:])
		if n < 4 {
			w.Flush()
			return
		}
		rest := int64(n - 4)
		w.Write(head[:])
		if head[0] == 'K' && rest >= 8 && rest <= pgMaxCancelKey {
			key := make([]byte, rest)
			if _, err := io.ReadFull(r, key); err != nil {
				return
			}
			b.setCancelKey(client, key)
			w.Write(key)
			continue
		}
		if _, err := io.CopyN(w, r, rest); err != nil {
			w.Flush()
			return
		}
		if head[0] == 'Z' {
			break
		}
	}
	if w.Flush() != nil {
		return
	}
	io.Copy(client, r)
}

func (b *PGBroker) accept() {
	acceptLoop(b.ln, func(c net.Conn) {
		select {
		case b.slots <- struct{}{}:
			go func() {
				defer func() { <-b.slots }()
				b.handle(c)
			}()
		default:
			c.SetWriteDeadline(time.Now().Add(2 * time.Second))
			writePGError(c, "too many connections are open")
			c.Close()
		}
	})
}

// stillAllowed reports whether the permission a connection rests on is
// still there: the vault is open, and the secret is bound as it was.
func (b *PGBroker) stillAllowed(sess *pgSession) bool {
	v := b.srv.Vault()
	if v == nil || v.Locked() {
		return false
	}
	for _, m := range v.List() {
		if m.ID == sess.secretID {
			return m.Binding != nil && reflect.DeepEqual(*m.Binding, sess.binding)
		}
	}
	return false
}

func (b *PGBroker) handle(raw net.Conn) {
	defer raw.Close()
	client := raw
	entry := audit.Entry{Op: "pg-broker", Received: audit.GotNothing}
	peer := identity.Peer{UID: -1, GID: -1}
	found := false
	b.looks <- struct{}{}
	if remote, ok := client.RemoteAddr().(*net.TCPAddr); ok {
		peer, found = b.lookup(remote, b.tcp)
	}
	<-b.looks
	entry.Caller = &peer
	if !found || peer.UID != b.uid {
		// Not the owner: answered and closed before a byte of it is read.
		raw.SetWriteDeadline(time.Now().Add(2 * time.Second))
		writePGError(raw, b.srv.TurnedAway("pg-broker", &peer, found))
		return
	}

	raw.SetDeadline(time.Now().Add(30 * time.Second))
	client, upstream, sess, ref := b.login(raw, &entry, peer, found)
	if ref != nil {
		if ref.silent {
			return // a probe that asked for nothing; not worth a log line
		}
		entry.Result = audit.Refused
		if ref.failed {
			entry.Result = audit.Failed
		}
		entry.Reason = ref.reason
		b.srv.Audit().Write(entry)
		if !ref.sent {
			writePGError(client, ref.reason)
		}
		return
	}
	defer upstream.Close()
	entry.Result = audit.OK
	entry.Received = audit.GotUpstream
	b.srv.Audit().Write(entry)
	b.srv.Touch()

	// The connection is on the list since the end of the login, and was
	// compared with the vault after it got there: see login.
	defer b.track(client, nil)
	_ = sess
	client.SetDeadline(time.Time{})
	upstream.SetDeadline(time.Time{})
	// Two directions, each in its own goroutine. Whichever ends first closes
	// both connections, so the other ends too.
	var blocked atomic.Bool
	serverDone := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		if b.clientToServer(client, upstream) {
			const reason = "a statement that sets a role's password is not passed on"
			b.srv.Audit().Write(audit.Entry{Op: "pg-broker", Result: audit.Refused, Reason: reason, Received: audit.GotNothing,
				Caller: entry.Caller, SecretIDs: entry.SecretIDs, Dest: entry.Dest})
			// Stop the server's side first, and wait until nothing more of
			// it is on its way to the app: the refusal must not land in the
			// middle of another message.
			blocked.Store(true)
			upstream.Close()
			client.SetWriteDeadline(time.Now().Add(5 * time.Second))
			<-serverDone
			client.SetWriteDeadline(time.Now().Add(5 * time.Second))
			writePGError(client, reason+"; run it on a direct connection if you mean it")
		}
		upstream.Close()
		client.Close()
	}()
	b.serverToClient(client, upstream)
	close(serverDone)
	upstream.Close()
	if !blocked.Load() {
		client.Close()
	}
	<-done
}

// errSecretChanged: the name now belongs to another secret than the one whose
// binding was checked.
var errSecretChanged = errors.New("the secret changed")

type pgRefusal struct {
	reason string
	failed bool // the server or the network failed; nobody was refused
	sent   bool // the client already got the server's own error
	silent bool
}

func pgRefused(reason string) *pgRefusal { return &pgRefusal{reason: reason} }
func pgFailed(reason string) *pgRefusal  { return &pgRefusal{reason: reason, failed: true} }

// login runs both handshakes. On success the returned connection is logged in
// and the client has been told so.
//
// The first result is the connection to talk to the app on: the one given,
// or the encrypted one that replaced it.
func (b *PGBroker) login(client net.Conn, entry *audit.Entry, peer identity.Peer, found bool) (net.Conn, net.Conn, *pgSession, *pgRefusal) {
	// 1. The startup message, after an optional request for encryption.
	var params map[string]string
	var version uint32
	encryptedLocal := false
	for {
		code, body, err := readPGStartup(client)
		if err != nil {
			return client, nil, nil, &pgRefusal{silent: true}
		}
		if code == pgSSLRequest && !encryptedLocal {
			// Nothing on this hop needs hiding: both ends are on this
			// machine and the password is a mask. Encryption is offered
			// because many connection strings demand it.
			if _, err := client.Write([]byte{'S'}); err != nil {
				return client, nil, nil, &pgRefusal{silent: true}
			}
			tc := tls.Server(client, b.local)
			if err := tc.Handshake(); err != nil {
				return client, nil, nil, &pgRefusal{silent: true}
			}
			client, encryptedLocal = tc, true
			continue
		}
		if code == pgSSLRequest || code == pgGSSRequest {
			if _, err := client.Write([]byte{'N'}); err != nil {
				return client, nil, nil, &pgRefusal{silent: true}
			}
			continue
		}
		if code == pgCancelRequest {
			b.cancelQuery(body, peer, found)
			return client, nil, nil, &pgRefusal{silent: true}
		}
		if code>>16 != 3 {
			return client, nil, nil, pgRefused("only version 3 of the PostgreSQL protocol is supported")
		}
		version = code
		if params, err = parsePGParams(body); err != nil {
			return client, nil, nil, pgRefused("the startup message is malformed")
		}
		break
	}
	if !found {
		return client, nil, nil, pgRefused("the caller could not be identified")
	}
	if peer.UID != b.uid {
		return client, nil, nil, pgRefused("this vault belongs to another user")
	}
	user, database := params["user"], params["database"]
	if user == "" {
		return client, nil, nil, pgRefused("the startup message names no user")
	}
	if database == "" {
		database = user
	}
	if _, has := params["replication"]; has {
		return client, nil, nil, pgRefused("replication connections are not passed on")
	}

	// 2. The password the app holds must be a mask of this vault.
	if _, err := client.Write([]byte{'R', 0, 0, 0, 8, 0, 0, 0, 3}); err != nil { // AuthenticationCleartextPassword
		return client, nil, nil, &pgRefusal{silent: true}
	}
	typ, body, err := readPGMessage(client, pgMaxAuthMsg)
	if err != nil || typ != 'p' {
		return client, nil, nil, pgRefused("no password message followed the startup message")
	}
	token := string(bytes.TrimRight(body, "\x00"))

	v := b.srv.Vault()
	if v == nil || v.Locked() {
		return client, nil, nil, pgRefused("the vault is locked")
	}
	meta, known := v.ByMask(token)
	if !known {
		return client, nil, nil, pgRefused("the password is not a mask of this vault")
	}
	entry.SecretIDs = []string{meta.ID}
	bd := meta.Binding
	if bd == nil || bd.Scheme != vault.SchemePostgres {
		return client, nil, nil, pgRefused("that secret is not bound to a PostgreSQL server")
	}
	entry.Dest = &audit.Dest{Alias: bd.Alias, Host: bd.Host, Method: "CONNECT", PathPrefix: "/" + database}
	if bd.Database != "" && bd.Database != database {
		return client, nil, nil, pgRefused("the binding allows only the database " + bd.Database)
	}
	if bd.User != "" && bd.User != user {
		return client, nil, nil, pgRefused("the binding allows only the user " + bd.User)
	}

	// 3. The bound server, and nowhere else.
	upstream, ref := b.dial(bd)
	if ref != nil {
		return client, nil, nil, ref
	}
	ok := false
	defer func() {
		if !ok {
			upstream.Close()
		}
	}()
	upstream.SetDeadline(time.Now().Add(30 * time.Second))
	if err := writePGStartup(upstream, version, params); err != nil {
		return client, nil, nil, pgFailed("the server closed the connection")
	}

	// 4. Log in there with the original. It is used once, and only while
	// the secret is still the one the mask named and still bound as it was.
	encrypted := bd.TLS != "off"
	var scram scramClient
	answered := false // the original, or something made from it, went to the server
	const twice = "the server asked for the password a second time"
	use := func(fn func(value []byte) error) error {
		answered = true
		return v.WithValue(meta.Name, func(now vault.Meta, value []byte) error {
			if now.ID != meta.ID || now.Binding == nil || !reflect.DeepEqual(*now.Binding, *bd) {
				return errSecretChanged
			}
			return fn(value)
		})
	}
	for {
		typ, body, err := readPGMessage(upstream, pgMaxAuthMsg)
		if err != nil {
			return client, nil, nil, pgFailed("the server closed the connection during login")
		}
		switch typ {
		case 'E':
			// The server's own words (wrong password, no such database). They
			// hold no secret, and the app's driver knows how to show them.
			writePGMessage(client, 'E', body)
			return client, nil, nil, &pgRefusal{reason: "the server refused the login: " + pgErrorText(body), failed: true, sent: true}
		case 'N', 'v':
			writePGMessage(client, typ, body) // a notice, or the protocol version to fall back to
			continue
		case 'R':
		default:
			return client, nil, nil, pgFailed("the server sent an unexpected message during login")
		}
		if len(body) < 4 {
			return client, nil, nil, pgFailed("the server sent a malformed login message")
		}
		kind, rest := binary.BigEndian.Uint32(body), body[4:]
		var answer []byte
		var stepErr error
		switch kind {
		case 0: // AuthenticationOk
			if scram.stage != scramIdle && scram.stage != scramVerified {
				return client, nil, nil, pgFailed("the server skipped the proof that it knows the password")
			}
			// From here on the connection is on the list that is gone
			// through when the vault changes. A change that came during
			// the login, before the list knew of this connection, is
			// found by comparing once more now.
			sess := &pgSession{secretID: meta.ID, binding: *bd}
			b.track(client, sess)
			if !b.stillAllowed(sess) {
				b.track(client, nil)
				return client, nil, nil, pgRefused("the vault was locked, or the secret or its binding changed, while the login was under way")
			}
			if _, err := client.Write([]byte{'R', 0, 0, 0, 8, 0, 0, 0, 0}); err != nil {
				b.track(client, nil)
				return client, nil, nil, &pgRefusal{silent: true}
			}
			ok = true
			return client, upstream, sess, nil
		case 3: // cleartext
			if answered || scram.stage != scramIdle {
				return client, nil, nil, pgFailed(twice)
			}
			if !encrypted {
				return client, nil, nil, pgFailed("the server asked for the password in clear over a connection without TLS")
			}
			stepErr = use(func(value []byte) error {
				answer = append(append(make([]byte, 0, len(value)+1), value...), 0)
				return nil
			})
		case 5: // MD5
			if answered || scram.stage != scramIdle {
				return client, nil, nil, pgFailed(twice)
			}
			if len(rest) != 4 {
				return client, nil, nil, pgFailed("the server sent a malformed login message")
			}
			if !encrypted {
				// Whoever answers on the port chose the salt: the hash
				// is theirs to guess the password from, or to log in with
				// at the real server.
				return client, nil, nil, pgFailed("the server asked for the password as an MD5 hash over a connection without TLS; the broker answers only SCRAM there. Set password_encryption to scram-sha-256 on the server, or use TLS")
			}
			stepErr = use(func(value []byte) error {
				answer = append(md5Password(value, user, rest), 0)
				return nil
			})
		case 10: // SASL: the list of mechanisms
			if answered || scram.stage != scramIdle {
				return client, nil, nil, pgFailed(twice)
			}
			if !bytes.Contains(append([]byte{0}, rest...), []byte("\x00SCRAM-SHA-256\x00")) {
				return client, nil, nil, pgFailed("the server offers no login method the broker knows")
			}
			nonce := make([]byte, 18)
			if _, err := rand.Read(nonce); err != nil {
				return client, nil, nil, pgFailed("no random numbers")
			}
			first := scram.first("", base64.StdEncoding.EncodeToString(nonce))
			answer = append([]byte("SCRAM-SHA-256\x00"), binary.BigEndian.AppendUint32(nil, uint32(len(first)))...)
			answer = append(answer, first...)
		case 11: // SASL continue
			if scram.stage != scramFirst {
				return client, nil, nil, pgFailed(errScramOrder.Error())
			}
			stepErr = use(func(value []byte) error {
				var err error
				answer, err = scram.final(string(rest), value)
				return err
			})
		case 12: // SASL final
			if err := scram.verify(string(rest)); err != nil {
				return client, nil, nil, pgFailed(err.Error())
			}
			continue
		default:
			return client, nil, nil, pgFailed("the server asked for a login method the broker does not know")
		}
		if errors.Is(stepErr, vault.ErrLocked) {
			return client, nil, nil, pgRefused("the vault is locked")
		}
		if errors.Is(stepErr, errSecretChanged) || errors.Is(stepErr, vault.ErrNotFound) {
			return client, nil, nil, pgRefused("the secret changed while the login was under way")
		}
		if stepErr != nil {
			return client, nil, nil, pgFailed(stepErr.Error())
		}
		err = writePGMessage(upstream, 'p', answer)
		for i := range answer {
			answer[i] = 0
		}
		if err != nil {
			return client, nil, nil, pgFailed("the server closed the connection during login")
		}
	}
}

// dial connects to the bound server and, unless the binding says otherwise,
// upgrades to TLS with the usual certificate checks before anything is sent.
func (b *PGBroker) dial(bd *vault.Binding) (net.Conn, *pgRefusal) {
	host, _, err := net.SplitHostPort(bd.Host)
	if err != nil {
		return nil, pgRefused("the binding's host is malformed")
	}
	allowPrivate := bd.AllowPrivate || bd.TLS == "off" || literalPrivate(bd.Host)
	conn, err := upstreamDialer(allowPrivate, b.srv.AgentListenersAllowed())(context.Background(), "tcp", bd.Host)
	if err != nil {
		return nil, pgFailed(upstreamError(err))
	}
	if bd.TLS == "off" {
		return conn, nil
	}
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	req := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 8), pgSSLRequest)
	answer := make([]byte, 1)
	if _, err := conn.Write(req); err == nil {
		_, err = io.ReadFull(conn, answer)
	}
	if err != nil {
		conn.Close()
		return nil, pgFailed("the server closed the connection")
	}
	if answer[0] != 'S' {
		conn.Close()
		return nil, pgFailed("the server does not offer TLS, and the binding requires it")
	}
	tc := tls.Client(conn, &tls.Config{ServerName: host, RootCAs: b.roots, MinVersion: tls.VersionTLS12})
	if err := tc.Handshake(); err != nil {
		conn.Close()
		return nil, pgFailed(upstreamError(err))
	}
	return tc, nil
}

func readPGStartup(r io.Reader) (uint32, []byte, error) {
	var head [8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[:4])
	if n < 8 || n > pgMaxStartup {
		return 0, nil, errors.New("bad startup length")
	}
	body := make([]byte, n-8)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return binary.BigEndian.Uint32(head[4:]), body, nil
}

func parsePGParams(body []byte) (map[string]string, error) {
	parts := bytes.Split(body, []byte{0})
	// name\0value\0 ... \0 : an even number of fields, then two empty ones.
	if len(parts) < 2 || len(parts)%2 != 0 || len(parts[len(parts)-1]) != 0 || len(parts[len(parts)-2]) != 0 {
		return nil, errors.New("malformed")
	}
	out := map[string]string{}
	for i := 0; i+1 < len(parts)-2; i += 2 {
		if len(parts[i]) == 0 {
			return nil, errors.New("malformed")
		}
		out[string(parts[i])] = string(parts[i+1])
	}
	return out, nil
}

func writePGStartup(w io.Writer, version uint32, params map[string]string) error {
	body := binary.BigEndian.AppendUint32(nil, version)
	// user first, as every client sends it; the order of the rest does not matter.
	body = append(append(append(body, "user\x00"...), params["user"]...), 0)
	for k, v := range params {
		if k != "user" {
			body = append(append(append(append(body, k...), 0), v...), 0)
		}
	}
	body = append(body, 0)
	_, err := w.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(body)+4)), body...))
	return err
}

func readPGMessage(r io.Reader, max uint32) (byte, []byte, error) {
	var head [5]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[1:])
	if n < 4 || n-4 > max {
		return 0, nil, errors.New("bad message length")
	}
	body := make([]byte, n-4)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return head[0], body, nil
}

func writePGMessage(w io.Writer, typ byte, body []byte) error {
	msg := append(binary.BigEndian.AppendUint32([]byte{typ}, uint32(len(body)+4)), body...)
	_, err := w.Write(msg)
	for i := range msg {
		msg[i] = 0
	}
	return err
}

// writePGError tells the app's driver why the broker refused, in the form
// every driver shows to its user.
func writePGError(w io.Writer, reason string) {
	var body []byte
	for _, f := range []string{"SFATAL", "VFATAL", "C28000", "Mclaimtag broker: " + reason} {
		body = append(append(body, f...), 0)
	}
	writePGMessage(w, 'E', append(body, 0))
}

// pgErrorText returns the message field of a server's error.
func pgErrorText(body []byte) string {
	for _, f := range bytes.Split(body, []byte{0}) {
		if len(f) > 1 && f[0] == 'M' {
			return string(f[1:])
		}
	}
	return "no reason given"
}
