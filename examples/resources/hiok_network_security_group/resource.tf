resource "hiok_network_security_group" "web" {
  name   = "web"
  region = "canada"
  rules = jsonencode([
    { name = "https", direction = "inbound", priority = 100, protocol = "tcp", portRange = "443", action = "allow" },
    { name = "rest", direction = "inbound", priority = 4000, protocol = "any", portRange = "*", action = "deny" },
  ])
}

resource "hiok_network_security_association" "web" {
  security_group_id = hiok_network_security_group.web.id
  target_kind       = "networkinterface"
  target_id         = hiok_network_interface.web.id
}
