// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/common/utils"
	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/resource_fabric_common"
	"terraform-provider-nd/internal/manage/resource_fabric_group_vxlan_aci"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	nd "github.com/netascode/go-nd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fabricGroupVxlanAciTestAnycastGatewayMAC = "0022.bdf8.19ff"

func newFabricGroupVxlanAciAcceptanceClient(t *testing.T) *nd.Client {
	t.Helper()

	cfg := helper.GetConfig("global")
	client, err := nd.NewClient(
		cfg.ND.URL,
		"/api/v1",
		cfg.ND.User,
		cfg.ND.Password,
		"",
		cfg.ND.Insecure == "true",
		nd.MaxRetries(3),
	)
	if err != nil {
		t.Fatalf("failed to create ND client for VXLAN-ACI Fabric Group acceptance test: %s", err.Error())
	}

	return &client
}

func fabricGroupVxlanAciAcceptancePayload(
	t *testing.T,
	fabricName string,
	anycastGatewayMAC string,
	managementOverrides map[string]interface{},
) []byte {
	t.Helper()

	management := map[string]interface{}{"type": "vxlanAci"}
	if anycastGatewayMAC != "" {
		management["anycastGatewayMac"] = anycastGatewayMAC
	}
	for key, value := range managementOverrides {
		management[key] = value
	}

	payload, err := json.Marshal(map[string]interface{}{
		"category":   "fabricGroup",
		"name":       fabricName,
		"management": management,
	})
	if err != nil {
		t.Fatalf("failed to marshal Fabric Group %q for acceptance setup: %s", fabricName, err.Error())
	}

	return payload
}

func waitForFabricGroupVxlanAciOutsideTerraform(
	client *nd.Client,
	fabricName string,
	present bool,
) error {
	fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
	fabricAPI.FabricName = fabricName
	err := utils.PollUntil(context.Background(), 2*time.Second, 2*time.Minute, func(ctx context.Context) (bool, error) {
		opts := &ndapi.APIOptions{Context: ctx, DisablePayloadLog: true}
		_, err := fabricAPI.Get(opts.Mods(nil)...)
		if errors.Is(ndapi.ClassifyRequestError(http.MethodGet, fabricAPI.GetUrl(), nil, err), ndapi.ErrNotFound) {
			return !present, nil
		}
		return present && err == nil, err
	})
	if err != nil {
		return fmt.Errorf("waiting for fabric group %q to have present=%t: %w", fabricName, present, err)
	}
	return nil
}

func updateFabricGroupVxlanAciOutsideTerraform(
	t *testing.T,
	client *nd.Client,
	fabricName string,
	anycastGatewayMAC string,
	managementOverrides map[string]interface{},
) {
	t.Helper()

	fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
	fabricAPI.FabricName = fabricName
	// Preserve readable settings so this setup changes only the named drift
	// attributes rather than resetting unrelated fields through PUT defaults.
	response, err := fabricAPI.Get(nd.NoLogPayload)
	if err != nil {
		t.Fatalf("failed to read Fabric Group %q before out-of-band update: %s", fabricName, err.Error())
	}
	var current struct {
		Management map[string]interface{} `json:"management"`
	}
	if err := json.Unmarshal(response, &current); err != nil {
		t.Fatalf("failed to decode Fabric Group %q before out-of-band update: %s", fabricName, err.Error())
	}
	if current.Management == nil {
		t.Fatalf("Fabric Group %q response has no management settings", fabricName)
	}
	delete(current.Management, "securityGroupStatus")         // Read-only status.
	delete(current.Management, "multisiteInterConnectBgpKey") // GET may mask the key.
	for key, value := range managementOverrides {
		current.Management[key] = value
	}
	payload := fabricGroupVxlanAciAcceptancePayload(
		t,
		fabricName,
		anycastGatewayMAC,
		current.Management,
	)
	_, err = fabricAPI.Put(payload, &ndapi.APIOptions{DisablePayloadLog: true})
	if err != nil {
		t.Fatalf("failed to update Fabric Group %q outside Terraform: %s", fabricName, err.Error())
	}

	deadline := time.Now().Add(2 * time.Minute)
	for {
		response, getErr := fabricAPI.Get(nd.NoLogPayload)
		if getErr == nil {
			var body struct {
				Management map[string]interface{} `json:"management"`
			}
			if unmarshalErr := json.Unmarshal(response, &body); unmarshalErr != nil {
				t.Fatalf("failed to decode Fabric Group %q while waiting for drift update: %s", fabricName, unmarshalErr.Error())
			}
			matches := true
			for key, expected := range managementOverrides {
				if !reflect.DeepEqual(body.Management[key], expected) {
					matches = false
					break
				}
			}
			if matches {
				return
			}
		} else if !strings.Contains(getErr.Error(), "StatusCode 404") {
			t.Fatalf("failed to read Fabric Group %q after out-of-band update: %s", fabricName, getErr.Error())
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for the out-of-band Fabric Group %q update", fabricName)
		}
		time.Sleep(2 * time.Second)
	}
}

func deleteFabricGroupVxlanAciIfExistsOutsideTerraform(
	t *testing.T,
	client *nd.Client,
	fabricName string,
) {
	t.Helper()

	fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
	fabricAPI.FabricName = fabricName
	_, err := fabricAPI.Delete()
	if err != nil {
		if strings.Contains(err.Error(), "StatusCode 404") {
			return
		}
		t.Fatalf("failed to delete Fabric Group %q outside Terraform: %s", fabricName, err.Error())
	}
	if err := waitForFabricGroupVxlanAciOutsideTerraform(client, fabricName, false); err != nil {
		t.Fatal(err)
	}
}

func fabricGroupVxlanAciStateChecks(resourceName string, fabricGroup resource_fabric_common.NDFCFabricCommonModel) []resource.TestCheckFunc {
	checks := FabricGroupVxlanAciModelHelperStateCheck(resourceName, fabricGroup, path.Empty())
	checks = append(checks,
		resource.TestCheckResourceAttr(resourceName, "id", fabricGroup.FabricName),
		resource.TestCheckResourceAttr(resourceName, "route_server_collection.#", fmt.Sprintf("%d", len(fabricGroup.Management.RouteServerCollection))),
	)
	for index, routeServer := range fabricGroup.Management.RouteServerCollection {
		checks = append(checks,
			resource.TestCheckResourceAttr(resourceName, fmt.Sprintf("route_server_collection.%d.route_server_ip", index), routeServer.RouteServerIp),
			resource.TestCheckResourceAttr(resourceName, fmt.Sprintf("route_server_collection.%d.route_server_asn", index), routeServer.RouteServerAsn),
		)
	}
	return checks
}

func fabricGroupVxlanAciConfigArgs(t *testing.T, resourceName string) map[string]string {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skip("Acceptance tests require TF_ACC")
	}

	cfg := helper.GetConfig("global")
	t.Setenv("TF_VAR_nd_username", cfg.ND.User)
	t.Setenv("TF_VAR_nd_password", cfg.ND.Password)
	t.Setenv("TF_VAR_nd_url", cfg.ND.URL)
	t.Setenv("TF_VAR_nd_insecure", fmt.Sprint(cfg.ND.Insecure == "true"))
	return map[string]string{
		"RscName":              resourceName,
		"UseProviderVariables": "true",
	}
}

func TestAccFabricGroupVxlanAciResourceMinimal(t *testing.T) {
	const resourceAddress = "nd_fabric_group_vxlan_aci.fabric_group_test"
	fabricName := fmt.Sprintf(
		"tf_fg_vxlan_aci_%s",
		acctest.RandStringFromCharSet(5, acctest.CharSetAlpha),
	)
	configArgs := fabricGroupVxlanAciConfigArgs(t, "fabric_group_test")
	tfConfig := new(string)
	fabricGroup := new(resource_fabric_common.NDFCFabricCommonModel)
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
					s1.Name = fmt.Sprintf("%s - Create a VXLAN-ACI Fabric Group with only its required attributes", t.Name())
					helper.GenerateFabricGroupVxlanAciObject(
						&fabricGroup,
						fabricName,
						fabricGroupVxlanAciTestAnycastGatewayMAC,
					)
					helper.GetTFConfigWithSingleResource(
						s1.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResource(fabricGroup)},
						&tfConfig,
					)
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
					s2.Name = fmt.Sprintf("%s - Verify an empty plan after creating the minimal VXLAN-ACI Fabric Group", t.Name())
					helper.GetTFConfigWithSingleResource(
						s2.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResource(fabricGroup)},
						&tfConfig,
					)
					s2.Cfg = *tfConfig
					return s2.Cfg
				}(),
				PreConfig: func() { helper.LogStep(t, s2.Index, s2.Name, s2.Cfg) },
				PlanOnly:  true,
			},
			{
				PreConfig: func() {
					s3.Index = 3
					s3.Name = fmt.Sprintf("%s - Import the minimal VXLAN-ACI Fabric Group and verify API readback", t.Name())
					s3.Cfg = *tfConfig
					helper.LogStep(t, s3.Index, s3.Name, s3.Cfg)
				},
				ResourceName:                         resourceAddress,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateId:                        fabricName,
				ImportStateVerifyIdentifierAttribute: "fabric_name",
			},
		},
	})
}

func TestAccFabricGroupVxlanAciResourceCRUD(t *testing.T) {
	const resourceAddress = "nd_fabric_group_vxlan_aci.fabric_group_test"
	var client *nd.Client
	suffix := acctest.RandStringFromCharSet(5, acctest.CharSetAlpha)
	existingName := fmt.Sprintf("tf_fg_existing_vxlan_aci_%s", suffix)
	fabricName := fmt.Sprintf("tf_fg_full_vxlan_aci_%s", suffix)
	replacementName := fmt.Sprintf("tf_fg_replacement_vxlan_aci_%s", suffix)
	missingName := fmt.Sprintf("tf_fg_missing_vxlan_aci_%s", suffix)
	configArgs := fabricGroupVxlanAciConfigArgs(t, "fabric_group_test")
	tfConfig := new(string)
	fabricGroup := new(resource_fabric_common.NDFCFabricCommonModel)
	cleanupEnabled := false
	t.Cleanup(func() {
		if !cleanupEnabled {
			return
		}
		deleteFabricGroupVxlanAciIfExistsOutsideTerraform(t, client, existingName)
		deleteFabricGroupVxlanAciIfExistsOutsideTerraform(t, client, fabricName)
		deleteFabricGroupVxlanAciIfExistsOutsideTerraform(t, client, replacementName)
	})

	s1 := &helper.StepInfo{}
	s2 := &helper.StepInfo{}
	s3 := &helper.StepInfo{}
	s4 := &helper.StepInfo{}
	s5 := &helper.StepInfo{}
	s6 := &helper.StepInfo{}
	s7 := &helper.StepInfo{}
	s8 := &helper.StepInfo{}
	s9 := &helper.StepInfo{}
	s10 := &helper.StepInfo{}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "global")
			client = newFabricGroupVxlanAciAcceptanceClient(t)
			cleanupEnabled = true
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(_ *terraform.State) error {
			for _, name := range []string{fabricName, replacementName} {
				if err := waitForFabricGroupVxlanAciOutsideTerraform(client, name, false); err != nil {
					return err
				}
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: func() string {
					s1.Index = 1
					s1.Name = fmt.Sprintf("%s - Report a conflict when the VXLAN-ACI Fabric Group already exists remotely", t.Name())
					helper.GenerateFabricGroupVxlanAciObject(
						&fabricGroup,
						existingName,
						fabricGroupVxlanAciTestAnycastGatewayMAC,
					)
					helper.GetTFConfigWithSingleResource(
						s1.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResource(fabricGroup)},
						&tfConfig,
					)
					s1.Cfg = *tfConfig
					return s1.Cfg
				}(),
				PreConfig: func() {
					helper.LogStep(t, s1.Index, s1.Name, s1.Cfg)
					deleteFabricGroupVxlanAciIfExistsOutsideTerraform(t, client, existingName)
					fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
					payload := fabricGroupVxlanAciAcceptancePayload(t, existingName, fabricGroupVxlanAciTestAnycastGatewayMAC, nil)
					if _, err := fabricAPI.Post(payload, &ndapi.APIOptions{DisablePayloadLog: true}); err != nil {
						t.Fatalf("failed to create VXLAN-ACI Fabric Group %q outside Terraform: %s", existingName, err.Error())
					}
					if err := waitForFabricGroupVxlanAciOutsideTerraform(client, existingName, true); err != nil {
						t.Fatal(err)
					}
				},
				ExpectError: regexp.MustCompile(`(?is)Error Writing Fabric Group.*StatusCode\s+(403|409)\b`),
			},
			{
				Config: func() string {
					s2.Index = 2
					s2.Name = fmt.Sprintf("%s - Create the VXLAN-ACI Fabric Group with shared settings and scheduled backup", t.Name())
					helper.GenerateFabricGroupVxlanAciObject(
						&fabricGroup,
						fabricName,
						fabricGroupVxlanAciTestAnycastGatewayMAC,
					)
					values := map[string]interface{}{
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
						"auto_multisite_underlay_inter_connect":      false,
						"multisite_delay_restore":                    int64(300),
						"multisite_inter_connect_bgp_authentication": false,
						"multisite_loopback_id":                      int64(100),
						"border_gateway_routing_tag":                 int64(54321),
						"multisite_loopback_ip_range":                "10.10.0.0/24",
						"multisite_underlay_subnet_range":            "10.10.1.0/24",
						"multisite_underlay_subnet_target_mask":      int64(30),
						"enable_ms_overlay_ifc_bgp_desc":             true,
					}

					helper.ModifyFabricGroupVxlanAciObject(&fabricGroup, values)
					helper.GetTFConfigWithSingleResource(
						s2.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResource(fabricGroup)},
						&tfConfig,
					)
					s2.Cfg = *tfConfig
					return s2.Cfg
				}(),
				PreConfig: func() {
					deleteFabricGroupVxlanAciIfExistsOutsideTerraform(t, client, existingName)
					helper.LogStep(t, s2.Index, s2.Name, s2.Cfg)
				},
				Check: resource.ComposeTestCheckFunc(
					fabricGroupVxlanAciStateChecks(resourceAddress, *fabricGroup)...,
				),
			},
			{
				Config: func() string {
					s3.Index = 3
					s3.Name = fmt.Sprintf("%s - Configure route-server connectivity and change the scheduled backup time", t.Name())
					helper.ModifyFabricGroupVxlanAciObject(&fabricGroup, map[string]interface{}{
						"multisite_overlay_inter_connect_type": "routeServer",
						"route_server_collection": []resource_fabric_common.NDFCRouteServerCollectionValue{
							{RouteServerIp: "192.0.2.10", RouteServerAsn: "65001"},
						},
						"route_server_redistribute_direct_route_map": true,
						"scheduled_backup_time":                      "04:00",
					})
					helper.GetTFConfigWithSingleResource(
						s3.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResource(fabricGroup)},
						&tfConfig,
					)
					s3.Cfg = *tfConfig
					return s3.Cfg
				}(),
				PreConfig: func() { helper.LogStep(t, s3.Index, s3.Name, s3.Cfg) },
				Check: resource.ComposeTestCheckFunc(
					fabricGroupVxlanAciStateChecks(resourceAddress, *fabricGroup)...,
				),
			},
			{
				PreConfig: func() {
					s4.Index = 4
					s4.Name = fmt.Sprintf("%s - Import the VXLAN-ACI Fabric Group with route servers and scheduled backup", t.Name())
					s4.Cfg = s3.Cfg
					helper.LogStep(t, s4.Index, s4.Name, s4.Cfg)
				},
				ResourceName:                         resourceAddress,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateId:                        fabricName,
				ImportStateVerifyIdentifierAttribute: "fabric_name",
			},
			{
				Config: func() string {
					s5.Index = 5
					s5.Name = fmt.Sprintf("%s - Detect out-of-band VNI range and route-server changes", t.Name())
					helper.GetTFConfigWithSingleResource(
						s5.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResource(fabricGroup)},
						&tfConfig,
					)
					s5.Cfg = *tfConfig
					return s5.Cfg
				}(),
				PreConfig: func() {
					helper.LogStep(t, s5.Index, s5.Name, s5.Cfg)
					updateFabricGroupVxlanAciOutsideTerraform(
						t,
						client,
						fabricName,
						fabricGroupVxlanAciTestAnycastGatewayMAC,
						map[string]interface{}{
							"l2VniRange": "31000-49000",
							"routeServerCollection": []any{
								map[string]any{"routeServerIp": "192.0.2.11", "routeServerAsn": "65001"},
							},
						},
					)
				},
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: func() string {
					s6.Index = 6
					s6.Name = fmt.Sprintf("%s - Clear the route servers and disable scheduled backup", t.Name())
					helper.ModifyFabricGroupVxlanAciObject(&fabricGroup, map[string]interface{}{
						"multisite_overlay_inter_connect_type":       "directPeering",
						"route_server_collection":                    []resource_fabric_common.NDFCRouteServerCollectionValue{},
						"route_server_redistribute_direct_route_map": false,
						"scheduled_backup":                           false,
						"scheduled_backup_time":                      "",
					})
					helper.GetTFConfigWithSingleResource(
						s6.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResourceWithEmptyRouteServers(fabricGroup)},
						&tfConfig,
					)
					s6.Cfg = *tfConfig
					return s6.Cfg
				}(),
				PreConfig: func() { helper.LogStep(t, s6.Index, s6.Name, s6.Cfg) },
				Check: resource.ComposeTestCheckFunc(
					append(fabricGroupVxlanAciStateChecks(resourceAddress, *fabricGroup),
						resource.TestCheckNoResourceAttr(resourceAddress, "scheduled_backup_time"))...,
				),
			},
			{
				Config: func() string {
					s7.Index = 7
					s7.Name = fmt.Sprintf("%s - Recreate the VXLAN-ACI Fabric Group after an out-of-band deletion", t.Name())
					helper.GetTFConfigWithSingleResource(
						s7.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResourceWithEmptyRouteServers(fabricGroup)},
						&tfConfig,
					)
					s7.Cfg = *tfConfig
					return s7.Cfg
				}(),
				PreConfig: func() {
					helper.LogStep(t, s7.Index, s7.Name, s7.Cfg)
					deleteFabricGroupVxlanAciIfExistsOutsideTerraform(t, client, fabricName)
				},
				Check: resource.ComposeTestCheckFunc(
					fabricGroupVxlanAciStateChecks(resourceAddress, *fabricGroup)...,
				),
			},
			{
				Config: func() string {
					s8.Index = 8
					s8.Name = fmt.Sprintf("%s - Replace the VXLAN-ACI Fabric Group when its name changes", t.Name())
					helper.ModifyFabricGroupVxlanAciObject(&fabricGroup, map[string]interface{}{
						"fabric_name": replacementName,
					})
					helper.GetTFConfigWithSingleResource(
						s8.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResourceWithEmptyRouteServers(fabricGroup)},
						&tfConfig,
					)
					s8.Cfg = *tfConfig
					return s8.Cfg
				}(),
				PreConfig: func() { helper.LogStep(t, s8.Index, s8.Name, s8.Cfg) },
				Check: resource.ComposeTestCheckFunc(
					append(fabricGroupVxlanAciStateChecks(resourceAddress, *fabricGroup), func(_ *terraform.State) error {
						return waitForFabricGroupVxlanAciOutsideTerraform(client, fabricName, false)
					})...,
				),
			},
			{
				PreConfig: func() {
					s9.Index = 9
					s9.Name = fmt.Sprintf("%s - Reject import of a missing VXLAN-ACI Fabric Group", t.Name())
					s9.Cfg = s8.Cfg
					helper.LogStep(t, s9.Index, s9.Name, s9.Cfg)
				},
				ResourceName:  resourceAddress,
				ImportState:   true,
				ImportStateId: missingName,
				ExpectError: regexp.MustCompile(
					fmt.Sprintf(`(?s)Error Importing Fabric Group.*Fabric\s+group\s+"%s"\s+was\s+not\s+found\.`, regexp.QuoteMeta(missingName)),
				),
			},
			{
				PreConfig: func() {
					s10.Index = 10
					s10.Name = fmt.Sprintf("%s - Reject a whitespace-only import ID for the VXLAN-ACI Fabric Group", t.Name())
					s10.Cfg = s8.Cfg
					helper.LogStep(t, s10.Index, s10.Name, s10.Cfg)
				},
				ResourceName:  resourceAddress,
				ImportState:   true,
				ImportStateId: " ",
				ExpectError:   regexp.MustCompile(`Invalid Fabric Group Import ID`),
			},
		},
	})
}

func TestAccFabricGroupVxlanAciResourceMissingDelete(t *testing.T) {
	const resourceAddress = "nd_fabric_group_vxlan_aci.fabric_group_test"
	var client *nd.Client
	fabricName := fmt.Sprintf(
		"tf_fg_delete_vxlan_aci_%s",
		acctest.RandStringFromCharSet(5, acctest.CharSetAlpha),
	)
	configArgs := fabricGroupVxlanAciConfigArgs(t, "fabric_group_test")
	tfConfig := new(string)
	fabricGroup := new(resource_fabric_common.NDFCFabricCommonModel)
	s1 := &helper.StepInfo{}
	s2 := &helper.StepInfo{}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "global")
			client = newFabricGroupVxlanAciAcceptanceClient(t)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		AdditionalCLIOptions: &resource.AdditionalCLIOptions{
			Plan: resource.PlanOptions{NoRefresh: true},
		},
		Steps: []resource.TestStep{
			{
				Config: func() string {
					s1.Index = 1
					s1.Name = fmt.Sprintf("%s - Create the VXLAN-ACI Fabric Group for stale-state deletion", t.Name())
					helper.GenerateFabricGroupVxlanAciObject(
						&fabricGroup,
						fabricName,
						fabricGroupVxlanAciTestAnycastGatewayMAC,
					)
					helper.GetTFConfigWithSingleResource(
						s1.Name,
						configArgs,
						[]interface{}{helper.FabricGroupVxlanAciResource(fabricGroup)},
						&tfConfig,
					)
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
					s2.Name = fmt.Sprintf("%s - Destroy the VXLAN-ACI Fabric Group successfully after it is deleted remotely", t.Name())
					s2.Cfg = *tfConfig
					return s2.Cfg
				}(),
				PreConfig: func() {
					helper.LogStep(t, s2.Index, s2.Name, s2.Cfg)
					deleteFabricGroupVxlanAciIfExistsOutsideTerraform(t, client, fabricName)
				},
				Destroy: true,
			},
		},
	})
}

func TestAccFabricGroupVxlanAciResourceValidation(t *testing.T) {
	configArgs := fabricGroupVxlanAciConfigArgs(t, "fabric_group_test")
	tfConfig := new(string)
	fabricGroup := new(resource_fabric_common.NDFCFabricCommonModel)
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
					s1.Name = fmt.Sprintf("%s - Reject an invalid anycast gateway MAC address", t.Name())
					helper.GenerateFabricGroupVxlanAciObject(&fabricGroup, "tf_fg_invalid_mac", "invalid-mac")
					helper.GetTFConfigWithSingleResource(s1.Name, configArgs, []interface{}{helper.FabricGroupVxlanAciResource(fabricGroup)}, &tfConfig)
					s1.Cfg = *tfConfig
					return s1.Cfg
				}(),
				PreConfig:   func() { helper.LogStep(t, s1.Index, s1.Name, s1.Cfg) },
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)anycast_gateway_mac.*must be a MAC address.*xxxx\.xxxx\.xxxx`),
			},
			{
				Config: func() string {
					s2.Index = 2
					s2.Name = fmt.Sprintf("%s - Reject SGT off mode for a VXLAN-ACI Fabric Group", t.Name())
					helper.GenerateFabricGroupVxlanAciObject(&fabricGroup, "tf_fg_invalid_sgt", fabricGroupVxlanAciTestAnycastGatewayMAC)
					helper.ModifyFabricGroupVxlanAciObject(&fabricGroup, map[string]interface{}{"security_group_tag": "off"})
					helper.GetTFConfigWithSingleResource(s2.Name, configArgs, []interface{}{helper.FabricGroupVxlanAciResource(fabricGroup)}, &tfConfig)
					s2.Cfg = *tfConfig
					return s2.Cfg
				}(),
				PreConfig:   func() { helper.LogStep(t, s2.Index, s2.Name, s2.Cfg) },
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)security_group_tag.*must be one of`),
			},
			{
				Config: func() string {
					s3.Index = 3
					s3.Name = fmt.Sprintf("%s - Reject a VXLAN-only attribute on a VXLAN-ACI Fabric Group", t.Name())
					helper.GenerateFabricGroupVxlanAciObject(&fabricGroup, "tf_fg_invalid_attribute", fabricGroupVxlanAciTestAnycastGatewayMAC)
					// This field is absent from the dedicated resource schema and
					// added only to this negative case through the shared renderer.
					invalidResource := helper.FabricGroupVxlanAciResource(fabricGroup)
					invalidResource.AdditionalAttributes = `vrf_template = "Default_VRF_Universal"`
					helper.GetTFConfigWithSingleResource(s3.Name, configArgs, []interface{}{invalidResource}, &tfConfig)
					s3.Cfg = *tfConfig
					return s3.Cfg
				}(),
				PreConfig:   func() { helper.LogStep(t, s3.Index, s3.Name, s3.Cfg) },
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Unsupported argument.*vrf_template`),
			},
		},
	})
}

const (
	testFabricGroupName    = "test-vxlan-aci-group"
	testFabricGroupURL     = "/api/v1/manage/fabrics"
	testFabricGroupPath    = testFabricGroupURL + "/" + testFabricGroupName
	testFabricGroupOld     = `{"name":"test-vxlan-aci-group","category":"fabricGroup","management":{"type":"vxlanAci","anycastGatewayMac":"0022.bdf8.19ff","l2VniRange":"30000-49000"}}`
	testFabricGroupUpdated = `{"name":"test-vxlan-aci-group","category":"fabricGroup","management":{"type":"vxlanAci","anycastGatewayMac":"0022.bdf8.19ff","l2VniRange":"31000-49000","multisiteInterConnectBgpAuthentication":true,"multisiteInterConnectBgpAuthKeyType":"type6"}}`
)

type fabricGroupTestRequest struct {
	method       string
	path         string
	status       int
	body         string
	checkRequest func(*http.Request)
}

// newFabricGroupTestResource configures the provider resource against a scripted local server.
func newFabricGroupTestResource(t *testing.T, requests ...fabricGroupTestRequest) frameworkresource.Resource {
	t.Helper()

	var called atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := int(called.Add(1)) - 1
		if index >= len(requests) {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		expected := requests[index]
		if r.Method != expected.method || r.URL.Path != expected.path {
			t.Errorf("request %d was %s %s, want %s %s", index+1, r.Method, r.URL.Path, expected.method, expected.path)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		if expected.checkRequest != nil {
			expected.checkRequest(r)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(expected.status)
		_, _ = w.Write([]byte(expected.body))
	}))
	t.Cleanup(func() {
		server.Close()
		require.Equal(t, len(requests), int(called.Load()), "number of API requests")
	})

	client, err := nd.NewClient(server.URL, "/api/v1", "", "", "", false, nd.MaxRetries(0))
	require.NoError(t, err)
	client.Token = "test-token"
	client.AuthTimeStamp = time.Now()
	client.AuthTokenTimeout = time.Hour
	group := resource_fabric_group_vxlan_aci.NewFabricGroupVxlanAciResource()
	configurable, ok := group.(frameworkresource.ResourceWithConfigure)
	require.True(t, ok, "resource must support configuration")
	var resp frameworkresource.ConfigureResponse
	configurable.Configure(t.Context(), frameworkresource.ConfigureRequest{
		ProviderData: &NDClient{NDModules: map[string]any{
			manage.ModuleKey: &manage.NexusDashboardManage{ApiClient: &client},
		}},
	}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	return group
}

func testFabricGroupModel(ctx context.Context) resource_fabric_group_vxlan_aci.FabricGroupVxlanAciModel {
	return resource_fabric_group_vxlan_aci.FabricGroupVxlanAciModel{
		Id:                    types.StringValue(testFabricGroupName),
		FabricName:            types.StringValue(testFabricGroupName),
		AnycastGatewayMac:     types.StringValue(fabricGroupVxlanAciTestAnycastGatewayMAC),
		RouteServerCollection: types.ListNull(resource_fabric_group_vxlan_aci.RouteServerCollectionValue{}.Type(ctx)),
	}
}

func TestFabricGroupVxlanAciCreateWaitsForAcceptedWrite(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	group := newFabricGroupTestResource(t,
		fabricGroupTestRequest{method: http.MethodPost, path: testFabricGroupURL, status: http.StatusAccepted, body: `{"id":"test-vxlan-aci-group"}`},
		fabricGroupTestRequest{method: http.MethodGet, path: testFabricGroupPath, status: http.StatusNotFound, body: `{}`},
		fabricGroupTestRequest{method: http.MethodGet, path: testFabricGroupPath, status: http.StatusOK, body: testFabricGroupOld},
	)
	schema := resource_fabric_group_vxlan_aci.FabricGroupVxlanAciResourceSchema(ctx)
	model := testFabricGroupModel(ctx)
	model.Id = types.StringUnknown()
	model.L2VniRange = types.StringValue("30000-49000")
	req := frameworkresource.CreateRequest{Plan: tfsdk.Plan{Schema: schema}}
	require.False(t, req.Plan.Set(ctx, &model).HasError(), "encode create plan")
	resp := frameworkresource.CreateResponse{State: tfsdk.State{Schema: schema}}
	group.Create(ctx, req, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	var actual resource_fabric_group_vxlan_aci.FabricGroupVxlanAciModel
	require.False(t, resp.State.Get(ctx, &actual).HasError(), "decode created state")
	require.Equal(t, testFabricGroupName, actual.Id.ValueString())
	require.Equal(t, "30000-49000", actual.L2VniRange.ValueString())
}

func TestFabricGroupVxlanAciUpdateWaitsForPlannedValues(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	group := newFabricGroupTestResource(t,
		fabricGroupTestRequest{method: http.MethodGet, path: testFabricGroupPath, status: http.StatusOK, body: testFabricGroupOld},
		fabricGroupTestRequest{method: http.MethodPut, path: testFabricGroupPath, status: http.StatusAccepted, body: `{"id":"test-vxlan-aci-group"}`},
		fabricGroupTestRequest{method: http.MethodGet, path: testFabricGroupPath, status: http.StatusOK, body: testFabricGroupOld},
		fabricGroupTestRequest{method: http.MethodGet, path: testFabricGroupPath, status: http.StatusOK, body: testFabricGroupUpdated},
	)
	schema := resource_fabric_group_vxlan_aci.FabricGroupVxlanAciResourceSchema(ctx)
	prior := testFabricGroupModel(ctx)
	prior.L2VniRange = types.StringValue("30000-49000")
	plan := prior
	plan.L2VniRange = types.StringValue("31000-49000")
	plan.MultisiteInterConnectBgpAuthentication = types.BoolValue(true)
	plan.MultisiteInterConnectBgpAuthKeyType = types.StringValue("type6")
	plan.MultisiteInterConnectBgpKey = types.StringValue("synthetic-write-only-value")
	req := frameworkresource.UpdateRequest{Plan: tfsdk.Plan{Schema: schema}, State: tfsdk.State{Schema: schema}}
	require.False(t, req.State.Set(ctx, &prior).HasError(), "encode prior state")
	require.False(t, req.Plan.Set(ctx, &plan).HasError(), "encode update plan")
	resp := frameworkresource.UpdateResponse{State: tfsdk.State{Schema: schema}}
	group.Update(ctx, req, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	var actual resource_fabric_group_vxlan_aci.FabricGroupVxlanAciModel
	require.False(t, resp.State.Get(ctx, &actual).HasError(), "decode updated state")
	require.Equal(t, "31000-49000", actual.L2VniRange.ValueString())
	require.True(t, actual.MultisiteInterConnectBgpAuthentication.ValueBool())
	require.True(t, actual.MultisiteInterConnectBgpKey.Equal(plan.MultisiteInterConnectBgpKey), "state should retain the configured key when GET omits it")
}

func TestFabricGroupVxlanAciImportLeavesBgpKeyUnset(t *testing.T) {
	ctx := t.Context()
	group := newFabricGroupTestResource(t, fabricGroupTestRequest{
		method: http.MethodGet,
		path:   testFabricGroupPath,
		status: http.StatusOK,
		body:   `{"name":"test-vxlan-aci-group","category":"fabricGroup","management":{"type":"vxlanAci","anycastGatewayMac":"0022.bdf8.19ff","multisiteInterConnectBgpAuthentication":true,"multisiteInterConnectBgpAuthKeyType":"type6","multisiteInterConnectBgpKey":"synthetic-masked-value"}}`,
	})
	importer, ok := group.(frameworkresource.ResourceWithImportState)
	require.True(t, ok, "resource must support import")
	resp := frameworkresource.ImportStateResponse{State: tfsdk.State{Schema: resource_fabric_group_vxlan_aci.FabricGroupVxlanAciResourceSchema(ctx)}}
	importer.ImportState(ctx, frameworkresource.ImportStateRequest{ID: testFabricGroupName}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	var actual resource_fabric_group_vxlan_aci.FabricGroupVxlanAciModel
	require.False(t, resp.State.Get(ctx, &actual).HasError(), "decode imported state")
	require.True(t, actual.MultisiteInterConnectBgpAuthentication.ValueBool())
	require.Equal(t, "type6", actual.MultisiteInterConnectBgpAuthKeyType.ValueString())
	require.True(t, actual.MultisiteInterConnectBgpKey.IsNull(), "import should leave the key unset")
}

func TestFabricGroupVxlanAciDeleteHandlesNotFoundAfterIdentityCheck(t *testing.T) {
	ctx := t.Context()
	group := newFabricGroupTestResource(t,
		fabricGroupTestRequest{method: http.MethodGet, path: testFabricGroupPath, status: http.StatusOK, body: testFabricGroupOld},
		fabricGroupTestRequest{method: http.MethodDelete, path: testFabricGroupPath, status: http.StatusNotFound, body: `{}`},
	)
	state := tfsdk.State{Schema: resource_fabric_group_vxlan_aci.FabricGroupVxlanAciResourceSchema(ctx)}
	model := testFabricGroupModel(ctx)
	require.False(t, state.Set(ctx, &model).HasError(), "encode prior state")
	resp := frameworkresource.DeleteResponse{State: state}
	group.Delete(ctx, frameworkresource.DeleteRequest{State: state}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
}

func TestFabricGroupVxlanAciRouteServerPayload(t *testing.T) {
	tests := []struct {
		name    string
		servers resource_fabric_common.NDFCRouteServerCollectionValues
		want    string
	}{
		{name: "omit an unset list"},
		{name: "send an explicit empty list", servers: resource_fabric_common.NDFCRouteServerCollectionValues{}, want: `[]`},
		{
			name:    "send the configured route servers",
			servers: resource_fabric_common.NDFCRouteServerCollectionValues{{RouteServerIp: "192.0.2.10", RouteServerAsn: "65001"}},
			want:    `[{"routeServerIp":"192.0.2.10","routeServerAsn":"65001"}]`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			readback := resource_fabric_common.NDFCFabricCommonModel{
				FabricName: testFabricGroupName,
				Category:   "fabricGroup",
				Management: resource_fabric_common.NDFCManagementValue{
					FabricType:            "vxlanAci",
					AnycastGatewayMac:     fabricGroupVxlanAciTestAnycastGatewayMAC,
					RouteServerCollection: test.servers,
				},
			}
			if len(test.servers) > 0 {
				enabled := true
				readback.Management.MultisiteOverlayInterConnectType = "routeServer"
				readback.Management.RouteServerRedistributeDirectRouteMap = &enabled
			}
			response, err := json.Marshal(readback)
			require.NoError(t, err)
			group := newFabricGroupTestResource(t,
				fabricGroupTestRequest{
					method: http.MethodPost,
					path:   testFabricGroupURL,
					status: http.StatusAccepted,
					body:   `{"id":"test-vxlan-aci-group"}`,
					checkRequest: func(r *http.Request) {
						var payload struct {
							Category   string `json:"category"`
							Management struct {
								Type         string          `json:"type"`
								RouteServers json.RawMessage `json:"routeServerCollection"`
							} `json:"management"`
						}
						if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&payload)) {
							return
						}
						assert.Equal(t, "fabricGroup", payload.Category)
						assert.Equal(t, "vxlanAci", payload.Management.Type)
						if test.want == "" {
							assert.Nil(t, payload.Management.RouteServers)
							return
						}
						assert.JSONEq(t, test.want, string(payload.Management.RouteServers))
					},
				},
				fabricGroupTestRequest{method: http.MethodGet, path: testFabricGroupPath, status: http.StatusOK, body: string(response)},
			)
			schema := resource_fabric_group_vxlan_aci.FabricGroupVxlanAciResourceSchema(ctx)
			model := testFabricGroupModel(ctx)
			require.False(t, model.SetModelData(&readback).HasError(), "encode route-server settings")
			model.Id = types.StringUnknown()
			if test.servers != nil && len(test.servers) == 0 {
				model.RouteServerCollection = types.ListValueMust(model.RouteServerCollection.ElementType(ctx), nil)
			}
			req := frameworkresource.CreateRequest{Plan: tfsdk.Plan{Schema: schema}}
			require.False(t, req.Plan.Set(ctx, &model).HasError(), "encode create plan")
			resp := frameworkresource.CreateResponse{State: tfsdk.State{Schema: schema}}
			group.Create(ctx, req, &resp)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		})
	}
}
