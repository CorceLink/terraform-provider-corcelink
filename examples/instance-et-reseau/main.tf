# Une instance et son réseau privé, créés par Terraform (plan-cloud-public-v2.md, section 12).
#   export CORCELINK_API_KEY=…   (espace client, Compte, Clés d'API : cloud:read, cloud:write, network:read, network:write)
#   terraform init && terraform apply
terraform {
  required_providers {
    corcelink = {
      source  = "corcelink/corcelink"
      version = "~> 0.1"
    }
  }
}

provider "corcelink" {}

variable "ssh_public_key" {
  description = "Votre clé publique SSH (contenu de ~/.ssh/id_ed25519.pub)"
  type        = string
}

resource "corcelink_cloud_project" "site" {
  name        = "site-formation"
  description = "Plateforme de formation en ligne"
  region      = "fr-lys-1"
}

resource "corcelink_cloud_ssh_key" "rose" {
  name       = "rose-portable"
  public_key = var.ssh_public_key
}

resource "corcelink_cloud_private_network" "prod" {
  project_id = corcelink_cloud_project.site.id
  name       = "prod-net"
  cidr       = "10.30.0.0/24"
}

resource "corcelink_cloud_instance" "web" {
  project_id  = corcelink_cloud_project.site.id
  name        = "web-1"
  type        = "e1-2"
  image       = "debian-13"
  ssh_key_ids = [corcelink_cloud_ssh_key.rose.id]
  public_ipv4 = "new"

  private_network = {
    id = corcelink_cloud_private_network.prod.id
    ip = "10.30.0.11"
  }

  tags = {
    env  = "prod"
    role = "web"
  }

  # Sauvegarde automatique (un snapshot chaque nuit, 7 gardés), là où les snapshots sont ouverts :
  # auto_backup = true
}

output "web_ipv4" {
  value = corcelink_cloud_instance.web.ipv4_addresses
}

output "web_ssh" {
  value = "ssh ${corcelink_cloud_instance.web.user}@${corcelink_cloud_instance.web.ipv6_address}"
}
