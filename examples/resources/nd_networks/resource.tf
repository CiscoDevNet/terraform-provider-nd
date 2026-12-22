
resource "nd_networks" "test_resource_networks_1" {
  fabric_name = "DC_FABRIC"
  deploy      = false
  networks = {
    "WEB" = {
      vrf_name              = "BLUE"
      network_id            = 30001
      vlan_id               = 2301
      network_mode          = "layer3"
      vlan_name             = "WEB_VLAN"
      gateway_ipv4_address  = "192.0.2.1/24"
      interface_description = "WEB SVI"
      mtu                   = 9216
      attachments = {
        "FDO24520ABC" = {
          switch_ports = ["Ethernet1/10"]
        }
      }

    }
  }

}