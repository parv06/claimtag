package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/clip"
	"claimtag/internal/ipc"
	"claimtag/internal/secmem"
	"claimtag/internal/x11"
)

func init() {
	register("clipboard", "clipboard watch | copy NAME | install | uninstall | status",
		"swap a copied secret for its mask (Linux: X11, and Wayland desktops through XWayland)", cmdClipboard)
}

const clipboardHelp = `usage: claimtag clipboard watch [--primary]
       claimtag clipboard copy NAME [--seconds N]
       claimtag clipboard install [--primary] [--yes] | uninstall | status

watch    Runs until stopped. When you copy text that holds a secret the vault
         knows, the clipboard is taken over with the same text, masked.
         Pictures, files and text without a secret are left alone.
         --primary also guards what you mark with the mouse and paste with
         the middle button.
copy     Puts the original of NAME on the clipboard for one paste, after the
         passphrase is entered again. It is cleared after that paste, or
         after 30 seconds (--seconds, at most 300). The guard leaves it alone.
install  Starts 'clipboard watch' each time you sign in to the desktop
         (a systemd user unit; the file is shown first).

The swap comes just after the copy: a program that reads the clipboard in
that moment, as a clipboard history tool does, gets the original. The vault
has to be unlocked for a copy to be checked.

This needs an X11 display. On a Wayland desktop it works through XWayland
where the desktop keeps the two clipboards in step; docs/CLIPBOARD.md says
which desktops were tested. macOS and Windows are not supported yet.`

const clipboardUnit = "claimtag-clipboard.service"

// An exit status that means "this cannot work here", as opposed to a lost
// connection. The unit does not start the guard again after it.
const exitNoDisplay = 3

func cmdClipboard(args []string) error {
	usage := errors.New(clipboardHelp)
	if len(args) == 0 {
		return usage
	}
	fs := flag.NewFlagSet("clipboard", flag.ContinueOnError)
	primary := fs.Bool("primary", false, "")
	seconds := fs.Int("seconds", 30, "")
	yes := fs.Bool("yes", false, "")
	fd := passFlag(fs)
	pos, err := parse(fs, args[1:])
	if err != nil {
		return usage
	}
	switch runtime.GOOS {
	case "linux", "freebsd", "netbsd", "openbsd", "dragonfly":
	default:
		return fmt.Errorf("the clipboard guard is not built for %s yet; it needs an X11 display", runtime.GOOS)
	}
	switch args[0] {
	case "watch":
		if len(pos) != 0 {
			return usage
		}
		return clipboardWatch(*primary)
	case "copy":
		if len(pos) != 1 {
			return usage
		}
		if *seconds < 1 || *seconds > 300 {
			return errors.New("--seconds takes a number from 1 to 300")
		}
		return clipboardCopy(pos[0], time.Duration(*seconds)*time.Second, *fd)
	case "install", "uninstall", "status":
		if len(pos) != 0 {
			return usage
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		switch args[0] {
		case "install":
			return clipboardInstall(home, *primary, *yes)
		case "uninstall":
			_ = runQuiet("systemctl", "--user", "disable", "--now", clipboardUnit)
			return removeIfThere(clipboardUnitPath(home))
		}
		return clipboardStatus(home)
	}
	return usage
}

// display returns the X11 display to use, or says why there is none.
func display() (string, error) {
	if d := os.Getenv("DISPLAY"); d != "" {
		return d, nil
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return "", errors.New("no X11 display is set (DISPLAY is empty). This is a Wayland session without XWayland, and the clipboard guard needs XWayland")
	}
	return "", errors.New("no X11 display is set (DISPLAY is empty). Run this inside your desktop session")
}

func clipboardWatch(primary bool) error {
	d, err := display()
	if err != nil {
		fmt.Fprintln(os.Stderr, "claimtag: "+err.Error())
		os.Exit(exitNoDisplay)
	}
	g := &clip.Guard{
		Display: d,
		Primary: primary,
		Mask: func(text []byte) ([]byte, int, error) {
			resp, err := call(&ipc.Request{Op: ipc.OpMaskText, Text: text,
				Claimed: &audit.Claimed{Agent: "clipboard", Event: "copy", PID: os.Getpid()}})
			if err != nil {
				return nil, 0, err
			}
			return resp.Text, len(resp.Hits), nil
		},
		Logf: func(format string, a ...any) {
			fmt.Fprintln(os.Stderr, "claimtag clipboard: "+fmt.Sprintf(format, a...))
		},
	}
	return g.Run()
}

func clipboardCopy(name string, limit time.Duration, fd int) error {
	d, err := display()
	if err != nil {
		return err
	}
	pass, err := readPassphrase("Passphrase, again, to put "+name+" on the clipboard: ", fd)
	if err != nil {
		return err
	}
	resp, err := call(&ipc.Request{Op: ipc.OpReveal, Name: name, Passphrase: pass})
	secmem.Wipe(pass)
	if err != nil {
		return err
	}
	// The original is held in locked memory for as long as it is offered.
	value, err := secmem.From(resp.Value)
	secmem.Wipe(resp.Value)
	if err != nil {
		return err
	}
	// Told to stop, by Ctrl-C or by the terminal closing, the clipboard is
	// cleared before this program ends.
	stop, told := make(chan struct{}), make(chan os.Signal, 1)
	signal.Notify(told, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	var by os.Signal
	go func() {
		by = <-told
		close(stop)
	}()
	r := &clip.Release{Display: d, Value: value.Bytes(), For: limit, Stop: stop, Ready: func() {
		fmt.Fprintf(os.Stderr, "%s is on the clipboard for one paste, or %d seconds at most.\n", name, int(limit.Seconds()))
	}}
	pasted, err := r.Run()
	value.Free()
	switch {
	case errors.Is(err, clip.ErrStopped):
		fmt.Fprintln(os.Stderr, "Stopped. The clipboard no longer holds it.")
		code := 1
		if n, ok := by.(syscall.Signal); ok {
			code = 128 + int(n) // as a shell reports a program that a signal ended
		}
		os.Exit(code)
	case err != nil:
		return err
	case pasted:
		fmt.Fprintln(os.Stderr, "Pasted once. The clipboard no longer holds it.")
	default:
		fmt.Fprintln(os.Stderr, "Not pasted. The clipboard no longer holds it.")
	}
	return nil
}

func clipboardUnitPath(home string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "systemd", "user", clipboardUnit)
}

// clipboardUnitText is the systemd user unit. It belongs to the desktop
// session: started when you sign in to it, stopped when you sign out. A lost
// connection to the display starts it again; a missing display does not.
func clipboardUnitText(program string, primary bool) string {
	command := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`).Replace(program) + `" clipboard watch`
	if primary {
		command += " --primary"
	}
	return `[Unit]
Description=claimtag clipboard guard
PartOf=graphical-session.target
After=graphical-session.target

[Service]
ExecStart=` + command + `
Restart=on-failure
RestartSec=3
RestartPreventExitStatus=` + fmt.Sprint(exitNoDisplay) + `
LimitCORE=0
NoNewPrivileges=yes

[Install]
WantedBy=graphical-session.target
`
}

func clipboardInstall(home string, primary, yes bool) error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(program); err == nil {
		program = resolved
	}
	fmt.Println("This starts the clipboard guard (" + program + " clipboard watch) each time you sign in to the desktop.")
	fmt.Println("It reads every text you copy, in memory, to look for secrets the vault knows. What you copy is not stored and")
	fmt.Println("not written to any log. The audit log gets one line for each copy, saying which secrets were found in it.")
	path := clipboardUnitPath(home)
	content := clipboardUnitText(program, primary)
	if old, err := os.ReadFile(path); err != nil || string(old) != content {
		// The whole file is shown: it is short, and it starts a program
		// that reads what you copy.
		summary := []string{"a systemd user unit that runs the clipboard guard:", ""}
		for _, line := range strings.Split(strings.TrimRight(content, "\n"), "\n") {
			summary = append(summary, "    "+line)
		}
		summary = append(summary, "", "then: systemctl --user enable --now "+clipboardUnit)
		if err := applyChanges([]change{{path: path, content: []byte(content), mode: 0o644, summary: summary}}, yes); err != nil {
			return err
		}
	}
	if now, err := os.ReadFile(path); err != nil || string(now) != content {
		return nil // the answer was no
	}
	if err := runQuiet("systemctl", "--user", "daemon-reload"); err != nil {
		return fmt.Errorf("the unit was written, but systemd for your user did not answer: %w", err)
	}
	return runQuiet("systemctl", "--user", "enable", "--now", clipboardUnit)
}

func clipboardStatus(home string) error {
	_, err := os.Stat(clipboardUnitPath(home))
	fmt.Println("starts at sign-in:   ", yesNo(err == nil))
	fmt.Println("running now:         ", yesNo(runQuiet("systemctl", "--user", "is-active", "--quiet", clipboardUnit) == nil))
	d, err := display()
	if err != nil {
		fmt.Println("display:              none.", err)
		return nil
	}
	kind, wayland := "X11", os.Getenv("WAYLAND_DISPLAY") != ""
	if wayland {
		kind = "XWayland, under a Wayland desktop"
	}
	fmt.Printf("display:              %s (%s)\n", d, kind)
	if desktop := os.Getenv("XDG_CURRENT_DESKTOP"); wayland && !strings.Contains(strings.ToUpper(desktop), "GNOME") {
		// Only GNOME's window manager is known to pass an X11 program's
		// clipboard on to Wayland programs while that program has no focus.
		fmt.Printf("desktop:              %s. Not tested: a Wayland desktop other than GNOME may not let the guard change the clipboard\n", desktop)
	}
	// Only the connection is tried. The clipboard is not read.
	x, err := x11.Dial(d, "")
	if err != nil {
		fmt.Println("can be watched:       no:", err)
		return nil
	}
	defer x.Close()
	fmt.Println("can be watched:      ", yesNo(x.HasSelectionEvents()))
	return nil
}
