// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

// Code generated;  DO NOT EDIT.

package provider

import (
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

func InterfaceLoopbackModelHelperStateCheck(RscName string, c resource_interface_common.NDFCInterfaceCommonModel, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.Id != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("id").String(), c.Id))
	}
	if c.FabricName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("fabric_name").String(), c.FabricName))
	}
	if c.SwitchId != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("switch_id").String(), c.SwitchId))
	}
	if c.Deploy {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy").String(), "true"))
	} else {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("deploy").String(), "false"))
	}
	for key, value := range c.Interfaces {
		attrNewPath := attrPath.AtName("interfaces").AtName(key)
		ret = append(ret, InterfaceLoopbackInterfacesValueHelperStateCheck(RscName, value, attrNewPath)...)
	}
	return ret
}

func InterfaceLoopbackSecondaryIpListValueHelperStateCheck(RscName string, c resource_interface_common.NDFCSecondaryIpListValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.Ip != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ip").String(), c.Ip))
	}
	if c.Prefix != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("prefix").String(), strconv.Itoa(int(*c.Prefix))))
	}
	return ret
}

func InterfaceLoopbackInterfacesValueHelperStateCheck(RscName string, c resource_interface_common.NDFCInterfacesValue, attrPath path.Path) []resource.TestCheckFunc {
	ret := []resource.TestCheckFunc{}

	if c.SwitchId != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("switch_id").String(), c.SwitchId))
	}

	if c.ConfigData.NetworkOS.NetworkOsType != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("network_os_type").String(), c.ConfigData.NetworkOS.NetworkOsType))
	}
	if c.ConfigData.NetworkOS.Policy.PolicyType != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("policy_type").String(), c.ConfigData.NetworkOS.Policy.PolicyType))
	}
	if c.ConfigData.NetworkOS.Policy.TemplateName != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("template_name").String(), c.ConfigData.NetworkOS.Policy.TemplateName))
	}
	for key, value := range c.ConfigData.NetworkOS.Policy.TemplateConfig {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("template_config").AtName(key).String(), value))
	}
	if c.ConfigData.NetworkOS.Policy.AdminState != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("admin_state").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.AdminState)))
	}
	if c.ConfigData.NetworkOS.Policy.Description != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("description").String(), c.ConfigData.NetworkOS.Policy.Description))
	}
	if c.ConfigData.NetworkOS.Policy.FreeformConfig != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("freeform_config").String(), c.ConfigData.NetworkOS.Policy.FreeformConfig))
	}
	if c.ConfigData.NetworkOS.Policy.Ip != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ip").String(), c.ConfigData.NetworkOS.Policy.Ip))
	}
	if c.ConfigData.NetworkOS.Policy.Ipv6 != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("ipv6").String(), c.ConfigData.NetworkOS.Policy.Ipv6))
	}
	if c.ConfigData.NetworkOS.Policy.VrfInterface != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("vrf_interface").String(), c.ConfigData.NetworkOS.Policy.VrfInterface))
	}
	if c.ConfigData.NetworkOS.Policy.RouteMapTag != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("route_map_tag").String(), strconv.Itoa(int(*c.ConfigData.NetworkOS.Policy.RouteMapTag))))
	}
	if c.ConfigData.NetworkOS.Policy.RoutingTag != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("routing_tag").String(), c.ConfigData.NetworkOS.Policy.RoutingTag))
	}
	if c.ConfigData.NetworkOS.Policy.EnablePim != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("enable_pim").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.EnablePim)))
	}
	if c.ConfigData.NetworkOS.Policy.SecondaryIp != "" {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("secondary_ip").String(), c.ConfigData.NetworkOS.Policy.SecondaryIp))
	}
	if c.ConfigData.NetworkOS.Policy.AdvertiseLoopback != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("advertise_loopback").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.AdvertiseLoopback)))
	}
	if c.ConfigData.NetworkOS.Policy.IsServiceReflect != nil {
		ret = append(ret, resource.TestCheckResourceAttr(RscName, attrPath.AtName("is_service_reflect").String(), strconv.FormatBool(*c.ConfigData.NetworkOS.Policy.IsServiceReflect)))
	}
	for i, value := range c.ConfigData.NetworkOS.Policy.SecondaryIpList {
		attrNewPath := attrPath.AtName("secondary_ip_list").AtName(strconv.Itoa(i))
		ret = append(ret, InterfaceLoopbackSecondaryIpListValueHelperStateCheck(RscName, value, attrNewPath)...)
	}
	return ret
}
