package provider

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

var (
	_ resource.Resource                = &vpnGatewayResource{}
	_ resource.ResourceWithImportState = &vpnGatewayResource{}
)

// NewVpnGatewayResource : corcelink_cloud_vpn_gateway (API 1.37.0).
func NewVpnGatewayResource() resource.Resource { return &vpnGatewayResource{} }

type vpnGatewayResource struct{ c *client.Client }

type vpnGatewayModel struct {
	ID             types.String `tfsdk:"id"`
	NetworkID      types.String `tfsdk:"network_id"`
	Size           types.String `tfsdk:"size"`
	PublicIPv4     types.String `tfsdk:"public_ipv4"`
	PrivateAddress types.String `tfsdk:"private_address"`
	Status         types.String `tfsdk:"status"`
}

type apiVpnGateway struct {
	ID             string  `json:"id"`
	NetworkID      string  `json:"network_id"`
	Size           string  `json:"size"`
	Status         string  `json:"status"`
	PublicIPv4     *string `json:"public_ipv4"`
	PrivateAddress *string `json:"private_address"`
}

func (r *vpnGatewayResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloud_vpn_gateway"
}

func (r *vpnGatewayResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Passerelle VPN site à site d'un réseau privé du cloud (une par réseau) : une IPv4 publique du compte, comptée à part comme une IPv4 du cloud, et une " +
			"adresse de .5 à .10 dans le réseau. Comptée à l'heure, plafonnée au prix du mois de sa taille. Ses connexions sont des `corcelink_cloud_vpn_connection`.",
		Attributes: map[string]schema.Attribute{
			"id":         schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Identifiant (`vgw-…`)."},
			"network_id": schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Réseau privé du cloud (`pn-…`). Le changer remplace la passerelle."},
			"size": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("vpn-s"), PlanModifiers: replace,
				MarkdownDescription: "Taille : `vpn-s` (200 Mbit/s chiffrés) ou `vpn-m` (1 Gbit/s), celles proposées au compte. La changer remplace la passerelle (nouvelle IPv4)."},
			"public_ipv4":     schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "IPv4 publique : l'adresse distante de vos équipements."},
			"private_address": schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Adresse dans le réseau, prochain saut des routes vers les sites."},
			"status":          schema.StringAttribute{Computed: true, MarkdownDescription: "`creating`, `active`, `stopped`, `deleting`, `error`."},
		},
	}
}

func (r *vpnGatewayResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (m *vpnGatewayModel) fill(g *apiVpnGateway) {
	m.ID = types.StringValue(g.ID)
	m.NetworkID = types.StringValue(g.NetworkID)
	m.Size = types.StringValue(g.Size)
	m.PublicIPv4 = strOrEmpty(g.PublicIPv4)
	m.PrivateAddress = strOrEmpty(g.PrivateAddress)
	m.Status = types.StringValue(g.Status)
}

func vpnGatewayPath(network string) string {
	return "/network/private-networks/" + network + "/vpn-gateway"
}

func (r *vpnGatewayResource) get(ctx context.Context, network string) (*apiVpnGateway, error) {
	var g apiVpnGateway
	if err := r.c.Do(ctx, http.MethodGet, vpnGatewayPath(network), nil, &g); err != nil {
		return nil, err
	}
	return &g, nil
}

func (r *vpnGatewayResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vpnGatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	network := plan.NetworkID.ValueString()
	var g apiVpnGateway
	if err := r.c.Do(ctx, http.MethodPost, vpnGatewayPath(network), map[string]any{"size": plan.Size.ValueString()}, &g); err != nil {
		apiError(&resp.Diagnostics, "Passerelle VPN impossible", err)
		return
	}
	last := &g
	err := r.c.WaitFor(ctx, createTimeout, func() (bool, error) {
		x, err := r.get(ctx, network)
		if err != nil {
			return false, err
		}
		last = x
		if x.Status == "error" {
			return false, fmt.Errorf("passerelle VPN %s en erreur", g.ID)
		}
		return x.Status != "creating", nil
	})
	plan.fill(last)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if err != nil {
		apiError(&resp.Diagnostics, "Passerelle VPN en échec", err)
	}
}

func (r *vpnGatewayResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var st vpnGatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.get(ctx, st.NetworkID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiError(&resp.Diagnostics, "Lecture de la passerelle VPN impossible", err)
		return
	}
	if st.ID.ValueString() != "" && g.ID != st.ID.ValueString() {
		resp.State.RemoveResource(ctx) // une autre passerelle a pris sa place
		return
	}
	st.fill(g)
	resp.Diagnostics.Append(resp.State.Set(ctx, &st)...)
}

// Update : aucun argument modifiable en place (network_id et size remplacent la passerelle).
func (r *vpnGatewayResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan vpnGatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *vpnGatewayResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var st vpnGatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	network := st.NetworkID.ValueString()
	if err := r.c.Do(ctx, http.MethodDelete, vpnGatewayPath(network), nil, nil); err != nil && !client.IsNotFound(err) && !deleting(err) {
		apiError(&resp.Diagnostics, "Suppression de la passerelle VPN impossible", err)
		return
	}
	err := r.c.WaitFor(ctx, deleteTimeout, func() (bool, error) {
		_, err := r.get(ctx, network)
		if client.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
	if err != nil {
		apiError(&resp.Diagnostics, "Suppression de la passerelle VPN en échec", err)
	}
}

// ImportState : le réseau (pn-…), dont la passerelle est lue.
func (r *vpnGatewayResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !strings.HasPrefix(req.ID, "pn-") {
		resp.Diagnostics.AddError("Identifiant d'import invalide", "Attendu : le réseau privé (pn-…), par exemple pn-4f2a9c1e.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("network_id"), req.ID)...)
}
