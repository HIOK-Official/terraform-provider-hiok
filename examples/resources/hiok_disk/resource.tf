# A 50 GB data disk, attached, formatted and mounted. Changing vm_name later moves it.
resource "hiok_disk" "data" {
  name        = "web-data"
  size_gb     = 50
  vm_name     = hiok_virtual_machine.web.name
  prepare     = true
  mount_point = "/data"
}
