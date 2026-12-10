
resource "nd_interface_port_channel" "test_resource_interface_port_channel_1" {
  fabric_name = "Trial_VXLAN"
  switch_id   = "FDO22412H7U"
  deploy      = true
  interfaces = {
    "port-channel100" = {
      mode                              = "trunk"
      network_os_type                   = "nx-os"
      policy_type                       = "trunkPoHost"
      admin_state                       = true
      description                       = "access port for lab host"
      mtu                               = "default"
      freeform_config                   = "logging event port link-status"
      access_vlan                       = 100
      allowed_vlans                     = "none"
      bandwidth                         = 1000
      bpdu_filter                       = "default"
      bpdu_guard                        = "enable"
      cdp                               = true
      duplex_mode                       = "auto"
      inherit_bandwidth                 = 1000
      ip                                = "10.1.1.1"
      ip_redirects                      = false
      ipv6                              = "fd00::1"
      ipv6_prefix                       = 64
      link_type                         = "auto"
      monitor                           = false
      native_vlan                       = 1
      negotiate_auto                    = true
      netflow                           = false
      netflow_monitor                   = "NFMon"
      netflow_sampler                   = "NFSamp"
      orphan_port                       = false
      pfc                               = false
      pim_dr_priority                   = 1
      pim_sparse                        = false
      port_channel_mode                 = "active"
      port_type_edge_trunk              = true
      prefix                            = "30"
      pvlan_allowed_vlans               = "none"
      pvlan_mode                        = "host"
      pvlan_native_vlan                 = 1
      qos                               = false
      qos_policy                        = "QOSP"
      queuing_policy                    = "QPol"
      routing_tag                       = "12345"
      speed                             = "auto"
      storm_control                     = false
      storm_control_action              = "default"
      storm_control_broadcast_level     = 10.5
      storm_control_broadcast_level_pps = 100000
      storm_control_multicast_level     = 10.5
      storm_control_multicast_level_pps = 100000
      storm_control_unicast_level       = 10.5
      storm_control_unicast_level_pps   = 100000
      vlan_mapping                      = false
      vrf_interface                     = "default"
      member_interfaces                 = ["eth1/29"]
      copy_description                  = false
      lacp_suspend                      = false
      lacp_port_priority                = 32768
      lacp_rate                         = "normal"
    }
  }

}