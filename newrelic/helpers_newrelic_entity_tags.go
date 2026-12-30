package newrelic

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/newrelic/newrelic-client-go/v2/newrelic"
	"github.com/newrelic/newrelic-client-go/v2/pkg/entities"
)

// entityTagsWithMetadataQuery reads every tag of an entity along with whether each value can be modified by the user.
const entityTagsWithMetadataQuery = `query($guid: EntityGuid!) { actor { entity(guid: $guid) { tagsWithMetadata { key values { mutable value } } } } }`

type entityTagsWithMetadataResponse struct {
	Actor struct {
		Entity *struct {
			TagsWithMetadata []entities.EntityTagWithMetadata `json:"tagsWithMetadata"`
		} `json:"entity"`
	} `json:"actor"`
}

// readOnlyTagKey is a tag key requested by the configuration that already holds values the user cannot modify.
type readOnlyTagKey struct {
	Key            string
	ReadOnlyValues []string
}

// findReadOnlyTagKeys returns the requested keys that hold at least one read-only value on the entity.
//
// Read-only values are set by New Relic or by an agent (for example APM agent labels and system tags). The tagging API
// still accepts additional values under such a key, but the resulting key mixes read-only and editable values and
// cannot be tracked by this resource, so such keys are rejected up front instead of being written.
func findReadOnlyTagKeys(requested []entities.TaggingTagInput, existing []entities.EntityTagWithMetadata) []readOnlyTagKey {
	requestedKeys := make(map[string]struct{}, len(requested))
	for _, t := range requested {
		requestedKeys[t.Key] = struct{}{}
	}

	var found []readOnlyTagKey
	for _, tag := range existing {
		if _, ok := requestedKeys[tag.Key]; !ok {
			continue
		}

		var readOnly []string
		for _, v := range tag.Values {
			if !v.Mutable {
				readOnly = append(readOnly, v.Value)
			}
		}
		if len(readOnly) == 0 {
			continue
		}

		sort.Strings(readOnly)
		found = append(found, readOnlyTagKey{Key: tag.Key, ReadOnlyValues: readOnly})
	}

	sort.Slice(found, func(i, j int) bool { return found[i].Key < found[j].Key })

	return found
}

// readOnlyTagKeysError describes the rejected keys and tells the user what to do about them.
func readOnlyTagKeysError(guid string, keys []readOnlyTagKey) error {
	described := make([]string, len(keys))
	for i, k := range keys {
		values := make([]string, len(k.ReadOnlyValues))
		for j, v := range k.ReadOnlyValues {
			values[j] = fmt.Sprintf("%q", v)
		}
		described[i] = fmt.Sprintf("%q (read-only value(s): %s)", k.Key, strings.Join(values, ", "))
	}

	return fmt.Errorf(
		"cannot manage tag key(s) %s on entity %s: they hold read-only values (keys reserved by New Relic, or values set "+
			"by New Relic or by an agent, for example APM agent labels), which are preserved and must not be modified. "+
			"Use a different tag key",
		strings.Join(described, "; "), guid,
	)
}

// getEntityReadOnlyTagKeys looks up the entity's tags and returns the requested keys that hold read-only values.
func getEntityReadOnlyTagKeys(ctx context.Context, client *newrelic.NewRelic, guid string, requested []entities.TaggingTagInput) ([]readOnlyTagKey, error) {
	resp := entityTagsWithMetadataResponse{}
	vars := map[string]interface{}{"guid": guid}

	if err := client.NerdGraph.QueryWithResponseAndContext(ctx, entityTagsWithMetadataQuery, vars, &resp); err != nil {
		return nil, err
	}

	// an unknown entity is reported by the tagging mutation itself
	if resp.Actor.Entity == nil {
		return nil, nil
	}

	return findReadOnlyTagKeys(requested, resp.Actor.Entity.TagsWithMetadata), nil
}

// ensureEntityTagsAreEditable is the apply-time check, run right before the tags are written.
func ensureEntityTagsAreEditable(ctx context.Context, client *newrelic.NewRelic, guid string, requested []entities.TaggingTagInput) diag.Diagnostics {
	keys, err := getEntityReadOnlyTagKeys(ctx, client, guid, requested)
	if err != nil {
		return diag.Errorf("could not check whether the tags of entity %s can be modified: %s", guid, err)
	}

	if len(keys) > 0 {
		return diag.FromErr(readOnlyTagKeysError(guid, keys))
	}

	return nil
}

// validateEntityTagsAreEditable is the plan-time check, so that terraform plan fails before anything is applied.
//
// It only runs for a resource that does not exist yet, when the entity GUID is already known. Existing resources are
// left to the apply-time check: terraform destroy first runs a regular plan, and a check that fails there would block
// the removal of a resource. A GUID that is only known after apply (the entity is created in the same run), or a lookup
// that fails, is likewise left to the apply-time check.
func validateEntityTagsAreEditable(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
	if d.Id() != "" || !d.HasChange("tag") || !d.NewValueKnown("guid") || !d.NewValueKnown("tag") {
		return nil
	}

	guid, _ := d.Get("guid").(string)
	tagSet, _ := d.Get("tag").(*schema.Set)
	if guid == "" || tagSet == nil {
		return nil
	}

	keys, err := getEntityReadOnlyTagKeys(ctx, meta.(*ProviderConfig).NewClient, guid, expandEntityTags(tagSet.List()))
	if err != nil {
		log.Printf("[WARN] Could not check at plan time whether the tags of entity %s can be modified, deferring to apply: %s", guid, err)
		return nil
	}

	if len(keys) > 0 {
		return readOnlyTagKeysError(guid, keys)
	}

	return nil
}
