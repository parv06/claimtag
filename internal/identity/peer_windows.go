package identity

import (
	"errors"
	"fmt"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

// sioAFUnixGetPeerPID asks Windows for the process at the other end of an
// AF_UNIX socket (SIO_AF_UNIX_GETPEERPID in afunix.h).
const sioAFUnixGetPeerPID = 0x58000100

// ownSID is the security identifier of the user this process runs as.
func ownSID() (*windows.SID, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return tu.User.Sid.Copy()
}

// rid is the last number of a security identifier. For a user's account it
// is the number that tells the accounts of one machine or domain apart.
func rid(sid *windows.SID) int {
	n := sid.SubAuthorityCount()
	if n == 0 {
		return 0
	}
	return int(sid.SubAuthority(uint32(n) - 1))
}

// CurrentUID is the number that stands for this process's user. See Peer.UID.
func CurrentUID() int {
	sid, err := ownSID()
	if err != nil {
		return -1
	}
	return rid(sid)
}

// FromConn returns the system's view of the process that connected.
//
// Windows gives the caller's process id. The user is read from that
// process's token and compared, as a whole identifier, with this process's
// user. Verified is always false: between the two steps the number could, in
// principle, be given to another process.
func FromConn(c *net.UnixConn) (Peer, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return Peer{}, err
	}
	var (
		pid  uint32
		cerr error
	)
	if err := raw.Control(func(fd uintptr) {
		var n uint32
		cerr = windows.WSAIoctl(windows.Handle(fd), sioAFUnixGetPeerPID, nil, 0, (*byte)(unsafe.Pointer(&pid)), 4, &n, nil, 0)
	}); err != nil {
		return Peer{}, err
	}
	if cerr != nil {
		return Peer{}, fmt.Errorf("Windows gave no process id for the caller: %w", cerr)
	}
	return peerOfPID(pid)
}

// peerOfPID describes a process. It fails when the process cannot be opened
// or its user cannot be read, and then the caller counts as unidentified.
//
// It fails too for a process that has ended. Windows keeps such a process
// as long as anybody holds a handle to it, with its user and its program
// file still readable, but without its place in the list of processes: so
// nothing would be known of what started it, and it would pass for a program
// that no AI tool started.
func peerOfPID(pid uint32) (Peer, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return Peer{}, fmt.Errorf("the caller's process could not be opened: %w", err)
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil || code != stillActive {
		return Peer{}, errEnded
	}
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err != nil {
		return Peer{}, fmt.Errorf("the caller's user could not be read: %w", err)
	}
	defer tok.Close()
	tu, err := tok.GetTokenUser()
	if err != nil {
		return Peer{}, fmt.Errorf("the caller's user could not be read: %w", err)
	}
	own, err := ownSID()
	if err != nil {
		return Peer{}, err
	}
	uid := rid(tu.User.Sid)
	if !tu.User.Sid.Equals(own) && uid == rid(own) {
		uid = -2 // a different user whose identifier ends in the same number
	}
	p := Peer{PID: int(pid), UID: uid, GID: -1, Exe: imageName(h)}
	listed := false
	if p.Parents, listed = chainOf(pid); !listed {
		return Peer{}, errEnded
	}
	return p, nil
}

// stillActive is what Windows gives as the exit code of a process that runs.
const stillActive = 259

var errEnded = errors.New("the calling program ended before it could be looked at")

func imageName(h windows.Handle) string {
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

func exeOf(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	return imageName(h)
}

// parentsOf walks up the chain of parents with one snapshot of the process
// list. Windows keeps a parent's number after the parent is gone and may give
// it to a new process, so this is best effort like everywhere else.
func parentsOf(pid uint32) []Proc {
	chain, _ := chainOf(pid)
	return chain
}

// chainOf is parentsOf, and says whether the process itself is in the list
// of processes that run.
func chainOf(pid uint32) (chain []Proc, listed bool) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, false
	}
	defer windows.CloseHandle(snap)
	parent := map[uint32]uint32{}
	name := map[uint32]string{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		parent[e.ProcessID] = e.ParentProcessID
		name[e.ProcessID] = windows.UTF16ToString(e.ExeFile[:])
	}
	_, listed = parent[pid]
	seen := map[uint32]bool{pid: true}
	for len(chain) < 32 {
		next, ok := parent[pid]
		if !ok || next == 0 || seen[next] {
			break
		}
		seen[next] = true
		pid = next
		// A process of the system may not be opened, and then the list's own
		// name for it, the file's name without its folder, stands in.
		pr := Proc{PID: int(pid), Exe: exeOf(pid)}
		if pr.Exe == "" {
			pr.Name = name[pid]
		}
		chain = append(chain, pr)
	}
	return chain, listed
}
