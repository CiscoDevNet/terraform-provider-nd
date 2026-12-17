package resource_interface_vpc

import "terraform-provider-nd/internal/registry"

func init() {
	registry.RegisterResource(ModuleKey, NewInterfaceVpcResource)
}
