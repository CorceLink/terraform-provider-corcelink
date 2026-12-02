---
page_title: "corcelink_cloud_instance_types"
description: |-
  Types d'instance de la grille des offres.
---

# corcelink_cloud_instance_types

Types d'instance de la grille des offres, avec leurs prix. `orderable` dit si la famille est proposée à la création (les autres sont sur demande).

```terraform
data "corcelink_cloud_instance_types" "e1" {
  family = "e1"
}

output "e1" {
  value = [for t in data.corcelink_cloud_instance_types.e1.types : "${t.code} : ${t.hourly} €/h" if t.orderable]
}
```

## Arguments

- `family` (facultatif) : une famille (`e1`, `g1`, `b1`…).

## Attributs

- `types` : liste de `code`, `family`, `vcpu`, `memory_gb`, `disk_gb`, `hourly` (prix à l'heure en euros), `monthly_cap_cents` (plafond du mois), `orderable`, `interruptible`, `cpu_class`, `availability`.
