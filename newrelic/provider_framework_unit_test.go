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

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/newrelic/newrelic-client-go/v2/pkg/lookuptables"
)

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

// Terraform configures a provider with unknown values while it plans, when they come from
// resources that do not exist yet. The framework half must accept that: it has nothing to call
// during a plan, and it takes the settings it needs from the environment until they are known.
func TestFrameworkProviderConfigureAcceptsUnknownValues(t *testing.T) {
	t.Setenv("NEW_RELIC_API_KEY", "NRAK-env")
	t.Setenv("NEW_RELIC_ACCOUNT_ID", "42")
	t.Setenv("NEW_RELIC_REGION", "EU")

	ctx := context.Background()
	server := providerserver.NewProtocol5(NewFrameworkProvider("test"))()
	schemas, err := server.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	typ := schemas.Provider.ValueType().(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attrType := range typ.AttributeTypes {
		values[name] = tftypes.NewValue(attrType, tftypes.UnknownValue)
	}
	config, err := tfprotov5.NewDynamicValue(typ, tftypes.NewValue(typ, values))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.ConfigureProvider(ctx, &tfprotov5.ConfigureProviderRequest{TerraformVersion: "1.8.5", Config: &config})
	if err != nil || len(resp.Diagnostics) > 0 {
		t.Fatalf("a provider configured with unknown values must not fail: %v %v", err, resp.Diagnostics)
	}

	settings := resolveFrameworkProviderSettings(frameworkProviderConfig{
		AccountID:          types.Int64Unknown(),
		APIKey:             types.StringUnknown(),
		Region:             types.StringUnknown(),
		InsecureSkipVerify: types.BoolUnknown(),
		CACertFile:         types.StringUnknown(),
	})
	if settings.apiKey != "NRAK-env" || settings.accountID != 42 || settings.region != "EU" {
		t.Errorf("unknown values should fall back to the environment, got %+v", settings)
	}
}
