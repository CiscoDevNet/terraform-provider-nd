// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/common/utils"
	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/deployment"
	"terraform-provider-nd/internal/manage/resource_networks"
	"terraform-provider-nd/internal/manage/resource_vrfs"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	nd "github.com/netascode/go-nd"
	"github.com/tidwall/gjson"
)

const (
	networksAcceptanceResourceName   = "nd_networks.definition_crud"
	networksAttachmentResourceName   = "nd_networks.attachment_cleanup"
	networksPrerequisiteResourceName = "nd_networks.update_vrf_prerequisite_scope"
	networksRetryResourceName        = "nd_networks.deploy_retry"
)

type networksDefinitionResponse struct {
	FabricName     string  `json:"fabricName"`
	NetworkName    string  `json:"networkName"`
	NetworkType    string  `json:"networkType"`
	VrfName        string  `json:"vrfName"`
	NetworkID      *int64  `json:"networkId"`
	VlanID         *int64  `json:"vlanId"`
	MulticastGroup *string `json:"multicastGroup"`
	NetworkMode    string  `json:"networkMode"`
	DisplayName    string  `json:"displayName"`
	NetworkStatus  string  `json:"networkStatus"`
	L2Data         struct {
		FabricData struct {
			MulticastGroup *string `json:"multicastGroup"`
		} `json:"fabricData"`
	} `json:"l2Data"`
}

func (response networksDefinitionResponse) multicastGroup() *string {
	if response.L2Data.FabricData.MulticastGroup != nil {
		return response.L2Data.FabricData.MulticastGroup
	}
	// Keep fixture compatibility with older controller simulations that put
	// this field at the definition root.
	return response.MulticastGroup
}

type networksAttachmentResponseItem struct {
	NetworkName string `json:"networkName"`
	SwitchID    string `json:"switchId"`
	SwitchName  string `json:"switchName"`
	Attached    *bool  `json:"attach"`
	Status      string `json:"status"`
	VlanID      *int64 `json:"vlanId"`
	Freeform    string `json:"extraConfig"`
}

type networksAttachmentResponse struct {
	Attachments []networksAttachmentResponseItem `json:"attachments"`
}

func networksDefinitionModel(fabricName, networkName, vrfName, displayName string, deploy bool, attachments map[string]resource_networks.NDFCAttachmentsValue) *resource_networks.NDFCNetworksModel {
	networks := map[string]resource_networks.NDFCNetworksValue{
		networkName: {
			VrfName:     vrfName,
			DisplayName: displayName,
			NetworkMode: "layer3",
			Deploy:      deploy,
			Attachments: attachments,
		},
	}
	var model *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&model, fabricName, false, networks)
	return model
}

func networksConfigForStep(t *testing.T, stepCount *int, resourceName string, vrf *resource_vrfs.NDFCVrfsModel, networks *resource_networks.NDFCNetworksModel) string {
	t.Helper()
	*stepCount++
	var output *string
	helper.GetTFConfigWithSingleResource(fmt.Sprintf("%s_%d", t.Name(), *stepCount), map[string]string{
		"RscName":              "network_prerequisite," + resourceName,
		"UseProviderVariables": "true",
		"NetworksDependsOn":    "nd_vrfs.network_prerequisite",
	}, []interface{}{vrf, networks}, &output)
	return *output
}

func networksPrerequisiteConfigForStep(t *testing.T, stepCount *int, vrf *resource_vrfs.NDFCVrfsModel) string {
	t.Helper()
	return vrfsConfigForStep(t, stepCount, map[string]string{
		"RscName": "network_prerequisite", "UseProviderVariables": "true",
	}, vrf)
}

func readNetworkDefinitionForTest(client *nd.Client, fabricName, name string) (networksDefinitionResponse, error) {
	var decoded networksDefinitionResponse
	ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
	defer cancel()
	request := api.NewNetworkAPI(client, fabricName).Definition(name)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := request.Get(opts.Mods(nil)...)
	err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), response, err)
	if err != nil {
		return decoded, fmt.Errorf("Network %q read check failed: %w", name, err)
	}
	if err := json.Unmarshal(response, &decoded); err != nil {
		return decoded, fmt.Errorf("Network %q read check returned malformed JSON", name)
	}
	return decoded, nil
}

const acceptanceReadTimeout = 30 * time.Second

func readNetworkAttachmentsForTest(client *nd.Client, fabricName, name, switchID string) ([]networksAttachmentResponseItem, error) {
	payload, err := json.Marshal(map[string]any{"networkNames": []string{name}, "switchIds": []string{switchID}})
	if err != nil {
		return nil, fmt.Errorf("Network attachment check payload failed: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
	defer cancel()
	request := api.NewNetworkAPI(client, fabricName).AttachmentQuery(0, 500)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := request.Post(payload, &opts)
	if err != nil {
		return nil, fmt.Errorf("Network %q attachment check failed: %w", name, err)
	}
	var decoded networksAttachmentResponse
	if err := json.Unmarshal([]byte(result.Raw), &decoded); err != nil {
		return nil, fmt.Errorf("Network %q attachment check returned malformed JSON", name)
	}
	return decoded.Attachments, nil
}

func checkNetworkDefinition(client *nd.Client, fabricName, name, vrfName, displayName, resourceName string, expectUnconfiguredVlan bool) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		response, err := readNetworkDefinitionForTest(client, fabricName, name)
		if err != nil {
			return err
		}
		if response.FabricName != fabricName || response.NetworkName != name || response.VrfName != vrfName || response.NetworkMode != "layer3" {
			return fmt.Errorf("Network %q returned mismatched fabric, name, VRF or mode", name)
		}
		if response.NetworkID == nil {
			return fmt.Errorf("Network %q did not return an allocated networkId", name)
		}
		if response.DisplayName != displayName {
			return fmt.Errorf("Network %q display name mismatch: got %q, expected %q", name, response.DisplayName, displayName)
		}
		resourceState := state.RootModule().Resources[resourceName]
		if resourceState == nil || resourceState.Primary == nil {
			return fmt.Errorf("Network %q Terraform resource state is missing", name)
		}
		attributes := resourceState.Primary.Attributes
		identity := "networks." + name
		if got, want := attributes[identity+".network_id"], fmt.Sprint(*response.NetworkID); got != want {
			return fmt.Errorf("Network %q Terraform network_id does not match exact API readback", name)
		}
		multicastGroup := response.multicastGroup()
		stateMulticast := attributes[identity+".multicast_group"]
		if multicastGroup == nil {
			if !terraformStateValueIsNull(stateMulticast) {
				return fmt.Errorf("Network %q Terraform multicast_group is set while the exact API readback is null", name)
			}
		} else if stateMulticast != *multicastGroup {
			return fmt.Errorf("Network %q Terraform multicast_group does not match exact API readback", name)
		}
		if expectUnconfiguredVlan {
			if multicastGroup == nil || strings.TrimSpace(*multicastGroup) == "" {
				return fmt.Errorf("Network %q exact API readback did not include an allocated multicastGroup", name)
			}
			if response.VlanID != nil {
				return fmt.Errorf("Network %q exact API readback unexpectedly includes vlanId for an unattached unconfigured definition", name)
			}
			if !terraformStateValueIsNull(attributes[identity+".vlan_id"]) {
				return fmt.Errorf("Network %q Terraform vlan_id is set for an unattached unconfigured definition", name)
			}
		}
		return nil
	}
}

func terraformStateValueIsNull(value string) bool {
	return value == "" || value == "null"
}

func checkNetworksAbsent(client *nd.Client, fabricName string, names ...string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		for _, name := range names {
			ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
			request := api.NewNetworkAPI(client, fabricName).Definition(name)
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			response, err := request.Get(opts.Mods(nil)...)
			err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), response, err)
			cancel()
			if errors.Is(err, ndapi.ErrNotFound) {
				continue
			}
			if err != nil {
				return fmt.Errorf("Network %q absence check failed: %w", name, err)
			}
			return fmt.Errorf("Network %q still exists", name)
		}
		return nil
	}
}

func checkNetworkAttachment(client *nd.Client, fabricName, name, switchID string, attached bool, status string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		rows, err := readNetworkAttachmentsForTest(client, fabricName, name, switchID)
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return fmt.Errorf("Network %q attachment check returned %d rows; expected one", name, len(rows))
		}
		row := rows[0]
		if row.NetworkName != name || row.SwitchID != switchID || row.Attached == nil || *row.Attached != attached || row.Status != status {
			return fmt.Errorf("Network %q attachment readback mismatch: attached=%v status=%q", name, row.Attached, row.Status)
		}
		return nil
	}
}

func TestAccNetworksResourceDefinitionCRUD(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_VRF_" + suffix
	networkName := "TF_ACC_NET_" + suffix
	var stepCount int
	var networkModel *resource_networks.NDFCNetworksModel
	var createdModel *resource_networks.NDFCNetworksModel
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, cfg.ND.Fabric, networkName),
			checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{
				Config: func() string {
					vrf := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Networks CRUD prerequisite"})
					networkModel = networksDefinitionModel(cfg.ND.Fabric, networkName, vrfName, "", false, nil)
					createdModel = networkModel
					return networksConfigForStep(t, &stepCount, "definition_crud", vrf, networkModel)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(networksAcceptanceResourceName, "id"),
					resource.TestCheckResourceAttrSet(networksAcceptanceResourceName, "networks."+networkName+".network_id"),
					resource.TestCheckResourceAttr(networksAcceptanceResourceName, "networks.%", "1"),
					resource.ComposeTestCheckFunc(NetworksModelHelperStateCheck(networksAcceptanceResourceName, *createdModel, path.Empty())...),
					checkNetworkDefinition(client, cfg.ND.Fabric, networkName, vrfName, networkName, networksAcceptanceResourceName, true),
				),
			},
			{
				Config:             networksConfigForStep(t, &stepCount, "definition_crud", vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Networks CRUD prerequisite"}), networkModel),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					vrf := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Networks CRUD prerequisite"})
					networkModel = networksDefinitionModel(cfg.ND.Fabric, networkName, vrfName, "NetworksAcceptanceUpdate", false, nil)
					return networksConfigForStep(t, &stepCount, "definition_crud", vrf, networkModel)
				}(),
				Check: resource.ComposeTestCheckFunc(
					checkNetworkDefinition(client, cfg.ND.Fabric, networkName, vrfName, "NetworksAcceptanceUpdate", networksAcceptanceResourceName, false),
				),
			},
			{
				Config:             networksConfigForStep(t, &stepCount, "definition_crud", vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Networks CRUD prerequisite"}), networkModel),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					vrf := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Networks CRUD prerequisite"})
					networkModel = networksDefinitionModel(cfg.ND.Fabric, networkName, vrfName, "", false, nil)
					helper.GenerateNetworksObject(&networkModel, cfg.ND.Fabric, false, map[string]resource_networks.NDFCNetworksValue{})
					return networksConfigForStep(t, &stepCount, "definition_crud", vrf, networkModel)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(networksAcceptanceResourceName, "networks.%", "0"),
					resource.TestCheckResourceAttrSet(networksAcceptanceResourceName, "id"),
					checkNetworksAbsent(client, cfg.ND.Fabric, networkName),
					checkVRFDefinition(client, cfg.ND.Fabric, vrfName, "Networks CRUD prerequisite"),
				),
			},
			{
				Config:             networksConfigForStep(t, &stepCount, "definition_crud", vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Networks CRUD prerequisite"}), networkModel),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccNetworksResourceDefinitionReplacement(t *testing.T) {
	cfg := helper.GetConfig("global")
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	name, vrfName := "TF_ACC_NET_REPLACE_"+suffix, "TF_ACC_NET_REPLACE_VRF_"+suffix
	const label = "definition_replacement"
	const address = "nd_networks." + label
	vrf := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Network replacement prerequisite"})
	initial := networksDefinitionModel(fabric, name, vrfName, "NetworkBeforeReplacement", false, nil)
	replacement := networksDefinitionModel(fabric, name, vrfName, "", false, nil)
	var initialID, networkID int64
	definition := replacement.Networks[name]
	definition.NetworkId = int64Ptr(1)
	replacement.Networks[name] = definition
	var step int
	initialConfig := networksConfigForStep(t, &step, label, vrf, initial)
	replacementConfig := networksConfigForStep(t, &step, label, vrf, replacement)
	const placeholder = "      network_id = 1"
	if strings.Count(replacementConfig, placeholder) != 1 {
		t.Fatal("replacement fixture does not contain a single Network VNI field")
	}
	replacementConfig = `variable "network_replacement_id" { type = number }` + "\n" +
		strings.Replace(replacementConfig, placeholder, "      network_id = var.network_replacement_id", 1)

	base := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := base + "/networks"
	exactPath := createPath + "/" + url.PathEscape(name)
	removePath := base + "/networkActions/remove"
	var mu sync.Mutex
	var track, waitForRemoval bool
	var exactReadObserved bool
	var actions []string
	var creates []json.RawMessage
	var traceError error
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		mu.Lock()
		defer mu.Unlock()
		if !track {
			return false
		}
		path := req.URL.EscapedPath()
		switch {
		case req.Method == http.MethodPost && path == createPath:
			actions = append(actions, "create")
			raw, err := readNetworkPortRequest(req)
			if err == nil {
				creates, err = networkDefinitionRowsFromCreateJSON(raw)
			}
			if err != nil {
				traceError = fmt.Errorf("could not inspect replacement create: %w", err)
				return false
			}
			// Keep evidence from the original request. Do not forward
			// synthetic opaque values if the provider improperly copies them.
			if len(creates) == 1 {
				var forwarded map[string]any
				if err := json.Unmarshal(creates[0], &forwarded); err != nil {
					traceError = err
					return false
				}
				if forwarded["networkName"] == name {
					setNetworkOpaqueFields(forwarded, networkOpaqueL2Fields{})
					body, err := json.Marshal(map[string]any{"networks": []any{forwarded}})
					if err != nil {
						traceError = err
						return false
					}
					setNetworkDefinitionProxyRequest(req, body)
				}
			}
		case req.Method == http.MethodPost && path == removePath:
			actions = append(actions, "remove")
			waitForRemoval = true
			raw, err := readNetworkPortRequest(req)
			var remove struct {
				Networks []string `json:"networkNames"`
			}
			if err != nil || json.Unmarshal(raw, &remove) != nil || !slices.Equal(remove.Networks, []string{name}) {
				traceError = fmt.Errorf("replacement remove did not target the exact Network")
			}
		case req.Method == http.MethodPut && strings.HasPrefix(path, createPath+"/"),
			req.Method == http.MethodPost && (path == base+"/networkAttachments" || path == base+"/networkActions/deploy"):
			actions = append(actions, req.Method+" "+path)
		}
		return false
	}, func(resp *http.Response) error {
		mu.Lock()
		defer mu.Unlock()
		if !track || resp.Request == nil || resp.Request.Method != http.MethodGet || resp.Request.URL.EscapedPath() != exactPath {
			return nil
		}
		if resp.StatusCode == http.StatusNotFound && waitForRemoval {
			waitForRemoval = false
			actions = append(actions, "confirmed removed")
		}
		if resp.StatusCode == http.StatusOK && len(actions) == 0 {
			// The observation contains opaque keys that belong to the old
			// definition. A replacement must leave both keys out of its POST.
			return mutateVRFsProxyJSON(resp, func(row map[string]any) error {
				exactReadObserved = row["networkName"] == name && row["fabricName"] == fabric
				setNetworkOpaqueFields(row, networkOpaqueL2Fields{
					rtAutoPresent: true, rtAuto: "false", enableIRPresent: true, enableIR: "true",
				})
				return nil
			})
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	var networkType string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, name), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: initialConfig, Check: func(state *terraform.State) error {
				row, err := readNetworkDefinitionForTest(client, fabric, name)
				if err != nil {
					return err
				}
				if row.NetworkID == nil || row.NetworkType == "" {
					return fmt.Errorf("initial Network must have an allocated ID and type")
				}
				initialID, networkType = *row.NetworkID, row.NetworkType
				return checkNetworkDefinition(client, fabric, name, vrfName, "NetworkBeforeReplacement", address, true)(state)
			}},
			{Config: replacementConfig,
				PreConfig: func() {
					ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
					defer cancel()
					opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
					path := "/manage/fabrics/" + url.PathEscape(fabric) + "/networkPreInformation"
					raw, err := client.GetRawJson(path, opts.Mods(nil)...)
					if err != nil {
						t.Fatalf("Network replacement VNI proposal failed: %v", err)
					}
					proposed := gjson.GetBytes(raw, "l2Vni")
					networkID = proposed.Int()
					if !gjson.ValidBytes(raw) || networkID < 1 || networkID > 16777214 || networkID == initialID {
						t.Fatal("Nexus Dashboard returned no distinct valid Network replacement VNI proposal")
					}
					t.Setenv("TF_VAR_network_replacement_id", strconv.FormatInt(networkID, 10))
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
					vrfsPlanCheckFunc(func() {
						mu.Lock()
						defer mu.Unlock()
						track = true
					}),
				}},
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						track = false
						want := []string{"remove", "confirmed removed", "create"}
						if traceError != nil {
							return traceError
						}
						if !exactReadObserved || !slices.Equal(actions, want) || len(creates) != 1 {
							return fmt.Errorf("Network replacement actions = %v (%d create rows), want %v", actions, len(creates), want)
						}
						body := gjson.ParseBytes(creates[0])
						if body.Get("fabricName").String() != fabric || body.Get("networkName").String() != name ||
							body.Get("networkType").String() != networkType || body.Get("networkMode").String() != "layer3" ||
							body.Get("vrfName").String() != vrfName || body.Get("networkId").Int() != networkID {
							return fmt.Errorf("replacement create definition has incorrect API identity or configured networkId")
						}
						return checkNetworkDefinitionWireKeys(body, "fabricName", "networkName", "networkType", "networkMode", "vrfName", "networkId")
					},
					checkNetworkDefinition(client, fabric, name, vrfName, name, address, true),
					func(state *terraform.State) error {
						return resource.TestCheckResourceAttr(address, "networks."+name+".network_id", strconv.FormatInt(networkID, 10))(state)
					},
				),
			},
			{Config: replacementConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceDefinitionReplacementRejectsUnsupportedMode(t *testing.T) {
	cfg, client, leaf := vrfsLifecycleSetup(t)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	name, sibling, vrfName := "TF_ACC_NET_MODE_A_"+suffix, "TF_ACC_NET_MODE_B_"+suffix, "TF_ACC_NET_MODE_VRF_"+suffix
	const label = "definition_replacement_mode"
	const address = "nd_networks." + label
	vrf := vrfsAttachmentModel(fabric, vrfName, leaf, true, "", false, true)
	attachments := map[string]resource_networks.NDFCAttachmentsValue{leaf: {}}
	retained := networksDefinitionModel(fabric, sibling, vrfName, sibling, true, attachments)
	initial := networksDefinitionModel(fabric, name, vrfName, name, true, attachments)
	initial.Networks[sibling] = retained.Networks[sibling]
	var step int
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &step, vrf)
	initialConfig := networksConfigForStep(t, &step, label, vrf, initial)
	retainedConfig := networksConfigForStep(t, &step, label, vrf, retained)
	replacement := initial.Networks[name]
	replacement.NetworkId = int64Ptr(1)
	initial.Networks[name] = replacement
	replacementConfig := networksConfigForStep(t, &step, label, vrf, initial)
	const placeholder = "      network_id = 1"
	if strings.Count(replacementConfig, placeholder) != 1 {
		t.Fatal("replacement fixture must contain one explicit Network VNI")
	}
	replacementConfig = "variable \"network_replacement_id\" { type = number }\n" +
		strings.Replace(replacementConfig, placeholder, "      network_id = var.network_replacement_id", 1)

	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	type observation struct {
		name, field, value string
		explicitRemoval    bool
	}
	type cleanupQuery struct{}
	var trace struct {
		sync.Mutex
		observation
		observed, terminal, removed bool
		writes                      []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint := req.URL.EscapedPath()
		operation, sameFabric := strings.CutPrefix(endpoint, fabricPath)
		if trace.name == "" || t.Failed() || req.Method == http.MethodGet || !strings.HasPrefix(endpoint, "/api/v1/manage/") {
			return false
		}
		if req.Method == http.MethodPost && sameFabric {
			switch operation {
			case "/vrfAttachments/query":
				return false
			case "/networkAttachments/query":
				if trace.explicitRemoval && slices.Contains(trace.writes, "POST "+fabricPath+"/networkActions/deploy") {
					raw, err := readNetworkPortRequest(req)
					var scope struct {
						Networks []string `json:"networkNames"`
						Switches []string `json:"switchIds"`
					}
					if err == nil && json.Unmarshal(raw, &scope) == nil &&
						slices.Equal(scope.Networks, []string{trace.name}) && slices.Equal(scope.Switches, []string{leaf}) {
						*req = *req.WithContext(context.WithValue(req.Context(), cleanupQuery{}, true))
					}
				}
				return false
			}
		}
		trace.writes = append(trace.writes, req.Method+" "+endpoint)
		if trace.explicitRemoval && sameFabric && req.Method == http.MethodPost &&
			shippedNetworkExampleMutationMatches(req, operation, trace.name, vrfName, leaf) {
			switch operation {
			case "/networkAttachments":
				raw, err := readNetworkPortRequest(req)
				if err == nil && gjson.GetBytes(raw, "attachments.0.attach").Type == gjson.False {
					return false
				}
			case "/networkActions/deploy", "/networkActions/preview":
				return false
			case "/networkActions/remove":
				if trace.terminal {
					return false
				}
			}
		}
		writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "Fixture blocked unexpected Network mutation"})
		return true
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if trace.name == "" || t.Failed() {
			return nil
		}
		endpoint := resp.Request.URL.EscapedPath()
		if resp.Request.Method == http.MethodGet && endpoint == fabricPath+"/networks/"+url.PathEscape(trace.name) {
			if resp.StatusCode == http.StatusNotFound && trace.explicitRemoval && trace.terminal {
				trace.removed = true
			}
			if resp.StatusCode == http.StatusOK {
				return mutateVRFsProxyJSON(resp, func(row map[string]any) error {
					if row["fabricName"] != fabric || row["networkName"] != trace.name ||
						row["networkMode"] != "layer3" || row["vrfName"] != vrfName {
						return fmt.Errorf("replacement fixture exact GET did not match the disposable Network")
					}
					row[trace.field] = trace.value
					trace.observed = true
					return nil
				})
			}
		}
		if resp.StatusCode != http.StatusOK || resp.Request.Context().Value(cleanupQuery{}) != true {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(data map[string]any) error {
			rows, ok := data["attachments"].([]any)
			if !ok {
				return fmt.Errorf("Network cleanup response has no attachments array")
			}
			if len(rows) == 0 {
				trace.terminal = true
				return nil
			}
			if len(rows) != 1 {
				return nil
			}
			row, ok := rows[0].(map[string]any)
			if ok && row["networkName"] == trace.name && row["switchId"] == leaf && row["attach"] == false && row["status"] == "notApplicable" {
				trace.terminal = true
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.
	arm := func(want observation, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(address, action),
			plancheck.ExpectResourceAction("nd_vrfs.network_prerequisite", plancheck.ResourceActionNoop),
			vrfsPlanCheckFunc(func() {
				trace.Lock()
				defer trace.Unlock()
				trace.observation = want
				trace.observed, trace.terminal, trace.removed = false, false, false
				trace.writes = nil
			}),
		}}
	}
	verifyTrace := func(_ *terraform.State) error {
		trace.Lock()
		defer trace.Unlock()
		actual := trace.observation
		trace.observation = observation{}
		if !trace.observed {
			return fmt.Errorf("Network %q Apply did not consume an exact GET reporting %s=%q", actual.name, actual.field, actual.value)
		}
		if actual.explicitRemoval {
			want := []string{"POST " + fabricPath + "/networkAttachments", "POST " + fabricPath + "/networkActions/deploy",
				"POST " + fabricPath + "/networkActions/preview", "POST " + fabricPath + "/networkActions/remove"}
			if !slices.Equal(trace.writes, want) || !trace.terminal || !trace.removed {
				return fmt.Errorf("Network %q explicit removal requests %v, terminal attachment=%t, GET 404=%t; expected %v and both confirmations",
					actual.name, trace.writes, trace.terminal, trace.removed, want)
			}
			t.Logf("Verified exact detach, cleanup and GET 404 for Network %q", actual.name)
		} else {
			if len(trace.writes) != 0 {
				return fmt.Errorf("Network %q rejected replacement attempted mutations: %v", actual.name, trace.writes)
			}
			t.Logf("Verified replacement refusal for Network %q with %s=%q and zero mutation attempts", actual.name, actual.field, actual.value)
		}
		return nil
	}
	networkIDs := make(map[string]int64, 2)
	checkOriginal := func(target string) resource.TestCheckFunc {
		return func(state *terraform.State) error {
			row, err := readNetworkDefinitionForTest(client, fabric, target)
			if err != nil {
				return err
			}
			if row.FabricName != fabric || row.NetworkName != target || row.NetworkMode != "layer3" ||
				row.VrfName != vrfName || row.NetworkID == nil || *row.NetworkID != networkIDs[target] {
				return fmt.Errorf("Network %q exact definition or allocation changed", target)
			}
			return checkNetworkAttachment(client, fabric, target, leaf, true, "deployed")(state)
		}
	}
	checkVRF := checkVRFAttachment(client, fabric, vrfName, leaf, true, "", "deployed")
	verifyRejected := func() {
		if err := resource.ComposeTestCheckFunc(verifyTrace, checkOriginal(name), checkOriginal(sibling), checkVRF)(nil); err != nil {
			t.Fatal(err)
		}
	}
	diagnostic := regexp.MustCompile(vrfsWrappedDiagnosticPattern(
		fmt.Sprintf("Network %q is not a writable layer3 Network in an ordinary VRF", name),
	))
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchReady(t, client, fabric, leaf)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, name, sibling), checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig, Check: checkVRF},
			{Config: initialConfig, Check: func(state *terraform.State) error {
				for _, target := range []string{name, sibling} {
					row, err := readNetworkDefinitionForTest(client, fabric, target)
					if err != nil {
						return err
					}
					if row.NetworkID == nil {
						return fmt.Errorf("Network %q has no allocated ID", target)
					}
					networkIDs[target] = *row.NetworkID
				}
				return resource.ComposeTestCheckFunc(checkOriginal(name), checkOriginal(sibling), checkVRF)(state)
			}},
			{
				Config: replacementConfig,
				PreConfig: func() {
					ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
					defer cancel()
					opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
					raw, err := client.GetRawJson("/manage/fabrics/"+url.PathEscape(fabric)+"/networkPreInformation", opts.Mods(nil)...)
					if err != nil {
						t.Fatalf("replacement VNI proposal failed: %v", err)
					}
					id := gjson.GetBytes(raw, "l2Vni").Int()
					if !gjson.ValidBytes(raw) || id < 1 || id > 16777214 || id == networkIDs[name] || id == networkIDs[sibling] {
						t.Fatal("Nexus Dashboard returned no distinct valid replacement VNI proposal")
					}
					t.Setenv("TF_VAR_network_replacement_id", strconv.FormatInt(id, 10))
				},
				ConfigPlanChecks: arm(observation{name: name, field: "networkMode", value: "layer2"}, plancheck.ResourceActionUpdate),
				ExpectError:      diagnostic,
			},
			{
				Config: replacementConfig, PreConfig: verifyRejected,
				ConfigPlanChecks: arm(observation{name: name, field: "vrfName", value: "NA"}, plancheck.ResourceActionUpdate),
				ExpectError:      diagnostic,
			},
			{
				Config: retainedConfig, PreConfig: verifyRejected,
				ConfigPlanChecks: arm(observation{name: name, field: "networkMode", value: "layer2", explicitRemoval: true}, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(verifyTrace, checkNetworksAbsent(client, fabric, name), checkOriginal(sibling), checkVRF,
					resource.TestCheckResourceAttr(address, "networks.%", "1")),
			},
			{Config: retainedConfig, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config:           prerequisiteConfig,
				ConfigPlanChecks: arm(observation{name: sibling, field: "vrfName", value: "NA", explicitRemoval: true}, plancheck.ResourceActionDestroy),
				Check:            resource.ComposeTestCheckFunc(verifyTrace, checkNetworksAbsent(client, fabric, name, sibling), checkVRF),
			},
			{Config: prerequisiteConfig, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccNetworksResourceAttachmentDeployCleanup(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks attachment acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the Networks attachment acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	switchID := cfg.ND.Switches[0]
	requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_ATTACH_VRF_" + suffix
	networkName := "TF_ACC_NET_ATTACH_" + suffix
	var stepCount int
	var networkModel *resource_networks.NDFCNetworksModel
	attachment := resource_networks.NDFCAttachmentsValue{}
	prerequisite := vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, true)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, cfg.ND.Fabric, networkName),
			checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{
				Config: networksPrerequisiteConfigForStep(t, &stepCount, prerequisite),
				Check:  checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "deployed"),
			},
			{
				Config: func() string {
					vrf := vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, true)
					networkModel = networksDefinitionModel(cfg.ND.Fabric, networkName, vrfName, "NetworksAttachmentDeploy", true, map[string]resource_networks.NDFCAttachmentsValue{switchID: attachment})
					return networksConfigForStep(t, &stepCount, "attachment_cleanup", vrf, networkModel)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(networksAttachmentResourceName, "networks."+networkName+".attachments."+switchID+".attach_state", "deployed"),
					checkNetworkDefinition(client, cfg.ND.Fabric, networkName, vrfName, "NetworksAttachmentDeploy", networksAttachmentResourceName, false),
					checkNetworkAttachment(client, cfg.ND.Fabric, networkName, switchID, true, "deployed"),
				),
			},
			{
				Config:             networksConfigForStep(t, &stepCount, "attachment_cleanup", vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, true), networkModel),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					vrf := vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, true)
					networkModel = networksDefinitionModel(cfg.ND.Fabric, networkName, vrfName, "NetworksAttachmentDeploy", true, map[string]resource_networks.NDFCAttachmentsValue{})
					return networksConfigForStep(t, &stepCount, "attachment_cleanup", vrf, networkModel)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(networksAttachmentResourceName, "networks."+networkName+".attachments.%", "0"),
					checkNetworkDefinition(client, cfg.ND.Fabric, networkName, vrfName, "NetworksAttachmentDeploy", networksAttachmentResourceName, false),
					checkNetworkAttachment(client, cfg.ND.Fabric, networkName, switchID, false, "notApplicable"),
				),
			},
			{
				Config:             networksConfigForStep(t, &stepCount, "attachment_cleanup", vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, true), networkModel),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					vrf := vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, true)
					helper.GenerateNetworksObject(&networkModel, cfg.ND.Fabric, false, map[string]resource_networks.NDFCNetworksValue{})
					return networksConfigForStep(t, &stepCount, "attachment_cleanup", vrf, networkModel)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(networksAttachmentResourceName, "networks.%", "0"),
					checkNetworksAbsent(client, cfg.ND.Fabric, networkName),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "deployed"),
				),
			},
		},
	})
}

func TestAccNetworksResourceUpdateVRFPrerequisiteScope(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks prerequisite acceptance test")
	}
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[0] == "" || cfg.ND.Switches[1] == "" || cfg.ND.Switches[0] == cfg.ND.Switches[1] {
		t.Skip("nd.switches must contain two independent switch serials for the Networks prerequisite acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	switchA, switchB := cfg.ND.Switches[0], cfg.ND.Switches[1]
	requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchA)
	requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchB)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfA, vrfB := "TF_ACC_NET_SCOPE_VRF_A_"+suffix, "TF_ACC_NET_SCOPE_VRF_B_"+suffix
	networkA, networkB, networkC := "TF_ACC_NET_SCOPE_A_"+suffix, "TF_ACC_NET_SCOPE_B_"+suffix, "TF_ACC_NET_SCOPE_C_"+suffix
	basePath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric)
	deployPath := basePath + "/networkActions/deploy"
	queryPath := basePath + "/vrfAttachments/query"

	type vrfQuery struct {
		VRFNames  []string `json:"vrfNames"`
		SwitchIDs []string `json:"switchIds"`
	}
	var queryMu sync.Mutex
	var prerequisiteQueries []vrfQuery
	var prerequisiteDefinitionGets = make(map[string]int)
	var failNextPrerequisite atomic.Bool
	var failedPrerequisiteSeen atomic.Bool
	var failedUpdateMutationCount atomic.Int64
	var trackFailedUpdateMutations atomic.Bool
	var capturePrerequisiteTrace atomic.Bool
	var captureFabricReadTrace atomic.Bool
	var updateFabricReadCount atomic.Int64
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		isNetworkMutation := path == basePath+"/networks" && req.Method == http.MethodPost ||
			strings.HasPrefix(path, basePath+"/networks/") && (req.Method == http.MethodPut || req.Method == http.MethodDelete) ||
			path == basePath+"/networkAttachments" && req.Method == http.MethodPost ||
			path == basePath+"/networkActions/remove" && req.Method == http.MethodPost ||
			path == deployPath && req.Method == http.MethodPost
		if isNetworkMutation && trackFailedUpdateMutations.Load() {
			failedUpdateMutationCount.Add(1)
		}
		if isNetworkMutation && capturePrerequisiteTrace.Load() {
			capturePrerequisiteTrace.Store(false)
		}
		if captureFabricReadTrace.Load() && req.Method == http.MethodGet && path == basePath {
			updateFabricReadCount.Add(1)
		}
		if capturePrerequisiteTrace.Load() && req.Method == http.MethodGet && strings.HasPrefix(path, basePath+"/vrfs/") {
			name, err := url.PathUnescape(strings.TrimPrefix(path, basePath+"/vrfs/"))
			if err == nil {
				queryMu.Lock()
				prerequisiteDefinitionGets[name]++
				queryMu.Unlock()
			}
		}
		if path == queryPath && req.Method == http.MethodPost {
			body, err := io.ReadAll(req.Body)
			if err != nil {
				return false
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			var payload vrfQuery
			if json.Unmarshal(body, &payload) != nil {
				return false
			}
			if capturePrerequisiteTrace.Load() && len(payload.SwitchIDs) > 0 {
				queryMu.Lock()
				prerequisiteQueries = append(prerequisiteQueries, payload)
				queryMu.Unlock()
			}
			if len(payload.VRFNames) == 1 && payload.VRFNames[0] == vrfB && len(payload.SwitchIDs) > 0 &&
				failNextPrerequisite.CompareAndSwap(true, false) {
				failedPrerequisiteSeen.Store(true)
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
					"attachments": []any{}, "meta": map[string]any{"counts": map[string]int{"total": 0, "remaining": 0}},
				})
				return true
			}
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	var stepCount int
	vrfValues := map[string]resource_vrfs.NDFCVrfsValue{
		vrfA: {Deploy: true, AttachList: map[string]resource_vrfs.NDFCAttachListValue{switchA: {}}},
		vrfB: {Deploy: true, AttachList: map[string]resource_vrfs.NDFCAttachListValue{switchA: {}, switchB: {}}},
	}
	var vrfModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&vrfModel, cfg.ND.Fabric, false, vrfValues)
	render := func(updated bool) string {
		networkAValue := resource_networks.NDFCNetworksValue{
			VrfName: vrfA, DisplayName: "NetworksPrerequisiteA", NetworkMode: "layer3", Deploy: true,
			Attachments: map[string]resource_networks.NDFCAttachmentsValue{switchA: {FreeformConfig: "! TF_ACC_NET_SCOPE_A_" + suffix}},
		}
		networkBFreeform, networkBVRF := "! TF_ACC_NET_SCOPE_B_ORIGINAL_"+suffix, vrfB
		if updated {
			networkAValue.VrfName = vrfB
			networkBFreeform = "! TF_ACC_NET_SCOPE_B_UPDATED_" + suffix
		}
		networkValues := map[string]resource_networks.NDFCNetworksValue{
			networkA: networkAValue,
			networkB: {
				VrfName: networkBVRF, DisplayName: "NetworksPrerequisiteB", NetworkMode: "layer3", Deploy: true,
				Attachments: map[string]resource_networks.NDFCAttachmentsValue{switchB: {FreeformConfig: networkBFreeform}},
			},
			networkC: {
				VrfName: vrfA, DisplayName: "NetworksPrerequisiteC", NetworkMode: "layer3", Deploy: true,
				Attachments: map[string]resource_networks.NDFCAttachmentsValue{switchA: {FreeformConfig: "! TF_ACC_NET_SCOPE_C_" + suffix}},
			},
		}
		var networkModel *resource_networks.NDFCNetworksModel
		helper.GenerateNetworksObject(&networkModel, cfg.ND.Fabric, false, networkValues)
		return networksConfigForStep(t, &stepCount, "update_vrf_prerequisite_scope", vrfModel, networkModel)
	}
	initialConfig := render(false)
	updatedConfig := render(true)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, cfg.ND.Fabric, networkA, networkB, networkC),
			checkVRFsAbsent(client, cfg.ND.Fabric, vrfA, vrfB),
		),
		Steps: []resource.TestStep{
			{
				Config: networksPrerequisiteConfigForStep(t, &stepCount, vrfModel),
				Check: resource.ComposeTestCheckFunc(
					checkVRFAttachment(client, cfg.ND.Fabric, vrfA, switchA, true, "", "deployed"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfB, switchA, true, "", "deployed"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfB, switchB, true, "", "deployed"),
				),
			},
			{
				Config: initialConfig,
				Check: resource.ComposeTestCheckFunc(
					checkNetworkDefinition(client, cfg.ND.Fabric, networkA, vrfA, "NetworksPrerequisiteA", networksPrerequisiteResourceName, false),
					checkNetworkDefinition(client, cfg.ND.Fabric, networkB, vrfB, "NetworksPrerequisiteB", networksPrerequisiteResourceName, false),
					checkNetworkDefinition(client, cfg.ND.Fabric, networkC, vrfA, "NetworksPrerequisiteC", networksPrerequisiteResourceName, false),
				),
			},
			{
				Config: updatedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(func() {
						trackFailedUpdateMutations.Store(true)
						failNextPrerequisite.Store(true)
					})},
				},
				ExpectError: regexp.MustCompile("Attach and deploy the VRF before deploying the Network"),
			},
			{
				Config: updatedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(func() {
						trackFailedUpdateMutations.Store(false)
						capturePrerequisiteTrace.Store(true)
						captureFabricReadTrace.Store(true)
					})},
				},
				Check: resource.ComposeTestCheckFunc(
					checkNetworkDefinition(client, cfg.ND.Fabric, networkA, vrfB, "NetworksPrerequisiteA", networksPrerequisiteResourceName, false),
					checkNetworkDefinition(client, cfg.ND.Fabric, networkB, vrfB, "NetworksPrerequisiteB", networksPrerequisiteResourceName, false),
					checkNetworkDefinition(client, cfg.ND.Fabric, networkC, vrfA, "NetworksPrerequisiteC", networksPrerequisiteResourceName, false),
					checkNetworkAttachment(client, cfg.ND.Fabric, networkA, switchA, true, "deployed"),
					checkNetworkAttachment(client, cfg.ND.Fabric, networkB, switchB, true, "deployed"),
					checkNetworkAttachment(client, cfg.ND.Fabric, networkC, switchA, true, "deployed"),
					func(_ *terraform.State) error {
						queryMu.Lock()
						queries := append([]vrfQuery(nil), prerequisiteQueries...)
						definitionGets := make(map[string]int, len(prerequisiteDefinitionGets))
						for name, count := range prerequisiteDefinitionGets {
							definitionGets[name] = count
						}
						queryMu.Unlock()
						fabricReads := updateFabricReadCount.Load()
						captureFabricReadTrace.Store(false)
						if len(queries) != 1 {
							return fmt.Errorf("expected one scoped VRF prerequisite query during Update, got %d", len(queries))
						}
						if !failedPrerequisiteSeen.Load() {
							return fmt.Errorf("the failed update did not reach the targeted prerequisite response")
						}
						if len(definitionGets) != 1 || definitionGets[vrfB] != len(queries) {
							return fmt.Errorf("expected exact prerequisite VRF B definition reads matching attachment queries, got %v", definitionGets)
						}
						if fabricReads != int64(len(queries)) {
							return fmt.Errorf("expected one fabric read during Network Update, got %d for %d prerequisite queries", fabricReads, len(queries))
						}
						for _, query := range queries {
							if !slices.Equal(query.VRFNames, []string{vrfB}) {
								return fmt.Errorf("prerequisite query included unrelated VRFs: %v", query.VRFNames)
							}
							gotSwitches := slices.Clone(query.SwitchIDs)
							slices.Sort(gotSwitches)
							wantSwitches := []string{switchA, switchB}
							slices.Sort(wantSwitches)
							if !slices.Equal(gotSwitches, wantSwitches) {
								return fmt.Errorf("prerequisite query did not cover both retained desired switch pairs: %v", gotSwitches)
							}
						}
						if failedUpdateMutationCount.Load() != 0 {
							return fmt.Errorf("failed prerequisite update issued %d Network mutations before stopping", failedUpdateMutationCount.Load())
						}
						return nil
					},
				),
			},
			{
				Config:             updatedConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccNetworksResourceDeployRetryRecord(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the NetworksRetry acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the NetworksRetry acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	switchID := cfg.ND.Switches[0]
	requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_RETRY_VRF_" + suffix
	networkName := "TF_ACC_NET_RETRY_" + suffix
	deployPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric) + "/networkActions/deploy"
	var rejectDeploy atomic.Bool
	rejectDeploy.Store(true)
	var deployCalls atomic.Int64
	var badDeployScopes atomic.Int64
	var unexpectedRetryMutations atomic.Int64
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if req.URL.EscapedPath() == deployPath && req.Method == http.MethodPost {
			deployCalls.Add(1)
			body, err := io.ReadAll(req.Body)
			if err != nil {
				badDeployScopes.Add(1)
				return false
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			var payload struct {
				NetworkNames []string `json:"networkNames"`
				SwitchIDs    []string `json:"switchIds"`
			}
			if json.Unmarshal(body, &payload) != nil || len(payload.NetworkNames) != 1 || payload.NetworkNames[0] != networkName || len(payload.SwitchIDs) != 1 || payload.SwitchIDs[0] != switchID {
				badDeployScopes.Add(1)
			} else {
				if rejectDeploy.CompareAndSwap(true, false) {
					writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"errorMessage": "synthetic first deploy rejection"})
					return true
				}
			}
		}
		path := req.URL.EscapedPath()
		basePath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric)
		mutating := path == basePath+"/networks" && req.Method == http.MethodPost ||
			strings.HasPrefix(path, basePath+"/networks/") && (req.Method == http.MethodPut || req.Method == http.MethodDelete) ||
			path == basePath+"/networkAttachments" && req.Method == http.MethodPost ||
			path == basePath+"/networkActions/remove" && req.Method == http.MethodPost
		if !rejectDeploy.Load() && mutating {
			unexpectedRetryMutations.Add(1)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	var stepCount int
	var networkModel *resource_networks.NDFCNetworksModel
	prerequisite := vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, true)
	config := func() string {
		networkModel = networksDefinitionModel(cfg.ND.Fabric, networkName, vrfName, "NetworksRetry", true, map[string]resource_networks.NDFCAttachmentsValue{
			switchID: {},
		})
		return networksConfigForStep(t, &stepCount, "deploy_retry", prerequisite, networkModel)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, cfg.ND.Fabric, networkName),
			checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{
				Config: networksPrerequisiteConfigForStep(t, &stepCount, prerequisite),
				Check:  checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "deployed"),
			},
			{
				Config:             config(),
				ExpectNonEmptyPlan: true,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(networksRetryResourceName, "networks."+networkName+".deploy", "true"),
					checkNetworkDefinition(client, cfg.ND.Fabric, networkName, vrfName, "NetworksRetry", networksRetryResourceName, false),
					checkNetworkAttachment(client, cfg.ND.Fabric, networkName, switchID, true, "pending"),
				),
			},
			{
				Config: config(),
				Check: resource.ComposeTestCheckFunc(
					checkNetworkAttachment(client, cfg.ND.Fabric, networkName, switchID, true, "deployed"),
					resource.TestCheckResourceAttr(networksRetryResourceName, "networks."+networkName+".deploy", "true"),
					func(_ *terraform.State) error {
						if deployCalls.Load() != 2 {
							return fmt.Errorf("expected exactly two exact-scope Network deployment submissions, got %d", deployCalls.Load())
						}
						if badDeployScopes.Load() != 0 {
							return fmt.Errorf("observed %d Network deployment submissions outside the exact Network/switch group", badDeployScopes.Load())
						}
						if unexpectedRetryMutations.Load() != 0 {
							return fmt.Errorf("retry issued %d non-deploy mutation requests", unexpectedRetryMutations.Load())
						}
						return nil
					},
				),
			},
			{
				Config:             config(),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccNetworksResourceAlreadyAbsentRemoval(t *testing.T) {
	testAccNetworksAlreadyAbsentRemoval(t, false)
}

func TestAccNetworksResourceAlreadyAbsentRemovalConfirmationFault(t *testing.T) {
	testAccNetworksAlreadyAbsentRemoval(t, true)
}

func testAccNetworksAlreadyAbsentRemoval(t *testing.T, failConfirmation bool) {
	t.Helper()
	const resourceName = "already_absent_removal"
	const address = "nd_networks." + resourceName
	const vrfAddress = "nd_vrfs.network_prerequisite"
	const vrfDescription = "Networks absent removal prerequisite"
	cfg := helper.GetConfig("global")
	fabric := cfg.ND.Fabric
	if fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks removal acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_ABSENT_VRF_" + suffix
	missingName, targetName, siblingName := "TF_ACC_NET_ABSENT_A_"+suffix, "TF_ACC_NET_ABSENT_B_"+suffix, "TF_ACC_NET_ABSENT_C_"+suffix
	vrf := vrfsDefinitionModel(fabric, map[string]string{vrfName: vrfDescription})
	initial := networkDefinitionFixtureModel(fabric, vrfName, []string{missingName, targetName, siblingName})
	withoutMissing := networkDefinitionFixtureModel(fabric, vrfName, []string{targetName, siblingName})
	retained := networkDefinitionFixtureModel(fabric, vrfName, []string{siblingName})
	var stepCount int
	vrfOnly := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	initialConfig := networksConfigForStep(t, &stepCount, resourceName, vrf, initial)
	withoutMissingConfig := networksConfigForStep(t, &stepCount, resourceName, vrf, withoutMissing)
	retainedConfig := networksConfigForStep(t, &stepCount, resourceName, vrf, retained)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	removePath := fabricPath + "/networkActions/remove"
	targetPath := fabricPath + "/networks/" + url.PathEscape(targetName)
	var trace struct {
		sync.Mutex
		mode          string
		writes        []string
		removed       bool
		observed      int
		wrongResponse bool
	}
	alreadyAbsent := map[string]any{"results": []map[string]string{{
		"networkName": targetName, "status": "failed", "message": "Invalid network name",
	}}}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint := req.URL.EscapedPath()
		if trace.mode == "" || !strings.HasPrefix(endpoint, fabricPath+"/") {
			return false
		}
		if req.Method == http.MethodGet {
			if trace.removed && failConfirmation && endpoint == targetPath {
				trace.observed++
				writeVRFsProxyJSON(w, http.StatusServiceUnavailable, map[string]string{"message": "synthetic exact removal confirmation fault"})
				return true
			}
			return false
		}
		if req.Method == http.MethodPost && strings.HasSuffix(endpoint, "/query") {
			return false
		}
		if req.Method != http.MethodPost || endpoint != removePath || trace.mode != "remove" {
			trace.writes = append(trace.writes, req.Method+" "+strings.TrimPrefix(endpoint, fabricPath))
			return false
		}
		raw, err := readNetworkPortRequest(req)
		var scope struct {
			Names []string `json:"networkNames"`
		}
		if err != nil || json.Unmarshal(raw, &scope) != nil || !slices.Equal(scope.Names, []string{targetName}) || trace.removed {
			trace.writes = append(trace.writes, "unexpected remove request")
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "synthetic fixture rejected inexact removal"})
			return true
		}
		trace.writes = append(trace.writes, targetName)
		trace.removed = true
		if !failConfirmation {
			return false // Have the controller remove this fixture before rewriting the result.
		}
		writeVRFsProxyJSON(w, http.StatusMultiStatus, alreadyAbsent)
		return true
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if !trace.removed || trace.mode != "remove" {
			return nil
		}
		endpoint := resp.Request.URL.EscapedPath()
		if resp.Request.Method == http.MethodGet && endpoint == targetPath && resp.StatusCode == http.StatusNotFound {
			trace.observed++
		}
		if !failConfirmation && resp.Request.Method == http.MethodPost && endpoint == removePath {
			if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
				trace.wrongResponse = true
				return nil
			}
			payload, err := json.Marshal(alreadyAbsent)
			if err != nil {
				return err
			}
			replaceVRFsProxyResponse(resp, http.StatusMultiStatus, payload)
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	warnings := recordNetworkWarningsForTest(t)
	setMode := func(mode string) {
		trace.Lock()
		defer trace.Unlock()
		trace.mode, trace.writes, trace.removed, trace.observed, trace.wrongResponse = mode, nil, false, 0, false
	}
	checkTrace := func(writes []string, requireConfirmation bool) error {
		trace.Lock()
		defer trace.Unlock()
		trace.mode = ""
		if trace.wrongResponse {
			return fmt.Errorf("controller did not acknowledge removal of the fixture before the lost-removal response rewrite")
		}
		if !slices.Equal(trace.writes, writes) || requireConfirmation && trace.observed == 0 {
			return fmt.Errorf("expected removal writes %v and confirmation=%t, observed writes %v and %d exact confirmation reads", writes, requireConfirmation, trace.writes, trace.observed)
		}
		return nil
	}
	checkVRF := checkVRFDefinition(client, fabric, vrfName, vrfDescription)
	vrfNoop := plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionNoop)
	removeChecks := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		vrfNoop, vrfsPlanCheckFunc(func() { setMode("remove") }),
	}}
	steps := []resource.TestStep{
		{Config: vrfOnly},
		{Config: initialConfig, Check: checkNetworkDefinitionMembership(client, address, initial)},
		{
			Config: withoutMissingConfig,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				vrfNoop, vrfsPlanCheckFunc(func() {
					if err := removeUnownedNetworkFixture(client, fabric, missingName, vrfName, missingName); err != nil {
						t.Fatal(err)
					}
					setMode("discovery")
				}),
			}},
			Check: resource.ComposeTestCheckFunc(checkNetworkDefinitionMembership(client, address, withoutMissing), checkVRF,
				func(_ *terraform.State) error { return checkTrace(nil, false) }),
		},
	}
	if failConfirmation {
		steps = append(steps,
			resource.TestStep{Config: retainedConfig, ConfigPlanChecks: removeChecks,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern("exact absence check failed"))},
			resource.TestStep{
				Config: withoutMissingConfig,
				PreConfig: func() {
					if err := checkTrace([]string{targetName}, true); err != nil {
						t.Fatal(err)
					}
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					vrfNoop, networkRemovalPlanCheck(func(req plancheck.CheckPlanRequest) error {
						for _, change := range req.Plan.ResourceChanges {
							if change.Address != address || change.Change == nil {
								continue
							}
							before, _ := change.Change.Before.(map[string]any)
							networks, _ := before["networks"].(map[string]any)
							if _, kept := networks[targetName]; kept {
								return nil
							}
						}
						return fmt.Errorf("Network %q was lost from Terraform state after an unreadable removal confirmation", targetName)
					}),
				}},
				Check: resource.ComposeTestCheckFunc(checkNetworkDefinitionMembership(client, address, withoutMissing), checkVRF),
			},
			resource.TestStep{Config: retainedConfig, Check: checkNetworkDefinitionMembership(client, address, retained)},
		)
	} else {
		steps = append(steps, resource.TestStep{Config: retainedConfig, ConfigPlanChecks: removeChecks,
			Check: resource.ComposeTestCheckFunc(checkNetworkDefinitionMembership(client, address, retained), checkVRF,
				checkNetworksAbsent(client, fabric, missingName, targetName), func(_ *terraform.State) error {
					if err := checkTrace([]string{targetName}, true); err != nil {
						return err
					}
					return checkNetworkWarningForTest(warnings, "Pending VRF Changes May Be Applied",
						fmt.Sprintf("Network %q was already absent when removal was requested.", targetName))
				})})
	}
	steps = append(steps, resource.TestStep{Config: retainedConfig, PlanOnly: true})
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, missingName, targetName, siblingName),
			checkVRFsAbsent(client, fabric, vrfName)),
		Steps: steps,
	})
}

func TestAccNetworksResourceAttachmentCRUD(t *testing.T) {
	const resourceName = "attachment_crud"
	const address = "nd_networks." + resourceName
	const displayName = "NetworkAttachmentCRUD"
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for Networks attachment CRUD")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent leaf serial")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric, switchID := cfg.ND.Fabric, cfg.ND.Switches[0]
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, networkName := "TF_ACC_NET_ATT_CRUD_VRF_"+suffix, "TF_ACC_NET_ATT_CRUD_"+suffix
	firstFreeform := "! Network attachment baseline"
	secondFreeform := "! Network attachment revised"
	vrf := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, true)
	attached := func(freeform string) map[string]resource_networks.NDFCAttachmentsValue {
		return map[string]resource_networks.NDFCAttachmentsValue{switchID: {FreeformConfig: freeform}}
	}
	var stepCount int
	withClearedGateway := func(config string) string {
		anchor := fmt.Sprintf("    %q = {\n", networkName)
		if strings.Count(config, anchor) != 1 {
			t.Fatal("could not identify the exact Network definition in the attachment fixture")
		}
		return strings.Replace(config, anchor, anchor+"      gateway_ipv4_address = \"\"\n", 1)
	}
	render := func(attachments map[string]resource_networks.NDFCAttachmentsValue) (*resource_networks.NDFCNetworksModel, string) {
		model := networksDefinitionModel(fabric, networkName, vrfName, displayName, false, attachments)
		return model, withClearedGateway(networksConfigForStep(t, &stepCount, resourceName, vrf, model))
	}
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	omitted, omittedConfig := render(nil)
	first, firstConfig := render(attached(firstFreeform))
	second, secondConfig := render(attached(secondFreeform))
	noFreeform, noFreeformConfig := render(attached(""))
	cleared := networksDefinitionModel(fabric, networkName, vrfName, displayName, false, attached(""))
	stepCount++
	var clearedConfig *string
	helper.GetTFConfigWithSingleResource(fmt.Sprintf("%s_%d", t.Name(), stepCount), map[string]string{
		"RscName": "network_prerequisite," + resourceName, "UseProviderVariables": "true",
		"NetworksDependsOn": "nd_vrfs.network_prerequisite", "NetworkExplicitEmptyName": networkName,
		"NetworkExplicitEmptyField": "freeform_config",
	}, []interface{}{vrf, cleared}, &clearedConfig)
	empty, emptyConfig := render(map[string]resource_networks.NDFCAttachmentsValue{})
	trace := newNetworkAttachmentTrace(t, cfg)
	var vlan int64
	check := func(model *resource_networks.NDFCNetworksModel, freeform *string, checkVLAN bool, writes ...string) resource.TestCheckFunc {
		count := len(model.Networks[networkName].Attachments)
		prefix := "networks." + networkName
		checks := []resource.TestCheckFunc{
			trace.checkWrites(writes),
			resource.TestCheckResourceAttr(address, "id", networkFixtureID(fabric, []string{networkName})),
			checkNetworkDefinition(client, fabric, networkName, vrfName, displayName, address, false),
			checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "deployed"),
		}
		checks = append(checks, NetworksModelHelperStateCheck(address, *model, path.Empty())...)
		if count == 0 {
			checks = append(checks,
				resource.TestCheckResourceAttr(address, prefix+".attachments.%", "0"),
				checkNetworkAttachmentAbsentOrTerminal(client, fabric, networkName, switchID),
			)
		} else {
			checks = append(checks,
				resource.TestCheckResourceAttr(address, prefix+".attachments.%", "1"),
				checkNetworkAttachmentFieldsWithFreeform(client, address, fabric, networkName, switchID, switchID, freeform, "pending", &vlan, checkVLAN),
			)
		}
		return resource.ComposeTestCheckFunc(checks...)
	}
	pair := networkName + "/" + switchID
	blank := ""
	freeformPath := tfjsonpath.New("networks").AtMapKey(networkName).AtMapKey("attachments").AtMapKey(switchID).AtMapKey("freeform_config")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, networkName), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig, Check: checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "deployed")},
			{Config: omittedConfig, Check: resource.ComposeTestCheckFunc(
				checkNetworkDefinition(client, fabric, networkName, vrfName, displayName, address, true),
				checkNetworkAttachmentAbsentOrTerminal(client, fabric, networkName, switchID),
			)},
			{Config: firstConfig, PreConfig: trace.begin, Check: check(first, &firstFreeform, false, "attach "+pair)},
			{Config: noFreeformConfig, PreConfig: trace.begin,
				Check:             resource.ComposeTestCheckFunc(check(noFreeform, nil, true, "attach "+pair), trace.checkOmittedFreeform),
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(address, freeformPath, knownvalue.Null())},
			},
			{Config: noFreeformConfig, PlanOnly: true},
			{Config: secondConfig, PreConfig: trace.begin, Check: check(second, &secondFreeform, true, "attach "+pair)},
			{Config: withClearedGateway(*clearedConfig), PreConfig: trace.begin, Check: check(cleared, &blank, true, "attach "+pair)},
			{Config: withClearedGateway(*clearedConfig), PlanOnly: true},
			{Config: omittedConfig, PreConfig: trace.begin, Check: check(omitted, nil, false, "detach "+pair, "deploy "+pair, "preview "+pair)},
			{Config: secondConfig, PreConfig: trace.begin, Check: check(second, &secondFreeform, false, "attach "+pair)},
			{Config: emptyConfig, PreConfig: trace.begin, Check: check(empty, nil, false, "detach "+pair, "deploy "+pair, "preview "+pair)},
			{Config: secondConfig, PreConfig: trace.begin, Check: check(second, &secondFreeform, false, "attach "+pair)},
			{Config: secondConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceAttachmentSelectors(t *testing.T) {
	const resourceName = "attachment_selectors"
	const address = "nd_networks." + resourceName
	const displayName = "NetworkAttachmentSelectors"
	cfg := helper.GetConfig("global")
	serialA, ipA, serialB, ipB := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, networkName := "TF_ACC_NET_SEL_VRF_"+suffix, "TF_ACC_NET_SEL_"+suffix
	firstFreeform, secondFreeform := "! Serial selector fixture", "! IPv4 selector fixture"
	updatedFreeform := "! IPv4 selector field update"
	var vrf *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&vrf, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		vrfName: {Deploy: true, AttachList: map[string]resource_vrfs.NDFCAttachListValue{serialA: {}, serialB: {}}},
	})
	var stepCount int
	render := func(first, second, secondValue string, more ...string) string {
		attachments := map[string]resource_networks.NDFCAttachmentsValue{
			first: {FreeformConfig: firstFreeform}, second: {FreeformConfig: secondValue},
		}
		for _, selector := range more {
			attachments[selector] = resource_networks.NDFCAttachmentsValue{}
		}
		model := networksDefinitionModel(fabric, networkName, vrfName, displayName, false, attachments)
		return networksConfigForStep(t, &stepCount, resourceName, vrf, model)
	}
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	mixedConfig := render(serialA, ipB, secondFreeform)
	definitionOnly := networksDefinitionModel(fabric, networkName, vrfName, displayName, false, nil)
	definitionConfig := networksConfigForStep(t, &stepCount, resourceName, vrf, definitionOnly)
	aliasesConfig := render(ipA, serialB, secondFreeform)
	updatedConfig := render(ipA, ipB, updatedFreeform)
	duplicateConfig := render(serialA, ipB, updatedFreeform, ipA)
	unresolved := "TF_ACC_NET_UNRESOLVED_" + suffix
	unresolvedConfig := render(ipA, ipB, updatedFreeform, unresolved)
	trace := newNetworkAttachmentTrace(t, cfg, networkInventoryWithoutSerial(fabric, serialA, serialB))
	var vlanA, vlanB int64
	check := func(first, second, secondValue string, preserveVLAN bool, writes ...string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			trace.checkWrites(writes),
			resource.TestCheckResourceAttr(address, "id", networkFixtureID(fabric, []string{networkName})),
			resource.TestCheckResourceAttr(address, "networks."+networkName+".attachments.%", "2"),
			checkNetworkDefinition(client, fabric, networkName, vrfName, displayName, address, false),
			checkNetworkAttachmentFields(client, address, fabric, networkName, first, serialA, firstFreeform, "pending", &vlanA, preserveVLAN),
			checkNetworkAttachmentFields(client, address, fabric, networkName, second, serialB, secondValue, "pending", &vlanB, preserveVLAN),
			checkVRFAttachment(client, fabric, vrfName, serialA, true, "", "deployed"),
			checkVRFAttachment(client, fabric, vrfName, serialB, true, "", "deployed"),
		)
	}
	// A failed plan/apply does not provide Terraform state to a TestCheckFunc.
	// The next succeeding step checks both scopes and exact remote rows.
	unchanged := func() resource.TestStep {
		return resource.TestStep{Config: updatedConfig, Check: check(ipA, ipB, updatedFreeform, true)}
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{serialA, serialB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, networkName), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig, Check: resource.ComposeTestCheckFunc(
				checkVRFAttachment(client, fabric, vrfName, serialA, true, "", "deployed"),
				checkVRFAttachment(client, fabric, vrfName, serialB, true, "", "deployed"),
			)},
			{Config: definitionConfig, Check: checkNetworkDefinition(client, fabric, networkName, vrfName, displayName, address, true)},
			{Config: mixedConfig, PreConfig: trace.begin, Check: check(serialA, ipB, secondFreeform, false,
				"attach "+networkName+"/"+serialA, "attach "+networkName+"/"+serialB)},
			{Config: aliasesConfig, PreConfig: trace.begin, Check: check(ipA, serialB, secondFreeform, true)},
			{Config: updatedConfig, PreConfig: trace.begin, Check: check(ipA, ipB, updatedFreeform, true, "attach "+networkName+"/"+serialB)},
			{Config: duplicateConfig, PreConfig: trace.begin, ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern("identify the same switch") + `\s+` + regexp.QuoteMeta(strconv.Quote(serialA)))},
			unchanged(),
			{Config: unresolvedConfig, PreConfig: trace.begin, ExpectError: regexp.MustCompile(regexp.QuoteMeta(unresolved) + `"[\s\S]*` + vrfsWrappedDiagnosticPattern("does not identify a switch in fabric"))},
			unchanged(),
			{Config: updatedConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceAttachmentSelectorValidation(t *testing.T) {
	const resourceName = "attachment_selector_validation"
	const address = "nd_networks." + resourceName
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for selector validation")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, networkName := "TF_ACC_NET_SEL_VALID_VRF_"+suffix, "TF_ACC_NET_SEL_VALID_"+suffix
	vrf := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Selector validation prerequisite"})
	const displayName = "SelectorValidation"
	var stepCount int
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	render := func(selector string, expression bool) string {
		model := networksDefinitionModel(fabric, networkName, vrfName, displayName, false,
			map[string]resource_networks.NDFCAttachmentsValue{selector: {}})
		if !expression {
			return networksConfigForStep(t, &stepCount, resourceName, vrf, model)
		}
		stepCount++
		var tfConfig *string
		helper.GetTFConfigWithSingleResource(fmt.Sprintf("%s_%d", t.Name(), stepCount), map[string]string{
			"RscName":              "network_prerequisite," + resourceName,
			"UseProviderVariables": "true",
			"NetworksDependsOn":    "nd_vrfs.network_prerequisite",
			"NetworkAttachmentSelectorFromExpression":  networkName,
			"NetworkAttachmentSelectorExpressionValue": selector,
		}, []interface{}{vrf, model}, &tfConfig)
		return *tfConfig
	}
	var observeAPI atomic.Bool
	var apiRequests atomic.Int64
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		endpoint := req.URL.EscapedPath()
		if observeAPI.Load() && strings.HasPrefix(endpoint, "/api/v1/manage/") {
			apiRequests.Add(1)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.
	startCount := func() {
		apiRequests.Store(0)
		observeAPI.Store(true)
	}
	checkCount := func() {
		observeAPI.Store(false)
		if count := apiRequests.Load(); count != 0 {
			t.Fatalf("invalid Network attachment selector issued %d controller API requests", count)
		}
	}
	invalid := func(selector string, expression bool) resource.TestStep {
		step := resource.TestStep{
			Config: render(selector, expression), PlanOnly: !expression,
			ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
				"Network %q attachment selector %q must not be empty or contain leading or trailing whitespace.", networkName, selector))),
		}
		if expression {
			// Terraform must plan unknown membership, then resolve the bad key
			// during apply. Count only the apply window after normal refresh.
			step.ConfigPlanChecks.PreApply = []plancheck.PlanCheck{
				plancheck.ExpectUnknownValue(address, tfjsonpath.New("networks").AtMapKey(networkName).AtMapKey("attachments")),
				vrfsPlanCheckFunc(startCount),
			}
		} else {
			step.PreConfig = startCount
		}
		return step
	}
	restore := func() resource.TestStep {
		return resource.TestStep{Config: prerequisiteConfig, PlanOnly: true, PreConfig: checkCount}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, networkName), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig, Check: checkVRFDefinition(client, fabric, vrfName, "Selector validation prerequisite")},
			invalid("", false), restore(),
			invalid(" padded", false), restore(),
			invalid("trailing ", false), restore(),
			invalid("", true), {Config: prerequisiteConfig, PreConfig: checkCount},
			{Config: prerequisiteConfig, PlanOnly: true},
		},
	})
}

func checkNetworkAttachmentFields(client *nd.Client, address, fabric, name, selector, serial, freeform, status string, vlan *int64, preserveVLAN bool) resource.TestCheckFunc {
	return checkNetworkAttachmentFieldsWithFreeform(client, address, fabric, name, selector, serial, &freeform, status, vlan, preserveVLAN)
}

func checkNetworkAttachmentFieldsWithFreeform(client *nd.Client, address, fabric, name, selector, serial string, freeform *string, status string, vlan *int64, preserveVLAN bool) resource.TestCheckFunc {
	prefix := "networks." + name + ".attachments." + selector
	freeformCheck := resource.TestCheckNoResourceAttr(address, prefix+".freeform_config")
	expectedFreeform := ""
	if freeform != nil {
		expectedFreeform = *freeform
		freeformCheck = resource.TestCheckResourceAttr(address, prefix+".freeform_config", *freeform)
	}
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(address, prefix+".attached", "true"),
		resource.TestCheckResourceAttr(address, prefix+".attach_state", status),
		freeformCheck,
		func(state *terraform.State) error {
			rows, err := readNetworkAttachmentsForTest(client, fabric, name, serial)
			if err != nil {
				return err
			}
			if len(rows) != 1 || rows[0].NetworkName != name || rows[0].SwitchID != serial || rows[0].Attached == nil ||
				!*rows[0].Attached || rows[0].Status != status || rows[0].Freeform != expectedFreeform || rows[0].VlanID == nil {
				return fmt.Errorf("Network %q attachment %q did not retain the exact switch, status, VLAN and writable fields", name, serial)
			}
			if preserveVLAN && *rows[0].VlanID != *vlan {
				return fmt.Errorf("Network %q attachment %q changed VLAN from %d to %d", name, serial, *vlan, *rows[0].VlanID)
			}
			*vlan = *rows[0].VlanID
			return resource.TestCheckResourceAttr(address, prefix+".vlan", strconv.FormatInt(*vlan, 10))(state)
		},
	)
}

func checkNetworkAttachmentAbsentOrTerminal(client *nd.Client, fabric, name, serial string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		rows, err := readNetworkAttachmentsForTest(client, fabric, name, serial)
		if err != nil {
			return err
		}
		switch len(rows) {
		case 0:
			return nil
		case 1:
			row := rows[0]
			if row.NetworkName == name && row.SwitchID == serial && row.Attached != nil && !*row.Attached && row.Status == "notApplicable" {
				return nil
			}
		}
		return fmt.Errorf("Network %q attachment %q was neither absent nor terminal", name, serial)
	}
}

type networkAttachmentTrace struct {
	sync.Mutex
	active         bool
	writes         []string
	attachFreeform []json.RawMessage
}

func newNetworkAttachmentTrace(t *testing.T, cfg *helper.Config, responseModifier ...func(*http.Response) error) *networkAttachmentTrace {
	t.Helper()
	trace := &networkAttachmentTrace{}
	basePath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric)
	var modify func(*http.Response) error
	if len(responseModifier) != 0 {
		modify = responseModifier[0]
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint := req.URL.EscapedPath()
		if !trace.active || !strings.HasPrefix(endpoint, basePath+"/") || req.Method == http.MethodGet ||
			req.Method == http.MethodPost && strings.HasSuffix(endpoint, "/query") {
			return false
		}
		switch op := strings.TrimPrefix(endpoint, basePath); {
		case req.Method == http.MethodPost && (op == "/networkAttachments" || op == "/networkActions/deploy" || op == "/networkActions/preview"):
			raw, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(raw))
			var body struct {
				Attachments []struct {
					Network  string          `json:"networkName"`
					Switch   string          `json:"switchId"`
					Attach   *bool           `json:"attach"`
					Freeform json.RawMessage `json:"extraConfig"`
				} `json:"attachments"`
				NetworkNames []string `json:"networkNames"`
				SwitchIDs    []string `json:"switchIds"`
			}
			if err != nil || json.Unmarshal(raw, &body) != nil {
				trace.writes = append(trace.writes, "invalid "+op)
				return false
			}
			if op == "/networkActions/deploy" || op == "/networkActions/preview" {
				trace.writes = append(trace.writes, strings.TrimPrefix(op, "/networkActions/")+" "+strings.Join(body.NetworkNames, ",")+"/"+strings.Join(body.SwitchIDs, ","))
				return false
			}
			var pairs []string
			for _, pair := range body.Attachments {
				intent := "invalid"
				if pair.Attach != nil && *pair.Attach {
					intent = "attach"
					trace.attachFreeform = append(trace.attachFreeform, pair.Freeform)
				} else if pair.Attach != nil {
					intent = "detach"
				}
				pairs = append(pairs, intent+" "+pair.Network+"/"+pair.Switch)
			}
			trace.writes = append(trace.writes, pairs...)
		default:
			trace.writes = append(trace.writes, req.Method+" "+op)
		}
		return false
	}, modify)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.
	return trace
}

func networkInventoryWithoutSerial(fabric string, leaves ...string) func(*http.Response) error {
	endpoint := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/switches"
	return func(resp *http.Response) error {
		if resp.StatusCode != http.StatusOK || resp.Request.Method != http.MethodGet || resp.Request.URL.EscapedPath() != endpoint {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(body map[string]any) error {
			switches, ok := body["switches"].([]any)
			if !ok {
				return fmt.Errorf("switchId-only fixture could not find inventory switches")
			}
			seen := make(map[string]bool, len(leaves))
			for _, value := range switches {
				entry, ok := value.(map[string]any)
				if !ok {
					return fmt.Errorf("switchId-only fixture received a malformed switch")
				}
				serial, _ := entry["serialNumber"].(string)
				if serial == "" {
					serial, _ = entry["switchId"].(string)
				}
				if slices.Contains(leaves, serial) {
					seen[serial] = true
					entry["switchId"] = serial
					delete(entry, "serialNumber")
				}
			}
			for _, leaf := range leaves {
				if !seen[leaf] {
					return fmt.Errorf("switchId-only fixture did not find switch %q", leaf)
				}
			}
			return nil
		})
	}
}

func (trace *networkAttachmentTrace) begin() {
	trace.Lock()
	defer trace.Unlock()
	trace.writes = nil
	trace.attachFreeform = nil
	trace.active = true
}

func (trace *networkAttachmentTrace) checkOmittedFreeform(_ *terraform.State) error {
	trace.Lock()
	defer trace.Unlock()
	if len(trace.attachFreeform) != 1 || len(trace.attachFreeform[0]) != 0 {
		return fmt.Errorf("Network attachment clear must omit extraConfig from its single write")
	}
	return nil
}

func (trace *networkAttachmentTrace) checkWrites(want []string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		trace.Lock()
		defer trace.Unlock()
		trace.active = false
		if !slices.Equal(trace.writes, want) {
			return fmt.Errorf("Network attachment writes got %v, expected %v", trace.writes, want)
		}
		return nil
	}
}

func TestAccNetworksResourceAttachmentResponseSafety(t *testing.T) {
	testAccNetworksResourceAttachmentResponseSafety(t, false)
}

func TestAccNetworksResourceAttachmentResponseSafetyDuplicatePage(t *testing.T) {
	testAccNetworksResourceAttachmentResponseSafety(t, true)
}

func testAccNetworksResourceAttachmentResponseSafety(t *testing.T, duplicatePage bool) {
	t.Helper()
	cfg := helper.GetConfig("global")
	leafA, _, leafB, _ := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	name, vrfName := "TF_ACC_NET_QUERY_"+suffix, "TF_ACC_NET_QUERY_VRF_"+suffix
	const label = "attachment_response_safety"
	const address = "nd_networks." + label
	var prerequisite *resource_vrfs.NDFCVrfsModel
	vrf := vrfsLifecycleValue("Network attachment query fixture", leafB, "", true)
	vrf.AttachList[leafA] = resource_vrfs.NDFCAttachListValue{}
	helper.GenerateVrfsObject(&prerequisite, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{vrfName: vrf})
	model := networksDefinitionModel(fabric, name, vrfName, "NetworkResponseSafety", false, map[string]resource_networks.NDFCAttachmentsValue{leafA: {}, leafB: {}})
	var stepCount int
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	config := networksConfigForStep(t, &stepCount, label, prerequisite, model)
	const networkAttachmentsQuery = "/networkAttachments/query"
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	var trace struct {
		sync.Mutex
		enabled bool
		pages   []string
		writes  int
		rows    []networksAttachmentResponseItem
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint := req.URL.EscapedPath()
		if !trace.enabled || !strings.HasPrefix(endpoint, fabricPath+"/") || req.Method == http.MethodGet {
			return false
		}
		if !strings.HasSuffix(endpoint, "/query") {
			trace.writes++
			return false
		}
		if req.Method != http.MethodPost || endpoint != fabricPath+networkAttachmentsQuery {
			return false
		}
		body, err := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(body))
		var scope struct {
			Names    []string `json:"networkNames"`
			Switches []string `json:"switchIds"`
		}
		if err != nil || json.Unmarshal(body, &scope) != nil || !slices.Equal(scope.Names, []string{name}) || len(scope.Switches) != 0 {
			return false
		}
		offset := req.URL.Query().Get("offset")
		trace.pages = append(trace.pages, offset)
		index, remaining := 0, 1
		if offset == "1" {
			remaining = 0
			if !duplicatePage {
				index = 1
			}
		} else if offset != "0" {
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "unexpected fixture query offset"})
			return true
		}
		row := trace.rows[index]
		writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
			"attachments": []map[string]any{{
				"networkName": row.NetworkName, "switchId": row.SwitchID, "attach": row.Attached,
				"status": row.Status, "vlanId": row.VlanID, "switchName": row.SwitchName,
			}},
			"meta": map[string]any{"counts": map[string]int{"total": 2, "remaining": remaining}},
		})
		return true
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The proxy uses a loopback test certificate.
	checkRows := func(s *terraform.State) error {
		for _, leaf := range []string{leafA, leafB} {
			if err := checkNetworkAttachment(client, fabric, name, leaf, true, "pending")(s); err != nil {
				return err
			}
		}
		return nil
	}
	arm := func() {
		var rows []networksAttachmentResponseItem
		for _, leaf := range []string{leafA, leafB} {
			current, err := readNetworkAttachmentsForTest(client, fabric, name, leaf)
			if err != nil || len(current) != 1 {
				t.Fatalf("read baseline Network %q attachment for switch %q: got %d rows, error %v", name, leaf, len(current), err)
			}
			rows = append(rows, current[0])
		}
		trace.Lock()
		defer trace.Unlock()
		trace.rows, trace.pages, trace.writes, trace.enabled = rows, nil, 0, true
	}
	clearTrace := func() {
		trace.Lock()
		defer trace.Unlock()
		trace.enabled = false
		if len(trace.pages) == 0 || len(trace.pages)%2 != 0 || trace.writes != 0 {
			t.Fatalf("Network refresh got offsets %v and %d writes", trace.pages, trace.writes)
		}
		for i := 0; i < len(trace.pages); i += 2 {
			if trace.pages[i] != "0" || trace.pages[i+1] != "1" {
				t.Fatalf("Network refresh did not consume exact attachment page offsets: %v", trace.pages)
			}
		}
	}
	paged := resource.TestStep{Config: config, PreConfig: arm, PlanOnly: true}
	if duplicatePage {
		paged.ExpectError = regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf("attachment query returned duplicate switch %q", leafA)))
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leafA, leafB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, name), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig},
			{Config: config, Check: checkRows},
			paged,
			{Config: config, PreConfig: clearTrace, Check: checkRows},
			{Config: config, PlanOnly: true},
		},
	})
}

func TestAccNetworksSharedConvergenceSyntheticScale(t *testing.T) {
	for _, test := range []struct {
		label                       string
		names, leaves, widestDeploy int
		sparse                      bool
	}{
		{label: "dense", names: 1000, leaves: 10, widestDeploy: 10},
		{label: "sparse", names: 1000, leaves: 10, widestDeploy: 6, sparse: true},
		{label: "wide", names: 1, leaves: 101, widestDeploy: 100},
	} {
		t.Run(test.label, func(t *testing.T) {
			pairs := syntheticDeploymentPairs(test.names, test.leaves, test.sparse)
			fixture := newSyntheticAttachmentDeployment(pairs, deployment.AttachmentDeploy)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			results := runSyntheticAttachmentDeployment(t, ctx, syntheticDeploymentTestFabric(t), fixture.request())
			if len(results) != len(pairs) || len(fixture.attempts) != len(pairs) || fixture.previewCount != fixture.submitCount {
				t.Fatalf("selected=%d results=%d submitted=%d deploy requests=%d previews=%d",
					len(pairs), len(results), len(fixture.attempts), fixture.submitCount, fixture.previewCount)
			}
			if fixture.submitCount < 2 || fixture.queryCount < fixture.submitCount {
				t.Fatalf("synthetic scope did not exercise multiple waves: deployments=%d queries=%d", fixture.submitCount, fixture.queryCount)
			}
			for _, pair := range pairs {
				result, found := results[pair]
				if !found || result.Err != nil || result.Attempts != 1 || fixture.attempts[pair] != 1 {
					t.Fatalf("pair %s incomplete or submitted more than once: found=%t result=%+v submissions=%d",
						pair, found, result, fixture.attempts[pair])
				}
			}
			if fixture.maxDeployLeaves != test.widestDeploy {
				t.Fatalf("largest matched switch group was %d, want %d", fixture.maxDeployLeaves, test.widestDeploy)
			}
			t.Logf("%d selected pairs, %d deploys and matching previews, %d queries, up to %d leaves per deploy",
				len(pairs), fixture.submitCount, fixture.queryCount, fixture.maxDeployLeaves)
		})
	}
}

func TestAccNetworksSharedConvergenceSyntheticTailDeadline(t *testing.T) {
	for _, mode := range []deployment.AttachmentConvergenceMode{deployment.AttachmentDeploy, deployment.AttachmentCleanup} {
		label := "deploy"
		if mode == deployment.AttachmentCleanup {
			label = "cleanup"
		}
		t.Run(label, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				pairs := syntheticDeploymentPairs(25, 10, false)
				fixture := newSyntheticAttachmentDeployment(pairs, mode)
				fixture.holdInSecondBatch = true
				started := time.Now()
				results := runSyntheticAttachmentDeployment(t, context.Background(), syntheticDeploymentTestFabric(t), fixture.request())
				if elapsed := time.Since(started); elapsed != 5*time.Minute {
					t.Fatalf("workflow waited %s, want the five-minute tail deadline", elapsed)
				}
				if len(results) != len(pairs) || fixture.submitCount != 2 || fixture.previewCount != 2 {
					t.Fatalf("results=%d selected=%d deploys=%d previews=%d; want all results and only two accepted deploys",
						len(results), len(pairs), fixture.submitCount, fixture.previewCount)
				}
				var completed, incomplete, unattempted int
				for _, pair := range pairs {
					result, found := results[pair]
					if !found {
						t.Fatalf("missing result for %s", pair)
					}
					switch {
					case pair == fixture.held:
						if !errors.Is(result.Err, context.DeadlineExceeded) || errors.Is(result.Err, deployment.ErrNotAdmitted) ||
							!strings.Contains(result.Err.Error(), "tail deadline") || !strings.Contains(result.Err.Error(), "inProgress") ||
							result.Attempts != 1 || fixture.attempts[pair] != 1 {
							t.Fatalf("active pair %s has incorrect timeout result %+v", pair, result)
						}
						incomplete++
					case fixture.attempts[pair] == 0:
						if !errors.Is(result.Err, deployment.ErrNotAdmitted) || result.Attempts != 0 {
							t.Fatalf("queued pair %s was not marked unattempted: %+v", pair, result)
						}
						unattempted++
					default:
						if result.Err != nil || result.Attempts != 1 || fixture.attempts[pair] != 1 {
							t.Fatalf("completed pair %s lost its result: %+v", pair, result)
						}
						completed++
					}
				}
				if completed != 199 || incomplete != 1 || unattempted != 50 {
					t.Fatalf("completed=%d incomplete=%d unattempted=%d; want 199, 1, 50", completed, incomplete, unattempted)
				}
			})
		})
	}
}

func TestAccNetworksSharedConvergenceSyntheticActiveBeforeWave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pairs := syntheticDeploymentPairs(11, 10, false)
		alreadyActive := pairs[100]
		fixture := newSyntheticAttachmentDeployment(pairs, deployment.AttachmentDeploy)
		fixture.rows[alreadyActive] = deployment.AttachmentObservation{Attached: true, Status: "inProgress", IdentityVerified: true}
		request := fixture.request()
		request.Resume = map[deployment.AttachmentPair]bool{alreadyActive: true}
		observe := request.Observe
		activeChecks, disjointDeploys := 0, 0
		request.Observe = func(ctx context.Context, names, switches []string) (map[deployment.AttachmentPair]deployment.AttachmentObservation, error) {
			if slices.Contains(names, alreadyActive.Name) && slices.Contains(switches, alreadyActive.SwitchID) {
				activeChecks++
				if activeChecks == 3 {
					fixture.rows[alreadyActive] = deployment.AttachmentObservation{Attached: true, Status: "deployed", IdentityVerified: true}
				}
			}
			return observe(ctx, names, switches)
		}
		submit := request.Submit
		request.Submit = func(ctx context.Context, names, switches []string) (deployment.AttachmentSubmitOutcome, error) {
			if slices.Contains(names, alreadyActive.Name) && slices.Contains(switches, alreadyActive.SwitchID) {
				return deployment.AttachmentSubmitRejected, fmt.Errorf("provider redeployed a resumed pair %s", alreadyActive)
			}
			if activeChecks < 3 {
				if slices.Contains(switches, alreadyActive.SwitchID) {
					return deployment.AttachmentSubmitRejected, fmt.Errorf("provider submitted overlapping work before %s finished", alreadyActive)
				}
				disjointDeploys++
			}
			return submit(ctx, names, switches)
		}
		results := runSyntheticAttachmentDeployment(t, context.Background(), syntheticDeploymentTestFabric(t), request)
		if len(results) != len(pairs) || activeChecks < 3 || disjointDeploys == 0 {
			t.Fatalf("results=%d selected=%d active queries=%d early disjoint deployments=%d", len(results), len(pairs), activeChecks, disjointDeploys)
		}
		for _, pair := range pairs {
			wantAttempts := 1
			if pair == alreadyActive {
				wantAttempts = 0
			}
			result, found := results[pair]
			if !found || result.Err != nil || result.Attempts != wantAttempts || fixture.attempts[pair] != wantAttempts {
				t.Fatalf("incorrect result for %s: found=%t result=%+v submissions=%d", pair, found, result, fixture.attempts[pair])
			}
		}
	})
}

func TestAccNetworksSharedConvergenceSyntheticWaveDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pairs := syntheticDeploymentPairs(10, 10, false)
		fixture := newSyntheticAttachmentDeployment(pairs, deployment.AttachmentDeploy)
		request := fixture.request()
		preview := request.Preview
		request.Preview = func(ctx context.Context, names, switches []string) error {
			if err := preview(ctx, names, switches); err != nil {
				return err
			}
			for _, pair := range pairs {
				fixture.rows[pair] = deployment.AttachmentObservation{Attached: true, Status: "inProgress", IdentityVerified: true}
			}
			return nil
		}
		started := time.Now()
		results := runSyntheticAttachmentDeployment(t, context.Background(), syntheticDeploymentTestFabric(t), request)
		if elapsed := time.Since(started); elapsed != 20*time.Minute {
			t.Fatalf("workflow waited %s with no completed pairs, want the twenty-minute wave deadline", elapsed)
		}
		if len(results) != len(pairs) || fixture.submitCount != 1 || fixture.previewCount != 1 {
			t.Fatalf("results=%d selected=%d deploys=%d previews=%d; want all results and one accepted deploy",
				len(results), len(pairs), fixture.submitCount, fixture.previewCount)
		}
		for _, pair := range pairs {
			result, found := results[pair]
			if !found || !errors.Is(result.Err, context.DeadlineExceeded) || errors.Is(result.Err, deployment.ErrNotAdmitted) ||
				!strings.Contains(result.Err.Error(), "wave deadline") || result.Attempts != 1 || fixture.attempts[pair] != 1 {
				t.Fatalf("active pair %s has incorrect wave deadline result %+v", pair, result)
			}
		}
	})
}

func TestAccNetworksSharedConvergenceSyntheticBoundaryReadRetry(t *testing.T) {
	for _, test := range []struct {
		label string
		mode  deployment.AttachmentConvergenceMode
	}{
		{label: "initial scan", mode: deployment.AttachmentDeploy},
		{label: "final cleanup", mode: deployment.AttachmentCleanup},
	} {
		t.Run(test.label, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				pairs := syntheticDeploymentPairs(11, 10, false)
				fixture := newSyntheticAttachmentDeployment(pairs, test.mode)
				request := fixture.request()
				observe, submit := request.Observe, request.Submit
				readAttempts := 0
				request.Observe = func(ctx context.Context, names, switches []string) (map[deployment.AttachmentPair]deployment.AttachmentObservation, error) {
					initialLastWave := test.mode == deployment.AttachmentDeploy && fixture.submitCount == 0 && slices.Contains(names, pairs[len(pairs)-1].Name)
					finalFirstWave := test.mode == deployment.AttachmentCleanup && fixture.previewCount == 2 && slices.Contains(names, pairs[0].Name)
					if initialLastWave || finalFirstWave {
						readAttempts++
						if readAttempts == 1 {
							return nil, &ndapi.RequestError{StatusCode: http.StatusBadGateway}
						}
					}
					return observe(ctx, names, switches)
				}
				request.Submit = func(ctx context.Context, names, switches []string) (deployment.AttachmentSubmitOutcome, error) {
					if test.mode == deployment.AttachmentDeploy && readAttempts != 2 {
						return deployment.AttachmentSubmitRejected, errors.New("deployment admitted before the initial scan completed")
					}
					return submit(ctx, names, switches)
				}
				started := time.Now()
				results := runSyntheticAttachmentDeployment(t, context.Background(), syntheticDeploymentTestFabric(t), request)
				if elapsed := time.Since(started); elapsed != 5*time.Second || readAttempts != 2 {
					t.Fatalf("boundary read attempts=%d and elapsed=%s; want two attempts five seconds apart", readAttempts, elapsed)
				}
				if len(results) != len(pairs) || fixture.submitCount != 2 || fixture.previewCount != 2 {
					t.Fatalf("results=%d selected=%d deploys=%d previews=%d; want all results and two deploys with previews",
						len(results), len(pairs), fixture.submitCount, fixture.previewCount)
				}
				for _, pair := range pairs {
					if result, found := results[pair]; !found || result.Err != nil || result.Attempts != 1 {
						t.Fatalf("incorrect result for %s: found=%t result=%+v", pair, found, result)
					}
				}
			})
		})
	}
}

func TestAccNetworksSharedConvergenceSyntheticCleanupReadbackRegression(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pairs := syntheticDeploymentPairs(11, 10, false)
		regressed := pairs[0]
		fixture := newSyntheticAttachmentDeployment(pairs, deployment.AttachmentCleanup)
		request := fixture.request()
		observe := request.Observe
		changed := false
		request.Observe = func(ctx context.Context, names, switches []string) (map[deployment.AttachmentPair]deployment.AttachmentObservation, error) {
			if !changed && fixture.previewCount == 2 && slices.Contains(names, regressed.Name) && slices.Contains(switches, regressed.SwitchID) {
				row := fixture.rows[regressed]
				if row.Attached || row.Status != "notApplicable" {
					t.Fatalf("regression fixture expected a previously converged row, got %+v", row)
				}
				row.Status = "pending"
				fixture.rows[regressed] = row
				changed = true
			}
			return observe(ctx, names, switches)
		}
		results := runSyntheticAttachmentDeployment(t, context.Background(), syntheticDeploymentTestFabric(t), request)
		if !changed || len(results) != len(pairs) || fixture.submitCount != 2 || fixture.previewCount != 2 {
			t.Fatalf("final row changed=%t results=%d selected=%d deploys=%d previews=%d; want all results and only the two original deploys",
				changed, len(results), len(pairs), fixture.submitCount, fixture.previewCount)
		}
		for _, pair := range pairs {
			result, found := results[pair]
			if !found || result.Attempts != 1 || fixture.attempts[pair] != 1 {
				t.Fatalf("incorrect cleanup accounting for %s: found=%t result=%+v submissions=%d", pair, found, result, fixture.attempts[pair])
			}
			if pair == regressed {
				if result.Err == nil || !strings.Contains(result.Err.Error(), "no longer terminal during final cleanup verification") {
					t.Fatalf("regressed pair %s did not fail final cleanup verification: %+v", pair, result)
				}
			} else if result.Err != nil {
				t.Fatalf("terminal pair %s unexpectedly failed: %v", pair, result.Err)
			}
		}
	})
}

func TestAccNetworksSharedConvergenceSyntheticRetainsFabricLock(t *testing.T) {
	for _, mode := range []ndapi.LockMode{ndapi.LockCRUD, ndapi.LockGlobal} {
		t.Run(mode.String(), func(t *testing.T) {
			testSyntheticAttachmentDeploymentWriteExclusion(t, mode)
		})
	}
}

func testSyntheticAttachmentDeploymentWriteExclusion(t *testing.T, mode ndapi.LockMode) {
	t.Helper()
	const wait = 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	fabric := syntheticDeploymentTestFabric(t)
	fixture := newSyntheticAttachmentDeployment(syntheticDeploymentPairs(11, 10, false), deployment.AttachmentDeploy)
	contenderReady := make(chan struct{})
	contenderAcquired := make(chan struct{})
	startContender := make(chan struct{})
	go func() {
		<-startContender
		close(contenderReady)
		guard := ndapi.Acquire(fabric, "competing-write", mode)
		guard.Release()
		close(contenderAcquired)
	}()
	var startedContender bool
	defer func() {
		if !startedContender {
			close(startContender)
		}
		select {
		case <-contenderAcquired:
		case <-time.After(wait):
			t.Errorf("%s writer did not proceed after convergence", mode)
		}
	}()
	request := fixture.request()
	observe := request.Observe
	request.Observe = func(ctx context.Context, names, switches []string) (map[deployment.AttachmentPair]deployment.AttachmentObservation, error) {
		select {
		case <-contenderAcquired:
			return nil, fmt.Errorf("%s writer acquired the guard before final attachment readback", mode)
		default:
			return observe(ctx, names, switches)
		}
	}
	preview := request.Preview
	request.Preview = func(ctx context.Context, names, switches []string) error {
		switch fixture.submitCount {
		case 1:
			close(startContender)
			startedContender = true
			select {
			case <-contenderReady:
			case <-ctx.Done():
				return ctx.Err()
			}
			fallthrough
		case 2:
			timer := time.NewTimer(25 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-contenderAcquired:
				return fmt.Errorf("%s writer acquired the guard before all deployment waves completed", mode)
			case <-timer.C:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return preview(ctx, names, switches)
	}
	results := runSyntheticAttachmentDeployment(t, ctx, fabric, request)
	if fixture.submitCount != 2 || fixture.previewCount != 2 {
		t.Fatalf("expected two deployments and previews, got %d and %d", fixture.submitCount, fixture.previewCount)
	}
	for _, pair := range request.Pairs {
		if result, found := results[pair]; !found || result.Err != nil {
			t.Fatalf("attachment %s did not converge: found=%t result=%+v", pair, found, result)
		}
	}
}

func syntheticDeploymentPairs(nameCount, switchCount int, sparse bool) []deployment.AttachmentPair {
	pairs := make([]deployment.AttachmentPair, 0, nameCount*switchCount)
	for nameIndex := range nameCount {
		name := fmt.Sprintf("synthetic-net-%04d", nameIndex)
		for switchIndex := range switchCount {
			if sparse && switchIndex >= 6 && nameIndex%2 != 0 {
				continue
			}
			pairs = append(pairs, deployment.AttachmentPair{Name: name, SwitchID: fmt.Sprintf("SYNTH%02d", switchIndex)})
		}
	}
	return pairs
}

type syntheticAttachmentDeployment struct {
	pairs             []deployment.AttachmentPair
	mode              deployment.AttachmentConvergenceMode
	rows              map[deployment.AttachmentPair]deployment.AttachmentObservation
	attempts          map[deployment.AttachmentPair]int
	lastNames         []string
	lastSwitches      []string
	queryCount        int
	submitCount       int
	previewCount      int
	maxDeployLeaves   int
	holdInSecondBatch bool
	held              deployment.AttachmentPair
}

func newSyntheticAttachmentDeployment(pairs []deployment.AttachmentPair, mode deployment.AttachmentConvergenceMode) *syntheticAttachmentDeployment {
	fixture := &syntheticAttachmentDeployment{
		pairs: pairs, mode: mode,
		rows:     make(map[deployment.AttachmentPair]deployment.AttachmentObservation, len(pairs)),
		attempts: make(map[deployment.AttachmentPair]int, len(pairs)),
	}
	for _, pair := range pairs {
		fixture.rows[pair] = deployment.AttachmentObservation{Attached: mode == deployment.AttachmentDeploy, Status: "pending", IdentityVerified: true}
	}
	return fixture
}

func (fixture *syntheticAttachmentDeployment) request() deployment.AttachmentConvergenceRequest {
	// These bounds are the acceptance contract, independent of the planner constants.
	checkRequestSize := func(names, switches []string) error {
		if len(names) == 0 || len(names) > 50 || len(switches) == 0 || len(names)*len(switches) > 100 {
			return fmt.Errorf("unbounded request with %d names and %d leaves", len(names), len(switches))
		}
		return nil
	}
	return deployment.AttachmentConvergenceRequest{
		Kind: "Synthetic network", Mode: fixture.mode, Pairs: fixture.pairs,
		Observe: func(_ context.Context, names, switches []string) (map[deployment.AttachmentPair]deployment.AttachmentObservation, error) {
			if err := checkRequestSize(names, switches); err != nil {
				return nil, err
			}
			fixture.queryCount++
			rows := make(map[deployment.AttachmentPair]deployment.AttachmentObservation)
			for _, name := range names {
				for _, switchID := range switches {
					pair := deployment.AttachmentPair{Name: name, SwitchID: switchID}
					if row, found := fixture.rows[pair]; found {
						rows[pair] = row
					} else {
						// Cartesian query results may include inactive cross-pairs.
						rows[pair] = deployment.AttachmentObservation{Status: "notApplicable"}
					}
				}
			}
			return rows, nil
		},
		Submit: func(_ context.Context, names, switches []string) (deployment.AttachmentSubmitOutcome, error) {
			if err := checkRequestSize(names, switches); err != nil {
				return deployment.AttachmentSubmitRejected, err
			}
			if fixture.submitCount != fixture.previewCount {
				return deployment.AttachmentSubmitRejected, fmt.Errorf("deploy preceded the matching preview for a prior submission")
			}
			fixture.submitCount++
			fixture.maxDeployLeaves = max(fixture.maxDeployLeaves, len(switches))
			fixture.lastNames, fixture.lastSwitches = slices.Clone(names), slices.Clone(switches)
			for _, name := range names {
				for _, switchID := range switches {
					pair := deployment.AttachmentPair{Name: name, SwitchID: switchID}
					if _, selected := fixture.rows[pair]; !selected || fixture.attempts[pair] != 0 {
						return deployment.AttachmentSubmitRejected, fmt.Errorf("unexpected deployment of pair %s", pair)
					}
					fixture.attempts[pair]++
				}
			}
			return deployment.AttachmentSubmitAccepted, nil
		},
		Preview: func(_ context.Context, names, switches []string) error {
			if fixture.submitCount != fixture.previewCount+1 || !slices.Equal(names, fixture.lastNames) || !slices.Equal(switches, fixture.lastSwitches) {
				return fmt.Errorf("preview did not match the last accepted deployment")
			}
			fixture.previewCount++
			if fixture.holdInSecondBatch && fixture.submitCount == 2 {
				fixture.held = deployment.AttachmentPair{Name: names[0], SwitchID: switches[0]}
			}
			for _, name := range names {
				for _, switchID := range switches {
					pair := deployment.AttachmentPair{Name: name, SwitchID: switchID}
					row := fixture.rows[pair]
					switch {
					case pair == fixture.held:
						row.Status = "inProgress"
					case fixture.mode == deployment.AttachmentCleanup:
						row.Status = "notApplicable"
					default:
						row.Status = "deployed"
					}
					fixture.rows[pair] = row
				}
			}
			return nil
		},
	}
}

var syntheticDeploymentTestRun atomic.Uint64

func syntheticDeploymentTestFabric(t *testing.T) string {
	t.Helper()
	// A reservation channel created in a synctest bubble belongs to that run.
	return fmt.Sprintf("%s-%d", t.Name(), syntheticDeploymentTestRun.Add(1))
}

func runSyntheticAttachmentDeployment(t *testing.T, ctx context.Context, fabric string, request deployment.AttachmentConvergenceRequest) map[deployment.AttachmentPair]deployment.AttachmentConvergenceResult {
	t.Helper()
	var results map[deployment.AttachmentPair]deployment.AttachmentConvergenceResult
	err := deployment.WithAttachmentDeployLock(ctx, fabric, func(_ *ndapi.LockGuard, converge func(deployment.AttachmentConvergenceRequest) map[deployment.AttachmentPair]deployment.AttachmentConvergenceResult) {
		results = converge(request)
	})
	if err != nil {
		t.Fatalf("starting synthetic attachment deployment: %v", err)
	}
	return results
}

func TestAccNetworksResourceMixedDeploymentBatching(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	leafA, _, leafB, _ := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfNames := []string{"TF_ACC_VRF_BATCH_A_" + suffix, "TF_ACC_VRF_BATCH_B_" + suffix, "TF_ACC_VRF_BATCH_C_" + suffix}
	netNames := []string{"TF_ACC_NET_BATCH_A_" + suffix, "TF_ACC_NET_BATCH_B_" + suffix, "TF_ACC_NET_BATCH_C_" + suffix}
	vrfControl, netControl := "TF_ACC_VRF_BATCH_HELD_"+suffix, "TF_ACC_NET_BATCH_HELD_"+suffix
	prerequisite := "TF_ACC_NET_BATCH_VRF_" + suffix
	const label = "mixed_deployment_batching"
	attachmentSwitches := [][]string{{leafA}, {leafB}, {leafA, leafB}}

	vrfsModel := func(deploy bool) *resource_vrfs.NDFCVrfsModel {
		shared := vrfsLifecycleValue("Network batching prerequisite", leafA, "", true)
		shared.AttachList[leafB] = resource_vrfs.NDFCAttachListValue{}
		values := map[string]resource_vrfs.NDFCVrfsValue{
			prerequisite: shared,
			vrfControl:   vrfsLifecycleValue("Held VRF", leafA, "", false),
		}
		for i, name := range vrfNames {
			switches := attachmentSwitches[i]
			value := vrfsLifecycleValue("Batch VRF "+name, switches[0], "", deploy)
			for _, serial := range switches[1:] {
				value.AttachList[serial] = resource_vrfs.NDFCAttachListValue{}
			}
			values[name] = value
		}
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, fabric, false, values)
		return model
	}
	networksModel := func(deploy bool) *resource_networks.NDFCNetworksModel {
		values := map[string]resource_networks.NDFCNetworksValue{
			netControl: {VrfName: prerequisite, NetworkMode: "layer3", DisplayName: netControl,
				Attachments: map[string]resource_networks.NDFCAttachmentsValue{leafA: {}}},
		}
		for i, name := range netNames {
			pairs := make(map[string]resource_networks.NDFCAttachmentsValue)
			for _, serial := range attachmentSwitches[i] {
				pairs[serial] = resource_networks.NDFCAttachmentsValue{}
			}
			values[name] = resource_networks.NDFCNetworksValue{
				VrfName: prerequisite, NetworkMode: "layer3", DisplayName: name, Deploy: deploy, Attachments: pairs,
			}
		}
		var model *resource_networks.NDFCNetworksModel
		helper.GenerateNetworksObject(&model, fabric, false, values)
		return model
	}
	var step int
	onlyPrerequisite := vrfsModel(false)
	for _, name := range append(slices.Clone(vrfNames), vrfControl) {
		delete(onlyPrerequisite.Vrfs, name)
	}
	baseline := networksPrerequisiteConfigForStep(t, &step, onlyPrerequisite)
	stagedVRFs, deployedVRFs := vrfsModel(false), vrfsModel(true)
	staged := networksConfigForStep(t, &step, label, stagedVRFs, networksModel(false))
	vrfsDeployed := networksConfigForStep(t, &step, label, deployedVRFs, networksModel(false))
	allDeployed := networksConfigForStep(t, &step, label, deployedVRFs, networksModel(true))

	type queryKey struct{}
	type tracedQuery struct{ syntheticStatus string }
	type poll struct {
		at           time.Time
		afterPreview bool
	}
	type batchTrace struct {
		offsets          []string
		firstPage        []any
		posts            []string
		previews         []string
		polls            []poll
		previewCompleted time.Time
		previewNames     []string
		previewSwitches  []string
		lastAction       string
		heldReads        int
		postBaseline     bool
		activeSeen       bool
	}
	var trace struct {
		sync.Mutex
		kind     string
		activity batchTrace
		failures []string
	}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	switches := []string{leafA, leafB}
	slices.Sort(switches)
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		kind, active := trace.kind, &trace.activity
		if kind == "" || req.Method == http.MethodGet || !strings.HasPrefix(req.URL.EscapedPath(), fabricPath+"/") {
			return false
		}
		endpoint := strings.TrimPrefix(req.URL.EscapedPath(), fabricPath)
		queryPath, deployPath, previewPath := "/"+kind+"Attachments/query", "/"+kind+"Actions/deploy", "/"+kind+"Actions/preview"
		if strings.HasSuffix(endpoint, "/query") && endpoint != queryPath {
			return false
		}
		if endpoint != queryPath && endpoint != deployPath && endpoint != previewPath {
			trace.failures = append(trace.failures, "deployment-only apply sent "+req.Method+" "+endpoint)
			return false
		}
		raw, err := readNetworkPortRequest(req)
		var scope struct {
			VRFs     []string `json:"vrfNames"`
			Networks []string `json:"networkNames"`
			Switches []string `json:"switchIds"`
		}
		if req.Method != http.MethodPost || err != nil || json.Unmarshal(raw, &scope) != nil {
			trace.failures = append(trace.failures, "invalid attachment action envelope")
			return false
		}
		wantNames, names := vrfNames, scope.VRFs
		if kind == "network" {
			wantNames, names = netNames, scope.Networks
		}
		if endpoint == queryPath && len(scope.Switches) == 0 {
			return false // Existing ownership discovery and final state reads.
		}
		if endpoint == queryPath {
			for _, name := range names {
				if !slices.Contains(wantNames, name) {
					trace.failures = append(trace.failures, "convergence query included an unselected object")
					return false
				}
			}
			offset := req.URL.Query().Get("offset")
			if offset == "" {
				offset = "0"
			}
			initial := !active.postBaseline && len(active.posts) == 0 && offset == "0"
			if initial {
				slices.Sort(names)
				slices.Sort(scope.Switches)
				if !slices.Equal(names, wantNames) || !slices.Equal(scope.Switches, switches) {
					trace.failures = append(trace.failures, "initial convergence query was not the full selected three-name, two-leaf scope")
					return false
				}
				active.offsets = append(active.offsets, offset)
			}
			if !active.postBaseline && len(active.firstPage) != 0 && offset != "0" {
				active.offsets = append(active.offsets, offset)
				if offset != "2" || len(active.firstPage) != 6 {
					trace.failures = append(trace.failures, "unexpected batch continuation offset")
					return false
				}
				active.postBaseline = true
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
					"attachments": active.firstPage[2:],
					"meta":        map[string]any{"counts": map[string]int{"total": 6, "remaining": 0}},
				})
				return true
			}
			if initial {
				*req = *req.WithContext(context.WithValue(req.Context(), queryKey{}, tracedQuery{syntheticStatus: "initial"}))
				return false
			}
			if offset != "0" {
				return false // Pagination belongs to the same logical status check.
			}
			now := time.Now()
			afterPreview := active.lastAction == previewPath
			if active.lastAction == deployPath {
				trace.failures = append(trace.failures, "attachment query arrived before the scoped preview")
			}
			if afterPreview {
				if active.previewCompleted.IsZero() || now.Sub(active.previewCompleted) >= 4900*time.Millisecond {
					trace.failures = append(trace.failures, "attachment query did not immediately follow the deployment previews")
				}
				slices.Sort(names)
				slices.Sort(scope.Switches)
				slices.Sort(active.previewNames)
				slices.Sort(active.previewSwitches)
				if !slices.Equal(names, slices.Compact(active.previewNames)) || !slices.Equal(scope.Switches, slices.Compact(active.previewSwitches)) {
					trace.failures = append(trace.failures, "immediate attachment query did not match the accepted preview scope")
				}
				active.previewNames, active.previewSwitches = nil, nil
			}
			active.polls = append(active.polls, poll{at: now, afterPreview: afterPreview})
			active.lastAction = queryPath
			// Keep one selected leaf active in the first VRF observation, and
			// briefly after the other leaf is submitted. The actual controllers
			// see only real, correctly scoped deploys.
			if kind == "vrf" && slices.Contains(scope.Switches, leafA) && !slices.Contains(active.posts, leafA) && active.heldReads < 3 {
				active.heldReads++
				if active.heldReads < 3 {
					*req = *req.WithContext(context.WithValue(req.Context(), queryKey{}, tracedQuery{syntheticStatus: "inProgress"}))
				}
			}
			if kind == "network" && len(active.posts) != 0 && now.Sub(active.polls[0].at) < 55*time.Second {
				*req = *req.WithContext(context.WithValue(req.Context(), queryKey{}, tracedQuery{syntheticStatus: "inProgress"}))
			}
			return false
		}
		if len(scope.Switches) != 1 {
			trace.failures = append(trace.failures, "attachment action did not target exactly one leaf")
			return false
		}
		serial := scope.Switches[0]
		i := 0
		if serial == leafB {
			i = 1
		}
		slices.Sort(names)
		if serial != leafA && serial != leafB || !slices.Equal(names, []string{wantNames[i], wantNames[2]}) {
			trace.failures = append(trace.failures, "attachment action escaped the exact selected name-and-leaf pairs")
			return false
		}
		if kind == "vrf" && serial == leafA && active.heldReads < 3 {
			trace.failures = append(trace.failures, "deployment was sent before the initially active VRF pair settled")
		}
		if endpoint == previewPath {
			if active.lastAction != deployPath || len(active.posts) == 0 || active.posts[len(active.posts)-1] != serial {
				trace.failures = append(trace.failures, "preview did not immediately follow the deploy for the same leaf")
			}
			active.previews = append(active.previews, serial)
			active.previewNames = append(active.previewNames, names...)
			active.previewSwitches = append(active.previewSwitches, serial)
			active.lastAction = previewPath
			active.previewCompleted = time.Time{}
			return false
		}
		if active.lastAction == deployPath {
			trace.failures = append(trace.failures, "a second deploy arrived before the first scoped preview")
		}
		active.posts = append(active.posts, serial)
		active.lastAction = deployPath
		return false
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		kind, active := trace.kind, &trace.activity
		if kind != "" && resp.Request.URL.EscapedPath() == fabricPath+"/"+kind+"Actions/preview" {
			active.previewCompleted = time.Now()
		}
		event, found := resp.Request.Context().Value(queryKey{}).(tracedQuery)
		if !found || resp.StatusCode != http.StatusOK {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(data map[string]any) error {
			rows, ok := data["attachments"].([]any)
			if !ok {
				return fmt.Errorf("batch fixture expected an attachment row array")
			}
			for _, entry := range rows {
				row, ok := entry.(map[string]any)
				if !ok {
					return fmt.Errorf("batch fixture expected an attachment row object")
				}
				// Both staged VRFs on leaf A report activity first. The
				// Network delay covers a full retry interval after its
				// actual deployment.
				if row["switchId"] == leafA && (kind == "vrf" && (row["vrfName"] == vrfNames[0] || row["vrfName"] == vrfNames[2]) ||
					kind == "network" && event.syntheticStatus != "initial" && row["networkName"] == netNames[0]) {
					row["status"] = "inProgress"
					active.activeSeen = true
				}
			}
			if event.syntheticStatus != "initial" {
				return nil
			}
			if len(rows) != 6 {
				return fmt.Errorf("initial mixed batch returned %d rows, expected a complete three-name, two-leaf view", len(rows))
			}
			active.firstPage = rows
			data["attachments"] = rows[:2]
			delete(data, "metadata")
			data["meta"] = map[string]any{"counts": map[string]int{"total": len(rows), "remaining": len(rows) - 2}}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The loopback proxy uses its ephemeral test certificate.

	begin := func(kind string) func() {
		return func() {
			trace.Lock()
			defer trace.Unlock()
			trace.kind, trace.activity, trace.failures = kind, batchTrace{}, nil
		}
	}
	verify := func(kind string) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			trace.Lock()
			defer trace.Unlock()
			trace.kind = ""
			active := trace.activity
			postedSwitches := slices.Clone(active.posts)
			slices.Sort(postedSwitches)
			if len(trace.failures) != 0 || !slices.Equal(active.offsets, []string{"0", "2"}) || !slices.Equal(postedSwitches, switches) {
				return fmt.Errorf("%s exact batch and pagination mismatch: offsets=%v deploy leaves=%v problems=%v", kind, active.offsets, active.posts, trace.failures)
			}
			if kind == "vrf" && !slices.Equal(active.posts, []string{leafB, leafA}) {
				return fmt.Errorf("active VRF leaf was not deferred: deploys=%v", active.posts)
			}
			if len(active.previewSwitches) != 0 || !slices.Equal(active.previews, active.posts) || !slices.ContainsFunc(active.polls, func(poll poll) bool { return poll.afterPreview }) {
				return fmt.Errorf("%s workflow must preview each deploy once and query after preview: previews=%v deploys=%v", kind, active.previews, active.posts)
			}
			if !active.activeSeen || len(active.polls) < 2 {
				return fmt.Errorf("%s workflow omitted active-state polling", kind)
			}
			for i, current := range active.polls[1:] {
				if gap := current.at.Sub(active.polls[i].at); !current.afterPreview && gap < 4900*time.Millisecond {
					return fmt.Errorf("%s workflow queried before the five-second polling interval: %s", kind, gap)
				}
			}
			return nil
		}
	}
	checkHeld := func(_ *terraform.State) error {
		vrf, err := readVRFAttachmentsForTest(client, fabric, vrfControl, leafA)
		if err != nil {
			return err
		}
		networks, err := readNetworkAttachmentsForTest(client, fabric, netControl, leafA)
		if err != nil {
			return err
		}
		stageStates := []string{"pending", "outOfSync"}
		if len(vrf) != 1 || vrf[0].Attach == nil || !*vrf[0].Attach || !slices.Contains(stageStates, vrf[0].Status) {
			return fmt.Errorf("excluded VRF attachment did not remain staged")
		}
		if len(networks) != 1 || networks[0].Attached == nil || !*networks[0].Attached || !slices.Contains(stageStates, networks[0].Status) {
			return fmt.Errorf("excluded Network attachment did not remain staged")
		}
		return nil
	}
	vrfChecks, networkChecks := []resource.TestCheckFunc{verify("vrf"), checkHeld}, []resource.TestCheckFunc{verify("network"), checkHeld}
	for i, switches := range attachmentSwitches {
		for _, serial := range switches {
			vrfChecks = append(vrfChecks, checkVRFAttachment(client, fabric, vrfNames[i], serial, true, "", "deployed"))
			networkChecks = append(networkChecks, checkNetworkAttachment(client, fabric, netNames[i], serial, true, "deployed"))
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, switches)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, append(netNames, netControl)...),
			checkVRFsAbsent(client, fabric, append(vrfNames, vrfControl, prerequisite)...),
		),
		Steps: []resource.TestStep{
			{Config: baseline},
			{Config: staged, Check: checkHeld},
			{Config: vrfsDeployed, PreConfig: begin("vrf"), Check: resource.ComposeTestCheckFunc(vrfChecks...)},
			{Config: allDeployed, PreConfig: begin("network"), Check: resource.ComposeTestCheckFunc(networkChecks...)},
			{Config: allDeployed, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceBulkMembership(t *testing.T) {
	testAccNetworksResourceBulkMembership(t, 20)
}

func TestAccNetworksResourceScaleDefinitionMembership(t *testing.T) {
	if os.Getenv("ND_NETWORKS_SCALE_DEFINITIONS") != "1" {
		t.Skip("set ND_NETWORKS_SCALE_DEFINITIONS=1 on a testbed reserved for the bulk definition fixture")
	}
	testAccNetworksResourceBulkMembership(t, 101)
}

func testAccNetworksResourceBulkMembership(t *testing.T, count int) {
	t.Helper()
	const address = "nd_networks.bulk_membership"
	const description = "Network bulk membership prerequisite"
	const displayName = "Network_bulk_membership_fixture"
	const foreignDisplayName = "Unowned_Network_bulk_membership_fixture"
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks bulk membership acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_BULK_VRF_" + suffix
	foreign := "TF_ACC_NET_BULK_FOREIGN_" + suffix
	names := make([]string, count)
	for i := range names {
		names[i] = fmt.Sprintf("TF_ACC_NET_BULK_%03d_%s", i+1, suffix)
	}
	initial, added := names[:2], names[2:]
	vrf := vrfsDefinitionModel(fabric, map[string]string{vrfName: description})
	var stepCount int
	render := func(names []string, displayPrefix string) (*resource_networks.NDFCNetworksModel, string) {
		values := make(map[string]resource_networks.NDFCNetworksValue, len(names))
		for _, name := range names {
			// Nexus Dashboard rejects duplicate explicit display names within a
			// bulk create request, so keep each fixture Network's name unique.
			nameSuffix := strings.TrimPrefix(name, "TF_ACC_NET_BULK_")
			values[name] = resource_networks.NDFCNetworksValue{
				VrfName: vrfName, DisplayName: displayPrefix + "_" + nameSuffix, NetworkMode: "layer3",
			}
		}
		var model *resource_networks.NDFCNetworksModel
		helper.GenerateNetworksObject(&model, fabric, false, values)
		return model, networksConfigForStep(t, &stepCount, "bulk_membership", vrf, model)
	}
	initialModel, initialConfig := render(initial, displayName)
	fullModel, fullConfig := render(names, displayName)
	emptyModel, emptyConfig := render(nil, displayName)
	recoveryModel, recoveryConfig := render(initial[:1], displayName)
	const edited = "Network_bulk_membership_updated"
	editedModel, editedConfig := render(initial[:1], edited)
	vrfOnlyConfig := vrfsConfigForStep(t, &stepCount, map[string]string{
		"RscName": "network_prerequisite", "UseProviderVariables": "true",
	}, vrf)

	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath, removePath := fabricPath+"/networks", fabricPath+"/networkActions/remove"
	var trace struct {
		sync.Mutex
		active         bool
		creates        [][]string
		removes        [][]string
		notFound       map[string]bool
		malformedBatch bool
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		if !trace.active || req.Method != http.MethodPost {
			return false
		}
		switch req.URL.EscapedPath() {
		case createPath, removePath:
			var batch struct {
				Networks []struct {
					Name string `json:"networkName"`
				} `json:"networks"`
				Names []string `json:"networkNames"`
			}
			// Restore the body unchanged for the controller and retain only fixture identities.
			payload, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(payload))
			if err != nil || json.Unmarshal(payload, &batch) != nil {
				trace.malformedBatch = true
				return false
			}
			if req.URL.EscapedPath() == createPath {
				requested := make([]string, 0, len(batch.Networks))
				for _, network := range batch.Networks {
					requested = append(requested, network.Name)
				}
				trace.creates = append(trace.creates, requested)
			} else {
				trace.removes = append(trace.removes, batch.Names)
			}
		}
		return false
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if trace.active && len(trace.removes) > 0 && resp.StatusCode == http.StatusNotFound && resp.Request.Method == http.MethodGet {
			if name, ok := strings.CutPrefix(resp.Request.URL.EscapedPath(), createPath+"/"); ok {
				trace.notFound[name] = true
			}
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.

	startTrace := func() {
		trace.Lock()
		defer trace.Unlock()
		trace.active = true
		trace.creates = nil
		trace.removes = nil
		trace.notFound = make(map[string]bool)
		trace.malformedBatch = false
	}
	checkBatch := func(wantCreate, wantRemove []string) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			trace.Lock()
			defer trace.Unlock()
			trace.active = false
			if trace.malformedBatch || !oneNetworkBatch(trace.creates, wantCreate) || !oneNetworkBatch(trace.removes, wantRemove) {
				return fmt.Errorf("unexpected Network batch trace: creates=%v removes=%v", trace.creates, trace.removes)
			}
			for _, name := range wantRemove {
				if !trace.notFound[name] {
					return fmt.Errorf("Network %q removal has no provider GET 404 confirmation", name)
				}
			}
			return nil
		}
	}
	var original map[string]networksDefinitionResponse
	var recovered networksDefinitionResponse
	var foreignDefinition networksDefinitionResponse
	checkRetained := func(_ *terraform.State) error {
		for _, name := range initial {
			current, err := readNetworkDefinitionForTest(client, fabric, name)
			if err != nil {
				return err
			}
			before := original[name]
			if !sameNetworkDefinitionAllocation(before, current) {
				return fmt.Errorf("retained Network %q changed assigned values", name)
			}
		}
		return nil
	}
	checkForeign := func(_ *terraform.State) error {
		current, err := readNetworkDefinitionForTest(client, fabric, foreign)
		if err != nil {
			return err
		}
		if current.FabricName != fabric || current.NetworkName != foreign || current.VrfName != vrfName ||
			current.DisplayName != foreignDisplayName || current.NetworkMode != foreignDefinition.NetworkMode ||
			current.NetworkType != foreignDefinition.NetworkType || current.NetworkStatus != foreignDefinition.NetworkStatus ||
			!sameNetworkDefinitionAllocation(foreignDefinition, current) {
			return fmt.Errorf("unowned Network %q changed during managed membership update", foreign)
		}
		return nil
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, append(slices.Clone(names), foreign)...),
			checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: initialConfig, Check: resource.ComposeTestCheckFunc(
				checkNetworkDefinitionMembership(client, address, initialModel),
				func(_ *terraform.State) error {
					original = make(map[string]networksDefinitionResponse, len(initial))
					for _, name := range initial {
						definition, err := readNetworkDefinitionForTest(client, fabric, name)
						if err != nil {
							return err
						}
						original[name] = definition
					}
					var err error
					foreignDefinition, err = createUnownedNetworkFixture(t, client, fabric, foreign, vrfName, original[initial[0]].NetworkType, foreignDisplayName)
					return err
				},
			)},
			{Config: initialConfig, PlanOnly: true},
			{Config: fullConfig, PreConfig: startTrace, Check: resource.ComposeTestCheckFunc(
				checkBatch(added, nil), checkNetworkDefinitionMembership(client, address, fullModel), checkRetained, checkForeign,
			)},
			{Config: fullConfig, PlanOnly: true},
			{Config: initialConfig, PreConfig: startTrace, Check: resource.ComposeTestCheckFunc(
				checkBatch(nil, added), checkNetworkDefinitionMembership(client, address, initialModel), checkRetained, checkForeign,
				checkNetworksAbsent(client, fabric, added...),
			)},
			{Config: initialConfig, PlanOnly: true},
			{Config: emptyConfig, PreConfig: startTrace, Check: resource.ComposeTestCheckFunc(
				checkBatch(nil, initial), checkNetworkDefinitionMembership(client, address, emptyModel),
				checkNetworksAbsent(client, fabric, names...), checkForeign,
				checkVRFDefinition(client, fabric, vrfName, description),
			)},
			{Config: emptyConfig, PlanOnly: true},
			{Config: recoveryConfig, PreConfig: startTrace, Check: resource.ComposeTestCheckFunc(
				checkBatch(initial[:1], nil), checkNetworkDefinitionMembership(client, address, recoveryModel), checkForeign,
				func(_ *terraform.State) error {
					var err error
					recovered, err = readNetworkDefinitionForTest(client, fabric, initial[0])
					return err
				},
			)},
			{Config: recoveryConfig, PlanOnly: true},
			{Config: editedConfig, Check: resource.ComposeTestCheckFunc(
				checkNetworkDefinitionMembership(client, address, editedModel), checkForeign,
				func(_ *terraform.State) error {
					current, err := readNetworkDefinitionForTest(client, fabric, initial[0])
					if err != nil {
						return err
					}
					if !sameNetworkDefinitionAllocation(recovered, current) {
						return fmt.Errorf("definition edit changed assigned values for Network %q", initial[0])
					}
					return nil
				},
			)},
			{Config: editedConfig, PlanOnly: true},
			{Config: vrfOnlyConfig, PreConfig: startTrace, Check: resource.ComposeTestCheckFunc(
				checkBatch(nil, initial[:1]), checkNetworksAbsent(client, fabric, names...), checkForeign,
				checkVRFDefinition(client, fabric, vrfName, description),
				func(_ *terraform.State) error {
					return removeUnownedNetworkFixture(client, fabric, foreign, vrfName, foreignDisplayName)
				},
			)},
		},
	})
}

func TestAccNetworksResourceImport(t *testing.T) {
	const address = "nd_networks.import_definition"
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks import acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_IMPORT_VRF_" + suffix
	first := "TF_ACC_NET_IMPORT_A_" + suffix
	second := "TF_ACC_NET_IMPORT_B_" + suffix
	second += strings.Repeat("X", 64-len(second))
	missing := "TF_ACC_NET_IMPORT_MISSING_" + suffix
	names := []string{first, second}
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[0] == "" || cfg.ND.Switches[1] == "" || cfg.ND.Switches[0] == cfg.ND.Switches[1] {
		t.Skip("nd.switches must begin with two distinct switch serials for the Network import fixture")
	}
	leaves := slices.Clone(cfg.ND.Switches[:2])
	firstLeaf, pendingLeaf := leaves[0], leaves[1]
	vrf := vrfsAttachmentModel(fabric, vrfName, firstLeaf, true, "", false, true)
	vrf.Vrfs[vrfName].AttachList[pendingLeaf] = resource_vrfs.NDFCAttachListValue{}
	const nonblankFreeform = "! Terraform Networks import retains this comment"
	servers := resource_networks.NDFCDhcpServersValues{
		{ServerAddress: "198.51.100.33", ServerVrf: vrfName},
		{ServerAddress: "198.51.100.34"},
	}
	fixtureModel := func() *resource_networks.NDFCNetworksModel {
		model := networkDefinitionFixtureModel(fabric, vrfName, names)
		if !helper.UpdateNetwork(&model, second, func(network *resource_networks.NDFCNetworksValue) {
			network.L3Data.FabricData.DhcpServers = servers
		}) {
			t.Fatal("could not configure the import fixture DHCP relay list")
		}
		return model
	}
	model := fixtureModel()
	for _, leaf := range leaves {
		attachment := resource_networks.NDFCAttachmentsValue{}
		if leaf == pendingLeaf {
			attachment.FreeformConfig = nonblankFreeform
		}
		if !helper.AddNetworkAttachment(&model, first, leaf, attachment) {
			t.Fatal("failed to add fixture Network attachment")
		}
	}
	var stepCount int
	const prerequisiteAddress = "nd_vrfs.network_prerequisite"
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	config := networksConfigForStep(t, &stepCount, "import_definition", vrf, model)
	definitionModel := fixtureModel()
	definitionsConfig := networksConfigForStep(t, &stepCount, "import_definition", vrf, definitionModel)
	definitionModel.Deploy = true
	definitionsDeployConfig := networksConfigForStep(t, &stepCount, "import_definition", vrf, definitionModel)
	model.Deploy = true
	initialConfig := networksConfigForStep(t, &stepCount, "import_definition", vrf, model)
	noDHCPModelValue := *model
	noDHCPModelValue.Networks = maps.Clone(model.Networks)
	noDHCPModel := &noDHCPModelValue
	if !helper.UpdateNetwork(&noDHCPModel, second, func(network *resource_networks.NDFCNetworksValue) {
		network.L3Data.FabricData.DhcpServers = nil
	}) {
		t.Fatal("could not create the imported DHCP clear configuration")
	}
	omitImportedDHCP := networksConfigForStep(t, &stepCount, "import_definition", vrf, noDHCPModel)
	model.Deploy = false
	configs := []*string{&config, &definitionsConfig, &definitionsDeployConfig, &initialConfig}
	const absentServerVRF = `, server_vrf = ""`
	for _, rendered := range configs {
		if strings.Count(*rendered, absentServerVRF) != 1 {
			t.Fatal("could not identify the relay entry without a server_vrf override")
		}
		*rendered = strings.Replace(*rendered, absentServerVRF, "", 1)
	}
	alignBlank := func(source string) string {
		// The renderer omits blank optional values. Make this one leaf's
		// freeform explicitly empty while preserving the other leaf.
		anchor := fmt.Sprintf("        %q = {\n        }", firstLeaf)
		if strings.Count(source, anchor) != 1 {
			t.Fatal("could not identify the blank Network attachment in the typed fixture")
		}
		return strings.Replace(source, anchor, fmt.Sprintf("        %q = {\n          freeform_config = %q\n        }", firstLeaf, ""), 1)
	}
	alignedConfig, deployedAlignedConfig := alignBlank(config), alignBlank(initialConfig)
	omitImportedDHCP = alignBlank(omitImportedDHCP)
	workDir := t.TempDir()
	stateRemove := networkImportStateRemove(t, workDir, address)
	literalID, err := json.Marshal(map[string]any{
		"fabric_name": fabric, "networks": []string{second, first},
	})
	if err != nil {
		t.Fatal(err)
	}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	const (
		importNoFault int32 = iota
		importLayer2
		importNoVRF
		importWrongFabric
		importWrongNetworkType
		importPeerAttachment
		importUnprovenDetach
		importMissingDuringRead
		importCaseTwinDuringRead
	)
	var importFailure atomic.Int32
	var attachmentImportFailure atomic.Int32
	var disappearance atomic.Int32
	var targetDefinitionReads atomic.Int32
	var emptyDHCPSnapshot atomic.Bool
	var emptyDHCPSnapshotInjected atomic.Bool
	definitionPath := fabricPath + "/networks/" + url.PathEscape(first)
	dhcpPath := fabricPath + "/networks/" + url.PathEscape(second)
	trace := networkImportTrace{fabricPath: fabricPath, first: first, firstLeaf: firstLeaf, leaves: leaves, names: names}
	var observeDHCPClear, badDHCPClearBody atomic.Bool
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if observeDHCPClear.Load() && req.Method == http.MethodPut && req.URL.EscapedPath() == dhcpPath {
			raw, err := readNetworkPortRequest(req)
			badDHCPClearBody.Store(err != nil || !json.Valid(raw) || gjson.GetBytes(raw, "l3Data.fabricData.dhcpServers").Exists())
		}
		return trace.request(w, req)
	}, func(resp *http.Response) error {
		if err := trace.response(resp); err != nil {
			return err
		}
		if emptyDHCPSnapshot.Load() && resp.StatusCode == http.StatusOK && resp.Request.Method == http.MethodGet &&
			resp.Request.URL.EscapedPath() == dhcpPath {
			if err := mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				l3Data, ok := definition["l3Data"].(map[string]any)
				if !ok {
					return fmt.Errorf("Network fixture has no l3Data object")
				}
				fabricData, ok := l3Data["fabricData"].(map[string]any)
				if !ok {
					return fmt.Errorf("Network fixture has no l3Data.fabricData object")
				}
				fabricData["dhcpServers"] = []any{}
				return nil
			}); err != nil {
				return err
			}
			emptyDHCPSnapshotInjected.Store(true)
		}

		if resp.StatusCode == http.StatusOK && resp.Request.Method == http.MethodPost &&
			resp.Request.URL.EscapedPath() == fabricPath+"/networkAttachments/query" {
			if fault := attachmentImportFailure.Swap(importNoFault); fault != importNoFault {
				return mutateVRFsProxyJSON(resp, func(data map[string]any) error {
					rows, _ := data["attachments"].([]any)
					for _, raw := range rows {
						row, _ := raw.(map[string]any)
						if row["networkName"] != first || row["switchId"] != firstLeaf {
							continue
						}
						if fault == importPeerAttachment {
							row["peerSwitchId"] = pendingLeaf
						} else {
							row["attach"], row["status"] = false, "pending"
						}
						return nil
					}
					return fmt.Errorf("attachment import fault did not find the fixture row")
				})
			}
		}
		if resp.StatusCode == http.StatusOK && resp.Request.Method == http.MethodGet &&
			resp.Request.URL.EscapedPath() == fabricPath+"/networks/"+url.PathEscape(second) && disappearance.Load() != importNoFault &&
			targetDefinitionReads.Add(1) == 2 {
			switch disappearance.Swap(importNoFault) {
			case importMissingDuringRead:
				replaceVRFsProxyResponse(resp, http.StatusNotFound, []byte(`{"message":"fixture absent during first refresh"}`))
				return nil
			case importCaseTwinDuringRead:
				return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
					definition["networkName"] = strings.ToLower(second)
					return nil
				})
			}
		}
		if resp.StatusCode != http.StatusOK || resp.Request.Method != http.MethodGet || resp.Request.URL.EscapedPath() != definitionPath {
			return nil
		}
		switch importFailure.Swap(importNoFault) {
		case importLayer2:
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				definition["networkMode"] = "layer2"
				return nil
			})
		case importNoVRF:
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				definition["vrfName"] = "NA"
				return nil
			})
		case importWrongFabric:
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				definition["fabricName"] = "FOREIGN_" + suffix
				return nil
			})
		case importWrongNetworkType:
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				definition["networkType"] = "unsupportedFixtureType"
				return nil
			})
		default:
			return nil
		}
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.

	importStep := func(id string, imported, attachmentLeaves []string) resource.TestStep {
		return resource.TestStep{
			ResourceName: address, ImportState: true, ImportStateId: id, PreConfig: trace.start,
			ImportStateCheck: func(states []*terraform.InstanceState) error {
				requests := trace.stop()
				if err := checkNetworkImportTrace(requests, fabricPath, vrfName, imported); err != nil {
					return err
				}
				return checkNetworkImportState(states, fabric, vrfName, imported, first, attachmentLeaves, pendingLeaf, nonblankFreeform, second, servers)
			},
		}
	}
	invalidImport := func(id, problem string) resource.TestStep {
		return resource.TestStep{
			ResourceName: address, ImportState: true, ImportStateId: id,
			ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(problem)),
		}
	}
	invalidDefinition := func(fault int32, problem string) resource.TestStep {
		step := invalidImport(networkFixtureID(fabric, names[:1]), problem)
		step.PreConfig = func() { importFailure.Store(fault) }
		return step
	}

	invalidAttachment := func(fault int32, problem string) resource.TestStep {
		step := invalidImport(networkFixtureID(fabric, names[:1]), problem)
		step.PreConfig = func() {
			trace.start()
			attachmentImportFailure.Store(fault)
		}
		return step
	}
	checkReadOnlyTrace := func(requests []string) error {
		for _, request := range requests {
			if !strings.HasPrefix(request, "GET ") && !strings.HasPrefix(request, "POST "+fabricPath+"/networkAttachments/query") &&
				request != "POST "+fabricPath+"/vrfAttachments/query" {
				return fmt.Errorf("read-only Network operation sent mutation %s", request)
			}
		}
		return nil
	}

	checkPrerequisite := resource.ComposeTestCheckFunc(
		checkVRFAttachment(client, fabric, vrfName, firstLeaf, true, "", "deployed"),
		checkVRFAttachment(client, fabric, vrfName, pendingLeaf, true, "", "deployed"),
	)
	readDHCP := func() (gjson.Result, error) {
		ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
		defer cancel()
		exact := api.NewNetworkAPI(client, fabric).Definition(second)
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		raw, err := exact.Get(opts.Mods(nil)...)
		if err := ndapi.ClassifyRequestError(http.MethodGet, exact.GetUrl(), raw, err); err != nil {
			return gjson.Result{}, err
		}
		return gjson.GetBytes(raw, "l3Data.fabricData.dhcpServers"), nil
	}
	checkDHCP := func(_ *terraform.State) error {
		list, err := readDHCP()
		if err != nil {
			return err
		}
		got := list.Array()
		if len(got) != len(servers) {
			return fmt.Errorf("import fixture did not retain the exact DHCP relay entries")
		}
		for i, row := range got {
			if row.Get("serverAddress").String() != servers[i].ServerAddress ||
				row.Get("serverVrf").String() != servers[i].ServerVrf ||
				servers[i].ServerVrf == "" && row.Get("serverVrf").Exists() {
				return fmt.Errorf("import fixture DHCP relay entry %d changed", i+1)
			}
		}
		return nil
	}
	checkDeployed := resource.ComposeTestCheckFunc(checkPrerequisite,
		checkDHCP,
		checkNetworkAttachment(client, fabric, first, firstLeaf, true, "deployed"),
		checkNetworkAttachment(client, fabric, first, pendingLeaf, true, "deployed"),
		func(_ *terraform.State) error {
			rows, err := readNetworkAttachmentsForTest(client, fabric, first, pendingLeaf)
			if err != nil {
				return err
			}
			if len(rows) != 1 || rows[0].Freeform != nonblankFreeform {
				return fmt.Errorf("import fixture did not retain the configured nonblank freeform value")
			}
			return nil
		},
	)
	checkAttached := resource.ComposeTestCheckFunc(checkNetworkDefinitionMembership(client, address, model), checkDeployed)
	var explicitFreeformChecks []statecheck.StateCheck
	for _, leaf := range leaves {
		field := tfjsonpath.New("networks").AtMapKey(first).AtMapKey("attachments").AtMapKey(leaf).AtMapKey("freeform_config")
		value := ""
		if leaf == pendingLeaf {
			value = nonblankFreeform
		}
		explicitFreeformChecks = append(explicitFreeformChecks, statecheck.ExpectKnownValue(address, field, knownvalue.StringExact(value)))
	}
	disappearingDefinition := func(fault int32) resource.TestStep {
		return resource.TestStep{
			ResourceName: address, ImportState: true, ImportStateId: networkFixtureID(fabric, names),
			PreConfig: func() {
				trace.start()
				targetDefinitionReads.Store(0)
				disappearance.Store(fault)
			},
			ImportStateCheck: func(states []*terraform.InstanceState) error {
				if targetDefinitionReads.Load() != 2 || disappearance.Load() != importNoFault {
					return fmt.Errorf("first refresh did not receive the definition drift fixture")
				}
				requests := trace.stop()
				if err := checkReadOnlyTrace(requests); err != nil {
					return err
				}
				if countNetworkImportRequest(requests, "POST "+fabricPath+"/networkAttachments/query "+second) != 1 {
					return fmt.Errorf("first refresh queried attachments for an absent or foreign definition")
				}
				return checkNetworkImportState(states, fabric, vrfName, names[:1], first, leaves, pendingLeaf, nonblankFreeform, second, servers)
			},
		}
	}
	applied := make(map[string]networksDefinitionResponse, len(names))
	var vrfID int64
	var forgotState bool
	cli := &resource.AdditionalCLIOptions{}
	t.Cleanup(func() {
		cli.Plan.NoRefresh = false
		if !forgotState {
			return
		}
		for _, name := range names {
			if err := cleanupNetworkImportFixture(client, applied[name], leaves); err != nil {
				t.Errorf("restore cleanup for verified Network import fixture %q: %v", name, err)
			}
		}
		if vrfID == 0 || checkNetworksAbsent(client, fabric, names...)(nil) != nil {
			return
		}
		row, err := readVRFDefinitionForTest(client, fabric, vrfName)
		if errors.Is(err, ndapi.ErrNotFound) {
			return
		}
		if err != nil || row.FabricName != fabric || row.VRFName != vrfName || row.VRFID == nil || *row.VRFID != vrfID {
			t.Errorf("could not confirm ownership of leftover prerequisite %q: %v", vrfName, err)
			return
		}
		cleanupVRFTestFixtures(t, client, fabric, []string{vrfName}, leaves)
	})
	persistImport := func(importConfig string, attachmentLeaves []string) resource.TestStep {
		step := importStep(networkFixtureID(fabric, []string{second, first}), names, attachmentLeaves)
		step.Config, step.ImportStatePersist = importConfig, true
		step.PreConfig = func() {
			forgotState = true
			stateRemove()
			trace.start()
		}
		check := step.ImportStateCheck
		step.ImportStateCheck = func(states []*terraform.InstanceState) error {
			var networkStates []*terraform.InstanceState
			for _, state := range states {
				switch state.Ephemeral.Type {
				case "nd_networks":
					networkStates = append(networkStates, state)
				case "nd_vrfs":
					prefix := "vrfs." + vrfName
					if state.Attributes["fabric_name"] != fabric || state.Attributes[prefix+".vrf_id"] != strconv.FormatInt(vrfID, 10) {
						return fmt.Errorf("persisted Network import changed prerequisite VRF identity")
					}
					for _, leaf := range leaves {
						if state.Attributes[prefix+".attach_list."+leaf+".attach_state"] != "deployed" {
							return fmt.Errorf("persisted Network import changed prerequisite VRF attachment for %q", leaf)
						}
					}
				default:
					return fmt.Errorf("unexpected resource in persisted Network import state: %q", state.Ephemeral.Type)
				}
			}
			if len(states) != 2 || len(networkStates) != 1 {
				return fmt.Errorf("expected the persisted Network and prerequisite VRF fixture resources")
			}
			return check(networkStates)
		}
		return step
	}
	checkPlanState := func(definitionOnly bool) plancheck.PlanCheck {
		return networkRemovalPlanCheck(func(req plancheck.CheckPlanRequest) error {
			if definitionOnly && len(trace.stop()) != 0 {
				return fmt.Errorf("definition-only destroy plan unexpectedly made controller requests")
			}
			if definitionOnly {
				trace.beginDelete()
			}
			for _, change := range req.Plan.ResourceChanges {
				if change.Address != address {
					continue
				}
				if definitionOnly {
					for _, name := range names {
						attachmentPath := tfjsonpath.New("networks").AtMapKey(name).AtMapKey("attachments")
						value, err := tfjsonpath.Traverse(change.Change.Before, attachmentPath)
						if err != nil || value != nil {
							return fmt.Errorf("destroy prior state for %q was not definition-only", name)
						}
					}
				} else {
					attachmentPath := tfjsonpath.New("networks").AtMapKey(first).AtMapKey("attachments")
					for _, leaf := range leaves {
						value, err := tfjsonpath.Traverse(change.Change.Before, attachmentPath.AtMapKey(leaf).AtMapKey("freeform_config"))
						var expected any
						if leaf == pendingLeaf {
							expected = nonblankFreeform
						}
						if err != nil || value != expected {
							return fmt.Errorf("first ordinary refresh did not preserve the imported freeform value on %q", leaf)
						}
					}
				}
				return nil
			}
			return fmt.Errorf("imported Network resource missing from plan")
		})
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, leaves)
			if err := checkNetworksAbsent(client, fabric, append(slices.Clone(names), missing)...)(nil); err != nil {
				t.Fatal(err)
			}
		},
		WorkingDir:               workDir,
		AdditionalCLIOptions:     cli,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, names...), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig, Check: resource.ComposeTestCheckFunc(checkPrerequisite, func(_ *terraform.State) error {
				row, err := readVRFDefinitionForTest(client, fabric, vrfName)
				if err != nil {
					return err
				}
				if row.VRFID == nil {
					return fmt.Errorf("prerequisite VRF %q has no allocated ID", vrfName)
				}
				vrfID = *row.VRFID
				return nil
			})},
			{Config: initialConfig, Check: resource.ComposeTestCheckFunc(checkDeployed, func(_ *terraform.State) error {
				for _, name := range names {
					row, err := readNetworkDefinitionForTest(client, fabric, name)
					if err != nil {
						return err
					}
					if row.NetworkID == nil {
						return fmt.Errorf("Network %q has no allocated ID", name)
					}
					applied[name] = row
				}
				return nil
			})},
			importStep(networkFixtureID(fabric, names[:1]), names[:1], leaves),
			importStep(networkFixtureID(fabric, []string{second, first}), names, leaves),
			importStep(string(literalID), names, leaves),
			{
				// Keep explicit [] distinct from an absent DHCP field on import.
				ResourceName: address, ImportState: true, ImportStateId: networkFixtureID(fabric, names),
				PreConfig: func() {
					emptyDHCPSnapshotInjected.Store(false)
					emptyDHCPSnapshot.Store(true)
					trace.start()
				},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					emptyDHCPSnapshot.Store(false)
					requests := trace.stop()
					if !emptyDHCPSnapshotInjected.Load() {
						return fmt.Errorf("explicit-empty DHCP import fixture response was not applied")
					}
					if err := checkNetworkImportTrace(requests, fabricPath, vrfName, names); err != nil {
						return err
					}
					if len(states) != 1 {
						return fmt.Errorf("expected one imported Networks resource state")
					}
					attrs := states[0].Attributes
					if states[0].ID != networkFixtureID(fabric, names) || attrs["networks.%"] != strconv.Itoa(len(names)) {
						return fmt.Errorf("explicit-empty DHCP import changed the imported Network identities")
					}
					if got := attrs["networks."+second+".dhcp_servers.#"]; got != "0" {
						return fmt.Errorf("explicit empty DHCP list imported as %q, want an explicit empty list", got)
					}
					if got := attrs["networks."+first+".dhcp_servers.#"]; got != "" && got != "null" {
						return fmt.Errorf("absent DHCP field imported as %q, want null", got)
					}
					return nil
				},
			},
			disappearingDefinition(importMissingDuringRead),
			disappearingDefinition(importCaseTwinDuringRead),
			persistImport(config, leaves),
			{
				Config: config, PreConfig: trace.start,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan(), checkPlanState(false)}},
				Check: resource.ComposeTestCheckFunc(func(_ *terraform.State) error {
					queried := false
					for _, request := range trace.stop() {
						if strings.HasPrefix(request, "POST "+fabricPath+"/networkAttachments/query ") {
							queried = true
						} else if !strings.HasPrefix(request, "GET ") && request != "POST "+fabricPath+"/vrfAttachments/query" {
							return fmt.Errorf("first refresh unexpectedly sent %s", request)
						}
					}
					if !queried {
						return fmt.Errorf("the first ordinary plan did not refresh Network attachments")
					}
					return nil
				}, checkAttached),
			},
			{Config: alignedConfig, PreConfig: trace.start, ConfigStateChecks: explicitFreeformChecks,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)}},
				Check: resource.ComposeTestCheckFunc(func(_ *terraform.State) error {
					return checkReadOnlyTrace(trace.stop())
				}, checkAttached),
			},
			{Config: alignedConfig, PlanOnly: true},

			invalidImport(networkFixtureID(fabric, []string{first, first}), "is repeated"),
			invalidImport(networkFixtureID(fabric, []string{first, missing}), "does not exist in fabric"),
			invalidImport(networkFixtureID(fabric, nil), "at least one Network name"),
			invalidImport(url.PathEscape(fabric)+"/[%ZZ]", "invalid Network name encoding"),
			invalidImport(networkFixtureID(fabric, []string{second + "X"}), "must be 1 to 64 letters"),
			invalidImport(networkFixtureID(fabric, []string{first + "%3AX"}), "must be 1 to 64 letters"),
			invalidImport(networkFixtureID(fabric, []string{first + "%20X"}), "must be 1 to 64 letters"),
			invalidImport(`{"fabric_name":"example","networks":[],"networks":[]}`, "duplicate field"),
			invalidDefinition(importLayer2, "cannot be imported because it is not layer3"),
			invalidDefinition(importNoVRF, "cannot be imported because it is not layer3"),
			invalidDefinition(importWrongFabric, "response identity did not match the requested fabric"),
			invalidDefinition(importWrongNetworkType, "returned unsupported discriminator"),
			invalidAttachment(importPeerAttachment, "unclassified peer-bearing attachment row"),
			invalidAttachment(importUnprovenDetach, "has an unfinished detach without known attachment ownership"),
			{
				Config: alignedConfig, PlanOnly: true,
				PreConfig: func() {
					if importFailure.Swap(importNoFault) != importNoFault || attachmentImportFailure.Swap(importNoFault) != importNoFault {
						t.Fatal("import did not consume the expected fixture response")
					}
					if err := checkReadOnlyTrace(trace.stop()); err != nil {
						t.Fatal(err)
					}
				},
			},
			{Config: deployedAlignedConfig, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
				plancheck.ExpectKnownValue(address, tfjsonpath.New("deploy"), knownvalue.Bool(true)),
			}}, Check: checkDeployed},
			{
				Config: omitImportedDHCP,
				PreConfig: func() {
					trace.start()
					observeDHCPClear.Store(true)
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("networks").AtMapKey(second).AtMapKey("dhcp_servers"), knownvalue.Null()),
				},
				Check: resource.ComposeTestCheckFunc(checkPrerequisite, func(_ *terraform.State) error {
					observeDHCPClear.Store(false)
					var unexpected []string
					for _, request := range trace.stop() {
						if !strings.HasPrefix(request, "GET ") &&
							!strings.HasPrefix(request, "POST "+fabricPath+"/networkAttachments/query") &&
							request != "POST "+fabricPath+"/vrfAttachments/query" {
							unexpected = append(unexpected, request)
						}
					}
					if !slices.Equal(unexpected, []string{"PUT " + dhcpPath}) || badDHCPClearBody.Load() {
						return fmt.Errorf("expected one Network PUT without dhcpServers after removing imported DHCP, got %v", unexpected)
					}
					list, err := readDHCP()
					if err != nil {
						return err
					}
					if list.Exists() {
						return fmt.Errorf("omitting imported DHCP did not clear it on Nexus Dashboard")
					}
					return nil
				}),
			},
			{Config: omitImportedDHCP, PlanOnly: true},
			{Config: definitionsDeployConfig, Check: checkPrerequisite},
			persistImport(definitionsConfig, nil),
			{
				// Prerequisite-only configuration deletes Networks from
				// the unrefreshed definition-only imported state.
				Config: prerequisiteConfig,
				PreConfig: func() {
					if err := seedNetworkImportFixtureAttachments(client, applied[first], leaves); err != nil {
						t.Fatalf("seed attachments after definition-only import: %v", err)
					}
					if err := detachNetworkImportFixtureLeaf(client, applied[first], pendingLeaf, leaves); err != nil {
						t.Fatalf("stage pending out-of-band detach: %v", err)
					}
					cli.Plan.NoRefresh = true
					trace.start()
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroy),
					plancheck.ExpectResourceAction(prerequisiteAddress, plancheck.ResourceActionNoop), checkPlanState(true),
				}},
				Check: resource.ComposeTestCheckFunc(func(_ *terraform.State) error {
					cli.Plan.NoRefresh = false
					return trace.checkDelete()
				}, checkNetworksAbsent(client, fabric, names...), checkPrerequisite),
			},
		},
	})
}

func networkDefinitionFixtureModel(fabric, vrfName string, names []string) *resource_networks.NDFCNetworksModel {
	values := make(map[string]resource_networks.NDFCNetworksValue, len(names))
	for _, name := range names {
		values[name] = resource_networks.NDFCNetworksValue{VrfName: vrfName, DisplayName: name, NetworkMode: "layer3"}
	}
	var model *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&model, fabric, false, values)
	return model
}

func networkFixtureID(fabric string, orderedNames []string) string {
	encodedFabric := strings.ReplaceAll(url.QueryEscape(fabric), "+", "%20")
	// Fixture names use only RFC 3986 unreserved characters. The caller controls order.
	return encodedFabric + "/[" + strings.Join(orderedNames, ",") + "]"
}

func checkNetworkDefinitionMembership(client *nd.Client, address string, model *resource_networks.NDFCNetworksModel) resource.TestCheckFunc {
	names := make([]string, 0, len(model.Networks))
	for name := range model.Networks {
		names = append(names, name)
	}
	slices.Sort(names)
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(address, "id", networkFixtureID(model.FabricName, names)),
		resource.TestCheckResourceAttr(address, "networks.%", strconv.Itoa(len(names))),
	}
	checks = append(checks, NetworksModelHelperStateCheck(address, *model, path.Empty())...)
	for _, name := range names {
		definition := model.Networks[name]
		checks = append(checks, checkNetworkDefinition(client, model.FabricName, name, definition.VrfName, definition.DisplayName, address, true))
	}
	return resource.ComposeTestCheckFunc(checks...)
}

func sameNetworkDefinitionAllocation(before, after networksDefinitionResponse) bool {
	beforeMulticastGroup, afterMulticastGroup := before.multicastGroup(), after.multicastGroup()
	return before.NetworkID != nil && after.NetworkID != nil && *before.NetworkID == *after.NetworkID &&
		beforeMulticastGroup != nil && afterMulticastGroup != nil && *beforeMulticastGroup == *afterMulticastGroup &&
		before.VlanID == nil && after.VlanID == nil
}

func oneNetworkBatch(batches [][]string, want []string) bool {
	if len(want) == 0 {
		return len(batches) == 0
	}
	if len(batches) != 1 {
		return false
	}
	return slices.Equal(batches[0], want)
}

func createUnownedNetworkFixture(t *testing.T, client *nd.Client, fabric, name, vrfName, networkType, description string) (networksDefinitionResponse, error) {
	t.Helper()
	if err := checkNetworksAbsent(client, fabric, name)(nil); err != nil {
		return networksDefinitionResponse{}, err
	}
	t.Cleanup(func() {
		if err := removeUnownedNetworkFixture(client, fabric, name, vrfName, description); err != nil {
			t.Error(err)
		}
	})
	payload, err := json.Marshal(map[string]any{"networks": []map[string]string{{
		"fabricName": fabric, "networkName": name, "vrfName": vrfName,
		"networkType": networkType, "networkMode": "layer3", "displayName": description,
	}}})
	if err != nil {
		return networksDefinitionResponse{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
	defer cancel()
	request := api.NewNetworkAPI(client, fabric).Definitions()
	result, err := request.Post(payload, &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx})
	if err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err); err != nil {
		return networksDefinitionResponse{}, err
	}
	var response struct {
		Results []struct {
			Name   string `json:"networkName"`
			Status string `json:"status"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(result.Raw), &response); err != nil || len(response.Results) != 1 ||
		response.Results[0].Name != name || response.Results[0].Status != "success" {
		return networksDefinitionResponse{}, fmt.Errorf("unowned Network fixture create did not confirm exact success for %q", name)
	}
	return readNetworkDefinitionForTest(client, fabric, name)
}

func removeUnownedNetworkFixture(client *nd.Client, fabric, name, vrfName, description string) error {
	current, err := readNetworkDefinitionForTest(client, fabric, name)
	if errors.Is(err, ndapi.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if current.FabricName != fabric || current.NetworkName != name || current.VrfName != vrfName ||
		current.DisplayName != description || current.NetworkMode != "layer3" {
		return fmt.Errorf("refusing to remove Network %q because its fixture identity does not match", name)
	}
	payload, err := json.Marshal(map[string][]string{"networkNames": {name}})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
	defer cancel()
	request := api.NewNetworkAPI(client, fabric).Remove()
	result, err := request.Post(payload, &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx})
	err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err)
	return errors.Join(err, checkNetworksAbsent(client, fabric, name)(nil))
}

func countNetworkImportRequest(requests []string, expected string) int {
	count := 0
	for _, request := range requests {
		if request == expected {
			count++
		}
	}
	return count
}

func checkNetworkImportTrace(requests []string, fabricPath, vrfName string, imported []string) error {
	// ImportState and the first Read each validate the fabric, selected
	// definitions and their unique prerequisites once. Both Networks share a VRF.
	const readsPerIdentity = 2
	expected := []string{
		http.MethodGet + " " + fabricPath,
		http.MethodGet + " " + fabricPath + "/vrfs/" + url.PathEscape(vrfName),
	}
	for _, name := range imported {
		expected = append(expected, http.MethodGet+" "+fabricPath+"/networks/"+url.PathEscape(name),
			http.MethodPost+" "+fabricPath+"/networkAttachments/query "+name)
	}
	// Each import operation and its refresh also read all attachments of
	// each exact requested Network. These are read-only POST queries.
	remaining := make(map[string]int, len(expected))
	for _, request := range expected {
		remaining[request] = readsPerIdentity
	}
	for _, request := range requests {
		if remaining[request] == 0 {
			return fmt.Errorf("unexpected or repeated controller request during Network import and first refresh: %s", request)
		}
		remaining[request]--
	}
	for _, request := range expected {
		if count := remaining[request]; count != 0 {
			return fmt.Errorf("missing %d reads during Network import and first refresh: %s", count, request)
		}
	}
	return nil
}

func checkNetworkImportState(states []*terraform.InstanceState, fabric, vrfName string, names []string, attachedNetwork string, leaves []string, nonblankLeaf, nonblankFreeform, dhcpNetwork string, servers resource_networks.NDFCDhcpServersValues) error {
	if len(states) != 1 {
		return fmt.Errorf("expected one imported Network resource state, got %d", len(states))
	}
	state := states[0]
	attrs := state.Attributes
	if want := networkFixtureID(fabric, names); state.ID != want {
		return fmt.Errorf("expected canonical imported Network ID %q, got %q", want, state.ID)
	}
	if attrs["fabric_name"] != fabric || attrs["deploy"] != "false" || attrs["networks.%"] != strconv.Itoa(len(names)) {
		return fmt.Errorf("imported Networks state has incorrect fabric, deploy flag, or map size")
	}
	for _, name := range names {
		prefix := "networks." + name
		if attrs[prefix+".vrf_name"] != vrfName || attrs[prefix+".network_mode"] != "layer3" ||
			attrs[prefix+".deploy"] != "false" || attrs[prefix+".network_id"] == "" {
			return fmt.Errorf("imported Network %q has incorrect VRF, mode, deploy flag, or missing assigned ID", name)
		}
		count := attrs[prefix+".dhcp_servers.#"]
		if name == dhcpNetwork {
			if count != strconv.Itoa(len(servers)) {
				return fmt.Errorf("imported Network %q did not preserve its DHCP relay list", name)
			}
			for i, server := range servers {
				row := prefix + ".dhcp_servers." + strconv.Itoa(i) + "."
				serverVRF, vrfPresent := attrs[row+"server_vrf"]
				if attrs[row+"server_address"] != server.ServerAddress || serverVRF != server.ServerVrf || server.ServerVrf == "" && vrfPresent {
					return fmt.Errorf("imported Network %q has incorrect DHCP relay entry %d", name, i+1)
				}
			}
		} else if count != "" && count != "null" {
			return fmt.Errorf("imported Network %q unexpectedly has DHCP servers", name)
		}
		var expectedLeaves []string
		if name == attachedNetwork {
			expectedLeaves = leaves
		}
		attachmentPrefix := prefix + ".attachments."
		count = attrs[attachmentPrefix+"%"]
		if len(expectedLeaves) == 0 {
			if count != "" && count != "0" {
				return fmt.Errorf("imported Network %q unexpectedly adopted attachments", name)
			}
		} else if count != strconv.Itoa(len(expectedLeaves)) {
			return fmt.Errorf("imported Network %q did not save exactly %d attachments", name, len(expectedLeaves))
		}
		for _, leaf := range expectedLeaves {
			pair := attachmentPrefix + leaf
			if attrs[pair+".attached"] != "true" || attrs[pair+".attach_state"] != "deployed" {
				return fmt.Errorf("imported Network %q did not save the deployed attachment on %q", name, leaf)
			}
			value, configured := attrs[pair+".freeform_config"]
			if leaf == nonblankLeaf {
				if !configured || value != nonblankFreeform {
					return fmt.Errorf("imported Network %q did not keep nonblank freeform_config on %q", name, leaf)
				}
			} else if configured {
				return fmt.Errorf("imported Network %q did not normalize blank freeform_config to null on %q", name, leaf)
			}
		}
	}
	return nil
}

type networkImportTrace struct {
	sync.Mutex
	fabricPath, first, firstLeaf string
	names, leaves                []string
	requests, writes             []string
	active, deleting, terminal   bool
	missing                      map[string]bool
}

type networkImportCleanupObservation struct{}

func (trace *networkImportTrace) start() {
	trace.Lock()
	defer trace.Unlock()
	trace.requests, trace.active = nil, true
}

func (trace *networkImportTrace) stop() []string {
	trace.Lock()
	defer trace.Unlock()
	trace.active = false
	return slices.Clone(trace.requests)
}

func (trace *networkImportTrace) beginDelete() {
	trace.Lock()
	defer trace.Unlock()
	trace.active, trace.deleting = true, true
	trace.missing = make(map[string]bool)
}

func (trace *networkImportTrace) request(_ http.ResponseWriter, req *http.Request) bool {
	trace.Lock()
	defer trace.Unlock()
	path := req.URL.EscapedPath()
	if !trace.active || !strings.HasPrefix(path, "/api/v1/manage/fabrics") {
		return false
	}
	entry := req.Method + " " + path
	if !trace.deleting && req.Method == http.MethodPost && path == trace.fabricPath+"/networkAttachments/query" {
		var scope struct {
			Names    []string `json:"networkNames"`
			Switches []string `json:"switchIds"`
		}
		payload, err := readNetworkPortRequest(req)
		if err != nil || json.Unmarshal(payload, &scope) != nil || len(scope.Names) != 1 || len(scope.Switches) != 0 {
			entry += " unexpected scope"
		} else {
			entry += " " + scope.Names[0]
		}
	}
	trace.requests = append(trace.requests, entry)
	if !trace.deleting || req.Method == http.MethodGet {
		return false
	}
	endpoint, matched := strings.CutPrefix(path, trace.fabricPath+"/")
	if !matched || req.Method != http.MethodPost {
		trace.writes = append(trace.writes, "unexpected "+req.Method+" "+path)
		return false
	}
	if endpoint == "vrfAttachments/query" {
		return false
	}
	payload, err := readNetworkPortRequest(req)
	var scope struct {
		Names       []string                         `json:"networkNames"`
		Switches    []string                         `json:"switchIds"`
		Attachments []networkImportFixtureAttachment `json:"attachments"`
	}
	if err != nil || json.Unmarshal(payload, &scope) != nil {
		trace.writes = append(trace.writes, "unreadable "+endpoint)
		return false
	}
	wantedLeaves := slices.Clone(trace.leaves)
	slices.Sort(wantedLeaves)
	writesGroup := slices.Equal(scope.Names, []string{trace.first}) && slices.Equal(scope.Switches, wantedLeaves)
	switch endpoint {
	case "networkAttachments/query":
		if writesGroup && slices.Contains(trace.writes, "cleanup") {
			*req = *req.WithContext(context.WithValue(req.Context(), networkImportCleanupObservation{}, true))
		}
		return false
	case "networkAttachments":
		if len(scope.Attachments) == 1 && len(scope.Names) == 0 && len(scope.Switches) == 0 {
			pair := scope.Attachments[0]
			if pair.Name == trace.first && pair.Leaf == trace.firstLeaf && pair.Attach != nil && !*pair.Attach {
				trace.writes = append(trace.writes, "detach")
				return false
			}
		}
	case "networkActions/deploy":
		if writesGroup && len(scope.Attachments) == 0 {
			trace.writes = append(trace.writes, "cleanup")
			return false
		}
	case "networkActions/preview":
		if writesGroup && len(scope.Attachments) == 0 {
			trace.writes = append(trace.writes, "preview")
			return false
		}
	case "networkActions/remove":
		if trace.terminal && slices.Equal(scope.Names, trace.names) && len(scope.Switches) == 0 && len(scope.Attachments) == 0 {
			trace.writes = append(trace.writes, "remove")
			return false
		}
	}
	trace.writes = append(trace.writes, "unexpected "+endpoint+" scope or order")
	return false
}

func (trace *networkImportTrace) response(resp *http.Response) error {
	trace.Lock()
	defer trace.Unlock()
	if !trace.active || !trace.deleting {
		return nil
	}
	if resp.StatusCode == http.StatusNotFound && resp.Request.Method == http.MethodGet && slices.Contains(trace.writes, "remove") {
		for _, name := range trace.names {
			if resp.Request.URL.EscapedPath() == trace.fabricPath+"/networks/"+url.PathEscape(name) {
				trace.missing[name] = true
			}
		}
	}
	if resp.StatusCode == http.StatusOK && resp.Request.Context().Value(networkImportCleanupObservation{}) == true {
		return mutateVRFsProxyJSON(resp, func(data map[string]any) error {
			raw, err := json.Marshal(data)
			if err != nil {
				return err
			}
			rows, err := decodeNetworkImportFixtureRows(raw, trace.first, trace.leaves)
			if err != nil {
				return err
			}
			trace.terminal = networkImportFixtureRowsTerminal(rows)
			return nil
		})
	}
	return nil
}

func (trace *networkImportTrace) checkDelete() error {
	trace.Lock()
	defer trace.Unlock()
	trace.active, trace.deleting = false, false
	if !slices.Equal(trace.writes, []string{"detach", "cleanup", "preview", "remove"}) || !trace.terminal || len(trace.missing) != len(trace.names) {
		return fmt.Errorf("direct imported Network delete got writes %v, terminal=%t, exact 404s=%v", trace.writes, trace.terminal, trace.missing)
	}
	return nil
}

// Run the same state-only CLI operation used by the VRF persisted import test,
// with a private working directory and only the disposable Network address.
func networkImportStateRemove(t *testing.T, workDir, address string) func() {
	t.Helper()
	binary := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if binary == "" && os.Getenv("TF_ACC_TERRAFORM_VERSION") == "" {
		binary, _ = exec.LookPath("terraform")
	}
	var installDir string
	if binary == "" {
		installDir = t.TempDir()
		t.Setenv("TF_ACC_TEMP_DIR", installDir)
	}
	return func() {
		t.Helper()
		states, err := filepath.Glob(filepath.Join(workDir, "work*", "terraform.tfstate"))
		if err != nil || len(states) != 1 {
			t.Fatalf("expected one private import state file, found %d: %v", len(states), err)
		}
		if binary == "" {
			name := "terraform"
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			binaries, err := filepath.Glob(filepath.Join(installDir, "plugintest-terraform*", name))
			if err != nil || len(binaries) != 1 {
				t.Fatalf("expected one Terraform binary installed by the acceptance harness, found %d: %v", len(binaries), err)
			}
			binary = binaries[0]
		}
		binary, err = filepath.Abs(binary)
		if err != nil {
			t.Fatalf("resolve the acceptance Terraform binary: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, "state", "rm", "-state="+states[0], address)
		cmd.Dir = filepath.Dir(states[0])
		cmd.Env = []string{"CHECKPOINT_DISABLE=1", "TF_IN_AUTOMATION=1"}
		if err := cmd.Run(); err != nil {
			t.Fatalf("remove the fixture address from private Terraform state: %v", err)
		}
	}
}

type networkImportFixtureAttachment struct {
	Name   string `json:"networkName"`
	Leaf   string `json:"switchId"`
	Peer   string `json:"peerSwitchId"`
	Attach *bool  `json:"attach"`
	Status string `json:"status"`
	VLAN   *int64 `json:"vlanId"`
}

func decodeNetworkImportFixtureRows(raw []byte, name string, leaves []string) ([]networkImportFixtureAttachment, error) {
	type pagination struct {
		Counts *struct {
			Total     int `json:"total"`
			Remaining int `json:"remaining"`
		} `json:"counts"`
	}
	var result struct {
		Attachments *[]networkImportFixtureAttachment `json:"attachments"`
		Meta        *pagination                       `json:"meta"`
		Metadata    *pagination                       `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.Attachments == nil || (result.Meta == nil && result.Metadata == nil) {
		return nil, fmt.Errorf("Network import fixture attachment readback is malformed")
	}
	for _, page := range []*pagination{result.Meta, result.Metadata} {
		if page != nil && (page.Counts == nil || page.Counts.Total != len(*result.Attachments) || page.Counts.Remaining != 0) {
			return nil, fmt.Errorf("Network import fixture attachment readback is incomplete")
		}
	}
	seen := make(map[string]bool)
	for _, row := range *result.Attachments {
		if row.Name != name || !slices.Contains(leaves, row.Leaf) || row.Peer != "" || row.Attach == nil || seen[row.Leaf] {
			return nil, fmt.Errorf("Network import fixture attachment readback has an unexpected or duplicate pair")
		}
		seen[row.Leaf] = true
	}
	return *result.Attachments, nil
}

func networkImportFixtureRowsTerminal(rows []networkImportFixtureAttachment) bool {
	for _, row := range rows {
		if *row.Attach || row.Status != "notApplicable" {
			return false
		}
	}
	return true
}

func verifyNetworkImportFixture(client *nd.Client, applied networksDefinitionResponse) error {
	if applied.FabricName == "" || applied.NetworkName == "" || applied.NetworkID == nil {
		return fmt.Errorf("missing verified fixture identity")
	}
	current, err := readNetworkDefinitionForTest(client, applied.FabricName, applied.NetworkName)
	if err != nil {
		return err
	}
	if current.FabricName != applied.FabricName || current.NetworkName != applied.NetworkName || current.VrfName != applied.VrfName ||
		current.DisplayName != applied.DisplayName || current.NetworkType != applied.NetworkType || current.NetworkMode != applied.NetworkMode ||
		current.NetworkID == nil || *current.NetworkID != *applied.NetworkID {
		return fmt.Errorf("controller definition does not match the applied import fixture")
	}
	return nil
}

func readNetworkImportFixtureRows(ctx context.Context, client *nd.Client, fixture networksDefinitionResponse, leaves []string) ([]networkImportFixtureAttachment, error) {
	// All rows are read so fallback cleanup refuses foreign leaves or peers.
	payload, err := json.Marshal(map[string][]string{"networkNames": {fixture.NetworkName}})
	if err != nil {
		return nil, err
	}
	request := api.NewNetworkAPI(client, fixture.FabricName).AttachmentQuery(0, 500)
	response, err := request.Post(payload, &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx})
	if err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(response.Raw), err); err != nil {
		return nil, err
	}
	return decodeNetworkImportFixtureRows([]byte(response.Raw), fixture.NetworkName, leaves)
}

func detachNetworkImportFixtureRows(ctx context.Context, client *nd.Client, fabric string, rows []networkImportFixtureAttachment) error {
	var pairs []map[string]any
	for _, row := range rows {
		if *row.Attach {
			pair := map[string]any{"networkName": row.Name, "switchId": row.Leaf, "attach": false}
			if row.VLAN != nil {
				pair["vlanId"] = *row.VLAN
			}
			pairs = append(pairs, pair)
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	payload, err := json.Marshal(map[string]any{"attachments": pairs})
	if err != nil {
		return err
	}
	request := api.NewNetworkAPI(client, fabric).Attachments()
	result, err := request.Post(payload, &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx})
	return ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err)
}

func detachNetworkImportFixtureLeaf(client *nd.Client, fixture networksDefinitionResponse, leaf string, leaves []string) error {
	if err := verifyNetworkImportFixture(client, fixture); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
	defer cancel()
	rows, err := readNetworkImportFixtureRows(ctx, client, fixture, leaves)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Leaf == leaf && *row.Attach {
			if err := detachNetworkImportFixtureRows(ctx, client, fixture.FabricName, []networkImportFixtureAttachment{row}); err != nil {
				return err
			}
			return checkNetworkAttachment(client, fixture.FabricName, fixture.NetworkName, leaf, false, "pending")(nil)
		}
	}
	return fmt.Errorf("out-of-band detach requires an exact attached nonpeer fixture pair")
}

func cleanupNetworkImportFixture(client *nd.Client, fixture networksDefinitionResponse, leaves []string) error {
	if err := verifyNetworkImportFixture(client, fixture); errors.Is(err, ndapi.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rows, err := readNetworkImportFixtureRows(ctx, client, fixture, leaves)
	if err != nil {
		return err
	}
	if err := detachNetworkImportFixtureRows(ctx, client, fixture.FabricName, rows); err != nil {
		return err
	}
	var pending []string
	for _, row := range rows {
		if *row.Attach || row.Status != "notApplicable" {
			pending = append(pending, row.Leaf)
		}
	}
	if len(pending) != 0 {
		payload, err := json.Marshal(map[string][]string{"networkNames": {fixture.NetworkName}, "switchIds": pending})
		if err != nil {
			return err
		}
		request := api.NewNetworkAPI(client, fixture.FabricName).Deploy()
		guard := ndapi.Acquire(fixture.FabricName, "", ndapi.LockDeploy)
		result, err := request.DeployPost(payload, &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx})
		guard.Release()
		if err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err); err != nil {
			return err
		}
		if err := utils.PollUntil(ctx, time.Second, 2*time.Minute, func(pollCtx context.Context) (bool, error) {
			actual, err := readNetworkImportFixtureRows(pollCtx, client, fixture, leaves)
			return err == nil && networkImportFixtureRowsTerminal(actual), err
		}); err != nil {
			return err
		}
	}
	if err := verifyNetworkImportFixture(client, fixture); err != nil {
		return err
	}
	return removeUnownedNetworkFixture(client, fixture.FabricName, fixture.NetworkName, fixture.VrfName, fixture.DisplayName)
}

func seedNetworkImportFixtureAttachments(client *nd.Client, fixture networksDefinitionResponse, leaves []string) error {
	if err := verifyNetworkImportFixture(client, fixture); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
	defer cancel()
	rows, err := readNetworkImportFixtureRows(ctx, client, fixture, leaves)
	if err != nil {
		return err
	}
	if !networkImportFixtureRowsTerminal(rows) {
		return fmt.Errorf("definition-only fixture already has attached or unfinished rows")
	}
	var pairs []map[string]any
	for _, leaf := range leaves {
		pairs = append(pairs, map[string]any{"networkName": fixture.NetworkName, "switchId": leaf, "attach": true, "interfaces": []any{}})
	}
	body, err := json.Marshal(map[string]any{"attachments": pairs})
	if err != nil {
		return err
	}
	request := api.NewNetworkAPI(client, fixture.FabricName).Attachments()
	response, err := request.Post(body, &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx})
	if err := ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(response.Raw), err); err != nil {
		return err
	}
	for _, leaf := range leaves {
		if err := checkNetworkAttachment(client, fixture.FabricName, fixture.NetworkName, leaf, true, "pending")(nil); err != nil {
			return err
		}
	}
	return nil
}

func TestAccNetworksResourceDeployConvergenceRecoveryConcurrentDeploy(t *testing.T) {
	testAccNetworksDeployAdmission(t, false)
}

func TestAccNetworksResourceDeployConvergenceRecoveryConcurrentCleanup(t *testing.T) {
	testAccNetworksDeployAdmission(t, true)
}

func testAccNetworksDeployAdmission(t *testing.T, cleanup bool) {
	t.Helper()
	cfg, client, leafA := vrfsLifecycleSetup(t)
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || leafA == cfg.ND.Switches[1] {
		t.Skip("nd.switches must provide two distinct independent leaf serials")
	}
	leafB := cfg.ND.Switches[1]
	fabric := cfg.ND.Fabric
	const label = "deploy_admission"
	const address = "nd_networks." + label
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_ADMIT_VRF_" + suffix
	names := []string{"TF_ACC_NET_ADMIT_A_" + suffix, "TF_ACC_NET_ADMIT_B_" + suffix, "TF_ACC_NET_ADMIT_C_" + suffix}
	leaves := map[string]string{names[0]: leafA, names[1]: leafB, names[2]: leafA}
	vrfValue := vrfsLifecycleValue("Network group admission prerequisite", leafA, "", true)
	vrfValue.AttachList[leafB] = resource_vrfs.NDFCAttachListValue{}
	var vrf *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&vrf, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{vrfName: vrfValue})
	networks := make(map[string]resource_networks.NDFCNetworksValue, len(names))
	for _, name := range names {
		networks[name] = resource_networks.NDFCNetworksValue{VrfName: vrfName, DisplayName: name, NetworkMode: "layer3",
			Attachments: map[string]resource_networks.NDFCAttachmentsValue{leaves[name]: {}}}
	}
	var initial, desired *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&initial, fabric, cleanup, networks)
	if cleanup {
		helper.GenerateNetworksObject(&desired, fabric, true, nil)
	} else {
		helper.GenerateNetworksObject(&desired, fabric, true, networks)
	}
	var stepCount int
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	startConfig := networksConfigForStep(t, &stepCount, label, vrf, initial)
	targetConfig := networksConfigForStep(t, &stepCount, label, vrf, desired)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	type exactObservationKey struct{}
	type startLockProbesKey struct{}
	type deployScopeKey struct{}
	type actionScope struct {
		Names    []string `json:"networkNames"`
		Switches []string `json:"switchIds"`
	}
	type lockProbeResult struct {
		name string
		err  error
	}
	var trace struct {
		sync.Mutex
		active       bool
		deploy       map[string][]time.Time
		previewFor   *actionScope
		terminal     map[string]time.Time
		probeStarted bool
		probeTimes   map[string]time.Time
		probeErrors  map[string]error
		removals     int
		problems     []string
	}
	trace.probeTimes = make(map[string]time.Time)
	trace.probeErrors = make(map[string]error)
	probeName := "TF_ACC_NETWORK_LOCK_PROBE"
	otherFabric := fabric + "_LOCK_PROBE"
	probeFabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	otherFabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(otherFabric)
	probeResults := make(chan lockProbeResult, 3)
	probeServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var operation string
		switch {
		case req.Method == http.MethodPut && req.URL.EscapedPath() == probeFabricPath+"/networks/"+url.PathEscape(probeName):
			operation = "same-fabric PUT"
		case req.Method == http.MethodPost && req.URL.EscapedPath() == probeFabricPath+"/networks":
			operation = "same-fabric POST"
		case req.Method == http.MethodPut && req.URL.EscapedPath() == otherFabricPath+"/networks/"+url.PathEscape(probeName):
			operation = "other-fabric PUT"
		default:
			http.NotFound(w, req)
			return
		}
		trace.Lock()
		trace.probeTimes[operation] = time.Now()
		trace.Unlock()
		writeVRFsProxyJSON(w, http.StatusOK, map[string]any{})
	}))
	t.Cleanup(probeServer.Close)
	probeClient, err := nd.NewClient(probeServer.URL, "/api/v1", "", "", "", false, nd.MaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	probeClient.HttpClient = probeServer.Client()
	probeClient.Token = "local-fixture"
	probeClient.AuthTimeStamp = time.Now()
	probeClient.AuthTokenTimeout = time.Hour
	startLockProbes := func() {
		for _, probe := range []struct{ name, fabric, method string }{
			{"same-fabric PUT", fabric, http.MethodPut},
			{"same-fabric POST", fabric, http.MethodPost},
			{"other-fabric PUT", otherFabric, http.MethodPut},
		} {
			started := make(chan struct{})
			go func(probe struct{ name, fabric, method string }) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				defer cancel()
				opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
				client := api.NewNetworkAPI(&probeClient, probe.fabric)
				close(started)
				var err error
				if probe.method == http.MethodPut {
					_, err = client.Definition(probeName).Put([]byte(`{}`), &opts)
				} else {
					_, err = client.Definitions().Post([]byte(`{"networks":[]}`), &opts)
				}
				probeResults <- lockProbeResult{name: probe.name, err: err}
			}(probe)
			<-started
		}
	}
	waitForLockProbes := func(timeout time.Duration) error {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		for {
			trace.Lock()
			started, completed := trace.probeStarted, len(trace.probeErrors)
			trace.Unlock()
			if !started {
				return fmt.Errorf("lock probes were never started during the held Network observation")
			}
			if completed == 3 {
				return nil
			}
			select {
			case result := <-probeResults:
				trace.Lock()
				trace.probeErrors[result.name] = result.err
				trace.Unlock()
			case <-timer.C:
				return fmt.Errorf("timed out waiting for all three local lock probes")
			}
		}
	}
	t.Cleanup(func() {
		trace.Lock()
		started := trace.probeStarted
		trace.Unlock()
		if started {
			if err := waitForLockProbes(3 * time.Minute); err != nil {
				t.Errorf("local lock probe goroutines did not finish: %v", err)
			}
		}
	})
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint, inside := strings.CutPrefix(req.URL.EscapedPath(), fabricPath+"/")
		if !trace.active || !inside || req.Method == http.MethodGet || endpoint == "vrfAttachments/query" {
			return false
		}
		if cleanup && endpoint == "networkAttachments" && req.Method == http.MethodPost {
			return false
		}
		raw, err := readNetworkPortRequest(req)
		var scope actionScope
		if err != nil || json.Unmarshal(raw, &scope) != nil || req.Method != http.MethodPost {
			trace.problems = append(trace.problems, "unexpected request "+req.Method+" "+endpoint)
			return false
		}
		if endpoint == "networkActions/remove" {
			if !cleanup || len(trace.terminal) != len(names) || !slices.Equal(scope.Names, names) || len(scope.Switches) != 0 {
				trace.problems = append(trace.problems, "definition removal before complete convergence or with unexpected scope")
			}
			trace.removals++
			return false
		}
		if endpoint == "networkAttachments/query" && len(scope.Switches) == 0 {
			return false // Discovery and refresh use the unscoped per-Network read.
		}
		switch endpoint {
		case "networkAttachments/query":
			for _, name := range scope.Names {
				if leaves[name] == "" || !slices.Contains(scope.Switches, leaves[name]) {
					trace.problems = append(trace.problems, "unexpected Network observation scope")
					return false
				}
			}
			*req = *req.WithContext(context.WithValue(req.Context(), exactObservationKey{}, scope.Names))
			if len(trace.deploy[names[0]]) > 0 && !trace.probeStarted {
				trace.probeStarted = true
				*req = *req.WithContext(context.WithValue(req.Context(), startLockProbesKey{}, true))
			}
		case "networkActions/deploy":
			if trace.previewFor != nil {
				trace.problems = append(trace.problems, "Network deploy arrived before the previous accepted deploy's preview")
			}
			if len(scope.Names) == 0 {
				trace.problems = append(trace.problems, "Network deployment scope omitted names")
				return false
			}
			for _, name := range scope.Names {
				if leaves[name] == "" || !slices.Equal(scope.Switches, []string{leaves[name]}) {
					trace.problems = append(trace.problems, "unexpected Network deployment scope")
					return false
				}
				trace.deploy[name] = append(trace.deploy[name], time.Now())
			}
			slices.Sort(scope.Names)
			*req = *req.WithContext(context.WithValue(req.Context(), deployScopeKey{}, &scope))
		case "networkActions/preview":
			slices.Sort(scope.Names)
			expected := trace.previewFor
			if expected == nil || !slices.Equal(scope.Names, expected.Names) || !slices.Equal(scope.Switches, expected.Switches) {
				trace.problems = append(trace.problems, "Network preview did not match one accepted deploy awaiting preview")
				return false
			}
			trace.previewFor = nil
		default:
			trace.problems = append(trace.problems, "unexpected Network request "+endpoint)
		}
		return false
	}, func(resp *http.Response) error {
		if scope, ok := resp.Request.Context().Value(deployScopeKey{}).(*actionScope); ok {
			// The SDK accepts any successful 2xx deployment response.
			if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
				trace.Lock()
				if trace.previewFor != nil {
					trace.problems = append(trace.problems, "Network deploy was accepted while another preview was still pending")
				}
				trace.previewFor = scope
				trace.Unlock()
			}
			return nil
		}
		if resp.Request.Context().Value(startLockProbesKey{}) == true {
			startLockProbes()
		}
		requested, tracked := resp.Request.Context().Value(exactObservationKey{}).([]string)
		if !tracked || resp.StatusCode != http.StatusOK {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(data map[string]any) error {
			rows, ok := data["attachments"].([]any)
			if !ok {
				return fmt.Errorf("Network batch query omitted attachments")
			}
			trace.Lock()
			defer trace.Unlock()
			byName := make(map[string]map[string]any)
			for _, raw := range rows {
				row, ok := raw.(map[string]any)
				name, _ := row["networkName"].(string)
				if !ok || !slices.Contains(requested, name) {
					return fmt.Errorf("observation returned unexpected Network row")
				}
				if row["switchId"] == leaves[name] {
					byName[name] = row
				}
			}
			for _, name := range requested {
				row := byName[name]
				terminal := cleanup && (row == nil || row["attach"] == false && row["status"] == "notApplicable") ||
					!cleanup && row["attach"] == true && row["status"] == "deployed"
				if terminal && len(trace.deploy[name]) > 0 && trace.terminal[name].IsZero() {
					trace.terminal[name] = time.Now()
				}
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	check := func(_ *terraform.State) error {
		trace.Lock()
		trace.active = false
		trace.Unlock()
		if err := waitForLockProbes(10 * time.Second); err != nil {
			return err
		}
		trace.Lock()
		defer trace.Unlock()
		a, b, c := trace.deploy[names[0]], trace.deploy[names[1]], trace.deploy[names[2]]
		if len(a) != 1 || len(b) != 1 || len(c) != 1 || len(trace.terminal) != 3 || len(trace.problems) > 0 {
			return fmt.Errorf("unexpected group trace: submissions=[%d %d %d], terminal=%d, failures=%v", len(a), len(b), len(c), len(trace.terminal), trace.problems)
		}
		if trace.previewFor != nil {
			return fmt.Errorf("missing Network preview for the last accepted deploy")
		}
		if b[0].After(trace.terminal[names[0]]) || c[0].After(trace.terminal[names[0]]) {
			return fmt.Errorf("other staged pairs were not submitted in the initial eligible batches")
		}
		if cleanup && trace.removals != 1 || !cleanup && trace.removals != 0 {
			return fmt.Errorf("unexpected definition removal count after convergence: %d", trace.removals)
		}
		for _, operation := range []string{"same-fabric PUT", "same-fabric POST", "other-fabric PUT"} {
			if err := trace.probeErrors[operation]; err != nil {
				return fmt.Errorf("%s lock probe failed: %w", operation, err)
			}
			if trace.probeTimes[operation].IsZero() {
				return fmt.Errorf("%s lock probe did not reach its local API server", operation)
			}
		}
		lastTerminal := trace.terminal[names[0]]
		for _, name := range names[1:] {
			if trace.terminal[name].After(lastTerminal) {
				lastTerminal = trace.terminal[name]
			}
		}
		for _, operation := range []string{"same-fabric PUT", "same-fabric POST"} {
			if trace.probeTimes[operation].Before(lastTerminal) {
				return fmt.Errorf("%s reached its local API before all Network groups were terminal", operation)
			}
		}
		if !trace.probeTimes["other-fabric PUT"].Before(lastTerminal) {
			return fmt.Errorf("other-fabric PUT did not proceed while Network convergence held the lock")
		}
		return nil
	}
	checks := []resource.TestCheckFunc{check}
	if cleanup {
		checks = append(checks, resource.TestCheckResourceAttr(address, "networks.%", "0"), checkNetworksAbsent(client, fabric, names...))
	} else {
		for _, name := range names {
			checks = append(checks, checkNetworkAttachment(client, fabric, name, leaves[name], true, "deployed"))
		}
	}
	for _, leaf := range []string{leafA, leafB} {
		checks = append(checks, checkVRFAttachment(client, fabric, vrfName, leaf, true, "", "deployed"))
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leafA, leafB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, names...), checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{Config: vrfConfig},
			{Config: startConfig},
			{Config: targetConfig, PreConfig: func() {
				trace.Lock()
				defer trace.Unlock()
				trace.active = true
				trace.deploy, trace.terminal = make(map[string][]time.Time), make(map[string]time.Time)
				trace.previewFor = nil
				trace.probeTimes, trace.probeErrors = make(map[string]time.Time), make(map[string]error)
				trace.probeStarted = false
			}, Check: resource.ComposeTestCheckFunc(checks...)},
			{Config: targetConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceDeployAllPolicy(t *testing.T) {
	testAccNetworksResourceDeployPolicy(t, true)
}

func TestAccNetworksResourceDeployPerNetworkPolicy(t *testing.T) {
	testAccNetworksResourceDeployPolicy(t, false)
}

func testAccNetworksResourceDeployPolicy(t *testing.T, rootPolicy bool) {
	t.Helper()
	cfg := helper.GetConfig("global")
	leafA, _, leafB, _ := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_POLICY_VRF_" + suffix
	a, b, noTargets := "TF_ACC_NET_POLICY_A_"+suffix, "TF_ACC_NET_POLICY_B_"+suffix, "TF_ACC_NET_POLICY_C_"+suffix
	vrf := vrfsLifecycleValue("Network deploy policy prerequisite", leafB, "", true)
	vrf.AttachList[leafA] = resource_vrfs.NDFCAttachListValue{}
	var prerequisite *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&prerequisite, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{vrfName: vrf})
	const label = "deploy_policy"
	const address = "nd_networks." + label
	var stepCount int
	makeConfigWithA := func(rootDeploy, deployA, deployB, deployNoTargets bool, aDisplay, bDisplay, aFreeform string, stageNoTargets bool) string {
		noTargetValue := resource_networks.NDFCNetworksValue{VrfName: vrfName, NetworkMode: "layer3", DisplayName: "PolicyNoTargets", Deploy: deployNoTargets}
		if stageNoTargets {
			noTargetValue.Attachments = map[string]resource_networks.NDFCAttachmentsValue{leafA: {}}
		}
		var model *resource_networks.NDFCNetworksModel
		helper.GenerateNetworksObject(&model, fabric, rootDeploy, map[string]resource_networks.NDFCNetworksValue{
			a: {VrfName: vrfName, NetworkMode: "layer3", DisplayName: aDisplay, Deploy: deployA,
				Attachments: map[string]resource_networks.NDFCAttachmentsValue{leafA: {FreeformConfig: aFreeform}}},
			b: {VrfName: vrfName, NetworkMode: "layer3", DisplayName: bDisplay, Deploy: deployB,
				Attachments: map[string]resource_networks.NDFCAttachmentsValue{leafA: {}, leafB: {}}},
			noTargets: noTargetValue,
		})
		return networksConfigForStep(t, &stepCount, label, prerequisite, model)
	}
	makeConfig := func(rootDeploy, deployA, deployB, deployNoTargets bool, bDisplay string, stageNoTargets ...bool) string {
		stage := len(stageNoTargets) > 0 && stageNoTargets[0]
		return makeConfigWithA(rootDeploy, deployA, deployB, deployNoTargets, "PolicyA", bDisplay, "", stage)
	}
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	initialConfig := makeConfig(false, false, false, false, "PolicyB")
	firstDeploy := makeConfig(rootPolicy, !rootPolicy, false, false, "PolicyB")
	nextDeploy := makeConfig(rootPolicy, !rootPolicy, !rootPolicy, !rootPolicy, "PolicyBUpdated")
	disabled := makeConfig(false, false, !rootPolicy, !rootPolicy, "PolicyBUpdated")
	conflicting := makeConfig(true, true, false, false, "PolicyBUpdated")
	retryFreeform := "! TF_ACC_NET_POLICY_RETRY_" + suffix
	selectiveToRootFreeform := ""
	if rootPolicy {
		selectiveToRootFreeform = retryFreeform
	}
	selectiveToRoot := makeConfigWithA(true, false, false, false, "PolicyA", "PolicyBUpdated", selectiveToRootFreeform, rootPolicy)
	retrySeed := makeConfigWithA(true, false, false, false, "PolicyA", "PolicyBUpdated", retryFreeform, false)
	failedScopeSwitch := makeConfigWithA(false, false, true, false, "PolicyA", "PolicyBUpdated", retryFreeform, true)
	allDeployOff := makeConfig(false, false, false, false, "PolicyBUpdated")
	disabledField := "`deploy`"
	if !rootPolicy {
		disabledField = fmt.Sprintf("`networks[%q].deploy`", a)
	}
	disabledDiagnostic := vrfsWrappedDiagnosticPattern(disabledField + " cannot change from true to false")
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	var trace struct {
		sync.Mutex
		active                bool
		rejectDeployFor       string
		failAttachmentWrite   bool
		mutations             []string
		deployments, previews []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		if !trace.active {
			return false
		}
		p := req.URL.EscapedPath()
		if req.Method == http.MethodPost && p == fabricPath+"/networkAttachments" && trace.failAttachmentWrite {
			trace.failAttachmentWrite = false
			trace.mutations = append(trace.mutations, req.Method+" "+p)
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"errorMessage": "fixture scope-switch attachment rejection"})
			return true
		}
		if req.Method == http.MethodPost && (p == fabricPath+"/networkActions/deploy" || p == fabricPath+"/networkActions/preview") {
			preview := p == fabricPath+"/networkActions/preview"
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			var scope struct {
				Names    []string `json:"networkNames"`
				Switches []string `json:"switchIds"`
			}
			observed := "invalid deployment scope"
			if err == nil && json.Unmarshal(body, &scope) == nil && len(scope.Names) != 0 && len(scope.Switches) != 0 {
				slices.Sort(scope.Names)
				slices.Sort(scope.Switches)
				observed = strings.Join(scope.Names, ",") + "/" + strings.Join(scope.Switches, ",")
			}
			if preview {
				trace.previews = append(trace.previews, observed)
			} else {
				trace.deployments = append(trace.deployments, observed)
				if slices.Contains(scope.Names, trace.rejectDeployFor) {
					trace.rejectDeployFor = ""
					writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"errorMessage": "fixture deployment rejection"})
					return true
				}
			}
		} else if req.Method == http.MethodPut && strings.HasPrefix(p, fabricPath+"/networks/") ||
			req.Method == http.MethodPost && (p == fabricPath+"/networks" || p == fabricPath+"/networkAttachments" || p == fabricPath+"/networkActions/remove") {
			trace.mutations = append(trace.mutations, req.Method+" "+p)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The proxy uses a loopback test certificate.
	startTrace := func() {
		trace.Lock()
		defer trace.Unlock()
		trace.active, trace.mutations, trace.deployments, trace.previews = true, nil, nil, nil
	}
	checkTrace := func(mutations, deployments []string) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			trace.Lock()
			defer trace.Unlock()
			trace.active = false
			if !slices.Equal(trace.previews, trace.deployments) {
				return fmt.Errorf("Network preview scope or order diverged from deployments: previews %v deployments %v", trace.previews, trace.deployments)
			}
			slices.Sort(trace.deployments)
			slices.Sort(deployments)
			if !slices.Equal(trace.mutations, mutations) || !slices.Equal(trace.deployments, deployments) {
				return fmt.Errorf("Network deploy trace: writes %v, want %v; deployments %v, want %v", trace.mutations, mutations, trace.deployments, deployments)
			}
			return nil
		}
	}
	bSwitches := []string{leafA, leafB}
	slices.Sort(bSwitches)
	aGroup, bGroup := a+"/"+leafA, b+"/"+strings.Join(bSwitches, ",")
	firstGroups, firstBStatus := []string{aGroup}, "pending"
	if rootPolicy {
		firstGroups, firstBStatus = []string{a + "," + b + "/" + leafA, b + "/" + leafB}, "deployed"
	}
	checkRows := func(aStatus, bStatus string, noTargetsStatus ...string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{
			checkNetworkAttachment(client, fabric, a, leafA, true, aStatus),
			checkNetworkAttachment(client, fabric, b, leafA, true, bStatus),
			checkNetworkAttachment(client, fabric, b, leafB, true, bStatus),
		}
		if len(noTargetsStatus) > 0 && noTargetsStatus[0] != "" {
			checks = append(checks, checkNetworkAttachment(client, fabric, noTargets, leafA, true, noTargetsStatus[0]))
		}
		return resource.ComposeTestCheckFunc(checks...)
	}
	checkRejectedTransition := func() {
		trace.Lock()
		trace.active = false
		if !slices.Equal(trace.mutations, []string{"POST " + fabricPath + "/networkAttachments"}) || len(trace.deployments) != 0 || len(trace.previews) != 0 {
			trace.Unlock()
			t.Fatalf("scope-switch attachment rejection was not isolated after retry pruning: writes=%v deploys=%v", trace.mutations, trace.deployments)
		}
		trace.Unlock()
		if err := checkRows("pending", "deployed")(nil); err != nil {
			t.Fatalf("failed scope switch did not preserve pending and healthy attachment states: %v", err)
		}
		if err := checkNetworkAttachmentAbsentOrTerminal(client, fabric, noTargets, leafA)(nil); err != nil {
			t.Fatalf("rejected scope-switch pair was incorrectly retained in live attachments: %v", err)
		}
	}
	startRejectedADeploy := func() {
		startTrace()
		trace.Lock()
		trace.rejectDeployFor = a
		trace.Unlock()
	}
	startRejectedScopeSwitch := func() {
		startTrace()
		trace.Lock()
		trace.failAttachmentWrite = true
		trace.Unlock()
	}
	armRejectedScopeSwitch := func() {
		trace.Lock()
		failedDeploys := slices.Clone(trace.deployments)
		failedWrites := slices.Clone(trace.mutations)
		failedPreviews := slices.Clone(trace.previews)
		trace.Unlock()
		if len(failedPreviews) != 0 || !slices.Equal(failedDeploys, []string{aGroup}) || !slices.Equal(failedWrites, []string{"POST " + fabricPath + "/networkAttachments"}) {
			t.Fatalf("retry seed did not reject only the pending Network before scope switch: writes=%v deploys=%v previews=%v", failedWrites, failedDeploys, failedPreviews)
		}
		if err := checkRows("pending", "deployed")(nil); err != nil {
			t.Fatalf("scope-switch retry fixture did not retain one pending Network and its healthy peer: %v", err)
		}
		if err := checkNetworkAttachmentAbsentOrTerminal(client, fabric, noTargets, leafA)(nil); err != nil {
			t.Fatalf("scope-switch staged pair existed before its rejected attachment write: %v", err)
		}
		startRejectedScopeSwitch()
	}
	failureDiagnostic := regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern("Network deployment failed: HTTP 400"))
	preflightDiagnostic := regexp.MustCompile(`(?s)StatusCode 400`)
	steps := []resource.TestStep{
		{Config: vrfConfig},
		{Config: initialConfig, Check: checkRows("pending", "pending")},
		{Config: initialConfig, PlanOnly: true},
		{Config: firstDeploy, PreConfig: startTrace, Check: resource.ComposeTestCheckFunc(checkRows("deployed", firstBStatus), checkTrace(nil, firstGroups))},
		{Config: firstDeploy, PlanOnly: true},
		{Config: nextDeploy, PreConfig: startTrace, Check: resource.ComposeTestCheckFunc(
			checkRows("deployed", "deployed"), checkNetworkDefinition(client, fabric, b, vrfName, "PolicyBUpdated", address, false),
			checkTrace([]string{"PUT " + fabricPath + "/networks/" + url.PathEscape(b)}, []string{bGroup}),
		)},
		{Config: nextDeploy, PlanOnly: true},
	}
	if rootPolicy {
		steps = append(steps,
			resource.TestStep{Config: allDeployOff, PlanOnly: true, ExpectError: regexp.MustCompile(`(?s)Network Deployment Policy Cannot Be Disabled.*` + disabledDiagnostic)},
			resource.TestStep{Config: retrySeed, PreConfig: startRejectedADeploy, ExpectError: failureDiagnostic},
			resource.TestStep{Config: failedScopeSwitch, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(armRejectedScopeSwitch)}}, ExpectError: preflightDiagnostic},
			resource.TestStep{Config: retrySeed, PlanOnly: true, ExpectNonEmptyPlan: true, PreConfig: checkRejectedTransition, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "deploy", "true"),
				resource.TestCheckResourceAttr(address, "networks."+b+".deploy", "false"),
				resource.TestCheckResourceAttr(address, "networks."+noTargets+".deploy", "false"),
			)},
			resource.TestStep{Config: retrySeed, PreConfig: func() {
				startTrace()
			}, Check: resource.ComposeTestCheckFunc(checkRows("deployed", "deployed"), checkTrace(nil, []string{aGroup}))},
			resource.TestStep{Config: failedScopeSwitch, PreConfig: startTrace, Check: resource.ComposeTestCheckFunc(
				checkRows("deployed", "deployed", "pending"),
				resource.TestCheckResourceAttr(address, "deploy", "false"),
				resource.TestCheckResourceAttr(address, "networks."+b+".deploy", "true"),
				resource.TestCheckResourceAttr(address, "networks."+noTargets+".attachments."+leafA+".attached", "true"),
				checkTrace([]string{"POST " + fabricPath + "/networkAttachments"}, nil),
			)},
			resource.TestStep{Config: failedScopeSwitch, PlanOnly: true},
		)
	} else {
		steps = append(steps, resource.TestStep{Config: disabled, PlanOnly: true, ExpectError: regexp.MustCompile(`(?s)Network Deployment Policy Cannot Be Disabled.*` + disabledDiagnostic)})
	}
	steps = append(steps,
		resource.TestStep{Config: conflicting, PlanOnly: true, ExpectError: regexp.MustCompile("Conflicting Network Deploy Scopes")},
		resource.TestStep{Config: selectiveToRoot, PreConfig: startTrace, Check: resource.ComposeTestCheckFunc(
			checkRows("deployed", "deployed", func() string {
				if rootPolicy {
					return "deployed"
				}
				return ""
			}()),
			resource.TestCheckResourceAttr(address, "deploy", "true"),
			checkTrace(nil, func() []string {
				if rootPolicy {
					return []string{a + "," + b + "," + noTargets + "/" + leafA, b + "/" + leafB}
				}
				return []string{a + "," + b + "/" + leafA, b + "/" + leafB}
			}()),
		)},
		resource.TestStep{Config: selectiveToRoot, PlanOnly: true},
	)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leafA, leafB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, a, b, noTargets), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: steps,
	})
}

func TestAccNetworksResourceDeployFailureNoRollbackFirstCreate(t *testing.T) {
	testAccNetworksResourceDeployFailureNoRollback(t, true, false)
}

func TestAccNetworksResourceDeployFailureNoRollbackUpdateAdd(t *testing.T) {
	testAccNetworksResourceDeployFailureNoRollback(t, false, false)
}

func TestAccNetworksResourceDeployFailureNoRollbackRoot(t *testing.T) {
	testAccNetworksResourceDeployFailureNoRollback(t, false, true)
}

func testAccNetworksResourceDeployFailureNoRollback(t *testing.T, firstCreate, rootDeploy bool) {
	t.Helper()
	cfg := helper.GetConfig("global")
	leafA, _, leafB, _ := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	leaves := []string{leafA, leafB}
	slices.Sort(leaves)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_NR_VRF_" + suffix
	failed, sibling := "TF_ACC_NET_NO_ROLLBACK_A_"+suffix, "TF_ACC_NET_NO_ROLLBACK_B_"+suffix
	attachmentSwitch := map[string]string{failed: leafA, sibling: leafB}
	vrf := vrfsLifecycleValue("Network deploy failure prerequisite", leafA, "", true)
	vrf.AttachList[leafB] = resource_vrfs.NDFCAttachListValue{}
	var prerequisite *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&prerequisite, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{vrfName: vrf})
	const label = "deploy_failure_no_rollback"
	const address = "nd_networks." + label
	const injected = "fixture Network deployment permanently rejected"
	var stepCount int
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	render := func(populate bool) string {
		values := make(map[string]resource_networks.NDFCNetworksValue)
		if populate {
			for _, name := range []string{failed, sibling} {
				values[name] = resource_networks.NDFCNetworksValue{
					VrfName: vrfName, NetworkMode: "layer3", DisplayName: name, Deploy: !rootDeploy,
					Attachments: map[string]resource_networks.NDFCAttachmentsValue{attachmentSwitch[name]: {}},
				}
			}
		}
		var model *resource_networks.NDFCNetworksModel
		helper.GenerateNetworksObject(&model, fabric, rootDeploy, values)
		return networksConfigForStep(t, &stepCount, label, prerequisite, model)
	}
	empty, config := render(false), render(true)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	var trace struct {
		sync.Mutex
		active   bool
		reject   bool
		deploys  []string
		writes   []string
		postFail []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint, inFabric := strings.CutPrefix(req.URL.EscapedPath(), fabricPath)
		if !trace.active || !inFabric || req.Method == http.MethodGet || strings.HasSuffix(endpoint, "/query") {
			return false
		}
		if req.Method == http.MethodPost && endpoint == "/networkActions/preview" {
			return false
		}
		if req.Method != http.MethodPost || endpoint != "/networkActions/deploy" {
			trace.writes = append(trace.writes, req.Method+" "+endpoint)
			if !trace.reject {
				trace.postFail = append(trace.postFail, req.Method+" "+endpoint)
			}
			return false
		}
		body, err := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(body))
		var scope struct {
			Names    []string `json:"networkNames"`
			Switches []string `json:"switchIds"`
		}
		if err != nil || json.Unmarshal(body, &scope) != nil || len(scope.Names) != 1 {
			trace.deploys = append(trace.deploys, "invalid scope")
			return false
		}
		name := scope.Names[0]
		if !slices.Equal(scope.Switches, []string{attachmentSwitch[name]}) || attachmentSwitch[name] == "" {
			trace.deploys = append(trace.deploys, "unexpected leaves")
			return false
		}
		trace.deploys = append(trace.deploys, name)
		if name == failed && trace.reject {
			trace.reject = false
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"errorMessage": injected})
			return true
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The loopback proxy uses an ephemeral certificate.
	logMask := filepath.Join(t.TempDir(), "%s.log")
	t.Setenv("TF_ACC_LOG", "DEBUG")
	t.Setenv("TF_LOG", "DEBUG")
	t.Setenv("TF_LOG_PATH_MASK", logMask)

	checkRemote := func(failedState string) resource.TestCheckFunc {
		var checks []resource.TestCheckFunc
		for _, name := range []string{failed, sibling} {
			status := "deployed"
			if name == failed {
				status = failedState
			}
			checks = append(checks, checkNetworkAttachment(client, fabric, name, attachmentSwitch[name], true, status))
		}
		return resource.ComposeTestCheckFunc(checks...)
	}
	checkFlags := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(address, "deploy", strconv.FormatBool(rootDeploy)),
		resource.TestCheckResourceAttr(address, "networks."+failed+".deploy", strconv.FormatBool(!rootDeploy)),
		resource.TestCheckResourceAttr(address, "networks."+sibling+".deploy", strconv.FormatBool(!rootDeploy)),
	)
	start := func() {
		trace.Lock()
		defer trace.Unlock()
		trace.active, trace.reject = true, true
	}
	preVerify := func() {
		if err := checkRemote("pending")(nil); err != nil {
			t.Fatal(err)
		}
		trace.Lock()
		defer trace.Unlock()
		slices.Sort(trace.deploys)
		if !slices.Equal(trace.deploys, []string{failed, sibling}) || len(trace.postFail) != 0 {
			t.Fatalf("failure must attempt both groups, retain accepted attachments and avoid rollback: deploys=%v post-rejection writes=%v", trace.deploys, trace.postFail)
		}
		for _, request := range trace.writes {
			if strings.Contains(request, "/remove") {
				t.Fatalf("deploy failure removed Network definitions: %v", trace.writes)
			}
		}
		trace.deploys, trace.writes, trace.postFail = nil, nil, nil
	}
	failureStep := resource.TestStep{Config: config, PreConfig: start}
	var steps []resource.TestStep
	steps = append(steps, resource.TestStep{Config: vrfConfig})
	if firstCreate {
		failureStep.ExpectNonEmptyPlan = true
		failureStep.Check = resource.ComposeTestCheckFunc(checkRemote("pending"), checkFlags)
	} else {
		steps = append(steps, resource.TestStep{Config: empty})
		failureStep.ExpectError = regexp.MustCompile(`(?s)` + regexp.QuoteMeta(failed) + `.*` + vrfsWrappedDiagnosticPattern("Network deployment failed: HTTP 400"))
	}
	steps = append(steps, failureStep, resource.TestStep{
		Config: config, PreConfig: func() {
			preVerify()
			if firstCreate {
				logData, err := os.ReadFile(fmt.Sprintf(logMask, strings.ReplaceAll(t.Name(), "/", "__")))
				if err != nil {
					t.Fatalf("read Terraform warning log: %v", err)
				}
				if !bytes.Contains(logData, []byte("Network Deployment Did Not Converge")) ||
					!bytes.Contains(logData, []byte(failed)) {
					t.Fatal("first Create did not log the exact Network deployment warning")
				}
			}
		},
		ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
			plancheck.ExpectUnknownValue(address, tfjsonpath.New("networks").AtMapKey(failed).AtMapKey("attachments").AtMapKey(leafA).AtMapKey("attach_state")),
		}},
		Check: resource.ComposeTestCheckFunc(checkRemote("deployed"), checkFlags, func(_ *terraform.State) error {
			trace.Lock()
			defer trace.Unlock()
			trace.active = false
			if !slices.Equal(trace.deploys, []string{failed}) || len(trace.writes) != 0 {
				return fmt.Errorf("retry must deploy only failed scope without rewriting definitions or attachments: deploys=%v writes=%v", trace.deploys, trace.writes)
			}
			return nil
		}),
	}, resource.TestStep{Config: config, PlanOnly: true})
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, leaves)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, failed, sibling), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: steps,
	})
}

func TestAccNetworksResourceDeployConvergenceRecoveryCadence(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "cadence")
}

func TestAccNetworksResourceDeployConvergenceRecoveryCadenceProgressReset(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "progress")
}

func TestAccNetworksResourceDeployConvergenceRecoveryTransientDeploy(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "transient")
}

func TestAccNetworksResourceDeployConvergenceRecoveryPreviewFailure(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "preview-failure")
}

func TestAccNetworksResourceDeployConvergenceRecoveryRejected(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "rejected")
}

func TestAccNetworksResourceDeployConvergenceRecoveryAmbiguous(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "ambiguous")
}

func TestAccNetworksResourceDeployConvergenceRecoveryActiveRetry(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "active-retry")
}

func TestAccNetworksResourceDeployConvergenceRecoveryDeadline(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "deadline")
}

func TestAccNetworksResourceDeployConvergenceRecoveryFailedStatus(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "failed")
}

func TestAccNetworksResourceDeployConvergenceRecoveryFailedStatusErrorMessage(t *testing.T) {
	testAccNetworksResourceDeployConvergenceRecovery(t, "failed-message")
}

func testAccNetworksResourceDeployConvergenceRecovery(t *testing.T, scenario string) {
	t.Helper()
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, leaf := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	name, vrfName := "TF_ACC_NET_CADENCE_"+suffix, "TF_ACC_NET_CADENCE_VRF_"+suffix
	const label = "deploy_convergence"
	const address = "nd_networks." + label
	const rawFailureSentinel = "ND_RAW_CONTROLLER_ERROR_MUST_NOT_BE_LOGGED"
	const failureDetail = "controller error present"
	prerequisite := vrfsAttachmentModel(fabric, vrfName, leaf, true, "", false, true)
	attachments := map[string]resource_networks.NDFCAttachmentsValue{leaf: {}}
	var stepCount int
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	staged := networksDefinitionModel(fabric, name, vrfName, "NetworkConvergence", false, attachments)
	enabled := networksDefinitionModel(fabric, name, vrfName, "NetworkConvergence", true, attachments)
	stagedConfig := networksConfigForStep(t, &stepCount, label, prerequisite, staged)
	enabledConfig := networksConfigForStep(t, &stepCount, label, prerequisite, enabled)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	type resumeObservationKey struct{}
	var trace struct {
		sync.Mutex
		armed, fault bool
		wrongScope   bool
		writes       []string
		deploys      []time.Time
		previews     []time.Time
		observations []time.Time
		checks       int
		resume       bool
		resumePolls  int
		progressAt   time.Time
	}
	resumeActive := scenario == "active-retry"
	shouldTimeout := scenario == "deadline" || scenario == "failed" || scenario == "failed-message"
	shouldFail := shouldTimeout || resumeActive || scenario == "rejected"
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		path, found := strings.CutPrefix(req.URL.EscapedPath(), fabricPath)
		if !trace.armed || !found || req.Method == http.MethodGet {
			return false
		}
		if path != "/networkAttachments/query" && path != "/networkActions/deploy" && path != "/networkActions/preview" {
			if !strings.HasSuffix(path, "/query") {
				trace.writes = append(trace.writes, req.Method+" "+path)
			}
			return false
		}
		body, err := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(body))
		var scope struct {
			Networks []string `json:"networkNames"`
			Switches []string `json:"switchIds"`
		}
		if err != nil || json.Unmarshal(body, &scope) != nil {
			trace.wrongScope = true
			return false
		}
		if path == "/networkAttachments/query" && trace.resume && slices.Equal(scope.Networks, []string{name}) {
			if len(scope.Switches) != 0 {
				if !slices.Equal(scope.Switches, []string{leaf}) {
					trace.wrongScope = true
				}
				trace.resumePolls++
			}
			if trace.resumePolls <= 1 {
				// Return native row identity and allocation, with its status
				// still in progress through the first guarded retry query.
				*req = *req.WithContext(context.WithValue(req.Context(), resumeObservationKey{}, true))
			}
			return false
		}
		if path == "/networkAttachments/query" && len(scope.Switches) == 0 {
			return false // Normal discovery and final state reads remain native.
		}
		if !slices.Equal(scope.Networks, []string{name}) || !slices.Equal(scope.Switches, []string{leaf}) {
			trace.wrongScope = true
			return false
		}
		if path == "/networkActions/preview" {
			trace.previews = append(trace.previews, time.Now())
			if trace.fault && scenario == "preview-failure" {
				writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture synthetic preview failure after accepted deploy"})
				return true
			}
			// The simulated accepted deploys omit the real ND deploy. Keep
			// their previews synthetic too, preserving the staged live row.
			if trace.fault && (shouldTimeout || len(trace.deploys) == 1 && (scenario == "cadence" || scenario == "progress")) {
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{})
				return true
			}
			return false
		}
		if path == "/networkActions/deploy" {
			trace.deploys = append(trace.deploys, time.Now())
			if !trace.fault {
				return false
			}
			switch {
			case shouldTimeout || len(trace.deploys) == 1 && (scenario == "cadence" || scenario == "progress"):
				writeVRFsProxyJSON(w, http.StatusAccepted, map[string]any{})
				return true
			case len(trace.deploys) == 1 && scenario == "transient":
				writeVRFsProxyJSON(w, http.StatusServiceUnavailable, map[string]string{"message": "fixture synthetic transient deployment response"})
				return true
			case scenario == "rejected":
				writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture synthetic permanent deployment rejection"})
				return true
			}
			return false
		}
		if !trace.fault {
			return false
		}
		trace.checks++
		if len(trace.deploys) == 0 {
			return false
		}
		trace.observations = append(trace.observations, time.Now())
		if resumeActive {
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture interrupted accepted deployment observation"})
			return true
		}
		if scenario == "cadence" || scenario == "progress" || scenario == "transient" || scenario == "ambiguous" || scenario == "preview-failure" {
			return false
		}
		status, message := "pending", ""
		if scenario == "failed" || scenario == "failed-message" {
			switch len(trace.observations) {
			case 1:
				status = "inProgress"
			case 2:
				status = "failed"
			default:
				status = "outOfSync"
			}
			if scenario == "failed-message" {
				message = rawFailureSentinel
			}
		}
		writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
			"attachments": []map[string]any{{"networkName": name, "switchId": leaf, "attach": true, "status": status, "errorMessage": message}},
			"meta":        map[string]any{"counts": map[string]int{"total": 1, "remaining": 0}},
		})
		return true
	}, func(resp *http.Response) error {
		if resp.Request.Method != http.MethodPost || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil
		}
		endpoint := resp.Request.URL.EscapedPath()
		trace.Lock()
		defer trace.Unlock()
		if resp.Request.Context().Value(resumeObservationKey{}) == true {
			return mutateVRFsProxyJSON(resp, func(data map[string]any) error {
				rows, ok := data["attachments"].([]any)
				if !ok {
					return fmt.Errorf("resume fixture expected attachment rows")
				}
				for _, entry := range rows {
					row, _ := entry.(map[string]any)
					if row["networkName"] == name && row["switchId"] == leaf {
						row["status"] = "inProgress"
						return nil
					}
				}
				return fmt.Errorf("resume fixture lost its exact Network and switch identity")
			})
		}
		if !trace.fault || len(trace.deploys) != 1 {
			return nil
		}
		if scenario == "ambiguous" && endpoint == fabricPath+"/networkActions/deploy" {
			if err := resp.Body.Close(); err != nil {
				return err
			}
			body := []byte(`{"message":"fixture dropped deployment response"}`)
			resp.Body = io.NopCloser(bytes.NewReader(body))
			resp.ContentLength = int64(len(body))
			resp.StatusCode = http.StatusServiceUnavailable
			resp.Status = "503 Service Unavailable"
			resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
			return nil
		}
		if scenario != "progress" || len(trace.observations) != 3 || !trace.progressAt.IsZero() ||
			endpoint != fabricPath+"/networkAttachments/query" {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(data map[string]any) error {
			rows, ok := data["attachments"].([]any)
			if !ok || len(rows) != 1 {
				return fmt.Errorf("expected one exact attachment observation for progress reset")
			}
			row, ok := rows[0].(map[string]any)
			if !ok || row["networkName"] != name || row["switchId"] != leaf {
				return fmt.Errorf("progress reset observation was for a different attachment")
			}
			row["status"] = "inProgress"
			trace.progressAt = time.Now()
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The loopback proxy uses an ephemeral certificate.
	var diagnosticLogPath string
	if scenario == "failed-message" {
		mask := filepath.Join(t.TempDir(), "%s.log")
		diagnosticLogPath = fmt.Sprintf(mask, strings.ReplaceAll(t.Name(), "/", "__"))
		t.Setenv("TF_ACC_LOG", "TRACE")
		t.Setenv("TF_LOG", "TRACE")
		t.Setenv("TF_LOG_PATH_MASK", mask)
		t.Cleanup(func() {
			logData, err := os.ReadFile(diagnosticLogPath)
			if err != nil {
				t.Errorf("read Network diagnostic log: %v", err)
				return
			}
			if !bytes.Contains(logData, []byte("Network convergence group did not complete")) || !bytes.Contains(logData, []byte(failureDetail)) {
				t.Error("Network diagnostic log did not contain the expected sanitized convergence details")
			}
			if bytes.Contains(logData, []byte(rawFailureSentinel)) {
				t.Error("Network diagnostic log contained raw controller error text")
			}
		})
	}
	start := func() {
		trace.Lock()
		defer trace.Unlock()
		trace.armed, trace.fault = true, true
	}
	verify := func() error {
		if trace.wrongScope || len(trace.writes) != 0 {
			return fmt.Errorf("convergence escaped exact scope or rewrote data: bad scope=%t writes=%v observations=%d", trace.wrongScope, trace.writes, len(trace.observations))
		}
		wantPreviews := len(trace.deploys)
		if scenario == "rejected" || scenario == "transient" || scenario == "ambiguous" {
			wantPreviews--
		}
		if len(trace.previews) != wantPreviews {
			return fmt.Errorf("convergence made %d previews for %d submissions, want %d", len(trace.previews), len(trace.deploys), wantPreviews)
		}
		if scenario == "rejected" {
			if len(trace.deploys) != 1 || len(trace.observations) != 0 {
				return fmt.Errorf("permanent rejection must stop without post-submit polling: submissions=%d observations=%d", len(trace.deploys), len(trace.observations))
			}
			return nil
		}
		if len(trace.observations) == 0 {
			return fmt.Errorf("convergence did not observe the requested group after submission")
		}
		if scenario == "ambiguous" || scenario == "preview-failure" || resumeActive {
			if len(trace.deploys) != 1 {
				return fmt.Errorf("deployment was resubmitted during %s recovery: %d submissions", scenario, len(trace.deploys))
			}
			return nil
		}
		if shouldTimeout {
			if trace.checks != 60 || len(trace.deploys) != 3 {
				return fmt.Errorf("deployment must consume the shared poll budget and stop at three submissions: checks=%d submissions=%d", trace.checks, len(trace.deploys))
			}
		} else if len(trace.deploys) != 2 {
			return fmt.Errorf("convergence made %d submissions, want two", len(trace.deploys))
		}
		for i := 1; i < len(trace.deploys); i++ {
			if wait := trace.deploys[i].Sub(trace.deploys[i-1]); wait < 49*time.Second {
				return fmt.Errorf("deployment attempt %d bypassed the no-progress gate: %s", i+1, wait)
			}
		}
		for i := 1; i < len(trace.observations); i++ {
			immediateAfterPreview := slices.ContainsFunc(trace.previews, func(preview time.Time) bool {
				return preview.After(trace.observations[i-1]) && preview.Before(trace.observations[i])
			})
			if gap := trace.observations[i].Sub(trace.observations[i-1]); gap < 4900*time.Millisecond && !immediateAfterPreview {
				return fmt.Errorf("convergence polled before the five-second interval: %s", gap)
			}
		}
		if scenario == "progress" && (trace.progressAt.IsZero() || trace.deploys[1].Sub(trace.progressAt) < 49*time.Second) {
			return fmt.Errorf("progress did not reset the no-progress gate")
		}
		return nil
	}
	steps := []resource.TestStep{
		{Config: vrfConfig},
		{Config: stagedConfig, Check: checkNetworkAttachment(client, fabric, name, leaf, true, "pending")},
	}
	step := resource.TestStep{Config: enabledConfig, PreConfig: start}
	if scenario == "rejected" {
		step.ExpectError = regexp.MustCompile(`(?s)` + regexp.QuoteMeta(name) + `.*` + vrfsWrappedDiagnosticPattern("Network deployment failed: HTTP 400"))
	} else if resumeActive {
		step.ExpectError = regexp.MustCompile(`(?s)` + regexp.QuoteMeta(name) + `.*` +
			vrfsWrappedDiagnosticPattern("attachment deployment polling failed:") + `.*` + vrfsWrappedDiagnosticPattern("HTTP 400"))
	} else if shouldTimeout {
		pattern := `(?s)` + regexp.QuoteMeta(name) + `.*`
		if scenario == "failed-message" {
			pattern += `.*` + vrfsWrappedDiagnosticPattern(failureDetail)
		}
		pattern += `.*` + vrfsWrappedDiagnosticPattern("did not converge within 60 status checks")
		step.ExpectError = regexp.MustCompile(pattern)
	} else {
		step.Check = resource.ComposeTestCheckFunc(checkNetworkAttachment(client, fabric, name, leaf, true, "deployed"), func(_ *terraform.State) error {
			trace.Lock()
			defer trace.Unlock()
			trace.armed, trace.fault = false, false
			return verify()
		})
	}
	steps = append(steps, step)
	if shouldFail {
		steps = append(steps, resource.TestStep{
			Config: enabledConfig, PreConfig: func() {
				trace.Lock()
				defer trace.Unlock()
				if err := verify(); err != nil {
					t.Fatal(err)
				}
				if !resumeActive {
					if err := checkNetworkAttachment(client, fabric, name, leaf, true, "pending")(nil); err != nil {
						t.Fatal(err)
					}
				}
				trace.fault, trace.deploys, trace.previews, trace.writes = false, nil, nil, nil
				trace.resume = resumeActive
			},
			Check: resource.ComposeTestCheckFunc(checkNetworkAttachment(client, fabric, name, leaf, true, "deployed"), func(_ *terraform.State) error {
				trace.Lock()
				defer trace.Unlock()
				trace.armed, trace.resume = false, false
				wantPosts := 1
				if resumeActive {
					wantPosts = 0
					if trace.resumePolls < 2 {
						return fmt.Errorf("active retry never confirmed the exact attachment settled")
					}
				}
				if len(trace.deploys) != wantPosts || len(trace.previews) != wantPosts || len(trace.writes) != 0 || trace.wrongScope {
					return fmt.Errorf("deployment recovery must retry exact deploy without other writes")
				}
				return nil
			}),
		})
	}
	steps = append(steps, resource.TestStep{Config: enabledConfig, PlanOnly: true})
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks"); requireVRFsSwitchReady(t, client, fabric, leaf) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, name), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: steps,
	})
}

func TestAccNetworksResourceExternalDrift(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, leafA := vrfsLifecycleSetup(t)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || cfg.ND.Switches[1] == leafA {
		t.Skip("nd.switches must provide two distinct independent leaf serials")
	}
	leafB := cfg.ND.Switches[1]
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	retained, missing, sibling := "TF_ACC_NET_DRIFT_A_"+suffix, "TF_ACC_NET_DRIFT_B_"+suffix, "TF_ACC_NET_DRIFT_C_"+suffix
	vrfName := "TF_ACC_NET_DRIFT_VRF_" + suffix
	const label = "network_external_drift"
	const address = "nd_networks." + label
	const vrfAddress = "nd_vrfs.network_prerequisite"
	const driftDescription = "NetworkChangedOutOfBand"
	const freeform = "! managed Network attachment"
	vrfValue := vrfsLifecycleValue("Network drift prerequisite", leafA, "", true)
	vrfValue.AttachList[leafB] = resource_vrfs.NDFCAttachListValue{}
	var vrf *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&vrf, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{vrfName: vrfValue})
	value := func(name string) resource_networks.NDFCNetworksValue {
		return resource_networks.NDFCNetworksValue{VrfName: vrfName, DisplayName: name, NetworkMode: "layer3"}
	}
	attached := value(retained)
	attached.Attachments = map[string]resource_networks.NDFCAttachmentsValue{leafA: {FreeformConfig: freeform}}
	var networks *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&networks, fabric, false, map[string]resource_networks.NDFCNetworksValue{retained: attached, missing: value(missing), sibling: value(sibling)})
	var stepCount int
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	config := networksConfigForStep(t, &stepCount, label, vrf, networks)
	var priorSibling networksDefinitionResponse
	priorVRFRows := make(map[string][]vrfsAttachmentResponseItem)
	mutate := func() {
		ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
		defer cancel()
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		definition := api.NewNetworkAPI(client, fabric).Definition(retained)
		raw, err := definition.Get(opts.Mods(nil)...)
		if err != nil {
			t.Fatal(err)
		}
		var wire map[string]any
		if err := json.Unmarshal(raw, &wire); err != nil {
			t.Fatal(err)
		}
		if wire["networkName"] != retained || wire["vrfName"] != vrfName || wire["fabricName"] != fabric || wire["displayName"] != retained {
			t.Fatal("refusing an out-of-band change outside the exact Network fixture")
		}
		wire["displayName"] = driftDescription
		body, err := json.Marshal(wire)
		if err != nil {
			t.Fatal(err)
		}
		result, err := definition.Put(body, &opts)
		if err = ndapi.ClassifyRequestError(http.MethodPut, definition.PutUrl(), []byte(result.Raw), err); err != nil {
			t.Fatal(err)
		}
		if err := removeUnownedNetworkFixture(client, fabric, missing, vrfName, missing); err != nil {
			t.Fatal(err)
		}
		rows, err := readNetworkAttachmentsForTest(client, fabric, retained, leafA)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].NetworkName != retained || rows[0].SwitchID != leafA || rows[0].Attached == nil || !*rows[0].Attached || rows[0].Freeform != freeform {
			t.Fatal("refusing drift mutation without the exact managed attachment")
		}
		if err := checkNetworkAttachmentAbsentOrTerminal(client, fabric, retained, leafB)(nil); err != nil {
			t.Fatal(err)
		}
		mutations := []map[string]any{{"networkName": retained, "switchId": leafA, "attach": false},
			{"networkName": retained, "switchId": leafB, "attach": true, "extraConfig": "! external Network attachment", "interfaces": []any{}}}
		if rows[0].VlanID != nil {
			mutations[0]["vlanId"] = *rows[0].VlanID
		}
		body, err = json.Marshal(map[string]any{"attachments": mutations})
		if err != nil {
			t.Fatal(err)
		}
		request := api.NewNetworkAPI(client, fabric).Attachments()
		result, err = request.Post(body, &opts)
		if err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err); err != nil {
			t.Fatal(err)
		}
		for _, check := range []resource.TestCheckFunc{
			checkNetworkAttachment(client, fabric, retained, leafA, false, "pending"),
			checkNetworkAttachment(client, fabric, retained, leafB, true, "pending"),
		} {
			if err := check(nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	checkDrift := networkRemovalPlanCheck(func(req plancheck.CheckPlanRequest) error {
		for _, drift := range req.Plan.ResourceDrift {
			if drift.Address != address || drift.Change == nil {
				continue
			}
			after, _ := drift.Change.After.(map[string]any)
			definitions, _ := after["networks"].(map[string]any)
			managed, _ := definitions[retained].(map[string]any)
			rows, _ := managed["attachments"].(map[string]any)
			detached, _ := rows[leafA].(map[string]any)
			added, _ := rows[leafB].(map[string]any)
			if _, found := definitions[missing]; !found && managed["display_name"] == driftDescription &&
				detached["attached"] == false && added["attached"] == true {
				return nil
			}
		}
		return fmt.Errorf("refresh plan did not account for the exact externally changed Network definition and pairs")
	})
	var attachmentVLAN int64
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leafA, leafB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, retained, missing, sibling), checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{Config: vrfConfig},
			{Config: config, Check: resource.ComposeTestCheckFunc(checkNetworkDefinitionMembership(client, address, networks),
				checkNetworkAttachmentFields(client, address, fabric, retained, leafA, leafA, freeform, "pending", &attachmentVLAN, false),
				func(_ *terraform.State) error {
					var err error
					priorSibling, err = readNetworkDefinitionForTest(client, fabric, sibling)
					if err != nil {
						return err
					}
					for _, leaf := range []string{leafA, leafB} {
						priorVRFRows[leaf], err = readVRFAttachmentsForTest(client, fabric, vrfName, leaf)
						if err != nil || len(priorVRFRows[leaf]) != 1 {
							return fmt.Errorf("expected one exact VRF fixture row on %q: %v", leaf, err)
						}
					}
					return nil
				})},
			{Config: config, PlanOnly: true},
			{Config: config, PreConfig: mutate, PlanOnly: true, ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate), plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionNoop), checkDrift,
				}}},
			{Config: config, Check: resource.ComposeTestCheckFunc(checkNetworkDefinitionMembership(client, address, networks),
				checkNetworkAttachmentFields(client, address, fabric, retained, leafA, leafA, freeform, "pending", &attachmentVLAN, true),
				checkNetworkAttachmentAbsentOrTerminal(client, fabric, retained, leafB),
				func(_ *terraform.State) error {
					after, err := readNetworkDefinitionForTest(client, fabric, sibling)
					if err != nil || !reflect.DeepEqual(priorSibling, after) {
						return fmt.Errorf("unrelated Network %q changed during drift repair: %v", sibling, err)
					}
					for _, leaf := range []string{leafA, leafB} {
						rows, err := readVRFAttachmentsForTest(client, fabric, vrfName, leaf)
						if err != nil || !reflect.DeepEqual(rows, priorVRFRows[leaf]) {
							return fmt.Errorf("VRF attachment on %q changed during Network drift repair: %v", leaf, err)
						}
					}
					return nil
				})},
			{Config: config, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceIdentityConflictPreflightVLANQueryReuse(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks identity conflict acceptance test")
	}
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[0] == "" || cfg.ND.Switches[1] == "" || cfg.ND.Switches[0] == cfg.ND.Switches[1] {
		t.Skip("nd.switches must contain two independent switch serials for the Networks identity conflict acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric, switchID := cfg.ND.Fabric, cfg.ND.Switches[0]
	requireVRFsSwitchReady(t, client, fabric, switchID)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_VRF_" + suffix
	existing, first, second := "TF_ACC_NET_S_"+suffix, "TF_ACC_NET_A_"+suffix, "TF_ACC_NET_B_"+suffix
	const (
		label = "identity_conflict"
		addr  = "nd_networks." + label
		vlan  = 2000
	)

	// Only substitute the conflict preflight after Terraform's refresh plan.
	// This isolates the query-count assertion from prerequisite and readback calls.
	var armed, inPreflight atomic.Bool
	var listReads atomic.Int64
	var networkQueries, vrfQueries, otherQueries, networkWrites atomic.Int64
	basePath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	counts := func(total int) map[string]any {
		return map[string]any{"counts": map[string]int{"total": total, "remaining": 0}}
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		endpoint := strings.TrimPrefix(requestPath, basePath)
		if req.Method == http.MethodGet && (endpoint == "/networks" || endpoint == "/vrfs") && req.URL.Query().Has("offset") {
			listReads.Add(1)
		}
		if !armed.Load() {
			return false
		}
		if endpoint == requestPath {
			return false
		}
		if req.Method == http.MethodGet && endpoint == "/networks" && req.URL.Query().Has("offset") {
			inPreflight.Store(true)
			writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
				"networks": []map[string]string{{"fabricName": fabric, "networkName": existing}},
				"meta":     counts(1),
			})
			return true
		}
		if (req.Method == http.MethodPost && (endpoint == "/networks" || endpoint == "/networkAttachments" || strings.HasPrefix(endpoint, "/networkActions/"))) ||
			((req.Method == http.MethodPut || req.Method == http.MethodDelete) && strings.HasPrefix(endpoint, "/networks/")) {
			networkWrites.Add(1)
			armed.Store(false)
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"errorMessage": "unexpected Network write during the conflicting VLAN apply"})
			return true
		}
		if !inPreflight.Load() {
			return false
		}
		switch {
		case req.Method == http.MethodGet && endpoint == "/vrfs" && req.URL.Query().Has("offset"):
			writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
				"vrfs": []map[string]string{{"fabricName": fabric, "vrfName": vrfName}},
				"meta": counts(1),
			})
			return true
		case req.Method == http.MethodPost && (endpoint == "/networkAttachments/query" || endpoint == "/vrfAttachments/query"):
			body, err := io.ReadAll(io.LimitReader(req.Body, 64*1024))
			if err != nil {
				otherQueries.Add(1)
				writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"errorMessage": "could not read VLAN validation query"})
				return true
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			var query struct {
				NetworkNames []string `json:"networkNames"`
				VRFNames     []string `json:"vrfNames"`
				SwitchIDs    []string `json:"switchIds"`
			}
			if json.Unmarshal(body, &query) == nil && len(query.SwitchIDs) == 1 && query.SwitchIDs[0] == switchID && req.URL.Query().Get("offset") == "0" {
				if endpoint == "/networkAttachments/query" && len(query.NetworkNames) == 1 && query.NetworkNames[0] == existing && len(query.VRFNames) == 0 {
					networkQueries.Add(1)
					writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"attachments": []any{}, "meta": counts(0)})
					return true
				}
				if endpoint == "/vrfAttachments/query" && len(query.VRFNames) == 1 && query.VRFNames[0] == vrfName && len(query.NetworkNames) == 0 {
					vrfQueries.Add(1)
					writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
						"attachments": []map[string]any{{"vrfName": vrfName, "switchId": switchID, "attach": true, "status": "deployed", "vlanId": vlan + 1}},
						"meta":        counts(1),
					})
					return true
				}
			}
			otherQueries.Add(1)
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"errorMessage": "unexpected VLAN validation query scope"})
			return true
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The acceptance proxy uses a loopback test certificate.

	vrf := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, true)
	const displayName = "VLAN-validation-fixture"
	baseline := networksDefinitionModel(fabric, existing, vrfName, displayName, false, nil)
	desired := networksDefinitionModel(fabric, existing, vrfName, displayName, false, nil)
	for _, name := range []string{first, second} {
		desired.Networks[name] = resource_networks.NDFCNetworksValue{
			VrfName: vrfName, NetworkMode: "layer3", VlanId: int64Ptr(vlan),
			Attachments: map[string]resource_networks.NDFCAttachmentsValue{switchID: {}},
		}
	}
	var stepCount int
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, existing, first, second),
			checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{
				Config: networksConfigForStep(t, &stepCount, label, vrf, baseline),
				Check: resource.ComposeTestCheckFunc(
					resource.ComposeTestCheckFunc(NetworksModelHelperStateCheck(addr, *baseline, path.Empty())...),
					checkNetworkDefinition(client, fabric, existing, vrfName, displayName, addr, true),
					checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "deployed"),
				),
			},
			{
				PreConfig: func() {
					if count := listReads.Load(); count != 0 {
						t.Fatalf("initial apply with controller-assigned IDs sent %d identity-list reads, want zero", count)
					}
				},
				Config: networksConfigForStep(t, &stepCount, label, vrf, desired),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(func() { armed.Store(true) })},
				},
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf("Networks %q and %q configure vlan_id %d on switch %q", first, second, vlan, switchID))),
			},
			{
				PreConfig: func() {
					armed.Store(false)
					if count := listReads.Load(); count != 2 {
						t.Fatalf("explicit VLAN preflight sent %d identity-list reads, want one Network list and one VRF list", count)
					}
					if n, v, other, writes := networkQueries.Load(), vrfQueries.Load(), otherQueries.Load(), networkWrites.Load(); n != 1 || v != 1 || other != 0 || writes != 0 {
						t.Fatalf("VLAN preflight observed Network=%d VRF=%d unexpected=%d writes=%d, want 1, 1, 0, 0", n, v, other, writes)
					}
					if err := checkNetworksAbsent(client, fabric, first, second)(nil); err != nil {
						t.Fatal(err)
					}
					if err := checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "deployed")(nil); err != nil {
						t.Fatal(err)
					}
				},
				Config:   networksConfigForStep(t, &stepCount, label, vrf, baseline),
				PlanOnly: true,
			},
		},
	})
}

type networkOpaqueL2Fields struct {
	rtAutoPresent   bool
	rtAuto          string
	enableIRPresent bool
	enableIR        string
}

func networkOpaqueL2FieldsFromJSON(raw []byte) (networkOpaqueL2Fields, error) {
	var wire struct {
		L2Data struct {
			RtAuto     json.RawMessage `json:"rtAuto"`
			FabricData struct {
				EnableIR json.RawMessage `json:"enableIr"`
			} `json:"fabricData"`
		} `json:"l2Data"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return networkOpaqueL2Fields{}, err
	}
	return networkOpaqueL2Fields{
		rtAutoPresent:   len(wire.L2Data.RtAuto) != 0,
		rtAuto:          string(wire.L2Data.RtAuto),
		enableIRPresent: len(wire.L2Data.FabricData.EnableIR) != 0,
		enableIR:        string(wire.L2Data.FabricData.EnableIR),
	}, nil
}

func networkDefinitionRowsFromCreateJSON(raw []byte) ([]json.RawMessage, error) {
	var envelope struct {
		Networks []json.RawMessage `json:"networks"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("Network create envelope was malformed")
	}
	if len(envelope.Networks) == 0 {
		return nil, fmt.Errorf("Network create request has no networks")
	}
	return envelope.Networks, nil
}

// Compare JSON keys, including nested objects, so a state-only or controller
// field cannot slip into a definition write unnoticed.
func checkNetworkDefinitionWireKeys(body gjson.Result, fields ...string) error {
	var actual []string
	var extract func(gjson.Result, string)
	extract = func(value gjson.Result, prefix string) {
		members := value.Map()
		if len(members) == 0 {
			actual = append(actual, prefix)
			return
		}
		for key, member := range members {
			field := key
			if prefix != "" {
				field = prefix + "." + key
			}
			extract(member, field)
		}
	}
	extract(body, "")
	slices.Sort(actual)
	slices.Sort(fields)
	if !slices.Equal(actual, fields) {
		return fmt.Errorf("definition wire keys = %v, want %v", actual, fields)
	}
	return nil
}

func setNetworkOpaqueFields(definition map[string]any, values networkOpaqueL2Fields) {
	l2, _ := definition["l2Data"].(map[string]any)
	if l2 == nil {
		l2 = make(map[string]any)
	}
	fabric, _ := l2["fabricData"].(map[string]any)
	if fabric == nil {
		fabric = make(map[string]any)
	}
	delete(l2, "rtAuto")
	delete(fabric, "enableIr")
	if values.rtAutoPresent {
		l2["rtAuto"] = json.RawMessage(values.rtAuto)
	}
	if values.enableIRPresent {
		fabric["enableIr"] = json.RawMessage(values.enableIR)
	}
	if len(fabric) == 0 {
		delete(l2, "fabricData")
	} else {
		l2["fabricData"] = fabric
	}
	if len(l2) == 0 {
		delete(definition, "l2Data")
	} else {
		definition["l2Data"] = l2
	}
}

func setNetworkDefinitionProxyRequest(req *http.Request, body []byte) {
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.ContentLength = int64(len(body))
	req.Header.Set("Content-Length", strconv.Itoa(len(body)))
}

const networkDefinitionProbeField = "controllerOnlyProbe"
const networkDefinitionProbeDescription = "ControllerUpdatedDescription"

func TestAccNetworksResourceDefinitionFields(t *testing.T) {
	cfg := helper.GetConfig("global")
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	name, vrfName := "TF_ACC_NET_FIELDS_"+suffix, "TF_ACC_NET_FIELDS_VRF_"+suffix
	siblingName := "TF_ACC_NET_FIELDS_SIB_" + suffix
	const label = "definition_fields"
	const address = "nd_networks." + label
	const prefix4, prefix6 = "192.0.2.1/24", "2001:db8:1::1/64"
	l2Monitor, l3Monitor := "TerraformL2Monitor", "TerraformL3Monitor"
	if monitor := os.Getenv("ND_NETWORKS_NETFLOW_TEST_MONITOR"); monitor != "" {
		l2Monitor, l3Monitor = monitor, monitor
	}
	const routingTag = 23456
	prerequisite := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Network definition fields"})
	dhcp := resource_networks.NDFCDhcpServersValues{
		{ServerAddress: "198.51.100.31", ServerVrf: vrfName},
		{ServerAddress: "198.51.100.30", ServerVrf: vrfName},
	}
	definition := resource_networks.NDFCNetworksValue{
		VrfName: vrfName, NetworkMode: "layer3", DisplayName: "FieldsInitial",
		L2Data: resource_networks.NDFCL2DataValue{VlanName: "FIELDS_" + suffix},
		L3Data: resource_networks.NDFCL3DataValue{
			GatewayIpv4Address: prefix4, GatewayIpv6Address: prefix6,
			SecondaryGatewayIpv4Addresses: []string{"192.0.3.1/24"},
			SecondaryGatewayIpv6Addresses: []string{"2001:db8:2::1/64"},
			InterfaceDescription:          "Network field fixture", Mtu: int64Ptr(9000), RoutingTag: int64Ptr(routingTag),
			FabricData: resource_networks.NDFCL3DataFabricDataValue{
				DhcpRelayLoopbackId: int64Ptr(1), GatewayOnBorder: boolPtr(false), Netflow: boolPtr(true),
				L2NetflowMonitor: l2Monitor, L3NetflowMonitor: l3Monitor,
			},
		},
	}
	managed := definition
	managed.L3Data.FabricData.DhcpServers = dhcp
	initial := definition
	initial.DisplayName = ""
	initial.L3Data.RoutingTag = int64Ptr(0)
	withoutServerVRF := managed
	withoutServerVRF.L3Data.FabricData.DhcpServers = slices.Clone(dhcp)
	withoutServerVRF.L3Data.FabricData.DhcpServers[0].ServerVrf = ""
	cleared := definition
	cleared.L3Data.GatewayIpv4Address = ""
	cleared.L3Data.SecondaryGatewayIpv4Addresses = []string{}
	cleared.L3Data.FabricData.DhcpServers = resource_networks.NDFCDhcpServersValues{}
	omitted := resource_networks.NDFCNetworksValue{
		VrfName: vrfName, NetworkMode: "layer3",
		L3Data: resource_networks.NDFCL3DataValue{
			FabricData: resource_networks.NDFCL3DataFabricDataValue{GatewayOnBorder: boolPtr(false), Netflow: boolPtr(true)},
		},
	}
	sibling := resource_networks.NDFCNetworksValue{
		VrfName: vrfName, NetworkMode: "layer3", DisplayName: "FieldsSibling",
		L2Data: resource_networks.NDFCL2DataValue{VlanName: "FIELDS_SIB_" + suffix},
	}

	var stepCount int
	render := func(value resource_networks.NDFCNetworksValue, clearIPv4 bool) string {
		var model *resource_networks.NDFCNetworksModel
		helper.GenerateNetworksObject(&model, fabric, false, map[string]resource_networks.NDFCNetworksValue{name: value, siblingName: sibling})
		var rendered string
		if !clearIPv4 {
			rendered = networksConfigForStep(t, &stepCount, label, prerequisite, model)
		} else {
			var config *string
			stepCount++
			helper.GetTFConfigWithSingleResource(fmt.Sprintf("%s_%d", t.Name(), stepCount), map[string]string{
				"RscName": "network_prerequisite," + label, "UseProviderVariables": "true",
				"NetworksDependsOn": "nd_vrfs.network_prerequisite", "NetworkExplicitEmptyName": name,
				"NetworkExplicitEmptyField": "gateway_ipv4_address",
			}, []interface{}{prerequisite, model}, &config)
			rendered = *config
		}
		// These fields are absent from the shared typed template. Insert them
		// only in the exact Network entry under test.
		anchor := fmt.Sprintf("    %q = {\n", name)
		if strings.Count(rendered, anchor) != 1 {
			t.Fatal("could not identify the exact Network in the typed fixture")
		}
		extra := "      netflow = true\n"
		if value.L3Data.RoutingTag != nil {
			extra += fmt.Sprintf("      routing_tag = %d\n", *value.L3Data.RoutingTag)
		}
		if value.L3Data.FabricData.L2NetflowMonitor != "" {
			extra += fmt.Sprintf("      l2_netflow_monitor = %q\n      l3_netflow_monitor = %q\n", l2Monitor, l3Monitor)
		}
		// Use the typed row and omit only the second field in the one DHCP
		// entry with no VRF override.
		rendered = strings.ReplaceAll(rendered, ", server_vrf = \"\"", "")
		return strings.Replace(rendered, anchor, anchor+extra, 1)
	}
	initialConfig, managedConfig := render(initial, false), render(managed, false)
	serverVRFConfig, clearedConfig := render(withoutServerVRF, false), render(cleared, true)
	omittedConfig := render(omitted, false)

	var allocatedID int64
	var multicast string
	var siblingID int64
	var siblingMulticast string
	var opaqueBaseline *networkOpaqueL2Fields
	definitionPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/networks/" + url.PathEscape(name)
	definitionsPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/networks"
	fabricNetworkPrefix := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/networks/"
	var trace struct {
		sync.Mutex
		creates, puts []gjson.Result
		putPaths      []string
		failure       error
		inject        *networkOpaqueL2Fields
		actual        networkOpaqueL2Fields
		observedGET   bool
	}
	inject := func(values networkOpaqueL2Fields) plancheck.PlanCheck {
		return vrfsPlanCheckFunc(func() {
			trace.Lock()
			defer trace.Unlock()
			trace.inject, trace.observedGET = &values, false
		})
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		isCreate := req.Method == http.MethodPost && req.URL.EscapedPath() == definitionsPath
		isUpdate := req.Method == http.MethodPut && strings.HasPrefix(req.URL.EscapedPath(), fabricNetworkPrefix)
		if !isCreate && !isUpdate {
			return false
		}
		payload, err := readNetworkPortRequest(req)
		trace.Lock()
		defer trace.Unlock()
		if err != nil || !gjson.ValidBytes(payload) {
			trace.failure = fmt.Errorf("could not decode Network definition write")
			return false
		}
		if isCreate {
			rows, err := networkDefinitionRowsFromCreateJSON(payload)
			if err != nil {
				trace.failure = err
			}
			for _, row := range rows {
				trace.creates = append(trace.creates, gjson.ParseBytes(row))
			}
			return false
		}
		trace.putPaths = append(trace.putPaths, req.URL.EscapedPath())
		trace.puts = append(trace.puts, gjson.ParseBytes(payload))
		if trace.inject == nil || req.URL.EscapedPath() != definitionPath {
			return false
		}
		// The assertion sees the provider's original body. The controller only
		// sees its own opaque fields and never sees synthetic response fields.
		trace.inject = nil
		if !trace.observedGET {
			trace.failure = fmt.Errorf("Network definition PUT did not get an exact fresh read")
			return false
		}
		var forwarded map[string]any
		if err := json.Unmarshal(payload, &forwarded); err != nil {
			trace.failure = err
			return false
		}
		setNetworkOpaqueFields(forwarded, trace.actual)
		delete(forwarded, networkDefinitionProbeField)
		delete(forwarded, "ingressReplication")
		if l3, ok := forwarded["l3Data"].(map[string]any); ok {
			delete(l3, networkDefinitionProbeField)
			if l3["vlanInterfaceDescription"] == networkDefinitionProbeDescription {
				delete(l3, "vlanInterfaceDescription")
			}
			if len(l3) == 0 {
				delete(forwarded, "l3Data")
			}
		}
		reset, err := json.Marshal(forwarded)
		if err != nil {
			trace.failure = err
			return false
		}
		setNetworkDefinitionProxyRequest(req, reset)
		return false
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if trace.inject == nil || resp.StatusCode != http.StatusOK || resp.Request == nil ||
			resp.Request.Method != http.MethodGet || resp.Request.URL.EscapedPath() != definitionPath {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			raw, err := json.Marshal(definition)
			if err != nil {
				return err
			}
			trace.actual, err = networkOpaqueL2FieldsFromJSON(raw)
			if err != nil {
				return err
			}
			trace.observedGET = true
			setNetworkOpaqueFields(definition, *trace.inject)
			definition[networkDefinitionProbeField] = true
			definition["ingressReplication"] = true
			if l3, ok := definition["l3Data"].(map[string]any); ok {
				l3[networkDefinitionProbeField] = true
				l3["vlanInterfaceDescription"] = networkDefinitionProbeDescription
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.
	checkWire := func(want resource_networks.NDFCNetworksValue, expectPut bool, observedOpaque *networkOpaqueL2Fields) resource.TestCheckFunc {
		return func(state *terraform.State) error {
			ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
			defer cancel()
			request := api.NewNetworkAPI(client, fabric).Definition(name)
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			raw, err := request.Get(opts.Mods(nil)...)
			if err := ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), raw, err); err != nil {
				return fmt.Errorf("read Network %q fields: %w", name, err)
			}
			opaque, err := networkOpaqueL2FieldsFromJSON(raw)
			if err != nil {
				return fmt.Errorf("read opaque Network fields: %w", err)
			}
			firstRead := allocatedID == 0
			if opaqueBaseline == nil {
				opaqueBaseline = &opaque
			} else if *opaqueBaseline != opaque {
				return fmt.Errorf("Network %q changed its opaque enableIr or rtAuto fields after creation", name)
			}
			trace.Lock()
			puts, creates, putPaths, traceFailure := trace.puts, trace.creates, trace.putPaths, trace.failure
			trace.puts, trace.creates, trace.putPaths, trace.failure = nil, nil, nil, nil
			trace.Unlock()
			if traceFailure != nil {
				return traceFailure
			}
			if firstRead && len(creates) != 2 || !firstRead && len(creates) != 0 {
				return fmt.Errorf("unexpected Network create bodies: %d (first read: %t)", len(creates), firstRead)
			}
			var wantPutPaths []string
			if expectPut {
				wantPutPaths = []string{definitionPath}
			}
			if !slices.Equal(putPaths, wantPutPaths) {
				return fmt.Errorf("Network PUT scope = %v, want %v", putPaths, wantPutPaths)
			}
			wantOpaque := *opaqueBaseline
			if observedOpaque != nil {
				wantOpaque = *observedOpaque
			}
			for _, put := range puts {
				got, err := networkOpaqueL2FieldsFromJSON([]byte(put.Raw))
				if err != nil {
					return err
				}
				if got != wantOpaque {
					return fmt.Errorf("Network PUT opaque fields = %+v, want exact GET’s %+v", got, wantOpaque)
				}
			}
			body := gjson.ParseBytes(raw)
			if body.Get("networkName").String() != name || body.Get("fabricName").String() != fabric ||
				body.Get("vrfName").String() != vrfName || body.Get("networkMode").String() != "layer3" {
				return fmt.Errorf("exact read returned incorrect Network definition identity")
			}
			if got := body.Get("networkId").Int(); allocatedID == 0 {
				allocatedID, multicast = got, body.Get("l2Data.fabricData.multicastGroup").String()
				if allocatedID == 0 || multicast == "" {
					return fmt.Errorf("Network %q has no allocated ID or multicast group", name)
				}
			} else if got != allocatedID || body.Get("l2Data.fabricData.multicastGroup").String() != multicast {
				return fmt.Errorf("sparse change altered Network %q allocations", name)
			}
			siblingRequest := api.NewNetworkAPI(client, fabric).Definition(siblingName)
			siblingRaw, siblingErr := siblingRequest.Get(opts.Mods(nil)...)
			if err := ndapi.ClassifyRequestError(http.MethodGet, siblingRequest.GetUrl(), siblingRaw, siblingErr); err != nil {
				return fmt.Errorf("read unchanged sibling Network %q: %w", siblingName, err)
			}
			siblingBody := gjson.ParseBytes(siblingRaw)
			if siblingID == 0 {
				siblingID, siblingMulticast = siblingBody.Get("networkId").Int(), siblingBody.Get("l2Data.fabricData.multicastGroup").String()
				if siblingID == 0 || siblingMulticast == "" {
					return fmt.Errorf("sibling Network %q has no allocated ID or multicast group", siblingName)
				}
			} else if siblingBody.Get("networkId").Int() != siblingID || siblingBody.Get("l2Data.fabricData.multicastGroup").String() != siblingMulticast {
				return fmt.Errorf("an unrelated update changed sibling Network %q allocations", siblingName)
			}
			if siblingBody.Get("displayName").String() != sibling.DisplayName || siblingBody.Get("l2Data.vlanName").String() != sibling.L2Data.VlanName {
				return fmt.Errorf("an unrelated update changed sibling Network %q definition", siblingName)
			}
			resourceState := state.RootModule().Resources[address]
			if resourceState == nil || resourceState.Primary == nil || resourceState.Primary.Attributes["networks."+name+".multicast_group"] != multicast {
				return fmt.Errorf("Network %q Terraform multicast_group does not match exact nested API readback", name)
			}
			if resourceState.Primary.Attributes["networks."+name+".network_id"] != strconv.FormatInt(allocatedID, 10) {
				return fmt.Errorf("Network %q Terraform network_id does not match exact API readback", name)
			}
			if resourceState.Primary.Attributes["networks."+name+".interface_description"] != want.L3Data.InterfaceDescription {
				return fmt.Errorf("Network %q Terraform interface_description does not match exact API readback", name)
			}
			checkFields := func(body gjson.Result, request bool) error {
				displayName := want.DisplayName
				if displayName == "" && !request {
					displayName = name
				}
				input := want.L3Data
				fields := map[string]string{
					"displayName": displayName, "l2Data.vlanName": want.L2Data.VlanName,
					"l3Data.vlanInterfaceDescription":    input.InterfaceDescription,
					"l3Data.gatewayIpv4Address":          input.GatewayIpv4Address,
					"l3Data.gatewayIpv6Address":          input.GatewayIpv6Address,
					"l3Data.fabricData.l2NetflowMonitor": input.FabricData.L2NetflowMonitor,
					"l3Data.fabricData.l3NetflowMonitor": input.FabricData.L3NetflowMonitor,
					"l3Data.fabricData.netflow":          "true",
					"l3Data.fabricData.gatewayOnBorder":  "false",
				}
				for field, value := range map[string]*int64{
					"l3Data.mtu":                   input.Mtu,
					"l3Data.routingTag":            input.RoutingTag,
					"l3Data.fabricData.loopbackId": input.FabricData.DhcpRelayLoopbackId,
				} {
					fields[field] = ""
					if value != nil {
						fields[field] = strconv.FormatInt(*value, 10)
					}
				}
				for field, expected := range fields {
					got := body.Get(field)
					if got.String() != expected || (expected == "" && got.Exists()) {
						return fmt.Errorf("Network %q field %s = %q (present=%t), want %q", name, field, got.String(), got.Exists(), expected)
					}
				}
				for field, expected := range map[string][]string{
					"l3Data.secondaryGatewayIpv4Collection": input.SecondaryGatewayIpv4Addresses,
					"l3Data.secondaryGatewayIpv6Collection": input.SecondaryGatewayIpv6Addresses,
				} {
					result := body.Get(field)
					var got []string
					for _, member := range result.Array() {
						got = append(got, member.String())
					}
					if !slices.Equal(got, expected) || len(expected) == 0 && result.Exists() {
						return fmt.Errorf("Network %q had unexpected %s", name, field)
					}
				}
				dhcp := body.Get("l3Data.fabricData.dhcpServers")
				rows, expected := dhcp.Array(), input.FabricData.DhcpServers
				if len(rows) != len(expected) || expected == nil && dhcp.Exists() || request && expected != nil && !dhcp.IsArray() {
					return fmt.Errorf("Network %q has incorrect DHCP relay list or wire form", name)
				}
				for i, row := range rows {
					serverVRF := row.Get("serverVrf")
					if row.Get("serverAddress").String() != expected[i].ServerAddress || serverVRF.String() != expected[i].ServerVrf || expected[i].ServerVrf == "" && serverVRF.Exists() {
						return fmt.Errorf("Network %q has incorrect ordered DHCP relay entry %d", name, i+1)
					}
				}
				return nil
			}
			if err := checkFields(body, false); err != nil {
				return fmt.Errorf("exact definition GET: %w", err)
			}
			checkWireIdentity := func(row gjson.Result, expectedName, expectedVRF string) error {
				if row.Get("networkName").String() != expectedName || row.Get("fabricName").String() != fabric ||
					row.Get("vrfName").String() != expectedVRF || row.Get("networkMode").String() != "layer3" ||
					row.Get("networkType").String() == "" || row.Get("networkType").String() != body.Get("networkType").String() {
					return fmt.Errorf("definition wire has incorrect API identity for %q", expectedName)
				}
				return nil
			}
			baseKeys := []string{"fabricName", "networkName", "networkType", "networkMode", "vrfName"}
			checkFixtureWire := func(row gjson.Result, isPUT bool) error {
				if err := checkWireIdentity(row, name, want.VrfName); err != nil {
					return err
				}
				if err := checkFields(row, true); err != nil {
					return err
				}
				keys := append(slices.Clone(baseKeys), "l3Data.fabricData.netflow", "l3Data.fabricData.gatewayOnBorder")
				for key, configured := range map[string]bool{
					"displayName": want.DisplayName != "", "l2Data.vlanName": want.L2Data.VlanName != "",
					"l3Data.gatewayIpv4Address":             want.L3Data.GatewayIpv4Address != "",
					"l3Data.gatewayIpv6Address":             want.L3Data.GatewayIpv6Address != "",
					"l3Data.secondaryGatewayIpv4Collection": len(want.L3Data.SecondaryGatewayIpv4Addresses) > 0,
					"l3Data.secondaryGatewayIpv6Collection": len(want.L3Data.SecondaryGatewayIpv6Addresses) > 0,
					"l3Data.vlanInterfaceDescription":       want.L3Data.InterfaceDescription != "", "l3Data.mtu": want.L3Data.Mtu != nil,
					"l3Data.routingTag":                  want.L3Data.RoutingTag != nil,
					"l3Data.fabricData.loopbackId":       want.L3Data.FabricData.DhcpRelayLoopbackId != nil,
					"l3Data.fabricData.dhcpServers":      want.L3Data.FabricData.DhcpServers != nil,
					"l3Data.fabricData.l2NetflowMonitor": want.L3Data.FabricData.L2NetflowMonitor != "",
					"l3Data.fabricData.l3NetflowMonitor": want.L3Data.FabricData.L3NetflowMonitor != "",
					"l2Data.rtAuto":                      isPUT && wantOpaque.rtAutoPresent,
					"l2Data.fabricData.enableIr":         isPUT && wantOpaque.enableIRPresent,
				} {
					if configured {
						keys = append(keys, key)
					}
				}
				return checkNetworkDefinitionWireKeys(row, keys...)
			}
			var seen []string
			for _, create := range creates {
				written := create.Get("networkName").String()
				seen = append(seen, written)
				if written == name {
					if err := checkFixtureWire(create, false); err != nil {
						return fmt.Errorf("definition create: %w", err)
					}
					continue
				}
				if err := checkWireIdentity(create, siblingName, sibling.VrfName); err != nil {
					return err
				}
				if create.Get("displayName").String() != sibling.DisplayName || create.Get("l2Data.vlanName").String() != sibling.L2Data.VlanName {
					return fmt.Errorf("sibling definition create did not send its configured display and VLAN names")
				}
				if err := checkNetworkDefinitionWireKeys(create, append(slices.Clone(baseKeys), "displayName", "l2Data.vlanName")...); err != nil {
					return fmt.Errorf("sibling definition create: %w", err)
				}
			}
			if firstRead && (!slices.Contains(seen, name) || !slices.Contains(seen, siblingName)) {
				return fmt.Errorf("definition create scope = %v, want %q and %q", seen, name, siblingName)
			}
			for _, put := range puts {
				if err := checkFixtureWire(put, true); err != nil {
					return fmt.Errorf("definition PUT: %w", err)
				}
			}
			return nil
		}
	}
	networkPath := tfjsonpath.New("networks").AtMapKey(name)
	nullChecks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(address, networkPath.AtMapKey("display_name"), knownvalue.StringExact(name)),
	}
	resetFields := []string{
		"vlan_name", "interface_description", "mtu", "routing_tag", "gateway_ipv4_address", "gateway_ipv6_address",
		"secondary_gateway_ipv4_addresses", "secondary_gateway_ipv6_addresses", "l2_netflow_monitor", "l3_netflow_monitor",
		"dhcp_servers", "dhcp_relay_loopback_id",
	}
	for _, field := range resetFields {
		nullChecks = append(nullChecks, statecheck.ExpectKnownValue(address, networkPath.AtMapKey(field), knownvalue.Null()))
	}
	var explicitNull strings.Builder
	for _, field := range append(slices.Clone(resetFields), "display_name") {
		fmt.Fprintf(&explicitNull, "      %s = null\n", field)
	}
	entry := fmt.Sprintf("    %q = {\n", name)
	explicitNullConfig := strings.Replace(omittedConfig, entry, entry+explicitNull.String(), 1)

	firstOpaque := networkOpaqueL2Fields{rtAutoPresent: true, rtAuto: "true", enableIRPresent: true, enableIR: "false"}
	secondOpaque := networkOpaqueL2Fields{rtAutoPresent: true, rtAuto: "false", enableIRPresent: true, enableIR: "true"}
	absentOpaque := networkOpaqueL2Fields{}
	observedConfig := func(values networkOpaqueL2Fields) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{inject(values)}}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, name, siblingName), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: initialConfig, Check: checkWire(initial, false, nil), ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, networkPath.AtMapKey("display_name"), knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue(address, networkPath.AtMapKey("routing_tag"), knownvalue.Int64Exact(0)),
			}},
			{Config: managedConfig, ConfigPlanChecks: observedConfig(firstOpaque), Check: resource.ComposeTestCheckFunc(
				checkWire(managed, true, &firstOpaque),
				resource.TestCheckResourceAttr(address, "networks."+name+".dhcp_servers.0.server_address", dhcp[0].ServerAddress),
				resource.TestCheckResourceAttr(address, "networks."+name+".dhcp_servers.1.server_address", dhcp[1].ServerAddress),
			)},
			{Config: serverVRFConfig, ConfigPlanChecks: observedConfig(secondOpaque), Check: checkWire(withoutServerVRF, true, &secondOpaque), ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, networkPath.AtMapKey("dhcp_servers").AtSliceIndex(0).AtMapKey("server_vrf"), knownvalue.Null()),
			}},
			{Config: clearedConfig, ConfigPlanChecks: observedConfig(absentOpaque), Check: checkWire(cleared, true, &absentOpaque), ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, networkPath.AtMapKey("gateway_ipv4_address"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue(address, networkPath.AtMapKey("dhcp_servers"), knownvalue.ListExact(nil)),
			}},
			{Config: managedConfig, Check: checkWire(managed, true, nil)},
			{Config: omittedConfig, ConfigPlanChecks: observedConfig(firstOpaque), Check: checkWire(omitted, true, &firstOpaque), ConfigStateChecks: nullChecks},
			{Config: omittedConfig, PlanOnly: true},
			{Config: explicitNullConfig, Check: checkWire(omitted, false, nil)},
		},
	})
}

func TestAccNetworksResourceMixedLifecycle(t *testing.T) {
	testAccNetworksResourceMixedLifecycle(t, true)
}

func TestAccNetworksResourceMixedLifecycleDeployOff(t *testing.T) {
	testAccNetworksResourceMixedLifecycle(t, false)
}

func testAccNetworksResourceMixedLifecycle(t *testing.T, deploy bool) {
	t.Helper()
	cfg := helper.GetConfig("global")
	leafA, _, leafB, _ := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	names := make([]string, 5)
	for i, letter := range []string{"A", "B", "C", "D", "E"} {
		names[i] = "TF_ACC_NET_MIX_" + letter + "_" + suffix
	}
	a, b, c, d, e := names[0], names[1], names[2], names[3], names[4]
	vrfName := "TF_ACC_NET_MIX_VRF_" + suffix
	vrf := vrfsLifecycleValue("Network mixed lifecycle prerequisite", leafB, "", true)
	vrf.AttachList[leafA] = resource_vrfs.NDFCAttachListValue{}
	var prerequisite *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&prerequisite, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{vrfName: vrf})

	withAttachments := func(displayName string, selectors ...string) resource_networks.NDFCNetworksValue {
		attachments := make(map[string]resource_networks.NDFCAttachmentsValue, len(selectors))
		for _, selector := range selectors {
			attachments[selector] = resource_networks.NDFCAttachmentsValue{}
		}
		return resource_networks.NDFCNetworksValue{
			VrfName: vrfName, NetworkMode: "layer3", DisplayName: displayName, Deploy: deploy, Attachments: attachments,
		}
	}
	var initial, updated *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&initial, fabric, false, map[string]resource_networks.NDFCNetworksValue{
		a: withAttachments("MixedA", leafA), b: withAttachments("MixedB", leafB),
		c: withAttachments("MixedC", leafA, leafB), d: withAttachments("MixedD", leafB),
	})
	helper.GenerateNetworksObject(&updated, fabric, false, map[string]resource_networks.NDFCNetworksValue{
		c: withAttachments("MixedCUpdated", leafB), d: withAttachments("MixedD", leafB), e: withAttachments("MixedE", leafA),
	})

	const label = "mixed_lifecycle"
	const address = "nd_networks." + label
	var stepCount int
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	initialConfig := networksConfigForStep(t, &stepCount, label, prerequisite, initial)
	updatedConfig := networksConfigForStep(t, &stepCount, label, prerequisite, updated)
	definitionsBefore := make(map[string]networksDefinitionResponse)
	retainedD := make([]networksAttachmentResponseItem, 0, 1)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	var trace struct {
		sync.Mutex
		enabled bool
		puts    []string
		deploys map[string]int
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		if !trace.enabled {
			return false
		}
		requestPath := req.URL.EscapedPath()
		if req.Method == http.MethodPut && strings.HasPrefix(requestPath, fabricPath+"/networks/") {
			trace.puts = append(trace.puts, requestPath)
		}
		if req.Method == http.MethodPost && requestPath == fabricPath+"/networkActions/deploy" {
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(strings.NewReader(string(body)))
			var scope struct {
				Names    []string `json:"networkNames"`
				Switches []string `json:"switchIds"`
			}
			if err == nil && json.Unmarshal(body, &scope) == nil && len(scope.Names) == 1 && len(scope.Switches) == 1 {
				trace.deploys[scope.Names[0]+"/"+scope.Switches[0]]++
			} else {
				trace.deploys["invalid scope"]++
			}
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The proxy uses a loopback test certificate.
	attachedStatus := "pending"
	if deploy {
		attachedStatus = "deployed"
	}

	checkModel := func(model *resource_networks.NDFCNetworksModel) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{
			resource.TestCheckResourceAttr(address, "networks.%", strconv.Itoa(len(model.Networks))),
			resource.ComposeTestCheckFunc(NetworksModelHelperStateCheck(address, *model, path.Empty())...),
			checkVRFAttachment(client, fabric, vrfName, leafA, true, "", "deployed"),
			checkVRFAttachment(client, fabric, vrfName, leafB, true, "", "deployed"),
		}
		for _, name := range names {
			value, exists := model.Networks[name]
			if !exists {
				continue
			}
			checks = append(checks, checkNetworkDefinition(client, fabric, name, vrfName, value.DisplayName, address, false))
			for selector := range value.Attachments {
				checks = append(checks, checkNetworkAttachment(client, fabric, name, selector, true, attachedStatus))
			}
		}
		return resource.ComposeTestCheckFunc(checks...)
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leafA, leafB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, names...), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: vrfConfig},
			{Config: initialConfig, Check: resource.ComposeTestCheckFunc(checkModel(initial), func(_ *terraform.State) error {
				for _, name := range []string{c, d} {
					response, err := readNetworkDefinitionForTest(client, fabric, name)
					if err != nil {
						return err
					}
					definitionsBefore[name] = response
				}
				var err error
				retainedD, err = readNetworkAttachmentsForTest(client, fabric, d, leafB)
				return err
			})},
			{Config: initialConfig, PlanOnly: true},
			{Config: updatedConfig, PreConfig: func() {
				trace.Lock()
				defer trace.Unlock()
				trace.enabled = true
				trace.deploys = make(map[string]int)
			}, Check: resource.ComposeTestCheckFunc(checkModel(updated), checkNetworksAbsent(client, fabric, a, b),
				checkNetworkAttachment(client, fabric, c, leafA, false, "notApplicable"),
				func(_ *terraform.State) error {
					trace.Lock()
					trace.enabled = false
					defer trace.Unlock()
					if !slices.Equal(trace.puts, []string{fabricPath + "/networks/" + url.PathEscape(c)}) {
						return fmt.Errorf("mixed update did not PUT exactly the changed retained Network %q", c)
					}
					want := []string{a + "/" + leafA, b + "/" + leafB, c + "/" + leafA}
					if deploy {
						want = append(want, c+"/"+leafB, e+"/"+leafA)
					}
					if len(trace.deploys) != len(want) {
						return fmt.Errorf("mixed update sent unexpected deploy or cleanup scopes: %v", trace.deploys)
					}
					for _, group := range want {
						if trace.deploys[group] != 1 {
							return fmt.Errorf("mixed update did not deploy exact pair %q once: %v", group, trace.deploys)
						}
					}
					for _, name := range []string{c, d} {
						definition, err := readNetworkDefinitionForTest(client, fabric, name)
						if err != nil {
							return err
						}
						if !sameNetworkDefinitionAllocation(definitionsBefore[name], definition) {
							return fmt.Errorf("mixed update changed allocated identity of %q", name)
						}
					}
					rows, err := readNetworkAttachmentsForTest(client, fabric, d, leafB)
					if err != nil {
						return err
					}
					if len(rows) != 1 || len(retainedD) != 1 || rows[0].VlanID == nil || retainedD[0].VlanID == nil || *rows[0].VlanID != *retainedD[0].VlanID {
						return fmt.Errorf("mixed update changed retained Network %q attachment VLAN", d)
					}
					return nil
				},
			)},
			{Config: updatedConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceDefinitionVlanlessVrf(t *testing.T) {
	cfg := helper.GetConfig("global")
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must provide a leaf for the VLAN-less VRF fixture")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric, leaf := cfg.ND.Fabric, cfg.ND.Switches[0]
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, name := "TF_ACC_NET_VLANLESS_VRF_"+suffix, "TF_ACC_NET_VLANLESS_"+suffix
	vrf := vrfsLifecycleValue("Network VLAN-less prerequisite", leaf, "", true)
	vrf.FabricData.L3vniWithoutVlan = boolPtr(true)
	vrf.VlanId = nil
	var prerequisite *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&prerequisite, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{vrfName: vrf})
	const label = "definition_vlanless"
	const address = "nd_networks." + label
	var stepCount int
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	initial := networksDefinitionModel(fabric, name, vrfName, "VlanlessInitial", false, nil)
	initialConfig := networksConfigForStep(t, &stepCount, label, prerequisite, initial)
	edited := networksDefinitionModel(fabric, name, vrfName, "VlanlessUpdated", false, nil)
	editedConfig := networksConfigForStep(t, &stepCount, label, prerequisite, edited)
	attached := networksDefinitionModel(fabric, name, vrfName, "VlanlessUpdated", true, map[string]resource_networks.NDFCAttachmentsValue{leaf: {}})
	attachedConfig := networksConfigForStep(t, &stepCount, label, prerequisite, attached)
	empty := networksDefinitionModel(fabric, name, vrfName, "", false, nil)
	delete(empty.Networks, name)
	emptyConfig := networksConfigForStep(t, &stepCount, label, prerequisite, empty)
	checkPrerequisite := resource.ComposeTestCheckFunc(checkVRFNoVLAN(client, fabric, vrfName), func(_ *terraform.State) error {
		rows, err := readVRFAttachmentsForTest(client, fabric, vrfName, leaf)
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].VRFName != vrfName || rows[0].SwitchID != leaf ||
			rows[0].Attach == nil || !*rows[0].Attach || rows[0].Status != "deployed" || rows[0].VLANID != nil {
			return fmt.Errorf("VLAN-less VRF %q attachment did not remain deployed without a VLAN", vrfName)
		}
		return nil
	})
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchReady(t, client, fabric, leaf)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, name), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: vrfConfig, Check: checkPrerequisite},
			{Config: initialConfig, Check: checkNetworkDefinition(client, fabric, name, vrfName, "VlanlessInitial", address, true)},
			{Config: initialConfig, PlanOnly: true},
			{Config: editedConfig, Check: checkNetworkDefinition(client, fabric, name, vrfName, "VlanlessUpdated", address, true)},
			{Config: editedConfig, PlanOnly: true},
			{Config: attachedConfig, Check: resource.ComposeTestCheckFunc(
				checkNetworkDefinition(client, fabric, name, vrfName, "VlanlessUpdated", address, false),
				checkNetworkAttachment(client, fabric, name, leaf, true, "deployed"),
			)},
			{Config: attachedConfig, PlanOnly: true},
			{Config: emptyConfig, Check: resource.ComposeTestCheckFunc(
				checkNetworksAbsent(client, fabric, name),
				checkPrerequisite,
			)},
			{Config: emptyConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourcePartialRemovalReadback(t *testing.T) {
	testAccNetworksPartialRemovalReadback(t, false)
}

func TestAccNetworksResourcePartialRemovalReadbackDestroy(t *testing.T) {
	testAccNetworksPartialRemovalReadback(t, true)
}

func testAccNetworksPartialRemovalReadback(t *testing.T, destroy bool) {
	t.Helper()
	const label = "partial_removal_readback"
	const address = "nd_networks." + label
	const prerequisiteAddress = "nd_vrfs.network_prerequisite"
	const rejection = "Fixture rejected Network removal"
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	removed, survivor := "TF_ACC_NET_READBACK_A_"+suffix, "TF_ACC_NET_READBACK_B_"+suffix
	kept, prerequisiteName := "TF_ACC_NET_READBACK_C_"+suffix, "TF_ACC_NET_READBACK_VRF_"+suffix
	prerequisite := vrfsDefinitionModel(fabric, map[string]string{prerequisiteName: "Network removal readback prerequisite"})
	requested := []string{removed, survivor}
	initialNames, recoveryNames := slices.Clone(requested), []string{survivor}
	if !destroy {
		initialNames = append(initialNames, kept)
		recoveryNames = append(recoveryNames, kept)
	}
	var stepCount int
	initial := networksConfigForStep(t, &stepCount, label, prerequisite, networkDefinitionFixtureModel(fabric, prerequisiteName, initialNames))
	updated := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	action := plancheck.ResourceActionDestroy
	if !destroy {
		updated = networksConfigForStep(t, &stepCount, label, prerequisite, networkDefinitionFixtureModel(fabric, prerequisiteName, []string{kept}))
		action = plancheck.ResourceActionUpdate
	}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	removePath := fabricPath + "/networkActions/remove"
	definitionPaths := make(map[string]string, len(initialNames))
	for _, name := range initialNames {
		definitionPaths[fabricPath+"/networks/"+url.PathEscape(name)] = name
	}

	var trace struct {
		sync.Mutex
		active   bool
		injected bool
		writes   []string
		reads    map[string][]int
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint := req.URL.EscapedPath()
		if !trace.active || t.Failed() || !strings.HasPrefix(endpoint, fabricPath+"/") ||
			req.Method == http.MethodGet || req.Method == http.MethodPost && strings.HasSuffix(endpoint, "/query") {
			return false
		}
		trace.writes = append(trace.writes, req.Method+" "+endpoint)
		if len(trace.writes) == 1 && req.Method == http.MethodPost && endpoint == removePath {
			raw, err := readNetworkPortRequest(req)
			var payload struct {
				Names []string `json:"networkNames"`
			}
			if err == nil && json.Unmarshal(raw, &payload) == nil && slices.Equal(payload.Names, requested) {
				// Remove A normally and return a failed result for B. The
				// real definition readback will then distinguish the two.
				body, _ := json.Marshal(map[string][]string{"networkNames": {removed}})
				setNetworkDefinitionProxyRequest(req, body)
				return false
			}
		}
		writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture blocked an unexpected Network mutation"})
		return true
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if !trace.active || t.Failed() {
			return nil
		}
		endpoint := resp.Request.URL.EscapedPath()
		switch {
		case trace.injected && resp.Request.Method == http.MethodGet:
			if name, ok := definitionPaths[endpoint]; ok {
				trace.reads[name] = append(trace.reads[name], resp.StatusCode)
			}
		case resp.Request.Method == http.MethodPost && endpoint == removePath:
			if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
				return fmt.Errorf("controller rejected fixture removal of %q: HTTP %d", removed, resp.StatusCode)
			}
			if err := mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
				results, ok := envelope["results"].([]any)
				if !ok || len(results) != 1 {
					return fmt.Errorf("expected one fixture removal result")
				}
				row, ok := results[0].(map[string]any)
				if !ok || row["networkName"] != removed || row["status"] != "success" {
					return fmt.Errorf("controller did not acknowledge fixture removal of %q", removed)
				}
				envelope["results"] = append(results, map[string]string{"networkName": survivor, "status": "failed", "message": rejection})
				return nil
			}); err != nil {
				return err
			}
			resp.StatusCode = http.StatusMultiStatus
			resp.Status = "207 Multi-Status"
			trace.injected = true
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	workDir := t.TempDir()
	verify := func() {
		trace.Lock()
		trace.active = false
		reads, writes, injected := trace.reads, trace.writes, trace.injected
		trace.Unlock()
		wantReads := map[string][]int{removed: {http.StatusNotFound}, survivor: {http.StatusOK, http.StatusOK}}
		if !destroy {
			wantReads[kept] = []int{http.StatusOK}
		}
		if !injected || !slices.Equal(writes, []string{"POST " + removePath}) || !maps.EqualFunc(reads, wantReads, slices.Equal[[]int]) {
			t.Fatalf("partial removal writes=%v readback=%v, want one scoped removal and readback=%v", writes, reads, wantReads)
		}
		saved, err := readNetworkCollectionRejectionState(workDir, label)
		if err != nil {
			t.Fatal(err)
		}
		var networks map[string]json.RawMessage
		if !saved.present || saved.id != networkFixtureID(fabric, recoveryNames) ||
			json.Unmarshal(saved.networks, &networks) != nil || !slices.Equal(slices.Sorted(maps.Keys(networks)), recoveryNames) {
			t.Fatalf("saved partial removal state does not match surviving Network names %v", recoveryNames)
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		WorkingDir:               workDir,
		CheckDestroy: resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, initialNames...),
			checkVRFsAbsent(client, fabric, prerequisiteName)),
		Steps: []resource.TestStep{
			{Config: initial, Check: checkNetworkDefinitionMembership(client, address, networkDefinitionFixtureModel(fabric, prerequisiteName, initialNames))},
			{
				Config: updated,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, action),
					plancheck.ExpectResourceAction(prerequisiteAddress, plancheck.ResourceActionNoop),
					vrfsPlanCheckFunc(func() {
						trace.Lock()
						defer trace.Unlock()
						trace.active = true
						trace.reads = make(map[string][]int)
					}),
				}},
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(rejection)),
			},
			{Config: updated, PreConfig: verify, Check: checkNetworksAbsent(client, fabric, requested...)},
			{Config: updated, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceUpdateRecoveryExcludesUnattemptedAdditions(t *testing.T) {
	testAccNetworksUpdateRecoveryOwnership(t, false)
}

func TestAccNetworksResourceUpdateRecoveryRetainsConfirmedAdditions(t *testing.T) {
	testAccNetworksUpdateRecoveryOwnership(t, true)
}

func testAccNetworksUpdateRecoveryOwnership(t *testing.T, afterCreate bool) {
	t.Helper()
	const label = "update_recovery_ownership"
	const address = "nd_networks." + label
	const rejection = "Fixture rejected Network detach"
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, leaf := vrfsLifecycleSetup(t)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_RECV_VRF_" + suffix
	oldName, newName := "TF_ACC_NET_RECV_A_"+suffix, "TF_ACC_NET_RECV_B_"+suffix
	vrf := vrfsAttachmentModel(fabric, vrfName, leaf, true, "", false, true)
	old := networksDefinitionModel(fabric, oldName, vrfName, oldName, false, map[string]resource_networks.NDFCAttachmentsValue{leaf: {}})
	updated := networkDefinitionFixtureModel(fabric, vrfName, []string{newName})
	expectedNames := []string{oldName}
	if afterCreate {
		oldValue := old.Networks[oldName]
		oldValue.DisplayName += "_updated"
		updated.Networks[oldName] = oldValue
		expectedNames = append(expectedNames, newName)
	}
	var stepCount int
	initialConfig := networksConfigForStep(t, &stepCount, label, vrf, old)
	updatedConfig := networksConfigForStep(t, &stepCount, label, vrf, updated)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	newPath := "/networks/" + url.PathEscape(newName)
	oldPath := "/networks/" + url.PathEscape(oldName)
	var trace struct {
		sync.Mutex
		active, rejected              bool
		preflightReads, recoveryReads int
		writes                        []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint, inside := strings.CutPrefix(req.URL.EscapedPath(), fabricPath)
		if !trace.active || t.Failed() || !inside || !strings.HasPrefix(endpoint, "/") {
			return false
		}
		if req.Method == http.MethodGet {
			if endpoint == newPath {
				if trace.rejected {
					trace.recoveryReads++
				} else {
					trace.preflightReads++
				}
			}
			return false
		}
		if req.Method == http.MethodPost && strings.HasSuffix(endpoint, "/query") {
			return false
		}
		trace.writes = append(trace.writes, req.Method+" "+endpoint)
		if afterCreate {
			if len(trace.writes) == 1 && req.Method == http.MethodPost && endpoint == "/networks" &&
				shippedNetworkExampleMutationMatches(req, endpoint, newName, vrfName, leaf) {
				return false
			}
			if len(trace.writes) == 2 && req.Method == http.MethodPut && endpoint == oldPath {
				trace.rejected = true
			}
		} else if len(trace.writes) == 1 && req.Method == http.MethodPost && endpoint == "/networkAttachments" {
			raw, err := readNetworkPortRequest(req)
			var body struct {
				Attachments []struct {
					Name   string `json:"networkName"`
					Switch string `json:"switchId"`
					Attach *bool  `json:"attach"`
				} `json:"attachments"`
			}
			if err == nil && json.Unmarshal(raw, &body) == nil && len(body.Attachments) == 1 {
				pair := body.Attachments[0]
				if pair.Name == oldName && pair.Switch == leaf && pair.Attach != nil && !*pair.Attach {
					trace.rejected = true
					writeVRFsProxyJSON(w, http.StatusMultiStatus, map[string]any{"results": []map[string]string{{
						"networkName": oldName, "switchId": leaf, "status": "failed", "message": rejection,
					}}})
					return true
				}
			}
		}
		writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "Fixture blocked Network mutation"})
		return true
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	workDir := t.TempDir()
	var confirmedNetworkID int64
	verifyRecovery := func() {
		trace.Lock()
		trace.active = false
		rejected, preflightReads, recoveryReads := trace.rejected, trace.preflightReads, trace.recoveryReads
		writes := slices.Clone(trace.writes)
		trace.Unlock()
		wantWrites, wantRecoveryReads := []string{"POST /networkAttachments"}, 0
		if afterCreate {
			wantWrites, wantRecoveryReads = []string{"POST /networks", "PUT " + oldPath}, 1
		}
		if !rejected || preflightReads != 1 || recoveryReads != wantRecoveryReads || !slices.Equal(writes, wantWrites) {
			t.Fatalf("failed update trace rejected=%t preflight reads=%d recovery reads=%d writes=%v; want one preflight read, %d recovery reads and %v", rejected, preflightReads, recoveryReads, writes, wantRecoveryReads, wantWrites)
		}
		saved, err := readNetworkCollectionRejectionState(workDir, label)
		if err != nil {
			t.Fatal(err)
		}
		var values map[string]struct {
			ID *int64 `json:"network_id"`
		}
		if !saved.present || saved.id != networkFixtureID(fabric, expectedNames) ||
			json.Unmarshal(saved.networks, &values) != nil || !slices.Equal(slices.Sorted(maps.Keys(values)), expectedNames) {
			t.Fatalf("failed update state does not match expected Network names %v", expectedNames)
		}
		if err := checkNetworkAttachment(client, fabric, oldName, leaf, true, "pending")(nil); err != nil {
			t.Fatal(err)
		}
		if !afterCreate {
			if err := checkNetworksAbsent(client, fabric, newName)(nil); err != nil {
				t.Fatal(err)
			}
			return
		}
		definition, err := readNetworkDefinitionForTest(client, fabric, newName)
		if err != nil {
			t.Fatal(err)
		}
		if definition.FabricName != fabric || definition.NetworkName != newName || definition.VrfName != vrfName ||
			definition.NetworkID == nil || values[newName].ID == nil || *values[newName].ID != *definition.NetworkID {
			t.Fatal("failed update state did not retain the exact confirmed Network addition")
		}
		confirmedNetworkID = *definition.NetworkID
	}
	verifyRetry := func(state *terraform.State) error {
		if !afterCreate {
			return checkNetworksAbsent(client, fabric, oldName)(state)
		}
		return resource.TestCheckResourceAttr(address, "networks."+newName+".network_id", strconv.FormatInt(confirmedNetworkID, 10))(state)
	}
	diagnostic := vrfsWrappedDiagnosticPattern(rejection)
	if afterCreate {
		diagnostic = vrfsWrappedDiagnosticPattern(fmt.Sprintf("Network %q definition update failed", oldName))
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			if err := checkNetworksAbsent(client, fabric, oldName, newName)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		WorkingDir:               workDir,
		CheckDestroy: resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, oldName, newName),
			checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{Config: initialConfig, Check: checkNetworkAttachment(client, fabric, oldName, leaf, true, "pending")},
			{
				Config: updatedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
					vrfsPlanCheckFunc(func() {
						trace.Lock()
						defer trace.Unlock()
						trace.active = true
					}),
				}},
				ExpectError: regexp.MustCompile(diagnostic),
			},
			{
				Config:    updatedConfig,
				PreConfig: verifyRecovery,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "networks.%", strconv.Itoa(len(updated.Networks))),
					checkNetworkDefinition(client, fabric, newName, vrfName, newName, address, true),
					verifyRetry,
				),
			},
			{Config: updatedConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourcePendingAndOutOfBandDetach(t *testing.T) {
	cfg, client, leaf := vrfsLifecycleSetup(t)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, name := "TF_ACC_NET_PDET_VRF_"+suffix, "TF_ACC_NET_PDET_"+suffix
	const label = "pending_detach"
	const address = "nd_networks." + label
	const vrfAddress = "nd_vrfs.network_prerequisite"
	const display = "NetworkPendingDetach"
	const freeform = "! Network pending detach fixture"
	vrf := vrfsAttachmentModel(fabric, vrfName, leaf, true, "", false, true)
	staged := networksDefinitionModel(fabric, name, vrfName, display, false, map[string]resource_networks.NDFCAttachmentsValue{leaf: {FreeformConfig: freeform}})
	empty := networkDefinitionFixtureModel(fabric, vrfName, nil)
	var stepCount int
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	stagedConfig := networksConfigForStep(t, &stepCount, label, vrf, staged)
	removeConfig := networksConfigForStep(t, &stepCount, label, vrf, empty)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	var trace struct {
		sync.Mutex
		active, reject bool
		writes         []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint, inside := strings.CutPrefix(req.URL.EscapedPath(), fabricPath+"/")
		if !trace.active || !inside || req.Method == http.MethodGet || strings.HasSuffix(endpoint, "/query") {
			return false
		}
		raw, err := readNetworkPortRequest(req)
		var body struct {
			Names       []string `json:"networkNames"`
			Switches    []string `json:"switchIds"`
			Attachments []struct {
				Name     string `json:"networkName"`
				Switch   string `json:"switchId"`
				Attach   *bool  `json:"attach"`
				Freeform string `json:"extraConfig"`
			} `json:"attachments"`
		}
		if err != nil || json.Unmarshal(raw, &body) != nil || req.Method != http.MethodPost {
			trace.writes = append(trace.writes, "unexpected "+req.Method+" "+endpoint)
			return false
		}
		switch endpoint {
		case "networkAttachments":
			if len(body.Attachments) == 1 {
				pair := body.Attachments[0]
				if pair.Name == name && pair.Switch == leaf && pair.Attach != nil {
					operation := "detach"
					if *pair.Attach {
						operation = "attach"
						if pair.Freeform != freeform {
							operation = "attach with unexpected freeform"
						}
					}
					trace.writes = append(trace.writes, operation)
					return false
				}
			}
		case "networkActions/deploy":
			if slices.Equal(body.Names, []string{name}) && slices.Equal(body.Switches, []string{leaf}) {
				trace.writes = append(trace.writes, "deploy")
				if trace.reject {
					writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture refused pending detach cleanup"})
					return true
				}
				return false
			}
		case "networkActions/preview":
			if slices.Equal(body.Names, []string{name}) && slices.Equal(body.Switches, []string{leaf}) {
				trace.writes = append(trace.writes, "preview")
				return false
			}
		case "networkActions/remove":
			if slices.Equal(body.Names, []string{name}) && len(body.Switches) == 0 {
				trace.writes = append(trace.writes, "remove")
				return false
			}
		}
		trace.writes = append(trace.writes, "unexpected "+endpoint)
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	checkWrites := func(want ...string) error {
		if !slices.Equal(trace.writes, want) {
			return fmt.Errorf("Network cleanup writes got %v, expected %v", trace.writes, want)
		}
		return nil
	}
	externalDetach := func() {
		t.Helper()
		definition, err := readNetworkDefinitionForTest(client, fabric, name)
		if err != nil {
			t.Fatal(err)
		}
		if definition.FabricName != fabric || definition.NetworkName != name || definition.VrfName != vrfName || definition.DisplayName != display {
			t.Fatal("refusing to detach an attachment outside the exact Network fixture")
		}
		rows, err := readNetworkAttachmentsForTest(client, fabric, name, leaf)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].NetworkName != name || rows[0].SwitchID != leaf || rows[0].Attached == nil || !*rows[0].Attached {
			t.Fatal("out-of-band detach requires one exact attached Network fixture pair")
		}
		pair := map[string]any{"networkName": name, "switchId": leaf, "attach": false}
		if rows[0].VlanID != nil {
			pair["vlanId"] = *rows[0].VlanID
		}
		payload, err := json.Marshal(map[string]any{"attachments": []any{pair}})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
		defer cancel()
		request := api.NewNetworkAPI(client, fabric).Attachments()
		result, err := request.Post(payload, &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx})
		if err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err); err != nil {
			t.Fatal(err)
		}
		if err := checkNetworkAttachment(client, fabric, name, leaf, false, "pending")(nil); err != nil {
			t.Fatal(err)
		}
		trace.Lock()
		defer trace.Unlock()
		trace.active, trace.writes = true, nil
	}
	externalCleanup := func() {
		externalDetach()
		payload, err := json.Marshal(map[string][]string{"networkNames": {name}, "switchIds": {leaf}})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
		defer cancel()
		request := api.NewNetworkAPI(client, fabric).Deploy()
		guard := ndapi.Acquire(fabric, "", ndapi.LockDeploy)
		result, err := request.DeployPost(payload, &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx})
		guard.Release()
		if err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err); err != nil {
			t.Fatal(err)
		}
		observed := checkNetworkAttachment(client, fabric, name, leaf, false, "notApplicable")
		if err := utils.PollUntil(context.Background(), time.Second, acceptanceReadTimeout, func(context.Context) (bool, error) {
			return observed(nil) == nil, nil
		}); err != nil {
			t.Fatalf("external cleanup did not confirm a terminal Network attachment: %v", err)
		}
	}
	checkDestroyWrites := func(want ...string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, name),
			checkVRFAttachment(client, fabric, vrfName, leaf, true, "", "deployed"),
			func(_ *terraform.State) error {
				trace.Lock()
				defer trace.Unlock()
				trace.active = false
				return checkWrites(want...)
			})
	}
	vrfNoop := plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionNoop)
	var attachmentVLAN int64
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks"); requireVRFsSwitchReady(t, client, fabric, leaf) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, name), checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{Config: vrfConfig},
			{Config: stagedConfig, Check: checkNetworkAttachment(client, fabric, name, leaf, true, "pending")},
			{
				Config: removeConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfNoop, vrfsPlanCheckFunc(func() {
					trace.Lock()
					defer trace.Unlock()
					trace.active, trace.reject = true, true
				})}},
				ExpectError: regexp.MustCompile(`(?s)` + regexp.QuoteMeta(name) + `.*` + vrfsWrappedDiagnosticPattern("Network deployment failed: HTTP 400")),
			},
			{
				Config: removeConfig,
				PreConfig: func() {
					if err := checkNetworkAttachment(client, fabric, name, leaf, false, "pending")(nil); err != nil {
						t.Fatal(err)
					}
					trace.Lock()
					defer trace.Unlock()
					if err := checkWrites("detach", "deploy"); err != nil {
						t.Fatal(err)
					}
					trace.reject, trace.writes = false, nil
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfNoop}},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "networks.%", "0"), checkNetworksAbsent(client, fabric, name),
					checkVRFAttachment(client, fabric, vrfName, leaf, true, "", "deployed"),
					func(_ *terraform.State) error {
						trace.Lock()
						defer trace.Unlock()
						trace.active = false
						return checkWrites("deploy", "preview", "remove")
					},
				),
			},
			{Config: removeConfig, PlanOnly: true},
			{Config: stagedConfig, Check: checkNetworkAttachment(client, fabric, name, leaf, true, "pending")},
			{
				Config: stagedConfig, PreConfig: externalDetach,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfNoop}},
				Check: resource.ComposeTestCheckFunc(checkNetworkAttachmentFields(client, address, fabric, name, leaf, leaf, freeform, "pending", &attachmentVLAN, false),
					func(_ *terraform.State) error {
						trace.Lock()
						defer trace.Unlock()
						trace.active = false
						return checkWrites("attach")
					}),
			},
			{
				Config: vrfConfig, PreConfig: externalDetach,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfNoop}},
				Check:            checkDestroyWrites("deploy", "preview", "remove"),
			},
			{Config: stagedConfig, Check: checkNetworkAttachment(client, fabric, name, leaf, true, "pending")},
			{
				Config: vrfConfig, PreConfig: externalCleanup,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfNoop}},
				Check:            checkDestroyWrites("remove"),
			},
			{Config: vrfConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourcePendingVrfDeploySideEffect(t *testing.T) {
	testAccNetworksPendingVrfDeploySideEffect(t, true)
}

func TestAccNetworksResourcePendingVrfDeploySideEffectPerNetwork(t *testing.T) {
	testAccNetworksPendingVrfDeploySideEffect(t, false)
}

func testAccNetworksPendingVrfDeploySideEffect(t *testing.T, deployRoot bool) {
	t.Helper()
	cfg, client, leaf := vrfsLifecycleSetup(t)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, name := "TF_ACC_NET_PENDING_VRF_"+suffix, "TF_ACC_NET_PENDING_"+suffix
	const label = "pending_vrf_deploy"
	const address = "nd_networks." + label
	const vrfAddress = "nd_vrfs.network_prerequisite"
	const vrfFreeform = "! Network pending VRF fixture"
	vrf := vrfsAttachmentModel(fabric, vrfName, leaf, true, vrfFreeform, false, false)
	var networks *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&networks, fabric, deployRoot, map[string]resource_networks.NDFCNetworksValue{
		name: {VrfName: vrfName, DisplayName: "NetworkPendingVRF", NetworkMode: "layer3", Deploy: !deployRoot,
			Attachments: map[string]resource_networks.NDFCAttachmentsValue{leaf: {}}},
	})
	var stepCount int
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	config := networksConfigForStep(t, &stepCount, label, vrf, networks)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	var trace struct {
		sync.Mutex
		active bool
		writes []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint, inside := strings.CutPrefix(req.URL.EscapedPath(), fabricPath+"/")
		if !trace.active || !inside || req.Method == http.MethodGet || strings.HasSuffix(endpoint, "/query") {
			return false
		}
		if req.Method != http.MethodPost {
			trace.writes = append(trace.writes, req.Method+" "+endpoint)
			return false
		}
		raw, err := readNetworkPortRequest(req)
		var body struct {
			Networks []struct {
				Name string `json:"networkName"`
			} `json:"networks"`
			Attachments []struct {
				Name   string `json:"networkName"`
				Switch string `json:"switchId"`
				Attach *bool  `json:"attach"`
			} `json:"attachments"`
			Names    []string `json:"networkNames"`
			Switches []string `json:"switchIds"`
		}
		if err != nil || json.Unmarshal(raw, &body) != nil {
			trace.writes = append(trace.writes, "malformed "+endpoint)
			return false
		}
		switch endpoint {
		case "networks":
			if len(body.Networks) == 1 && body.Networks[0].Name == name {
				trace.writes = append(trace.writes, "create")
				return false
			}
		case "networkAttachments":
			if len(body.Attachments) == 1 {
				pair := body.Attachments[0]
				if pair.Name == name && pair.Switch == leaf && pair.Attach != nil && *pair.Attach {
					trace.writes = append(trace.writes, "attach")
					return false
				}
			}
		case "networkActions/deploy", "networkActions/preview":
			if slices.Equal(body.Names, []string{name}) && slices.Equal(body.Switches, []string{leaf}) {
				trace.writes = append(trace.writes, strings.TrimPrefix(endpoint, "networkActions/"))
				return false
			}
		}
		trace.writes = append(trace.writes, "unexpected "+endpoint)
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	warnings := recordNetworkWarningsForTest(t)
	checkWarning := func(_ *terraform.State) error {
		detail := fmt.Sprintf("Network convergence on switch %q may also apply pending VRF %q changes (status %q).", leaf, vrfName, "pending")
		return checkNetworkWarningForTest(warnings, "Pending VRF Changes May Be Applied", detail)
	}
	checkDrift := networkRemovalPlanCheck(func(req plancheck.CheckPlanRequest) error {
		for _, drift := range req.Plan.ResourceDrift {
			if drift.Address != vrfAddress || drift.Change == nil {
				continue
			}
			if networkTestVRFAttachState(drift.Change.Before, vrfName, leaf) == "pending" &&
				networkTestVRFAttachState(drift.Change.After, vrfName, leaf) == "deployed" {
				return nil
			}
		}
		return fmt.Errorf("refresh plan omitted the pending-to-deployed drift for VRF %q on switch %q", vrfName, leaf)
	})
	var stagedRow vrfsAttachmentResponseItem
	checkVRFIntent := func(_ *terraform.State) error {
		rows, err := readVRFAttachmentsForTest(client, fabric, vrfName, leaf)
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].Status != "deployed" {
			return fmt.Errorf("Network deployment did not complete the pending VRF fixture on the selected leaf")
		}
		expected := stagedRow
		expected.Status = "deployed"
		if !reflect.DeepEqual(rows[0], expected) {
			return fmt.Errorf("the VRF attachment changed beyond its deployment status")
		}
		return nil
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks"); requireVRFsSwitchReady(t, client, fabric, leaf) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, name), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: vrfConfig, Check: resource.ComposeTestCheckFunc(
				checkVRFAttachment(client, fabric, vrfName, leaf, true, vrfFreeform, "pending"),
				func(_ *terraform.State) error {
					rows, err := readVRFAttachmentsForTest(client, fabric, vrfName, leaf)
					if err != nil {
						return err
					}
					if len(rows) != 1 {
						return fmt.Errorf("expected one exact staged VRF attachment")
					}
					stagedRow = rows[0]
					return nil
				},
			)},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionNoop),
						vrfsPlanCheckFunc(func() { trace.Lock(); defer trace.Unlock(); trace.active = true }),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionNoop), checkDrift,
					},
				},
				Check: resource.ComposeTestCheckFunc(checkNetworkDefinitionMembership(client, address, networks),
					checkNetworkAttachment(client, fabric, name, leaf, true, "deployed"), checkVRFIntent, checkWarning,
					func(_ *terraform.State) error {
						trace.Lock()
						defer trace.Unlock()
						trace.active = false
						if !slices.Equal(trace.writes, []string{"create", "attach", "deploy", "preview"}) {
							return fmt.Errorf("unexpected Network deploy trace %v", trace.writes)
						}
						return nil
					},
				),
			},
			{Config: config, PlanOnly: true},
			{Config: vrfConfig, Check: resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, name), checkVRFIntent)},
			{Config: vrfConfig, PlanOnly: true},
		},
	})
}

func networkTestVRFAttachState(resourceState any, vrf, leaf string) any {
	attrs, _ := resourceState.(map[string]any)
	vrfs, _ := attrs["vrfs"].(map[string]any)
	definition, _ := vrfs[vrf].(map[string]any)
	attachments, _ := definition["attach_list"].(map[string]any)
	attachment, _ := attachments[leaf].(map[string]any)
	return attachment["attach_state"]
}

func recordNetworkWarningsForTest(t *testing.T) string {
	t.Helper()
	mask := filepath.Join(t.TempDir(), "%s.log")
	t.Setenv("TF_ACC_LOG", "JSON")
	t.Setenv("TF_LOG", "JSON")
	t.Setenv("TF_LOG_PATH_MASK", mask)
	return fmt.Sprintf(mask, strings.ReplaceAll(t.Name(), "/", "__"))
}

func checkNetworkWarningForTest(path, summary, detail string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	entries := bufio.NewReader(file)
	for {
		line, err := entries.ReadBytes('\n')
		var entry struct {
			Module   string `json:"@module"`
			Message  string `json:"@message"`
			RPC      string `json:"tf_rpc"`
			Severity string `json:"diagnostic_severity"`
			Summary  string `json:"diagnostic_summary"`
			Detail   string `json:"diagnostic_detail"`
		}
		if json.Unmarshal(line, &entry) == nil && strings.HasSuffix(entry.Module, "sdk.proto") &&
			entry.Message == "Response contains warning diagnostic" && entry.RPC == "ApplyResourceChange" &&
			entry.Severity == "WARNING" && entry.Summary == summary && entry.Detail == detail {
			return nil
		}
		if err != nil {
			return fmt.Errorf("Terraform log omitted the ApplyResourceChange warning %q with the expected detail", summary)
		}
	}
}

type networkPortsFixture struct {
	t                       *testing.T
	fabric, leaf, vrf, name string
	address, label          string
	client                  *nd.Client
	vrfModel                *resource_vrfs.NDFCVrfsModel
	step                    int
	trace                   *networkPortsTrace
}

func newNetworkPortsFixture(t *testing.T, label string) *networkPortsFixture {
	t.Helper()
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for Networks attachment port acceptance")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent leaf serial")
	}
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	f := &networkPortsFixture{
		t: t, fabric: cfg.ND.Fabric, leaf: cfg.ND.Switches[0], label: label, address: "nd_networks." + label,
		vrf: "TF_ACC_NET_PORT_VRF_" + suffix, name: "TF_ACC_NET_PORT_" + suffix,
	}
	f.vrfModel = vrfsAttachmentModel(f.fabric, f.vrf, f.leaf, true, "", false, true)
	setVRFsAcceptanceEnv(t, cfg)
	f.client = newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(f.client.HttpClient.CloseIdleConnections)
	f.trace = newNetworkPortsTrace(t, cfg, f.name, f.leaf)
	return f
}

// These opt-in inputs identify spare ports on nd.switches[0]. No acceptance
// case that writes an interface membership falls back to a guessed port.
func networkSparePorts(t *testing.T, trunkCount int) ([]string, string) {
	t.Helper()
	trunks := strings.FieldsFunc(os.Getenv("ND_NETWORKS_SPARE_TRUNK_PORTS"), func(r rune) bool { return r == ',' })
	access := strings.TrimSpace(os.Getenv("ND_NETWORKS_SPARE_ACCESS_PORT"))
	if len(trunks) < trunkCount {
		t.Skipf("set ND_NETWORKS_SPARE_TRUNK_PORTS to %d approved spare trunk port(s) on the first leaf", trunkCount)
	}
	portPattern := regexp.MustCompile(`^Ethernet[1-9][0-9]*/[1-9][0-9]*$`)
	used := make(map[string]bool)
	for i := range trunks {
		trunks[i] = strings.TrimSpace(trunks[i])
		if !portPattern.MatchString(trunks[i]) || used[trunks[i]] {
			t.Fatalf("ND_NETWORKS_SPARE_TRUNK_PORTS must designate distinct canonical Ethernet interfaces")
		}
		used[trunks[i]] = true
	}
	if access == "" {
		t.Log("access-port steps skipped: ND_NETWORKS_SPARE_ACCESS_PORT is unset")
	} else if !portPattern.MatchString(access) || used[access] {
		t.Fatal("ND_NETWORKS_SPARE_ACCESS_PORT must be a canonical Ethernet interface distinct from the trunk ports")
	}
	return trunks, access
}

func (f *networkPortsFixture) render(attachment resource_networks.NDFCAttachmentsValue, clearFreeform bool) string {
	model := networksDefinitionModel(f.fabric, f.name, f.vrf, "NetworkPortsFixture", true,
		map[string]resource_networks.NDFCAttachmentsValue{f.leaf: attachment})
	if !clearFreeform {
		return networksConfigForStep(f.t, &f.step, f.label, f.vrfModel, model)
	}
	f.step++
	var output *string
	helper.GetTFConfigWithSingleResource(fmt.Sprintf("%s_%d", f.t.Name(), f.step), map[string]string{
		"RscName": "network_prerequisite," + f.label, "UseProviderVariables": "true",
		"NetworksDependsOn": "nd_vrfs.network_prerequisite", "NetworkExplicitEmptyName": f.name, "NetworkExplicitEmptyField": "freeform_config",
	}, []interface{}{f.vrfModel, model}, &output)
	return *output
}

func (f *networkPortsFixture) run(steps ...resource.TestStep) {
	f.t.Helper()
	prerequisite := resource.TestStep{
		Config: networksPrerequisiteConfigForStep(f.t, &f.step, f.vrfModel),
		Check:  checkVRFAttachment(f.client, f.fabric, f.vrf, f.leaf, true, "", "deployed"),
	}
	resource.Test(f.t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(f.t, "networks")
			requireVRFsSwitchReady(f.t, f.client, f.fabric, f.leaf)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(f.client, f.fabric, f.name), checkVRFsAbsent(f.client, f.fabric, f.vrf),
		),
		Steps: append([]resource.TestStep{prerequisite}, steps...),
	})
}

type networkPortInterface struct {
	Port   string `json:"interfaceRange"`
	Mode   string `json:"mode"`
	Native *bool  `json:"nativeVlan"`
}

type networkPortAttachment struct {
	NetworkName string                                     `json:"networkName"`
	SwitchID    string                                     `json:"switchId"`
	Attach      *bool                                      `json:"attach"`
	Status      string                                     `json:"status"`
	Freeform    *string                                    `json:"extraConfig"`
	Interfaces  *[]networkPortInterface                    `json:"interfaces"`
	Instances   *resource_networks.NDFCInstanceValuesValue `json:"instanceValues"`
}

type networkPortsTrace struct {
	sync.Mutex
	active         bool
	regression     []string
	writes         []networkPortAttachment
	deploys        int
	failAt         map[int]bool
	lost           networkPortLossMode
	readFault      bool
	accessOverride string
	order          []string
}

type networkPortLossMode int

const (
	networkPortLossNone networkPortLossMode = iota
	networkPortLossApplied
	networkPortLossNotApplied
	networkPortLossBadReadback
	networkPortLossFailedReadback
	networkPortLossAcknowledgedNotApplied
)

type networkPortFaultResponseKey struct{}

func newNetworkPortsTrace(t *testing.T, cfg *helper.Config, name, leaf string) *networkPortsTrace {
	t.Helper()
	trace := &networkPortsTrace{}
	fabric := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric)
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		path, within := strings.CutPrefix(req.URL.EscapedPath(), fabric)
		if trace.active && within && req.Method == http.MethodGet && trace.accessOverride != "" &&
			path == "/switches/"+url.PathEscape(leaf)+"/interfaces/"+url.PathEscape(trace.accessOverride) {
			writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"configData": map[string]any{
				"mode": "access", "networkOS": map[string]any{"policy": map[string]string{"policyType": "accessHost"}},
			}})
			return true
		}
		if !trace.active || !within || req.Method == http.MethodGet {
			return false
		}
		if req.Method == http.MethodPost && path == "/networkAttachments/query" {
			trace.order = append(trace.order, "query")
			if trace.readFault {
				raw, err := readNetworkPortRequest(req)
				var scope struct {
					Names    []string `json:"networkNames"`
					Switches []string `json:"switchIds"`
				}
				if err == nil && json.Unmarshal(raw, &scope) == nil &&
					slices.Equal(scope.Names, []string{name}) && slices.Equal(scope.Switches, []string{leaf}) {
					trace.order = append(trace.order, "faulted exact query")
					switch trace.lost {
					case networkPortLossBadReadback:
						*req = *req.WithContext(context.WithValue(req.Context(), networkPortFaultResponseKey{}, networkPortLossBadReadback))
					case networkPortLossFailedReadback:
						writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"errorMessage": "synthetic exact port readback failure"})
						return true
					}
				}
			}
		}
		if req.Method == http.MethodPost && strings.HasSuffix(path, "/query") {
			return false
		}
		if req.Method != http.MethodPost || path != "/networkAttachments" && path != "/networkActions/deploy" && path != "/networkActions/preview" {
			trace.regression = append(trace.regression, req.Method+" "+path)
			return false
		}
		raw, err := readNetworkPortRequest(req)
		var body struct {
			Attachments []networkPortAttachment `json:"attachments"`
			Names       []string                `json:"networkNames"`
			Switches    []string                `json:"switchIds"`
		}
		if err != nil || json.Unmarshal(raw, &body) != nil {
			trace.regression = append(trace.regression, "malformed "+path)
			return false
		}
		if path == "/networkActions/deploy" || path == "/networkActions/preview" {
			if path == "/networkActions/deploy" {
				trace.deploys++
				trace.order = append(trace.order, "deploy")
			}
			if !slices.Equal(body.Names, []string{name}) || !slices.Equal(body.Switches, []string{leaf}) {
				trace.regression = append(trace.regression, "inexact Network deployment scope")
			}
			return false
		}
		if len(body.Attachments) != 1 || body.Attachments[0].NetworkName != name || body.Attachments[0].SwitchID != leaf {
			trace.regression = append(trace.regression, "inexact Network attachment write scope")
			return false
		}
		trace.writes = append(trace.writes, body.Attachments[0])
		trace.order = append(trace.order, fmt.Sprintf("write%d", len(trace.writes)))
		if len(trace.writes) == 2 {
			switch trace.lost {
			case networkPortLossAcknowledgedNotApplied:
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"results": []map[string]string{{
					"networkName": name, "switchId": leaf, "status": "success",
				}}})
				return true
			case networkPortLossApplied:
				*req = *req.WithContext(context.WithValue(req.Context(), networkPortFaultResponseKey{}, networkPortLossApplied))
			case networkPortLossNotApplied, networkPortLossBadReadback, networkPortLossFailedReadback:
				trace.readFault = true
				// With retries disabled, a 502 without forwarding provides
				// an ambiguous second write without replaying it to ND.
				writeVRFsProxyJSON(w, http.StatusBadGateway, map[string]string{"errorMessage": "synthetic lost port write"})
				return true
			}
		}
		if trace.failAt[len(trace.writes)] {
			writeVRFsProxyJSON(w, http.StatusMultiStatus, map[string]any{"results": []map[string]string{{
				"networkName": name, "switchId": leaf, "status": "failed",
				"message": fmt.Sprintf("synthetic port write %d refusal", len(trace.writes)),
			}}})
			return true
		}
		return false
	}, func(resp *http.Response) error {
		mode, _ := resp.Request.Context().Value(networkPortFaultResponseKey{}).(networkPortLossMode)
		switch mode {
		case networkPortLossApplied:
			if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusMultiStatus {
				return nil
			}
			replaceVRFsProxyResponse(resp, resp.StatusCode, []byte("synthetic undecodable port write response"))
		case networkPortLossBadReadback:
			if resp.StatusCode != http.StatusOK {
				return nil
			}
			return mutateVRFsProxyJSON(resp, func(value map[string]any) error {
				rows, ok := value["attachments"].([]any)
				if !ok || len(rows) != 1 {
					return fmt.Errorf("synthetic readback requires exactly one Network attachment row")
				}
				row, ok := rows[0].(map[string]any)
				if !ok || row["networkName"] != name || row["switchId"] != leaf {
					return fmt.Errorf("synthetic readback did not identify its exact target")
				}
				row["extraConfig"] = "! synthetic inconclusive port readback"
				return nil
			})
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.
	return trace
}

func readNetworkPortRequest(req *http.Request) ([]byte, error) {
	if req.Body == nil {
		return nil, fmt.Errorf("expected request body")
	}
	original := req.Body
	raw, err := io.ReadAll(original)
	_ = original.Close()
	req.Body = io.NopCloser(bytes.NewReader(raw))
	return raw, err
}

func (trace *networkPortsTrace) begin() {
	trace.arm(nil)()
}

func (trace *networkPortsTrace) arm(failAt map[int]bool) func() {
	return func() {
		trace.Lock()
		defer trace.Unlock()
		trace.active, trace.failAt = true, failAt
		trace.lost, trace.readFault = networkPortLossNone, false
		trace.accessOverride = ""
		trace.regression, trace.writes, trace.order = nil, nil, nil
		trace.deploys = 0
	}
}

func (trace *networkPortsTrace) armLoss(mode networkPortLossMode) func() {
	return func() {
		trace.begin()
		trace.Lock()
		defer trace.Unlock()
		trace.lost = mode
	}
}

func (trace *networkPortsTrace) finish(expected []networkPortAttachment, deploys int) error {
	trace.Lock()
	defer trace.Unlock()
	trace.active = false
	if len(trace.regression) != 0 || len(trace.writes) != len(expected) || trace.deploys != deploys {
		return fmt.Errorf("port mutation trace got writes=%d deploys=%d unexpected=%v, want writes=%d deploys=%d",
			len(trace.writes), trace.deploys, trace.regression, len(expected), deploys)
	}
	for i, want := range expected {
		got := trace.writes[i]
		wantAttached := want.Attach == nil || *want.Attach
		if got.Attach == nil || *got.Attach != wantAttached {
			return fmt.Errorf("Network attachment write %d did not set attach=%t", i+1, wantAttached)
		}
		if !wantAttached {
			if got.Interfaces != nil || got.Instances != nil || got.Freeform != nil {
				return fmt.Errorf("Network detach included attachment configuration")
			}
			continue
		}
		if err := matchNetworkPortAttachment(got, want, true); err != nil {
			return fmt.Errorf("Network attachment write %d: %w", i+1, err)
		}
	}
	if deploys != 0 && slices.Index(trace.order, "deploy") <= slices.Index(trace.order, fmt.Sprintf("write%d", len(expected))) {
		return fmt.Errorf("Network deployment preceded the final attachment write")
	}
	return nil
}

func matchNetworkPortAttachment(got, want networkPortAttachment, wire bool) error {
	if wire && got.Interfaces == nil {
		return fmt.Errorf("missing explicit interfaces in attachment write")
	}
	var gotPorts, wantPorts []networkPortInterface
	if got.Interfaces != nil {
		gotPorts = slices.Clone(*got.Interfaces)
	}
	if want.Interfaces != nil {
		wantPorts = slices.Clone(*want.Interfaces)
	}
	slices.SortFunc(gotPorts, func(a, b networkPortInterface) int { return strings.Compare(a.Port, b.Port) })
	slices.SortFunc(wantPorts, func(a, b networkPortInterface) int { return strings.Compare(a.Port, b.Port) })
	if !slices.EqualFunc(gotPorts, wantPorts, func(a, b networkPortInterface) bool {
		return a.Port == b.Port && a.Mode == b.Mode && reflect.DeepEqual(a.Native, b.Native)
	}) {
		return fmt.Errorf("port modes, expanded identities, or native VLAN flags differ")
	}
	if want.Freeform != nil && (got.Freeform == nil && *want.Freeform != "" || got.Freeform != nil && *got.Freeform != *want.Freeform) {
		return fmt.Errorf("freeform attachment value differs")
	}
	if wire && want.Freeform == nil && got.Freeform != nil {
		return fmt.Errorf("omitted freeform attachment value was included in the wire body")
	}
	var gotInstances, wantInstances resource_networks.NDFCInstanceValuesValue
	if want.Instances != nil {
		wantInstances = *want.Instances
	}
	if got.Instances != nil {
		gotInstances = *got.Instances
	}
	if !reflect.DeepEqual(gotInstances.SviEnabled, wantInstances.SviEnabled) ||
		!slices.Equal(sortedClone(gotInstances.RouteTargetImport), sortedClone(wantInstances.RouteTargetImport)) ||
		!slices.Equal(sortedClone(gotInstances.RouteTargetExport), sortedClone(wantInstances.RouteTargetExport)) {
		return fmt.Errorf("attachment instance values differ")
	}
	if wire && (len(wantInstances.RouteTargetImport) == 0 && gotInstances.RouteTargetImport != nil ||
		len(wantInstances.RouteTargetExport) == 0 && gotInstances.RouteTargetExport != nil) {
		return fmt.Errorf("empty route-target set must omit its wire key")
	}
	return nil
}

func sortedClone(values []string) []string {
	cloned := slices.Clone(values)
	slices.Sort(cloned)
	return cloned
}

func portsBody(ports []networkPortInterface, freeform string, instance resource_networks.NDFCInstanceValuesValue) networkPortAttachment {
	return networkPortAttachment{Interfaces: &ports, Freeform: &freeform, Instances: &instance}
}

func trunkPort(port string, native bool) networkPortInterface {
	return networkPortInterface{Port: port, Mode: "trunk", Native: &native}
}

func accessPort(port string) networkPortInterface {
	return networkPortInterface{Port: port, Mode: "access"}
}

func (f *networkPortsFixture) readRow() (networkPortAttachment, error) {
	ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
	defer cancel()
	payload, err := json.Marshal(map[string][]string{"networkNames": {f.name}, "switchIds": {f.leaf}})
	if err != nil {
		return networkPortAttachment{}, err
	}
	request := api.NewNetworkAPI(f.client, f.fabric).AttachmentQuery(0, 500)
	result, err := request.Post(payload, &ndapi.APIOptions{DisablePayloadLog: true, Context: ctx})
	if err != nil {
		return networkPortAttachment{}, err
	}
	var response struct {
		Rows []networkPortAttachment `json:"attachments"`
	}
	if err := json.Unmarshal([]byte(result.Raw), &response); err != nil || len(response.Rows) != 1 {
		return networkPortAttachment{}, fmt.Errorf("expected one exact Network attachment readback row for %s/%s", f.name, f.leaf)
	}
	row := response.Rows[0]
	if row.NetworkName != f.name || row.SwitchID != f.leaf || row.Attach == nil || !*row.Attach {
		return networkPortAttachment{}, fmt.Errorf("Network attachment readback did not match %s/%s", f.name, f.leaf)
	}
	return row, nil
}

type networkSparePortState struct {
	Mode, Policy string
	NativeVLAN   *int64
}

func (f *networkPortsFixture) readSparePort(name string) (networkSparePortState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
	defer cancel()
	request := api.NewInterfaceAPI(f.client, f.fabric)
	request.FabricName = url.PathEscape(f.fabric)
	request.SwitchId = url.PathEscape(f.leaf)
	request.InterfaceName = name
	request.Operation = api.OpInterfaceGetOne
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := request.Get(opts.Mods(nil)...)
	if err != nil {
		return networkSparePortState{}, err
	}
	var port struct {
		ConfigData struct {
			Mode      string `json:"mode"`
			NetworkOS struct {
				Policy struct {
					Type       string `json:"policyType"`
					NativeVLAN *int64 `json:"nativeVlan"`
				} `json:"policy"`
			} `json:"networkOS"`
		} `json:"configData"`
	}
	err = json.Unmarshal(response, &port)
	if err != nil || port.ConfigData.Mode == "" || port.ConfigData.NetworkOS.Policy.Type == "" {
		return networkSparePortState{}, fmt.Errorf("spare port %q mode or policy was absent", name)
	}
	policy := port.ConfigData.NetworkOS.Policy
	return networkSparePortState{Mode: port.ConfigData.Mode, Policy: policy.Type, NativeVLAN: policy.NativeVLAN}, nil
}

func (f *networkPortsFixture) trackSparePorts(trunks []string, access string) resource.TestCheckFunc {
	f.t.Helper()
	baseline := make(map[string]networkSparePortState, len(trunks)+1)
	track := func(name, mode, policy string) {
		state, err := f.readSparePort(name)
		if err != nil {
			f.t.Fatal(err)
		}
		if !strings.EqualFold(state.Mode, mode) || !strings.EqualFold(state.Policy, policy) {
			f.t.Fatalf("spare port %q must have mode %q and policy %q", name, mode, policy)
		}
		baseline[name] = state
	}
	for _, trunk := range trunks {
		track(trunk, "trunk", "trunk")
	}
	if access != "" {
		track(access, "access", "accessHost")
	}
	verify := func(name string) error {
		got, err := f.readSparePort(name)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(got, baseline[name]) {
			return fmt.Errorf("spare port %q did not return to its original mode, policy and native VLAN", name)
		}
		return nil
	}
	f.t.Cleanup(func() {
		for name := range baseline {
			if err := verify(name); err != nil {
				f.t.Error(err)
			}
		}
	})
	return func(_ *terraform.State) error {
		return verify(trunks[0])
	}
}

func (f *networkPortsFixture) checkState(state *terraform.State, expected resource_networks.NDFCAttachmentsValue) error {
	prefix := "networks." + f.name + ".attachments." + f.leaf
	for _, set := range []struct {
		name   string
		values []string
	}{
		{"switch_ports", expected.SwitchPorts}, {"access_ports", expected.AccessPorts}, {"native_vlan_ports", expected.NativeVlanPorts},
		{"route_target_import", expected.InstanceValues.RouteTargetImport}, {"route_target_export", expected.InstanceValues.RouteTargetExport},
	} {
		if set.values == nil {
			continue
		}
		if err := resource.TestCheckResourceAttr(f.address, prefix+"."+set.name+".#", strconv.Itoa(len(set.values)))(state); err != nil {
			return err
		}
		for _, value := range set.values {
			if err := resource.TestCheckTypeSetElemAttr(f.address, prefix+"."+set.name+".*", value)(state); err != nil {
				return err
			}
		}
	}
	if expected.InstanceValues.SviEnabled != nil {
		return resource.TestCheckResourceAttr(f.address, prefix+".svi_enabled", strconv.FormatBool(*expected.InstanceValues.SviEnabled))(state)
	}
	return nil
}

func (f *networkPortsFixture) checked(config string, trace bool, writes []networkPortAttachment, deploys int, row networkPortAttachment, stateValue resource_networks.NDFCAttachmentsValue) resource.TestStep {
	step := resource.TestStep{Config: config, Check: func(state *terraform.State) error {
		if trace {
			if err := f.trace.finish(writes, deploys); err != nil {
				return err
			}
		}
		actual, err := f.readRow()
		if err != nil {
			return err
		}
		if actual.Status != "deployed" {
			return fmt.Errorf("Network %q attachment is %q, expected deployed", f.name, actual.Status)
		}
		return errors.Join(matchNetworkPortAttachment(actual, row, false), f.checkState(state, stateValue),
			checkVRFAttachment(f.client, f.fabric, f.vrf, f.leaf, true, "", "deployed")(state))
	}}
	if trace {
		step.PreConfig = f.trace.begin
	}
	return step
}

func (f *networkPortsFixture) expectPlanError(config, message string, restoreConfig string) []resource.TestStep {
	return []resource.TestStep{
		{Config: config, PreConfig: f.trace.begin, PlanOnly: true, ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(message))},
		{Config: restoreConfig, PlanOnly: true, PreConfig: func() {
			if err := f.trace.finish(nil, 0); err != nil {
				f.t.Fatal(err)
			}
		}},
	}
}

func TestAccNetworksResourceAttachmentFieldClear(t *testing.T) {
	ports, _ := networkSparePorts(t, 1)
	f := newNetworkPortsFixture(t, "attachment_field_clear")
	f.trackSparePorts(ports[:1], "")
	const first, second = "! Original Network freeform", "! Revised Network freeform"
	p1 := ports[0]
	value := resource_networks.NDFCAttachmentsValue{SwitchPorts: []string{p1}, FreeformConfig: first}
	initial := f.render(value, false)
	row := func(text string) networkPortAttachment {
		return portsBody([]networkPortInterface{trunkPort(p1, false)}, text, value.InstanceValues)
	}
	updated := value
	updated.FreeformConfig = second
	cleared := updated
	cleared.FreeformConfig = ""
	omittedConfig, explicitConfig := f.render(cleared, false), f.render(cleared, true)
	freeformPath := tfjsonpath.New("networks").AtMapKey(f.name).AtMapKey("attachments").AtMapKey(f.leaf).AtMapKey("freeform_config")
	omittedWire := row("")
	omittedWire.Freeform = nil
	omitted := f.checked(omittedConfig, true, []networkPortAttachment{omittedWire}, 1, row(""), cleared)
	omitted.ConfigStateChecks = []statecheck.StateCheck{statecheck.ExpectKnownValue(f.address, freeformPath, knownvalue.Null())}
	explicit := f.checked(explicitConfig, true, []networkPortAttachment{row("")}, 1, row(""), cleared)
	explicit.ConfigStateChecks = []statecheck.StateCheck{statecheck.ExpectKnownValue(f.address, freeformPath, knownvalue.StringExact(""))}
	f.run(
		f.checked(initial, false, nil, 0, row(first), value),
		omitted,
		f.checked(f.render(updated, false), true, []networkPortAttachment{row(second)}, 1, row(second), updated),
		explicit,
	)
}

func TestAccNetworksResourceAttachmentInstanceValues(t *testing.T) {
	ports, _ := networkSparePorts(t, 1)
	f := newNetworkPortsFixture(t, "attachment_instance_values")
	f.trackSparePorts(ports[:1], "")
	const freeform = "! Network instance values"
	port := trunkPort(ports[0], false)
	initial := resource_networks.NDFCAttachmentsValue{
		SwitchPorts: []string{ports[0]}, FreeformConfig: freeform,
		InstanceValues: resource_networks.NDFCInstanceValuesValue{RouteTargetImport: []string{}, RouteTargetExport: []string{}},
	}
	set := initial
	set.InstanceValues = resource_networks.NDFCInstanceValuesValue{SviEnabled: boolPtr(false), RouteTargetImport: []string{"65000:411", "65000:412"}, RouteTargetExport: []string{"65000:421"}}
	dup := set
	dup.InstanceValues.RouteTargetImport = []string{"65000:412", "65000:411", "65000:411"}
	row := func(value resource_networks.NDFCAttachmentsValue) networkPortAttachment {
		return portsBody([]networkPortInterface{port}, freeform, value.InstanceValues)
	}
	detached := networksDefinitionModel(f.fabric, f.name, f.vrf, "NetworkPortsFixture", true, nil)
	detachedConfig := networksConfigForStep(t, &f.step, f.label, f.vrfModel, detached)
	setConfig := f.render(set, false)
	steps := []resource.TestStep{
		{Config: detachedConfig},
		f.checked(f.render(initial, false), true, []networkPortAttachment{row(initial)}, 1, row(initial), initial),
		f.checked(setConfig, true, []networkPortAttachment{row(set)}, 1, row(set), set),
		f.checked(f.render(dup, false), true, nil, 0, row(set), set),
	}
	for _, direction := range []string{"import", "export"} {
		field := "route_target_" + direction
		detail := fmt.Sprintf("Network %q attachment %q cannot clear %s in place. Nexus Dashboard retains the configured %s route targets. Keep %s configured with its current values, or remove the attachment if you intend to detach this Network from the switch.", f.name, f.leaf, field, direction, field)
		for _, form := range []string{"omitted", "null", "empty"} {
			bad := set
			var targets []string
			if form == "empty" {
				targets = []string{}
			}
			if direction == "import" {
				bad.InstanceValues.RouteTargetImport = targets
			} else {
				bad.InstanceValues.RouteTargetExport = targets
			}
			badConfig := f.render(bad, false)
			if form == "null" {
				resourceHeader := fmt.Sprintf("resource \"nd_networks\" %q {", f.label)
				start := strings.Index(badConfig, resourceHeader)
				if start < 0 {
					t.Fatal("could not identify the Network resource in the typed fixture")
				}
				anchor := fmt.Sprintf("        %q = {\n", f.leaf)
				networkConfig := badConfig[start:]
				if strings.Count(networkConfig, anchor) != 1 {
					t.Fatal("could not identify the exact attachment in the typed fixture")
				}
				badConfig = badConfig[:start] + strings.Replace(networkConfig, anchor, anchor+"          "+field+" = null\n", 1)
			}
			rejected := f.expectPlanError(badConfig, detail, setConfig)
			rejected[0].ExpectError = regexp.MustCompile(vrfsWrappedDiagnosticPattern("Cannot clear Network attachment route target") + `(?s:.*?)` + vrfsWrappedDiagnosticPattern(detail))
			restore := rejected[1].PreConfig
			rejected[1].PreConfig = func() {
				restore()
				remote, err := f.readRow()
				if err != nil {
					t.Fatal(err)
				}
				if err := matchNetworkPortAttachment(remote, row(set), false); err != nil {
					t.Fatalf("rejected route-target plan changed the retained attachment: %v", err)
				}
			}
			steps = append(steps, rejected...)
		}
	}
	withoutSVI := set
	withoutSVI.InstanceValues.SviEnabled = nil
	sviClear := f.checked(f.render(withoutSVI, false), true, []networkPortAttachment{row(withoutSVI)}, 1, row(withoutSVI), withoutSVI)
	sviPath := tfjsonpath.New("networks").AtMapKey(f.name).AtMapKey("attachments").AtMapKey(f.leaf).AtMapKey("svi_enabled")
	sviClear.ConfigStateChecks = []statecheck.StateCheck{statecheck.ExpectKnownValue(f.address, sviPath, knownvalue.Null())}
	explicitSVI := withoutSVI
	explicitSVI.InstanceValues.SviEnabled = boolPtr(true)
	setEnabled := f.checked(f.render(explicitSVI, false), true, []networkPortAttachment{row(explicitSVI)}, 1, row(explicitSVI), explicitSVI)
	setEnabled.ConfigStateChecks = []statecheck.StateCheck{statecheck.ExpectKnownValue(f.address, sviPath, knownvalue.Bool(true))}
	steps = append(steps, sviClear, setEnabled, sviClear, resource.TestStep{
		Config: detachedConfig, PreConfig: f.trace.begin,
		Check: resource.ComposeTestCheckFunc(
			func(_ *terraform.State) error {
				return f.trace.finish([]networkPortAttachment{{Attach: boolPtr(false)}}, 1)
			},
			checkNetworkAttachmentAbsentOrTerminal(f.client, f.fabric, f.name, f.leaf),
			checkVRFAttachment(f.client, f.fabric, f.vrf, f.leaf, true, "", "deployed"),
		),
	})
	f.run(steps...)
}

func TestAccNetworksResourceAttachmentInstanceValuesPortless(t *testing.T) {
	f := newNetworkPortsFixture(t, "attachment_instance_values_portless")
	portless := resource_networks.NDFCAttachmentsValue{}
	emptyTargets := portless
	emptyTargets.InstanceValues.RouteTargetImport = []string{}
	emptyTargets.InstanceValues.RouteTargetExport = []string{}
	valid := f.render(emptyTargets, false)
	definition := networksDefinitionModel(f.fabric, f.name, f.vrf, "NetworkPortsFixture", true, nil)
	definitionConfig := networksConfigForStep(t, &f.step, f.label, f.vrfModel, definition)
	row := portsBody(nil, "", emptyTargets.InstanceValues)
	steps := []resource.TestStep{
		{Config: definitionConfig},
		f.checked(valid, true, []networkPortAttachment{row}, 1, row, emptyTargets),
	}
	for _, instance := range []resource_networks.NDFCInstanceValuesValue{
		{SviEnabled: boolPtr(false)}, {RouteTargetImport: []string{"65000:411"}}, {RouteTargetExport: []string{"65000:421"}},
	} {
		for _, explicitEmpty := range []bool{false, true} {
			bad := portless
			bad.InstanceValues = instance
			if explicitEmpty {
				bad.SwitchPorts, bad.AccessPorts = []string{}, []string{}
			}
			steps = append(steps, f.expectPlanError(f.render(bad, false), "Attachment Instance Values Require Ports", valid)...)
		}
	}
	f.run(steps...)
}

func TestAccNetworksResourceAttachmentInstanceValuesPortlessRetain(t *testing.T) {
	trunks, _ := networkSparePorts(t, 1)
	f := newNetworkPortsFixture(t, "attachment_instance_values_portless_retain")
	f.trackSparePorts(trunks[:1], "")
	const freeform = "! Network portless preservation fixture"
	set := resource_networks.NDFCAttachmentsValue{SwitchPorts: []string{trunks[0]}, FreeformConfig: freeform}
	set.InstanceValues.SviEnabled = boolPtr(false)
	initialConfig := f.render(set, false)
	cleared := set
	cleared.SwitchPorts, cleared.AccessPorts = []string{}, []string{}
	invalid := f.render(cleared, false)
	cleared.InstanceValues = resource_networks.NDFCInstanceValuesValue{}
	configured := f.render(cleared, false)
	before := portsBody([]networkPortInterface{trunkPort(trunks[0], false)}, freeform, set.InstanceValues)
	after := portsBody(nil, freeform, cleared.InstanceValues)
	steps := []resource.TestStep{f.checked(initialConfig, false, nil, 0, before, set)}
	steps = append(steps, f.expectPlanError(invalid, "Attachment Instance Values Require Ports", initialConfig)...)
	steps = append(steps, f.checked(configured, true, []networkPortAttachment{after}, 1, after, cleared))
	f.run(steps...)
}

func TestAccNetworksResourceAttachmentPortSets(t *testing.T) {
	trunks, access := networkSparePorts(t, 2)
	f := newNetworkPortsFixture(t, "attachment_port_sets")
	checkFirstSpare := f.trackSparePorts(trunks[:2], access)
	p1, p2 := trunks[0], trunks[1]
	initial := resource_networks.NDFCAttachmentsValue{SwitchPorts: []string{p1, p2}, NativeVlanPorts: []string{p1}}
	if access != "" {
		initial.AccessPorts = []string{access}
	}
	initialConfig := f.render(initial, false)
	wire := func(trunks []networkPortInterface, includeAccess bool) networkPortAttachment {
		if includeAccess && access != "" {
			trunks = append(trunks, accessPort(access))
		}
		return portsBody(trunks, "", initial.InstanceValues)
	}
	before := wire([]networkPortInterface{trunkPort(p1, true), trunkPort(p2, false)}, true)
	nativeOff := initial
	nativeOff.NativeVlanPorts = []string{}
	nonNative := wire([]networkPortInterface{trunkPort(p1, false), trunkPort(p2, false)}, true)
	omitNative := initial
	omitNative.NativeVlanPorts = nil
	clear := wire(nil, false)
	steps := []resource.TestStep{
		f.checked(initialConfig, false, nil, 0, before, initial),
		f.checked(f.render(omitNative, false), true, []networkPortAttachment{nonNative}, 1, nonNative, omitNative),
		f.checked(initialConfig, true, []networkPortAttachment{before}, 1, before, initial),
		f.checked(f.render(nativeOff, false), true, []networkPortAttachment{nonNative}, 1, nonNative, nativeOff),
		f.checked(initialConfig, true, []networkPortAttachment{before}, 1, before, initial),
	}
	omitTrunks := initial
	omitTrunks.SwitchPorts, omitTrunks.NativeVlanPorts = nil, nil
	trunksCleared := wire(nil, true)
	trunkWrites := []networkPortAttachment{clear}
	if access != "" {
		trunkWrites = append(trunkWrites, trunksCleared)
	}
	trunkStep := f.checked(f.render(omitTrunks, false), true, trunkWrites, 1, trunksCleared, omitTrunks)
	attachmentPath := tfjsonpath.New("networks").AtMapKey(f.name).AtMapKey("attachments").AtMapKey(f.leaf)
	trunkStep.ConfigStateChecks = []statecheck.StateCheck{
		statecheck.ExpectKnownValue(f.address, attachmentPath.AtMapKey("switch_ports"), knownvalue.Null()),
		statecheck.ExpectKnownValue(f.address, attachmentPath.AtMapKey("native_vlan_ports"), knownvalue.Null()),
	}
	steps = append(steps, trunkStep, f.checked(initialConfig, true, []networkPortAttachment{before}, 1, before, initial))
	if access != "" {
		omitAccess := initial
		omitAccess.AccessPorts = nil
		withoutAccess := wire([]networkPortInterface{trunkPort(p1, true), trunkPort(p2, false)}, false)
		accessStep := f.checked(f.render(omitAccess, false), true, []networkPortAttachment{clear, withoutAccess}, 1, withoutAccess, omitAccess)
		accessStep.ConfigStateChecks = []statecheck.StateCheck{
			statecheck.ExpectKnownValue(f.address, attachmentPath.AtMapKey("access_ports"), knownvalue.Null()),
		}
		steps = append(steps, accessStep, f.checked(initialConfig, true, []networkPortAttachment{before}, 1, before, initial))
	}
	invalidSubset := initial
	invalidSubset.SwitchPorts = []string{p2}
	steps = append(steps, f.expectPlanError(f.render(invalidSubset, false), "Invalid Network Native VLAN Ports", initialConfig)...)
	omitDropped := invalidSubset
	omitDropped.NativeVlanPorts = nil
	effectiveDropped := omitDropped
	effectiveDropped.NativeVlanPorts = []string{}
	withoutP1 := wire([]networkPortInterface{trunkPort(p2, false)}, true)
	dropped := f.checked(f.render(omitDropped, false), true, []networkPortAttachment{clear, withoutP1}, 1, withoutP1, effectiveDropped)
	dropped.Check = resource.ComposeTestCheckFunc(dropped.Check, checkFirstSpare)
	steps = append(steps, dropped)
	if access != "" {
		accessOnly := initial
		accessOnly.SwitchPorts, accessOnly.NativeVlanPorts = []string{}, []string{}
		withoutTrunks := wire(nil, true)
		steps = append(steps,
			f.checked(f.render(accessOnly, false), true, []networkPortAttachment{clear, withoutTrunks}, 1, withoutTrunks, accessOnly),
			f.checked(initialConfig, true, []networkPortAttachment{before}, 1, before, initial),
		)
		trunksOnly := initial
		trunksOnly.AccessPorts = []string{}
		withoutAccess := wire([]networkPortInterface{trunkPort(p1, true), trunkPort(p2, false)}, false)
		steps = append(steps, f.checked(f.render(trunksOnly, false), true, []networkPortAttachment{clear, withoutAccess}, 1, withoutAccess, trunksOnly))
	}
	empty := initial
	empty.SwitchPorts, empty.AccessPorts, empty.NativeVlanPorts = []string{}, []string{}, []string{}
	steps = append(steps, f.checked(f.render(empty, false), true, []networkPortAttachment{clear}, 1, clear, empty))
	f.run(steps...)
}

func TestAccNetworksResourceAttachmentPortForms(t *testing.T) {
	trunks, access := networkSparePorts(t, 2)
	p1, p2 := trunks[0], trunks[1]
	base1, last1, _ := strings.Cut(p1, "/")
	base2, last2, _ := strings.Cut(p2, "/")
	n1, _ := strconv.Atoi(last1)
	n2, _ := strconv.Atoi(last2)
	if base1 != base2 || n2 != n1+1 {
		t.Skip("AttachmentPortForms requires two adjacent designated trunk ports, in ascending order")
	}
	f := newNetworkPortsFixture(t, "attachment_port_forms")
	f.trackSparePorts(trunks[:2], access)
	longRange := p1 + "-" + last2
	shortP2 := "eth" + strings.TrimPrefix(p2, "Ethernet")
	initial := resource_networks.NDFCAttachmentsValue{SwitchPorts: []string{p1, shortP2}, NativeVlanPorts: []string{p1}}
	portList := []networkPortInterface{trunkPort(p1, true), trunkPort(p2, false)}
	if access != "" {
		initial.AccessPorts = []string{access}
		portList = append(portList, accessPort(access))
	}
	row := portsBody(portList, "", initial.InstanceValues)
	initialConfig := f.render(initial, false)
	full := initial
	full.SwitchPorts = []string{longRange}
	lower := full
	lower.SwitchPorts = []string{strings.ToLower(longRange)}
	reordered := initial
	reordered.SwitchPorts = []string{shortP2, p1, p1}
	steps := []resource.TestStep{
		f.checked(initialConfig, false, nil, 0, row, initial),
		f.checked(f.render(reordered, false), true, nil, 0, row, initial),
		f.checked(f.render(full, false), true, nil, 0, row, full),
		f.checked(f.render(lower, false), true, nil, 0, row, lower),
	}
	for _, port := range []string{"Port-channel1", p2 + "-" + last1, "eth" + strings.TrimPrefix(longRange, "Ethernet")} {
		bad := initial
		bad.SwitchPorts = []string{port}
		bad.NativeVlanPorts = nil
		steps = append(steps, f.expectPlanError(f.render(bad, false), "Invalid Ethernet Port", f.render(lower, false))...)
	}
	overlap := lower
	overlap.AccessPorts = []string{p2}
	steps = append(steps, f.expectPlanError(f.render(overlap, false), "Overlapping Network Attachment Ports", f.render(lower, false))...)
	withinSet := lower
	withinSet.SwitchPorts = []string{longRange, shortP2}
	steps = append(steps, f.expectPlanError(f.render(withinSet, false), "Overlapping Network Attachment Ports", f.render(lower, false))...)
	f.run(steps...)
}

func TestAccNetworksResourceClearThenWriteFailure(t *testing.T) {
	testAccNetworksClearThenWriteFault(t, false)
}

func TestAccNetworksResourceClearThenWriteRestoreFailure(t *testing.T) {
	testAccNetworksClearThenWriteFault(t, true)
}

func TestAccNetworksResourceAttachmentPortSetsSetMove(t *testing.T) {
	trunks, _ := networkSparePorts(t, 2)
	f := newNetworkPortsFixture(t, "attachment_port_set_move")
	f.trackSparePorts(trunks[:2], "")
	const freeform = "! Network port mode move fixture"
	p1, p2 := trunks[0], trunks[1]
	initial := resource_networks.NDFCAttachmentsValue{SwitchPorts: []string{p1, p2}, FreeformConfig: freeform}
	desired := initial
	desired.SwitchPorts, desired.AccessPorts = []string{p1}, []string{p2}
	before := portsBody([]networkPortInterface{trunkPort(p1, false), trunkPort(p2, false)}, freeform, initial.InstanceValues)
	after := portsBody([]networkPortInterface{trunkPort(p1, false), accessPort(p2)}, freeform, desired.InstanceValues)
	cleared := portsBody(nil, freeform, desired.InstanceValues)
	initialConfig, desiredConfig := f.render(initial, false), f.render(desired, false)
	attachmentPath := tfjsonpath.New("networks").AtMapKey(f.name).AtMapKey("attachments").AtMapKey(f.leaf)
	f.run(
		f.checked(initialConfig, false, nil, 0, before, initial),
		resource.TestStep{
			Config: desiredConfig,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(func() {
				f.trace.arm(map[int]bool{2: true})()
				f.trace.Lock()
				defer f.trace.Unlock()
				f.trace.accessOverride = p2
			})}},
			ExpectError: regexp.MustCompile("synthetic port write 2 refusal"),
		},
		resource.TestStep{
			Config: desiredConfig, PlanOnly: true, ExpectNonEmptyPlan: true,
			PreConfig: func() {
				if err := f.trace.finish([]networkPortAttachment{cleared, after, before}, 0); err != nil {
					t.Fatal(err)
				}
				row, err := f.readRow()
				if err != nil {
					t.Fatal(err)
				}
				if err := matchNetworkPortAttachment(row, before, false); err != nil {
					t.Fatal(err)
				}
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(f.address, plancheck.ResourceActionUpdate),
				plancheck.ExpectKnownValue(f.address, attachmentPath.AtMapKey("switch_ports"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(p1)})),
				plancheck.ExpectKnownValue(f.address, attachmentPath.AtMapKey("access_ports"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(p2)})),
			}},
		},
	)
}

func testAccNetworksClearThenWriteFault(t *testing.T, rejectRestore bool) {
	t.Helper()
	trunks, _ := networkSparePorts(t, 2)
	f := newNetworkPortsFixture(t, "attachment_clear_then_write")
	f.trackSparePorts(trunks[:2], "")
	const freeform = "! Network clear-then-write fixture"
	p1, p2 := trunks[0], trunks[1]
	initial := resource_networks.NDFCAttachmentsValue{SwitchPorts: []string{p1, p2}, FreeformConfig: freeform}
	desired := initial
	desired.SwitchPorts = []string{p2}
	before := portsBody([]networkPortInterface{trunkPort(p1, false), trunkPort(p2, false)}, freeform, initial.InstanceValues)
	after := portsBody([]networkPortInterface{trunkPort(p2, false)}, freeform, desired.InstanceValues)
	cleared := portsBody(nil, freeform, desired.InstanceValues)
	initialConfig, desiredConfig := f.render(initial, false), f.render(desired, false)
	faults := map[int]bool{2: true}
	expectError := "synthetic port write 2 refusal"
	afterFailure := before
	if rejectRestore {
		faults[3] = true
		expectError += `[\s\S]*synthetic\s+port\s+write\s+3\s+refusal`
		afterFailure = cleared
	}
	f.run(
		f.checked(initialConfig, false, nil, 0, before, initial),
		resource.TestStep{
			Config:           desiredConfig,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(f.trace.arm(faults))}},
			ExpectError:      regexp.MustCompile(expectError),
		},
		resource.TestStep{Config: desiredConfig, PlanOnly: true, ExpectNonEmptyPlan: true, PreConfig: func() {
			if err := f.trace.finish([]networkPortAttachment{cleared, after, before}, 0); err != nil {
				t.Fatal(err)
			}
			row, err := f.readRow()
			if err != nil {
				t.Fatal(err)
			}
			if err := matchNetworkPortAttachment(row, afterFailure, false); err != nil {
				t.Fatal(err)
			}
			if row.Status != "pending" {
				t.Fatalf("expected a pending attachment after failed update and no deployment, got %q", row.Status)
			}
		}},
		f.checked(desiredConfig, false, nil, 0, after, desired),
	)
}

func TestAccNetworksResourceClearThenWriteLostApplied(t *testing.T) {
	testAccNetworksClearThenWriteLost(t, networkPortLossApplied)
}

func TestAccNetworksResourceClearThenWriteLostNotApplied(t *testing.T) {
	testAccNetworksClearThenWriteLost(t, networkPortLossNotApplied)
}

func TestAccNetworksResourceClearThenWriteAcknowledgedWithoutApply(t *testing.T) {
	testAccNetworksClearThenWriteLost(t, networkPortLossAcknowledgedNotApplied)
}

func TestAccNetworksResourceClearThenWriteAcknowledgedReadback(t *testing.T) {
	trunks, _ := networkSparePorts(t, 2)
	f := newNetworkPortsFixture(t, "attachment_clear_then_write_readback")
	f.trackSparePorts(trunks[:2], "")
	p1, p2 := trunks[0], trunks[1]
	initialSVI, desiredSVI := false, true
	initial := resource_networks.NDFCAttachmentsValue{
		SwitchPorts: []string{p1, p2}, FreeformConfig: "! Network clear baseline",
		InstanceValues: resource_networks.NDFCInstanceValuesValue{SviEnabled: &initialSVI},
	}
	desired := initial
	desired.SwitchPorts = []string{p2}
	desired.FreeformConfig = "! Network clear desired"
	desired.InstanceValues = resource_networks.NDFCInstanceValuesValue{SviEnabled: &desiredSVI}
	before := portsBody([]networkPortInterface{trunkPort(p1, false), trunkPort(p2, false)}, initial.FreeformConfig, initial.InstanceValues)
	cleared := portsBody(nil, desired.FreeformConfig, desired.InstanceValues)
	after := portsBody([]networkPortInterface{trunkPort(p2, false)}, desired.FreeformConfig, desired.InstanceValues)
	initialConfig, desiredConfig := f.render(initial, false), f.render(desired, false)
	step := f.checked(desiredConfig, true, []networkPortAttachment{cleared, after}, 1, after, desired)
	step.ConfigPlanChecks = resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(f.trace.begin)}}
	step.Check = resource.ComposeTestCheckFunc(step.Check, func(_ *terraform.State) error {
		return f.trace.requireReadbackBefore("deploy", false)
	})
	f.run(
		f.checked(initialConfig, false, nil, 0, before, initial),
		step,
	)
}

func TestAccNetworksResourceClearThenWriteLostInconclusiveBadReadback(t *testing.T) {
	testAccNetworksClearThenWriteLost(t, networkPortLossBadReadback)
}

func TestAccNetworksResourceClearThenWriteLostInconclusiveFailedReadback(t *testing.T) {
	testAccNetworksClearThenWriteLost(t, networkPortLossFailedReadback)
}

func testAccNetworksClearThenWriteLost(t *testing.T, mode networkPortLossMode) {
	t.Helper()
	t.Setenv("ND_MAX_RETRIES", "0")
	trunks, _ := networkSparePorts(t, 2)
	f := newNetworkPortsFixture(t, "attachment_clear_then_write_lost")
	f.trackSparePorts(trunks[:2], "")
	const freeform = "! Network lost response fixture"
	p1, p2 := trunks[0], trunks[1]
	initial := resource_networks.NDFCAttachmentsValue{SwitchPorts: []string{p1, p2}, FreeformConfig: freeform}
	desired := initial
	desired.SwitchPorts = []string{p2}
	if mode == networkPortLossNotApplied {
		sviEnabled := true
		desired.FreeformConfig = "! Network lost-not-applied desired"
		desired.InstanceValues.SviEnabled = &sviEnabled
	}
	before := portsBody([]networkPortInterface{trunkPort(p1, false), trunkPort(p2, false)}, freeform, initial.InstanceValues)
	after := portsBody([]networkPortInterface{trunkPort(p2, false)}, desired.FreeformConfig, desired.InstanceValues)
	cleared := portsBody(nil, desired.FreeformConfig, desired.InstanceValues)
	initialConfig, desiredConfig := f.render(initial, false), f.render(desired, false)
	prior := f.checked(initialConfig, false, nil, 0, before, initial)
	arm := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(f.trace.armLoss(mode))}}
	if mode == networkPortLossApplied {
		applied := f.checked(desiredConfig, true, []networkPortAttachment{cleared, after}, 1, after, desired)
		applied.PreConfig = nil
		applied.ConfigPlanChecks = arm
		applied.Check = resource.ComposeTestCheckFunc(applied.Check, func(_ *terraform.State) error {
			return f.trace.requireReadbackBefore("deploy", false)
		})
		f.run(prior, applied)
		return
	}
	wantError := "Network attachment request failed: HTTP Request failed: StatusCode 502"
	afterFailure := before
	writes := []networkPortAttachment{cleared, after, before}
	switch mode {
	case networkPortLossAcknowledgedNotApplied:
		wantError = "clear-then-write acknowledged but exact readback remained cleared"
	case networkPortLossBadReadback:
		wantError = "clear-then-write outcome is inconclusive"
		afterFailure = cleared
		writes = writes[:2]
	case networkPortLossFailedReadback:
		wantError = "clear-then-write outcome could not be observed"
		afterFailure = cleared
		writes = writes[:2]
	}
	failed := resource.TestStep{Config: desiredConfig, ConfigPlanChecks: arm, ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(wantError))}
	checkPending := resource.TestStep{Config: desiredConfig, PlanOnly: true, ExpectNonEmptyPlan: true, PreConfig: func() {
		if err := f.trace.finish(writes, 0); err != nil {
			t.Fatal(err)
		}
		if err := f.trace.requireReadbackBefore("write3", mode != networkPortLossNotApplied && mode != networkPortLossAcknowledgedNotApplied); err != nil {
			t.Fatal(err)
		}
		row, err := f.readRow()
		if err != nil {
			t.Fatal(err)
		}
		if row.Status != "pending" {
			t.Fatalf("undelivered port update left attachment %q, expected pending", row.Status)
		}
		if err := matchNetworkPortAttachment(row, afterFailure, false); err != nil {
			t.Fatal(err)
		}
	}}
	recovery := []networkPortAttachment{cleared, after}
	if mode != networkPortLossNotApplied && mode != networkPortLossAcknowledgedNotApplied {
		recovery = []networkPortAttachment{after}
	}
	f.run(prior, failed, checkPending, f.checked(desiredConfig, true, recovery, 1, after, desired))
}

func (trace *networkPortsTrace) requireReadbackBefore(next string, fault bool) error {
	trace.Lock()
	defer trace.Unlock()
	failedWrite := slices.Index(trace.order, "write2")
	if failedWrite < 0 {
		return fmt.Errorf("trace did not capture the lost second write")
	}
	afterLoss := trace.order[failedWrite+1:]
	query := slices.Index(afterLoss, "query")
	if fault {
		query = slices.Index(afterLoss, "faulted exact query")
	}
	boundary := slices.Index(afterLoss, next)
	if query < 0 || boundary >= 0 && query >= boundary {
		return fmt.Errorf("trace did not establish readback after the loss and before %s", next)
	}
	return nil
}

func TestAccNetworksResourceAttachedVrfCheckAfterCleanup(t *testing.T) {
	testAccNetworksResourceAttachedVrfCheckAfterCleanup(t, false)
}

func TestAccNetworksResourceAttachedVrfCheckAfterCleanupForeignFabric(t *testing.T) {
	testAccNetworksResourceAttachedVrfCheckAfterCleanup(t, true)
}

func testAccNetworksResourceAttachedVrfCheckAfterCleanup(t *testing.T, foreignFabric bool) {
	t.Helper()
	cfg, client, leafA := vrfsLifecycleSetup(t)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || cfg.ND.Switches[1] == leafA {
		t.Skip("nd.switches must provide two distinct independent leaf serials")
	}
	leafB := cfg.ND.Switches[1]
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_PC_VRF_" + suffix
	x, y, z := "TF_ACC_NET_PC_X_"+suffix, "TF_ACC_NET_PC_Y_"+suffix, "TF_ACC_NET_PC_Z_"+suffix
	foreignFabricName := "TF_ACC_NET_PC_FOREIGN_" + suffix
	recheckedRow := map[string]any{"vrfName": vrfName, "switchId": leafA, "attach": false, "status": "notApplicable"}
	expectedRecheckError := fmt.Sprintf("Network %q requires VRF %q to remain attached on switch %q after cleanup", y, vrfName, leafA)
	if foreignFabric {
		recheckedRow["attach"], recheckedRow["status"] = true, "deployed"
		recheckedRow["switchFabricName"] = foreignFabricName
		expectedRecheckError = fmt.Sprintf("VRF %q attachment on switch %q returned switch fabric %q, expected %q", vrfName, leafA, foreignFabricName, fabric)
	}
	const label = "post_cleanup_prerequisite"
	const address = "nd_networks." + label
	const vrfAddress = "nd_vrfs.network_prerequisite"
	vrfValues := vrfsLifecycleValue("Network post-cleanup prerequisite", leafA, "", true)
	vrfValues.AttachList[leafB] = resource_vrfs.NDFCAttachListValue{}
	var vrf *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&vrf, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{vrfName: vrfValues})
	value := func(name string, leaves ...string) resource_networks.NDFCNetworksValue {
		attachments := make(map[string]resource_networks.NDFCAttachmentsValue, len(leaves))
		for _, leaf := range leaves {
			attachments[leaf] = resource_networks.NDFCAttachmentsValue{}
		}
		return resource_networks.NDFCNetworksValue{VrfName: vrfName, DisplayName: name, NetworkMode: "layer3", Deploy: true, Attachments: attachments}
	}
	var initial, desired *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&initial, fabric, false, map[string]resource_networks.NDFCNetworksValue{x: value(x, leafA), y: value(y), z: value(z)})
	helper.GenerateNetworksObject(&desired, fabric, false, map[string]resource_networks.NDFCNetworksValue{x: value(x), y: value(y, leafA, leafB)})
	var stepCount int
	vrfConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	initialConfig := networksConfigForStep(t, &stepCount, label, vrf, initial)
	desiredConfig := networksConfigForStep(t, &stepCount, label, vrf, desired)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	type cleanupObservation struct{}
	var trace struct {
		sync.Mutex
		active, cleanupSubmitted, cleanupTerminal bool
		writes, followUpVRFQueries                []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint, inside := strings.CutPrefix(req.URL.EscapedPath(), fabricPath+"/")
		if !trace.active || !inside || req.Method == http.MethodGet {
			return false
		}
		if req.Method != http.MethodPost {
			trace.writes = append(trace.writes, req.Method+" "+endpoint)
			return false
		}
		raw, err := readNetworkPortRequest(req)
		var body struct {
			Names       []string `json:"networkNames"`
			VRFs        []string `json:"vrfNames"`
			Switches    []string `json:"switchIds"`
			Attachments []struct {
				Name   string `json:"networkName"`
				Switch string `json:"switchId"`
				Attach *bool  `json:"attach"`
			} `json:"attachments"`
		}
		if err != nil || json.Unmarshal(raw, &body) != nil {
			trace.writes = append(trace.writes, "malformed "+endpoint)
			return false
		}
		exactX := slices.Equal(body.Names, []string{x}) && slices.Equal(body.Switches, []string{leafA})
		switch endpoint {
		case "networkAttachments":
			if len(body.Attachments) == 1 {
				pair := body.Attachments[0]
				if pair.Name == x && pair.Switch == leafA && pair.Attach != nil && !*pair.Attach {
					trace.writes = append(trace.writes, "detach X")
					return false
				}
			}
		case "networkActions/deploy":
			if exactX {
				trace.cleanupSubmitted = true
				trace.writes = append(trace.writes, "cleanup X")
				return false
			}
		case "networkActions/preview":
			if trace.cleanupSubmitted && exactX {
				trace.writes = append(trace.writes, "preview X")
				return false
			}
		case "networkAttachments/query":
			if trace.cleanupSubmitted && exactX {
				*req = *req.WithContext(context.WithValue(req.Context(), cleanupObservation{}, true))
			}
			return false
		case "vrfAttachments/query":
			if !trace.cleanupTerminal {
				return false
			}
			trace.followUpVRFQueries = append(trace.followUpVRFQueries, fmt.Sprintf("%v/%v", body.VRFs, body.Switches))
			if slices.Equal(body.VRFs, []string{vrfName}) && slices.Equal(body.Switches, []string{leafA}) {
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
					"attachments": []map[string]any{recheckedRow},
					"meta":        map[string]any{"counts": map[string]int{"total": 1, "remaining": 0}},
				})
				return true
			}
			return false
		}
		trace.writes = append(trace.writes, "unexpected "+endpoint)
		return false
	}, func(resp *http.Response) error {
		if resp.Request.Context().Value(cleanupObservation{}) != true || resp.StatusCode != http.StatusOK {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(data map[string]any) error {
			rows, ok := data["attachments"].([]any)
			if !ok || len(rows) > 1 {
				return fmt.Errorf("cleanup did not return the exact Network attachment scope")
			}
			if len(rows) == 1 {
				row, ok := rows[0].(map[string]any)
				if !ok || row["networkName"] != x || row["switchId"] != leafA || row["attach"] != false || row["status"] != "notApplicable" {
					return nil
				}
			}
			trace.Lock()
			defer trace.Unlock()
			trace.cleanupTerminal = true
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	vrfNoop := plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionNoop)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leafA, leafB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, x, y, z), checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{Config: vrfConfig},
			{Config: initialConfig, Check: checkNetworkAttachment(client, fabric, x, leafA, true, "deployed")},
			{
				Config: desiredConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfNoop, vrfsPlanCheckFunc(func() {
					trace.Lock()
					defer trace.Unlock()
					trace.active = true
				})}},
				ExpectError: regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern("post-cleanup VRF recheck failed before further Network mutation") + `.*` +
					vrfsWrappedDiagnosticPattern(expectedRecheckError)),
			},
			{
				Config: desiredConfig, PreConfig: func() {
					trace.Lock()
					trace.active = false
					wantQuery := fmt.Sprintf("[%s]/[%s]", vrfName, leafA)
					matches := trace.cleanupTerminal && slices.Equal(trace.writes, []string{"detach X", "cleanup X", "preview X"}) &&
						slices.Equal(trace.followUpVRFQueries, []string{wantQuery})
					writes, queries := slices.Clone(trace.writes), slices.Clone(trace.followUpVRFQueries)
					trace.Unlock()
					if !matches {
						t.Fatalf("expected exact one-leaf prerequisite recheck after cleanup with no later writes, got %v and %v", writes, queries)
					}
					if _, err := readNetworkDefinitionForTest(client, fabric, z); err != nil {
						t.Fatal(err)
					}
					checks := resource.ComposeTestCheckFunc(checkNetworkAttachmentAbsentOrTerminal(client, fabric, x, leafA),
						checkNetworkAttachmentAbsentOrTerminal(client, fabric, y, leafA), checkNetworkAttachmentAbsentOrTerminal(client, fabric, y, leafB))
					if err := checks(nil); err != nil {
						t.Fatal(err)
					}
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{vrfNoop}},
				Check: resource.ComposeTestCheckFunc(checkNetworkDefinitionMembership(client, address, desired), checkNetworksAbsent(client, fabric, z),
					checkNetworkAttachment(client, fabric, y, leafA, true, "deployed"), checkNetworkAttachment(client, fabric, y, leafB, true, "deployed"),
					checkVRFAttachment(client, fabric, vrfName, leafA, true, "", "deployed"), checkVRFAttachment(client, fabric, vrfName, leafB, true, "", "deployed")),
			},
			{Config: desiredConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourcePrerequisiteReadFailure(t *testing.T) {
	testAccNetworksResourcePrerequisiteReadFailure(t, "unauthorized", "lookup failed")
}

func TestAccNetworksResourcePrerequisiteReadFailureForbidden(t *testing.T) {
	testAccNetworksResourcePrerequisiteReadFailure(t, "forbidden", "lookup failed")
}

func TestAccNetworksResourcePrerequisiteReadFailureTransient(t *testing.T) {
	testAccNetworksResourcePrerequisiteReadFailure(t, "transient", "prerequisite attachment query failed")
}

func TestAccNetworksResourcePrerequisiteReadFailureMalformedDefinition(t *testing.T) {
	testAccNetworksResourcePrerequisiteReadFailure(t, "malformed", "response was malformed")
}

func TestAccNetworksResourcePrerequisiteReadFailurePagination(t *testing.T) {
	testAccNetworksResourcePrerequisiteReadFailure(t, "pagination", "prerequisite attachment counts did not match returned rows")
}

func TestAccNetworksResourcePrerequisiteReadFailureUnexpectedSwitch(t *testing.T) {
	testAccNetworksResourcePrerequisiteReadFailure(t, "unexpected-switch", "prerequisite attachment query returned unexpected switch")
}

func TestAccNetworksResourcePrerequisitePreflightWrongFabric(t *testing.T) {
	testAccNetworksResourcePrerequisiteReadFailure(t, "wrong-fabric", "resolved to a different fabric or case-variant")
}

func TestAccNetworksResourcePrerequisitePreflightWrongCase(t *testing.T) {
	testAccNetworksResourcePrerequisiteReadFailure(t, "wrong-case", "resolved to a different fabric or case-variant")
}

func testAccNetworksResourcePrerequisiteReadFailure(t *testing.T, fault, wantDiagnostic string) {
	t.Helper()
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, leaf := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	name, vrfName := "TF_ACC_NET_PRECHECK_"+suffix, "TF_ACC_NET_PRECHECK_VRF_"+suffix
	const label = "prerequisite_read_failure"
	const display = "PrerequisiteReadFailure"
	const address = "nd_networks." + label
	prerequisite := vrfsAttachmentModel(fabric, vrfName, leaf, true, "", false, true)
	var stepCount int
	vrfOnly := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	initial := networksDefinitionModel(fabric, name, vrfName, display, false, nil)
	target := networksDefinitionModel(fabric, name, vrfName, display, false, map[string]resource_networks.NDFCAttachmentsValue{leaf: {}})
	initialConfig := networksConfigForStep(t, &stepCount, label, prerequisite, initial)
	targetConfig := networksConfigForStep(t, &stepCount, label, prerequisite, target)

	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	var armed atomic.Bool
	var faultsApplied, writes atomic.Int64
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if !armed.Load() || !strings.HasPrefix(path, fabricPath+"/") {
			return false
		}
		if req.Method == http.MethodGet && path == fabricPath+"/vrfs/"+url.PathEscape(vrfName) {
			switch fault {
			case "unauthorized":
				writeVRFsProxyJSON(w, http.StatusUnauthorized, map[string]string{"message": "fixture prerequisite authentication failure"})
			case "forbidden":
				writeVRFsProxyJSON(w, http.StatusForbidden, map[string]string{"message": "fixture prerequisite authorization failure"})
			case "malformed":
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"vrfName": true})
			case "wrong-fabric":
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"vrfName": vrfName, "fabricName": "FOREIGN_" + suffix})
			case "wrong-case":
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"vrfName": strings.ToLower(vrfName), "fabricName": fabric})
			default:
				return false
			}
			faultsApplied.Add(1)
			return true
		}
		if req.Method == http.MethodPost && path == fabricPath+"/vrfAttachments/query" {
			raw, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(raw))
			var scope struct {
				Names    []string `json:"vrfNames"`
				Switches []string `json:"switchIds"`
			}
			if err != nil || json.Unmarshal(raw, &scope) != nil || !slices.Equal(scope.Names, []string{vrfName}) || !slices.Equal(scope.Switches, []string{leaf}) {
				return false
			}
			switch fault {
			case "transient":
				writeVRFsProxyJSON(w, http.StatusServiceUnavailable, map[string]string{"message": "fixture prerequisite service unavailable"})
			case "pagination":
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
					"attachments": []any{},
					"meta":        map[string]any{"counts": map[string]int{"total": 2, "remaining": 1}},
				})
			case "unexpected-switch":
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
					"attachments": []map[string]any{
						{"vrfName": vrfName, "switchId": leaf, "attach": true, "status": "deployed"},
						{"vrfName": vrfName, "switchId": "UNREQUESTED_" + suffix, "attach": true, "status": "deployed"},
					},
					"meta": map[string]any{"counts": map[string]int{"total": 2, "remaining": 0}},
				})
			default:
				return false
			}
			faultsApplied.Add(1)
			return true
		}
		if req.Method == http.MethodPut || req.Method == http.MethodDelete || req.Method == http.MethodPost && !strings.HasSuffix(path, "/query") {
			writes.Add(1)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback fixture certificate.
	checkBefore := resource.ComposeTestCheckFunc(
		checkNetworkDefinition(client, fabric, name, vrfName, display, address, true),
		checkNetworkAttachmentAbsentOrTerminal(client, fabric, name, leaf),
		checkVRFAttachment(client, fabric, vrfName, leaf, true, "", "deployed"),
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks"); requireVRFsSwitchReady(t, client, fabric, leaf) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, name), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: vrfOnly},
			{Config: initialConfig, Check: checkBefore},
			{
				Config: targetConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					vrfsPlanCheckFunc(func() { armed.Store(true) }),
				}},
				ExpectError: regexp.MustCompile(`(?s)` + regexp.QuoteMeta(vrfName) + `.*` + vrfsWrappedDiagnosticPattern(wantDiagnostic)),
			},
			{Config: initialConfig, PreConfig: func() {
				armed.Store(false)
				if faultsApplied.Load() == 0 || writes.Load() != 0 {
					t.Fatalf("prerequisite fault was not isolated before all writes: reads=%d writes=%d", faultsApplied.Load(), writes.Load())
				}
				if err := checkNetworkAttachmentAbsentOrTerminal(client, fabric, name, leaf)(nil); err != nil {
					t.Fatal(err)
				}
			}, Check: checkBefore},
			{Config: targetConfig, Check: checkNetworkAttachment(client, fabric, name, leaf, true, "pending")},
			{Config: targetConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceVrfAttachmentRemovalOrdering(t *testing.T) {
	const label = "vrf_attachment_removal_ordering"
	const networkAddress = "nd_networks." + label
	const vrfAddress = "nd_vrfs.network_prerequisite"
	const displayName = "VRFAttachmentRemovalOrdering"
	const description = "Networks removal ordering prerequisite"
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for Networks removal ordering")
	}
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[0] == "" || cfg.ND.Switches[1] == "" || cfg.ND.Switches[0] == cfg.ND.Switches[1] {
		t.Skip("nd.switches must contain two distinct independent leaves for Networks removal ordering")
	}
	fabric, leafA, leafB := cfg.ND.Fabric, cfg.ND.Switches[0], cfg.ND.Switches[1]
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	primary, control := "TF_ACC_NET_ORDER_BLUE_"+suffix, "TF_ACC_NET_ORDER_KEEP_"+suffix
	networkName := "TF_ACC_NET_ORDER_WEB_" + suffix

	buildVRFs := func(includePrimary bool, leaves ...string) *resource_vrfs.NDFCVrfsModel {
		values := map[string]resource_vrfs.NDFCVrfsValue{
			control: {CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: description}},
		}
		if includePrimary {
			value := resource_vrfs.NDFCVrfsValue{
				CoreData:   resource_vrfs.NDFCCoreDataValue{VrfDescription: description},
				Deploy:     true,
				AttachList: make(map[string]resource_vrfs.NDFCAttachListValue, len(leaves)),
			}
			for _, leaf := range leaves {
				value.AttachList[leaf] = resource_vrfs.NDFCAttachListValue{}
			}
			values[primary] = value
		}
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, fabric, false, values)
		return model
	}
	buildNetwork := func(leaves ...string) *resource_networks.NDFCNetworksModel {
		pairs := make(map[string]resource_networks.NDFCAttachmentsValue, len(leaves))
		for _, leaf := range leaves {
			pairs[leaf] = resource_networks.NDFCAttachmentsValue{}
		}
		return networksDefinitionModel(fabric, networkName, primary, displayName, true, pairs)
	}
	vrfBoth, vrfB, controlOnly := buildVRFs(true, leafA, leafB), buildVRFs(true, leafB), buildVRFs(false)
	netBoth, netB := buildNetwork(leafA, leafB), buildNetwork(leafB)
	var empty *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&empty, fabric, false, nil)
	var stepCount int
	prerequisite := networksPrerequisiteConfigForStep(t, &stepCount, vrfBoth)
	onBoth := networksConfigForStep(t, &stepCount, label, vrfBoth, netBoth)
	onBVRFsOnBoth := networksConfigForStep(t, &stepCount, label, vrfBoth, netB)
	onB := networksConfigForStep(t, &stepCount, label, vrfB, netB)
	noNetworkMapEntry := networksConfigForStep(t, &stepCount, label, vrfB, empty)
	noEntries := networksConfigForStep(t, &stepCount, label, controlOnly, empty)
	noNetworkBlock := networksPrerequisiteConfigForStep(t, &stepCount, controlOnly)

	trace := newNetworkRemovalOrderingTrace(t, cfg, networkName)
	checkPrerequisitesBoth := resource.ComposeTestCheckFunc(
		checkVRFAttachment(client, fabric, primary, leafA, true, "", "deployed"),
		checkVRFAttachment(client, fabric, primary, leafB, true, "", "deployed"),
		checkVRFDefinition(client, fabric, control, description),
	)
	checkPrerequisiteB := resource.ComposeTestCheckFunc(
		checkVRFAttachment(client, fabric, primary, leafA, false, "", "notApplicable"),
		checkVRFAttachment(client, fabric, primary, leafB, true, "", "deployed"),
		checkVRFDefinition(client, fabric, control, description),
	)
	checkNetworkBoth := resource.ComposeTestCheckFunc(
		checkNetworkDefinition(client, fabric, networkName, primary, displayName, networkAddress, false),
		checkNetworkAttachment(client, fabric, networkName, leafA, true, "deployed"),
		checkNetworkAttachment(client, fabric, networkName, leafB, true, "deployed"),
	)
	checkNetworkB := resource.ComposeTestCheckFunc(
		checkNetworkDefinition(client, fabric, networkName, primary, displayName, networkAddress, false),
		checkNetworkAttachmentAbsentOrTerminal(client, fabric, networkName, leafA),
		checkNetworkAttachment(client, fabric, networkName, leafB, true, "deployed"),
	)
	checkBothGone := resource.ComposeTestCheckFunc(
		checkNetworksAbsent(client, fabric, networkName),
		checkVRFsAbsent(client, fabric, primary),
	)
	rejected := func(expectedEvents []string, checks ...resource.TestCheckFunc) func() {
		return func() {
			events := trace.finish()
			if !slices.Equal(events, expectedEvents) {
				t.Fatalf("retained-map rejection issued events %v; expected %v", events, expectedEvents)
			}
			for _, check := range checks {
				if err := check(nil); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	actionPlan := func(networkAction, vrfAction plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(networkAddress, networkAction),
			plancheck.ExpectResourceAction(vrfAddress, vrfAction),
		}}
	}
	detachBody := vrfsWrappedDiagnosticPattern("Networks associated with VRF") + `[\s\S]*` +
		regexp.QuoteMeta(primary) + `[\s\S]*` + vrfsWrappedDiagnosticPattern("Please detach these networks before proceeding")
	removeBody := vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"Cannot remove VRF %q from fabric %q because Network %q still references it. Remove the Network or move it to another VRF first, then retry.",
		primary, fabric, networkName,
	))
	vrfDiagnostic := regexp.QuoteMeta(vrfAddress) + `[\s\S]*`
	var fullDestroyArmed bool
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leafA, leafB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			func(_ *terraform.State) error {
				if !fullDestroyArmed {
					return fmt.Errorf("full destroy fixture was not created")
				}
				return trace.checkDestroyOrder(networkName, primary, control)(nil)
			},
			checkBothGone, checkVRFsAbsent(client, fabric, control),
		),
		Steps: []resource.TestStep{
			{Config: prerequisite, Check: checkPrerequisitesBoth},
			{Config: onBoth, Check: checkNetworkBoth},
			{
				Config: onB, PreConfig: trace.begin,
				ConfigPlanChecks: actionPlan(plancheck.ResourceActionUpdate, plancheck.ResourceActionUpdate),
				ExpectError:      regexp.MustCompile(vrfDiagnostic + detachBody),
			},
			{
				Config: onBVRFsOnBoth, PreConfig: rejected([]string{"vrf detach " + primary + "/" + leafA},
					checkPrerequisitesBoth,
					checkNetworkAttachment(client, fabric, networkName, leafA, true, "deployed"),
					checkNetworkAttachment(client, fabric, networkName, leafB, true, "deployed"),
				),
				Check: resource.ComposeTestCheckFunc(checkNetworkB, checkPrerequisitesBoth),
			},
			{Config: onB, Check: resource.ComposeTestCheckFunc(checkNetworkB, checkPrerequisiteB)},
			{
				Config: noEntries, PreConfig: trace.begin,
				ConfigPlanChecks: actionPlan(plancheck.ResourceActionUpdate, plancheck.ResourceActionUpdate),
				ExpectError:      regexp.MustCompile(vrfDiagnostic + removeBody),
			},
			{
				Config: noNetworkMapEntry, PreConfig: rejected(nil, checkPrerequisiteB,
					checkNetworkAttachment(client, fabric, networkName, leafB, true, "deployed")),
				Check: resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, networkName), checkPrerequisiteB),
			},
			{Config: noEntries, Check: resource.ComposeTestCheckFunc(checkBothGone, checkVRFDefinition(client, fabric, control, description))},
			{Config: noNetworkMapEntry, Check: checkPrerequisiteB},
			{Config: onB, Check: checkNetworkB},
			{
				Config: noNetworkBlock, PreConfig: trace.begin,
				ConfigPlanChecks: actionPlan(plancheck.ResourceActionDestroy, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					trace.checkDestroyOrder(networkName, primary), checkBothGone,
					checkVRFDefinition(client, fabric, control, description),
					func(state *terraform.State) error {
						if err := resource.TestCheckResourceAttr(vrfAddress, "vrfs.%", "1")(state); err != nil {
							return err
						}
						if _, exists := state.RootModule().Resources[networkAddress]; exists {
							return fmt.Errorf("Networks resource %q is still in state after destroy", networkAddress)
						}
						return nil
					},
				),
			},
			{Config: prerequisite, Check: checkPrerequisitesBoth},
			{Config: onBoth, Check: resource.ComposeTestCheckFunc(checkNetworkBoth, func(_ *terraform.State) error {
				fullDestroyArmed = true
				trace.begin()
				return nil
			})},
		},
	})
}

type networkRemovalOrderingTrace struct {
	sync.Mutex
	active bool
	events []string
}

func newNetworkRemovalOrderingTrace(t *testing.T, cfg *helper.Config, networkName string) *networkRemovalOrderingTrace {
	t.Helper()
	trace := &networkRemovalOrderingTrace{}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric)
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		op, inFabric := strings.CutPrefix(req.URL.EscapedPath(), fabricPath+"/")
		if !trace.active || !inFabric || req.Method == http.MethodGet || req.Method == http.MethodPost && strings.HasSuffix(op, "/query") {
			return false
		}
		switch {
		case req.Method == http.MethodPost && (op == "vrfAttachments" || op == "vrfActions/remove" || op == "networkActions/remove"):
			originalBody := req.Body
			raw, err := io.ReadAll(originalBody)
			_ = originalBody.Close()
			req.Body = io.NopCloser(bytes.NewReader(raw))
			var body struct {
				Attachments []struct {
					VRFName string `json:"vrfName"`
					Switch  string `json:"switchId"`
					Attach  *bool  `json:"attach"`
				} `json:"attachments"`
				VRFNames     []string `json:"vrfNames"`
				NetworkNames []string `json:"networkNames"`
			}
			if err != nil || json.Unmarshal(raw, &body) != nil {
				trace.events = append(trace.events, "malformed "+op)
				return false
			}
			switch op {
			case "networkActions/remove":
				trace.events = append(trace.events, "network remove "+strings.Join(body.NetworkNames, ","))
			case "vrfActions/remove":
				slices.Sort(body.VRFNames)
				trace.events = append(trace.events, "vrf remove "+strings.Join(body.VRFNames, ","))
			case "vrfAttachments":
				for _, pair := range body.Attachments {
					action := "write"
					if pair.Attach != nil && !*pair.Attach {
						action = "detach"
					}
					trace.events = append(trace.events, "vrf "+action+" "+pair.VRFName+"/"+pair.Switch)
				}
			}
		default:
			trace.events = append(trace.events, req.Method+" "+op)
		}
		return false
	}, func(resp *http.Response) error {
		if resp.Request.Method != http.MethodGet || resp.StatusCode != http.StatusNotFound ||
			resp.Request.URL.EscapedPath() != fabricPath+"/networks/"+url.PathEscape(networkName) {
			return nil
		}
		trace.Lock()
		defer trace.Unlock()
		if trace.active {
			trace.events = append(trace.events, "network absent "+networkName)
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.
	return trace
}

func (trace *networkRemovalOrderingTrace) begin() {
	trace.Lock()
	defer trace.Unlock()
	trace.active = true
	trace.events = nil
}

func (trace *networkRemovalOrderingTrace) finish() []string {
	trace.Lock()
	defer trace.Unlock()
	trace.active = false
	return slices.Clone(trace.events)
}

func (trace *networkRemovalOrderingTrace) checkDestroyOrder(networkName string, vrfs ...string) resource.TestCheckFunc {
	expectedVRFs := slices.Clone(vrfs)
	slices.Sort(expectedVRFs)
	return func(_ *terraform.State) error {
		var removed, confirmed, vrfRemoved bool
		for _, event := range trace.finish() {
			switch {
			case event == "network remove "+networkName:
				if removed {
					return fmt.Errorf("duplicate Network definition removal in cross-resource destroy")
				}
				removed = true
			case event == "network absent "+networkName:
				confirmed = confirmed || removed
			case strings.HasPrefix(event, "vrf detach ") || strings.HasPrefix(event, "vrf remove "):
				if !confirmed {
					return fmt.Errorf("VRF mutation %q preceded verified Network removal", event)
				}
				if event == "vrf remove "+strings.Join(expectedVRFs, ",") {
					vrfRemoved = true
				} else if strings.HasPrefix(event, "vrf remove ") {
					return fmt.Errorf("VRF removal targeted unexpected identities: %q", event)
				}
			}
		}
		if !confirmed || !vrfRemoved {
			return fmt.Errorf("trace did not establish Network GET 404 before expected VRF removal")
		}
		return nil
	}
}

func TestAccNetworksResourceVrfAttachmentOwnership(t *testing.T) {
	const resourceName = "network_removal"
	const networkAddress = "nd_networks." + resourceName
	const vrfAddress = "nd_vrfs.network_prerequisite"
	const primaryDescription = "Network removal prerequisite"
	const controlDescription = "Network removal independent VRF"
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks removal acceptance test")
	}
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[0] == "" || cfg.ND.Switches[1] == "" || cfg.ND.Switches[0] == cfg.ND.Switches[1] {
		t.Skip("nd.switches must provide two distinct independent leaf serials")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	leafA, leafB := cfg.ND.Switches[0], cfg.ND.Switches[1]
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	primary, control := "TF_ACC_NET_RM_VRF_A_"+suffix, "TF_ACC_NET_RM_VRF_B_"+suffix
	networkA, networkB := "TF_ACC_NET_RM_A_"+suffix, "TF_ACC_NET_RM_B_"+suffix

	vrfOnB := vrfsLifecycleValue(primaryDescription, leafB, "", true)
	vrfOnBoth := vrfsLifecycleValue(primaryDescription, leafB, "", true)
	vrfOnBoth.AttachList[leafA] = resource_vrfs.NDFCAttachListValue{}
	controlOnB := vrfsLifecycleValue(controlDescription, leafB, "", true)
	var bothVRFs, primaryWithoutA *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&bothVRFs, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{primary: vrfOnBoth, control: controlOnB})
	helper.GenerateVrfsObject(&primaryWithoutA, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{primary: vrfOnB, control: controlOnB})

	displayNames := map[string]string{
		networkA: "Network_removal_A_" + suffix,
		networkB: "Network_removal_B_" + suffix,
	}
	withAttachments := func(name string, switchIDs ...string) resource_networks.NDFCNetworksValue {
		attachments := make(map[string]resource_networks.NDFCAttachmentsValue, len(switchIDs))
		for _, switchID := range switchIDs {
			attachments[switchID] = resource_networks.NDFCAttachmentsValue{}
		}
		return resource_networks.NDFCNetworksValue{
			VrfName: primary, DisplayName: displayNames[name], NetworkMode: "layer3", Deploy: true, Attachments: attachments,
		}
	}
	keptB := withAttachments(networkB, leafB)
	var initial, staged, sibling, empty *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&initial, fabric, false, map[string]resource_networks.NDFCNetworksValue{networkA: withAttachments(networkA, leafA, leafB), networkB: keptB})
	helper.GenerateNetworksObject(&staged, fabric, false, map[string]resource_networks.NDFCNetworksValue{networkA: withAttachments(networkA, leafB), networkB: keptB})
	helper.GenerateNetworksObject(&sibling, fabric, false, map[string]resource_networks.NDFCNetworksValue{networkB: keptB})
	helper.GenerateNetworksObject(&empty, fabric, false, nil)
	var stepCount int
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, bothVRFs)
	startConfig := networksConfigForStep(t, &stepCount, resourceName, bothVRFs, initial)
	detachConfig := networksConfigForStep(t, &stepCount, resourceName, bothVRFs, staged)
	removeFirstConfig := networksConfigForStep(t, &stepCount, resourceName, bothVRFs, sibling)
	removeLastConfig := networksConfigForStep(t, &stepCount, resourceName, bothVRFs, empty)
	detachVRFConfig := networksConfigForStep(t, &stepCount, resourceName, primaryWithoutA, empty)

	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	type queryScopeKey struct{}
	type pair struct{ name, switchID string }
	type scopedNetworksRequest struct {
		NetworkNames []string `json:"networkNames"`
		SwitchIDs    []string `json:"switchIds"`
	}
	var trace struct {
		sync.Mutex
		active   bool
		writes   []string
		target   pair
		deployed bool
		terminal bool
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		endpoint := req.URL.EscapedPath()
		if !trace.active || !strings.HasPrefix(endpoint, fabricPath+"/") || req.Method == http.MethodGet {
			return false
		}
		op := strings.TrimPrefix(endpoint, fabricPath)
		if op == "/networkAttachments/query" && req.Method == http.MethodPost {
			if trace.deployed {
				raw, err := io.ReadAll(req.Body)
				req.Body = io.NopCloser(bytes.NewReader(raw))
				var scope scopedNetworksRequest
				if err == nil && json.Unmarshal(raw, &scope) == nil &&
					slices.Equal(scope.NetworkNames, []string{trace.target.name}) &&
					slices.Equal(scope.SwitchIDs, []string{trace.target.switchID}) {
					*req = *req.WithContext(context.WithValue(req.Context(), queryScopeKey{}, trace.target))
				}
			}
			return false
		}
		if op == "/vrfAttachments/query" && req.Method == http.MethodPost {
			return false
		}
		switch op {
		case "/networkAttachments", "/networkActions/deploy", "/networkActions/preview", "/networkActions/remove":
			raw, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(raw))
			var body struct {
				scopedNetworksRequest
				Attachments []struct {
					Network string `json:"networkName"`
					Switch  string `json:"switchId"`
					Attach  *bool  `json:"attach"`
				} `json:"attachments"`
			}
			if req.Method != http.MethodPost || err != nil || json.Unmarshal(raw, &body) != nil {
				trace.writes = append(trace.writes, "invalid "+op)
				return false
			}
			switch op {
			case "/networkAttachments":
				if len(body.Attachments) != 1 || body.Attachments[0].Attach == nil || *body.Attachments[0].Attach {
					trace.writes = append(trace.writes, "unexpected Network attachment mutation")
					return false
				}
				pair := body.Attachments[0]
				trace.writes = append(trace.writes, "detach "+pair.Network+"/"+pair.Switch)
			case "/networkActions/deploy":
				trace.writes = append(trace.writes, "deploy "+strings.Join(body.NetworkNames, ",")+"/"+strings.Join(body.SwitchIDs, ","))
				trace.deployed = true
			case "/networkActions/preview":
				trace.writes = append(trace.writes, "preview "+strings.Join(body.NetworkNames, ",")+"/"+strings.Join(body.SwitchIDs, ","))
			case "/networkActions/remove":
				if !trace.terminal {
					trace.writes = append(trace.writes, "remove before terminal Network cleanup")
				}
				trace.writes = append(trace.writes, "remove "+strings.Join(body.NetworkNames, ","))
			}
		default:
			trace.writes = append(trace.writes, req.Method+" "+op)
		}
		return false
	}, func(resp *http.Response) error {
		scope, scoped := resp.Request.Context().Value(queryScopeKey{}).(pair)
		if !scoped || resp.StatusCode != http.StatusOK {
			return nil
		}
		originalBody := resp.Body
		raw, err := io.ReadAll(originalBody)
		_ = originalBody.Close()
		resp.Body = io.NopCloser(bytes.NewReader(raw))
		if err != nil {
			return err
		}
		var observed networksAttachmentResponse
		if err := json.Unmarshal(raw, &observed); err != nil || observed.Attachments == nil {
			return nil
		}
		terminal := len(observed.Attachments) <= 1
		for _, row := range observed.Attachments {
			if row.NetworkName != scope.name || row.SwitchID != scope.switchID ||
				row.Attached == nil || *row.Attached || row.Status != "notApplicable" {
				terminal = false
			}
		}
		trace.Lock()
		defer trace.Unlock()
		if trace.active && trace.target == scope {
			trace.terminal = terminal
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.

	beginTrace := func(target pair) func() {
		return func() {
			trace.Lock()
			defer trace.Unlock()
			trace.writes = nil
			trace.active = true
			trace.target = target
			trace.deployed = false
			trace.terminal = false
		}
	}
	checkWrites := func(name, switchID string, remove bool) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			want := []string{"detach " + name + "/" + switchID, "deploy " + name + "/" + switchID, "preview " + name + "/" + switchID}
			if remove {
				want = append(want, "remove "+name)
			}
			trace.Lock()
			defer trace.Unlock()
			trace.active = false
			if !trace.terminal {
				return fmt.Errorf("Network %q did not report terminal cleanup on switch %q", name, switchID)
			}
			if !slices.Equal(trace.writes, want) {
				return fmt.Errorf("Network removal writes got %v, expected %v", trace.writes, want)
			}
			return nil
		}
	}
	vrfConfigNoop := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionNoop)},
		PostApplyPostRefresh: []plancheck.PlanCheck{networkRemovalPlanCheck(func(req plancheck.CheckPlanRequest) error {
			for _, drift := range req.Plan.ResourceDrift {
				if drift.Address == vrfAddress {
					return fmt.Errorf("Network removal caused drift in %s", vrfAddress)
				}
			}
			return nil
		})},
	}

	vrfPairs := []pair{{primary, leafA}, {primary, leafB}, {control, leafB}}
	priorVRF := make(map[pair][]vrfsAttachmentResponseItem, len(vrfPairs))
	priorNetwork := make(map[pair][]networksAttachmentResponseItem)
	checkVRF := func(model *resource_vrfs.NDFCVrfsModel) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{
			checkVRFDefinition(client, fabric, primary, primaryDescription),
			checkVRFDefinition(client, fabric, control, controlDescription),
		}
		for _, key := range vrfPairs {
			_, attached := model.Vrfs[key.name].AttachList[key.switchID]
			checks = append(checks, checkVRFAttachment(client, fabric, key.name, key.switchID, attached, "", "deployed"))
		}
		return vrfsLifecycleChecks(vrfAddress, model, checks...)
	}
	checkNetwork := func(model *resource_networks.NDFCNetworksModel) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{resource.TestCheckResourceAttr(networkAddress, "networks.%", strconv.Itoa(len(model.Networks)))}
		checks = append(checks, NetworksModelHelperStateCheck(networkAddress, *model, path.Empty())...)
		for _, name := range []string{networkA, networkB} {
			if value, present := model.Networks[name]; present {
				checks = append(checks, checkNetworkDefinition(client, fabric, name, primary, value.DisplayName, networkAddress, false))
				checks = append(checks, resource.TestCheckResourceAttr(networkAddress, "networks."+name+".attachments.%", strconv.Itoa(len(value.Attachments))))
				for _, switchID := range []string{leafA, leafB} {
					if _, attached := value.Attachments[switchID]; attached {
						checks = append(checks, checkNetworkAttachment(client, fabric, name, switchID, true, "deployed"))
					}
				}
			} else {
				checks = append(checks, checkNetworksAbsent(client, fabric, name))
			}
		}
		return resource.ComposeTestCheckFunc(checks...)
	}
	checkSnapshots := func(model *resource_networks.NDFCNetworksModel, capture bool) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			for _, key := range vrfPairs {
				rows, err := readVRFAttachmentsForTest(client, fabric, key.name, key.switchID)
				if err != nil {
					return err
				}
				if capture {
					priorVRF[key] = rows
				} else if !reflect.DeepEqual(rows, priorVRF[key]) {
					return fmt.Errorf("prerequisite VRF %q attachment on %q changed after Network removal", key.name, key.switchID)
				}
			}
			for _, key := range []pair{{networkA, leafA}, {networkA, leafB}, {networkB, leafA}, {networkB, leafB}} {
				value, exists := model.Networks[key.name]
				if !exists {
					continue
				}
				rows, err := readNetworkAttachmentsForTest(client, fabric, key.name, key.switchID)
				if err != nil {
					return err
				}
				_, attached := value.Attachments[key.switchID]
				if attached {
					if capture {
						priorNetwork[key] = rows
					} else if !reflect.DeepEqual(rows, priorNetwork[key]) {
						return fmt.Errorf("retained Network %q attachment on %q changed", key.name, key.switchID)
					}
					continue
				}
				if len(rows) > 1 || len(rows) == 1 && (rows[0].NetworkName != key.name || rows[0].SwitchID != key.switchID ||
					rows[0].Attached == nil || *rows[0].Attached || rows[0].Status != "notApplicable") {
					return fmt.Errorf("Network %q attachment on %q did not remain absent or converge to notApplicable", key.name, key.switchID)
				}
			}
			return nil
		}
	}
	removalStep := func(config string, model *resource_networks.NDFCNetworksModel, name, switchID string, remove bool) resource.TestStep {
		return resource.TestStep{
			Config: config, PreConfig: beginTrace(pair{name, switchID}), ConfigPlanChecks: vrfConfigNoop,
			Check: resource.ComposeTestCheckFunc(checkWrites(name, switchID, remove), checkVRF(bothVRFs), checkNetwork(model), checkSnapshots(model, false)),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leafA, leafB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, networkA, networkB), checkVRFsAbsent(client, fabric, primary, control),
		),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig, Check: checkVRF(bothVRFs)},
			{Config: startConfig, Check: resource.ComposeTestCheckFunc(checkVRF(bothVRFs), checkNetwork(initial), checkSnapshots(initial, true))},
			{Config: startConfig, PlanOnly: true},
			removalStep(detachConfig, staged, networkA, leafA, false),
			{Config: detachConfig, PlanOnly: true},
			removalStep(removeFirstConfig, sibling, networkA, leafB, true),
			{Config: removeFirstConfig, PlanOnly: true},
			removalStep(removeLastConfig, empty, networkB, leafB, true),
			{Config: removeLastConfig, PlanOnly: true},
			{Config: detachVRFConfig, Check: resource.ComposeTestCheckFunc(checkVRF(primaryWithoutA), checkNetwork(empty))},
			{Config: detachVRFConfig, PlanOnly: true},
		},
	})
}

type networkRemovalPlanCheck func(plancheck.CheckPlanRequest) error

func (f networkRemovalPlanCheck) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	resp.Error = f(req)
}

// This exercises the normal resource Create path with a decoded partial
// definition response. The fixture only forwards accepted definitions to the
// local/controller endpoint, so rollback must remove exactly those objects.
func TestAccNetworksResourceCreateRollbackDefinitions(t *testing.T) {
	testAccNetworksResourceCreateRollbackDefinitions(t, false)
}

func TestAccNetworksResourceCreateRollbackDefinitionsForeignFabricVerification(t *testing.T) {
	testAccNetworksResourceCreateRollbackDefinitions(t, true)
}

func testAccNetworksResourceCreateRollbackDefinitions(t *testing.T, foreignFabricDuringVerification bool) {
	cfg := helper.GetConfig("global")
	fabric := cfg.ND.Fabric
	if fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks rollback acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_RB_VRF_" + suffix
	names := []string{"TF_ACC_NET_RB_A_" + suffix, "TF_ACC_NET_RB_B_" + suffix, "TF_ACC_NET_RB_C_" + suffix}
	failedName := names[2]
	acceptedNames := slices.Clone(names[:2])
	vrf := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Networks rollback prerequisite"})
	var stepCount int
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	model := networkDefinitionFixtureModel(fabric, vrfName, names)
	config := networksConfigForStep(t, &stepCount, "rollback_definitions", vrf, model)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath, removePath := fabricPath+"/networks", fabricPath+"/networkActions/remove"
	queryPath := fabricPath + "/networkAttachments/query"
	blockedName := acceptedNames[0]
	ownershipDiagnostic := "unclassified peer-bearing attachment row"
	ownershipCheck := 1
	if foreignFabricDuringVerification {
		ownershipDiagnostic = "returned switch fabric"
		ownershipCheck = 2
	}
	var injectFailure atomic.Bool
	var injectOwnershipFault atomic.Bool
	var trace struct {
		sync.Mutex
		active                bool
		rollback              bool
		ownershipQueryPending bool
		ownershipQueries      int
		createBatches         [][]string
		removeBatches         [][]string
		notFound              map[string]bool
		otherWrites           []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		path := req.URL.EscapedPath()
		if trace.active && !trace.rollback && req.Method == http.MethodPost && path == queryPath && injectOwnershipFault.Load() {
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			var query struct {
				NetworkNames []string `json:"networkNames"`
				SwitchIDs    []string `json:"switchIds"`
			}
			if err == nil && json.Unmarshal(body, &query) == nil &&
				len(query.NetworkNames) == 1 && query.NetworkNames[0] == blockedName && len(query.SwitchIDs) == 0 {
				trace.ownershipQueries++
				trace.ownershipQueryPending = trace.ownershipQueries == ownershipCheck
			}
			return false
		}
		if !trace.active || req.Method == http.MethodGet || !strings.HasPrefix(path, fabricPath+"/") || path == queryPath || path == fabricPath+"/vrfAttachments/query" {
			return false
		}
		if req.Method != http.MethodPost {
			trace.otherWrites = append(trace.otherWrites, req.Method+" "+strings.TrimPrefix(path, fabricPath))
			return false
		}
		switch path {
		case createPath:
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			var batch struct {
				Networks []struct {
					Name string `json:"networkName"`
				} `json:"networks"`
			}
			if err != nil || json.Unmarshal(body, &batch) != nil {
				trace.createBatches = append(trace.createBatches, []string{"<malformed>"})
				return false
			}
			requested := make([]string, 0, len(batch.Networks))
			for _, item := range batch.Networks {
				requested = append(requested, item.Name)
			}
			trace.createBatches = append(trace.createBatches, requested)
			if injectFailure.CompareAndSwap(true, false) {
				var envelope map[string]json.RawMessage
				if err := json.Unmarshal(body, &envelope); err != nil {
					trace.otherWrites = append(trace.otherWrites, "malformed create fixture body")
					return false
				}
				var definitions []json.RawMessage
				if err := json.Unmarshal(envelope["networks"], &definitions); err != nil {
					trace.otherWrites = append(trace.otherWrites, "malformed create fixture definitions")
					return false
				}
				forwarded := make([]json.RawMessage, 0, len(definitions)-1)
				for _, definition := range definitions {
					var identity struct {
						Name string `json:"networkName"`
					}
					if json.Unmarshal(definition, &identity) != nil {
						trace.otherWrites = append(trace.otherWrites, "malformed create fixture identity")
						return false
					}
					if identity.Name != failedName {
						forwarded = append(forwarded, definition)
					}
				}
				encoded, err := json.Marshal(forwarded)
				if err != nil {
					trace.otherWrites = append(trace.otherWrites, "could not encode create fixture")
					return false
				}
				envelope["networks"] = encoded
				encoded, err = json.Marshal(envelope)
				if err != nil {
					trace.otherWrites = append(trace.otherWrites, "could not encode create fixture envelope")
					return false
				}
				req.Body = io.NopCloser(bytes.NewReader(encoded))
				req.ContentLength = int64(len(encoded))
			}
		case removePath:
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			var batch struct {
				Names []string `json:"networkNames"`
			}
			if err != nil || json.Unmarshal(body, &batch) != nil {
				trace.removeBatches = append(trace.removeBatches, []string{"<malformed>"})
			} else {
				trace.removeBatches = append(trace.removeBatches, slices.Clone(batch.Names))
			}
		case fabricPath + "/networkAttachments":
			trace.otherWrites = append(trace.otherWrites, "POST /networkAttachments")
		case fabricPath + "/networkActions/deploy":
			trace.otherWrites = append(trace.otherWrites, "POST /networkActions/deploy")
		default:
			trace.otherWrites = append(trace.otherWrites, req.Method+" "+strings.TrimPrefix(path, fabricPath))
		}
		return false
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if trace.active && !trace.rollback && trace.ownershipQueryPending && resp.Request != nil && resp.Request.Method == http.MethodPost &&
			resp.Request.URL.EscapedPath() == queryPath && resp.StatusCode == http.StatusOK &&
			injectOwnershipFault.CompareAndSwap(true, false) {
			trace.ownershipQueryPending = false
			return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
				row := map[string]any{
					"networkName": blockedName, "switchId": "TF_ACC_NET_RB_UNKNOWN_" + suffix,
					"attach": false, "status": "notApplicable",
				}
				if foreignFabricDuringVerification {
					row["switchFabricName"] = "TF_ACC_NET_RB_FOREIGN_" + suffix
				} else {
					row["peerSwitchId"] = "TF_ACC_NET_RB_PEER_" + suffix
				}
				envelope["attachments"] = []any{row}
				counts := map[string]any{"total": 1, "remaining": 0}
				envelope["meta"] = map[string]any{"counts": counts}
				envelope["metadata"] = map[string]any{"counts": counts}
				return nil
			})
		}
		if trace.active && !trace.rollback && resp.Request.Method == http.MethodGet && strings.HasPrefix(resp.Request.URL.EscapedPath(), createPath+"/") && resp.StatusCode == http.StatusNotFound {
			if trace.notFound == nil {
				trace.notFound = make(map[string]bool)
			}
			trace.notFound[strings.TrimPrefix(resp.Request.URL.EscapedPath(), createPath+"/")] = true
		}
		if !trace.active || !trace.rollback || resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != createPath || resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return nil
		}
		trace.rollback = false
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != len(acceptedNames) {
				return fmt.Errorf("rollback fixture expected %d accepted definition results", len(acceptedNames))
			}
			// Put the failed result first so accounting cannot rely on row order.
			envelope["results"] = append([]any{map[string]any{
				"networkName": failedName, "status": "failed", "errorMessage": "fixture rejected definition",
			}}, results...)
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The proxy uses a loopback test certificate.
	startFailure := func() {
		trace.Lock()
		defer trace.Unlock()
		trace.active, trace.rollback = true, true
		trace.ownershipQueryPending, trace.ownershipQueries = false, 0
		trace.createBatches, trace.removeBatches, trace.otherWrites = nil, nil, nil
		trace.notFound = make(map[string]bool)
		injectFailure.Store(true)
		injectOwnershipFault.Store(true)
	}
	assertRollback := func(_ *terraform.State) error {
		trace.Lock()
		trace.active = false
		createBatches := slices.Clone(trace.createBatches)
		removeBatches := slices.Clone(trace.removeBatches)
		otherWrites := slices.Clone(trace.otherWrites)
		notFound := make(map[string]bool, len(trace.notFound))
		for name, absent := range trace.notFound {
			notFound[name] = absent
		}
		rollbackPending := trace.rollback
		trace.Unlock()
		if rollbackPending || injectFailure.Load() || injectOwnershipFault.Load() {
			return fmt.Errorf("fixture did not inject the decoded create failure and attachment ownership fault")
		}
		if !oneNetworkBatch(createBatches, names) || !oneNetworkBatch(removeBatches, acceptedNames[1:]) {
			return fmt.Errorf("rollback did not retain the Network with unverified attachment ownership while removing the eligible sibling: creates=%v removals=%v", createBatches, removeBatches)
		}
		if len(otherWrites) != 0 {
			return fmt.Errorf("create failure continued into attachment/deploy or unrelated writes: %v", otherWrites)
		}
		if !notFound[url.PathEscape(acceptedNames[1])] && !notFound[acceptedNames[1]] {
			return fmt.Errorf("eligible rolled-back Network %q has no exact GET 404 confirmation", acceptedNames[1])
		}
		if notFound[url.PathEscape(blockedName)] || notFound[blockedName] {
			return fmt.Errorf("rollback removed Network %q with unverified attachment ownership", blockedName)
		}
		if err := checkNetworksAbsent(client, fabric, acceptedNames[1])(nil); err != nil {
			return err
		}
		if _, err := readNetworkDefinitionForTest(client, fabric, blockedName); err != nil {
			return fmt.Errorf("Network %q with unverified attachment ownership was not conservatively retained: %w", blockedName, err)
		}
		if err := removeUnownedNetworkFixture(client, fabric, blockedName, vrfName, blockedName); err != nil {
			return fmt.Errorf("cleanup retained ownership fixture: %w", err)
		}
		if err := checkNetworksAbsent(client, fabric, blockedName)(nil); err != nil {
			return err
		}
		return nil
	}
	startRetry := func() {
		if err := assertRollback(nil); err != nil {
			t.Fatalf("verify attachment ownership rollback before retry: %v", err)
		}
		trace.Lock()
		defer trace.Unlock()
		trace.active = true
		trace.createBatches, trace.removeBatches, trace.otherWrites = nil, nil, nil
		trace.notFound = make(map[string]bool)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, names...), checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig},
			{
				Config:      config,
				PreConfig:   startFailure,
				ExpectError: regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern("Network definition create had incomplete results") + `.*` + vrfsWrappedDiagnosticPattern(failedName) + `.*` + vrfsWrappedDiagnosticPattern(ownershipDiagnostic)),
			},
			{Config: config, PreConfig: startRetry, Check: resource.ComposeTestCheckFunc(
				checkNetworkDefinitionMembership(client, "nd_networks.rollback_definitions", model),
				func(_ *terraform.State) error {
					trace.Lock()
					defer trace.Unlock()
					trace.active = false
					if !oneNetworkBatch(trace.createBatches, names) {
						return fmt.Errorf("retry did not create the full requested Network set: %v", trace.createBatches)
					}
					return nil
				},
			)},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccNetworksResourceCreateRollbackAttachments(t *testing.T) {
	cfg := helper.GetConfig("global")
	leafA, _, leafB, _ := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, networkName := "TF_ACC_NET_RBA_VRF_"+suffix, "TF_ACC_NET_RBA_"+suffix
	vrfValue := vrfsLifecycleValue("Networks attachment rollback", leafA, "", true)
	vrfValue.AttachList[leafB] = resource_vrfs.NDFCAttachListValue{}
	var prerequisite *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&prerequisite, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{vrfName: vrfValue})
	attachments := map[string]resource_networks.NDFCAttachmentsValue{leafA: {}, leafB: {}}
	model := networksDefinitionModel(fabric, networkName, vrfName, "NetworksAttachmentRollback", false, attachments)
	var stepCount int
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	config := networksConfigForStep(t, &stepCount, "rollback_attachments", prerequisite, model)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath, attachmentPath := fabricPath+"/networks", fabricPath+"/networkAttachments"
	queryPath, deployPath, removePath := attachmentPath+"/query", fabricPath+"/networkActions/deploy", fabricPath+"/networkActions/remove"
	var injectFailure atomic.Bool
	var trace struct {
		sync.Mutex
		active         bool
		failedResponse bool
		events         []string
		attachWrites   [][]string
		detachWrites   [][]string
		queries        []struct {
			names, switches []string
			index           int
		}
		deploys  int
		removes  [][]string
		notFound bool
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		path := req.URL.EscapedPath()
		if !trace.active || !strings.HasPrefix(path, fabricPath+"/") || req.Method == http.MethodGet {
			return false
		}
		if path == attachmentPath && req.Method == http.MethodPost {
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			var payload struct {
				Attachments []struct {
					NetworkName string `json:"networkName"`
					SwitchID    string `json:"switchId"`
					Attached    bool   `json:"attach"`
				} `json:"attachments"`
			}
			if err != nil || json.Unmarshal(body, &payload) != nil {
				trace.events = append(trace.events, "malformed-attachment-write")
				return false
			}
			var identities []string
			for _, item := range payload.Attachments {
				identities = append(identities, item.NetworkName+"/"+item.SwitchID)
			}
			trace.events = append(trace.events, "attachment-write")
			if len(payload.Attachments) > 0 && payload.Attachments[0].Attached {
				trace.attachWrites = append(trace.attachWrites, identities)
				if injectFailure.CompareAndSwap(true, false) {
					var envelope map[string]json.RawMessage
					if json.Unmarshal(body, &envelope) != nil {
						trace.events = append(trace.events, "malformed-attachment-fixture")
						return false
					}
					var rows []json.RawMessage
					if json.Unmarshal(envelope["attachments"], &rows) != nil {
						trace.events = append(trace.events, "malformed-attachment-fixture-rows")
						return false
					}
					forwarded := make([]json.RawMessage, 0, len(rows)-1)
					for _, row := range rows {
						var item struct {
							NetworkName string `json:"networkName"`
							SwitchID    string `json:"switchId"`
						}
						if json.Unmarshal(row, &item) != nil {
							trace.events = append(trace.events, "malformed-attachment-fixture-identity")
							return false
						}
						if item.NetworkName != networkName || item.SwitchID != leafB {
							forwarded = append(forwarded, row)
						}
					}
					encodedRows, err := json.Marshal(forwarded)
					if err != nil {
						trace.events = append(trace.events, "could-not-encode-attachment-fixture")
						return false
					}
					envelope["attachments"] = encodedRows
					encoded, err := json.Marshal(envelope)
					if err != nil {
						trace.events = append(trace.events, "could-not-encode-attachment-fixture-envelope")
						return false
					}
					req.Body = io.NopCloser(bytes.NewReader(encoded))
					req.ContentLength = int64(len(encoded))
				}
			} else {
				trace.detachWrites = append(trace.detachWrites, identities)
			}
			return false
		}
		if path == queryPath && req.Method == http.MethodPost {
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			var query struct {
				Names    []string `json:"networkNames"`
				Switches []string `json:"switchIds"`
			}
			if err != nil || json.Unmarshal(body, &query) != nil {
				trace.events = append(trace.events, "malformed-query")
			} else {
				trace.events = append(trace.events, "attachment-query")
				trace.queries = append(trace.queries, struct {
					names, switches []string
					index           int
				}{slices.Clone(query.Names), slices.Clone(query.Switches), len(trace.events) - 1})
			}
			return false
		}
		if path == deployPath && req.Method == http.MethodPost {
			trace.deploys++
			trace.events = append(trace.events, "deploy")
			return false
		}
		if path == removePath && req.Method == http.MethodPost {
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			var payload struct {
				Names []string `json:"networkNames"`
			}
			if err != nil || json.Unmarshal(body, &payload) != nil {
				trace.removes = append(trace.removes, []string{"<malformed>"})
			} else {
				trace.removes = append(trace.removes, slices.Clone(payload.Names))
			}
			trace.events = append(trace.events, "remove")
		}
		return false
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		path := resp.Request.URL.EscapedPath()
		if trace.active && path == createPath+"/"+url.PathEscape(networkName) && resp.Request.Method == http.MethodGet && resp.StatusCode == http.StatusNotFound {
			trace.notFound = true
		}
		if !trace.active || trace.failedResponse || resp.Request.Method != http.MethodPost || path != attachmentPath || resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return nil
		}
		// The request was intentionally narrowed to leafA, so this fixture
		// returns one explicit rejection for the withheld leafB pair.
		trace.failedResponse = true
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != 1 {
				return fmt.Errorf("attachment rollback fixture expected one accepted result")
			}
			envelope["results"] = append(results, map[string]any{
				"networkName": networkName, "switchId": leafB, "status": "failed", "message": "fixture rejected attachment",
			})
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	startFailure := func() {
		trace.Lock()
		defer trace.Unlock()
		trace.active = true
		trace.failedResponse = false
		trace.events, trace.attachWrites, trace.detachWrites, trace.queries, trace.removes = nil, nil, nil, nil, nil
		trace.deploys, trace.notFound = 0, false
		injectFailure.Store(true)
	}
	verifyRollback := func() error {
		trace.Lock()
		defer trace.Unlock()
		trace.active = false
		if injectFailure.Load() || !trace.failedResponse {
			return fmt.Errorf("attachment rollback fixture did not inject its decoded failure")
		}
		if len(trace.attachWrites) != 1 || !slices.Equal(trace.attachWrites[0], []string{networkName + "/" + leafA, networkName + "/" + leafB}) {
			return fmt.Errorf("unexpected initial attachment batch: %v", trace.attachWrites)
		}
		if len(trace.detachWrites) != 1 || !slices.Equal(trace.detachWrites[0], []string{networkName + "/" + leafA}) {
			return fmt.Errorf("rollback did not detach exactly the confirmed attached pair: %v", trace.detachWrites)
		}
		if len(trace.queries) == 0 || len(trace.events) == 0 {
			return fmt.Errorf("attachment rollback omitted exact row reconciliation")
		}
		queryIndex, fullQueryIndex, writeIndex, removeIndex := -1, -1, -1, -1
		for i, event := range trace.events {
			if event == "attachment-write" && writeIndex == -1 {
				writeIndex = i
			}
			if event == "attachment-query" && queryIndex == -1 {
				queryIndex = i
			}
			if event == "remove" && removeIndex == -1 {
				removeIndex = i
			}
		}
		for _, query := range trace.queries {
			if slices.Equal(query.names, []string{networkName}) && len(query.switches) == 0 && query.index > writeIndex && query.index < removeIndex {
				fullQueryIndex = query.index
				break
			}
		}
		if queryIndex < 0 || writeIndex < 0 || queryIndex < writeIndex || removeIndex <= queryIndex || fullQueryIndex < 0 {
			return fmt.Errorf("rollback did not query attachment ownership after the write and before removal: %v", trace.events)
		}
		for _, query := range trace.queries {
			if !slices.Equal(query.names, []string{networkName}) {
				return fmt.Errorf("rollback attachment reconciliation queried an unexpected Network: %+v", query)
			}
		}
		if len(trace.removes) != 1 || !slices.Equal(trace.removes[0], []string{networkName}) || !trace.notFound {
			return fmt.Errorf("rollback did not remove and confirm the exact Network definition: removes=%v notFound=%v", trace.removes, trace.notFound)
		}
		if trace.deploys != 1 {
			return fmt.Errorf("expected one mandatory cleanup deployment for the detached accepted row, got %d", trace.deploys)
		}
		return nil
	}
	retry := func() {
		if err := verifyRollback(); err != nil {
			t.Fatal(err)
		}
		trace.Lock()
		defer trace.Unlock()
		trace.active = false
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leafA, leafB})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, networkName), checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig, Check: resource.ComposeTestCheckFunc(
				checkVRFAttachment(client, fabric, vrfName, leafA, true, "", "deployed"),
				checkVRFAttachment(client, fabric, vrfName, leafB, true, "", "deployed"),
			)},
			{
				Config: config, PreConfig: startFailure,
				ExpectError: regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern("Network attachment write results were incomplete") + `.*` + vrfsWrappedDiagnosticPattern(networkName)),
				Check: func(_ *terraform.State) error {
					trace.Lock()
					defer trace.Unlock()
					return fmt.Errorf("fixture did not inject attachment rejection: injected=%v attach=%v events=%v", injectFailure.Load(), trace.attachWrites, trace.events)
				},
			},
			{Config: config, PreConfig: retry, Check: resource.ComposeTestCheckFunc(
				checkNetworkDefinition(client, fabric, networkName, vrfName, "NetworksAttachmentRollback", "nd_networks.rollback_attachments", false),
				checkNetworkAttachment(client, fabric, networkName, leafA, true, "pending"),
				checkNetworkAttachment(client, fabric, networkName, leafB, true, "pending"),
			)},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccNetworksResourceAmbiguousResponseRecovery(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	fabric := cfg.ND.Fabric
	if fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks ambiguity acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_AMB_VRF_" + suffix
	names := []string{"TF_ACC_NET_AMB_A_" + suffix, "TF_ACC_NET_AMB_B_" + suffix}
	wantNames := slices.Clone(names)
	slices.Sort(wantNames)
	vrf := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Networks ambiguity prerequisite"})
	var stepCount int
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	model := networkDefinitionFixtureModel(fabric, vrfName, names)
	config := networksConfigForStep(t, &stepCount, "ambiguous_recovery", vrf, model)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/networks"
	var injectLoss atomic.Bool
	var trace struct {
		sync.Mutex
		active        bool
		createBatches [][]string
		exactReads    map[string]int
		otherWrites   []string
		lostResponse  bool
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		path := req.URL.EscapedPath()
		if !trace.active || !strings.HasPrefix(path, fabricPath+"/") {
			return false
		}
		if req.Method == http.MethodGet && strings.HasPrefix(path, createPath+"/") {
			name := strings.TrimPrefix(path, createPath+"/")
			if trace.exactReads == nil {
				trace.exactReads = make(map[string]int)
			}
			trace.exactReads[name]++
			return false
		}
		if req.Method == http.MethodPost && path == createPath {
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			var batch struct {
				Networks []struct {
					Name string `json:"networkName"`
				} `json:"networks"`
			}
			if err != nil || json.Unmarshal(body, &batch) != nil {
				trace.createBatches = append(trace.createBatches, []string{"<malformed>"})
			} else {
				requested := make([]string, 0, len(batch.Networks))
				for _, item := range batch.Networks {
					requested = append(requested, item.Name)
				}
				trace.createBatches = append(trace.createBatches, requested)
			}
			return false
		}
		if req.Method == http.MethodPost && !strings.HasSuffix(path, "/query") || req.Method == http.MethodPut || req.Method == http.MethodDelete {
			trace.otherWrites = append(trace.otherWrites, req.Method+" "+strings.TrimPrefix(path, fabricPath))
		}
		return false
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if !trace.active || resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != createPath ||
			resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices || !injectLoss.CompareAndSwap(true, false) {
			return nil
		}
		trace.lostResponse = true
		replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"fixture lost create response"}`))
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	startFailure := func() {
		trace.Lock()
		defer trace.Unlock()
		trace.active = true
		trace.lostResponse = false
		trace.createBatches, trace.otherWrites = nil, nil
		trace.exactReads = make(map[string]int)
		injectLoss.Store(true)
	}
	verifyFailure := func() {
		trace.Lock()
		defer trace.Unlock()
		trace.active = false
		if injectLoss.Load() || !trace.lostResponse {
			t.Fatal("fixture did not replace the accepted create response with an ambiguous transport failure")
		}
		if len(trace.createBatches) != 1 || !slices.Equal(trace.createBatches[0], wantNames) {
			t.Fatalf("ambiguous create did not submit the exact expected definition batch: %v", trace.createBatches)
		}
		if len(trace.otherWrites) != 0 {
			t.Fatalf("ambiguous create continued into a mutation before resolving survivors: %v", trace.otherWrites)
		}
		for _, name := range wantNames {
			if trace.exactReads[url.PathEscape(name)] == 0 && trace.exactReads[name] == 0 {
				t.Fatalf("ambiguous create omitted exact survivor read for %q: %v", name, trace.exactReads)
			}
			definition, err := readNetworkDefinitionForTest(client, fabric, name)
			if err != nil {
				t.Fatal(err)
			}
			if definition.FabricName != fabric || definition.NetworkName != name || definition.VrfName != vrfName || definition.DisplayName != model.Networks[name].DisplayName {
				t.Fatalf("ambiguous survivor %q did not retain its exact definition identity", name)
			}
		}
		if len(trace.exactReads) != len(wantNames) {
			t.Fatalf("ambiguous create performed exact reads outside the requested identities: %v", trace.exactReads)
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, names...), checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig},
			{
				Config: config, PreConfig: startFailure,
				ExpectError: regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern("Network definition create failed") + `.*` + vrfsWrappedDiagnosticPattern(names[0])),
			},
			{
				Config: config, PreConfig: func() { verifyFailure() },
				Check: resource.ComposeTestCheckFunc(
					checkNetworkDefinitionMembership(client, "nd_networks.ambiguous_recovery", model),
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccNetworksResourceCreateCollectionRejectionOwnership(t *testing.T) {
	testAccNetworksCollectionRejectionOwnership(t, false, false)
}

func TestAccNetworksResourceUpdateCollectionRejectionOwnership(t *testing.T) {
	testAccNetworksCollectionRejectionOwnership(t, true, false)
}

func TestAccNetworksResourceUpdateCollectionRetryRejectionOwnership(t *testing.T) {
	testAccNetworksCollectionRejectionOwnership(t, true, true)
}

func testAccNetworksCollectionRejectionOwnership(t *testing.T, update, loseFirstResponse bool) {
	t.Helper()
	attempts := 1
	if loseFirstResponse {
		attempts++
	}
	t.Setenv("ND_MAX_RETRIES", strconv.Itoa(attempts-1))
	cfg := helper.GetConfig("global")
	leaf, _, otherLeaf, _ := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, owned, competing := "TF_ACC_NET_REJ_VRF_"+suffix, "TF_ACC_NET_REJ_A_"+suffix, "TF_ACC_NET_REJ_B_"+suffix
	const label = "collection_rejection"
	const address = "nd_networks." + label
	const foreignDisplay, wantedDisplay = "CompetingNetwork", "RequestedNetwork"
	display := foreignDisplay
	if loseFirstResponse {
		display = wantedDisplay
	}
	vrf := vrfsAttachmentModel(fabric, vrfName, leaf, true, "", false, true)
	var stepCount int
	prerequisite := networksPrerequisiteConfigForStep(t, &stepCount, vrf)
	initial := prerequisite
	var baseline *resource_networks.NDFCNetworksModel
	if update {
		baseline = networkDefinitionFixtureModel(fabric, vrfName, []string{owned})
		initial = networksConfigForStep(t, &stepCount, label, vrf, baseline)
	}
	names := []string{competing}
	if update {
		names = append(names, owned)
	}
	model := networkDefinitionFixtureModel(fabric, vrfName, names)
	helper.UpdateNetwork(&model, competing, func(value *resource_networks.NDFCNetworksValue) {
		value.DisplayName = wantedDisplay
		value.Deploy = true
		value.Attachments = map[string]resource_networks.NDFCAttachmentsValue{leaf: {}}
	})
	requested := networksConfigForStep(t, &stepCount, label, vrf, model)

	workDir := t.TempDir()
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/networks"
	competingPath := createPath + "/" + url.PathEscape(competing)
	removePath := fabricPath + "/networkActions/remove"
	const (
		rejecting = iota + 1
		checkingCollision
		destroyingOwned
	)
	var trace struct {
		sync.Mutex
		phase, posts, recoveryReads, collisionReads int
		preflightAbsent, upstreamAccepted, rejected bool
		unexpectedWrites                            []string
		removes                                     [][]string
		fixture                                     networksDefinitionResponse
		exactBody                                   []byte
		failure                                     error
	}
	rememberCompeting := func(result []byte) error {
		var outcome struct {
			Results []struct {
				Name   string `json:"networkName"`
				Status string `json:"status"`
				ID     *int64 `json:"networkId"`
			} `json:"results"`
		}
		if err := json.Unmarshal(result, &outcome); err != nil || len(outcome.Results) != 1 ||
			outcome.Results[0].Name != competing || outcome.Results[0].Status != "success" {
			return fmt.Errorf("controller did not confirm create of the exact competing Network")
		}
		row, raw, err := readNetworkRejectionFixture(client, fabric, competing)
		if err != nil {
			return err
		}
		if row.NetworkID == nil || *row.NetworkID < 1 || row.FabricName != fabric || row.NetworkName != competing ||
			row.VrfName != vrfName || row.DisplayName != display || row.NetworkType == "" || row.NetworkMode != "layer3" ||
			outcome.Results[0].ID != nil && *outcome.Results[0].ID != *row.NetworkID {
			return fmt.Errorf("competing Network readback did not match the acknowledged fixture identity")
		}
		trace.fixture, trace.exactBody = row, raw
		return nil
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		path := req.URL.EscapedPath()
		if trace.phase == 0 || !strings.HasPrefix(path, fabricPath+"/") {
			return false
		}
		if req.Method == http.MethodGet && path == competingPath {
			if trace.phase == rejecting && trace.rejected {
				trace.recoveryReads++
			}
			if trace.phase == checkingCollision {
				trace.collisionReads++
			}
			return false
		}
		if req.Method == http.MethodPost && path == createPath && trace.phase == rejecting {
			trace.posts++
			raw, err := readNetworkPortRequest(req)
			var body struct {
				Networks []resource_networks.NDFCNetworksValue `json:"networks"`
			}
			if !trace.preflightAbsent || trace.posts > attempts || err != nil || json.Unmarshal(raw, &body) != nil || len(body.Networks) != 1 ||
				body.Networks[0].FabricName != fabric || body.Networks[0].NetworkName != competing ||
				body.Networks[0].VrfName != vrfName || body.Networks[0].DisplayName != wantedDisplay || body.Networks[0].NetworkMode != "layer3" || body.Networks[0].NetworkType == "" {
				trace.failure = fmt.Errorf("unexpected Network create request during collection rejection")
				http.Error(w, "unexpected fixture collection request", http.StatusInternalServerError)
				return true
			}
			if loseFirstResponse && trace.posts == 1 {
				return false
			}
			if !loseFirstResponse {
				// Preflight saw an authentic 404. Insert the other actor's
				// exact definition now, before rejecting the Terraform POST.
				trace.failure = func() error {
					ctx, cancel := context.WithTimeout(req.Context(), acceptanceReadTimeout)
					defer cancel()
					payload, err := json.Marshal(map[string]any{"networks": []map[string]string{{
						"fabricName": fabric, "networkName": competing, "vrfName": vrfName,
						"networkType": body.Networks[0].NetworkType, "networkMode": "layer3", "displayName": foreignDisplay,
					}}})
					if err != nil {
						return err
					}
					create := api.NewNetworkAPI(client, fabric).Definitions()
					// The provider holds its CRUD lock while the proxy sees
					// the collection POST. Send the external actor directly.
					opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
					result, err := client.Post(create.PostUrl(), string(payload), opts.Mods(payload)...)
					if err != nil {
						return err
					}
					return rememberCompeting([]byte(result.Raw))
				}()
				if trace.failure != nil {
					http.Error(w, "competing Network fixture could not be created", http.StatusInternalServerError)
					return true
				}
			}
			trace.rejected = true
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "fixture rejects Network collection"})
			return true
		}
		if req.Method == http.MethodPost && path == removePath && trace.phase == destroyingOwned {
			raw, err := readNetworkPortRequest(req)
			var body struct {
				Names []string `json:"networkNames"`
			}
			if update && err == nil && json.Unmarshal(raw, &body) == nil && slices.Equal(body.Names, []string{owned}) {
				trace.removes = append(trace.removes, body.Names)
				return false
			}
		}
		if req.Method == http.MethodPost && !strings.HasSuffix(path, "/query") || req.Method == http.MethodPut || req.Method == http.MethodDelete {
			trace.unexpectedWrites = append(trace.unexpectedWrites, req.Method+" "+strings.TrimPrefix(path, fabricPath))
			http.Error(w, "fixture blocked unexpected mutation during Network collection rejection", http.StatusBadRequest)
			return true
		}
		return false
	}, func(resp *http.Response) error {
		trace.Lock()
		defer trace.Unlock()
		if trace.phase != rejecting {
			return nil
		}
		path := resp.Request.URL.EscapedPath()
		if resp.Request.Method == http.MethodGet && path == competingPath && resp.StatusCode == http.StatusNotFound && trace.posts == 0 {
			trace.preflightAbsent = true
		}
		if !loseFirstResponse || resp.Request.Method != http.MethodPost || path != createPath {
			return nil
		}
		if resp.StatusCode != http.StatusMultiStatus {
			trace.failure = fmt.Errorf("upstream did not return a collection multi-status for accepted create")
			return trace.failure
		}
		raw, err := io.ReadAll(resp.Body)
		if err == nil {
			err = rememberCompeting(raw)
		}
		if err != nil {
			trace.failure = err
			return err
		}
		trace.upstreamAccepted = true
		replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"fixture lost the accepted Network collection response"}`))
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The acceptance proxy uses a loopback TLS certificate.

	checkCompeting := func() error {
		trace.Lock()
		want, fixture := trace.exactBody, trace.fixture
		trace.Unlock()
		_, raw, err := readNetworkRejectionFixture(client, fabric, competing)
		if err != nil {
			return err
		}
		if len(want) == 0 || !bytes.Equal(raw, want) {
			return fmt.Errorf("competing Network definition changed from the exact acknowledged readback")
		}
		ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
		defer cancel()
		rows, err := readNetworkImportFixtureRows(ctx, client, fixture, []string{leaf, otherLeaf})
		if err != nil {
			return err
		}
		if !networkImportFixtureRowsTerminal(rows) {
			return fmt.Errorf("competing Network has an active or pending attachment")
		}
		return nil
	}
	var competingCleaned bool
	var prerequisiteVNI int64
	savePrerequisite := resource.ComposeTestCheckFunc(
		checkVRFAttachment(client, fabric, vrfName, leaf, true, "", "deployed"),
		func(_ *terraform.State) error {
			row, err := readVRFDefinitionForTest(client, fabric, vrfName)
			if err != nil {
				return err
			}
			if row.VRFID == nil || row.FabricName != fabric || row.VRFName != vrfName {
				return fmt.Errorf("fixture prerequisite did not return its exact VRF identity")
			}
			prerequisiteVNI = *row.VRFID
			return nil
		},
	)
	cleanupCompeting := func() error {
		trace.Lock()
		fixture := trace.fixture
		trace.Unlock()
		if fixture.NetworkID == nil {
			return nil
		}
		if err := verifyNetworkImportFixture(client, fixture); err != nil {
			if errors.Is(err, ndapi.ErrNotFound) {
				return nil
			}
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
		defer cancel()
		rows, err := readNetworkImportFixtureRows(ctx, client, fixture, []string{leaf, otherLeaf})
		if err != nil {
			return err
		}
		if !networkImportFixtureRowsTerminal(rows) {
			return fmt.Errorf("refusing to remove the competing fixture with active or pending attachment rows")
		}
		return removeUnownedNetworkFixture(client, fabric, competing, vrfName, display)
	}
	t.Cleanup(func() {
		if err := cleanupCompeting(); err != nil {
			t.Errorf("verify disposable competing Network before cleanup: %v", err)
			return
		}
		// If Terraform destroy aborted because the disposable competitor still
		// referred to the prerequisite, clean only the exact observed VRF.
		if competingCleaned || !t.Failed() || prerequisiteVNI == 0 {
			return
		}
		if err := checkNetworksAbsent(client, fabric, owned, competing)(nil); err != nil {
			t.Error(err)
			return
		}
		left, err := readVRFDefinitionForTest(client, fabric, vrfName)
		if errors.Is(err, ndapi.ErrNotFound) {
			return
		}
		if err != nil || left.VRFName != vrfName || left.FabricName != fabric || left.VRFID == nil || *left.VRFID != prerequisiteVNI {
			t.Error("cannot verify exact prerequisite VRF identity for fallback cleanup")
			return
		}
		cleanupVRFTestFixtures(t, client, fabric, []string{vrfName}, []string{leaf, otherLeaf})
	})
	var before networkCollectionRejectionState
	startFault := func() {
		var err error
		before, err = readNetworkCollectionRejectionState(workDir, label)
		if err != nil || before.present != update {
			t.Fatalf("read prior Networks fixture state before rejection: present=%t, error=%v", before.present, err)
		}
		trace.Lock()
		defer trace.Unlock()
		trace.phase = rejecting
	}
	checkState := func() {
		after, err := readNetworkCollectionRejectionState(workDir, label)
		if err != nil {
			t.Fatal(err)
		}
		if before.present != after.present || before.id != after.id || !bytes.Equal(before.networks, after.networks) || !bytes.Equal(before.private, after.private) {
			t.Fatal("terminal Network collection rejection changed Terraform ownership or private state")
		}
	}
	checkRejection := func() {
		trace.Lock()
		posts, recoveryReads, failure := trace.posts, trace.recoveryReads, trace.failure
		writes := slices.Clone(trace.unexpectedWrites)
		exercised := trace.preflightAbsent && trace.rejected && trace.upstreamAccepted == loseFirstResponse
		trace.phase = checkingCollision
		trace.Unlock()
		if !exercised || posts != attempts || recoveryReads != 0 || len(writes) != 0 || failure != nil {
			t.Fatalf("collection rejection trace mismatch: exercised=%t posts=%d recovery reads=%d writes=%v error=%v", exercised, posts, recoveryReads, writes, failure)
		}
		checkState()
		if err := checkCompeting(); err != nil {
			t.Fatal(err)
		}
	}
	checkCollision := func() {
		trace.Lock()
		reads, writes := trace.collisionReads, slices.Clone(trace.unexpectedWrites)
		trace.phase = 0
		trace.Unlock()
		if reads == 0 || len(writes) != 0 {
			t.Fatalf("collision did not stop before writes: exact reads=%d, writes=%v", reads, writes)
		}
		checkState()
	}
	collision := fmt.Sprintf("Network %q already exists in fabric %q; import it before managing it", competing, fabric)
	if update {
		collision = fmt.Sprintf("Network %q already exists in fabric %q but is not owned by this resource; import it before managing it", competing, fabric)
	}
	rejection := regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern("Network definition create failed") + `.*StatusCode\s+400`)
	steps := []resource.TestStep{{Config: prerequisite, Check: savePrerequisite}}
	if update {
		steps = append(steps, resource.TestStep{
			Config: initial,
			Check:  checkNetworkDefinitionMembership(client, address, baseline),
		})
	}
	steps = append(steps,
		resource.TestStep{Config: requested, PreConfig: startFault, ExpectError: rejection},
		resource.TestStep{Config: requested, PreConfig: checkRejection, ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(collision))},
		resource.TestStep{Config: initial, PreConfig: checkCollision, PlanOnly: true},
		resource.TestStep{
			Config: prerequisite,
			PreConfig: func() {
				trace.Lock()
				defer trace.Unlock()
				trace.phase = destroyingOwned
			},
			Check: func(state *terraform.State) error {
				trace.Lock()
				removes, writes := trace.removes, slices.Clone(trace.unexpectedWrites)
				trace.phase = 0
				trace.Unlock()
				if update && !oneNetworkBatch(removes, []string{owned}) || !update && len(removes) != 0 || len(writes) != 0 {
					return fmt.Errorf("Network destroy after rejection sent removes=%v and unexpected writes=%v", removes, writes)
				}
				if err := checkNetworksAbsent(client, fabric, owned)(state); err != nil {
					return err
				}
				if err := checkCompeting(); err != nil {
					return err
				}
				if err := cleanupCompeting(); err != nil {
					return err
				}
				competingCleaned = true
				return checkNetworksAbsent(client, fabric, competing)(state)
			},
		},
	)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, []string{leaf, otherLeaf})
			if err := checkNetworksAbsent(client, fabric, owned, competing)(nil); err != nil {
				t.Fatal(err)
			}
		},
		WorkingDir:               workDir,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, owned, competing), checkVRFsAbsent(client, fabric, vrfName)),
		Steps:                    steps,
	})
}

func readNetworkRejectionFixture(client *nd.Client, fabric, name string) (networksDefinitionResponse, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
	defer cancel()
	request := api.NewNetworkAPI(client, fabric).Definition(name)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	raw, err := client.GetRawJson(request.GetUrl(), opts.Mods(nil)...)
	err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), raw, err)
	if err != nil {
		return networksDefinitionResponse{}, nil, err
	}
	var row networksDefinitionResponse
	if err := json.Unmarshal(raw, &row); err != nil {
		return networksDefinitionResponse{}, nil, fmt.Errorf("competing Network readback was malformed")
	}
	return row, raw, nil
}

type networkCollectionRejectionState struct {
	present  bool
	id       string
	networks json.RawMessage
	private  []byte
}

func readNetworkCollectionRejectionState(workDir, label string) (networkCollectionRejectionState, error) {
	var state networkCollectionRejectionState
	paths, err := filepath.Glob(filepath.Join(workDir, "work*", "terraform.tfstate"))
	if err != nil || len(paths) != 1 {
		return state, fmt.Errorf("expected one private Networks acceptance state file, found %d", len(paths))
	}
	raw, err := os.ReadFile(paths[0])
	if err != nil {
		return state, fmt.Errorf("could not read the private Networks acceptance state file")
	}
	var stateFile struct {
		Resources []struct {
			Mode, Type, Name string
			Instances        []struct {
				Status     string
				Attributes struct {
					ID       string
					Networks json.RawMessage
				}
				Private []byte
			}
		}
	}
	if err := json.Unmarshal(raw, &stateFile); err != nil {
		return state, fmt.Errorf("could not decode the private Networks acceptance state file")
	}
	for _, resource := range stateFile.Resources {
		if resource.Mode != "managed" || resource.Type != "nd_networks" || resource.Name != label {
			continue
		}
		if state.present || len(resource.Instances) != 1 || resource.Instances[0].Status != "" {
			return state, fmt.Errorf("unexpected or tainted Networks resource instance after terminal rejection")
		}
		instance := resource.Instances[0]
		var networks bytes.Buffer
		if err := json.Compact(&networks, instance.Attributes.Networks); err != nil {
			return state, fmt.Errorf("could not decode exact Networks attributes from fixture state")
		}
		state = networkCollectionRejectionState{present: true, id: instance.Attributes.ID, networks: networks.Bytes(), private: instance.Private}
	}
	return state, nil
}

func TestAccNetworksResourceDecidedSchemaRules(t *testing.T) {
	resourceSchema := resource_networks.NetworksResourceSchema(context.Background())
	networksAttribute, ok := resourceSchema.Attributes["networks"].(frameworkschema.MapNestedAttribute)
	if !ok {
		t.Fatal("Networks schema does not expose the expected networks map")
	}
	for _, removed := range []string{"route_target_auto", "ingress_replication"} {
		if _, exists := networksAttribute.NestedObject.Attributes[removed]; exists {
			t.Fatalf("Networks schema still exposes deferred field %q", removed)
		}
	}

	const label = "decided_schema_rules"
	const address = "nd_networks." + label
	const description = "Network schema prerequisite"
	cfg := helper.GetConfig("global")
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_SCHEMA_VRF_" + suffix
	low, high := "TF_ACC_NET_SCHEMA_LOW_"+suffix, "TF_ACC_NET_SCHEMA_HIGH_"+suffix
	vrf := vrfsDefinitionModel(fabric, map[string]string{vrfName: description})
	var stepCount int
	base := networkDefinitionFixtureModel(fabric, vrfName, []string{low})
	invalidConfig := networksConfigForStep(t, &stepCount, label, vrf, base)
	anchor := fmt.Sprintf("      vrf_name = %q", vrfName)
	const mode = "      network_mode = \"layer3\"\n"
	if strings.Count(invalidConfig, anchor) != 1 || strings.Count(invalidConfig, mode) != 1 {
		t.Fatal("schema fixture does not have exactly one Network VRF and mode field")
	}
	// The renderer uses typed fixtures. Add invalid HCL one attribute at a time to
	// exercise Terraform's schema and validators without applying controller changes.
	const readOnly = "Invalid Configuration for Read-Only Attribute"
	const invalid = "Invalid Attribute Value"
	negatives := []struct{ field, value, diagnostic string }{
		{"network_mode", "", "Incorrect attribute value type"},
		{"network_mode", "null", "Missing Configuration for Required Attribute"},
		{"network_mode", `"layer2"`, invalid},
		{"network_mode", `"unsupported"`, invalid},
		{"attachments.switch_ports", `[{ port = "Ethernet1/1" }]`, "Incorrect attribute value type"},
		{"network_status", `"deployed"`, readOnly},
		{"attachments.vlan", "200", readOnly},
		{"attachments.attached", "true", readOnly},
		{"attachments.attach_state", `"deployed"`, readOnly},
		{"attachments.switch_name", `"leaf"`, readOnly},
		{"network_id", "0", invalid},
		{"network_id", "16777215", invalid},
		{"vlan_id", "1", invalid},
		{"vlan_id", "4095", invalid},
		{"mtu", "67", invalid},
		{"mtu", "9217", invalid},
		{"routing_tag", "-1", invalid},
		{"dhcp_relay_loopback_id", "-1", invalid},
		{"dhcp_relay_loopback_id", "1024", invalid},
		{"igmp_version", "1", invalid},
		{"igmp_version", "4", invalid},
		{"l2_netflow_monitor", strconv.Quote(strings.Repeat("a", 64)), invalid},
		{"vlan_name", strconv.Quote(strings.Repeat("a", 129)), invalid},
		{"dhcp_servers", fmt.Sprintf(`[{server_address = "192.0.2.7", server_vrf = %q}]`, strings.Repeat("a", 33)), invalid},
		{"vrf_name", strconv.Quote(strings.Repeat("a", 95)), invalid},
	}
	definitionPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/networks"
	var trace struct {
		sync.Mutex
		validation       bool
		rejectedRequests []string
		creates, updates []resource_networks.NDFCNetworksValue
		invalidWrite     bool
	}
	trace.validation = true
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		if trace.validation {
			trace.rejectedRequests = append(trace.rejectedRequests, req.Method+" "+req.URL.EscapedPath())
			writeVRFsProxyJSON(w, http.StatusServiceUnavailable, map[string]string{"message": "schema validation must run without controller requests"})
			return true
		}
		create := req.Method == http.MethodPost && req.URL.EscapedPath() == definitionPath
		update := req.Method == http.MethodPut && strings.HasPrefix(req.URL.EscapedPath(), definitionPath+"/")
		if !create && !update {
			return false
		}
		payload, err := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(payload))
		if err != nil {
			trace.invalidWrite = true
			return false
		}
		if create {
			// The API create envelope is an array, while the Terraform model is a map.
			var wire struct {
				Networks []resource_networks.NDFCNetworksValue
			}
			trace.invalidWrite = trace.invalidWrite || json.Unmarshal(payload, &wire) != nil
			trace.creates = append(trace.creates, wire.Networks...)
		} else {
			var wire resource_networks.NDFCNetworksValue
			trace.invalidWrite = trace.invalidWrite || json.Unmarshal(payload, &wire) != nil
			trace.updates = append(trace.updates, wire)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	checkNoRequests := func() {
		trace.Lock()
		defer trace.Unlock()
		if len(trace.rejectedRequests) != 0 {
			t.Fatalf("invalid schema plans made controller requests: %v", trace.rejectedRequests)
		}
	}
	steps := make([]resource.TestStep, 0, len(negatives)+3)
	for _, negative := range negatives {
		field := negative.field
		line := fmt.Sprintf("      %s = %s", field, negative.value)
		if nested, ok := strings.CutPrefix(field, "attachments."); ok {
			field = nested
			line = fmt.Sprintf("      attachments = { SIMLEAF = { %s = %s } }", nested, negative.value)
		}
		replacement := anchor + "\n" + line
		if field == "vrf_name" {
			replacement = line
		}
		config := strings.Replace(invalidConfig, anchor, replacement, 1)
		if field == "network_mode" {
			replacement := line + "\n"
			if negative.value == "" {
				replacement = ""
			}
			config = strings.Replace(invalidConfig, mode, replacement, 1)
		}
		diagnostic := vrfsWrappedDiagnosticPattern(negative.diagnostic)
		if field == "network_mode" && negative.value == "" {
			diagnostic += `(?s:.*?)` + vrfsWrappedDiagnosticPattern(`attribute "network_mode" is required`)
		} else if negative.diagnostic != readOnly {
			diagnostic += `(?s:.*?)` + regexp.QuoteMeta(field)
		}
		steps = append(steps, resource.TestStep{
			Config: config, PlanOnly: true, PreConfig: checkNoRequests,
			ExpectError: regexp.MustCompile(diagnostic),
		})
	}
	model := networkDefinitionFixtureModel(fabric, vrfName, []string{low, high})
	for name, values := range map[string][2]int64{low: {68, 0}, high: {9216, 1023}} {
		definition := model.Networks[name]
		definition.L3Data.Mtu = int64Ptr(values[0])
		definition.L3Data.FabricData.DhcpRelayLoopbackId = int64Ptr(values[1])
		model.Networks[name] = definition
	}
	initial := networksConfigForStep(t, &stepCount, label, vrf, model)
	updated := networkDefinitionFixtureModel(fabric, vrfName, nil)
	for name, definition := range model.Networks {
		updated.Networks[name] = definition
	}
	changed := updated.Networks[low]
	changed.L2Data.VlanName = "NETWORK_SCHEMA_VLAN"
	updated.Networks[low] = changed
	edited := networksConfigForStep(t, &stepCount, label, vrf, updated)
	checkBody := func(body resource_networks.NDFCNetworksValue, model *resource_networks.NDFCNetworksModel) error {
		want, found := model.Networks[body.NetworkName]
		if !found || body.NetworkMode != "layer3" || body.L2Data.VlanName != want.L2Data.VlanName ||
			body.L3Data.Mtu == nil || *body.L3Data.Mtu != *want.L3Data.Mtu ||
			body.L3Data.FabricData.DhcpRelayLoopbackId == nil || *body.L3Data.FabricData.DhcpRelayLoopbackId != *want.L3Data.FabricData.DhcpRelayLoopbackId {
			return fmt.Errorf("Network %q did not carry the layer3 mode and configured schema edges: mode=%q l3Data=%+v", body.NetworkName, body.NetworkMode, body.L3Data)
		}
		return nil
	}
	checkPositive := func(expected *resource_networks.NDFCNetworksModel, wantUpdate bool) resource.TestCheckFunc {
		return func(state *terraform.State) error {
			trace.Lock()
			creates, updates, invalidWrite := trace.creates, trace.updates, trace.invalidWrite
			trace.creates, trace.updates = nil, nil
			trace.Unlock()
			if invalidWrite || !wantUpdate && (len(creates) != 2 || len(updates) != 0 || creates[0].NetworkName == creates[1].NetworkName) ||
				wantUpdate && (len(creates) != 0 || len(updates) != 1 || updates[0].NetworkName != low) {
				return fmt.Errorf("unexpected schema write scope: creates=%d updates=%d invalid=%t", len(creates), len(updates), invalidWrite)
			}
			for _, body := range append(creates, updates...) {
				if err := checkBody(body, expected); err != nil {
					return err
				}
			}
			if err := checkNetworkDefinitionMembership(client, address, expected)(state); err != nil {
				return err
			}
			stateResource := state.RootModule().Resources[address]
			if stateResource == nil || stateResource.Primary == nil {
				return fmt.Errorf("missing Networks state for schema assertions")
			}
			for _, name := range []string{low, high} {
				for _, removed := range []string{"route_target_auto", "ingress_replication"} {
					if _, exists := stateResource.Primary.Attributes["networks."+name+"."+removed]; exists {
						return fmt.Errorf("Networks state still exposes deferred field %q for %q", removed, name)
					}
				}
				opts := ndapi.APIOptions{DisablePayloadLog: true}
				ctx, cancel := context.WithTimeout(context.Background(), acceptanceReadTimeout)
				opts.Context = ctx
				request := api.NewNetworkAPI(client, fabric).Definition(name)
				body, err := request.Get(opts.Mods(nil)...)
				cancel()
				if err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), body, err); err != nil {
					return err
				}
				var row resource_networks.NDFCNetworksValue
				if err := json.Unmarshal(body, &row); err != nil {
					return err
				}
				if row.NetworkName != name {
					return fmt.Errorf("schema readback for %q returned %q", name, row.NetworkName)
				}
				if err := checkBody(row, expected); err != nil {
					return err
				}
				if err := resource.TestCheckResourceAttr(address, "networks."+name+".network_mode", "layer3")(state); err != nil {
					return err
				}
			}
			return nil
		}
	}
	steps = append(steps,
		resource.TestStep{Config: initial, PreConfig: func() {
			checkNoRequests()
			trace.Lock()
			defer trace.Unlock()
			trace.validation = false
		}, Check: checkPositive(model, false)},
		resource.TestStep{Config: edited, Check: checkPositive(updated, true)},
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "networks") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, low, high), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: steps,
	})
}

func TestAccNetworksResourceSharedVRFNetworkDeployLockVRFFirst(t *testing.T) {
	testAccNetworksSharedDeployLock(t, "nd_vrfs")
}

func TestAccNetworksResourceSharedVRFNetworkDeployLockNetworkFirst(t *testing.T) {
	testAccNetworksSharedDeployLock(t, "nd_networks")
}

const (
	sharedVRFPreview     = "/vrfActions/preview"
	sharedVRFDeploy      = "/vrfActions/deploy"
	sharedNetworkDeploy  = "/networkActions/deploy"
	sharedNetworkPreview = "/networkActions/preview"
)

type sharedDeployLockServer struct {
	tfprotov6.ProviderServer
	trace *sharedDeployLockTrace
}

func (server sharedDeployLockServer) ApplyResourceChange(ctx context.Context, req *tfprotov6.ApplyResourceChangeRequest) (*tfprotov6.ApplyResourceChangeResponse, error) {
	trace := server.trace
	if !trace.active.Load() || (req.TypeName != "nd_vrfs" && req.TypeName != "nd_networks") {
		return server.ProviderServer.ApplyResourceChange(ctx, req)
	}
	plannedNull, err := req.PlannedState.IsNull()
	if err != nil {
		return nil, err
	}
	if plannedNull {
		// Permit Terraform's cleanup if an earlier RPC fails before Check runs.
		trace.end()
		return server.ProviderServer.ApplyResourceChange(ctx, req)
	}

	trace.mu.Lock()
	trace.applyCalls[req.TypeName]++
	trace.mu.Unlock()
	if req.TypeName != trace.first {
		// Both Terraform RPCs must be in flight. Delay the follower's entry
		// into the actual provider until the holder reaches its submission.
		if err := trace.wait(ctx, trace.firstSubmission, "holder submission"); err != nil {
			trace.problem(err.Error())
			return nil, err
		}
		trace.record(req.TypeName + " Apply delegated")
	}
	return server.ProviderServer.ApplyResourceChange(ctx, req)
}

type sharedDeployLockTrace struct {
	mu               sync.Mutex
	active           atomic.Bool
	first, follower  string
	firstEndpoint    string
	firstSubmission  chan struct{}
	followerFabric   chan struct{}
	stop             chan struct{}
	stopOnce         sync.Once
	firstSeen        sync.Once
	followerSeen     sync.Once
	fabricPath       string
	vrfName, vrfLeaf string
	network, netLeaf string
	applyCalls       map[string]int
	events, problems []string
	vrfDeployed      bool
	vrfAttached      bool
	vrfPages         sharedVRFAttachmentPages
	networkDeployed  bool
	networkAttached  bool
}

func (trace *sharedDeployLockTrace) end() {
	trace.active.Store(false)
	trace.stopOnce.Do(func() { close(trace.stop) })
}

func (trace *sharedDeployLockTrace) record(event string) {
	trace.mu.Lock()
	defer trace.mu.Unlock()
	trace.events = append(trace.events, event)
}

func (trace *sharedDeployLockTrace) problem(problem string) {
	trace.mu.Lock()
	defer trace.mu.Unlock()
	trace.problems = append(trace.problems, problem)
}

func (trace *sharedDeployLockTrace) wait(ctx context.Context, event <-chan struct{}, description string) error {
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	select {
	case <-event:
		return nil
	case <-trace.stop:
		return fmt.Errorf("test stopped while waiting for %s", description)
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return fmt.Errorf("timed out waiting for %s", description)
	}
}

func testAccNetworksSharedDeployLock(t *testing.T, first string) {
	t.Helper()
	cfg, client, netLeaf := vrfsLifecycleSetup(t)
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || cfg.ND.Switches[1] == netLeaf {
		t.Skip("shared deployment lock requires two distinct fixture leaves")
	}
	vrfLeaf := cfg.ND.Switches[1]
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	prerequisiteName, vrfName, network := "TF_ACC_SHARED_PREREQ_"+suffix, "TF_ACC_SHARED_VRF_"+suffix, "TF_ACC_SHARED_NET_"+suffix
	const networkAddress = "nd_networks.shared_lock_network"
	const vrfAddress = "nd_vrfs.shared_lock_vrf"
	const prerequisiteAddress = "nd_vrfs.network_prerequisite"
	prerequisite := vrfsAttachmentModel(fabric, prerequisiteName, netLeaf, true, "", false, true)
	var stepCount int
	prerequisiteConfig := networksPrerequisiteConfigForStep(t, &stepCount, prerequisite)
	render := func(deploy bool) string {
		stepCount++
		independent := vrfsAttachmentModel(fabric, vrfName, vrfLeaf, true, "", false, deploy)
		networks := networksDefinitionModel(fabric, network, prerequisiteName, network, deploy,
			map[string]resource_networks.NDFCAttachmentsValue{netLeaf: {}})
		var config *string
		helper.GetTFConfigWithSingleResource(fmt.Sprintf("%s_%d", t.Name(), stepCount), map[string]string{
			"RscName": "network_prerequisite,shared_lock_vrf,shared_lock_network", "UseProviderVariables": "true",
			"NetworksDependsOn": prerequisiteAddress,
		}, []interface{}{prerequisite, independent, networks}, &config)
		return *config
	}
	staged, desired := render(false), render(true)
	trace := &sharedDeployLockTrace{
		first: first, follower: "nd_vrfs", firstEndpoint: sharedNetworkDeploy,
		firstSubmission: make(chan struct{}), followerFabric: make(chan struct{}), stop: make(chan struct{}),
		fabricPath: "/api/v1/manage/fabrics/" + url.PathEscape(fabric),
		vrfName:    vrfName, vrfLeaf: vrfLeaf, network: network, netLeaf: netLeaf,
		applyCalls: make(map[string]int),
	}
	if first == "nd_vrfs" {
		trace.follower, trace.firstEndpoint = "nd_networks", sharedVRFDeploy
	}
	proxy := vrfsAcceptanceProxy(t, cfg, trace.intercept, trace.observe)
	t.Cleanup(trace.end)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Existing acceptance proxy's loopback TLS certificate.
	factories := map[string]func() (tfprotov6.ProviderServer, error){
		"nd": func() (tfprotov6.ProviderServer, error) {
			server, err := testAccProtoV6ProviderFactories["nd"]()
			if err != nil {
				return nil, err
			}
			return sharedDeployLockServer{ProviderServer: server, trace: trace}, nil
		},
	}
	checkRows := func(status string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			checkVRFAttachment(client, fabric, prerequisiteName, netLeaf, true, "", "deployed"),
			checkVRFAttachment(client, fabric, vrfName, vrfLeaf, true, "", status),
			checkNetworkAttachment(client, fabric, network, netLeaf, true, status),
			resource.TestCheckResourceAttr(vrfAddress, "vrfs."+vrfName+".attach_list."+vrfLeaf+".attach_state", status),
			resource.TestCheckResourceAttr(networkAddress, "networks."+network+".attachments."+netLeaf+".attach_state", status),
		)
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchReady(t, client, fabric, netLeaf)
			if err := checkNetworksAbsent(client, fabric, network)(nil); err != nil {
				t.Fatal(err)
			}
			if err := checkVRFsAbsent(client, fabric, prerequisiteName, vrfName)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: factories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, network), checkVRFsAbsent(client, fabric, prerequisiteName, vrfName),
		),
		Steps: []resource.TestStep{
			{Config: prerequisiteConfig, Check: checkVRFAttachment(client, fabric, prerequisiteName, netLeaf, true, "", "deployed")},
			{Config: staged, Check: checkRows("pending")},
			{Config: desired, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(prerequisiteAddress, plancheck.ResourceActionNoop),
				plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionUpdate),
				plancheck.ExpectResourceAction(networkAddress, plancheck.ResourceActionUpdate),
				vrfsPlanCheckFunc(func() { trace.active.Store(true) }),
			}}, Check: resource.ComposeTestCheckFunc(func(_ *terraform.State) error {
				return trace.check(t)
			}, checkRows("deployed"))},
		},
	})
}

type sharedDeployLockObservation struct{}

func (trace *sharedDeployLockTrace) intercept(_ http.ResponseWriter, req *http.Request) bool {
	endpoint, sameFabric := strings.CutPrefix(req.URL.EscapedPath(), trace.fabricPath)
	if !trace.active.Load() || !sameFabric || (endpoint != "" && !strings.HasPrefix(endpoint, "/")) {
		return false
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	markResponse := func(kind string) {
		*req = *req.WithContext(context.WithValue(req.Context(), sharedDeployLockObservation{}, kind))
	}
	if req.Method == http.MethodGet {
		switch endpoint {
		case "":
			// Both Updates first read the fabric with the global-scoped
			// Fabric API. A successful follower response here shows that
			// the real provider Update started under the holder's guard.
			select {
			case <-trace.firstSubmission:
				markResponse("follower fabric lookup")
			default:
			}
		case "/networks/" + url.PathEscape(trace.network):
			trace.events = append(trace.events, "Network scoped definition read")
		case "/vrfs/" + url.PathEscape(trace.vrfName):
			trace.events = append(trace.events, "VRF scoped definition read")
		}
		return false
	}
	if req.Method != http.MethodPost || !slices.Contains([]string{
		sharedVRFPreview, sharedVRFDeploy, sharedNetworkDeploy, sharedNetworkPreview, "/vrfAttachments/query", "/networkAttachments/query",
	}, endpoint) {
		trace.problems = append(trace.problems, "unexpected request "+req.Method+" "+endpoint)
		return false
	}
	var scope struct {
		VRFs     []string `json:"vrfNames"`
		Networks []string `json:"networkNames"`
		Switches []string `json:"switchIds"`
	}
	body, err := readNetworkPortRequest(req)
	if err != nil || json.Unmarshal(body, &scope) != nil {
		trace.problems = append(trace.problems, "unreadable "+endpoint+" scope")
		return false
	}
	switch endpoint {
	case sharedVRFPreview, sharedVRFDeploy, sharedNetworkDeploy, sharedNetworkPreview:
		wantVRFs, wantNetworks, wantLeaf := []string{trace.vrfName}, []string(nil), trace.vrfLeaf
		if endpoint == sharedNetworkDeploy || endpoint == sharedNetworkPreview {
			wantVRFs, wantNetworks, wantLeaf = nil, []string{trace.network}, trace.netLeaf
		}
		if !slices.Equal(scope.VRFs, wantVRFs) || !slices.Equal(scope.Networks, wantNetworks) || !slices.Equal(scope.Switches, []string{wantLeaf}) {
			trace.problems = append(trace.problems, "incorrect "+endpoint+" scope")
		}
		trace.events = append(trace.events, endpoint)
		if endpoint == trace.firstEndpoint {
			trace.firstSeen.Do(func() {
				markResponse("holder first submission")
				close(trace.firstSubmission)
			})
		}
		trace.vrfDeployed = trace.vrfDeployed || endpoint == sharedVRFDeploy
		trace.networkDeployed = trace.networkDeployed || endpoint == sharedNetworkDeploy
	case "/vrfAttachments/query":
		if trace.vrfDeployed && !trace.vrfAttached && slices.Equal(scope.VRFs, []string{trace.vrfName}) {
			markResponse("VRF terminal attachment")
		}
	case "/networkAttachments/query":
		if trace.networkDeployed && !trace.networkAttached && slices.Equal(scope.Networks, []string{trace.network}) && slices.Equal(scope.Switches, []string{trace.netLeaf}) {
			markResponse("Network terminal attachment")
		}
	}
	return false
}

func (trace *sharedDeployLockTrace) observe(resp *http.Response) error {
	kind, _ := resp.Request.Context().Value(sharedDeployLockObservation{}).(string)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || kind == "" {
		return nil
	}
	switch kind {
	case "holder first submission":
		if err := trace.wait(resp.Request.Context(), trace.followerFabric, "follower's real fabric lookup"); err != nil {
			trace.problem(err.Error())
			trace.end()
			return err
		}
		trace.record("holder first response released")
	case "follower fabric lookup":
		trace.followerSeen.Do(func() {
			trace.record(kind)
			close(trace.followerFabric)
		})
	case "VRF terminal attachment":
		if err := trace.observeVRFAttachmentPage(resp); err != nil {
			trace.problem(err.Error())
		}
	case "Network terminal attachment":
		return trace.observeNetworkAttachment(resp, kind)
	}
	return nil
}

func (trace *sharedDeployLockTrace) observeNetworkAttachment(resp *http.Response, kind string) error {
	return mutateVRFsProxyJSON(resp, func(data map[string]any) error {
		rows, ok := data["attachments"].([]any)
		if !ok || len(rows) != 1 {
			return fmt.Errorf("expected one exact attachment observation for %s", kind)
		}
		row, ok := rows[0].(map[string]any)
		if !ok || row["networkName"] != trace.network || row["switchId"] != trace.netLeaf || row["attach"] != true {
			return fmt.Errorf("%s response did not match the attached %q on %q", kind, trace.network, trace.netLeaf)
		}
		trace.mu.Lock()
		defer trace.mu.Unlock()
		if row["status"] == "deployed" && !trace.networkAttached {
			trace.networkAttached = true
			trace.events = append(trace.events, kind)
		}
		return nil
	})
}

type sharedVRFAttachmentPages struct {
	nextOffset     int
	targetSeen     bool
	targetDeployed bool
}

func (trace *sharedDeployLockTrace) observeVRFAttachmentPage(resp *http.Response) error {
	// Inspect the exact upstream body without rewriting its JSON or
	// manufacturing an HTTP failure when a trace assertion fails.
	body := resp.Body
	raw, err := io.ReadAll(body)
	if err != nil {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(raw), body), body}
		return fmt.Errorf("could not read the VRF attachment observation")
	}
	_ = body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(raw))

	type pageMetadata struct {
		Counts *struct {
			Remaining *int `json:"remaining"`
		} `json:"counts"`
	}
	var page struct {
		Attachments *[]struct {
			Name     string `json:"vrfName"`
			SwitchID string `json:"switchId"`
			Attached *bool  `json:"attach"`
			Status   string `json:"status"`
		} `json:"attachments"`
		Meta     pageMetadata `json:"meta"`
		Metadata pageMetadata `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &page); err != nil || page.Attachments == nil {
		return fmt.Errorf("malformed VRF attachment observation")
	}
	counts := page.Meta.Counts
	if counts == nil {
		counts = page.Metadata.Counts
	}
	offset, err := strconv.Atoi(resp.Request.URL.Query().Get("offset"))
	if err != nil || offset < 0 || counts == nil || counts.Remaining == nil || *counts.Remaining < 0 {
		return fmt.Errorf("invalid VRF attachment observation pagination")
	}
	if other := page.Metadata.Counts; other != nil && (other.Remaining == nil || *other.Remaining != *counts.Remaining) {
		return fmt.Errorf("conflicting VRF attachment observation pagination")
	}

	trace.mu.Lock()
	defer trace.mu.Unlock()
	pages := &trace.vrfPages
	if offset == 0 {
		// Each poll starts a new snapshot, which may omit the target or
		// follow a failed request for a later page of the previous poll.
		*pages = sharedVRFAttachmentPages{}
	} else if offset != pages.nextOffset {
		return fmt.Errorf("out-of-sequence VRF attachment observation page")
	}
	for _, row := range *page.Attachments {
		if row.Name != trace.vrfName || row.SwitchID == "" {
			return fmt.Errorf("foreign or invalid identity in the VRF attachment observation")
		}
		if row.SwitchID != trace.vrfLeaf {
			continue
		}
		if pages.targetSeen {
			return fmt.Errorf("duplicate target in the VRF attachment observation")
		}
		if row.Attached == nil || row.Status == "" {
			return fmt.Errorf("invalid target state in the VRF attachment observation")
		}
		pages.targetSeen = true
		pages.targetDeployed = *row.Attached && row.Status == "deployed"
	}
	pages.nextOffset = offset + len(*page.Attachments)
	if *counts.Remaining == 0 && pages.targetDeployed && !trace.vrfAttached {
		trace.vrfAttached = true
		trace.events = append(trace.events, "VRF terminal attachment")
	}
	return nil
}

func (trace *sharedDeployLockTrace) check(t *testing.T) error {
	trace.end()
	trace.mu.Lock()
	defer trace.mu.Unlock()
	if len(trace.problems) != 0 {
		return fmt.Errorf("shared deployment trace rejected requests: %v", trace.problems)
	}
	if trace.applyCalls["nd_vrfs"] != 1 || trace.applyCalls["nd_networks"] != 1 {
		return fmt.Errorf("expected exactly one Apply RPC per changing resource, got %v", trace.applyCalls)
	}
	for _, endpoint := range []string{sharedVRFPreview, sharedVRFDeploy, sharedNetworkDeploy, sharedNetworkPreview} {
		count := 0
		for _, event := range trace.events {
			if event == endpoint {
				count++
			}
		}
		if count != 1 {
			return fmt.Errorf("expected exactly one %q: %v", endpoint, trace.events)
		}
	}
	common := []string{trace.firstEndpoint, trace.follower + " Apply delegated", "follower fabric lookup", "holder first response released"}
	sequence := append(common, sharedNetworkPreview, "Network terminal attachment", "VRF scoped definition read", sharedVRFDeploy, sharedVRFPreview,
		"VRF terminal attachment")
	last, followerRead := "Network terminal attachment", "VRF scoped definition read"
	if trace.first == "nd_vrfs" {
		sequence = append(common, sharedVRFPreview, "VRF terminal attachment",
			"Network scoped definition read", sharedNetworkDeploy, sharedNetworkPreview, "Network terminal attachment")
		last, followerRead = "VRF terminal attachment", "Network scoped definition read"
	}
	remaining := trace.events
	for _, event := range sequence {
		index := slices.Index(remaining, event)
		if index == -1 {
			return fmt.Errorf("shared deployment event %q missing or out of order: %v", event, trace.events)
		}
		remaining = remaining[index+1:]
	}
	// Reject an earlier follower read even if a second read matched the
	// expected subsequence after the holder's final observation.
	if slices.Index(trace.events, followerRead) < slices.Index(trace.events, last) {
		return fmt.Errorf("follower same-fabric CRUD passed before holder convergence: %v", trace.events)
	}
	t.Logf("Shared deployment critical sections (%s first): %v", trace.first, trace.events)
	return nil
}

func TestAccNetworksResourceShippedExample(t *testing.T) {
	cfg, client, switchID := vrfsLifecycleSetup(t)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	trunkPorts, _ := networkSparePorts(t, 1)
	if cfg.ND.Fabric == "" || switchID == "" {
		t.Fatal("nd.fabric and an independent test switch are required for the Networks example acceptance test")
	}
	networkID := networksExampleReservedInt(t, "ND_NETWORKS_EXAMPLE_NETWORK_ID", 1, 16777214)
	networkVLAN := networksExampleReservedInt(t, "ND_NETWORKS_EXAMPLE_VLAN_ID", 2, 4094)
	portFixture := &networkPortsFixture{t: t, fabric: cfg.ND.Fabric, leaf: switchID, client: client}
	_ = portFixture.trackSparePorts(trunkPorts[:1], "")
	setVRFsAcceptanceEnv(t, cfg)
	fabric, port := cfg.ND.Fabric, trunkPorts[0]
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_NET_EXAMPLE_VRF_" + suffix
	networkName := "TF_ACC_NET_EXAMPLE_" + suffix
	vrfID := unusedVRFIDForTest(t, client, fabric)
	vrfVLAN := proposeVRFVLANForTest(t, client, fabric)
	if networkVLAN == vrfVLAN {
		t.Fatalf("ND_NETWORKS_EXAMPLE_VLAN_ID must differ from the proposed VRF VLAN %d", vrfVLAN)
	}
	examplePath := filepath.Join("..", "..", "examples", "resources", "nd_networks", "resource.tf")
	exampleBytes, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("read shipped nd_networks example %q: %v", examplePath, err)
	}
	for _, note := range []string{
		"# Create both resources in one apply.",
		"# depends_on orders VRF creation and deployment before the Network apply.",
		"To remove entries while both resources remain",
		"removals first, then remove the dependent VRF attachments or VRFs",
		"Removing the entire nd_networks resource can precede a retained VRF",
		"update in the same apply when the dependency is present",
		"Network deployment or cleanup can apply pending VRF changes",
		"Import saves attachments under their switch serials with deploy off",
		"empty first plan after import",
		"Include any imported DHCP relay servers you intend to retain",
		`network_mode          = "layer3"`,
		"depends_on = [nd_vrfs.test_resource_vrfs_1]",
	} {
		if !bytes.Contains(exampleBytes, []byte(note)) {
			t.Fatalf("shipped nd_networks example omitted required documentation note %q", note)
		}
	}
	docsBytes, err := os.ReadFile(filepath.Join("..", "..", "docs", "resources", "networks.md"))
	if err != nil {
		t.Fatalf("read generated Networks documentation: %v", err)
	}
	for _, note := range []string{
		"Manages routed (`layer3`) Networks",
		"Set `network_mode = \"layer3\"` on each Network",
		"A definition write sends the configured settings for that Network",
		"standalone Nexus Dashboard VXLAN iBGP and eBGP fabrics",
		"Use one apply with both resources",
		"Before writing Network definitions or attachments, the provider verifies the required VRF and switch attachments in Nexus Dashboard.",
		"When both resources remain in configuration and you remove map entries",
		"deleting the entire `nd_networks` resource can destroy it before an update of the retained `nd_vrfs` resource in the same apply",
		"Network deploy can complete a pending VRF attachment",
		"Network cleanup can carry a pending VRF detach",
		"Networks submits a scoped deploy, previews the accepted scope once, and queries the exact Network/switch attachment rows.",
		"changing `vrf_name` updates it in place",
		"route targets require at least one port",
		"Import reads the DHCP servers returned by Nexus Dashboard",
		"omitting `dhcpServers` from the definition update",
		"An explicit empty list sends `dhcpServers: []`",
		"NetFlow settings, but their rendering on switches was not verified",
		"`switch_ports` holds trunk ports, `access_ports` access ports",
		"does not coordinate separate Terraform processes",
		"canonical switch serials as attachment keys",
		"Both deploy flags start false",
		"the first normal plan is empty",
	} {
		if !bytes.Contains(docsBytes, []byte(note)) {
			t.Fatalf("generated Networks documentation omitted required note %q", note)
		}
	}
	example := string(exampleBytes)
	replacements := []struct {
		from, to string
		count    int
	}{
		{`fabric_name = "DC_FABRIC"`, fmt.Sprintf(`fabric_name = %q`, fabric), 2},
		{`"BLUE" = {`, fmt.Sprintf(`%q = {`, vrfName), 1},
		{`vrf_name              = "BLUE"`, fmt.Sprintf(`vrf_name              = %q`, vrfName), 1},
		{`vrf_id  = 50001`, fmt.Sprintf(`vrf_id  = %d`, vrfID), 1},
		{`vlan_id = 2001`, fmt.Sprintf(`vlan_id = %d`, vrfVLAN), 1},
		{`"WEB" = {`, fmt.Sprintf(`%q = {`, networkName), 1},
		{`network_id            = 30001`, fmt.Sprintf(`network_id            = %d`, networkID), 1},
		{`vlan_id               = 2301`, fmt.Sprintf(`vlan_id               = %d`, networkVLAN), 1},
		{`vlan_name             = "WEB_VLAN"`, fmt.Sprintf(`vlan_name             = %q`, networkName+"_VLAN"), 1},
		{`"FDO24520ABC" = {`, fmt.Sprintf(`%q = {`, switchID), 2},
		{`Ethernet1/10`, port, 1},
	}
	for _, replacement := range replacements {
		if count := strings.Count(example, replacement.from); count != replacement.count {
			t.Fatalf("shipped nd_networks example has %d copies of %q; expected %d", count, replacement.from, replacement.count)
		}
		example = strings.ReplaceAll(example, replacement.from, replacement.to)
	}
	var providerConfig *string
	helper.GetTFConfigWithSingleResource(t.Name()+"_provider", map[string]string{"UseProviderVariables": "true"}, nil, &providerConfig)
	fullConfig := example + "\n" + *providerConfig
	const (
		vrfAddress     = "nd_vrfs.test_resource_vrfs_1"
		networkAddress = "nd_networks.test_resource_networks_1"
	)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	const (
		traceOff int32 = iota
		traceFreshApply
		traceDestroy
	)
	var traceMode atomic.Int32
	var trace struct {
		sync.Mutex
		writes       []string
		destroyOrder []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if !strings.HasPrefix(path, "/api/v1/manage/") || req.Method == http.MethodGet || strings.HasSuffix(path, "/query") {
			return false
		}
		mode := traceMode.Load()
		endpoint, _ := strings.CutPrefix(path, fabricPath)
		if req.Method != http.MethodPost || !shippedNetworkExampleMutationMatches(req, endpoint, networkName, vrfName, switchID) {
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]string{"message": "mutation outside the shipped example fixture"})
			return true
		}
		trace.Lock()
		defer trace.Unlock()
		if mode == traceFreshApply {
			trace.writes = append(trace.writes, endpoint)
		}
		if mode == traceDestroy {
			switch endpoint {
			case "/networkActions/remove":
				trace.destroyOrder = append(trace.destroyOrder, "network-remove")
			case "/vrfActions/remove":
				trace.destroyOrder = append(trace.destroyOrder, "vrf-remove")
			}
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	networkVLANFromRow := networkVLAN
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchReady(t, client, fabric, switchID)
			if err := checkNetworksAbsent(client, fabric, networkName)(nil); err != nil {
				t.Fatalf("shipped Networks example requires an unused probe name: %v", err)
			}
			if err := checkVRFsAbsent(client, fabric, vrfName)(nil); err != nil {
				t.Fatalf("shipped Networks example requires an unused VRF name: %v", err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, networkName), checkVRFsAbsent(client, fabric, vrfName)),
		Steps: []resource.TestStep{
			{
				Config: fullConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionCreate),
						plancheck.ExpectResourceAction(networkAddress, plancheck.ResourceActionCreate),
						vrfsPlanCheckFunc(func() { traceMode.Store(traceFreshApply) }),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectResourceAction(vrfAddress, plancheck.ResourceActionNoop)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfAddress, "fabric_name", fabric),
					resource.TestCheckResourceAttr(vrfAddress, "vrfs."+vrfName+".vrf_id", strconv.FormatInt(vrfID, 10)),
					resource.TestCheckResourceAttr(vrfAddress, "vrfs."+vrfName+".vlan_id", strconv.FormatInt(vrfVLAN, 10)),
					func(_ *terraform.State) error {
						definition, err := readVRFDefinitionForTest(client, fabric, vrfName)
						if err != nil {
							return err
						}
						if definition.FabricName != fabric || definition.VRFName != vrfName || definition.VRFID == nil || *definition.VRFID != vrfID {
							return fmt.Errorf("shipped VRF example exact definition identity did not match")
						}
						return nil
					},
					checkVRFVLANBacked(client, fabric, vrfName, vrfVLAN),
					checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "deployed"),
					resource.TestCheckResourceAttr(networkAddress, "fabric_name", fabric),
					resource.TestCheckResourceAttr(networkAddress, "networks.%", "1"),
					resource.TestCheckResourceAttr(networkAddress, "networks."+networkName+".network_id", strconv.FormatInt(networkID, 10)),
					resource.TestCheckResourceAttr(networkAddress, "networks."+networkName+".vlan_id", strconv.FormatInt(networkVLAN, 10)),
					checkNetworkAttachment(client, fabric, networkName, switchID, true, "deployed"),
					resource.TestCheckResourceAttr(networkAddress, "networks."+networkName+".attachments."+switchID+".switch_ports.#", "1"),
					func(state *terraform.State) error {
						rows, err := readNetworkAttachmentsForTest(client, fabric, networkName, switchID)
						if err != nil {
							return err
						}
						if len(rows) != 1 || rows[0].NetworkName != networkName || rows[0].SwitchID != switchID || rows[0].VlanID == nil || *rows[0].VlanID != networkVLAN {
							return fmt.Errorf("shipped Network attachment exact identity or VLAN did not match")
						}
						return resource.TestCheckResourceAttr(networkAddress, "networks."+networkName+".attachments."+switchID+".vlan", strconv.FormatInt(networkVLANFromRow, 10))(state)
					},
					func(_ *terraform.State) error {
						definition, err := readNetworkDefinitionForTest(client, fabric, networkName)
						if err != nil {
							return err
						}
						if definition.FabricName != fabric || definition.NetworkName != networkName || definition.VrfName != vrfName ||
							definition.NetworkID == nil || *definition.NetworkID != networkID || definition.VlanID == nil || *definition.VlanID != networkVLAN {
							return fmt.Errorf("shipped Network example exact API definition did not match its configured identity and allocation")
						}
						return nil
					},
					func(_ *terraform.State) error {
						trace.Lock()
						defer trace.Unlock()
						traceMode.Store(traceOff)
						want := []string{
							"/vrfs", "/vrfAttachments", "/vrfActions/deploy", "/vrfActions/preview",
							"/networks", "/networkAttachments", "/networkActions/deploy", "/networkActions/preview",
						}
						if !slices.Equal(trace.writes, want) {
							return fmt.Errorf("shipped example apply had unexpected mutation order: %v", trace.writes)
						}
						return nil
					},
				),
			},
			{
				Config: fullConfig, PlanOnly: true, ExpectNonEmptyPlan: false,
				PreConfig: func() { traceMode.Store(traceDestroy) },
			},
		},
	})
	trace.Lock()
	defer trace.Unlock()
	if networkRemove, vrfRemove := slices.Index(trace.destroyOrder, "network-remove"), slices.Index(trace.destroyOrder, "vrf-remove"); networkRemove < 0 || vrfRemove < 0 || networkRemove > vrfRemove {
		t.Fatalf("destroy did not remove the Network before its VRF: %v", trace.destroyOrder)
	}
}

func shippedNetworkExampleMutationMatches(req *http.Request, endpoint, network, vrf, leaf string) bool {
	raw, err := readNetworkPortRequest(req)
	var body struct {
		Networks []struct {
			Network string `json:"networkName"`
			VRF     string `json:"vrfName"`
		} `json:"networks"`
		VRFs []struct {
			VRF string `json:"vrfName"`
		} `json:"vrfs"`
		Attachments []struct {
			Network string `json:"networkName"`
			VRF     string `json:"vrfName"`
			Switch  string `json:"switchId"`
		} `json:"attachments"`
		NetworksScope []string `json:"networkNames"`
		VRFsScope     []string `json:"vrfNames"`
		Switches      []string `json:"switchIds"`
	}
	if err != nil || json.Unmarshal(raw, &body) != nil {
		return false
	}
	switch endpoint {
	case "/networks":
		return len(body.Networks) == 1 && body.Networks[0].Network == network && body.Networks[0].VRF == vrf
	case "/vrfs":
		return len(body.VRFs) == 1 && body.VRFs[0].VRF == vrf
	case "/networkAttachments":
		return len(body.Attachments) == 1 && body.Attachments[0].Network == network && body.Attachments[0].Switch == leaf
	case "/vrfAttachments":
		return len(body.Attachments) == 1 && body.Attachments[0].VRF == vrf && body.Attachments[0].Switch == leaf
	case "/networkActions/deploy", "/networkActions/preview":
		return slices.Equal(body.NetworksScope, []string{network}) && slices.Equal(body.Switches, []string{leaf})
	case "/vrfActions/deploy", "/vrfActions/preview":
		return slices.Equal(body.VRFsScope, []string{vrf}) && slices.Equal(body.Switches, []string{leaf})
	case "/networkActions/remove":
		return slices.Equal(body.NetworksScope, []string{network}) && len(body.Switches) == 0
	case "/vrfActions/remove":
		return slices.Equal(body.VRFsScope, []string{vrf}) && len(body.Switches) == 0
	}
	return false
}

func networksExampleReservedInt(t *testing.T, env string, minimum, maximum int64) int64 {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv(env))
	if raw == "" {
		t.Skipf("set %s to an explicitly reserved, unused value for the shipped Networks example", env)
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < minimum || value > maximum {
		t.Fatalf("%s must be an integer from %d through %d", env, minimum, maximum)
	}
	return value
}

func TestAccNetworksResourceVRFPrerequisiteApply(t *testing.T) {
	const resourceName = "vrf_prerequisite_apply"
	const address = "nd_networks." + resourceName
	const displayName = "VRFPrerequisiteApply"
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the Networks prerequisite apply acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the Networks prerequisite apply acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric, switchID := cfg.ND.Fabric, cfg.ND.Switches[0]
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, networkName := "TF_ACC_NET_PLAN_VRF_"+suffix, "TF_ACC_NET_PLAN_"+suffix

	withoutAttachment := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Networks prerequisite apply fixture"})
	withAttachment := func(deploy bool) *resource_vrfs.NDFCVrfsModel {
		return vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, deploy)
	}
	pending, deployed := withAttachment(false), withAttachment(true)
	network := func(rootDeploy, perNetworkDeploy, attach bool) *resource_networks.NDFCNetworksModel {
		attachments := make(map[string]resource_networks.NDFCAttachmentsValue)
		if attach {
			attachments[switchID] = resource_networks.NDFCAttachmentsValue{}
		}
		model := networksDefinitionModel(fabric, networkName, vrfName, displayName, perNetworkDeploy, attachments)
		model.Deploy = rootDeploy
		return model
	}
	exactPair := map[string]resource_networks.NDFCAttachmentsValue{switchID: {}}
	attachOnly, rootDeploy, networkDeploy := network(false, false, true), network(true, false, true), network(false, true, true)
	var stepCount int
	setupConfig := networksPrerequisiteConfigForStep(t, &stepCount, withoutAttachment)
	pendingConfig := networksPrerequisiteConfigForStep(t, &stepCount, pending)
	missingAttachConfig := networksConfigForStep(t, &stepCount, resourceName, withoutAttachment, attachOnly)
	missingRootDeployConfig := networksConfigForStep(t, &stepCount, resourceName, withoutAttachment, rootDeploy)
	missingNetworkDeployConfig := networksConfigForStep(t, &stepCount, resourceName, withoutAttachment, networkDeploy)
	sameApplyConfig := networksConfigForStep(t, &stepCount, resourceName, deployed, networkDeploy)
	pendingNetworkConfig := networksConfigForStep(t, &stepCount, resourceName, pending, attachOnly)
	pendingNetworkDeployConfig := networksConfigForStep(t, &stepCount, resourceName, pending, networkDeploy)
	stepCount++
	var unknownVRFConfig *string
	helper.GetTFConfigWithSingleResource(fmt.Sprintf("%s_%d", t.Name(), stepCount), map[string]string{
		"RscName":                  "network_prerequisite," + resourceName,
		"UseProviderVariables":     "true",
		"NetworksDependsOn":        "nd_vrfs.network_prerequisite",
		"NetworkVrfFromExpression": networkName,
	}, []interface{}{withoutAttachment, networksDefinitionModel(fabric, networkName, vrfName, displayName, false, exactPair)}, &unknownVRFConfig)

	const (
		passThrough int32 = iota
		confirmMissing
		confirmDetached
		confirmMissingDefinition
		malformedAttachment
		foreignAttachmentFabric
	)
	var readMode atomic.Int32
	var trackRequests atomic.Bool
	var mutations, definitionReads, attachmentReads atomic.Int64
	basePath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		endpoint := req.URL.EscapedPath()
		if !strings.HasPrefix(endpoint, basePath+"/") {
			return false
		}
		if trackRequests.Load() {
			if req.Method == http.MethodPut || req.Method == http.MethodDelete ||
				req.Method == http.MethodPost && !strings.HasSuffix(endpoint, "/query") {
				mutations.Add(1)
			}
			if endpoint == basePath+"/vrfs/"+url.PathEscape(vrfName) && req.Method == http.MethodGet {
				definitionReads.Add(1)
				if readMode.Load() == confirmMissingDefinition {
					writeVRFsProxyJSON(w, http.StatusNotFound, map[string]string{"message": "fixture VRF definition is missing"})
					return true
				}
			}
		}
		if endpoint != basePath+"/vrfAttachments/query" || req.Method != http.MethodPost {
			return false
		}
		raw, err := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(raw))
		var scope struct {
			VRFNames  []string `json:"vrfNames"`
			SwitchIDs []string `json:"switchIds"`
		}
		if err != nil || json.Unmarshal(raw, &scope) != nil || !slices.Equal(scope.VRFNames, []string{vrfName}) ||
			!slices.Equal(scope.SwitchIDs, []string{switchID}) {
			return false
		}
		if trackRequests.Load() {
			attachmentReads.Add(1)
		}
		rows := make([]map[string]any, 0, 1)
		switch readMode.Load() {
		case confirmMissing:
		case confirmDetached:
			rows = append(rows, map[string]any{"vrfName": vrfName, "switchId": switchID, "attach": false, "status": "notApplicable"})
		case malformedAttachment:
			rows = append(rows, map[string]any{"vrfName": vrfName, "switchId": switchID, "status": "notApplicable"})
		case foreignAttachmentFabric:
			rows = append(rows, map[string]any{"vrfName": vrfName, "switchId": switchID, "attach": true, "status": "deployed", "switchFabricName": "FOREIGN_" + suffix})
		default:
			return false
		}
		writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
			"attachments": rows, "meta": map[string]any{"counts": map[string]int{"total": len(rows), "remaining": 0}},
		})
		return true
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Test proxy's loopback TLS certificate.

	arm := func(mode int32) {
		readMode.Store(mode)
		definitionReads.Store(0)
		attachmentReads.Store(0)
		mutations.Store(0)
		trackRequests.Store(true)
	}
	checkDenied := func(mode int32) func() {
		return func() {
			readMode.Store(passThrough)
			trackRequests.Store(false)
			if count := mutations.Load(); count != 0 {
				t.Fatalf("rejected Network prerequisite apply issued %d mutation requests", count)
			}
			wantAttachmentReads := int64(1)
			if mode == confirmMissingDefinition {
				wantAttachmentReads = 0
			}
			if definitionReads.Load() != 1 || attachmentReads.Load() != wantAttachmentReads {
				t.Fatalf("apply did not check the exact prerequisite once: definition reads=%d attachment reads=%d", definitionReads.Load(), attachmentReads.Load())
			}
			if err := checkNetworksAbsent(client, fabric, networkName)(nil); err != nil {
				t.Fatal(err)
			}
			if err := checkVRFAttachment(client, fabric, vrfName, switchID, false, "", "notApplicable")(nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	applyError := func(deploy bool) *regexp.Regexp {
		title := "Attach the VRF before attaching the Network"
		action, effect, instruction := "Attaching", "attach", "Apply the VRF attachment on this switch first"
		if deploy {
			title = "Attach and deploy the VRF before deploying the Network"
			action, effect, instruction = "Attaching and deploying", "attach and deploy", "Apply the VRF attachment with deployment enabled on this switch first"
		}
		identifier := func(value string) string { return `"?` + regexp.QuoteMeta(value) + `"?` }
		pattern := vrfsWrappedDiagnosticPattern(title) + `[\s\S]*` +
			vrfsWrappedDiagnosticPattern(action+" Network") + `\s+` + identifier(networkName) + `\s+` +
			vrfsWrappedDiagnosticPattern("on switch") + `\s+` + identifier(switchID) + `\s+` +
			vrfsWrappedDiagnosticPattern("would cause Nexus Dashboard to "+effect+" VRF") + `\s+` + identifier(vrfName) + `\s+` +
			vrfsWrappedDiagnosticPattern("implicitly, causing VRF drift in Terraform. "+instruction+", then rerun Terraform apply.")
		return regexp.MustCompile(pattern)
	}
	deniedApply := func(config string, mode int32, diagnostic *regexp.Regexp) resource.TestStep {
		return resource.TestStep{
			Config: config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate),
				vrfsPlanCheckFunc(func() { arm(mode) }),
			}},
			ExpectError: diagnostic,
		}
	}
	verifyRejected := func(mode int32) resource.TestStep {
		return resource.TestStep{Config: setupConfig, PreConfig: checkDenied(mode), PlanOnly: true}
	}
	pendingPlan := func(config string) resource.TestStep {
		return resource.TestStep{
			Config: config, PlanOnly: true, ExpectNonEmptyPlan: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate),
			}},
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkNetworksAbsent(client, fabric, networkName), checkVRFsAbsent(client, fabric, vrfName),
		),
		Steps: []resource.TestStep{
			{
				Config: sameApplyConfig, PlanOnly: true, ExpectNonEmptyPlan: true,
				PreConfig: func() { arm(passThrough) },
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("nd_vrfs.network_prerequisite", plancheck.ResourceActionCreate),
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate),
				}},
			},
			{
				Config: setupConfig,
				PreConfig: func() {
					trackRequests.Store(false)
					if definitionReads.Load() != 0 || attachmentReads.Load() != 0 || mutations.Load() != 0 {
						t.Fatalf("fresh plan contacted the VRF prerequisite or issued writes: definition reads=%d attachment reads=%d writes=%d", definitionReads.Load(), attachmentReads.Load(), mutations.Load())
					}
				},
				Check: checkVRFAttachment(client, fabric, vrfName, switchID, false, "", "notApplicable"),
			},
			deniedApply(missingAttachConfig, confirmMissing, applyError(false)), verifyRejected(confirmMissing),
			deniedApply(missingRootDeployConfig, confirmDetached, applyError(true)), verifyRejected(confirmDetached),
			deniedApply(missingNetworkDeployConfig, confirmMissingDefinition, applyError(true)), verifyRejected(confirmMissingDefinition),
			deniedApply(missingAttachConfig, malformedAttachment, regexp.MustCompile(vrfsWrappedDiagnosticPattern("prerequisite attachment response was malformed"))), verifyRejected(malformedAttachment),
			deniedApply(missingNetworkDeployConfig, foreignAttachmentFabric, regexp.MustCompile(vrfsWrappedDiagnosticPattern("returned switch fabric"))), verifyRejected(foreignAttachmentFabric),
			{
				Config: *unknownVRFConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectUnknownValue(address, tfjsonpath.New("networks").AtMapKey(networkName).AtMapKey("vrf_name")),
					vrfsPlanCheckFunc(func() { arm(passThrough) }),
				}},
				ExpectError: applyError(false),
			},
			{Config: pendingConfig, PreConfig: checkDenied(passThrough), Check: checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "pending")},
			pendingPlan(pendingNetworkConfig),
			pendingPlan(pendingNetworkDeployConfig),
			{
				Config: sameApplyConfig,
				Check: resource.ComposeTestCheckFunc(
					checkNetworkAttachment(client, fabric, networkName, switchID, true, "deployed"),
					checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "deployed"),
				),
			},
			{Config: sameApplyConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceVRFWarningBatching(t *testing.T) {
	testAccNetworksVRFWarningBatching(t, false)
}

func TestAccNetworksResourceVRFWarningBatchingResponseFaults(t *testing.T) {
	testAccNetworksVRFWarningBatching(t, true)
}

func testAccNetworksVRFWarningBatching(t *testing.T, injectFaults bool) {
	t.Helper()
	const label = "vrf_warning_batching"
	const address = "nd_networks." + label
	cfg := helper.GetConfig("global")
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[0] == "" || cfg.ND.Switches[1] == "" || cfg.ND.Switches[0] == cfg.ND.Switches[1] {
		t.Skip("nd.switches must contain two distinct independent switch serials")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(client.HttpClient.CloseIdleConnections)
	fabric := cfg.ND.Fabric
	leafA, leafB := cfg.ND.Switches[0], cfg.ND.Switches[1]
	leaves := []string{leafA, leafB}
	slices.Sort(leaves)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))

	var names, vrfNames []string
	var vrfChecks []resource.TestCheckFunc
	vrfValues := make(map[string]resource_vrfs.NDFCVrfsValue)
	networkValues := make(map[string]resource_networks.NDFCNetworksValue)
	denseValues := make(map[string]resource_networks.NDFCNetworksValue)
	for i, scope := range [][]string{{leafA}, leaves, {leafB}, leaves, leaves} {
		key := string(rune('A' + i))
		name, vrfName := "TF_ACC_NET_WB_"+key+"_"+suffix, "TF_ACC_VRF_WB_"+key+"_"+suffix
		names, vrfNames = append(names, name), append(vrfNames, vrfName)
		vrf := vrfsLifecycleValue("VRF warning batch fixture "+key, leafA, "", true)
		vrf.AttachList[leafB] = resource_vrfs.NDFCAttachListValue{}
		vrfValues[vrfName] = vrf
		for _, leaf := range leaves {
			vrfChecks = append(vrfChecks, checkVRFAttachment(client, fabric, vrfName, leaf, true, "", "deployed"))
		}
		value := resource_networks.NDFCNetworksValue{VrfName: vrfName, NetworkMode: "layer3", DisplayName: name,
			Attachments: make(map[string]resource_networks.NDFCAttachmentsValue)}
		for _, leaf := range scope {
			value.Attachments[leaf] = resource_networks.NDFCAttachmentsValue{}
		}
		networkValues[name] = value
		if i >= 3 {
			denseValues[name] = value
		}
	}
	vrf := &resource_vrfs.NDFCVrfsModel{FabricName: fabric, Vrfs: vrfValues}
	var initial, dense *resource_networks.NDFCNetworksModel
	helper.GenerateNetworksObject(&initial, fabric, true, networkValues)
	helper.GenerateNetworksObject(&dense, fabric, true, denseValues)
	var step int
	vrfConfig := networksPrerequisiteConfigForStep(t, &step, vrf)
	initialConfig := networksConfigForStep(t, &step, label, vrf, initial)
	denseConfig := networksConfigForStep(t, &step, label, vrf, dense)

	var warningLog string
	if injectFaults {
		warningLog = recordNetworkWarningsForTest(t)
	}
	type queryScope struct {
		Names    []string `json:"vrfNames"`
		Switches []string `json:"switchIds"`
	}
	queryKey := func(scope queryScope, offset string) string {
		return fmt.Sprintf("%v on %v offset %s", scope.Names, scope.Switches, offset)
	}
	type attachmentRow struct {
		Name     string `json:"vrfName"`
		Switch   string `json:"switchId"`
		Fabric   string `json:"switchFabricName"`
		Attached bool   `json:"attach"`
		Status   string `json:"status"`
	}
	writePage := func(w http.ResponseWriter, rows []attachmentRow, total, remaining int) {
		writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
			"attachments": rows,
			"meta":        map[string]any{"counts": map[string]int{"total": total, "remaining": remaining}},
		})
	}
	var trace struct {
		sync.Mutex
		phase   string
		started bool
		queries []string
	}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		if trace.phase == "" || trace.started || req.Method != http.MethodPost {
			return false
		}
		endpoint := req.URL.EscapedPath()
		if endpoint == fabricPath+"/networks" || endpoint == fabricPath+"/networkAttachments" || endpoint == fabricPath+"/networkActions/remove" {
			trace.started = true
			return false
		}
		if endpoint != fabricPath+"/vrfAttachments/query" {
			return false
		}
		raw, err := readNetworkPortRequest(req)
		var scope queryScope
		if err != nil || json.Unmarshal(raw, &scope) != nil {
			trace.queries = append(trace.queries, "invalid query payload")
			return false
		}
		if len(scope.Switches) == 0 {
			return false // VRF resource state reads do not specify switches.
		}
		offset := req.URL.Query().Get("offset")
		trace.queries = append(trace.queries, queryKey(scope, offset))
		if !injectFaults || trace.phase != "sparse" {
			return false
		}
		switch {
		case slices.Equal(scope.Switches, []string{leafA}) && slices.Equal(scope.Names, vrfNames[:2]):
			if offset == "0" {
				writePage(w, []attachmentRow{{vrfNames[0], leafA, fabric, false, "pending"}}, 2, 1)
			} else {
				writePage(w, []attachmentRow{{vrfNames[1], leafA, "foreign-fabric", true, "deployed"}}, 2, 0)
			}
			return true
		case slices.Equal(scope.Switches, []string{leafB}) && slices.Equal(scope.Names, vrfNames[1:3]):
			writePage(w, []attachmentRow{{vrfNames[1], leafB, fabric, false, "pending"}}, 1, 0)
			return true
		default:
			return false
		}
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // Loopback proxy certificate.
	begin := func(phase string) func() {
		return func() {
			trace.Lock()
			defer trace.Unlock()
			trace.phase, trace.started, trace.queries = phase, false, nil
		}
	}
	checkQueries := func(expected ...string) resource.TestCheckFunc {
		slices.Sort(expected)
		return func(_ *terraform.State) error {
			trace.Lock()
			defer trace.Unlock()
			trace.phase = ""
			slices.Sort(trace.queries)
			if !trace.started || !slices.Equal(trace.queries, expected) {
				return fmt.Errorf("VRF warning reads before Network mutation: got %v, want %v", trace.queries, expected)
			}
			t.Logf("VRF attachment query requests before Network mutation: %d", len(trace.queries))
			return nil
		}
	}
	var prerequisiteQueries []string
	for i, scope := range [][]string{{leafA}, leaves, {leafB}, leaves, leaves} {
		prerequisiteQueries = append(prerequisiteQueries, queryKey(queryScope{[]string{vrfNames[i]}, scope}, "0"))
	}
	sparseQueries := []string{
		queryKey(queryScope{vrfNames[:2], []string{leafA}}, "0"),
		queryKey(queryScope{vrfNames[1:3], []string{leafB}}, "0"),
	}
	if injectFaults {
		sparseQueries = append(sparseQueries, queryKey(queryScope{vrfNames[:2], []string{leafA}}, "1"))
	}
	checkFaultWarnings := func(_ *terraform.State) error {
		if !injectFaults {
			return nil
		}
		const summary = "Pending VRF Changes May Be Applied"
		for _, detail := range []string{
			fmt.Sprintf("Could not inspect VRF %q on switch %q before Network convergence: VRF %q attachment on switch %q returned switch fabric %q, expected %q", vrfNames[0], leafA, vrfNames[1], leafA, "foreign-fabric", fabric),
			fmt.Sprintf("Network cleanup on switch %q may also apply pending removal of VRF %q.", leafB, vrfNames[1]),
			fmt.Sprintf("No exact prerequisite VRF %q attachment row was observed on switch %q during Network convergence.", vrfNames[2], leafB),
		} {
			if err := checkNetworkWarningForTest(warningLog, summary, detail); err != nil {
				return fmt.Errorf("%s: %w", detail, err)
			}
		}
		return nil
	}
	checkVRFs := resource.ComposeTestCheckFunc(vrfChecks...)
	createPlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate)}}
	updatePlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)}}
	destroyPlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroy)}}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "networks")
			requireVRFsSwitchesClean(t, client, fabric, leaves)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkNetworksAbsent(client, fabric, names...), checkVRFsAbsent(client, fabric, vrfNames...)),
		Steps: []resource.TestStep{
			{Config: vrfConfig, Check: checkVRFs},
			{Config: initialConfig, PreConfig: begin("seeded"), ConfigPlanChecks: createPlan,
				Check: resource.ComposeTestCheckFunc(checkQueries(prerequisiteQueries...), resource.TestCheckResourceAttr(address, "networks.%", "5"), checkVRFs)},
			{Config: denseConfig, PreConfig: begin("sparse"), ConfigPlanChecks: updatePlan,
				Check: resource.ComposeTestCheckFunc(checkQueries(sparseQueries...), checkFaultWarnings, checkNetworksAbsent(client, fabric, names[:3]...),
					resource.TestCheckResourceAttr(address, "networks.%", "2"), checkVRFs)},
			{Config: vrfConfig, PreConfig: begin("dense"), ConfigPlanChecks: destroyPlan,
				Check: resource.ComposeTestCheckFunc(checkQueries(queryKey(queryScope{vrfNames[3:], leaves}, "0")), checkNetworksAbsent(client, fabric, names...), checkVRFs)},
			{Config: vrfConfig, PlanOnly: true},
		},
	})
}

func TestAccNetworksResourceAttachmentFabricSafety(t *testing.T) {
	testAccResourceAttachmentFabricSafety(t, "network", false)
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

func TestAccNetworksResourceDefinitionRemovalRetry(t *testing.T) {
	testAccDefinitionRemovalRetry(t, "network")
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
