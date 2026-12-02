package provider

import (
	"context"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

var (
	_ resource.Resource                = &vpnConnectionResource{}
	_ resource.ResourceWithImportState = &vpnConnectionResource{}
)

// NewVpnConnectionResource : corcelink_cloud_vpn_connection (API 1.37.0).
func NewVpnConnectionResource() resource.Resource { return &vpnConnectionResource{} }

type vpnConnectionResource struct{ c *client.Client }

type vpnConnectionModel struct {
	ID            types.String `tfsdk:"id"`
	NetworkID     types.String `tfsdk:"network_id"`
	Name          types.String `tfsdk:"name"`
	RemoteAddress types.String `tfsdk:"remote_address"`
	RemoteID      types.String `tfsdk:"remote_id"`
	RemoteCIDRs   types.List   `tfsdk:"remote_cidrs"`
	LocalCIDRs    types.List   `tfsdk:"local_cidrs"`
	IKE           types.List   `tfsdk:"ike"`
	ESP           types.List   `tfsdk:"esp"`
	Initiation    types.String `tfsdk:"initiation"`
	DPD           types.Int64  `tfsdk:"dpd_seconds"`
	PSK           types.String `tfsdk:"psk"`
	GatewayID     types.String `tfsdk:"gateway_id"`
	Tunnel        types.String `tfsdk:"tunnel_status"`
}

type apiVpnConnection struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	NetworkID     *string  `json:"network_id"`
	GatewayID     string   `json:"gateway_id"`
	RemoteAddress string   `json:"remote_address"`
	RemoteID      *string  `json:"remote_id"`
	RemoteCIDRs   []string `json:"remote_cidrs"`
	LocalCIDRs    []string `json:"local_cidrs"`
	IKE           []string `json:"ike"`
	ESP           []string `json:"esp"`
	Initiation    string   `json:"initiation"`
	DPD           int64    `json:"dpd_seconds"`
	PSK           string   `json:"psk"`
	Tunnel        struct {
		Status string `json:"status"`
	} `json:"tunnel"`
}

func (r *vpnConnectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloud_vpn_connection"
}

func (r *vpnConnectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	keepList := []planmodifier.List{listplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Connexion VPN site à site (IKEv2) de la passerelle d'un réseau privé du cloud : l'adresse publique d'un site et ses plages. La clé partagée est tirée par " +
			"CorceLink à la création (attribut sensible `psk`, à reporter sur l'équipement du site). Une route vers chaque plage du site, par la passerelle, est posée dans le réseau.",
		Attributes: map[string]schema.Attribute{
			"id":             schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Identifiant (`vpn-…`)."},
			"network_id":     schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, MarkdownDescription: "Réseau privé (`pn-…`) dont la passerelle porte la connexion."},
			"name":           schema.StringAttribute{Required: true, MarkdownDescription: "Nom (`bureau-lyon`)."},
			"remote_address": schema.StringAttribute{Required: true, MarkdownDescription: "IPv4 publique du site."},
			"remote_id":      schema.StringAttribute{Optional: true, MarkdownDescription: "Identifiant IKE du site s'il n'est pas son adresse (équipement derrière un NAT)."},
			"remote_cidrs":   schema.ListAttribute{Required: true, ElementType: types.StringType, MarkdownDescription: "Plages du site (20 au plus)."},
			"local_cidrs": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, PlanModifiers: keepList,
				MarkdownDescription: "Plages de ce côté (5 au plus) ; par défaut, celle du réseau."},
			"ike": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, PlanModifiers: keepList,
				MarkdownDescription: "Propositions IKEv2, dans l'ordre ; par défaut `aes256gcm16-prfsha384-ecp384`, puis `aes256-sha256-modp2048`."},
			"esp": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, PlanModifiers: keepList,
				MarkdownDescription: "Propositions ESP (toujours avec PFS) ; par défaut `aes256gcm16-ecp384`, puis `aes256-sha256-modp2048`."},
			"initiation": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("start"),
				MarkdownDescription: "`start` (les deux côtés ouvrent le tunnel) ou `respond` (la passerelle attend le site)."},
			"dpd_seconds":   schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(30), MarkdownDescription: "Détection d'un pair muet : 10, 15, 20, 30, 45, 60, 90 ou 120 secondes."},
			"psk":           schema.StringAttribute{Computed: true, Sensitive: true, PlanModifiers: keep, MarkdownDescription: "Clé partagée (40 caractères), tirée par CorceLink à la création."},
			"gateway_id":    schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Passerelle (`vgw-…`)."},
			"tunnel_status": schema.StringAttribute{Computed: true, MarkdownDescription: "`up`, `connecting`, `down`, `silent`, `off`, `pending`."},
		},
	}
}

func (r *vpnConnectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = clientOf(req.ProviderData, &resp.Diagnostics)
}

func strList(l []string) types.List {
	v := make([]attr.Value, 0, len(l))
	for _, s := range l {
		v = append(v, types.StringValue(s))
	}
	return types.ListValueMust(types.StringType, v)
}

func listOf(ctx context.Context, l types.List) []string {
	var out []string
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	l.ElementsAs(ctx, &out, false)
	return out
}

func (m *vpnConnectionModel) fill(c *apiVpnConnection, withPSK bool) {
	m.ID = types.StringValue(c.ID)
	m.Name = types.StringValue(c.Name)
	m.RemoteAddress = types.StringValue(c.RemoteAddress)
	if c.RemoteID != nil && *c.RemoteID != "" {
		m.RemoteID = types.StringValue(*c.RemoteID)
	} else if !m.RemoteID.IsNull() && m.RemoteID.ValueString() != "" {
		m.RemoteID = types.StringNull()
	}
	m.RemoteCIDRs = strList(c.RemoteCIDRs)
	m.LocalCIDRs = strList(c.LocalCIDRs)
	m.IKE = strList(c.IKE)
	m.ESP = strList(c.ESP)
	m.Initiation = types.StringValue(c.Initiation)
	m.DPD = types.Int64Value(c.DPD)
	m.GatewayID = types.StringValue(c.GatewayID)
	m.Tunnel = types.StringValue(c.Tunnel.Status)
	if withPSK {
		m.PSK = types.StringValue(c.PSK)
	}
}

func (m *vpnConnectionModel) body(ctx context.Context) map[string]any {
	b := map[string]any{"name": m.Name.ValueString(), "remote_address": m.RemoteAddress.ValueString(), "remote_cidrs": listOf(ctx, m.RemoteCIDRs),
		"initiation": m.Initiation.ValueString(), "dpd_seconds": m.DPD.ValueInt64()}
	if !m.RemoteID.IsNull() && !m.RemoteID.IsUnknown() {
		b["remote_id"] = m.RemoteID.ValueString()
	} else {
		b["remote_id"] = ""
	}
	for k, l := range map[string]types.List{"local_cidrs": m.LocalCIDRs, "ike": m.IKE, "esp": m.ESP} {
		if v := listOf(ctx, l); v != nil {
			b[k] = v
		}
	}
	return b
}

func vpnConnPath(network, id string) string {
	return vpnGatewayPath(network) + "/connections" + map[bool]string{true: "/" + id, false: ""}[id != ""]
}

func (r *vpnConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vpnConnectionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	network := plan.NetworkID.ValueString()
	var c apiVpnConnection
	if err := r.c.Do(ctx, http.MethodPost, vpnConnPath(network, ""), plan.body(ctx), &c); err != nil {
		apiError(&resp.Diagnostics, "Connexion VPN impossible", err)
		return
	}
	plan.fill(&c, true)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *vpnConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var st vpnConnectionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var c apiVpnConnection
	if err := r.c.Do(ctx, http.MethodGet, vpnConnPath(st.NetworkID.ValueString(), st.ID.ValueString()), nil, &c); err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiError(&resp.Diagnostics, "Lecture de la connexion VPN impossible", err)
		return
	}
	st.fill(&c, false) // la clé n'est jamais relue : celle de l'état reste
	resp.Diagnostics.Append(resp.State.Set(ctx, &st)...)
}

func (r *vpnConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, st vpnConnectionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var c apiVpnConnection
	if err := r.c.Do(ctx, http.MethodPatch, vpnConnPath(st.NetworkID.ValueString(), st.ID.ValueString()), plan.body(ctx), &c); err != nil {
		apiError(&resp.Diagnostics, "Modification de la connexion VPN impossible", err)
		return
	}
	plan.ID = st.ID
	plan.PSK = st.PSK
	plan.fill(&c, false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *vpnConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var st vpnConnectionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.c.Do(ctx, http.MethodDelete, vpnConnPath(st.NetworkID.ValueString(), st.ID.ValueString()), nil, nil); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "Suppression de la connexion VPN impossible", err)
	}
}

// ImportState : « pn-…/vpn-… » (le réseau, puis la connexion). La clé n'est pas importée (vide dans l'état).
func (r *vpnConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "pn-") || !strings.HasPrefix(parts[1], "vpn-") {
		resp.Diagnostics.AddError("Identifiant d'import invalide", "Attendu : pn-…/vpn-… (le réseau, puis la connexion), par exemple pn-4f2a9c1e/vpn-3e9b1c04.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("network_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}
