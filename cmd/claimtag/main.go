// claimtag is the command line for the vault service.
package main

import (
	"fmt"
	"os"
	"sort"
)

type command struct {
	run   func(args []string) error
	usage string
	help  string
}

var commands = map[string]command{}

func register(name, usage, help string, run func([]string) error) {
	commands[name] = command{run: run, usage: usage, help: help}
}

func main() {
	if len(os.Args) < 2 || spelled(os.Args[1]) == "help" {
		printHelp()
		return
	}
	cmd, ok := commands[spelled(os.Args[1])]
	if !ok {
		fmt.Fprintf(os.Stderr, "claimtag: unknown command %q. Run 'claimtag help'.\n", os.Args[1])
		os.Exit(2)
	}
	if err := cmd.run(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "claimtag:", err)
		os.Exit(1)
	}
}

// spelled returns the command that a word means. Most programs give their help
// and their version by an option.
func spelled(word string) string {
	switch word {
	case "-h", "--help":
		return "help"
	case "-V", "--version":
		return "version"
	}
	return word
}

func printHelp() {
	fmt.Println("claimtag keeps real secrets away from AI tools: project files hold masks, the vault holds the originals.")
	fmt.Println()
	fmt.Println("Commands:")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Printf("  %-34s %s\n", commands[n].usage, commands[n].help)
	}
	fmt.Println()
	fmt.Println("The vault service must be running: start it with 'claimtagd'.")
}
