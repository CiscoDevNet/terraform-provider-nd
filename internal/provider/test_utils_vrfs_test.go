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
	"terraform-provider-nd/internal/manage/resource_vrfs"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func VrfsModelHelperStateCheck(RscName string, c resource_vrfs.NDFCVrfsModel, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.FabricName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("fabric_name").String(), c.FabricName))
	}
	if c.DeployAllAttachments {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy_all_attachments").String(), "true"))
	} else {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy_all_attachments").String(), "false"))
	}
	for key, value := range c.Vrfs {
		attrNewPath := attrPath.AtName("vrfs").AtName(key)
		ret = append(ret, VrfsValueHelperStateCheck(RscName, value, attrNewPath)...)
	}
	return ret
}

func AttachmentsValueHelperStateCheck(RscName string, c resource_vrfs.NDFCAttachmentsValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.SwitchName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("switch_name").String(), c.SwitchName))
	}
	if c.Vlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vlan").String(), strconv.Itoa(int(*c.Vlan))))
	}
	if c.AttachState != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("attach_state").String(), c.AttachState))
	}
	if c.Attached != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("attached").String(), strconv.FormatBool(*c.Attached)))
	}
	if c.FreeformConfig != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("freeform_config").String(), c.FreeformConfig))
	}
	if c.InstanceValues.LoopbackId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("loopback_id").String(), strconv.Itoa(int(*c.InstanceValues.LoopbackId))))
	}
	if c.InstanceValues.LoopbackIpv4 != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("loopback_ipv4").String(), c.InstanceValues.LoopbackIpv4))
	}
	if c.InstanceValues.LoopbackIpv6 != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("loopback_ipv6").String(), c.InstanceValues.LoopbackIpv6))
	}
	if c.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("enable_vrf_vpn_route_leaking").String(), strconv.FormatBool(*c.InstanceValues.EnableVrfVpnRouteLeaking)))
	}
	return ret
}

func VrfsValueHelperStateCheck(RscName string, c resource_vrfs.NDFCVrfsValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.VrfId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vrf_id").String(), strconv.Itoa(int(*c.VrfId))))
	}
	if c.CoreData.RouteDistinguisherId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("route_distinguisher_id").String(), strconv.Itoa(int(*c.CoreData.RouteDistinguisherId))))
	}
	if c.VlanId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vlan_id").String(), strconv.Itoa(int(*c.VlanId))))
	}
	if c.CoreData.VlanName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vlan_name").String(), c.CoreData.VlanName))
	}
	if c.CoreData.InterfaceDescription != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("interface_description").String(), c.CoreData.InterfaceDescription))
	}
	if c.CoreData.VrfDescription != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vrf_description").String(), c.CoreData.VrfDescription))
	}
	if c.CoreData.Mtu != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("mtu").String(), strconv.Itoa(int(*c.CoreData.Mtu))))
	}
	if c.FabricData.L3vniWithoutVlan != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("l3vni_without_vlan").String(), strconv.FormatBool(*c.FabricData.L3vniWithoutVlan)))
	}
	if c.CoreData.LoopbackRoutingTag != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("loopback_routing_tag").String(), strconv.Itoa(int(*c.CoreData.LoopbackRoutingTag))))
	}
	if c.CoreData.RedistributeDirectRouteMap != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("redistribute_direct_route_map").String(), c.CoreData.RedistributeDirectRouteMap))
	}
	if c.CoreData.Ipv6RedistributeDirectRouteMap != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ipv6_redistribute_direct_route_map").String(), c.CoreData.Ipv6RedistributeDirectRouteMap))
	}
	if c.CoreData.MaxBgpPaths != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("max_bgp_paths").String(), strconv.Itoa(int(*c.CoreData.MaxBgpPaths))))
	}
	if c.CoreData.MaxIbgpPaths != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("max_ibgp_paths").String(), strconv.Itoa(int(*c.CoreData.MaxIbgpPaths))))
	}
	if c.CoreData.Ipv6LinkLocal != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ipv6_link_local").String(), strconv.FormatBool(*c.CoreData.Ipv6LinkLocal)))
	}
	if c.CoreData.DisableRtAuto != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("disable_rt_auto").String(), strconv.FormatBool(*c.CoreData.DisableRtAuto)))
	}
	if c.VrfStatus != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vrf_status").String(), c.VrfStatus))
	}
	if c.FabricData.AdvertiseHostRoutes != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("advertise_host_routes").String(), strconv.FormatBool(*c.FabricData.AdvertiseHostRoutes)))
	}
	if c.FabricData.AdvertiseDefaultRoute != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("advertise_default_route").String(), strconv.FormatBool(*c.FabricData.AdvertiseDefaultRoute)))
	}
	if c.FabricData.ConfigureStaticDefaultRoute != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("configure_static_default_route").String(), strconv.FormatBool(*c.FabricData.ConfigureStaticDefaultRoute)))
	}
	if c.FabricData.EnableVrfVpnRouteLeaking != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("enable_vrf_vpn_route_leaking").String(), strconv.FormatBool(*c.FabricData.EnableVrfVpnRouteLeaking)))
	}
	if c.FabricData.BgpBestPathRelax != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bgp_best_path_relax").String(), strconv.FormatBool(*c.FabricData.BgpBestPathRelax)))
	}
	if c.FabricData.BgpLogNeighborChange != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bgp_log_neighbor_change").String(), strconv.FormatBool(*c.FabricData.BgpLogNeighborChange)))
	}
	if c.FabricData.BgpAllowAsIn != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bgp_allow_as_in").String(), strconv.FormatBool(*c.FabricData.BgpAllowAsIn)))
	}
	if c.FabricData.BgpAllowAsInNum != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bgp_allow_as_in_num").String(), strconv.Itoa(int(*c.FabricData.BgpAllowAsInNum))))
	}
	if c.FabricData.BgpAsOverride != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bgp_as_override").String(), strconv.FormatBool(*c.FabricData.BgpAsOverride)))
	}
	if c.FabricData.BgpDisablePeerAsCheck != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bgp_disable_peer_as_check").String(), strconv.FormatBool(*c.FabricData.BgpDisablePeerAsCheck)))
	}
	if c.FabricData.BgpSoftReconfigAlways != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bgp_soft_reconfig_always").String(), strconv.FormatBool(*c.FabricData.BgpSoftReconfigAlways)))
	}

	if c.FabricData.BgpPasswordType != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("bgp_password_type").String(), c.FabricData.BgpPasswordType))
	}
	if c.FabricData.Netflow != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("netflow").String(), strconv.FormatBool(*c.FabricData.Netflow)))
	}
	if c.FabricData.NetflowMonitor != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("netflow_monitor").String(), c.FabricData.NetflowMonitor))
	}
	if c.FabricData.TrmData.Trm != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("trm").String(), strconv.FormatBool(*c.FabricData.TrmData.Trm)))
	}
	if c.FabricData.TrmData.NoRp != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("no_rp").String(), strconv.FormatBool(*c.FabricData.TrmData.NoRp)))
	}
	if c.FabricData.TrmData.RpExternal != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("rp_external").String(), strconv.FormatBool(*c.FabricData.TrmData.RpExternal)))
	}
	if c.FabricData.TrmData.RpAddress != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("rp_address").String(), c.FabricData.TrmData.RpAddress))
	}
	if c.FabricData.TrmData.RpLoopbackId != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("rp_loopback_id").String(), strconv.Itoa(int(*c.FabricData.TrmData.RpLoopbackId))))
	}
	if c.FabricData.TrmData.UnderlayMulticastAddress != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("underlay_multicast_address").String(), c.FabricData.TrmData.UnderlayMulticastAddress))
	}
	if c.FabricData.TrmData.OverlayMulticastGroups != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("overlay_multicast_groups").String(), c.FabricData.TrmData.OverlayMulticastGroups))
	}
	if c.FabricData.TrmData.MvpnInterAs != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("mvpn_inter_as").String(), strconv.FormatBool(*c.FabricData.TrmData.MvpnInterAs)))
	}
	if c.FabricData.TrmData.Ipv6Trm != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ipv6_trm").String(), strconv.FormatBool(*c.FabricData.TrmData.Ipv6Trm)))
	}
	if c.FabricData.TrmData.Ipv6NoRp != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ipv6_no_rp").String(), strconv.FormatBool(*c.FabricData.TrmData.Ipv6NoRp)))
	}
	if c.FabricData.TrmData.Ipv6RpExternal != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ipv6_rp_external").String(), strconv.FormatBool(*c.FabricData.TrmData.Ipv6RpExternal)))
	}
	if c.FabricData.TrmData.Ipv6RpAddress != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ipv6_rp_address").String(), c.FabricData.TrmData.Ipv6RpAddress))
	}
	if c.FabricData.TrmData.Ipv6OverlayMulticastGroup != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ipv6_overlay_multicast_group").String(), c.FabricData.TrmData.Ipv6OverlayMulticastGroup))
	}
	if c.DeployAttachments {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy_attachments").String(), "true"))
	} else {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy_attachments").String(), "false"))
	}
	for key, value := range c.Attachments {
		attrNewPath := attrPath.AtName("attachments").AtName(key)
		ret = append(ret, AttachmentsValueHelperStateCheck(RscName, value, attrNewPath)...)
	}
	return ret
}
