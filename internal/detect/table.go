package detect

import (
	"bytes"
	"regexp"
)

// column is a name that may stand at the top of a column.
type column struct {
	from, to int
	c        class
	doubt    bool
}

// table looks at the columns whose name says secret: the file a password
// manager or a browser exports, a table in a note.
//
//	name,url,username,password          | user | password |
//	Shop,https://...,anna,...           | anna | ...      |
func (s *search) table() {
	if s.kind == kindCode || s.kind == kindLock {
		return
	}
	end := 0
	for i := 0; i < len(s.columns); {
		// All the names on one line, which may be the first of a table.
		begin, n := s.lineStart(s.columns[i].from), i+1
		stop := begin + bytes.IndexByte(s.text[begin:], '\n')
		for n < len(s.columns) && s.columns[n].from < stop {
			n++
		}
		if begin >= end && stop > begin && stop-begin <= maxValue {
			end = s.rows(begin, stop, s.columns[i:n])
		}
		i = n
	}
}

// rows reads the table whose first line is at begin..stop, and returns where
// it ends.
func (s *search) rows(begin, stop int, columns []column) int {
	t := s.text
	// The columns are parted by the sign that leaves the name, and at most
	// two words before it, alone in a cell.
	var head []span
	nth := make([]int, len(columns))
	sign, any := byte(0), false
	for _, c := range []byte("|\t;,") {
		if bytes.IndexByte(t[begin:stop], c) < 0 || c != '|' && s.kind != kindUnknown && !s.exported {
			continue
		}
		if head = cells(t, begin, stop, c); !s.heading(head, c) {
			continue
		}
		for k, col := range columns {
			nth[k] = -1
			for i, h := range head {
				if h.from <= col.from && h.to == col.to && bytes.Count(t[h.from:col.from], []byte(" ")) <= 2 {
					nth[k], sign, any = i, c, true
				}
			}
		}
		if any {
			break
		}
	}
	if !any {
		return stop
	}
	start := stop + 1
	for start < len(t) && len(s.out) < maxFinds {
		end := len(t)
		if i := bytes.IndexByte(t[start:], '\n'); i >= 0 {
			end = start + i
		}
		row := cells(t, start, end, sign)
		if len(row) < 2 || sign != '|' && len(row) != len(head) {
			break // the table is over
		}
		for k, col := range columns {
			if nth[k] >= 0 && nth[k] < len(row) {
				s.cell(row[nth[k]], col)
			}
		}
		start = end + 1
	}
	return start
}

func (s *search) cell(v span, col column) {
	if bytes.Contains(s.text[v.from:v.to], []byte("](")) {
		return // a link in a document
	}
	sure := judge(string(s.text[v.from:v.to]), col.c, true)
	if sure == Possible && v.to-v.from >= 8 && col.c == password {
		sure = Likely // what else would stand in such a column
	}
	if col.doubt && sure > Possible {
		sure = Possible
	}
	if sure > 0 {
		s.add("table-column", "a value in a column that says secret", string(s.text[col.from:col.to]), sure, v.from, v.to)
	}
}

// columnName is what stands at the top of a column: a few words.
var columnName = regexp.MustCompile(`^[*_]{0,2}[\p{L}\p{N}][\p{L}\p{N}\p{M} _./()#?&'-]{0,60}[*_:]{0,2}$`)

// heading says whether a line cut at sign is the first line of a table: two
// names or more, and nothing else.
func (s *search) heading(head []span, sign byte) bool {
	names := 0
	for i, h := range head {
		switch {
		case h.from == h.to:
			// | a | b | has an empty cell at either end. In other tables
			// a line that begins with the sign is only indented.
			if i == 0 && sign != '|' {
				return false
			}
		case !columnName.Match(s.text[h.from:h.to]):
			return false
		default:
			names++
		}
	}
	return names >= 2
}

// cells splits a line at sign. A cell in quotation marks may hold it.
func cells(t []byte, from, to int, sign byte) []span {
	var out []span
	add := func(a, b int) {
		for a < b && (t[a] == ' ' || t[a] == '\r') {
			a++
		}
		for b > a && (t[b-1] == ' ' || t[b-1] == '\r') {
			b--
		}
		if b-a >= 2 && isQuote(t[a]) && t[a] != '\'' && t[b-1] == t[a] {
			a, b = a+1, b-1
		}
		out = append(out, span{a, b, true})
	}
	start, quoted := from, false
	for i := from; i < to && len(out) < 200; i++ {
		switch {
		case t[i] == '"':
			quoted = !quoted
		case t[i] == sign && !quoted:
			add(start, i)
			start = i + 1
		}
	}
	add(start, to)
	return out
}
