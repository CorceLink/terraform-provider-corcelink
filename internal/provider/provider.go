// Package provider : le fournisseur Terraform « corcelink » (cloud public CorceLink).
package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

var _ provider.Provider = &corcelinkProvider{}

type corcelinkProvider struct {
	version string
}

type providerModel struct {
	APIKey   types.String `tfsdk:"api_key"`
	Endpoint types.String `tfsdk:"endpoint"`
}

// New rend le fournisseur, pour providerserver.Serve.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &corcelinkProvider{version: version} }
}

func (p *corcelinkProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "corcelink"
	resp.Version = p.version
}

func (p *corcelinkProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Le cloud public CorceLink : projets, clés SSH, réseaux privés et instances, par l'API v1 (https://docs.corcelink.fr/api/).",
		Attributes: map[string]schema.Attribute{
			"api_key": schema.StringAttribute{
				MarkdownDescription: "Clé d'API (espace client, Compte, Clés d'API ; permissions `cloud:read`, `cloud:write`, `network:read`, `network:write`). " +
					"À défaut, la variable d'environnement `CORCELINK_API_KEY`.",
				Optional:  true,
				Sensitive: true,
			},
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "Adresse de l'API. Par défaut `https://api.corcelink.fr/v1`, ou `CORCELINK_API_ENDPOINT`.",
				Optional:            true,
			},
		},
	}
}

func (p *corcelinkProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	key := os.Getenv("CORCELINK_API_KEY")
	if !cfg.APIKey.IsNull() && !cfg.APIKey.IsUnknown() {
		key = cfg.APIKey.ValueString()
	}
	endpoint := os.Getenv("CORCELINK_API_ENDPOINT")
	if !cfg.Endpoint.IsNull() && !cfg.Endpoint.IsUnknown() {
		endpoint = cfg.Endpoint.ValueString()
	}
	if key == "" {
		resp.Diagnostics.AddAttributeError(path.Root("api_key"), "Clé d'API manquante",
			"Donnez api_key dans le bloc provider \"corcelink\" ou la variable d'environnement CORCELINK_API_KEY.")
		return
	}
	c := client.New(endpoint, key, p.version)
	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *corcelinkProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewProjectResource,
		NewSSHKeyResource,
		NewPrivateNetworkResource,
		NewPrivateNetworkPeeringResource,
		NewVpnGatewayResource,
		NewVpnConnectionResource,
		NewInstanceResource,
		NewDNSZoneResource,
		NewDNSRecordResource,
	}
}

func (p *corcelinkProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewInstanceTypesDataSource,
	}
}
