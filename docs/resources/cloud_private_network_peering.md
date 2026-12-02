---
page_title: "corcelink_cloud_private_network_peering"
description: |-
  Interconnexion de deux réseaux privés du cloud.
---

# corcelink_cloud_private_network_peering

Interconnexion de deux réseaux privés du cloud du compte, de la même région, à plages distinctes : leurs membres se joignent par leurs adresses privées, à travers un routeur géré par CorceLink, compris dans le prix des réseaux. Dans chaque réseau, une route vers la plage de l'autre est posée par l'interconnexion ; elle se retire avec elle. Cinq interconnexions par réseau par défaut. Une interconnexion ne relie que ses deux réseaux.

Elle est attendue jusqu'à ce que son routeur ait démarré (`active`) ; sa suppression, jusqu'à ce que le routeur soit supprimé.

```terraform
resource "corcelink_cloud_private_network_peering" "front_data" {
  network_id      = corcelink_cloud_private_network.front.id
  peer_network_id = corcelink_cloud_private_network.data.id
}
```

## Arguments

- `network_id` (obligatoire) : un des deux réseaux, `pn-…`. Le changer remplace l'interconnexion.
- `peer_network_id` (obligatoire) : l'autre réseau, `pn-…`. Le changer remplace l'interconnexion.

## Attributs

- `id` : `pcx-…`.
- `router_address` : adresse du routeur dans `network_id` (première libre de .4 à .10), prochain saut vers l'autre réseau.
- `peer_router_address` : adresse du routeur dans `peer_network_id`.
- `peer_cidr` : plage de l'autre réseau.
- `status` : `creating`, `active`, `degraded` (le routeur ne transmet plus : l'équipe de CorceLink est prévenue), `deleting`, `error`.

Les membres en DHCP reçoivent la route au renouvellement de leur bail ; les autres se la posent (`ip route add <peer_cidr> via <router_address>`).

## Import

Le réseau, puis l'interconnexion :

```shell
terraform import corcelink_cloud_private_network_peering.front_data pn-4f2a9c1e/pcx-3e9b1c04
```
