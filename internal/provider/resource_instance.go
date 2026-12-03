package provider

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

var (
	_ resource.Resource                = &instanceResource{}
	_ resource.ResourceWithImportState = &instanceResource{}
)

// NewInstanceResource : corcelink_cloud_instance.
func NewInstanceResource() resource.Resource { return &instanceResource{} }

type instanceResource struct{ c *client.Client }

type instanceModel struct {
	ID             types.String `tfsdk:"id"`
	ProjectID      types.String `tfsdk:"project_id"`
	Name           types.String `tfsdk:"name"`
	Type           types.String `tfsdk:"type"`
	Image          types.String `tfsdk:"image"`
	SSHKeyIDs      types.List   `tfsdk:"ssh_key_ids"`
	PublicIPv4     types.String `tfsdk:"public_ipv4"`
	PrivateNetwork types.Object `tfsdk:"private_network"`
	Tags           types.Map    `tfsdk:"tags"`
	Protected      types.Bool   `tfsdk:"protected"`
	AutoBackup     types.Bool   `tfsdk:"auto_backup"`
	Interruptible  types.Bool   `tfsdk:"interruptible"`
	UserData       types.String `tfsdk:"user_data"`
	ResellerRef    types.String `tfsdk:"reseller_ref"`
	Status         types.String `tfsdk:"status"`
	Zone           types.String `tfsdk:"zone"`
	User           types.String `tfsdk:"user"`
	IPv4Addresses  types.List   `tfsdk:"ipv4_addresses"`
	IPv6Address    types.String `tfsdk:"ipv6_address"`
	IPv6Prefix     types.String `tfsdk:"ipv6_prefix"`
	PrivateIP      types.String `tfsdk:"private_ip"`
	VCPU           types.Int64  `tfsdk:"vcpu"`
	MemoryGB       types.Int64  `tfsdk:"memory_gb"`
	DiskGB         types.Int64  `tfsdk:"disk_gb"`
	CreatedAt      types.String `tfsdk:"created_at"`
	Application    types.Object `tfsdk:"application"`
	AppStatus      types.String `tfsdk:"application_status"`
	AppAdminURL    types.String `tfsdk:"application_admin_url"`
}

var pnAttrTypes = map[string]attr.Type{"id": types.StringType, "ip": types.StringType}

// appAttrTypes : application en un clic (API 1.44.0).
var appAttrTypes = map[string]attr.Type{"id": types.StringType, "domain": types.StringType}

type apiInstance struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	ProjectID string            `json:"project_id"`
	Zone      *string           `json:"zone"`
	Region    *string           `json:"region"`
	Type      string            `json:"type"`
	Image     string            `json:"image"`
	User      *string           `json:"user"`
	Status    string            `json:"status"`
	VCPU      int64             `json:"vcpu"`
	MemoryGB  int64             `json:"memory_gb"`
	DiskGB    int64             `json:"disk_gb"`
	IPv4      []string          `json:"ipv4"`
	Protected bool              `json:"protected"`
	Tags      map[string]string `json:"tags"`
	IPv6      *struct {
		Prefix  string `json:"prefix"`
		Address string `json:"address"`
	} `json:"ipv6"`
	PrivateNetworks []struct {
		ID      string `json:"id"`
		Address string `json:"address"`
	} `json:"private_networks"`
	Interruptible bool `json:"interruptible"`
	AutoBackup    *struct {
		Enabled bool `json:"enabled"`
	} `json:"auto_backup"`
	Operation   *string `json:"operation"`
	CreatedAt   string  `json:"created_at"`
	ResellerRef *string `json:"reseller_ref"`
	Application *struct {
		Application string  `json:"application"`
		Status      string  `json:"status"`
		Domain      *string `json:"domain"`
		AdminURL    *string `json:"admin_url"`
	} `json:"application"`
}

func (r *instanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloud_instance"
}

func (r *instanceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Instance du cloud public. Créée, elle est attendue jusqu'à `running`. Le type se change en place (arrêt, changement, redémarrage : " +
			"une minute environ) ; étiquettes, protection et sauvegarde automatique aussi. Le reste remplace l'instance. Comptée à l'heure sur le crédit du cloud, " +
			"jamais plus que le prix du mois de son type.",
		Attributes: map[string]schema.Attribute{
			"id":         schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Identifiant (`ins-…`)."},
			"project_id": schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Projet (`prj-…`)."},
			"name":       schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Nom : minuscules, chiffres et tirets."},
			"type":       schema.StringAttribute{Required: true, MarkdownDescription: "Type (`e1-2`, `g1-4`…) : voir la source de données `corcelink_cloud_instance_types`. Changé en place."},
			"image": schema.StringAttribute{Required: true, PlanModifiers: replace,
				MarkdownDescription: "Système (`debian-13`, `ubuntu-24.04`…), image personnalisée `img-…` ou snapshot `snap-…` du projet."},
			"ssh_key_ids": schema.ListAttribute{Required: true, ElementType: types.StringType, PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
				MarkdownDescription: "Clés SSH (`sshk-…`) posées à la création."},
			"public_ipv4": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("new"), PlanModifiers: replace,
				MarkdownDescription: "`new` (par défaut) : une IPv4 publique nouvelle (2,50 € par mois au plus) ; `none` : IPv6 seulement ; `pip-…` : une IPv4 réservée du projet."},
			"private_network": schema.SingleNestedAttribute{Optional: true, PlanModifiers: []planmodifier.Object{objectplanmodifier.RequiresReplace()},
				MarkdownDescription: "Réseau privé du projet rejoint à la création.",
				Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{Required: true, MarkdownDescription: "Réseau (`pn-…`)."},
					"ip": schema.StringAttribute{Optional: true, MarkdownDescription: "Adresse dans le réseau ; à défaut, la première libre."},
				}},
			"tags": schema.MapAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: "Étiquettes `clé = valeur`, 10 au plus."},
			"protected": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				MarkdownDescription: "Protection contre la suppression : à retirer (`false`) avant de détruire l'instance."},
			"auto_backup": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				MarkdownDescription: "Sauvegarde automatique : un snapshot chaque nuit, les 7 derniers gardés, au prix des snapshots."},
			"interruptible": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
				MarkdownDescription: "Instance interruptible, moins 60 % (familles e1, g1, b1, c1, m1) : arrêtée avec un préavis de 2 minutes quand la place manque."},
			"user_data": schema.StringAttribute{Optional: true, Sensitive: true, PlanModifiers: replace,
				MarkdownDescription: "Script cloud-init du premier démarrage (16 Ko au plus). Jamais relu : seule son empreinte est gardée par CorceLink."},
			"reseller_ref": schema.StringAttribute{Optional: true,
				MarkdownDescription: "Référence de revente (compte revendeur seulement, obligatoire pour lui) : 1 à 64 caractères, lettres, chiffres et `. _ : -`. Modifiable en place."},
			"status": schema.StringAttribute{Computed: true, MarkdownDescription: "`creating`, `running`, `stopped`, `suspended`, `deleting`, `error`."},
			"zone":   schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"user":   schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Utilisateur SSH du système (`debian`, `ubuntu`…)."},
			"ipv4_addresses": schema.ListAttribute{Computed: true, ElementType: types.StringType,
				MarkdownDescription: "IPv4 publiques attachées."},
			"ipv6_address": schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"ipv6_prefix":  schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Le /64 de l'instance."},
			"private_ip":   schema.StringAttribute{Computed: true, MarkdownDescription: "Adresse dans le réseau privé, s'il y en a un."},
			"vcpu":         schema.Int64Attribute{Computed: true},
			"memory_gb":    schema.Int64Attribute{Computed: true},
			"disk_gb":      schema.Int64Attribute{Computed: true},
			"created_at":   schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"application": schema.SingleNestedAttribute{Optional: true, PlanModifiers: []planmodifier.Object{objectplanmodifier.RequiresReplace()},
				MarkdownDescription: "Application en un clic installée au premier démarrage (API 1.44.0) : `docker`, `wordpress`, `lamp`, `lemp`, `nodejs`, `coolify`, `n8n`, " +
					"`uptime-kuma`, `forgejo` ou `wireguard` (catalogue : `corcelink catalog applications list`). L'image doit être l'une de ses bases (Debian 13, Ubuntu LTS). " +
					"Les identifiants générés se lisent une seule fois depuis l'espace client. Changer d'application remplace l'instance.",
				Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{Required: true, MarkdownDescription: "Identifiant du catalogue (`wordpress`…)."},
					"domain": schema.StringAttribute{Optional: true,
						MarkdownDescription: "Nom de domaine de l'application. Si sa zone est chez CorceLink, enregistrements A et AAAA posés et certificat HTTPS demandé."},
				}},
			"application_status": schema.StringAttribute{Computed: true,
				MarkdownDescription: "`pending`, `installing`, `ready` ou `failed` à la dernière lecture ; vide sans application. L'installation continue après `terraform apply`."},
			"application_admin_url": schema.StringAttribute{Computed: true, MarkdownDescription: "Adresse d'administration de l'application, une fois prête."},
		},
	}
}

func (r *instanceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (m *instanceModel) fill(ctx context.Context, i *apiInstance) {
	m.ID = types.StringValue(i.ID)
	m.ProjectID = types.StringValue(i.ProjectID)
	m.Name = types.StringValue(i.Name)
	m.Type = types.StringValue(i.Type)
	if m.Image.IsNull() || m.Image.IsUnknown() {
		m.Image = types.StringValue(i.Image) // depuis une image ou un snapshot, l'API donne le système : la valeur écrite est gardée
	}
	m.Status = types.StringValue(i.Status)
	zone := ""
	if i.Zone != nil {
		zone = *i.Zone
	} else if i.Region != nil {
		zone = *i.Region
	}
	m.Zone = types.StringValue(zone)
	user := ""
	if i.User != nil {
		user = *i.User
	}
	m.User = types.StringValue(user)
	v4 := i.IPv4
	if v4 == nil {
		v4 = []string{}
	}
	m.IPv4Addresses, _ = types.ListValueFrom(ctx, types.StringType, v4)
	if i.IPv6 != nil {
		m.IPv6Address = types.StringValue(i.IPv6.Address)
		m.IPv6Prefix = types.StringValue(i.IPv6.Prefix)
	} else {
		m.IPv6Address = types.StringValue("")
		m.IPv6Prefix = types.StringValue("")
	}
	m.PrivateIP = types.StringValue("")
	if len(i.PrivateNetworks) > 0 {
		m.PrivateIP = types.StringValue(i.PrivateNetworks[0].Address)
		if m.PrivateNetwork.IsNull() || m.PrivateNetwork.IsUnknown() {
			// Import : le réseau lu, l'adresse comme donnée
			m.PrivateNetwork = types.ObjectValueMust(pnAttrTypes, map[string]attr.Value{"id": types.StringValue(i.PrivateNetworks[0].ID), "ip": types.StringValue(i.PrivateNetworks[0].Address)})
		}
	}
	if len(i.Tags) > 0 || !m.Tags.IsNull() {
		tags := i.Tags
		if tags == nil {
			tags = map[string]string{}
		}
		m.Tags, _ = types.MapValueFrom(ctx, types.StringType, tags)
	}
	m.Protected = types.BoolValue(i.Protected)
	m.Interruptible = types.BoolValue(i.Interruptible)
	m.AutoBackup = types.BoolValue(i.AutoBackup != nil && i.AutoBackup.Enabled)
	m.VCPU = types.Int64Value(i.VCPU)
	m.MemoryGB = types.Int64Value(i.MemoryGB)
	m.DiskGB = types.Int64Value(i.DiskGB)
	m.CreatedAt = types.StringValue(i.CreatedAt)
	m.AppStatus, m.AppAdminURL = types.StringValue(""), types.StringValue("")
	if a := i.Application; a != nil {
		m.AppStatus = types.StringValue(a.Status)
		if a.AdminURL != nil {
			m.AppAdminURL = types.StringValue(*a.AdminURL)
		}
		if m.Application.IsNull() || m.Application.IsUnknown() {
			// Import : l'application lue
			dom := types.StringNull()
			if a.Domain != nil && *a.Domain != "" {
				dom = types.StringValue(*a.Domain)
			}
			m.Application = types.ObjectValueMust(appAttrTypes, map[string]attr.Value{"id": types.StringValue(a.Application), "domain": dom})
		}
	}
	if m.Application.IsUnknown() {
		m.Application = types.ObjectNull(appAttrTypes)
	}
	if i.ResellerRef != nil && *i.ResellerRef != "" {
		m.ResellerRef = types.StringValue(*i.ResellerRef)
	} else {
		m.ResellerRef = types.StringNull() // compte qui n'est pas revendeur, ou instance sans référence
	}
	if m.PublicIPv4.IsNull() || m.PublicIPv4.IsUnknown() {
		if len(i.IPv4) > 0 {
			m.PublicIPv4 = types.StringValue("new")
		} else {
			m.PublicIPv4 = types.StringValue("none")
		}
	}
}

func (r *instanceResource) get(ctx context.Context, id string) (*apiInstance, error) {
	var i apiInstance
	if err := r.c.Do(ctx, http.MethodGet, "/cloud/instances/"+id, nil, &i); err != nil {
		return nil, err
	}
	return &i, nil
}

// settle attend la fin d'une création ou d'un changement : running ou stopped, sans opération en cours.
func (r *instanceResource) settle(ctx context.Context, id string, timeout time.Duration) (*apiInstance, error) {
	var last *apiInstance
	err := r.c.WaitFor(ctx, timeout, func() (bool, error) {
		i, err := r.get(ctx, id)
		if err != nil {
			return false, err
		}
		last = i
		if i.Status == "error" {
			return false, fmt.Errorf("instance %s en erreur", id)
		}
		return (i.Status == "running" || i.Status == "stopped") && (i.Operation == nil || *i.Operation == ""), nil
	})
	return last, err
}

func (r *instanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan instanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var keys []string
	resp.Diagnostics.Append(plan.SSHKeyIDs.ElementsAs(ctx, &keys, false)...)
	in := map[string]any{"project_id": plan.ProjectID.ValueString(), "name": plan.Name.ValueString(), "type": plan.Type.ValueString(), "image": plan.Image.ValueString(),
		"ssh_key_ids": keys, "protected": plan.Protected.ValueBool(), "auto_backup": plan.AutoBackup.ValueBool(), "interruptible": plan.Interruptible.ValueBool()}
	switch v := plan.PublicIPv4.ValueString(); v {
	case "none":
		in["ipv4"] = nil
	case "", "new":
		in["ipv4"] = "new"
	default:
		in["ipv4"] = v
	}
	if !plan.PrivateNetwork.IsNull() && !plan.PrivateNetwork.IsUnknown() {
		at := plan.PrivateNetwork.Attributes()
		pn := map[string]any{"id": at["id"].(types.String).ValueString()}
		if ip, ok := at["ip"].(types.String); ok && !ip.IsNull() && !ip.IsUnknown() && ip.ValueString() != "" {
			pn["ip"] = ip.ValueString()
		}
		in["private_network"] = pn
	}
	if !plan.Tags.IsNull() && !plan.Tags.IsUnknown() {
		tags := map[string]string{}
		resp.Diagnostics.Append(plan.Tags.ElementsAs(ctx, &tags, false)...)
		in["tags"] = tags
	}
	if !plan.UserData.IsNull() && !plan.UserData.IsUnknown() {
		in["user_data"] = plan.UserData.ValueString()
	}
	if !plan.Application.IsNull() && !plan.Application.IsUnknown() {
		at := plan.Application.Attributes()
		app := map[string]any{"id": at["id"].(types.String).ValueString()}
		if d, ok := at["domain"].(types.String); ok && !d.IsNull() && !d.IsUnknown() && d.ValueString() != "" {
			app["domain"] = d.ValueString()
		}
		in["application"] = app
	}
	if !plan.ResellerRef.IsNull() && !plan.ResellerRef.IsUnknown() {
		in["reseller_ref"] = plan.ResellerRef.ValueString()
	}
	if resp.Diagnostics.HasError() {
		return
	}
	var i apiInstance
	if err := r.c.Do(ctx, http.MethodPost, "/cloud/instances", in, &i); err != nil {
		apiError(&resp.Diagnostics, "Création de l'instance impossible", err)
		return
	}
	// L'identifiant d'abord dans l'état : une attente interrompue n'oublie pas l'instance
	plan.ID = types.StringValue(i.ID)
	plan.fill(ctx, &i)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	done, err := r.settle(ctx, i.ID, createTimeout)
	if done != nil {
		plan.fill(ctx, done)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
	if err != nil {
		apiError(&resp.Diagnostics, "Instance "+i.ID+" pas prête", err)
	}
}

func (r *instanceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var st instanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	i, err := r.get(ctx, st.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiError(&resp.Diagnostics, "Lecture de l'instance impossible", err)
		return
	}
	if i.Status == "deleted" {
		resp.State.RemoveResource(ctx)
		return
	}
	st.fill(ctx, i)
	resp.Diagnostics.Append(resp.State.Set(ctx, &st)...)
}

func (r *instanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, st instanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := st.ID.ValueString()
	// Changement de type : arrêt, nouveau type, redémarrage si elle tournait
	if plan.Type.ValueString() != st.Type.ValueString() {
		var i apiInstance
		if err := r.c.Do(ctx, http.MethodPost, "/cloud/instances/"+id+"/resize", map[string]any{"type": plan.Type.ValueString()}, &i); err != nil {
			apiError(&resp.Diagnostics, "Changement de type impossible", err)
			return
		}
		if _, err := r.settle(ctx, id, createTimeout); err != nil {
			apiError(&resp.Diagnostics, "Changement de type pas terminé", err)
			return
		}
	}
	patch := map[string]any{}
	if !plan.Protected.Equal(st.Protected) {
		patch["protected"] = plan.Protected.ValueBool()
	}
	if !plan.AutoBackup.Equal(st.AutoBackup) {
		patch["auto_backup"] = plan.AutoBackup.ValueBool()
	}
	if !plan.Tags.Equal(st.Tags) {
		tags := map[string]string{}
		if !plan.Tags.IsNull() && !plan.Tags.IsUnknown() {
			resp.Diagnostics.Append(plan.Tags.ElementsAs(ctx, &tags, false)...)
		}
		patch["tags"] = tags
	}
	if !plan.ResellerRef.Equal(st.ResellerRef) {
		if plan.ResellerRef.IsNull() {
			patch["reseller_ref"] = nil
		} else {
			patch["reseller_ref"] = plan.ResellerRef.ValueString()
		}
	}
	if len(patch) > 0 {
		if err := r.c.Do(ctx, http.MethodPatch, "/cloud/instances/"+id, patch, nil); err != nil {
			apiError(&resp.Diagnostics, "Modification de l'instance impossible", err)
			return
		}
	}
	i, err := r.get(ctx, id)
	if err != nil {
		apiError(&resp.Diagnostics, "Lecture de l'instance impossible", err)
		return
	}
	plan.ID = st.ID
	plan.fill(ctx, i)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *instanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var st instanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := st.ID.ValueString()
	// IPv4 libérées avec l'instance ; volumes gardés ; groupes de sécurité créés pour elle partis avec elle
	err := r.c.Do(ctx, http.MethodDelete, "/cloud/instances/"+id, map[string]any{"confirm": true, "release_ips": true}, nil)
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		apiError(&resp.Diagnostics, "Suppression de l'instance impossible", err)
		return
	}
	err = r.c.WaitFor(ctx, deleteTimeout, func() (bool, error) {
		i, err := r.get(ctx, id)
		if client.IsNotFound(err) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		return i.Status == "deleted", nil
	})
	if err != nil {
		apiError(&resp.Diagnostics, "Suppression de l'instance pas terminée", err)
	}
}

func (r *instanceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
