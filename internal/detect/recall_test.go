package detect

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/rand"
	"net/url"
	"sort"
	"strings"
	"testing"
)

// This test measures how much of what it should find the package does find.
// It writes made-up secrets in the ways people and programs write them, and
// counts. The secrets are made here, from a fixed seed, and open nothing:
// those of letters and digits carry the word FAKE, those in hexadecimal fa4e.
//
// The texts are written by the same hand as the rules, so the numbers are a
// floor against going back, and no promise for the files of others. The
// numbers in docs/DETECTION.md are the ones this test prints.

// maker makes one value of a kind.
type maker struct {
	kind  string
	human bool
	make  func(r *rand.Rand) string
}

func from(alphabet string, n int, mark string) func(*rand.Rand) string {
	return func(r *rand.Rand) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = alphabet[r.Intn(len(alphabet))]
		}
		copy(b[r.Intn(n-len(mark)+1):], mark)
		return string(b)
	}
}

const (
	lower  = "abcdefghijklmnopqrstuvwxyz"
	upper  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digits = "0123456789"
)

var people = strings.Fields(`amber anchor apricot badger bamboo beacon bishop blossom breeze canyon cedar cobalt comet copper coral cricket
	daisy delta ember falcon fennel fjord galaxy ginger glacier harbor hazel heron indigo iris jasmine jupiter kestrel lagoon lantern lemon
	lotus magnet mango maple meadow nebula nutmeg oasis onyx orchid otter panther pepper pigeon planet quartz raven saffron salmon sierra
	thunder tulip velvet violet walnut walrus willow zephyr`)

func cap1(w string) string { return strings.ToUpper(w[:1]) + w[1:] }

var makers = []maker{
	{"hexadecimal, 32", false, from("0123456789abcdef", 32, "fa4e")},
	{"hexadecimal, 64", false, from("0123456789abcdef", 64, "fa4e")},
	{"letters and digits, 20", false, from(lower+upper+digits, 20, "FAKE")},
	{"letters and digits, 32", false, from(lower+upper+digits, 32, "FAKE")},
	{"letters and digits, 48", false, from(lower+upper+digits, 48, "FAKE")},
	{"small letters and digits, 24", false, from(lower+digits, 24, "fake")},
	{"capitals and digits (base32), 32", false, from(upper+"234567", 32, "FAKE")},
	{"base64, 44", false, func(r *rand.Rand) string {
		b := make([]byte, 32)
		r.Read(b)
		copy(b[3*r.Intn(9):], "\x14\x02\x84") // reads FAKE
		return base64.StdEncoding.EncodeToString(b)
	}},
	{"UUID", false, func(r *rand.Rand) string {
		h := from("0123456789abcdef", 32, "fa4e")(r)
		return h[:8] + "-" + h[8:12] + "-4" + h[13:16] + "-a" + h[17:20] + "-" + h[20:]
	}},
	{"small letters only, 20", false, from(lower, 20, "fake")},
	{"password: Word84!", true, func(r *rand.Rand) string {
		return fmt.Sprintf("%s%d%c", cap1(people[r.Intn(len(people))]), 10+r.Intn(990), "!#$*?@"[r.Intn(6)])
	}},
	{"password: word#Word7", true, func(r *rand.Rand) string {
		return fmt.Sprintf("%s%c%s%d", people[r.Intn(len(people))], "!#*?@&"[r.Intn(6)], cap1(people[r.Intn(len(people))]), r.Intn(10))
	}},
	{"password: WordWord1987", true, func(r *rand.Rand) string {
		return fmt.Sprintf("%s%s%d", cap1(people[r.Intn(len(people))]), cap1(people[r.Intn(len(people))]), 1950+r.Intn(80))
	}},
	{"password: W0rd-w0rd", true, func(r *rand.Rand) string {
		w := cap1(people[r.Intn(len(people))]) + "-" + people[r.Intn(len(people))]
		return strings.NewReplacer("a", "4", "e", "3", "o", "0", "i", "1").Replace(w)
	}},
	{"password: wordword77", true, func(r *rand.Rand) string {
		return fmt.Sprintf("%s%s%d", people[r.Intn(len(people))], people[r.Intn(len(people))], 10+r.Intn(90))
	}},
	{"password: wordword", true, func(r *rand.Rand) string {
		return people[r.Intn(len(people))] + people[r.Intn(len(people))]
	}},
}

// way is one way to write a value under a name. @N stands for the name, @V
// for the value; the name comes in the style of the place.
type way struct {
	what, file, text string
	style            func(name string) string
	pack             func(name, v string) string // instead of text
}

func big(n string) string   { return strings.ToUpper(strings.ReplaceAll(n, " ", "_")) }
func snake(n string) string { return strings.ReplaceAll(n, " ", "_") }
func kebab(n string) string { return strings.ReplaceAll(n, " ", "-") }
func camel(n string) string {
	w := strings.Fields(n)
	for i := range w[1:] {
		w[i+1] = cap1(w[i+1])
	}
	return strings.Join(w, "")
}
func pascal(n string) string { return cap1(camel(n)) }
func plain(n string) string  { return n }

var ways = []way{
	{what: ".env", file: ".env", text: "PORT=80\n@N=@V\nDEBUG=1\n", style: big},
	{what: ".env, exported, in quotes", file: ".env.local", text: "export @N=\"@V\"\n", style: big},
	{what: "YAML", file: "config.yaml", text: "app:\n  port: 80\n  @N: @V\n", style: snake},
	{what: "YAML in quotes", file: "values.yml", text: "auth:\n  @N: \"@V\"\n", style: camel},
	{what: "YAML, name and value", file: "deploy.yaml", text: "env:\n  - name: @N\n    value: @V\n", style: big},
	{what: "YAML, name and value in quotes", file: "deploy.yaml", text: "env:\n  - name: \"@N\"\n    value: \"@V\"\n", style: big},
	{what: "JSON", file: "config.json", text: "{\n  \"port\": 80,\n  \"@N\": \"@V\",\n  \"x\": 1\n}\n", style: camel},
	{what: "JSON on one line", file: "a.json", text: `{"id":1,"@N":"@V","ok":true}`, style: snake},
	{what: "JSON, key and value", file: "env.json", text: `[{"key": "@N", "value": "@V", "enabled": true}]`, style: snake},
	{what: "TOML", file: "app.toml", text: "[db]\n@N = \"@V\"\n", style: snake},
	{what: "INI", file: "app.ini", text: "[db]\nhost=db\n@N=@V\n", style: snake},
	{what: "Java properties", file: "application.properties", text: "server.port=80\nspring.datasource.@N=@V\n", style: kebab},
	{what: "XML element", file: "settings.xml", text: "<server><id>x</id><@N>@V</@N></server>", style: camel},
	{what: "XML key and value", file: "web.config", text: "<appSettings><add key=\"@N\" value=\"@V\" /></appSettings>", style: pascal},
	{what: "Python", file: "app.py", text: "import os\n@N = \"@V\"\n", style: big},
	{what: "Python argument", file: "app.py", text: "client = connect(host='db', @N='@V')\n", style: snake},
	{what: "Python dictionary", file: "app.py", text: "cfg = {'host': 'db', '@N': '@V'}\n", style: snake},
	{what: "Python with a type", file: "app.py", text: "@N: str = \"@V\"\n", style: big},
	{what: "Python environment", file: "app.py", text: "os.environ[\"@N\"] = \"@V\"\n", style: big},
	{what: "JavaScript constant", file: "app.js", text: "const @N = '@V';\n", style: camel},
	{what: "JavaScript object", file: "app.ts", text: "const c = { host: 'db', @N: '@V' };\n", style: camel},
	{what: "TypeScript with a type", file: "app.ts", text: "private readonly @N: string = '@V';\n", style: camel},
	{what: "Go", file: "main.go", text: "package main\n\nvar x, y int\n\nfunc main() {\n\t@N := \"@V\"\n}\n", style: camel},
	{what: "Go with a type", file: "main.go", text: "const @N string = \"@V\"\n", style: camel},
	{what: "Go struct", file: "main.go", text: "cfg := Config{Host: \"db\", @N: \"@V\"}\n", style: pascal},
	{what: "Java", file: "App.java", text: "private static final String @N = \"@V\";\n", style: big},
	{what: "Java setter", file: "App.java", text: "ds.set@N(\"@V\");\n", style: pascal},
	{what: "PHP define", file: "wp-config.php", text: "define( '@N', '@V' );\n", style: big},
	{what: "PHP array", file: "config.php", text: "'host' => 'db', '@N' => '@V',\n", style: snake},
	{what: "PHP variable", file: "config.php", text: "$@N = '@V';\n", style: snake},
	{what: "Ruby", file: "app.rb", text: "Client.new(host: 'db', @N: '@V')\n", style: snake},
	{what: "C#", file: "Program.cs", text: "var @N = \"@V\";\n", style: camel},
	{what: "C# index", file: "Program.cs", text: "config[\"@N\"] = \"@V\";\n", style: pascal},
	{what: "Rust", file: "main.rs", text: "let @N: &str = \"@V\";\n", style: snake},
	{what: "Kotlin", file: "App.kt", text: "val @N = \"@V\"\n", style: camel},
	{what: "Swift", file: "App.swift", text: "let @N: String = \"@V\"\n", style: camel},
	{what: "C", file: "main.c", text: "static const char @N[] = \"@V\";\n", style: snake},
	{what: "Terraform", file: "main.tf", text: "provider \"x\" {\n  @N = \"@V\"\n}\n", style: snake},
	{what: "shell assignment", file: "run.sh", text: "@N=@V ./server --port 80\n", style: big},
	{what: "shell export", file: ".bashrc", text: "export @N=@V\n", style: big},
	{what: "docker run -e", file: "", text: "docker run -d -e @N=@V -p 80:80 app\n", style: big},
	{what: "option with a space", file: "run.sh", text: "app --verbose --@N @V --port 80\n", style: kebab},
	{what: "option with =", file: "run.sh", text: "app --@N=@V --port 80\n", style: kebab},
	{what: "Dockerfile", file: "Dockerfile", text: "FROM alpine\nENV @N=@V\n", style: big},
	{what: "Dockerfile, old form", file: "Dockerfile", text: "FROM alpine\nENV @N @V\n", style: big},
	{what: "compose default", file: "docker-compose.yml", text: "environment:\n  - @N=${@N:-@V}\n", style: big},
	{what: "HTTP header", file: "", text: "curl -s -H \"X-@N: @V\" https://api.shop.test/v1\n", style: kebab},
	{what: "query of an address", file: "", style: snake, pack: func(n, v string) string {
		return "GET https://api.shop.test/v1?lang=en&" + n + "=" + url.QueryEscape(v) + "&page=2\n"
	}},
	{what: "connection string", file: "appsettings.json", text: "{\"Main\": \"Server=db;User Id=app;@N=@V;Encrypt=true\"}\n", style: pascal},
	{what: "a note", file: "notes.md", text: "The @N is @V and the port is 80.\n", style: plain},
	{what: "a note with a colon", file: "", text: "Hi! here is the @N: @V\nthanks\n", style: plain},
	{what: "a comment in a program", file: "app.py", text: "x = 1\n# old @N: @V\ny = 2\n", style: plain},
	{what: "table in a note", file: "notes.md", text: "| host | @N |\n| --- | --- |\n| db | @V |\n", style: plain},
	{what: "exported table", file: "export.csv", text: "name,url,@N\nShop,https://shop.test,@V\n", style: snake},
	{what: "text inside JSON", file: "", text: `{"body": "{\"id\": 1, \"@N\": \"@V\"}"}`, style: snake},
	{what: "base64", file: "", style: big, pack: func(n, v string) string {
		return "data: " + base64.StdEncoding.EncodeToString([]byte("HOST=db\n"+n+"="+v+"\nPORT=80\n"))
	}},
	{what: "hexadecimal", file: "", style: big, pack: func(n, v string) string {
		return hex.EncodeToString([]byte("HOST=db\n" + n + "=" + v + "\nPORT=80\n"))
	}},
	{what: "form of a web page", file: "", style: snake, pack: func(n, v string) string {
		return "user=anna&" + n + "=" + url.QueryEscape(v) + "&go=1"
	}},
}

// logins are places for a password that has no name beside it.
var logins = []way{
	{what: "address", file: "app.py", text: "url = 'postgres://app:@V@db.internal:5432/shop'\n"},
	{what: "address in .env", file: ".env", text: "DATABASE_URL=mysql://app:@V@db/shop\n"},
	{what: "curl -u", file: "", text: "curl -u 'anna:@V' https://api.shop.test/\n"},
	{what: "mysql -p", file: "run.sh", text: "mysql -h db -u app -p'@V' shop < dump.sql\n"},
	{what: "sshpass", file: "run.sh", text: "sshpass -p '@V' ssh app@host uptime\n"},
	{what: "redis-cli -a", file: "", text: "redis-cli -h cache -a '@V' ping\n"},
	{what: "docker login", file: "ci.sh", text: "docker login -u bot -p '@V' registry.shop.test\n"},
	{what: "SQL", file: "init.sql", text: "CREATE USER app WITH PASSWORD '@V';\n"},
	{what: "SQL, MySQL", file: "init.sql", text: "CREATE USER 'app'@'%' IDENTIFIED BY '@V';\n"},
	{what: ".netrc", file: ".netrc", text: "machine api.shop.test login anna password @V\n"},
	{what: ".pgpass", file: ".pgpass", text: "db:5432:shop:app:@V\n"},
	{what: "chpasswd", file: "Dockerfile", text: "RUN echo 'root:@V' | chpasswd\n"},
	{what: "Authorization: Basic", file: "", pack: func(_, v string) string {
		return "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("anna:"+v)) + "\n"
	}},
	{what: "Docker config.json", file: "config.json", pack: func(_, v string) string {
		return `{"auths": {"ghcr.io": {"auth": "` + base64.StdEncoding.EncodeToString([]byte("anna:"+v)) + `"}}}`
	}},
	{what: "Kubernetes Secret", file: "secret.yaml", pack: func(_, v string) string {
		return "apiVersion: v1\nkind: Secret\nmetadata:\n  name: db\ndata:\n  login: " + base64.StdEncoding.EncodeToString([]byte(v)) + "\n"
	}},
	{what: "Authorization: Bearer", file: "", text: "Authorization: Bearer @V\n"},
}

type tally struct{ found, possible, cut, all int }

func (t tally) rate() float64 { return 100 * float64(t.found) / float64(t.all) }

// eachMade writes every kind of value in every way, n times, with names that
// go round.
func eachMade(n int, each func(m maker, w way, v, text string)) {
	rng := rand.New(rand.NewSource(20261227))
	madeNames := []string{"api key", "access token", "client secret", "secret key", "auth token", "encryption key", "api token"}
	humanNames := []string{"password", "db password", "admin password", "passwd", "smtp password", "user pwd"}
	try := func(m maker, w way, name string) {
		v := m.make(rng)
		styled := name
		if w.style != nil {
			styled = w.style(name)
		}
		var text string
		if w.pack != nil {
			text = w.pack(styled, v)
		} else {
			text = strings.ReplaceAll(strings.ReplaceAll(w.text, "@N", styled), "@V", v)
		}
		each(m, w, v, text)
	}
	for _, m := range makers {
		names := madeNames
		if m.human {
			names = humanNames
		}
		for _, w := range ways {
			for i := 0; i < n; i++ {
				try(m, w, names[i%len(names)])
			}
		}
		for _, w := range logins {
			if m.human == (w.what == "Authorization: Bearer") {
				continue
			}
			for i := 0; i < n; i++ {
				try(m, w, "")
			}
		}
	}
}

func TestHowMuchIsFound(t *testing.T) {
	byKind, byWay := map[string]*tally{}, map[string]*tally{}
	count := func(m map[string]*tally, k string, found, possible, cut bool) {
		if m[k] == nil {
			m[k] = &tally{}
		}
		m[k].all++
		switch {
		case found:
			m[k].found++
		case possible:
			m[k].possible++
		case cut:
			m[k].cut++
		}
	}
	misses, example := map[string]int{}, map[string]string{}
	eachMade(24, func(m maker, w way, v, text string) {
		found, possible, cut := false, false, false
		at := strings.LastIndex(text, v)
		for _, f := range Search([]byte(text), Options{Name: w.file, Depth: DefaultDepth}) {
			// Packed: the place is judged by TestPlaces.
			whole := at < 0 || f.Start <= at && f.End >= at+len(v)
			found = found || whole && f.Sure >= Likely
			possible = possible || whole
			cut = cut || at >= 0 && f.Start < at+len(v) && f.End > at
		}
		count(byKind, m.kind, found, possible, cut)
		if m.kind != "password: wordword" {
			count(byWay, w.what, found, possible, cut)
			if !found {
				k := w.what + " / " + m.kind
				misses[k]++
				example[k] = text
			}
		}
	})

	show := func(title string, m map[string]*tally) (all tally) {
		var keys []string
		for k := range m {
			keys = append(keys, k)
			all.found += m[k].found
			all.possible += m[k].possible
			all.cut += m[k].cut
			all.all += m[k].all
		}
		sort.Slice(keys, func(i, j int) bool {
			if a, b := m[keys[i]].rate(), m[keys[j]].rate(); a != b {
				return a < b
			}
			return keys[i] < keys[j]
		})
		t.Logf("%s: %d of %d found (%.1f%%), %d more as possible, %d in part", title, all.found, all.all, all.rate(), all.possible, all.cut)
		for _, k := range keys {
			t.Logf("  %5.1f%%  and %4.1f%% possible, %d in part: %s", m[k].rate(), 100*float64(m[k].possible)/float64(m[k].all), m[k].cut, k)
		}
		return all
	}
	show("by kind of value", byKind)
	all := show("by the way it is written, without passwords of words alone", byWay)
	// The floors are a little below what is measured. A change that falls
	// below one has lost a way of writing, or a kind of value.
	if all.rate() < 98.5 || all.cut > 0 {
		t.Errorf("%.1f%% found and %d only in part, want at least 98.5%% and none", all.rate(), all.cut)
	}
	for k, n := range byWay {
		if n.rate() < 96 {
			t.Errorf("%s: %.1f%% found, want at least 96%%", k, n.rate())
		}
	}
	for k, n := range byKind {
		floor := 97.0
		switch k {
		case "small letters only, 20":
			floor = 84 // told from words by the order of the letters alone
		case "password: wordword":
			floor = 0 // told from a label in no way: likely only in a file made for logins
		}
		if n.rate() < floor {
			t.Errorf("%s: %.1f%% found, want at least %.0f%%", k, n.rate(), floor)
		}
	}
	if !testing.Verbose() {
		return
	}
	var ms []string
	for k := range misses {
		ms = append(ms, k)
	}
	sort.Slice(ms, func(i, j int) bool { return misses[ms[i]] > misses[ms[j]] })
	for i, k := range ms {
		if i < 70 {
			t.Logf("missed %2d of 24: %s: %q", misses[k], k, example[k])
		}
	}
}
