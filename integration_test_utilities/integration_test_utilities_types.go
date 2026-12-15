package main

type FileMappings map[string]FileMapping
type ProductMapping string

var productMappingMapKeysSorted []ProductMapping

type FileMapping struct {
	Test           bool   `yaml:"test"`
	ProductMapping string `yaml:"product_mapping"`
}

var ProductMappingTypes = struct {
	ALERTS               ProductMapping
	AlertsDeprecated     ProductMapping
	APM                  ProductMapping
	APIKS                ProductMapping
	AUTH                 ProductMapping
	CLOUD                ProductMapping
	DASHBOARDS           ProductMapping
	ENTITY               ProductMapping
	EVENTS               ProductMapping
	FLEET                ProductMapping
	INGEST               ProductMapping
	KeyTransactions      ProductMapping
	LoggingIntegrations  ProductMapping
	LookupTables         ProductMapping
	NGEP                 ProductMapping
	PATHPOINT            ProductMapping
	SYNTHETICS           ProductMapping
	WorkflowAutomation   ProductMapping
	WorkflowIntegrations ProductMapping
	WORKLOADS            ProductMapping
}{
	ALERTS:               "ALERTS",
	AlertsDeprecated:     "ALERTS_DEPRECATED",
	APIKS:                "APIKS",
	APM:                  "APM",
	AUTH:                 "AUTH",
	CLOUD:                "CLOUD",
	DASHBOARDS:           "DASHBOARDS",
	ENTITY:               "ENTITY",
	EVENTS:               "EVENTS",
	FLEET:                "FLEET",
	INGEST:               "INGEST",
	KeyTransactions:      "KEY_TRANSACTIONS",
	LoggingIntegrations:  "LOGGING_INTEGRATIONS",
	LookupTables:         "LOOKUP_TABLES",
	NGEP:                 "NGEP",
	PATHPOINT:            "PATHPOINT",
	SYNTHETICS:           "SYNTHETICS",
	WorkflowAutomation:   "WORKFLOW_AUTOMATION",
	WorkflowIntegrations: "WORKFLOW_INTEGRATIONS",
	WORKLOADS:            "WORKLOADS",
}

var productMappings = map[ProductMapping][]string{
	ProductMappingTypes.ALERTS: {
		"alert",
		"nrql_alert_condition",
	},
	ProductMappingTypes.AlertsDeprecated: {
		"alert_channel",
		"alert_policy_channel",
		"alert_condition",
		"infra_alert_condition",
		"synthetics_alert_condition",
		"synthetics_multilocation_alert_condition",
	},
	ProductMappingTypes.APIKS: {
		"api_access",
	},
	ProductMappingTypes.APM: {
		"application",
	},
	ProductMappingTypes.AUTH: {
		"account",
		"account_management",
		"authentication_domain",
		"group",
		"user",
	},
	ProductMappingTypes.CLOUD: {
		"link_account",
		"cloud_aws",
		"cloud_azure",
		"cloud_gcp",
		"cloud_account",
	},
	ProductMappingTypes.DASHBOARDS: {
		"dashboard",
	},
	ProductMappingTypes.ENTITY: {
		"entity",
	},
	ProductMappingTypes.EVENTS: {
		"event",
	},
	ProductMappingTypes.FLEET: {
		"fleet",
	},
	ProductMappingTypes.INGEST: {
		"cardinality",
		"metric_pruning_rule",
	},
	ProductMappingTypes.KeyTransactions: {
		"key_transaction",
	},
	ProductMappingTypes.LoggingIntegrations: {
		"data_partition",
		"drop_rule",
		"grok",
		"log_parsing_rule",
		"obfuscation",
		"federated_logs",
		"aws_connection",
	},
	ProductMappingTypes.LookupTables: {
		"lookup_table",
	},
	ProductMappingTypes.NGEP: {
		"pipeline_cloud_rule",
	},
	ProductMappingTypes.PATHPOINT: {
		"pathpoint",
	},
	ProductMappingTypes.SYNTHETICS: {
		"monitor_downtime",
		"synthetics",
	},
	ProductMappingTypes.WorkflowAutomation: {
		"workflow_automation",
	},
	ProductMappingTypes.WorkflowIntegrations: {
		"notification",
		"workflow",
	},
	ProductMappingTypes.WORKLOADS: {
		"service_level",
		"workload",
	},
}
