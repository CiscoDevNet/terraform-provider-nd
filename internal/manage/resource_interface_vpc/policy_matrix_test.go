package resource_interface_vpc

import (
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

func TestSupportedVPCPolicy(t *testing.T) {
	tests := []struct {
		name, mode, networkOS, policyType string
		want                              bool
	}{
		{"trunk host", "trunk", "nx-os", "trunkVpcHost", true},
		{"update uplink", "trunk", "nx-os", "vpcUplink", true},
		{"access host", "access", "nx-os", "accessVpcHost", true},
		{"fex host", "fex", "nx-os", "aaFexPo", true},
		{"pvlan host", "pvlan", "nx-os", "pvlanVpcHost", true},
		{"tunnel host", "dot1qTunnel", "nx-os", "dot1qTunnelVpc", true},
		{"monitor", "unmanaged", "nx-os", "vpcMonitor", true},
		{"custom", "trunk", "nx-os", "userDefined", true},
		{"wrong mode", "trunk", "nx-os", "accessVpcHost", false},
		{"wrong os", "trunk", "ios-xe", "trunkVpcHost", false},
		{"unknown mode", "unknown", "nx-os", "userDefined", false},
		{"wrong policy", "unmanaged", "nx-os", "freeform", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isSupportedVPCPolicy(test.mode, test.networkOS, test.policyType); got != test.want {
				t.Errorf("isSupportedVPCPolicy(%q, %q, %q) = %t, want %t", test.mode, test.networkOS, test.policyType, got, test.want)
			}
		})
	}
}

func TestVPCCreateRejectsUpdateOnlyPolicies(t *testing.T) {
	tests := []struct {
		mode       string
		policyType string
	}{
		{"trunk", "vpcUplink"},
		{"trunk", "trunkVpcHostInternal"},
		{"access", "accessVpcHostInternal"},
		{"trunk", "freeform"},
		{"access", "freeform"},
		{"pvlan", "freeform"},
		{"dot1qTunnel", "freeform"},
	}
	for _, test := range tests {
		t.Run(test.mode+"/"+test.policyType, func(t *testing.T) {
			entries := map[string]resource_interface_common.NDFCInterfacesValue{"port-channel1": vpcTestEntry("serial", test.mode, test.policyType)}
			if err := vpcValidateCreate(entries); err == nil {
				t.Fatalf("expected create rejection for %s/%s", test.mode, test.policyType)
			}
		})
	}
}

func TestVPCPeerSwitchIDRequiredForCreate(t *testing.T) {
	entry := vpcTestEntry("serial", "trunk", "trunkVpcHost")
	entry.ConfigData.NetworkOS.Policy.PeerSwitchId = ""
	if err := vpcValidateCreate(map[string]resource_interface_common.NDFCInterfacesValue{"vpc1": entry}); err == nil {
		t.Fatal("expected create validation to require peer_switch_id")
	}
}

func TestVPCCreateRequiresPeerSwitchID(t *testing.T) {
	entry := vpcTestEntry("serial", "trunk", "trunkVpcHost")
	entry.ConfigData.NetworkOS.Policy.PeerSwitchId = ""
	if err := validateVPCPeerSwitchID(entry.ConfigData.NetworkOS.Policy.PeerSwitchId); err == nil {
		t.Fatal("expected missing peer_switch_id to be rejected")
	}
	entry.ConfigData.NetworkOS.Policy.PeerSwitchId = "   "
	if err := validateVPCPeerSwitchID(entry.ConfigData.NetworkOS.Policy.PeerSwitchId); err == nil {
		t.Fatal("expected whitespace peer_switch_id to be rejected")
	}
	entry.ConfigData.NetworkOS.Policy.PeerSwitchId = "9RRM1OAG41M"
	if err := validateVPCPeerSwitchID(entry.ConfigData.NetworkOS.Policy.PeerSwitchId); err != nil {
		t.Fatalf("expected peer switch serial to pass: %v", err)
	}
}
