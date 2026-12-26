package main

import (
	"encoding/xml"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"claimtag/internal/paths"
)

func TestNativeMessagingDirPerSystem(t *testing.T) {
	none := func(string) string { return "" }
	j := filepath.Join
	for _, c := range []struct {
		goos, browser, want string
	}{
		{"linux", "chrome", j("/h", ".config", "google-chrome", "NativeMessagingHosts")},
		{"linux", "edge", j("/h", ".config", "microsoft-edge", "NativeMessagingHosts")},
		{"linux", "firefox", j("/h", ".mozilla", "native-messaging-hosts")},
		{"darwin", "chrome", j("/h", "Library", "Application Support", "Google", "Chrome", "NativeMessagingHosts")},
		{"darwin", "edge", j("/h", "Library", "Application Support", "Microsoft Edge", "NativeMessagingHosts")},
		{"darwin", "brave", j("/h", "Library", "Application Support", "BraveSoftware", "Brave-Browser", "NativeMessagingHosts")},
		{"darwin", "firefox", j("/h", "Library", "Application Support", "Mozilla", "NativeMessagingHosts")},
		{"windows", "chrome", j("/h", "AppData", "Local", "claimtag", "native-messaging", "chrome")},
		{"windows", "firefox", j("/h", "AppData", "Local", "claimtag", "native-messaging", "firefox")},
	} {
		got, ok := nativeMessagingDir(c.goos, c.browser, "/h", none)
		if !ok || got != c.want {
			t.Errorf("%s %s: %q, %v; want %q", c.goos, c.browser, got, ok, c.want)
		}
	}
	for _, goos := range []string{"linux", "darwin", "windows"} {
		if _, ok := nativeMessagingDir(goos, "netscape", "/h", none); ok {
			t.Errorf("%s: an unknown browser was accepted", goos)
		}
	}
	// Every browser that has a folder on Windows has a registry key.
	for _, b := range []string{"chrome", "chromium", "brave", "edge", "firefox"} {
		if !strings.HasSuffix(windowsNativeMessagingKeys[b], `\NativeMessagingHosts`) {
			t.Errorf("no registry key for %s", b)
		}
	}
}

func TestSystemdUnitQuotesThePath(t *testing.T) {
	unit := systemdUnit(`/home/a b/100%/bin/claimtagd`)
	if !strings.Contains(unit, `ExecStart="/home/a b/100%%/bin/claimtagd"`+"\n") {
		t.Errorf("the path is not quoted for systemd:\n%s", unit)
	}
	for _, want := range []string{"[Unit]", "[Service]", "Restart=on-failure", "WantedBy=default.target", "LimitCORE=0"} {
		if !strings.Contains(unit, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestLaunchdPlistIsWellFormed(t *testing.T) {
	plist := launchdPlist(`/Users/a&b/bin/<claimtagd>`, "/Users/a&b/Library/Logs/claimtag/claimtagd.log")
	d := xml.NewDecoder(strings.NewReader(plist))
	d.Strict = true
	var texts []string
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("not well-formed XML: %v\n%s", err, plist)
		}
		if c, ok := tok.(xml.CharData); ok {
			if s := strings.TrimSpace(string(c)); s != "" {
				texts = append(texts, s)
			}
		}
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{launchdLabel, `/Users/a&b/bin/<claimtagd>`, "RunAtLoad", "KeepAlive", "SuccessfulExit"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q after reading the file back", want)
		}
	}
}

func TestWindowsRunCommandQuotesThePath(t *testing.T) {
	if got := windowsRunCommand(`C:\Program Files\claimtag\claimtagd.exe`); got != `"C:\Program Files\claimtag\claimtagd.exe" --background` {
		t.Error(got)
	}
}

// claimtag's own folders are on the protected list, unless one of them is so
// wide that it holds the home folder or the project.
func TestOwnDirs(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "u")
	project := filepath.Join(home, "work", "app")
	p := paths.Paths{
		Vault:     filepath.Join(home, ".local", "share", "claimtag", "vault.json"),
		Audit:     filepath.Join(home, ".local", "state", "claimtag", "audit.jsonl"),
		Protected: filepath.Join(home, ".config", "claimtag", "protected-paths"),
		Socket:    filepath.Join(string(filepath.Separator), "run", "user", "1000", "claimtag", "claimtagd.sock"),
	}
	got := ownDirs(p, home, project)
	if len(got) != 4 || got[0] != filepath.Dir(p.Vault) || got[3] != filepath.Dir(p.Socket) {
		t.Errorf("own folders: %q", got)
	}
	// Everything in one folder, as with CLAIMTAG_HOME: listed once.
	one := filepath.Join(home, "vault-home")
	p = paths.Paths{Vault: filepath.Join(one, "vault.json"), Audit: filepath.Join(one, "audit.jsonl"), Protected: filepath.Join(one, "protected-paths"), Socket: filepath.Join(one, "claimtagd.sock")}
	if got := ownDirs(p, home, project); len(got) != 1 || got[0] != one {
		t.Errorf("one folder: %q", got)
	}
	// CLAIMTAG_HOME set to the home folder, to a folder above it, or to one
	// that holds the project: none of these may end up protected.
	for _, wide := range []string{home, filepath.Dir(home), filepath.Join(home, "work")} {
		p = paths.Paths{Vault: filepath.Join(wide, "vault.json"), Audit: filepath.Join(wide, "audit.jsonl"), Protected: filepath.Join(wide, "protected-paths"), Socket: filepath.Join(wide, "claimtagd.sock")}
		if got := ownDirs(p, home, project); len(got) != 0 {
			t.Errorf("a folder as wide as %s was protected: %q", wide, got)
		}
	}
}

// What 'service install' was given once stays when it is run again without
// it, for an update of the program for one.
func TestServiceOptions(t *testing.T) {
	options := []string{"--broker", "127.0.0.1:7777", "--gate", "corp=https://ai.corp.test", "--idle", "8h", "--note", `a "b" \ 100% $HOME`}
	unit := systemdUnit(`/home/a b/100%/$x/claimtagd`, options...)
	if !strings.Contains(unit, `ExecStart="/home/a b/100%%/$$x/claimtagd" "--broker" "127.0.0.1:7777" `) {
		t.Errorf("the unit:\n%s", unit)
	}
	if got := systemdOptions(unit); !slices.Equal(got, options) {
		t.Errorf("read back from the unit: %q", got)
	}
	if got := systemdOptions("[Service]\nExecStart=/usr/bin/claimtagd --idle 1h  --gate a=https://b\n"); !slices.Equal(got, []string{"--idle", "1h", "--gate", "a=https://b"}) {
		t.Errorf("written by hand: %q", got)
	}
	plist := launchdPlist("/Users/a&b/claimtagd", "/log", options...)
	if got := launchdOptions(plist); !slices.Equal(got, options) {
		t.Errorf("read back from the agent: %q\n%s", got, plist)
	}
	command := windowsRunCommand(`C:\Program Files\claimtag\claimtagd.exe`, options[:4]...)
	if command != `"C:\Program Files\claimtag\claimtagd.exe" --background --broker 127.0.0.1:7777 --gate corp=https://ai.corp.test` {
		t.Errorf("the command: %s", command)
	}
	if got := windowsOptions(command); !slices.Equal(got, options[:4]) {
		t.Errorf("read back from the command: %q", got)
	}
	for _, none := range []string{"", "ExecStart=", "ExecStart=\"", "<key>ProgramArguments</key>", "claimtagd.exe"} {
		if got := append(append(systemdOptions(none), launchdOptions(none)...), windowsOptions(none)...); len(got) > 0 {
			t.Errorf("%q: %q", none, got)
		}
	}

	for name, c := range map[string]struct{ has, given, want string }{
		"nothing new":               {"--broker 127.0.0.1:1 --idle 8h", "", "--broker 127.0.0.1:1 --idle 8h"},
		"another address":           {"--broker 127.0.0.1:1 --idle 8h", "--broker 127.0.0.1:2", "--idle 8h --broker 127.0.0.1:2"},
		"all gates at once":         {"--gate a=1 --gate=b=2 --idle 8h", "--gate c=3", "--idle 8h --gate c=3"},
		"an option without a value": {"--quiet --gate a=1", "--gate-keys vault", "--quiet --gate a=1 --gate-keys vault"},
	} {
		if got := strings.Join(withOptions(strings.Fields(c.has), strings.Fields(c.given)), " "); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}

	for _, c := range []struct {
		option, value string
		right         bool
	}{
		{"broker", "127.0.0.1:7777", true}, {"broker", "127.0.0.1:0", true}, {"broker", "0.0.0.0:7777", false}, {"broker", "localhost:7777", false},
		{"broker", "127.0.0.1:80", false}, {"broker", "127.0.0.1:99999", false}, {"broker", "[::1]:7777", false}, {"broker", "7777", false},
		{"gate", "corp=https://ai.corp.test", true}, {"gate", "corp=http://ai.corp.test", false}, {"gate", "corp", false}, {"gate", "a b=https://x.test", false}, {"gate", "a=https://x.test\" --agent-callers allow", false},
		{"gate-keys", "vault", true}, {"gate-keys", "", false}, {"gate-web", "off", true}, {"gate-web", "on", true}, {"gate-web", "vault", false},
	} {
		if err := serviceOptions[c.option](c.value); (err == nil) != c.right {
			t.Errorf("--%s %s: %v", c.option, c.value, err)
		}
	}
}
