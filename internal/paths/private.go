package paths

import "os"

// MakePrivateDir creates a folder that only this user can open.
//
// A folder that already exists is left as it is: claimtag does not change the
// permissions of a folder it did not create. PrivateProblem says whether such
// a folder is private.
func MakePrivateDir(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return restrictNew(dir)
}
