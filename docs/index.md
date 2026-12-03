---
page_title: "Fournisseur CorceLink"
description: |-
  Le cloud public CorceLink par Terraform : projets, clés SSH, réseaux privés, instances et zones DNS.
---

# Fournisseur CorceLink

Le fournisseur `corcelink` pilote le cloud public CorceLink par l'API v1 (https://docs.corcelink.fr/api/) : projets, clés SSH, réseaux privés et instances, et les zones DNS hébergées par CorceLink (`corcelink_dns_zone`, `corcelink_dns_record`). Chaque ressource est comptée à l'heure sur le crédit du cloud, jamais plus que son prix du mois.

## Clé d'API

Espace client, **Compte**, **Clés d'API** : une clé avec les permissions `cloud:read`, `cloud:write`, `network:read` et `network:write`. Pour les zones DNS : `dns:read` et `dns:write`. Une clé limitée à un projet ne voit que ce projet ; une clé à rôle suit son rôle.

Les écritures du cloud comptent dans le plafond de la clé (60 par heure par défaut) : un `terraform apply` d'une dizaine de ressources en fait une vingtaine.

## Exemple

```terraform
terraform {
  required_providers {
    corcelink = {
      source  = "corcelink/corcelink"
      version = "~> 0.1"
    }
  }
}

provider "corcelink" {
  # api_key = "…"   ou la variable d'environnement CORCELINK_API_KEY
}
```

Un exemple complet (projet, clé SSH, réseau privé, instance) : `examples/instance-et-reseau/main.tf`.

## Comportement

- Chaque écriture porte une clé d'idempotence, gardée pour ses nouveaux essais : une création n'est jamais faite deux fois.
- Sur `429` et `503` (dont `cloud_capacity_soon`, quand des instances interruptibles libèrent la place), le fournisseur attend le temps de `Retry-After`, puis réessaie (huit fois au plus).
- Une instance est attendue jusqu'à `running` ; un réseau privé, jusqu'à la fin de son opération ; une interconnexion, jusqu'à `active`.
- Les erreurs de l'API sont rendues telles quelles : code, détail, champs, identifiant de la requête à donner au support.

## Réglages

- `api_key` (texte, sensible) : clé d'API. À défaut, `CORCELINK_API_KEY`.
- `endpoint` (texte) : adresse de l'API. Par défaut `https://api.corcelink.fr/v1`, ou `CORCELINK_API_ENDPOINT`.
