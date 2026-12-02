package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

var (
	_ resource.Resource                = &networkResource{}
	_ resource.ResourceWithImportState = &networkResource{}
)

// NewPrivateNetworkResource : corcelink_cloud_private_network.
func NewPrivateNetworkResource() resource.Resource { return &networkResource{} }

type networkResource struct{ c *client.Client }

type networkModel struct {
	ID        types.String `tfsdk:"id"`
	ProjectID types.String `tfsdk:"project_id"`
	Name      types.String `tfsdk:"name"`
	CIDR      types.String `tfsdk:"cidr"`
	Region    types.String `tfsdk:"region"`
	Status    types.String `tfsdk:"status"`
}

type apiNetwork struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Region    *string `json:"region"`
	CIDR      string  `json:"cidr"`
	Status    string  `json:"status"`
	ProjectID *string `json:"project_id"`
}

func (r *networkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloud_private_network"
}

func (r *networkResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Réseau privé d'un projet du cloud, dans sa région (1,00 € par mois au plus, compté à l'heure). Les instances s'y joignent à leur création " +
			"(`private_network` de `corcelink_cloud_instance`). Un réseau se supprime sans membre.",
		Attributes: map[string]schema.Attribute{
			"id":         schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Identifiant (`pn-…`)."},
			"project_id": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, MarkdownDescription: "Projet (`prj-…`)."},
			"name":       schema.StringAttribute{Required: true, MarkdownDescription: "Nom (modifiable en place)."},
			"cidr": schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: append([]planmodifier.String{stringplanmodifier.RequiresReplace()}, keep...),
				MarkdownDescription: "Plage privée, de /16 à /29 ; à défaut, un /24 libre."},
			"region": schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"status": schema.StringAttribute{Computed: true, MarkdownDescription: "`active`, `provisioning`, `suspended`, `error`, `deleting`."},
		},
	}
}

func (r *networkResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (m *networkModel) fill(n *apiNetwork) {
	m.ID = types.StringValue(n.ID)
	m.Name = types.StringValue(n.Name)
	m.CIDR = types.StringValue(n.CIDR)
	m.Status = types.StringValue(n.Status)
	if n.Region != nil {
		m.Region = types.StringValue(*n.Region)
	} else {
		m.Region = types.StringValue("")
	}
	if n.ProjectID != nil && *n.ProjectID != "" {
		m.ProjectID = types.StringValue(*n.ProjectID)
	}
}

func (r *networkResource) get(ctx context.Context, id string) (*apiNetwork, error) {
	var n apiNetwork
	if err := r.c.Do(ctx, http.MethodGet, "/network/private-networks/"+id, nil, &n); err != nil {
		return nil, err
	}
	return &n, nil
}

func (r *networkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan networkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := map[string]any{"project_id": plan.ProjectID.ValueString(), "name": plan.Name.ValueString()}
	if !plan.CIDR.IsNull() && !plan.CIDR.IsUnknown() {
		in["cidr"] = plan.CIDR.ValueString()
	}
	var op client.Operation
	if err := r.c.Do(ctx, http.MethodPost, "/network/private-networks", in, &op); err != nil {
		apiError(&resp.Diagnostics, "Création du réseau privé impossible", err)
		return
	}
	id := op.Resource.ID
	if op.ID != "" && op.Status != "succeeded" {
		done, err := r.c.WaitOperation(ctx, op.ID, createTimeout)
		if err != nil {
			apiError(&resp.Diagnostics, "Création du réseau privé en échec", err)
			return
		}
		id = done.Resource.ID
	}
	n, err := r.get(ctx, id)
	if err != nil {
		apiError(&resp.Diagnostics, "Lecture du réseau privé impossible", err)
		return
	}
	plan.fill(n)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *networkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var st networkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	n, err := r.get(ctx, st.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiError(&resp.Diagnostics, "Lecture du réseau privé impossible", err)
		return
	}
	st.fill(n)
	resp.Diagnostics.Append(resp.State.Set(ctx, &st)...)
}

func (r *networkResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, st networkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var n apiNetwork
	if err := r.c.Do(ctx, http.MethodPatch, "/network/private-networks/"+st.ID.ValueString(), map[string]any{"name": plan.Name.ValueString()}, &n); err != nil {
		apiError(&resp.Diagnostics, "Modification du réseau privé impossible", err)
		return
	}
	plan.ID = st.ID
	plan.fill(&n)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *networkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var st networkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var op client.Operation
	if err := r.c.Do(ctx, http.MethodDelete, "/network/private-networks/"+st.ID.ValueString(), nil, &op); err != nil {
		if !client.IsNotFound(err) {
			apiError(&resp.Diagnostics, "Suppression du réseau privé impossible", err)
		}
		return
	}
	if op.ID != "" && op.Status != "succeeded" {
		if _, err := r.c.WaitOperation(ctx, op.ID, deleteTimeout); err != nil {
			apiError(&resp.Diagnostics, "Suppression du réseau privé en échec", err)
		}
	}
}

func (r *networkResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
