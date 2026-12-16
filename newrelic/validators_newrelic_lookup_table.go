package newrelic

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/newrelic/terraform-provider-newrelic/v3/internal/lookupcsv"
)

// lookupTableNamePattern is what the lookup tables service accepts as a table name.
var lookupTableNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_:]{0,254}$`)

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
	if _, err := lookupcsv.Parse(req.ConfigValue.ValueString()); err != nil {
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
	return fmt.Sprintf("must be at most %d characters", lookupcsv.MaxDescriptionLength)
}

func (v lookupDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (lookupDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if n := lookupcsv.UTF16Len(req.ConfigValue.ValueString()); n > lookupcsv.MaxDescriptionLength {
		resp.Diagnostics.AddAttributeError(req.Path, "Description too long",
			fmt.Sprintf("The description is %d characters long; the limit is %d. A character outside the Basic Multilingual Plane, such as an emoji, counts as two.", n, lookupcsv.MaxDescriptionLength))
	}
}
