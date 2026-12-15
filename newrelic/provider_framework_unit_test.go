//go:build unit

package newrelic

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
)

// TestMuxProviderServer builds the server Terraform talks to and checks what it exposes. Creating
// it already fails when the schemas of the SDK and framework providers differ, which is the most
// likely way for a change to either half to break the other.
//
// The SDK declares account_id and api_key as Required until their environment variables are set,
// so the schemas have to agree whether or not they are. The CI unit job has neither set and a
// developer's machine usually has both.
func TestMuxProviderServer(t *testing.T) {
	for _, tt := range []struct {
		name         string
		accountID    string
		apiKey       string
		wantRequired bool
	}{
		{"environment variables set", "1234", "NRAK-env", false},
		{"environment variables unset", "", "", true},
		{"only the account set", "1234", "", true},
		{"only the key set", "", "NRAK-env", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("NEW_RELIC_ACCOUNT_ID", tt.accountID)
			t.Setenv("NEW_RELIC_API_KEY", tt.apiKey)
			checkMuxProviderServer(t, map[string]bool{"account_id": tt.accountID == "", "api_key": tt.apiKey == ""})
		})
	}
}

// checkMuxProviderServer builds the mux server and verifies it. wantRequired tells which of the
// provider attributes must be Required (all others are Optional).
func checkMuxProviderServer(t *testing.T, wantRequired map[string]bool) {
	t.Helper()
	ctx := context.Background()
	newServer, err := NewMuxProviderServer(ctx)
	if err != nil {
		t.Fatalf("the SDK and framework providers cannot be served together: %v", err)
	}
	server := newServer()

	schemas, err := server.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range schemas.Diagnostics {
		t.Errorf("provider schema diagnostic: %s: %s", d.Summary, d.Detail)
	}

	sdk := Provider()
	if got, want := len(schemas.ResourceSchemas), len(sdk.ResourcesMap)+1; got != want {
		t.Errorf("the mux exposes %d resources, want %d (every SDK resource plus the framework ones)", got, want)
	}
	for name := range sdk.ResourcesMap {
		if _, ok := schemas.ResourceSchemas[name]; !ok {
			t.Errorf("SDK resource %s is missing from the mux server", name)
		}
	}
	if _, ok := schemas.ResourceSchemas["newrelic_lookup_table"]; !ok {
		t.Error("newrelic_lookup_table is missing from the mux server")
	}
	if got, want := len(schemas.DataSourceSchemas), len(sdk.DataSourcesMap); got != want {
		t.Errorf("the mux exposes %d data sources, want %d", got, want)
	}

	// The provider configuration is the SDK provider's, attribute for attribute.
	attributes := map[string]*tfprotov5.SchemaAttribute{}
	for _, a := range schemas.Provider.Block.Attributes {
		attributes[a.Name] = a
	}
	if len(attributes) != len(sdk.Schema) {
		t.Fatalf("the mux exposes %d provider attributes, the SDK provider has %d", len(attributes), len(sdk.Schema))
	}
	for name := range sdk.Schema {
		a, ok := attributes[name]
		if !ok {
			t.Errorf("provider attribute %s is missing from the mux server", name)
			continue
		}
		if a.Required != wantRequired[name] || a.Optional == wantRequired[name] {
			t.Errorf("provider attribute %s: required=%v optional=%v, want required=%v", name, a.Required, a.Optional, wantRequired[name])
		}
	}
}

// The framework half has no DefaultFunc, so it asks the SDK schema for the environment fallbacks.
func TestResolveFrameworkProviderSettings(t *testing.T) {
	clearEnv := func(t *testing.T) {
		for _, name := range []string{"NEW_RELIC_ACCOUNT_ID", "NEW_RELIC_API_KEY", "NEW_RELIC_REGION", "NEW_RELIC_API_SKIP_VERIFY", "NEW_RELIC_API_CACERT"} {
			t.Setenv(name, "")
		}
	}

	t.Run("nothing set", func(t *testing.T) {
		clearEnv(t)
		got := resolveFrameworkProviderSettings(frameworkProviderConfig{})
		want := frameworkProviderSettings{region: "US"}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("environment", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("NEW_RELIC_ACCOUNT_ID", " 1234 ")
		t.Setenv("NEW_RELIC_API_KEY", "NRAK-env")
		t.Setenv("NEW_RELIC_REGION", "EU")
		t.Setenv("NEW_RELIC_API_SKIP_VERIFY", "true")
		t.Setenv("NEW_RELIC_API_CACERT", "/tmp/ca.pem")
		got := resolveFrameworkProviderSettings(frameworkProviderConfig{})
		want := frameworkProviderSettings{accountID: 1234, apiKey: "NRAK-env", region: "EU", insecureSkipVerify: true, caCertFile: "/tmp/ca.pem"}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("configuration wins over the environment", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("NEW_RELIC_ACCOUNT_ID", "1")
		t.Setenv("NEW_RELIC_API_KEY", "NRAK-env")
		t.Setenv("NEW_RELIC_REGION", "EU")
		t.Setenv("NEW_RELIC_API_SKIP_VERIFY", "true")
		got := resolveFrameworkProviderSettings(frameworkProviderConfig{
			AccountID:          types.Int64Value(99),
			APIKey:             types.StringValue("NRAK-config"),
			Region:             types.StringValue("JP"),
			InsecureSkipVerify: types.BoolValue(false),
			CACertFile:         types.StringValue("/etc/ca.pem"),
		})
		want := frameworkProviderSettings{accountID: 99, apiKey: "NRAK-config", region: "JP", caCertFile: "/etc/ca.pem"}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("unknown values count as unset", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("NEW_RELIC_API_KEY", "NRAK-env")
		got := resolveFrameworkProviderSettings(frameworkProviderConfig{APIKey: types.StringUnknown(), AccountID: types.Int64Unknown()})
		if got.apiKey != "NRAK-env" || got.accountID != 0 {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("a malformed account id is left to the SDK half to report", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("NEW_RELIC_ACCOUNT_ID", "not-a-number")
		if got := resolveFrameworkProviderSettings(frameworkProviderConfig{}); got.accountID != 0 {
			t.Fatalf("got account %d", got.accountID)
		}
	})
}

func TestNewLookupClientFromSettings(t *testing.T) {
	t.Setenv(lookupAPIURLEnvVar, "")

	if _, err := (frameworkProviderSettings{region: "US"}).newLookupClient("1.8.5"); err == nil {
		t.Error("a missing API key should be reported")
	}
	for _, region := range []string{"US", "EU", "JP"} {
		if _, err := (frameworkProviderSettings{region: region, apiKey: "NRAK-x"}).newLookupClient("1.8.5"); err != nil {
			t.Errorf("region %s: %v", region, err)
		}
	}
	for _, region := range []string{"GOV", "Staging"} {
		_, err := (frameworkProviderSettings{region: region, apiKey: "NRAK-x"}).newLookupClient("1.8.5")
		if err == nil {
			t.Errorf("region %s has no lookup tables endpoint and should be reported", region)
		}
	}

	t.Setenv(lookupAPIURLEnvVar, "https://lookup.example.test")
	if _, err := (frameworkProviderSettings{region: "GOV", apiKey: "NRAK-x"}).newLookupClient("1.8.5"); err != nil {
		t.Errorf("the endpoint override should make any region usable: %v", err)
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
