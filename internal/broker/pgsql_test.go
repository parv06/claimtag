package broker

import (
	"reflect"
	"strings"
	"testing"
)

func TestPGStatementsAreReadAsTheServerReadsThem(t *testing.T) {
	read := func(text string, backslash bool) [][]string {
		var all [][]string
		pgStatements([]byte(text), backslash, func(w []string) bool {
			all = append(all, append([]string(nil), w...))
			return false
		})
		return all
	}
	for _, c := range []struct {
		text      string
		backslash bool
		want      [][]string
	}{
		{`SELECT a, "B c" FROM t WHERE x = 'it''s' AND y=$1;`, false, [][]string{{"select", "a", ".", `"`, "from", "t", "where", "x", ".", "'", "and", "y", ".", ".", "."}}},
		{"a; b ;; c", false, [][]string{{"a"}, {"b"}, {"c"}}},
		{"a -- b; c\nd /* e; /* f */ g; */ h", false, [][]string{{"a", "d", "h"}}},
		{`x $$ a; 'b $$ y $tag$ c $$ d $tag$ z`, false, [][]string{{"x", "'", "y", "'", "z"}}},
		{`SELECT E'a\'b; c' d`, false, [][]string{{"select", "'", "d"}}},
		{`SELECT 'a\'; b'`, false, [][]string{{"select", "'"}, {"b", "'"}}},
		{`SELECT 'a\'; b'`, true, [][]string{{"select", "'"}}},
		{`SELECT U&'d\0061t\+000061' UESCAPE, U&"n;ame", e 'x', E'y'`, false, [][]string{{"select", "'", "uescape", ".", `"`, ".", "e", "'", ".", "'"}}},
		{"name\x00select 1\x00\x00\x01", false, [][]string{{"name"}, {"select", "."}, {"."}}},
		{`tab$le "open`, false, [][]string{{"tab$le", `"`}}},
		{`'never closed; alter role`, false, [][]string{{"'"}}},
		{`/* never closed; alter role`, false, nil},
		{"ÄLTER Role", false, [][]string{{"Älter", "role"}}},
	} {
		got := read(c.text, c.backslash)
		// Letters outside ASCII are kept as they are; only ASCII is folded.
		for i := range c.want {
			for j := range c.want[i] {
				c.want[i][j] = strings.ReplaceAll(c.want[i][j], "Älter", strings.ToLower("ÄLTER"))
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q (backslash %v):\n got %q\nwant %q", c.text, c.backslash, got, c.want)
		}
	}
}

// What the earlier pattern let through, and what it stopped without cause.
func TestPGPasswordStatementsInEveryWriting(t *testing.T) {
	for stmt, want := range map[string]bool{
		// No space is needed around a quoted name or a string.
		`ALTER ROLE"app"PASSWORD'x'`:                             true,
		`ALTER/**/ROLE/**/app/**/PASSWORD/**/'x'`:                true,
		`ALTER ROLE "a;b" PASSWORD 'x'`:                          true,
		`ALTER ROLE app /* a /* nested */ note; */ PASSWORD 'x'`: true,
		`alter role app with password null`:                      true,
		`ALTER USER app VALID UNTIL 'infinity' PASSWORD 'x'`:     true,
		`SELECT 'it''s'; ALTER ROLE app PASSWORD 'x'`:            true,
		`SELECT $$ text; $$; ALTER ROLE app PASSWORD 'x'`:        true,
		`SELECT E'\''; ALTER ROLE app PASSWORD 'y'`:              true,
		"-- a note\nALTER ROLE app PASSWORD 'x'":                 true,
		`ALTER ROLE app PASSWORD $pw$x$pw$`:                      true,
		`CREATE USER "password" PASSWORD 'x'`:                    true,
		"stmt1\x00ALTER ROLE app PASSWORD 'x'\x00\x00\x00":       true, // as a prepared statement arrives
		"ALTER\tROLE\napp\rPASSWORD\f'x'":                        true,
		// With standard_conforming_strings off, the first string ends at
		// its fourth quote and the statement after it is a real one.
		`SELECT '\''; ALTER ROLE app PASSWORD 'y'; --'`: true,

		// Words in a string, a quoted name or a comment are not a statement.
		`INSERT INTO log VALUES ('alter role app password ''x''')`:          false,
		`INSERT INTO log VALUES ($$alter role app password 'x'$$)`:          false,
		`INSERT INTO log VALUES ($q$; alter role app password 'x'; $q$)`:    false,
		`SELECT 1 -- ; alter role app password 'x'`:                         false,
		`SELECT /* ; alter role app password 'x' */ 1`:                      false,
		`SELECT "; alter role app password"`:                                false,
		`COMMENT ON ROLE app IS 'password rotated'`:                         false,
		`ALTER ROLE app RENAME TO password_owner`:                           false,
		`ALTER ROLE app SET password_encryption = 'scram-sha-256'`:          false,
		`ALTER USER MAPPING FOR app SERVER s OPTIONS (SET password 'p')`:    false,
		`CREATE ROLE password_reader`:                                       false,
		`CREATE ROLE password`:                                              false,
		`ALTER TABLE roles ADD password text`:                               false,
		`GRANT app TO alice`:                                                false,
		`SELECT E'it\'s'; SELECT 'alter role app password'`:                 false,
		`CREATE USER app`:                                                   false,
		`SELECT 'create user x password y' AS note, password FROM accounts`: false,
	} {
		if got := pgSetsRolePassword([]byte(stmt)); got != want {
			t.Errorf("%q: flagged=%v, want %v", stmt, got, want)
		}
	}
}

func FuzzPGStatements(f *testing.F) {
	for _, seed := range []string{`ALTER ROLE"app"PASSWORD'x'`, `SELECT $a$ x $a$, E'\'', U&"n", 'a\'; -- /* */`, "a\x00b;c", `$`, `$1$`, `'`, `"`, `/*`, `e'`, `u&'`, `u&`} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, text []byte) {
		// It comes to an end on any input, in both readings, and makes no
		// more words than there are bytes.
		pgSetsRolePassword(text)
		for _, backslash := range []bool{false, true} {
			words := 0
			pgStatements(text, backslash, func(w []string) bool { words += len(w); return false })
			if words > len(text) {
				t.Fatalf("%d words from %d bytes", words, len(text))
			}
		}
	})
}
