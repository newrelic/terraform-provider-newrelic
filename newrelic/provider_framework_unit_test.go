//go:build unit

package newrelic

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/newrelic/newrelic-client-go/v2/pkg/lookuptables"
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
	t.Setenv("NEW_RELIC_NRQL_LOOKUP_BASE_URL", "")

	if _, err := (frameworkProviderSettings{region: "US"}).newLookupClient("1.8.5"); err == nil {
		t.Error("a missing API key should be reported")
	}
	// Every region yields a client. A region without an endpoint fails when the client is used,
	// so it affects only the resource.
	for _, region := range []string{"US", "EU", "JP", "Staging", "GOV", "FEDRAMP"} {
		if _, err := (frameworkProviderSettings{region: region, apiKey: "NRAK-x"}).newLookupClient("1.8.5"); err != nil {
			t.Errorf("region %s: %v", region, err)
		}
	}

	gov, err := (frameworkProviderSettings{region: "FEDRAMP", apiKey: "NRAK-x"}).newLookupClient("1.8.5")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gov.GetLookupTable(1, "any"); !errors.Is(err, lookuptables.ErrNotAvailable) {
		t.Errorf("FEDRAMP is GOV, which has no lookup tables endpoint; got %v", err)
	}

	// The endpoint can be given for any region, and the request carries the key and the user agent.
	var gotKey, gotUserAgent, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotUserAgent, gotPath = r.Header.Get("Api-Key"), r.Header.Get("User-Agent"), r.URL.Path
		_, _ = io.WriteString(w, `{"name":"any","accountId":1}`)
	}))
	t.Cleanup(server.Close)
	t.Setenv("NEW_RELIC_NRQL_LOOKUP_BASE_URL", server.URL+"/v1")
	client, err := (frameworkProviderSettings{region: "GOV", apiKey: "NRAK-x"}).newLookupClient("1.8.5")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetLookupTable(1, "any"); err != nil {
		t.Fatalf("the endpoint override should make any region usable: %v", err)
	}
	if gotKey != "NRAK-x" || gotPath != "/v1/accounts/1/any" || !strings.Contains(gotUserAgent, "Terraform Plugin Framework") {
		t.Errorf("key %q, path %q, user agent %q", gotKey, gotPath, gotUserAgent)
	}
}
