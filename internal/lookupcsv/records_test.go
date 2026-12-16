//go:build unit

package lookupcsv

import (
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
