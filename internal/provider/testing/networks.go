// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package testing

import "terraform-provider-nd/internal/manage/resource_networks"

// GenerateNetworksObject creates a typed Networks model for acceptance tests.
// A nil Network map is normalized to the required known empty map.
func GenerateNetworksObject(
	obj **resource_networks.NDFCNetworksModel,
	fabricName string,
	deploy bool,
	networks map[string]resource_networks.NDFCNetworksValue,
) {
	if networks == nil {
		networks = make(map[string]resource_networks.NDFCNetworksValue)
	}
	*obj = &resource_networks.NDFCNetworksModel{
		FabricName: fabricName,
		Deploy:     deploy,
		Networks:   networks,
	}
}

// UpdateNetwork applies a focused mutation to one configured Network.
func UpdateNetwork(obj **resource_networks.NDFCNetworksModel, name string, update func(*resource_networks.NDFCNetworksValue)) bool {
	if obj == nil || *obj == nil || update == nil {
		return false
	}
	value, ok := (*obj).Networks[name]
	if !ok {
		return false
	}
	update(&value)
	(*obj).Networks[name] = value
	return true
}

// AddNetworkAttachment adds or replaces one selector-keyed attachment.
func AddNetworkAttachment(
	obj **resource_networks.NDFCNetworksModel,
	networkName string,
	selector string,
	value resource_networks.NDFCAttachmentsValue,
) bool {
	return UpdateNetwork(obj, networkName, func(network *resource_networks.NDFCNetworksValue) {
		if network.Attachments == nil {
			network.Attachments = make(map[string]resource_networks.NDFCAttachmentsValue)
		}
		network.Attachments[selector] = value
	})
}
