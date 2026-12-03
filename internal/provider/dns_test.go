package provider

import "testing"

// Valeurs écrites et valeurs rendues par l'API : mêmes enregistrements sous une autre forme, sans différence au plan.
func TestNormValue(t *testing.T) {
	same := []struct{ typ, written, read string }{
		{"A", " 203.0.113.20 ", "203.0.113.20"},
		{"AAAA", "2001:DB8:0:0::10", "2001:db8::10"},
		{"CNAME", "Cible.Rubinelle.example.", "cible.rubinelle.example"},
		{"NS", "ns1.autre.example.", "ns1.autre.example"},
		{"MX", "mx.rubinelle.example.", "10 mx.rubinelle.example"},
		{"MX", "20  MX2.rubinelle.example", "20 mx2.rubinelle.example"},
		{"SRV", "10 5 5060 sip.rubinelle.example.", "10 5 5060 sip.rubinelle.example"},
		{"TXT", `"v=spf1 include:_spf.rubinelle.example" " -all"`, "v=spf1 include:_spf.rubinelle.example -all"},
		{"TXT", "v=DMARC1; p=none", "v=DMARC1; p=none"},
		{"CAA", `0 ISSUE "letsencrypt.org"`, "0 issue letsencrypt.org"},
	}
	for _, c := range same {
		if normValue(c.typ, c.written) != normValue(c.typ, c.read) {
			t.Errorf("%s : %q et %q devraient être égales (%q, %q)", c.typ, c.written, c.read, normValue(c.typ, c.written), normValue(c.typ, c.read))
		}
	}
	if sameValues("A", []string{"203.0.113.20"}, []string{"203.0.113.21"}) {
		t.Error("A : deux adresses différentes rendues égales")
	}
	if !sameValues("MX", []string{"20 mx2.rubinelle.example.", "mx.rubinelle.example"}, []string{"10 mx.rubinelle.example", "20 mx2.rubinelle.example"}) {
		t.Error("MX : même jeu dans un autre ordre")
	}
	if sameValues("TXT", []string{"a"}, []string{"a", "b"}) {
		t.Error("TXT : nombre de valeurs différent")
	}
}

func TestRecordNames(t *testing.T) {
	cases := map[[2]string]string{
		{"www", "rubinelle.example"}:                    "www",
		{"@", "rubinelle.example"}:                      "@",
		{"rubinelle.example.", "rubinelle.example"}:     "@",
		{"WWW.Rubinelle.example.", "rubinelle.example"}: "www",
		{"_dmarc", "Rubinelle.example."}:                "_dmarc",
	}
	for in, want := range cases {
		if got := relName(in[0], in[1]); got != want {
			t.Errorf("relName(%q, %q) = %q, attendu %q", in[0], in[1], got, want)
		}
	}
	if p := recordPath("Rubinelle.example.", "@", "MX"); p != "/dns/zones/rubinelle.example/records/@/MX" {
		t.Errorf("chemin : %s", p)
	}
}
