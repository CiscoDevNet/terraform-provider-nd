// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package datasource_interface

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/manage/resource_interface_common"
	"terraform-provider-nd/internal/registry"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ModuleKey = "manage"

var supportedInterfaceTypes = []string{
	"ethernet",
	"vpc",
}

var (
	_ datasource.DataSource              = &interfaceDataSource{}
	_ datasource.DataSourceWithConfigure = &interfaceDataSource{}
)

// NewInterfaceDataSource constructs the interface data source.
func NewInterfaceDataSource() datasource.DataSource {
	return &interfaceDataSource{}
}

type interfaceDataSource struct {
	manageClient *manage.NexusDashboardManage
}

func (source *interfaceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_interface"
}

func (source *interfaceDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = InterfaceDataSourceSchema(ctx)
}

func (source *interfaceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(registry.ClientProvider)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected DataSource Configure Type",
			fmt.Sprintf("Expected registry.ClientProvider, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	manageModule := client.GetModule(ModuleKey)
	if manageModule == nil {
		resp.Diagnostics.AddError("Manage Module Not Found", "The manage module was not registered with the provider.")
		return
	}
	manageClient, ok := manageModule.(*manage.NexusDashboardManage)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Manage Module Type",
			fmt.Sprintf("Expected *manage.NexusDashboardManage, got: %T. Please report this issue to the provider developers.", manageModule),
		)
		return
	}
	source.manageClient = manageClient
}

func (source *interfaceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data InterfaceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	fabricName := knownRequiredString(data.FabricName.ValueString(), data.FabricName.IsNull(), data.FabricName.IsUnknown())
	switchID := knownRequiredString(data.SwitchId.ValueString(), data.SwitchId.IsNull(), data.SwitchId.IsUnknown())
	interfaceType := knownRequiredString(data.InterfaceType.ValueString(), data.InterfaceType.IsNull(), data.InterfaceType.IsUnknown())
	if fabricName == "" || switchID == "" || interfaceType == "" {
		resp.Diagnostics.AddError(
			"Interface Filters Required",
			"fabric_name, switch_id, and interface_type must all be known and non-empty.",
		)
		return
	}
	if !isSupportedInterfaceType(interfaceType) {
		resp.Diagnostics.AddError(
			"Invalid Interface Type",
			fmt.Sprintf("interface_type %q is not supported. Supported values are: %s.", interfaceType, strings.Join(supportedInterfaceTypes, ", ")),
		)
		return
	}

	var interfaceNames []string
	if !data.InterfaceNames.IsNull() && !data.InterfaceNames.IsUnknown() {
		resp.Diagnostics.Append(data.InterfaceNames.ElementsAs(ctx, &interfaceNames, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	requestedNames := make(map[string]struct{}, len(interfaceNames))
	for _, name := range interfaceNames {
		name = strings.TrimSpace(name)
		if name != "" {
			requestedNames[name] = struct{}{}
		}
	}

	if source.manageClient == nil || source.manageClient.ApiClient == nil {
		resp.Diagnostics.AddError("Manage Client Not Configured", "The manage client must be configured before reading interfaces.")
		return
	}

	response := resource_interface_common.RscListInterfaces(ctx, source.manageClient.ApiClient, &resp.Diagnostics, fabricName, switchID)
	if resp.Diagnostics.HasError() {
		return
	}

	var list interfaceListResponse
	if err := json.Unmarshal(response, &list); err != nil {
		resp.Diagnostics.AddError("Error Decoding Interfaces", fmt.Sprintf("Could not decode interface list for fabric %q and switch %q: %v", fabricName, switchID, err))
		return
	}

	interfaces, err := selectInterfaces(list.Interfaces, interfaceType, requestedNames)
	if err != nil {
		resp.Diagnostics.AddError("Error Decoding Interface", err.Error())
		return
	}

	result := resource_interface_common.NDFCInterfaceCommonModel{
		FabricName:     fabricName,
		SwitchId:       switchID,
		InterfaceType:  interfaceType,
		InterfaceNames: interfaceNames,
		Interfaces:     interfaces,
	}
	resp.Diagnostics.Append(setInterfaceModelData(ctx, &data, &result)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func selectInterfaces(rawInterfaces []json.RawMessage, interfaceType string, requestedNames map[string]struct{}) (map[string]resource_interface_common.NDFCInterfacesValue, error) {
	interfaces := make(map[string]resource_interface_common.NDFCInterfacesValue, len(rawInterfaces))
	for index, rawInterface := range rawInterfaces {
		var identity struct {
			InterfaceName string `json:"interfaceName"`
			InterfaceType string `json:"interfaceType"`
		}
		if err := json.Unmarshal(rawInterface, &identity); err != nil {
			return nil, fmt.Errorf("could not decode interface identity at index %d: %w", index, err)
		}
		if identity.InterfaceType != interfaceType {
			continue
		}
		if identity.InterfaceName == "" {
			return nil, fmt.Errorf("interface at index %d has no interfaceName", index)
		}
		if len(requestedNames) > 0 {
			if _, ok := requestedNames[identity.InterfaceName]; !ok {
				continue
			}
		}
		var item resource_interface_common.NDFCInterfacesValue
		if err := unmarshalInterfaceResponse(rawInterface, &item); err != nil {
			return nil, fmt.Errorf("could not decode interface at index %d: %w", index, err)
		}
		if _, duplicate := interfaces[item.InterfaceName]; duplicate {
			return nil, fmt.Errorf("the response contains duplicate interface name %q", item.InterfaceName)
		}
		interfaces[item.InterfaceName] = item
	}
	return interfaces, nil
}

func setInterfaceModelData(ctx context.Context, data *InterfaceModel, result *resource_interface_common.NDFCInterfaceCommonModel) diag.Diagnostics {
	diagnostics := data.SetModelData(result)
	if diagnostics.HasError() {
		return diagnostics
	}
	if len(result.Interfaces) == 0 {
		var mapDiagnostics diag.Diagnostics
		data.Interfaces, mapDiagnostics = types.MapValueFrom(ctx, InterfacesValue{}.Type(ctx), map[string]InterfacesValue{})
		diagnostics.Append(mapDiagnostics...)
	}
	return diagnostics
}

func knownRequiredString(value string, isNull, isUnknown bool) string {
	if isNull || isUnknown {
		return ""
	}
	return strings.TrimSpace(value)
}

func isSupportedInterfaceType(interfaceType string) bool {
	for _, supportedType := range supportedInterfaceTypes {
		if interfaceType == supportedType {
			return true
		}
	}
	return false
}

type interfaceListResponse struct {
	Interfaces []json.RawMessage `json:"interfaces"`
}
