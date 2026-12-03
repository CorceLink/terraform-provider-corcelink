package provider

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

var (
	_ resource.Resource                = &dnsZoneResource{}
	_ resource.ResourceWithImportState = &dnsZoneResource{}
)

// NewDNSZoneResource : corcelink_dns_zone (API 1.44.0).
func NewDNSZoneResource() resource.Resource { return &dnsZoneResource{} }

type dnsZoneResource struct{ c *client.Client }

type dnsZoneModel struct {
	ID                types.String `tfsdk:"id"`
	Name              types.String `tfsdk:"name"`
	Reference         types.String `tfsdk:"reference"`
	Status            types.String `tfsdk:"status"`
	Origin            types.String `tfsdk:"origin"`
	Nameservers       types.List   `tfsdk:"nameservers"`
	DNSSEC            types.String `tfsdk:"dnssec"`
	VerificationName  types.String `tfsdk:"verification_name"`
	VerificationValue types.String `tfsdk:"verification_value"`
}

type apiDNSZone struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Status       string   `json:"status"`
	Origin       string   `json:"origin"`
	Reference    *string  `json:"reference"`
	Nameservers  []string `json:"nameservers"`
	DNSSEC       string   `json:"dnssec"`
	Verification *struct {
		Name  string `json:"name"`
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"verification"`
}

func (r *dnsZoneResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dns_zone"
}

func (r *dnsZoneResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Zone DNS hébergée par CorceLink. Domaine du compte qui utilise les serveurs de noms CorceLink : zone active dès sa création. " +
			"Domaine enregistré ailleurs : zone en attente (`pending_verification`) jusqu'à la preuve, un enregistrement TXT (`verification_name`, " +
			"`verification_value`) publié chez l'hébergeur DNS actuel puis vérifié depuis l'espace client ou par `corcelink dns zones verify`. " +
			"Supprimer la zone retire tous ses enregistrements : le domaine ne répond plus.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Nom de la zone."},
			"name": schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Nom de domaine (`rubinelle-formation.fr`), sans point final."},
			"reference": schema.StringAttribute{Optional: true, PlanModifiers: replace,
				MarkdownDescription: "Référence de revente (compte revendeur seulement) : 1 à 64 caractères, lettres, chiffres et `. _ : -`."},
			"status": schema.StringAttribute{Computed: true, MarkdownDescription: "`active` ou `pending_verification`."},
			"origin": schema.StringAttribute{Computed: true, PlanModifiers: keep,
				MarkdownDescription: "`domain` (domaine du compte), `external` (enregistré ailleurs) ou `manual` (rattachée par CorceLink)."},
			"nameservers": schema.ListAttribute{Computed: true, ElementType: types.StringType, PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
				MarkdownDescription: "Serveurs de noms CorceLink, à déclarer chez le registre du domaine."},
			"dnssec": schema.StringAttribute{Computed: true, MarkdownDescription: "`off`, `signing`, `active` ou `disabling`."},
			"verification_name": schema.StringAttribute{Computed: true,
				MarkdownDescription: "Zone en attente : nom de l'enregistrement TXT de preuve. Vide une fois la zone active."},
			"verification_value": schema.StringAttribute{Computed: true,
				MarkdownDescription: "Zone en attente : valeur de l'enregistrement TXT de preuve. Vide une fois la zone active."},
		},
	}
}

func (r *dnsZoneResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (m *dnsZoneModel) fill(ctx context.Context, z *apiDNSZone) {
	m.ID = types.StringValue(z.Name)
	m.Name = types.StringValue(z.Name)
	if z.Reference != nil && *z.Reference != "" {
		m.Reference = types.StringValue(*z.Reference)
	} else {
		m.Reference = types.StringNull()
	}
	m.Status = types.StringValue(z.Status)
	m.Origin = types.StringValue(z.Origin)
	ns := z.Nameservers
	if ns == nil {
		ns = []string{}
	}
	m.Nameservers, _ = types.ListValueFrom(ctx, types.StringType, ns)
	m.DNSSEC = types.StringValue(z.DNSSEC)
	m.VerificationName, m.VerificationValue = types.StringValue(""), types.StringValue("")
	if z.Verification != nil {
		m.VerificationName = types.StringValue(z.Verification.Name)
		m.VerificationValue = types.StringValue(z.Verification.Value)
	}
}

// zoneName : nom d'une zone tel que l'API le rend (minuscules, sans point final).
func zoneName(s string) string { return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".") }

func (r *dnsZoneResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan dnsZoneModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := map[string]any{"name": plan.Name.ValueString()}
	if !plan.Reference.IsNull() && !plan.Reference.IsUnknown() {
		in["reference"] = plan.Reference.ValueString()
	}
	var z apiDNSZone
	if err := r.c.Do(ctx, http.MethodPost, "/dns/zones", in, &z); err != nil {
		apiError(&resp.Diagnostics, "Création de la zone DNS impossible", err)
		return
	}
	written := plan.Name.ValueString()
	plan.fill(ctx, &z)
	if zoneName(written) == z.Name {
		plan.Name = types.StringValue(written) // la valeur écrite est gardée (majuscules, point final)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if z.Status == "pending_verification" {
		resp.Diagnostics.AddWarning("Zone DNS en attente de preuve",
			"Publiez chez l'hébergeur DNS actuel du domaine l'enregistrement TXT "+z.Verification.Name+" = "+z.Verification.Value+
				", puis vérifiez la zone depuis l'espace client ou avec `corcelink dns zones verify "+z.Name+"`. Ses enregistrements ne peuvent être écrits qu'ensuite.")
	}
}

func (r *dnsZoneResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var st dnsZoneModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var z apiDNSZone
	if err := r.c.Do(ctx, http.MethodGet, "/dns/zones/"+url.PathEscape(zoneName(st.ID.ValueString())), nil, &z); err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiError(&resp.Diagnostics, "Lecture de la zone DNS impossible", err)
		return
	}
	written := st.Name.ValueString()
	st.fill(ctx, &z)
	if written != "" && zoneName(written) == z.Name {
		st.Name = types.StringValue(written)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &st)...)
}

// Update : rien ne change en place (nom et référence remplacent la zone).
func (r *dnsZoneResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan dnsZoneModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *dnsZoneResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var st dnsZoneModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.c.Do(ctx, http.MethodDelete, "/dns/zones/"+url.PathEscape(zoneName(st.ID.ValueString()))+"?confirm=true", nil, nil); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "Suppression de la zone DNS impossible", err)
	}
}

// ImportState : terraform import corcelink_dns_zone.exemple rubinelle-formation.fr
func (r *dnsZoneResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), zoneName(req.ID))...)
}
