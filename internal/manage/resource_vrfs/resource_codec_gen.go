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
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type NDFCVrfsModel struct {
	FabricName           string                   `json:"-"`
	DeployAllAttachments bool                     `json:"-"`
	Vrfs                 map[string]NDFCVrfsValue `json:"vrfs,omitempty"`
}

type NDFCVrfsValue struct {
	FabricName        string                          `json:"fabricName,omitempty"`
	VrfName           string                          `json:"vrfName,omitempty"`
	VrfType           string                          `json:"vrfType,omitempty"`
	VrfId             *int64                          `json:"vrfId,omitempty"`
	VlanId            *int64                          `json:"vlanId,omitempty"`
	VrfStatus         string                          `json:"-"`
	DeployAttachments bool                            `json:"-"`
	Attachments       map[string]NDFCAttachmentsValue `json:"-"`
	CoreData          NDFCCoreDataValue               `json:"coreData,omitempty"`
	FabricData        NDFCFabricDataValue             `json:"fabricData,omitempty"`
}

type NDFCAttachmentsValue struct {
	VrfName        string                  `json:"vrfName,omitempty"`
	SwitchId       string                  `json:"switchId,omitempty"`
	PeerSwitchId   string                  `json:"peerSwitchId,omitempty"`
	SwitchName     string                  `json:"switchName,omitempty"`
	Vlan           *int64                  `json:"vlanId,omitempty"`
	AttachState    string                  `json:"status,omitempty"`
	Attached       *bool                   `json:"attach,omitempty"`
	FreeformConfig string                  `json:"extraConfig,omitempty"`
	InstanceValues NDFCInstanceValuesValue `json:"instanceValues,omitempty"`
}

type NDFCInstanceValuesValue struct {
	LoopbackId               *int64   `json:"loopbackId,omitempty"`
	LoopbackIpv4             string   `json:"loopbackIpv4Address,omitempty"`
	LoopbackIpv6             string   `json:"loopbackIpv6Address,omitempty"`
	RouteTargetImport        []string `json:"routeTargetImport,omitempty"`
	RouteTargetExport        []string `json:"routeTargetExport,omitempty"`
	RouteTargetImportEvpn    []string `json:"evpnRouteTargetImport,omitempty"`
	RouteTargetExportEvpn    []string `json:"evpnRouteTargetExport,omitempty"`
	EnableVrfVpnRouteLeaking *bool    `json:"enableVrfVpnRouteLeaking,omitempty"`
}

type NDFCCoreDataValue struct {
	RouteDistinguisherId           *int64   `json:"routeDistinguisherId,omitempty"`
	VlanName                       string   `json:"vrfVlanName,omitempty"`
	InterfaceDescription           string   `json:"vrfInterfaceDescription,omitempty"`
	VrfDescription                 string   `json:"vrfDescription,omitempty"`
	Mtu                            *int64   `json:"mtu,omitempty"`
	LoopbackRoutingTag             *int64   `json:"routingTag,omitempty"`
	RedistributeDirectRouteMap     string   `json:"vrfRouteMap,omitempty"`
	Ipv6RedistributeDirectRouteMap string   `json:"v6VrfRouteMap,omitempty"`
	MaxBgpPaths                    *int64   `json:"maxBgpPaths,omitempty"`
	MaxIbgpPaths                   *int64   `json:"maxIbgpPaths,omitempty"`
	Ipv6LinkLocal                  *bool    `json:"ipv6LinkLocal,omitempty"`
	DisableRtAuto                  *bool    `json:"disableRtAuto,omitempty"`
	RouteTargetImport              []string `json:"routeTargetImport,omitempty"`
	RouteTargetExport              []string `json:"routeTargetExport,omitempty"`
	RouteTargetImportEvpn          []string `json:"evpnRouteTargetImport,omitempty"`
	RouteTargetExportEvpn          []string `json:"evpnRouteTargetExport,omitempty"`
}

type NDFCFabricDataValue struct {
	L3vniWithoutVlan            *bool                      `json:"l3VniWithoutVlan,omitempty"`
	AdvertiseHostRoutes         *bool                      `json:"advertiseHostRoute,omitempty"`
	AdvertiseDefaultRoute       *bool                      `json:"advertiseDefaultRoute,omitempty"`
	ConfigureStaticDefaultRoute *bool                      `json:"configureStaticDefaultRoute,omitempty"`
	EnableVrfVpnRouteLeaking    *bool                      `json:"enableVrfVpnRouteLeaking,omitempty"`
	BgpBestPathRelax            *bool                      `json:"bgpBestPathRelax,omitempty"`
	BgpLogNeighborChange        *bool                      `json:"bgpLogNeighborChange,omitempty"`
	BgpAllowAsIn                *bool                      `json:"bgpAllowAsIn,omitempty"`
	BgpAllowAsInNum             *int64                     `json:"bgpAllowAsInNum,omitempty"`
	BgpAsOverride               *bool                      `json:"bgpAsOverride,omitempty"`
	BgpDisablePeerAsCheck       *bool                      `json:"bgpDisablePeerAsCheck,omitempty"`
	BgpSoftReconfigAlways       *bool                      `json:"bgpSoftReconfigAlways,omitempty"`
	BgpPassword                 string                     `json:"bgpPassword,omitempty"`
	BgpPasswordType             string                     `json:"bgpPasswordKeyType,omitempty"`
	Netflow                     *bool                      `json:"netflow,omitempty"`
	NetflowMonitor              string                     `json:"netflowMonitor,omitempty"`
	TrmData                     NDFCFabricDataTrmDataValue `json:"trmData,omitempty"`
}

type NDFCFabricDataTrmDataValue struct {
	Trm                       *bool    `json:"ipv4Trm,omitempty"`
	NoRp                      *bool    `json:"v4RpAbsent,omitempty"`
	RpExternal                *bool    `json:"v4RpExternal,omitempty"`
	RpAddress                 string   `json:"v4RpAddress,omitempty"`
	RpLoopbackId              *int64   `json:"loopbackNumber,omitempty"`
	UnderlayMulticastAddress  string   `json:"l3VniMulticastGroup,omitempty"`
	OverlayMulticastGroups    string   `json:"v4MulticastGroup,omitempty"`
	RouteTargetImportMvpn     []string `json:"mvpnRouteTargetImport,omitempty"`
	RouteTargetExportMvpn     []string `json:"mvpnRouteTargetExport,omitempty"`
	MvpnInterAs               *bool    `json:"mvpnInterAs,omitempty"`
	Ipv6Trm                   *bool    `json:"ipv6Trm,omitempty"`
	Ipv6NoRp                  *bool    `json:"v6RpAbsent,omitempty"`
	Ipv6RpExternal            *bool    `json:"v6RpExternal,omitempty"`
	Ipv6RpAddress             string   `json:"v6RpAddress,omitempty"`
	Ipv6OverlayMulticastGroup string   `json:"v6MulticastGroup,omitempty"`
}

func (v *VrfsModel) SetModelData(jsonData *NDFCVrfsModel) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.FabricName != "" {
		v.FabricName = types.StringValue(jsonData.FabricName)
	} else {
		v.FabricName = types.StringNull()
	}

	v.DeployAllAttachments = types.BoolValue(jsonData.DeployAllAttachments)
	if len(jsonData.Vrfs) == 0 {
		log.Printf("v.Vrfs is empty")
		v.Vrfs = types.MapNull(VrfsValue{}.Type(context.Background()))
	} else {
		mapData := make(map[string]VrfsValue)
		for key, item := range jsonData.Vrfs {
			data := new(VrfsValue)
			err = data.SetValue(&item)
			if err != nil {
				log.Printf("Error in VrfsValue.SetValue")
				return err
			}
			data.state = attr.ValueStateKnown
			mapData[key] = *data
		}
		v.Vrfs, err = types.MapValueFrom(context.Background(), VrfsValue{}.Type(context.Background()), mapData)
		if err != nil {
			log.Printf("Error in converting map[string]VrfsValue to  Map")

		}
	}

	return err
}

func (v *VrfsValue) SetValue(jsonData *NDFCVrfsValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.VrfId != nil {
		v.VrfId = types.Int64Value(*jsonData.VrfId)
	} else {
		v.VrfId = types.Int64Null()
	}

	if jsonData.CoreData.RouteDistinguisherId != nil {
		v.RouteDistinguisherId = types.Int64Value(*jsonData.CoreData.RouteDistinguisherId)
	} else {
		v.RouteDistinguisherId = types.Int64Null()
	}

	if jsonData.VlanId != nil {
		v.VlanId = types.Int64Value(*jsonData.VlanId)
	} else {
		v.VlanId = types.Int64Null()
	}

	if jsonData.CoreData.VlanName != "" {
		v.VlanName = types.StringValue(jsonData.CoreData.VlanName)
	} else {
		v.VlanName = types.StringNull()
	}

	if jsonData.CoreData.InterfaceDescription != "" {
		v.InterfaceDescription = types.StringValue(jsonData.CoreData.InterfaceDescription)
	} else {
		v.InterfaceDescription = types.StringNull()
	}

	if jsonData.CoreData.VrfDescription != "" {
		v.VrfDescription = types.StringValue(jsonData.CoreData.VrfDescription)
	} else {
		v.VrfDescription = types.StringNull()
	}

	if jsonData.CoreData.Mtu != nil {
		v.Mtu = types.Int64Value(*jsonData.CoreData.Mtu)
	} else {
		v.Mtu = types.Int64Null()
	}

	if jsonData.FabricData.L3vniWithoutVlan != nil {
		v.L3vniWithoutVlan = types.BoolValue(*jsonData.FabricData.L3vniWithoutVlan)
	} else {
		v.L3vniWithoutVlan = types.BoolNull()
	}

	if jsonData.CoreData.LoopbackRoutingTag != nil {
		v.LoopbackRoutingTag = types.Int64Value(*jsonData.CoreData.LoopbackRoutingTag)
	} else {
		v.LoopbackRoutingTag = types.Int64Null()
	}

	if jsonData.CoreData.RedistributeDirectRouteMap != "" {
		v.RedistributeDirectRouteMap = types.StringValue(jsonData.CoreData.RedistributeDirectRouteMap)
	} else {
		v.RedistributeDirectRouteMap = types.StringNull()
	}

	if jsonData.CoreData.Ipv6RedistributeDirectRouteMap != "" {
		v.Ipv6RedistributeDirectRouteMap = types.StringValue(jsonData.CoreData.Ipv6RedistributeDirectRouteMap)
	} else {
		v.Ipv6RedistributeDirectRouteMap = types.StringNull()
	}

	if jsonData.CoreData.MaxBgpPaths != nil {
		v.MaxBgpPaths = types.Int64Value(*jsonData.CoreData.MaxBgpPaths)
	} else {
		v.MaxBgpPaths = types.Int64Null()
	}

	if jsonData.CoreData.MaxIbgpPaths != nil {
		v.MaxIbgpPaths = types.Int64Value(*jsonData.CoreData.MaxIbgpPaths)
	} else {
		v.MaxIbgpPaths = types.Int64Null()
	}

	if jsonData.CoreData.Ipv6LinkLocal != nil {
		v.Ipv6LinkLocal = types.BoolValue(*jsonData.CoreData.Ipv6LinkLocal)
	} else {
		v.Ipv6LinkLocal = types.BoolNull()
	}

	if jsonData.CoreData.DisableRtAuto != nil {
		v.DisableRtAuto = types.BoolValue(*jsonData.CoreData.DisableRtAuto)
	} else {
		v.DisableRtAuto = types.BoolNull()
	}

	if jsonData.VrfStatus != "" {
		v.VrfStatus = types.StringValue(jsonData.VrfStatus)
	} else {
		v.VrfStatus = types.StringNull()
	}

	if len(jsonData.CoreData.RouteTargetImport) == 0 {
		log.Printf("v.RouteTargetImport is empty")
		v.RouteTargetImport = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.CoreData.RouteTargetImport))
		for i, item := range jsonData.CoreData.RouteTargetImport {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetImport, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.CoreData.RouteTargetExport) == 0 {
		log.Printf("v.RouteTargetExport is empty")
		v.RouteTargetExport = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.CoreData.RouteTargetExport))
		for i, item := range jsonData.CoreData.RouteTargetExport {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetExport, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.CoreData.RouteTargetImportEvpn) == 0 {
		log.Printf("v.RouteTargetImportEvpn is empty")
		v.RouteTargetImportEvpn = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.CoreData.RouteTargetImportEvpn))
		for i, item := range jsonData.CoreData.RouteTargetImportEvpn {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetImportEvpn, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.CoreData.RouteTargetExportEvpn) == 0 {
		log.Printf("v.RouteTargetExportEvpn is empty")
		v.RouteTargetExportEvpn = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.CoreData.RouteTargetExportEvpn))
		for i, item := range jsonData.CoreData.RouteTargetExportEvpn {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetExportEvpn, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.FabricData.AdvertiseHostRoutes != nil {
		v.AdvertiseHostRoutes = types.BoolValue(*jsonData.FabricData.AdvertiseHostRoutes)
	} else {
		v.AdvertiseHostRoutes = types.BoolNull()
	}

	if jsonData.FabricData.AdvertiseDefaultRoute != nil {
		v.AdvertiseDefaultRoute = types.BoolValue(*jsonData.FabricData.AdvertiseDefaultRoute)
	} else {
		v.AdvertiseDefaultRoute = types.BoolNull()
	}

	if jsonData.FabricData.ConfigureStaticDefaultRoute != nil {
		v.ConfigureStaticDefaultRoute = types.BoolValue(*jsonData.FabricData.ConfigureStaticDefaultRoute)
	} else {
		v.ConfigureStaticDefaultRoute = types.BoolNull()
	}

	if jsonData.FabricData.EnableVrfVpnRouteLeaking != nil {
		v.EnableVrfVpnRouteLeaking = types.BoolValue(*jsonData.FabricData.EnableVrfVpnRouteLeaking)
	} else {
		v.EnableVrfVpnRouteLeaking = types.BoolNull()
	}

	if jsonData.FabricData.BgpBestPathRelax != nil {
		v.BgpBestPathRelax = types.BoolValue(*jsonData.FabricData.BgpBestPathRelax)
	} else {
		v.BgpBestPathRelax = types.BoolNull()
	}

	if jsonData.FabricData.BgpLogNeighborChange != nil {
		v.BgpLogNeighborChange = types.BoolValue(*jsonData.FabricData.BgpLogNeighborChange)
	} else {
		v.BgpLogNeighborChange = types.BoolNull()
	}

	if jsonData.FabricData.BgpAllowAsIn != nil {
		v.BgpAllowAsIn = types.BoolValue(*jsonData.FabricData.BgpAllowAsIn)
	} else {
		v.BgpAllowAsIn = types.BoolNull()
	}

	if jsonData.FabricData.BgpAllowAsInNum != nil {
		v.BgpAllowAsInNum = types.Int64Value(*jsonData.FabricData.BgpAllowAsInNum)
	} else {
		v.BgpAllowAsInNum = types.Int64Null()
	}

	if jsonData.FabricData.BgpAsOverride != nil {
		v.BgpAsOverride = types.BoolValue(*jsonData.FabricData.BgpAsOverride)
	} else {
		v.BgpAsOverride = types.BoolNull()
	}

	if jsonData.FabricData.BgpDisablePeerAsCheck != nil {
		v.BgpDisablePeerAsCheck = types.BoolValue(*jsonData.FabricData.BgpDisablePeerAsCheck)
	} else {
		v.BgpDisablePeerAsCheck = types.BoolNull()
	}

	if jsonData.FabricData.BgpSoftReconfigAlways != nil {
		v.BgpSoftReconfigAlways = types.BoolValue(*jsonData.FabricData.BgpSoftReconfigAlways)
	} else {
		v.BgpSoftReconfigAlways = types.BoolNull()
	}

	if jsonData.FabricData.BgpPassword != "" {
		v.BgpPassword = types.StringValue(jsonData.FabricData.BgpPassword)
	} else {
		v.BgpPassword = types.StringNull()
	}

	if jsonData.FabricData.BgpPasswordType != "" {
		v.BgpPasswordType = types.StringValue(jsonData.FabricData.BgpPasswordType)
	} else {
		v.BgpPasswordType = types.StringNull()
	}

	if jsonData.FabricData.Netflow != nil {
		v.Netflow = types.BoolValue(*jsonData.FabricData.Netflow)
	} else {
		v.Netflow = types.BoolNull()
	}

	if jsonData.FabricData.NetflowMonitor != "" {
		v.NetflowMonitor = types.StringValue(jsonData.FabricData.NetflowMonitor)
	} else {
		v.NetflowMonitor = types.StringNull()
	}

	if jsonData.FabricData.TrmData.Trm != nil {
		v.Trm = types.BoolValue(*jsonData.FabricData.TrmData.Trm)
	} else {
		v.Trm = types.BoolNull()
	}

	if jsonData.FabricData.TrmData.NoRp != nil {
		v.NoRp = types.BoolValue(*jsonData.FabricData.TrmData.NoRp)
	} else {
		v.NoRp = types.BoolNull()
	}

	if jsonData.FabricData.TrmData.RpExternal != nil {
		v.RpExternal = types.BoolValue(*jsonData.FabricData.TrmData.RpExternal)
	} else {
		v.RpExternal = types.BoolNull()
	}

	if jsonData.FabricData.TrmData.RpAddress != "" {
		v.RpAddress = types.StringValue(jsonData.FabricData.TrmData.RpAddress)
	} else {
		v.RpAddress = types.StringNull()
	}

	if jsonData.FabricData.TrmData.RpLoopbackId != nil {
		v.RpLoopbackId = types.Int64Value(*jsonData.FabricData.TrmData.RpLoopbackId)
	} else {
		v.RpLoopbackId = types.Int64Null()
	}

	if jsonData.FabricData.TrmData.UnderlayMulticastAddress != "" {
		v.UnderlayMulticastAddress = types.StringValue(jsonData.FabricData.TrmData.UnderlayMulticastAddress)
	} else {
		v.UnderlayMulticastAddress = types.StringNull()
	}

	if jsonData.FabricData.TrmData.OverlayMulticastGroups != "" {
		v.OverlayMulticastGroups = types.StringValue(jsonData.FabricData.TrmData.OverlayMulticastGroups)
	} else {
		v.OverlayMulticastGroups = types.StringNull()
	}

	if len(jsonData.FabricData.TrmData.RouteTargetImportMvpn) == 0 {
		log.Printf("v.RouteTargetImportMvpn is empty")
		v.RouteTargetImportMvpn = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.FabricData.TrmData.RouteTargetImportMvpn))
		for i, item := range jsonData.FabricData.TrmData.RouteTargetImportMvpn {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetImportMvpn, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.FabricData.TrmData.RouteTargetExportMvpn) == 0 {
		log.Printf("v.RouteTargetExportMvpn is empty")
		v.RouteTargetExportMvpn = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.FabricData.TrmData.RouteTargetExportMvpn))
		for i, item := range jsonData.FabricData.TrmData.RouteTargetExportMvpn {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetExportMvpn, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.FabricData.TrmData.MvpnInterAs != nil {
		v.MvpnInterAs = types.BoolValue(*jsonData.FabricData.TrmData.MvpnInterAs)
	} else {
		v.MvpnInterAs = types.BoolNull()
	}

	if jsonData.FabricData.TrmData.Ipv6Trm != nil {
		v.Ipv6Trm = types.BoolValue(*jsonData.FabricData.TrmData.Ipv6Trm)
	} else {
		v.Ipv6Trm = types.BoolNull()
	}

	if jsonData.FabricData.TrmData.Ipv6NoRp != nil {
		v.Ipv6NoRp = types.BoolValue(*jsonData.FabricData.TrmData.Ipv6NoRp)
	} else {
		v.Ipv6NoRp = types.BoolNull()
	}

	if jsonData.FabricData.TrmData.Ipv6RpExternal != nil {
		v.Ipv6RpExternal = types.BoolValue(*jsonData.FabricData.TrmData.Ipv6RpExternal)
	} else {
		v.Ipv6RpExternal = types.BoolNull()
	}

	if jsonData.FabricData.TrmData.Ipv6RpAddress != "" {
		v.Ipv6RpAddress = types.StringValue(jsonData.FabricData.TrmData.Ipv6RpAddress)
	} else {
		v.Ipv6RpAddress = types.StringNull()
	}

	if jsonData.FabricData.TrmData.Ipv6OverlayMulticastGroup != "" {
		v.Ipv6OverlayMulticastGroup = types.StringValue(jsonData.FabricData.TrmData.Ipv6OverlayMulticastGroup)
	} else {
		v.Ipv6OverlayMulticastGroup = types.StringNull()
	}

	v.DeployAttachments = types.BoolValue(jsonData.DeployAttachments)
	if len(jsonData.Attachments) == 0 {
		log.Printf("v.Attachments is empty")
		v.Attachments = types.MapNull(AttachmentsValue{}.Type(context.Background()))
	} else {
		mapData := make(map[string]AttachmentsValue)
		for key, item := range jsonData.Attachments {
			data := new(AttachmentsValue)
			err = data.SetValue(&item)
			if err != nil {
				log.Printf("Error in AttachmentsValue.SetValue")
				return err
			}
			data.state = attr.ValueStateKnown
			mapData[key] = *data
		}
		v.Attachments, err = types.MapValueFrom(context.Background(), AttachmentsValue{}.Type(context.Background()), mapData)
		if err != nil {
			log.Printf("Error in converting map[string]AttachmentsValue to  Map")

		}
	}

	return err
}

func (v *AttachmentsValue) SetValue(jsonData *NDFCAttachmentsValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.SwitchName != "" {
		v.SwitchName = types.StringValue(jsonData.SwitchName)
	} else {
		v.SwitchName = types.StringNull()
	}

	if jsonData.Vlan != nil {
		v.Vlan = types.Int64Value(*jsonData.Vlan)
	} else {
		v.Vlan = types.Int64Null()
	}

	if jsonData.AttachState != "" {
		v.AttachState = types.StringValue(jsonData.AttachState)
	} else {
		v.AttachState = types.StringNull()
	}

	if jsonData.Attached != nil {
		v.Attached = types.BoolValue(*jsonData.Attached)

	} else {
		v.Attached = types.BoolNull()
	}

	if jsonData.FreeformConfig != "" {
		v.FreeformConfig = types.StringValue(jsonData.FreeformConfig)
	} else {
		v.FreeformConfig = types.StringNull()
	}

	if jsonData.InstanceValues.LoopbackId != nil {
		v.LoopbackId = types.Int64Value(*jsonData.InstanceValues.LoopbackId)
	} else {
		v.LoopbackId = types.Int64Null()
	}

	if jsonData.InstanceValues.LoopbackIpv4 != "" {
		v.LoopbackIpv4 = types.StringValue(jsonData.InstanceValues.LoopbackIpv4)
	} else {
		v.LoopbackIpv4 = types.StringNull()
	}

	if jsonData.InstanceValues.LoopbackIpv6 != "" {
		v.LoopbackIpv6 = types.StringValue(jsonData.InstanceValues.LoopbackIpv6)
	} else {
		v.LoopbackIpv6 = types.StringNull()
	}

	if len(jsonData.InstanceValues.RouteTargetImport) == 0 {
		log.Printf("v.RouteTargetImport is empty")
		v.RouteTargetImport = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.InstanceValues.RouteTargetImport))
		for i, item := range jsonData.InstanceValues.RouteTargetImport {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetImport, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.InstanceValues.RouteTargetExport) == 0 {
		log.Printf("v.RouteTargetExport is empty")
		v.RouteTargetExport = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.InstanceValues.RouteTargetExport))
		for i, item := range jsonData.InstanceValues.RouteTargetExport {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetExport, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.InstanceValues.RouteTargetImportEvpn) == 0 {
		log.Printf("v.RouteTargetImportEvpn is empty")
		v.RouteTargetImportEvpn = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.InstanceValues.RouteTargetImportEvpn))
		for i, item := range jsonData.InstanceValues.RouteTargetImportEvpn {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetImportEvpn, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.InstanceValues.RouteTargetExportEvpn) == 0 {
		log.Printf("v.RouteTargetExportEvpn is empty")
		v.RouteTargetExportEvpn = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.InstanceValues.RouteTargetExportEvpn))
		for i, item := range jsonData.InstanceValues.RouteTargetExportEvpn {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetExportEvpn, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.InstanceValues.EnableVrfVpnRouteLeaking != nil {
		v.EnableVrfVpnRouteLeaking = types.BoolValue(*jsonData.InstanceValues.EnableVrfVpnRouteLeaking)
	} else {
		v.EnableVrfVpnRouteLeaking = types.BoolNull()
	}

	return err
}

func (v VrfsModel) GetModelData() *NDFCVrfsModel {
	var data = new(NDFCVrfsModel)

	//MARSHAL_BODY

	if !v.FabricName.IsNull() && !v.FabricName.IsUnknown() {
		data.FabricName = v.FabricName.ValueString()
	} else {
		data.FabricName = ""
	}

	if !v.DeployAllAttachments.IsNull() && !v.DeployAllAttachments.IsUnknown() {
		data.DeployAllAttachments = v.DeployAllAttachments.ValueBool()
	}

	if !v.Vrfs.IsNull() && !v.Vrfs.IsUnknown() {
		elements1 := make(map[string]VrfsValue, len(v.Vrfs.Elements()))

		data.Vrfs = make(map[string]NDFCVrfsValue)

		diag := v.Vrfs.ElementsAs(context.Background(), &elements1, false)
		if diag != nil {
			panic(diag)
		}
		for k1, ele1 := range elements1 {
			data1 := new(NDFCVrfsValue)

			// fabric_name | String| []| true

			// vrf_name | String| []| true

			// vrf_type | String| []| true

			// vrf_id | Int64| []| false
			if !ele1.VrfId.IsNull() && !ele1.VrfId.IsUnknown() {

				data1.VrfId = new(int64)
				*data1.VrfId = ele1.VrfId.ValueInt64()

			} else {
				data1.VrfId = nil
			}

			// route_distinguisher_id | Int64| [coreData]| false
			if !ele1.RouteDistinguisherId.IsNull() && !ele1.RouteDistinguisherId.IsUnknown() {
				//-----inline nested----
				data1.CoreData.RouteDistinguisherId = new(int64)
				*data1.CoreData.RouteDistinguisherId = ele1.RouteDistinguisherId.ValueInt64()

			} else {
				data1.CoreData.RouteDistinguisherId = nil
			}

			// vlan_id | Int64| []| false
			if !ele1.VlanId.IsNull() && !ele1.VlanId.IsUnknown() {

				data1.VlanId = new(int64)
				*data1.VlanId = ele1.VlanId.ValueInt64()

			} else {
				data1.VlanId = nil
			}

			// vlan_name | String| [coreData]| false
			if !ele1.VlanName.IsNull() && !ele1.VlanName.IsUnknown() {
				//-----inline nested----
				data1.CoreData.VlanName = ele1.VlanName.ValueString()
			} else {
				data1.CoreData.VlanName = ""
			}

			// interface_description | String| [coreData]| false
			if !ele1.InterfaceDescription.IsNull() && !ele1.InterfaceDescription.IsUnknown() {
				//-----inline nested----
				data1.CoreData.InterfaceDescription = ele1.InterfaceDescription.ValueString()
			} else {
				data1.CoreData.InterfaceDescription = ""
			}

			// vrf_description | String| [coreData]| false
			if !ele1.VrfDescription.IsNull() && !ele1.VrfDescription.IsUnknown() {
				//-----inline nested----
				data1.CoreData.VrfDescription = ele1.VrfDescription.ValueString()
			} else {
				data1.CoreData.VrfDescription = ""
			}

			// mtu | Int64| [coreData]| false
			if !ele1.Mtu.IsNull() && !ele1.Mtu.IsUnknown() {
				//-----inline nested----
				data1.CoreData.Mtu = new(int64)
				*data1.CoreData.Mtu = ele1.Mtu.ValueInt64()

			} else {
				data1.CoreData.Mtu = nil
			}

			// l3vni_without_vlan | Bool| [fabricData]| false
			if !ele1.L3vniWithoutVlan.IsNull() && !ele1.L3vniWithoutVlan.IsUnknown() {
				//-----inline nested----
				data1.FabricData.L3vniWithoutVlan = new(bool)
				*data1.FabricData.L3vniWithoutVlan = ele1.L3vniWithoutVlan.ValueBool()
			} else {
				data1.FabricData.L3vniWithoutVlan = nil
			}

			// loopback_routing_tag | Int64| [coreData]| false
			if !ele1.LoopbackRoutingTag.IsNull() && !ele1.LoopbackRoutingTag.IsUnknown() {
				//-----inline nested----
				data1.CoreData.LoopbackRoutingTag = new(int64)
				*data1.CoreData.LoopbackRoutingTag = ele1.LoopbackRoutingTag.ValueInt64()

			} else {
				data1.CoreData.LoopbackRoutingTag = nil
			}

			// redistribute_direct_route_map | String| [coreData]| false
			if !ele1.RedistributeDirectRouteMap.IsNull() && !ele1.RedistributeDirectRouteMap.IsUnknown() {
				//-----inline nested----
				data1.CoreData.RedistributeDirectRouteMap = ele1.RedistributeDirectRouteMap.ValueString()
			} else {
				data1.CoreData.RedistributeDirectRouteMap = ""
			}

			// ipv6_redistribute_direct_route_map | String| [coreData]| false
			if !ele1.Ipv6RedistributeDirectRouteMap.IsNull() && !ele1.Ipv6RedistributeDirectRouteMap.IsUnknown() {
				//-----inline nested----
				data1.CoreData.Ipv6RedistributeDirectRouteMap = ele1.Ipv6RedistributeDirectRouteMap.ValueString()
			} else {
				data1.CoreData.Ipv6RedistributeDirectRouteMap = ""
			}

			// max_bgp_paths | Int64| [coreData]| false
			if !ele1.MaxBgpPaths.IsNull() && !ele1.MaxBgpPaths.IsUnknown() {
				//-----inline nested----
				data1.CoreData.MaxBgpPaths = new(int64)
				*data1.CoreData.MaxBgpPaths = ele1.MaxBgpPaths.ValueInt64()

			} else {
				data1.CoreData.MaxBgpPaths = nil
			}

			// max_ibgp_paths | Int64| [coreData]| false
			if !ele1.MaxIbgpPaths.IsNull() && !ele1.MaxIbgpPaths.IsUnknown() {
				//-----inline nested----
				data1.CoreData.MaxIbgpPaths = new(int64)
				*data1.CoreData.MaxIbgpPaths = ele1.MaxIbgpPaths.ValueInt64()

			} else {
				data1.CoreData.MaxIbgpPaths = nil
			}

			// ipv6_link_local | Bool| [coreData]| false
			if !ele1.Ipv6LinkLocal.IsNull() && !ele1.Ipv6LinkLocal.IsUnknown() {
				//-----inline nested----
				data1.CoreData.Ipv6LinkLocal = new(bool)
				*data1.CoreData.Ipv6LinkLocal = ele1.Ipv6LinkLocal.ValueBool()
			} else {
				data1.CoreData.Ipv6LinkLocal = nil
			}

			// disable_rt_auto | Bool| [coreData]| false
			if !ele1.DisableRtAuto.IsNull() && !ele1.DisableRtAuto.IsUnknown() {
				//-----inline nested----
				data1.CoreData.DisableRtAuto = new(bool)
				*data1.CoreData.DisableRtAuto = ele1.DisableRtAuto.ValueBool()
			} else {
				data1.CoreData.DisableRtAuto = nil
			}

			// vrf_status | String| []| false

			// route_target_import | List:String| [coreData]| false
			if !ele1.RouteTargetImport.IsNull() && !ele1.RouteTargetImport.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.RouteTargetImport.Elements()))
				dg := ele1.RouteTargetImport.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.CoreData.RouteTargetImport = make([]string, len(listStringData))
				copy(data1.CoreData.RouteTargetImport, listStringData)
			}

			// route_target_export | List:String| [coreData]| false
			if !ele1.RouteTargetExport.IsNull() && !ele1.RouteTargetExport.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.RouteTargetExport.Elements()))
				dg := ele1.RouteTargetExport.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.CoreData.RouteTargetExport = make([]string, len(listStringData))
				copy(data1.CoreData.RouteTargetExport, listStringData)
			}

			// route_target_import_evpn | List:String| [coreData]| false
			if !ele1.RouteTargetImportEvpn.IsNull() && !ele1.RouteTargetImportEvpn.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.RouteTargetImportEvpn.Elements()))
				dg := ele1.RouteTargetImportEvpn.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.CoreData.RouteTargetImportEvpn = make([]string, len(listStringData))
				copy(data1.CoreData.RouteTargetImportEvpn, listStringData)
			}

			// route_target_export_evpn | List:String| [coreData]| false
			if !ele1.RouteTargetExportEvpn.IsNull() && !ele1.RouteTargetExportEvpn.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.RouteTargetExportEvpn.Elements()))
				dg := ele1.RouteTargetExportEvpn.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.CoreData.RouteTargetExportEvpn = make([]string, len(listStringData))
				copy(data1.CoreData.RouteTargetExportEvpn, listStringData)
			}

			// advertise_host_routes | Bool| [fabricData]| false
			if !ele1.AdvertiseHostRoutes.IsNull() && !ele1.AdvertiseHostRoutes.IsUnknown() {
				//-----inline nested----
				data1.FabricData.AdvertiseHostRoutes = new(bool)
				*data1.FabricData.AdvertiseHostRoutes = ele1.AdvertiseHostRoutes.ValueBool()
			} else {
				data1.FabricData.AdvertiseHostRoutes = nil
			}

			// advertise_default_route | Bool| [fabricData]| false
			if !ele1.AdvertiseDefaultRoute.IsNull() && !ele1.AdvertiseDefaultRoute.IsUnknown() {
				//-----inline nested----
				data1.FabricData.AdvertiseDefaultRoute = new(bool)
				*data1.FabricData.AdvertiseDefaultRoute = ele1.AdvertiseDefaultRoute.ValueBool()
			} else {
				data1.FabricData.AdvertiseDefaultRoute = nil
			}

			// configure_static_default_route | Bool| [fabricData]| false
			if !ele1.ConfigureStaticDefaultRoute.IsNull() && !ele1.ConfigureStaticDefaultRoute.IsUnknown() {
				//-----inline nested----
				data1.FabricData.ConfigureStaticDefaultRoute = new(bool)
				*data1.FabricData.ConfigureStaticDefaultRoute = ele1.ConfigureStaticDefaultRoute.ValueBool()
			} else {
				data1.FabricData.ConfigureStaticDefaultRoute = nil
			}

			// enable_vrf_vpn_route_leaking | Bool| [fabricData]| false
			if !ele1.EnableVrfVpnRouteLeaking.IsNull() && !ele1.EnableVrfVpnRouteLeaking.IsUnknown() {
				//-----inline nested----
				data1.FabricData.EnableVrfVpnRouteLeaking = new(bool)
				*data1.FabricData.EnableVrfVpnRouteLeaking = ele1.EnableVrfVpnRouteLeaking.ValueBool()
			} else {
				data1.FabricData.EnableVrfVpnRouteLeaking = nil
			}

			// bgp_best_path_relax | Bool| [fabricData]| false
			if !ele1.BgpBestPathRelax.IsNull() && !ele1.BgpBestPathRelax.IsUnknown() {
				//-----inline nested----
				data1.FabricData.BgpBestPathRelax = new(bool)
				*data1.FabricData.BgpBestPathRelax = ele1.BgpBestPathRelax.ValueBool()
			} else {
				data1.FabricData.BgpBestPathRelax = nil
			}

			// bgp_log_neighbor_change | Bool| [fabricData]| false
			if !ele1.BgpLogNeighborChange.IsNull() && !ele1.BgpLogNeighborChange.IsUnknown() {
				//-----inline nested----
				data1.FabricData.BgpLogNeighborChange = new(bool)
				*data1.FabricData.BgpLogNeighborChange = ele1.BgpLogNeighborChange.ValueBool()
			} else {
				data1.FabricData.BgpLogNeighborChange = nil
			}

			// bgp_allow_as_in | Bool| [fabricData]| false
			if !ele1.BgpAllowAsIn.IsNull() && !ele1.BgpAllowAsIn.IsUnknown() {
				//-----inline nested----
				data1.FabricData.BgpAllowAsIn = new(bool)
				*data1.FabricData.BgpAllowAsIn = ele1.BgpAllowAsIn.ValueBool()
			} else {
				data1.FabricData.BgpAllowAsIn = nil
			}

			// bgp_allow_as_in_num | Int64| [fabricData]| false
			if !ele1.BgpAllowAsInNum.IsNull() && !ele1.BgpAllowAsInNum.IsUnknown() {
				//-----inline nested----
				data1.FabricData.BgpAllowAsInNum = new(int64)
				*data1.FabricData.BgpAllowAsInNum = ele1.BgpAllowAsInNum.ValueInt64()

			} else {
				data1.FabricData.BgpAllowAsInNum = nil
			}

			// bgp_as_override | Bool| [fabricData]| false
			if !ele1.BgpAsOverride.IsNull() && !ele1.BgpAsOverride.IsUnknown() {
				//-----inline nested----
				data1.FabricData.BgpAsOverride = new(bool)
				*data1.FabricData.BgpAsOverride = ele1.BgpAsOverride.ValueBool()
			} else {
				data1.FabricData.BgpAsOverride = nil
			}

			// bgp_disable_peer_as_check | Bool| [fabricData]| false
			if !ele1.BgpDisablePeerAsCheck.IsNull() && !ele1.BgpDisablePeerAsCheck.IsUnknown() {
				//-----inline nested----
				data1.FabricData.BgpDisablePeerAsCheck = new(bool)
				*data1.FabricData.BgpDisablePeerAsCheck = ele1.BgpDisablePeerAsCheck.ValueBool()
			} else {
				data1.FabricData.BgpDisablePeerAsCheck = nil
			}

			// bgp_soft_reconfig_always | Bool| [fabricData]| false
			if !ele1.BgpSoftReconfigAlways.IsNull() && !ele1.BgpSoftReconfigAlways.IsUnknown() {
				//-----inline nested----
				data1.FabricData.BgpSoftReconfigAlways = new(bool)
				*data1.FabricData.BgpSoftReconfigAlways = ele1.BgpSoftReconfigAlways.ValueBool()
			} else {
				data1.FabricData.BgpSoftReconfigAlways = nil
			}

			// bgp_password | String| [fabricData]| false
			if !ele1.BgpPassword.IsNull() && !ele1.BgpPassword.IsUnknown() {
				//-----inline nested----
				data1.FabricData.BgpPassword = ele1.BgpPassword.ValueString()
			} else {
				data1.FabricData.BgpPassword = ""
			}

			// bgp_password_type | String| [fabricData]| false
			if !ele1.BgpPasswordType.IsNull() && !ele1.BgpPasswordType.IsUnknown() {
				//-----inline nested----
				data1.FabricData.BgpPasswordType = ele1.BgpPasswordType.ValueString()
			} else {
				data1.FabricData.BgpPasswordType = ""
			}

			// netflow | Bool| [fabricData]| false
			if !ele1.Netflow.IsNull() && !ele1.Netflow.IsUnknown() {
				//-----inline nested----
				data1.FabricData.Netflow = new(bool)
				*data1.FabricData.Netflow = ele1.Netflow.ValueBool()
			} else {
				data1.FabricData.Netflow = nil
			}

			// netflow_monitor | String| [fabricData]| false
			if !ele1.NetflowMonitor.IsNull() && !ele1.NetflowMonitor.IsUnknown() {
				//-----inline nested----
				data1.FabricData.NetflowMonitor = ele1.NetflowMonitor.ValueString()
			} else {
				data1.FabricData.NetflowMonitor = ""
			}

			// trm | Bool| [fabricData trmData]| false
			if !ele1.Trm.IsNull() && !ele1.Trm.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.Trm = new(bool)
				*data1.FabricData.TrmData.Trm = ele1.Trm.ValueBool()
			} else {
				data1.FabricData.TrmData.Trm = nil
			}

			// no_rp | Bool| [fabricData trmData]| false
			if !ele1.NoRp.IsNull() && !ele1.NoRp.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.NoRp = new(bool)
				*data1.FabricData.TrmData.NoRp = ele1.NoRp.ValueBool()
			} else {
				data1.FabricData.TrmData.NoRp = nil
			}

			// rp_external | Bool| [fabricData trmData]| false
			if !ele1.RpExternal.IsNull() && !ele1.RpExternal.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.RpExternal = new(bool)
				*data1.FabricData.TrmData.RpExternal = ele1.RpExternal.ValueBool()
			} else {
				data1.FabricData.TrmData.RpExternal = nil
			}

			// rp_address | String| [fabricData trmData]| false
			if !ele1.RpAddress.IsNull() && !ele1.RpAddress.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.RpAddress = ele1.RpAddress.ValueString()
			} else {
				data1.FabricData.TrmData.RpAddress = ""
			}

			// rp_loopback_id | Int64| [fabricData trmData]| false
			if !ele1.RpLoopbackId.IsNull() && !ele1.RpLoopbackId.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.RpLoopbackId = new(int64)
				*data1.FabricData.TrmData.RpLoopbackId = ele1.RpLoopbackId.ValueInt64()

			} else {
				data1.FabricData.TrmData.RpLoopbackId = nil
			}

			// underlay_multicast_address | String| [fabricData trmData]| false
			if !ele1.UnderlayMulticastAddress.IsNull() && !ele1.UnderlayMulticastAddress.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.UnderlayMulticastAddress = ele1.UnderlayMulticastAddress.ValueString()
			} else {
				data1.FabricData.TrmData.UnderlayMulticastAddress = ""
			}

			// overlay_multicast_groups | String| [fabricData trmData]| false
			if !ele1.OverlayMulticastGroups.IsNull() && !ele1.OverlayMulticastGroups.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.OverlayMulticastGroups = ele1.OverlayMulticastGroups.ValueString()
			} else {
				data1.FabricData.TrmData.OverlayMulticastGroups = ""
			}

			// route_target_import_mvpn | List:String| [fabricData trmData]| false
			if !ele1.RouteTargetImportMvpn.IsNull() && !ele1.RouteTargetImportMvpn.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.RouteTargetImportMvpn.Elements()))
				dg := ele1.RouteTargetImportMvpn.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.FabricData.TrmData.RouteTargetImportMvpn = make([]string, len(listStringData))
				copy(data1.FabricData.TrmData.RouteTargetImportMvpn, listStringData)
			}

			// route_target_export_mvpn | List:String| [fabricData trmData]| false
			if !ele1.RouteTargetExportMvpn.IsNull() && !ele1.RouteTargetExportMvpn.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.RouteTargetExportMvpn.Elements()))
				dg := ele1.RouteTargetExportMvpn.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.FabricData.TrmData.RouteTargetExportMvpn = make([]string, len(listStringData))
				copy(data1.FabricData.TrmData.RouteTargetExportMvpn, listStringData)
			}

			// mvpn_inter_as | Bool| [fabricData trmData]| false
			if !ele1.MvpnInterAs.IsNull() && !ele1.MvpnInterAs.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.MvpnInterAs = new(bool)
				*data1.FabricData.TrmData.MvpnInterAs = ele1.MvpnInterAs.ValueBool()
			} else {
				data1.FabricData.TrmData.MvpnInterAs = nil
			}

			// ipv6_trm | Bool| [fabricData trmData]| false
			if !ele1.Ipv6Trm.IsNull() && !ele1.Ipv6Trm.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.Ipv6Trm = new(bool)
				*data1.FabricData.TrmData.Ipv6Trm = ele1.Ipv6Trm.ValueBool()
			} else {
				data1.FabricData.TrmData.Ipv6Trm = nil
			}

			// ipv6_no_rp | Bool| [fabricData trmData]| false
			if !ele1.Ipv6NoRp.IsNull() && !ele1.Ipv6NoRp.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.Ipv6NoRp = new(bool)
				*data1.FabricData.TrmData.Ipv6NoRp = ele1.Ipv6NoRp.ValueBool()
			} else {
				data1.FabricData.TrmData.Ipv6NoRp = nil
			}

			// ipv6_rp_external | Bool| [fabricData trmData]| false
			if !ele1.Ipv6RpExternal.IsNull() && !ele1.Ipv6RpExternal.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.Ipv6RpExternal = new(bool)
				*data1.FabricData.TrmData.Ipv6RpExternal = ele1.Ipv6RpExternal.ValueBool()
			} else {
				data1.FabricData.TrmData.Ipv6RpExternal = nil
			}

			// ipv6_rp_address | String| [fabricData trmData]| false
			if !ele1.Ipv6RpAddress.IsNull() && !ele1.Ipv6RpAddress.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.Ipv6RpAddress = ele1.Ipv6RpAddress.ValueString()
			} else {
				data1.FabricData.TrmData.Ipv6RpAddress = ""
			}

			// ipv6_overlay_multicast_group | String| [fabricData trmData]| false
			if !ele1.Ipv6OverlayMulticastGroup.IsNull() && !ele1.Ipv6OverlayMulticastGroup.IsUnknown() {
				//-----inline nested----
				data1.FabricData.TrmData.Ipv6OverlayMulticastGroup = ele1.Ipv6OverlayMulticastGroup.ValueString()
			} else {
				data1.FabricData.TrmData.Ipv6OverlayMulticastGroup = ""
			}

			// deploy_attachments | Bool| []| false
			if !ele1.DeployAttachments.IsNull() && !ele1.DeployAttachments.IsUnknown() {

				data1.DeployAttachments = ele1.DeployAttachments.ValueBool()

			}

			// attachments | MapNested| []| false

			if !ele1.Attachments.IsNull() && !ele1.Attachments.IsUnknown() {
				elements2 := make(map[string]AttachmentsValue, len(ele1.Attachments.Elements()))

				data1.Attachments = make(map[string]NDFCAttachmentsValue)

				diag := ele1.Attachments.ElementsAs(context.Background(), &elements2, false)
				if diag != nil {
					panic(diag)
				}
				for k2, ele2 := range elements2 {
					data2 := new(NDFCAttachmentsValue)

					// vrf_name | String| []| true

					// switch_id | String| []| true

					// peer_switch_id | String| []| true

					// switch_name | String| []| false

					// vlan | Int64| []| false

					// attach_state | String| []| false

					// attached | Bool| []| false

					// freeform_config | String| []| false
					if !ele2.FreeformConfig.IsNull() && !ele2.FreeformConfig.IsUnknown() {

						data2.FreeformConfig = ele2.FreeformConfig.ValueString()
					} else {
						data2.FreeformConfig = ""
					}

					// loopback_id | Int64| [instanceValues]| false
					if !ele2.LoopbackId.IsNull() && !ele2.LoopbackId.IsUnknown() {
						//-----inline nested----
						data2.InstanceValues.LoopbackId = new(int64)
						*data2.InstanceValues.LoopbackId = ele2.LoopbackId.ValueInt64()

					} else {
						data2.InstanceValues.LoopbackId = nil
					}

					// loopback_ipv4 | String| [instanceValues]| false
					if !ele2.LoopbackIpv4.IsNull() && !ele2.LoopbackIpv4.IsUnknown() {
						//-----inline nested----
						data2.InstanceValues.LoopbackIpv4 = ele2.LoopbackIpv4.ValueString()
					} else {
						data2.InstanceValues.LoopbackIpv4 = ""
					}

					// loopback_ipv6 | String| [instanceValues]| false
					if !ele2.LoopbackIpv6.IsNull() && !ele2.LoopbackIpv6.IsUnknown() {
						//-----inline nested----
						data2.InstanceValues.LoopbackIpv6 = ele2.LoopbackIpv6.ValueString()
					} else {
						data2.InstanceValues.LoopbackIpv6 = ""
					}

					// route_target_import | List:String| [instanceValues]| false
					if !ele2.RouteTargetImport.IsNull() && !ele2.RouteTargetImport.IsUnknown() {
						//-----inline nested----
						listStringData := make([]string, len(ele2.RouteTargetImport.Elements()))
						dg := ele2.RouteTargetImport.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.InstanceValues.RouteTargetImport = make([]string, len(listStringData))
						copy(data2.InstanceValues.RouteTargetImport, listStringData)
					}

					// route_target_export | List:String| [instanceValues]| false
					if !ele2.RouteTargetExport.IsNull() && !ele2.RouteTargetExport.IsUnknown() {
						//-----inline nested----
						listStringData := make([]string, len(ele2.RouteTargetExport.Elements()))
						dg := ele2.RouteTargetExport.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.InstanceValues.RouteTargetExport = make([]string, len(listStringData))
						copy(data2.InstanceValues.RouteTargetExport, listStringData)
					}

					// route_target_import_evpn | List:String| [instanceValues]| false
					if !ele2.RouteTargetImportEvpn.IsNull() && !ele2.RouteTargetImportEvpn.IsUnknown() {
						//-----inline nested----
						listStringData := make([]string, len(ele2.RouteTargetImportEvpn.Elements()))
						dg := ele2.RouteTargetImportEvpn.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.InstanceValues.RouteTargetImportEvpn = make([]string, len(listStringData))
						copy(data2.InstanceValues.RouteTargetImportEvpn, listStringData)
					}

					// route_target_export_evpn | List:String| [instanceValues]| false
					if !ele2.RouteTargetExportEvpn.IsNull() && !ele2.RouteTargetExportEvpn.IsUnknown() {
						//-----inline nested----
						listStringData := make([]string, len(ele2.RouteTargetExportEvpn.Elements()))
						dg := ele2.RouteTargetExportEvpn.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.InstanceValues.RouteTargetExportEvpn = make([]string, len(listStringData))
						copy(data2.InstanceValues.RouteTargetExportEvpn, listStringData)
					}

					// enable_vrf_vpn_route_leaking | Bool| [instanceValues]| false
					if !ele2.EnableVrfVpnRouteLeaking.IsNull() && !ele2.EnableVrfVpnRouteLeaking.IsUnknown() {
						//-----inline nested----
						data2.InstanceValues.EnableVrfVpnRouteLeaking = new(bool)
						*data2.InstanceValues.EnableVrfVpnRouteLeaking = ele2.EnableVrfVpnRouteLeaking.ValueBool()
					} else {
						data2.InstanceValues.EnableVrfVpnRouteLeaking = nil
					}

					data1.Attachments[k2] = *data2

				}
			}

			data.Vrfs[k1] = *data1

		}
	}

	return data
}
