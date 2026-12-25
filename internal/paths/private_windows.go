//go:build windows

package paths

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows has no mode bits. What mode 0700 is elsewhere is, here, an access
// list of the folder's own with three entries: this user, the system account
// and the Administrators group. (An administrator can open any file on the
// machine whatever the list says, so leaving that group out would only hide
// the fact.) The list does not take entries from the parent folder, and the
// files and folders created inside take theirs from it.

// restrictNew gives a folder that claimtag has just created that access list.
func restrictNew(dir string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("cannot read this user's identifier: %w", err)
	}
	// D:P   an access list that inherits nothing from the parent
	// OICI  files and folders inside inherit the entry
	// FA    full access; SY the system account; BA the Administrators group
	sd, err := windows.SecurityDescriptorFromString(
		"D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return fmt.Errorf("cannot build the access list: %w", err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("cannot build the access list: %w", err)
	}
	err = windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
	runtime.KeepAlive(sd) // dacl points into sd
	if err != nil {
		return fmt.Errorf("cannot make %s private to this user: %w", dir, err)
	}
	return nil
}

// PrivateProblem returns "" when the access list of the file or folder admits
// only this user, the system account and the Administrators group, and
// otherwise one sentence that says what is wrong.
func PrivateProblem(path string) string {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "this user's identifier cannot be read: " + err.Error()
	}
	system, err1 := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	admins, err2 := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	owner, err3 := windows.CreateWellKnownSid(windows.WinCreatorOwnerSid)
	if err1 != nil || err2 != nil || err3 != nil {
		return "the system's built-in identifiers cannot be read"
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return "its access list cannot be read: " + err.Error()
	}
	defer runtime.KeepAlive(sd) // the entries below point into sd
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		return "it has no access list, so every user of this machine can open it"
	}
	const (
		allowed     = 0    // ACCESS_ALLOWED_ACE_TYPE
		inheritOnly = 0x08 // INHERIT_ONLY_ACE: the entry is for what is created inside
	)
	for i := uint32(0); i < 1024; i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(dacl, i, &ace) != nil {
			break // past the last entry
		}
		if ace.Header.AceType != allowed || ace.Mask == 0 {
			continue // an entry that denies, or one that grants nothing
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if sid.Equals(user.User.Sid) || sid.Equals(system) || sid.Equals(admins) {
			continue
		}
		// "Creator owner" stands for whoever creates a file inside, and
		// applies only to that file.
		if sid.Equals(owner) && ace.Header.AceFlags&inheritOnly != 0 {
			continue
		}
		return "its access list also admits " + sid.String() + "; only this user, the system account and Administrators should be on it"
	}
	return ""
}
