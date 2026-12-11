//go:build unit

package newrelic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-cty/cty"
	ctyjson "github.com/hashicorp/go-cty/cty/json"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/newrelic/newrelic-client-go/v2/pkg/alerts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// queueDepthConfig is a condition without a template.
const queueDepthConfig = `
resource "newrelic_nrql_alert_condition" "queue_depth" {
  policy_id = 7654321
  name      = "Queue depth"

  nrql {
    query = "SELECT max(queueDepth) FROM QueueSample FACET queueName"
  }

  critical {
    operator              = "above"
    threshold             = 1000
    threshold_duration    = 300
    threshold_occurrences = "all"
  }
}
`

func TestUnitNrqlAlertConditionWithoutTemplateUnchanged(t *testing.T) {
	fake := newFakeUnifiedNerdGraph(t)
	const name = "newrelic_nrql_alert_condition.queue_depth"

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: queueDepthConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", "7654321:778"),
					resource.TestCheckResourceAttr(name, "type", "static"),
					resource.TestCheckResourceAttr(name, "violation_time_limit_seconds", "259200"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold", "1000"),
					resource.TestCheckNoResourceAttr(name, "template.0.id"),
				),
			},
		},
	})

	assert.Contains(t, fake.operations(), "nrqlCreate")
	assert.Contains(t, fake.operations(), "delete")
}

func TestUnitNrqlAlertConditionWithoutTemplateClearsRemovedAttributes(t *testing.T) {
	fake := newFakeUnifiedNerdGraph(t)
	const name = "newrelic_nrql_alert_condition.queue_depth"
	const withDescriptionAndWarning = `
resource "newrelic_nrql_alert_condition" "queue_depth" {
  policy_id   = 7654321
  name        = "Queue depth"
  description = "Queue depth is high"

  nrql {
    query = "SELECT max(queueDepth) FROM QueueSample FACET queueName"
  }

  critical {
    operator              = "above"
    threshold             = 1000
    threshold_duration    = 300
    threshold_occurrences = "all"
  }

  warning {
    operator              = "above"
    threshold             = 500
    threshold_duration    = 300
    threshold_occurrences = "all"
  }
}
`

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: withDescriptionAndWarning,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "description", "Queue depth is high"),
					resource.TestCheckResourceAttr(name, "warning.0.threshold", "500"),
				),
			},
			{
				// Removing description and the warning block plans clearing them.
				Config:             queueDepthConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: queueDepthConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "description", ""),
					resource.TestCheckResourceAttr(name, "warning.#", "0"),
				),
			},
		},
	})

	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.Len(t, fake.nrqlCreates, 1)
	assert.Equal(t, "Queue depth is high", fake.nrqlCreates[0]["description"])
	require.Len(t, fake.nrqlUpdates, 1)
	update := fake.nrqlUpdates[0]
	assert.Empty(t, update["description"], "the update sends no description")
	terms, _ := update["terms"].([]interface{})
	require.Len(t, terms, 1, "the update sends only the critical term")
	assert.Equal(t, "CRITICAL", terms[0].(map[string]interface{})["priority"])
}

func TestUnitNrqlAlertConditionTemplateValidation(t *testing.T) {
	fake := newFakeUnifiedNerdGraph(t)

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: `
resource "newrelic_nrql_alert_condition" "cpu" {
  policy_id   = 7654321
  fill_option = "static"
  template {
    id      = "411"
    version = 2
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`fill_option can't be set on a condition created from a template`),
			},
			{
				Config: `
resource "newrelic_nrql_alert_condition" "cpu" {
  policy_id   = 7654321
  runbook_url = "https://example.com"
  template {
    id      = "411"
    version = 2
  }
  nrql {
    query           = "SELECT 1"
    data_account_id = 1
  }
  warning {
    operator = "above"
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`runbook_url can't be set on a condition created from a template[\s\S]*nrql.data_account_id can't be set[\s\S]*warning.operator can't be set`),
			},
			{
				Config: `
resource "newrelic_nrql_alert_condition" "cpu" {
  policy_id = 7654321
  name      = "Queue depth"
  nrql {
    query = "SELECT max(queueDepth) FROM QueueSample"
  }
  critical {
    threshold = 1000
    threshold_generation {
      multiplier = 2
    }
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`critical.threshold_generation requires template`),
			},
			{
				Config: `
resource "newrelic_nrql_alert_condition" "cpu" {
  policy_id = 7654321
  nrql {
    query = "SELECT max(queueDepth) FROM QueueSample"
  }
  critical {
    threshold = 1000
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`name is required for a condition without a template`),
			},
			{
				Config: `
resource "newrelic_nrql_alert_condition" "cpu" {
  policy_id = 7654321
  template {
    id      = "411"
    version = 2
  }
  critical {
    threshold_generation {
      threshold_scope = ["tags.environment"]
    }
    user_defined_threshold {
      threshold = 98
      facet {
        name  = "entityName"
        value = "db-01"
      }
    }
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`critical.user_defined_threshold.0 must name exactly the threshold_scope attributes \(tags.environment\)`),
			},
		},
	})
	assert.Empty(t, fake.operations(), "plan-time validation doesn't call NerdGraph")
}

// TestUnitNrqlAlertConditionTemplateLeftOutAttributesDontPlan seeds a condition with a template in state
// through import, with the importer wrapped to set the template block. The plan for a configuration that leaves out everything the template supplies, nrql and the
// term blocks included, is empty.
func TestUnitNrqlAlertConditionTemplateLeftOutAttributesDontPlan(t *testing.T) {
	fake := newFakeUnifiedNerdGraph(t)
	fake.applyNrqlConditionInput(map[string]interface{}{
		"terms": []interface{}{map[string]interface{}{
			"operator": "ABOVE", "priority": "CRITICAL", "threshold": 90, "thresholdDuration": 300,
			"thresholdOccurrences": "ALL", "disableHealthStatusReporting": false, "disableEventCreation": false,
		}},
	})

	provider := Provider()
	r := provider.ResourcesMap["newrelic_nrql_alert_condition"]
	importState := r.Importer.StateContext
	r.Importer.StateContext = func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
		imported, err := importState(ctx, d, meta)
		for _, i := range imported {
			if setErr := i.Set("template", []interface{}{map[string]interface{}{"id": "411", "version": 2}}); setErr != nil {
				return nil, setErr
			}
		}
		return imported, err
	}

	const config = `
resource "newrelic_nrql_alert_condition" "cpu" {
  policy_id = 7654321
  template {
    id      = "411"
    version = 2
  }
}
`
	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": provider},
		Steps: []resource.TestStep{
			{
				Config:             config,
				ResourceName:       "newrelic_nrql_alert_condition.cpu",
				ImportState:        true,
				ImportStateId:      "7654321:778:static",
				ImportStatePersist: true,
			},
			{
				Config:   config,
				PlanOnly: true,
			},
		},
	})
}

// cpuAgentTemplate is the data source the conditions with a template use.
var cpuAgentTemplate = fmt.Sprintf(templateDataSourceConfig, "infrastructure_agent")

// perHostConfig is a condition from the template, per host, with a fixed threshold for one host.
var perHostConfig = cpuAgentTemplate + `
resource "newrelic_nrql_alert_condition" "cpu" {
  account_id = 1234567
  policy_id  = 7654321
  name       = "CPU usage (%)"

  template {
    id      = data.newrelic_nrql_alert_condition_template.cpu_agent.id
    version = 2
  }

  critical {
    user_defined_threshold {
      threshold = 98
      facet {
        name  = "entityName"
        value = "db-01"
      }
    }
  }
}
`

// scopedConfig is a condition from the template whose thresholds are generated per environment, with a
// fixed threshold for one environment.
var scopedConfig = cpuAgentTemplate + `
resource "newrelic_nrql_alert_condition" "cpu_by_environment" {
  account_id = 1234567
  policy_id  = 7654321
  name       = "CPU usage (%)"

  template {
    id      = data.newrelic_nrql_alert_condition_template.cpu_agent.id
    version = 2
  }

  nrql {
    query = "SELECT max(cpuPercent) AS 'CPU usage (%)' FROM SystemSample FACET entityName AS 'entityName', ` + "`tags.environment`" + `"
  }

  critical {
    threshold_generation {
      threshold_scope = ["tags.environment"]
    }

    user_defined_threshold {
      threshold = 98
      facet {
        name  = "tags.environment"
        value = "staging"
      }
    }
  }
}
`

// customizedConfig is a condition from the template that changes its query, settings, term and threshold
// generation.
var customizedConfig = cpuAgentTemplate + `
resource "newrelic_nrql_alert_condition" "cpu_production" {
  account_id     = 1234567
  policy_id      = 7654321
  name           = "CPU usage (%) (production)"
  description    = "CPU usage of production hosts, with thresholds generated per host."
  title_template = "{{conditionName}} on a production host"

  template {
    id      = data.newrelic_nrql_alert_condition_template.cpu_agent.id
    version = 2
  }

  nrql {
    query = "SELECT max(cpuPercent) AS 'CPU usage (%)' FROM SystemSample WHERE ` + "`tags.environment`" + ` = 'production' FACET entityName AS 'entityName'"
  }
  aggregation_window = 120

  critical {
    threshold_duration = 600

    threshold_generation {
      multiplier = 1
      min_value  = 50
      max_value  = 95
    }

    user_defined_threshold {
      threshold = 90
      facet {
        name  = "entityName"
        value = "web-01"
      }
    }
  }
}
`

// The alertsConditionCreate variables for perHostConfig, scopedConfig and customizedConfig.
const (
	perHostCreateVariables = `{
  "accountId": 1234567,
  "policyId": "7654321",
  "template": {
    "id": "411",
    "version": 2
  },
  "condition": {
    "name": "CPU usage (%)",
    "terms": {
      "staticTerms": [
        {
          "priority": "CRITICAL",
          "userDefinedThresholds": [
            {
              "facets": [
                {
                  "name": "entityName",
                  "value": "db-01"
                }
              ],
              "threshold": 98.0
            }
          ]
        }
      ]
    }
  }
}`
	scopedCreateVariables = `{
  "accountId": 1234567,
  "policyId": "7654321",
  "template": {
    "id": "411",
    "version": 2
  },
  "condition": {
    "name": "CPU usage (%)",
    "data": {
      "nrql": {
        "query": "SELECT max(cpuPercent) AS 'CPU usage (%)' FROM SystemSample FACET entityName AS 'entityName', ` + "`tags.environment`" + `"
      }
    },
    "terms": {
      "staticTerms": [
        {
          "priority": "CRITICAL",
          "thresholdGeneration": {
            "thresholdScope": [
              "tags.environment"
            ]
          },
          "userDefinedThresholds": [
            {
              "facets": [
                {
                  "name": "tags.environment",
                  "value": "staging"
                }
              ],
              "threshold": 98.0
            }
          ]
        }
      ]
    }
  }
}`
	customizedCreateVariables = `{
  "accountId": 1234567,
  "policyId": "7654321",
  "template": {
    "id": "411",
    "version": 2
  },
  "condition": {
    "name": "CPU usage (%) (production)",
    "description": "CPU usage of production hosts, with thresholds generated per host.",
    "data": {
      "nrql": {
        "query": "SELECT max(cpuPercent) AS 'CPU usage (%)' FROM SystemSample WHERE ` + "`tags.environment`" + ` = 'production' FACET entityName AS 'entityName'",
        "window": {
          "size": 120
        }
      }
    },
    "terms": {
      "staticTerms": [
        {
          "priority": "CRITICAL",
          "thresholdDuration": 600,
          "thresholdGeneration": {
            "multiplier": 1.0,
            "minValue": 50.0,
            "maxValue": 95.0
          },
          "userDefinedThresholds": [
            {
              "facets": [
                {
                  "name": "entityName",
                  "value": "web-01"
                }
              ],
              "threshold": 90.0
            }
          ]
        }
      ]
    },
    "alerts": {
      "titleTemplate": "{{conditionName}} on a production host"
    }
  }
}`
)

// replacementPlan matches the error a PlanOnly step returns for a plan that replaces the condition.
// The SDK's helper/resource has no plan checks; the plan's text is in the error.
var replacementPlan = regexp.MustCompile(`newrelic_nrql_alert_condition\.\w+ must be replaced[\s\S]*Plan: 1 to add, 0 to change, 1 to destroy`)

// assertCreateVariables checks that the fake's ith alertsConditionCreate had the variables in want, JSON.
func assertCreateVariables(t *testing.T, fake *fakeUnifiedNerdGraph, i int, want string) {
	t.Helper()
	var expected map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(want), &expected))
	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.Greater(t, len(fake.conditionCreates), i)
	assert.Equal(t, expected, fake.conditionCreates[i])
}

func TestUnitNrqlAlertConditionFromTemplate(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	const name = "newrelic_nrql_alert_condition.cpu"

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: perHostConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", "7654321:48213377"),
					resource.TestCheckResourceAttr(name, "name", "CPU usage (%)"),
					resource.TestCheckResourceAttr(name, "template.0.id", "411"),
					resource.TestCheckResourceAttr(name, "template.0.version", "2"),
					resource.TestCheckResourceAttr(name, "nrql.0.query", fakeTemplateQuery),
					resource.TestCheckResourceAttr(name, "aggregation_window", "60"),
					resource.TestCheckResourceAttr(name, "critical.0.operator", "above"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold", "0"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold_duration", "300"),
					resource.TestCheckResourceAttr(name, "critical.0.user_defined_threshold.0.threshold", "98"),
					resource.TestCheckResourceAttr(name, "critical.0.user_defined_threshold.0.facet.0.name", "entityName"),
					resource.TestCheckResourceAttr(name, "critical.0.user_defined_threshold.0.facet.0.value", "db-01"),
					func(*terraform.State) error {
						// Check runs right after apply, before the test framework's refresh.
						assert.Equal(t, 3, fake.opCount("conditionRequest"), "create polls until the request has SUCCEEDED")
						fake.mu.Lock()
						defer fake.mu.Unlock()
						assert.Equal(t, []string{fakeRequestID, fakeRequestID, fakeRequestID}, fake.requestIDs)
						return nil
					},
				),
			},
			{
				// A refresh then a plan: Read keeps the template and the term's user-defined threshold.
				Config:   perHostConfig,
				PlanOnly: true,
			},
		},
	})

	assertCreateVariables(t, fake, 0, perHostCreateVariables)
	assert.Equal(t, 1, fake.opCount("conditionCreate"))
	assert.Equal(t, 3, fake.opCount("conditionRequest"), "only create polls the request")
}

// TestUnitNrqlAlertConditionFromTemplateWarningTerm creates a condition from a template with a warning
// term, from a configuration without a warning block. Read stores the template's warning term as separate
// keys (warning.#, warning.0.threshold, ...), and the block's suppress function has to suppress each of
// them for the plan after apply to be empty.
func TestUnitNrqlAlertConditionFromTemplateWarningTerm(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	fake.templateWarningTerm = true
	const name = "newrelic_nrql_alert_condition.cpu"
	longerWarning := strings.Replace(perHostConfig, "  critical {\n",
		"  warning {\n    threshold_duration = 900\n  }\n\n  critical {\n", 1)

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: perHostConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "critical.#", "1"),
					resource.TestCheckResourceAttr(name, "warning.#", "1"),
					resource.TestCheckResourceAttr(name, "warning.0.operator", "above"),
					resource.TestCheckResourceAttr(name, "warning.0.threshold", "0"),
					resource.TestCheckResourceAttr(name, "warning.0.threshold_duration", "600"),
					resource.TestCheckResourceAttr(name, "warning.0.threshold_occurrences", "at_least_once"),
				),
			},
			{
				// A refresh then a plan: none of the warning term's keys diff.
				Config:   perHostConfig,
				PlanOnly: true,
			},
			{
				// Once the configuration has the warning block, its attributes diff again.
				Config:      longerWarning,
				PlanOnly:    true,
				ExpectError: replacementPlan,
			},
			{
				Config: longerWarning,
				Check:  resource.TestCheckResourceAttr(name, "warning.0.threshold_duration", "900"),
			},
			{
				Config:   longerWarning,
				PlanOnly: true,
			},
		},
	})

	// The template's warning term isn't sent; only the configuration's changes are.
	assertCreateVariables(t, fake, 0, perHostCreateVariables)
	assertCreateVariables(t, fake, 1, strings.Replace(perHostCreateVariables, "        }\n      ]\n    }\n  }\n}",
		`        },
        {
          "priority": "WARNING",
          "thresholdDuration": 900
        }
      ]
    }
  }
}`, 1))
}

func TestUnitNrqlAlertConditionFromTemplateScoped(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	const name = "newrelic_nrql_alert_condition.cpu_by_environment"

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: scopedConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", "7654321:48213377"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold_generation.0.threshold_scope.0", "tags.environment"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold_generation.0.multiplier", ""),
					resource.TestCheckResourceAttr(name, "critical.0.user_defined_threshold.0.facet.0.value", "staging"),
				),
			},
		},
	})

	assertCreateVariables(t, fake, 0, scopedCreateVariables)
}

func TestUnitNrqlAlertConditionFromTemplateCustomized(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	const name = "newrelic_nrql_alert_condition.cpu_production"

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: customizedConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "description", "CPU usage of production hosts, with thresholds generated per host."),
					resource.TestCheckResourceAttr(name, "title_template", "{{conditionName}} on a production host"),
					resource.TestCheckResourceAttr(name, "aggregation_window", "120"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold_duration", "600"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold_generation.0.multiplier", "1"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold_generation.0.min_value", "50"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold_generation.0.max_value", "95"),
					resource.TestCheckResourceAttr(name, "critical.0.user_defined_threshold.0.threshold", "90"),
				),
			},
		},
	})

	assertCreateVariables(t, fake, 0, customizedCreateVariables)
}

func TestUnitNrqlAlertConditionFromTemplateFailed(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	fake.requestStatuses = []string{"IN_PROGRESS", "FAILED"}
	fake.requestFailError = map[string]interface{}{
		"code":    "INTERNAL_ERROR",
		"message": "Error generating thresholds",
	}

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config:      perHostConfig,
				ExpectError: regexp.MustCompile(`failed: INTERNAL_ERROR: Error generating thresholds`),
			},
		},
	})

	assert.Equal(t, 1, fake.opCount("conditionCreate"))
	assert.Equal(t, 2, fake.opCount("conditionRequest"))
	assert.Zero(t, fake.opCount("nrqlRead"), "a failed request has no condition to read")
	assert.Zero(t, fake.opCount("delete"), "nothing was saved to state, so nothing is destroyed")
}

func TestUnitNrqlAlertConditionFromTemplateTimedOut(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	fake.requestStatuses = []string{"IN_PROGRESS"}
	config := strings.Replace(perHostConfig, "  critical {\n", "  timeouts {\n    create = \"50ms\"\n  }\n\n  critical {\n", 1)

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config:      config,
				ExpectError: regexp.MustCompile(`timed out after 50ms[\s\S]*` + fakeRequestID + `[\s\S]*may still complete`),
			},
		},
	})

	assert.Zero(t, fake.opCount("nrqlRead"))
	assert.Zero(t, fake.opCount("delete"), "nothing was saved to state, so nothing is destroyed")
}

func TestUnitNrqlAlertConditionFromTemplateRetriesReadAfterComplete(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	// The condition isn't readable for the first reads after the request completes.
	fake.nrqlReadsNotFound = 2

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: perHostConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("newrelic_nrql_alert_condition.cpu", "id", "7654321:48213377"),
					func(*terraform.State) error {
						assert.GreaterOrEqual(t, fake.opCount("nrqlRead"), 3, "create reads again until the condition is found")
						return nil
					},
				),
			},
		},
	})

	assert.Equal(t, 1, fake.opCount("conditionCreate"))
}

func TestUnitNrqlAlertConditionFromTemplatePollError(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	fake.requestPollError = "Access denied"

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: perHostConfig,
				ExpectError: regexp.MustCompile(
					`polling request ` + fakeRequestID + `[\s\S]*Access denied[\s\S]*may still complete`,
				),
			},
		},
	})

	assert.Zero(t, fake.opCount("nrqlRead"))
	assert.Zero(t, fake.opCount("delete"), "nothing was saved to state, so nothing is destroyed")
}

func TestNrqlConditionCreateReadTimeoutFor(t *testing.T) {
	r := resourceNewRelicNrqlAlertCondition()
	assert.Equal(t, nrqlConditionCreateReadTimeout, nrqlConditionCreateReadTimeoutFor(r.Data(nil)),
		"without a configured create timeout, a condition without a template waits 30 seconds to be readable")

	configured := 5 * time.Minute
	r.Timeouts = &schema.ResourceTimeout{Create: &configured}
	assert.Equal(t, configured, nrqlConditionCreateReadTimeoutFor(r.Data(nil)),
		"a configured create timeout bounds the wait, as before templates")
}

func TestUnitNrqlAlertConditionFromTemplateReplacesOnChange(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	const name = "newrelic_nrql_alert_condition.cpu"
	described := strings.Replace(perHostConfig, `  name       = "CPU usage (%)"`,
		`  name       = "CPU usage (%)"`+"\n"+`  description = "CPU usage per host"`, 1)
	longerDuration := strings.Replace(described, "  critical {\n", "  critical {\n    threshold_duration = 600\n", 1)
	multiplied := strings.Replace(described, "  critical {\n", "  critical {\n    threshold_generation {\n      multiplier = 2\n    }\n", 1)

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: perHostConfig,
				Check:  resource.TestCheckResourceAttr(name, "id", "7654321:48213377"),
			},
			{
				Config:      described,
				PlanOnly:    true,
				ExpectError: replacementPlan,
			},
			{
				Config: described,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", "7654321:48213378"),
					resource.TestCheckResourceAttr(name, "description", "CPU usage per host"),
					func(*terraform.State) error {
						assert.Equal(t, []string{"conditionCreate", "delete", "conditionCreate"}, opsAmong(fake.operations(),
							"conditionCreate", "delete", "nrqlUpdate"), "the condition is destroyed, then created again")
						return nil
					},
				),
			},
			{
				// A changed term attribute replaces the condition too.
				Config:      longerDuration,
				PlanOnly:    true,
				ExpectError: replacementPlan,
			},
			{
				Config:      multiplied,
				PlanOnly:    true,
				ExpectError: replacementPlan,
			},
			{
				// A refresh then a plan with the applied configuration is empty.
				Config:   described,
				PlanOnly: true,
			},
			{
				// Known gap: removing an applied override is suppressed like any attribute the template
				// supplies, so it plans no change and the condition keeps the old value.
				Config:   perHostConfig,
				PlanOnly: true,
			},
		},
	})

	assertCreateVariables(t, fake, 1, strings.Replace(perHostCreateVariables, `"name": "CPU usage (%)",`,
		`"name": "CPU usage (%)", "description": "CPU usage per host",`, 1))
}

func TestUnitNrqlAlertConditionFromTemplateWithoutTermBlock(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	block := `  critical {
    user_defined_threshold {
      threshold = 98
      facet {
        name  = "entityName"
        value = "db-01"
      }
    }
  }
`
	require.Contains(t, perHostConfig, block)
	noTerms := strings.Replace(perHostConfig, block, "", 1)

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{Config: noTerms},
		},
	})

	// The template's terms stand.
	assertCreateVariables(t, fake, 0, `{
  "accountId": 1234567,
  "policyId": "7654321",
  "template": {"id": "411", "version": 2},
  "condition": {"name": "CPU usage (%)"}
}`)
}

func TestUnitNrqlAlertConditionFromTemplateZeroGenerationSetting(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	const name = "newrelic_nrql_alert_condition.cpu"
	zeroMin := strings.Replace(perHostConfig, "  critical {\n", "  critical {\n    threshold_generation {\n      min_value = 0\n    }\n", 1)
	notANumber := strings.Replace(zeroMin, "min_value = 0", `min_value = "lots"`, 1)

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{Config: perHostConfig},
			{
				// Adding a 0 replaces the condition, as any other value does.
				Config:      zeroMin,
				PlanOnly:    true,
				ExpectError: replacementPlan,
			},
			{
				Config: zeroMin,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "critical.0.threshold_generation.0.min_value", "0"),
					resource.TestCheckResourceAttr(name, "critical.0.threshold_generation.0.max_value", ""),
					func(*terraform.State) error {
						fake.mu.Lock()
						defer fake.mu.Unlock()
						require.Len(t, fake.conditionCreates, 2)
						term := fake.conditionCreates[1]["condition"].(map[string]interface{})["terms"].(map[string]interface{})["staticTerms"].([]interface{})[0]
						assert.Equal(t, map[string]interface{}{"minValue": 0.0}, term.(map[string]interface{})["thresholdGeneration"],
							"the 0 is sent, and the settings left out aren't")
						return nil
					},
				),
			},
			{
				Config:   zeroMin,
				PlanOnly: true,
			},
			{
				Config:      notANumber,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`min_value must be a number, got "lots"`),
			},
			{
				// Removing the 0 replaces the condition too.
				Config:      perHostConfig,
				PlanOnly:    true,
				ExpectError: replacementPlan,
			},
		},
	})
}

// opsAmong returns the operations in ops that are among want, in order.
func opsAmong(ops []string, want ...string) []string {
	var out []string
	for _, op := range ops {
		if contains(want, op) {
			out = append(out, op)
		}
	}
	return out
}

// TestUnitNrqlAlertConditionFromTemplateImport imports a condition created from the template. nrqlCondition
// doesn't return the template, so import leaves it empty, and a plan with the template configuration
// replaces the condition.
func TestUnitNrqlAlertConditionFromTemplateImport(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	fake.applyTemplateConditionInput(map[string]interface{}{"name": "CPU usage (%)"})
	const name = "newrelic_nrql_alert_condition.cpu"

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config:             perHostConfig,
				ResourceName:       name,
				ImportState:        true,
				ImportStateId:      "7654321:48213377:static",
				ImportStatePersist: true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					require.Len(t, states, 1)
					attributes := states[0].Attributes
					assert.Equal(t, "7654321:48213377", states[0].ID)
					assert.Equal(t, "CPU usage (%)", attributes["name"])
					for _, k := range []string{"template.#", "critical.0.threshold_generation.#", "critical.0.user_defined_threshold.#"} {
						assert.Contains(t, []string{"", "0"}, attributes[k], "import leaves %s empty", k)
					}
					return nil
				},
			},
			{
				Config:      perHostConfig,
				PlanOnly:    true,
				ExpectError: replacementPlan,
			},
		},
	})

	assert.Zero(t, fake.opCount("conditionCreate"))
}

func TestRawConfigValue(t *testing.T) {
	t.Parallel()
	config := cty.ObjectVal(map[string]cty.Value{
		"name": cty.StringVal("cpu"),
		"critical": cty.ListVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{
			"operator":  cty.NullVal(cty.String),
			"threshold": cty.NumberFloatVal(90),
		})}),
	})

	assert.Equal(t, cty.StringVal("cpu"), rawConfigValue(config, "name"))
	assert.Equal(t, cty.NumberFloatVal(90), rawConfigValue(config, "critical.0.threshold"))
	assert.True(t, rawConfigValue(config, "critical.0.operator").IsNull())
	assert.True(t, rawConfigValue(config, "critical.1.threshold").IsNull(), "an index past the list's end")
	assert.True(t, rawConfigValue(config, "warning.0.threshold").IsNull(), "an attribute the object doesn't have")
	assert.True(t, rawConfigValue(cty.NullVal(cty.DynamicPseudoType), "name").IsNull())
	assert.Equal(t, 1, rawConfigValue(config, "critical.#").LengthInt())

	withEmptyBlocks := cty.ObjectVal(map[string]cty.Value{
		"nrql":       cty.ListValEmpty(cty.Object(map[string]cty.Type{"query": cty.String})),
		"prediction": cty.SetValEmpty(cty.Object(map[string]cty.Type{"predict_by": cty.Number})),
	})
	assert.True(t, rawConfigValue(withEmptyBlocks, "nrql.#").IsNull(), "Terraform sends a list block that's left out as an empty list")
	assert.True(t, rawConfigValue(withEmptyBlocks, "prediction.#").IsNull(), "and a set block as an empty set")
}

func termConfig(attrs map[string]cty.Value) cty.Value {
	return cty.ListVal([]cty.Value{cty.ObjectVal(attrs)})
}

func TestValidateNrqlConditionWithoutTemplate(t *testing.T) {
	t.Parallel()
	nrql := cty.ListVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{"query": cty.StringVal("SELECT 1")})})

	valid := cty.ObjectVal(map[string]cty.Value{
		"name":     cty.StringVal("cpu"),
		"nrql":     nrql,
		"critical": termConfig(map[string]cty.Value{"threshold": cty.NumberFloatVal(90)}),
	})
	assert.Empty(t, validateNrqlConditionWithoutTemplate(valid))

	missing := cty.ObjectVal(map[string]cty.Value{
		"name":     cty.NullVal(cty.String),
		"nrql":     cty.ListValEmpty(nrql.Type().ElementType()),
		"critical": termConfig(map[string]cty.Value{"threshold": cty.NullVal(cty.Number)}),
	})
	assert.ElementsMatch(t, []string{
		"name is required for a condition without a template",
		"nrql is required for a condition without a template",
		"critical.threshold is required for a condition without a template",
	}, errorStrings(validateNrqlConditionWithoutTemplate(missing)))

	templateOnly := cty.ObjectVal(map[string]cty.Value{
		"name": cty.StringVal("cpu"),
		"nrql": nrql,
		"warning": termConfig(map[string]cty.Value{
			"threshold": cty.NumberFloatVal(80),
			"threshold_generation": cty.ListVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{
				"multiplier": cty.NumberFloatVal(1),
			})}),
		}),
	})
	assert.ElementsMatch(t, []string{
		"warning.threshold_generation requires template",
	}, errorStrings(validateNrqlConditionWithoutTemplate(templateOnly)))

	unknownName := cty.ObjectVal(map[string]cty.Value{
		"name":     cty.UnknownVal(cty.String),
		"nrql":     nrql,
		"critical": termConfig(map[string]cty.Value{"threshold": cty.NumberFloatVal(90)}),
	})
	assert.Empty(t, validateNrqlConditionWithoutTemplate(unknownName), "an unknown value isn't missing")
}

func TestConfiguredAttributes(t *testing.T) {
	t.Parallel()
	config := cty.ObjectVal(map[string]cty.Value{
		"name":        cty.StringVal("cpu"),
		"description": cty.NullVal(cty.String),
		"critical":    termConfig(map[string]cty.Value{"threshold": cty.NumberFloatVal(90)}),
		"warning":     cty.ListValEmpty(termConfig(map[string]cty.Value{"threshold": cty.NumberFloatVal(1)}).Type().ElementType()),
	})

	assert.Equal(t, []string{"critical", "name"}, configuredAttributes(config, resourceNewRelicNrqlAlertCondition().Schema))
}

// assertNotComputed checks that s, and every attribute nested in it, isn't Computed.
func assertNotComputed(t *testing.T, key string, s *schema.Schema) {
	t.Helper()
	assert.False(t, s.Computed, "%s isn't Computed", key)
	if r, ok := s.Elem.(*schema.Resource); ok {
		for k, nested := range r.Schema {
			assertNotComputed(t, key+"."+k, nested)
		}
	}
}

func TestNrqlAlertConditionTemplateSchema(t *testing.T) {
	t.Parallel()
	r := resourceNewRelicNrqlAlertCondition()
	s := r.Schema

	assertNotComputed(t, "template", s["template"])
	assert.True(t, s["template"].Optional && s["template"].ForceNew)

	for _, k := range requiredWithoutTemplateAttributes {
		assert.True(t, s[k].Optional && !s[k].Required, "%s can come from a template", k)
	}
	for _, k := range append(append([]string{}, requiredWithoutTemplateAttributes...), templateOptionalAttributes...) {
		// aggregation_window was already Computed on main.
		if k != "aggregation_window" && k != "nrql" {
			assertNotComputed(t, k, s[k])
		}
		assert.NotNil(t, s[k].DiffSuppressFunc, "%s is suppressed when a template supplies it", k)
	}
	assert.False(t, s["nrql"].Computed, "nrql isn't Computed")
	assert.Equal(t, "static", s["type"].Default, "type keeps its default")
	assert.Equal(t, true, s["enabled"].Default, "enabled keeps its default")
	assert.Equal(t, violationTimeLimitSecondsDefault, s["violation_time_limit_seconds"].Default)

	for _, priority := range templatePriorities {
		term := s[priority].Elem.(*schema.Resource).Schema
		assertNotComputed(t, priority, s[priority])
		assert.True(t, term["threshold"].Optional && !term["threshold"].Required, "%s.threshold can come from a template", priority)
		assert.Equal(t, "equals", term["operator"].Default, "%s.operator keeps its default", priority)
		for _, k := range append(append([]string{}, requiredWithoutTemplateTermAttributes...), templateOptionalTermAttributes...) {
			assert.NotNil(t, term[k].DiffSuppressFunc, "%s.%s is suppressed when a template supplies it", priority, k)
		}
		for _, k := range []string{"threshold_generation", "user_defined_threshold"} {
			assert.Contains(t, term, k)
			assert.True(t, term[k].Optional, "%s.%s is Optional", priority, k)
		}
	}

	deprecatedThreshold := s["term"].Elem.(*schema.Resource).Schema["threshold"]
	assert.True(t, deprecatedThreshold.Required && !deprecatedThreshold.Optional, "term.threshold is required")

	assert.Equal(t, 10*time.Minute, *r.Timeouts.Create)
}

// nrqlConditionDiff plans the resource from a flatmap state and a JSON configuration, as the plugin SDK's
// PlanResourceChange does: the configuration is also the raw configuration DiffSuppressFuncs and
// CustomizeDiff see.
func nrqlConditionDiff(t *testing.T, id string, state map[string]string, config map[string]interface{}) *terraform.InstanceDiff {
	t.Helper()
	r := resourceNewRelicNrqlAlertCondition()
	b, err := json.Marshal(config)
	require.NoError(t, err)
	raw, err := ctyjson.Unmarshal(b, r.CoreConfigSchema().ImpliedType())
	require.NoError(t, err)
	raw = withEmptyAbsentBlocks(raw, r.Schema)

	diff, err := r.SimpleDiff(context.Background(),
		&terraform.InstanceState{ID: id, Attributes: state, RawConfig: raw},
		terraform.NewResourceConfigShimmed(raw, r.CoreConfigSchema()), nil)
	require.NoError(t, err)
	return diff
}

// withEmptyAbsentBlocks sets each list or set block the configuration leaves out to an empty
// collection, as Terraform core sends it, at every level.
func withEmptyAbsentBlocks(v cty.Value, s map[string]*schema.Schema) cty.Value {
	if v.IsNull() || !v.IsKnown() {
		return v
	}
	attrs := v.AsValueMap()
	for k, attrSchema := range s {
		block, ok := attrSchema.Elem.(*schema.Resource)
		if !ok || (attrSchema.Type != schema.TypeList && attrSchema.Type != schema.TypeSet) {
			continue
		}
		t := v.Type().AttributeType(k)
		value := attrs[k]
		if value.IsNull() {
			if t.IsSetType() {
				attrs[k] = cty.SetValEmpty(t.ElementType())
			} else {
				attrs[k] = cty.ListValEmpty(t.ElementType())
			}
			continue
		}
		if !value.IsWhollyKnown() || value.LengthInt() == 0 {
			continue
		}
		var elems []cty.Value
		for _, elem := range value.AsValueSlice() {
			elems = append(elems, withEmptyAbsentBlocks(elem, block.Schema))
		}
		if t.IsSetType() {
			attrs[k] = cty.SetVal(elems)
		} else {
			attrs[k] = cty.ListVal(elems)
		}
	}
	return cty.ObjectVal(attrs)
}

// templateConditionState is a condition created from a template, as Read sets it: the attributes the
// template supplied have its values.
func templateConditionState() map[string]string {
	return map[string]string{
		"id":                               "7654321:777",
		"account_id":                       "1234567",
		"policy_id":                        "7654321",
		"name":                             "CPU usage (%)",
		"description":                      "From the template",
		"type":                             "static",
		"enabled":                          "true",
		"violation_time_limit_seconds":     "86400",
		"aggregation_window":               "60",
		"fill_option":                      "none",
		"template.#":                       "1",
		"template.0.id":                    "411",
		"template.0.version":               "2",
		"nrql.#":                           "1",
		"nrql.0.query":                     "SELECT max(cpuPercent) FROM SystemSample FACET entityName",
		"nrql.0.data_account_id":           "1234567",
		"critical.#":                       "1",
		"critical.0.operator":              "above",
		"critical.0.threshold":             "90",
		"critical.0.threshold_duration":    "300",
		"critical.0.threshold_occurrences": "all",
		"critical.0.disable_health_status_reporting": "false",
		"critical.0.disable_event_creation":          "false",
	}
}

func templateConditionConfig() map[string]interface{} {
	return map[string]interface{}{
		"policy_id": 7654321,
		"template":  []interface{}{map[string]interface{}{"id": "411", "version": 2}},
		"critical":  []interface{}{map[string]interface{}{"threshold_duration": 300}},
	}
}

func TestNrqlAlertConditionTemplateSuppliedAttributesDontDiff(t *testing.T) {
	t.Parallel()
	// The configuration of a condition with a template leaves out nrql, and prediction in the critical block
	// it sets. Terraform sends both as empty collections, not null: the suppress functions must treat them as
	// left out, so the template's values stand and nothing is planned.
	state := templateConditionState()
	state["critical.0.prediction.#"] = "1"
	state["critical.0.prediction.1234.predict_by"] = "3600"
	state["critical.0.prediction.1234.prefer_prediction_violation"] = "false"

	diff := nrqlConditionDiff(t, "7654321:777", state, templateConditionConfig())
	assert.True(t, diff == nil || len(diff.Attributes) == 0, "attributes the configuration leaves out keep the template's values: %v", diff)
}

func TestForceNewOnTemplateChange(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		key    string
		change func(map[string]interface{})
	}{
		{"account_id", func(c map[string]interface{}) { c["account_id"] = 7654321 }},
		{"name", func(c map[string]interface{}) { c["name"] = "Renamed" }},
		{"description", func(c map[string]interface{}) { c["description"] = "Changed" }},
		{"title_template", func(c map[string]interface{}) { c["title_template"] = "{{conditionName}}" }},
		{"nrql.0.query", func(c map[string]interface{}) {
			c["nrql"] = []interface{}{map[string]interface{}{"query": "SELECT max(cpuPercent) FROM SystemSample FACET hostname"}}
		}},
		{"aggregation_window", func(c map[string]interface{}) { c["aggregation_window"] = 120 }},
		{"critical.0.threshold_duration", func(c map[string]interface{}) {
			c["critical"] = []interface{}{map[string]interface{}{"threshold_duration": 600}}
		}},
		{"critical.0.threshold_generation.0.multiplier", func(c map[string]interface{}) {
			c["critical"] = []interface{}{map[string]interface{}{
				"threshold_duration":   300,
				"threshold_generation": []interface{}{map[string]interface{}{"multiplier": 2}},
			}}
		}},
		{"critical.0.user_defined_threshold.#", func(c map[string]interface{}) {
			c["critical"] = []interface{}{map[string]interface{}{
				"threshold_duration": 300,
				"user_defined_threshold": []interface{}{map[string]interface{}{
					"threshold": 98,
					"facet":     []interface{}{map[string]interface{}{"name": "entityName", "value": "db-01"}},
				}},
			}}
		}},
		{"warning.#", func(c map[string]interface{}) {
			c["warning"] = []interface{}{map[string]interface{}{"threshold_duration": 300}}
		}},
		{"template.0.version", func(c map[string]interface{}) {
			c["template"] = []interface{}{map[string]interface{}{"id": "411", "version": 3}}
		}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()
			config := templateConditionConfig()
			tc.change(config)
			diff := nrqlConditionDiff(t, "7654321:777", templateConditionState(), config)
			require.NotNil(t, diff)
			require.Contains(t, diff.Attributes, tc.key)
			assert.True(t, diff.Attributes[tc.key].RequiresNew, "a change to a condition with a template replaces it")
		})
	}
}

func TestNrqlAlertConditionWithoutTemplateIsUpdatedInPlace(t *testing.T) {
	t.Parallel()
	state := map[string]string{
		"id":                           "7654321:778",
		"account_id":                   "1234567",
		"policy_id":                    "7654321",
		"name":                         "Queue depth",
		"description":                  "Queue depth is high",
		"type":                         "static",
		"enabled":                      "true",
		"violation_time_limit_seconds": "259200",
		"nrql.#":                       "1",
		"nrql.0.query":                 "SELECT max(queueDepth) FROM QueueSample",
		"critical.#":                   "1",
		"critical.0.operator":          "above",
		"critical.0.threshold":         "1000",
		"critical.0.disable_health_status_reporting": "false",
		"critical.0.disable_event_creation":          "false",
	}
	config := map[string]interface{}{
		"policy_id": 7654321,
		"name":      "Queue depth renamed",
		"nrql":      []interface{}{map[string]interface{}{"query": "SELECT max(queueDepth) FROM QueueSample"}},
		"critical":  []interface{}{map[string]interface{}{"operator": "above", "threshold": 1000}},
	}

	diff := nrqlConditionDiff(t, "7654321:778", state, config)
	require.NotNil(t, diff)
	assert.Equal(t, "Queue depth renamed", diff.Attributes["name"].New)
	assert.Contains(t, diff.Attributes, "description", "without a template, removing description plans clearing it")
	assert.False(t, diff.RequiresNew(), "a condition without a template is updated in place")
}

func errorStrings(errs []error) []string {
	out := []string{}
	for _, err := range errs {
		out = append(out, err.Error())
	}
	return out
}

func userDefinedThreshold(facetNames ...string) cty.Value {
	var facets []cty.Value
	for _, name := range facetNames {
		facets = append(facets, cty.ObjectVal(map[string]cty.Value{"name": cty.StringVal(name), "value": cty.StringVal("v")}))
	}
	return cty.ObjectVal(map[string]cty.Value{"threshold": cty.NumberIntVal(1), "facet": cty.ListVal(facets)})
}

func TestValidateUserDefinedThresholdScope(t *testing.T) {
	t.Parallel()
	term := func(scope []string, thresholds ...cty.Value) cty.Value {
		generation := map[string]cty.Value{"threshold_scope": cty.NullVal(cty.List(cty.String))}
		if scope != nil {
			var v []cty.Value
			for _, s := range scope {
				v = append(v, cty.StringVal(s))
			}
			generation["threshold_scope"] = cty.ListVal(v)
		}
		return cty.ObjectVal(map[string]cty.Value{
			"threshold_generation":   cty.ListVal([]cty.Value{cty.ObjectVal(generation)}),
			"user_defined_threshold": cty.ListVal(thresholds),
		})
	}

	assert.Empty(t, validateUserDefinedThresholdScope("critical", term([]string{"tags.environment"}, userDefinedThreshold("tags.environment"))))
	assert.Empty(t, validateUserDefinedThresholdScope("critical",
		term([]string{"region", "tags.environment"}, userDefinedThreshold("tags.environment", "region"))), "order doesn't matter")
	assert.Empty(t, validateUserDefinedThresholdScope("critical", term(nil, userDefinedThreshold("entityName"))),
		"without a scope, the backend checks the facets against the query")
	assert.Equal(t, []string{
		"critical.user_defined_threshold.0 must name exactly the threshold_scope attributes (tags.environment), since thresholds are one per scope group; it names entityName",
		"critical.user_defined_threshold.1 must name exactly the threshold_scope attributes (tags.environment), since thresholds are one per scope group; it names entityName, tags.environment",
	}, errorStrings(validateUserDefinedThresholdScope("critical", term([]string{"tags.environment"},
		userDefinedThreshold("entityName"), userDefinedThreshold("entityName", "tags.environment")))))
}

func TestWithNerdGraphErrorDetail(t *testing.T) {
	t.Parallel()
	var graphQLError alerts.GraphQLErrorResponse
	require.NoError(t, json.Unmarshal([]byte(`{"errors":[{"message":"Validation Error","extensions":{"validationErrors":[
		{"name":"terms","reason":"The template has no WARNING term"}]}}]}`), &graphQLError))

	assert.Equal(t, "Validation Error (terms: The template has no WARNING term)",
		withNerdGraphErrorDetail(&graphQLError).Error())
	assert.True(t, errors.Is(withNerdGraphErrorDetail(&graphQLError), &graphQLError), "the original error stays wrapped")

	plain := fmt.Errorf("boom")
	assert.Equal(t, plain, withNerdGraphErrorDetail(plain))
}

func TestValidateNullableFloat(t *testing.T) {
	for _, v := range []string{"", "0", "-1.5", "95", "1e3"} {
		_, errs := validateNullableFloat(v, "min_value")
		assert.Empty(t, errs, v)
	}
	for _, v := range []string{"lots", "NaN", "Inf", "1,5"} {
		_, errs := validateNullableFloat(v, "min_value")
		assert.Len(t, errs, 1, v)
	}
}
