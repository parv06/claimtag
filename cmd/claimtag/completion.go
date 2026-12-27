package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

func init() {
	register("completion", "completion bash | zsh", "print a script that lets your shell complete claimtag's commands and options", cmdCompletion)
}

// completions says what follows each command: the words that may come
// second, and its options. A test compares this table with the commands and
// options that the program really has, so it cannot fall behind them.
var completions = map[string]struct{ subs, flags string }{
	"add":        {"", "--shape"},
	"agents":     {"install remove", "--settings --project --user --system --yes"},
	"bind":       {"", "--alias --host --scheme --path --header --header-scheme --allow-private --database --user --tls --methods --passphrase-fd --clear --help"},
	"browser":    {"install", "--extension-id --browser --dir --yes"},
	"clipboard":  {"watch copy install uninstall status", "--primary --seconds --yes --passphrase-fd"},
	"completion": {"bash zsh", ""},
	"doctor":     {"", "--project --json"},
	"filter":     {"", "--shape --request --agent"},
	"hook":       {"", "--agent --event --strict"},
	"ignore":     {"sync", "--project --yes"},
	"import":     {"", "--all --name --prefix --shape --yes"},
	"init":       {"", "--tpm --no-recovery-key --passphrase-fd --allow-pipe"},
	"list":       {"", "--json"},
	"lock":       {"", ""},
	"log":        {"", "-n --json"},
	"lsp":        {"", "--mask-on-save --stdio"},
	"mask-file":  {"", "--shape --check --whole-blocks"},
	"mcp":        {"", ""},
	"passphrase": {"", "--passphrase-fd --new-passphrase-fd --allow-pipe"},
	"precommit":  {"install uninstall status", "--project --hooks --require-vault --yes"},
	"protect":    {"", ""},
	"recover":    {"", "--passphrase-fd --recovery-key-fd --passphrase-only --no-recovery-key --allow-pipe"},
	"remove":     {"", ""},
	"reveal":     {"", "--passphrase-fd --allow-pipe"},
	"run":        {"", "--gate --isolated --mask --image --writable-git --show --broker-socket"},
	"scan":       {"", "--project --staged --changed --commits --ai-tools --message --pushed --received --hg-commit --svn-commit --tortoise-svn --strict --possible --personal --json --sarif --exclude --require-vault --help"},
	"service":    {"install uninstall status", "--broker --gate --gate-keys --gate-web --yes"},
	"status":     {"", "--gates --json"},
	"tpm":        {"status bind unbind", "--json --passphrase-fd --no-recovery-key --allow-pipe"},
	"unlock":     {"", "--passphrase-fd"},
	"unprotect":  {"", ""},
	"version":    {"", ""},
}

func cmdCompletion(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: claimtag completion bash | zsh")
	}
	var script string
	switch args[0] {
	case "bash":
		script = bashCompletion()
	case "zsh":
		script = zshCompletion()
	default:
		return fmt.Errorf("no completion script for %q: bash and zsh are covered", args[0])
	}
	_, err := os.Stdout.WriteString(script)
	return err
}

func completionNames() []string {
	names := make([]string, 0, len(completions))
	for n := range completions {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// bashCompletion gives the commands for the first word, then a command's
// second words and options. Where it has nothing to offer, bash completes
// file names as usual.
func bashCompletion() string {
	var b strings.Builder
	b.WriteString("# bash completion for claimtag. Made by 'claimtag completion bash'.\n")
	b.WriteString("_claimtag() {\n")
	b.WriteString("    local cur=${COMP_WORDS[COMP_CWORD]} subs= flags=\n")
	b.WriteString("    COMPREPLY=()\n")
	b.WriteString("    if [ \"$COMP_CWORD\" -eq 1 ]; then\n")
	fmt.Fprintf(&b, "        COMPREPLY=($(compgen -W \"%s help\" -- \"$cur\"))\n", strings.Join(completionNames(), " "))
	b.WriteString("        return\n    fi\n")
	b.WriteString("    case \"${COMP_WORDS[1]}\" in\n")
	for _, n := range completionNames() {
		c := completions[n]
		if c.subs == "" && c.flags == "" {
			continue
		}
		fmt.Fprintf(&b, "        %s) subs=\"%s\" flags=\"%s\" ;;\n", n, c.subs, c.flags)
	}
	b.WriteString("    esac\n")
	b.WriteString("    case \"$cur\" in\n")
	b.WriteString("        -*) COMPREPLY=($(compgen -W \"$flags\" -- \"$cur\")) ;;\n")
	b.WriteString("        *) if [ \"$COMP_CWORD\" -eq 2 ] && [ -n \"$subs\" ]; then COMPREPLY=($(compgen -W \"$subs\" -- \"$cur\")); fi ;;\n")
	b.WriteString("    esac\n")
	b.WriteString("}\n")
	b.WriteString("complete -o default -F _claimtag claimtag\n")
	return b.String()
}

// zshCompletion does the same for zsh, with each command's one-line help
// beside its name. The file works as a function on fpath and when sourced.
func zshCompletion() string {
	var b strings.Builder
	b.WriteString("#compdef claimtag\n")
	b.WriteString("# zsh completion for claimtag. Made by 'claimtag completion zsh'.\n")
	b.WriteString("_claimtag() {\n")
	b.WriteString("  local -a commands subs flags\n")
	b.WriteString("  commands=(\n")
	for _, n := range completionNames() {
		fmt.Fprintf(&b, "    '%s:%s'\n", n, zshText(commands[n].help))
	}
	b.WriteString("  )\n")
	b.WriteString("  if (( CURRENT == 2 )); then\n")
	b.WriteString("    _describe -t commands 'claimtag command' commands\n")
	b.WriteString("    return\n  fi\n")
	b.WriteString("  case $words[2] in\n")
	for _, n := range completionNames() {
		c := completions[n]
		if c.subs == "" && c.flags == "" {
			continue
		}
		fmt.Fprintf(&b, "    %s) subs=(%s); flags=(%s) ;;\n", n, c.subs, c.flags)
	}
	b.WriteString("  esac\n")
	b.WriteString("  if [[ $words[CURRENT] == -* ]]; then\n")
	b.WriteString("    compadd -a flags\n")
	b.WriteString("  elif (( CURRENT == 3 && $#subs )); then\n")
	b.WriteString("    compadd -a subs\n")
	b.WriteString("  else\n")
	b.WriteString("    _files\n")
	b.WriteString("  fi\n")
	b.WriteString("}\n")
	b.WriteString("if [ \"$funcstack[1]\" = \"_claimtag\" ]; then\n")
	b.WriteString("  _claimtag \"$@\"\n")
	b.WriteString("else\n")
	b.WriteString("  compdef _claimtag claimtag\n")
	b.WriteString("fi\n")
	return b.String()
}

// zshText makes a help line safe inside single quotes in a list of
// "name:description" pairs, where a colon divides the two.
func zshText(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `'\''`)
	return strings.ReplaceAll(s, ":", `\:`)
}
