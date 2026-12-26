// claimtagd is the vault service. It holds the originals and is the only
// program that ever does.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"os/user"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"claimtag/internal/buildinfo"
	"claimtag/internal/daemon"
	"claimtag/internal/paths"
	"claimtag/internal/tpm"
)

func orNone(s string) string {
	if s == "" {
		return "none on this system"
	}
	return s
}

// stray looks at what is left of the command line after the options. It
// finds the first word that is not understood, or says that the version
// was asked for, which the word "version" alone does.
func stray(rest []string) (word string, found, version bool) {
	switch {
	case len(rest) == 0:
		return "", false, false
	case rest[0] != "version":
		return rest[0], true, false
	case len(rest) > 1:
		return rest[1], true, false
	}
	return "", false, true
}

func main() {
	p := paths.Resolve()
	fs := flag.NewFlagSet("claimtagd", flag.ExitOnError)
	fs.StringVar(&p.Socket, "socket", p.Socket, "path of the Unix socket")
	fs.StringVar(&p.Vault, "vault", p.Vault, "path of the vault file")
	fs.StringVar(&p.Audit, "audit", p.Audit, "path of the audit log")
	idle := fs.Duration("idle", 30*time.Minute, "lock the vault after this long without use; 0 never locks")
	var ex extras
	fs.StringVar(&ex.broker, "broker", "127.0.0.1:0", "loopback address of the broker; port 0 picks a free one; 'off' disables it")
	fs.StringVar(&ex.brokerSocket, "broker-socket", "auto", "path of a socket on which the broker answers as well, for a container that has no network; 'auto' makes share/broker.sock next to the vault's socket (not on Windows); 'off' disables it")
	fs.Var(&ex.gates, "gate", "`NAME=https://HOST` adds a gate to an AI service, or gives a known one another address; may be given several times. 'off' closes the gates that nobody named")
	fs.StringVar(&ex.gateKeys, "gate-keys", "", "whose keys the gates pass on. `vault`: none but the vault's, so that nothing can go to another account at the service. 'any': any key. Without this option a tool may show a key of its own, and one in a container may not")
	fs.StringVar(&ex.gateWeb, "gate-web", "", "whether the gates pass on a request that has the AI service go out by itself: search the web, open an address, call a server that the request names. `on` or 'off'. Without this option they do, and not for a tool in a container")
	fs.StringVar(&ex.pg, "pg-broker", "127.0.0.1:0", "loopback address of the PostgreSQL broker; port 0 picks a free one; 'off' disables it")
	owner := fs.String("owner", "", "answer this user (a name or a user id) instead of the user the service runs as")
	ownerFile := fs.String("owner-file", "", "read the owner from this file; used by the packaged service")
	fs.Bool("foreground", true, "run in the foreground (the only mode)")
	background := fs.Bool("background", false, "Windows: let go of the console window; used when the service starts at sign-in")
	chip := fs.String("tpm-device", "", "where the machine's security chip is found (default "+orNone(tpm.DefaultDevice)+"); 'unix:PATH' is the socket of a software chip, for tests")
	agentCallers := fs.String("agent-callers", "refuse", "'refuse' or 'allow' what is for the owner alone (creating the vault, seeing an original, approving a destination, removing a secret, changing what opens the vault) when the request comes from a program that an AI tool started; the passphrase is asked for either way")
	agentListeners := fs.String("agent-listeners", "refuse", "'refuse' or 'allow' a destination on this machine (http://127.0.0.1:PORT, a local database) when the program that listens there was started by an AI tool: whoever listens on the port receives the original")
	version := fs.Bool("version", false, "print the version and exit")
	fs.Parse(os.Args[1:])
	// The service takes options only. A word such as "version" or "status"
	// must not be passed over in silence: the service would start, with its
	// usual files, for somebody who asked a question.
	word, found, asked := stray(fs.Args())
	if found {
		fmt.Fprintf(os.Stderr, "claimtagd: %q is not understood. The service takes options only (claimtagd --help); the commands are in the program claimtag.\n", word)
		os.Exit(2)
	}
	if *version || asked {
		fmt.Println("claimtagd", daemon.Version)
		if commit := buildinfo.Commit(); commit != "" {
			fmt.Println(commit)
		}
		return
	}
	var ownerUID *int
	var err error
	switch {
	case (*owner != "" || *ownerFile != "") && runtime.GOOS != "linux":
		err = fmt.Errorf("--owner and --owner-file are for the packaged Linux service; on this system the service answers the user who runs it")
	case os.Geteuid() == 0:
		err = fmt.Errorf("refusing to run as root; the packaged service runs as the user claimtag")
	default:
		ownerUID, err = resolveOwner(*owner, *ownerFile)
	}
	if err == nil && *background {
		detach()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "claimtagd:", err)
		os.Exit(1)
	}
	if err == nil && *agentCallers != "refuse" && *agentCallers != "allow" {
		fmt.Fprintln(os.Stderr, "claimtagd: --agent-callers is 'refuse' or 'allow'")
		os.Exit(1)
	}
	if err == nil && *agentListeners != "refuse" && *agentListeners != "allow" {
		fmt.Fprintln(os.Stderr, "claimtagd: --agent-listeners is 'refuse' or 'allow'")
		os.Exit(1)
	}
	if err := run(p, *idle, &ex, ownerUID, *agentCallers == "allow", *agentListeners == "allow", *chip); err != nil {
		fmt.Fprintln(os.Stderr, "claimtagd:", err)
		os.Exit(1)
	}
}

// resolveOwner turns the owner's name or user id into a user id. Nil means
// the user the service runs as.
func resolveOwner(owner, file string) (*int, error) {
	if owner == "" && file != "" {
		name, err := paths.OwnerInFile(file)
		switch {
		case errors.Is(err, os.ErrNotExist) || err == nil && name == "":
			return nil, fmt.Errorf("no owner is set: write the owner's user name into %s", file)
		case err != nil:
			return nil, err
		}
		owner = name
	}
	if owner == "" {
		return nil, nil
	}
	uid, err := strconv.Atoi(owner)
	if err != nil {
		u, lerr := user.Lookup(owner)
		if lerr != nil {
			return nil, fmt.Errorf("the owner %q is not a user on this machine", owner)
		}
		if uid, err = strconv.Atoi(u.Uid); err != nil {
			// Windows knows its users by other marks than a number.
			return nil, errors.New("an owner can be named only on Linux and macOS: on this system the service answers the user who runs it")
		}
	}
	if uid <= 0 {
		return nil, fmt.Errorf("the owner cannot be root")
	}
	return &uid, nil
}

func run(p paths.Paths, idle time.Duration, ex *extras, owner *int, allowAgentCallers, allowAgentListeners bool, chip string) error {
	if err := daemon.Harden(); err != nil {
		return err
	}
	srv, err := daemon.New(daemon.Config{Paths: p, Idle: idle, Owner: owner, AllowAgentCallers: allowAgentCallers,
		AllowAgentListeners: allowAgentListeners, Chip: chip})
	if err != nil {
		return err
	}
	if err := startExtras(srv, ex, p.Socket); err != nil {
		srv.Close()
		return err
	}
	if err := srv.Listen(); err != nil {
		srv.Close()
		return err
	}
	fmt.Fprintf(os.Stderr, "claimtagd %s listening on %s\n", daemon.Version, p.Socket)
	ready()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- srv.Serve() }()
	select {
	case <-sig:
		fmt.Fprintln(os.Stderr, "claimtagd: stopping, the vault is locked")
		stopExtras()
		srv.Close()
		return nil
	case err := <-done:
		stopExtras()
		srv.Close()
		return err
	}
}
