// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_vrfs

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/registry"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	concealedBGPPrivateKey         = "nd_vrfs_concealed_bgp_v1"
	definitionOnlyImportPrivateKey = "nd_vrfs_definition_only_import_v1"
)

type privateStateReader interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
}

type privateStateWriter interface {
	SetKey(context.Context, string, []byte) diag.Diagnostics
}

const ModuleKey = "manage"

var (
	_ resource.Resource                   = &vrfsResource{}
	_ resource.ResourceWithConfigure      = &vrfsResource{}
	_ resource.ResourceWithModifyPlan     = &vrfsResource{}
	_ resource.ResourceWithValidateConfig = &vrfsResource{}
	_ resource.ResourceWithImportState    = &vrfsResource{}
)

func NewVrfsResource() resource.Resource {
	return &vrfsResource{}
}

type vrfsResource struct {
	manageClient *manage.NexusDashboardManage
}

func (r *vrfsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vrfs"
}

func (r *vrfsResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = VrfsResourceSchema(ctx)
}

func (r *vrfsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(registry.ClientProvider)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected registry.ClientProvider, got %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	module := client.GetModule(ModuleKey)
	if module == nil {
		resp.Diagnostics.AddError("Manage Module Not Found", "The manage module was not registered with the provider.")
		return
	}
	manageClient, ok := module.(*manage.NexusDashboardManage)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Manage Module Type", fmt.Sprintf("Expected *manage.NexusDashboardManage, got %T.", module))
		return
	}
	r.manageClient = manageClient
}

func (r *vrfsResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config VrfsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateVRFsConfig(ctx, config, &resp.Diagnostics)
}

func (r *vrfsResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var config, plan, state VrfsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if config.Vrfs.IsUnknown() || plan.Vrfs.IsUnknown() {
		return
	}
	configured, err := terraformVRFValues(ctx, config)
	if err != nil {
		resp.Diagnostics.AddError("Invalid VRF Configuration", err.Error())
		return
	}
	planned, err := terraformVRFValues(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid VRF Plan", err.Error())
		return
	}
	prior := make(map[string]VrfsValue)
	if !req.State.Raw.IsNull() {
		prior, err = terraformVRFValues(ctx, state)
		if err != nil {
			resp.Diagnostics.AddError("Invalid VRF State", err.Error())
			return
		}
		if err := validateDeployPolicyTransition(config, state, configured, prior); err != nil {
			resp.Diagnostics.AddError("VRF Deployment Policy Cannot Be Disabled", err.Error())
			return
		}
	}
	changed := false
	for name, configuredValue := range configured {
		plannedValue, ok := planned[name]
		if !ok {
			continue
		}
		previous, hadPrevious := prior[name]
		attachments, diagnostics := planReattachment(ctx, plannedValue.Attachments, configuredValue.Attachments, previous.Attachments)
		resp.Diagnostics.Append(diagnostics...)
		if resp.Diagnostics.HasError() {
			return
		}
		if !attachments.Equal(plannedValue.Attachments) {
			plannedValue.Attachments = attachments
			planned[name] = plannedValue
			changed = true
		}
		if isKnownBool(configuredValue.L3vniWithoutVlan) && configuredValue.L3vniWithoutVlan.ValueBool() &&
			!hasExplicitSVIIntent(configuredValue) && !hasUnknownSVIIntent(configuredValue) {
			plannedValue.VlanId = types.Int64Null()
			plannedValue.VlanName = types.StringNull()
			plannedValue.InterfaceDescription = types.StringNull()
			plannedValue.Mtu = types.Int64Null()
			plannedValue.Ipv6LinkLocal = types.BoolNull()
			planned[name] = plannedValue
			changed = true
			continue
		}
		previousNoVLAN := hadPrevious && isKnownBool(previous.L3vniWithoutVlan) && previous.L3vniWithoutVlan.ValueBool()
		if !previousNoVLAN || !isKnownInt64(configuredValue.VlanId) {
			continue
		}
		explicitVLANMode := isKnownBool(configuredValue.L3vniWithoutVlan) && !configuredValue.L3vniWithoutVlan.ValueBool()
		implicitVLANMode := configuredValue.L3vniWithoutVlan.IsNull() && hasExplicitVLANIdentity(configuredValue)
		if !explicitVLANMode && !implicitVLANMode {
			continue
		}
		plannedValue.L3vniWithoutVlan = types.BoolValue(false)
		if configuredValue.Mtu.IsNull() {
			plannedValue.Mtu = types.Int64Value(defaultVRFMTU)
		}
		if configuredValue.Ipv6LinkLocal.IsNull() {
			plannedValue.Ipv6LinkLocal = types.BoolValue(true)
		}
		planned[name] = plannedValue
		changed = true
	}
	if !changed {
		return
	}
	vrfs, diagnostics := types.MapValueFrom(ctx, VrfsValue{}.Type(ctx), planned)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.Vrfs = vrfs
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func planReattachment(ctx context.Context, planned, configured, previous types.Map) (types.Map, diag.Diagnostics) {
	selectors := configured.Elements()
	if len(selectors) == 0 || len(previous.Elements()) == 0 || planned.IsNull() || planned.IsUnknown() {
		return planned, nil
	}
	var prior map[string]AttachmentsValue
	diagnostics := previous.ElementsAs(ctx, &prior, false)
	if diagnostics.HasError() {
		return planned, diagnostics
	}
	var reattach []string
	for selector, attachment := range prior {
		if _, configured := selectors[selector]; configured && hasUnfinishedDetach(attachment) {
			reattach = append(reattach, selector)
		}
	}
	if len(reattach) == 0 {
		return planned, nil
	}
	var values map[string]AttachmentsValue
	diagnostics = planned.ElementsAs(ctx, &values, false)
	if diagnostics.HasError() {
		return planned, diagnostics
	}
	for _, selector := range reattach {
		attachment, found := values[selector]
		if !found || attachment.IsNull() || attachment.IsUnknown() {
			continue
		}
		// The selector is desired again, but ND has already detached it.
		attachment.Attached = types.BoolValue(true)
		attachment.AttachState = types.StringUnknown()
		attachment.SwitchName = types.StringUnknown()
		attachment.Vlan = types.Int64Unknown()
		values[selector] = attachment
	}
	return types.MapValueFrom(ctx, AttachmentsValue{}.Type(ctx), values)
}

func (r *vrfsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config VrfsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "Creating nd_vrfs", map[string]any{"fabric_name": config.FabricName.ValueString()})
	concealed := make(map[string]struct{})
	state, err := r.createVRFs(ctx, plan, config, &concealed)
	if state != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
		resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create VRFs", err.Error())
	}
}

func (r *vrfsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state VrfsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	priorConcealed, diagnostics := readConcealedBGPMarkers(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	definitionOnlyImport, diagnostics := readDefinitionOnlyImportMarker(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	concealed := make(map[string]struct{})
	refreshed, remove, err := r.readVRFs(ctx, state, !definitionOnlyImport, priorConcealed, &concealed)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read VRFs", err.Error())
		return
	}
	if remove {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, refreshed)...)
	resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
	if definitionOnlyImport && !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(writeDefinitionOnlyImportMarker(ctx, resp.Private, false)...)
	}
}

func (r *vrfsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, config, state VrfsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	priorConcealed, diagnostics := readConcealedBGPMarkers(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "Updating nd_vrfs", map[string]any{"fabric_name": config.FabricName.ValueString()})
	concealed := make(map[string]struct{})
	refreshed, err := r.updateVRFs(ctx, plan, config, state, priorConcealed, &concealed)
	if refreshed != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, refreshed)...)
		resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
	}
	if err == nil {
		resp.Diagnostics.Append(writeDefinitionOnlyImportMarker(ctx, resp.Private, false)...)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update VRFs", err.Error())
	}
}

func (r *vrfsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state VrfsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	priorConcealed, diagnostics := readConcealedBGPMarkers(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "Deleting nd_vrfs", map[string]any{"fabric_name": state.FabricName.ValueString()})
	concealed := make(map[string]struct{})
	survivors, err := r.deleteVRFs(ctx, state, priorConcealed, &concealed)
	if survivors != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, survivors)...)
		resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Delete VRFs", err.Error())
	}
}

func (r *vrfsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	concealed := make(map[string]struct{})
	state, err := r.importVRFs(ctx, req.ID, &concealed)
	if state != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
		resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
		resp.Diagnostics.Append(writeDefinitionOnlyImportMarker(ctx, resp.Private, true)...)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Import VRFs", err.Error())
	}
}

func readDefinitionOnlyImportMarker(ctx context.Context, private privateStateReader) (bool, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if private == nil {
		return false, diagnostics
	}
	raw, getDiagnostics := private.GetKey(ctx, definitionOnlyImportPrivateKey)
	diagnostics.Append(getDiagnostics...)
	if diagnostics.HasError() || len(raw) == 0 {
		return false, diagnostics
	}
	if string(raw) != "true" {
		diagnostics.AddError("Invalid VRF Private State", "The definition-only import marker was invalid. Import the resource again or restore a valid state backup.")
		return false, diagnostics
	}
	return true, diagnostics
}

func writeDefinitionOnlyImportMarker(ctx context.Context, private privateStateWriter, enabled bool) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if private == nil {
		diagnostics.AddError("Unable to Store VRF Private State", "Terraform did not initialize provider private state for nd_vrfs.")
		return diagnostics
	}
	if !enabled {
		return private.SetKey(ctx, definitionOnlyImportPrivateKey, nil)
	}
	return private.SetKey(ctx, definitionOnlyImportPrivateKey, []byte("true"))
}

func readConcealedBGPMarkers(ctx context.Context, private privateStateReader) (map[string]struct{}, diag.Diagnostics) {
	markers := make(map[string]struct{})
	var diagnostics diag.Diagnostics
	if private == nil {
		return markers, diagnostics
	}
	raw, getDiagnostics := private.GetKey(ctx, concealedBGPPrivateKey)
	diagnostics.Append(getDiagnostics...)
	if diagnostics.HasError() || len(raw) == 0 {
		return markers, diagnostics
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		diagnostics.AddError("Invalid VRF Private State", "The concealed BGP credential marker could not be decoded. Import the resource again or restore a valid state backup.")
		return markers, diagnostics
	}
	for _, name := range names {
		if name == "" {
			diagnostics.AddError("Invalid VRF Private State", "The concealed BGP credential marker contained an empty VRF name.")
			return markers, diagnostics
		}
		markers[name] = struct{}{}
	}
	return markers, diagnostics
}

func writeConcealedBGPMarkers(ctx context.Context, private privateStateWriter, markers map[string]struct{}) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if private == nil {
		diagnostics.AddError("Unable to Store VRF Private State", "Terraform did not initialize provider private state for nd_vrfs.")
		return diagnostics
	}
	if len(markers) == 0 {
		return private.SetKey(ctx, concealedBGPPrivateKey, nil)
	}
	names := slices.Sorted(maps.Keys(markers))
	payload, err := json.Marshal(names)
	if err != nil {
		diagnostics.AddError("Unable to Store VRF Private State", "The concealed BGP credential marker could not be encoded.")
		return diagnostics
	}
	diagnostics.Append(private.SetKey(ctx, concealedBGPPrivateKey, payload)...)
	return diagnostics
}
