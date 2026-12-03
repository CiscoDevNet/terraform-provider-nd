
resource "nd_vrfs" "test_resource_vrfs_1" {
  fabric_name            = "DC_FABRIC"
  deploy_all_attachments = false
  vrfs = {
    "BLUE" = {
      vrf_id                        = 50001
      vlan_id                       = 2001
      vlan_name                     = "BLUE_VLAN"
      interface_description         = "BLUE L3 VNI SVI"
      vrf_description               = "Application routing domain"
      mtu                           = 9216
      redistribute_direct_route_map = "FABRIC-RMAP-REDIST-SUBNET"
      route_target_import           = ["65000:50001"]
      route_target_export           = ["65000:50001"]
      attachments = {
        "FDO24520ABC" = {
          loopback_id   = 101
          loopback_ipv4 = "10.1.1.1"
        }
      }

    }
  }

}