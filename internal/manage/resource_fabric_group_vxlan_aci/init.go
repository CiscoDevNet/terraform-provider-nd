// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_fabric_group_vxlan_aci

import (
	"terraform-provider-nd/internal/manage/resource_fabric_common"
	"terraform-provider-nd/internal/registry"
)

func init() {
	// The shared fabric code uses this registration to find the VXLAN-ACI handler.
	// That handler records a successful create so Terraform can save the group in state.
	resource_fabric_common.RegisterFabricHandler(fabricGroupType, fabricGroupHandler{})
	registry.RegisterResource(ModuleKey, NewFabricGroupVxlanAciResource)
}
