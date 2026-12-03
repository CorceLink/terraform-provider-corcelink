---
page_title: "corcelink_dns_record"
description: |-
  Jeu d'enregistrements d'une zone DNS CorceLink.
---

# corcelink_dns_record

Jeu d'enregistrements d'une zone DNS CorceLink (API 1.44.0) : toutes les valeurs d'un nom et d'un type, avec un TTL commun. Une ressource par nom et par type : deux adresses IPv4 de `www` vont dans le même `corcelink_dns_record`.

```terraform
resource "corcelink_dns_record" "www" {
  zone   = corcelink_dns_zone.rubinelle.name
  name   = "www"
  type   = "A"
  ttl    = 300
  values = ["203.0.113.20", "203.0.113.21"]
}

resource "corcelink_dns_record" "mx" {
  zone   = corcelink_dns_zone.rubinelle.name
  name   = "@"
  type   = "MX"
  values = ["10 mx1.rubinelle-formation.fr", "20 mx2.rubinelle-formation.fr"]
}

resource "corcelink_dns_record" "spf" {
  zone   = corcelink_dns_zone.rubinelle.name
  name   = "@"
  type   = "TXT"
  values = ["v=spf1 include:_spf.rubinelle-formation.fr -all"]
}
```

## Arguments

- `zone` (obligatoire) : nom de la zone, qui doit être active. Le changer remplace le jeu.
- `name` (obligatoire) : nom relatif à la zone (`www`, `_dmarc`, `*.app`), `@` pour la racine. Le changer remplace le jeu.
- `type` (obligatoire) : `A`, `AAAA`, `CNAME`, `MX`, `TXT`, `SRV`, `CAA` ou `NS`. Le changer remplace le jeu. Le SOA et les NS de la racine sont gérés par CorceLink.
- `values` (obligatoire) : les valeurs, une par enregistrement, 100 au plus. `MX` : priorité puis serveur (`10 mx.exemple.fr`, priorité 10 si absente) ; `SRV` : priorité, poids, port et cible ; `CAA` : `0 issue "letsencrypt.org"`. `TXT` sans guillemets : découpé automatiquement au-delà de 255 caractères. Modifiables en place.
- `ttl` (facultatif) : de 60 à 86400 secondes, 300 si absent. Modifiable en place.
- `confirm_email_records` (facultatif, `false` par défaut) : confirme la modification ou la suppression d'enregistrements posés par la messagerie de CorceLink (MX, SPF, DKIM, DMARC), refusée sans elle.

Les valeurs relues sont comparées sous leur forme normale : majuscules, point final, IPv6 abrégée, priorité MX par défaut ou TXT entre guillemets ne créent pas de différence au plan.

## Attributs

- `id` : `zone/nom/TYPE`, par exemple `rubinelle-formation.fr/www/A`.
- `fqdn` : nom complet (`www.rubinelle-formation.fr`).
- `managed_by` : `email` si des valeurs ont été posées par la messagerie de CorceLink, vide sinon.

## Jeu déjà présent

Un jeu qui existe déjà (créé dans l'espace client, par import d'un fichier de zone ou par la messagerie) n'est pas écrasé : la création échoue avec la commande d'import à lancer.

## Import

```shell
terraform import corcelink_dns_record.www rubinelle-formation.fr/www/A
terraform import corcelink_dns_record.mx rubinelle-formation.fr/@/MX
```
