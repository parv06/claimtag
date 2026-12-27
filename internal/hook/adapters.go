package hook

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// An Adapter translates one AI tool's hook events and answers.
//
// Each adapter follows the tool's official page as read on 25 December 2026.
// What each tool cannot do is listed in docs/INTEGRATIONS.md.
type Adapter struct {
	Name string
	// Parse turns the tool's event into the common form.
	Parse func(raw []byte, hint Hint) (Event, error)
	// Render turns a decision into the tool's answer. An empty answer
	// means "no objection".
	Render func(ev Event, d Decision) Answer
}

// Hint is what the hook knows besides the event itself. Some tools do not
// write the event's name into the event, and one passes the prompt in the
// environment.
type Hint struct {
	Event  string              // from --event
	Getenv func(string) string // the hook's environment
	Cwd    string              // the hook's working folder
	Home   string              // the owner's home folder; Run fills it in
	// StartedAs returns the first words of the command line of the tool, or
	// none when the system does not tell them.
	StartedAs func(program string) []string
}

// Answer is what the hook gives back to the tool.
type Answer struct {
	Stdout []byte
	Stderr string
	Exit   int
	// Failed says why the event was not looked at, or not whole. The set-up
	// decides what follows from that: see "claimtag hook --strict".
	Failed string
}

func jsonAnswer(v any) Answer { return Answer{Stdout: marshal(v)} }

// pathKeys and commandKeys are the argument names tools use for files and
// for shell commands. They are used for tools whose pages do not name their
// arguments, and for tools that did not exist when this was written.
var (
	pathKeys = map[string]bool{"file_path": true, "filePath": true, "path": true, "absolute_path": true, "notebook_path": true,
		"target_file": true, "dir_path": true, "directory": true, "paths": true, "dir": true, "folder": true, "root": true,
		"target_directory": true, "search_path": true, "file": true, "files": true, "filename": true, "directory_path": true,
		"Path": true, "ImagePaths": true, "Uri": true, "source": true, "filePaths": true, "file_paths": true}
	commandKeys = map[string]bool{"command": true, "cmd": true, "script": true, "commandLine": true, "CommandLine": true,
		"command_line": true, "shell_command": true, "bash": true, "sh": true, "commands": true}
	// scriptKeys name code in another language than the shell's.
	scriptKeys = map[string]bool{"code": true, "source_code": true, "snippet": true, "expression": true, "program": true}
)

// guessToolEvent sorts a tool call's arguments into paths, commands and
// other text, by the names of the arguments, however deep they lie. It is
// for tools whose arguments are not known: every text they carry is also
// looked at as a path, whatever its argument is called, so that a tool
// nobody has heard of cannot be handed a protected file by name.
func guessToolEvent(ev *Event, tool string, in map[string]any) {
	ev.Tool, ev.Input = tool, in
	local, byName := searches(tool)
	var commands []string
	roots := 0
	var walk func(key string, v any, depth int)
	walk = func(key string, v any, depth int) {
		if depth > maxDepth {
			return
		}
		switch t := v.(type) {
		case string:
			if t == "" {
				return
			}
			if commandKeys[key] {
				commands = append(commands, t)
				return // Decide looks for paths and originals in the command itself
			}
			ev.Loose = append(ev.Loose, t)
			switch {
			case scriptKeys[key]:
				ev.Scripts = append(ev.Scripts, t)
			case pathKeys[key]:
				ev.Paths = append(ev.Paths, t)
				if byName {
					ev.Search = append(ev.Search, t)
					roots++
				}
			}
			ev.Texts = append(ev.Texts, t)
			ev.Paths = append(ev.Paths, patchPaths(t)...)
		case []any:
			if commandKeys[key] {
				// A command as a list of words: ["sh", "-c", "..."].
				var words []string
				for _, item := range t {
					if w, ok := item.(string); ok {
						words = append(words, w)
					}
				}
				if len(words) == len(t) && len(words) > 0 {
					ev.Loose = append(ev.Loose, words...)
					commands = append(commands, quoteWords(words))
					return
				}
			}
			for _, item := range t {
				walk(key, item, depth+1)
			}
		case map[string]any:
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				walk(k, t[k], depth+1)
			}
		}
	}
	walk("", map[string]any(in), 0)
	if local && roots == 0 {
		ev.Search = append(ev.Search, "") // it searches the folder the tool works in
	}
	ev.Command = strings.Join(commands, "\n")
	sort.Strings(ev.Paths)
	sort.Strings(ev.Texts)
	sort.Strings(ev.Search)
}

// goesBy says that a tool of this name runs its command in the folder that it is
// given under this argument, and in no other.
func (ev *Event) goesBy(tool, argument string) {
	if ev.Tool == tool {
		ev.At = str(ev.Input, argument)
	}
}

// quoteWords writes a list of words as one command line that reads back as
// the same words.
func quoteWords(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = "'" + strings.ReplaceAll(w, "'", `'"'"'`) + "'"
	}
	return strings.Join(quoted, " ")
}

// localSearch are the names AI tools give their own tools that go through
// the files of a folder. Given no folder, such a tool starts in the one
// the AI tool works in.
var localSearch = map[string]bool{
	"grep": true, "glob": true, "rg": true, "ripgrep": true, "find": true, "tree": true,
	"search_file_content": true, "grep_search": true, "file_search": true, "codebase_search": true,
	"glob_file_search": true, "find_files": true, "search_files": true, "directory_tree": true,
	"findfiles": true, "searchfiles": true, "find_by_name": true, "semantic_search": true, "search_codebase": true,
}

// searches says what a tool's name tells about it. local: it is one of the
// AI tools' own file searches, which start in the working folder when no
// folder is given. byName: the name says that it goes through a folder it
// is given (search_files, directory_tree, mcp__fs__find). A tool such as a
// web search is byName too, but it is given no folder, so nothing follows.
func searches(tool string) (local, byName bool) {
	name := strings.ToLower(tool)
	if localSearch[name] {
		return true, true
	}
	for _, part := range []string{"grep", "search", "glob", "find", "tree", "codebase", "walk"} {
		if strings.Contains(name, part) {
			return false, true
		}
	}
	return false, false
}

// object reads a value that is a JSON object, or a string holding one.
func object(v any) map[string]any {
	switch t := v.(type) {
	case map[string]any:
		return t
	case string:
		var m map[string]any
		if decode([]byte(t), &m) == nil && m != nil {
			return m
		}
		return map[string]any{"text": t}
	}
	return nil
}

// Adapters are the supported tools, by the name given to --agent.
var Adapters = map[string]Adapter{}

// AdapterNames returns the supported names, sorted.
func AdapterNames() []string {
	var names []string
	for n := range Adapters {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// ErrNotForUs marks an event the hook has nothing to say about.
var ErrNotForUs = errors.New("event not handled")

// unknown is the answer to an event that is on no list. One that does not say
// what it is may be anything, and counts as not looked at.
func unknown(name string) error {
	if name == "" {
		return errors.New("the event does not say what it is")
	}
	return ErrNotForUs
}

// named returns the event's name: the one in the event, or else the one that
// the hook file passes with --event.
func (h Hint) named(name string) string {
	if name == "" {
		return h.Event
	}
	return name
}

// decode reads JSON with every number in the form it was written in. A number
// of more than 15 digits would otherwise come back rounded to the tool, when
// something else in the same output was masked.
func decode(raw []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(into)
}

func marshal(v any) []byte {
	out, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return out
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// patchPaths returns the files an apply_patch body names.
func patchPaths(patch string) []string {
	own, unified := strings.Contains(patch, "*** "), strings.Contains(patch, "+++ ") && strings.Contains(patch, "@@")
	if !own && !unified {
		return nil
	}
	var out []string
	for line := range strings.SplitSeq(patch, "\n") {
		for _, head := range []string{"*** Update File: ", "*** Add File: ", "*** Delete File: ", "*** Move to: "} {
			if rest, ok := strings.CutPrefix(line, head); ok {
				out = append(out, strings.TrimSpace(rest))
			}
		}
		if !unified {
			continue
		}
		for _, head := range []string{"--- ", "+++ "} {
			rest, ok := strings.CutPrefix(line, head)
			if !ok {
				continue
			}
			name, _, _ := strings.Cut(rest, "\t") // a date may follow
			name = strings.TrimSpace(name)
			if inner, ok := strings.CutPrefix(name, "a/"); ok && head == "--- " {
				name = inner
			} else if inner, ok := strings.CutPrefix(name, "b/"); ok && head == "+++ " {
				name = inner
			}
			if name != "" && name != "/dev/null" {
				out = append(out, name)
			}
		}
	}
	return out
}

// ---- Claude Code ------------------------------------------------------------
//
// Source: https://code.claude.com/docs/en/hooks

type claudeEvent struct {
	Event    string        `json:"hook_event_name"`
	Source   string        `json:"source"`
	Cwd      string        `json:"cwd"`
	Tool     string        `json:"tool_name"`
	Input    callInput     `json:"tool_input"`
	Response any           `json:"tool_response"`
	Prompt   string        `json:"prompt"`
	Calls    []claudeEvent `json:"tool_calls"`
	// Transcript is the file in which the tool keeps this session, and Call
	// the number that this call has in it.
	Transcript string `json:"transcript_path"`
	Call       string `json:"tool_use_id"`
	// Turn is the number of the turn in it, and Subagent the file of the
	// subagent whose turn has ended.
	Turn     string `json:"turn_id"`
	Subagent string `json:"agent_transcript_path"`
	// Instructions is what the user typed after /compact.
	Instructions string `json:"custom_instructions"`
	// Changed is the settings file that has changed.
	Changed string `json:"file_path"`
	// Two fields by which Grok Build shows itself: see guest.
	Terminal string `json:"hookEventName"`
	Window   string `json:"cursor_version"`
}

// callInput are the arguments of a call. The page of Codex allows for any value
// of JSON; one that is no object is looked at under a name of its own.
type callInput map[string]any

func (c *callInput) UnmarshalJSON(raw []byte) error {
	var v any
	if err := decode(raw, &v); err != nil {
		return err
	}
	if *c = object(v); *c == nil && v != nil {
		*c = callInput{"text": v}
	}
	return nil
}

// guest names the tool that really sent an event to the hooks of Claude Code.
// Grok Build, Devin and Trae read Claude Code's settings file as well and
// start the hooks in it. They send their own events and take their own
// answers, so they get the adapter that they have with a hook file of their
// own. A refusal in the wrong form would go unheard.
func guest(c claudeEvent, hint Hint) string {
	switch {
	case c.Window != "", c.Event == "" && c.Terminal != "", c.Event != "" && c.Event[0] >= 'a':
		return "grok-build"
	case c.Transcript != "": // every event of Claude Code has it
		return ""
	case hint.Getenv("DEVIN_PROJECT_DIR") != "":
		return "windsurf"
	case hint.Getenv("TRAE_PROJECT_DIR") != "":
		return "trae"
	}
	return ""
}

// toolEvent fills in the paths, command and texts of a tool call, from the
// field names the Claude Code family of tools uses.
func toolEvent(ev *Event, tool string, in map[string]any) {
	ev.Tool, ev.Input = tool, in
	switch tool {
	case "Read", "Write", "Edit", "MultiEdit", "NotebookEdit", "Glob", "Grep", "LS":
		for _, key := range []string{"file_path", "notebook_path", "path"} {
			if p := str(in, key); p != "" {
				ev.Paths = append(ev.Paths, p)
			}
		}
		// What the call would write: at the top, and for MultiEdit in each edit.
		edits, _ := in["edits"].([]any)
		for _, item := range append([]any{map[string]any(in)}, edits...) {
			m, _ := item.(map[string]any)
			for _, key := range []string{"content", "new_string", "new_source"} {
				if t := str(m, key); t != "" {
					ev.Texts = append(ev.Texts, t)
				}
			}
		}
		switch tool {
		case "Glob":
			// The pattern is read from the folder of the search.
			if pattern := str(in, "pattern"); pattern != "" {
				ev.Patterns = append(ev.Patterns, from(str(in, "path"), pattern))
			}
		case "Grep":
			// Grep reads every file below its folder, whatever the glob
			// that goes with it says about names.
			ev.Search = append(ev.Search, str(in, "path"))
		}
	case "Bash", "PowerShell":
		ev.Command = str(in, "command")
	case "Skill":
		ev.Skill = str(in, "skill")
		guessToolEvent(ev, tool, in)
	default:
		// MCP tools, web tools and anything new. Their arguments are not
		// known: every text they carry is checked for an original, and as
		// a path.
		guessToolEvent(ev, tool, in)
	}
}

// from writes a pattern out from the folder it is read in. A pattern that
// starts at the top of the file system or at the home folder stays as it is.
func from(dir, pattern string) string {
	if dir == "" || strings.HasPrefix(pattern, "/") || strings.HasPrefix(pattern, "~") || len(pattern) > 1 && pattern[1] == ':' {
		return pattern
	}
	return strings.TrimRight(dir, "/\\") + "/" + pattern
}

func init() {
	Adapters["claude-code"] = Adapter{
		Name: "claude-code",
		Parse: func(raw []byte, hint Hint) (Event, error) {
			var c claudeEvent
			if err := decode(raw, &c); err != nil {
				return Event{}, err
			}
			if tool := guest(c, hint); tool != "" {
				ev, err := Adapters[tool].Parse(raw, hint)
				ev.Guest = tool
				return ev, err
			}
			ev := Event{Cwd: c.Cwd}
			name := hint.named(c.Event)
			switch name {
			case "SessionStart":
				ev.Kind, ev.Session, ev.Unasked = SessionStart, claudeSession(c.Transcript), claudeUnasked
			case "UserPromptSubmit":
				ev.Kind, ev.Prompt = Prompt, c.Prompt
				ev.Calls, ev.Notice = claudeNotice(c.Prompt, c.Transcript)
				ev.Files = claudeFiles(hint.Home, c.Transcript, hint.Getenv)
				ev.Files.Mentions = claudeMentions(hint.Home, hint.Getenv)
				ev.Session = claudeSession(c.Transcript)
				ev.Session.Back += claudeUntil
			case "PreCompact":
				ev.Kind, ev.Prompt, ev.Compact = Prompt, c.Instructions, true
				ev.Files = claudeFiles(hint.Home, c.Transcript, hint.Getenv)
				ev.Session = claudeSession(c.Transcript)
			case "PreToolUse":
				ev.Kind = PreTool
				toolEvent(&ev, c.Tool, c.Input)
				ev.Files = claudeFiles(hint.Home, "", hint.Getenv)
			case "ConfigChange":
				ev.Kind, ev.Paths = Changed, []string{c.Changed}
			case "PreSkillShellCommand":
				// A command in the text of a skill runs while the skill
				// loads. What it prints goes into the conversation, and no
				// later event shows it to a hook.
				ev.Kind = PreTool
				toolEvent(&ev, c.Tool, c.Input)
				ev.Files = Files{Unmasked: true}
			case "PostToolUse":
				toolEvent(&ev, c.Tool, c.Input) // which file it read, which command it ran
				ev.Kind, ev.Output = PostTool, c.Response
			case "PostToolBatch":
				ev.Kind, ev.Back = Batch, "A plugin cannot mask such output, and it has not been sent. "+claudeBack+claudeUntil+
					" To have such output masked instead of this, set up the hooks for the whole machine: claimtag agents install claude-code --system."
				for _, call := range c.Calls {
					one := Event{Kind: PostTool, Output: call.Response}
					toolEvent(&one, call.Tool, call.Input)
					ev.Calls = append(ev.Calls, one)
				}
			default:
				return ev, unknown(name)
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			if ev.Guest != "" {
				return Adapters[ev.Guest].Render(ev, d)
			}
			switch ev.Kind {
			case SessionStart:
				out := map[string]any{}
				if d.Context != "" {
					out["hookSpecificOutput"] = map[string]any{"hookEventName": "SessionStart", "additionalContext": d.Context}
				}
				if d.Warn != "" {
					out["systemMessage"] = d.Warn // shown to the user, and not to the model
				}
				if len(out) == 0 {
					return Answer{}
				}
				return jsonAnswer(out)
			case Changed:
				if !d.Deny {
					return Answer{}
				}
				// The session keeps the settings that it has.
				return jsonAnswer(map[string]any{"decision": "block", "reason": d.Reason})
			case Batch:
				if !d.Deny {
					return Answer{}
				}
				// This ends the turn before the next request to the model.
				return jsonAnswer(map[string]any{"decision": "block", "reason": d.Reason})
			case Prompt:
				if !d.Deny {
					return Answer{}
				}
				if ev.Compact {
					return jsonAnswer(map[string]any{"decision": "block", "reason": d.Reason})
				}
				// A prompt cannot be rewritten, only stopped. The original
				// prompt is kept off the screen.
				return jsonAnswer(map[string]any{"decision": "block", "reason": d.Reason, "hookSpecificOutput": map[string]any{
					"hookEventName": "UserPromptSubmit", "suppressOriginalPrompt": true}})
			case PreTool:
				if !d.Deny {
					return Answer{}
				}
				return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{
					"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": d.Reason}})
			case PostTool:
				if !d.Replaced {
					return Answer{}
				}
				// The replacement keeps the structure the tool returned, with
				// only the text inside it changed. After a command that failed,
				// which only the hooks of the managed settings are shown, the
				// output comes as a plain text, and has to go back in the form
				// that the tool returns.
				output := d.Output
				if text, ok := output.(string); ok && (ev.Tool == "Bash" || ev.Tool == "PowerShell") {
					output = map[string]any{"stdout": text, "stderr": "", "interrupted": false, "isImage": false}
				}
				return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{
					"hookEventName": "PostToolUse", "updatedToolOutput": output, "additionalContext": d.Context}})
			}
			return Answer{}
		},
	}
}

// ---- Codex ------------------------------------------------------------------
//
// Source: https://developers.openai.com/codex/hooks (redirects to
// https://learn.chatgpt.com/docs/hooks)

func init() {
	Adapters["codex"] = Adapter{
		Name: "codex",
		Parse: func(raw []byte, hint Hint) (Event, error) {
			var c claudeEvent // the same field names
			if err := decode(raw, &c); err != nil {
				return Event{}, err
			}
			ev := Event{Cwd: c.Cwd}
			name := hint.named(c.Event)
			switch name {
			case "SessionStart":
				ev.Kind, ev.Advice = SessionStart, codexAdvice
				if c.Transcript == "" {
					ev.Warning, ev.Lacks = codexNoFile, "without a file of the session (--ephemeral): the folder and the terminal of a command are not known, nor what went out in a turn"
				}
				if c.Transcript == "" && c.Source == "fork" {
					ev.Warning = codexSideNote
				}
			case "UserPromptSubmit":
				ev.Kind, ev.Prompt = Prompt, c.Prompt
				ev.Files = codexFiles(hint.Home, hint.Getenv)
				ev.Session, ev.Stays = codexHeld(c, hint), codexStays
				ev.Session.Given = func() []Event { return codexCutOff(c.Transcript) }
			case "Stop", "SubagentStop":
				ev.Kind = Ended
				if name == "SubagentStop" {
					c.Transcript = c.Subagent
				}
				ev.Session.Given = func() []Event { return codexTurn(c.Transcript, c.Turn, maxGiven) }
			case "PreCompact":
				ev.Kind, ev.Compact = Prompt, true
				ev.Files = codexFiles(hint.Home, hint.Getenv)
				ev.Session = codexHeld(c, hint)
			case "PreToolUse":
				ev.Kind, ev.Tool = PreTool, c.Tool
				switch c.Tool { // instruction files are read at the start alone
				case "Bash", "PowerShell", "shell":
					ev.Command = str(c.Input, "command")
					call := codexCall(c.Transcript, c.Call)
					ev.At, ev.Terminal = str(call, "workdir"), call["tty"] == true
				case "apply_patch":
					patch := str(c.Input, "command")
					ev.Paths, ev.Texts = patchPaths(patch), []string{patch}
				default:
					// MCP tools and anything new: their arguments are not known.
					guessToolEvent(&ev, c.Tool, c.Input)
				}
			case "PostToolUse":
				guessToolEvent(&ev, c.Tool, c.Input)
				ev.Kind, ev.Output = PostTool, c.Response
				if ev.Command != "" {
					ev.At = str(codexCall(c.Transcript, c.Call), "workdir")
				}
			default:
				return ev, unknown(name)
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			out := map[string]any{}
			if d.Warn != "" {
				out["systemMessage"] = d.Warn // shown to the user, and not to the model
			}
			switch {
			case ev.Kind == SessionStart && d.Context != "":
				out["hookSpecificOutput"] = map[string]any{"hookEventName": "SessionStart", "additionalContext": d.Context}
			case ev.Kind == Prompt && d.Deny && ev.Compact:
				out["continue"], out["stopReason"] = false, d.Reason
			case ev.Kind == Prompt && d.Deny:
				out["decision"], out["reason"] = "block", d.Reason
			case ev.Kind == PreTool && d.Deny:
				out["hookSpecificOutput"] = map[string]any{"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": d.Reason}
			case ev.Kind == PostTool && d.Replaced:
				// Codex cannot rewrite a tool result. It can replace the
				// result with a message, so the message carries the masked output.
				out["decision"], out["reason"] = "block", d.Context+"\nThe output, with masks in place:\n"+d.OutputText
			}
			if len(out) == 0 {
				return Answer{}
			}
			return jsonAnswer(out)
		},
	}
}
