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

func (v NDFCAttachmentsValue) DeepEqual(c NDFCAttachmentsValue) int {
	cf := false
	if v.FreeformConfig != c.FreeformConfig {
		log.Printf("v.FreeformConfig=%v, c.FreeformConfig=%v", v.FreeformConfig, c.FreeformConfig)
		return RequiresUpdate
	}

	if v.InstanceValues.LoopbackId != nil && c.InstanceValues.LoopbackId != nil {
		if *v.InstanceValues.LoopbackId != *c.InstanceValues.LoopbackId {
			log.Printf("v.InstanceValues.LoopbackId=%v, c.InstanceValues.LoopbackId=%v", *v.InstanceValues.LoopbackId, *c.InstanceValues.LoopbackId)
			return RequiresUpdate
		}
	} else {
		if v.InstanceValues.LoopbackId != nil {
			log.Printf("v.InstanceValues.LoopbackId=%v", *v.InstanceValues.LoopbackId)
			return RequiresUpdate
		} else if c.InstanceValues.LoopbackId != nil {
			log.Printf("c.InstanceValues.LoopbackId=%v", *c.InstanceValues.LoopbackId)
			return RequiresUpdate
		}
	}

	if v.InstanceValues.LoopbackIpv4 != "" {
		if v.InstanceValues.LoopbackIpv4 != c.InstanceValues.LoopbackIpv4 {
			log.Printf("v.InstanceValues.LoopbackIpv4=%v, c.InstanceValues.LoopbackIpv4=%v", v.InstanceValues.LoopbackIpv4, c.InstanceValues.LoopbackIpv4)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.InstanceValues.LoopbackIpv4=%v, c.InstanceValues.LoopbackIpv4=%v", v.InstanceValues.LoopbackIpv4, c.InstanceValues.LoopbackIpv4)
	}
	if v.InstanceValues.LoopbackIpv6 != "" {
		if v.InstanceValues.LoopbackIpv6 != c.InstanceValues.LoopbackIpv6 {
			log.Printf("v.InstanceValues.LoopbackIpv6=%v, c.InstanceValues.LoopbackIpv6=%v", v.InstanceValues.LoopbackIpv6, c.InstanceValues.LoopbackIpv6)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.InstanceValues.LoopbackIpv6=%v, c.InstanceValues.LoopbackIpv6=%v", v.InstanceValues.LoopbackIpv6, c.InstanceValues.LoopbackIpv6)
	}

	if v.InstanceValues.EnableVrfVpnRouteLeaking != nil && c.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		if *v.InstanceValues.EnableVrfVpnRouteLeaking != *c.InstanceValues.EnableVrfVpnRouteLeaking {
			log.Printf("v.InstanceValues.EnableVrfVpnRouteLeaking=%v, c.InstanceValues.EnableVrfVpnRouteLeaking=%v", *v.InstanceValues.EnableVrfVpnRouteLeaking, *c.InstanceValues.EnableVrfVpnRouteLeaking)
			return RequiresUpdate
		}
	} else {
		if v.InstanceValues.EnableVrfVpnRouteLeaking != nil {
			log.Printf("v.InstanceValues.EnableVrfVpnRouteLeaking=%v", *v.InstanceValues.EnableVrfVpnRouteLeaking)
		} else if c.InstanceValues.EnableVrfVpnRouteLeaking != nil {
			log.Printf("c.InstanceValues.EnableVrfVpnRouteLeaking=%v", *c.InstanceValues.EnableVrfVpnRouteLeaking)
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
			log.Printf("v.VrfId=%v, c.VrfId=%v", *v.VrfId, *c.VrfId)
			return RequiresUpdate
		}
	} else {
		if v.VrfId != nil {
			log.Printf("v.VrfId=%v", *v.VrfId)
			return RequiresUpdate
		} else if c.VrfId != nil {
			log.Printf("c.VrfId=%v", *c.VrfId)
			return RequiresUpdate
		}
	}

	if v.CoreData.RouteDistinguisherId != nil && c.CoreData.RouteDistinguisherId != nil {
		if *v.CoreData.RouteDistinguisherId != *c.CoreData.RouteDistinguisherId {
			log.Printf("v.CoreData.RouteDistinguisherId=%v, c.CoreData.RouteDistinguisherId=%v", *v.CoreData.RouteDistinguisherId, *c.CoreData.RouteDistinguisherId)
			return RequiresUpdate
		}
	} else {
		if v.CoreData.RouteDistinguisherId != nil {
			log.Printf("v.CoreData.RouteDistinguisherId=%v", *v.CoreData.RouteDistinguisherId)
			return RequiresUpdate
		} else if c.CoreData.RouteDistinguisherId != nil {
			log.Printf("c.CoreData.RouteDistinguisherId=%v", *c.CoreData.RouteDistinguisherId)
			return RequiresUpdate
		}
	}

	if v.VlanId != nil && c.VlanId != nil {
		if *v.VlanId != *c.VlanId {
			log.Printf("v.VlanId=%v, c.VlanId=%v", *v.VlanId, *c.VlanId)
			return RequiresUpdate
		}
	} else {
		if v.VlanId != nil {
			log.Printf("v.VlanId=%v", *v.VlanId)
			return RequiresUpdate
		} else if c.VlanId != nil {
			log.Printf("c.VlanId=%v", *c.VlanId)
			return RequiresUpdate
		}
	}

	if v.CoreData.VlanName != "" {
		if v.CoreData.VlanName != c.CoreData.VlanName {
			log.Printf("v.CoreData.VlanName=%v, c.CoreData.VlanName=%v", v.CoreData.VlanName, c.CoreData.VlanName)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.CoreData.VlanName=%v, c.CoreData.VlanName=%v", v.CoreData.VlanName, c.CoreData.VlanName)
	}
	if v.CoreData.InterfaceDescription != "" {
		if v.CoreData.InterfaceDescription != c.CoreData.InterfaceDescription {
			log.Printf("v.CoreData.InterfaceDescription=%v, c.CoreData.InterfaceDescription=%v", v.CoreData.InterfaceDescription, c.CoreData.InterfaceDescription)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.CoreData.InterfaceDescription=%v, c.CoreData.InterfaceDescription=%v", v.CoreData.InterfaceDescription, c.CoreData.InterfaceDescription)
	}
	if v.CoreData.VrfDescription != "" {
		if v.CoreData.VrfDescription != c.CoreData.VrfDescription {
			log.Printf("v.CoreData.VrfDescription=%v, c.CoreData.VrfDescription=%v", v.CoreData.VrfDescription, c.CoreData.VrfDescription)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.CoreData.VrfDescription=%v, c.CoreData.VrfDescription=%v", v.CoreData.VrfDescription, c.CoreData.VrfDescription)
	}

	if v.CoreData.Mtu != nil && c.CoreData.Mtu != nil {
		if *v.CoreData.Mtu != *c.CoreData.Mtu {
			log.Printf("v.CoreData.Mtu=%v, c.CoreData.Mtu=%v", *v.CoreData.Mtu, *c.CoreData.Mtu)
			return RequiresUpdate
		}
	} else {
		if v.CoreData.Mtu != nil {
			log.Printf("v.CoreData.Mtu=%v", *v.CoreData.Mtu)
			return RequiresUpdate
		} else if c.CoreData.Mtu != nil {
			log.Printf("c.CoreData.Mtu=%v", *c.CoreData.Mtu)
			return RequiresUpdate
		}
	}

	if v.FabricData.L3vniWithoutVlan != nil && c.FabricData.L3vniWithoutVlan != nil {
		if *v.FabricData.L3vniWithoutVlan != *c.FabricData.L3vniWithoutVlan {
			log.Printf("v.FabricData.L3vniWithoutVlan=%v, c.FabricData.L3vniWithoutVlan=%v", *v.FabricData.L3vniWithoutVlan, *c.FabricData.L3vniWithoutVlan)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.L3vniWithoutVlan != nil {
			log.Printf("v.FabricData.L3vniWithoutVlan=%v", *v.FabricData.L3vniWithoutVlan)
		} else if c.FabricData.L3vniWithoutVlan != nil {
			log.Printf("c.FabricData.L3vniWithoutVlan=%v", *c.FabricData.L3vniWithoutVlan)
		}
	}

	if v.CoreData.LoopbackRoutingTag != nil && c.CoreData.LoopbackRoutingTag != nil {
		if *v.CoreData.LoopbackRoutingTag != *c.CoreData.LoopbackRoutingTag {
			log.Printf("v.CoreData.LoopbackRoutingTag=%v, c.CoreData.LoopbackRoutingTag=%v", *v.CoreData.LoopbackRoutingTag, *c.CoreData.LoopbackRoutingTag)
			return RequiresUpdate
		}
	} else {
		if v.CoreData.LoopbackRoutingTag != nil {
			log.Printf("v.CoreData.LoopbackRoutingTag=%v", *v.CoreData.LoopbackRoutingTag)
			return RequiresUpdate
		} else if c.CoreData.LoopbackRoutingTag != nil {
			log.Printf("c.CoreData.LoopbackRoutingTag=%v", *c.CoreData.LoopbackRoutingTag)
			return RequiresUpdate
		}
	}

	if v.CoreData.RedistributeDirectRouteMap != "" {
		if v.CoreData.RedistributeDirectRouteMap != c.CoreData.RedistributeDirectRouteMap {
			log.Printf("v.CoreData.RedistributeDirectRouteMap=%v, c.CoreData.RedistributeDirectRouteMap=%v", v.CoreData.RedistributeDirectRouteMap, c.CoreData.RedistributeDirectRouteMap)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.CoreData.RedistributeDirectRouteMap=%v, c.CoreData.RedistributeDirectRouteMap=%v", v.CoreData.RedistributeDirectRouteMap, c.CoreData.RedistributeDirectRouteMap)
	}
	if v.CoreData.Ipv6RedistributeDirectRouteMap != "" {
		if v.CoreData.Ipv6RedistributeDirectRouteMap != c.CoreData.Ipv6RedistributeDirectRouteMap {
			log.Printf("v.CoreData.Ipv6RedistributeDirectRouteMap=%v, c.CoreData.Ipv6RedistributeDirectRouteMap=%v", v.CoreData.Ipv6RedistributeDirectRouteMap, c.CoreData.Ipv6RedistributeDirectRouteMap)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.CoreData.Ipv6RedistributeDirectRouteMap=%v, c.CoreData.Ipv6RedistributeDirectRouteMap=%v", v.CoreData.Ipv6RedistributeDirectRouteMap, c.CoreData.Ipv6RedistributeDirectRouteMap)
	}

	if v.CoreData.MaxBgpPaths != nil && c.CoreData.MaxBgpPaths != nil {
		if *v.CoreData.MaxBgpPaths != *c.CoreData.MaxBgpPaths {
			log.Printf("v.CoreData.MaxBgpPaths=%v, c.CoreData.MaxBgpPaths=%v", *v.CoreData.MaxBgpPaths, *c.CoreData.MaxBgpPaths)
			return RequiresUpdate
		}
	} else {
		if v.CoreData.MaxBgpPaths != nil {
			log.Printf("v.CoreData.MaxBgpPaths=%v", *v.CoreData.MaxBgpPaths)
			return RequiresUpdate
		} else if c.CoreData.MaxBgpPaths != nil {
			log.Printf("c.CoreData.MaxBgpPaths=%v", *c.CoreData.MaxBgpPaths)
			return RequiresUpdate
		}
	}

	if v.CoreData.MaxIbgpPaths != nil && c.CoreData.MaxIbgpPaths != nil {
		if *v.CoreData.MaxIbgpPaths != *c.CoreData.MaxIbgpPaths {
			log.Printf("v.CoreData.MaxIbgpPaths=%v, c.CoreData.MaxIbgpPaths=%v", *v.CoreData.MaxIbgpPaths, *c.CoreData.MaxIbgpPaths)
			return RequiresUpdate
		}
	} else {
		if v.CoreData.MaxIbgpPaths != nil {
			log.Printf("v.CoreData.MaxIbgpPaths=%v", *v.CoreData.MaxIbgpPaths)
			return RequiresUpdate
		} else if c.CoreData.MaxIbgpPaths != nil {
			log.Printf("c.CoreData.MaxIbgpPaths=%v", *c.CoreData.MaxIbgpPaths)
			return RequiresUpdate
		}
	}

	if v.CoreData.Ipv6LinkLocal != nil && c.CoreData.Ipv6LinkLocal != nil {
		if *v.CoreData.Ipv6LinkLocal != *c.CoreData.Ipv6LinkLocal {
			log.Printf("v.CoreData.Ipv6LinkLocal=%v, c.CoreData.Ipv6LinkLocal=%v", *v.CoreData.Ipv6LinkLocal, *c.CoreData.Ipv6LinkLocal)
			return RequiresUpdate
		}
	} else {
		if v.CoreData.Ipv6LinkLocal != nil {
			log.Printf("v.CoreData.Ipv6LinkLocal=%v", *v.CoreData.Ipv6LinkLocal)
		} else if c.CoreData.Ipv6LinkLocal != nil {
			log.Printf("c.CoreData.Ipv6LinkLocal=%v", *c.CoreData.Ipv6LinkLocal)
		}
	}

	if v.CoreData.DisableRtAuto != nil && c.CoreData.DisableRtAuto != nil {
		if *v.CoreData.DisableRtAuto != *c.CoreData.DisableRtAuto {
			log.Printf("v.CoreData.DisableRtAuto=%v, c.CoreData.DisableRtAuto=%v", *v.CoreData.DisableRtAuto, *c.CoreData.DisableRtAuto)
			return RequiresUpdate
		}
	} else {
		if v.CoreData.DisableRtAuto != nil {
			log.Printf("v.CoreData.DisableRtAuto=%v", *v.CoreData.DisableRtAuto)
		} else if c.CoreData.DisableRtAuto != nil {
			log.Printf("c.CoreData.DisableRtAuto=%v", *c.CoreData.DisableRtAuto)
		}
	}

	if v.FabricData.AdvertiseHostRoutes != nil && c.FabricData.AdvertiseHostRoutes != nil {
		if *v.FabricData.AdvertiseHostRoutes != *c.FabricData.AdvertiseHostRoutes {
			log.Printf("v.FabricData.AdvertiseHostRoutes=%v, c.FabricData.AdvertiseHostRoutes=%v", *v.FabricData.AdvertiseHostRoutes, *c.FabricData.AdvertiseHostRoutes)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.AdvertiseHostRoutes != nil {
			log.Printf("v.FabricData.AdvertiseHostRoutes=%v", *v.FabricData.AdvertiseHostRoutes)
		} else if c.FabricData.AdvertiseHostRoutes != nil {
			log.Printf("c.FabricData.AdvertiseHostRoutes=%v", *c.FabricData.AdvertiseHostRoutes)
		}
	}

	if v.FabricData.AdvertiseDefaultRoute != nil && c.FabricData.AdvertiseDefaultRoute != nil {
		if *v.FabricData.AdvertiseDefaultRoute != *c.FabricData.AdvertiseDefaultRoute {
			log.Printf("v.FabricData.AdvertiseDefaultRoute=%v, c.FabricData.AdvertiseDefaultRoute=%v", *v.FabricData.AdvertiseDefaultRoute, *c.FabricData.AdvertiseDefaultRoute)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.AdvertiseDefaultRoute != nil {
			log.Printf("v.FabricData.AdvertiseDefaultRoute=%v", *v.FabricData.AdvertiseDefaultRoute)
		} else if c.FabricData.AdvertiseDefaultRoute != nil {
			log.Printf("c.FabricData.AdvertiseDefaultRoute=%v", *c.FabricData.AdvertiseDefaultRoute)
		}
	}

	if v.FabricData.ConfigureStaticDefaultRoute != nil && c.FabricData.ConfigureStaticDefaultRoute != nil {
		if *v.FabricData.ConfigureStaticDefaultRoute != *c.FabricData.ConfigureStaticDefaultRoute {
			log.Printf("v.FabricData.ConfigureStaticDefaultRoute=%v, c.FabricData.ConfigureStaticDefaultRoute=%v", *v.FabricData.ConfigureStaticDefaultRoute, *c.FabricData.ConfigureStaticDefaultRoute)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.ConfigureStaticDefaultRoute != nil {
			log.Printf("v.FabricData.ConfigureStaticDefaultRoute=%v", *v.FabricData.ConfigureStaticDefaultRoute)
		} else if c.FabricData.ConfigureStaticDefaultRoute != nil {
			log.Printf("c.FabricData.ConfigureStaticDefaultRoute=%v", *c.FabricData.ConfigureStaticDefaultRoute)
		}
	}

	if v.FabricData.EnableVrfVpnRouteLeaking != nil && c.FabricData.EnableVrfVpnRouteLeaking != nil {
		if *v.FabricData.EnableVrfVpnRouteLeaking != *c.FabricData.EnableVrfVpnRouteLeaking {
			log.Printf("v.FabricData.EnableVrfVpnRouteLeaking=%v, c.FabricData.EnableVrfVpnRouteLeaking=%v", *v.FabricData.EnableVrfVpnRouteLeaking, *c.FabricData.EnableVrfVpnRouteLeaking)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.EnableVrfVpnRouteLeaking != nil {
			log.Printf("v.FabricData.EnableVrfVpnRouteLeaking=%v", *v.FabricData.EnableVrfVpnRouteLeaking)
		} else if c.FabricData.EnableVrfVpnRouteLeaking != nil {
			log.Printf("c.FabricData.EnableVrfVpnRouteLeaking=%v", *c.FabricData.EnableVrfVpnRouteLeaking)
		}
	}

	if v.FabricData.BgpBestPathRelax != nil && c.FabricData.BgpBestPathRelax != nil {
		if *v.FabricData.BgpBestPathRelax != *c.FabricData.BgpBestPathRelax {
			log.Printf("v.FabricData.BgpBestPathRelax=%v, c.FabricData.BgpBestPathRelax=%v", *v.FabricData.BgpBestPathRelax, *c.FabricData.BgpBestPathRelax)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpBestPathRelax != nil {
			log.Printf("v.FabricData.BgpBestPathRelax=%v", *v.FabricData.BgpBestPathRelax)
		} else if c.FabricData.BgpBestPathRelax != nil {
			log.Printf("c.FabricData.BgpBestPathRelax=%v", *c.FabricData.BgpBestPathRelax)
		}
	}

	if v.FabricData.BgpLogNeighborChange != nil && c.FabricData.BgpLogNeighborChange != nil {
		if *v.FabricData.BgpLogNeighborChange != *c.FabricData.BgpLogNeighborChange {
			log.Printf("v.FabricData.BgpLogNeighborChange=%v, c.FabricData.BgpLogNeighborChange=%v", *v.FabricData.BgpLogNeighborChange, *c.FabricData.BgpLogNeighborChange)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpLogNeighborChange != nil {
			log.Printf("v.FabricData.BgpLogNeighborChange=%v", *v.FabricData.BgpLogNeighborChange)
		} else if c.FabricData.BgpLogNeighborChange != nil {
			log.Printf("c.FabricData.BgpLogNeighborChange=%v", *c.FabricData.BgpLogNeighborChange)
		}
	}

	if v.FabricData.BgpAllowAsIn != nil && c.FabricData.BgpAllowAsIn != nil {
		if *v.FabricData.BgpAllowAsIn != *c.FabricData.BgpAllowAsIn {
			log.Printf("v.FabricData.BgpAllowAsIn=%v, c.FabricData.BgpAllowAsIn=%v", *v.FabricData.BgpAllowAsIn, *c.FabricData.BgpAllowAsIn)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpAllowAsIn != nil {
			log.Printf("v.FabricData.BgpAllowAsIn=%v", *v.FabricData.BgpAllowAsIn)
		} else if c.FabricData.BgpAllowAsIn != nil {
			log.Printf("c.FabricData.BgpAllowAsIn=%v", *c.FabricData.BgpAllowAsIn)
		}
	}

	if v.FabricData.BgpAllowAsInNum != nil && c.FabricData.BgpAllowAsInNum != nil {
		if *v.FabricData.BgpAllowAsInNum != *c.FabricData.BgpAllowAsInNum {
			log.Printf("v.FabricData.BgpAllowAsInNum=%v, c.FabricData.BgpAllowAsInNum=%v", *v.FabricData.BgpAllowAsInNum, *c.FabricData.BgpAllowAsInNum)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpAllowAsInNum != nil {
			log.Printf("v.FabricData.BgpAllowAsInNum=%v", *v.FabricData.BgpAllowAsInNum)
			return RequiresUpdate
		} else if c.FabricData.BgpAllowAsInNum != nil {
			log.Printf("c.FabricData.BgpAllowAsInNum=%v", *c.FabricData.BgpAllowAsInNum)
			return RequiresUpdate
		}
	}

	if v.FabricData.BgpAsOverride != nil && c.FabricData.BgpAsOverride != nil {
		if *v.FabricData.BgpAsOverride != *c.FabricData.BgpAsOverride {
			log.Printf("v.FabricData.BgpAsOverride=%v, c.FabricData.BgpAsOverride=%v", *v.FabricData.BgpAsOverride, *c.FabricData.BgpAsOverride)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpAsOverride != nil {
			log.Printf("v.FabricData.BgpAsOverride=%v", *v.FabricData.BgpAsOverride)
		} else if c.FabricData.BgpAsOverride != nil {
			log.Printf("c.FabricData.BgpAsOverride=%v", *c.FabricData.BgpAsOverride)
		}
	}

	if v.FabricData.BgpDisablePeerAsCheck != nil && c.FabricData.BgpDisablePeerAsCheck != nil {
		if *v.FabricData.BgpDisablePeerAsCheck != *c.FabricData.BgpDisablePeerAsCheck {
			log.Printf("v.FabricData.BgpDisablePeerAsCheck=%v, c.FabricData.BgpDisablePeerAsCheck=%v", *v.FabricData.BgpDisablePeerAsCheck, *c.FabricData.BgpDisablePeerAsCheck)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpDisablePeerAsCheck != nil {
			log.Printf("v.FabricData.BgpDisablePeerAsCheck=%v", *v.FabricData.BgpDisablePeerAsCheck)
		} else if c.FabricData.BgpDisablePeerAsCheck != nil {
			log.Printf("c.FabricData.BgpDisablePeerAsCheck=%v", *c.FabricData.BgpDisablePeerAsCheck)
		}
	}

	if v.FabricData.BgpSoftReconfigAlways != nil && c.FabricData.BgpSoftReconfigAlways != nil {
		if *v.FabricData.BgpSoftReconfigAlways != *c.FabricData.BgpSoftReconfigAlways {
			log.Printf("v.FabricData.BgpSoftReconfigAlways=%v, c.FabricData.BgpSoftReconfigAlways=%v", *v.FabricData.BgpSoftReconfigAlways, *c.FabricData.BgpSoftReconfigAlways)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.BgpSoftReconfigAlways != nil {
			log.Printf("v.FabricData.BgpSoftReconfigAlways=%v", *v.FabricData.BgpSoftReconfigAlways)
		} else if c.FabricData.BgpSoftReconfigAlways != nil {
			log.Printf("c.FabricData.BgpSoftReconfigAlways=%v", *c.FabricData.BgpSoftReconfigAlways)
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
			log.Printf("v.FabricData.BgpPasswordType=%v, c.FabricData.BgpPasswordType=%v", v.FabricData.BgpPasswordType, c.FabricData.BgpPasswordType)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.FabricData.BgpPasswordType=%v, c.FabricData.BgpPasswordType=%v", v.FabricData.BgpPasswordType, c.FabricData.BgpPasswordType)
	}

	if v.FabricData.Netflow != nil && c.FabricData.Netflow != nil {
		if *v.FabricData.Netflow != *c.FabricData.Netflow {
			log.Printf("v.FabricData.Netflow=%v, c.FabricData.Netflow=%v", *v.FabricData.Netflow, *c.FabricData.Netflow)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.Netflow != nil {
			log.Printf("v.FabricData.Netflow=%v", *v.FabricData.Netflow)
		} else if c.FabricData.Netflow != nil {
			log.Printf("c.FabricData.Netflow=%v", *c.FabricData.Netflow)
		}
	}
	if v.FabricData.NetflowMonitor != "" {
		if v.FabricData.NetflowMonitor != c.FabricData.NetflowMonitor {
			log.Printf("v.FabricData.NetflowMonitor=%v, c.FabricData.NetflowMonitor=%v", v.FabricData.NetflowMonitor, c.FabricData.NetflowMonitor)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.FabricData.NetflowMonitor=%v, c.FabricData.NetflowMonitor=%v", v.FabricData.NetflowMonitor, c.FabricData.NetflowMonitor)
	}

	if v.FabricData.TrmData.Trm != nil && c.FabricData.TrmData.Trm != nil {
		if *v.FabricData.TrmData.Trm != *c.FabricData.TrmData.Trm {
			log.Printf("v.FabricData.TrmData.Trm=%v, c.FabricData.TrmData.Trm=%v", *v.FabricData.TrmData.Trm, *c.FabricData.TrmData.Trm)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.Trm != nil {
			log.Printf("v.FabricData.TrmData.Trm=%v", *v.FabricData.TrmData.Trm)
		} else if c.FabricData.TrmData.Trm != nil {
			log.Printf("c.FabricData.TrmData.Trm=%v", *c.FabricData.TrmData.Trm)
		}
	}

	if v.FabricData.TrmData.NoRp != nil && c.FabricData.TrmData.NoRp != nil {
		if *v.FabricData.TrmData.NoRp != *c.FabricData.TrmData.NoRp {
			log.Printf("v.FabricData.TrmData.NoRp=%v, c.FabricData.TrmData.NoRp=%v", *v.FabricData.TrmData.NoRp, *c.FabricData.TrmData.NoRp)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.NoRp != nil {
			log.Printf("v.FabricData.TrmData.NoRp=%v", *v.FabricData.TrmData.NoRp)
		} else if c.FabricData.TrmData.NoRp != nil {
			log.Printf("c.FabricData.TrmData.NoRp=%v", *c.FabricData.TrmData.NoRp)
		}
	}

	if v.FabricData.TrmData.RpExternal != nil && c.FabricData.TrmData.RpExternal != nil {
		if *v.FabricData.TrmData.RpExternal != *c.FabricData.TrmData.RpExternal {
			log.Printf("v.FabricData.TrmData.RpExternal=%v, c.FabricData.TrmData.RpExternal=%v", *v.FabricData.TrmData.RpExternal, *c.FabricData.TrmData.RpExternal)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.RpExternal != nil {
			log.Printf("v.FabricData.TrmData.RpExternal=%v", *v.FabricData.TrmData.RpExternal)
		} else if c.FabricData.TrmData.RpExternal != nil {
			log.Printf("c.FabricData.TrmData.RpExternal=%v", *c.FabricData.TrmData.RpExternal)
		}
	}
	if v.FabricData.TrmData.RpAddress != "" {
		if v.FabricData.TrmData.RpAddress != c.FabricData.TrmData.RpAddress {
			log.Printf("v.FabricData.TrmData.RpAddress=%v, c.FabricData.TrmData.RpAddress=%v", v.FabricData.TrmData.RpAddress, c.FabricData.TrmData.RpAddress)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.FabricData.TrmData.RpAddress=%v, c.FabricData.TrmData.RpAddress=%v", v.FabricData.TrmData.RpAddress, c.FabricData.TrmData.RpAddress)
	}

	if v.FabricData.TrmData.RpLoopbackId != nil && c.FabricData.TrmData.RpLoopbackId != nil {
		if *v.FabricData.TrmData.RpLoopbackId != *c.FabricData.TrmData.RpLoopbackId {
			log.Printf("v.FabricData.TrmData.RpLoopbackId=%v, c.FabricData.TrmData.RpLoopbackId=%v", *v.FabricData.TrmData.RpLoopbackId, *c.FabricData.TrmData.RpLoopbackId)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.RpLoopbackId != nil {
			log.Printf("v.FabricData.TrmData.RpLoopbackId=%v", *v.FabricData.TrmData.RpLoopbackId)
			return RequiresUpdate
		} else if c.FabricData.TrmData.RpLoopbackId != nil {
			log.Printf("c.FabricData.TrmData.RpLoopbackId=%v", *c.FabricData.TrmData.RpLoopbackId)
			return RequiresUpdate
		}
	}

	if v.FabricData.TrmData.UnderlayMulticastAddress != "" {
		if v.FabricData.TrmData.UnderlayMulticastAddress != c.FabricData.TrmData.UnderlayMulticastAddress {
			log.Printf("v.FabricData.TrmData.UnderlayMulticastAddress=%v, c.FabricData.TrmData.UnderlayMulticastAddress=%v", v.FabricData.TrmData.UnderlayMulticastAddress, c.FabricData.TrmData.UnderlayMulticastAddress)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.FabricData.TrmData.UnderlayMulticastAddress=%v, c.FabricData.TrmData.UnderlayMulticastAddress=%v", v.FabricData.TrmData.UnderlayMulticastAddress, c.FabricData.TrmData.UnderlayMulticastAddress)
	}
	if v.FabricData.TrmData.OverlayMulticastGroups != "" {
		if v.FabricData.TrmData.OverlayMulticastGroups != c.FabricData.TrmData.OverlayMulticastGroups {
			log.Printf("v.FabricData.TrmData.OverlayMulticastGroups=%v, c.FabricData.TrmData.OverlayMulticastGroups=%v", v.FabricData.TrmData.OverlayMulticastGroups, c.FabricData.TrmData.OverlayMulticastGroups)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.FabricData.TrmData.OverlayMulticastGroups=%v, c.FabricData.TrmData.OverlayMulticastGroups=%v", v.FabricData.TrmData.OverlayMulticastGroups, c.FabricData.TrmData.OverlayMulticastGroups)
	}

	if v.FabricData.TrmData.MvpnInterAs != nil && c.FabricData.TrmData.MvpnInterAs != nil {
		if *v.FabricData.TrmData.MvpnInterAs != *c.FabricData.TrmData.MvpnInterAs {
			log.Printf("v.FabricData.TrmData.MvpnInterAs=%v, c.FabricData.TrmData.MvpnInterAs=%v", *v.FabricData.TrmData.MvpnInterAs, *c.FabricData.TrmData.MvpnInterAs)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.MvpnInterAs != nil {
			log.Printf("v.FabricData.TrmData.MvpnInterAs=%v", *v.FabricData.TrmData.MvpnInterAs)
		} else if c.FabricData.TrmData.MvpnInterAs != nil {
			log.Printf("c.FabricData.TrmData.MvpnInterAs=%v", *c.FabricData.TrmData.MvpnInterAs)
		}
	}

	if v.FabricData.TrmData.Ipv6Trm != nil && c.FabricData.TrmData.Ipv6Trm != nil {
		if *v.FabricData.TrmData.Ipv6Trm != *c.FabricData.TrmData.Ipv6Trm {
			log.Printf("v.FabricData.TrmData.Ipv6Trm=%v, c.FabricData.TrmData.Ipv6Trm=%v", *v.FabricData.TrmData.Ipv6Trm, *c.FabricData.TrmData.Ipv6Trm)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.Ipv6Trm != nil {
			log.Printf("v.FabricData.TrmData.Ipv6Trm=%v", *v.FabricData.TrmData.Ipv6Trm)
		} else if c.FabricData.TrmData.Ipv6Trm != nil {
			log.Printf("c.FabricData.TrmData.Ipv6Trm=%v", *c.FabricData.TrmData.Ipv6Trm)
		}
	}

	if v.FabricData.TrmData.Ipv6NoRp != nil && c.FabricData.TrmData.Ipv6NoRp != nil {
		if *v.FabricData.TrmData.Ipv6NoRp != *c.FabricData.TrmData.Ipv6NoRp {
			log.Printf("v.FabricData.TrmData.Ipv6NoRp=%v, c.FabricData.TrmData.Ipv6NoRp=%v", *v.FabricData.TrmData.Ipv6NoRp, *c.FabricData.TrmData.Ipv6NoRp)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.Ipv6NoRp != nil {
			log.Printf("v.FabricData.TrmData.Ipv6NoRp=%v", *v.FabricData.TrmData.Ipv6NoRp)
		} else if c.FabricData.TrmData.Ipv6NoRp != nil {
			log.Printf("c.FabricData.TrmData.Ipv6NoRp=%v", *c.FabricData.TrmData.Ipv6NoRp)
		}
	}

	if v.FabricData.TrmData.Ipv6RpExternal != nil && c.FabricData.TrmData.Ipv6RpExternal != nil {
		if *v.FabricData.TrmData.Ipv6RpExternal != *c.FabricData.TrmData.Ipv6RpExternal {
			log.Printf("v.FabricData.TrmData.Ipv6RpExternal=%v, c.FabricData.TrmData.Ipv6RpExternal=%v", *v.FabricData.TrmData.Ipv6RpExternal, *c.FabricData.TrmData.Ipv6RpExternal)
			return RequiresUpdate
		}
	} else {
		if v.FabricData.TrmData.Ipv6RpExternal != nil {
			log.Printf("v.FabricData.TrmData.Ipv6RpExternal=%v", *v.FabricData.TrmData.Ipv6RpExternal)
		} else if c.FabricData.TrmData.Ipv6RpExternal != nil {
			log.Printf("c.FabricData.TrmData.Ipv6RpExternal=%v", *c.FabricData.TrmData.Ipv6RpExternal)
		}
	}
	if v.FabricData.TrmData.Ipv6RpAddress != "" {
		if v.FabricData.TrmData.Ipv6RpAddress != c.FabricData.TrmData.Ipv6RpAddress {
			log.Printf("v.FabricData.TrmData.Ipv6RpAddress=%v, c.FabricData.TrmData.Ipv6RpAddress=%v", v.FabricData.TrmData.Ipv6RpAddress, c.FabricData.TrmData.Ipv6RpAddress)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.FabricData.TrmData.Ipv6RpAddress=%v, c.FabricData.TrmData.Ipv6RpAddress=%v", v.FabricData.TrmData.Ipv6RpAddress, c.FabricData.TrmData.Ipv6RpAddress)
	}
	if v.FabricData.TrmData.Ipv6OverlayMulticastGroup != "" {
		if v.FabricData.TrmData.Ipv6OverlayMulticastGroup != c.FabricData.TrmData.Ipv6OverlayMulticastGroup {
			log.Printf("v.FabricData.TrmData.Ipv6OverlayMulticastGroup=%v, c.FabricData.TrmData.Ipv6OverlayMulticastGroup=%v", v.FabricData.TrmData.Ipv6OverlayMulticastGroup, c.FabricData.TrmData.Ipv6OverlayMulticastGroup)
			return RequiresUpdate
		}
	} else {
		log.Printf("Skipping - v.FabricData.TrmData.Ipv6OverlayMulticastGroup=%v, c.FabricData.TrmData.Ipv6OverlayMulticastGroup=%v", v.FabricData.TrmData.Ipv6OverlayMulticastGroup, c.FabricData.TrmData.Ipv6OverlayMulticastGroup)
	}
	if v.DeployAttachments != c.DeployAttachments {
		log.Printf("v.DeployAttachments=%v, c.DeployAttachments=%v", v.DeployAttachments, c.DeployAttachments)
		cf = true
	}

	if cf {
		return ControlFlagUpdate
	}
	return ValuesDeeplyEqual
}

func (v *NDFCAttachmentsValue) CreatePlan(c NDFCAttachmentsValue, cf *bool) int {
	action := ActionNone

	if v.FreeformConfig != c.FreeformConfig {
		log.Printf("FreeformConfig-Update: v.FreeformConfig=%v, c.FreeformConfig=%v", v.FreeformConfig, c.FreeformConfig)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.InstanceValues.LoopbackId != nil && c.InstanceValues.LoopbackId != nil {
		if *v.InstanceValues.LoopbackId != *c.InstanceValues.LoopbackId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.InstanceValues.LoopbackId=%v, c.InstanceValues.LoopbackId=%v", *v.InstanceValues.LoopbackId, *c.InstanceValues.LoopbackId)
		}
	} else if v.InstanceValues.LoopbackId != nil {
		log.Printf("Update: v.InstanceValues.LoopbackId=%v, c.InstanceValues.LoopbackId=nil", *v.InstanceValues.LoopbackId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.InstanceValues.LoopbackId != nil {
		v.InstanceValues.LoopbackId = new(int64)
		log.Printf("Copy from state: v.InstanceValues.LoopbackId=nil, c.InstanceValues.LoopbackId=%v", *c.InstanceValues.LoopbackId)
		*v.InstanceValues.LoopbackId = *c.InstanceValues.LoopbackId
	}

	if v.InstanceValues.LoopbackIpv4 != c.InstanceValues.LoopbackIpv4 {
		log.Printf("Update: v.InstanceValues.LoopbackIpv4=%v, c.InstanceValues.LoopbackIpv4=%v", v.InstanceValues.LoopbackIpv4, c.InstanceValues.LoopbackIpv4)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.InstanceValues.LoopbackIpv6 != c.InstanceValues.LoopbackIpv6 {
		log.Printf("Update: v.InstanceValues.LoopbackIpv6=%v, c.InstanceValues.LoopbackIpv6=%v", v.InstanceValues.LoopbackIpv6, c.InstanceValues.LoopbackIpv6)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.InstanceValues.EnableVrfVpnRouteLeaking != nil && c.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		if *v.InstanceValues.EnableVrfVpnRouteLeaking != *c.InstanceValues.EnableVrfVpnRouteLeaking {
			log.Printf("Update: v.InstanceValues.EnableVrfVpnRouteLeaking=%v, c.InstanceValues.EnableVrfVpnRouteLeaking=%v", *v.InstanceValues.EnableVrfVpnRouteLeaking, *c.InstanceValues.EnableVrfVpnRouteLeaking)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		log.Printf("Update: v.InstanceValues.EnableVrfVpnRouteLeaking=%v, c.nil", *v.InstanceValues.EnableVrfVpnRouteLeaking)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		log.Printf("Copy from state: v.nil, c.InstanceValues.EnableVrfVpnRouteLeaking=%v", *c.InstanceValues.EnableVrfVpnRouteLeaking)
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
			log.Printf("Update:: v.VrfId=%v, c.VrfId=%v", *v.VrfId, *c.VrfId)
		}
	} else if v.VrfId != nil {
		log.Printf("Update: v.VrfId=%v, c.VrfId=nil", *v.VrfId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.VrfId != nil {
		v.VrfId = new(int64)
		log.Printf("Copy from state: v.VrfId=nil, c.VrfId=%v", *c.VrfId)
		*v.VrfId = *c.VrfId
	}
	if v.CoreData.RouteDistinguisherId != nil && c.CoreData.RouteDistinguisherId != nil {
		if *v.CoreData.RouteDistinguisherId != *c.CoreData.RouteDistinguisherId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.CoreData.RouteDistinguisherId=%v, c.CoreData.RouteDistinguisherId=%v", *v.CoreData.RouteDistinguisherId, *c.CoreData.RouteDistinguisherId)
		}
	} else if v.CoreData.RouteDistinguisherId != nil {
		log.Printf("Update: v.CoreData.RouteDistinguisherId=%v, c.CoreData.RouteDistinguisherId=nil", *v.CoreData.RouteDistinguisherId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.RouteDistinguisherId != nil {
		v.CoreData.RouteDistinguisherId = new(int64)
		log.Printf("Copy from state: v.CoreData.RouteDistinguisherId=nil, c.CoreData.RouteDistinguisherId=%v", *c.CoreData.RouteDistinguisherId)
		*v.CoreData.RouteDistinguisherId = *c.CoreData.RouteDistinguisherId
	}

	if v.VlanId != nil && c.VlanId != nil {
		if *v.VlanId != *c.VlanId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update:: v.VlanId=%v, c.VlanId=%v", *v.VlanId, *c.VlanId)
		}
	} else if v.VlanId != nil {
		log.Printf("Update: v.VlanId=%v, c.VlanId=nil", *v.VlanId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.VlanId != nil {
		v.VlanId = new(int64)
		log.Printf("Copy from state: v.VlanId=nil, c.VlanId=%v", *c.VlanId)
		*v.VlanId = *c.VlanId
	}
	if v.CoreData.VlanName != c.CoreData.VlanName {
		log.Printf("Update: v.CoreData.VlanName=%v, c.CoreData.VlanName=%v", v.CoreData.VlanName, c.CoreData.VlanName)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.InterfaceDescription != c.CoreData.InterfaceDescription {
		log.Printf("Update: v.CoreData.InterfaceDescription=%v, c.CoreData.InterfaceDescription=%v", v.CoreData.InterfaceDescription, c.CoreData.InterfaceDescription)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.VrfDescription != c.CoreData.VrfDescription {
		log.Printf("Update: v.CoreData.VrfDescription=%v, c.CoreData.VrfDescription=%v", v.CoreData.VrfDescription, c.CoreData.VrfDescription)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.Mtu != nil && c.CoreData.Mtu != nil {
		if *v.CoreData.Mtu != *c.CoreData.Mtu {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.CoreData.Mtu=%v, c.CoreData.Mtu=%v", *v.CoreData.Mtu, *c.CoreData.Mtu)
		}
	} else if v.CoreData.Mtu != nil {
		log.Printf("Update: v.CoreData.Mtu=%v, c.CoreData.Mtu=nil", *v.CoreData.Mtu)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.Mtu != nil {
		v.CoreData.Mtu = new(int64)
		log.Printf("Copy from state: v.CoreData.Mtu=nil, c.CoreData.Mtu=%v", *c.CoreData.Mtu)
		*v.CoreData.Mtu = *c.CoreData.Mtu
	}

	if v.FabricData.L3vniWithoutVlan != nil && c.FabricData.L3vniWithoutVlan != nil {
		if *v.FabricData.L3vniWithoutVlan != *c.FabricData.L3vniWithoutVlan {
			log.Printf("Update: v.FabricData.L3vniWithoutVlan=%v, c.FabricData.L3vniWithoutVlan=%v", *v.FabricData.L3vniWithoutVlan, *c.FabricData.L3vniWithoutVlan)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.L3vniWithoutVlan != nil {
		log.Printf("Update: v.FabricData.L3vniWithoutVlan=%v, c.nil", *v.FabricData.L3vniWithoutVlan)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.L3vniWithoutVlan != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.L3vniWithoutVlan=%v", *c.FabricData.L3vniWithoutVlan)
		v.FabricData.L3vniWithoutVlan = new(bool)
		*v.FabricData.L3vniWithoutVlan = *c.FabricData.L3vniWithoutVlan
	}

	if v.CoreData.LoopbackRoutingTag != nil && c.CoreData.LoopbackRoutingTag != nil {
		if *v.CoreData.LoopbackRoutingTag != *c.CoreData.LoopbackRoutingTag {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.CoreData.LoopbackRoutingTag=%v, c.CoreData.LoopbackRoutingTag=%v", *v.CoreData.LoopbackRoutingTag, *c.CoreData.LoopbackRoutingTag)
		}
	} else if v.CoreData.LoopbackRoutingTag != nil {
		log.Printf("Update: v.CoreData.LoopbackRoutingTag=%v, c.CoreData.LoopbackRoutingTag=nil", *v.CoreData.LoopbackRoutingTag)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.LoopbackRoutingTag != nil {
		v.CoreData.LoopbackRoutingTag = new(int64)
		log.Printf("Copy from state: v.CoreData.LoopbackRoutingTag=nil, c.CoreData.LoopbackRoutingTag=%v", *c.CoreData.LoopbackRoutingTag)
		*v.CoreData.LoopbackRoutingTag = *c.CoreData.LoopbackRoutingTag
	}

	if v.CoreData.RedistributeDirectRouteMap != c.CoreData.RedistributeDirectRouteMap {
		log.Printf("Update: v.CoreData.RedistributeDirectRouteMap=%v, c.CoreData.RedistributeDirectRouteMap=%v", v.CoreData.RedistributeDirectRouteMap, c.CoreData.RedistributeDirectRouteMap)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.Ipv6RedistributeDirectRouteMap != c.CoreData.Ipv6RedistributeDirectRouteMap {
		log.Printf("Update: v.CoreData.Ipv6RedistributeDirectRouteMap=%v, c.CoreData.Ipv6RedistributeDirectRouteMap=%v", v.CoreData.Ipv6RedistributeDirectRouteMap, c.CoreData.Ipv6RedistributeDirectRouteMap)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.CoreData.MaxBgpPaths != nil && c.CoreData.MaxBgpPaths != nil {
		if *v.CoreData.MaxBgpPaths != *c.CoreData.MaxBgpPaths {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.CoreData.MaxBgpPaths=%v, c.CoreData.MaxBgpPaths=%v", *v.CoreData.MaxBgpPaths, *c.CoreData.MaxBgpPaths)
		}
	} else if v.CoreData.MaxBgpPaths != nil {
		log.Printf("Update: v.CoreData.MaxBgpPaths=%v, c.CoreData.MaxBgpPaths=nil", *v.CoreData.MaxBgpPaths)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.MaxBgpPaths != nil {
		v.CoreData.MaxBgpPaths = new(int64)
		log.Printf("Copy from state: v.CoreData.MaxBgpPaths=nil, c.CoreData.MaxBgpPaths=%v", *c.CoreData.MaxBgpPaths)
		*v.CoreData.MaxBgpPaths = *c.CoreData.MaxBgpPaths
	}

	if v.CoreData.MaxIbgpPaths != nil && c.CoreData.MaxIbgpPaths != nil {
		if *v.CoreData.MaxIbgpPaths != *c.CoreData.MaxIbgpPaths {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.CoreData.MaxIbgpPaths=%v, c.CoreData.MaxIbgpPaths=%v", *v.CoreData.MaxIbgpPaths, *c.CoreData.MaxIbgpPaths)
		}
	} else if v.CoreData.MaxIbgpPaths != nil {
		log.Printf("Update: v.CoreData.MaxIbgpPaths=%v, c.CoreData.MaxIbgpPaths=nil", *v.CoreData.MaxIbgpPaths)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.MaxIbgpPaths != nil {
		v.CoreData.MaxIbgpPaths = new(int64)
		log.Printf("Copy from state: v.CoreData.MaxIbgpPaths=nil, c.CoreData.MaxIbgpPaths=%v", *c.CoreData.MaxIbgpPaths)
		*v.CoreData.MaxIbgpPaths = *c.CoreData.MaxIbgpPaths
	}

	if v.CoreData.Ipv6LinkLocal != nil && c.CoreData.Ipv6LinkLocal != nil {
		if *v.CoreData.Ipv6LinkLocal != *c.CoreData.Ipv6LinkLocal {
			log.Printf("Update: v.CoreData.Ipv6LinkLocal=%v, c.CoreData.Ipv6LinkLocal=%v", *v.CoreData.Ipv6LinkLocal, *c.CoreData.Ipv6LinkLocal)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.CoreData.Ipv6LinkLocal != nil {
		log.Printf("Update: v.CoreData.Ipv6LinkLocal=%v, c.nil", *v.CoreData.Ipv6LinkLocal)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.Ipv6LinkLocal != nil {
		log.Printf("Copy from state: v.nil, c.CoreData.Ipv6LinkLocal=%v", *c.CoreData.Ipv6LinkLocal)
		v.CoreData.Ipv6LinkLocal = new(bool)
		*v.CoreData.Ipv6LinkLocal = *c.CoreData.Ipv6LinkLocal
	}

	if v.CoreData.DisableRtAuto != nil && c.CoreData.DisableRtAuto != nil {
		if *v.CoreData.DisableRtAuto != *c.CoreData.DisableRtAuto {
			log.Printf("Update: v.CoreData.DisableRtAuto=%v, c.CoreData.DisableRtAuto=%v", *v.CoreData.DisableRtAuto, *c.CoreData.DisableRtAuto)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.CoreData.DisableRtAuto != nil {
		log.Printf("Update: v.CoreData.DisableRtAuto=%v, c.nil", *v.CoreData.DisableRtAuto)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.CoreData.DisableRtAuto != nil {
		log.Printf("Copy from state: v.nil, c.CoreData.DisableRtAuto=%v", *c.CoreData.DisableRtAuto)
		v.CoreData.DisableRtAuto = new(bool)
		*v.CoreData.DisableRtAuto = *c.CoreData.DisableRtAuto
	}

	if v.FabricData.AdvertiseHostRoutes != nil && c.FabricData.AdvertiseHostRoutes != nil {
		if *v.FabricData.AdvertiseHostRoutes != *c.FabricData.AdvertiseHostRoutes {
			log.Printf("Update: v.FabricData.AdvertiseHostRoutes=%v, c.FabricData.AdvertiseHostRoutes=%v", *v.FabricData.AdvertiseHostRoutes, *c.FabricData.AdvertiseHostRoutes)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.AdvertiseHostRoutes != nil {
		log.Printf("Update: v.FabricData.AdvertiseHostRoutes=%v, c.nil", *v.FabricData.AdvertiseHostRoutes)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.AdvertiseHostRoutes != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.AdvertiseHostRoutes=%v", *c.FabricData.AdvertiseHostRoutes)
		v.FabricData.AdvertiseHostRoutes = new(bool)
		*v.FabricData.AdvertiseHostRoutes = *c.FabricData.AdvertiseHostRoutes
	}

	if v.FabricData.AdvertiseDefaultRoute != nil && c.FabricData.AdvertiseDefaultRoute != nil {
		if *v.FabricData.AdvertiseDefaultRoute != *c.FabricData.AdvertiseDefaultRoute {
			log.Printf("Update: v.FabricData.AdvertiseDefaultRoute=%v, c.FabricData.AdvertiseDefaultRoute=%v", *v.FabricData.AdvertiseDefaultRoute, *c.FabricData.AdvertiseDefaultRoute)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.AdvertiseDefaultRoute != nil {
		log.Printf("Update: v.FabricData.AdvertiseDefaultRoute=%v, c.nil", *v.FabricData.AdvertiseDefaultRoute)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.AdvertiseDefaultRoute != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.AdvertiseDefaultRoute=%v", *c.FabricData.AdvertiseDefaultRoute)
		v.FabricData.AdvertiseDefaultRoute = new(bool)
		*v.FabricData.AdvertiseDefaultRoute = *c.FabricData.AdvertiseDefaultRoute
	}

	if v.FabricData.ConfigureStaticDefaultRoute != nil && c.FabricData.ConfigureStaticDefaultRoute != nil {
		if *v.FabricData.ConfigureStaticDefaultRoute != *c.FabricData.ConfigureStaticDefaultRoute {
			log.Printf("Update: v.FabricData.ConfigureStaticDefaultRoute=%v, c.FabricData.ConfigureStaticDefaultRoute=%v", *v.FabricData.ConfigureStaticDefaultRoute, *c.FabricData.ConfigureStaticDefaultRoute)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.ConfigureStaticDefaultRoute != nil {
		log.Printf("Update: v.FabricData.ConfigureStaticDefaultRoute=%v, c.nil", *v.FabricData.ConfigureStaticDefaultRoute)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.ConfigureStaticDefaultRoute != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.ConfigureStaticDefaultRoute=%v", *c.FabricData.ConfigureStaticDefaultRoute)
		v.FabricData.ConfigureStaticDefaultRoute = new(bool)
		*v.FabricData.ConfigureStaticDefaultRoute = *c.FabricData.ConfigureStaticDefaultRoute
	}

	if v.FabricData.EnableVrfVpnRouteLeaking != nil && c.FabricData.EnableVrfVpnRouteLeaking != nil {
		if *v.FabricData.EnableVrfVpnRouteLeaking != *c.FabricData.EnableVrfVpnRouteLeaking {
			log.Printf("Update: v.FabricData.EnableVrfVpnRouteLeaking=%v, c.FabricData.EnableVrfVpnRouteLeaking=%v", *v.FabricData.EnableVrfVpnRouteLeaking, *c.FabricData.EnableVrfVpnRouteLeaking)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.EnableVrfVpnRouteLeaking != nil {
		log.Printf("Update: v.FabricData.EnableVrfVpnRouteLeaking=%v, c.nil", *v.FabricData.EnableVrfVpnRouteLeaking)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.EnableVrfVpnRouteLeaking != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.EnableVrfVpnRouteLeaking=%v", *c.FabricData.EnableVrfVpnRouteLeaking)
		v.FabricData.EnableVrfVpnRouteLeaking = new(bool)
		*v.FabricData.EnableVrfVpnRouteLeaking = *c.FabricData.EnableVrfVpnRouteLeaking
	}

	if v.FabricData.BgpBestPathRelax != nil && c.FabricData.BgpBestPathRelax != nil {
		if *v.FabricData.BgpBestPathRelax != *c.FabricData.BgpBestPathRelax {
			log.Printf("Update: v.FabricData.BgpBestPathRelax=%v, c.FabricData.BgpBestPathRelax=%v", *v.FabricData.BgpBestPathRelax, *c.FabricData.BgpBestPathRelax)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpBestPathRelax != nil {
		log.Printf("Update: v.FabricData.BgpBestPathRelax=%v, c.nil", *v.FabricData.BgpBestPathRelax)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpBestPathRelax != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.BgpBestPathRelax=%v", *c.FabricData.BgpBestPathRelax)
		v.FabricData.BgpBestPathRelax = new(bool)
		*v.FabricData.BgpBestPathRelax = *c.FabricData.BgpBestPathRelax
	}

	if v.FabricData.BgpLogNeighborChange != nil && c.FabricData.BgpLogNeighborChange != nil {
		if *v.FabricData.BgpLogNeighborChange != *c.FabricData.BgpLogNeighborChange {
			log.Printf("Update: v.FabricData.BgpLogNeighborChange=%v, c.FabricData.BgpLogNeighborChange=%v", *v.FabricData.BgpLogNeighborChange, *c.FabricData.BgpLogNeighborChange)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpLogNeighborChange != nil {
		log.Printf("Update: v.FabricData.BgpLogNeighborChange=%v, c.nil", *v.FabricData.BgpLogNeighborChange)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpLogNeighborChange != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.BgpLogNeighborChange=%v", *c.FabricData.BgpLogNeighborChange)
		v.FabricData.BgpLogNeighborChange = new(bool)
		*v.FabricData.BgpLogNeighborChange = *c.FabricData.BgpLogNeighborChange
	}

	if v.FabricData.BgpAllowAsIn != nil && c.FabricData.BgpAllowAsIn != nil {
		if *v.FabricData.BgpAllowAsIn != *c.FabricData.BgpAllowAsIn {
			log.Printf("Update: v.FabricData.BgpAllowAsIn=%v, c.FabricData.BgpAllowAsIn=%v", *v.FabricData.BgpAllowAsIn, *c.FabricData.BgpAllowAsIn)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpAllowAsIn != nil {
		log.Printf("Update: v.FabricData.BgpAllowAsIn=%v, c.nil", *v.FabricData.BgpAllowAsIn)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpAllowAsIn != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.BgpAllowAsIn=%v", *c.FabricData.BgpAllowAsIn)
		v.FabricData.BgpAllowAsIn = new(bool)
		*v.FabricData.BgpAllowAsIn = *c.FabricData.BgpAllowAsIn
	}

	if v.FabricData.BgpAllowAsInNum != nil && c.FabricData.BgpAllowAsInNum != nil {
		if *v.FabricData.BgpAllowAsInNum != *c.FabricData.BgpAllowAsInNum {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.FabricData.BgpAllowAsInNum=%v, c.FabricData.BgpAllowAsInNum=%v", *v.FabricData.BgpAllowAsInNum, *c.FabricData.BgpAllowAsInNum)
		}
	} else if v.FabricData.BgpAllowAsInNum != nil {
		log.Printf("Update: v.FabricData.BgpAllowAsInNum=%v, c.FabricData.BgpAllowAsInNum=nil", *v.FabricData.BgpAllowAsInNum)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpAllowAsInNum != nil {
		v.FabricData.BgpAllowAsInNum = new(int64)
		log.Printf("Copy from state: v.FabricData.BgpAllowAsInNum=nil, c.FabricData.BgpAllowAsInNum=%v", *c.FabricData.BgpAllowAsInNum)
		*v.FabricData.BgpAllowAsInNum = *c.FabricData.BgpAllowAsInNum
	}

	if v.FabricData.BgpAsOverride != nil && c.FabricData.BgpAsOverride != nil {
		if *v.FabricData.BgpAsOverride != *c.FabricData.BgpAsOverride {
			log.Printf("Update: v.FabricData.BgpAsOverride=%v, c.FabricData.BgpAsOverride=%v", *v.FabricData.BgpAsOverride, *c.FabricData.BgpAsOverride)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpAsOverride != nil {
		log.Printf("Update: v.FabricData.BgpAsOverride=%v, c.nil", *v.FabricData.BgpAsOverride)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpAsOverride != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.BgpAsOverride=%v", *c.FabricData.BgpAsOverride)
		v.FabricData.BgpAsOverride = new(bool)
		*v.FabricData.BgpAsOverride = *c.FabricData.BgpAsOverride
	}

	if v.FabricData.BgpDisablePeerAsCheck != nil && c.FabricData.BgpDisablePeerAsCheck != nil {
		if *v.FabricData.BgpDisablePeerAsCheck != *c.FabricData.BgpDisablePeerAsCheck {
			log.Printf("Update: v.FabricData.BgpDisablePeerAsCheck=%v, c.FabricData.BgpDisablePeerAsCheck=%v", *v.FabricData.BgpDisablePeerAsCheck, *c.FabricData.BgpDisablePeerAsCheck)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpDisablePeerAsCheck != nil {
		log.Printf("Update: v.FabricData.BgpDisablePeerAsCheck=%v, c.nil", *v.FabricData.BgpDisablePeerAsCheck)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpDisablePeerAsCheck != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.BgpDisablePeerAsCheck=%v", *c.FabricData.BgpDisablePeerAsCheck)
		v.FabricData.BgpDisablePeerAsCheck = new(bool)
		*v.FabricData.BgpDisablePeerAsCheck = *c.FabricData.BgpDisablePeerAsCheck
	}

	if v.FabricData.BgpSoftReconfigAlways != nil && c.FabricData.BgpSoftReconfigAlways != nil {
		if *v.FabricData.BgpSoftReconfigAlways != *c.FabricData.BgpSoftReconfigAlways {
			log.Printf("Update: v.FabricData.BgpSoftReconfigAlways=%v, c.FabricData.BgpSoftReconfigAlways=%v", *v.FabricData.BgpSoftReconfigAlways, *c.FabricData.BgpSoftReconfigAlways)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.BgpSoftReconfigAlways != nil {
		log.Printf("Update: v.FabricData.BgpSoftReconfigAlways=%v, c.nil", *v.FabricData.BgpSoftReconfigAlways)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.BgpSoftReconfigAlways != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.BgpSoftReconfigAlways=%v", *c.FabricData.BgpSoftReconfigAlways)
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
		log.Printf("Update: v.FabricData.BgpPasswordType=%v, c.FabricData.BgpPasswordType=%v", v.FabricData.BgpPasswordType, c.FabricData.BgpPasswordType)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.Netflow != nil && c.FabricData.Netflow != nil {
		if *v.FabricData.Netflow != *c.FabricData.Netflow {
			log.Printf("Update: v.FabricData.Netflow=%v, c.FabricData.Netflow=%v", *v.FabricData.Netflow, *c.FabricData.Netflow)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.Netflow != nil {
		log.Printf("Update: v.FabricData.Netflow=%v, c.nil", *v.FabricData.Netflow)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.Netflow != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.Netflow=%v", *c.FabricData.Netflow)
		v.FabricData.Netflow = new(bool)
		*v.FabricData.Netflow = *c.FabricData.Netflow
	}

	if v.FabricData.NetflowMonitor != c.FabricData.NetflowMonitor {
		log.Printf("Update: v.FabricData.NetflowMonitor=%v, c.FabricData.NetflowMonitor=%v", v.FabricData.NetflowMonitor, c.FabricData.NetflowMonitor)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.Trm != nil && c.FabricData.TrmData.Trm != nil {
		if *v.FabricData.TrmData.Trm != *c.FabricData.TrmData.Trm {
			log.Printf("Update: v.FabricData.TrmData.Trm=%v, c.FabricData.TrmData.Trm=%v", *v.FabricData.TrmData.Trm, *c.FabricData.TrmData.Trm)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.Trm != nil {
		log.Printf("Update: v.FabricData.TrmData.Trm=%v, c.nil", *v.FabricData.TrmData.Trm)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.Trm != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.TrmData.Trm=%v", *c.FabricData.TrmData.Trm)
		v.FabricData.TrmData.Trm = new(bool)
		*v.FabricData.TrmData.Trm = *c.FabricData.TrmData.Trm
	}

	if v.FabricData.TrmData.NoRp != nil && c.FabricData.TrmData.NoRp != nil {
		if *v.FabricData.TrmData.NoRp != *c.FabricData.TrmData.NoRp {
			log.Printf("Update: v.FabricData.TrmData.NoRp=%v, c.FabricData.TrmData.NoRp=%v", *v.FabricData.TrmData.NoRp, *c.FabricData.TrmData.NoRp)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.NoRp != nil {
		log.Printf("Update: v.FabricData.TrmData.NoRp=%v, c.nil", *v.FabricData.TrmData.NoRp)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.NoRp != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.TrmData.NoRp=%v", *c.FabricData.TrmData.NoRp)
		v.FabricData.TrmData.NoRp = new(bool)
		*v.FabricData.TrmData.NoRp = *c.FabricData.TrmData.NoRp
	}

	if v.FabricData.TrmData.RpExternal != nil && c.FabricData.TrmData.RpExternal != nil {
		if *v.FabricData.TrmData.RpExternal != *c.FabricData.TrmData.RpExternal {
			log.Printf("Update: v.FabricData.TrmData.RpExternal=%v, c.FabricData.TrmData.RpExternal=%v", *v.FabricData.TrmData.RpExternal, *c.FabricData.TrmData.RpExternal)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.RpExternal != nil {
		log.Printf("Update: v.FabricData.TrmData.RpExternal=%v, c.nil", *v.FabricData.TrmData.RpExternal)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.RpExternal != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.TrmData.RpExternal=%v", *c.FabricData.TrmData.RpExternal)
		v.FabricData.TrmData.RpExternal = new(bool)
		*v.FabricData.TrmData.RpExternal = *c.FabricData.TrmData.RpExternal
	}

	if v.FabricData.TrmData.RpAddress != c.FabricData.TrmData.RpAddress {
		log.Printf("Update: v.FabricData.TrmData.RpAddress=%v, c.FabricData.TrmData.RpAddress=%v", v.FabricData.TrmData.RpAddress, c.FabricData.TrmData.RpAddress)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.RpLoopbackId != nil && c.FabricData.TrmData.RpLoopbackId != nil {
		if *v.FabricData.TrmData.RpLoopbackId != *c.FabricData.TrmData.RpLoopbackId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.FabricData.TrmData.RpLoopbackId=%v, c.FabricData.TrmData.RpLoopbackId=%v", *v.FabricData.TrmData.RpLoopbackId, *c.FabricData.TrmData.RpLoopbackId)
		}
	} else if v.FabricData.TrmData.RpLoopbackId != nil {
		log.Printf("Update: v.FabricData.TrmData.RpLoopbackId=%v, c.FabricData.TrmData.RpLoopbackId=nil", *v.FabricData.TrmData.RpLoopbackId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.RpLoopbackId != nil {
		v.FabricData.TrmData.RpLoopbackId = new(int64)
		log.Printf("Copy from state: v.FabricData.TrmData.RpLoopbackId=nil, c.FabricData.TrmData.RpLoopbackId=%v", *c.FabricData.TrmData.RpLoopbackId)
		*v.FabricData.TrmData.RpLoopbackId = *c.FabricData.TrmData.RpLoopbackId
	}

	if v.FabricData.TrmData.UnderlayMulticastAddress != c.FabricData.TrmData.UnderlayMulticastAddress {
		log.Printf("Update: v.FabricData.TrmData.UnderlayMulticastAddress=%v, c.FabricData.TrmData.UnderlayMulticastAddress=%v", v.FabricData.TrmData.UnderlayMulticastAddress, c.FabricData.TrmData.UnderlayMulticastAddress)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.OverlayMulticastGroups != c.FabricData.TrmData.OverlayMulticastGroups {
		log.Printf("Update: v.FabricData.TrmData.OverlayMulticastGroups=%v, c.FabricData.TrmData.OverlayMulticastGroups=%v", v.FabricData.TrmData.OverlayMulticastGroups, c.FabricData.TrmData.OverlayMulticastGroups)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.MvpnInterAs != nil && c.FabricData.TrmData.MvpnInterAs != nil {
		if *v.FabricData.TrmData.MvpnInterAs != *c.FabricData.TrmData.MvpnInterAs {
			log.Printf("Update: v.FabricData.TrmData.MvpnInterAs=%v, c.FabricData.TrmData.MvpnInterAs=%v", *v.FabricData.TrmData.MvpnInterAs, *c.FabricData.TrmData.MvpnInterAs)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.MvpnInterAs != nil {
		log.Printf("Update: v.FabricData.TrmData.MvpnInterAs=%v, c.nil", *v.FabricData.TrmData.MvpnInterAs)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.MvpnInterAs != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.TrmData.MvpnInterAs=%v", *c.FabricData.TrmData.MvpnInterAs)
		v.FabricData.TrmData.MvpnInterAs = new(bool)
		*v.FabricData.TrmData.MvpnInterAs = *c.FabricData.TrmData.MvpnInterAs
	}

	if v.FabricData.TrmData.Ipv6Trm != nil && c.FabricData.TrmData.Ipv6Trm != nil {
		if *v.FabricData.TrmData.Ipv6Trm != *c.FabricData.TrmData.Ipv6Trm {
			log.Printf("Update: v.FabricData.TrmData.Ipv6Trm=%v, c.FabricData.TrmData.Ipv6Trm=%v", *v.FabricData.TrmData.Ipv6Trm, *c.FabricData.TrmData.Ipv6Trm)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.Ipv6Trm != nil {
		log.Printf("Update: v.FabricData.TrmData.Ipv6Trm=%v, c.nil", *v.FabricData.TrmData.Ipv6Trm)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.Ipv6Trm != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.TrmData.Ipv6Trm=%v", *c.FabricData.TrmData.Ipv6Trm)
		v.FabricData.TrmData.Ipv6Trm = new(bool)
		*v.FabricData.TrmData.Ipv6Trm = *c.FabricData.TrmData.Ipv6Trm
	}

	if v.FabricData.TrmData.Ipv6NoRp != nil && c.FabricData.TrmData.Ipv6NoRp != nil {
		if *v.FabricData.TrmData.Ipv6NoRp != *c.FabricData.TrmData.Ipv6NoRp {
			log.Printf("Update: v.FabricData.TrmData.Ipv6NoRp=%v, c.FabricData.TrmData.Ipv6NoRp=%v", *v.FabricData.TrmData.Ipv6NoRp, *c.FabricData.TrmData.Ipv6NoRp)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.Ipv6NoRp != nil {
		log.Printf("Update: v.FabricData.TrmData.Ipv6NoRp=%v, c.nil", *v.FabricData.TrmData.Ipv6NoRp)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.Ipv6NoRp != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.TrmData.Ipv6NoRp=%v", *c.FabricData.TrmData.Ipv6NoRp)
		v.FabricData.TrmData.Ipv6NoRp = new(bool)
		*v.FabricData.TrmData.Ipv6NoRp = *c.FabricData.TrmData.Ipv6NoRp
	}

	if v.FabricData.TrmData.Ipv6RpExternal != nil && c.FabricData.TrmData.Ipv6RpExternal != nil {
		if *v.FabricData.TrmData.Ipv6RpExternal != *c.FabricData.TrmData.Ipv6RpExternal {
			log.Printf("Update: v.FabricData.TrmData.Ipv6RpExternal=%v, c.FabricData.TrmData.Ipv6RpExternal=%v", *v.FabricData.TrmData.Ipv6RpExternal, *c.FabricData.TrmData.Ipv6RpExternal)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.FabricData.TrmData.Ipv6RpExternal != nil {
		log.Printf("Update: v.FabricData.TrmData.Ipv6RpExternal=%v, c.nil", *v.FabricData.TrmData.Ipv6RpExternal)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.FabricData.TrmData.Ipv6RpExternal != nil {
		log.Printf("Copy from state: v.nil, c.FabricData.TrmData.Ipv6RpExternal=%v", *c.FabricData.TrmData.Ipv6RpExternal)
		v.FabricData.TrmData.Ipv6RpExternal = new(bool)
		*v.FabricData.TrmData.Ipv6RpExternal = *c.FabricData.TrmData.Ipv6RpExternal
	}

	if v.FabricData.TrmData.Ipv6RpAddress != c.FabricData.TrmData.Ipv6RpAddress {
		log.Printf("Update: v.FabricData.TrmData.Ipv6RpAddress=%v, c.FabricData.TrmData.Ipv6RpAddress=%v", v.FabricData.TrmData.Ipv6RpAddress, c.FabricData.TrmData.Ipv6RpAddress)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.FabricData.TrmData.Ipv6OverlayMulticastGroup != c.FabricData.TrmData.Ipv6OverlayMulticastGroup {
		log.Printf("Update: v.FabricData.TrmData.Ipv6OverlayMulticastGroup=%v, c.FabricData.TrmData.Ipv6OverlayMulticastGroup=%v", v.FabricData.TrmData.Ipv6OverlayMulticastGroup, c.FabricData.TrmData.Ipv6OverlayMulticastGroup)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.DeployAttachments != c.DeployAttachments {
		log.Printf("DeployAttachments-Update: v.DeployAttachments=%v, c.DeployAttachments=%v", v.DeployAttachments, c.DeployAttachments)
		*cf = true
	}

	return action
}
