---
layout: "newrelic"
page_title: "New Relic: newrelic_one_dashboard"
sidebar_current: "docs-newrelic-resource-one-dashboard"
description: |-
  Create and manage dashboards in New Relic One.
---

# Resource: newrelic\_one\_dashboard

-> **IMPORTANT!**
Widgets must be ordered by row and column in your configuration. Out-of-order widgets cause spurious drift on subsequent `terraform plan` runs. See [Common Pitfalls](#common-pitfalls) for more gotchas.

~> **Version-gated features:** `tooltip` requires **v3.64.0+**. `billboard_settings` requires **v3.70.3+**. `chart_styles` (`gradient`, `line_interpolation`) requires **v3.81.0+**. The following require **v3.103.0+**: `description`, `link`, `y_axis_left_scale`, `hidden_columns`, `chart_types`, `chart_styles.line_widths`, `chart_styles.point_types`, `colors.color_palette`, `colors.group_color_mode`, `widget_treemap`.

## Example Usage

```hcl
resource "newrelic_one_dashboard" "example" {
  name        = "Application Performance"
  permissions = "public_read_only"

  # Dashboard-level variable — referenced in queries as {{appName}}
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
        query      = "FROM Transaction SELECT rate(count(*), 1 minute) WHERE appName = {{appName}} SINCE 30 minutes ago"
      }

      critical = "100"
      warning  = "80"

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
        query      = "FROM Transaction SELECT average(duration) FACET appName WHERE appName = {{appName}} TIMESERIES SINCE 1 hour ago"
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

See [Additional Examples](#additional-examples) for multi-page dashboards and cross-account queries. See [Nested `variable` blocks](#nested-variable-blocks) for the full variable schema.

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
| `widget_billboard` | Single metric value | `critical`, `warning`, `billboard_settings` | `line_interpolation` ✓ `gradient` ✓ | — |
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
| `widget_table` | Sortable data table | `linked_entity_guids`, `filter_current_dashboard`, `hidden_columns`, `threshold` | — | — |
| `widget_treemap` | Hierarchical rectangles | `colors` with `group_color_mode` | — | — |

-> **NOTE:** `widget_line` has full `chart_styles` support. `widget_area` supports `line_interpolation`, `gradient`, and `point_types` but not `line_widths`. `widget_stacked_bar` supports `gradient` only (`line_interpolation` is removed from its schema). `widget_billboard`, `widget_pie`, and `widget_histogram` support `line_interpolation` and `gradient`. All other widgets ignore `chart_styles` even if set.

## Common Widget Attributes

Every widget type supports these attributes:

| Attribute | Required | Type | Description |
|-----------|----------|------|-------------|
| `title` | Yes | string | Widget title shown in the UI. |
| `row` | Yes | int | Row from top-left, starting at `1`. |
| `column` | Yes | int | Column from top-left, starting at `1`. |
| `width` | No | int | Widget width `1`–`12`. Defaults to `4`. |
| `height` | No | int | Widget height `1`–`12`. Defaults to `3`. |
| `id` | Computed | string | The unique widget ID assigned by New Relic (read-only). |
| `description` | No | string | Brief description shown below the widget title. |
| `link` | No | string | URL the widget title links to (makes the title a clickable hyperlink). |
| `ignore_time_range` | No | bool | When `true`, this widget's time range overrides the dashboard time picker. Defaults to `false`. |
| `facet_show_other_series` | No | bool | Show "Other" group when a facet returns >2000 items. Defaults to `false`. |
| `legend_enabled` | No | bool | Display the chart legend. Defaults to `true`. |
| `y_axis_left_min` | No | float | Minimum left Y axis value. Set to clamp the bottom of the Y axis (e.g., `0` to prevent negative display). |
| `y_axis_left_max` | No | float | Maximum left Y axis value. Set to clamp the top of the Y axis (e.g., `100` for percentage charts). |
| `refresh_rate` | No | string | Per-widget refresh interval (overrides the dashboard-level auto-refresh for this widget only). Use `"auto"` to auto-select, or a numeric string in milliseconds: `"5000"` (5s), `"30000"` (30s), `"60000"` (1m), `"300000"` (5m), `"1800000"` (30m), `"3600000"` (1h), `"10800000"` (3h), `"43200000"` (12h), `"86400000"` (24h). Use `"0"` to disable auto-refresh for this widget. |
| `initial_sorting` | No | block | Default sort column and direction. See [`initial_sorting`](#nested-initial_sorting-blocks). Most meaningful for `widget_table`. |
| `data_format` | No | block | Per-column data formatting. See [`data_format`](#nested-data_format-blocks). Most commonly used with `widget_table` and `widget_billboard`. |
| `null_values` | No | block | Null data point handling. See [`null_values`](#nested-null_values-blocks). |
| `units` | No | block | Y axis unit labels. See [`units`](#nested-units-blocks). |
| `colors` | No | block | Per-series color customization. See [`colors`](#nested-colors-blocks). |
| `tooltip` | No | block | Tooltip mode. Supported on `widget_line`, `widget_area`, `widget_stacked_bar`. See [`tooltip`](#nested-tooltip-blocks). |
| `chart_styles` | No | block | Chart styling (gradient, line interpolation, line widths, point types). See [`chart_styles`](#nested-chart_styles-blocks). Actively used by `widget_line`, `widget_area`, `widget_stacked_bar`, `widget_billboard`, `widget_pie`, `widget_histogram`. |

## Per-Widget Attributes

### widget\_area

Displays time-series data as a filled area chart. Supports `chart_types` for per-series type overrides and `tooltip` for hover behavior.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `chart_types` | No | Per-series chart type overrides. See [`chart_types`](#nested-chart_types-blocks). |
| `tooltip` | No | Tooltip display mode. See [`tooltip`](#nested-tooltip-blocks). Valid values: `all`, `single`, `hidden`. |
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
    query      = "FROM SystemSample SELECT average(memoryUsedBytes) / 1e9 AS 'Used GB', average(memoryFreeBytes) / 1e9 AS 'Free GB' TIMESERIES SINCE 1 hour ago"
  }

  chart_types {
    series_overrides {
      series_name = "Free GB"
      chart_type  = "line"
    }
  }

  chart_styles {
    line_interpolation = "smooth"
    gradient           { enabled = true }
    point_types        { point_type = "circle" }
  }

  tooltip { mode = "single" }

  colors { color_palette = "sequentialBlue" }
}
```

### widget\_bar

Displays faceted data as a bar chart. Supports drill-down via `linked_entity_guids` or cross-filter with `filter_current_dashboard`.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `linked_entity_guids` | No | List of dashboard GUIDs to link for drill-down navigation. Computed when `filter_current_dashboard = true`. |
| `filter_current_dashboard` | No | When `true`, clicking a bar filters the current dashboard. Cannot be combined with `linked_entity_guids` pointing to a different dashboard. |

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

  # Clicking a bar filters all other widgets on this dashboard page
  filter_current_dashboard = true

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

Displays a single aggregated metric value prominently with optional critical/warning threshold coloring. The most common widget for KPI tiles.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `critical` | No | Value above which the widget turns red. Accepts numeric strings (e.g., `"100"` or `"5.5"`). |
| `warning` | No | Value above which the widget turns yellow. Accepts numeric strings. |
| `billboard_settings` | No | Link, visual alignment, and grid options. See [`billboard_settings`](#nested-billboard_settings-blocks). |

`chart_styles` support: `line_interpolation` ✓ · `gradient` ✓ · `line_widths` — · `point_types` —

-> **NOTE:** `data_format` and `initial_sorting` are common widget attributes (available to all widgets) but are most meaningful on `widget_billboard` and `widget_table`. See [Common Widget Attributes](#common-widget-attributes).

```hcl
widget_billboard {
  title       = "Error Rate"
  description = "Percentage of requests resulting in an error over the last 30 minutes"
  row         = 1
  column      = 1
  width       = 4
  height      = 3

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT percentage(count(*), WHERE error IS true) AS 'Error %' SINCE 30 minutes ago"
  }

  critical = "5"
  warning  = "2"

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

Displays a single metric as a horizontal bullet gauge relative to a target limit. The `limit` attribute is required and sets the 100% mark on the gauge.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `limit` | **Yes** | The target/limit value for the gauge. The query result is plotted as a fraction of this limit. |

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

Shows conversion rates across sequential steps as a funnel chart. Use NRQL `funnel()` to define the steps.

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

Displays data density as a color-coded grid. Useful for distribution patterns across two dimensions (e.g., transaction duration by application over time).

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `linked_entity_guids` | No | List of dashboard GUIDs for drill-down navigation. |
| `filter_current_dashboard` | No | When `true`, clicking a cell links to the current dashboard. See note below. |

-> **NOTE:** `filter_current_dashboard` is accepted by the schema for `widget_heatmap` but the automatic page-GUID linking is only processed for `widget_bar`, `widget_pie`, and `widget_table`. Use `linked_entity_guids` explicitly for heatmap drill-down.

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

  # Explicit drill-down: use linked_entity_guids for heatmap (filter_current_dashboard
  # is accepted but auto-linking is not processed for this widget type)
  linked_entity_guids = [newrelic_one_dashboard.detail_dashboard.guid]

  colors { color_palette = "sequentialBlue" }
}
```

### widget\_histogram

Renders a frequency distribution of a numeric attribute as a bar histogram.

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

Displays raw NRQL query results as formatted JSON. Useful for debugging data shapes, inspecting attribute names, and exploring event schemas.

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

The most feature-rich widget. Displays time-series data as line charts with full support for dual Y axes, thresholds, chart styling, tooltip configuration, and per-series type overrides.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `y_axis_left_zero` | No | When `true`, the left Y axis always starts at 0 regardless of data range. |
| `y_axis_left_scale` | No | Left Y axis scale. Valid values: `linear`, `logarithmic`. |
| `y_axis_right` | No | Secondary right Y axis configuration. See [`y_axis_right`](#nested-y_axis_right-blocks). |
| `threshold` | No | One or more colored horizontal threshold bands. See [`threshold` (line)](#nested-threshold-blocks-line-widget). |
| `is_label_visible` | No | When `true`, threshold labels are always visible (not just on hover). |
| `chart_types` | No | Per-series chart type overrides. See [`chart_types`](#nested-chart_types-blocks). |
| `tooltip` | No | Tooltip display mode. See [`tooltip`](#nested-tooltip-blocks). Valid values: `all`, `single`, `hidden`. |
| `unstable_chart_types` | No | **Deprecated.** Alias for `chart_types`. |

`chart_styles` support: `line_interpolation` ✓ · `gradient` ✓ · `line_widths` ✓ · `point_types` ✓ (full support)

```hcl
widget_line {
  title       = "Transaction Duration & Error Rate"
  description = "P50 latency and error rate over the last hour"
  link        = "https://one.newrelic.com/apm"
  row         = 1
  column      = 1
  width       = 8
  height      = 4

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
    from     = "1.0"
    to       = "2.0"
    severity = "warning"
  }

  threshold {
    name     = "Critical Latency"
    from     = "2.0"
    to       = "10.0"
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

  chart_types {
    series_overrides {
      series_name = "Error %"
      chart_type  = "area"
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

Displays log data in a structured table. Query the `Log` event type with NRQL to surface recent log entries with full attribute detail.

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

Renders static Markdown content. Does not support `nrql_query`. Use for dashboard guides, legends, links, and annotations.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `text` | **Yes** | Markdown source content to render. NRQL queries are not supported in this widget type. |

-> **NOTE:** `widget_markdown` does not accept `nrql_query`. Positional attributes (`title`, `row`, `column`, `width`, `height`) and metadata attributes (`description`, `link`) work normally. All query-related attributes (`facet_show_other_series`, `legend_enabled`, `null_values`, `units`, `colors`, `tooltip`, `chart_styles`) are accepted by the schema but have no effect on this widget type.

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

Displays proportional data as a pie or donut chart. Supports drill-down and cross-filtering like `widget_bar`.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `linked_entity_guids` | No | List of dashboard GUIDs for drill-down navigation. |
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

  filter_current_dashboard = true

  chart_styles {
    gradient { enabled = true }
  }

  colors { color_palette = "dynamic" }
}
```

### widget\_stacked\_bar

Displays time-series data as stacked bar segments. Useful for showing composition over time (e.g., throughput broken down by HTTP method).

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `chart_types` | No | Per-series chart type overrides. See [`chart_types`](#nested-chart_types-blocks). |
| `tooltip` | No | Tooltip display mode. See [`tooltip`](#nested-tooltip-blocks). Valid values: `all`, `single`, `hidden`. |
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
    query      = "FROM Transaction SELECT count(*) AS 'Requests', average(duration) AS 'Avg Duration' FACET request.method TIMESERIES SINCE 1 hour ago"
  }

  chart_types {
    series_overrides {
      series_name = "Avg Duration"
      chart_type  = "line"
    }
  }

  chart_styles {
    gradient { enabled = true }
  }

  tooltip { mode = "all" }
  colors  { color_palette = "dynamic" }
}
```

### widget\_table

Displays tabular data with sorting, filtering, thresholds, and column formatting. The most feature-rich data-display widget for structured data.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `linked_entity_guids` | No | List of dashboard GUIDs for drill-down navigation. Computed automatically when `filter_current_dashboard = true`. |
| `filter_current_dashboard` | No | When `true`, clicking a row filters the current dashboard. Automatically populates `linked_entity_guids` with the current page GUID. |
| `hidden_columns` | No | Columns to hide from view. See [`hidden_columns`](#nested-hidden_columns-blocks). |
| `threshold` | No | Per-column value thresholds for cell-level color coding. See [`threshold` (table)](#nested-threshold-blocks-table-widget). |
| `initial_sorting` | No | Default sort column and direction. See [`initial_sorting`](#nested-initial_sorting-blocks). |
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

  # Clicking a row filters all other widgets on this dashboard page by that transaction name
  filter_current_dashboard = true

  initial_sorting {
    name      = "Avg Duration"
    direction = "desc"
  }

  hidden_columns {
    column_name = "appName"
  }

  threshold {
    column_name = "Avg Duration"
    from        = "1.0"
    to          = "2.0"
    severity    = "warning"
  }

  threshold {
    column_name = "Avg Duration"
    from        = "2.0"
    to          = "100.0"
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

Displays hierarchical data as nested rectangles sized by a metric value. Use `colors` with `group_color_mode` to control the color grouping strategy.

| Attribute | Required | Description |
|-----------|----------|-------------|
| `nrql_query` | Yes | One or more NRQL queries. See [`nrql_query` (widget)](#nested-nrql_query-blocks-for-widgets). |
| `colors` | No | Color configuration including `group_color_mode`. See [`colors`](#nested-colors-blocks). |

-> **NOTE:** `group_color_mode` is only valid on `widget_treemap`. Valid values: `categorical`, `sequential`.

-> **NOTE:** `widget_treemap` does not support `chart_styles`. Setting it has no effect.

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

-> **NOTE:** Dashboard variables defined in `variable` blocks can be referenced in `query` strings using the `{{variable_name}}` syntax (e.g., `WHERE appName = {{appName}}`). The variable value is substituted at runtime in the New Relic UI. The literal `{{...}}` text is stored in Terraform state and is valid — no escaping is needed.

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

# With variable interpolation — {{appName}} is substituted at runtime in the UI
nrql_query {
  account_id = YOUR_ACCOUNT_ID
  query      = "FROM Transaction SELECT average(duration) WHERE appName = {{appName}} TIMESERIES SINCE 1 hour ago"
}
```

### Nested `variable` blocks

Dashboard variables can be referenced in NRQL queries using `{{variable_name}}` syntax. Use them to make your dashboards interactive — users can filter data without editing the HCL.

**Variable type quick-reference:**

| `type` | Populates from | Use case |
|--------|---------------|----------|
| `nrql` | NRQL query result | Dynamic list from live data (e.g., all app names) |
| `enum` | Hardcoded `item` blocks | Fixed set of options (e.g., environment names) |
| `string` | User text input | Free-form filter (e.g., hostname substring) |

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | Yes | Variable identifier used in NRQL queries as `{{name}}`. |
| `type` | Yes | Data source type. Valid values: `enum`, `nrql`, `string`. |
| `title` | Yes | Human-friendly label shown in the UI. |
| `replacement_strategy` | Yes | How the variable value substitutes into NRQL. `default` — let the platform decide (usually unquoted); `identifier` — wrap in backticks for use as a facet or attribute name; `number` — substitute as a raw numeric value; `string` — wrap in single quotes for string comparisons. |
| `default_values` | No | Default selected values. Use `["*"]` to select all. |
| `is_multi_selection` | No | Allow selecting multiple values. Only for `nrql` or `enum` types. |
| `item` | No | Selectable values for `enum` type. See [`item`](#nested-item-blocks). |
| `nrql_query` | No | NRQL query for `nrql` type. See [`nrql_query` (variable)](#nested-nrql_query-blocks-for-variables). |
| `options` | No | Additional options (see below). |

**`options` nested attributes:**

| Attribute | Description |
|-----------|-------------|
| `ignore_time_range` | (`nrql` type only) Override the time picker with the variable's query time range. |
| `excluded` | When `true`, the variable filter is not applied to queries even when a value is selected. Useful for optional filters. |
| `show_apply_action` | When multi-selection is enabled, show an "Apply" button to confirm selections. Only valid when `is_multi_selection = true`. |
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

  item {
    title = "Production"
    value = "production"
  }
  item {
    title = "Staging"
    value = "staging"
  }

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
| `title` | No | Human-friendly label shown in the UI. Defaults to `value` if omitted. |

### Nested `data_format` blocks

Formats individual columns in a widget's data output. Available on all widgets but most commonly used with `widget_billboard` and `widget_table`.

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | Yes | Column name to format (must match the NRQL alias or attribute name). |
| `type` | Yes | Format category. Valid values: `decimal`, `date`, `duration`, `recent-relative`, `custom`, `humanized`. |
| `format` | No | Date format string. Only used when `type = "custom"`. Must not be set when `type` is `duration` or `recent-relative`. |
| `precision` | No | Decimal places. Only used when `type = "decimal"`. Must not be set when `type` is `duration` or `recent-relative`. |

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
data_format {
  name = "duration"
  type = "duration"
}
data_format {
  name   = "timestamp"
  type   = "custom"
  format = "%Y-%m-%dT%X.%L%Z"
}
data_format {
  name      = "rate"
  type      = "decimal"
  precision = 2
}
data_format {
  name = "count"
  type = "humanized"
}
```

### Nested `billboard_settings` blocks

Billboard-specific configuration for links, visual alignment, and grid layout. All sub-blocks are optional.

| Argument | Required | Description |
|----------|----------|-------------|
| `link` | No | Clickable link configuration. Makes the entire billboard widget a hyperlink. |
| `visual` | No | Visual alignment and display settings. |
| `grid_options` | No | Grid layout configuration for multi-metric billboards. |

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

```hcl
# Full billboard_settings with all three sub-blocks
billboard_settings {
  link {
    new_tab = true
    title   = "Open in APM"
    url     = "https://one.newrelic.com/apm"
  }
  visual {
    alignment = "stacked"
    display   = "auto"
  }
  grid_options {
    columns = 2
    label   = 1
    value   = 1
  }
}
```

### Nested `null_values` blocks

Controls how null data points are rendered in charts.

| Argument | Required | Description |
|----------|----------|-------------|
| `null_value` | No | Global null handling. Valid values: `default`, `remove`, `preserve`, `zero`. |
| `series_overrides` | No | Per-series overrides. Each block has `null_value` and `series_name`. |

**`null_value` values:**

| Value | Behavior |
|-------|----------|
| `default` | Use the chart's default null handling (platform decides). |
| `remove` | Remove null data points from the chart entirely (gap in line). |
| `preserve` | Show null points as a distinct "null" marker. |
| `zero` | Treat null values as `0` (fills gaps with zero). |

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
| `unit` | No | Global unit label. Any string is accepted; common values listed below. |
| `series_overrides` | No | Per-series unit overrides. Each block has `unit` and `series_name`. |

**Common `unit` values:**

| Value | Rendered as |
|-------|-------------|
| `APDEX` | Apdex score |
| `BITS` | bits |
| `BITS_PER_SECOND` | bits/s |
| `BYTES` | bytes |
| `BYTES_PER_SECOND` | bytes/s |
| `CELSIUS` | °C |
| `COUNT` | count |
| `HERTZ` | Hz |
| `MESSAGES_PER_SECOND` | msgs/s |
| `MILLISECONDS` | ms |
| `OPERATIONS_PER_SECOND` | ops/s |
| `PAGES_PER_SECOND` | pages/s |
| `PERCENTAGE` | % |
| `REQUESTS_PER_MINUTE` | rpm |
| `REQUESTS_PER_SECOND` | rps |
| `SECONDS` | s |
| `TIMESTAMP` | timestamp |

-> **NOTE:** The `unit` value is passed directly to the API. The values above are the well-known constants used by the New Relic UI. Arbitrary strings (e.g., `"GB"`, `"rpm"`) are accepted but may not render with a known symbol.

```hcl
units {
  unit = "MILLISECONDS"
  series_overrides {
    series_name = "Error Rate"
    unit        = "PERCENTAGE"
  }
}
```

### Nested `colors` blocks

Customizes chart colors globally, by palette, or per series.

| Argument | Required | Description |
|----------|----------|-------------|
| `color` | No | Global base color. Accepted formats: RGB, HEX, or HSL. |
| `color_palette` | No | Built-in color palette. Valid values: `consistent` (same color for the same series name across charts), `dynamic` (auto-assigns distinct colors per series), `sequentialBlue` (gradient of blue shades, useful for single-series charts). |
| `group_color_mode` | No | Treemap color grouping mode. Valid values: `categorical` (each group gets a distinct color), `sequential` (gradient based on value magnitude). **Only valid on `widget_treemap`.** |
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
| `mode` | Yes | Tooltip display mode. Valid values: `all` (show all series in one tooltip), `single` (show only the hovered series), `hidden` (disable tooltips entirely). |

```hcl
tooltip { mode = "single" }
```

### Nested `chart_styles` blocks

Customizes chart line and point appearance. Only specific widget types actively expand and persist `chart_styles` values:

| Widget | `line_interpolation` | `gradient` | `line_widths` | `point_types` |
|--------|:--------------------:|:----------:|:-------------:|:-------------:|
| `widget_line` | ✓ | ✓ | ✓ | ✓ |
| `widget_area` | ✓ | ✓ | — | ✓ |
| `widget_stacked_bar` | — | ✓ | — | — |
| `widget_billboard` | ✓ | ✓ | — | — |
| `widget_pie` | ✓ | ✓ | — | — |
| `widget_histogram` | ✓ | ✓ | — | — |

-> **NOTE:** See the [Widget Quick-Reference Catalog](#widget-quick-reference-catalog) for a per-widget breakdown. `line_widths` is only available on `widget_line`. `point_types` is available on `widget_line` and `widget_area`. `widget_stacked_bar` does not support `line_interpolation`.

**`line_interpolation`** — how data points are connected:

| Value | Description |
|-------|-------------|
| `linear` | Straight lines between points (default). |
| `smooth` | Curved (bezier) lines. |
| `stepBefore` | Step function, step before the data point. |
| `stepAfter` | Step function, step after the data point. |

**`gradient`** — vertical color gradient fill:

| Attribute | Required | Description |
|-----------|----------|-------------|
| `enabled` | Yes | `true` to enable the gradient fill, `false` to disable. |

**`line_widths`** — line thickness. Supported on `widget_line` only:

| Attribute | Required | Description |
|-----------|----------|-------------|
| `line_width` | No | Global line width. Valid values: `1`, `2`, `3`, `4`. Set to `0` to reset to the chart default. |
| `series_overrides` | No | Per-series overrides. Each block has `series_name` (required) and `line_width` (required, same valid values). |

**`point_types`** — data point markers. Supported on `widget_line` and `widget_area`:

| Attribute | Required | Description |
|-----------|----------|-------------|
| `point_type` | No | Global point marker style. Valid values: `none`, `circle`, `square`, `diamond`. |
| `series_overrides` | No | Per-series overrides. Each block has `series_name` (required) and `point_type` (required, same valid values). |

```hcl
# Full chart_styles on widget_line (all four sub-blocks)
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

# Minimal chart_styles — gradient only (works on all 6 supporting widgets)
chart_styles {
  gradient { enabled = true }
}

# Step interpolation with gradient fill on widget_area
chart_styles {
  line_interpolation = "stepAfter"
  gradient           { enabled = true }
}
```

### Nested `chart_types` blocks

Overrides the chart type for individual series in a combo chart. Supported on `widget_line`, `widget_area`, and `widget_stacked_bar`.

| Argument | Required | Description |
|----------|----------|-------------|
| `series_overrides` | No | Per-series overrides. Each block has `series_name` (required) and `chart_type` (required). |

Valid `chart_type` values: `area`, `line`.

~> **Migration:** `unstable_chart_types` is a deprecated alias for `chart_types` and will be removed in a future release. Rename any existing `unstable_chart_types` blocks to `chart_types` — the internal structure is identical.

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

Hides specific columns from a `widget_table` display. The column data is still fetched and available in the underlying query result, but not rendered in the table UI.

| Argument | Required | Description |
|----------|----------|-------------|
| `column_name` | Yes | Exact column name to hide. Must match the NRQL alias or attribute name exactly (case-sensitive). |

```hcl
widget_table {
  # ...
  hidden_columns { column_name = "appId"       }
  hidden_columns { column_name = "entityGuid"  }
}
```

### Nested `threshold` blocks (line widget)

Defines colored horizontal bands on a line chart to indicate severity zones. Multiple `threshold` blocks can be specified to cover different ranges.

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | No | Display name for the threshold band. |
| `from` | No | Lower bound of the threshold range (numeric string, e.g., `"0.5"`). |
| `to` | No | Upper bound of the threshold range (numeric string). |
| `severity` | No | Visual severity color. Valid values: `warning`, `severe`, `critical`, `success`, `unavailable`. |

-> **NOTE:** `from` and `to` must be valid floating-point numbers in string form. Terraform validates this and returns an error if the values cannot be parsed as floats.

```hcl
threshold {
  name     = "Warning Zone"
  from     = "0.5"
  to       = "1.0"
  severity = "warning"
}
threshold {
  name     = "Critical Zone"
  from     = "1.0"
  to       = "10.0"
  severity = "critical"
}
```

### Nested `threshold` blocks (table widget)

Applies cell-level color coding to a specific column in a `widget_table`.

| Argument | Required | Description |
|----------|----------|-------------|
| `column_name` | No | The column to apply the threshold to. Must match the NRQL alias exactly. |
| `from` | No | Lower bound of the threshold range (numeric string). |
| `to` | No | Upper bound of the threshold range (numeric string). |
| `severity` | No | Visual severity. Valid values: `warning`, `severe`, `critical`, `success`, `unavailable`. |

```hcl
threshold {
  column_name = "duration"
  from        = "1.0"
  to          = "2.0"
  severity    = "warning"
}
threshold {
  column_name = "duration"
  from        = "2.0"
  to          = "100.0"
  severity    = "critical"
}
```

### Nested `initial_sorting` blocks

Sets the default sort column and direction when the widget is first loaded. Supported on all widgets but only meaningful for `widget_table`.

| Argument | Required | Description |
|----------|----------|-------------|
| `name` | Yes | Column name to sort by. Must match the NRQL alias or attribute name exactly. |
| `direction` | Yes | Sort direction. Valid values: `asc`, `desc`. |

```hcl
initial_sorting {
  name      = "duration"
  direction = "desc"
}
```

### Nested `y_axis_right` blocks

Configures a secondary Y axis on the right side of `widget_line`. Use this to overlay metrics with different scales on the same chart.

| Argument | Required | Description |
|----------|----------|-------------|
| `y_axis_right_zero` | No | When `true`, the right axis starts at 0. |
| `y_axis_right_min` | No | Minimum value for the right axis. |
| `y_axis_right_max` | No | Maximum value for the right axis. |
| `y_axis_right_series` | No | List of series names to plot against the right axis. Series names must match the NRQL aliases exactly. |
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

## Common Pitfalls

**Widget ordering causes drift.** Terraform compares widgets by their position in the state list, not by their `row`/`column` values. If your HCL lists widgets in a different order than New Relic returns them, `terraform plan` will show constant spurious changes. Always sort your widget blocks by `row` ascending, then `column` ascending.

**`critical` and `warning` are strings, not numbers.** The `widget_billboard` schema uses `TypeString` for these fields. Use `critical = "100"`, not `critical = 100`. Terraform will return a type error with an integer.

**`account_id` vs `account_ids`.** Widget `nrql_query` blocks use `account_id` (singular string). Variable `nrql_query` blocks use `account_ids` (plural list of ints). Mixing them up gives a schema error. See [Schema Differences](#important-nrql_query-blocks-schema-differences).

**`threshold.from` and `threshold.to` are strings.** Both line widget and table widget threshold blocks use `TypeString` for `from` and `to`. Use `from = "1.0"`, not `from = 1.0`.

**`filter_current_dashboard` on heatmap does not auto-link.** The schema accepts `filter_current_dashboard` on `widget_heatmap`, but the provider only auto-populates `linked_entity_guids` for `widget_bar`, `widget_pie`, and `widget_table`. For heatmap drill-down, set `linked_entity_guids` explicitly.

**Multiple `nrql_query` blocks create multiple series.** Each `nrql_query` block in a widget contributes an independent series to the chart. The query must use a consistent `TIMESERIES` clause for time-series charts. The NRQL `AS` alias becomes the series name in `chart_types`, `line_widths`, `point_types`, `units`, and `colors.series_overrides`.

**`column + width - 1` must not exceed 12.** New Relic dashboards are 12 columns wide. A widget at `column = 5` with `width = 9` occupies columns 5–13, which overflows the grid. The constraint is `column + width - 1 ≤ 12` (equivalently, `column ≤ 13 - width`). Exceeding this causes a create/update API error.

**`is_label_visible` requires `threshold` blocks.** This attribute controls whether threshold band labels are always shown (vs. on hover only). It has no visible effect unless at least one `threshold {}` block is also set on the same `widget_line`.

**`y_axis_left_scale = "logarithmic"` can hide zero/negative values.** Logarithmic scales cannot represent zero or negative numbers. If your data includes zeros, the chart will silently drop those points when using `logarithmic` scale.

**`refresh_rate` is a string of milliseconds.** This attribute takes a string, not a number: `refresh_rate = "30000"` (30 seconds), not `refresh_rate = 30000`. Valid values are `"auto"`, `"0"` (disable), or a numeric millisecond string from the allowed set (`"5000"`, `"30000"`, `"60000"`, `"300000"`, `"1800000"`, `"3600000"`, `"10800000"`, `"43200000"`, `"86400000"`).

**`default_values = ["*"]` selects all only for `nrql` and `enum` variables.** For `string` variables, `"*"` is treated as the literal string asterisk, not a wildcard. For `nrql` or `enum` types, `["*"]` causes all options to be pre-selected on first load.

**Variable `replacement_strategy` affects NRQL syntax.** Use `identifier` for facet names and attribute names (wraps value in backticks: `` `production` ``). Use `string` for string comparisons (wraps in single quotes: `'production'`). Use `number` for numeric comparisons (no quoting). Using the wrong strategy produces syntactically invalid NRQL at runtime.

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

### Combo chart: line + area series on the same widget

Use `chart_types` to overlay different chart types in a single `widget_line` widget. This creates a visual distinction between primary and secondary metrics.

```hcl
widget_line {
  title  = "Throughput and Error Rate"
  row    = 4
  column = 1
  width  = 12
  height = 4

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT rate(count(*), 1 minute) AS 'Throughput (rpm)' TIMESERIES SINCE 1 hour ago"
  }

  nrql_query {
    account_id = YOUR_ACCOUNT_ID
    query      = "FROM Transaction SELECT percentage(count(*), WHERE error IS true) AS 'Error Rate (%)' TIMESERIES SINCE 1 hour ago"
  }

  # Render throughput as a filled area, error rate as a line
  chart_types {
    series_overrides {
      series_name = "Throughput (rpm)"
      chart_type  = "area"
    }
  }

  # Assign error rate to the right Y axis (0–100%)
  y_axis_right {
    y_axis_right_min    = 0
    y_axis_right_max    = 100
    y_axis_right_series = ["Error Rate (%)"]
    y_axis_right_scale  = "linear"
  }

  # Smooth curves and thin line for the error rate
  chart_styles {
    line_interpolation = "smooth"
    line_widths {
      line_width = 1
    }
  }

  tooltip { mode = "all" }

  units {
    unit = "REQUESTS_PER_MINUTE"
    series_overrides {
      series_name = "Error Rate (%)"
      unit        = "PERCENTAGE"
    }
  }
}
```

## Import

New Relic dashboards can be imported using their GUID:

```bash
$ terraform import newrelic_one_dashboard.my_dashboard <dashboard GUID>
```

## See Also

- [`newrelic_one_dashboard_json`](one_dashboard_json.html) — Create a dashboard from a raw JSON blob (useful for dashboards exported from the UI).
- [`newrelic_one_dashboard_raw`](one_dashboard_raw.html) — Create a dashboard using a raw widget definition map.
- [New Relic NRQL reference](https://docs.newrelic.com/docs/query-your-data/nrql-new-relic-query-language/get-started/introduction-nrql-new-relics-query-language/) — NRQL language reference for writing queries.
- [New Relic dashboard guide](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/introduction-dashboards/) — Overview of New Relic dashboards and how they work.
- [Import/export dashboards](https://docs.newrelic.com/docs/query-your-data/explore-query-data/dashboards/dashboards-charts-import-export-data/) — How to export a dashboard JSON for use with `newrelic_one_dashboard_json` or the CLI converter.
