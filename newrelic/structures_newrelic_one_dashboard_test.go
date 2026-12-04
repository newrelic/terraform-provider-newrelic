//go:build unit

package newrelic

import (
	"testing"

	"github.com/newrelic/newrelic-client-go/v2/pkg/dashboards"
	"github.com/newrelic/newrelic-client-go/v2/pkg/entities"
	"github.com/stretchr/testify/assert"
)

func TestExpandVariableNRQLQuery_DefaultsToProviderAccountID(t *testing.T) {
	providerAccountID := 12345

	// account_ids omitted (empty slice) — should default to provider account
	in := []interface{}{
		map[string]interface{}{
			"account_ids": []interface{}{},
			"query":       "FROM Transaction SELECT uniques(appName)",
		},
	}
	out := expandVariableNRQLQuery(in, providerAccountID)
	assert.Equal(t, []int{providerAccountID}, out.AccountIDs)
}

func TestExpandVariableNRQLQuery_ExplicitAccountIDs(t *testing.T) {
	providerAccountID := 12345

	in := []interface{}{
		map[string]interface{}{
			"account_ids": []interface{}{111, 222},
			"query":       "FROM Transaction SELECT uniques(appName)",
		},
	}
	out := expandVariableNRQLQuery(in, providerAccountID)
	assert.Equal(t, []int{111, 222}, out.AccountIDs)
}

// TestFlattenVariableNRQLQuery_AccountIDsNormalization covers the read-side
// normalization that prevents drift for a defaulted account_ids: when the user
// leaves account_ids empty, the upstream value equal to the provider account ID is
// written back as an empty list (matching the empty config), while any other upstream
// value — or any explicitly configured value — is written through unchanged so real
// changes still surface as drift.
func TestFlattenVariableNRQLQuery_AccountIDsNormalization(t *testing.T) {
	const providerAccountID = 111111
	const subAccountID = 222222

	tests := []struct {
		name             string
		apiAccountIDs    []int
		configAccountIDs []interface{}
		wantAccountIDs   interface{}
	}{
		{
			name:             "empty config + upstream == provider default -> normalized to empty",
			apiAccountIDs:    []int{providerAccountID},
			configAccountIDs: nil,
			wantAccountIDs:   []int{},
		},
		{
			name:             "empty config + upstream differs (UI change) -> written through (drift)",
			apiAccountIDs:    []int{subAccountID},
			configAccountIDs: []interface{}{},
			wantAccountIDs:   []int{subAccountID},
		},
		{
			name:             "empty config + upstream has multiple accounts -> written through",
			apiAccountIDs:    []int{providerAccountID, subAccountID},
			configAccountIDs: nil,
			wantAccountIDs:   []int{providerAccountID, subAccountID},
		},
		{
			name:             "explicit config == provider default -> written through as-is",
			apiAccountIDs:    []int{providerAccountID},
			configAccountIDs: []interface{}{providerAccountID},
			wantAccountIDs:   []int{providerAccountID},
		},
		{
			name:             "explicit config sub-account -> written through",
			apiAccountIDs:    []int{subAccountID},
			configAccountIDs: []interface{}{subAccountID},
			wantAccountIDs:   []int{subAccountID},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := &entities.DashboardVariableNRQLQuery{
				AccountIDs: tt.apiAccountIDs,
				Query:      "FROM Transaction SELECT uniques(appName)",
			}
			out := flattenVariableNRQLQuery(in, tt.configAccountIDs, providerAccountID)
			assert.Len(t, out, 1)
			block := out[0].(map[string]interface{})
			assert.Equal(t, tt.wantAccountIDs, block["account_ids"])
		})
	}
}

func TestExpandDashboardBillboardThreshold(t *testing.T) {
	dashboard := entities.DashboardWidget{
		ID: "abcde",
		Visualization: entities.DashboardWidgetVisualization{
			ID: "viz.billboard",
		},
		RawConfiguration: []byte(`
		{
			"facet": {
				"showOtherSeries": false
			},
		 	"nrqlQueries": [
				{
					"accountId": 1606862,
					"query": "FROM Transaction SELECT average(duration) WHERE appName = 'WebPortal' "
				}
			],
			"platformOptions": {
				"ignoreTimeRange": false
			},
		  	"thresholds": [
				{
					"alertSeverity": "WARNING",
					"value": 1
				},
				{
					"alertSeverity": "CRITICAL",
					"value": 2
				}
		  	]
		}
		`),
	}
	widgetType, out := flattenDashboardWidget(&dashboard, "abcde")
	assert.Equal(t, "widget_billboard", widgetType)
	assert.Contains(t, out, "nrql_query")
	assert.Contains(t, out, "critical")
	assert.Contains(t, out, "warning")
	assert.Equal(t, out["critical"], "2")
	assert.Equal(t, out["warning"], "1")
}

func TestExpandDashboardBillboardThresholdNullValue(t *testing.T) {
	dashboard := entities.DashboardWidget{
		ID: "abcde",
		Visualization: entities.DashboardWidgetVisualization{
			ID: "viz.billboard",
		},
		RawConfiguration: []byte(`
		{
			"facet": {
				"showOtherSeries": false
			},
		 	"nrqlQueries": [
				{
					"accountId": 1606862,
					"query": "FROM Transaction SELECT average(duration) WHERE appName = 'WebPortal' "
				}
			],
			"platformOptions": {
				"ignoreTimeRange": false
			},
		  	"thresholds": [
				{
					"alertSeverity": "WARNING",
					"value": null
				},
				{
					"alertSeverity": "CRITICAL",
					"value": 2
				}
		  	]
		}
		`),
	}
	widgetType, out := flattenDashboardWidget(&dashboard, "abcde")
	assert.Equal(t, "widget_billboard", widgetType)
	assert.Contains(t, out, "nrql_query")
	assert.Contains(t, out, "critical")
	assert.NotContains(t, out, "warning")
	assert.Equal(t, out["critical"], "2")
}

func TestExpandDashboardWidgetFormulas_WithExpressionAndAlias(t *testing.T) {
	w := map[string]interface{}{
		"formulas": []interface{}{
			map[string]interface{}{
				"expression": "errors / requests * 100",
				"alias":      "error rate",
			},
		},
	}
	result := expandDashboardWidgetFormulas(w)
	assert.Len(t, result, 1)
	assert.Equal(t, "errors / requests * 100", result[0].Expression)
	assert.Equal(t, "error rate", result[0].Alias)
}

func TestExpandDashboardWidgetFormulas_WithoutAlias(t *testing.T) {
	w := map[string]interface{}{
		"formulas": []interface{}{
			map[string]interface{}{
				"expression": "a + b",
				"alias":      "",
			},
		},
	}
	result := expandDashboardWidgetFormulas(w)
	assert.Len(t, result, 1)
	assert.Equal(t, "a + b", result[0].Expression)
	assert.Equal(t, "", result[0].Alias)
}

func TestExpandDashboardWidgetFormulas_MultipleFormulas(t *testing.T) {
	w := map[string]interface{}{
		"formulas": []interface{}{
			map[string]interface{}{
				"expression": "a / b",
				"alias":      "ratio",
			},
			map[string]interface{}{
				"expression": "a + b",
				"alias":      "sum",
			},
		},
	}
	result := expandDashboardWidgetFormulas(w)
	assert.Len(t, result, 2)
	assert.Equal(t, "a / b", result[0].Expression)
	assert.Equal(t, "a + b", result[1].Expression)
}

func TestExpandDashboardWidgetFormulas_Empty(t *testing.T) {
	w := map[string]interface{}{
		"formulas": []interface{}{},
	}
	result := expandDashboardWidgetFormulas(w)
	assert.Nil(t, result)
}

func TestExpandDashboardWidgetFormulas_Missing(t *testing.T) {
	w := map[string]interface{}{}
	result := expandDashboardWidgetFormulas(w)
	assert.Nil(t, result)
}

func TestFlattenDashboardWidgetFormulas_WithItems(t *testing.T) {
	formulas := []*dashboards.DashboardWidgetFormula{
		{Expression: "errors / requests * 100", Alias: "error rate"},
		{Expression: "a + b", Alias: ""},
	}
	result := flattenDashboardWidgetFormulas(formulas)
	assert.Len(t, result, 2)
	m0 := result[0].(map[string]interface{})
	assert.Equal(t, "errors / requests * 100", m0["expression"])
	assert.Equal(t, "error rate", m0["alias"])
	m1 := result[1].(map[string]interface{})
	assert.Equal(t, "a + b", m1["expression"])
	assert.Equal(t, "", m1["alias"])
}

func TestFlattenDashboardWidgetFormulas_Empty(t *testing.T) {
	result := flattenDashboardWidgetFormulas([]*dashboards.DashboardWidgetFormula{})
	assert.Nil(t, result)
}

func TestFlattenDashboardWidgetFormulas_Nil(t *testing.T) {
	result := flattenDashboardWidgetFormulas(nil)
	assert.Nil(t, result)
}

func TestFlattenDashboardWidgetChartTypes_Basic(t *testing.T) {
	in := &dashboards.DashboardWidgetChartTypes{
		SeriesOverrides: []dashboards.DashboardWidgetChartTypesSeriesOverride{
			{SeriesName: "series1", ChartType: "area"},
			{SeriesName: "series2", ChartType: "line"},
		},
	}
	out := flattenDashboardWidgetChartTypes(in)
	list := out.([]interface{})
	assert.Len(t, list, 1)
	m := list[0].(map[string]interface{})
	overrides := m["series_overrides"].([]interface{})
	assert.Len(t, overrides, 2)
	first := overrides[0].(map[string]interface{})
	assert.Equal(t, "series1", first["series_name"])
	assert.Equal(t, "area", first["chart_type"])
}

func TestFlattenDashboardWidgetChartTypes_Nil(t *testing.T) {
	out := flattenDashboardWidgetChartTypes(nil)
	assert.Nil(t, out)
}

func TestFlattenDashboardWidgetHiddenColumns_Basic(t *testing.T) {
	in := []*dashboards.DashboardWidgetHiddenColumn{
		{ColumnName: "appName"},
		{ColumnName: "duration"},
	}
	out := flattenDashboardWidgetHiddenColumns(in)
	list := out.([]interface{})
	assert.Len(t, list, 2)
	assert.Equal(t, "appName", list[0].(map[string]interface{})["column_name"])
	assert.Equal(t, "duration", list[1].(map[string]interface{})["column_name"])
}

func TestFlattenDashboardWidgetHiddenColumns_Empty(t *testing.T) {
	out := flattenDashboardWidgetHiddenColumns([]*dashboards.DashboardWidgetHiddenColumn{})
	// empty input returns an empty (non-nil) slice — that is correct behavior
	list := out.([]interface{})
	assert.Empty(t, list)
}

func TestFlattenDashboardWidgetColors_WithColorPalette(t *testing.T) {
	in := &dashboards.DashboardWidgetColors{
		ColorPalette: "dynamic",
		SeriesOverrides: []dashboards.DashboardWidgetColorOverrides{
			{SeriesName: "series1", Color: "#ff0000"},
		},
	}
	out := flattenDashboardWidgetColors(in)
	list := out.([]interface{})
	assert.Len(t, list, 1)
	m := list[0].(map[string]interface{})
	assert.Equal(t, "dynamic", m["color_palette"])
}

func TestFlattenDashboardWidgetColorsTreemap_WithGroupColorMode(t *testing.T) {
	in := &dashboards.DashboardWidgetColors{
		GroupColorMode: "categorical",
	}
	out := flattenDashboardWidgetColorsTreemap(in)
	list := out.([]interface{})
	assert.Len(t, list, 1)
	m := list[0].(map[string]interface{})
	assert.Equal(t, "categorical", m["group_color_mode"])
}

func TestFlattenDashboardWidget_DescriptionAndLink(t *testing.T) {
	desc := "my description"
	linkURL := "https://example.com"
	dashboard := entities.DashboardWidget{
		ID:            "widget-1",
		Title:         "test widget",
		Description:   desc,
		Link:          &entities.DashboardWidgetLink{URL: linkURL},
		Visualization: entities.DashboardWidgetVisualization{ID: "viz.line"},
		RawConfiguration: []byte(`{
			"nrqlQueries": [{"accountId":12345,"query":"FROM Transaction SELECT 1 TIMESERIES"}],
			"platformOptions": {"ignoreTimeRange": false}
		}`),
	}
	widgetType, out := flattenDashboardWidget(&dashboard, "abcde")
	assert.Equal(t, "widget_line", widgetType)
	assert.Equal(t, desc, out["description"])
	assert.Equal(t, linkURL, out["link"])
}
