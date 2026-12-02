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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

var (
	_ resource.Resource                = &peeringResource{}
	_ resource.ResourceWithImportState = &peeringResource{}
)

// NewPrivateNetworkPeeringResource : corcelink_cloud_private_network_peering (API 1.36.0).
func NewPrivateNetworkPeeringResource() resource.Resource { return &peeringResource{} }

type peeringResource struct{ c *client.Client }

type peeringModel struct {
	ID                types.String `tfsdk:"id"`
	NetworkID         types.String `tfsdk:"network_id"`
	PeerNetworkID     types.String `tfsdk:"peer_network_id"`
	PeerCIDR          types.String `tfsdk:"peer_cidr"`
	RouterAddress     types.String `tfsdk:"router_address"`
	PeerRouterAddress types.String `tfsdk:"peer_router_address"`
	Status            types.String `tfsdk:"status"`
}

type apiPeering struct {
	ID                string  `json:"id"`
	NetworkID         *string `json:"network_id"`
	PeerNetworkID     *string `json:"peer_network_id"`
	PeerCIDR          *string `json:"peer_cidr"`
	Status            string  `json:"status"`
	RouterAddress     *string `json:"router_address"`
	PeerRouterAddress *string `json:"peer_router_address"`
}

func (r *peeringResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloud_private_network_peering"
}

func (r *peeringResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Interconnexion de deux réseaux privés du cloud du compte, de la même région, à plages distinctes : leurs membres se joignent par leurs " +
			"adresses privées, à travers un routeur géré par CorceLink (compris dans le prix des réseaux). Une route vers la plage de l'autre réseau est posée dans " +
			"chacun ; elle se retire avec l'interconnexion. Cinq interconnexions par réseau par défaut.",
		Attributes: map[string]schema.Attribute{
			"id":              schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Identifiant (`pcx-…`)."},
			"network_id":      schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Un des deux réseaux (`pn-…`). Le changer remplace l'interconnexion."},
			"peer_network_id": schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "L'autre réseau (`pn-…`). Le changer remplace l'interconnexion."},
			"peer_cidr":       schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Plage de l'autre réseau."},
			"router_address": schema.StringAttribute{Computed: true, PlanModifiers: keep,
				MarkdownDescription: "Adresse du routeur dans `network_id` (première libre de .4 à .10) : prochain saut vers l'autre réseau."},
			"peer_router_address": schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Adresse du routeur dans `peer_network_id`."},
			"status":              schema.StringAttribute{Computed: true, MarkdownDescription: "`creating`, `active`, `degraded`, `deleting`, `error`."},
		},
	}
}

func (r *peeringResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = clientOf(req.ProviderData, &resp.Diagnostics)
}

func strOrEmpty(p *string) types.String {
	if p == nil {
		return types.StringValue("")
	}
	return types.StringValue(*p)
}

func (m *peeringModel) fill(p *apiPeering) {
	m.ID = types.StringValue(p.ID)
	if p.NetworkID != nil && *p.NetworkID != "" {
		m.NetworkID = types.StringValue(*p.NetworkID)
	}
	if p.PeerNetworkID != nil && *p.PeerNetworkID != "" {
		m.PeerNetworkID = types.StringValue(*p.PeerNetworkID)
	}
	m.PeerCIDR = strOrEmpty(p.PeerCIDR)
	m.RouterAddress = strOrEmpty(p.RouterAddress)
	m.PeerRouterAddress = strOrEmpty(p.PeerRouterAddress)
	m.Status = types.StringValue(p.Status)
}

func (r *peeringResource) path(network, id string) string {
	return "/network/private-networks/" + network + "/peerings/" + id
}

func (r *peeringResource) get(ctx context.Context, network, id string) (*apiPeering, error) {
	var p apiPeering
	if err := r.c.Do(ctx, http.MethodGet, r.path(network, id), nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *peeringResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan peeringModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	network := plan.NetworkID.ValueString()
	var p apiPeering
	if err := r.c.Do(ctx, http.MethodPost, "/network/private-networks/"+network+"/peerings", map[string]any{"peer_network_id": plan.PeerNetworkID.ValueString()}, &p); err != nil {
		apiError(&resp.Diagnostics, "Interconnexion impossible", err)
		return
	}
	// Routeur en création : routes posées dès qu'il démarre (active)
	last := &p
	err := r.c.WaitFor(ctx, createTimeout, func() (bool, error) {
		x, err := r.get(ctx, network, p.ID)
		if err != nil {
			return false, err
		}
		last = x
		if x.Status == "error" {
			return false, fmt.Errorf("interconnexion %s en erreur", p.ID)
		}
		return x.Status != "creating", nil
	})
	plan.fill(last)
	plan.NetworkID = types.StringValue(network)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if err != nil {
		apiError(&resp.Diagnostics, "Interconnexion en échec", err)
	}
}

func (r *peeringResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var st peeringModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.get(ctx, st.NetworkID.ValueString(), st.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiError(&resp.Diagnostics, "Lecture de l'interconnexion impossible", err)
		return
	}
	network := st.NetworkID
	st.fill(p)
	st.NetworkID = network
	resp.Diagnostics.Append(resp.State.Set(ctx, &st)...)
}

// Update : aucun argument modifiable en place (network_id et peer_network_id remplacent l'interconnexion).
func (r *peeringResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan peeringModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *peeringResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var st peeringModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	network, id := st.NetworkID.ValueString(), st.ID.ValueString()
	if err := r.c.Do(ctx, http.MethodDelete, r.path(network, id), nil, nil); err != nil && !client.IsNotFound(err) && !deleting(err) {
		apiError(&resp.Diagnostics, "Suppression de l'interconnexion impossible", err)
		return
	}
	// Routes retirées tout de suite ; on attend la suppression du routeur (404)
	err := r.c.WaitFor(ctx, deleteTimeout, func() (bool, error) {
		_, err := r.get(ctx, network, id)
		if client.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
	if err != nil {
		apiError(&resp.Diagnostics, "Suppression de l'interconnexion en échec", err)
	}
}

// deleting : suppression déjà en cours (409 cloud_state) : on attend qu'elle finisse.
func deleting(err error) bool {
	e, ok := err.(*client.APIError)
	return ok && e.Status == http.StatusConflict && e.Code == "cloud_state"
}

// ImportState : « pn-…/pcx-… » (le réseau, puis l'interconnexion).
func (r *peeringResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "pn-") || !strings.HasPrefix(parts[1], "pcx-") {
		resp.Diagnostics.AddError("Identifiant d'import invalide", "Attendu : pn-…/pcx-… (le réseau, puis l'interconnexion), par exemple pn-4f2a9c1e/pcx-3e9b1c04.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("network_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}
