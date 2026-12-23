// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package testing

import (
	"fmt"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

// InterfacePortChannelTestResource wraps the shared interface model so that
// GetTFConfigWithSingleResource renders it with the nd_interface_port_channel
// template. nd_interface_ethernet and nd_interface_port_channel share the same
// Go model type, so a wrapper is needed to tell them apart.
type InterfacePortChannelTestResource struct {
	Model *resource_interface_common.NDFCInterfaceCommonModel
}

// PortChannelVlanPair is a primary/secondary VLAN pair for PVLAN association.
type PortChannelVlanPair struct {
	PVlan int64
	SVlan int64
}

// InterfacePortChannelEntry is a convenience struct for building port-channel
// entries in tests. Only fields that are set (non-zero / non-nil) are emitted
// in the generated HCL.
type InterfacePortChannelEntry struct {
	Mode              string
	NetworkOsType     string
	PolicyType        string
	TemplateName      string
	MemberInterfaces  []string
	AdminState        *bool
	Description       string
	Mtu               string
	FreeformConfig    string
	Speed             string
	DuplexMode        string
	AccessVlan        *int64
	AllowedVlans      string
	NativeVlan        *int64
	BpduFilter        string
	BpduGuard         string
	Cdp               *bool
	PortTypeEdgeTrunk *bool
	PortChannelMode   string
	CopyDescription   *bool
	LacpSuspend       *bool
	LacpPortPriority  *int64
	LacpRate          string
	LinkType          string
	NegotiateAuto     *bool
	Monitor           *bool
	Netflow           *bool
	NetflowMonitor    string
	Qos               *bool
	QosPolicy         string
	Ip                string
	Prefix            string
	RoutingTag        string
	VrfInterface      string
	PvlanMode         string
	PvlanAllowedVlans string
	PvlanNativeVlan   *int64
	AssociationList   []PortChannelVlanPair
}

func (e InterfacePortChannelEntry) toNDFCValue() resource_interface_common.NDFCInterfacesValue {
	var assoc resource_interface_common.NDFCAssociationListValues
	for _, p := range e.AssociationList {
		pv, sv := p.PVlan, p.SVlan
		assoc = append(assoc, resource_interface_common.NDFCAssociationListValue{PVlan: &pv, SVlan: &sv})
	}
	return resource_interface_common.NDFCInterfacesValue{
		ConfigData: resource_interface_common.NDFCConfigDataValue{
			Mode: e.Mode,
			NetworkOS: resource_interface_common.NDFCConfigDataNetworkOSValue{
				NetworkOsType: e.NetworkOsType,
				Policy: resource_interface_common.NDFCNetworkOSPolicyValue{
					PolicyType:        e.PolicyType,
					TemplateName:      e.TemplateName,
					MemberInterfaces:  e.MemberInterfaces,
					AdminState:        e.AdminState,
					Description:       e.Description,
					Mtu:               e.Mtu,
					FreeformConfig:    e.FreeformConfig,
					Speed:             e.Speed,
					DuplexMode:        e.DuplexMode,
					AccessVlan:        e.AccessVlan,
					AllowedVlans:      e.AllowedVlans,
					NativeVlan:        e.NativeVlan,
					BpduFilter:        e.BpduFilter,
					BpduGuard:         e.BpduGuard,
					Cdp:               e.Cdp,
					PortTypeEdgeTrunk: e.PortTypeEdgeTrunk,
					PortChannelMode:   e.PortChannelMode,
					CopyDescription:   e.CopyDescription,
					LacpSuspend:       e.LacpSuspend,
					LacpPortPriority:  e.LacpPortPriority,
					LacpRate:          e.LacpRate,
					LinkType:          e.LinkType,
					NegotiateAuto:     e.NegotiateAuto,
					Monitor:           e.Monitor,
					Netflow:           e.Netflow,
					NetflowMonitor:    e.NetflowMonitor,
					Qos:               e.Qos,
					QosPolicy:         e.QosPolicy,
					Ip:                e.Ip,
					Prefix:            e.Prefix,
					RoutingTag:        e.RoutingTag,
					VrfInterface:      e.VrfInterface,
					PvlanMode:         e.PvlanMode,
					PvlanAllowedVlans: e.PvlanAllowedVlans,
					PvlanNativeVlan:   e.PvlanNativeVlan,
					AssociationList:   assoc,
				},
			},
		},
	}
}

// GenerateInterfacePortChannelObject creates a new model holding the given
// port-channel entries.
func GenerateInterfacePortChannelObject(
	obj **resource_interface_common.NDFCInterfaceCommonModel,
	fabricName string,
	switchId string,
	deploy bool,
	interfaces map[string]InterfacePortChannelEntry,
) {
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	model.FabricName = fabricName
	model.SwitchId = switchId
	model.Deploy = deploy
	model.Interfaces = make(map[string]resource_interface_common.NDFCInterfacesValue, len(interfaces))
	for name, entry := range interfaces {
		model.Interfaces[name] = entry.toNDFCValue()
	}
	*obj = model
}

// AddInterfacePortChannel adds (or replaces) a port-channel entry in a model.
// Use RemoveInterface (shared with the ethernet helpers) to delete one.
func AddInterfacePortChannel(
	obj **resource_interface_common.NDFCInterfaceCommonModel,
	name string,
	entry InterfacePortChannelEntry,
) {
	model := *obj
	if model.Interfaces == nil {
		model.Interfaces = make(map[string]resource_interface_common.NDFCInterfacesValue)
	}
	model.Interfaces[name] = entry.toNDFCValue()
}

// ModifyInterfacePortChannelObject changes top-level and per-interface fields
// of an existing model. Top-level keys: "deploy", "fabric_name", "switch_id".
// Per-interface keys use "port-channel601.description" (name.field).
// String fields may be set to "" to drop them from the generated HCL.
func ModifyInterfacePortChannelObject(
	obj **resource_interface_common.NDFCInterfaceCommonModel,
	values map[string]interface{},
) {
	model := *obj
	if model == nil {
		return
	}
	for key, val := range values {
		switch key {
		case "deploy":
			model.Deploy = val.(bool)
		case "fabric_name":
			model.FabricName = val.(string)
		case "switch_id":
			model.SwitchId = val.(string)
		default:
			name, field := splitInterfaceKey(key)
			if name == "" {
				continue
			}
			entry, ok := model.Interfaces[name]
			if !ok {
				continue
			}
			modifyPortChannelEntry(&entry, field, val)
			model.Interfaces[name] = entry
		}
	}
	*obj = model
}

func modifyPortChannelEntry(entry *resource_interface_common.NDFCInterfacesValue, field string, val interface{}) {
	p := &entry.ConfigData.NetworkOS.Policy
	switch field {
	case "mode":
		entry.ConfigData.Mode = val.(string)
	case "network_os_type":
		entry.ConfigData.NetworkOS.NetworkOsType = val.(string)
	case "policy_type":
		p.PolicyType = val.(string)
	case "member_interfaces":
		p.MemberInterfaces = val.([]string)
	case "admin_state":
		v := val.(bool)
		p.AdminState = &v
	case "description":
		p.Description = val.(string)
	case "mtu":
		p.Mtu = val.(string)
	case "speed":
		p.Speed = val.(string)
	case "access_vlan":
		v := int64(val.(int))
		p.AccessVlan = &v
	case "allowed_vlans":
		p.AllowedVlans = val.(string)
	case "native_vlan":
		v := int64(val.(int))
		p.NativeVlan = &v
	case "bpdu_guard":
		p.BpduGuard = val.(string)
	case "bpdu_filter":
		p.BpduFilter = val.(string)
	case "cdp":
		v := val.(bool)
		p.Cdp = &v
	case "port_type_edge_trunk":
		v := val.(bool)
		p.PortTypeEdgeTrunk = &v
	case "port_channel_mode":
		p.PortChannelMode = val.(string)
	case "copy_description":
		v := val.(bool)
		p.CopyDescription = &v
	case "lacp_suspend":
		v := val.(bool)
		p.LacpSuspend = &v
	case "lacp_port_priority":
		v := int64(val.(int))
		p.LacpPortPriority = &v
	case "lacp_rate":
		p.LacpRate = val.(string)
	case "ip":
		p.Ip = val.(string)
	case "prefix":
		p.Prefix = val.(string)
	case "routing_tag":
		p.RoutingTag = val.(string)
	case "vrf_interface":
		p.VrfInterface = val.(string)
	default:
		panic(fmt.Sprintf("modifyPortChannelEntry: unknown field %q", field))
	}
}

// InterfacePortChannelConfigForStep increments the step counter and renders
// the HCL for the model with the nd_interface_port_channel template.
func InterfacePortChannelConfigForStep(
	testName string,
	stepCount *int,
	cfg map[string]string,
	model *resource_interface_common.NDFCInterfaceCommonModel,
) string {
	*stepCount++
	tfConfig := new(string)
	stepName := fmt.Sprintf("%s_%d", testName, *stepCount)
	GetTFConfigWithSingleResource(stepName, cfg, []interface{}{&InterfacePortChannelTestResource{Model: model}}, &tfConfig)
	return *tfConfig
}
