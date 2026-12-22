package resource_interface_vpc

import (
	"terraform-provider-nd/internal/manage/resource_interface_common"
	"terraform-provider-nd/internal/registry"
)

func init() {
	registry.RegisterResource(ModuleKey, NewInterfaceVpcResource)
	resource_interface_common.RegisterInterfaceHandler("vpc", vpcHandler{})
}
