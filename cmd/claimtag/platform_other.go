//go:build !windows

package main

import "errors"

// The registry exists on Windows only. Nothing on other systems calls these
// with work to do; they are here so that one set of commands builds everywhere.

var errWindowsOnly = errors.New("this is done through the registry, on Windows only")

func registerNativeHost(key, manifest string) error  { return errWindowsOnly }
func nativeHostRegistered(key, manifest string) bool { return false }
func setRunAtSignIn(name, command string) error      { return errWindowsOnly }
func runAtSignIn(name string) (string, bool)         { return "", false }
func removeRunAtSignIn(name string) error            { return errWindowsOnly }
func startDetached(path string, args ...string) error {
	return errWindowsOnly
}
