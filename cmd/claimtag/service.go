package main

import (
	"bufio"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"claimtag/internal/ipc"
	"claimtag/internal/paths"
)

func init() {
	register("service", "service install | uninstall | status", "start the vault service when you sign in (the change is shown first)", cmdService)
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

func cmdService(args []string) error {
	usage := errors.New("usage: claimtag service install [--yes] | uninstall | status")
	if len(args) == 0 {
		return usage
	}
	fs := flag.NewFlagSet("service", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "")
	if _, err := parse(fs, args[1:]); err != nil {
		return usage
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	switch args[0] {
	case "install":
		return serviceInstall(home, *yes)
	case "uninstall":
		return serviceUninstall(home)
	case "status":
		return serviceStatus(home)
	}
	return usage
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

// systemdUnit is the user unit. The path is quoted, and a percent sign is
// doubled, because systemd reads both specially.
func systemdUnit(daemon string) string {
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`).Replace(daemon) + `"`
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

// launchdPlist is the launchd agent. launchd restarts the service when it
// ends with an error, and not when you stop it.
func launchdPlist(daemon, logFile string) string {
	esc := func(s string) string {
		var b strings.Builder
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + launchdLabel + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + esc(daemon) + `</string>
	</array>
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

// windowsRunCommand is the command line Windows runs at sign-in.
func windowsRunCommand(daemon string) string {
	return `"` + daemon + `" --background`
}

func serviceInstall(home string, yes bool) error {
	daemon, err := daemonPath()
	if err != nil {
		return err
	}
	fmt.Println("This starts the vault service (" + daemon + ") each time you sign in, as you.")
	fmt.Println("The vault is locked after every start; `claimtag unlock` opens it.")
	switch runtime.GOOS {
	case "linux":
		path := systemdUnitPath(home)
		content := systemdUnit(daemon)
		if old, err := os.ReadFile(path); err != nil || string(old) != content {
			if err := applyChanges([]change{{path: path, content: []byte(content), mode: 0o644,
				summary: []string{"a systemd user unit that runs claimtagd", "then: systemctl --user enable --now claimtagd"}}}, yes); err != nil {
				return err
			}
		}
		if now, err := os.ReadFile(path); err != nil || string(now) != content {
			return nil // the answer was no
		}
		if err := runQuiet("systemctl", "--user", "daemon-reload"); err != nil {
			return fmt.Errorf("the unit was written, but systemd for your user did not answer: %w", err)
		}
		return runQuiet("systemctl", "--user", "enable", "--now", "claimtagd.service")
	case "darwin":
		path := launchdPlistPath(home)
		logFile := filepath.Join(home, "Library", "Logs", "claimtag", "claimtagd.log")
		content := launchdPlist(daemon, logFile)
		if old, err := os.ReadFile(path); err != nil || string(old) != content {
			if err := applyChanges([]change{{path: path, content: []byte(content), mode: 0o644,
				summary: []string{"a launchd agent that runs claimtagd", "then: launchctl bootstrap gui/" + strconv.Itoa(os.Getuid()) + " <this file>"}}}, yes); err != nil {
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
		command := windowsRunCommand(daemon)
		if old, ok := runAtSignIn(windowsRunName); !ok || old != command {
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
			return nil // already running
		}
		return startDetached(daemon, "--background")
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
