# Create both resources in one apply.
# depends_on orders VRF creation and deployment before the Network apply.
# Enable VRF deployment to apply the VRF's pending work before the Network.
#
# To remove entries while both resources remain, apply the Network
# removals first, then remove the dependent VRF attachments or VRFs.
# Removing the entire nd_networks resource can precede a retained VRF
# update in the same apply when the dependency is present.
#
# Network deployment or cleanup can apply pending VRF changes on the same
# switch. The provider can warn with the affected VRF and switch.
#
# To switch to selective deployment, set the root deploy flag to false
# and enable deploy on the chosen Networks in the same apply.
# Import saves attachments under their switch serials with deploy off.
# Use matching HCL and deploy off for an empty first plan after import.
# Include any imported DHCP relay servers you intend to retain.

resource "nd_vrfs" "test_resource_vrfs_1" {
  fabric_name = "DC_FABRIC"
  deploy      = true
  vrfs = {
    "BLUE" = {
      vrf_id  = 50001
      vlan_id = 2001
      attach_list = {
        "FDO24520ABC" = {}
      }
    }
  }
}

resource "nd_networks" "test_resource_networks_1" {
  fabric_name = "DC_FABRIC"
  deploy      = true
  networks = {
    "WEB" = {
      network_mode          = "layer3"
      vrf_name              = "BLUE"
      network_id            = 30001
      vlan_id               = 2301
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

  depends_on = [nd_vrfs.test_resource_vrfs_1]
}
