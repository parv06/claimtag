package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"claimtag/internal/nativehost"
)

func init() {
	register("browser", "browser install --extension-id ID | --browser firefox", "let the browser extension reach the vault (the change is shown first)", cmdBrowser)
}

// nativeMessagingDir is the folder where a browser looks for the file that
// names the bridge program. On Windows the browser is told through the
// registry instead, and the file lives in claimtag's own folder.
//
//	Linux    below ~/.config (Firefox: ~/.mozilla)
//	macOS    below ~/Library/Application Support
//	Windows  %LOCALAPPDATA%\claimtag\native-messaging\<browser>
func nativeMessagingDir(goos, browser, home string, env func(string) string) (string, bool) {
	switch goos {
	case "darwin":
		sub, ok := map[string]string{
			"chrome":   "Google/Chrome",
			"chromium": "Chromium",
			"brave":    "BraveSoftware/Brave-Browser",
			"edge":     "Microsoft Edge",
			"firefox":  "Mozilla",
		}[browser]
		return filepath.Join(home, "Library", "Application Support", filepath.FromSlash(sub), "NativeMessagingHosts"), ok
	case "windows":
		_, ok := windowsNativeMessagingKeys[browser]
		local := env("LOCALAPPDATA")
		if local == "" {
			local = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(local, "claimtag", "native-messaging", browser), ok
	}
	if browser == "firefox" {
		return filepath.Join(home, ".mozilla", "native-messaging-hosts"), true
	}
	sub, ok := map[string]string{
		"chrome":   "google-chrome",
		"chromium": "chromium",
		"brave":    "BraveSoftware/Brave-Browser",
		"edge":     "microsoft-edge",
	}[browser]
	config := env("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, filepath.FromSlash(sub), "NativeMessagingHosts"), ok
}

// windowsNativeMessagingKeys are the registry keys, below HKEY_CURRENT_USER,
// where each browser looks for the bridge on Windows.
var windowsNativeMessagingKeys = map[string]string{
	"chrome":   `Software\Google\Chrome\NativeMessagingHosts`,
	"chromium": `Software\Chromium\NativeMessagingHosts`,
	"brave":    `Software\BraveSoftware\Brave-Browser\NativeMessagingHosts`,
	"edge":     `Software\Microsoft\Edge\NativeMessagingHosts`,
	"firefox":  `Software\Mozilla\NativeMessagingHosts`,
}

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
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		var ok bool
		if target, ok = nativeMessagingDir(runtime.GOOS, *browser, home, os.Getenv); !ok {
			return fmt.Errorf("unknown browser %q", *browser)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	host := filepath.Join(filepath.Dir(exe), "claimtag-host"+exeSuffix())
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
	summary := []string{"allow only the extension " + *id + " to start the bridge"}
	key := ""
	if runtime.GOOS == "windows" && *dir == "" {
		key = windowsNativeMessagingKeys[*browser] + `\` + nativehost.HostName
		summary = append(summary, `and point the registry key HKEY_CURRENT_USER\`+key+" at this file")
	}
	if old, err := os.ReadFile(path); err == nil && string(old) == string(content) && (key == "" || nativeHostRegistered(key, path)) {
		fmt.Println("Nothing to write: the browser already knows the bridge for this extension.")
		return nil
	}
	fmt.Println("This file tells the browser that the extension " + *id + " may start " + host + ".")
	fmt.Println("The bridge can ask the vault to mask text and to report its state. It cannot ask for an original.")
	if err := applyChanges([]change{{path: path, content: content, mode: 0o644, summary: summary}}, *yes); err != nil {
		return err
	}
	// The registry is written only after the file is: a "no" above leaves both alone.
	if now, err := os.ReadFile(path); key != "" && err == nil && string(now) == string(content) {
		if err := registerNativeHost(key, path); err != nil {
			return fmt.Errorf("the file was written, but the registry key could not be set: %w", err)
		}
		fmt.Println(`set HKEY_CURRENT_USER\` + key)
	}
	return nil
}

// exeSuffix is what this system adds to a program's file name.
func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
