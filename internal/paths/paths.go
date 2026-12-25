// Package paths decides where the vault's files live.
package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

// Paths are the files the service and the command line agree on.
type Paths struct {
	Socket string
	Vault  string
	Audit  string
	// Protected is a text file with the registered protected paths, one per line.
	Protected string
}

// SystemSocket is where the packaged Linux service listens. That service
// runs as its own system user and answers one owner.
var SystemSocket = "/run/claimtag/claimtagd.sock"

// ClientSocket is the socket a client program should call: the user's own
// service if it is there, otherwise the packaged service if that is there.
//
// The packaged service exists on Linux only, and only there is its folder one
// that an ordinary user cannot create. On other systems the fixed path is
// never tried, so that nobody else can put a socket there and be called.
func ClientSocket() string {
	own := Resolve().Socket
	if os.Getenv("CLAIMTAG_HOME") != "" || runtime.GOOS != "linux" {
		return own
	}
	if _, err := os.Stat(own); err == nil {
		return own
	}
	if _, err := os.Stat(SystemSocket); err == nil {
		return SystemSocket
	}
	return own
}

// Resolve returns the paths in use. When CLAIMTAG_HOME is set, everything
// lives in that one folder; tests and the packaged service use this.
// Otherwise each system's usual folders of the current user are used.
func Resolve() Paths {
	home, _ := os.UserHomeDir()
	return resolveFor(runtime.GOOS, os.Getenv, home, os.Getuid())
}

// resolveFor is Resolve with everything it reads passed in.
//
//	Linux    the XDG folders: runtime folder for the socket, ~/.local/share,
//	         ~/.local/state and ~/.config for the rest
//	macOS    ~/Library/Application Support/claimtag, and ~/Library/Logs/claimtag for the log
//	Windows  %LOCALAPPDATA%\claimtag, and %APPDATA%\claimtag for the protected paths
func resolveFor(goos string, env func(string) string, userHome string, uid int) Paths {
	if home := env("CLAIMTAG_HOME"); home != "" {
		return Paths{
			Socket:    filepath.Join(home, "claimtagd.sock"),
			Vault:     filepath.Join(home, "vault.json"),
			Audit:     filepath.Join(home, "audit.jsonl"),
			Protected: filepath.Join(home, "protected-paths"),
		}
	}
	or := func(name string, fallback ...string) string {
		if v := env(name); v != "" {
			return v
		}
		return filepath.Join(fallback...)
	}
	switch goos {
	case "darwin":
		base := filepath.Join(userHome, "Library", "Application Support", "claimtag")
		return Paths{
			Socket:    filepath.Join(base, "claimtagd.sock"),
			Vault:     filepath.Join(base, "vault.json"),
			Audit:     filepath.Join(userHome, "Library", "Logs", "claimtag", "audit.jsonl"),
			Protected: filepath.Join(base, "protected-paths"),
		}
	case "windows":
		local := filepath.Join(or("LOCALAPPDATA", userHome, "AppData", "Local"), "claimtag")
		return Paths{
			Socket:    filepath.Join(local, "claimtagd.sock"),
			Vault:     filepath.Join(local, "vault.json"),
			Audit:     filepath.Join(local, "audit.jsonl"),
			Protected: filepath.Join(or("APPDATA", userHome, "AppData", "Roaming"), "claimtag", "protected-paths"),
		}
	}
	return Paths{
		Protected: filepath.Join(or("XDG_CONFIG_HOME", userHome, ".config"), "claimtag", "protected-paths"),
		Socket:    filepath.Join(or("XDG_RUNTIME_DIR", "/run/user", strconv.Itoa(uid)), "claimtag", "claimtagd.sock"),
		Vault:     filepath.Join(or("XDG_DATA_HOME", userHome, ".local", "share"), "claimtag", "vault.json"),
		Audit:     filepath.Join(or("XDG_STATE_HOME", userHome, ".local", "state"), "claimtag", "audit.jsonl"),
	}
}

// MaxSocketPath is the longest path a socket may have on this system.
func MaxSocketPath() int {
	if runtime.GOOS == "darwin" {
		return 103
	}
	return 107
}
