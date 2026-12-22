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
	nd "github.com/netascode/go-nd"
)

func TestAccFabricExternalResourceCRUD(t *testing.T) {
	x := &map[string]string{
		"RscType":  "nd_fabric_external",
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
			// Step 1: Create a basic External Connectivity fabric
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", t.Name(), *stepCount)

					helper.GenerateFabricExternalObject(&fabricRsc,
						helper.GetConfig("global").ND.Fabric+"_external",
						"65001",
						nil,
					)

					(*x)["RscName"] = "fabric_test"
					helper.GetTFConfigWithSingleResource(tName, *x,
						[]interface{}{helper.ExternalResource(fabricRsc)}, &tfConfig)

					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					FabricExternalModelHelperStateCheck(
						"nd_fabric_external.fabric_test",
						*fabricRsc,
						path.Empty(),
					)...,
				),
			},
			// Step 2: Modify fabric parameters (sub_interface_dot1q_range)
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", t.Name(), *stepCount)

					helper.ModifyFabricExternalObject(&fabricRsc, map[string]interface{}{
						"sub_interface_dot1q_range": "2-1000",
					})

					helper.GetTFConfigWithSingleResource(tName, *x,
						[]interface{}{helper.ExternalResource(fabricRsc)}, &tfConfig)

					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					FabricExternalModelHelperStateCheck(
						"nd_fabric_external.fabric_test",
						*fabricRsc,
						path.Empty(),
					)...,
				),
			},
			// Import the existing fabric by name and verify the imported state.
			{
				PreConfig: func() {
					t.Logf("Importing fabric %q into nd_fabric_external.fabric_test", helper.GetConfig("global").ND.Fabric+"_external")
				},
				ResourceName:                         "nd_fabric_external.fabric_test",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateId:                        helper.GetConfig("global").ND.Fabric + "_external",
				ImportStateVerifyIdentifierAttribute: "fabric_name",
			},
		},
	})
}

// TestAccFabricExternalResourceImport creates an External Connectivity fabric,
// removes it from Terraform state, and imports it back.
func TestAccFabricExternalResourceImport(t *testing.T) {
	testAccFabricImportAfterStateRemoval(t, "nd_fabric_external", "_ext_import",
		func(fabricName string) *helper.FabricTestResource {
			fabricRsc := new(resource_fabric_common.NDFCFabricCommonModel)
			helper.GenerateFabricExternalObject(&fabricRsc, fabricName, "65001", nil)
			return helper.ExternalResource(fabricRsc)
		})
}

// TestAccFabricExternalResourceDrift verifies that when a fabric is deleted
// out-of-band, the provider detects the drift (Read returns 404 → state is
// removed) and Terraform plans a re-create on the next apply.
func TestAccFabricExternalResourceDrift(t *testing.T) {
	cfg := helper.GetConfig("global")
	fabricName := cfg.ND.Fabric + "_ext_drift"

	x := &map[string]string{
		"RscType":  "nd_fabric_external",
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

					helper.GenerateFabricExternalObject(&fabricRsc,
						fabricName, "65001", nil,
					)

					(*x)["RscName"] = "fabric_drift"
					helper.GetTFConfigWithSingleResource(tName, *x,
						[]interface{}{helper.ExternalResource(fabricRsc)}, &tfConfig)

					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"nd_fabric_external.fabric_drift",
						"fabric_name", fabricName,
					),
				),
			},
			// Step 2: Delete fabric out-of-band, then refresh.
			// Read should detect 404, remove from state → non-empty plan.
			{
				PreConfig: func() {
					// Create a raw API client and delete the fabric directly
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
						"nd_fabric_external.fabric_drift",
						"fabric_name", fabricName,
					),
				),
			},
		},
	})
}
