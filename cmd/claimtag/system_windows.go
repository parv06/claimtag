package main

// On Windows the folders for everybody are looked after by their own access
// lists, and a write that is not allowed fails with a message of its own.

func notRoots(string) string { return "" }

func writable(string) bool { return true }
