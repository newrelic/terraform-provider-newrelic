---
layout: "newrelic"
page_title: "New Relic: newrelic_nrql_alert_condition_template (BETA PREVIEW)"
sidebar_current: "docs-newrelic-datasource-nrql-alert-condition-template"
description: |-
  Looks up a Smart Alerts condition template in New Relic. This feature is in Beta Preview.
---

# Data Source: newrelic\_nrql\_alert\_condition\_template (BETA PREVIEW)

~> **BETA PREVIEW:** Condition templates are in limited release and only enabled for preview on a per-account basis.

Use this data source to look up a [Smart Alerts](https://docs.newrelic.com/docs/alerts/smart-alerts/) condition template, for creating a [`newrelic_nrql_alert_condition`](/providers/newrelic/newrelic/latest/docs/resources/nrql_alert_condition#conditions-from-a-template) from it.

Each template belongs to a standard: a property recommended to be monitored for a type of entity, such as the response time of an APM application. The data source finds the standard by its key and entity domain and type, then the template by its key. Keys are the same in every account and region, so a configuration that uses them works anywhere.

## Example Usage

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
  policy_id = newrelic_alert_policy.foo.id

  template {
    id      = data.newrelic_nrql_alert_condition_template.response_time.id
    version = data.newrelic_nrql_alert_condition_template.response_time.version
  }
}
```

## Argument Reference

The following arguments are supported:

* `standard_key` - (Required) The key of the template's standard, unique within the entity type, e.g. `response_time`.
* `entity_domain` - (Required) The domain of the entities the standard applies to, in uppercase, e.g. `APM` or `INFRA`.
* `entity_type` - (Required) The type of the entities the standard applies to, in uppercase, e.g. `APPLICATION` or `HOST`.
* `key` - (Required) The template's key, unique within the standard, e.g. `new_relic`.
* `account_id` - (Optional) The New Relic account ID to operate on. This allows you to override the `account_id` attribute set on the provider. Defaults to the environment variable `NEW_RELIC_ACCOUNT_ID`.

## Attributes Reference

In addition to all arguments above, the following attributes are exported:

* `id` - The template's ID.
* `version` - The template's latest version.
* `name` - The name a condition created from the template has, unless its configuration sets one.

-> **NOTE:** `version` is the latest version each time Terraform reads the data source. A condition whose `template.version` refers to it is replaced when New Relic publishes a new version of the template. To control when that happens, set `template.version` to a fixed number instead.
