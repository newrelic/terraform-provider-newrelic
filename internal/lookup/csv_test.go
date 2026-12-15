//go:build unit

package lookup

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestRecords(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want [][]string
	}{
		{"empty input has no records", "", nil},
		{"simple", "a,b\n1,2\n", [][]string{{"a", "b"}, {"1", "2"}}},
		{"no trailing line ending", "a,b\n1,2", [][]string{{"a", "b"}, {"1", "2"}}},
		{"CRLF line endings", "a,b\r\n1,2\r\n", [][]string{{"a", "b"}, {"1", "2"}}},
		{"lone CR is a line ending", "a,b\r1,2\r3,4\r", [][]string{{"a", "b"}, {"1", "2"}, {"3", "4"}}},
		{"byte-order mark is dropped", "\ufeffa,b\n1,2\n", [][]string{{"a", "b"}, {"1", "2"}}},
		{"a blank line is a one-field record", "a,b\n\n1,2\n", [][]string{{"a", "b"}, {""}, {"1", "2"}}},
		{"a doubled line ending ends with a blank record", "a,b\n1,2\n\n", [][]string{{"a", "b"}, {"1", "2"}, {""}}},
		{"whitespace is kept", " a , b \n  x  ,  y  \n", [][]string{{" a ", " b "}, {"  x  ", "  y  "}}},
		{"empty fields", "a,b\n,\n1,\n", [][]string{{"a", "b"}, {"", ""}, {"1", ""}}},
		{"trailing comma at end of input", "a,b\n1,", [][]string{{"a", "b"}, {"1", ""}}},
		{"quoted empty equals empty", "a,b\n\"\",x\n", [][]string{{"a", "b"}, {"", "x"}}},
		{"quoted comma", "a,b\n\"x,y\",z\n", [][]string{{"a", "b"}, {"x,y", "z"}}},
		{"doubled quote", "a,b\n\"say \"\"hi\"\"\",z\n", [][]string{{"a", "b"}, {`say "hi"`, "z"}}},
		{"LF kept inside quotes", "a,b\n\"l1\nl2\",z\n", [][]string{{"a", "b"}, {"l1\nl2", "z"}}},
		{"CRLF kept inside quotes", "a,b\n\"l1\r\nl2\",z\n", [][]string{{"a", "b"}, {"l1\r\nl2", "z"}}},
		{"lone CR kept inside quotes", "a,b\n\"l1\rl2\",z\n", [][]string{{"a", "b"}, {"l1\rl2", "z"}}},
		{"spaces after a closing quote are ignored", "a,b\n\"x\"  ,2\n", [][]string{{"a", "b"}, {"x", "2"}}},
		{"tabs after a closing quote are ignored", "\"a\"\t,b\n1,\"2\" \t\n", [][]string{{"a", "b"}, {"1", "2"}}},
		{"quote inside an unquoted field is literal", "a,b\nab\"cd\"e,2\n", [][]string{{"a", "b"}, {`ab"cd"e`, "2"}}},
		{"space before a quote makes it literal", "a,b\n \"x\",2\n", [][]string{{"a", "b"}, {` "x"`, "2"}}},
		{"null-like words are text", "a,b\nnull,NULL\nNaN,Infinity\n", [][]string{{"a", "b"}, {"null", "NULL"}, {"NaN", "Infinity"}}},
		{"tab and control characters kept", "a,b\nx\ty,z\x01w\n", [][]string{{"a", "b"}, {"x\ty", "z\x01w"}}},
		{"unicode kept as written", "a,b\ncafé,café\n", [][]string{{"a", "b"}, {"café", "café"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Records(tt.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Records(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRecordsErrors(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantLine int
		wantMsg  string
	}{
		{"junk after the closing quote", "a,b\n\"ab\"c,2\n", 2, "after the closing quote"},
		{"text after spaces that follow the closing quote", "a,b\n\"ab\" c,2\n", 2, "after the closing quote"},
		{"a no-break space is not ignorable", "a,b\n\"ab\"\u00a0,2\n", 2, "after the closing quote"},
		{"unterminated quote", "a,b\n\"abc,2\n", 2, "missing its closing quote"},
		{"unterminated quote reports where it opened", "a,b\n1,\"abc\ndef\nghi", 2, "missing its closing quote"},
		{"invalid UTF-8", "a,b\n\xff,2\n", 0, "UTF-8"},
		{"NUL at the start", "\x00a,b\n1,2\n", 0, "NUL"},
		{"NUL inside a quoted value", "a,b\n\"x\x00y\",2\n", 0, "NUL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Records(tt.in)
			if err == nil {
				t.Fatal("expected an error")
			}
			ce, ok := err.(*CSVError)
			if !ok {
				t.Fatalf("expected *CSVError, got %T", err)
			}
			if ce.Line != tt.wantLine || !strings.Contains(ce.Msg, tt.wantMsg) {
				t.Fatalf("got line %d %q, want line %d containing %q", ce.Line, ce.Msg, tt.wantLine, tt.wantMsg)
			}
		})
	}
}

func TestParseAcceptsLimits(t *testing.T) {
	var rows strings.Builder
	rows.WriteString("a,b\n")
	for i := 0; i < MaxRows; i++ {
		rows.WriteString("1,x\n")
	}
	if _, err := Parse(rows.String()); err != nil {
		t.Fatalf("%d rows should be accepted: %v", MaxRows, err)
	}
	if _, err := Parse("a,b\n" + strings.Repeat("x", MaxValueBytes) + ",y\n"); err != nil {
		t.Fatalf("a %d byte value should be accepted: %v", MaxValueBytes, err)
	}
	if _, err := Parse(strings.Repeat("h", MaxHeaderLength) + ",b\n1,2\n"); err != nil {
		t.Fatalf("a %d character column name should be accepted: %v", MaxHeaderLength, err)
	}
	// Column names are measured in UTF-16 code units, values in bytes of UTF-8.
	if _, err := Parse(strings.Repeat("\u00e9", MaxHeaderLength) + ",b\n1,2\n"); err != nil {
		t.Fatalf("%d two-byte characters make a valid column name: %v", MaxHeaderLength, err)
	}
	if _, err := Parse(strings.Repeat("\U0001F600", 127) + ",b\n1,2\n"); err != nil {
		t.Fatalf("127 emoji are 254 code units and make a valid column name: %v", err)
	}
}

func TestParseRejects(t *testing.T) {
	var tooManyRows strings.Builder
	tooManyRows.WriteString("a,b\n")
	for i := 0; i <= MaxRows; i++ {
		tooManyRows.WriteString("1,x\n")
	}

	// A table whose canonical form is one byte over the size limit: 4,000 rows of 1,000 bytes
	// leave 4 bytes of room, so a 5 byte header is enough to cross it.
	var tooBig strings.Builder
	tooBig.WriteString("aaaa,b\n")
	cell := strings.Repeat("x", 250)
	for tooBig.Len() <= MaxBytes {
		tooBig.WriteString(cell + "," + cell + "\n")
	}

	tests := []struct {
		name    string
		in      string
		wantMsg string
	}{
		{"empty", "", "empty"},
		{"only a line ending", "\n", "at least 2 columns"},
		{"one column", "a\n1\n2\n", "at least 2 columns"},
		{"semicolon separated is one column", "a;b\n1;2\n", "at least 2 columns"},
		{"header only", "a,b\n", "no data rows"},
		{"blank header name", "a,\n1,2\n", "blank name"},
		{"whitespace-only header name", "a, \n1,2\n", "blank name"},
		{"trailing comma makes a blank header", "a,b,\n1,2,3\n", "blank name"},
		{"header too long", strings.Repeat("h", MaxHeaderLength+1) + ",b\n1,2\n", "the name of column 1 is 256 characters"},
		{"header of emoji counts two units each", strings.Repeat("\U0001F600", 128) + ",b\n1,2\n", "the name of column 1 is 256 characters"},
		{"short row", "a,b,c\n1,2\n", "row 2 has 2 columns"},
		{"long row", "a,b\n1,2,3\n", "row 2 has 3 columns"},
		{"blank line in the middle", "a,b\n1,2\n\n3,4\n", "row 3 has 1 columns"},
		{"blank line at the end", "a,b\n1,2\n\n", "row 3 has 1 columns"},
		{"whitespace-only line", "a,b\n1,2\n   \n", "row 3 has 1 columns"},
		{"value too long", "a,b\n" + strings.Repeat("x", MaxValueBytes+1) + ",y\n", "row 2, column 1"},
		{"multibyte value counted in bytes", "a,b\n" + strings.Repeat("é", 128) + ",y\n", "256 bytes"},
		{"too many rows", tooManyRows.String(), "20001 data rows"},
		{"too big", tooBig.String(), "bytes; the limit is 4000000"},
		{"second byte-order mark", "\ufeff\ufeffa,b\n1,2\n", "byte-order mark"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.in)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Fatalf("error %q does not contain %q", err, tt.wantMsg)
			}
		})
	}
}

func TestParseKeepsValuesExactly(t *testing.T) {
	// Values the service must hand back unchanged: leading zeros, floats, exponents, boolean
	// spellings and padding all stay text as far as the CSV is concerned.
	in := "id,label,flag,score,note\r\n007,\"a,b\",TRUE,1.0,\r\n008,\" padded \",false,2e3,\"say \"\"hi\"\"\"\r\n9,café,True,-5,x"
	table, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"007", "a,b", "TRUE", "1.0", ""},
		{"008", " padded ", "false", "2e3", `say "hi"`},
		{"9", "café", "True", "-5", "x"},
	}
	if !reflect.DeepEqual(table.Rows, want) {
		t.Fatalf("rows\n got  %q\n want %q", table.Rows, want)
	}
}

func TestCanonicalCSV(t *testing.T) {
	table := &Table{
		Header: []string{"id", "label"},
		Rows: [][]string{
			{"1", "plain"},
			{"2", "a,b"},
			{"3", `say "hi"`},
			{"4", "two\nlines"},
			{"5", "crlf\r\ninside"},
			{"6", " padded "},
			{"7", ""},
		},
	}
	want := "id,label\n1,plain\n2,\"a,b\"\n3,\"say \"\"hi\"\"\"\n4,\"two\nlines\"\n5,\"crlf\r\ninside\"\n6, padded \n7,\n"
	if got := table.CSV(); got != want {
		t.Fatalf("CSV()\n got  %q\n want %q", got, want)
	}
}

func TestEquivalent(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{"identical", "a,b\n1,2\n", "a,b\n1,2\n", true},
		{"CRLF versus LF", "a,b\r\n1,2\r\n", "a,b\n1,2\n", true},
		{"missing trailing newline", "a,b\n1,2", "a,b\n1,2\n", true},
		{"unneeded quotes", "\"a\",\"b\"\n\"1\",\"2\"\n", "a,b\n1,2\n", true},
		{"byte-order mark", "\ufeffa,b\n1,2\n", "a,b\n1,2\n", true},
		{"quoted empty versus empty", "a,b\n\"\",x\n", "a,b\n,x\n", true},
		{"quoted padding versus plain padding", "a,b\n\" x \",y\n", "a,b\n x ,y\n", true},
		{"same table, both with embedded line breaks", "a,b\n\"l1\r\nl2\",z\n", "a,b\r\n\"l1\r\nl2\",z\r\n", true},

		{"different value", "a,b\n1,2\n", "a,b\n1,3\n", false},
		{"case differs", "a,b\nX,2\n", "a,b\nx,2\n", false},
		{"padding differs", "a,b\n1,2\n", "a,b\n1, 2\n", false},
		{"header differs", "a,b\n1,2\n", "a,c\n1,2\n", false},
		{"extra row", "a,b\n1,2\n", "a,b\n1,2\n3,4\n", false},
		{"row order differs", "a,b\n1,2\n3,4\n", "a,b\n3,4\n1,2\n", false},
		{"column order differs", "a,b\n1,2\n", "b,a\n2,1\n", false},
		{"CRLF versus LF inside a quoted value matters", "a,b\n\"l1\r\nl2\",z\n", "a,b\n\"l1\nl2\",z\n", false},
		{"lone CR versus LF inside a quoted value matters", "a,b\n\"l1\rl2\",z\n", "a,b\n\"l1\nl2\",z\n", false},
		{"blank line is a record", "a,b\n1,2\n\n", "a,b\n1,2\n", false},
		{"two invalid strings only match when identical", "a,b\n\"x,2\n", "a,b\n\"x,3\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Equivalent(tt.a, tt.b); got != tt.want {
				t.Fatalf("Equivalent(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
			if got := Equivalent(tt.b, tt.a); got != tt.want {
				t.Fatalf("Equivalent is not symmetric for %q and %q", tt.a, tt.b)
			}
		})
	}
	if !Equivalent("a,b\n\"x,2\n", "a,b\n\"x,2\n") {
		t.Fatal("an invalid string should still equal itself")
	}
}

// hostileAlphabet is made of the characters that make CSV hard: separators, quotes, every
// kind of line break, padding, a byte-order mark, a combining accent and a multibyte letter.
var hostileAlphabet = []string{",", "\"", "\n", "\r", "\r\n", " ", "a", "B", "0", "1.0", "\ufeff", "é", "é", "\t", "null", "'"}

func randomValue(r *rand.Rand) string {
	n := r.Intn(6)
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(hostileAlphabet[r.Intn(len(hostileAlphabet))])
	}
	return b.String()
}

// TestCanonicalRoundTrip checks, for a few thousand random tables, the two properties the
// resource relies on to avoid drift: the canonical CSV parses back to the same table, and it is
// equivalent to the same table written with CRLF line endings, a byte-order mark and quotes
// around every value.
func TestCanonicalRoundTrip(t *testing.T) {
	r := rand.New(rand.NewSource(20261216))
	for iter := 0; iter < 3000; iter++ {
		cols := MinColumns + r.Intn(4)
		table := &Table{Header: make([]string, cols)}
		for c := range table.Header {
			// Header names must not be blank and must not start with a byte-order mark.
			table.Header[c] = "h" + randomValue(r)
		}
		for row := 1 + r.Intn(5); row > 0; row-- {
			record := make([]string, cols)
			for c := range record {
				record[c] = randomValue(r)
			}
			table.Rows = append(table.Rows, record)
		}

		canonical := table.CSV()
		parsed, err := Parse(canonical)
		if err != nil {
			t.Fatalf("iteration %d: canonical CSV does not parse: %v\n%q", iter, err, canonical)
		}
		if !reflect.DeepEqual(parsed.Header, table.Header) || !reflect.DeepEqual(parsed.Rows, table.Rows) {
			t.Fatalf("iteration %d: round trip changed the table\n csv  %q\n got  %q %q\n want %q %q", iter, canonical, parsed.Header, parsed.Rows, table.Header, table.Rows)
		}
		if again := parsed.CSV(); again != canonical {
			t.Fatalf("iteration %d: canonical form is not a fixed point\n first  %q\n second %q", iter, canonical, again)
		}

		var noisy strings.Builder
		noisy.WriteString(byteOrderMark)
		for _, record := range append([][]string{table.Header}, table.Rows...) {
			for c, field := range record {
				if c > 0 {
					noisy.WriteByte(',')
				}
				noisy.WriteString(`"` + strings.ReplaceAll(field, `"`, `""`) + `"`)
			}
			noisy.WriteString("\r\n")
		}
		if !Equivalent(canonical, noisy.String()) {
			t.Fatalf("iteration %d: differently written copies of one table are not equivalent\n canonical %q\n noisy     %q", iter, canonical, noisy.String())
		}
	}
}

// FuzzCanonical: whatever Parse accepts must survive Canonical -> Parse unchanged.
func FuzzCanonical(f *testing.F) {
	for _, seed := range []string{
		"a,b\n1,2\n",
		"a,b\r\n\"x,y\",\"say \"\"hi\"\"\"\r\n",
		"\ufeffa,b\n\"l1\r\nl2\",z",
		"a,b\nab\"cd,2\r3,4",
		"a,b\n \"x\", y \n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		table, err := Parse(in)
		if err != nil {
			return
		}
		canonical := table.CSV()
		again, err := Parse(canonical)
		if err != nil {
			t.Fatalf("canonical form of %q does not parse: %v", in, err)
		}
		if !reflect.DeepEqual(table, again) {
			t.Fatalf("canonical form of %q changed the table\n got  %q\n want %q", in, again, table)
		}
		if !Equivalent(in, canonical) {
			t.Fatalf("%q is not equivalent to its own canonical form %q", in, canonical)
		}
	})
}

func TestUTF16Len(t *testing.T) {
	for in, want := range map[string]int{"": 0, "abc": 3, "\u00e9": 1, "\u65e5\u672c": 2, "\U0001F600": 2, "a\U0001F600b": 4} {
		if got := UTF16Len(in); got != want {
			t.Errorf("UTF16Len(%q) = %d, want %d", in, got, want)
		}
	}
}
