package newrelic

import (
	"context"
	"fmt"
	"log"
	"regexp"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/newrelic/newrelic-client-go/v2/pkg/alerts"
)

// validateEntityDomainTypePart requires an entity domain or type in New Relic's uppercase form, e.g., `INFRA`.
var validateEntityDomainTypePart = validation.StringMatch(regexp.MustCompile(`^[A-Z0-9_]+$`),
	"must be uppercase, as New Relic writes entity domains and types, e.g., INFRA or HOST")

// dataSourceNewRelicNrqlAlertConditionTemplate looks a New Relic Smart Alerts condition template up by
// keys, which are the same in every region and account. It reads standardsSearch, following its pages, with the standard's
// key and entity domain and type, and picks the template by its key.
func dataSourceNewRelicNrqlAlertConditionTemplate() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceNewRelicNrqlAlertConditionTemplateRead,
		Schema: map[string]*schema.Schema{
			"account_id": {
				Type:        schema.TypeInt,
				Optional:    true,
				Computed:    true,
				Description: "The New Relic account ID to read the standard in.",
			},
			"standard_key": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The standard's key, unique within the entity type, e.g. `cpu_usage`.",
			},
			"entity_domain": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validateEntityDomainTypePart,
				Description:  "The domain of the entities the standard applies to, e.g. `INFRA`.",
			},
			"entity_type": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validateEntityDomainTypePart,
				Description:  "The type of the entities the standard applies to, e.g. `HOST`.",
			},
			"key": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The template's key, unique within the standard, e.g. `infrastructure_agent`.",
			},
			"version": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "The template's latest version.",
			},
			"name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The name a condition created from the template has.",
			},
		},
	}
}

func dataSourceNewRelicNrqlAlertConditionTemplateRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	cfg := meta.(*ProviderConfig)
	client := cfg.NewClient
	accountID := selectAccountID(cfg, d)

	standardKey := d.Get("standard_key").(string)
	entityDomainType := alerts.DomainTypeInput{
		Domain: d.Get("entity_domain").(string),
		Type:   d.Get("entity_type").(string),
	}
	key := d.Get("key").(string)

	log.Printf("[INFO] Reading New Relic NRQL alert condition template %s of standard %s (%s-%s)",
		key, standardKey, entityDomainType.Domain, entityDomainType.Type)

	var standard *alerts.AlertsStandard
	var cursor *string
	for {
		result, err := client.Alerts.StandardsSearchWithContext(ctx, accountID, alerts.AlertsStandardFilterInput{
			Key:              &alerts.AlertsStandardKeyInput{In: []string{standardKey}},
			EntityDomainType: &alerts.AlertsStandardEntityDomainTypeInput{In: []alerts.DomainTypeInput{entityDomainType}},
		}, cursor, nil)
		if err != nil {
			return diag.FromErr(err)
		}

		if standard = findStandard(result, standardKey, entityDomainType); standard != nil {
			break
		}
		if result == nil || result.NextCursor == nil {
			return diag.FromErr(fmt.Errorf("no %s-%s standard with key %s", entityDomainType.Domain, entityDomainType.Type, standardKey))
		}
		cursor = result.NextCursor
	}

	template := findConditionTemplateByKey(standard, key)
	if template == nil {
		return diag.FromErr(fmt.Errorf("standard %s has no template with key %s", standardKey, key))
	}

	d.SetId(template.ID)
	_ = d.Set("account_id", accountID)
	_ = d.Set("version", template.Version)
	_ = d.Set("name", template.Name)

	return nil
}

// findStandard returns the standard with the key and entity domain and type from the search's results. The
// search filters by them, but a standard is only unique by all three.
func findStandard(result *alerts.AlertsStandardsSearchResultSet, key string, entityDomainType alerts.DomainTypeInput) *alerts.AlertsStandard {
	if result == nil {
		return nil
	}
	for i, standard := range result.Items {
		if standard.Key != nil && *standard.Key == key &&
			standard.EntityDomainType.Domain == entityDomainType.Domain &&
			standard.EntityDomainType.Type == entityDomainType.Type {
			return &result.Items[i]
		}
	}
	return nil
}

func findConditionTemplateByKey(standard *alerts.AlertsStandard, key string) *alerts.AlertsConditionTemplate {
	for i, template := range standard.ConditionTemplates {
		if template.Key != nil && *template.Key == key {
			return &standard.ConditionTemplates[i]
		}
	}
	return nil
}
