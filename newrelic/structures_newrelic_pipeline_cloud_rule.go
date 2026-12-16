package newrelic

import (
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/newrelic/newrelic-client-go/v2/pkg/pipelinecontrol"
)

// expandPipelineCloudRuleTags converts the items of the `tags` set into the tag inputs of the Go Client.
func expandPipelineCloudRuleTags(raw []interface{}) []pipelinecontrol.EntityManagementTagInput {
	out := make([]pipelinecontrol.EntityManagementTagInput, 0, len(raw))
	for _, r := range raw {
		m, ok := r.(map[string]interface{})
		if !ok {
			continue
		}

		values := []string{}
		if set, isSet := m["values"].(*schema.Set); isSet {
			for _, v := range set.List() {
				values = append(values, v.(string))
			}
		}

		out = append(out, pipelinecontrol.EntityManagementTagInput{
			Key:    m["key"].(string),
			Values: values,
		})
	}
	return out
}

// flattenPipelineCloudRuleTags converts the tags of a rule entity into the `tags` set.
// Tags whose key starts with "nr." are added by the platform and are left out of state.
func flattenPipelineCloudRuleTags(tags []pipelinecontrol.EntityManagementTag) []interface{} {
	out := make([]interface{}, 0, len(tags))
	for _, t := range tags {
		if strings.HasPrefix(t.Key, "nr.") {
			continue
		}

		values := make([]interface{}, 0, len(t.Values))
		for _, v := range t.Values {
			values = append(values, v)
		}

		out = append(out, map[string]interface{}{
			"key":    t.Key,
			"values": values,
		})
	}
	return out
}

// pipelineCloudRuleSystemTags returns the platform-managed tags (key prefix "nr.") of a rule entity as inputs,
// so an update that sends tags keeps them.
func pipelineCloudRuleSystemTags(tags []pipelinecontrol.EntityManagementTag) []pipelinecontrol.EntityManagementTagInput {
	out := []pipelinecontrol.EntityManagementTagInput{}
	for _, t := range tags {
		if strings.HasPrefix(t.Key, "nr.") {
			out = append(out, pipelinecontrol.EntityManagementTagInput(t))
		}
	}
	return out
}
