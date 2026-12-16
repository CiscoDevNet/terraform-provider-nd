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

// supportedInterfaceTypes is the public set accepted by the interface_type
// input. Keep this aligned with the enum values in interface_datasource.yaml.
var supportedInterfaceTypes = []string{
	"ethernet",
	"portChannel",
	"vpc",
	"loopback",
	"svi",
	"management",
	"nve",
	"subInterface",
	"tunnel",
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

		// NewInterfaceDataSource creates the read-only datasource used to query
		// interfaces for one fabric and switch.
		return
	}
	manageModule := client.GetModule(ModuleKey)
	if manageModule == nil {

		// interfaceDataSource holds the configured Manage API client used by Read.
		resp.Diagnostics.AddError("Manage Module Not Found", "The manage module was not registered with the provider.")
		return
	}
	manageClient, ok := manageModule.(*manage.NexusDashboardManage)

	// Metadata exposes this datasource as <provider>_interface to Terraform.
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Manage Module Type",
			fmt.Sprintf("Expected *manage.NexusDashboardManage, got: %T. Please report this issue to the provider developers.", manageModule),

			// Schema returns the generated Terraform schema for filters and interface
			// results. The schema definition is maintained in interface_datasource.yaml.
		)
		return
	}
	source.manageClient = manageClient

	// Configure retrieves the Manage client from the provider so Read can call ND.
}

func (source *interfaceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {

	// Read lists interfaces for the requested fabric and switch, validates the
	// requested type, then filters the API response by interface type and optional
	// interface names. Results are returned in a map keyed by interface name.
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

	interfaces := make(map[string]NDFCInterfacesValue, len(list.Interfaces))
	for index, rawInterface := range list.Interfaces {
		var item NDFCInterfacesValue
		if err := unmarshalInterfaceResponse(rawInterface, &item); err != nil {
			resp.Diagnostics.AddError("Error Decoding Interface", fmt.Sprintf("Could not decode interface at index %d: %v", index, err))
			return
		}
		if item.InterfaceType != interfaceType {
			continue
		}
		if item.InterfaceName == "" {
			resp.Diagnostics.AddError("Invalid Interface Response", fmt.Sprintf("Interface at index %d has no interfaceName.", index))
			return
		}
		if len(requestedNames) > 0 {
			if _, ok := requestedNames[item.InterfaceName]; !ok {
				continue
			}
		}
		if _, duplicate := interfaces[item.InterfaceName]; duplicate {
			resp.Diagnostics.AddError("Invalid Interface Response", fmt.Sprintf("The response contains duplicate interface name %q.", item.InterfaceName))
			return
		}
		interfaces[item.InterfaceName] = item
	}

	result := NDFCInterfaceModel{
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

// setInterfaceModelData converts the decoded API model into Terraform values.
// The generated converter represents zero map entries as null; this datasource
// normalizes that result to a known empty map so callers can safely count and
// iterate when a valid filter matches no interfaces.
func setInterfaceModelData(ctx context.Context, data *InterfaceModel, result *NDFCInterfaceModel) diag.Diagnostics {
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

// knownRequiredString returns a trimmed required string, treating null and
// unknown Terraform values as missing until they can be resolved.
func knownRequiredString(value string, isNull, isUnknown bool) string {
	if isNull || isUnknown {
		return ""
	}
	return strings.TrimSpace(value)
}

// isSupportedInterfaceType reports whether interface_type is one of the
// datasource's documented interface types.
func isSupportedInterfaceType(interfaceType string) bool {
	for _, supportedType := range supportedInterfaceTypes {
		if interfaceType == supportedType {
			return true
		}
	}
	return false
}

// interfaceListResponse models the collection returned by the ND list endpoint.
// Raw messages are decoded individually so malformed entries can report their
// index in diagnostics.
type interfaceListResponse struct {
	Interfaces []json.RawMessage `json:"interfaces"`
}
