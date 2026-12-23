// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package datasource_fabric_group_vxlan_aci

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/manage/resource_fabric_common"
	// Load the VXLAN-ACI handler so the shared read suppresses payload logging.
	_ "terraform-provider-nd/internal/manage/resource_fabric_group_vxlan_aci"
	"terraform-provider-nd/internal/registry"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	ModuleKey           = manage.ModuleKey
	fabricGroupType     = "vxlanAci"
	fabricGroupCategory = "fabricGroup"
)

var (
	_ datasource.DataSource              = (*fabricGroupVxlanAciDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*fabricGroupVxlanAciDataSource)(nil)
	_ resource_fabric_common.FabricModel = (*fabricGroupVxlanAciReadModel)(nil)
)

type fabricGroupVxlanAciDataSource struct {
	manageClient *manage.NexusDashboardManage
}

func NewFabricGroupVxlanAciDataSource() datasource.DataSource {
	return &fabricGroupVxlanAciDataSource{}
}

func (d *fabricGroupVxlanAciDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_fabric_group_vxlan_aci"
}

func (d *fabricGroupVxlanAciDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = FabricGroupVxlanAciDataSourceSchema(ctx)
}

func (d *fabricGroupVxlanAciDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(registry.ClientProvider)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected registry.ClientProvider, got %T.", req.ProviderData))
		return
	}
	manageClient, ok := client.GetModule(ModuleKey).(*manage.NexusDashboardManage)
	if !ok || manageClient == nil || manageClient.ApiClient == nil {
		resp.Diagnostics.AddError("Manage Client Not Configured", "Configure the manage provider module before reading a VXLAN-ACI fabric group.")
		return
	}
	d.manageClient = manageClient
}

func (d *fabricGroupVxlanAciDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data FabricGroupVxlanAciModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if d.manageClient == nil || d.manageClient.ApiClient == nil {
		resp.Diagnostics.AddError("Manage Client Not Configured", "Configure the manage provider module before reading a VXLAN-ACI fabric group.")
		return
	}

	fabricName := data.FabricName.ValueString()
	if data.FabricName.IsNull() || data.FabricName.IsUnknown() || strings.TrimSpace(fabricName) == "" {
		resp.Diagnostics.AddError("Fabric Name Required", "Set fabric_name to the name of the VXLAN-ACI fabric group to read.")
		return
	}
	// Dot segments can be normalized as path navigation even after path escaping.
	if fabricName == "." || fabricName == ".." {
		resp.Diagnostics.AddError("Invalid Fabric Name", "fabric_name must identify a fabric group and cannot be a URL dot segment.")
		return
	}

	model := fabricGroupVxlanAciReadModel{FabricGroupVxlanAciModel: &data}
	found := resource_fabric_common.RscGetFabric(ctx, d.manageClient.ApiClient, &resp.Diagnostics, &model)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.Diagnostics.AddError("Error Reading VXLAN-ACI Fabric Group", fmt.Sprintf("VXLAN-ACI fabric group %q was not found.", fabricName))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	if !resp.Diagnostics.HasError() {
		tflog.Debug(ctx, "Read VXLAN-ACI fabric group", map[string]any{"fabric_name": fabricName})
	}
}

// fabricGroupVxlanAciReadModel adapts the generated data source model to the shared fabric handler.
type fabricGroupVxlanAciReadModel struct {
	*FabricGroupVxlanAciModel
}

func (m *fabricGroupVxlanAciReadModel) GetFabricName() string {
	// The shared FabricAPI interpolates this value into the URL path.
	return url.PathEscape(m.FabricName.ValueString())
}

func (*fabricGroupVxlanAciReadModel) GetFabricType() string {
	return fabricGroupType
}

func (m *fabricGroupVxlanAciReadModel) SetModelData(data *resource_fabric_common.NDFCFabricCommonModel) diag.Diagnostics {
	var diags diag.Diagnostics
	fabricName := m.FabricName.ValueString()
	if data == nil || data.Category != fabricGroupCategory || data.Management.FabricType != fabricGroupType {
		diags.AddError("Invalid Fabric Group Response", fmt.Sprintf("Expected category %q and management.type %q for fabric group %q.", fabricGroupCategory, fabricGroupType, fabricName))
		return diags
	}
	if data.FabricName != fabricName {
		diags.AddError("Invalid Fabric Group Response", fmt.Sprintf("The returned fabric group name does not match the requested name %q.", fabricName))
		return diags
	}
	if data.Management.SecurityGroupTag != nil {
		mode, ok := data.Management.SecurityGroupTag.(string)
		if !ok || (mode != "loose" && mode != "strict") {
			diags.AddError("Invalid Fabric Group Response", "securityGroupTag must be the string loose or strict for a VXLAN-ACI fabric group.")
			return diags
		}
	}

	// The shared API response can contain a BGP authentication key.
	data.Management.MultisiteInterConnectBgpKey = ""
	diags.Append(m.FabricGroupVxlanAciModel.SetModelData(data)...)
	if diags.HasError() {
		return diags
	}

	// A non-nil empty slice represents an explicit [] in the API response.
	if servers := data.Management.RouteServerCollection; servers != nil && len(servers) == 0 {
		emptyList, listDiags := types.ListValue(m.RouteServerCollection.ElementType(context.Background()), nil)
		diags.Append(listDiags...)
		m.RouteServerCollection = emptyList
	}
	return diags
}
