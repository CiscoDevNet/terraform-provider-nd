// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package testing

import "terraform-provider-nd/internal/manage/resource_vrfs"

// GenerateVrfsObject creates a typed VRF resource model for acceptance tests.
// A nil VRF map is normalized to a known empty map because vrfs is required by
// the Terraform schema.
func GenerateVrfsObject(
	obj **resource_vrfs.NDFCVrfsModel,
	fabricName string,
	deployAllAttachments bool,
	vrfs map[string]resource_vrfs.NDFCVrfsValue,
) {
	if vrfs == nil {
		vrfs = make(map[string]resource_vrfs.NDFCVrfsValue)
	}
	*obj = &resource_vrfs.NDFCVrfsModel{
		FabricName:           fabricName,
		DeployAllAttachments: deployAllAttachments,
		Vrfs:                 vrfs,
	}
}

// UpdateVrf applies a focused mutation to one named VRF. It returns false when
// the model or VRF does not exist so the calling test can fail explicitly.
func UpdateVrf(obj **resource_vrfs.NDFCVrfsModel, name string, update func(*resource_vrfs.NDFCVrfsValue)) bool {
	if obj == nil || *obj == nil || update == nil {
		return false
	}
	value, ok := (*obj).Vrfs[name]
	if !ok {
		return false
	}
	update(&value)
	(*obj).Vrfs[name] = value
	return true
}

// AddVrfAttachment adds or replaces one selector-keyed attachment on a VRF.
func AddVrfAttachment(
	obj **resource_vrfs.NDFCVrfsModel,
	vrfName string,
	selector string,
	value resource_vrfs.NDFCAttachmentsValue,
) bool {
	return UpdateVrf(obj, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		if vrf.Attachments == nil {
			vrf.Attachments = make(map[string]resource_vrfs.NDFCAttachmentsValue)
		}
		vrf.Attachments[selector] = value
	})
}

// UpdateVrfAttachment applies a focused mutation to one configured attachment.
func UpdateVrfAttachment(
	obj **resource_vrfs.NDFCVrfsModel,
	vrfName string,
	selector string,
	update func(*resource_vrfs.NDFCAttachmentsValue),
) bool {
	if update == nil {
		return false
	}
	updated := false
	if !UpdateVrf(obj, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		value, ok := vrf.Attachments[selector]
		if !ok {
			return
		}
		update(&value)
		vrf.Attachments[selector] = value
		updated = true
	}) {
		return false
	}
	return updated
}
