---
page_title: "corcelink_cloud_vpn_connection"
description: |-
  Connexion VPN site à site (IKEv2) vers un site.
---

# corcelink_cloud_vpn_connection

Connexion VPN site à site de la passerelle d'un réseau privé du cloud : l'IPv4 publique d'un site et ses plages, en IKEv2 (IKEv1 n'est pas accepté). La clé partagée est tirée par CorceLink à la création et gardée dans l'état, en attribut sensible (`psk`) : protégez l'état comme un secret. Une route vers chaque plage du site, par la passerelle, est posée dans le réseau ; elle se retire avec la connexion. Dix connexions par passerelle au plus.

```terraform
resource "corcelink_cloud_vpn_connection" "bureau_lyon" {
  network_id     = corcelink_cloud_vpn_gateway.front.network_id
  name           = "bureau-lyon"
  remote_address = "203.0.113.40"
  remote_cidrs   = ["192.168.10.0/24"]
}

output "cle_bureau_lyon" {
  value     = corcelink_cloud_vpn_connection.bureau_lyon.psk
  sensitive = true
}
```

## Arguments

- `network_id` (obligatoire) : réseau privé (`pn-…`) dont la passerelle porte la connexion. Le changer remplace la connexion.
- `name` (obligatoire) : nom, lettres minuscules, chiffres et tirets.
- `remote_address` (obligatoire) : IPv4 publique du site (ni privée, ni réservée).
- `remote_cidrs` (obligatoire) : plages du site, 20 au plus, disjointes du réseau, de ses interconnexions, de ses routes et des autres sites.
- `local_cidrs` (facultatif) : plages de ce côté, 5 au plus, parties de la plage du réseau ; par défaut, la plage du réseau.
- `remote_id` (facultatif) : identifiant IKE du site s'il n'est pas son adresse (équipement derrière un NAT).
- `ike`, `esp` (facultatifs) : propositions, dans l'ordre, parmi celles de l'API ; par défaut `aes256gcm16-prfsha384-ecp384` puis `aes256-sha256-modp2048` (IKE), `aes256gcm16-ecp384` puis `aes256-sha256-modp2048` (ESP, toujours avec PFS).
- `initiation` (facultatif) : `start` (les deux côtés ouvrent le tunnel, par défaut) ou `respond` (la passerelle attend le site).
- `dpd_seconds` (facultatif) : détection d'un pair muet, 10, 15, 20, 30 (par défaut), 45, 60, 90 ou 120 secondes.

Tous se changent en place, sauf `network_id`.

## Attributs

- `id` : `vpn-…`.
- `psk` (sensible) : clé partagée, 40 caractères. Une nouvelle clé tirée hors de Terraform (« Nouvelle clé » dans l'espace client, `POST …/rotate-psk` de l'API) n'est pas relue : l'attribut garde l'ancienne. Pour une nouvelle clé connue de Terraform, remplacez la connexion (`terraform apply -replace=corcelink_cloud_vpn_connection.bureau_lyon`).
- `gateway_id` : passerelle, `vgw-…`.
- `tunnel_status` : `up`, `connecting`, `down`, `silent` (passerelle muette), `off` (passerelle arrêtée), `pending`.

La configuration de l'équipement du site (strongSwan, pfSense, OPNsense, MikroTik, Fortinet, Stormshield, générique) se télécharge dans l'espace client ou par `GET …/connections/{connection_id}/configuration`.

## Import

Le réseau, puis la connexion (la clé n'est pas importée : l'attribut `psk` reste vide) :

```shell
terraform import corcelink_cloud_vpn_connection.bureau_lyon pn-4f2a9c1e/vpn-3e9b1c04
```
