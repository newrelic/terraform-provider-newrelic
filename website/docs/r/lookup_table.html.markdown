---
layout: "newrelic"
page_title: "New Relic: newrelic_lookup_table"
sidebar_current: "docs-newrelic-resource-lookup-table"
description: |-
  Use this resource to create and manage a New Relic lookup table.
---

# Resource: newrelic\_lookup\_table

Use this resource to create and manage a [lookup table](https://docs.newrelic.com/docs/logs/ui-data/lookup-tables-ui/): a CSV table that NRQL queries read with [`lookup()`](https://docs.newrelic.com/docs/nrql/using-nrql/lookups/) to enrich other data.

## Example Usage

### Inline CSV

```hcl
resource "newrelic_lookup_table" "regions" {
  name        = "region_tiers"
  description = "Support tier of each region"

  csv = <<-EOT
    region,tier
    us-east,gold
    us-west,silver
    eu-central,bronze
  EOT
}
```

### CSV from a file

```hcl
resource "newrelic_lookup_table" "stores" {
  name = "store_names"
  csv  = file("${path.module}/stores.csv")
}
```

Query the table by its name:

```sql
FROM Transaction SELECT count(*) JOIN (FROM lookup(store_names) SELECT store_id AS storeId, name AS storeName LIMIT MAX) ON storeId FACET storeName
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The name of the table, as used in `lookup(name)`. It starts with a letter, contains only letters, digits, `_` and `:`, and has at most 255 characters. Names are case sensitive. **Changing this value forces recreation of the resource.**

* `csv` - (Required) The content of the table: a header row of column names followed by data rows, in [RFC 4180](https://www.rfc-editor.org/rfc/rfc4180) CSV. The provider checks it while planning:

  * at least 2 columns and 1 data row, and no more than 20,000 data rows;
  * every row has as many values as the header, so a blank line is an error;
  * no column name is blank or longer than 255 characters, and no value is longer than 255 bytes;
  * the table is at most 4,000,000 bytes;
  * no NUL characters, and the first column name does not start with a byte-order mark (U+FEFF).

  A file saved by a spreadsheet works as it is: a leading byte-order mark, CRLF line endings, quoting and a missing final line break are accepted. Spaces and tabs after the closing quote of a quoted value are ignored.

* `description` - (Optional) A description of the table, at most 255 characters. A character outside the Basic Multilingual Plane, such as an emoji, counts as two, in the description and in a column name. An empty string is kept as an empty string, and leaving the argument out leaves the table without a description.

* `account_id` - (Optional) The ID of the account that owns the table. Defaults to the account of the provider configuration. **Changing this value forces recreation of the resource.**

## Attributes Reference

In addition to all arguments above, the following attributes are exported:

* `id` - The ID of the table, in the form `account_id:name`.

* `guid` - The GUID of the table. It changes every time the table is updated.

* `row_count` - The number of data rows in the table.

* `updated_at` - When the table was last updated, as an RFC 3339 timestamp.

## Drift

Terraform compares the table held by New Relic with `csv` by content, not by text. These differences do not produce a plan:

* line endings, a byte-order mark and a missing final line break;
* quotes that do not change any value, such as quotes around every value.

A change to a column name, a value, a row, or the order of columns or rows is reported on the next plan and reverted by the next apply, as is a different `description`. A table deleted outside Terraform is created again.

Rewriting the file in another style is itself a change to `csv`, so the plan shows an in-place update that uploads the same table; its `guid` changes.

## Notes

* The service reserves some words, such as `timestamp` and `eventType`, and rejects them as column names; the error names the word.

* Values are stored as the type they look like: a number, `true` or `false`, or text. A value such as `007` stays text. The value reads back exactly as written.

* A new or updated table can take a short time to appear in NRQL queries.

* An account holds at most 250 lookup tables, and only users with the core or full platform user type can create or edit them. The API key of the provider must be a user API key.

* The lookup tables service has endpoints for the `US`, `EU` and `JP` regions, and one for `Staging`, which is for New Relic internal use. It has none for `GOV` or `FEDRAMP`, where this resource fails when it is used. To use another endpoint, set the `NEW_RELIC_NRQL_LOOKUP_BASE_URL` environment variable to the base URL of the service, including its `/v1` path. Only this resource depends on that endpoint.

* A table can only be queried from the account that owns it.

## Import

A lookup table can be imported using its `account_id` and `name`:

```bash
$ terraform import newrelic_lookup_table.regions 1234567:region_tiers
```

A table in the account of the provider configuration can also be imported by its name alone:

```bash
$ terraform import newrelic_lookup_table.regions region_tiers
```

`csv` is set to the table's content as the service writes it. If your file is formatted differently, the first plan after the import shows an update of `csv` that uploads the same table.
