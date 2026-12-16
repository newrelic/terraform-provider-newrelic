package newrelic

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/newrelic/newrelic-client-go/v2/pkg/lookuptables"
)

// frameworkProviderConfig holds the provider configuration values that the framework half uses.
type frameworkProviderConfig struct {
	AccountID          types.Int64
	APIKey             types.String
	Region             types.String
	InsecureSkipVerify types.Bool
	CACertFile         types.String
}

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
func resolveFrameworkProviderSettings(m frameworkProviderConfig) frameworkProviderSettings {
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

// newLookupClient builds the client of the lookup tables service from the provider configuration,
// through the same Config that builds the client of the SDK half, so both share the transport
// (CA certificate, certificate verification, request logging), region handling and user agent.
func (s frameworkProviderSettings) newLookupClient(terraformVersion string) (*lookuptables.LookupTables, error) {
	if s.apiKey == "" {
		return nil, fmt.Errorf("lookup tables need a user API key: set `api_key` in the provider block or the NEW_RELIC_API_KEY environment variable")
	}

	// The SDK half treats FEDRAMP as an alias of GOV.
	region := s.region
	if strings.EqualFold(region, "FEDRAMP") {
		region = "GOV"
	}

	terraformUA := fmt.Sprintf("HashiCorp Terraform/%s (+https://www.terraform.io) Terraform Plugin Framework", terraformVersion)
	serviceName := getUserAgentServiceName()
	cfg := Config{
		PersonalAPIKey:     s.apiKey,
		Region:             region,
		CACertFile:         s.caCertFile,
		InsecureSkipVerify: s.insecureSkipVerify,
		userAgent:          buildUserAgentString(terraformUA, serviceName, ProviderVersion),
		serviceName:        serviceName,
	}

	client, err := cfg.Client()
	if err != nil {
		return nil, fmt.Errorf("error initializing newrelic-client-go: %w", err)
	}
	return &client.LookupTables, nil
}
