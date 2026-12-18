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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type interfaceVpcAcceptanceConfig struct {
	user         string
	password     string
	url          string
	insecure     string
	fabric       string
	switchID     string
	peerSwitchID string
}

func loadInterfaceVpcAcceptanceConfig(test *testing.T) interfaceVpcAcceptanceConfig {
	test.Helper()
	config := helper.GetConfig("global")
	result := interfaceVpcAcceptanceConfig{
		user:     config.ND.User,
		password: config.ND.Password,
		url:      config.ND.URL,
		insecure: "false",
		fabric:   config.ND.Fabric,
	}
	if strings.EqualFold(config.ND.Insecure, "true") {
		result.insecure = "true"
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

func (config interfaceVpcAcceptanceConfig) providerConfig() string {
	return fmt.Sprintf(`provider "nd" {
  username = %q
  password = %q
  url      = %q
  insecure = %s
  domain   = "local"
}
`, config.user, config.password, config.url, config.insecure)
}

func (config interfaceVpcAcceptanceConfig) resourceConfig(resourceName, resourceFields, interfaces string) string {
	return config.providerConfig() + fmt.Sprintf(`
resource "nd_interface_vpc" %q {
%s
  interfaces = {
%s
  }
}
`, resourceName, resourceFields, interfaces)
}

func interfaceVpcTestStep(test *testing.T, index int, name, terraformConfig string) resource.TestStep {
	test.Helper()
	snapshotPath := helper.SnapshotPath(name)
	if err := os.MkdirAll(filepath.Dir(snapshotPath), 0755); err != nil {
		test.Fatalf("create Terraform snapshot directory: %v", err)
	}
	if err := os.WriteFile(snapshotPath, []byte(terraformConfig), 0644); err != nil {
		test.Fatalf("write Terraform snapshot %q: %v", snapshotPath, err)
	}
	return resource.TestStep{
		Config: terraformConfig,
		PreConfig: func() {
			helper.LogStep(test, index, name, terraformConfig)
		},
	}
}

func (config interfaceVpcAcceptanceConfig) commonResourceFields() string {
	return fmt.Sprintf("  fabric_name = %q\n  switch_id   = %q\n  deploy      = false", config.fabric, config.switchID)
}

func (config interfaceVpcAcceptanceConfig) trunkEntry(name, peerID, description string) string {
	return fmt.Sprintf(`    %q = {
      mode            = "trunk"
      network_os_type = "nx-os"
      policy_type     = "trunkVpcHost"
      peer_switch_id  = %q
      allowed_vlans   = "none"
      description     = %q
    }`, name, peerID, description)
}

func (config interfaceVpcAcceptanceConfig) accessEntry(name, peerID, description string) string {
	return fmt.Sprintf(`    %q = {
      mode            = "access"
      network_os_type = "nx-os"
      policy_type     = "accessVpcHost"
      peer_switch_id  = %q
      access_vlan     = 1
      description     = %q
    }`, name, peerID, description)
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

func TestAccInterfaceVpcCreateUpdateAndRemoveParameters(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	baseID := acctest.RandIntRange(1000, 3000)
	trunkName, accessName := fmt.Sprintf("vpc%d", baseID), fmt.Sprintf("vpc%d", baseID+1)
	resourceAddress := "nd_interface_vpc.test"
	fields := config.commonResourceFields()
	initialTrunk := config.trunkEntry(trunkName, config.peerSwitchID, "VPC acceptance initial trunk")
	initialAccess := config.accessEntry(accessName, config.peerSwitchID, "VPC acceptance initial access")
	initialInterfaces := initialTrunk + ",\n" + initialAccess
	initialConfig := config.resourceConfig("test", fields, initialInterfaces)

	updatedInterfaces := strings.ReplaceAll(initialTrunk, "allowed_vlans   = \"none\"", "allowed_vlans   = \"all\"")
	updatedInterfaces = strings.ReplaceAll(updatedInterfaces, "VPC acceptance initial trunk", "VPC acceptance updated trunk")
	updatedAccess := strings.ReplaceAll(initialAccess, "access_vlan     = 1", "access_vlan     = 100")
	updatedAccess = strings.ReplaceAll(updatedAccess, "VPC acceptance initial access", "VPC acceptance updated access")
	updatedConfig := config.resourceConfig("test", fields, updatedInterfaces+",\n"+updatedAccess)

	removedTrunk := strings.ReplaceAll(updatedInterfaces, "      allowed_vlans   = \"all\"\n", "")
	removedTrunk = strings.ReplaceAll(removedTrunk, "      description     = \"VPC acceptance updated trunk\"\n", "")
	removedAccess := strings.ReplaceAll(updatedAccess, "      access_vlan     = 100\n", "")
	removedAccess = strings.ReplaceAll(removedAccess, "      description     = \"VPC acceptance updated access\"\n", "")
	removedConfig := config.resourceConfig("test", fields, removedTrunk+",\n"+removedAccess)

	resource.Test(test, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(test, "manage") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			func() resource.TestStep {
				step := interfaceVpcTestStep(test, 1, test.Name()+"_create", initialConfig)
				step.Check = resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+trunkName+".mode", "trunk"),
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+trunkName+".description", "VPC acceptance initial trunk"),
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+accessName+".mode", "access"),
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+accessName+".access_vlan", "1"),
				)
				return step
			}(),
			func() resource.TestStep {
				step := interfaceVpcTestStep(test, 2, test.Name()+"_update", updatedConfig)
				step.Check = resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+trunkName+".allowed_vlans", "all"),
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+trunkName+".description", "VPC acceptance updated trunk"),
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+accessName+".access_vlan", "100"),
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+accessName+".description", "VPC acceptance updated access"),
				)
				return step
			}(),
			func() resource.TestStep {
				step := interfaceVpcTestStep(test, 3, test.Name()+"_remove_optional_parameters", removedConfig)
				step.Check = resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+trunkName+".allowed_vlans", "all"),
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+trunkName+".description", "VPC acceptance updated trunk"),
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+accessName+".access_vlan", "100"),
					resource.TestCheckResourceAttr(resourceAddress, "interfaces."+accessName+".description", "VPC acceptance updated access"),
				)
				return step
			}(),
		},
	})
}

func runInterfaceVpcConfigErrorTest(test *testing.T, config interfaceVpcAcceptanceConfig, name, resourceFields, entry string, wantError *regexp.Regexp) {
	test.Helper()
	terraformConfig := config.resourceConfig("invalid", resourceFields, "    "+entry)
	step := interfaceVpcTestStep(test, 1, name, terraformConfig)
	step.ExpectError = wantError
	resource.Test(test, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(test, "manage") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    []resource.TestStep{step},
	})
}

func TestAccInterfaceVpcMissingFabricName(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	entry := fmt.Sprintf(`%q = {
      switch_id       = %q
      mode            = "trunk"
      network_os_type = "nx-os"
      policy_type     = "trunkVpcHost"
      peer_switch_id  = %q
    }`, name, config.switchID, config.peerSwitchID)
	fields := "  deploy = false"
	runInterfaceVpcConfigErrorTest(test, config, test.Name(), fields, entry, regexp.MustCompile(`(?is)fabric_name.*required`))
}

func TestAccInterfaceVpcMissingSwitchID(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	entry := fmt.Sprintf(`%q = {
      mode            = "trunk"
      network_os_type = "nx-os"
      policy_type     = "trunkVpcHost"
      peer_switch_id  = %q
    }`, name, config.peerSwitchID)
	fields := fmt.Sprintf("  fabric_name = %q\n  deploy = false", config.fabric)
	runInterfaceVpcConfigErrorTest(test, config, test.Name(), fields, entry, regexp.MustCompile(`(?is)Invalid switch_id.*Set a non-empty switch_id either at the resource level or on each interface`))
}

func TestAccInterfaceVpcMissingMode(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	entry := fmt.Sprintf(`%q = {
      network_os_type = "nx-os"
      policy_type     = "trunkVpcHost"
      peer_switch_id  = %q
    }`, name, config.peerSwitchID)
	runInterfaceVpcConfigErrorTest(test, config, test.Name(), config.commonResourceFields(), entry, regexp.MustCompile(`(?is)mode.*required`))
}

func TestAccInterfaceVpcMissingNetworkOSType(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	entry := fmt.Sprintf(`%q = {
      mode           = "trunk"
      policy_type    = "trunkVpcHost"
      peer_switch_id = %q
    }`, name, config.peerSwitchID)
	runInterfaceVpcConfigErrorTest(test, config, test.Name(), config.commonResourceFields(), entry, regexp.MustCompile(`(?is)network_os_type.*required`))
}

func TestAccInterfaceVpcMissingPolicyType(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	entry := fmt.Sprintf(`%q = {
      mode            = "trunk"
      network_os_type = "nx-os"
      peer_switch_id  = %q
    }`, name, config.peerSwitchID)
	runInterfaceVpcConfigErrorTest(test, config, test.Name(), config.commonResourceFields(), entry, regexp.MustCompile(`(?is)policy_type.*required`))
}

func TestAccInterfaceVpcMissingPeerSwitchID(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	name := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	entry := fmt.Sprintf(`%q = {
      mode            = "trunk"
      network_os_type = "nx-os"
      policy_type     = "trunkVpcHost"
    }`, name)
	runInterfaceVpcConfigErrorTest(test, config, test.Name(), config.commonResourceFields(), entry, regexp.MustCompile(`(?is)attribute\s+"peer_switch_id"\s+is required`))
}

func TestAccInterfaceVpcInvalidFabric(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	interfaceName := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	entry := config.trunkEntry(interfaceName, config.peerSwitchID, "VPC invalid target test")
	fields := fmt.Sprintf("  fabric_name = %q\n  switch_id = %q\n  deploy = false", "missing-"+acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum), config.switchID)
	runInterfaceVpcConfigErrorTest(test, config, test.Name(), fields, entry, regexp.MustCompile(`(?is)Invalid VPC Fabric or Switch.*fabric.*does not exist`))
}

func TestAccInterfaceVpcInvalidSwitch(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	interfaceName := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	entry := config.trunkEntry(interfaceName, config.peerSwitchID, "VPC invalid target test")
	fields := fmt.Sprintf("  fabric_name = %q\n  switch_id = %q\n  deploy = false", config.fabric, "missing-"+acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum))
	runInterfaceVpcConfigErrorTest(test, config, test.Name(), fields, entry, regexp.MustCompile(`(?is)Invalid VPC Fabric or Switch.*switch_id.*not found`))
}

func TestAccInterfaceVpcBulkCreateFailureDoesNotWriteState(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	interfaceName := fmt.Sprintf("vpc%d", acctest.RandIntRange(1000, 3000))
	invalidEntry := fmt.Sprintf(`%q = {
      mode            = "fex"
      network_os_type = "nx-os"
      policy_type     = "aaFexPo"
      peer_switch_id  = %q
      fex_id          = 101
      description     = "This FEX description is intentionally too long"
    }`, interfaceName, config.peerSwitchID)
	terraformConfig := config.resourceConfig("create_failure", config.commonResourceFields(), "    "+invalidEntry)
	createStep := interfaceVpcTestStep(test, 1, test.Name()+"_bulk_create_failure", terraformConfig)
	createStep.ExpectError = regexp.MustCompile(`(?is)Error Creating VPC Interfaces`)
	destroyStep := interfaceVpcTestStep(test, 2, test.Name()+"_state_after_failed_create", terraformConfig)
	destroyStep.Destroy = true
	destroyStep.Check = assertVPCResourceAbsent("nd_interface_vpc.create_failure")
	resource.Test(test, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(test, "manage") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    []resource.TestStep{createStep, destroyStep},
	})
}

func TestAccInterfaceVpcBulkUpdateFailureDoesNotCommitPlannedState(test *testing.T) {
	config := loadInterfaceVpcAcceptanceConfig(test)
	baseID := acctest.RandIntRange(1000, 3000)
	firstName, secondName := fmt.Sprintf("vpc%d", baseID), fmt.Sprintf("vpc%d", baseID+1)
	baseline := config.commonResourceFields()
	baselineInterfaces := config.trunkEntry(firstName, config.peerSwitchID, "VPC update baseline one") + ",\n" + config.trunkEntry(secondName, config.peerSwitchID, "VPC update baseline two")
	baselineConfig := config.resourceConfig("update_failure", baseline, baselineInterfaces)
	resourceAddress := "nd_interface_vpc.update_failure"
	updateFirst := strings.ReplaceAll(config.trunkEntry(firstName, config.peerSwitchID, "VPC update baseline one"), "allowed_vlans   = \"none\"", "allowed_vlans   = \"none\"\n      speed           = \"invalid-speed\"")
	updateFirst = strings.ReplaceAll(updateFirst, "VPC update baseline one", "VPC update attempted one")
	updateSecond := strings.ReplaceAll(config.trunkEntry(secondName, config.peerSwitchID, "VPC update baseline two"), "VPC update baseline two", "VPC update attempted two")
	failedUpdateConfig := config.resourceConfig("update_failure", baseline, updateFirst+",\n"+updateSecond)
	createStep := interfaceVpcTestStep(test, 1, test.Name()+"_create_baseline", baselineConfig)
	failedUpdateStep := interfaceVpcTestStep(test, 2, test.Name()+"_bulk_update_failure", failedUpdateConfig)
	failedUpdateStep.ExpectError = regexp.MustCompile(`(?is)Error Updating VPC Interface`)
	destroyStep := interfaceVpcTestStep(test, 3, test.Name()+"_state_after_failed_update", baselineConfig)
	destroyStep.Destroy = true
	destroyStep.Check = resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(resourceAddress, "interfaces."+firstName+".description", "VPC update baseline one"),
		resource.TestCheckResourceAttr(resourceAddress, "interfaces."+secondName+".description", "VPC update baseline two"),
	)
	resource.Test(test, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(test, "manage") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    []resource.TestStep{createStep, failedUpdateStep, destroyStep},
	})
}
