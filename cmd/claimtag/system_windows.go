package main

import "os"

// On Windows the folders for everybody are looked after by their own access
// lists, and a write that is not allowed fails with a message of its own.

func notRoots(string) string { return "" }

func closedToOthers(string) string { return "" }

func writable(string) bool { return true }

// A file has no owner that a replacement would lose there: it gets the access
// list of its folder.
func keepOwner(*os.File, os.FileInfo) {}

func foreignHome(string) error { return nil }
