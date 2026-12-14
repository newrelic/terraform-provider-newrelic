---
layout: "newrelic"
page_title: "New Relic: newrelic_one_dashboard"
sidebar_current: "docs-newrelic-resource-one-dashboard"
description: |-
  Create and manage New Relic One dashboards with multiple pages, variables, and 15 widget types.
---

# Resource: newrelic\_one\_dashboard

`newrelic_one_dashboard` creates and manages dashboards in New Relic. Each dashboard can span multiple pages, support dashboard-level template variables, and contain up to 15 different widget types — from time-series charts to treemaps — each driven by NRQL queries.

For general documentation on New Relic dashboards, see the [New Relic Dashboards documentation](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/).

## Example Usage

```hcl
resource "newrelic_one_dashboard" "example" {
  name        = "Application Performance"
  permissions = "public_read_only"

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
          line_width = 2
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
}
```

## Argument Reference

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | The dashboard title. |
| `page` | Yes | block | One or more page blocks. See [`page`](#page---nested-attribute-reference). |
| `account_id` | No | int | Account to create the dashboard in. Defaults to the provider account. |
| `description` | No | string | A short description of the dashboard. |
| `permissions` | No | string | Visibility setting. Valid values: `private`, `public_read_only`, `public_read_write`. Defaults to `public_read_only`. |
| `variable` | No | block | Dashboard-level template variables. See [`variable`](#variable---nested-attribute-reference). |

## Computed Attributes

| Attribute | Type | Description |
|-----------|------|-------------|
| `guid` | string | The entity GUID of the dashboard. |
| `permalink` | string | The full URL to the dashboard. |

---

## page - Nested Attribute Reference

Each `page` block defines one tab of the dashboard.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | The page title, shown as the tab label. |
| `description` | No | string | A short description of the page. |
| `guid` | — | string | Computed. The entity GUID of this page. |

Each page may contain any number of widget blocks. See [Widget Types](#widget-types).

---

## variable - Nested Attribute Reference

Dashboard-level template variables are referenced in NRQL queries as `{{variableName}}`.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | The variable identifier used in `{{name}}` interpolations. |
| `title` | Yes | string | Display label shown in the variables bar. |
| `type` | Yes | string | Variable source. Valid values: `enum`, `nrql`, `string`. |
| `replacement_strategy` | Yes | string | How the value is inserted into queries. Valid values: `default`, `identifier`, `number`, `string`. |
| `default_values` | No | list(string) | Default selected values. |
| `is_multi_selection` | No | bool | Allow selecting multiple values. Applies to `nrql` and `enum` types only. |
| `item` | No | block | Enumerated options for `enum` type variables. Each block: `value` (required), `title` (optional). |
| `nrql_query` | No | block | Query configuration for `nrql` type variables. See [`variable nrql_query`](#variable-nrql_query-nested-attribute-reference). |
| `options` | No | block | Behavioral options for the variable. See [`variable options`](#variable-options-nested-attribute-reference). |

### variable nrql_query: Nested Attribute Reference

<a id="variable-nrql_query"></a>

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `query` | Yes | string | The NRQL query that populates variable values. |
| `account_ids` | No | list(int) | Accounts to run the query against. Defaults to the provider account. |

### variable options: Nested Attribute Reference

<a id="variable-options"></a>

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `ignore_time_range` | No | bool | When `true`, the variable query ignores the dashboard time picker. Applies to `nrql` type only. |
| `excluded` | No | bool | When `true`, the variable condition is excluded from queries. Applies to `nrql` type only. |
| `show_apply_action` | No | bool | Show an Apply button when multi-selecting values. |
| `hidden_on_variables_bar` | No | bool | Hide this variable from the dashboard variables bar. |

---

## Widget Types

Each widget block is placed on a page by its `row`, `column`, `width`, and `height` coordinates. All 15 widget types share a base set of attributes; some types add their own.

| Widget Type | Widget Type | Widget Type | Widget Type |
|-------------|-------------|-------------|-------------|
| `widget_area` | `widget_bar` | `widget_billboard` | `widget_bullet` |
| `widget_funnel` | `widget_heatmap` | `widget_histogram` | `widget_json` |
| `widget_line` | `widget_log_table` | `widget_markdown` | `widget_pie` |
| `widget_stacked_bar` | `widget_table` | `widget_treemap` | |

---

## Widget Attribute Glossary

## Common Widget Attributes

The following attributes are available on every widget type (except `widget_markdown`, which omits `nrql_query` and uses `text` instead).

| Attribute | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `title` | string | Yes | — | Widget title displayed in the header. |
| `row` | int | Yes | — | Starting row position (1-indexed). Widgets must be ordered by row then column to avoid drift. |
| `column` | int | Yes | — | Starting column position (1–12). |
| `width` | int | No | `4` | Widget width in columns (1–12). |
| `height` | int | No | `3` | Widget height in rows (minimum 1). |
| `nrql_query` | block | Yes* | — | One or more NRQL queries powering this widget. *Not used by `widget_markdown`. See [`nrql_query`](#nrql_query). |
| `description` | string | No | — | A short description shown on the widget. |
| `link` | string | No | — | URL the widget title links to when clicked. |
| `ignore_time_range` | bool | No | — | When `true`, the widget ignores the dashboard time picker. |
| `facet_show_other_series` | bool | No | — | Show an "Other" series in faceted results. |
| `legend_enabled` | bool | No | `true` | Show or hide the chart legend. |
| `y_axis_left_min` | float | No | — | Minimum value for the left Y-axis. |
| `y_axis_left_max` | float | No | — | Maximum value for the left Y-axis. |
| `refresh_rate` | string | No | — | Auto-refresh interval for the widget. |
| `null_values` | block | No | — | How null values are displayed. See [`null_values`](#null_values). |
| `units` | block | No | — | Unit labels for series. See [`units`](#units). |
| `colors` | block | No | — | Series color overrides. See [`colors`](#colors). |
| `chart_styles` | block | No | — | Line, gradient, and point styling. See [`chart_styles`](#chart_styles). |
| `data_format` | block | No | — | Column formatting rules. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | — | Default sort column and direction. See [`initial_sorting`](#initial_sorting). |
| `id` | string | Computed | — | The widget's internal ID. |

## Attributes Supported by Select Widgets

| Attribute | Type | Description | Supported Widgets |
|-----------|------|-------------|-------------------|
| `y_axis_left_scale` | string | Y-axis scale type. Valid values: `linear`, `logarithmic`. | `widget_line` |
| `y_axis_left_zero` | bool | Fit Y-axis to data range instead of starting at zero. | `widget_line` |
| `y_axis_right` | block | Secondary right-side Y-axis configuration. See [`y_axis_right`](#y_axis_right). | `widget_line` |
| `is_label_visible` | bool | Show threshold labels on the chart. | `widget_line` |
| `threshold` | block | Visual threshold bands. See [`threshold (line)`](#threshold-line) or [`threshold (table)`](#threshold-table). | `widget_line`, `widget_table` |
| `tooltip` | block | Tooltip display mode. See [`tooltip`](#tooltip). | `widget_area`, `widget_line`, `widget_stacked_bar` |
| `chart_types` | block | Per-series chart type overrides for combo charts. See [`chart_types`](#chart_types). | `widget_area`, `widget_line`, `widget_stacked_bar` |
| `unstable_chart_types` | block | Deprecated. Use `chart_types` instead. | `widget_area`, `widget_line`, `widget_stacked_bar` |
| `chart_styles.line_widths` | block | Global and per-series line width. See [`chart_styles`](#chart_styles). | `widget_line`, `widget_area` |
| `chart_styles.point_types` | block | Global and per-series point markers. See [`chart_styles`](#chart_styles). | `widget_line`, `widget_area` |
| `chart_styles.line_interpolation` | string | Line curve style. Valid values: `linear`, `smooth`, `stepBefore`, `stepAfter`. | `widget_line`, `widget_area`, `widget_billboard`, `widget_pie`, `widget_histogram` |
| `chart_styles.gradient` | block | Enable gradient fill. | All except `widget_stacked_bar` (which supports gradient but not `line_interpolation`) |
| `linked_entity_guids` | list(string) | GUIDs of related dashboard entities for cross-filtering. | `widget_bar`, `widget_heatmap`, `widget_pie`, `widget_table` |
| `filter_current_dashboard` | bool | Clicking a facet value filters all widgets on the current page. | `widget_bar`, `widget_heatmap`, `widget_pie`, `widget_table` |
| `hidden_columns` | block | Columns to hide in the table. See [`hidden_columns`](#hidden_columns). | `widget_table` |
| `billboard_settings` | block | Billboard-specific display configuration. See [`billboard_settings`](#billboard_settings). | `widget_billboard` |
| `critical` | string | Threshold value above which the billboard turns red. | `widget_billboard` |
| `warning` | string | Threshold value above which the billboard turns yellow. | `widget_billboard` |
| `limit` | float | Target value shown as the bullet's goal line. | `widget_bullet` |
| `text` | string | Markdown-formatted content (replaces `nrql_query` for this widget). | `widget_markdown` |
| `colors.group_color_mode` | string | Color grouping mode. Valid values: `categorical`, `sequential`. | `widget_treemap` |
| `formulas` | block | Arithmetic expressions combining two or more data series from the widget's NRQL queries. See [`formulas`](#formulas). | `widget_line`, `widget_area`, `widget_bar`, `widget_stacked_bar`, `widget_billboard`, `widget_pie` |

---

## Per-Widget Reference

<details>
<summary>widget_area</summary>

### widget\_area: Argument Reference

The `widget_area` block renders a stacked area chart, useful for showing volume and proportional trends over time.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series for faceted results. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `tooltip` | block | No | Tooltip display mode (`all`, `single`, `hidden`). See [`tooltip`](#tooltip). |
| `chart_types` | block | No | Per-series chart type overrides. See [`chart_types`](#chart_types). |
| `chart_styles` | block | No | Gradient fill, line interpolation, and point styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Arithmetic expressions combining query series. See [`formulas`](#formulas). |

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
<summary>widget_bar</summary>

### widget\_bar: Argument Reference

The `widget_bar` block renders a horizontal or vertical bar chart for comparing values across facets.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `linked_entity_guids` | list(string) | No | Related entity GUIDs for cross-filtering. |
| `filter_current_dashboard` | bool | No | Filter current page on facet click. |
| `chart_styles` | block | No | Gradient styling. Supports `gradient` only. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Arithmetic expressions combining query series. See [`formulas`](#formulas). |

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
<summary>widget_billboard</summary>

### widget\_billboard: Argument Reference

The `widget_billboard` block renders a large single-value display, optionally with warning and critical thresholds that change the widget's background color.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `critical` | string | No | Value at which the widget turns red. |
| `warning` | string | No | Value at which the widget turns yellow. |
| `billboard_settings` | block | No | Display layout and link configuration. See [`billboard_settings`](#billboard_settings). |
| `chart_styles` | block | No | Gradient and line interpolation styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Arithmetic expressions combining query series. See [`formulas`](#formulas). |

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
<summary>widget_bullet</summary>

### widget\_bullet: Argument Reference

The `widget_bullet` block renders a bullet chart for measuring a single value against a goal.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `limit` | float | Yes | The target/goal value shown as the bullet's reference line. |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `chart_styles` | block | No | Gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |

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
<summary>widget_funnel</summary>

### widget\_funnel: Argument Reference

The `widget_funnel` block renders a funnel visualization for tracking conversion steps.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `chart_styles` | block | No | Gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |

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
<summary>widget_heatmap</summary>

### widget\_heatmap: Argument Reference

The `widget_heatmap` block renders a heatmap showing distribution of values across facets and time.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `linked_entity_guids` | list(string) | No | Related entity GUIDs for cross-filtering. |
| `filter_current_dashboard` | bool | No | Filter current page on facet click. |
| `chart_styles` | block | No | Gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |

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
<summary>widget_histogram</summary>

### widget\_histogram: Argument Reference

The `widget_histogram` block renders a histogram showing the frequency distribution of values.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `chart_styles` | block | No | Gradient and line interpolation styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |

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
<summary>widget_json</summary>

### widget\_json: Argument Reference

The `widget_json` block renders raw JSON data returned by a query.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `chart_styles` | block | No | Gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |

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
<summary>widget_line</summary>

### widget\_line: Argument Reference

The `widget_line` block renders a time-series line chart. It is the most feature-rich widget type, with full support for dual Y-axes, thresholds, tooltip control, combo chart overrides, and line/point styling.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `y_axis_left_zero` | bool | No | Force the left Y-axis to start at zero. |
| `y_axis_left_scale` | string | No | Left Y-axis scale. Valid values: `linear`, `logarithmic`. |
| `y_axis_right` | block | No | Right-side secondary Y-axis. See [`y_axis_right`](#y_axis_right). |
| `is_label_visible` | bool | No | Show threshold labels on the chart. |
| `threshold` | block | No | Visual threshold bands. See [`threshold (line)`](#threshold-line). |
| `tooltip` | block | No | Tooltip display mode. See [`tooltip`](#tooltip). |
| `chart_types` | block | No | Per-series chart type overrides. See [`chart_types`](#chart_types). |
| `chart_styles` | block | No | Full styling: gradient, line interpolation, line widths, point types. See [`chart_styles`](#chart_styles). |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Arithmetic expressions combining query series. See [`formulas`](#formulas). |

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
      line_width = 2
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
<summary>widget_log_table</summary>

### widget\_log\_table: Argument Reference

The `widget_log_table` block renders a streaming log table for log data queries.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `chart_styles` | block | No | Gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |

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
<summary>widget_markdown</summary>

### widget\_markdown: Argument Reference

The `widget_markdown` block renders static Markdown-formatted text. It does not use NRQL queries.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `text` | string | Yes | Markdown-formatted content. |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |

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
<summary>widget_pie</summary>

### widget\_pie: Argument Reference

The `widget_pie` block renders a pie or donut chart for showing proportional breakdowns.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `linked_entity_guids` | list(string) | No | Related entity GUIDs for cross-filtering. |
| `filter_current_dashboard` | bool | No | Filter current page on slice click. |
| `chart_styles` | block | No | Gradient and line interpolation styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Arithmetic expressions combining query series. See [`formulas`](#formulas). |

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
<summary>widget_stacked_bar</summary>

### widget\_stacked\_bar: Argument Reference

The `widget_stacked_bar` block renders a stacked bar chart for showing totals and their composition over time.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `tooltip` | block | No | Tooltip display mode. See [`tooltip`](#tooltip). |
| `chart_types` | block | No | Per-series chart type overrides. See [`chart_types`](#chart_types). |
| `chart_styles` | block | No | Gradient styling only (no `line_interpolation`, `line_widths`, or `point_types`). See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |
| `formulas` | block | No | Arithmetic expressions combining query series. See [`formulas`](#formulas). |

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
<summary>widget_table</summary>

### widget\_table: Argument Reference

The `widget_table` block renders a sortable data table, with optional threshold coloring per column and the ability to hide specific columns.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `linked_entity_guids` | list(string) | No | Related entity GUIDs for cross-filtering. |
| `filter_current_dashboard` | bool | No | Filter current page on row click. |
| `hidden_columns` | block | No | Columns to hide. Each block: `column_name` (required). See [`hidden_columns`](#hidden_columns). |
| `threshold` | block | No | Column threshold coloring. See [`threshold (table)`](#threshold-table). |
| `chart_styles` | block | No | Gradient styling. See [`chart_styles`](#chart_styles). |
| `colors` | block | No | Series color overrides. See [`colors`](#colors). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |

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
<summary>widget_treemap</summary>

### widget\_treemap: Argument Reference

The `widget_treemap` block renders a treemap for visualizing hierarchical data as nested rectangles sized by value.

`widget_treemap` does not support `chart_styles`. Its `colors` block includes the `group_color_mode` attribute, which is not available on other widget types.

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `title` | string | Yes | Widget title. |
| `row` | int | Yes | Starting row. |
| `column` | int | Yes | Starting column. |
| `width` | int | No | Width in columns. Defaults to `4`. |
| `height` | int | No | Height in rows. Defaults to `3`. |
| `nrql_query` | block | Yes | One or more NRQL queries powering this widget. See [`nrql_query`](#nrql_query). |
| `description` | string | No | Widget description. |
| `link` | string | No | Clickable URL on the widget title. |
| `ignore_time_range` | bool | No | Ignore the dashboard time picker. |
| `facet_show_other_series` | bool | No | Show "Other" series. |
| `legend_enabled` | bool | No | Show the legend. Defaults to `true`. |
| `y_axis_left_min` | float | No | Left Y-axis minimum. |
| `y_axis_left_max` | float | No | Left Y-axis maximum. |
| `refresh_rate` | string | No | Auto-refresh interval. |
| `colors` | block | No | Color overrides including `group_color_mode`. See [`colors (treemap)`](#colors-treemap). |
| `null_values` | block | No | Null value handling. See [`null_values`](#null_values). |
| `units` | block | No | Unit labels. See [`units`](#units). |
| `data_format` | block | No | Column formatting. See [`data_format`](#data_format). |
| `initial_sorting` | block | No | Default sort. See [`initial_sorting`](#initial_sorting). |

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

## Nested Block Reference

<a id="nrql_query"></a>

### nrql_query: Nested Attribute Reference

Defines a NRQL query for a widget. Most widgets accept multiple `nrql_query` blocks.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `query` | Yes | string | The NRQL query string. |
| `account_id` | No | string | Account ID or JSON-encoded array of account IDs. Defaults to the provider account. |

The `account_id` field accepts either a single account ID (`"1234567"`) or a JSON-encoded array for cross-account queries (`"[1234567, 7654321]"`).

---

### nrql_query (variable): Nested Attribute Reference

The `nrql_query` block inside a `variable` block uses a different schema from the widget version.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `query` | Yes | string | The NRQL query that populates variable values. |
| `account_ids` | No | list(int) | Account IDs to run the query against. Defaults to the provider account. |

---

<a id="tooltip"></a>

### tooltip: Nested Attribute Reference

Controls how data point tooltips appear on hover.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `mode` | Yes | string | Valid values: `all` (show all series), `single` (show nearest series only), `hidden` (disable tooltips). |

Supported by: `widget_area`, `widget_line`, `widget_stacked_bar`

---

<a id="chart_types"></a>

### chart_types: Nested Attribute Reference

Overrides the chart type for individual series in a combo chart.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `series_overrides` | No | block | Per-series overrides. Each block: `series_name` (string), `chart_type` (string: `line` or `area`). |

Supported by: `widget_area`, `widget_line`, `widget_stacked_bar`

---

<a id="chart_styles"></a>

### chart_styles: Nested Attribute Reference

Controls the visual appearance of chart lines, points, and fills. Sub-attributes vary by widget type.

| Argument | Available on | Type | Description |
|----------|-------------|------|-------------|
| `line_interpolation` | `widget_line`, `widget_area`, `widget_billboard`, `widget_pie`, `widget_histogram` | string | Curve style. Valid values: `linear`, `smooth`, `stepBefore`, `stepAfter`. |
| `gradient` | All except `widget_treemap` (which has no `chart_styles`) | block | `enabled` (bool, required) — apply gradient fill to the chart. |
| `line_widths` | `widget_line`, `widget_area` | block | `line_width` (int 1–4), `series_overrides` (list: `series_name`, `line_width`). |
| `point_types` | `widget_line`, `widget_area` | block | `point_type` (string: `none`, `circle`, `square`, `diamond`), `series_overrides` (list: `series_name`, `point_type`). |

---

<a id="colors"></a>

### colors: Nested Attribute Reference

Controls series colors.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `color` | No | string | A hex color code for the default series color. |
| `color_palette` | No | string | A named color palette. Valid values: `consistent`, `dynamic`, `sequentialBlue`. |
| `series_overrides` | No | block | Per-series overrides. Each block: `series_name` (string), `color` (string). |

---

<a id="colors-treemap"></a>

### colors (treemap): Nested Attribute Reference

The `widget_treemap` colors block includes an additional attribute not available on other widget types.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `color` | No | string | A hex color code. |
| `color_palette` | No | string | Valid values: `consistent`, `dynamic`, `sequentialBlue`. |
| `group_color_mode` | No | string | How colors are assigned to groups. Valid values: `categorical`, `sequential`. Defaults to `categorical`. |
| `series_overrides` | No | block | Per-series overrides: `series_name`, `color`. |

---

<a id="null_values"></a>

### null_values: Nested Attribute Reference

Controls how null data points are rendered.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `null_value` | No | string | Default null handling strategy. |
| `series_overrides` | No | block | Per-series overrides. Each block: `series_name` (string), `null_value` (string). |

---

<a id="units"></a>

### units: Nested Attribute Reference

Attaches unit labels to chart series.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `unit` | No | string | Default unit label. |
| `series_overrides` | No | block | Per-series overrides. Each block: `series_name` (string), `unit` (string). |

---

<a id="data_format"></a>

### data_format: Nested Attribute Reference

Applies formatting rules to table columns or chart series.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | Column or series name. |
| `type` | Yes | string | Format type (e.g. `decimal`, `duration`, `humanized`). |
| `format` | No | string | Sub-format string for the type. |
| `precision` | No | int | Number of decimal places. |

---

<a id="initial_sorting"></a>

### initial_sorting: Nested Attribute Reference

Sets the default sort for table widgets.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | Yes | string | Column name to sort by. |
| `direction` | Yes | string | Sort direction. Valid values: `ascending`, `descending`. |

---

<a id="hidden_columns"></a>

### hidden_columns: Nested Attribute Reference

Hides specific columns in a `widget_table`.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `column_name` | Yes | string | The column name to hide. |

Supported by: `widget_table` only

---

<a id="billboard_settings"></a>

### billboard_settings: Nested Attribute Reference

Controls the display layout of a `widget_billboard`.

**link block:**

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `title` | No | string | Link label text. |
| `url` | No | string | Link destination URL. |
| `new_tab` | No | bool | Open the link in a new tab. |

**visual block:**

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `alignment` | No | string | Billboard layout. Valid values: `STACKED`, `INLINE`. |
| `display` | No | string | Which elements to show. Valid values: `AUTO`, `ALL`, `NONE`, `LABEL`, `VALUE`. |

**grid_options block:**

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `value` | No | int | Grid value setting. |
| `label` | No | int | Grid label setting. |
| `columns` | No | int | Number of grid columns. |

Supported by: `widget_billboard` only

---

<a id="threshold-line"></a>

### threshold (line): Nested Attribute Reference

Adds visual threshold bands to a `widget_line` chart.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `name` | No | string | Label shown on the threshold band. |
| `from` | No | string | Lower bound of the threshold range. |
| `to` | No | string | Upper bound of the threshold range. |
| `severity` | No | string | Color coding. Valid values: `SUCCESS`, `WARNING`, `UNAVAILABLE`, `SEVERE`, `CRITICAL`. |

Supported by: `widget_line` only

---

<a id="threshold-table"></a>

### threshold (table): Nested Attribute Reference

Applies color coding to a specific column in a `widget_table`.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `column_name` | No | string | Column to apply the threshold to. |
| `from` | No | string | Lower bound of the threshold range. |
| `to` | No | string | Upper bound of the threshold range. |
| `severity` | No | string | Color coding. Valid values: `SUCCESS`, `WARNING`, `UNAVAILABLE`, `SEVERE`, `CRITICAL`. |

Supported by: `widget_table` only

---

<a id="y_axis_right"></a>

### y_axis_right: Nested Attribute Reference

Configures a secondary Y-axis on the right side of a `widget_line` chart.

| Argument | Required | Type | Description |
|----------|----------|------|-------------|
| `y_axis_right_zero` | No | bool | Force the right Y-axis to start at zero. |
| `y_axis_right_min` | No | float | Minimum value for the right Y-axis. |
| `y_axis_right_max` | No | float | Maximum value for the right Y-axis. |
| `y_axis_right_scale` | No | string | Scale type. Valid values: `linear`, `logarithmic`. |
| `y_axis_right_series` | No | set(string) | Series names to plot on the right Y-axis. |

Supported by: `widget_line` only

---

<a id="formulas"></a>

### formulas: Nested Attribute Reference

The `formulas` block defines an arithmetic expression that combines two or more data series from the widget's NRQL queries. Each query must use an `AS` alias, and the formula references those aliases by name.

| Attribute | Required | Type | Description |
|-----------|----------|------|-------------|
| `expression` | Yes | string | Arithmetic expression referencing query aliases (e.g. `errors / requests * 100`). |
| `alias` | No | string | Display name for the computed series in the chart legend. |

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

Supported by: `widget_line`, `widget_area`, `widget_bar`, `widget_stacked_bar`, `widget_billboard`, `widget_pie`

---

## Import

Dashboards are imported using their GUID:

```shell
terraform import newrelic_one_dashboard.example <dashboard_guid>
```

The GUID is visible in the dashboard URL and in the `guid` computed attribute after creation.

---

## Things to Note

- **Widget ordering:** Widgets must be ordered by row and column in your Terraform configuration. Out-of-order widget blocks cause spurious drift on subsequent `terraform plan` runs.
- **Version-gated features:** Some attributes require a minimum provider version. See [Minimum Version Requirements](#minimum-version-requirements).

---

## Minimum Version Requirements

<a id="minimum-version-requirements"></a>

| Attribute / Feature | Minimum Version |
|---------------------|-----------------|
| `tooltip` | v3.64.0 |
| `billboard_settings` | v3.70.3 |
| `chart_styles.gradient`, `chart_styles.line_interpolation` | v3.81.0 |
| `description`, `link`, `y_axis_left_scale`, `hidden_columns`, `chart_types`, `chart_styles.line_widths`, `chart_styles.point_types`, `colors.color_palette`, `colors.group_color_mode`, `widget_treemap` | v3.103.0 |

---

## See Also

- [newrelic_one_dashboard_json](one_dashboard_json.html) — manage dashboards using a raw JSON payload instead of HCL blocks
- [newrelic_one_dashboard_raw](one_dashboard_raw.html) — lower-level raw dashboard management
- [New Relic NRQL reference](https://docs.newrelic.com/docs/query-your-data/nrql-new-relic-query-language/get-started/introduction-nrql-new-relics-query-language/)
- [New Relic dashboard variables](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/dashboard-template-variables/)
