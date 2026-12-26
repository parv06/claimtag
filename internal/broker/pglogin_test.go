package broker

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"claimtag/internal/ipc"
	"claimtag/internal/vault"
)

// A server that does not follow the rules of a login. It reads the startup
// message and then plays its script; got holds every password message the
// broker sent it.
type crookedPG struct {
	ln   net.Listener
	mu   sync.Mutex
	got  [][]byte
	done chan struct{} // closed when the script of the first connection ended
}

type crookedConn struct {
	t *testing.T
	c net.Conn
	f *crookedPG
}

// auth sends one authentication message of the given kind.
func (cc *crookedConn) auth(kind uint32, extra []byte) {
	writePGMessage(cc.c, 'R', append(binary.BigEndian.AppendUint32(nil, kind), extra...))
}

// read returns the next password message, or nil when none comes.
func (cc *crookedConn) read() []byte {
	typ, b, err := readPGMessage(cc.c, pgMaxAuthMsg)
	if err != nil || typ != 'p' {
		return nil
	}
	cc.f.mu.Lock()
	cc.f.got = append(cc.f.got, b)
	cc.f.mu.Unlock()
	return b
}

// ready ends a login the way a server does that let the client in.
func (cc *crookedConn) ready() {
	cc.auth(0, nil)
	writePGMessage(cc.c, 'Z', []byte{'I'})
}

// serverFirst reads the client's first SCRAM message and builds a
// server-first message with the given number of rounds.
func (cc *crookedConn) serverFirst(rounds string) string {
	b := cc.read()
	i := bytes.IndexByte(b, 0)
	if i < 0 || len(b) < i+5 {
		return ""
	}
	bare := strings.TrimPrefix(string(b[i+5:]), "n,,")
	nonce := bare[strings.Index(bare, "r=")+2:] + "SERVERNONCE"
	return "r=" + nonce + ",s=" + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef")) + ",i=" + rounds
}

func newCrookedPG(t *testing.T, withTLS bool, script func(cc *crookedConn)) *crookedPG {
	t.Helper()
	ts := httptest.NewTLSServer(nil) // only for its certificate, which names 127.0.0.1
	ts.Close()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &crookedPG{ln: ln, done: make(chan struct{})}
	t.Cleanup(func() { ln.Close() })
	go func() {
		first := true
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(first bool) {
				defer c.Close()
				if first {
					defer close(f.done)
				}
				c.SetDeadline(time.Now().Add(10 * time.Second))
				code, _, err := readPGStartup(c)
				if err != nil {
					return
				}
				if code == pgSSLRequest {
					if !withTLS {
						c.Write([]byte{'N'})
						return
					}
					c.Write([]byte{'S'})
					tc := tls.Server(c, &tls.Config{Certificates: ts.TLS.Certificates})
					if tc.Handshake() != nil {
						return
					}
					c = tc
					if _, _, err = readPGStartup(c); err != nil {
						return
					}
				}
				script(&crookedConn{t: t, c: c, f: f})
				io.Copy(io.Discard, c) // until the broker hangs up
			}(first)
			first = false
		}
	}()
	return f
}

func (f *crookedPG) messages() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.got...)
}

// crooked sets up a broker whose secret is bound to a crooked server. With
// TLS the server shows the certificate that every test server of the
// standard library shows, which the broker of these tests trusts.
func crooked(t *testing.T, withTLS bool, script func(cc *crookedConn)) (*pgWorld, *crookedPG) {
	t.Helper()
	f := newCrookedPG(t, withTLS, script)
	p := setupPG(t, "scram", false, func(b *vault.Binding) {
		b.Host = f.ln.Addr().String()
		if !withTLS {
			b.TLS = "off"
		}
	})
	return p, f
}

// wantRefusal logs in and expects the broker to end the login with words
// that hold want. It returns after the crooked server's script has ended.
func wantRefusal(t *testing.T, p *pgWorld, f *crookedPG, want string) {
	t.Helper()
	c, refusal := p.connect("app", "shop", p.mask)
	if c != nil {
		t.Fatalf("the login was accepted, want a refusal with %q", want)
	}
	if !strings.Contains(refusal, want) || !strings.Contains(refusal, "claimtag broker") {
		t.Fatalf("refused with %q, want %q", refusal, want)
	}
	select {
	case <-f.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the broker kept the connection to the server open after the refusal")
	}
}

// madeFromPassword reports whether a message the server received was made
// from the password: a proof, a hash, or the password itself.
func madeFromPassword(msg []byte) bool {
	return bytes.Contains(msg, []byte(",p=")) || bytes.HasPrefix(msg, []byte("md5")) || bytes.Contains(msg, []byte(dbPassword))
}

// A server must not be taken for one that knows the password when it never
// proved it. Before this was fixed, a "v=" with nothing behind it, sent
// before the broker had worked out what to compare with, counted as proof.
func TestPGServerCannotSkipItsProof(t *testing.T) {
	for name, tc := range map[string]struct {
		script func(cc *crookedConn)
		want   string
	}{
		"an empty signature right after the first message": {func(cc *crookedConn) {
			cc.auth(10, []byte("SCRAM-SHA-256\x00\x00"))
			cc.read()
			cc.auth(12, []byte("v="))
			cc.ready()
		}, "out of order"},
		"a signature before anything else": {func(cc *crookedConn) {
			cc.auth(12, []byte("v="))
			cc.ready()
		}, "out of order"},
		"let in after the first message": {func(cc *crookedConn) {
			cc.auth(10, []byte("SCRAM-SHA-256\x00\x00"))
			cc.read()
			cc.ready()
		}, "skipped the proof"},
		"let in after the broker's proof, without the server's own": {func(cc *crookedConn) {
			cc.auth(10, []byte("SCRAM-SHA-256\x00\x00"))
			cc.auth(11, []byte(cc.serverFirst("4096")))
			cc.read()
			cc.ready()
		}, "skipped the proof"},
		"a signature that is too short": {func(cc *crookedConn) {
			cc.auth(10, []byte("SCRAM-SHA-256\x00\x00"))
			cc.auth(11, []byte(cc.serverFirst("4096")))
			cc.read()
			cc.auth(12, []byte("v="))
			cc.ready()
		}, "could not prove"},
	} {
		t.Run(name, func(t *testing.T) {
			p, f := crooked(t, false, tc.script)
			wantRefusal(t, p, f, tc.want)
			if l := p.pgLogN(1); len(l) != 1 || l[0].Result != "error" || !strings.Contains(l[0].Reason, tc.want) {
				t.Fatalf("audit log: %+v", l)
			}
		})
	}
}

// The fewer rounds of hashing, the cheaper it is to guess the password from
// the proof. A server that asks for fewer than the standard's 4096 gets none.
func TestPGServerCannotAskForFewRounds(t *testing.T) {
	for _, rounds := range []string{"1", "2", "4095"} {
		p, f := crooked(t, false, func(cc *crookedConn) {
			cc.auth(10, []byte("SCRAM-SHA-256\x00\x00"))
			cc.auth(11, []byte(cc.serverFirst(rounds)))
			cc.read()
		})
		wantRefusal(t, p, f, "fewer than 4096 rounds")
		for _, m := range f.messages() {
			if madeFromPassword(m) {
				t.Fatalf("%s rounds: the server received a message made from the password", rounds)
			}
		}
	}
}

// One login, one use of the password. A server that could ask again would
// collect a proof for every salt it likes, or a hash on top of a proof.
func TestPGServerCannotAskForThePasswordTwice(t *testing.T) {
	scramOnce := func(cc *crookedConn) {
		cc.auth(10, []byte("SCRAM-SHA-256\x00\x00"))
		cc.auth(11, []byte(cc.serverFirst("4096")))
		cc.read()
	}
	for name, tc := range map[string]struct {
		withTLS bool
		script  func(cc *crookedConn)
		want    string
	}{
		"a second salt for SCRAM": {false, func(cc *crookedConn) {
			scramOnce(cc)
			cc.auth(11, []byte("r=x,s="+base64.StdEncoding.EncodeToString([]byte("another-salt-000"))+",i=4096"))
			cc.read()
		}, "out of order"},
		"SCRAM started again after the proof": {false, func(cc *crookedConn) {
			scramOnce(cc)
			cc.auth(10, []byte("SCRAM-SHA-256\x00\x00"))
			cc.read()
		}, "a second time"},
		"an MD5 hash after the proof": {true, func(cc *crookedConn) {
			scramOnce(cc)
			cc.auth(5, []byte{1, 2, 3, 4})
			cc.read()
		}, "a second time"},
		"the password in clear after the proof": {true, func(cc *crookedConn) {
			scramOnce(cc)
			cc.auth(3, nil)
			cc.read()
		}, "a second time"},
		"two MD5 hashes with two salts": {true, func(cc *crookedConn) {
			cc.auth(5, []byte{1, 2, 3, 4})
			cc.read()
			cc.auth(5, []byte{5, 6, 7, 8})
			cc.read()
		}, "a second time"},
		"the password in clear after its hash": {true, func(cc *crookedConn) {
			cc.auth(5, []byte{1, 2, 3, 4})
			cc.read()
			cc.auth(3, nil)
			cc.read()
		}, "a second time"},
		"SCRAM after the password in clear": {true, func(cc *crookedConn) {
			cc.auth(3, nil)
			cc.read()
			cc.auth(10, []byte("SCRAM-SHA-256\x00\x00"))
			cc.read()
		}, "a second time"},
	} {
		t.Run(name, func(t *testing.T) {
			p, f := crooked(t, tc.withTLS, tc.script)
			wantRefusal(t, p, f, tc.want)
			n := 0
			for _, m := range f.messages() {
				if madeFromPassword(m) {
					n++
				}
			}
			if n != 1 {
				t.Fatalf("the server received %d messages made from the password, want exactly 1", n)
			}
		})
	}
}

// An MD5 hash is theirs who chose the salt: to guess the password from, or
// to log in with at the real server. Without TLS anyone may be on the port.
func TestPGMD5HashNeverGoesOverAnUnencryptedLink(t *testing.T) {
	p := setupPG(t, "md5", false, func(b *vault.Binding) { b.TLS = "off" })
	if c, refusal := p.connect("app", "shop", p.mask); c != nil || !strings.Contains(refusal, "MD5 hash over a connection without TLS") {
		t.Fatalf("answer: %q", refusal)
	}
	for _, l := range p.db.seen() {
		if l.ok {
			t.Fatal("the hash of the password went out over a connection without TLS")
		}
	}
}

func TestScramStepsComeInOrder(t *testing.T) {
	const serverFirst = "r=abcdef,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096"
	var a scramClient
	if a.verify("v=") == nil {
		t.Error("a signature was accepted by a client that had sent nothing")
	}
	var b scramClient
	b.first("", "abc")
	if b.verify("v=") == nil {
		t.Error("an empty signature was accepted before the proof was sent")
	}
	if _, err := b.final(serverFirst, []byte("x")); err == nil {
		t.Error("a client that had seen messages out of order went on")
	}
	var c scramClient
	if _, err := c.final(serverFirst, []byte("x")); err == nil {
		t.Error("a proof was made before the first message was sent")
	}
	var d scramClient
	d.first("", "abc")
	if _, err := d.final(serverFirst, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := d.final(serverFirst, []byte("x")); err == nil {
		t.Error("a second proof was made in one login")
	}
	var e scramClient
	e.first("", "abc")
	e.final(serverFirst, []byte("x"))
	if e.verify("v="+base64.StdEncoding.EncodeToString(e.serverSig[:16])) == nil {
		t.Error("half a signature was accepted")
	}
	var f scramClient
	f.first("", "abc")
	f.final(serverFirst, []byte("x"))
	if err := f.verify("v=" + base64.StdEncoding.EncodeToString(f.serverSig)); err != nil || f.stage != scramVerified {
		t.Errorf("the right signature was not accepted: %v", err)
	}
	if f.verify("v="+base64.StdEncoding.EncodeToString(f.serverSig)) == nil {
		t.Error("a second signature was accepted in one login")
	}
	for rounds, want := range map[string]bool{"4095": false, "4096": true, "1": false, "1000000": true, "1000001": false} {
		var g scramClient
		g.first("", "abc")
		_, err := g.final("r=abcdef,s=W22ZaJ0SNY7soEsUEjb6gQ==,i="+rounds, []byte("x"))
		if (err == nil) != want {
			t.Errorf("%s rounds: accepted %v, want %v", rounds, err == nil, want)
		}
	}
}

// pgTry logs in through the broker without failing the test itself, so that
// it can run beside the test.
func pgTry(addr, mask string) (accepted bool, text string) {
	c, err := net.Dial("tcp4", addr)
	if err != nil {
		return false, err.Error()
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	writePGStartup(c, pgProtocol3, map[string]string{"user": "app", "database": "shop"})
	typ, body, err := readPGMessage(c, pgMaxAuthMsg)
	if err != nil || typ != 'R' {
		return false, "no request for the password: " + pgErrorText(body)
	}
	writePGMessage(c, 'p', append([]byte(mask), 0))
	typ, body, err = readPGMessage(c, pgMaxAuthMsg)
	if err != nil {
		return false, err.Error()
	}
	if typ == 'E' {
		return false, pgErrorText(body)
	}
	return typ == 'R' && binary.BigEndian.Uint32(body) == 0, ""
}

// The owner takes the permission back while a login is under way: the
// connection must not come to life on a permission that is gone. Before this
// was fixed, a connection was put on the list of running connections only
// after its login, and a change that came during the login went past it.
func TestPGPermissionTakenBackDuringTheLogin(t *testing.T) {
	for name, change := range map[string]func(p *pgWorld){
		"the binding is cleared": func(p *pgWorld) {
			p.call(&ipc.Request{Op: ipc.OpBind, Name: "DB_PASSWORD"})
		},
		"the vault is locked": func(p *pgWorld) {
			p.call(&ipc.Request{Op: ipc.OpLock})
		},
		"the secret is removed": func(p *pgWorld) {
			p.call(&ipc.Request{Op: ipc.OpRemove, Name: "DB_PASSWORD"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			arrived, proceed := make(chan struct{}), make(chan struct{})
			queried := make(chan struct{}, 1)
			p, _ := crooked(t, false, func(cc *crookedConn) {
				close(arrived)
				<-proceed
				cc.ready() // a server that asks for no password at all
				if typ, _, err := readPGMessage(cc.c, 1<<20); err == nil && typ == 'Q' {
					queried <- struct{}{}
				}
			})
			type result struct {
				accepted bool
				text     string
			}
			res := make(chan result, 1)
			go func() {
				ok, text := pgTry(p.pg.Addr(), p.mask)
				res <- result{ok, text}
			}()
			select {
			case <-arrived:
			case <-time.After(5 * time.Second):
				t.Fatal("the login did not reach the server")
			}
			change(p)
			time.Sleep(100 * time.Millisecond) // the broker goes through its list on its own
			close(proceed)
			r := <-res
			if r.accepted {
				t.Fatal("the login was accepted on a permission that was taken back while it ran")
			}
			if !strings.Contains(r.text, "while the login was under way") {
				t.Fatalf("refused with %q", r.text)
			}
			select {
			case <-queried:
				t.Fatal("a statement reached the server")
			default:
			}
		})
	}
}

// The same when the server does ask for the password: the original is used
// only while the secret is still bound as it was when the login began.
func TestPGOriginalIsNotUsedAfterTheBindingChanged(t *testing.T) {
	arrived, proceed := make(chan struct{}), make(chan struct{})
	p, f := crooked(t, false, func(cc *crookedConn) {
		close(arrived)
		<-proceed
		cc.auth(10, []byte("SCRAM-SHA-256\x00\x00"))
		cc.auth(11, []byte(cc.serverFirst("4096")))
		cc.read()
	})
	res := make(chan string, 1)
	go func() {
		_, text := pgTry(p.pg.Addr(), p.mask)
		res <- text
	}()
	<-arrived
	// Bound anew, to another server: the login that runs was approved for
	// the old one.
	p.call(&ipc.Request{Op: ipc.OpBind, Name: "DB_PASSWORD", Binding: &vault.Binding{
		Alias: "db", Scheme: "postgres", Host: "127.0.0.1:1", Database: "shop", User: "app", TLS: "off"}})
	close(proceed)
	if text := <-res; !strings.Contains(text, "changed while the login was under way") {
		t.Fatalf("refused with %q", text)
	}
	<-f.done
	for _, m := range f.messages() {
		if madeFromPassword(m) {
			t.Fatal("a proof made from the original went to a server the secret is no longer bound to")
		}
	}
}
