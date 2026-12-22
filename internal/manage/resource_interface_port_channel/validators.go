// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_port_channel

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// portChannelDiscriminatorMatrix encodes the (mode × network_os_type → legal
// policy_type set) matrix for port-channels. The sentinel "userDefined" is
// universally allowed and handled outside the matrix. Only NX-OS port-channel
// templates have been verified against ND so far.
var portChannelDiscriminatorMatrix = map[string]map[string][]string{
	"trunk":       {"nx-os": {"trunkPoHost"}},
	"access":      {"nx-os": {"accessPoHost"}},
	"dot1qTunnel": {"nx-os": {"dot1qTunnelPoHost"}},
	"pvlan":       {"nx-os": {"pvlanPoHost"}},
	"routed":      {"nx-os": {"l3Po"}},
	"unmanaged":   {"nx-os": {"monitorPo"}},
}

// portChannelNameRe matches `port-channelN`. ND is case-insensitive on the
// name (`Port-channel501` and `port-channel501` address the same interface).
var portChannelNameRe = regexp.MustCompile(`(?i)^port-channel\d+$`)

// portChannelConfigValidator checks:
//   - switch_id mutual exclusion between resource and interface level
//   - interface map keys look like port-channelN
//   - (mode, network_os_type) pair is supported for port-channels
//   - policy_type is legal for that pair (or == "userDefined")
//   - template_name is set iff policy_type == "userDefined"
//   - attributes are valid for the chosen policy_type
//   - cross-field rules taken from the ND templates (pvlan_mode, ip/prefix,
//     ipv6/ipv6_prefix, netflow/netflow_monitor)
type portChannelConfigValidator struct{}

func (v portChannelConfigValidator) Description(_ context.Context) string {
	return "Validates the port-channel (mode, network_os_type, policy_type) matrix, " +
		"the userDefined/template_name contract and per-policy attribute rules."
}

func (v portChannelConfigValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v portChannelConfigValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg InterfacePortChannelModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() || cfg.Interfaces.IsNull() || cfg.Interfaces.IsUnknown() {
		return
	}

	entries := make(map[string]InterfacesValue, len(cfg.Interfaces.Elements()))
	resp.Diagnostics.Append(cfg.Interfaces.ElementsAs(ctx, &entries, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// ---- switch_id mutual exclusion ----
	hasResourceSwitch := !cfg.SwitchId.IsNull() && !cfg.SwitchId.IsUnknown()
	var entriesWithSwitch []string
	for name, e := range entries {
		if !e.SwitchId.IsNull() && !e.SwitchId.IsUnknown() {
			entriesWithSwitch = append(entriesWithSwitch, name)
		}
	}
	sort.Strings(entriesWithSwitch)

	if hasResourceSwitch && len(entriesWithSwitch) > 0 {
		resp.Diagnostics.AddAttributeError(path.Root("switch_id"),
			"switch_id is mutually exclusive between resource level and interface level",
			fmt.Sprintf("Resource-level switch_id is set but the following interfaces also "+
				"configure switch_id: %s. Set switch_id at the resource level OR on each "+
				"interface entry, not both.", strings.Join(entriesWithSwitch, ", ")))
		return
	}
	if !hasResourceSwitch {
		var missing []string
		for name, e := range entries {
			if e.SwitchId.IsNull() || e.SwitchId.IsUnknown() {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			resp.Diagnostics.AddAttributeError(path.Root("switch_id"),
				"switch_id is required",
				fmt.Sprintf("Resource-level switch_id is not set and the following interfaces "+
					"are missing switch_id: %s. Either set switch_id at the resource level (applies "+
					"to all interfaces) or set it on every interface entry.", strings.Join(missing, ", ")))
			return
		}
	}

	ifPath := path.Root("interfaces")
	for name, e := range entries {
		entryPath := ifPath.AtMapKey(name)

		if !portChannelNameRe.MatchString(name) {
			resp.Diagnostics.AddAttributeError(entryPath,
				"Invalid port-channel name",
				fmt.Sprintf("Interface key %q must be of the form port-channelN (for example port-channel100).", name))
		}

		if e.Mode.IsNull() || e.Mode.IsUnknown() ||
			e.NetworkOsType.IsNull() || e.NetworkOsType.IsUnknown() ||
			e.PolicyType.IsNull() || e.PolicyType.IsUnknown() {
			continue
		}
		mode := e.Mode.ValueString()
		os := e.NetworkOsType.ValueString()
		policy := e.PolicyType.ValueString()

		// userDefined requires template_name; non-userDefined forbids it.
		isUser := policy == "userDefined"
		hasTemplate := !e.TemplateName.IsNull() && !e.TemplateName.IsUnknown() && e.TemplateName.ValueString() != ""
		switch {
		case isUser && !hasTemplate:
			resp.Diagnostics.AddAttributeError(entryPath.AtName("template_name"),
				"template_name is required for policy_type=userDefined",
				fmt.Sprintf("Interface %q uses policy_type=userDefined but template_name is not set.", name))
		case !isUser && hasTemplate:
			resp.Diagnostics.AddAttributeError(entryPath.AtName("template_name"),
				"template_name is only valid for policy_type=userDefined",
				fmt.Sprintf("Interface %q has policy_type=%q but template_name is set; only userDefined accepts template_name.", name, policy))
		}

		if isUser {
			// userDefined is always legal — nothing further to check.
			continue
		}

		// Per-policy attribute allow-list check.
		configured := configuredPolicyAttrs(e)
		if allowed, known := policyAllowedAttrs[policy]; known {
			for attr := range configured {
				if !allowed[attr] {
					resp.Diagnostics.AddAttributeError(entryPath.AtName(attr),
						"Attribute not valid for this policy_type",
						fmt.Sprintf("Interface %q uses policy_type=%q which does not support attribute %q.", name, policy, attr))
				}
			}
		}

		byOS, modeOk := portChannelDiscriminatorMatrix[mode]
		if !modeOk {
			resp.Diagnostics.AddAttributeError(entryPath.AtName("mode"),
				"Unsupported port-channel mode",
				fmt.Sprintf("Interface %q uses mode=%q which is not supported for port-channels. Supported modes: %s.",
					name, mode, strings.Join(sortedKeys(portChannelDiscriminatorMatrix), ", ")))
			continue
		}
		policies, osOk := byOS[os]
		if !osOk {
			resp.Diagnostics.AddAttributeError(entryPath.AtName("network_os_type"),
				"Unsupported (mode, network_os_type) combination",
				fmt.Sprintf("Interface %q uses (mode=%q, network_os_type=%q) which is not a supported port-channel combination. Supported OSes for mode=%q: %s.",
					name, mode, os, mode, strings.Join(sortedKeys(byOS), ", ")))
			continue
		}
		if !contains(policies, policy) {
			resp.Diagnostics.AddAttributeError(entryPath.AtName("policy_type"),
				"policy_type is not valid for the chosen (mode, network_os_type)",
				fmt.Sprintf("Interface %q uses policy_type=%q which is not valid for (mode=%q, network_os_type=%q). Valid built-in policy types: %s, or \"userDefined\".",
					name, policy, mode, os, strings.Join(policies, ", ")))
			continue
		}

		// member_interfaces is the full member list and is not computed: it is always
		// required where the policy accepts members (monitorPo and userDefined do not),
		// so ND-side differences show up as drift. Use [] for a port-channel with no members.
		if e.MemberInterfaces.IsNull() && policyAllowedAttrs[policy]["member_interfaces"] {
			resp.Diagnostics.AddAttributeError(entryPath.AtName("member_interfaces"),
				"member_interfaces is required for this policy_type",
				fmt.Sprintf("Interface %q uses policy_type=%q which takes member interfaces. Set member_interfaces to the "+
					"list of member ports, or to [] for a port-channel with no members.", name, policy))
		}

		validatePolicyRules(&resp.Diagnostics, entryPath, name, policy, e, configured)
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// validatePolicyRules enforces the cross-field rules declared by the ND
// port-channel templates (IsMandatory / IsShow expressions):
//
//   - pvlanPoHost: pvlan_mode is mandatory; mapping_list applies to
//     promiscuous/trunkPromiscuous, association_list to host/trunkSecondary;
//     pvlan_allowed_vlans / pvlan_native_vlan do not apply to promiscuous/host.
//   - l3Po: prefix is mandatory when ip is set; ipv6_prefix when ipv6 is set.
//   - netflow_monitor is mandatory when netflow is true.
//   - qos_policy only applies when qos is true.
//   - storm control level and its *_pps counterpart are mutually exclusive.
//   - trunkPoHost: allowed_vlans is mandatory (ND has no default for it);
//     vlan_mapping_entries is mandatory when vlan_mapping is true.
//
// Only values known at plan time are checked.
func validatePolicyRules(dg *diag.Diagnostics, entryPath path.Path, name, policy string,
	e InterfacesValue, configured map[string]bool) {

	if configured["netflow"] && !e.Netflow.IsUnknown() && e.Netflow.ValueBool() &&
		!configured["netflow_monitor"] && !e.NetflowMonitor.IsUnknown() {
		dg.AddAttributeError(entryPath.AtName("netflow_monitor"),
			"netflow_monitor is required when netflow is true",
			fmt.Sprintf("Interface %q enables netflow but does not set netflow_monitor.", name))
	}
	if configured["qos_policy"] && configured["qos"] && !e.Qos.IsUnknown() && !e.Qos.ValueBool() {
		dg.AddAttributeError(entryPath.AtName("qos_policy"),
			"qos_policy requires qos = true",
			fmt.Sprintf("Interface %q sets qos_policy but qos is false.", name))
	}

	for _, pair := range [][2]string{
		{"storm_control_broadcast_level", "storm_control_broadcast_level_pps"},
		{"storm_control_multicast_level", "storm_control_multicast_level_pps"},
		{"storm_control_unicast_level", "storm_control_unicast_level_pps"},
	} {
		if configured[pair[0]] && configured[pair[1]] {
			dg.AddAttributeError(entryPath.AtName(pair[1]),
				"Conflicting storm control levels",
				fmt.Sprintf("Interface %q sets both %s and %s; they are mutually exclusive.", name, pair[0], pair[1]))
		}
	}

	switch policy {
	case "trunkPoHost":
		// The int_port_channel_trunk_host template has no default for allowedVlans;
		// ND rejects the create with "Validation failed for following fields:
		// [allowedVlans]" when it is omitted.
		if !configured["allowed_vlans"] && !e.AllowedVlans.IsUnknown() {
			dg.AddAttributeError(entryPath.AtName("allowed_vlans"),
				"allowed_vlans is required for trunkPoHost",
				fmt.Sprintf("Interface %q uses policy_type=trunkPoHost but allowed_vlans is not set. "+
					"Use 'none', 'all', or VLAN ranges such as 1-200,500-2000,3000.", name))
		}
		// vlanMappingEntries is mandatory when vlanMapping==true.
		if configured["vlan_mapping"] && !e.VlanMapping.IsUnknown() && e.VlanMapping.ValueBool() &&
			!e.VlanMappingEntries.IsUnknown() && len(e.VlanMappingEntries.Elements()) == 0 {
			dg.AddAttributeError(entryPath.AtName("vlan_mapping_entries"),
				"vlan_mapping_entries is required when vlan_mapping is true",
				fmt.Sprintf("Interface %q enables vlan_mapping but does not set any vlan_mapping_entries.", name))
		}
	case "pvlanPoHost":
		if !configured["pvlan_mode"] {
			dg.AddAttributeError(entryPath.AtName("pvlan_mode"),
				"pvlan_mode is required for pvlanPoHost",
				fmt.Sprintf("Interface %q uses policy_type=pvlanPoHost but pvlan_mode is not set.", name))
			return
		}
		if e.PvlanMode.IsUnknown() {
			return
		}
		mode := e.PvlanMode.ValueString()
		switch mode {
		case "promiscuous", "trunkPromiscuous", "host", "trunkSecondary":
		default:
			dg.AddAttributeError(entryPath.AtName("pvlan_mode"),
				"Invalid pvlan_mode",
				fmt.Sprintf("Interface %q has pvlan_mode=%q. Allowed: promiscuous, trunkPromiscuous, host, trunkSecondary.", name, mode))
			return
		}
		usesMapping := mode == "promiscuous" || mode == "trunkPromiscuous"
		usesAssociation := mode == "host" || mode == "trunkSecondary"
		usesVlanLists := mode != "promiscuous" && mode != "host"
		if configured["mapping_list"] && !usesMapping {
			dg.AddAttributeError(entryPath.AtName("mapping_list"),
				"mapping_list not valid for this pvlan_mode",
				fmt.Sprintf("Interface %q: mapping_list applies only to promiscuous and trunkPromiscuous (got %q).", name, mode))
		}
		if configured["association_list"] && !usesAssociation {
			dg.AddAttributeError(entryPath.AtName("association_list"),
				"association_list not valid for this pvlan_mode",
				fmt.Sprintf("Interface %q: association_list applies only to host and trunkSecondary (got %q).", name, mode))
		}
		for _, a := range []string{"pvlan_allowed_vlans", "pvlan_native_vlan"} {
			if configured[a] && !usesVlanLists {
				dg.AddAttributeError(entryPath.AtName(a),
					a+" not valid for this pvlan_mode",
					fmt.Sprintf("Interface %q: %s does not apply to pvlan_mode %q.", name, a, mode))
			}
		}
	case "l3Po":
		if configured["ip"] && !configured["prefix"] {
			dg.AddAttributeError(entryPath.AtName("prefix"),
				"prefix is required when ip is set",
				fmt.Sprintf("Interface %q sets ip but not prefix (IP netmask length, 1-31).", name))
		}
		if configured["ipv6"] && !configured["ipv6_prefix"] {
			dg.AddAttributeError(entryPath.AtName("ipv6_prefix"),
				"ipv6_prefix is required when ipv6 is set",
				fmt.Sprintf("Interface %q sets ipv6 but not ipv6_prefix (1-127).", name))
		}
	}
}
