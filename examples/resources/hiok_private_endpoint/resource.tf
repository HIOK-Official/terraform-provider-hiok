resource "hiok_private_endpoint" "db" {
  resource_type = "postgresdatabase"
  resource_id   = hiok_postgres_database.shop.id
  name          = "shop-db"
  vnet_name     = hiok_virtual_network.main.name
}
