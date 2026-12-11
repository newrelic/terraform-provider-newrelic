---
layout: "newrelic"
page_title: "New Relic: newrelic_workload"
sidebar_current: "docs-newrelic-resource-workload"
description: |-
  Create and manage New Relic One workloads. Supports standard workloads (entity GUIDs and search queries) and intelligent workloads powered by Transaction 360 auto-discovery via dynamic flows.
---

# Resource: newrelic\_workload

Use this resource to create, update, and delete a New Relic One workload.

Workloads let you group related entities — services, hosts, databases, browser apps, and more — into a single operational view to monitor health and triage incidents across a business domain.

This resource supports two workload modes:

- **Standard workload** — define membership using entity GUIDs (`entity_guids`) and/or dynamic search queries (`entity_search_query`). Membership updates automatically as query results change. Cannot be used together with `dynamic_flows`.
- **Intelligent workload** — use `dynamic_flows` to anchor the workload to a transaction entry point. If it is set alongside `entity_guids` or `entity_search_query`, `dynamic_flows` takes precedence and an intelligent workload is created. New Relic auto-discovers and refreshes related entities every five minutes using Transaction 360 distributed tracing data. Supports `status_config_alert_policy` in addition to the standard `status_config_automatic` and `status_config_static` options.

A New Relic User API key is required to provision this resource. Set the `api_key`
attribute in the `provider` block or the `NEW_RELIC_API_KEY` environment
variable with your User API key.

## Example Usage

**Standard Workload**

Include entities with a certain string on the name.
```hcl
resource "newrelic_workload" "foo" {
  name       = "Example workload"
  account_id = 12345678

  entity_guids = ["MjUyMDUyOHxBUE18QVBQTElDQVRJT058MjE1MDM3Nzk1"]

  entity_search_query {
    query = "name like '%Example application%'"
  }

  scope_account_ids = [12345678]
}
```

Include entities with a set of tags.
```hcl
resource "newrelic_workload" "foo" {
  name       = "Example workload with tags"
  account_id = 12345678

  entity_guids = ["MjUyMDUyOHxBUE18QVBQTElDQVRJT058MjE1MDM3Nzk1"]

  entity_search_query {
    query = "tags.accountId = '12345678' AND tags.environment='production' AND tags.language='java'"
  }

  scope_account_ids = [12345678]
}
```

Include automatic status

-> The global status of your workload is a quick indicator of the workload health. You can configure it to be calculated automatically, and you can also set an alert and get a notification whenever the workload stops being operational. Alternatively, you can communicate a certain status of the workload by setting up a static value and a description. [See our docs](https://docs.newrelic.com/docs/workloads/use-workloads/workloads/workload-status)

```hcl
resource "newrelic_workload" "foo" {
  name       = "Example workload"
  account_id = 12345678

  entity_guids = ["MjUyMDUyOHxBUE18QVBQTElDQVRJT058MjE1MDM3Nzk1"]

  entity_search_query {
    query = "name like '%Example application%'"
  }

  scope_account_ids = [12345678]

  description = "Description"

  status_config_automatic {
    enabled = true
    remaining_entities_rule {
      remaining_entities_rule_rollup {
        strategy        = "BEST_STATUS_WINS"
        threshold_type  = "FIXED"
        threshold_value = 100
        group_by        = "ENTITY_TYPE"
      }
    }
    rule {
      entity_guids = ["MjUyMDUyOHxBUE18QVBQTElDQVRJT058MjE1MDM3Nzk1"]
      nrql_query {
        query = "name like '%Example application2%'"
      }
      rollup {
        strategy        = "BEST_STATUS_WINS"
        threshold_type  = "FIXED"
        threshold_value = 100
      }
    }
  }
}
```

Include static status

-> You can use this during maintenance tasks or any other time you want to provide a fixed status for your workload. This overrides all automatic rules. [See our docs](https://docs.newrelic.com/docs/workloads/use-workloads/workloads/workload-status#configure-static)

```hcl
resource "newrelic_workload" "foo" {
  name       = "Example workload"
  account_id = 12345678

  entity_guids = ["MjUyMDUyOHxBUE18QVBQTElDQVRJT058MjE1MDM3Nzk1"]

  entity_search_query {
    query = "name like '%Example application%'"
  }

  scope_account_ids = [12345678]

  description = "Description"

  status_config_static {
    description = "test"
    enabled     = true
    status      = "OPERATIONAL"
    summary     = "summary of the status"
  }
}
```

Include resources

-> Each `resources` entry requires a valid `link`, and an optional `type` that decides whether it is shown as a link or a contact. See [Nested resources blocks](#nested-resources-blocks) below for the supported types and what a valid `link` looks like.

```hcl
resource "newrelic_workload" "foo" {
  name       = "Example workload"
  account_id = 12345678

  entity_guids = ["MjUyMDUyOHxBUE18QVBQTElDQVRJT058MjE1MDM3Nzk1"]

  scope_account_ids = [12345678]

  # Shown under "Links"
  resources {
    type = "CONFLUENCE"
    text = "Incident runbook"
    link = "https://example.atlassian.net/wiki/spaces/OPS/pages/123"
  }

  # Shown under "Contacts"
  resources {
    type = "EMAIL"
    text = "Contact the owning team"
    link = "team@example.com"
  }
}
```

**Intelligent Workload**

-> An intelligent workload uses `dynamic_flows` to anchor the workload to a transaction entry point. New Relic automatically discovers and refreshes the related entities using Transaction 360 distributed tracing data — no manual entity selection required. If it is set alongside `entity_guids` or `entity_search_query`, `dynamic_flows` takes precedence and an intelligent workload is created. The `status_config_alert_policy` block derives workload health from the alert state of its entities and requires `dynamic_flows` to be set; `status_config_automatic` and `status_config_static` remain available. [See our docs](https://docs.newrelic.com/docs/new-relic-solutions/new-relic-one/workloads/create-intelligent-workload/)

```hcl
resource "newrelic_workload" "intelligent" {
  name       = "Example intelligent workload"
  account_id = 12345678

  # Intelligent workloads use dynamic_flows to define the transaction entry point.
  # New Relic auto-discovers all related entities via distributed tracing (Transaction 360).
  # If it is set alongside entity_guids or entity_search_query, dynamic_flows takes precedence.
  dynamic_flows {
    entity_guid      = "MjUyMDUyOHxBUE18QVBQTElDQVRJT058MjE1MDM3Nzk1"
    transaction_name = "WebTransaction/Action/index"
  }

  scope_account_ids = [12345678]
}
```

**Intelligent Workload with Alert Condition**

-> **BETA PREVIEW:** `target_entity` in [`newrelic_nrql_alert_condition`](https://registry.terraform.io/providers/newrelic/newrelic/latest/docs/resources/nrql_alert_condition#description-1) is in limited release and only enabled for preview on a per-account basis. Once an intelligent workload is created with `status_config_alert_policy` enabled, alert conditions can be attached by referencing the workload's `guid` (available post-apply as `newrelic_workload.<resource_label>.guid`) as `target_entity`. The workload health is then derived from the alert states of those conditions.

```hcl
resource "newrelic_workload" "intelligent" {
  name       = "Example intelligent workload"
  account_id = 12345678

  # Intelligent workloads use dynamic_flows to define the transaction entry point.
  # New Relic auto-discovers all related entities via distributed tracing (Transaction 360).
  # If it is set alongside entity_guids or entity_search_query, dynamic_flows takes precedence.
  dynamic_flows {
    entity_guid      = "MjUyMDUyOHxBUE18QVBQTElDQVRJT058MjE1MDM3Nzk1"
    transaction_name = "WebTransaction/Action/index"
  }

  scope_account_ids = [12345678]

  status_config_alert_policy {
    enabled = true
  }
}

resource "newrelic_alert_policy" "foo" {
  name = "foo"
}

resource "newrelic_nrql_alert_condition" "foo" {
  account_id                   = 12345678
  policy_id                    = newrelic_alert_policy.foo.id
  type                         = "static"
  name                         = "foo"
  enabled                      = true
  violation_time_limit_seconds = 3600
  target_entity                = newrelic_workload.intelligent.guid

  nrql {
    query = "SELECT count(*) FROM Transaction WHERE appName = 'Your App'"
  }

  critical {
    operator              = "above"
    threshold             = 5.5
    threshold_duration    = 300
    threshold_occurrences = "ALL"
  }
}
```

## Argument Reference

The following arguments are supported:

  * `name` - (Required) The workload's name.
  * `account_id` - (Required) The New Relic account ID where you want to create the workload.
  * `entity_guids` - (Optional) A list of entity GUIDs manually assigned to this workload. At least one of `entity_guids`, `entity_search_query`, or `dynamic_flows` must be specified.
  * `entity_search_query` - (Optional) A list of search queries that define a dynamic workload. At least one of `entity_guids`, `entity_search_query`, or `dynamic_flows` must be specified. See [Nested entity_search_query blocks](#nested-entity_search_query-blocks) below for details.
  * `dynamic_flows` - (Optional) A list of dynamic flow entries that define an **intelligent workload**. If it is set alongside `entity_guids` or `entity_search_query`, `dynamic_flows` takes precedence and an intelligent workload is created. At least one of `entity_guids`, `entity_search_query`, or `dynamic_flows` must be specified. See [Nested dynamic_flows blocks](#nested-dynamic_flows-blocks) below for details.
  * `scope_account_ids` - (Optional) A list of account IDs that will be used to get entities from.
  * `description` - (Optional) Relevant information about the workload.
  * `status_config_automatic` - (Optional) An input object used to represent an automatic status configuration. See [Nested status_config_automatic blocks](#nested-status_config_automatic-blocks) below for details.
  * `status_config_static` - (Optional) A list of static status configurations. You can only configure one static status for a workload. See [Nested status_config_static blocks](#nested-status_config_static-blocks) below for details.
  * `status_config_alert_policy` - (Optional) An alert policy status configuration for intelligent workloads. Requires `dynamic_flows` to be set. See [Nested status_config_alert_policy blocks](#nested-status_config_alert_policy-blocks) below for details.
  * `resources` - (Optional) A set of links (for example runbooks and repositories) and contacts (for example an email address or a Slack channel) associated with the workload. See [Nested resources blocks](#nested-resources-blocks) below for details.

### Nested `resources` blocks

All nested `resources` blocks support the following arguments:

  * `link` - (Required) The link the resource points to. Must be an absolute URL with a scheme or a valid email address. See [Valid links](#valid-links) below.
  * `text` - (Optional) A display name for the resource.
  * `type` - (Optional) The type of the resource. It decides whether the resource is shown as a link or a contact on the workload. See [Supported types](#supported-types) below. If omitted, the resource is shown as a link.

#### Supported types

Types are case-sensitive. Use one of the values below: any other value is accepted by the API but is shown as a generic link in the New Relic UI.

**Contact types** (shown under *Contacts*)

| Type | Description |
|------|-------------|
| `CONTACT` | Accepts a URL or an email address |
| `EMAIL` | Email address |
| `SLACK` | Slack |
| `MICROSOFT_TEAMS` | Microsoft Teams |
| `GOOGLE_CHAT` | Google Chat |
| `PAGER_DUTY` | PagerDuty |
| `ZENDESK` | Zendesk |
| `ROCKET_CHAT` | Rocket.Chat |
| `SKYPE` | Skype |
| `FACEBOOK_WORKPLACE` | Facebook Workplace |
| `HIPCHAT` | Atlassian HipChat |

**Link types** (shown under *Links*)

| Type | Description |
|------|-------------|
| `LINK` | Any link. |
| `JIRA` | Atlassian Jira |
| `CONFLUENCE` | Atlassian Confluence |
| `GITHUB` | GitHub |
| `GITLAB` | GitLab |
| `AWS` | Amazon Web Services |
| `GCP` | Google Cloud Platform |
| `AZURE` | Microsoft Azure |
| `GOOGLE_DRIVE` | Google Drive |
| `SHAREPOINT` | Microsoft SharePoint |
| `SERVICE_NOW` | ServiceNow |
| `OpsGenie` | OpsGenie |
| `VICTOR_OPS` | VictorOps |
| `BASECAMP` | Basecamp |
| `BLAMELESS` | Blameless |


-> Every type other than `EMAIL` and `CONTACT` expects a URL as its `link`. To show an email address under *Contacts*, set `type = "EMAIL"`; without it, the email is listed under *Links*.

#### Valid links

The `link` value is validated at plan time for every type, so an unsupported value fails before anything is created or updated. A value that is only known at apply time, such as one built from another resource's attribute, is not checked.

  * **Valid URLs** start with a scheme, for example `https://example.com/runbook` or `http://example.com:8080/path?a=b`.
  * **Valid email addresses** are plain addresses, for example `team@example.com`.

### Nested `dynamic_flows` blocks

All nested `dynamic_flows` blocks support the following arguments:

  * `entity_guid` - (Required) The unique entity identifier of the dynamic flow entry.
  * `transaction_name` - (Required) The transaction name associated with the dynamic flow entry.

### Nested `entity_search_query` blocks

All nested `entity_search_query` blocks support the following common arguments:

  * `query` - (Required) A valid entity search query; empty, and null values are considered invalid.

### Nested `status_config_automatic` blocks

  * `enabled` - (Required) Whether the automatic status configuration is enabled or not.
  * `remaining_entities_rule` - (Optional) An additional meta-rule that can consider all entities that haven't been evaluated by any other rule. See [Nested remaining_entities_rule blocks](#nested-remaining_entities_rule-blocks) below for details.
  * `rule` - (Optional) The input object used to represent a rollup strategy. See [Nested rule blocks](#nested-rule-blocks) below for details.

### Nested `status_config_static` blocks

  * `description` - (Optional) A description that provides additional details about the status of the workload.
  * `enabled` - (Required) Whether the static status configuration is enabled or not.
  * `status` - (Required) The status of the workload.
  * `summary` - (Optional) A short description of the status of the workload.


### Nested `status_config_alert_policy` blocks

  * `enabled` - (Required) Whether the alert policy status configuration is enabled or not.

### Nested `remaining_entities_rule` blocks

  * `remaining_entities_rule_rollup` - (Required) The input object used to represent a rollup strategy. See [Nested remaining_entities_rule_rollup blocks](#nested-remaining_entities_rule_rollup-blocks) below for details.

### Nested `rule` blocks

All nested `rule` blocks support the following common arguments:

  * `entity_guids` - (Optional) A list of entity GUIDs composing the rule. At least one of `entity_guids` or `nrql_query` must be defined.
  * `nrql_query` - (Optional) A list of entity search queries used to retrieve the entities that compose the rule. See [Nested nrql_query blocks](#nested-nrql_query-blocks) below for details. At least one of `entity_guids` or `nrql_query` must be defined.
  * `rollup` - (Required) The input object used to represent a rollup strategy. See [Nested rollup blocks](#nested-rollup-blocks) below for details.

### Nested `remaining_entities_rule_rollup` blocks

  * `group_by` - (Required) The grouping to be applied to the remaining entities.
  * `strategy` - (Required) The rollup strategy that is applied to a group of entities.
  * `threshold_type` - (Optional) Type of threshold defined for the rule. This is an optional field that only applies when strategy is WORST_STATUS_WINS. Use a threshold to roll up the worst status only after a certain amount of entities are not operational.
  * `threshold_value` - (Optional) Threshold value defined for the rule. This optional field is used in combination with thresholdType. If the threshold type is null, the threshold value will be ignored.

### Nested `nrql_query` blocks

All nested `nrql_query` blocks support the following common arguments:

  * `query` - The entity search query that is used to perform the search of a group of entities.

### Nested `rollup` blocks

  * `strategy` - (Required) The rollup strategy that is applied to a group of entities.
  * `threshold_type` - (Optional) Type of threshold defined for the rule. This is an optional field that only applies when strategy is WORST_STATUS_WINS. Use a threshold to roll up the worst status only after a certain amount of entities are not operational.
  * `threshold_value` - (Optional) Threshold value defined for the rule. This optional field is used in combination with thresholdType. If the threshold type is null, the threshold value will be ignored.

## Attributes Reference

The following attributes are exported:

  * `guid` - The unique entity identifier of the workload in New Relic.
  * `workload_id` - The unique entity identifier of the workload.
  * `permalink` - The URL of the workload.
  * `composite_entity_search_query` - The composite query used to compose a dynamic workload.
## Import

New Relic workloads can be imported using a concatenated string of the format
 `<account_id>:<workload_id>:<guid>`, e.g.

```bash
$ terraform import newrelic_workload.foo 12345678:1456:MjUyMDUyOHxBUE18QVBRTElDQVRJT058MjE1MDM3Nzk1
```