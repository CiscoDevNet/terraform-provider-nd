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
	"testing"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/manage/api"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/netascode/go-nd"
)

// testAccFabricImportAfterStateRemoval creates a fabric, removes it from the
// Terraform state while keeping it on ND, and then imports it back. The test
// owns the fabric it imports, so it does not depend on fabrics already present
// on the testbed.
func testAccFabricImportAfterStateRemoval(t *testing.T, resourceType, nameSuffix string,
	newFabric func(fabricName string) *helper.FabricTestResource) {
	t.Helper()

	cfg := helper.GetConfig("global")
	fabricName := cfg.ND.Fabric + nameSuffix
	const rscName = "fabric_import"
	resourceAddress := resourceType + "." + rscName

	x := map[string]string{
		"RscType":  resourceType,
		"RscName":  rscName,
		"User":     cfg.ND.User,
		"Password": cfg.ND.Password,
		"Host":     cfg.ND.URL,
		"Insecure": cfg.ND.Insecure,
	}

	fabricRsc := newFabric(fabricName)

	resourceConfig := new(string)
	helper.GetTFConfigWithSingleResource(t.Name()+"_create", x, []interface{}{fabricRsc}, &resourceConfig)

	providerConfig := new(string)
	helper.GetTFConfigWithSingleResource(t.Name()+"_state_rm", x, nil, &providerConfig)
	removedConfig := *providerConfig + fmt.Sprintf(`
removed {
  from = %s
  lifecycle {
    destroy = false
  }
}
`, resourceAddress)

	importConfig := *resourceConfig + fmt.Sprintf(`
import {
  to = %s
  id = %q
}
`, resourceAddress, fabricName)

	// Steps 2 and 3 leave the fabric outside Terraform state, so a failure there
	// would otherwise leak it on ND and break the next run's create.
	t.Cleanup(func() { deleteFabricIfPresent(t, cfg, fabricName) })

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Step 1: Create the fabric that will be imported.
			{
				Config: *resourceConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "fabric_name", fabricName),
				),
			},
			// Step 2: Remove the fabric from local state only; it must stay on ND.
			{
				PreConfig: func() {
					t.Logf("Removing %s from Terraform state without destroying fabric %q", resourceAddress, fabricName)
				},
				Config: removedConfig,
				Check: func(s *terraform.State) error {
					if _, ok := s.RootModule().Resources[resourceAddress]; ok {
						return fmt.Errorf("%s is still in Terraform state after removal", resourceAddress)
					}
					if !fabricExists(t, cfg, fabricName) {
						return fmt.Errorf("fabric %q was deleted from ND; expected only a state removal", fabricName)
					}
					return nil
				},
			},
			// Step 3: Import the fabric by name. The plan must be a no-op import,
			// which proves the imported state matches the configuration.
			{
				PreConfig: func() {
					t.Logf("Importing fabric %q into %s", fabricName, resourceAddress)
				},
				Config: importConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionNoop),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "fabric_name", fabricName),
					resource.TestCheckResourceAttr(resourceAddress, "bgp_asn", fabricRsc.Model.Management.BgpAsn),
				),
			},
		},
	})
}

func newFabricTestClient(t *testing.T, cfg *helper.Config) *nd.Client {
	t.Helper()
	client, err := nd.NewClient(
		cfg.ND.URL, "/api/v1",
		cfg.ND.User, cfg.ND.Password,
		"", cfg.ND.Insecure == "true",
		nd.MaxRetries(3),
	)
	if err != nil {
		t.Fatalf("Failed to create ND client: %v", err)
	}
	return &client
}

func fabricExists(t *testing.T, cfg *helper.Config, fabricName string) bool {
	t.Helper()
	fabricAPI := api.NewFabricAPI(newFabricTestClient(t, cfg), ndapi.DefaultFabric)
	fabricAPI.FabricName = fabricName
	_, err := fabricAPI.Get()
	return err == nil
}

func deleteFabricIfPresent(t *testing.T, cfg *helper.Config, fabricName string) {
	t.Helper()
	if !fabricExists(t, cfg, fabricName) {
		return
	}
	fabricAPI := api.NewFabricAPI(newFabricTestClient(t, cfg), ndapi.DefaultFabric)
	fabricAPI.FabricName = fabricName
	if res, err := fabricAPI.Delete(); err != nil {
		t.Errorf("Failed to clean up fabric %q: %v: %s", fabricName, err, res.String())
	}
}
