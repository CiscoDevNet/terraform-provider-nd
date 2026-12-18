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

	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/resource_vrfs"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/netascode/go-nd"
)

func TestAccVrfsResourceNetworkDependency(t *testing.T) {
	const name = "network_dependency"
	const address = "nd_vrfs." + name
	const description = "VRF removal dependency fixture"
	cfg, client, leafA := vrfsLifecycleSetup(t)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || cfg.ND.Switches[1] == leafA {
		t.Skip("nd.switches must contain two distinct independent leaves for the VRF dependency test")
	}
	fabric, leafB := cfg.ND.Fabric, cfg.ND.Switches[1]
	prefix := "TF_ACC_VRF_CLEAN_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum)) + "_"
	blue, keep, web := prefix+"BLUE", prefix+"KEEP", prefix+"WEB"
	switches := []string{leafA, leafB}
	t.Cleanup(func() {
		if t.Failed() {
			sweepVRFsByPrefixForTest(t, client, fabric, prefix, switches)
		}
	})

	blueVRF := vrfsLifecycleValue(description, leafA, "", true)
	blueVRF.AttachList[leafB] = resource_vrfs.NDFCAttachListValue{}
	keepVRF := vrfsLifecycleValue(description, leafB, "", true)
	var stepCount int
	configMap := map[string]string{"RscName": name, "UseProviderVariables": "true"}
	config := func(values map[string]resource_vrfs.NDFCVrfsValue) string {
		return vrfsConfigForStep(t, &stepCount, configMap, &resource_vrfs.NDFCVrfsModel{
			FabricName: fabric,
			Vrfs:       values,
		})
	}
	initial := config(map[string]resource_vrfs.NDFCVrfsValue{blue: blueVRF, keep: keepVRF})
	updated := config(map[string]resource_vrfs.NDFCVrfsValue{keep: keepVRF})

	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	listPath := fabricPath + "/networks"
	webPath := listPath + "/" + url.PathEscape(web)
	vrfRemovePath := fabricPath + "/vrfActions/remove"
	vrfAttachmentPath := fabricPath + "/vrfAttachments"
	cleanupActionPaths := []string{fabricPath + "/vrfActions/deploy", fabricPath + "/vrfActions/preview"}
	row := func(fabricName, networkName, vrfName, mode string) networksDefinitionResponse {
		return networksDefinitionResponse{FabricName: fabricName, NetworkName: networkName, VrfName: vrfName, NetworkMode: mode}
	}
	page := func(w http.ResponseWriter, network networksDefinitionResponse, total, remaining int) {
		writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
			"networks": []networksDefinitionResponse{network},
			"meta": map[string]any{
				"counts": map[string]int{"total": total, "remaining": remaining},
			},
		})
	}
	var trace struct {
		sync.Mutex
		mode      string
		reads     []string
		mutations []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint := req.URL.EscapedPath()
		if trace.mode == "" || t.Failed() || !strings.HasPrefix(endpoint, "/api/v1/manage/") {
			return false
		}
		if req.Method == http.MethodGet {
			if endpoint == listPath {
				query := req.URL.Query()
				offset := query.Get("offset")
				pageSize, err := strconv.Atoi(query.Get("max"))
				if len(query) != 3 || query.Get("sort") != "networkName:asc" || err != nil || pageSize < 1 {
					trace.reads = append(trace.reads, "unexpected list parameters: "+query.Encode())
					writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "invalid dependency fixture query"})
					return true
				}
				trace.reads = append(trace.reads, "list "+offset)
				switch {
				case trace.mode == "forbidden":
					writeVRFsProxyJSON(w, http.StatusForbidden, map[string]string{"message": "fixture denied Network list access"})
				case trace.mode == "counts":
					page(w, row(fabric, web, blue, "layer3"), 2, 0)
				case offset == "0":
					page(w, row(fabric, "TF_ACC_NO_VRF", "NA", "layer2"), 2, 1)
				case offset == "1" && trace.mode == "foreign":
					page(w, row("other_fabric", web, blue, "layer3"), 2, 0)
				case offset == "1" && trace.mode == "case":
					page(w, row(fabric, web, strings.ToLower(blue), "layer3"), 2, 0)
				case offset == "1":
					page(w, row(fabric, web, blue, "layer3"), 2, 0)
				default:
					writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "invalid dependency fixture offset"})
				}
				return true
			}
			if endpoint == webPath && trace.mode == "case" {
				trace.reads = append(trace.reads, "get WEB 200")
				writeVRFsProxyJSON(w, http.StatusOK, row(fabric, web, strings.ToLower(blue), "layer3"))
				return true
			}
			return false
		}
		if req.Method == http.MethodPost && strings.HasSuffix(endpoint, "/query") {
			return false
		}
		trace.mutations = append(trace.mutations, req.Method+" "+endpoint)
		if trace.mode == "stale" {
			raw, err := readNetworkPortRequest(req)
			var request struct {
				VRFNames    []string `json:"vrfNames"`
				SwitchIDs   []string `json:"switchIds"`
				Attachments []struct {
					VRFName  string `json:"vrfName"`
					SwitchID string `json:"switchId"`
					Attach   *bool  `json:"attach"`
				} `json:"attachments"`
			}
			if req.Method == http.MethodPost && err == nil && json.Unmarshal(raw, &request) == nil &&
				slices.Contains(trace.reads, "get WEB 404") {
				switch {
				case endpoint == vrfRemovePath && slices.Equal(request.VRFNames, []string{blue}):
					return false
				case endpoint == vrfAttachmentPath && len(request.Attachments) == len(switches):
					serials := make([]string, 0, len(switches))
					for _, pair := range request.Attachments {
						if pair.VRFName == blue && pair.Attach != nil && !*pair.Attach {
							serials = append(serials, pair.SwitchID)
						}
					}
					if slices.Equal(slices.Sorted(slices.Values(serials)), slices.Sorted(slices.Values(switches))) {
						return false
					}
				case slices.Contains(cleanupActionPaths, endpoint) && slices.Equal(request.VRFNames, []string{blue}) &&
					slices.Equal(slices.Sorted(slices.Values(request.SwitchIDs)), slices.Sorted(slices.Values(switches))):
					return false
				}
			}
		}
		writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture blocked an unexpected mutation"})
		return true
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if trace.mode != "" && resp.Request.Method == http.MethodGet && strings.Contains(resp.Request.URL.EscapedPath(), "/networks") {
			if resp.Request.URL.EscapedPath() == webPath {
				trace.reads = append(trace.reads, fmt.Sprintf("get WEB %d", resp.StatusCode))
			} else {
				trace.reads = append(trace.reads, "unexpected Network read: "+resp.Request.URL.EscapedPath())
			}
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	start := func(mode string) {
		trace.Lock()
		defer trace.Unlock()
		trace.mode, trace.reads, trace.mutations = mode, nil, nil
	}
	verify := func(wantReads []string, expectMutation bool) {
		trace.Lock()
		defer trace.Unlock()
		trace.mode = ""
		if !slices.Equal(trace.reads, wantReads) || (len(trace.mutations) > 0) != expectMutation {
			t.Fatalf("VRF dependency trace reads=%v writes=%v, expected reads=%v and mutation=%t",
				trace.reads, trace.mutations, wantReads, expectMutation)
		}
	}
	checkKeep := resource.ComposeTestCheckFunc(
		checkVRFDefinition(client, fabric, keep, description),
		checkVRFAttachment(client, fabric, keep, leafB, true, "", "deployed"),
	)
	checkBoth := resource.ComposeTestCheckFunc(
		checkVRFDefinition(client, fabric, blue, description),
		checkVRFAttachment(client, fabric, blue, leafA, true, "", "deployed"),
		checkVRFAttachment(client, fabric, blue, leafB, true, "", "deployed"),
		checkKeep,
	)
	verifyBlocked := func(reads ...string) {
		verify(reads, false)
		if err := checkBoth(nil); err != nil {
			t.Fatal(err)
		}
	}
	seed := func() {
		fabricAPI := api.NewFabricAPI(client, fabric)
		fabricAPI.FabricName = url.PathEscape(fabric)
		var remote struct {
			Name       string `json:"name"`
			Category   string `json:"category"`
			Management struct {
				Type string `json:"type"`
			} `json:"management"`
		}
		body, err := fabricAPI.Get(nd.NoLogPayload)
		if err != nil || json.Unmarshal(body, &remote) != nil || remote.Name != fabric || remote.Category != "fabric" ||
			(remote.Management.Type != "vxlanIbgp" && remote.Management.Type != "vxlanEbgp") {
			t.Fatal("could not verify standalone VXLAN dependency fixture fabric")
		}
		if _, err := createUnownedNetworkFixture(t, client, fabric, web, blue, remote.Management.Type, description); err != nil {
			t.Fatal(err)
		}
		for _, leaf := range switches {
			if err := checkNetworkAttachmentAbsentOrTerminal(client, fabric, web, leaf)(nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	diagnostic := func(title, detail string) *regexp.Regexp {
		return regexp.MustCompile(vrfsWrappedDiagnosticPattern(title) + `[\s\S]*` + vrfsWrappedDiagnosticPattern(detail))
	}
	blockedMessage := fmt.Sprintf("Cannot remove VRF %q from fabric %q because Network %q still references it. Remove the Network or move it to another VRF first, then retry.",
		blue, fabric, web)
	readMessage := fmt.Sprintf("Cannot verify Network references for VRFs scheduled for removal from fabric %q.", fabric)
	caseMessage := fmt.Sprintf("Cannot remove VRF %q from fabric %q because Network %q references it as %q with different letter case. Remove the Network or move it to another VRF first, then retry.",
		blue, fabric, web, strings.ToLower(blue))
	updateError := "Unable to Update VRFs"
	removeFromMapPlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
	}}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchesClean(t, client, fabric, switches)
			if err := checkVRFsAbsent(client, fabric, blue, keep)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkVRFsAbsent(client, fabric, blue, keep),
			checkNetworksAbsent(client, fabric, web),
		),
		Steps: []resource.TestStep{
			{Config: initial, Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(address, "vrfs.%", "2"), checkBoth)},
			{
				Config: updated, PlanOnly: true, ExpectNonEmptyPlan: true,
				PreConfig: func() { seed(); start("plan") },
			},
			{
				Config: updated, ConfigPlanChecks: removeFromMapPlan,
				PreConfig:   func() { verify(nil, false); start("block") },
				ExpectError: diagnostic(updateError, blockedMessage),
			},
			{
				Config: initial, Destroy: true,
				PreConfig:   func() { verifyBlocked("list 0", "list 1", "get WEB 200"); start("block") },
				ExpectError: diagnostic("Unable to Delete VRFs", blockedMessage),
			},
			{
				Config: initial, PlanOnly: true,
				PreConfig: func() { verifyBlocked("list 0", "list 1", "get WEB 200"); start("plan") },
			},
			{
				Config: updated, ConfigPlanChecks: removeFromMapPlan,
				PreConfig:   func() { verify(nil, false); start("case") },
				ExpectError: diagnostic(updateError, caseMessage),
			},
			{
				Config: updated, ConfigPlanChecks: removeFromMapPlan,
				PreConfig:   func() { verifyBlocked("list 0", "list 1", "get WEB 200"); start("foreign") },
				ExpectError: diagnostic(updateError, readMessage+" The Network list contained an invalid identity or a row from another fabric."),
			},
			{
				Config: updated, ConfigPlanChecks: removeFromMapPlan,
				PreConfig:   func() { verifyBlocked("list 0", "list 1"); start("counts") },
				ExpectError: diagnostic(updateError, readMessage+" Nexus Dashboard returned inconsistent Network list pagination."),
			},
			{
				Config: updated, ConfigPlanChecks: removeFromMapPlan,
				PreConfig:   func() { verifyBlocked("list 0"); start("forbidden") },
				ExpectError: diagnostic(updateError, readMessage+" Nexus Dashboard denied access to the Network list (HTTP 403)."),
			},
			{
				Config: updated, ConfigPlanChecks: removeFromMapPlan,
				PreConfig: func() {
					verifyBlocked("list 0")
					if err := removeUnownedNetworkFixture(client, fabric, web, blue, description); err != nil {
						t.Fatal(err)
					}
					start("stale")
				},
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						verify([]string{"list 0", "list 1", "get WEB 404"}, true)
						return nil
					},
					resource.TestCheckResourceAttr(address, "vrfs.%", "1"),
					checkVRFsAbsent(client, fabric, blue),
					checkKeep,
				),
			},
			{Config: updated, PlanOnly: true},
		},
	})
}
