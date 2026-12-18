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
	"terraform-provider-nd/internal/manage/resource_networks"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func NetworksModelHelperStateCheck(RscName string, c resource_networks.NDFCNetworksModel, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.FabricName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("fabric_name").String(), c.FabricName))
	}
	if c.Deploy {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy").String(), "true"))
	} else {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy").String(), "false"))
	}
	for key, value := range c.Networks {
		attrNewPath := attrPath.AtName("networks").AtName(key)
		ret = append(ret, NetworksValueHelperStateCheck(RscName, value, attrNewPath)...)
	}
	return ret
}

func AttachmentsValueHelperStateCheck(RscName string, c resource_networks.NDFCAttachmentsValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.Attached != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("attached").String(), strconv.FormatBool(*c.Attached)))
	}
	if c.AttachState != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("attach_state").String(), c.AttachState))
	}
	if c.SwitchName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("switch_name").String(), c.SwitchName))
	}
	if c.Vlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vlan").String(), strconv.Itoa(int(*c.Vlan))))
	}
	if c.FreeformConfig != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("freeform_config").String(), c.FreeformConfig))
	}
	if c.InstanceValues.SviEnabled != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("svi_enabled").String(), strconv.FormatBool(*c.InstanceValues.SviEnabled)))
	}
	return ret
}

func DhcpServersValueHelperStateCheck(RscName string, c resource_networks.NDFCDhcpServersValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.ServerAddress != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("server_address").String(), c.ServerAddress))
	}
	if c.ServerVrf != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("server_vrf").String(), c.ServerVrf))
	}
	return ret
}

func NetworksValueHelperStateCheck(RscName string, c resource_networks.NDFCNetworksValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.VrfName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vrf_name").String(), c.VrfName))
	}
	if c.NetworkId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("network_id").String(), strconv.Itoa(int(*c.NetworkId))))
	}
	if c.VlanId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vlan_id").String(), strconv.Itoa(int(*c.VlanId))))
	}
	if c.DisplayName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("display_name").String(), c.DisplayName))
	}
	if c.NetworkMode != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("network_mode").String(), c.NetworkMode))
	}
	if c.NetworkStatus != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("network_status").String(), c.NetworkStatus))
	}
	if c.L2Data.VlanName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vlan_name").String(), c.L2Data.VlanName))
	}
	if c.MulticastGroup != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("multicast_group").String(), c.MulticastGroup))
	}
	if c.L3Data.GatewayIpv4Address != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("gateway_ipv4_address").String(), c.L3Data.GatewayIpv4Address))
	}
	if c.L3Data.GatewayIpv6Address != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("gateway_ipv6_address").String(), c.L3Data.GatewayIpv6Address))
	}
	if c.L3Data.InterfaceDescription != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("interface_description").String(), c.L3Data.InterfaceDescription))
	}
	if c.L3Data.Mtu != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("mtu").String(), strconv.Itoa(int(*c.L3Data.Mtu))))
	}
	if c.L3Data.ArpSuppression != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("arp_suppression").String(), strconv.FormatBool(*c.L3Data.ArpSuppression)))
	}
	if c.L3Data.RoutingTag != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("routing_tag").String(), strconv.Itoa(int(*c.L3Data.RoutingTag))))
	}
	if c.L3Data.FabricData.DhcpRelayLoopbackId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("dhcp_relay_loopback_id").String(), strconv.Itoa(int(*c.L3Data.FabricData.DhcpRelayLoopbackId))))
	}
	if c.L3Data.FabricData.Trm != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("trm").String(), strconv.FormatBool(*c.L3Data.FabricData.Trm)))
	}
	if c.L3Data.FabricData.IgmpVersion != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("igmp_version").String(), strconv.Itoa(int(*c.L3Data.FabricData.IgmpVersion))))
	}
	if c.L3Data.FabricData.Netflow != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("netflow").String(), strconv.FormatBool(*c.L3Data.FabricData.Netflow)))
	}
	if c.L3Data.FabricData.L2NetflowMonitor != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("l2_netflow_monitor").String(), c.L3Data.FabricData.L2NetflowMonitor))
	}
	if c.L3Data.FabricData.L3NetflowMonitor != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("l3_netflow_monitor").String(), c.L3Data.FabricData.L3NetflowMonitor))
	}
	if c.L3Data.FabricData.GatewayOnBorder != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("gateway_on_border").String(), strconv.FormatBool(*c.L3Data.FabricData.GatewayOnBorder)))
	}
	if c.Deploy {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy").String(), "true"))
	} else {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy").String(), "false"))
	}
	for key, value := range c.Attachments {
		attrNewPath := attrPath.AtName("attachments").AtName(key)
		ret = append(ret, AttachmentsValueHelperStateCheck(RscName, value, attrNewPath)...)
	}
	for i, value := range c.L3Data.FabricData.DhcpServers {
		attrNewPath := attrPath.AtName("dhcp_servers").AtName(strconv.Itoa(i))
		ret = append(ret, DhcpServersValueHelperStateCheck(RscName, value, attrNewPath)...)
	}
	return ret
}
