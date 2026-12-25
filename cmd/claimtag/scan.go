package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"claimtag/internal/ipc"
	"claimtag/internal/secmem"
	"claimtag/rules"
)

func init() {
	register("scan", "scan [FILE...]", "report originals and strings that look like keys; changes nothing", cmdScan)
}

// warnUnknownKeys prints one warning for every place in masked text that has
// the shape of a well-known key and is not a mask of the vault. It prints the
// place and the kind, never the text: the string may be a real secret that
// was not added yet.
func warnUnknownKeys(path string, masked []byte) int {
	n := 0
	for _, f := range rules.Detect(masked) {
		// A same-shape mask has the shape of a key on purpose.
		if resp, err := ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpLookupMask, Mask: string(masked[f.Start:f.End])}); err == nil && resp.OK {
			continue
		}
		fmt.Fprintf(os.Stderr, "%s:%d: warning: looks like a %s that the vault does not know. If it is real, add it with 'claimtag add'.\n", path, f.Line, f.Name)
		n++
	}
	return n
}

func cmdScan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	files, err := parse(fs, args)
	if err != nil {
		return err
	}
	names := namesByID()
	originals := 0
	one := func(path string, data []byte) error {
		resp, err := call(&ipc.Request{Op: ipc.OpMaskText, Text: data})
		secmem.Wipe(data)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if len(resp.Hits) > 0 {
			fmt.Printf("%s: holds %d original(s): %s\n", path, len(resp.Hits), hitSummary(resp.Hits, names))
			originals++
		}
		warnings := warnUnknownKeys(path, resp.Text)
		if len(resp.Hits) == 0 && warnings == 0 {
			fmt.Printf("%s: clean\n", path)
		}
		return nil
	}
	if len(files) == 0 {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, maxFileSize+1))
		if err != nil {
			return err
		}
		if len(data) > maxFileSize {
			return fmt.Errorf("the input is larger than %d MiB", maxFileSize>>20)
		}
		if err := one("(standard input)", data); err != nil {
			return err
		}
	}
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > maxFileSize {
			return fmt.Errorf("%s: not a regular file of at most %d MiB", path, maxFileSize>>20)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := one(path, data); err != nil {
			return err
		}
	}
	if originals > 0 {
		return errors.New("originals found")
	}
	return nil
}
