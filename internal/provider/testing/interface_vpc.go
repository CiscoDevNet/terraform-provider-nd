// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package testing

import "terraform-provider-nd/internal/manage/resource_interface_common"

// InterfaceVpcEntry contains the VPC-specific interface fields used by tests.
type InterfaceVpcEntry struct {
	Mode          string
	NetworkOsType string
	PolicyType    string
	PeerSwitchId  string
	Description   string
	AccessVlan    *int64
	AllowedVlans  string
	FexId         *int64
	Speed         string
}

// GenerateInterfaceVpcObject builds an interface common model for VPC tests.
func GenerateInterfaceVpcObject(
	obj **resource_interface_common.NDFCInterfaceCommonModel,
	fabricName string,
	switchID string,
	deploy bool,
	interfaces map[string]InterfaceVpcEntry,
) {
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	model.FabricName = fabricName
	model.SwitchId = switchID
	model.Deploy = deploy
	model.Interfaces = make(map[string]resource_interface_common.NDFCInterfacesValue, len(interfaces))

	for name, entry := range interfaces {
		model.Interfaces[name] = resource_interface_common.NDFCInterfacesValue{
			ConfigData: resource_interface_common.NDFCConfigDataValue{
				Mode: entry.Mode,
				NetworkOS: resource_interface_common.NDFCConfigDataNetworkOSValue{
					NetworkOsType: entry.NetworkOsType,
					Policy: resource_interface_common.NDFCNetworkOSPolicyValue{
						PolicyType:   entry.PolicyType,
						PeerSwitchId: entry.PeerSwitchId,
						Description:  entry.Description,
						AccessVlan:   entry.AccessVlan,
						AllowedVlans: entry.AllowedVlans,
						FexId:        entry.FexId,
						Speed:        entry.Speed,
					},
				},
			},
		}
	}
	*obj = model
}
