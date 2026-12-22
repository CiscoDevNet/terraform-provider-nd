// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

// Code generated;  DO NOT EDIT.

package resource_networks

import (
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type NDFCNetworksModel struct {
	FabricName string                       `json:"-"`
	Deploy     bool                         `json:"-"`
	Networks   map[string]NDFCNetworksValue `json:"networks,omitempty"`
}

type NDFCNetworksValue struct {
	FabricName     string                          `json:"fabricName,omitempty"`
	NetworkName    string                          `json:"networkName,omitempty"`
	NetworkType    string                          `json:"networkType,omitempty"`
	VrfName        string                          `json:"vrfName,omitempty"`
	NetworkId      *int64                          `json:"networkId,omitempty"`
	VlanId         *int64                          `json:"vlanId,omitempty"`
	DisplayName    string                          `json:"displayName,omitempty"`
	NetworkMode    string                          `json:"networkMode,omitempty"`
	NetworkStatus  string                          `json:"-"`
	MulticastGroup string                          `json:"-"`
	Deploy         bool                            `json:"-"`
	Attachments    map[string]NDFCAttachmentsValue `json:"-"`
	L2Data         NDFCL2DataValue                 `json:"l2Data,omitempty"`
	L3Data         NDFCL3DataValue                 `json:"l3Data,omitempty"`
}

type NDFCAttachmentsValue struct {
	NetworkName     string                  `json:"networkName,omitempty"`
	SwitchId        string                  `json:"switchId,omitempty"`
	PeerSwitchId    string                  `json:"peerSwitchId,omitempty"`
	Attached        *bool                   `json:"attach,omitempty"`
	AttachState     string                  `json:"status,omitempty"`
	SwitchName      string                  `json:"switchName,omitempty"`
	Vlan            *int64                  `json:"vlanId,omitempty"`
	FreeformConfig  string                  `json:"extraConfig,omitempty"`
	SwitchPorts     []string                `json:"-"`
	AccessPorts     []string                `json:"-"`
	NativeVlanPorts []string                `json:"-"`
	InstanceValues  NDFCInstanceValuesValue `json:"instanceValues,omitempty"`
}

type NDFCInstanceValuesValue struct {
	SviEnabled        *bool    `json:"sviEnabled,omitempty"`
	RouteTargetImport []string `json:"switchRouteTargetImport,omitempty"`
	RouteTargetExport []string `json:"switchRouteTargetExport,omitempty"`
}

type NDFCL2DataValue struct {
	VlanName string `json:"vlanName,omitempty"`
}

type NDFCL3DataValue struct {
	GatewayIpv4Address            string                    `json:"gatewayIpv4Address,omitempty"`
	GatewayIpv6Address            string                    `json:"gatewayIpv6Address,omitempty"`
	SecondaryGatewayIpv4Addresses []string                  `json:"secondaryGatewayIpv4Collection,omitempty"`
	SecondaryGatewayIpv6Addresses []string                  `json:"secondaryGatewayIpv6Collection,omitempty"`
	InterfaceDescription          string                    `json:"vlanInterfaceDescription,omitempty"`
	Mtu                           *int64                    `json:"mtu,omitempty"`
	ArpSuppression                *bool                     `json:"arpSuppression,omitempty"`
	RoutingTag                    *int64                    `json:"routingTag,omitempty"`
	FabricData                    NDFCL3DataFabricDataValue `json:"fabricData,omitempty"`
}

type NDFCL3DataFabricDataValue struct {
	DhcpRelayLoopbackId *int64                `json:"loopbackId,omitempty"`
	Trm                 *bool                 `json:"ipv4Trm,omitempty"`
	IgmpVersion         *int64                `json:"igmpVersion,omitempty"`
	Netflow             *bool                 `json:"netflow,omitempty"`
	L2NetflowMonitor    string                `json:"l2NetflowMonitor,omitempty"`
	L3NetflowMonitor    string                `json:"l3NetflowMonitor,omitempty"`
	GatewayOnBorder     *bool                 `json:"gatewayOnBorder,omitempty"`
	DhcpServers         NDFCDhcpServersValues `json:"dhcpServers,omitempty"`
}

type NDFCDhcpServersValues []NDFCDhcpServersValue

type NDFCDhcpServersValue struct {
	ServerAddress string `json:"serverAddress,omitempty"`
	ServerVrf     string `json:"serverVrf,omitempty"`
}

func (v *NetworksModel) SetModelData(jsonData *NDFCNetworksModel) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

	if jsonData.FabricName != "" {
		v.FabricName = types.StringValue(jsonData.FabricName)
	} else {
		v.FabricName = types.StringNull()
	}

	v.Deploy = types.BoolValue(jsonData.Deploy)
	if len(jsonData.Networks) == 0 {
		log.Printf("v.Networks is empty")
		v.Networks = types.MapNull(NetworksValue{}.Type(context.Background()))
	} else {
		mapData := make(map[string]NetworksValue)
		for key, item := range jsonData.Networks {
			data := new(NetworksValue)
			err = data.SetValue(&item)
			if err != nil {
				log.Printf("Error in NetworksValue.SetValue")
				return err
			}
			data.state = attr.ValueStateKnown
			mapData[key] = *data
		}
		v.Networks, err = types.MapValueFrom(context.Background(), NetworksValue{}.Type(context.Background()), mapData)
		if err != nil {
			log.Printf("Error in converting map[string]NetworksValue to  Map")

		}
	}

	return err
}

func (v *NetworksValue) SetValue(jsonData *NDFCNetworksValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.VrfName != "" {
		v.VrfName = types.StringValue(jsonData.VrfName)
	} else {
		v.VrfName = types.StringNull()
	}

	if jsonData.NetworkId != nil {
		v.NetworkId = types.Int64Value(*jsonData.NetworkId)
	} else {
		v.NetworkId = types.Int64Null()
	}

	if jsonData.VlanId != nil {
		v.VlanId = types.Int64Value(*jsonData.VlanId)
	} else {
		v.VlanId = types.Int64Null()
	}

	if jsonData.DisplayName != "" {
		v.DisplayName = types.StringValue(jsonData.DisplayName)
	} else {
		v.DisplayName = types.StringNull()
	}

	if jsonData.NetworkMode != "" {
		v.NetworkMode = types.StringValue(jsonData.NetworkMode)
	} else {
		v.NetworkMode = types.StringNull()
	}

	if jsonData.NetworkStatus != "" {
		v.NetworkStatus = types.StringValue(jsonData.NetworkStatus)
	} else {
		v.NetworkStatus = types.StringNull()
	}

	if jsonData.L2Data.VlanName != "" {
		v.VlanName = types.StringValue(jsonData.L2Data.VlanName)
	} else {
		v.VlanName = types.StringNull()
	}

	if jsonData.MulticastGroup != "" {
		v.MulticastGroup = types.StringValue(jsonData.MulticastGroup)
	} else {
		v.MulticastGroup = types.StringNull()
	}

	if jsonData.L3Data.GatewayIpv4Address != "" {
		v.GatewayIpv4Address = types.StringValue(jsonData.L3Data.GatewayIpv4Address)
	} else {
		v.GatewayIpv4Address = types.StringNull()
	}

	if jsonData.L3Data.GatewayIpv6Address != "" {
		v.GatewayIpv6Address = types.StringValue(jsonData.L3Data.GatewayIpv6Address)
	} else {
		v.GatewayIpv6Address = types.StringNull()
	}

	if len(jsonData.L3Data.SecondaryGatewayIpv4Addresses) == 0 {
		log.Printf("v.SecondaryGatewayIpv4Addresses is empty")
		v.SecondaryGatewayIpv4Addresses = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.L3Data.SecondaryGatewayIpv4Addresses))
		for i, item := range jsonData.L3Data.SecondaryGatewayIpv4Addresses {
			listData[i] = types.StringValue(item)
		}
		v.SecondaryGatewayIpv4Addresses, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.L3Data.SecondaryGatewayIpv6Addresses) == 0 {
		log.Printf("v.SecondaryGatewayIpv6Addresses is empty")
		v.SecondaryGatewayIpv6Addresses = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.L3Data.SecondaryGatewayIpv6Addresses))
		for i, item := range jsonData.L3Data.SecondaryGatewayIpv6Addresses {
			listData[i] = types.StringValue(item)
		}
		v.SecondaryGatewayIpv6Addresses, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.L3Data.InterfaceDescription != "" {
		v.InterfaceDescription = types.StringValue(jsonData.L3Data.InterfaceDescription)
	} else {
		v.InterfaceDescription = types.StringNull()
	}

	if jsonData.L3Data.Mtu != nil {
		v.Mtu = types.Int64Value(*jsonData.L3Data.Mtu)
	} else {
		v.Mtu = types.Int64Null()
	}

	if jsonData.L3Data.ArpSuppression != nil {
		v.ArpSuppression = types.BoolValue(*jsonData.L3Data.ArpSuppression)
	} else {
		v.ArpSuppression = types.BoolNull()
	}

	if jsonData.L3Data.RoutingTag != nil {
		v.RoutingTag = types.Int64Value(*jsonData.L3Data.RoutingTag)
	} else {
		v.RoutingTag = types.Int64Null()
	}

	if jsonData.L3Data.FabricData.DhcpRelayLoopbackId != nil {
		v.DhcpRelayLoopbackId = types.Int64Value(*jsonData.L3Data.FabricData.DhcpRelayLoopbackId)
	} else {
		v.DhcpRelayLoopbackId = types.Int64Null()
	}

	if jsonData.L3Data.FabricData.Trm != nil {
		v.Trm = types.BoolValue(*jsonData.L3Data.FabricData.Trm)
	} else {
		v.Trm = types.BoolNull()
	}

	if jsonData.L3Data.FabricData.IgmpVersion != nil {
		v.IgmpVersion = types.Int64Value(*jsonData.L3Data.FabricData.IgmpVersion)
	} else {
		v.IgmpVersion = types.Int64Null()
	}

	if jsonData.L3Data.FabricData.Netflow != nil {
		v.Netflow = types.BoolValue(*jsonData.L3Data.FabricData.Netflow)
	} else {
		v.Netflow = types.BoolNull()
	}

	if jsonData.L3Data.FabricData.L2NetflowMonitor != "" {
		v.L2NetflowMonitor = types.StringValue(jsonData.L3Data.FabricData.L2NetflowMonitor)
	} else {
		v.L2NetflowMonitor = types.StringNull()
	}

	if jsonData.L3Data.FabricData.L3NetflowMonitor != "" {
		v.L3NetflowMonitor = types.StringValue(jsonData.L3Data.FabricData.L3NetflowMonitor)
	} else {
		v.L3NetflowMonitor = types.StringNull()
	}

	if jsonData.L3Data.FabricData.GatewayOnBorder != nil {
		v.GatewayOnBorder = types.BoolValue(*jsonData.L3Data.FabricData.GatewayOnBorder)
	} else {
		v.GatewayOnBorder = types.BoolNull()
	}

	v.Deploy = types.BoolValue(jsonData.Deploy)
	if len(jsonData.Attachments) == 0 {
		log.Printf("v.Attachments is empty")
		v.Attachments = types.MapNull(AttachmentsValue{}.Type(context.Background()))
	} else {
		mapData := make(map[string]AttachmentsValue)
		for key, item := range jsonData.Attachments {
			data := new(AttachmentsValue)
			err = data.SetValue(&item)
			if err != nil {
				log.Printf("Error in AttachmentsValue.SetValue")
				return err
			}
			data.state = attr.ValueStateKnown
			mapData[key] = *data
		}
		v.Attachments, err = types.MapValueFrom(context.Background(), AttachmentsValue{}.Type(context.Background()), mapData)
		if err != nil {
			log.Printf("Error in converting map[string]AttachmentsValue to  Map")

		}
	}
	if len(jsonData.L3Data.FabricData.DhcpServers) == 0 {
		log.Printf("v.DhcpServers is empty")
		v.DhcpServers = types.ListNull(DhcpServersValue{}.Type(context.Background()))
	} else {
		listData := make([]DhcpServersValue, len(jsonData.L3Data.FabricData.DhcpServers))
		for i, item := range jsonData.L3Data.FabricData.DhcpServers {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.DhcpServers, err = types.ListValueFrom(context.Background(), DhcpServersValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}

	return err
}

func (v *AttachmentsValue) SetValue(jsonData *NDFCAttachmentsValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.Attached != nil {
		v.Attached = types.BoolValue(*jsonData.Attached)

	} else {
		v.Attached = types.BoolNull()
	}

	if jsonData.AttachState != "" {
		v.AttachState = types.StringValue(jsonData.AttachState)
	} else {
		v.AttachState = types.StringNull()
	}

	if jsonData.SwitchName != "" {
		v.SwitchName = types.StringValue(jsonData.SwitchName)
	} else {
		v.SwitchName = types.StringNull()
	}

	if jsonData.Vlan != nil {
		v.Vlan = types.Int64Value(*jsonData.Vlan)
	} else {
		v.Vlan = types.Int64Null()
	}

	if jsonData.FreeformConfig != "" {
		v.FreeformConfig = types.StringValue(jsonData.FreeformConfig)
	} else {
		v.FreeformConfig = types.StringNull()
	}

	if jsonData.InstanceValues.SviEnabled != nil {
		v.SviEnabled = types.BoolValue(*jsonData.InstanceValues.SviEnabled)
	} else {
		v.SviEnabled = types.BoolNull()
	}

	if len(jsonData.InstanceValues.RouteTargetImport) == 0 {
		log.Printf("v.RouteTargetImport is empty")
		v.RouteTargetImport = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.InstanceValues.RouteTargetImport))
		for i, item := range jsonData.InstanceValues.RouteTargetImport {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetImport, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.InstanceValues.RouteTargetExport) == 0 {
		log.Printf("v.RouteTargetExport is empty")
		v.RouteTargetExport = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.InstanceValues.RouteTargetExport))
		for i, item := range jsonData.InstanceValues.RouteTargetExport {
			listData[i] = types.StringValue(item)
		}
		v.RouteTargetExport, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.SwitchPorts) == 0 {
		log.Printf("v.SwitchPorts is empty")
		v.SwitchPorts = types.SetNull(types.StringType)
		if err != nil {
			log.Printf("Error in converting []string to  List %v", err)
			return err
		}
	} else {
		listData := make([]attr.Value, len(jsonData.SwitchPorts))
		for i, item := range jsonData.SwitchPorts {
			listData[i] = types.StringValue(item)
		}
		v.SwitchPorts, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.AccessPorts) == 0 {
		log.Printf("v.AccessPorts is empty")
		v.AccessPorts = types.SetNull(types.StringType)
		if err != nil {
			log.Printf("Error in converting []string to  List %v", err)
			return err
		}
	} else {
		listData := make([]attr.Value, len(jsonData.AccessPorts))
		for i, item := range jsonData.AccessPorts {
			listData[i] = types.StringValue(item)
		}
		v.AccessPorts, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.NativeVlanPorts) == 0 {
		log.Printf("v.NativeVlanPorts is empty")
		v.NativeVlanPorts = types.SetNull(types.StringType)
		if err != nil {
			log.Printf("Error in converting []string to  List %v", err)
			return err
		}
	} else {
		listData := make([]attr.Value, len(jsonData.NativeVlanPorts))
		for i, item := range jsonData.NativeVlanPorts {
			listData[i] = types.StringValue(item)
		}
		v.NativeVlanPorts, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	return err
}

func (v *DhcpServersValue) SetValue(jsonData *NDFCDhcpServersValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.ServerAddress != "" {
		v.ServerAddress = types.StringValue(jsonData.ServerAddress)
	} else {
		v.ServerAddress = types.StringNull()
	}

	if jsonData.ServerVrf != "" {
		v.ServerVrf = types.StringValue(jsonData.ServerVrf)
	} else {
		v.ServerVrf = types.StringNull()
	}

	return err
}

func (v NetworksModel) GetModelData() *NDFCNetworksModel {
	var data = new(NDFCNetworksModel)

	//MARSHAL_BODY

	if !v.FabricName.IsNull() && !v.FabricName.IsUnknown() {
		data.FabricName = v.FabricName.ValueString()
	} else {
		data.FabricName = ""
	}

	if !v.Deploy.IsNull() && !v.Deploy.IsUnknown() {
		data.Deploy = v.Deploy.ValueBool()
	}

	if !v.Networks.IsNull() && !v.Networks.IsUnknown() {
		elements1 := make(map[string]NetworksValue, len(v.Networks.Elements()))

		data.Networks = make(map[string]NDFCNetworksValue)

		diag := v.Networks.ElementsAs(context.Background(), &elements1, false)
		if diag != nil {
			panic(diag)
		}
		for k1, ele1 := range elements1 {
			data1 := new(NDFCNetworksValue)

			// fabric_name | String| []| true

			// network_name | String| []| true

			// network_type | String| []| true

			// vrf_name | String| []| false
			if !ele1.VrfName.IsNull() && !ele1.VrfName.IsUnknown() {

				data1.VrfName = ele1.VrfName.ValueString()
			} else {
				data1.VrfName = ""
			}

			// network_id | Int64| []| false
			if !ele1.NetworkId.IsNull() && !ele1.NetworkId.IsUnknown() {

				data1.NetworkId = new(int64)
				*data1.NetworkId = ele1.NetworkId.ValueInt64()

			} else {
				data1.NetworkId = nil
			}

			// vlan_id | Int64| []| false
			if !ele1.VlanId.IsNull() && !ele1.VlanId.IsUnknown() {

				data1.VlanId = new(int64)
				*data1.VlanId = ele1.VlanId.ValueInt64()

			} else {
				data1.VlanId = nil
			}

			// display_name | String| []| false
			if !ele1.DisplayName.IsNull() && !ele1.DisplayName.IsUnknown() {

				data1.DisplayName = ele1.DisplayName.ValueString()
			} else {
				data1.DisplayName = ""
			}

			// network_mode | String| []| false
			if !ele1.NetworkMode.IsNull() && !ele1.NetworkMode.IsUnknown() {

				data1.NetworkMode = ele1.NetworkMode.ValueString()
			} else {
				data1.NetworkMode = ""
			}

			// network_status | String| []| false

			// vlan_name | String| [l2Data]| false
			if !ele1.VlanName.IsNull() && !ele1.VlanName.IsUnknown() {
				//-----inline nested----
				data1.L2Data.VlanName = ele1.VlanName.ValueString()
			} else {
				data1.L2Data.VlanName = ""
			}

			// multicast_group | String| []| false
			if !ele1.MulticastGroup.IsNull() && !ele1.MulticastGroup.IsUnknown() {

				data1.MulticastGroup = ele1.MulticastGroup.ValueString()
			} else {
				data1.MulticastGroup = ""
			}

			// gateway_ipv4_address | String| [l3Data]| false
			if !ele1.GatewayIpv4Address.IsNull() && !ele1.GatewayIpv4Address.IsUnknown() {
				//-----inline nested----
				data1.L3Data.GatewayIpv4Address = ele1.GatewayIpv4Address.ValueString()
			} else {
				data1.L3Data.GatewayIpv4Address = ""
			}

			// gateway_ipv6_address | String| [l3Data]| false
			if !ele1.GatewayIpv6Address.IsNull() && !ele1.GatewayIpv6Address.IsUnknown() {
				//-----inline nested----
				data1.L3Data.GatewayIpv6Address = ele1.GatewayIpv6Address.ValueString()
			} else {
				data1.L3Data.GatewayIpv6Address = ""
			}

			// secondary_gateway_ipv4_addresses | List:String| [l3Data]| false
			if !ele1.SecondaryGatewayIpv4Addresses.IsNull() && !ele1.SecondaryGatewayIpv4Addresses.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.SecondaryGatewayIpv4Addresses.Elements()))
				dg := ele1.SecondaryGatewayIpv4Addresses.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.L3Data.SecondaryGatewayIpv4Addresses = make([]string, len(listStringData))
				copy(data1.L3Data.SecondaryGatewayIpv4Addresses, listStringData)
			}

			// secondary_gateway_ipv6_addresses | List:String| [l3Data]| false
			if !ele1.SecondaryGatewayIpv6Addresses.IsNull() && !ele1.SecondaryGatewayIpv6Addresses.IsUnknown() {
				//-----inline nested----
				listStringData := make([]string, len(ele1.SecondaryGatewayIpv6Addresses.Elements()))
				dg := ele1.SecondaryGatewayIpv6Addresses.ElementsAs(context.Background(), &listStringData, false)
				if dg.HasError() {
					panic(dg.Errors())
				}
				data1.L3Data.SecondaryGatewayIpv6Addresses = make([]string, len(listStringData))
				copy(data1.L3Data.SecondaryGatewayIpv6Addresses, listStringData)
			}

			// interface_description | String| [l3Data]| false
			if !ele1.InterfaceDescription.IsNull() && !ele1.InterfaceDescription.IsUnknown() {
				//-----inline nested----
				data1.L3Data.InterfaceDescription = ele1.InterfaceDescription.ValueString()
			} else {
				data1.L3Data.InterfaceDescription = ""
			}

			// mtu | Int64| [l3Data]| false
			if !ele1.Mtu.IsNull() && !ele1.Mtu.IsUnknown() {
				//-----inline nested----
				data1.L3Data.Mtu = new(int64)
				*data1.L3Data.Mtu = ele1.Mtu.ValueInt64()

			} else {
				data1.L3Data.Mtu = nil
			}

			// arp_suppression | Bool| [l3Data]| false
			if !ele1.ArpSuppression.IsNull() && !ele1.ArpSuppression.IsUnknown() {
				//-----inline nested----
				data1.L3Data.ArpSuppression = new(bool)
				*data1.L3Data.ArpSuppression = ele1.ArpSuppression.ValueBool()
			} else {
				data1.L3Data.ArpSuppression = nil
			}

			// routing_tag | Int64| [l3Data]| false
			if !ele1.RoutingTag.IsNull() && !ele1.RoutingTag.IsUnknown() {
				//-----inline nested----
				data1.L3Data.RoutingTag = new(int64)
				*data1.L3Data.RoutingTag = ele1.RoutingTag.ValueInt64()

			} else {
				data1.L3Data.RoutingTag = nil
			}

			// dhcp_relay_loopback_id | Int64| [l3Data fabricData]| false
			if !ele1.DhcpRelayLoopbackId.IsNull() && !ele1.DhcpRelayLoopbackId.IsUnknown() {
				//-----inline nested----
				data1.L3Data.FabricData.DhcpRelayLoopbackId = new(int64)
				*data1.L3Data.FabricData.DhcpRelayLoopbackId = ele1.DhcpRelayLoopbackId.ValueInt64()

			} else {
				data1.L3Data.FabricData.DhcpRelayLoopbackId = nil
			}

			// trm | Bool| [l3Data fabricData]| false
			if !ele1.Trm.IsNull() && !ele1.Trm.IsUnknown() {
				//-----inline nested----
				data1.L3Data.FabricData.Trm = new(bool)
				*data1.L3Data.FabricData.Trm = ele1.Trm.ValueBool()
			} else {
				data1.L3Data.FabricData.Trm = nil
			}

			// igmp_version | Int64| [l3Data fabricData]| false
			if !ele1.IgmpVersion.IsNull() && !ele1.IgmpVersion.IsUnknown() {
				//-----inline nested----
				data1.L3Data.FabricData.IgmpVersion = new(int64)
				*data1.L3Data.FabricData.IgmpVersion = ele1.IgmpVersion.ValueInt64()

			} else {
				data1.L3Data.FabricData.IgmpVersion = nil
			}

			// netflow | Bool| [l3Data fabricData]| false
			if !ele1.Netflow.IsNull() && !ele1.Netflow.IsUnknown() {
				//-----inline nested----
				data1.L3Data.FabricData.Netflow = new(bool)
				*data1.L3Data.FabricData.Netflow = ele1.Netflow.ValueBool()
			} else {
				data1.L3Data.FabricData.Netflow = nil
			}

			// l2_netflow_monitor | String| [l3Data fabricData]| false
			if !ele1.L2NetflowMonitor.IsNull() && !ele1.L2NetflowMonitor.IsUnknown() {
				//-----inline nested----
				data1.L3Data.FabricData.L2NetflowMonitor = ele1.L2NetflowMonitor.ValueString()
			} else {
				data1.L3Data.FabricData.L2NetflowMonitor = ""
			}

			// l3_netflow_monitor | String| [l3Data fabricData]| false
			if !ele1.L3NetflowMonitor.IsNull() && !ele1.L3NetflowMonitor.IsUnknown() {
				//-----inline nested----
				data1.L3Data.FabricData.L3NetflowMonitor = ele1.L3NetflowMonitor.ValueString()
			} else {
				data1.L3Data.FabricData.L3NetflowMonitor = ""
			}

			// gateway_on_border | Bool| [l3Data fabricData]| false
			if !ele1.GatewayOnBorder.IsNull() && !ele1.GatewayOnBorder.IsUnknown() {
				//-----inline nested----
				data1.L3Data.FabricData.GatewayOnBorder = new(bool)
				*data1.L3Data.FabricData.GatewayOnBorder = ele1.GatewayOnBorder.ValueBool()
			} else {
				data1.L3Data.FabricData.GatewayOnBorder = nil
			}

			// deploy | Bool| []| false
			if !ele1.Deploy.IsNull() && !ele1.Deploy.IsUnknown() {

				data1.Deploy = ele1.Deploy.ValueBool()

			}

			// attachments | MapNested| []| false

			if !ele1.Attachments.IsNull() && !ele1.Attachments.IsUnknown() {
				elements2 := make(map[string]AttachmentsValue, len(ele1.Attachments.Elements()))

				data1.Attachments = make(map[string]NDFCAttachmentsValue)

				diag := ele1.Attachments.ElementsAs(context.Background(), &elements2, false)
				if diag != nil {
					panic(diag)
				}
				for k2, ele2 := range elements2 {
					data2 := new(NDFCAttachmentsValue)

					// network_name | String| []| true

					// switch_id | String| []| true

					// peer_switch_id | String| []| true

					// attached | Bool| []| false

					// attach_state | String| []| false

					// switch_name | String| []| false

					// vlan | Int64| []| false

					// freeform_config | String| []| false
					if !ele2.FreeformConfig.IsNull() && !ele2.FreeformConfig.IsUnknown() {

						data2.FreeformConfig = ele2.FreeformConfig.ValueString()
					} else {
						data2.FreeformConfig = ""
					}

					// svi_enabled | Bool| [instanceValues]| false
					if !ele2.SviEnabled.IsNull() && !ele2.SviEnabled.IsUnknown() {
						//-----inline nested----
						data2.InstanceValues.SviEnabled = new(bool)
						*data2.InstanceValues.SviEnabled = ele2.SviEnabled.ValueBool()
					} else {
						data2.InstanceValues.SviEnabled = nil
					}

					// route_target_import | List:String| [instanceValues]| false
					if !ele2.RouteTargetImport.IsNull() && !ele2.RouteTargetImport.IsUnknown() {
						//-----inline nested----
						listStringData := make([]string, len(ele2.RouteTargetImport.Elements()))
						dg := ele2.RouteTargetImport.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.InstanceValues.RouteTargetImport = make([]string, len(listStringData))
						copy(data2.InstanceValues.RouteTargetImport, listStringData)
					}

					// route_target_export | List:String| [instanceValues]| false
					if !ele2.RouteTargetExport.IsNull() && !ele2.RouteTargetExport.IsUnknown() {
						//-----inline nested----
						listStringData := make([]string, len(ele2.RouteTargetExport.Elements()))
						dg := ele2.RouteTargetExport.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.InstanceValues.RouteTargetExport = make([]string, len(listStringData))
						copy(data2.InstanceValues.RouteTargetExport, listStringData)
					}

					// switch_ports | List:String| []| false
					if !ele2.SwitchPorts.IsNull() && !ele2.SwitchPorts.IsUnknown() {

						listStringData := make([]string, len(ele2.SwitchPorts.Elements()))
						dg := ele2.SwitchPorts.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.SwitchPorts = make([]string, len(listStringData))
						copy(data2.SwitchPorts, listStringData)
					}

					// access_ports | List:String| []| false
					if !ele2.AccessPorts.IsNull() && !ele2.AccessPorts.IsUnknown() {

						listStringData := make([]string, len(ele2.AccessPorts.Elements()))
						dg := ele2.AccessPorts.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.AccessPorts = make([]string, len(listStringData))
						copy(data2.AccessPorts, listStringData)
					}

					// native_vlan_ports | List:String| []| false
					if !ele2.NativeVlanPorts.IsNull() && !ele2.NativeVlanPorts.IsUnknown() {

						listStringData := make([]string, len(ele2.NativeVlanPorts.Elements()))
						dg := ele2.NativeVlanPorts.ElementsAs(context.Background(), &listStringData, false)
						if dg.HasError() {
							panic(dg.Errors())
						}
						data2.NativeVlanPorts = make([]string, len(listStringData))
						copy(data2.NativeVlanPorts, listStringData)
					}

					data1.Attachments[k2] = *data2

				}
			}

			// dhcp_servers | List| [l3Data fabricData]| false//-----inline nested----

			if !ele1.DhcpServers.IsNull() && !ele1.DhcpServers.IsUnknown() {

				data1.L3Data.FabricData.DhcpServers = make([]NDFCDhcpServersValue, len(ele1.DhcpServers.Elements()))

				elements2 := make([]DhcpServersValue, len(ele1.DhcpServers.Elements()))
				diag := ele1.DhcpServers.ElementsAs(context.Background(), &elements2, false)
				if diag.HasError() {
					panic(diag.Errors())
				}
				for i2, ele2 := range elements2 {
					data2 := new(NDFCDhcpServersValue)

					if !ele2.ServerAddress.IsNull() && !ele2.ServerAddress.IsUnknown() {
						data2.ServerAddress = ele2.ServerAddress.ValueString()
					} else {
						data2.ServerAddress = ""
					}
					data1.L3Data.FabricData.DhcpServers[i2] = *data2
					if !ele2.ServerVrf.IsNull() && !ele2.ServerVrf.IsUnknown() {
						data2.ServerVrf = ele2.ServerVrf.ValueString()
					} else {
						data2.ServerVrf = ""
					}
					data1.L3Data.FabricData.DhcpServers[i2] = *data2
				}
			}

			data.Networks[k1] = *data1

		}
	}

	return data
}
