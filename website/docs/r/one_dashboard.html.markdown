---
layout: "newrelic"
page_title: "New Relic: newrelic_one_dashboard"
sidebar_current: "docs-newrelic-resource-one-dashboard"
description: |-
  Create and manage dashboards in New Relic One.
---

# Resource: newrelic\_one\_dashboard

-> **IMPORTANT!**
Widgets must be ordered by row and column in your configuration. Out-of-order widgets cause spurious drift on subsequent `terraform plan` runs.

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
        query      = "FROM Transaction SELECT rate(count(*), 1 minute) SINCE 30 minutes ago"
      }

      critical = 100
      warning  = 80

      chart_styles {
        gradient { enabled = true }
      }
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
      legend_enabled    = true

      chart_styles {
        line_interpolation = "smooth"
        line_widths        { line_width = 2 }
        point_types        { point_type = "circle" }
      }

      tooltip { mode = "single" }
    }
  }
}
```

See [Additional Examples](#additional-examples) for multi-page dashboards and cross-account queries.

## Argument Reference

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | Yes | The title of the dashboard. |
| `page` | Yes | One or more page blocks. See [Nested `page` blocks](#nested-page-blocks). |
| `account_id` | No | New Relic account to create the dashboard in. Defaults to the provider's configured account. |
| `description` | No | Brief text describing the dashboard. |
| `permissions` | No | Visibility. Valid values: `private`, `public_read_only`, `public_read_write`. Defaults to `public_read_only`. |
| `variable` | No | Dashboard-level variables. See [Nested `variable` blocks](#nested-variable-blocks). |

## Attribute Reference

| Attribute | Description |
|-----------|-------------|
| `guid` | Unique entity identifier of the dashboard in New Relic. |
| `permalink` | URL for viewing the dashboard. |

## Nested `page` blocks

A dashboard contains one or more pages, each holding widgets.

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | Yes | Page name. If only one page exists, this also becomes the dashboard name. |
| `description` | No | Brief description of the page. |
| `widget_area` | No | Area chart widget. |
| `widget_bar` | No | Bar chart widget. |
| `widget_billboard` | No | Billboard (single-value) widget. |
| `widget_bullet` | No | Bullet gauge widget. |
| `widget_funnel` | No | Funnel chart widget. |
| `widget_heatmap` | No | Heatmap widget. |
| `widget_histogram` | No | Histogram widget. |
| `widget_json` | No | Raw JSON widget. |
| `widget_line` | No | Line chart widget. |
| `widget_log_table` | No | Log table widget. |
| `widget_markdown` | No | Markdown text widget. |
| `widget_pie` | No | Pie chart widget. |
| `widget_stacked_bar` | No | Stacked bar chart widget. |
| `widget_table` | No | Table widget. |
| `widget_treemap` | No | Treemap widget. |

**Exported attribute:** `guid` — unique entity identifier of the page.

## Widget Quick-Reference Catalog

Scan this table to find which widget type you need and what it uniquely supports:

| Widget | Description | Unique attributes | `chart_styles` support | `tooltip` |
|--------|-------------|-------------------|------------------------|-----------|
| `widget_area` | Filled area time-series | `chart_types` | `line_interpolation` ✓ `gradient` ✓ `point_types` ✓ | ✓ |
| `widget_bar` | Horizontal/vertical bar | `linked_entity_guids`, `filter_current_dashboard` | — | — |
| `widget_billboard` | Single metric value | `critical`, `warning`, `billboard_settings`, `data_format` | `line_interpolation` ✓ `gradient` ✓ | — |
| `widget_bullet` | Bullet gauge vs. target | `limit` (**required**) | — | — |
| `widget_funnel` | Conversion funnel steps | — | — | — |
| `widget_heatmap` | 2D density grid | `linked_entity_guids`, `filter_current_dashboard` | — | — |
| `widget_histogram` | Frequency distribution | — | `line_interpolation` ✓ `gradient` ✓ | — |
| `widget_json` | Raw query JSON | — | — | — |
| `widget_line` | Line time-series | `y_axis_left_zero`, `y_axis_left_scale`, `y_axis_right`, `threshold`, `is_label_visible`, `chart_types` | Full (all 4) | ✓ |
| `widget_log_table` | Structured log table | — | — | — |
| `widget_markdown` | Static Markdown text | `text` (**required**, no NRQL) | — | — |
| `widget_pie` | Pie/donut chart | `linked_entity_guids`, `filter_current_dashboard` | `line_interpolation` ✓ `gradient` ✓ | — |
| `widget_stacked_bar` | Stacked time-series bars | `chart_types` | `gradient` ✓ | ✓ |
| `widget_table` | Sortable data table | `linked_entity_guids`, `filter_current_dashboard`, `hidden_columns`, `initial_sorting`, `threshold`, `data_format` | — | — |
| `widget_treemap` | Hierarchical rectangles | `colors` with `group_color_mode` | — | — |

## Common Widget Attributes

Every widget type supports these attributes:

| Attribute | Required | Type | Description |
|-----------|----------|------|-------------|
| `title` | Yes | string | Widget title shown in the UI. |
| `row` | Yes | int | Row from top-left, starting at `1`. |
| `column` | Yes | int | Column from top-left, starting at `1`. |
| `width` | No | int | Widget width `1`–`12`. Defaults to `4`. |
| `height` | No | int | Widget height `1`–`12`. Defaults to `3`. |
| `description` | No | string | Brief description shown below the widget title. |
| `link` | No | string | URL the widget title links to (makes the title a clickable hyperlink). |
| `ignore_time_range` | No | bool | When `true`, this widget's time range overrides the dashboard time picker. Defaults to `false`. |
| `facet_show_other_series` | No | bool | Show "Other" group when a facet returns >2000 items. Defaults to `false`. |
| `legend_enabled` | No | bool | Display the chart legend. Defaults to `true`. |
| `y_axis_left_min` | No | float | Minimum left Y axis value. |
| `y_axis_left_max` | No | float | Maximum left Y axis value. |
| `refresh_rate` | No | int/string | Refresh interval in ms. Valid: `"auto"`, `0`, `5000`, `30000`, `60000`, `300000`, `1800000`, `3600000`, `10800000`, `43200000`, `86400000`. |
| `null_values` | No | block | Null data point handling. See [`null_values`](#nested-null_values-blocks). |
| `units` | No | block | Y axis unit labels. See [`units`](#nested-units-blocks). |
| `colors` | No | block | Per-series color customization. See [`colors`](#nested-colors-blocks). |
| `tooltip` | No | block | Tooltip mode. Supported on `widget_line`, `widget_area`, `widget_stacked_bar`. See [`tooltip`](#nested-tooltip-blocks). |
| `chart_styles` | No | block | Line interpolation, gradient, line widths, point types. See [`chart_styles`](#nested-chart_styles-blocks). |

## Per-Widget Attributes

### widget\_area

Displays time-series data as a filled area chart.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `chart_types` | No | Per-series chart type overrides. See [`chart_types`](#nested-chart_types-blocks). |
| `unstable_chart_types` | No | **Deprecated.** Alias for `chart_types`. |

`chart_styles` support: `line_interpolation` ✓ · `gradient` ✓ · `line_widths` — · `point_types` ✓

```hcl
widget_area {
  title  = "Memory Usage Over Time"
  row    = 1
  column = 1
  width  = 6
  height = 3

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM SystemSample SELECT average(memoryUsedBytes) / 1e9 AS 'Used GB' TIMESERIES SINCE 1 hour ago"
  }

  chart_styles {
    line_interpolation = "smooth"
    gradient           { enabled = true }
    point_types        { point_type = "circle" }
  }

  colors { color_palette = "sequentialBlue" }
}
```

### widget\_bar

Displays faceted data as a bar chart.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `linked_entity_guids` | No | List of dashboard GUIDs to link for drill-down. |
| `filter_current_dashboard` | No | When `true`, clicking a bar filters the current dashboard. |

`chart_styles` support: not applicable to bar widgets.

```hcl
widget_bar {
  title  = "Top 10 Slowest Transactions"
  row    = 1
  column = 1
  width  = 6
  height = 3

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT average(duration) FACET name LIMIT 10 SINCE 1 hour ago"
  }

  colors {
    color_palette = "dynamic"
    series_overrides {
      series_name = "WebTransaction/Uri/checkout"
      color       = "#e53935"
    }
  }
}
```

### widget\_billboard

Displays a single aggregated metric value prominently with optional critical/warning threshold coloring.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `critical` | No | Value above which the widget turns red. |
| `warning` | No | Value above which the widget turns yellow. |
| `billboard_settings` | No | Link, visual alignment, and grid options. See [`billboard_settings`](#nested-billboard_settings-blocks). |
| `data_format` | No | Per-column data formatting. See [`data_format`](#nested-data_format-blocks). |

`chart_styles` support: `line_interpolation` ✓ · `gradient` ✓ · `line_widths` — · `point_types` —

```hcl
widget_billboard {
  title  = "Error Rate"
  row    = 1
  column = 1
  width  = 4
  height = 3

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT percentage(count(*), WHERE error IS true) AS 'Error %' SINCE 30 minutes ago"
  }

  critical = 5
  warning  = 2

  billboard_settings {
    link {
      new_tab = true
      title   = "View error details"
      url     = "https://one.newrelic.com"
    }
    visual {
      alignment = "inline"
      display   = "auto"
    }
  }

  chart_styles {
    gradient { enabled = true }
  }

  data_format {
    name      = "Error %"
    type      = "decimal"
    precision = 2
  }
}
```

### widget\_bullet

Displays a single metric as a horizontal bullet gauge relative to a target limit.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `limit` | Yes | The target/limit value for the gauge. |

```hcl
widget_bullet {
  title  = "Apdex Score"
  row    = 1
  column = 1
  width  = 4
  height = 3

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT apdex(duration, t: 0.5) SINCE 1 hour ago"
  }

  limit = 1.0
}
```

### widget\_funnel

Shows conversion rates across sequential steps as a funnel chart.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |

```hcl
widget_funnel {
  title  = "Checkout Funnel"
  row    = 1
  column = 1
  width  = 6
  height = 4

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM PageView SELECT funnel(session, WHERE pageUrl LIKE '%/cart%' AS 'Cart', WHERE pageUrl LIKE '%/checkout%' AS 'Checkout', WHERE pageUrl LIKE '%/confirmation%' AS 'Confirmed') SINCE 1 day ago"
  }

  colors { color_palette = "sequentialBlue" }
}
```

### widget\_heatmap

Displays data density as a color-coded grid. Useful for distribution patterns across two dimensions.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `linked_entity_guids` | No | List of dashboard GUIDs for drill-down. |
| `filter_current_dashboard` | No | When `true`, clicking a cell filters the current dashboard. |

```hcl
widget_heatmap {
  title  = "Transaction Duration Distribution"
  row    = 1
  column = 1
  width  = 6
  height = 4

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT histogram(duration, buckets: 20, width: 0.1) FACET appName SINCE 1 hour ago"
  }

  colors { color_palette = "sequentialBlue" }
}
```

### widget\_histogram

Renders a frequency distribution of a numeric attribute.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |

`chart_styles` support: `line_interpolation` ✓ · `gradient` ✓ · `line_widths` — · `point_types` —

```hcl
widget_histogram {
  title  = "Response Time Distribution"
  row    = 1
  column = 1
  width  = 6
  height = 3

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT histogram(duration, buckets: 25, width: 0.05) SINCE 1 hour ago"
  }

  chart_styles {
    gradient { enabled = true }
  }

  colors { color_palette = "sequentialBlue" }
}
```

### widget\_json

Displays raw NRQL query results as formatted JSON. Useful for debugging and inspecting data shapes.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |

```hcl
widget_json {
  title  = "Raw Transaction Data"
  row    = 1
  column = 1
  width  = 6
  height = 4

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT * LIMIT 5 SINCE 10 minutes ago"
  }
}
```

### widget\_line

The most feature-rich widget. Displays time-series data as line charts with full support for dual Y axes, thresholds, chart styling, and per-series overrides.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `y_axis_left_zero` | No | When `true`, Y axis starts at 0 regardless of data range. |
| `y_axis_left_scale` | No | Left Y axis scale. Valid values: `linear`, `logarithmic`. |
| `y_axis_right` | No | Right Y axis configuration. See [`y_axis_right`](#nested-y_axis_right-blocks). |
| `threshold` | No | One or more colored horizontal threshold bands. See [`threshold` (line)](#nested-threshold-blocks-line-widget). |
| `is_label_visible` | No | When `true`, threshold labels are always visible. |
| `chart_types` | No | Per-series chart type overrides. See [`chart_types`](#nested-chart_types-blocks). |
| `unstable_chart_types` | No | **Deprecated.** Alias for `chart_types`. |

`chart_styles` support: `line_interpolation` ✓ · `gradient` ✓ · `line_widths` ✓ · `point_types` ✓ (full support)

```hcl
widget_line {
  title  = "Transaction Duration & Error Rate"
  row    = 1
  column = 1
  width  = 8
  height = 4

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT average(duration) AS 'Avg Duration' TIMESERIES SINCE 1 hour ago"
  }

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT percentage(count(*), WHERE error IS true) AS 'Error %' TIMESERIES SINCE 1 hour ago"
  }

  y_axis_left_zero  = false
  y_axis_left_scale = "linear"
  legend_enabled    = true

  y_axis_right {
    y_axis_right_zero   = false
    y_axis_right_min    = 0
    y_axis_right_max    = 100
    y_axis_right_series = ["Error %"]
    y_axis_right_scale  = "linear"
  }

  threshold {
    name     = "High Latency"
    from     = 1.0
    to       = 2.0
    severity = "warning"
  }

  threshold {
    name     = "Critical Latency"
    from     = 2.0
    to       = 10.0
    severity = "critical"
  }

  is_label_visible = true

  chart_styles {
    line_interpolation = "smooth"
    gradient           { enabled = false }
    line_widths {
      line_width = 2
      series_overrides {
        series_name = "Error %"
        line_width  = 1
      }
    }
    point_types {
      point_type = "none"
      series_overrides {
        series_name = "Avg Duration"
        point_type  = "circle"
      }
    }
  }

  tooltip { mode = "all" }

  units {
    unit = "s"
    series_overrides {
      series_name = "Error %"
      unit        = "%"
    }
  }
}
```

### widget\_log\_table

Displays log data in a structured table using the Logs event type.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |

```hcl
widget_log_table {
  title  = "Recent Application Errors"
  row    = 1
  column = 1
  width  = 12
  height = 4

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Log SELECT * WHERE level = 'ERROR' SINCE 30 minutes ago LIMIT 100"
  }
}
```

### widget\_markdown

Renders static Markdown content. Does not support `nrql_query`.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `text` | Yes | Markdown source content to render. |

```hcl
widget_markdown {
  title  = "Dashboard Guide"
  row    = 7
  column = 1
  width  = 12
  height = 2

  text = <<-EOT
    ## Application Performance Dashboard

    This dashboard monitors key performance indicators for the **production** environment.

    - **Top row**: Current error rate and throughput
    - **Middle row**: Transaction latency trends
    - **Bottom row**: Infrastructure metrics
  EOT
}
```

### widget\_pie

Displays proportional data as a pie or donut chart.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `linked_entity_guids` | No | List of dashboard GUIDs for drill-down. |
| `filter_current_dashboard` | No | When `true`, clicking a slice filters the current dashboard. |

`chart_styles` support: `line_interpolation` ✓ · `gradient` ✓ · `line_widths` — · `point_types` —

```hcl
widget_pie {
  title  = "Transactions by App"
  row    = 1
  column = 7
  width  = 6
  height = 3

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT count(*) FACET appName SINCE 1 hour ago"
  }

  chart_styles {
    gradient { enabled = true }
  }

  colors { color_palette = "dynamic" }
}
```

### widget\_stacked\_bar

Displays time-series data as stacked bar segments. Useful for showing composition over time.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `chart_types` | No | Per-series chart type overrides. See [`chart_types`](#nested-chart_types-blocks). |
| `unstable_chart_types` | No | **Deprecated.** Alias for `chart_types`. |

`chart_styles` support: `line_interpolation` — · `gradient` ✓ · `line_widths` — · `point_types` —

```hcl
widget_stacked_bar {
  title  = "Throughput by HTTP Method"
  row    = 1
  column = 1
  width  = 6
  height = 3

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT count(*) FACET request.method TIMESERIES SINCE 1 hour ago"
  }

  chart_styles {
    gradient { enabled = true }
  }

  tooltip { mode = "all" }
  colors  { color_palette = "dynamic" }
}
```

### widget\_table

Displays tabular data with sorting, filtering, thresholds, and column formatting.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `linked_entity_guids` | No | List of dashboard GUIDs for drill-down. |
| `filter_current_dashboard` | No | When `true`, clicking a row filters the current dashboard. |
| `hidden_columns` | No | Columns to hide. See [`hidden_columns`](#nested-hidden_columns-blocks). |
| `initial_sorting` | No | Default sort column and direction. See [`initial_sorting`](#nested-initial_sorting-blocks). |
| `threshold` | No | Per-column value thresholds. See [`threshold` (table)](#nested-threshold-blocks-table-widget). |
| `data_format` | No | Per-column data formatting. See [`data_format`](#nested-data_format-blocks). |

```hcl
widget_table {
  title  = "Slow Transactions"
  row    = 4
  column = 1
  width  = 12
  height = 4

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT average(duration) AS 'Avg Duration', max(duration) AS 'Max Duration', count(*) AS 'Count', appName FACET name SINCE 1 hour ago LIMIT 50"
  }

  initial_sorting {
    name      = "Avg Duration"
    direction = "desc"
  }

  hidden_columns {
    column_name = "appName"
  }

  threshold {
    column_name = "Avg Duration"
    from        = 1.0
    to          = 2.0
    severity    = "warning"
  }

  threshold {
    column_name = "Avg Duration"
    from        = 2.0
    to          = 100.0
    severity    = "critical"
  }

  data_format {
    name      = "Avg Duration"
    type      = "decimal"
    precision = 3
  }

  data_format {
    name = "Count"
    type = "humanized"
  }
}
```

### widget\_treemap

Displays hierarchical data as nested rectangles sized by a metric value.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `colors` | No | Color configuration. `group_color_mode` is unique to treemap. See [`colors`](#nested-colors-blocks). |

-> **NOTE:** `group_color_mode` is only valid on `widget_treemap`. Valid values: `categorical`, `sequential`.

```hcl
widget_treemap {
  title  = "Transaction Volume by Service"
  row    = 1
  column = 1
  width  = 6
  height = 4

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT count(*) FACET appName SINCE 1 hour ago"
  }

  colors {
    group_color_mode = "categorical"
  }
}
```

## Nested Block Reference

### Nested `nrql_query` blocks (for Widgets)

Nested `nrql_query` blocks in a **widget** make one or more NRQL queries against one or more accounts.

-> **NOTE (v3.65.0+):** `account_id` now accepts a JSON-encoded list of account IDs (e.g., `jsonencode([12345, 67890])`), enabling cross-account queries in a single widget.

| Argument | Required | Description |
|----------|----------|-------------|
| `account_id` | No | Account ID(s) to query. Single: `12345`. Multiple: `jsonencode([12345, 67890])`. Defaults to the provider's configured account. |
| `query` | Yes | Valid NRQL query string. See [Writing NRQL Queries](https://docs.newrelic.com/docs/insights/nrql-new-relic-query-language/using-nrql/introduction-nrql). |

-> **NOTE:** If a widget queries an account for which you lack permissions, the apply succeeds but the widget shows "data inaccessible" in the UI.

-> **NOTE:** This `nrql_query` block is distinct from the one used in `variable` blocks — they use different attribute names for account IDs. See [Schema Differences](#important-nrql_query-blocks-schema-differences).

```hcl
# Single account
nrql_query {
  account_id = YOUR_ACCOUNT_ID
  query      = "FROM Transaction SELECT average(duration) TIMESERIES"
}

# Multiple accounts (v3.65.0+)
nrql_query {
  account_id = jsonencode([YOUR_ACCOUNT_ID, SECOND_ACCOUNT_ID])
  query      = "FROM Metric SELECT rate(count(apm.service.transaction.duration), 1 minute) TIMESERIES"
}
```

### Nested `variable` blocks

Dashboard variables can be referenced in NRQL queries using `{{variable_name}}` syntax.

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | Yes | Variable identifier used in NRQL queries. |
| `type` | Yes | Data source type. Valid values: `enum`, `nrql`, `string`. |
| `title` | No | Human-friendly label shown in the UI. |
| `default_values` | No | Default selected values. Use `["*"]` to select all. |
| `is_multi_selection` | No | Allow selecting multiple values. Only for `nrql` or `enum` types. |
| `replacement_strategy` | No | How the variable substitutes in NRQL. Valid values: `default`, `identifier`, `number`, `string`. |
| `item` | No | Selectable values for `enum` type. See [`item`](#nested-item-blocks). |
| `nrql_query` | No | NRQL query for `nrql` type. See [`nrql_query` (variable)](#nested-nrql_query-blocks-for-variables). |
| `options` | No | Additional options (see below). |

**`options` nested attributes:**

| Attribute | Description |
|-----------|-------------|
| `ignore_time_range` | (`nrql` type only) Override the time picker with the variable's query time range. |
| `excluded` | When `true`, the variable's condition is excluded from the query. Defaults to `false`. |
| `show_apply_action` | When multi-selection is enabled, show an "Apply" button to confirm selections. |
| `hidden_on_variables_bar` | When `true`, hide the variable from the top variables bar while still allowing it in NRQL queries. |

```hcl
# NRQL variable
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

  options {
    show_apply_action = false
  }
}

# Enum variable
variable {
  name                 = "env"
  title                = "Environment"
  type                 = "enum"
  replacement_strategy = "default"

  item { title = "Production"; value = "production" }
  item { title = "Staging";    value = "staging"    }

  options {
    hidden_on_variables_bar = false
  }
}

# String variable
variable {
  name                 = "hostname"
  title                = "Hostname Filter"
  type                 = "string"
  replacement_strategy = "string"
}
```

### Nested `nrql_query` blocks (for Variables)

Nested `nrql_query` blocks in a **variable** populate the variable's selectable values dynamically.

| Argument | Required | Description |
|----------|----------|-------------|
| `account_ids` | No | List of account IDs, e.g., `[12345, 67890]`. Defaults to the provider's configured account. |
| `query` | Yes | Valid NRQL query string. |

-> **NOTE:** Specifying `account_ids` explicitly is strongly recommended. It makes the queried accounts visible in state, helps Terraform detect drift if the value changes in the UI, and prevents ambiguity across environments.

-> **NOTE:** This block uses `account_ids` (plural, list of ints). The widget version uses `account_id` (singular, string or JSON-encoded). See [Schema Differences](#important-nrql_query-blocks-schema-differences).

### Nested `item` blocks

Used within `variable` blocks of type `enum` to define the list of selectable values.

| Argument | Required | Description |
|----------|----------|-------------|
| `value` | Yes | The raw value used in NRQL substitution. |
| `title` | No | Human-friendly label shown in the UI. |

### Nested `data_format` blocks

Formats individual columns in `widget_billboard` and `widget_table`.

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | Yes | Column name to format (must match the NRQL alias or attribute name). |
| `type` | Yes | Format category. Valid values: `decimal`, `date`, `duration`, `recent-relative`, `custom`, `humanized`. |
| `format` | No | Date format string. Only used when `type = "custom"`. |
| `precision` | No | Decimal places. Only used when `type = "decimal"`. |

**`format` values for `type = "custom"`:**

| Value | Rendered format |
|-------|----------------|
| `%b %d, %Y` | `MMM DD, YYYY` |
| `%d/%m/%Y` | `DD/MM/YYYY (EU)` |
| `%x` | `DD/MM/YYYY (USA)` |
| `%I:%M%p` | 12-hour |
| `%H:%Mh` | 24-hour |
| `%H:%Mh UTC (%Z)` | 24-hour with timezone |
| `%Y-%m-%dT%X.%L%Z` | ISO with timezone |
| `%b %d, %Y, %X` | `MMM DD, YYYY, hh:mm:ss` |
| `%X` | `hh:mm:ss` |

```hcl
data_format { name = "duration";  type = "duration"                    }
data_format { name = "timestamp"; type = "custom"; format = "%Y-%m-%dT%X.%L%Z" }
data_format { name = "rate";      type = "decimal"; precision = 2      }
data_format { name = "count";     type = "humanized"                   }
```

### Nested `billboard_settings` blocks

Billboard-specific configuration for links, visual alignment, and grid layout.

| Argument | Required | Description |
|----------|----------|-------------|
| `link` | No | Clickable link configuration (nested block). |
| `visual` | No | Visual alignment and display settings (nested block). |
| `grid_options` | No | Grid layout configuration (nested block). |

**`link` nested attributes:**

| Attribute | Description |
|-----------|-------------|
| `new_tab` | Open in a new browser tab. Defaults to `false`. |
| `title` | Link tooltip/label text. |
| `url` | Destination URL when the billboard is clicked. |

**`visual` nested attributes:**

| Attribute | Description |
|-----------|-------------|
| `alignment` | Content alignment. Valid values: `inline`, `stacked`. |
| `display` | What to display. Valid values: `auto`, `all`, `none`, `label`, `value`. |

**`grid_options` nested attributes:**

| Attribute | Description |
|-----------|-------------|
| `columns` | Number of grid columns. |
| `label` | Grid span for the label. |
| `value` | Grid span for the value. |

### Nested `null_values` blocks

Controls how null data points are rendered in charts.

| Argument | Required | Description |
|----------|----------|-------------|
| `null_value` | No | Global null handling. Valid values: `default`, `remove`, `preserve`, `zero`. |
| `series_overrides` | No | Per-series overrides. Each block has `null_value` and `series_name`. |

```hcl
null_values {
  null_value = "zero"
  series_overrides {
    series_name = "Avg CPU User Percent"
    null_value  = "remove"
  }
}
```

### Nested `units` blocks

Customizes the unit label on the Y axis and per series.

| Argument | Required | Description |
|----------|----------|-------------|
| `unit` | No | Global unit label (e.g., `"ms"`, `"%"`, `"GB"`). |
| `series_overrides` | No | Per-series unit overrides. Each block has `unit` and `series_name`. |

```hcl
units {
  unit = "ms"
  series_overrides {
    series_name = "Error Rate"
    unit        = "%"
  }
}
```

### Nested `colors` blocks

Customizes chart colors globally, by palette, or per series.

| Argument | Required | Description |
|----------|----------|-------------|
| `color` | No | Global base color. Accepted formats: RGB, HEX, or HSL. |
| `color_palette` | No | Built-in color palette. Valid values: `consistent`, `dynamic`, `sequentialBlue`. Supported on all widget types that accept a `colors` block. |
| `group_color_mode` | No | Treemap color grouping mode. Valid values: `categorical`, `sequential`. **Only valid on `widget_treemap`.** |
| `series_overrides` | No | Per-series color overrides. Each block has `color` and `series_name`. |

```hcl
# Palette
colors { color_palette = "dynamic" }

# Per-series overrides
colors {
  color = "#1a73e8"
  series_overrides {
    series_name = "Production"
    color       = "#e53935"
  }
  series_overrides {
    series_name = "Staging"
    color       = "#43a047"
  }
}

# Treemap sequential grouping
colors { group_color_mode = "sequential" }
```

### Nested `tooltip` blocks

Controls tooltip behavior when hovering over chart data points. Supported on `widget_line`, `widget_area`, and `widget_stacked_bar`.

| Argument | Required | Description |
|----------|----------|-------------|
| `mode` | Yes | Tooltip display mode. Valid values: `all` (all series), `single` (one series), `hidden` (no tooltips). |

```hcl
tooltip { mode = "single" }
```

### Nested `chart_styles` blocks

Customizes chart line and point appearance. Widget support varies by type:

| Widget | `line_interpolation` | `gradient` | `line_widths` | `point_types` |
|--------|:--------------------:|:----------:|:-------------:|:-------------:|
| `widget_line` | ✓ | ✓ | ✓ | ✓ |
| `widget_area` | ✓ | ✓ | — | ✓ |
| `widget_stacked_bar` | — | ✓ | — | — |
| `widget_billboard` | ✓ | ✓ | — | — |
| `widget_pie` | ✓ | ✓ | — | — |
| `widget_histogram` | ✓ | ✓ | — | — |

-> **NOTE:** Attributes not supported by a widget type are silently ignored.

**`line_interpolation`** — how data points are connected:

| Value | Description |
|-------|-------------|
| `linear` | Straight lines between points. |
| `smooth` | Curved (bezier) lines. |
| `stepBefore` | Step function, step before the data point. |
| `stepAfter` | Step function, step after the data point. |

**`gradient`** — vertical color gradient fill:

| Attribute | Required | Description |
|-----------|----------|-------------|
| `enabled` | Yes | `true` to enable the gradient, `false` to disable. |

**`line_widths`** — line thickness. Supported on `widget_line` only:

| Attribute | Required | Description |
|-----------|----------|-------------|
| `line_width` | No | Global line width. Valid values: `0` (reset to default), `1`, `2`, `3`, `4`. |
| `series_overrides` | No | Per-series overrides. Each block has `series_name` (required) and `line_width` (required, same valid values). |

**`point_types`** — data point markers. Supported on `widget_line` and `widget_area`:

| Attribute | Required | Description |
|-----------|----------|-------------|
| `point_type` | No | Global point marker. Valid values: `none`, `circle`, `square`, `diamond`. |
| `series_overrides` | No | Per-series overrides. Each block has `series_name` (required) and `point_type` (required, same valid values). |

```hcl
# Line widget — full chart_styles
widget_line {
  title  = "CPU and Memory"
  row    = 1
  column = 1

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM SystemSample SELECT average(cpuPercent) AS 'CPU %', average(memoryUsedPercent) AS 'Memory %' TIMESERIES SINCE 1 hour ago"
  }

  chart_styles {
    line_interpolation = "smooth"
    gradient           { enabled = false }
    line_widths {
      line_width = 2
      series_overrides {
        series_name = "CPU %"
        line_width  = 3
      }
    }
    point_types {
      point_type = "none"
      series_overrides {
        series_name = "Memory %"
        point_type  = "diamond"
      }
    }
  }
}

# Area widget — gradient + step interpolation
widget_area {
  title  = "Request Volume"
  row    = 1
  column = 7

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT count(*) TIMESERIES SINCE 1 hour ago"
  }

  chart_styles {
    line_interpolation = "stepAfter"
    gradient           { enabled = true }
  }
}
```

### Nested `chart_types` blocks

Overrides the chart type for individual series. Supported on `widget_line`, `widget_area`, and `widget_stacked_bar`.

| Argument | Required | Description |
|----------|----------|-------------|
| `series_overrides` | No | Per-series overrides. Each block has `series_name` (required) and `chart_type` (required). |

Valid `chart_type` values: `area`, `line`.

-> **NOTE:** `unstable_chart_types` is a deprecated alias for `chart_types` and will be removed in a future release.

```hcl
widget_line {
  title  = "Duration and Throughput"
  row    = 1
  column = 1

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT average(duration) AS 'Avg Duration', rate(count(*), 1 minute) AS 'Throughput' TIMESERIES SINCE 1 hour ago"
  }

  chart_types {
    series_overrides {
      series_name = "Throughput"
      chart_type  = "area"
    }
  }
}
```

### Nested `hidden_columns` blocks

Hides specific columns from a `widget_table`. The column data is still fetched but not displayed.

| Argument | Required | Description |
|----------|----------|-------------|
| `column_name` | Yes | Exact column name to hide (must match the NRQL alias or attribute name). |

```hcl
widget_table {
  # ...
  hidden_columns { column_name = "appId"       }
  hidden_columns { column_name = "entityGuid"  }
}
```

### Nested `threshold` blocks (line widget)

Defines colored horizontal bands on a line chart to indicate severity zones.

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | Yes | Display name for the threshold. |
| `from` | Yes | Lower bound of the threshold range. |
| `to` | Yes | Upper bound of the threshold range. |
| `severity` | Yes | Visual severity. Valid values: `warning`, `severe`, `critical`, `success`, `unavailable`. |

```hcl
threshold { name = "Warning Zone";  from = 0.5; to = 1.0;  severity = "warning"  }
threshold { name = "Critical Zone"; from = 1.0; to = 10.0; severity = "critical" }
```

### Nested `threshold` blocks (table widget)

Applies cell-level color coding to a specific column in a `widget_table`.

| Argument | Required | Description |
|----------|----------|-------------|
| `column_name` | Yes | The column to apply the threshold to. |
| `from` | Yes | Lower bound of the threshold range. |
| `to` | Yes | Upper bound of the threshold range. |
| `severity` | Yes | Visual severity. Valid values: `warning`, `severe`, `critical`, `success`, `unavailable`. |

```hcl
threshold { column_name = "duration"; from = 1.0; to = 2.0;   severity = "warning"  }
threshold { column_name = "duration"; from = 2.0; to = 100.0; severity = "critical" }
```

### Nested `initial_sorting` blocks

Sets the default sort column and direction for `widget_table`.

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | Yes | Column name to sort by (e.g., `"timestamp"`, `"duration"`, `"appName"`). |
| `direction` | Yes | Sort direction. Valid values: `asc`, `desc`. |

```hcl
initial_sorting { name = "duration"; direction = "desc" }
```

### Nested `y_axis_right` blocks

Configures a secondary Y axis on the right side of `widget_line`.

| Argument | Required | Description |
|----------|----------|-------------|
| `y_axis_right_zero` | No | When `true`, the right axis starts at 0. |
| `y_axis_right_min` | No | Minimum value for the right axis. |
| `y_axis_right_max` | No | Maximum value for the right axis. |
| `y_axis_right_series` | No | List of series names to plot against the right axis. |
| `y_axis_right_scale` | No | Scale type. Valid values: `linear`, `logarithmic`. |

```hcl
y_axis_right {
  y_axis_right_zero   = false
  y_axis_right_min    = 0
  y_axis_right_max    = 100
  y_axis_right_series = ["Error Rate"]
  y_axis_right_scale  = "linear"
}
```

## Important: `nrql_query` Blocks: Schema Differences

Widget and variable `nrql_query` blocks use **different** attribute names for account IDs:

| Context | Attribute | Format | Example |
|---------|-----------|--------|---------|
| **Widget** `nrql_query` | `account_id` | String/number or JSON-encoded array | `12345` or `jsonencode([12345, 67890])` |
| **Variable** `nrql_query` | `account_ids` | List of integers | `[12345, 67890]` |

**Why the difference?** Variables were designed with multi-account support from the start (`account_ids` as a list, v3.9.0+). Widgets originally supported only a single account; multi-account support was added later (v3.65.0+) using JSON encoding for backward compatibility.

## Additional Examples

### Convert an existing dashboard to Terraform

1. [Download and install the New Relic CLI](https://github.com/newrelic/newrelic-cli#installation--upgrades)
2. [Export the dashboard JSON from the New Relic UI](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/dashboards-charts-import-export-data/#dashboards)
3. Run: `cat dashboard.json | newrelic utils terraform dashboard --label my_dashboard_resource`

If you encounter conversion issues, [open a ticket on the New Relic CLI repository](https://github.com/newrelic/newrelic-cli/issues/new/choose).

### Two-page cross-account dashboard

```hcl
resource "newrelic_one_dashboard" "multi_page" {
  name        = "Application Overview"
  permissions = "public_read_only"

  page {
    name = "Summary"

    widget_billboard {
      title  = "Total Requests (last 30 min)"
      row    = 1
      column = 1
      width  = 4
      height = 3

      nrql_query {
        account_id = YOUR_ACCOUNT_ID
        query      = "FROM Transaction SELECT count(*) SINCE 30 minutes ago"
      }
    }

    widget_bar {
      title  = "Requests by App"
      row    = 1
      column = 5
      width  = 8
      height = 3

      nrql_query {
        account_id = YOUR_ACCOUNT_ID
        query      = "FROM Transaction SELECT count(*) FACET appName SINCE 1 hour ago"
      }
    }
  }

  page {
    name = "Cross-Account Throughput"

    widget_line {
      title  = "Throughput Comparison"
      row    = 1
      column = 1
      width  = 12
      height = 4

      nrql_query {
        account_id = FIRST_ACCOUNT_ID
        query      = "FROM Metric SELECT rate(count(apm.service.transaction.duration), 1 minute) AS 'Account 1' TIMESERIES SINCE 1 hour ago"
      }

      nrql_query {
        account_id = SECOND_ACCOUNT_ID
        query      = "FROM Metric SELECT rate(count(apm.service.transaction.duration), 1 minute) AS 'Account 2' TIMESERIES SINCE 1 hour ago"
      }

      y_axis_left_zero = false
      tooltip          { mode = "all" }
    }
  }

  variable {
    name                 = "app"
    title                = "Application"
    type                 = "nrql"
    replacement_strategy = "identifier"

    nrql_query {
      account_ids = [YOUR_ACCOUNT_ID]
      query       = "FROM Transaction SELECT uniques(appName) SINCE 1 day ago"
    }

    options { show_apply_action = false }
  }
}
```

## Import

New Relic dashboards can be imported using their GUID:

```bash
$ terraform import newrelic_one_dashboard.my_dashboard <dashboard GUID>
```
