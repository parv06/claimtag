package paths

import (
	"fmt"
	"os"
	"strings"
)

// OwnerInFile reads the name of the vault's owner from the file the package
// installs: one name on a line of its own, among comments and empty lines.
// An empty name with no error means the file names nobody. Two names are an
// error and not a choice: which user the vault answers must not depend on
// the order of lines.
func OwnerInFile(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	var names []string
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			names = append(names, line)
		}
	}
	switch len(names) {
	case 0:
		return "", nil
	case 1:
		return names[0], nil
	}
	return "", fmt.Errorf("%s names %d owners (%s). The vault answers one user: leave one name in that file", file, len(names), strings.Join(names, ", "))
}
