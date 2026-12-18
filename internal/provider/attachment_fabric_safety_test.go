// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/manage/resource_networks"
	"terraform-provider-nd/internal/manage/resource_vrfs"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccVrfsResourceAttachmentFabricSafety(t *testing.T) {
	testAccResourceAttachmentFabricSafety(t, "vrf", false)
}

func TestAccNetworksResourceAttachmentFabricSafety(t *testing.T) {
	testAccResourceAttachmentFabricSafety(t, "network", false)
}

func TestAccVrfsResourceAttachmentFabricRollback(t *testing.T) {
	testAccResourceAttachmentFabricSafety(t, "vrf", true)
}

func TestAccNetworksResourceAttachmentFabricRollback(t *testing.T) {
	testAccResourceAttachmentFabricSafety(t, "network", true)
}

func testAccResourceAttachmentFabricSafety(t *testing.T, kind string, rollback bool) {
	t.Helper()
	cfg, client, switchID := vrfsLifecycleSetup(t)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	name, sibling := "TF_ACC_FAB_A_"+suffix, "TF_ACC_FAB_B_"+suffix
	prerequisiteName := "TF_ACC_FAB_VRF_" + suffix
	foreignFabric, foreignSwitch := "FOREIGN_"+suffix, "FOREIGN_SWITCH_"+suffix
	const baseline, changed = "Fabric_ownership_baseline", "Fabric_ownership_changed"
	const label = "attachment_fabric_safety"
	isNetwork := kind == "network"
	address := "nd_" + kind + "s." + label
	var stepCount int
	var initialConfig, updatedConfig, failedConfig, emptyConfig string
	var initialSteps []resource.TestStep
	fixtureNames := []string{name}
	if rollback {
		fixtureNames = append(fixtureNames, sibling)
	}
	checkAbsent, checkAttachment := checkVRFsAbsent(client, fabric, fixtureNames...), checkVRFAttachment(client, fabric, name, switchID, true, "", "pending")
	checkOriginal := checkVRFDefinition(client, fabric, name, baseline)
	if isNetwork {
		prerequisite := vrfsAttachmentModel(fabric, prerequisiteName, switchID, true, "", false, false)
		emptyConfig = networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
		initialSteps = append(initialSteps, resource.TestStep{Config: emptyConfig})
		attachments := map[string]resource_networks.NDFCAttachmentsValue{switchID: {}}
		initialConfig = networksConfigForStep(t, &stepCount, label, prerequisite, networksDefinitionModel(fabric, name, prerequisiteName, baseline, false, attachments))
		updatedConfig = networksConfigForStep(t, &stepCount, label, prerequisite, networksDefinitionModel(fabric, name, prerequisiteName, changed, false, attachments))
		if rollback {
			fixture := networkDefinitionFixtureModel(fabric, prerequisiteName, fixtureNames)
			failedConfig = networksConfigForStep(t, &stepCount, label, prerequisite, fixture)
		}
		checkAbsent = checkNetworksAbsent(client, fabric, fixtureNames...)
		checkAttachment = checkNetworkAttachment(client, fabric, name, switchID, true, "pending")
		checkOriginal = func(_ *terraform.State) error {
			definition, err := readNetworkDefinitionForTest(client, fabric, name)
			if err != nil {
				return err
			}
			if definition.FabricName != fabric || definition.NetworkName != name || definition.VrfName != prerequisiteName || definition.DisplayName != baseline {
				return fmt.Errorf("Network %q baseline definition changed", name)
			}
			return nil
		}
	} else {
		configMap := map[string]string{"RscName": label, "UseProviderVariables": "true"}
		initial := vrfsAttachmentModel(fabric, name, switchID, true, "", false, false)
		updated := vrfsAttachmentModel(fabric, name, switchID, true, "", false, false)
		if !helper.UpdateVrf(&initial, name, func(vrf *resource_vrfs.NDFCVrfsValue) { vrf.CoreData.VrfDescription = baseline }) ||
			!helper.UpdateVrf(&updated, name, func(vrf *resource_vrfs.NDFCVrfsValue) { vrf.CoreData.VrfDescription = changed }) {
			t.Fatal("could not configure VRF fixture descriptions")
		}
		initialConfig = vrfsConfigForStep(t, &stepCount, configMap, initial)
		updatedConfig = vrfsConfigForStep(t, &stepCount, configMap, updated)
		if rollback {
			failedConfig = vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{name: baseline, sibling: baseline}))
		}
	}

	const (
		observeReal int32 = iota
		foreignCreate
		foreignUpdate
		foreignDelete
		foreignRollback
	)
	var mode, faults, rejectedWrites, createWrites, attachWrites, siblingRemoves atomic.Int32
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath, attachPath := fabricPath+"/"+kind+"s", fabricPath+"/"+kind+"Attachments"
	queryPath, removePath := attachPath+"/query", fabricPath+"/"+kind+"Actions/remove"
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		current := mode.Load()
		endpoint := req.URL.EscapedPath()
		if current == observeReal || !strings.HasPrefix(endpoint, "/api/v1/manage/fabrics/") || req.Method == http.MethodGet {
			return false
		}
		if req.Method == http.MethodPost && strings.HasSuffix(endpoint, "/query") {
			if endpoint != queryPath {
				return false
			}
			var payload map[string][]string
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			if err != nil || json.Unmarshal(body, &payload) != nil || !slices.Equal(payload[kind+"Names"], []string{name}) || len(payload["switchIds"]) != 0 {
				return false
			}
			rowSwitch := foreignSwitch
			if current == foreignCreate && isNetwork {
				// Even a real local serial cannot override an explicit foreign tag.
				rowSwitch = switchID
			}
			faults.Add(1)
			writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
				"attachments": []map[string]any{{kind + "Name": name, "switchId": rowSwitch, "switchFabricName": foreignFabric,
					"attach": true, "status": "pending", "instanceValues": map[string]any{}}},
				"meta": map[string]any{"counts": map[string]int{"total": 1, "remaining": 0}},
			})
			return true
		}
		if req.Method == http.MethodPost {
			switch endpoint {
			case createPath:
				if (current == foreignCreate || current == foreignRollback) && createWrites.Add(1) == 1 {
					return false
				}
			case attachPath:
				if current == foreignCreate && isNetwork && attachWrites.Add(1) == 1 {
					return false
				}
			case removePath:
				if current == foreignRollback {
					body, err := io.ReadAll(req.Body)
					req.Body = io.NopCloser(bytes.NewReader(body))
					var payload map[string][]string
					if err == nil && json.Unmarshal(body, &payload) == nil && slices.Equal(payload[kind+"Names"], []string{sibling}) {
						siblingRemoves.Add(1)
						return false
					}
				}
			}
		}
		rejectedWrites.Add(1)
		writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture blocked a mutation after a conflicting attachment read"})
		return true
	}, func(resp *http.Response) error {
		if mode.Load() != foreignRollback || resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != createPath || resp.StatusCode != http.StatusMultiStatus {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != 2 {
				return fmt.Errorf("expected two successful fixture creates before rollback")
			}
			for _, raw := range results {
				res, _ := raw.(map[string]any)
				if res["status"] != "success" {
					return fmt.Errorf("fixture bulk creation was not successful")
				}
			}
			envelope["results"] = append(results, map[string]any{kind + "Name": "TF_ACC_FAB_OTHER_" + suffix, "status": "success"})
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The proxy uses a loopback test certificate.

	arm := func(op int32, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(address, action),
			vrfsPlanCheckFunc(func() {
				faults.Store(0)
				rejectedWrites.Store(0)
				createWrites.Store(0)
				attachWrites.Store(0)
				siblingRemoves.Store(0)
				mode.Store(op)
			}),
		}}
	}
	verify := func(creates, attaches, removes int32) {
		mode.Store(observeReal)
		if faults.Load() == 0 || rejectedWrites.Load() != 0 || createWrites.Load() != creates || attachWrites.Load() != attaches || siblingRemoves.Load() != removes {
			t.Fatalf("attachment fabric fault trace: reads=%d unsafe writes=%d creates=%d attachment writes=%d sibling removes=%d", faults.Load(), rejectedWrites.Load(), createWrites.Load(), attachWrites.Load(), siblingRemoves.Load())
		}
	}
	assertRemote := func(check resource.TestCheckFunc) {
		if err := check(nil); err != nil {
			t.Fatal(err)
		}
	}
	wantError := func(operation string) *regexp.Regexp {
		resourceLabel := "VRFs"
		if isNetwork {
			resourceLabel = "Networks"
		}
		return regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern("Unable to "+operation+" "+resourceLabel) + `.*` + vrfsWrappedDiagnosticPattern("returned switch fabric"))
	}
	cleanup := func() {
		mode.Store(observeReal)
		for _, fixture := range fixtureNames {
			if isNetwork {
				definition, err := readNetworkDefinitionForTest(client, fabric, fixture)
				if errors.Is(err, ndapi.ErrNotFound) {
					continue
				}
				if err != nil || definition.FabricName != fabric || definition.NetworkName != fixture || definition.VrfName != prerequisiteName ||
					(definition.DisplayName != fixture && definition.DisplayName != baseline && definition.DisplayName != changed) {
					t.Errorf("could not safely identify Network %q for fixture cleanup: %v", fixture, err)
					continue
				}
				if err := cleanupNetworkImportFixture(client, definition, []string{switchID}); err != nil {
					t.Error(err)
				}
			} else {
				definition, err := readVRFDefinitionForTest(client, fabric, fixture)
				if errors.Is(err, ndapi.ErrNotFound) {
					continue
				}
				if err != nil || definition.FabricName != fabric || definition.VRFName != fixture ||
					(definition.CoreData.Description != baseline && definition.CoreData.Description != changed) {
					t.Errorf("could not safely identify VRF %q for fixture cleanup: %v", fixture, err)
					continue
				}
				cleanupVRFTestFixtures(t, client, fabric, []string{fixture}, []string{switchID})
			}
		}
	}
	var steps []resource.TestStep
	if rollback {
		if isNetwork {
			checkOriginal = func(_ *terraform.State) error {
				definition, err := readNetworkDefinitionForTest(client, fabric, name)
				if err == nil && (definition.FabricName != fabric || definition.NetworkName != name || definition.VrfName != prerequisiteName || definition.DisplayName != name) {
					return fmt.Errorf("rollback did not retain the exact confirmed Network %q", name)
				}
				return err
			}
		}
		steps = []resource.TestStep{
			{Config: failedConfig, ConfigPlanChecks: arm(foreignRollback, plancheck.ResourceActionCreate), ExpectError: wantError("Create")},
			{Config: initialConfig, PreConfig: func() {
				verify(1, 0, 1)
				assertRemote(checkOriginal)
				if isNetwork {
					assertRemote(checkNetworksAbsent(client, fabric, sibling))
				} else {
					assertRemote(checkVRFsAbsent(client, fabric, sibling))
				}
				cleanup()
			}, Check: checkAttachment},
		}
	} else {
		steps = []resource.TestStep{
			{Config: initialConfig, ConfigPlanChecks: arm(foreignCreate, plancheck.ResourceActionCreate), ExpectError: wantError("Create")},
			{Config: initialConfig, PreConfig: func() {
				expectedAttaches := int32(0)
				if isNetwork {
					expectedAttaches = 1
				}
				verify(1, expectedAttaches, 0)
				assertRemote(checkOriginal)
				if isNetwork {
					assertRemote(checkAttachment)
				} else {
					assertRemote(checkVRFAttachment(client, fabric, name, switchID, false, "", "notApplicable"))
				}
				cleanup()
			}, Check: checkAttachment},
			{Config: updatedConfig, ConfigPlanChecks: arm(foreignUpdate, plancheck.ResourceActionUpdate), ExpectError: wantError("Update")},
		}
		deleteStep := resource.TestStep{Config: initialConfig, Destroy: !isNetwork, ConfigPlanChecks: arm(foreignDelete, plancheck.ResourceActionDestroy), ExpectError: wantError("Delete"), PreConfig: func() {
			verify(0, 0, 0)
			assertRemote(checkOriginal)
			assertRemote(checkAttachment)
		}}
		if isNetwork {
			// Retain the prerequisite so only Network Delete is under test.
			deleteStep.Config = emptyConfig
		}
		steps = append(steps, deleteStep, resource.TestStep{Config: initialConfig, PreConfig: func() {
			verify(0, 0, 0)
			assertRemote(checkOriginal)
			assertRemote(checkAttachment)
		}, Check: checkAttachment})
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, kind+"s")
			requireVRFsSwitchReady(t, client, fabric, switchID)
			assertRemote(checkAbsent)
			t.Cleanup(cleanup)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkAbsent,
		Steps:                    append(initialSteps, steps...),
	})
}
