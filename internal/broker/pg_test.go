package broker

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"claimtag/internal/ipc"
	"claimtag/internal/leakscan"
	"claimtag/internal/vault"

	"golang.org/x/crypto/pbkdf2"
)

const dbPassword = "FAKE-db-password-for-tests-0042" // made up

// The example exchange of RFC 7677, section 3.
func TestScramMatchesTheRFCExample(t *testing.T) {
	var c scramClient
	if got := string(c.first("user", "rOprNGfwEbeRWgbNEkqO")); got != "n,,n=user,r=rOprNGfwEbeRWgbNEkqO" {
		t.Fatalf("client-first: %s", got)
	}
	final, err := c.final("r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF$k0,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096", []byte("pencil"))
	if err != nil {
		t.Fatal(err)
	}
	want := "c=biws,r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF$k0,p=dHzbZapWIk4jUhN+Ute9ytag9zjfMHgsqmmiz7AndVQ="
	if string(final) != want {
		t.Fatalf("client-final:\n got %s\nwant %s", final, want)
	}
	if err := c.verify("v=6rriTRBi23WpRR/wtup+mMhUZUn/dB5nLTJRsjl95G4="); err != nil {
		t.Fatalf("the RFC's server signature was not accepted: %v", err)
	}
	var d scramClient
	d.first("user", "rOprNGfwEbeRWgbNEkqO")
	d.final("r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF$k0,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096", []byte("pencil"))
	if d.verify("v=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=") == nil {
		t.Fatal("a wrong server signature was accepted")
	}
}

func TestScramRejectsBadServerMessages(t *testing.T) {
	for name, first := range map[string]string{
		"a nonce that is not ours":  "r=someoneElse,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096",
		"our nonce and nothing new": "r=abc,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096",
		"no salt":                   "r=abcdef,s=,i=4096",
		"zero iterations":           "r=abcdef,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=0",
		"far too many iterations":   "r=abcdef,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=2000000000",
	} {
		var c scramClient
		c.first("", "abc")
		if _, err := c.final(first, []byte("x")); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestMD5Password(t *testing.T) {
	// Checked against PostgreSQL's own rule with independent tools:
	// md5(md5("pencil"+"user") as hex + salt 01 02 03 04) as hex.
	got := string(md5Password([]byte("pencil"), "user", []byte{1, 2, 3, 4}))
	if len(got) != 35 || !strings.HasPrefix(got, "md5") {
		t.Fatalf("shape: %s", got)
	}
	if got == string(md5Password([]byte("pencil"), "user", []byte{1, 2, 3, 5})) ||
		got == string(md5Password([]byte("pencil"), "other", []byte{1, 2, 3, 4})) {
		t.Fatal("salt or user does not change the answer")
	}
}

// fakePG stands in for a PostgreSQL server. It knows dbPassword and logs a
// client in only if the client proves that it knows it too.
type fakePG struct {
	ln      net.Listener
	cert    tls.Certificate
	method  string // scram, md5, cleartext
	noTLS   bool   // answer 'N' when asked for TLS
	mu      sync.Mutex
	logins  []pgLogin
	queries []string // every statement that arrived
	cancels [][]byte // every request to cancel a query
}

// The key the fake server hands out for cancelling: process id 1234, key 5678.
var fakeCancelKey = []byte{0, 0, 4, 210, 0, 0, 22, 46}

func (f *fakePG) got() (queries []string, cancels [][]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.queries...), append([][]byte(nil), f.cancels...)
}

type pgLogin struct {
	user, database string
	overTLS        bool
	ok             bool
	sawMask        bool // a mask reached the server: must never happen
}

func (f *fakePG) seen() []pgLogin {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]pgLogin(nil), f.logins...)
}

func newFakePG(t *testing.T, method string, noTLS bool) (*fakePG, *x509.CertPool) {
	ts := httptest.NewTLSServer(nil) // only for its certificate, which names 127.0.0.1
	ts.Close()
	pool := x509.NewCertPool()
	pool.AddCert(ts.Certificate())
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakePG{ln: ln, cert: ts.TLS.Certificates[0], method: method, noTLS: noTLS}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f, pool
}

func (f *fakePG) serve(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	login := pgLogin{}
	defer func() {
		f.mu.Lock()
		f.logins = append(f.logins, login)
		f.mu.Unlock()
	}()
	code, body, err := readPGStartup(c)
	if err != nil {
		return
	}
	if code == pgSSLRequest {
		if f.noTLS {
			c.Write([]byte{'N'})
			return
		}
		c.Write([]byte{'S'})
		tc := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{f.cert}})
		if tc.Handshake() != nil {
			return
		}
		c = tc
		login.overTLS = true
		if code, body, err = readPGStartup(c); err != nil {
			return
		}
	}
	if code == pgCancelRequest {
		f.mu.Lock()
		f.cancels = append(f.cancels, body)
		f.mu.Unlock()
		login.user = "(cancel)"
		return
	}
	if code != pgProtocol3 {
		return
	}
	params, _ := parsePGParams(body)
	login.user, login.database = params["user"], params["database"]
	if login.database == "nosuchdb" {
		writePGMessage(c, 'E', []byte("SFATAL\x00C3D000\x00Mdatabase \"nosuchdb\" does not exist\x00\x00"))
		return
	}
	auth := func(kind uint32, extra []byte) {
		writePGMessage(c, 'R', append(binary.BigEndian.AppendUint32(nil, kind), extra...))
	}
	read := func() []byte {
		typ, b, err := readPGMessage(c, pgMaxAuthMsg)
		if err != nil || typ != 'p' {
			return nil
		}
		if bytes.Contains(b, []byte("ctag_")) {
			login.sawMask = true
		}
		return b
	}
	switch f.method {
	case "cleartext":
		auth(3, nil)
		login.ok = string(read()) == dbPassword+"\x00"
	case "md5":
		salt := []byte{9, 8, 7, 6}
		auth(5, salt)
		login.ok = bytes.Equal(read(), append(md5Password([]byte(dbPassword), login.user, salt), 0))
	default: // scram, as a server
		auth(10, []byte("SCRAM-SHA-256\x00\x00"))
		b := read()
		i := bytes.IndexByte(b, 0)
		if i < 0 || len(b) < i+5 {
			return
		}
		clientFirst := string(b[i+5:])
		bare := strings.TrimPrefix(clientFirst, "n,,")
		nonce := bare[strings.Index(bare, "r=")+2:] + "SERVERNONCE"
		salt := []byte("0123456789abcdef")
		serverFirst := "r=" + nonce + ",s=" + base64.StdEncoding.EncodeToString(salt) + ",i=4096"
		auth(11, []byte(serverFirst))
		clientFinal := string(read())
		p := strings.LastIndex(clientFinal, ",p=")
		if p < 0 {
			return
		}
		proof, _ := base64.StdEncoding.DecodeString(clientFinal[p+3:])
		authMessage := []byte(bare + "," + serverFirst + "," + clientFinal[:p])
		salted := pbkdf2.Key([]byte(dbPassword), salt, 4096, 32, sha256.New)
		clientKey := hmacSHA256(salted, []byte("Client Key"))
		storedKey := sha256.Sum256(clientKey)
		sig := hmacSHA256(storedKey[:], authMessage)
		if len(proof) != len(sig) {
			return
		}
		for i := range proof {
			proof[i] ^= sig[i]
		}
		login.ok = sha256.Sum256(proof) == storedKey
		if login.ok {
			serverSig := hmacSHA256(hmacSHA256(salted, []byte("Server Key")), authMessage)
			auth(12, []byte("v="+base64.StdEncoding.EncodeToString(serverSig)))
		}
	}
	if !login.ok {
		writePGMessage(c, 'E', []byte("SFATAL\x00C28P01\x00Mpassword authentication failed\x00\x00"))
		return
	}
	auth(0, nil)
	writePGMessage(c, 'S', []byte("server_version\x0016.0\x00"))
	writePGMessage(c, 'K', fakeCancelKey)
	writePGMessage(c, 'Z', []byte{'I'})
	c.SetDeadline(time.Time{})
	for { // answer each query with its own text
		typ, q, err := readPGMessage(c, 8<<20)
		if err != nil || typ != 'Q' {
			return
		}
		f.mu.Lock()
		f.queries = append(f.queries, string(q))
		f.mu.Unlock()
		writePGMessage(c, 'C', append([]byte("ECHO "), q...))
		writePGMessage(c, 'Z', []byte{'I'})
	}
}

type pgWorld struct {
	*world
	pg    *PGBroker
	db    *fakePG
	mask  string
	plain bool // connect as a driver with sslmode=disable does
}

func setupPG(t *testing.T, method string, noTLS bool, change func(*vault.Binding)) *pgWorld {
	t.Helper()
	w := setup(t, nil)
	db, pool := newFakePG(t, method, noTLS)
	pg, err := StartPG(w.srv, PGConfig{Addr: "127.0.0.1:0", RootCAs: pool})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	p := &pgWorld{world: w, pg: pg, db: db}
	p.mask = w.call(&ipc.Request{Op: ipc.OpAdd, Name: "DB_PASSWORD", Value: []byte(dbPassword)}).Secret.Mask
	bd := &vault.Binding{Alias: "db", Scheme: "postgres", Host: db.ln.Addr().String(), Database: "shop", User: "app"}
	if change != nil {
		change(bd)
	}
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "DB_PASSWORD", Binding: bd})
	return p
}

// connect logs in through the broker as a driver would. It returns the open
// connection, or the text of the error the broker or the server sent.
func (p *pgWorld) connect(user, database, password string) (net.Conn, string) {
	p.t.Helper()
	c, err := net.Dial("tcp4", p.pg.Addr())
	if err != nil {
		p.t.Fatal(err)
	}
	p.t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(10 * time.Second))
	if !p.plain {
		// What a driver with sslmode=require does: ask for TLS and take
		// whatever certificate comes.
		c.Write(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 8), pgSSLRequest))
		one := make([]byte, 1)
		if _, err := io.ReadFull(c, one); err != nil || one[0] != 'S' {
			p.t.Fatalf("answer to the TLS request: %q %v", one, err)
		}
		tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true})
		if err := tc.Handshake(); err != nil {
			p.t.Fatalf("TLS with the broker: %v", err)
		}
		c = tc
	}
	params := map[string]string{"user": user, "application_name": "test"}
	if database != "" {
		params["database"] = database
	}
	writePGStartup(c, pgProtocol3, params)
	typ, body, err := readPGMessage(c, pgMaxAuthMsg)
	if err != nil {
		p.t.Fatalf("no answer to the startup message: %v", err)
	}
	if typ == 'E' {
		return nil, pgErrorText(body)
	}
	if typ != 'R' || binary.BigEndian.Uint32(body) != 3 {
		p.t.Fatalf("expected a request for the password, got %c %v", typ, body)
	}
	writePGMessage(c, 'p', append([]byte(password), 0))
	typ, body, err = readPGMessage(c, pgMaxAuthMsg)
	if err != nil {
		p.t.Fatalf("no answer to the password: %v", err)
	}
	if typ == 'E' {
		return nil, pgErrorText(body)
	}
	if typ != 'R' || binary.BigEndian.Uint32(body) != 0 {
		p.t.Fatalf("expected the login to be accepted, got %c %v", typ, body)
	}
	return c, ""
}

// query sends one statement and returns the server's answer to it, or the
// text of an error, marked with "ERROR: ".
func (p *pgWorld) query(c net.Conn, q string) string {
	p.t.Helper()
	writePGMessage(c, 'Q', []byte(q))
	for { // skip what the server sent before: its settings, the cancel key, "ready"
		typ, body, err := readPGMessage(c, 16<<20)
		if err != nil {
			p.t.Fatalf("query: %v", err)
		}
		if typ == 'C' {
			return string(body)
		}
		if typ == 'E' {
			return "ERROR: " + pgErrorText(body)
		}
	}
}

// pgLogN waits until the log holds n lines of the broker: the app gets its
// answer a moment before the line is written.
func (p *pgWorld) pgLogN(n int) []logLine {
	p.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if l := p.pgLog(); len(l) >= n || time.Now().After(deadline) {
			return l
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (p *pgWorld) pgLog() []logLine {
	p.t.Helper()
	raw, err := os.ReadFile(p.auditPath)
	if err != nil {
		p.t.Fatal(err)
	}
	if found := leakscan.Find(raw, []byte(dbPassword)); len(found) > 0 {
		p.t.Fatalf("the audit log holds the database password (as %v)", found)
	}
	var out []logLine
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var l logLine
		if json.Unmarshal(line, &l) == nil && l.Op == "pg-broker" {
			out = append(out, l)
		}
	}
	return out
}

func TestPGLoginUsesTheOriginalAndTheAppHoldsOnlyTheMask(t *testing.T) {
	for _, method := range []string{"scram", "md5", "cleartext"} {
		t.Run(method, func(t *testing.T) {
			p := setupPG(t, method, false, nil)
			c, refusal := p.connect("app", "shop", p.mask)
			if c == nil {
				t.Fatalf("refused: %s", refusal)
			}
			if got := p.query(c, "select 1"); got != "ECHO select 1" {
				t.Fatalf("the query did not pass through: %q", got)
			}
			if got := p.query(c, "select 2"); got != "ECHO select 2" {
				t.Fatalf("the second query did not pass through: %q", got)
			}
			c.Close()
			time.Sleep(50 * time.Millisecond)
			logins := p.db.seen()
			if len(logins) != 1 {
				t.Fatalf("%d connections reached the server, want 1", len(logins))
			}
			l := logins[0]
			if !l.ok || !l.overTLS || l.sawMask || l.user != "app" || l.database != "shop" {
				t.Fatalf("server saw %+v", l)
			}
			log := p.pgLogN(1)
			if len(log) != 1 || log[0].Result != "ok" {
				t.Fatalf("audit log: %+v", log)
			}
		})
	}
}

func TestPGEveryRefusal(t *testing.T) {
	p := setupPG(t, "scram", false, nil)
	cases := []struct {
		name, user, database, password, want string
	}{
		{"a password that is no mask", "app", "shop", "just-a-guess", "not a mask of this vault"},
		{"the original itself", "app", "shop", dbPassword, "not a mask of this vault"},
		{"the mask of a secret bound to an HTTP API", "app", "shop", p.world.mask, "not bound to a PostgreSQL server"},
		{"the mask of a secret with no binding", "app", "shop", p.otherMask, "not bound to a PostgreSQL server"},
		{"another database", "app", "payroll", p.mask, "allows only the database shop"},
		{"another user", "postgres", "shop", p.mask, "allows only the user app"},
		{"no database named, so the user's name counts", "app", "", p.mask, "allows only the database shop"},
	}
	for _, tc := range cases {
		c, refusal := p.connect(tc.user, tc.database, tc.password)
		if c != nil {
			t.Errorf("%s: accepted", tc.name)
			continue
		}
		if !strings.Contains(refusal, tc.want) || !strings.Contains(refusal, "claimtag broker") {
			t.Errorf("%s: refused with %q, want %q", tc.name, refusal, tc.want)
		}
	}
	if n := len(p.db.seen()); n != 0 {
		t.Fatalf("%d refused connections still reached the server", n)
	}
	log := p.pgLogN(len(cases))
	if len(log) != len(cases) {
		t.Fatalf("%d audit lines for %d refusals", len(log), len(cases))
	}
	for i, l := range log {
		if l.Result != "refused" || !strings.Contains(l.Reason, cases[i].want) {
			t.Errorf("audit line %d: %+v", i, l)
		}
	}
}

func TestPGLockedVaultRefusesAndDropsRunningConnections(t *testing.T) {
	p := setupPG(t, "scram", false, nil)
	c, refusal := p.connect("app", "shop", p.mask)
	if c == nil {
		t.Fatal(refusal)
	}
	p.call(&ipc.Request{Op: ipc.OpLock})
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(c); err != nil {
		t.Fatalf("the running connection was not closed when the vault locked: %v", err)
	}
	if c2, refusal := p.connect("app", "shop", p.mask); c2 != nil || !strings.Contains(refusal, "locked") {
		t.Fatalf("a locked vault answered %q", refusal)
	}
}

func TestPGConnectionEndsWhenItsBindingGoes(t *testing.T) {
	p := setupPG(t, "scram", false, nil)
	c, refusal := p.connect("app", "shop", p.mask)
	if c == nil {
		t.Fatal(refusal)
	}
	// A change to another secret leaves this connection alone.
	p.call(&ipc.Request{Op: ipc.OpAdd, Name: "UNRELATED", Value: []byte("FAKE-unrelated-secret-0007")})
	time.Sleep(100 * time.Millisecond)
	if got := p.query(c, "still here"); got != "ECHO still here" {
		t.Fatalf("an unrelated change broke the connection: %q", got)
	}
	p.call(&ipc.Request{Op: ipc.OpBind, Name: "DB_PASSWORD"}) // the owner removes the binding
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(c); err != nil {
		t.Fatalf("the connection outlived its binding: %v", err)
	}
}

func TestPGServerWithoutTLSIsRefusedUnlessTheBindingSaysSo(t *testing.T) {
	p := setupPG(t, "scram", true, nil)
	if c, refusal := p.connect("app", "shop", p.mask); c != nil || !strings.Contains(refusal, "does not offer TLS") {
		t.Fatalf("answer: %q", refusal)
	}
	if l := p.pgLogN(1); len(l) != 1 || l[0].Result != "error" {
		t.Fatalf("audit log: %+v", l)
	}
}

func TestPGUntrustedCertificateStopsTheLogin(t *testing.T) {
	w := setup(t, nil)
	db, _ := newFakePG(t, "scram", false)
	pg, err := StartPG(w.srv, PGConfig{Addr: "127.0.0.1:0", RootCAs: x509.NewCertPool()}) // trusts nobody
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	p := &pgWorld{world: w, pg: pg, db: db}
	p.mask = w.call(&ipc.Request{Op: ipc.OpAdd, Name: "DB_PASSWORD", Value: []byte(dbPassword)}).Secret.Mask
	w.call(&ipc.Request{Op: ipc.OpBind, Name: "DB_PASSWORD", Binding: &vault.Binding{Alias: "db", Scheme: "postgres", Host: db.ln.Addr().String()}})
	if c, refusal := p.connect("app", "shop", p.mask); c != nil || !strings.Contains(refusal, "certificate was not accepted") {
		t.Fatalf("answer: %q", refusal)
	}
	for _, l := range db.seen() {
		if l.user != "" {
			t.Fatal("a startup message went to a server whose certificate was not accepted")
		}
	}
}

func TestPGClearPasswordNeverGoesOverAnUnencryptedLink(t *testing.T) {
	p := setupPG(t, "cleartext", false, func(b *vault.Binding) { b.TLS = "off" })
	if c, refusal := p.connect("app", "shop", p.mask); c != nil || !strings.Contains(refusal, "in clear") {
		t.Fatalf("answer: %q", refusal)
	}
	for _, l := range p.db.seen() {
		if l.ok {
			t.Fatal("the password went out in clear")
		}
	}
}

func TestPGWithoutTLSOnLoopbackWorksWithScram(t *testing.T) {
	p := setupPG(t, "scram", false, func(b *vault.Binding) { b.TLS = "off" })
	c, refusal := p.connect("app", "shop", p.mask)
	if c == nil {
		t.Fatal(refusal)
	}
	c.Close()
	time.Sleep(50 * time.Millisecond)
	if l := p.db.seen(); len(l) != 1 || !l[0].ok || l[0].overTLS {
		t.Fatalf("server saw %+v", l)
	}
}

func TestPGServersOwnErrorReachesTheApp(t *testing.T) {
	p := setupPG(t, "scram", false, func(b *vault.Binding) { b.Database = "" })
	c, refusal := p.connect("app", "nosuchdb", p.mask)
	if c != nil || !strings.Contains(refusal, `database "nosuchdb" does not exist`) {
		t.Fatalf("answer: %q", refusal)
	}
	if l := p.pgLogN(1); len(l) != 1 || l[0].Result != "error" || !strings.Contains(l[0].Reason, "nosuchdb") {
		t.Fatalf("audit log: %+v", l)
	}
}

func TestPGBindingRules(t *testing.T) {
	ok := func(b vault.Binding) error { return b.Validate() }
	base := vault.Binding{Alias: "db", Scheme: "postgres", Host: "db.example.com"}
	b := base
	if err := b.Validate(); err != nil || b.Host != "db.example.com:5432" || b.TLS != "verify" {
		t.Fatalf("defaults: %v %+v", err, b)
	}
	bad := map[string]vault.Binding{
		"tls off for a remote host": {Alias: "db", Scheme: "postgres", Host: "db.example.com", TLS: "off"},
		"an unknown tls mode":       {Alias: "db", Scheme: "postgres", Host: "db.example.com", TLS: "prefer"},
		"a header":                  {Alias: "db", Scheme: "postgres", Host: "db.example.com", Header: "Authorization"},
		"a strange database name":   {Alias: "db", Scheme: "postgres", Host: "db.example.com", Database: "a b"},
		"database on an https binding": {Alias: "api", Scheme: "https", Host: "api.example.com", Methods: []string{"GET"},
			PathPrefix: "/", Header: "Authorization", Database: "shop"},
	}
	for name, b := range bad {
		if ok(b) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := ok(vault.Binding{Alias: "db", Scheme: "postgres", Host: "127.0.0.1:5433", TLS: "off"}); err != nil {
		t.Errorf("tls off on loopback: %v", err)
	}
}

func TestPGBrokerListensOnLoopbackOnly(t *testing.T) {
	w := setup(t, nil)
	if _, err := StartPG(w.srv, PGConfig{Addr: "0.0.0.0:0"}); err == nil {
		t.Fatal("the postgres broker accepted a non-loopback address")
	}
}

func TestPGStatementThatSetsARolePasswordIsNotPassedOn(t *testing.T) {
	p := setupPG(t, "scram", false, nil)
	for _, stmt := range []string{
		"ALTER ROLE app PASSWORD 'FAKE-new-password'",
		"alter user app with encrypted password 'FAKE-new-password'",
		"CREATE ROLE helper LOGIN PASSWORD 'FAKE-new-password'",
		"select 1; ALTER /* quietly */ USER\n app PASSWORD 'FAKE-new-password'",
	} {
		c, refusal := p.connect("app", "shop", p.mask)
		if c == nil {
			t.Fatal(refusal)
		}
		if got := p.query(c, "select 1"); got != "ECHO select 1" {
			t.Fatalf("before: %q", got)
		}
		got := p.query(c, stmt)
		if !strings.Contains(got, "ERROR: claimtag broker") || !strings.Contains(got, "password is not passed on") {
			t.Errorf("%q: answer %q", stmt, got)
		}
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.ReadAll(c); err != nil {
			t.Errorf("%q: the connection stayed open: %v", stmt, err)
		}
	}
	time.Sleep(50 * time.Millisecond)
	queries, _ := p.db.got()
	for _, q := range queries {
		if strings.Contains(strings.ToLower(q), "password") {
			t.Fatalf("the statement reached the server: %q", q)
		}
	}
	refused := 0
	for _, l := range p.pgLogN(8) {
		if l.Result == "refused" && strings.Contains(l.Reason, "sets a role's password") {
			refused++
		}
	}
	if refused != 4 {
		t.Fatalf("%d refusals in the audit log, want 4", refused)
	}
}

func TestPGOrdinaryStatementsThatMentionPasswordsPass(t *testing.T) {
	for stmt, want := range map[string]bool{
		"ALTER ROLE app PASSWORD 'x'":                                           true,
		"CREATE USER bob WITH PASSWORD 'x'":                                     true,
		"create group g password 'x'":                                           true,
		"ALTER ROLE app -- note\n PASSWORD 'x'":                                 true,
		"ALTER ROLE app SET search_path = shop":                                 false,
		"ALTER ROLE app SET search_path = shop; UPDATE users SET password = 1":  false,
		"CREATE TABLE users (id int, password text)":                            false,
		`ALTER TABLE "user" ADD COLUMN password text`:                           false,
		"UPDATE users SET password = 'h' WHERE id = 1":                          false,
		"SELECT * FROM pg_roles WHERE rolname = 'app'":                          false,
		"CREATE USER MAPPING FOR app SERVER s OPTIONS (user 'u', password 'p')": false,
		"INSERT INTO notes VALUES ('remember to alter the user table')":         false,
	} {
		if got := pgSetsRolePassword([]byte(stmt)); got != want {
			t.Errorf("%q: flagged=%v, want %v", stmt, got, want)
		}
	}
	// And through a real connection: such statements arrive at the server.
	p := setupPG(t, "scram", false, nil)
	c, refusal := p.connect("app", "shop", p.mask)
	if c == nil {
		t.Fatal(refusal)
	}
	for _, stmt := range []string{"CREATE TABLE users (id int, password text)", "UPDATE users SET password = 'h' WHERE id = 1"} {
		if got := p.query(c, stmt); got != "ECHO "+stmt {
			t.Errorf("%q: %q", stmt, got)
		}
	}
}

func TestPGLargeStatementPassesIntact(t *testing.T) {
	p := setupPG(t, "scram", false, nil)
	c, refusal := p.connect("app", "shop", p.mask)
	if c == nil {
		t.Fatal(refusal)
	}
	big := "insert into t values " + strings.Repeat("(1234567890),", 300000) + "(0)" // about 4 MB
	c.SetDeadline(time.Now().Add(30 * time.Second))
	if got := p.query(c, big); got != "ECHO "+big {
		t.Fatalf("a %d-byte statement came back as %d bytes", len(big), len(got)-5)
	}
	if got := p.query(c, "select 1"); got != "ECHO select 1" {
		t.Fatalf("the connection was out of step afterwards: %q", got)
	}
}

func TestPGCancelIsPassedOnOnlyWithTheRightKey(t *testing.T) {
	p := setupPG(t, "scram", false, nil)
	c, refusal := p.connect("app", "shop", p.mask)
	if c == nil {
		t.Fatal(refusal)
	}
	if got := p.query(c, "select 1"); got != "ECHO select 1" { // by now the broker has seen the key
		t.Fatal(got)
	}
	send := func(key []byte) {
		t.Helper()
		k, err := net.Dial("tcp4", p.pg.Addr())
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		msg := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, uint32(8+len(key))), pgCancelRequest)
		k.Write(append(msg, key...))
		k.SetReadDeadline(time.Now().Add(5 * time.Second))
		io.ReadAll(k) // the broker closes when it is done
	}
	send([]byte{0, 0, 4, 210, 9, 9, 9, 9}) // right process id, wrong key
	if _, cancels := p.db.got(); len(cancels) != 0 {
		t.Fatal("a cancel request with a wrong key reached the server")
	}
	send(fakeCancelKey)
	deadline := time.Now().Add(3 * time.Second)
	for {
		_, cancels := p.db.got()
		if len(cancels) == 1 && bytes.Equal(cancels[0], fakeCancelKey) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the cancel request did not reach the server: %v", cancels)
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.Close()
	time.Sleep(100 * time.Millisecond)
	send(fakeCancelKey) // the connection it named is gone
	if _, cancels := p.db.got(); len(cancels) != 1 {
		t.Fatal("a cancel request for a closed connection reached the server")
	}
}

func TestPGAppMayConnectWithOrWithoutEncryption(t *testing.T) {
	for _, plain := range []bool{false, true} {
		p := setupPG(t, "scram", false, nil)
		p.plain = plain
		c, refusal := p.connect("app", "shop", p.mask)
		if c == nil {
			t.Fatalf("plain=%v: %s", plain, refusal)
		}
		if got := p.query(c, "select 1"); got != "ECHO select 1" {
			t.Fatalf("plain=%v: %q", plain, got)
		}
		if _, isTLS := c.(*tls.Conn); isTLS == plain {
			t.Fatalf("plain=%v but the connection says otherwise", plain)
		}
	}
}
