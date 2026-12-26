// Command brokerprobe is a helper for packaging/test-units.sh: a stand-in API
// and a client for it, for a container that has neither curl nor a script
// language. It is not installed and is not part of any release.
//
//	brokerprobe serve ADDR FILE   listens on ADDR, answers every request with
//	                              200, and writes the Authorization header of
//	                              each request to FILE
//	brokerprobe get URL FILE      sends a GET to URL with "Bearer " and the
//	                              first word in FILE as its Authorization
//	                              header, and prints the status code
package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: brokerprobe serve ADDR FILE | brokerprobe get URL FILE")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2], os.Args[3])
	case "get":
		err = get(os.Args[2], os.Args[3])
	default:
		err = fmt.Errorf("%q is not understood", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "brokerprobe:", err)
		os.Exit(1)
	}
}

// serve keeps what it was sent in a file that only its user can read: with
// the broker in front of it, that is the original of a secret.
func serve(addr, file string) error {
	srv := &http.Server{
		Addr:              addr,
		ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := os.WriteFile(file, []byte(r.Header.Get("Authorization")+"\n"), 0o600); err != nil {
				http.Error(w, "could not write", http.StatusInternalServerError)
				return
			}
			fmt.Fprintln(w, "ok")
		}),
	}
	return srv.ListenAndServe()
}

func get(url, file string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	words := strings.Fields(string(raw))
	if len(words) == 0 {
		return fmt.Errorf("%s is empty", file)
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+words[0])
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	fmt.Println(resp.StatusCode)
	return nil
}
