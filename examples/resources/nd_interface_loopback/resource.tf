
resource "nd_interface_loopback" "test_resource_interface_loopback_1" {
  fabric_name = "Trial_VXLAN"
  switch_id   = "FDO22412H7U"
  deploy      = true
  interfaces = {
    "loopback100" = {
      network_os_type = "nx-os"
      policy_type     = "loopback"
      admin_state     = true
      description     = "Routing loopback"
      ip              = "10.10.10.1"
      route_map_tag   = 12345
    }
  }

}