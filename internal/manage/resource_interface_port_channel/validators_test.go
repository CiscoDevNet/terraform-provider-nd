// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_port_channel

import "testing"

func TestPortChannelMatrixCoverage(t *testing.T) {
	cases := []struct{ mode, os, policy string }{
		{"trunk", "nx-os", "trunkPoHost"},
		{"access", "nx-os", "accessPoHost"},
		{"dot1qTunnel", "nx-os", "dot1qTunnelPoHost"},
		{"pvlan", "nx-os", "pvlanPoHost"},
		{"routed", "nx-os", "l3Po"},
		{"unmanaged", "nx-os", "monitorPo"},
	}
	for _, tc := range cases {
		byOS, ok := portChannelDiscriminatorMatrix[tc.mode]
		if !ok {
			t.Errorf("mode %q missing from matrix", tc.mode)
			continue
		}
		policies, ok := byOS[tc.os]
		if !ok || !contains(policies, tc.policy) {
			t.Errorf("(mode=%q, os=%q) does not list policy %q; got %v", tc.mode, tc.os, tc.policy, policies)
		}
		if _, known := policyAllowedAttrs[tc.policy]; !known {
			t.Errorf("policy %q has no allow-list entry", tc.policy)
		}
	}
}

func TestPortChannelMatrixRejectsUnknown(t *testing.T) {
	bad := []struct{ mode, os, policy string }{
		{"trunk", "nx-os", "accessPoHost"},
		{"access", "nx-os", "trunkPoHost"},
		{"routed", "nx-os", "trunkPoHost"},
		{"trunk", "ios-xe", "trunkPoHost"},
	}
	for _, tc := range bad {
		byOS, modeOk := portChannelDiscriminatorMatrix[tc.mode]
		if !modeOk {
			continue
		}
		policies, osOk := byOS[tc.os]
		if osOk && contains(policies, tc.policy) {
			t.Errorf("matrix unexpectedly accepts (%q, %q, %q)", tc.mode, tc.os, tc.policy)
		}
	}
}

func TestPortChannelNamePattern(t *testing.T) {
	good := []string{"port-channel1", "port-channel501", "Port-channel502", "PORT-CHANNEL10"}
	bad := []string{"port-channel", "portchannel1", "Ethernet1/1", "port-channel1/1", "port-channel1x", ""}
	for _, n := range good {
		if !portChannelNameRe.MatchString(n) {
			t.Errorf("%q should be a valid port-channel name", n)
		}
	}
	for _, n := range bad {
		if portChannelNameRe.MatchString(n) {
			t.Errorf("%q should NOT be a valid port-channel name", n)
		}
	}
}

// TestPortChannelAllowList spot-checks attributes that differ between
// policies, taken from the ND template parameter lists.
func TestPortChannelAllowList(t *testing.T) {
	cases := []struct {
		policy, attr string
		want         bool
	}{
		// trunk only
		{"trunkPoHost", "allowed_vlans", true},
		{"trunkPoHost", "native_vlan", true},
		{"trunkPoHost", "vlan_mapping", true},
		{"trunkPoHost", "access_vlan", false},
		// access
		{"accessPoHost", "access_vlan", true},
		{"accessPoHost", "allowed_vlans", false},
		{"accessPoHost", "monitor", true},
		// dot1q tunnel has no monitor
		{"dot1qTunnelPoHost", "access_vlan", true},
		{"dot1qTunnelPoHost", "monitor", false},
		// pvlan
		{"pvlanPoHost", "pvlan_mode", true},
		{"pvlanPoHost", "mapping_list", true},
		{"pvlanPoHost", "bpdu_filter", false},
		{"pvlanPoHost", "netflow", false},
		// l3
		{"l3Po", "ip", true},
		{"l3Po", "prefix", true},
		{"l3Po", "vrf_interface", true},
		{"l3Po", "lacp_rate", false},
		{"l3Po", "bpdu_guard", false},
		// shared port-channel fields
		{"trunkPoHost", "member_interfaces", true},
		{"accessPoHost", "lacp_port_priority", true},
		{"l3Po", "member_interfaces", true},
		{"l3Po", "copy_description", true},
		{"monitorPo", "member_interfaces", false},
	}
	for _, tc := range cases {
		got := policyAllowedAttrs[tc.policy][tc.attr]
		if got != tc.want {
			t.Errorf("policy %q attr %q: allowed=%v, want %v", tc.policy, tc.attr, got, tc.want)
		}
	}
}
