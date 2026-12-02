---
page_title: "corcelink_cloud_project"
description: |-
  Projet du cloud public.
---

# corcelink_cloud_project

Projet du cloud public : il porte sa région (zone) ; ses instances, réseaux et adresses y restent. Un projet se supprime vide.

```terraform
resource "corcelink_cloud_project" "site" {
  name        = "site-formation"
  description = "Plateforme de formation en ligne"
  region      = "fr-lys-1"
}
```

## Arguments

- `name` (obligatoire) : minuscules, chiffres et tirets, 63 caractères au plus. Le changer remplace le projet.
- `description` (facultatif) : 190 caractères au plus.
- `region` (facultatif) : zone (`fr-lys-1`) ou région (`fr-lys` : sa première zone ouverte). Par défaut, la première zone ouverte.

## Attributs

- `id` : `prj-…`.
- `created_at`.

## Import

```shell
terraform import corcelink_cloud_project.site prj-4c1e9a20
```
