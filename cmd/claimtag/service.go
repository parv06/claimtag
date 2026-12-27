package main

import (
	"bufio"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"claimtag/internal/broker"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/paths"
)

func init() {
	register("service", "service install [options] | uninstall | status", "start the vault service when you sign in (the change is shown first)", cmdService)
}

// What starts the service at sign-in:
//
//	Linux    a systemd user unit, ~/.config/systemd/user/claimtagd.service
//	macOS    a launchd agent, ~/Library/LaunchAgents/io.claimtag.claimtagd.plist
//	Windows  an entry under HKEY_CURRENT_USER\...\CurrentVersion\Run
//
// All three run the service as you. None needs admin rights. The vault is
// locked after every start: run `claimtag unlock`.
const (
	launchdLabel   = "io.claimtag.claimtagd"
	windowsRunName = "claimtag"
)

const serviceUsage = `usage: claimtag service install [options] | uninstall | status

install takes these options for the service, and keeps the ones it has when
none is given:
  --broker 127.0.0.1:PORT   the same address after every start, for a tool that
                            has the address of a gate in its settings
  --gate NAME=https://HOST  one more gate to an AI service; may be given several
                            times, and then stands for all of them
  --gate-keys any|vault     vault: a gate passes on no key but the vault's.
                            any: any key, also from a container
  --gate-web on|off         off: a gate passes on nothing that has the AI service
                            search the web, open an address or call a server.
                            on: it does, also from a container
  --yes                     do not ask`

func cmdService(args []string) error {
	usage := errors.New(serviceUsage)
	if len(args) == 0 {
		return usage
	}
	fs := flag.NewFlagSet("service", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "")
	var given []string
	passes := func(name string) flag.Value { return passOn{name, &given} }
	fs.Var(passes("broker"), "broker", "")
	fs.Var(passes("gate"), "gate", "")
	fs.Var(passes("gate-keys"), "gate-keys", "")
	fs.Var(passes("gate-web"), "gate-web", "")
	if rest, err := parse(fs, args[1:]); err != nil || len(rest) > 0 || len(given) > 0 && args[0] != "install" {
		if err != nil && !errors.Is(err, flag.ErrHelp) {
			return err
		}
		return usage
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	// Without the service the hooks do not know the secrets, and its options
	// say what the broker and the gate let out. Best effort: see
	// identity.AITool.
	if tool := identity.AITool(identity.Self()); tool != "" && args[0] != "status" {
		return fmt.Errorf("this command was started by %s, and changing the vault's service is for you alone. Run it yourself, in a terminal that no AI tool controls", tool)
	}
	switch args[0] {
	case "install":
		return serviceInstall(home, given, *yes)
	case "uninstall":
		return serviceUninstall(home)
	case "status":
		return serviceStatus(home)
	}
	return usage
}

// passOn is an option that is checked here and given to the service.
type passOn struct {
	name string
	to   *[]string
}

func (p passOn) String() string { return "" }

func (p passOn) Set(value string) error {
	if err := serviceOptions[p.name](value); err != nil {
		return err
	}
	*p.to = append(*p.to, "--"+p.name, value)
	return nil
}

// serviceOptions are the options of claimtagd that 'service install' passes
// on, each with what is right for it. A wrong one would keep the service from
// starting at the next sign-in, when nobody looks.
var serviceOptions = map[string]func(string) error{
	"broker": func(v string) error {
		host, port, err := net.SplitHostPort(v)
		n, bad := strconv.ParseUint(port, 10, 16)
		if ip := net.ParseIP(host); err != nil || bad != nil || n > 0 && n < 1024 || ip == nil || ip.To4() == nil || !ip.IsLoopback() {
			return errors.New("the broker needs an address such as 127.0.0.1:7777, with a port from 1024 on")
		}
		return nil
	},
	"gate": func(v string) error { _, err := broker.ParseGate(v); return err },
	"gate-keys": func(v string) error {
		if v != "any" && v != "vault" {
			return errors.New("it is 'any' or 'vault'")
		}
		return nil
	},
	"gate-web": func(v string) error {
		if v != "on" && v != "off" {
			return errors.New("it is 'on' or 'off'")
		}
		return nil
	},
}

// withOptions returns the options that a service has, with the given ones in
// place of those of the same name.
func withOptions(has, given []string) []string {
	named := map[string]bool{}
	name := func(arg string) string { n, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "="); return n }
	for i := 0; i < len(given); i += 2 {
		named[name(given[i])] = true
	}
	var out []string
	for i := 0; i < len(has); i++ {
		if strings.HasPrefix(has[i], "-") && named[name(has[i])] {
			if !strings.Contains(has[i], "=") && i+1 < len(has) && !strings.HasPrefix(has[i+1], "-") {
				i++ // its value
			}
			continue
		}
		out = append(out, has[i])
	}
	return append(out, given...)
}

// daemonPath finds claimtagd next to this program.
func daemonPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	d := filepath.Join(filepath.Dir(exe), "claimtagd"+exeSuffix())
	if _, err := os.Stat(d); err != nil {
		return "", fmt.Errorf("claimtagd was not found next to claimtag (%s)", d)
	}
	return d, nil
}

func systemdUnitPath(home string) string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, "systemd", "user", "claimtagd.service")
}

func launchdPlistPath(home string) string {
	return filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist")
}

// systemdUnit is the user unit. Every part of the command is quoted, and a
// percent or a dollar sign is doubled, because systemd reads them specially.
func systemdUnit(daemon string, options ...string) string {
	quoted := ""
	for _, part := range append([]string{daemon}, options...) {
		quoted += ` "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`).Replace(part) + `"`
	}
	quoted = quoted[1:]
	return `[Unit]
Description=claimtag vault service

[Service]
ExecStart=` + quoted + `
Restart=on-failure
RestartSec=2
# The vault keeps its keys in locked memory and never writes a core file.
LimitCORE=0
NoNewPrivileges=yes

[Install]
WantedBy=default.target
`
}

// systemdOptions returns the options in a unit that is installed. It reads what
// systemdUnit writes, and what a person adds to it by hand.
func systemdOptions(unit string) []string {
	for line := range strings.Lines(unit) {
		command, ok := strings.CutPrefix(strings.TrimSpace(line), "ExecStart=")
		if !ok {
			continue
		}
		var parts []string
		part, quoted, begun := "", false, false
		for i := 0; i < len(command); i++ {
			switch c := command[i]; {
			case c == '\\' && i+1 < len(command), (c == '%' || c == '$') && i+1 < len(command) && command[i+1] == c:
				i++
				part += command[i : i+1]
			case c == '"':
				quoted, begun = !quoted, true
			case c == ' ' && !quoted:
				if begun {
					parts = append(parts, part)
				}
				part, begun = "", false
			default:
				part, begun = part+string(c), true
			}
		}
		if begun {
			parts = append(parts, part)
		}
		return parts[min(1, len(parts)):]
	}
	return nil
}

// launchdPlist is the launchd agent. launchd restarts the service when it
// ends with an error, and not when you stop it.
func launchdPlist(daemon, logFile string, options ...string) string {
	esc := func(s string) string {
		var b strings.Builder
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	program := ""
	for _, part := range append([]string{daemon}, options...) {
		program += "\t\t<string>" + esc(part) + "</string>\n"
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + launchdLabel + `</string>
	<key>ProgramArguments</key>
	<array>
` + program + `	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>ProcessType</key>
	<string>Background</string>
	<key>StandardErrorPath</key>
	<string>` + esc(logFile) + `</string>
</dict>
</plist>
`
}

// launchdOptions returns the options in an agent that is installed.
func launchdOptions(plist string) []string {
	_, after, ok := strings.Cut(plist, "<key>ProgramArguments</key>")
	program, _, closed := strings.Cut(after, "</array>")
	if !ok || !closed {
		return nil
	}
	var parts []string
	for d := xml.NewDecoder(strings.NewReader(program)); ; {
		token, err := d.Token()
		if err != nil {
			break
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "string" {
			var part string
			if d.DecodeElement(&part, &start) != nil {
				break
			}
			parts = append(parts, part)
		}
	}
	return parts[min(1, len(parts)):]
}

// windowsRunCommand is the command line Windows runs at sign-in. The options
// hold no space and no quotation mark: they were checked.
func windowsRunCommand(daemon string, options ...string) string {
	return strings.Join(append([]string{`"` + daemon + `"`, "--background"}, options...), " ")
}

// windowsOptions returns the options in the command line that is registered.
func windowsOptions(command string) []string {
	_, after, ok := strings.Cut(strings.TrimPrefix(command, `"`), `"`)
	if !ok {
		return nil
	}
	return slices.DeleteFunc(strings.Fields(after), func(o string) bool { return o == "--background" })
}

func serviceInstall(home string, given []string, yes bool) error {
	daemon, err := daemonPath()
	if err != nil {
		return err
	}
	fmt.Println("This starts the vault service (" + daemon + ") each time you sign in, as you.")
	fmt.Println("The vault is locked after every start; `claimtag unlock` opens it.")
	switch runtime.GOOS {
	case "linux":
		path := systemdUnitPath(home)
		old, _ := os.ReadFile(path)
		options := withOptions(systemdOptions(string(old)), given)
		content := systemdUnit(daemon, options...)
		then := []string{"enable", "--now"}
		if string(old) != content {
			summary := []string{"a systemd user unit that runs " + strings.Join(append([]string{"claimtagd"}, options...), " "), "then: systemctl --user enable --now claimtagd"}
			if len(old) > 0 {
				then = []string{"restart"}
				summary[1] = "then: systemctl --user restart claimtagd, after which the vault is locked"
			}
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
		return runQuiet("systemctl", append(append([]string{"--user"}, then...), "claimtagd.service")...)
	case "darwin":
		path := launchdPlistPath(home)
		logFile := filepath.Join(home, "Library", "Logs", "claimtag", "claimtagd.log")
		old, _ := os.ReadFile(path)
		options := withOptions(launchdOptions(string(old)), given)
		content := launchdPlist(daemon, logFile, options...)
		if string(old) != content {
			if err := applyChanges([]change{{path: path, content: []byte(content), mode: 0o644,
				summary: []string{"a launchd agent that runs " + strings.Join(append([]string{"claimtagd"}, options...), " "), "then: launchctl bootstrap gui/" + strconv.Itoa(os.Getuid()) + " <this file>"}}}, yes); err != nil {
				return err
			}
		}
		if now, err := os.ReadFile(path); err != nil || string(now) != content {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(logFile), 0o700); err != nil {
			return err
		}
		domain := "gui/" + strconv.Itoa(os.Getuid())
		_ = runQuiet("launchctl", "bootout", domain+"/"+launchdLabel) // an older copy, if one is loaded
		return runQuiet("launchctl", "bootstrap", domain, path)
	case "windows":
		old, _ := runAtSignIn(windowsRunName)
		options := withOptions(windowsOptions(old), given)
		command := windowsRunCommand(daemon, options...)
		if old != command {
			fmt.Println("\nclaimtag can write this for you:")
			fmt.Println("\n  HKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Run")
			fmt.Println("    " + windowsRunName + " = " + command)
			if !yes && !confirm("\nWrite this? [y/N] ") {
				fmt.Println("Nothing was written.")
				return nil
			}
			if err := setRunAtSignIn(windowsRunName, command); err != nil {
				return err
			}
			fmt.Println("wrote the registry value")
		}
		if _, err := ipc.Call(paths.ClientSocket(), &ipc.Request{Op: ipc.OpStatus}); err == nil {
			if old != command {
				fmt.Println("The service that runs now keeps its options until it ends: sign out and in, or end claimtagd in Task Manager.")
			}
			return nil // already running
		}
		return startDetached(daemon, append([]string{"--background"}, options...)...)
	}
	return fmt.Errorf("starting at sign-in is not set up for %s; start claimtagd yourself", runtime.GOOS)
}

func serviceUninstall(home string) error {
	switch runtime.GOOS {
	case "linux":
		_ = runQuiet("systemctl", "--user", "disable", "--now", "claimtagd.service")
		return removeIfThere(systemdUnitPath(home))
	case "darwin":
		_ = runQuiet("launchctl", "bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+launchdLabel)
		return removeIfThere(launchdPlistPath(home))
	case "windows":
		if err := removeRunAtSignIn(windowsRunName); err != nil {
			return err
		}
		fmt.Println("removed the registry value; a running service stops at sign-out, or end claimtagd in Task Manager")
		return nil
	}
	return fmt.Errorf("nothing to remove on %s", runtime.GOOS)
}

func serviceStatus(home string) error {
	installed := false
	switch runtime.GOOS {
	case "linux":
		_, err := os.Stat(systemdUnitPath(home))
		installed = err == nil
	case "darwin":
		_, err := os.Stat(launchdPlistPath(home))
		installed = err == nil
	case "windows":
		_, installed = runAtSignIn(windowsRunName)
	}
	fmt.Println("starts at sign-in:", yesNo(installed))
	_, err := ipc.Call(paths.ClientSocket(), &ipc.Request{Op: ipc.OpStatus})
	fmt.Println("running now:      ", yesNo(err == nil))
	return nil
}

// confirm asks a yes-or-no question on the terminal. Without a terminal the answer is no.
func confirm(prompt string) bool {
	if !stdinIsTerminal() {
		fmt.Println("\nRun again with --yes to write it.")
		return false
	}
	fmt.Print(prompt)
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(answer))
	return a == "y" || a == "yes"
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func removeIfThere(path string) error {
	err := os.Remove(path)
	if err == nil {
		fmt.Println("removed " + path)
		return nil
	}
	if os.IsNotExist(err) {
		fmt.Println("nothing to remove: " + path + " is not there")
		return nil
	}
	return err
}

// runQuiet runs a system tool and shows its output only when it fails.
func runQuiet(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
