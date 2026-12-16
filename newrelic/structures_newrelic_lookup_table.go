package newrelic

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/newrelic/newrelic-client-go/v2/pkg/lookuptables"
)

// lookupTableModel is the state of a newrelic_lookup_table resource.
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

// setLookupTableComputed copies what the service decides about a table into the model.
func setLookupTableComputed(m *lookupTableModel, table *lookuptables.LookupTable) {
	m.GUID = types.StringValue(table.GUID)
	m.RowCount = types.Int64Value(int64(table.Rows))
	m.UpdatedAt = types.StringValue(table.UpdatedAt.UTC().Format(time.RFC3339))
}

func lookupTableID(accountID int, name string) string {
	return fmt.Sprintf("%d:%s", accountID, name)
}

// parseLookupTableID reads an import ID: `account_id:name`, or just `name` for a table in the
// account of the provider.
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
	switch {
	case lookuptables.IsUnauthorized(err):
		return err.Error() + "\n\nLookup tables need a user API key (it starts with NRAK-), not a license key or an ingest key."
	case lookuptables.IsForbidden(err):
		return err.Error() + "\n\nThe API key cannot access this account."
	case errors.Is(err, lookuptables.ErrNotAvailable):
		return err.Error()
	}
	return err.Error()
}
