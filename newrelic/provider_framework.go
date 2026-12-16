package newrelic

import (
	"context"
	"fmt"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	sdkschema "github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/newrelic/newrelic-client-go/v2/pkg/lookuptables"
)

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

func (p *frameworkProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "newrelic"
	resp.Version = p.version
}

// Schema is derived from the schema of the SDK provider, which the mux requires both halves to
// declare identically.
func (p *frameworkProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	sdkAttributes := sdkProviderSchema()
	attributes := make(map[string]schema.Attribute, len(sdkAttributes))
	for name, s := range sdkAttributes {
		attribute, err := frameworkProviderAttribute(s)
		if err != nil {
			resp.Diagnostics.AddError("Unsupported provider attribute", fmt.Sprintf("The provider attribute %q cannot be declared by the framework provider: %s.", name, err))
			return
		}
		attributes[name] = attribute
	}
	resp.Schema = schema.Schema{Attributes: attributes}
}

// frameworkProviderAttribute declares an attribute of the SDK provider the way the SDK exposes it to
// Terraform. The SDK turns a Required attribute with a DefaultFunc into an Optional one when the
// DefaultFunc supplies a value, which for the environment variables of this provider means that
// api_key and account_id are Required until their variables are set.
func frameworkProviderAttribute(s *sdkschema.Schema) (schema.Attribute, error) {
	required, optional := s.Required, s.Optional
	if required && s.DefaultFunc != nil {
		if v, err := s.DefaultFunc(); err != nil || v != nil {
			required, optional = false, true
		}
	}
	switch s.Type {
	case sdkschema.TypeString:
		return schema.StringAttribute{Required: required, Optional: optional, Sensitive: s.Sensitive, Description: s.Description, DeprecationMessage: s.Deprecated}, nil
	case sdkschema.TypeInt:
		return schema.Int64Attribute{Required: required, Optional: optional, Sensitive: s.Sensitive, Description: s.Description, DeprecationMessage: s.Deprecated}, nil
	case sdkschema.TypeBool:
		return schema.BoolAttribute{Required: required, Optional: optional, Sensitive: s.Sensitive, Description: s.Description, DeprecationMessage: s.Deprecated}, nil
	}
	return nil, fmt.Errorf("the type %s is not supported", s.Type)
}

// frameworkProviderData is what the provider hands to its resources.
type frameworkProviderData struct {
	// AccountID is the provider-level account, 0 when none is configured.
	AccountID int
	// LookupClient builds the client of the lookup tables service on first use, so a missing API
	// key fails only the resources that need it.
	LookupClient func() (*lookuptables.LookupTables, error)
}

func (p *frameworkProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg frameworkProviderConfig
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("account_id"), &cfg.AccountID)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("api_key"), &cfg.APIKey)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("region"), &cfg.Region)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("insecure_skip_verify"), &cfg.InsecureSkipVerify)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("cacert_file"), &cfg.CACertFile)...)
	if resp.Diagnostics.HasError() {
		return
	}

	settings := resolveFrameworkProviderSettings(cfg)
	data := &frameworkProviderData{
		AccountID:    settings.accountID,
		LookupClient: sync.OnceValues(func() (*lookuptables.LookupTables, error) { return settings.newLookupClient(req.TerraformVersion) }),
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
