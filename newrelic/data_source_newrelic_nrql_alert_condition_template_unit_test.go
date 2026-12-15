//go:build unit

package newrelic

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/newrelic/newrelic-client-go/v2/pkg/alerts"
	"github.com/stretchr/testify/assert"
)

const templateDataSourceConfig = `
data "newrelic_nrql_alert_condition_template" "cpu_agent" {
  standard_key  = "cpu_usage"
  entity_domain = "INFRA"
  entity_type   = "HOST"
  key           = "%s"
}
`

// The first page holds another entity type's standard; the standard asked for is on the second.
func newTwoPageStandardsFake(t *testing.T) *fakeUnifiedNerdGraph {
	fake := newFakeUnifiedNerdGraph(t)
	fake.standardsPages = []string{
		`{"totalCount":2,"nextCursor":"page-1","items":[
			{"id":"20","key":"cpu_usage","entityDomainType":{"domain":"APM","type":"APPLICATION"},"name":"CPU","conditionTemplates":[
				{"id":"301","key":"infrastructure_agent","version":1,"name":"Wrong entity type"}]}]}`,
		`{"totalCount":2,"nextCursor":null,"items":[
			{"id":"21","key":"cpu_usage","entityDomainType":{"domain":"INFRA","type":"HOST"},"name":"CPU usage (%)","conditionTemplates":[
				{"id":"412","key":"opentelemetry","version":2,"name":"CPU usage (%) (OpenTelemetry)"},
				{"id":"411","key":"infrastructure_agent","version":2,"name":"CPU usage (%) (Infrastructure Agent)"}]}]}`,
	}
	return fake
}

func TestUnitNrqlAlertConditionTemplateDataSource(t *testing.T) {
	fake := newTwoPageStandardsFake(t)
	const dataSource = "data.newrelic_nrql_alert_condition_template.cpu_agent"

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(templateDataSourceConfig, "infrastructure_agent"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSource, "id", "411"),
					resource.TestCheckResourceAttr(dataSource, "version", "2"),
					resource.TestCheckResourceAttr(dataSource, "name", "CPU usage (%) (Infrastructure Agent)"),
					func(*terraform.State) error {
						// Terraform reads the data source more than once; each read is a first page, then the second.
						cursors := fake.cursors()
						assert.GreaterOrEqual(t, len(cursors), 2)
						for i, cursor := range cursors {
							assert.Equal(t, []string{"", "page-1"}[i%2], cursor, "request %d", i)
						}
						for i, filter := range fake.filters() {
							assert.Equal(t, map[string]interface{}{
								"key": map[string]interface{}{"in": []interface{}{"cpu_usage"}},
								"entityDomainType": map[string]interface{}{"in": []interface{}{
									map[string]interface{}{"domain": "INFRA", "type": "HOST"},
								}},
							}, filter, "request %d", i)
						}
						return nil
					},
				),
			},
		},
	})
}

func TestUnitNrqlAlertConditionTemplateDataSourceUnknownKey(t *testing.T) {
	fake := newTwoPageStandardsFake(t)

	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config:      fmt.Sprintf(templateDataSourceConfig, "no_such_template"),
				ExpectError: regexp.MustCompile(`no template with key no_such_template`),
			},
		},
	})
	assert.Equal(t, []string{"", "page-1"}, fake.cursors()[:2])
}

func TestUnitFindStandardMatchesEntityDomainTypeExactly(t *testing.T) {
	key := "cpu_usage"
	result := &alerts.AlertsStandardsSearchResultSet{Items: []alerts.AlertsStandard{
		{ID: "21", Key: &key, EntityDomainType: alerts.DomainType{Domain: "INFRA", Type: "HOST"}},
	}}

	standard := findStandard(result, "cpu_usage", alerts.DomainTypeInput{Domain: "INFRA", Type: "HOST"})

	if assert.NotNil(t, standard) {
		assert.Equal(t, "21", standard.ID)
	}
	assert.Nil(t, findStandard(result, "cpu_usage", alerts.DomainTypeInput{Domain: "infra", Type: "host"}))
	assert.Nil(t, findStandard(result, "cpu_usage", alerts.DomainTypeInput{Domain: "APM", Type: "HOST"}))
}

func TestUnitNrqlAlertConditionTemplateDataSourceRequiresUppercaseEntityDomainType(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]*schema.Provider{"newrelic": Provider()},
		Steps: []resource.TestStep{
			{
				Config: `
data "newrelic_nrql_alert_condition_template" "cpu_agent" {
  standard_key  = "cpu_usage"
  entity_domain = "infra"
  entity_type   = "Host"
  key           = "infrastructure_agent"
}
`,
				ExpectError: regexp.MustCompile(`(?s)entity_domain.*must be uppercase.*entity_type.*must be uppercase|(?s)entity_type.*must be uppercase.*entity_domain.*must be uppercase`),
			},
		},
	})
}
