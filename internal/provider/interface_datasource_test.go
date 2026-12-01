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
	"regexp"
	"strings"
	"testing"

	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

var interfaceDataSourceTypes = []string{
	"ethernet",
	"portChannel",
	"vpc",
	"loopback",
	"svi",
	"management",
	"nve",
	"subInterface",
	"tunnel",
}

func TestAccInterfaceDataSourceValidSingleType(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", cfg.ND.Fabric, cfg.ND.Switches[0], "ethernet")

	runInterfaceDataSourceAcceptance(t, "valid_single_type", cfg, nil, []*helper.InterfaceDataSourceTestData{dataSource},
		resource.TestCheckResourceAttr("data.nd_interface.test", "interface_type", "ethernet"),
	)
}

func TestAccInterfaceDataSourceValidAllTypes(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSources := make([]*helper.InterfaceDataSourceTestData, 0, len(interfaceDataSourceTypes))
	checks := make([]resource.TestCheckFunc, 0, len(interfaceDataSourceTypes))
	for _, interfaceType := range interfaceDataSourceTypes {
		name := "by_" + strings.ToLower(interfaceType)
		dataSources = append(dataSources, helper.InterfaceDataSource(name, cfg.ND.Fabric, cfg.ND.Switches[0], interfaceType))
		checks = append(checks, resource.TestCheckResourceAttr("data.nd_interface."+name, "interface_type", interfaceType))
	}

	runInterfaceDataSourceAcceptance(t, "valid_all_types", cfg, nil, dataSources, checks...)
}

func TestAccInterfaceDataSourceMissingInterfaceNamesReturnsAll(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", cfg.ND.Fabric, cfg.ND.Switches[0], "ethernet")

	runInterfaceDataSourceAcceptance(t, "missing_optional_interface_names", cfg, nil, []*helper.InterfaceDataSourceTestData{dataSource},
		resource.TestCheckResourceAttr("data.nd_interface.test", "interface_type", "ethernet"),
	)
}

func TestAccInterfaceDataSourceMissingFabricName(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", "", cfg.ND.Switches[0], "ethernet")
	dataSource.IncludeFabricName = false

	runInterfaceDataSourceAcceptance(t, "missing_fabric_name", cfg, regexp.MustCompile(`(?i)fabric_name.*required`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func TestAccInterfaceDataSourceInvalidFabricName(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	fabricName := "tf_missing_" + acctest.RandStringFromCharSet(12, acctest.CharSetAlphaNum)
	dataSource := helper.InterfaceDataSource("test", fabricName, cfg.ND.Switches[0], "ethernet")

	runInterfaceDataSourceAcceptance(t, "invalid_fabric_name", cfg, regexp.MustCompile(`Error Reading Interfaces`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func TestAccInterfaceDataSourceMissingInterfaceType(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", cfg.ND.Fabric, cfg.ND.Switches[0], "")
	dataSource.IncludeInterfaceType = false

	runInterfaceDataSourceAcceptance(t, "missing_interface_type", cfg, regexp.MustCompile(`(?i)interface_type.*required`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func TestAccInterfaceDataSourceInvalidInterfaceType(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", cfg.ND.Fabric, cfg.ND.Switches[0], "invalidType")

	runInterfaceDataSourceAcceptance(t, "invalid_interface_type", cfg, regexp.MustCompile(`(?is)Invalid Interface Type.*not supported`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func TestAccInterfaceDataSourceMissingSwitchID(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", cfg.ND.Fabric, "", "ethernet")
	dataSource.IncludeSwitchID = false

	runInterfaceDataSourceAcceptance(t, "missing_switch_id", cfg, regexp.MustCompile(`(?i)switch_id.*required`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func TestAccInterfaceDataSourceInvalidSwitchID(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	switchID := "tf_missing_" + acctest.RandStringFromCharSet(12, acctest.CharSetAlphaNum)
	dataSource := helper.InterfaceDataSource("test", cfg.ND.Fabric, switchID, "ethernet")

	runInterfaceDataSourceAcceptance(t, "invalid_switch_id", cfg, regexp.MustCompile(`Error Reading Interfaces`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func TestAccInterfaceDataSourceEmptyFabricName(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", "", cfg.ND.Switches[0], "ethernet")

	runInterfaceDataSourceAcceptance(t, "empty_fabric_name", cfg, regexp.MustCompile(`Interface Filters Required`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func TestAccInterfaceDataSourceWhitespaceFabricName(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", " ", cfg.ND.Switches[0], "ethernet")

	runInterfaceDataSourceAcceptance(t, "whitespace_fabric_name", cfg, regexp.MustCompile(`Interface Filters Required`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func TestAccInterfaceDataSourceEmptySwitchID(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", cfg.ND.Fabric, "", "ethernet")

	runInterfaceDataSourceAcceptance(t, "empty_switch_id", cfg, regexp.MustCompile(`Interface Filters Required`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func TestAccInterfaceDataSourceWhitespaceSwitchID(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSource := helper.InterfaceDataSource("test", cfg.ND.Fabric, " ", "ethernet")

	runInterfaceDataSourceAcceptance(t, "whitespace_switch_id", cfg, regexp.MustCompile(`Interface Filters Required`), []*helper.InterfaceDataSourceTestData{dataSource})
}

func interfaceDataSourceTestbed(t *testing.T) *helper.Config {
	t.Helper()
	if os.Getenv("TF_ACC") == "" {
		t.Skip("Set TF_ACC to run acceptance tests")
	}

	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("Need nd.fabric and nd.switches[0] in the testbed config")
	}
	return cfg
}

func runInterfaceDataSourceAcceptance(t *testing.T, name string, cfg *helper.Config, expectedError *regexp.Regexp, dataSources []*helper.InterfaceDataSourceTestData, checks ...resource.TestCheckFunc) {
	t.Helper()
	resourceNames := make([]string, len(dataSources))
	for index, dataSource := range dataSources {
		resourceNames[index] = dataSource.RscName
	}
	providerConfig := map[string]string{
		"User":     cfg.ND.User,
		"Password": cfg.ND.Password,
		"Host":     cfg.ND.URL,
		"Insecure": fmt.Sprintf("%t", cfg.ND.Insecure == "true"),
		"RscName":  strings.Join(resourceNames, ","),
	}

	terraformConfig := new(string)
	helper.GetTFConfigWithSingleResource(
		"interface_datasource_"+name,
		providerConfig,
		toInterfaceDataSourceValues(dataSources),
		&terraformConfig,
	)

	step := resource.TestStep{
		Config:      *terraformConfig,
		ExpectError: expectedError,
		PreConfig:   func() { helper.LogStep(t, 1, "interface_datasource_"+name, *terraformConfig) },
	}
	if expectedError == nil {
		step.Check = resource.ComposeTestCheckFunc(checks...)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    []resource.TestStep{step},
	})
}

func toInterfaceDataSourceValues(dataSources []*helper.InterfaceDataSourceTestData) []interface{} {
	values := make([]interface{}, len(dataSources))
	for index, dataSource := range dataSources {
		values[index] = dataSource
	}
	return values
}
