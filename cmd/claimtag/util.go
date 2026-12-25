package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"claimtag/internal/ipc"
	"claimtag/internal/paths"
)

// parse reads flags that may stand before, between or after the positional
// arguments, and returns the positional ones.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return positional, nil
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func socketPath() string { return paths.ClientSocket() }

// call sends a request and turns a refusal into an error a person can act on.
func call(req *ipc.Request) (*ipc.Response, error) {
	resp, err := ipc.Call(paths.ClientSocket(), req)
	if err != nil {
		if errors.Is(err, ipc.ErrNotRunning) {
			return nil, errors.New("the vault service is not running. Start it with: claimtagd")
		}
		return nil, err
	}
	if resp.OK {
		return resp, nil
	}
	switch resp.Code {
	case ipc.CodeLocked:
		return nil, errors.New("the vault is locked. Run: claimtag unlock")
	case ipc.CodeNotInitialized:
		return nil, errors.New("there is no vault yet. Run: claimtag init")
	}
	return nil, errors.New(resp.Error)
}

// readPassphrase reads a passphrase from the terminal, without echo. It does
// not read standard input, so that a pipe can never supply one by accident.
// With fd >= 0 it reads from that open file descriptor, which is how scripts
// and tests supply one.
func readPassphrase(prompt string, fd int) ([]byte, error) {
	if fd >= 0 {
		f := os.NewFile(uintptr(fd), "passphrase")
		if f == nil {
			return nil, fmt.Errorf("file descriptor %d is not open", fd)
		}
		raw, err := io.ReadAll(io.LimitReader(f, 4096))
		if err != nil {
			return nil, err
		}
		return trimNewline(raw), nil
	}
	in, out, err := openTerminal()
	if err != nil {
		return nil, errors.New("a passphrase is needed and there is no terminal to ask on (see --passphrase-fd)")
	}
	defer in.Close()
	if out != in {
		defer out.Close()
	}
	fmt.Fprint(out, prompt)
	pass, err := term.ReadPassword(int(in.Fd()))
	fmt.Fprintln(out)
	return pass, err
}

func trimNewline(b []byte) []byte {
	b = []byte(strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"))
	return b
}

func stdinIsTerminal() bool  { return term.IsTerminal(int(os.Stdin.Fd())) }
func stdoutIsTerminal() bool { return term.IsTerminal(int(os.Stdout.Fd())) }

func passFlag(fs *flag.FlagSet) *int {
	return fs.Int("passphrase-fd", -1, "read the passphrase from this open file descriptor instead of the terminal")
}
