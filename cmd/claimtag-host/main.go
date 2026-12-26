// claimtag-host is started by Chrome when the claimtag extension asks for it.
// It asks the vault service what to mask in a text, which values are masks and
// what the vault's state is, and nothing else.
package main

import (
	"fmt"
	"os"

	"claimtag/internal/ipc"
	"claimtag/internal/nativehost"
	"claimtag/internal/paths"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--help" || os.Args[1] == "-h" || os.Args[1] == "--version") {
		fmt.Println("claimtag-host is started by the browser, not by hand. Set it up with: claimtag browser install")
		return
	}
	// The browser tells the bridge which extension started it. The browser
	// itself only starts the bridge for extensions named in the manifest;
	// the check here is a second line.
	extension, ok := nativehost.StartedBy(os.Args[1:])
	if !ok {
		fmt.Fprintln(os.Stderr, "claimtag-host: not started by the claimtag browser extension")
		os.Exit(2)
	}
	sock := paths.ClientSocket()
	call := func(req *ipc.Request) (*ipc.Response, error) { return ipc.Call(sock, req) }
	if err := nativehost.Serve(os.Stdin, os.Stdout, call, extension); err != nil {
		os.Exit(1)
	}
}
