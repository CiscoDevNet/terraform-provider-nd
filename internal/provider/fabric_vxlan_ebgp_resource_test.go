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
	"log"
	"testing"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/resource_fabric_common"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/netascode/go-nd"
)

func TestAccFabricVxlanEbgpResourceCRUD(t *testing.T) {
	x := &map[string]string{
		"RscType":  "nd_fabric_vxlan_ebgp",
		"RscName":  "fabric_test",
		"User":     helper.GetConfig("global").ND.User,
		"Password": helper.GetConfig("global").ND.Password,
		"Host":     helper.GetConfig("global").ND.URL,
		"Insecure": helper.GetConfig("global").ND.Insecure,
	}

	tfConfig := new(string)
	stepCount := new(int)
	*stepCount = 0

	fabricRsc := new(resource_fabric_common.NDFCFabricCommonModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Step 1: Create a basic eBGP VXLAN fabric
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", t.Name(), *stepCount)

					helper.GenerateFabricEbgpObject(&fabricRsc,
						helper.GetConfig("global").ND.Fabric,
						"55000",
						nil,
					)

					(*x)["RscName"] = "fabric_test"
					helper.GetTFConfigWithSingleResource(tName, *x,
						[]interface{}{helper.EbgpResource(fabricRsc)}, &tfConfig)

					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					FabricVxlanEbgpModelHelperStateCheck(
						"nd_fabric_vxlan_ebgp.fabric_test",
						*fabricRsc,
						path.Empty(),
					)...,
				),
			},
			// Step 2: Modify fabric parameters (MTU)
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", t.Name(), *stepCount)

					helper.ModifyFabricEbgpObject(&fabricRsc, map[string]interface{}{
						"fabric_mtu":            9000,
						"l2_host_interface_mtu": 9000,
					})

					helper.GetTFConfigWithSingleResource(tName, *x,
						[]interface{}{helper.EbgpResource(fabricRsc)}, &tfConfig)

					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					FabricVxlanEbgpModelHelperStateCheck(
						"nd_fabric_vxlan_ebgp.fabric_test",
						*fabricRsc,
						path.Empty(),
					)...,
				),
			},
			// Step 3: Modify more parameters (VPC, VNI ranges)
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", t.Name(), *stepCount)

					helper.ModifyFabricEbgpObject(&fabricRsc, map[string]interface{}{
						"vpc_peer_link_vlan": "3601",
						"l2_vni_range":       "30000-48000",
						"l3_vni_range":       "50000-58000",
					})

					helper.GetTFConfigWithSingleResource(tName, *x,
						[]interface{}{helper.EbgpResource(fabricRsc)}, &tfConfig)

					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					FabricVxlanEbgpModelHelperStateCheck(
						"nd_fabric_vxlan_ebgp.fabric_test",
						*fabricRsc,
						path.Empty(),
					)...,
				),
			},
			// Import the existing fabric by name and verify the imported state.
			{
				PreConfig: func() {
					t.Logf("Importing fabric %q into nd_fabric_vxlan_ebgp.fabric_test", helper.GetConfig("global").ND.Fabric)
				},
				ResourceName:                         "nd_fabric_vxlan_ebgp.fabric_test",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateId:                        helper.GetConfig("global").ND.Fabric,
				ImportStateVerifyIdentifierAttribute: "fabric_name",
			},
		},
	})
}

// TestAccFabricVxlanEbgpResourceImport creates a VXLAN eBGP fabric, removes it
// from Terraform state, and imports it back.
func TestAccFabricVxlanEbgpResourceImport(t *testing.T) {
	testAccFabricImportAfterStateRemoval(t, "nd_fabric_vxlan_ebgp", "_ebgp_import",
		func(fabricName string) *helper.FabricTestResource {
			fabricRsc := new(resource_fabric_common.NDFCFabricCommonModel)
			helper.GenerateFabricEbgpObject(&fabricRsc, fabricName, "55000", nil)
			return helper.EbgpResource(fabricRsc)
		})
}

// TestAccFabricVxlanEbgpResourceDrift verifies that when a fabric is deleted
// out-of-band, the provider detects the drift (Read returns 404 → state is
// removed) and Terraform plans a re-create on the next apply.
func TestAccFabricVxlanEbgpResourceDrift(t *testing.T) {
	cfg := helper.GetConfig("global")
	fabricName := cfg.ND.Fabric + "_ebgp_drift"

	x := &map[string]string{
		"RscType":  "nd_fabric_vxlan_ebgp",
		"RscName":  "fabric_drift",
		"User":     cfg.ND.User,
		"Password": cfg.ND.Password,
		"Host":     cfg.ND.URL,
		"Insecure": cfg.ND.Insecure,
	}

	tfConfig := new(string)
	stepCount := new(int)
	*stepCount = 0

	fabricRsc := new(resource_fabric_common.NDFCFabricCommonModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Step 1: Create the fabric
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", t.Name(), *stepCount)

					helper.GenerateFabricEbgpObject(&fabricRsc,
						fabricName, "55000", nil,
					)

					(*x)["RscName"] = "fabric_drift"
					helper.GetTFConfigWithSingleResource(tName, *x,
						[]interface{}{helper.EbgpResource(fabricRsc)}, &tfConfig)

					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"nd_fabric_vxlan_ebgp.fabric_drift",
						"fabric_name", fabricName,
					),
				),
			},
			// Step 2: Delete fabric out-of-band, then refresh.
			// Read should detect 404, remove from state → non-empty plan.
			{
				PreConfig: func() {
					client, err := nd.NewClient(
						cfg.ND.URL, "/api/v1",
						cfg.ND.User, cfg.ND.Password,
						"", cfg.ND.Insecure == "true",
						nd.MaxRetries(3),
					)
					if err != nil {
						t.Fatalf("Failed to create ND client for out-of-band delete: %v", err)
					}
					fabricAPI := api.NewFabricAPI(&client, ndapi.DefaultFabric)
					fabricAPI.FabricName = fabricName
					res, err := fabricAPI.Delete()
					if err != nil {
						t.Fatalf("Failed to delete fabric %q out-of-band: %v: %s", fabricName, err, res.String())
					}
					log.Printf("Out-of-band delete of fabric %q succeeded", fabricName)
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
			// Step 3: Re-apply the same config — Terraform should recreate the fabric
			{
				Config: *tfConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"nd_fabric_vxlan_ebgp.fabric_drift",
						"fabric_name", fabricName,
					),
				),
			},
		},
	})
}
