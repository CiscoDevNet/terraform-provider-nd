// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

// Code generated;  DO NOT EDIT.

package resource_vrfs

import (
	"log"
	. "terraform-provider-nd/internal/common/types"
)

func (v NDFCAttachListValue) DeepEqual(c NDFCAttachListValue) int {
	cf := false
	if v.FreeformConfig != c.FreeformConfig {
		log.Printf("FreeformConfig changed")
		return RequiresUpdate
	}

	if v.InstanceValues.LoopbackId != nil && c.InstanceValues.LoopbackId != nil {
		if *v.InstanceValues.LoopbackId != *c.InstanceValues.LoopbackId {
			log.Printf("InstanceValues.LoopbackId changed")
			return RequiresUpdate
		}
	} else {
		if v.InstanceValues.LoopbackId != nil {
			log.Printf("InstanceValues.LoopbackId presence changed")
			return RequiresUpdate
		} else if c.InstanceValues.LoopbackId != nil {
			log.Printf("InstanceValues.LoopbackId presence changed")
			return RequiresUpdate
		}
	}

	if v.InstanceValues.LoopbackIpv4 != "" {
		if v.InstanceValues.LoopbackIpv4 != c.InstanceValues.LoopbackIpv4 {
			log.Printf("InstanceValues.LoopbackIpv4 changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("InstanceValues.LoopbackIpv4 comparison skipped because configured value is empty")
	}
	if v.InstanceValues.LoopbackIpv6 != "" {
		if v.InstanceValues.LoopbackIpv6 != c.InstanceValues.LoopbackIpv6 {
			log.Printf("InstanceValues.LoopbackIpv6 changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("InstanceValues.LoopbackIpv6 comparison skipped because configured value is empty")
	}

	if v.InstanceValues.EnableVrfVpnRouteLeaking != nil && c.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		if *v.InstanceValues.EnableVrfVpnRouteLeaking != *c.InstanceValues.EnableVrfVpnRouteLeaking {
			log.Printf("InstanceValues.EnableVrfVpnRouteLeaking changed")
			return RequiresUpdate
		}
	} else {
		if v.InstanceValues.EnableVrfVpnRouteLeaking != nil {
			log.Printf("InstanceValues.EnableVrfVpnRouteLeaking presence changed")
		} else if c.InstanceValues.EnableVrfVpnRouteLeaking != nil {
			log.Printf("InstanceValues.EnableVrfVpnRouteLeaking presence changed")
		}
	}

	if cf {
		return ControlFlagUpdate
	}
	return ValuesDeeplyEqual
}

func (v NDFCVrfsValue) DeepEqual(c NDFCVrfsValue) int {
	cf := false

	if v.VrfId != nil && c.VrfId != nil {
		if *v.VrfId != *c.VrfId {
			log.Printf("VrfId changed")
			return RequiresUpdate
		}
	} else {
		if v.VrfId != nil {
			log.Printf("VrfId presence changed")
			return RequiresUpdate
		} else if c.VrfId != nil {
			log.Printf("VrfId presence changed")
			return RequiresUpdate
		}
	}

	if v.CoreData.RouteDistinguisherId != nil && c.CoreData.RouteDistinguisherId != nil {
		if *v.CoreData.RouteDistinguisherId != *c.CoreData.RouteDistinguisherId {
			log.Printf("CoreData.RouteDistinguisherId changed")
			return RequiresUpdate
		}
	} else {
		if v.CoreData.RouteDistinguisherId != nil {
			log.Printf("CoreData.RouteDistinguisherId presence changed")
			return RequiresUpdate
		} else if c.CoreData.RouteDistinguisherId != nil {
			log.Printf("CoreData.RouteDistinguisherId presence changed")
			return RequiresUpdate
		}
	}

	if v.VlanId != nil && c.VlanId != nil {
		if *v.VlanId != *c.VlanId {
			log.Printf("VlanId changed")
			return RequiresUpdate
		}
	} else {
		if v.VlanId != nil {
			log.Printf("VlanId presence changed")
			return RequiresUpdate
		} else if c.VlanId != nil {
			log.Printf("VlanId presence changed")
			return RequiresUpdate
		}
	}

	if v.CoreData.VlanName != "" {
		if v.CoreData.VlanName != c.CoreData.VlanName {
			log.Printf("CoreData.VlanName changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("CoreData.VlanName comparison skipped because configured value is empty")
	}
	if v.CoreData.InterfaceDescription != "" {
		if v.CoreData.InterfaceDescription != c.CoreData.InterfaceDescription {
			log.Printf("CoreData.InterfaceDescription changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("CoreData.InterfaceDescription comparison skipped because configured value is empty")
	}
	if v.CoreData.VrfDescription != "" {
		if v.CoreData.VrfDescription != c.CoreData.VrfDescription {
			log.Printf("CoreData.VrfDescription changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("CoreData.VrfDescription comparison skipped because configured value is empty")
	}

	if v.CoreData.Mtu != nil && c.CoreData.Mtu != nil {
		if *v.CoreData.Mtu != *c.CoreData.Mtu {
			log.Printf("CoreData.Mtu changed")
			return RequiresUpdate
		}
	} else {
		if v.CoreData.Mtu != nil {
			log.Printf("CoreData.Mtu presence changed")
			return RequiresUpdate
		} else if c.CoreData.Mtu != nil {
			log.Printf("CoreData.Mtu presence changed")
			return RequiresUpdate
		}
	}

	if v.FabricData.L3vniWithoutVlan != nil && c.FabricData.L3vniWithoutVlan != nil {
		if *v.FabricData.L3vniWithoutVlan != *c.FabricData.L3vniWithoutVlan {
			log.Printf("FabricData.L3vniWithoutVlan changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.L3vniWithoutVlan != nil {
			log.Printf("FabricData.L3vniWithoutVlan presence changed")
		} else if c.FabricData.L3vniWithoutVlan != nil {
			log.Printf("FabricData.L3vniWithoutVlan presence changed")
		}
	}

	if v.CoreData.LoopbackRoutingTag != nil && c.CoreData.LoopbackRoutingTag != nil {
		if *v.CoreData.LoopbackRoutingTag != *c.CoreData.LoopbackRoutingTag {
			log.Printf("CoreData.LoopbackRoutingTag changed")
			return RequiresUpdate
		}
	} else {
		if v.CoreData.LoopbackRoutingTag != nil {
			log.Printf("CoreData.LoopbackRoutingTag presence changed")
			return RequiresUpdate
		} else if c.CoreData.LoopbackRoutingTag != nil {
			log.Printf("CoreData.LoopbackRoutingTag presence changed")
			return RequiresUpdate
		}
	}

	if v.CoreData.RedistributeDirectRouteMap != "" {
		if v.CoreData.RedistributeDirectRouteMap != c.CoreData.RedistributeDirectRouteMap {
			log.Printf("CoreData.RedistributeDirectRouteMap changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("CoreData.RedistributeDirectRouteMap comparison skipped because configured value is empty")
	}
	if v.CoreData.Ipv6RedistributeDirectRouteMap != "" {
		if v.CoreData.Ipv6RedistributeDirectRouteMap != c.CoreData.Ipv6RedistributeDirectRouteMap {
			log.Printf("CoreData.Ipv6RedistributeDirectRouteMap changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("CoreData.Ipv6RedistributeDirectRouteMap comparison skipped because configured value is empty")
	}

	if v.CoreData.MaxBgpPaths != nil && c.CoreData.MaxBgpPaths != nil {
		if *v.CoreData.MaxBgpPaths != *c.CoreData.MaxBgpPaths {
			log.Printf("CoreData.MaxBgpPaths changed")
			return RequiresUpdate
		}
	} else {
		if v.CoreData.MaxBgpPaths != nil {
			log.Printf("CoreData.MaxBgpPaths presence changed")
			return RequiresUpdate
		} else if c.CoreData.MaxBgpPaths != nil {
			log.Printf("CoreData.MaxBgpPaths presence changed")
			return RequiresUpdate
		}
	}

	if v.CoreData.MaxIbgpPaths != nil && c.CoreData.MaxIbgpPaths != nil {
		if *v.CoreData.MaxIbgpPaths != *c.CoreData.MaxIbgpPaths {
			log.Printf("CoreData.MaxIbgpPaths changed")
			return RequiresUpdate
		}
	} else {
		if v.CoreData.MaxIbgpPaths != nil {
			log.Printf("CoreData.MaxIbgpPaths presence changed")
			return RequiresUpdate
		} else if c.CoreData.MaxIbgpPaths != nil {
			log.Printf("CoreData.MaxIbgpPaths presence changed")
			return RequiresUpdate
		}
	}

	if v.CoreData.Ipv6LinkLocal != nil && c.CoreData.Ipv6LinkLocal != nil {
		if *v.CoreData.Ipv6LinkLocal != *c.CoreData.Ipv6LinkLocal {
			log.Printf("CoreData.Ipv6LinkLocal changed")
			return RequiresUpdate
		}
	} else {
		if v.CoreData.Ipv6LinkLocal != nil {
			log.Printf("CoreData.Ipv6LinkLocal presence changed")
		} else if c.CoreData.Ipv6LinkLocal != nil {
			log.Printf("CoreData.Ipv6LinkLocal presence changed")
		}
	}

	if v.CoreData.DisableRtAuto != nil && c.CoreData.DisableRtAuto != nil {
		if *v.CoreData.DisableRtAuto != *c.CoreData.DisableRtAuto {
			log.Printf("CoreData.DisableRtAuto changed")
			return RequiresUpdate
		}
	} else {
		if v.CoreData.DisableRtAuto != nil {
			log.Printf("CoreData.DisableRtAuto presence changed")
		} else if c.CoreData.DisableRtAuto != nil {
			log.Printf("CoreData.DisableRtAuto presence changed")
		}
	}

	if v.FabricData.AdvertiseHostRoutes != nil && c.FabricData.AdvertiseHostRoutes != nil {
		if *v.FabricData.AdvertiseHostRoutes != *c.FabricData.AdvertiseHostRoutes {
			log.Printf("FabricData.AdvertiseHostRoutes changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.AdvertiseHostRoutes != nil {
			log.Printf("FabricData.AdvertiseHostRoutes presence changed")
		} else if c.FabricData.AdvertiseHostRoutes != nil {
			log.Printf("FabricData.AdvertiseHostRoutes presence changed")
		}
	}

	if v.FabricData.AdvertiseDefaultRoute != nil && c.FabricData.AdvertiseDefaultRoute != nil {
		if *v.FabricData.AdvertiseDefaultRoute != *c.FabricData.AdvertiseDefaultRoute {
			log.Printf("FabricData.AdvertiseDefaultRoute changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.AdvertiseDefaultRoute != nil {
			log.Printf("FabricData.AdvertiseDefaultRoute presence changed")
		} else if c.FabricData.AdvertiseDefaultRoute != nil {
			log.Printf("FabricData.AdvertiseDefaultRoute presence changed")
		}
	}

	if v.FabricData.ConfigureStaticDefaultRoute != nil && c.FabricData.ConfigureStaticDefaultRoute != nil {
		if *v.FabricData.ConfigureStaticDefaultRoute != *c.FabricData.ConfigureStaticDefaultRoute {
			log.Printf("FabricData.ConfigureStaticDefaultRoute changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.ConfigureStaticDefaultRoute != nil {
			log.Printf("FabricData.ConfigureStaticDefaultRoute presence changed")
		} else if c.FabricData.ConfigureStaticDefaultRoute != nil {
			log.Printf("FabricData.ConfigureStaticDefaultRoute presence changed")
		}
	}

	if v.FabricData.EnableVrfVpnRouteLeaking != nil && c.FabricData.EnableVrfVpnRouteLeaking != nil {
		if *v.FabricData.EnableVrfVpnRouteLeaking != *c.FabricData.EnableVrfVpnRouteLeaking {
			log.Printf("FabricData.EnableVrfVpnRouteLeaking changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.EnableVrfVpnRouteLeaking != nil {
			log.Printf("FabricData.EnableVrfVpnRouteLeaking presence changed")
		} else if c.FabricData.EnableVrfVpnRouteLeaking != nil {
			log.Printf("FabricData.EnableVrfVpnRouteLeaking presence changed")
		}
	}

	if v.FabricData.BgpBestPathRelax != nil && c.FabricData.BgpBestPathRelax != nil {
		if *v.FabricData.BgpBestPathRelax != *c.FabricData.BgpBestPathRelax {
			log.Printf("FabricData.BgpBestPathRelax changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpBestPathRelax != nil {
			log.Printf("FabricData.BgpBestPathRelax presence changed")
		} else if c.FabricData.BgpBestPathRelax != nil {
			log.Printf("FabricData.BgpBestPathRelax presence changed")
		}
	}

	if v.FabricData.BgpLogNeighborChange != nil && c.FabricData.BgpLogNeighborChange != nil {
		if *v.FabricData.BgpLogNeighborChange != *c.FabricData.BgpLogNeighborChange {
			log.Printf("FabricData.BgpLogNeighborChange changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpLogNeighborChange != nil {
			log.Printf("FabricData.BgpLogNeighborChange presence changed")
		} else if c.FabricData.BgpLogNeighborChange != nil {
			log.Printf("FabricData.BgpLogNeighborChange presence changed")
		}
	}

	if v.FabricData.BgpAllowAsIn != nil && c.FabricData.BgpAllowAsIn != nil {
		if *v.FabricData.BgpAllowAsIn != *c.FabricData.BgpAllowAsIn {
			log.Printf("FabricData.BgpAllowAsIn changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpAllowAsIn != nil {
			log.Printf("FabricData.BgpAllowAsIn presence changed")
		} else if c.FabricData.BgpAllowAsIn != nil {
			log.Printf("FabricData.BgpAllowAsIn presence changed")
		}
	}

	if v.FabricData.BgpAllowAsInNum != nil && c.FabricData.BgpAllowAsInNum != nil {
		if *v.FabricData.BgpAllowAsInNum != *c.FabricData.BgpAllowAsInNum {
			log.Printf("FabricData.BgpAllowAsInNum changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpAllowAsInNum != nil {
			log.Printf("FabricData.BgpAllowAsInNum presence changed")
			return RequiresUpdate
		} else if c.FabricData.BgpAllowAsInNum != nil {
			log.Printf("FabricData.BgpAllowAsInNum presence changed")
			return RequiresUpdate
		}
	}

	if v.FabricData.BgpAsOverride != nil && c.FabricData.BgpAsOverride != nil {
		if *v.FabricData.BgpAsOverride != *c.FabricData.BgpAsOverride {
			log.Printf("FabricData.BgpAsOverride changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpAsOverride != nil {
			log.Printf("FabricData.BgpAsOverride presence changed")
		} else if c.FabricData.BgpAsOverride != nil {
			log.Printf("FabricData.BgpAsOverride presence changed")
		}
	}

	if v.FabricData.BgpDisablePeerAsCheck != nil && c.FabricData.BgpDisablePeerAsCheck != nil {
		if *v.FabricData.BgpDisablePeerAsCheck != *c.FabricData.BgpDisablePeerAsCheck {
			log.Printf("FabricData.BgpDisablePeerAsCheck changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpDisablePeerAsCheck != nil {
			log.Printf("FabricData.BgpDisablePeerAsCheck presence changed")
		} else if c.FabricData.BgpDisablePeerAsCheck != nil {
			log.Printf("FabricData.BgpDisablePeerAsCheck presence changed")
		}
	}

	if v.FabricData.BgpSoftReconfigAlways != nil && c.FabricData.BgpSoftReconfigAlways != nil {
		if *v.FabricData.BgpSoftReconfigAlways != *c.FabricData.BgpSoftReconfigAlways {
			log.Printf("FabricData.BgpSoftReconfigAlways changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpSoftReconfigAlways != nil {
			log.Printf("FabricData.BgpSoftReconfigAlways presence changed")
		} else if c.FabricData.BgpSoftReconfigAlways != nil {
			log.Printf("FabricData.BgpSoftReconfigAlways presence changed")
		}
	}
	if v.FabricData.BgpPassword != "" {
		if v.FabricData.BgpPassword != c.FabricData.BgpPassword {
			log.Printf("BgpPassword changed; sensitive values redacted")
			return RequiresUpdate
		}
	} else {
		log.Printf("BgpPassword comparison skipped; sensitive values redacted")
	}
	if v.FabricData.BgpPasswordType != "" {
		if v.FabricData.BgpPasswordType != c.FabricData.BgpPasswordType {
			log.Printf("FabricData.BgpPasswordType changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("FabricData.BgpPasswordType comparison skipped because configured value is empty")
	}

	if v.FabricData.Netflow != nil && c.FabricData.Netflow != nil {
		if *v.FabricData.Netflow != *c.FabricData.Netflow {
			log.Printf("FabricData.Netflow changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.Netflow != nil {
			log.Printf("FabricData.Netflow presence changed")
		} else if c.FabricData.Netflow != nil {
			log.Printf("FabricData.Netflow presence changed")
		}
	}
	if v.FabricData.NetflowMonitor != "" {
		if v.FabricData.NetflowMonitor != c.FabricData.NetflowMonitor {
			log.Printf("FabricData.NetflowMonitor changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("FabricData.NetflowMonitor comparison skipped because configured value is empty")
	}

	if v.FabricData.TrmData.Trm != nil && c.FabricData.TrmData.Trm != nil {
		if *v.FabricData.TrmData.Trm != *c.FabricData.TrmData.Trm {
			log.Printf("FabricData.TrmData.Trm changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.Trm != nil {
			log.Printf("FabricData.TrmData.Trm presence changed")
		} else if c.FabricData.TrmData.Trm != nil {
			log.Printf("FabricData.TrmData.Trm presence changed")
		}
	}

	if v.FabricData.TrmData.NoRp != nil && c.FabricData.TrmData.NoRp != nil {
		if *v.FabricData.TrmData.NoRp != *c.FabricData.TrmData.NoRp {
			log.Printf("FabricData.TrmData.NoRp changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.NoRp != nil {
			log.Printf("FabricData.TrmData.NoRp presence changed")
		} else if c.FabricData.TrmData.NoRp != nil {
			log.Printf("FabricData.TrmData.NoRp presence changed")
		}
	}

	if v.FabricData.TrmData.RpExternal != nil && c.FabricData.TrmData.RpExternal != nil {
		if *v.FabricData.TrmData.RpExternal != *c.FabricData.TrmData.RpExternal {
			log.Printf("FabricData.TrmData.RpExternal changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.RpExternal != nil {
			log.Printf("FabricData.TrmData.RpExternal presence changed")
		} else if c.FabricData.TrmData.RpExternal != nil {
			log.Printf("FabricData.TrmData.RpExternal presence changed")
		}
	}
	if v.FabricData.TrmData.RpAddress != "" {
		if v.FabricData.TrmData.RpAddress != c.FabricData.TrmData.RpAddress {
			log.Printf("FabricData.TrmData.RpAddress changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("FabricData.TrmData.RpAddress comparison skipped because configured value is empty")
	}

	if v.FabricData.TrmData.RpLoopbackId != nil && c.FabricData.TrmData.RpLoopbackId != nil {
		if *v.FabricData.TrmData.RpLoopbackId != *c.FabricData.TrmData.RpLoopbackId {
			log.Printf("FabricData.TrmData.RpLoopbackId changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.RpLoopbackId != nil {
			log.Printf("FabricData.TrmData.RpLoopbackId presence changed")
			return RequiresUpdate
		} else if c.FabricData.TrmData.RpLoopbackId != nil {
			log.Printf("FabricData.TrmData.RpLoopbackId presence changed")
			return RequiresUpdate
		}
	}

	if v.FabricData.TrmData.UnderlayMulticastAddress != "" {
		if v.FabricData.TrmData.UnderlayMulticastAddress != c.FabricData.TrmData.UnderlayMulticastAddress {
			log.Printf("FabricData.TrmData.UnderlayMulticastAddress changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("FabricData.TrmData.UnderlayMulticastAddress comparison skipped because configured value is empty")
	}
	if v.FabricData.TrmData.OverlayMulticastGroups != "" {
		if v.FabricData.TrmData.OverlayMulticastGroups != c.FabricData.TrmData.OverlayMulticastGroups {
			log.Printf("FabricData.TrmData.OverlayMulticastGroups changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("FabricData.TrmData.OverlayMulticastGroups comparison skipped because configured value is empty")
	}

	if v.FabricData.TrmData.MvpnInterAs != nil && c.FabricData.TrmData.MvpnInterAs != nil {
		if *v.FabricData.TrmData.MvpnInterAs != *c.FabricData.TrmData.MvpnInterAs {
			log.Printf("FabricData.TrmData.MvpnInterAs changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.MvpnInterAs != nil {
			log.Printf("FabricData.TrmData.MvpnInterAs presence changed")
		} else if c.FabricData.TrmData.MvpnInterAs != nil {
			log.Printf("FabricData.TrmData.MvpnInterAs presence changed")
		}
	}

	if v.FabricData.TrmData.Ipv6Trm != nil && c.FabricData.TrmData.Ipv6Trm != nil {
		if *v.FabricData.TrmData.Ipv6Trm != *c.FabricData.TrmData.Ipv6Trm {
			log.Printf("FabricData.TrmData.Ipv6Trm changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.Ipv6Trm != nil {
			log.Printf("FabricData.TrmData.Ipv6Trm presence changed")
		} else if c.FabricData.TrmData.Ipv6Trm != nil {
			log.Printf("FabricData.TrmData.Ipv6Trm presence changed")
		}
	}

	if v.FabricData.TrmData.Ipv6NoRp != nil && c.FabricData.TrmData.Ipv6NoRp != nil {
		if *v.FabricData.TrmData.Ipv6NoRp != *c.FabricData.TrmData.Ipv6NoRp {
			log.Printf("FabricData.TrmData.Ipv6NoRp changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.Ipv6NoRp != nil {
			log.Printf("FabricData.TrmData.Ipv6NoRp presence changed")
		} else if c.FabricData.TrmData.Ipv6NoRp != nil {
			log.Printf("FabricData.TrmData.Ipv6NoRp presence changed")
		}
	}

	if v.FabricData.TrmData.Ipv6RpExternal != nil && c.FabricData.TrmData.Ipv6RpExternal != nil {
		if *v.FabricData.TrmData.Ipv6RpExternal != *c.FabricData.TrmData.Ipv6RpExternal {
			log.Printf("FabricData.TrmData.Ipv6RpExternal changed")
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.Ipv6RpExternal != nil {
			log.Printf("FabricData.TrmData.Ipv6RpExternal presence changed")
		} else if c.FabricData.TrmData.Ipv6RpExternal != nil {
			log.Printf("FabricData.TrmData.Ipv6RpExternal presence changed")
		}
	}
	if v.FabricData.TrmData.Ipv6RpAddress != "" {
		if v.FabricData.TrmData.Ipv6RpAddress != c.FabricData.TrmData.Ipv6RpAddress {
			log.Printf("FabricData.TrmData.Ipv6RpAddress changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("FabricData.TrmData.Ipv6RpAddress comparison skipped because configured value is empty")
	}
	if v.FabricData.TrmData.Ipv6OverlayMulticastGroup != "" {
		if v.FabricData.TrmData.Ipv6OverlayMulticastGroup != c.FabricData.TrmData.Ipv6OverlayMulticastGroup {
			log.Printf("FabricData.TrmData.Ipv6OverlayMulticastGroup changed")
			return RequiresUpdate
		}
	} else {
		log.Printf("FabricData.TrmData.Ipv6OverlayMulticastGroup comparison skipped because configured value is empty")
	}
	if v.Deploy != c.Deploy {
		log.Printf("Deploy changed")
		cf = true
	}

	if cf {
		return ControlFlagUpdate
	}
	return ValuesDeeplyEqual
}

func (v *NDFCAttachListValue) CreatePlan(c NDFCAttachListValue, cf *bool) int {
	action := ActionNone

	if v.FreeformConfig != c.FreeformConfig {
		log.Printf("FreeformConfig changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.InstanceValues.LoopbackId != nil && c.InstanceValues.LoopbackId != nil {
		if *v.InstanceValues.LoopbackId != *c.InstanceValues.LoopbackId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("InstanceValues.LoopbackId changed")
		}
	} else if v.InstanceValues.LoopbackId != nil {
		log.Printf("InstanceValues.LoopbackId presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.InstanceValues.LoopbackId != nil {
		v.InstanceValues.LoopbackId = new(int64)
		log.Printf("InstanceValues.LoopbackId copied from current state")
		*v.InstanceValues.LoopbackId = *c.InstanceValues.LoopbackId
	}

	if v.InstanceValues.LoopbackIpv4 != c.InstanceValues.LoopbackIpv4 {
		log.Printf("InstanceValues.LoopbackIpv4 changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.InstanceValues.LoopbackIpv6 != c.InstanceValues.LoopbackIpv6 {
		log.Printf("InstanceValues.LoopbackIpv6 changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.InstanceValues.EnableVrfVpnRouteLeaking != nil && c.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		if *v.InstanceValues.EnableVrfVpnRouteLeaking != *c.InstanceValues.EnableVrfVpnRouteLeaking {
			log.Printf("InstanceValues.EnableVrfVpnRouteLeaking changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		log.Printf("InstanceValues.EnableVrfVpnRouteLeaking presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		log.Printf("InstanceValues.EnableVrfVpnRouteLeaking copied from current state")
		v.InstanceValues.EnableVrfVpnRouteLeaking = new(bool)
		*v.InstanceValues.EnableVrfVpnRouteLeaking = *c.InstanceValues.EnableVrfVpnRouteLeaking
	}

	return action
}

func (v *NDFCVrfsValue) CreatePlan(c NDFCVrfsValue, cf *bool) int {
	action := ActionNone

	if v.VrfId != nil && c.VrfId != nil {
		if *v.VrfId != *c.VrfId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("VrfId changed")
		}
	} else if v.VrfId != nil {
		log.Printf("VrfId presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.VrfId != nil {
		v.VrfId = new(int64)
		log.Printf("VrfId copied from current state")
		*v.VrfId = *c.VrfId
	}

	if v.CoreData.RouteDistinguisherId != nil && c.CoreData.RouteDistinguisherId != nil {
		if *v.CoreData.RouteDistinguisherId != *c.CoreData.RouteDistinguisherId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("CoreData.RouteDistinguisherId changed")
		}
	} else if v.CoreData.RouteDistinguisherId != nil {
		log.Printf("CoreData.RouteDistinguisherId presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.RouteDistinguisherId != nil {
		v.CoreData.RouteDistinguisherId = new(int64)
		log.Printf("CoreData.RouteDistinguisherId copied from current state")
		*v.CoreData.RouteDistinguisherId = *c.CoreData.RouteDistinguisherId
	}

	if v.VlanId != nil && c.VlanId != nil {
		if *v.VlanId != *c.VlanId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("VlanId changed")
		}
	} else if v.VlanId != nil {
		log.Printf("VlanId presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.VlanId != nil {
		v.VlanId = new(int64)
		log.Printf("VlanId copied from current state")
		*v.VlanId = *c.VlanId
	}

	if v.CoreData.VlanName != c.CoreData.VlanName {
		log.Printf("CoreData.VlanName changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.InterfaceDescription != c.CoreData.InterfaceDescription {
		log.Printf("CoreData.InterfaceDescription changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.VrfDescription != c.CoreData.VrfDescription {
		log.Printf("CoreData.VrfDescription changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.Mtu != nil && c.CoreData.Mtu != nil {
		if *v.CoreData.Mtu != *c.CoreData.Mtu {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("CoreData.Mtu changed")
		}
	} else if v.CoreData.Mtu != nil {
		log.Printf("CoreData.Mtu presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.Mtu != nil {
		v.CoreData.Mtu = new(int64)
		log.Printf("CoreData.Mtu copied from current state")
		*v.CoreData.Mtu = *c.CoreData.Mtu
	}

	if v.FabricData.L3vniWithoutVlan != nil && c.FabricData.L3vniWithoutVlan != nil {
		if *v.FabricData.L3vniWithoutVlan != *c.FabricData.L3vniWithoutVlan {
			log.Printf("FabricData.L3vniWithoutVlan changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.L3vniWithoutVlan != nil {
		log.Printf("FabricData.L3vniWithoutVlan presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.L3vniWithoutVlan != nil {
		log.Printf("FabricData.L3vniWithoutVlan copied from current state")
		v.FabricData.L3vniWithoutVlan = new(bool)
		*v.FabricData.L3vniWithoutVlan = *c.FabricData.L3vniWithoutVlan
	}

	if v.CoreData.LoopbackRoutingTag != nil && c.CoreData.LoopbackRoutingTag != nil {
		if *v.CoreData.LoopbackRoutingTag != *c.CoreData.LoopbackRoutingTag {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("CoreData.LoopbackRoutingTag changed")
		}
	} else if v.CoreData.LoopbackRoutingTag != nil {
		log.Printf("CoreData.LoopbackRoutingTag presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.LoopbackRoutingTag != nil {
		v.CoreData.LoopbackRoutingTag = new(int64)
		log.Printf("CoreData.LoopbackRoutingTag copied from current state")
		*v.CoreData.LoopbackRoutingTag = *c.CoreData.LoopbackRoutingTag
	}

	if v.CoreData.RedistributeDirectRouteMap != c.CoreData.RedistributeDirectRouteMap {
		log.Printf("CoreData.RedistributeDirectRouteMap changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.Ipv6RedistributeDirectRouteMap != c.CoreData.Ipv6RedistributeDirectRouteMap {
		log.Printf("CoreData.Ipv6RedistributeDirectRouteMap changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.MaxBgpPaths != nil && c.CoreData.MaxBgpPaths != nil {
		if *v.CoreData.MaxBgpPaths != *c.CoreData.MaxBgpPaths {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("CoreData.MaxBgpPaths changed")
		}
	} else if v.CoreData.MaxBgpPaths != nil {
		log.Printf("CoreData.MaxBgpPaths presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.MaxBgpPaths != nil {
		v.CoreData.MaxBgpPaths = new(int64)
		log.Printf("CoreData.MaxBgpPaths copied from current state")
		*v.CoreData.MaxBgpPaths = *c.CoreData.MaxBgpPaths
	}

	if v.CoreData.MaxIbgpPaths != nil && c.CoreData.MaxIbgpPaths != nil {
		if *v.CoreData.MaxIbgpPaths != *c.CoreData.MaxIbgpPaths {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("CoreData.MaxIbgpPaths changed")
		}
	} else if v.CoreData.MaxIbgpPaths != nil {
		log.Printf("CoreData.MaxIbgpPaths presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.MaxIbgpPaths != nil {
		v.CoreData.MaxIbgpPaths = new(int64)
		log.Printf("CoreData.MaxIbgpPaths copied from current state")
		*v.CoreData.MaxIbgpPaths = *c.CoreData.MaxIbgpPaths
	}

	if v.CoreData.Ipv6LinkLocal != nil && c.CoreData.Ipv6LinkLocal != nil {
		if *v.CoreData.Ipv6LinkLocal != *c.CoreData.Ipv6LinkLocal {
			log.Printf("CoreData.Ipv6LinkLocal changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.CoreData.Ipv6LinkLocal != nil {
		log.Printf("CoreData.Ipv6LinkLocal presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.Ipv6LinkLocal != nil {
		log.Printf("CoreData.Ipv6LinkLocal copied from current state")
		v.CoreData.Ipv6LinkLocal = new(bool)
		*v.CoreData.Ipv6LinkLocal = *c.CoreData.Ipv6LinkLocal
	}

	if v.CoreData.DisableRtAuto != nil && c.CoreData.DisableRtAuto != nil {
		if *v.CoreData.DisableRtAuto != *c.CoreData.DisableRtAuto {
			log.Printf("CoreData.DisableRtAuto changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.CoreData.DisableRtAuto != nil {
		log.Printf("CoreData.DisableRtAuto presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.DisableRtAuto != nil {
		log.Printf("CoreData.DisableRtAuto copied from current state")
		v.CoreData.DisableRtAuto = new(bool)
		*v.CoreData.DisableRtAuto = *c.CoreData.DisableRtAuto
	}

	if v.FabricData.AdvertiseHostRoutes != nil && c.FabricData.AdvertiseHostRoutes != nil {
		if *v.FabricData.AdvertiseHostRoutes != *c.FabricData.AdvertiseHostRoutes {
			log.Printf("FabricData.AdvertiseHostRoutes changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.AdvertiseHostRoutes != nil {
		log.Printf("FabricData.AdvertiseHostRoutes presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.AdvertiseHostRoutes != nil {
		log.Printf("FabricData.AdvertiseHostRoutes copied from current state")
		v.FabricData.AdvertiseHostRoutes = new(bool)
		*v.FabricData.AdvertiseHostRoutes = *c.FabricData.AdvertiseHostRoutes
	}

	if v.FabricData.AdvertiseDefaultRoute != nil && c.FabricData.AdvertiseDefaultRoute != nil {
		if *v.FabricData.AdvertiseDefaultRoute != *c.FabricData.AdvertiseDefaultRoute {
			log.Printf("FabricData.AdvertiseDefaultRoute changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.AdvertiseDefaultRoute != nil {
		log.Printf("FabricData.AdvertiseDefaultRoute presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.AdvertiseDefaultRoute != nil {
		log.Printf("FabricData.AdvertiseDefaultRoute copied from current state")
		v.FabricData.AdvertiseDefaultRoute = new(bool)
		*v.FabricData.AdvertiseDefaultRoute = *c.FabricData.AdvertiseDefaultRoute
	}

	if v.FabricData.ConfigureStaticDefaultRoute != nil && c.FabricData.ConfigureStaticDefaultRoute != nil {
		if *v.FabricData.ConfigureStaticDefaultRoute != *c.FabricData.ConfigureStaticDefaultRoute {
			log.Printf("FabricData.ConfigureStaticDefaultRoute changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.ConfigureStaticDefaultRoute != nil {
		log.Printf("FabricData.ConfigureStaticDefaultRoute presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.ConfigureStaticDefaultRoute != nil {
		log.Printf("FabricData.ConfigureStaticDefaultRoute copied from current state")
		v.FabricData.ConfigureStaticDefaultRoute = new(bool)
		*v.FabricData.ConfigureStaticDefaultRoute = *c.FabricData.ConfigureStaticDefaultRoute
	}

	if v.FabricData.EnableVrfVpnRouteLeaking != nil && c.FabricData.EnableVrfVpnRouteLeaking != nil {
		if *v.FabricData.EnableVrfVpnRouteLeaking != *c.FabricData.EnableVrfVpnRouteLeaking {
			log.Printf("FabricData.EnableVrfVpnRouteLeaking changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.EnableVrfVpnRouteLeaking != nil {
		log.Printf("FabricData.EnableVrfVpnRouteLeaking presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.EnableVrfVpnRouteLeaking != nil {
		log.Printf("FabricData.EnableVrfVpnRouteLeaking copied from current state")
		v.FabricData.EnableVrfVpnRouteLeaking = new(bool)
		*v.FabricData.EnableVrfVpnRouteLeaking = *c.FabricData.EnableVrfVpnRouteLeaking
	}

	if v.FabricData.BgpBestPathRelax != nil && c.FabricData.BgpBestPathRelax != nil {
		if *v.FabricData.BgpBestPathRelax != *c.FabricData.BgpBestPathRelax {
			log.Printf("FabricData.BgpBestPathRelax changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpBestPathRelax != nil {
		log.Printf("FabricData.BgpBestPathRelax presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpBestPathRelax != nil {
		log.Printf("FabricData.BgpBestPathRelax copied from current state")
		v.FabricData.BgpBestPathRelax = new(bool)
		*v.FabricData.BgpBestPathRelax = *c.FabricData.BgpBestPathRelax
	}

	if v.FabricData.BgpLogNeighborChange != nil && c.FabricData.BgpLogNeighborChange != nil {
		if *v.FabricData.BgpLogNeighborChange != *c.FabricData.BgpLogNeighborChange {
			log.Printf("FabricData.BgpLogNeighborChange changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpLogNeighborChange != nil {
		log.Printf("FabricData.BgpLogNeighborChange presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpLogNeighborChange != nil {
		log.Printf("FabricData.BgpLogNeighborChange copied from current state")
		v.FabricData.BgpLogNeighborChange = new(bool)
		*v.FabricData.BgpLogNeighborChange = *c.FabricData.BgpLogNeighborChange
	}

	if v.FabricData.BgpAllowAsIn != nil && c.FabricData.BgpAllowAsIn != nil {
		if *v.FabricData.BgpAllowAsIn != *c.FabricData.BgpAllowAsIn {
			log.Printf("FabricData.BgpAllowAsIn changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpAllowAsIn != nil {
		log.Printf("FabricData.BgpAllowAsIn presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpAllowAsIn != nil {
		log.Printf("FabricData.BgpAllowAsIn copied from current state")
		v.FabricData.BgpAllowAsIn = new(bool)
		*v.FabricData.BgpAllowAsIn = *c.FabricData.BgpAllowAsIn
	}

	if v.FabricData.BgpAllowAsInNum != nil && c.FabricData.BgpAllowAsInNum != nil {
		if *v.FabricData.BgpAllowAsInNum != *c.FabricData.BgpAllowAsInNum {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("FabricData.BgpAllowAsInNum changed")
		}
	} else if v.FabricData.BgpAllowAsInNum != nil {
		log.Printf("FabricData.BgpAllowAsInNum presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpAllowAsInNum != nil {
		v.FabricData.BgpAllowAsInNum = new(int64)
		log.Printf("FabricData.BgpAllowAsInNum copied from current state")
		*v.FabricData.BgpAllowAsInNum = *c.FabricData.BgpAllowAsInNum
	}

	if v.FabricData.BgpAsOverride != nil && c.FabricData.BgpAsOverride != nil {
		if *v.FabricData.BgpAsOverride != *c.FabricData.BgpAsOverride {
			log.Printf("FabricData.BgpAsOverride changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpAsOverride != nil {
		log.Printf("FabricData.BgpAsOverride presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpAsOverride != nil {
		log.Printf("FabricData.BgpAsOverride copied from current state")
		v.FabricData.BgpAsOverride = new(bool)
		*v.FabricData.BgpAsOverride = *c.FabricData.BgpAsOverride
	}

	if v.FabricData.BgpDisablePeerAsCheck != nil && c.FabricData.BgpDisablePeerAsCheck != nil {
		if *v.FabricData.BgpDisablePeerAsCheck != *c.FabricData.BgpDisablePeerAsCheck {
			log.Printf("FabricData.BgpDisablePeerAsCheck changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpDisablePeerAsCheck != nil {
		log.Printf("FabricData.BgpDisablePeerAsCheck presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpDisablePeerAsCheck != nil {
		log.Printf("FabricData.BgpDisablePeerAsCheck copied from current state")
		v.FabricData.BgpDisablePeerAsCheck = new(bool)
		*v.FabricData.BgpDisablePeerAsCheck = *c.FabricData.BgpDisablePeerAsCheck
	}

	if v.FabricData.BgpSoftReconfigAlways != nil && c.FabricData.BgpSoftReconfigAlways != nil {
		if *v.FabricData.BgpSoftReconfigAlways != *c.FabricData.BgpSoftReconfigAlways {
			log.Printf("FabricData.BgpSoftReconfigAlways changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpSoftReconfigAlways != nil {
		log.Printf("FabricData.BgpSoftReconfigAlways presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpSoftReconfigAlways != nil {
		log.Printf("FabricData.BgpSoftReconfigAlways copied from current state")
		v.FabricData.BgpSoftReconfigAlways = new(bool)
		*v.FabricData.BgpSoftReconfigAlways = *c.FabricData.BgpSoftReconfigAlways
	}

	if v.FabricData.BgpPassword != c.FabricData.BgpPassword {
		log.Printf("BgpPassword changed; sensitive values redacted")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.BgpPasswordType != c.FabricData.BgpPasswordType {
		log.Printf("FabricData.BgpPasswordType changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.Netflow != nil && c.FabricData.Netflow != nil {
		if *v.FabricData.Netflow != *c.FabricData.Netflow {
			log.Printf("FabricData.Netflow changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.Netflow != nil {
		log.Printf("FabricData.Netflow presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.Netflow != nil {
		log.Printf("FabricData.Netflow copied from current state")
		v.FabricData.Netflow = new(bool)
		*v.FabricData.Netflow = *c.FabricData.Netflow
	}

	if v.FabricData.NetflowMonitor != c.FabricData.NetflowMonitor {
		log.Printf("FabricData.NetflowMonitor changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.Trm != nil && c.FabricData.TrmData.Trm != nil {
		if *v.FabricData.TrmData.Trm != *c.FabricData.TrmData.Trm {
			log.Printf("FabricData.TrmData.Trm changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.Trm != nil {
		log.Printf("FabricData.TrmData.Trm presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.Trm != nil {
		log.Printf("FabricData.TrmData.Trm copied from current state")
		v.FabricData.TrmData.Trm = new(bool)
		*v.FabricData.TrmData.Trm = *c.FabricData.TrmData.Trm
	}

	if v.FabricData.TrmData.NoRp != nil && c.FabricData.TrmData.NoRp != nil {
		if *v.FabricData.TrmData.NoRp != *c.FabricData.TrmData.NoRp {
			log.Printf("FabricData.TrmData.NoRp changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.NoRp != nil {
		log.Printf("FabricData.TrmData.NoRp presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.NoRp != nil {
		log.Printf("FabricData.TrmData.NoRp copied from current state")
		v.FabricData.TrmData.NoRp = new(bool)
		*v.FabricData.TrmData.NoRp = *c.FabricData.TrmData.NoRp
	}

	if v.FabricData.TrmData.RpExternal != nil && c.FabricData.TrmData.RpExternal != nil {
		if *v.FabricData.TrmData.RpExternal != *c.FabricData.TrmData.RpExternal {
			log.Printf("FabricData.TrmData.RpExternal changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.RpExternal != nil {
		log.Printf("FabricData.TrmData.RpExternal presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.RpExternal != nil {
		log.Printf("FabricData.TrmData.RpExternal copied from current state")
		v.FabricData.TrmData.RpExternal = new(bool)
		*v.FabricData.TrmData.RpExternal = *c.FabricData.TrmData.RpExternal
	}

	if v.FabricData.TrmData.RpAddress != c.FabricData.TrmData.RpAddress {
		log.Printf("FabricData.TrmData.RpAddress changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.RpLoopbackId != nil && c.FabricData.TrmData.RpLoopbackId != nil {
		if *v.FabricData.TrmData.RpLoopbackId != *c.FabricData.TrmData.RpLoopbackId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("FabricData.TrmData.RpLoopbackId changed")
		}
	} else if v.FabricData.TrmData.RpLoopbackId != nil {
		log.Printf("FabricData.TrmData.RpLoopbackId presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.RpLoopbackId != nil {
		v.FabricData.TrmData.RpLoopbackId = new(int64)
		log.Printf("FabricData.TrmData.RpLoopbackId copied from current state")
		*v.FabricData.TrmData.RpLoopbackId = *c.FabricData.TrmData.RpLoopbackId
	}

	if v.FabricData.TrmData.UnderlayMulticastAddress != c.FabricData.TrmData.UnderlayMulticastAddress {
		log.Printf("FabricData.TrmData.UnderlayMulticastAddress changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.OverlayMulticastGroups != c.FabricData.TrmData.OverlayMulticastGroups {
		log.Printf("FabricData.TrmData.OverlayMulticastGroups changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.MvpnInterAs != nil && c.FabricData.TrmData.MvpnInterAs != nil {
		if *v.FabricData.TrmData.MvpnInterAs != *c.FabricData.TrmData.MvpnInterAs {
			log.Printf("FabricData.TrmData.MvpnInterAs changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.MvpnInterAs != nil {
		log.Printf("FabricData.TrmData.MvpnInterAs presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.MvpnInterAs != nil {
		log.Printf("FabricData.TrmData.MvpnInterAs copied from current state")
		v.FabricData.TrmData.MvpnInterAs = new(bool)
		*v.FabricData.TrmData.MvpnInterAs = *c.FabricData.TrmData.MvpnInterAs
	}

	if v.FabricData.TrmData.Ipv6Trm != nil && c.FabricData.TrmData.Ipv6Trm != nil {
		if *v.FabricData.TrmData.Ipv6Trm != *c.FabricData.TrmData.Ipv6Trm {
			log.Printf("FabricData.TrmData.Ipv6Trm changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.Ipv6Trm != nil {
		log.Printf("FabricData.TrmData.Ipv6Trm presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.Ipv6Trm != nil {
		log.Printf("FabricData.TrmData.Ipv6Trm copied from current state")
		v.FabricData.TrmData.Ipv6Trm = new(bool)
		*v.FabricData.TrmData.Ipv6Trm = *c.FabricData.TrmData.Ipv6Trm
	}

	if v.FabricData.TrmData.Ipv6NoRp != nil && c.FabricData.TrmData.Ipv6NoRp != nil {
		if *v.FabricData.TrmData.Ipv6NoRp != *c.FabricData.TrmData.Ipv6NoRp {
			log.Printf("FabricData.TrmData.Ipv6NoRp changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.Ipv6NoRp != nil {
		log.Printf("FabricData.TrmData.Ipv6NoRp presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.Ipv6NoRp != nil {
		log.Printf("FabricData.TrmData.Ipv6NoRp copied from current state")
		v.FabricData.TrmData.Ipv6NoRp = new(bool)
		*v.FabricData.TrmData.Ipv6NoRp = *c.FabricData.TrmData.Ipv6NoRp
	}

	if v.FabricData.TrmData.Ipv6RpExternal != nil && c.FabricData.TrmData.Ipv6RpExternal != nil {
		if *v.FabricData.TrmData.Ipv6RpExternal != *c.FabricData.TrmData.Ipv6RpExternal {
			log.Printf("FabricData.TrmData.Ipv6RpExternal changed")
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.Ipv6RpExternal != nil {
		log.Printf("FabricData.TrmData.Ipv6RpExternal presence changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.Ipv6RpExternal != nil {
		log.Printf("FabricData.TrmData.Ipv6RpExternal copied from current state")
		v.FabricData.TrmData.Ipv6RpExternal = new(bool)
		*v.FabricData.TrmData.Ipv6RpExternal = *c.FabricData.TrmData.Ipv6RpExternal
	}

	if v.FabricData.TrmData.Ipv6RpAddress != c.FabricData.TrmData.Ipv6RpAddress {
		log.Printf("FabricData.TrmData.Ipv6RpAddress changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.Ipv6OverlayMulticastGroup != c.FabricData.TrmData.Ipv6OverlayMulticastGroup {
		log.Printf("FabricData.TrmData.Ipv6OverlayMulticastGroup changed")
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.Deploy != c.Deploy {
		log.Printf("Deploy changed")
		*cf = true
	}

	return action
}
