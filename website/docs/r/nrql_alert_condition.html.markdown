---
layout: 'newrelic'
page_title: 'New Relic: newrelic_nrql_alert_condition'
sidebar_current: 'docs-newrelic-resource-nrql-alert-condition'
description: |-
  Create and manage a NRQL alert condition for a policy in New Relic.
---

# Resource: newrelic_nrql_alert_condition

Use this resource to create and manage NRQL alert conditions in New Relic.

A condition is either configured in full, as in the examples below, or created from a [Smart Alerts](https://docs.newrelic.com/docs/alerts/smart-alerts/) condition template, which supplies most of its configuration. A condition from a template takes a `template` block and may set only some of the arguments: see [Conditions from a Template](#conditions-from-a-template).

-> **IMPORTANT!** Version 2.0.0 of the New Relic Terraform Provider introduces some [additional requirements](/providers/newrelic/newrelic/latest/docs/guides/migration_guide_v2) for configuring the provider.
<br><br>
Before upgrading to version 2.0.0 or later, it is recommended to upgrade to the most recent 1.x version of the provider and ensure that your environment successfully runs `terraform plan` without unexpected changes.

## Example Usage

##### Type: `static` (default)
```hcl
resource "newrelic_alert_policy" "foo" {
  name = "foo"
}

resource "newrelic_nrql_alert_condition" "foo" {
  account_id                     = 12345678
  policy_id                      = newrelic_alert_policy.foo.id
  type                           = "static"
  name                           = "foo"
  description                    = "Alert when transactions are taking too long"
  title_template                 = "Issue in environment: {{ tags.environment }}"
  target_entity                  = "MXxBUE18QVBQTElDQVRJT058MQ"
  runbook_url                    = "https://www.example.com"
  enabled                        = true
  violation_time_limit_seconds   = 3600
  fill_option                    = "static"
  fill_value                     = 1.0
  aggregation_window             = 60
  aggregation_method             = "event_flow"
  aggregation_delay              = 120
  expiration_duration            = 120
  open_violation_on_expiration   = true
  close_violations_on_expiration = true
  ignore_on_expected_termination = true
  slide_by                       = 30

  nrql {
    query = "SELECT average(duration) FROM Transaction where appName = 'Your App'"
  }

  critical {
    operator              = "above"
    threshold             = 5.5
    threshold_duration    = 300
    threshold_occurrences = "ALL"
  }

  warning {
    operator              = "above"
    threshold             = 3.5
    threshold_duration    = 600
    threshold_occurrences = "ALL"
  }
}
```
See additional [examples](#additional-examples).

## Argument Reference

The following arguments are supported:

- `account_id` - (Optional) The New Relic account ID of the account you wish to create the condition. Defaults to the account ID set in your environment variable `NEW_RELIC_ACCOUNT_ID`.
- `baseline_direction` - (Optional) The baseline direction of a _baseline_ NRQL alert condition. Valid values are: `lower_only`, `upper_and_lower`, `upper_only` (case insensitive).
- `description` - (Optional) The description of the NRQL alert condition.
- `title_template` - (Optional) The custom title to be used when incidents are opened by the condition. Setting this field will override the default title. Must be [Handlebars](https://handlebarsjs.com/) format.
- `target_entity` - (Optional) BETA PREVIEW: The GUID of the entity explicitly targeted by the condition. Issues triggered by this condition will affect the health status of this entity instead of having the affected entity detected automatically. The entity's account ID must be either `account_id` or `nrql.data_account_id`.
- `policy_id` - (Required) The ID of the policy where this condition should be used.
- `name` - (Required without a `template`) The title of the condition.
- `type` - (Optional) The type of the condition. Valid values are `static`, `baseline`, or `outlier`. Defaults to `static`.
<small>\***Note**: **BETA PREVIEW: the `outlier` field is in limited release and only enabled for preview on a per-account basis.**</small>

- `runbook_url` - (Optional) Runbook URL to display in notifications.
- `enabled` - (Optional) Whether to enable the alert condition. Valid values are `true` and `false`. Defaults to `true`.
- `nrql` - (Required without a `template`) A NRQL query. See [NRQL](#nrql) below for details.
- `term` - (Optional) **DEPRECATED** Use `critical`, and `warning` instead. A list of terms for this condition. See [Terms](#terms) below for details.
- `critical` - A list containing the `critical` threshold values. Without a `template`, at least one `critical` or `warning` threshold must be defined. See [Terms](#terms) below for details.
- `warning` - A list containing the `warning` threshold values. Without a `template`, at least one `critical` or `warning` threshold must be defined. See [Terms](#terms) below for details.
- `violation_time_limit` - (Optional) **DEPRECATED:** Use `violation_time_limit_seconds` instead. Sets a time limit, in hours, that will automatically force-close a long-lasting incident after the time limit you select. Possible values are `ONE_HOUR`, `TWO_HOURS`, `FOUR_HOURS`, `EIGHT_HOURS`, `TWELVE_HOURS`, `TWENTY_FOUR_HOURS`, `THIRTY_DAYS` (case insensitive).<br>
<small>\***Note**: One of `violation_time_limit` _or_ `violation_time_limit_seconds` must be set, but not both.</small>

- `violation_time_limit_seconds` - (Optional) Sets a time limit, in seconds, that will automatically force-close a long-lasting incident after the time limit you select. The value must be between 300 seconds (5 minutes) to 2592000 seconds (30 days) (inclusive). <br>
<small>\***Note**: One of `violation_time_limit` _or_ `violation_time_limit_seconds` must be set, but not both.</small>

- `fill_option` - (Optional) Which strategy to use when filling gaps in the signal. Possible values are `none`, `last_value` or `static`. If `static`, the `fill_value` field will be used for filling gaps in the signal.
- `fill_value` - (Optional, required when `fill_option` is `static`) This value will be used for filling gaps in the signal.
- `aggregation_window` - (Optional) The duration of the time window used to evaluate the NRQL query, in seconds. The value must be at least 30 seconds, and no more than 21600 seconds (6 hours). Default is 60 seconds.
- `expiration_duration` - (Optional) The amount of time (in seconds) to wait before considering the signal expired. The value must be at least 30 seconds, and no more than 172800 seconds (48 hours).
- `open_violation_on_expiration` - (Optional) Whether to create a new incident to capture that the signal expired.
- `close_violations_on_expiration` - (Optional) Whether to close all open incidents when the signal expires.
- `ignore_on_expected_termination` - (Optional) Whether an alert condition should ignore expected termination of a signal when considering whether to create a loss of signal incident. Defaults to false.
- `aggregation_method` - (Optional) Determines when we consider an aggregation window to be complete so that we can evaluate the signal for incidents. Possible values are `cadence`, `event_flow` or `event_timer`. Default is `event_flow`. `aggregation_method` cannot be set with `nrql.evaluation_offset`.
- `aggregation_delay` - (Optional) How long we wait for data that belongs in each aggregation window. Depending on your data, a longer delay may increase accuracy but delay notifications. Use `aggregation_delay` with the `event_flow` and `cadence` methods. The maximum delay is 1200 seconds (20 minutes) when using `event_flow` and 3600 seconds (60 minutes) when using `cadence`. In both cases, the minimum delay is 0 seconds and the default is 120 seconds. `aggregation_delay` cannot be set with `nrql.evaluation_offset`.
- `aggregation_timer` - (Optional) How long we wait after each data point arrives to make sure we've processed the whole batch. Use `aggregation_timer` with the `event_timer` method. The timer value can range from 0 seconds to 1200 seconds (20 minutes); the default is 60 seconds. `aggregation_timer` cannot be set with `nrql.evaluation_offset`.
- `evaluation_delay` - (Optional) How long we wait until the signal starts evaluating. The maximum delay is 7200 seconds (120 minutes). To turn off the delay, set it to `0` or leave it out.
- `slide_by` - (Optional) Gathers data in overlapping time windows to smooth the chart line, making it easier to spot trends. The `slide_by` value is specified in seconds and must be smaller than and a factor of the `aggregation_window`.
- `signal_seasonality` - (Optional) Seasonality under which a condition's signal(s) are evaluated. Only available for baseline conditions. Valid values are: `NEW_RELIC_CALCULATION`, `HOURLY`, `DAILY`, `WEEKLY`, or `NONE`. To have New Relic calculate seasonality automatically, set to `NEW_RELIC_CALCULATION`. To turn off seasonality completely, set to `NONE`.
- `outlier_configuration` - (Optional) **BETA PREVIEW:** The configuration block for `outlier` NRQL alert conditions. See [Outlier Configuration](#outlier-configuration) below for details.
- `template` - (Optional) **BETA PREVIEW: the `template` field is in limited release and only enabled for preview on a per-account basis.** The [Smart Alerts](https://docs.newrelic.com/docs/alerts/smart-alerts/) condition template to create the condition from. See [Conditions from a Template](#conditions-from-a-template) below for details.

## NRQL

The `nrql` block supports the following arguments:

- `query` - (Required) The NRQL query to execute for the condition.
- `data_account_id` - (Optional) The account ID to use for the alert condition's query as specified in the the `query` field. If `data_account_id` is not specified, then the condition's query will be evaluated against the `account_id`. Note that the `account_id` must have read privileges for the `data_account_id` or else the condition will be invalid.
- `evaluation_offset` - (Optional) **DEPRECATED:** Use `aggregation_method` instead. Represented in minutes and must be within 1-20 minutes (inclusive). NRQL queries are evaluated based on their `aggregation_window` size. The start time depends on this value. It's recommended to set this to 3 windows. An offset of less than 3 windows will trigger incidents sooner, but you may see more false positives and negatives due to data latency. With `evaluation_offset` set to 3 windows and an `aggregation_window` of 60 seconds, the NRQL time window applied to your query will be: `SINCE 3 minutes ago UNTIL 2 minutes ago`. `evaluation_offset` cannot be set with `aggregation_method`, `aggregation_delay`, or `aggregation_timer`.<br>
- `since_value` - (Optional)  **DEPRECATED:** Use `aggregation_method` instead. The value to be used in the `SINCE <X> minutes ago` clause for the NRQL query. Must be between 1-20 (inclusive). <br>

## Terms

~> **NOTE:** The direct use of the `term` has been deprecated, and users should use `critical` and `warning` instead.  What follows now applies to the named priority attributes for `critical` and `warning`, but for those attributes the priority is not allowed. Without a `template`, at least one `critical` or `warning` term must be defined.

NRQL alert conditions support up to two terms. Without a `template`, at least one `term` must have `priority` set to `critical` and the second optional `term` must have `priority` set to `warning`.

The `term` block supports the following arguments:

- `operator` - (Optional) Valid values are `above`, `above_or_equals`, `below`, `below_or_equals`, `equals`, or `not_equals` (case insensitive). Defaults to `equals`. Note that when using a `type` of `baseline`, the only valid option here is `above`.
- `priority` - (Optional) `critical` or `warning`. Defaults to `critical`.
- `threshold` - (Required without a `template`) The value which will trigger an incident.
<br>For _baseline_ NRQL alert conditions, the value must be in the range [1, 1000]. The value is the number of standard deviations from the baseline that the metric must exceed in order to create an incident.
- `threshold_duration` - (Optional) The duration, in seconds, that the threshold must violate in order to create an incident. Value must be a multiple of the `aggregation_window` (which has a default of 60 seconds).
<br>For _baseline_ NRQL alert conditions, the value must be within 120-86400 seconds (inclusive).
<br>For _static_ NRQL alert conditions, the value must be within 60-86400 seconds (inclusive).

- `threshold_occurrences` - (Optional) The criteria for how many data points must be in violation for the specified threshold duration. Valid values are: `all` or `at_least_once` (case insensitive).
- `duration` - (Optional) **DEPRECATED:** Use `threshold_duration` instead. The duration of time, in _minutes_, that the threshold must violate for in order to create an incident. Must be within 1-120 (inclusive).
- `time_function` - (Optional) **DEPRECATED:** Use `threshold_occurrences` instead. The criteria for how many data points must be in violation for the specified threshold duration. Valid values are: `all` or `any`.
- `prediction` - (Optional) **BETA PREVIEW: the `prediction` field is in limited release and only enabled for preview on a per-account basis.** Use `prediction` to open alerts when your static threshold is predicted to be reached in the future. The `prediction` field is only available for _static_ NRQL alert conditions. See [Prediction](#prediction) below for details.
- `disable_health_status_reporting` - (Optional) `true` or `false`. Defaults to `false` when field not included in TF config. Violations will not change system health status for this term.
- `disable_event_creation` - (Optional) **BETA PREVIEW: the `disable_event_creation` field is in limited release and only enabled for preview on a per-account basis.** `true` or `false`. Defaults to `false` when field not included in TF config. When set to `true`, violations will not create events.
- `threshold_generation` - (Optional) **BETA PREVIEW: the `threshold_generation` field is in limited release and only enabled for preview on a per-account basis.** Changes to how the term's thresholds are generated. See [Threshold Generation](#threshold-generation) below for details.
- `user_defined_threshold` - (Optional) **BETA PREVIEW: the `user_defined_threshold` field is in limited release and only enabled for preview on a per-account basis.** A threshold for chosen signals, in place of a generated one. Can be repeated. See [User-Defined Thresholds](#user-defined-thresholds) below for details.

~> **NOTE:** Without a `template`, when a `critical` or `warning` block is added to this resource, using either `duration` or `threshold_duration` (one of the two) is mandatory. Both of these should not be specified.

~> **NOTE:** Without a `template`, when a `critical` or `warning` block is added to this resource, using either `time_function` or `threshold_occurrences` (one of the two) is mandatory. Both of these should not be specified.

### Prediction

~> **BETA PREVIEW:** The `prediction` block is in limited release and only enabled for preview on a per-account basis.

~> **NOTE:** The `prediction` block is only available for _static_ NRQL alert conditions.

The `prediction` block supports the following arguments:

- `predict_by` - (Optional) The duration, in seconds, that the prediction should look into the future. Default is 3600 seconds (1 hour).
- `prefer_prediction_violation` - (Optional) If a prediction incident is open when a term's static threshold is breached by the actual signal, default behavior is to close the prediction incident and open a static incident. Setting `prefer_prediction_violation` to `true` overrides this behavior leaving the prediction incident open and preventing a static incident from opening. Default is false.

### Threshold Generation

~> **BETA PREVIEW:** The `threshold_generation` block is in limited release and only enabled for preview on a per-account basis.

~> **NOTE:** The `threshold_generation` block is only available for conditions with a `template`. See [Conditions from a Template](#conditions-from-a-template) below.

A condition created from a template generates its thresholds when it's created, one for each signal, or for each group of signals with a `threshold_scope`. The `threshold_generation` block changes how. Each argument it leaves out keeps the template term's value.

The `threshold_generation` block supports the following arguments:

- `multiplier` - (Optional) Multiplies each generated threshold by 1.2 to the power of `multiplier`: `1` multiplies them by 1.2, `-1` divides them by 1.2, and `0` leaves them unchanged.
- `min_value` - (Optional) The lowest threshold generation may produce.
- `max_value` - (Optional) The highest threshold generation may produce.
- `threshold_scope` - (Optional) A list of attributes to group signals by, with one threshold generated for each group. Each must be a `FACET` attribute of the condition's query.

### User-Defined Thresholds

~> **BETA PREVIEW:** The `user_defined_threshold` block is in limited release and only enabled for preview on a per-account basis.

~> **NOTE:** The `user_defined_threshold` block is only available for conditions with a `template`. See [Conditions from a Template](#conditions-from-a-template) below.

A `user_defined_threshold` sets the threshold for the signals matching its facets, in place of a generated one. A term's `user_defined_threshold` blocks replace the template term's user-defined thresholds. Leave them all out to keep the template's.

The `user_defined_threshold` block supports the following arguments:

- `threshold` - (Required) The value which will trigger an alert event.
- `facet` - (Required) The facet values of the signals the threshold applies to. Can be repeated. Each `facet` supports:
  - `name` - (Required) The name of a `FACET` attribute of the condition's query.
  - `value` - (Optional) The attribute's value. Leave it out to match signals that have no value for the attribute.

The `facet` blocks must name every `FACET` attribute of the condition's query. With a `threshold_scope`, they must name exactly the `threshold_scope` attributes instead.

~> **NOTE:** Drift detection isn't currently supported for the `threshold_generation` and `user_defined_threshold` blocks. Terraform keeps the values it last applied: a change made outside Terraform, for example in the New Relic UI, doesn't show in `terraform plan`, and `terraform apply` doesn't revert it.

## Attributes Reference

In addition to all arguments above, the following attributes are exported:

- `id` - The ID of the NRQL alert condition. This is a composite ID with the format `<policy_id>:<condition_id>` - e.g. `538291:6789035`.
- `entity_guid` - The unique entity identifier of the NRQL Condition in New Relic.

## Outlier Configuration

~> **BETA PREVIEW:** The `outlier` condition type is in limited release and only enabled for preview on a per-account basis.

~> **NOTE:** The `outlier_configuration` block is only available for _outlier_ NRQL alert conditions.

The `outlier_configuration` block supports the following nested block:
- `dbscan` - (Required) The DBSCAN algorithm configuration block.

`dbscan` supports the following arguments:
- `epsilon` - (Required) The maximum distance between two samples for one to be considered as in the neighborhood of the other. Value must be > 0.
- `minimum_points` - (Required) The number of samples in a neighborhood for a point to be considered as a core point. This includes the point itself. Value must be >= 1.
- `evaluation_group_facet` - (Optional) NRQL facet attribute used to segment data into groups (e.g. `host`, `region`) before running outlier detection. Omit to evaluate all results together.

Notes:
- Currently only `dbscan` is supported.

## Conditions from a Template

~> **BETA PREVIEW:** Creating conditions from templates is in limited release and only enabled for preview on a per-account basis.

A condition with a `template` block is created from a [Smart Alerts](https://docs.newrelic.com/docs/alerts/smart-alerts/) condition template. Look templates up with the [`newrelic_nrql_alert_condition_template`](/providers/newrelic/newrelic/latest/docs/data-sources/nrql_alert_condition_template) data source. Each argument the configuration leaves out comes from the template, so a condition can set as little as its `policy_id` and `template`.

The `template` block supports the following arguments:

- `id` - (Required) The template's ID.
- `version` - (Required) The template's version.

A condition with a `template` may set only these arguments, and `terraform plan` reports an error for any other:

- `account_id`, `policy_id`, `name`, `description`, `title_template` and `aggregation_window`.
- `nrql.query`. It may only add conditions to the `WHERE` clause of the template's query and attributes to its `FACET` clause. The data source doesn't return the template's query: to start from it, for example to add a filter or an attribute for a `threshold_scope`, copy it from the condition's setup in the Smart Alerts UI.
- `critical` and `warning`, with only `threshold_duration`, `threshold_generation` and `user_defined_threshold`. A `critical` or `warning` block changes the template's term with that priority, so the template must have one: otherwise `terraform apply` fails. Templates currently have only a `critical` term. A block the configuration leaves out keeps the template's term.

Generating the thresholds can take several minutes, and `terraform apply` waits up to 10 minutes for the condition to be created. If it isn't, the apply fails with the reason, and no condition is created.

~> **NOTE:** A condition with a `template` can't be updated in place: any change to its configuration, including a new template `version`, replaces the condition, and generates its thresholds again.

~> **NOTE:** Adding a `template` block to an existing condition, or removing it, replaces the condition. Without a `template`, the configuration must set everything the template supplied, such as `name`, `nrql` and each term's `threshold`.

~> **NOTE:** Removing an argument from the configuration of a condition with a `template` doesn't change the condition: it keeps the value last applied. To go back to the template's values, replace the condition, e.g. with `terraform apply -replace`.

```hcl
data "newrelic_nrql_alert_condition_template" "response_time" {
  standard_key  = "response_time"
  entity_domain = "APM"
  entity_type   = "APPLICATION"
  key           = "new_relic"
}

resource "newrelic_alert_policy" "foo" {
  name = "foo"
}

resource "newrelic_nrql_alert_condition" "response_time" {
  policy_id      = newrelic_alert_policy.foo.id
  description    = "Alert when transactions are taking too long"
  title_template = "Response time is high: {{conditionName}}"

  template {
    id      = data.newrelic_nrql_alert_condition_template.response_time.id
    version = data.newrelic_nrql_alert_condition_template.response_time.version
  }

  critical {
    threshold_duration = 600

    threshold_generation {
      multiplier = 1
      min_value  = 0
    }

    user_defined_threshold {
      threshold = 15000

      facet {
        name  = "entityName"
        value = "Checkout Service"
      }
    }
  }
}
```

## Additional Examples

##### Created from a template

See [Conditions from a Template](#conditions-from-a-template).

##### Type: `baseline`

[Baseline NRQL alert conditions](https://docs.newrelic.com/docs/alerts/new-relic-alerts/defining-conditions/create-baseline-alert-conditions) are dynamic in nature and adjust to the behavior of your data. The example below demonstrates a baseline NRQL alert condition for alerting when transaction durations are above a specified threshold and dynamically adjusts based on data trends.

```hcl
resource "newrelic_alert_policy" "foo" {
  name = "foo"
}

resource "newrelic_nrql_alert_condition" "foo" {
  type                         = "baseline"
  account_id                   = 12345678
  name                         = "foo"
  policy_id                    = newrelic_alert_policy.foo.id
  description                  = "Alert when transactions are taking too long"
  enabled                      = true
  runbook_url                  = "https://www.example.com"
  violation_time_limit_seconds = 3600
  aggregation_method           = "event_flow"
  aggregation_delay            = 120
  slide_by                     = 30

  # baseline type only
  baseline_direction = "upper_only"
  signal_seasonality = "weekly"

  nrql {
    query = "SELECT percentile(duration, 95) FROM Transaction WHERE appName = 'ExampleAppName'"
  }

  critical {
    operator              = "above"
    threshold             = 5.5
    threshold_duration    = 300
    threshold_occurrences = "all"
  }

  warning {
    operator              = "above"
    threshold             = 3.5
    threshold_duration    = 600
    threshold_occurrences = "all"
  }
}
```
<br> 

##### Type: `outlier`

~> **BETA PREVIEW:** The `outlier` condition type is in limited release and only enabled for preview on a per-account basis.

[Outlier NRQL alert conditions](https://docs.newrelic.com/docs/alerts/create-alert/set-thresholds/outlier-detection/) are dynamic in nature and adjust to the behavior of your data. The example below demonstrates an outlier NRQL alert condition for detecting anomalies using the DBSCAN clustering algorithm.

```hcl
resource "newrelic_alert_policy" "outlier_policy" {
  name = "outlier-demo"
}

resource "newrelic_nrql_alert_condition" "outlier_condition" {
  account_id                   = 12345678
  policy_id                    = newrelic_alert_policy.outlier_policy.id
  type                         = "outlier"
  name                         = "Outlier duration anomaly"
  description                  = "Detect hosts with anomalous average duration"
  enabled                      = true
  violation_time_limit_seconds = 3600
  aggregation_window           = 60
  aggregation_method           = "event_flow"

  nrql {
    query = "SELECT average(duration) FROM Transaction FACET host"
  }
  
  outlier_configuration {
    dbscan {
      epsilon                = 0.15
      minimum_points         = 5
      evaluation_group_facet = "host"
    }
  }
  
  critical {
    operator              = "above"
    threshold             = 0
    threshold_duration    = 300
    threshold_occurrences = "all"
  }
}
```

<br>

## Import

NRQL alert conditions can be imported using a composite ID of `<policy_id>:<condition_id>:<conditionType>`, e.g.

```
// For `baseline` conditions
$ terraform import newrelic_nrql_alert_condition.foo 538291:6789035:baseline

// For `static` conditions
$ terraform import newrelic_nrql_alert_condition.foo 538291:6789035:static
```

~> **NOTE:** The value of `conditionType` in the import composite ID must be a valid condition type - `static` or `baseline`. Also note that deprecated arguments will *not* be set when importing.

Users can find the actual values for `policy_id` and `condition_id` from the New Relic One UI under respective policy and condition.

~> **NOTE:** Importing a condition created from a template doesn't set its `template` block, or its `threshold_generation` and `user_defined_threshold` blocks. A configuration with a `template` then replaces the imported condition.


## Tags

Manage NRQL alert condition tags with `newrelic_entity_tags`. For up-to-date documentation about the tagging resource, please check [newrelic_entity_tags](entity_tags.html#example-usage)

```hcl
resource "newrelic_alert_policy" "foo" {
  name = "foo"
}

resource "newrelic_nrql_alert_condition" "foo" {
  account_id                     = 12345678
  policy_id                      = newrelic_alert_policy.foo.id
  type                           = "static"
  name                           = "foo"
  description                    = "Alert when transactions are taking too long"
  runbook_url                    = "https://www.example.com"
  enabled                        = true
  violation_time_limit_seconds   = 3600
  fill_option                    = "static"
  fill_value                     = 1.0
  aggregation_window             = 60
  aggregation_method             = "event_flow"
  aggregation_delay              = 120
  expiration_duration            = 120
  open_violation_on_expiration   = true
  close_violations_on_expiration = true
  slide_by                       = 30

  nrql {
    query = "SELECT average(duration) FROM Transaction where appName = 'Your App'"
  }

  critical {
    operator              = "above"
    threshold             = 5.5
    threshold_duration    = 300
    threshold_occurrences = "ALL"
  }

  warning {
    operator              = "above"
    threshold             = 3.5
    threshold_duration    = 600
    threshold_occurrences = "ALL"
  }
}

resource "newrelic_entity_tags" "my_condition_entity_tags" {
  guid = newrelic_nrql_alert_condition.foo.entity_guid

  tag {
    key = "my-key"
    values = ["my-value", "my-other-value"]
  }

  tag {
    key = "my-key-2"
    values = ["my-value-2"]
  }
}
```


## Upgrade from 1.x to 2.x

There have been several deprecations in the `newrelic_nrql_alert_condition`
resource. Users will need to make some updates in order to have a smooth
upgrade.

An example resource from 1.x might look like the following.

```hcl
resource "newrelic_nrql_alert_condition" "z" {
  policy_id = newrelic_alert_policy.z.id

  name                 = "zleslie-test"
  type                 = "static"
  runbook_url          = "https://localhost"
  enabled              = true
  violation_time_limit = "TWENTY_FOUR_HOURS"

  critical {
    operator              = "above"
    threshold_duration    = 120
    threshold             = 3
    threshold_occurrences = "AT_LEAST_ONCE"
  }

  nrql {
    query = "SELECT count(*) FROM TransactionError WHERE appName like '%Dummy App%' FACET appName"
  }
}
```

After making the appropriate adjustments mentioned in the deprecation warnings,
the resource now looks like the following.

```hcl
resource "newrelic_nrql_alert_condition" "z" {
  policy_id = newrelic_alert_policy.z.id

  name                         = "zleslie-test"
  type                         = "static"
  runbook_url                  = "https://localhost"
  enabled                      = true
  violation_time_limit_seconds = 86400

  term {
    priority      = "critical"
    operator      = "above"
    threshold     = 3
    duration      = 5
    time_function = "any"
  }

  nrql {
    query = "SELECT count(*) FROM TransactionError WHERE appName like '%Dummy App%' FACET appName"
  }
}
```
