package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// The plugin files are written in JavaScript. A tool gets one file: what all of
// them share, and the part of the tool. Kilo Code grew out of OpenCode 1 and
// loads the same plugins.
//
//go:embed pluginfiles/*.js
var pluginParts embed.FS

var pluginTools = map[string]struct{ title, part string }{
	"opencode": {"OpenCode", "opencode.js"},
	"kilo":     {"Kilo Code", "opencode.js"},
	"amp":      {"Amp", "amp.js"},
	"cline":    {"Cline", "cline.js"},
}

// pluginMark stands at the beginning of every plugin file. A file without it
// was not written by claimtag.
const pluginMark = "// This file belongs to claimtag."

// pluginFile returns the whole file that claimtag puts into a tool's plugin
// folder. tool is opencode, kilo, amp or cline. program is "claimtag" or the
// full path of the program. With strict the plugin stops what claimtag could
// not check, as in the settings of the user.
//
// The same arguments give the same bytes, so a file that differs was changed or
// is of another version.
func pluginFile(tool, program string, strict bool) ([]byte, error) {
	t, ok := pluginTools[tool]
	if !ok {
		return nil, fmt.Errorf("there is no plugin file for %q", tool)
	}
	if program == "" || !utf8.ValidString(program) {
		return nil, fmt.Errorf("the plugin file for %s cannot name the program %q", t.title, program)
	}
	// An import may stand anywhere in a module. At the top it is seen at once
	// that nothing but Node's own modules is loaded.
	var imports []string
	var code strings.Builder
	for _, part := range []string{"core.js", t.part} {
		text, err := pluginParts.ReadFile("pluginfiles/" + part)
		if err != nil {
			return nil, err
		}
		for line := range strings.Lines(string(text)) {
			if !strings.HasPrefix(line, "import ") {
				code.WriteString(line)
			} else if !slices.Contains(imports, line) {
				imports = append(imports, line)
			}
		}
	}
	remove := "claimtag agents remove " + tool
	if strict {
		remove += " --user"
	}
	var out strings.Builder
	fmt.Fprintf(&out, `%s To take it out of %s, run: %s
// If claimtag is no longer on this computer, delete this file.
//
// It asks the program claimtag on this computer about prompts, tool calls, their
// output and requests to the model, and does what the answer says. It judges
// nothing itself and sends nothing anywhere else.
%s
const PROGRAM = %s;
const AGENT = %s;
// Whether something is stopped that claimtag could not check.
const STRICT = %t;
`, pluginMark, t.title, remove, strings.Join(imports, ""), scriptText(program), scriptText(tool), strict)
	out.WriteString(code.String())
	return []byte(out.String()), nil
}

// scriptText is a text as JavaScript reads it. JSON is that, too.
func scriptText(s string) string {
	raw, _ := json.Marshal(s) // a string always can be
	return string(raw)
}
