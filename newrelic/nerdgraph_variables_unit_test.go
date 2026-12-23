//go:build unit

package newrelic

import (
	"encoding/json"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

// The types below have the shape of generated Go Client inputs: non-pointer fields with omitempty,
// a struct value that is always sent, a custom string scalar. They are local on purpose, so this
// file does not depend on any Go Client package.

type nerdgraphVariablesBrowserDistributedTracing struct {
	Enabled     bool `json:"enabled,omitempty"`
	CorsEnabled bool `json:"corsEnabled,omitempty"`
}

type nerdgraphVariablesBrowserMonitoring struct {
	DistributedTracing *nerdgraphVariablesBrowserDistributedTracing `json:"distributedTracing,omitempty"`
}

type nerdgraphVariablesBrowserConfig struct {
	ApdexTarget float64 `json:"apdexTarget,omitempty"`
}

type nerdgraphVariablesTransactionTracer struct {
	CaptureMemcacheKeys bool `json:"captureMemcacheKeys,omitempty"`
}

type nerdgraphVariablesSettings struct {
	Alias             string                               `json:"alias,omitempty"`
	BrowserConfig     *nerdgraphVariablesBrowserConfig     `json:"browserConfig,omitempty"`
	BrowserMonitoring *nerdgraphVariablesBrowserMonitoring `json:"browserMonitoring,omitempty"`
	TransactionTracer *nerdgraphVariablesTransactionTracer `json:"transactionTracer,omitempty"`
}

type nerdgraphVariablesWorkload struct {
	Name                string   `json:"name,omitempty"`
	EntityGUIDs         []string `json:"entityGuids,omitempty"`
	EntitySearchQueries []string `json:"entitySearchQueries,omitempty"`
}

type nerdgraphVariablesIndicator struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

type nerdgraphVariablesSyncGroups struct {
	Enabled bool        `json:"enabled"`
	Rules   interface{} `json:"rules"`
}

type nerdgraphVariablesTeamSettings struct {
	Name       string                       `json:"name,omitempty"`
	SyncGroups nerdgraphVariablesSyncGroups `json:"syncGroups"`
}

type nerdgraphVariablesRolling struct {
	Count int    `json:"count"`
	Unit  string `json:"unit"`
}

type nerdgraphVariablesTimeWindow struct {
	Rolling nerdgraphVariablesRolling `json:"rolling"`
}

type nerdgraphVariablesObjective struct {
	Name       string                       `json:"name,omitempty"`
	Target     float64                      `json:"target,omitempty"`
	TimeWindow nerdgraphVariablesTimeWindow `json:"timeWindow"`
}

type nerdgraphVariablesSeconds string

type nerdgraphVariablesTracer struct {
	TransactionThresholdValue nerdgraphVariablesSeconds `json:"transactionThresholdValue,omitempty"`
}

const (
	nerdgraphVariablesUpdateSettingsQuery  = `mutation($guid: EntityGuid!, $settings: SettingsInput!) { update(guid: $guid, settings: $settings) { guid } }`
	nerdgraphVariablesUpdateIndicatorQuery = `mutation($guid: EntityGuid!, $id: ID!, $indicator: IndicatorInput!) { update(guid: $guid, id: $id, indicator: $indicator) { id } }`
)

// nerdgraphVariablesBrowserSettings returns the variables a typed Go Client call builds for a settings
// update that sets only distributed tracing enabled, with the other blocks present but empty.
func nerdgraphVariablesBrowserSettings(t *testing.T) map[string]interface{} {
	t.Helper()

	settings := nerdgraphVariablesSettings{
		BrowserMonitoring: &nerdgraphVariablesBrowserMonitoring{
			DistributedTracing: &nerdgraphVariablesBrowserDistributedTracing{Enabled: true},
		},
		BrowserConfig:     &nerdgraphVariablesBrowserConfig{},
		TransactionTracer: &nerdgraphVariablesTransactionTracer{},
	}

	vars, err := nerdgraphVariables(map[string]interface{}{
		"guid":     "MTIzNHxBUE18QVBQTElDQVRJT058MQ",
		"settings": settings,
	})
	require.NoError(t, err)

	return vars
}

func nerdgraphVariablesJSON(t *testing.T, vars map[string]interface{}) string {
	t.Helper()

	out, err := json.Marshal(vars)
	require.NoError(t, err)

	return string(out)
}

// A typed input drops false, 0 and "" on a non-pointer omitempty field.
func TestNerdgraphVariablesTypedInputDropsZeroValues(t *testing.T) {
	vars := nerdgraphVariablesBrowserSettings(t)

	require.JSONEq(t, `{
		"guid": "MTIzNHxBUE18QVBQTElDQVRJT058MQ",
		"settings": {
			"browserConfig": {},
			"browserMonitoring": {"distributedTracing": {"enabled": true}},
			"transactionTracer": {}
		}
	}`, nerdgraphVariablesJSON(t, vars))
}

// An explicit false, 0, [] and null reach the JSON; a field nobody set stays out.
func TestNerdgraphVariablesExplicitValues(t *testing.T) {
	vars := nerdgraphVariablesBrowserSettings(t)

	require.NoError(t, setVariable(vars, []string{"settings", "transactionTracer", "captureMemcacheKeys"}, false))
	require.NoError(t, setVariable(vars, []string{"settings", "browserMonitoring", "distributedTracing", "corsEnabled"}, false))
	require.NoError(t, setVariable(vars, []string{"settings", "browserConfig", "apdexTarget"}, 0))
	require.NoError(t, setVariable(vars, []string{"settings", "alias"}, ""))

	body := nerdgraphVariablesJSON(t, vars)

	var decoded struct {
		Settings map[string]interface{} `json:"settings"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &decoded))

	tracer := decoded.Settings["transactionTracer"].(map[string]interface{})
	require.Equal(t, false, tracer["captureMemcacheKeys"])
	require.Equal(t, float64(0), decoded.Settings["browserConfig"].(map[string]interface{})["apdexTarget"])
	require.Equal(t, "", decoded.Settings["alias"])

	require.Contains(t, body, `"corsEnabled":false`)
	require.Contains(t, body, `"enabled":true`)
}

// A slice with omitempty is dropped when empty, so a list cannot be cleared; an explicit [] clears it.
func TestNerdgraphVariablesClearsList(t *testing.T) {
	input := nerdgraphVariablesWorkload{Name: "renamed", EntityGUIDs: []string{}}

	vars, err := nerdgraphVariables(map[string]interface{}{"guid": "MTIzNHxOUjF8V09SS0xPQUR8MQ", "workload": input})
	require.NoError(t, err)
	require.NotContains(t, nerdgraphVariablesJSON(t, vars), "entitySearchQueries")

	require.NoError(t, setVariable(vars, []string{"workload", "entitySearchQueries"}, []string{}))
	require.Contains(t, nerdgraphVariablesJSON(t, vars), `"entitySearchQueries":[]`)
}

// null clears a nullable value, which the typed input can only drop.
func TestNerdgraphVariablesSendsNull(t *testing.T) {
	indicator := nerdgraphVariablesIndicator{Name: "renamed"}

	vars, err := nerdgraphVariables(map[string]interface{}{"id": "sli-1", "indicator": indicator})
	require.NoError(t, err)
	require.NotContains(t, nerdgraphVariablesJSON(t, vars), "description")

	require.NoError(t, setVariable(vars, []string{"indicator", "description"}, nil))
	require.Contains(t, nerdgraphVariablesJSON(t, vars), `"description":null`)
}

// A struct value is always sent, so an update that changes only the name carries syncGroups as
// enabled false with null rules. deleteVariable takes it out.
func TestNerdgraphVariablesRemovesAlwaysSentStruct(t *testing.T) {
	entity := nerdgraphVariablesTeamSettings{Name: "renamed"}

	vars, err := nerdgraphVariables(map[string]interface{}{
		"id":       "MTIzNHxFTlRJVFl8VEVBTVN8MQ",
		"settings": entity,
	})
	require.NoError(t, err)

	require.JSONEq(t, `{
		"id": "MTIzNHxFTlRJVFl8VEVBTVN8MQ",
		"settings": {"name": "renamed", "syncGroups": {"enabled": false, "rules": null}}
	}`, nerdgraphVariablesJSON(t, vars))

	require.NoError(t, deleteVariable(vars, []string{"settings", "syncGroups"}))
	require.JSONEq(t, `{
		"id": "MTIzNHxFTlRJVFl8VEVBTVN8MQ",
		"settings": {"name": "renamed"}
	}`, nerdgraphVariablesJSON(t, vars))

	// A path that is not there is not an error.
	require.NoError(t, deleteVariable(vars, []string{"settings", "discovery", "tagKeys"}))
	require.NoError(t, deleteVariable(vars, []string{"settings", "tags", "7", "key"}))
}

// The typed input of a required struct is sent as it is; set its fields instead of deleting it.
func TestNerdgraphVariablesRequiredStructStays(t *testing.T) {
	indicator := struct {
		Objectives []nerdgraphVariablesObjective `json:"objectives,omitempty"`
	}{
		Objectives: []nerdgraphVariablesObjective{{Name: "renamed", Target: 99}},
	}

	vars, err := nerdgraphVariables(map[string]interface{}{"indicator": indicator})
	require.NoError(t, err)
	require.Contains(t, nerdgraphVariablesJSON(t, vars), `"timeWindow":{"rolling":{"count":0,"unit":""}}`)

	require.NoError(t, setVariable(vars, []string{"indicator", "objectives", "0", "timeWindow", "rolling", "count"}, 7))
	require.NoError(t, setVariable(vars, []string{"indicator", "objectives", "0", "timeWindow", "rolling", "unit"}, "DAY"))
	require.Contains(t, nerdgraphVariablesJSON(t, vars), `"timeWindow":{"rolling":{"count":7,"unit":"DAY"}}`)
}

// The variables copied from a generated method must be the ones its query text declares.
func TestNerdgraphVariablesMatchQuery(t *testing.T) {
	vars := map[string]interface{}{"guid": "g", "settings": map[string]interface{}{}}
	require.NoError(t, checkNerdgraphVariables(nerdgraphVariablesUpdateSettingsQuery, vars))

	require.NoError(t, checkNerdgraphVariables(nerdgraphVariablesUpdateIndicatorQuery, map[string]interface{}{
		"guid": "g", "id": "i", "indicator": map[string]interface{}{},
	}))

	// A variable the query declares that the copy lacks (a regeneration added it).
	err := checkNerdgraphVariables(nerdgraphVariablesUpdateSettingsQuery, map[string]interface{}{"guid": "g"})
	require.ErrorContains(t, err, "missing settings")

	// A variable the query no longer declares (a regeneration renamed it).
	err = checkNerdgraphVariables(nerdgraphVariablesUpdateSettingsQuery, map[string]interface{}{
		"guid": "g", "settings": 1, "input": 2,
	})
	require.ErrorContains(t, err, "undeclared input")

	require.Error(t, checkNerdgraphVariables("mutation($a: Int!) { x(a: $a) }", map[string]interface{}{}))
	require.NoError(t, checkNerdgraphVariables("mutation($a: Int!, $b: [String!]) { x(a: $a, b: $b) }", map[string]interface{}{"a": 1, "b": nil}))

	// An optional variable a generated method deleted because its argument was unset.
	require.NoError(t, checkNerdgraphVariables("query($a: Int!, $cursor: String) { x(a: $a, cursor: $cursor) }", map[string]interface{}{"a": 1}))
	require.ErrorContains(t, checkNerdgraphVariables("query($a: Int!, $cursor: String) { x(a: $a) }", map[string]interface{}{"cursor": "c"}), "missing a")
}

// A custom scalar that is a Go string goes out quoted; the explicit value goes out as a number.
func TestNerdgraphVariablesScalarJSONType(t *testing.T) {
	vars, err := nerdgraphVariables(map[string]interface{}{"tracer": nerdgraphVariablesTracer{TransactionThresholdValue: "5"}})
	require.NoError(t, err)
	require.JSONEq(t, `{"tracer":{"transactionThresholdValue":"5"}}`, nerdgraphVariablesJSON(t, vars))

	require.NoError(t, setVariable(vars, []string{"tracer", "transactionThresholdValue"}, 5))
	require.JSONEq(t, `{"tracer":{"transactionThresholdValue":5}}`, nerdgraphVariablesJSON(t, vars))
}

func TestNerdgraphVariablesKeepsLargeNumbers(t *testing.T) {
	vars, err := nerdgraphVariables(map[string]interface{}{"accountId": int64(9007199254740993)})
	require.NoError(t, err)
	require.Equal(t, `{"accountId":9007199254740993}`, nerdgraphVariablesJSON(t, vars))
}

func TestNerdgraphVariablesPathErrors(t *testing.T) {
	vars := map[string]interface{}{"a": "text", "list": []interface{}{map[string]interface{}{}}}

	require.Error(t, setVariable(vars, nil, true))
	require.Error(t, setVariable(vars, []string{"a", "b"}, true))
	require.Error(t, setVariable(vars, []string{"list", "3", "b"}, true))
	require.Error(t, setVariable(vars, []string{"list", "x"}, true))
	require.Error(t, setVariable(vars, []string{"missing", "0", "b"}, true), "a list is never created")
	require.Error(t, deleteVariable(vars, nil))
	require.Error(t, deleteVariable(vars, []string{"list", "0"}))

	require.NoError(t, setVariable(vars, []string{"list", "0", "b", "c"}, true))
	require.JSONEq(t, `{"a":"text","list":[{"b":{"c":true}}]}`, nerdgraphVariablesJSON(t, vars))
}

// nerdgraphVariablesResourceData builds a ResourceData whose raw configuration is the given value,
// the way the SDK hands it to Create and Update.
func nerdgraphVariablesResourceData(t *testing.T, config map[string]cty.Value) *schema.ResourceData {
	t.Helper()

	resource := &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name": {Type: schema.TypeString, Optional: true},
			"settings": {
				Type:     schema.TypeList,
				Optional: true,
				MaxItems: 1,
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"cors_enabled": {Type: schema.TypeBool, Optional: true},
					"origins":      {Type: schema.TypeList, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
				}},
			},
		},
	}

	resourceType := resource.CoreConfigSchema().ImpliedType()
	settingsType := resourceType.AttributeType("settings").ElementType()

	fill := func(objectType cty.Type, set map[string]cty.Value) cty.Value {
		values := map[string]cty.Value{}
		for name, attributeType := range objectType.AttributeTypes() {
			if value, ok := set[name]; ok {
				values[name] = value
			} else {
				values[name] = cty.NullVal(attributeType)
			}
		}
		return cty.ObjectVal(values)
	}

	// cty.EmptyObjectVal stands for no block at all: the SDK hands an omitted block over as an empty list.
	if settings, ok := config["settings"]; ok {
		if settings.Equals(cty.EmptyObjectVal).True() {
			config["settings"] = cty.ListValEmpty(settingsType)
		} else {
			config["settings"] = cty.ListVal([]cty.Value{fill(settingsType, settings.AsValueMap())})
		}
	}
	value := fill(resourceType, config)

	state, err := resource.ShimInstanceStateFromValue(value)
	require.NoError(t, err)
	state.RawConfig = value

	return resource.Data(state)
}

// rawConfigValueSet tells "set to false or empty" from "not set", also inside a block.
func TestNerdgraphVariablesRawConfigValueSet(t *testing.T) {
	d := nerdgraphVariablesResourceData(t, map[string]cty.Value{
		"settings": cty.ObjectVal(map[string]cty.Value{
			"cors_enabled": cty.False,
			"origins":      cty.ListValEmpty(cty.String),
		}),
	})

	require.True(t, rawConfigValueSet(d, "settings"))
	require.True(t, rawConfigValueSet(d, "settings", "0", "cors_enabled"), "explicit false is set")
	require.True(t, rawConfigValueSet(d, "settings", "0", "origins"), "explicit [] is set")
	require.False(t, rawConfigValueSet(d, "name"), "omitted argument")
	require.False(t, rawConfigValueSet(d, "settings", "1", "cors_enabled"), "no such list item")
	require.False(t, rawConfigValueSet(d, "settings", "0", "missing"), "no such attribute")
	require.False(t, rawConfigValueSet(d, "name", "0"), "a string has no children")

	d = nerdgraphVariablesResourceData(t, map[string]cty.Value{"name": cty.StringVal("x")})
	require.True(t, rawConfigValueSet(d, "name"))
	require.False(t, rawConfigValueSet(d, "settings"), "block with a null value")

	d = nerdgraphVariablesResourceData(t, map[string]cty.Value{"settings": cty.EmptyObjectVal})
	require.False(t, rawConfigValueSet(d, "settings"), "omitted block is an empty list")
	require.False(t, rawConfigValueSet(d, "settings", "0", "cors_enabled"), "attribute of an omitted block")

	d = nerdgraphVariablesResourceData(t, map[string]cty.Value{
		"settings": cty.ObjectVal(map[string]cty.Value{"cors_enabled": cty.True}),
	})
	require.True(t, rawConfigValueSet(d, "settings", "0", "cors_enabled"))
	require.False(t, rawConfigValueSet(d, "settings", "0", "origins"), "omitted attribute in a set block")
}

// Without a raw configuration (import, destroy) nothing counts as set.
func TestNerdgraphVariablesRawConfigValueSetWithoutRawConfig(t *testing.T) {
	d := schema.TestResourceDataRaw(t, map[string]*schema.Schema{
		"name": {Type: schema.TypeString, Optional: true},
	}, map[string]interface{}{"name": "x"})

	require.False(t, rawConfigValueSet(d, "name"))
}
