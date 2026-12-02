---
page_title: "corcelink_cloud_vpn_gateway"
description: |-
  Passerelle VPN site à site d'un réseau privé du cloud.
---

# corcelink_cloud_vpn_gateway

Passerelle VPN site à site d'un réseau privé du cloud, une par réseau : une IPv4 publique du compte (comptée à part, comme une IPv4 du cloud), l'adresse distante de vos équipements, et une adresse de `.5` à `.10` dans le réseau. Comptée à l'heure, plafonnée au prix du mois de sa taille. Ses connexions sont des [`corcelink_cloud_vpn_connection`](cloud_vpn_connection.md).

Elle est attendue jusqu'à ce qu'elle ait démarré (`active`) ; sa suppression, jusqu'à ce qu'elle soit supprimée. Elle ne se supprime qu'une fois ses connexions supprimées (Terraform les supprime d'abord quand elles en dépendent).

```terraform
resource "corcelink_cloud_vpn_gateway" "front" {
  network_id = corcelink_cloud_private_network.front.id
  size       = "vpn-s"
}
```

## Arguments

- `network_id` (obligatoire) : réseau privé du cloud, `pn-…`. Le changer remplace la passerelle.
- `size` (facultatif) : `vpn-s` (200 Mbit/s chiffrés, par défaut) ou `vpn-m` (1 Gbit/s), parmi les tailles proposées au compte. La changer remplace la passerelle (nouvelle IPv4).

## Attributs

- `id` : `vgw-…`.
- `public_ipv4` : IPv4 publique de la passerelle, à déclarer sur l'équipement du site.
- `private_address` : adresse dans le réseau, prochain saut des routes vers les sites.
- `status` : `creating`, `active`, `stopped` (solde du cloud à zéro), `deleting`, `error`.

## Import

Le réseau :

```shell
terraform import corcelink_cloud_vpn_gateway.front pn-4f2a9c1e
```
