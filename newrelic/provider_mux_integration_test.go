//go:build integration || LOOKUP_TABLES

package newrelic

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"

	"github.com/newrelic/terraform-provider-newrelic/v3/internal/lookupcsv"
)

// Existing acceptance tests run the SDK provider directly. This one runs an SDK data source, an SDK
// resource and a framework resource from a single configuration through the mux server, which is
// how the provider is served to users.
func TestAccNewRelicProviderMux_SDKAndFrameworkTogether(t *testing.T) {
	policyName := "tf_test_mux_" + acctest.RandString(8)
	tableName := testAccLookupTableName()
	testAccLookupTableCleanup(t, tableName)

	config := func(policy string) string {
		return fmt.Sprintf(`%s
data "newrelic_account" "this" {
  account_id = %d
}

resource "newrelic_alert_policy" "sdk" {
  name                = %s
  incident_preference = "PER_POLICY"
}

resource "newrelic_lookup_table" "framework" {
  name = %s
  csv  = "policy,account\n${newrelic_alert_policy.sdk.name},${data.newrelic_account.this.name}\n"
}
`, testAccLookupProviderBlock(), testAccountID, testAccHCLString(policy), testAccHCLString(tableName))
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(policyName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.newrelic_account.this", "name"),
					resource.TestCheckResourceAttr("newrelic_alert_policy.sdk", "name", policyName),
					resource.TestCheckResourceAttr("newrelic_lookup_table.framework", "row_count", "1"),
				),
			},
			{
				// A change to the SDK resource flows into the framework resource.
				Config: config(policyName + "_renamed"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("newrelic_alert_policy.sdk", "name", policyName+"_renamed"),
					func(*terraform.State) error {
						client, err := testAccNewLookupClient()
						if err != nil {
							return err
						}
						csv, err := client.GetLookupTableCSVWithContext(context.Background(), testAccountID, tableName)
						if err != nil {
							return err
						}
						table, err := lookupcsv.Parse(csv)
						if err != nil || len(table.Rows) != 1 || table.Rows[0][0] != policyName+"_renamed" {
							return fmt.Errorf("the table does not hold the renamed policy: %q (%v)", csv, err)
						}
						return nil
					},
				),
			},
			{
				ResourceName:      "newrelic_alert_policy.sdk",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:   config(policyName + "_renamed"),
				PlanOnly: true,
			},
		},
	})
}
