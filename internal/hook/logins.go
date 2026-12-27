package hook

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Other programs keep logins, keys and what was typed into them in files of
// their own, all over the home folder. Those that are there are protected
// without being registered. They are treated a little differently from the
// folders in DefaultProtected:
//
//   - a call that names one is refused;
//   - a search that starts above one is not. "rg x ~/.cargo" is ordinary work,
//     and what it prints is masked like every output;
//   - a program that copies or packs everything below a folder is refused when
//     one of them is in it: that output nobody masks;
//   - the owner can take one off the list.
//
// Left out are files that ordinary commands have to name. For those the masks
// in the output have to do, and an owner who wants more can register them:
// ~/.kube/config (kubectl --kubeconfig), ~/.docker/config.json, ~/.my.cnf
// (mysql --defaults-file), ~/.m2/settings.xml and ~/.gradle/gradle.properties.

// DefaultLogins are those places, by their names below the home folder.
var DefaultLogins = defaultLogins(runtime.GOOS)

func defaultLogins(goos string) []string {
	all := []string{
		// Git, and where code is kept.
		".git-credentials", ".config/git/credentials", ".netrc", ".config/gh/hosts.yml", ".config/glab-cli/config.yml",
		// Places from which packages come and to which they go.
		".npmrc", ".yarnrc.yml", ".pypirc", ".cargo/credentials.toml", ".cargo/credentials", ".gem/credentials", ".composer/auth.json", ".config/composer/auth.json",
		// Clouds, and what runs in them.
		".azure", ".oci", ".aliyun", ".terraform.d/credentials.tfrc.json", ".vault-token", ".s3cfg", ".boto", ".passwd-s3fs", ".config/rclone/rclone.conf",
		".config/doctl/config.yaml", ".fly/config.yml", ".config/.wrangler/config/default.toml", ".config/netlify/config.json", ".supabase/access-token",
		".config/ngrok/ngrok.yml", ".config/stripe/config.toml",
		// Data.
		".pgpass", ".mylogin.cnf", ".databrickscfg", ".snowflake/connections.toml", ".snowsql/config", ".kaggle/kaggle.json",
		".cache/huggingface/token", ".cache/huggingface/stored_tokens", ".huggingface/token",
		// Keys, and programs that keep passwords.
		".gnupg/private-keys-v1.d", ".gnupg/secring.gpg", ".password-store", ".config/op", ".config/sops/age/keys.txt",
		".bitcoin/wallet.dat", ".ethereum/keystore", ".foundry/keystores", ".config/solana/id.json", ".electrum/wallets",
		// The AI tools' own logins.
		".claude/.credentials.json", ".codex/auth.json", ".gemini/oauth_creds.json", ".qwen/oauth_creds.json", ".config/github-copilot",
		".local/share/opencode/auth.json", ".augment/session.json",
		// What was typed into a shell or a console.
		".bash_history", ".zsh_history", ".local/share/fish/fish_history", ".python_history", ".node_repl_history", ".psql_history", ".mysql_history", ".rediscli_history",
	}
	switch goos {
	case "windows":
		return append(all, "_netrc", "AppData/Roaming/postgresql/pgpass.conf", "AppData/Roaming/GitHub CLI/hosts.yml", "AppData/Roaming/gnupg/private-keys-v1.d",
			"AppData/Roaming/Bitwarden CLI/data.json", "AppData/Roaming/Microsoft/Credentials", "AppData/Local/Microsoft/Credentials", "AppData/Roaming/Microsoft/Protect",
			"AppData/Roaming/Microsoft/Windows/PowerShell/PSReadLine",
			"AppData/Local/Google/Chrome/User Data/Default", "AppData/Local/Microsoft/Edge/User Data/Default", "AppData/Local/BraveSoftware/Brave-Browser/User Data/Default",
			"AppData/Roaming/Mozilla/Firefox/Profiles")
	case "darwin":
		return append(all, "Library/Keychains", "Library/Cookies", "Library/Application Support/Bitwarden CLI/data.json", "Library/Application Support/com.vercel.cli/auth.json",
			"Library/Application Support/doctl/config.yaml",
			"Library/Application Support/Google/Chrome/Default", "Library/Application Support/Microsoft Edge/Default", "Library/Application Support/BraveSoftware/Brave-Browser/Default",
			"Library/Application Support/Firefox/Profiles")
	}
	return append(all, ".local/share/keyrings", ".local/share/kwalletd", ".config/Bitwarden CLI/data.json", ".local/share/com.vercel.cli/auth.json",
		".config/google-chrome/Default", ".config/chromium/Default", ".config/microsoft-edge/Default", ".config/BraveSoftware/Brave-Browser/Default",
		".mozilla/firefox", "snap/firefox/common/.mozilla/firefox", "snap/chromium/common/chromium/Default")
}

// usual are the names among them that many projects have a file of, too. A
// name like that counts only where it surely leads to the home folder.
var usual = []string{".npmrc", ".yarnrc.yml"}

// asksForHome finds in the text of a program what gives it the home folder.
var asksForHome = regexp.MustCompile(`(?i)home_?dir|expanduser|\bhome\b|userprofile|getpw`)

// addLogins puts the ones that this machine has on the list, without those
// that a line "!PATH" of the registered ones takes off it.
func (p *Policy) addLogins(registered []string) {
	var off []string
	for _, r := range registered {
		if path, ok := strings.CutPrefix(strings.TrimSpace(r), "!"); ok && filepath.IsAbs(path) {
			off = append(off, real(filepath.Clean(path)))
		}
	}
	p.logins = &loginIndex{byKey: map[string]string{}, usual: map[string]bool{}}
	for _, name := range DefaultLogins {
		path := filepath.Join(p.Home, filepath.FromSlash(name))
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		path = real(path)
		if slices.Contains(p.Logins, path) || p.protects(path) != "" || slices.ContainsFunc(off, func(dir string) bool { return under(path, dir) }) {
			continue
		}
		p.Logins = append(p.Logins, path)
		p.logins.byKey[norm(path)] = path
		p.logins.usual[path] = slices.Contains(usual, name)
		if rel, ok := p.HomeRel(path); ok {
			p.logins.below = append(p.logins.below, [2]string{norm(rel), path})
		} else { // through a link, to where somebody keeps such files together
			p.logins.apart = append(p.logins.apart, path)
		}
	}
}

// loginIndex finds a login by its path. A machine may have many of them, and
// each word of a command is compared with all of them.
type loginIndex struct {
	byKey map[string]string // by the path in the form in which paths are compared
	usual map[string]bool   // those with a name that projects have, too
	below [][2]string       // the name below the home folder in that form, and the path
	apart []string          // those that lie somewhere else
}

// covers returns the login that a path is, or lies in, or "".
func (l *loginIndex) covers(abs string) string {
	if l == nil || len(l.byKey) == 0 {
		return ""
	}
	key := norm(abs)
	for end := len(key); end > 0; end = strings.LastIndexByte(key[:end], '/') {
		if path := l.byKey[key[:end]]; path != "" {
			return path
		}
	}
	return ""
}

// in returns a login that a text names by its full path or from "~", or "". The
// text has the form in which paths are compared.
func (l *loginIndex) in(text string, homes []string) string {
	if l == nil {
		return ""
	}
	for _, path := range l.apart {
		if spelledIn(text, norm(path)) {
			return path
		}
	}
	for _, home := range append(homes, "~") {
		home = norm(home) + "/"
		for from := 0; len(l.below) > 0; {
			i := strings.Index(text[from:], home)
			if i < 0 {
				break
			}
			from += i + len(home)
			for _, one := range l.below {
				rest, ok := strings.CutPrefix(text[from:], one[0])
				if ok && (rest == "" || !isNameByte(rest[0])) {
					return one[1]
				}
			}
		}
	}
	return ""
}

// LiftsLogin says whether path is one of DefaultLogins, or a folder with one in
// it: something that the owner can take off the list.
func LiftsLogin(home, path string) bool {
	return slices.ContainsFunc(DefaultLogins, func(name string) bool {
		login := filepath.Join(home, filepath.FromSlash(name))
		return (under(login, path) || under(real(login), real(path))) && !under(home, path)
	})
}

// sweeps says whether the part of a pattern that can stand for a login asks for
// everything in a place, and for no login by its name: "**", or a "*" in the
// home folder.
func (p Policy) sweeps(dir string, part []string) bool {
	return slices.Contains(part, "**") ||
		!slices.ContainsFunc(part, spells) && slices.ContainsFunc(p.homes(), func(home string) bool { return under(home, dir) })
}

// guess is protects for a name that is tried in the home folder because the
// folder it is meant for is not known.
func (p Policy) guess(name string, how reading) string {
	prot := p.protects(filepath.Clean(filepath.Join(p.Home, name)))
	if prot != "" && p.logins != nil && p.logins.usual[prot] && !how.code {
		return ""
	}
	return prot
}

// carriers are the programs that take what they find in a folder somewhere
// else, unlike those that print it.
var carriers = set("cp", "scp", "rsync", "rclone", "aws", "gsutil", "docker", "podman", "kubectl", "tar", "bsdtar", "gtar", "7z", "7za", "7zz", "rar", "zip",
	"gzip", "zstd", "python", "python3", "copy-item", "xcopy", "robocopy")

// carries returns a login that a command takes along with the folder it goes
// through.
func (p Policy) carries(command []string, dir string) string {
	at := programAt(command)
	if at < 0 {
		return ""
	}
	name := program(command[at])
	runs := (name == "find" || name == "bfs" || name == "fd" || name == "fdfind") && slices.ContainsFunc(command[at:], func(w string) bool {
		return strings.HasPrefix(w, "-exec") || strings.HasPrefix(w, "-ok") || w == "-x" || w == "-X" || w == "--exec" || w == "--exec-batch"
	})
	if !carriers[name] && !runs {
		return ""
	}
	for _, login := range p.Logins {
		if under(login, dir) {
			return login
		}
	}
	return ""
}
