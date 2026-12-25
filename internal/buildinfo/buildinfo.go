// Package buildinfo says which commit a program was built from.
package buildinfo

import "runtime/debug"

// Commit returns what Go recorded when the program was built, for example
// "commit 0123456789ab of 2026-12-25", with a note when the source held
// changes that were not committed. It returns "" when nothing was recorded,
// as in a test or a build outside a git checkout.
func Commit() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return describe(info.Settings)
}

func describe(settings []debug.BuildSetting) string {
	var revision, when, modified string
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.time":
			when = s.Value
		case "vcs.modified":
			modified = s.Value
		}
	}
	if revision == "" {
		return ""
	}
	if len(revision) > 12 {
		revision = revision[:12]
	}
	out := "commit " + revision
	if len(when) >= 10 {
		out += " of " + when[:10]
	}
	if modified == "true" {
		out += ", with changes that were not committed"
	}
	return out
}
