//go:build unit

package lookupcsv

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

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
