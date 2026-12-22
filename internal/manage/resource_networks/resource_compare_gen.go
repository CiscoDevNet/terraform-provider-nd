// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

// Code generated;  DO NOT EDIT.

package resource_networks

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

	if v.InstanceValues.SviEnabled != nil && c.InstanceValues.SviEnabled != nil {
		if *v.InstanceValues.SviEnabled != *c.InstanceValues.SviEnabled {
			log.Printf("v.InstanceValues.SviEnabled=%v, c.InstanceValues.SviEnabled=%v", *v.InstanceValues.SviEnabled, *c.InstanceValues.SviEnabled)
			return RequiresUpdate
		}
	} else {
		if v.InstanceValues.SviEnabled != nil {
			log.Printf("v.InstanceValues.SviEnabled=%v", *v.InstanceValues.SviEnabled)
			return RequiresUpdate
		} else if c.InstanceValues.SviEnabled != nil {
			log.Printf("c.InstanceValues.SviEnabled=%v", *c.InstanceValues.SviEnabled)
			return RequiresUpdate
		}
	}

	if len(v.SwitchPorts) != len(c.SwitchPorts) {
		log.Printf("len(v.SwitchPorts)=%d, len(c.SwitchPorts)=%d", len(v.SwitchPorts), len(c.SwitchPorts))
		return PortListUpdate
	}
	for i := range v.SwitchPorts {
		if v.SwitchPorts[i] != c.SwitchPorts[i] {
			log.Printf("v.SwitchPorts[%d]=%s, c.SwitchPorts[%d]=%s", i, v.SwitchPorts[i], i, c.SwitchPorts[i])
			return PortListUpdate
		}
	}

	if len(v.AccessPorts) != len(c.AccessPorts) {
		log.Printf("len(v.AccessPorts)=%d, len(c.AccessPorts)=%d", len(v.AccessPorts), len(c.AccessPorts))
		return PortListUpdate
	}
	for i := range v.AccessPorts {
		if v.AccessPorts[i] != c.AccessPorts[i] {
			log.Printf("v.AccessPorts[%d]=%s, c.AccessPorts[%d]=%s", i, v.AccessPorts[i], i, c.AccessPorts[i])
			return PortListUpdate
		}
	}

	if len(v.NativeVlanPorts) != len(c.NativeVlanPorts) {
		log.Printf("len(v.NativeVlanPorts)=%d, len(c.NativeVlanPorts)=%d", len(v.NativeVlanPorts), len(c.NativeVlanPorts))
		return PortListUpdate
	}
	for i := range v.NativeVlanPorts {
		if v.NativeVlanPorts[i] != c.NativeVlanPorts[i] {
			log.Printf("v.NativeVlanPorts[%d]=%s, c.NativeVlanPorts[%d]=%s", i, v.NativeVlanPorts[i], i, c.NativeVlanPorts[i])
			return PortListUpdate
		}
	}

	if cf {
		return ControlFlagUpdate
	}
	return ValuesDeeplyEqual
}

func (v NDFCDhcpServersValue) DeepEqual(c NDFCDhcpServersValue) int {
	cf := false
	if v.ServerAddress != c.ServerAddress {
		log.Printf("v.ServerAddress=%v, c.ServerAddress=%v", v.ServerAddress, c.ServerAddress)
		return RequiresUpdate
	}
	if v.ServerVrf != c.ServerVrf {
		log.Printf("v.ServerVrf=%v, c.ServerVrf=%v", v.ServerVrf, c.ServerVrf)
		return RequiresUpdate
	}

	if cf {
		return ControlFlagUpdate
	}
	return ValuesDeeplyEqual
}

func (v NDFCNetworksValue) DeepEqual(c NDFCNetworksValue) int {
	cf := false
	if v.VrfName != c.VrfName {
		log.Printf("v.VrfName=%v, c.VrfName=%v", v.VrfName, c.VrfName)
		return RequiresUpdate
	}

	if v.NetworkId != nil && c.NetworkId != nil {
		if *v.NetworkId != *c.NetworkId {
			log.Printf("v.NetworkId=%v, c.NetworkId=%v", *v.NetworkId, *c.NetworkId)
			return RequiresUpdate
		}
	} else {
		if v.NetworkId != nil {
			log.Printf("v.NetworkId=%v", *v.NetworkId)
			return RequiresUpdate
		} else if c.NetworkId != nil {
			log.Printf("c.NetworkId=%v", *c.NetworkId)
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

	if v.DisplayName != c.DisplayName {
		log.Printf("v.DisplayName=%v, c.DisplayName=%v", v.DisplayName, c.DisplayName)
		return RequiresUpdate
	}
	if v.NetworkMode != c.NetworkMode {
		log.Printf("v.NetworkMode=%v, c.NetworkMode=%v", v.NetworkMode, c.NetworkMode)
		return RequiresUpdate
	}
	if v.L2Data.VlanName != c.L2Data.VlanName {
		log.Printf("v.L2Data.VlanName=%v, c.L2Data.VlanName=%v", v.L2Data.VlanName, c.L2Data.VlanName)
		return RequiresUpdate
	}
	if v.MulticastGroup != c.MulticastGroup {
		log.Printf("v.MulticastGroup=%v, c.MulticastGroup=%v", v.MulticastGroup, c.MulticastGroup)
		cf = true
	}
	if v.L3Data.GatewayIpv4Address != c.L3Data.GatewayIpv4Address {
		log.Printf("v.L3Data.GatewayIpv4Address=%v, c.L3Data.GatewayIpv4Address=%v", v.L3Data.GatewayIpv4Address, c.L3Data.GatewayIpv4Address)
		return RequiresUpdate
	}
	if v.L3Data.GatewayIpv6Address != c.L3Data.GatewayIpv6Address {
		log.Printf("v.L3Data.GatewayIpv6Address=%v, c.L3Data.GatewayIpv6Address=%v", v.L3Data.GatewayIpv6Address, c.L3Data.GatewayIpv6Address)
		return RequiresUpdate
	}

	if v.L3Data.InterfaceDescription != c.L3Data.InterfaceDescription {
		log.Printf("v.L3Data.InterfaceDescription=%v, c.L3Data.InterfaceDescription=%v", v.L3Data.InterfaceDescription, c.L3Data.InterfaceDescription)
		return RequiresUpdate
	}

	if v.L3Data.Mtu != nil && c.L3Data.Mtu != nil {
		if *v.L3Data.Mtu != *c.L3Data.Mtu {
			log.Printf("v.L3Data.Mtu=%v, c.L3Data.Mtu=%v", *v.L3Data.Mtu, *c.L3Data.Mtu)
			return RequiresUpdate
		}
	} else {
		if v.L3Data.Mtu != nil {
			log.Printf("v.L3Data.Mtu=%v", *v.L3Data.Mtu)
			return RequiresUpdate
		} else if c.L3Data.Mtu != nil {
			log.Printf("c.L3Data.Mtu=%v", *c.L3Data.Mtu)
			return RequiresUpdate
		}
	}

	if v.L3Data.ArpSuppression != nil && c.L3Data.ArpSuppression != nil {
		if *v.L3Data.ArpSuppression != *c.L3Data.ArpSuppression {
			log.Printf("v.L3Data.ArpSuppression=%v, c.L3Data.ArpSuppression=%v", *v.L3Data.ArpSuppression, *c.L3Data.ArpSuppression)
			return RequiresUpdate
		}
	} else {
		if v.L3Data.ArpSuppression != nil {
			log.Printf("v.L3Data.ArpSuppression=%v", *v.L3Data.ArpSuppression)
		} else if c.L3Data.ArpSuppression != nil {
			log.Printf("c.L3Data.ArpSuppression=%v", *c.L3Data.ArpSuppression)
		}
	}

	if v.L3Data.RoutingTag != nil && c.L3Data.RoutingTag != nil {
		if *v.L3Data.RoutingTag != *c.L3Data.RoutingTag {
			log.Printf("v.L3Data.RoutingTag=%v, c.L3Data.RoutingTag=%v", *v.L3Data.RoutingTag, *c.L3Data.RoutingTag)
			return RequiresUpdate
		}
	} else {
		if v.L3Data.RoutingTag != nil {
			log.Printf("v.L3Data.RoutingTag=%v", *v.L3Data.RoutingTag)
			return RequiresUpdate
		} else if c.L3Data.RoutingTag != nil {
			log.Printf("c.L3Data.RoutingTag=%v", *c.L3Data.RoutingTag)
			return RequiresUpdate
		}
	}

	if v.L3Data.FabricData.DhcpRelayLoopbackId != nil && c.L3Data.FabricData.DhcpRelayLoopbackId != nil {
		if *v.L3Data.FabricData.DhcpRelayLoopbackId != *c.L3Data.FabricData.DhcpRelayLoopbackId {
			log.Printf("v.L3Data.FabricData.DhcpRelayLoopbackId=%v, c.L3Data.FabricData.DhcpRelayLoopbackId=%v", *v.L3Data.FabricData.DhcpRelayLoopbackId, *c.L3Data.FabricData.DhcpRelayLoopbackId)
			return RequiresUpdate
		}
	} else {
		if v.L3Data.FabricData.DhcpRelayLoopbackId != nil {
			log.Printf("v.L3Data.FabricData.DhcpRelayLoopbackId=%v", *v.L3Data.FabricData.DhcpRelayLoopbackId)
			return RequiresUpdate
		} else if c.L3Data.FabricData.DhcpRelayLoopbackId != nil {
			log.Printf("c.L3Data.FabricData.DhcpRelayLoopbackId=%v", *c.L3Data.FabricData.DhcpRelayLoopbackId)
			return RequiresUpdate
		}
	}

	if v.L3Data.FabricData.Trm != nil && c.L3Data.FabricData.Trm != nil {
		if *v.L3Data.FabricData.Trm != *c.L3Data.FabricData.Trm {
			log.Printf("v.L3Data.FabricData.Trm=%v, c.L3Data.FabricData.Trm=%v", *v.L3Data.FabricData.Trm, *c.L3Data.FabricData.Trm)
			return RequiresUpdate
		}
	} else {
		if v.L3Data.FabricData.Trm != nil {
			log.Printf("v.L3Data.FabricData.Trm=%v", *v.L3Data.FabricData.Trm)
		} else if c.L3Data.FabricData.Trm != nil {
			log.Printf("c.L3Data.FabricData.Trm=%v", *c.L3Data.FabricData.Trm)
		}
	}

	if v.L3Data.FabricData.IgmpVersion != nil && c.L3Data.FabricData.IgmpVersion != nil {
		if *v.L3Data.FabricData.IgmpVersion != *c.L3Data.FabricData.IgmpVersion {
			log.Printf("v.L3Data.FabricData.IgmpVersion=%v, c.L3Data.FabricData.IgmpVersion=%v", *v.L3Data.FabricData.IgmpVersion, *c.L3Data.FabricData.IgmpVersion)
			return RequiresUpdate
		}
	} else {
		if v.L3Data.FabricData.IgmpVersion != nil {
			log.Printf("v.L3Data.FabricData.IgmpVersion=%v", *v.L3Data.FabricData.IgmpVersion)
			return RequiresUpdate
		} else if c.L3Data.FabricData.IgmpVersion != nil {
			log.Printf("c.L3Data.FabricData.IgmpVersion=%v", *c.L3Data.FabricData.IgmpVersion)
			return RequiresUpdate
		}
	}

	if v.L3Data.FabricData.Netflow != nil && c.L3Data.FabricData.Netflow != nil {
		if *v.L3Data.FabricData.Netflow != *c.L3Data.FabricData.Netflow {
			log.Printf("v.L3Data.FabricData.Netflow=%v, c.L3Data.FabricData.Netflow=%v", *v.L3Data.FabricData.Netflow, *c.L3Data.FabricData.Netflow)
			return RequiresUpdate
		}
	} else {
		if v.L3Data.FabricData.Netflow != nil {
			log.Printf("v.L3Data.FabricData.Netflow=%v", *v.L3Data.FabricData.Netflow)
		} else if c.L3Data.FabricData.Netflow != nil {
			log.Printf("c.L3Data.FabricData.Netflow=%v", *c.L3Data.FabricData.Netflow)
		}
	}
	if v.L3Data.FabricData.L2NetflowMonitor != c.L3Data.FabricData.L2NetflowMonitor {
		log.Printf("v.L3Data.FabricData.L2NetflowMonitor=%v, c.L3Data.FabricData.L2NetflowMonitor=%v", v.L3Data.FabricData.L2NetflowMonitor, c.L3Data.FabricData.L2NetflowMonitor)
		return RequiresUpdate
	}
	if v.L3Data.FabricData.L3NetflowMonitor != c.L3Data.FabricData.L3NetflowMonitor {
		log.Printf("v.L3Data.FabricData.L3NetflowMonitor=%v, c.L3Data.FabricData.L3NetflowMonitor=%v", v.L3Data.FabricData.L3NetflowMonitor, c.L3Data.FabricData.L3NetflowMonitor)
		return RequiresUpdate
	}

	if v.L3Data.FabricData.GatewayOnBorder != nil && c.L3Data.FabricData.GatewayOnBorder != nil {
		if *v.L3Data.FabricData.GatewayOnBorder != *c.L3Data.FabricData.GatewayOnBorder {
			log.Printf("v.L3Data.FabricData.GatewayOnBorder=%v, c.L3Data.FabricData.GatewayOnBorder=%v", *v.L3Data.FabricData.GatewayOnBorder, *c.L3Data.FabricData.GatewayOnBorder)
			return RequiresUpdate
		}
	} else {
		if v.L3Data.FabricData.GatewayOnBorder != nil {
			log.Printf("v.L3Data.FabricData.GatewayOnBorder=%v", *v.L3Data.FabricData.GatewayOnBorder)
		} else if c.L3Data.FabricData.GatewayOnBorder != nil {
			log.Printf("c.L3Data.FabricData.GatewayOnBorder=%v", *c.L3Data.FabricData.GatewayOnBorder)
		}
	}
	if v.Deploy != c.Deploy {
		log.Printf("v.Deploy=%v, c.Deploy=%v", v.Deploy, c.Deploy)
		cf = true
	}

	if len(v.L3Data.FabricData.DhcpServers) != len(c.L3Data.FabricData.DhcpServers) {
		log.Printf("len(v.L3Data.FabricData.DhcpServers)=%d, len(c.L3Data.FabricData.DhcpServers)=%d", len(v.L3Data.FabricData.DhcpServers), len(c.L3Data.FabricData.DhcpServers))
		return RequiresUpdate
	}
	for i := range v.L3Data.FabricData.DhcpServers {
		retVal := v.L3Data.FabricData.DhcpServers[i].DeepEqual(c.L3Data.FabricData.DhcpServers[i])
		if retVal != ValuesDeeplyEqual {
			return retVal
		}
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

	if v.InstanceValues.SviEnabled != nil && c.InstanceValues.SviEnabled != nil {
		if *v.InstanceValues.SviEnabled != *c.InstanceValues.SviEnabled {
			log.Printf("Update: v.InstanceValues.SviEnabled=%v, c.InstanceValues.SviEnabled=%v", *v.InstanceValues.SviEnabled, *c.InstanceValues.SviEnabled)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.InstanceValues.SviEnabled != nil {
		log.Printf("Update: v.InstanceValues.SviEnabled=%v, c.nil", *v.InstanceValues.SviEnabled)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.InstanceValues.SviEnabled != nil {
		log.Printf("Copy from state: v.nil, c.InstanceValues.SviEnabled=%v", *c.InstanceValues.SviEnabled)
		v.InstanceValues.SviEnabled = new(bool)
		*v.InstanceValues.SviEnabled = *c.InstanceValues.SviEnabled
	}

	if len(v.SwitchPorts) != len(c.SwitchPorts) {
		log.Printf("Update: len(v.SwitchPorts)=%d, len(c.SwitchPorts)=%d", len(v.SwitchPorts), len(c.SwitchPorts))
		return RequiresUpdate
	}
	for i := range v.SwitchPorts {
		if v.SwitchPorts[i] != c.SwitchPorts[i] {
			log.Printf("Update: v.SwitchPorts[%d]=%s, c.SwitchPorts[%d]=%s", i, v.SwitchPorts[i], i, c.SwitchPorts[i])
			return RequiresUpdate
		}
	}

	if len(v.AccessPorts) != len(c.AccessPorts) {
		log.Printf("Update: len(v.AccessPorts)=%d, len(c.AccessPorts)=%d", len(v.AccessPorts), len(c.AccessPorts))
		return RequiresUpdate
	}
	for i := range v.AccessPorts {
		if v.AccessPorts[i] != c.AccessPorts[i] {
			log.Printf("Update: v.AccessPorts[%d]=%s, c.AccessPorts[%d]=%s", i, v.AccessPorts[i], i, c.AccessPorts[i])
			return RequiresUpdate
		}
	}

	if len(v.NativeVlanPorts) != len(c.NativeVlanPorts) {
		log.Printf("Update: len(v.NativeVlanPorts)=%d, len(c.NativeVlanPorts)=%d", len(v.NativeVlanPorts), len(c.NativeVlanPorts))
		return RequiresUpdate
	}
	for i := range v.NativeVlanPorts {
		if v.NativeVlanPorts[i] != c.NativeVlanPorts[i] {
			log.Printf("Update: v.NativeVlanPorts[%d]=%s, c.NativeVlanPorts[%d]=%s", i, v.NativeVlanPorts[i], i, c.NativeVlanPorts[i])
			return RequiresUpdate
		}
	}

	return action
}

func (v *NDFCDhcpServersValue) CreatePlan(c NDFCDhcpServersValue, cf *bool) int {
	action := ActionNone

	if v.ServerAddress != c.ServerAddress {
		log.Printf("ServerAddress-Update: v.ServerAddress=%v, c.ServerAddress=%v", v.ServerAddress, c.ServerAddress)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.ServerVrf != c.ServerVrf {
		log.Printf("ServerVrf-Update: v.ServerVrf=%v, c.ServerVrf=%v", v.ServerVrf, c.ServerVrf)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	return action
}

func (v *NDFCNetworksValue) CreatePlan(c NDFCNetworksValue, cf *bool) int {
	action := ActionNone

	if v.VrfName != c.VrfName {
		log.Printf("VrfName-Update: v.VrfName=%v, c.VrfName=%v", v.VrfName, c.VrfName)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.NetworkId != nil && c.NetworkId != nil {
		if *v.NetworkId != *c.NetworkId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update:: v.NetworkId=%v, c.NetworkId=%v", *v.NetworkId, *c.NetworkId)
		}
	} else if v.NetworkId != nil {
		log.Printf("Update: v.NetworkId=%v, c.NetworkId=nil", *v.NetworkId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.NetworkId != nil {
		v.NetworkId = new(int64)
		log.Printf("Copy from state: v.NetworkId=nil, c.NetworkId=%v", *c.NetworkId)
		*v.NetworkId = *c.NetworkId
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

	if v.DisplayName != c.DisplayName {
		log.Printf("DisplayName-Update: v.DisplayName=%v, c.DisplayName=%v", v.DisplayName, c.DisplayName)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.NetworkMode != c.NetworkMode {
		log.Printf("NetworkMode-Update: v.NetworkMode=%v, c.NetworkMode=%v", v.NetworkMode, c.NetworkMode)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.L2Data.VlanName != c.L2Data.VlanName {
		log.Printf("Update: v.L2Data.VlanName=%v, c.L2Data.VlanName=%v", v.L2Data.VlanName, c.L2Data.VlanName)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.MulticastGroup != c.MulticastGroup {
		log.Printf("MulticastGroup-Update: v.MulticastGroup=%v, c.MulticastGroup=%v", v.MulticastGroup, c.MulticastGroup)
		*cf = true
	}

	if v.L3Data.GatewayIpv4Address != c.L3Data.GatewayIpv4Address {
		log.Printf("Update: v.L3Data.GatewayIpv4Address=%v, c.L3Data.GatewayIpv4Address=%v", v.L3Data.GatewayIpv4Address, c.L3Data.GatewayIpv4Address)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.L3Data.GatewayIpv6Address != c.L3Data.GatewayIpv6Address {
		log.Printf("Update: v.L3Data.GatewayIpv6Address=%v, c.L3Data.GatewayIpv6Address=%v", v.L3Data.GatewayIpv6Address, c.L3Data.GatewayIpv6Address)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.L3Data.InterfaceDescription != c.L3Data.InterfaceDescription {
		log.Printf("Update: v.L3Data.InterfaceDescription=%v, c.L3Data.InterfaceDescription=%v", v.L3Data.InterfaceDescription, c.L3Data.InterfaceDescription)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.L3Data.Mtu != nil && c.L3Data.Mtu != nil {
		if *v.L3Data.Mtu != *c.L3Data.Mtu {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.L3Data.Mtu=%v, c.L3Data.Mtu=%v", *v.L3Data.Mtu, *c.L3Data.Mtu)
		}
	} else if v.L3Data.Mtu != nil {
		log.Printf("Update: v.L3Data.Mtu=%v, c.L3Data.Mtu=nil", *v.L3Data.Mtu)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.L3Data.Mtu != nil {
		v.L3Data.Mtu = new(int64)
		log.Printf("Copy from state: v.L3Data.Mtu=nil, c.L3Data.Mtu=%v", *c.L3Data.Mtu)
		*v.L3Data.Mtu = *c.L3Data.Mtu
	}

	if v.L3Data.ArpSuppression != nil && c.L3Data.ArpSuppression != nil {
		if *v.L3Data.ArpSuppression != *c.L3Data.ArpSuppression {
			log.Printf("Update: v.L3Data.ArpSuppression=%v, c.L3Data.ArpSuppression=%v", *v.L3Data.ArpSuppression, *c.L3Data.ArpSuppression)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.L3Data.ArpSuppression != nil {
		log.Printf("Update: v.L3Data.ArpSuppression=%v, c.nil", *v.L3Data.ArpSuppression)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.L3Data.ArpSuppression != nil {
		log.Printf("Copy from state: v.nil, c.L3Data.ArpSuppression=%v", *c.L3Data.ArpSuppression)
		v.L3Data.ArpSuppression = new(bool)
		*v.L3Data.ArpSuppression = *c.L3Data.ArpSuppression
	}

	if v.L3Data.RoutingTag != nil && c.L3Data.RoutingTag != nil {
		if *v.L3Data.RoutingTag != *c.L3Data.RoutingTag {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.L3Data.RoutingTag=%v, c.L3Data.RoutingTag=%v", *v.L3Data.RoutingTag, *c.L3Data.RoutingTag)
		}
	} else if v.L3Data.RoutingTag != nil {
		log.Printf("Update: v.L3Data.RoutingTag=%v, c.L3Data.RoutingTag=nil", *v.L3Data.RoutingTag)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.L3Data.RoutingTag != nil {
		v.L3Data.RoutingTag = new(int64)
		log.Printf("Copy from state: v.L3Data.RoutingTag=nil, c.L3Data.RoutingTag=%v", *c.L3Data.RoutingTag)
		*v.L3Data.RoutingTag = *c.L3Data.RoutingTag
	}

	if v.L3Data.FabricData.DhcpRelayLoopbackId != nil && c.L3Data.FabricData.DhcpRelayLoopbackId != nil {
		if *v.L3Data.FabricData.DhcpRelayLoopbackId != *c.L3Data.FabricData.DhcpRelayLoopbackId {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.L3Data.FabricData.DhcpRelayLoopbackId=%v, c.L3Data.FabricData.DhcpRelayLoopbackId=%v", *v.L3Data.FabricData.DhcpRelayLoopbackId, *c.L3Data.FabricData.DhcpRelayLoopbackId)
		}
	} else if v.L3Data.FabricData.DhcpRelayLoopbackId != nil {
		log.Printf("Update: v.L3Data.FabricData.DhcpRelayLoopbackId=%v, c.L3Data.FabricData.DhcpRelayLoopbackId=nil", *v.L3Data.FabricData.DhcpRelayLoopbackId)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.L3Data.FabricData.DhcpRelayLoopbackId != nil {
		v.L3Data.FabricData.DhcpRelayLoopbackId = new(int64)
		log.Printf("Copy from state: v.L3Data.FabricData.DhcpRelayLoopbackId=nil, c.L3Data.FabricData.DhcpRelayLoopbackId=%v", *c.L3Data.FabricData.DhcpRelayLoopbackId)
		*v.L3Data.FabricData.DhcpRelayLoopbackId = *c.L3Data.FabricData.DhcpRelayLoopbackId
	}

	if v.L3Data.FabricData.Trm != nil && c.L3Data.FabricData.Trm != nil {
		if *v.L3Data.FabricData.Trm != *c.L3Data.FabricData.Trm {
			log.Printf("Update: v.L3Data.FabricData.Trm=%v, c.L3Data.FabricData.Trm=%v", *v.L3Data.FabricData.Trm, *c.L3Data.FabricData.Trm)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.L3Data.FabricData.Trm != nil {
		log.Printf("Update: v.L3Data.FabricData.Trm=%v, c.nil", *v.L3Data.FabricData.Trm)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.L3Data.FabricData.Trm != nil {
		log.Printf("Copy from state: v.nil, c.L3Data.FabricData.Trm=%v", *c.L3Data.FabricData.Trm)
		v.L3Data.FabricData.Trm = new(bool)
		*v.L3Data.FabricData.Trm = *c.L3Data.FabricData.Trm
	}

	if v.L3Data.FabricData.IgmpVersion != nil && c.L3Data.FabricData.IgmpVersion != nil {
		if *v.L3Data.FabricData.IgmpVersion != *c.L3Data.FabricData.IgmpVersion {
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
			log.Printf("Update: v.L3Data.FabricData.IgmpVersion=%v, c.L3Data.FabricData.IgmpVersion=%v", *v.L3Data.FabricData.IgmpVersion, *c.L3Data.FabricData.IgmpVersion)
		}
	} else if v.L3Data.FabricData.IgmpVersion != nil {
		log.Printf("Update: v.L3Data.FabricData.IgmpVersion=%v, c.L3Data.FabricData.IgmpVersion=nil", *v.L3Data.FabricData.IgmpVersion)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.L3Data.FabricData.IgmpVersion != nil {
		v.L3Data.FabricData.IgmpVersion = new(int64)
		log.Printf("Copy from state: v.L3Data.FabricData.IgmpVersion=nil, c.L3Data.FabricData.IgmpVersion=%v", *c.L3Data.FabricData.IgmpVersion)
		*v.L3Data.FabricData.IgmpVersion = *c.L3Data.FabricData.IgmpVersion
	}

	if v.L3Data.FabricData.Netflow != nil && c.L3Data.FabricData.Netflow != nil {
		if *v.L3Data.FabricData.Netflow != *c.L3Data.FabricData.Netflow {
			log.Printf("Update: v.L3Data.FabricData.Netflow=%v, c.L3Data.FabricData.Netflow=%v", *v.L3Data.FabricData.Netflow, *c.L3Data.FabricData.Netflow)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.L3Data.FabricData.Netflow != nil {
		log.Printf("Update: v.L3Data.FabricData.Netflow=%v, c.nil", *v.L3Data.FabricData.Netflow)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.L3Data.FabricData.Netflow != nil {
		log.Printf("Copy from state: v.nil, c.L3Data.FabricData.Netflow=%v", *c.L3Data.FabricData.Netflow)
		v.L3Data.FabricData.Netflow = new(bool)
		*v.L3Data.FabricData.Netflow = *c.L3Data.FabricData.Netflow
	}

	if v.L3Data.FabricData.L2NetflowMonitor != c.L3Data.FabricData.L2NetflowMonitor {
		log.Printf("Update: v.L3Data.FabricData.L2NetflowMonitor=%v, c.L3Data.FabricData.L2NetflowMonitor=%v", v.L3Data.FabricData.L2NetflowMonitor, c.L3Data.FabricData.L2NetflowMonitor)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.L3Data.FabricData.L3NetflowMonitor != c.L3Data.FabricData.L3NetflowMonitor {
		log.Printf("Update: v.L3Data.FabricData.L3NetflowMonitor=%v, c.L3Data.FabricData.L3NetflowMonitor=%v", v.L3Data.FabricData.L3NetflowMonitor, c.L3Data.FabricData.L3NetflowMonitor)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	}

	if v.L3Data.FabricData.GatewayOnBorder != nil && c.L3Data.FabricData.GatewayOnBorder != nil {
		if *v.L3Data.FabricData.GatewayOnBorder != *c.L3Data.FabricData.GatewayOnBorder {
			log.Printf("Update: v.L3Data.FabricData.GatewayOnBorder=%v, c.L3Data.FabricData.GatewayOnBorder=%v", *v.L3Data.FabricData.GatewayOnBorder, *c.L3Data.FabricData.GatewayOnBorder)
			if action == ActionNone || action == RequiresUpdate {
				action = RequiresUpdate
			}
		}
	} else if v.L3Data.FabricData.GatewayOnBorder != nil {
		log.Printf("Update: v.L3Data.FabricData.GatewayOnBorder=%v, c.nil", *v.L3Data.FabricData.GatewayOnBorder)
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else if c.L3Data.FabricData.GatewayOnBorder != nil {
		log.Printf("Copy from state: v.nil, c.L3Data.FabricData.GatewayOnBorder=%v", *c.L3Data.FabricData.GatewayOnBorder)
		v.L3Data.FabricData.GatewayOnBorder = new(bool)
		*v.L3Data.FabricData.GatewayOnBorder = *c.L3Data.FabricData.GatewayOnBorder
	}

	if v.Deploy != c.Deploy {
		log.Printf("Deploy-Update: v.Deploy=%v, c.Deploy=%v", v.Deploy, c.Deploy)
		*cf = true
	}

	if len(v.L3Data.FabricData.DhcpServers) != len(c.L3Data.FabricData.DhcpServers) {
		log.Printf("DhcpServers-Update: len(v.L3Data.FabricData.DhcpServers)=%d, len(c.L3Data.FabricData.DhcpServers)=%d", len(v.L3Data.FabricData.DhcpServers), len(c.L3Data.FabricData.DhcpServers))
		if action == ActionNone || action == RequiresUpdate {
			action = RequiresUpdate
		}
	} else {
		for i := range v.L3Data.FabricData.DhcpServers {
			retVal := v.L3Data.FabricData.DhcpServers[i].CreatePlan(c.L3Data.FabricData.DhcpServers[i], cf)
			if retVal != ActionNone {
				if action == ActionNone || action == RequiresUpdate {
					action = retVal
				}
			}
		}
	}
	return action
}
