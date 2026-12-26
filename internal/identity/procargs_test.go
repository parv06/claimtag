package identity

import (
	"reflect"
	"testing"
)

func TestProcargs(t *testing.T) {
	le := func(n byte) string { return string([]byte{n, 0, 0, 0}) }
	for _, c := range []struct {
		name, raw, exe string
		args           []string
	}{
		{"a runtime and its script", le(2) + "/usr/local/bin/node\x00\x00\x00\x00\x00node\x00/opt/x/node_modules/@anthropic-ai/claude-code/cli.js\x00HOME=/Users/u\x00",
			"/usr/local/bin/node", []string{"node", "/opt/x/node_modules/@anthropic-ai/claude-code/cli.js"}},
		{"the environment is not read", le(1) + "/bin/zsh\x00\x00-zsh\x00SECRET=FAKEEXAMPLE\x00", "/bin/zsh", []string{"-zsh"}},
		{"no padding", le(1) + "/bin/ls\x00ls\x00", "/bin/ls", []string{"ls"}},
		{"only the first four arguments", le(6) + "/usr/bin/grep\x00grep\x00-r\x00a\x00b\x00c\x00d\x00", "/usr/bin/grep", []string{"grep", "-r", "a", "b"}},
		{"a count larger than what is there", le(9) + "/bin/x\x00x\x00y\x00", "/bin/x", []string{"x", "y"}},
		{"an argument cut off", le(2) + "/bin/x\x00x\x00half", "/bin/x", []string{"x", "half"}},
		{"a count of zero", le(0) + "/bin/x\x00x\x00", "/bin/x", nil},
		{"only a path, cut off", le(1) + "/bin/x", "/bin/x", nil},
		{"only the count", le(1), "", nil},
		{"nothing", "", "", nil},
	} {
		exe, args := procargs([]byte(c.raw))
		if exe != c.exe || !reflect.DeepEqual(args, c.args) {
			t.Errorf("%s: %q %q, want %q %q", c.name, exe, args, c.exe, c.args)
		}
	}
}
