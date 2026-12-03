---
page_title: "corcelink_dns_zone"
description: |-
  Zone DNS hébergée par CorceLink.
---

# corcelink_dns_zone

Zone DNS hébergée sur les serveurs de noms CorceLink (API 1.44.0).

- Domaine de votre compte qui utilise déjà les serveurs de noms CorceLink : la zone est active dès sa création.
- Domaine enregistré ailleurs : la zone reste en attente (`pending_verification`) jusqu'à la preuve. Publiez chez l'hébergeur DNS actuel du domaine l'enregistrement TXT donné par `verification_name` et `verification_value`, puis vérifiez la zone depuis l'espace client ou avec `corcelink dns zones verify <zone>`. Ses enregistrements ne peuvent être écrits qu'ensuite ; déclarez enfin les serveurs de noms (`nameservers`) chez le registre du domaine.

```terraform
resource "corcelink_dns_zone" "rubinelle" {
  name = "rubinelle-formation.fr"
}

output "preuve" {
  value = "${corcelink_dns_zone.rubinelle.verification_name} TXT ${corcelink_dns_zone.rubinelle.verification_value}"
}
```

Clé d'API : permissions `dns:read` et `dns:write`.

## Arguments

- `name` (obligatoire) : le nom de domaine, sans point final. Le changer remplace la zone.
- `reference` (compte revendeur seulement) : votre référence de revente, 1 à 64 caractères (lettres, chiffres et `. _ : -`). La changer remplace la zone.

## Attributs

- `id` : le nom de la zone.
- `status` : `active` ou `pending_verification`.
- `origin` : `domain` (domaine du compte), `external` (enregistré ailleurs) ou `manual` (rattachée par CorceLink).
- `nameservers` : serveurs de noms CorceLink, à déclarer chez le registre.
- `dnssec` : `off`, `signing`, `active` ou `disabling` (DNSSEC se règle dans l'espace client ou par `corcelink dns zones dnssec set`).
- `verification_name`, `verification_value` : l'enregistrement TXT de preuve d'une zone en attente ; vides une fois la zone active.

## Destruction

Détruire la zone retire tous ses enregistrements : le domaine ne répond plus. Pour l'éviter, `lifecycle { prevent_destroy = true }`.

## Import

```shell
terraform import corcelink_dns_zone.rubinelle rubinelle-formation.fr
```
