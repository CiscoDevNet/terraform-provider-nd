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
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// ---------------------------------------------------------------------------
// Helpers
//
// The acceptance tests below run against the ND in the testbed yaml
// (nd.fabric, nd.switches[0]). They never deploy (deploy = false), so every
// change is only staged in ND and nothing is pushed to the switch.
//
// Each test uses its own port-channel name and member ports (Ethernet1/55 -
// 1/64, which the ethernet acceptance tests do not touch) so a failed run does
// not collide with another test.
// ---------------------------------------------------------------------------

// pcDeploy is false for every port-channel test: changes are staged in ND only.
const pcDeploy = false

func loadPCTestctx(t *testing.T) *ieTestctx {
	t.Helper()
	ctx := loadIETestctx(t)
	ctx.configMap["RscType"] = "nd_interface_port_channel"
	return ctx
}

func pcRn(name string) string { return "nd_interface_port_channel." + name }

func pcConfigForStep(t *testing.T, stepCount *int, cfg map[string]string, model *resource_interface_common.NDFCInterfaceCommonModel) string {
	t.Helper()
	return helper.InterfacePortChannelConfigForStep(t.Name(), stepCount, cfg, model)
}

// pcInlineConfig returns raw HCL for an nd_interface_port_channel resource.
func pcInlineConfig(cfg map[string]string, rscName, body string) string {
	return fmt.Sprintf(`provider "nd" {
  username = "%s"
  password = "%s"
  url      = "%s"
  insecure = %s
}

resource "nd_interface_port_channel" "%s" {
%s
}
`, cfg["User"], cfg["Password"], cfg["Host"], cfg["Insecure"], rscName, body)
}

// pcTrunk is a baseline trunkPoHost entry.
func pcTrunk(description string, members ...string) helper.InterfacePortChannelEntry {
	return helper.InterfacePortChannelEntry{
		Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkPoHost",
		MemberInterfaces: members,
		AdminState:       boolP(true), Description: description,
		AllowedVlans: "none", Mtu: "jumbo", Speed: "auto",
		PortChannelMode: "active", BpduGuard: "enable", BpduFilter: "default",
		Cdp: boolP(true), PortTypeEdgeTrunk: boolP(true),
		LacpRate: "normal", LacpPortPriority: int64P(32768),
		LacpSuspend: boolP(false), CopyDescription: boolP(false),
	}
}

// pcAccess is a baseline accessPoHost entry.
func pcAccess(description string, vlan int64, members ...string) helper.InterfacePortChannelEntry {
	return helper.InterfacePortChannelEntry{
		Mode: "access", NetworkOsType: "nx-os", PolicyType: "accessPoHost",
		MemberInterfaces: members,
		AdminState:       boolP(true), Description: description,
		AccessVlan: int64P(vlan), Mtu: "jumbo", PortChannelMode: "active",
		BpduGuard: "enable", Cdp: boolP(true), PortTypeEdgeTrunk: boolP(true),
	}
}

// ---------------------------------------------------------------------------
// 1. TestAccInterfacePortChannel_BasicTrunk
//    Create, idempotence, update in place, update members, idempotence.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_BasicTrunk(t *testing.T) {
	ctx := loadPCTestctx(t)
	ctx.configMap["RscName"] = "basic"
	rn := pcRn("basic")

	stepCount := 0
	model := new(resource_interface_common.NDFCInterfaceCommonModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Step 1: create a trunk port-channel with two members.
			{
				Config: func() string {
					helper.GenerateInterfacePortChannelObject(&model, ctx.fabricName, ctx.switchId, pcDeploy,
						map[string]helper.InterfacePortChannelEntry{
							"port-channel601": pcTrunk("pc basic create", "eth1/55", "eth1/56"),
						})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					append(
						InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty()),
						resource.TestCheckResourceAttrSet(rn, "interfaces.port-channel601.port_channel_id"),
					)...,
				),
			},
			// Step 2: idempotence, a re-plan must be empty.
			{
				Config:             pcConfigForStep(t, &stepCount, ctx.configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			// Step 3: update in place: description, allowed_vlans, lacp_rate, admin_state.
			{
				Config: func() string {
					helper.ModifyInterfacePortChannelObject(&model, map[string]interface{}{
						"port-channel601.description":   "pc basic updated",
						"port-channel601.allowed_vlans": "100-200",
						"port-channel601.lacp_rate":     "fast",
						"port-channel601.admin_state":   false,
					})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty())...,
				),
			},
			// Step 4: add a member port.
			{
				Config: func() string {
					helper.ModifyInterfacePortChannelObject(&model, map[string]interface{}{
						"port-channel601.member_interfaces": []string{"eth1/55", "eth1/56", "eth1/57"},
					})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty())...,
				),
			},
			// Step 5: idempotence after the updates.
			{
				Config:             pcConfigForStep(t, &stepCount, ctx.configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 2. TestAccInterfacePortChannel_AccessPoHost
//    accessPoHost policy: access_vlan create and update.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_AccessPoHost(t *testing.T) {
	ctx := loadPCTestctx(t)
	ctx.configMap["RscName"] = "access"
	rn := pcRn("access")

	stepCount := 0
	model := new(resource_interface_common.NDFCInterfaceCommonModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfacePortChannelObject(&model, ctx.fabricName, ctx.switchId, pcDeploy,
						map[string]helper.InterfacePortChannelEntry{
							"port-channel602": pcAccess("pc access", 100, "eth1/58"),
						})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty())...,
				),
			},
			{
				Config:             pcConfigForStep(t, &stepCount, ctx.configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					helper.ModifyInterfacePortChannelObject(&model, map[string]interface{}{
						"port-channel602.access_vlan": 101,
					})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty())...,
				),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 3. TestAccInterfacePortChannel_L3Po
//    l3Po policy (mode routed): numeric mtu, ip + prefix, update of ip.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_L3Po(t *testing.T) {
	ctx := loadPCTestctx(t)
	ctx.configMap["RscName"] = "l3"
	rn := pcRn("l3")

	stepCount := 0
	model := new(resource_interface_common.NDFCInterfaceCommonModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfacePortChannelObject(&model, ctx.fabricName, ctx.switchId, pcDeploy,
						map[string]helper.InterfacePortChannelEntry{
							"port-channel603": {
								Mode: "routed", NetworkOsType: "nx-os", PolicyType: "l3Po",
								MemberInterfaces: []string{"eth1/59"},
								AdminState:       boolP(true), Description: "pc routed",
								Ip: "10.60.3.1", Prefix: "30", Mtu: "9216",
								PortChannelMode: "active",
							},
						})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty())...,
				),
			},
			{
				Config:             pcConfigForStep(t, &stepCount, ctx.configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					helper.ModifyInterfacePortChannelObject(&model, map[string]interface{}{
						"port-channel603.ip": "10.60.3.5",
					})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty())...,
				),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 4. TestAccInterfacePortChannel_BulkAddDelete
//    Several port-channels in one resource: add one, then remove one.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_BulkAddDelete(t *testing.T) {
	ctx := loadPCTestctx(t)
	ctx.configMap["RscName"] = "bulk"
	rn := pcRn("bulk")

	stepCount := 0
	model := new(resource_interface_common.NDFCInterfaceCommonModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Step 1: create two.
			{
				Config: func() string {
					helper.GenerateInterfacePortChannelObject(&model, ctx.fabricName, ctx.switchId, pcDeploy,
						map[string]helper.InterfacePortChannelEntry{
							"port-channel604": pcTrunk("pc bulk 604", "eth1/60"),
							"port-channel605": pcTrunk("pc bulk 605", "eth1/61"),
						})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty())...,
				),
			},
			// Step 2: add a third.
			{
				Config: func() string {
					helper.AddInterfacePortChannel(&model, "port-channel606", pcTrunk("pc bulk 606", "eth1/62"))
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty())...,
				),
			},
			// Step 3: remove the first; it must disappear from state.
			{
				Config: func() string {
					helper.RemoveInterface(&model, "port-channel604")
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					append(
						InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty()),
						resource.TestCheckNoResourceAttr(rn, "interfaces.port-channel604.policy_type"),
					)...,
				),
			},
			// Step 4: idempotence.
			{
				Config:             pcConfigForStep(t, &stepCount, ctx.configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 5. TestAccInterfacePortChannel_ReplaceMode
//    Changing mode / policy_type is an identity change: the provider deletes
//    and re-creates the port-channel.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_ReplaceMode(t *testing.T) {
	ctx := loadPCTestctx(t)
	ctx.configMap["RscName"] = "replace"
	rn := pcRn("replace")

	stepCount := 0
	model := new(resource_interface_common.NDFCInterfaceCommonModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfacePortChannelObject(&model, ctx.fabricName, ctx.switchId, pcDeploy,
						map[string]helper.InterfacePortChannelEntry{
							"port-channel607": pcTrunk("pc replace trunk", "eth1/63"),
						})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty())...,
				),
			},
			// trunk -> access: replace the entry with an accessPoHost one.
			{
				Config: func() string {
					helper.AddInterfacePortChannel(&model, "port-channel607", pcAccess("pc replace access", 100, "eth1/63"))
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					append(
						InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty()),
						resource.TestCheckResourceAttr(rn, "interfaces.port-channel607.policy_type", "accessPoHost"),
						resource.TestCheckResourceAttr(rn, "interfaces.port-channel607.mode", "access"),
					)...,
				),
			},
			{
				Config:             pcConfigForStep(t, &stepCount, ctx.configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 6. TestAccInterfacePortChannel_Import
//    Import by <fabric>/<switch>/<port-channel name>.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_Import(t *testing.T) {
	ctx := loadPCTestctx(t)
	ctx.configMap["RscName"] = "imp"
	rn := pcRn("imp")

	stepCount := 0
	model := new(resource_interface_common.NDFCInterfaceCommonModel)
	importId := fmt.Sprintf("%s/%s/port-channel608", ctx.fabricName, ctx.switchId)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfacePortChannelObject(&model, ctx.fabricName, ctx.switchId, pcDeploy,
						map[string]helper.InterfacePortChannelEntry{
							"port-channel608": pcTrunk("pc import", "eth1/64"),
						})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
			},
			{
				ResourceName:      rn,
				ImportState:       true,
				ImportStateId:     importId,
				ImportStateVerify: false, // deploy and some computed fields may differ
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "fabric_name", ctx.fabricName),
					resource.TestCheckResourceAttr(rn, "interfaces.port-channel608.policy_type", "trunkPoHost"),
					resource.TestCheckResourceAttr(rn, "interfaces.port-channel608.member_interfaces.#", "1"),
				),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 7. TestAccInterfacePortChannel_OptionalFieldsAndDefaults
//    Minimal config: ND-supplied defaults must land in state without drift.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_OptionalFieldsAndDefaults(t *testing.T) {
	ctx := loadPCTestctx(t)
	ctx.configMap["RscName"] = "defaults"
	rn := pcRn("defaults")

	stepCount := 0
	model := new(resource_interface_common.NDFCInterfaceCommonModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfacePortChannelObject(&model, ctx.fabricName, ctx.switchId, pcDeploy,
						map[string]helper.InterfacePortChannelEntry{
							"port-channel609": {
								Mode: "trunk", NetworkOsType: "nx-os", PolicyType: "trunkPoHost",
								MemberInterfaces: []string{"eth1/55"},
								// ND has no default for allowedVlans on trunkPoHost; omitting it fails
								// with "Validation failed for following fields: [allowedVlans]".
								AllowedVlans: "none",
							},
						})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					append(
						InterfacePortChannelModelHelperStateCheck(rn, *model, path.Empty()),
						resource.TestCheckResourceAttrSet(rn, "interfaces.port-channel609.port_channel_id"),
						resource.TestCheckResourceAttrSet(rn, "interfaces.port-channel609.lacp_rate"),
						// lacp_port_priority is not asserted: ND does not echo it back when it was not
						// sent, even though the template lists a default of 32768.
					)...,
				),
			},
			{
				Config:             pcConfigForStep(t, &stepCount, ctx.configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 8. TestAccInterfacePortChannel_NDReturnsError
//    A value ND rejects (VLAN 5000 > 4094) must surface as an error.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_NDReturnsError(t *testing.T) {
	ctx := loadPCTestctx(t)
	ctx.configMap["RscName"] = "nderr"

	stepCount := 0
	model := new(resource_interface_common.NDFCInterfaceCommonModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfacePortChannelObject(&model, ctx.fabricName, ctx.switchId, pcDeploy,
						map[string]helper.InterfacePortChannelEntry{
							"port-channel610": pcAccess("pc nd error", 5000, "eth1/56"),
						})
					return pcConfigForStep(t, &stepCount, ctx.configMap, model)
				}(),
				ExpectError: regexp.MustCompile(`(?i)error|failed|invalid`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 9. TestAccInterfacePortChannel_PerEntrySwitchId
//    switch_id on each entry instead of at the resource level.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_PerEntrySwitchId(t *testing.T) {
	ctx := loadPCTestctx(t)

	config := pcInlineConfig(ctx.configMap, "perentry", fmt.Sprintf(`
  fabric_name = %q
  deploy      = false
  interfaces = {
    "port-channel611" = {
      switch_id         = %q
      mode              = "trunk"
      network_os_type   = "nx-os"
      policy_type       = "trunkPoHost"
      member_interfaces = ["eth1/57"]
      allowed_vlans     = "none"
      admin_state       = true
    }
  }`, ctx.fabricName, ctx.switchId))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(pcRn("perentry"), "interfaces.port-channel611.switch_id", ctx.switchId),
					resource.TestCheckResourceAttr(pcRn("perentry"), "interfaces.port-channel611.policy_type", "trunkPoHost"),
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

// ---------------------------------------------------------------------------
// 10. TestAccInterfacePortChannel_ClearMembers
//     member_interfaces is the complete member list: a list replaces the members,
//     [] removes all of them, and a port-channel can be created with []. A monitorPo entry
//     (no members) keeps member_interfaces null.
// ---------------------------------------------------------------------------

func TestAccInterfacePortChannel_ClearMembers(t *testing.T) {
	ctx := loadPCTestctx(t)
	rn := pcRn("clear")

	// entry renders one trunk port-channel with the given member_interfaces HCL value.
	entry := func(name, description, members string) string {
		return fmt.Sprintf(`
    %q = {
      mode              = "trunk"
      network_os_type   = "nx-os"
      policy_type       = "trunkPoHost"
      description       = %q
      allowed_vlans     = "none"
      admin_state       = true
      member_interfaces = %s
    }`, name, description, members)
	}
	config := func(entries ...string) string {
		return pcInlineConfig(ctx.configMap, "clear", fmt.Sprintf(`
  fabric_name = %q
  switch_id   = %q
  deploy      = false
  interfaces = {%s
  }`, ctx.fabricName, ctx.switchId, strings.Join(entries, "")))
	}

	// monitorPo takes no members: member_interfaces is not set and must stay null in state.
	monitor := `
    "port-channel614" = {
      mode            = "unmanaged"
      network_os_type = "nx-os"
      policy_type     = "monitorPo"
    }`

	withMembers := config(entry("port-channel612", "clear members", `["eth1/55", "eth1/56"]`), monitor)
	cleared := config(
		entry("port-channel612", "clear members", `[]`),
		entry("port-channel613", "created empty", `[]`),
		monitor,
	)
	readded := config(
		entry("port-channel612", "clear members", `["eth1/55"]`),
		entry("port-channel613", "created empty", `[]`),
		monitor,
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "port_channel") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Step 1: create with two members.
			{
				Config: withMembers,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "interfaces.port-channel612.member_interfaces.#", "2"),
					resource.TestCheckTypeSetElemAttr(rn, "interfaces.port-channel612.member_interfaces.*", "eth1/55"),
					resource.TestCheckTypeSetElemAttr(rn, "interfaces.port-channel612.member_interfaces.*", "eth1/56"),
					resource.TestCheckNoResourceAttr(rn, "interfaces.port-channel614.member_interfaces.#"),
				),
			},
			// Step 2: [] removes all members of port-channel612, and port-channel613 is created with [].
			{
				Config: cleared,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "interfaces.port-channel612.member_interfaces.#", "0"),
					resource.TestCheckResourceAttr(rn, "interfaces.port-channel613.member_interfaces.#", "0"),
					resource.TestCheckNoResourceAttr(rn, "interfaces.port-channel614.member_interfaces.#"),
				),
			},
			// Step 3: idempotence, an empty list must not produce a diff.
			{Config: cleared, PlanOnly: true, ExpectNonEmptyPlan: false},
			// Step 4: add a member back to the empty port-channel.
			{
				Config: readded,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "interfaces.port-channel612.member_interfaces.#", "1"),
					resource.TestCheckTypeSetElemAttr(rn, "interfaces.port-channel612.member_interfaces.*", "eth1/55"),
					resource.TestCheckResourceAttr(rn, "interfaces.port-channel613.member_interfaces.#", "0"),
				),
			},
			// Step 5: idempotence.
			{Config: readded, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

// ---------------------------------------------------------------------------
// Plan-time validation (no ND connection)
//
// ValidateConfig runs before the provider is configured, so these cases need
// neither a testbed nor TF_ACC. They only need a terraform binary, and are
// skipped when none is available. Run with the regular unit tests:
//   go test ./internal/provider -run TestInterfacePortChannel_PlanTimeValidation
// ---------------------------------------------------------------------------

func TestInterfacePortChannel_PlanTimeValidation(t *testing.T) {
	if os.Getenv("TF_ACC_TERRAFORM_PATH") == "" {
		if _, err := exec.LookPath("terraform"); err != nil {
			t.Skip("terraform binary not found; skipping plan-time validation tests")
		}
	}

	provider := map[string]string{
		"User": "user", "Password": "pass", "Host": "https://127.0.0.1", "Insecure": "true",
	}

	// entry wraps one interface entry body in the common resource scaffolding.
	entry := func(name, body string) string {
		return fmt.Sprintf(`
  fabric_name = "fabric"
  switch_id   = "SERIAL001"
  interfaces = {
    %q = {
%s
    }
  }`, name, body)
	}
	trunk := `      mode            = "trunk"
      network_os_type = "nx-os"
      policy_type     = "trunkPoHost"
`

	cases := []struct {
		name   string
		body   string
		expect string
	}{
		{"bad_interface_name", entry("portchannel1", trunk), `Invalid port-channel name`},
		{"unsupported_mode", entry("port-channel900", `      mode = "foo"
      network_os_type = "nx-os"
      policy_type = "trunkPoHost"`), `Unsupported port-channel mode`},
		{"unsupported_os", entry("port-channel900", `      mode = "trunk"
      network_os_type = "ios-xe"
      policy_type = "trunkPoHost"`), `Unsupported \(mode, network_os_type\) combination`},
		{"policy_does_not_match_mode", entry("port-channel900", `      mode = "trunk"
      network_os_type = "nx-os"
      policy_type = "accessPoHost"`), `policy_type is not valid for the chosen`},
		{"attribute_not_valid_for_policy", entry("port-channel900", trunk+`      access_vlan = 100`), `Attribute not valid for this policy_type`},
		{"userdefined_without_template", entry("port-channel900", `      mode = "trunk"
      network_os_type = "nx-os"
      policy_type = "userDefined"`), `template_name is required for policy_type=userDefined`},
		{"template_on_builtin_policy", entry("port-channel900", trunk+`      template_name = "custom"`), `template_name is only valid for policy_type=userDefined`},
		{"switch_id_at_both_levels", entry("port-channel900", trunk+`      switch_id = "SERIAL001"`), `mutually exclusive`},
		{"switch_id_missing", `
  fabric_name = "fabric"
  interfaces = {
    "port-channel900" = {
` + trunk + `
    }
  }`, `switch_id is required`},
		{"netflow_without_monitor", entry("port-channel900", trunk+`      netflow = true`), `netflow_monitor is required when netflow is true`},
		{"qos_policy_with_qos_false", entry("port-channel900", trunk+`      qos = false
      qos_policy = "QOSP"`), `qos_policy requires qos = true`},
		{"storm_control_level_and_pps", entry("port-channel900", trunk+`      storm_control_broadcast_level = 10
      storm_control_broadcast_level_pps = 1000`), `Conflicting storm control levels`},
		{"trunk_without_allowed_vlans", entry("port-channel900", trunk+`      member_interfaces = ["eth1/55"]`),
			`allowed_vlans is required for trunkPoHost`},
		{"vlan_mapping_without_entries", entry("port-channel900", trunk+`      allowed_vlans = "none"
      vlan_mapping = true`), `vlan_mapping_entries is required when vlan_mapping is true`},
		{"pvlan_without_mode", entry("port-channel900", `      mode = "pvlan"
      network_os_type = "nx-os"
      policy_type = "pvlanPoHost"`), `pvlan_mode is required for pvlanPoHost`},
		{"pvlan_invalid_mode", entry("port-channel900", `      mode = "pvlan"
      network_os_type = "nx-os"
      policy_type = "pvlanPoHost"
      pvlan_mode = "bogus"`), `Invalid pvlan_mode`},
		{"pvlan_mapping_list_on_host", entry("port-channel900", `      mode = "pvlan"
      network_os_type = "nx-os"
      policy_type = "pvlanPoHost"
      pvlan_mode = "host"
      mapping_list = [{ p_vlan = 100, s_vlan = 101 }]`), `mapping_list not valid for this pvlan_mode`},
		{"l3_ip_without_prefix", entry("port-channel900", `      mode = "routed"
      network_os_type = "nx-os"
      policy_type = "l3Po"
      ip = "10.50.0.1"`), `prefix is required when ip is set`},
		{"l3_ipv6_without_prefix", entry("port-channel900", `      mode = "routed"
      network_os_type = "nx-os"
      policy_type = "l3Po"
      ipv6 = "fd00::1"`), `ipv6_prefix is required when ipv6 is set`},
		{"l3_with_l2_only_attribute", entry("port-channel900", `      mode = "routed"
      network_os_type = "nx-os"
      policy_type = "l3Po"
      lacp_rate = "fast"`), `Attribute not valid for this policy_type`},
		{"monitor_po_with_members", entry("port-channel900", `      mode = "unmanaged"
      network_os_type = "nx-os"
      policy_type = "monitorPo"
      member_interfaces = ["eth1/40"]`), `Attribute not valid for this policy_type`},
		{"trunk_without_member_interfaces", entry("port-channel900", trunk), `member_interfaces is required for this policy_type`},
		{"l3_without_member_interfaces", entry("port-channel900", `      mode = "routed"
      network_os_type = "nx-os"
      policy_type = "l3Po"`), `member_interfaces is required for this policy_type`},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config:      pcInlineConfig(provider, "val", tc.body),
						PlanOnly:    true,
						ExpectError: regexp.MustCompile(`(?s)` + tc.expect),
					},
				},
			})
		})
	}
}

// member_interfaces is only required for policy types that take members; monitorPo and
// userDefined must pass validation without it, and [] is a valid value. Creating a resource
// needs no ND access at plan time, so the plan succeeds offline (it is non-empty: three creates).
func TestInterfacePortChannel_PlanTimeValidationAccepted(t *testing.T) {
	if os.Getenv("TF_ACC_TERRAFORM_PATH") == "" {
		if _, err := exec.LookPath("terraform"); err != nil {
			t.Skip("terraform binary not found; skipping plan-time validation tests")
		}
	}

	provider := map[string]string{
		"User": "user", "Password": "pass", "Host": "https://127.0.0.1", "Insecure": "true",
	}
	entry := func(body string) string {
		return fmt.Sprintf(`
  fabric_name = "fabric"
  switch_id   = "SERIAL001"
  interfaces = {
    "port-channel900" = {
%s
    }
  }`, body)
	}

	cases := []struct {
		name string
		body string
	}{
		{"monitor_po_without_members", entry(`      mode = "unmanaged"
      network_os_type = "nx-os"
      policy_type = "monitorPo"`)},
		{"user_defined_without_members", entry(`      mode = "trunk"
      network_os_type = "nx-os"
      policy_type = "userDefined"
      template_name = "my_template"`)},
		{"trunk_with_empty_members", entry(`      mode = "trunk"
      network_os_type = "nx-os"
      policy_type = "trunkPoHost"
      allowed_vlans = "none"
      member_interfaces = []`)},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config:             pcInlineConfig(provider, "val", tc.body),
						PlanOnly:           true,
						ExpectNonEmptyPlan: true,
					},
				},
			})
		})
	}
}
