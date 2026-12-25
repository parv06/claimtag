//go:build !windows

package main

// detach does nothing here: launchd and systemd start the service without a terminal.
func detach() {}
