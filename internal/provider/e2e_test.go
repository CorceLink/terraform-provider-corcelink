//go:build e2e

// Essai de bout en bout : le fournisseur, par le protocole de Terraform (plan puis application, comme le fait
// terraform), contre une API CorceLink réelle ou celle du banc (tests/terraform/serveur-api.php). Crée un projet, une
// clé SSH, un réseau privé et une instance dans ce réseau, change le type et les étiquettes en place, puis détruit tout.
//
//	CORCELINK_API_ENDPOINT=http://127.0.0.1:8765/v1 CORCELINK_API_KEY=… go test -tags e2e -run TestBoutEnBout -v ./internal/provider/
package provider

import (
	"context"
	"math/big"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

type harness struct {
	t       *testing.T
	ctx     context.Context
	srv     tfprotov6.ProviderServer
	schemas map[string]*tfprotov6.Schema
	data    map[string]*tfprotov6.Schema
}

func newHarness(t *testing.T) *harness { return newHarnessKey(t, os.Getenv("CORCELINK_API_KEY")) }

func newHarnessKey(t *testing.T, key string) *harness {
	srv, err := providerserver.NewProtocol6WithError(New("e2e")())()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, ctx: context.Background(), srv: srv}
	sch, err := srv.GetProviderSchema(h.ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil || len(sch.Diagnostics) > 0 {
		t.Fatalf("schéma : %v %v", err, sch.Diagnostics)
	}
	h.schemas, h.data = sch.ResourceSchemas, sch.DataSourceSchemas
	pt := sch.Provider.ValueType()
	cfg := tftypes.NewValue(pt, map[string]tftypes.Value{"api_key": tftypes.NewValue(tftypes.String, key),
		"endpoint": tftypes.NewValue(tftypes.String, os.Getenv("CORCELINK_API_ENDPOINT"))})
	dv, _ := tfprotov6.NewDynamicValue(pt, cfg)
	res, err := srv.ConfigureProvider(h.ctx, &tfprotov6.ConfigureProviderRequest{Config: &dv})
	h.diags("configuration", err, res.Diagnostics)
	return h
}

func (h *harness) diags(what string, err error, d []*tfprotov6.Diagnostic) {
	h.t.Helper()
	if err != nil {
		h.t.Fatalf("%s : %v", what, err)
	}
	for _, x := range d {
		if x.Severity == tfprotov6.DiagnosticSeverityError {
			h.t.Fatalf("%s : %s : %s", what, x.Summary, x.Detail)
		}
	}
}

// obj : un objet du schéma, les attributs non donnés à null.
func (h *harness) obj(s *tfprotov6.Schema, vals map[string]tftypes.Value) tftypes.Value {
	typ := s.ValueType().(tftypes.Object)
	all := map[string]tftypes.Value{}
	for k, at := range typ.AttributeTypes {
		if v, ok := vals[k]; ok {
			all[k] = v
		} else {
			all[k] = tftypes.NewValue(at, nil)
		}
	}
	return tftypes.NewValue(typ, all)
}

func (h *harness) dv(s *tfprotov6.Schema, v tftypes.Value) *tfprotov6.DynamicValue {
	d, err := tfprotov6.NewDynamicValue(s.ValueType(), v)
	if err != nil {
		h.t.Fatal(err)
	}
	return &d
}

func (h *harness) val(s *tfprotov6.Schema, d *tfprotov6.DynamicValue) tftypes.Value {
	v, err := d.Unmarshal(s.ValueType())
	if err != nil {
		h.t.Fatal(err)
	}
	return v
}

// proposed : ce que terraform propose, la configuration et, pour un attribut calculé qu'elle ne donne pas, l'état d'avant.
func (h *harness) proposed(s *tfprotov6.Schema, prior, cfg tftypes.Value) tftypes.Value {
	if prior.IsNull() {
		return cfg
	}
	var p, c map[string]tftypes.Value
	_ = prior.As(&p)
	_ = cfg.As(&c)
	out := map[string]tftypes.Value{}
	for _, a := range s.Block.Attributes {
		out[a.Name] = c[a.Name]
		if a.Computed && c[a.Name].IsNull() {
			out[a.Name] = p[a.Name]
		}
	}
	return tftypes.NewValue(s.ValueType(), out)
}

func (h *harness) apply(name string, prior tftypes.Value, cfg map[string]tftypes.Value) tftypes.Value {
	h.t.Helper()
	s := h.schemas[name]
	config := tftypes.NewValue(s.ValueType(), nil)
	prop := config
	if cfg != nil {
		config = h.obj(s, cfg)
		prop = h.proposed(s, prior, config)
	}
	pr, err := h.srv.PlanResourceChange(h.ctx, &tfprotov6.PlanResourceChangeRequest{TypeName: name, PriorState: h.dv(s, prior), ProposedNewState: h.dv(s, prop), Config: h.dv(s, config)})
	h.diags("plan de "+name, err, pr.Diagnostics)
	if len(pr.RequiresReplace) > 0 && !prior.IsNull() && cfg != nil {
		h.t.Fatalf("plan de %s : remplacement demandé (%v)", name, pr.RequiresReplace)
	}
	ar, err := h.srv.ApplyResourceChange(h.ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: h.dv(s, prior), PlannedState: pr.PlannedState, Config: h.dv(s, config)})
	h.diags("application de "+name, err, ar.Diagnostics)
	return h.val(s, ar.NewState)
}

// applyError : l'application doit échouer, avec ce texte dans le diagnostic.
func (h *harness) applyError(name string, cfg map[string]tftypes.Value, want string) {
	h.t.Helper()
	s := h.schemas[name]
	null := tftypes.NewValue(s.ValueType(), nil)
	config := h.obj(s, cfg)
	pr, err := h.srv.PlanResourceChange(h.ctx, &tfprotov6.PlanResourceChangeRequest{TypeName: name, PriorState: h.dv(s, null), ProposedNewState: h.dv(s, config), Config: h.dv(s, config)})
	h.diags("plan de "+name, err, pr.Diagnostics)
	ar, err := h.srv.ApplyResourceChange(h.ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: h.dv(s, null), PlannedState: pr.PlannedState, Config: h.dv(s, config)})
	if err != nil {
		h.t.Fatal(err)
	}
	for _, d := range ar.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError && strings.Contains(d.Summary+" "+d.Detail, want) {
			return
		}
	}
	h.t.Fatalf("échec attendu (%s) : %v", want, ar.Diagnostics)
}

func (h *harness) read(name string, st tftypes.Value) tftypes.Value {
	h.t.Helper()
	s := h.schemas[name]
	rr, err := h.srv.ReadResource(h.ctx, &tfprotov6.ReadResourceRequest{TypeName: name, CurrentState: h.dv(s, st)})
	h.diags("lecture de "+name, err, rr.Diagnostics)
	return h.val(s, rr.NewState)
}

func (h *harness) planNoChange(name string, st tftypes.Value, cfg map[string]tftypes.Value) {
	h.t.Helper()
	s := h.schemas[name]
	config := h.obj(s, cfg)
	pr, err := h.srv.PlanResourceChange(h.ctx, &tfprotov6.PlanResourceChangeRequest{TypeName: name, PriorState: h.dv(s, st), ProposedNewState: h.dv(s, h.proposed(s, st, config)), Config: h.dv(s, config)})
	h.diags("plan de "+name, err, pr.Diagnostics)
	planned := h.val(s, pr.PlannedState)
	if !planned.Equal(st) {
		diffs, _ := st.Diff(planned)
		h.t.Fatalf("plan de %s : des changements après application (%v)", name, diffs)
	}
}

func str(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
func boolv(b bool) tftypes.Value { return tftypes.NewValue(tftypes.Bool, b) }
func get(v tftypes.Value, k string) tftypes.Value {
	var m map[string]tftypes.Value
	_ = v.As(&m)
	return m[k]
}
func gets(v tftypes.Value, k string) string {
	var s string
	_ = get(v, k).As(&s)
	return s
}
func getb(v tftypes.Value, k string) bool {
	var b bool
	_ = get(v, k).As(&b)
	return b
}
func geti(v tftypes.Value, k string) int64 {
	var f big.Float
	_ = get(v, k).As(&f)
	i, _ := f.Int64()
	return i
}

func TestBoutEnBout(t *testing.T) {
	if os.Getenv("CORCELINK_API_KEY") == "" {
		t.Skip("CORCELINK_API_KEY absente")
	}
	h := newHarness(t)
	const (
		P = "corcelink_cloud_project"
		K = "corcelink_cloud_ssh_key"
		N = "corcelink_cloud_private_network"
		I = "corcelink_cloud_instance"
		X = "corcelink_cloud_private_network_peering"
		G = "corcelink_cloud_vpn_gateway"
		C = "corcelink_cloud_vpn_connection"
	)
	null := func(name string) tftypes.Value { return tftypes.NewValue(h.schemas[name].ValueType(), nil) }

	// Source de données : les types
	ds := h.data["corcelink_cloud_instance_types"]
	dr, err := h.srv.ReadDataSource(h.ctx, &tfprotov6.ReadDataSourceRequest{TypeName: "corcelink_cloud_instance_types", Config: h.dv(ds, h.obj(ds, map[string]tftypes.Value{"family": str("e1")}))})
	h.diags("types", err, dr.Diagnostics)
	var types []tftypes.Value
	_ = get(h.val(ds, dr.State), "types").As(&types)
	if len(types) != 5 || gets(types[0], "code") != "e1-1" || !getb(types[0], "orderable") {
		t.Fatalf("types e1 : %v", types)
	}
	t.Logf("types e1 : %d, e1-1 à %s €/h", len(types), gets(types[0], "hourly"))

	project := h.apply(P, null(P), map[string]tftypes.Value{"name": str("tf-essai"), "description": str("Créé par Terraform"), "region": str("fr-lys-1")})
	if gets(project, "id") == "" || gets(project, "region") != "fr-lys-1" {
		t.Fatalf("projet : %v", project)
	}
	t.Logf("projet %s", gets(project, "id"))
	h.planNoChange(P, h.read(P, project), map[string]tftypes.Value{"name": str("tf-essai"), "description": str("Créé par Terraform"), "region": str("fr-lys-1")})

	pub := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcH tf@essai"
	key := h.apply(K, null(K), map[string]tftypes.Value{"name": str("tf-essai"), "public_key": str(pub)})
	if gets(key, "fingerprint") == "" {
		t.Fatalf("clé : %v", key)
	}
	t.Logf("clé %s %s", gets(key, "id"), gets(key, "fingerprint"))

	netCfg := map[string]tftypes.Value{"project_id": get(project, "id"), "name": str("tf-net"), "cidr": str("10.42.0.0/24")}
	network := h.apply(N, null(N), netCfg)
	if gets(network, "status") != "active" || gets(network, "cidr") != "10.42.0.0/24" {
		t.Fatalf("réseau : %v", network)
	}
	t.Logf("réseau %s %s", gets(network, "id"), gets(network, "status"))

	pnType := h.schemas[I].ValueType().(tftypes.Object).AttributeTypes["private_network"]
	tagsType := h.schemas[I].ValueType().(tftypes.Object).AttributeTypes["tags"]
	keysType := h.schemas[I].ValueType().(tftypes.Object).AttributeTypes["ssh_key_ids"]
	insCfg := map[string]tftypes.Value{
		"project_id": get(project, "id"), "name": str("tf-web-1"), "type": str("e1-2"), "image": str("debian-13"),
		"ssh_key_ids":     tftypes.NewValue(keysType, []tftypes.Value{get(key, "id")}),
		"public_ipv4":     str("none"),
		"private_network": tftypes.NewValue(pnType, map[string]tftypes.Value{"id": get(network, "id"), "ip": str("10.42.0.20")}),
		"tags":            tftypes.NewValue(tagsType, map[string]tftypes.Value{"env": str("essai")}),
	}
	// Famille sur demande : refusée, rien de créé (message de l'API rendu tel quel)
	bad := map[string]tftypes.Value{}
	for k, v := range insCfg {
		bad[k] = v
	}
	bad["type"] = str("x1-32")
	bad["name"] = str("tf-x1")
	h.applyError(I, bad, "[type : rejected")
	ins := h.apply(I, null(I), insCfg)
	if gets(ins, "status") != "running" || gets(ins, "private_ip") != "10.42.0.20" || gets(ins, "ipv6_address") == "" || getb(ins, "protected") || getb(ins, "auto_backup") {
		t.Fatalf("instance : %v", ins)
	}
	t.Logf("instance %s %s, %s, %s", gets(ins, "id"), gets(ins, "status"), gets(ins, "private_ip"), gets(ins, "ipv6_address"))
	h.planNoChange(I, h.read(I, ins), insCfg)

	// En place : nouveau type (arrêt, changement, redémarrage), étiquettes, protection
	insCfg["type"] = str("e1-4")
	insCfg["tags"] = tftypes.NewValue(tagsType, map[string]tftypes.Value{"env": str("essai"), "role": str("web")})
	insCfg["protected"] = boolv(true)
	ins = h.apply(I, ins, insCfg)
	if gets(ins, "type") != "e1-4" || geti(ins, "vcpu") != 2 || !getb(ins, "protected") || gets(ins, "status") != "running" {
		t.Fatalf("instance changée : %v", ins)
	}
	t.Logf("instance changée : %s, %d vCPU, protégée", gets(ins, "type"), geti(ins, "vcpu"))
	h.planNoChange(I, h.read(I, ins), insCfg)

	// Destruction : la protection d'abord (comme le demande l'API), puis tout, dans l'ordre inverse
	insCfg["protected"] = boolv(false)
	ins = h.apply(I, ins, insCfg)
	h.apply(I, ins, nil)
	if st := h.read(I, ins); !st.IsNull() {
		t.Fatalf("instance encore là : %v", st)
	}
	// Interconnexion avec un second réseau (1.36.0) : routeur, adresses .4, puis suppression
	net2 := h.apply(N, null(N), map[string]tftypes.Value{"project_id": get(project, "id"), "name": str("tf-data"), "cidr": str("10.43.0.0/24")})
	pcxCfg := map[string]tftypes.Value{"network_id": get(network, "id"), "peer_network_id": get(net2, "id")}
	pcx := h.apply(X, null(X), pcxCfg)
	if !strings.HasPrefix(gets(pcx, "id"), "pcx-") || gets(pcx, "status") != "active" || gets(pcx, "router_address") != "10.42.0.4" || gets(pcx, "peer_router_address") != "10.43.0.4" || gets(pcx, "peer_cidr") != "10.43.0.0/24" {
		t.Fatalf("interconnexion : %v", pcx)
	}
	t.Logf("interconnexion %s %s, routeur %s et %s", gets(pcx, "id"), gets(pcx, "status"), gets(pcx, "router_address"), gets(pcx, "peer_router_address"))
	h.planNoChange(X, h.read(X, pcx), pcxCfg)
	h.apply(X, pcx, nil)
	if st := h.read(X, pcx); !st.IsNull() {
		t.Fatalf("interconnexion encore là : %v", st)
	}
	// VPN site à site (1.37.0) : passerelle (IPv4, adresse .5), une connexion (clé tirée par CorceLink, route), puis suppression
	gwCfg := map[string]tftypes.Value{"network_id": get(network, "id")}
	gw := h.apply(G, null(G), gwCfg)
	if !strings.HasPrefix(gets(gw, "id"), "vgw-") || gets(gw, "status") != "active" || gets(gw, "private_address") != "10.42.0.5" || gets(gw, "public_ipv4") == "" || gets(gw, "size") != "vpn-s" {
		t.Fatalf("passerelle VPN : %v", gw)
	}
	t.Logf("passerelle VPN %s %s, %s, %s", gets(gw, "id"), gets(gw, "status"), gets(gw, "public_ipv4"), gets(gw, "private_address"))
	h.planNoChange(G, h.read(G, gw), gwCfg)
	cidrsType := h.schemas[C].ValueType().(tftypes.Object).AttributeTypes["remote_cidrs"]
	vcCfg := map[string]tftypes.Value{"network_id": get(network, "id"), "name": str("bureau-lyon"), "remote_address": str("203.0.113.40"),
		"remote_cidrs": tftypes.NewValue(cidrsType, []tftypes.Value{str("192.168.10.0/24")})}
	vc := h.apply(C, null(C), vcCfg)
	if !strings.HasPrefix(gets(vc, "id"), "vpn-") || len(gets(vc, "psk")) != 40 || gets(vc, "gateway_id") != gets(gw, "id") || gets(vc, "initiation") != "start" || geti(vc, "dpd_seconds") != 30 {
		t.Fatalf("connexion VPN : %v", vc)
	}
	t.Logf("connexion VPN %s vers %s, clé de %d caractères", gets(vc, "id"), gets(vc, "remote_address"), len(gets(vc, "psk")))
	h.planNoChange(C, h.read(C, vc), vcCfg)
	vcCfg["remote_cidrs"] = tftypes.NewValue(cidrsType, []tftypes.Value{str("192.168.10.0/24"), str("192.168.20.0/24")})
	vcCfg["dpd_seconds"] = tftypes.NewValue(tftypes.Number, 60)
	vc2 := h.apply(C, vc, vcCfg)
	if geti(vc2, "dpd_seconds") != 60 || gets(vc2, "psk") != gets(vc, "psk") || gets(vc2, "id") != gets(vc, "id") {
		t.Fatalf("connexion VPN changée : %v", vc2)
	}
	t.Logf("connexion VPN changée en place : deux plages, DPD %d s, même clé", geti(vc2, "dpd_seconds"))
	h.planNoChange(C, h.read(C, vc2), vcCfg)
	h.apply(C, vc2, nil)
	if st := h.read(C, vc2); !st.IsNull() {
		t.Fatalf("connexion VPN encore là : %v", st)
	}
	h.apply(G, gw, nil)
	if st := h.read(G, gw); !st.IsNull() {
		t.Fatalf("passerelle VPN encore là : %v", st)
	}
	h.apply(N, net2, nil)
	h.apply(N, network, nil)
	if st := h.read(N, network); !st.IsNull() {
		t.Fatalf("réseau encore là : %v", st)
	}
	h.apply(K, key, nil)
	h.apply(P, project, nil)
	if st := h.read(P, project); !st.IsNull() {
		t.Fatalf("projet encore là : %v", st)
	}
	t.Log("tout est détruit")
}

// importState : terraform import, puis la lecture qui suit.
func (h *harness) importState(name, id string) tftypes.Value {
	h.t.Helper()
	ir, err := h.srv.ImportResourceState(h.ctx, &tfprotov6.ImportResourceStateRequest{TypeName: name, ID: id})
	h.diags("import de "+name, err, ir.Diagnostics)
	if len(ir.ImportedResources) != 1 {
		h.t.Fatalf("import de %s : %d ressources", name, len(ir.ImportedResources))
	}
	return h.read(name, h.val(h.schemas[name], ir.ImportedResources[0].State))
}

// API 1.44.0 : zone DNS et jeux d'enregistrements, avec une clé du mode test (CORCELINK_API_KEY_TEST) : zones dans leurs
// propres tables, aucun serveur DNS touché. Zone d'un domaine enregistré ailleurs : en attente, vérifiée par l'API (le mode
// test l'accepte), puis enregistrements créés, changés en place, importés, détruits.
func TestZonesDns(t *testing.T) {
	key := os.Getenv("CORCELINK_API_KEY_TEST")
	if key == "" {
		t.Skip("CORCELINK_API_KEY_TEST absente")
	}
	h := newHarnessKey(t, key)
	const (
		Z = "corcelink_dns_zone"
		R = "corcelink_dns_record"
	)
	null := func(name string) tftypes.Value { return tftypes.NewValue(h.schemas[name].ValueType(), nil) }
	zoneCfg := map[string]tftypes.Value{"name": str("Rubinelle-Formation.example.")}
	zone := h.apply(Z, null(Z), zoneCfg)
	if gets(zone, "id") != "rubinelle-formation.example" || gets(zone, "status") != "pending_verification" || gets(zone, "verification_value") == "" || gets(zone, "origin") != "external" {
		t.Fatalf("zone : %v", zone)
	}
	t.Logf("zone %s %s, preuve %s = %s", gets(zone, "id"), gets(zone, "status"), gets(zone, "verification_name"), gets(zone, "verification_value"))
	h.planNoChange(Z, h.read(Z, zone), zoneCfg)
	valuesType := h.schemas[R].ValueType().(tftypes.Object).AttributeTypes["values"]
	set := func(v ...string) tftypes.Value {
		out := make([]tftypes.Value, len(v))
		for i := range v {
			out[i] = str(v[i])
		}
		return tftypes.NewValue(valuesType, out)
	}
	// Zone en attente : écriture refusée, message de l'API rendu tel quel
	h.applyError(R, map[string]tftypes.Value{"zone": get(zone, "name"), "name": str("www"), "type": str("A"), "values": set("192.0.2.10")}, "dns_zone_pending")
	c := client.New(os.Getenv("CORCELINK_API_ENDPOINT"), key, "e2e")
	if err := c.Do(h.ctx, http.MethodPost, "/dns/zones/rubinelle-formation.example/verify", nil, nil); err != nil {
		t.Fatalf("vérification : %v", err)
	}
	zone = h.read(Z, zone)
	if gets(zone, "status") != "active" || gets(zone, "verification_name") != "" {
		t.Fatalf("zone vérifiée : %v", zone)
	}
	wwwCfg := map[string]tftypes.Value{"zone": get(zone, "name"), "name": str("WWW"), "type": str("A"), "values": set("192.0.2.10", "192.0.2.11")}
	www := h.apply(R, null(R), wwwCfg)
	if gets(www, "id") != "rubinelle-formation.example/www/A" || geti(www, "ttl") != 300 || gets(www, "fqdn") != "www.rubinelle-formation.example" || gets(www, "name") != "WWW" {
		t.Fatalf("www : %v", www)
	}
	h.planNoChange(R, h.read(R, www), wwwCfg)
	mxCfg := map[string]tftypes.Value{"zone": get(zone, "name"), "name": str("@"), "type": str("MX"), "ttl": tftypes.NewValue(tftypes.Number, 3600),
		"values": set("mx.rubinelle-formation.example.", "20 MX2.rubinelle-formation.example")}
	mx := h.apply(R, null(R), mxCfg)
	h.planNoChange(R, h.read(R, mx), mxCfg)
	txtCfg := map[string]tftypes.Value{"zone": get(zone, "name"), "name": str("_dmarc"), "type": str("TXT"), "values": set(`"v=DMARC1; p=none; rua=mailto:dmarc@rubinelle-formation.example"`)}
	txt := h.apply(R, null(R), txtCfg)
	h.planNoChange(R, h.read(R, txt), txtCfg)
	t.Logf("jeux %s, %s, %s : aucune différence au plan après relecture (noms, points finals, priorité, guillemets)", gets(www, "id"), gets(mx, "id"), gets(txt, "id"))
	// En place : valeurs et TTL
	wwwCfg["values"] = set("192.0.2.12")
	wwwCfg["ttl"] = tftypes.NewValue(tftypes.Number, 600)
	www2 := h.apply(R, www, wwwCfg)
	if geti(www2, "ttl") != 600 || gets(www2, "id") != gets(www, "id") {
		t.Fatalf("www changé : %v", www2)
	}
	h.planNoChange(R, h.read(R, www2), wwwCfg)
	// Un jeu qui existe déjà : création refusée avec la commande d'import, puis import
	h.applyError(R, map[string]tftypes.Value{"zone": get(zone, "name"), "name": str("www"), "type": str("A"), "values": set("192.0.2.99")}, "terraform import <adresse> rubinelle-formation.example/www/A")
	imp := h.importState(R, "rubinelle-formation.example/www/A")
	if gets(imp, "zone") != "rubinelle-formation.example" || gets(imp, "name") != "www" || geti(imp, "ttl") != 600 {
		t.Fatalf("import : %v", imp)
	}
	impZone := h.importState(Z, "rubinelle-formation.example")
	if gets(impZone, "name") != "rubinelle-formation.example" || gets(impZone, "status") != "active" {
		t.Fatalf("import de la zone : %v", impZone)
	}
	t.Log("import de la zone et d'un jeu : lus tels quels")
	// Retiré hors de Terraform : disparaît de l'état à la lecture
	if err := c.Do(h.ctx, http.MethodDelete, "/dns/zones/rubinelle-formation.example/records/_dmarc/TXT", nil, nil); err != nil {
		t.Fatal(err)
	}
	if st := h.read(R, txt); !st.IsNull() {
		t.Fatalf("jeu retiré hors de Terraform encore dans l'état : %v", st)
	}
	h.apply(R, mx, nil)
	h.apply(R, www2, nil)
	if st := h.read(R, www2); !st.IsNull() {
		t.Fatalf("www encore là : %v", st)
	}
	h.apply(Z, zone, nil)
	if st := h.read(Z, zone); !st.IsNull() {
		t.Fatalf("zone encore là : %v", st)
	}
	t.Log("jeux et zone détruits")
}

// API 1.44.0 : instance avec une application en un clic (Docker) : demandée à la création, état lu
// (application_status), aucune différence au plan, changement d'application = remplacement.
func TestInstanceApplication(t *testing.T) {
	if os.Getenv("CORCELINK_API_KEY") == "" {
		t.Skip("CORCELINK_API_KEY absente")
	}
	h := newHarness(t)
	const (
		P = "corcelink_cloud_project"
		K = "corcelink_cloud_ssh_key"
		I = "corcelink_cloud_instance"
	)
	null := func(name string) tftypes.Value { return tftypes.NewValue(h.schemas[name].ValueType(), nil) }
	project := h.apply(P, null(P), map[string]tftypes.Value{"name": str("tf-apps"), "region": str("fr-lys-1")})
	key := h.apply(K, null(K), map[string]tftypes.Value{"name": str("tf-apps"), "public_key": str("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAICcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcH tf@apps")})
	at := h.schemas[I].ValueType().(tftypes.Object).AttributeTypes
	appType := at["application"]
	cfg := map[string]tftypes.Value{
		"project_id": get(project, "id"), "name": str("tf-docker-1"), "type": str("e1-2"), "image": str("debian-13"),
		"ssh_key_ids": tftypes.NewValue(at["ssh_key_ids"], []tftypes.Value{get(key, "id")}), "public_ipv4": str("none"),
		"application": tftypes.NewValue(appType, map[string]tftypes.Value{"id": str("docker"), "domain": tftypes.NewValue(tftypes.String, nil)}),
	}
	ins := h.apply(I, null(I), cfg)
	if gets(ins, "status") != "running" || gets(ins, "application_status") != "pending" {
		t.Fatalf("instance avec Docker : %v", ins)
	}
	var app map[string]tftypes.Value
	_ = get(ins, "application").As(&app)
	var appID string
	_ = app["id"].As(&appID)
	if appID != "docker" {
		t.Fatalf("application : %v", app)
	}
	t.Logf("instance %s %s, application docker %s", gets(ins, "id"), gets(ins, "status"), gets(ins, "application_status"))
	h.planNoChange(I, h.read(I, ins), cfg)
	// Changer d'application remplace l'instance (le plan le demande)
	cfg2 := map[string]tftypes.Value{}
	for k, v := range cfg {
		cfg2[k] = v
	}
	cfg2["application"] = tftypes.NewValue(appType, map[string]tftypes.Value{"id": str("wordpress"), "domain": tftypes.NewValue(tftypes.String, nil)})
	s := h.schemas[I]
	config := h.obj(s, cfg2)
	pr, err := h.srv.PlanResourceChange(h.ctx, &tfprotov6.PlanResourceChangeRequest{TypeName: I, PriorState: h.dv(s, ins), ProposedNewState: h.dv(s, h.proposed(s, ins, config)), Config: h.dv(s, config)})
	h.diags("plan", err, pr.Diagnostics)
	if len(pr.RequiresReplace) == 0 {
		t.Fatal("changer d'application devrait remplacer l'instance")
	}
	// Application inconnue : refusée par l'API, rien de créé
	bad := map[string]tftypes.Value{}
	for k, v := range cfg {
		bad[k] = v
	}
	bad["name"] = str("tf-inconnue")
	bad["application"] = tftypes.NewValue(appType, map[string]tftypes.Value{"id": str("inconnue"), "domain": tftypes.NewValue(tftypes.String, nil)})
	h.applyError(I, bad, "application_unavailable")
	h.apply(I, ins, nil)
	if st := h.read(I, ins); !st.IsNull() {
		t.Fatalf("instance encore là : %v", st)
	}
	h.apply(K, key, nil)
	h.apply(P, project, nil)
	t.Log("instance, clé et projet détruits")
}
