package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"claimtag/internal/daemon"
	"claimtag/internal/ipc"
	"claimtag/internal/lsp"
	"claimtag/internal/paths"
)

func init() {
	register("lsp", "lsp [--mask-on-save]", "run the language server for editors on standard input and output (docs/EDITORS.md)", cmdLSP)
}

const lspHelp = `usage: claimtag lsp [--mask-on-save]

An editor starts this command and talks to it on standard input and output, in
the Language Server Protocol. It marks the originals of the vault and what looks
like a secret in open files, says what a mask stands for, and offers to put a
mask in the place of an original. docs/EDITORS.md has the settings for each
editor.

--mask-on-save   put the masks in the place of the vault's originals each time a
                 file is saved, in an editor that asks before it writes
--stdio          what some editors add; it changes nothing

CLAIMTAG_HIDE_UNKNOWN=off leaves alone what the vault does not know, and
CLAIMTAG_PERSONAL=on marks payment cards, bank accounts and the like.`

func cmdLSP(args []string) error {
	fs := flag.NewFlagSet("lsp", flag.ContinueOnError)
	onSave := fs.Bool("mask-on-save", false, "")
	fs.Bool("stdio", false, "")
	switch rest, err := parse(fs, args); {
	case errors.Is(err, flag.ErrHelp):
		fmt.Println(lspHelp)
		return nil
	case err != nil:
		return err
	case len(rest) > 0:
		return errors.New("usage: claimtag lsp [--mask-on-save]")
	}
	return lsp.Serve(os.Stdin, os.Stdout, lsp.Options{
		Ask:        func(req *ipc.Request) (*ipc.Response, error) { return ipc.Call(paths.ClientSocket(), req) },
		Version:    daemon.Version,
		KnownOnly:  os.Getenv("CLAIMTAG_HIDE_UNKNOWN") == "off",
		Personal:   os.Getenv("CLAIMTAG_PERSONAL") == "on",
		MaskOnSave: *onSave,
		Rest:       300 * time.Millisecond,
	})
}
