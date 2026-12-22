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
	"strings"
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type interfaceVpcAcceptanceConfig struct {
	fabric       string
	switchID     string
	peerSwitchID string
	testConfig   map[string]string
}

func loadInterfaceVpcAcceptanceConfig(test *testing.T) interfaceVpcAcceptanceConfig {
	test.Helper()
	config := helper.GetConfig("global")
	result := interfaceVpcAcceptanceConfig{
		fabric: config.ND.Fabric,
		testConfig: map[string]string{
			"RscType":  "nd_interface_vpc",
			"RscName":  "test",
			"User":     config.ND.User,
			"Password": config.ND.Password,
			"Host":     config.ND.URL,
			"Insecure": config.ND.Insecure,
		},
	}
	result.testConfig["Insecure"] = "false"
	if strings.EqualFold(config.ND.Insecure, "true") {
		result.testConfig["Insecure"] = "true"
	}

	if config.ND.VpcPair != nil && len(config.ND.VpcPair.Switches) >= 2 {
		result.switchID = config.ND.VpcPair.Switches[0]
		result.peerSwitchID = config.ND.VpcPair.Switches[1]
	} else if config.ND.VpcPair != nil && config.ND.VpcPair.External != nil {
		external := config.ND.VpcPair.External
		if external.Fabric != "" {
			result.fabric = external.Fabric
		}
		result.switchID = external.SwitchID
		result.peerSwitchID = external.PeerSwitchID
	}
	if result.fabric == "" || result.switchID == "" || result.peerSwitchID == "" {
		test.Skip("Configure nd.fabric and two valid switches under nd.vpc_pair for VPC interface acceptance tests")
	}
	if result.switchID == result.peerSwitchID {
		test.Skip("VPC interface acceptance tests require distinct local and peer switch IDs")
	}
	return result
}

func assertVPCResourceAbsent(address string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		if state.RootModule() == nil {
			return nil
		}
		if _, found := state.RootModule().Resources[address]; found {
			return fmt.Errorf("resource %q unexpectedly exists in Terraform state after failed create", address)
		}
		return nil
	}
}

func TestInterfaceVpcConfigTemplate(t *testing.T) {
	config := map[string]string{
		"RscType":  "nd_interface_vpc",
		"RscName":  "vpc_test",
		"User":     "user",
		"Password": "password",
		"Host":     "https://example.test",
		"Insecure": "false",
	}
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	helper.GenerateInterfaceVpcObject(&model, "fabric", "local-switch", false, map[string]helper.InterfaceVpcEntry{
		"vpc10": {
			Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost",
			PeerSwitchId: "peer-switch", AllowedVlans: "none",
		},
	})

	tfConfig := new(string)
	helper.GetTFConfigWithSingleResource(t.Name()+"_1", config, []interface{}{model}, &tfConfig)
	rendered := *tfConfig
	_, diagnostics := hclsyntax.ParseConfig([]byte(rendered), "interface_vpc.tf", hcl.InitialPos)
	if diagnostics.HasErrors() {
		t.Fatalf("rendered VPC test config is invalid HCL: %s", diagnostics.Error())
	}
	for _, expected := range []string{
		`resource "nd_interface_vpc" "vpc_test"`,
		`peer_switch_id = "peer-switch"`,
	} {
		if !strings.Contains(rendered, expected) {
			t.Errorf("rendered VPC test config does not contain %q", expected)
		}
	}
}

func TestAccInterfaceVpcCreateUpdateAndRemoveParameters(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	baseID := acctest.RandIntRange(1000, 3000)
	trunkName, accessName := fmt.Sprintf("vpc%d", baseID), fmt.Sprintf("vpc%d", baseID+1)
	resourceAddress := "nd_interface_vpc.test"
	tfConfig := new(string)
	stepCount := new(int)
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	importID := fmt.Sprintf("%s/%s/%s,%s", config.fabric, config.switchID, trunkName, accessName)

	resource.Test(test, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(test, "manage") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", test.Name(), *stepCount)
					helper.GenerateInterfaceVpcObject(&model, config.fabric, config.switchID, false, map[string]helper.InterfaceVpcEntry{
						trunkName: {
							Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost",
							PeerSwitchId: config.peerSwitchID, AllowedVlans: "none", Description: "VPC acceptance initial trunk",
						},
						accessName: {
							Mode: "access", NetworkOsType: "nx-os", PolicyType: "accessVpcHost",
							PeerSwitchId: config.peerSwitchID, AccessVlan: int64P(1), Description: "VPC acceptance initial access",
						},
					})
					config.testConfig["RscName"] = "test"
					helper.GetTFConfigWithSingleResource(tName, config.testConfig, []interface{}{model}, &tfConfig)
					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfaceVpcModelHelperStateCheck(resourceAddress, *model, path.Empty())...,
				),
			},
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", test.Name(), *stepCount)
					helper.ModifyInterfaceCommonObject(&model, map[string]interface{}{
						trunkName + ".allowed_vlans": "all",
						trunkName + ".description":   "VPC acceptance updated trunk",
						accessName + ".access_vlan":  100,
						accessName + ".description":  "VPC acceptance updated access",
					})
					helper.GetTFConfigWithSingleResource(tName, config.testConfig, []interface{}{model}, &tfConfig)
					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfaceVpcModelHelperStateCheck(resourceAddress, *model, path.Empty())...,
				),
			},
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", test.Name(), *stepCount)
					trunk := model.Interfaces[trunkName]
					trunk.ConfigData.NetworkOS.Policy.AllowedVlans = ""
					trunk.ConfigData.NetworkOS.Policy.Description = ""
					model.Interfaces[trunkName] = trunk
					access := model.Interfaces[accessName]
					access.ConfigData.NetworkOS.Policy.AccessVlan = nil
					access.ConfigData.NetworkOS.Policy.Description = ""
					model.Interfaces[accessName] = access
					helper.GetTFConfigWithSingleResource(tName, config.testConfig, []interface{}{model}, &tfConfig)
					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(append(
					InterfaceVpcModelHelperStateCheck(resourceAddress, *model, path.Empty()),
					resource.TestCheckNoResourceAttr(resourceAddress, "interfaces."+trunkName+".allowed_vlans"),
					resource.TestCheckNoResourceAttr(resourceAddress, "interfaces."+trunkName+".description"),
					resource.TestCheckNoResourceAttr(resourceAddress, "interfaces."+accessName+".access_vlan"),
					resource.TestCheckNoResourceAttr(resourceAddress, "interfaces."+accessName+".description"),
				)...),
			},
			{
				PreConfig: func() {
					test.Logf("Importing VPC interfaces %q into %s", importID, resourceAddress)
				},
				ResourceName:      resourceAddress,
				ImportState:       true,
				ImportStateId:     importID,
				ImportStateVerify: false,
				Check: resource.ComposeTestCheckFunc(
					InterfaceVpcModelHelperStateCheck(resourceAddress, *model, path.Empty())...,
				),
			},
		},
	})
}

func runInterfaceVpcConfigErrorTest(test *testing.T, config interfaceVpcAcceptanceConfig, model *resource_interface_common.NDFCInterfaceCommonModel, wantError *regexp.Regexp) {
	test.Helper()
	config.testConfig["RscName"] = "invalid"
	tfConfig := new(string)
	helper.GetTFConfigWithSingleResource(test.Name()+"_1", config.testConfig, []interface{}{model}, &tfConfig)
	resource.Test(test, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(test, "manage") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      *tfConfig,
			ExpectError: wantError,
		}},
	})
}

func TestAccInterfaceVpcMissingFabricName(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	helper.GenerateInterfaceVpcObject(&model, "", config.switchID, false, map[string]helper.InterfaceVpcEntry{
		name: {Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost", PeerSwitchId: config.peerSwitchID},
	})
	runInterfaceVpcConfigErrorTest(test, config, model, regexp.MustCompile(`(?is)fabric_name.*required`))
}

func TestAccInterfaceVpcMissingSwitchID(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	helper.GenerateInterfaceVpcObject(&model, config.fabric, "", false, map[string]helper.InterfaceVpcEntry{
		name: {Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost", PeerSwitchId: config.peerSwitchID},
	})
	runInterfaceVpcConfigErrorTest(test, config, model, regexp.MustCompile(`(?is)Invalid switch_id.*Set a non-empty switch_id either at the resource level or on each interface`))
}

func TestAccInterfaceVpcMissingMode(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	helper.GenerateInterfaceVpcObject(&model, config.fabric, config.switchID, false, map[string]helper.InterfaceVpcEntry{
		name: {NetworkOsType: "nx-os", PolicyType: "trunkVpcHost", PeerSwitchId: config.peerSwitchID},
	})
	runInterfaceVpcConfigErrorTest(test, config, model, regexp.MustCompile(`(?is)mode.*required`))
}

func TestAccInterfaceVpcMissingNetworkOSType(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	helper.GenerateInterfaceVpcObject(&model, config.fabric, config.switchID, false, map[string]helper.InterfaceVpcEntry{
		name: {Mode: "trunk", PolicyType: "trunkVpcHost", PeerSwitchId: config.peerSwitchID},
	})
	runInterfaceVpcConfigErrorTest(test, config, model, regexp.MustCompile(`(?is)network_os_type.*required`))
}

func TestAccInterfaceVpcMissingPolicyType(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	helper.GenerateInterfaceVpcObject(&model, config.fabric, config.switchID, false, map[string]helper.InterfaceVpcEntry{
		name: {Mode: "trunk", NetworkOsType: "nx-os", PeerSwitchId: config.peerSwitchID},
	})
	runInterfaceVpcConfigErrorTest(test, config, model, regexp.MustCompile(`(?is)policy_type.*required`))
}

func TestAccInterfaceVpcMissingPeerSwitchID(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	helper.GenerateInterfaceVpcObject(&model, config.fabric, config.switchID, false, map[string]helper.InterfaceVpcEntry{
		name: {Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost"},
	})
	runInterfaceVpcConfigErrorTest(test, config, model, regexp.MustCompile(`(?is)attribute\s+"peer_switch_id"\s+is required`))
}

func TestAccInterfaceVpcInvalidFabric(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	interfaceName := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	helper.GenerateInterfaceVpcObject(&model, "missing-"+acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum), config.switchID, false, map[string]helper.InterfaceVpcEntry{
		interfaceName: {Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost", PeerSwitchId: config.peerSwitchID},
	})
	runInterfaceVpcConfigErrorTest(test, config, model, regexp.MustCompile(`(?is)Invalid VPC Fabric or Switch.*fabric.*does not exist`))
}

func TestAccInterfaceVpcInvalidSwitch(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	interfaceName := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	helper.GenerateInterfaceVpcObject(&model, config.fabric, "missing-"+acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum), false, map[string]helper.InterfaceVpcEntry{
		interfaceName: {Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost", PeerSwitchId: config.peerSwitchID},
	})
	runInterfaceVpcConfigErrorTest(test, config, model, regexp.MustCompile(`(?is)Invalid VPC Fabric or Switch.*switch_id.*not found`))
}

func TestAccInterfaceVpcBulkCreateFailureDoesNotWriteState(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	interfaceName := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	config.testConfig["RscName"] = "create_failure"
	stepCount := new(int)
	tfConfig := new(string)
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(test, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(test, "manage") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", test.Name(), *stepCount)
					helper.GenerateInterfaceVpcObject(&model, config.fabric, config.switchID, false, map[string]helper.InterfaceVpcEntry{
						interfaceName: {
							Mode: "fex", NetworkOsType: "nx-os", PolicyType: "aaFexPo", PeerSwitchId: config.peerSwitchID,
							FexId: int64P(101), Description: "This FEX description is intentionally too long",
						},
					})
					helper.GetTFConfigWithSingleResource(tName, config.testConfig, []interface{}{model}, &tfConfig)
					return *tfConfig
				}(),
				ExpectError: regexp.MustCompile(`(?is)Error Creating VPC Interfaces`),
			},
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", test.Name(), *stepCount)
					helper.GetTFConfigWithSingleResource(tName, config.testConfig, []interface{}{model}, &tfConfig)
					return *tfConfig
				}(),
				Destroy: true,
				Check:   assertVPCResourceAbsent("nd_interface_vpc.create_failure"),
			},
		},
	})
}

func TestAccInterfaceVpcBulkUpdateFailureDoesNotCommitPlannedState(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	baseID := acctest.RandIntRange(1000, 3000)
	firstName, secondName := fmt.Sprintf("vpc%d", baseID), fmt.Sprintf("vpc%d", baseID+1)
	config.testConfig["RscName"] = "update_failure"
	stepCount := new(int)
	tfConfig := new(string)
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	resourceAddress := "nd_interface_vpc.update_failure"
	resource.Test(test, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(test, "manage") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", test.Name(), *stepCount)
					helper.GenerateInterfaceVpcObject(&model, config.fabric, config.switchID, false, map[string]helper.InterfaceVpcEntry{
						firstName: {
							Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost",
							PeerSwitchId: config.peerSwitchID, AllowedVlans: "none", Description: "VPC update baseline one",
						},
						secondName: {
							Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost",
							PeerSwitchId: config.peerSwitchID, AllowedVlans: "none", Description: "VPC update baseline two",
						},
					})
					helper.GetTFConfigWithSingleResource(tName, config.testConfig, []interface{}{model}, &tfConfig)
					return *tfConfig
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfaceVpcModelHelperStateCheck(resourceAddress, *model, path.Empty())...,
				),
			},
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", test.Name(), *stepCount)
					helper.ModifyInterfaceCommonObject(&model, map[string]interface{}{
						firstName + ".description":  "VPC update attempted one",
						firstName + ".speed":        "invalid-speed",
						secondName + ".description": "VPC update attempted two",
					})
					helper.GetTFConfigWithSingleResource(tName, config.testConfig, []interface{}{model}, &tfConfig)
					return *tfConfig
				}(),
				ExpectError: regexp.MustCompile(`(?is)Error Updating VPC Interface`),
			},
			{
				Config: func() string {
					*stepCount++
					tName := fmt.Sprintf("%s_%d", test.Name(), *stepCount)
					helper.GenerateInterfaceVpcObject(&model, config.fabric, config.switchID, false, map[string]helper.InterfaceVpcEntry{
						firstName: {
							Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost",
							PeerSwitchId: config.peerSwitchID, AllowedVlans: "none", Description: "VPC update baseline one",
						},
						secondName: {
							Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkVpcHost",
							PeerSwitchId: config.peerSwitchID, AllowedVlans: "none", Description: "VPC update baseline two",
						},
					})
					helper.GetTFConfigWithSingleResource(tName, config.testConfig, []interface{}{model}, &tfConfig)
					return *tfConfig
				}(),
				Destroy: true,
				Check: resource.ComposeTestCheckFunc(
					InterfaceVpcModelHelperStateCheck(resourceAddress, *model, path.Empty())...,
				),
			},
		},
	})
}
