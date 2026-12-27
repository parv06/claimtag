package hook

import "testing"

// The number of a line comes out of JSON as text: see decode. With it a line
// that is put into a settings file is read as what it is, and the call does not
// have to be refused.
func TestInsertedLine(t *testing.T) {
	for in, want := range map[string]string{
		`{"command":"insert","path":"a.json","insert_line":1,"new_str":"b"}`: "a\nb\nc\n",
		`{"command":"insert","path":"a.json","insert_line":0,"new_str":"b"}`: "b\na\nc\n",
	} {
		var args map[string]any
		if err := decode([]byte(in), &args); err != nil {
			t.Fatal(err)
		}
		if got, known := edited("a\nc\n", args, 0); got != want || !known {
			t.Errorf("%s gives %q, %v", in, got, known)
		}
	}
}
