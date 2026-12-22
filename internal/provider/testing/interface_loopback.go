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

// InterfaceLoopbackTestResource wraps the shared interface model so
// GetTFConfigWithSingleResource renders it with the loopback template
// (the ethernet resource uses the bare *NDFCInterfaceCommonModel case).
type InterfaceLoopbackTestResource struct {
	Model *resource_interface_common.NDFCInterfaceCommonModel
}

// InterfaceLoopbackEntry is a convenience struct for building loopback
// entries in tests. Only non-zero fields are emitted in the HCL.
type InterfaceLoopbackEntry struct {
	SwitchId          string
	NetworkOsType     string
	PolicyType        string
	TemplateName      string
	TemplateConfig    map[string]string
	AdminState        *bool
	Description       string
	FreeformConfig    string
	Ip                string
	Ipv6              string
	VrfInterface      string
	RouteMapTag       *int64
	RoutingTag        string
	EnablePim         *bool
	SecondaryIp       string
	AdvertiseLoopback *bool
	IsServiceReflect  *bool
	SecondaryIpList   []resource_interface_common.NDFCSecondaryIpListValue
}

func (e InterfaceLoopbackEntry) toNDFCValue() resource_interface_common.NDFCInterfacesValue {
	return resource_interface_common.NDFCInterfacesValue{
		SwitchId: e.SwitchId,
		ConfigData: resource_interface_common.NDFCConfigDataValue{
			NetworkOS: resource_interface_common.NDFCConfigDataNetworkOSValue{
				NetworkOsType: e.NetworkOsType,
				Policy: resource_interface_common.NDFCNetworkOSPolicyValue{
					PolicyType:        e.PolicyType,
					TemplateName:      e.TemplateName,
					TemplateConfig:    e.TemplateConfig,
					AdminState:        e.AdminState,
					Description:       e.Description,
					FreeformConfig:    e.FreeformConfig,
					Ip:                e.Ip,
					Ipv6:              e.Ipv6,
					VrfInterface:      e.VrfInterface,
					RouteMapTag:       e.RouteMapTag,
					RoutingTag:        e.RoutingTag,
					EnablePim:         e.EnablePim,
					SecondaryIp:       e.SecondaryIp,
					AdvertiseLoopback: e.AdvertiseLoopback,
					IsServiceReflect:  e.IsServiceReflect,
					SecondaryIpList:   e.SecondaryIpList,
				},
			},
		},
	}
}

// SecondaryIP builds one secondary_ip_list element.
func SecondaryIP(ip string, prefix int64) resource_interface_common.NDFCSecondaryIpListValue {
	return resource_interface_common.NDFCSecondaryIpListValue{Ip: ip, Prefix: &prefix}
}

// GenerateInterfaceLoopbackObject creates a new model with the given entries.
func GenerateInterfaceLoopbackObject(
	obj **resource_interface_common.NDFCInterfaceCommonModel,
	fabricName, switchId string,
	deploy bool,
	interfaces map[string]InterfaceLoopbackEntry,
) {
	model := &resource_interface_common.NDFCInterfaceCommonModel{
		FabricName: fabricName,
		SwitchId:   switchId,
		Deploy:     deploy,
		Interfaces: make(map[string]resource_interface_common.NDFCInterfacesValue, len(interfaces)),
	}
	for name, e := range interfaces {
		model.Interfaces[name] = e.toNDFCValue()
	}
	*obj = model
}

// AddLoopbackInterface adds (or replaces) one entry.
func AddLoopbackInterface(obj **resource_interface_common.NDFCInterfaceCommonModel, name string, e InterfaceLoopbackEntry) {
	(*obj).Interfaces[name] = e.toNDFCValue()
}

// ModifyInterfaceLoopbackObject modifies top-level ("deploy", "switch_id")
// and per-interface ("loopback100.description") fields.
func ModifyInterfaceLoopbackObject(obj **resource_interface_common.NDFCInterfaceCommonModel, values map[string]interface{}) {
	model := *obj
	for key, val := range values {
		switch key {
		case "deploy":
			model.Deploy = val.(bool)
		case "switch_id":
			model.SwitchId = val.(string)
		default:
			ifName, field := splitInterfaceKey(key)
			entry, ok := model.Interfaces[ifName]
			if !ok {
				panic(fmt.Sprintf("ModifyInterfaceLoopbackObject: unknown interface %q", ifName))
			}
			modifyLoopbackEntry(&entry, field, val)
			model.Interfaces[ifName] = entry
		}
	}
}

func modifyLoopbackEntry(entry *resource_interface_common.NDFCInterfacesValue, field string, val interface{}) {
	p := &entry.ConfigData.NetworkOS.Policy
	i64 := func() *int64 { v := int64(val.(int)); return &v }
	b := func() *bool { v := val.(bool); return &v }
	switch field {
	case "switch_id":
		entry.SwitchId = val.(string)
	case "policy_type":
		p.PolicyType = val.(string)
	case "template_config":
		p.TemplateConfig = val.(map[string]string)
	case "admin_state":
		p.AdminState = b()
	case "description":
		p.Description = val.(string)
	case "freeform_config":
		p.FreeformConfig = val.(string)
	case "ip":
		p.Ip = val.(string)
	case "ipv6":
		p.Ipv6 = val.(string)
	case "vrf_interface":
		p.VrfInterface = val.(string)
	case "route_map_tag":
		p.RouteMapTag = i64()
	case "routing_tag":
		p.RoutingTag = val.(string)
	case "advertise_loopback":
		p.AdvertiseLoopback = b()
	case "is_service_reflect":
		p.IsServiceReflect = b()
	case "secondary_ip_list":
		p.SecondaryIpList = val.([]resource_interface_common.NDFCSecondaryIpListValue)
	default:
		panic(fmt.Sprintf("modifyLoopbackEntry: unknown field %q", field))
	}
}

// InterfaceLoopbackConfigForStep increments the step counter and renders HCL.
func InterfaceLoopbackConfigForStep(testName string, stepCount *int, cfg map[string]string,
	model *resource_interface_common.NDFCInterfaceCommonModel) string {
	*stepCount++
	tfConfig := new(string)
	GetTFConfigWithSingleResource(fmt.Sprintf("%s_%d", testName, *stepCount), cfg,
		[]interface{}{&InterfaceLoopbackTestResource{Model: model}}, &tfConfig)
	return *tfConfig
}
