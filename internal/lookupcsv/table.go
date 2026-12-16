package lookupcsv

import (
	"fmt"
	"strings"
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

// Table is a parsed lookup table. Empty cells are empty strings.
type Table struct {
	Header []string
	Rows   [][]string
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
