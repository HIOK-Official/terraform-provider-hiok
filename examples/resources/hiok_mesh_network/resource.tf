resource "hiok_mesh_network" "team" {
  name            = "team"
  subscription_id = var.subscription_id
  people          = ["alex@example.com", "sam@example.com"]
}
