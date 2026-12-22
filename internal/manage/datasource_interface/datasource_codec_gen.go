// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

// Code generated;  DO NOT EDIT.

package datasource_interface

import (
	"context"
	"log"
	"terraform-provider-nd/internal/manage/resource_interface_common"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func (v *InterfaceModel) SetModelData(jsonData *resource_interface_common.NDFCInterfaceCommonModel) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.FabricName != "" {
		v.FabricName = types.StringValue(jsonData.FabricName)
	} else {
		v.FabricName = types.StringNull()
	}

	if jsonData.SwitchId != "" {
		v.SwitchId = types.StringValue(jsonData.SwitchId)
	} else {
		v.SwitchId = types.StringNull()
	}

	if jsonData.InterfaceType != "" {
		v.InterfaceType = types.StringValue(jsonData.InterfaceType)
	} else {
		v.InterfaceType = types.StringNull()
	}

	if len(jsonData.InterfaceNames) == 0 {
		log.Printf("v.InterfaceNames is empty")
		v.InterfaceNames = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.InterfaceNames))
		for i, item := range jsonData.InterfaceNames {
			listData[i] = types.StringValue(item)
		}
		v.InterfaceNames, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}
	if len(jsonData.Interfaces) == 0 {
		log.Printf("v.Interfaces is empty")
		v.Interfaces = types.MapNull(InterfacesValue{}.Type(context.Background()))
	} else {
		mapData := make(map[string]InterfacesValue)
		for key, item := range jsonData.Interfaces {
			data := new(InterfacesValue)
			err = data.SetValue(&item)
			if err != nil {
				log.Printf("Error in InterfacesValue.SetValue")
				return err
			}
			data.state = attr.ValueStateKnown
			mapData[key] = *data
		}
		v.Interfaces, err = types.MapValueFrom(context.Background(), InterfacesValue{}.Type(context.Background()), mapData)
		if err != nil {
			log.Printf("Error in converting map[string]InterfacesValue to  Map")

		}
	}

	return err
}

func (v *InterfacesValue) SetValue(jsonData *resource_interface_common.NDFCInterfacesValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.InterfaceName != "" {
		v.InterfaceName = types.StringValue(jsonData.InterfaceName)
	} else {
		v.InterfaceName = types.StringNull()
	}

	if jsonData.InterfaceType != "" {
		v.InterfaceType = types.StringValue(jsonData.InterfaceType)
	} else {
		v.InterfaceType = types.StringNull()
	}

	if jsonData.SwitchId != "" {
		v.SwitchId = types.StringValue(jsonData.SwitchId)
	} else {
		v.SwitchId = types.StringNull()
	}

	if jsonData.ConfigData.Mode != "" {
		v.Mode = types.StringValue(jsonData.ConfigData.Mode)
	} else {
		v.Mode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.NetworkOsType != "" {
		v.NetworkOsType = types.StringValue(jsonData.ConfigData.NetworkOS.NetworkOsType)
	} else {
		v.NetworkOsType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyType != "" {
		v.PolicyType = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyType)
	} else {
		v.PolicyType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.TemplateName != "" {
		v.TemplateName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.TemplateName)
	} else {
		v.TemplateName = types.StringNull()
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.TemplateConfig) == 0 {
		log.Printf("v.TemplateConfig is empty")
		v.TemplateConfig = types.MapNull(types.StringType)
	} else {
		mapData := make(map[string]attr.Value, len(jsonData.ConfigData.NetworkOS.Policy.TemplateConfig))
		for key, item := range jsonData.ConfigData.NetworkOS.Policy.TemplateConfig {
			mapData[key] = types.StringValue(item)
		}
		v.TemplateConfig, err = types.MapValue(types.StringType, mapData)
		if err != nil {
			log.Printf("Error in converting map[string]string to Map")
			return err
		}
	}

	if jsonData.ConfigData.NetworkOS.Policy.AdminState != nil {
		v.AdminState = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.AdminState)
	} else {
		v.AdminState = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Description != "" {
		v.Description = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Description)
	} else {
		v.Description = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Mtu != "" {
		v.Mtu = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Mtu)
	} else {
		v.Mtu = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.FreeformConfig != "" {
		v.FreeformConfig = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.FreeformConfig)
	} else {
		v.FreeformConfig = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.AccessVlan != nil {
		v.AccessVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.AccessVlan)
	} else {
		v.AccessVlan = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.AllowedVlans != "" {
		v.AllowedVlans = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.AllowedVlans)
	} else {
		v.AllowedVlans = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Bandwidth != nil {
		v.Bandwidth = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.Bandwidth)
	} else {
		v.Bandwidth = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.BandwidthCapacityPercent != nil {
		v.BandwidthCapacityPercent = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.BandwidthCapacityPercent)
	} else {
		v.BandwidthCapacityPercent = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.BorderRouter != nil {
		v.BorderRouter = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.BorderRouter)
	} else {
		v.BorderRouter = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.BpduFilter != "" {
		v.BpduFilter = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.BpduFilter)
	} else {
		v.BpduFilter = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.BpduGuard != "" {
		v.BpduGuard = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.BpduGuard)
	} else {
		v.BpduGuard = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Cdp != nil {
		v.Cdp = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.Cdp)
	} else {
		v.Cdp = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.DebounceLinkupTimer != nil {
		v.DebounceLinkupTimer = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.DebounceLinkupTimer)
	} else {
		v.DebounceLinkupTimer = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.DebounceTimer != nil {
		v.DebounceTimer = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.DebounceTimer)
	} else {
		v.DebounceTimer = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.DuplexMode != "" {
		v.DuplexMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.DuplexMode)
	} else {
		v.DuplexMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.ErrorDetectionAcl != nil {
		v.ErrorDetectionAcl = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.ErrorDetectionAcl)
	} else {
		v.ErrorDetectionAcl = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Fec != "" {
		v.Fec = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Fec)
	} else {
		v.Fec = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.GuardMode != "" {
		v.GuardMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.GuardMode)
	} else {
		v.GuardMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.IfName != "" {
		v.IfName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.IfName)
	} else {
		v.IfName = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.InheritBandwidth != nil {
		v.InheritBandwidth = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.InheritBandwidth)
	} else {
		v.InheritBandwidth = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Ip != "" {
		v.Ip = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Ip)
	} else {
		v.Ip = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.IpRedirects != nil {
		v.IpRedirects = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.IpRedirects)
	} else {
		v.IpRedirects = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Ipv6 != "" {
		v.Ipv6 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Ipv6)
	} else {
		v.Ipv6 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Ipv6Prefix != nil {
		v.Ipv6Prefix = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.Ipv6Prefix)
	} else {
		v.Ipv6Prefix = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.LinkType != "" {
		v.LinkType = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.LinkType)
	} else {
		v.LinkType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Mask != "" {
		v.Mask = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Mask)
	} else {
		v.Mask = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Monitor != nil {
		v.Monitor = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.Monitor)
	} else {
		v.Monitor = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.NativeVlan != nil {
		v.NativeVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.NativeVlan)
	} else {
		v.NativeVlan = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.NegotiateAuto != nil {
		v.NegotiateAuto = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.NegotiateAuto)
	} else {
		v.NegotiateAuto = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Netflow != nil {
		v.Netflow = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.Netflow)
	} else {
		v.Netflow = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.NetflowMonitor != "" {
		v.NetflowMonitor = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.NetflowMonitor)
	} else {
		v.NetflowMonitor = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.NetflowSampler != "" {
		v.NetflowSampler = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.NetflowSampler)
	} else {
		v.NetflowSampler = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.OrphanPort != nil {
		v.OrphanPort = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.OrphanPort)
	} else {
		v.OrphanPort = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PathCost != nil {
		v.PathCost = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PathCost)
	} else {
		v.PathCost = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Pfc != nil {
		v.Pfc = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.Pfc)
	} else {
		v.Pfc = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PimDrPriority != nil {
		v.PimDrPriority = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PimDrPriority)
	} else {
		v.PimDrPriority = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PimSparse != nil {
		v.PimSparse = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PimSparse)
	} else {
		v.PimSparse = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PortChannelId != "" {
		v.PortChannelId = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PortChannelId)
	} else {
		v.PortChannelId = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PortChannelMode != "" {
		v.PortChannelMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PortChannelMode)
	} else {
		v.PortChannelMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk != nil {
		v.PortTypeEdgeTrunk = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk)
	} else {
		v.PortTypeEdgeTrunk = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Prefix != "" {
		v.Prefix = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Prefix)
	} else {
		v.Prefix = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Ptp != nil {
		v.Ptp = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.Ptp)
	} else {
		v.Ptp = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PtpProfile != "" {
		v.PtpProfile = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PtpProfile)
	} else {
		v.PtpProfile = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PtpRole != nil {
		v.PtpRole = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PtpRole)
	} else {
		v.PtpRole = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PtpVlan != nil {
		v.PtpVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PtpVlan)
	} else {
		v.PtpVlan = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PvlanAllowedVlans != "" {
		v.PvlanAllowedVlans = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PvlanAllowedVlans)
	} else {
		v.PvlanAllowedVlans = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PvlanMode != "" {
		v.PvlanMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PvlanMode)
	} else {
		v.PvlanMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PvlanNativeVlan != nil {
		v.PvlanNativeVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PvlanNativeVlan)
	} else {
		v.PvlanNativeVlan = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Qos != nil {
		v.Qos = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.Qos)
	} else {
		v.Qos = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.QosPolicy != "" {
		v.QosPolicy = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.QosPolicy)
	} else {
		v.QosPolicy = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.QueuingPolicy != "" {
		v.QueuingPolicy = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.QueuingPolicy)
	} else {
		v.QueuingPolicy = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.RoutingTag != "" {
		v.RoutingTag = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.RoutingTag)
	} else {
		v.RoutingTag = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.RouteMapTag != nil {
		v.RouteMapTag = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.RouteMapTag)
	} else {
		v.RouteMapTag = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.EnablePim != nil {
		v.EnablePim = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.EnablePim)
	} else {
		v.EnablePim = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.SecondaryIp != "" {
		v.SecondaryIp = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.SecondaryIp)
	} else {
		v.SecondaryIp = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.AdvertiseLoopback != nil {
		v.AdvertiseLoopback = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.AdvertiseLoopback)
	} else {
		v.AdvertiseLoopback = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.IsServiceReflect != nil {
		v.IsServiceReflect = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.IsServiceReflect)
	} else {
		v.IsServiceReflect = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.SecurityGroupProxy != nil {
		v.SecurityGroupProxy = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.SecurityGroupProxy)
	} else {
		v.SecurityGroupProxy = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Speed != "" {
		v.Speed = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Speed)
	} else {
		v.Speed = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.StormControl != nil {
		v.StormControl = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.StormControl)
	} else {
		v.StormControl = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.StormControlAction != "" {
		v.StormControlAction = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.StormControlAction)
	} else {
		v.StormControlAction = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel != nil {
		v.StormControlBroadcastLevel = types.Float64Value(float64(*jsonData.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel))
	} else {
		v.StormControlBroadcastLevel = types.Float64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps != nil {
		v.StormControlBroadcastLevelPps = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps)
	} else {
		v.StormControlBroadcastLevelPps = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.StormControlMulticastLevel != nil {
		v.StormControlMulticastLevel = types.Float64Value(float64(*jsonData.ConfigData.NetworkOS.Policy.StormControlMulticastLevel))
	} else {
		v.StormControlMulticastLevel = types.Float64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps != nil {
		v.StormControlMulticastLevelPps = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps)
	} else {
		v.StormControlMulticastLevelPps = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.StormControlUnicastLevel != nil {
		v.StormControlUnicastLevel = types.Float64Value(float64(*jsonData.ConfigData.NetworkOS.Policy.StormControlUnicastLevel))
	} else {
		v.StormControlUnicastLevel = types.Float64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps != nil {
		v.StormControlUnicastLevelPps = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps)
	} else {
		v.StormControlUnicastLevelPps = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.UnicastBandwidthPercent != nil {
		v.UnicastBandwidthPercent = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.UnicastBandwidthPercent)
	} else {
		v.UnicastBandwidthPercent = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.V6prefix != nil {
		v.V6prefix = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.V6prefix)
	} else {
		v.V6prefix = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.VlanMapping != nil {
		v.VlanMapping = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.VlanMapping)
	} else {
		v.VlanMapping = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.VrfInterface != "" {
		v.VrfInterface = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.VrfInterface)
	} else {
		v.VrfInterface = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.WanLink != nil {
		v.WanLink = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.WanLink)
	} else {
		v.WanLink = types.BoolNull()
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.AssociationList) == 0 {
		log.Printf("v.AssociationList is empty")
		v.AssociationList = types.ListNull(AssociationListValue{}.Type(context.Background()))
	} else {
		listData := make([]AssociationListValue, len(jsonData.ConfigData.NetworkOS.Policy.AssociationList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.AssociationList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.AssociationList, err = types.ListValueFrom(context.Background(), AssociationListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.MappingList) == 0 {
		log.Printf("v.MappingList is empty")
		v.MappingList = types.ListNull(MappingListValue{}.Type(context.Background()))
	} else {
		listData := make([]MappingListValue, len(jsonData.ConfigData.NetworkOS.Policy.MappingList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.MappingList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.MappingList, err = types.ListValueFrom(context.Background(), MappingListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.IgmpGroupRanges) == 0 {
		log.Printf("v.IgmpGroupRanges is empty")
		v.IgmpGroupRanges = types.ListNull(IgmpGroupRangesValue{}.Type(context.Background()))
	} else {
		listData := make([]IgmpGroupRangesValue, len(jsonData.ConfigData.NetworkOS.Policy.IgmpGroupRanges))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.IgmpGroupRanges {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.IgmpGroupRanges, err = types.ListValueFrom(context.Background(), IgmpGroupRangesValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.MstPathCostList) == 0 {
		log.Printf("v.MstPathCostList is empty")
		v.MstPathCostList = types.ListNull(MstPathCostListValue{}.Type(context.Background()))
	} else {
		listData := make([]MstPathCostListValue, len(jsonData.ConfigData.NetworkOS.Policy.MstPathCostList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.MstPathCostList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.MstPathCostList, err = types.ListValueFrom(context.Background(), MstPathCostListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.MstPortPrioList) == 0 {
		log.Printf("v.MstPortPrioList is empty")
		v.MstPortPrioList = types.ListNull(MstPortPrioListValue{}.Type(context.Background()))
	} else {
		listData := make([]MstPortPrioListValue, len(jsonData.ConfigData.NetworkOS.Policy.MstPortPrioList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.MstPortPrioList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.MstPortPrioList, err = types.ListValueFrom(context.Background(), MstPortPrioListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.VlanMappingEntries) == 0 {
		log.Printf("v.VlanMappingEntries is empty")
		v.VlanMappingEntries = types.ListNull(VlanMappingEntriesValue{}.Type(context.Background()))
	} else {
		listData := make([]VlanMappingEntriesValue, len(jsonData.ConfigData.NetworkOS.Policy.VlanMappingEntries))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.VlanMappingEntries {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.VlanMappingEntries, err = types.ListValueFrom(context.Background(), VlanMappingEntriesValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.SecondaryIpList) == 0 {
		log.Printf("v.SecondaryIpList is empty")
		v.SecondaryIpList = types.ListNull(SecondaryIpListValue{}.Type(context.Background()))
	} else {
		listData := make([]SecondaryIpListValue, len(jsonData.ConfigData.NetworkOS.Policy.SecondaryIpList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.SecondaryIpList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.SecondaryIpList, err = types.ListValueFrom(context.Background(), SecondaryIpListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if jsonData.ConfigData.NetworkOS.Policy.CopyDescription != nil {
		v.CopyDescription = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.CopyDescription)
	} else {
		v.CopyDescription = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.FexId != nil {
		v.FexId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.FexId)
	} else {
		v.FexId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.LacpPortPriority != nil {
		v.LacpPortPriority = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.LacpPortPriority)
	} else {
		v.LacpPortPriority = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.LacpRate != "" {
		v.LacpRate = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.LacpRate)
	} else {
		v.LacpRate = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.LacpSuspend != nil {
		v.LacpSuspend = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.LacpSuspend)
	} else {
		v.LacpSuspend = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.LacpVpcConvergence != nil {
		v.LacpVpcConvergence = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.LacpVpcConvergence)
	} else {
		v.LacpVpcConvergence = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.MirrorConfig != nil {
		v.MirrorConfig = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.MirrorConfig)
	} else {
		v.MirrorConfig = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.NbrInterfaceName != "" {
		v.NbrInterfaceName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.NbrInterfaceName)
	} else {
		v.NbrInterfaceName = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.NbrSwitchId != "" {
		v.NbrSwitchId = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.NbrSwitchId)
	} else {
		v.NbrSwitchId = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration != "" {
		v.Peer1PortChannelConfiguration = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration)
	} else {
		v.Peer1PortChannelConfiguration = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription != "" {
		v.Peer1PortChannelDescription = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription)
	} else {
		v.Peer1PortChannelDescription = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Peer1PortChannelId != nil {
		v.Peer1PortChannelId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.Peer1PortChannelId)
	} else {
		v.Peer1PortChannelId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration != "" {
		v.Peer2PortChannelConfiguration = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration)
	} else {
		v.Peer2PortChannelConfiguration = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription != "" {
		v.Peer2PortChannelDescription = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription)
	} else {
		v.Peer2PortChannelDescription = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Peer2PortChannelId != nil {
		v.Peer2PortChannelId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.Peer2PortChannelId)
	} else {
		v.Peer2PortChannelId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PortChannelConfiguration != "" {
		v.PortChannelConfiguration = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PortChannelConfiguration)
	} else {
		v.PortChannelConfiguration = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PortChannelDescription != "" {
		v.PortChannelDescription = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PortChannelDescription)
	} else {
		v.PortChannelDescription = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.SwitchRole != "" {
		v.SwitchRole = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.SwitchRole)
	} else {
		v.SwitchRole = types.StringNull()
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.Peer1MemberPorts) == 0 {
		log.Printf("v.Peer1MemberPorts is empty")
		v.Peer1MemberPorts = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.ConfigData.NetworkOS.Policy.Peer1MemberPorts))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.Peer1MemberPorts {
			listData[i] = types.StringValue(item)
		}
		v.Peer1MemberPorts, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.Peer2MemberPorts) == 0 {
		log.Printf("v.Peer2MemberPorts is empty")
		v.Peer2MemberPorts = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.ConfigData.NetworkOS.Policy.Peer2MemberPorts))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.Peer2MemberPorts {
			listData[i] = types.StringValue(item)
		}
		v.Peer2MemberPorts, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.ConfigData.NetworkOS.Policy.PeerSwitchId != "" {
		v.PeerSwitchId = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PeerSwitchId)
	} else {
		v.PeerSwitchId = types.StringNull()
	}

	return err
}

func (v *AssociationListValue) SetValue(jsonData *resource_interface_common.NDFCAssociationListValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.PVlan != nil {
		v.PVlan = types.Int64Value(*jsonData.PVlan)
	} else {
		v.PVlan = types.Int64Null()
	}

	if jsonData.SVlan != nil {
		v.SVlan = types.Int64Value(*jsonData.SVlan)
	} else {
		v.SVlan = types.Int64Null()
	}

	return err
}

func (v *MappingListValue) SetValue(jsonData *resource_interface_common.NDFCMappingListValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.PVlan != nil {
		v.PVlan = types.Int64Value(*jsonData.PVlan)
	} else {
		v.PVlan = types.Int64Null()
	}

	if jsonData.SVlan != nil {
		v.SVlan = types.Int64Value(*jsonData.SVlan)
	} else {
		v.SVlan = types.Int64Null()
	}

	return err
}

func (v *IgmpGroupRangesValue) SetValue(jsonData *resource_interface_common.NDFCIgmpGroupRangesValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.GroupAddress != "" {
		v.GroupAddress = types.StringValue(jsonData.GroupAddress)
	} else {
		v.GroupAddress = types.StringNull()
	}

	if jsonData.Prefix != nil {
		v.Prefix = types.Int64Value(*jsonData.Prefix)
	} else {
		v.Prefix = types.Int64Null()
	}

	return err
}

func (v *MstPathCostListValue) SetValue(jsonData *resource_interface_common.NDFCMstPathCostListValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if len(jsonData.MstInstanceList) == 0 {
		log.Printf("v.MstInstanceList is empty")
		v.MstInstanceList = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.MstInstanceList))
		for i, item := range jsonData.MstInstanceList {
			listData[i] = types.StringValue(item)
		}
		v.MstInstanceList, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.PathCost != nil {
		v.PathCost = types.Int64Value(*jsonData.PathCost)
	} else {
		v.PathCost = types.Int64Null()
	}

	return err
}

func (v *MstPortPrioListValue) SetValue(jsonData *resource_interface_common.NDFCMstPortPrioListValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if len(jsonData.MstInstanceList) == 0 {
		log.Printf("v.MstInstanceList is empty")
		v.MstInstanceList = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.MstInstanceList))
		for i, item := range jsonData.MstInstanceList {
			listData[i] = types.StringValue(item)
		}
		v.MstInstanceList, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.PortPriority != nil {
		v.PortPriority = types.Int64Value(*jsonData.PortPriority)
	} else {
		v.PortPriority = types.Int64Null()
	}

	return err
}

func (v *VlanMappingEntriesValue) SetValue(jsonData *resource_interface_common.NDFCVlanMappingEntriesValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if len(jsonData.CustomerVlanId) == 0 {
		log.Printf("v.CustomerVlanId is empty")
		v.CustomerVlanId = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.CustomerVlanId))
		for i, item := range jsonData.CustomerVlanId {
			listData[i] = types.StringValue(item)
		}
		v.CustomerVlanId, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.Dot1qTunnel != nil {
		v.Dot1qTunnel = types.BoolValue(*jsonData.Dot1qTunnel)

	} else {
		v.Dot1qTunnel = types.BoolNull()
	}

	if jsonData.CustomerInnerVlanId != nil {
		v.CustomerInnerVlanId = types.Int64Value(*jsonData.CustomerInnerVlanId)
	} else {
		v.CustomerInnerVlanId = types.Int64Null()
	}

	if jsonData.ProviderVlanId != nil {
		v.ProviderVlanId = types.Int64Value(*jsonData.ProviderVlanId)
	} else {
		v.ProviderVlanId = types.Int64Null()
	}

	return err
}

func (v *SecondaryIpListValue) SetValue(jsonData *resource_interface_common.NDFCSecondaryIpListValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.Ip != "" {
		v.Ip = types.StringValue(jsonData.Ip)
	} else {
		v.Ip = types.StringNull()
	}

	if jsonData.Prefix != nil {
		v.Prefix = types.Int64Value(*jsonData.Prefix)
	} else {
		v.Prefix = types.Int64Null()
	}

	return err
}

func (v InterfaceModel) GetModelData() *resource_interface_common.NDFCInterfaceCommonModel {
	var data = new(resource_interface_common.NDFCInterfaceCommonModel)

	//MARSHAL_BODY

	if !v.FabricName.IsNull() && !v.FabricName.IsUnknown() {
		data.FabricName = v.FabricName.ValueString()
	} else {
		data.FabricName = ""
	}

	if !v.SwitchId.IsNull() && !v.SwitchId.IsUnknown() {
		data.SwitchId = v.SwitchId.ValueString()
	} else {
		data.SwitchId = ""
	}

	if !v.InterfaceType.IsNull() && !v.InterfaceType.IsUnknown() {
		data.InterfaceType = v.InterfaceType.ValueString()
	} else {
		data.InterfaceType = ""
	}

	if !v.InterfaceNames.IsNull() && !v.InterfaceNames.IsUnknown() {
		listStringData := make([]string, len(v.InterfaceNames.Elements()))
		dg := v.InterfaceNames.ElementsAs(context.Background(), &listStringData, false)
		if dg.HasError() {
			panic(dg.Errors())
		}
		data.InterfaceNames = make([]string, len(listStringData))
		copy(data.InterfaceNames, listStringData)
	}

	return data
}
