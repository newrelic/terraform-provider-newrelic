//go:build unit

package newrelic

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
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

// TestMuxServesEverySDKResourceUnchanged compares what Terraform sees through the mux with what the
// SDK provider serves on its own, for every resource and data source that existed before the
// framework half did: the same schema, and the same answer when a configuration is validated. The
// existing acceptance tests talk to the SDK provider directly, so this is what guards the route
// they take in production.
func TestMuxServesEverySDKResourceUnchanged(t *testing.T) {
	ctx := context.Background()
	// Both servers wrap one SDK provider: two instances of it can differ in how a few schemas are
	// laid out, which says nothing about the mux.
	sdk := Provider()
	direct := sdk.GRPCProvider()
	newServer, err := newMuxProviderServer(ctx, sdk)
	if err != nil {
		t.Fatal(err)
	}
	mux := newServer()

	want, err := direct.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := mux.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(want.ResourceSchemas) < 50 || len(want.DataSourceSchemas) < 10 {
		t.Fatalf("expected the whole SDK provider, got %d resources and %d data sources", len(want.ResourceSchemas), len(want.DataSourceSchemas))
	}

	// nullConfig is the configuration of a block that sets nothing.
	nullConfig := func(s *tfprotov5.Schema) *tfprotov5.DynamicValue {
		typ := s.ValueType().(tftypes.Object)
		values := map[string]tftypes.Value{}
		for name, attrType := range typ.AttributeTypes {
			values[name] = tftypes.NewValue(attrType, nil)
		}
		d, err := tfprotov5.NewDynamicValue(typ, tftypes.NewValue(typ, values))
		if err != nil {
			t.Fatal(err)
		}
		return &d
	}

	// The SDK reports the problems of a configuration in no fixed order, so they are compared as a set.
	diagnosticSet := func(diags []*tfprotov5.Diagnostic) []string {
		out := make([]string, 0, len(diags))
		for _, d := range diags {
			out = append(out, fmt.Sprintf("%v|%s|%s|%v", d.Severity, d.Summary, d.Detail, d.Attribute))
		}
		sort.Strings(out)
		return out
	}

	for name, schema := range want.ResourceSchemas {
		if !reflect.DeepEqual(schema, got.ResourceSchemas[name]) {
			t.Errorf("resource %s: the schema through the mux differs from the SDK provider's", name)
			continue
		}
		req := &tfprotov5.ValidateResourceTypeConfigRequest{TypeName: name, Config: nullConfig(schema)}
		a, errA := direct.ValidateResourceTypeConfig(ctx, req)
		b, errB := mux.ValidateResourceTypeConfig(ctx, req)
		if errA != nil || errB != nil || !reflect.DeepEqual(diagnosticSet(a.Diagnostics), diagnosticSet(b.Diagnostics)) {
			t.Errorf("resource %s: validation through the mux differs from the SDK provider's\n direct: %v %v\n mux:    %v %v", name, errA, diagnosticSet(a.Diagnostics), errB, diagnosticSet(b.Diagnostics))
		}
	}
	for name, schema := range want.DataSourceSchemas {
		if !reflect.DeepEqual(schema, got.DataSourceSchemas[name]) {
			t.Errorf("data source %s: the schema through the mux differs from the SDK provider's", name)
			continue
		}
		req := &tfprotov5.ValidateDataSourceConfigRequest{TypeName: name, Config: nullConfig(schema)}
		a, errA := direct.ValidateDataSourceConfig(ctx, req)
		b, errB := mux.ValidateDataSourceConfig(ctx, req)
		if errA != nil || errB != nil || !reflect.DeepEqual(diagnosticSet(a.Diagnostics), diagnosticSet(b.Diagnostics)) {
			t.Errorf("data source %s: validation through the mux differs from the SDK provider's\n direct: %v %v\n mux:    %v %v", name, errA, diagnosticSet(a.Diagnostics), errB, diagnosticSet(b.Diagnostics))
		}
	}
	t.Logf("%d resources and %d data sources are served unchanged", len(want.ResourceSchemas), len(want.DataSourceSchemas))
}
