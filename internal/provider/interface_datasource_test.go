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
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = %q
  switch_id      = %q
  interface_type = "ethernet"
}`, cfg.ND.Fabric, cfg.ND.Switches[0]))

	runInterfaceDataSourceAcceptance(t, "valid_single_type", terraformConfig, nil,
		resource.TestCheckResourceAttr("data.nd_interface.test", "interface_type", "ethernet"),
	)
}

func TestAccInterfaceDataSourceValidAllTypes(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	dataSourceBlocks := make([]string, 0, len(interfaceDataSourceTypes))
	checks := make([]resource.TestCheckFunc, 0, len(interfaceDataSourceTypes))
	for _, interfaceType := range interfaceDataSourceTypes {
		name := "by_" + strings.ToLower(interfaceType)
		dataSourceBlocks = append(dataSourceBlocks, fmt.Sprintf(`data "nd_interface" "%s" {
  fabric_name    = %q
  switch_id      = %q
  interface_type = %q
}`, name, cfg.ND.Fabric, cfg.ND.Switches[0], interfaceType))
		address := "data.nd_interface." + name
		checks = append(checks, resource.TestCheckResourceAttr(address, "interface_type", interfaceType))
	}
	terraformConfig := interfaceDataSourceConfig(cfg, strings.Join(dataSourceBlocks, "\n\n"))

	runInterfaceDataSourceAcceptance(t, "valid_all_types", terraformConfig, nil, checks...)
}

func TestAccInterfaceDataSourceMissingInterfaceNamesReturnsAll(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = %q
  switch_id      = %q
  interface_type = "ethernet"
}`, cfg.ND.Fabric, cfg.ND.Switches[0]))

	runInterfaceDataSourceAcceptance(t, "missing_optional_interface_names", terraformConfig, nil,
		resource.TestCheckResourceAttr("data.nd_interface.test", "interface_type", "ethernet"),
	)
}

func TestAccInterfaceDataSourceMissingFabricName(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  switch_id      = %q
  interface_type = "ethernet"
}`, cfg.ND.Switches[0]))

	runInterfaceDataSourceAcceptance(t, "missing_fabric_name", terraformConfig, regexp.MustCompile(`(?i)fabric_name.*required`))
}

func TestAccInterfaceDataSourceInvalidFabricName(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	fabricName := "tf_missing_" + acctest.RandStringFromCharSet(12, acctest.CharSetAlphaNum)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = %q
  switch_id      = %q
  interface_type = "ethernet"
}`, fabricName, cfg.ND.Switches[0]))

	runInterfaceDataSourceAcceptance(t, "invalid_fabric_name", terraformConfig, regexp.MustCompile(`Error Reading Interfaces`))
}

func TestAccInterfaceDataSourceMissingInterfaceType(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name = %q
  switch_id   = %q
}`, cfg.ND.Fabric, cfg.ND.Switches[0]))

	runInterfaceDataSourceAcceptance(t, "missing_interface_type", terraformConfig, regexp.MustCompile(`(?i)interface_type.*required`))
}

func TestAccInterfaceDataSourceInvalidInterfaceType(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = %q
  switch_id      = %q
  interface_type = "invalidType"
}`, cfg.ND.Fabric, cfg.ND.Switches[0]))

	runInterfaceDataSourceAcceptance(t, "invalid_interface_type", terraformConfig, regexp.MustCompile(`(?is)Invalid Interface Type.*not supported`))
}

func TestAccInterfaceDataSourceMissingSwitchID(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = %q
  interface_type = "ethernet"
}`, cfg.ND.Fabric))

	runInterfaceDataSourceAcceptance(t, "missing_switch_id", terraformConfig, regexp.MustCompile(`(?i)switch_id.*required`))
}

func TestAccInterfaceDataSourceInvalidSwitchID(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	switchID := "tf_missing_" + acctest.RandStringFromCharSet(12, acctest.CharSetAlphaNum)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = %q
  switch_id      = %q
  interface_type = "ethernet"
}`, cfg.ND.Fabric, switchID))

	runInterfaceDataSourceAcceptance(t, "invalid_switch_id", terraformConfig, regexp.MustCompile(`Error Reading Interfaces`))
}

func TestAccInterfaceDataSourceEmptyFabricName(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = ""
  switch_id      = %q
  interface_type = "ethernet"
}`, cfg.ND.Switches[0]))

	runInterfaceDataSourceAcceptance(t, "empty_fabric_name", terraformConfig, regexp.MustCompile(`Interface Filters Required`))
}

func TestAccInterfaceDataSourceWhitespaceFabricName(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = " "
  switch_id      = %q
  interface_type = "ethernet"
}`, cfg.ND.Switches[0]))

	runInterfaceDataSourceAcceptance(t, "whitespace_fabric_name", terraformConfig, regexp.MustCompile(`Interface Filters Required`))
}

func TestAccInterfaceDataSourceEmptySwitchID(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = %q
  switch_id      = ""
  interface_type = "ethernet"
}`, cfg.ND.Fabric))

	runInterfaceDataSourceAcceptance(t, "empty_switch_id", terraformConfig, regexp.MustCompile(`Interface Filters Required`))
}

func TestAccInterfaceDataSourceWhitespaceSwitchID(t *testing.T) {
	cfg := interfaceDataSourceTestbed(t)
	terraformConfig := interfaceDataSourceConfig(cfg, fmt.Sprintf(`data "nd_interface" "test" {
  fabric_name    = %q
  switch_id      = " "
  interface_type = "ethernet"
}`, cfg.ND.Fabric))

	runInterfaceDataSourceAcceptance(t, "whitespace_switch_id", terraformConfig, regexp.MustCompile(`Interface Filters Required`))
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

func interfaceDataSourceConfig(cfg *helper.Config, dataSourceBlock string) string {
	return fmt.Sprintf(`variable "nd_url" {
	type = string
}

variable "nd_username" {
	type = string
}

variable "nd_password" {
	type      = string
	sensitive = true
}

provider "nd" {
	url      = var.nd_url
	username = var.nd_username
	password = var.nd_password
	insecure = %t
	domain   = "local"
}

%s
`, cfg.ND.Insecure == "true", dataSourceBlock)
}

func runInterfaceDataSourceAcceptance(t *testing.T, name, terraformConfig string, expectedError *regexp.Regexp, checks ...resource.TestCheckFunc) {
	t.Helper()
	cfg := helper.GetConfig("global")
	t.Setenv("TF_VAR_nd_url", cfg.ND.URL)
	t.Setenv("TF_VAR_nd_username", cfg.ND.User)
	t.Setenv("TF_VAR_nd_password", cfg.ND.Password)

	snapshotPath := helper.SnapshotPath("interface_datasource_" + name)
	if err := os.MkdirAll(filepath.Dir(snapshotPath), 0755); err != nil {
		t.Fatalf("create Terraform snapshot directory: %v", err)
	}
	if err := os.WriteFile(snapshotPath, []byte(terraformConfig), 0600); err != nil {
		t.Fatalf("write Terraform config snapshot: %v", err)
	}
	t.Logf("Terraform config saved to %s", snapshotPath)

	step := resource.TestStep{
		Config:      terraformConfig,
		ExpectError: expectedError,
		PreConfig:   func() { helper.LogStep(t, 1, "interface_datasource_"+name, terraformConfig) },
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
