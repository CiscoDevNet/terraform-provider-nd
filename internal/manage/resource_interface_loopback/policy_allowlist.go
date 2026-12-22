// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_loopback

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
)

const policyUserDefined = "userDefined"

// loopbackDiscriminatorMatrix maps network_os_type to the creatable built-in
// loopback policyTypes (create-path discriminator, verified against OpenAPI
// createInterfaceLoopbackManaged{Nexus,Xe}Type). userDefined is handled
// separately and is valid for both OSes.
var loopbackDiscriminatorMatrix = map[string][]string{
	"nx-os": {"ipfmLoopback", "loopback"},
	"ios-xe": {
		"csr1kvLoopback",
		"csrLoopback",
		"iosXeInternalLoopback",
		"iosXeLoopback",
		"iosXeLoopbackShutNoshut",
		"iosXeUnderlayLoopback",
	},
}

// systemManagedPolicyTypes are listed in the NX-OS loopback subtype enum but
// are NOT creatable (absent from the create discriminator). ND generates
// them for fabric underlay/overlay loopbacks; import rejects them so
// Terraform never takes ownership of a system-managed interface.
var systemManagedPolicyTypes = map[string]bool{
	"phantomRpLoopback":  true,
	"underlayLoopback":   true,
	"vrfLoopback":        true,
	"mplsLoopback":       true,
	"loopbackShutNoshut": true,
	"multisiteLoopback":  true,
}

// policyAllowedAttrs maps each built-in policyType to the policy-scoped
// tf_name attributes valid for it.
// Identity fields (network_os_type, policy_type, switch_id, template_name,
// template_config) are not listed; userDefined is validated separately.
var policyAllowedAttrs = map[string]map[string]bool{
	"csr1kvLoopback":          toSet("admin_state", "freeform_config"),
	"csrLoopback":             toSet("admin_state", "description", "freeform_config", "ip", "vrf_interface"),
	"iosXeInternalLoopback":   toSet("admin_state", "description", "enable_pim", "freeform_config", "ip", "ipv6", "vrf_interface"),
	"iosXeLoopback":           toSet("admin_state", "description", "freeform_config", "ip", "vrf_interface"),
	"iosXeLoopbackShutNoshut": toSet("admin_state"),
	"iosXeUnderlayLoopback":   toSet("admin_state", "description", "freeform_config", "ip", "secondary_ip"),
	"loopback":                toSet("admin_state", "description", "freeform_config", "ip", "ipv6", "route_map_tag", "vrf_interface"),
	"ipfmLoopback": toSet("admin_state", "advertise_loopback", "description", "freeform_config", "ip",
		"is_service_reflect", "routing_tag", "secondary_ip_list", "vrf_interface"),
}

// descriptionMaxLen overrides the schema-level 254-character limit for
// templates that allow less.
var descriptionMaxLen = map[string]int{
	"iosXeLoopback":         200,
	"iosXeInternalLoopback": 200,
}

func toSet(names ...string) map[string]bool {
	s := make(map[string]bool, len(names))
	for _, n := range names {
		s[n] = true
	}
	return s
}

// configuredPolicyAttrs returns the policy-scoped tf_names that are set
// (non-null, non-unknown) on an entry.
func configuredPolicyAttrs(e InterfacesValue) map[string]bool {
	attrs := []struct {
		name string
		val  attr.Value
	}{
		{"admin_state", e.AdminState},
		{"advertise_loopback", e.AdvertiseLoopback},
		{"description", e.Description},
		{"enable_pim", e.EnablePim},
		{"freeform_config", e.FreeformConfig},
		{"ip", e.Ip},
		{"ipv6", e.Ipv6},
		{"is_service_reflect", e.IsServiceReflect},
		{"route_map_tag", e.RouteMapTag},
		{"routing_tag", e.RoutingTag},
		{"secondary_ip", e.SecondaryIp},
		{"secondary_ip_list", e.SecondaryIpList},
		{"vrf_interface", e.VrfInterface},
	}
	set := make(map[string]bool)
	for _, a := range attrs {
		if !a.val.IsNull() && !a.val.IsUnknown() {
			set[a.name] = true
		}
	}
	return set
}
