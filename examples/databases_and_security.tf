# Key Vault, MongoDB, YugabyteDB and VPN gateways.
#
# This file assumes the provider block in main.tf. Run it alongside that file, or copy
# the terraform/provider blocks across if you want it standalone.

# ── Key Vault ────────────────────────────────────────────────────────────────

# A vault reachable wherever the caller can authenticate.
resource "hiok_key_vault" "app" {
  name           = "payments-prod"
  primary_region = "canada"
  regions        = ["canada", "germany"]

  soft_delete_retention_days = 30

  # Once true this cannot be set back to false — the API rejects it. That is the
  # point: an attacker who reaches the vault must not be able to disable protection
  # and purge it.
  purge_protection = false
}

# The same plan, restricted to a virtual network. Moving between the two forms is an
# update, not a migration to a different tier.
resource "hiok_key_vault" "private" {
  name           = "payments-internal"
  primary_region = "canada"

  vnet_id       = hiok_virtual_network.app.id
  vnet_name     = hiok_virtual_network.app.name
  allowed_cidrs = ["10.20.0.0/16"]

  purge_protection = true
}

output "vault_uri" {
  value = hiok_key_vault.app.vault_uri
}

# ── MongoDB ──────────────────────────────────────────────────────────────────

# A single node. Strong and Session consistency work here; Bounded staleness and
# Eventual read from secondaries and need more than one region.
resource "hiok_mongo_cluster" "catalog" {
  cluster_name  = "catalog-prod"
  regions       = ["canada"]
  consistency   = "strong"
  sku           = "small"
  database_name = "catalog"
}

# A replica set across regions, reading from a nearby member but never one lagging
# further behind than the bound.
resource "hiok_mongo_cluster" "sessions" {
  cluster_name          = "sessions-prod"
  regions               = ["canada", "germany", "central-india"]
  consistency           = "bounded"
  max_staleness_seconds = 120
  sku                   = "medium"
}

# The connection string encodes the consistency as concrete read concern, write
# concern and read preference, so it changes when the level does.
output "mongo_connection" {
  value     = hiok_mongo_cluster.catalog.connection_string
  sensitive = true
}

# ── YugabyteDB ───────────────────────────────────────────────────────────────

# Three regions give replication factor 3. Two would give RF 1, because a majority
# needs an odd number — the second node is a follower, not a vote.
resource "hiok_yugabyte_cluster" "orders" {
  cluster_name  = "orders-prod"
  regions       = ["canada", "germany", "central-india"]
  sku           = "small"
  database_name = "orders"
  storage_gb    = 50
}

output "yugabyte_endpoint" {
  value = "${hiok_yugabyte_cluster.orders.host}:${hiok_yugabyte_cluster.orders.ysql_port}"
}

# ── VPN ──────────────────────────────────────────────────────────────────────

# Point-to-Site: staff connect with an OpenVPN profile.
resource "hiok_vpn_gateway" "staff" {
  name         = "staff-vpn"
  region       = "canada"
  gateway_type = 1
  protocol     = "openvpn"
  port         = 1194

  vnet_id      = hiok_virtual_network.app.id
  vnet_name    = hiok_virtual_network.app.name
  address_pool = "10.71.0.0/24"
  dns_servers  = ["1.1.1.1"]
}

resource "hiok_vpn_client" "laptop" {
  gateway_id = hiok_vpn_gateway.staff.id
  name       = "alex-laptop"
  region     = "canada"
}

# Write the profile out for the person who will import it. Destroying this resource
# revokes the certificate; the record stays on the gateway as revoked so the same
# identity cannot be reissued.
resource "local_file" "laptop_profile" {
  content         = hiok_vpn_client.laptop.config
  filename        = "${path.module}/alex-laptop.ovpn"
  file_permission = "0600"
}

# Site-to-Site: a WireGuard tunnel to a branch office.
resource "hiok_vpn_gateway" "branch" {
  name         = "branch-vpn"
  region       = "canada"
  gateway_type = 0
  protocol     = "wireguard"
  port         = 51820

  vnet_id      = hiok_virtual_network.app.id
  vnet_name    = hiok_virtual_network.app.name
  address_pool = "10.72.0.0/24"
}

# ── Container Apps ───────────────────────────────────────────────────────────

resource "hiok_container_app_environment" "prod" {
  name   = "prod-apps"
  region = "canada"
}

# Reachable from outside.
resource "hiok_container_app" "web" {
  name             = "storefront"
  image            = "nginx:alpine"
  environment_id   = hiok_container_app_environment.prod.id
  target_port      = 80
  external_ingress = true

  environment_variables = {
    NODE_ENV = "production"
  }
}

# No port is published at all; only apps in the same environment can reach it, by name.
resource "hiok_container_app" "worker" {
  name             = "orders-worker"
  image            = "nginx:alpine"
  environment_id   = hiok_container_app_environment.prod.id
  external_ingress = false
}

# ── PostgreSQL ───────────────────────────────────────────────────────────────

resource "hiok_postgres_database" "app" {
  server_name      = "orders-db"
  region           = "canada"
  postgres_version = "16"
  database_name    = "orders"
  storage_gb       = 64
}

output "postgres_endpoint" {
  value = "${hiok_postgres_database.app.host}:${hiok_postgres_database.app.port}"
}

# ── IoT ──────────────────────────────────────────────────────────────────────

# A device identity created ahead of time. Its connection string lands in state, so
# treat state for this resource as a secret.
resource "hiok_iot_device" "sensor" {
  hub_id    = var.iot_hub_id
  device_id = "sensor-01"
}

# Or let devices provision themselves: they present the enrollment's key and are
# created in the target hub on first contact.
resource "hiok_dps_enrollment" "fleet" {
  name             = "factory-floor"
  enrollment_type  = "group"
  target_hub_id    = var.iot_hub_id
  device_id_prefix = "ff-"
}

variable "iot_hub_id" {
  type        = string
  description = "Existing IoT hub to place devices in."
}
