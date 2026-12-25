package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"claimtag/internal/ipc"
	"claimtag/internal/secmem"
	"claimtag/rules"
)

func init() {
	register("import", "import FILE|- [--all | --name A,B] [--shape] [--yes]", "store the secrets of a .env file in the vault and put masks in the file ('-' reads NAME=value lines from standard input)", cmdImport)
}

// envEntry is one NAME=value line of a .env file.
type envEntry struct {
	Name  string
	Value []byte
}

var envLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_.-]*)\s*=\s*(.*?)\s*$`)

// secretName matches names that usually hold a secret.
var secretName = regexp.MustCompile(`(?i)(key|secret|token|password|passwd|pwd|credential|private|auth)`)

// parseEnv reads NAME=value lines. Comments and blank lines are skipped, a
// leading "export" is allowed, and one pair of quotes around a value is removed.
func parseEnv(data []byte) []envEntry {
	var out []envEntry
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if t := strings.TrimSpace(line); t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		m := envLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		v := m[2]
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		out = append(out, envEntry{Name: m[1], Value: []byte(v)})
	}
	return out
}

// looksSecret says whether a line is offered for import without being named:
// its name says so, or its value has the shape of a well-known key.
func looksSecret(e envEntry) bool {
	return secretName.MatchString(e.Name) || len(rules.Detect(e.Value)) > 0
}

func cmdImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	all := fs.Bool("all", false, "store every value in the file, not only those that look like secrets")
	names := fs.String("name", "", "store only these names, separated by commas")
	shape := fs.Bool("shape", false, "use masks with the same length and character classes as the values")
	yes := fs.Bool("yes", false, "do not ask")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 1 {
		return errors.New("usage: claimtag import FILE|- [--all | --name A,B] [--shape] [--yes]")
	}
	path := pos[0]
	// "-" takes NAME=value lines from another program, for example the
	// export command of a password manager. There is then no file to mask.
	fromStdin := path == "-"
	var data []byte
	if fromStdin {
		if stdinIsTerminal() {
			return errors.New("'import -' reads NAME=value lines from another program, for example: op inject -i .env.tpl | claimtag import - --yes")
		}
		path = "standard input"
		data, err = io.ReadAll(io.LimitReader(os.Stdin, maxFileSize))
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return err
	}
	defer secmem.Wipe(data)
	wanted := map[string]bool{}
	for _, n := range strings.Split(*names, ",") {
		if n = strings.TrimSpace(n); n != "" {
			wanted[n] = true
		}
	}
	var take []envEntry
	var skipped, inURL []string
	for _, e := range parseEnv(data) {
		switch {
		case len(e.Value) == 0 || strings.HasPrefix(string(e.Value), "ctag_"):
			continue // nothing to store, or already a mask
		case len(wanted) > 0 && !wanted[e.Name]:
			continue
		case len(wanted) > 0 || *all || looksSecret(e):
			take = append(take, e)
		default:
			skipped = append(skipped, e.Name)
		}
		if v := string(e.Value); strings.Contains(v, "://") && strings.Contains(v, "@") {
			inURL = append(inURL, e.Name)
		}
	}
	if len(take) == 0 {
		fmt.Println("Nothing to import: no line of " + path + " looks like a secret. Name one with --name, or use --all.")
		return nil
	}
	if fromStdin {
		fmt.Println("These values from standard input go into the vault:")
	} else {
		fmt.Println("These values of " + path + " go into the vault, and the file gets their masks:")
	}
	for _, e := range take {
		fmt.Println("  " + e.Name)
	}
	if len(skipped) > 0 {
		fmt.Println("Left as they are (they do not look like secrets): " + strings.Join(skipped, ", "))
	}
	if len(inURL) > 0 {
		fmt.Println("Holding a password inside an address: " + strings.Join(inURL, ", ") + ".")
		fmt.Println("  A whole address is stored as one secret. To mask the password wherever it appears, also add it by itself with: claimtag add NAME")
	}
	if fromStdin && !*yes {
		// Standard input is taken by the data, so there is nobody to ask.
		fmt.Println("Nothing was stored. Run it again with --yes to store them.")
		return nil
	}
	if !*yes && !confirm("\nStore these and change the file? [y/N] ") {
		fmt.Println("Nothing was changed.")
		return nil
	}
	stored := 0
	for _, e := range take {
		resp, err := call(&ipc.Request{Op: ipc.OpAdd, Name: e.Name, Value: e.Value, Shape: *shape})
		if err != nil {
			// One refusal (a name that is taken, a value too short to mask safely) does not stop the rest.
			fmt.Printf("  %s: not stored: %v\n", e.Name, err)
			continue
		}
		stored++
		fmt.Printf("  %s is stored. Its mask is %s\n", resp.Secret.Name, resp.Secret.Mask)
	}
	if stored == 0 {
		return errors.New("nothing was stored")
	}
	if fromStdin {
		fmt.Println("Put each mask where its value was, for example in your .env file.")
		return nil
	}
	if _, err := maskOneFile(path, *shape, false, namesByID()); err != nil {
		return fmt.Errorf("the secrets are stored, but %s could not be changed: %w", path, err)
	}
	return nil
}
