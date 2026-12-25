package broker

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"sync"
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
// What it does not do: it does not examine queries or results once the login
// is done, and it does not pass on a request to cancel a query.

// PGConfig says where the PostgreSQL broker listens.
type PGConfig struct {
	Addr    string         // a loopback address; port 0 lets the system choose
	RootCAs *x509.CertPool // tests only; nil means the system's store
}

// PGBroker is the running PostgreSQL broker.
type PGBroker struct {
	srv   *daemon.Server
	ln    net.Listener
	tcp   *net.TCPAddr
	uid   int
	roots *x509.CertPool
	mu    sync.Mutex
	conns map[net.Conn]pgSession
}

// pgSession remembers which permission a running connection rests on.
type pgSession struct {
	secretID string
	binding  vault.Binding
}

const (
	pgProtocol3     = 3 << 16
	pgSSLRequest    = 80877103
	pgGSSRequest    = 80877104
	pgCancelRequest = 80877102
	pgMaxStartup    = 10000
	pgMaxAuthMsg    = 64 << 10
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
	b := &PGBroker{srv: srv, ln: ln, tcp: ln.Addr().(*net.TCPAddr), uid: srv.OwnerUID(), roots: cfg.RootCAs,
		conns: map[net.Conn]pgSession{}}
	srv.SetPGBrokerAddr(ln.Addr().String())
	srv.AddExtension(b)
	go b.accept()
	return b, nil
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

// busy keeps the vault from locking for idleness while a connection is in use.
type busy struct {
	w    io.Writer
	b    *PGBroker
	last time.Time
}

func (t *busy) Write(p []byte) (int, error) {
	if now := time.Now(); now.Sub(t.last) > 15*time.Second {
		t.last = now
		t.b.srv.Touch()
	}
	return t.w.Write(p)
}

func (b *PGBroker) accept() {
	for {
		c, err := b.ln.Accept()
		if err != nil {
			return
		}
		go b.handle(c)
	}
}

func (b *PGBroker) handle(client net.Conn) {
	defer client.Close()
	entry := audit.Entry{Op: "pg-broker", Received: audit.GotNothing}
	peer := identity.Peer{UID: -1, GID: -1}
	found := false
	if remote, ok := client.RemoteAddr().(*net.TCPAddr); ok {
		peer, found = identity.FromLoopbackTCP(remote, b.tcp)
	}
	entry.Caller = &peer

	client.SetDeadline(time.Now().Add(30 * time.Second))
	upstream, sess, ref := b.login(client, &entry, peer, found)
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

	client.SetDeadline(time.Time{})
	upstream.SetDeadline(time.Time{})
	b.track(client, sess)
	defer b.track(client, nil)
	if v := b.srv.Vault(); v == nil || v.Locked() {
		return // locked between the login and here
	}
	done := make(chan struct{}, 2)
	go func() { io.Copy(&busy{w: upstream, b: b}, client); upstream.Close(); done <- struct{}{} }()
	go func() { io.Copy(client, upstream); client.Close(); done <- struct{}{} }()
	<-done
	<-done
}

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
func (b *PGBroker) login(client net.Conn, entry *audit.Entry, peer identity.Peer, found bool) (net.Conn, *pgSession, *pgRefusal) {
	// 1. The startup message, after an optional request for encryption.
	var params map[string]string
	var version uint32
	for {
		code, body, err := readPGStartup(client)
		if err != nil {
			return nil, nil, &pgRefusal{silent: true}
		}
		if code == pgSSLRequest || code == pgGSSRequest {
			// The app and the broker are on one machine; the mask is not a secret.
			if _, err := client.Write([]byte{'N'}); err != nil {
				return nil, nil, &pgRefusal{silent: true}
			}
			continue
		}
		if code == pgCancelRequest {
			return nil, nil, &pgRefusal{silent: true}
		}
		if code>>16 != 3 {
			return nil, nil, pgRefused("only version 3 of the PostgreSQL protocol is supported")
		}
		version = code
		if params, err = parsePGParams(body); err != nil {
			return nil, nil, pgRefused("the startup message is malformed")
		}
		break
	}
	if !found {
		return nil, nil, pgRefused("the caller could not be identified")
	}
	if peer.UID != b.uid {
		return nil, nil, pgRefused("this vault belongs to another user")
	}
	user, database := params["user"], params["database"]
	if user == "" {
		return nil, nil, pgRefused("the startup message names no user")
	}
	if database == "" {
		database = user
	}
	if _, has := params["replication"]; has {
		return nil, nil, pgRefused("replication connections are not passed on")
	}

	// 2. The password the app holds must be a mask of this vault.
	if _, err := client.Write([]byte{'R', 0, 0, 0, 8, 0, 0, 0, 3}); err != nil { // AuthenticationCleartextPassword
		return nil, nil, &pgRefusal{silent: true}
	}
	typ, body, err := readPGMessage(client, pgMaxAuthMsg)
	if err != nil || typ != 'p' {
		return nil, nil, pgRefused("no password message followed the startup message")
	}
	token := string(bytes.TrimRight(body, "\x00"))

	v := b.srv.Vault()
	if v == nil || v.Locked() {
		return nil, nil, pgRefused("the vault is locked")
	}
	meta, known := v.ByMask(token)
	if !known {
		return nil, nil, pgRefused("the password is not a mask of this vault")
	}
	entry.SecretIDs = []string{meta.ID}
	bd := meta.Binding
	if bd == nil || bd.Scheme != vault.SchemePostgres {
		return nil, nil, pgRefused("that secret is not bound to a PostgreSQL server")
	}
	entry.Dest = &audit.Dest{Alias: bd.Alias, Host: bd.Host, Method: "CONNECT", PathPrefix: "/" + database}
	if bd.Database != "" && bd.Database != database {
		return nil, nil, pgRefused("the binding allows only the database " + bd.Database)
	}
	if bd.User != "" && bd.User != user {
		return nil, nil, pgRefused("the binding allows only the user " + bd.User)
	}

	// 3. The bound server, and nowhere else.
	upstream, ref := b.dial(bd)
	if ref != nil {
		return nil, nil, ref
	}
	ok := false
	defer func() {
		if !ok {
			upstream.Close()
		}
	}()
	upstream.SetDeadline(time.Now().Add(30 * time.Second))
	if err := writePGStartup(upstream, version, params); err != nil {
		return nil, nil, pgFailed("the server closed the connection")
	}

	// 4. Log in there with the original.
	encrypted := bd.TLS != "off"
	var scram scramClient
	for {
		typ, body, err := readPGMessage(upstream, pgMaxAuthMsg)
		if err != nil {
			return nil, nil, pgFailed("the server closed the connection during login")
		}
		switch typ {
		case 'E':
			// The server's own words (wrong password, no such database). They
			// hold no secret, and the app's driver knows how to show them.
			writePGMessage(client, 'E', body)
			return nil, nil, &pgRefusal{reason: "the server refused the login: " + pgErrorText(body), failed: true, sent: true}
		case 'N', 'v':
			writePGMessage(client, typ, body) // a notice, or the protocol version to fall back to
			continue
		case 'R':
		default:
			return nil, nil, pgFailed("the server sent an unexpected message during login")
		}
		if len(body) < 4 {
			return nil, nil, pgFailed("the server sent a malformed login message")
		}
		kind, rest := binary.BigEndian.Uint32(body), body[4:]
		var answer []byte
		var stepErr error
		switch kind {
		case 0: // AuthenticationOk
			if scram.nonce != "" && !scram.authorized {
				return nil, nil, pgFailed("the server skipped the proof that it knows the password")
			}
			if _, err := client.Write([]byte{'R', 0, 0, 0, 8, 0, 0, 0, 0}); err != nil {
				return nil, nil, &pgRefusal{silent: true}
			}
			ok = true
			return upstream, &pgSession{secretID: meta.ID, binding: *bd}, nil
		case 3: // cleartext
			if !encrypted {
				return nil, nil, pgFailed("the server asked for the password in clear over a connection without TLS")
			}
			stepErr = v.WithValue(meta.Name, func(_ vault.Meta, value []byte) error {
				answer = append(append(make([]byte, 0, len(value)+1), value...), 0)
				return nil
			})
		case 5: // MD5
			if len(rest) != 4 {
				return nil, nil, pgFailed("the server sent a malformed login message")
			}
			stepErr = v.WithValue(meta.Name, func(_ vault.Meta, value []byte) error {
				answer = append(md5Password(value, user, rest), 0)
				return nil
			})
		case 10: // SASL: the list of mechanisms
			if !bytes.Contains(append([]byte{0}, rest...), []byte("\x00SCRAM-SHA-256\x00")) {
				return nil, nil, pgFailed("the server offers no login method the broker knows")
			}
			nonce := make([]byte, 18)
			if _, err := rand.Read(nonce); err != nil {
				return nil, nil, pgFailed("no random numbers")
			}
			first := scram.first("", base64.StdEncoding.EncodeToString(nonce))
			answer = append([]byte("SCRAM-SHA-256\x00"), binary.BigEndian.AppendUint32(nil, uint32(len(first)))...)
			answer = append(answer, first...)
		case 11: // SASL continue
			if scram.nonce == "" {
				return nil, nil, pgFailed("the server sent a malformed login message")
			}
			stepErr = v.WithValue(meta.Name, func(_ vault.Meta, value []byte) error {
				var err error
				answer, err = scram.final(string(rest), value)
				return err
			})
		case 12: // SASL final
			if err := scram.verify(string(rest)); err != nil {
				return nil, nil, pgFailed(err.Error())
			}
			continue
		default:
			return nil, nil, pgFailed("the server asked for a login method the broker does not know")
		}
		if errors.Is(stepErr, vault.ErrLocked) {
			return nil, nil, pgRefused("the vault is locked")
		}
		if stepErr != nil {
			return nil, nil, pgFailed(stepErr.Error())
		}
		err = writePGMessage(upstream, 'p', answer)
		for i := range answer {
			answer[i] = 0
		}
		if err != nil {
			return nil, nil, pgFailed("the server closed the connection during login")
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
	dialer := &net.Dialer{Timeout: 15 * time.Second, ControlContext: privateGuard(allowPrivate)}
	conn, err := dialer.Dial("tcp", bd.Host)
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
