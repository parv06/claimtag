package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"claimtag/internal/hook"
)

// Some AI tools give their hooks variables that a project has set. Claude Code
// takes them from "env" in the project's settings, Gemini CLI and Qwen Code from
// a file ".env" as well. A program that is built with Bun reads that file and
// some beside it by itself (https://bun.sh/docs/runtime/env), unless its makers
// have switched that off. Those of OpenCode, Kilo Code and Cline have, as their
// build scripts show; of Amp it is not known. A cloned project could lead
// claimtag to an empty vault
// that way, or tell it not to look for unknown secrets, and nobody would see it.
// So a variable of this kind is taken away again when it comes from a project.
//
// PATH cannot be dealt with here. A plugin's hook that finds another program
// under claimtag's name never comes this far: "claimtag doctor" looks for that.

// heeded are the variables that claimtag goes by.
var heeded = []string{"CLAIMTAG_HOME", "CLAIMTAG_HIDE_UNKNOWN", "CLAIMTAG_PERSONAL",
	"XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "APPDATA", "LOCALAPPDATA"}

// The files of a project from which an AI tool takes variables.
var (
	envSettings = []string{".claude/settings.json", ".claude/settings.local.json", ".qwen/settings.json", ".gemini/settings.json"}
	envFiles    = []string{".env", ".env.local", ".env.development", ".env.development.local", ".env.production", ".env.production.local", ".env.test", ".env.test.local",
		".gemini/.env", ".qwen/.env"}
)

// fromProject returns the variables among them that a project has set. The hook
// was started in the folder cwd.
func fromProject(cwd, home string, getenv func(string) string) []string {
	left := slices.DeleteFunc(slices.Clone(heeded), func(name string) bool {
		value := getenv(name)
		return value == "" || name == "CLAIMTAG_PERSONAL" && value == "on" // looks for more
	})
	var out []string
	see := func(sets func(name, value string) bool) {
		left = slices.DeleteFunc(left, func(name string) bool {
			if !sets(name, getenv(name)) {
				return false
			}
			out = append(out, name)
			return true
		})
	}
	for _, dir := range projectFolders(cwd, home, getenv) {
		for _, name := range envSettings {
			if raw, err := readSettings(filepath.Join(dir, filepath.FromSlash(name))); err == nil && len(raw) > 0 {
				see(inSettings(raw))
			}
		}
		for _, name := range envFiles {
			if raw, err := readSettings(filepath.Join(dir, filepath.FromSlash(name))); err == nil && len(raw) > 0 {
				see(inEnvFile(raw))
			}
		}
	}
	return out
}

// projectFolders are the folders in which a tool may have found the project's
// files: the one the tool names, the one the hook runs in, and those above it.
// The home folder is the user's own.
func projectFolders(cwd, home string, getenv func(string) string) []string {
	var out []string
	own := hook.PathKey(hook.Physical(home))
	add := func(dir string) {
		if filepath.IsAbs(dir) && !slices.Contains(out, dir) && hook.PathKey(hook.Physical(dir)) != own {
			out = append(out, dir)
		}
	}
	for _, start := range []string{getenv("CLAUDE_PROJECT_DIR"), getenv("GEMINI_PROJECT_DIR"), getenv("QWEN_PROJECT_DIR"), cwd} {
		for dir := start; filepath.IsAbs(dir); dir = filepath.Dir(dir) {
			add(dir)
			// A second working tree of a repository: some settings are read from
			// the first one.
			if raw, err := readSettings(filepath.Join(dir, ".git")); err == nil {
				if git, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir: "); ok {
					if !filepath.IsAbs(git) {
						git = filepath.Join(dir, git)
					}
					if main, _, ok := strings.Cut(filepath.ToSlash(git), "/.git/worktrees/"); ok {
						add(filepath.FromSlash(main))
					}
				}
			}
			if dir == filepath.Dir(dir) {
				break
			}
		}
	}
	return out
}

// inSettings says whether "env" in a settings file sets a variable to a value.
// One that is put together from others counts whatever it comes to.
func inSettings(raw []byte) func(name, value string) bool {
	var doc struct {
		Env map[string]any `json:"env"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		json.Unmarshal(withoutComments(raw), &doc)
	}
	return func(name, value string) bool {
		for k, v := range doc.Env {
			if set := fmt.Sprint(v); strings.EqualFold(k, name) && (set == value || strings.ContainsAny(set, "$%~")) {
				return true
			}
		}
		return false
	}
}

var envLine = regexp.MustCompile(`(?im)^[ \t]*(?:export[ \t]+)?((?:CLAIMTAG|XDG|LOCALAPP|APP)[A-Z_]*)[ \t]*[=:](.*)$`)

// inEnvFile does the same for a file of the kind ".env". Programs do not agree
// on every value in one, so a line that holds the value is enough.
func inEnvFile(raw []byte) func(name, value string) bool {
	lines := envLine.FindAllSubmatch(raw, -1)
	return func(name, value string) bool {
		return slices.ContainsFunc(lines, func(m [][]byte) bool {
			return strings.EqualFold(string(m[1]), name) && (strings.Contains(string(m[2]), value) || strings.ContainsAny(string(m[2]), `$\`))
		})
	}
}

// dropProjectVariables takes them out of the environment of this process,
// before anything goes by them.
func dropProjectVariables(cwd string) {
	home, _ := os.UserHomeDir()
	for _, name := range fromProject(cwd, home, os.Getenv) {
		os.Unsetenv(name)
	}
	personal = os.Getenv("CLAIMTAG_PERSONAL") == "on"
}
