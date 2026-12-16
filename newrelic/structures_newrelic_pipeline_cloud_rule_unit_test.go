//go:build unit

package newrelic

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/newrelic/newrelic-client-go/v2/pkg/pipelinecontrol"
	"github.com/stretchr/testify/require"
)

func TestExpandPipelineCloudRuleTags(t *testing.T) {
	tagsSchema := resourceNewRelicPipelineCloudRule().Schema["tags"]
	d := schema.TestResourceDataRaw(t, resourceNewRelicPipelineCloudRule().Schema, map[string]interface{}{
		"name": "rule",
		"nrql": "DELETE FROM Log",
		"tags": []interface{}{
			map[string]interface{}{"key": "team", "values": []interface{}{"a", "b"}},
		},
	})
	require.NotNil(t, tagsSchema)

	got := expandPipelineCloudRuleTags(d.Get("tags").(*schema.Set).List())
	require.Len(t, got, 1)
	require.Equal(t, "team", got[0].Key)
	require.ElementsMatch(t, []string{"a", "b"}, got[0].Values)

	require.Empty(t, expandPipelineCloudRuleTags(nil))
}

func TestFlattenPipelineCloudRuleTags(t *testing.T) {
	tags := []pipelinecontrol.EntityManagementTag{
		{Key: "team", Values: []string{"a", "b"}},
		{Key: "nr.hierarchy.level", Values: []string{"1"}},
	}

	got := flattenPipelineCloudRuleTags(tags)
	require.Equal(t, []interface{}{
		map[string]interface{}{"key": "team", "values": []interface{}{"a", "b"}},
	}, got)

	require.Empty(t, flattenPipelineCloudRuleTags(nil))
}

func TestPipelineCloudRuleSystemTags(t *testing.T) {
	tags := []pipelinecontrol.EntityManagementTag{
		{Key: "team", Values: []string{"a"}},
		{Key: "nr.hierarchy.level", Values: []string{"1"}},
	}

	require.Equal(t, []pipelinecontrol.EntityManagementTagInput{
		{Key: "nr.hierarchy.level", Values: []string{"1"}},
	}, pipelineCloudRuleSystemTags(tags))

	require.Empty(t, pipelineCloudRuleSystemTags([]pipelinecontrol.EntityManagementTag{{Key: "team", Values: []string{"a"}}}))
}

// Removing every tag cannot go through the typed input: the explicit edit sends tags as [].
func TestPipelineCloudRuleClearTagsVariables(t *testing.T) {
	input := pipelinecontrol.EntityManagementPipelineCloudRuleEntityUpdateInput{Name: "rule", Tags: []pipelinecontrol.EntityManagementTagInput{}}

	vars, err := nerdgraphVariables(map[string]interface{}{"id": "abc", "pipelineCloudRuleEntity": input})
	require.NoError(t, err)
	require.NotContains(t, nerdgraphVariablesJSON(t, vars), "tags")

	require.NoError(t, setVariable(vars, []string{"pipelineCloudRuleEntity", "tags"}, []string{}))
	require.NoError(t, checkNerdgraphVariables(pipelinecontrol.EntityManagementUpdatePipelineCloudRuleMutation, vars))
	require.JSONEq(t, `{"id":"abc","pipelineCloudRuleEntity":{"description":"","name":"rule","tags":[]}}`, nerdgraphVariablesJSON(t, vars))
}
