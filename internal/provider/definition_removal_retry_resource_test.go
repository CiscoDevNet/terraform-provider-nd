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
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestAccNetworksResourceDefinitionRemovalRetry(t *testing.T) {
	testAccDefinitionRemovalRetry(t, "network")
}

func TestAccVrfsResourceDefinitionRemovalRetry(t *testing.T) {
	testAccDefinitionRemovalRetry(t, "vrf")
}

func testAccDefinitionRemovalRetry(t *testing.T, kind string) {
	t.Helper()
	const label = "definition_removal_retry"
	const permanentMessage = "Fixture definition is referenced"
	const syncMessage = "Please do a Fabric Re-sync and try Again"
	const syncInProgressMessage = "Fabric re-sync is in progress. Retry after sync completes."
	cfg := helper.GetConfig("global")
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	name := func(s string) string { return "TF_ACC_REMOVE_" + s + "_" + suffix }
	accepted, retry, permanent, unknownStatus, secondRetry, retained := name("A"), name("B"), name("C"), name("D"), name("E"), name("F")
	initialNames := []string{accepted, retry, permanent, unknownStatus, secondRetry, retained}
	requested := initialNames[:5]
	retryNames := []string{retry, secondRetry}
	removedNames := []string{accepted, retry, secondRetry}
	remain := []string{retained}
	address := "nd_" + kind + "s." + label
	var stepCount int
	var configuration func([]string) string
	var membership func([]string) resource.TestCheckFunc
	absent := func(names ...string) resource.TestCheckFunc { return checkVRFsAbsent(client, fabric, names...) }
	var checkPrerequisiteCleanup resource.TestCheckFunc
	if kind == "network" {
		vrfName := name("VRF")
		prerequisite := vrfsDefinitionModel(fabric, map[string]string{vrfName: vrfName})
		configuration = func(names []string) string {
			return networksConfigForStep(t, &stepCount, label, prerequisite, networkDefinitionFixtureModel(fabric, vrfName, names))
		}
		membership = func(names []string) resource.TestCheckFunc {
			return checkNetworkDefinitionMembership(client, address, networkDefinitionFixtureModel(fabric, vrfName, names))
		}
		absent = func(names ...string) resource.TestCheckFunc { return checkNetworksAbsent(client, fabric, names...) }
		checkPrerequisiteCleanup = checkVRFsAbsent(client, fabric, vrfName)
	} else {
		configMap := map[string]string{"RscName": label, "UseProviderVariables": "true"}
		configuration = func(names []string) string {
			descriptions := make(map[string]string, len(names))
			for _, name := range names {
				descriptions[name] = name
			}
			return vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, descriptions))
		}
		membership = func(names []string) resource.TestCheckFunc {
			checks := []resource.TestCheckFunc{resource.TestCheckResourceAttr(address, "vrfs.%", strconv.Itoa(len(names)))}
			for _, name := range names {
				checks = append(checks, checkVRFDefinition(client, fabric, name, name))
			}
			return resource.ComposeTestCheckFunc(checks...)
		}
	}
	initial, updated := configuration(initialNames), configuration(remain)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	removePath := fabricPath + "/" + kind + "Actions/remove"
	item := func(name, status, message string) map[string]string {
		return map[string]string{kind + "Name": name, "status": status, "message": message}
	}
	rows := []map[string]string{
		item(secondRetry, "failed", syncInProgressMessage),
		item(unknownStatus, "", syncMessage),
		item(permanent, "failed", permanentMessage),
		item(retry, "failed", syncMessage),
	}
	type removalCall struct {
		names []string
		at    time.Time
	}
	var trace struct {
		sync.Mutex
		mode       string
		armed      time.Time
		calls      []removalCall
		confirmed  map[string]bool
		wrongWrite string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint := req.URL.EscapedPath()
		if trace.mode == "" || t.Failed() || !strings.HasPrefix(endpoint, "/api/v1/manage/fabrics/") ||
			req.Method == http.MethodGet || req.Method == http.MethodPost && strings.HasSuffix(endpoint, "/query") {
			return false
		}
		if req.Method != http.MethodPost || endpoint != removePath {
			trace.wrongWrite = req.Method + " " + endpoint
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture blocked unexpected mutation"})
			return true
		}
		raw, err := readNetworkPortRequest(req)
		var scope map[string][]string
		if err != nil || json.Unmarshal(raw, &scope) != nil {
			trace.wrongWrite = "invalid remove payload"
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture could not decode remove request"})
			return true
		}
		names := scope[kind+"Names"]
		trace.calls = append(trace.calls, removalCall{names: names, at: time.Now()})
		if len(trace.calls) == 1 && slices.Equal(names, requested) {
			if trace.mode == "ambiguous" {
				writeVRFsProxyJSON(w, http.StatusMultiStatus, map[string]any{"results": []map[string]string{
					item(retry, "failed", syncMessage), item(permanent, "failed", permanentMessage),
					item(permanent, "failed", permanentMessage), item(name("FOREIGN"), "failed", syncMessage),
				}})
				return true
			}
			body, err := json.Marshal(map[string][]string{kind + "Names": {accepted}})
			if err != nil {
				trace.wrongWrite = "could not encode accepted fixture removal"
				writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": trace.wrongWrite})
				return true
			}
			setNetworkDefinitionProxyRequest(req, body)
			return false
		}
		if trace.mode == "mixed" && len(trace.calls) == 2 && slices.Equal(names, retryNames) {
			return false
		}
		trace.wrongWrite = fmt.Sprintf("remove request for %v", names)
		writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture blocked inexact remove request"})
		return true
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if trace.mode != "mixed" || t.Failed() {
			return nil
		}
		endpoint := resp.Request.URL.EscapedPath()
		if resp.Request.Method == http.MethodGet && resp.StatusCode == http.StatusNotFound {
			for _, name := range removedNames {
				if endpoint == fabricPath+"/"+kind+"s/"+url.PathEscape(name) {
					trace.confirmed[name] = true
				}
			}
		}
		if len(trace.calls) != 1 || resp.Request.Method != http.MethodPost || endpoint != removePath ||
			resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return nil
		}
		err := mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != 1 {
				return fmt.Errorf("expected one accepted fixture remove row")
			}
			acceptedRow, _ := results[0].(map[string]any)
			if acceptedRow[kind+"Name"] != accepted || acceptedRow["status"] != "success" {
				return fmt.Errorf("fixture did not acknowledge removal of %q", accepted)
			}
			for _, row := range rows {
				results = append(results, row)
			}
			envelope["results"] = results
			return nil
		})
		if err == nil {
			resp.StatusCode = http.StatusMultiStatus
			resp.Status = "207 Multi-Status"
		}
		return err
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	arm := func(mode string) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
			vrfsPlanCheckFunc(func() {
				trace.Lock()
				defer trace.Unlock()
				trace.mode, trace.armed, trace.calls, trace.wrongWrite = mode, time.Now(), nil, ""
				trace.confirmed = make(map[string]bool)
			}),
		}}
	}
	verifyTrace := func(expectRetry bool) {
		trace.Lock()
		defer trace.Unlock()
		trace.mode = ""
		wantCalls := 1
		if expectRetry {
			wantCalls++
		}
		if trace.wrongWrite != "" || len(trace.calls) != wantCalls || !slices.Equal(trace.calls[0].names, requested) {
			t.Fatalf("unexpected removal trace: writes=%q calls=%+v", trace.wrongWrite, trace.calls)
		}
		if elapsed := trace.calls[0].at.Sub(trace.armed); elapsed >= 30*time.Second {
			t.Fatalf("first removal was delayed by %v", elapsed)
		}
		if expectRetry {
			elapsed := trace.calls[1].at.Sub(trace.calls[0].at)
			if !slices.Equal(trace.calls[1].names, retryNames) || elapsed < 30*time.Second || len(trace.confirmed) != len(removedNames) {
				t.Fatalf("unexpected retry scope, delay or confirmation: names=%v delay=%v exact 404s=%v",
					trace.calls[1].names, elapsed, trace.confirmed)
			}
		}
	}
	checkRemote := func(check resource.TestCheckFunc) {
		if err := check(nil); err != nil {
			t.Fatal(err)
		}
	}
	checkDestroy := absent(initialNames...)
	if checkPrerequisiteCleanup != nil {
		checkDestroy = resource.ComposeTestCheckFunc(checkDestroy, checkPrerequisiteCleanup)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, kind+"s") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{Config: initial, Check: membership(initialNames)},
			{Config: updated, ConfigPlanChecks: arm("ambiguous"), ExpectError: regexp.MustCompile(`(?i)duplicate`)},
			{Config: updated, PreConfig: func() { verifyTrace(false) }, ConfigPlanChecks: arm("mixed"),
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(permanentMessage))},
			{Config: updated, PreConfig: func() {
				verifyTrace(true)
				checkRemote(absent(removedNames...))
				if kind == "vrf" {
					checkRemote(checkVRFDefinition(client, fabric, permanent, permanent))
					checkRemote(checkVRFDefinition(client, fabric, unknownStatus, unknownStatus))
				} else {
					for _, name := range []string{permanent, unknownStatus} {
						if _, err := readNetworkDefinitionForTest(client, fabric, name); err != nil {
							t.Fatal(err)
						}
					}
				}
			}, Check: resource.ComposeTestCheckFunc(membership(remain), absent(requested...))},
			{Config: updated, PlanOnly: true},
		},
	})
}
