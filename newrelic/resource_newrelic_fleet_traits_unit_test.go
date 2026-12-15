//go:build unit

package newrelic

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newrelic/newrelic-client-go/v2/pkg/fleetcontrol"
)

func fleetResourceData(t *testing.T, raw map[string]interface{}) *schema.ResourceData {
	return schema.TestResourceDataRaw(t, resourceNewRelicFleet().Schema, raw)
}

func TestExpandFleetTraits_NoBlock(t *testing.T) {
	d := fleetResourceData(t, map[string]interface{}{
		"name":                "fleet",
		"managed_entity_type": "KUBERNETESCLUSTER",
	})

	assert.Nil(t, expandFleetTraits(d.Get("traits").([]interface{})))
}

func TestExpandFleetTraits_ModeAndProducts(t *testing.T) {
	d := fleetResourceData(t, map[string]interface{}{
		"name":                "fleet",
		"managed_entity_type": "KUBERNETESCLUSTER",
		"traits": []interface{}{
			map[string]interface{}{
				"agent_control_mode": "CONFIG_AGENTS_ONLY",
				"products":           []interface{}{"PIPELINE_CONTROL_GATEWAY"},
			},
		},
	})

	got := expandFleetTraits(d.Get("traits").([]interface{}))

	require.NotNil(t, got)
	assert.Equal(t, fleetcontrol.FleetControlFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY, got.AgentControlMode)
	assert.Equal(t, []fleetcontrol.FleetControlFleetProduct{fleetcontrol.FleetControlFleetProductTypes.PIPELINE_CONTROL_GATEWAY}, got.Products)
}

func TestExpandFleetTraits_ProductsOnly(t *testing.T) {
	d := fleetResourceData(t, map[string]interface{}{
		"name":                "fleet",
		"managed_entity_type": "KUBERNETESCLUSTER",
		"traits": []interface{}{
			map[string]interface{}{
				"products": []interface{}{"PIPELINE_CONTROL_GATEWAY"},
			},
		},
	})

	got := expandFleetTraits(d.Get("traits").([]interface{}))

	require.NotNil(t, got)
	assert.Empty(t, got.AgentControlMode)
	assert.Len(t, got.Products, 1)
}

func TestExpandFleetTraits_EmptyBlock(t *testing.T) {
	d := fleetResourceData(t, map[string]interface{}{
		"name":                "fleet",
		"managed_entity_type": "KUBERNETESCLUSTER",
		"traits":              []interface{}{map[string]interface{}{}},
	})

	assert.Nil(t, expandFleetTraits(d.Get("traits").([]interface{})))
}

func TestFlattenFleetEntity_Traits(t *testing.T) {
	d := fleetResourceData(t, map[string]interface{}{})
	fleet := &fleetcontrol.EntityManagementFleetEntity{
		Name:              "fleet",
		ManagedEntityType: fleetcontrol.EntityManagementManagedEntityTypeTypes.KUBERNETESCLUSTER,
		Traits: fleetcontrol.EntityManagementFleetTraits{
			AgentControlMode: fleetcontrol.EntityManagementFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY,
			Products:         []fleetcontrol.EntityManagementFleetProduct{fleetcontrol.EntityManagementFleetProductTypes.PIPELINE_CONTROL_GATEWAY},
		},
	}

	require.NoError(t, flattenFleetEntity(fleet, d, "org-id"))

	assert.Equal(t, "CONFIG_AGENTS_ONLY", d.Get("traits.0.agent_control_mode"))
	assert.ElementsMatch(t, []interface{}{"PIPELINE_CONTROL_GATEWAY"}, d.Get("traits.0.products").(*schema.Set).List())
}

func TestFlattenFleetEntity_NoStoredMode(t *testing.T) {
	d := fleetResourceData(t, map[string]interface{}{})
	fleet := &fleetcontrol.EntityManagementFleetEntity{
		Name:              "fleet",
		ManagedEntityType: fleetcontrol.EntityManagementManagedEntityTypeTypes.KUBERNETESCLUSTER,
	}

	require.NoError(t, flattenFleetEntity(fleet, d, "org-id"))

	assert.Equal(t, "", d.Get("traits.0.agent_control_mode"))
	assert.Equal(t, 0, d.Get("traits.0.products").(*schema.Set).Len())
}
