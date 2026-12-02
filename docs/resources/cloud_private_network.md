---
page_title: "corcelink_cloud_private_network"
description: |-
  Réseau privé d'un projet du cloud.
---

# corcelink_cloud_private_network

Réseau privé d'un projet du cloud, dans sa région : 1,00 € par mois au plus, compté à l'heure. Les instances le rejoignent à leur création (`private_network` de `corcelink_cloud_instance`). Un réseau se supprime sans membre.

```terraform
resource "corcelink_cloud_private_network" "prod" {
  project_id = corcelink_cloud_project.site.id
  name       = "prod-net"
  cidr       = "10.30.0.0/24"
}
```

## Arguments

- `project_id` (obligatoire) : `prj-…`. Le changer remplace le réseau.
- `name` (obligatoire) : modifiable en place.
- `cidr` (facultatif) : plage privée, de /16 à /29 ; à défaut, un /24 libre. La changer remplace le réseau.

## Attributs

- `id` : `pn-…`.
- `region`, `status` (`active`, `provisioning`, `suspended`, `error`, `deleting`).

## Import

```shell
terraform import corcelink_cloud_private_network.prod pn-4f2a9c1e
```
