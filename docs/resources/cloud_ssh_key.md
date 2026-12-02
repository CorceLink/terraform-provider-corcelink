---
page_title: "corcelink_cloud_ssh_key"
description: |-
  Clé SSH du compte.
---

# corcelink_cloud_ssh_key

Clé SSH du compte, posée sur les instances créées avec elle. Les instances existantes la gardent quand elle est retirée.

```terraform
resource "corcelink_cloud_ssh_key" "rose" {
  name       = "rose-portable"
  public_key = file("~/.ssh/id_ed25519.pub")
}
```

## Arguments

- `name` (obligatoire) : 64 caractères au plus.
- `public_key` (obligatoire) : ed25519, ECDSA, ou RSA de 2048 bits au moins.

Changer l'un ou l'autre remplace la clé.

## Attributs

- `id` : `sshk-…`.
- `type`, `fingerprint` (empreinte SHA256).

## Import

```shell
terraform import corcelink_cloud_ssh_key.rose sshk-12
```
