package broker

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/ipc"
	"claimtag/internal/match"
	"claimtag/internal/scrub"
	"claimtag/internal/vault"
)

// A gate stands between an AI tool and an AI service. The tool is given
// http://127.0.0.1:<port>/gate/<name> in place of the service's address. What
// it sends there goes on to the service over HTTPS, with every original the
// vault knows replaced by its mask in the body, and what looks like a secret
// by a note (package scrub). The tool's own key for the service passes through
// in its header: it is the tool's, not the vault's, and it is never stored or
// logged.
//
// A hook sees what the AI tool shows it. A gate sees all that the tool sends:
// also what was typed as a side question, the output of a command that failed,
// a file the tool read by itself. It does not put an original in anywhere, so
// it needs no approval the way a binding does. Where it sends things is fixed
// when the service starts, and no request can change that.

// GateSpec names one gate: what is sent to /gate/<Name>/... goes to
// <Upstream>/...
type GateSpec struct {
	Name string
	// Upstream is "https://host" or "https://host:port". Clear text
	// ("http://") is taken for an address on this machine only, where a
	// model that runs locally listens.
	Upstream string
	// Given says that an option of the service named this gate.
	Given bool
}

// The services a gate exists for without an option. Each host is the one the
// service's own documentation gives for its API (docs/GATE.md lists the
// pages). A service that is not here is named with the option
// --gate NAME=https://HOST.
var builtinGates = []GateSpec{
	{Name: "anthropic", Upstream: "https://api.anthropic.com"},
	{Name: "cerebras", Upstream: "https://api.cerebras.ai"},
	{Name: "chatgpt", Upstream: "https://chatgpt.com"},                    // where Codex goes when it is signed in with ChatGPT
	{Name: "codeassist", Upstream: "https://cloudcode-pa.googleapis.com"}, // where Gemini CLI goes when it is signed in with Google
	{Name: "cohere", Upstream: "https://api.cohere.ai"},
	{Name: "deepseek", Upstream: "https://api.deepseek.com"},
	{Name: "fireworks", Upstream: "https://api.fireworks.ai"},
	{Name: "gemini", Upstream: "https://generativelanguage.googleapis.com"},
	{Name: "groq", Upstream: "https://api.groq.com"},
	{Name: "huggingface", Upstream: "https://router.huggingface.co"},
	{Name: "mistral", Upstream: "https://api.mistral.ai"},
	{Name: "moonshot", Upstream: "https://api.moonshot.ai"},
	{Name: "nvidia", Upstream: "https://integrate.api.nvidia.com"},
	{Name: "openai", Upstream: "https://api.openai.com"},
	{Name: "openrouter", Upstream: "https://openrouter.ai"},
	{Name: "perplexity", Upstream: "https://api.perplexity.ai"},
	{Name: "qwen", Upstream: "https://dashscope-intl.aliyuncs.com"},
	{Name: "together", Upstream: "https://api.together.ai"},
	{Name: "xai", Upstream: "https://api.grok.com"},
	{Name: "zai", Upstream: "https://api.z.ai"},
}

// BuiltinGates returns the gates that exist without an option.
func BuiltinGates() []GateSpec { return append([]GateSpec(nil), builtinGates...) }

var gateNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// ParseGate reads "NAME=https://HOST", the form of the service's option.
func ParseGate(text string) (GateSpec, error) {
	name, upstream, found := strings.Cut(text, "=")
	if !found {
		return GateSpec{}, errors.New("a gate is written NAME=https://HOST")
	}
	spec := GateSpec{Name: strings.TrimSpace(name), Upstream: strings.TrimSpace(upstream), Given: true}
	if _, err := newGate(spec); err != nil {
		return GateSpec{}, err
	}
	return spec, nil
}

// MergeGates returns the built-in gates with the given ones added. A given
// gate takes the place of a built-in one of the same name.
func MergeGates(builtin bool, given []GateSpec) []GateSpec {
	byName := map[string]GateSpec{}
	if builtin {
		for _, g := range builtinGates {
			byName[g.Name] = g
		}
	}
	for _, g := range given {
		g.Given = true
		byName[g.Name] = g
	}
	out := make([]GateSpec, 0, len(byName))
	for _, g := range byName {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

type gate struct {
	name   string
	scheme string
	host   string // host or host:port, lower case
	// local: the owner wrote an address of this machine or of a private
	// network into the option. Only then may the connection go to one.
	local bool
	given bool
}

func newGate(spec GateSpec) (*gate, error) {
	if !gateNameRE.MatchString(spec.Name) {
		return nil, fmt.Errorf("the gate's name %q is not 1 to 32 lower-case letters, digits or '-'", spec.Name)
	}
	u, err := url.Parse(spec.Upstream)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return nil, fmt.Errorf("the gate %s needs an address such as https://api.example.com", spec.Name)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || u.Opaque != "" {
		return nil, fmt.Errorf("the gate %s takes a host only (https://HOST or https://HOST:PORT): a path belongs in the address the tool is given, after /gate/%s", spec.Name, spec.Name)
	}
	g := &gate{name: spec.Name, scheme: strings.ToLower(u.Scheme), host: strings.ToLower(u.Host), given: spec.Given}
	g.local = literalPrivate(g.host)
	switch g.scheme {
	case "https":
	case "http":
		if !literalLoopback(g.host) {
			return nil, fmt.Errorf("the gate %s: clear text (http://) is taken for an address on this machine only, such as http://127.0.0.1:11434; a service on the network needs https://", spec.Name)
		}
	default:
		return nil, fmt.Errorf("the gate %s needs an https:// address", spec.Name)
	}
	return g, nil
}

// literalLoopback reports whether hostport names this machine in so many
// words: localhost, or a loopback address.
func literalLoopback(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (g *gate) upstream() string { return g.scheme + "://" + g.host }

const (
	gatePrefix = "/" + vault.GateAlias + "/"
	// gateScans is how many bodies are searched at one time. A search holds
	// the body twice, and more for what it decodes.
	gateScans = 8
	// gateWait is how long a service may take to begin its answer. A model
	// that thinks first, and does not stream, takes many minutes.
	gateWait = 20 * time.Minute
)

// gateLimit is the largest request body a gate reads, compressed or not.
// The services themselves take no more. Tests lower it.
var gateLimit = 32 << 20

// isGatePath reports whether a request is for a gate and not for a binding.
func isGatePath(path string) bool {
	return path == "/"+vault.GateAlias || strings.HasPrefix(path, gatePrefix)
}

// setGates checks and keeps the gates, and tells the service for status.
func (b *Broker) setGates(cfg Config) error {
	specs := cfg.Gates
	b.gates = map[string]*gate{}
	b.scrubber = &scrub.Scrubber{Known: b.srv.MaskBytes, KnownOnly: cfg.GateKnownOnly, Personal: cfg.GatePersonal, IsMask: func(value string) bool {
		v := b.srv.Vault()
		if v == nil {
			return false
		}
		_, known := v.ByMask(value)
		return known
	}}
	// Without a key from the vault nothing of the vault goes out, so a program
	// that an AI tool started may be the one that listens on this machine. With
	// a key the same holds as for a binding.
	pair := func(agentListeners bool) clientPair {
		return clientPair{public: b.client(cfg.RootCAs, false, agentListeners, gateWait), private: b.client(cfg.RootCAs, true, agentListeners, gateWait)}
	}
	b.gatePlain, b.gateKeyed = pair(true), pair(b.srv.AgentListenersAllowed())
	var list []ipc.Gate
	for _, spec := range specs {
		g, err := newGate(spec)
		if err != nil {
			return err
		}
		if _, twice := b.gates[g.name]; twice {
			return fmt.Errorf("the gate %s is named twice", g.name)
		}
		b.gates[g.name] = g
		list = append(list, ipc.Gate{Name: g.name, URL: "http://" + b.addr + gatePrefix + g.name, Upstream: g.upstream(), Given: g.given})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	b.gateSlots = make(chan struct{}, gateScans)
	b.gateKeys, b.gateWeb = cfg.GateKeys, cfg.GateWeb
	b.srv.SetGates(list, b.gateKeys, b.gateWeb)
	return nil
}

// gateTo returns the gate that leads to a host, or nil.
func (b *Broker) gateTo(scheme, host string) *gate {
	for _, g := range b.gates {
		if g.scheme == scheme && strings.EqualFold(g.host, host) {
			return g
		}
	}
	return nil
}

// serveGate handles one request to a gate and writes one audit entry for it.
func (b *Broker) serveGate(w http.ResponseWriter, r *http.Request, info peerInfo) {
	entry := audit.Entry{Op: "gate", Received: audit.GotNothing}
	peer := info.peer
	entry.Caller = &peer

	if p := r.URL.EscapedPath(); (p == "/"+vault.GateAlias || p == gatePrefix) && r.Method == http.MethodGet && b.admit(r, info) == nil {
		b.listGates(w, r)
		return
	}
	ref := b.gate(w, r, &entry, info)
	if ref == nil {
		return // the entry was written when the request went out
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
	writeGateError(w, ref.status, ref.reason)
}

// Ways is what the broker says about itself at /gate: where its gates lead and
// what the bindings are called. That is no secret, and a program that has
// nothing but the broker's socket (one in a container) cannot ask the vault.
type Ways struct {
	Gates    []ipc.Gate `json:"gates"`
	Bindings []string   `json:"bindings"`
	Locked   bool       `json:"locked"`
}

func (b *Broker) listGates(w http.ResponseWriter, r *http.Request) {
	ways := Ways{Gates: []ipc.Gate{}, Bindings: []string{}, Locked: true}
	for _, g := range b.gates {
		ways.Gates = append(ways.Gates, ipc.Gate{Name: g.name, URL: "http://" + b.self(r) + gatePrefix + g.name, Upstream: g.upstream(), Given: g.given})
	}
	sort.Slice(ways.Gates, func(i, j int) bool { return ways.Gates[i].Name < ways.Gates[j].Name })
	if v := b.srv.Vault(); v != nil && !v.Locked() {
		ways.Locked = false
		for _, m := range v.List() {
			if m.Binding != nil && m.Binding.Scheme != vault.SchemePostgres {
				ways.Bindings = append(ways.Bindings, m.Binding.Alias)
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ways)
}

// writeGateError answers in the form that the AI services use for their own
// errors, so that a tool shows the sentence to its user.
func writeGateError(w http.ResponseWriter, status int, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Claimtag-Refused", "1")
	if status < 500 {
		// The same request would be refused again. The libraries of Anthropic
		// and OpenAI go by this header; others go by the number.
		w.Header().Set("X-Should-Retry", "false")
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"type":  "error",
		"error": map[string]any{"type": "claimtag_gate", "message": "claimtag gate: " + reason, "code": status},
	})
}

func (b *Broker) gate(w http.ResponseWriter, r *http.Request, entry *audit.Entry, info peerInfo) *refusal {
	// 1. Who is asking, and is this a request made for the broker.
	if ref := b.admit(r, info); ref != nil {
		return ref
	}

	// 2. Which gate. The name is read from the path as it was sent, so that
	// nothing encoded can pose as one, and what follows the name is passed
	// on as it was sent.
	escaped := r.URL.EscapedPath()
	if !strings.HasPrefix(escaped, gatePrefix) {
		return refused(http.StatusNotFound, "a gate is called at http://"+b.self(r)+gatePrefix+"NAME/...; 'claimtag status --gates' lists the names")
	}
	name, _, _ := strings.Cut(escaped[len(gatePrefix):], "/")
	g := b.gates[name]
	if g == nil {
		// The name is the caller's text and is not repeated.
		return refused(http.StatusNotFound, "there is no gate of that name; 'claimtag status --gates' lists them")
	}
	prefix := gatePrefix + name
	if !strings.HasPrefix(r.URL.Path, prefix) {
		return refused(http.StatusBadRequest, "the path could not be read")
	}
	rest, escapedRest := r.URL.Path[len(prefix):], escaped[len(prefix):]
	if rest == "" {
		rest, escapedRest = "/", "/"
	}
	entry.Dest = &audit.Dest{Alias: g.name, Host: g.host, Method: r.Method}

	if r.Header.Get("Upgrade") != "" {
		// Codex tries a WebSocket first. This status, and no other, makes it
		// go on with ordinary requests at once (seen with Codex 0.164.0).
		return refused(http.StatusUpgradeRequired, "a gate passes on requests and their answers; a connection that changes to another protocol (WebSocket) is not passed on")
	}

	// 3. The vault. A gate that cannot look must not pass anything on.
	if v := b.srv.Vault(); v == nil || v.Locked() {
		return refused(http.StatusLocked, vaultLocked)
	}

	// 4. What is around the body. Nothing can be replaced there: a mask in an
	// address leads nowhere. The one exception is the tool's own key, when the
	// tool has only its mask.
	if ref := b.gateHead(g, r, escapedRest); ref != nil {
		return ref
	}
	key, ref := b.gateKey(g, r, rest)
	if ref != nil {
		return ref
	}
	if (b.gateKeys == KeysVault || b.gateKeys == KeysUsual && info.socket) && otherKey(r, key) {
		why := "this service's gates take the tool's key from the vault only (claimtagd --gate-keys vault), and the request shows another one. Give the tool the mask of a secret that is bound to " + g.host
		if b.gateKeys == KeysUsual {
			why = "for a program in a container the gates take the key from the vault only, and the request shows another one, which could be anybody's. Give the container the mask of a secret that is bound to " + g.host
		}
		return refused(http.StatusForbidden, why)
	}

	// 5. The body, whole, and searched.
	select {
	case b.gateSlots <- struct{}{}:
	case <-r.Context().Done():
		return &refusal{reason: "the caller went away", failed: true}
	}
	clean, size, ref := b.gateBody(w, r)
	<-b.gateSlots
	if ref != nil {
		return ref
	}
	entry.SecretIDs = hitIDs(clean.Known)
	if b.gateWeb == WebOff || b.gateWeb == WebUsual && info.socket {
		if what := scrub.Outside(clean.Body, g.host, rest); what != "" {
			why := "this service's gates pass nothing on that has the AI service go out by itself (claimtagd --gate-web off)"
			if b.gateWeb == WebUsual {
				why = "for a program in a container the gates pass nothing on that has the AI service go out by itself: it could carry text to anybody"
			}
			return refused(http.StatusForbidden, why+". This request has "+what)
		}
	}

	// 6. The outgoing request: the same method, path, query and headers, to
	// the gate's host and to no other.
	target := url.URL{Scheme: g.scheme, Host: g.host, Path: rest, RawPath: escapedRest, RawQuery: r.URL.RawQuery}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), bytes.NewReader(clean.Body))
	if err != nil {
		return refused(http.StatusBadRequest, "the request could not be built")
	}
	out.Header = r.Header.Clone()
	stripHop(out.Header)
	// The body goes on as plain bytes of a known length.
	out.Header.Del("Content-Length")
	out.Header.Del("Content-Encoding")
	out.Header.Del("Expect")
	if key != nil {
		if ref := putIn(b.srv.Vault(), key, out.Header); ref != nil {
			return ref
		}
		entry.SecretIDs = append(entry.SecretIDs, key.ID)
	}

	clients := b.gatePlain
	if key != nil {
		clients = b.gateKeyed
	}
	resp, err := clients.to(g.local).Do(out)
	if err != nil {
		return &refusal{status: http.StatusBadGateway, reason: upstreamError(err), failed: true}
	}
	defer resp.Body.Close()
	entry.Dest.Status = resp.StatusCode
	b.srv.Touch()
	if resp.StatusCode < 200 || resp.StatusCode > 999 {
		return &refusal{status: http.StatusBadGateway, reason: fmt.Sprintf("the service answered with status %d, which cannot be passed on", resp.StatusCode), failed: true}
	}
	stripHop(resp.Header)
	// A redirect is followed by the tool, not by the gate. One that leads
	// back to the same service is turned to the gate's own address, so that
	// the tool comes this way again. One that leads elsewhere is not passed
	// on: the tool would send its request there itself, with nothing
	// replaced.
	if loc := resp.Header.Get("Location"); loc != "" && resp.StatusCode >= 300 && resp.StatusCode < 400 {
		to, err := target.Parse(loc)
		if err != nil || !strings.EqualFold(to.Scheme, g.scheme) || !strings.EqualFold(to.Host, g.host) {
			return &refusal{status: http.StatusBadGateway, reason: "the service answered with a redirect to another host. It is not passed on: the tool would send its request there directly, past the gate", failed: true}
		}
		back := url.URL{Scheme: "http", Host: b.self(r), Path: prefix + to.Path, RawQuery: to.RawQuery, Fragment: to.Fragment}
		if to.RawPath != "" {
			back.RawPath = prefix + to.RawPath
		}
		resp.Header.Set("Location", back.String())
	}

	// The log is written now and not at the answer's end: an answer may be
	// a stream that runs for minutes.
	entry.Result, entry.Received = audit.OK, audit.GotUpstream
	entry.Reason = fmt.Sprintf("nothing taken out of a request of %d bytes", size)
	if clean.Changed() > 0 {
		entry.Reason = fmt.Sprintf("taken out of a request of %d bytes: %d original(s), %d value(s) that look like secrets", size, len(clean.Known), len(clean.Hidden))
	}
	if key != nil {
		entry.Reason += "; the tool's key came from the vault"
	}
	b.srv.Audit().Write(*entry)

	// 7. The answer, as it comes. Nothing in it is read or changed, unless an
	// original of the vault went out with the request.
	if n := clean.Changed(); n > 0 {
		w.Header().Set("X-Claimtag-Masked", fmt.Sprint(n))
	}
	if key != nil {
		after := *entry
		after.Reason = ""
		if ref := b.maskedAnswer(w, resp, &after); ref != nil {
			return ref
		}
		if after.Reason != "" {
			b.srv.Audit().Write(after)
		}
		return nil
	}
	for name, vals := range resp.Header {
		w.Header()[name] = vals
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(flusher{w}, resp.Body)
	return nil
}

const vaultLocked = "the vault is locked, so nothing can be checked and nothing was sent. Run 'claimtag unlock' and send the request again"

// ownKey are the headers in which a tool shows its own key to the service, and
// the name under which Google takes it in the query.
var ownKey = map[string]bool{"Authorization": true, "X-Api-Key": true, "Api-Key": true, "X-Goog-Api-Key": true, "Cookie": true}

// gateKey returns the secret whose mask the tool sent as its own key, or nil
// when the tool has a key of its own. The mask is worth what the owner has
// approved: the secret has to be bound to this service.
func (b *Broker) gateKey(g *gate, r *http.Request, path string) (*vault.Meta, *refusal) {
	v := b.srv.Vault()
	if _, known := v.ByMask(r.URL.Query().Get("key")); known {
		return nil, refused(http.StatusForbidden, "the tool sent a mask as its key in the address, where the original is not put in. Set the tool to send its key in a header")
	}
	for name := range ownKey {
		for _, value := range r.Header.Values(name) {
			token := strings.TrimSpace(value)
			if _, after, found := strings.Cut(token, " "); found {
				token = strings.TrimSpace(after)
			}
			found, known := v.ByMask(token)
			if !known {
				continue
			}
			meta := &found
			bd := meta.Binding
			if bd == nil || bd.Scheme != g.scheme || !strings.EqualFold(bd.Host, g.host) || http.CanonicalHeaderKey(bd.Header) != name {
				return nil, refused(http.StatusForbidden, "the tool sent a mask as its key in the header "+name+", and the secret behind it is not bound to that header of "+g.host+". 'claimtag bind' lets it go there")
			}
			if ref := twoWays(r.URL); ref != nil {
				return nil, ref
			}
			if ref := bindingAllows(bd, r, path); ref != nil {
				return nil, ref
			}
			if ref := holdsMask(v, meta, r.Header); ref != nil {
				return nil, ref
			}
			return meta, nil
		}
	}
	return nil, nil
}

// otherKey reports whether a request shows a key beside the one that the gate
// puts in, or in place of it. A request without any key passes: it reaches
// nobody's account.
func otherKey(r *http.Request, key *vault.Meta) bool {
	for name, values := range r.Header {
		if key != nil && name == http.CanonicalHeaderKey(key.Binding.Header) || name == "Idempotency-Key" {
			continue // the one from the vault; a number that a library makes up for a request
		}
		if (ownKey[name] || namesKey(name)) && strings.Join(values, "") != "" {
			return true
		}
	}
	for name, values := range r.URL.Query() {
		if namesKey(name) && strings.Join(values, "") != "" {
			return true
		}
	}
	// A bundle of whole requests, each with headers of its own (Google's
	// batch addresses take one).
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return strings.HasPrefix(kind, "multipart/") && kind != "multipart/form-data"
}

func namesKey(name string) bool {
	name = strings.ToLower(name)
	for _, part := range []string{"key", "auth", "token", "secret", "cookie", "credential", "signature"} {
		if strings.Contains(name, part) {
			return true
		}
	}
	return false
}

// gateHead looks for originals in the address and in the headers.
func (b *Broker) gateHead(g *gate, r *http.Request, path string) *refusal {
	query := r.URL.Query()
	keys := append([]string(nil), query["key"]...)
	query.Del("key")
	look := []string{path, query.Encode()}
	for name, values := range r.Header {
		if ownKey[name] {
			keys = append(keys, values...)
		} else {
			look = append(look, values...)
		}
	}
	for _, text := range look {
		_, hits, open := b.srv.MaskBytes([]byte(text))
		if !open {
			return refused(http.StatusLocked, vaultLocked)
		}
		if len(hits) > 0 {
			return refused(http.StatusUnprocessableEntity, "the address or a header of the request holds an original of the vault; nothing was sent")
		}
	}
	// Where a tool shows its own key an original may stand: the key can be in
	// the vault and in the tool's settings as well. One that is bound to
	// another place has no business here.
	bound := map[string]*vault.Binding{}
	if v := b.srv.Vault(); v != nil {
		for _, m := range v.List() {
			bound[m.ID] = m.Binding
		}
	}
	for _, text := range keys {
		_, hits, open := b.srv.MaskBytes([]byte(text))
		if !open {
			return refused(http.StatusLocked, vaultLocked)
		}
		for _, hit := range hits {
			if bd := bound[hit.ID]; bd != nil && (bd.Scheme != g.scheme || !strings.EqualFold(bd.Host, g.host)) {
				return refused(http.StatusUnprocessableEntity, "the request shows an original of the vault as its key, and that secret is bound to another host; nothing was sent")
			}
		}
	}
	return nil
}

// gateBody reads a request's body to its end and takes the secrets out of it.
// It says how long the body was.
func (b *Broker) gateBody(w http.ResponseWriter, r *http.Request) (scrub.Result, int, *refusal) {
	no := func(status int, reason string) (scrub.Result, int, *refusal) {
		return scrub.Result{}, 0, refused(status, reason)
	}
	tooLarge := fmt.Sprintf("the request is larger than %d MiB, which is more than a gate reads; nothing was sent", gateLimit>>20)
	zipped := false
	for _, enc := range r.Header.Values("Content-Encoding") {
		for _, e := range strings.Split(enc, ",") {
			switch strings.ToLower(strings.TrimSpace(e)) {
			case "", "identity":
			case "gzip", "x-gzip":
				if zipped {
					return no(http.StatusUnsupportedMediaType, "the request is compressed twice; a gate reads plain bodies and gzip")
				}
				zipped = true
			default:
				return no(http.StatusUnsupportedMediaType, "the request is compressed in a way that a gate cannot read, so it cannot be checked. Send it plain or with gzip")
			}
		}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(gateLimit)))
	var over *http.MaxBytesError
	switch {
	case errors.As(err, &over):
		return no(http.StatusRequestEntityTooLarge, tooLarge)
	case err != nil:
		return scrub.Result{}, 0, &refusal{status: http.StatusBadRequest, reason: "the request ended before its body was complete", failed: true}
	}
	if zipped {
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err == nil {
			body, err = io.ReadAll(io.LimitReader(zr, int64(gateLimit)+1))
		}
		if err != nil {
			return no(http.StatusBadRequest, "the request says it is gzip and is not")
		}
		if len(body) > gateLimit {
			return no(http.StatusRequestEntityTooLarge, tooLarge)
		}
	}
	res, err := b.scrubber.Body(body, r.Header.Get("Content-Type"))
	switch {
	case errors.Is(err, scrub.ErrLocked):
		return no(http.StatusLocked, vaultLocked)
	case errors.Is(err, scrub.ErrNotJSON):
		return no(http.StatusBadRequest, err.Error()+"; nothing was sent")
	case err != nil:
		return no(http.StatusUnprocessableEntity, err.Error()+"; nothing was sent")
	}
	return res, len(body), nil
}

// hitIDs returns the secrets that were replaced, each once.
func hitIDs(hits []match.Hit) []string {
	var ids []string
	seen := map[string]bool{}
	for _, h := range hits {
		if !seen[h.ID] {
			seen[h.ID] = true
			ids = append(ids, h.ID)
		}
	}
	return ids
}
