//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type doctorReport struct {
	Checks []struct {
		Section, Level, What, Fix string
	}
	Failures, Warnings int
}

// find returns the level of the first check whose text holds every word.
func (r doctorReport) find(words ...string) string {
next:
	for _, c := range r.Checks {
		for _, w := range words {
			if !strings.Contains(c.What, w) {
				continue next
			}
		}
		return c.Level
	}
	return ""
}

func (w *world) doctor(t *testing.T, project string) (doctorReport, result) {
	t.Helper()
	res := w.run("", "", "doctor", "--project", project, "--json")
	var r doctorReport
	if err := json.Unmarshal([]byte(res.stdout), &r); err != nil {
		t.Fatalf("doctor's report is not JSON: %v\n%s%s", err, res.stdout, res.stderr)
	}
	return r, res
}

// 'claimtag doctor' is tried against a set-up that is taken apart and put
// together again piece by piece: each fault has to show, with its fix, and
// has to go away when the fix is applied.
func TestDoctor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts as stand-ins for AI tools")
	}
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]
	proj := t.TempDir()
	tools := t.TempDir() // stand-ins for AI tools go here
	// Only this folder, the build and the system's own programs: which AI
	// tools this machine has must not change the result.
	w.searchPath = strings.Join([]string{tools, binDir, "/usr/bin", "/bin"}, string(os.PathListSeparator))
	w.ok("", "", "lock")
	w.ok("", fx.Passphrase, "unlock")

	// A healthy set-up with no AI tool.
	r, res := w.doctor(t, proj)
	if res.code != 0 || r.Failures != 0 {
		t.Fatalf("a healthy set-up: exit %d\n%s", res.code, res.stdout)
	}
	for _, want := range [][]string{
		{"answers on"}, {"unlocked", "3 secret(s)"}, {"the broker listens"}, {"the vault file is yours alone"},
		{"on PATH"}, {"the hook refuses a read of ~/.ssh"}, {"no secret found"},
	} {
		if r.find(want...) != "ok" {
			t.Errorf("not reported as ok: %v\n%s", want, res.stdout)
		}
	}
	if r.find("no AI tool was found") != "info" || r.find("no browser is connected") != "info" {
		t.Errorf("AI tools or browsers:\n%s", res.stdout)
	}
	// A list of files to leave out may have come with the project.
	aside := filepath.Join(proj, ".claimtagignore")
	os.WriteFile(aside, []byte("# x\nfixtures/\na\nb\nc\n"), 0o600)
	if r, res = w.doctor(t, proj); r.find(".claimtagignore sets files of this project aside", `"fixtures/", "a", "b", 1 more`) != "info" {
		t.Errorf("the list of files that are left out:\n%s", res.stdout)
	}
	os.Remove(aside)
	// The clipboard is spoken of only where there is a desktop, and the
	// guard counts as set up once its unit is there.
	if r.find("clipboard") != "" {
		t.Errorf("the clipboard was reported with no display set:\n%s", res.stdout)
	}
	w.extraEnv = []string{"DISPLAY=:77"} // never connected to
	if runtime.GOOS != "linux" {
		// The clipboard guard exists for Linux only (docs/PLATFORMS.md). On
		// another system the check-up must not speak of one, whatever the
		// environment says: a line about a guard that cannot be installed
		// would send the user looking for it.
		if r, res = w.doctor(t, proj); r.find("clipboard") != "" || res.code != 0 {
			t.Errorf("the clipboard guard is spoken of on %s, where there is none:\n%s", runtime.GOOS, res.stdout)
		}
	} else {
		if r, res = w.doctor(t, proj); r.find("the clipboard is not guarded") != "info" {
			t.Errorf("a desktop without the guard:\n%s", res.stdout)
		}
		// A unit file alone does not make a guard: it may be switched off, or
		// have stopped at a fault. The session's service manager is asked, and
		// here a stand-in answers for it from two files.
		unit := filepath.Join(w.home, ".config", "systemd", "user", "claimtag-clipboard.service")
		os.MkdirAll(filepath.Dir(unit), 0o700)
		os.WriteFile(unit, []byte("[Unit]\n"), 0o600)
		os.WriteFile(filepath.Join(tools, "systemctl"), []byte(`#!/bin/sh
[ "$1" = --user ] && [ "$3" = claimtag-clipboard.service ] || exit 64
case "$2" in
  is-active)  cat "$(dirname "$0")/active" 2>/dev/null ;;
  is-enabled) cat "$(dirname "$0")/enabled" 2>/dev/null ;;
  *) exit 64 ;;
esac
`), 0o755)
		answers := func(active, enabled string) {
			for name, text := range map[string]string{"active": active, "enabled": enabled} {
				if text == "" {
					os.Remove(filepath.Join(tools, name))
				} else {
					os.WriteFile(filepath.Join(tools, name), []byte(text+"\n"), 0o644)
				}
			}
		}
		for _, c := range []struct{ active, enabled, level, says string }{
			{"", "", "info", "whether the guard is running could not be asked"},
			{"active", "enabled", "ok", "the clipboard guard is running and starts when you sign in"},
			{"failed", "enabled", "warn", "installed but not running (state: failed)"},
			{"inactive", "enabled", "warn", "installed but not running (state: inactive)"},
			{"inactive", "disabled", "warn", "installed but not switched on"},
			{"active", "disabled", "warn", "running now, but is not set to start when you sign in"},
		} {
			answers(c.active, c.enabled)
			if r, res = w.doctor(t, proj); r.find(c.says) != c.level || res.code != 0 {
				t.Errorf("the guard's unit with the service manager saying %q and %q: want %s %q, exit %d\n%s", c.active, c.enabled, c.level, c.says, res.code, res.stdout)
			}
			if c.level != "ok" && r.find("a copied secret is swapped") == "ok" {
				t.Errorf("the guard is called ok although the service manager says %q and %q:\n%s", c.active, c.enabled, res.stdout)
			}
		}
		answers("", "")
		os.Remove(filepath.Join(tools, "systemctl"))
		os.Remove(unit)
	}
	w.extraEnv = nil

	// The file-open guard is spoken of only where it is installed, and
	// its state is taken from the file that a running guard writes.
	if runtime.GOOS == "linux" {
		status := filepath.Join(w.home, "guard-status.json")
		w.extraEnv = []string{"CLAIMTAG_GUARD_STATUS=" + status}
		with := w.searchPath
		w.searchPath = strings.Join([]string{tools, "/usr/bin", "/bin"}, string(os.PathListSeparator))
		if r, res = w.doctor(t, proj); r.find("file-open guard") != "" {
			t.Errorf("the file-open guard was reported although it is not installed:\n%s", res.stdout)
		}
		w.searchPath = with
		os.WriteFile(filepath.Join(tools, "claimtag-guard"), []byte("#!/bin/sh\n"), 0o755) // looked up, never run
		if r, res = w.doctor(t, proj); res.code != 0 || r.find("the file-open guard is installed and off") != "info" {
			t.Errorf("the guard installed and off: exit %d\n%s", res.code, res.stdout)
		}
		write := func(body string) {
			os.WriteFile(status, []byte(fmt.Sprintf(body, os.Getpid())), 0o644)
		}
		write(`{"pid":%d,"mode":"enforce","files":7,"folders":3,"process_events":true}`)
		if r, res = w.doctor(t, proj); r.find("the file-open guard is running: 7 file(s)") != "ok" {
			t.Errorf("the guard running:\n%s", res.stdout)
		}
		write(`{"pid":%d,"mode":"observe","files":7,"process_events":true}`)
		if r, res = w.doctor(t, proj); r.find("observe mode") != "warn" {
			t.Errorf("the guard observing:\n%s", res.stdout)
		}
		write(`{"pid":%d,"mode":"enforce","files":7,"process_events":false}`)
		if r, res = w.doctor(t, proj); r.find("no process events") != "warn" {
			t.Errorf("the guard without process events:\n%s", res.stdout)
		}
		write(`{"pid":%d,"mode":"enforce","files":7,"process_events":true,"not_all":true}`)
		if r, res = w.doctor(t, proj); r.find("more files are listed than it marks") != "warn" {
			t.Errorf("the guard with more files than it marks:\n%s", res.stdout)
		}
		// A status file left by a guard that is gone counts as off.
		os.WriteFile(status, []byte(`{"pid":2147483600,"mode":"enforce","files":7,"process_events":true}`), 0o644)
		if r, res = w.doctor(t, proj); r.find("the file-open guard is installed and off") != "info" {
			t.Errorf("a status file of a guard that is gone:\n%s", res.stdout)
		}
		os.Remove(filepath.Join(tools, "claimtag-guard"))
		os.Remove(status)
		w.extraEnv = nil
	}
	// The same for people: sections, a fix under what needs one, a count.
	text := w.ok("", "", "doctor", "--project", proj).stdout
	if !strings.Contains(text, "\nThe vault service\n") || !strings.Contains(text, "  ok    answers on") || !strings.Contains(text, "0 failure(s)") {
		t.Errorf("the report for people:\n%s", text)
	}

	// Claude Code, in an old version, with nothing set up.
	claude := filepath.Join(tools, "claude")
	os.WriteFile(claude, []byte("#!/bin/sh\necho '2.1.200 (Claude Code)'\n"), 0o755)
	r, res = w.doctor(t, proj)
	if r.find("Claude Code", "plugin is not switched on") != "warn" || r.find("Claude Code", "deny rule(s)", "missing") != "warn" ||
		r.find("Claude Code 2.1.200 is older than 2.1.332") != "warn" || res.code != 0 {
		t.Errorf("Claude Code with nothing set up: exit %d\n%s", res.code, res.stdout)
	}
	// The fixes doctor names: the installer writes the rules, the plugin is
	// switched on, the tool is updated.
	w.ok("", "", "agents", "install", "claude-code", "--yes")
	settings := filepath.Join(w.home, ".claude", "settings.json")
	raw, _ := os.ReadFile(settings)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("the installer's settings file: %v", err)
	}
	doc["enabledPlugins"] = map[string]any{"claimtag@claimtag": true}
	raw, _ = json.Marshal(doc)
	os.WriteFile(settings, raw, 0o600)
	os.WriteFile(claude, []byte("#!/bin/sh\necho '2.1.358 (Claude Code)'\n"), 0o755)
	r, res = w.doctor(t, proj)
	if r.find("Claude Code", "switched on") != "ok" || r.find("Claude Code", "deny rules cover every protected path") != "ok" ||
		r.find("Claude Code 2.1.358 stops the action") != "ok" || r.Warnings != 0 {
		t.Errorf("Claude Code set up: \n%s", res.stdout)
	}

	// A settings file that is there and cannot be used is said, and is not
	// taken for a tool that is not set up. Its content is not shown.
	good, _ := os.ReadFile(settings)
	os.WriteFile(settings, []byte(`{"permissions": {"deny": ["Read(~/.ssh/**)"], "note": "FAKE-doctor-settings-token" `), 0o600)
	r, res = w.doctor(t, proj)
	if r.find("settings.json", "is not valid JSON") != "warn" || res.code != 0 {
		t.Errorf("a settings file that is not JSON: exit %d\n%s", res.code, res.stdout)
	}
	if strings.Contains(res.stdout+res.stderr, "FAKE-doctor-settings-token") {
		t.Error("the report shows content of the settings file")
	}
	if os.Getuid() != 0 { // root reads any file
		os.WriteFile(settings, good, 0o600)
		os.Chmod(settings, 0)
		r, res = w.doctor(t, proj)
		if r.find("settings.json", "could not be read (permission denied)") != "warn" {
			t.Errorf("a settings file that cannot be read:\n%s", res.stdout)
		}
		n := 0
		for _, c := range r.Checks {
			if strings.Contains(c.What, "could not be read") {
				n++
			}
		}
		if n != 1 {
			t.Errorf("the unreadable file is reported %d times, want once:\n%s", n, res.stdout)
		}
		os.Chmod(settings, 0o600)
	}
	os.WriteFile(settings, good, 0o600)
	if r, res = w.doctor(t, proj); r.Warnings != 0 {
		t.Errorf("the settings file put back:\n%s", res.stdout)
	}

	// A tool that is set up per project.
	os.Mkdir(filepath.Join(proj, ".cursor"), 0o700)
	if r, res = w.doctor(t, proj); r.find("Grok Build", "no claimtag hooks in this project") != "warn" {
		t.Errorf("a project tool with no hooks:\n%s", res.stdout)
	}
	w.ok("", "", "agents", "install", "grok-build", "--project", proj, "--yes")
	if r, res = w.doctor(t, proj); r.find("Grok Build", "hooks are set up") != "ok" {
		t.Errorf("a project tool with hooks:\n%s", res.stdout)
	}

	// An original in the project is a failure, and names the next command.
	env := filepath.Join(proj, ".env")
	os.WriteFile(env, []byte("KEY="+secret.Value+"\n"), 0o600)
	r, res = w.doctor(t, proj)
	if res.code == 0 || r.Failures != 1 || r.find("1 original(s)", "written in this project") != "fail" {
		t.Errorf("an original in the project: exit %d\n%s", res.code, res.stdout)
	}
	assertNoOriginal(t, "doctor's report", []byte(res.stdout+res.stderr))
	w.ok("", "", "mask-file", env)
	if r, res = w.doctor(t, proj); res.code != 0 || r.find("no secret found") != "ok" {
		t.Errorf("after masking: exit %d\n%s", res.code, res.stdout)
	}

	// A repository: the git hook is offered, then seen.
	if _, err := exec.LookPath("git"); err == nil {
		cmd := exec.Command("git", "-C", proj, "init", "-q")
		cmd.Env = append(w.env(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git init: %s", out)
		}
		if r, res = w.doctor(t, proj); r.find("commits are not checked") != "info" {
			t.Errorf("a repository with no hook:\n%s", res.stdout)
		}
		w.ok("", "", "precommit", "install", "--project", proj, "--yes")
		if r, res = w.doctor(t, proj); r.find("commits are checked by a git hook") != "ok" {
			t.Errorf("a repository with the hook:\n%s", res.stdout)
		}
	}

	// A vault file that others can read.
	vault := filepath.Join(w.home, "vault.json")
	os.Chmod(vault, 0o644)
	if r, res = w.doctor(t, proj); res.code == 0 || r.find("vault.json can be read by other users") != "fail" {
		t.Errorf("an open vault file: exit %d\n%s", res.code, res.stdout)
	}
	os.Chmod(vault, 0o600)

	// A locked vault is said, not failed.
	w.ok("", "", "lock")
	if r, res = w.doctor(t, proj); res.code != 0 || r.find("the vault is locked") != "info" {
		t.Errorf("a locked vault: exit %d\n%s", res.code, res.stdout)
	}

	// The command is not on PATH: the hooks could not start it.
	w.searchPath = strings.Join([]string{tools, "/usr/bin", "/bin"}, string(os.PathListSeparator))
	if r, res = w.doctor(t, proj); res.code == 0 || r.find("'claimtag' is not on PATH") != "fail" {
		t.Errorf("the command off PATH: exit %d\n%s", res.code, res.stdout)
	}
	w.searchPath = strings.Join([]string{tools, binDir, "/usr/bin", "/bin"}, string(os.PathListSeparator))

	// No service at all.
	cmd := exec.Command(filepath.Join(binDir, "claimtag"), "doctor", "--project", proj, "--json")
	empty := t.TempDir()
	cmd.Env = []string{"CLAIMTAG_HOME=" + empty, "HOME=" + empty, "PATH=" + w.searchPath}
	out, err := cmd.Output()
	var down doctorReport
	if json.Unmarshal(out, &down) != nil || err == nil || down.find("no answer on") != "fail" {
		t.Errorf("no service: %v\n%s", err, out)
	}
	w.assertClean()
}
