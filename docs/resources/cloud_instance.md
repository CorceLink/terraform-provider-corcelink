---
page_title: "corcelink_cloud_instance"
description: |-
  Instance du cloud public.
---

# corcelink_cloud_instance

Instance du cloud public, attendue jusqu'à `running` à sa création. Comptée à l'heure sur le crédit du cloud, jamais plus que le prix du mois de son type.

```terraform
resource "corcelink_cloud_instance" "web" {
  project_id  = corcelink_cloud_project.site.id
  name        = "web-1"
  type        = "e1-2"
  image       = "debian-13"
  ssh_key_ids = [corcelink_cloud_ssh_key.rose.id]

  private_network = {
    id = corcelink_cloud_private_network.prod.id
    ip = "10.30.0.11"
  }

  tags = {
    env = "prod"
  }
}
```

## Arguments

- `project_id`, `name`, `image`, `ssh_key_ids` (obligatoires) : les changer remplace l'instance. `image` : un système (`debian-13`, `ubuntu-24.04`…), une image personnalisée `img-…` ou un snapshot `snap-…` du projet.
- `type` (obligatoire) : `e1-2`, `g1-4`… (voir `corcelink_cloud_instance_types`). **Changé en place** : arrêt, nouveau type, redémarrage, une minute environ ; le disque s'agrandit, il ne se réduit jamais.
- `public_ipv4` (facultatif) : `new` (par défaut, une IPv4 publique nouvelle, 2,50 € par mois au plus), `none` (IPv6 seulement) ou `pip-…` (IPv4 réservée du projet). La changer remplace l'instance.
- `private_network` (facultatif) : `{ id = "pn-…", ip = "10.30.0.11" }`, réseau rejoint à la création ; `ip` facultative (la première libre). Le changer remplace l'instance.
- `tags` (facultatif) : étiquettes, 10 au plus. Modifiables en place.
- `protected` (facultatif, `false` par défaut) : protection contre la suppression. Modifiable en place ; à remettre à `false` avant de détruire l'instance.
- `auto_backup` (facultatif, `false` par défaut) : sauvegarde automatique, un snapshot chaque nuit, les 7 derniers gardés, au prix des snapshots. Modifiable en place.
- `interruptible` (facultatif, `false` par défaut) : moins 60 % (familles e1, g1, b1, c1, m1) ; l'instance peut être arrêtée avec un préavis de 2 minutes quand la place manque. Le changer remplace l'instance.
- `user_data` (facultatif, sensible) : script cloud-init du premier démarrage, 16 Ko au plus. Jamais relu.
- `application` (facultatif) : application en un clic installée au premier démarrage, `{ id = "wordpress", domain = "blog.rubinelle-formation.fr" }`. Identifiants : `docker`, `wordpress`, `lamp`, `lemp`, `nodejs`, `coolify`, `n8n`, `uptime-kuma`, `forgejo`, `wireguard` (catalogue et ressources minimales : `corcelink catalog applications list`). `image` doit être l'une de ses bases (Debian 13, Ubuntu 24.04 ou 26.04). `domain` facultatif : si sa zone est chez CorceLink, enregistrements A et AAAA posés et certificat HTTPS demandé. Les identifiants générés se lisent une seule fois depuis l'espace client. La changer remplace l'instance.
- `reseller_ref` (compte revendeur seulement, obligatoire pour lui) : votre référence de l'instance, 1 à 64 caractères (lettres, chiffres et `. _ : -`, sans espace ni `@`), jamais le nom ni l'adresse de votre client. Modifiable en place.

## Attributs

- `id` : `ins-…`.
- `status` (`creating`, `running`, `stopped`, `suspended`, `deleting`, `error`), `zone`, `user` (utilisateur SSH du système).
- `ipv4_addresses`, `ipv6_address`, `ipv6_prefix` (le /64 de l'instance), `private_ip`.
- `vcpu`, `memory_gb`, `disk_gb`, `created_at`.
- `application_status` : `pending`, `installing`, `ready` ou `failed` à la dernière lecture, vide sans application. L'installation se poursuit après `terraform apply` (quelques minutes) : `terraform refresh` relit son état.
- `application_admin_url` : adresse d'administration de l'application, une fois prête.

## Destruction

Les IPv4 de l'instance sont libérées avec elle ; ses volumes sont détachés et gardés ; ses snapshots et sauvegardes restent dans le projet.

## Import

```shell
terraform import corcelink_cloud_instance.web ins-7e4a987e
```

Après l'import, donnez `ssh_key_ids` comme à la création et ajoutez `lifecycle { ignore_changes = [ssh_key_ids] }` : l'API ne relit pas les clés posées sur une instance.
