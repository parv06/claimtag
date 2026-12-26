package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"strings"

	"claimtag/internal/ipc"
	"claimtag/internal/secmem"
	"claimtag/internal/vault"
)

func init() {
	register("bind", "bind NAME --alias A --host H (--path /P --header HDR | --scheme postgres)", "say where the broker may send a secret (see 'claimtag bind --help')", cmdBind)
	register("run", "run [--gate | --isolated] [--mask NAME] -- COMMAND", "start a command with the broker's addresses in its environment; with --gate also an AI tool, so that all it sends is cleaned; with --isolated in a container without a network", cmdRun)
}

const bindHelp = `usage: claimtag bind NAME --alias A --host H --path /P --header HDR [options]
       claimtag bind NAME --alias A --host H --scheme postgres [--database D] [--user U]
       claimtag bind NAME --clear

A binding is the one place the broker may send the original of NAME. It is
your approval of that place, so this command asks for the passphrase again
(--passphrase-fd N reads it from a file descriptor), and the vault refuses it
from a program that an AI tool started: run it in a terminal of your own.

  --alias A            first part of the broker URL: http://127.0.0.1:PORT/A/...
  --host H             exact host name, with an optional port; no wildcard
  --path /P            requests must lie under this path
  --header HDR         the header that carries the key, for example Authorization
  --header-scheme S    word in front of the key, for example Bearer
  --methods GET,POST   allowed methods (default GET,POST)
  --scheme https       http is accepted only for a loopback address
  --allow-private      let a public host name resolve to a private address
  --clear              remove the binding

Your app then sends the mask in that header to the broker URL.

For a PostgreSQL password (--scheme postgres):

  --host H             the database server, with an optional port (default 5432)
  --database D         the only database a connection may open (default: any)
  --user U             the only user a connection may log in as (default: any)
  --tls off            connect without TLS; accepted only for a loopback address

Your app then connects to the broker's address in place of the server's, and
gives the mask as its password. The broker logs in to the server with the
original, over TLS with the usual certificate checks.`

func cmdBind(args []string) error {
	fs := flag.NewFlagSet("bind", flag.ContinueOnError)
	var b vault.Binding
	fs.StringVar(&b.Alias, "alias", "", "")
	fs.StringVar(&b.Host, "host", "", "")
	fs.StringVar(&b.Scheme, "scheme", "https", "")
	fs.StringVar(&b.PathPrefix, "path", "", "")
	fs.StringVar(&b.Header, "header", "", "")
	fs.StringVar(&b.HeaderScheme, "header-scheme", "", "")
	fs.BoolVar(&b.AllowPrivate, "allow-private", false, "")
	fs.StringVar(&b.Database, "database", "", "")
	fs.StringVar(&b.User, "user", "", "")
	fs.StringVar(&b.TLS, "tls", "", "")
	methods := fs.String("methods", "GET,POST", "")
	fd := passFlag(fs)
	clear := fs.Bool("clear", false, "")
	help := fs.Bool("help", false, "")
	names, err := parse(fs, args)
	if err != nil || *help || len(names) != 1 {
		fmt.Fprintln(os.Stderr, bindHelp)
		if *help {
			return nil
		}
		return errors.New("bind needs one NAME")
	}
	req := &ipc.Request{Op: ipc.OpBind, Name: names[0]}
	if !*clear && b.Scheme == vault.SchemePostgres {
		if b.Alias == "" || b.Host == "" {
			return errors.New("--alias and --host are needed (see 'claimtag bind --help')")
		}
		req.Binding = &b
	} else if !*clear {
		if b.Alias == "" || b.Host == "" || b.PathPrefix == "" || b.Header == "" {
			return errors.New("--alias, --host, --path and --header are all needed (see 'claimtag bind --help')")
		}
		b.Methods = strings.Split(*methods, ",")
		req.Binding = &b
	}
	// A binding is your approval of a destination. The vault asks for the
	// passphrase again, so that a program that merely runs as you cannot
	// give that approval in your place.
	what := "Passphrase, again, to take the binding off " + names[0] + ": "
	if req.Binding != nil {
		if err := req.Binding.Validate(); err != nil {
			return err
		}
		what = "Passphrase, again, to let " + names[0] + " be sent to " + req.Binding.Host + ": "
	}
	pass, err := readPassphrase(what, *fd)
	if err != nil {
		return err
	}
	defer secmem.Wipe(pass)
	req.Passphrase = pass
	resp, err := call(req)
	if err != nil {
		return err
	}
	if resp.Secret.Binding == nil {
		fmt.Printf("%s: binding removed\n", resp.Secret.Name)
		return nil
	}
	fmt.Printf("%s: %s\n", resp.Secret.Name, bindingText(resp.Secret.Binding))
	if resp.Secret.Binding.Scheme == vault.SchemePostgres {
		if st, err := call(&ipc.Request{Op: ipc.OpStatus}); err == nil && st.Status.PGBroker != "" {
			host, port, _ := net.SplitHostPort(st.Status.PGBroker)
			fmt.Printf("connect to host %s, port %s, with the mask as the password\n", host, port)
			fmt.Println("the port changes when the service restarts; 'claimtag run -- <command>' puts it in CLAIMTAG_PGHOST and CLAIMTAG_PGPORT")
		}
		return nil
	}
	if st, err := call(&ipc.Request{Op: ipc.OpStatus}); err == nil && st.Status.Broker != "" {
		fmt.Printf("call it at http://%s/%s/... with the mask in the header %s\n", st.Status.Broker, resp.Secret.Binding.Alias, resp.Secret.Binding.Header)
	}
	return nil
}

// ways is what a command needs to know about the broker: addresses and names,
// never a secret.
type ways struct {
	broker   string // host:port
	pg       string // host:port of the PostgreSQL broker, or ""
	bindings []string
	gates    []ipc.Gate
	masks    map[string]string // by the secret's name; not known in a container
	socket   string            // the one that a container may have, or ""
}

// askVault asks the vault's service where its brokers are.
func askVault() (*ways, error) {
	st, err := call(&ipc.Request{Op: ipc.OpStatus})
	if err != nil {
		return nil, err
	}
	if st.Status.Broker == "" && st.Status.PGBroker == "" {
		return nil, errors.New("the broker is switched off in this service")
	}
	w := &ways{broker: st.Status.Broker, pg: st.Status.PGBroker, gates: st.Status.Gates, masks: map[string]string{}, socket: st.Status.BrokerSocket}
	list, err := call(&ipc.Request{Op: ipc.OpList})
	if err != nil {
		return nil, err
	}
	for _, s := range list.Secrets {
		w.masks[s.Name] = s.Mask
		if s.Binding != nil && s.Binding.Scheme != vault.SchemePostgres {
			w.bindings = append(w.bindings, s.Binding.Alias)
		}
	}
	return w, nil
}

// env returns the variables 'run' adds.
func (w *ways) env() (env []string) {
	if w.broker != "" {
		env = append(env, "CLAIMTAG_BROKER=http://"+w.broker)
	}
	if host, port, err := net.SplitHostPort(w.pg); err == nil {
		// One address serves every PostgreSQL binding: the mask an app sends
		// as its password says which one is meant.
		env = append(env, "CLAIMTAG_PGHOST="+host, "CLAIMTAG_PGPORT="+port)
	}
	if w.broker != "" {
		for _, alias := range w.bindings {
			env = append(env, "CLAIMTAG_URL_"+varName(alias)+"=http://"+w.broker+"/"+alias)
		}
	}
	return env
}

// varName is an alias or the name of a gate as a part of a variable's name.
func varName(alias string) string {
	return strings.ToUpper(strings.ReplaceAll(alias, "-", "_"))
}

// runEnv is the environment 'run' starts a command with: the one it was
// given, without the variables that 'run' sets itself, and then those. Left
// in, an older CLAIMTAG_BROKER would come first, and the first is the one a
// program reads: the command would talk to an address that somebody else put
// there, or to a broker that is gone. CLAIMTAG_URL_ variables of bindings
// that no longer exist go as well, and so do those of gates.
func runEnv(given, extra []string, foldCase bool) []string {
	name := func(entry string) string {
		n, _, _ := strings.Cut(entry, "=")
		if foldCase {
			n = strings.ToUpper(n)
		}
		return n
	}
	sets := map[string]bool{"CLAIMTAG_BROKER": true, "CLAIMTAG_PGHOST": true, "CLAIMTAG_PGPORT": true}
	for _, e := range extra {
		sets[name(e)] = true
	}
	out := make([]string, 0, len(given)+len(extra))
	for _, e := range given {
		if n := name(e); !sets[n] && !strings.HasPrefix(n, "CLAIMTAG_URL_") && !strings.HasPrefix(n, "CLAIMTAG_GATE_") {
			out = append(out, e)
		}
	}
	return append(out, extra...)
}
