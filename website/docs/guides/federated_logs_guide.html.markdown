---
layout: "newrelic"
page_title: "Getting Started with New Relic Federated Logs"
sidebar_current: "docs-newrelic-provider-federated-logs-guide"
description: |-
  Use this guide to set up New Relic Federated Logs end-to-end through Terraform.
---

## Getting Started with New Relic Federated Logs

With [New Relic Federated Logs](https://docs.newrelic.com/docs/logs/federated-logs/introduction-federated-logs/) your log data stays securely in your own AWS environment. You can still query it directly from the New Relic platform alongside the rest of your telemetry. This guide describes how to use Terraform to fully automate the provisioning of the Federated Logs setup, including both the AWS data plane and the New Relic control-plane entities.

Use the links below to go to the relevant sections:

- [Architecture overview](#architecture-overview)
- [Resources covered](#resources-covered)
- [Prerequisites](#prerequisites)
- [Onboarding with the `terraform-aws-federated-logs` modules](#onboarding)
  - [Stage 1: Data Processing (per fleet)](#stage-1-data-processing)
  - [Stage 2: Federated Logs Setup (per setup)](#stage-2-federated-logs-setup)
- [Activate the data path](#activate)
- [Test the setup](#test)
- [Add partitions to an existing setup](#adding-partitions)
- [Query federated logs](#query-federated-logs)
- [Delete a setup](#delete-setup)
- [Delete a partition](#delete-partition)

**NOTE:** A few steps in the onboarding flow require the New Relic UI (for example, defining routing conditions and rolling out the gateway configuration). Wherever a UI step is required, this guide points to the matching section of the [Federated Logs docs](https://docs.newrelic.com/docs/logs/federated-logs/introduction-federated-logs/) instead of repeating the wizard walkthrough here.

### Architecture overview

Federated Logs has two distinct provisioning stages:

1. **Data processing** — Applied **once per Pipeline Control Gateway (PCG) fleet**. This stage creates:
   - Fleet-level cross-account IAM base role
   - ABAC inline policy that lets it assume per-setup writer roles
   - SQS queue and AWS Managed Flink job to update Iceberg metadata
   - The [`newrelic_aws_connection`](https://registry.terraform.io/providers/newrelic/newrelic/latest/docs/resources/aws_connection) entity to store the base role ARN against the fleet

2. **Federated logs setup** — applied **once per log setup**. This stage creates:
   - S3 bucket
   - Glue catalog database
   - The `pcg-writer` IAM role (trusted by the fleet base role via ABAC tag matching)
   - The New Relic reader IAM role for cross-account query access
   - Iceberg tables
   - The [`newrelic_federated_logs_setup`](https://registry.terraform.io/providers/newrelic/newrelic/latest/docs/resources/federated_logs_setup) entity, and custom [`newrelic_federated_logs_partition`](https://registry.terraform.io/providers/newrelic/newrelic/latest/docs/resources/federated_logs_partition) entities you declare.

The `fleet_entity_guid` produced by your PCG installation is the key that links the two stages together. A single fleet can host multiple setups; you only need to run the first stage once per fleet.

### Resources covered

| Resource | What it does |
|---|---|
| [`newrelic_aws_connection`](https://registry.terraform.io/providers/newrelic/newrelic/latest/docs/resources/aws_connection) | Wraps an AWS IAM role ARN so New Relic can authenticate into your AWS account. Federated Logs uses two of these — one for the fleet base role (data ingest path) and one for the per-setup reader role (query path). |
| [`newrelic_federated_logs_setup`](https://registry.terraform.io/providers/newrelic/newrelic/latest/docs/resources/federated_logs_setup) | Creates the setup entity in New Relic. Ties together the storage bucket, Glue database, ingest and query connections, the default partition, and the forwarder (Pipeline Control Gateway fleet) routing rule. |
| [`newrelic_federated_logs_partition`](https://registry.terraform.io/providers/newrelic/newrelic/latest/docs/resources/federated_logs_partition) | Creates an additional partition under an existing setup. Each partition maps to its own Iceberg table and has its own retention policy and OTTL routing expression. |

### Prerequisites

Before you onboard Federated Logs through Terraform, confirm the following:

* A **Pipeline Control Gateway fleet** is already deployed in your Kubernetes environment, with its DNS endpoint reachable from your log sources, and you have its **`fleet_entity_guid`**. If you don't yet have a fleet, refer [Getting Started with New Relic Fleet Control](https://registry.terraform.io/providers/newrelic/newrelic/latest/docs/guides/fleet_getting_started) and the [Pipeline Control Gateway documentation](https://docs.newrelic.com/docs/new-relic-control/pipeline-control/overview/).
* Your **log sources are pointed at the gateway endpoint** rather than sending logs directly to New Relic. The per-source configuration (APM agents, infrastructure agent, Fluent Bit, Fluentd) is covered in [Configure your log source](https://docs.newrelic.com/docs/logs/federated-logs/set-up-and-configure-federated-logs/) in the product docs.
* Federated Logs currently supports **AWS only**. The Query engine is deployed in **`us-west-2`** and **`ap-south-1`**. Provision your AWS resources in one of these supported regions.
* You have an **AWS account** with permissions to create S3 buckets, SQS queues, Glue catalogs, AWS Managed Flink applications, and IAM roles.
* You have **Terraform** and the required **providers** configured. For minimum supported versions, refer to the [`providers.tf`](https://github.com/newrelic/terraform-aws-federated-logs/blob/master/providers.tf) in the module repository.
* Export your New Relic credentials as environment variables before running Terraform. They are read directly from the environment:

  ```sh
  export NEW_RELIC_API_KEY="NRAK-..."          # required by both stages (NerdGraph)
  export NEW_RELIC_LICENSE_KEY="..."           # required by Stage 1 only (Flink → New Relic metrics)
  ```

**NOTE:** These guides assume you've already configured the New Relic and AWS providers with the correct credentials. If you haven't done so, refer the [New Relic provider getting started guide](https://registry.terraform.io/providers/newrelic/newrelic/latest/docs/guides/getting_started) and the [AWS provider authentication docs](https://registry.terraform.io/providers/hashicorp/aws/latest/docs#authentication-and-configuration).

<a id="onboarding"></a>
### Onboarding with the `terraform-aws-federated-logs` modules

The [`terraform-aws-federated-logs`](https://github.com/newrelic/terraform-aws-federated-logs) repository ships two modules, one for each stage, that provision the AWS infrastructure and create the matching New Relic control-plane entities (`newrelic_aws_connection`, `newrelic_federated_logs_setup`, and the default `newrelic_federated_logs_partition`). These modules capture all of the cross-resource wiring (ABAC tags, IAM trust policies, SQS notifications, Glue table parameters, optimizer settings) in one place.

**IMPORTANT:** Run Stage 1 (`data_processing`) before Stage 2 (`federated_logs_setup`). The `fleet_entity_guid` produced by your PCG installation is the input for Stage 2.

<a id="stage-1-data-processing"></a>
#### Stage 1: Data Processing (per fleet)

The `data_processing` module is deployed **once per PCG fleet**. It creates:

* A fleet-level IAM base role authenticated via either **IRSA** or **EKS Pod Identity**.
* An ABAC inline policy that lets the base role assume any per-setup `pcg-writer` role tagged with the matching `fleet_entity_guid` value.
* SQS queue, AWS Managed Flink job (the `flink-iceberg-commit-worker`), and supporting CloudWatch resources.
* A `newrelic_aws_connection` entity in New Relic storing the base role ARN, plus a `HAS_FED_LOGS_BASE_ROLE` relationship from the fleet entity to that connection.

```hcl
module "data_processing" {
  source = "git::https://github.com/newrelic/terraform-aws-federated-logs.git//modules/data_processing?ref=v0.20.0"

  data_processing_module_name = "my-app-logs"
  newrelic_org_id             = "YOUR_NR_ORG_ID"
  fleet_entity_guid           = "YOUR_FLEET_ENTITY_GUID"
  fleet_name                  = "YOUR_FLEET_NAME"
  newrelic_region             = "US"           # "US" (default)
  enable_metrics              = true           # set to false to stop sending pipeline metrics to New Relic
  allowed_source_account_ids  = []             # cross-account only: list the account ID(s) where the federated_logs setup is deployed

  clusters = {
    "prod-cluster" = {
      k8s_namespace            = "newrelic"
      auth_mode                = "irsa"        # "irsa" or "pod_identity"
      k8s_service_account_name = "pipeline-control-gateway"
      oidc_provider_arn        = "arn:aws:iam::123456789012:oidc-provider/oidc.eks.us-west-2.amazonaws.com/id/EXAMPLE"
      # cluster_name           = "my-cluster" # required if auth_mode = "pod_identity"
    }
  }
}
```

Key variables:

* `data_processing_module_name` — Name used in resource naming (3–26 lowercase alphanumeric characters, don't begin or end the name with a hyphen).
* `newrelic_org_id` — Your New Relic organization ID.
* `fleet_entity_guid` — The NGEP entity GUID of the PCG fleet that will forward logs to this storage stack.
* `fleet_name` — Display name of the PCG fleet.
* `newrelic_region` (Optional) — New Relic region context. One of `US` (default).
* `enable_metrics` (Optional) — When `true`, sends Iceberg commit metrics to New Relic. Set to `false` to disable. Default is `true`.
* `allowed_source_account_ids` (Optional) — For cross-account deployments, list the AWS account ID(s) where the `federated_logs` setup module is deployed. Leave empty (`[]`) for single-account setups.
* `clusters` — Map of EKS cluster configs used to build the base role trust policy. Every entry must share the same `auth_mode` (`irsa` or `pod_identity`); mixing modes is not allowed.
  * `auth_mode = "irsa"` requires `oidc_provider_arn`.
  * `auth_mode = "pod_identity"` requires `cluster_name`.
* `parallelism`, `parallelism_per_kpu`, `auto_scaling_enabled` (Optional) — Flink runtime tuning. Defaults are sized for typical ingestion volume.

The module exports `base_role_arn` and `base_role_name`. The newly created `newrelic_aws_connection` entity is the fleet ingest connection that Stage 2 references implicitly via `fleet_entity_guid`.

<a id="stage-2-federated-logs-setup"></a>
#### Stage 2: Federated Logs Setup (per setup)

The root `terraform-aws-federated-logs` module is deployed **once per setup**. It creates:

* An S3 bucket and a Glue catalog database for log storage.
* A `pcg-writer` IAM role trusted by the fleet base role via ABAC tag matching.
* A New Relic reader IAM role for cross-account query access.
* Iceberg tables (one default plus any additional `partition_tables` you declare) with configurable optimizer and retention settings.
* A `newrelic_federated_logs_setup` entity and a default `newrelic_federated_logs_partition`, plus a `newrelic_aws_connection` entity wrapping the reader role (used as `query_connection_id` on the setup).

```hcl
module "federated_logs" {
  source = "git::https://github.com/newrelic/terraform-aws-federated-logs.git?ref=v0.20.0"

  setup_name          = "my-app-logs"
  fleet_entity_guid   = "YOUR_FLEET_ENTITY_GUID"
  newrelic_org_id     = "YOUR_NR_ORG_ID"
  newrelic_account_id = 1234567
  newrelic_region     = "US"

  data_retention_enabled   = true
  snapshot_tagging_enabled = true # tags each table's current snapshot daily
  enable_dashboard         = true # set to false to skip the Federated Logs dashboard

  default_table_setting = {
    retention_in_days = 30
    table_parameters = {
      "write.parquet.compression-codec"            = "zstd"
      "write.target-file-size-bytes"               = "33554432" # 32 MB
      "write.metadata.delete-after-commit.enabled" = "true"
      "write.metadata.previous-versions-max"       = "10"
      "history.expire.max-snapshot-age-ms"         = "3600000"  # 1 h
    }
    optimizer_configuration = {
      orphan_file_deletion = {
        orphan_file_retention_period_in_days = 3
        run_rate_in_hours                    = 24
      }
      snapshot_retention = {
        number_of_snapshots_to_retain = 12
        clean_expired_files           = true
        run_rate_in_hours             = 3
      }
      compaction = {
        strategy              = "binpack"
        min_input_files       = 5
        delete_file_threshold = 1
      }
      snapshot_tagging = {
        retain_days = 7
      }
    }
  }

  # Additional partitions. Each entry can override retention, table_parameters,
  # optimizer_configuration, routing_expression, and/or description.
  partition_tables = {
    "Log_application" = {
      retention_in_days = 5
    }
    "Log_security" = {
      retention_in_days = 10
      optimizer_configuration = {
        compaction = {
          strategy              = "binpack"
          min_input_files       = 10
          delete_file_threshold = 2
        }
      }
    }
  }
}
```

Key variables:

* `setup_name` — Name for this setup. Used in AWS resource naming; 3–26 lowercase alphanumeric characters, don't begin or end the name with a hyphen).
* `fleet_entity_guid` — Same GUID you passed to Stage 1. The module uses it to scope the IAM trust on the `pcg-writer` role.
* `newrelic_account_id` / `newrelic_org_id` — The New Relic account and org receiving the federated logs.
* `newrelic_region` (Optional) — `US` (default).
* `data_retention_enabled` (Optional) — When `true`, the module deploys a Glue job that deletes data older than the per-table `retention_in_days`. Default is `true` (`false` in the underlying module — set explicitly when you need pruning).
* `snapshot_tagging_enabled` (Optional) — When `true`, tags each table's current snapshot daily. Default is `true`.
* `enable_dashboard` (Optional) — When `true`, deploys the Federated Logs monitoring dashboard. Set to `false` to skip it. Default is `true`.
* `default_table_setting` (Optional) — Iceberg parameters and optimizer settings for the default partition's table. `table_parameters` apply at table creation only; see the note below.
* `partition_tables` (Optional) — Map of additional partition tables; each entry may override `retention_in_days`, `table_parameters`, `optimizer_configuration`, `routing_expression`, and `description`. Each entry becomes a `newrelic_federated_logs_partition` under the setup.

**NOTE:** `table_parameters` are applied only when a table is first created. After the table exists, changing or removing a key in `table_parameters` (or upgrading to a module release with different defaults) has no effect on that table, and `terraform plan` shows no diff. This prevents Terraform from overwriting the table's schema, which grows at runtime as new log attributes arrive. `optimizer_configuration` behaves differently — changes to it are applied to existing tables on the next `terraform apply`.

To change a property on an existing table, update it through an Iceberg-aware engine such as Apache Spark (`ALTER TABLE ... SET TBLPROPERTIES`) or PyIceberg. Avoid modifying `schema.name-mapping.default`, which the module and the ingest pipeline maintain.
* `e2e_validation_config` (Optional) — When enabled, the module deploys an AWS Lambda that POSTs a synthetic log through your PCG endpoint, polls NRDB for the log, and reports `HEALTHY` / `UNHEALTHY` back to New Relic.

Useful outputs:

* `newrelic_federated_logs_setup_id` — The setup entity GUID. Pass this as `setup_id` when you later add partitions.
* `newrelic_default_partition_id` — The entity GUID of the default partition created alongside the setup.
* `newrelic_query_connection_id` — The entity GUID of the per-setup `newrelic_aws_connection` wrapping the reader role.
* `s3_bucket_name`, `glue_database_name`, `pcg_writer_role_arn`, `nr_reader_role_arn`, `iceberg_tables` — Underlying AWS resources.

<a id="activate"></a>
### Activate the data path

A successful `terraform apply` creates the setup and links it to your fleet, but no logs flow until you define routing conditions and roll the gateway configuration. In the Federated Logs setup wizard, add the OTTL conditions that decide which logs are routed to federated storage, then trigger a fleet deployment so the gateway pods pick up the new config. Refer [Set routing conditions](https://docs.newrelic.com/docs/logs/federated-logs/set-up-and-configure-federated-logs/#routing-condition) and [Deploy configuration](https://docs.newrelic.com/docs/logs/federated-logs/set-up-and-configure-federated-logs/#deploy-configuration).

<a id="test"></a>
### Test the setup

Once the gateway configuration is rolled out, validate the end-to-end data path before treating the setup as done. The recommended path is Terraform-driven: enable the module's `e2e_validation_config`, which provisions an AWS Lambda inside your VPC that POSTs a synthetic log through your PCG endpoint, polls NRDB for the log, and reports `HEALTHY` / `UNHEALTHY` back to New Relic via the `federatedLogsUpdateSetup` mutation.

```hcl
module "federated_logs" {
  # ... your existing config ...

  e2e_validation_config = {
    enabled      = true
    pcg_endpoint = "https://gateway.yourcompany.com"
    test_payload = jsonencode({ message = "federated-logs e2e test", level = "info" })

    vpc_config = {
      subnet_ids         = ["subnet-0a1b2c3d4e5f60718"]
      security_group_ids = ["sg-0a1b2c3d4e5f60710"]
    }
  }
}
```

After `terraform apply`, the module's `e2e_validation_status` output reports `PASS` on a successful round-trip through the gateway to NRDB, and a failure marker otherwise. `e2e_validation_result` carries the full Lambda response — `status`, `exit_code`, `stdout`, `stderr` — for troubleshooting.

If you'd rather validate from the UI, the setup wizard's **Simulate test log received** button performs the same round-trip — refer [Test the setup](https://docs.newrelic.com/docs/logs/federated-logs/set-up-and-configure-federated-logs/#test-setup).

<a id="adding-partitions"></a>
### Add partitions to an existing setup

Add new partitions by extending the `partition_tables` map on your existing `federated_logs` module — no need to declare standalone `newrelic_federated_logs_partition` resources. Each new entry creates the partition's S3 folder, Glue table, table optimizers, and the matching `newrelic_federated_logs_partition` entity together as a single unit.

```hcl
module "federated_logs" {

  # ... your existing config ...
  setup_name = "my-app-logs"

  # ───────────────────────────────────────────────────────────────────────
  #      To add a new partition, simply add a new entry below in the
  #      partition_tables map in the module corresponding to the setup
  # ───────────────────────────────────────────────────────────────────────
  partition_tables = {
    # ... your existing partitions ...

    "Log_partition_name" = {
      retention_in_days = 30
      description       = "<DESCRIPTION>"
    }
  }
}
```

Each entry in `partition_tables` may optionally override `retention_in_days`, `description`, `routing_expression`, `table_parameters`, and `optimizer_configuration`. Apply the change with the usual `terraform plan` / `terraform apply`; the new partition becomes visible in the New Relic UI under **Logs > Data Partitions > Federated Logs**. A new partition's table is created with the `table_parameters` in effect at that time; existing tables keep the values they were created with and are unaffected.

As with the initial setup, a new partition only starts receiving logs once you define its routing condition and roll the gateway configuration out from the wizard. The product docs cover the same steps for partitions in [Set up routing conditions](https://docs.newrelic.com/docs/logs/federated-logs/set-up-and-configure-federated-logs/#routing-condition) and [Update gateway configuration](https://docs.newrelic.com/docs/logs/federated-logs/set-up-and-configure-federated-logs/#deploy-configuration).

<a id="query-federated-logs"></a>
### Query federated logs

After `terraform apply` completes and the gateway deployment has rolled out, your logs are queryable from the New Relic Logs UI (select **Federated logs** in the **Partitions** dropdown) and from NRQL. Query federated partitions by using the partition name directly as the `FROM` source:

```sql
SELECT * FROM Log_federated SINCE 1 hour ago
```

See [Query federated logs](https://docs.newrelic.com/docs/logs/federated-logs/query-federated-logs/) in the product docs for more examples.

The S3 bucket, Glue catalog database, partition folder objects, and Iceberg tables are all declared with `lifecycle { prevent_destroy = true }`, so `terraform destroy` will refuse to remove them and abort the plan. This is intentional: it keeps your historical log data from being accidentally deleted.

<a id="delete-setup"></a>
### Delete a setup

**Always start decommissioning from the New Relic UI, not Terraform.** The UI stops routing first by deploying the updated gateway configuration, and only then provides the Terraform to clean up AWS. Running Terraform first can remove resources while the gateway is still routing logs to them.

1. In New Relic, go to **Logs > Data Partitions > Federated Logs**, open the setup's menu, and select **Decommission**. Refer to [Decommission a setup](https://docs.newrelic.com/docs/logs/federated-logs/manage-setups/#decommission) in the product docs.

2. Complete the deployment step in the UI. The setup shows **Decommissioning** until the gateway configuration is deployed, then **Decommissioned**.

3. Apply the clean-up Terraform provided in the last step of the UI flow. It removes the IAM roles, Glue jobs, table optimizers, and EventBridge rule, and keeps your S3 bucket, Glue database, and Iceberg tables by dropping them from state with `removed` blocks:

   ```hcl
   removed {
     from = module.federated_logs.module.setup
     lifecycle { destroy = false }
   }

   removed {
     from = module.federated_logs.module.partition.aws_s3_object.folder
     lifecycle { destroy = false }
   }

   removed {
     from = module.federated_logs.module.partition.aws_glue_catalog_table.iceberg_table
     lifecycle { destroy = false }
   }
   ```

   **NOTE:** `removed` blocks require **Terraform >= 1.7.0**.

Your stored logs are preserved. To delete them, remove the S3 bucket manually after step 3; Terraform no longer manages it.

<a id="delete-partition"></a>
### Delete a partition

**NOTE:** Partition decommissioning is not yet supported through the New Relic UI. Use the Terraform steps below to remove a partition. The `removed` blocks require **Terraform >= 1.7.0**.

**Naming convention.** The S3 folder and Glue table for a partition follow the pattern `newrelic_fed_logs_<setup_name>_<partition_name>`, where any hyphens in the setup name are converted to underscores. For example, setup `demo-setup` + partition `log_compliance` produces:

```
newrelic_fed_logs_demo_setup_log_compliance
```

Use this exact name in the `from` addresses of the `moved` blocks below.

1. **Remove the partition entry from your `partition_tables` map** in the `federated_logs` module block.

2. **Add `moved` and `removed` blocks** to detach the protected storage resources from state without destroying them in AWS:

   ```hcl
   moved {
     from = module.federated_logs.module.partition.aws_s3_object.folder["newrelic_fed_logs_demo_setup_log_compliance"]
     to   = module.federated_logs.module.partition.aws_s3_object.folder_removed_compliance
   }

   removed {
     from = module.federated_logs.module.partition.aws_s3_object.folder_removed_compliance
     lifecycle { destroy = false }
   }

   moved {
     from = module.federated_logs.module.partition.aws_glue_catalog_table.iceberg_table["newrelic_fed_logs_demo_setup_log_compliance"]
     to   = module.federated_logs.module.partition.aws_glue_catalog_table.iceberg_table_removed_compliance
   }

   removed {
     from = module.federated_logs.module.partition.aws_glue_catalog_table.iceberg_table_removed_compliance
     lifecycle { destroy = false }
   }
   ```

   The `moved` blocks rename the `for_each`-keyed protected resources to standalone addresses; the `removed` blocks then drop those addresses from state without deleting them in AWS. The partition's other resources (its table optimizers) are removed normally and its `newrelic_federated_logs_partition` entity is marked for decommissioning.

3. Run `terraform plan` and `terraform apply`. The partition's S3 folder and Glue table are preserved in AWS.