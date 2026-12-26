package hook

import "testing"

// The other spellings Windows has for a path on a drive. This is text
// only, so it is tested on every system.
func TestPlainWindows(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Users\u\.ssh`:                   `C:\Users\u\.ssh`,
		`C:/Users/u/.ssh`:                   `C:\Users\u\.ssh`,
		`\\?\C:\Users\u\.ssh\id_ed25519`:    `C:\Users\u\.ssh\id_ed25519`,
		`//?/C:/Users/u/.ssh`:               `C:\Users\u\.ssh`,
		`\\.\c:\Users\u\.aws`:               `c:\Users\u\.aws`,
		`\??\C:\Users\u`:                    `C:\Users\u`,
		`\\?\UNC\server\share\x`:            `\\server\share\x`,
		`\\?\unc\server\share\x`:            `\\server\share\x`,
		`\\localhost\C$\Users\u\.ssh`:       `C:\Users\u\.ssh`,
		`\\LOCALHOST\c$\Users\u\.ssh`:       `c:\Users\u\.ssh`,
		`\\127.0.0.1\D$\keys`:               `D:\keys`,
		`\\localhost\C$`:                    `C:\`,
		`\\?\UNC\localhost\C$\Users\u\.ssh`: `C:\Users\u\.ssh`,
		// Not a drive of this machine: left as written.
		`\\server\share\x`:        `\\server\share\x`,
		`\\localhost\share\x`:     `\\localhost\share\x`,
		`\\localhost\C$x\y`:       `\\localhost\C$x\y`,
		`\\.\pipe\name`:           `\\.\pipe\name`,
		`\\?\GLOBALROOT\Device\X`: `\\?\GLOBALROOT\Device\X`,
		`relative\path`:           `relative\path`,
		``:                        ``,
	} {
		if got := plainWindows(in); got != want {
			t.Errorf("plainWindows(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlainPart(t *testing.T) {
	for in, want := range map[string]string{
		"id_ed25519":                  "id_ed25519",
		"id_ed25519::$DATA":           "id_ed25519", // the content of the file, under its stream's name
		"secret.txt:other":            "secret.txt",
		".ssh:$I30:$INDEX_ALLOCATION": ".ssh", // the folder itself
		".ssh.":                       ".ssh",
		".ssh. . ":                    ".ssh",
		"notes.txt ":                  "notes.txt",
		".":                           ".",
		"..":                          "..",
		"...":                         "",
		":stream":                     "",
		".config":                     ".config",
		"a.b.c":                       "a.b.c",
	} {
		if got := plainPart(in); got != want {
			t.Errorf("plainPart(%q) = %q, want %q", in, got, want)
		}
	}
}
