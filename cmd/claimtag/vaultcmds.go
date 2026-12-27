package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"golang.org/x/term"

	"claimtag/internal/audit"
	"claimtag/internal/buildinfo"
	"claimtag/internal/daemon"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/match"
	"claimtag/internal/secmem"
	"claimtag/internal/vault"
)

// maxFileSize is the largest file mask-file and filter handle in one request.
const maxFileSize = 8 << 20

func init() {
	register("init", "init [--tpm]", "create the vault and set its passphrase; --tpm also binds it to this machine's security chip", cmdInit)
	register("unlock", "unlock", "unlock the vault with the passphrase", cmdUnlock)
	register("lock", "lock", "lock the vault now", cmdLock)
	register("add", "add NAME [--shape]", "store a secret; the value comes from a hidden prompt or standard input", cmdAdd)
	register("list", "list [--json]", "show names, masks and bindings, never values", cmdList)
	register("remove", "remove NAME", "delete a secret from the vault", cmdRemove)
	register("mask-file", "mask-file FILE... [--shape] [--check] [--whole-blocks]", "replace known originals in files with masks", cmdMaskFile)
	register("filter", "filter [--shape | --request]", "copy standard input to standard output with originals masked; --request is for claimtag's module in Claude Code", cmdFilter)
	register("reveal", "reveal NAME", "print an original, after the passphrase is entered again", cmdReveal)
	register("log", "log [-n N] [--json]", "show the audit log", cmdLog)
	register("status", "status [--gates] [--json]", "show the state of the vault service; --gates lists the AI services it has a gate for", cmdStatus)
	register("version", "version", "print the version, and the commit this program was built from", func([]string) error {
		fmt.Println("claimtag", daemon.Version)
		if commit := buildinfo.Commit(); commit != "" {
			fmt.Println(commit)
		}
		return nil
	})
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fd := passFlag(fs)
	chip := fs.Bool("tpm", false, "bind the vault to this machine's security chip (TPM 2.0): a copy of the vault file then opens nowhere else")
	noKey := fs.Bool("no-recovery-key", false, "with --tpm: make no recovery key, so that the vault is lost when the chip is gone")
	allowPipe := pipeFlag(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	req := &ipc.Request{Op: ipc.OpInit}
	if *chip {
		if !*noKey {
			if err := canShow(*allowPipe); err != nil {
				return err
			}
		}
		st, err := call(&ipc.Request{Op: ipc.OpChip})
		if err != nil {
			return err
		}
		if !st.Chip.Usable {
			msg := "this machine's security chip cannot be used: " + st.Chip.Problem
			if hint := chipHint(st.Chip.Problem); hint != "" {
				msg += ". " + hint
			}
			return errors.New(msg)
		}
		req.Seal, req.NoRecovery = ipc.SealChip, *noKey
	}
	pass, err := readNewPassphrase(*fd)
	if err != nil {
		return err
	}
	defer secmem.Wipe(pass)
	req.Passphrase = pass
	if err := sealCall(req, *chip && !*noKey); err != nil {
		return err
	}
	fmt.Println()
	fmt.Println("The vault is created and unlocked. There is no way to recover a lost passphrase.")
	if *chip {
		fmt.Println("It is bound to this machine's security chip: a copy of the vault file opens nowhere else.")
		if *noKey {
			fmt.Println("No recovery key was made: when the chip is gone, reset or replaced, the vault is lost.")
		}
	}
	return nil
}

func cmdUnlock(args []string) error {
	fs := flag.NewFlagSet("unlock", flag.ContinueOnError)
	fd := passFlag(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	pass, err := readPassphrase("Passphrase: ", *fd)
	if err != nil {
		return err
	}
	defer secmem.Wipe(pass)
	if _, err := call(&ipc.Request{Op: ipc.OpUnlock, Passphrase: pass}); err != nil {
		return err
	}
	fmt.Println("The vault is unlocked.")
	return nil
}

func cmdLock(args []string) error {
	if _, err := call(&ipc.Request{Op: ipc.OpLock}); err != nil {
		return err
	}
	fmt.Println("The vault is locked.")
	return nil
}

func cmdAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	shape := fs.Bool("shape", false, "also make a mask with the same length and character classes as the value")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: claimtag add NAME [--shape]   (the value is never given as an argument)")
	}
	var value []byte
	if stdinIsTerminal() {
		fmt.Fprintf(os.Stderr, "Value for %s (input hidden): ", pos[0])
		value, err = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
	} else {
		value, err = io.ReadAll(io.LimitReader(os.Stdin, vault.MaxValueLen+2))
		value = trimNewline(value)
	}
	if err != nil {
		return err
	}
	defer secmem.Wipe(value)
	resp, err := call(&ipc.Request{Op: ipc.OpAdd, Name: pos[0], Value: value, Shape: *shape})
	if err != nil {
		return err
	}
	fmt.Printf("%s is stored. Its mask is:\n%s\n", resp.Secret.Name, resp.Secret.Mask)
	if resp.Secret.ShapeMask != "" {
		fmt.Printf("Same-shape mask:\n%s\n", resp.Secret.ShapeMask)
	}
	return nil
}

func bindingText(b *vault.Binding) string {
	if b == nil {
		return "-"
	}
	if b.Scheme == vault.SchemePostgres {
		db, user := b.Database, b.User
		if db == "" {
			db = "any database"
		}
		if user == "" {
			user = "any user"
		}
		return fmt.Sprintf("%s: postgres://%s (%s, %s, tls %s)", b.Alias, b.Host, db, user, b.TLS)
	}
	return fmt.Sprintf("%s: %s %s://%s%s via %s", b.Alias, strings.Join(b.Methods, ","), b.Scheme, b.Host, b.PathPrefix, b.Header)
}

func cmdList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print JSON")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	resp, err := call(&ipc.Request{Op: ipc.OpList})
	if err != nil {
		return err
	}
	if *asJSON {
		if resp.Secrets == nil {
			resp.Secrets = []vault.Meta{}
		}
		return json.NewEncoder(os.Stdout).Encode(resp.Secrets)
	}
	if len(resp.Secrets) == 0 {
		fmt.Println("The vault holds no secrets. Add one with: claimtag add NAME")
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tMASK\tSAME-SHAPE MASK\tBINDING")
	for _, s := range resp.Secrets {
		shape := s.ShapeMask
		if shape == "" {
			shape = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", s.Name, s.Mask, shape, bindingText(s.Binding))
	}
	return w.Flush()
}

func cmdRemove(args []string) error {
	fs := flag.NewFlagSet("remove", flag.ContinueOnError)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: claimtag remove NAME")
	}
	resp, err := call(&ipc.Request{Op: ipc.OpRemove, Name: pos[0]})
	if err != nil {
		return err
	}
	fmt.Printf("%s is removed. Its mask %s no longer stands for anything.\n", resp.Secret.Name, resp.Secret.Mask)
	return nil
}

// namesByID asks the vault for the names behind secret ids.
func namesByID() map[string]string {
	out := map[string]string{}
	if resp, err := call(&ipc.Request{Op: ipc.OpList}); err == nil {
		for _, s := range resp.Secrets {
			out[s.ID] = s.Name
		}
	}
	return out
}

func cmdMaskFile(args []string) error {
	fs := flag.NewFlagSet("mask-file", flag.ContinueOnError)
	shape := fs.Bool("shape", false, "use same-shape masks where a secret has one")
	check := fs.Bool("check", false, "change nothing; exit with an error if a file holds an original")
	wholeBlocks := fs.Bool("whole-blocks", false, "where a secret sits inside a compressed block, put the mask in place of the whole block")
	files, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("usage: claimtag mask-file FILE... [--shape] [--check] [--whole-blocks]")
	}
	names := namesByID()
	dirty, kept := 0, 0
	for _, path := range files {
		n, left, err := maskOneFile(path, *shape, *check, *wholeBlocks, names)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if n > 0 {
			dirty++
		}
		if left {
			kept++
		}
	}
	if *check && dirty > 0 {
		return fmt.Errorf("%d file(s) hold an original", dirty)
	}
	if kept > 0 {
		return fmt.Errorf("%d file(s) were not changed and still hold an original", kept)
	}
	return nil
}

// replaceFile puts content in the place of a file in one step: a reader sees
// the old content or the new, never half of either. No copy of the old
// content is kept.
func replaceFile(real string, mode os.FileMode, content []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(real), ".claimtag-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if info, err := os.Stat(real); err == nil {
		keepOwner(tmp, info)
	}
	if err := tmp.Chmod(mode); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(content); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, real); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// maskOneFile masks one file in place. found is how many originals it held.
// left says that it was not changed although it holds one: a secret inside a
// compressed block is not replaced unless wholeBlocks says so, because the
// mask would take the place of the whole block and of all else in it, and no
// copy of the file is kept.
func maskOneFile(path string, shape, check, wholeBlocks bool, names map[string]string) (found int, left bool, err error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return 0, false, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return 0, false, err
	}
	if !info.Mode().IsRegular() {
		return 0, false, errors.New("not a regular file")
	}
	if info.Size() > maxFileSize {
		return 0, false, fmt.Errorf("larger than %d MiB", maxFileSize>>20)
	}
	data, err := os.ReadFile(real)
	if err != nil {
		return 0, false, err
	}
	resp, err := call(&ipc.Request{Op: ipc.OpMaskText, Text: data, Shape: shape})
	secmem.Wipe(data)
	if err != nil {
		return 0, false, err
	}
	warnUnknownKeys(path, resp.Text)
	if len(resp.Hits) == 0 {
		fmt.Printf("%s: nothing to mask\n", path)
		return 0, false, nil
	}
	summary := hitSummary(resp.Hits, names)
	blocks, encoded, forms := 0, 0, map[string]bool{}
	for _, h := range resp.Hits {
		switch {
		case h.WholeBlock():
			blocks++
			forms[h.Form] = true
		case h.InEncodedText():
			encoded++
		}
	}
	if check {
		fmt.Printf("%s: holds %d original(s): %s\n", path, len(resp.Hits), summary)
		return len(resp.Hits), false, nil
	}
	if blocks > 0 && !wholeBlocks {
		var how []string
		for f := range forms {
			how = append(how, f)
		}
		sort.Strings(how)
		fmt.Printf("%s: not changed. It holds %d original(s): %s\n", path, len(resp.Hits), summary)
		fmt.Printf("    %d of them inside a compressed block (%s). The mask would take the place of the whole block,\n", blocks, strings.Join(how, ", "))
		fmt.Println("    and everything else in the block would be gone: this command keeps no copy of the file.")
		fmt.Println("    Unpack the block, mask what is in it and pack it again. Or run again with --whole-blocks.")
		return len(resp.Hits), true, nil
	}
	if err := replaceFile(real, info.Mode().Perm(), resp.Text); err != nil {
		return 0, false, err
	}
	fmt.Printf("%s: masked %d original(s): %s\n", path, len(resp.Hits), summary)
	if blocks > 0 {
		fmt.Printf("    %d compressed block(s) were replaced whole by the mask.\n", blocks)
	}
	if encoded > 0 {
		fmt.Printf("    %d of them stood in base64, hex or base32 text. A mask is not written in that encoding, so that text no longer decodes.\n", encoded)
	}
	return len(resp.Hits), false, nil
}

// hitSummary turns hits into "NAME x2, OTHER x1".
func hitSummary(hits []match.Hit, names map[string]string) string {
	count := map[string]int{}
	for _, h := range hits {
		name := names[h.ID]
		if name == "" {
			name = h.ID
		}
		count[name]++
	}
	var parts []string
	for name, n := range count {
		parts = append(parts, fmt.Sprintf("%s x%d", name, n))
	}
	sort.Strings(parts)
	return strings.Join(parts, ", ")
}

func cmdFilter(args []string) error {
	fs := flag.NewFlagSet("filter", flag.ContinueOnError)
	shape := fs.Bool("shape", false, "use same-shape masks where a secret has one")
	request := fs.Bool("request", false, "standard input is a request to a model, in JSON: print what has to be changed in it before it goes out, as JSON")
	agent := fs.String("agent", "", "with --request: the AI tool that sends it, for the log")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	switch {
	case *request && *shape:
		return errors.New("--request and --shape do not go together")
	case *request:
		return filterRequest(*agent)
	case *agent != "":
		return errors.New("--agent belongs to --request")
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, maxFileSize+1))
	if err != nil {
		return err
	}
	defer secmem.Wipe(data)
	if len(data) > maxFileSize {
		return fmt.Errorf("the input is larger than %d MiB", maxFileSize>>20)
	}
	// If the vault cannot mask, nothing is written at all: the input is never passed through unfiltered.
	resp, err := call(&ipc.Request{Op: ipc.OpMaskText, Text: data, Shape: *shape})
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(resp.Text)
	return err
}

func cmdReveal(args []string) error {
	fs := flag.NewFlagSet("reveal", flag.ContinueOnError)
	fd := passFlag(fs)
	allowPipe := fs.Bool("allow-pipe", false, "print even when standard output is not a terminal")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: claimtag reveal NAME")
	}
	if !stdoutIsTerminal() && !*allowPipe {
		return errors.New("standard output is not a terminal, so the original is not printed. Use --allow-pipe if you mean it")
	}
	pass, err := readPassphrase("Passphrase, again, to reveal "+pos[0]+": ", *fd)
	if err != nil {
		return err
	}
	defer secmem.Wipe(pass)
	resp, err := call(&ipc.Request{Op: ipc.OpReveal, Name: pos[0], Passphrase: pass})
	if err != nil {
		return err
	}
	defer secmem.Wipe(resp.Value)
	os.Stdout.Write(resp.Value)
	os.Stdout.Write([]byte("\n"))
	return nil
}

func cmdLog(args []string) error {
	fs := flag.NewFlagSet("log", flag.ContinueOnError)
	n := fs.Int("n", 30, "number of lines; entries that follow each other and say the same are one line")
	asJSON := fs.Bool("json", false, "print the raw JSON lines, one for each entry")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if *n < 1 {
		return errors.New("-n takes a number from 1 on")
	}
	limit := *n
	if !*asJSON {
		// An editor asks about a file at every pause in the typing. Such lines
		// are shown as one, so more are fetched than are shown.
		limit = max(min(*n*40, 5000), *n)
	}
	resp, err := call(&ipc.Request{Op: ipc.OpLog, Limit: limit})
	if err != nil {
		return err
	}
	if *asJSON {
		for _, e := range resp.Entries {
			os.Stdout.Write(append(audit.PrintableJSON(e), '\n'))
		}
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "TIME\tOPERATION\tRESULT\tPROGRAM (PID)\tSECRET\tRECEIVED")
	rows := logRows(resp.Entries, namesByID())
	for _, r := range rows[max(0, len(rows)-*n):] {
		fmt.Fprintln(w, r)
	}
	return w.Flush()
}

// logRows turns entries of the log into the lines that are shown. Entries that
// follow each other and say the same are one line, with their number and the
// time of the last one. Everything that differs keeps a line of its own, so
// nothing can hide behind a number.
func logRows(entries []json.RawMessage, names map[string]string) []string {
	type row struct {
		when, rest string
		times      int
	}
	var rows []row
	for _, raw := range entries {
		var e audit.Entry
		if json.Unmarshal(raw, &e) != nil {
			continue
		}
		who := "-"
		if e.Caller != nil {
			who = callerLabel(e.Caller)
		}
		if e.Claimed != nil && e.Claimed.Agent != "" {
			who += " for " + e.Claimed.Agent + "?"
		}
		var secrets []string
		for _, id := range e.SecretIDs {
			if name := names[id]; name != "" {
				secrets = append(secrets, name)
			} else {
				secrets = append(secrets, id[:8])
			}
		}
		secret := strings.Join(secrets, ",")
		if secret == "" {
			secret = "-"
		}
		result := e.Result
		if e.Reason != "" && e.Result != audit.OK {
			result += ": " + e.Reason
		}
		when := e.Time
		if len(when) >= 19 {
			when = when[:19]
		}
		// What is shown comes from callers and from the names of their
		// programs: nothing in it may move the cursor or pose as a column.
		show := func(s string) string { return strings.ReplaceAll(audit.Printable(s), "\t", "?") }
		op := e.Op
		if e.Dest != nil && e.Dest.Alias != "" {
			op += " " + e.Dest.Alias // the gate, or the binding
		}
		rest := strings.Join([]string{show(op), show(result), show(who), show(secret), show(e.Received)}, "\t")
		if n := len(rows); n > 0 && rows[n-1].rest == rest {
			rows[n-1].when, rows[n-1].times = show(when), rows[n-1].times+1
			continue
		}
		rows = append(rows, row{show(when), rest, 1})
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		line := r.when + "\t" + r.rest
		if r.times > 1 {
			line += fmt.Sprintf(" (%d times)", r.times)
		}
		out = append(out, line)
	}
	return out
}

// callerLabel is what the log's table shows for a caller: its program
// file's name and its process number. Where the program file could not be
// read (the packaged service has no right to read it for your processes),
// the short name the system shows stands in, in square brackets, as ps
// writes a process whose command line it cannot show. A caller of a broker
// whose process was not found is known by its user alone.
func callerLabel(p *identity.Peer) string {
	switch {
	case p.Exe != "":
		return fmt.Sprintf("%s (%d)", filepath.Base(p.Exe), p.PID)
	case p.Name != "":
		return fmt.Sprintf("[%s] (%d)", p.Name, p.PID)
	case p.PID > 0:
		return fmt.Sprintf("? (%d)", p.PID)
	default:
		return fmt.Sprintf("? (user %d)", p.UID)
	}
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print JSON")
	gates := fs.Bool("gates", false, "list the gates to AI services with their addresses")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	resp, err := call(&ipc.Request{Op: ipc.OpStatus})
	if err != nil {
		return err
	}
	st := resp.Status
	if *gates {
		return printGates(st, *asJSON)
	}
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(st)
	}
	state := "unlocked"
	switch {
	case !st.Initialized:
		state = "no vault yet (run 'claimtag init')"
	case st.Locked:
		state = "locked (run 'claimtag unlock')"
	}
	fmt.Printf("Service:  claimtagd %s, running\n", st.Version)
	if st.Seal == ipc.SealChip {
		// Which chip is not known before an unlock: the file may have
		// come from another machine.
		state += "; bound to a security chip"
	}
	fmt.Printf("Vault:    %s\n", state)
	fmt.Printf("Secrets:  %d\n", st.Secrets)
	if st.Broker != "" {
		fmt.Printf("Broker:   http://%s\n", st.Broker)
	}
	if st.PGBroker != "" {
		fmt.Printf("Postgres: %s\n", st.PGBroker)
	}
	if st.BrokerSocket != "" {
		fmt.Printf("Socket:   %s (for a container without a network)\n", st.BrokerSocket)
	}
	if n := len(st.Gates); n > 0 {
		fmt.Printf("Gates:    http://%s/gate/NAME for %d AI services ('claimtag status --gates' lists them)\n", st.Broker, n)
	}
	if st.Dumpable {
		fmt.Println("Warning:  the service's memory is readable by other programs of this user (not marked non-dumpable)")
	}
	if st.LockFailures > 0 {
		fmt.Printf("Warning:  %d secret buffer(s) could not be locked into memory and may reach swap (raise 'ulimit -l')\n", st.LockFailures)
	}
	for _, w := range st.Warnings {
		fmt.Printf("Warning:  %s\n", w)
	}
	return nil
}
