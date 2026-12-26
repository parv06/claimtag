//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// importWorld is a vault that is open and empty, and a .env file to import.
type importWorld struct {
	*world
	t   *testing.T
	env string
}

func newImport(t *testing.T, body string) *importWorld {
	t.Helper()
	w := start(t)
	w.ok("", fx.Passphrase, "init")
	dir := w.path("project")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	i := &importWorld{world: w, t: t, env: filepath.Join(dir, ".env")}
	i.write(body)
	return i
}

func (i *importWorld) write(body string) {
	i.t.Helper()
	if err := os.WriteFile(i.env, []byte(body), 0o600); err != nil {
		i.t.Fatal(err)
	}
}

func (i *importWorld) file() string {
	i.t.Helper()
	raw, err := os.ReadFile(i.env)
	if err != nil {
		i.t.Fatal(err)
	}
	return string(raw)
}

// stored says whether the vault holds exactly value under name. The value
// is compared here and never printed.
func (i *importWorld) stored(name, value string) bool {
	i.t.Helper()
	cmd := exec.Command(filepath.Join(binDir, "claimtag"), "reveal", "--allow-pipe", name)
	res := i.runCmd(cmd, "", fx.Passphrase, false)
	return res.code == 0 && res.stdout == value+"\n"
}

// A private key in quotes runs over many lines. All of it is one value: the
// vault gets every line, and no line stays in the file.
func TestImportAValueOfSeveralLines(t *testing.T) {
	key := "-----BEGIN FAKE PRIVATE KEY-----\nFAKEFAKEFAKEFAKEFAKEFAKEFAKEFAKE0001\nFAKEFAKEFAKEFAKEFAKEFAKEFAKEFAKE0002\n-----END FAKE PRIVATE KEY-----"
	escaped := "FAKE-line-one-000001\\nFAKE-line-two-000002"
	i := newImport(t, "# keys\nSIGNING_PRIVATE_KEY=\""+key+"\" # used by the signer\nAPP_NAME=demo\nDEPLOY_KEY='"+strings.ReplaceAll(key, "0001", "0003")+"'\nJWT_PRIVATE_KEY=\""+escaped+"\"\n")
	res := i.ok("", "", "import", i.env, "--yes")
	after := i.file()
	for _, part := range []string{"FAKEFAKE", "BEGIN FAKE", "END FAKE", "FAKE-line"} {
		if strings.Contains(after, part) || strings.Contains(res.stdout+res.stderr, part) {
			t.Fatalf("a part of an original (%s) is still in the file, or was printed:\n%s", part, after)
		}
	}
	lines := strings.Split(after, "\n")
	if len(lines) != 6 || lines[0] != "# keys" || lines[2] != "APP_NAME=demo" ||
		!maskLine(lines[1], `SIGNING_PRIVATE_KEY="`, `" # used by the signer`) || !maskLine(lines[3], "DEPLOY_KEY='", "'") || !maskLine(lines[4], `JWT_PRIVATE_KEY="`, `"`) {
		t.Fatalf("the file after the import:\n%s", after)
	}
	if !i.stored("SIGNING_PRIVATE_KEY", key) || !i.stored("DEPLOY_KEY", strings.ReplaceAll(key, "0001", "0003")) {
		t.Error("the vault does not hold the whole value of several lines")
	}
	// \n inside double quotes is a line break for every program that reads the file.
	if !i.stored("JWT_PRIVATE_KEY", "FAKE-line-one-000001\nFAKE-line-two-000002") {
		t.Error("the vault does not hold the value with its line break")
	}
	i.assertClean()
}

// maskLine reports whether line is before, one mask, after.
func maskLine(line, before, after string) bool {
	return strings.HasPrefix(line, before) && strings.HasSuffix(line, after) &&
		maskRE.FindString(line) == line[len(before):len(line)-len(after)]
}

// What follows a value on its line is a comment, and no part of the value.
func TestImportKeepsCommentsAndQuotes(t *testing.T) {
	i := newImport(t, "API_TOKEN=\"FAKE-token-with-note-0001\" # rotate in March\r\nDB_PASSWORD=FAKE-pass-with-note-0002   # the old one\r\nexport  SERVICE_SECRET = 'FAKE-secret-0003-quoted'\r\n")
	i.ok("", "", "import", i.env, "--yes")
	lines := strings.Split(i.file(), "\r\n")
	if len(lines) != 4 || !maskLine(lines[0], `API_TOKEN="`, `" # rotate in March`) || !maskLine(lines[1], "DB_PASSWORD=", "   # the old one") ||
		!maskLine(lines[2], "export  SERVICE_SECRET = '", "'") {
		t.Fatalf("the file after the import:\n%q", i.file())
	}
	if !i.stored("API_TOKEN", "FAKE-token-with-note-0001") || !i.stored("DB_PASSWORD", "FAKE-pass-with-note-0002") || !i.stored("SERVICE_SECRET", "FAKE-secret-0003-quoted") {
		t.Error("a value was stored with its quotes or its comment")
	}
	i.assertClean()
}

// Programs that read .env files do not agree on every value. Such a value is
// not imported, the command says which and why, and it ends with an error.
func TestImportRefusesWhatProgramsReadDifferently(t *testing.T) {
	body := "GOOD_TOKEN=FAKE-plain-token-0001\n" +
		"HASH_TOKEN=FAKE-token#with-hash-02\n" +
		"DOLLAR_SECRET=\"FAKE-secret$with-dollar3\"\n" +
		"ESCAPED_KEY=\"FAKE-key\\twith-tab-000004\"\n" +
		"OPEN_PASSWORD=\"FAKE-pass-never-closed-5\n" +
		"AFTER_PASSWORD=FAKE-pass-after-open-0006\n" +
		"this line is no assignment\n"
	i := newImport(t, body)
	res := i.run("", "", "import", i.env, "--yes")
	if res.code == 0 {
		t.Fatal("the command reported success")
	}
	out := res.stdout + res.stderr
	for _, want := range []string{"HASH_TOKEN (line 2)", "DOLLAR_SECRET (line 3)", "ESCAPED_KEY (line 4)", "OPEN_PASSWORD (line 5)", "line 7", "4 value(s) were not imported and are still in"} {
		if !strings.Contains(out, want) {
			t.Errorf("the output does not say %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "FAKE-") {
		t.Fatalf("an original was printed:\n%s", out)
	}
	lines := strings.Split(i.file(), "\n")
	want := strings.Split(body, "\n")
	// The two values that every program reads the same way are masks. The
	// line after the open quote is one of them: the quote did not hide it.
	if !maskLine(lines[0], "GOOD_TOKEN=", "") || !maskLine(lines[5], "AFTER_PASSWORD=", "") {
		t.Errorf("the file after the import:\n%s", i.file())
	}
	for _, n := range []int{1, 2, 3, 4, 6} {
		if lines[n] != want[n] {
			t.Errorf("line %d was changed to %q", n+1, lines[n])
		}
	}
	list := i.ok("", "", "list").stdout
	for _, name := range []string{"HASH_TOKEN", "DOLLAR_SECRET", "ESCAPED_KEY", "OPEN_PASSWORD"} {
		if strings.Contains(list, name) {
			t.Errorf("%s was stored", name)
		}
	}
	// In single quotes the same characters stand for themselves everywhere.
	i.write("HASH_TOKEN='FAKE-token#with-hash-02'\nDOLLAR_SECRET='FAKE-secret$with-dollar3'\n")
	i.ok("", "", "import", i.env, "--yes")
	if !i.stored("HASH_TOKEN", "FAKE-token#with-hash-02") || !i.stored("DOLLAR_SECRET", "FAKE-secret$with-dollar3") || strings.Contains(i.file(), "FAKE-") {
		t.Errorf("the values in single quotes were not imported:\n%s", i.file())
	}
}

// A word that every example uses is no secret: stored as one, it would be
// replaced by a mask wherever it stands in any text.
func TestImportLeavesStandInsAlone(t *testing.T) {
	body := "POSTGRES_PASSWORD=postgres\nAPI_KEY=your-api-key-here\nSECRET_KEY=changeme-please\nSESSION_SECRET=${SESSION_SECRET}\nADMIN_PASSWORD=short1\n" +
		"DATABASE_URL=postgres://postgres:postgres@localhost:5432/app\nAUTH_URL=https://login.example/authorize\nTOKEN_TTL=3600seconds\n"
	i := newImport(t, body)
	res := i.ok("", "", "import", i.env, "--yes")
	if i.file() != body {
		t.Fatalf("the file was changed:\n%s", i.file())
	}
	if !strings.Contains(res.stdout, "Nothing to import") {
		t.Errorf("output: %s", res.stdout)
	}
	for _, name := range []string{"POSTGRES_PASSWORD", "API_KEY", "SECRET_KEY", "SESSION_SECRET", "ADMIN_PASSWORD", "DATABASE_URL", "AUTH_URL", "TOKEN_TTL"} {
		if !strings.Contains(res.stdout, name) {
			t.Errorf("the output does not name %s, which it left alone:\n%s", name, res.stdout)
		}
	}
	if list := i.ok("", "", "list").stdout; strings.Contains(list, "PASSWORD") || strings.Contains(list, "KEY") {
		t.Errorf("something was stored:\n%s", list)
	}
	// The owner can still store one by naming it.
	i.ok("", "", "import", i.env, "--yes", "--name", "POSTGRES_PASSWORD")
	if !i.stored("POSTGRES_PASSWORD", "postgres") {
		t.Error("a named value was not stored")
	}
	// A value too short for a mask is refused aloud when it was asked for by name.
	if res := i.run("", "", "import", i.env, "--yes", "--name", "ADMIN_PASSWORD"); res.code == 0 || !strings.Contains(res.stdout, "ADMIN_PASSWORD: NOT stored") {
		t.Errorf("a named value that is too short: exit %d, %s", res.code, res.stdout)
	}
}

// Of an address with a password the password is the secret. The address
// stays readable, with the mask where the password stood.
func TestImportAPasswordInsideAnAddress(t *testing.T) {
	i := newImport(t, "DATABASE_URL=postgres://app:FAKE%40db-pass-0001@db.example:5432/shop?sslmode=require\nREDIS_URL=\"redis://:FAKE-redis-pass-02@cache.example:6379/0\"\nBROKEN_URL=postgres://app:FAKE@db-pass-0003@db.example/shop\n")
	res := i.run("", "", "import", i.env, "--yes")
	lines := strings.Split(i.file(), "\n")
	if !maskLine(lines[0], "DATABASE_URL=postgres://app:", "@db.example:5432/shop?sslmode=require") || !maskLine(lines[1], `REDIS_URL="redis://:`, `@cache.example:6379/0"`) {
		t.Fatalf("the file after the import:\n%s", i.file())
	}
	// The database reads %40 as @, so that is the password.
	if !i.stored("DATABASE_URL_PASSWORD", "FAKE@db-pass-0001") || !i.stored("REDIS_URL_PASSWORD", "FAKE-redis-pass-02") {
		t.Error("the passwords were not stored as the server reads them")
	}
	// An @ that is not written as %40: programs cut the address at different places.
	if res.code == 0 || !strings.Contains(res.stdout, "BROKEN_URL (line 3)") || lines[2] != "BROKEN_URL=postgres://app:FAKE@db-pass-0003@db.example/shop" {
		t.Errorf("exit %d\n%s\n%s", res.code, res.stdout, i.file())
	}
	// The password is now masked wherever it stands, also written with %40.
	if out := i.ok("log: connecting with FAKE@db-pass-0001 and FAKE%40db-pass-0001\n", "", "filter").stdout; strings.Contains(out, "db-pass-0001") {
		t.Errorf("filter left the password: %s", out)
	}
	// A second run has nothing to do for the two that are masks.
	if res := i.run("", "", "import", i.env, "--yes"); strings.Contains(res.stdout, "is stored") {
		t.Errorf("second run: %s", res.stdout)
	}
}

// With --shape the mask keeps the punctuation of the password, which may
// not stand in an address as it is.
func TestImportAPasswordInsideAnAddressWithShape(t *testing.T) {
	i := newImport(t, "DATABASE_URL=postgres://app:FAKEfake%2FpassWORD%3A0123456789abcdefghij@db.example/shop\n")
	i.ok("", "", "import", i.env, "--yes", "--shape")
	after := strings.TrimSuffix(i.file(), "\n")
	const before, behind = "DATABASE_URL=postgres://app:", "@db.example/shop"
	if !strings.HasPrefix(after, before) || !strings.HasSuffix(after, behind) {
		t.Fatalf("the file after the import: %s", after)
	}
	written := after[len(before) : len(after)-len(behind)]
	if strings.ContainsAny(written, "/:@?#") || !strings.Contains(written, "%2F") || !strings.Contains(written, "%3A") || strings.Contains(written, "FAKEfake") {
		t.Fatalf("the mask in the address: %s", written)
	}
	if !i.stored("DATABASE_URL_PASSWORD", "FAKEfake/passWORD:0123456789abcdefghij") {
		t.Error("the password was not stored as the server reads it")
	}
	// An address that holds a mask is done with, also when every value is asked for.
	if res := i.run("", "", "import", i.env, "--yes", "--all"); res.code != 0 || strings.Contains(res.stdout, "DATABASE_URL") || i.file() != after+"\n" {
		t.Errorf("a second run with --all: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
}

func TestImportAgainWithAMaskInsideAnAddress(t *testing.T) {
	i := newImport(t, "DATABASE_URL=postgres://app:FAKE-db-pass-0001-long@db.example/shop\n")
	i.ok("", "", "import", i.env, "--yes")
	after := i.file()
	if !maskLine(strings.TrimSuffix(after, "\n"), "DATABASE_URL=postgres://app:", "@db.example/shop") {
		t.Fatalf("the file after the import: %s", after)
	}
	for _, args := range [][]string{{"--all"}, {"--name", "DATABASE_URL"}, {}} {
		res := i.run("", "", append([]string{"import", i.env, "--yes"}, args...)...)
		if res.code != 0 || strings.Contains(res.stdout, "stored") && !strings.Contains(res.stdout, "Nothing") || i.file() != after {
			t.Errorf("a second run with %v: exit %d\n%s%s", args, res.code, res.stdout, res.stderr)
		}
	}
}

// A name that is set twice: programs use the last value. Both are originals
// in a file, so both become masks.
func TestImportANameThatIsSetTwice(t *testing.T) {
	i := newImport(t, "API_TOKEN=FAKE-token-the-old-one-01\nOTHER_TOKEN=FAKE-token-the-same-0003\nAPI_TOKEN=FAKE-token-the-new-one-02\nTHIRD_TOKEN=FAKE-token-the-same-0003\n")
	res := i.ok("", "", "import", i.env, "--yes")
	after := i.file()
	if strings.Contains(after, "FAKE-") || len(maskRE.FindAllString(after, -1)) != 4 {
		t.Fatalf("the file after the import:\n%s", after)
	}
	if !i.stored("API_TOKEN", "FAKE-token-the-new-one-02") || !i.stored("API_TOKEN_line1", "FAKE-token-the-old-one-01") {
		t.Errorf("the two values of one name:\n%s", res.stdout)
	}
	// Two names with one value share one secret, and so one mask.
	lines := strings.Split(after, "\n")
	if strings.TrimPrefix(lines[1], "OTHER_TOKEN=") != strings.TrimPrefix(lines[3], "THIRD_TOKEN=") || !i.stored("OTHER_TOKEN", "FAKE-token-the-same-0003") {
		t.Errorf("two names with one value:\n%s", after)
	}
	if list := i.ok("", "", "list").stdout; strings.Contains(list, "THIRD_TOKEN") {
		t.Errorf("one value was stored twice:\n%s", list)
	}
	i.assertClean()
}

// A name that another project took: nothing is overwritten, the original
// stays where it is and the command says so. With --prefix both fit.
func TestImportWhenTheNameIsTaken(t *testing.T) {
	i := newImport(t, "DB_PASSWORD=FAKE-pass-of-project-one\n")
	i.ok("", "", "import", i.env, "--yes")
	i.write("DB_PASSWORD=FAKE-pass-of-project-two\nAPI_TOKEN=FAKE-token-of-project-two\n")
	res := i.run("", "", "import", i.env, "--yes")
	if res.code == 0 || !strings.Contains(res.stdout, "DB_PASSWORD: NOT stored") || !strings.Contains(res.stdout, "--prefix") || !strings.Contains(res.stderr, "1 value(s) were not imported and are still in") {
		t.Fatalf("exit %d\n%s\n%s", res.code, res.stdout, res.stderr)
	}
	lines := strings.Split(i.file(), "\n")
	if lines[0] != "DB_PASSWORD=FAKE-pass-of-project-two" || !maskLine(lines[1], "API_TOKEN=", "") {
		t.Fatalf("the file after the import:\n%s", i.file())
	}
	if !i.stored("DB_PASSWORD", "FAKE-pass-of-project-one") {
		t.Error("the first project's value was replaced")
	}
	i.ok("", "", "import", i.env, "--yes", "--prefix", "two_")
	if !i.stored("two_DB_PASSWORD", "FAKE-pass-of-project-two") || strings.Contains(i.file(), "FAKE-") {
		t.Errorf("with a prefix:\n%s", i.file())
	}
	if res := i.run("", "", "import", i.env, "--yes", "--prefix", "not a prefix"); res.code == 0 {
		t.Error("a prefix with a blank in it was accepted")
	}
}

// The command can be run again after it was stopped half way: what the
// vault has already is not stored twice, and the file still gets its masks.
func TestImportAgainAfterAnInterruption(t *testing.T) {
	i := newImport(t, "API_TOKEN=FAKE-token-stored-before-1\nDB_PASSWORD=FAKE-pass-not-yet-stored-2\n")
	// As if the first run had stored one value and was stopped before it wrote the file.
	i.ok("FAKE-token-stored-before-1", "", "add", "API_TOKEN")
	res := i.ok("", "", "import", i.env, "--yes")
	lines := strings.Split(i.file(), "\n")
	if !maskLine(lines[0], "API_TOKEN=", "") || !maskLine(lines[1], "DB_PASSWORD=", "") {
		t.Fatalf("the file after the second run:\n%s\n%s", i.file(), res.stdout)
	}
	if !strings.Contains(res.stdout, "already") || !i.stored("DB_PASSWORD", "FAKE-pass-not-yet-stored-2") {
		t.Errorf("output: %s", res.stdout)
	}
	i.assertClean()
}

// The file keeps its mode, and a link to it stays a link.
func TestImportKeepsTheFileAsItWas(t *testing.T) {
	i := newImport(t, "API_TOKEN=FAKE-token-behind-a-link\n# API_TOKEN was FAKE-token-behind-a-link until May\n")
	if err := os.Chmod(i.env, 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(filepath.Dir(i.env), "linked.env")
	if err := os.Symlink(i.env, link); err != nil {
		t.Fatal(err)
	}
	res := i.ok("", "", "import", link, "--yes")
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
	if info, err := os.Stat(i.env); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("the mode of the file is now %v", info.Mode().Perm())
	}
	// The same secret in a comment is masked as well, and the command says so.
	if after := i.file(); strings.Contains(after, "FAKE-") || len(maskRE.FindAllString(after, -1)) != 2 || !strings.Contains(res.stdout, "1 other place") {
		t.Errorf("the file after the import:\n%s\n%s", after, res.stdout)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(i.env), ".claimtag-*")); len(left) != 0 {
		t.Errorf("temporary files were left behind: %v", left)
	}
}

// A locked vault is said before anything else, not once for every value.
func TestImportWithALockedVault(t *testing.T) {
	i := newImport(t, "API_TOKEN=FAKE-token-locked-vault-1\nDB_PASSWORD=FAKE-pass-locked-vault-02\n")
	i.ok("", "", "lock")
	res := i.run("", "", "import", i.env, "--yes")
	if res.code == 0 || strings.Count(res.stdout+res.stderr, "locked") != 1 || strings.Contains(res.stdout, "API_TOKEN") {
		t.Errorf("exit %d\n%s\n%s", res.code, res.stdout, res.stderr)
	}
	if !strings.Contains(i.file(), "FAKE-token-locked-vault-1") {
		t.Error("the file was changed")
	}
}
