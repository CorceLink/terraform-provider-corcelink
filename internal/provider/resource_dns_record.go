package provider

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

var (
	_ resource.Resource                = &dnsRecordResource{}
	_ resource.ResourceWithImportState = &dnsRecordResource{}
)

// NewDNSRecordResource : corcelink_dns_record (API 1.44.0), un jeu d'enregistrements (toutes les valeurs d'un nom et d'un type).
func NewDNSRecordResource() resource.Resource { return &dnsRecordResource{} }

type dnsRecordResource struct{ c *client.Client }

type dnsRecordModel struct {
	ID                  types.String `tfsdk:"id"`
	Zone                types.String `tfsdk:"zone"`
	Name                types.String `tfsdk:"name"`
	Type                types.String `tfsdk:"type"`
	TTL                 types.Int64  `tfsdk:"ttl"`
	Values              types.Set    `tfsdk:"values"`
	ConfirmEmailRecords types.Bool   `tfsdk:"confirm_email_records"`
	FQDN                types.String `tfsdk:"fqdn"`
	ManagedBy           types.String `tfsdk:"managed_by"`
}

type apiDNSRecord struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	FQDN      string   `json:"fqdn"`
	Type      string   `json:"type"`
	TTL       int64    `json:"ttl"`
	Values    []string `json:"values"`
	ReadOnly  bool     `json:"read_only"`
	ManagedBy *string  `json:"managed_by"`
}

var dnsTypes = []string{"A", "AAAA", "CNAME", "MX", "TXT", "SRV", "CAA", "NS"}

type oneOf []string

func (o oneOf) Description(context.Context) string {
	return "une valeur parmi " + strings.Join(o, ", ")
}
func (o oneOf) MarkdownDescription(c context.Context) string { return o.Description(c) }
func (o oneOf) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	for _, v := range o {
		if req.ConfigValue.ValueString() == v {
			return
		}
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Valeur refusée", fmt.Sprintf("%q : attendu %s (en majuscules)", req.ConfigValue.ValueString(), strings.Join(o, ", ")))
}

func (r *dnsRecordResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dns_record"
}

func (r *dnsRecordResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Jeu d'enregistrements d'une zone DNS CorceLink : toutes les valeurs d'un nom et d'un type, avec un TTL commun. " +
			"TTL et valeurs changent en place ; la zone, le nom et le type remplacent le jeu. Le SOA et les NS de la racine sont gérés par CorceLink. " +
			"Un jeu qui existe déjà se reprend avec `terraform import` (identifiant `zone/nom/TYPE`, par exemple `rubinelle-formation.fr/www/A`).",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "`zone/nom/TYPE`."},
			"zone": schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Nom de la zone (`corcelink_dns_zone.exemple.name`). La zone doit être active."},
			"name": schema.StringAttribute{Required: true, PlanModifiers: replace,
				MarkdownDescription: "Nom relatif à la zone (`www`, `_dmarc`, `*.app`), `@` pour la racine."},
			"type": schema.StringAttribute{Required: true, PlanModifiers: replace, Validators: []validator.String{oneOf(dnsTypes)},
				MarkdownDescription: "`A`, `AAAA`, `CNAME`, `MX`, `TXT`, `SRV`, `CAA` ou `NS`."},
			"ttl": schema.Int64Attribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				MarkdownDescription: "Durée en cache, de 60 à 86400 secondes (300 si absent)."},
			"values": schema.SetAttribute{Required: true, ElementType: types.StringType,
				MarkdownDescription: "Valeurs du jeu, une par enregistrement : `203.0.113.20`, `10 mx.exemple.fr`, `10 5 5060 sip.exemple.fr`, `0 issue \"letsencrypt.org\"`. " +
					"TXT sans guillemets, découpé automatiquement au-delà de 255 caractères. 100 au plus."},
			"confirm_email_records": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				MarkdownDescription: "Confirme la modification ou la suppression d'enregistrements posés par la messagerie de CorceLink (MX, SPF, DKIM, DMARC) ; refusée sans elle."},
			"fqdn": schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Nom complet (`www.rubinelle-formation.fr`)."},
			"managed_by": schema.StringAttribute{Computed: true,
				MarkdownDescription: "`email` si des valeurs ont été posées par la messagerie de CorceLink, vide sinon."},
		},
	}
}

func (r *dnsRecordResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = clientOf(req.ProviderData, &resp.Diagnostics)
}

var (
	caaRe   = regexp.MustCompile(`^(\d+)\s+(\S+)\s+"?(.*?)"?$`)
	quoteRe = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
)

// normValue : une valeur comme l'API la rend, pour comparer la configuration à la lecture sans fausse différence
// (point final, majuscules, IPv6 abrégée, priorité MX par défaut, TXT entre guillemets…).
func normValue(typ, v string) string {
	v = strings.TrimSpace(v)
	host := func(h string) string {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "." {
			return h
		}
		return strings.TrimSuffix(h, ".")
	}
	switch typ {
	case "AAAA":
		if ip := net.ParseIP(v); ip != nil {
			return ip.String()
		}
	case "CNAME", "NS":
		return host(v)
	case "MX", "SRV":
		t := strings.Fields(v)
		if typ == "MX" && len(t) == 1 {
			t = []string{"10", t[0]}
		}
		if len(t) > 0 {
			t[len(t)-1] = host(t[len(t)-1])
		}
		return strings.Join(t, " ")
	case "TXT":
		if strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`) {
			var b strings.Builder
			for _, m := range quoteRe.FindAllStringSubmatch(v, -1) {
				b.WriteString(strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(m[1]))
			}
			return b.String()
		}
	case "CAA":
		if m := caaRe.FindStringSubmatch(v); m != nil {
			return m[1] + " " + strings.ToLower(m[2]) + " " + strings.TrimSpace(m[3])
		}
	}
	return v
}

func sameValues(typ string, a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	na, nb := make([]string, len(a)), make([]string, len(b))
	for i := range a {
		na[i] = normValue(typ, a[i])
	}
	for i := range b {
		nb[i] = normValue(typ, b[i])
	}
	sort.Strings(na)
	sort.Strings(nb)
	for i := range na {
		if na[i] != nb[i] {
			return false
		}
	}
	return true
}

func (m *dnsRecordModel) fill(ctx context.Context, zone string, rr *apiDNSRecord) {
	m.ID = types.StringValue(zone + "/" + rr.Name + "/" + rr.Type)
	m.Zone = types.StringValue(zone)
	m.Name = types.StringValue(rr.Name)
	m.Type = types.StringValue(rr.Type)
	m.TTL = types.Int64Value(rr.TTL)
	m.FQDN = types.StringValue(rr.FQDN)
	m.ManagedBy = types.StringValue("")
	if rr.ManagedBy != nil {
		m.ManagedBy = types.StringValue(*rr.ManagedBy)
	}
	// Les valeurs écrites sont gardées quand l'API rend les mêmes sous une autre forme
	var cur []string
	if !m.Values.IsNull() && !m.Values.IsUnknown() {
		_ = m.Values.ElementsAs(ctx, &cur, false)
	}
	if cur == nil || !sameValues(rr.Type, cur, rr.Values) {
		vals := rr.Values
		if vals == nil {
			vals = []string{}
		}
		m.Values, _ = types.SetValueFrom(ctx, types.StringType, vals)
	}
	if m.ConfirmEmailRecords.IsNull() || m.ConfirmEmailRecords.IsUnknown() {
		m.ConfirmEmailRecords = types.BoolValue(false)
	}
}

// keepWritten : zone et nom écrits gardés quand ils désignent le même jeu (majuscules, point final, nom complet).
func (m *dnsRecordModel) keepWritten(zone, name string) {
	if zone != "" && zoneName(zone) == m.Zone.ValueString() {
		m.Zone = types.StringValue(zone)
	}
	if name != "" && relName(name, m.Zone.ValueString()) == m.Name.ValueString() {
		m.Name = types.StringValue(name)
	}
}

// relName : nom relatif à la zone, comme l'API le rend.
func relName(n, zone string) string {
	n = strings.ToLower(strings.TrimSpace(n))
	zone = zoneName(zone)
	if n == "" || n == "@" || n == zone+"." || n == zone {
		return "@"
	}
	n = strings.TrimSuffix(n, ".")
	return strings.TrimSuffix(n, "."+zone)
}

func recordPath(zone, name, typ string) string {
	return "/dns/zones/" + url.PathEscape(zoneName(zone)) + "/records/" + url.PathEscape(relName(name, zone)) + "/" + url.PathEscape(typ)
}

func (r *dnsRecordResource) body(ctx context.Context, plan *dnsRecordModel) (map[string]any, bool) {
	var vals []string
	if d := plan.Values.ElementsAs(ctx, &vals, false); d.HasError() {
		return nil, false
	}
	in := map[string]any{"values": vals}
	if !plan.TTL.IsNull() && !plan.TTL.IsUnknown() {
		in["ttl"] = plan.TTL.ValueInt64()
	}
	if plan.ConfirmEmailRecords.ValueBool() {
		in["confirm_email_records"] = true
	}
	return in, true
}

func (r *dnsRecordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan dnsRecordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in, ok := r.body(ctx, &plan)
	if !ok {
		resp.Diagnostics.AddError("Valeurs illisibles", "values")
		return
	}
	in["name"] = plan.Name.ValueString()
	in["type"] = plan.Type.ValueString()
	zone := plan.Zone.ValueString()
	var rr apiDNSRecord
	if err := r.c.Do(ctx, http.MethodPost, "/dns/zones/"+url.PathEscape(zoneName(zone))+"/records", in, &rr); err != nil {
		if e, ok := err.(*client.APIError); ok && e.Code == "dns_record_exists" {
			resp.Diagnostics.AddError("Ce jeu d'enregistrements existe déjà",
				fmt.Sprintf("%s. Reprenez-le dans Terraform : terraform import <adresse> %s/%s/%s", err, zoneName(zone), relName(plan.Name.ValueString(), zone), plan.Type.ValueString()))
			return
		}
		apiError(&resp.Diagnostics, "Création du jeu d'enregistrements impossible", err)
		return
	}
	written := plan.Name.ValueString()
	plan.fill(ctx, zoneName(zone), &rr)
	plan.keepWritten(zone, written)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *dnsRecordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var st dnsRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	zone, name, typ := st.Zone.ValueString(), st.Name.ValueString(), st.Type.ValueString()
	if zone == "" || typ == "" {
		// Import : l'identifiant seul
		p := strings.Split(st.ID.ValueString(), "/")
		if len(p) != 3 {
			resp.Diagnostics.AddError("Identifiant illisible", "attendu zone/nom/TYPE, par exemple rubinelle-formation.fr/www/A")
			return
		}
		zone, name, typ = p[0], p[1], strings.ToUpper(p[2])
	}
	var rr apiDNSRecord
	if err := r.c.Do(ctx, http.MethodGet, recordPath(zone, name, typ), nil, &rr); err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiError(&resp.Diagnostics, "Lecture du jeu d'enregistrements impossible", err)
		return
	}
	writtenZone, writtenName := st.Zone.ValueString(), st.Name.ValueString()
	st.fill(ctx, zoneName(zone), &rr)
	st.keepWritten(writtenZone, writtenName)
	resp.Diagnostics.Append(resp.State.Set(ctx, &st)...)
}

func (r *dnsRecordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, st dnsRecordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in, ok := r.body(ctx, &plan)
	if !ok {
		resp.Diagnostics.AddError("Valeurs illisibles", "values")
		return
	}
	if _, has := in["ttl"]; !has {
		in["ttl"] = st.TTL.ValueInt64() // TTL retiré de la configuration : celui en place est gardé
	}
	zone, written := plan.Zone.ValueString(), plan.Name.ValueString()
	var rr apiDNSRecord
	if err := r.c.Do(ctx, http.MethodPut, recordPath(zone, written, plan.Type.ValueString()), in, &rr); err != nil {
		apiError(&resp.Diagnostics, "Modification du jeu d'enregistrements impossible", err)
		return
	}
	plan.fill(ctx, zoneName(zone), &rr)
	plan.keepWritten(zone, written)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *dnsRecordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var st dnsRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p := recordPath(st.Zone.ValueString(), st.Name.ValueString(), st.Type.ValueString())
	if st.ConfirmEmailRecords.ValueBool() {
		p += "?confirm_email_records=true"
	}
	if err := r.c.Do(ctx, http.MethodDelete, p, nil, nil); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "Suppression du jeu d'enregistrements impossible", err)
	}
}

// ImportState : terraform import corcelink_dns_record.www rubinelle-formation.fr/www/A
func (r *dnsRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	p := strings.Split(req.ID, "/")
	if len(p) != 3 || p[0] == "" || p[1] == "" || p[2] == "" {
		resp.Diagnostics.AddError("Identifiant illisible", "attendu zone/nom/TYPE, par exemple rubinelle-formation.fr/www/A ou rubinelle-formation.fr/@/MX")
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
