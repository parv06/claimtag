// Package plugins holds those files of the plugins that claimtag also writes by
// itself.
package plugins

import _ "embed"

// ClaudeModule is the module of the plugin for Claude Code. It is shown every
// request that Claude Code itself sends.
//
//go:embed claude-code/hooks/register.js
var ClaudeModule string
