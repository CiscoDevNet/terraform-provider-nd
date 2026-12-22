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
	"testing"
	"time"

	"terraform-provider-nd/internal/manage/resource_interface_common"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	nd "github.com/netascode/go-nd"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// userDefinedLoopbackTemplate is a user-defined copy of int_loopback that
// exists on the lab ND. ND reports interfaces created from it with
// policyType=userDefined.
const userDefinedLoopbackTemplate = "tfatloopbackud"

type lbTestctx struct {
	configMap  map[string]string
	fabricName string
	switchId   string
	switchIP   string
	switch2    string
}

func loadLBTestctx(t *testing.T, rscName string) *lbTestctx {
	t.Helper()
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || len(cfg.ND.Switches) == 0 {
		t.Skip("testbed yaml lacks nd.fabric or nd.switches[0]; skipping")
	}
	ctx := &lbTestctx{
		configMap: map[string]string{
			"RscType":  "nd_interface_loopback",
			"RscName":  rscName,
			"User":     cfg.ND.User,
			"Password": cfg.ND.Password,
			"Host":     cfg.ND.URL,
			"Insecure": cfg.ND.Insecure,
		},
		fabricName: cfg.ND.Fabric,
		switchId:   cfg.ND.Switches[0],
	}
	if len(cfg.ND.SwitchIP) > 0 {
		ctx.switchIP = cfg.ND.SwitchIP[0]
	}
	if len(cfg.ND.Switches) > 1 {
		ctx.switch2 = cfg.ND.Switches[1]
	}
	return ctx
}

func lbConfig(t *testing.T, stepCount *int, ctx *lbTestctx, model *resource_interface_common.NDFCInterfaceCommonModel) string {
	t.Helper()
	return helper.InterfaceLoopbackConfigForStep(t.Name(), stepCount, ctx.configMap, model)
}

func lbAddr(name string) string { return "nd_interface_loopback." + name }

func lbCheck(name string, model *resource_interface_common.NDFCInterfaceCommonModel) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(InterfaceLoopbackModelHelperStateCheck(lbAddr(name), *model, path.Empty())...)
}

// lbInlineConfig renders a raw resource block for plan-time validation
// errors, where the model cannot represent the invalid configuration.
func lbInlineConfig(ctx *lbTestctx, body string) string {
	return fmt.Sprintf(`provider "nd" {
  username = "%s"
  password = "%s"
  url      = "%s"
  insecure = %s
}

resource "nd_interface_loopback" "invalid" {
  fabric_name = "%s"
%s
}
`, ctx.configMap["User"], ctx.configMap["Password"], ctx.configMap["Host"], ctx.configMap["Insecure"], ctx.fabricName, body)
}

func lbClient(t *testing.T) *nd.Client {
	t.Helper()
	cfg := helper.GetConfig("global")
	c, err := nd.NewClient(cfg.ND.URL, "/api/v1", cfg.ND.User, cfg.ND.Password, "", cfg.ND.Insecure == "true", nd.MaxRetries(3))
	if err != nil {
		t.Fatalf("ND client: %v", err)
	}
	return &c
}

// lbDeleteOutOfBand removes interfaces directly on ND, bypassing Terraform.
func lbDeleteOutOfBand(t *testing.T, ctx *lbTestctx, names ...string) {
	t.Helper()
	body := `{"interfaces":[`
	for i, n := range names {
		if i > 0 {
			body += ","
		}
		body += fmt.Sprintf(`{"interfaceName":%q,"switchId":%q}`, n, ctx.switchId)
	}
	body += "]}"
	if _, err := lbClient(t).Post(fmt.Sprintf("/manage/fabrics/%s/interfaceActions/remove", ctx.fabricName), body); err != nil {
		t.Fatalf("out-of-band delete: %v", err)
	}
}

// lbCheckDestroyed verifies ND no longer has the interfaces after destroy.
// The delete deploy is asynchronous, so poll for up to two minutes.
func lbCheckDestroyed(t *testing.T, ctx *lbTestctx, names ...string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		c := lbClient(t)
		for _, n := range names {
			url := fmt.Sprintf("/manage/fabrics/%s/switches/%s/interfaces/%s", ctx.fabricName, ctx.switchId, n)
			gone := false
			for i := 0; i < 24 && !gone; i++ {
				if _, err := c.Get(url); err != nil {
					gone = true
				} else {
					time.Sleep(5 * time.Second)
				}
			}
			if !gone {
				return fmt.Errorf("interface %s still exists on ND after destroy", n)
			}
		}
		return nil
	}
}

// lbIosXeSwitch returns the IOS-XE switch serial/IP from ND_TEST_IOSXE_SWITCH,
// skipping the test when the testbed has none (the ND 156 lab is NX-OS only;
// IOS-XE wire formats are covered by unit round-trip tests).
func lbIosXeSwitch(t *testing.T) string {
	t.Helper()
	sw := os.Getenv("ND_TEST_IOSXE_SWITCH")
	if sw == "" {
		t.Skip("set ND_TEST_IOSXE_SWITCH to an IOS-XE switch in nd.fabric to run IOS-XE loopback tests")
	}
	return sw
}

// ---------------------------------------------------------------------------
// 1. Basic nx-os loopback: create + deploy, idempotence, update, idempotence.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_BasicNxos(t *testing.T) {
	ctx := loadLBTestctx(t, "basic")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             lbCheckDestroyed(t, ctx, "loopback100"),
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, true,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback100": {NetworkOsType: "nx-os", PolicyType: "loopback", AdminState: boolP(true),
								Ip: "10.100.0.1", Description: "tf basic", RouteMapTag: int64P(12345)},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: resource.ComposeTestCheckFunc(lbCheck("basic", m),
					resource.TestCheckResourceAttr(lbAddr("basic"), "id", fmt.Sprintf("%s/%s/loopback100", ctx.fabricName, ctx.switchId)),
					// ipfm-only defaults must not leak into a loopback-policy entry.
					resource.TestCheckNoResourceAttr(lbAddr("basic"), "interfaces.loopback100.advertise_loopback"),
					resource.TestCheckNoResourceAttr(lbAddr("basic"), "interfaces.loopback100.is_service_reflect"),
					resource.TestCheckNoResourceAttr(lbAddr("basic"), "interfaces.loopback100.enable_pim")),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
			{
				Config: func() string {
					helper.ModifyInterfaceLoopbackObject(&m, map[string]interface{}{
						"loopback100.description":     "tf basic updated",
						"loopback100.route_map_tag":   54321,
						"loopback100.admin_state":     false,
						"loopback100.freeform_config": "ip pim sparse-mode",
					})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("basic", m),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
		},
	})
}

// ---------------------------------------------------------------------------
// 2. Optional field removal: description removed from config is cleared on ND.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_RemoveOptionalField(t *testing.T) {
	ctx := loadLBTestctx(t, "rmopt")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback101": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.101.0.1",
								Ipv6: "fd00::101", Description: "to be removed"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("rmopt", m),
			},
			{
				Config: func() string {
					helper.ModifyInterfaceLoopbackObject(&m, map[string]interface{}{
						"loopback101.description": "", "loopback101.ipv6": "",
					})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: resource.ComposeTestCheckFunc(lbCheck("rmopt", m),
					resource.TestCheckNoResourceAttr(lbAddr("rmopt"), "interfaces.loopback101.description"),
					resource.TestCheckNoResourceAttr(lbAddr("rmopt"), "interfaces.loopback101.ipv6")),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
		},
	})
}

// ---------------------------------------------------------------------------
// 3. ipfmLoopback: secondary_ip_list add/remove, routing_tag string wire
//    form, vrf_interface default injection, ND-defaulted booleans.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_IpfmSecondaryIpList(t *testing.T) {
	ctx := loadLBTestctx(t, "ipfm")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	addr := lbAddr("ipfm")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback102": {NetworkOsType: "nx-os", PolicyType: "ipfmLoopback", Ip: "10.102.0.1",
								RoutingTag: "100", SecondaryIpList: []resource_interface_common.NDFCSecondaryIpListValue{
									helper.SecondaryIP("10.102.1.1", 30), helper.SecondaryIP("10.102.0.9", 31)}},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: resource.ComposeTestCheckFunc(lbCheck("ipfm", m),
					resource.TestCheckResourceAttr(addr, "interfaces.loopback102.vrf_interface", "default"),
					resource.TestCheckResourceAttr(addr, "interfaces.loopback102.advertise_loopback", "true"),
					resource.TestCheckResourceAttr(addr, "interfaces.loopback102.is_service_reflect", "false"),
					resource.TestCheckResourceAttr(addr, "interfaces.loopback102.secondary_ip_list.#", "2"),
					// loopback-only route_map_tag (ND default 12345) must not appear on ipfm.
					resource.TestCheckNoResourceAttr(addr, "interfaces.loopback102.route_map_tag")),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
			{
				// Grow the list (plan list longer than state list).
				Config: func() string {
					helper.ModifyInterfaceLoopbackObject(&m, map[string]interface{}{
						"loopback102.secondary_ip_list": []resource_interface_common.NDFCSecondaryIpListValue{
							helper.SecondaryIP("10.102.1.1", 30), helper.SecondaryIP("10.102.0.9", 31), helper.SecondaryIP("10.102.2.1", 24)},
						"loopback102.is_service_reflect": true,
					})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: resource.ComposeTestCheckFunc(lbCheck("ipfm", m),
					resource.TestCheckResourceAttr(addr, "interfaces.loopback102.secondary_ip_list.#", "3")),
			},
			{
				// Shrink and reorder.
				Config: func() string {
					helper.ModifyInterfaceLoopbackObject(&m, map[string]interface{}{
						"loopback102.secondary_ip_list": []resource_interface_common.NDFCSecondaryIpListValue{
							helper.SecondaryIP("10.102.2.1", 24)},
					})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: resource.ComposeTestCheckFunc(lbCheck("ipfm", m),
					resource.TestCheckResourceAttr(addr, "interfaces.loopback102.secondary_ip_list.#", "1")),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
		},
	})
}

// ---------------------------------------------------------------------------
// 4. userDefined with a custom template.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_UserDefined(t *testing.T) {
	ctx := loadLBTestctx(t, "ud")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback103": {NetworkOsType: "nx-os", PolicyType: "userDefined",
								TemplateName:   userDefinedLoopbackTemplate,
								TemplateConfig: map[string]string{"IP": "10.103.0.1", "DESC": "tf userDefined"}},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: resource.ComposeTestCheckFunc(lbCheck("ud", m),
					resource.TestCheckResourceAttr(lbAddr("ud"), "interfaces.loopback103.template_config.%", "2")),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
			{
				Config: func() string {
					helper.ModifyInterfaceLoopbackObject(&m, map[string]interface{}{
						"loopback103.template_config": map[string]string{"IP": "10.103.0.1", "DESC": "tf userDefined v2"},
					})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("ud", m),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
		},
	})
}

// ---------------------------------------------------------------------------
// 5. Bulk: mixed policies on one switch (ND requires per-policy grouping),
//    then add + update + delete in one apply.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_BulkMixedOps(t *testing.T) {
	ctx := loadLBTestctx(t, "bulk")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             lbCheckDestroyed(t, ctx, "loopback110", "loopback111", "loopback112", "loopback113"),
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback110": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.110.0.1"},
							"loopback111": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.111.0.1", Description: "keep"},
							"loopback112": {NetworkOsType: "nx-os", PolicyType: "ipfmLoopback", Ip: "10.112.0.1", RoutingTag: "200"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("bulk", m),
			},
			{
				Config: func() string {
					helper.RemoveInterface(&m, "loopback110")
					helper.ModifyInterfaceLoopbackObject(&m, map[string]interface{}{"loopback111.description": "updated"})
					helper.AddLoopbackInterface(&m, "loopback113", helper.InterfaceLoopbackEntry{
						NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.113.0.1"})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: resource.ComposeTestCheckFunc(lbCheck("bulk", m),
					resource.TestCheckNoResourceAttr(lbAddr("bulk"), "interfaces.loopback110.policy_type")),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
		},
	})
}

// ---------------------------------------------------------------------------
// 6. Deploy lifecycle: create with deploy=false, then deploy only.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_DeployLifecycle(t *testing.T) {
	ctx := loadLBTestctx(t, "dep")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback104": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.104.0.1"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("dep", m),
			},
			{
				Config: func() string {
					helper.ModifyInterfaceLoopbackObject(&m, map[string]interface{}{"deploy": true})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("dep", m),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
		},
	})
}

// ---------------------------------------------------------------------------
// 7. Import single and multiple interfaces; verify against created state.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_Import(t *testing.T) {
	ctx := loadLBTestctx(t, "imp")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback105": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.105.0.1", Description: "imp a"},
							"loopback106": {NetworkOsType: "nx-os", PolicyType: "ipfmLoopback", Ip: "10.106.0.1", RoutingTag: "106"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("imp", m),
			},
			{
				ResourceName:      lbAddr("imp"),
				ImportState:       true,
				ImportStateId:     fmt.Sprintf("%s/%s/loopback106,loopback105", ctx.fabricName, ctx.switchId),
				ImportStateVerify: true,
				// id is recomputed (sorted) on the next read; import keeps the supplied id.
				ImportStateVerifyIgnore: []string{"id"},
			},
			{
				ResourceName:  lbAddr("imp"),
				ImportState:   true,
				ImportStateId: fmt.Sprintf("%s/%s", ctx.fabricName, ctx.switchId),
				ExpectError:   regexp.MustCompile(`Invalid Import ID`),
			},
			{
				// loopback0 is the fabric underlay loopback (policyType
				// underlayLoopback, system-managed): import must refuse it.
				ResourceName:  lbAddr("imp"),
				ImportState:   true,
				ImportStateId: fmt.Sprintf("%s/%s/loopback0", ctx.fabricName, ctx.switchId),
				ExpectError:   regexp.MustCompile(`(?s)Import Failed.*system-managed.*underlayLoopback`),
			},
			{
				ResourceName:  lbAddr("imp"),
				ImportState:   true,
				ImportStateId: fmt.Sprintf("%s/%s/loopback105,loopback999", ctx.fabricName, ctx.switchId),
				ExpectError:   regexp.MustCompile(`(?s)Interfaces not found.*loopback999`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 8. Out-of-band deletion of one of two interfaces: Read drops it from state,
//    the next apply recreates it.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_OutOfBandPartialDelete(t *testing.T) {
	ctx := loadLBTestctx(t, "oob")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback107": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.107.0.1"},
							"loopback108": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.108.0.1"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("oob", m),
			},
			{
				PreConfig:          func() { lbDeleteOutOfBand(t, ctx, "loopback108") },
				Config:             lbConfig(t, &step, ctx, m),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{Config: lbConfig(t, &step, ctx, m), Check: lbCheck("oob", m)},
			{
				// Total out-of-band deletion: resource is removed from state and recreated.
				PreConfig: func() { lbDeleteOutOfBand(t, ctx, "loopback107", "loopback108") },
				Config:    lbConfig(t, &step, ctx, m),
				Check:     lbCheck("oob", m),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 9. Per-entry switch_id across two switches; IP-based resource switch_id.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_PerEntrySwitches(t *testing.T) {
	ctx := loadLBTestctx(t, "multi")
	if ctx.switch2 == "" {
		t.Skip("testbed needs two switches")
	}
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, "", false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback120": {SwitchId: ctx.switchId, NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.120.0.1"},
							"loopback121": {SwitchId: ctx.switch2, NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.121.0.1"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: resource.ComposeTestCheckFunc(lbCheck("multi", m),
					resource.TestCheckResourceAttr(lbAddr("multi"), "id",
						fmt.Sprintf("%s//%s:loopback120,%s:loopback121", ctx.fabricName, ctx.switchId, ctx.switch2))),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
			{
				// Move loopback121 (same IP) to the first switch with deploy:
				// it must be removed from the original switch, not orphaned.
				// Deploy is required for a same-IP move: ND keeps the IP
				// allocated to the old switch until the delete is deployed.
				Config: func() string {
					helper.ModifyInterfaceLoopbackObject(&m, map[string]interface{}{"loopback121.switch_id": ctx.switchId, "deploy": true})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: resource.ComposeTestCheckFunc(lbCheck("multi", m),
					lbCheckAbsentOn(t, ctx, ctx.switch2, "loopback121")),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
		},
	})
}

// lbCheckAbsentOn verifies an interface does not exist on a given switch.
func lbCheckAbsentOn(t *testing.T, ctx *lbTestctx, switchId, name string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		url := fmt.Sprintf("/manage/fabrics/%s/switches/%s/interfaces/%s", ctx.fabricName, switchId, name)
		if _, err := lbClient(t).Get(url); err == nil {
			return fmt.Errorf("interface %s still exists on switch %s", name, switchId)
		}
		return nil
	}
}

func TestAccInterfaceLoopback_IPSwitchId(t *testing.T) {
	ctx := loadLBTestctx(t, "ipsw")
	if ctx.switchIP == "" {
		t.Skip("testbed needs nd.switch_ip")
	}
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchIP, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback122": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.122.0.1"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				// State keeps the user's IP, not the resolved serial.
				Check: resource.ComposeTestCheckFunc(lbCheck("ipsw", m),
					resource.TestCheckResourceAttr(lbAddr("ipsw"), "switch_id", ctx.switchIP)),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
			{
				ResourceName:            lbAddr("ipsw"),
				ImportState:             true,
				ImportStateId:           fmt.Sprintf("%s/%s/loopback122", ctx.fabricName, ctx.switchIP),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"id"},
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 10. ND-side failures: HTTP 207 partial create, then deploy failure rollback.
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_PartialCreateFailure(t *testing.T) {
	ctx := loadLBTestctx(t, "partial")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             lbCheckDestroyed(t, ctx, "loopback109"),
		Steps: []resource.TestStep{
			{
				// loopback5000 is out of NX-OS range (0-1023): ND reports a
				// per-entry failure in a 207 while loopback109 succeeds.
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback109":  {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.109.0.1"},
							"loopback5000": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.150.0.1"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				ExpectError: regexp.MustCompile(`(?s)non-success.*loopback5000.*Out\s+of\s+Range`),
			},
			{
				// State after the failed apply holds only the entry ND created;
				// the plan stays non-empty because loopback5000 is still configured.
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(lbAddr("partial"), "interfaces.loopback109.policy_type", "loopback"),
					resource.TestCheckNoResourceAttr(lbAddr("partial"), "interfaces.loopback5000.policy_type")),
			},
			{
				// Fix the config: the partially-created entry is in state, so
				// only the remaining entry needs creating.
				Config: func() string {
					helper.RemoveInterface(&m, "loopback5000")
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("partial", m),
			},
		},
	})
}

// TestAccInterfaceLoopback_DeployFailureRollback: the switch rejects invalid
// freeform CLI at deploy; create must roll back (ND intent and switch config)
// and leave no state.
func TestAccInterfaceLoopback_DeployFailureRollback(t *testing.T) {
	ctx := loadLBTestctx(t, "rollback")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             lbCheckDestroyed(t, ctx, "loopback114"),
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, ctx.switchId, true,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback114": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.114.0.1",
								FreeformConfig: "tf-invalid-cli-command"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				ExpectError: regexp.MustCompile(`Error Deploying Interfaces`),
			},
			{
				// Rollback left no state: the same config plans a create again.
				Config: lbConfig(t, &step, ctx, m),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lbAddr("rollback"), plancheck.ResourceActionCreate)},
				},
				ExpectError: regexp.MustCompile(`Error Deploying Interfaces`),
			},
		},
	})
}

// TestAccInterfaceLoopback_UnresolvableSwitchIP: an IP that SwitchDB cannot
// map to a serial in the fabric fails with a clear diagnostic.
func TestAccInterfaceLoopback_UnresolvableSwitchIP(t *testing.T) {
	ctx := loadLBTestctx(t, "badip")
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, "192.0.2.250", false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback115": {NetworkOsType: "nx-os", PolicyType: "loopback", Ip: "10.115.0.1"},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				ExpectError: regexp.MustCompile(`(?s)Switch IP resolution failed.*192\.0\.2\.250`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// 11. Plan-time validation errors (no ND calls).
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_ValidationErrors(t *testing.T) {
	ctx := loadLBTestctx(t, "invalid")
	entry := func(body string) string {
		return fmt.Sprintf("  switch_id = %q\n  interfaces = {\n    \"loopback130\" = {\n%s\n    }\n  }", ctx.switchId, body)
	}
	cases := []struct {
		name, body string
		want       *regexp.Regexp
	}{
		{"policy not valid for OS", entry(`network_os_type = "ios-xe"
      policy_type = "loopback"`), regexp.MustCompile(`policy_type is not valid for the chosen network_os_type`)},
		{"attribute not allowed", entry(`network_os_type = "nx-os"
      policy_type = "loopback"
      advertise_loopback = true`), regexp.MustCompile(`(?s)Attribute not valid for this policy_type.*advertise_loopback`)},
		{"userDefined missing template_config", entry(`network_os_type = "nx-os"
      policy_type = "userDefined"
      template_name = "x"`), regexp.MustCompile(`template_config is required for policy_type=userDefined`)},
		{"userDefined missing template_name", entry(`network_os_type = "nx-os"
      policy_type = "userDefined"
      template_config = { IP = "10.1.1.1" }`), regexp.MustCompile(`template_name is required for policy_type=userDefined`)},
		{"template_name on built-in", entry(`network_os_type = "nx-os"
      policy_type = "loopback"
      template_name = "x"`), regexp.MustCompile(`template_name is only valid for policy_type=userDefined`)},
		{"invalid IPv4", entry(`network_os_type = "nx-os"
      policy_type = "loopback"
      ip = "10.1.1.1/32"`), regexp.MustCompile(`Invalid IPv4 address`)},
		{"unknown policy_type", entry(`network_os_type = "nx-os"
      policy_type = "underlayLoopback"`), regexp.MustCompile(`Invalid Attribute Value Match`)},
		{"prefix out of range", entry(`network_os_type = "nx-os"
      policy_type = "ipfmLoopback"
      secondary_ip_list = [{ ip = "10.1.1.2", prefix = 33 }]`), regexp.MustCompile(`(?s)between\s+4\s+and\s+32`)},
		{"secondary ip missing", entry(`network_os_type = "nx-os"
      policy_type = "ipfmLoopback"
      secondary_ip_list = [{ prefix = 30 }]`), regexp.MustCompile(`(?s)Incorrect attribute value type|attribute "ip" is required`)},
		{"secondary prefix missing", entry(`network_os_type = "nx-os"
      policy_type = "ipfmLoopback"
      secondary_ip_list = [{ ip = "10.1.1.2" }]`), regexp.MustCompile(`(?s)Incorrect attribute value type|attribute "prefix" is required`)},
		{"switch_id both levels", fmt.Sprintf("  switch_id = %q\n  interfaces = {\n    \"loopback130\" = {\n      switch_id = %q\n      network_os_type = \"nx-os\"\n      policy_type = \"loopback\"\n    }\n  }", ctx.switchId, ctx.switchId),
			regexp.MustCompile(`mutually exclusive`)},
		{"switch_id neither level", "  interfaces = {\n    \"loopback130\" = {\n      network_os_type = \"nx-os\"\n      policy_type = \"loopback\"\n    }\n  }",
			regexp.MustCompile(`switch_id is required`)},
	}
	steps := make([]resource.TestStep, 0, len(cases))
	for _, tc := range cases {
		steps = append(steps, resource.TestStep{Config: lbInlineConfig(ctx, tc.body), PlanOnly: true, ExpectError: tc.want})
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}

// ---------------------------------------------------------------------------
// 12. IOS-XE policies (gated: no IOS-XE hardware in the lab).
// ---------------------------------------------------------------------------

func TestAccInterfaceLoopback_IosXe(t *testing.T) {
	ctx := loadLBTestctx(t, "xe")
	sw := lbIosXeSwitch(t)
	step := 0
	m := new(resource_interface_common.NDFCInterfaceCommonModel)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "loopback") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GenerateInterfaceLoopbackObject(&m, ctx.fabricName, sw, false,
						map[string]helper.InterfaceLoopbackEntry{
							"loopback140": {NetworkOsType: "ios-xe", PolicyType: "iosXeLoopback", Ip: "10.140.0.1",
								Description: "tf xe", VrfInterface: "default"},
							"loopback141": {NetworkOsType: "ios-xe", PolicyType: "iosXeLoopbackShutNoshut", AdminState: boolP(true)},
						})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("xe", m),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
			{
				Config: func() string {
					helper.ModifyInterfaceLoopbackObject(&m, map[string]interface{}{
						"loopback140.description": "tf xe v2", "loopback141.admin_state": false,
					})
					return lbConfig(t, &step, ctx, m)
				}(),
				Check: lbCheck("xe", m),
			},
			{Config: lbConfig(t, &step, ctx, m), PlanOnly: true},
		},
	})
}
