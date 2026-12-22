// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

// Code generated;  DO NOT EDIT.

package provider

import (
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

func InterfaceVpcModelHelperStateCheck(RscName string, c resource_interface_common.NDFCInterfaceCommonModel, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.Id != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("id").String(), c.Id))
	}
	if c.FabricName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("fabric_name").String(), c.FabricName))
	}
	if c.SwitchId != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("switch_id").String(), c.SwitchId))
	}
	if c.Deploy {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy").String(), "true"))
	} else {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy").String(), "false"))
	}
	for key, value := range c.Interfaces {
		attrNewPath := attrPath.AtName("interfaces").AtName(key)
		ret = append(ret, InterfaceVpcInterfacesValueHelperStateCheck(RscName, value, attrNewPath)...)
	}
	return ret
}

func InterfaceVpcAssociationListValueHelperStateCheck(RscName string, c resource_interface_common.NDFCAssociationListValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.PVlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("p_vlan").String(), strconv.Itoa(int(*c.PVlan))))
	}
	if c.SVlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("s_vlan").String(), strconv.Itoa(int(*c.SVlan))))
	}
	return ret
}

func InterfaceVpcMappingListValueHelperStateCheck(RscName string, c resource_interface_common.NDFCMappingListValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.PVlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("p_vlan").String(), strconv.Itoa(int(*c.PVlan))))
	}
	if c.SVlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("s_vlan").String(), strconv.Itoa(int(*c.SVlan))))
	}
	return ret
}

func InterfaceVpcVlanMappingEntriesValueHelperStateCheck(RscName string, c resource_interface_common.NDFCVlanMappingEntriesValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.CustomerInnerVlanId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("customer_inner_vlan_id").String(), strconv.Itoa(int(*c.CustomerInnerVlanId))))
	}
	if c.Dot1qTunnel != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("dot1q_tunnel").String(), strconv.FormatBool(*c.Dot1qTunnel)))
	}
	if c.ProviderVlanId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("provider_vlan_id").String(), strconv.Itoa(int(*c.ProviderVlanId))))
	}
	return ret
}

func InterfaceVpcInterfacesValueHelperStateCheck(RscName string, c resource_interface_common.NDFCInterfacesValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.SwitchId != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("switch_id").String(), c.SwitchId))
	}
	if c.ConfigData.Mode != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("mode").String(), c.ConfigData.Mode))
	}
	if c.ConfigData.NetworkOS.NetworkOsType != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("network_os_type").String(), c.ConfigData.NetworkOS.NetworkOsType))
	}
	if c.ConfigData.NetworkOS.Policy.PolicyType != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("policy_type").String(), c.ConfigData.NetworkOS.Policy.PolicyType))
	}
	if c.ConfigData.NetworkOS.Policy.TemplateName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("template_name").String(), c.ConfigData.NetworkOS.Policy.TemplateName))
	}
	if c.ConfigData.NetworkOS.Policy.AccessVlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("access_vlan").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.AccessVlan))))
	}
	if c.ConfigData.NetworkOS.Policy.AdminState != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("admin_state").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.AdminState)))
	}
	if c.ConfigData.NetworkOS.Policy.AllowedVlans != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("allowed_vlans").String(), c.ConfigData.NetworkOS.Policy.AllowedVlans))
	}
	if c.ConfigData.NetworkOS.Policy.Bandwidth != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bandwidth").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.Bandwidth))))
	}
	if c.ConfigData.NetworkOS.Policy.BpduFilter != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bpdu_filter").String(), c.ConfigData.NetworkOS.Policy.BpduFilter))
	}
	if c.ConfigData.NetworkOS.Policy.BpduGuard != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bpdu_guard").String(), c.ConfigData.NetworkOS.Policy.BpduGuard))
	}
	if c.ConfigData.NetworkOS.Policy.Cdp != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("cdp").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.Cdp)))
	}
	if c.ConfigData.NetworkOS.Policy.CopyDescription != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("copy_description").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.CopyDescription)))
	}
	if c.ConfigData.NetworkOS.Policy.Description != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("description").String(), c.ConfigData.NetworkOS.Policy.Description))
	}
	if c.ConfigData.NetworkOS.Policy.DuplexMode != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("duplex_mode").String(), c.ConfigData.NetworkOS.Policy.DuplexMode))
	}
	if c.ConfigData.NetworkOS.Policy.FreeformConfig != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("freeform_config").String(), c.ConfigData.NetworkOS.Policy.FreeformConfig))
	}
	if c.ConfigData.NetworkOS.Policy.FexId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("fex_id").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.FexId))))
	}
	if c.ConfigData.NetworkOS.Policy.InheritBandwidth != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("inherit_bandwidth").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.InheritBandwidth))))
	}
	if c.ConfigData.NetworkOS.Policy.LacpPortPriority != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("lacp_port_priority").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.LacpPortPriority))))
	}
	if c.ConfigData.NetworkOS.Policy.LacpRate != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("lacp_rate").String(), c.ConfigData.NetworkOS.Policy.LacpRate))
	}
	if c.ConfigData.NetworkOS.Policy.LacpSuspend != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("lacp_suspend").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.LacpSuspend)))
	}
	if c.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("lacp_vpc_convergence").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.LacpVpcConvergence)))
	}
	if c.ConfigData.NetworkOS.Policy.LinkType != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("link_type").String(), c.ConfigData.NetworkOS.Policy.LinkType))
	}
	if c.ConfigData.NetworkOS.Policy.MirrorConfig != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("mirror_config").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.MirrorConfig)))
	}
	if c.ConfigData.NetworkOS.Policy.Mtu != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("mtu").String(), c.ConfigData.NetworkOS.Policy.Mtu))
	}
	if c.ConfigData.NetworkOS.Policy.NativeVlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("native_vlan").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.NativeVlan))))
	}
	if c.ConfigData.NetworkOS.Policy.NbrInterfaceName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("nbr_interface_name").String(), c.ConfigData.NetworkOS.Policy.NbrInterfaceName))
	}
	if c.ConfigData.NetworkOS.Policy.NbrSwitchId != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("nbr_switch_id").String(), c.ConfigData.NetworkOS.Policy.NbrSwitchId))
	}
	if c.ConfigData.NetworkOS.Policy.NegotiateAuto != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("negotiate_auto").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.NegotiateAuto)))
	}
	if c.ConfigData.NetworkOS.Policy.Netflow != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("netflow").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.Netflow)))
	}
	if c.ConfigData.NetworkOS.Policy.NetflowMonitor != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("netflow_monitor").String(), c.ConfigData.NetworkOS.Policy.NetflowMonitor))
	}
	if c.ConfigData.NetworkOS.Policy.NetflowSampler != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("netflow_sampler").String(), c.ConfigData.NetworkOS.Policy.NetflowSampler))
	}
	if c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("peer1_port_channel_configuration").String(), c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration))
	}
	if c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("peer1_port_channel_description").String(), c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription))
	}
	if c.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("peer1_port_channel_id").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.Peer1PortChannelId))))
	}
	if c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("peer2_port_channel_configuration").String(), c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration))
	}
	if c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("peer2_port_channel_description").String(), c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription))
	}
	if c.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("peer2_port_channel_id").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.Peer2PortChannelId))))
	}
	if c.ConfigData.NetworkOS.Policy.PeerSwitchId != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("peer_switch_id").String(), c.ConfigData.NetworkOS.Policy.PeerSwitchId))
	}
	if c.ConfigData.NetworkOS.Policy.Pfc != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("pfc").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.Pfc)))
	}
	if c.ConfigData.NetworkOS.Policy.PortChannelConfiguration != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("port_channel_configuration").String(), c.ConfigData.NetworkOS.Policy.PortChannelConfiguration))
	}
	if c.ConfigData.NetworkOS.Policy.PortChannelDescription != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("port_channel_description").String(), c.ConfigData.NetworkOS.Policy.PortChannelDescription))
	}
	if c.ConfigData.NetworkOS.Policy.PortChannelId != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("port_channel_id").String(), c.ConfigData.NetworkOS.Policy.PortChannelId))
	}
	if c.ConfigData.NetworkOS.Policy.PortChannelMode != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("port_channel_mode").String(), c.ConfigData.NetworkOS.Policy.PortChannelMode))
	}
	if c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("port_type_edge_trunk").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk)))
	}
	if c.ConfigData.NetworkOS.Policy.PtpVlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ptp_vlan").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.PtpVlan))))
	}
	if c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("pvlan_allowed_vlans").String(), c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans))
	}
	if c.ConfigData.NetworkOS.Policy.PvlanMode != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("pvlan_mode").String(), c.ConfigData.NetworkOS.Policy.PvlanMode))
	}
	if c.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("pvlan_native_vlan").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.PvlanNativeVlan))))
	}
	if c.ConfigData.NetworkOS.Policy.Qos != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("qos").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.Qos)))
	}
	if c.ConfigData.NetworkOS.Policy.QosPolicy != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("qos_policy").String(), c.ConfigData.NetworkOS.Policy.QosPolicy))
	}
	if c.ConfigData.NetworkOS.Policy.QueuingPolicy != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("queuing_policy").String(), c.ConfigData.NetworkOS.Policy.QueuingPolicy))
	}
	if c.ConfigData.NetworkOS.Policy.Speed != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("speed").String(), c.ConfigData.NetworkOS.Policy.Speed))
	}
	if c.ConfigData.NetworkOS.Policy.StormControl != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("storm_control").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.StormControl)))
	}
	if c.ConfigData.NetworkOS.Policy.StormControlAction != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("storm_control_action").String(), c.ConfigData.NetworkOS.Policy.StormControlAction))
	}
	if c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("storm_control_broadcast_level_pps").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps))))
	}
	if c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("storm_control_multicast_level_pps").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps))))
	}
	if c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("storm_control_unicast_level_pps").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps))))
	}
	if c.ConfigData.NetworkOS.Policy.SwitchRole != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("switch_role").String(), c.ConfigData.NetworkOS.Policy.SwitchRole))
	}
	if c.ConfigData.NetworkOS.Policy.VlanMapping != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vlan_mapping").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.VlanMapping)))
	}
	return ret
}
