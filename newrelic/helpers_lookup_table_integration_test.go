//go:build integration || LOOKUP_TABLES

package newrelic

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/newrelic/newrelic-client-go/v2/pkg/lookuptables"
	"github.com/newrelic/terraform-provider-newrelic/v3/internal/lookupcsv"
)

const lookupTableTestPrefix = "tf_test_lookup_"

// Some tests of other resources replace NEW_RELIC_API_KEY and NEW_RELIC_ACCOUNT_ID in the process
// environment for the whole run of the package (the fleet tests do, and then pause as parallel
// tests), so the tests here never read them again after the process starts. They use these copies
// and give the provider its settings in a provider block.
var (
	lookupTestAPIKey = os.Getenv("NEW_RELIC_API_KEY")
	lookupTestRegion = os.Getenv("NEW_RELIC_REGION")
)

func testAccLookupProviderBlock() string {
	region := lookupTestRegion
	if region == "" {
		region = "US"
	}
	return fmt.Sprintf(`
provider "newrelic" {
  account_id = %d
  api_key    = %s
  region     = %s
}
`, testAccountID, testAccHCLString(lookupTestAPIKey), testAccHCLString(region))
}

func testAccLookupTableName() string {
	return lookupTableTestPrefix + acctest.RandString(10)
}

// testAccNewLookupClient returns a client of the lookup tables service for the region the tests
// run in, built the way the provider builds its own.
func testAccNewLookupClient() (*lookuptables.LookupTables, error) {
	region := lookupTestRegion
	if region == "" {
		region = "US"
	}
	cfg := Config{PersonalAPIKey: lookupTestAPIKey, Region: region, userAgent: "terraform-provider-newrelic acceptance tests"}
	client, err := cfg.Client()
	if err != nil {
		return nil, err
	}
	return &client.LookupTables, nil
}

// testAccLookupClient is testAccNewLookupClient for test setup.
func testAccLookupClient(t testing.TB) *lookuptables.LookupTables {
	t.Helper()
	client, err := testAccNewLookupClient()
	if err != nil {
		t.Fatalf("building the lookup tables client: %v", err)
	}
	return client
}

// testAccPreCheckLookupTable checks the environment and removes the tables that earlier runs
// left behind (the account holds at most 250 tables). Only tables that carry this test prefix and
// are more than two hours old are removed, so concurrent runs are not affected.
func testAccPreCheckLookupTable(t *testing.T) {
	testAccPreCheckLookupTableCredentials(t)
	client := testAccLookupClient(t)
	ctx := context.Background()
	tables, err := client.ListLookupTablesWithContext(ctx, testAccountID)
	if errors.Is(err, lookuptables.ErrNotAvailable) {
		t.Skipf("lookup tables acceptance tests: %v", err)
	}
	if err != nil {
		t.Fatalf("listing lookup tables: %v", err)
	}
	for _, table := range tables {
		if strings.HasPrefix(table.Name, lookupTableTestPrefix) && time.Since(table.UpdatedAt) > 2*time.Hour {
			if _, err := client.DeleteLookupTableWithContext(ctx, testAccountID, table.Name); err != nil && !lookuptables.IsNotFound(err) {
				t.Logf("could not remove the stale test table %s: %v", table.Name, err)
			}
		}
	}
}

func testAccPreCheckLookupTableCredentials(t *testing.T) {
	if lookupTestAPIKey == "" || testAccountID == 0 {
		t.Skip("NEW_RELIC_API_KEY and NEW_RELIC_ACCOUNT_ID must be set for acceptance tests")
	}
}

// testAccHCLString renders s as an HCL string literal, escaping what HCL would otherwise read as
// syntax (quotes, backslashes, template sequences) and every control character.
func testAccHCLString(s string) string {
	runes := []rune(s)
	var b strings.Builder
	b.WriteByte('"')
	for i, r := range runes {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '"':
			b.WriteString(`\"`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case (r == '$' || r == '%') && i+1 < len(runes) && runes[i+1] == '{':
			b.WriteRune(r)
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f || r == 0xfeff || r == 0x2028 || r == 0x2029:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func testAccLookupTableConfig(name, csv string, extraArguments ...string) string {
	return fmt.Sprintf(`%s
resource "newrelic_lookup_table" "test" {
  name = %s
  csv  = %s
  %s
}
`, testAccLookupProviderBlock(), testAccHCLString(name), testAccHCLString(csv), strings.Join(extraArguments, "\n  "))
}

const lookupTableBasicCSV = "id,region,tier\n1,us-east,gold\n2,us-west,silver\n3,eu-central,bronze\n"

func testAccLookupTableImportID(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("resource %s not found in state", resourceName)
		}
		return rs.Primary.ID, nil
	}
}

// testAccCheckLookupTableContent reads the table from the service and compares it, cell for cell,
// with wantCSV.
func testAccCheckLookupTableContent(name, wantCSV string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		client, err := testAccNewLookupClient()
		if err != nil {
			return err
		}
		got, err := client.GetLookupTableCSVWithContext(context.Background(), testAccountID, name)
		if err != nil {
			return fmt.Errorf("reading lookup table %s: %w", name, err)
		}
		if !lookupcsv.Equivalent(got, wantCSV) {
			return fmt.Errorf("the service holds different content for %s\n got  %q\n want %q", name, got, wantCSV)
		}
		return nil
	}
}

func testAccCheckLookupTableDescription(name string, want *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		client, err := testAccNewLookupClient()
		if err != nil {
			return err
		}
		table, err := client.GetLookupTableWithContext(context.Background(), testAccountID, name)
		if err != nil {
			return err
		}
		switch {
		case want == nil && table.Description != nil:
			return fmt.Errorf("the service holds description %q, want none", *table.Description)
		case want != nil && (table.Description == nil || *table.Description != *want):
			return fmt.Errorf("the service holds description %v, want %q", table.Description, *want)
		}
		return nil
	}
}

// testAccLookupTableUpload changes a table behind Terraform's back, creating it if it is missing.
func testAccLookupTableUpload(t *testing.T, name, csv string, description *string) {
	t.Helper()
	table, err := lookupcsv.Parse(csv)
	if err != nil {
		t.Fatal(err)
	}
	client := testAccLookupClient(t)
	input := lookuptables.LookupTableInput{CSV: table.CSV(), Description: description}
	if _, err := client.UpdateLookupTableWithContext(context.Background(), testAccountID, name, input); err != nil {
		if !lookuptables.IsNotFound(err) {
			t.Fatal(err)
		}
		if _, err := client.CreateLookupTableWithContext(context.Background(), testAccountID, name, input); err != nil {
			t.Fatal(err)
		}
	}
}

func testAccLookupTableCleanup(t *testing.T, name string) {
	t.Cleanup(func() {
		if client, err := testAccNewLookupClient(); err == nil {
			_, _ = client.DeleteLookupTableWithContext(context.Background(), testAccountID, name)
		}
	})
}

func testAccCheckNewRelicLookupTableDestroy(s *terraform.State) error {
	client, err := testAccNewLookupClient()
	if err != nil {
		return err
	}
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "newrelic_lookup_table" {
			continue
		}
		accountID, err := strconv.Atoi(rs.Primary.Attributes["account_id"])
		if err != nil {
			return err
		}
		_, err = client.GetLookupTableWithContext(context.Background(), accountID, rs.Primary.Attributes["name"])
		if err == nil {
			return fmt.Errorf("lookup table %s still exists", rs.Primary.ID)
		}
		if !lookuptables.IsNotFound(err) {
			return err
		}
	}
	return nil
}
