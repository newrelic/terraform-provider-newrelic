//go:build unit

package newrelic

import (
	"context"
	"testing"
)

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
