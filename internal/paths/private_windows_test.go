//go:build windows

package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/windows"
)

func TestNewFolderIsPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "claimtag")
	if err := MakePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	if p := PrivateProblem(dir); p != "" {
		t.Errorf("a folder claimtag created is reported as not private: %s", p)
	}
	// The list is the folder's own: nothing comes from the parent.
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if control, _, err := sd.Control(); err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Errorf("the folder still takes access entries from its parent (control %#x, error %v)", control, err)
	}
	// A file created inside takes its list from the folder.
	file := filepath.Join(dir, "vault.json")
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := PrivateProblem(file); p != "" {
		t.Errorf("a file inside is not private: %s", p)
	}
}

// A folder that was there before is not claimtag's to change, and is reported.
func TestExistingFolderIsLeftAloneAndReported(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Open it to everyone ("WD"), as a shared folder would be.
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	err = windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
	runtime.KeepAlive(sd)
	if err != nil {
		t.Fatal(err)
	}
	if err := MakePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	if PrivateProblem(dir) == "" {
		t.Error("a folder open to everyone was reported as private: either MakePrivateDir changed it, or the check missed it")
	}
	if PrivateProblem(filepath.Join(dir, "missing")) == "" {
		t.Error("a missing folder was reported as private")
	}
}
