package newrelic

import (
	"context"
	"fmt"
	"log"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/newrelic/newrelic-client-go/v2/pkg/nerdgraph"
	"github.com/newrelic/newrelic-client-go/v2/pkg/nrdb"
	"github.com/newrelic/newrelic-client-go/v2/pkg/pipelinecontrol"
)

func resourceNewRelicPipelineCloudRule() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceNewRelicPipelineCloudRuleCreate,
		ReadContext:   resourceNewRelicPipelineCloudRuleRead,
		UpdateContext: resourceNewRelicPipelineCloudRuleUpdate,
		DeleteContext: resourceNewRelicPipelineCloudRuleDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"account_id": {
				Type:        schema.TypeInt,
				Optional:    true,
				ForceNew:    true,
				Computed:    true,
				Description: "The account ID where the Pipeline Cloud rule will be created.",
			},
			"name": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The name of the rule. This must be unique within an account.",
			},
			"nrql": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The NRQL query that defines which data will be processed by this pipeline cloud rule.",
			},
			"description": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Provides additional information about the rule.",
			},
			"tags": {
				Type:        schema.TypeSet,
				Optional:    true,
				Description: "Tags to assign to the rule. Each tag has a key and one or more values. Tags whose key starts with `nr.` are managed by the platform and are not part of this argument.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"key": {
							Type:         schema.TypeString,
							Required:     true,
							Description:  "The tag key.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						"values": {
							Type:        schema.TypeSet,
							Required:    true,
							MinItems:    1,
							Description: "The tag values.",
							Elem:        &schema.Schema{Type: schema.TypeString},
						},
					},
				},
			},
			//"entity_version": {
			//	Type:     schema.TypeInt,
			//	Computed: true,
			//},
		},
	}
}

func resourceNewRelicPipelineCloudRuleCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConfig := meta.(*ProviderConfig)
	client := providerConfig.NewClient

	accountID := selectAccountID(providerConfig, d)

	description := d.Get("description").(string)
	nrql := d.Get("nrql")
	name := d.Get("name").(string)

	createInput := pipelinecontrol.EntityManagementPipelineCloudRuleEntityCreateInput{
		Description: description,
		NRQL:        nrdb.NRQL(nrql.(string)),
		Name:        name,
		Scope: pipelinecontrol.EntityManagementScopedReferenceInput{
			Type: pipelinecontrol.EntityManagementEntityScopeTypes.ACCOUNT,
			ID:   strconv.Itoa(accountID),
		},
	}

	if v, ok := d.GetOk("tags"); ok {
		createInput.Tags = expandPipelineCloudRuleTags(v.(*schema.Set).List())
	}

	created, err := client.Pipelinecontrol.EntityManagementCreatePipelineCloudRuleWithContext(ctx, createInput)
	if err != nil {
		return diag.FromErr(err)
	}

	// handling the case when account_id is not specified in the configuration,
	// but is picked up from the provider's NEW_RELIC_ACCOUNT_ID specification
	// setting it here, to avoid an extra read function call
	_ = d.Set("account_id", accountID)

	d.SetId(created.Entity.ID)

	return nil
}

func resourceNewRelicPipelineCloudRuleRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConfig := meta.(*ProviderConfig)
	client := providerConfig.NewClient

	log.Printf("[INFO] Reading New Relic Pipeline Cloud Rule for %s", d.Id())

	ruleID := d.Id()

	resp, err := client.Pipelinecontrol.GetEntityWithContext(ctx, ruleID)
	if err != nil {
		return diag.FromErr(err)
	}

	if resp == nil {
		d.SetId("")
		return diag.FromErr(fmt.Errorf("entity with ruleID %s was nil", ruleID))
	}

	switch entityType := (*resp).(type) {
	case *pipelinecontrol.EntityManagementPipelineCloudRuleEntity:
		entity := (*resp).(*pipelinecontrol.EntityManagementPipelineCloudRuleEntity)

		accountIDInPipelineCloudRuleEntity := entity.Scope.ID
		accountIDInt, accountIDIntErr := strconv.Atoi(accountIDInPipelineCloudRuleEntity)
		if accountIDIntErr != nil {
			log.Printf("[ERROR] Failed to convert accountIDInPipelineCloudRuleEntity to integer: %v", err)
			accountIDInt = selectAccountID(providerConfig, d)
			log.Printf("[INFO] Assigning this variable the value of account_id from the state to prevent a panic: %d", accountIDInt)
		}

		if err := d.Set("account_id", accountIDInt); err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set("name", entity.Name); err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set("description", entity.Description); err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set("nrql", entity.NRQL); err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set("tags", flattenPipelineCloudRuleTags(entity.Tags)); err != nil {
			return diag.FromErr(err)
		}

		//if err := d.Set("entity_version", entity.Metadata.Version); err != nil {
		//	return diag.FromErr(err)
		//}
	default:
		// This handles cases where the GUID belongs to a different type of New Relic entity.
		return diag.Errorf("unexpected entity type %T for ID %s", entityType, d.Id())
	}
	return nil
}

func resourceNewRelicPipelineCloudRuleUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConfig := meta.(*ProviderConfig)
	client := providerConfig.NewClient

	description := d.Get("description").(string)
	nrql := d.Get("nrql")
	name := d.Get("name").(string)

	updateInput := pipelinecontrol.EntityManagementPipelineCloudRuleEntityUpdateInput{
		Description: description,
		NRQL:        nrdb.NRQL(nrql.(string)),
		Name:        name,
	}

	ruleID := d.Id()
	// version := d.Get("entity_version").(int)

	clearTags := false
	if d.HasChange("tags") {
		// the platform adds tags prefixed "nr." and rejects an update that drops them, so keep them
		systemTags, tagsErr := fetchPipelineCloudRuleSystemTags(ctx, &client.Pipelinecontrol, ruleID)
		if tagsErr != nil {
			d.Partial(true)
			return diag.FromErr(tagsErr)
		}

		tags := append(expandPipelineCloudRuleTags(d.Get("tags").(*schema.Set).List()), systemTags...)
		updateInput.Tags = tags
		// an empty list is dropped by the typed input (omitempty), so removing every tag is sent explicitly
		clearTags = len(tags) == 0
	}

	var updatedID string
	if clearTags {
		clearedID, err := updatePipelineCloudRuleClearingTags(ctx, &client.NerdGraph, ruleID, updateInput)
		if err != nil {
			d.Partial(true)
			return diag.FromErr(err)
		}
		updatedID = clearedID
	} else {
		updated, err := client.Pipelinecontrol.EntityManagementUpdatePipelineCloudRuleWithContext(
			ctx,
			ruleID,
			updateInput,
			// version
		)
		if err != nil {
			d.Partial(true)
			return diag.FromErr(err)
		}
		if updated == nil {
			d.Partial(true)
			return diag.FromErr(fmt.Errorf("error in updating entity with ruleID %s: empty response", ruleID))
		}
		updatedID = updated.Entity.ID
	}

	if updatedID == "" {
		d.Partial(true)
		return diag.FromErr(fmt.Errorf("error in updating entity with ruleID %s", ruleID))
	}

	return nil
}

// fetchPipelineCloudRuleSystemTags reads the rule and returns its platform-managed tags (key prefix "nr.").
// A failed read is an error, so an update never goes out without them.
func fetchPipelineCloudRuleSystemTags(ctx context.Context, client *pipelinecontrol.Pipelinecontrol, ruleID string) ([]pipelinecontrol.EntityManagementTagInput, error) {
	resp, err := client.GetEntityWithContext(ctx, ruleID)
	if err != nil {
		return nil, fmt.Errorf("reading entity with ruleID %s to keep its system tags: %w", ruleID, err)
	}

	if resp == nil || *resp == nil {
		return nil, fmt.Errorf("entity with ruleID %s was not found", ruleID)
	}

	entity, ok := (*resp).(*pipelinecontrol.EntityManagementPipelineCloudRuleEntity)
	if !ok {
		return nil, fmt.Errorf("unexpected entity type %T for ID %s", *resp, ruleID)
	}

	return pipelineCloudRuleSystemTags(entity.Tags), nil
}

// updatePipelineCloudRuleClearingTags sends the update with `tags` as [], which the typed input drops,
// using the variables of EntityManagementUpdatePipelineCloudRuleWithContext (its version argument is not sent).
// It returns the ID of the updated entity.
func updatePipelineCloudRuleClearingTags(ctx context.Context, graph *nerdgraph.NerdGraph, ruleID string, input pipelinecontrol.EntityManagementPipelineCloudRuleEntityUpdateInput) (string, error) {
	vars, err := nerdgraphVariables(map[string]interface{}{
		"id":                      ruleID,
		"pipelineCloudRuleEntity": input,
	})
	if err != nil {
		return "", err
	}

	if err = setVariable(vars, []string{"pipelineCloudRuleEntity", "tags"}, []string{}); err != nil {
		return "", err
	}

	if err = checkNerdgraphVariables(pipelinecontrol.EntityManagementUpdatePipelineCloudRuleMutation, vars); err != nil {
		return "", err
	}

	resp := pipelinecontrol.EntityManagementUpdatePipelineCloudRuleQueryResponse{}
	if err = graph.QueryWithResponseAndContext(ctx, pipelinecontrol.EntityManagementUpdatePipelineCloudRuleMutation, vars, &resp); err != nil {
		return "", err
	}

	return resp.EntityManagementPipelineCloudRuleEntityUpdateResult.Entity.ID, nil
}

func resourceNewRelicPipelineCloudRuleDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConfig := meta.(*ProviderConfig)
	client := providerConfig.NewClient

	log.Printf("[INFO] Deleting New Relic Pipeline Cloud rule entity with rule id %s", d.Id())

	ruleID := d.Id()
	// version := d.Get("entity_version").(int)

	result, err := client.Pipelinecontrol.EntityManagementDelete(
		ruleID,
		//version,
	)
	if err != nil {
		return diag.FromErr(err)
	}

	if result.ID == "" {
		return diag.FromErr(fmt.Errorf("error in deleting entity with ruleID %s", ruleID))
	}
	return nil
}
