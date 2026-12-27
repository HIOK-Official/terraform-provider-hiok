resource "hiok_resource_lock" "db" {
  resource_type = "postgresdatabase"
  resource_id   = hiok_postgres_database.shop.id
  name          = "keep"
  notes         = "Holds the orders."

  # The lock also protects what belongs to the server, so a destroy has to remove it first.
  depends_on = [hiok_private_endpoint.db]
}
