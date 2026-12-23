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
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/common/utils"
	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/resource_fabric_common"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/netascode/go-nd"
)

var _ resource_fabric_common.FabricModel = (*fabricGroupModel)(nil)

const (
	fabricGroupCategory         = "fabricGroup"
	fabricGroupType             = "vxlanAci"
	fabricGroupReadbackInterval = 2 * time.Second
	fabricGroupReadbackTimeout  = 2 * time.Minute
)

type fabricGroupHandler struct {
	resource_fabric_common.DefaultFabricHandler
}

func (h fabricGroupHandler) Create(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model resource_fabric_common.FabricModel) {
	group, ok := model.(*fabricGroupModel)
	if !ok {
		dg.AddError("Error Creating Fabric", "The fabric-group write model was not provided.")
		return
	}
	data := group.GetModelData()
	log.Printf("Creating fabric %s with category %s", data.FabricName, fabricGroupCategory)
	payload, err := marshalFabricGroupPayload(data)
	if err != nil {
		dg.AddError("Error Creating Fabric", fmt.Sprintf("Could not create fabric, Data Marshall error: %s", err.Error()))
		return
	}

	fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
	if _, err := fabricAPI.Post(payload, fabricGroupRequestOptions(ctx)); err != nil {
		dg.AddError("Error Creating Fabric", fmt.Sprintf("Could not create fabric, unexpected error: %s", err.Error()))
		return
	}
	// Retain the Terraform ID if the POST succeeds and the readback fails.
	group.createAccepted = true
	h.waitForReadback(ctx, client, dg, group, "Error Creating Fabric")
}

func (fabricGroupHandler) Read(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model resource_fabric_common.FabricModel) bool {
	fabricName := model.GetFabricName()
	tflog.Debug(ctx, "Read fabric", map[string]interface{}{"fabric_name": fabricName})
	fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
	fabricAPI.FabricName = fabricName
	response, err := fabricAPI.Get(fabricGroupRequestOptions(ctx).Mods(nil)...)
	if err != nil {
		if errors.Is(ndapi.ClassifyRequestError(http.MethodGet, fabricAPI.GetUrl(), nil, err), ndapi.ErrNotFound) {
			return false
		}
		dg.AddError("Error reading Fabric", fmt.Sprintf("Could not read fabric, unexpected error: %s", err.Error()))
		return false
	}

	var data resource_fabric_common.NDFCFabricCommonModel
	if err := json.Unmarshal(response, &data); err != nil {
		dg.AddError("Error reading Fabric", fmt.Sprintf("Could not decode the API response for fabric %q.", fabricName))
		return false
	}
	data.Id = fabricName
	dg.Append(model.SetModelData(&data)...)
	return !dg.HasError()
}

func (h fabricGroupHandler) Update(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model resource_fabric_common.FabricModel) {
	group, ok := model.(*fabricGroupModel)
	if !ok {
		dg.AddError("Error Updating Fabric", "The fabric-group write model was not provided.")
		return
	}
	data := group.GetModelData()
	tflog.Debug(ctx, "Update fabric", map[string]interface{}{
		"fabric_name": data.FabricName,
		"category":    fabricGroupCategory,
	})
	payload, err := marshalFabricGroupPayload(data)
	if err != nil {
		dg.AddError("Error Updating Fabric", fmt.Sprintf("Could not update fabric, Data Marshall error: %s", err.Error()))
		tflog.Error(ctx, "Error Updating Fabric", map[string]interface{}{"error": err.Error()})
		return
	}

	fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
	fabricAPI.FabricName = data.FabricName
	if _, err := fabricAPI.Put(payload, fabricGroupRequestOptions(ctx)); err != nil {
		dg.AddError("Error Updating Fabric", fmt.Sprintf("Could not update fabric, unexpected error: %s", err.Error()))
		tflog.Error(ctx, "Error Updating Fabric", map[string]interface{}{"error": err.Error()})
		return
	}
	if !h.waitForReadback(ctx, client, dg, group, "Error Updating Fabric") {
		return
	}
	log.Printf("Updated fabric %s with category %s", data.FabricName, fabricGroupCategory)
}

// waitForReadback confirms the readable plan values before replacing the write model.
func (h fabricGroupHandler) waitForReadback(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, group *fabricGroupModel, summary string) bool {
	fabricName := group.GetFabricName()
	objectType := FabricGroupVxlanAciResourceSchema(ctx).Type()
	var planned types.Object
	dg.Append(tfsdk.ValueFrom(ctx, group.FabricGroupVxlanAciModel, objectType, &planned)...)
	if dg.HasError() {
		return false
	}
	plannedAttrs := planned.Attributes()
	var confirmed FabricGroupVxlanAciModel
	var readDiags diag.Diagnostics

	err := utils.PollUntil(ctx, fabricGroupReadbackInterval, fabricGroupReadbackTimeout, func(pollCtx context.Context) (bool, error) {
		if err := pollCtx.Err(); err != nil {
			return false, err
		}
		current := *group.FabricGroupVxlanAciModel
		readback := fabricGroupModel{FabricGroupVxlanAciModel: &current}
		readDiags = nil
		if !h.Read(pollCtx, client, &readDiags, &readback) {
			// A 404 has no diagnostic and can be transient after a write.
			return readDiags.HasError(), nil
		}

		var returned types.Object
		readDiags.Append(tfsdk.ValueFrom(pollCtx, &current, objectType, &returned)...)
		if readDiags.HasError() {
			return true, nil
		}
		attributes := returned.Attributes()
		for name, value := range plannedAttrs {
			switch {
			case value.IsUnknown(), name == "security_group_status", name == "multisite_inter_connect_bgp_key":
				// These values cannot confirm a write.
			case value.IsNull():
				// Preserve omitted plan values when GET fills in API defaults.
				attributes[name] = value
			case !value.Equal(attributes[name]):
				return false, nil
			}
		}

		normalized, normalizationDiags := types.ObjectValue(planned.AttributeTypes(pollCtx), attributes)
		readDiags.Append(normalizationDiags...)
		if !readDiags.HasError() {
			readDiags.Append(tfsdk.ValueAs(pollCtx, normalized, &confirmed)...)
		}
		return true, nil
	})
	if err != nil {
		dg.AddError(summary, fmt.Sprintf("Could not confirm the planned configuration for fabric %q after the write: %s", fabricName, err.Error()))
		return false
	}
	dg.Append(readDiags...)
	if dg.HasError() {
		return false
	}
	*group.FabricGroupVxlanAciModel = confirmed
	return true
}

func (fabricGroupHandler) Delete(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model resource_fabric_common.FabricModel) {
	fabricName := model.GetFabricName()
	tflog.Debug(ctx, "Delete fabric", map[string]interface{}{"fabric_name": fabricName})
	fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
	fabricAPI.FabricName = fabricName
	if _, err := fabricAPI.Delete(); err != nil {
		if errors.Is(ndapi.ClassifyRequestError(http.MethodDelete, fabricAPI.DeleteUrl(), nil, err), ndapi.ErrNotFound) {
			return
		}
		dg.AddError("Error Deleting Fabric", fmt.Sprintf("Could not delete fabric, unexpected error: %s", err.Error()))
		tflog.Error(ctx, "Error Deleting Fabric", map[string]interface{}{"error": err.Error()})
	}
}

// fabricGroupRequestOptions suppresses body logging because requests and responses can contain a BGP authentication key.
func fabricGroupRequestOptions(ctx context.Context) *ndapi.APIOptions {
	return &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
}

func (v *FabricGroupVxlanAciModel) GetFabricName() string {
	if !v.Id.IsNull() && !v.Id.IsUnknown() && v.Id.ValueString() != "" {
		return v.Id.ValueString()
	}
	return v.FabricName.ValueString()
}

func (v *FabricGroupVxlanAciModel) GetFabricType() string {
	return fabricGroupType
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

// marshalFabricGroupPayload selects the group fields and sets the API discriminators.
func marshalFabricGroupPayload(data *resource_fabric_common.NDFCFabricCommonModel) ([]byte, error) {
	type managementPayload struct {
		resource_fabric_common.NDFCManagementValue
		// Omit a nil list and send an explicit empty list as [].
		RouteServerCollection resource_fabric_common.NDFCRouteServerCollectionValues `json:"routeServerCollection,omitzero"`
	}
	management := managementPayload{
		NDFCManagementValue:   data.Management,
		RouteServerCollection: data.Management.RouteServerCollection,
	}
	management.FabricType = fabricGroupType
	return json.Marshal(struct {
		Name       string            `json:"name"`
		Category   string            `json:"category"`
		Management managementPayload `json:"management"`
	}{
		Name:       data.FabricName,
		Category:   fabricGroupCategory,
		Management: management,
	})
}

// fabricGroupModel carries the state needed to hydrate the generated model.
type fabricGroupModel struct {
	*FabricGroupVxlanAciModel
	importing      bool
	identityOnly   bool
	createAccepted bool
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
	*v.FabricGroupVxlanAciModel = current
	return diags
}
