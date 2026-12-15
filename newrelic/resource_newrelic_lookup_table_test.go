//go:build integration || LOOKUP_TABLES

package newrelic

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"

	"github.com/newrelic/terraform-provider-newrelic/v3/internal/lookup"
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
// run in.
func testAccNewLookupClient() (*lookup.Client, error) {
	baseURL := os.Getenv(lookupAPIURLEnvVar)
	if baseURL == "" {
		var err error
		if baseURL, err = lookup.BaseURLForRegion(lookupTestRegion); err != nil {
			return nil, err
		}
	}
	return lookup.NewClient(lookup.Config{BaseURL: baseURL, APIKey: lookupTestAPIKey, UserAgent: "terraform-provider-newrelic acceptance tests"})
}

// testAccLookupClient is testAccNewLookupClient for test setup: it skips the test when the region
// has no lookup tables endpoint.
func testAccLookupClient(t testing.TB) *lookup.Client {
	t.Helper()
	client, err := testAccNewLookupClient()
	if err != nil {
		t.Skipf("lookup tables acceptance tests: %v", err)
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
	tables, err := client.List(ctx, testAccountID)
	if err != nil {
		t.Fatalf("listing lookup tables: %v", err)
	}
	for _, table := range tables {
		if strings.HasPrefix(table.Name, lookupTableTestPrefix) && time.Since(table.UpdatedAt) > 2*time.Hour {
			if err := client.Delete(ctx, testAccountID, table.Name); err != nil && !lookup.IsNotFound(err) {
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
		got, err := client.GetCSV(context.Background(), testAccountID, name)
		if err != nil {
			return fmt.Errorf("reading lookup table %s: %w", name, err)
		}
		if !lookup.Equivalent(got, wantCSV) {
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
		meta, err := client.GetMetadata(context.Background(), testAccountID, name)
		if err != nil {
			return err
		}
		switch {
		case want == nil && meta.Description != nil:
			return fmt.Errorf("the service holds description %q, want none", *meta.Description)
		case want != nil && (meta.Description == nil || *meta.Description != *want):
			return fmt.Errorf("the service holds description %v, want %q", meta.Description, *want)
		}
		return nil
	}
}

// testAccLookupTableUpload changes a table behind Terraform's back, creating it if it is missing.
func testAccLookupTableUpload(t *testing.T, name, csv string, description *string) {
	t.Helper()
	table, err := lookup.Parse(csv)
	if err != nil {
		t.Fatal(err)
	}
	client := testAccLookupClient(t)
	if _, err := client.Replace(context.Background(), testAccountID, name, table, description); err != nil {
		if !lookup.IsNotFound(err) {
			t.Fatal(err)
		}
		if _, err := client.Create(context.Background(), testAccountID, name, table, description); err != nil {
			t.Fatal(err)
		}
	}
}

func testAccLookupTableCleanup(t *testing.T, name string) {
	t.Cleanup(func() {
		if client, err := testAccNewLookupClient(); err == nil {
			_ = client.Delete(context.Background(), testAccountID, name)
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
		_, err = client.GetMetadata(context.Background(), accountID, rs.Primary.Attributes["name"])
		if err == nil {
			return fmt.Errorf("lookup table %s still exists", rs.Primary.ID)
		}
		if !lookup.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func TestAccNewRelicLookupTable_Basic(t *testing.T) {
	name := testAccLookupTableName()
	testAccLookupTableCleanup(t, name)
	resourceName := "newrelic_lookup_table.test"
	updatedCSV := "id,region,tier\n1,us-east,platinum\n2,us-west,silver\n3,eu-central,bronze\n4,ap-south,gold\n"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckNewRelicLookupTableDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccLookupTableConfig(name, lookupTableBasicCSV),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "id", fmt.Sprintf("%d:%s", testAccountID, name)),
					resource.TestCheckResourceAttr(resourceName, "account_id", strconv.Itoa(testAccountID)),
					resource.TestCheckResourceAttr(resourceName, "csv", lookupTableBasicCSV),
					resource.TestCheckResourceAttr(resourceName, "row_count", "3"),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					resource.TestCheckResourceAttrSet(resourceName, "guid"),
					resource.TestCheckResourceAttrSet(resourceName, "updated_at"),
					testAccCheckLookupTableContent(name, lookupTableBasicCSV),
					testAccCheckLookupTableDescription(name, nil),
				),
			},
			{
				// Importing reads the table back; the content is the service's own formatting.
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testAccLookupTableImportID(resourceName),
				ImportStateVerify: true,
			},
			{
				// A table in the provider's account can also be imported by its name alone.
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     name,
				ImportStateVerify: true,
			},
			{
				Config: testAccLookupTableConfig(name, updatedCSV, `description = "regions and their support tier"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "csv", updatedCSV),
					resource.TestCheckResourceAttr(resourceName, "row_count", "4"),
					resource.TestCheckResourceAttr(resourceName, "description", "regions and their support tier"),
					testAccCheckLookupTableContent(name, updatedCSV),
					testAccCheckLookupTableDescription(name, ptrString("regions and their support tier")),
				),
			},
			{
				// An empty description is not the same as none.
				Config: testAccLookupTableConfig(name, updatedCSV, `description = ""`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "description", ""),
					testAccCheckLookupTableDescription(name, ptrString("")),
				),
			},
			{
				Config: testAccLookupTableConfig(name, updatedCSV),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					testAccCheckLookupTableDescription(name, nil),
				),
			},
			{
				// The same configuration again plans no change.
				Config:   testAccLookupTableConfig(name, updatedCSV),
				PlanOnly: true,
			},
		},
	})
}

func ptrString(s string) *string { return &s }

// A table written the way a spreadsheet writes it (CRLF line endings, a byte-order mark, every
// value quoted, no final line break) is stored in the service's formatting. That must not show up
// as a difference, neither right after the apply nor on any later plan.
func TestAccNewRelicLookupTable_FormattingDoesNotDrift(t *testing.T) {
	name := testAccLookupTableName()
	testAccLookupTableCleanup(t, name)
	resourceName := "newrelic_lookup_table.test"
	spreadsheetCSV := "\ufeff\"id\",\"label\"\r\n\"1\",\"alpha\"\r\n\"2\",\"beta, with a comma\"\r\n\"3\",\"say \"\"hi\"\"\""
	canonicalCSV := "id,label\n1,alpha\n2,\"beta, with a comma\"\n3,\"say \"\"hi\"\"\"\n"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckNewRelicLookupTableDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccLookupTableConfig(name, spreadsheetCSV),
				Check: resource.ComposeTestCheckFunc(
					// State keeps the text that was configured.
					resource.TestCheckResourceAttr(resourceName, "csv", spreadsheetCSV),
					resource.TestCheckResourceAttr(resourceName, "row_count", "3"),
					testAccCheckLookupTableContent(name, canonicalCSV),
				),
			},
			{
				Config:   testAccLookupTableConfig(name, spreadsheetCSV),
				PlanOnly: true,
			},
			{
				// A refresh reads the service's formatting back and still plans nothing.
				RefreshState: true,
			},
			{
				// Rewriting the file in another style, without changing the table, is no change in content;
				// the text differs, so Terraform updates it in place and the table stays the same.
				Config: testAccLookupTableConfig(name, canonicalCSV),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "csv", canonicalCSV),
					testAccCheckLookupTableContent(name, canonicalCSV),
				),
			},
		},
	})
}

// Cell text reaches the service and comes back unchanged, whatever it looks like.
func TestAccNewRelicLookupTable_ValuesAreKeptExactly(t *testing.T) {
	name := testAccLookupTableName()
	testAccLookupTableCleanup(t, name)
	csv := "id,text,flag,score,note\n" +
		"007,\"a,b\",TRUE,1.0,\n" +
		"008, padded ,false,2e3,\"say \"\"hi\"\"\"\n" +
		"9,café,True,-5,\"two\nlines\"\n" +
		"10,\"crlf\r\ninside\",null,NaN,x\ty\n" +
		"11,日本語,0x1F,+1,'quoted'\n"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckNewRelicLookupTableDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccLookupTableConfig(name, csv),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("newrelic_lookup_table.test", "row_count", "5"),
					testAccCheckLookupTableContent(name, csv),
				),
			},
			{
				Config:   testAccLookupTableConfig(name, csv),
				PlanOnly: true,
			},
		},
	})
}

// A change made outside Terraform is reported as a difference and corrected by the next apply.
func TestAccNewRelicLookupTable_DriftIsDetectedAndCorrected(t *testing.T) {
	name := testAccLookupTableName()
	testAccLookupTableCleanup(t, name)
	driftedCSV := "id,region,tier\n1,us-east,gold\n2,us-west,silver\n3,eu-central,bronze\n99,rogue,row\n"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckNewRelicLookupTableDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccLookupTableConfig(name, lookupTableBasicCSV, `description = "managed"`),
			},
			{
				// The service now holds an extra row. The plan has to show it.
				PreConfig:          func() { testAccLookupTableUpload(t, name, driftedCSV, ptrString("managed")) },
				Config:             testAccLookupTableConfig(name, lookupTableBasicCSV, `description = "managed"`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: testAccLookupTableConfig(name, lookupTableBasicCSV, `description = "managed"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("newrelic_lookup_table.test", "row_count", "3"),
					testAccCheckLookupTableContent(name, lookupTableBasicCSV),
				),
			},
			{
				// A changed description is drift too.
				PreConfig:          func() { testAccLookupTableUpload(t, name, lookupTableBasicCSV, ptrString("edited by hand")) },
				Config:             testAccLookupTableConfig(name, lookupTableBasicCSV, `description = "managed"`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: testAccLookupTableConfig(name, lookupTableBasicCSV, `description = "managed"`),
				Check:  testAccCheckLookupTableDescription(name, ptrString("managed")),
			},
			{
				// Uploading the same table again, written differently, is not drift even though the
				// table's guid changes.
				PreConfig: func() {
					testAccLookupTableUpload(t, name, "\ufeffid,region,tier\r\n1,us-east,gold\r\n2,us-west,silver\r\n3,eu-central,bronze\r\n", ptrString("managed"))
				},
				Config:   testAccLookupTableConfig(name, lookupTableBasicCSV, `description = "managed"`),
				PlanOnly: true,
			},
		},
	})
}

func TestAccNewRelicLookupTable_DeletedOutsideTerraformIsRecreated(t *testing.T) {
	name := testAccLookupTableName()
	testAccLookupTableCleanup(t, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckNewRelicLookupTableDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccLookupTableConfig(name, lookupTableBasicCSV),
			},
			{
				PreConfig: func() {
					if err := testAccLookupClient(t).Delete(context.Background(), testAccountID, name); err != nil {
						t.Fatal(err)
					}
				},
				Config:             testAccLookupTableConfig(name, lookupTableBasicCSV),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: testAccLookupTableConfig(name, lookupTableBasicCSV),
				Check:  testAccCheckLookupTableContent(name, lookupTableBasicCSV),
			},
		},
	})
}

func TestAccNewRelicLookupTable_ChangingTheNameReplacesTheTable(t *testing.T) {
	first, second := testAccLookupTableName(), testAccLookupTableName()
	testAccLookupTableCleanup(t, first)
	testAccLookupTableCleanup(t, second)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckNewRelicLookupTableDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccLookupTableConfig(first, lookupTableBasicCSV),
				Check:  testAccCheckLookupTableContent(first, lookupTableBasicCSV),
			},
			{
				Config: testAccLookupTableConfig(second, lookupTableBasicCSV),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("newrelic_lookup_table.test", "id", fmt.Sprintf("%d:%s", testAccountID, second)),
					testAccCheckLookupTableContent(second, lookupTableBasicCSV),
					func(*terraform.State) error {
						client, err := testAccNewLookupClient()
						if err != nil {
							return err
						}
						if _, err := client.GetMetadata(context.Background(), testAccountID, first); !lookup.IsNotFound(err) {
							return fmt.Errorf("the table %s should have been deleted, got %v", first, err)
						}
						return nil
					},
				),
			},
		},
	})
}

func TestAccNewRelicLookupTable_AlreadyExists(t *testing.T) {
	name := testAccLookupTableName()
	testAccLookupTableCleanup(t, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { testAccLookupTableUpload(t, name, lookupTableBasicCSV, nil) },
				Config:      testAccLookupTableConfig(name, lookupTableBasicCSV),
				ExpectError: regexp.MustCompile(`(?s)already has a lookup table named.*terraform import`),
			},
		},
	})
}

func TestAccNewRelicLookupTable_ImportOfAMissingTable(t *testing.T) {
	name := testAccLookupTableName()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        testAccLookupTableConfig(name, lookupTableBasicCSV),
				ResourceName:  "newrelic_lookup_table.test",
				ImportState:   true,
				ImportStateId: fmt.Sprintf("%d:%s", testAccountID, name),
				ExpectError:   regexp.MustCompile(`(?i)cannot import non-existent remote object`),
			},
		},
	})
}

// These are rejected while planning, before anything is sent to the service.
func TestAccNewRelicLookupTable_InvalidConfiguration(t *testing.T) {
	name := testAccLookupTableName()
	tests := []struct {
		name   string
		config string
		want   string
	}{
		{"one column", testAccLookupTableConfig(name, "a\n1\n2\n"), `at least 2 columns`},
		{"no data rows", testAccLookupTableConfig(name, "a,b\n"), `no data rows`},
		{"ragged row", testAccLookupTableConfig(name, "a,b,c\n1,2\n"), `row 2 has 2 columns but the header has 3`},
		{"blank line", testAccLookupTableConfig(name, "a,b\n1,2\n\n3,4\n"), `row 3 has 1 columns`},
		{"unterminated quote", testAccLookupTableConfig(name, "a,b\n\"1,2\n"), `missing its closing quote`},
		{"blank header", testAccLookupTableConfig(name, "a,\n1,2\n"), `blank name`},
		{"value too long", testAccLookupTableConfig(name, "a,b\n"+strings.Repeat("x", 256)+",1\n"), `limit for a single value is 255`},
		{"empty csv", testAccLookupTableConfig(name, ""), `the CSV is empty`},
		{"name starts with a digit", testAccLookupTableConfig("9"+name, lookupTableBasicCSV), `must start with a letter`},
		{"name with a hyphen", testAccLookupTableConfig("bad-name", lookupTableBasicCSV), `must start with a letter`},
		{"description too long", testAccLookupTableConfig(name, lookupTableBasicCSV, `description = "`+strings.Repeat("d", 256)+`"`), `limit is 255`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { testAccPreCheckLookupTableCredentials(t) },
				ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config:      tt.config,
						PlanOnly:    true,
						ExpectError: regexp.MustCompile(tt.want),
					},
				},
			})
		})
	}
}

// The service accepts the largest tables it allows; this makes sure the provider does too.
func TestAccNewRelicLookupTable_LargeTable(t *testing.T) {
	name := testAccLookupTableName()
	testAccLookupTableCleanup(t, name)

	var b strings.Builder
	b.WriteString("id,payload\n")
	for i := 0; i < 5000; i++ {
		fmt.Fprintf(&b, "%d,%s\n", i, strings.Repeat("x", 100))
	}
	csv := b.String()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckNewRelicLookupTableDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccLookupTableConfig(name, csv),
				Check:  resource.TestCheckResourceAttr("newrelic_lookup_table.test", "row_count", "5000"),
			},
			{
				Config:   testAccLookupTableConfig(name, csv),
				PlanOnly: true,
			},
		},
	})
}

// Terraform creates and destroys many tables at once. Each one is its own table, and none of them
// is lost to rate limiting.
func TestAccNewRelicLookupTable_ManyTablesInParallel(t *testing.T) {
	prefix := lookupTableTestPrefix + "many_" + acctest.RandString(6) + "_"
	const tables = 25
	for i := 0; i < tables; i++ {
		testAccLookupTableCleanup(t, fmt.Sprintf("%s%02d", prefix, i))
	}
	config := fmt.Sprintf(`%s
resource "newrelic_lookup_table" "many" {
  count = %d
  name  = "%s${format("%%02d", count.index)}"
  csv   = "id,n\n1,${count.index}\n"
}
`, testAccLookupProviderBlock(), tables, prefix)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckLookupTable(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckNewRelicLookupTableDestroy,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: func(s *terraform.State) error {
					client, err := testAccNewLookupClient()
					if err != nil {
						return err
					}
					for i := 0; i < tables; i++ {
						name := fmt.Sprintf("%s%02d", prefix, i)
						if _, err := client.GetMetadata(context.Background(), testAccountID, name); err != nil {
							return fmt.Errorf("table %s: %w", name, err)
						}
					}
					return nil
				},
			},
			{
				Config:   config,
				PlanOnly: true,
			},
		},
	})
}
