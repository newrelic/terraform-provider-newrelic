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

	"github.com/newrelic/terraform-provider-newrelic/v3/internal/lookup"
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
	table       *lookup.Table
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

func (f *fakeLookupService) store(key string, table *lookup.Table, description *string) *fakeTable {
	f.version++
	ft := &fakeTable{table: table, description: description, guid: fmt.Sprintf("guid-%d", f.version), updatedAt: f.createdAt.Add(time.Duration(f.version) * time.Minute)}
	f.tables[key] = ft
	return ft
}

// set changes a table the way someone with access to the service would.
func (f *fakeLookupService) set(t *testing.T, key, csv string, description *string) {
	t.Helper()
	table, err := lookup.Parse(csv)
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
		table, err := lookup.Parse(string(raw))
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
	t.Setenv(lookupAPIURLEnvVar, apiURL)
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

func TestLookupTableLifecycleThroughTheProtocol(t *testing.T) {
	fake, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)
	config := lookupConfig(p, "regions", unitSpreadsheet, nil)

	// Create: computed values are unknown in the plan and known afterwards.
	plan := p.plan(p.null(), config)
	if len(plan.errors) > 0 {
		t.Fatalf("plan errors: %v", plan.errors)
	}
	for _, name := range []string{"id", "account_id", "guid", "row_count", "updated_at"} {
		if p.attr(plan.planned, name).IsKnown() {
			t.Errorf("%s should be unknown while planning a new table", name)
		}
	}
	state := p.create(config)
	if id, _ := p.str(state, "id"); id != "42:regions" {
		t.Errorf("id = %q, want 42:regions (the account of the provider)", id)
	}
	if csv, _ := p.str(state, "csv"); csv != unitSpreadsheet {
		t.Errorf("state keeps the configured text, got %q", csv)
	}
	if guid, ok := p.str(state, "guid"); !ok || guid == "" {
		t.Error("guid should be set after create")
	}
	if fake.count() != 1 {
		t.Fatalf("the service holds %d tables, want 1", fake.count())
	}

	// Read: the service returns its own formatting; state keeps the configured text and a plan
	// of the same configuration is empty.
	read := p.read(state)
	if len(read.errors) > 0 {
		t.Fatal(read.errors)
	}
	if csv, _ := p.str(read.state, "csv"); csv != unitSpreadsheet {
		t.Errorf("a read must keep the configured text when the content is the same, got %q", csv)
	}
	noChange := p.plan(read.state, config)
	if !noChange.planned.Equal(read.state) {
		t.Errorf("planning the same configuration against the refreshed state must change nothing\n planned %v\n state   %v", noChange.planned, read.state)
	}

	// Drift: someone adds a row. Read reports the service's content.
	fake.set(t, "42/regions", "id,region\n1,us-east\n2,us-west\n3,eu-central\n", nil)
	drifted := p.read(read.state)
	if csv, _ := p.str(drifted.state, "csv"); csv != "id,region\n1,us-east\n2,us-west\n3,eu-central\n" {
		t.Errorf("drift must surface the service's content, got %q", csv)
	}
	if rows := p.attr(drifted.state, "row_count"); rows.IsNull() {
		t.Error("row_count should be refreshed")
	}
	fix := p.plan(drifted.state, config)
	if fix.planned.Equal(drifted.state) {
		t.Fatal("drift must produce a planned change")
	}
	if csv, _ := p.str(fix.planned, "csv"); csv != unitSpreadsheet {
		t.Errorf("the planned content is the configured one, got %q", csv)
	}
	fixed := p.apply(drifted.state, fix.planned, config)
	if len(fixed.errors) > 0 {
		t.Fatal(fixed.errors)
	}
	if got := fake.tables["42/regions"].table.CSV(); got != unitCSV {
		t.Errorf("the service holds %q after the fix, want %q", got, unitCSV)
	}

	// Update description only: the table is uploaded again, guid is unknown in the plan.
	withDescription := lookupConfig(p, "regions", unitSpreadsheet, map[string]interface{}{"description": "tiers"})
	update := p.plan(fixed.state, withDescription)
	if p.attr(update.planned, "guid").IsKnown() {
		t.Error("guid changes on every update, so it is unknown in an update plan")
	}
	if id, _ := p.str(update.planned, "id"); id != "42:regions" {
		t.Errorf("id is kept across updates, got %q", id)
	}
	updated := p.apply(fixed.state, update.planned, withDescription)
	if len(updated.errors) > 0 {
		t.Fatal(updated.errors)
	}
	if d := fake.tables["42/regions"].description; d == nil || *d != "tiers" {
		t.Errorf("the service holds description %v", d)
	}
	if again := p.read(updated.state); !again.state.Equal(updated.state) {
		t.Errorf("a read right after an update changes nothing\n read  %v\n state %v", again.state, updated.state)
	}
}

func TestLookupTableDescriptionNullAndEmptyAreDifferent(t *testing.T) {
	fake, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)

	state := p.create(lookupConfig(p, "d", unitCSV, nil))
	if _, set := p.str(state, "description"); set || fake.tables["42/d"].description != nil {
		t.Fatal("no description configured: none is sent and none is stored")
	}
	if !p.read(state).state.Equal(state) {
		t.Error("a read keeps a null description null")
	}

	withEmpty := lookupConfig(p, "d", unitCSV, map[string]interface{}{"description": ""})
	plan := p.plan(state, withEmpty)
	applied := p.apply(state, plan.planned, withEmpty)
	if len(applied.errors) > 0 {
		t.Fatal(applied.errors)
	}
	if d := fake.tables["42/d"].description; d == nil || *d != "" {
		t.Fatalf("an empty description is stored as empty, got %v", d)
	}
	if d, set := p.str(p.read(applied.state).state, "description"); !set || d != "" {
		t.Errorf("a read keeps an empty description empty, got %q set=%v", d, set)
	}

	back := p.plan(applied.state, lookupConfig(p, "d", unitCSV, nil))
	cleared := p.apply(applied.state, back.planned, lookupConfig(p, "d", unitCSV, nil))
	if fake.tables["42/d"].description != nil {
		t.Error("removing the description removes it from the service")
	}
	if _, set := p.str(cleared.state, "description"); set {
		t.Error("state holds no description")
	}
}

func TestLookupTableReplaceAndImmutability(t *testing.T) {
	fake, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)
	state := p.create(lookupConfig(p, "first", unitCSV, nil))

	rename := p.plan(state, lookupConfig(p, "second", unitCSV, nil))
	if len(rename.requiresReplace) != 1 || rename.requiresReplace[0] != `AttributeName("name")` {
		t.Errorf("renaming must replace the table, requires replace = %v", rename.requiresReplace)
	}
	otherAccount := p.plan(state, lookupConfig(p, "first", unitCSV, map[string]interface{}{"account_id": int64(7)}))
	if len(otherAccount.requiresReplace) != 1 || otherAccount.requiresReplace[0] != `AttributeName("account_id")` {
		t.Errorf("another account must replace the table, requires replace = %v", otherAccount.requiresReplace)
	}
	sameAccount := p.plan(state, lookupConfig(p, "first", unitCSV, map[string]interface{}{"account_id": int64(42)}))
	if len(sameAccount.requiresReplace) != 0 {
		t.Errorf("spelling out the account the table is already in changes nothing, requires replace = %v", sameAccount.requiresReplace)
	}
	if fake.count() != 1 {
		t.Errorf("planning creates nothing, the service holds %d tables", fake.count())
	}
}

func TestLookupTableExplicitAccount(t *testing.T) {
	fake, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)
	state := p.create(lookupConfig(p, "elsewhere", unitCSV, map[string]interface{}{"account_id": int64(7)}))
	if id, _ := p.str(state, "id"); id != "7:elsewhere" {
		t.Errorf("id = %q", id)
	}
	if _, ok := fake.tables["7/elsewhere"]; !ok {
		t.Error("the table is created in the configured account")
	}
}

func TestLookupTableCreateErrors(t *testing.T) {
	fake, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)
	fake.set(t, "42/taken", unitCSV, nil)

	config := lookupConfig(p, "taken", unitCSV, nil)
	plan := p.plan(p.null(), config)
	applied := p.apply(p.null(), plan.planned, config)
	if len(applied.errors) != 1 || !strings.Contains(applied.errors[0], "terraform import <address> 42:taken") {
		t.Errorf("an existing table is reported with the import command, got %v", applied.errors)
	}

	fake.failNext = 500
	config = lookupConfig(p, "unlucky", unitCSV, nil)
	plan = p.plan(p.null(), config)
	if applied = p.apply(p.null(), plan.planned, config); len(applied.errors) != 1 || !strings.Contains(applied.errors[0], "injected failure") {
		t.Errorf("a service failure is reported with its message, got %v", applied.errors)
	}
	if !applied.state.IsNull() {
		t.Error("a failed create leaves no state")
	}
	if fake.count() != 1 {
		t.Errorf("the failed create stored nothing, the service holds %d tables", fake.count())
	}
}

func TestLookupTableReadAndDeleteOfAMissingTable(t *testing.T) {
	fake, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)
	state := p.create(lookupConfig(p, "ephemeral", unitCSV, nil))

	fake.remove("42/ephemeral")
	read := p.read(state)
	if len(read.errors) > 0 || !read.state.IsNull() {
		t.Errorf("a table deleted elsewhere is removed from state, got errors=%v state=%v", read.errors, read.state)
	}

	// Planning the same configuration against no state is a create again.
	config := lookupConfig(p, "ephemeral", unitCSV, nil)
	again := p.create(config)
	if id, _ := p.str(again, "id"); id != "42:ephemeral" {
		t.Errorf("id = %q", id)
	}

	resp, err := p.server.ApplyResourceChange(context.Background(), &tfprotov5.ApplyResourceChangeRequest{
		TypeName:     "newrelic_lookup_table",
		PriorState:   p.dynamic(again),
		PlannedState: p.dynamic(p.null()),
		Config:       p.dynamic(p.null()),
	})
	if err != nil || len(resp.Diagnostics) > 0 || fake.count() != 0 {
		t.Fatalf("delete: err=%v diagnostics=%v tables=%d", err, resp.Diagnostics, fake.count())
	}
	// Deleting what is already gone succeeds.
	resp, err = p.server.ApplyResourceChange(context.Background(), &tfprotov5.ApplyResourceChangeRequest{
		TypeName:     "newrelic_lookup_table",
		PriorState:   p.dynamic(again),
		PlannedState: p.dynamic(p.null()),
		Config:       p.dynamic(p.null()),
	})
	if err != nil || len(resp.Diagnostics) > 0 {
		t.Fatalf("deleting a table that is already gone must succeed: err=%v diagnostics=%v", err, resp.Diagnostics)
	}
}

func TestLookupTableUpdateOfAMissingTable(t *testing.T) {
	fake, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)
	state := p.create(lookupConfig(p, "vanishing", unitCSV, nil))
	fake.remove("42/vanishing")

	config := lookupConfig(p, "vanishing", unitCSV+"3,eu-central\n", nil)
	plan := p.plan(state, config)
	applied := p.apply(state, plan.planned, config)
	if len(applied.errors) != 1 || !strings.Contains(applied.errors[0], "no longer exists") {
		t.Errorf("updating a table that is gone is reported, got %v", applied.errors)
	}
}

func TestLookupTableValidation(t *testing.T) {
	_, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)

	tests := []struct {
		name   string
		config tftypes.Value
		want   string
	}{
		{"valid", lookupConfig(p, "ok", unitCSV, nil), ""},
		{"valid spreadsheet export", lookupConfig(p, "ok", unitSpreadsheet, nil), ""},
		{"unknown content is checked when it is known", lookupConfig(p, "ok", "", map[string]interface{}{"csv": tftypes.UnknownValue}), ""},
		{"one column", lookupConfig(p, "ok", "a\n1\n", nil), "at least 2 columns"},
		{"ragged", lookupConfig(p, "ok", "a,b\n1\n", nil), "row 2 has 1 columns"},
		{"bad name", lookupConfig(p, "9bad", unitCSV, nil), "must start with a letter"},
		{"long description", lookupConfig(p, "ok", unitCSV, map[string]interface{}{"description": strings.Repeat("d", 256)}), "limit is 255"},
		{"description of 255 multibyte characters", lookupConfig(p, "ok", unitCSV, map[string]interface{}{"description": strings.Repeat("é", 255)}), ""},
		{"description of 127 emoji", lookupConfig(p, "ok", unitCSV, map[string]interface{}{"description": strings.Repeat("\U0001F600", 127)}), ""},
		{"description of 128 emoji counts 256", lookupConfig(p, "ok", unitCSV, map[string]interface{}{"description": strings.Repeat("\U0001F600", 128)}), "256 characters long"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := p.validate(tt.config)
			switch {
			case tt.want == "" && len(errs) > 0:
				t.Fatalf("unexpected errors: %v", errs)
			case tt.want != "" && (len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), tt.want)):
				t.Fatalf("errors %v do not contain %q", errs, tt.want)
			}
		})
	}
}

func TestLookupTableImport(t *testing.T) {
	fake, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)
	fake.set(t, "42/imported", "id,region\r\n1,\"us-east\"\r\n", unitPtr("hand made"))

	for _, id := range []string{"42:imported", "imported"} {
		resp, err := p.server.ImportResourceState(context.Background(), &tfprotov5.ImportResourceStateRequest{TypeName: "newrelic_lookup_table", ID: id})
		if err != nil || len(resp.Diagnostics) > 0 || len(resp.ImportedResources) != 1 {
			t.Fatalf("import %q: err=%v diagnostics=%v resources=%d", id, err, resp.Diagnostics, len(resp.ImportedResources))
		}
		imported := p.value(resp.ImportedResources[0].State)
		read := p.read(imported)
		if len(read.errors) > 0 {
			t.Fatalf("import %q: read: %v", id, read.errors)
		}
		if name, _ := p.str(read.state, "name"); name != "imported" {
			t.Errorf("import %q: name = %q", id, name)
		}
		if csv, _ := p.str(read.state, "csv"); csv != "id,region\n1,us-east\n" {
			t.Errorf("import %q: csv = %q, want the service's formatting", id, csv)
		}
		if d, _ := p.str(read.state, "description"); d != "hand made" {
			t.Errorf("import %q: description = %q", id, d)
		}
	}

	resp, err := p.server.ImportResourceState(context.Background(), &tfprotov5.ImportResourceStateRequest{TypeName: "newrelic_lookup_table", ID: "9nonsense"})
	if err != nil || len(resp.Diagnostics) == 0 {
		t.Errorf("a malformed import ID is rejected, err=%v diagnostics=%v", err, resp.Diagnostics)
	}
}

// Importing a table that does not exist leaves nothing behind.
func TestLookupTableImportOfAMissingTable(t *testing.T) {
	_, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)
	resp, err := p.server.ImportResourceState(context.Background(), &tfprotov5.ImportResourceStateRequest{TypeName: "newrelic_lookup_table", ID: "42:nothing"})
	if err != nil || len(resp.ImportedResources) != 1 {
		t.Fatal(err, resp)
	}
	if read := p.read(p.value(resp.ImportedResources[0].State)); !read.state.IsNull() {
		t.Errorf("a missing table reads back as removed, got %v", read.state)
	}
}

func TestLookupTableWithoutAnAccount(t *testing.T) {
	_, url := newFakeLookupService(t)
	p := newLookupProtocol(t, url)
	// The provider is configured again, now without an account.
	t.Setenv("NEW_RELIC_ACCOUNT_ID", "")
	schemas, _ := p.server.GetProviderSchema(context.Background(), &tfprotov5.GetProviderSchemaRequest{})
	resp, err := p.server.ConfigureProvider(context.Background(), &tfprotov5.ConfigureProviderRequest{TerraformVersion: "1.8.5", Config: blankProviderConfig(t, schemas)})
	if err != nil || len(resp.Diagnostics) > 0 {
		t.Fatal(err, resp.Diagnostics)
	}
	config := lookupConfig(p, "orphan", unitCSV, nil)
	plan := p.plan(p.null(), config)
	applied := p.apply(p.null(), plan.planned, config)
	if len(applied.errors) != 1 || !strings.Contains(applied.errors[0], "No account") {
		t.Errorf("a table without any account is reported, got %v", applied.errors)
	}
}

func TestLookupTableUnavailableRegionOnlyAffectsTheResource(t *testing.T) {
	t.Setenv(lookupAPIURLEnvVar, "")
	t.Setenv("NEW_RELIC_API_KEY", "NRAK-test")
	t.Setenv("NEW_RELIC_ACCOUNT_ID", "42")
	t.Setenv("NEW_RELIC_REGION", "GOV")
	ctx := context.Background()
	server := providerserver.NewProtocol5(NewFrameworkProvider("test"))()
	schemas, _ := server.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	resp, err := server.ConfigureProvider(ctx, &tfprotov5.ConfigureProviderRequest{TerraformVersion: "1.8.5", Config: blankProviderConfig(t, schemas)})
	if err != nil || len(resp.Diagnostics) > 0 {
		t.Fatalf("a region without a lookup tables endpoint must not fail the provider: %v %v", err, resp.Diagnostics)
	}

	resType := schemas.ResourceSchemas["newrelic_lookup_table"].ValueType().(tftypes.Object)
	p := &lookupProtocol{t: t, server: server, resType: resType}
	config := lookupConfig(p, "gov", unitCSV, nil)
	plan := p.plan(p.null(), config)
	applied := p.apply(p.null(), plan.planned, config)
	if len(applied.errors) != 1 || !strings.Contains(applied.errors[0], "not available in the \"GOV\" region") {
		t.Errorf("the resource explains the region, got %v", applied.errors)
	}
}

func TestDescribeLookupError(t *testing.T) {
	for status, want := range map[int]string{401: "user API key", 403: "cannot access this account", 500: ""} {
		got := describeLookupError(&lookup.APIError{Method: "GET", Path: "/x", StatusCode: status, Message: "m"})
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

func TestLookupCSVValueSemanticEquality(t *testing.T) {
	ctx := context.Background()
	a := newLookupCSVValue(unitCSV)
	if eq, diags := a.StringSemanticEquals(ctx, newLookupCSVValue(unitSpreadsheet)); !eq || diags.HasError() {
		t.Errorf("the same table written differently is equal, eq=%v diags=%v", eq, diags)
	}
	if eq, _ := a.StringSemanticEquals(ctx, newLookupCSVValue("id,region\n1,us-east\n2,us-central\n")); eq {
		t.Error("a changed value is not equal")
	}
	if _, diags := a.StringSemanticEquals(ctx, lookupCSVType{}.ValueType(ctx).(lookupCSVValue).StringValue); !diags.HasError() {
		t.Error("comparing with another type of value is an error")
	}
}

// The settings may come from the provider block instead of the environment.
func TestLookupTableUsesTheProviderBlock(t *testing.T) {
	fake, url := newFakeLookupService(t)
	t.Setenv(lookupAPIURLEnvVar, url)
	for _, name := range []string{"NEW_RELIC_API_KEY", "NEW_RELIC_ACCOUNT_ID", "NEW_RELIC_REGION"} {
		t.Setenv(name, "")
	}

	ctx := context.Background()
	server := providerserver.NewProtocol5(NewFrameworkProvider("test"))()
	schemas, err := server.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	providerType := schemas.Provider.ValueType().(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attrType := range providerType.AttributeTypes {
		values[name] = tftypes.NewValue(attrType, nil)
	}
	values["api_key"] = tftypes.NewValue(tftypes.String, "NRAK-test")
	values["account_id"] = tftypes.NewValue(tftypes.Number, 99)
	values["region"] = tftypes.NewValue(tftypes.String, "EU")
	config, err := tfprotov5.NewDynamicValue(providerType, tftypes.NewValue(providerType, values))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.ConfigureProvider(ctx, &tfprotov5.ConfigureProviderRequest{TerraformVersion: "1.8.5", Config: &config})
	if err != nil || len(resp.Diagnostics) > 0 {
		t.Fatal(err, resp.Diagnostics)
	}

	p := &lookupProtocol{t: t, server: server, resType: schemas.ResourceSchemas["newrelic_lookup_table"].ValueType().(tftypes.Object)}
	state := p.create(lookupConfig(p, "from_block", unitCSV, nil))
	if id, _ := p.str(state, "id"); id != "99:from_block" {
		t.Errorf("id = %q, the account comes from the provider block", id)
	}
	if _, ok := fake.tables["99/from_block"]; !ok {
		t.Error("the table is created in the account of the provider block")
	}
}
