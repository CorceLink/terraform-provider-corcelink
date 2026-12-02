# Fournisseur Terraform CorceLink

`registry.terraform.io/corcelink/corcelink` : le cloud public CorceLink par Terraform, sur l'API v1.

| Ressource | Ce qu'elle fait |
| --- | --- |
| `corcelink_cloud_project` | Projet (sa zone) |
| `corcelink_cloud_ssh_key` | Clé SSH du compte |
| `corcelink_cloud_private_network` | Réseau privé d'un projet (opération suivie jusqu'au bout) |
| `corcelink_cloud_private_network_peering` | Interconnexion de deux réseaux privés du cloud (attendue jusqu'à `active`) |
| `corcelink_cloud_vpn_gateway` | Passerelle VPN site à site d'un réseau privé du cloud (attendue jusqu'à `active`) |
| `corcelink_cloud_vpn_connection` | Connexion VPN vers un site ; clé partagée tirée par CorceLink, en attribut sensible |
| `corcelink_cloud_instance` | Instance : création attendue jusqu'à `running` ; type, étiquettes, protection et sauvegarde automatique changés en place |
| `corcelink_cloud_instance_types` (source de données) | Types de la grille des offres et leurs prix |

Documentation : `docs/` (format du registre). Exemple : `examples/instance-et-reseau/main.tf`.

## Construire et essayer en local

```shell
go build -o terraform-provider-corcelink
```

Sans le registre, `~/.terraformrc` :

```hcl
provider_installation {
  dev_overrides {
    "corcelink/corcelink" = "/chemin/vers/le/dossier/du/binaire"
  }
  direct {}
}
```

Puis, dans `examples/instance-et-reseau` : `export CORCELINK_API_KEY=…`, `terraform plan`, `terraform apply`.

## Tests

- `go test ./...` : le client HTTP (idempotence, nouveaux essais sur 429 et 503, erreurs, opérations).
- Bout en bout, par le protocole de Terraform (plan puis application de chaque ressource, sans le binaire terraform), contre l'API du banc du panel :

  ```shell
  php ../tests/terraform/serveur-api.php 8765 /tmp/cle &
  CORCELINK_API_ENDPOINT=http://127.0.0.1:8765/v1 CORCELINK_API_KEY=$(cat /tmp/cle) go test -tags e2e -run TestBoutEnBout -v ./internal/provider/
  curl -X POST http://127.0.0.1:8765/v1/_stop
  ```

  Projet, clé SSH, réseau privé, instance dans ce réseau ; famille sur demande refusée ; type, étiquettes et protection changés en place ; plan vide après chaque application ; tout détruit. `tests/terraform-3410.php` le lance dans la suite du panel.

## Publier sur le registre

1. Dépôt public GitHub `corcelink/terraform-provider-corcelink` (le registre exige ce nom), avec ce dossier à sa racine.
2. Clé GPG de signature : sa partie publique ajoutée au registre (registry.terraform.io, compte de l'organisation, Signing Keys) ; la partie privée et sa phrase de passe en secrets du dépôt, `GPG_PRIVATE_KEY` et `PASSPHRASE`.
3. Registre : Publish, Provider, le dépôt.
4. Une étiquette `v0.1.0` poussée : `.github/workflows/release.yml` construit, signe et publie.

## Licence

Copyright 2026 CorceLink. Sous licence Apache 2.0 : voir le fichier `LICENSE` (texte complet de la licence).
