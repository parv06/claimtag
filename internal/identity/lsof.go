package identity

import (
	"strconv"
	"strings"
)

// parseLsof reads the output of `lsof -Fpun` and returns the process whose
// socket goes from the caller's address to the service's address. Each
// process is a block of lines: "p<pid>", "u<uid>", then one "n<from>-><to>"
// line per socket. The service's own end of the connection has the two
// addresses the other way round, so it never matches.
func parseLsof(out, from, to string) (pid, uid int, ok bool) {
	want := "n" + from + "->" + to
	curPID, curUID := 0, -1
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "p"):
			curPID, _ = strconv.Atoi(line[1:])
			curUID = -1
		case strings.HasPrefix(line, "u"):
			if n, err := strconv.Atoi(line[1:]); err == nil {
				curUID = n
			}
		case line == want:
			if curPID > 0 && curUID >= 0 {
				return curPID, curUID, true
			}
		}
	}
	return 0, -1, false
}
