// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"terraform-provider-nd/internal/manage/resource_fabric_common"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccFabricGroupVxlanAciDataSource(t *testing.T) {
	const (
		resourceAddress   = "nd_fabric_group_vxlan_aci.fabric_group_test"
		dataSourceAddress = "data.nd_fabric_group_vxlan_aci.fabric_group_test"
	)

	configArgs := fabricGroupVxlanAciConfigArgs(t, "fabric_group_test")
	fabricName := "tf_fg_vxlan_aci_ds_" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	dataSource := &helper.FabricGroupVxlanAciDataSourceTestData{
		RscName:    "fabric_group_test",
		FabricName: fabricName,
		DependsOn:  resourceAddress,
	}

	// With backups enabled, the resource and datasource both retain the returned settings.
	readableAttributes := []string{
		"fabric_name",
		"anycast_gateway_mac",
		"l2_vni_range",
		"l3_vni_range",
		"multisite_overlay_inter_connect_type",
		"route_server_collection.#",
		"route_server_redistribute_direct_route_map",
		"route_server_routing_tag",
		"enable_ms_overlay_ifc_bgp_desc",
		"auto_multisite_underlay_inter_connect",
		"multisite_delay_restore",
		"multisite_inter_connect_bgp_authentication",
		"multisite_inter_connect_bgp_auth_key_type",
		"multisite_loopback_id",
		"border_gateway_routing_tag",
		"security_group_tag",
		"security_group_tag_prefix",
		"security_group_tag_mac_segmentation",
		"security_group_tag_id_range",
		"security_group_tag_preprovision",
		"security_group_status",
		"multisite_loopback_ip_range",
		"multisite_underlay_subnet_range",
		"multisite_underlay_subnet_target_mask",
		"scheduled_backup",
		"scheduled_backup_time",
	}
	matchingChecks := make([]resource.TestCheckFunc, 0, len(readableAttributes)+1)
	for _, attribute := range readableAttributes {
		matchingChecks = append(matchingChecks, resource.TestCheckResourceAttrPair(dataSourceAddress, attribute, resourceAddress, attribute))
	}
	// The key is sensitive and intentionally excluded from the datasource schema.
	matchingChecks = append(matchingChecks, resource.TestCheckNoResourceAttr(dataSourceAddress, "multisite_inter_connect_bgp_key"))

	var fabricGroup *resource_fabric_common.NDFCFabricCommonModel
	tfConfig := new(string)
	s1 := &helper.StepInfo{}
	s2 := &helper.StepInfo{}
	s3 := &helper.StepInfo{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					s1.Index = 1
					s1.Name = fmt.Sprintf("%s - Create a VXLAN-ACI fabric group with direct peering and scheduled backup", t.Name())
					helper.GenerateFabricGroupVxlanAciObject(&fabricGroup, fabricName, fabricGroupVxlanAciTestAnycastGatewayMAC)
					helper.ModifyFabricGroupVxlanAciObject(&fabricGroup, map[string]any{
						"l2_vni_range":                               "30000-49000",
						"l3_vni_range":                               "50000-59000",
						"scheduled_backup":                           true,
						"scheduled_backup_time":                      "03:00",
						"security_group_tag":                         "strict",
						"security_group_tag_prefix":                  "TF_",
						"security_group_tag_id_range":                "10000-14000",
						"security_group_tag_preprovision":            false,
						"security_group_tag_mac_segmentation":        false,
						"multisite_overlay_inter_connect_type":       "directPeering",
						"route_server_redistribute_direct_route_map": false,
						"route_server_routing_tag":                   int64(54321),
						"enable_ms_overlay_ifc_bgp_desc":             true,
						"auto_multisite_underlay_inter_connect":      false,
						"multisite_delay_restore":                    int64(300),
						"multisite_inter_connect_bgp_authentication": false,
						"multisite_loopback_id":                      int64(100),
						"border_gateway_routing_tag":                 int64(54321),
						"multisite_loopback_ip_range":                "10.10.0.0/24",
						"multisite_underlay_subnet_range":            "10.10.1.0/24",
						"multisite_underlay_subnet_target_mask":      int64(30),
					})
					helper.GetTFConfigWithSingleResource(s1.Name, configArgs, []any{helper.FabricGroupVxlanAciResource(fabricGroup)}, &tfConfig)
					s1.Cfg = *tfConfig
					return s1.Cfg
				}(),
				PreConfig: func() { helper.LogStep(t, s1.Index, s1.Name, s1.Cfg) },
				Check: resource.ComposeTestCheckFunc(
					fabricGroupVxlanAciStateChecks(resourceAddress, *fabricGroup)...,
				),
			},
			{
				Config: func() string {
					s2.Index = 2
					s2.Name = fmt.Sprintf("%s - Read the existing VXLAN-ACI fabric group by name and match its settings", t.Name())
					helper.GetTFConfigWithSingleResource(s2.Name, configArgs, []any{helper.FabricGroupVxlanAciResource(fabricGroup), dataSource}, &tfConfig)
					s2.Cfg = *tfConfig
					return s2.Cfg
				}(),
				PreConfig: func() { helper.LogStep(t, s2.Index, s2.Name, s2.Cfg) },
				Check: resource.ComposeTestCheckFunc(
					resource.ComposeTestCheckFunc(FabricGroupVxlanAciModelHelperStateCheck(dataSourceAddress, *fabricGroup, path.Empty())...),
					resource.ComposeTestCheckFunc(matchingChecks...),
					resource.TestCheckNoResourceAttr(dataSourceAddress, "route_server_collection.0.route_server_ip"),
				),
			},
			{
				Config: func() string {
					s3.Index = 3
					s3.Name = fmt.Sprintf("%s - Read the route server IP and ASN after enabling route-server interconnect", t.Name())
					helper.ModifyFabricGroupVxlanAciObject(&fabricGroup, map[string]any{
						"multisite_overlay_inter_connect_type": "routeServer",
						"route_server_collection": []resource_fabric_common.NDFCRouteServerCollectionValue{
							{RouteServerIp: "192.0.2.10", RouteServerAsn: "65001"},
						},
						"route_server_redistribute_direct_route_map": true,
					})
					helper.GetTFConfigWithSingleResource(s3.Name, configArgs, []any{helper.FabricGroupVxlanAciResource(fabricGroup), dataSource}, &tfConfig)
					s3.Cfg = *tfConfig
					return s3.Cfg
				}(),
				PreConfig: func() { helper.LogStep(t, s3.Index, s3.Name, s3.Cfg) },
				Check: resource.ComposeTestCheckFunc(
					resource.ComposeTestCheckFunc(FabricGroupVxlanAciModelHelperStateCheck(dataSourceAddress, *fabricGroup, path.Empty())...),
					resource.ComposeTestCheckFunc(matchingChecks...),
					resource.TestCheckResourceAttr(dataSourceAddress, "route_server_collection.#", "1"),
					resource.TestCheckResourceAttrPair(dataSourceAddress, "route_server_collection.0.route_server_ip", resourceAddress, "route_server_collection.0.route_server_ip"),
					resource.TestCheckResourceAttrPair(dataSourceAddress, "route_server_collection.0.route_server_asn", resourceAddress, "route_server_collection.0.route_server_asn"),
				),
			},
		},
	})
}

func TestAccFabricGroupVxlanAciDataSourceNotFound(t *testing.T) {
	configArgs := fabricGroupVxlanAciConfigArgs(t, "missing_fabric_group")
	missingName := "tf_fg_vxlan_aci_missing_" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	dataSource := &helper.FabricGroupVxlanAciDataSourceTestData{
		RscName:    "missing_fabric_group",
		FabricName: missingName,
	}
	tfConfig := new(string)
	s1 := &helper.StepInfo{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					s1.Index = 1
					s1.Name = fmt.Sprintf("%s - Report a missing VXLAN-ACI fabric group by name", t.Name())
					helper.GetTFConfigWithSingleResource(s1.Name, configArgs, []any{dataSource}, &tfConfig)
					s1.Cfg = *tfConfig
					return s1.Cfg
				}(),
				PreConfig: func() { helper.LogStep(t, s1.Index, s1.Name, s1.Cfg) },
				ExpectError: regexp.MustCompile(
					`VXLAN-ACI\s+fabric\s+group\s+` + regexp.QuoteMeta(fmt.Sprintf("%q", missingName)) + `\s+was\s+not\s+found\.`,
				),
			},
		},
	})
}
