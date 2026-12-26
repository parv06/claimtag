package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"claimtag/internal/daemon"
	"claimtag/internal/ipc"
	"claimtag/internal/keyseal"
	"claimtag/internal/secmem"
)

func init() {
	register("tpm", "tpm status | bind | unbind", "bind the vault to this machine's security chip (TPM 2.0), so that a copy of the vault file opens nowhere else", cmdTPM)
	register("passphrase", "passphrase", "change the vault's passphrase", cmdPassphrase)
	register("recover", "recover [--passphrase-only]", "open a vault whose security chip is gone, with the recovery key", cmdRecover)
}

// pipeFlag belongs to the commands that show a recovery key once.
func pipeFlag(fs *flag.FlagSet) *bool {
	return fs.Bool("allow-pipe", false, "show the recovery key even when standard output is not a terminal")
}

// canShow refuses, before anything is changed, to make a recovery key that
// would go into a file or a pipe without the owner having said so.
func canShow(allowPipe bool) error {
	if stdoutIsTerminal() || allowPipe {
		return nil
	}
	return errors.New("this makes a recovery key and shows it once, and standard output is not a terminal. Run it in a terminal, or use --allow-pipe if you mean it")
}

// newRecovery makes a recovery key, shows it, and returns it as it was
// shown. It runs before the vault is changed: were the key made by the
// service and sent back afterwards, a terminal that went away in between
// would leave the vault sealed with a key that nobody has seen.
//
// At a terminal the owner is asked to say that the key is written down. In
// a script (--allow-pipe) nobody is asked.
func newRecovery() ([]byte, error) {
	key, err := keyseal.NewRecoveryKey()
	if err != nil {
		return nil, err
	}
	defer secmem.Wipe(key)
	text := keyseal.FormatRecovery(key) // the caller wipes it
	fmt.Println()
	fmt.Println("Recovery key. Write it down now: it is shown this once and stored nowhere.")
	fmt.Println()
	line := append(append(append(make([]byte, 0, len(text)+5), "    "...), text...), '\n')
	os.Stdout.Write(line)
	secmem.Wipe(line)
	fmt.Println()
	fmt.Println("Together with the passphrase it opens the vault when this machine's security chip")
	fmt.Println("is gone, reset or replaced ('claimtag recover'). Keep it away from this machine.")
	fmt.Println("Without the chip and without this key, the vault cannot be opened by anyone.")
	if stdinIsTerminal() && stdoutIsTerminal() {
		fmt.Print("\nNothing is changed yet. Type yes when the key is written down: ")
		answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "yes" && a != "y" {
			secmem.Wipe(text)
			return nil, errors.New("nothing was changed. The key shown above was not put to use")
		}
	}
	return text, nil
}

// sealCall sends a request that seals the vault anew. With a recovery key
// to make, it first asks the service whether the request would be accepted,
// which changes nothing: the passphrase, an old recovery key and the chip
// are looked at. Only then is the new key made and shown, so that a command
// that fails for any of those reasons shows no key. When the request fails
// after that all the same, the owner is told what that means for the key on
// the screen.
func sealCall(req *ipc.Request, withKey bool) error {
	if !withKey {
		_, err := call(req)
		return err
	}
	probe := *req
	probe.Check = true
	if _, err := call(&probe); err != nil {
		return err
	}
	key, err := newRecovery()
	if err != nil {
		return err
	}
	defer secmem.Wipe(key)
	req.NewRecovery = key
	_, err = call(req)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ipc.ErrNoAnswer):
		return fmt.Errorf("%w.\nIt is not known whether the vault was changed. Run 'claimtag tpm status': if the vault is bound and a recovery key was made, the key shown above is that key, so keep it", err)
	}
	return fmt.Errorf("%w.\nNothing was changed. The recovery key shown above was not put to use", err)
}

func cmdTPM(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: claimtag tpm status | bind | unbind")
	}
	switch args[0] {
	case "status":
		return tpmStatus(args[1:])
	case "bind":
		return tpmBind(args[1:])
	case "unbind":
		return tpmUnbind(args[1:])
	}
	return errors.New("usage: claimtag tpm status | bind | unbind")
}

// chipHint says what to do about a chip that cannot be used.
func chipHint(problem string) string {
	switch {
	case strings.Contains(problem, "may not be opened"):
		return "Let the vault service use the chip: docs/INSTALL.md, \"Binding the vault to the security chip\"."
	case strings.Contains(problem, "does not exist"):
		return "If this machine has a TPM 2.0 chip, switch it on in the firmware settings. For the packaged service, see docs/INSTALL.md, \"Binding the vault to the security chip\"."
	}
	return ""
}

func tpmStatus(args []string) error {
	fs := flag.NewFlagSet("tpm status", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print JSON")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	resp, err := call(&ipc.Request{Op: ipc.OpChip})
	if err != nil {
		return err
	}
	c := resp.Chip
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(c)
	}
	st, err := call(&ipc.Request{Op: ipc.OpStatus})
	if err != nil {
		return err
	}
	switch {
	case !st.Status.Initialized:
		fmt.Println("Vault:  none yet ('claimtag init --tpm' makes one that is bound to the chip)")
	case c.Bound && c.HasRecovery:
		fmt.Println("Vault:  bound to a security chip; a recovery key was made")
	case c.Bound:
		fmt.Println("Vault:  bound to a security chip; there is NO recovery key, so when the chip is gone the vault is too")
	default:
		fmt.Println("Vault:  opens with the passphrase alone")
	}
	where := c.Device
	if where == "" {
		where = "none on this system"
	}
	if c.Usable {
		maker := ""
		if c.Manufacturer != "" {
			maker = ", made by " + c.Manufacturer
		}
		fmt.Printf("Chip:   %s, TPM 2.0%s, usable\n", where, maker)
		if !c.Bound && st.Status.Initialized {
			fmt.Println("        Bind the vault to it with: claimtag tpm bind")
		}
		return nil
	}
	fmt.Printf("Chip:   %s, not usable: %s\n", where, c.Problem)
	if hint := chipHint(c.Problem); hint != "" {
		fmt.Println("        " + hint)
	}
	if c.Bound {
		fmt.Println("        The vault opens with the passphrase and the recovery key: claimtag recover")
	}
	return nil
}

func tpmBind(args []string) error {
	fs := flag.NewFlagSet("tpm bind", flag.ContinueOnError)
	fd := passFlag(fs)
	noKey := fs.Bool("no-recovery-key", false, "make no recovery key: when the chip is gone, reset or replaced, the vault is lost")
	allowPipe := pipeFlag(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if !*noKey {
		if err := canShow(*allowPipe); err != nil {
			return err
		}
	}
	chip, err := call(&ipc.Request{Op: ipc.OpChip})
	if err != nil {
		return err
	}
	if !chip.Chip.Usable {
		msg := "this machine's security chip cannot be used: " + chip.Chip.Problem
		if hint := chipHint(chip.Chip.Problem); hint != "" {
			msg += ". " + hint
		}
		return errors.New(msg)
	}
	pass, err := readPassphrase("Passphrase, again, to bind the vault to this machine's security chip: ", *fd)
	if err != nil {
		return err
	}
	defer secmem.Wipe(pass)
	if err := sealCall(&ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: pass, NoRecovery: *noKey}, !*noKey); err != nil {
		return err
	}
	fmt.Println()
	fmt.Println("The vault is bound to this machine's security chip. It opens with the passphrase, on this machine.")
	fmt.Println("A copy of the vault file made from now on opens nowhere else, whatever passphrase is tried.")
	fmt.Println("A copy made before now still opens with the passphrase alone, on any machine: delete old")
	fmt.Println("copies and backups, or give the vault a new passphrase with 'claimtag passphrase'.")
	if *noKey {
		fmt.Println("No recovery key was made: when the chip is gone, reset or replaced, the vault is lost.")
	}
	return nil
}

func tpmUnbind(args []string) error {
	fs := flag.NewFlagSet("tpm unbind", flag.ContinueOnError)
	fd := passFlag(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	st, err := call(&ipc.Request{Op: ipc.OpStatus})
	if err != nil {
		return err
	}
	if st.Status.Seal != ipc.SealChip {
		return errors.New("the vault is not bound to a security chip")
	}
	pass, err := readPassphrase("Passphrase, again, to release the vault from the security chip: ", *fd)
	if err != nil {
		return err
	}
	defer secmem.Wipe(pass)
	if _, err := call(&ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealPassphrase, Passphrase: pass}); err != nil {
		return err
	}
	fmt.Println("The vault opens with the passphrase alone again, on any machine. The recovery key is of no use any more.")
	return nil
}

// readNewPassphrase asks for a new passphrase twice, or reads it from fd.
func readNewPassphrase(fd int) ([]byte, error) {
	pass, err := readPassphrase(fmt.Sprintf("New passphrase (at least %d characters): ", daemon.MinPassphraseLen), fd)
	if err != nil {
		return nil, err
	}
	if fd < 0 {
		again, err := readPassphrase("Repeat the passphrase: ", -1)
		if err != nil {
			secmem.Wipe(pass)
			return nil, err
		}
		same := bytes.Equal(pass, again)
		secmem.Wipe(again)
		if !same {
			secmem.Wipe(pass)
			return nil, errors.New("the two passphrases differ")
		}
	}
	return pass, nil
}

func cmdPassphrase(args []string) error {
	fs := flag.NewFlagSet("passphrase", flag.ContinueOnError)
	fd := passFlag(fs)
	newFD := fs.Int("new-passphrase-fd", -1, "read the new passphrase from this open file descriptor instead of the terminal")
	allowPipe := pipeFlag(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	st, err := call(&ipc.Request{Op: ipc.OpStatus})
	if err != nil {
		return err
	}
	if !st.Status.Initialized {
		return errors.New("there is no vault yet. Run: claimtag init")
	}
	// A bound vault that has a recovery key gets a new one with a new
	// passphrase: the old key belongs to the old passphrase. A vault that
	// was bound without a key stays without one.
	withKey := false
	if st.Status.Seal == ipc.SealChip {
		chip, err := call(&ipc.Request{Op: ipc.OpChip})
		if err != nil {
			return err
		}
		withKey = chip.Chip.HasRecovery
	}
	if withKey {
		if err := canShow(*allowPipe); err != nil {
			return err
		}
	}
	pass, err := readPassphrase("Current passphrase: ", *fd)
	if err != nil {
		return err
	}
	defer secmem.Wipe(pass)
	next, err := readNewPassphrase(*newFD)
	if err != nil {
		return err
	}
	defer secmem.Wipe(next)
	if err := sealCall(&ipc.Request{Op: ipc.OpSeal, Passphrase: pass, NewPassphrase: next, NoRecovery: !withKey}, withKey); err != nil {
		return err
	}
	fmt.Println()
	fmt.Println("The passphrase is changed, and every secret was encrypted again under a new key.")
	fmt.Println("A copy of the vault file from before still opens with the old passphrase: delete old copies.")
	if withKey {
		fmt.Println("The old recovery key is of no use any more.")
	}
	return nil
}

func cmdRecover(args []string) error {
	fs := flag.NewFlagSet("recover", flag.ContinueOnError)
	fd := passFlag(fs)
	keyFD := fs.Int("recovery-key-fd", -1, "read the recovery key from this open file descriptor instead of the terminal")
	passOnly := fs.Bool("passphrase-only", false, "afterwards the vault opens with the passphrase alone, on any machine, instead of being bound to this machine's chip")
	noKey := fs.Bool("no-recovery-key", false, "bind to this machine's chip without a new recovery key")
	allowPipe := pipeFlag(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	st, err := call(&ipc.Request{Op: ipc.OpStatus})
	if err != nil {
		return err
	}
	if !st.Status.Initialized {
		return errors.New("there is no vault yet. Run: claimtag init")
	}
	if st.Status.Seal != ipc.SealChip {
		return errors.New("this vault is not bound to a security chip: it opens with the passphrase alone (claimtag unlock)")
	}
	seal := ipc.SealChip
	if *passOnly {
		seal = ipc.SealPassphrase
	} else {
		chip, err := call(&ipc.Request{Op: ipc.OpChip})
		if err != nil {
			return err
		}
		if !chip.Chip.Usable {
			return fmt.Errorf("this machine's security chip cannot be used (%s), so the vault cannot be bound to it. To open the vault with the passphrase alone from now on: claimtag recover --passphrase-only", chip.Chip.Problem)
		}
		if !*noKey {
			if err := canShow(*allowPipe); err != nil {
				return err
			}
		}
	}
	pass, err := readPassphrase("Passphrase: ", *fd)
	if err != nil {
		return err
	}
	defer secmem.Wipe(pass)
	key, err := readPassphrase("Recovery key (36 letters and digits; it is not shown as you type): ", *keyFD)
	if err != nil {
		return err
	}
	defer secmem.Wipe(key)
	if err := sealCall(&ipc.Request{Op: ipc.OpRecover, Passphrase: pass, Recovery: key, Seal: seal, NoRecovery: *noKey}, seal == ipc.SealChip && !*noKey); err != nil {
		return err
	}
	fmt.Println()
	fmt.Println("The vault is unlocked. The recovery key that was typed in is of no use any more.")
	if seal == ipc.SealChip {
		fmt.Println("The vault is now bound to this machine's security chip.")
		if *noKey {
			fmt.Println("No recovery key was made: when the chip is gone, reset or replaced, the vault is lost.")
		}
	} else {
		fmt.Println("From now on it opens with the passphrase alone, on any machine.")
	}
	return nil
}
