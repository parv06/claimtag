package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/daemon"
	"claimtag/internal/hook"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/mcp"
	"claimtag/internal/paths"
	"claimtag/internal/vault"
)

func init() {
	register("hook", "hook --agent NAME", "answer one hook event of an AI tool (read from standard input)", cmdHook)
	register("mcp", "mcp", "run the MCP server on standard input and output", cmdMCP)
	register("protect", "protect [PATH...]", "show the protected paths, or add to them", cmdProtect)
	register("unprotect", "unprotect PATH...", "take registered paths off the protected list", cmdUnprotect)
}

// vaultClient is the hook's and the MCP server's view of the vault service.
type vaultClient struct {
	agent, event string
	names        map[string]string
	masks        map[string]bool
	// later holds the notes for the audit log until the answer is out:
	// see cmdHook. It is nil where notes are sent at once.
	later *[]*ipc.Note
}

func (c *vaultClient) claim() *audit.Claimed {
	if c.agent == "" {
		return nil
	}
	return &audit.Claimed{Agent: c.agent, Event: c.event}
}

func (c *vaultClient) Mask(text string) (string, []hook.Found, error) {
	if len(text) > hook.MaxText {
		return "", nil, hook.ErrTooLarge // more than the vault takes in one message
	}
	resp, err := ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpMaskText, Text: []byte(text), Claimed: c.claim()})
	if err != nil {
		return "", nil, err
	}
	if !resp.OK {
		return "", nil, errors.New(resp.Code)
	}
	if len(resp.Hits) == 0 {
		return text, nil, nil
	}
	if c.names == nil {
		c.names = map[string]string{}
		if list, err := ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpList, Claimed: c.claim()}); err == nil && list.OK {
			for _, s := range list.Secrets {
				c.names[s.ID] = s.Name
			}
		}
	}
	var found []hook.Found
	for _, h := range resp.Hits {
		name := c.names[h.ID]
		if name == "" {
			name = "a secret"
		}
		found = append(found, hook.Found{Name: name, Mask: h.Mask})
	}
	return string(resp.Text), found, nil
}

// IsMask goes by the list of the masks, which is asked for once: an output
// can hold very many values that look like keys.
func (c *vaultClient) IsMask(text string) bool {
	if strings.HasPrefix(text, "ctag_") {
		return true
	}
	if c.masks == nil {
		c.masks = map[string]bool{}
		if list, err := c.List(); err == nil {
			for _, m := range list {
				c.masks[m.Mask] = true
				if m.ShapeMask != "" {
					c.masks[m.ShapeMask] = true
				}
			}
		}
	}
	return c.masks[text]
}

func (c *vaultClient) Summary() (int, string, error) {
	resp, err := ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpStatus, Claimed: c.claim()})
	if err != nil {
		return 0, "", err
	}
	if !resp.OK || resp.Status == nil || !resp.Status.Initialized || resp.Status.Locked {
		return 0, "", errors.New("locked")
	}
	return resp.Status.Secrets, resp.Status.Broker, nil
}

func (c *vaultClient) Note(op, result, reason string) {
	note := &ipc.Note{Op: op, Result: result, Reason: reason}
	if c.later != nil {
		*c.later = append(*c.later, note)
		return
	}
	ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpNote, Note: note, Claimed: c.claim()})
}

// noteTime is how long the hook waits for the vault to take its notes,
// all of them together. The AI tool has its answer by then, and gives a
// hook ten seconds in all.
const noteTime = 2 * time.Second

// sendNotes writes the notes a hook gathered to the audit log. A vault
// that does not take them in time loses them: the refusal itself stands.
func (c *vaultClient) sendNotes(notes []*ipc.Note) {
	end := time.Now().Add(noteTime)
	for _, note := range notes {
		left := time.Until(end)
		if left <= 0 {
			return
		}
		if _, err := ipc.CallWithin(socketPath(), &ipc.Request{Op: ipc.OpNote, Note: note, Claimed: c.claim()}, left); err != nil {
			return
		}
	}
}

func (c *vaultClient) List() ([]vault.Meta, error) {
	resp, err := ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpList, Claimed: c.claim()})
	if err != nil {
		return nil, err
	}
	if !resp.OK {
		return nil, errors.New(resp.Code)
	}
	return resp.Secrets, nil
}

func (c *vaultClient) Status() (mcp.Status, error) {
	resp, err := ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpStatus, Claimed: c.claim()})
	if err != nil || !resp.OK || resp.Status == nil {
		return mcp.Status{Version: daemon.Version}, nil
	}
	st := resp.Status
	return mcp.Status{Version: st.Version, Running: true, Locked: st.Locked || !st.Initialized, Secrets: st.Secrets, Broker: st.Broker, PGBroker: st.PGBroker}, nil
}

func policy() hook.Policy {
	home, _ := os.UserHomeDir()
	cwd, _ := os.Getwd()
	registered, err := registeredIn(paths.Resolve().Protected)
	p := hook.NewPolicy(home, append(registered, ownDirs(paths.Resolve(), home, cwd)...))
	if err != nil {
		p.Unread = err.Error()
	}
	return p
}

// ownDirs are claimtag's own folders: the vault, the log, the list of
// protected paths and the socket. An AI tool has no business in them, and one
// that could write there could take its own guard away.
//
// A folder that holds the home folder or the folder the tool works in is
// left out: protecting it would stop every tool call. That happens only when
// CLAIMTAG_HOME points at such a place.
func ownDirs(p paths.Paths, home, cwd string) []string {
	holds := func(dir, inner string) bool {
		rel, err := filepath.Rel(dir, inner)
		return inner != "" && err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	var out []string
	seen := map[string]bool{}
	for _, f := range []string{p.Vault, p.Audit, p.Protected, p.Socket} {
		dir := filepath.Dir(f)
		if f == "" || seen[dir] || holds(dir, home) || holds(dir, cwd) {
			continue
		}
		seen[dir] = true
		out = append(out, dir)
	}
	return out
}

// cmdHook answers one event. An event that claimtag could not look at goes
// on, with an entry in the log. With --strict the command ends with status 1
// then, and the hook file says what follows from a hook that failed: in the
// set-ups that use the option, the action is stopped.
func cmdHook(args []string) error {
	fs := flag.NewFlagSet("hook", flag.ContinueOnError)
	agent := fs.String("agent", "", "")
	eventName := fs.String("event", "", "")
	strict := fs.Bool("strict", false, "")
	if _, err := parse(fs, args); err != nil || *agent == "" {
		return fmt.Errorf("usage: claimtag hook --agent NAME [--event EVENT] [--strict]   (agents: %s)", strings.Join(hook.AdapterNames(), ", "))
	}
	if _, ok := hook.Adapters[*agent]; !ok {
		return fmt.Errorf("unknown agent %q; one of: %s", *agent, strings.Join(hook.AdapterNames(), ", "))
	}
	raw, readErr := io.ReadAll(io.LimitReader(os.Stdin, hook.MaxEvent+1))
	event := *eventName
	if i := strings.Index(string(raw), `"hook_event_name"`); i >= 0 && event == "" {
		rest := strings.TrimLeft(string(raw[i+len(`"hook_event_name"`):]), ": \t\"")
		if j := strings.IndexByte(rest, '"'); j > 0 && j < 40 {
			event = rest[:j]
		}
	}
	if event == "" {
		event = hook.Asked(*agent, raw)
	}
	cwd, _ := os.Getwd()
	dropProjectVariables(cwd)
	// The answer goes out before anything is written to the audit log. A
	// refusal must not wait for the vault: a tool that gives up on a slow
	// hook lets the call through.
	var notes []*ipc.Note
	client := &vaultClient{agent: *agent, event: event, later: &notes}
	hint := hook.Hint{Event: *eventName, Getenv: os.Getenv, Cwd: cwd, StartedAs: identity.StartedAs}
	var out hook.Answer
	if readErr != nil {
		out.Failed = "claimtag could not read this event"
	} else if len(raw) > hook.MaxEvent {
		// Too large to read, so not judged: see hook.Oversize.
		out = hook.Oversize(*agent, raw[:hook.MaxEvent], hint, client)
	} else {
		p := policy()
		// The owner can switch the guessing off. The variable is read from the
		// environment of the AI tool, which a command that the tool runs does
		// not change.
		p.KnownOnly = os.Getenv("CLAIMTAG_HIDE_UNKNOWN") == "off"
		p.Guard = newGuard(p.Home)
		p.Setting = settingFile(p.Home)
		p.Personal = personal
		p.Clean = cleaner(client, p)
		out = hook.Run(*agent, raw, hint, client, p)
	}
	if len(out.Stdout) > 0 {
		os.Stdout.Write(append(out.Stdout, '\n'))
	}
	if out.Stderr != "" {
		fmt.Fprintln(os.Stderr, out.Stderr)
	}
	if out.Failed != "" {
		then := ", and it went on"
		if *strict {
			then, out.Exit = ", so it was stopped", 1
			fmt.Fprintln(os.Stderr, "claimtag: "+strings.TrimPrefix(out.Failed, "claimtag ")+then)
		}
		if len(notes) == 0 {
			client.Note("check-event", "error", out.Failed+then)
		}
	}
	client.sendNotes(notes)
	if out.Exit != 0 {
		// Some tools read a refusal from the exit status.
		os.Exit(out.Exit)
	}
	return nil
}

func cmdMCP(args []string) error {
	return mcp.Serve(os.Stdin, os.Stdout, &vaultClient{agent: "mcp"}, daemon.Version)
}

func cmdProtect(args []string) error {
	file := paths.Resolve().Protected
	registered, err := registeredIn(file)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		p := policy()
		fmt.Println("No AI tool with the claimtag hook may open these paths:")
		for _, path := range p.Protected {
			fmt.Println("  " + path)
		}
		if len(p.Logins) > 0 {
			fmt.Println("\nNor these, where other programs keep logins, or what was typed into them. A search")
			fmt.Println("that starts above one goes on, and what it prints of such a file is hidden:")
			for _, path := range p.Logins {
				fmt.Println("  " + path)
			}
			fmt.Println("\n'claimtag unprotect PATH' takes one of these off the list.")
		}
		return nil
	}
	list, err := protectAlso(registered, args)
	if err != nil {
		return err
	}
	return writeRegistered(file, list)
}

// registeredIn reads the list of registered paths. One that is there and
// cannot be read is no empty list: a new one in its place would protect less
// than the owner asked for.
func registeredIn(file string) ([]string, error) {
	if _, err := os.ReadFile(file); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("the list of protected paths could not be read, so the paths in it are not protected now: %w", err)
	}
	return hook.ReadRegistered(file), nil
}

// protectAlso adds paths to the list of registered ones. A file with the logins
// of another program that was taken off the list comes back by itself.
func protectAlso(list, args []string) ([]string, error) {
	home, _ := os.UserHomeDir()
	for _, a := range args {
		abs, err := filepath.Abs(a)
		if err != nil {
			return nil, err
		}
		if filepath.Dir(abs) == abs { // the top of a file system: / or C:\
			return nil, errors.New("the whole file system cannot be protected")
		}
		if abs != strings.TrimSpace(abs) || strings.ContainsAny(abs, "\r\n") {
			return nil, fmt.Errorf("%q cannot be kept in the list: a name that ends with a space, or has a line break in it, would be read as another one", abs)
		}
		before := len(list)
		list = slices.DeleteFunc(list, func(r string) bool { return r == "!"+abs })
		if len(list) == before || !hook.LiftsLogin(home, abs) {
			list = append(list, abs)
		}
	}
	return list, nil
}

// protectNoLonger takes paths off the list. changed is false when none of them
// was on it.
func protectNoLonger(list, args []string) (out []string, changed bool) {
	home, _ := os.UserHomeDir()
	for _, a := range args {
		abs, _ := filepath.Abs(a)
		before := len(list)
		list = slices.DeleteFunc(list, func(r string) bool { return r == abs })
		changed = changed || len(list) < before
		if hook.LiftsLogin(home, abs) && !slices.Contains(list, "!"+abs) {
			list, changed = append(list, "!"+abs), true
		}
	}
	return list, changed
}

func cmdUnprotect(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: claimtag unprotect PATH...")
	}
	// The list is the guard on the AI tools, so they do not get to shorten
	// it. Best effort: see identity.AITool.
	if tool := identity.AITool(identity.Self()); tool != "" {
		return fmt.Errorf("this command was started by %s, and taking a path off the protected list is for you alone. Run it yourself, in a terminal that no AI tool controls", tool)
	}
	file := paths.Resolve().Protected
	registered, err := registeredIn(file)
	if err != nil {
		return err
	}
	list, changed := protectNoLonger(registered, args)
	if !changed {
		return errors.New("none of these is on the list of what can be taken off it ('claimtag protect' shows it; ~/.aws, ~/.ssh and ~/.config/gcloud always stay)")
	}
	return writeRegistered(file, list)
}

func writeRegistered(file string, list []string) error {
	seen := map[string]bool{}
	var uniq []string
	for _, l := range list {
		if !seen[l] {
			seen[l] = true
			uniq = append(uniq, l)
		}
	}
	sort.Strings(uniq)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	body := "# Paths no AI tool with the claimtag hook may open. One absolute path per line.\n# A \"!\" in front takes a file with the logins of another program off the list.\n" + strings.Join(uniq, "\n") + "\n"
	// In one step: a list cut short by a crash would protect less than the owner asked for.
	target, _, err := writeTarget(change{path: file})
	if err != nil {
		return err
	}
	if err := writeFile(target, []byte(body), 0o600); err != nil {
		return err
	}
	off := 0
	for _, l := range uniq {
		if strings.HasPrefix(l, "!") {
			off++
		}
	}
	fmt.Printf("%d registered path(s), besides the defaults\n", len(uniq)-off)
	if off > 0 {
		fmt.Printf("%d taken off the list of files with logins of other programs\n", off)
	}
	return nil
}
