// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_loopback

import (
	"context"
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// loopbackConfigValidator checks, per interface entry:
//   - switch_id mutual exclusion between resource level and entry level
//   - policy_type is valid for network_os_type (or userDefined)
//   - userDefined requires template_name AND template_config; built-in
//     policies forbid both
//   - built-in policies only set attributes their template supports
//   - per-policy description length, IPv4/IPv6 formats, duplicate
//     secondary IPs (warning)
type loopbackConfigValidator struct{}

func (v loopbackConfigValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg InterfaceLoopbackModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() || cfg.Interfaces.IsNull() || cfg.Interfaces.IsUnknown() {
		return
	}
	entries := make(map[string]InterfacesValue, len(cfg.Interfaces.Elements()))
	resp.Diagnostics.Append(cfg.Interfaces.ElementsAs(ctx, &entries, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !validateSwitchIds(&resp.Diagnostics, cfg.SwitchId, entries) {
		return
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names) // deterministic diagnostics
	for _, name := range names {
		validateEntry(ctx, &resp.Diagnostics, path.Root("interfaces").AtMapKey(name), name, entries[name])
	}
}

// validateSwitchIds enforces that switch_id is supplied at exactly one level.
func validateSwitchIds(dg *diag.Diagnostics, rscSwitch basetypes.StringValue, entries map[string]InterfacesValue) bool {
	// Blank values count as unset, matching PreMarshal's TrimSpace.
	present := func(v basetypes.StringValue) bool {
		return v.IsUnknown() || (!v.IsNull() && strings.TrimSpace(v.ValueString()) != "")
	}
	hasResourceSwitch := present(rscSwitch)
	var withSwitch, missing []string
	for name, e := range entries {
		if !present(e.SwitchId) {
			missing = append(missing, name)
		} else {
			withSwitch = append(withSwitch, name)
		}
	}
	sort.Strings(withSwitch)
	sort.Strings(missing)
	switch {
	case hasResourceSwitch && len(withSwitch) > 0:
		dg.AddAttributeError(path.Root("switch_id"),
			"switch_id is mutually exclusive between resource level and interface level",
			fmt.Sprintf("Resource-level switch_id is set but the following interfaces also "+
				"configure switch_id: %s. Set switch_id at the resource level OR on each "+
				"interface entry, not both.", strings.Join(withSwitch, ", ")))
		return false
	case !hasResourceSwitch && len(missing) > 0:
		dg.AddAttributeError(path.Root("switch_id"),
			"switch_id is required",
			fmt.Sprintf("Resource-level switch_id is not set and the following interfaces "+
				"are missing switch_id: %s. Either set switch_id at the resource level (applies "+
				"to all interfaces) or set it on every interface entry.", strings.Join(missing, ", ")))
		return false
	}
	return true
}

func isSet(v interface {
	IsNull() bool
	IsUnknown() bool
}) bool {
	return !v.IsNull() && !v.IsUnknown()
}

func validateEntry(ctx context.Context, dg *diag.Diagnostics, p path.Path, name string, e InterfacesValue) {
	if !isSet(e.NetworkOsType) || !isSet(e.PolicyType) {
		return
	}
	os := e.NetworkOsType.ValueString()
	policy := e.PolicyType.ValueString()

	// userDefined contract (OpenAPI userDefinedInterfaceProperties requires
	// both templateName and templateConfig).
	hasName := isSet(e.TemplateName) && e.TemplateName.ValueString() != ""
	hasConfig := isSet(e.TemplateConfig)
	if policy == policyUserDefined {
		if !hasName && !e.TemplateName.IsUnknown() {
			dg.AddAttributeError(p.AtName("template_name"), "template_name is required for policy_type=userDefined",
				fmt.Sprintf("Interface %q uses policy_type=userDefined but template_name is not set.", name))
		}
		// An empty map is rejected: ND requires templateConfig, the codec
		// omits empty maps and reads them back as null, so {} cannot
		// round-trip.
		if e.TemplateConfig.IsNull() || (!e.TemplateConfig.IsUnknown() && len(e.TemplateConfig.Elements()) == 0) {
			dg.AddAttributeError(p.AtName("template_config"), "template_config is required for policy_type=userDefined",
				fmt.Sprintf("Interface %q uses policy_type=userDefined but template_config is not set or empty. "+
					"Provide at least one template parameter.", name))
		}
		for attr := range configuredPolicyAttrs(e) {
			dg.AddAttributeError(p.AtName(attr), "Attribute not valid for policy_type=userDefined",
				fmt.Sprintf("Interface %q uses policy_type=userDefined; set template parameters in "+
					"template_config instead of %q.", name, attr))
		}
		return
	}
	if hasName {
		dg.AddAttributeError(p.AtName("template_name"), "template_name is only valid for policy_type=userDefined",
			fmt.Sprintf("Interface %q has policy_type=%q but template_name is set.", name, policy))
	}
	if hasConfig {
		dg.AddAttributeError(p.AtName("template_config"), "template_config is only valid for policy_type=userDefined",
			fmt.Sprintf("Interface %q has policy_type=%q but template_config is set.", name, policy))
	}

	// Discriminator matrix.
	if policies, ok := loopbackDiscriminatorMatrix[os]; ok && !contains(policies, policy) {
		dg.AddAttributeError(p.AtName("policy_type"), "policy_type is not valid for the chosen network_os_type",
			fmt.Sprintf("Interface %q uses policy_type=%q which is not valid for network_os_type=%q. "+
				"Valid built-in policy types: %s, or \"userDefined\".", name, policy, os, strings.Join(policies, ", ")))
		return
	}

	// Per-policy attribute allow-list.
	if allowed, ok := policyAllowedAttrs[policy]; ok {
		configured := configuredPolicyAttrs(e)
		attrs := make([]string, 0, len(configured))
		for a := range configured {
			attrs = append(attrs, a)
		}
		sort.Strings(attrs)
		for _, a := range attrs {
			if !allowed[a] {
				dg.AddAttributeError(p.AtName(a), "Attribute not valid for this policy_type",
					fmt.Sprintf("Interface %q uses policy_type=%q which does not support attribute %q.", name, policy, a))
			}
		}
	}

	if max, ok := descriptionMaxLen[policy]; ok && isSet(e.Description) && len(e.Description.ValueString()) > max {
		dg.AddAttributeError(p.AtName("description"), "description too long for this policy_type",
			fmt.Sprintf("Interface %q uses policy_type=%q which allows at most %d characters in description (got %d).",
				name, policy, max, len(e.Description.ValueString())))
	}

	validateIP(dg, p.AtName("ip"), e.Ip, false)
	validateIP(dg, p.AtName("secondary_ip"), e.SecondaryIp, false)
	validateIP(dg, p.AtName("ipv6"), e.Ipv6, true)
	validateSecondaryIPList(ctx, dg, p.AtName("secondary_ip_list"), name, e)
}

// validateIP checks a plain address (no prefix) of the requested family.
func validateIP(dg *diag.Diagnostics, p path.Path, v basetypes.StringValue, v6 bool) {
	if !isSet(v) {
		return
	}
	addr, err := netip.ParseAddr(v.ValueString())
	family := "IPv4"
	if v6 {
		family = "IPv6"
	}
	if err != nil || (v6 && !addr.Is6()) || (!v6 && !addr.Is4()) {
		dg.AddAttributeError(p, "Invalid "+family+" address",
			fmt.Sprintf("%q is not a valid %s address (no prefix length).", v.ValueString(), family))
	}
}

func validateSecondaryIPList(ctx context.Context, dg *diag.Diagnostics, p path.Path, name string, e InterfacesValue) {
	if !isSet(e.SecondaryIpList) {
		return
	}
	var items []SecondaryIpListValue
	if d := e.SecondaryIpList.ElementsAs(ctx, &items, false); d.HasError() {
		return
	}
	seen := map[string]bool{}
	for i, it := range items {
		validateIP(dg, p.AtListIndex(i).AtName("ip"), it.Ip, false)
		if !isSet(it.Ip) {
			continue
		}
		ip := it.Ip.ValueString()
		if seen[ip] {
			dg.AddAttributeWarning(p.AtListIndex(i).AtName("ip"), "Duplicate secondary IP",
				fmt.Sprintf("Interface %q lists secondary IP %q more than once.", name, ip))
		}
		seen[ip] = true
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
