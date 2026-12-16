//go:build unit

package newrelic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/newrelic/newrelic-client-go/v2/pkg/lookuptables"
)

func TestDescribeLookupError(t *testing.T) {
	for status, want := range map[int]string{401: "user API key", 403: "cannot access this account", 500: ""} {
		got := describeLookupError(&lookuptables.APIError{Method: "GET", Path: "/x", StatusCode: status, Message: "m"})
		if want != "" && !strings.Contains(got, want) {
			t.Errorf("status %d: %q does not mention %q", status, got, want)
		}
		if want == "" && strings.Contains(got, "\n") {
			t.Errorf("status %d: %q should carry no hint", status, got)
		}
	}
	if got := describeLookupError(fmt.Errorf("plain")); got != "plain" {
		t.Errorf("got %q", got)
	}
}

func TestParseLookupTableID(t *testing.T) {
	data := &frameworkProviderData{AccountID: 77}
	tests := []struct {
		id          string
		data        *frameworkProviderData
		wantAccount int
		wantName    string
		wantOK      bool
	}{
		{"123:regions", data, 123, "regions", true},
		{"123:with:colons_9", data, 123, "with:colons_9", true},
		{"regions", data, 77, "regions", true},
		{"Regions:with:colon", data, 77, "Regions:with:colon", true},
		{"regions", nil, 0, "", false},
		{"regions", &frameworkProviderData{}, 0, "", false},
		{"123:", data, 0, "", false},
		{":regions", data, 0, "", false},
		{"0:regions", data, 0, "", false},
		{"-5:regions", data, 0, "", false},
		{"9starts_with_digit", data, 0, "", false},
		{"", data, 0, "", false},
	}
	for _, tt := range tests {
		account, name, ok := parseLookupTableID(tt.id, tt.data)
		if account != tt.wantAccount || name != tt.wantName || ok != tt.wantOK {
			t.Errorf("parseLookupTableID(%q) = %d, %q, %v; want %d, %q, %v", tt.id, account, name, ok, tt.wantAccount, tt.wantName, tt.wantOK)
		}
	}
}
