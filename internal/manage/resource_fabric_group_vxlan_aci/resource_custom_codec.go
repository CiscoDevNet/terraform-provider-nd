// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_fabric_group_vxlan_aci

import (
	"context"
	"encoding/json"
	"fmt"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/manage/resource_fabric_common"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource_fabric_common.FabricModel      = (*fabricGroupModel)(nil)
	_ resource_fabric_common.FabricPreMarshal = (*FabricGroupVxlanAciModel)(nil)
)

const (
	fabricGroupCategory = "fabricGroup"
	fabricGroupType     = "vxlanAci"
)

func (v *FabricGroupVxlanAciModel) GetFabricName() string {
	if !v.Id.IsNull() && !v.Id.IsUnknown() && v.Id.ValueString() != "" {
		return v.Id.ValueString()
	}
	return v.FabricName.ValueString()
}

func (v *FabricGroupVxlanAciModel) GetFabricType() string {
	return fabricGroupType
}

// PreMarshal supplies the hidden fabric category and type.
func (v *FabricGroupVxlanAciModel) PreMarshal(_ context.Context, data *resource_fabric_common.NDFCFabricCommonModel) {
	data.Category = fabricGroupCategory
	data.Management.FabricType = fabricGroupType
}

func (v *FabricGroupVxlanAciModel) validateRouteServerConversion(ctx context.Context) diag.Diagnostics {
	// The generated collection codec cannot return conversion diagnostics and
	// panics on invalid elements. Check conversion before calling GetModelData.
	if v.RouteServerCollection.IsNull() || v.RouteServerCollection.IsUnknown() {
		return nil
	}
	var servers []RouteServerCollectionValue
	return v.RouteServerCollection.ElementsAs(ctx, &servers, false)
}

// MarshalFabricPayload selects the fabric-group envelope from the shared model.
func (v *FabricGroupVxlanAciModel) MarshalFabricPayload(data *resource_fabric_common.NDFCFabricCommonModel) ([]byte, error) {
	return json.Marshal(struct {
		Name       string                                     `json:"name"`
		Category   string                                     `json:"category"`
		Management resource_fabric_common.NDFCManagementValue `json:"management"`
	}{
		Name:       data.FabricName,
		Category:   data.Category,
		Management: data.Management,
	})
}

// fabricGroupModel adapts the generated model to shared CRUD for one operation.
type fabricGroupModel struct {
	*FabricGroupVxlanAciModel
	importing      bool
	identityOnly   bool
	writeContext   context.Context
	createAccepted bool
}

func (v *FabricGroupVxlanAciModel) FabricAPIOptions() *ndapi.APIOptions {
	return &ndapi.APIOptions{DisablePayloadLog: true}
}

func (v *fabricGroupModel) OnFabricCreateAccepted() {
	v.createAccepted = true
}

func (v *fabricGroupModel) SetModelData(data *resource_fabric_common.NDFCFabricCommonModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if data == nil {
		diags.AddError("Invalid Fabric Group Response", "The API returned no fabric-group model.")
		return diags
	}
	expectedName := v.GetFabricName()
	if data.Category != fabricGroupCategory || data.Management.FabricType != fabricGroupType {
		diags.AddError("Invalid Fabric Group Response", fmt.Sprintf("object %q must have category %s and management.type %s", expectedName, fabricGroupCategory, fabricGroupType))
		return diags
	}
	if data.FabricName == "" || data.FabricName != expectedName {
		diags.AddError("Invalid Fabric Group Response", fmt.Sprintf("the returned fabric-group name does not match the requested name %q", expectedName))
		return diags
	}
	if v.identityOnly {
		return diags
	}

	if data.Management.SecurityGroupTag != nil {
		mode, ok := data.Management.SecurityGroupTag.(string)
		if !ok || (mode != "loose" && mode != "strict") {
			diags.AddError("Invalid Fabric Group Response", "securityGroupTag must be the string loose or strict for a VXLAN-ACI fabric group.")
			return diags
		}
	}

	management := &data.Management
	// Discard the returned BGP key before converting the response to Terraform state.
	management.MultisiteInterConnectBgpKey = ""
	// Keep omitted settings null when GET echoes disabled backup settings.
	if !v.importing && (management.ScheduledBackup == nil || !*management.ScheduledBackup) {
		if v.ScheduledBackup.IsNull() {
			management.ScheduledBackup = nil
		}
		if v.ScheduledBackupTime.IsNull() {
			management.ScheduledBackupTime = ""
		}
	}

	current := *v.FabricGroupVxlanAciModel
	diags.Append(current.SetModelData(data)...)
	if diags.HasError() {
		return diags
	}
	current.Id = current.FabricName
	// GET can omit, mask, or re-encrypt the configured key. Import leaves it null.
	current.MultisiteInterConnectBgpKey = v.MultisiteInterConnectBgpKey
	if len(data.Management.RouteServerCollection) == 0 && !v.RouteServerCollection.IsNull() && !v.RouteServerCollection.IsUnknown() && len(v.RouteServerCollection.Elements()) == 0 {
		current.RouteServerCollection = v.RouteServerCollection
	}
	if v.writeContext != nil {
		diags.Append(v.preserveOmittedPlanValues(&current)...)
		if diags.HasError() {
			return diags
		}
	}
	*v.FabricGroupVxlanAciModel = current
	return diags
}

// preserveOmittedPlanValues keeps API defaults from replacing planned nulls during apply.
func (v *fabricGroupModel) preserveOmittedPlanValues(current *FabricGroupVxlanAciModel) diag.Diagnostics {
	var diags diag.Diagnostics
	ctx := v.writeContext
	var planned, returned types.Object
	objectType := FabricGroupVxlanAciResourceSchema(ctx).Type()
	diags.Append(tfsdk.ValueFrom(ctx, v.FabricGroupVxlanAciModel, objectType, &planned)...)
	diags.Append(tfsdk.ValueFrom(ctx, current, objectType, &returned)...)
	if diags.HasError() {
		return diags
	}

	attributes := returned.Attributes()
	for name, value := range planned.Attributes() {
		if value.IsNull() && name != "security_group_status" {
			attributes[name] = value
		}
	}

	normalized, normalizationDiags := types.ObjectValue(planned.AttributeTypes(ctx), attributes)
	diags.Append(normalizationDiags...)
	if !diags.HasError() {
		diags.Append(tfsdk.ValueAs(ctx, normalized, current)...)
	}
	return diags
}
