package newrelic

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-mux/tf5muxserver"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// NewMuxProviderServer returns the provider that Terraform talks to: the SDKv2 provider, which
// holds every resource and data source, and the Plugin Framework provider, which holds the
// resources written with the framework, served together as one.
//
// Both halves must declare the same provider configuration schema; the mux server checks that when
// it starts and reports the first difference.
func NewMuxProviderServer(ctx context.Context) (func() tfprotov5.ProviderServer, error) {
	return newMuxProviderServer(ctx, Provider())
}

// newMuxProviderServer is NewMuxProviderServer for a given SDK provider, which lets tests mux the
// instance their helpers read the configured client from.
func newMuxProviderServer(ctx context.Context, sdkProvider *schema.Provider) (func() tfprotov5.ProviderServer, error) {
	mux, err := tf5muxserver.NewMuxServer(ctx,
		sdkProvider.GRPCProvider,
		providerserver.NewProtocol5(NewFrameworkProvider(ProviderVersion)),
	)
	if err != nil {
		return nil, fmt.Errorf("combining the SDK and Plugin Framework providers: %w", err)
	}
	return mux.ProviderServer, nil
}
