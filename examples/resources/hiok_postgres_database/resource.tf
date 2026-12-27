# Backed up twice a day; every backup is kept for 14 days.
resource "hiok_postgres_database" "shop" {
  server_name           = "shop"
  backup_every_hours    = 12
  backup_retention_days = 14
}

# A new server made from one of its backups.
resource "hiok_postgres_database" "shop_copy" {
  server_name            = "shop-copy"
  restore_from_backup_id = "00000000-0000-0000-0000-000000000000"
}
