package resource_interface_vpc

import (
	"context"

	"terraform-provider-nd/internal/manage/resource_interface_common"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/netascode/go-nd"
)

var _ resource_interface_common.InterfaceModel = (*InterfaceVpcModel)(nil)

func (model *InterfaceVpcModel) GetFabricName() string {
	return model.FabricName.ValueString()
}

func (model *InterfaceVpcModel) GetInterfaceType() string {
	return "vpc"
}

type vpcHandler struct {
	resource_interface_common.DefaultInterfaceHandler
}

func vpcHandlerData(model resource_interface_common.InterfaceModel) *resource_interface_common.NDFCInterfaceCommonModel {
	data := model.GetModelData()
	data.Id = model.(*InterfaceVpcModel).Id.ValueString()
	return data
}

func (vpcHandler) Create(ctx context.Context, client *nd.Client, diagnostics *diag.Diagnostics, model resource_interface_common.InterfaceModel) {
	data := vpcHandlerData(model)
	RscCreateInterfaces(ctx, client, diagnostics, data)
	if !diagnostics.HasError() {
		diagnostics.Append(model.SetModelData(data)...)
	}
}

func (vpcHandler) Read(ctx context.Context, client *nd.Client, diagnostics *diag.Diagnostics, model resource_interface_common.InterfaceModel) bool {
	data := vpcHandlerData(model)
	found := RscGetInterfaces(ctx, client, diagnostics, data)
	if found && !diagnostics.HasError() {
		diagnostics.Append(model.SetModelData(data)...)
	}
	return found
}

func (vpcHandler) Update(ctx context.Context, client *nd.Client, diagnostics *diag.Diagnostics, state, plan resource_interface_common.InterfaceModel) {
	data := vpcHandlerData(plan)
	RscUpdateInterfaces(ctx, client, diagnostics, state.GetModelData(), data)
	if !diagnostics.HasError() {
		diagnostics.Append(plan.SetModelData(data)...)
	}
}

func (vpcHandler) Delete(ctx context.Context, client *nd.Client, diagnostics *diag.Diagnostics, model resource_interface_common.InterfaceModel) {
	RscDeleteInterfaces(ctx, client, diagnostics, model.GetModelData())
}
