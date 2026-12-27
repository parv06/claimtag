package detect

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// kind is what a file's name says about how values are written in it.
type kind int

const (
	kindUnknown kind = iota // no name, or one that says nothing: a note, a prompt, a paste
	kindEnv                 // made to hold logins, one to a line: .env, .npmrc, credentials
	kindData                // settings: a value without quotes is the value itself
	kindCode                // a program: a value without quotes is the name of one
	kindLock                // written by a tool: no name in it holds a value of the owner's
)

// place is what is known about a text from the file it is in.
type place struct {
	kind kind
	// practice says that the file is made for trying things out: a test, an
	// example, a template. What stands in it under a name is mostly made up.
	practice bool
	form     form // a file that is written in a way of its own
	exported bool // a table that a program wrote: .csv
	joined   bool // not text, but the readable parts of something else
	named    bool // it is a file, and its name is known
	is       Extent
	personal bool // the numbers of people are looked for, too
	// unnumbered says that the numbers before its lines were taken off.
	unnumbered bool
}

// form is a way of writing logins that one program has for itself.
type form int

const (
	formNetrc  form = iota + 1 // machine NAME login USER password PASSWORD, on one line or on several
	formPgpass                 // PostgreSQL's: host:port:database:user:password
	formS3fs                   // s3fs's: access key:secret key, with a bucket before it or not
	formTyped                  // what was typed into a shell, one command to a line
)

var (
	codeExt = set(".go", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".py", ".pyi", ".rb", ".php", ".java", ".kt", ".kts",
		".cs", ".c", ".cc", ".cpp", ".cxx", ".h", ".hpp", ".hh", ".rs", ".swift", ".scala", ".pl", ".pm", ".lua", ".dart", ".m",
		".mm", ".groovy", ".gradle", ".tf", ".hcl", ".nix", ".jsonnet", ".libsonnet", ".bicep", ".ex", ".exs", ".erl", ".clj", ".cljs",
		".hs", ".ml", ".fs", ".fsx", ".vb", ".r", ".jl", ".sql", ".vue", ".svelte", ".astro", ".ps1", ".psm1", ".zig", ".nim", ".sol", ".coffee",
		".css", ".scss", ".less", ".html", ".htm", ".erb", ".ejs", ".hbs", ".jsp", ".cshtml", ".s", ".asm", ".proto", ".graphql", ".gql")
	dataExt = set(".yaml", ".yml", ".json", ".jsonc", ".json5", ".toml", ".ini", ".cfg", ".conf", ".cnf", ".properties", ".xml",
		".config", ".sh", ".bash", ".zsh", ".fish", ".bat", ".cmd", ".plist", ".service", ".desktop", ".http", ".rest", ".csv", ".tsv",
		".tfstate", ".har", ".settings", ".resx", ".inf", ".reg", ".ovpn", ".kubeconfig", ".ipynb")
	envNames = set("credentials", ".netrc", "_netrc", ".npmrc", ".pypirc", ".envrc", ".pgpass", "pgpass.conf", ".my.cnf", ".mylogin.cnf",
		".s3cfg", ".boto", ".dockercfg", ".htpasswd", ".git-credentials", ".yarnrc", ".yarnrc.yml", ".vault-token", "auth.json", ".gemrc",
		"nuget.config", ".passwd-s3fs", ".tfvars", "terraform.tfvars", "secrets.yml", "secrets.yaml", "secrets.json", "secrets.toml",
		"application.properties", "local.settings.json",
		"credentials.json", ".credentials.json", "credentials.toml", "credentials.yml", "credentials.yaml", "credentials.tfrc.json",
		"oauth_creds.json", "rclone.conf", ".databrickscfg", "kaggle.json")
	// Files made for logins whose name says so only together with its folder.
	loginPaths = []string{"gh/hosts.yml", "github cli/hosts.yml", "glab-cli/config.yml", ".docker/config.json", ".kube/config", "ngrok/ngrok.yml", ".ngrok2/ngrok.yml",
		"stripe/config.toml", "doctl/config.yaml", ".fly/config.yml", "netlify/config.json", ".wrangler/config/default.toml", "github-copilot/apps.json",
		"github-copilot/hosts.json", ".snowflake/connections.toml", ".snowsql/config", "huggingface/token", "huggingface/stored_tokens", ".supabase/access-token",
		".azure/accesstokens.json", ".azure/msal_token_cache.json", ".aliyun/config.json", ".oci/config", ".augment/session.json", ".m2/settings.xml", ".gradle/gradle.properties"}
	shellNames = set(".bashrc", ".bash_profile", ".bash_aliases", ".profile", ".zshrc", ".zshenv", ".zprofile", ".kshrc", ".cshrc", ".inputrc")
	lockNames  = set("package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml", "cargo.lock", "go.sum",
		"poetry.lock", "pipfile.lock", "composer.lock", "gemfile.lock", "flake.lock", "bun.lock", "uv.lock",
		"packages.lock.json", "gradle.lockfile", "pubspec.lock", "mix.lock", "podfile.lock")

	practiceName = regexp.MustCompile(`(?:^|[._-])(?:test|tests|spec|specs|mock|mocks|fixture|fixtures|stories|e2e)[._-]|[._-](?:test|tests|spec|mock|mocks|fixture|fixtures|stories)\.[a-z]+$|_test\.[a-z]+$|^test_|^conftest\.|tests?\.(?:java|kt|cs|swift|php|scala|groovy)$`)
	practiceDirs = set("test", "tests", "testing", "testdata", "test-data", "test_data", "__tests__", "__mocks__", "__fixtures__", "spec", "specs", "mock", "mocks",
		"fixture", "fixtures", "example", "examples", "sample", "samples", "demo", "demos", "e2e", "cypress", "androidtest")
)

func exampleName(base string) bool {
	for _, w := range []string{"example", "sample", "template", ".dist", "defaults"} {
		if strings.Contains(base, w) {
			return true
		}
	}
	return false
}

// placeOf reads a file's name or path.
func placeOf(name string) (p place) {
	if name == "" {
		return p
	}
	p.named = true
	name = strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
	parts := strings.Split(name, "/")
	base := parts[len(parts)-1]
	for _, dir := range parts[:len(parts)-1] {
		p.practice = p.practice || practiceDirs[dir]
	}
	ext := path.Ext(base)
	// .env.test is as real as .env. Only its name can say that it is not.
	if env := strings.HasPrefix(base, ".env") || ext == ".env"; env {
		p.practice = exampleName(base)
	} else {
		p.practice = p.practice || exampleName(base) || practiceName.MatchString(base)
	}

	switch {
	case lockNames[base] || ext == ".lock" || ext == ".sum":
		p.kind = kindLock
	case strings.HasPrefix(base, ".env") || ext == ".env" || envNames[base] || ext == ".tfvars" || slices.ContainsFunc(loginPaths, func(path string) bool { return strings.HasSuffix("/"+name, "/"+path) }):
		p.kind = kindEnv
		switch base {
		case ".netrc", "_netrc":
			p.form = formNetrc
		case ".pgpass", "pgpass.conf":
			p.form = formPgpass
		case ".passwd-s3fs":
			p.form = formS3fs
		}
	case codeExt[ext]:
		p.kind = kindCode
	case strings.HasSuffix(strings.TrimSuffix(base, ".txt"), "_history"):
		p.kind, p.form = kindData, formTyped
	case dataExt[ext], shellNames[base], strings.HasPrefix(base, "dockerfile"), strings.HasPrefix(base, "docker-compose"), base == "makefile", base == "config":
		p.kind = kindData
		p.exported = ext == ".csv" || ext == ".tsv"
	}
	return p
}
