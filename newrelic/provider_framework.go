package newrelic

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	sdkschema "github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/newrelic/terraform-provider-newrelic/v3/internal/lookup"
)

// lookupAPIURLEnvVar overrides the endpoint of the lookup tables service. The region normally
// picks it; this is for regions without a public endpoint and for testing.
const lookupAPIURLEnvVar = "NEW_RELIC_LOOKUP_API_URL"

// frameworkProvider is the Plugin Framework half of the provider. It is served together with the
// SDKv2 provider returned by Provider() through terraform-plugin-mux (see NewMuxProviderServer), so
// resources can move to the framework one at a time.
//
// Terraform sees a single provider: the mux server requires both halves to declare the same
// provider configuration schema, and the SDK provider remains the one that owns it. This half only
// reads the configuration to build what its own resources need.
type frameworkProvider struct {
	version string
}

var _ provider.Provider = &frameworkProvider{}

// NewFrameworkProvider returns the Plugin Framework half of the provider.
func NewFrameworkProvider(version string) provider.Provider {
	return &frameworkProvider{version: version}
}

// frameworkProviderModel mirrors the provider configuration schema declared by Provider().
type frameworkProviderModel struct {
	AccountID            types.Int64  `tfsdk:"account_id"`
	APIKey               types.String `tfsdk:"api_key"`
	AdminAPIKey          types.String `tfsdk:"admin_api_key"`
	Region               types.String `tfsdk:"region"`
	APIURL               types.String `tfsdk:"api_url"`
	SyntheticsAPIURL     types.String `tfsdk:"synthetics_api_url"`
	InfrastructureAPIURL types.String `tfsdk:"infrastructure_api_url"`
	NerdGraphAPIURL      types.String `tfsdk:"nerdgraph_api_url"`
	InsightsInsertKey    types.String `tfsdk:"insights_insert_key"`
	InsightsInsertURL    types.String `tfsdk:"insights_insert_url"`
	InsightsQueryURL     types.String `tfsdk:"insights_query_url"`
	InsecureSkipVerify   types.Bool   `tfsdk:"insecure_skip_verify"`
	CACertFile           types.String `tfsdk:"cacert_file"`
}

func (p *frameworkProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "newrelic"
	resp.Version = p.version
}

// Schema must stay identical to the schema of Provider(): the mux server refuses to start when
// the two differ, and TestFrameworkProviderSchemaMatchesSDKProvider fails first.
//
// Attributes that the SDK provider declares as Required with an environment default (account_id,
// api_key) are Optional here because that is how the SDK exposes them to Terraform: the value may
// come from the environment.
func (p *frameworkProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	const deprecationMsgBaseURLs = "New Relic internal use only. API URLs are now configured based on the configured region."

	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"account_id":    schema.Int64Attribute{Optional: true, Sensitive: true},
			"api_key":       schema.StringAttribute{Optional: true, Sensitive: true},
			"admin_api_key": schema.StringAttribute{Optional: true, Sensitive: true},
			"region": schema.StringAttribute{
				Optional:    true,
				Description: "The data center for which your New Relic account is configured. Only one region per provider block is permitted.",
			},
			"api_url":                schema.StringAttribute{Optional: true, DeprecationMessage: deprecationMsgBaseURLs},
			"synthetics_api_url":     schema.StringAttribute{Optional: true, DeprecationMessage: deprecationMsgBaseURLs},
			"infrastructure_api_url": schema.StringAttribute{Optional: true, DeprecationMessage: deprecationMsgBaseURLs},
			"nerdgraph_api_url":      schema.StringAttribute{Optional: true, DeprecationMessage: deprecationMsgBaseURLs},
			"insights_insert_key":    schema.StringAttribute{Optional: true, Sensitive: true},
			"insights_insert_url":    schema.StringAttribute{Optional: true},
			"insights_query_url":     schema.StringAttribute{Optional: true},
			"insecure_skip_verify":   schema.BoolAttribute{Optional: true},
			"cacert_file":            schema.StringAttribute{Optional: true},
		},
	}
}

// frameworkProviderData is what the provider hands to its resources.
type frameworkProviderData struct {
	// AccountID is the provider-level account, 0 when none is configured.
	AccountID int
	// LookupClient builds the client of the lookup tables service on first use, so a missing API
	// key or a region without a lookup tables endpoint fails only the resources that need it.
	LookupClient func() (*lookup.Client, error)
}

func (p *frameworkProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var model frameworkProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() {
		return
	}

	settings := resolveFrameworkProviderSettings(model)
	data := &frameworkProviderData{
		AccountID:    settings.accountID,
		LookupClient: sync.OnceValues(func() (*lookup.Client, error) { return settings.newLookupClient(req.TerraformVersion) }),
	}
	resp.ResourceData = data
	resp.DataSourceData = data
}

func (p *frameworkProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}

func (p *frameworkProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewLookupTableResource,
	}
}

// sdkProviderSchema is the configuration schema of the SDK provider, built once.
var sdkProviderSchema = sync.OnceValue(func() map[string]*sdkschema.Schema { return Provider().Schema })

// frameworkProviderSettings holds the provider configuration after the environment fallbacks.
type frameworkProviderSettings struct {
	accountID          int
	apiKey             string
	region             string
	insecureSkipVerify bool
	caCertFile         string
}

// resolveFrameworkProviderSettings applies the same fallbacks the SDK provider applies. The SDK
// declares them as DefaultFuncs on its schema, so those are called here and the environment
// variable names stay in one place.
func resolveFrameworkProviderSettings(m frameworkProviderModel) frameworkProviderSettings {
	sdkSchema := sdkProviderSchema()
	sdkDefault := func(attribute string) interface{} {
		if s, ok := sdkSchema[attribute]; ok && s.DefaultFunc != nil {
			v, _ := s.DefaultFunc()
			return v
		}
		return nil
	}
	str := func(v types.String, attribute string) string {
		if !v.IsNull() && !v.IsUnknown() {
			return v.ValueString()
		}
		if s, ok := sdkDefault(attribute).(string); ok {
			return s
		}
		return ""
	}

	s := frameworkProviderSettings{
		apiKey:     str(m.APIKey, "api_key"),
		region:     str(m.Region, "region"),
		caCertFile: str(m.CACertFile, "cacert_file"),
	}

	switch {
	case !m.AccountID.IsNull() && !m.AccountID.IsUnknown():
		s.accountID = int(m.AccountID.ValueInt64())
	default:
		// A malformed value is reported by the SDK half; here it just means "not set".
		if v, ok := sdkDefault("account_id").(string); ok {
			s.accountID, _ = strconv.Atoi(strings.TrimSpace(v))
		}
	}

	switch {
	case !m.InsecureSkipVerify.IsNull() && !m.InsecureSkipVerify.IsUnknown():
		s.insecureSkipVerify = m.InsecureSkipVerify.ValueBool()
	default:
		switch v := sdkDefault("insecure_skip_verify").(type) {
		case bool:
			s.insecureSkipVerify = v
		case string:
			s.insecureSkipVerify, _ = strconv.ParseBool(v)
		}
	}
	return s
}

// newLookupClient builds the client of the lookup tables service from the provider configuration.
func (s frameworkProviderSettings) newLookupClient(terraformVersion string) (*lookup.Client, error) {
	if s.apiKey == "" {
		return nil, fmt.Errorf("lookup tables need a user API key: set `api_key` in the provider block or the NEW_RELIC_API_KEY environment variable")
	}

	baseURL := os.Getenv(lookupAPIURLEnvVar)
	if baseURL == "" {
		var err error
		if baseURL, err = lookup.BaseURLForRegion(s.region); err != nil {
			return nil, fmt.Errorf("%w; set %s to the endpoint to use", err, lookupAPIURLEnvVar)
		}
	}

	transport, err := (&Config{CACertFile: s.caCertFile, InsecureSkipVerify: s.insecureSkipVerify}).transport()
	if err != nil {
		return nil, err
	}

	terraformUA := fmt.Sprintf("HashiCorp Terraform/%s (+https://www.terraform.io) Terraform Plugin Framework", terraformVersion)
	userAgent := buildUserAgentString(terraformUA, getUserAgentServiceName(), ProviderVersion)

	return lookup.NewClient(lookup.Config{
		BaseURL:    baseURL,
		APIKey:     s.apiKey,
		UserAgent:  userAgent,
		HTTPClient: &http.Client{Transport: transport, Timeout: 2 * time.Minute},
	})
}
