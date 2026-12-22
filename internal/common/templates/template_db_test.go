// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package templates

import (
	"testing"
)

// --- CamelToSnake -----------------------------------------------------------

func TestCamelToSnakeBasic(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"accessVlan", "access_vlan"},
		{"adminState", "admin_state"},
		{"bpduGuard", "bpdu_guard"},
		{"extraConfig", "extra_config"},
		{"mtu", "mtu"},
		{"speed", "speed"},
		{"portTypeEdgeTrunk", "port_type_edge_trunk"},
		{"stormControlBroadcastLevel", "storm_control_broadcast_level"},
		{"stormControlBroadcastLevelPps", "storm_control_broadcast_level_pps"},
		{"vrfInterface", "vrf_interface"},
		{"routingTag", "routing_tag"},
		{"pimDrPriority", "pim_dr_priority"},
		{"description", "description"},
		{"cdp", "cdp"},
	}
	for _, tc := range tests {
		got := CamelToSnake(tc.in)
		if got != tc.want {
			t.Errorf("CamelToSnake(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCamelToSnakeAcronyms(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"ipAddress", "ip_address"},
		{"ipV6Address", "ip_v6_address"},
		{"networkOSType", "network_os_type"},
		{"pvlanNativeVlan", "pvlan_native_vlan"},
		{"qosPolicy", "qos_policy"},
		{"ipRedirects", "ip_redirects"},
		{"ipv6Prefix", "ipv6_prefix"},
	}
	for _, tc := range tests {
		got := CamelToSnake(tc.in)
		if got != tc.want {
			t.Errorf("CamelToSnake(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCamelToSnakeEdge(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"", ""},
		{"x", "x"},
		{"X", "x"},
		{"policyType", "policy_type"},
	}
	for _, tc := range tests {
		got := CamelToSnake(tc.in)
		if got != tc.want {
			t.Errorf("CamelToSnake(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// --- PolicyToTemplate -------------------------------------------------------

func TestPolicyToTemplateCompleteness(t *testing.T) {
	// Verify that every Ethernet policy from the attribute summary has a
	// mapping. These are the 24 Ethernet policy types.
	ethernetPolicies := []string{
		"iosXeAccess", "accessHost", "ipfmAccessHost",
		"dot1qTunnelHost",
		"iosXeStackwiseDualActive", "iosXeStackwiseLinkMember",
		"pvlanHost",
		"csrMultisiteIfcMember", "iosXeInternalL3PoMember", "iosXeNumbered",
		"iosXeRoutedHost", "iosXrRoutedHost", "dataBrokerL3Host",
		"endPointLocator", "ipfmL3Port", "routedHost",
		"iosXeTrunkHost", "classicHost", "dataBrokerHost",
		"dataBrokerPoMember", "ipfmTrunkHost", "trunkHost",
		"iosXeMonitor", "monitor",
	}
	for _, p := range ethernetPolicies {
		if _, ok := PolicyToTemplate[p]; !ok {
			t.Errorf("PolicyToTemplate missing ethernet policy %q", p)
		}
	}
}

// --- TemplateInfo helpers ---------------------------------------------------

func TestTemplateInfoHasParamAndType(t *testing.T) {
	info := &TemplateInfo{
		TemplateName: "int_access_host",
		Params: []TemplateParam{
			{Name: "accessVlan", ParamType: "integer"},
			{Name: "mtu", ParamType: "string"},
			{Name: "adminState", ParamType: "boolean"},
		},
		paramByName: map[string]*TemplateParam{},
		tfNames:     map[string]bool{},
	}
	for i := range info.Params {
		p := &info.Params[i]
		info.paramByName[p.Name] = p
		info.tfNames[CamelToSnake(p.Name)] = true
	}

	if !info.HasParam("accessVlan") {
		t.Error("expected HasParam(accessVlan) = true")
	}
	if info.HasParam("bpduGuard") {
		t.Error("expected HasParam(bpduGuard) = false")
	}
	if pt := info.ParamType("mtu"); pt != "string" {
		t.Errorf("ParamType(mtu) = %q, want %q", pt, "string")
	}
	if pt := info.ParamType("missing"); pt != "" {
		t.Errorf("ParamType(missing) = %q, want empty", pt)
	}

	names := info.AllowedTFNames()
	for _, want := range []string{"access_vlan", "mtu", "admin_state"} {
		if !names[want] {
			t.Errorf("AllowedTFNames missing %q", want)
		}
	}
	if names["bpdu_guard"] {
		t.Error("AllowedTFNames should not contain bpdu_guard")
	}
}

func TestDecodeTemplateArrayAndWrapper(t *testing.T) {
	arrayInfo, err := decodeTemplate("int_access_host", []byte(`[{"name":"mtu","parameterType":"string"}]`))
	if err != nil {
		t.Fatalf("array: %v", err)
	}
	if !arrayInfo.HasParam("mtu") {
		t.Fatal("array missing mtu")
	}

	wrap := []byte(`{
		"templateName":"feature_enable",
		"contentType":"templateCli",
		"supportedPlatforms":["N9K"],
		"parameters":[
			{"name":"featureName","parameterType":"string"},
			{"name":"accessVlan","parameterType":"integer","defaultValue":1}
		]
	}`)
	wrapInfo, err := decodeTemplate("feature_enable", wrap)
	if err != nil {
		t.Fatalf("wrapper: %v", err)
	}
	if wrapInfo.ContentType != "templateCli" {
		t.Errorf("ContentType = %q", wrapInfo.ContentType)
	}
	if wrapInfo.ParamType("accessVlan") != "integer" {
		t.Errorf("ParamType = %q", wrapInfo.ParamType("accessVlan"))
	}
	if !wrapInfo.paramByName["accessVlan"].HasDefault() {
		t.Error("numeric defaultValue should count")
	}
}

func TestUnknownAndMissingValidation(t *testing.T) {
	info, err := decodeTemplate("feature_enable", []byte(`{
		"parameters":[
			{"name":"featureName","optional":false},
			{"name":"TRACK_ID","optional":true}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}

	unknown := info.UnknownParamNames(map[string]string{
		"featureName":    "bfd",
		"NOT_A_TEMPLATE": "x",
	})
	if len(unknown) != 1 || unknown[0] != "NOT_A_TEMPLATE" {
		t.Errorf("UnknownParamNames = %#v", unknown)
	}

	missing := info.MissingRequiredNames(map[string]string{})
	if len(missing) != 1 || missing[0] != "featureName" {
		t.Errorf("MissingRequiredNames = %#v", missing)
	}

	tfUnknown := info.UnknownTFNames(map[string]bool{"feature_name": true, "mtu": true})
	if len(tfUnknown) != 1 || tfUnknown[0] != "mtu" {
		t.Errorf("UnknownTFNames = %#v", tfUnknown)
	}
}

func TestPolicyToTemplateLoopback(t *testing.T) {
	want := map[string]string{
		"csr1kvLoopback": "csr1kv_loopback", "csrLoopback": "csr_int_loopback",
		"iosXeInternalLoopback": "ios_xe_int_loopback_internal", "iosXeLoopback": "ios_xe_int_loopback",
		"iosXeLoopbackShutNoshut": "ios_xe_int_loopback_admin_state", "iosXeUnderlayLoopback": "ios_xe_int_underlay_loopback",
		"ipfmLoopback": "int_ipfm_loopback", "loopback": "int_loopback",
	}
	for p, tmpl := range want {
		if got := PolicyToTemplate[p]; got != tmpl {
			t.Errorf("PolicyToTemplate[%q] = %q, want %q", p, got, tmpl)
		}
	}
}

func TestDecodeTemplateLoopbackParams(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "wrapped loopback parameters",
			raw:  `{"name":"int_ipfm_loopback","contentType":"python","parameters":[{"name":"vrfInterface","parameterType":"string"},{"name":"routingTag","parameterType":"string"}]}`,
			want: []string{"vrfInterface", "routingTag"},
		},
		{
			name: "bare loopback parameters",
			raw:  `[{"name":"ip","parameterType":"ipV4Address"}]`,
			want: []string{"ip"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			info, err := decodeTemplate("int_ipfm_loopback", []byte(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			if len(info.Params) != len(tc.want) {
				t.Fatalf("got %d parameters, want %d", len(info.Params), len(tc.want))
			}
			for i, name := range tc.want {
				if got := info.Params[i].Name; got != name {
					t.Errorf("parameter %d = %q, want %q", i, got, name)
				}
			}
		})
	}
	if _, err := decodeTemplate("int_ipfm_loopback", []byte(`"x"`)); err == nil {
		t.Error("expected error for invalid payload")
	}
}
