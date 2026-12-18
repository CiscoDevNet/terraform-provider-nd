
resource "nd_interface_vpc" "test_resource_interface_vpc_1" {
  fabric_name = "Trial_VXLAN"
  switch_id   = "FDO22412H7U"
  deploy      = true
  interfaces = {
    "Ethernet1/13" = {
      switch_id                         = "FDO22412H7U"
      mode                              = "trunk"
      network_os_type                   = "nx-os"
      policy_type                       = "trunkVpcHost"
      template_name                     = "custom_vpc_template"
      template_config                   = { "ADMIN_STATE" = "true", "SPEED" = "Auto" }
      access_vlan                       = 100
      admin_state                       = true
      allowed_vlans                     = "1-200,500-2000,3000"
      bandwidth                         = 1000
      bpdu_filter                       = "default"
      bpdu_guard                        = "enable"
      cdp                               = true
      copy_description                  = false
      description                       = "VPC uplink to distribution layer"
      duplex_mode                       = "auto"
      extra_config                      = "spanning-tree port type edge"
      fex_id                            = 101
      inherit_bandwidth                 = 1000
      lacp_port_priority                = 32768
      lacp_rate                         = "normal"
      lacp_suspend                      = false
      lacp_vpc_convergence              = false
      link_type                         = "auto"
      mirror_config                     = false
      mtu                               = "jumbo"
      native_vlan                       = 1
      nbr_interface_name                = "Ethernet1/1"
      nbr_switch_id                     = "FDO22412H7V"
      negotiate_auto                    = true
      netflow                           = false
      netflow_monitor                   = "Netflow-L2-Monitor"
      netflow_sampler                   = "Netflow-L2-Sampler"
      peer1_port_channel_configuration  = "spanning-tree port type network"
      peer1_port_channel_description    = "VPC peer one uplink"
      peer1_port_channel_id             = 101
      peer2_port_channel_configuration  = "spanning-tree port type network"
      peer2_port_channel_description    = "VPC peer two uplink"
      peer2_port_channel_id             = 102
      peer_switch_id                    = "9RRM1OAG41M"
      peer1_member_ports                = ["Ethernet1/1", "Ethernet1/2"]
      peer2_member_ports                = ["Ethernet1/1", "Ethernet1/2"]
      pfc                               = false
      port_channel_configuration        = "spanning-tree port type edge"
      port_channel_description          = "VPC host port-channel"
      port_channel_id                   = "10"
      port_channel_mode                 = "active"
      port_type_edge_trunk              = true
      ptp_vlan                          = 100
      pvlan_allowed_vlans               = "100-110"
      pvlan_mode                        = "host"
      pvlan_native_vlan                 = 100
      qos                               = false
      qos_policy                        = "QOSP"
      queuing_policy                    = "QPol"
      speed                             = "auto"
      storm_control                     = false
      storm_control_action              = "trap"
      storm_control_broadcast_level     = 10.5
      storm_control_broadcast_level_pps = 100000
      storm_control_multicast_level     = 10.5
      storm_control_multicast_level_pps = 100000
      storm_control_unicast_level       = 10.5
      storm_control_unicast_level_pps   = 100000
      switch_role                       = "leaf"
      vlan_mapping                      = false
    }
  }

}