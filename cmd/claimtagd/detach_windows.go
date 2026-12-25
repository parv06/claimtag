package main

import "golang.org/x/sys/windows"

// detach lets go of the console window the service was started in, so that
// a service started at sign-in leaves no window open.
func detach() {
	windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole").Call()
}
