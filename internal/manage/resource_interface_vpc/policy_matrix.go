package resource_interface_vpc

import (
	"fmt"
	"strings"
)

// vpcPolicyTypesByMode lists policy types supported by this resource for each
// interface mode. Keep it aligned with provider validation and ND API behavior.
var vpcPolicyTypesByMode = map[string]map[string]bool{
	"trunk": {
		"trunkVpcHost": true, "trunkVpcHostInternal": true,
		"vpcUplink": true, "freeform": true, "userDefined": true,
	},
	"access": {
		"accessVpcHost": true, "accessVpcHostInternal": true,
		"freeform": true, "userDefined": true,
	},
	"fex":         {"aaFexPo": true, "userDefined": true},
	"pvlan":       {"pvlanVpcHost": true, "freeform": true, "userDefined": true},
	"dot1qTunnel": {"dot1qTunnelVpc": true, "freeform": true, "userDefined": true},
	"unmanaged":   {"vpcMonitor": true, "userDefined": true},
}

// isSupportedVPCPolicy reports whether the mode, network OS, and policy type
// form a supported VPC combination. This resource currently supports NX-OS.
func isSupportedVPCPolicy(mode, networkOS, policyType string) bool {
	return networkOS == "nx-os" && vpcPolicyTypesByMode[mode][policyType]
}

// validateVPCPeerSwitchID requires a non-empty ID for the other switch in the
// VPC pair; whitespace alone does not identify a peer.
func validateVPCPeerSwitchID(peerSwitchID string) error {
	if strings.TrimSpace(peerSwitchID) == "" {
		return fmt.Errorf("peer_switch_id is required to create a VPC interface; set the other switch in the configured VPC pair")
	}
	return nil
}
