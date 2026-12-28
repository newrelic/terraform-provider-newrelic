package newrelic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/newrelic/newrelic-client-go/v2/pkg/common"
	"github.com/newrelic/newrelic-client-go/v2/pkg/dashboards"
	"github.com/newrelic/newrelic-client-go/v2/pkg/entities"
	"github.com/newrelic/newrelic-client-go/v2/pkg/nrdb"
)

// Assemble the *dashboards.DashboardInput struct.
// Used by the newrelic_one_dashboard Create function.
func expandDashboardInput(d *schema.ResourceData, meta interface{}, dashboardNameCustom string) (*dashboards.DashboardInput, error) {
	var err error

	dash := dashboards.DashboardInput{}

	if dashboardNameCustom != "" {
		dash.Name = dashboardNameCustom
	} else {
		dash.Name = d.Get("name").(string)
	}

	dash.Pages, err = expandDashboardPageInput(d, d.Get("page").([]interface{}), meta)
	if err != nil {
		return nil, err
	}

	providerAccountID := meta.(map[string]interface{})["account_id"].(int)
	dash.Variables, err = expandDashboardVariablesInput(d.Get("variable").([]interface{}), providerAccountID)
	if err != nil {
		return nil, err
	}

	// Optional, with default
	perm := d.Get("permissions").(string)
	dash.Permissions = entities.DashboardPermissions(strings.ToUpper(perm))

	// Optional
	if e, ok := d.GetOk("description"); ok {
		dash.Description = e.(string)
	}

	return &dash, nil
}

func checkForNilElements(d []interface{}) bool {
	for _, item := range d {
		if item == nil {
			return true
		}
	}
	return false
}

func validateDashboardWidgetNRQLQueryAccountIDs(accountIDValue interface{}, key string) (warns []string, errs []error) {
	accountIDValueAsString := accountIDValue.(string)
	if _, err := strconv.Atoi(accountIDValueAsString); err == nil {
		return
	}

	// the following change would not make sense, as the existence of `jsonencode()` cannot be checked for, as the account IDs are already
	// unpacked into integers, when received by Terraform

	//if strings.Contains(accountIDValueAsString, "[") && strings.Contains(accountIDValueAsString, "]") && !strings.HasPrefix(accountIDValueAsString, "jsonencode(") {
	//	errs = append(errs, fmt.Errorf("%q contains an array declaration but is not JSON-encoded. Use `jsonencode()` to encode the array.", key))
	//	return
	//}

	var accountIDsUnpackedFromJSONString []int
	if err := json.Unmarshal([]byte(accountIDValueAsString), &accountIDsUnpackedFromJSONString); err == nil {
		if len(accountIDsUnpackedFromJSONString) == 1 {
			errs = append(
				errs,
				fmt.Errorf(
					"invalid input '%s': %q contains only one ID `jsonencode([%d])`. Use a single numeric ID instead of a list, %d",
					accountIDValueAsString,
					key,
					accountIDsUnpackedFromJSONString[0],
					accountIDsUnpackedFromJSONString[0],
				),
			)
			return
		}
		return
	}
	errs = append(
		errs,
		fmt.Errorf(
			"invalid input '%s': %q must be a single numeric ID or a JSON-encoded array of numeric IDs",
			accountIDValueAsString,
			key,
		),
	)
	return
}

func expandDashboardVariablesInput(variables []interface{}, providerAccountID int) ([]dashboards.DashboardVariableInput, error) {
	if len(variables) < 1 {
		return []dashboards.DashboardVariableInput{}, nil
	}

	expanded := make([]dashboards.DashboardVariableInput, len(variables))

	for i, val := range variables {
		var variable dashboards.DashboardVariableInput
		v := val.(map[string]interface{})

		if d, ok := v["default_values"].([]interface{}); ok && d != nil && len(d) > 0 {
			// Check if the slice is empty or contains only nil elements as we are receiving d as [<nil>] when an empty string is given
			hasNil := checkForNilElements(d)
			if len(d) > 0 && !hasNil {
				variable.DefaultValues = expandVariableDefaultValues(d)
			} else {
				return []dashboards.DashboardVariableInput{}, fmt.Errorf("default_values is an empty slice or contains only nil values")
			}
		}

		if m, ok := v["is_multi_selection"]; ok {
			variable.IsMultiSelection = m.(bool)
		}

		if i, ok := v["item"]; ok && len(i.([]interface{})) > 0 {
			variable.Items = expandVariableItems(i.([]interface{}))
		}

		if n, ok := v["name"]; ok {
			variable.Name = n.(string)
		}

		if q, ok := v["nrql_query"]; ok && len(q.([]interface{})) > 0 {
			variable.NRQLQuery = expandVariableNRQLQuery(q.([]interface{}), providerAccountID)
		}

		if r, ok := v["replacement_strategy"]; ok {
			variable.ReplacementStrategy = dashboards.DashboardVariableReplacementStrategy(strings.ToUpper(r.(string)))
		}

		if t, ok := v["title"]; ok {
			variable.Title = t.(string)
		}

		if ty, ok := v["type"]; ok {
			variable.Type = dashboards.DashboardVariableType(strings.ToUpper(ty.(string)))
		}

		if options, ok := v["options"]; ok && len(options.([]interface{})) > 0 {
			variable.Options = expandVariableOptions(options.([]interface{}))
		}

		expanded[i] = variable
	}
	return expanded, nil
}

func expandVariableDefaultValues(in []interface{}) *[]dashboards.DashboardVariableDefaultItemInput {
	out := make([]dashboards.DashboardVariableDefaultItemInput, len(in))

	for i, v := range in {
		cfg := v.(string)
		expanded := dashboards.DashboardVariableDefaultItemInput{Value: dashboards.DashboardVariableDefaultValueInput{String: cfg}}
		out[i] = expanded
	}

	return &out
}

func expandVariableItems(in []interface{}) []dashboards.DashboardVariableEnumItemInput {
	out := make([]dashboards.DashboardVariableEnumItemInput, len(in))

	for i, v := range in {
		cfg := v.(map[string]interface{})
		expanded := dashboards.DashboardVariableEnumItemInput{
			Title: cfg["title"].(string),
			Value: cfg["value"].(string),
		}
		out[i] = expanded
	}

	return out
}

func expandVariableNRQLQuery(in []interface{}, providerAccountID int) *dashboards.DashboardVariableNRQLQueryInput {
	var out dashboards.DashboardVariableNRQLQueryInput

	for _, v := range in {
		cfg := v.(map[string]interface{})
		accountIDs := expandVariableAccountIDs(cfg["account_ids"].([]interface{}))
		if len(accountIDs) == 0 {
			accountIDs = []int{providerAccountID}
		}
		out = dashboards.DashboardVariableNRQLQueryInput{
			AccountIDs: accountIDs,
			Query:      nrdb.NRQL(cfg["query"].(string)),
		}
	}

	return &out
}

func expandVariableAccountIDs(in []interface{}) []int {
	out := make([]int, len(in))

	for i := range out {
		out[i] = in[i].(int)
	}

	return out
}

// TODO: Reduce the cyclomatic complexity of this func
// nolint:gocyclo
func expandDashboardPageInput(d *schema.ResourceData, pages []interface{}, meta interface{}) ([]dashboards.DashboardPageInput, error) {
	if len(pages) < 1 {
		return []dashboards.DashboardPageInput{}, nil
	}

	expanded := make([]dashboards.DashboardPageInput, len(pages))

	for pageIndex, v := range pages {
		var page dashboards.DashboardPageInput
		p := v.(map[string]interface{})

		if name, ok := p["name"]; ok {
			page.Name = name.(string)
		} else {
			return nil, fmt.Errorf("name required for dashboard page")
		}

		if desc, ok := p["description"]; ok {
			page.Description = desc.(string)
		}

		// GUID exists for Update, null for new page
		if guid, ok := p["guid"]; ok {
			page.GUID = common.EntityGUID(guid.(string))
		}

		page.Widgets = []dashboards.DashboardWidgetInput{}
		// For each of the widget type, we need to expand them as well
		if widgets, ok := p["widget_area"]; ok {
			for widgetIndex, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.area")
				if err != nil {
					return nil, err
				}

				// Set tooltip
				rawConfiguration.Tooltip = expandDashboardWidgetConfigurationTooltipInput(d, pageIndex, widgetIndex, "widget_area")

				// Set chart styles (area supports lineInterpolation, gradient, pointTypes)
				rawConfiguration.ChartStyles = expandDashboardWidgetChartStylesFull(v.(map[string]interface{}))

				// Set chart types
				rawConfiguration.ChartTypes = expandDashboardWidgetChartTypes(v.(map[string]interface{}), "chart_types")
				rawConfiguration.UnstableChartTypes = expandDashboardWidgetChartTypes(v.(map[string]interface{}), "unstable_chart_types")

				// Set formulas (arithmetic operations)
				rawConfiguration.Formulas = expandDashboardWidgetFormulas(v.(map[string]interface{}))

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_bar"]; ok {
			for _, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.bar")
				if err != nil {
					return nil, err
				}

				// Set formulas (arithmetic operations)
				rawConfiguration.Formulas = expandDashboardWidgetFormulas(v.(map[string]interface{}))

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_billboard"]; ok {
			for widgetIndex, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.billboard")
				if err != nil {
					return nil, err
				}

				// Set thresholds
				rawConfiguration.Thresholds = expandDashboardBillboardWidgetConfigurationInput(d, v.(map[string]interface{}), meta, pageIndex, widgetIndex)
				// Set data formatting
				rawConfiguration.DataFormat = expandDashboardTableWidgetConfigDataFormatInput(v.(map[string]interface{}))
				// Set billboard settings
				rawConfiguration.BillboardSettings = expandDashboardWidgetConfigurationBillboardSettingsInput(d, pageIndex, widgetIndex)

				// Set chart styles (billboard supports line_interpolation + gradient; no line_widths/point_types)
				rawConfiguration.ChartStyles = expandDashboardWidgetChartStylesFull(v.(map[string]interface{}))

				// Set formulas (arithmetic operations)
				rawConfiguration.Formulas = expandDashboardWidgetFormulas(v.(map[string]interface{}))

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_bullet"]; ok {
			for _, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.bullet")
				if err != nil {
					return nil, err
				}

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_funnel"]; ok {
			for _, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.funnel")
				if err != nil {
					return nil, err
				}

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_heatmap"]; ok {
			for _, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.heatmap")
				if err != nil {
					return nil, err
				}

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_histogram"]; ok {
			for _, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.histogram")
				if err != nil {
					return nil, err
				}

				// Set chart styles (histogram supports line_interpolation + gradient; no line_widths/point_types)
				rawConfiguration.ChartStyles = expandDashboardWidgetChartStylesFull(v.(map[string]interface{}))

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_line"]; ok {
			for widgetIndex, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.line")
				if err != nil {
					return nil, err
				}

				// Set thresholds
				rawConfiguration.Thresholds = expandDashboardLineWidgetConfigurationThresholdInput(d, pageIndex, widgetIndex)

				// Set tooltip
				rawConfiguration.Tooltip = expandDashboardWidgetConfigurationTooltipInput(d, pageIndex, widgetIndex, "widget_line")

				// Set chart styles (line supports lineInterpolation, lineWidths, pointTypes)
				rawConfiguration.ChartStyles = expandDashboardWidgetChartStylesFull(v.(map[string]interface{}))

				// Set chart types
				rawConfiguration.ChartTypes = expandDashboardWidgetChartTypes(v.(map[string]interface{}), "chart_types")
				rawConfiguration.UnstableChartTypes = expandDashboardWidgetChartTypes(v.(map[string]interface{}), "unstable_chart_types")

				// Set formulas (arithmetic operations)
				rawConfiguration.Formulas = expandDashboardWidgetFormulas(v.(map[string]interface{}))

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_markdown"]; ok {
			for _, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.markdown")
				if err != nil {
					return nil, err
				}

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_pie"]; ok {
			for _, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.pie")
				if err != nil {
					return nil, err
				}

				// Set chart styles (pie supports line_interpolation + gradient; no line_widths/point_types)
				rawConfiguration.ChartStyles = expandDashboardWidgetChartStylesFull(v.(map[string]interface{}))

				// Set formulas (arithmetic operations)
				rawConfiguration.Formulas = expandDashboardWidgetFormulas(v.(map[string]interface{}))

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_table"]; ok {
			for widgetIndex, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.table")
				if err != nil {
					return nil, err
				}

				// Set thresholds
				rawConfiguration.Thresholds = expandDashboardTableWidgetConfigurationThresholdInput(d, pageIndex, widgetIndex)
				// Set initialSorting
				rawConfiguration.InitialSorting = expandDashboardTableWidgetConfigInitialSortingInput(v.(map[string]interface{}))
				// Set data formatting
				rawConfiguration.DataFormat = expandDashboardTableWidgetConfigDataFormatInput(v.(map[string]interface{}))
				// Set hidden columns
				rawConfiguration.HiddenColumns = expandDashboardWidgetHiddenColumns(v.(map[string]interface{}))

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_log_table"]; ok {
			for _, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "logger.log-table-widget")
				if err != nil {
					return nil, err
				}

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_json"]; ok {
			for _, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.json")
				if err != nil {
					return nil, err
				}

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_treemap"]; ok {
			for _, v := range widgets.([]interface{}) {
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.treemap")
				if err != nil {
					return nil, err
				}

				// treemap colors include group_color_mode which is not in the base colors schema.
				// Clear the base colors result and replace with the treemap-specific expansion.
				rawConfiguration.Colors = nil
				*rawConfiguration = expandDashboardWidgetColorsTreemapInput(v.(map[string]interface{}), *rawConfiguration)

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}
		if widgets, ok := p["widget_stacked_bar"]; ok {
			for widgetIndex, v := range widgets.([]interface{}) {
				// Get generic properties set
				widget, rawConfiguration, err := expandDashboardWidgetInput(v.(map[string]interface{}), meta, "viz.stacked-bar")
				if err != nil {
					return nil, err
				}

				// Set tooltip
				rawConfiguration.Tooltip = expandDashboardWidgetConfigurationTooltipInput(d, pageIndex, widgetIndex, "widget_stacked_bar")

				// Set chart styles (stacked_bar supports gradient and chartTypes; no lineWidths/pointTypes/lineInterpolation)
				rawConfiguration.ChartStyles = expandDashboardWidgetChartStylesFull(v.(map[string]interface{}))

				// Set chart types
				rawConfiguration.ChartTypes = expandDashboardWidgetChartTypes(v.(map[string]interface{}), "chart_types")
				rawConfiguration.UnstableChartTypes = expandDashboardWidgetChartTypes(v.(map[string]interface{}), "unstable_chart_types")

				// Set formulas (arithmetic operations)
				rawConfiguration.Formulas = expandDashboardWidgetFormulas(v.(map[string]interface{}))

				widget.RawConfiguration, err = json.Marshal(rawConfiguration)
				if err != nil {
					return nil, err
				}

				page.Widgets = append(page.Widgets, *widget)
			}
		}

		// Sort widgets by row then column before sending to the API.
		// The API returns widgets in this order, so pre-sorting prevents
		// layout surprises from API coordinate normalization.
		sort.Slice(page.Widgets, func(i, j int) bool {
			if page.Widgets[i].Layout.Row != page.Widgets[j].Layout.Row {
				return page.Widgets[i].Layout.Row < page.Widgets[j].Layout.Row
			}
			return page.Widgets[i].Layout.Column < page.Widgets[j].Layout.Column
		})

		expanded[pageIndex] = page
	}

	return expanded, nil
}

func expandDashboardBillboardWidgetConfigurationInput(d *schema.ResourceData, i map[string]interface{}, meta interface{}, pageIndex int, widgetIndex int) []dashboards.DashboardBillboardWidgetThresholdInput {
	// optional, order is important (API returns them sorted alpha)
	var thresholds = []dashboards.DashboardBillboardWidgetThresholdInput{}
	if data, ok := d.GetOk(fmt.Sprintf("page.%d.widget_billboard.%d.critical", pageIndex, widgetIndex)); ok {
		value := data.(string)
		if value != "" {
			floatValue, _ := strconv.ParseFloat(value, 64)
			thresholds = append(thresholds, dashboards.DashboardBillboardWidgetThresholdInput{
				AlertSeverity: entities.DashboardAlertSeverityTypes.CRITICAL,
				Value:         &floatValue,
			})
		} else {
			thresholds = append(thresholds, dashboards.DashboardBillboardWidgetThresholdInput{
				AlertSeverity: entities.DashboardAlertSeverityTypes.CRITICAL,
				Value:         nil,
			})
		}
	}

	if data, ok := d.GetOk(fmt.Sprintf("page.%d.widget_billboard.%d.warning", pageIndex, widgetIndex)); ok {
		value := data.(string)
		if value != "" {
			floatValue, _ := strconv.ParseFloat(value, 64)
			thresholds = append(thresholds, dashboards.DashboardBillboardWidgetThresholdInput{
				AlertSeverity: entities.DashboardAlertSeverityTypes.WARNING,
				Value:         &floatValue,
			})
		} else {
			thresholds = append(thresholds, dashboards.DashboardBillboardWidgetThresholdInput{
				AlertSeverity: entities.DashboardAlertSeverityTypes.WARNING,
				Value:         nil,
			})
		}
	}

	return thresholds
}

func expandDashboardLineWidgetConfigurationThresholdInput(d *schema.ResourceData, pageIndex int, widgetIndex int) dashboards.DashboardLineWidgetThresholdInput {
	// initialize a root object of the DashboardLineWidgetThresholdInput class, which is expected to include IsLabelVisible and Thresholds
	var lineWidgetThresholdsRoot dashboards.DashboardLineWidgetThresholdInput

	// check if 'is_label_visible' has been specified in the configuration of the 'widget_line' widget currently referenced
	// if so, assign the specified value of 'is_label_visible' to IsLabelVisible in the object created above

	lineWidget, lineWidgetOk := d.GetOk(fmt.Sprintf("page.%d.widget_line.%d", pageIndex, widgetIndex))
	if lineWidgetOk {
		lineWidgetAttributes := lineWidget.(map[string]interface{})
		isLabelVisible := lineWidgetAttributes["is_label_visible"]
		if isLabelVisible != nil {
			isLabelVisibleBoolean := isLabelVisible.(bool)
			lineWidgetThresholdsRoot.IsLabelVisible = &isLabelVisibleBoolean
		}
	}

	// initialize a list of 'DashboardLineWidgetThresholdThresholdInput', which would be populated with thresholds specified in the configuration
	// and eventually assigned to the 'Thresholds' attribute of the root object of 'DashboardLineWidgetThresholdInput' specified above

	var lineWidgetThresholdsToBeAdded []dashboards.DashboardLineWidgetThresholdThresholdInput

	// check if 'threshold' has been specified in the configuration of the 'widget_line' widget currently referenced
	// if so, continue with additional logic specified below to iterate through the configuration to find each
	// 'threshold' block specified and get values of attributes specified in each threshold to add to the object of DashboardLineWidgetThresholdThresholdInput

	lineWidgetThresholdsInInput, lineWidgetThresholdsInInputOk := d.GetOk(fmt.Sprintf("page.%d.widget_line.%d.threshold", pageIndex, widgetIndex))
	if lineWidgetThresholdsInInputOk {
		// convert the thresholds obtained into a list of interfaces, in order to fetch the number of threshold blocks specified
		// using the length of this list, "threshold" blocks in the 'widget_line' widget shall be iterated through to get values
		// specified in each threshold

		lineWidgetThresholdsInInputInterface := lineWidgetThresholdsInInput.([]interface{})
		for i := 0; i < len(lineWidgetThresholdsInInputInterface); i++ {
			lineWidgetThresholdInInputSingular, lineWidgetInputThresholdSingularOk := d.GetOk(fmt.Sprintf("page.%d.widget_line.%d.threshold.%d", pageIndex, widgetIndex, i))
			lineWidgetThresholdInInputSingularInterface := lineWidgetThresholdInInputSingular.(map[string]interface{})

			// initialize a DashboardLineWidgetThresholdThresholdInput object to which the values found in the current threshold shall
			// be assigned to respective attributes. Multiple such objects would land into the 'lineWidgetThresholdsToBeAdded' list specified above,
			// which shall eventually be assigned to the 'Thresholds' attribute of the root object of 'DashboardLineWidgetThresholdInput' specified above
			lineWidgetThresholdToBeAdded := dashboards.DashboardLineWidgetThresholdThresholdInput{}

			if lineWidgetInputThresholdSingularOk {
				// if the specified threshold exists, obtain values of attributes specified in the "threshold" block of line widgets
				// and assign them to respective attributes of the DashboardLineWidgetThresholdThresholdInput object

				if v, ok := lineWidgetThresholdInInputSingularInterface["from"]; ok {
					t := v.(string)
					lineWidgetThresholdToBeAdded.From = t
				}
				if v, ok := lineWidgetThresholdInInputSingularInterface["to"]; ok {
					t := v.(string)
					lineWidgetThresholdToBeAdded.To = t
				}
				if v, ok := lineWidgetThresholdInInputSingularInterface["name"]; ok {
					lineWidgetThresholdToBeAdded.Name = v.(string)
				}
				if v, ok := lineWidgetThresholdInInputSingularInterface["severity"]; ok {
					lineWidgetThresholdToBeAdded.Severity = dashboards.DashboardLineTableWidgetsAlertSeverity(v.(string))
				}

				// add the threshold to the list of thresholds to be added
				lineWidgetThresholdsToBeAdded = append(lineWidgetThresholdsToBeAdded, lineWidgetThresholdToBeAdded)
			}
		}
	}

	// assign the specified thresholds to 'Thresholds' in the root object created above
	lineWidgetThresholdsRoot.Thresholds = lineWidgetThresholdsToBeAdded

	return lineWidgetThresholdsRoot
}

func expandDashboardTableWidgetConfigInitialSortingInput(w map[string]interface{}) *dashboards.DashboardWidgetInitialSorting {
	var tableWidgetInitialSorting dashboards.DashboardWidgetInitialSorting

	if q, ok := w["initial_sorting"]; ok && len(q.([]interface{})) == 1 && q.([]interface{})[0] != nil {
		dashboardInitialSortingMap := q.([]interface{})[0].(map[string]interface{})

		if i, ok := dashboardInitialSortingMap["direction"]; ok {
			tableWidgetInitialSorting.Direction = i.(string)
		}

		if i, ok := dashboardInitialSortingMap["name"]; ok {
			tableWidgetInitialSorting.Name = i.(string)
		}
		return &tableWidgetInitialSorting
	}

	return nil
}

func expandDashboardTableWidgetConfigDataFormatInput(w map[string]interface{}) []*dashboards.DashboardWidgetDataFormat {
	var tableWidgetDataFormat []*dashboards.DashboardWidgetDataFormat
	if q, ok := w["data_format"]; ok {
		for _, v := range q.([]interface{}) {
			dashboardDatFormatMap := v.(map[string]interface{})

			var dataFormat dashboards.DashboardWidgetDataFormat

			if t, ok := dashboardDatFormatMap["type"]; ok {
				dataFormat.Type = t.(string)
			}

			if n, ok := dashboardDatFormatMap["name"]; ok {
				dataFormat.Name = n.(string)
			}

			if f, ok := dashboardDatFormatMap["format"]; ok {
				dataFormat.Format = f.(string)
			}

			if p, ok := dashboardDatFormatMap["precision"]; ok {
				dataFormat.Precision = p.(int)
			}

			tableWidgetDataFormat = append(tableWidgetDataFormat, &dataFormat)
		}
		return tableWidgetDataFormat
	}

	return nil
}

func expandDashboardTableWidgetConfigurationThresholdInput(d *schema.ResourceData, pageIndex int, widgetIndex int) []dashboards.DashboardTableWidgetThresholdInput {
	// initialize an object of []DashboardTableWidgetThresholdInput, which would include a list of tableWidgetThresholdsToBeAdded as specified
	// in the Terraform configuration, with the attribute "threshold" in table widgets
	var tableWidgetThresholdsToBeAdded []dashboards.DashboardTableWidgetThresholdInput

	// check if 'threshold' has been specified in the configuration of the 'widget_table' widget currently referenced
	// if so, continue with additional logic specified below to iterate through the configuration to find each
	// 'threshold' block specified and get values of attributes specified in each threshold to add to the object of DashboardTableWidgetThresholdInput

	tableWidgetThresholdsInInput, tableWidgetThresholdsInInputOk := d.GetOk(fmt.Sprintf("page.%d.widget_table.%d.threshold", pageIndex, widgetIndex))
	if tableWidgetThresholdsInInputOk {
		// convert the thresholds obtained into a list of interfaces, in order to fetch the number of threshold blocks specified
		// using the length of this list, "threshold" blocks in the 'widget_table' widget shall be iterated through to get values
		// specified in each threshold

		tableWidgetThresholdsInInputInterface := tableWidgetThresholdsInInput.([]interface{})
		for i := 0; i < len(tableWidgetThresholdsInInputInterface); i++ {
			tableWidgetThresholdInInputSingular, tableWidgetThresholdInInputSingularOk := d.GetOk(fmt.Sprintf("page.%d.widget_table.%d.threshold.%d", pageIndex, widgetIndex, i))
			tableWidgetThresholdInInputSingularInterface := tableWidgetThresholdInInputSingular.(map[string]interface{})

			// initialize a DashboardTableWidgetThresholdInput object to which the values found in the current threshold shall
			// be assigned to respective attributes. Multiple such objects would land into the 'tableWidgetThresholdsToBeAdded' list specified above

			tableWidgetThresholdToBeAdded := dashboards.DashboardTableWidgetThresholdInput{}
			if tableWidgetThresholdInInputSingularOk {
				// if the specified threshold exists, obtain values of attributes specified in the "threshold" block of table widgets
				// and assign them to respective attributes of the DashboardTableWidgetThresholdInput object

				if v, ok := tableWidgetThresholdInInputSingularInterface["from"]; ok {
					t := v.(string)
					tableWidgetThresholdToBeAdded.From = t
				}
				if v, ok := tableWidgetThresholdInInputSingularInterface["to"]; ok {
					t := v.(string)
					tableWidgetThresholdToBeAdded.To = t
				}
				if v, ok := tableWidgetThresholdInInputSingularInterface["column_name"]; ok {
					tableWidgetThresholdToBeAdded.ColumnName = v.(string)
				}
				if v, ok := tableWidgetThresholdInInputSingularInterface["severity"]; ok {
					tableWidgetThresholdToBeAdded.Severity = dashboards.DashboardLineTableWidgetsAlertSeverity(v.(string))
				}
				tableWidgetThresholdsToBeAdded = append(tableWidgetThresholdsToBeAdded, tableWidgetThresholdToBeAdded)
			}
		}
	}

	return tableWidgetThresholdsToBeAdded
}

// expandDashboardWidgetInput expands the common items in WidgetInput, but not the configuration
// which is specific to the widgets
func expandDashboardWidgetInput(w map[string]interface{}, meta interface{}, visualisation string) (*dashboards.DashboardWidgetInput, *dashboards.RawConfiguration, error) {
	var widget dashboards.DashboardWidgetInput
	var err error
	var cfg dashboards.RawConfiguration

	if i, ok := w["id"]; ok {
		widget.ID = i.(string)
	}
	if i, ok := w["column"]; ok {
		widget.Layout.Column = i.(int)
	}
	if i, ok := w["height"]; ok {
		widget.Layout.Height = i.(int)
	}
	if i, ok := w["row"]; ok {
		row := i.(int)
		if row < 1 {
			row = 1
		}
		widget.Layout.Row = row
	}
	if i, ok := w["width"]; ok {
		widget.Layout.Width = i.(int)
	}
	if i, ok := w["title"]; ok {
		widget.Title = i.(string)
	}
	if i, ok := w["description"]; ok {
		widget.Description = i.(string)
	}
	if i, ok := w["link"]; ok {
		if url := i.(string); url != "" {
			widget.Link = &dashboards.DashboardWidgetLinkInput{URL: url}
		}
	}

	if i, ok := w["linked_entity_guids"]; ok {
		widget.LinkedEntityGUIDs = expandLinkedEntityGUIDs(i.([]interface{}))
	}

	if q, ok := w["nrql_query"]; ok {
		cfg.NRQLQueries, err = expandDashboardWidgetNRQLQueryInput(q.([]interface{}), meta)
		if err != nil {
			return nil, nil, err
		}
	}

	if q, ok := w["legend_enabled"]; ok {
		var l dashboards.DashboardWidgetLegend
		qBool, _ := q.(bool)
		l.Enabled = &qBool
		if p, ok2 := w["legend_position"]; ok2 {
			l.Position = p.(string)
		}
		cfg.Legend = &l
	}
	if q, ok := w["facet_show_other_series"]; ok {
		var l dashboards.DashboardWidgetFacet
		l.ShowOtherSeries = q.(bool)
		cfg.Facet = &l
	}
	if q, ok := w["refresh_rate"]; ok {
		var l dashboards.DashboardWidgetRefreshRate

		// Acceptable values for refresh rate could be string such as "auto", or number such as 5000
		// If we try to send numerical values as string to NerdGraph eg: "5000", the refresh rate isn't reflected in the UI
		// Hence we need to convert numerical values from string type to int type
		if v, err := strconv.Atoi(q.(string)); err == nil {
			l.Frequency = v
		} else {
			l.Frequency = q.(string)
		}
		cfg.RefreshRate = &l
	}

	cfg = expandDashboardWidgetYAxisAttributesVizClassified(w, cfg, visualisation)
	cfg = expandDashboardWidgetNullValuesInput(w, cfg)
	cfg = expandDashboardWidgetColorsInput(w, cfg)
	cfg = expandDashboardWidgetUnitsInput(w, cfg)

	if l, ok := w["limit"]; ok {
		cfg.Limit = l.(float64)
	}

	var platformOptions = dashboards.RawConfigurationPlatformOptions{}

	if l, ok := w["ignore_time_range"]; ok {
		platformOptions.IgnoreTimeRange = l.(bool)
		cfg.PlatformOptions = &platformOptions
	}

	if t, ok := w["text"]; ok {
		if t.(string) != "" {
			cfg.Text = t.(string)
		}
	}

	widget.Visualization.ID = visualisation

	return &widget, &cfg, nil
}

func expandDashboardWidgetYAxisAttributesVizClassified(w map[string]interface{}, cfg dashboards.RawConfiguration, visualisation string) dashboards.RawConfiguration {
	if visualisation != "viz.line" {
		if q, ok := w["y_axis_left_min"]; ok {
			var l dashboards.DashboardWidgetYAxisLeft
			min := q.(float64)
			l.Min = &min
			if q, ok := w["y_axis_left_max"]; ok {
				l.Max = q.(float64)
			}
			cfg.YAxisLeft = &l
		}
	} else {
		lineWidgetYAxisLeft := expandDashboardWidgetYAxisLeft(w)
		cfg.YAxisLeft = &lineWidgetYAxisLeft

		lineWidgetYAxisRight := expandDashboardWidgetYAxisRight(w)
		if lineWidgetYAxisRight.Series != nil || lineWidgetYAxisRight.Zero != nil {
			cfg.YAxisRight = &lineWidgetYAxisRight
		}
	}
	return cfg
}

func expandDashboardWidgetYAxisLeft(w map[string]interface{}) dashboards.DashboardWidgetYAxisLeft {
	var l dashboards.DashboardWidgetYAxisLeft
	if q, ok := w["y_axis_left_scale"]; ok {
		if scale := q.(string); scale != "" {
			l.Scale = scale
		}
	}
	if q, ok := w["y_axis_left_zero"]; ok {
		yAxisZero := q.(bool)
		l.Zero = &yAxisZero
		if !yAxisZero {
			if yMin, okMin := w["y_axis_left_min"]; okMin {
				if yMin.(float64) != 0 {
					min := yMin.(float64)
					l.Min = &min
				}
			}
			if yMax, okMax := w["y_axis_left_max"]; okMax {
				if yMax.(float64) != 0 {
					l.Max = yMax.(float64)
				}
			}
		} else {
			if yMin, okMin := w["y_axis_left_min"]; okMin {
				min := yMin.(float64)
				l.Min = &min
				if yMax, okMax := w["y_axis_left_max"]; okMax {
					l.Max = yMax.(float64)
				}
			}
		}
	}

	return l
}

func expandDashboardWidgetYAxisRight(w map[string]interface{}) dashboards.DashboardWidgetYAxisRight {
	// create an object of 'DashboardWidgetYAxisRight', to which we would assign values of attributes associated with
	// 'y_axis_right' in the configuration of the line widget, and return from this function
	dashboardYAxisRightToBeAdded := dashboards.DashboardWidgetYAxisRight{}

	if q, ok := w["y_axis_right"]; ok && len(q.([]interface{})) > 0 {
		// if "y_axis_right" exists in the Terraform configuration and is not empty, proceed with the logic needed
		// to parse "y_axis_right_zero" and "y_axis_right_series", and assign them to respective attributes

		dashboardYAxisRightInInput := q.([]interface{})[0].(map[string]interface{})

		// if "y_axis_right_zero" exists in the map derived from "y_axis_right" (above), fetch the value assigned to
		// this and assign it to the attribute "Zero" of the 'DashboardWidgetYAxisRight' object
		if dashboardYAxisRightZeroInInput, dashboardYAxisRightZeroInInputOk := dashboardYAxisRightInInput["y_axis_right_zero"]; dashboardYAxisRightZeroInInputOk {
			dashboardYAxisRightZeroInInputBoolean := dashboardYAxisRightZeroInInput.(bool)
			dashboardYAxisRightToBeAdded.Zero = &dashboardYAxisRightZeroInInputBoolean
		}

		if yAxisRightScale, yAxisRightScaleOk := dashboardYAxisRightInInput["y_axis_right_scale"]; yAxisRightScaleOk {
			if scale := yAxisRightScale.(string); scale != "" {
				dashboardYAxisRightToBeAdded.Scale = scale
			}
		}

		// if "y_axis_right_series" exists in the map derived from "y_axis_right" (above), fetch the value assigned to
		// this (which is a list of strings) and marshal it accordingly into expected structures within 'DashboardWidgetYAxisRight'
		if dashboardYAxisRightSeriesInInput, dashboardYAxisRightSeriesInInputOk := dashboardYAxisRightInInput["y_axis_right_series"]; dashboardYAxisRightSeriesInInputOk {
			var dashboardYAxisRightSeriesToBeAdded []dashboards.DashboardWidgetYAxisRightSeries
			dashboardYAxisRightSeriesInInputAsList := dashboardYAxisRightSeriesInInput.(*schema.Set).List()
			for _, item := range dashboardYAxisRightSeriesInInputAsList {
				dashboardYAxisRightSeriesToBeAdded = append(
					dashboardYAxisRightSeriesToBeAdded,
					dashboards.DashboardWidgetYAxisRightSeries{
						Name: dashboards.DashboardWidgetYAxisRightSeriesName(item.(string)),
					},
				)
			}

			// eventually, assign the marshalled series from the above logic to the attribute "Series" of the 'DashboardWidgetYAxisRight' object
			dashboardYAxisRightToBeAdded.Series = dashboardYAxisRightSeriesToBeAdded
		}

		if dashboardYAxisRightToBeAdded.Zero != nil && *dashboardYAxisRightToBeAdded.Zero {
			if yMin, okMin := dashboardYAxisRightInInput["y_axis_right_min"]; okMin {
				if yMin.(float64) != 0 {
					min := yMin.(float64)
					dashboardYAxisRightToBeAdded.Min = &min
				}
			}
			if yMax, okMax := dashboardYAxisRightInInput["y_axis_right_max"]; okMax {
				if yMax.(float64) != 0 {
					dashboardYAxisRightToBeAdded.Max = yMax.(float64)
				}
			}
		} else {
			if yMin, okMin := dashboardYAxisRightInInput["y_axis_right_min"]; okMin {
				min := yMin.(float64)
				dashboardYAxisRightToBeAdded.Min = &min
				if yMax, okMax := dashboardYAxisRightInInput["y_axis_right_max"]; okMax {
					dashboardYAxisRightToBeAdded.Max = yMax.(float64)
				}
			}
		}

	}

	// return the 'DashboardWidgetYAxisRight' object into which the contents of "y_axis_right" in the Terraform configuration have been repackaged
	return dashboardYAxisRightToBeAdded
}
func expandDashboardWidgetUnitsInput(w map[string]interface{}, cfg dashboards.RawConfiguration) dashboards.RawConfiguration {
	if q, ok := w["units"]; ok {
		units := q.([]interface{})
		var n dashboards.DashboardWidgetUnits
		if len(units) > 0 {
			for _, y := range units {
				if y != nil {
					z := y.(map[string]interface{})
					if v, ok := z["unit"]; ok {
						n.Unit = v.(string)
					}
					if s, ok := z["series_overrides"]; ok {
						var seriesOverrides = s.([]interface{})
						n.SeriesOverrides = make([]dashboards.DashboardWidgetUnitOverrides, len(seriesOverrides))
						for i, v := range seriesOverrides {
							var t dashboards.DashboardWidgetUnitOverrides
							k := v.(map[string]interface{})
							if n, ok := k["unit"]; ok {
								t.Unit = n.(string)
							}
							if n, ok := k["series_name"]; ok {
								t.SeriesName = n.(string)
							}
							n.SeriesOverrides[i] = t
						}
					}
				}
			}
			cfg.Units = &n
		}
	}
	return cfg
}

func expandDashboardWidgetColorsInput(w map[string]interface{}, cfg dashboards.RawConfiguration) dashboards.RawConfiguration {
	if q, ok := w["colors"]; ok {
		colors := q.([]interface{})
		var n dashboards.DashboardWidgetColors
		if len(colors) > 0 {
			for _, y := range colors {
				if y != nil {
					z := y.(map[string]interface{})
					if v, ok := z["color"]; ok {
						n.Color = v.(string)
					}
					if s, ok := z["series_overrides"]; ok {
						var seriesOverrides = s.([]interface{})
						n.SeriesOverrides = make([]dashboards.DashboardWidgetColorOverrides, len(seriesOverrides))
						for i, v := range seriesOverrides {
							var t dashboards.DashboardWidgetColorOverrides
							k := v.(map[string]interface{})
							if n, ok := k["color"]; ok {
								t.Color = n.(string)
							}
							if n, ok := k["series_name"]; ok {
								t.SeriesName = n.(string)
							}
							n.SeriesOverrides[i] = t
						}
					}
					if v, ok := z["color_palette"]; ok {
						n.ColorPalette = v.(string)
					}
				}
			}
			cfg.Colors = &n
		}
	}
	return cfg
}

func expandDashboardWidgetNullValuesInput(w map[string]interface{}, cfg dashboards.RawConfiguration) dashboards.RawConfiguration {
	if q, ok := w["null_values"]; ok {
		nullValues := q.([]interface{})
		if len(nullValues) > 0 {
			var n dashboards.DashboardWidgetNullValues
			for _, y := range nullValues {
				if y != nil {
					z := y.(map[string]interface{})
					if v, ok := z["null_value"]; ok {
						n.NullValue = v.(string)
					}
					if s, ok := z["series_overrides"]; ok {
						var seriesOverrides = s.([]interface{})
						n.SeriesOverrides = make([]dashboards.DashboardWidgetNullValueOverrides, len(seriesOverrides))
						for i, v := range seriesOverrides {
							var t dashboards.DashboardWidgetNullValueOverrides
							k := v.(map[string]interface{})
							if n, ok := k["null_value"]; ok {
								t.NullValue = n.(string)
							}
							if n, ok := k["series_name"]; ok {
								t.SeriesName = n.(string)
							}
							n.SeriesOverrides[i] = t
						}

					}
				}
				cfg.NullValues = &n
			}

		}
	}
	return cfg
}

func expandDashboardWidgetColorsTreemapInput(w map[string]interface{}, cfg dashboards.RawConfiguration) dashboards.RawConfiguration {
	// Reuse the base expand (color, series_overrides, color_palette) then patch
	// group_color_mode, which is the only treemap-specific field.
	cfg = expandDashboardWidgetColorsInput(w, cfg)
	if cfg.Colors == nil {
		return cfg
	}
	if q, ok := w["colors"]; ok {
		for _, y := range q.([]interface{}) {
			if y == nil {
				continue
			}
			if v, ok := y.(map[string]interface{})["group_color_mode"]; ok {
				cfg.Colors.GroupColorMode = v.(string)
			}
		}
	}
	return cfg
}

func expandDashboardWidgetChartStylesFull(w map[string]interface{}) *dashboards.DashboardWidgetChartStyles {
	chartStylesInterface, ok := w["chart_styles"]
	if !ok {
		return nil
	}
	chartStylesList := chartStylesInterface.([]interface{})
	if len(chartStylesList) == 0 || chartStylesList[0] == nil {
		return nil
	}
	chartStylesMap := chartStylesList[0].(map[string]interface{})
	result := &dashboards.DashboardWidgetChartStyles{}
	hasContent := false

	if lineInterpolation, ok := chartStylesMap["line_interpolation"]; ok && lineInterpolation.(string) != "" {
		result.LineInterpolation = dashboards.DashboardLineInterpolationType(lineInterpolation.(string))
		hasContent = true
	}

	if gradientInterface, ok := chartStylesMap["gradient"]; ok {
		gradientList := gradientInterface.([]interface{})
		if len(gradientList) > 0 && gradientList[0] != nil {
			gradientMap := gradientList[0].(map[string]interface{})
			if enabled, ok := gradientMap["enabled"]; ok {
				result.Gradient = &dashboards.DashboardWidgetChartStylesGradient{Enabled: enabled.(bool)}
				hasContent = true
			}
		}
	}

	if lw := expandChartStylesLineWidths(chartStylesMap); lw != nil {
		result.LineWidths = lw
		hasContent = true
	}

	if pt := expandChartStylesPointTypes(chartStylesMap); pt != nil {
		result.PointTypes = pt
		hasContent = true
	}

	if hasContent {
		return result
	}
	return nil
}

func expandChartStylesLineWidths(m map[string]interface{}) *dashboards.DashboardWidgetChartStylesLineWidths {
	lwInterface, ok := m["line_widths"]
	if !ok {
		return nil
	}
	lwList := lwInterface.([]interface{})
	if len(lwList) == 0 || lwList[0] == nil {
		return nil
	}
	lwMap := lwList[0].(map[string]interface{})
	lw := &dashboards.DashboardWidgetChartStylesLineWidths{}
	if v, ok := lwMap["line_width"]; ok {
		lw.LineWidth = v.(float64)
	}
	if s, ok := lwMap["series_overrides"]; ok {
		for _, so := range s.([]interface{}) {
			if so == nil {
				continue
			}
			som := so.(map[string]interface{})
			override := dashboards.DashboardWidgetChartStylesLineWidthOverride{}
			if v, ok := som["series_name"]; ok {
				override.SeriesName = v.(string)
			}
			if v, ok := som["line_width"]; ok {
				override.LineWidth = v.(float64)
			}
			lw.SeriesOverrides = append(lw.SeriesOverrides, override)
		}
	}
	return lw
}

func expandChartStylesPointTypes(m map[string]interface{}) *dashboards.DashboardWidgetChartStylesPointTypes {
	ptInterface, ok := m["point_types"]
	if !ok {
		return nil
	}
	ptList := ptInterface.([]interface{})
	if len(ptList) == 0 || ptList[0] == nil {
		return nil
	}
	ptMap := ptList[0].(map[string]interface{})
	pt := &dashboards.DashboardWidgetChartStylesPointTypes{}
	if v, ok := ptMap["point_type"]; ok {
		pt.PointType = v.(string)
	}
	if s, ok := ptMap["series_overrides"]; ok {
		for _, so := range s.([]interface{}) {
			if so == nil {
				continue
			}
			som := so.(map[string]interface{})
			override := dashboards.DashboardWidgetChartStylesPointTypeOverride{}
			if v, ok := som["series_name"]; ok {
				override.SeriesName = v.(string)
			}
			if v, ok := som["point_type"]; ok {
				override.PointType = v.(string)
			}
			pt.SeriesOverrides = append(pt.SeriesOverrides, override)
		}
	}
	return pt
}

func expandDashboardWidgetChartTypes(w map[string]interface{}, key string) *dashboards.DashboardWidgetChartTypes {
	if v, ok := w[key]; ok {
		list := v.([]interface{})
		if len(list) > 0 && list[0] != nil {
			m := list[0].(map[string]interface{})
			ct := &dashboards.DashboardWidgetChartTypes{}
			if s, ok := m["series_overrides"]; ok {
				for _, so := range s.([]interface{}) {
					if so == nil {
						continue
					}
					som := so.(map[string]interface{})
					override := dashboards.DashboardWidgetChartTypesSeriesOverride{}
					if v, ok := som["series_name"]; ok {
						override.SeriesName = v.(string)
					}
					if v, ok := som["chart_type"]; ok {
						override.ChartType = v.(string)
					}
					ct.SeriesOverrides = append(ct.SeriesOverrides, override)
				}
			}
			return ct
		}
	}
	return nil
}

func expandDashboardWidgetHiddenColumns(w map[string]interface{}) []*dashboards.DashboardWidgetHiddenColumn {
	if v, ok := w["hidden_columns"]; ok {
		list := v.([]interface{})
		if len(list) == 0 {
			return nil
		}
		result := make([]*dashboards.DashboardWidgetHiddenColumn, 0, len(list))
		for _, item := range list {
			if item == nil {
				continue
			}
			m := item.(map[string]interface{})
			col := &dashboards.DashboardWidgetHiddenColumn{}
			if v, ok := m["column_name"]; ok {
				col.ColumnName = v.(string)
			}
			result = append(result, col)
		}
		return result
	}
	return nil
}

func expandLinkedEntityGUIDs(guids []interface{}) []common.EntityGUID {
	out := make([]common.EntityGUID, len(guids))

	for i := range out {
		out[i] = common.EntityGUID(guids[i].(string))
	}

	return out
}

func expandDashboardWidgetNRQLQueryInput(queries []interface{}, meta interface{}) ([]dashboards.DashboardWidgetNRQLQueryInput, error) {
	if len(queries) < 1 {
		return []dashboards.DashboardWidgetNRQLQueryInput{}, nil
	}

	expanded := make([]dashboards.DashboardWidgetNRQLQueryInput, len(queries))

	for i, v := range queries {
		var query dashboards.DashboardWidgetNRQLQueryInput
		q := v.(map[string]interface{})

		if acct, ok := q["account_id"]; ok && acct != "" {
			acctStr := fmt.Sprintf("%v", acct)

			var ids []int // Attempt to parse the string as a JSON array
			err := json.Unmarshal([]byte(acctStr), &ids)

			if err == nil {
				query.AccountIDS = ids
			} else {
				singleID, convErr := strconv.Atoi(acctStr) // Now, convert the original string to an integer.
				if convErr != nil {
					return nil, fmt.Errorf("could not convert account_id '%s' to an integer: %w", acctStr, convErr)
				}
				query.AccountID = singleID
			}
		}

		if query.AccountID < 1 && len(query.AccountIDS) < 1 {
			defs := meta.(map[string]interface{})
			if acct, ok := defs["account_id"]; ok {
				query.AccountID = acct.(int)
			}
		}

		if nrql, ok := q["query"]; ok {
			query.Query = nrdb.NRQL(nrql.(string))
		}

		expanded[i] = query
	}

	return expanded, nil
}

func expandVariableOptions(in []interface{}) *dashboards.DashboardVariableOptionsInput {
	var out dashboards.DashboardVariableOptionsInput

	for _, v := range in {

		cfg := v.(map[string]interface{})
		var ignoreTimeRangePtr, excludedPtr, showApplyActionPtr, hiddenOnVariablesBarPtr *bool

		if ignoreTimeRange, ok := cfg["ignore_time_range"].(bool); ok {
			ignoreTimeRangePtr = &ignoreTimeRange
		}

		if excluded, ok := cfg["excluded"].(bool); ok {
			excludedPtr = &excluded
		}
		if showApplyAction, ok := cfg["show_apply_action"].(bool); ok {
			showApplyActionPtr = &showApplyAction
		}
		if hiddenOnVariablesBar, ok := cfg["hidden_on_variables_bar"].(bool); ok {
			hiddenOnVariablesBarPtr = &hiddenOnVariablesBar
		}
		out = dashboards.DashboardVariableOptionsInput{
			IgnoreTimeRange:      ignoreTimeRangePtr,
			Excluded:             excludedPtr,
			ShowApplyAction:      showApplyActionPtr,
			HiddenOnVariablesBar: hiddenOnVariablesBarPtr,
		}
	}

	return &out
}

// Unpack the *dashboards.Dashboard variable and set resource data.
//
// Used by the newrelic_one_dashboard Read function (resourceNewRelicOneDashboardRead)
func flattenDashboardEntity(dashboard *entities.DashboardEntity, d *schema.ResourceData, providerAccountID int) error {
	_ = d.Set("account_id", dashboard.AccountID)
	_ = d.Set("guid", dashboard.GUID)
	_ = d.Set("name", dashboard.Name)
	_ = d.Set("permalink", dashboard.Permalink)
	_ = d.Set("permissions", strings.ToLower(string(dashboard.Permissions)))

	if dashboard.Description != "" {
		_ = d.Set("description", dashboard.Description)
	}

	if dashboard.Pages != nil && len(dashboard.Pages) > 0 {
		pages := flattenDashboardPage(&dashboard.Pages)
		if err := d.Set("page", pages); err != nil {
			return err
		}
	}

	if dashboard.Variables != nil && len(dashboard.Variables) > 0 {
		variables := flattenDashboardVariable(&dashboard.Variables, d, providerAccountID)
		if err := d.Set("variable", variables); err != nil {
			return err
		}
	}
	return nil
}

// Unpack the *dashboards.Dashboard variable and set resource data.
//
// Used by the newrelic_one_dashboard Read function (resourceNewRelicOneDashboardRead)
func flattenDashboardUpdateResult(result *dashboards.DashboardUpdateResult, d *schema.ResourceData, providerAccountID int) error {
	if result == nil {
		return fmt.Errorf("can not flatten nil DashboardUpdateResult")
	}

	dashboard := result.EntityResult // dashboard.DashboardEntityResult

	_ = d.Set("account_id", dashboard.AccountID)
	_ = d.Set("guid", dashboard.GUID)
	_ = d.Set("name", dashboard.Name)
	//d.Set("permalink", dashboard.Permalink)
	_ = d.Set("permissions", strings.ToLower(string(dashboard.Permissions)))

	if dashboard.Description != "" {
		_ = d.Set("description", dashboard.Description)
	}

	if dashboard.Pages != nil && len(dashboard.Pages) > 0 {
		pages := flattenDashboardPage(&dashboard.Pages)
		if err := d.Set("page", pages); err != nil {
			return err
		}
	}
	if dashboard.Variables != nil && len(dashboard.Variables) > 0 {
		variables := flattenDashboardVariable(&dashboard.Variables, d, providerAccountID)
		if err := d.Set("variable", variables); err != nil {
			return err
		}
	}
	return nil
}

func flattenDashboardVariable(in *[]entities.DashboardVariable, d *schema.ResourceData, providerAccountID int) []interface{} {
	out := make([]interface{}, len(*in))

	for i, v := range *in {
		m := make(map[string]interface{})

		if v.DefaultValues != nil {
			m["default_values"] = flattenVariableDefaultValues(v.DefaultValues)
		}
		m["is_multi_selection"] = v.IsMultiSelection
		m["item"] = flattenVariableItems(v.Items)
		m["name"] = v.Name
		if v.NRQLQuery != nil {
			// The configured account_ids for this variable (empty when the user
			// omitted them). Used to decide whether an upstream value equal to the
			// provider default should be normalised back to an empty list.
			configAccountIDs, _ := d.Get(fmt.Sprintf("variable.%d.nrql_query.0.account_ids", i)).([]interface{})
			m["nrql_query"] = flattenVariableNRQLQuery(v.NRQLQuery, configAccountIDs, providerAccountID)
		}
		m["replacement_strategy"] = strings.ToLower(string(v.ReplacementStrategy))
		m["title"] = v.Title
		m["type"] = strings.ToLower(string(v.Type))
		if v.Options != nil {
			options := flattenVariableOptions(v.Options, d, i)
			if options != nil {
				// set options -> ignore_time_range to the state only if they already exist in the configuration
				// needed to make this backward compatible with configurations which do not yet have options -> ignore_time_range
				m["options"] = options
			}
		}
		out[i] = m
	}
	return out
}

func flattenVariableDefaultValues(in *[]entities.DashboardVariableDefaultItem) []string {
	out := make([]string, len(*in))

	for i, v := range *in {
		out[i] = v.Value.String
	}
	return out
}

func flattenVariableItems(in []entities.DashboardVariableEnumItem) []interface{} {
	out := make([]interface{}, len(in))

	for i, v := range in {
		item := make(map[string]interface{})
		item["title"] = v.Title
		item["value"] = v.Value

		out[i] = item
	}
	return out
}

// flattenVariableNRQLQuery writes an NRQL variable query back to state.
//
// account_ids is optional: when a user omits it (or sets an empty list),
// expandVariableNRQLQuery defaults the query to the provider's account ID before
// sending it upstream. On read the API therefore returns [providerAccountID] even
// though the configuration is empty. To avoid perpetual drift ("plan wants to remove
// the default account ID"), we normalise that specific case back to an empty list so
// state matches the empty configuration.
//
// If the upstream value is anything else — a different account, multiple accounts, or
// a value changed directly in the UI — it is written through unchanged so that a real
// change still surfaces as drift. Likewise, when the user configured account_ids
// explicitly (configAccountIDs non-empty) the upstream value is always written as-is.
func flattenVariableNRQLQuery(in *entities.DashboardVariableNRQLQuery, configAccountIDs []interface{}, providerAccountID int) []interface{} {
	n := make(map[string]interface{})

	if len(configAccountIDs) == 0 && len(in.AccountIDs) == 1 && in.AccountIDs[0] == providerAccountID {
		n["account_ids"] = []int{}
	} else {
		n["account_ids"] = in.AccountIDs
	}
	n["query"] = in.Query

	return []interface{}{n}
}

func flattenVariableOptions(in *entities.DashboardVariableOptions, d *schema.ResourceData, index int) []interface{} {
	// fetching the contents of the variable at the specified index (in the list of variables)
	// and subsequently, finding its options field
	variableFetched := d.Get(fmt.Sprintf("variable.%d", index)).(map[string]interface{})
	optionsOfVariableFetched, optionsOfVariableFetchedOk := variableFetched["options"]

	var options []interface{}
	if optionsOfVariableFetchedOk {
		options = optionsOfVariableFetched.([]interface{})
	}

	if !optionsOfVariableFetchedOk || len(options) == 0 {
		// When state has no options block, return nil to avoid drift for variables that
		// were never configured with options. This is the same behavior as main — the
		// options block is only written when the user explicitly configured it.
		// Import tests already use ImportStateVerifyIgnore for "variable.*.options".
		return nil
	}

	// else, only if the options list has something, get the value of all option fields
	// (set them to the values seen in the response returned by the API)
	out := make([]interface{}, 1)
	n := make(map[string]interface{})
	option := options[0].(map[string]interface{})
	if _, excludedFetchedOk := option["excluded"]; excludedFetchedOk {
		n["excluded"] = in.Excluded
	}
	if _, ignoreTimeRangeFetchedOk := option["ignore_time_range"]; ignoreTimeRangeFetchedOk {
		n["ignore_time_range"] = in.IgnoreTimeRange
	}
	if _, showApplyActionOk := option["show_apply_action"]; showApplyActionOk {
		n["show_apply_action"] = in.ShowApplyAction
	}
	if _, hiddenOnVariablesBarOk := option["hidden_on_variables_bar"]; hiddenOnVariablesBarOk {
		n["hidden_on_variables_bar"] = in.HiddenOnVariablesBar
	}
	out[0] = n
	return out
}

// return []interface{} because Page is a SetList
func flattenDashboardPage(in *[]entities.DashboardPage) []interface{} {
	out := make([]interface{}, len(*in))

	for i, p := range *in {
		m := make(map[string]interface{})

		m["guid"] = p.GUID
		m["name"] = p.Name

		if p.Description != "" {
			m["description"] = p.Description
		}

		for _, widget := range p.Widgets {
			widgetType, w := flattenDashboardWidget(&widget, string(p.GUID))

			if widgetType != "" {
				if _, ok := m[widgetType]; !ok {
					m[widgetType] = []interface{}{}
				}

				m[widgetType] = append(m[widgetType].([]interface{}), w)
			}
		}

		// Sort each widget-type bucket by row then column so that Terraform
		// state order always matches what the API returns. Without this sort,
		// same-type widgets written out-of-order in HCL produce perpetual drift
		// because the API normalises positions and returns them sorted.
		for k, v := range m {
			if k == "guid" || k == "name" || k == "description" {
				continue
			}
			wl, ok := v.([]interface{})
			if !ok || len(wl) < 2 {
				continue
			}
			sort.Slice(wl, func(a, b int) bool {
				wa := wl[a].(map[string]interface{})
				wb := wl[b].(map[string]interface{})
				ra, ca := wa["row"].(int), wa["column"].(int)
				rb, cb := wb["row"].(int), wb["column"].(int)
				if ra != rb {
					return ra < rb
				}
				return ca < cb
			})
			m[k] = wl
		}

		out[i] = m
	}

	return out
}

func flattenLinkedEntityGUIDs(linkedEntities []entities.EntityOutlineInterface) []string {
	out := make([]string, len(linkedEntities))

	for i, entity := range linkedEntities {
		out[i] = string(entity.GetGUID())
	}

	return out
}

// nolint:gocyclo
func flattenDashboardWidget(in *entities.DashboardWidget, pageGUID string) (string, map[string]interface{}) {
	var widgetType string
	out := make(map[string]interface{})

	out["id"] = in.ID
	out["column"] = in.Layout.Column
	out["height"] = in.Layout.Height
	out["row"] = in.Layout.Row
	out["width"] = in.Layout.Width
	if in.Title != "" {
		out["title"] = in.Title
	}
	if in.Description != "" {
		out["description"] = in.Description
	}
	if in.Link != nil && in.Link.URL != "" {
		out["link"] = in.Link.URL
	}

	// NOTE: The widget types that currently support linked entities
	// are faceted widgets - i.e. bar, line, pie
	if len(in.LinkedEntities) > 0 {
		out["linked_entity_guids"] = flattenLinkedEntityGUIDs(in.LinkedEntities)
	}

	var filterCurrentDashboard = false
	if out["linked_entity_guids"] != nil && len(out["linked_entity_guids"].([]string)) == 1 && stringInSlice(out["linked_entity_guids"].([]string), pageGUID) {
		filterCurrentDashboard = true
	}

	// Read out the rawConfiguration field for use in all widgets
	rawCfg := dashboards.RawConfiguration{}
	if len(in.RawConfiguration) > 0 {
		if err := json.Unmarshal(in.RawConfiguration, &rawCfg); err != nil {
			log.Printf("Error parsing: %s", err)
		}
	}

	// Set global raw configuration fields
	if rawCfg.PlatformOptions != nil {
		out["ignore_time_range"] = rawCfg.PlatformOptions.IgnoreTimeRange
	}

	if rawCfg.Legend != nil {
		out["legend_enabled"] = rawCfg.Legend.Enabled
		if rawCfg.Legend.Position != "" {
			out["legend_position"] = rawCfg.Legend.Position
		}
	}
	if rawCfg.Facet != nil {
		out["facet_show_other_series"] = rawCfg.Facet.ShowOtherSeries
	}
	if rawCfg.YAxisLeft != nil {
		out["y_axis_left_min"] = rawCfg.YAxisLeft.Min
		out["y_axis_left_max"] = rawCfg.YAxisLeft.Max
	}
	if rawCfg.NullValues != nil {
		out["null_values"] = flattenDashboardWidgetNullValues(rawCfg.NullValues)
	}
	if rawCfg.Units != nil {
		out["units"] = flattenDashboardWidgetUnits(rawCfg.Units)
	}
	// viz.treemap uses a different colors schema (adds group_color_mode); skip the generic
	// flatten here and let the viz.treemap case below write the correct value instead.
	if rawCfg.Colors != nil && in.Visualization.ID != "viz.treemap" {
		out["colors"] = flattenDashboardWidgetColors(rawCfg.Colors)
	}
	if rawCfg.ChartStyles != nil {
		chartStyles := flattenDashboardWidgetChartStyles(rawCfg.ChartStyles)
		if chartStyles != nil {
			out["chart_styles"] = chartStyles
		}
	}
	if rawCfg.RefreshRate != nil {
		// Since schema for refresh_rate is defined as string
		// If we get integer values in graphQL response, we need to convert to string
		if reflect.TypeOf(rawCfg.RefreshRate.Frequency).Kind() == reflect.String {
			out["refresh_rate"] = rawCfg.RefreshRate.Frequency
		} else {
			s := strconv.FormatFloat(rawCfg.RefreshRate.Frequency.(float64), 'f', -1, 64)
			out["refresh_rate"] = s
		}
	}

	// Set widget type and arguments
	switch in.Visualization.ID {
	case "viz.area":
		widgetType = "widget_area"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)

		if rawCfg.ChartTypes != nil {
			out["chart_types"] = flattenDashboardWidgetChartTypes(rawCfg.ChartTypes)
		}
		if rawCfg.UnstableChartTypes != nil {
			out["unstable_chart_types"] = flattenDashboardWidgetChartTypes(rawCfg.UnstableChartTypes)
		}
		if rawCfg.Tooltip != nil {
			out["tooltip"] = flattenDashboardWidgetTooltip(rawCfg.Tooltip)
		}

		if formulas := flattenDashboardWidgetFormulas(rawCfg.Formulas); formulas != nil {
			out["formulas"] = formulas
		}
	case "viz.bar":
		widgetType = "widget_bar"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
		out["filter_current_dashboard"] = filterCurrentDashboard

		if formulas := flattenDashboardWidgetFormulas(rawCfg.Formulas); formulas != nil {
			out["formulas"] = formulas
		}
	case "viz.billboard":
		widgetType = "widget_billboard"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
		if rawCfg.Thresholds != nil {
			rawCfgThresholdsFetched := rawCfg.Thresholds.([]interface{})
			if len(rawCfgThresholdsFetched) > 0 {
				for _, t := range rawCfgThresholdsFetched {
					thresholdFetched := t.(map[string]interface{})
					if thresholdFetched["value"] == nil {
						continue
					}

					switch thresholdFetched["alertSeverity"].(string) {
					case string(entities.DashboardAlertSeverityTypes.CRITICAL):
						out["critical"] = strconv.FormatFloat(thresholdFetched["value"].(float64), 'f', -1, 64)
					case string(entities.DashboardAlertSeverityTypes.WARNING):
						out["warning"] = strconv.FormatFloat(thresholdFetched["value"].(float64), 'f', -1, 64)
					}
				}
			}
		}

		if rawCfg.DataFormat != nil {
			dataformat := flattenDashboardWidgetDataFormat(rawCfg.DataFormat)
			if len(dataformat) > 0 {
				out["data_format"] = dataformat
			}
		}

		if rawCfg.BillboardSettings != nil {
			out["billboard_settings"] = flattenDashboardWidgetBillboardSettings(rawCfg.BillboardSettings)
		}

		if formulas := flattenDashboardWidgetFormulas(rawCfg.Formulas); formulas != nil {
			out["formulas"] = formulas
		}

	case "viz.bullet":
		widgetType = "widget_bullet"
		out["limit"] = rawCfg.Limit
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
	case "viz.funnel":
		widgetType = "widget_funnel"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
	case "viz.heatmap":
		widgetType = "widget_heatmap"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
	case "viz.histogram":
		widgetType = "widget_histogram"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
	case "viz.json":
		widgetType = "widget_json"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
	case "viz.line":
		widgetType = "widget_line"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
		if rawCfg.YAxisLeft != nil {
			out["y_axis_left_zero"] = rawCfg.YAxisLeft.Zero
			if rawCfg.YAxisLeft.Scale != "" {
				out["y_axis_left_scale"] = rawCfg.YAxisLeft.Scale
			}
		}

		if rawCfg.ChartTypes != nil {
			out["chart_types"] = flattenDashboardWidgetChartTypes(rawCfg.ChartTypes)
		}
		if rawCfg.UnstableChartTypes != nil {
			out["unstable_chart_types"] = flattenDashboardWidgetChartTypes(rawCfg.UnstableChartTypes)
		}

		// check if 'YAxisRight' in the rawConfiguration of the fetched widget is not null. If it isn't, proceed
		// with extracting values out of the fetched 'YAxisRight' and assigning them to respective attributes in the configuration
		if rawCfg.YAxisRight != nil {
			out["y_axis_right"] = flattenDashboardLineWidgetYAxisRight(rawCfg.YAxisRight)
		}

		if rawCfg.Thresholds != nil {
			isLabelVisible, thresholds := flattenDashboardLineWidgetThresholds(rawCfg.Thresholds)
			if isLabelVisible != nil {
				out["is_label_visible"] = isLabelVisible.(bool)
			}
			if thresholds != nil {
				out["threshold"] = thresholds
			}
		}

		if rawCfg.Tooltip != nil {
			out["tooltip"] = flattenDashboardWidgetTooltip(rawCfg.Tooltip)
		}

		if formulas := flattenDashboardWidgetFormulas(rawCfg.Formulas); formulas != nil {
			out["formulas"] = formulas
		}

	case "viz.markdown":
		widgetType = "widget_markdown"
		out["text"] = rawCfg.Text
	case "viz.stacked-bar":
		widgetType = "widget_stacked_bar"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)

		if rawCfg.ChartTypes != nil {
			out["chart_types"] = flattenDashboardWidgetChartTypes(rawCfg.ChartTypes)
		}
		if rawCfg.UnstableChartTypes != nil {
			out["unstable_chart_types"] = flattenDashboardWidgetChartTypes(rawCfg.UnstableChartTypes)
		}
		if rawCfg.Tooltip != nil {
			out["tooltip"] = flattenDashboardWidgetTooltip(rawCfg.Tooltip)
		}

		if formulas := flattenDashboardWidgetFormulas(rawCfg.Formulas); formulas != nil {
			out["formulas"] = formulas
		}
	case "viz.pie":
		widgetType = "widget_pie"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
		out["filter_current_dashboard"] = filterCurrentDashboard

		if formulas := flattenDashboardWidgetFormulas(rawCfg.Formulas); formulas != nil {
			out["formulas"] = formulas
		}
	case "viz.table":
		widgetType = "widget_table"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
		out["filter_current_dashboard"] = filterCurrentDashboard

		if rawCfg.HiddenColumns != nil {
			out["hidden_columns"] = flattenDashboardWidgetHiddenColumns(rawCfg.HiddenColumns)
		}
		if rawCfg.InitialSorting != nil {
			initialSorting := flattenDashboardWidgetInitialSorting(rawCfg.InitialSorting)
			if initialSorting != nil {
				out["initial_sorting"] = initialSorting
			}
		}

		if rawCfg.DataFormat != nil {
			dataformat := flattenDashboardWidgetDataFormat(rawCfg.DataFormat)
			if len(dataformat) > 0 {
				out["data_format"] = dataformat
			}
		}

		if rawCfg.Thresholds != nil {
			thresholds := flattenDashboardTableWidgetThresholds(rawCfg.Thresholds)
			if thresholds != nil {
				out["threshold"] = thresholds
			}
		}

	case "logger.log-table-widget":
		widgetType = "widget_log_table"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
	case "viz.treemap":
		widgetType = "widget_treemap"
		out["nrql_query"] = flattenDashboardWidgetNRQLQuery(&rawCfg.NRQLQueries)
		if rawCfg.Colors != nil {
			out["colors"] = flattenDashboardWidgetColorsTreemap(rawCfg.Colors)
		}
	}

	return widgetType, out
}

func flattenDashboardWidgetInitialSorting(in *dashboards.DashboardWidgetInitialSorting) []interface{} {
	out := make([]interface{}, 1)
	k := make(map[string]interface{})

	k["direction"] = in.Direction
	k["name"] = in.Name

	out[0] = k
	return out
}

func flattenDashboardWidgetDataFormat(in []*dashboards.DashboardWidgetDataFormat) []interface{} {
	out := make([]interface{}, len(in))

	for i, v := range in {
		k := make(map[string]interface{})

		k["name"] = v.Name
		k["type"] = v.Type
		k["format"] = v.Format
		k["precision"] = v.Precision
		out[i] = k
	}

	return out
}

func flattenDashboardWidgetNRQLQuery(in *[]dashboards.DashboardWidgetNRQLQueryInput) []interface{} {
	out := make([]interface{}, len(*in))

	for i, v := range *in {
		m := make(map[string]interface{})

		m["query"] = v.Query

		var accountIDResultantString string
		if len(v.AccountIDS) > 1 {
			accountIDBytes, _ := json.Marshal(v.AccountIDS)
			accountIDResultantString = string(accountIDBytes)
		} else {
			if v.AccountID != 0 {
				accountIDResultantString = strconv.Itoa(v.AccountID)
			} else if len(v.AccountIDS) == 1 {
				accountIDResultantString = strconv.Itoa(v.AccountIDS[0])
			}
		}
		m["account_id"] = accountIDResultantString

		out[i] = m
	}

	return out
}

func flattenDashboardLineWidgetYAxisRight(yAxisRight *dashboards.DashboardWidgetYAxisRight) []interface{} {
	// define a map[string]interface{} which would hold key-value pairs (keys: 'y_axis_right_zero' and 'y_axis_right_series')
	// define an []interface{} that would hold the map defined above, which can then, be assigned to "y_axis_right" as it
	// would expect an []interface{}
	var yAxisRightFetched = make(map[string]interface{})
	var yAxisRightFetchedInterface []interface{}

	// if 'Zero' exists yAxisRight 'YAxisRight', assign it to "y_axis_right_zero" of the map
	if yAxisRight.Zero != nil {
		yAxisRightFetched["y_axis_right_zero"] = yAxisRight.Zero
	}

	// assign 'Min' and 'Max' of obtained to their respective attributes in the Terraform configuration
	yAxisRightFetched["y_axis_right_min"] = yAxisRight.Min
	yAxisRightFetched["y_axis_right_max"] = yAxisRight.Max

	// if 'Series' exists yAxisRight 'YAxisRight', assign it to "y_axis_right_series" of the map
	if yAxisRight.Series != nil {
		var yAxisRightSeriesFetched []string
		for _, item := range yAxisRight.Series {
			yAxisRightSeriesFetched = append(yAxisRightSeriesFetched, string(item.Name))
		}
		yAxisRightFetched["y_axis_right_series"] = yAxisRightSeriesFetched
	}

	if yAxisRight.Scale != "" {
		yAxisRightFetched["y_axis_right_scale"] = yAxisRight.Scale
	}

	// add the map containing 'Zero' and/or 'Series' to the []interface{}
	// eventually, assign the []interface{} to "y_axis_right" of the referenced widget
	yAxisRightFetchedInterface = append(yAxisRightFetchedInterface, yAxisRightFetched)
	return yAxisRightFetchedInterface
}

func flattenDashboardLineWidgetThresholds(thresholds interface{}) (interface{}, []map[string]interface{}) {
	var thresholdsConsolidated []map[string]interface{}
	var isLabelVisible interface{}

	thresholdsFetched := thresholds.(map[string]interface{})
	if thresholdsFetched["isLabelVisible"] != nil {
		isLabelVisible = thresholdsFetched["isLabelVisible"]
	}

	thresholdsFetchedList := thresholdsFetched["thresholds"]
	if thresholdsFetchedList != nil {
		thresholdsFetchedListInterface := thresholdsFetchedList.([]interface{})
		if len(thresholdsFetchedListInterface) > 0 {
			for _, item := range thresholdsFetchedListInterface {
				thresholdSingle := item.(map[string]interface{})
				thresholdSingleToBeFormatted := map[string]interface{}{}

				//t := reflect.TypeOf(dashboards.DashboardLineWidgetThresholdThresholdInput{})
				//for i := 0; i < t.NumField(); i++ {
				//	field := t.Field(i)
				//	name := strings.Split(field.Tag.Get("json"), ",")[0]
				//	if val, ok := thresholdSingular[name]; ok {
				//		newt[name] = val
				//	}
				//}

				for key, terraformSchemaKey := range lineWidgetThresholdAttributesJSON {
					if value, ok := thresholdSingle[key]; ok {
						if terraformSchemaKey == "from" || terraformSchemaKey == "to" {
							thresholdSingleToBeFormatted[terraformSchemaKey] = fmt.Sprintf("%v", value)
						} else {
							thresholdSingleToBeFormatted[terraformSchemaKey] = value
						}
					}
				}
				thresholdsConsolidated = append(thresholdsConsolidated, thresholdSingleToBeFormatted)
			}
		}
	}
	return isLabelVisible, thresholdsConsolidated
}

func flattenDashboardTableWidgetThresholds(thresholds interface{}) []map[string]interface{} {
	var thresholdsConsolidated []map[string]interface{}
	thresholdsFetchedListInterface := thresholds.([]interface{})
	if len(thresholdsFetchedListInterface) > 0 {
		for _, item := range thresholdsFetchedListInterface {
			thresholdSingle := item.(map[string]interface{})
			thresholdSingleToBeFormatted := map[string]interface{}{}
			for key, terraformSchemaKey := range tableWidgetThresholdAttributesJSON {
				if value, ok := thresholdSingle[key]; ok {
					if terraformSchemaKey == "from" || terraformSchemaKey == "to" {
						thresholdSingleToBeFormatted[terraformSchemaKey] = fmt.Sprintf("%v", value)
					} else {
						thresholdSingleToBeFormatted[terraformSchemaKey] = value
					}
				}
			}
			thresholdsConsolidated = append(thresholdsConsolidated, thresholdSingleToBeFormatted)
		}
	}
	return thresholdsConsolidated
}

// Function to find all of the widgets that have filter_current_dashboard set and return the title and layout location to identify later.
func findDashboardWidgetFilterCurrentDashboard(d *schema.ResourceData) ([]interface{}, error) {
	var widgetList []interface{}

	pages := d.Get("page").([]interface{})
	selfLinkingWidgets := []string{"widget_bar", "widget_pie", "widget_table"}

	for i, v := range pages {
		p := v.(map[string]interface{})
		// For each of the widget type, we need to expand them as well
		for _, widgetType := range selfLinkingWidgets {
			if widgets, ok := p[widgetType]; ok {
				for _, widget := range widgets.([]interface{}) {
					w := widget.(map[string]interface{})
					if v, ok := w["filter_current_dashboard"]; ok && v.(bool) {

						if l, ok := w["linked_entity_guids"]; ok && len(l.([]interface{})) > 1 {
							return nil, fmt.Errorf("filter_current_dashboard can't be set if linked_entity_guids is configured")
						}

						if l, ok := w["linked_entity_guids"]; ok && len(l.([]interface{})) == 1 {
							for _, le := range l.([]interface{}) {
								if le.(string) != p["guid"] {
									return nil, fmt.Errorf("filter_current_dashboard can't be set if linked_entity_guids is configured")
								}
							}
						}

						unqWidget := make(map[string]interface{})
						if t, ok := w["title"]; ok {
							unqWidget["title"] = t.(string)
						}
						if r, ok := w["row"]; ok {
							unqWidget["row"] = r.(int)
						}
						if c, ok := w["column"]; ok {
							unqWidget["column"] = c.(int)
						}

						unqWidget["page"] = i

						widgetList = append(widgetList, unqWidget)
					}
				}
			}
		}

	}

	return widgetList, nil

}

// Function to set the page guid as the linked entity now that the page is created
func setDashboardWidgetFilterCurrentDashboardLinkedEntity(d *schema.ResourceData, filterWidgets []interface{}) error {
	selfLinkingWidgets := []string{"widget_bar", "widget_pie", "widget_table"}

	pages := d.Get("page").([]interface{})
	for i, v := range pages {
		p := v.(map[string]interface{})
		for _, widgetType := range selfLinkingWidgets {
			if widgets, ok := p[widgetType]; ok {
				for _, k := range widgets.([]interface{}) {
					w := k.(map[string]interface{})
					if l, ok := w["linked_entity_guids"]; ok && len(l.([]interface{})) == 1 {
						for _, le := range l.([]interface{}) {
							if f, ok := w["filter_current_dashboard"]; ok && f == false && le.(string) == p["guid"] {
								w["linked_entity_guids"] = nil
							}
						}
					}
					for _, f := range filterWidgets {
						e := f.(map[string]interface{})
						if e["page"] == i {
							if w["title"] == e["title"] && w["column"] == e["column"] && w["row"] == e["row"] {
								guid := p["guid"].(string)
								if guid == "" {
									w["linked_entity_guids"] = nil
								} else {
									w["linked_entity_guids"] = []string{guid}
								}
							}
						}
					}
				}
			}
		}
	}

	if err := d.Set("page", pages); err != nil {
		return err
	}

	return nil
}
func flattenDashboardWidgetNullValues(in *dashboards.DashboardWidgetNullValues) interface{} {
	out := make([]interface{}, 1)
	k := make(map[string]interface{})
	k["null_value"] = in.NullValue
	seriesOverrides := make([]interface{}, len(in.SeriesOverrides))
	for i, v := range in.SeriesOverrides {
		m := make(map[string]interface{})

		m["null_value"] = v.NullValue
		m["series_name"] = v.SeriesName

		seriesOverrides[i] = m
	}
	k["series_overrides"] = seriesOverrides
	out[0] = k
	return out
}

func flattenDashboardWidgetColors(in *dashboards.DashboardWidgetColors) interface{} {
	out := make([]interface{}, 1)
	k := make(map[string]interface{})
	k["color"] = in.Color
	seriesOverrides := make([]interface{}, len(in.SeriesOverrides))
	for i, v := range in.SeriesOverrides {
		m := make(map[string]interface{})

		m["color"] = v.Color
		m["series_name"] = v.SeriesName

		seriesOverrides[i] = m
	}
	k["series_overrides"] = seriesOverrides
	if in.ColorPalette != "" {
		k["color_palette"] = in.ColorPalette
	}
	out[0] = k
	return out
}

func flattenDashboardWidgetColorsTreemap(in *dashboards.DashboardWidgetColors) interface{} {
	// Build the base colors block (color, series_overrides, color_palette) then add
	// group_color_mode, which is the only field that differs for treemap.
	out := flattenDashboardWidgetColors(in).([]interface{})
	k := out[0].(map[string]interface{})
	if in.GroupColorMode != "" {
		k["group_color_mode"] = in.GroupColorMode
	}
	return out
}

func flattenDashboardWidgetChartTypes(in *dashboards.DashboardWidgetChartTypes) interface{} {
	if in == nil || len(in.SeriesOverrides) == 0 {
		// An empty struct (no overrides) is indistinguishable from nil after a round-trip:
		// expand sends nothing for an empty list, so the API omits the field entirely.
		// Returning nil here prevents writing a meaningless block that drift-detection
		// would then want to remove on the next plan.
		return nil
	}
	out := make([]interface{}, 1)
	k := make(map[string]interface{})
	seriesOverrides := make([]interface{}, len(in.SeriesOverrides))
	for i, v := range in.SeriesOverrides {
		m := make(map[string]interface{})
		m["series_name"] = v.SeriesName
		m["chart_type"] = v.ChartType
		seriesOverrides[i] = m
	}
	k["series_overrides"] = seriesOverrides
	out[0] = k
	return out
}

func flattenDashboardWidgetHiddenColumns(in []*dashboards.DashboardWidgetHiddenColumn) interface{} {
	out := make([]interface{}, 0, len(in))
	for _, v := range in {
		if v == nil {
			continue
		}
		m := map[string]interface{}{
			"column_name": v.ColumnName,
		}
		out = append(out, m)
	}
	return out
}

func flattenDashboardWidgetUnits(in *dashboards.DashboardWidgetUnits) interface{} {
	out := make([]interface{}, 1)
	k := make(map[string]interface{})
	k["unit"] = in.Unit
	seriesOverrides := make([]interface{}, len(in.SeriesOverrides))
	for i, v := range in.SeriesOverrides {
		m := make(map[string]interface{})

		m["unit"] = v.Unit
		m["series_name"] = v.SeriesName

		seriesOverrides[i] = m
	}
	k["series_overrides"] = seriesOverrides
	out[0] = k
	return out
}

func flattenDashboardWidgetChartStyles(in *dashboards.DashboardWidgetChartStyles) interface{} {
	if in == nil {
		return nil
	}

	out := make([]interface{}, 1)
	chartStylesMap := make(map[string]interface{})

	if in.LineInterpolation != "" {
		chartStylesMap["line_interpolation"] = string(in.LineInterpolation)
	}

	if in.Gradient != nil {
		gradientList := make([]interface{}, 1)
		gradientConfigMap := make(map[string]interface{})
		gradientConfigMap["enabled"] = in.Gradient.Enabled
		gradientList[0] = gradientConfigMap
		chartStylesMap["gradient"] = gradientList
	}

	if in.LineWidths != nil {
		lwMap := map[string]interface{}{
			"line_width": in.LineWidths.LineWidth,
		}
		soList := make([]interface{}, 0, len(in.LineWidths.SeriesOverrides))
		for _, so := range in.LineWidths.SeriesOverrides {
			soList = append(soList, map[string]interface{}{
				"series_name": so.SeriesName,
				"line_width":  so.LineWidth,
			})
		}
		lwMap["series_overrides"] = soList
		chartStylesMap["line_widths"] = []interface{}{lwMap}
	}

	if in.PointTypes != nil {
		ptMap := map[string]interface{}{
			"point_type": in.PointTypes.PointType,
		}
		soList := make([]interface{}, 0, len(in.PointTypes.SeriesOverrides))
		for _, so := range in.PointTypes.SeriesOverrides {
			soList = append(soList, map[string]interface{}{
				"series_name": so.SeriesName,
				"point_type":  so.PointType,
			})
		}
		ptMap["series_overrides"] = soList
		chartStylesMap["point_types"] = []interface{}{ptMap}
	}

	if len(chartStylesMap) == 0 {
		return nil
	}

	out[0] = chartStylesMap
	return out
}

func validateDashboardArguments(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
	var errorsList []string

	err := validateDashboardVariableOptions(d)
	if err != nil {
		errorsList = append(errorsList, err.Error())
	}

	//adding a function to validate that the " to and "from" fields in "threshold" for table & line widget are a floating point number.
	validateThresholdFields(d, &errorsList, "widget_table")
	validateThresholdFields(d, &errorsList, "widget_line")

	validateWidgetDataFormatterStructure(d, &errorsList, "widget_table")
	validateWidgetDataFormatterStructure(d, &errorsList, "widget_billboard")
	// add any other validation functions here

	if err := normaliseDashboardWidgetConfig(d); err != nil {
		log.Printf("[WARN] could not normalise dashboard widget config ordering: %s", err)
	}

	if len(errorsList) == 0 {
		return nil
	}

	errorsString := "the following validation errors have been identified: \n"

	for index, val := range errorsList {
		errorsString += fmt.Sprintf("(%d): %s\n", index+1, val)
	}

	return errors.New(errorsString)
}

// normaliseDashboardWidgetConfig sorts same-type widget lists within each page
// by row then column so that the planned config order matches what the API
// returns. It also clamps any row < 1 to 1, mirroring the API's behaviour.
// Both adjustments are done in-place on the diff's new value via SetNew so
// Terraform sees a clean, stable plan rather than perpetual ordering drift.
func normaliseDashboardWidgetConfig(d *schema.ResourceDiff) error {
	widgetTypes := []string{
		"widget_area", "widget_bar", "widget_billboard", "widget_bullet",
		"widget_funnel", "widget_heatmap", "widget_histogram", "widget_json",
		"widget_line", "widget_log_table", "widget_markdown", "widget_pie",
		"widget_stacked_bar", "widget_table", "widget_treemap",
	}

	_, pagesRaw := d.GetChange("page")
	pages, ok := pagesRaw.([]interface{})
	if !ok || len(pages) == 0 {
		return nil
	}

	changed := false
	for _, pageRaw := range pages {
		if pageRaw == nil {
			continue
		}
		page, ok := pageRaw.(map[string]interface{})
		if !ok {
			continue
		}
		for _, wt := range widgetTypes {
			widgetsRaw, ok := page[wt]
			if !ok {
				continue
			}
			widgets, ok := widgetsRaw.([]interface{})
			if !ok {
				continue
			}

			// Clamp row < 1 to 1 for each widget (mirrors API normalisation).
			for _, wRaw := range widgets {
				w, ok := wRaw.(map[string]interface{})
				if !ok {
					continue
				}
				if row, ok := w["row"].(int); ok && row < 1 {
					w["row"] = 1
					changed = true
				}
			}

			// Sort by row then column if there are at least 2 widgets.
			if len(widgets) >= 2 {
				sorted := make([]interface{}, len(widgets))
				copy(sorted, widgets)
				sort.SliceStable(sorted, func(a, b int) bool {
					wa, wok1 := sorted[a].(map[string]interface{})
					wb, wok2 := sorted[b].(map[string]interface{})
					if !wok1 || !wok2 {
						return false
					}
					ra, _ := wa["row"].(int)
					ca, _ := wa["column"].(int)
					rb, _ := wb["row"].(int)
					cb, _ := wb["column"].(int)
					if ra != rb {
						return ra < rb
					}
					return ca < cb
				})
				// Clear widget IDs from the sorted config maps. The `id` field is
				// Computed-only (not set in HCL), so its value in the new-config maps
				// is a position-based carry-over from the prior state. After reordering,
				// those IDs are no longer at the right positions; leaving them in place
				// causes spurious id drift. Clearing them lets Terraform compute the
				// correct IDs from the state for each position.
				for _, sw := range sorted {
					if wm, ok := sw.(map[string]interface{}); ok {
						delete(wm, "id")
					}
				}
				page[wt] = sorted
				changed = true
			}
		}
	}

	if changed {
		return d.SetNew("page", pages)
	}
	return nil
}


func validateDashboardVariableOptions(d *schema.ResourceDiff) error {
	_, variablesListObtained := d.GetChange("variable")
	vars := variablesListObtained.([]interface{})

	for _, v := range vars {
		variableMap := v.(map[string]interface{})
		options, optionsOk := variableMap["options"]
		if optionsOk {
			optionsInterface := options.([]interface{})
			if len(optionsInterface) > 1 {
				return errors.New("only one set of `options` may be specified per variable")
			}
			for _, o := range optionsInterface {
				if o == nil {
					return errors.New("`options` block(s) specified cannot be empty")
				}
				optionMap := o.(map[string]interface{})
				ignoreTimeRange, ignoreTimeRangeOk := optionMap["ignore_time_range"]
				variableType, variableTypeOk := variableMap["type"]
				if ignoreTimeRangeOk && variableTypeOk && variableType != "nrql" {
					if ignoreTimeRangeBool, ok := ignoreTimeRange.(bool); ok && ignoreTimeRangeBool {
						return errors.New("`ignore_time_range` in `options` can only be used with the variable type `nrql`")
					}
				}

				// show_apply_action validation - only valid when is_multi_selection is true
				if showApplyAction, showApplyActionOk := optionMap["show_apply_action"]; showApplyActionOk {
					if showApplyActionBool, ok := showApplyAction.(bool); ok && showApplyActionBool {
						isMultiSelectionVal, isMultiSelectionOk := variableMap["is_multi_selection"].(bool)
						if !isMultiSelectionOk || !isMultiSelectionVal {
							return errors.New("`show_apply_action` can only be set to true when `is_multi_selection` is true for the variable")
						}
					}
				}

			}
		}
	}

	return nil
}

func validateThresholdFields(d *schema.ResourceDiff, errorsList *[]string, widgetType string) {
	_, pagesListObtained := d.GetChange("page")
	pages := pagesListObtained.([]interface{})
	for _, p := range pages {
		page := p.(map[string]interface{})
		widget, widgetOk := page[widgetType]
		if widgetOk {
			for _, w := range widget.([]interface{}) {
				widget := w.(map[string]interface{})
				thresholds, thresholdsOk := widget["threshold"]
				if thresholdsOk {
					for _, t := range thresholds.([]interface{}) {
						threshold := t.(map[string]interface{})
						if threshold["from"] != nil && threshold["from"] != "" {
							_, err := strconv.ParseFloat(threshold["from"].(string), 64)
							if err != nil {
								*errorsList = append(*errorsList, fmt.Sprintf("the 'from' field in the 'threshold' block of a '%v' must be a floating point number, but got '%v'", widgetType, threshold["from"]))
							}
						}
						if threshold["to"] != nil && threshold["to"] != "" {
							_, err := strconv.ParseFloat(threshold["to"].(string), 64)
							if err != nil {
								*errorsList = append(*errorsList, fmt.Sprintf("the 'to' field in the 'threshold' block of a '%v' must be a floating point number, but got '%v'", widgetType, threshold["to"]))
							}
						}
					}
				}
			}
		}

	}
}

func validateWidgetDataFormatterStructure(d *schema.ResourceDiff, errorsList *[]string, widgetType string) {
	_, pagesListObtained := d.GetChange("page")
	pages := pagesListObtained.([]interface{})
	for _, p := range pages {
		page := p.(map[string]interface{})
		widget, widgetOk := page[widgetType]
		if widgetOk {
			for _, w := range widget.([]interface{}) {
				widget := w.(map[string]interface{})
				dataFormats, dataFormatsOk := widget["data_format"]
				if dataFormatsOk {

					for _, t := range dataFormats.([]interface{}) {
						dataFormat := t.(map[string]interface{})
						acceptedTypes := []string{"duration", "recent-relative"}
						if dataFormat["type"] != nil && (dataFormat["format"] != nil || dataFormat["format"] != "") {
							if dataFormat["format"] != "" && slices.Contains(acceptedTypes, dataFormat["type"].(string)) {
								*errorsList = append(*errorsList, fmt.Sprintf("'format' should not be provided if 'type' has the value %s", dataFormat["type"]))
							}
						}
						if dataFormat["type"] != nil && dataFormat["precision"] != 0 {
							if dataFormat["precision"] != "" && slices.Contains(acceptedTypes, dataFormat["type"].(string)) {
								*errorsList = append(*errorsList, fmt.Sprintf("'precision' should not be provided if 'type' has the value %s", dataFormat["type"]))
							}
						}

						if dataFormat["type"] != nil && dataFormat["format"] != 0 {
							if dataFormat["type"].(string) == "date" && dataFormat["format"] != "" {
								log.Printf("[WARN] 'type' should be set as 'custom' if format needs to be applied.")
							}
						}
					}
				}
			}
		}

	}
}

func expandDashboardWidgetConfigurationTooltipInput(d *schema.ResourceData, pageIndex int, widgetIndex int, widgetType string) *dashboards.DashboardWidgetTooltip {

	tooltipPath := fmt.Sprintf("page.%d.%s.%d.tooltip", pageIndex, widgetType, widgetIndex)
	if tooltipData, ok := d.GetOk(tooltipPath); ok && len(tooltipData.([]interface{})) > 0 {
		tooltipList := tooltipData.([]interface{})
		if len(tooltipList) > 0 && tooltipList[0] != nil {
			tooltipMap := tooltipList[0].(map[string]interface{})

			var tooltip dashboards.DashboardWidgetTooltip
			if mode, ok := tooltipMap["mode"]; ok {
				tooltip.Mode = mode.(string)
			}

			return &tooltip
		}
	}

	return nil
}

func expandDashboardWidgetConfigurationBillboardSettingsInput(d *schema.ResourceData, pageIndex int, widgetIndex int) *dashboards.DashboardWidgetBillboardSettings {
	billboardSettingsPath := fmt.Sprintf("page.%d.widget_billboard.%d.billboard_settings", pageIndex, widgetIndex)
	if billboardSettingsData, ok := d.GetOk(billboardSettingsPath); ok && len(billboardSettingsData.([]interface{})) > 0 {
		billboardSettingsList := billboardSettingsData.([]interface{})
		if len(billboardSettingsList) > 0 && billboardSettingsList[0] != nil {
			billboardSettingsMap := billboardSettingsList[0].(map[string]interface{})

			var billboardSettings dashboards.DashboardWidgetBillboardSettings

			// Handle link configuration
			if linkData, ok := billboardSettingsMap["link"]; ok && len(linkData.([]interface{})) > 0 {
				linkList := linkData.([]interface{})
				if len(linkList) > 0 && linkList[0] != nil {
					linkMap := linkList[0].(map[string]interface{})
					var link dashboards.DashboardWidgetBillboardLink

					if title, ok := linkMap["title"]; ok {
						link.Title = title.(string)
					}
					if url, ok := linkMap["url"]; ok {
						link.URL = url.(string)
					}
					if newTab, ok := linkMap["new_tab"]; ok {
						link.NewTab = newTab.(bool)
					}

					billboardSettings.Link = &link
				}
			}

			// Handle visual configuration
			if visualData, ok := billboardSettingsMap["visual"]; ok && len(visualData.([]interface{})) > 0 {
				visualList := visualData.([]interface{})
				if len(visualList) > 0 && visualList[0] != nil {
					visualMap := visualList[0].(map[string]interface{})
					var visual dashboards.DashboardWidgetBillboardVisual

					if alignment, ok := visualMap["alignment"]; ok {
						visual.Alignment = dashboards.DashboardBillboardAlignmentType(alignment.(string))
					}
					if display, ok := visualMap["display"]; ok {
						visual.Display = dashboards.DashboardBillboardDisplayType(display.(string))
					}

					billboardSettings.Visual = &visual
				}
			}

			// Handle grid options configuration
			if gridOptionsData, ok := billboardSettingsMap["grid_options"]; ok && len(gridOptionsData.([]interface{})) > 0 {
				gridOptionsList := gridOptionsData.([]interface{})
				if len(gridOptionsList) > 0 && gridOptionsList[0] != nil {
					gridOptionsMap := gridOptionsList[0].(map[string]interface{})
					var gridOptions dashboards.DashboardWidgetBillboardGridOptions

					if value, ok := gridOptionsMap["value"]; ok {
						gridOptions.Value = value.(int)
					}
					if label, ok := gridOptionsMap["label"]; ok {
						gridOptions.Label = label.(int)
					}
					if columns, ok := gridOptionsMap["columns"]; ok {
						gridOptions.Columns = columns.(int)
					}

					billboardSettings.GridOptions = &gridOptions
				}
			}

			return &billboardSettings
		}
	}

	return nil
}

func flattenDashboardWidgetTooltip(tooltip *dashboards.DashboardWidgetTooltip) []interface{} {
	if tooltip == nil {
		return nil
	}

	var tooltipFetched = make(map[string]interface{})
	var tooltipFetchedInterface []interface{}

	if tooltip.Mode != "" {
		tooltipFetched["mode"] = tooltip.Mode
	}

	tooltipFetchedInterface = append(tooltipFetchedInterface, tooltipFetched)
	return tooltipFetchedInterface
}

func flattenDashboardWidgetBillboardSettings(billboardSettings *dashboards.DashboardWidgetBillboardSettings) []interface{} {
	if billboardSettings == nil {
		return nil
	}

	var billboardSettingsFetched = make(map[string]interface{})
	var billboardSettingsFetchedInterface []interface{}

	// Handle link configuration
	if billboardSettings.Link != nil {
		var linkFetched = make(map[string]interface{})
		if billboardSettings.Link.Title != "" {
			linkFetched["title"] = billboardSettings.Link.Title
		}
		if billboardSettings.Link.URL != "" {
			linkFetched["url"] = billboardSettings.Link.URL
		}
		linkFetched["new_tab"] = billboardSettings.Link.NewTab

		billboardSettingsFetched["link"] = []interface{}{linkFetched}
	}

	// Handle visual configuration
	if billboardSettings.Visual != nil {
		var visualFetched = make(map[string]interface{})
		if billboardSettings.Visual.Alignment != "" {
			visualFetched["alignment"] = string(billboardSettings.Visual.Alignment)
		}
		if billboardSettings.Visual.Display != "" {
			visualFetched["display"] = string(billboardSettings.Visual.Display)
		}

		billboardSettingsFetched["visual"] = []interface{}{visualFetched}
	}

	// Handle grid options configuration
	if billboardSettings.GridOptions != nil {
		var gridOptionsFetched = make(map[string]interface{})
		if billboardSettings.GridOptions.Value != 0 {
			gridOptionsFetched["value"] = billboardSettings.GridOptions.Value
		}
		if billboardSettings.GridOptions.Label != 0 {
			gridOptionsFetched["label"] = billboardSettings.GridOptions.Label
		}
		if billboardSettings.GridOptions.Columns != 0 {
			gridOptionsFetched["columns"] = billboardSettings.GridOptions.Columns
		}

		billboardSettingsFetched["grid_options"] = []interface{}{gridOptionsFetched}
	}

	billboardSettingsFetchedInterface = append(billboardSettingsFetchedInterface, billboardSettingsFetched)
	return billboardSettingsFetchedInterface
}

func expandDashboardWidgetFormulas(w map[string]interface{}) []*dashboards.DashboardWidgetFormula {
	formulasInterface, ok := w["formulas"]
	if !ok {
		return nil
	}
	formulasList, ok := formulasInterface.([]interface{})
	if !ok || len(formulasList) == 0 {
		return nil
	}
	out := make([]*dashboards.DashboardWidgetFormula, 0, len(formulasList))
	for _, f := range formulasList {
		fm, ok := f.(map[string]interface{})
		if !ok {
			continue
		}
		formula := &dashboards.DashboardWidgetFormula{}
		if expr, ok := fm["expression"].(string); ok {
			formula.Expression = expr
		}
		if alias, ok := fm["alias"].(string); ok {
			formula.Alias = alias
		}
		out = append(out, formula)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func flattenDashboardWidgetFormulas(formulas []*dashboards.DashboardWidgetFormula) []interface{} {
	if len(formulas) == 0 {
		return nil
	}
	out := make([]interface{}, 0, len(formulas))
	for _, f := range formulas {
		if f == nil {
			continue
		}
		m := map[string]interface{}{
			"expression": f.Expression,
			"alias":      f.Alias,
		}
		out = append(out, m)
	}
	return out
}
