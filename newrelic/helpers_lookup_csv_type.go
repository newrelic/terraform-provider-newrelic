package newrelic

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/newrelic/terraform-provider-newrelic/v3/internal/lookupcsv"
)

// lookupCSVType is the type of the csv attribute of newrelic_lookup_table. It is a string whose
// values are compared by the table they hold.
//
// The lookup tables service stores the table it is given and returns it as CSV in its own
// formatting: LF line endings, quotes only where needed, a trailing newline, no byte-order mark.
// A file written by a spreadsheet (CRLF, a byte-order mark, quoted values) therefore reads back
// differently from how it was uploaded. Semantic equality tells the framework that such a read
// back is the value that was configured, so the configured text stays in state and Terraform
// reports no difference, while any change to a cell, a row or the column order is still reported.
type lookupCSVType struct {
	basetypes.StringType
}

var _ basetypes.StringTypable = lookupCSVType{}

func (t lookupCSVType) String() string {
	return "lookupCSVType"
}

func (t lookupCSVType) ValueType(context.Context) attr.Value {
	return lookupCSVValue{}
}

func (t lookupCSVType) Equal(o attr.Type) bool {
	other, ok := o.(lookupCSVType)
	if !ok {
		return false
	}
	return t.StringType.Equal(other.StringType)
}

func (t lookupCSVType) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return lookupCSVValue{StringValue: in}, nil
}

func (t lookupCSVType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	attrValue, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	stringValue, ok := attrValue.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T", attrValue)
	}
	stringValuable, diags := t.ValueFromString(ctx, stringValue)
	if diags.HasError() {
		return nil, fmt.Errorf("converting the string value: %v", diags)
	}
	return stringValuable, nil
}

// lookupCSVValue is a lookupCSVType value.
type lookupCSVValue struct {
	basetypes.StringValue
}

var _ basetypes.StringValuableWithSemanticEquals = lookupCSVValue{}

func newLookupCSVValue(csv string) lookupCSVValue {
	return lookupCSVValue{StringValue: basetypes.NewStringValue(csv)}
}

func (v lookupCSVValue) Type(context.Context) attr.Type {
	return lookupCSVType{}
}

func (v lookupCSVValue) Equal(o attr.Value) bool {
	other, ok := o.(lookupCSVValue)
	if !ok {
		return false
	}
	return v.StringValue.Equal(other.StringValue)
}

// StringSemanticEquals reports whether both values hold the same table.
func (v lookupCSVValue) StringSemanticEquals(_ context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	newValue, ok := newValuable.(lookupCSVValue)
	if !ok {
		diags.AddError(
			"Semantic equality check error",
			fmt.Sprintf("Expected value type %T but got value type %T. Please report this to the provider developers.", v, newValuable),
		)
		return false, diags
	}
	return lookupcsv.Equivalent(v.ValueString(), newValue.ValueString()), diags
}
