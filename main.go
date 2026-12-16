// Package main is the entry point for the New Relic Terraform Provider.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-sdk/v2/plugin"

	"github.com/newrelic/terraform-provider-newrelic/v3/newrelic"
)

var (
	// ProviderVersion is set during the release process to the release version of the binary.
	// See .goreleaser.yml for more details.
	ProviderVersion = "dev"

	// UserAgentServiceName can be set via -ldflags and used to customize
	// the provider's user agent string in request headers to facilitate
	// a better understanding of what additional services may "wrap" our
	// provider, such as Pulumi.
	UserAgentServiceName = ""
)

func main() {
	// We need to set the following package variables in the newrelic package
	// to ensure they are properly set as part of the provider's user agent header.
	newrelic.ProviderVersion = ProviderVersion
	newrelic.UserAgentServiceName = UserAgentServiceName

	var debugMode bool

	flag.BoolVar(&debugMode, "debuggable", false, "set to true to run the provider with support for debuggers like delve")
	flag.Parse()

	// The provider is served by the SDK's plugin package so that its logging and debugging
	// behavior stays as it was; only the server behind it changed, from the SDK provider alone
	// to the SDK provider combined with the Plugin Framework provider.
	providerServer, err := newrelic.NewMuxProviderServer(context.Background())
	if err != nil {
		log.Fatalln(err.Error())
	}

	if debugMode {
		err := plugin.Debug(context.Background(), "registry.terraform.io/newrelic/newrelic",
			&plugin.ServeOpts{
				GRPCProviderFunc: providerServer,
			})
		if err != nil {
			log.Println(err.Error())
		}
	} else {
		plugin.Serve(&plugin.ServeOpts{
			GRPCProviderFunc: providerServer})
	}
}
