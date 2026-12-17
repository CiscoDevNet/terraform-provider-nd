// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

// Code generated;  DO NOT EDIT.

package resource_interface_vpc

import (
	"log"
	. "terraform-provider-nd/internal/common/types"
)

func (v NDFCAssociationListValue) DeepEqual(c NDFCAssociationListValue) int {
	cf := false

	if v.PVlan != nil && c.PVlan != nil {
		if *v.PVlan != *c.PVlan {
			log.Printf("v.PVlan=%v, c.PVlan=%v", *v.PVlan, *c.PVlan)
			return RequiresUpdate
		}
	} else {
		if v.PVlan != nil {
			log.Printf("v.PVlan=%v", *v.PVlan)
			return RequiresUpdate
		} else if c.PVlan != nil {
			log.Printf("c.PVlan=%v", *c.PVlan)
			return RequiresUpdate
		}
	}

	if v.SVlan != nil && c.SVlan != nil {
		if *v.SVlan != *c.SVlan {
			log.Printf("v.SVlan=%v, c.SVlan=%v", *v.SVlan, *c.SVlan)
			return RequiresUpdate
		}
	} else {
		if v.SVlan != nil {
			log.Printf("v.SVlan=%v", *v.SVlan)
			return RequiresUpdate
		} else if c.SVlan != nil {
			log.Printf("c.SVlan=%v", *c.SVlan)
			return RequiresUpdate
		}
	}

	if cf {
		return ControlFlagUpdate
	}
	return ValuesDeeplyEqual
}

func (v NDFCMappingListValue) DeepEqual(c NDFCMappingListValue) int {
	cf := false

	if v.PVlan != nil && c.PVlan != nil {
		if *v.PVlan != *c.PVlan {
			log.Printf("v.PVlan=%v, c.PVlan=%v", *v.PVlan, *c.PVlan)
			return RequiresUpdate
		}
	} else {
		if v.PVlan != nil {
			log.Printf("v.PVlan=%v", *v.PVlan)
			return RequiresUpdate
		} else if c.PVlan != nil {
			log.Printf("c.PVlan=%v", *c.PVlan)
			return RequiresUpdate
		}
	}

	if v.SVlan != nil && c.SVlan != nil {
		if *v.SVlan != *c.SVlan {
			log.Printf("v.SVlan=%v, c.SVlan=%v", *v.SVlan, *c.SVlan)
			return RequiresUpdate
		}
	} else {
		if v.SVlan != nil {
			log.Printf("v.SVlan=%v", *v.SVlan)
			return RequiresUpdate
		} else if c.SVlan != nil {
			log.Printf("c.SVlan=%v", *c.SVlan)
			return RequiresUpdate
		}
	}

	if cf {
		return ControlFlagUpdate
	}
	return ValuesDeeplyEqual
}

func (v NDFCVlanMappingEntriesValue) DeepEqual(c NDFCVlanMappingEntriesValue) int {
	cf := false

	if len(v.CustomerVlanId) != len(c.CustomerVlanId) {
		log.Printf("len(v.CustomerVlanId)=%d, len(c.CustomerVlanId)=%d", len(v.CustomerVlanId), len(c.CustomerVlanId))
		return PortListUpdate
	}
	for i := range v.CustomerVlanId {
		if v.CustomerVlanId[i] != c.CustomerVlanId[i] {
			log.Printf("v.CustomerVlanId[%d]=%s, c.CustomerVlanId[%d]=%s", i, v.CustomerVlanId[i], i, c.CustomerVlanId[i])
			return PortListUpdate
		}
	}

	if v.CustomerInnerVlanId != nil && c.CustomerInnerVlanId != nil {
		if *v.CustomerInnerVlanId != *c.CustomerInnerVlanId {
			log.Printf("v.CustomerInnerVlanId=%v, c.CustomerInnerVlanId=%v", *v.CustomerInnerVlanId, *c.CustomerInnerVlanId)
			return RequiresUpdate
		}
	} else {
		if v.CustomerInnerVlanId != nil {
			log.Printf("v.CustomerInnerVlanId=%v", *v.CustomerInnerVlanId)
			return RequiresUpdate
		} else if c.CustomerInnerVlanId != nil {
			log.Printf("c.CustomerInnerVlanId=%v", *c.CustomerInnerVlanId)
			return RequiresUpdate
		}
	}

	if v.Dot1qTunnel != c.Dot1qTunnel {
		log.Printf("v.Dot1qTunnel=%v, c.Dot1qTunnel=%v", v.Dot1qTunnel, c.Dot1qTunnel)
		return RequiresUpdate
	}

	if v.ProviderVlanId != nil && c.ProviderVlanId != nil {
		if *v.ProviderVlanId != *c.ProviderVlanId {
			log.Printf("v.ProviderVlanId=%v, c.ProviderVlanId=%v", *v.ProviderVlanId, *c.ProviderVlanId)
			return RequiresUpdate
		}
	} else {
		if v.ProviderVlanId != nil {
			log.Printf("v.ProviderVlanId=%v", *v.ProviderVlanId)
			return RequiresUpdate
		} else if c.ProviderVlanId != nil {
			log.Printf("c.ProviderVlanId=%v", *c.ProviderVlanId)
			return RequiresUpdate
		}
	}

	if cf {
		return ControlFlagUpdate
	}
	return ValuesDeeplyEqual
}

func (v NDFCInterfacesValue) DeepEqual(c NDFCInterfacesValue) int {
	cf := false
	if v.SwitchId != c.SwitchId {
		log.Printf("v.SwitchId=%v, c.SwitchId=%v", v.SwitchId, c.SwitchId)
		return RequiresReplace
	}
	if v.ConfigData.Mode != c.ConfigData.Mode {
		log.Printf("v.ConfigData.Mode=%v, c.ConfigData.Mode=%v", v.ConfigData.Mode, c.ConfigData.Mode)
		return RequiresReplace
	}
	if v.ConfigData.NetworkOS.NetworkOsType != c.ConfigData.NetworkOS.NetworkOsType {
		log.Printf("v.ConfigData.NetworkOS.NetworkOsType=%v, c.ConfigData.NetworkOS.NetworkOsType=%v", v.ConfigData.NetworkOS.NetworkOsType, c.ConfigData.NetworkOS.NetworkOsType)
		return RequiresReplace
	}
	if v.ConfigData.NetworkOS.Policy.PolicyType != c.ConfigData.NetworkOS.Policy.PolicyType {
		log.Printf("v.ConfigData.NetworkOS.Policy.PolicyType=%v, c.ConfigData.NetworkOS.Policy.PolicyType=%v", v.ConfigData.NetworkOS.Policy.PolicyType, c.ConfigData.NetworkOS.Policy.PolicyType)
		return RequiresUpdate
	}
	if v.ConfigData.NetworkOS.Policy.TemplateName != "" {
		if v.ConfigData.NetworkOS.Policy.TemplateName != c.ConfigData.NetworkOS.Policy.TemplateName {
			log.Printf("v.ConfigData.NetworkOS.Policy.TemplateName=%v, c.ConfigData.NetworkOS.Policy.TemplateName=%v", v.ConfigData.NetworkOS.Policy.TemplateName, c.ConfigData.NetworkOS.Policy.TemplateName)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.TemplateName=%v, c.ConfigData.NetworkOS.Policy.TemplateName=%v", v.ConfigData.NetworkOS.Policy.TemplateName, c.ConfigData.NetworkOS.Policy.TemplateName)
	}

	if len(v.ConfigData.NetworkOS.Policy.TemplateConfig) != len(c.ConfigData.NetworkOS.Policy.TemplateConfig) {
		log.Printf("v.ConfigData.NetworkOS.Policy.TemplateConfig len=%d, c.ConfigData.NetworkOS.Policy.TemplateConfig len=%d", len(v.ConfigData.NetworkOS.Policy.TemplateConfig), len(c.ConfigData.NetworkOS.Policy.TemplateConfig))
		return RequiresUpdate
	}
	for kk, vv := range v.ConfigData.NetworkOS.Policy.TemplateConfig {
		cc, ok := c.ConfigData.NetworkOS.Policy.TemplateConfig[kk]
		if !ok || vv != cc {
			log.Printf("v.ConfigData.NetworkOS.Policy.TemplateConfig[%s]=%s, c=%s (ok=%v)", kk, vv, cc, ok)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.AccessVlan != nil && c.ConfigData.NetworkOS.Policy.AccessVlan != nil {
		if *v.ConfigData.NetworkOS.Policy.AccessVlan != *c.ConfigData.NetworkOS.Policy.AccessVlan {
			log.Printf("v.ConfigData.NetworkOS.Policy.AccessVlan=%v, c.ConfigData.NetworkOS.Policy.AccessVlan=%v", *v.ConfigData.NetworkOS.Policy.AccessVlan, *c.ConfigData.NetworkOS.Policy.AccessVlan)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.AccessVlan != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.AccessVlan=%v", *v.ConfigData.NetworkOS.Policy.AccessVlan)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.AccessVlan != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.AccessVlan=%v", *c.ConfigData.NetworkOS.Policy.AccessVlan)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.AdminState != nil && c.ConfigData.NetworkOS.Policy.AdminState != nil {
		if *v.ConfigData.NetworkOS.Policy.AdminState != *c.ConfigData.NetworkOS.Policy.AdminState {
			log.Printf("v.ConfigData.NetworkOS.Policy.AdminState=%v, c.ConfigData.NetworkOS.Policy.AdminState=%v", *v.ConfigData.NetworkOS.Policy.AdminState, *c.ConfigData.NetworkOS.Policy.AdminState)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.AdminState != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.AdminState=%v", *v.ConfigData.NetworkOS.Policy.AdminState)
		} else if c.ConfigData.NetworkOS.Policy.AdminState != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.AdminState=%v", *c.ConfigData.NetworkOS.Policy.AdminState)
		}
	}
	if v.ConfigData.NetworkOS.Policy.AllowedVlans != "" {
		if v.ConfigData.NetworkOS.Policy.AllowedVlans != c.ConfigData.NetworkOS.Policy.AllowedVlans {
			log.Printf("v.ConfigData.NetworkOS.Policy.AllowedVlans=%v, c.ConfigData.NetworkOS.Policy.AllowedVlans=%v", v.ConfigData.NetworkOS.Policy.AllowedVlans, c.ConfigData.NetworkOS.Policy.AllowedVlans)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.AllowedVlans=%v, c.ConfigData.NetworkOS.Policy.AllowedVlans=%v", v.ConfigData.NetworkOS.Policy.AllowedVlans, c.ConfigData.NetworkOS.Policy.AllowedVlans)
	}

	if v.ConfigData.NetworkOS.Policy.Bandwidth != nil && c.ConfigData.NetworkOS.Policy.Bandwidth != nil {
		if *v.ConfigData.NetworkOS.Policy.Bandwidth != *c.ConfigData.NetworkOS.Policy.Bandwidth {
			log.Printf("v.ConfigData.NetworkOS.Policy.Bandwidth=%v, c.ConfigData.NetworkOS.Policy.Bandwidth=%v", *v.ConfigData.NetworkOS.Policy.Bandwidth, *c.ConfigData.NetworkOS.Policy.Bandwidth)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.Bandwidth != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.Bandwidth=%v", *v.ConfigData.NetworkOS.Policy.Bandwidth)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.Bandwidth != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.Bandwidth=%v", *c.ConfigData.NetworkOS.Policy.Bandwidth)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.BpduFilter != "" {
		if v.ConfigData.NetworkOS.Policy.BpduFilter != c.ConfigData.NetworkOS.Policy.BpduFilter {
			log.Printf("v.ConfigData.NetworkOS.Policy.BpduFilter=%v, c.ConfigData.NetworkOS.Policy.BpduFilter=%v", v.ConfigData.NetworkOS.Policy.BpduFilter, c.ConfigData.NetworkOS.Policy.BpduFilter)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.BpduFilter=%v, c.ConfigData.NetworkOS.Policy.BpduFilter=%v", v.ConfigData.NetworkOS.Policy.BpduFilter, c.ConfigData.NetworkOS.Policy.BpduFilter)
	}
	if v.ConfigData.NetworkOS.Policy.BpduGuard != "" {
		if v.ConfigData.NetworkOS.Policy.BpduGuard != c.ConfigData.NetworkOS.Policy.BpduGuard {
			log.Printf("v.ConfigData.NetworkOS.Policy.BpduGuard=%v, c.ConfigData.NetworkOS.Policy.BpduGuard=%v", v.ConfigData.NetworkOS.Policy.BpduGuard, c.ConfigData.NetworkOS.Policy.BpduGuard)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.BpduGuard=%v, c.ConfigData.NetworkOS.Policy.BpduGuard=%v", v.ConfigData.NetworkOS.Policy.BpduGuard, c.ConfigData.NetworkOS.Policy.BpduGuard)
	}

	if v.ConfigData.NetworkOS.Policy.Cdp != nil && c.ConfigData.NetworkOS.Policy.Cdp != nil {
		if *v.ConfigData.NetworkOS.Policy.Cdp != *c.ConfigData.NetworkOS.Policy.Cdp {
			log.Printf("v.ConfigData.NetworkOS.Policy.Cdp=%v, c.ConfigData.NetworkOS.Policy.Cdp=%v", *v.ConfigData.NetworkOS.Policy.Cdp, *c.ConfigData.NetworkOS.Policy.Cdp)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.Cdp != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.Cdp=%v", *v.ConfigData.NetworkOS.Policy.Cdp)
		} else if c.ConfigData.NetworkOS.Policy.Cdp != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.Cdp=%v", *c.ConfigData.NetworkOS.Policy.Cdp)
		}
	}

	if v.ConfigData.NetworkOS.Policy.CopyDescription != nil && c.ConfigData.NetworkOS.Policy.CopyDescription != nil {
		if *v.ConfigData.NetworkOS.Policy.CopyDescription != *c.ConfigData.NetworkOS.Policy.CopyDescription {
			log.Printf("v.ConfigData.NetworkOS.Policy.CopyDescription=%v, c.ConfigData.NetworkOS.Policy.CopyDescription=%v", *v.ConfigData.NetworkOS.Policy.CopyDescription, *c.ConfigData.NetworkOS.Policy.CopyDescription)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.CopyDescription != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.CopyDescription=%v", *v.ConfigData.NetworkOS.Policy.CopyDescription)
		} else if c.ConfigData.NetworkOS.Policy.CopyDescription != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.CopyDescription=%v", *c.ConfigData.NetworkOS.Policy.CopyDescription)
		}
	}
	if v.ConfigData.NetworkOS.Policy.Description != "" {
		if v.ConfigData.NetworkOS.Policy.Description != c.ConfigData.NetworkOS.Policy.Description {
			log.Printf("v.ConfigData.NetworkOS.Policy.Description=%v, c.ConfigData.NetworkOS.Policy.Description=%v", v.ConfigData.NetworkOS.Policy.Description, c.ConfigData.NetworkOS.Policy.Description)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.Description=%v, c.ConfigData.NetworkOS.Policy.Description=%v", v.ConfigData.NetworkOS.Policy.Description, c.ConfigData.NetworkOS.Policy.Description)
	}
	if v.ConfigData.NetworkOS.Policy.DuplexMode != "" {
		if v.ConfigData.NetworkOS.Policy.DuplexMode != c.ConfigData.NetworkOS.Policy.DuplexMode {
			log.Printf("v.ConfigData.NetworkOS.Policy.DuplexMode=%v, c.ConfigData.NetworkOS.Policy.DuplexMode=%v", v.ConfigData.NetworkOS.Policy.DuplexMode, c.ConfigData.NetworkOS.Policy.DuplexMode)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.DuplexMode=%v, c.ConfigData.NetworkOS.Policy.DuplexMode=%v", v.ConfigData.NetworkOS.Policy.DuplexMode, c.ConfigData.NetworkOS.Policy.DuplexMode)
	}
	if v.ConfigData.NetworkOS.Policy.ExtraConfig != "" {
		if v.ConfigData.NetworkOS.Policy.ExtraConfig != c.ConfigData.NetworkOS.Policy.ExtraConfig {
			log.Printf("v.ConfigData.NetworkOS.Policy.ExtraConfig=%v, c.ConfigData.NetworkOS.Policy.ExtraConfig=%v", v.ConfigData.NetworkOS.Policy.ExtraConfig, c.ConfigData.NetworkOS.Policy.ExtraConfig)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.ExtraConfig=%v, c.ConfigData.NetworkOS.Policy.ExtraConfig=%v", v.ConfigData.NetworkOS.Policy.ExtraConfig, c.ConfigData.NetworkOS.Policy.ExtraConfig)
	}

	if v.ConfigData.NetworkOS.Policy.FexId != nil && c.ConfigData.NetworkOS.Policy.FexId != nil {
		if *v.ConfigData.NetworkOS.Policy.FexId != *c.ConfigData.NetworkOS.Policy.FexId {
			log.Printf("v.ConfigData.NetworkOS.Policy.FexId=%v, c.ConfigData.NetworkOS.Policy.FexId=%v", *v.ConfigData.NetworkOS.Policy.FexId, *c.ConfigData.NetworkOS.Policy.FexId)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.FexId != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.FexId=%v", *v.ConfigData.NetworkOS.Policy.FexId)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.FexId != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.FexId=%v", *c.ConfigData.NetworkOS.Policy.FexId)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.InheritBandwidth != nil && c.ConfigData.NetworkOS.Policy.InheritBandwidth != nil {
		if *v.ConfigData.NetworkOS.Policy.InheritBandwidth != *c.ConfigData.NetworkOS.Policy.InheritBandwidth {
			log.Printf("v.ConfigData.NetworkOS.Policy.InheritBandwidth=%v, c.ConfigData.NetworkOS.Policy.InheritBandwidth=%v", *v.ConfigData.NetworkOS.Policy.InheritBandwidth, *c.ConfigData.NetworkOS.Policy.InheritBandwidth)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.InheritBandwidth != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.InheritBandwidth=%v", *v.ConfigData.NetworkOS.Policy.InheritBandwidth)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.InheritBandwidth != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.InheritBandwidth=%v", *c.ConfigData.NetworkOS.Policy.InheritBandwidth)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.LacpPortPriority != nil && c.ConfigData.NetworkOS.Policy.LacpPortPriority != nil {
		if *v.ConfigData.NetworkOS.Policy.LacpPortPriority != *c.ConfigData.NetworkOS.Policy.LacpPortPriority {
			log.Printf("v.ConfigData.NetworkOS.Policy.LacpPortPriority=%v, c.ConfigData.NetworkOS.Policy.LacpPortPriority=%v", *v.ConfigData.NetworkOS.Policy.LacpPortPriority, *c.ConfigData.NetworkOS.Policy.LacpPortPriority)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.LacpPortPriority != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.LacpPortPriority=%v", *v.ConfigData.NetworkOS.Policy.LacpPortPriority)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.LacpPortPriority != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.LacpPortPriority=%v", *c.ConfigData.NetworkOS.Policy.LacpPortPriority)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.LacpRate != "" {
		if v.ConfigData.NetworkOS.Policy.LacpRate != c.ConfigData.NetworkOS.Policy.LacpRate {
			log.Printf("v.ConfigData.NetworkOS.Policy.LacpRate=%v, c.ConfigData.NetworkOS.Policy.LacpRate=%v", v.ConfigData.NetworkOS.Policy.LacpRate, c.ConfigData.NetworkOS.Policy.LacpRate)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.LacpRate=%v, c.ConfigData.NetworkOS.Policy.LacpRate=%v", v.ConfigData.NetworkOS.Policy.LacpRate, c.ConfigData.NetworkOS.Policy.LacpRate)
	}

	if v.ConfigData.NetworkOS.Policy.LacpSuspend != nil && c.ConfigData.NetworkOS.Policy.LacpSuspend != nil {
		if *v.ConfigData.NetworkOS.Policy.LacpSuspend != *c.ConfigData.NetworkOS.Policy.LacpSuspend {
			log.Printf("v.ConfigData.NetworkOS.Policy.LacpSuspend=%v, c.ConfigData.NetworkOS.Policy.LacpSuspend=%v", *v.ConfigData.NetworkOS.Policy.LacpSuspend, *c.ConfigData.NetworkOS.Policy.LacpSuspend)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.LacpSuspend != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.LacpSuspend=%v", *v.ConfigData.NetworkOS.Policy.LacpSuspend)
		} else if c.ConfigData.NetworkOS.Policy.LacpSuspend != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.LacpSuspend=%v", *c.ConfigData.NetworkOS.Policy.LacpSuspend)
		}
	}

	if v.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil && c.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil {
		if *v.ConfigData.NetworkOS.Policy.LacpVpcConvergence != *c.ConfigData.NetworkOS.Policy.LacpVpcConvergence {
			log.Printf("v.ConfigData.NetworkOS.Policy.LacpVpcConvergence=%v, c.ConfigData.NetworkOS.Policy.LacpVpcConvergence=%v", *v.ConfigData.NetworkOS.Policy.LacpVpcConvergence, *c.ConfigData.NetworkOS.Policy.LacpVpcConvergence)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.LacpVpcConvergence=%v", *v.ConfigData.NetworkOS.Policy.LacpVpcConvergence)
		} else if c.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.LacpVpcConvergence=%v", *c.ConfigData.NetworkOS.Policy.LacpVpcConvergence)
		}
	}
	if v.ConfigData.NetworkOS.Policy.LinkType != "" {
		if v.ConfigData.NetworkOS.Policy.LinkType != c.ConfigData.NetworkOS.Policy.LinkType {
			log.Printf("v.ConfigData.NetworkOS.Policy.LinkType=%v, c.ConfigData.NetworkOS.Policy.LinkType=%v", v.ConfigData.NetworkOS.Policy.LinkType, c.ConfigData.NetworkOS.Policy.LinkType)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.LinkType=%v, c.ConfigData.NetworkOS.Policy.LinkType=%v", v.ConfigData.NetworkOS.Policy.LinkType, c.ConfigData.NetworkOS.Policy.LinkType)
	}

	if v.ConfigData.NetworkOS.Policy.MirrorConfig != nil && c.ConfigData.NetworkOS.Policy.MirrorConfig != nil {
		if *v.ConfigData.NetworkOS.Policy.MirrorConfig != *c.ConfigData.NetworkOS.Policy.MirrorConfig {
			log.Printf("v.ConfigData.NetworkOS.Policy.MirrorConfig=%v, c.ConfigData.NetworkOS.Policy.MirrorConfig=%v", *v.ConfigData.NetworkOS.Policy.MirrorConfig, *c.ConfigData.NetworkOS.Policy.MirrorConfig)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.MirrorConfig != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.MirrorConfig=%v", *v.ConfigData.NetworkOS.Policy.MirrorConfig)
		} else if c.ConfigData.NetworkOS.Policy.MirrorConfig != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.MirrorConfig=%v", *c.ConfigData.NetworkOS.Policy.MirrorConfig)
		}
	}
	if v.ConfigData.NetworkOS.Policy.Mtu != "" {
		if v.ConfigData.NetworkOS.Policy.Mtu != c.ConfigData.NetworkOS.Policy.Mtu {
			log.Printf("v.ConfigData.NetworkOS.Policy.Mtu=%v, c.ConfigData.NetworkOS.Policy.Mtu=%v", v.ConfigData.NetworkOS.Policy.Mtu, c.ConfigData.NetworkOS.Policy.Mtu)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.Mtu=%v, c.ConfigData.NetworkOS.Policy.Mtu=%v", v.ConfigData.NetworkOS.Policy.Mtu, c.ConfigData.NetworkOS.Policy.Mtu)
	}

	if v.ConfigData.NetworkOS.Policy.NativeVlan != nil && c.ConfigData.NetworkOS.Policy.NativeVlan != nil {
		if *v.ConfigData.NetworkOS.Policy.NativeVlan != *c.ConfigData.NetworkOS.Policy.NativeVlan {
			log.Printf("v.ConfigData.NetworkOS.Policy.NativeVlan=%v, c.ConfigData.NetworkOS.Policy.NativeVlan=%v", *v.ConfigData.NetworkOS.Policy.NativeVlan, *c.ConfigData.NetworkOS.Policy.NativeVlan)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.NativeVlan != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.NativeVlan=%v", *v.ConfigData.NetworkOS.Policy.NativeVlan)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.NativeVlan != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.NativeVlan=%v", *c.ConfigData.NetworkOS.Policy.NativeVlan)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.NbrInterfaceName != "" {
		if v.ConfigData.NetworkOS.Policy.NbrInterfaceName != c.ConfigData.NetworkOS.Policy.NbrInterfaceName {
			log.Printf("v.ConfigData.NetworkOS.Policy.NbrInterfaceName=%v, c.ConfigData.NetworkOS.Policy.NbrInterfaceName=%v", v.ConfigData.NetworkOS.Policy.NbrInterfaceName, c.ConfigData.NetworkOS.Policy.NbrInterfaceName)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.NbrInterfaceName=%v, c.ConfigData.NetworkOS.Policy.NbrInterfaceName=%v", v.ConfigData.NetworkOS.Policy.NbrInterfaceName, c.ConfigData.NetworkOS.Policy.NbrInterfaceName)
	}
	if v.ConfigData.NetworkOS.Policy.NbrSwitchId != "" {
		if v.ConfigData.NetworkOS.Policy.NbrSwitchId != c.ConfigData.NetworkOS.Policy.NbrSwitchId {
			log.Printf("v.ConfigData.NetworkOS.Policy.NbrSwitchId=%v, c.ConfigData.NetworkOS.Policy.NbrSwitchId=%v", v.ConfigData.NetworkOS.Policy.NbrSwitchId, c.ConfigData.NetworkOS.Policy.NbrSwitchId)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.NbrSwitchId=%v, c.ConfigData.NetworkOS.Policy.NbrSwitchId=%v", v.ConfigData.NetworkOS.Policy.NbrSwitchId, c.ConfigData.NetworkOS.Policy.NbrSwitchId)
	}

	if v.ConfigData.NetworkOS.Policy.NegotiateAuto != nil && c.ConfigData.NetworkOS.Policy.NegotiateAuto != nil {
		if *v.ConfigData.NetworkOS.Policy.NegotiateAuto != *c.ConfigData.NetworkOS.Policy.NegotiateAuto {
			log.Printf("v.ConfigData.NetworkOS.Policy.NegotiateAuto=%v, c.ConfigData.NetworkOS.Policy.NegotiateAuto=%v", *v.ConfigData.NetworkOS.Policy.NegotiateAuto, *c.ConfigData.NetworkOS.Policy.NegotiateAuto)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.NegotiateAuto != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.NegotiateAuto=%v", *v.ConfigData.NetworkOS.Policy.NegotiateAuto)
		} else if c.ConfigData.NetworkOS.Policy.NegotiateAuto != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.NegotiateAuto=%v", *c.ConfigData.NetworkOS.Policy.NegotiateAuto)
		}
	}

	if v.ConfigData.NetworkOS.Policy.Netflow != nil && c.ConfigData.NetworkOS.Policy.Netflow != nil {
		if *v.ConfigData.NetworkOS.Policy.Netflow != *c.ConfigData.NetworkOS.Policy.Netflow {
			log.Printf("v.ConfigData.NetworkOS.Policy.Netflow=%v, c.ConfigData.NetworkOS.Policy.Netflow=%v", *v.ConfigData.NetworkOS.Policy.Netflow, *c.ConfigData.NetworkOS.Policy.Netflow)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.Netflow != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.Netflow=%v", *v.ConfigData.NetworkOS.Policy.Netflow)
		} else if c.ConfigData.NetworkOS.Policy.Netflow != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.Netflow=%v", *c.ConfigData.NetworkOS.Policy.Netflow)
		}
	}
	if v.ConfigData.NetworkOS.Policy.NetflowMonitor != "" {
		if v.ConfigData.NetworkOS.Policy.NetflowMonitor != c.ConfigData.NetworkOS.Policy.NetflowMonitor {
			log.Printf("v.ConfigData.NetworkOS.Policy.NetflowMonitor=%v, c.ConfigData.NetworkOS.Policy.NetflowMonitor=%v", v.ConfigData.NetworkOS.Policy.NetflowMonitor, c.ConfigData.NetworkOS.Policy.NetflowMonitor)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.NetflowMonitor=%v, c.ConfigData.NetworkOS.Policy.NetflowMonitor=%v", v.ConfigData.NetworkOS.Policy.NetflowMonitor, c.ConfigData.NetworkOS.Policy.NetflowMonitor)
	}
	if v.ConfigData.NetworkOS.Policy.NetflowSampler != "" {
		if v.ConfigData.NetworkOS.Policy.NetflowSampler != c.ConfigData.NetworkOS.Policy.NetflowSampler {
			log.Printf("v.ConfigData.NetworkOS.Policy.NetflowSampler=%v, c.ConfigData.NetworkOS.Policy.NetflowSampler=%v", v.ConfigData.NetworkOS.Policy.NetflowSampler, c.ConfigData.NetworkOS.Policy.NetflowSampler)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.NetflowSampler=%v, c.ConfigData.NetworkOS.Policy.NetflowSampler=%v", v.ConfigData.NetworkOS.Policy.NetflowSampler, c.ConfigData.NetworkOS.Policy.NetflowSampler)
	}
	if v.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration != "" {
		if v.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration != c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration {
			log.Printf("v.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration=%v, c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration=%v", v.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration, c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration=%v, c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration=%v", v.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration, c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration)
	}
	if v.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription != "" {
		if v.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription != c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription {
			log.Printf("v.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription=%v, c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription=%v", v.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription, c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription=%v, c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription=%v", v.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription, c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription)
	}

	if v.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil && c.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil {
		if *v.ConfigData.NetworkOS.Policy.Peer1PortChannelId != *c.ConfigData.NetworkOS.Policy.Peer1PortChannelId {
			log.Printf("v.ConfigData.NetworkOS.Policy.Peer1PortChannelId=%v, c.ConfigData.NetworkOS.Policy.Peer1PortChannelId=%v", *v.ConfigData.NetworkOS.Policy.Peer1PortChannelId, *c.ConfigData.NetworkOS.Policy.Peer1PortChannelId)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.Peer1PortChannelId=%v", *v.ConfigData.NetworkOS.Policy.Peer1PortChannelId)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.Peer1PortChannelId=%v", *c.ConfigData.NetworkOS.Policy.Peer1PortChannelId)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration != "" {
		if v.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration != c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration {
			log.Printf("v.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration=%v, c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration=%v", v.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration, c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration=%v, c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration=%v", v.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration, c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration)
	}
	if v.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription != "" {
		if v.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription != c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription {
			log.Printf("v.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription=%v, c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription=%v", v.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription, c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription=%v, c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription=%v", v.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription, c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription)
	}

	if v.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil && c.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil {
		if *v.ConfigData.NetworkOS.Policy.Peer2PortChannelId != *c.ConfigData.NetworkOS.Policy.Peer2PortChannelId {
			log.Printf("v.ConfigData.NetworkOS.Policy.Peer2PortChannelId=%v, c.ConfigData.NetworkOS.Policy.Peer2PortChannelId=%v", *v.ConfigData.NetworkOS.Policy.Peer2PortChannelId, *c.ConfigData.NetworkOS.Policy.Peer2PortChannelId)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.Peer2PortChannelId=%v", *v.ConfigData.NetworkOS.Policy.Peer2PortChannelId)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.Peer2PortChannelId=%v", *c.ConfigData.NetworkOS.Policy.Peer2PortChannelId)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.PeerSwitchId != c.ConfigData.NetworkOS.Policy.PeerSwitchId {
		log.Printf("v.ConfigData.NetworkOS.Policy.PeerSwitchId=%v, c.ConfigData.NetworkOS.Policy.PeerSwitchId=%v", v.ConfigData.NetworkOS.Policy.PeerSwitchId, c.ConfigData.NetworkOS.Policy.PeerSwitchId)
		return RequiresUpdate
	}

	if v.ConfigData.NetworkOS.Policy.Pfc != nil && c.ConfigData.NetworkOS.Policy.Pfc != nil {
		if *v.ConfigData.NetworkOS.Policy.Pfc != *c.ConfigData.NetworkOS.Policy.Pfc {
			log.Printf("v.ConfigData.NetworkOS.Policy.Pfc=%v, c.ConfigData.NetworkOS.Policy.Pfc=%v", *v.ConfigData.NetworkOS.Policy.Pfc, *c.ConfigData.NetworkOS.Policy.Pfc)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.Pfc != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.Pfc=%v", *v.ConfigData.NetworkOS.Policy.Pfc)
		} else if c.ConfigData.NetworkOS.Policy.Pfc != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.Pfc=%v", *c.ConfigData.NetworkOS.Policy.Pfc)
		}
	}
	if v.ConfigData.NetworkOS.Policy.PortChannelConfiguration != "" {
		if v.ConfigData.NetworkOS.Policy.PortChannelConfiguration != c.ConfigData.NetworkOS.Policy.PortChannelConfiguration {
			log.Printf("v.ConfigData.NetworkOS.Policy.PortChannelConfiguration=%v, c.ConfigData.NetworkOS.Policy.PortChannelConfiguration=%v", v.ConfigData.NetworkOS.Policy.PortChannelConfiguration, c.ConfigData.NetworkOS.Policy.PortChannelConfiguration)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.PortChannelConfiguration=%v, c.ConfigData.NetworkOS.Policy.PortChannelConfiguration=%v", v.ConfigData.NetworkOS.Policy.PortChannelConfiguration, c.ConfigData.NetworkOS.Policy.PortChannelConfiguration)
	}
	if v.ConfigData.NetworkOS.Policy.PortChannelDescription != "" {
		if v.ConfigData.NetworkOS.Policy.PortChannelDescription != c.ConfigData.NetworkOS.Policy.PortChannelDescription {
			log.Printf("v.ConfigData.NetworkOS.Policy.PortChannelDescription=%v, c.ConfigData.NetworkOS.Policy.PortChannelDescription=%v", v.ConfigData.NetworkOS.Policy.PortChannelDescription, c.ConfigData.NetworkOS.Policy.PortChannelDescription)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.PortChannelDescription=%v, c.ConfigData.NetworkOS.Policy.PortChannelDescription=%v", v.ConfigData.NetworkOS.Policy.PortChannelDescription, c.ConfigData.NetworkOS.Policy.PortChannelDescription)
	}
	if v.ConfigData.NetworkOS.Policy.PortChannelId != "" {
		if v.ConfigData.NetworkOS.Policy.PortChannelId != c.ConfigData.NetworkOS.Policy.PortChannelId {
			log.Printf("v.ConfigData.NetworkOS.Policy.PortChannelId=%v, c.ConfigData.NetworkOS.Policy.PortChannelId=%v", v.ConfigData.NetworkOS.Policy.PortChannelId, c.ConfigData.NetworkOS.Policy.PortChannelId)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.PortChannelId=%v, c.ConfigData.NetworkOS.Policy.PortChannelId=%v", v.ConfigData.NetworkOS.Policy.PortChannelId, c.ConfigData.NetworkOS.Policy.PortChannelId)
	}
	if v.ConfigData.NetworkOS.Policy.PortChannelMode != "" {
		if v.ConfigData.NetworkOS.Policy.PortChannelMode != c.ConfigData.NetworkOS.Policy.PortChannelMode {
			log.Printf("v.ConfigData.NetworkOS.Policy.PortChannelMode=%v, c.ConfigData.NetworkOS.Policy.PortChannelMode=%v", v.ConfigData.NetworkOS.Policy.PortChannelMode, c.ConfigData.NetworkOS.Policy.PortChannelMode)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.PortChannelMode=%v, c.ConfigData.NetworkOS.Policy.PortChannelMode=%v", v.ConfigData.NetworkOS.Policy.PortChannelMode, c.ConfigData.NetworkOS.Policy.PortChannelMode)
	}

	if v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil && c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil {
		if *v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != *c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk {
			log.Printf("v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk=%v, c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk=%v", *v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk, *c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk=%v", *v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk)
		} else if c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk=%v", *c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk)
		}
	}

	if v.ConfigData.NetworkOS.Policy.PtpVlan != nil && c.ConfigData.NetworkOS.Policy.PtpVlan != nil {
		if *v.ConfigData.NetworkOS.Policy.PtpVlan != *c.ConfigData.NetworkOS.Policy.PtpVlan {
			log.Printf("v.ConfigData.NetworkOS.Policy.PtpVlan=%v, c.ConfigData.NetworkOS.Policy.PtpVlan=%v", *v.ConfigData.NetworkOS.Policy.PtpVlan, *c.ConfigData.NetworkOS.Policy.PtpVlan)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.PtpVlan != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.PtpVlan=%v", *v.ConfigData.NetworkOS.Policy.PtpVlan)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.PtpVlan != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.PtpVlan=%v", *c.ConfigData.NetworkOS.Policy.PtpVlan)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.PvlanAllowedVlans != "" {
		if v.ConfigData.NetworkOS.Policy.PvlanAllowedVlans != c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans {
			log.Printf("v.ConfigData.NetworkOS.Policy.PvlanAllowedVlans=%v, c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans=%v", v.ConfigData.NetworkOS.Policy.PvlanAllowedVlans, c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.PvlanAllowedVlans=%v, c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans=%v", v.ConfigData.NetworkOS.Policy.PvlanAllowedVlans, c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans)
	}
	if v.ConfigData.NetworkOS.Policy.PvlanMode != "" {
		if v.ConfigData.NetworkOS.Policy.PvlanMode != c.ConfigData.NetworkOS.Policy.PvlanMode {
			log.Printf("v.ConfigData.NetworkOS.Policy.PvlanMode=%v, c.ConfigData.NetworkOS.Policy.PvlanMode=%v", v.ConfigData.NetworkOS.Policy.PvlanMode, c.ConfigData.NetworkOS.Policy.PvlanMode)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.PvlanMode=%v, c.ConfigData.NetworkOS.Policy.PvlanMode=%v", v.ConfigData.NetworkOS.Policy.PvlanMode, c.ConfigData.NetworkOS.Policy.PvlanMode)
	}

	if v.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil && c.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil {
		if *v.ConfigData.NetworkOS.Policy.PvlanNativeVlan != *c.ConfigData.NetworkOS.Policy.PvlanNativeVlan {
			log.Printf("v.ConfigData.NetworkOS.Policy.PvlanNativeVlan=%v, c.ConfigData.NetworkOS.Policy.PvlanNativeVlan=%v", *v.ConfigData.NetworkOS.Policy.PvlanNativeVlan, *c.ConfigData.NetworkOS.Policy.PvlanNativeVlan)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.PvlanNativeVlan=%v", *v.ConfigData.NetworkOS.Policy.PvlanNativeVlan)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.PvlanNativeVlan=%v", *c.ConfigData.NetworkOS.Policy.PvlanNativeVlan)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Qos != nil && c.ConfigData.NetworkOS.Policy.Qos != nil {
		if *v.ConfigData.NetworkOS.Policy.Qos != *c.ConfigData.NetworkOS.Policy.Qos {
			log.Printf("v.ConfigData.NetworkOS.Policy.Qos=%v, c.ConfigData.NetworkOS.Policy.Qos=%v", *v.ConfigData.NetworkOS.Policy.Qos, *c.ConfigData.NetworkOS.Policy.Qos)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.Qos != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.Qos=%v", *v.ConfigData.NetworkOS.Policy.Qos)
		} else if c.ConfigData.NetworkOS.Policy.Qos != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.Qos=%v", *c.ConfigData.NetworkOS.Policy.Qos)
		}
	}
	if v.ConfigData.NetworkOS.Policy.QosPolicy != "" {
		if v.ConfigData.NetworkOS.Policy.QosPolicy != c.ConfigData.NetworkOS.Policy.QosPolicy {
			log.Printf("v.ConfigData.NetworkOS.Policy.QosPolicy=%v, c.ConfigData.NetworkOS.Policy.QosPolicy=%v", v.ConfigData.NetworkOS.Policy.QosPolicy, c.ConfigData.NetworkOS.Policy.QosPolicy)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.QosPolicy=%v, c.ConfigData.NetworkOS.Policy.QosPolicy=%v", v.ConfigData.NetworkOS.Policy.QosPolicy, c.ConfigData.NetworkOS.Policy.QosPolicy)
	}
	if v.ConfigData.NetworkOS.Policy.QueuingPolicy != "" {
		if v.ConfigData.NetworkOS.Policy.QueuingPolicy != c.ConfigData.NetworkOS.Policy.QueuingPolicy {
			log.Printf("v.ConfigData.NetworkOS.Policy.QueuingPolicy=%v, c.ConfigData.NetworkOS.Policy.QueuingPolicy=%v", v.ConfigData.NetworkOS.Policy.QueuingPolicy, c.ConfigData.NetworkOS.Policy.QueuingPolicy)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.QueuingPolicy=%v, c.ConfigData.NetworkOS.Policy.QueuingPolicy=%v", v.ConfigData.NetworkOS.Policy.QueuingPolicy, c.ConfigData.NetworkOS.Policy.QueuingPolicy)
	}
	if v.ConfigData.NetworkOS.Policy.Speed != "" {
		if v.ConfigData.NetworkOS.Policy.Speed != c.ConfigData.NetworkOS.Policy.Speed {
			log.Printf("v.ConfigData.NetworkOS.Policy.Speed=%v, c.ConfigData.NetworkOS.Policy.Speed=%v", v.ConfigData.NetworkOS.Policy.Speed, c.ConfigData.NetworkOS.Policy.Speed)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.Speed=%v, c.ConfigData.NetworkOS.Policy.Speed=%v", v.ConfigData.NetworkOS.Policy.Speed, c.ConfigData.NetworkOS.Policy.Speed)
	}

	if v.ConfigData.NetworkOS.Policy.StormControl != nil && c.ConfigData.NetworkOS.Policy.StormControl != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControl != *c.ConfigData.NetworkOS.Policy.StormControl {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControl=%v, c.ConfigData.NetworkOS.Policy.StormControl=%v", *v.ConfigData.NetworkOS.Policy.StormControl, *c.ConfigData.NetworkOS.Policy.StormControl)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.StormControl != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControl=%v", *v.ConfigData.NetworkOS.Policy.StormControl)
		} else if c.ConfigData.NetworkOS.Policy.StormControl != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.StormControl=%v", *c.ConfigData.NetworkOS.Policy.StormControl)
		}
	}
	if v.ConfigData.NetworkOS.Policy.StormControlAction != "" {
		if v.ConfigData.NetworkOS.Policy.StormControlAction != c.ConfigData.NetworkOS.Policy.StormControlAction {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlAction=%v, c.ConfigData.NetworkOS.Policy.StormControlAction=%v", v.ConfigData.NetworkOS.Policy.StormControlAction, c.ConfigData.NetworkOS.Policy.StormControlAction)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.StormControlAction=%v, c.ConfigData.NetworkOS.Policy.StormControlAction=%v", v.ConfigData.NetworkOS.Policy.StormControlAction, c.ConfigData.NetworkOS.Policy.StormControlAction)
	}

	if v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != nil && c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel=%v, c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel=%v", *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel, *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel=%v", *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel)
		} else if c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel=%v", *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel)
		}
	}

	if v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil && c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=%v, c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=%v", *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps, *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=%v", *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=%v", *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != nil && c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel=%v, c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel=%v", *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel, *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel=%v", *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel)
		} else if c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel=%v", *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel)
		}
	}

	if v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil && c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=%v, c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=%v", *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps, *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=%v", *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=%v", *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != nil && c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel=%v, c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel=%v", *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel, *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel=%v", *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel)
		} else if c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel=%v", *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel)
		}
	}

	if v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil && c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=%v, c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=%v", *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps, *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=%v", *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps)
			return RequiresUpdate
		} else if c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=%v", *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps)
			return RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.SwitchRole != "" {
		if v.ConfigData.NetworkOS.Policy.SwitchRole != c.ConfigData.NetworkOS.Policy.SwitchRole {
			log.Printf("v.ConfigData.NetworkOS.Policy.SwitchRole=%v, c.ConfigData.NetworkOS.Policy.SwitchRole=%v", v.ConfigData.NetworkOS.Policy.SwitchRole, c.ConfigData.NetworkOS.Policy.SwitchRole)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.ConfigData.NetworkOS.Policy.SwitchRole=%v, c.ConfigData.NetworkOS.Policy.SwitchRole=%v", v.ConfigData.NetworkOS.Policy.SwitchRole, c.ConfigData.NetworkOS.Policy.SwitchRole)
	}

	if v.ConfigData.NetworkOS.Policy.VlanMapping != nil && c.ConfigData.NetworkOS.Policy.VlanMapping != nil {
		if *v.ConfigData.NetworkOS.Policy.VlanMapping != *c.ConfigData.NetworkOS.Policy.VlanMapping {
			log.Printf("v.ConfigData.NetworkOS.Policy.VlanMapping=%v, c.ConfigData.NetworkOS.Policy.VlanMapping=%v", *v.ConfigData.NetworkOS.Policy.VlanMapping, *c.ConfigData.NetworkOS.Policy.VlanMapping)
			return RequiresUpdate
		}
	} else {
		if v.ConfigData.NetworkOS.Policy.VlanMapping != nil {
			log.Printf("v.ConfigData.NetworkOS.Policy.VlanMapping=%v", *v.ConfigData.NetworkOS.Policy.VlanMapping)
		} else if c.ConfigData.NetworkOS.Policy.VlanMapping != nil {
			log.Printf("c.ConfigData.NetworkOS.Policy.VlanMapping=%v", *c.ConfigData.NetworkOS.Policy.VlanMapping)
		}
	}

	if len(v.ConfigData.NetworkOS.Policy.AssociationList) != len(c.ConfigData.NetworkOS.Policy.AssociationList) {
		log.Printf("len(v.ConfigData.NetworkOS.Policy.AssociationList)=%d, len(c.ConfigData.NetworkOS.Policy.AssociationList)=%d", len(v.ConfigData.NetworkOS.Policy.AssociationList), len(c.ConfigData.NetworkOS.Policy.AssociationList))
		return RequiresUpdate
	}
	for i := range v.ConfigData.NetworkOS.Policy.AssociationList {
		retVal := v.ConfigData.NetworkOS.Policy.AssociationList[i].DeepEqual(c.ConfigData.NetworkOS.Policy.AssociationList[i])
		if retVal != ValuesDeeplyEqual {
			return retVal
		}
	}

	if len(v.ConfigData.NetworkOS.Policy.MappingList) != len(c.ConfigData.NetworkOS.Policy.MappingList) {
		log.Printf("len(v.ConfigData.NetworkOS.Policy.MappingList)=%d, len(c.ConfigData.NetworkOS.Policy.MappingList)=%d", len(v.ConfigData.NetworkOS.Policy.MappingList), len(c.ConfigData.NetworkOS.Policy.MappingList))
		return RequiresUpdate
	}
	for i := range v.ConfigData.NetworkOS.Policy.MappingList {
		retVal := v.ConfigData.NetworkOS.Policy.MappingList[i].DeepEqual(c.ConfigData.NetworkOS.Policy.MappingList[i])
		if retVal != ValuesDeeplyEqual {
			return retVal
		}
	}

	if len(v.ConfigData.NetworkOS.Policy.VlanMappingEntries) != len(c.ConfigData.NetworkOS.Policy.VlanMappingEntries) {
		log.Printf("len(v.ConfigData.NetworkOS.Policy.VlanMappingEntries)=%d, len(c.ConfigData.NetworkOS.Policy.VlanMappingEntries)=%d", len(v.ConfigData.NetworkOS.Policy.VlanMappingEntries), len(c.ConfigData.NetworkOS.Policy.VlanMappingEntries))
		return RequiresUpdate
	}
	for i := range v.ConfigData.NetworkOS.Policy.VlanMappingEntries {
		retVal := v.ConfigData.NetworkOS.Policy.VlanMappingEntries[i].DeepEqual(c.ConfigData.NetworkOS.Policy.VlanMappingEntries[i])
		if retVal != ValuesDeeplyEqual {
			return retVal
		}
	}
	if cf {
		return ControlFlagUpdate
	}
	return ValuesDeeplyEqual
}

func (v *NDFCAssociationListValue) CreatePlan(c NDFCAssociationListValue, cf *bool) int {
	action := ActionNone

	if v.PVlan != nil && c.PVlan != nil {
		if *v.PVlan != *c.PVlan {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update:: v.PVlan=%v, c.PVlan=%v", *v.PVlan, *c.PVlan)
		}
	} else if v.PVlan != nil {
		log.Printf("Update: v.PVlan=%v, c.PVlan=nil", *v.PVlan)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.PVlan != nil {
		v.PVlan = new(int64)
		log.Printf("Copy from state: v.PVlan=nil, c.PVlan=%v", *c.PVlan)
		*v.PVlan = *c.PVlan
	}
	if v.SVlan != nil && c.SVlan != nil {
		if *v.SVlan != *c.SVlan {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update:: v.SVlan=%v, c.SVlan=%v", *v.SVlan, *c.SVlan)
		}
	} else if v.SVlan != nil {
		log.Printf("Update: v.SVlan=%v, c.SVlan=nil", *v.SVlan)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.SVlan != nil {
		v.SVlan = new(int64)
		log.Printf("Copy from state: v.SVlan=nil, c.SVlan=%v", *c.SVlan)
		*v.SVlan = *c.SVlan
	}
	return action
}

func (v *NDFCMappingListValue) CreatePlan(c NDFCMappingListValue, cf *bool) int {
	action := ActionNone

	if v.PVlan != nil && c.PVlan != nil {
		if *v.PVlan != *c.PVlan {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update:: v.PVlan=%v, c.PVlan=%v", *v.PVlan, *c.PVlan)
		}
	} else if v.PVlan != nil {
		log.Printf("Update: v.PVlan=%v, c.PVlan=nil", *v.PVlan)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.PVlan != nil {
		v.PVlan = new(int64)
		log.Printf("Copy from state: v.PVlan=nil, c.PVlan=%v", *c.PVlan)
		*v.PVlan = *c.PVlan
	}
	if v.SVlan != nil && c.SVlan != nil {
		if *v.SVlan != *c.SVlan {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update:: v.SVlan=%v, c.SVlan=%v", *v.SVlan, *c.SVlan)
		}
	} else if v.SVlan != nil {
		log.Printf("Update: v.SVlan=%v, c.SVlan=nil", *v.SVlan)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.SVlan != nil {
		v.SVlan = new(int64)
		log.Printf("Copy from state: v.SVlan=nil, c.SVlan=%v", *c.SVlan)
		*v.SVlan = *c.SVlan
	}
	return action
}

func (v *NDFCVlanMappingEntriesValue) CreatePlan(c NDFCVlanMappingEntriesValue, cf *bool) int {
	action := ActionNone

	if len(v.CustomerVlanId) != len(c.CustomerVlanId) {
		log.Printf("Update: len(v.CustomerVlanId)=%d, len(c.CustomerVlanId)=%d", len(v.CustomerVlanId), len(c.CustomerVlanId))
		return RequiresUpdate
	}
	for i := range v.CustomerVlanId {
		if v.CustomerVlanId[i] != c.CustomerVlanId[i] {
			log.Printf("Update: v.CustomerVlanId[%d]=%s, c.CustomerVlanId[%d]=%s", i, v.CustomerVlanId[i], i, c.CustomerVlanId[i])
			return RequiresUpdate
		}
	}

	if v.CustomerInnerVlanId != nil && c.CustomerInnerVlanId != nil {
		if *v.CustomerInnerVlanId != *c.CustomerInnerVlanId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update:: v.CustomerInnerVlanId=%v, c.CustomerInnerVlanId=%v", *v.CustomerInnerVlanId, *c.CustomerInnerVlanId)
		}
	} else if v.CustomerInnerVlanId != nil {
		log.Printf("Update: v.CustomerInnerVlanId=%v, c.CustomerInnerVlanId=nil", *v.CustomerInnerVlanId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CustomerInnerVlanId != nil {
		v.CustomerInnerVlanId = new(int64)
		log.Printf("Copy from state: v.CustomerInnerVlanId=nil, c.CustomerInnerVlanId=%v", *c.CustomerInnerVlanId)
		*v.CustomerInnerVlanId = *c.CustomerInnerVlanId
	}
	if v.Dot1qTunnel != c.Dot1qTunnel {
		log.Printf("Dot1qTunnel-Update: v.Dot1qTunnel=%v, c.Dot1qTunnel=%v", v.Dot1qTunnel, c.Dot1qTunnel)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ProviderVlanId != nil && c.ProviderVlanId != nil {
		if *v.ProviderVlanId != *c.ProviderVlanId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update:: v.ProviderVlanId=%v, c.ProviderVlanId=%v", *v.ProviderVlanId, *c.ProviderVlanId)
		}
	} else if v.ProviderVlanId != nil {
		log.Printf("Update: v.ProviderVlanId=%v, c.ProviderVlanId=nil", *v.ProviderVlanId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ProviderVlanId != nil {
		v.ProviderVlanId = new(int64)
		log.Printf("Copy from state: v.ProviderVlanId=nil, c.ProviderVlanId=%v", *c.ProviderVlanId)
		*v.ProviderVlanId = *c.ProviderVlanId
	}
	return action
}

func (v *NDFCInterfacesValue) CreatePlan(c NDFCInterfacesValue, cf *bool) int {
	action := ActionNone

	if v.SwitchId != c.SwitchId {
		log.Printf("SwitchId-Update: v.SwitchId=%v, c.SwitchId=%v", v.SwitchId, c.SwitchId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresReplace
		}
	}

	if v.ConfigData.Mode != c.ConfigData.Mode {
		log.Printf("Update: v.ConfigData.Mode=%v, c.ConfigData.Mode=%v", v.ConfigData.Mode, c.ConfigData.Mode)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresReplace
		}
	}

	if v.ConfigData.NetworkOS.NetworkOsType != c.ConfigData.NetworkOS.NetworkOsType {
		log.Printf("Update: v.ConfigData.NetworkOS.NetworkOsType=%v, c.ConfigData.NetworkOS.NetworkOsType=%v", v.ConfigData.NetworkOS.NetworkOsType, c.ConfigData.NetworkOS.NetworkOsType)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresReplace
		}
	}

	if v.ConfigData.NetworkOS.Policy.PolicyType != c.ConfigData.NetworkOS.Policy.PolicyType {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PolicyType=%v, c.ConfigData.NetworkOS.Policy.PolicyType=%v", v.ConfigData.NetworkOS.Policy.PolicyType, c.ConfigData.NetworkOS.Policy.PolicyType)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.TemplateName != c.ConfigData.NetworkOS.Policy.TemplateName {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.TemplateName=%v, c.ConfigData.NetworkOS.Policy.TemplateName=%v", v.ConfigData.NetworkOS.Policy.TemplateName, c.ConfigData.NetworkOS.Policy.TemplateName)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if len(v.ConfigData.NetworkOS.Policy.TemplateConfig) != len(c.ConfigData.NetworkOS.Policy.TemplateConfig) {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.TemplateConfig len=%d, c.ConfigData.NetworkOS.Policy.TemplateConfig len=%d", len(v.ConfigData.NetworkOS.Policy.TemplateConfig), len(c.ConfigData.NetworkOS.Policy.TemplateConfig))
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else {
		for kk, vv := range v.ConfigData.NetworkOS.Policy.TemplateConfig {
			cc, ok := c.ConfigData.NetworkOS.Policy.TemplateConfig[kk]
			if !ok || vv != cc {
				log.Printf("Update: v.ConfigData.NetworkOS.Policy.TemplateConfig[%s]=%s, c=%s (ok=%v)", kk, vv, cc, ok)
				if action == ActionNone || action == RequiresUpdate {
					action = RequiresUpdate
				}
				break
			}
		}
	}
	if len(v.ConfigData.NetworkOS.Policy.TemplateConfig) == 0 && len(c.ConfigData.NetworkOS.Policy.TemplateConfig) > 0 {
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.TemplateConfig empty, c has %d entries", len(c.ConfigData.NetworkOS.Policy.TemplateConfig))
		v.ConfigData.NetworkOS.Policy.TemplateConfig = c.ConfigData.NetworkOS.Policy.TemplateConfig
	}

	if v.ConfigData.NetworkOS.Policy.AccessVlan != nil && c.ConfigData.NetworkOS.Policy.AccessVlan != nil {
		if *v.ConfigData.NetworkOS.Policy.AccessVlan != *c.ConfigData.NetworkOS.Policy.AccessVlan {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.AccessVlan=%v, c.ConfigData.NetworkOS.Policy.AccessVlan=%v", *v.ConfigData.NetworkOS.Policy.AccessVlan, *c.ConfigData.NetworkOS.Policy.AccessVlan)
		}
	} else if v.ConfigData.NetworkOS.Policy.AccessVlan != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.AccessVlan=%v, c.ConfigData.NetworkOS.Policy.AccessVlan=nil", *v.ConfigData.NetworkOS.Policy.AccessVlan)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.AccessVlan != nil {
		v.ConfigData.NetworkOS.Policy.AccessVlan = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.AccessVlan=nil, c.ConfigData.NetworkOS.Policy.AccessVlan=%v", *c.ConfigData.NetworkOS.Policy.AccessVlan)
		*v.ConfigData.NetworkOS.Policy.AccessVlan = *c.ConfigData.NetworkOS.Policy.AccessVlan
	}

	if v.ConfigData.NetworkOS.Policy.AdminState != nil && c.ConfigData.NetworkOS.Policy.AdminState != nil {
		if *v.ConfigData.NetworkOS.Policy.AdminState != *c.ConfigData.NetworkOS.Policy.AdminState {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.AdminState=%v, c.ConfigData.NetworkOS.Policy.AdminState=%v", *v.ConfigData.NetworkOS.Policy.AdminState, *c.ConfigData.NetworkOS.Policy.AdminState)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.AdminState != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.AdminState=%v, c.nil", *v.ConfigData.NetworkOS.Policy.AdminState)
	} else if c.ConfigData.NetworkOS.Policy.AdminState != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.AdminState=%v", *c.ConfigData.NetworkOS.Policy.AdminState)
		v.ConfigData.NetworkOS.Policy.AdminState = new(bool)
		*v.ConfigData.NetworkOS.Policy.AdminState = *c.ConfigData.NetworkOS.Policy.AdminState
	}

	if v.ConfigData.NetworkOS.Policy.AllowedVlans != c.ConfigData.NetworkOS.Policy.AllowedVlans {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.AllowedVlans=%v, c.ConfigData.NetworkOS.Policy.AllowedVlans=%v", v.ConfigData.NetworkOS.Policy.AllowedVlans, c.ConfigData.NetworkOS.Policy.AllowedVlans)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Bandwidth != nil && c.ConfigData.NetworkOS.Policy.Bandwidth != nil {
		if *v.ConfigData.NetworkOS.Policy.Bandwidth != *c.ConfigData.NetworkOS.Policy.Bandwidth {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.Bandwidth=%v, c.ConfigData.NetworkOS.Policy.Bandwidth=%v", *v.ConfigData.NetworkOS.Policy.Bandwidth, *c.ConfigData.NetworkOS.Policy.Bandwidth)
		}
	} else if v.ConfigData.NetworkOS.Policy.Bandwidth != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Bandwidth=%v, c.ConfigData.NetworkOS.Policy.Bandwidth=nil", *v.ConfigData.NetworkOS.Policy.Bandwidth)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.Bandwidth != nil {
		v.ConfigData.NetworkOS.Policy.Bandwidth = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.Bandwidth=nil, c.ConfigData.NetworkOS.Policy.Bandwidth=%v", *c.ConfigData.NetworkOS.Policy.Bandwidth)
		*v.ConfigData.NetworkOS.Policy.Bandwidth = *c.ConfigData.NetworkOS.Policy.Bandwidth
	}

	if v.ConfigData.NetworkOS.Policy.BpduFilter != c.ConfigData.NetworkOS.Policy.BpduFilter {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.BpduFilter=%v, c.ConfigData.NetworkOS.Policy.BpduFilter=%v", v.ConfigData.NetworkOS.Policy.BpduFilter, c.ConfigData.NetworkOS.Policy.BpduFilter)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.BpduGuard != c.ConfigData.NetworkOS.Policy.BpduGuard {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.BpduGuard=%v, c.ConfigData.NetworkOS.Policy.BpduGuard=%v", v.ConfigData.NetworkOS.Policy.BpduGuard, c.ConfigData.NetworkOS.Policy.BpduGuard)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Cdp != nil && c.ConfigData.NetworkOS.Policy.Cdp != nil {
		if *v.ConfigData.NetworkOS.Policy.Cdp != *c.ConfigData.NetworkOS.Policy.Cdp {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.Cdp=%v, c.ConfigData.NetworkOS.Policy.Cdp=%v", *v.ConfigData.NetworkOS.Policy.Cdp, *c.ConfigData.NetworkOS.Policy.Cdp)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.Cdp != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Cdp=%v, c.nil", *v.ConfigData.NetworkOS.Policy.Cdp)
	} else if c.ConfigData.NetworkOS.Policy.Cdp != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.Cdp=%v", *c.ConfigData.NetworkOS.Policy.Cdp)
		v.ConfigData.NetworkOS.Policy.Cdp = new(bool)
		*v.ConfigData.NetworkOS.Policy.Cdp = *c.ConfigData.NetworkOS.Policy.Cdp
	}

	if v.ConfigData.NetworkOS.Policy.CopyDescription != nil && c.ConfigData.NetworkOS.Policy.CopyDescription != nil {
		if *v.ConfigData.NetworkOS.Policy.CopyDescription != *c.ConfigData.NetworkOS.Policy.CopyDescription {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.CopyDescription=%v, c.ConfigData.NetworkOS.Policy.CopyDescription=%v", *v.ConfigData.NetworkOS.Policy.CopyDescription, *c.ConfigData.NetworkOS.Policy.CopyDescription)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.CopyDescription != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.CopyDescription=%v, c.nil", *v.ConfigData.NetworkOS.Policy.CopyDescription)
	} else if c.ConfigData.NetworkOS.Policy.CopyDescription != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.CopyDescription=%v", *c.ConfigData.NetworkOS.Policy.CopyDescription)
		v.ConfigData.NetworkOS.Policy.CopyDescription = new(bool)
		*v.ConfigData.NetworkOS.Policy.CopyDescription = *c.ConfigData.NetworkOS.Policy.CopyDescription
	}

	if v.ConfigData.NetworkOS.Policy.Description != c.ConfigData.NetworkOS.Policy.Description {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Description=%v, c.ConfigData.NetworkOS.Policy.Description=%v", v.ConfigData.NetworkOS.Policy.Description, c.ConfigData.NetworkOS.Policy.Description)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.DuplexMode != c.ConfigData.NetworkOS.Policy.DuplexMode {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.DuplexMode=%v, c.ConfigData.NetworkOS.Policy.DuplexMode=%v", v.ConfigData.NetworkOS.Policy.DuplexMode, c.ConfigData.NetworkOS.Policy.DuplexMode)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.ExtraConfig != c.ConfigData.NetworkOS.Policy.ExtraConfig {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.ExtraConfig=%v, c.ConfigData.NetworkOS.Policy.ExtraConfig=%v", v.ConfigData.NetworkOS.Policy.ExtraConfig, c.ConfigData.NetworkOS.Policy.ExtraConfig)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.FexId != nil && c.ConfigData.NetworkOS.Policy.FexId != nil {
		if *v.ConfigData.NetworkOS.Policy.FexId != *c.ConfigData.NetworkOS.Policy.FexId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.FexId=%v, c.ConfigData.NetworkOS.Policy.FexId=%v", *v.ConfigData.NetworkOS.Policy.FexId, *c.ConfigData.NetworkOS.Policy.FexId)
		}
	} else if v.ConfigData.NetworkOS.Policy.FexId != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.FexId=%v, c.ConfigData.NetworkOS.Policy.FexId=nil", *v.ConfigData.NetworkOS.Policy.FexId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.FexId != nil {
		v.ConfigData.NetworkOS.Policy.FexId = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.FexId=nil, c.ConfigData.NetworkOS.Policy.FexId=%v", *c.ConfigData.NetworkOS.Policy.FexId)
		*v.ConfigData.NetworkOS.Policy.FexId = *c.ConfigData.NetworkOS.Policy.FexId
	}

	if v.ConfigData.NetworkOS.Policy.InheritBandwidth != nil && c.ConfigData.NetworkOS.Policy.InheritBandwidth != nil {
		if *v.ConfigData.NetworkOS.Policy.InheritBandwidth != *c.ConfigData.NetworkOS.Policy.InheritBandwidth {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.InheritBandwidth=%v, c.ConfigData.NetworkOS.Policy.InheritBandwidth=%v", *v.ConfigData.NetworkOS.Policy.InheritBandwidth, *c.ConfigData.NetworkOS.Policy.InheritBandwidth)
		}
	} else if v.ConfigData.NetworkOS.Policy.InheritBandwidth != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.InheritBandwidth=%v, c.ConfigData.NetworkOS.Policy.InheritBandwidth=nil", *v.ConfigData.NetworkOS.Policy.InheritBandwidth)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.InheritBandwidth != nil {
		v.ConfigData.NetworkOS.Policy.InheritBandwidth = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.InheritBandwidth=nil, c.ConfigData.NetworkOS.Policy.InheritBandwidth=%v", *c.ConfigData.NetworkOS.Policy.InheritBandwidth)
		*v.ConfigData.NetworkOS.Policy.InheritBandwidth = *c.ConfigData.NetworkOS.Policy.InheritBandwidth
	}

	if v.ConfigData.NetworkOS.Policy.LacpPortPriority != nil && c.ConfigData.NetworkOS.Policy.LacpPortPriority != nil {
		if *v.ConfigData.NetworkOS.Policy.LacpPortPriority != *c.ConfigData.NetworkOS.Policy.LacpPortPriority {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.LacpPortPriority=%v, c.ConfigData.NetworkOS.Policy.LacpPortPriority=%v", *v.ConfigData.NetworkOS.Policy.LacpPortPriority, *c.ConfigData.NetworkOS.Policy.LacpPortPriority)
		}
	} else if v.ConfigData.NetworkOS.Policy.LacpPortPriority != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.LacpPortPriority=%v, c.ConfigData.NetworkOS.Policy.LacpPortPriority=nil", *v.ConfigData.NetworkOS.Policy.LacpPortPriority)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.LacpPortPriority != nil {
		v.ConfigData.NetworkOS.Policy.LacpPortPriority = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.LacpPortPriority=nil, c.ConfigData.NetworkOS.Policy.LacpPortPriority=%v", *c.ConfigData.NetworkOS.Policy.LacpPortPriority)
		*v.ConfigData.NetworkOS.Policy.LacpPortPriority = *c.ConfigData.NetworkOS.Policy.LacpPortPriority
	}

	if v.ConfigData.NetworkOS.Policy.LacpRate != c.ConfigData.NetworkOS.Policy.LacpRate {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.LacpRate=%v, c.ConfigData.NetworkOS.Policy.LacpRate=%v", v.ConfigData.NetworkOS.Policy.LacpRate, c.ConfigData.NetworkOS.Policy.LacpRate)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.LacpSuspend != nil && c.ConfigData.NetworkOS.Policy.LacpSuspend != nil {
		if *v.ConfigData.NetworkOS.Policy.LacpSuspend != *c.ConfigData.NetworkOS.Policy.LacpSuspend {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.LacpSuspend=%v, c.ConfigData.NetworkOS.Policy.LacpSuspend=%v", *v.ConfigData.NetworkOS.Policy.LacpSuspend, *c.ConfigData.NetworkOS.Policy.LacpSuspend)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.LacpSuspend != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.LacpSuspend=%v, c.nil", *v.ConfigData.NetworkOS.Policy.LacpSuspend)
	} else if c.ConfigData.NetworkOS.Policy.LacpSuspend != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.LacpSuspend=%v", *c.ConfigData.NetworkOS.Policy.LacpSuspend)
		v.ConfigData.NetworkOS.Policy.LacpSuspend = new(bool)
		*v.ConfigData.NetworkOS.Policy.LacpSuspend = *c.ConfigData.NetworkOS.Policy.LacpSuspend
	}

	if v.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil && c.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil {
		if *v.ConfigData.NetworkOS.Policy.LacpVpcConvergence != *c.ConfigData.NetworkOS.Policy.LacpVpcConvergence {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.LacpVpcConvergence=%v, c.ConfigData.NetworkOS.Policy.LacpVpcConvergence=%v", *v.ConfigData.NetworkOS.Policy.LacpVpcConvergence, *c.ConfigData.NetworkOS.Policy.LacpVpcConvergence)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.LacpVpcConvergence=%v, c.nil", *v.ConfigData.NetworkOS.Policy.LacpVpcConvergence)
	} else if c.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.LacpVpcConvergence=%v", *c.ConfigData.NetworkOS.Policy.LacpVpcConvergence)
		v.ConfigData.NetworkOS.Policy.LacpVpcConvergence = new(bool)
		*v.ConfigData.NetworkOS.Policy.LacpVpcConvergence = *c.ConfigData.NetworkOS.Policy.LacpVpcConvergence
	}

	if v.ConfigData.NetworkOS.Policy.LinkType != c.ConfigData.NetworkOS.Policy.LinkType {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.LinkType=%v, c.ConfigData.NetworkOS.Policy.LinkType=%v", v.ConfigData.NetworkOS.Policy.LinkType, c.ConfigData.NetworkOS.Policy.LinkType)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.MirrorConfig != nil && c.ConfigData.NetworkOS.Policy.MirrorConfig != nil {
		if *v.ConfigData.NetworkOS.Policy.MirrorConfig != *c.ConfigData.NetworkOS.Policy.MirrorConfig {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.MirrorConfig=%v, c.ConfigData.NetworkOS.Policy.MirrorConfig=%v", *v.ConfigData.NetworkOS.Policy.MirrorConfig, *c.ConfigData.NetworkOS.Policy.MirrorConfig)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.MirrorConfig != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.MirrorConfig=%v, c.nil", *v.ConfigData.NetworkOS.Policy.MirrorConfig)
	} else if c.ConfigData.NetworkOS.Policy.MirrorConfig != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.MirrorConfig=%v", *c.ConfigData.NetworkOS.Policy.MirrorConfig)
		v.ConfigData.NetworkOS.Policy.MirrorConfig = new(bool)
		*v.ConfigData.NetworkOS.Policy.MirrorConfig = *c.ConfigData.NetworkOS.Policy.MirrorConfig
	}

	if v.ConfigData.NetworkOS.Policy.Mtu != c.ConfigData.NetworkOS.Policy.Mtu {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Mtu=%v, c.ConfigData.NetworkOS.Policy.Mtu=%v", v.ConfigData.NetworkOS.Policy.Mtu, c.ConfigData.NetworkOS.Policy.Mtu)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.NativeVlan != nil && c.ConfigData.NetworkOS.Policy.NativeVlan != nil {
		if *v.ConfigData.NetworkOS.Policy.NativeVlan != *c.ConfigData.NetworkOS.Policy.NativeVlan {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.NativeVlan=%v, c.ConfigData.NetworkOS.Policy.NativeVlan=%v", *v.ConfigData.NetworkOS.Policy.NativeVlan, *c.ConfigData.NetworkOS.Policy.NativeVlan)
		}
	} else if v.ConfigData.NetworkOS.Policy.NativeVlan != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.NativeVlan=%v, c.ConfigData.NetworkOS.Policy.NativeVlan=nil", *v.ConfigData.NetworkOS.Policy.NativeVlan)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.NativeVlan != nil {
		v.ConfigData.NetworkOS.Policy.NativeVlan = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.NativeVlan=nil, c.ConfigData.NetworkOS.Policy.NativeVlan=%v", *c.ConfigData.NetworkOS.Policy.NativeVlan)
		*v.ConfigData.NetworkOS.Policy.NativeVlan = *c.ConfigData.NetworkOS.Policy.NativeVlan
	}

	if v.ConfigData.NetworkOS.Policy.NbrInterfaceName != c.ConfigData.NetworkOS.Policy.NbrInterfaceName {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.NbrInterfaceName=%v, c.ConfigData.NetworkOS.Policy.NbrInterfaceName=%v", v.ConfigData.NetworkOS.Policy.NbrInterfaceName, c.ConfigData.NetworkOS.Policy.NbrInterfaceName)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.NbrSwitchId != c.ConfigData.NetworkOS.Policy.NbrSwitchId {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.NbrSwitchId=%v, c.ConfigData.NetworkOS.Policy.NbrSwitchId=%v", v.ConfigData.NetworkOS.Policy.NbrSwitchId, c.ConfigData.NetworkOS.Policy.NbrSwitchId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.NegotiateAuto != nil && c.ConfigData.NetworkOS.Policy.NegotiateAuto != nil {
		if *v.ConfigData.NetworkOS.Policy.NegotiateAuto != *c.ConfigData.NetworkOS.Policy.NegotiateAuto {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.NegotiateAuto=%v, c.ConfigData.NetworkOS.Policy.NegotiateAuto=%v", *v.ConfigData.NetworkOS.Policy.NegotiateAuto, *c.ConfigData.NetworkOS.Policy.NegotiateAuto)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.NegotiateAuto != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.NegotiateAuto=%v, c.nil", *v.ConfigData.NetworkOS.Policy.NegotiateAuto)
	} else if c.ConfigData.NetworkOS.Policy.NegotiateAuto != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.NegotiateAuto=%v", *c.ConfigData.NetworkOS.Policy.NegotiateAuto)
		v.ConfigData.NetworkOS.Policy.NegotiateAuto = new(bool)
		*v.ConfigData.NetworkOS.Policy.NegotiateAuto = *c.ConfigData.NetworkOS.Policy.NegotiateAuto
	}

	if v.ConfigData.NetworkOS.Policy.Netflow != nil && c.ConfigData.NetworkOS.Policy.Netflow != nil {
		if *v.ConfigData.NetworkOS.Policy.Netflow != *c.ConfigData.NetworkOS.Policy.Netflow {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.Netflow=%v, c.ConfigData.NetworkOS.Policy.Netflow=%v", *v.ConfigData.NetworkOS.Policy.Netflow, *c.ConfigData.NetworkOS.Policy.Netflow)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.Netflow != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Netflow=%v, c.nil", *v.ConfigData.NetworkOS.Policy.Netflow)
	} else if c.ConfigData.NetworkOS.Policy.Netflow != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.Netflow=%v", *c.ConfigData.NetworkOS.Policy.Netflow)
		v.ConfigData.NetworkOS.Policy.Netflow = new(bool)
		*v.ConfigData.NetworkOS.Policy.Netflow = *c.ConfigData.NetworkOS.Policy.Netflow
	}

	if v.ConfigData.NetworkOS.Policy.NetflowMonitor != c.ConfigData.NetworkOS.Policy.NetflowMonitor {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.NetflowMonitor=%v, c.ConfigData.NetworkOS.Policy.NetflowMonitor=%v", v.ConfigData.NetworkOS.Policy.NetflowMonitor, c.ConfigData.NetworkOS.Policy.NetflowMonitor)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.NetflowSampler != c.ConfigData.NetworkOS.Policy.NetflowSampler {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.NetflowSampler=%v, c.ConfigData.NetworkOS.Policy.NetflowSampler=%v", v.ConfigData.NetworkOS.Policy.NetflowSampler, c.ConfigData.NetworkOS.Policy.NetflowSampler)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration != c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration=%v, c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration=%v", v.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration, c.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription != c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription=%v, c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription=%v", v.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription, c.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil && c.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil {
		if *v.ConfigData.NetworkOS.Policy.Peer1PortChannelId != *c.ConfigData.NetworkOS.Policy.Peer1PortChannelId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.Peer1PortChannelId=%v, c.ConfigData.NetworkOS.Policy.Peer1PortChannelId=%v", *v.ConfigData.NetworkOS.Policy.Peer1PortChannelId, *c.ConfigData.NetworkOS.Policy.Peer1PortChannelId)
		}
	} else if v.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Peer1PortChannelId=%v, c.ConfigData.NetworkOS.Policy.Peer1PortChannelId=nil", *v.ConfigData.NetworkOS.Policy.Peer1PortChannelId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil {
		v.ConfigData.NetworkOS.Policy.Peer1PortChannelId = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.Peer1PortChannelId=nil, c.ConfigData.NetworkOS.Policy.Peer1PortChannelId=%v", *c.ConfigData.NetworkOS.Policy.Peer1PortChannelId)
		*v.ConfigData.NetworkOS.Policy.Peer1PortChannelId = *c.ConfigData.NetworkOS.Policy.Peer1PortChannelId
	}

	if v.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration != c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration=%v, c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration=%v", v.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration, c.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription != c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription=%v, c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription=%v", v.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription, c.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil && c.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil {
		if *v.ConfigData.NetworkOS.Policy.Peer2PortChannelId != *c.ConfigData.NetworkOS.Policy.Peer2PortChannelId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.Peer2PortChannelId=%v, c.ConfigData.NetworkOS.Policy.Peer2PortChannelId=%v", *v.ConfigData.NetworkOS.Policy.Peer2PortChannelId, *c.ConfigData.NetworkOS.Policy.Peer2PortChannelId)
		}
	} else if v.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Peer2PortChannelId=%v, c.ConfigData.NetworkOS.Policy.Peer2PortChannelId=nil", *v.ConfigData.NetworkOS.Policy.Peer2PortChannelId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil {
		v.ConfigData.NetworkOS.Policy.Peer2PortChannelId = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.Peer2PortChannelId=nil, c.ConfigData.NetworkOS.Policy.Peer2PortChannelId=%v", *c.ConfigData.NetworkOS.Policy.Peer2PortChannelId)
		*v.ConfigData.NetworkOS.Policy.Peer2PortChannelId = *c.ConfigData.NetworkOS.Policy.Peer2PortChannelId
	}

	if v.ConfigData.NetworkOS.Policy.PeerSwitchId != c.ConfigData.NetworkOS.Policy.PeerSwitchId {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PeerSwitchId=%v, c.ConfigData.NetworkOS.Policy.PeerSwitchId=%v", v.ConfigData.NetworkOS.Policy.PeerSwitchId, c.ConfigData.NetworkOS.Policy.PeerSwitchId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Pfc != nil && c.ConfigData.NetworkOS.Policy.Pfc != nil {
		if *v.ConfigData.NetworkOS.Policy.Pfc != *c.ConfigData.NetworkOS.Policy.Pfc {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.Pfc=%v, c.ConfigData.NetworkOS.Policy.Pfc=%v", *v.ConfigData.NetworkOS.Policy.Pfc, *c.ConfigData.NetworkOS.Policy.Pfc)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.Pfc != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Pfc=%v, c.nil", *v.ConfigData.NetworkOS.Policy.Pfc)
	} else if c.ConfigData.NetworkOS.Policy.Pfc != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.Pfc=%v", *c.ConfigData.NetworkOS.Policy.Pfc)
		v.ConfigData.NetworkOS.Policy.Pfc = new(bool)
		*v.ConfigData.NetworkOS.Policy.Pfc = *c.ConfigData.NetworkOS.Policy.Pfc
	}

	if v.ConfigData.NetworkOS.Policy.PortChannelConfiguration != c.ConfigData.NetworkOS.Policy.PortChannelConfiguration {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PortChannelConfiguration=%v, c.ConfigData.NetworkOS.Policy.PortChannelConfiguration=%v", v.ConfigData.NetworkOS.Policy.PortChannelConfiguration, c.ConfigData.NetworkOS.Policy.PortChannelConfiguration)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.PortChannelDescription != c.ConfigData.NetworkOS.Policy.PortChannelDescription {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PortChannelDescription=%v, c.ConfigData.NetworkOS.Policy.PortChannelDescription=%v", v.ConfigData.NetworkOS.Policy.PortChannelDescription, c.ConfigData.NetworkOS.Policy.PortChannelDescription)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.PortChannelId != c.ConfigData.NetworkOS.Policy.PortChannelId {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PortChannelId=%v, c.ConfigData.NetworkOS.Policy.PortChannelId=%v", v.ConfigData.NetworkOS.Policy.PortChannelId, c.ConfigData.NetworkOS.Policy.PortChannelId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.PortChannelMode != c.ConfigData.NetworkOS.Policy.PortChannelMode {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PortChannelMode=%v, c.ConfigData.NetworkOS.Policy.PortChannelMode=%v", v.ConfigData.NetworkOS.Policy.PortChannelMode, c.ConfigData.NetworkOS.Policy.PortChannelMode)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil && c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil {
		if *v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != *c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk=%v, c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk=%v", *v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk, *c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk=%v, c.nil", *v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk)
	} else if c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk=%v", *c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk)
		v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk = new(bool)
		*v.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk = *c.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk
	}

	if v.ConfigData.NetworkOS.Policy.PtpVlan != nil && c.ConfigData.NetworkOS.Policy.PtpVlan != nil {
		if *v.ConfigData.NetworkOS.Policy.PtpVlan != *c.ConfigData.NetworkOS.Policy.PtpVlan {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.PtpVlan=%v, c.ConfigData.NetworkOS.Policy.PtpVlan=%v", *v.ConfigData.NetworkOS.Policy.PtpVlan, *c.ConfigData.NetworkOS.Policy.PtpVlan)
		}
	} else if v.ConfigData.NetworkOS.Policy.PtpVlan != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PtpVlan=%v, c.ConfigData.NetworkOS.Policy.PtpVlan=nil", *v.ConfigData.NetworkOS.Policy.PtpVlan)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.PtpVlan != nil {
		v.ConfigData.NetworkOS.Policy.PtpVlan = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.PtpVlan=nil, c.ConfigData.NetworkOS.Policy.PtpVlan=%v", *c.ConfigData.NetworkOS.Policy.PtpVlan)
		*v.ConfigData.NetworkOS.Policy.PtpVlan = *c.ConfigData.NetworkOS.Policy.PtpVlan
	}

	if v.ConfigData.NetworkOS.Policy.PvlanAllowedVlans != c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PvlanAllowedVlans=%v, c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans=%v", v.ConfigData.NetworkOS.Policy.PvlanAllowedVlans, c.ConfigData.NetworkOS.Policy.PvlanAllowedVlans)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.PvlanMode != c.ConfigData.NetworkOS.Policy.PvlanMode {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PvlanMode=%v, c.ConfigData.NetworkOS.Policy.PvlanMode=%v", v.ConfigData.NetworkOS.Policy.PvlanMode, c.ConfigData.NetworkOS.Policy.PvlanMode)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil && c.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil {
		if *v.ConfigData.NetworkOS.Policy.PvlanNativeVlan != *c.ConfigData.NetworkOS.Policy.PvlanNativeVlan {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.PvlanNativeVlan=%v, c.ConfigData.NetworkOS.Policy.PvlanNativeVlan=%v", *v.ConfigData.NetworkOS.Policy.PvlanNativeVlan, *c.ConfigData.NetworkOS.Policy.PvlanNativeVlan)
		}
	} else if v.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.PvlanNativeVlan=%v, c.ConfigData.NetworkOS.Policy.PvlanNativeVlan=nil", *v.ConfigData.NetworkOS.Policy.PvlanNativeVlan)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil {
		v.ConfigData.NetworkOS.Policy.PvlanNativeVlan = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.PvlanNativeVlan=nil, c.ConfigData.NetworkOS.Policy.PvlanNativeVlan=%v", *c.ConfigData.NetworkOS.Policy.PvlanNativeVlan)
		*v.ConfigData.NetworkOS.Policy.PvlanNativeVlan = *c.ConfigData.NetworkOS.Policy.PvlanNativeVlan
	}

	if v.ConfigData.NetworkOS.Policy.Qos != nil && c.ConfigData.NetworkOS.Policy.Qos != nil {
		if *v.ConfigData.NetworkOS.Policy.Qos != *c.ConfigData.NetworkOS.Policy.Qos {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.Qos=%v, c.ConfigData.NetworkOS.Policy.Qos=%v", *v.ConfigData.NetworkOS.Policy.Qos, *c.ConfigData.NetworkOS.Policy.Qos)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.Qos != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Qos=%v, c.nil", *v.ConfigData.NetworkOS.Policy.Qos)
	} else if c.ConfigData.NetworkOS.Policy.Qos != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.Qos=%v", *c.ConfigData.NetworkOS.Policy.Qos)
		v.ConfigData.NetworkOS.Policy.Qos = new(bool)
		*v.ConfigData.NetworkOS.Policy.Qos = *c.ConfigData.NetworkOS.Policy.Qos
	}

	if v.ConfigData.NetworkOS.Policy.QosPolicy != c.ConfigData.NetworkOS.Policy.QosPolicy {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.QosPolicy=%v, c.ConfigData.NetworkOS.Policy.QosPolicy=%v", v.ConfigData.NetworkOS.Policy.QosPolicy, c.ConfigData.NetworkOS.Policy.QosPolicy)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.QueuingPolicy != c.ConfigData.NetworkOS.Policy.QueuingPolicy {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.QueuingPolicy=%v, c.ConfigData.NetworkOS.Policy.QueuingPolicy=%v", v.ConfigData.NetworkOS.Policy.QueuingPolicy, c.ConfigData.NetworkOS.Policy.QueuingPolicy)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.Speed != c.ConfigData.NetworkOS.Policy.Speed {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.Speed=%v, c.ConfigData.NetworkOS.Policy.Speed=%v", v.ConfigData.NetworkOS.Policy.Speed, c.ConfigData.NetworkOS.Policy.Speed)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.StormControl != nil && c.ConfigData.NetworkOS.Policy.StormControl != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControl != *c.ConfigData.NetworkOS.Policy.StormControl {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControl=%v, c.ConfigData.NetworkOS.Policy.StormControl=%v", *v.ConfigData.NetworkOS.Policy.StormControl, *c.ConfigData.NetworkOS.Policy.StormControl)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.StormControl != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControl=%v, c.nil", *v.ConfigData.NetworkOS.Policy.StormControl)
	} else if c.ConfigData.NetworkOS.Policy.StormControl != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.StormControl=%v", *c.ConfigData.NetworkOS.Policy.StormControl)
		v.ConfigData.NetworkOS.Policy.StormControl = new(bool)
		*v.ConfigData.NetworkOS.Policy.StormControl = *c.ConfigData.NetworkOS.Policy.StormControl
	}

	if v.ConfigData.NetworkOS.Policy.StormControlAction != c.ConfigData.NetworkOS.Policy.StormControlAction {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlAction=%v, c.ConfigData.NetworkOS.Policy.StormControlAction=%v", v.ConfigData.NetworkOS.Policy.StormControlAction, c.ConfigData.NetworkOS.Policy.StormControlAction)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != nil && c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel=%v, c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel=%v", *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel, *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel=%v, c.nil", *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel)
	} else if c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel=%v", *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel)
		v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel = new(float64)
		*v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel = *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel
	}

	if v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil && c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=%v, c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=%v", *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps, *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps)
		}
	} else if v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=%v, c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=nil", *v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil {
		v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=nil, c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps=%v", *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps)
		*v.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps = *c.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps
	}

	if v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != nil && c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel=%v, c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel=%v", *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel, *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel=%v, c.nil", *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel)
	} else if c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel=%v", *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel)
		v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel = new(float64)
		*v.ConfigData.NetworkOS.Policy.StormControlMulticastLevel = *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevel
	}

	if v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil && c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=%v, c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=%v", *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps, *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps)
		}
	} else if v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=%v, c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=nil", *v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil {
		v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=nil, c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps=%v", *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps)
		*v.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps = *c.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps
	}

	if v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != nil && c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel=%v, c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel=%v", *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel, *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel=%v, c.nil", *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel)
	} else if c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel=%v", *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel)
		v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel = new(float64)
		*v.ConfigData.NetworkOS.Policy.StormControlUnicastLevel = *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevel
	}

	if v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil && c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil {
		if *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=%v, c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=%v", *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps, *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps)
		}
	} else if v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=%v, c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=nil", *v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil {
		v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps = new(int64)
		log.Printf("Copy from state: v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=nil, c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps=%v", *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps)
		*v.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps = *c.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps
	}

	if v.ConfigData.NetworkOS.Policy.SwitchRole != c.ConfigData.NetworkOS.Policy.SwitchRole {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.SwitchRole=%v, c.ConfigData.NetworkOS.Policy.SwitchRole=%v", v.ConfigData.NetworkOS.Policy.SwitchRole, c.ConfigData.NetworkOS.Policy.SwitchRole)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ConfigData.NetworkOS.Policy.VlanMapping != nil && c.ConfigData.NetworkOS.Policy.VlanMapping != nil {
		if *v.ConfigData.NetworkOS.Policy.VlanMapping != *c.ConfigData.NetworkOS.Policy.VlanMapping {
			log.Printf("Update: v.ConfigData.NetworkOS.Policy.VlanMapping=%v, c.ConfigData.NetworkOS.Policy.VlanMapping=%v", *v.ConfigData.NetworkOS.Policy.VlanMapping, *c.ConfigData.NetworkOS.Policy.VlanMapping)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.ConfigData.NetworkOS.Policy.VlanMapping != nil {
		log.Printf("Update: v.ConfigData.NetworkOS.Policy.VlanMapping=%v, c.nil", *v.ConfigData.NetworkOS.Policy.VlanMapping)
	} else if c.ConfigData.NetworkOS.Policy.VlanMapping != nil {
		log.Printf("Copy from state: v.nil, c.ConfigData.NetworkOS.Policy.VlanMapping=%v", *c.ConfigData.NetworkOS.Policy.VlanMapping)
		v.ConfigData.NetworkOS.Policy.VlanMapping = new(bool)
		*v.ConfigData.NetworkOS.Policy.VlanMapping = *c.ConfigData.NetworkOS.Policy.VlanMapping
	}

	if len(v.ConfigData.NetworkOS.Policy.AssociationList) != len(c.ConfigData.NetworkOS.Policy.AssociationList) {
		log.Printf("AssociationList-Update: len(v.ConfigData.NetworkOS.Policy.AssociationList)=%d, len(c.ConfigData.NetworkOS.Policy.AssociationList)=%d", len(v.ConfigData.NetworkOS.Policy.AssociationList), len(c.ConfigData.NetworkOS.Policy.AssociationList))
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}
	for i := range v.ConfigData.NetworkOS.Policy.AssociationList {
		retVal := v.ConfigData.NetworkOS.Policy.AssociationList[i].CreatePlan(c.ConfigData.NetworkOS.Policy.AssociationList[i], cf)
		if retVal != ActionNone {
			if action == ActionNone || action == RequiresUpdate {
				action = retVal
			}
		}
	}

	if len(v.ConfigData.NetworkOS.Policy.MappingList) != len(c.ConfigData.NetworkOS.Policy.MappingList) {
		log.Printf("MappingList-Update: len(v.ConfigData.NetworkOS.Policy.MappingList)=%d, len(c.ConfigData.NetworkOS.Policy.MappingList)=%d", len(v.ConfigData.NetworkOS.Policy.MappingList), len(c.ConfigData.NetworkOS.Policy.MappingList))
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}
	for i := range v.ConfigData.NetworkOS.Policy.MappingList {
		retVal := v.ConfigData.NetworkOS.Policy.MappingList[i].CreatePlan(c.ConfigData.NetworkOS.Policy.MappingList[i], cf)
		if retVal != ActionNone {
			if action == ActionNone || action == RequiresUpdate {
				action = retVal
			}
		}
	}

	if len(v.ConfigData.NetworkOS.Policy.VlanMappingEntries) != len(c.ConfigData.NetworkOS.Policy.VlanMappingEntries) {
		log.Printf("VlanMappingEntries-Update: len(v.ConfigData.NetworkOS.Policy.VlanMappingEntries)=%d, len(c.ConfigData.NetworkOS.Policy.VlanMappingEntries)=%d", len(v.ConfigData.NetworkOS.Policy.VlanMappingEntries), len(c.ConfigData.NetworkOS.Policy.VlanMappingEntries))
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}
	for i := range v.ConfigData.NetworkOS.Policy.VlanMappingEntries {
		retVal := v.ConfigData.NetworkOS.Policy.VlanMappingEntries[i].CreatePlan(c.ConfigData.NetworkOS.Policy.VlanMappingEntries[i], cf)
		if retVal != ActionNone {
			if action == ActionNone || action == RequiresUpdate {
				action = retVal
			}
		}
	}
	return action
}
