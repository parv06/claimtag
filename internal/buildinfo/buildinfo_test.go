package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestDescribe(t *testing.T) {
	set := func(kv ...string) []debug.BuildSetting {
		var out []debug.BuildSetting
		for i := 0; i < len(kv); i += 2 {
			out = append(out, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
		}
		return out
	}
	for _, c := range []struct {
		name string
		in   []debug.BuildSetting
		want string
	}{
		{"nothing recorded", set("-trimpath", "true"), ""},
		{"a clean build", set("vcs", "git", "vcs.revision", "e0e97d55f9f967347390389fff3ce170768b43f5", "vcs.time", "2026-12-25T23:36:55Z", "vcs.modified", "false"),
			"commit e0e97d55f9f9 of 2026-12-25"},
		{"uncommitted changes", set("vcs.revision", "e0e97d55f9f967347390389fff3ce170768b43f5", "vcs.time", "2026-12-25T23:36:55Z", "vcs.modified", "true"),
			"commit e0e97d55f9f9 of 2026-12-25, with changes that were not committed"},
		{"a short revision and no time", set("vcs.revision", "abc123"), "commit abc123"},
		{"a damaged time", set("vcs.revision", "abc123", "vcs.time", "soon"), "commit abc123"},
	} {
		if got := describe(c.in); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// In a test binary Go records no commit; it must not fail either way.
	_ = Commit()
}
