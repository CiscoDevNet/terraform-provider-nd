// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

// Code generated;  DO NOT EDIT.

package resource_interface_loopback

import (
	"context"
	"log"
	"terraform-provider-nd/internal/manage/resource_interface_common"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func (v *InterfaceLoopbackModel) SetModelData(jsonData *resource_interface_common.NDFCInterfaceCommonModel) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.Id != "" {
		v.Id = types.StringValue(jsonData.Id)
	} else {
		v.Id = types.StringNull()
	}

	if jsonData.FabricName != "" {
		v.FabricName = types.StringValue(jsonData.FabricName)
	} else {
		v.FabricName = types.StringNull()
	}

	if jsonData.SwitchId != "" {
		v.SwitchId = types.StringValue(jsonData.SwitchId)
	} else {
		v.SwitchId = types.StringNull()
	}

	v.Deploy = types.BoolValue(jsonData.Deploy)
	if len(jsonData.Interfaces) == 0 {
		log.Printf("v.Interfaces is empty")
		v.Interfaces = types.MapNull(InterfacesValue{}.Type(context.Background()))
	} else {
		mapData := make(map[string]InterfacesValue)
		for key, item := range jsonData.Interfaces {
			data := new(InterfacesValue)
			err = data.SetValue(&item)
			if err != nil {
				log.Printf("Error in InterfacesValue.SetValue")
				return err
			}
			data.state = attr.ValueStateKnown
			mapData[key] = *data
		}
		v.Interfaces, err = types.MapValueFrom(context.Background(), InterfacesValue{}.Type(context.Background()), mapData)
		if err != nil {
			log.Printf("Error in converting map[string]InterfacesValue to  Map")

		}
	}

	return err
}

func (v *InterfacesValue) SetValue(jsonData *resource_interface_common.NDFCInterfacesValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.SwitchId != "" {
		v.SwitchId = types.StringValue(jsonData.SwitchId)
	} else {
		v.SwitchId = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.NetworkOsType != "" {
		v.NetworkOsType = types.StringValue(jsonData.ConfigData.NetworkOS.NetworkOsType)
	} else {
		v.NetworkOsType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyType != "" {
		v.PolicyType = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyType)
	} else {
		v.PolicyType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.TemplateName != "" {
		v.TemplateName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.TemplateName)
	} else {
		v.TemplateName = types.StringNull()
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.TemplateConfig) == 0 {
		log.Printf("v.TemplateConfig is empty")
		v.TemplateConfig = types.MapNull(types.StringType)
	} else {
		mapData := make(map[string]attr.Value, len(jsonData.ConfigData.NetworkOS.Policy.TemplateConfig))
		for key, item := range jsonData.ConfigData.NetworkOS.Policy.TemplateConfig {
			mapData[key] = types.StringValue(item)
		}
		v.TemplateConfig, err = types.MapValue(types.StringType, mapData)
		if err != nil {
			log.Printf("Error in converting map[string]string to Map")
			return err
		}
	}

	if jsonData.ConfigData.NetworkOS.Policy.AdminState != nil {
		v.AdminState = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.AdminState)
	} else {
		v.AdminState = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Description != "" {
		v.Description = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Description)
	} else {
		v.Description = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.FreeformConfig != "" {
		v.FreeformConfig = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.FreeformConfig)
	} else {
		v.FreeformConfig = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Ip != "" {
		v.Ip = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Ip)
	} else {
		v.Ip = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.Ipv6 != "" {
		v.Ipv6 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.Ipv6)
	} else {
		v.Ipv6 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.VrfInterface != "" {
		v.VrfInterface = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.VrfInterface)
	} else {
		v.VrfInterface = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.RouteMapTag != nil {
		v.RouteMapTag = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.RouteMapTag)
	} else {
		v.RouteMapTag = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.RoutingTag != "" {
		v.RoutingTag = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.RoutingTag)
	} else {
		v.RoutingTag = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.EnablePim != nil {
		v.EnablePim = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.EnablePim)
	} else {
		v.EnablePim = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.SecondaryIp != "" {
		v.SecondaryIp = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.SecondaryIp)
	} else {
		v.SecondaryIp = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.AdvertiseLoopback != nil {
		v.AdvertiseLoopback = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.AdvertiseLoopback)
	} else {
		v.AdvertiseLoopback = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.IsServiceReflect != nil {
		v.IsServiceReflect = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.IsServiceReflect)
	} else {
		v.IsServiceReflect = types.BoolNull()
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.SecondaryIpList) == 0 {
		log.Printf("v.SecondaryIpList is empty")
		v.SecondaryIpList = types.ListNull(SecondaryIpListValue{}.Type(context.Background()))
	} else {
		listData := make([]SecondaryIpListValue, len(jsonData.ConfigData.NetworkOS.Policy.SecondaryIpList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.SecondaryIpList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.SecondaryIpList, err = types.ListValueFrom(context.Background(), SecondaryIpListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}

	return err
}

func (v *SecondaryIpListValue) SetValue(jsonData *resource_interface_common.NDFCSecondaryIpListValue) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.Ip != "" {
		v.Ip = types.StringValue(jsonData.Ip)
	} else {
		v.Ip = types.StringNull()
	}

	if jsonData.Prefix != nil {
		v.Prefix = types.Int64Value(*jsonData.Prefix)
	} else {
		v.Prefix = types.Int64Null()
	}

	return err
}

func (v InterfaceLoopbackModel) GetModelData() *resource_interface_common.NDFCInterfaceCommonModel {
	var data = new(resource_interface_common.NDFCInterfaceCommonModel)

	//MARSHAL_BODY

	if !v.FabricName.IsNull() && !v.FabricName.IsUnknown() {
		data.FabricName = v.FabricName.ValueString()
	} else {
		data.FabricName = ""
	}

	if !v.SwitchId.IsNull() && !v.SwitchId.IsUnknown() {
		data.SwitchId = v.SwitchId.ValueString()
	} else {
		data.SwitchId = ""
	}

	if !v.Deploy.IsNull() && !v.Deploy.IsUnknown() {
		data.Deploy = v.Deploy.ValueBool()
	}

	if !v.Interfaces.IsNull() && !v.Interfaces.IsUnknown() {
		elements1 := make(map[string]InterfacesValue, len(v.Interfaces.Elements()))

		data.Interfaces = make(map[string]resource_interface_common.NDFCInterfacesValue)
		diag := v.Interfaces.ElementsAs(context.Background(), &elements1, false)
		if diag != nil {
			panic(diag)
		}
		for k1, ele1 := range elements1 {
			data1 := new(resource_interface_common.NDFCInterfacesValue)

			// interface_name | String| []| true

			// interface_type | String| []| true

			// switch_id | String| []| false
			if !ele1.SwitchId.IsNull() && !ele1.SwitchId.IsUnknown() {

				data1.SwitchId = ele1.SwitchId.ValueString()
			} else {
				data1.SwitchId = ""
			}

			// mode | String| [configData]| true

			// network_os_type | String| [configData networkOS]| false
			if !ele1.NetworkOsType.IsNull() && !ele1.NetworkOsType.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.NetworkOsType = ele1.NetworkOsType.ValueString()
			} else {
				data1.ConfigData.NetworkOS.NetworkOsType = ""
			}

			// policy_type | String| [configData networkOS policy]| false
			if !ele1.PolicyType.IsNull() && !ele1.PolicyType.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.PolicyType = ele1.PolicyType.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.PolicyType = ""
			}

			// template_name | String| [configData networkOS policy]| false
			if !ele1.TemplateName.IsNull() && !ele1.TemplateName.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.TemplateName = ele1.TemplateName.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.TemplateName = ""
			}

			// template_config | Map:String| [configData networkOS policy]| false
			if !ele1.TemplateConfig.IsNull() && !ele1.TemplateConfig.IsUnknown() {
				//-----inline nested----
				mapStringData := make(map[string]string, len(ele1.TemplateConfig.Elements()))
				dg := ele1.TemplateConfig.ElementsAs(context.Background(), &mapStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.ConfigData.NetworkOS.Policy.TemplateConfig = mapStringData
			}

			// admin_state | Bool| [configData networkOS policy]| false
			if !ele1.AdminState.IsNull() && !ele1.AdminState.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.AdminState = new(bool)
				*data1.ConfigData.NetworkOS.Policy.AdminState = ele1.AdminState.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.AdminState = nil
			}

			// description | String| [configData networkOS policy]| false
			if !ele1.Description.IsNull() && !ele1.Description.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Description = ele1.Description.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Description = ""
			}

			// freeform_config | String| [configData networkOS policy]| false
			if !ele1.FreeformConfig.IsNull() && !ele1.FreeformConfig.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.FreeformConfig = ele1.FreeformConfig.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.FreeformConfig = ""
			}

			// ip | String| [configData networkOS policy]| false
			if !ele1.Ip.IsNull() && !ele1.Ip.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Ip = ele1.Ip.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Ip = ""
			}

			// ipv6 | String| [configData networkOS policy]| false
			if !ele1.Ipv6.IsNull() && !ele1.Ipv6.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.Ipv6 = ele1.Ipv6.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.Ipv6 = ""
			}

			// vrf_interface | String| [configData networkOS policy]| false
			if !ele1.VrfInterface.IsNull() && !ele1.VrfInterface.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.VrfInterface = ele1.VrfInterface.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.VrfInterface = ""
			}

			// route_map_tag | Int64| [configData networkOS policy]| false
			if !ele1.RouteMapTag.IsNull() && !ele1.RouteMapTag.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.RouteMapTag = new(int64)
				*data1.ConfigData.NetworkOS.Policy.RouteMapTag = ele1.RouteMapTag.ValueInt64()

			} else {
				data1.ConfigData.NetworkOS.Policy.RouteMapTag = nil
			}

			// routing_tag | String| [configData networkOS policy]| false
			if !ele1.RoutingTag.IsNull() && !ele1.RoutingTag.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.RoutingTag = ele1.RoutingTag.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.RoutingTag = ""
			}

			// enable_pim | Bool| [configData networkOS policy]| false
			if !ele1.EnablePim.IsNull() && !ele1.EnablePim.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.EnablePim = new(bool)
				*data1.ConfigData.NetworkOS.Policy.EnablePim = ele1.EnablePim.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.EnablePim = nil
			}

			// secondary_ip | String| [configData networkOS policy]| false
			if !ele1.SecondaryIp.IsNull() && !ele1.SecondaryIp.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.SecondaryIp = ele1.SecondaryIp.ValueString()
			} else {
				data1.ConfigData.NetworkOS.Policy.SecondaryIp = ""
			}

			// advertise_loopback | Bool| [configData networkOS policy]| false
			if !ele1.AdvertiseLoopback.IsNull() && !ele1.AdvertiseLoopback.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.AdvertiseLoopback = new(bool)
				*data1.ConfigData.NetworkOS.Policy.AdvertiseLoopback = ele1.AdvertiseLoopback.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.AdvertiseLoopback = nil
			}

			// is_service_reflect | Bool| [configData networkOS policy]| false
			if !ele1.IsServiceReflect.IsNull() && !ele1.IsServiceReflect.IsUnknown() {
				//-----inline nested----
				data1.ConfigData.NetworkOS.Policy.IsServiceReflect = new(bool)
				*data1.ConfigData.NetworkOS.Policy.IsServiceReflect = ele1.IsServiceReflect.ValueBool()
			} else {
				data1.ConfigData.NetworkOS.Policy.IsServiceReflect = nil
			}

			// secondary_ip_list | List| [configData networkOS policy]| false//-----inline nested----

			if !ele1.SecondaryIpList.IsNull() && !ele1.SecondaryIpList.IsUnknown() {

				data1.ConfigData.NetworkOS.Policy.SecondaryIpList = make([]resource_interface_common.NDFCSecondaryIpListValue, len(ele1.SecondaryIpList.Elements()))
				elements2 := make([]SecondaryIpListValue, len(ele1.SecondaryIpList.Elements()))
				diag := ele1.SecondaryIpList.ElementsAs(context.Background(), &elements2, false)
				if diag.HasError() {
					panic(diag.Errors())
				}
				for i2, ele2 := range elements2 {
					data2 := new(resource_interface_common.NDFCSecondaryIpListValue)
					if !ele2.Ip.IsNull() && !ele2.Ip.IsUnknown() {
						data2.Ip = ele2.Ip.ValueString()
					} else {
						data2.Ip = ""
					}
					data1.ConfigData.NetworkOS.Policy.SecondaryIpList[i2] = *data2
					if !ele2.Prefix.IsNull() && !ele2.Prefix.IsUnknown() {
						data2.Prefix = new(int64)
						*data2.Prefix = ele2.Prefix.ValueInt64()

					} else {
						data2.Prefix = nil
					}
					data1.ConfigData.NetworkOS.Policy.SecondaryIpList[i2] = *data2
				}
			}

			data.Interfaces[k1] = *data1

		}
	}

	return data
}
