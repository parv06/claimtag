package main

// The hooks that claimtag writes for a version-control system: three for
// git, one for Mercurial. Each is a block between two marker lines, so that
// it can be shown, replaced and taken out again without touching a line
// that is not its own.

import (
	"errors"
	"strings"
)

// gitHook is one of the hooks of git that claimtag has a check for.
type gitHook struct {
	name       string // the hook's file name
	begin, end string // the marker lines around the block
	// scan is the command the hook runs, and byHand that command as a line
	// for a hook claimtag will not change.
	scan, byHand string
	// what the check is of, for the words around it.
	subject, anyway string
	// checks says what the hook is for, in a line for 'status' and for the
	// summary of an install.
	checks string
	// keepInput is set for a hook that git writes lines to: the block reads
	// them, and has to hand them on to whatever follows it in the file.
	keepInput bool
}

var gitHooks = []gitHook{
	{name: "pre-commit", begin: hookBegin, end: hookEnd,
		scan: "claimtag scan --staged", byHand: "claimtag scan --staged || exit 1",
		subject: "commit", anyway: "git commit --no-verify",
		checks: "what a commit records"},
	{name: "commit-msg", begin: "# >>> claimtag commit-msg >>>", end: "# <<< claimtag commit-msg <<<",
		scan: `claimtag scan --message "$1"`, byHand: `claimtag scan --message "$1" || exit 1`,
		subject: "commit message", anyway: "git commit --no-verify",
		checks: "the message of a commit"},
	{name: "pre-push", begin: "# >>> claimtag pre-push >>>", end: "# <<< claimtag pre-push <<<",
		scan: `claimtag scan --pushed "$claimtag_to"`, byHand: `claimtag scan --pushed "$1" || exit 1   (it reads what git writes to the hook)`,
		subject: "push", anyway: "git push --no-verify",
		checks:    "what a push sends: every commit on its way out, also one made with --no-verify",
		keepInput: true},
}

// block is what goes into the hook's file. It runs in whatever shell the
// file names, so it keeps to plain POSIX sh.
func (h gitHook) block(requireVault bool) string {
	scan := h.scan
	if requireVault {
		scan += " --require-vault"
	}
	stops := "It stops a " + h.subject + " that holds a secret."
	if h.name == "pre-push" {
		stops = "It stops a push that would send a secret: it reads the commits on their\n# way out, also those that were made with --no-verify."
	}
	head := h.begin + `
# Added by 'claimtag precommit install'. ` + stops + `
# To go on anyway: ` + h.anyway + `. To take this out: claimtag precommit uninstall.
`
	run := "  " + scan + " || exit 1\n"
	tail := ""
	if h.keepInput {
		// git writes one line for each name that is pushed. They are read
		// once, given to the check, and given back as the input of the
		// lines that follow this block: another program's hook may be there.
		//
		// The hook is given the name of the remote, or its address when the
		// push named none. An address can hold a password, and a command
		// line is not the place for one, so an address is not passed on.
		head += "claimtag_refs=$(cat)\n" + `case "$1" in *:*) claimtag_to=- ;; *) claimtag_to=$1 ;; esac` + "\n"
		run = "  printf '%s\\n' \"$claimtag_refs\" | " + scan + " || exit 1\n"
		tail = `if [ -n "$claimtag_refs" ]; then
  exec <<CLAIMTAG_REFS
$claimtag_refs
CLAIMTAG_REFS
else
  exec </dev/null
fi
unset claimtag_refs claimtag_to
`
	}
	return head + `if command -v claimtag >/dev/null 2>&1; then
` + run + `else
  echo "claimtag: the claimtag command was not found, so this ` + h.subject + ` was not checked." >&2
  echo "claimtag: install it, or use ` + h.anyway + `." >&2
  exit 1
fi
` + tail + h.end + "\n"
}

// with returns the hook file's new content: the block right after the first
// line of an existing shell script, or a new script. Putting it first
// matters, because a hook often ends by handing over to another program.
func (h gitHook) with(old, block string) (string, error) {
	if strings.TrimSpace(old) == "" {
		return "#!/bin/sh\n" + block, nil
	}
	if strings.Contains(old, h.begin) {
		old = h.without(old)
		if strings.TrimSpace(old) == "#!/bin/sh" || strings.TrimSpace(old) == "" {
			return "#!/bin/sh\n" + block, nil
		}
	}
	if !shellScript(old) {
		return "", errors.New("the existing " + h.name + " hook is not a shell script, so claimtag will not change it. Add this line to it by hand:\n\n    " + h.byHand + "\n")
	}
	first, rest, _ := strings.Cut(old, "\n")
	return first + "\n" + block + rest, nil
}

// without takes the block out again.
func (h gitHook) without(content string) string {
	return cutBlock(content, h.begin, h.end)
}

// emptyHook says whether a hook file holds nothing once the block is out.
func emptyHook(content string) bool {
	t := strings.TrimSpace(content)
	return t == "" || t == "#!/bin/sh"
}

// cutBlock takes out the lines from the one that begins with begin to the
// one that is end.
func cutBlock(content, begin, end string) string {
	i := strings.Index(content, begin)
	if i < 0 {
		return content
	}
	j := strings.Index(content[i:], end)
	if j < 0 {
		return content
	}
	j += i + len(end)
	if j < len(content) && content[j] == '\n' {
		j++
	}
	return content[:i] + content[j:]
}

// ---- Mercurial ----

// Mercurial keeps the hooks of a repository in .hg/hgrc, a settings file.
// The block opens the [hooks] section anew at the end of the file: sections
// of the same name add up, so nothing that is there has to be moved.
const (
	hgBegin = "# >>> claimtag >>>"
	hgEnd   = "# <<< claimtag <<<"
	// hgJoined marks a block that was put behind a last line without a
	// line break: the break that was added goes out again with the block.
	hgJoined = " (a line break was added before this line)"
)

// hgrcBlock is the block for .hg/hgrc.
//
// pretxncommit runs when the commit exists and can still be taken back.
// Only there is it certain what a commit holds: 'hg commit FILE' and
// 'hg commit --interactive' record less than the working copy has changed,
// and the precommit hook, which runs before, cannot know that. It also
// sees the message.
func hgrcBlock(requireVault bool) string {
	scan := "claimtag scan --hg-commit"
	if requireVault {
		scan += " --require-vault"
	}
	return hgBegin + `
# Added by 'claimtag precommit install'. It stops a commit that holds a secret,
# in a file or in its message. To take this out: claimtag precommit uninstall.
[hooks]
pretxncommit.claimtag = ` + scan + `
` + hgEnd + "\n"
}

// hgrcWith returns the settings file with the block at its end. A block
// that is there is replaced; no other line changes.
func hgrcWith(old, block string) string {
	old = hgrcWithout(old)
	if old != "" && !strings.HasSuffix(old, "\n") {
		first, rest, _ := strings.Cut(block, "\n")
		return old + "\n" + first + hgJoined + "\n" + rest
	}
	return old + block
}

// hgrcWithout takes the block out again.
func hgrcWithout(content string) string {
	i := strings.Index(content, hgBegin)
	if i < 0 || !strings.Contains(content[i:], hgEnd) {
		return content
	}
	out := cutBlock(content, hgBegin, hgEnd)
	if strings.HasPrefix(content[i+len(hgBegin):], hgJoined) && i > 0 && content[i-1] == '\n' {
		out = content[:i-1] + out[i:]
	}
	return out
}
