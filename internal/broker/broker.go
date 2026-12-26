// Package broker lets an app use a secret without holding it.
//
// The app sends its request to http://127.0.0.1:<port>/<alias>/..., with the
// mask where the key would be. The broker checks the request against the
// binding the owner approved for that secret, puts the original in, and sends
// the request to the bound host itself. The original goes nowhere else.
package broker

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/daemon"
	"claimtag/internal/identity"
	"claimtag/internal/vault"
)

// Config says where the broker listens.
type Config struct {
	// Addr must be a loopback address. Port 0 lets the system choose.
	Addr string
	// RootCAs replaces the system's certificate store. Tests use it; the
	// service leaves it nil.
	RootCAs *x509.CertPool
	// MaxConns is how many connections are held open at one time. Zero
	// means the usual number.
	MaxConns int
}

// Broker is the running broker.
type Broker struct {
	srv  *daemon.Server
	ln   net.Listener
	addr string
	tcp  *net.TCPAddr
	hs   *http.Server
	uid  int
	// Two clients, so that a pooled connection to a private address is never
	// reused for a binding that does not allow one.
	public, private *http.Client
}

type peerKey struct{}

type peerInfo struct {
	peer  identity.Peer
	found bool
}

// Start opens the listener and serves in the background.
func Start(srv *daemon.Server, cfg Config) (*Broker, error) {
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("broker address: %w", err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() || ip.To4() == nil {
		return nil, errors.New("the broker listens only on an IPv4 loopback address such as 127.0.0.1")
	}
	ln, err := net.Listen("tcp4", cfg.Addr)
	if err != nil {
		return nil, err
	}
	b := &Broker{srv: srv, ln: ln, addr: ln.Addr().String(), tcp: ln.Addr().(*net.TCPAddr), uid: srv.OwnerUID()}
	b.public = b.client(cfg.RootCAs, false)
	b.private = b.client(cfg.RootCAs, true)
	b.hs = &http.Server{
		Handler:           b,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			// Who is calling was looked up when the connection came in.
			info := peerInfo{peer: identity.Peer{UID: -1, GID: -1}}
			if kc, ok := c.(*knownConn); ok {
				info = kc.info
			}
			return context.WithValue(ctx, peerKey{}, info)
		},
	}
	srv.SetBrokerAddr(b.addr)
	srv.AddExtension(b)
	kl := newKnownListener(ln, b.tcp, b.uid, cfg.MaxConns, func(peer identity.Peer, found bool) string {
		return srv.TurnedAway("broker", &peer, found)
	})
	go kl.run()
	go b.hs.Serve(kl)
	return b, nil
}

// Addr returns the address the broker listens on, as host:port.
func (b *Broker) Addr() string { return b.addr }

// Close stops the broker.
func (b *Broker) Close() {
	b.hs.Close()
	b.VaultChanged()
}

// VaultChanged drops idle upstream connections when the vault locks or changes.
func (b *Broker) VaultChanged() {
	b.public.CloseIdleConnections()
	b.private.CloseIdleConnections()
}

// privateAddr reports whether ip is an address a public host name should
// never resolve to: this machine, a private network, a link-local address.
func privateAddr(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		ip = v4
		if v4[0] == 100 && v4[1]&0xc0 == 64 { // 100.64.0.0/10, carrier-grade NAT
			return true
		}
		if v4[0] == 0 {
			return true
		}
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified()
}

var (
	errPrivateAddr = errors.New("the upstream host resolved to a private address")
	errV6Loopback  = errors.New("the name stands for the IPv6 loopback address")
)

// agentListenerError says that the destination is a program on this machine
// that an AI tool started.
type agentListenerError struct{ tool, addr string }

func (e *agentListenerError) Error() string {
	return "the program that listens on " + e.addr + " was started by " + e.tool
}

// listenerTool names the AI tool that started a program which listens on
// ip:port of this machine, or "". Tests replace it.
//
// Only a tool that was recognised counts. A listener that cannot be looked
// at (another user's database, a container's port) is let through, as it
// was before this check existed: see identity.Listeners.
var listenerTool = func(ip net.IP, port int) string {
	procs, _ := identity.Listeners(ip, port)
	for _, p := range procs {
		if p.PID <= 0 {
			continue
		}
		if t := identity.AITool(p); t != "" && t != identity.Unidentified {
			return t
		}
	}
	return ""
}

// upstreamGuard checks the address a connection is really made to, after
// name resolution, so a name cannot be pointed elsewhere between a check and
// the connection. Three rules:
//
//   - A private address needs the binding's word for it.
//   - The IPv6 loopback address is used only when the binding names it as
//     [::1]. A name such as localhost stands for ::1 and for 127.0.0.1, and
//     is tried in that order: a program listening on the one that the
//     service does not use would be handed the connection.
//   - On this machine a port belongs to whoever listens on it first. The
//     listener must not be a program that an AI tool started.
func upstreamGuard(allowPrivate, v6Loopback, agentListeners bool, skipped *atomic.Bool) func(context.Context, string, string, syscall.RawConn) error {
	return func(ctx context.Context, network, address string, _ syscall.RawConn) error {
		host, portText, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return errors.New("no address")
		}
		if !allowPrivate && privateAddr(ip) {
			return errPrivateAddr
		}
		if !v6Loopback && ip.To4() == nil && ip.IsLoopback() {
			skipped.Store(true)
			return errV6Loopback
		}
		if !agentListeners && identity.ThisMachine(ip) {
			port, _ := strconv.Atoi(portText)
			if tool := listenerTool(ip, port); tool != "" {
				return &agentListenerError{tool: tool, addr: address}
			}
		}
		return nil
	}
}

// v6SkippedError says that a connection failed and that one address of the
// host was left out because it is the IPv6 loopback address.
type v6SkippedError struct{ err error }

func (e *v6SkippedError) Error() string { return e.err.Error() }
func (e *v6SkippedError) Unwrap() error { return e.err }

// upstreamDialer returns the function that connects to a bound host. hostport
// is the host as the binding writes it.
func upstreamDialer(allowPrivate, agentListeners bool) func(ctx context.Context, network, hostport string) (net.Conn, error) {
	return func(ctx context.Context, network, hostport string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(hostport)
		literal := err == nil && net.ParseIP(host) != nil
		var skipped atomic.Bool
		d := &net.Dialer{Timeout: 15 * time.Second, ControlContext: upstreamGuard(allowPrivate, literal, agentListeners, &skipped)}
		c, err := d.DialContext(ctx, network, hostport)
		if err != nil && skipped.Load() {
			return nil, &v6SkippedError{err}
		}
		return c, err
	}
}

func (b *Broker) client(roots *x509.CertPool, allowPrivate bool) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 nil, // never through a proxy, whatever the environment says
			DialContext:           upstreamDialer(allowPrivate, b.srv.AgentListenersAllowed()),
			TLSClientConfig:       &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
			ForceAttemptHTTP2:     true,
			DisableCompression:    true,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 5 * time.Minute,
			IdleConnTimeout:       90 * time.Second,
			MaxIdleConnsPerHost:   4,
		},
		// A redirect is handed back to the caller as it is. The broker never
		// follows one, so the original cannot travel to a second host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Headers that describe one connection and are not passed on.
var hopHeaders = []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
	"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}

func stripHop(h http.Header) {
	for _, v := range h.Values("Connection") {
		for _, name := range strings.Split(v, ",") {
			h.Del(strings.TrimSpace(name))
		}
	}
	for _, name := range hopHeaders {
		h.Del(name)
	}
}

type refusal struct {
	status int
	reason string
	failed bool // an error on the way upstream, as opposed to a request that was not allowed
}

func refused(status int, reason string) *refusal { return &refusal{status: status, reason: reason} }

// How long an answer may take before the log is told that the original went
// out, without waiting for the answer's end.
var stillRunning = 5 * time.Second

// methodOverrides are the headers by which a request asks a server to treat
// it as made with another method.
var methodOverrides = []string{"X-Http-Method-Override", "X-Http-Method", "X-Method-Override"}

// ServeHTTP handles one request and writes one audit entry for it when it is
// done; an answer that takes long gets a first entry before that.
func (b *Broker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	entry := audit.Entry{Op: "broker", Received: audit.GotNothing}
	info, _ := r.Context().Value(peerKey{}).(peerInfo)
	peer := info.peer
	entry.Caller = &peer

	ref := b.serve(w, r, &entry, info)
	if ref == nil {
		entry.Result = audit.OK
		b.srv.Audit().Write(entry)
		return
	}
	entry.Result = audit.Refused
	if ref.failed {
		entry.Result = audit.Failed
	}
	entry.Reason = ref.reason
	b.srv.Audit().Write(entry)
	if ref.status == 0 {
		return // the answer was already under way
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Claimtag-Refused", "1")
	w.WriteHeader(ref.status)
	json.NewEncoder(w).Encode(map[string]string{"error": "claimtag broker: " + ref.reason})
}

func (b *Broker) serve(w http.ResponseWriter, r *http.Request, entry *audit.Entry, info peerInfo) *refusal {
	// 1. Who is asking, and is this a request made for the broker.
	if !info.found {
		return refused(http.StatusForbidden, "the caller could not be identified")
	}
	if info.peer.UID != b.uid {
		return refused(http.StatusForbidden, "this vault belongs to another user")
	}
	if r.Method == http.MethodConnect || r.URL.Host != "" || r.URL.Scheme != "" {
		return refused(http.StatusBadRequest, "the broker is not a proxy; call http://"+b.addr+"/<alias>/...")
	}
	if r.Host != b.addr {
		return refused(http.StatusMisdirectedRequest, "the Host header is not the broker's own address")
	}
	if _, has := r.Header["Origin"]; has {
		return refused(http.StatusForbidden, "requests from a web page are refused (Origin header)")
	}
	if _, has := r.Header["Sec-Fetch-Site"]; has {
		return refused(http.StatusForbidden, "requests from a web page are refused (Sec-Fetch-Site header)")
	}

	// 2. The path: /<alias>/<rest>, with nothing that could be read two ways.
	escaped := r.URL.EscapedPath()
	lower := strings.ToLower(escaped)
	for _, bad := range []string{"%2e", "%2f", "%5c", "%00", "\\"} {
		if strings.Contains(lower, bad) {
			return refused(http.StatusBadRequest, "the path holds an encoded dot, slash or backslash")
		}
	}
	for _, seg := range strings.Split(r.URL.Path, "/") {
		// Some servers drop what follows a ';' in a segment before they
		// resolve '..': to them "/v1/..;/admin" is "/admin".
		if name, _, _ := strings.Cut(seg, ";"); name == "." || name == ".." {
			return refused(http.StatusBadRequest, "the path holds a '.' or '..' segment")
		}
	}
	alias, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	rest = "/" + rest
	escapedRest := "/"
	if i := strings.IndexByte(escaped[1:], '/'); i >= 0 {
		escapedRest = escaped[1+i:]
	}

	// 3. The secret and its binding.
	v := b.srv.Vault()
	if v == nil || v.Locked() {
		return refused(http.StatusServiceUnavailable, "the vault is locked")
	}
	var meta *vault.Meta
	for _, m := range v.List() {
		if m.Binding != nil && m.Binding.Alias == alias && m.Binding.Scheme != vault.SchemePostgres {
			m := m
			meta = &m
			break
		}
	}
	if meta == nil {
		return refused(http.StatusNotFound, "no secret is bound to that alias")
	}
	bd := meta.Binding
	entry.SecretIDs = []string{meta.ID}
	entry.Dest = &audit.Dest{Alias: bd.Alias, Host: bd.Host, Method: r.Method, PathPrefix: bd.PathPrefix}

	if !bd.AllowsMethod(r.Method) {
		return refused(http.StatusMethodNotAllowed, "the binding does not allow the method "+r.Method)
	}
	// Some servers take the method from a header or from the query in place
	// of the one the request was made with. Such a wish has to be for a
	// method the binding allows as well. What it asked for is not repeated:
	// the text is the caller's.
	for _, name := range methodOverrides {
		for _, wish := range r.Header.Values(name) {
			if !bd.AllowsMethod(strings.ToUpper(strings.TrimSpace(wish))) {
				return refused(http.StatusMethodNotAllowed, "the header "+name+" asks for a method the binding does not allow")
			}
		}
	}
	for _, wish := range r.URL.Query()["_method"] {
		if !bd.AllowsMethod(strings.ToUpper(strings.TrimSpace(wish))) {
			return refused(http.StatusMethodNotAllowed, "the query asks for a method (_method) the binding does not allow")
		}
	}
	if !underPrefix(rest, bd.PathPrefix) {
		return refused(http.StatusForbidden, "the path is outside the binding's prefix "+bd.PathPrefix)
	}

	// 4. The mask, in the bound header and nowhere else.
	values := r.Header.Values(bd.Header)
	if len(values) != 1 {
		return refused(http.StatusForbidden, "the header "+bd.Header+" must be present once, holding the mask")
	}
	token := strings.TrimSpace(values[0])
	if bd.HeaderScheme != "" {
		scheme, after, found := strings.Cut(token, " ")
		if !found || !strings.EqualFold(scheme, bd.HeaderScheme) {
			return refused(http.StatusForbidden, "the header "+bd.Header+" must read '"+bd.HeaderScheme+" <mask>'")
		}
		token = strings.TrimSpace(after)
	}
	if !sameString(token, meta.Mask) && !(meta.ShapeMask != "" && sameString(token, meta.ShapeMask)) {
		if _, known := v.ByMask(token); known {
			return refused(http.StatusForbidden, "the mask belongs to another secret")
		}
		return refused(http.StatusForbidden, "the header does not hold a mask of this vault")
	}

	// 5. The outgoing request, to the bound host only.
	target := url.URL{Scheme: bd.Scheme, Host: bd.Host, Path: rest, RawPath: escapedRest, RawQuery: r.URL.RawQuery}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), r.Body)
	if err != nil {
		return refused(http.StatusBadRequest, "the request could not be built")
	}
	out.ContentLength = r.ContentLength
	out.Header = r.Header.Clone()
	stripHop(out.Header)
	out.Header.Del(bd.Header)
	// The answer must be readable, so that an echoed original can be replaced.
	out.Header.Set("Accept-Encoding", "identity")
	// And whole: a host that repeats the original could otherwise be asked
	// for it in two halves, and half an original is not recognised.
	out.Header.Del("Range")
	out.Header.Del("If-Range")
	err = v.WithValue(meta.Name, func(now vault.Meta, value []byte) error {
		if now.ID != meta.ID {
			return errSecretChanged // the name was given to another secret meanwhile
		}
		// net/http needs the header as a string, so the original is copied
		// to the ordinary heap here. See docs/CRYPTO.md, "In memory".
		if bd.HeaderScheme != "" {
			out.Header.Set(bd.Header, bd.HeaderScheme+" "+string(value))
		} else {
			out.Header.Set(bd.Header, string(value))
		}
		return nil
	})
	if errors.Is(err, errSecretChanged) || errors.Is(err, vault.ErrNotFound) {
		return refused(http.StatusConflict, "the secret changed while the request was under way")
	}
	if err != nil {
		return refused(http.StatusServiceUnavailable, "the vault is locked")
	}

	client := b.public
	if bd.AllowPrivate || literalPrivate(bd.Host) {
		client = b.private
	}
	// From here on the request is the transport's: it may still be reading
	// the headers after Do has returned, so they are left alone.
	resp, err := client.Do(out)
	if err != nil {
		return &refusal{status: http.StatusBadGateway, reason: upstreamError(err), failed: true}
	}
	defer resp.Body.Close()
	entry.Dest.Status = resp.StatusCode
	entry.Received = audit.GotUpstream
	b.srv.Touch()
	if resp.StatusCode < 200 || resp.StatusCode > 999 {
		// Not a status an answer can be given with.
		return &refusal{status: http.StatusBadGateway, reason: fmt.Sprintf("the host answered with status %d, which cannot be passed on", resp.StatusCode), failed: true}
	}
	// The log gets its line when the answer is complete. An answer can take
	// long, or never end: if it is not complete after a while, a first line
	// says that the original went out.
	early, dest := *entry, *entry.Dest
	early.Dest, early.Result, early.Reason = &dest, audit.OK, "sent; the answer is still being passed on"
	still := time.AfterFunc(stillRunning, func() { b.srv.Audit().Write(early) })
	defer still.Stop()

	// 6. The answer, with the original replaced wherever the host echoed it.
	stripHop(resp.Header)
	resp.Header.Del("Content-Length")
	echoed := 0
	answer := http.Header{}
	for name, vals := range resp.Header {
		for _, val := range vals {
			masked, hits, ok := b.srv.MaskBytes([]byte(val))
			if !ok {
				return &refusal{status: http.StatusServiceUnavailable, reason: "the vault locked before the answer was read", failed: true}
			}
			echoed += len(hits)
			answer.Add(name, string(masked))
		}
	}
	for name, vals := range answer {
		w.Header()[name] = vals
	}
	if enc := resp.Header.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		// The host compressed its answer although it was asked not to. The
		// body cannot be examined; the caller is told so.
		w.Header().Set("X-Claimtag-Unscanned", "1")
		w.WriteHeader(resp.StatusCode)
		io.Copy(flusher{w}, resp.Body)
		entry.Reason = "the answer was compressed and could not be examined"
		return nil
	}
	mw, ok := b.srv.MaskWriter(flusher{w})
	if !ok {
		return &refusal{status: http.StatusServiceUnavailable, reason: "the vault locked before the answer was read", failed: true}
	}
	w.WriteHeader(resp.StatusCode)
	_, copyErr := io.Copy(mw, resp.Body)
	closeErr := mw.Close()
	echoed += len(mw.Hits())
	if echoed > 0 {
		entry.Reason = fmt.Sprintf("the answer held an original %d time(s); replaced by the mask", echoed)
	}
	if copyErr != nil || closeErr != nil {
		return &refusal{reason: "the answer was cut short", failed: true}
	}
	return nil
}

// underPrefix reports whether path lies under prefix, counted in whole
// segments: the prefix /v1 covers /v1 and /v1/x, and not /v10.
func underPrefix(path, prefix string) bool {
	if strings.HasSuffix(prefix, "/") {
		return strings.HasPrefix(path, prefix)
	}
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func sameString(a, b string) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// literalPrivate reports whether the owner wrote a private address into the
// binding in so many words: an IP address, or localhost.
func literalPrivate(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && privateAddr(ip)
}

// upstreamError turns an error into a sentence that holds no part of the
// request: no path, no query, no header.
func upstreamError(err error) string {
	var (
		certErr  *tls.CertificateVerificationError
		unknown  x509.UnknownAuthorityError
		hostErr  x509.HostnameError
		invalid  x509.CertificateInvalidError
		dnsErr   *net.DNSError
		timeout  interface{ Timeout() bool }
		recordEr tls.RecordHeaderError
	)
	var agent *agentListenerError
	var skipped *v6SkippedError
	switch {
	case errors.As(err, &agent):
		return agent.Error() + ", and an original is not sent to such a program. Start the service yourself, in a terminal that no AI tool controls"
	case errors.As(err, &skipped):
		// The name leads to ::1 and perhaps to other addresses, which
		// were tried and failed too.
		return "no connection could be made. The host name also stands for the IPv6 loopback address (::1), which the broker uses only when the binding names it in so many words: if the service listens there, bind the host as [::1]:PORT"
	case errors.Is(err, errPrivateAddr):
		return "the upstream host resolved to a private address, which the binding does not allow"
	case errors.As(err, &certErr), errors.As(err, &unknown), errors.As(err, &hostErr), errors.As(err, &invalid):
		return "the upstream certificate was not accepted"
	case errors.As(err, &recordEr):
		return "the upstream host did not speak TLS"
	case errors.As(err, &dnsErr):
		return "the upstream host name could not be resolved"
	case errors.Is(err, context.Canceled):
		return "the caller went away"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "the upstream host did not answer in time"
	}
	return "the upstream request failed"
}

// flusher sends every write on at once, so that a streamed answer stays a stream.
type flusher struct{ w http.ResponseWriter }

func (f flusher) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if fl, ok := f.w.(http.Flusher); ok {
		fl.Flush()
	}
	return n, err
}
