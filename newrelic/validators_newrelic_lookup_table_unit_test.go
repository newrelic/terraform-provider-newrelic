//go:build unit

package newrelic

import (
	"strings"
	"testing"
)

func TestLookupTableNamePattern(t *testing.T) {
	valid := []string{"a", "regions", "Mixed:Case_9", "abc", strings.Repeat("a", 255)}
	invalid := []string{"", "9a", "_a", ":a", "with-hyphen", "with.dot", "with space", "café", strings.Repeat("a", 256)}
	for _, name := range valid {
		if !lookupTableNamePattern.MatchString(name) {
			t.Errorf("%q should be a valid table name", name)
		}
	}
	for _, name := range invalid {
		if lookupTableNamePattern.MatchString(name) {
			t.Errorf("%q should not be a valid table name", name)
		}
	}
}
