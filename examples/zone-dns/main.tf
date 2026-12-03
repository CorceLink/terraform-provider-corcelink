# Zone DNS chez CorceLink et ses enregistrements (API 1.44.0). Clé d'API : dns:read et dns:write.
# Domaine enregistré ailleurs : après le premier apply, publiez la preuve (sortie « preuve ») chez l'hébergeur DNS actuel,
# vérifiez la zone (espace client, ou « corcelink dns zones verify rubinelle-formation.fr »), puis relancez apply.

terraform {
  required_providers {
    corcelink = {
      source  = "corcelink/corcelink"
      version = "~> 0.1"
    }
  }
}

provider "corcelink" {}

resource "corcelink_dns_zone" "rubinelle" {
  name = "rubinelle-formation.fr"

  lifecycle {
    prevent_destroy = true
  }
}

resource "corcelink_dns_record" "racine" {
  zone   = corcelink_dns_zone.rubinelle.name
  name   = "@"
  type   = "A"
  values = ["203.0.113.20"]
}

resource "corcelink_dns_record" "www" {
  zone   = corcelink_dns_zone.rubinelle.name
  name   = "www"
  type   = "CNAME"
  ttl    = 3600
  values = ["rubinelle-formation.fr"]
}

resource "corcelink_dns_record" "caa" {
  zone   = corcelink_dns_zone.rubinelle.name
  name   = "@"
  type   = "CAA"
  values = ["0 issue \"letsencrypt.org\""]
}

output "preuve" {
  value = corcelink_dns_zone.rubinelle.status == "active" ? "zone active" : "${corcelink_dns_zone.rubinelle.verification_name} TXT ${corcelink_dns_zone.rubinelle.verification_value}"
}

output "serveurs_de_noms" {
  value = corcelink_dns_zone.rubinelle.nameservers
}
