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
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/common/utils"
	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/resource_vrfs"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	nd "github.com/netascode/go-nd"
)

const (
	vrfsAcceptanceResourceName = "nd_vrfs.definition_crud"
	vrfsAttachmentResourceName = "nd_vrfs.attachment_crud"
)

type vrfsDefinitionResponse struct {
	FabricName string `json:"fabricName"`
	VRFName    string `json:"vrfName"`
	VRFID      *int64 `json:"vrfId"`
	VLANID     *int64 `json:"vlanId"`
	CoreData   struct {
		Description       string   `json:"vrfDescription"`
		RouteTargetImport []string `json:"routeTargetImport"`
		RouteTargetExport []string `json:"routeTargetExport"`
	} `json:"coreData"`
	FabricData struct {
		BGPPassword              string `json:"bgpPassword"`
		BGPPasswordType          string `json:"bgpPasswordKeyType"`
		EnableVrfVPNRouteLeaking *bool  `json:"enableVrfVpnRouteLeaking"`
		L3VNIWithoutVLAN         *bool  `json:"l3VniWithoutVlan"`
		TRMData                  struct {
			TRM     *bool `json:"ipv4Trm"`
			IPv6TRM *bool `json:"ipv6Trm"`
		} `json:"trmData"`
	} `json:"fabricData"`
}

type vrfsAttachmentResponseItem struct {
	VRFName        string `json:"vrfName"`
	SwitchID       string `json:"switchId"`
	Attach         *bool  `json:"attach"`
	Status         string `json:"status"`
	ExtraConfig    string `json:"extraConfig"`
	VLANID         *int64 `json:"vlanId"`
	InstanceValues struct {
		RouteTargetImport        []string `json:"routeTargetImport"`
		RouteTargetExport        []string `json:"routeTargetExport"`
		EnableVrfVPNRouteLeaking *bool    `json:"enableVrfVpnRouteLeaking"`
	} `json:"instanceValues"`
}

type vrfsAttachmentResponse struct {
	Attachments []vrfsAttachmentResponseItem `json:"attachments"`
}

type vrfsSwitchReadinessResponse struct {
	Switches []struct {
		SerialNumber   string `json:"serialNumber"`
		AdditionalData struct {
			DiscoveryStatus       string `json:"discoveryStatus"`
			DiscoveryStatusDetail string `json:"discoveryStatusDetail"`
			ConfigSyncStatus      string `json:"configSyncStatus"`
			SystemMode            string `json:"systemMode"`
			DiscoveredSystemMode  string `json:"discoveredSystemMode"`
			IntendedSystemMode    string `json:"intendedSystemMode"`
		} `json:"additionalData"`
	} `json:"switches"`
}

type vrfsDeploymentFreezeResponse struct {
	DeploymentFreeze *bool `json:"deploymentFreeze"`
}

func vrfsConfigForStep(t *testing.T, stepCount *int, configMap map[string]string, model *resource_vrfs.NDFCVrfsModel) string {
	t.Helper()
	*stepCount++
	stepName := fmt.Sprintf("%s_%d", t.Name(), *stepCount)
	tfConfig := new(string)
	helper.GetTFConfigWithSingleResource(stepName, configMap, []interface{}{model}, &tfConfig)
	return *tfConfig
}

func vrfsDefinitionModel(fabricName string, definitions map[string]string) *resource_vrfs.NDFCVrfsModel {
	values := make(map[string]resource_vrfs.NDFCVrfsValue, len(definitions))
	for name, description := range definitions {
		values[name] = resource_vrfs.NDFCVrfsValue{
			CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: description},
		}
	}
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabricName, false, values)
	return model
}

func vrfsAttachmentModel(fabricName, vrfName, selector string, attached bool, freeform string, deployAll, deployVRF bool) *resource_vrfs.NDFCVrfsModel {
	attachments := make(map[string]resource_vrfs.NDFCAttachmentsValue)
	if attached {
		attachments[selector] = resource_vrfs.NDFCAttachmentsValue{FreeformConfig: freeform}
	}
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabricName, deployAll, map[string]resource_vrfs.NDFCVrfsValue{
		vrfName: {
			DeployAttachments: deployVRF,
			Attachments:       attachments,
		},
	})
	return model
}

func vrfsAttachmentOmittedModel(fabricName, vrfName string, deployAll, deployVRF bool) *resource_vrfs.NDFCVrfsModel {
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabricName, deployAll, map[string]resource_vrfs.NDFCVrfsValue{
		vrfName: {DeployAttachments: deployVRF},
	})
	return model
}

func vrfsMultiAttachmentModel(fabricName string, vrfNames []string, selector string, attached bool) *resource_vrfs.NDFCVrfsModel {
	values := make(map[string]resource_vrfs.NDFCVrfsValue, len(vrfNames))
	for _, vrfName := range vrfNames {
		attachments := make(map[string]resource_vrfs.NDFCAttachmentsValue)
		if attached {
			attachments[selector] = resource_vrfs.NDFCAttachmentsValue{FreeformConfig: ""}
		}
		values[vrfName] = resource_vrfs.NDFCVrfsValue{Attachments: attachments}
	}
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabricName, true, values)
	return model
}

func TestAccVrfsResourceDefinitionCRUD(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" {
		t.Fatal("nd.fabric must be set for the VRF acceptance test")
	}
	if cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, and nd.pwd must be set for the VRF acceptance test")
	}

	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	// The lowercase "deploy" segment proves an ordinary definition PUT is not
	// mistaken for the terminal /deploy operation by the shared API guard.
	firstName := "TF_ACC_deploy_A_" + suffix
	secondName := "TF_ACC_VRF_B_" + suffix
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	var model *resource_vrfs.NDFCVrfsModel

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, firstName, secondName),
		Steps: []resource.TestStep{
			{
				Config: func() string {
					model = vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{
						firstName: "Terraform VRF acceptance create",
					})
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFDefinition(client, cfg.ND.Fabric, firstName, "Terraform VRF acceptance create"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{
						firstName: "Terraform VRF acceptance update",
					})
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFDefinition(client, cfg.ND.Fabric, firstName, "Terraform VRF acceptance update"),
				),
			},
			{
				Config: func() string {
					model = vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{
						firstName:  "Terraform VRF acceptance update",
						secondName: "Terraform VRF acceptance second",
					})
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFDefinition(client, cfg.ND.Fabric, firstName, "Terraform VRF acceptance update"),
					checkVRFDefinition(client, cfg.ND.Fabric, secondName, "Terraform VRF acceptance second"),
				),
			},
			{
				Config: func() string {
					model = vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{
						secondName: "Terraform VRF acceptance second",
					})
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFsAbsent(client, cfg.ND.Fabric, firstName),
					checkVRFDefinition(client, cfg.ND.Fabric, secondName, "Terraform VRF acceptance second"),
				),
			},
			{
				Config: func() string {
					model = vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{})
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					// Empty-map cardinality is intentionally checked separately because
					// the generated helper only walks configured map entries.
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs.%", "0"),
					resource.TestCheckResourceAttrSet(vrfsAcceptanceResourceName, "id"),
					checkVRFsAbsent(client, cfg.ND.Fabric, firstName, secondName),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{
						firstName: "Terraform VRF acceptance recreate",
					})
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFDefinition(client, cfg.ND.Fabric, firstName, "Terraform VRF acceptance recreate"),
				),
			},
		},
	})
}

func TestAccVrfsResourceImportDefinitionOnly(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF import acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF import acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	firstName := "TF_ACC_VRF_IMPORT_A_" + suffix
	secondName := "TF_ACC_VRF_IMPORT_B_" + suffix
	definitions := map[string]string{
		firstName:  "Terraform VRF import first",
		secondName: "Terraform VRF import second",
	}
	switchID := cfg.ND.Switches[0]
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	model := vrfsDefinitionModel(cfg.ND.Fabric, definitions)
	if !helper.AddVrfAttachment(&model, firstName, switchID, resource_vrfs.NDFCAttachmentsValue{}) {
		t.Fatal("failed to add the import-source attachment to the typed VRF model")
	}
	config := vrfsConfigForStep(t, &stepCount, configMap, model)
	importID := cfg.ND.Fabric + "/[" + firstName + "," + secondName + "]"
	literalImportID, err := json.Marshal(map[string]any{
		"fabric_name": cfg.ND.Fabric,
		"vrfs":        []string{secondName, firstName},
	})
	if err != nil {
		t.Fatalf("could not encode JSON import ID: %v", err)
	}
	missingName := "TF_ACC_VRF_IMPORT_MISSING_" + suffix

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, firstName, secondName),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFDefinition(client, cfg.ND.Fabric, firstName, definitions[firstName]),
					checkVRFDefinition(client, cfg.ND.Fabric, secondName, definitions[secondName]),
					checkVRFAttachment(client, cfg.ND.Fabric, firstName, switchID, true, "", ""),
				),
			},
			{
				ResourceName:     vrfsAcceptanceResourceName,
				ImportState:      true,
				ImportStateId:    importID,
				ImportStateCheck: checkVRFsDefinitionOnlyImportState(cfg.ND.Fabric, firstName, secondName),
			},
			{
				ResourceName:     vrfsAcceptanceResourceName,
				ImportState:      true,
				ImportStateId:    string(literalImportID),
				ImportStateCheck: checkVRFsDefinitionOnlyImportState(cfg.ND.Fabric, firstName, secondName),
			},
			{
				// Import and its first refresh are definition-only. The following
				// ordinary refresh must resume attachment discovery; because the
				// configured attachment already exists remotely, the plan is empty.
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: config,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFDefinition(client, cfg.ND.Fabric, firstName, definitions[firstName]),
					checkVRFDefinition(client, cfg.ND.Fabric, secondName, definitions[secondName]),
					checkVRFAttachment(client, cfg.ND.Fabric, firstName, switchID, true, "", ""),
				),
			},
			{
				ResourceName:  vrfsAcceptanceResourceName,
				ImportState:   true,
				ImportStateId: cfg.ND.Fabric + "/[" + firstName + "," + missingName + "]",
				ExpectError:   regexp.MustCompile(`cannot import missing VRFs: ` + regexp.QuoteMeta(missingName)),
			},
		},
	})
}

func TestAccVrfsResourceBGPType6(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF BGP acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	secret := "TfAcc" + acctest.RandStringFromCharSet(24, acctest.CharSetAlphaNum)
	rotatedSecret := "TfRot" + acctest.RandStringFromCharSet(24, acctest.CharSetAlphaNum)
	t.Setenv("TF_VAR_vrf_bgp_password", secret)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_BGP_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	bgpModel := func(description, password string) *resource_vrfs.NDFCVrfsModel {
		model := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: description})
		if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
			// The template treats this value only as a presence marker and
			// renders var.vrf_bgp_password, never the secret itself.
			vrf.FabricData.BgpPassword = password
			vrf.FabricData.BgpPasswordType = "type6"
		}) {
			t.Fatal("failed to configure the BGP credential test model")
		}
		return model
	}
	firstModel := bgpModel("Terraform VRF BGP type6 create", secret)
	rotatedModel := bgpModel("Terraform VRF BGP type6 create", rotatedSecret)
	updatedModel := bgpModel("Terraform VRF BGP type6 update", rotatedSecret)
	firstConfig := vrfsConfigForStep(t, &stepCount, configMap, firstModel)
	rotatedConfig := vrfsConfigForStep(t, &stepCount, configMap, rotatedModel)
	updatedConfig := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: firstConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *firstModel, path.Empty()),
					checkVRFBGPCredentialState(vrfName, secret),
					checkVRFBGPCredential(client, cfg.ND.Fabric, vrfName, secret),
				),
			},
			{
				Config:             firstConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				// Change only the sensitive value. This exercises the explicit
				// password comparison that cannot rely on generated scalar logs.
				PreConfig: func() { t.Setenv("TF_VAR_vrf_bgp_password", rotatedSecret) },
				Config:    rotatedConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *rotatedModel, path.Empty()),
					checkVRFBGPCredentialState(vrfName, rotatedSecret),
					checkVRFBGPCredential(client, cfg.ND.Fabric, vrfName, rotatedSecret),
				),
			},
			{
				Config:             rotatedConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: updatedConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *updatedModel, path.Empty()),
					checkVRFBGPCredentialState(vrfName, rotatedSecret),
					checkVRFBGPCredential(client, cfg.ND.Fabric, vrfName, rotatedSecret),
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

func TestAccVrfsResourceDefinitionVPNRouteLeaking(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF route-leaking acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_LEAK_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	var model *resource_vrfs.NDFCVrfsModel
	routeLeakingModel := func(enabled bool) *resource_vrfs.NDFCVrfsModel {
		model = vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: ""})
		if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
			vrf.FabricData.EnableVrfVpnRouteLeaking = boolPtr(enabled)
		}) {
			t.Fatal("failed to configure the route-leaking test model")
		}
		return model
	}
	enabledConfig := vrfsConfigForStep(t, &stepCount, configMap, routeLeakingModel(true))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: enabledConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFDefinitionRouteLeaking(client, cfg.ND.Fabric, vrfName, true),
				),
			},
			{
				Config:             enabledConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: vrfsConfigForStep(t, &stepCount, configMap, routeLeakingModel(false)),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFDefinitionRouteLeaking(client, cfg.ND.Fabric, vrfName, false),
				),
			},
		},
	})
}

func TestAccVrfsResourceDefinitionVPNRouteLeakingFromOmitted(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF route-leaking acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_LEAK_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	definitionPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric) + "/vrfs/" + url.PathEscape(vrfName)
	var putRequests atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if req.Method == http.MethodPut && req.URL.EscapedPath() == definitionPath {
			putRequests.Add(1)
		}
		return false
	}, func(resp *http.Response) error {
		// ND can supply a default false. Model an omitted field until Terraform
		// sends the update, then let the real controller readback through.
		if resp.Request.Method != http.MethodGet || resp.Request.URL.EscapedPath() != definitionPath ||
			resp.StatusCode != http.StatusOK || putRequests.Load() != 0 {
			return nil
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}
		var definition map[string]json.RawMessage
		if err := json.Unmarshal(body, &definition); err != nil {
			return err
		}
		var fabricData map[string]json.RawMessage
		if err := json.Unmarshal(definition["fabricData"], &fabricData); err != nil {
			return err
		}
		delete(fabricData, "enableVrfVpnRouteLeaking")
		definition["fabricData"], err = json.Marshal(fabricData)
		if err != nil {
			return err
		}
		body, err = json.Marshal(definition)
		if err != nil {
			return err
		}
		resp.Body = io.NopCloser(bytes.NewReader(body))
		resp.ContentLength = int64(len(body))
		resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
		resp.Header.Del("Content-Encoding")
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	defer func() { t.Logf("Definition PUT requests: %d", putRequests.Load()) }()

	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	model := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: ""})
	omitted := vrfsConfigForStep(t, &stepCount, configMap, model)
	helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.EnableVrfVpnRouteLeaking = boolPtr(true)
	})
	enabled := vrfsConfigForStep(t, &stepCount, configMap, model)
	attribute := "vrfs." + vrfName + ".enable_vrf_vpn_route_leaking"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: omitted,
				Check:  resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, attribute),
			},
			{
				Config: enabled,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						if count := putRequests.Load(); count != 1 {
							return fmt.Errorf("expected one definition PUT, got %d", count)
						}
						return nil
					},
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, attribute, "true"),
					checkVRFDefinitionRouteLeaking(client, cfg.ND.Fabric, vrfName, true),
				),
			},
			{Config: enabled, PlanOnly: true},
			{Config: omitted, PlanOnly: true},
		},
	})
}

func TestAccVrfsResourceTRMDisabled(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the disabled TRM acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_TRM_OFF_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	model := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: ""})
	if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.TrmData.Trm = boolPtr(false)
		vrf.FabricData.TrmData.Ipv6Trm = boolPtr(false)
	}) {
		t.Fatal("failed to configure the disabled TRM test model")
	}
	config := vrfsConfigForStep(t, &stepCount, configMap, model)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFTRMDisabled(client, cfg.ND.Fabric, vrfName),
				),
			},
			{
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceNoVLAN(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the no-VLAN VRF acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	vlanID := proposeVRFVLANForTest(t, client, cfg.ND.Fabric)
	vrfName := "TF_ACC_VRF_NOVLAN_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	noVLANModel := func(description string) *resource_vrfs.NDFCVrfsModel {
		model := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: description})
		if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
			vrf.FabricData.L3vniWithoutVlan = boolPtr(true)
		}) {
			t.Fatal("failed to configure the no-VLAN test model")
		}
		return model
	}
	firstModel := noVLANModel("Terraform no-VLAN create")
	updatedModel := noVLANModel("Terraform no-VLAN update")
	vlanBackedModel := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Terraform VLAN-backed transition"})
	if !helper.UpdateVrf(&vlanBackedModel, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.VlanId = int64Ptr(vlanID)
		vrf.FabricData.L3vniWithoutVlan = boolPtr(false)
	}) {
		t.Fatal("failed to configure the VLAN-backed test model")
	}
	firstConfig := vrfsConfigForStep(t, &stepCount, configMap, firstModel)
	updatedConfig := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	vlanBackedConfig := vrfsConfigForStep(t, &stepCount, configMap, vlanBackedModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: firstConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *firstModel, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".l3vni_without_vlan", "true"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vlan_id"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".mtu"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".ipv6_link_local"),
					checkVRFNoVLAN(client, cfg.ND.Fabric, vrfName),
				),
			},
			{
				Config:             firstConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: updatedConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *updatedModel, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".l3vni_without_vlan", "true"),
					checkVRFNoVLAN(client, cfg.ND.Fabric, vrfName),
				),
			},
			{
				Config: vlanBackedConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *vlanBackedModel, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".l3vni_without_vlan", "false"),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vlan_id", strconv.FormatInt(vlanID, 10)),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".mtu", "9216"),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".ipv6_link_local", "true"),
					checkVRFVLANBacked(client, cfg.ND.Fabric, vrfName, vlanID),
				),
			},
			{
				Config:             vlanBackedConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: updatedConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *updatedModel, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".l3vni_without_vlan", "true"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vlan_id"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".mtu"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".ipv6_link_local"),
					checkVRFNoVLAN(client, cfg.ND.Fabric, vrfName),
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

func TestAccVrfsResourceAttachmentVPNRouteLeaking(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF attachment route-leaking acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF attachment route-leaking acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_ATTACH_LEAK_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	switchID := cfg.ND.Switches[0]
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	model := vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
	if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.EnableVrfVpnRouteLeaking = boolPtr(false)
	}) || !helper.UpdateVrfAttachment(&model, vrfName, switchID, func(attachment *resource_vrfs.NDFCAttachmentsValue) {
		attachment.InstanceValues.EnableVrfVpnRouteLeaking = boolPtr(true)
	}) {
		t.Fatal("failed to configure the attachment route-leaking test model")
	}
	config := vrfsConfigForStep(t, &stepCount, configMap, model)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "", true),
				),
			},
			{
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceVPNRouteTargetSets(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF route-target acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF route-target acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_RT_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	switchID := cfg.ND.Switches[0]
	definitionImport := []string{"65000:102", "65000:101"}
	definitionExport := []string{"65000:202", "65000:201"}
	attachmentImport := []string{"65000:302", "65000:301"}
	attachmentExport := []string{"65000:402", "65000:401"}
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}

	routeTargetModel := func(definitionIn, definitionOut, attachmentIn, attachmentOut []string) *resource_vrfs.NDFCVrfsModel {
		model := vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
		if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
			vrf.CoreData.RouteTargetImport = definitionIn
			vrf.CoreData.RouteTargetExport = definitionOut
		}) || !helper.UpdateVrfAttachment(&model, vrfName, switchID, func(attachment *resource_vrfs.NDFCAttachmentsValue) {
			attachment.InstanceValues.RouteTargetImport = attachmentIn
			attachment.InstanceValues.RouteTargetExport = attachmentOut
		}) {
			t.Fatal("failed to configure the VPN route-target test model")
		}
		return model
	}

	configuredModel := routeTargetModel(definitionImport, definitionExport, attachmentImport, attachmentExport)
	clearedModel := routeTargetModel([]string{}, []string{}, []string{}, []string{})
	configured := vrfsConfigForStep(t, &stepCount, configMap, configuredModel)
	cleared := vrfsConfigForStep(t, &stepCount, configMap, clearedModel)
	configuredStateChecks := checkVRFRouteTargetState(vrfName, switchID, definitionImport, definitionExport, attachmentImport, attachmentExport)
	clearedStateChecks := checkVRFRouteTargetState(vrfName, switchID, nil, nil, nil, nil)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: configured,
				Check: composeVRFsChecks(
					append(VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *configuredModel, path.Empty()), configuredStateChecks...),
					checkVRFRouteTargets(client, cfg.ND.Fabric, vrfName, switchID, definitionImport, definitionExport, attachmentImport, attachmentExport),
				),
			},
			{Config: configured, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: cleared,
				Check: composeVRFsChecks(
					append(VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *clearedModel, path.Empty()), clearedStateChecks...),
					checkVRFRouteTargets(client, cfg.ND.Fabric, vrfName, switchID, nil, nil, nil, nil),
				),
			},
			{Config: cleared, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceAttachmentCRUD(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF attachment acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF attachment acceptance test")
	}

	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_ATTACH_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	switchID := cfg.ND.Switches[0]
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	var model *resource_vrfs.NDFCVrfsModel

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", true, true)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				ExpectError: regexp.MustCompile(`Conflicting VRF Deploy Scopes`),
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFsAttachmentState(vrfName, switchID, ""),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", ""),
					checkVRFAttachmentVLANMatchesState(client, cfg.ND.Fabric, vrfName, switchID, switchID),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "! Terraform attachment acceptance", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFsAttachmentState(vrfName, switchID, "! Terraform attachment acceptance"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "! Terraform attachment acceptance", ""),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFsAttachmentState(vrfName, switchID, ""),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "pending"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, false, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments.%", "0"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, false, "", "notApplicable"),
				),
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFsAttachmentState(vrfName, switchID, ""),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "pending"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, true)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFsAttachmentState(vrfName, switchID, ""),
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".deploy_attachments", "true"),
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments."+switchID+".attach_state", "deployed"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "deployed"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				ExpectError: regexp.MustCompile(`VRF Deployment Policy Cannot Be Disabled`),
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, false, "", false, true)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments.%", "0"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, false, "", "notApplicable"),
				),
			},
			{
				Config: func() string {
					model = vrfsAttachmentOmittedModel(cfg.ND.Fabric, vrfName, false, true)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, false, "", "notApplicable"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceMultiVRFAttachmentCleanup(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the multi-VRF attachment cleanup acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the multi-VRF attachment cleanup acceptance test")
	}

	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfNames := []string{"TF_ACC_VRF_CLEAN_A_" + suffix, "TF_ACC_VRF_CLEAN_B_" + suffix}
	switchID := cfg.ND.Switches[0]
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	var model *resource_vrfs.NDFCVrfsModel

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfNames...),
		Steps: []resource.TestStep{
			{
				Config: func() string {
					model = vrfsMultiAttachmentModel(cfg.ND.Fabric, vrfNames, switchID, true)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfNames[0], switchID, true, "", "deployed"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfNames[1], switchID, true, "", "deployed"),
				),
			},
			{
				Config: func() string {
					model = vrfsMultiAttachmentModel(cfg.ND.Fabric, vrfNames, switchID, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfNames[0], switchID, false, "", "notApplicable"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfNames[1], switchID, false, "", "notApplicable"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceAttachmentManagementIP(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF management-IP attachment acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF management-IP attachment acceptance test")
	}
	if len(cfg.ND.SwitchIP) == 0 || cfg.ND.SwitchIP[0] == "" {
		t.Skip("nd.switch_ip must contain the management IP paired with nd.switches[0] for the VRF management-IP attachment acceptance test")
	}

	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_ATTACH_IP_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	switchID := cfg.ND.Switches[0]
	switchIP := cfg.ND.SwitchIP[0]
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	var model *resource_vrfs.NDFCVrfsModel

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, "192.0.2.1", true, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				ExpectError: regexp.MustCompile(`attachment selector "192\.0\.2\.1" does not\s+identify a switch`),
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
					if !helper.AddVrfAttachment(&model, vrfName, switchIP, resource_vrfs.NDFCAttachmentsValue{}) {
						t.Fatal("failed to add the management-IP alias to the typed VRF model")
					}
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				ExpectError: regexp.MustCompile(`attachment selectors (?s:.*)resolve to the same switch`),
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchIP, true, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFsAttachmentState(vrfName, switchIP, ""),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "pending"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchIP, true, "! Terraform management-IP attachment", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFsAttachmentState(vrfName, switchIP, "! Terraform management-IP attachment"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "! Terraform management-IP attachment", "pending"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchIP, false, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments.%", "0"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, false, "", "notApplicable"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceDeployAllPolicy(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF deploy policy acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF deploy policy acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_DEPLOY_ALL_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	switchID := cfg.ND.Switches[0]
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	var model *resource_vrfs.NDFCVrfsModel

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "pending"),
				),
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", true, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments."+switchID+".attach_state", "deployed"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "deployed"),
				),
			},
			{
				Config:             vrfsConfigForStep(t, &stepCount, configMap, model),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				ExpectError: regexp.MustCompile(`VRF Deployment Policy Cannot Be Disabled`),
			},
		},
	})
}

const vrfsLegacyBaseline = "Terraform VRF legacy parity baseline"

// Scalars make this focused API snapshot directly comparable. A zero VLAN
// represents an omitted value in the definition readback.
type vrfsLegacySnapshot struct {
	Fabric string `json:"fabricName"`
	Name   string `json:"vrfName"`
	VNI    int64  `json:"vrfId"`
	VLAN   int64  `json:"vlanId"`
	Core   struct {
		Description string `json:"vrfDescription"`
		MTU         int64  `json:"mtu"`
		RoutingTag  int64  `json:"routingTag"`
		MaxBGPPaths int64  `json:"maxBgpPaths"`
		IPv6LL      bool   `json:"ipv6LinkLocal"`
	} `json:"coreData"`
}

func TestAccVrfsResourceBulkDefinitionChanges(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF legacy-parity acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	names := make([]string, 20)
	for i := range names {
		names[i] = fmt.Sprintf("TF_ACC_VRF_P%02d_%s", i+1, suffix)
	}
	ten, fieldName := names[:10], names[2]
	// P01 sorts before P10: a non-atomic update loop would mutate P01 before
	// discovering P10's immutable VNI change, which the snapshot check catches.
	editName, immutableName := names[0], names[9]
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	tenModel := vrfsLegacyModel(cfg.ND.Fabric, ten, "", "", "")
	tenConfig := vrfsConfigForStep(t, &stepCount, configMap, tenModel)
	twentyModel := vrfsLegacyModel(cfg.ND.Fabric, names, "", "", "")
	twentyConfig := vrfsConfigForStep(t, &stepCount, configMap, twentyModel)
	invalidModel := vrfsLegacyModel(cfg.ND.Fabric, ten, "", editName, "Terraform rejected edit")
	invalidConfigMap := map[string]string{
		"RscName":              configMap["RscName"],
		"UseProviderVariables": configMap["UseProviderVariables"],
		"VrfIdFromVariable":    immutableName,
	}
	invalidConfig := vrfsConfigForStep(t, &stepCount, invalidConfigMap, invalidModel)
	invalidVariables := make(config.Variables)
	updatedModel := vrfsLegacyModel(cfg.ND.Fabric, ten, fieldName, editName, "Terraform accepted edit")
	updatedConfig := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	emptyModel := vrfsLegacyModel(cfg.ND.Fabric, nil, fieldName, "", "")
	emptyConfig := vrfsConfigForStep(t, &stepCount, configMap, emptyModel)
	var beforeImmutable, beforeEdit vrfsLegacySnapshot

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, names...),
		Steps: []resource.TestStep{
			{Config: tenConfig, Check: checkVRFsLegacyParity(client, cfg.ND.Fabric, ten, "", "", "", nil)},
			{Config: twentyConfig, Check: checkVRFsLegacyParity(client, cfg.ND.Fabric, names, "", "", "", nil)},
			{Config: tenConfig, Check: resource.ComposeTestCheckFunc(
				checkVRFsLegacyParity(client, cfg.ND.Fabric, ten, "", "", "", nil),
				checkVRFsAbsent(client, cfg.ND.Fabric, names[10:]...),
			)},
			{
				PreConfig: func() {
					beforeImmutable = mustReadVRFsLegacySnapshot(t, client, cfg.ND.Fabric, immutableName)
					beforeEdit = mustReadVRFsLegacySnapshot(t, client, cfg.ND.Fabric, editName)
					changed := beforeImmutable.VNI + 1
					if changed > 16777214 {
						changed = beforeImmutable.VNI - 1
					}
					if beforeImmutable.VNI == 0 || changed == beforeImmutable.VNI {
						t.Fatalf("could not derive a changed vrf_id from %d", beforeImmutable.VNI)
					}
					invalidVariables["vrf_parity_mutated_id"] = config.IntegerVariable(changed)
				},
				Config:          invalidConfig,
				ConfigVariables: invalidVariables,
				ExpectError: regexp.MustCompile(
					`VRF "` + regexp.QuoteMeta(immutableName) + `" vrf_id is immutable after creation`,
				),
			},
			{
				PreConfig: func() {
					requireVRFsLegacyUnchanged(t, client, cfg.ND.Fabric, immutableName, beforeImmutable)
					requireVRFsLegacyUnchanged(t, client, cfg.ND.Fabric, editName, beforeEdit)
				},
				Config: tenConfig, PlanOnly: true, ExpectNonEmptyPlan: false,
			},
			{Config: updatedConfig, Check: checkVRFsLegacyParity(
				client, cfg.ND.Fabric, ten, fieldName, editName, "Terraform accepted edit", &beforeImmutable,
			)},
			{Config: emptyConfig, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs.%", "0"),
				resource.TestCheckResourceAttrSet(vrfsAcceptanceResourceName, "id"),
				checkVRFsAbsent(client, cfg.ND.Fabric, names...),
			)},
			{Config: emptyConfig, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func vrfsLegacyModel(fabric string, names []string, fieldName, editName, editDescription string) *resource_vrfs.NDFCVrfsModel {
	values := make(map[string]resource_vrfs.NDFCVrfsValue, len(names))
	for _, name := range names {
		description := vrfsLegacyBaseline
		if name == editName {
			description = editDescription
		}
		value := resource_vrfs.NDFCVrfsValue{CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: description}}
		if name == fieldName {
			value.CoreData.Mtu = int64Ptr(9100)
			value.CoreData.LoopbackRoutingTag = int64Ptr(2459)
			value.CoreData.MaxBgpPaths = int64Ptr(2)
			value.CoreData.Ipv6LinkLocal = boolPtr(true)
		}
		values[name] = value
	}
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabric, false, values)
	return model
}

func checkVRFsLegacyParity(client *nd.Client, fabric string, names []string, fieldName, editName, editDescription string, immutable *vrfsLegacySnapshot) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		rsc := state.RootModule().Resources[vrfsAcceptanceResourceName]
		if rsc == nil || rsc.Primary == nil || rsc.Primary.Attributes["vrfs.%"] != strconv.Itoa(len(names)) {
			return fmt.Errorf("expected %d VRFs in Terraform state", len(names))
		}
		attrs, vnis, vlans := rsc.Primary.Attributes, map[int64]string{}, map[int64]string{}
		for _, name := range names {
			got, err := readVRFsLegacySnapshot(client, fabric, name)
			if err != nil {
				return err
			}
			if got.Fabric != fabric || got.Name != name || got.VNI == 0 {
				return fmt.Errorf("VRF %q returned incomplete identity/allocation data", name)
			}
			if other := vnis[got.VNI]; other != "" {
				return fmt.Errorf("VRFs %q and %q share vrfId %d", other, name, got.VNI)
			}
			vnis[got.VNI] = name
			prefix := "vrfs." + name + "."
			stateVLAN, hasStateVLAN := attrs[prefix+"vlan_id"]
			if got.VLAN != 0 {
				if other := vlans[got.VLAN]; other != "" {
					return fmt.Errorf("VRFs %q and %q share vlanId %d", other, name, got.VLAN)
				}
				vlans[got.VLAN] = name
				if stateVLAN != strconv.FormatInt(got.VLAN, 10) {
					return fmt.Errorf("VRF %q definition VLAN differed from Nexus Dashboard", name)
				}
			} else if hasStateVLAN {
				return fmt.Errorf("VRF %q state included a definition VLAN absent from Nexus Dashboard", name)
			}
			expectedDescription := vrfsLegacyBaseline
			if name == editName {
				expectedDescription = editDescription
			}
			if attrs[prefix+"vrf_id"] != strconv.FormatInt(got.VNI, 10) ||
				attrs[prefix+"vrf_description"] != expectedDescription || got.Core.Description != expectedDescription {
				return fmt.Errorf("VRF %q Terraform and Nexus Dashboard readback diverged", name)
			}
			if immutable != nil && name == immutable.Name && got.VNI != immutable.VNI {
				return fmt.Errorf("VRF %q vrfId changed after the rejected update", name)
			}
			if name == fieldName && (got.Core.MTU != 9100 || got.Core.RoutingTag != 2459 ||
				got.Core.MaxBGPPaths != 2 || !got.Core.IPv6LL || attrs[prefix+"mtu"] != "9100" ||
				attrs[prefix+"loopback_routing_tag"] != "2459" || attrs[prefix+"max_bgp_paths"] != "2" ||
				attrs[prefix+"ipv6_link_local"] != "true") {
				return fmt.Errorf("VRF %q legacy-field readback diverged", name)
			}
		}
		return nil
	}
}

func readVRFsLegacySnapshot(client *nd.Client, fabric, name string) (vrfsLegacySnapshot, error) {
	var decoded vrfsLegacySnapshot
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	request := api.NewVrfAPI(client, fabric).Definition(name)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := request.Get(opts.Mods(nil)...)
	if err != nil {
		return decoded, fmt.Errorf("VRF %q legacy-parity read failed: %w", name, err)
	}
	if err := json.Unmarshal(response, &decoded); err != nil {
		return decoded, fmt.Errorf("VRF %q returned malformed JSON: %w", name, err)
	}
	return decoded, nil
}

func mustReadVRFsLegacySnapshot(t *testing.T, client *nd.Client, fabric, name string) vrfsLegacySnapshot {
	t.Helper()
	got, err := readVRFsLegacySnapshot(client, fabric, name)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func requireVRFsLegacyUnchanged(t *testing.T, client *nd.Client, fabric, name string, before vrfsLegacySnapshot) {
	t.Helper()
	if after := mustReadVRFsLegacySnapshot(t, client, fabric, name); after != before {
		t.Fatalf("rejected update mutated VRF %q: before=%+v after=%+v", name, before, after)
	}
}

func vrfsParitySwitchPair(t *testing.T, cfg *helper.Config) (string, string, string, string) {
	t.Helper()
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for VRF attachment parity tests")
	}
	if len(cfg.ND.Switches) < 2 || len(cfg.ND.SwitchIP) < 2 {
		t.Skip("nd.switches and nd.switch_ip must contain two aligned independent switches")
	}
	serialA, ipA, serialB, ipB := cfg.ND.Switches[0], cfg.ND.SwitchIP[0], cfg.ND.Switches[1], cfg.ND.SwitchIP[1]
	if serialA == "" || ipA == "" || serialB == "" || ipB == "" || serialA == serialB || ipA == ipB {
		t.Skip("the first two switch serial/IP pairs must be populated and distinct")
	}
	return serialA, ipA, serialB, ipB
}

func vrfsParityRowChecks(client *nd.Client, fabric, vrf, selector, serial, freeform, status string) []resource.TestCheckFunc {
	prefix := "vrfs." + vrf + ".attachments." + selector
	return []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, prefix+".attached", "true"),
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, prefix+".freeform_config", freeform),
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, prefix+".attach_state", status),
		resource.TestCheckResourceAttrSet(vrfsAttachmentResourceName, prefix+".vlan"),
		checkVRFAttachment(client, fabric, vrf, serial, true, freeform, status),
	}
}

func checkVRFAttachmentLoopbacks(client *nd.Client, fabric, vrf, serial string, id int64, ipv4, ipv6 string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		payload, err := json.Marshal(map[string]any{"vrfNames": []string{vrf}, "switchIds": []string{serial}})
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		request := api.NewVrfAPI(client, fabric).AttachmentQuery(0, 500)
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		result, err := request.Post(payload, &opts)
		if err != nil {
			return fmt.Errorf("VRF %q loopback readback failed: %w", vrf, err)
		}
		response := []byte(result.Raw)
		var decoded struct {
			Attachments []struct {
				SwitchID       string `json:"switchId"`
				InstanceValues struct {
					ID   *int64 `json:"loopbackId"`
					IPv4 string `json:"loopbackIpv4Address"`
					IPv6 string `json:"loopbackIpv6Address"`
				} `json:"instanceValues"`
			} `json:"attachments"`
		}
		if json.Unmarshal(response, &decoded) != nil || len(decoded.Attachments) != 1 {
			return fmt.Errorf("VRF %q loopback readback was not one valid attachment row", vrf)
		}
		got := decoded.Attachments[0]
		if got.SwitchID != serial || got.InstanceValues.ID == nil || *got.InstanceValues.ID != id || got.InstanceValues.IPv4 != ipv4 || got.InstanceValues.IPv6 != ipv6 {
			return fmt.Errorf("VRF %q loopback readback did not match id=%d ipv4=%q ipv6=%q", vrf, id, ipv4, ipv6)
		}
		return nil
	}
}

func TestAccVrfsResourceAttachmentMixedSelectorsAndFields(t *testing.T) {
	cfg := helper.GetConfig("global")
	serialA, _, serialB, ipB := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	vrf := "TF_ACC_VRF_ATTACH_FIELDS_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	sibling := "! First line on the second switch\n! This attachment is unchanged"
	loopID, loopIPv4, loopIPv6 := int64(1001), "192.0.2.10", "2001:db8::68"
	cases := []struct {
		freeform     string
		removeSecond bool
		loopback     bool
	}{
		{},
		{freeform: "! Terraform first freeform line\n! Terraform second freeform line"},
		{freeform: "! Terraform updated first line\n! Terraform updated second line"},
		{}, // explicit empty string clears the preceding multiline value
		{removeSecond: true},
		{}, // reattach the second switch using the same management-IP selector
		{loopback: true},
	}
	steps := make([]resource.TestStep, 0, len(cases)+1)
	var lastConfig string
	for _, testCase := range cases {
		first := resource_vrfs.NDFCAttachmentsValue{FreeformConfig: testCase.freeform}
		if testCase.loopback {
			first.InstanceValues.LoopbackId = int64Ptr(loopID)
			first.InstanceValues.LoopbackIpv4, first.InstanceValues.LoopbackIpv6 = loopIPv4, loopIPv6
		}
		attachments := map[string]resource_vrfs.NDFCAttachmentsValue{serialA: first}
		if !testCase.removeSecond {
			attachments[ipB] = resource_vrfs.NDFCAttachmentsValue{FreeformConfig: sibling}
		}
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, cfg.ND.Fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
			vrf: {Attachments: attachments},
		})
		lastConfig = vrfsConfigForStep(t, &stepCount, configMap, model)
		checks := VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty())
		checks = append(checks, resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrf+".attachments.%", strconv.Itoa(len(attachments))))
		checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, vrf, serialA, serialA, testCase.freeform, "pending")...)
		if testCase.removeSecond {
			checks = append(checks, checkVRFAttachment(client, cfg.ND.Fabric, vrf, serialB, false, "", "notApplicable"))
		} else {
			checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, vrf, ipB, serialB, sibling, "pending")...)
		}
		if testCase.loopback {
			// No guessed fallback: unsupported platforms must return their ND error;
			// supported platforms must reflect all three explicit values exactly.
			checks = append(checks, checkVRFAttachmentLoopbacks(client, cfg.ND.Fabric, vrf, serialA, loopID, loopIPv4, loopIPv6))
		}
		steps = append(steps, resource.TestStep{Config: lastConfig, Check: resource.ComposeTestCheckFunc(checks...)})
	}
	steps = append(steps, resource.TestStep{Config: lastConfig, PlanOnly: true, ExpectNonEmptyPlan: false})
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, serialA)
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, serialB)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrf),
		Steps:                    steps,
	})
}

func TestAccVrfsResourceDeployScopesManagementIP(t *testing.T) {
	for _, scope := range []struct {
		name, siblingStatus string
		root                bool
	}{
		{name: "per_vrf", siblingStatus: "pending"},
		{name: "root", siblingStatus: "deployed", root: true},
	} {
		t.Run(scope.name, func(t *testing.T) {
			cfg := helper.GetConfig("global")
			serialA, ipA, serialB, ipB := vrfsParitySwitchPair(t, cfg)
			setVRFsAcceptanceEnv(t, cfg)
			client := newVRFsAcceptanceClient(t, cfg)
			suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
			target, sibling := "TF_ACC_VRF_DEP_A_"+suffix, "TF_ACC_VRF_DEP_B_"+suffix
			var stepCount int
			configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
			build := func(added bool) *resource_vrfs.NDFCVrfsModel {
				targetAttachments := map[string]resource_vrfs.NDFCAttachmentsValue{ipA: {FreeformConfig: ""}}
				if added {
					targetAttachments[ipB] = resource_vrfs.NDFCAttachmentsValue{FreeformConfig: ""}
				}
				var model *resource_vrfs.NDFCVrfsModel
				helper.GenerateVrfsObject(&model, cfg.ND.Fabric, scope.root, map[string]resource_vrfs.NDFCVrfsValue{
					target:  {DeployAttachments: !scope.root, Attachments: targetAttachments},
					sibling: {Attachments: map[string]resource_vrfs.NDFCAttachmentsValue{ipB: {FreeformConfig: ""}}},
				})
				return model
			}
			step := func(model *resource_vrfs.NDFCVrfsModel, added bool) resource.TestStep {
				checks := VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty())
				checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, target, ipA, serialA, "", "deployed")...)
				checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, sibling, ipB, serialB, "", scope.siblingStatus)...)
				if added {
					checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, target, ipB, serialB, "", "deployed")...)
				}
				return resource.TestStep{Config: vrfsConfigForStep(t, &stepCount, configMap, model), Check: resource.ComposeTestCheckFunc(checks...)}
			}
			initial, added := build(false), build(true)
			initialStep, addedStep := step(initial, false), step(added, true)
			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t, "vrfs")
					requireVRFsSwitchReady(t, client, cfg.ND.Fabric, serialA)
					requireVRFsSwitchReady(t, client, cfg.ND.Fabric, serialB)
				},
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, target, sibling),
				Steps: []resource.TestStep{
					initialStep,
					addedStep, // add a management-IP attachment while the policy is already enabled
					{Config: addedStep.Config, PlanOnly: true, ExpectNonEmptyPlan: false},
				},
			})
		})
	}
}

type vrfsDeployCase struct {
	name, status         string
	deployAll, deployVRF bool
}

func vrfsLifecycleSetup(t *testing.T) (*helper.Config, *nd.Client, string) {
	t.Helper()
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF lifecycle acceptance tests")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF lifecycle acceptance tests")
	}
	setVRFsAcceptanceEnv(t, cfg)
	return cfg, newVRFsAcceptanceClient(t, cfg), cfg.ND.Switches[0]
}

func vrfsLifecycleValue(description, selector, freeform string, deploy bool) resource_vrfs.NDFCVrfsValue {
	return resource_vrfs.NDFCVrfsValue{
		CoreData:          resource_vrfs.NDFCCoreDataValue{VrfDescription: description},
		DeployAttachments: deploy,
		Attachments: map[string]resource_vrfs.NDFCAttachmentsValue{
			selector: {FreeformConfig: freeform},
		},
	}
}

func vrfsLifecycleChecks(resourceName string, model *resource_vrfs.NDFCVrfsModel, checks ...resource.TestCheckFunc) resource.TestCheckFunc {
	return composeVRFsChecks(VrfsModelHelperStateCheck(resourceName, *model, path.Empty()), checks...)
}

func TestAccVrfsResourceMixedLifecycle(t *testing.T) {
	cfg, client, _ := vrfsLifecycleSetup(t)
	if len(cfg.ND.Switches) < 4 {
		t.Skip("nd.switches must contain four independent switch serials for the VRF mixed lifecycle stress test")
	}
	switches := cfg.ND.Switches[:4]
	seen := make(map[string]bool, len(switches))
	for _, serial := range switches {
		if serial == "" || seen[serial] {
			t.Fatal("the first four nd.switches entries must be distinct, nonempty serial numbers")
		}
		seen[serial] = true
	}
	switchA, switchB, switchC, switchD := switches[0], switches[1], switches[2], switches[3]
	fabric := cfg.ND.Fabric
	for _, tc := range []vrfsDeployCase{
		{name: "no_deploy", status: "pending"},
		{name: "per_vrf", status: "deployed", deployVRF: true},
		{name: "resource", status: "deployed", deployAll: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
			a, b, c := "TF_ACC_VRF_MIX_A_"+suffix, "TF_ACC_VRF_MIX_B_"+suffix, "TF_ACC_VRF_MIX_C_"+suffix
			d, e := "TF_ACC_VRF_MIX_D_"+suffix, "TF_ACC_VRF_MIX_E_"+suffix
			names := []string{a, b, c, d, e}
			var stepCount int
			configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}

			initialC := vrfsLifecycleValue("C initial", switchC, "! C retained", tc.deployVRF)
			initialC.Attachments[switchA] = resource_vrfs.NDFCAttachmentsValue{FreeformConfig: "! C old A"}
			initialC.Attachments[switchB] = resource_vrfs.NDFCAttachmentsValue{FreeformConfig: "! C old B"}
			retainedD := vrfsLifecycleValue("D retained", switchB, "! D retained", tc.deployVRF)
			var initial *resource_vrfs.NDFCVrfsModel
			helper.GenerateVrfsObject(&initial, fabric, tc.deployAll, map[string]resource_vrfs.NDFCVrfsValue{
				a: vrfsLifecycleValue("A initial", switchA, "! A initial", tc.deployVRF),
				b: vrfsLifecycleValue("B initial", switchB, "! B initial", tc.deployVRF),
				c: initialC,
				d: retainedD,
			})

			updatedC := vrfsLifecycleValue("C updated", switchC, "! C retained", tc.deployVRF)
			updatedC.Attachments[switchD] = resource_vrfs.NDFCAttachmentsValue{FreeformConfig: "! C new D"}
			var updated *resource_vrfs.NDFCVrfsModel
			helper.GenerateVrfsObject(&updated, fabric, tc.deployAll, map[string]resource_vrfs.NDFCVrfsValue{
				c: updatedC,
				d: retainedD,
				e: vrfsLifecycleValue("E added", switchA, "! E added", tc.deployVRF),
			})
			initialConfig := vrfsConfigForStep(t, &stepCount, configMap, initial)
			updatedConfig := vrfsConfigForStep(t, &stepCount, configMap, updated)

			checkModel := func(model *resource_vrfs.NDFCVrfsModel, extra ...resource.TestCheckFunc) resource.TestCheckFunc {
				checks := []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs.%", strconv.Itoa(len(model.Vrfs))),
				}
				for _, name := range names {
					value, exists := model.Vrfs[name]
					if !exists {
						continue
					}
					checks = append(checks,
						checkVRFDefinition(client, fabric, name, value.CoreData.VrfDescription),
						resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+name+".attachments.%", strconv.Itoa(len(value.Attachments))),
					)
					for _, serial := range switches {
						if attachment, exists := value.Attachments[serial]; exists {
							checks = append(checks, vrfsParityRowChecks(client, fabric, name, serial, serial, attachment.FreeformConfig, tc.status)...)
						}
					}
				}
				return vrfsLifecycleChecks(vrfsAttachmentResourceName, model, append(checks, extra...)...)
			}
			var beforeC, beforeD vrfsLegacySnapshot
			checkRetainedIDs := func(_ *terraform.State) error {
				for _, before := range []vrfsLegacySnapshot{beforeC, beforeD} {
					after := mustReadVRFsLegacySnapshot(t, client, fabric, before.Name)
					if before.VNI != after.VNI || before.VLAN != after.VLAN {
						return fmt.Errorf("mixed update changed VNI or VLAN for retained VRF %q", before.Name)
					}
				}
				return nil
			}

			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t, "vrfs")
					for _, serial := range switches {
						requireVRFsSwitchReady(t, client, fabric, serial)
					}
				},
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				CheckDestroy:             checkVRFsAbsent(client, fabric, names...),
				Steps: []resource.TestStep{
					{Config: initialConfig, Check: checkModel(initial)},
					{
						PreConfig: func() {
							beforeC = mustReadVRFsLegacySnapshot(t, client, fabric, c)
							beforeD = mustReadVRFsLegacySnapshot(t, client, fabric, d)
						},
						Config: updatedConfig,
						Check: checkModel(updated,
							checkVRFsAbsent(client, fabric, a, b),
							checkVRFAttachment(client, fabric, c, switchA, false, "", "notApplicable"),
							checkVRFAttachment(client, fabric, c, switchB, false, "", "notApplicable"),
							checkRetainedIDs),
					},
					{Config: updatedConfig, PlanOnly: true},
				},
			})
		})
	}
}

func TestAccVrfsResourceExternalDrift(t *testing.T) {
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	retained := "TF_ACC_VRF_DRIFT_A_" + suffix
	missing := "TF_ACC_VRF_DRIFT_B_" + suffix
	const retainedDescription = "Terraform retained drift VRF"
	const missingDescription = "Terraform recreated drift VRF"
	const freeform = "! Terraform external drift"

	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		retained: vrfsLifecycleValue(retainedDescription, switchID, freeform, false),
		missing:  {CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: missingDescription}},
	})
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	config := vrfsConfigForStep(t, &stepCount, configMap, model)
	var retainedBefore vrfsDefinitionResponse
	checkRetainedIdentity := func(_ *terraform.State) error {
		retainedAfter, err := readVRFDefinitionForTest(client, fabric, retained)
		if err != nil {
			return err
		}
		if retainedBefore.VRFID == nil || retainedAfter.VRFID == nil || *retainedBefore.VRFID != *retainedAfter.VRFID ||
			!equalOptionalInt64(retainedBefore.VLANID, retainedAfter.VLANID) ||
			retainedAfter.CoreData.Description != retainedDescription {
			return fmt.Errorf("out-of-band drift reconciliation changed retained VRF %q identity", retained)
		}
		return nil
	}
	checkConverged := vrfsLifecycleChecks(
		vrfsAttachmentResourceName,
		model,
		checkVRFDefinition(client, fabric, retained, retainedDescription),
		checkVRFDefinition(client, fabric, missing, missingDescription),
		checkVRFAttachment(client, fabric, retained, switchID, true, freeform, ""),
		checkRetainedIdentity,
	)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, retained, missing),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: vrfsLifecycleChecks(
					vrfsAttachmentResourceName,
					model,
					checkVRFDefinition(client, fabric, retained, retainedDescription),
					checkVRFDefinition(client, fabric, missing, missingDescription),
					checkVRFAttachment(client, fabric, retained, switchID, true, freeform, ""),
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig: func() {
					var err error
					retainedBefore, err = readVRFDefinitionForTest(client, fabric, retained)
					if err != nil {
						t.Fatal(err)
					}
					removeVRFDefinitionsForTest(t, client, fabric, missing)
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{Config: config, Check: checkConverged},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig: func() {
					externalDetachVRFAttachmentForTest(t, client, fabric, retained, switchID)
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{Config: config, Check: checkConverged},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceUnownedDefinitionCollision(t *testing.T) {
	cfg, client, _ := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	owned, unowned := "TF_ACC_VRF_OWNED_"+suffix, "TF_ACC_VRF_UNOWNED_"+suffix
	const ownedDescription, unownedDescription = "Terraform owned VRF", "VRF created outside Terraform"
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	valid := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{
		owned: ownedDescription,
	}))
	collision := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{
		owned: "Rejected ownership attempt", unowned: "Rejected ownership attempt",
	}))
	expectCollision := regexp.MustCompile(`(?s)VRF "` + regexp.QuoteMeta(unowned) + `" already exists.*import it instead`)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			if err := checkVRFsAbsent(client, fabric, owned, unowned)(nil); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
			fabricAPI.FabricName = url.PathEscape(fabric)
			body, err := fabricAPI.Get(nd.NoLogPayload)
			if err != nil {
				t.Fatalf("read fixture fabric: %v", err)
			}
			var remote struct {
				Management struct {
					Type string `json:"type"`
				} `json:"management"`
			}
			if err := json.Unmarshal(body, &remote); err != nil || remote.Management.Type == "" {
				t.Fatal("fixture fabric returned no management type")
			}

			payload, err := json.Marshal(map[string]any{"vrfs": []map[string]any{{
				"fabricName": fabric, "vrfName": unowned, "vrfType": remote.Management.Type,
				"coreData": map[string]any{"vrfDescription": unownedDescription},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			vrfAPI := api.NewVrfAPI(client, fabric)
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				cleanup, err := json.Marshal(map[string][]string{"vrfNames": {unowned}})
				if err != nil {
					t.Error(err)
					return
				}
				cleanupOpts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
				_, err = vrfAPI.Remove().Post(cleanup, &cleanupOpts)
				if checkErr := checkVRFsAbsent(client, fabric, unowned)(nil); checkErr != nil {
					t.Error(errors.Join(err, checkErr))
				}
			})
			if _, err := vrfAPI.Definitions().Post(payload, &opts); err != nil {
				t.Fatalf("create unmanaged VRF fixture: %v", err)
			}
			if err := checkVRFDefinition(client, fabric, unowned, unownedDescription)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkVRFsAbsent(client, fabric, owned),
			checkVRFDefinition(client, fabric, unowned, unownedDescription),
		),
		Steps: []resource.TestStep{
			{Config: collision, ExpectError: expectCollision},
			{
				PreConfig: func() {
					if err := checkVRFsAbsent(client, fabric, owned)(nil); err != nil {
						t.Fatal(err)
					}
				},
				Config: valid,
				Check:  checkVRFDefinition(client, fabric, owned, ownedDescription),
			},
			{Config: collision, ExpectError: expectCollision},
			{
				Config: valid,
				Check: resource.ComposeTestCheckFunc(
					checkVRFDefinition(client, fabric, owned, ownedDescription),
					checkVRFDefinition(client, fabric, unowned, unownedDescription),
				),
			},
			{Config: valid, PlanOnly: true},
		},
	})
}

func TestAccVrfsResourceCreateAndUpdatePreflight(t *testing.T) {
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	fabricPath := "/api/v1/manage/fabrics/" + fabric + "/"
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	missingFabric := "TF_ACC_VRF_MISSING_FAB_" + suffix
	missingFabricPath := "/api/v1/manage/fabrics/" + missingFabric + "/"
	const ambiguousIP = "192.0.2.34"
	const aliasIP = "192.0.2.35"
	const aliasFabricIP = "192.0.2.36"
	// Only one serial belongs to the real switch. With the shared IP omitted,
	// the subsequent valid apply still has to resolve that serial.
	inventory, err := json.Marshal(map[string]any{"switches": []map[string]string{
		{"serialNumber": switchID, "ip": ambiguousIP},
		// Cross the two controller address fields and include a third row so
		// both collision branches are covered without relying on row order.
		{"serialNumber": "TF_ACC_OTHER_SWITCH_A", "fabricManagementIp": ambiguousIP},
		{"serialNumber": "TF_ACC_OTHER_SWITCH_B", "ip": ambiguousIP},
		// Both unique aliases must resolve to this one serial. The test uses
		// them together so validation stops before the fake switch reaches ND.
		{"serialNumber": "TF_ACC_ALIAS_SWITCH", "ip": aliasIP, "fabricManagementIp": aliasFabricIP},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var checking atomic.Bool
	var writes atomic.Int32
	var missingFabricChildRequests atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if strings.HasPrefix(req.URL.Path, missingFabricPath) {
			missingFabricChildRequests.Add(1)
		}
		if checking.Load() && strings.HasPrefix(req.URL.Path, fabricPath) &&
			(req.Method == http.MethodPut || req.Method == http.MethodDelete ||
				req.Method == http.MethodPost && req.URL.Path != fabricPath+"vrfAttachments/query") {
			writes.Add(1)
		}
		if req.Method == http.MethodGet && req.URL.Path == fabricPath+"switches" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(inventory)
			return true
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	trackWrites := func() {
		writes.Store(0)
		checking.Store(true)
	}
	checkNoWrites := func() {
		checking.Store(false)
		if count := writes.Load(); count != 0 {
			t.Fatalf("rejected apply sent %d mutating VRF requests", count)
		}
	}

	keep, bad := "TF_ACC_VRF_PREF_A_"+suffix, "TF_ACC_VRF_PREF_Z_"+suffix
	const description, freeform = "Preflight retained VRF", "! Preflight retained attachment"
	existing := vrfsLifecycleValue(description, switchID, freeform, false)
	existing.VlanId = int64Ptr(proposeVRFVLANForTest(t, client, fabric))
	invalid := resource_vrfs.NDFCVrfsValue{
		FabricData: resource_vrfs.NDFCFabricDataValue{
			L3vniWithoutVlan: boolPtr(false),
			Netflow:          boolPtr(true),
		},
	}
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	render := func(fabricName string, values map[string]resource_vrfs.NDFCVrfsValue) string {
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, fabricName, false, values)
		return vrfsConfigForStep(t, &stepCount, configMap, model)
	}
	validVRFs := map[string]resource_vrfs.NDFCVrfsValue{keep: existing}
	ambiguous := vrfsLifecycleValue(description, ambiguousIP, freeform, false)
	ambiguous.VlanId = existing.VlanId
	aliases := vrfsLifecycleValue(description, aliasIP, freeform, false)
	aliases.VlanId = existing.VlanId
	aliases.Attachments[aliasFabricIP] = resource_vrfs.NDFCAttachmentsValue{FreeformConfig: freeform}
	rejectedCreate := render(fabric, map[string]resource_vrfs.NDFCVrfsValue{keep: existing, bad: invalid})
	valid := render(fabric, validVRFs)
	rejectedUpdate := render(fabric, map[string]resource_vrfs.NDFCVrfsValue{bad: invalid})
	expectedError := regexp.MustCompile(`netflow_monitor\s+is\s+required\s+when\s+netflow=true`)
	expectedFabricError := regexp.MustCompile(regexp.QuoteMeta(fmt.Sprintf("fabric %q", missingFabric)) +
		`\s+lookup\s+failed:\s+HTTP\s+Request\s+failed:\s+StatusCode\s+404`)
	var before vrfsDefinitionResponse

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, keep, bad),
		Steps: []resource.TestStep{
			{
				Config:      render(missingFabric, validVRFs),
				ExpectError: expectedFabricError,
			},
			{
				PreConfig: func() {
					if count := missingFabricChildRequests.Load(); count != 0 {
						t.Fatalf("invalid fabric apply sent %d requests for switches or VRFs", count)
					}
					trackWrites()
				},
				Config:      render(fabric, map[string]resource_vrfs.NDFCVrfsValue{keep: ambiguous}),
				ExpectError: regexp.MustCompile(`attachment\s+selector\s+"` + regexp.QuoteMeta(ambiguousIP) + `"\s+does\s+not\s+identify\s+a\s+switch`),
			},
			{
				PreConfig: func() {
					checkNoWrites()
					trackWrites()
				},
				Config:      render(fabric, map[string]resource_vrfs.NDFCVrfsValue{keep: aliases}),
				ExpectError: regexp.MustCompile(`attachment selectors (?s:.*)resolve to the same switch`),
			},
			{
				PreConfig: func() {
					checkNoWrites()
					trackWrites()
				},
				Config:      rejectedCreate,
				ExpectError: expectedError,
			},
			{
				PreConfig: func() {
					checkNoWrites()
					if err := checkVRFsAbsent(client, fabric, keep, bad)(nil); err != nil {
						t.Fatal(err)
					}
				},
				Config: valid,
				Check: resource.ComposeTestCheckFunc(
					checkVRFDefinition(client, fabric, keep, description),
					checkVRFAttachment(client, fabric, keep, switchID, true, freeform, "pending"),
				),
			},
			{
				PreConfig: func() {
					var err error
					before, err = readVRFDefinitionForTest(client, fabric, keep)
					if err != nil {
						t.Fatal(err)
					}
					trackWrites()
				},
				Config:      rejectedUpdate,
				ExpectError: expectedError,
			},
			{
				PreConfig: func() {
					checkNoWrites()
					after, err := readVRFDefinitionForTest(client, fabric, keep)
					if err != nil {
						t.Fatal(err)
					}
					if before.VRFID == nil || before.VLANID == nil || after.VRFID == nil || after.VLANID == nil ||
						*after.VRFID != *before.VRFID || *after.VLANID != *before.VLANID || after.CoreData.Description != description {
						t.Fatalf("rejected update changed VRF %q identity or definition", keep)
					}
					if err := checkVRFAttachment(client, fabric, keep, switchID, true, freeform, "pending")(nil); err != nil {
						t.Fatal(err)
					}
					if err := checkVRFsAbsent(client, fabric, bad)(nil); err != nil {
						t.Fatal(err)
					}
				},
				Config: valid, PlanOnly: true,
			},
		},
	})
}

func TestAccVrfsResourceControllerRejection(t *testing.T) {
	cfg := helper.GetConfig("global")
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	// The target controller's standalone VXLAN template rejects a 33-character name.
	name := "TF_ACC_VRF_DEPLOY_SIBLING_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, cfg.ND.Fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		name: {FabricData: resource_vrfs.NDFCFabricDataValue{L3vniWithoutVlan: boolPtr(true)}},
	})
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	expected := "VRF Name should be less than or equal to 32 characters"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, name),
		Steps: []resource.TestStep{
			{
				Config:      vrfsConfigForStep(t, &stepCount, configMap, model),
				ExpectError: regexp.MustCompile(strings.Join(strings.Fields(expected), `\s+`)),
			},
		},
	})
}

func TestAccVrfsResourceDetachRecovery(t *testing.T) {
	// Keep injected 503 responses visible to the provider convergence loop
	// while the resource uses the provider's shared SDK client.
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF detach retry test")
	}
	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_RETRY_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	switchID := cfg.ND.Switches[0]
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	fabricName := cfg.ND.Fabric
	const freeform = "! Terraform detach recovery"
	fabricPath := "/api/v1/manage/fabrics/" + fabricName
	previewPath, attachmentPath := fabricPath+"/vrfActions/preview", fabricPath+"/vrfAttachments"
	var previewFailures atomic.Int32
	var detachCount atomic.Int32
	var holdDetachStatus atomic.Bool
	failPreview := func(count int32) {
		previewFailures.Store(count)
		detachCount.Store(0)
		holdDetachStatus.Store(true)
	}
	// ND can complete a detach before it needs another deploy. Keep this
	// fixture's accepted detach pending until the proxy forwards a preview.
	pendingAttachment, err := json.Marshal(map[string]any{
		"attachments": []map[string]any{{
			"vrfName": vrfName, "switchId": switchID, "attach": false, "status": "pending",
		}},
		"meta": map[string]any{"counts": map[string]int{"remaining": 0, "total": 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if req.Method != http.MethodPost || req.URL.Path != previewPath {
			return false
		}
		left := previewFailures.Load()
		if left > 0 && previewFailures.CompareAndSwap(left, left-1) {
			http.Error(w, "injected transient VRF cleanup preview failure", http.StatusServiceUnavailable)
			return true
		}
		holdDetachStatus.Store(false)
		return false
	}, func(resp *http.Response) error {
		if !holdDetachStatus.Load() || resp.Request.Method != http.MethodPost {
			return nil
		}
		switch resp.Request.URL.Path {
		case attachmentPath:
			if resp.StatusCode == http.StatusMultiStatus {
				detachCount.Add(1)
			}
		case attachmentPath + "/query":
			if resp.StatusCode == http.StatusOK && detachCount.Load() != 0 {
				resp.Body.Close()
				resp.Body = io.NopCloser(bytes.NewReader(pendingAttachment))
				resp.ContentLength = int64(len(pendingAttachment))
				resp.Header.Set("Content-Length", strconv.Itoa(len(pendingAttachment)))
				resp.Header.Del("Content-Encoding")
			}
		}
		return nil
	})
	setVRFsAcceptanceEnv(t, cfg)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	attachedModel := vrfsAttachmentModel(fabricName, vrfName, switchID, true, freeform, false, true)
	detachedModel := vrfsAttachmentModel(fabricName, vrfName, switchID, false, "", false, true)
	attached := vrfsConfigForStep(t, &stepCount, configMap, attachedModel)
	detached := vrfsConfigForStep(t, &stepCount, configMap, detachedModel)
	checkDeployed := checkVRFAttachment(client, fabricName, vrfName, switchID, true, freeform, "deployed")
	checkReattached := composeVRFsChecks(
		VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *attachedModel, path.Empty()),
		checkVRFsAttachmentState(vrfName, switchID, freeform),
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments."+switchID+".attach_state", "deployed"),
		checkDeployed,
	)
	checkDetached := resource.ComposeTestCheckFunc(
		func(_ *terraform.State) error {
			if previewFailures.Load() != 0 || detachCount.Load() != 1 {
				return fmt.Errorf("cleanup must retry preview without repeating detach")
			}
			return nil
		},
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments.%", "0"),
		checkVRFAttachment(client, fabricName, vrfName, switchID, false, "", "notApplicable"),
	)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabricName, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabricName, vrfName),
		Steps: []resource.TestStep{
			{
				Config: attached,
				Check:  checkDeployed,
			},
			{
				PreConfig: func() { failPreview(1) },
				Config:    detached,
				Check:     checkDetached,
			},
			{Config: detached, PlanOnly: true},
			{Config: attached, Check: checkDeployed},
			{
				// Reject the initial preview and both retries. The next apply
				// can send a real preview without reattaching the VRF.
				PreConfig:   func() { failPreview(3) },
				Config:      detached,
				ExpectError: regexp.MustCompile(`attachments did not converge within 2m0s after\s+3 submission attempts`),
			},
			{Config: detached, PlanOnly: true, ExpectNonEmptyPlan: true},
			{Config: attached, PlanOnly: true, ExpectNonEmptyPlan: true},
			{Config: attached, Check: checkReattached},
			{Config: attached, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig: func() { failPreview(0) },
				Config:    detached,
				Check:     checkDetached,
			},
			{Config: detached, PlanOnly: true},
		},
	})
}

func TestAccVrfsResourceAmbiguousResponseRecovery(t *testing.T) {
	// Make the provider FSM, rather than SDK retries, observe the injected
	// responses and prove recovery from controller-side success.
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_AMBIG_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	deployPath := fabricPath + "/vrfActions/deploy"
	var loseDeployResponse atomic.Bool
	var loseDetachResponse atomic.Bool
	var countDeployResponses atomic.Bool
	var countDetachResponses atomic.Bool
	var deployResponses atomic.Int32
	var detachResponses atomic.Int32

	proxy := vrfsAcceptanceProxy(t, cfg, func(http.ResponseWriter, *http.Request) bool { return false }, func(resp *http.Response) error {
		if resp.Request.Method != http.MethodPost {
			return nil
		}
		switch resp.Request.URL.EscapedPath() {
		case deployPath:
			if countDeployResponses.Load() {
				deployResponses.Add(1)
			}
			if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices &&
				loseDeployResponse.CompareAndSwap(true, false) {
				replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"injected lost deploy response"}`))
			}
		case attachmentPath:
			if countDetachResponses.Load() {
				detachResponses.Add(1)
			}
			if resp.StatusCode == http.StatusMultiStatus && loseDetachResponse.CompareAndSwap(true, false) {
				// A valid JSON array cannot decode into the expected multi-status
				// envelope, so the provider must recover the accepted detach by readback.
				replaceVRFsProxyResponse(resp, http.StatusMultiStatus, []byte(`[]`))
			}
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	pendingModel := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, false)
	deployedModel := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, true)
	detachedModel := vrfsAttachmentModel(fabric, vrfName, switchID, false, "", false, true)
	pending := vrfsConfigForStep(t, &stepCount, configMap, pendingModel)
	deployed := vrfsConfigForStep(t, &stepCount, configMap, deployedModel)
	detached := vrfsConfigForStep(t, &stepCount, configMap, detachedModel)
	checkRecoveredDeploy := resource.ComposeTestCheckFunc(
		func(_ *terraform.State) error {
			countDeployResponses.Store(false)
			attempts := deployResponses.Load()
			if loseDeployResponse.Load() || attempts < 1 || attempts > 3 {
				return fmt.Errorf("ambiguous deployment recovery used %d submissions; expected one to three with the first response lost", attempts)
			}
			return nil
		},
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments."+switchID+".attach_state", "deployed"),
		checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "deployed"),
	)
	checkRecoveredDetach := resource.ComposeTestCheckFunc(
		func(_ *terraform.State) error {
			countDetachResponses.Store(false)
			if loseDetachResponse.Load() || detachResponses.Load() != 1 {
				return fmt.Errorf("malformed detach response recovery sent %d detach writes; expected one", detachResponses.Load())
			}
			return nil
		},
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments.%", "0"),
		checkVRFAttachment(client, fabric, vrfName, switchID, false, "", "notApplicable"),
	)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: pending,
				Check:  checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "pending"),
			},
			{
				PreConfig: func() {
					deployResponses.Store(0)
					countDeployResponses.Store(true)
					loseDeployResponse.Store(true)
				},
				Config: deployed,
				Check:  checkRecoveredDeploy,
			},
			{Config: deployed, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig: func() {
					detachResponses.Store(0)
					countDetachResponses.Store(true)
					loseDetachResponse.Store(true)
				},
				Config: detached,
				Check:  checkRecoveredDetach,
			},
			{Config: detached, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func replaceVRFsProxyResponse(response *http.Response, status int, body []byte) {
	response.Body.Close()
	response.StatusCode = status
	response.Status = fmt.Sprintf("%d %s", status, http.StatusText(status))
	response.Body = io.NopCloser(bytes.NewReader(body))
	response.ContentLength = int64(len(body))
	response.Header.Set("Content-Type", "application/json")
	response.Header.Set("Content-Length", strconv.Itoa(len(body)))
	response.Header.Del("Content-Encoding")
}

func vrfsAcceptanceProxy(t *testing.T, cfg *helper.Config, intercept func(http.ResponseWriter, *http.Request) bool, modify func(*http.Response) error) *httptest.Server {
	t.Helper()
	target, err := url.Parse(cfg.ND.URL)
	if err != nil {
		t.Fatalf("invalid ND test controller URL: %v", err)
	}
	insecure, err := strconv.ParseBool(cfg.ND.Insecure)
	if err != nil {
		t.Fatalf("invalid nd.insecure value: %v", err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: insecure}
	proxy.Transport = transport
	proxy.ModifyResponse = modify
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !intercept(w, req) {
			proxy.ServeHTTP(w, req)
		}
	}))
	t.Cleanup(transport.CloseIdleConnections)
	t.Cleanup(server.Close)
	return server
}

func checkVRFsAttachmentState(vrfName, switchID, freeform string) resource.TestCheckFunc {
	prefix := "vrfs." + vrfName + ".attachments." + switchID
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attachments.%", "1"),
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, prefix+".attached", "true"),
		resource.TestCheckResourceAttrSet(vrfsAttachmentResourceName, prefix+".vlan"),
		resource.TestCheckResourceAttrSet(vrfsAttachmentResourceName, prefix+".attach_state"),
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, prefix+".freeform_config", freeform),
	}
	return resource.ComposeTestCheckFunc(checks...)
}

func checkVRFAttachment(client *nd.Client, fabricName, vrfName, switchID string, expectedAttached bool, freeform, expectedStatus string, expectedRouteLeaking ...bool) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		attachments, err := readVRFAttachmentsForTest(client, fabricName, vrfName, switchID)
		if err != nil {
			return err
		}
		if len(attachments) == 0 && !expectedAttached {
			return nil
		}
		if len(attachments) != 1 {
			return fmt.Errorf("VRF %q attachment check returned %d rows; expected one", vrfName, len(attachments))
		}
		attachment := attachments[0]
		if attachment.VRFName != vrfName || attachment.SwitchID != switchID || attachment.Attach == nil {
			return fmt.Errorf("VRF %q attachment check returned a mismatched identity", vrfName)
		}
		if expectedAttached {
			if !*attachment.Attach || attachment.VLANID == nil || attachment.ExtraConfig != freeform {
				return fmt.Errorf("VRF %q attachment readback did not match configured intent", vrfName)
			}
			if len(expectedRouteLeaking) > 1 {
				return fmt.Errorf("VRF %q attachment check received multiple VPN route-leaking expectations", vrfName)
			}
			if len(expectedRouteLeaking) == 1 && (attachment.InstanceValues.EnableVrfVPNRouteLeaking == nil ||
				*attachment.InstanceValues.EnableVrfVPNRouteLeaking != expectedRouteLeaking[0]) {
				return fmt.Errorf("VRF %q attachment-level VPN route-leaking readback did not match configured intent", vrfName)
			}
			if expectedStatus != "" && attachment.Status != expectedStatus {
				return fmt.Errorf("VRF %q attachment status mismatch: got %q, expected %q", vrfName, attachment.Status, expectedStatus)
			}
			return nil
		}
		if *attachment.Attach || attachment.Status != "notApplicable" {
			return fmt.Errorf("VRF %q detached row did not converge to notApplicable", vrfName)
		}
		return nil
	}
}

func readVRFAttachmentsForTest(client *nd.Client, fabricName, vrfName, switchID string) ([]vrfsAttachmentResponseItem, error) {
	payload, err := json.Marshal(map[string]any{"vrfNames": []string{vrfName}, "switchIds": []string{switchID}})
	if err != nil {
		return nil, fmt.Errorf("VRF attachment check payload failed: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	request := api.NewVrfAPI(client, fabricName).AttachmentQuery(0, 500)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := request.Post(payload, &opts)
	if err != nil {
		return nil, fmt.Errorf("VRF %q attachment check failed: %w", vrfName, err)
	}
	var decoded vrfsAttachmentResponse
	if err := json.Unmarshal([]byte(result.Raw), &decoded); err != nil {
		return nil, fmt.Errorf("VRF %q attachment check returned malformed JSON", vrfName)
	}
	return decoded.Attachments, nil
}

func checkVRFAttachmentVLANMatchesState(client *nd.Client, fabricName, vrfName, selector, switchID string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		if state == nil || state.RootModule() == nil {
			return fmt.Errorf("VRF %q attachment VLAN check received no Terraform state", vrfName)
		}
		resourceState, ok := state.RootModule().Resources[vrfsAttachmentResourceName]
		if !ok || resourceState.Primary == nil {
			return fmt.Errorf("VRF attachment resource was absent from Terraform state")
		}
		attribute := "vrfs." + vrfName + ".attachments." + selector + ".vlan"
		stateVLAN, ok := resourceState.Primary.Attributes[attribute]
		if !ok || stateVLAN == "" {
			return fmt.Errorf("VRF %q attachment VLAN was absent from Terraform state", vrfName)
		}
		attachments, err := readVRFAttachmentsForTest(client, fabricName, vrfName, switchID)
		if err != nil {
			return err
		}
		if len(attachments) != 1 || attachments[0].VLANID == nil {
			return fmt.Errorf("VRF %q attachment did not return exactly one controller-assigned VLAN", vrfName)
		}
		controllerVLAN := strconv.FormatInt(*attachments[0].VLANID, 10)
		if stateVLAN != controllerVLAN {
			return fmt.Errorf("VRF %q attachment VLAN mismatch: Terraform=%s Nexus Dashboard=%s", vrfName, stateVLAN, controllerVLAN)
		}
		return nil
	}
}

func checkVRFRouteTargetState(vrfName, selector string, definitionImport, definitionExport, attachmentImport, attachmentExport []string) []resource.TestCheckFunc {
	definitionPrefix := "vrfs." + vrfName
	attachmentPrefix := definitionPrefix + ".attachments." + selector
	checks := make([]resource.TestCheckFunc, 0, 12)
	for _, target := range []struct {
		path   string
		values []string
	}{
		{definitionPrefix + ".route_target_import", definitionImport},
		{definitionPrefix + ".route_target_export", definitionExport},
		{attachmentPrefix + ".route_target_import", attachmentImport},
		{attachmentPrefix + ".route_target_export", attachmentExport},
	} {
		values := canonicalTestStrings(target.values)
		checks = append(checks, resource.TestCheckResourceAttr(vrfsAttachmentResourceName, target.path+".#", strconv.Itoa(len(values))))
		for _, value := range values {
			checks = append(checks, resource.TestCheckTypeSetElemAttr(vrfsAttachmentResourceName, target.path+".*", value))
		}
	}
	return checks
}

func checkVRFRouteTargets(client *nd.Client, fabricName, vrfName, switchID string, definitionImport, definitionExport, attachmentImport, attachmentExport []string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		definition, err := readVRFDefinitionForTest(client, fabricName, vrfName)
		if err != nil {
			return err
		}
		attachments, err := readVRFAttachmentsForTest(client, fabricName, vrfName, switchID)
		if err != nil {
			return err
		}
		if len(attachments) != 1 {
			return fmt.Errorf("VRF %q route-target check returned %d attachment rows; expected one", vrfName, len(attachments))
		}
		comparisons := []struct {
			name     string
			actual   []string
			expected []string
		}{
			{"definition import", definition.CoreData.RouteTargetImport, definitionImport},
			{"definition export", definition.CoreData.RouteTargetExport, definitionExport},
			{"attachment import", attachments[0].InstanceValues.RouteTargetImport, attachmentImport},
			{"attachment export", attachments[0].InstanceValues.RouteTargetExport, attachmentExport},
		}
		for _, comparison := range comparisons {
			if !slices.Equal(canonicalTestStrings(comparison.actual), canonicalTestStrings(comparison.expected)) {
				return fmt.Errorf("VRF %q %s route targets did not match configured intent", vrfName, comparison.name)
			}
		}
		return nil
	}
}

func canonicalTestStrings(values []string) []string {
	canonical := append([]string(nil), values...)
	sort.Strings(canonical)
	return slices.Compact(canonical)
}

func checkVRFsDefinitionOnlyImportState(fabricName string, names ...string) resource.ImportStateCheckFunc {
	return func(states []*terraform.InstanceState) error {
		if len(states) != 1 {
			return fmt.Errorf("expected one imported VRF state, got %d", len(states))
		}
		sortedNames := append([]string(nil), names...)
		sort.Strings(sortedNames)
		expectedID := fabricName + "/[" + strings.Join(sortedNames, ",") + "]"
		state := states[0]
		if state.ID != expectedID {
			return fmt.Errorf("expected imported VRF id %q, got %q", expectedID, state.ID)
		}
		if state.Attributes["fabric_name"] != fabricName {
			return fmt.Errorf("expected imported fabric_name %q", fabricName)
		}
		if state.Attributes["deploy_all_attachments"] != "false" {
			return fmt.Errorf("expected imported deploy_all_attachments=false")
		}
		if state.Attributes["vrfs.%"] != strconv.Itoa(len(sortedNames)) {
			return fmt.Errorf("expected %d imported VRFs", len(sortedNames))
		}
		for _, name := range sortedNames {
			prefix := "vrfs." + name
			if count := state.Attributes[prefix+".attachments.%"]; count != "" && count != "0" {
				return fmt.Errorf("expected imported VRF %q to have an empty definition-only attachment map", name)
			}
			for attribute := range state.Attributes {
				if strings.HasPrefix(attribute, prefix+".attachments.") && attribute != prefix+".attachments.%" {
					return fmt.Errorf("expected imported VRF %q not to adopt attachment state", name)
				}
			}
			if password := state.Attributes[prefix+".bgp_password"]; password != "" {
				return fmt.Errorf("expected imported VRF %q to omit the BGP password", name)
			}
		}
		return nil
	}
}

func composeVRFsChecks(stateChecks []resource.TestCheckFunc, remoteChecks ...resource.TestCheckFunc) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(append(stateChecks, remoteChecks...)...)
}

func setVRFsAcceptanceEnv(t *testing.T, cfg *helper.Config) {
	t.Helper()
	t.Setenv("TF_VAR_nd_url", cfg.ND.URL)
	t.Setenv("TF_VAR_nd_username", cfg.ND.User)
	t.Setenv("TF_VAR_nd_password", cfg.ND.Password)
	t.Setenv("TF_VAR_nd_insecure", cfg.ND.Insecure)
}

func newVRFsAcceptanceClient(t *testing.T, cfg *helper.Config) *nd.Client {
	t.Helper()
	insecure, err := strconv.ParseBool(cfg.ND.Insecure)
	if err != nil {
		t.Fatalf("invalid nd.insecure value: %v", err)
	}
	client, err := nd.NewClient(
		cfg.ND.URL,
		"/api/v1",
		cfg.ND.User,
		cfg.ND.Password,
		"",
		insecure,
		nd.MaxRetries(0),
		nd.RequestTimeout(30),
	)
	if err != nil {
		t.Fatalf("failed to create VRF acceptance client: %v", err)
	}
	return &client
}

func proposeVRFVLANForTest(t *testing.T, client *nd.Client, fabricName string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Select a free VLAN for a test that explicitly configures vlan_id.
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := client.GetRawJson("/manage/fabrics/"+url.PathEscape(fabricName)+"/proposeVlan?vlanType=vrfVlan", opts.Mods(nil)...)
	if err != nil {
		t.Fatalf("VRF VLAN proposal failed: %v", err)
	}
	var decoded struct {
		VLAN *int64 `json:"proposeVlan"`
	}
	if err := json.Unmarshal(response, &decoded); err != nil || decoded.VLAN == nil || *decoded.VLAN < 2 || *decoded.VLAN > 4094 {
		t.Fatal("Nexus Dashboard returned an invalid VRF VLAN proposal")
	}
	return *decoded.VLAN
}

func requireVRFsSwitchReady(t *testing.T, client *nd.Client, fabricName, switchID string) {
	t.Helper()
	var lastErr error
	if err := utils.PollUntil(context.Background(), 5*time.Second, 2*time.Minute, func(ctx context.Context) (bool, error) {
		lastErr = checkVRFsSwitchReady(ctx, client, fabricName, switchID)
		return lastErr == nil, nil
	}); err != nil {
		t.Fatalf("VRF acceptance readiness did not converge within two minutes: %v", lastErr)
	}
}

func checkVRFsSwitchReady(ctx context.Context, client *nd.Client, fabricName, switchID string) error {
	fabricPath := url.PathEscape(fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	inventory := api.NewInventoryAPI(client, fabricName).SetOperation(api.OpGetAllSwitches).WithFabric(fabricPath)
	body, err := inventory.Get(opts.Mods(nil)...)
	if err != nil {
		return fmt.Errorf("could not read switches: %w", err)
	}
	var switches vrfsSwitchReadinessResponse
	if err := json.Unmarshal(body, &switches); err != nil {
		return fmt.Errorf("switch inventory was malformed")
	}
	matches := make([]int, 0, 1)
	for index := range switches.Switches {
		if switches.Switches[index].SerialNumber == switchID {
			matches = append(matches, index)
		}
	}
	if len(matches) != 1 {
		return fmt.Errorf("switch %q matched %d inventory records; expected exactly one", switchID, len(matches))
	}
	status := switches.Switches[matches[0]].AdditionalData
	if status.DiscoveryStatus == "" || status.DiscoveryStatusDetail == "" || status.ConfigSyncStatus == "" ||
		status.SystemMode == "" || status.DiscoveredSystemMode == "" || status.IntendedSystemMode == "" {
		return fmt.Errorf("switch %q readiness response omitted a required status field", switchID)
	}
	syncReady := status.ConfigSyncStatus == "inSync" || status.ConfigSyncStatus == "pending"
	if !strings.EqualFold(status.DiscoveryStatus, "ok") || !strings.EqualFold(status.DiscoveryStatusDetail, "ok") ||
		!syncReady || status.SystemMode != "normal" ||
		status.DiscoveredSystemMode != "normal" || status.IntendedSystemMode != "normal" {
		return fmt.Errorf(
			"VRF acceptance switch %q is not ready: discovery=%q detail=%q config_sync=%q modes=%q/%q/%q",
			switchID, status.DiscoveryStatus, status.DiscoveryStatusDetail, status.ConfigSyncStatus,
			status.SystemMode, status.DiscoveredSystemMode, status.IntendedSystemMode,
		)
	}

	body, err = client.GetRawJson("/manage/fabrics/"+fabricPath+"/deploymentFreeze", opts.Mods(nil)...)
	if err != nil {
		return fmt.Errorf("could not read deployment freeze: %w", err)
	}
	var freeze vrfsDeploymentFreezeResponse
	if err := json.Unmarshal(body, &freeze); err != nil || freeze.DeploymentFreeze == nil {
		return fmt.Errorf("deployment freeze response was invalid")
	}
	if *freeze.DeploymentFreeze {
		return fmt.Errorf("fabric %q has deployment freeze enabled", fabricName)
	}
	return nil
}

func checkVRFDefinition(client *nd.Client, fabricName, name, description string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		response, err := readVRFDefinitionForTest(client, fabricName, name)
		if err != nil {
			return err
		}
		if response.FabricName != fabricName || response.VRFName != name {
			return fmt.Errorf("VRF %q returned mismatched identity", name)
		}
		if response.VRFID == nil {
			return fmt.Errorf("VRF %q did not return an allocated vrfId", name)
		}
		if response.CoreData.Description != description {
			return fmt.Errorf("VRF %q description mismatch: got %q", name, response.CoreData.Description)
		}
		return nil
	}
}

func checkVRFBGPCredentialState(vrfName, expectedSecret string) resource.TestCheckFunc {
	prefix := "vrfs." + vrfName
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, prefix+".bgp_password_type", "type6"),
		resource.TestCheckResourceAttrWith(vrfsAcceptanceResourceName, prefix+".bgp_password", func(value string) error {
			if value != expectedSecret {
				return fmt.Errorf("VRF BGP password did not match configured sensitive intent")
			}
			return nil
		}),
	)
}

func checkVRFBGPCredential(client *nd.Client, fabricName, name, expectedSecret string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		response, err := readVRFDefinitionForTest(client, fabricName, name)
		if err != nil {
			return err
		}
		if response.FabricData.BGPPasswordType != "type6" {
			return fmt.Errorf("VRF %q did not reflect the configured BGP password type", name)
		}
		if response.FabricData.BGPPassword != expectedSecret {
			return fmt.Errorf("VRF %q did not reflect the configured sensitive BGP password", name)
		}
		return nil
	}
}

func checkVRFDefinitionRouteLeaking(client *nd.Client, fabricName, name string, expected bool) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		response, err := readVRFDefinitionForTest(client, fabricName, name)
		if err != nil {
			return err
		}
		if response.FabricData.EnableVrfVPNRouteLeaking == nil || *response.FabricData.EnableVrfVPNRouteLeaking != expected {
			return fmt.Errorf("VRF %q definition-level VPN route-leaking readback did not match configured intent", name)
		}
		return nil
	}
}

func checkVRFTRMDisabled(client *nd.Client, fabricName, name string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		response, err := readVRFDefinitionForTest(client, fabricName, name)
		if err != nil {
			return err
		}
		if response.FabricData.TRMData.TRM == nil || *response.FabricData.TRMData.TRM ||
			response.FabricData.TRMData.IPv6TRM == nil || *response.FabricData.TRMData.IPv6TRM {
			return fmt.Errorf("VRF %q disabled TRM readback did not reflect both false values", name)
		}
		return nil
	}
}

func checkVRFNoVLAN(client *nd.Client, fabricName, name string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		response, err := readVRFDefinitionForTest(client, fabricName, name)
		if err != nil {
			return err
		}
		if response.FabricData.L3VNIWithoutVLAN == nil || !*response.FabricData.L3VNIWithoutVLAN || response.VLANID != nil {
			return fmt.Errorf("VRF %q no-VLAN readback retained VLAN-backed intent", name)
		}
		return nil
	}
}

func checkVRFVLANBacked(client *nd.Client, fabricName, name string, expectedVLAN int64) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		response, err := readVRFDefinitionForTest(client, fabricName, name)
		if err != nil {
			return err
		}
		if response.FabricData.L3VNIWithoutVLAN == nil || *response.FabricData.L3VNIWithoutVLAN ||
			response.VLANID == nil || *response.VLANID != expectedVLAN {
			return fmt.Errorf("VRF %q VLAN-backed readback did not match configured intent", name)
		}
		return nil
	}
}

func checkVRFsAbsent(client *nd.Client, fabricName string, names ...string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		for _, name := range names {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			request := api.NewVrfAPI(client, fabricName).Definition(name)
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			response, err := request.Get(opts.Mods(nil)...)
			err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), response, err)
			cancel()
			if errors.Is(err, ndapi.ErrNotFound) {
				continue
			}
			if err != nil {
				return fmt.Errorf("VRF %q absence check failed: %w", name, err)
			}
			return fmt.Errorf("VRF %q still exists", name)
		}
		return nil
	}
}

func removeVRFDefinitionsForTest(t *testing.T, client *nd.Client, fabricName string, names ...string) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"vrfNames": names})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	request := api.NewVrfAPI(client, fabricName).Remove()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := request.Post(payload, &opts)
	err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err)
	if err != nil {
		t.Fatalf("remove out-of-band VRF fixture: %v", err)
	}
	if err := checkVRFsAbsent(client, fabricName, names...)(nil); err != nil {
		t.Fatal(err)
	}
}

func externalDetachVRFAttachmentForTest(t *testing.T, client *nd.Client, fabricName, vrfName, switchID string) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"attachments": []map[string]any{{
		"vrfName": vrfName, "switchId": switchID, "attach": false,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := api.NewVrfAPI(client, fabricName).Attachments()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := request.Post(payload, &opts)
	err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err)
	cancel()
	if err != nil {
		t.Fatalf("detach out-of-band VRF attachment fixture: %v", err)
	}

	var lastErr error
	if err := utils.PollUntil(context.Background(), time.Second, 30*time.Second, func(context.Context) (bool, error) {
		attachments, err := readVRFAttachmentsForTest(client, fabricName, vrfName, switchID)
		if err != nil {
			lastErr = err
			return false, nil
		}
		if len(attachments) == 0 {
			return true, nil
		}
		if len(attachments) != 1 || attachments[0].Attach == nil {
			lastErr = fmt.Errorf("VRF %q external detach returned an invalid attachment identity", vrfName)
			return false, nil
		}
		if !*attachments[0].Attach {
			return true, nil
		}
		lastErr = fmt.Errorf("VRF %q attachment remained attached", vrfName)
		return false, nil
	}); err != nil {
		t.Fatalf("out-of-band attachment detach did not become visible: %v", lastErr)
	}
}

func equalOptionalInt64(left, right *int64) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func readVRFDefinitionForTest(client *nd.Client, fabricName, name string) (vrfsDefinitionResponse, error) {
	var decoded vrfsDefinitionResponse
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	request := api.NewVrfAPI(client, fabricName).Definition(name)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := request.Get(opts.Mods(nil)...)
	err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), response, err)
	if err != nil {
		return decoded, fmt.Errorf("VRF %q read check failed: %w", name, err)
	}
	if err := json.Unmarshal(response, &decoded); err != nil {
		return decoded, fmt.Errorf("VRF %q read check returned malformed JSON", name)
	}
	return decoded, nil
}
