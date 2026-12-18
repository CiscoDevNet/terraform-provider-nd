// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package datasource_interface

import (
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

func TestInterfacePolicyUnmarshalMTUStringOrNumber(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{name: "string enum", json: `{"policyType":"trunkHost","mtu":"jumbo","adminState":true}`, want: "jumbo"},
		{name: "integer", json: `{"policyType":"routedHost","mtu":9216,"adminState":true}`, want: "9216"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var policy resource_interface_common.NDFCNetworkOSPolicyValue
			if err := unmarshalInterfaceResponse([]byte(test.json), &policy); err != nil {
				t.Fatalf("unmarshal policy: %v", err)
			}
			if policy.Mtu != test.want {
				t.Errorf("Mtu = %q, want %q", policy.Mtu, test.want)
			}
			if policy.PolicyType == "" || policy.AdminState == nil || !*policy.AdminState {
				t.Errorf("other policy fields were not decoded: %+v", policy)
			}
		})
	}
}

func TestInterfaceResponseUnmarshalNumericPolicyValues(t *testing.T) {
	response := `{"interfaceName":"Ethernet1/14","interfaceType":"ethernet","configData":{"mode":"routed","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"routedHost","mtu":9216,"prefix":30,"routingTag":12345,"accessVlan":"100","stormControlBroadcastLevel":"10.5","ptp":"false","associationList":[{"pVlan":"100","sVlan":"200"}]}}}}`
	var interfaceValue resource_interface_common.NDFCInterfacesValue
	if err := unmarshalInterfaceResponse([]byte(response), &interfaceValue); err != nil {
		t.Fatalf("unmarshal interface response: %v", err)
	}
	policy := interfaceValue.ConfigData.NetworkOS.Policy
	for name, got := range map[string]string{
		"mtu":        policy.Mtu,
		"prefix":     policy.Prefix,
		"routingTag": policy.RoutingTag,
	} {
		want := map[string]string{"mtu": "9216", "prefix": "30", "routingTag": "12345"}[name]
		if got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if got := policy.Ptp; got == nil || *got {
		t.Errorf("PolicyPtp = %v, want pointer to false", got)
	}
	if got := policy.AccessVlan; got == nil || *got != 100 {
		t.Errorf("PolicyAccessVlan = %v, want pointer to 100", got)
	}
	if got := policy.StormControlBroadcastLevel; got == nil || *got != 10.5 {
		t.Errorf("PolicyStormControlBroadcastLevel = %v, want pointer to 10.5", got)
	}
	if len(policy.AssociationList) != 1 || policy.AssociationList[0].PVlan == nil || *policy.AssociationList[0].PVlan != 100 || policy.AssociationList[0].SVlan == nil || *policy.AssociationList[0].SVlan != 200 {
		t.Errorf("AssociationList = %+v, want pVlan 100 and sVlan 200", policy.AssociationList)
	}
}

func TestInterfaceResponseNormalizesNestedStringNumbersAndBooleans(t *testing.T) {
	response := `{"interfaceName":"Tunnel1","interfaceType":"tunnel","mode":{"networkOs":{"POLICY":{"mss":"1400","mtu":"1500"}}},"operData":{"mtu":"9216","portChannelId":"10","neighbors":[{"discovered":"false"}]},"configData":{"networkOS":{"policy":{"associationList":[{"pVlan":"100","sVlan":"200"}],"vlanMappingEntries":[{"customerInnerVlanId":"300","dot1qTunnel":"true","providerVlanId":"400"}]}}}}`
	var interfaceValue struct {
		Mode struct {
			NetworkOs struct {
				POLICY struct {
					TunnelPolicyMss *int64 `json:"mss"`
					TunnelPolicyMtu *int64 `json:"mtu"`
				} `json:"POLICY"`
			} `json:"networkOs"`
		} `json:"mode"`
		OperData struct {
			OperDataMtu           *int64 `json:"mtu"`
			OperDataPortChannelId *int64 `json:"portChannelId"`
			OperDataNeighbors     []struct {
				Discovered *bool `json:"discovered"`
			} `json:"neighbors"`
		} `json:"operData"`
		ConfigData resource_interface_common.NDFCConfigDataValue `json:"configData"`
	}
	if err := unmarshalInterfaceResponse([]byte(response), &interfaceValue); err != nil {
		t.Fatalf("unmarshal interface response: %v", err)
	}
	if got := interfaceValue.Mode.NetworkOs.POLICY.TunnelPolicyMss; got == nil || *got != 1400 {
		t.Errorf("tunnel mss = %v, want 1400", got)
	}
	if got := interfaceValue.Mode.NetworkOs.POLICY.TunnelPolicyMtu; got == nil || *got != 1500 {
		t.Errorf("tunnel mtu = %v, want 1500", got)
	}
	if got := interfaceValue.OperData.OperDataMtu; got == nil || *got != 9216 {
		t.Errorf("operational mtu = %v, want 9216", got)
	}
	if got := interfaceValue.OperData.OperDataPortChannelId; got == nil || *got != 10 {
		t.Errorf("operational port-channel ID = %v, want 10", got)
	}
	if len(interfaceValue.OperData.OperDataNeighbors) != 1 || interfaceValue.OperData.OperDataNeighbors[0].Discovered == nil || *interfaceValue.OperData.OperDataNeighbors[0].Discovered {
		t.Errorf("operational neighbors = %+v, want discovered=false", interfaceValue.OperData.OperDataNeighbors)
	}
	policy := interfaceValue.ConfigData.NetworkOS.Policy
	if len(policy.AssociationList) != 1 || policy.AssociationList[0].PVlan == nil || *policy.AssociationList[0].PVlan != 100 {
		t.Errorf("association list = %+v, want pVlan=100", policy.AssociationList)
	}
	if len(policy.VlanMappingEntries) != 1 || policy.VlanMappingEntries[0].CustomerInnerVlanId == nil || *policy.VlanMappingEntries[0].CustomerInnerVlanId != 300 || policy.VlanMappingEntries[0].Dot1qTunnel == nil || !*policy.VlanMappingEntries[0].Dot1qTunnel {
		t.Errorf("VLAN mappings = %+v, want customerInnerVlanId=300 and dot1qTunnel=true", policy.VlanMappingEntries)
	}
}

func TestInterfacePolicyUnmarshalCollisionFieldsAcceptStrings(t *testing.T) {
	var policy resource_interface_common.NDFCNetworkOSPolicyValue
	if err := unmarshalInterfaceResponse([]byte(`{"mtu":"jumbo","prefix":"30","routingTag":"edge"}`), &policy); err != nil {
		t.Fatalf("unmarshal string collision fields: %v", err)
	}
	if policy.Mtu != "jumbo" || policy.Prefix != "30" || policy.RoutingTag != "edge" {
		t.Fatalf("string values changed: mtu=%q prefix=%q routingTag=%q", policy.Mtu, policy.Prefix, policy.RoutingTag)
	}
}
