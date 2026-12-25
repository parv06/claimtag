package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"claimtag/internal/nativehost"
)

func init() {
	register("browser", "browser install --extension-id ID | --browser firefox", "let the browser extension reach the vault (the change is shown first)", cmdBrowser)
}

// nativeMessagingDirs are where each browser looks for the file that names
// the bridge program, below the user's configuration folder.
var nativeMessagingDirs = map[string]string{
	"chrome":   "google-chrome/NativeMessagingHosts",
	"chromium": "chromium/NativeMessagingHosts",
	"brave":    "BraveSoftware/Brave-Browser/NativeMessagingHosts",
	"edge":     "microsoft-edge/NativeMessagingHosts",
}

// Firefox keeps the file below the home folder, not the configuration folder.
const firefoxDir = ".mozilla/native-messaging-hosts"

func cmdBrowser(args []string) error {
	usage := errors.New("usage: claimtag browser install --extension-id ID [--browser chrome|chromium|brave|edge] [--dir DIR] [--yes]\n       claimtag browser install --browser firefox [--dir DIR] [--yes]")
	if len(args) == 0 || args[0] != "install" {
		return usage
	}
	fs := flag.NewFlagSet("browser install", flag.ContinueOnError)
	id := fs.String("extension-id", "", "")
	browser := fs.String("browser", "chrome", "")
	dir := fs.String("dir", "", "")
	yes := fs.Bool("yes", false, "")
	if _, err := parse(fs, args[1:]); err != nil {
		return usage
	}
	firefox := *browser == "firefox"
	if firefox {
		*id = nativehost.FirefoxID
	} else if *id == "" {
		return usage
	} else if !nativehost.ValidExtensionID(*id) {
		return errors.New("an extension id is 32 letters from a to p; chrome://extensions shows it")
	}
	target := *dir
	if target == "" {
		sub, ok := nativeMessagingDirs[*browser]
		if !ok && !firefox {
			return fmt.Errorf("unknown browser %q", *browser)
		}
		config := os.Getenv("XDG_CONFIG_HOME")
		if config == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			config = filepath.Join(home, ".config")
		}
		target = filepath.Join(config, sub)
		if firefox {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			target = filepath.Join(home, firefoxDir)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	host := filepath.Join(filepath.Dir(exe), "claimtag-host")
	if _, err := os.Stat(host); err != nil {
		return fmt.Errorf("claimtag-host was not found next to claimtag (%s)", host)
	}
	content, err := nativehost.Manifest(host, []string{*id})
	if firefox {
		content, err = nativehost.FirefoxManifest(host)
	}
	if err != nil {
		return err
	}
	path := filepath.Join(target, nativehost.HostName+".json")
	if old, err := os.ReadFile(path); err == nil && string(old) == string(content) {
		fmt.Println("Nothing to write: the browser already knows the bridge for this extension.")
		return nil
	}
	fmt.Println("This file tells the browser that the extension " + *id + " may start " + host + ".")
	fmt.Println("The bridge can ask the vault to mask text and to report its state. It cannot ask for an original.")
	return applyChanges([]change{{path: path, content: content, mode: 0o644,
		summary: []string{"allow only the extension " + *id + " to start the bridge"}}}, *yes)
}
