//go:build unix

package identity

// programOf reads a process's program file, or its short name where the
// file cannot be read: never both.
func programOf(pid int) (exe, name string) {
	if exe = exeOf(pid); exe == "" {
		name = nameOf(pid)
	}
	return exe, name
}

// describe fills in what the system shows of the process p.PID: its program
// (see programOf) and its chain of parents.
func (p *Peer) describe() {
	p.Exe, p.Name = programOf(p.PID)
	p.Parents = parentsOf(p.PID)
}

// forget takes back what describe filled in, for a process that turned out
// not to be the one that was asked about.
func (p *Peer) forget() { p.Exe, p.Name, p.Parents = "", "", nil }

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
		exe, name := programOf(pid)
		chain = append(chain, Proc{PID: pid, Exe: exe, Name: name})
		if pid == 1 {
			break
		}
	}
	return chain
}
