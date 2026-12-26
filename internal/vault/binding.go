package vault

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strings"
)

var (
	aliasRE  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	headerRE = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
	// A host name or an IPv4 address, or the IPv6 loopback address in
	// brackets. No other IPv6 address is accepted so far.
	hostRE   = regexp.MustCompile(`^([A-Za-z0-9.-]{1,253}|\[::1\])(:[0-9]{1,5})?$`)
	schemeRE = regexp.MustCompile(`^[A-Za-z0-9-]{0,32}$`)
)

// GateAlias is the first part of a path on the broker's address that no
// binding may have: what follows it names a gate to an AI service.
const GateAlias = "gate"

// SchemePostgres marks a binding to a PostgreSQL server instead of an HTTP API.
const SchemePostgres = "postgres"

var pgNameRE = regexp.MustCompile(`^[A-Za-z0-9_.$-]{0,63}$`)

// validatePostgres checks a binding to a database server.
func (b *Binding) validatePostgres(name string) error {
	if len(b.Methods) != 0 || b.PathPrefix != "" || b.Header != "" || b.HeaderScheme != "" {
		return errors.New("a postgres binding has no methods, path or header")
	}
	if !pgNameRE.MatchString(b.Database) || !pgNameRE.MatchString(b.User) {
		return errors.New("a database or user name may contain only letters, digits, '_', '.', '$' and '-'")
	}
	if _, _, err := net.SplitHostPort(b.Host); err != nil {
		b.Host += ":5432"
	}
	ip := net.ParseIP(name)
	loopback := name == "localhost" || (ip != nil && ip.IsLoopback())
	switch b.TLS {
	case "", "verify":
		b.TLS = "verify"
	case "off":
		// Without TLS the password exchange could be read or changed on the
		// way, so this is only for a server on this machine.
		if !loopback {
			return errors.New("--tls off is allowed only for a loopback address")
		}
	default:
		return errors.New("--tls is 'verify' or 'off'")
	}
	return nil
}

var knownMethods = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "OPTIONS": true}

// headers the broker sets itself, or that would change where a request goes.
var forbiddenHeaders = map[string]bool{"host": true, "content-length": true, "transfer-encoding": true,
	"connection": true, "origin": true, "upgrade": true, "te": true, "trailer": true}

// AllowsMethod reports whether the binding lists the HTTP method m.
func (b *Binding) AllowsMethod(m string) bool {
	for _, have := range b.Methods {
		if have == m {
			return true
		}
	}
	return false
}

// Validate checks a binding and puts it into its stored form: methods in upper
// case and sorted, host in lower case.
func (b *Binding) Validate() error {
	if !aliasRE.MatchString(b.Alias) {
		return errors.New("an alias is 1 to 32 lower-case letters, digits or '-'")
	}
	if b.Alias == GateAlias {
		return errors.New("the alias 'gate' is taken: the broker's addresses under /gate/ lead to AI services. Choose another alias")
	}
	b.Scheme = strings.ToLower(b.Scheme)
	b.Host = strings.ToLower(b.Host)
	if !hostRE.MatchString(b.Host) || strings.HasPrefix(b.Host, ".") || strings.Contains(b.Host, "..") {
		return errors.New("the host must be a plain host name, with an optional port: no wildcard, path or user name")
	}
	name := b.Host
	if h, _, err := net.SplitHostPort(b.Host); err == nil {
		name = h
	}
	name = strings.TrimSuffix(strings.TrimPrefix(name, "["), "]")
	if b.Scheme == SchemePostgres {
		return b.validatePostgres(name)
	}
	if b.Database != "" || b.User != "" || b.TLS != "" {
		return errors.New("--database, --user and --tls belong to the scheme postgres")
	}
	switch b.Scheme {
	case "https":
	case "http":
		// Clear text is only for a service on this machine, such as a test server.
		if ip := net.ParseIP(name); !(name == "localhost" || (ip != nil && ip.IsLoopback())) {
			return errors.New("the scheme http is allowed only for a loopback address; use https")
		}
	default:
		return errors.New("the scheme must be https")
	}
	if len(b.Methods) == 0 {
		return errors.New("a binding needs at least one method")
	}
	seen := map[string]bool{}
	var methods []string
	for _, m := range b.Methods {
		m = strings.ToUpper(strings.TrimSpace(m))
		if !knownMethods[m] {
			return fmt.Errorf("unknown method %q", m)
		}
		if !seen[m] {
			seen[m] = true
			methods = append(methods, m)
		}
	}
	sort.Strings(methods)
	b.Methods = methods
	if !strings.HasPrefix(b.PathPrefix, "/") || strings.ContainsAny(b.PathPrefix, "?#\\ ") || strings.Contains(b.PathPrefix, "..") {
		return errors.New("the path prefix must start with '/' and may not contain '..', '?', '#' or spaces")
	}
	if !headerRE.MatchString(b.Header) || forbiddenHeaders[strings.ToLower(b.Header)] {
		return errors.New("that header cannot carry a secret")
	}
	if !schemeRE.MatchString(b.HeaderScheme) {
		return errors.New("the header scheme may contain only letters, digits and '-'")
	}
	return nil
}
