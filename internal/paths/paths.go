// Package paths decides where the vault's files live.
package paths

import (
	"os"
	"path/filepath"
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

// SystemSocket is where the packaged service listens. The service then runs
// as its own system user and answers one owner.
var SystemSocket = "/run/claimtag/claimtagd.sock"

// ClientSocket is the socket a client program should call: the user's own
// service if it is there, otherwise the packaged service if that is there.
func ClientSocket() string {
	own := Resolve().Socket
	if os.Getenv("CLAIMTAG_HOME") != "" {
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
// Otherwise the XDG folders of the current user are used.
func Resolve() Paths {
	if home := os.Getenv("CLAIMTAG_HOME"); home != "" {
		return Paths{
			Socket:    filepath.Join(home, "claimtagd.sock"),
			Vault:     filepath.Join(home, "vault.json"),
			Audit:     filepath.Join(home, "audit.jsonl"),
			Protected: filepath.Join(home, "protected-paths"),
		}
	}
	userHome, _ := os.UserHomeDir()
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		runtime = filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(userHome, ".local", "share")
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		state = filepath.Join(userHome, ".local", "state")
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(userHome, ".config")
	}
	return Paths{
		Protected: filepath.Join(config, "claimtag", "protected-paths"),
		Socket:    filepath.Join(runtime, "claimtag", "claimtagd.sock"),
		Vault:     filepath.Join(data, "claimtag", "vault.json"),
		Audit:     filepath.Join(state, "claimtag", "audit.jsonl"),
	}
}
