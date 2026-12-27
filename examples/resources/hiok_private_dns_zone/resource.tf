resource "hiok_private_dns_zone" "corp" {
  name = "corp.internal"
}

resource "hiok_private_dns_record" "app" {
  zone_id = hiok_private_dns_zone.corp.id
  name    = "app"
  type    = "A"
  value   = "10.0.0.4"
}

resource "hiok_private_dns_link" "prod" {
  zone_id           = hiok_private_dns_zone.corp.id
  vnet_id           = hiok_virtual_network.prod.id
  auto_registration = true
}
