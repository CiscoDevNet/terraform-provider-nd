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
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type NDFCInterfaceVpcModel struct {
	Id         string                         `json:"-"`
	FabricName string                         `json:"-"`
	SwitchId   string                         `json:"-"`
	Deploy     bool                           `json:"-"`
	Interfaces map[string]NDFCInterfacesValue `json:"interfaces,omitempty"`
}

type NDFCInterfacesValue struct {
	InterfaceName string              `json:"interfaceName,omitempty"`
	InterfaceType string              `json:"interfaceType,omitempty"`
	SwitchId      string              `json:"switchId,omitempty"`
	ConfigData    NDFCConfigDataValue `json:"configData,omitempty"`
}

type NDFCConfigDataValue struct {
	Mode      string                       `json:"mode,omitempty"`
	NetworkOS NDFCConfigDataNetworkOSValue `json:"networkOS,omitempty"`
}

type NDFCConfigDataNetworkOSValue struct {
	NetworkOsType string                   `json:"networkOSType,omitempty"`
	Policy        NDFCNetworkOSPolicyValue `json:"policy,omitempty"`
}

type NDFCNetworkOSPolicyValue struct {
	PolicyType                    string                       `json:"policyType,omitempty"`
	TemplateName                  string                       `json:"templateName,omitempty"`
	TemplateConfig                map[string]string            `json:"templateConfig,omitempty"`
	AccessVlan                    *int64                       `json:"accessVlan,omitempty"`
	AdminState                    *bool                        `json:"adminState,omitempty"`
	AllowedVlans                  string                       `json:"allowedVlans,omitempty"`
	Bandwidth                     *int64                       `json:"bandwidth,omitempty"`
	BpduFilter                    string                       `json:"bpduFilter,omitempty"`
	BpduGuard                     string                       `json:"bpduGuard,omitempty"`
	Cdp                           *bool                        `json:"cdp,omitempty"`
	CopyDescription               *bool                        `json:"copyDescription,omitempty"`
	Description                   string                       `json:"description,omitempty"`
	DuplexMode                    string                       `json:"duplexMode,omitempty"`
	ExtraConfig                   string                       `json:"extraConfig,omitempty"`
	FexId                         *int64                       `json:"fexId,omitempty"`
	InheritBandwidth              *int64                       `json:"inheritBandwidth,omitempty"`
	LacpPortPriority              *int64                       `json:"lacpPortPriority,omitempty"`
	LacpRate                      string                       `json:"lacpRate,omitempty"`
	LacpSuspend                   *bool                        `json:"lacpSuspend,omitempty"`
	LacpVpcConvergence            *bool                        `json:"lacpVpcConvergence,omitempty"`
	LinkType                      string                       `json:"linkType,omitempty"`
	MirrorConfig                  *bool                        `json:"mirrorConfig,omitempty"`
	Mtu                           string                       `json:"mtu,omitempty"`
	NativeVlan                    *int64                       `json:"nativeVlan,omitempty"`
	NbrInterfaceName              string                       `json:"nbrInterfaceName,omitempty"`
	NbrSwitchId                   string                       `json:"nbrSwitchId,omitempty"`
	NegotiateAuto                 *bool                        `json:"negotiateAuto,omitempty"`
	Netflow                       *bool                        `json:"netflow,omitempty"`
	NetflowMonitor                string                       `json:"netflowMonitor,omitempty"`
	NetflowSampler                string                       `json:"netflowSampler,omitempty"`
	Peer1PortChannelConfiguration string                       `json:"peer1PortChannelConfiguration,omitempty"`
	Peer1PortChannelDescription   string                       `json:"peer1PortChannelDescription,omitempty"`
	Peer1PortChannelId            *int64                       `json:"peer1PortChannelId,omitempty"`
	Peer2PortChannelConfiguration string                       `json:"peer2PortChannelConfiguration,omitempty"`
	Peer2PortChannelDescription   string                       `json:"peer2PortChannelDescription,omitempty"`
	Peer2PortChannelId            *int64                       `json:"peer2PortChannelId,omitempty"`
	PeerSwitchId                  string                       `json:"peerSwitchId,omitempty"`
	Peer1MemberPorts              []string                     `json:"peer1MemberPorts,omitempty"`
	Peer2MemberPorts              []string                     `json:"peer2MemberPorts,omitempty"`
	Pfc                           *bool                        `json:"pfc,omitempty"`
	PortChannelConfiguration      string                       `json:"portChannelConfiguration,omitempty"`
	PortChannelDescription        string                       `json:"portChannelDescription,omitempty"`
	PortChannelId                 string                       `json:"portChannelId,omitempty"`
	PortChannelMode               string                       `json:"portChannelMode,omitempty"`
	PortTypeEdgeTrunk             *bool                        `json:"portTypeEdgeTrunk,omitempty"`
	PtpVlan                       *int64                       `json:"ptpVlan,omitempty"`
	PvlanAllowedVlans             string                       `json:"pvlanAllowedVlans,omitempty"`
	PvlanMode                     string                       `json:"pvlanMode,omitempty"`
	PvlanNativeVlan               *int64                       `json:"pvlanNativeVlan,omitempty"`
	Qos                           *bool                        `json:"qos,omitempty"`
	QosPolicy                     string                       `json:"qosPolicy,omitempty"`
	QueuingPolicy                 string                       `json:"queuingPolicy,omitempty"`
	Speed                         string                       `json:"speed,omitempty"`
	StormControl                  *bool                        `json:"stormControl,omitempty"`
	StormControlAction            string                       `json:"stormControlAction,omitempty"`
	StormControlBroadcastLevel    *float64                     `json:"stormControlBroadcastLevel,omitempty"`
	StormControlBroadcastLevelPps *int64                       `json:"stormControlBroadcastLevelPps,omitempty"`
	StormControlMulticastLevel    *float64                     `json:"stormControlMulticastLevel,omitempty"`
	StormControlMulticastLevelPps *int64                       `json:"stormControlMulticastLevelPps,omitempty"`
	StormControlUnicastLevel      *float64                     `json:"stormControlUnicastLevel,omitempty"`
	StormControlUnicastLevelPps   *int64                       `json:"stormControlUnicastLevelPps,omitempty"`
	SwitchRole                    string                       `json:"switchRole,omitempty"`
	VlanMapping                   *bool                        `json:"vlanMapping,omitempty"`
	AssociationList               NDFCAssociationListValues    `json:"associationList,omitempty"`
	MappingList                   NDFCMappingListValues        `json:"mappingList,omitempty"`
	VlanMappingEntries            NDFCVlanMappingEntriesValues `json:"vlanMappingEntries,omitempty"`
}

type NDFCAssociationListValues []NDFCAssociationListValue

type NDFCAssociationListValue struct {
	PVlan *int64 `json:"pVlan,omitempty"`
	SVlan *int64 `json:"sVlan,omitempty"`
}

type NDFCMappingListValues []NDFCMappingListValue

type NDFCMappingListValue struct {
	PVlan *int64 `json:"pVlan,omitempty"`
	SVlan *int64 `json:"sVlan,omitempty"`
}

type NDFCVlanMappingEntriesValues []NDFCVlanMappingEntriesValue

type NDFCVlanMappingEntriesValue struct {
	CustomerVlanId      []string `json:"customerVlanId,omitempty"`
	CustomerInnerVlanId *int64   `json:"customerInnerVlanId,omitempty"`
	Dot1qTunnel         *bool    `json:"dot1qTunnel,omitempty"`
	ProviderVlanId      *int64   `json:"providerVlanId,omitempty"`
}

func (v *InterfaceVpcModel) SetModelData(jsonData *NDFCInterfaceVpcModel) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.Id != "" {
		v.Id = types.StringValue(jsonData.Id)
	} else {
		v.Id = types.StringNull()
	}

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

	v.Deploy = types.BoolValue(jsonData.Deploy)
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

func (v *InterfacesValue) SetValue(jsonData *NDFCInterfacesValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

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

	if jsonData.ConfigData.NetworkOS.Policy.AccessVlan != nil {
		v.AccessVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.AccessVlan)
	} else {
		v.AccessVlan = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.AdminState != nil {
		v.AdminState = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.AdminState)
	} else {
		v.AdminState = types.BoolNull()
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

	if jsonData.ConfigData.NetworkOS.Policy.CopyDescription != nil {
		v.CopyDescription = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.CopyDescription)
	} else {
		v.CopyDescription = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Description != "" {
		v.Description = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Description)
	} else {
		v.Description = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.DuplexMode != "" {
		v.DuplexMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.DuplexMode)
	} else {
		v.DuplexMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.ExtraConfig != "" {
		v.ExtraConfig = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.ExtraConfig)
	} else {
		v.ExtraConfig = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.FexId != nil {
		v.FexId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.FexId)
	} else {
		v.FexId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.InheritBandwidth != nil {
		v.InheritBandwidth = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.InheritBandwidth)
	} else {
		v.InheritBandwidth = types.Int64Null()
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

	if jsonData.ConfigData.NetworkOS.Policy.LinkType != "" {
		v.LinkType = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.LinkType)
	} else {
		v.LinkType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.MirrorConfig != nil {
		v.MirrorConfig = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.MirrorConfig)
	} else {
		v.MirrorConfig = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Mtu != "" {
		v.Mtu = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Mtu)
	} else {
		v.Mtu = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.NativeVlan != nil {
		v.NativeVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.NativeVlan)
	} else {
		v.NativeVlan = types.Int64Null()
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

	if jsonData.ConfigData.NetworkOS.Policy.PeerSwitchId != "" {
		v.PeerSwitchId = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PeerSwitchId)
	} else {
		v.PeerSwitchId = types.StringNull()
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

	if jsonData.ConfigData.NetworkOS.Policy.Pfc != nil {
		v.Pfc = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.Pfc)
	} else {
		v.Pfc = types.BoolNull()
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

	if jsonData.ConfigData.NetworkOS.Policy.SwitchRole != "" {
		v.SwitchRole = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.SwitchRole)
	} else {
		v.SwitchRole = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.VlanMapping != nil {
		v.VlanMapping = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.VlanMapping)
	} else {
		v.VlanMapping = types.BoolNull()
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

	return err
}

func (v *AssociationListValue) SetValue(jsonData *NDFCAssociationListValue) diag.Diagnostics {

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

func (v *MappingListValue) SetValue(jsonData *NDFCMappingListValue) diag.Diagnostics {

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

func (v *VlanMappingEntriesValue) SetValue(jsonData *NDFCVlanMappingEntriesValue) diag.Diagnostics {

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

	if jsonData.CustomerInnerVlanId != nil {
		v.CustomerInnerVlanId = types.Int64Value(*jsonData.CustomerInnerVlanId)
	} else {
		v.CustomerInnerVlanId = types.Int64Null()
	}

	if jsonData.Dot1qTunnel != nil {
		v.Dot1qTunnel = types.BoolValue(*jsonData.Dot1qTunnel)

	} else {
		v.Dot1qTunnel = types.BoolNull()
	}

	if jsonData.ProviderVlanId != nil {
		v.ProviderVlanId = types.Int64Value(*jsonData.ProviderVlanId)
	} else {
		v.ProviderVlanId = types.Int64Null()
	}

	return err
}

func (v InterfaceVpcModel) GetModelData() *NDFCInterfaceVpcModel {
	var data = new(NDFCInterfaceVpcModel)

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

	if !v.Deploy.IsNull() && !v.Deploy.IsUnknown() {
		data.Deploy = v.Deploy.ValueBool()
	}

	if !v.Interfaces.IsNull() && !v.Interfaces.IsUnknown() {
		elements1 := make(map[string]InterfacesValue, len(v.Interfaces.Elements()))

		data.Interfaces = make(map[string]NDFCInterfacesValue)

		diag := v.Interfaces.ElementsAs(context.Background(), &elements1, false)
		if diag != nil {
			panic(diag)
		}
		for k1, ele1 := range elements1 {
			data1 := new(NDFCInterfacesValue)

			// interface_name | String| []| true

			// interface_type | String| []| true

			// switch_id | String| []| false
			if !ele1.SwitchId.IsNull() && !ele1.SwitchId.IsUnknown() {

				data1.SwitchId = ele1.SwitchId.ValueString()
			} else {
				data1.SwitchId = ""
			}

			// mode | String| [configData]| false
			if !ele1.Mode.IsNull() && !ele1.Mode.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.Mode = ele1.Mode.ValueString()
			} else {
				data1.ConfigData.Mode = ""
			}

			// network_os_type | String| [configData networkOS]| false
			if !ele1.NetworkOsType.IsNull() && !ele1.NetworkOsType.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.NetworkOsType = ele1.NetworkOsType.ValueString()
			} else {
				data1.ConfigData.NetworkOS.NetworkOsType = ""
			}

			// policy_type | String| [configData networkOS policy]| false
			if !ele1.PolicyType.IsNull() && !ele1.PolicyType.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PolicyType = ele1.PolicyType.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.PolicyType = ""
			}

			// template_name | String| [configData networkOS policy]| false
			if !ele1.TemplateName.IsNull() && !ele1.TemplateName.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.TemplateName = ele1.TemplateName.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.TemplateName = ""
			}

			// template_config | Map:String| [configData networkOS policy]| false
			if !ele1.TemplateConfig.IsNull() && !ele1.TemplateConfig.IsUnknown() {
				//-----inline nested----
				mapStringData := make(map[string]string, len(ele1.TemplateConfig.Elements()))
				dg := ele1.TemplateConfig.ElementsAs(context.Background(), &mapStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.ConfigData.NetworkOS.Policy.TemplateConfig = mapStringData
			}

			// access_vlan | Int64| [configData networkOS policy]| false
			if !ele1.AccessVlan.IsNull() && !ele1.AccessVlan.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.AccessVlan = new(int64)
				*data1.ConfigData.NetworkOS.Policy.AccessVlan = ele1.AccessVlan.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.AccessVlan = nil
			}

			// admin_state | Bool| [configData networkOS policy]| false
			if !ele1.AdminState.IsNull() && !ele1.AdminState.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.AdminState = new(bool)
				*data1.ConfigData.NetworkOS.Policy.AdminState = ele1.AdminState.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.AdminState = nil
			}

			// allowed_vlans | String| [configData networkOS policy]| false
			if !ele1.AllowedVlans.IsNull() && !ele1.AllowedVlans.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.AllowedVlans = ele1.AllowedVlans.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.AllowedVlans = ""
			}

			// bandwidth | Int64| [configData networkOS policy]| false
			if !ele1.Bandwidth.IsNull() && !ele1.Bandwidth.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Bandwidth = new(int64)
				*data1.ConfigData.NetworkOS.Policy.Bandwidth = ele1.Bandwidth.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.Bandwidth = nil
			}

			// bpdu_filter | String| [configData networkOS policy]| false
			if !ele1.BpduFilter.IsNull() && !ele1.BpduFilter.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.BpduFilter = ele1.BpduFilter.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.BpduFilter = ""
			}

			// bpdu_guard | String| [configData networkOS policy]| false
			if !ele1.BpduGuard.IsNull() && !ele1.BpduGuard.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.BpduGuard = ele1.BpduGuard.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.BpduGuard = ""
			}

			// cdp | Bool| [configData networkOS policy]| false
			if !ele1.Cdp.IsNull() && !ele1.Cdp.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Cdp = new(bool)
				*data1.ConfigData.NetworkOS.Policy.Cdp = ele1.Cdp.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.Cdp = nil
			}

			// copy_description | Bool| [configData networkOS policy]| false
			if !ele1.CopyDescription.IsNull() && !ele1.CopyDescription.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.CopyDescription = new(bool)
				*data1.ConfigData.NetworkOS.Policy.CopyDescription = ele1.CopyDescription.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.CopyDescription = nil
			}

			// description | String| [configData networkOS policy]| false
			if !ele1.Description.IsNull() && !ele1.Description.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Description = ele1.Description.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Description = ""
			}

			// duplex_mode | String| [configData networkOS policy]| false
			if !ele1.DuplexMode.IsNull() && !ele1.DuplexMode.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.DuplexMode = ele1.DuplexMode.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.DuplexMode = ""
			}

			// extra_config | String| [configData networkOS policy]| false
			if !ele1.ExtraConfig.IsNull() && !ele1.ExtraConfig.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.ExtraConfig = ele1.ExtraConfig.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.ExtraConfig = ""
			}

			// fex_id | Int64| [configData networkOS policy]| false
			if !ele1.FexId.IsNull() && !ele1.FexId.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.FexId = new(int64)
				*data1.ConfigData.NetworkOS.Policy.FexId = ele1.FexId.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.FexId = nil
			}

			// inherit_bandwidth | Int64| [configData networkOS policy]| false
			if !ele1.InheritBandwidth.IsNull() && !ele1.InheritBandwidth.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.InheritBandwidth = new(int64)
				*data1.ConfigData.NetworkOS.Policy.InheritBandwidth = ele1.InheritBandwidth.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.InheritBandwidth = nil
			}

			// lacp_port_priority | Int64| [configData networkOS policy]| false
			if !ele1.LacpPortPriority.IsNull() && !ele1.LacpPortPriority.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.LacpPortPriority = new(int64)
				*data1.ConfigData.NetworkOS.Policy.LacpPortPriority = ele1.LacpPortPriority.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.LacpPortPriority = nil
			}

			// lacp_rate | String| [configData networkOS policy]| false
			if !ele1.LacpRate.IsNull() && !ele1.LacpRate.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.LacpRate = ele1.LacpRate.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.LacpRate = ""
			}

			// lacp_suspend | Bool| [configData networkOS policy]| false
			if !ele1.LacpSuspend.IsNull() && !ele1.LacpSuspend.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.LacpSuspend = new(bool)
				*data1.ConfigData.NetworkOS.Policy.LacpSuspend = ele1.LacpSuspend.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.LacpSuspend = nil
			}

			// lacp_vpc_convergence | Bool| [configData networkOS policy]| false
			if !ele1.LacpVpcConvergence.IsNull() && !ele1.LacpVpcConvergence.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.LacpVpcConvergence = new(bool)
				*data1.ConfigData.NetworkOS.Policy.LacpVpcConvergence = ele1.LacpVpcConvergence.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.LacpVpcConvergence = nil
			}

			// link_type | String| [configData networkOS policy]| false
			if !ele1.LinkType.IsNull() && !ele1.LinkType.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.LinkType = ele1.LinkType.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.LinkType = ""
			}

			// mirror_config | Bool| [configData networkOS policy]| false
			if !ele1.MirrorConfig.IsNull() && !ele1.MirrorConfig.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.MirrorConfig = new(bool)
				*data1.ConfigData.NetworkOS.Policy.MirrorConfig = ele1.MirrorConfig.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.MirrorConfig = nil
			}

			// mtu | String| [configData networkOS policy]| false
			if !ele1.Mtu.IsNull() && !ele1.Mtu.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Mtu = ele1.Mtu.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Mtu = ""
			}

			// native_vlan | Int64| [configData networkOS policy]| false
			if !ele1.NativeVlan.IsNull() && !ele1.NativeVlan.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.NativeVlan = new(int64)
				*data1.ConfigData.NetworkOS.Policy.NativeVlan = ele1.NativeVlan.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.NativeVlan = nil
			}

			// nbr_interface_name | String| [configData networkOS policy]| false
			if !ele1.NbrInterfaceName.IsNull() && !ele1.NbrInterfaceName.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.NbrInterfaceName = ele1.NbrInterfaceName.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.NbrInterfaceName = ""
			}

			// nbr_switch_id | String| [configData networkOS policy]| false
			if !ele1.NbrSwitchId.IsNull() && !ele1.NbrSwitchId.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.NbrSwitchId = ele1.NbrSwitchId.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.NbrSwitchId = ""
			}

			// negotiate_auto | Bool| [configData networkOS policy]| false
			if !ele1.NegotiateAuto.IsNull() && !ele1.NegotiateAuto.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.NegotiateAuto = new(bool)
				*data1.ConfigData.NetworkOS.Policy.NegotiateAuto = ele1.NegotiateAuto.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.NegotiateAuto = nil
			}

			// netflow | Bool| [configData networkOS policy]| false
			if !ele1.Netflow.IsNull() && !ele1.Netflow.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Netflow = new(bool)
				*data1.ConfigData.NetworkOS.Policy.Netflow = ele1.Netflow.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.Netflow = nil
			}

			// netflow_monitor | String| [configData networkOS policy]| false
			if !ele1.NetflowMonitor.IsNull() && !ele1.NetflowMonitor.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.NetflowMonitor = ele1.NetflowMonitor.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.NetflowMonitor = ""
			}

			// netflow_sampler | String| [configData networkOS policy]| false
			if !ele1.NetflowSampler.IsNull() && !ele1.NetflowSampler.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.NetflowSampler = ele1.NetflowSampler.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.NetflowSampler = ""
			}

			// peer1_port_channel_configuration | String| [configData networkOS policy]| false
			if !ele1.Peer1PortChannelConfiguration.IsNull() && !ele1.Peer1PortChannelConfiguration.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration = ele1.Peer1PortChannelConfiguration.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Peer1PortChannelConfiguration = ""
			}

			// peer1_port_channel_description | String| [configData networkOS policy]| false
			if !ele1.Peer1PortChannelDescription.IsNull() && !ele1.Peer1PortChannelDescription.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription = ele1.Peer1PortChannelDescription.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Peer1PortChannelDescription = ""
			}

			// peer1_port_channel_id | Int64| [configData networkOS policy]| false
			if !ele1.Peer1PortChannelId.IsNull() && !ele1.Peer1PortChannelId.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Peer1PortChannelId = new(int64)
				*data1.ConfigData.NetworkOS.Policy.Peer1PortChannelId = ele1.Peer1PortChannelId.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.Peer1PortChannelId = nil
			}

			// peer2_port_channel_configuration | String| [configData networkOS policy]| false
			if !ele1.Peer2PortChannelConfiguration.IsNull() && !ele1.Peer2PortChannelConfiguration.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration = ele1.Peer2PortChannelConfiguration.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Peer2PortChannelConfiguration = ""
			}

			// peer2_port_channel_description | String| [configData networkOS policy]| false
			if !ele1.Peer2PortChannelDescription.IsNull() && !ele1.Peer2PortChannelDescription.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription = ele1.Peer2PortChannelDescription.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription = ""
			}

			// peer2_port_channel_id | Int64| [configData networkOS policy]| false
			if !ele1.Peer2PortChannelId.IsNull() && !ele1.Peer2PortChannelId.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Peer2PortChannelId = new(int64)
				*data1.ConfigData.NetworkOS.Policy.Peer2PortChannelId = ele1.Peer2PortChannelId.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.Peer2PortChannelId = nil
			}

			// peer_switch_id | String| [configData networkOS policy]| false
			if !ele1.PeerSwitchId.IsNull() && !ele1.PeerSwitchId.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PeerSwitchId = ele1.PeerSwitchId.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.PeerSwitchId = ""
			}

			// peer1_member_ports | List:String| [configData networkOS policy]| false
			if !ele1.Peer1MemberPorts.IsNull() && !ele1.Peer1MemberPorts.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.Peer1MemberPorts.Elements()))
				dg := ele1.Peer1MemberPorts.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.ConfigData.NetworkOS.Policy.Peer1MemberPorts = make([]string, len(listStringData))
				copy(data1.ConfigData.NetworkOS.Policy.Peer1MemberPorts, listStringData)
			}

			// peer2_member_ports | List:String| [configData networkOS policy]| false
			if !ele1.Peer2MemberPorts.IsNull() && !ele1.Peer2MemberPorts.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.Peer2MemberPorts.Elements()))
				dg := ele1.Peer2MemberPorts.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.ConfigData.NetworkOS.Policy.Peer2MemberPorts = make([]string, len(listStringData))
				copy(data1.ConfigData.NetworkOS.Policy.Peer2MemberPorts, listStringData)
			}

			// pfc | Bool| [configData networkOS policy]| false
			if !ele1.Pfc.IsNull() && !ele1.Pfc.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Pfc = new(bool)
				*data1.ConfigData.NetworkOS.Policy.Pfc = ele1.Pfc.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.Pfc = nil
			}

			// port_channel_configuration | String| [configData networkOS policy]| false
			if !ele1.PortChannelConfiguration.IsNull() && !ele1.PortChannelConfiguration.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PortChannelConfiguration = ele1.PortChannelConfiguration.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.PortChannelConfiguration = ""
			}

			// port_channel_description | String| [configData networkOS policy]| false
			if !ele1.PortChannelDescription.IsNull() && !ele1.PortChannelDescription.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PortChannelDescription = ele1.PortChannelDescription.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.PortChannelDescription = ""
			}

			// port_channel_id | String| [configData networkOS policy]| false
			if !ele1.PortChannelId.IsNull() && !ele1.PortChannelId.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PortChannelId = ele1.PortChannelId.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.PortChannelId = ""
			}

			// port_channel_mode | String| [configData networkOS policy]| false
			if !ele1.PortChannelMode.IsNull() && !ele1.PortChannelMode.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PortChannelMode = ele1.PortChannelMode.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.PortChannelMode = ""
			}

			// port_type_edge_trunk | Bool| [configData networkOS policy]| false
			if !ele1.PortTypeEdgeTrunk.IsNull() && !ele1.PortTypeEdgeTrunk.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk = new(bool)
				*data1.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk = ele1.PortTypeEdgeTrunk.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.PortTypeEdgeTrunk = nil
			}

			// ptp_vlan | Int64| [configData networkOS policy]| false
			if !ele1.PtpVlan.IsNull() && !ele1.PtpVlan.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PtpVlan = new(int64)
				*data1.ConfigData.NetworkOS.Policy.PtpVlan = ele1.PtpVlan.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.PtpVlan = nil
			}

			// pvlan_allowed_vlans | String| [configData networkOS policy]| false
			if !ele1.PvlanAllowedVlans.IsNull() && !ele1.PvlanAllowedVlans.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PvlanAllowedVlans = ele1.PvlanAllowedVlans.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.PvlanAllowedVlans = ""
			}

			// pvlan_mode | String| [configData networkOS policy]| false
			if !ele1.PvlanMode.IsNull() && !ele1.PvlanMode.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PvlanMode = ele1.PvlanMode.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.PvlanMode = ""
			}

			// pvlan_native_vlan | Int64| [configData networkOS policy]| false
			if !ele1.PvlanNativeVlan.IsNull() && !ele1.PvlanNativeVlan.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PvlanNativeVlan = new(int64)
				*data1.ConfigData.NetworkOS.Policy.PvlanNativeVlan = ele1.PvlanNativeVlan.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.PvlanNativeVlan = nil
			}

			// qos | Bool| [configData networkOS policy]| false
			if !ele1.Qos.IsNull() && !ele1.Qos.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Qos = new(bool)
				*data1.ConfigData.NetworkOS.Policy.Qos = ele1.Qos.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.Qos = nil
			}

			// qos_policy | String| [configData networkOS policy]| false
			if !ele1.QosPolicy.IsNull() && !ele1.QosPolicy.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.QosPolicy = ele1.QosPolicy.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.QosPolicy = ""
			}

			// queuing_policy | String| [configData networkOS policy]| false
			if !ele1.QueuingPolicy.IsNull() && !ele1.QueuingPolicy.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.QueuingPolicy = ele1.QueuingPolicy.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.QueuingPolicy = ""
			}

			// speed | String| [configData networkOS policy]| false
			if !ele1.Speed.IsNull() && !ele1.Speed.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Speed = ele1.Speed.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Speed = ""
			}

			// storm_control | Bool| [configData networkOS policy]| false
			if !ele1.StormControl.IsNull() && !ele1.StormControl.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.StormControl = new(bool)
				*data1.ConfigData.NetworkOS.Policy.StormControl = ele1.StormControl.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.StormControl = nil
			}

			// storm_control_action | String| [configData networkOS policy]| false
			if !ele1.StormControlAction.IsNull() && !ele1.StormControlAction.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.StormControlAction = ele1.StormControlAction.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.StormControlAction = ""
			}

			// storm_control_broadcast_level | Float64| [configData networkOS policy]| false
			if !ele1.StormControlBroadcastLevel.IsNull() && !ele1.StormControlBroadcastLevel.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel = new(float64)
				*data1.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel = ele1.StormControlBroadcastLevel.ValueFloat64()
			} else {
				data1.ConfigData.NetworkOS.Policy.StormControlBroadcastLevel = nil
			}

			// storm_control_broadcast_level_pps | Int64| [configData networkOS policy]| false
			if !ele1.StormControlBroadcastLevelPps.IsNull() && !ele1.StormControlBroadcastLevelPps.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps = new(int64)
				*data1.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps = ele1.StormControlBroadcastLevelPps.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.StormControlBroadcastLevelPps = nil
			}

			// storm_control_multicast_level | Float64| [configData networkOS policy]| false
			if !ele1.StormControlMulticastLevel.IsNull() && !ele1.StormControlMulticastLevel.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.StormControlMulticastLevel = new(float64)
				*data1.ConfigData.NetworkOS.Policy.StormControlMulticastLevel = ele1.StormControlMulticastLevel.ValueFloat64()
			} else {
				data1.ConfigData.NetworkOS.Policy.StormControlMulticastLevel = nil
			}

			// storm_control_multicast_level_pps | Int64| [configData networkOS policy]| false
			if !ele1.StormControlMulticastLevelPps.IsNull() && !ele1.StormControlMulticastLevelPps.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps = new(int64)
				*data1.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps = ele1.StormControlMulticastLevelPps.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.StormControlMulticastLevelPps = nil
			}

			// storm_control_unicast_level | Float64| [configData networkOS policy]| false
			if !ele1.StormControlUnicastLevel.IsNull() && !ele1.StormControlUnicastLevel.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.StormControlUnicastLevel = new(float64)
				*data1.ConfigData.NetworkOS.Policy.StormControlUnicastLevel = ele1.StormControlUnicastLevel.ValueFloat64()
			} else {
				data1.ConfigData.NetworkOS.Policy.StormControlUnicastLevel = nil
			}

			// storm_control_unicast_level_pps | Int64| [configData networkOS policy]| false
			if !ele1.StormControlUnicastLevelPps.IsNull() && !ele1.StormControlUnicastLevelPps.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps = new(int64)
				*data1.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps = ele1.StormControlUnicastLevelPps.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.StormControlUnicastLevelPps = nil
			}

			// switch_role | String| [configData networkOS policy]| false
			if !ele1.SwitchRole.IsNull() && !ele1.SwitchRole.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.SwitchRole = ele1.SwitchRole.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.SwitchRole = ""
			}

			// vlan_mapping | Bool| [configData networkOS policy]| false
			if !ele1.VlanMapping.IsNull() && !ele1.VlanMapping.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.VlanMapping = new(bool)
				*data1.ConfigData.NetworkOS.Policy.VlanMapping = ele1.VlanMapping.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.VlanMapping = nil
			}

			// association_list | List| [configData networkOS policy]| false//-----inline nested----

			if !ele1.AssociationList.IsNull() && !ele1.AssociationList.IsUnknown() {

				data1.ConfigData.NetworkOS.Policy.AssociationList = make([]NDFCAssociationListValue, len(ele1.AssociationList.Elements()))

				elements2 := make([]AssociationListValue, len(ele1.AssociationList.Elements()))
				diag := ele1.AssociationList.ElementsAs(context.Background(), &elements2, false)
				if diag.HasError() {
					panic(diag.Errors())
				}
				for i2, ele2 := range elements2 {
					data2 := new(NDFCAssociationListValue)

					if !ele2.PVlan.IsNull() && !ele2.PVlan.IsUnknown() {
						data2.PVlan = new(int64)
						*data2.PVlan = ele2.PVlan.ValueInt64()

					} else {
						data2.PVlan = nil
					}
					data1.ConfigData.NetworkOS.Policy.AssociationList[i2] = *data2
					if !ele2.SVlan.IsNull() && !ele2.SVlan.IsUnknown() {
						data2.SVlan = new(int64)
						*data2.SVlan = ele2.SVlan.ValueInt64()

					} else {
						data2.SVlan = nil
					}
					data1.ConfigData.NetworkOS.Policy.AssociationList[i2] = *data2
				}
			}

			// mapping_list | List| [configData networkOS policy]| false//-----inline nested----

			if !ele1.MappingList.IsNull() && !ele1.MappingList.IsUnknown() {

				data1.ConfigData.NetworkOS.Policy.MappingList = make([]NDFCMappingListValue, len(ele1.MappingList.Elements()))

				elements2 := make([]MappingListValue, len(ele1.MappingList.Elements()))
				diag := ele1.MappingList.ElementsAs(context.Background(), &elements2, false)
				if diag.HasError() {
					panic(diag.Errors())
				}
				for i2, ele2 := range elements2 {
					data2 := new(NDFCMappingListValue)

					if !ele2.PVlan.IsNull() && !ele2.PVlan.IsUnknown() {
						data2.PVlan = new(int64)
						*data2.PVlan = ele2.PVlan.ValueInt64()

					} else {
						data2.PVlan = nil
					}
					data1.ConfigData.NetworkOS.Policy.MappingList[i2] = *data2
					if !ele2.SVlan.IsNull() && !ele2.SVlan.IsUnknown() {
						data2.SVlan = new(int64)
						*data2.SVlan = ele2.SVlan.ValueInt64()

					} else {
						data2.SVlan = nil
					}
					data1.ConfigData.NetworkOS.Policy.MappingList[i2] = *data2
				}
			}

			// vlan_mapping_entries | List| [configData networkOS policy]| false//-----inline nested----

			if !ele1.VlanMappingEntries.IsNull() && !ele1.VlanMappingEntries.IsUnknown() {

				data1.ConfigData.NetworkOS.Policy.VlanMappingEntries = make([]NDFCVlanMappingEntriesValue, len(ele1.VlanMappingEntries.Elements()))

				elements2 := make([]VlanMappingEntriesValue, len(ele1.VlanMappingEntries.Elements()))
				diag := ele1.VlanMappingEntries.ElementsAs(context.Background(), &elements2, false)
				if diag.HasError() {
					panic(diag.Errors())
				}
				for i2, ele2 := range elements2 {
					data2 := new(NDFCVlanMappingEntriesValue)

					if !ele2.CustomerVlanId.IsNull() && !ele2.CustomerVlanId.IsUnknown() {
						listStringData := make([]string, len(ele2.CustomerVlanId.Elements()))
						dg := ele2.CustomerVlanId.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.CustomerVlanId = make([]string, len(listStringData))
						copy(data2.CustomerVlanId, listStringData)
					}
					data1.ConfigData.NetworkOS.Policy.VlanMappingEntries[i2] = *data2
					if !ele2.CustomerInnerVlanId.IsNull() && !ele2.CustomerInnerVlanId.IsUnknown() {
						data2.CustomerInnerVlanId = new(int64)
						*data2.CustomerInnerVlanId = ele2.CustomerInnerVlanId.ValueInt64()

					} else {
						data2.CustomerInnerVlanId = nil
					}
					data1.ConfigData.NetworkOS.Policy.VlanMappingEntries[i2] = *data2
					if !ele2.Dot1qTunnel.IsNull() && !ele2.Dot1qTunnel.IsUnknown() {
						data2.Dot1qTunnel = new(bool)
						*data2.Dot1qTunnel = ele2.Dot1qTunnel.ValueBool()
					} else {
						data2.Dot1qTunnel = nil
					}
					data1.ConfigData.NetworkOS.Policy.VlanMappingEntries[i2] = *data2
					if !ele2.ProviderVlanId.IsNull() && !ele2.ProviderVlanId.IsUnknown() {
						data2.ProviderVlanId = new(int64)
						*data2.ProviderVlanId = ele2.ProviderVlanId.ValueInt64()

					} else {
						data2.ProviderVlanId = nil
					}
					data1.ConfigData.NetworkOS.Policy.VlanMappingEntries[i2] = *data2
				}
			}

			data.Interfaces[k1] = *data1

		}
	}

	return data
}
