//go:build unit

package newrelic

import (
	"testing"

	"github.com/newrelic/newrelic-client-go/v2/pkg/common"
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

// TestFlattenDashboardWidgetColorsTreemap_PreservesBaseFields verifies that the treemap flatten
// delegates to the base colors flatten correctly, so base fields (color, series_overrides,
// color_palette) are not silently dropped when group_color_mode is also set.
func TestFlattenDashboardWidgetColorsTreemap_PreservesBaseFields(t *testing.T) {
	in := &dashboards.DashboardWidgetColors{
		Color:          "#aabbcc",
		ColorPalette:   "sequentialBlue",
		GroupColorMode: "sequential",
		SeriesOverrides: []dashboards.DashboardWidgetColorOverrides{
			{SeriesName: "s1", Color: "#111111"},
		},
	}
	out := flattenDashboardWidgetColorsTreemap(in)
	list := out.([]interface{})
	assert.Len(t, list, 1)
	m := list[0].(map[string]interface{})
	assert.Equal(t, "#aabbcc", m["color"])
	assert.Equal(t, "sequentialBlue", m["color_palette"])
	assert.Equal(t, "sequential", m["group_color_mode"])
	overrides := m["series_overrides"].([]interface{})
	assert.Len(t, overrides, 1)
	assert.Equal(t, "s1", overrides[0].(map[string]interface{})["series_name"])
}

// TestExpandDashboardWidgetColorsTreemapInput_RoundTrip verifies expand picks up
// group_color_mode alongside the base fields (color, series_overrides, color_palette).
func TestExpandDashboardWidgetColorsTreemapInput_RoundTrip(t *testing.T) {
	w := map[string]interface{}{
		"colors": []interface{}{
			map[string]interface{}{
				"color":            "#ffffff",
				"color_palette":    "dynamic",
				"group_color_mode": "categorical",
				"series_overrides": []interface{}{
					map[string]interface{}{"series_name": "Alpha", "color": "#ff0000"},
				},
			},
		},
	}
	cfg := expandDashboardWidgetColorsTreemapInput(w, dashboards.RawConfiguration{})
	assert.NotNil(t, cfg.Colors)
	assert.Equal(t, "#ffffff", cfg.Colors.Color)
	assert.Equal(t, "dynamic", cfg.Colors.ColorPalette)
	assert.Equal(t, "categorical", cfg.Colors.GroupColorMode)
	assert.Len(t, cfg.Colors.SeriesOverrides, 1)
	assert.Equal(t, "Alpha", cfg.Colors.SeriesOverrides[0].SeriesName)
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

// TestFlattenDashboardWidgetChartTypes_Empty verifies that an empty ChartTypes struct
// (non-nil pointer but no series overrides) returns nil, preventing a meaningless block
// from being written to state and causing drift on the next plan.
func TestFlattenDashboardWidgetChartTypes_Empty(t *testing.T) {
	in := &dashboards.DashboardWidgetChartTypes{SeriesOverrides: nil}
	out := flattenDashboardWidgetChartTypes(in)
	assert.Nil(t, out)
}

// TestFlattenDashboardWidget_ChartTypes_Area verifies that chart_types is correctly
// flattened for widget_area widgets (viz.area visualization).
func TestFlattenDashboardWidget_ChartTypes_Area(t *testing.T) {
	widget := entities.DashboardWidget{
		ID:            "area-1",
		Title:         "area widget",
		Visualization: entities.DashboardWidgetVisualization{ID: "viz.area"},
		RawConfiguration: []byte(`{
			"nrqlQueries": [{"accountId":12345,"query":"FROM Transaction SELECT count(*) TIMESERIES"}],
			"chartTypes": {"seriesOverrides": [{"seriesName": "Transaction", "chartType": "line"}]}
		}`),
	}
	widgetType, out := flattenDashboardWidget(&widget, "page-guid-area")
	assert.Equal(t, "widget_area", widgetType)
	chartTypes, ok := out["chart_types"]
	assert.True(t, ok, "chart_types should be present in widget_area flatten output")
	list := chartTypes.([]interface{})
	assert.Len(t, list, 1)
	m := list[0].(map[string]interface{})
	overrides := m["series_overrides"].([]interface{})
	assert.Len(t, overrides, 1)
	first := overrides[0].(map[string]interface{})
	assert.Equal(t, "Transaction", first["series_name"])
	assert.Equal(t, "line", first["chart_type"])
}

// TestFlattenDashboardWidget_ChartTypes_StackedBar verifies that chart_types is correctly
// flattened for widget_stacked_bar widgets (viz.stacked-bar visualization).
func TestFlattenDashboardWidget_ChartTypes_StackedBar(t *testing.T) {
	widget := entities.DashboardWidget{
		ID:            "stacked-bar-1",
		Title:         "stacked bar widget",
		Visualization: entities.DashboardWidgetVisualization{ID: "viz.stacked-bar"},
		RawConfiguration: []byte(`{
			"nrqlQueries": [{"accountId":12345,"query":"FROM Transaction SELECT count(*) FACET appName TIMESERIES"}],
			"chartTypes": {"seriesOverrides": [{"seriesName": "web", "chartType": "area"}, {"seriesName": "non-web", "chartType": "line"}]}
		}`),
	}
	widgetType, out := flattenDashboardWidget(&widget, "page-guid-stackedbar")
	assert.Equal(t, "widget_stacked_bar", widgetType)
	chartTypes, ok := out["chart_types"]
	assert.True(t, ok, "chart_types should be present in widget_stacked_bar flatten output")
	list := chartTypes.([]interface{})
	assert.Len(t, list, 1)
	m := list[0].(map[string]interface{})
	overrides := m["series_overrides"].([]interface{})
	assert.Len(t, overrides, 2)
	first := overrides[0].(map[string]interface{})
	assert.Equal(t, "web", first["series_name"])
	assert.Equal(t, "area", first["chart_type"])
}

// TestFlattenDashboardWidget_ChartTypes_NotPresentOnOtherWidgets verifies that chart_types
// is NOT written into state for widget types that don't support it (e.g. widget_bar).
func TestFlattenDashboardWidget_ChartTypes_NotPresentOnOtherWidgets(t *testing.T) {
	// widget_bar has viz.bar — chart_types is not in its schema; even if the API
	// somehow returned chartTypes, flatten must not write it (the global section
	// was the bug; this test guards against regression).
	widget := entities.DashboardWidget{
		ID:            "bar-1",
		Title:         "bar widget",
		Visualization: entities.DashboardWidgetVisualization{ID: "viz.bar"},
		RawConfiguration: []byte(`{
			"nrqlQueries": [{"accountId":12345,"query":"FROM Transaction SELECT count(*) FACET appName"}]
		}`),
	}
	widgetType, out := flattenDashboardWidget(&widget, "page-guid-bar")
	assert.Equal(t, "widget_bar", widgetType)
	_, chartTypesPresent := out["chart_types"]
	assert.False(t, chartTypesPresent, "chart_types must not be set on widget_bar")
	_, hiddenColumnsPresent := out["hidden_columns"]
	assert.False(t, hiddenColumnsPresent, "hidden_columns must not be set on widget_bar")
}

// TestFlattenDashboardWidget_HiddenColumns_Table verifies that hidden_columns is correctly
// flattened for widget_table (viz.table) and NOT for other widget types.
func TestFlattenDashboardWidget_HiddenColumns_Table(t *testing.T) {
	widget := entities.DashboardWidget{
		ID:            "table-1",
		Title:         "table widget",
		Visualization: entities.DashboardWidgetVisualization{ID: "viz.table"},
		RawConfiguration: []byte(`{
			"nrqlQueries": [{"accountId":12345,"query":"FROM Transaction SELECT appName, duration LIMIT 100"}],
			"hiddenColumns": [{"columnName": "appName"}, {"columnName": "duration"}]
		}`),
	}
	widgetType, out := flattenDashboardWidget(&widget, "page-guid-table")
	assert.Equal(t, "widget_table", widgetType)
	hidden, ok := out["hidden_columns"]
	assert.True(t, ok, "hidden_columns should be present in widget_table flatten output")
	list := hidden.([]interface{})
	assert.Len(t, list, 2)
	assert.Equal(t, "appName", list[0].(map[string]interface{})["column_name"])
	assert.Equal(t, "duration", list[1].(map[string]interface{})["column_name"])
}

// TestExpandDashboardWidgetChartTypes_Area verifies that expandDashboardWidgetChartTypes
// correctly reads chart_types from an area widget config map.
func TestExpandDashboardWidgetChartTypes_Area(t *testing.T) {
	w := map[string]interface{}{
		"chart_types": []interface{}{
			map[string]interface{}{
				"series_overrides": []interface{}{
					map[string]interface{}{"series_name": "Series A", "chart_type": "line"},
				},
			},
		},
	}
	result := expandDashboardWidgetChartTypes(w, "chart_types")
	assert.NotNil(t, result)
	assert.Len(t, result.SeriesOverrides, 1)
	assert.Equal(t, "Series A", result.SeriesOverrides[0].SeriesName)
	assert.Equal(t, "line", result.SeriesOverrides[0].ChartType)
}

// TestExpandDashboardWidgetChartTypes_StackedBar verifies expand for stacked_bar
// with multiple series overrides.
func TestExpandDashboardWidgetChartTypes_StackedBar(t *testing.T) {
	w := map[string]interface{}{
		"chart_types": []interface{}{
			map[string]interface{}{
				"series_overrides": []interface{}{
					map[string]interface{}{"series_name": "Alpha", "chart_type": "area"},
					map[string]interface{}{"series_name": "Beta", "chart_type": "line"},
				},
			},
		},
		"unstable_chart_types": []interface{}{},
	}
	result := expandDashboardWidgetChartTypes(w, "chart_types")
	assert.NotNil(t, result)
	assert.Len(t, result.SeriesOverrides, 2)
	assert.Equal(t, "Alpha", result.SeriesOverrides[0].SeriesName)

	// unstable_chart_types absent/empty should return nil
	resultUnstable := expandDashboardWidgetChartTypes(w, "unstable_chart_types")
	assert.Nil(t, resultUnstable)
}

// TestFlattenDashboardPage_SortsWidgetsByRowColumn verifies that flattenDashboardPage
// returns widgets within each type bucket sorted by row then column, regardless of
// the order the API returns them. This ensures Terraform state order is stable and
// matches what the API returns, preventing perpetual plan drift when same-type widgets
// are written out-of-order in HCL.
func TestFlattenDashboardPage_SortsWidgetsByRowColumn(t *testing.T) {
	pageGUID := common.EntityGUID("test-page-guid")

	// Two widget_billboard entries deliberately out of ascending row order:
	// billboard-A is at row=3, billboard-B is at row=1.
	// After flatten the state should have B first (row=1) then A (row=3).
	pages := []entities.DashboardPage{
		{
			GUID: pageGUID,
			Name: "Test Page",
			Widgets: []entities.DashboardWidget{
				{
					ID:            "widget-billboard-A",
					Title:         "Billboard A",
					Layout:        entities.DashboardWidgetLayout{Row: 3, Column: 1, Height: 3, Width: 4},
					Visualization: entities.DashboardWidgetVisualization{ID: "viz.billboard"},
				},
				{
					ID:            "widget-billboard-B",
					Title:         "Billboard B",
					Layout:        entities.DashboardWidgetLayout{Row: 1, Column: 1, Height: 3, Width: 4},
					Visualization: entities.DashboardWidgetVisualization{ID: "viz.billboard"},
				},
				{
					ID:            "widget-line-C",
					Title:         "Line C",
					Layout:        entities.DashboardWidgetLayout{Row: 2, Column: 1, Height: 3, Width: 4},
					Visualization: entities.DashboardWidgetVisualization{ID: "viz.line"},
				},
			},
		},
	}

	result := flattenDashboardPage(&pages)
	assert.Len(t, result, 1)

	page := result[0].(map[string]interface{})

	billboards := page["widget_billboard"].([]interface{})
	assert.Len(t, billboards, 2)
	bb0 := billboards[0].(map[string]interface{})
	bb1 := billboards[1].(map[string]interface{})
	assert.Equal(t, 1, bb0["row"], "billboard[0] should be at row=1 (widget-B)")
	assert.Equal(t, "widget-billboard-B", bb0["id"])
	assert.Equal(t, 3, bb1["row"], "billboard[1] should be at row=3 (widget-A)")
	assert.Equal(t, "widget-billboard-A", bb1["id"])

	lines := page["widget_line"].([]interface{})
	assert.Len(t, lines, 1)
	assert.Equal(t, 2, lines[0].(map[string]interface{})["row"])
}

// TestFlattenDashboardPage_SameTiebreakByColumn verifies that when two same-type
// widgets share the same row, they are sorted by column ascending.
func TestFlattenDashboardPage_SameTiebreakByColumn(t *testing.T) {
	pageGUID := common.EntityGUID("test-page-guid-2")

	pages := []entities.DashboardPage{
		{
			GUID: pageGUID,
			Name: "Test Page",
			Widgets: []entities.DashboardWidget{
				{
					ID:            "bar-right",
					Title:         "Bar Right",
					Layout:        entities.DashboardWidgetLayout{Row: 1, Column: 7, Height: 3, Width: 5},
					Visualization: entities.DashboardWidgetVisualization{ID: "viz.bar"},
				},
				{
					ID:            "bar-left",
					Title:         "Bar Left",
					Layout:        entities.DashboardWidgetLayout{Row: 1, Column: 1, Height: 3, Width: 6},
					Visualization: entities.DashboardWidgetVisualization{ID: "viz.bar"},
				},
			},
		},
	}

	result := flattenDashboardPage(&pages)
	page := result[0].(map[string]interface{})
	bars := page["widget_bar"].([]interface{})
	assert.Len(t, bars, 2)
	assert.Equal(t, 1, bars[0].(map[string]interface{})["column"], "bar[0] should be at column=1")
	assert.Equal(t, "bar-left", bars[0].(map[string]interface{})["id"])
	assert.Equal(t, 7, bars[1].(map[string]interface{})["column"], "bar[1] should be at column=7")
	assert.Equal(t, "bar-right", bars[1].(map[string]interface{})["id"])
}

// TestFlattenDashboardPage_AlreadySorted verifies that an already-sorted widget list
// is unchanged by the sort (idempotency).
func TestFlattenDashboardPage_AlreadySorted(t *testing.T) {
	pageGUID := common.EntityGUID("test-page-guid-3")

	pages := []entities.DashboardPage{
		{
			GUID: pageGUID,
			Name: "Test Page",
			Widgets: []entities.DashboardWidget{
				{
					ID:            "line-1",
					Title:         "Line 1",
					Layout:        entities.DashboardWidgetLayout{Row: 1, Column: 1, Height: 3, Width: 6},
					Visualization: entities.DashboardWidgetVisualization{ID: "viz.line"},
				},
				{
					ID:            "line-2",
					Title:         "Line 2",
					Layout:        entities.DashboardWidgetLayout{Row: 2, Column: 1, Height: 3, Width: 6},
					Visualization: entities.DashboardWidgetVisualization{ID: "viz.line"},
				},
			},
		},
	}

	result := flattenDashboardPage(&pages)
	page := result[0].(map[string]interface{})
	lines := page["widget_line"].([]interface{})
	assert.Len(t, lines, 2)
	assert.Equal(t, "line-1", lines[0].(map[string]interface{})["id"])
	assert.Equal(t, "line-2", lines[1].(map[string]interface{})["id"])
}

// TestFlattenDashboardWidget_YAxisLeftScale_LineOnly verifies that y_axis_left_scale
// is only written into state for viz.line and not for other widget types.
func TestFlattenDashboardWidget_YAxisLeftScale_LineOnly(t *testing.T) {
	// For viz.line, y_axis_left_scale should be present when the API returns it.
	lineWidget := entities.DashboardWidget{
		ID:            "line-1",
		Title:         "line widget",
		Visualization: entities.DashboardWidgetVisualization{ID: "viz.line"},
		RawConfiguration: []byte(`{
			"nrqlQueries": [{"accountId":12345,"query":"FROM Transaction SELECT count(*) TIMESERIES"}],
			"yAxisLeft": {"scale": "logarithmic"}
		}`),
	}
	_, lineOut := flattenDashboardWidget(&lineWidget, "page-guid-line")
	assert.Equal(t, "logarithmic", lineOut["y_axis_left_scale"], "y_axis_left_scale should be present for viz.line")

	// For viz.area, y_axis_left_scale must NOT be in the output map (the attribute
	// is not in widget_area's schema; writing it would cause a state schema error).
	areaWidget := entities.DashboardWidget{
		ID:            "area-2",
		Title:         "area widget",
		Visualization: entities.DashboardWidgetVisualization{ID: "viz.area"},
		RawConfiguration: []byte(`{
			"nrqlQueries": [{"accountId":12345,"query":"FROM Transaction SELECT count(*) TIMESERIES"}],
			"yAxisLeft": {"scale": "logarithmic"}
		}`),
	}
	_, areaOut := flattenDashboardWidget(&areaWidget, "page-guid-area2")
	_, scalePresent := areaOut["y_axis_left_scale"]
	assert.False(t, scalePresent, "y_axis_left_scale must not be set on widget_area")
}

// TestExpandDashboardWidgetInput_RowZeroClampedToOne verifies that a row=0 value
// is clamped to row=1 before being sent to the API, preventing perpetual drift
// caused by the API normalising row=0 to row=1 and storing row=1 in state.
func TestExpandDashboardWidgetInput_RowZeroClampedToOne(t *testing.T) {
	w := map[string]interface{}{
		"id":     "",
		"row":    0,
		"column": 1,
		"height": 3,
		"width":  4,
		"title":  "test widget",
	}
	widget, _, err := expandDashboardWidgetInput(w, nil, "viz.billboard")
	assert.NoError(t, err)
	assert.Equal(t, 1, widget.Layout.Row, "row=0 must be clamped to row=1")
}

// TestExpandDashboardWidgetInput_PositiveRowUnchanged verifies that a valid
// positive row value is passed through without modification.
func TestExpandDashboardWidgetInput_PositiveRowUnchanged(t *testing.T) {
	w := map[string]interface{}{
		"id":     "",
		"row":    5,
		"column": 3,
		"height": 3,
		"width":  4,
		"title":  "test widget",
	}
	widget, _, err := expandDashboardWidgetInput(w, nil, "viz.billboard")
	assert.NoError(t, err)
	assert.Equal(t, 5, widget.Layout.Row, "row must not be modified when positive")
}

// TestExpandDashboardWidgetInput_ColumnZeroClampedToOne verifies col=0 is clamped to 1.
func TestExpandDashboardWidgetInput_ColumnZeroClampedToOne(t *testing.T) {
	w := map[string]interface{}{
		"id": "", "row": 1, "column": 0, "height": 3, "width": 4, "title": "t",
	}
	widget, _, err := expandDashboardWidgetInput(w, nil, "viz.billboard")
	assert.NoError(t, err)
	assert.Equal(t, 1, widget.Layout.Column, "column=0 must be clamped to 1")
}

// TestExpandDashboardWidgetInput_ColumnNegativeClampedToOne verifies negative col is clamped to 1.
func TestExpandDashboardWidgetInput_ColumnNegativeClampedToOne(t *testing.T) {
	w := map[string]interface{}{
		"id": "", "row": 1, "column": -5, "height": 3, "width": 4, "title": "t",
	}
	widget, _, err := expandDashboardWidgetInput(w, nil, "viz.billboard")
	assert.NoError(t, err)
	assert.Equal(t, 1, widget.Layout.Column, "negative column must be clamped to 1")
}

// TestExpandDashboardWidgetInput_ColumnOverMaxClamped verifies col>12 is clamped to 12.
func TestExpandDashboardWidgetInput_ColumnOverMaxClamped(t *testing.T) {
	w := map[string]interface{}{
		"id": "", "row": 1, "column": 15, "height": 3, "width": 4, "title": "t",
	}
	widget, _, err := expandDashboardWidgetInput(w, nil, "viz.billboard")
	assert.NoError(t, err)
	assert.Equal(t, 12, widget.Layout.Column, "column=15 must be clamped to 12")
}

// TestExpandDashboardWidgetInput_WidthZeroClampedToOne verifies width=0 is clamped to 1.
func TestExpandDashboardWidgetInput_WidthZeroClampedToOne(t *testing.T) {
	w := map[string]interface{}{
		"id": "", "row": 1, "column": 1, "height": 3, "width": 0, "title": "t",
	}
	widget, _, err := expandDashboardWidgetInput(w, nil, "viz.billboard")
	assert.NoError(t, err)
	assert.Equal(t, 1, widget.Layout.Width, "width=0 must be clamped to 1")
}

// TestExpandDashboardWidgetInput_WidthOverMaxClamped verifies width>12 is clamped to 12.
func TestExpandDashboardWidgetInput_WidthOverMaxClamped(t *testing.T) {
	w := map[string]interface{}{
		"id": "", "row": 1, "column": 1, "height": 3, "width": 13, "title": "t",
	}
	widget, _, err := expandDashboardWidgetInput(w, nil, "viz.billboard")
	assert.NoError(t, err)
	assert.Equal(t, 12, widget.Layout.Width, "width=13 must be clamped to 12")
}

// TestExpandDashboardWidgetInput_HeightZeroClampedToOne verifies height=0 is clamped to 1.
func TestExpandDashboardWidgetInput_HeightZeroClampedToOne(t *testing.T) {
	w := map[string]interface{}{
		"id": "", "row": 1, "column": 1, "height": 0, "width": 4, "title": "t",
	}
	widget, _, err := expandDashboardWidgetInput(w, nil, "viz.billboard")
	assert.NoError(t, err)
	assert.Equal(t, 1, widget.Layout.Height, "height=0 must be clamped to 1")
}

// TestSuppressWidgetRowDrift verifies row DiffSuppressFunc behaviour.
func TestSuppressWidgetRowDrift(t *testing.T) {
	cases := []struct {
		old, new string
		want     bool
		desc     string
	}{
		{"1", "0", true, "row=0 normalises to 1 — suppress"},
		{"1", "-1", true, "negative row normalises to 1 — suppress"},
		{"1", "1", true, "row=1 unchanged — suppress (no diff)"},
		{"2", "2", true, "row=2 unchanged — suppress"},
		{"1", "2", false, "row 2→1 is a real change — don't suppress"},
		{"2", "1", false, "row 1→2 is a real change — don't suppress"},
		{"999", "999", true, "large row unchanged — suppress"},
		{"", "1", false, "empty old — don't suppress"},
	}
	for _, tc := range cases {
		got := suppressWidgetRowDrift("", tc.old, tc.new, nil)
		assert.Equal(t, tc.want, got, tc.desc)
	}
}

// TestSuppressWidgetColumnDrift verifies column DiffSuppressFunc behaviour.
func TestSuppressWidgetColumnDrift(t *testing.T) {
	cases := []struct {
		old, new string
		want     bool
		desc     string
	}{
		{"1", "0", true, "col=0 normalises to 1 — suppress"},
		{"1", "-3", true, "negative col normalises to 1 — suppress"},
		{"12", "15", true, "col=15 normalises to 12 — suppress"},
		{"12", "13", true, "col=13 normalises to 12 — suppress"},
		{"5", "5", true, "col=5 unchanged — suppress"},
		{"5", "6", false, "col change 6→5 is real — don't suppress"},
		{"1", "2", false, "col change 2→1 is real — don't suppress"},
	}
	for _, tc := range cases {
		got := suppressWidgetColumnDrift("", tc.old, tc.new, nil)
		assert.Equal(t, tc.want, got, tc.desc)
	}
}

// TestSuppressWidgetWidthDrift verifies width DiffSuppressFunc behaviour.
func TestSuppressWidgetWidthDrift(t *testing.T) {
	cases := []struct {
		old, new string
		want     bool
		desc     string
	}{
		{"1", "0", true, "width=0 normalises to 1 — suppress"},
		{"12", "13", true, "width=13 normalises to 12 — suppress"},
		{"4", "4", true, "width=4 unchanged — suppress"},
		{"4", "6", false, "width change 6→4 is real — don't suppress"},
	}
	for _, tc := range cases {
		got := suppressWidgetWidthDrift("", tc.old, tc.new, nil)
		assert.Equal(t, tc.want, got, tc.desc)
	}
}

// TestSuppressWidgetHeightDrift verifies height DiffSuppressFunc behaviour.
func TestSuppressWidgetHeightDrift(t *testing.T) {
	cases := []struct {
		old, new string
		want     bool
		desc     string
	}{
		{"1", "0", true, "height=0 normalises to 1 — suppress"},
		{"1", "-2", true, "negative height normalises to 1 — suppress"},
		{"3", "3", true, "height=3 unchanged — suppress"},
		{"3", "4", false, "height change 4→3 is real — don't suppress"},
	}
	for _, tc := range cases {
		got := suppressWidgetHeightDrift("", tc.old, tc.new, nil)
		assert.Equal(t, tc.want, got, tc.desc)
	}
}
