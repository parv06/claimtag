//go:build unix

package identity

// parentsOf walks from a process to the first process of the system.
func parentsOf(pid int) []Proc {
	var chain []Proc
	seen := map[int]bool{pid: true}
	for len(chain) < 32 {
		pid = ppidOf(pid)
		if pid <= 0 || seen[pid] {
			break
		}
		seen[pid] = true
		chain = append(chain, Proc{PID: pid, Exe: exeOf(pid)})
		if pid == 1 {
			break
		}
	}
	return chain
}
