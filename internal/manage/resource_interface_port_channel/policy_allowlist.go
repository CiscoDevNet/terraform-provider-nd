// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_port_channel

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
)

// l2PortChannelBase lists the policy attributes shared by every L2 NX-OS
// port-channel template (int_port_channel_trunk_host, _access_host,
// _dot1q_tunnel_host, _pvlan_host). Derived from the ND template parameter
// lists (GET /manage/configTemplates/<name>/parameters).
var l2PortChannelBase = []string{
	"admin_state", "bpdu_guard", "cdp", "copy_description", "description",
	"duplex_mode", "freeform_config", "lacp_port_priority", "lacp_rate",
	"lacp_suspend", "member_interfaces", "mtu", "orphan_port",
	"port_channel_id", "port_channel_mode", "port_type_edge_trunk", "speed",
}

// l2PortChannelHostCommon lists the attributes shared by the trunk, access and
// dot1qTunnel templates on top of l2PortChannelBase (everything except PVLAN).
var l2PortChannelHostCommon = []string{
	"bandwidth", "bpdu_filter", "inherit_bandwidth", "link_type",
	"negotiate_auto", "netflow", "netflow_monitor", "netflow_sampler", "pfc",
	"qos", "qos_policy", "queuing_policy", "storm_control",
	"storm_control_action", "storm_control_broadcast_level",
	"storm_control_broadcast_level_pps", "storm_control_multicast_level",
	"storm_control_multicast_level_pps", "storm_control_unicast_level",
	"storm_control_unicast_level_pps",
}

func concat(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// policyAllowedAttrs maps each built-in policyType to the set of
// policy-scoped tf_name attributes that are valid for it. It is the plan-time
// safety net (ValidateConfig has no API client). At apply time
// validateAttrsAgainstTemplate cross-checks against the live ND template.
//
// Identity/structural fields (mode, network_os_type, policy_type, switch_id,
// template_name) are always allowed and are NOT in these sets. The special key
// "userDefined" is absent because userDefined accepts any attributes.
var policyAllowedAttrs = map[string]map[string]bool{
	// int_port_channel_trunk_host
	"trunkPoHost": toSet(concat(l2PortChannelBase, l2PortChannelHostCommon,
		[]string{"allowed_vlans", "monitor", "native_vlan", "vlan_mapping", "vlan_mapping_entries"})...),
	// int_port_channel_access_host
	"accessPoHost": toSet(concat(l2PortChannelBase, l2PortChannelHostCommon,
		[]string{"access_vlan", "monitor"})...),
	// int_port_channel_dot1q_tunnel_host
	"dot1qTunnelPoHost": toSet(concat(l2PortChannelBase, l2PortChannelHostCommon,
		[]string{"access_vlan"})...),
	// int_port_channel_pvlan_host
	"pvlanPoHost": toSet(concat(l2PortChannelBase,
		[]string{"association_list", "mapping_list", "pvlan_allowed_vlans", "pvlan_mode", "pvlan_native_vlan"})...),
	// int_l3_port_channel
	"l3Po": toSet(
		"admin_state", "copy_description", "description", "freeform_config", "ip",
		"ip_redirects", "ipv6", "ipv6_prefix", "member_interfaces", "mtu",
		"netflow", "netflow_monitor", "netflow_sampler", "pfc", "pim_dr_priority",
		"pim_sparse", "port_channel_id", "port_channel_mode", "prefix", "qos",
		"qos_policy", "queuing_policy", "routing_tag", "speed", "vrf_interface",
	),
	// int_monitor_port_channel exposes no template parameters.
	"monitorPo": toSet("port_channel_id"),
}

func toSet(names ...string) map[string]bool {
	s := make(map[string]bool, len(names))
	for _, n := range names {
		s[n] = true
	}
	return s
}

// configuredPolicyAttrs returns the set of policy-scoped tf_name attributes
// that the user explicitly configured (non-null and non-unknown) on an
// interface entry. Identity/structural attributes are excluded.
func configuredPolicyAttrs(e InterfacesValue) map[string]bool {
	set := make(map[string]bool)
	type namedAttr struct {
		name string
		val  attr.Value
	}
	attrs := []namedAttr{
		{"access_vlan", e.AccessVlan},
		{"admin_state", e.AdminState},
		{"allowed_vlans", e.AllowedVlans},
		{"association_list", e.AssociationList},
		{"bandwidth", e.Bandwidth},
		{"bpdu_filter", e.BpduFilter},
		{"bpdu_guard", e.BpduGuard},
		{"cdp", e.Cdp},
		{"copy_description", e.CopyDescription},
		{"description", e.Description},
		{"duplex_mode", e.DuplexMode},
		{"freeform_config", e.FreeformConfig},
		{"inherit_bandwidth", e.InheritBandwidth},
		{"ip", e.Ip},
		{"ip_redirects", e.IpRedirects},
		{"ipv6", e.Ipv6},
		{"ipv6_prefix", e.Ipv6Prefix},
		{"lacp_port_priority", e.LacpPortPriority},
		{"lacp_rate", e.LacpRate},
		{"lacp_suspend", e.LacpSuspend},
		{"link_type", e.LinkType},
		{"mapping_list", e.MappingList},
		{"member_interfaces", e.MemberInterfaces},
		{"monitor", e.Monitor},
		{"mtu", e.Mtu},
		{"native_vlan", e.NativeVlan},
		{"negotiate_auto", e.NegotiateAuto},
		{"netflow", e.Netflow},
		{"netflow_monitor", e.NetflowMonitor},
		{"netflow_sampler", e.NetflowSampler},
		{"orphan_port", e.OrphanPort},
		{"pfc", e.Pfc},
		{"pim_dr_priority", e.PimDrPriority},
		{"pim_sparse", e.PimSparse},
		{"port_channel_id", e.PortChannelId},
		{"port_channel_mode", e.PortChannelMode},
		{"port_type_edge_trunk", e.PortTypeEdgeTrunk},
		{"prefix", e.Prefix},
		{"pvlan_allowed_vlans", e.PvlanAllowedVlans},
		{"pvlan_mode", e.PvlanMode},
		{"pvlan_native_vlan", e.PvlanNativeVlan},
		{"qos", e.Qos},
		{"qos_policy", e.QosPolicy},
		{"queuing_policy", e.QueuingPolicy},
		{"routing_tag", e.RoutingTag},
		{"speed", e.Speed},
		{"storm_control", e.StormControl},
		{"storm_control_action", e.StormControlAction},
		{"storm_control_broadcast_level", e.StormControlBroadcastLevel},
		{"storm_control_broadcast_level_pps", e.StormControlBroadcastLevelPps},
		{"storm_control_multicast_level", e.StormControlMulticastLevel},
		{"storm_control_multicast_level_pps", e.StormControlMulticastLevelPps},
		{"storm_control_unicast_level", e.StormControlUnicastLevel},
		{"storm_control_unicast_level_pps", e.StormControlUnicastLevelPps},
		{"vlan_mapping", e.VlanMapping},
		{"vlan_mapping_entries", e.VlanMappingEntries},
		{"vrf_interface", e.VrfInterface},
	}
	for _, a := range attrs {
		if !a.val.IsNull() && !a.val.IsUnknown() {
			set[a.name] = true
		}
	}
	return set
}
