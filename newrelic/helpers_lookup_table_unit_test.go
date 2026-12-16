//go:build unit

package newrelic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/newrelic/terraform-provider-newrelic/v3/internal/lookupcsv"
)

// fakeLookupService is an in-memory stand-in for the lookup tables service. It parses what it
// is sent with the same rules as the real service and returns tables in canonical form.
type fakeLookupService struct {
	mu        sync.Mutex
	tables    map[string]*fakeTable
	failNext  int // status code to answer the next request with, 0 for none
	requests  []string
	createdAt time.Time
	version   int
}

type fakeTable struct {
	table       *lookupcsv.Table
	description *string
	guid        string
	updatedAt   time.Time
}

func newFakeLookupService(t *testing.T) (*fakeLookupService, string) {
	t.Helper()
	f := &fakeLookupService{tables: map[string]*fakeTable{}, createdAt: time.Date(2026, 12, 15, 19, 0, 0, 0, time.UTC)}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	return f, server.URL
}

func (f *fakeLookupService) key(path string) string {
	return strings.TrimPrefix(path, "/v1/accounts/")
}

func (f *fakeLookupService) store(key string, table *lookupcsv.Table, description *string) *fakeTable {
	f.version++
	ft := &fakeTable{table: table, description: description, guid: fmt.Sprintf("guid-%d", f.version), updatedAt: f.createdAt.Add(time.Duration(f.version) * time.Minute)}
	f.tables[key] = ft
	return ft
}

// set changes a table the way someone with access to the service would.
func (f *fakeLookupService) set(t *testing.T, key, csv string, description *string) {
	t.Helper()
	table, err := lookupcsv.Parse(csv)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.store(key, table, description)
}

func (f *fakeLookupService) remove(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.tables, key)
}

func (f *fakeLookupService) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.tables)
}

func (f *fakeLookupService) metadata(key string, ft *fakeTable) map[string]interface{} {
	parts := strings.SplitN(key, "/", 2)
	var account int
	_, _ = fmt.Sscanf(parts[0], "%d", &account)
	return map[string]interface{}{
		"accountId": account, "name": parts[1], "description": ft.description, "guid": ft.guid,
		"rows": len(ft.table.Rows), "size": len(ft.table.CSV()), "updatedBy": "someone@example.com",
		"updatedAt": ft.updatedAt.Format(time.RFC3339),
	}
}

func (f *fakeLookupService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	writeJSON := func(status int, v interface{}) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	if f.failNext != 0 {
		status := f.failNext
		f.failNext = 0
		writeJSON(status, map[string]interface{}{"code": status, "message": "injected failure"})
		return
	}
	if r.Header.Get("Api-Key") != "NRAK-test" {
		writeJSON(401, map[string]interface{}{"errors": []map[string]string{{"message": "authentication required"}}})
		return
	}
	key := f.key(r.URL.Path)
	existing, found := f.tables[key]

	switch r.Method {
	case http.MethodGet:
		if !found {
			writeJSON(404, map[string]interface{}{"code": 404, "message": "HTTP 404 Not Found"})
			return
		}
		if strings.Contains(r.Header.Get("Accept"), "text/csv") {
			w.Header().Set("Content-Type", "text/csv")
			_, _ = io.WriteString(w, existing.table.CSV())
			return
		}
		writeJSON(200, f.metadata(key, existing))
	case http.MethodDelete:
		if !found {
			writeJSON(404, map[string]interface{}{"code": 404, "message": "HTTP 404 Not Found"})
			return
		}
		delete(f.tables, key)
		writeJSON(200, f.metadata(key, existing))
	case http.MethodPost, http.MethodPut:
		if r.Method == http.MethodPost && found {
			writeJSON(400, map[string]interface{}{"code": 400, "message": "Table already exists."})
			return
		}
		if r.Method == http.MethodPut && !found {
			writeJSON(404, map[string]interface{}{"code": 404, "message": "HTTP 404 Not Found"})
			return
		}
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			writeJSON(400, map[string]interface{}{"code": 400, "message": err.Error()})
			return
		}
		file, _, err := r.FormFile("table")
		if err != nil {
			writeJSON(400, map[string]interface{}{"code": 400, "message": "no table"})
			return
		}
		defer file.Close()
		raw, _ := io.ReadAll(file)
		table, err := lookupcsv.Parse(string(raw))
		if err != nil {
			writeJSON(400, map[string]interface{}{"code": 400, "message": err.Error()})
			return
		}
		var description *string
		if values, ok := r.MultipartForm.Value["description"]; ok && len(values) > 0 {
			description = &values[0]
		}
		writeJSON(200, f.metadata(key, f.store(key, table, description)))
	}
}

// lookupProtocol drives the framework provider the way Terraform does: through the provider
// protocol, with plan modifiers, validators and semantic equality all in play.
type lookupProtocol struct {
	t       *testing.T
	server  tfprotov5.ProviderServer
	resType tftypes.Object
}

// blankProviderConfig is a provider configuration with every attribute null, so that the
// provider takes its settings from the environment.
func blankProviderConfig(t *testing.T, schemas *tfprotov5.GetProviderSchemaResponse) *tfprotov5.DynamicValue {
	t.Helper()
	typ := schemas.Provider.ValueType().(tftypes.Object)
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

func unitPtr(s string) *string { return &s }

func newLookupProtocol(t *testing.T, apiURL string) *lookupProtocol {
	t.Helper()
	t.Setenv("NEW_RELIC_NRQL_LOOKUP_BASE_URL", apiURL+"/v1")
	t.Setenv("NEW_RELIC_API_KEY", "NRAK-test")
	t.Setenv("NEW_RELIC_ACCOUNT_ID", "42")
	t.Setenv("NEW_RELIC_REGION", "US")

	ctx := context.Background()
	server := providerserver.NewProtocol5(NewFrameworkProvider("test"))()
	schemas, err := server.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(schemas.Diagnostics) > 0 {
		t.Fatalf("provider schema diagnostics: %v", schemas.Diagnostics[0])
	}
	cfg := blankProviderConfig(t, schemas)
	resp, err := server.ConfigureProvider(ctx, &tfprotov5.ConfigureProviderRequest{TerraformVersion: "1.8.5", Config: cfg})
	if err != nil || len(resp.Diagnostics) > 0 {
		t.Fatalf("configuring the provider: %v %v", err, resp.Diagnostics)
	}
	return &lookupProtocol{t: t, server: server, resType: schemas.ResourceSchemas["newrelic_lookup_table"].ValueType().(tftypes.Object)}
}

func (p *lookupProtocol) dynamic(v tftypes.Value) *tfprotov5.DynamicValue {
	p.t.Helper()
	d, err := tfprotov5.NewDynamicValue(p.resType, v)
	if err != nil {
		p.t.Fatal(err)
	}
	return &d
}

func (p *lookupProtocol) value(d *tfprotov5.DynamicValue) tftypes.Value {
	p.t.Helper()
	if d == nil {
		return tftypes.NewValue(p.resType, nil)
	}
	v, err := d.Unmarshal(p.resType)
	if err != nil {
		p.t.Fatal(err)
	}
	return v
}

// object builds a resource value. Attributes that are not given are null.
func (p *lookupProtocol) object(attrs map[string]interface{}) tftypes.Value {
	values := map[string]tftypes.Value{}
	for name, typ := range p.resType.AttributeTypes {
		v, ok := attrs[name]
		switch {
		case !ok || v == nil:
			values[name] = tftypes.NewValue(typ, nil)
		case v == tftypes.UnknownValue:
			values[name] = tftypes.NewValue(typ, tftypes.UnknownValue)
		default:
			values[name] = tftypes.NewValue(typ, v)
		}
	}
	return tftypes.NewValue(p.resType, values)
}

func (p *lookupProtocol) null() tftypes.Value { return tftypes.NewValue(p.resType, nil) }

func (p *lookupProtocol) attr(v tftypes.Value, name string) tftypes.Value {
	p.t.Helper()
	if v.IsNull() {
		return tftypes.NewValue(tftypes.String, nil)
	}
	var m map[string]tftypes.Value
	if err := v.As(&m); err != nil {
		p.t.Fatal(err)
	}
	return m[name]
}

func (p *lookupProtocol) str(v tftypes.Value, name string) (string, bool) {
	a := p.attr(v, name)
	if a.IsNull() || !a.IsKnown() {
		return "", false
	}
	var s string
	if err := a.As(&s); err != nil {
		p.t.Fatal(err)
	}
	return s, true
}

// proposed is what Terraform hands the provider as the proposed new state: the configuration,
// with the values of computed attributes carried over from the prior state.
func (p *lookupProtocol) proposed(prior, config tftypes.Value) tftypes.Value {
	var configured map[string]tftypes.Value
	if err := config.As(&configured); err != nil {
		p.t.Fatal(err)
	}
	// As hands out the value's own map, which must not be changed.
	cfg := make(map[string]tftypes.Value, len(configured))
	for name, v := range configured {
		cfg[name] = v
	}
	if !prior.IsNull() {
		var old map[string]tftypes.Value
		if err := prior.As(&old); err != nil {
			p.t.Fatal(err)
		}
		for _, name := range []string{"id", "guid", "row_count", "updated_at"} {
			cfg[name] = old[name]
		}
		if cfg["account_id"].IsNull() {
			cfg["account_id"] = old["account_id"]
		}
	}
	return tftypes.NewValue(p.resType, cfg)
}

type planResult struct {
	planned         tftypes.Value
	requiresReplace []string
	errors          []string
}

func (p *lookupProtocol) plan(prior, config tftypes.Value) planResult {
	p.t.Helper()
	resp, err := p.server.PlanResourceChange(context.Background(), &tfprotov5.PlanResourceChangeRequest{
		TypeName:         "newrelic_lookup_table",
		PriorState:       p.dynamic(prior),
		ProposedNewState: p.dynamic(p.proposed(prior, config)),
		Config:           p.dynamic(config),
	})
	if err != nil {
		p.t.Fatal(err)
	}
	res := planResult{planned: p.value(resp.PlannedState)}
	for _, path := range resp.RequiresReplace {
		res.requiresReplace = append(res.requiresReplace, path.String())
	}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov5.DiagnosticSeverityError {
			res.errors = append(res.errors, d.Summary+": "+d.Detail)
		}
	}
	return res
}

type applyResult struct {
	state  tftypes.Value
	errors []string
}

func (p *lookupProtocol) apply(prior, planned, config tftypes.Value) applyResult {
	p.t.Helper()
	resp, err := p.server.ApplyResourceChange(context.Background(), &tfprotov5.ApplyResourceChangeRequest{
		TypeName:     "newrelic_lookup_table",
		PriorState:   p.dynamic(prior),
		PlannedState: p.dynamic(planned),
		Config:       p.dynamic(config),
	})
	if err != nil {
		p.t.Fatal(err)
	}
	res := applyResult{state: p.value(resp.NewState)}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov5.DiagnosticSeverityError {
			res.errors = append(res.errors, d.Summary+": "+d.Detail)
		}
	}
	return res
}

func (p *lookupProtocol) read(current tftypes.Value) applyResult {
	p.t.Helper()
	resp, err := p.server.ReadResource(context.Background(), &tfprotov5.ReadResourceRequest{
		TypeName:     "newrelic_lookup_table",
		CurrentState: p.dynamic(current),
	})
	if err != nil {
		p.t.Fatal(err)
	}
	res := applyResult{state: p.value(resp.NewState)}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov5.DiagnosticSeverityError {
			res.errors = append(res.errors, d.Summary+": "+d.Detail)
		}
	}
	return res
}

func (p *lookupProtocol) validate(config tftypes.Value) []string {
	p.t.Helper()
	resp, err := p.server.ValidateResourceTypeConfig(context.Background(), &tfprotov5.ValidateResourceTypeConfigRequest{
		TypeName: "newrelic_lookup_table",
		Config:   p.dynamic(config),
	})
	if err != nil {
		p.t.Fatal(err)
	}
	var out []string
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov5.DiagnosticSeverityError {
			out = append(out, d.Summary+": "+d.Detail)
		}
	}
	return out
}

func lookupConfig(p *lookupProtocol, name, csv string, extra map[string]interface{}) tftypes.Value {
	attrs := map[string]interface{}{"name": name, "csv": csv}
	for k, v := range extra {
		attrs[k] = v
	}
	return p.object(attrs)
}

// create plans and applies a new table and returns its state.
func (p *lookupProtocol) create(config tftypes.Value) tftypes.Value {
	p.t.Helper()
	plan := p.plan(p.null(), config)
	if len(plan.errors) > 0 {
		p.t.Fatalf("plan: %v", plan.errors)
	}
	applied := p.apply(p.null(), plan.planned, config)
	if len(applied.errors) > 0 {
		p.t.Fatalf("apply: %v", applied.errors)
	}
	return applied.state
}

const (
	unitCSV         = "id,region\n1,us-east\n2,us-west\n"
	unitSpreadsheet = "\ufeff\"id\",\"region\"\r\n\"1\",\"us-east\"\r\n\"2\",\"us-west\""
)
