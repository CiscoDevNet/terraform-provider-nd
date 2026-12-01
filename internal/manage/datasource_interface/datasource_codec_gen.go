// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

// Code generated;  DO NOT EDIT.

package datasource_interface

import (
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type NDFCInterfaceModel struct {
	FabricName     string                         `json:"fabricName,omitempty"`
	SwitchId       string                         `json:"switchId,omitempty"`
	InterfaceType  string                         `json:"interfaceType,omitempty"`
	InterfaceNames []string                       `json:"interfaceNames,omitempty"`
	Interfaces     map[string]NDFCInterfacesValue `json:"interfaces,omitempty"`
}

type NDFCInterfacesValue struct {
	InterfaceName string              `json:"interfaceName,omitempty"`
	InterfaceType string              `json:"interfaceType,omitempty"`
	SwitchId      string              `json:"switchId,omitempty"`
	Meta          map[string]string   `json:"meta,omitempty"`
	Mode          NDFCModeValue       `json:"mode,omitempty"`
	OperData      NDFCOperDataValue   `json:"operData,omitempty"`
	ConfigData    NDFCConfigDataValue `json:"configData,omitempty"`
}

type NDFCModeValue struct {
	TunnelMode string                 `json:"mode,omitempty"`
	NetworkOs  NDFCModeNetworkOsValue `json:"networkOs,omitempty"`
}

type NDFCModeNetworkOsValue struct {
	TunnelNetworkOsType string                   `json:"networkOSType,omitempty"`
	POLICY              NDFCNetworkOsPOLICYValue `json:"POLICY,omitempty"`
}

type NDFCNetworkOsPOLICYValue struct {
	TunnelPolicyCryptoProfileName string            `json:"cryptoProfileName,omitempty"`
	TunnelPolicyDciInterface      string            `json:"dciInterface,omitempty"`
	TunnelPolicyDestIp            string            `json:"destIp,omitempty"`
	TunnelPolicyIpsecProfile      string            `json:"ipsecProfile,omitempty"`
	TunnelPolicyMss               *int64            `json:"mss,omitempty"`
	TunnelPolicyPeerSwitchId      string            `json:"peerSwitchId,omitempty"`
	TunnelPolicyRemoteTunnelIp    string            `json:"remoteTunnelIp,omitempty"`
	TunnelPolicySrcInterface      string            `json:"srcIntf,omitempty"`
	TunnelPolicySubnetMask        string            `json:"subnetMask,omitempty"`
	TunnelPolicyTunnelIp          string            `json:"tunnelIp,omitempty"`
	TunnelPolicyTunnelPrefix      *int64            `json:"tunnelPrefix,omitempty"`
	TunnelPolicyAdminState        *bool             `json:"adminState,omitempty"`
	TunnelPolicyDescription       string            `json:"description,omitempty"`
	TunnelPolicyExtraConfig       string            `json:"extraConfig,omitempty"`
	TunnelPolicyIp                string            `json:"ip,omitempty"`
	TunnelPolicyMtu               *int64            `json:"mtu,omitempty"`
	TunnelPolicyType              string            `json:"policyType,omitempty"`
	TunnelPolicyTemplateName      string            `json:"templateName,omitempty"`
	TunnelPolicyTemplateConfig    map[string]string `json:"templateConfig,omitempty"`
	TunnelPolicyVrfInterface      string            `json:"vrfInterface,omitempty"`
}

type NDFCOperDataValue struct {
	OperDataAdminStatus            string                      `json:"adminStatus,omitempty"`
	OperDataIpAddress              string                      `json:"ipAddress,omitempty"`
	OperDataMode                   string                      `json:"mode,omitempty"`
	OperDataMtu                    *int64                      `json:"mtu,omitempty"`
	OperDataOperationalDescription string                      `json:"operationalDescription,omitempty"`
	OperDataOperationalStatus      string                      `json:"operationalStatus,omitempty"`
	OperDataPeerSwitchName         string                      `json:"peerSwitchName,omitempty"`
	OperDataSwitchName             string                      `json:"switchName,omitempty"`
	OperDataPortChannelId          *int64                      `json:"portChannelId,omitempty"`
	OperDataSpeed                  string                      `json:"speed,omitempty"`
	OperDataVlanRange              string                      `json:"vlanRange,omitempty"`
	OperDataVrfName                string                      `json:"vrfName,omitempty"`
	OperDataNeighbors              NDFCOperDataNeighborsValues `json:"neighbors,omitempty"`
}

type NDFCOperDataNeighborsValues []NDFCOperDataNeighborsValue

type NDFCOperDataNeighborsValue struct {
	FabricName    string `json:"fabricName,omitempty"`
	InterfaceName string `json:"interfaceName,omitempty"`
	SwitchName    string `json:"switchName,omitempty"`
	SwitchId      string `json:"switchId,omitempty"`
	Discovered    *bool  `json:"discovered,omitempty"`
}

type NDFCConfigDataValue struct {
	ConfigMode string                       `json:"mode,omitempty"`
	NetworkOS  NDFCConfigDataNetworkOSValue `json:"networkOS,omitempty"`
}

type NDFCConfigDataNetworkOSValue struct {
	ConfigNetworkOsType string                   `json:"networkOSType,omitempty"`
	Policy              NDFCNetworkOSPolicyValue `json:"policy,omitempty"`
}

type NDFCNetworkOSPolicyValue struct {
	PolicyType                          string                             `json:"policyType,omitempty"`
	PolicyTemplateName                  string                             `json:"templateName,omitempty"`
	PolicyTemplateConfig                map[string]string                  `json:"templateConfig,omitempty"`
	PolicyAdminState                    *bool                              `json:"adminState,omitempty"`
	PolicyDescription                   string                             `json:"description,omitempty"`
	PolicyMtu                           string                             `json:"mtu,omitempty"`
	PolicyExtraConfig                   string                             `json:"extraConfig,omitempty"`
	PolicyAccessVlan                    *int64                             `json:"accessVlan,omitempty"`
	PolicyAllowedVlans                  string                             `json:"allowedVlans,omitempty"`
	PolicyBandwidth                     *int64                             `json:"bandwidth,omitempty"`
	PolicyBandwidthCapacityPercent      *int64                             `json:"bandwidthCapacityPercent,omitempty"`
	PolicyBorderRouter                  *bool                              `json:"borderRouter,omitempty"`
	PolicyBpduFilter                    string                             `json:"bpduFilter,omitempty"`
	PolicyBpduGuard                     string                             `json:"bpduGuard,omitempty"`
	PolicyCdp                           *bool                              `json:"cdp,omitempty"`
	PolicyDebounceLinkupTimer           *int64                             `json:"debounceLinkupTimer,omitempty"`
	PolicyDebounceTimer                 *int64                             `json:"debounceTimer,omitempty"`
	PolicyDuplexMode                    string                             `json:"duplexMode,omitempty"`
	PolicyErrorDetectionAcl             *bool                              `json:"errorDetectionAcl,omitempty"`
	PolicyFec                           string                             `json:"fec,omitempty"`
	PolicyGuardMode                     string                             `json:"guardMode,omitempty"`
	PolicyIfName                        string                             `json:"ifName,omitempty"`
	PolicyInheritBandwidth              *int64                             `json:"inheritBandwidth,omitempty"`
	PolicyIp                            string                             `json:"ip,omitempty"`
	PolicyIpRedirects                   *bool                              `json:"ipRedirects,omitempty"`
	PolicyIpv6                          string                             `json:"ipv6,omitempty"`
	PolicyIpv6Prefix                    *int64                             `json:"ipv6Prefix,omitempty"`
	PolicyLinkType                      string                             `json:"linkType,omitempty"`
	PolicyMask                          string                             `json:"mask,omitempty"`
	PolicyMonitor                       *bool                              `json:"monitor,omitempty"`
	PolicyNativeVlan                    *int64                             `json:"nativeVlan,omitempty"`
	PolicyNegotiateAuto                 *bool                              `json:"negotiateAuto,omitempty"`
	PolicyNetflow                       *bool                              `json:"netflow,omitempty"`
	PolicyNetflowMonitor                string                             `json:"netflowMonitor,omitempty"`
	PolicyNetflowSampler                string                             `json:"netflowSampler,omitempty"`
	PolicyOrphanPort                    *bool                              `json:"orphanPort,omitempty"`
	PolicyPathCost                      *int64                             `json:"pathCost,omitempty"`
	PolicyPfc                           *bool                              `json:"pfc,omitempty"`
	PolicyPimDrPriority                 *int64                             `json:"pimDrPriority,omitempty"`
	PolicyPimSparse                     *bool                              `json:"pimSparse,omitempty"`
	PolicyPortChannelId                 string                             `json:"portChannelId,omitempty"`
	PolicyPortChannelMode               string                             `json:"portChannelMode,omitempty"`
	PolicyPortTypeEdgeTrunk             *bool                              `json:"portTypeEdgeTrunk,omitempty"`
	PolicyPrefix                        string                             `json:"prefix,omitempty"`
	PolicyPtp                           *bool                              `json:"ptp,omitempty"`
	PolicyPtpProfile                    string                             `json:"ptpProfile,omitempty"`
	PolicyPtpRole                       *bool                              `json:"ptpRole,omitempty"`
	PolicyPtpVlan                       *int64                             `json:"ptpVlan,omitempty"`
	PolicyPvlanAllowedVlans             string                             `json:"pvlanAllowedVlans,omitempty"`
	PolicyPvlanMode                     string                             `json:"pvlanMode,omitempty"`
	PolicyPvlanNativeVlan               *int64                             `json:"pvlanNativeVlan,omitempty"`
	PolicyQos                           *bool                              `json:"qos,omitempty"`
	PolicyQosPolicy                     string                             `json:"qosPolicy,omitempty"`
	PolicyQueuingPolicy                 string                             `json:"queuingPolicy,omitempty"`
	PolicyRoutingTag                    string                             `json:"routingTag,omitempty"`
	PolicySecurityGroupProxy            *bool                              `json:"securityGroupProxy,omitempty"`
	PolicySpeed                         string                             `json:"speed,omitempty"`
	PolicyStormControl                  *bool                              `json:"stormControl,omitempty"`
	PolicyStormControlAction            string                             `json:"stormControlAction,omitempty"`
	PolicyStormControlBroadcastLevel    *float64                           `json:"stormControlBroadcastLevel,omitempty"`
	PolicyStormControlBroadcastLevelPps *int64                             `json:"stormControlBroadcastLevelPps,omitempty"`
	PolicyStormControlMulticastLevel    *float64                           `json:"stormControlMulticastLevel,omitempty"`
	PolicyStormControlMulticastLevelPps *int64                             `json:"stormControlMulticastLevelPps,omitempty"`
	PolicyStormControlUnicastLevel      *float64                           `json:"stormControlUnicastLevel,omitempty"`
	PolicyStormControlUnicastLevelPps   *int64                             `json:"stormControlUnicastLevelPps,omitempty"`
	PolicyUnicastBandwidthPercent       *int64                             `json:"unicastBandwidthPercent,omitempty"`
	PolicyV6prefix                      *int64                             `json:"v6prefix,omitempty"`
	PolicyVlanMapping                   *bool                              `json:"vlanMapping,omitempty"`
	PolicyVrfInterface                  string                             `json:"vrfInterface,omitempty"`
	PolicyWanLink                       *bool                              `json:"wanLink,omitempty"`
	PolicyAssociationList               NDFCPolicyAssociationListValues    `json:"associationList,omitempty"`
	PolicyMappingList                   NDFCPolicyMappingListValues        `json:"mappingList,omitempty"`
	PolicyIgmpGroupRanges               NDFCPolicyIgmpGroupRangesValues    `json:"igmpGroupRanges,omitempty"`
	PolicyMstPathCostList               NDFCPolicyMstPathCostListValues    `json:"mstPathCostList,omitempty"`
	PolicyMstPortPrioList               NDFCPolicyMstPortPrioListValues    `json:"mstPortPrioList,omitempty"`
	PolicyVlanMappingEntries            NDFCPolicyVlanMappingEntriesValues `json:"vlanMappingEntries,omitempty"`
	PolicyAction                        string                             `json:"action,omitempty"`
	PolicyAdvertiseLoopback             *bool                              `json:"advertiseLoopback,omitempty"`
	PolicyAdvertiseSubnetInUnderlay     *bool                              `json:"advertiseSubnetInUnderlay,omitempty"`
	PolicyAnycastInterfaceName          string                             `json:"anycastInterfaceName,omitempty"`
	PolicyAutoNegotiate                 *bool                              `json:"autoNegotiate,omitempty"`
	PolicyBfd                           *bool                              `json:"bfd,omitempty"`
	PolicyBfdAuth                       *bool                              `json:"bfdAuth,omitempty"`
	PolicyBfdAuthKey                    string                             `json:"bfdAuthKey,omitempty"`
	PolicyBfdAuthKeyId                  *int64                             `json:"bfdAuthKeyId,omitempty"`
	PolicyBfdEchoDisable                *bool                              `json:"bfdEchoDisable,omitempty"`
	PolicyCopyDescription               *bool                              `json:"copyDescription,omitempty"`
	PolicyDciRoutingProtocol            string                             `json:"dciRoutingProtocol,omitempty"`
	PolicyDciRoutingTag                 string                             `json:"dciRoutingTag,omitempty"`
	PolicyDestinationPrefix             string                             `json:"destinationPrefix,omitempty"`
	PolicyDeployDciTracking             *bool                              `json:"deployDciTracking,omitempty"`
	PolicyDeployFabricTracking          *bool                              `json:"deployFabricTracking,omitempty"`
	PolicyDeviceTrackingPolicy          string                             `json:"deviceTrackingPolicy,omitempty"`
	PolicyDhcpServerAddress1            string                             `json:"dhcpServerAddress1,omitempty"`
	PolicyDhcpServerAddress2            string                             `json:"dhcpServerAddress2,omitempty"`
	PolicyDhcpServerAddress3            string                             `json:"dhcpServerAddress3,omitempty"`
	PolicyDisableIpRedirects            *bool                              `json:"disableIpRedirects,omitempty"`
	PolicyEnablePim                     *bool                              `json:"enablePim,omitempty"`
	PolicyFabricSubInterface            *bool                              `json:"fabricSubInterface,omitempty"`
	PolicyFabricType                    string                             `json:"fabricType,omitempty"`
	PolicyFexId                         *int64                             `json:"fexId,omitempty"`
	PolicyFhrpPriority                  *int64                             `json:"fhrpPriority,omitempty"`
	PolicyFlowFilterInward              string                             `json:"flowFilterInward,omitempty"`
	PolicyFlowFilterOutward             string                             `json:"flowFilterOutward,omitempty"`
	PolicyHsrp                          *bool                              `json:"hsrp,omitempty"`
	PolicyHsrpGroup                     *int64                             `json:"hsrpGroup,omitempty"`
	PolicyHsrpGroupV6                   *int64                             `json:"hsrpGroupv6,omitempty"`
	PolicyHsrpPriority                  *int64                             `json:"hsrpPriority,omitempty"`
	PolicyHsrpVersion                   *int64                             `json:"hsrpVersion,omitempty"`
	PolicyHsrpVip                       string                             `json:"hsrpVip,omitempty"`
	PolicyHsrpVipV6                     string                             `json:"hsrpVipv6,omitempty"`
	PolicyInheritTtag                   *bool                              `json:"inheritTtag,omitempty"`
	PolicyIpMask                        string                             `json:"ipMask,omitempty"`
	PolicyIpv4Pim                       *bool                              `json:"ipv4pim,omitempty"`
	PolicyIpv6Mask                      string                             `json:"ipv6Mask,omitempty"`
	PolicyIpv6VirtualLinkLocalIp        string                             `json:"ipv6VirtualLinkLocalIp,omitempty"`
	PolicyIpv6Pim                       *bool                              `json:"ipv6pim,omitempty"`
	PolicyIsPortChannel                 string                             `json:"isPortChannel,omitempty"`
	PolicyIsServiceReflect              *bool                              `json:"isServiceReflect,omitempty"`
	PolicyIsType                        string                             `json:"isType,omitempty"`
	PolicyIsisAuthKeychainName          string                             `json:"isisAuthKeychainName,omitempty"`
	PolicyIsisP2p                       *bool                              `json:"isisP2p,omitempty"`
	PolicyLacpPortPriority              *int64                             `json:"lacpPortPriority,omitempty"`
	PolicyLacpRate                      string                             `json:"lacpRate,omitempty"`
	PolicyLacpSuspend                   *bool                              `json:"lacpSuspend,omitempty"`
	PolicyLacpVpcConvergence            *bool                              `json:"lacpVpcConvergence,omitempty"`
	PolicyLinkStateRouting              string                             `json:"linkStateRouting,omitempty"`
	PolicyLinkStateRoutingTag           string                             `json:"linkStateRoutingTag,omitempty"`
	PolicyMac                           string                             `json:"mac,omitempty"`
	PolicyMemberDescription             string                             `json:"memberDescription,omitempty"`
	PolicyMirrorConfig                  *bool                              `json:"mirrorConfig,omitempty"`
	PolicyMplsFabric                    string                             `json:"mplsFabric,omitempty"`
	PolicyNbrInterfaceName              string                             `json:"nbrInterfaceName,omitempty"`
	PolicyNbrSwitchId                   string                             `json:"nbrSwitchId,omitempty"`
	PolicyNetworkName                   string                             `json:"networkName,omitempty"`
	PolicyOspfAreaId                    string                             `json:"ospfAreaId,omitempty"`
	PolicyOspfAuthKey                   string                             `json:"ospfAuthKey,omitempty"`
	PolicyOspfAuthKeyId                 *int64                             `json:"ospfAuthKeyId,omitempty"`
	PolicyOutgoingInterfaceList         string                             `json:"outgoingInterfaceList,omitempty"`
	PolicyPeer1PortChannelConfiguration string                             `json:"peer1PortChannelConfiguration,omitempty"`
	PolicyPeer1PortChannelDescription   string                             `json:"peer1PortChannelDescription,omitempty"`
	PolicyPeer1PortChannelId            *int64                             `json:"peer1PortChannelId,omitempty"`
	PolicyPeer2PortChannelConfiguration string                             `json:"peer2PortChannelConfiguration,omitempty"`
	PolicyPeer2PortChannelDescription   string                             `json:"peer2PortChannelDescription,omitempty"`
	PolicyPeer2PortChannelId            *int64                             `json:"peer2PortChannelId,omitempty"`
	PolicyPfmSdBoundary                 *bool                              `json:"pfmSdBoundary,omitempty"`
	PolicyPortChannelConfiguration      string                             `json:"portChannelConfiguration,omitempty"`
	PolicyPortChannelDescription        string                             `json:"portChannelDescription,omitempty"`
	PolicyPortTypeEdge                  *bool                              `json:"portTypeEdge,omitempty"`
	PolicyPreempt                       *bool                              `json:"preempt,omitempty"`
	PolicyPrefixV6                      *int64                             `json:"prefixV6,omitempty"`
	PolicyPrefixV6Lowercase             *int64                             `json:"prefixv6,omitempty"`
	PolicyPrimaryInterface              string                             `json:"primaryInterface,omitempty"`
	PolicyPrimaryIp                     string                             `json:"primaryIp,omitempty"`
	PolicyReplication                   *int64                             `json:"replication,omitempty"`
	PolicyReplicationMode               string                             `json:"replicationMode,omitempty"`
	PolicyRouteMapTag                   *int64                             `json:"routeMapTag,omitempty"`
	PolicyRouterId                      string                             `json:"routerId,omitempty"`
	PolicySecondaryIp                   string                             `json:"secondaryIp,omitempty"`
	PolicySourceInterfaceName           string                             `json:"sourceInterfaceName,omitempty"`
	PolicySubnetMask                    string                             `json:"subnetMask,omitempty"`
	PolicySwitchPortMode                string                             `json:"switchPortMode,omitempty"`
	PolicySwitchRole                    string                             `json:"switchRole,omitempty"`
	PolicyTag                           *int64                             `json:"tag,omitempty"`
	PolicyTrmEnabled                    *bool                              `json:"trmEnabled,omitempty"`
	PolicyTrmV6Enabled                  *bool                              `json:"trmV6Enabled,omitempty"`
	PolicyVlanId                        *int64                             `json:"vlanId,omitempty"`
	PolicyVlanName                      string                             `json:"vlanName,omitempty"`
	PolicyVrrp                          *bool                              `json:"vrrp,omitempty"`
	PolicyVrrpGroup                     *int64                             `json:"vrrpGroup,omitempty"`
	PolicyVrrpIp                        string                             `json:"vrrpIp,omitempty"`
	PolicyVrrpIpV6                      string                             `json:"vrrpIpv6,omitempty"`
	PolicyVrfDhcp1                      string                             `json:"vrfDhcp1,omitempty"`
	PolicyVrfDhcp2                      string                             `json:"vrfDhcp2,omitempty"`
	PolicyVrfDhcp3                      string                             `json:"vrfDhcp3,omitempty"`
	PolicyDhcpServers                   NDFCPolicyDhcpServersValues        `json:"dhcpServers,omitempty"`
	PolicyFlowMonitors                  NDFCPolicyFlowMonitorsValues       `json:"flowMonitors,omitempty"`
	PolicyPeer1MemberPorts              []string                           `json:"peer1MemberPorts,omitempty"`
	PolicyPeer2MemberPorts              []string                           `json:"peer2MemberPorts,omitempty"`
	PolicyPorts                         []string                           `json:"ports,omitempty"`
	PolicyPeerSwitchId                  string                             `json:"peerSwitchId,omitempty"`
	PolicySecondaryIpList               NDFCPolicySecondaryIpListValues    `json:"secondaryIpList,omitempty"`
}

type NDFCPolicyAssociationListValues []NDFCPolicyAssociationListValue

type NDFCPolicyAssociationListValue struct {
	PVlan *int64 `json:"pVlan,omitempty"`
	SVlan *int64 `json:"sVlan,omitempty"`
}

type NDFCPolicyMappingListValues []NDFCPolicyMappingListValue

type NDFCPolicyMappingListValue struct {
	PVlan *int64 `json:"pVlan,omitempty"`
	SVlan *int64 `json:"sVlan,omitempty"`
}

type NDFCPolicyIgmpGroupRangesValues []NDFCPolicyIgmpGroupRangesValue

type NDFCPolicyIgmpGroupRangesValue struct {
	GroupAddress string `json:"groupAddress,omitempty"`
	Prefix       *int64 `json:"prefix,omitempty"`
}

type NDFCPolicyMstPathCostListValues []NDFCPolicyMstPathCostListValue

type NDFCPolicyMstPathCostListValue struct {
	MstInstanceList []string `json:"mstInstanceList,omitempty"`
	PathCost        *int64   `json:"pathCost,omitempty"`
}

type NDFCPolicyMstPortPrioListValues []NDFCPolicyMstPortPrioListValue

type NDFCPolicyMstPortPrioListValue struct {
	MstInstanceList []string `json:"mstInstanceList,omitempty"`
	PortPriority    *int64   `json:"portPriority,omitempty"`
}

type NDFCPolicyVlanMappingEntriesValues []NDFCPolicyVlanMappingEntriesValue

type NDFCPolicyVlanMappingEntriesValue struct {
	CustomerVlanId      []string `json:"customerVlanId,omitempty"`
	Dot1qTunnel         *bool    `json:"dot1qTunnel,omitempty"`
	CustomerInnerVlanId *int64   `json:"customerInnerVlanId,omitempty"`
	ProviderVlanId      *int64   `json:"providerVlanId,omitempty"`
}

type NDFCPolicyDhcpServersValues []NDFCPolicyDhcpServersValue

type NDFCPolicyDhcpServersValue struct {
	ServerIpAddress string `json:"serverIpAddress,omitempty"`
	ServerVrf       string `json:"serverVrf,omitempty"`
}

type NDFCPolicyFlowMonitorsValues []NDFCPolicyFlowMonitorsValue

type NDFCPolicyFlowMonitorsValue struct {
	Direction   string `json:"direction,omitempty"`
	IpVersion   string `json:"ipVersion,omitempty"`
	MonitorName string `json:"monitorName,omitempty"`
}

type NDFCPolicySecondaryIpListValues []NDFCPolicySecondaryIpListValue

type NDFCPolicySecondaryIpListValue struct {
	Ip     string `json:"ip,omitempty"`
	Prefix *int64 `json:"prefix,omitempty"`
}

func (v *InterfaceModel) SetModelData(jsonData *NDFCInterfaceModel) diag.Diagnostics {
	var err diag.Diagnostics
	err = nil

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

	if jsonData.InterfaceType != "" {
		v.InterfaceType = types.StringValue(jsonData.InterfaceType)
	} else {
		v.InterfaceType = types.StringNull()
	}

	if len(jsonData.InterfaceNames) == 0 {
		log.Printf("v.InterfaceNames is empty")
		v.InterfaceNames = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.InterfaceNames))
		for i, item := range jsonData.InterfaceNames {
			listData[i] = types.StringValue(item)
		}
		v.InterfaceNames, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}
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

func (v *InterfacesValue) SetValue(jsonData *NDFCInterfacesValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.InterfaceName != "" {
		v.InterfaceName = types.StringValue(jsonData.InterfaceName)
	} else {
		v.InterfaceName = types.StringNull()
	}

	if jsonData.InterfaceType != "" {
		v.InterfaceType = types.StringValue(jsonData.InterfaceType)
	} else {
		v.InterfaceType = types.StringNull()
	}

	if jsonData.SwitchId != "" {
		v.SwitchId = types.StringValue(jsonData.SwitchId)
	} else {
		v.SwitchId = types.StringNull()
	}

	if jsonData.ConfigData.ConfigMode != "" {
		v.ConfigMode = types.StringValue(jsonData.ConfigData.ConfigMode)
	} else {
		v.ConfigMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.ConfigNetworkOsType != "" {
		v.ConfigNetworkOsType = types.StringValue(jsonData.ConfigData.NetworkOS.ConfigNetworkOsType)
	} else {
		v.ConfigNetworkOsType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyType != "" {
		v.PolicyType = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyType)
	} else {
		v.PolicyType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyTemplateName != "" {
		v.PolicyTemplateName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyTemplateName)
	} else {
		v.PolicyTemplateName = types.StringNull()
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyTemplateConfig) == 0 {
		log.Printf("v.PolicyTemplateConfig is empty")
		v.PolicyTemplateConfig = types.MapNull(types.StringType)
	} else {
		mapData := make(map[string]attr.Value, len(jsonData.ConfigData.NetworkOS.Policy.PolicyTemplateConfig))
		for key, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyTemplateConfig {
			mapData[key] = types.StringValue(item)
		}
		v.PolicyTemplateConfig, err = types.MapValue(types.StringType, mapData)
		if err != nil {
			log.Printf("Error in converting map[string]string to Map")
			return err
		}
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyAdminState != nil {
		v.PolicyAdminState = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyAdminState)
	} else {
		v.PolicyAdminState = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDescription != "" {
		v.PolicyDescription = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyDescription)
	} else {
		v.PolicyDescription = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyMtu != "" {
		v.PolicyMtu = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyMtu)
	} else {
		v.PolicyMtu = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyExtraConfig != "" {
		v.PolicyExtraConfig = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyExtraConfig)
	} else {
		v.PolicyExtraConfig = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyAccessVlan != nil {
		v.PolicyAccessVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyAccessVlan)
	} else {
		v.PolicyAccessVlan = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyAllowedVlans != "" {
		v.PolicyAllowedVlans = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyAllowedVlans)
	} else {
		v.PolicyAllowedVlans = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBandwidth != nil {
		v.PolicyBandwidth = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyBandwidth)
	} else {
		v.PolicyBandwidth = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBandwidthCapacityPercent != nil {
		v.PolicyBandwidthCapacityPercent = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyBandwidthCapacityPercent)
	} else {
		v.PolicyBandwidthCapacityPercent = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBorderRouter != nil {
		v.PolicyBorderRouter = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyBorderRouter)
	} else {
		v.PolicyBorderRouter = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBpduFilter != "" {
		v.PolicyBpduFilter = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyBpduFilter)
	} else {
		v.PolicyBpduFilter = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBpduGuard != "" {
		v.PolicyBpduGuard = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyBpduGuard)
	} else {
		v.PolicyBpduGuard = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyCdp != nil {
		v.PolicyCdp = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyCdp)
	} else {
		v.PolicyCdp = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDebounceLinkupTimer != nil {
		v.PolicyDebounceLinkupTimer = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyDebounceLinkupTimer)
	} else {
		v.PolicyDebounceLinkupTimer = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDebounceTimer != nil {
		v.PolicyDebounceTimer = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyDebounceTimer)
	} else {
		v.PolicyDebounceTimer = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDuplexMode != "" {
		v.PolicyDuplexMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyDuplexMode)
	} else {
		v.PolicyDuplexMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyErrorDetectionAcl != nil {
		v.PolicyErrorDetectionAcl = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyErrorDetectionAcl)
	} else {
		v.PolicyErrorDetectionAcl = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyFec != "" {
		v.PolicyFec = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyFec)
	} else {
		v.PolicyFec = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyGuardMode != "" {
		v.PolicyGuardMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyGuardMode)
	} else {
		v.PolicyGuardMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIfName != "" {
		v.PolicyIfName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyIfName)
	} else {
		v.PolicyIfName = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyInheritBandwidth != nil {
		v.PolicyInheritBandwidth = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyInheritBandwidth)
	} else {
		v.PolicyInheritBandwidth = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIp != "" {
		v.PolicyIp = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyIp)
	} else {
		v.PolicyIp = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIpRedirects != nil {
		v.PolicyIpRedirects = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyIpRedirects)
	} else {
		v.PolicyIpRedirects = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6 != "" {
		v.PolicyIpv6 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6)
	} else {
		v.PolicyIpv6 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6Prefix != nil {
		v.PolicyIpv6Prefix = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6Prefix)
	} else {
		v.PolicyIpv6Prefix = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyLinkType != "" {
		v.PolicyLinkType = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyLinkType)
	} else {
		v.PolicyLinkType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyMask != "" {
		v.PolicyMask = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyMask)
	} else {
		v.PolicyMask = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyMonitor != nil {
		v.PolicyMonitor = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyMonitor)
	} else {
		v.PolicyMonitor = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyNativeVlan != nil {
		v.PolicyNativeVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyNativeVlan)
	} else {
		v.PolicyNativeVlan = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyNegotiateAuto != nil {
		v.PolicyNegotiateAuto = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyNegotiateAuto)
	} else {
		v.PolicyNegotiateAuto = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyNetflow != nil {
		v.PolicyNetflow = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyNetflow)
	} else {
		v.PolicyNetflow = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyNetflowMonitor != "" {
		v.PolicyNetflowMonitor = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyNetflowMonitor)
	} else {
		v.PolicyNetflowMonitor = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyNetflowSampler != "" {
		v.PolicyNetflowSampler = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyNetflowSampler)
	} else {
		v.PolicyNetflowSampler = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyOrphanPort != nil {
		v.PolicyOrphanPort = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyOrphanPort)
	} else {
		v.PolicyOrphanPort = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPathCost != nil {
		v.PolicyPathCost = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyPathCost)
	} else {
		v.PolicyPathCost = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPfc != nil {
		v.PolicyPfc = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyPfc)
	} else {
		v.PolicyPfc = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPimDrPriority != nil {
		v.PolicyPimDrPriority = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyPimDrPriority)
	} else {
		v.PolicyPimDrPriority = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPimSparse != nil {
		v.PolicyPimSparse = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyPimSparse)
	} else {
		v.PolicyPimSparse = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPortChannelId != "" {
		v.PolicyPortChannelId = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPortChannelId)
	} else {
		v.PolicyPortChannelId = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPortChannelMode != "" {
		v.PolicyPortChannelMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPortChannelMode)
	} else {
		v.PolicyPortChannelMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPortTypeEdgeTrunk != nil {
		v.PolicyPortTypeEdgeTrunk = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyPortTypeEdgeTrunk)
	} else {
		v.PolicyPortTypeEdgeTrunk = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPrefix != "" {
		v.PolicyPrefix = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPrefix)
	} else {
		v.PolicyPrefix = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPtp != nil {
		v.PolicyPtp = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyPtp)
	} else {
		v.PolicyPtp = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPtpProfile != "" {
		v.PolicyPtpProfile = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPtpProfile)
	} else {
		v.PolicyPtpProfile = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPtpRole != nil {
		v.PolicyPtpRole = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyPtpRole)
	} else {
		v.PolicyPtpRole = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPtpVlan != nil {
		v.PolicyPtpVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyPtpVlan)
	} else {
		v.PolicyPtpVlan = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPvlanAllowedVlans != "" {
		v.PolicyPvlanAllowedVlans = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPvlanAllowedVlans)
	} else {
		v.PolicyPvlanAllowedVlans = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPvlanMode != "" {
		v.PolicyPvlanMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPvlanMode)
	} else {
		v.PolicyPvlanMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPvlanNativeVlan != nil {
		v.PolicyPvlanNativeVlan = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyPvlanNativeVlan)
	} else {
		v.PolicyPvlanNativeVlan = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyQos != nil {
		v.PolicyQos = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyQos)
	} else {
		v.PolicyQos = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyQosPolicy != "" {
		v.PolicyQosPolicy = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyQosPolicy)
	} else {
		v.PolicyQosPolicy = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyQueuingPolicy != "" {
		v.PolicyQueuingPolicy = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyQueuingPolicy)
	} else {
		v.PolicyQueuingPolicy = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyRoutingTag != "" {
		v.PolicyRoutingTag = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyRoutingTag)
	} else {
		v.PolicyRoutingTag = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicySecurityGroupProxy != nil {
		v.PolicySecurityGroupProxy = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicySecurityGroupProxy)
	} else {
		v.PolicySecurityGroupProxy = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicySpeed != "" {
		v.PolicySpeed = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicySpeed)
	} else {
		v.PolicySpeed = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyStormControl != nil {
		v.PolicyStormControl = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyStormControl)
	} else {
		v.PolicyStormControl = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlAction != "" {
		v.PolicyStormControlAction = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlAction)
	} else {
		v.PolicyStormControlAction = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlBroadcastLevel != nil {
		v.PolicyStormControlBroadcastLevel = types.Float64Value(float64(*jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlBroadcastLevel))
	} else {
		v.PolicyStormControlBroadcastLevel = types.Float64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlBroadcastLevelPps != nil {
		v.PolicyStormControlBroadcastLevelPps = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlBroadcastLevelPps)
	} else {
		v.PolicyStormControlBroadcastLevelPps = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlMulticastLevel != nil {
		v.PolicyStormControlMulticastLevel = types.Float64Value(float64(*jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlMulticastLevel))
	} else {
		v.PolicyStormControlMulticastLevel = types.Float64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlMulticastLevelPps != nil {
		v.PolicyStormControlMulticastLevelPps = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlMulticastLevelPps)
	} else {
		v.PolicyStormControlMulticastLevelPps = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlUnicastLevel != nil {
		v.PolicyStormControlUnicastLevel = types.Float64Value(float64(*jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlUnicastLevel))
	} else {
		v.PolicyStormControlUnicastLevel = types.Float64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlUnicastLevelPps != nil {
		v.PolicyStormControlUnicastLevelPps = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyStormControlUnicastLevelPps)
	} else {
		v.PolicyStormControlUnicastLevelPps = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyUnicastBandwidthPercent != nil {
		v.PolicyUnicastBandwidthPercent = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyUnicastBandwidthPercent)
	} else {
		v.PolicyUnicastBandwidthPercent = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyV6prefix != nil {
		v.PolicyV6prefix = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyV6prefix)
	} else {
		v.PolicyV6prefix = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVlanMapping != nil {
		v.PolicyVlanMapping = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyVlanMapping)
	} else {
		v.PolicyVlanMapping = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVrfInterface != "" {
		v.PolicyVrfInterface = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyVrfInterface)
	} else {
		v.PolicyVrfInterface = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyWanLink != nil {
		v.PolicyWanLink = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyWanLink)
	} else {
		v.PolicyWanLink = types.BoolNull()
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyAssociationList) == 0 {
		log.Printf("v.PolicyAssociationList is empty")
		v.PolicyAssociationList = types.ListNull(PolicyAssociationListValue{}.Type(context.Background()))
	} else {
		listData := make([]PolicyAssociationListValue, len(jsonData.ConfigData.NetworkOS.Policy.PolicyAssociationList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyAssociationList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.PolicyAssociationList, err = types.ListValueFrom(context.Background(), PolicyAssociationListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyMappingList) == 0 {
		log.Printf("v.PolicyMappingList is empty")
		v.PolicyMappingList = types.ListNull(PolicyMappingListValue{}.Type(context.Background()))
	} else {
		listData := make([]PolicyMappingListValue, len(jsonData.ConfigData.NetworkOS.Policy.PolicyMappingList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyMappingList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.PolicyMappingList, err = types.ListValueFrom(context.Background(), PolicyMappingListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyIgmpGroupRanges) == 0 {
		log.Printf("v.PolicyIgmpGroupRanges is empty")
		v.PolicyIgmpGroupRanges = types.ListNull(PolicyIgmpGroupRangesValue{}.Type(context.Background()))
	} else {
		listData := make([]PolicyIgmpGroupRangesValue, len(jsonData.ConfigData.NetworkOS.Policy.PolicyIgmpGroupRanges))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyIgmpGroupRanges {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.PolicyIgmpGroupRanges, err = types.ListValueFrom(context.Background(), PolicyIgmpGroupRangesValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyMstPathCostList) == 0 {
		log.Printf("v.PolicyMstPathCostList is empty")
		v.PolicyMstPathCostList = types.ListNull(PolicyMstPathCostListValue{}.Type(context.Background()))
	} else {
		listData := make([]PolicyMstPathCostListValue, len(jsonData.ConfigData.NetworkOS.Policy.PolicyMstPathCostList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyMstPathCostList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.PolicyMstPathCostList, err = types.ListValueFrom(context.Background(), PolicyMstPathCostListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyMstPortPrioList) == 0 {
		log.Printf("v.PolicyMstPortPrioList is empty")
		v.PolicyMstPortPrioList = types.ListNull(PolicyMstPortPrioListValue{}.Type(context.Background()))
	} else {
		listData := make([]PolicyMstPortPrioListValue, len(jsonData.ConfigData.NetworkOS.Policy.PolicyMstPortPrioList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyMstPortPrioList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.PolicyMstPortPrioList, err = types.ListValueFrom(context.Background(), PolicyMstPortPrioListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyVlanMappingEntries) == 0 {
		log.Printf("v.PolicyVlanMappingEntries is empty")
		v.PolicyVlanMappingEntries = types.ListNull(PolicyVlanMappingEntriesValue{}.Type(context.Background()))
	} else {
		listData := make([]PolicyVlanMappingEntriesValue, len(jsonData.ConfigData.NetworkOS.Policy.PolicyVlanMappingEntries))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyVlanMappingEntries {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.PolicyVlanMappingEntries, err = types.ListValueFrom(context.Background(), PolicyVlanMappingEntriesValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if jsonData.ConfigData.NetworkOS.Policy.PolicyAction != "" {
		v.PolicyAction = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyAction)
	} else {
		v.PolicyAction = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyAdvertiseLoopback != nil {
		v.PolicyAdvertiseLoopback = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyAdvertiseLoopback)
	} else {
		v.PolicyAdvertiseLoopback = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyAdvertiseSubnetInUnderlay != nil {
		v.PolicyAdvertiseSubnetInUnderlay = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyAdvertiseSubnetInUnderlay)
	} else {
		v.PolicyAdvertiseSubnetInUnderlay = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyAnycastInterfaceName != "" {
		v.PolicyAnycastInterfaceName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyAnycastInterfaceName)
	} else {
		v.PolicyAnycastInterfaceName = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyAutoNegotiate != nil {
		v.PolicyAutoNegotiate = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyAutoNegotiate)
	} else {
		v.PolicyAutoNegotiate = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBfd != nil {
		v.PolicyBfd = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyBfd)
	} else {
		v.PolicyBfd = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBfdAuth != nil {
		v.PolicyBfdAuth = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyBfdAuth)
	} else {
		v.PolicyBfdAuth = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBfdAuthKey != "" {
		v.PolicyBfdAuthKey = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyBfdAuthKey)
	} else {
		v.PolicyBfdAuthKey = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBfdAuthKeyId != nil {
		v.PolicyBfdAuthKeyId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyBfdAuthKeyId)
	} else {
		v.PolicyBfdAuthKeyId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyBfdEchoDisable != nil {
		v.PolicyBfdEchoDisable = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyBfdEchoDisable)
	} else {
		v.PolicyBfdEchoDisable = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyCopyDescription != nil {
		v.PolicyCopyDescription = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyCopyDescription)
	} else {
		v.PolicyCopyDescription = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDciRoutingProtocol != "" {
		v.PolicyDciRoutingProtocol = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyDciRoutingProtocol)
	} else {
		v.PolicyDciRoutingProtocol = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDciRoutingTag != "" {
		v.PolicyDciRoutingTag = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyDciRoutingTag)
	} else {
		v.PolicyDciRoutingTag = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDestinationPrefix != "" {
		v.PolicyDestinationPrefix = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyDestinationPrefix)
	} else {
		v.PolicyDestinationPrefix = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDeployDciTracking != nil {
		v.PolicyDeployDciTracking = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyDeployDciTracking)
	} else {
		v.PolicyDeployDciTracking = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDeployFabricTracking != nil {
		v.PolicyDeployFabricTracking = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyDeployFabricTracking)
	} else {
		v.PolicyDeployFabricTracking = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDeviceTrackingPolicy != "" {
		v.PolicyDeviceTrackingPolicy = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyDeviceTrackingPolicy)
	} else {
		v.PolicyDeviceTrackingPolicy = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDhcpServerAddress1 != "" {
		v.PolicyDhcpServerAddress1 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyDhcpServerAddress1)
	} else {
		v.PolicyDhcpServerAddress1 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDhcpServerAddress2 != "" {
		v.PolicyDhcpServerAddress2 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyDhcpServerAddress2)
	} else {
		v.PolicyDhcpServerAddress2 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDhcpServerAddress3 != "" {
		v.PolicyDhcpServerAddress3 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyDhcpServerAddress3)
	} else {
		v.PolicyDhcpServerAddress3 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyDisableIpRedirects != nil {
		v.PolicyDisableIpRedirects = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyDisableIpRedirects)
	} else {
		v.PolicyDisableIpRedirects = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyEnablePim != nil {
		v.PolicyEnablePim = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyEnablePim)
	} else {
		v.PolicyEnablePim = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyFabricSubInterface != nil {
		v.PolicyFabricSubInterface = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyFabricSubInterface)
	} else {
		v.PolicyFabricSubInterface = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyFabricType != "" {
		v.PolicyFabricType = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyFabricType)
	} else {
		v.PolicyFabricType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyFexId != nil {
		v.PolicyFexId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyFexId)
	} else {
		v.PolicyFexId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyFhrpPriority != nil {
		v.PolicyFhrpPriority = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyFhrpPriority)
	} else {
		v.PolicyFhrpPriority = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyFlowFilterInward != "" {
		v.PolicyFlowFilterInward = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyFlowFilterInward)
	} else {
		v.PolicyFlowFilterInward = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyFlowFilterOutward != "" {
		v.PolicyFlowFilterOutward = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyFlowFilterOutward)
	} else {
		v.PolicyFlowFilterOutward = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyHsrp != nil {
		v.PolicyHsrp = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyHsrp)
	} else {
		v.PolicyHsrp = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpGroup != nil {
		v.PolicyHsrpGroup = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpGroup)
	} else {
		v.PolicyHsrpGroup = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpGroupV6 != nil {
		v.PolicyHsrpGroupV6 = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpGroupV6)
	} else {
		v.PolicyHsrpGroupV6 = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpPriority != nil {
		v.PolicyHsrpPriority = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpPriority)
	} else {
		v.PolicyHsrpPriority = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpVersion != nil {
		v.PolicyHsrpVersion = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpVersion)
	} else {
		v.PolicyHsrpVersion = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpVip != "" {
		v.PolicyHsrpVip = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpVip)
	} else {
		v.PolicyHsrpVip = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpVipV6 != "" {
		v.PolicyHsrpVipV6 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyHsrpVipV6)
	} else {
		v.PolicyHsrpVipV6 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyInheritTtag != nil {
		v.PolicyInheritTtag = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyInheritTtag)
	} else {
		v.PolicyInheritTtag = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIpMask != "" {
		v.PolicyIpMask = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyIpMask)
	} else {
		v.PolicyIpMask = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIpv4Pim != nil {
		v.PolicyIpv4Pim = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyIpv4Pim)
	} else {
		v.PolicyIpv4Pim = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6Mask != "" {
		v.PolicyIpv6Mask = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6Mask)
	} else {
		v.PolicyIpv6Mask = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6VirtualLinkLocalIp != "" {
		v.PolicyIpv6VirtualLinkLocalIp = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6VirtualLinkLocalIp)
	} else {
		v.PolicyIpv6VirtualLinkLocalIp = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6Pim != nil {
		v.PolicyIpv6Pim = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyIpv6Pim)
	} else {
		v.PolicyIpv6Pim = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIsPortChannel != "" {
		v.PolicyIsPortChannel = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyIsPortChannel)
	} else {
		v.PolicyIsPortChannel = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIsServiceReflect != nil {
		v.PolicyIsServiceReflect = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyIsServiceReflect)
	} else {
		v.PolicyIsServiceReflect = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIsType != "" {
		v.PolicyIsType = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyIsType)
	} else {
		v.PolicyIsType = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIsisAuthKeychainName != "" {
		v.PolicyIsisAuthKeychainName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyIsisAuthKeychainName)
	} else {
		v.PolicyIsisAuthKeychainName = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyIsisP2p != nil {
		v.PolicyIsisP2p = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyIsisP2p)
	} else {
		v.PolicyIsisP2p = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyLacpPortPriority != nil {
		v.PolicyLacpPortPriority = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyLacpPortPriority)
	} else {
		v.PolicyLacpPortPriority = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyLacpRate != "" {
		v.PolicyLacpRate = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyLacpRate)
	} else {
		v.PolicyLacpRate = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyLacpSuspend != nil {
		v.PolicyLacpSuspend = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyLacpSuspend)
	} else {
		v.PolicyLacpSuspend = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyLacpVpcConvergence != nil {
		v.PolicyLacpVpcConvergence = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyLacpVpcConvergence)
	} else {
		v.PolicyLacpVpcConvergence = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyLinkStateRouting != "" {
		v.PolicyLinkStateRouting = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyLinkStateRouting)
	} else {
		v.PolicyLinkStateRouting = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyLinkStateRoutingTag != "" {
		v.PolicyLinkStateRoutingTag = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyLinkStateRoutingTag)
	} else {
		v.PolicyLinkStateRoutingTag = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyMac != "" {
		v.PolicyMac = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyMac)
	} else {
		v.PolicyMac = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyMemberDescription != "" {
		v.PolicyMemberDescription = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyMemberDescription)
	} else {
		v.PolicyMemberDescription = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyMirrorConfig != nil {
		v.PolicyMirrorConfig = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyMirrorConfig)
	} else {
		v.PolicyMirrorConfig = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyMplsFabric != "" {
		v.PolicyMplsFabric = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyMplsFabric)
	} else {
		v.PolicyMplsFabric = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyNbrInterfaceName != "" {
		v.PolicyNbrInterfaceName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyNbrInterfaceName)
	} else {
		v.PolicyNbrInterfaceName = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyNbrSwitchId != "" {
		v.PolicyNbrSwitchId = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyNbrSwitchId)
	} else {
		v.PolicyNbrSwitchId = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyNetworkName != "" {
		v.PolicyNetworkName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyNetworkName)
	} else {
		v.PolicyNetworkName = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyOspfAreaId != "" {
		v.PolicyOspfAreaId = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyOspfAreaId)
	} else {
		v.PolicyOspfAreaId = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyOspfAuthKey != "" {
		v.PolicyOspfAuthKey = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyOspfAuthKey)
	} else {
		v.PolicyOspfAuthKey = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyOspfAuthKeyId != nil {
		v.PolicyOspfAuthKeyId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyOspfAuthKeyId)
	} else {
		v.PolicyOspfAuthKeyId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyOutgoingInterfaceList != "" {
		v.PolicyOutgoingInterfaceList = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyOutgoingInterfaceList)
	} else {
		v.PolicyOutgoingInterfaceList = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPeer1PortChannelConfiguration != "" {
		v.PolicyPeer1PortChannelConfiguration = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPeer1PortChannelConfiguration)
	} else {
		v.PolicyPeer1PortChannelConfiguration = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPeer1PortChannelDescription != "" {
		v.PolicyPeer1PortChannelDescription = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPeer1PortChannelDescription)
	} else {
		v.PolicyPeer1PortChannelDescription = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPeer1PortChannelId != nil {
		v.PolicyPeer1PortChannelId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyPeer1PortChannelId)
	} else {
		v.PolicyPeer1PortChannelId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPeer2PortChannelConfiguration != "" {
		v.PolicyPeer2PortChannelConfiguration = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPeer2PortChannelConfiguration)
	} else {
		v.PolicyPeer2PortChannelConfiguration = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPeer2PortChannelDescription != "" {
		v.PolicyPeer2PortChannelDescription = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPeer2PortChannelDescription)
	} else {
		v.PolicyPeer2PortChannelDescription = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPeer2PortChannelId != nil {
		v.PolicyPeer2PortChannelId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyPeer2PortChannelId)
	} else {
		v.PolicyPeer2PortChannelId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPfmSdBoundary != nil {
		v.PolicyPfmSdBoundary = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyPfmSdBoundary)
	} else {
		v.PolicyPfmSdBoundary = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPortChannelConfiguration != "" {
		v.PolicyPortChannelConfiguration = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPortChannelConfiguration)
	} else {
		v.PolicyPortChannelConfiguration = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPortChannelDescription != "" {
		v.PolicyPortChannelDescription = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPortChannelDescription)
	} else {
		v.PolicyPortChannelDescription = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPortTypeEdge != nil {
		v.PolicyPortTypeEdge = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyPortTypeEdge)
	} else {
		v.PolicyPortTypeEdge = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPreempt != nil {
		v.PolicyPreempt = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyPreempt)
	} else {
		v.PolicyPreempt = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPrefixV6 != nil {
		v.PolicyPrefixV6 = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyPrefixV6)
	} else {
		v.PolicyPrefixV6 = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPrefixV6Lowercase != nil {
		v.PolicyPrefixV6Lowercase = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyPrefixV6Lowercase)
	} else {
		v.PolicyPrefixV6Lowercase = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPrimaryInterface != "" {
		v.PolicyPrimaryInterface = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPrimaryInterface)
	} else {
		v.PolicyPrimaryInterface = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPrimaryIp != "" {
		v.PolicyPrimaryIp = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPrimaryIp)
	} else {
		v.PolicyPrimaryIp = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyReplication != nil {
		v.PolicyReplication = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyReplication)
	} else {
		v.PolicyReplication = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyReplicationMode != "" {
		v.PolicyReplicationMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyReplicationMode)
	} else {
		v.PolicyReplicationMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyRouteMapTag != nil {
		v.PolicyRouteMapTag = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyRouteMapTag)
	} else {
		v.PolicyRouteMapTag = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyRouterId != "" {
		v.PolicyRouterId = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyRouterId)
	} else {
		v.PolicyRouterId = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicySecondaryIp != "" {
		v.PolicySecondaryIp = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicySecondaryIp)
	} else {
		v.PolicySecondaryIp = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicySourceInterfaceName != "" {
		v.PolicySourceInterfaceName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicySourceInterfaceName)
	} else {
		v.PolicySourceInterfaceName = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicySubnetMask != "" {
		v.PolicySubnetMask = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicySubnetMask)
	} else {
		v.PolicySubnetMask = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicySwitchPortMode != "" {
		v.PolicySwitchPortMode = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicySwitchPortMode)
	} else {
		v.PolicySwitchPortMode = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicySwitchRole != "" {
		v.PolicySwitchRole = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicySwitchRole)
	} else {
		v.PolicySwitchRole = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyTag != nil {
		v.PolicyTag = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyTag)
	} else {
		v.PolicyTag = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyTrmEnabled != nil {
		v.PolicyTrmEnabled = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyTrmEnabled)
	} else {
		v.PolicyTrmEnabled = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyTrmV6Enabled != nil {
		v.PolicyTrmV6Enabled = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyTrmV6Enabled)
	} else {
		v.PolicyTrmV6Enabled = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVlanId != nil {
		v.PolicyVlanId = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyVlanId)
	} else {
		v.PolicyVlanId = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVlanName != "" {
		v.PolicyVlanName = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyVlanName)
	} else {
		v.PolicyVlanName = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVrrp != nil {
		v.PolicyVrrp = types.BoolValue(*jsonData.ConfigData.NetworkOS.Policy.PolicyVrrp)
	} else {
		v.PolicyVrrp = types.BoolNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVrrpGroup != nil {
		v.PolicyVrrpGroup = types.Int64Value(*jsonData.ConfigData.NetworkOS.Policy.PolicyVrrpGroup)
	} else {
		v.PolicyVrrpGroup = types.Int64Null()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVrrpIp != "" {
		v.PolicyVrrpIp = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyVrrpIp)
	} else {
		v.PolicyVrrpIp = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVrrpIpV6 != "" {
		v.PolicyVrrpIpV6 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyVrrpIpV6)
	} else {
		v.PolicyVrrpIpV6 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVrfDhcp1 != "" {
		v.PolicyVrfDhcp1 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyVrfDhcp1)
	} else {
		v.PolicyVrfDhcp1 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVrfDhcp2 != "" {
		v.PolicyVrfDhcp2 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyVrfDhcp2)
	} else {
		v.PolicyVrfDhcp2 = types.StringNull()
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyVrfDhcp3 != "" {
		v.PolicyVrfDhcp3 = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyVrfDhcp3)
	} else {
		v.PolicyVrfDhcp3 = types.StringNull()
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyDhcpServers) == 0 {
		log.Printf("v.PolicyDhcpServers is empty")
		v.PolicyDhcpServers = types.ListNull(PolicyDhcpServersValue{}.Type(context.Background()))
	} else {
		listData := make([]PolicyDhcpServersValue, len(jsonData.ConfigData.NetworkOS.Policy.PolicyDhcpServers))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyDhcpServers {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.PolicyDhcpServers, err = types.ListValueFrom(context.Background(), PolicyDhcpServersValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}
	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyFlowMonitors) == 0 {
		log.Printf("v.PolicyFlowMonitors is empty")
		v.PolicyFlowMonitors = types.ListNull(PolicyFlowMonitorsValue{}.Type(context.Background()))
	} else {
		listData := make([]PolicyFlowMonitorsValue, len(jsonData.ConfigData.NetworkOS.Policy.PolicyFlowMonitors))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyFlowMonitors {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.PolicyFlowMonitors, err = types.ListValueFrom(context.Background(), PolicyFlowMonitorsValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyPeer1MemberPorts) == 0 {
		log.Printf("v.PolicyPeer1MemberPorts is empty")
		v.PolicyPeer1MemberPorts = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.ConfigData.NetworkOS.Policy.PolicyPeer1MemberPorts))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyPeer1MemberPorts {
			listData[i] = types.StringValue(item)
		}
		v.PolicyPeer1MemberPorts, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyPeer2MemberPorts) == 0 {
		log.Printf("v.PolicyPeer2MemberPorts is empty")
		v.PolicyPeer2MemberPorts = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.ConfigData.NetworkOS.Policy.PolicyPeer2MemberPorts))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyPeer2MemberPorts {
			listData[i] = types.StringValue(item)
		}
		v.PolicyPeer2MemberPorts, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.PolicyPorts) == 0 {
		log.Printf("v.PolicyPorts is empty")
		v.PolicyPorts = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.ConfigData.NetworkOS.Policy.PolicyPorts))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicyPorts {
			listData[i] = types.StringValue(item)
		}
		v.PolicyPorts, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.ConfigData.NetworkOS.Policy.PolicyPeerSwitchId != "" {
		v.PolicyPeerSwitchId = types.StringValue(jsonData.ConfigData.NetworkOS.Policy.PolicyPeerSwitchId)
	} else {
		v.PolicyPeerSwitchId = types.StringNull()
	}

	if len(jsonData.ConfigData.NetworkOS.Policy.PolicySecondaryIpList) == 0 {
		log.Printf("v.PolicySecondaryIpList is empty")
		v.PolicySecondaryIpList = types.ListNull(PolicySecondaryIpListValue{}.Type(context.Background()))
	} else {
		listData := make([]PolicySecondaryIpListValue, len(jsonData.ConfigData.NetworkOS.Policy.PolicySecondaryIpList))
		for i, item := range jsonData.ConfigData.NetworkOS.Policy.PolicySecondaryIpList {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.PolicySecondaryIpList, err = types.ListValueFrom(context.Background(), PolicySecondaryIpListValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}

	if len(jsonData.Meta) == 0 {
		log.Printf("v.Meta is empty")
		v.Meta = types.MapNull(types.StringType)
	} else {
		mapData := make(map[string]attr.Value)
		for key, item := range jsonData.Meta {
			mapData[key] = types.StringValue(item)
		}
		v.Meta, err = types.MapValue(types.StringType, mapData)
		if err != nil {
			log.Printf("Error in converting map[string]string to  Map")
			return err
		}
	}
	if jsonData.Mode.TunnelMode != "" {
		v.TunnelMode = types.StringValue(jsonData.Mode.TunnelMode)
	} else {
		v.TunnelMode = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.TunnelNetworkOsType != "" {
		v.TunnelNetworkOsType = types.StringValue(jsonData.Mode.NetworkOs.TunnelNetworkOsType)
	} else {
		v.TunnelNetworkOsType = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyCryptoProfileName != "" {
		v.TunnelPolicyCryptoProfileName = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyCryptoProfileName)
	} else {
		v.TunnelPolicyCryptoProfileName = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyDciInterface != "" {
		v.TunnelPolicyDciInterface = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyDciInterface)
	} else {
		v.TunnelPolicyDciInterface = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyDestIp != "" {
		v.TunnelPolicyDestIp = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyDestIp)
	} else {
		v.TunnelPolicyDestIp = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyIpsecProfile != "" {
		v.TunnelPolicyIpsecProfile = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyIpsecProfile)
	} else {
		v.TunnelPolicyIpsecProfile = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyMss != nil {
		v.TunnelPolicyMss = types.Int64Value(*jsonData.Mode.NetworkOs.POLICY.TunnelPolicyMss)
	} else {
		v.TunnelPolicyMss = types.Int64Null()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyPeerSwitchId != "" {
		v.TunnelPolicyPeerSwitchId = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyPeerSwitchId)
	} else {
		v.TunnelPolicyPeerSwitchId = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyRemoteTunnelIp != "" {
		v.TunnelPolicyRemoteTunnelIp = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyRemoteTunnelIp)
	} else {
		v.TunnelPolicyRemoteTunnelIp = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicySrcInterface != "" {
		v.TunnelPolicySrcInterface = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicySrcInterface)
	} else {
		v.TunnelPolicySrcInterface = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicySubnetMask != "" {
		v.TunnelPolicySubnetMask = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicySubnetMask)
	} else {
		v.TunnelPolicySubnetMask = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyTunnelIp != "" {
		v.TunnelPolicyTunnelIp = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyTunnelIp)
	} else {
		v.TunnelPolicyTunnelIp = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyTunnelPrefix != nil {
		v.TunnelPolicyTunnelPrefix = types.Int64Value(*jsonData.Mode.NetworkOs.POLICY.TunnelPolicyTunnelPrefix)
	} else {
		v.TunnelPolicyTunnelPrefix = types.Int64Null()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyAdminState != nil {
		v.TunnelPolicyAdminState = types.BoolValue(*jsonData.Mode.NetworkOs.POLICY.TunnelPolicyAdminState)
	} else {
		v.TunnelPolicyAdminState = types.BoolNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyDescription != "" {
		v.TunnelPolicyDescription = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyDescription)
	} else {
		v.TunnelPolicyDescription = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyExtraConfig != "" {
		v.TunnelPolicyExtraConfig = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyExtraConfig)
	} else {
		v.TunnelPolicyExtraConfig = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyIp != "" {
		v.TunnelPolicyIp = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyIp)
	} else {
		v.TunnelPolicyIp = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyMtu != nil {
		v.TunnelPolicyMtu = types.Int64Value(*jsonData.Mode.NetworkOs.POLICY.TunnelPolicyMtu)
	} else {
		v.TunnelPolicyMtu = types.Int64Null()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyType != "" {
		v.TunnelPolicyType = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyType)
	} else {
		v.TunnelPolicyType = types.StringNull()
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyTemplateName != "" {
		v.TunnelPolicyTemplateName = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyTemplateName)
	} else {
		v.TunnelPolicyTemplateName = types.StringNull()
	}

	if len(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyTemplateConfig) == 0 {
		log.Printf("v.TunnelPolicyTemplateConfig is empty")
		v.TunnelPolicyTemplateConfig = types.MapNull(types.StringType)
	} else {
		mapData := make(map[string]attr.Value, len(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyTemplateConfig))
		for key, item := range jsonData.Mode.NetworkOs.POLICY.TunnelPolicyTemplateConfig {
			mapData[key] = types.StringValue(item)
		}
		v.TunnelPolicyTemplateConfig, err = types.MapValue(types.StringType, mapData)
		if err != nil {
			log.Printf("Error in converting map[string]string to Map")
			return err
		}
	}

	if jsonData.Mode.NetworkOs.POLICY.TunnelPolicyVrfInterface != "" {
		v.TunnelPolicyVrfInterface = types.StringValue(jsonData.Mode.NetworkOs.POLICY.TunnelPolicyVrfInterface)
	} else {
		v.TunnelPolicyVrfInterface = types.StringNull()
	}

	if jsonData.OperData.OperDataAdminStatus != "" {
		v.OperDataAdminStatus = types.StringValue(jsonData.OperData.OperDataAdminStatus)
	} else {
		v.OperDataAdminStatus = types.StringNull()
	}

	if jsonData.OperData.OperDataIpAddress != "" {
		v.OperDataIpAddress = types.StringValue(jsonData.OperData.OperDataIpAddress)
	} else {
		v.OperDataIpAddress = types.StringNull()
	}

	if jsonData.OperData.OperDataMode != "" {
		v.OperDataMode = types.StringValue(jsonData.OperData.OperDataMode)
	} else {
		v.OperDataMode = types.StringNull()
	}

	if jsonData.OperData.OperDataMtu != nil {
		v.OperDataMtu = types.Int64Value(*jsonData.OperData.OperDataMtu)
	} else {
		v.OperDataMtu = types.Int64Null()
	}

	if jsonData.OperData.OperDataOperationalDescription != "" {
		v.OperDataOperationalDescription = types.StringValue(jsonData.OperData.OperDataOperationalDescription)
	} else {
		v.OperDataOperationalDescription = types.StringNull()
	}

	if jsonData.OperData.OperDataOperationalStatus != "" {
		v.OperDataOperationalStatus = types.StringValue(jsonData.OperData.OperDataOperationalStatus)
	} else {
		v.OperDataOperationalStatus = types.StringNull()
	}

	if jsonData.OperData.OperDataPeerSwitchName != "" {
		v.OperDataPeerSwitchName = types.StringValue(jsonData.OperData.OperDataPeerSwitchName)
	} else {
		v.OperDataPeerSwitchName = types.StringNull()
	}

	if jsonData.OperData.OperDataSwitchName != "" {
		v.OperDataSwitchName = types.StringValue(jsonData.OperData.OperDataSwitchName)
	} else {
		v.OperDataSwitchName = types.StringNull()
	}

	if jsonData.OperData.OperDataPortChannelId != nil {
		v.OperDataPortChannelId = types.Int64Value(*jsonData.OperData.OperDataPortChannelId)
	} else {
		v.OperDataPortChannelId = types.Int64Null()
	}

	if jsonData.OperData.OperDataSpeed != "" {
		v.OperDataSpeed = types.StringValue(jsonData.OperData.OperDataSpeed)
	} else {
		v.OperDataSpeed = types.StringNull()
	}

	if jsonData.OperData.OperDataVlanRange != "" {
		v.OperDataVlanRange = types.StringValue(jsonData.OperData.OperDataVlanRange)
	} else {
		v.OperDataVlanRange = types.StringNull()
	}

	if jsonData.OperData.OperDataVrfName != "" {
		v.OperDataVrfName = types.StringValue(jsonData.OperData.OperDataVrfName)
	} else {
		v.OperDataVrfName = types.StringNull()
	}

	if len(jsonData.OperData.OperDataNeighbors) == 0 {
		log.Printf("v.OperDataNeighbors is empty")
		v.OperDataNeighbors = types.ListNull(OperDataNeighborsValue{}.Type(context.Background()))
	} else {
		listData := make([]OperDataNeighborsValue, len(jsonData.OperData.OperDataNeighbors))
		for i, item := range jsonData.OperData.OperDataNeighbors {
			err = listData[i].SetValue(&item)
			if err != nil {
				return err
			}
			listData[i].state = attr.ValueStateKnown
		}
		v.OperDataNeighbors, err = types.ListValueFrom(context.Background(), OperDataNeighborsValue{}.Type(context.Background()), listData)
		if err != nil {
			return err
		}
	}

	return err
}

func (v *PolicyAssociationListValue) SetValue(jsonData *NDFCPolicyAssociationListValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.PVlan != nil {
		v.PVlan = types.Int64Value(*jsonData.PVlan)
	} else {
		v.PVlan = types.Int64Null()
	}

	if jsonData.SVlan != nil {
		v.SVlan = types.Int64Value(*jsonData.SVlan)
	} else {
		v.SVlan = types.Int64Null()
	}

	return err
}

func (v *PolicyMappingListValue) SetValue(jsonData *NDFCPolicyMappingListValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.PVlan != nil {
		v.PVlan = types.Int64Value(*jsonData.PVlan)
	} else {
		v.PVlan = types.Int64Null()
	}

	if jsonData.SVlan != nil {
		v.SVlan = types.Int64Value(*jsonData.SVlan)
	} else {
		v.SVlan = types.Int64Null()
	}

	return err
}

func (v *PolicyIgmpGroupRangesValue) SetValue(jsonData *NDFCPolicyIgmpGroupRangesValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.GroupAddress != "" {
		v.GroupAddress = types.StringValue(jsonData.GroupAddress)
	} else {
		v.GroupAddress = types.StringNull()
	}

	if jsonData.Prefix != nil {
		v.Prefix = types.Int64Value(*jsonData.Prefix)
	} else {
		v.Prefix = types.Int64Null()
	}

	return err
}

func (v *PolicyMstPathCostListValue) SetValue(jsonData *NDFCPolicyMstPathCostListValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if len(jsonData.MstInstanceList) == 0 {
		log.Printf("v.MstInstanceList is empty")
		v.MstInstanceList = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.MstInstanceList))
		for i, item := range jsonData.MstInstanceList {
			listData[i] = types.StringValue(item)
		}
		v.MstInstanceList, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.PathCost != nil {
		v.PathCost = types.Int64Value(*jsonData.PathCost)
	} else {
		v.PathCost = types.Int64Null()
	}

	return err
}

func (v *PolicyMstPortPrioListValue) SetValue(jsonData *NDFCPolicyMstPortPrioListValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if len(jsonData.MstInstanceList) == 0 {
		log.Printf("v.MstInstanceList is empty")
		v.MstInstanceList = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.MstInstanceList))
		for i, item := range jsonData.MstInstanceList {
			listData[i] = types.StringValue(item)
		}
		v.MstInstanceList, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.PortPriority != nil {
		v.PortPriority = types.Int64Value(*jsonData.PortPriority)
	} else {
		v.PortPriority = types.Int64Null()
	}

	return err
}

func (v *PolicyVlanMappingEntriesValue) SetValue(jsonData *NDFCPolicyVlanMappingEntriesValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if len(jsonData.CustomerVlanId) == 0 {
		log.Printf("v.CustomerVlanId is empty")
		v.CustomerVlanId = types.SetNull(types.StringType)
	} else {
		listData := make([]attr.Value, len(jsonData.CustomerVlanId))
		for i, item := range jsonData.CustomerVlanId {
			listData[i] = types.StringValue(item)
		}
		v.CustomerVlanId, err = types.SetValue(types.StringType, listData)
		if err != nil {
			log.Printf("Error in converting []string to  List")
			return err
		}
	}

	if jsonData.Dot1qTunnel != nil {
		v.Dot1qTunnel = types.BoolValue(*jsonData.Dot1qTunnel)

	} else {
		v.Dot1qTunnel = types.BoolNull()
	}

	if jsonData.CustomerInnerVlanId != nil {
		v.CustomerInnerVlanId = types.Int64Value(*jsonData.CustomerInnerVlanId)
	} else {
		v.CustomerInnerVlanId = types.Int64Null()
	}

	if jsonData.ProviderVlanId != nil {
		v.ProviderVlanId = types.Int64Value(*jsonData.ProviderVlanId)
	} else {
		v.ProviderVlanId = types.Int64Null()
	}

	return err
}

func (v *PolicyDhcpServersValue) SetValue(jsonData *NDFCPolicyDhcpServersValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.ServerIpAddress != "" {
		v.ServerIpAddress = types.StringValue(jsonData.ServerIpAddress)
	} else {
		v.ServerIpAddress = types.StringNull()
	}

	if jsonData.ServerVrf != "" {
		v.ServerVrf = types.StringValue(jsonData.ServerVrf)
	} else {
		v.ServerVrf = types.StringNull()
	}

	return err
}

func (v *PolicyFlowMonitorsValue) SetValue(jsonData *NDFCPolicyFlowMonitorsValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.Direction != "" {
		v.Direction = types.StringValue(jsonData.Direction)
	} else {
		v.Direction = types.StringNull()
	}

	if jsonData.IpVersion != "" {
		v.IpVersion = types.StringValue(jsonData.IpVersion)
	} else {
		v.IpVersion = types.StringNull()
	}

	if jsonData.MonitorName != "" {
		v.MonitorName = types.StringValue(jsonData.MonitorName)
	} else {
		v.MonitorName = types.StringNull()
	}

	return err
}

func (v *PolicySecondaryIpListValue) SetValue(jsonData *NDFCPolicySecondaryIpListValue) diag.Diagnostics {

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

func (v *OperDataNeighborsValue) SetValue(jsonData *NDFCOperDataNeighborsValue) diag.Diagnostics {

	var err diag.Diagnostics
	err = nil

	if jsonData.FabricName != "" {
		v.FabricName = types.StringValue(jsonData.FabricName)
	} else {
		v.FabricName = types.StringNull()
	}

	if jsonData.InterfaceName != "" {
		v.InterfaceName = types.StringValue(jsonData.InterfaceName)
	} else {
		v.InterfaceName = types.StringNull()
	}

	if jsonData.SwitchName != "" {
		v.SwitchName = types.StringValue(jsonData.SwitchName)
	} else {
		v.SwitchName = types.StringNull()
	}

	if jsonData.SwitchId != "" {
		v.SwitchId = types.StringValue(jsonData.SwitchId)
	} else {
		v.SwitchId = types.StringNull()
	}

	if jsonData.Discovered != nil {
		v.Discovered = types.BoolValue(*jsonData.Discovered)

	} else {
		v.Discovered = types.BoolNull()
	}

	return err
}

func (v InterfaceModel) GetModelData() *NDFCInterfaceModel {
	var data = new(NDFCInterfaceModel)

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

	if !v.InterfaceType.IsNull() && !v.InterfaceType.IsUnknown() {
		data.InterfaceType = v.InterfaceType.ValueString()
	} else {
		data.InterfaceType = ""
	}

	if !v.InterfaceNames.IsNull() && !v.InterfaceNames.IsUnknown() {
		listStringData := make([]string, len(v.InterfaceNames.Elements()))
		dg := v.InterfaceNames.ElementsAs(context.Background(), &listStringData, false)
		if dg.HasError() {
			panic(dg.Errors())
		}
		data.InterfaceNames = make([]string, len(listStringData))
		copy(data.InterfaceNames, listStringData)
	}

	return data
}
