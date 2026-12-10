// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/manage/resource_policy"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	nd "github.com/netascode/go-nd"
)

const policyResourceName = "nd_policy.policy_test"

type policyTestctx struct {
	configMap    map[string]string
	fabricName   string
	serials      []string
	templateName string
	parameters   map[string]string
}

func loadPolicyTestctx(t *testing.T) *policyTestctx {
	t.Helper()

	cfg := helper.GetConfig("global")
	ctx := &policyTestctx{
		configMap: map[string]string{
			"RscType":  "nd_policy",
			"RscName":  "policy_test",
			"User":     cfg.ND.User,
			"Password": cfg.ND.Password,
			"Host":     cfg.ND.URL,
			"Insecure": cfg.ND.Insecure,
		},
		fabricName:   cfg.ND.Fabric,
		templateName: "feature_enable",
		parameters: map[string]string{
			"featureName": "lacp",
		},
	}

	for _, sw := range cfg.ND.Inventory.Switches {
		if strings.EqualFold(sw.Role, "leaf") && sw.Serial != "" {
			ctx.serials = append(ctx.serials, sw.Serial)
		}
	}
	if len(ctx.serials) == 0 {
		ctx.serials = append(ctx.serials, cfg.ND.Switches...)
	}

	return ctx
}

func requirePolicyFabric(t *testing.T, ctx *policyTestctx) {
	t.Helper()
	if ctx.fabricName == "" {
		t.Skip("Need nd.fabric in the testbed for policy acceptance tests")
	}
}

func requirePolicySerials(t *testing.T, ctx *policyTestctx, count int) {
	t.Helper()
	requirePolicyFabric(t, ctx)
	if len(ctx.serials) < count {
		t.Skipf("Need at least %d switches in the testbed for this policy acceptance test", count)
	}
}

func policyConfigForStep(t *testing.T, testName string, stepCount *int, cfg map[string]string, model *resource_policy.NDFCPolicyModel) string {
	t.Helper()
	return policyConfigForResources(t, testName, stepCount, cfg, []string{cfg["RscName"]}, []*resource_policy.NDFCPolicyModel{model}, "")
}

func policyConfigForResources(
	t *testing.T,
	testName string,
	stepCount *int,
	cfg map[string]string,
	names []string,
	models []*resource_policy.NDFCPolicyModel,
	dependsOn string,
) string {
	t.Helper()

	*stepCount++
	stepCfg := make(map[string]string, len(cfg)+2)
	for k, v := range cfg {
		stepCfg[k] = v
	}
	stepCfg["RscName"] = strings.Join(names, ",")
	if dependsOn != "" {
		stepCfg["DependsOn"] = dependsOn
	}

	rscs := make([]interface{}, 0, len(models))
	for _, model := range models {
		rscs = append(rscs, model)
	}

	tfConfig := new(string)
	stepName := fmt.Sprintf("%s_%d", testName, *stepCount)
	helper.GetTFConfigWithSingleResource(stepName, stepCfg, rscs, &tfConfig)
	return *tfConfig
}

func policyStateChecks(rscName string, model resource_policy.NDFCPolicyModel) []resource.TestCheckFunc {
	checks := PolicyModelHelperStateCheck(rscName, model, path.Empty())
	checks = append(checks,
		resource.TestCheckResourceAttrSet(rscName, "id"),
		resource.TestCheckResourceAttr(rscName, "switch_ids.#", strconv.Itoa(len(model.SwitchIds))),
	)
	for _, serial := range model.SwitchIds {
		checks = append(checks, resource.TestCheckTypeSetElemAttr(rscName, "switch_ids.*", serial))
	}
	for key, value := range model.PolicyParameters {
		checks = append(checks, resource.TestCheckResourceAttr(rscName, "policy_parameters."+key, value))
	}
	return checks
}

func policyImportIDFromState(rscName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[rscName]
		if !ok {
			return "", fmt.Errorf("resource %s not found in state", rscName)
		}
		policyID := rs.Primary.Attributes["id"]
		if policyID == "" {
			return "", fmt.Errorf("id missing from resource %s", rscName)
		}
		return policyID, nil
	}
}

func TestAccPolicyResourceCreateRead(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicySerials(t, ctx, 1)

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{ctx.serials[0]},
						ctx.templateName,
						ctx.parameters,
						false,
						false,
					)
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
			{
				Config: policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc),
				Check:  resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
		},
	})
}

func TestAccPolicyResourceUpdate(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicySerials(t, ctx, 1)

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{ctx.serials[0]},
						ctx.templateName,
						ctx.parameters,
						false,
						false,
					)
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
			{
				Config: func() string {
					helper.ModifyPolicyObject(&policyRsc, map[string]interface{}{
						"description": "Updated LACP policy",
						"priority":    50,
					})
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
		},
	})
}

func TestAccPolicyResourceGroupCreateRead(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicySerials(t, ctx, 2)

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{ctx.serials[0], ctx.serials[1]},
						ctx.templateName,
						ctx.parameters,
						true,
						false,
					)
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
			{
				Config: func() string {
					helper.ModifyPolicyObject(&policyRsc, map[string]interface{}{
						"switch_ids":  []string{ctx.serials[0]},
						"description": "Updated policy group membership",
					})
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
		},
	})
}

// TestAccPolicyResourceGroupRemoveMemberDeploy deploys a two-switch policy
// group, removes the second switch with deploy = true, and reads that switch's
// running configuration from the device. The group ID must not change, and the
// removed switch must no longer run the feature the group enabled.
func TestAccPolicyResourceGroupRemoveMemberDeploy(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicySerials(t, ctx, 2)

	client := newPolicyTestNDClient(t)
	switchA, switchB := ctx.serials[0], ctx.serials[1]
	feature := pickUnusedPolicyFeature(t, client, ctx.fabricName, switchA, switchB)
	featureLine := "feature " + feature
	parameters := map[string]string{"featureName": feature}

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)
	var groupID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{switchA, switchB},
						ctx.templateName,
						parameters,
						true,
						true,
					)
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(append(
					policyStateChecks(policyResourceName, *policyRsc),
					func(s *terraform.State) error {
						groupID = s.RootModule().Resources[policyResourceName].Primary.Attributes["id"]
						if !strings.HasPrefix(groupID, "POLICY-GROUP-") {
							return fmt.Errorf("id = %q, want a POLICY-GROUP- id", groupID)
						}
						return nil
					},
					checkSwitchRunsLine(client, ctx.fabricName, switchA, featureLine, true),
					checkSwitchRunsLine(client, ctx.fabricName, switchB, featureLine, true),
				)...),
			},
			{
				Config: func() string {
					helper.ModifyPolicyObject(&policyRsc, map[string]interface{}{
						"switch_ids": []string{switchA},
					})
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(append(
					policyStateChecks(policyResourceName, *policyRsc),
					func(s *terraform.State) error {
						got := s.RootModule().Resources[policyResourceName].Primary.Attributes["id"]
						if got != groupID {
							return fmt.Errorf("group id changed from %s to %s after removing %s", groupID, got, switchB)
						}
						return nil
					},
					checkSwitchRunsLine(client, ctx.fabricName, switchA, featureLine, true),
					checkRemovedMemberCleaned(client, ctx.fabricName, switchB, featureLine),
				)...),
			},
		},
	})
}

func newPolicyTestNDClient(t *testing.T) *nd.Client {
	t.Helper()
	cfg := helper.GetConfig("global")
	insecure, err := strconv.ParseBool(cfg.ND.Insecure)
	if err != nil {
		t.Fatalf("failed to parse nd.insecure test setting %q: %v", cfg.ND.Insecure, err)
	}
	client, err := nd.NewClient(cfg.ND.URL, "/api/v1", cfg.ND.User, cfg.ND.Password, "", insecure)
	if err != nil {
		t.Fatalf("failed to create ND client for policy acceptance helper: %v", err)
	}
	return &client
}

// pickUnusedPolicyFeature returns a feature that neither switch runs yet, so
// the test can tell configuration added by the policy group from existing config.
func pickUnusedPolicyFeature(t *testing.T, client *nd.Client, fabric string, serials ...string) string {
	t.Helper()
	for _, feature := range []string{"udld", "hsrp", "telnet", "ptp", "netflow", "lacp"} {
		used := false
		for _, serial := range serials {
			if switchRunsLine(t, client, fabric, serial, "feature "+feature) {
				used = true
				break
			}
		}
		if !used {
			return feature
		}
	}
	t.Skipf("switches %v already run every candidate feature; cannot observe policy group cleanup", serials)
	return ""
}

func switchRunsLine(t *testing.T, client *nd.Client, fabric, serial, line string) bool {
	t.Helper()
	running, _, err := switchRunningConfig(client, fabric, serial)
	if err != nil {
		t.Fatalf("read running config of %s: %v", serial, err)
	}
	return containsConfigLine(running, line)
}

func checkSwitchRunsLine(client *nd.Client, fabric, serial, line string, want bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		running, pending, err := switchRunningConfig(client, fabric, serial)
		if err != nil {
			return fmt.Errorf("read running config of %s: %w", serial, err)
		}
		if got := containsConfigLine(running, line); got != want {
			return fmt.Errorf("switch %s running %q = %t, want %t (pending config: %q)", serial, line, got, want, pending)
		}
		return nil
	}
}

// checkRemovedMemberCleaned fails when the removed member still runs the
// policy's config. Before failing it deploys that switch, because the pending
// removal exists only while the group does; after destroy it cannot be pushed.
func checkRemovedMemberCleaned(client *nd.Client, fabric, serial, line string) resource.TestCheckFunc {
	check := checkSwitchRunsLine(client, fabric, serial, line, false)
	return func(s *terraform.State) error {
		err := check(s)
		if err == nil {
			return nil
		}
		if deployErr := deploySwitchesOutsideTerraform(client, fabric, serial); deployErr != nil {
			return fmt.Errorf("%w; cleanup deploy of %s also failed: %v", err, serial, deployErr)
		}
		return err
	}
}

// switchRunningConfig fetches the device running configuration through the
// fabric configuration preview. forceShowRun makes ND read the switch instead
// of its cached copy.
func switchRunningConfig(client *nd.Client, fabric, serial string) ([]string, []string, error) {
	body, err := client.GetRawJson(fmt.Sprintf("/manage/fabrics/%s/actions/preview?showBrief=false&forceShowRun=true", fabric))
	if err != nil {
		return nil, nil, err
	}
	var preview struct {
		Items []struct {
			SwitchID       string   `json:"switchId"`
			RunningConfigs []string `json:"runningConfigs"`
			PendingConfigs []string `json:"pendingConfigs"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &preview); err != nil {
		return nil, nil, fmt.Errorf("decode configuration preview: %w", err)
	}
	for _, item := range preview.Items {
		if item.SwitchID == serial {
			return item.RunningConfigs, item.PendingConfigs, nil
		}
	}
	return nil, nil, fmt.Errorf("switch %s not in configuration preview for fabric %s", serial, fabric)
}

func containsConfigLine(lines []string, line string) bool {
	for _, l := range lines {
		if strings.TrimSpace(l) == line {
			return true
		}
	}
	return false
}

func deploySwitchesOutsideTerraform(client *nd.Client, fabric string, serials ...string) error {
	payload, err := json.Marshal(map[string][]string{"switchIds": serials})
	if err != nil {
		return err
	}
	if _, err := client.Post(fmt.Sprintf("/manage/fabrics/%s/actions/configSave", fabric), "{}"); err != nil {
		return fmt.Errorf("configSave: %w", err)
	}
	res, err := client.Post(fmt.Sprintf("/manage/fabrics/%s/switchActions/deploy", fabric), string(payload))
	if err != nil {
		return fmt.Errorf("switch deploy: %w", err)
	}
	if status := res.Get("status").String(); status != "" && !strings.EqualFold(status, "success") {
		return fmt.Errorf("switch deploy status %s: %s", status, res.Raw)
	}
	return nil
}

func TestAccPolicyResourceImport(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicySerials(t, ctx, 1)

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{ctx.serials[0]},
						ctx.templateName,
						ctx.parameters,
						false,
						false,
					)
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
			{
				ResourceName:                         policyResourceName,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateIdFunc:                    policyImportIDFromState(policyResourceName),
				ImportStateVerifyIdentifierAttribute: "id",
				ImportStateVerifyIgnore:              []string{"generated_config"},
			},
		},
	})
}

func TestAccPolicyResourceImportDeploy(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicySerials(t, ctx, 1)

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{ctx.serials[0]},
						ctx.templateName,
						ctx.parameters,
						false,
						true,
					)
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
			{
				ResourceName:                         policyResourceName,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateIdFunc:                    policyImportIDFromState(policyResourceName),
				ImportStateVerifyIdentifierAttribute: "id",
				ImportStateVerifyIgnore:              []string{"generated_config", "deploy"},
			},
		},
	})
}

func TestAccPolicyResourceInvalidSerialCount(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicyFabric(t, ctx)

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{"SWITCHONE", "SWITCHTWO"},
						ctx.templateName,
						ctx.parameters,
						false,
						false,
					)
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				ExpectError: regexp.MustCompile(`switch_ids must contain exactly one switch`),
			},
		},
	})
}

func TestAccPolicyResourceInvalidEntityName(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicyFabric(t, ctx)

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{"SWITCHONE"},
						ctx.templateName,
						ctx.parameters,
						false,
						false,
					)
					helper.ModifyPolicyObject(&policyRsc, map[string]interface{}{
						"entity_name": "leaf1",
					})
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				ExpectError: regexp.MustCompile(`entity_name must be SWITCH when entity_type is switch`),
			},
		},
	})
}

func TestAccPolicyResourceIPSlaComplex(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicySerials(t, ctx, 1)

	stepCount := 0
	slaSender := new(resource_policy.NDFCPolicyModel)
	ipslaTrack := new(resource_policy.NDFCPolicyModel)
	createParams := map[string]string{
		"TRACK_ID":       "421",
		"SLA_ID":         "422",
		"PROTOCOL":       "icmp",
		"DESTINATION_IP": "192.0.2.1",
		"THRESHOLD":      "5000",
		"FREQUENCY":      "60",
		"DELAY_DOWN":     "5",
		"DELAY_UP":       "5",
		"TIMEOUT":        "5000",
	}
	updateParams := map[string]string{
		"TRACK_ID":       "421",
		"SLA_ID":         "422",
		"PROTOCOL":       "icmp",
		"DESTINATION_IP": "192.0.2.1",
		"THRESHOLD":      "8000",
		"FREQUENCY":      "90",
		"DELAY_DOWN":     "10",
		"DELAY_UP":       "10",
		"TIMEOUT":        "8000",
	}
	const (
		slaSenderName = "sla_sender"
		ipslaName     = "ipsla_track"
	)
	resourceNames := []string{slaSenderName, ipslaName}
	dependsOn := ";nd_policy." + slaSenderName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&slaSender,
						ctx.fabricName,
						[]string{ctx.serials[0]},
						"feature_sla_sender",
						nil,
						false,
						true,
					)
					helper.ModifyPolicyObject(&slaSender, map[string]interface{}{
						"description": "Enable IPSLA sender",
					})
					helper.GeneratePolicyObject(
						&ipslaTrack,
						ctx.fabricName,
						[]string{ctx.serials[0]},
						"service_track",
						createParams,
						false,
						true,
					)
					helper.ModifyPolicyObject(&ipslaTrack, map[string]interface{}{
						"description": "Complex IPSLA ICMP track",
					})
					return policyConfigForResources(
						t, t.Name(), &stepCount, ctx.configMap,
						resourceNames,
						[]*resource_policy.NDFCPolicyModel{slaSender, ipslaTrack},
						dependsOn,
					)
				}(),
				Check: resource.ComposeTestCheckFunc(append(
					policyStateChecks("nd_policy."+slaSenderName, *slaSender),
					append(
						policyStateChecks("nd_policy."+ipslaName, *ipslaTrack),
						resource.TestCheckResourceAttrSet("nd_policy."+ipslaName, "generated_config"),
					)...,
				)...),
			},
			{
				Config: func() string {
					helper.ModifyPolicyObject(&ipslaTrack, map[string]interface{}{
						"description":       "Updated complex IPSLA ICMP track",
						"policy_parameters": updateParams,
						"deploy":            false,
					})
					return policyConfigForResources(
						t, t.Name(), &stepCount, ctx.configMap,
						resourceNames,
						[]*resource_policy.NDFCPolicyModel{slaSender, ipslaTrack},
						dependsOn,
					)
				}(),
				Check: resource.ComposeTestCheckFunc(append(
					policyStateChecks("nd_policy."+slaSenderName, *slaSender),
					append(
						policyStateChecks("nd_policy."+ipslaName, *ipslaTrack),
						resource.TestCheckResourceAttrSet("nd_policy."+ipslaName, "generated_config"),
					)...,
				)...),
			},
		},
	})
}

func TestAccPolicyResourceServiceTrack(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicySerials(t, ctx, 1)

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)
	createParams := map[string]string{
		"TRACK_ID":       "401",
		"SLA_ID":         "402",
		"PROTOCOL":       "icmp",
		"DESTINATION_IP": "192.0.2.1",
	}
	updateParams := map[string]string{
		"TRACK_ID":       "401",
		"SLA_ID":         "402",
		"PROTOCOL":       "icmp",
		"DESTINATION_IP": "192.0.2.2",
		"THRESHOLD":      "5000",
		"FREQUENCY":      "60",
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{ctx.serials[0]},
						"service_track",
						createParams,
						false,
						false,
					)
					helper.ModifyPolicyObject(&policyRsc, map[string]interface{}{
						"description": "IPSLA ICMP track",
					})
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
			{
				Config: func() string {
					helper.ModifyPolicyObject(&policyRsc, map[string]interface{}{
						"description":       "Updated IPSLA ICMP track",
						"policy_parameters": updateParams,
					})
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				Check: resource.ComposeTestCheckFunc(policyStateChecks(policyResourceName, *policyRsc)...),
			},
		},
	})
}

func TestAccPolicyResourceInvalidTemplateParameter(t *testing.T) {
	ctx := loadPolicyTestctx(t)
	requirePolicySerials(t, ctx, 1)

	stepCount := 0
	policyRsc := new(resource_policy.NDFCPolicyModel)
	badParameters := map[string]string{
		"featureName":    "lacp",
		"NOT_A_TEMPLATE": "x",
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "global") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: func() string {
					helper.GeneratePolicyObject(
						&policyRsc,
						ctx.fabricName,
						[]string{ctx.serials[0]},
						ctx.templateName,
						badParameters,
						false,
						false,
					)
					return policyConfigForStep(t, t.Name(), &stepCount, ctx.configMap, policyRsc)
				}(),
				ExpectError: regexp.MustCompile(`policy_parameters contains keys not defined by template`),
			},
		},
	})
}

const pendingDeployPolicyID = "POLICY-26910"

// TestAccPolicyResourcePendingDeploy runs the failed-push sequence through
// Terraform. The controller is local because a lab cannot fail pushConfig
// while leaving the policy PUT in place. UnitTest runs that Terraform
// apply/plan cycle without the external testbed.
func TestAccPolicyResourcePendingDeploy(t *testing.T) {
	manage.ResetForTest()
	t.Cleanup(manage.ResetForTest)

	const serial = "FDO245206N5"
	const updatedDescription = "Updated LACP"

	var mu sync.Mutex
	description := "Enable LACP"
	var pushIDs []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/login":
			_, _ = w.Write([]byte(`{"token":"test-token"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/config/dn/apigwcfg/default":
			_, _ = w.Write([]byte(`{"config":{"jwt_session_timeout_sec":3600}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/manage/inventory/switches":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"switches": []map[string]string{{
					"serialNumber":       serial,
					"ip":                 "10.0.0.5",
					"fabricManagementIp": "10.0.0.5",
					"fabricName":         "fab1",
					"hostname":           "leaf1",
					"switchRole":         "leaf",
					"model":              "N9K",
				}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/manage/configTemplates/feature_enable/parameters":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"templateName": "feature_enable",
				"parameters": []map[string]any{{
					"name": "featureName", "parameterType": "string", "optional": true,
				}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/manage/fabrics/fab1/policies":
			_, _ = w.Write([]byte(`{"policies":[{"policyId":"` + pendingDeployPolicyID + `","status":"success"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/manage/fabrics/fab1/policies/"+pendingDeployPolicyID:
			mu.Lock()
			current := description
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"policyId":       pendingDeployPolicyID,
				"entityName":     "SWITCH",
				"entityType":     "switch",
				"description":    current,
				"templateName":   "feature_enable",
				"priority":       500,
				"switchId":       serial,
				"templateInputs": map[string]string{"featureName": "lacp"},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/manage/fabrics/fab1/policies/"+pendingDeployPolicyID:
			body, _ := io.ReadAll(r.Body)
			var payload struct {
				Description string `json:"description"`
			}
			_ = json.Unmarshal(body, &payload)
			if payload.Description != "" {
				mu.Lock()
				description = payload.Description
				mu.Unlock()
			}
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/manage/fabrics/fab1/policyActions/pushConfig":
			body, _ := io.ReadAll(r.Body)
			var payload struct {
				PolicyIDs []string `json:"policyIds"`
			}
			_ = json.Unmarshal(body, &payload)
			mu.Lock()
			pushIDs = append(pushIDs, payload.PolicyIDs...)
			attempt := len(pushIDs)
			mu.Unlock()
			if attempt == 2 {
				_, _ = w.Write([]byte(`{"status":"failed","message":"switch push failed"}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"success"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/manage/fabrics/fab1/policyActions/markDelete":
			_, _ = w.Write([]byte(`{"status":"success"}`))
		case r.Method == http.MethodPost && (r.URL.Path == "/api/v1/manage/fabrics/fab1/actions/configSave" ||
			r.URL.Path == "/api/v1/manage/fabrics/fab1/switchActions/deploy"):
			_, _ = w.Write([]byte(`{"status":"success","switchIds":[]}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/manage/fabrics/fab1/policies/"+pendingDeployPolicyID:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	config := func(description string) string {
		return `
provider "nd" {
  username    = "admin"
  password    = "test-password"
  url         = "` + server.URL + `"
  insecure    = true
  max_retries = 0
  timeout     = 30
}

resource "nd_policy" "policy_test" {
  is_policy_group   = false
  deploy            = true
  entity_name       = "SWITCH"
  entity_type       = "switch"
  template_name     = "feature_enable"
  description       = "` + description + `"
  priority          = 500
  switch_ids        = ["` + serial + `"]
  policy_parameters = { featureName = "lacp" }
}
`
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("Enable LACP"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(policyResourceName, "id", pendingDeployPolicyID),
					resource.TestCheckResourceAttr(policyResourceName, "deploy", "true"),
					resource.TestCheckResourceAttr(policyResourceName, "description", "Enable LACP"),
				),
			},
			{
				Config:      config(updatedDescription),
				ExpectError: regexp.MustCompile(`Error Deploying Policy`),
			},
			{
				Config:             config(updatedDescription),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: config(updatedDescription),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(policyResourceName, "id", pendingDeployPolicyID),
					resource.TestCheckResourceAttr(policyResourceName, "deploy", "true"),
					resource.TestCheckResourceAttr(policyResourceName, "description", updatedDescription),
				),
			},
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if len(pushIDs) != 3 {
		t.Fatalf("pushConfig calls = %v, want create, failed update, and retry of %s", pushIDs, pendingDeployPolicyID)
	}
	for _, id := range pushIDs {
		if id != pendingDeployPolicyID {
			t.Fatalf("pushConfig policy ID = %s, want %s", id, pendingDeployPolicyID)
		}
	}
}

const (
	switchIDIP           = "10.0.0.5"
	switchIDSerialForIP  = "FDO245206N5"
	switchIDSerial       = "FDO245206N6"
	switchIDIPPolicyID   = "POLICY-26910"
	switchIDSerialPolicy = "POLICY-26911"
)

// TestAccPolicyResourceSwitchID keeps a management IP and a serial in state
// after the controller read-back returns serials, then checks the next plan
// is empty. The API write for the IP still sends the serial.
func TestAccPolicyResourceSwitchID(t *testing.T) {
	manage.ResetForTest()
	t.Cleanup(manage.ResetForTest)

	var mu sync.Mutex
	var postedSwitchIDs []string

	switches := []map[string]string{
		{
			"serialNumber":       switchIDSerialForIP,
			"ip":                 switchIDIP,
			"fabricManagementIp": switchIDIP,
			"fabricName":         "fab1",
			"hostname":           "leaf1",
			"switchRole":         "leaf",
			"model":              "N9K",
		},
		{
			"serialNumber":       switchIDSerial,
			"ip":                 "10.0.0.6",
			"fabricManagementIp": "10.0.0.6",
			"fabricName":         "fab1",
			"hostname":           "leaf2",
			"switchRole":         "leaf",
			"model":              "N9K",
		},
	}
	policyBySwitch := map[string]string{
		switchIDSerialForIP: switchIDIPPolicyID,
		switchIDSerial:      switchIDSerialPolicy,
	}
	switchByPolicy := map[string]string{
		switchIDIPPolicyID:   switchIDSerialForIP,
		switchIDSerialPolicy: switchIDSerial,
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/login":
			_, _ = w.Write([]byte(`{"token":"test-token"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/config/dn/apigwcfg/default":
			_, _ = w.Write([]byte(`{"config":{"jwt_session_timeout_sec":3600}}`))
		case r.Method == http.MethodGet && (r.URL.Path == "/api/v1/manage/inventory/switches" ||
			r.URL.Path == "/api/v1/manage/fabrics/fab1/switches"):
			_ = json.NewEncoder(w).Encode(map[string]any{"switches": switches})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/manage/configTemplates/feature_enable/parameters":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"templateName": "feature_enable",
				"parameters": []map[string]any{{
					"name": "featureName", "parameterType": "string", "optional": true,
				}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/manage/fabrics/fab1/policies":
			body, _ := io.ReadAll(r.Body)
			var payload struct {
				Policies []struct {
					SwitchID string `json:"switchId"`
				} `json:"policies"`
			}
			_ = json.Unmarshal(body, &payload)
			switchID := ""
			if len(payload.Policies) > 0 {
				switchID = payload.Policies[0].SwitchID
			}
			mu.Lock()
			postedSwitchIDs = append(postedSwitchIDs, switchID)
			mu.Unlock()
			policyID := policyBySwitch[switchID]
			if policyID == "" {
				t.Errorf("create payload switchId = %q, want %s or %s", switchID, switchIDSerialForIP, switchIDSerial)
				http.Error(w, "unknown switch", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"policies":[{"policyId":"` + policyID + `","status":"success"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/manage/fabrics/fab1/policies/"+switchIDIPPolicyID:
			writeMockPolicy(w, switchIDIPPolicyID, switchByPolicy[switchIDIPPolicyID])
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/manage/fabrics/fab1/policies/"+switchIDSerialPolicy:
			writeMockPolicy(w, switchIDSerialPolicy, switchByPolicy[switchIDSerialPolicy])
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/manage/fabrics/fab1/policyActions/markDelete":
			_, _ = w.Write([]byte(`{"status":"success"}`))
		case r.Method == http.MethodPost && (r.URL.Path == "/api/v1/manage/fabrics/fab1/actions/configSave" ||
			r.URL.Path == "/api/v1/manage/fabrics/fab1/switchActions/deploy"):
			_, _ = w.Write([]byte(`{"status":"success","switchIds":[]}`))
		case r.Method == http.MethodDelete && (r.URL.Path == "/api/v1/manage/fabrics/fab1/policies/"+switchIDIPPolicyID ||
			r.URL.Path == "/api/v1/manage/fabrics/fab1/policies/"+switchIDSerialPolicy):
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	config := `
provider "nd" {
  username    = "admin"
  password    = "test-password"
  url         = "` + server.URL + `"
  insecure    = true
  max_retries = 0
  timeout     = 30
}

resource "nd_policy" "by_ip" {
  is_policy_group   = false
  deploy            = false
  entity_name       = "SWITCH"
  entity_type       = "switch"
  template_name     = "feature_enable"
  description       = "Enable LACP"
  priority          = 500
  switch_ids        = ["` + switchIDIP + `"]
  policy_parameters = { featureName = "lacp" }
}

resource "nd_policy" "by_serial" {
  is_policy_group   = false
  deploy            = false
  entity_name       = "SWITCH"
  entity_type       = "switch"
  template_name     = "feature_enable"
  description       = "Enable LACP"
  switch_ids        = ["` + switchIDSerial + `"]
  policy_parameters = { featureName = "lacp" }
}
`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("nd_policy.by_ip", "id", switchIDIPPolicyID),
					resource.TestCheckTypeSetElemAttr("nd_policy.by_ip", "switch_ids.*", switchIDIP),
					resource.TestCheckResourceAttr("nd_policy.by_serial", "id", switchIDSerialPolicy),
					resource.TestCheckTypeSetElemAttr("nd_policy.by_serial", "switch_ids.*", switchIDSerial),
					resource.TestCheckResourceAttr("nd_policy.by_serial", "priority", "500"),
				),
			},
			{
				Config:   config,
				PlanOnly: true,
			},
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if len(postedSwitchIDs) != 2 {
		t.Fatalf("create switchIds = %v, want serials %s and %s", postedSwitchIDs, switchIDSerialForIP, switchIDSerial)
	}
	seen := map[string]bool{}
	for _, id := range postedSwitchIDs {
		seen[id] = true
	}
	if !seen[switchIDSerialForIP] || !seen[switchIDSerial] {
		t.Fatalf("create switchIds = %v, want serials %s and %s", postedSwitchIDs, switchIDSerialForIP, switchIDSerial)
	}
}

func writeMockPolicy(w http.ResponseWriter, policyID, serial string) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"policyId":       policyID,
		"entityName":     "SWITCH",
		"entityType":     "switch",
		"description":    "Enable LACP",
		"templateName":   "feature_enable",
		"priority":       500,
		"switchId":       serial,
		"templateInputs": map[string]string{"featureName": "lacp"},
	})
}
