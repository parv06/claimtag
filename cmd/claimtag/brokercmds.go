package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"claimtag/internal/ipc"
	"claimtag/internal/vault"
)

func init() {
	register("bind", "bind NAME --alias A --host H --path /P --header HDR", "say where the broker may send a secret (see 'claimtag bind --help')", cmdBind)
	register("run", "run -- COMMAND [ARGS...]", "start a command with the broker's addresses in its environment", cmdRun)
}

const bindHelp = `usage: claimtag bind NAME --alias A --host H --path /P --header HDR [options]
       claimtag bind NAME --clear

A binding is the one place the broker may send the original of NAME.

  --alias A            first part of the broker URL: http://127.0.0.1:PORT/A/...
  --host H             exact host name, with an optional port; no wildcard
  --path /P            requests must lie under this path
  --header HDR         the header that carries the key, for example Authorization
  --header-scheme S    word in front of the key, for example Bearer
  --methods GET,POST   allowed methods (default GET,POST)
  --scheme https       http is accepted only for a loopback address
  --allow-private      let a public host name resolve to a private address
  --clear              remove the binding

Your app then sends the mask in that header to the broker URL.`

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
	methods := fs.String("methods", "GET,POST", "")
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
	if !*clear {
		if b.Alias == "" || b.Host == "" || b.PathPrefix == "" || b.Header == "" {
			return errors.New("--alias, --host, --path and --header are all needed (see 'claimtag bind --help')")
		}
		b.Methods = strings.Split(*methods, ",")
		req.Binding = &b
	}
	resp, err := call(req)
	if err != nil {
		return err
	}
	if resp.Secret.Binding == nil {
		fmt.Printf("%s: binding removed\n", resp.Secret.Name)
		return nil
	}
	fmt.Printf("%s: %s\n", resp.Secret.Name, bindingText(resp.Secret.Binding))
	if st, err := call(&ipc.Request{Op: ipc.OpStatus}); err == nil && st.Status.Broker != "" {
		fmt.Printf("call it at http://%s/%s/... with the mask in the header %s\n", st.Status.Broker, resp.Secret.Binding.Alias, resp.Secret.Binding.Header)
	}
	return nil
}

// brokerEnv returns the variables 'run' adds. They hold addresses and never a secret.
func brokerEnv() ([]string, error) {
	st, err := call(&ipc.Request{Op: ipc.OpStatus})
	if err != nil {
		return nil, err
	}
	if st.Status.Broker == "" {
		return nil, errors.New("the broker is switched off in this service")
	}
	env := []string{"CLAIMTAG_BROKER=http://" + st.Status.Broker}
	list, err := call(&ipc.Request{Op: ipc.OpList})
	if err != nil {
		return nil, err
	}
	for _, s := range list.Secrets {
		if s.Binding != nil {
			name := strings.ToUpper(strings.ReplaceAll(s.Binding.Alias, "-", "_"))
			env = append(env, "CLAIMTAG_URL_"+name+"=http://"+st.Status.Broker+"/"+s.Binding.Alias)
		}
	}
	return env, nil
}

func cmdRun(args []string) error {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return errors.New("usage: claimtag run -- COMMAND [ARGS...]")
	}
	extra, err := brokerEnv()
	if err != nil {
		return err
	}
	path, err := exec.LookPath(args[0])
	if err != nil {
		return err
	}
	// The command replaces this process: its exit status and signals are its own.
	return syscall.Exec(path, args, append(os.Environ(), extra...))
}
