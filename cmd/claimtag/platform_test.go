package main

import (
	"encoding/xml"
	"io"
	"path/filepath"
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
