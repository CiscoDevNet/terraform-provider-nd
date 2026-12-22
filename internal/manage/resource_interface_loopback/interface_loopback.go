// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_loopback

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/manage/resource_interface_common"
	"terraform-provider-nd/internal/registry"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// ModuleKey is the key used to get the manage module from the provider.
const ModuleKey = "manage"

var (
	_ resource.Resource                   = &interfaceLoopbackResource{}
	_ resource.ResourceWithConfigure      = &interfaceLoopbackResource{}
	_ resource.ResourceWithValidateConfig = &interfaceLoopbackResource{}
	_ resource.ResourceWithImportState    = &interfaceLoopbackResource{}
)

func NewInterfaceLoopbackResource() resource.Resource {
	return &interfaceLoopbackResource{}
}

type interfaceLoopbackResource struct {
	manageClient *manage.NexusDashboardManage
}

func (r *interfaceLoopbackResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_interface_loopback"
}

func (r *interfaceLoopbackResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = InterfaceLoopbackResourceSchema(ctx)
}

// ValidateConfig applies the loopback discriminator matrix, allow-list and
// userDefined contract. See validators.go.
func (r *interfaceLoopbackResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	loopbackConfigValidator{}.ValidateResource(ctx, req, resp)
}

func (r *interfaceLoopbackResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(registry.ClientProvider)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected registry.ClientProvider, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	m := client.GetModule(ModuleKey)
	if m == nil {
		resp.Diagnostics.AddError("Manage Module Not Found", "The manage module was not registered with the provider.")
		return
	}
	r.manageClient = m.(*manage.NexusDashboardManage)
}

func (r *interfaceLoopbackResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var in InterfaceLoopbackModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &in)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "Creating nd_interface_loopback", map[string]interface{}{"fabric_name": in.FabricName.ValueString()})
	validateAttrsAgainstTemplate(ctx, &resp.Diagnostics, &in)
	resource_interface_common.RscCreateInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &in)
	// Deploy failure + rollback clears the model: write no state so both TF
	// and ND are clean. Partial create failure keeps only entries that exist
	// on ND; a failure before anything was created (e.g. switch IP not
	// resolvable) must not leave planned entries in state.
	if resp.Diagnostics.HasError() {
		if len(in.GetModelData().Interfaces) == 0 {
			return
		}
		var readDg diag.Diagnostics
		if !resource_interface_common.RscGetInterfaces(ctx, r.manageClient.ApiClient, &readDg, &in) || readDg.HasError() {
			return
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &in)...)
}

func (r *interfaceLoopbackResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state InterfaceLoopbackModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "Reading nd_interface_loopback", map[string]interface{}{"fabric_name": state.FabricName.ValueString()})
	prior := policyTypes(state.GetModelData())
	found := resource_interface_common.RscGetInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &state)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	warnPolicyMismatch(&resp.Diagnostics, prior, policyTypes(state.GetModelData()))
	resource_interface_common.RscDeriveDeployStatus(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &state)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *interfaceLoopbackResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state InterfaceLoopbackModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "Updating nd_interface_loopback", map[string]interface{}{"fabric_name": plan.FabricName.ValueString()})
	validateAttrsAgainstTemplate(ctx, &resp.Diagnostics, &plan)
	resource_interface_common.RscUpdateInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &state, &plan)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *interfaceLoopbackResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state InterfaceLoopbackModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "Deleting nd_interface_loopback", map[string]interface{}{"fabric_name": state.FabricName.ValueString()})
	resource_interface_common.RscDeleteInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &state)
}

// ImportState accepts `fabric_name/switch_id/intf1,intf2,...`. switch_id
// becomes the resource-level default (single switch only). Interfaces with
// a system-managed policyType are rejected so Terraform never takes
// ownership of ND-generated loopbacks.
func (r *interfaceLoopbackResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "Importing nd_interface_loopback", map[string]interface{}{"id": req.ID})
	parts := strings.SplitN(req.ID, "/", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError("Invalid Import ID",
			fmt.Sprintf("Expected format: fabric_name/switch_id/intf1,intf2,... — got %q", req.ID))
		return
	}
	fabricName, switchId := parts[0], parts[1]
	elems := map[string]attr.Value{}
	for _, name := range strings.Split(parts[2], ",") {
		if name = strings.TrimSpace(name); name != "" {
			elems[name] = NewInterfacesValueUnknown()
		}
	}
	if len(elems) == 0 {
		resp.Diagnostics.AddError("Invalid Import ID",
			fmt.Sprintf("No interface names found in import ID %q", req.ID))
		return
	}
	ifaceMap, diags := types.MapValue(InterfacesValue{}.Type(ctx), elems)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state := InterfaceLoopbackModel{
		Id:         types.StringValue(req.ID),
		FabricName: types.StringValue(fabricName),
		SwitchId:   types.StringValue(switchId),
		Deploy:     types.BoolValue(false),
		Interfaces: ifaceMap,
	}
	found := resource_interface_common.RscGetInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &state)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.Diagnostics.AddError("Import Failed",
			fmt.Sprintf("No interfaces found in fabric %q for switch %q matching %s", fabricName, switchId, parts[2]))
		return
	}
	data := state.GetModelData()
	var missing []string
	for name := range elems {
		if _, ok := data.Interfaces[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		resp.Diagnostics.AddError("Import Failed",
			fmt.Sprintf("Interfaces not found in fabric %q on switch %q: %s", fabricName, switchId, strings.Join(missing, ", ")))
		return
	}
	if !filterImportable(&resp.Diagnostics, data) {
		return
	}
	resp.Diagnostics.Append(state.SetModelData(data)...)
	resource_interface_common.RscDeriveDeployStatus(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &state)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// filterImportable drops interfaces whose policyType is not a creatable
// loopback policy (system-managed loopbacks, or non-loopback interfaces),
// warning for each. interfaceType is tf_hide and does not survive the TF
// model round trip, so policyType is the discriminator here. Returns false
// (with an error) if nothing importable remains.
func filterImportable(dg *diag.Diagnostics, data *resource_interface_common.NDFCInterfaceCommonModel) bool {
	var skipped []string
	for name, e := range data.Interfaces {
		pt := e.ConfigData.NetworkOS.Policy.PolicyType
		if isCreatablePolicy(pt) {
			continue
		}
		skipped = append(skipped, fmt.Sprintf("%s (policyType=%q)", name, pt))
		delete(data.Interfaces, name)
	}
	if len(skipped) == 0 {
		return true
	}
	sort.Strings(skipped)
	if len(data.Interfaces) == 0 {
		dg.AddError("Import Failed",
			"None of the requested interfaces can be managed by nd_interface_loopback (system-managed or "+
				"not a loopback): "+strings.Join(skipped, "; "))
		return false
	}
	dg.AddWarning("Interfaces skipped during import",
		"The following interfaces are system-managed or not loopbacks and were not imported: "+strings.Join(skipped, "; "))
	return true
}

func isCreatablePolicy(pt string) bool {
	if pt == policyUserDefined {
		return true
	}
	if systemManagedPolicyTypes[pt] {
		return false
	}
	for _, policies := range loopbackDiscriminatorMatrix {
		if contains(policies, pt) {
			return true
		}
	}
	return false
}

func policyTypes(data *resource_interface_common.NDFCInterfaceCommonModel) map[string]string {
	out := make(map[string]string, len(data.Interfaces))
	for name, e := range data.Interfaces {
		out[name] = e.ConfigData.NetworkOS.Policy.PolicyType
	}
	return out
}

// warnPolicyMismatch surfaces interfaces whose ND policyType changed from the
// one in state (e.g. ND took ownership with a system-managed policy). The ND
// value is kept in state so the drift is visible in the next plan.
func warnPolicyMismatch(dg *diag.Diagnostics, prior, fresh map[string]string) {
	for name, got := range fresh {
		if was := prior[name]; was != "" && got != "" && was != got {
			dg.AddWarning("Interface policy owner mismatch",
				fmt.Sprintf("Interface %q is now reported by ND with policy %q (state had %q). "+
					"If this is a system-managed policy, remove the interface from this resource.", name, got, was))
		}
	}
}
