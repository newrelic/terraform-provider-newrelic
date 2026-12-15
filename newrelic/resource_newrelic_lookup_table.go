package newrelic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/newrelic/terraform-provider-newrelic/v3/internal/lookup"
)

// lookupTableNamePattern is what the lookup tables service accepts as a table name.
var lookupTableNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_:]{0,254}$`)

// lookupTableResource manages a table of the NRQL lookup tables service. It is the first resource
// of this provider written with the Plugin Framework.
type lookupTableResource struct {
	data *frameworkProviderData
}

var (
	_ resource.Resource                = &lookupTableResource{}
	_ resource.ResourceWithConfigure   = &lookupTableResource{}
	_ resource.ResourceWithImportState = &lookupTableResource{}
)

// NewLookupTableResource returns the newrelic_lookup_table resource.
func NewLookupTableResource() resource.Resource {
	return &lookupTableResource{}
}

type lookupTableModel struct {
	ID          types.String   `tfsdk:"id"`
	AccountID   types.Int64    `tfsdk:"account_id"`
	Name        types.String   `tfsdk:"name"`
	Description types.String   `tfsdk:"description"`
	CSV         lookupCSVValue `tfsdk:"csv"`
	GUID        types.String   `tfsdk:"guid"`
	RowCount    types.Int64    `tfsdk:"row_count"`
	UpdatedAt   types.String   `tfsdk:"updated_at"`
}

func (r *lookupTableResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_lookup_table"
}

func (r *lookupTableResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a lookup table, a CSV table that NRQL queries read with `lookup()`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the table, `account_id:name`.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"account_id": schema.Int64Attribute{
				Description: "The ID of the account that owns the table. Defaults to the account of the provider.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
					int64planmodifier.RequiresReplaceIfConfigured(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the table, as used in `lookup(name)`.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(lookupTableNamePattern, "must start with a letter and contain only letters, digits, `_` and `:`, up to 255 characters"),
				},
			},
			"description": schema.StringAttribute{
				Description: "A description of the table.",
				Optional:    true,
				Validators: []validator.String{
					lookupDescriptionValidator{},
				},
			},
			"csv": schema.StringAttribute{
				Description: "The content of the table as CSV: a header row followed by data rows.",
				Required:    true,
				CustomType:  lookupCSVType{},
				Validators: []validator.String{
					lookupCSVValidator{},
				},
			},
			"guid": schema.StringAttribute{
				Description: "The GUID of the table.",
				Computed:    true,
			},
			"row_count": schema.Int64Attribute{
				Description: "The number of data rows in the table.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "When the table was last updated, as an RFC 3339 timestamp.",
				Computed:    true,
			},
		},
	}
}

func (r *lookupTableResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// The provider is not configured yet while the configuration is only being validated.
	if req.ProviderData == nil {
		return
	}
	data, ok := req.ProviderData.(*frameworkProviderData)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *frameworkProviderData, got %T. Please report this to the provider developers.", req.ProviderData))
		return
	}
	r.data = data
}

// client returns the client of the lookup tables service, or reports why there is none.
func (r *lookupTableResource) client(diags *diag.Diagnostics) *lookup.Client {
	if r.data == nil {
		diags.AddError("The provider is not configured", "The newrelic provider must be configured before newrelic_lookup_table can be used.")
		return nil
	}
	client, err := r.data.LookupClient()
	if err != nil {
		diags.AddError("Lookup tables are not available", err.Error())
		return nil
	}
	return client
}

// accountID returns the account of a table: the configured one, or the provider's.
func (r *lookupTableResource) accountID(configured types.Int64, diags *diag.Diagnostics) (int, bool) {
	if !configured.IsNull() && !configured.IsUnknown() {
		return int(configured.ValueInt64()), true
	}
	if r.data != nil && r.data.AccountID != 0 {
		return r.data.AccountID, true
	}
	diags.AddError("No account to create the table in", "Set `account_id` on the resource, or `account_id` in the provider block (or the NEW_RELIC_ACCOUNT_ID environment variable).")
	return 0, false
}

func (r *lookupTableResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan lookupTableModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client := r.client(&resp.Diagnostics)
	accountID, ok := r.accountID(plan.AccountID, &resp.Diagnostics)
	if client == nil || !ok {
		return
	}
	table, err := lookup.Parse(plan.CSV.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("csv"), "Invalid lookup table CSV", err.Error())
		return
	}

	name := plan.Name.ValueString()
	meta, err := client.Create(ctx, accountID, name, table, stringPointer(plan.Description))
	if err != nil {
		if lookup.IsAlreadyExists(err) {
			resp.Diagnostics.AddError(
				"The lookup table already exists",
				fmt.Sprintf("Account %d already has a lookup table named %q. To manage it with Terraform, import it with `terraform import <address> %d:%s`, or choose another name.", accountID, name, accountID, name),
			)
			return
		}
		resp.Diagnostics.AddError("Error creating the lookup table", describeLookupError(err))
		return
	}

	plan.ID = types.StringValue(lookupTableID(accountID, name))
	plan.AccountID = types.Int64Value(int64(accountID))
	setLookupTableComputed(&plan, meta)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *lookupTableResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state lookupTableModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client := r.client(&resp.Diagnostics)
	if client == nil {
		return
	}
	accountID, name := int(state.AccountID.ValueInt64()), state.Name.ValueString()

	meta, err := client.GetMetadata(ctx, accountID, name)
	if lookup.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading the lookup table", describeLookupError(err))
		return
	}
	csv, err := client.GetCSV(ctx, accountID, name)
	if lookup.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading the content of the lookup table", describeLookupError(err))
		return
	}

	state.ID = types.StringValue(lookupTableID(accountID, name))
	// The service returns the table in its own formatting. The framework keeps the CSV that is
	// already in state when it holds the same table (see lookupCSVType), so only a real change of
	// content shows up as a difference.
	state.CSV = newLookupCSVValue(csv)
	state.Description = types.StringPointerValue(meta.Description)
	setLookupTableComputed(&state, meta)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *lookupTableResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state lookupTableModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client := r.client(&resp.Diagnostics)
	if client == nil {
		return
	}
	// The account and the name cannot change in place, so they are the ones in state.
	accountID, name := int(state.AccountID.ValueInt64()), state.Name.ValueString()
	table, err := lookup.Parse(plan.CSV.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("csv"), "Invalid lookup table CSV", err.Error())
		return
	}

	meta, err := client.Replace(ctx, accountID, name, table, stringPointer(plan.Description))
	if err != nil {
		if lookup.IsNotFound(err) {
			resp.Diagnostics.AddError(
				"The lookup table no longer exists",
				fmt.Sprintf("Lookup table %q in account %d was deleted outside of Terraform. Run `terraform apply` again to create it.", name, accountID),
			)
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error updating the lookup table", describeLookupError(err))
		return
	}

	plan.ID = state.ID
	plan.AccountID = state.AccountID
	setLookupTableComputed(&plan, meta)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *lookupTableResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state lookupTableModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client := r.client(&resp.Diagnostics)
	if client == nil {
		return
	}
	err := client.Delete(ctx, int(state.AccountID.ValueInt64()), state.Name.ValueString())
	if err != nil && !lookup.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting the lookup table", describeLookupError(err))
	}
}

// ImportState accepts `account_id:name`, or just `name` for a table in the provider's account.
// Table names cannot start with a digit, so the two forms cannot be confused.
func (r *lookupTableResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	accountID, name, ok := parseLookupTableID(req.ID, r.data)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected import ID",
			fmt.Sprintf("Expected `account_id:name` (or just `name` for a table in the account of the provider configuration), got %q.", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), lookupTableID(accountID, name))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("account_id"), int64(accountID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
}

func lookupTableID(accountID int, name string) string {
	return fmt.Sprintf("%d:%s", accountID, name)
}

func parseLookupTableID(id string, data *frameworkProviderData) (accountID int, name string, ok bool) {
	if account, rest, found := strings.Cut(id, ":"); found {
		if n, err := strconv.Atoi(account); err == nil && n > 0 && rest != "" {
			return n, rest, true
		}
	}
	// A bare name; a name never starts with a digit, so this cannot be a malformed `account_id:name`.
	if lookupTableNamePattern.MatchString(id) && data != nil && data.AccountID != 0 {
		return data.AccountID, id, true
	}
	return 0, "", false
}

func setLookupTableComputed(m *lookupTableModel, meta *lookup.Metadata) {
	m.GUID = types.StringValue(meta.GUID)
	m.RowCount = types.Int64Value(int64(meta.Rows))
	m.UpdatedAt = types.StringValue(meta.UpdatedAt.UTC().Format(time.RFC3339))
}

// stringPointer returns nil for a null or unknown string. A nil description is left out of the
// request, and the service then stores none.
func stringPointer(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

// describeLookupError turns an error of the lookup tables client into text for a diagnostic.
func describeLookupError(err error) string {
	var apiErr *lookup.APIError
	if !errors.As(err, &apiErr) {
		return err.Error()
	}
	switch apiErr.StatusCode {
	case http.StatusUnauthorized:
		return err.Error() + "\n\nLookup tables need a user API key (it starts with NRAK-), not a license key or an ingest key."
	case http.StatusForbidden:
		return err.Error() + "\n\nThe API key cannot access this account."
	}
	return err.Error()
}

// lookupCSVValidator checks at plan time what the service would reject at apply time.
type lookupCSVValidator struct{}

var _ validator.String = lookupCSVValidator{}

func (lookupCSVValidator) Description(context.Context) string {
	return "must be well-formed CSV with a header row, at least 2 columns and 1 data row, within the lookup tables limits"
}

func (v lookupCSVValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (lookupCSVValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := lookup.Parse(req.ConfigValue.ValueString()); err != nil {
		// The CSV itself is left out of the message: it can be large, and it can hold data.
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid lookup table CSV", err.Error())
	}
}

// lookupDescriptionValidator limits a description to what the service accepts. The service counts
// UTF-16 code units, so the framework's own length validators, which count bytes or characters,
// would accept descriptions it rejects and reject ones it accepts.
type lookupDescriptionValidator struct{}

var _ validator.String = lookupDescriptionValidator{}

func (lookupDescriptionValidator) Description(context.Context) string {
	return fmt.Sprintf("must be at most %d characters", lookup.MaxDescriptionLength)
}

func (v lookupDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (lookupDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if n := lookup.UTF16Len(req.ConfigValue.ValueString()); n > lookup.MaxDescriptionLength {
		resp.Diagnostics.AddAttributeError(req.Path, "Description too long",
			fmt.Sprintf("The description is %d characters long; the limit is %d. A character outside the Basic Multilingual Plane, such as an emoji, counts as two.", n, lookup.MaxDescriptionLength))
	}
}
