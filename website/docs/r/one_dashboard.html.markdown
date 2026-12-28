---
layout: "newrelic"
page_title: "New Relic: newrelic_one_dashboard"
sidebar_current: "docs-newrelic-resource-one-dashboard"
description: |-
  Create and manage New Relic One dashboards with multiple pages, variables, and 15 widget types.
---

# Resource: newrelic\_one\_dashboard

`newrelic_one_dashboard` creates and manages dashboards in New Relic. Each dashboard can span multiple pages, support dashboard-level template variables, and contain up to 15 different widget types — from time-series charts to treemaps — each driven by [NRQL](https://docs.newrelic.com/docs/query-your-data/nrql-new-relic-query-language/get-started/introduction-nrql-new-relics-query-language/) queries.

For general documentation on New Relic dashboards, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

## Example Usage

```hcl
resource "newrelic_one_dashboard" "example" {
  name        = "Application Performance"
  permissions = "public_read_only"

  page {
    name = "Overview"

    widget_billboard {
      title  = "Requests per minute"
      row    = 1
      column = 1
      width  = 4
      height = 3

      nrql_query {
        account_id = YOUR_ACCOUNT_ID
        query      = "FROM Transaction SELECT rate(count(*), 1 minute) WHERE appName = {{appName}}"
      }

      critical = "100"
      warning  = "80"
    }

    widget_line {
      title  = "Transaction Duration"
      row    = 1
      column = 5
      width  = 8
      height = 3

      nrql_query {
        account_id = YOUR_ACCOUNT_ID
        query      = "FROM Transaction SELECT average(duration) FACET appName TIMESERIES SINCE 1 hour ago"
      }

      y_axis_left_scale = "linear"

      chart_styles {
        line_interpolation = "smooth"
        line_widths {
          line_width = 1.5
        }
        point_types {
          point_type = "circle"
        }
      }

      tooltip {
        mode = "single"
      }
    }

    widget_table {
      title  = "Top Transactions"
      row    = 4
      column = 1
      width  = 12
      height = 4

      nrql_query {
        account_id = YOUR_ACCOUNT_ID
        query      = "FROM Transaction SELECT count(*), average(duration) FACET name SINCE 1 day ago"
      }

      hidden_columns {
        column_name = "timestamp"
      }
    }
  }

  variable {
    name                 = "appName"
    title                = "Application"
    type                 = "nrql"
    replacement_strategy = "identifier"
    is_multi_selection   = false

    nrql_query {
      account_ids = [YOUR_ACCOUNT_ID]
      query       = "FROM Transaction SELECT uniques(appName) SINCE 1 day ago"
    }
  }
}
```

---

## Resource Arguments

The following arguments are supported by the `newrelic_one_dashboard` resource.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | The title of the dashboard, displayed at the top of the page in New Relic. |
| `page` | Yes | block | One or more page blocks that define the dashboard tabs. See [`page`](#dashboard-pages-schema). |
| `account_id` | No | int | The account in which to create the dashboard. Defaults to the provider-level account. |
| `description` | No | string | A short description of the dashboard, shown in the dashboard list view. |
| `permissions` | No | string | Controls who can view and edit the dashboard. Valid values: `private`, `public_read_only`, `public_read_write`. Defaults to `public_read_only`. |
| `variable` | No | block | One or more dashboard-level template variables. See [`variable`](#dashboard-variables-schema). |

---

## Attributes Exported

The following attributes are computed and exported after the resource is created.

| Attribute | Type | Description |
|-----------|------|-------------|
| `guid` | string | The unique entity GUID of the dashboard, used for imports and cross-resource references. |
| `permalink` | string | The full URL to open this dashboard in New Relic. |

---

## Dashboard Pages: Schema

Each `page` block defines one tab of the dashboard. Dashboards must have at least one page, and each page can contain any number of widget blocks.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | The page title, shown as the tab label at the top of the dashboard. |
| `description` | No | string | A short description of the page, visible in the page settings panel. |

Each page may contain any number of widget blocks. See [Widget Types](#dashboard-pages-widgets-and-supported-types).

## Understanding the Dashboard Structure

A `newrelic_one_dashboard` resource has a fixed three-level hierarchy. `page` and `variable` blocks are siblings at the top level of the resource — variables are **not** nested inside pages.

```hcl
resource "newrelic_one_dashboard" "example" {
  # Level 1 — Dashboard
  name        = "My Dashboard"
  permissions = "public_read_only"

  variable {
    # Variables sit at Level 1, alongside page blocks.
    # They are referenced in widget NRQL queries as {{variableName}}.
    name  = "appName"
    type  = "nrql"
    title = "Application"
    # ...
  }

  variable {
    # Additional variables follow the same pattern.
    name  = "env"
    type  = "enum"
    title = "Environment"
    # ...
  }

  page {
    # Level 2 — Page (one tab of the dashboard)
    name = "Overview"

    widget_line {
      # Level 3 — Widget (positioned by row, column, width, height)
      title  = "Transaction Duration"
      row    = 1
      column = 1
      width  = 12
      height = 4
      # ...
    }

    widget_billboard {
      title  = "Error Rate"
      row    = 5  # starts after the line widget above (row 1, height 4)
      column = 1
      width  = 4
      height = 3
      # ...
    }

    # ... more widgets
  }

  page {
    # Additional pages add more tabs.
    name = "Infrastructure"
    # ...
  }
}
```

**Key rules:**

- **Level 1 — Dashboard:** The resource itself. Set `name`, `permissions`, `account_id`, `description`, and all `variable` blocks here. Variables are scoped to the entire dashboard and available on all pages.
- **Level 2 — Page:** Each `page` block creates one tab. A dashboard must have at least one `page`. Pages render in the order they appear in your configuration.
- **Level 3 — Widget:** Widget blocks (`widget_line`, `widget_billboard`, etc.) live inside a `page` block. Each widget is positioned using `row`, `column`, `width`, and `height`. The provider automatically sorts widgets of the same type by row then column when reading state, so a stable layout no longer depends on the order widgets appear in your configuration. **However, it is still strongly recommended to list widgets of the same type in ascending row-then-column order** — the provider will raise a validation error if same-type widgets are out of order, since this is almost always a layout mistake that would cause unexpected positioning.

---

## Dashboard Pages: Widgets and Supported Types

Each widget block is placed on a page by its `row`, `column`, `width`, and `height` coordinates. All 15 widget types share a base set of attributes; some types add their own type-specific attributes on top.

| | | | |
|---|---|---|---|
| [`widget_area`](#widget_area-argument-reference) | [`widget_bar`](#widget_bar-argument-reference) | [`widget_billboard`](#widget_billboard-argument-reference) | [`widget_bullet`](#widget_bullet-argument-reference) |
| [`widget_funnel`](#widget_funnel-argument-reference) | [`widget_heatmap`](#widget_heatmap-argument-reference) | [`widget_histogram`](#widget_histogram-argument-reference) | [`widget_json`](#widget_json-argument-reference) |
| [`widget_line`](#widget_line-argument-reference) | [`widget_log_table`](#widget_log_table-argument-reference) | [`widget_markdown`](#widget_markdown-argument-reference) | [`widget_pie`](#widget_pie-argument-reference) |
| [`widget_stacked_bar`](#widget_stacked_bar-argument-reference) | [`widget_table`](#widget_table-argument-reference) | [`widget_treemap`](#widget_treemap-argument-reference) | |

---

## Dashboard Pages: Widget Attribute Glossary

This section documents every widget attribute in one place. For the full per-widget argument lists with examples, see [Per-Widget Argument Reference](#dashboard-pages-per-widget-argument-reference).

### Common Widget Attributes

The following attributes are available on every widget type (except [`widget_markdown`](#widget_markdown-argument-reference), which omits `nrql_query` and uses `text` instead).

| Attribute | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `title` | string | Yes | — | The widget title displayed in the header bar. |
| `row` | int | Yes | — | The starting row position of the widget (1-indexed). The provider sorts same-type widgets by row then column when reading state; list same-type widgets in this order to avoid a validation error. |
| `column` | int | Yes | — | The starting column position of the widget (1–12). |
| `width` | int | No | `4` | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | `3` | The height of the widget in dashboard rows. Minimum value is `1`. |
| `nrql_query` | block | Yes* | — | One or more NRQL query blocks that power this widget. Not used by [`widget_markdown`](#widget_markdown-argument-reference). See [`nrql_query`](#nrql_query). |
| `description` | string | No | — | A short description shown on the widget card. No default. |
| `link` | string | No | — | A URL that the widget title links to when clicked. No default. |
| `ignore_time_range` | bool | No | — | When `true`, this widget ignores the dashboard time picker and uses its own query time range. |
| `facet_show_other_series` | bool | No | — | When `true`, shows an aggregated "Other" series in faceted results for values not in the top N. |
| `legend_enabled` | bool | No | `true` | Controls whether the chart legend is shown below the widget. |
| `legend_position` | string | No | `bottom` | Position of the legend. Valid values: `bottom`, `left`, `right`. |
| `y_axis_left_min` | float | No | — | The minimum value displayed on the left Y-axis. No default. |
| `y_axis_left_max` | float | No | — | The maximum value displayed on the left Y-axis. No default. |
| `refresh_rate` | string | No | — | The auto-refresh interval for the widget (e.g. `"30"` seconds). No default. |
| `null_values` | block | No | — | Controls how null data points are rendered in the chart. See [`null_values`](#null_values). |
| `units` | block | No | — | Attaches unit labels to chart series. See [`units`](#units). |
| `colors` | block | No | — | Overrides the default colors for chart series. See [`colors`](#colors). |
| `chart_styles` | block | No | — | Controls line width, gradient fill, and point markers. See [`chart_styles`](#chart_styles). |
| `data_format` | block | No | — | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | — | Sets the default sort column and direction for table widgets. See [`initial_sorting`](#initial_sorting). |
| `id` | string | Computed | — | The widget's internal ID, assigned by New Relic after creation. |

### Attributes Supported by Select Widgets

The following attributes are only available on specific widget types as indicated.

| Attribute | Type | Description | Supported Widgets |
|-----------|------|-------------|-------------------|
| `y_axis_left_scale` | string | Sets the Y-axis scale type. Valid values: `linear`, `logarithmic`. | [`widget_line`](#widget_line-argument-reference) |
| `y_axis_left_zero` | bool | When `true`, fits the Y-axis to the data range instead of forcing it to start at zero. | [`widget_line`](#widget_line-argument-reference) |
| `y_axis_right` | block | Configures a secondary right-side Y-axis. See [`y_axis_right`](#y_axis_right). | [`widget_line`](#widget_line-argument-reference) |
| `is_label_visible` | bool | When `true`, shows threshold labels directly on the chart. | [`widget_line`](#widget_line-argument-reference) |
| `threshold` | block | Adds visual threshold bands or column coloring. See [`threshold (line)`](#threshold-line) or [`threshold (table)`](#threshold-table). | [`widget_line`](#widget_line-argument-reference), [`widget_table`](#widget_table-argument-reference) |
| `tooltip` | block | Controls how data point tooltips appear on hover. See [`tooltip`](#tooltip). | [`widget_area`](#widget_area-argument-reference), [`widget_line`](#widget_line-argument-reference), [`widget_stacked_bar`](#widget_stacked_bar-argument-reference) |
| `chart_types` | block | Overrides the chart type for individual series in a combo chart. See [`chart_types`](#chart_types). | [`widget_area`](#widget_area-argument-reference), [`widget_line`](#widget_line-argument-reference), [`widget_stacked_bar`](#widget_stacked_bar-argument-reference) |
| `unstable_chart_types` | block | Deprecated. Use `chart_types` instead. | [`widget_area`](#widget_area-argument-reference), [`widget_line`](#widget_line-argument-reference), [`widget_stacked_bar`](#widget_stacked_bar-argument-reference) |
| `chart_styles.line_widths` | block | Sets global and per-series line width. See [`chart_styles`](#chart_styles). | [`widget_line`](#widget_line-argument-reference) |
| `chart_styles.point_types` | block | Sets global and per-series point markers. See [`chart_styles`](#chart_styles). | [`widget_line`](#widget_line-argument-reference), [`widget_area`](#widget_area-argument-reference) |
| `chart_styles.line_interpolation` | string | Sets the line curve style. Valid values: `linear`, `smooth`, `stepBefore`, `stepAfter`. | [`widget_line`](#widget_line-argument-reference), [`widget_area`](#widget_area-argument-reference), [`widget_billboard`](#widget_billboard-argument-reference), [`widget_pie`](#widget_pie-argument-reference), [`widget_histogram`](#widget_histogram-argument-reference) |
| `chart_styles.gradient` | block | Enables gradient fill beneath the chart line. | All except [`widget_stacked_bar`](#widget_stacked_bar-argument-reference) (which supports `gradient` but not `line_interpolation`) |
| `linked_entity_guids` | list(string) | A list of related dashboard entity GUIDs for cross-dashboard filtering. | [`widget_bar`](#widget_bar-argument-reference), [`widget_heatmap`](#widget_heatmap-argument-reference), [`widget_pie`](#widget_pie-argument-reference), [`widget_table`](#widget_table-argument-reference) |
| `filter_current_dashboard` | bool | When `true`, clicking a facet value filters all widgets on the current page. | [`widget_bar`](#widget_bar-argument-reference), [`widget_heatmap`](#widget_heatmap-argument-reference), [`widget_pie`](#widget_pie-argument-reference), [`widget_table`](#widget_table-argument-reference) |
| `hidden_columns` | block | Specifies columns to hide in a table widget. See [`hidden_columns`](#hidden_columns). | [`widget_table`](#widget_table-argument-reference) |
| `billboard_settings` | block | Controls the display layout of a billboard widget. See [`billboard_settings`](#billboard_settings). | [`widget_billboard`](#widget_billboard-argument-reference) |
| `critical` | string | The threshold value above which the billboard background turns red. | [`widget_billboard`](#widget_billboard-argument-reference) |
| `warning` | string | The threshold value above which the billboard background turns yellow. | [`widget_billboard`](#widget_billboard-argument-reference) |
| `limit` | float | The target or goal value shown as the bullet chart's reference line. | [`widget_bullet`](#widget_bullet-argument-reference) |
| `text` | string | Markdown-formatted content for the widget. Replaces `nrql_query` for this widget type. | [`widget_markdown`](#widget_markdown-argument-reference) |
| `colors.group_color_mode` | string | Sets the color grouping mode. Valid values: `categorical`, `sequential`. | [`widget_treemap`](#widget_treemap-argument-reference) |
| `formulas` | block | Defines arithmetic expressions that combine two or more data series from the widget's NRQL queries. See [`formulas`](#formulas). | [`widget_line`](#widget_line-argument-reference), [`widget_area`](#widget_area-argument-reference), [`widget_bar`](#widget_bar-argument-reference), [`widget_stacked_bar`](#widget_stacked_bar-argument-reference), [`widget_billboard`](#widget_billboard-argument-reference), [`widget_pie`](#widget_pie-argument-reference) |

---

## Dashboard Pages: Per-Widget Argument Reference

Each widget type is documented below in a collapsible section. Click a widget name to expand its full argument reference and an HCL example.

<details>
<summary><i>widget_area</i></summary>

### widget\_area: Argument Reference

The [`widget_area`](#widget_area-argument-reference) block renders a stacked area chart, useful for showing volume and proportional trends over time. For more information on New Relic dashboards, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `tooltip` | block | No | Controls how data point tooltips appear on hover. Valid modes: `all`, `single`, `hidden`. See [`tooltip`](#tooltip). |
| `chart_types` | block | No | Overrides the chart type for individual series in a combo chart. See [`chart_types`](#chart_types). |
| `chart_styles` | block | No | Controls gradient fill, line interpolation, and point markers. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Defines arithmetic expressions combining query series. See [`formulas`](#formulas). |

```hcl
widget_area {
  title  = "CPU and Memory Over Time"
  row    = 1
  column = 1
  width  = 8
  height = 4

  nrql_query {
    account_id = var.account_id
    query      = "FROM SystemSample SELECT average(cpuPercent), average(memoryUsedPercent) TIMESERIES SINCE 1 hour ago"
  }

  tooltip {
    mode = "all"
  }

  chart_styles {
    gradient {
      enabled = true
    }
    point_types {
      point_type = "circle"
    }
  }
}
```

</details>

<details>
<summary><i>widget_bar</i></summary>

### widget\_bar: Argument Reference

The [`widget_bar`](#widget_bar-argument-reference) block renders a horizontal or vertical bar chart, ideal for comparing values across facets or categories. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `linked_entity_guids` | list(string) | No | A list of related dashboard entity GUIDs for cross-dashboard filtering. |
| `filter_current_dashboard` | bool | No | When `true`, clicking a bar filters all widgets on the current page. |
| `chart_styles` | block | No | Controls gradient styling. Supports `gradient` only. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Defines arithmetic expressions combining query series. See [`formulas`](#formulas). |

```hcl
widget_bar {
  title  = "Requests by App"
  row    = 1
  column = 1
  width  = 6
  height = 3

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT count(*) FACET appName SINCE 1 day ago"
  }

  filter_current_dashboard = true
}
```

</details>

<details>
<summary><i>widget_billboard</i></summary>

### widget\_billboard: Argument Reference

The [`widget_billboard`](#widget_billboard-argument-reference) block renders a large single-value display, optionally with warning and critical thresholds that change the widget's background color. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `critical` | string | No | The value at which the billboard background turns red. |
| `warning` | string | No | The value at which the billboard background turns yellow. |
| `billboard_settings` | block | No | Controls the display layout and link configuration of the billboard. See [`billboard_settings`](#billboard_settings). |
| `chart_styles` | block | No | Controls gradient and line interpolation styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Defines arithmetic expressions combining query series. See [`formulas`](#formulas). |

```hcl
widget_billboard {
  title  = "Error Rate"
  row    = 1
  column = 1
  width  = 3
  height = 3

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT percentage(count(*), WHERE error IS true) AS 'Error %' SINCE 30 minutes ago"
  }

  critical = "5"
  warning  = "2"

  billboard_settings {
    visual {
      alignment = "STACKED"
      display   = "ALL"
    }
  }
}
```

</details>

<details>
<summary><i>widget_bullet</i></summary>

### widget\_bullet: Argument Reference

The [`widget_bullet`](#widget_bullet-argument-reference) block renders a bullet chart for measuring a single value against a predefined goal. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `limit` | float | Yes | The target or goal value shown as the bullet chart's reference line. |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `chart_styles` | block | No | Controls gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |

```hcl
widget_bullet {
  title  = "Uptime vs Target"
  row    = 2
  column = 1
  width  = 4
  height = 3

  nrql_query {
    account_id = var.account_id
    query      = "FROM SyntheticCheck SELECT percentage(count(*), WHERE result = 'SUCCESS') AS 'Uptime %' SINCE 7 days ago"
  }

  limit = 99.9
}
```

</details>

<details>
<summary><i>widget_funnel</i></summary>

### widget\_funnel: Argument Reference

The [`widget_funnel`](#widget_funnel-argument-reference) block renders a funnel visualization for tracking conversion rates across a sequence of steps. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `chart_styles` | block | No | Controls gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |

```hcl
widget_funnel {
  title  = "Checkout Conversion"
  row    = 3
  column = 1
  width  = 6
  height = 4

  nrql_query {
    account_id = var.account_id
    query      = "FROM PageView SELECT funnel(session, WHERE pageUrl LIKE '%cart%' AS 'Cart', WHERE pageUrl LIKE '%checkout%' AS 'Checkout', WHERE pageUrl LIKE '%confirmation%' AS 'Purchase') SINCE 1 day ago"
  }
}
```

</details>

<details>
<summary><i>widget_heatmap</i></summary>

### widget\_heatmap: Argument Reference

The [`widget_heatmap`](#widget_heatmap-argument-reference) block renders a heatmap showing the distribution of values across facets and time buckets. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `linked_entity_guids` | list(string) | No | A list of related dashboard entity GUIDs for cross-dashboard filtering. |
| `filter_current_dashboard` | bool | No | When `true`, clicking a cell filters all widgets on the current page. |
| `chart_styles` | block | No | Controls gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |

```hcl
widget_heatmap {
  title  = "Response Time Distribution"
  row    = 2
  column = 1
  width  = 8
  height = 4

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT histogram(duration, 10, 20) FACET appName SINCE 1 hour ago"
  }
}
```

</details>

<details>
<summary><i>widget_histogram</i></summary>

### widget\_histogram: Argument Reference

The [`widget_histogram`](#widget_histogram-argument-reference) block renders a histogram showing the frequency distribution of a measured value across defined buckets. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `chart_styles` | block | No | Controls gradient and line interpolation styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |

```hcl
widget_histogram {
  title  = "Duration Distribution"
  row    = 2
  column = 9
  width  = 4
  height = 4

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT histogram(duration, 50, 10) SINCE 1 hour ago"
  }
}
```

</details>

<details>
<summary><i>widget_json</i></summary>

### widget\_json: Argument Reference

The [`widget_json`](#widget_json-argument-reference) block renders the raw JSON output of a NRQL query, useful for inspecting the full structure of event data. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `chart_styles` | block | No | Controls gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |

```hcl
widget_json {
  title  = "Raw Event Data"
  row    = 5
  column = 1
  width  = 12
  height = 4

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT * LIMIT 10 SINCE 5 minutes ago"
  }
}
```

</details>

<details>
<summary><i>widget_line</i></summary>

### widget\_line: Argument Reference

The [`widget_line`](#widget_line-argument-reference) block renders a time-series line chart. It is the most feature-rich widget type, with full support for dual Y-axes, thresholds, tooltip control, combo chart overrides, and line and point styling. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `y_axis_left_zero` | bool | No | When `true`, forces the left Y-axis to start at zero. |
| `y_axis_left_scale` | string | No | Sets the left Y-axis scale type. Valid values: `linear`, `logarithmic`. |
| `y_axis_right` | block | No | Configures a secondary right-side Y-axis. See [`y_axis_right`](#y_axis_right). |
| `is_label_visible` | bool | No | When `true`, shows threshold labels directly on the chart. |
| `threshold` | block | No | Adds visual threshold bands to the chart. See [`threshold (line)`](#threshold-line). |
| `tooltip` | block | No | Controls how data point tooltips appear on hover. See [`tooltip`](#tooltip). |
| `chart_types` | block | No | Overrides the chart type for individual series in a combo chart. See [`chart_types`](#chart_types). |
| `chart_styles` | block | No | Controls gradient fill, line interpolation, line widths, and point markers. See [`chart_styles`](#chart_styles). |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Defines arithmetic expressions combining query series. See [`formulas`](#formulas). |

```hcl
widget_line {
  title  = "Service Latency"
  row    = 1
  column = 1
  width  = 12
  height = 4

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT average(duration), percentile(duration, 95) TIMESERIES SINCE 1 hour ago"
  }

  y_axis_left_scale = "logarithmic"
  legend_enabled    = true

  chart_styles {
    line_interpolation = "smooth"
    gradient {
      enabled = true
    }
    line_widths {
      line_width = 1.5
    }
    point_types {
      point_type = "circle"
    }
  }

  tooltip {
    mode = "all"
  }

  threshold {
    name     = "SLA Breach"
    from     = "0.5"
    to       = "1.0"
    severity = "WARNING"
  }
}
```

</details>

<details>
<summary><i>widget_log_table</i></summary>

### widget\_log\_table: Argument Reference

The [`widget_log_table`](#widget_log_table-argument-reference) block renders a streaming log table for displaying log data in a structured, scrollable format. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `chart_styles` | block | No | Controls gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |

```hcl
widget_log_table {
  title  = "Recent Errors"
  row    = 6
  column = 1
  width  = 12
  height = 5

  nrql_query {
    account_id = var.account_id
    query      = "FROM Log SELECT * WHERE level = 'ERROR' SINCE 30 minutes ago LIMIT 100"
  }
}
```

</details>

<details>
<summary><i>widget_markdown</i></summary>

### widget\_markdown: Argument Reference

The [`widget_markdown`](#widget_markdown-argument-reference) block renders static Markdown-formatted text. It does not use NRQL queries and is typically used for dashboard descriptions, instructions, or section headers.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `text` | string | Yes | The Markdown-formatted content to display. Replaces `nrql_query` for this widget type. |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |

```hcl
widget_markdown {
  title  = "About This Dashboard"
  row    = 1
  column = 1
  width  = 4
  height = 3

  text = <<-EOT
    ## Overview
    This dashboard tracks **application performance** for the `{{appName}}` service.

    - P95 latency target: **500ms**
    - Error rate target: **< 1%**
    - Uptime SLA: **99.9%**
  EOT
}
```

</details>

<details>
<summary><i>widget_pie</i></summary>

### widget\_pie: Argument Reference

The [`widget_pie`](#widget_pie-argument-reference) block renders a pie or donut chart for showing proportional breakdowns across facet values. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `linked_entity_guids` | list(string) | No | A list of related dashboard entity GUIDs for cross-dashboard filtering. |
| `filter_current_dashboard` | bool | No | When `true`, clicking a pie slice filters all widgets on the current page. |
| `chart_styles` | block | No | Controls gradient and line interpolation styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Defines arithmetic expressions combining query series. See [`formulas`](#formulas). |

```hcl
widget_pie {
  title  = "Traffic by Region"
  row    = 2
  column = 9
  width  = 4
  height = 4

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT count(*) FACET regionCode SINCE 1 day ago"
  }

  filter_current_dashboard = true
}
```

</details>

<details>
<summary><i>widget_stacked_bar</i></summary>

### widget\_stacked\_bar: Argument Reference

The [`widget_stacked_bar`](#widget_stacked_bar-argument-reference) block renders a stacked bar chart for showing totals and their composition over time. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `tooltip` | block | No | Controls how data point tooltips appear on hover. See [`tooltip`](#tooltip). |
| `chart_types` | block | No | Overrides the chart type for individual series in a combo chart. See [`chart_types`](#chart_types). |
| `chart_styles` | block | No | Controls gradient styling only. `line_interpolation`, `line_widths`, and `point_types` are not supported on this widget type. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Defines arithmetic expressions combining query series. See [`formulas`](#formulas). |

```hcl
widget_stacked_bar {
  title  = "Requests by Status Code"
  row    = 3
  column = 7
  width  = 6
  height = 4

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT count(*) FACET httpResponseCode TIMESERIES SINCE 1 hour ago"
  }

  chart_styles {
    gradient {
      enabled = true
    }
  }

  tooltip {
    mode = "all"
  }
}
```

</details>

<details>
<summary><i>widget_table</i></summary>

### widget\_table: Argument Reference

The [`widget_table`](#widget_table-argument-reference) block renders a sortable data table, with optional threshold coloring per column and the ability to hide specific columns. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `linked_entity_guids` | list(string) | No | A list of related dashboard entity GUIDs for cross-dashboard filtering. |
| `filter_current_dashboard` | bool | No | When `true`, clicking a table row filters all widgets on the current page. |
| `hidden_columns` | block | No | Specifies columns to hide in the table. Each block requires a `column_name`. See [`hidden_columns`](#hidden_columns). |
| `threshold` | block | No | Applies color coding to a specific column based on value ranges. See [`threshold (table)`](#threshold-table). |
| `chart_styles` | block | No | Controls gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Overrides the default colors for chart series. See [`colors`](#colors). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |

```hcl
widget_table {
  title  = "Slowest Transactions"
  row    = 4
  column = 1
  width  = 12
  height = 4

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT count(*), average(duration) AS 'Avg Duration', max(duration) AS 'Max Duration' FACET name SINCE 1 day ago LIMIT 20"
  }

  hidden_columns {
    column_name = "timestamp"
  }

  threshold {
    column_name = "Avg Duration"
    from        = "0.5"
    to          = "1.0"
    severity    = "WARNING"
  }

  threshold {
    column_name = "Avg Duration"
    from        = "1.0"
    severity    = "CRITICAL"
  }

  initial_sorting {
    name      = "Avg Duration"
    direction = "descending"
  }
}
```

</details>

<details>
<summary><i>widget_treemap</i></summary>

### widget\_treemap: Argument Reference

The [`widget_treemap`](#widget_treemap-argument-reference) block renders a treemap for visualizing hierarchical data as nested rectangles sized by value. `widget_treemap` does not support `chart_styles`. Its `colors` block includes the `group_color_mode` attribute, which is not available on other widget types. For more information, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | The widget title displayed in the header bar. |
| `row` | int | Yes | The starting row position of the widget (1-indexed). |
| `column` | int | Yes | The starting column position of the widget (1–12). |
| `width` | int | No | The width of the widget in dashboard columns (1–12). |
| `height` | int | No | The height of the widget in dashboard rows. |
| `nrql_query` | block | Yes | One or more NRQL query blocks that power this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | A short description shown on the widget card. |
| `link` | string | No | A URL that the widget title links to when clicked. |
| `ignore_time_range` | bool | No | When `true`, this widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | When `true`, shows an aggregated "Other" series in faceted results. |
| `legend_enabled` | bool | No | Controls whether the chart legend is shown. Defaults to `true`. |
| `legend_position` | string | No | Position of the legend. Valid values: `bottom`, `left`, `right`. Defaults to `bottom`. |
| `y_axis_left_min` | float | No | The minimum value displayed on the left Y-axis. |
| `y_axis_left_max` | float | No | The maximum value displayed on the left Y-axis. |
| `refresh_rate` | string | No | The auto-refresh interval for the widget. |
| `colors` | block | No | Controls color overrides including `group_color_mode`. See [`colors (treemap)`](#colors-treemap). |
| `null_values` | block | No | Controls how null data points are rendered. See [`null_values`](#null_values). |
| `units` | block | No | Attaches unit labels to chart series. See [`units`](#units). |
| `data_format` | block | No | Applies formatting rules to table columns or chart series. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Sets the default sort column and direction. See [`initial_sorting`](#initial_sorting). |

```hcl
widget_treemap {
  title  = "Storage by Host"
  row    = 5
  column = 1
  width  = 8
  height = 5

  nrql_query {
    account_id = var.account_id
    query      = "FROM StorageSample SELECT average(diskUsedPercent) FACET hostname SINCE 1 hour ago"
  }

  colors {
    group_color_mode = "sequential"
    color_palette    = "sequentialBlue"
  }
}
```

</details>

---

## Dashboard Pages: Nested Block Reference

This section documents all nested blocks that can appear inside widget or page blocks. Each subsection is collapsible — click a block name to expand its full attribute reference.

<details>
<summary><i>nrql_query</i></summary>

<a id="nrql_query"></a>

### nrql\_query: Nested Attribute Reference

Defines a NRQL query for a widget. Most widgets accept multiple `nrql_query` blocks. For an introduction to NRQL, see the [NRQL documentation](https://docs.newrelic.com/docs/query-your-data/nrql-new-relic-query-language/get-started/introduction-nrql-new-relics-query-language/).

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `query` | Yes | string | The NRQL query string to execute. |
| `account_id` | No | string | The account ID to run the query against, or a JSON-encoded array of account IDs for cross-account queries. Defaults to the provider-level account. |

The `account_id` field accepts either a single account ID (`"1234567"`) or a JSON-encoded array for cross-account queries (`"[1234567, 7654321]"`).

</details>

---

<details>
<summary><i>tooltip</i></summary>

<a id="tooltip"></a>

### tooltip: Nested Attribute Reference

Controls how data point tooltips appear when hovering over the chart.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `mode` | Yes | string | The tooltip display mode. Valid values: `all` (show all series values), `single` (show only the nearest series), `hidden` (disable tooltips entirely). |

Supported by: [`widget_area`](#widget_area-argument-reference), [`widget_line`](#widget_line-argument-reference), [`widget_stacked_bar`](#widget_stacked_bar-argument-reference)

</details>

---

<details>
<summary><i>chart_types</i></summary>

<a id="chart_types"></a>

### chart\_types: Nested Attribute Reference

Overrides the chart type for individual series in a combo chart, allowing you to mix line and area series within the same widget.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `series_overrides` | No | block | A list of per-series overrides. Each block requires `series_name` (string) and `chart_type` (string: `line` or `area`). |

Supported by: [`widget_area`](#widget_area-argument-reference), [`widget_line`](#widget_line-argument-reference), [`widget_stacked_bar`](#widget_stacked_bar-argument-reference)

</details>

---

<details>
<summary><i>chart_styles</i></summary>

<a id="chart_styles"></a>

### chart\_styles: Nested Attribute Reference

Controls the visual appearance of chart lines, points, and fills. The sub-attributes available depend on the widget type — not all widgets support all options.

| Argument | Available on | Type | Description |
|----------|-------------|------|-------------|
| `line_interpolation` | [`widget_line`](#widget_line-argument-reference), [`widget_area`](#widget_area-argument-reference), [`widget_billboard`](#widget_billboard-argument-reference), [`widget_pie`](#widget_pie-argument-reference), [`widget_histogram`](#widget_histogram-argument-reference) | string | Sets the curve style for line charts. Valid values: `linear`, `smooth`, `stepBefore`, `stepAfter`. |
| `gradient` | All except [`widget_treemap`](#widget_treemap-argument-reference) (which has no `chart_styles`) | block | Enables gradient fill. The `enabled` (bool, required) sub-attribute controls whether the gradient is applied. |
| `line_widths` | [`widget_line`](#widget_line-argument-reference) | block | Sets the global line stroke width. Sub-attributes: `line_width` (float 1.0–2.5, step 0.01, default 2.25); `series_overrides` (list of `series_name`, `line_width`) is accepted by the API but is not yet surfaced in the New Relic UI. |
| `point_types` | [`widget_line`](#widget_line-argument-reference), [`widget_area`](#widget_area-argument-reference) | block | Sets the per-series data point marker shape via `series_overrides` (list of `series_name`, `point_type`; accepted values: `none`, `circle`, `square`, `triangle`, `diamond`). The global `point_type` sub-attribute is accepted by the API but is not yet surfaced in the New Relic UI. |

</details>

---

<details>
<summary><i>colors</i></summary>

<a id="colors"></a>

### colors: Nested Attribute Reference

Controls the colors used for chart series. You can set a default color, choose a named palette, or override colors for individual series.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `color` | No | string | A hex color code applied to the default series (e.g. `#FF5733`). |
| `color_palette` | No | string | A named color palette applied to all series. Valid values: `consistent`, `dynamic`, `sequentialBlue`. |
| `series_overrides` | No | block | Per-series color overrides. Each block requires `series_name` (string) and `color` (hex string). |

</details>

---

<details>
<summary><i>colors (treemap)</i></summary>

<a id="colors-treemap"></a>

### colors (treemap): Nested Attribute Reference

The [`widget_treemap`](#widget_treemap-argument-reference) `colors` block includes an additional attribute not available on other widget types.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `color` | No | string | A hex color code applied to the default series. |
| `color_palette` | No | string | A named color palette. Valid values: `consistent`, `dynamic`, `sequentialBlue`. |
| `group_color_mode` | No | string | Controls how colors are assigned to groups in the treemap. Valid values: `categorical`, `sequential`. Defaults to `categorical`. |
| `series_overrides` | No | block | Per-series color overrides. Each block requires `series_name` (string) and `color` (hex string). |

</details>

---

<details>
<summary><i>null_values</i></summary>

<a id="null_values"></a>

### null\_values: Nested Attribute Reference

Controls how null data points are rendered in the chart (for example, as gaps, zeros, or connected lines).

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `null_value` | No | string | The default null value rendering strategy applied to all series. |
| `series_overrides` | No | block | Per-series null value overrides. Each block requires `series_name` (string) and `null_value` (string). |

</details>

---

<details>
<summary><i>units</i></summary>

<a id="units"></a>

### units: Nested Attribute Reference

Attaches unit labels to chart series, displayed in tooltips and axis labels.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `unit` | No | string | The default unit label applied to all series (e.g. `ms`, `%`, `GB`). |
| `series_overrides` | No | block | Per-series unit overrides. Each block requires `series_name` (string) and `unit` (string). |

</details>

---

<details>
<summary><i>data_format</i></summary>

<a id="data_format"></a>

### data\_format: Nested Attribute Reference

Applies formatting rules to table columns or chart series, controlling how numeric values are displayed.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | The name of the column or series to format. |
| `type` | Yes | string | The format type to apply (e.g. `decimal`, `duration`, `humanized`). |
| `format` | No | string | An optional sub-format string for the selected type. |
| `precision` | No | int | The number of decimal places to display. |

</details>

---

<details>
<summary><i>initial_sorting</i></summary>

<a id="initial_sorting"></a>

### initial\_sorting: Nested Attribute Reference

Sets the default sort column and direction for table widgets when the dashboard first loads.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | The name of the column to sort by. |
| `direction` | Yes | string | The sort direction. Valid values: `ascending`, `descending`. |

</details>

---

<details>
<summary><i>hidden_columns</i></summary>

<a id="hidden_columns"></a>

### hidden\_columns: Nested Attribute Reference

Hides specific columns in a [`widget_table`](#widget_table-argument-reference), preventing them from being displayed to users while still allowing them to be used in threshold rules.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `column_name` | Yes | string | The exact name of the column to hide, as returned by the NRQL query. |

Supported by: [`widget_table`](#widget_table-argument-reference) only.

</details>

---

<details>
<summary><i>billboard_settings</i></summary>

<a id="billboard_settings"></a>

### billboard\_settings: Nested Attribute Reference

Controls the display layout and optional link configuration of a [`widget_billboard`](#widget_billboard-argument-reference).

**link block:**

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `title` | No | string | The label text for the link. |
| `url` | No | string | The destination URL for the link. |
| `new_tab` | No | bool | When `true`, opens the link in a new browser tab. |

**visual block:**

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `alignment` | No | string | Controls the billboard layout. Valid values: `STACKED`, `INLINE`. |
| `display` | No | string | Controls which elements are shown. Valid values: `AUTO`, `ALL`, `NONE`, `LABEL`, `VALUE`. |

**grid_options block:**

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `value` | No | int | The grid value setting. |
| `label` | No | int | The grid label setting. |
| `columns` | No | int | The number of grid columns. |

Supported by: [`widget_billboard`](#widget_billboard-argument-reference) only.

</details>

---

<details>
<summary><i>threshold (line)</i></summary>

<a id="threshold-line"></a>

### threshold (line): Nested Attribute Reference

Adds a visual threshold band to a [`widget_line`](#widget_line-argument-reference) chart, highlighting value ranges with color coding.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | No | string | The label shown on the threshold band in the chart. |
| `from` | No | string | The lower bound of the threshold value range. |
| `to` | No | string | The upper bound of the threshold value range. |
| `severity` | No | string | The color coding for this threshold. Valid values: `SUCCESS`, `WARNING`, `UNAVAILABLE`, `SEVERE`, `CRITICAL`. |

Supported by: [`widget_line`](#widget_line-argument-reference) only.

</details>

---

<details>
<summary><i>threshold (table)</i></summary>

<a id="threshold-table"></a>

### threshold (table): Nested Attribute Reference

Applies color coding to a specific column in a [`widget_table`](#widget_table-argument-reference) based on value ranges.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `column_name` | No | string | The name of the column to apply threshold coloring to. |
| `from` | No | string | The lower bound of the threshold value range. |
| `to` | No | string | The upper bound of the threshold value range. |
| `severity` | No | string | The color coding for this threshold. Valid values: `SUCCESS`, `WARNING`, `UNAVAILABLE`, `SEVERE`, `CRITICAL`. |

Supported by: [`widget_table`](#widget_table-argument-reference) only.

</details>

---

<details>
<summary><i>y_axis_right</i></summary>

<a id="y_axis_right"></a>

### y\_axis\_right: Nested Attribute Reference

Configures a secondary Y-axis on the right side of a [`widget_line`](#widget_line-argument-reference) chart, useful for plotting series with different units or value ranges on the same chart.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `y_axis_right_zero` | No | bool | When `true`, forces the right Y-axis to start at zero. |
| `y_axis_right_min` | No | float | The minimum value displayed on the right Y-axis. |
| `y_axis_right_max` | No | float | The maximum value displayed on the right Y-axis. |
| `y_axis_right_scale` | No | string | Sets the right Y-axis scale type. Valid values: `linear`, `logarithmic`. |
| `y_axis_right_series` | No | set(string) | The names of series to plot on the right Y-axis instead of the left. |

Supported by: [`widget_line`](#widget_line-argument-reference) only.

</details>

---

<details>
<summary><i>formulas</i></summary>

<a id="formulas"></a>

### formulas: Nested Attribute Reference

The `formulas` block defines an arithmetic expression that combines two or more data series from the widget's NRQL queries. Each query must use an `AS` alias, and the formula references those aliases by name.

| Attribute | Required | Type | Description |
|-----------|----------|------|-------------|
| `expression` | Yes | string | The arithmetic expression referencing query `AS` aliases (e.g. `errors / requests * 100`). |
| `alias` | No | string | The display name for the computed series in the chart legend. No default. |

```hcl
widget_line {
  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT count(*) AS requests TIMESERIES"
  }

  nrql_query {
    account_id = var.account_id
    query      = "FROM Transaction SELECT filter(count(*), WHERE error IS true) AS errors TIMESERIES"
  }

  formulas {
    expression = "errors / requests * 100"
    alias      = "Error Rate %"
  }
}
```

Supported by: [`widget_line`](#widget_line-argument-reference), [`widget_area`](#widget_area-argument-reference), [`widget_bar`](#widget_bar-argument-reference), [`widget_stacked_bar`](#widget_stacked_bar-argument-reference), [`widget_billboard`](#widget_billboard-argument-reference), [`widget_pie`](#widget_pie-argument-reference)

</details>

---

## Dashboard Variables: Schema

Dashboard-level template variables are referenced in NRQL queries as `{{variableName}}`. They appear as dropdowns or text inputs in the dashboard variables bar, allowing users to filter data without editing queries. For more information, see the [New Relic dashboard variables documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/dashboard-template-variables/).

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | The variable identifier used in `{{name}}` interpolations within NRQL queries. |
| `title` | Yes | string | The display label shown in the dashboard variables bar. |
| `type` | Yes | string | The variable source type. Valid values: `enum`, `nrql`, `string`. |
| `replacement_strategy` | Yes | string | Controls how the selected value is inserted into queries. Valid values: `default`, `identifier`, `number`, `string`. |
| `default_values` | No | list(string) | The default selected values when the dashboard loads. |
| `is_multi_selection` | No | bool | When `true`, allows users to select multiple values. Applies to `nrql` and `enum` types only. |
| `item` | No | block | Defines static selectable options for `enum` type variables. See [`variable > item`](#variable-item). |
| `nrql_query` | No | block | The query configuration for `nrql` type variables. See [`variable > nrql_query`](#variable-nrql_query-nested-attribute-reference). |
| `options` | No | block | Behavioral options for the variable. See [`variable > options`](#variable-options-nested-attribute-reference). |

---

### variable > nrql\_query: Nested Attribute Reference

The `nrql_query` block inside a `variable` block uses a different schema from the widget version — it accepts a list of account IDs rather than a single account ID string.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `query` | Yes | string | The NRQL query that populates the variable's selectable values. |
| `account_ids` | No | list(int) | A list of account IDs to run the query against. Defaults to the provider-level account. |

---

<a id="variable-item"></a>

### variable > item: Nested Attribute Reference

The `item` block defines a static choice for `enum` type variables. Each `item` block represents one selectable option in the variable dropdown.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `value` | Yes | string | The value submitted to NRQL queries when this option is selected. |
| `title` | No | string | The human-readable label shown in the dropdown. Defaults to the `value` if omitted. |

Applies to: `enum` type variables only.

---

<a id="variable-options"></a>

### variable > options: Nested Attribute Reference

The `options` block configures behavioral settings for a dashboard variable, such as whether it should appear in the variables bar or respect the dashboard time picker.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `ignore_time_range` | No | bool | When `true`, the variable query ignores the dashboard time picker and always runs against all available data. Applies to `nrql` type only. |
| `excluded` | No | bool | When `true`, the variable condition is excluded from queries, effectively making it inactive. Applies to `nrql` type only. |
| `show_apply_action` | No | bool | When `true`, shows an Apply button when selecting multiple values, so the dashboard only refreshes on confirmation. |
| `hidden_on_variables_bar` | No | bool | When `true`, hides this variable from the dashboard variables bar while still allowing it to be used in queries. |

---

## Import

Dashboards are imported using their GUID:

```shell
terraform import newrelic_one_dashboard.example <dashboard_guid>
```

The GUID is visible in the dashboard URL and in the `guid` computed attribute after creation.

---

## Things to Note

Keep the following in mind when working with `newrelic_one_dashboard`.

- **Widget ordering:** Widgets must be ordered by row and then by column in your Terraform configuration. Out-of-order widget blocks cause spurious drift on subsequent `terraform plan` runs.
- **Version-gated features:** Some attributes require a minimum provider version. See [Minimum Version Requirements](#minimum-version-requirements).
- You can generate a Terraform configuration for an existing dashboard using the [New Relic CLI](https://github.com/newrelic/newrelic-cli). This command introspects the dashboard via the NerdGraph API and outputs a `newrelic_one_dashboard` resource block that you can paste directly into your Terraform configuration. It is a useful starting point when migrating existing dashboards to infrastructure-as-code.

```shell
newrelic utils terraform dashboard --dashboardGuid <YOUR_DASHBOARD_GUID> --accountId <YOUR_ACCOUNT_ID>
```

---

## Minimum Version Requirements

<a id="minimum-version-requirements"></a>

Some attributes and features were introduced in specific provider versions. If you are using an older provider version, these attributes will not be available.

| Attribute / Feature | Minimum Version |
|---------------------|-----------------|
| `tooltip` | v3.64.0 |
| `billboard_settings` | v3.70.3 |
| `chart_styles.gradient`, `chart_styles.line_interpolation` | v3.81.0 |
| `description`, `link`, `y_axis_left_scale`, `hidden_columns`, `chart_types`, `chart_styles.line_widths`, `chart_styles.point_types`, `colors.color_palette`, `colors.group_color_mode`, `widget_treemap`, `legend_position` | v3.104.2 |

---

## See Also

Related resources and external references.

- [newrelic_one_dashboard_json](one_dashboard_json.html) — manage dashboards using a raw JSON payload instead of HCL blocks
- [New Relic NRQL reference](https://docs.newrelic.com/docs/query-your-data/nrql-new-relic-query-language/get-started/introduction-nrql-new-relics-query-language/)
- [New Relic dashboard variables](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/dashboard-template-variables/)
- [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/)
