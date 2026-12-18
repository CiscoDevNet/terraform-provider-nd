// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_port_channel

import (
	"encoding/json"
	"strings"
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

// Fixtures taken from a live ND capture (GET and bulk-create bodies for a
// trunkPoHost port-channel) plus representative payloads for the other
// port-channel policies.
var roundTripCases = []struct {
	name, payload string
}{
	{
		"nx-os trunk trunkPoHost (GET response, ptp as string)",
		`{"switchId":"9U1QYJ2PUAU","interfaceName":"port-channel501","interfaceType":"portChannel","configData":{"mode":"trunk","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"trunkPoHost","adminState":true,"allowedVlans":"none","bpduFilter":"default","bpduGuard":"enable","cdp":true,"copyDescription":false,"duplexMode":"auto","lacpPortPriority":32768,"lacpRate":"normal","lacpSuspend":false,"linkType":"auto","monitor":false,"mtu":"jumbo","negotiateAuto":true,"netflow":false,"orphanPort":false,"pfc":false,"portChannelId":"Port-channel501","portChannelMode":"active","portTypeEdgeTrunk":true,"ports":["eth1/29"],"ptp":"false","qos":false,"speed":"auto","stormControl":false,"stormControlAction":"default","vlanMapping":false}}}}`,
	},
	{
		"nx-os trunk trunkPoHost (create body)",
		`{"interfaceName":"Port-channel502","interfaceType":"portChannel","switchId":"9U1QYJ2PUAU","configData":{"mode":"trunk","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"trunkPoHost","ports":["eth1/28"],"portChannelMode":"active","bpduGuard":"enable","bpduFilter":"default","linkType":"auto","portTypeEdgeTrunk":true,"mtu":"jumbo","speed":"auto","allowedVlans":"none","copyDescription":false,"negotiateAuto":true,"cdp":true,"orphanPort":false,"duplexMode":"auto","lacpSuspend":false,"lacpPortPriority":32768,"lacpRate":"normal","adminState":true,"netflow":false,"pfc":false,"qos":false,"monitor":false,"vlanMapping":false,"stormControl":false}}}}`,
	},
	{
		"nx-os access accessPoHost",
		`{"switchId":"9U1QYJ2PUAU","interfaceName":"port-channel503","interfaceType":"portChannel","configData":{"mode":"access","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"accessPoHost","ports":["eth1/1","eth1/2"],"accessVlan":100,"mtu":"jumbo","lacpRate":"fast","lacpPortPriority":100}}}}`,
	},
	{
		"nx-os pvlan pvlanPoHost",
		`{"switchId":"9U1QYJ2PUAU","interfaceName":"port-channel504","interfaceType":"portChannel","configData":{"mode":"pvlan","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"pvlanPoHost","pvlanMode":"host","pvlanAllowedVlans":"none","mtu":"jumbo"}}}}`,
	},
	{
		"nx-os routed l3Po (numeric mtu and prefix)",
		`{"switchId":"9U1QYJ2PUAU","interfaceName":"port-channel505","interfaceType":"portChannel","configData":{"mode":"routed","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"l3Po","ip":"10.1.1.1","prefix":30,"mtu":9216,"vrfInterface":"default","ports":["eth1/3"]}}}}`,
	},
}

func TestPortChannelModelRoundTrip(t *testing.T) {
	for _, tc := range roundTripCases {
		t.Run(tc.name, func(t *testing.T) {
			var entry resource_interface_common.NDFCInterfacesValue
			if err := json.Unmarshal([]byte(tc.payload), &entry); err != nil {
				t.Fatalf("unmarshal fixture: %v", err)
			}
			out, err := json.Marshal(entry)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			s := string(out)
			for _, want := range []string{`"configData":`, `"networkOS":`, `"policy":`, `"policyType":`} {
				if !strings.Contains(s, want) {
					t.Errorf("marshaled output missing %q; got:\n%s", want, s)
				}
			}
			var again resource_interface_common.NDFCInterfacesValue
			if err := json.Unmarshal(out, &again); err != nil {
				t.Fatalf("re-unmarshal: %v", err)
			}
			a, b := entry.ConfigData.NetworkOS.Policy, again.ConfigData.NetworkOS.Policy
			if entry.ConfigData.Mode != again.ConfigData.Mode ||
				a.PolicyType != b.PolicyType || a.Mtu != b.Mtu || a.Prefix != b.Prefix ||
				strings.Join(a.MemberInterfaces, ",") != strings.Join(b.MemberInterfaces, ",") ||
				a.LacpRate != b.LacpRate {
				t.Errorf("round-trip mismatch:\n in:  %+v\n out: %+v", a, b)
			}
		})
	}
}

// TestPortChannelFieldsDecoded checks that the port-channel specific fields
// (ports, copyDescription, lacp*) are decoded from the ND GET response and
// that a string-typed ptp ("false") does not break decoding.
func TestPortChannelFieldsDecoded(t *testing.T) {
	var entry resource_interface_common.NDFCInterfacesValue
	if err := json.Unmarshal([]byte(roundTripCases[0].payload), &entry); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	p := entry.ConfigData.NetworkOS.Policy
	if len(p.MemberInterfaces) != 1 || p.MemberInterfaces[0] != "eth1/29" {
		t.Errorf("ports not decoded: %v", p.MemberInterfaces)
	}
	if p.CopyDescription == nil || *p.CopyDescription {
		t.Errorf("copyDescription: want false, got %v", p.CopyDescription)
	}
	if p.LacpSuspend == nil || *p.LacpSuspend {
		t.Errorf("lacpSuspend: want false, got %v", p.LacpSuspend)
	}
	if p.LacpPortPriority == nil || *p.LacpPortPriority != 32768 {
		t.Errorf("lacpPortPriority: want 32768, got %v", p.LacpPortPriority)
	}
	if p.LacpRate != "normal" {
		t.Errorf("lacpRate: want normal, got %q", p.LacpRate)
	}
	if p.PortChannelId != "Port-channel501" {
		t.Errorf("portChannelId: want Port-channel501, got %q", p.PortChannelId)
	}
}

// TestPortChannelCollisionWireForm verifies the mtu / prefix wire types for
// the port-channel policies: L2 policies send mtu as a string enum, l3Po
// sends mtu and prefix as numbers.
func TestPortChannelCollisionWireForm(t *testing.T) {
	cases := []struct {
		name, policy, mtu, prefix string
		want, notWant             []string
	}{
		{"trunk mtu string", "trunkPoHost", "jumbo", "", []string{`"mtu":"jumbo"`}, nil},
		{"access mtu string", "accessPoHost", "default", "", []string{`"mtu":"default"`}, nil},
		{"dot1q mtu string", "dot1qTunnelPoHost", "jumbo", "", []string{`"mtu":"jumbo"`}, nil},
		{"pvlan mtu string", "pvlanPoHost", "jumbo", "", []string{`"mtu":"jumbo"`}, nil},
		{
			"l3 numeric mtu and prefix", "l3Po", "9216", "30",
			[]string{`"mtu":9216`, `"prefix":30`},
			[]string{`"mtu":"9216"`, `"prefix":"30"`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(resource_interface_common.NDFCNetworkOSPolicyValue{
				PolicyType: tc.policy, Mtu: tc.mtu, Prefix: tc.prefix,
			})
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			s := string(raw)
			for _, w := range tc.want {
				if !strings.Contains(s, w) {
					t.Errorf("missing %q in %s", w, s)
				}
			}
			for _, w := range tc.notWant {
				if strings.Contains(s, w) {
					t.Errorf("unexpected %q in %s", w, s)
				}
			}
		})
	}
}
