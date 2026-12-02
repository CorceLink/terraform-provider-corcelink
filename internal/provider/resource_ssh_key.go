package provider

import (
	"context"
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
	_ resource.Resource                = &sshKeyResource{}
	_ resource.ResourceWithImportState = &sshKeyResource{}
)

// NewSSHKeyResource : corcelink_cloud_ssh_key.
func NewSSHKeyResource() resource.Resource { return &sshKeyResource{} }

type sshKeyResource struct{ c *client.Client }

type sshKeyModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	PublicKey   types.String `tfsdk:"public_key"`
	Type        types.String `tfsdk:"type"`
	Fingerprint types.String `tfsdk:"fingerprint"`
}

type apiSSHKey struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"public_key"`
}

func (r *sshKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloud_ssh_key"
}

func (r *sshKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Clé SSH du compte, posée sur les instances créées avec elle. Les instances existantes la gardent quand elle est retirée.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Identifiant (`sshk-…`)."},
			"name":        schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Nom, 64 caractères au plus."},
			"public_key":  schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Clé publique : ed25519, ECDSA, ou RSA de 2048 bits au moins."},
			"type":        schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"fingerprint": schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Empreinte SHA256."},
		},
	}
}

func (r *sshKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (m *sshKeyModel) fill(k *apiSSHKey) {
	m.ID = types.StringValue(k.ID)
	m.Name = types.StringValue(k.Name)
	m.Type = types.StringValue(k.Type)
	m.Fingerprint = types.StringValue(k.Fingerprint)
	// La clé lue peut différer par ses espaces de fin : celle de la configuration est gardée si elle est la même
	if m.PublicKey.IsNull() || m.PublicKey.IsUnknown() || strings.TrimSpace(m.PublicKey.ValueString()) != strings.TrimSpace(k.PublicKey) {
		m.PublicKey = types.StringValue(k.PublicKey)
	}
}

func (r *sshKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan sshKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var k apiSSHKey
	if err := r.c.Do(ctx, http.MethodPost, "/cloud/ssh-keys", map[string]any{"name": plan.Name.ValueString(), "public_key": plan.PublicKey.ValueString()}, &k); err != nil {
		apiError(&resp.Diagnostics, "Ajout de la clé SSH impossible", err)
		return
	}
	plan.fill(&k)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sshKeyResource) find(ctx context.Context, id string) (*apiSSHKey, error) {
	var list struct {
		Data []apiSSHKey `json:"data"`
	}
	if err := r.c.Do(ctx, http.MethodGet, "/cloud/ssh-keys", nil, &list); err != nil {
		return nil, err
	}
	for i := range list.Data {
		if list.Data[i].ID == id {
			return &list.Data[i], nil
		}
	}
	return nil, nil
}

func (r *sshKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var st sshKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	k, err := r.find(ctx, st.ID.ValueString())
	if err != nil {
		apiError(&resp.Diagnostics, "Lecture des clés SSH impossible", err)
		return
	}
	if k == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	st.fill(k)
	resp.Diagnostics.Append(resp.State.Set(ctx, &st)...)
}

func (r *sshKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan sshKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sshKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var st sshKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.c.Do(ctx, http.MethodDelete, "/cloud/ssh-keys/"+st.ID.ValueString(), nil, nil); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "Retrait de la clé SSH impossible", err)
	}
}

func (r *sshKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
