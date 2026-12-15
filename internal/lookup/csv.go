// Package lookup implements what the newrelic_lookup_table resource needs from the New Relic
// NRQL lookup tables service: a REST client and a CSV codec.
//
// The service stores a table as typed cells but returns it as CSV text, rewriting only the
// formatting of what was uploaded (line endings, quoting, byte-order mark, trailing newline). The
// codec in this file parses CSV the way the service does, so two CSV strings can be compared by
// what they contain. That comparison keeps Terraform from reporting a difference after the
// service normalizes a table.
package lookup

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits enforced by the lookup tables service.
const (
	// MinColumns is the smallest number of columns a table can have.
	MinColumns = 2
	// MaxRows is the largest number of data rows (the header row is not counted).
	MaxRows = 20000
	// MaxBytes is the largest size of a table, measured on its canonical CSV form.
	MaxBytes = 4000000
	// MaxValueBytes is the largest size of a single cell, in bytes of UTF-8.
	MaxValueBytes = 255
	// MaxHeaderLength is the longest column name, in UTF-16 code units.
	MaxHeaderLength = 255
	// MaxDescriptionLength is the longest table description, in UTF-16 code units.
	MaxDescriptionLength = 255
)

// UTF16Len returns the length of s in UTF-16 code units, which is how the service measures column
// names and descriptions: a character outside the Basic Multilingual Plane, such as an emoji,
// counts as two.
func UTF16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

const byteOrderMark = "\ufeff"

// CSVError describes malformed CSV. Line is 1-based and counts every line break, including
// the ones inside quoted values.
type CSVError struct {
	Line int
	Msg  string
}

func (e *CSVError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return e.Msg
}

// Table is a parsed lookup table. Empty cells are empty strings.
type Table struct {
	Header []string
	Rows   [][]string
}

// Records splits csv into records of fields without applying any of the table limits.
//
// It accepts what the lookup tables service accepts:
//   - a leading byte-order mark is dropped;
//   - records end with LF, CRLF or a lone CR, and the last record needs no line ending;
//   - a field that starts with a double quote is quoted: it runs to the next unpaired quote, a
//     doubled quote stands for one quote, and line breaks inside are kept exactly as written;
//   - spaces and tabs between the closing quote and the next comma or line end are ignored;
//   - a double quote anywhere else in a field is an ordinary character;
//   - a blank line is a record with a single empty field.
//
// A NUL character and invalid UTF-8 are rejected.
func Records(csv string) ([][]string, error) {
	if !utf8.ValidString(csv) {
		return nil, &CSVError{Msg: "the CSV is not valid UTF-8"}
	}
	// The service mishandles a NUL: depending on where it appears, the table is rejected as empty
	// or the quoting that follows is read wrongly. No real table needs one.
	if strings.ContainsRune(csv, 0) {
		return nil, &CSVError{Msg: "the CSV contains a NUL character (U+0000), which the lookup tables service cannot store reliably"}
	}
	s := strings.TrimPrefix(csv, byteOrderMark)

	var records [][]string
	line := 1
	i, n := 0, len(s)
	for i < n {
		var record []string
		for {
			var field string
			var err error
			field, i, line, err = readField(s, i, line)
			if err != nil {
				return nil, err
			}
			record = append(record, field)
			if i >= n {
				break
			}
			if s[i] == ',' {
				i++
				continue
			}
			// A record terminator: LF, CRLF or CR.
			if s[i] == '\r' && i+1 < n && s[i+1] == '\n' {
				i++
			}
			i++
			line++
			break
		}
		records = append(records, record)
	}
	return records, nil
}

// readField reads one field starting at s[i] and returns it with the index just past it
// (pointing at a comma, a line break or the end of s) and the updated line number.
func readField(s string, i, line int) (field string, next, nextLine int, err error) {
	n := len(s)
	if i >= n || s[i] != '"' {
		start := i
		for i < n && s[i] != ',' && s[i] != '\n' && s[i] != '\r' {
			i++
		}
		return s[start:i], i, line, nil
	}

	openedAt := line
	var b strings.Builder
	i++ // the opening quote
	for {
		if i >= n {
			return "", i, line, &CSVError{Line: openedAt, Msg: "a quoted value is missing its closing quote"}
		}
		c := s[i]
		if c == '"' {
			if i+1 < n && s[i+1] == '"' {
				b.WriteByte('"')
				i += 2
				continue
			}
			i++ // the closing quote
			break
		}
		if c == '\n' {
			line++
		}
		b.WriteByte(c)
		i++
	}
	// The service ignores spaces and tabs between the closing quote and what follows it.
	for i < n && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i < n && s[i] != ',' && s[i] != '\n' && s[i] != '\r' {
		return "", i, line, &CSVError{Line: line, Msg: fmt.Sprintf("unexpected %q after the closing quote of a quoted value; a comma or the end of the line must follow", s[i])}
	}
	return b.String(), i, line, nil
}

// Parse parses csv and checks it against the limits of the lookup tables service.
func Parse(csv string) (*Table, error) {
	records, err := Records(csv)
	if err != nil {
		return nil, err
	}
	return newTable(records)
}

func newTable(records [][]string) (*Table, error) {
	if len(records) == 0 {
		return nil, &CSVError{Msg: "the CSV is empty; it needs a header row and at least one data row"}
	}
	header := records[0]
	if len(header) < MinColumns {
		return nil, &CSVError{Line: 1, Msg: fmt.Sprintf("a lookup table needs at least %d columns, the header row has %d", MinColumns, len(header))}
	}
	for i, name := range header {
		if strings.TrimSpace(name) == "" {
			return nil, &CSVError{Line: 1, Msg: fmt.Sprintf("column %d has a blank name", i+1)}
		}
		if n := UTF16Len(name); n > MaxHeaderLength {
			return nil, &CSVError{Line: 1, Msg: fmt.Sprintf("the name of column %d is %d characters long; the limit is %d", i+1, n, MaxHeaderLength)}
		}
	}
	if strings.HasPrefix(header[0], byteOrderMark) {
		// The service keeps such a name but writes it back unquoted, which makes the file start with a
		// byte-order mark again, and that mark is dropped when the file is read.
		return nil, &CSVError{Line: 1, Msg: "the first column name starts with a byte-order mark (U+FEFF), which the lookup tables service cannot return unambiguously; remove it"}
	}
	rows := records[1:]
	if len(rows) == 0 {
		return nil, &CSVError{Msg: "the CSV has a header row but no data rows"}
	}
	if len(rows) > MaxRows {
		return nil, &CSVError{Msg: fmt.Sprintf("the CSV has %d data rows; the limit is %d", len(rows), MaxRows)}
	}
	for r, row := range rows {
		// Record numbers are shown 1-based and include the header, so the first data row is "row 2".
		if len(row) != len(header) {
			return nil, &CSVError{Msg: fmt.Sprintf("row %d has %d columns but the header has %d; every row needs the same number of columns (a blank line counts as a row with one column)", r+2, len(row), len(header))}
		}
		for c, value := range row {
			if len(value) > MaxValueBytes {
				return nil, &CSVError{Msg: fmt.Sprintf("row %d, column %d is %d bytes long; the limit for a single value is %d", r+2, c+1, len(value), MaxValueBytes)}
			}
		}
	}
	t := &Table{Header: header, Rows: rows}
	if size := len(t.CSV()); size > MaxBytes {
		return nil, &CSVError{Msg: fmt.Sprintf("the table is %d bytes; the limit is %d", size, MaxBytes)}
	}
	return t, nil
}

// CSV renders the table in canonical form: LF line endings, a value quoted only when it
// contains a comma, a double quote or a line break, and a line ending after the last row.
//
// Parsing the result gives back the same table, and it is the form uploaded to the service.
func (t *Table) CSV() string {
	var b strings.Builder
	writeRecord(&b, t.Header)
	for _, row := range t.Rows {
		writeRecord(&b, row)
	}
	return b.String()
}

func writeRecord(b *strings.Builder, record []string) {
	for i, field := range record {
		if i > 0 {
			b.WriteByte(',')
		}
		if strings.ContainsAny(field, ",\"\r\n") {
			b.WriteByte('"')
			b.WriteString(strings.ReplaceAll(field, `"`, `""`))
			b.WriteByte('"')
		} else {
			b.WriteString(field)
		}
	}
	b.WriteByte('\n')
}

// Equivalent reports whether a and b hold the same table, ignoring how they are written
// (line endings, quoting, byte-order mark, trailing newline). Strings that are not
// well-formed CSV are equivalent only when identical.
func Equivalent(a, b string) bool {
	if a == b {
		return true
	}
	ra, errA := Records(a)
	rb, errB := Records(b)
	if errA != nil || errB != nil {
		return false
	}
	if len(ra) != len(rb) {
		return false
	}
	for i := range ra {
		if len(ra[i]) != len(rb[i]) {
			return false
		}
		for j := range ra[i] {
			if ra[i][j] != rb[i][j] {
				return false
			}
		}
	}
	return true
}
