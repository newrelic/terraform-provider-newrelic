// Package lookupcsv reads and writes the CSV of a lookup table the way the New Relic NRQL lookup
// tables service does.
//
// The service stores a table as typed cells but returns it as CSV text, rewriting only the
// formatting of what was uploaded (line endings, quoting, byte-order mark, trailing newline). The
// parser here follows the service, so two CSV strings can be compared by what they contain. That
// comparison keeps Terraform from reporting a difference after the service normalizes a table.
package lookupcsv

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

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
