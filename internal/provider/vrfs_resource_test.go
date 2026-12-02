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
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/common/utils"
	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/resource_vrfs"
	helper "terraform-provider-nd/internal/provider/testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	nd "github.com/netascode/go-nd"
)

const (
	vrfsAcceptanceResourceName = "nd_vrfs.definition_crud"
	vrfsAttachmentResourceName = "nd_vrfs.attachment_crud"
)

type vrfsPlanCheckFunc func()

func (f vrfsPlanCheckFunc) CheckPlan(context.Context, plancheck.CheckPlanRequest, *plancheck.CheckPlanResponse) {
	f()
}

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
	attachments := make(map[string]resource_vrfs.NDFCAttachListValue)
	if attached {
		attachments[selector] = resource_vrfs.NDFCAttachListValue{FreeformConfig: freeform}
	}
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabricName, deployAll, map[string]resource_vrfs.NDFCVrfsValue{
		vrfName: {
			Deploy:     deployVRF,
			AttachList: attachments,
		},
	})
	return model
}

func vrfsAttachmentOmittedModel(fabricName, vrfName string, deployAll, deployVRF bool) *resource_vrfs.NDFCVrfsModel {
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabricName, deployAll, map[string]resource_vrfs.NDFCVrfsValue{
		vrfName: {Deploy: deployVRF},
	})
	return model
}

func vrfsMultiAttachmentModel(fabricName string, vrfNames []string, selector string, attached bool) *resource_vrfs.NDFCVrfsModel {
	values := make(map[string]resource_vrfs.NDFCVrfsValue, len(vrfNames))
	for _, vrfName := range vrfNames {
		attachments := make(map[string]resource_vrfs.NDFCAttachListValue)
		if attached {
			attachments[selector] = resource_vrfs.NDFCAttachListValue{FreeformConfig: ""}
		}
		values[vrfName] = resource_vrfs.NDFCVrfsValue{AttachList: attachments}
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

func TestAccVrfsResourceShippedExample(t *testing.T) {
	cfg, client, switchID := vrfsLifecycleSetup(t)
	examplePath := filepath.Join("..", "..", "examples", "resources", "nd_vrfs", "resource.tf")
	exampleBytes, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("read shipped nd_vrfs example %q: %v", examplePath, err)
	}
	if !bytes.Contains(exampleBytes, []byte("attach_list = {")) {
		t.Fatal("shipped nd_vrfs example omitted the attachment map")
	}
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_VRF_EXAMPLE_" + suffix
	vrfID := unusedVRFIDForTest(t, client, cfg.ND.Fabric)
	vlanID := proposeVRFVLANForTest(t, client, cfg.ND.Fabric)
	loopbackID := int64(acctest.RandIntRange(200, 1023))
	loopbackIPv4 := fmt.Sprintf("198.18.%d.%d", acctest.RandIntRange(1, 254), acctest.RandIntRange(1, 254))
	replacements := [][2]string{
		{`fabric_name = "DC_FABRIC"`, fmt.Sprintf(`fabric_name = %q`, cfg.ND.Fabric)},
		{`"BLUE" = {`, fmt.Sprintf(`%q = {`, vrfName)},
		{`vrf_id                        = 50001`, fmt.Sprintf(`vrf_id                        = %d`, vrfID)},
		{`vlan_id                       = 2001`, fmt.Sprintf(`vlan_id                       = %d`, vlanID)},
		{`route_target_import           = ["65000:50001"]`, fmt.Sprintf(`route_target_import           = ["65000:%d"]`, vrfID)},
		{`route_target_export           = ["65000:50001"]`, fmt.Sprintf(`route_target_export           = ["65000:%d"]`, vrfID)},
		{`"FDO24520ABC" = {`, fmt.Sprintf(`%q = {`, switchID)},
		{`loopback_id   = 101`, fmt.Sprintf(`loopback_id   = %d`, loopbackID)},
		{`loopback_ipv4 = "10.1.1.1"`, fmt.Sprintf(`loopback_ipv4 = %q`, loopbackIPv4)},
	}
	example := string(exampleBytes)
	for _, replacement := range replacements {
		if count := strings.Count(example, replacement[0]); count != 1 {
			t.Fatalf("shipped nd_vrfs example contained %d copies of %q; expected one", count, replacement[0])
		}
		example = strings.Replace(example, replacement[0], replacement[1], 1)
	}
	var providerConfig *string
	helper.GetTFConfigWithSingleResource(t.Name()+"_provider", map[string]string{
		"UseProviderVariables": "true",
	}, nil, &providerConfig)
	config := example + "\n" + *providerConfig
	resourceName := "nd_vrfs.test_resource_vrfs_1"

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
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "fabric_name", cfg.ND.Fabric),
					resource.TestCheckResourceAttr(resourceName, "vrfs.%", "1"),
					resource.TestCheckResourceAttr(resourceName, "vrfs."+vrfName+".vrf_id", strconv.FormatInt(vrfID, 10)),
					resource.TestCheckResourceAttr(resourceName, "vrfs."+vrfName+".vlan_id", strconv.FormatInt(vlanID, 10)),
					resource.TestCheckResourceAttr(resourceName, "vrfs."+vrfName+".attach_list.%", "1"),
					checkVRFDefinition(client, cfg.ND.Fabric, vrfName, "Application routing domain"),
					checkVRFVLANBacked(client, cfg.ND.Fabric, vrfName, vlanID),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "pending"),
					checkVRFAttachmentLoopbacks(client, cfg.ND.Fabric, vrfName, switchID, loopbackID, loopbackIPv4, ""),
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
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
	if !helper.AddVrfAttachment(&model, firstName, switchID, resource_vrfs.NDFCAttachListValue{}) {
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
	diagnosticLogMask := filepath.Join(t.TempDir(), "%s.log")
	diagnosticLogPath := fmt.Sprintf(diagnosticLogMask, strings.ReplaceAll(t.Name(), "/", "__"))
	t.Setenv("TF_ACC_LOG", "ERROR")
	t.Setenv("TF_LOG", "ERROR")
	t.Setenv("TF_LOG_PATH_MASK", diagnosticLogMask)
	registerVRFSecretLogScan(t, diagnosticLogPath, secret, rotatedSecret)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_BGP_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	const seededDescription = "VRF seeded outside Terraform for concealed import"
	definitionPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric) + "/vrfs/" + url.PathEscape(vrfName)
	var concealCredential atomic.Bool
	var definitionPUTs atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if req.Method == http.MethodPut && req.URL.EscapedPath() == definitionPath {
			definitionPUTs.Add(1)
		}
		return false
	}, func(resp *http.Response) error {
		if !concealCredential.Load() || resp.StatusCode != http.StatusOK || resp.Request.Method != http.MethodGet ||
			resp.Request.URL.EscapedPath() != definitionPath {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			fabricData, _ := definition["fabricData"].(map[string]any)
			if fabricData == nil {
				return errors.New("definition response omitted fabricData")
			}
			fabricData["bgpPassword"] = ""
			fabricData["bgpPasswordKeyType"] = "type6"
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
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
	reconciledModel := bgpModel("Terraform VRF BGP post-import reconcile", secret)
	rotatedModel := bgpModel("Terraform VRF BGP post-import reconcile", rotatedSecret)
	updatedModel := bgpModel("Terraform VRF BGP type6 update", rotatedSecret)
	concealedProbeModel := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Terraform VRF BGP concealed probe"})
	concealedProbeConfig := vrfsConfigForStep(t, &stepCount, configMap, concealedProbeModel)
	reconciledConfig := vrfsConfigForStep(t, &stepCount, configMap, reconciledModel)
	rotatedConfig := vrfsConfigForStep(t, &stepCount, configMap, rotatedModel)
	updatedConfig := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	emptyModel := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{})
	emptyConfig := vrfsConfigForStep(t, &stepCount, configMap, emptyModel)
	firstConfig := vrfsConfigForStep(t, &stepCount, configMap, firstModel)
	for name, rendered := range map[string]string{
		"initial": firstConfig, "reconciled": reconciledConfig, "rotated": rotatedConfig, "updated": updatedConfig,
	} {
		if strings.Contains(rendered, secret) || strings.Contains(rendered, rotatedSecret) {
			t.Fatalf("%s BGP type6 configuration rendered a password instead of the sensitive variable", name)
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			if err := checkVRFsAbsent(client, cfg.ND.Fabric, vrfName)(nil); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
			fabricAPI.FabricName = url.PathEscape(cfg.ND.Fabric)
			body, err := fabricAPI.Get(nd.NoLogPayload)
			if err != nil {
				t.Fatalf("read BGP fixture fabric: %v", err)
			}
			var remote struct {
				Management struct {
					Type string `json:"type"`
				} `json:"management"`
			}
			if err := json.Unmarshal(body, &remote); err != nil || remote.Management.Type == "" {
				t.Fatal("BGP fixture fabric returned no management type")
			}
			payload, err := json.Marshal(map[string]any{"vrfs": []map[string]any{{
				"fabricName": cfg.ND.Fabric, "vrfName": vrfName, "vrfType": remote.Management.Type,
				"coreData": map[string]any{"vrfDescription": seededDescription},
				"fabricData": map[string]any{
					"bgpPassword": secret, "bgpPasswordKeyType": "type6",
				},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			vrfAPI := api.NewVrfAPI(client, cfg.ND.Fabric)
			t.Cleanup(func() {
				if err := checkVRFsAbsent(client, cfg.ND.Fabric, vrfName)(nil); err == nil {
					return
				}
				cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cleanupCancel()
				cleanup, err := json.Marshal(map[string][]string{"vrfNames": {vrfName}})
				if err != nil {
					t.Error(err)
					return
				}
				cleanupOpts := ndapi.APIOptions{DisablePayloadLog: true, Context: cleanupCtx}
				_, cleanupErr := vrfAPI.Remove().Post(cleanup, &cleanupOpts)
				if checkErr := checkVRFsAbsent(client, cfg.ND.Fabric, vrfName)(nil); checkErr != nil {
					t.Error(errors.Join(cleanupErr, checkErr))
				}
			})
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			if _, err := vrfAPI.Definitions().Post(payload, &opts); err != nil {
				t.Fatalf("create BGP import fixture: %v", err)
			}
			if err := checkVRFDefinition(client, cfg.ND.Fabric, vrfName, seededDescription)(nil); err != nil {
				t.Fatal(err)
			}
			if err := checkVRFBGPCredential(client, cfg.ND.Fabric, vrfName, secret)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				PreConfig:          func() { concealCredential.Store(true) },
				Config:             concealedProbeConfig,
				ResourceName:       vrfsAcceptanceResourceName,
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateId:      cfg.ND.Fabric + "/[" + vrfName + "]",
				ImportStateCheck: checkVRFsDefinitionOnlyImportState(
					cfg.ND.Fabric, vrfName,
				),
			},
			{
				Config: concealedProbeConfig,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
					"VRF %q has a concealed BGP credential that cannot be preserved from fresh controller state; configure both bgp_password and bgp_password_type before changing its definition",
					vrfName,
				))),
			},
			{
				PreConfig: func() {
					if count := definitionPUTs.Swap(0); count != 0 {
						t.Fatalf("concealed import probe sent %d definition PUTs", count)
					}
					concealCredential.Store(false)
					t.Setenv("TF_VAR_vrf_bgp_password", secret)
				},
				Config: reconciledConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *reconciledModel, path.Empty()),
					checkVRFBGPCredentialState(vrfName, secret),
					checkVRFBGPCredential(client, cfg.ND.Fabric, vrfName, secret),
				),
			},
			{
				ResourceName:  vrfsAcceptanceResourceName,
				ImportState:   true,
				ImportStateId: cfg.ND.Fabric + "/[" + vrfName + "]",
				ImportStateCheck: checkVRFsDefinitionOnlyImportStateWithCredential(
					cfg.ND.Fabric, vrfName, secret, "type6",
				),
			},
			{
				PreConfig: func() {
					if count := definitionPUTs.Swap(0); count != 1 {
						t.Fatalf("explicit post-import credential reconciliation sent %d definition PUTs; expected one", count)
					}
				},
				Config:             reconciledConfig,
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
			{
				Config: emptyConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *emptyModel, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs.%", "0"),
					checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
				),
			},
			{
				PreConfig: func() { t.Setenv("TF_VAR_vrf_bgp_password", secret) },
				Config:    firstConfig,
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
		},
	})
}

func TestAccVrfsResourcePostCreateCredentialOmissionPreservesState(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the post-create credential acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	credentialName := "TF_ACC_VRF_CRED_CREATE_A_" + suffix
	siblingName := "TF_ACC_VRF_CRED_CREATE_B_" + suffix
	secret := "TfCreate" + acctest.RandStringFromCharSet(20, acctest.CharSetAlphaNum)
	t.Setenv("TF_VAR_vrf_bgp_password", secret)
	diagnosticLogMask := filepath.Join(t.TempDir(), "%s.log")
	diagnosticLogPath := fmt.Sprintf(diagnosticLogMask, strings.ReplaceAll(t.Name(), "/", "__"))
	t.Setenv("TF_ACC_LOG", "WARN")
	t.Setenv("TF_LOG", "WARN")
	t.Setenv("TF_LOG_PATH_MASK", diagnosticLogMask)
	registerVRFSecretLogScan(t, diagnosticLogPath, secret)

	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	credentialPath := createPath + "/" + url.PathEscape(credentialName)
	siblingPath := createPath + "/" + url.PathEscape(siblingName)
	const (
		credentialReadNormal int32 = iota
		credentialReadOmitNext
		credentialReadOmitAll
	)
	var credentialReadMode atomic.Int32
	var omittedReads atomic.Int32
	var countMutations atomic.Bool
	var createRequests atomic.Int32
	var credentialPUTs atomic.Int32
	var siblingPUTs atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if !countMutations.Load() {
			return false
		}
		switch {
		case req.Method == http.MethodPost && req.URL.EscapedPath() == createPath:
			createRequests.Add(1)
		case req.Method == http.MethodPut && req.URL.EscapedPath() == credentialPath:
			credentialPUTs.Add(1)
		case req.Method == http.MethodPut && req.URL.EscapedPath() == siblingPath:
			siblingPUTs.Add(1)
		}
		return false
	}, func(resp *http.Response) error {
		if resp.StatusCode != http.StatusOK || resp.Request.Method != http.MethodGet ||
			resp.Request.URL.EscapedPath() != credentialPath {
			return nil
		}
		mode := credentialReadMode.Load()
		switch mode {
		case credentialReadOmitNext:
			if !credentialReadMode.CompareAndSwap(credentialReadOmitNext, credentialReadNormal) {
				return nil
			}
		case credentialReadOmitAll:
		default:
			return nil
		}
		omittedReads.Add(1)
		return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			fabricData, _ := definition["fabricData"].(map[string]any)
			if fabricData == nil {
				return errors.New("post-create credential response omitted fabricData")
			}
			fabricData["bgpPassword"] = ""
			fabricData["bgpPasswordKeyType"] = ""
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	model := vrfsDefinitionModel(fabric, map[string]string{
		credentialName: "Post-create credential ambiguity",
		siblingName:    "Post-create credential sibling",
	})
	if !helper.UpdateVrf(&model, credentialName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.BgpPassword = secret
		vrf.FabricData.BgpPasswordType = "type6"
	}) {
		t.Fatal("failed to configure post-create BGP credential model")
	}
	omittedModel := vrfsDefinitionModel(fabric, map[string]string{
		credentialName: "Post-create credential omitted update",
		siblingName:    "Post-create credential sibling",
	})
	recoveryModel := vrfsDefinitionModel(fabric, map[string]string{
		credentialName: "Post-create credential explicit recovery",
		siblingName:    "Post-create credential sibling",
	})
	if !helper.UpdateVrf(&recoveryModel, credentialName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.BgpPassword = secret
		vrf.FabricData.BgpPasswordType = "type6"
	}) {
		t.Fatal("failed to configure post-create BGP credential recovery model")
	}
	var stepCount int
	configMap := map[string]string{
		"RscName": "definition_crud", "UseProviderVariables": "true",
	}
	config := vrfsConfigForStep(t, &stepCount, configMap, model)
	omittedConfig := vrfsConfigForStep(t, &stepCount, configMap, omittedModel)
	recoveryConfig := vrfsConfigForStep(t, &stepCount, configMap, recoveryModel)
	if strings.Contains(config, secret) {
		t.Fatal("post-create credential configuration rendered the secret")
	}
	if strings.Contains(omittedConfig, "bgp_password") {
		t.Fatal("post-create omitted-credential configuration rendered a BGP credential field")
	}
	if strings.Contains(recoveryConfig, secret) {
		t.Fatal("post-create credential recovery configuration rendered the secret")
	}
	concealedFailure := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q has a concealed BGP credential that cannot be preserved from fresh controller state; configure both bgp_password and bgp_password_type before changing its definition",
		credentialName,
	)))
	checkConcealedState := func(state *terraform.State) error {
		resourceState := state.RootModule().Resources[vrfsAcceptanceResourceName]
		if resourceState == nil || resourceState.Primary == nil {
			return errors.New("post-create credential warning did not preserve resource state")
		}
		attributes := resourceState.Primary.Attributes
		if attributes["vrfs.%"] != "2" {
			return fmt.Errorf("post-create credential warning preserved %q VRFs; expected two", attributes["vrfs.%"])
		}
		prefix := "vrfs." + credentialName
		if attributes[prefix+".bgp_password"] != "" || attributes[prefix+".bgp_password_type"] != "" {
			return errors.New("post-create credential warning exposed or restored the omitted credential pair")
		}
		return nil
	}
	checkCreateWarning := func() {
		logData, err := os.ReadFile(diagnosticLogPath)
		if err != nil {
			t.Fatalf("read post-create credential warning log: %v", err)
		}
		for _, expected := range []string{
			"VRF BGP credential readback was concealed after create",
			fmt.Sprintf("VRF %q returned neither BGP credential field after an accepted write", credentialName),
		} {
			if !bytes.Contains(logData, []byte(expected)) {
				t.Fatalf("post-create credential warning log omitted %q", expected)
			}
		}
		if bytes.Contains(logData, []byte(secret)) {
			t.Fatal("post-create credential warning exposed the configured password")
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			if err := checkVRFsAbsent(client, fabric, credentialName, siblingName)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, credentialName, siblingName),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					credentialReadMode.Store(credentialReadOmitNext)
					omittedReads.Store(0)
					countMutations.Store(true)
					createRequests.Store(0)
					credentialPUTs.Store(0)
					siblingPUTs.Store(0)
				},
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					checkConcealedState,
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+credentialName+".vrf_description", "Post-create credential ambiguity"),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+siblingName+".vrf_description", "Post-create credential sibling"),
					checkVRFDefinition(client, fabric, credentialName, "Post-create credential ambiguity"),
					checkVRFDefinition(client, fabric, siblingName, "Post-create credential sibling"),
				),
			},
			{
				PreConfig: func() {
					if credentialReadMode.Load() != credentialReadNormal || omittedReads.Load() != 1 {
						t.Fatalf("post-create credential omission was applied %d times; mode=%d", omittedReads.Load(), credentialReadMode.Load())
					}
					if creates, puts, siblings := createRequests.Load(), credentialPUTs.Load(), siblingPUTs.Load(); creates != 1 || puts != 0 || siblings != 0 {
						t.Fatalf("warning create sent create/credential-PUT/sibling-PUT %d/%d/%d; expected 1/0/0", creates, puts, siblings)
					}
					checkCreateWarning()
					createRequests.Store(0)
					credentialPUTs.Store(0)
					siblingPUTs.Store(0)
					omittedReads.Store(0)
					credentialReadMode.Store(credentialReadOmitAll)
				},
				Config:      omittedConfig,
				ExpectError: concealedFailure,
			},
			{
				PreConfig: func() {
					if omittedReads.Load() == 0 {
						t.Fatal("omitted-credential update did not exercise concealed readback")
					}
					if creates, puts, siblings := createRequests.Load(), credentialPUTs.Load(), siblingPUTs.Load(); creates != 0 || puts != 0 || siblings != 0 {
						t.Fatalf("omitted-credential update sent create/credential-PUT/sibling-PUT %d/%d/%d; expected 0/0/0", creates, puts, siblings)
					}
					credentialReadMode.Store(credentialReadNormal)
					omittedReads.Store(0)
				},
				Config: recoveryConfig,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						countMutations.Store(false)
						if createRequests.Load() != 0 {
							return fmt.Errorf("credential recovery recreated %d VRF batches instead of using preserved state", createRequests.Load())
						}
						if credentialPUTs.Load() != 1 || siblingPUTs.Load() != 0 {
							return fmt.Errorf("credential recovery PUT target/sibling counts were %d/%d; expected 1/0", credentialPUTs.Load(), siblingPUTs.Load())
						}
						return nil
					},
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs.%", "2"),
					checkVRFBGPCredentialState(credentialName, secret),
					checkVRFDefinition(client, fabric, credentialName, "Post-create credential explicit recovery"),
					checkVRFDefinition(client, fabric, siblingName, "Post-create credential sibling"),
				),
			},
			{Config: recoveryConfig, PlanOnly: true, ExpectNonEmptyPlan: false},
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

func TestAccVrfsResourceExcludedTRMOnBgw(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the excluded TRM-on-BGW acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	vrfName := "TF_ACC_VRF_TRM_BGW_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	definitionPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric) + "/vrfs/" + url.PathEscape(vrfName)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric) + "/"
	var returnTrue atomic.Bool
	var rejectWindow atomic.Bool
	var rejectedMutations atomic.Int32
	var capturedPUT atomic.Value
	capturedPUT.Store([]byte{})
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		if rejectWindow.Load() && strings.HasPrefix(requestPath, fabricPath) &&
			(req.Method == http.MethodPut || req.Method == http.MethodDelete ||
				(req.Method == http.MethodPost && !strings.HasSuffix(requestPath, "/vrfAttachments/query"))) {
			rejectedMutations.Add(1)
		}
		if req.Method != http.MethodPut || requestPath != definitionPath {
			return false
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return false
		}
		capturedPUT.Store(append([]byte(nil), body...))
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		if resp.StatusCode != http.StatusOK || resp.Request.Method != http.MethodGet ||
			resp.Request.URL.EscapedPath() != definitionPath {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			fabricData, _ := definition["fabricData"].(map[string]any)
			if fabricData == nil {
				return fmt.Errorf("definition response omitted fabricData")
			}
			trmData, _ := fabricData["trmData"].(map[string]any)
			if trmData == nil {
				trmData = make(map[string]any)
				fabricData["trmData"] = trmData
			}
			trmData["trmOnBgw"] = returnTrue.Load()
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	baseModel := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Excluded TRM-on-BGW baseline"})
	updatedModel := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Excluded TRM-on-BGW update"})
	base := vrfsConfigForStep(t, &stepCount, configMap, baseModel)
	updated := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	attribute := "vrfs." + vrfName + ".trm_on_bgw"
	checkPUTOmittedTRMOnBgw := func(_ *terraform.State) error {
		body, _ := capturedPUT.Load().([]byte)
		if len(body) == 0 {
			return fmt.Errorf("definition update did not send a PUT request")
		}
		if bytes.Contains(body, []byte(`"trmOnBgw"`)) {
			return fmt.Errorf("definition update echoed excluded fabricData.trmData.trmOnBgw")
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: base,
				Check: composeVRFsChecks(
					[]resource.TestCheckFunc{
						resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, attribute),
					},
					checkVRFDefinition(client, cfg.ND.Fabric, vrfName, "Excluded TRM-on-BGW baseline"),
				),
			},
			{
				PreConfig: func() { capturedPUT.Store([]byte{}) },
				Config:    updated,
				Check: composeVRFsChecks(
					append(
						VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *updatedModel, path.Empty()),
						resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, attribute),
					),
					checkPUTOmittedTRMOnBgw,
					checkVRFDefinition(client, cfg.ND.Fabric, vrfName, "Excluded TRM-on-BGW update"),
				),
			},
			{
				PreConfig: func() {
					returnTrue.Store(true)
					rejectWindow.Store(true)
					rejectedMutations.Store(0)
				},
				Config:      base,
				ExpectError: regexp.MustCompile(`fabricData\.trmData\.trmOnBgw`),
			},
			{
				PreConfig: func() {
					if count := rejectedMutations.Load(); count != 0 {
						t.Fatalf("excluded TRM-on-BGW read sent %d mutating requests", count)
					}
					returnTrue.Store(false)
					rejectWindow.Store(false)
					capturedPUT.Store([]byte{})
				},
				Config: base,
				Check: composeVRFsChecks(
					append(
						VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *baseModel, path.Empty()),
						resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, attribute),
					),
					checkPUTOmittedTRMOnBgw,
					checkVRFDefinition(client, cfg.ND.Fabric, vrfName, "Excluded TRM-on-BGW baseline"),
				),
			},
			{Config: base, PlanOnly: true, ExpectNonEmptyPlan: false},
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
			vrf.FabricData.EnableVrfVpnRouteLeaking = boolPtr(false)
		}) || !helper.UpdateVrfAttachment(&model, vrfName, switchID, func(attachment *resource_vrfs.NDFCAttachListValue) {
			attachment.InstanceValues.RouteTargetImport = attachmentIn
			attachment.InstanceValues.RouteTargetExport = attachmentOut
			attachment.InstanceValues.EnableVrfVpnRouteLeaking = boolPtr(true)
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
					checkVRFDefinitionRouteLeaking(client, cfg.ND.Fabric, vrfName, false),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "", true),
				),
			},
			{Config: configured, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: cleared,
				Check: composeVRFsChecks(
					append(VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *clearedModel, path.Empty()), clearedStateChecks...),
					checkVRFRouteTargets(client, cfg.ND.Fabric, vrfName, switchID, nil, nil, nil, nil),
					checkVRFDefinitionRouteLeaking(client, cfg.ND.Fabric, vrfName, false),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "", true),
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
	explicitVLAN := proposeVRFVLANForTest(t, client, cfg.ND.Fabric)
	attachmentPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric) + "/vrfAttachments"
	var captureExplicitVLAN atomic.Bool
	var capturedExplicitVLAN atomic.Int64
	var capturedExplicitWrite atomic.Bool
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if !captureExplicitVLAN.Load() || req.Method != http.MethodPost || req.URL.EscapedPath() != attachmentPath {
			return false
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return false
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		var payload struct {
			Attachments []struct {
				VRFName  string `json:"vrfName"`
				SwitchID string `json:"switchId"`
				Attach   bool   `json:"attach"`
				VLANID   *int64 `json:"vlanId"`
			} `json:"attachments"`
		}
		if json.Unmarshal(body, &payload) == nil {
			for _, attachment := range payload.Attachments {
				if attachment.VRFName == vrfName && attachment.SwitchID == switchID && attachment.Attach && attachment.VLANID != nil {
					capturedExplicitVLAN.Store(*attachment.VLANID)
					capturedExplicitWrite.Store(true)
				}
			}
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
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
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, false, "", false, false)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list.%", "0"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, false, "", "notApplicable"),
				),
			},
			{
				PreConfig: func() {
					capturedExplicitVLAN.Store(0)
					capturedExplicitWrite.Store(false)
					captureExplicitVLAN.Store(true)
				},
				Config: func() string {
					model = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchID, true, "", false, false)
					if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
						vrf.VlanId = int64Ptr(explicitVLAN)
						vrf.FabricData.L3vniWithoutVlan = boolPtr(false)
					}) {
						t.Fatal("failed to configure the explicit attachment VLAN model")
					}
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFsAttachmentState(vrfName, switchID, ""),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, true, "", "pending"),
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".vlan_id", strconv.FormatInt(explicitVLAN, 10)),
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list."+switchID+".vlan", strconv.FormatInt(explicitVLAN, 10)),
					func(_ *terraform.State) error {
						captureExplicitVLAN.Store(false)
						if !capturedExplicitWrite.Load() || capturedExplicitVLAN.Load() != explicitVLAN {
							return fmt.Errorf("attachment write VLAN mismatch: captured=%d expected=%d", capturedExplicitVLAN.Load(), explicitVLAN)
						}
						return nil
					},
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
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".deploy", "true"),
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list."+switchID+".attach_state", "deployed"),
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
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list.%", "0"),
					checkVRFAttachment(client, cfg.ND.Fabric, vrfName, switchID, false, "", "notApplicable"),
				),
			},
			{
				Config: func() string {
					model = vrfsAttachmentOmittedModel(cfg.ND.Fabric, vrfName, false, true)
					return vrfsConfigForStep(t, &stepCount, configMap, model)
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list"),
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
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the multi-VRF attachment cleanup acceptance test")
	}
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[0] == "" || cfg.ND.Switches[1] == "" {
		t.Skip("nd.switches must contain the first two switch serials for the multi-VRF attachment cleanup acceptance test")
	}

	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	runPrefix := "TF_ACC_VRF_CLEAN_" + suffix + "_"
	vrfNames := []string{runPrefix + "A", runPrefix + "B"}
	switchID := cfg.ND.Switches[0]
	t.Cleanup(func() {
		sweepVRFsByPrefixForTest(t, client, cfg.ND.Fabric, runPrefix, cfg.ND.Switches[:2])
	})
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := attachmentPath + "/query"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	removePath := fabricPath + "/vrfActions/remove"
	const (
		multiGroupScheduling int32 = iota + 1
		multiGroupCleanup
	)
	var proxyMode atomic.Int32
	var holdFirstGroup atomic.Bool
	var secondGroupSubmittedWhileFirstHeld atomic.Bool
	var cleanupDetachSubmitted atomic.Bool
	var cleanupRemoveSubmitted atomic.Bool
	var scopeMu sync.Mutex
	previewCounts := make(map[string]int)
	deployCounts := make(map[string]int)
	deployTimes := make(map[string][]time.Time)
	// Cleanup must cross a post-submission pending observation and then a real
	// terminal read before the definition remove is allowed through the proxy.
	postDeployPending := make(map[string]bool)
	postDeployTerminal := make(map[string]bool)
	forcedSiblingTerminalQueries := 0
	firstSubmissionOrder := make([]string, 0, len(vrfNames))
	scopeErrors := make([]string, 0)
	type cleanupQueryContextKey struct{}
	queryContextKey := cleanupQueryContextKey{}
	resetScopeObservations := func() {
		scopeMu.Lock()
		defer scopeMu.Unlock()
		clear(previewCounts)
		clear(deployCounts)
		clear(deployTimes)
		clear(postDeployPending)
		clear(postDeployTerminal)
		forcedSiblingTerminalQueries = 0
		firstSubmissionOrder = firstSubmissionOrder[:0]
		scopeErrors = scopeErrors[:0]
	}
	readBody := func(req *http.Request, target any) error {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return err
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return json.Unmarshal(body, target)
	}
	readQueryVRF := func(req *http.Request) string {
		var payload struct {
			VRFNames []string `json:"vrfNames"`
		}
		if err := readBody(req, &payload); err != nil || len(payload.VRFNames) != 1 {
			return ""
		}
		return payload.VRFNames[0]
	}
	recordDeploymentScope := func(req *http.Request) string {
		var payload struct {
			VRFNames  []string `json:"vrfNames"`
			SwitchIDs []string `json:"switchIds"`
		}
		err := readBody(req, &payload)
		name := ""
		if len(payload.VRFNames) == 1 {
			name = payload.VRFNames[0]
		}
		scopeMu.Lock()
		defer scopeMu.Unlock()
		if err != nil || !slices.Contains(vrfNames, name) || len(payload.SwitchIDs) != 1 || payload.SwitchIDs[0] != switchID {
			scopeErrors = append(scopeErrors, fmt.Sprintf("%s received non-exact scope: vrfs=%v switches=%v error=%v", req.URL.EscapedPath(), payload.VRFNames, payload.SwitchIDs, err))
		}
		counts := previewCounts
		if req.URL.EscapedPath() == deployPath {
			counts = deployCounts
		}
		if req.URL.EscapedPath() == deployPath && counts[name] == 0 {
			firstSubmissionOrder = append(firstSubmissionOrder, name)
		}
		if req.URL.EscapedPath() == deployPath {
			deployTimes[name] = append(deployTimes[name], time.Now())
		}
		counts[name]++
		if req.URL.EscapedPath() == deployPath && proxyMode.Load() == multiGroupScheduling {
			if name == vrfNames[1] && holdFirstGroup.Load() {
				secondGroupSubmittedWhileFirstHeld.Store(true)
			}
			if name == vrfNames[0] && deployCounts[vrfNames[0]] >= 2 {
				holdFirstGroup.Store(false)
			}
		}
		return name
	}
	queryResponse := func(w http.ResponseWriter, vrfName string, attached bool, status string) {
		writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
			"attachments": []map[string]any{{
				"vrfName": vrfName, "switchId": switchID, "attach": attached,
				"status": status, "extraConfig": "", "instanceValues": map[string]any{},
			}},
			"meta": map[string]any{"counts": map[string]int{"remaining": 0, "total": 1}},
		})
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if req.Method != http.MethodPost {
			return false
		}
		requestPath := req.URL.EscapedPath()
		if requestPath == queryPath {
			vrfName := readQueryVRF(req)
			if proxyMode.Load() == multiGroupScheduling && vrfName == vrfNames[0] &&
				holdFirstGroup.Load() {
				scopeMu.Lock()
				submitted := deployCounts[vrfName] != 0
				scopeMu.Unlock()
				if submitted {
					queryResponse(w, vrfName, true, "pending")
					return true
				}
			}
			if proxyMode.Load() == multiGroupScheduling && vrfName == vrfNames[1] {
				scopeMu.Lock()
				forceTerminal := deployCounts[vrfName] != 0
				if forceTerminal {
					forcedSiblingTerminalQueries++
				}
				scopeMu.Unlock()
				if forceTerminal {
					queryResponse(w, vrfName, true, "deployed")
					return true
				}
			}
			if proxyMode.Load() == multiGroupCleanup && cleanupDetachSubmitted.Load() &&
				slices.Contains(vrfNames, vrfName) {
				scopeMu.Lock()
				submitted := deployCounts[vrfName] != 0
				forcePendingAfterDeploy := submitted && !postDeployPending[vrfName]
				if forcePendingAfterDeploy {
					postDeployPending[vrfName] = true
				}
				scopeMu.Unlock()
				if !submitted || forcePendingAfterDeploy {
					queryResponse(w, vrfName, false, "pending")
					return true
				}
				*req = *req.WithContext(context.WithValue(req.Context(), queryContextKey, vrfName))
			}
			return false
		}
		if requestPath == attachmentPath && proxyMode.Load() == multiGroupCleanup {
			var payload struct {
				Attachments []struct {
					Attach bool `json:"attach"`
				} `json:"attachments"`
			}
			if err := readBody(req, &payload); err == nil && len(payload.Attachments) == len(vrfNames) {
				allDetached := true
				for _, attachment := range payload.Attachments {
					allDetached = allDetached && !attachment.Attach
				}
				cleanupDetachSubmitted.Store(allDetached)
			}
			return false
		}
		if requestPath == removePath && proxyMode.Load() == multiGroupCleanup {
			scopeMu.Lock()
			allowRemove := true
			if !cleanupDetachSubmitted.Load() {
				scopeErrors = append(scopeErrors, "definition remove was sent before both detach rows were accepted")
				allowRemove = false
			}
			for _, vrfName := range vrfNames {
				if deployCounts[vrfName] == 0 || !postDeployPending[vrfName] || !postDeployTerminal[vrfName] {
					scopeErrors = append(scopeErrors, fmt.Sprintf("definition remove preceded terminal cleanup observation for %q", vrfName))
					allowRemove = false
				}
			}
			if allowRemove {
				cleanupRemoveSubmitted.Store(true)
			}
			scopeMu.Unlock()
			if !allowRemove {
				http.Error(w, "cleanup definitions are not terminal", http.StatusConflict)
				return true
			}
			return false
		}
		if requestPath != previewPath && requestPath != deployPath {
			return false
		}
		recordDeploymentScope(req)
		return false
	}, func(resp *http.Response) error {
		if proxyMode.Load() != multiGroupCleanup || resp.StatusCode != http.StatusOK ||
			resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != queryPath {
			return nil
		}
		vrfName, _ := resp.Request.Context().Value(queryContextKey).(string)
		if !slices.Contains(vrfNames, vrfName) {
			return nil
		}
		originalBody := resp.Body
		body, err := io.ReadAll(originalBody)
		if err != nil {
			_ = originalBody.Close()
			return err
		}
		if err := originalBody.Close(); err != nil {
			return err
		}
		resp.Body = io.NopCloser(bytes.NewReader(body))
		var envelope vrfsAttachmentResponse
		if err := json.Unmarshal(body, &envelope); err != nil {
			return err
		}
		terminal := true
		for _, attachment := range envelope.Attachments {
			if attachment.VRFName != vrfName || attachment.SwitchID != switchID {
				continue
			}
			if attachment.Attach == nil || *attachment.Attach || attachment.Status != "notApplicable" {
				terminal = false
			}
		}
		if terminal {
			scopeMu.Lock()
			if postDeployPending[vrfName] && deployCounts[vrfName] != 0 {
				postDeployTerminal[vrfName] = true
			}
			scopeMu.Unlock()
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	attachedModel := vrfsMultiAttachmentModel(cfg.ND.Fabric, vrfNames, switchID, true)
	var emptyModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&emptyModel, cfg.ND.Fabric, true, map[string]resource_vrfs.NDFCVrfsValue{})
	attached := vrfsConfigForStep(t, &stepCount, configMap, attachedModel)
	empty := vrfsConfigForStep(t, &stepCount, configMap, emptyModel)
	checkScheduling := func(_ *terraform.State) error {
		scopeMu.Lock()
		defer scopeMu.Unlock()
		if len(scopeErrors) != 0 {
			return errors.New(strings.Join(scopeErrors, "; "))
		}
		if secondGroupSubmittedWhileFirstHeld.Load() {
			return errors.New("overlapping VRF group was submitted before the earlier same-switch group converged")
		}
		if !slices.Equal(firstSubmissionOrder, vrfNames) {
			return fmt.Errorf("VRF groups were not admitted in deterministic order: got=%v want=%v", firstSubmissionOrder, vrfNames)
		}
		if previewCounts[vrfNames[0]] < 2 || deployCounts[vrfNames[0]] < 2 {
			return fmt.Errorf("stalled VRF group did not retry locally: previews=%d deploys=%d", previewCounts[vrfNames[0]], deployCounts[vrfNames[0]])
		}
		if attempts := deployTimes[vrfNames[0]]; len(attempts) < 2 || attempts[1].Sub(attempts[0]) < 49*time.Second {
			return fmt.Errorf("stalled VRF group retried before the 49-second no-progress boundary: %v", attempts)
		}
		if previewCounts[vrfNames[1]] != 1 || deployCounts[vrfNames[1]] != 1 {
			return fmt.Errorf("converged sibling VRF was resubmitted: previews=%d deploys=%d", previewCounts[vrfNames[1]], deployCounts[vrfNames[1]])
		}
		if forcedSiblingTerminalQueries == 0 {
			return errors.New("converged sibling VRF never reached the submitted terminal phase")
		}
		return nil
	}
	checkCleanupSubmissions := func(_ *terraform.State) error {
		scopeMu.Lock()
		defer scopeMu.Unlock()
		if len(scopeErrors) != 0 {
			return errors.New(strings.Join(scopeErrors, "; "))
		}
		for _, vrfName := range vrfNames {
			if previewCounts[vrfName] == 0 || deployCounts[vrfName] == 0 {
				return fmt.Errorf("cleanup omitted VRF %q: previews=%d deploys=%d", vrfName, previewCounts[vrfName], deployCounts[vrfName])
			}
			if !postDeployPending[vrfName] {
				return fmt.Errorf("cleanup did not observe forced post-deploy pending state for %q", vrfName)
			}
			if !postDeployTerminal[vrfName] {
				return fmt.Errorf("cleanup did not observe terminal detached state for %q", vrfName)
			}
		}
		if !cleanupRemoveSubmitted.Load() {
			return errors.New("cleanup did not remove definitions after attachment convergence")
		}
		proxyMode.Store(0)
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfNames...),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					resetScopeObservations()
					holdFirstGroup.Store(true)
					secondGroupSubmittedWhileFirstHeld.Store(false)
					proxyMode.Store(multiGroupScheduling)
				},
				Config: attached,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *attachedModel, path.Empty()),
					checkScheduling,
					checkVRFAttachment(client, cfg.ND.Fabric, vrfNames[0], switchID, true, "", "deployed"),
				),
			},
			{
				PreConfig: func() {
					// Stop the synthetic scheduling responses and prove that both exact
					// controller rows really reached the prior deploy's terminal state
					// before cleanup begins.
					proxyMode.Store(0)
					requireVRFAttachmentsTerminalForTest(t, client, cfg.ND.Fabric, vrfNames, switchID, true, "deployed")
					resetScopeObservations()
					cleanupDetachSubmitted.Store(false)
					cleanupRemoveSubmitted.Store(false)
					proxyMode.Store(multiGroupCleanup)
				},
				Config: empty,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *emptyModel, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs.%", "0"),
					checkCleanupSubmissions,
					checkVRFsAbsent(client, cfg.ND.Fabric, vrfNames...),
				),
			},
			{
				Config:             empty,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceSameFabricWorkflowReservation(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the same-fabric workflow reservation acceptance test")
	}
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[0] == "" || cfg.ND.Switches[1] == "" {
		t.Skip("nd.switches must contain the first two switch serials for the same-fabric workflow reservation acceptance test")
	}

	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	runPrefix := "TF_ACC_VRF_CLEAN_" + suffix + "_"
	vrfNames := []string{runPrefix + "A", runPrefix + "B"}
	switchByVRF := map[string]string{
		vrfNames[0]: cfg.ND.Switches[0],
		vrfNames[1]: cfg.ND.Switches[1],
	}
	t.Cleanup(func() {
		sweepVRFsByPrefixForTest(t, client, cfg.ND.Fabric, runPrefix, cfg.ND.Switches[:2])
	})

	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := fabricPath + "/vrfAttachments/query"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	var proxyEnabled atomic.Bool
	proxyEnabled.Store(true)
	var observationMu sync.Mutex
	workflowOwner := ""
	ownerTerminal := false
	ownerTerminalAt := time.Time{}
	ownerPendingObservations := 0
	secondWorkflowStartedEarly := false
	scopeErrors := make([]string, 0)
	previewCounts := make(map[string]int)
	deployCounts := make(map[string]int)
	attachmentWriteAt := make(map[string]time.Time)
	firstPreviewAt := make(map[string]time.Time)

	readBody := func(req *http.Request, target any) error {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return err
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return json.Unmarshal(body, target)
	}
	readQueryScope := func(req *http.Request) (string, string, error) {
		var payload struct {
			VRFNames  []string `json:"vrfNames"`
			SwitchIDs []string `json:"switchIds"`
		}
		if err := readBody(req, &payload); err != nil {
			return "", "", err
		}
		if len(payload.VRFNames) != 1 || len(payload.SwitchIDs) > 1 {
			return "", "", fmt.Errorf("expected one VRF and at most one switch, got vrfs=%v switches=%v", payload.VRFNames, payload.SwitchIDs)
		}
		switchID := ""
		if len(payload.SwitchIDs) == 1 {
			switchID = payload.SwitchIDs[0]
		}
		return payload.VRFNames[0], switchID, nil
	}
	writeQueryResponse := func(w http.ResponseWriter, vrfName, switchID, status string) {
		writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
			"attachments": []map[string]any{{
				"vrfName": vrfName, "switchId": switchID, "attach": true,
				"status": status, "extraConfig": "", "instanceValues": map[string]any{},
			}},
			"meta": map[string]any{"counts": map[string]int{"remaining": 0, "total": 1}},
		})
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if !proxyEnabled.Load() || req.Method != http.MethodPost {
			return false
		}
		requestPath := req.URL.EscapedPath()
		if requestPath == attachmentPath {
			var payload struct {
				Attachments []struct {
					VRFName string `json:"vrfName"`
					Attach  *bool  `json:"attach"`
				} `json:"attachments"`
			}
			err := readBody(req, &payload)
			if err == nil {
				for _, attachment := range payload.Attachments {
					if attachment.Attach != nil && !*attachment.Attach {
						// A failed step can trigger automatic Terraform destroy before
						// the next PreConfig. Stop synthesis before forwarding its first
						// detach so cleanup observes only real controller rows.
						proxyEnabled.Store(false)
						return false
					}
				}
			}
			if err != nil || len(payload.Attachments) != 1 || payload.Attachments[0].Attach == nil || !*payload.Attachments[0].Attach {
				observationMu.Lock()
				scopeErrors = append(scopeErrors, fmt.Sprintf("attachment write had invalid scope: count=%d error=%v", len(payload.Attachments), err))
				observationMu.Unlock()
				return false
			}
			observationMu.Lock()
			attachmentWriteAt[payload.Attachments[0].VRFName] = time.Now()
			observationMu.Unlock()
			return false
		}
		if requestPath == queryPath {
			vrfName, switchID, err := readQueryScope(req)
			if err != nil {
				observationMu.Lock()
				scopeErrors = append(scopeErrors, "attachment query: "+err.Error())
				observationMu.Unlock()
				return false
			}
			observationMu.Lock()
			expectedSwitch, tracked := switchByVRF[vrfName]
			if tracked && switchID != "" && expectedSwitch != switchID {
				scopeErrors = append(scopeErrors, fmt.Sprintf("attachment query for %q used switch %q, expected %q", vrfName, switchID, expectedSwitch))
			}
			if switchID == "" {
				switchID = expectedSwitch
			}
			isOwner := vrfName == workflowOwner && workflowOwner != ""
			ownerSubmitted := deployCounts[vrfName] != 0
			otherSubmitted := deployCounts[vrfName] != 0 && vrfName != workflowOwner
			if isOwner && ownerSubmitted {
				ownerPendingObservations++
				status := "pending"
				if ownerPendingObservations >= 3 {
					status = "deployed"
					if !ownerTerminal {
						ownerTerminal = true
						ownerTerminalAt = time.Now()
					}
				}
				observationMu.Unlock()
				writeQueryResponse(w, vrfName, switchID, status)
				return true
			}
			observationMu.Unlock()
			if otherSubmitted {
				writeQueryResponse(w, vrfName, switchID, "deployed")
				return true
			}
			return false
		}
		if requestPath != previewPath && requestPath != deployPath {
			return false
		}
		vrfName, switchID, err := readQueryScope(req)
		observationMu.Lock()
		defer observationMu.Unlock()
		if err != nil {
			scopeErrors = append(scopeErrors, filepath.Base(requestPath)+": "+err.Error())
			return false
		}
		expectedSwitch, tracked := switchByVRF[vrfName]
		if !tracked || switchID == "" || expectedSwitch != switchID {
			scopeErrors = append(scopeErrors, fmt.Sprintf("%s received non-exact scope vrf=%q switch=%q", filepath.Base(requestPath), vrfName, switchID))
		}
		if workflowOwner == "" {
			workflowOwner = vrfName
		}
		if vrfName != workflowOwner && !ownerTerminal {
			secondWorkflowStartedEarly = true
		}
		if requestPath == previewPath {
			previewCounts[vrfName]++
			if firstPreviewAt[vrfName].IsZero() {
				firstPreviewAt[vrfName] = time.Now()
			}
		} else {
			deployCounts[vrfName]++
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	models := make([]*resource_vrfs.NDFCVrfsModel, len(vrfNames))
	emptyModels := make([]*resource_vrfs.NDFCVrfsModel, len(vrfNames))
	for index, vrfName := range vrfNames {
		models[index] = vrfsAttachmentModel(cfg.ND.Fabric, vrfName, switchByVRF[vrfName], true, "", false, true)
		helper.GenerateVrfsObject(&emptyModels[index], cfg.ND.Fabric, false, map[string]resource_vrfs.NDFCVrfsValue{})
	}
	render := func(stepName string, first, second *resource_vrfs.NDFCVrfsModel) string {
		tfConfig := new(string)
		helper.GetTFConfigWithSingleResource(stepName, map[string]string{
			"RscName": "workflow_reservation_a,workflow_reservation_b", "UseProviderVariables": "true",
		}, []interface{}{first, second}, &tfConfig)
		return *tfConfig
	}
	configured := render(t.Name()+"_configured", models[0], models[1])
	empty := render(t.Name()+"_empty", emptyModels[0], emptyModels[1])
	checkReservation := func(_ *terraform.State) error {
		// Disable synthesis before any assertion can fail. A later automatic
		// destroy must always observe and clean the real controller rows.
		proxyEnabled.Store(false)
		observationMu.Lock()
		defer observationMu.Unlock()
		if len(scopeErrors) != 0 {
			return errors.New(strings.Join(scopeErrors, "; "))
		}
		if workflowOwner == "" {
			return errors.New("no attachment workflow acquired the fabric reservation")
		}
		if secondWorkflowStartedEarly {
			return errors.New("the second same-fabric resource submitted convergence work before the first workflow reached terminal state")
		}
		if ownerPendingObservations < 3 || !ownerTerminal {
			return fmt.Errorf("the first workflow did not cross the synthetic nonconverged barrier: observations=%d terminal=%t", ownerPendingObservations, ownerTerminal)
		}
		for _, vrfName := range vrfNames {
			if previewCounts[vrfName] != 1 || deployCounts[vrfName] != 1 {
				return fmt.Errorf("VRF %q convergence submissions were previews=%d deploys=%d; expected one each", vrfName, previewCounts[vrfName], deployCounts[vrfName])
			}
		}
		otherName := vrfNames[0]
		if otherName == workflowOwner {
			otherName = vrfNames[1]
		}
		if firstPreviewAt[otherName].Before(ownerTerminalAt) {
			return fmt.Errorf("the second workflow preview preceded the first workflow terminal observation: second=%v terminal=%v", firstPreviewAt[otherName], ownerTerminalAt)
		}
		if attachmentWriteAt[otherName].IsZero() || attachmentWriteAt[otherName].After(ownerTerminalAt) {
			return fmt.Errorf("the second resource did not reach its attachment write while the first workflow was held: attachment=%v terminal=%v", attachmentWriteAt[otherName], ownerTerminalAt)
		}
		return nil
	}
	configuredChecks := []resource.TestCheckFunc{checkReservation}
	configuredChecks = append(configuredChecks,
		VrfsModelHelperStateCheck("nd_vrfs.workflow_reservation_a", *models[0], path.Empty())...,
	)
	configuredChecks = append(configuredChecks,
		VrfsModelHelperStateCheck("nd_vrfs.workflow_reservation_b", *models[1], path.Empty())...,
	)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, cfg.ND.Fabric, cfg.ND.Switches[0])
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, vrfNames...),
		Steps: []resource.TestStep{
			{
				Config: configured,
				Check:  resource.ComposeTestCheckFunc(configuredChecks...),
			},
			{
				PreConfig: func() {
					proxyEnabled.Store(false)
					for _, vrfName := range vrfNames {
						requireVRFAttachmentsTerminalForTest(t, client, cfg.ND.Fabric, []string{vrfName}, switchByVRF[vrfName], true, "deployed")
					}
				},
				Config: empty,
				Check:  checkVRFsAbsent(client, cfg.ND.Fabric, vrfNames...),
			},
			{
				Config:             empty,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceInventoryDriftCleanup(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF inventory-drift acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF inventory-drift acceptance test")
	}
	if len(cfg.ND.SwitchIP) == 0 || cfg.ND.SwitchIP[0] == "" {
		t.Skip("nd.switch_ip must contain the management IP paired with nd.switches[0] for the VRF inventory-drift acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	switchID := cfg.ND.Switches[0]
	switchIP := cfg.ND.SwitchIP[0]
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	removed := "TF_ACC_VRF_DRIFT_DROP_" + suffix
	retained := "TF_ACC_VRF_DRIFT_KEEP_" + suffix
	unknown := "TF_ACC_VRF_DRIFT_NEW_" + suffix
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	inventoryPath := fabricPath + "/switches"
	attachmentPath := fabricPath + "/vrfAttachments"
	const (
		inventoryCurrent int32 = iota
		inventoryChanged
	)
	var inventoryMode atomic.Int32
	var driftInventoryReads atomic.Int32
	var rejectUnknownWindow atomic.Bool
	var unknownMutations atomic.Int32
	var removedDetaches atomic.Int32
	var retainedDetaches atomic.Int32
	var unexpectedDetachIDs atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		mode := inventoryMode.Load()
		if req.Method == http.MethodGet && requestPath == inventoryPath && mode != inventoryCurrent {
			driftInventoryReads.Add(1)
			switches := []any{}
			if mode == inventoryChanged {
				switches = append(switches, map[string]any{
					"serialNumber": switchID,
					"ip":           "198.51.100.250",
				})
			}
			writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"switches": switches})
			return true
		}
		mutating := strings.HasPrefix(requestPath, fabricPath+"/") &&
			(req.Method == http.MethodPut || req.Method == http.MethodDelete ||
				(req.Method == http.MethodPost && !strings.HasSuffix(requestPath, "/vrfAttachments/query")))
		if rejectUnknownWindow.Load() && mutating {
			unknownMutations.Add(1)
		}
		if req.Method != http.MethodPost || requestPath != attachmentPath {
			return false
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return false
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		var payload struct {
			Attachments []struct {
				VRFName  string `json:"vrfName"`
				SwitchID string `json:"switchId"`
				Attach   *bool  `json:"attach"`
			} `json:"attachments"`
		}
		if json.Unmarshal(body, &payload) != nil {
			return false
		}
		for _, attachment := range payload.Attachments {
			if attachment.Attach == nil || *attachment.Attach {
				continue
			}
			if attachment.SwitchID != switchID {
				unexpectedDetachIDs.Add(1)
				continue
			}
			switch attachment.VRFName {
			case removed:
				removedDetaches.Add(1)
			case retained:
				retainedDetaches.Add(1)
			default:
				unexpectedDetachIDs.Add(1)
			}
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	removedValue := vrfsLifecycleValue("Inventory drift removed", switchIP, "! removed through canonical serial", false)
	retainedValue := vrfsLifecycleValue("Inventory drift retained", switchIP, "! retained through canonical serial", false)
	var initialModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&initialModel, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		removed:  removedValue,
		retained: retainedValue,
	})
	removedValue.AttachList = map[string]resource_vrfs.NDFCAttachListValue{}
	var updatedModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&updatedModel, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		removed:  removedValue,
		retained: retainedValue,
	})
	var unknownModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&unknownModel, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		removed:  removedValue,
		retained: retainedValue,
		unknown:  vrfsLifecycleValue("Inventory drift unknown selector", "192.0.2.250", "", false),
	})
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	initial := vrfsConfigForStep(t, &stepCount, configMap, initialModel)
	updated := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	withUnknown := vrfsConfigForStep(t, &stepCount, configMap, unknownModel)
	assertNoInventoryRead := func(stage string) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			if count := driftInventoryReads.Load(); count != 0 {
				return fmt.Errorf("%s read drifted switch inventory %d times", stage, count)
			}
			return nil
		}
	}
	checkDestroy := func(state *terraform.State) error {
		if err := checkVRFsAbsent(client, fabric, removed, retained)(state); err != nil {
			return err
		}
		if count := removedDetaches.Load(); count != 1 {
			return fmt.Errorf("inventory-drift update sent %d canonical detaches for %q; expected one", count, removed)
		}
		if count := retainedDetaches.Load(); count != 1 {
			return fmt.Errorf("inventory-drift Delete sent %d canonical detaches for %q; expected one", count, retained)
		}
		if count := unexpectedDetachIDs.Load(); count != 0 {
			return fmt.Errorf("inventory-drift cleanup sent %d detach rows without the original canonical serial", count)
		}
		if count := driftInventoryReads.Load(); count != 0 {
			return fmt.Errorf("inventory-drift Delete read changed switch inventory %d times instead of using stored canonical identities", count)
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: initial,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *initialModel, path.Empty()),
					checkVRFsAttachmentState(removed, switchIP, "! removed through canonical serial"),
					checkVRFsAttachmentState(retained, switchIP, "! retained through canonical serial"),
					checkVRFAttachment(client, fabric, removed, switchID, true, "! removed through canonical serial", "pending"),
					checkVRFAttachment(client, fabric, retained, switchID, true, "! retained through canonical serial", "pending"),
				),
			},
			{
				PreConfig: func() {
					inventoryMode.Store(inventoryChanged)
					manage.GetSwitchDBInstance().ClearFabric(fabric)
					driftInventoryReads.Store(0)
				},
				Config: updated,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *updatedModel, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+removed+".attach_list.%", "0"),
					checkVRFsAttachmentState(retained, switchIP, "! retained through canonical serial"),
					checkVRFAttachment(client, fabric, removed, switchID, false, "", "notApplicable"),
					checkVRFAttachment(client, fabric, retained, switchID, true, "! retained through canonical serial", "pending"),
					assertNoInventoryRead("VRF update detach"),
				),
			},
			{
				PreConfig: func() {
					manage.GetSwitchDBInstance().ClearFabric(fabric)
					driftInventoryReads.Store(0)
					unknownMutations.Store(0)
					rejectUnknownWindow.Store(true)
				},
				Config:      withUnknown,
				ExpectError: regexp.MustCompile(`attachment selector "192\.0\.2\.250" does not\s+identify a switch`),
			},
			{
				PreConfig: func() {
					if reads := driftInventoryReads.Load(); reads == 0 {
						t.Fatal("new attachment selector did not consult current switch inventory")
					}
					if count := unknownMutations.Load(); count != 0 {
						t.Fatalf("unknown attachment selector sent %d mutating requests", count)
					}
					rejectUnknownWindow.Store(false)
					manage.GetSwitchDBInstance().ClearFabric(fabric)
					driftInventoryReads.Store(0)
				},
				Config: updated,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *updatedModel, path.Empty()),
					assertNoInventoryRead("VRF recovery"),
					checkVRFAttachment(client, fabric, retained, switchID, true, "! retained through canonical serial", "pending"),
				),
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
	definitionPrefix := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric) + "/vrfs/"
	var countSelectiveUpdate atomic.Bool
	var putMu sync.Mutex
	putCounts := make(map[string]int)
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if countSelectiveUpdate.Load() && req.Method == http.MethodPut && strings.HasPrefix(req.URL.EscapedPath(), definitionPrefix) {
			name, err := url.PathUnescape(strings.TrimPrefix(req.URL.EscapedPath(), definitionPrefix))
			if err == nil {
				putMu.Lock()
				putCounts[name]++
				putMu.Unlock()
			}
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	checkSelectiveUpdate := func(_ *terraform.State) error {
		countSelectiveUpdate.Store(false)
		putMu.Lock()
		defer putMu.Unlock()
		for _, name := range ten {
			want := 0
			if name == editName || name == fieldName {
				want = 1
			}
			if putCounts[name] != want {
				return fmt.Errorf("selective bulk update sent %d PUTs for %q; expected %d", putCounts[name], name, want)
			}
		}
		if len(putCounts) != 2 {
			return fmt.Errorf("selective bulk update touched unexpected VRFs: %v", putCounts)
		}
		return nil
	}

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
			{
				PreConfig: func() {
					putMu.Lock()
					clear(putCounts)
					putMu.Unlock()
					countSelectiveUpdate.Store(true)
				},
				Config: updatedConfig,
				Check: resource.ComposeTestCheckFunc(
					checkVRFsLegacyParity(client, cfg.ND.Fabric, ten, fieldName, editName, "Terraform accepted edit", &beforeImmutable),
					checkSelectiveUpdate,
				),
			},
			{Config: updatedConfig, PlanOnly: true, ExpectNonEmptyPlan: false},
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
	prefix := "vrfs." + vrf + ".attach_list." + selector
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
	sibling := "! First line on the second switch\n! Management-IP attachment baseline"
	updatedSibling := "! Updated through the management-IP selector\n! Canonical serial remains unchanged"
	loopID, loopIPv4, loopIPv6 := int64(1001), "192.0.2.10", "2001:db8::68"
	cases := []struct {
		freeform     string
		secondConfig string
		removeSecond bool
		loopback     bool
	}{
		{secondConfig: sibling},
		{freeform: "! Terraform first freeform line\n! Terraform second freeform line", secondConfig: sibling},
		{freeform: "! Terraform updated first line\n! Terraform updated second line", secondConfig: updatedSibling},
		{secondConfig: updatedSibling}, // explicit empty string clears the preceding multiline value
		{removeSecond: true},
		{secondConfig: updatedSibling}, // reattach the second switch using the same management-IP selector
		{secondConfig: updatedSibling, loopback: true},
	}
	steps := make([]resource.TestStep, 0, len(cases)+1)
	var lastConfig string
	for _, testCase := range cases {
		first := resource_vrfs.NDFCAttachListValue{FreeformConfig: testCase.freeform}
		if testCase.loopback {
			first.InstanceValues.LoopbackId = int64Ptr(loopID)
			first.InstanceValues.LoopbackIpv4, first.InstanceValues.LoopbackIpv6 = loopIPv4, loopIPv6
		}
		attachments := map[string]resource_vrfs.NDFCAttachListValue{serialA: first}
		if !testCase.removeSecond {
			attachments[ipB] = resource_vrfs.NDFCAttachListValue{FreeformConfig: testCase.secondConfig}
		}
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, cfg.ND.Fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
			vrf: {AttachList: attachments},
		})
		lastConfig = vrfsConfigForStep(t, &stepCount, configMap, model)
		checks := VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty())
		checks = append(checks, resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrf+".attach_list.%", strconv.Itoa(len(attachments))))
		checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, vrf, serialA, serialA, testCase.freeform, "pending")...)
		if testCase.removeSecond {
			checks = append(checks, checkVRFAttachment(client, cfg.ND.Fabric, vrf, serialB, false, "", "notApplicable"))
		} else {
			checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, vrf, ipB, serialB, testCase.secondConfig, "pending")...)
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
			build := func(rootDeploy, added bool) *resource_vrfs.NDFCVrfsModel {
				targetAttachments := map[string]resource_vrfs.NDFCAttachListValue{ipA: {FreeformConfig: ""}}
				if added {
					targetAttachments[ipB] = resource_vrfs.NDFCAttachListValue{FreeformConfig: ""}
				}
				var model *resource_vrfs.NDFCVrfsModel
				helper.GenerateVrfsObject(&model, cfg.ND.Fabric, rootDeploy, map[string]resource_vrfs.NDFCVrfsValue{
					target:  {Deploy: !scope.root, AttachList: targetAttachments},
					sibling: {AttachList: map[string]resource_vrfs.NDFCAttachListValue{ipB: {FreeformConfig: ""}}},
				})
				return model
			}
			step := func(model *resource_vrfs.NDFCVrfsModel, added bool, targetStatus, siblingStatus string) resource.TestStep {
				checks := VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty())
				checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, target, ipA, serialA, "", targetStatus)...)
				checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, sibling, ipB, serialB, "", siblingStatus)...)
				if added {
					checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, target, ipB, serialB, "", targetStatus)...)
				}
				return resource.TestStep{Config: vrfsConfigForStep(t, &stepCount, configMap, model), Check: resource.ComposeTestCheckFunc(checks...)}
			}
			initial := build(false, false)
			steps := make([]resource.TestStep, 0, 5)
			if scope.root {
				initialStep := step(initial, false, "pending", "pending")
				enabled := build(true, false)
				enabledStep := step(enabled, false, "deployed", "deployed")
				added := build(true, true)
				addedStep := step(added, true, "deployed", "deployed")
				disabled := build(false, true)
				steps = append(steps,
					initialStep,
					enabledStep,
					addedStep, // add a management-IP attachment while root deployment remains enabled
					resource.TestStep{Config: addedStep.Config, PlanOnly: true, ExpectNonEmptyPlan: false},
					resource.TestStep{
						Config:      vrfsConfigForStep(t, &stepCount, configMap, disabled),
						ExpectError: regexp.MustCompile(`VRF Deployment Policy Cannot Be Disabled`),
					},
				)
			} else {
				initialStep := step(initial, false, "deployed", scope.siblingStatus)
				added := build(false, true)
				addedStep := step(added, true, "deployed", scope.siblingStatus)
				steps = append(steps,
					initialStep,
					addedStep, // add a management-IP attachment while per-VRF deployment remains enabled
					resource.TestStep{Config: addedStep.Config, PlanOnly: true, ExpectNonEmptyPlan: false},
				)
			}
			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t, "vrfs")
					requireVRFsSwitchReady(t, client, cfg.ND.Fabric, serialA)
				},
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, target, sibling),
				Steps:                    steps,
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
		CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: description},
		Deploy:   deploy,
		AttachList: map[string]resource_vrfs.NDFCAttachListValue{
			selector: {FreeformConfig: freeform},
		},
	}
}

func vrfsLifecycleChecks(resourceName string, model *resource_vrfs.NDFCVrfsModel, checks ...resource.TestCheckFunc) resource.TestCheckFunc {
	return composeVRFsChecks(VrfsModelHelperStateCheck(resourceName, *model, path.Empty()), checks...)
}

func TestAccVrfsResourceMixedLifecycle(t *testing.T) {
	cfg, client, _ := vrfsLifecycleSetup(t)
	if len(cfg.ND.Switches) < 2 {
		t.Skip("nd.switches must contain two independent switch serials for the VRF mixed lifecycle stress test")
	}
	switches := cfg.ND.Switches[:2]
	seen := make(map[string]bool, len(switches))
	for _, serial := range switches {
		if serial == "" || seen[serial] {
			t.Fatal("the first two nd.switches entries must be distinct, nonempty serial numbers")
		}
		seen[serial] = true
	}
	switchA, switchB := switches[0], switches[1]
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

			initialC := vrfsLifecycleValue("C initial", switchB, "! C retained", tc.deployVRF)
			initialC.AttachList[switchA] = resource_vrfs.NDFCAttachListValue{FreeformConfig: "! C old A"}
			retainedD := vrfsLifecycleValue("D retained", switchB, "! D retained", tc.deployVRF)
			var initial *resource_vrfs.NDFCVrfsModel
			helper.GenerateVrfsObject(&initial, fabric, tc.deployAll, map[string]resource_vrfs.NDFCVrfsValue{
				a: vrfsLifecycleValue("A initial", switchA, "! A initial", tc.deployVRF),
				b: vrfsLifecycleValue("B initial", switchB, "! B initial", tc.deployVRF),
				c: initialC,
				d: retainedD,
			})

			updatedC := vrfsLifecycleValue("C updated", switchB, "! C retained", tc.deployVRF)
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
						resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+name+".attach_list.%", strconv.Itoa(len(value.AttachList))),
					)
					for _, serial := range switches {
						if attachment, exists := value.AttachList[serial]; exists {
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
					requireVRFsSwitchReady(t, client, fabric, switches[0])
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
							checkRetainedIDs),
					},
					{Config: updatedConfig, PlanOnly: true},
				},
			})
		})
	}
}

func TestAccVrfsResourceExternalDrift(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	retained := "TF_ACC_VRF_DRIFT_A_" + suffix
	missing := "TF_ACC_VRF_DRIFT_B_" + suffix
	const retainedDescription = "Terraform retained drift VRF"
	const missingDescription = "Terraform recreated drift VRF"
	const freeform = "! Terraform external drift"
	definitionPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/vrfs/" + url.PathEscape(retained)
	attachmentQueryPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/vrfAttachments/query"
	const (
		externalReadNormal int32 = iota
		externalReadDefinitionFailure
		externalReadAttachmentFailure
	)
	var readMode atomic.Int32
	var failedReadMutations atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if readMode.Load() != externalReadNormal && (req.Method == http.MethodPut || req.Method == http.MethodDelete ||
			(req.Method == http.MethodPost && req.URL.EscapedPath() != attachmentQueryPath)) {
			failedReadMutations.Add(1)
		}
		return false
	}, func(resp *http.Response) error {
		switch readMode.Load() {
		case externalReadDefinitionFailure:
			if resp.Request.Method == http.MethodGet && resp.Request.URL.EscapedPath() == definitionPath {
				replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"injected definition read failure"}`))
			}
		case externalReadAttachmentFailure:
			if resp.Request.Method == http.MethodPost && resp.Request.URL.EscapedPath() == attachmentQueryPath {
				replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"injected attachment read failure"}`))
			}
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		retained: vrfsLifecycleValue(retainedDescription, switchID, freeform, false),
		missing:  {CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: missingDescription}},
	})
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	config := vrfsConfigForStep(t, &stepCount, configMap, model)
	var retainedBefore vrfsDefinitionResponse
	captureRetainedIdentity := func(_ *terraform.State) error {
		var err error
		retainedBefore, err = readVRFDefinitionForTest(client, fabric, retained)
		return err
	}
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
					captureRetainedIdentity,
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig: func() {
					failedReadMutations.Store(0)
					readMode.Store(externalReadDefinitionFailure)
				},
				Config:      config,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)(injected definition read failure|StatusCode\s+503)`),
			},
			{
				PreConfig: func() {
					if count := failedReadMutations.Load(); count != 0 {
						t.Fatalf("definition read failure sent %d mutating requests", count)
					}
					readMode.Store(externalReadNormal)
				},
				Config: config,
				Check:  checkConverged,
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig: func() {
					failedReadMutations.Store(0)
					readMode.Store(externalReadAttachmentFailure)
				},
				Config:      config,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)(injected attachment read failure|StatusCode\s+503)`),
			},
			{
				PreConfig: func() {
					if count := failedReadMutations.Load(); count != 0 {
						t.Fatalf("attachment read failure sent %d mutating requests", count)
					}
					readMode.Store(externalReadNormal)
				},
				Config: config,
				Check:  checkConverged,
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig: func() {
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

func TestAccVrfsResourceAbsentDeleteSkipsDeploy(t *testing.T) {
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	retained := "TF_ACC_VRF_ABSENT_KEEP_" + suffix
	removed := "TF_ACC_VRF_ABSENT_DROP_" + suffix
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	removedPath := fabricPath + "/vrfs/" + url.PathEscape(removed)
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := attachmentPath + "/query"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	removePath := fabricPath + "/vrfActions/remove"
	var maskedDefinition atomic.Value
	maskedDefinition.Store([]byte{})
	var maskedReads atomic.Int32
	var maskedAttachmentQuery atomic.Bool
	var missingPreflightReads atomic.Int32
	var tracking atomic.Bool
	var attachmentWrites atomic.Int32
	var deploymentPreviews atomic.Int32
	var deploymentWrites atomic.Int32
	var definitionRemoves atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		if req.Method == http.MethodGet && requestPath == removedPath {
			if maskedReads.CompareAndSwap(1, 0) {
				body, _ := maskedDefinition.Load().([]byte)
				if len(body) == 0 {
					http.Error(w, "missing retained definition fixture", http.StatusInternalServerError)
					return true
				}
				maskedAttachmentQuery.Store(true)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(body)
				return true
			}
			if tracking.Load() {
				missingPreflightReads.Add(1)
			}
		}
		if req.Method == http.MethodPost && requestPath == queryPath && maskedAttachmentQuery.CompareAndSwap(true, false) {
			writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
				"attachments": []any{},
				"meta":        map[string]any{"counts": map[string]int{"remaining": 0, "total": 0}},
			})
			return true
		}
		if !tracking.Load() || req.Method != http.MethodPost {
			return false
		}
		switch requestPath {
		case queryPath:
		case attachmentPath:
			attachmentWrites.Add(1)
		case previewPath:
			deploymentPreviews.Add(1)
		case deployPath:
			deploymentWrites.Add(1)
		case removePath:
			definitionRemoves.Add(1)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	retainedValue := vrfsLifecycleValue("Retained root-deploy VRF", switchID, "", false)
	removedValue := resource_vrfs.NDFCVrfsValue{
		CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: "Externally removed root-deploy VRF"},
	}
	var initialModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&initialModel, fabric, true, map[string]resource_vrfs.NDFCVrfsValue{
		retained: retainedValue,
		removed:  removedValue,
	})
	var updatedModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&updatedModel, fabric, true, map[string]resource_vrfs.NDFCVrfsValue{
		retained: retainedValue,
	})
	var stepCount int
	configMap := map[string]string{"RscName": "absent_delete_skip_deploy", "UseProviderVariables": "true"}
	initial := vrfsConfigForStep(t, &stepCount, configMap, initialModel)
	updated := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	resourceName := "nd_vrfs.absent_delete_skip_deploy"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, retained, removed),
		Steps: []resource.TestStep{
			{
				Config: initial,
				Check: resource.ComposeTestCheckFunc(
					checkVRFDefinition(client, fabric, removed, "Externally removed root-deploy VRF"),
					checkVRFAttachment(client, fabric, retained, switchID, true, "", "deployed"),
				),
			},
			{
				PreConfig: func() {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					request := api.NewVrfAPI(client, fabric).Definition(removed)
					opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
					body, err := request.Get(opts.Mods(nil)...)
					cancel()
					if err != nil {
						t.Fatalf("capture externally removed VRF: %v", err)
					}
					maskedDefinition.Store(append([]byte(nil), body...))
					removeVRFDefinitionsForTest(t, client, fabric, removed)
					attachmentWrites.Store(0)
					deploymentPreviews.Store(0)
					deploymentWrites.Store(0)
					definitionRemoves.Store(0)
					missingPreflightReads.Store(0)
					maskedReads.Store(1)
					tracking.Store(true)
				},
				Config: updated,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						tracking.Store(false)
						if remaining := maskedReads.Load(); remaining != 0 {
							return fmt.Errorf("planned refresh did not consume the masked definition read")
						}
						if maskedAttachmentQuery.Load() {
							return fmt.Errorf("planned refresh did not consume the masked attachment query")
						}
						if count := missingPreflightReads.Load(); count == 0 {
							return fmt.Errorf("update preflight did not verify the externally removed VRF")
						}
						if count := definitionRemoves.Load(); count != 0 {
							return fmt.Errorf("already-absent VRF triggered %d remove writes", count)
						}
						if count := attachmentWrites.Load(); count != 0 {
							return fmt.Errorf("already-absent VRF triggered %d attachment writes", count)
						}
						if previews, deploys := deploymentPreviews.Load(), deploymentWrites.Load(); previews != 0 || deploys != 0 {
							return fmt.Errorf("already-absent VRF redeployed retained attachments: previews=%d deploys=%d", previews, deploys)
						}
						return nil
					},
					resource.TestCheckResourceAttr(resourceName, "deploy", "true"),
					resource.TestCheckResourceAttr(resourceName, "vrfs.%", "1"),
					checkVRFsAbsent(client, fabric, removed),
					checkVRFAttachment(client, fabric, retained, switchID, true, "", "deployed"),
				),
			},
			{Config: updated, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceUnownedDefinitionCollision(t *testing.T) {
	cfg, client, _ := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	owned, unowned := "TF_ACC_VRF_OWNED_"+suffix, "TF_ACC_VRF_UNOWNED_"+suffix
	managedTwin := strings.ToLower(owned)
	foreignCase := "tf_acc_vrf_case_" + strings.ToLower(suffix)
	desiredCase := strings.ToUpper(foreignCase)
	const (
		ownedDescription   = "Terraform owned VRF"
		unownedDescription = "VRF created outside Terraform"
		caseDescription    = "Case-variant VRF created outside Terraform"
	)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	ownedPath := fabricPath + "/vrfs/" + url.PathEscape(owned)
	desiredCasePath := fabricPath + "/vrfs/" + url.PathEscape(desiredCase)
	attachmentQueryPath := fabricPath + "/vrfAttachments/query"
	const (
		caseProxyNormal int32 = iota
		caseProxyConfigValidation
		caseProxyLookup
		caseProxyManagedRead
		caseProxyDeletePreflight
		caseProxyFrameworkDelete
	)
	var proxyMode atomic.Int32
	var foreignDefinition atomic.Value
	foreignDefinition.Store([]byte{})
	var managedTwinDefinition atomic.Value
	managedTwinDefinition.Store([]byte{})
	var deletePreflightReady atomic.Bool
	var foreignDeleteReads atomic.Int32
	var frameworkDeleteRefreshQuery atomic.Bool
	var frameworkDeleteReady atomic.Bool
	var frameworkDeleteReads atomic.Int32
	var managedTwinReads atomic.Int32
	var foreignDefinitionServed atomic.Bool
	var foreignAttachmentQueries atomic.Int32
	var updatePlanArmed atomic.Bool
	var configValidationRequests atomic.Int32
	var caseWindowMutations atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		mode := proxyMode.Load()
		requestPath := req.URL.EscapedPath()
		if mode == caseProxyConfigValidation {
			configValidationRequests.Add(1)
			http.Error(w, "case-collision configuration reached the controller", http.StatusInternalServerError)
			return true
		}
		if req.Method == http.MethodPost && requestPath == attachmentQueryPath &&
			foreignDefinitionServed.Load() &&
			(mode == caseProxyManagedRead || mode == caseProxyDeletePreflight || mode == caseProxyFrameworkDelete) {
			foreignAttachmentQueries.Add(1)
			http.Error(w, "foreign case-twin attachment query was not skipped", http.StatusBadRequest)
			return true
		}
		if (mode == caseProxyDeletePreflight || mode == caseProxyFrameworkDelete) &&
			req.Method == http.MethodPost && requestPath == attachmentQueryPath {
			body, err := io.ReadAll(req.Body)
			if err == nil {
				var query struct {
					VRFNames []string `json:"vrfNames"`
				}
				if json.Unmarshal(body, &query) == nil && slices.Contains(query.VRFNames, owned) {
					if mode == caseProxyDeletePreflight {
						deletePreflightReady.Store(true)
					} else {
						frameworkDeleteRefreshQuery.Store(true)
					}
				}
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
		}
		mutating := strings.HasPrefix(requestPath, fabricPath+"/") &&
			(req.Method == http.MethodPut || req.Method == http.MethodDelete ||
				req.Method == http.MethodPost && !strings.HasSuffix(requestPath, "/vrfAttachments/query"))
		if mode != caseProxyNormal && mutating {
			caseWindowMutations.Add(1)
		}
		serveForeign := req.Method == http.MethodGet && mode == caseProxyLookup && requestPath == desiredCasePath
		if req.Method == http.MethodGet && mode == caseProxyManagedRead && requestPath == ownedPath {
			managedTwinReads.Add(1)
			foreignDefinitionServed.Store(true)
			body, _ := managedTwinDefinition.Load().([]byte)
			if len(body) == 0 {
				http.Error(w, "missing managed case-twin fixture", http.StatusInternalServerError)
				return true
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
			return true
		}
		if req.Method == http.MethodGet && mode == caseProxyDeletePreflight && requestPath == ownedPath && deletePreflightReady.Load() {
			foreignDeleteReads.Add(1)
			foreignDefinitionServed.Store(true)
			body, _ := managedTwinDefinition.Load().([]byte)
			if len(body) == 0 {
				http.Error(w, "missing managed case-twin fixture", http.StatusInternalServerError)
				return true
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
			return true
		}
		if req.Method == http.MethodGet && mode == caseProxyFrameworkDelete && requestPath == ownedPath && frameworkDeleteReady.Load() {
			frameworkDeleteReads.Add(1)
			foreignDefinitionServed.Store(true)
			body, _ := managedTwinDefinition.Load().([]byte)
			if len(body) == 0 {
				http.Error(w, "missing managed case-twin fixture", http.StatusInternalServerError)
				return true
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
			return true
		}
		if !serveForeign {
			return false
		}
		body, _ := foreignDefinition.Load().([]byte)
		if len(body) == 0 {
			http.Error(w, "missing case-variant definition fixture", http.StatusInternalServerError)
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
		return true
	}, func(resp *http.Response) error {
		if proxyMode.Load() == caseProxyFrameworkDelete &&
			resp.Request.Method == http.MethodPost && resp.Request.URL.EscapedPath() == attachmentQueryPath &&
			resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices &&
			frameworkDeleteRefreshQuery.CompareAndSwap(true, false) {
			// Terraform's destroy plan has completed the ordinary Read. The next
			// exact-name definition read belongs to the framework Delete handler.
			frameworkDeleteReady.Store(true)
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	diagnosticLogMask := filepath.Join(t.TempDir(), "%s.log")
	diagnosticLogPath := fmt.Sprintf(diagnosticLogMask, strings.ReplaceAll(t.Name(), "/", "__"))
	t.Setenv("TF_ACC_LOG", "WARN")
	t.Setenv("TF_LOG", "WARN")
	t.Setenv("TF_LOG_PATH_MASK", diagnosticLogMask)
	t.Cleanup(func() {
		if proxyMode.Load() == caseProxyLookup && caseWindowMutations.Load() != 0 {
			t.Errorf("case-variant import sent %d mutating requests", caseWindowMutations.Load())
		}
	})
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	valid := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{
		owned: ownedDescription,
	}))
	updated := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{
		owned: "Rejected update under a case twin",
	}))
	collision := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{
		owned: "Rejected ownership attempt", unowned: "Rejected ownership attempt",
	}))
	caseCollision := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{
		owned: ownedDescription, desiredCase: "Rejected case-variant ownership attempt",
	}))
	caseTwins := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{
		foreignCase: caseDescription, desiredCase: caseDescription,
	}))
	empty := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{}))
	expectCollision := regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern(fmt.Sprintf(`VRF %q already exists`, unowned)) + `.*` + vrfsWrappedDiagnosticPattern("import it instead"))
	expectCaseVariant := regexp.MustCompile(`(?s)` + regexp.QuoteMeta(desiredCase) + `.*` + regexp.QuoteMeta(foreignCase) + `.*` + vrfsWrappedDiagnosticPattern("import the exact controller spelling or rename"))
	expectManagedCaseVariant := regexp.MustCompile(`(?s)Unable\s+to\s+Update\s+VRFs.*` + regexp.QuoteMeta(owned) + `.*` + regexp.QuoteMeta(managedTwin) + `.*import\s+(?:its|the)\s+exact\s+(?:controller\s+)?spelling\s+or\s+rename`)
	prepareManagedTwin := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		request := api.NewVrfAPI(client, fabric).Definition(owned)
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		body, err := request.Get(opts.Mods(nil)...)
		if err != nil {
			t.Fatalf("read managed VRF for case-twin fixture: %v", err)
		}
		var definition map[string]any
		if err := json.Unmarshal(body, &definition); err != nil {
			t.Fatalf("decode managed VRF for case-twin fixture: %v", err)
		}
		definition["vrfName"] = managedTwin
		body, err = json.Marshal(definition)
		if err != nil {
			t.Fatalf("encode managed case-twin fixture: %v", err)
		}
		managedTwinDefinition.Store(body)
	}
	var deleteWarningLogOffset int64
	markDeleteWarningLog := func() {
		deleteWarningLogOffset = 0
		info, err := os.Stat(diagnosticLogPath)
		if err == nil {
			deleteWarningLogOffset = info.Size()
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("stat case-twin diagnostic log: %v", err)
		}
	}
	checkDeleteWarning := func() {
		logData, err := os.ReadFile(diagnosticLogPath)
		if err != nil {
			t.Fatalf("read case-twin diagnostic log: %v", err)
		}
		if deleteWarningLogOffset > int64(len(logData)) {
			t.Fatalf("case-twin diagnostic log shrank from %d to %d bytes", deleteWarningLogOffset, len(logData))
		}
		logData = logData[deleteWarningLogOffset:]
		for _, expected := range []string{
			"Case-Variant VRF Was Not Managed",
			"Terraform expected VRF",
			owned,
			"Nexus Dashboard returned foreign VRF",
			managedTwin,
		} {
			if !bytes.Contains(logData, []byte(expected)) {
				t.Fatalf("case-twin delete warning log omitted %q", expected)
			}
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			if err := checkVRFsAbsent(client, fabric, owned, unowned, foreignCase)(nil); err != nil {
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

			payload, err := json.Marshal(map[string]any{"vrfs": []map[string]any{
				{
					"fabricName": fabric, "vrfName": unowned, "vrfType": remote.Management.Type,
					"coreData": map[string]any{"vrfDescription": unownedDescription},
				},
				{
					"fabricName": fabric, "vrfName": foreignCase, "vrfType": remote.Management.Type,
					"coreData": map[string]any{"vrfDescription": caseDescription},
				},
			}})
			if err != nil {
				t.Fatal(err)
			}
			vrfAPI := api.NewVrfAPI(client, fabric)
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				cleanup, err := json.Marshal(map[string][]string{"vrfNames": {unowned, foreignCase}})
				if err != nil {
					t.Error(err)
					return
				}
				cleanupOpts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
				_, err = vrfAPI.Remove().Post(cleanup, &cleanupOpts)
				if checkErr := checkVRFsAbsent(client, fabric, unowned, foreignCase)(nil); checkErr != nil {
					t.Error(errors.Join(err, checkErr))
				}
			})
			if _, err := vrfAPI.Definitions().Post(payload, &opts); err != nil {
				t.Fatalf("create unmanaged VRF fixture: %v", err)
			}
			if err := checkVRFDefinition(client, fabric, unowned, unownedDescription)(nil); err != nil {
				t.Fatal(err)
			}
			caseRequest := api.NewVrfAPI(client, fabric).Definition(foreignCase)
			caseBody, err := caseRequest.Get(opts.Mods(nil)...)
			if err != nil {
				t.Fatalf("read case-variant fixture: %v", err)
			}
			foreignDefinition.Store(append([]byte(nil), caseBody...))
			if err := checkVRFDefinition(client, fabric, foreignCase, caseDescription)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkVRFsAbsent(client, fabric, owned),
			checkVRFDefinition(client, fabric, unowned, unownedDescription),
			checkVRFDefinition(client, fabric, foreignCase, caseDescription),
		),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					configValidationRequests.Store(0)
					proxyMode.Store(caseProxyConfigValidation)
				},
				Config:      caseTwins,
				ExpectError: regexp.MustCompile(`VRF Names Differ Only By Case`),
			},
			{
				PreConfig: func() {
					if count := configValidationRequests.Load(); count != 0 {
						t.Fatalf("case-colliding configuration sent %d controller requests", count)
					}
					proxyMode.Store(caseProxyNormal)
				},
				Config:      collision,
				ExpectError: expectCollision,
			},
			{
				PreConfig: func() {
					if err := checkVRFsAbsent(client, fabric, owned)(nil); err != nil {
						t.Fatal(err)
					}
				},
				Config: valid,
				Check:  checkVRFDefinition(client, fabric, owned, ownedDescription),
			},
			{
				PreConfig: func() {
					prepareManagedTwin()
					managedTwinReads.Store(0)
					foreignDefinitionServed.Store(false)
					foreignAttachmentQueries.Store(0)
					caseWindowMutations.Store(0)
					proxyMode.Store(caseProxyManagedRead)
				},
				Config:             valid,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				PreConfig: func() {
					if managedTwinReads.Load() == 0 {
						t.Fatal("ordinary Read did not exercise the managed case twin")
					}
					if count := caseWindowMutations.Load(); count != 0 {
						t.Fatalf("ordinary case-twin Read sent %d mutations", count)
					}
					if count := foreignAttachmentQueries.Load(); count != 0 {
						t.Fatalf("ordinary case-twin Read queried attachments %d times", count)
					}
					managedTwinReads.Store(0)
					foreignDefinitionServed.Store(false)
					foreignAttachmentQueries.Store(0)
					caseWindowMutations.Store(0)
					updatePlanArmed.Store(false)
					proxyMode.Store(caseProxyNormal)
				},
				Config: updated,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(func() {
						if managedTwinReads.Load() != 0 {
							t.Fatal("ordinary Update refresh observed the synthetic case twin")
						}
						// PreApply runs after Terraform's refresh plan. Arm substitution
						// only for the definition read inside the Update handler.
						updatePlanArmed.Store(true)
						proxyMode.Store(caseProxyManagedRead)
					})},
				},
				ExpectError: expectManagedCaseVariant,
			},
			{
				PreConfig: func() {
					if !updatePlanArmed.Load() {
						t.Fatal("existing-name Update preflight substitution was not armed")
					}
					if managedTwinReads.Load() == 0 {
						t.Fatal("existing-name Update preflight did not exercise the managed case twin")
					}
					if count := caseWindowMutations.Load(); count != 0 {
						t.Fatalf("existing-name Update under a case twin sent %d mutations", count)
					}
					if count := foreignAttachmentQueries.Load(); count != 0 {
						t.Fatalf("existing-name Update under a case twin queried attachments %d times", count)
					}
					proxyMode.Store(caseProxyNormal)
				},
				Config: valid,
				Check:  checkVRFDefinition(client, fabric, owned, ownedDescription),
			},
			{
				PreConfig: func() {
					proxyMode.Store(caseProxyLookup)
					caseWindowMutations.Store(0)
				},
				Config:      caseCollision,
				ExpectError: expectCaseVariant,
			},
			{
				PreConfig: func() {
					if count := caseWindowMutations.Load(); count != 0 {
						t.Fatalf("case-variant update sent %d mutating requests", count)
					}
					proxyMode.Store(caseProxyNormal)
				},
				Config: valid,
				Check: resource.ComposeTestCheckFunc(
					checkVRFDefinition(client, fabric, owned, ownedDescription),
					checkVRFDefinition(client, fabric, unowned, unownedDescription),
				),
			},
			{Config: valid, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig: func() {
					frameworkDeleteRefreshQuery.Store(false)
					frameworkDeleteReady.Store(false)
					frameworkDeleteReads.Store(0)
					foreignDefinitionServed.Store(false)
					foreignAttachmentQueries.Store(0)
					caseWindowMutations.Store(0)
					markDeleteWarningLog()
					proxyMode.Store(caseProxyFrameworkDelete)
				},
				Config:  valid,
				Destroy: true,
			},
			{
				PreConfig: func() {
					if frameworkDeleteReads.Load() == 0 {
						t.Fatal("framework Delete did not exercise the managed case twin")
					}
					if count := caseWindowMutations.Load(); count != 0 {
						t.Fatalf("framework Delete under a case twin sent %d mutations", count)
					}
					if count := foreignAttachmentQueries.Load(); count != 0 {
						t.Fatalf("framework Delete under a case twin queried attachments %d times", count)
					}
					body, _ := managedTwinDefinition.Load().([]byte)
					var retained struct {
						VRFName string `json:"vrfName"`
					}
					if len(body) == 0 || json.Unmarshal(body, &retained) != nil || retained.VRFName != managedTwin {
						t.Fatalf("framework Delete did not retain the foreign case-twin identity %q", managedTwin)
					}
					checkDeleteWarning()
					// Disable response substitution before checking and removing the real
					// controller fixture that backs the synthetic foreign twin.
					proxyMode.Store(caseProxyNormal)
					if err := checkVRFDefinition(client, fabric, owned, ownedDescription)(nil); err != nil {
						t.Fatalf("framework Delete changed the controller fixture behind the foreign case twin: %v", err)
					}
					removeVRFDefinitionsForTest(t, client, fabric, owned)
				},
				Config: valid,
				Check:  checkVRFDefinition(client, fabric, owned, ownedDescription),
			},
			{Config: valid, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig: func() {
					deletePreflightReady.Store(false)
					foreignDeleteReads.Store(0)
					foreignDefinitionServed.Store(false)
					foreignAttachmentQueries.Store(0)
					caseWindowMutations.Store(0)
					proxyMode.Store(caseProxyDeletePreflight)
				},
				Config:      empty,
				ExpectError: expectManagedCaseVariant,
			},
			{
				PreConfig: func() {
					if !deletePreflightReady.Load() || foreignDeleteReads.Load() == 0 {
						t.Fatal("case-variant removal preflight was not exercised after the exact refresh phase")
					}
					if count := caseWindowMutations.Load(); count != 0 {
						t.Fatalf("case-variant removal path sent %d mutating requests", count)
					}
					if count := foreignAttachmentQueries.Load(); count != 0 {
						t.Fatalf("case-variant removal path queried attachments %d times", count)
					}
					// Disable response substitution before checking and removing the real
					// controller fixture used by this bounded cleanup step.
					proxyMode.Store(caseProxyNormal)
					if err := checkVRFDefinition(client, fabric, owned, ownedDescription)(nil); err != nil {
						t.Fatalf("case-variant removal changed the managed definition: %v", err)
					}
					if err := checkVRFDefinition(client, fabric, foreignCase, caseDescription)(nil); err != nil {
						t.Fatalf("case-variant removal changed the foreign definition: %v", err)
					}
					removeVRFDefinitionsForTest(t, client, fabric, owned)
				},
				Config: empty,
				Check:  checkVRFsAbsent(client, fabric, owned),
			},
			{
				PreConfig:     func() { proxyMode.Store(caseProxyNormal) },
				ResourceName:  vrfsAcceptanceResourceName,
				ImportState:   true,
				ImportStateId: fabric + "/[" + foreignCase + "," + desiredCase + "]",
				ExpectError:   regexp.MustCompile(`VRF names must be unique without regard to letter case`),
			},
			{
				PreConfig: func() {
					proxyMode.Store(caseProxyLookup)
					caseWindowMutations.Store(0)
				},
				ResourceName:  vrfsAcceptanceResourceName,
				ImportState:   true,
				ImportStateId: fabric + "/[" + desiredCase + "]",
				ExpectError:   expectCaseVariant,
			},
		},
	})
}

func TestAccVrfsResourceCreateAndUpdatePreflight(t *testing.T) {
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/"
	fabricDefinitionPath := strings.TrimSuffix(fabricPath, "/")
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	keep, bad := "TF_ACC_VRF_PREF_A_"+suffix, "TF_ACC_VRF_PREF_Z_"+suffix
	const description, updatedDescription, freeform = "Preflight retained VRF", "Preflight updated VRF", "! Preflight retained attachment"
	createPath := fabricPath + "vrfs"
	keepPath := createPath + "/" + url.PathEscape(keep)
	attachmentPath := fabricPath + "vrfAttachments"
	attachmentQueryPath := attachmentPath + "/query"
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
	var missingFabricReads atomic.Int32
	var missingFabricChildRequests atomic.Int32
	const (
		fabricReadIdle int32 = iota
		fabricReadCreatePreflight
		fabricReadCreateRefresh
		fabricReadUpdateRead
		fabricReadUpdatePreflight
		fabricReadUpdateRefresh
	)
	var fabricReadPhase atomic.Int32
	var createPreflightFabricReads atomic.Int32
	var createRefreshFabricReads atomic.Int32
	var updatePreflightFabricReads atomic.Int32
	var updateRefreshFabricReads atomic.Int32
	var createAttachmentWriteSeen atomic.Bool
	var createFinalRefreshReached atomic.Bool
	var updateAttachmentQuerySeen atomic.Bool
	var updateFinalRefreshReached atomic.Bool
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		if req.Method == http.MethodGet && requestPath == strings.TrimSuffix(missingFabricPath, "/") {
			missingFabricReads.Add(1)
		}
		if req.Method == http.MethodGet && requestPath == fabricDefinitionPath {
			switch fabricReadPhase.Load() {
			case fabricReadCreatePreflight:
				createPreflightFabricReads.Add(1)
			case fabricReadCreateRefresh:
				createRefreshFabricReads.Add(1)
			case fabricReadUpdatePreflight:
				updatePreflightFabricReads.Add(1)
			case fabricReadUpdateRefresh:
				updateRefreshFabricReads.Add(1)
			}
		}
		if req.Method == http.MethodPost && requestPath == attachmentQueryPath && fabricReadPhase.Load() == fabricReadUpdateRead {
			// The ordinary Terraform refresh is complete. The next exact fabric
			// read belongs to Update's mutation preflight.
			fabricReadPhase.Store(fabricReadUpdatePreflight)
		}
		if req.Method == http.MethodPost && requestPath == attachmentQueryPath && fabricReadPhase.Load() == fabricReadUpdateRefresh {
			// Update attachment reconciliation reads the definition before this
			// query. The next exact definition GET is the final refresh boundary.
			updateAttachmentQuerySeen.Store(true)
		}
		if req.Method == http.MethodPost && requestPath == createPath && fabricReadPhase.Load() == fabricReadCreatePreflight {
			fabricReadPhase.Store(fabricReadCreateRefresh)
		}
		if req.Method == http.MethodPost && requestPath == attachmentPath && fabricReadPhase.Load() == fabricReadCreateRefresh {
			// Create attachment reconciliation reads the definition once before this
			// write. The next exact definition GET is the final refresh boundary.
			createAttachmentWriteSeen.Store(true)
		}
		if req.Method == http.MethodPut && requestPath == keepPath && fabricReadPhase.Load() == fabricReadUpdatePreflight {
			fabricReadPhase.Store(fabricReadUpdateRefresh)
		}
		if req.Method == http.MethodGet && requestPath == keepPath {
			switch fabricReadPhase.Load() {
			case fabricReadCreateRefresh:
				if createAttachmentWriteSeen.Load() {
					createFinalRefreshReached.Store(true)
					fabricReadPhase.Store(fabricReadIdle)
				}
			case fabricReadUpdateRefresh:
				if updateAttachmentQuerySeen.Load() {
					updateFinalRefreshReached.Store(true)
					fabricReadPhase.Store(fabricReadIdle)
				}
			}
		}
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
	updatedExisting := existing
	updatedExisting.CoreData.VrfDescription = updatedDescription
	ambiguous := vrfsLifecycleValue(description, ambiguousIP, freeform, false)
	ambiguous.VlanId = existing.VlanId
	aliases := vrfsLifecycleValue(description, aliasIP, freeform, false)
	aliases.VlanId = existing.VlanId
	aliases.AttachList[aliasFabricIP] = resource_vrfs.NDFCAttachListValue{FreeformConfig: freeform}
	rejectedCreate := render(fabric, map[string]resource_vrfs.NDFCVrfsValue{keep: existing, bad: invalid})
	valid := render(fabric, validVRFs)
	updated := render(fabric, map[string]resource_vrfs.NDFCVrfsValue{keep: updatedExisting})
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
				Config:      render(missingFabric, map[string]resource_vrfs.NDFCVrfsValue{}),
				ExpectError: expectedFabricError,
			},
			{
				PreConfig: func() {
					if count := missingFabricReads.Load(); count != 1 {
						t.Fatalf("empty Create validated the missing fabric %d times; expected one", count)
					}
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
					createPreflightFabricReads.Store(0)
					createRefreshFabricReads.Store(0)
					createAttachmentWriteSeen.Store(false)
					createFinalRefreshReached.Store(false)
					fabricReadPhase.Store(fabricReadCreatePreflight)
				},
				Config: valid,
				Check: resource.ComposeTestCheckFunc(
					checkVRFDefinition(client, fabric, keep, description),
					checkVRFAttachment(client, fabric, keep, switchID, true, freeform, "pending"),
				),
			},
			{
				PreConfig: func() {
					if !createFinalRefreshReached.Load() {
						t.Fatal("Create instrumentation did not observe the final exact definition refresh")
					}
					if preflight, refresh := createPreflightFabricReads.Load(), createRefreshFabricReads.Load(); preflight != 1 || refresh != 0 {
						t.Fatalf("Create fabric request set had preflight/refresh reads %d/%d; expected 1/0", preflight, refresh)
					}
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
					updatePreflightFabricReads.Store(0)
					updateRefreshFabricReads.Store(0)
					updateAttachmentQuerySeen.Store(false)
					updateFinalRefreshReached.Store(false)
					fabricReadPhase.Store(fabricReadUpdateRead)
				},
				Config: updated,
				Check: resource.ComposeTestCheckFunc(
					checkVRFDefinition(client, fabric, keep, updatedDescription),
					checkVRFAttachment(client, fabric, keep, switchID, true, freeform, "pending"),
				),
			},
			{
				PreConfig: func() {
					if !updateFinalRefreshReached.Load() {
						t.Fatal("Update instrumentation did not observe the final exact definition refresh")
					}
					if !updateAttachmentQuerySeen.Load() {
						t.Fatal("Update instrumentation did not observe the post-PUT attachment reconciliation query")
					}
					if preflight, refresh := updatePreflightFabricReads.Load(), updateRefreshFabricReads.Load(); preflight != 1 || refresh != 0 {
						t.Fatalf("Update fabric request set had preflight/refresh reads %d/%d; expected 1/0", preflight, refresh)
					}
				},
				Config:             updated,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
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
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list."+switchID+".attach_state", "deployed"),
		checkDeployed,
	)
	checkDetached := resource.ComposeTestCheckFunc(
		func(_ *terraform.State) error {
			if previewFailures.Load() != 0 || detachCount.Load() != 1 {
				return fmt.Errorf("cleanup must retry preview without repeating detach")
			}
			return nil
		},
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list.%", "0"),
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
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern("attachments did not converge within 2m0s after 3 submission attempts")),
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

func TestAccVrfsResourceRemotePendingDetachRecovery(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_REMOTE_DETACH_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := attachmentPath + "/query"
	previewPath := fabricPath + "/vrfActions/preview"
	var holdPending atomic.Bool
	var recoveryWindow atomic.Bool
	var detachWrites atomic.Int32
	var cleanupPreviews atomic.Int32
	pendingBody, err := json.Marshal(map[string]any{
		"attachments": []map[string]any{{
			"vrfName": vrfName, "switchId": switchID, "attach": false, "status": "pending",
		}},
		"meta": map[string]any{"counts": map[string]int{"remaining": 0, "total": 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if !recoveryWindow.Load() || req.Method != http.MethodPost {
			return false
		}
		switch req.URL.EscapedPath() {
		case attachmentPath:
			detachWrites.Add(1)
		case previewPath:
			cleanupPreviews.Add(1)
			if holdPending.Load() {
				holdPending.Store(false)
			}
		}
		return false
	}, func(resp *http.Response) error {
		if !holdPending.Load() || resp.StatusCode != http.StatusOK ||
			resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != queryPath {
			return nil
		}
		replaceVRFsProxyResponse(resp, http.StatusOK, pendingBody)
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	attachedModel := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, true)
	detachedModel := vrfsAttachmentModel(fabric, vrfName, switchID, false, "", false, true)
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	attached := vrfsConfigForStep(t, &stepCount, configMap, attachedModel)
	detached := vrfsConfigForStep(t, &stepCount, configMap, detachedModel)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: attached,
				Check:  checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "deployed"),
			},
			{
				PreConfig: func() {
					externalDetachVRFAttachmentForTest(t, client, fabric, vrfName, switchID)
					detachWrites.Store(0)
					cleanupPreviews.Store(0)
					holdPending.Store(true)
					recoveryWindow.Store(true)
				},
				Config: detached,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						recoveryWindow.Store(false)
						if count := detachWrites.Load(); count != 0 {
							return fmt.Errorf("remote pending detach submitted %d duplicate detach writes", count)
						}
						if count := cleanupPreviews.Load(); count == 0 {
							return fmt.Errorf("remote pending detach did not submit mandatory cleanup")
						}
						return nil
					},
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list.%", "0"),
					checkVRFAttachment(client, fabric, vrfName, switchID, false, "", "notApplicable"),
				),
			},
			{Config: detached, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceOutOfBandDetachRecovery(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_OOB_DETACH_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := attachmentPath + "/query"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	definitionPath := fabricPath + "/vrfs/" + url.PathEscape(vrfName)
	removePath := fabricPath + "/vrfActions/remove"
	pendingBody, err := json.Marshal(map[string]any{
		"attachments": []map[string]any{{
			"vrfName": vrfName, "switchId": switchID, "attach": false, "status": "pending",
			"extraConfig": "", "instanceValues": map[string]any{},
		}},
		"meta": map[string]any{"counts": map[string]int{"remaining": 0, "total": 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	emptyBody, err := json.Marshal(map[string]any{
		"attachments": []any{},
		"meta":        map[string]any{"counts": map[string]int{"remaining": 0, "total": 0}},
	})
	if err != nil {
		t.Fatal(err)
	}

	var operationWindow atomic.Bool
	var injectInvalidResult atomic.Bool
	var detachSubmitted atomic.Bool
	var holdPending atomic.Bool
	var hideAttachedQueries atomic.Int32
	var detachWrites atomic.Int32
	var cleanupPreviews atomic.Int32
	var cleanupDeploys atomic.Int32
	var definitionUpdates atomic.Int32
	var definitionRemoves atomic.Int32
	var unexpectedWrites atomic.Int32
	var invalidResponses atomic.Int32
	var preHandlerAttachmentQueries atomic.Int32
	var mutationPhaseReady atomic.Bool
	var mutationFabricReads atomic.Int32
	resetCounters := func() {
		detachWrites.Store(0)
		cleanupPreviews.Store(0)
		cleanupDeploys.Store(0)
		definitionUpdates.Store(0)
		definitionRemoves.Store(0)
		unexpectedWrites.Store(0)
		mutationFabricReads.Store(0)
		preHandlerAttachmentQueries.Store(0)
		mutationPhaseReady.Store(false)
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if !operationWindow.Load() {
			return false
		}
		requestPath := req.URL.EscapedPath()
		if req.Method == http.MethodGet && requestPath == fabricPath && mutationPhaseReady.Load() {
			mutationFabricReads.Add(1)
			return false
		}
		if req.Method != http.MethodPost && req.Method != http.MethodPut && req.Method != http.MethodDelete {
			return false
		}
		switch {
		case requestPath == queryPath:
		case req.Method == http.MethodPost && requestPath == attachmentPath:
			detachWrites.Add(1)
			detachSubmitted.Store(true)
		case req.Method == http.MethodPost && requestPath == previewPath:
			cleanupPreviews.Add(1)
			holdPending.Store(false)
		case req.Method == http.MethodPost && requestPath == deployPath:
			cleanupDeploys.Add(1)
		case req.Method == http.MethodPut && requestPath == definitionPath:
			definitionUpdates.Add(1)
		case req.Method == http.MethodPost && requestPath == removePath:
			definitionRemoves.Add(1)
		default:
			if strings.HasPrefix(requestPath, fabricPath+"/") {
				unexpectedWrites.Add(1)
			}
		}
		return false
	}, func(resp *http.Response) error {
		requestPath := resp.Request.URL.EscapedPath()
		if resp.StatusCode == http.StatusOK && resp.Request.Method == http.MethodPost && requestPath == queryPath {
			for remaining := preHandlerAttachmentQueries.Load(); remaining > 0; remaining = preHandlerAttachmentQueries.Load() {
				if !preHandlerAttachmentQueries.CompareAndSwap(remaining, remaining-1) {
					continue
				}
				if remaining == 1 {
					// Count fabric GETs only after the framework's planned refreshes and
					// inside the following Update/Delete handler and recovery refresh.
					mutationPhaseReady.Store(true)
				}
				break
			}
		}
		if injectInvalidResult.Load() && resp.Request.Method == http.MethodPost &&
			requestPath == attachmentPath && resp.StatusCode >= http.StatusOK &&
			resp.StatusCode < http.StatusMultipleChoices && injectInvalidResult.CompareAndSwap(true, false) {
			body, err := json.Marshal(map[string]any{"results": []map[string]any{{
				"vrfName": vrfName, "switchId": switchID, "status": "failed",
				"message": "injected decoded detach failure",
			}}})
			if err != nil {
				return err
			}
			invalidResponses.Add(1)
			replaceVRFsProxyResponse(resp, http.StatusMultiStatus, body)
			return nil
		}
		if resp.StatusCode == http.StatusOK && resp.Request.Method == http.MethodPost && requestPath == queryPath {
			if remaining := hideAttachedQueries.Load(); !detachSubmitted.Load() && remaining > 0 &&
				hideAttachedQueries.CompareAndSwap(remaining, remaining-1) {
				replaceVRFsProxyResponse(resp, http.StatusOK, emptyBody)
				return nil
			}
			if holdPending.Load() && detachSubmitted.Load() {
				replaceVRFsProxyResponse(resp, http.StatusOK, pendingBody)
			}
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	baseModel := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Out-of-band detach baseline"})
	updatedModel := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Out-of-band detach updated"})
	var stepCount int
	configMap := map[string]string{"RscName": "oob_detach_recovery", "UseProviderVariables": "true"}
	base := vrfsConfigForStep(t, &stepCount, configMap, baseModel)
	updated := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	resourceName := "nd_vrfs.oob_detach_recovery"
	progressError := func(operation string) *regexp.Regexp {
		requested := fmt.Sprintf(
			"[attachment:cleanup:%s/%s attachment:detach:%s/%s definition:%s:%s]",
			vrfName, switchID, vrfName, switchID, operation, vrfName,
		)
		failed := fmt.Sprintf("[attachment:detach:%s/%s]", vrfName, switchID)
		notAttempted := fmt.Sprintf(
			"[attachment:cleanup:%s/%s definition:%s:%s]",
			vrfName, switchID, operation, vrfName,
		)
		progress := fmt.Sprintf(
			"partial remote state may remain: requested=%s accepted=[] failed=%s not-attempted=%s",
			requested, failed, notAttempted,
		)
		return regexp.MustCompile(`(?s)VRF\s+attachment\s+detach\s+results\s+were\s+incomplete.*` + vrfsWrappedDiagnosticPattern(progress))
	}
	startFailure := func() {
		externalAttachVRFAttachmentForTest(t, client, fabric, vrfName, switchID)
		resetCounters()
		invalidResponses.Store(0)
		detachSubmitted.Store(false)
		holdPending.Store(true)
		hideAttachedQueries.Store(1)
		injectInvalidResult.Store(true)
		preHandlerAttachmentQueries.Store(1)
		operationWindow.Store(true)
	}
	assertFailedDetach := func() {
		operationWindow.Store(false)
		if remaining := preHandlerAttachmentQueries.Load(); remaining != 0 || !mutationPhaseReady.Load() {
			t.Fatalf("failed mutation did not consume its pre-handler attachment-query boundary: remaining=%d ready=%t", remaining, mutationPhaseReady.Load())
		}
		if count := invalidResponses.Load(); count != 1 {
			t.Fatalf("injected %d invalid detach responses; expected one", count)
		}
		if remaining := hideAttachedQueries.Load(); remaining != 0 {
			t.Fatalf("out-of-band fixture did not hide the attachment from %d planned refresh reads", remaining)
		}
		if count := detachWrites.Load(); count != 1 {
			t.Fatalf("out-of-band cleanup sent %d detach writes; expected one", count)
		}
		if previews, deploys := cleanupPreviews.Load(), cleanupDeploys.Load(); previews != 0 || deploys != 0 {
			t.Fatalf("invalid detach result was treated as accepted cleanup: previews=%d deploys=%d", previews, deploys)
		}
		if updates, removes := definitionUpdates.Load(), definitionRemoves.Load(); updates != 0 || removes != 0 {
			t.Fatalf("invalid detach result allowed definition mutation: updates=%d removes=%d", updates, removes)
		}
		if count := unexpectedWrites.Load(); count != 0 {
			t.Fatalf("invalid detach result allowed %d unexpected mutating requests", count)
		}
		if count := mutationFabricReads.Load(); count != 1 {
			t.Fatalf("failed Update/Delete handler read the fabric %d times; expected one including recovery", count)
		}
	}
	startRecovery := func(preHandlerQueries int32) {
		resetCounters()
		injectInvalidResult.Store(false)
		preHandlerAttachmentQueries.Store(preHandlerQueries)
		operationWindow.Store(true)
	}
	assertRecovery := func(expectUpdate, expectRemove bool) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			operationWindow.Store(false)
			if remaining := preHandlerAttachmentQueries.Load(); remaining != 0 || !mutationPhaseReady.Load() {
				return fmt.Errorf("successful mutation did not consume its pre-handler attachment-query boundary: remaining=%d ready=%t", remaining, mutationPhaseReady.Load())
			}
			if count := detachWrites.Load(); count != 0 {
				return fmt.Errorf("retained detached attachment submitted %d duplicate detach writes", count)
			}
			if previews, deploys := cleanupPreviews.Load(), cleanupDeploys.Load(); previews == 0 || deploys == 0 {
				return fmt.Errorf("retained detached attachment did not converge cleanup: previews=%d deploys=%d", previews, deploys)
			}
			if got := definitionUpdates.Load() > 0; got != expectUpdate {
				return fmt.Errorf("definition update observation was %t, expected %t", got, expectUpdate)
			}
			if got := definitionRemoves.Load() > 0; got != expectRemove {
				return fmt.Errorf("definition remove observation was %t, expected %t", got, expectRemove)
			}
			if count := unexpectedWrites.Load(); count != 0 {
				return fmt.Errorf("recovery sent %d unexpected mutating requests", count)
			}
			if count := mutationFabricReads.Load(); count != 1 {
				return fmt.Errorf("successful Update/Delete handler read the fabric %d times; expected one", count)
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{Config: base, Check: checkVRFDefinition(client, fabric, vrfName, "Out-of-band detach baseline")},
			{
				PreConfig:   startFailure,
				Config:      updated,
				ExpectError: progressError("update"),
			},
			{
				PreConfig: func() {
					assertFailedDetach()
					startRecovery(1)
				},
				Config: updated,
				Check: resource.ComposeTestCheckFunc(
					assertRecovery(true, false),
					resource.TestCheckResourceAttr(resourceName, "vrfs."+vrfName+".attach_list.%", "0"),
					checkVRFDefinition(client, fabric, vrfName, "Out-of-band detach updated"),
					checkVRFAttachment(client, fabric, vrfName, switchID, false, "", "notApplicable"),
				),
			},
			{Config: updated, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig:   startFailure,
				Config:      updated,
				Destroy:     true,
				ExpectError: progressError("remove"),
			},
			{
				PreConfig: func() {
					assertFailedDetach()
					// A Destroy step with Check performs the normal planned refresh and
					// one additional framework refresh before invoking Delete.
					startRecovery(2)
				},
				Config:  updated,
				Destroy: true,
				Check: resource.ComposeTestCheckFunc(
					assertRecovery(false, true),
					checkVRFsAbsent(client, fabric, vrfName),
				),
			},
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
	queryPath := attachmentPath + "/query"
	deployPath := fabricPath + "/vrfActions/deploy"
	var loseDeployResponse atomic.Bool
	var loseDetachResponse atomic.Bool
	var countDeployResponses atomic.Bool
	var countDetachResponses atomic.Bool
	var deployResponses atomic.Int32
	var detachResponses atomic.Int32
	var deployTimesMu sync.Mutex
	deployTimes := make([]time.Time, 0, 2)

	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if countDeployResponses.Load() && req.Method == http.MethodPost && req.URL.EscapedPath() == deployPath {
			deployTimesMu.Lock()
			deployTimes = append(deployTimes, time.Now())
			deployTimesMu.Unlock()
		}
		return false
	}, func(resp *http.Response) error {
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
		case queryPath:
			if countDeployResponses.Load() && deployResponses.Load() == 1 && resp.StatusCode == http.StatusOK {
				return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
					attachments, _ := envelope["attachments"].([]any)
					for _, raw := range attachments {
						attachment, _ := raw.(map[string]any)
						if attachment["vrfName"] == vrfName && attachment["switchId"] == switchID {
							attachment["attach"] = true
							attachment["status"] = "pending"
						}
					}
					return nil
				})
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
			if loseDeployResponse.Load() || attempts != 2 {
				return fmt.Errorf("ambiguous deployment recovery used %d submissions; expected two with the first response lost", attempts)
			}
			deployTimesMu.Lock()
			times := append([]time.Time(nil), deployTimes...)
			deployTimesMu.Unlock()
			if len(times) != 2 || times[1].Sub(times[0]) < 49*time.Second {
				return fmt.Errorf("ambiguous deployment was resubmitted before the 49-second gate: %v", times)
			}
			return nil
		},
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list."+switchID+".attach_state", "deployed"),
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
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list.%", "0"),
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
					deployTimesMu.Lock()
					deployTimes = deployTimes[:0]
					deployTimesMu.Unlock()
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

func TestAccVrfsResourceCreateDeployWarningRetryScope(t *testing.T) {
	testAccVrfsResourceCreateDeployWarningRetryScope(t, false)
}

func TestAccVrfsResourceCreateDeployWarningRetryRootScope(t *testing.T) {
	testAccVrfsResourceCreateDeployWarningRetryScope(t, true)
}

func testAccVrfsResourceCreateDeployWarningRetryScope(t *testing.T, rootDeploy bool) {
	t.Helper()
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	failedName := "TF_ACC_VRF_DEP_WARN_A_" + suffix
	siblingName := "TF_ACC_VRF_DEP_WARN_B_" + suffix
	configuredSentinel := "TF_ACC_LOG_CONFIG_" + suffix
	freeformSentinel := "! TF_ACC_LOG_FREEFORM_" + suffix
	secretSentinel := "TfAccLog" + acctest.RandStringFromCharSet(24, acctest.CharSetAlphaNum)
	t.Setenv("TF_VAR_vrf_bgp_password", secretSentinel)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	removePath := fabricPath + "/vrfActions/remove"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	var rejectFailedScope atomic.Bool
	var rejectedPreviews atomic.Int32
	var definitionCreates atomic.Int32
	var definitionPUTs atomic.Int32
	var definitionRemoves atomic.Int32
	var countMu sync.Mutex
	previewCounts := make(map[string]int)
	deployCounts := make(map[string]int)
	resetCounts := func() {
		countMu.Lock()
		defer countMu.Unlock()
		clear(previewCounts)
		clear(deployCounts)
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if req.Method == http.MethodPost && req.URL.EscapedPath() == createPath {
			definitionCreates.Add(1)
			return false
		}
		if req.Method == http.MethodPost && req.URL.EscapedPath() == removePath {
			definitionRemoves.Add(1)
			return false
		}
		if req.Method == http.MethodPut && strings.HasPrefix(req.URL.EscapedPath(), createPath+"/") {
			definitionPUTs.Add(1)
			return false
		}
		if req.Method != http.MethodPost ||
			(req.URL.EscapedPath() != previewPath && req.URL.EscapedPath() != deployPath) {
			return false
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return false
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		var scope struct {
			VRFNames []string `json:"vrfNames"`
		}
		if json.Unmarshal(body, &scope) != nil || len(scope.VRFNames) != 1 {
			return false
		}
		name := scope.VRFNames[0]
		countMu.Lock()
		if req.URL.EscapedPath() == previewPath {
			previewCounts[name]++
		} else {
			deployCounts[name]++
		}
		countMu.Unlock()
		if req.URL.EscapedPath() == previewPath && name == failedName && rejectFailedScope.CompareAndSwap(true, false) {
			rejectedPreviews.Add(1)
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]any{"message": "injected first-create deployment rejection"})
			return true
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	diagnosticLogMask := filepath.Join(t.TempDir(), "%s.log")
	diagnosticLogPath := fmt.Sprintf(diagnosticLogMask, strings.ReplaceAll(t.Name(), "/", "__"))
	t.Setenv("TF_ACC_LOG", "DEBUG")
	t.Setenv("TF_LOG", "DEBUG")
	t.Setenv("TF_LOG_PATH_MASK", diagnosticLogMask)

	attachments := map[string]resource_vrfs.NDFCAttachListValue{switchID: {FreeformConfig: freeformSentinel}}
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabric, rootDeploy, map[string]resource_vrfs.NDFCVrfsValue{
		failedName: {
			CoreData:   resource_vrfs.NDFCCoreDataValue{VrfDescription: configuredSentinel},
			Deploy:     !rootDeploy,
			AttachList: attachments,
		},
		siblingName: {
			CoreData:   resource_vrfs.NDFCCoreDataValue{VrfDescription: "Create deploy warning sibling"},
			Deploy:     !rootDeploy,
			AttachList: attachments,
		},
	})
	if !helper.UpdateVrf(&model, failedName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.BgpPassword = secretSentinel
		vrf.FabricData.BgpPasswordType = "type6"
	}) {
		t.Fatal("failed to configure the deployment log-contract credential")
	}
	var stepCount int
	config := vrfsConfigForStep(t, &stepCount, map[string]string{
		"RscName": "attachment_crud", "UseProviderVariables": "true",
	}, model)
	checkDeployFlags := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "deploy", strconv.FormatBool(rootDeploy)),
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+failedName+".deploy", strconv.FormatBool(!rootDeploy)),
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+siblingName+".deploy", strconv.FormatBool(!rootDeploy)),
	)
	checkFirstApply := func(_ *terraform.State) error {
		countMu.Lock()
		defer countMu.Unlock()
		if rejectedPreviews.Load() != 1 {
			return fmt.Errorf("first create rejected %d target previews; expected one", rejectedPreviews.Load())
		}
		if previewCounts[failedName] != 1 || deployCounts[failedName] != 0 {
			return fmt.Errorf("failed create scope submitted preview/deploy %d/%d; expected 1/0", previewCounts[failedName], deployCounts[failedName])
		}
		if previewCounts[siblingName] != 1 || deployCounts[siblingName] != 1 {
			return fmt.Errorf("sibling create scope submitted preview/deploy %d/%d; expected 1/1", previewCounts[siblingName], deployCounts[siblingName])
		}
		if creates, puts, removes := definitionCreates.Load(), definitionPUTs.Load(), definitionRemoves.Load(); creates != 1 || puts != 0 || removes != 0 {
			return fmt.Errorf("first create sent definition create/PUT/remove %d/%d/%d; expected 1/0/0", creates, puts, removes)
		}
		return nil
	}
	checkRetry := func(_ *terraform.State) error {
		countMu.Lock()
		defer countMu.Unlock()
		if previewCounts[failedName] != 1 || deployCounts[failedName] != 1 {
			return fmt.Errorf("failed scope retry submitted preview/deploy %d/%d; expected 1/1", previewCounts[failedName], deployCounts[failedName])
		}
		if previewCounts[siblingName] != 0 || deployCounts[siblingName] != 0 {
			return fmt.Errorf("successful sibling was retried: preview/deploy %d/%d", previewCounts[siblingName], deployCounts[siblingName])
		}
		if creates, puts, removes := definitionCreates.Load(), definitionPUTs.Load(), definitionRemoves.Load(); creates != 0 || puts != 0 || removes != 0 {
			return fmt.Errorf("deploy retry mutated definitions: creates=%d puts=%d removes=%d", creates, puts, removes)
		}
		return nil
	}
	checkLogContract := func() {
		logData, err := os.ReadFile(diagnosticLogPath)
		if err != nil {
			t.Fatalf("read first-create deployment warning log: %v", err)
		}
		for _, message := range []string{
			"Completed nd_vrfs CRUD operation",
			"Admitting attachment deployment group",
			"Acquired attachment convergence workflow reservation",
			"Acquired VRF attachment deployment lock",
			"Attachment deployment convergence completed",
			"VRF mutation completed with partial remote progress",
			"VRF attachment deployment did not converge",
			"VRF Attachment Deployment Did Not Converge",
		} {
			if !bytes.Contains(logData, []byte(message)) {
				t.Fatalf("deployment log contract omitted %q", message)
			}
		}
		for _, sentinel := range []string{configuredSentinel, freeformSentinel, secretSentinel} {
			if bytes.Contains(logData, []byte(sentinel)) {
				t.Fatal("deployment log contract exposed a configured, freeform, or secret sentinel value")
			}
		}
		for _, line := range bytes.Split(logData, []byte("\n")) {
			if !bytes.Contains(line, []byte("VRF mutation completed with partial remote progress")) {
				continue
			}
			for _, field := range []string{"accepted", "failed", "not_attempted"} {
				// Terraform can emit either JSON or text for structured provider logs.
				count := regexp.MustCompile(`(?:"` + field + `"\s*:\s*|\b` + field + `=)[0-9]+`)
				if !count.Match(line) {
					t.Fatalf("partial-progress warning omitted structured field %s", field)
				}
			}
			return
		}
		t.Fatal("deployment log contract omitted the structured partial-progress warning")
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, failedName, siblingName),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					resetCounts()
					rejectedPreviews.Store(0)
					rejectFailedScope.Store(true)
				},
				Config:             config,
				ExpectNonEmptyPlan: true,
				Check: resource.ComposeTestCheckFunc(
					checkFirstApply,
					checkDeployFlags,
					checkVRFDefinition(client, fabric, failedName, configuredSentinel),
					checkVRFDefinition(client, fabric, siblingName, "Create deploy warning sibling"),
				),
			},
			{
				PreConfig: func() {
					checkLogContract()
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				PreConfig: func() {
					if creates, puts, removes := definitionCreates.Load(), definitionPUTs.Load(), definitionRemoves.Load(); creates != 1 || puts != 0 || removes != 0 {
						t.Fatalf("immediate retry plan mutated definitions: creates=%d puts=%d removes=%d", creates, puts, removes)
					}
					resetCounts()
					rejectFailedScope.Store(false)
					definitionCreates.Store(0)
					definitionPUTs.Store(0)
					definitionRemoves.Store(0)
				},
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					checkRetry,
					checkDeployFlags,
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceDeploymentTimeoutRetry(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_DEP_TIMEOUT_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := attachmentPath + "/query"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	var holdPending atomic.Bool
	var timeoutWindow atomic.Bool
	var recoveryWindow atomic.Bool
	var previewCount atomic.Int32
	var deployCount atomic.Int32
	var invalidScopes atomic.Int32
	var recoveryPreviewCount atomic.Int32
	var recoveryDeployCount atomic.Int32
	var recoveryInvalidScopes atomic.Int32

	pendingBody, err := json.Marshal(map[string]any{
		"attachments": []map[string]any{{
			"vrfName": vrfName, "switchId": switchID, "attach": true, "status": "pending",
			"errorMessage": "injected controller deployment detail",
			"extraConfig":  "", "instanceValues": map[string]any{},
		}},
		"meta": map[string]any{"counts": map[string]int{"remaining": 0, "total": 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		if req.Method == http.MethodPost && requestPath == attachmentPath && holdPending.Load() {
			var payload struct {
				Attachments []struct {
					VRFName  string `json:"vrfName"`
					SwitchID string `json:"switchId"`
					Attach   *bool  `json:"attach"`
				} `json:"attachments"`
			}
			body, readErr := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			if readErr == nil && json.Unmarshal(body, &payload) == nil {
				for _, attachment := range payload.Attachments {
					if attachment.VRFName == vrfName && attachment.SwitchID == switchID &&
						attachment.Attach != nil && !*attachment.Attach {
						holdPending.Store(false)
						break
					}
				}
			}
			return false
		}
		if req.Method == http.MethodPost && requestPath == queryPath && holdPending.Load() {
			replace := true
			var query struct {
				VRFNames []string `json:"vrfNames"`
			}
			body, readErr := io.ReadAll(req.Body)
			if readErr != nil || json.Unmarshal(body, &query) != nil || len(query.VRFNames) != 1 || query.VRFNames[0] != vrfName {
				replace = false
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			if replace {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(pendingBody)
				return true
			}
			return false
		}
		timeoutActive := timeoutWindow.Load()
		recoveryActive := recoveryWindow.Load()
		if (!timeoutActive && !recoveryActive) || req.Method != http.MethodPost ||
			(requestPath != previewPath && requestPath != deployPath) {
			return false
		}
		body, readErr := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		var scope struct {
			VRFNames  []string `json:"vrfNames"`
			SwitchIDs []string `json:"switchIds"`
		}
		invalidScope := readErr != nil || json.Unmarshal(body, &scope) != nil ||
			len(scope.VRFNames) != 1 || scope.VRFNames[0] != vrfName ||
			len(scope.SwitchIDs) != 1 || scope.SwitchIDs[0] != switchID
		if recoveryActive {
			if invalidScope {
				recoveryInvalidScopes.Add(1)
			}
			if requestPath == previewPath {
				recoveryPreviewCount.Add(1)
			} else {
				recoveryDeployCount.Add(1)
			}
		} else {
			if invalidScope {
				invalidScopes.Add(1)
			}
			if requestPath == previewPath {
				previewCount.Add(1)
			} else {
				deployCount.Add(1)
			}
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	pendingModel := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, false)
	deployedModel := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, true)
	pending := vrfsConfigForStep(t, &stepCount, configMap, pendingModel)
	deployed := vrfsConfigForStep(t, &stepCount, configMap, deployedModel)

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
					previewCount.Store(0)
					deployCount.Store(0)
					invalidScopes.Store(0)
					holdPending.Store(true)
					timeoutWindow.Store(true)
				},
				Config:      deployed,
				ExpectError: regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern("attachments did not converge within 2m0s after 3 submission attempts") + `.*` + vrfsWrappedDiagnosticPattern("injected controller deployment detail")),
			},
			{
				PreConfig: func() {
					if previews, deploys := previewCount.Load(), deployCount.Load(); previews != 3 || deploys != 3 {
						t.Fatalf("deployment timeout submitted preview/deploy %d/%d times; expected 3/3", previews, deploys)
					}
					if count := invalidScopes.Load(); count != 0 {
						t.Fatalf("deployment timeout sent %d non-exact scopes", count)
					}
					recoveryPreviewCount.Store(0)
					recoveryDeployCount.Store(0)
					recoveryInvalidScopes.Store(0)
					timeoutWindow.Store(false)
					recoveryWindow.Store(true)
					holdPending.Store(false)
				},
				Config: deployed,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						recoveryWindow.Store(false)
						if previews, deploys := recoveryPreviewCount.Load(), recoveryDeployCount.Load(); previews != 1 || deploys != 1 {
							return fmt.Errorf("deployment timeout recovery submitted preview/deploy %d/%d times; expected a fresh exact-scope 1/1 pair", previews, deploys)
						}
						if count := recoveryInvalidScopes.Load(); count != 0 {
							return fmt.Errorf("deployment timeout recovery sent %d non-exact scopes", count)
						}
						return nil
					},
					resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list."+switchID+".attach_state", "deployed"),
					checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "deployed"),
				),
			},
			{Config: deployed, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceTRMUpdateSafety(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF TRM update-safety acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_TRM_SAFE_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	definitionPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/vrfs/" + url.PathEscape(vrfName)
	const (
		trmProxyNormal int32 = iota
		trmProxyActiveRP
		trmProxyNoRP
	)
	var proxyMode atomic.Int32
	var putRequests atomic.Int32
	var capturedPUT atomic.Value
	capturedPUT.Store([]byte{})
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if req.Method != http.MethodPut {
			return false
		}
		if req.URL.EscapedPath() != definitionPath {
			t.Logf("TRM safety proxy rejected unexpected PUT path %q", req.URL.EscapedPath())
			http.Error(w, "unexpected TRM safety PUT path", http.StatusConflict)
			return true
		}
		requestCount := putRequests.Add(1)
		if proxyMode.Load() != trmProxyActiveRP {
			http.Error(w, fmt.Sprintf("unexpected TRM safety PUT %d in proxy mode %d", requestCount, proxyMode.Load()), http.StatusConflict)
			return true
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			http.Error(w, "could not capture VRF update", http.StatusBadGateway)
			return true
		}
		capturedPUT.Store(append([]byte(nil), body...))
		proxyMode.Store(trmProxyNoRP)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
		return true
	}, func(resp *http.Response) error {
		mode := proxyMode.Load()
		if mode == trmProxyNormal || resp.StatusCode != http.StatusOK ||
			resp.Request.Method != http.MethodGet || resp.Request.URL.EscapedPath() != definitionPath {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			fabricData, _ := definition["fabricData"].(map[string]any)
			if fabricData == nil {
				fabricData = make(map[string]any)
				definition["fabricData"] = fabricData
			}
			trmData, _ := fabricData["trmData"].(map[string]any)
			if trmData == nil {
				trmData = make(map[string]any)
				fabricData["trmData"] = trmData
			}
			switch mode {
			case trmProxyActiveRP:
				trmData["ipv4Trm"] = true
				trmData["v4RpAbsent"] = false
				trmData["v4RpExternal"] = true
				trmData["v4RpAddress"] = "192.0.2.20"
				trmData["ipv6Trm"] = true
				trmData["v6RpAbsent"] = false
				trmData["v6RpExternal"] = true
				trmData["v6RpAddress"] = "2001:db8::20"
				trmData["loopbackNumber"] = 77
				trmData["l3VniMulticastGroup"] = "239.1.1.20"
			case trmProxyNoRP:
				coreData, _ := definition["coreData"].(map[string]any)
				if coreData == nil {
					coreData = make(map[string]any)
					definition["coreData"] = coreData
				}
				coreData["vrfDescription"] = "TRM safety no-RP update"
				trmData["ipv4Trm"] = true
				trmData["v4RpAbsent"] = true
				trmData["v4RpExternal"] = false
				trmData["ipv6Trm"] = true
				trmData["v6RpAbsent"] = true
				trmData["loopbackNumber"] = 77
				trmData["l3VniMulticastGroup"] = "239.1.1.20"
				delete(trmData, "v4RpAddress")
				delete(trmData, "v6RpExternal")
				delete(trmData, "v6RpAddress")
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	baseModel := vrfsDefinitionModel(fabric, map[string]string{vrfName: "TRM safety baseline"})
	noRPModel := vrfsDefinitionModel(fabric, map[string]string{vrfName: "TRM safety no-RP update"})
	if !helper.UpdateVrf(&noRPModel, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.TrmData.Trm = boolPtr(true)
		vrf.FabricData.TrmData.NoRp = boolPtr(true)
		vrf.FabricData.TrmData.Ipv6Trm = boolPtr(true)
		vrf.FabricData.TrmData.Ipv6NoRp = boolPtr(true)
		vrf.FabricData.TrmData.UnderlayMulticastAddress = "239.1.1.20"
	}) {
		t.Fatal("failed to configure the no-RP transition model")
	}
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	base := vrfsConfigForStep(t, &stepCount, configMap, baseModel)
	noRP := vrfsConfigForStep(t, &stepCount, configMap, noRPModel)
	checkNoRPPayload := func(_ *terraform.State) error {
		if putRequests.Load() != 1 {
			return fmt.Errorf("expected one intercepted no-RP definition PUT, got %d", putRequests.Load())
		}
		body, _ := capturedPUT.Load().([]byte)
		var request map[string]any
		if len(body) == 0 || json.Unmarshal(body, &request) != nil {
			return fmt.Errorf("captured no-RP definition PUT was malformed")
		}
		fabricData, _ := request["fabricData"].(map[string]any)
		trmData, _ := fabricData["trmData"].(map[string]any)
		if trmData == nil {
			return fmt.Errorf("captured no-RP definition PUT omitted trmData")
		}
		for _, field := range []string{"v4RpAddress", "v4RpExternal", "v6RpAddress", "v6RpExternal"} {
			if _, present := trmData[field]; present {
				return fmt.Errorf("captured no-RP definition PUT retained stale field %s", field)
			}
		}
		if trmData["v4RpAbsent"] != true || trmData["v6RpAbsent"] != true ||
			fmt.Sprint(trmData["loopbackNumber"]) != "77" || trmData["l3VniMulticastGroup"] != "239.1.1.20" {
			return fmt.Errorf("captured no-RP definition PUT did not preserve the intended TRM fields")
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{Config: base, Check: checkVRFDefinition(client, fabric, vrfName, "TRM safety baseline")},
			{
				PreConfig: func() {
					putRequests.Store(0)
					capturedPUT.Store([]byte{})
					proxyMode.Store(trmProxyActiveRP)
				},
				Config: noRP,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *noRPModel, path.Empty()),
					checkNoRPPayload,
				),
			},
			{Config: noRP, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceAttachmentResponseSafety(t *testing.T) {
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_ATTACH_SAFE_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	queryPath := fabricPath + "/vrfAttachments/query"
	const (
		attachmentProxyNormal int32 = iota
		attachmentProxyPeerMetadata
		attachmentProxyUnclassifiedPeer
		attachmentProxyDetachedUnknown
	)
	var proxyMode atomic.Int32
	var unclassifiedPeerWrites atomic.Int32
	var capturedAttachmentWrite atomic.Value
	capturedAttachmentWrite.Store([]byte{})
	attachmentPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/vrfAttachments"
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		mode := proxyMode.Load()
		requestPath := req.URL.EscapedPath()
		if mode == attachmentProxyUnclassifiedPeer && req.Method == http.MethodPost &&
			strings.HasPrefix(requestPath, fabricPath+"/") && requestPath != queryPath {
			unclassifiedPeerWrites.Add(1)
		}
		if mode != attachmentProxyPeerMetadata || req.Method != http.MethodPost || req.URL.EscapedPath() != attachmentPath {
			return false
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return false
		}
		capturedAttachmentWrite.Store(append([]byte(nil), body...))
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		mode := proxyMode.Load()
		if mode == attachmentProxyNormal || resp.StatusCode != http.StatusOK ||
			resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != queryPath {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			rows, _ := envelope["attachments"].([]any)
			for _, raw := range rows {
				row, _ := raw.(map[string]any)
				if row == nil || row["vrfName"] != vrfName || row["switchId"] != switchID {
					continue
				}
				switch mode {
				case attachmentProxyPeerMetadata:
					row["peerSwitchId"] = "TF_ACC_RESPONSE_ONLY_PEER"
				case attachmentProxyUnclassifiedPeer:
					rows = append(rows, map[string]any{
						"vrfName": vrfName, "switchId": "TF_ACC_UNCLASSIFIED_PEER",
						"peerSwitchId": switchID, "attach": true, "status": "pending",
						"instanceValues": map[string]any{},
					})
					envelope["attachments"] = rows
					for _, metadataKey := range []string{"meta", "metadata"} {
						metadata, _ := envelope[metadataKey].(map[string]any)
						counts, _ := metadata["counts"].(map[string]any)
						if counts != nil {
							counts["total"] = len(rows)
							counts["remaining"] = 0
						}
					}
				case attachmentProxyDetachedUnknown:
					row["attach"] = false
					row["status"] = "pending"
					instanceValues, _ := row["instanceValues"].(map[string]any)
					if instanceValues == nil {
						instanceValues = make(map[string]any)
						row["instanceValues"] = instanceValues
					}
					instanceValues["futureWritableFlag"] = false
				}
				return nil
			}
			return fmt.Errorf("attachment query did not contain %q/%q", vrfName, switchID)
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	model := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, false)
	updatedModel := vrfsAttachmentModel(fabric, vrfName, switchID, true, "! response metadata update", false, false)
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	config := vrfsConfigForStep(t, &stepCount, configMap, model)
	updatedConfig := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	checkWriteExcludedPeer := func(_ *terraform.State) error {
		body, _ := capturedAttachmentWrite.Load().([]byte)
		var payload struct {
			Attachments []map[string]any `json:"attachments"`
		}
		if len(body) == 0 || json.Unmarshal(body, &payload) != nil || len(payload.Attachments) != 1 {
			return fmt.Errorf("captured attachment update payload was malformed")
		}
		if _, present := payload.Attachments[0]["peerSwitchId"]; present {
			return fmt.Errorf("attachment update echoed response-only peerSwitchId")
		}
		return nil
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "pending"),
				),
			},
			{
				PreConfig:          func() { proxyMode.Store(attachmentProxyPeerMetadata) },
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				PreConfig: func() {
					capturedAttachmentWrite.Store([]byte{})
					proxyMode.Store(attachmentProxyPeerMetadata)
				},
				Config: updatedConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *updatedModel, path.Empty()),
					checkWriteExcludedPeer,
					checkVRFAttachment(client, fabric, vrfName, switchID, true, "! response metadata update", "pending"),
				),
			},
			{
				PreConfig: func() {
					unclassifiedPeerWrites.Store(0)
					proxyMode.Store(attachmentProxyUnclassifiedPeer)
				},
				Config:      updatedConfig,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`unclassified peer row`),
			},
			{
				PreConfig: func() {
					if count := unclassifiedPeerWrites.Load(); count != 0 {
						t.Fatalf("unclassified peer read sent %d mutating requests", count)
					}
					proxyMode.Store(attachmentProxyDetachedUnknown)
				},
				Config:      updatedConfig,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`instanceValues\.futureWritableFlag`),
			},
			{
				PreConfig:          func() { proxyMode.Store(attachmentProxyNormal) },
				Config:             updatedConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceDefinitionResponseSafety(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF response-safety acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_STATUS_SAFE_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	definitionPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/vrfs/" + url.PathEscape(vrfName)
	const (
		definitionStatusNormal int32 = iota
		definitionStatusMalformed
		definitionStatusMissing
		definitionStatusUnknown
	)
	var proxyMode atomic.Int32
	var mutationGuard atomic.Bool
	var rejectedMutations atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if mutationGuard.Load() && (req.Method == http.MethodPut || req.Method == http.MethodDelete ||
			(req.Method == http.MethodPost && !strings.HasSuffix(req.URL.EscapedPath(), "/vrfAttachments/query"))) {
			rejectedMutations.Add(1)
		}
		return false
	}, func(resp *http.Response) error {
		if resp.StatusCode != http.StatusOK || resp.Request.Method != http.MethodGet ||
			resp.Request.URL.EscapedPath() != definitionPath {
			return nil
		}
		mode := proxyMode.Load()
		if mode == definitionStatusNormal || !proxyMode.CompareAndSwap(mode, definitionStatusNormal) {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			switch mode {
			case definitionStatusMalformed:
				definition["vrfStatus"] = map[string]any{"unexpected": true}
			case definitionStatusMissing:
				delete(definition, "vrfStatus")
			case definitionStatusUnknown:
				definition["vrfStatus"] = "futureStatus"
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	model := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Definition response safety"})
	var stepCount int
	config := vrfsConfigForStep(t, &stepCount, map[string]string{
		"RscName": "definition_crud", "UseProviderVariables": "true",
	}, model)
	setMode := func(mode int32, preceding string) func() {
		return func() {
			if count := rejectedMutations.Swap(0); count != 0 {
				t.Fatalf("%s sent %d mutating requests", preceding, count)
			}
			mutationGuard.Store(mode != definitionStatusNormal)
			proxyMode.Store(mode)
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFDefinition(client, fabric, vrfName, "Definition response safety"),
				),
			},
			{
				PreConfig:   setMode(definitionStatusMalformed, "baseline"),
				Config:      config,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern("response field vrfStatus was malformed")),
			},
			{
				PreConfig:   setMode(definitionStatusMissing, "malformed vrfStatus"),
				Config:      config,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(`returned unsupported vrfStatus ""`)),
			},
			{
				PreConfig:   setMode(definitionStatusUnknown, "missing vrfStatus"),
				Config:      config,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(`returned unsupported vrfStatus "futureStatus"`)),
			},
			{
				PreConfig:          setMode(definitionStatusNormal, "unknown vrfStatus"),
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceBGPCredentialReadSafety(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF BGP read-safety acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	secret := "TfAcc" + acctest.RandStringFromCharSet(24, acctest.CharSetAlphaNum)
	remoteSecret := "TfRemote" + acctest.RandStringFromCharSet(20, acctest.CharSetAlphaNum)
	siblingRemoteSecret := "TfSibling" + acctest.RandStringFromCharSet(20, acctest.CharSetAlphaNum)
	sparseSecret := "TfSparse" + acctest.RandStringFromCharSet(20, acctest.CharSetAlphaNum)
	rotatedSecret := "TfRot" + acctest.RandStringFromCharSet(24, acctest.CharSetAlphaNum)
	timeoutSecret := "TfTimeout" + acctest.RandStringFromCharSet(20, acctest.CharSetAlphaNum)
	t.Setenv("TF_VAR_vrf_bgp_password", secret)
	diagnosticLogMask := filepath.Join(t.TempDir(), "%s.log")
	diagnosticLogPath := fmt.Sprintf(diagnosticLogMask, strings.ReplaceAll(t.Name(), "/", "__"))
	t.Setenv("TF_ACC_LOG", "ERROR")
	t.Setenv("TF_LOG", "ERROR")
	t.Setenv("TF_LOG_PATH_MASK", diagnosticLogMask)
	registerVRFSecretLogScan(t, diagnosticLogPath, secret, remoteSecret, siblingRemoteSecret, sparseSecret, rotatedSecret, timeoutSecret)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_BGP_SAFE_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	siblingName := "TF_ACC_VRF_BGP_SIB_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	definitionPath := fabricPath + "/vrfs/" + url.PathEscape(vrfName)
	siblingDefinitionPath := fabricPath + "/vrfs/" + url.PathEscape(siblingName)
	attachmentQueryPath := fabricPath + "/vrfAttachments/query"
	const (
		credentialReadNormal int32 = iota
		credentialReadConcealedSameType
		credentialReadChangedType
		credentialReadBothAbsent
		credentialMutationAuthoritativeBaseline
		credentialMutationSparsePassword
		credentialMutationChangedType
		credentialMutationBothAbsent
		credentialMutationExplicitReplacement
		credentialMutationRequestTimeout
	)
	var proxyMode atomic.Int32
	var putRequests atomic.Int32
	var siblingPUTRequests atomic.Int32
	var injectedMutationReads atomic.Int32
	var mutationReadArmed atomic.Bool
	var mutationInjectionRequired atomic.Bool
	var mutationApplyPhase atomic.Bool
	var targetAttachmentQuerySeen atomic.Bool
	var siblingAttachmentQuerySeen atomic.Bool
	var siblingMutationReads atomic.Int32
	var siblingMutationArmed atomic.Bool
	var authoritativePayloadMatched atomic.Bool
	var authoritativePrePUTInjected atomic.Bool
	var authoritativePostPUTPending atomic.Bool
	var authoritativePostPUTInjected atomic.Bool
	var sparsePayloadMatched atomic.Bool
	var timeoutPayloadMatched atomic.Bool
	var timeoutReturned atomic.Bool
	var timeoutRecoveryInjected atomic.Bool
	usesMutationReadWindow := func(mode int32) bool {
		return mode == credentialMutationAuthoritativeBaseline || mode == credentialMutationChangedType || mode == credentialMutationBothAbsent ||
			mode == credentialMutationExplicitReplacement
	}
	armMutationRead := vrfsPlanCheckFunc(func() {
		mutationReadArmed.Store(false)
		mutationInjectionRequired.Store(true)
		mutationApplyPhase.Store(true)
		targetAttachmentQuerySeen.Store(false)
		siblingAttachmentQuerySeen.Store(false)
	})
	t.Cleanup(func() {
		if mutationInjectionRequired.Load() {
			t.Error("acceptance fixture did not inject the required Update-time credential read")
		}
	})
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		mode := proxyMode.Load()
		if usesMutationReadWindow(mode) && mutationApplyPhase.Load() && req.Method == http.MethodPost &&
			req.URL.EscapedPath() == attachmentQueryPath {
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			if err != nil {
				t.Errorf("acceptance fixture could not read an Update attachment query: %v", err)
				return false
			}
			var payload struct {
				VRFNames []string `json:"vrfNames"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Errorf("acceptance fixture could not decode an Update attachment query: %v", err)
				return false
			}
			for _, name := range payload.VRFNames {
				switch name {
				case vrfName:
					targetAttachmentQuerySeen.Store(true)
				case siblingName:
					siblingAttachmentQuerySeen.Store(true)
				}
			}
			if targetAttachmentQuerySeen.Load() && siblingAttachmentQuerySeen.Load() {
				// queryManagedAttachments has now scanned every managed definition.
				// The next target GET is Update's final credential re-read before PUT.
				mutationReadArmed.Store(true)
			}
		}
		if req.Method == http.MethodPut && req.URL.EscapedPath() == siblingDefinitionPath {
			siblingPUTRequests.Add(1)
		}
		if req.Method == http.MethodPut && req.URL.EscapedPath() == definitionPath {
			putRequests.Add(1)
			if usesMutationReadWindow(mode) && mutationInjectionRequired.Load() {
				t.Errorf("acceptance fixture reached the target definition PUT before injecting the mutation-time credential read")
				writeVRFsProxyJSON(w, http.StatusInternalServerError, map[string]any{
					"message": "acceptance fixture missed mutation-time credential injection",
				})
				return true
			}
			if mode == credentialMutationAuthoritativeBaseline {
				// Arm sibling drift only after the target PUT starts so the drift is
				// first observed by the provider's final all-VRF readback.
				siblingMutationArmed.Store(true)
				authoritativePostPUTPending.Store(true)
			}
			if mode == credentialMutationAuthoritativeBaseline || mode == credentialMutationSparsePassword ||
				mode == credentialMutationRequestTimeout {
				body, err := io.ReadAll(req.Body)
				if err != nil {
					return false
				}
				req.Body = io.NopCloser(bytes.NewReader(body))
				req.ContentLength = int64(len(body))
				var payload struct {
					FabricData struct {
						Password     string `json:"bgpPassword"`
						PasswordType string `json:"bgpPasswordKeyType"`
					} `json:"fabricData"`
				}
				if json.Unmarshal(body, &payload) == nil {
					switch mode {
					case credentialMutationAuthoritativeBaseline:
						authoritativePayloadMatched.Store(payload.FabricData.Password == remoteSecret && payload.FabricData.PasswordType == "type6")
					case credentialMutationSparsePassword:
						sparsePayloadMatched.Store(payload.FabricData.Password == sparseSecret && payload.FabricData.PasswordType == "type6")
					case credentialMutationRequestTimeout:
						timeoutPayloadMatched.Store(payload.FabricData.Password == timeoutSecret && payload.FabricData.PasswordType == "type6")
					}
				}
			}
			if mode == credentialReadConcealedSameType || mode == credentialReadBothAbsent {
				writeVRFsProxyJSON(w, http.StatusConflict, map[string]any{"message": "unexpected definition PUT"})
				return true
			}
		}
		return false
	}, func(resp *http.Response) error {
		mode := proxyMode.Load()
		if mode == credentialMutationRequestTimeout && resp.Request.Method == http.MethodPut &&
			resp.Request.URL.EscapedPath() == definitionPath && resp.StatusCode >= http.StatusOK &&
			resp.StatusCode < http.StatusMultipleChoices {
			timeoutReturned.Store(true)
			replaceVRFsProxyResponse(resp, http.StatusRequestTimeout, []byte(`{"message":"injected request timeout"}`))
			return nil
		}
		if resp.StatusCode != http.StatusOK || resp.Request.Method != http.MethodGet {
			return nil
		}
		if resp.Request.URL.EscapedPath() == siblingDefinitionPath && siblingMutationArmed.Load() {
			siblingMutationReads.Add(1)
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				fabricData, _ := definition["fabricData"].(map[string]any)
				if fabricData == nil {
					return fmt.Errorf("definition response omitted fabricData")
				}
				fabricData["bgpPassword"] = siblingRemoteSecret
				fabricData["bgpPasswordKeyType"] = "type6"
				return nil
			})
		}
		if mode == credentialReadNormal || resp.Request.URL.EscapedPath() != definitionPath {
			return nil
		}
		switch mode {
		case credentialMutationAuthoritativeBaseline:
			if mutationReadArmed.CompareAndSwap(true, false) {
				mutationApplyPhase.Store(false)
				mutationInjectionRequired.Store(false)
				authoritativePrePUTInjected.Store(true)
			} else if authoritativePostPUTPending.CompareAndSwap(true, false) {
				authoritativePostPUTInjected.Store(true)
			} else {
				return nil
			}
			injectedMutationReads.Add(1)
		case credentialMutationSparsePassword:
			return nil
		case credentialMutationRequestTimeout:
			if !timeoutReturned.Load() || !timeoutRecoveryInjected.CompareAndSwap(false, true) {
				return nil
			}
			injectedMutationReads.Add(1)
			replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"injected recovery outage"}`))
			return nil
		case credentialMutationChangedType, credentialMutationBothAbsent, credentialMutationExplicitReplacement:
			// PreApply excludes ordinary Refresh. Seeing both query payloads then
			// distinguishes this final mutation re-read from Update's preflight scan.
			if !mutationReadArmed.CompareAndSwap(true, false) {
				return nil
			}
			mutationApplyPhase.Store(false)
			mutationInjectionRequired.Store(false)
			injectedMutationReads.Add(1)
		}
		return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			fabricData, _ := definition["fabricData"].(map[string]any)
			if fabricData == nil {
				return fmt.Errorf("definition response omitted fabricData")
			}
			switch mode {
			case credentialMutationAuthoritativeBaseline:
				fabricData["bgpPasswordKeyType"] = "type6"
				if authoritativePrePUTInjected.Load() && !authoritativePostPUTInjected.Load() {
					fabricData["bgpPassword"] = remoteSecret
				} else {
					fabricData["bgpPassword"] = ""
				}
			case credentialReadConcealedSameType:
				fabricData["bgpPassword"] = ""
				fabricData["bgpPasswordKeyType"] = "type6"
			case credentialReadChangedType, credentialMutationChangedType:
				fabricData["bgpPassword"] = ""
				fabricData["bgpPasswordKeyType"] = "type7"
			case credentialReadBothAbsent, credentialMutationBothAbsent, credentialMutationExplicitReplacement:
				delete(fabricData, "bgpPassword")
				delete(fabricData, "bgpPasswordKeyType")
			case credentialMutationRequestTimeout:
				fabricData["bgpPassword"] = ""
				fabricData["bgpPasswordKeyType"] = "type6"
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	withSibling := func(description string) map[string]string {
		return map[string]string{
			vrfName:     description,
			siblingName: "BGP credential unchanged sibling",
		}
	}
	model := vrfsDefinitionModel(fabric, withSibling("BGP credential read safety"))
	for _, name := range []string{vrfName, siblingName} {
		if !helper.UpdateVrf(&model, name, func(vrf *resource_vrfs.NDFCVrfsValue) {
			vrf.FabricData.BgpPassword = secret
			vrf.FabricData.BgpPasswordType = "type6"
		}) {
			t.Fatalf("failed to configure the BGP credential read-safety model for %q", name)
		}
	}
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	config := vrfsConfigForStep(t, &stepCount, configMap, model)
	authoritativeModel := vrfsDefinitionModel(fabric, withSibling("BGP authoritative preflight credential"))
	authoritativeConfig := vrfsConfigForStep(t, &stepCount, configMap, authoritativeModel)
	sparseModel := vrfsDefinitionModel(fabric, withSibling("BGP sparse credential change"))
	if !helper.UpdateVrf(&sparseModel, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.BgpPassword = sparseSecret
	}) {
		t.Fatal("failed to configure the sparse BGP credential model")
	}
	sparseConfig := vrfsConfigForStep(t, &stepCount, configMap, sparseModel)
	omittedModel := vrfsDefinitionModel(fabric, withSibling("BGP credential mutation safety"))
	omittedConfig := vrfsConfigForStep(t, &stepCount, configMap, omittedModel)
	replacementModel := vrfsDefinitionModel(fabric, withSibling("BGP credential explicit replacement"))
	if !helper.UpdateVrf(&replacementModel, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.BgpPassword = rotatedSecret
		vrf.FabricData.BgpPasswordType = "type6"
	}) {
		t.Fatal("failed to configure the BGP credential replacement model")
	}
	replacementConfig := vrfsConfigForStep(t, &stepCount, configMap, replacementModel)
	timeoutModel := vrfsDefinitionModel(fabric, withSibling("BGP request-timeout credential attempt"))
	if !helper.UpdateVrf(&timeoutModel, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.BgpPassword = timeoutSecret
		vrf.FabricData.BgpPasswordType = "type6"
	}) {
		t.Fatal("failed to configure the BGP request-timeout model")
	}
	timeoutConfig := vrfsConfigForStep(t, &stepCount, configMap, timeoutModel)
	markerProbeModel := vrfsDefinitionModel(fabric, withSibling("BGP request-timeout marker probe"))
	markerProbeConfig := vrfsConfigForStep(t, &stepCount, configMap, markerProbeModel)
	if strings.Contains(config, secret) {
		t.Fatal("BGP credential read-safety configuration rendered the password instead of the sensitive variable")
	}
	if strings.Contains(authoritativeConfig, "bgp_password") {
		t.Fatal("BGP authoritative-preflight configuration did not omit both credential attributes")
	}
	if strings.Contains(sparseConfig, sparseSecret) || strings.Contains(sparseConfig, "bgp_password_type") {
		t.Fatal("sparse BGP credential configuration rendered a secret or did not omit the key type")
	}
	if strings.Contains(omittedConfig, "bgp_password") {
		t.Fatal("BGP credential mutation-safety configuration did not omit both credential attributes")
	}
	if strings.Contains(replacementConfig, rotatedSecret) {
		t.Fatal("BGP credential replacement configuration rendered the password instead of the sensitive variable")
	}
	if strings.Contains(timeoutConfig, timeoutSecret) {
		t.Fatal("BGP request-timeout configuration rendered the password instead of the sensitive variable")
	}
	if strings.Contains(markerProbeConfig, "bgp_password") {
		t.Fatal("BGP request-timeout marker probe did not omit both credential attributes")
	}
	setProxyMode := func(mode int32, precedingScenario string, expectedPUTs, expectedInjections int32) func() {
		return func() {
			if mutationInjectionRequired.Load() {
				t.Fatalf("%s did not consume the required Update-time credential injection", precedingScenario)
			}
			if count := putRequests.Swap(0); count != expectedPUTs {
				t.Fatalf("%s sent %d definition PUTs; expected %d", precedingScenario, count, expectedPUTs)
			}
			if count := siblingPUTRequests.Swap(0); count != 0 {
				t.Fatalf("%s sent %d definition PUTs for unchanged sibling %q; expected 0", precedingScenario, count, siblingName)
			}
			if count := injectedMutationReads.Swap(0); expectedInjections >= 0 && count != expectedInjections {
				t.Fatalf("%s received %d mutation-time injected reads; expected %d", precedingScenario, count, expectedInjections)
			}
			mutationReadArmed.Store(false)
			mutationApplyPhase.Store(false)
			targetAttachmentQuerySeen.Store(false)
			siblingAttachmentQuerySeen.Store(false)
			timeoutReturned.Store(false)
			timeoutRecoveryInjected.Store(false)
			authoritativePrePUTInjected.Store(false)
			authoritativePostPUTPending.Store(false)
			authoritativePostPUTInjected.Store(false)
			proxyMode.Store(mode)
		}
	}
	changedTypeError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q BGP password key type changed while Nexus Dashboard concealed the password; configure both bgp_password and bgp_password_type to reconcile the credential",
		vrfName,
	)))
	ambiguousCredentialError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q returned neither BGP credential field for an existing credential; Nexus Dashboard concealment is ambiguous with remote credential drift, so configure both bgp_password and bgp_password_type to reconcile",
		vrfName,
	)))
	updateTimeoutError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q update request failed: HTTP Request failed: StatusCode 408",
		vrfName,
	)))
	concealedCredentialError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q has a concealed BGP credential that cannot be preserved from fresh controller state; configure both bgp_password and bgp_password_type before changing its definition",
		vrfName,
	)))
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName, siblingName),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkVRFBGPCredentialState(vrfName, secret),
					checkVRFBGPCredentialState(siblingName, secret),
				),
			},
			{
				PreConfig:   setProxyMode(credentialReadChangedType, "baseline", 0, 0),
				Config:      config,
				PlanOnly:    true,
				ExpectError: changedTypeError,
			},
			{
				PreConfig: setProxyMode(credentialReadNormal, "credential key-type drift", 0, 0),
				Config:    config,
				Check:     checkVRFBGPCredentialState(vrfName, secret),
			},
			{
				PreConfig:   setProxyMode(credentialReadBothAbsent, "credential key-type recovery", 0, 0),
				Config:      config,
				PlanOnly:    true,
				ExpectError: ambiguousCredentialError,
			},
			{
				PreConfig: setProxyMode(credentialReadNormal, "both-absent credential", 0, 0),
				Config:    config,
				Check:     checkVRFBGPCredentialState(vrfName, secret),
			},
			{
				PreConfig: func() {
					authoritativePayloadMatched.Store(false)
					setProxyMode(credentialMutationAuthoritativeBaseline, "both-absent credential recovery", 0, 0)()
				},
				Config: authoritativeConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{armMutationRead},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vrf_description", "BGP authoritative preflight credential"),
					func(_ *terraform.State) error {
						if !authoritativePayloadMatched.Load() {
							return errors.New("definition PUT did not preserve the authoritative preflight BGP credential")
						}
						if !authoritativePrePUTInjected.Load() || !authoritativePostPUTInjected.Load() {
							return errors.New("authoritative credential update did not cross both pre-PUT and post-PUT read phases")
						}
						if count := putRequests.Load(); count != 1 {
							return fmt.Errorf("authoritative credential update sent %d target definition PUTs; expected 1", count)
						}
						if count := siblingPUTRequests.Load(); count != 0 {
							return fmt.Errorf("authoritative credential update sent %d definition PUTs for unchanged sibling %q; expected 0", count, siblingName)
						}
						if count := siblingMutationReads.Load(); count == 0 {
							return fmt.Errorf("authoritative credential update did not read back drifted sibling %q after the target PUT", siblingName)
						}
						return nil
					},
					checkVRFBGPCredentialState(vrfName, remoteSecret),
					checkVRFBGPCredentialState(siblingName, siblingRemoteSecret),
					checkVRFBGPCredential(client, fabric, vrfName, remoteSecret),
				),
			},
			{
				PreConfig:          setProxyMode(credentialReadNormal, "authoritative preflight credential update", 1, -1),
				Config:             authoritativeConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				PreConfig: func() {
					sparsePayloadMatched.Store(false)
					setProxyMode(credentialMutationSparsePassword, "authoritative credential stable plan", 0, 0)()
					t.Setenv("TF_VAR_vrf_bgp_password", sparseSecret)
				},
				Config: sparseConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vrf_description", "BGP sparse credential change"),
					func(_ *terraform.State) error {
						if !sparsePayloadMatched.Load() {
							return errors.New("definition PUT did not combine the sparse BGP change with the fresh remote key type")
						}
						return nil
					},
					checkVRFBGPCredentialState(vrfName, sparseSecret),
					checkVRFBGPCredential(client, fabric, vrfName, sparseSecret),
				),
			},
			{
				PreConfig:          setProxyMode(credentialReadNormal, "sparse credential update", 1, 0),
				Config:             sparseConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				PreConfig: setProxyMode(credentialMutationChangedType, "sparse credential stable plan", 0, 0),
				Config:    omittedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{armMutationRead},
				},
				ExpectError: changedTypeError,
			},
			{
				PreConfig: setProxyMode(credentialMutationBothAbsent, "mutation-time key-type drift", 0, 1),
				Config:    omittedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{armMutationRead},
				},
				ExpectError: ambiguousCredentialError,
			},
			{
				PreConfig: func() {
					setProxyMode(credentialMutationExplicitReplacement, "mutation-time both-absent credential", 0, 1)()
					t.Setenv("TF_VAR_vrf_bgp_password", rotatedSecret)
				},
				Config: replacementConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{armMutationRead},
				},
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *replacementModel, path.Empty()),
					checkVRFBGPCredentialState(vrfName, rotatedSecret),
					checkVRFBGPCredential(client, fabric, vrfName, rotatedSecret),
				),
			},
			{
				PreConfig:          setProxyMode(credentialReadNormal, "explicit credential replacement", 1, 1),
				Config:             replacementConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				PreConfig: func() {
					timeoutPayloadMatched.Store(false)
					setProxyMode(credentialMutationRequestTimeout, "explicit replacement stable plan", 0, 0)()
					t.Setenv("TF_VAR_vrf_bgp_password", timeoutSecret)
				},
				Config:      timeoutConfig,
				ExpectError: updateTimeoutError,
			},
			{
				PreConfig: func() {
					if !timeoutPayloadMatched.Load() {
						t.Fatal("request-timeout PUT did not carry the configured complete BGP credential")
					}
					setProxyMode(credentialReadConcealedSameType, "request-timeout credential update", 1, 1)()
				},
				Config:      markerProbeConfig,
				ExpectError: concealedCredentialError,
			},
			{
				PreConfig: func() {
					setProxyMode(credentialReadNormal, "persisted request-timeout marker", 0, 0)()
					t.Setenv("TF_VAR_vrf_bgp_password", timeoutSecret)
				},
				Config: timeoutConfig,
				Check: resource.ComposeTestCheckFunc(
					checkVRFBGPCredentialState(vrfName, timeoutSecret),
					checkVRFBGPCredential(client, fabric, vrfName, timeoutSecret),
				),
			},
			{
				PreConfig:          setProxyMode(credentialReadNormal, "request-timeout complete-read recovery", 0, 0),
				Config:             timeoutConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceDetachMultiStatusRejection(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_DETACH_207_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	networkDetachMessage := fmt.Sprintf(
		"Networks associated with VRF %s are still attached to switch [%s/leaf-01.example]. Please detach these networks before proceeding.",
		vrfName, switchID,
	)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := attachmentPath + "/query"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	const (
		detachResultNormal int32 = iota
		detachResultFailed
		detachResultMissing
		detachResultDuplicate
		detachResultUnexpected
	)
	var resultMode atomic.Int32
	var injectedResponses atomic.Int32
	var rejectionWindow atomic.Bool
	var detachWrites atomic.Int32
	var cleanupPreviews atomic.Int32
	var cleanupDeploys atomic.Int32
	var laterWrites atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if !rejectionWindow.Load() ||
			(req.Method != http.MethodPost && req.Method != http.MethodPut && req.Method != http.MethodDelete) {
			return false
		}
		requestPath := req.URL.EscapedPath()
		switch requestPath {
		case queryPath:
		case attachmentPath:
			detachWrites.Add(1)
		case previewPath:
			cleanupPreviews.Add(1)
		case deployPath:
			cleanupDeploys.Add(1)
		default:
			if strings.HasPrefix(requestPath, fabricPath+"/") {
				laterWrites.Add(1)
			}
		}
		return false
	}, func(resp *http.Response) error {
		mode := resultMode.Swap(detachResultNormal)
		if mode == detachResultNormal || resp.Request.Method != http.MethodPost ||
			resp.Request.URL.EscapedPath() != attachmentPath || resp.StatusCode != http.StatusMultiStatus {
			if mode != detachResultNormal {
				resultMode.Store(mode)
			}
			return nil
		}
		result := func(name, serial, status string) map[string]any {
			return map[string]any{"vrfName": name, "switchId": serial, "status": status}
		}
		results := make([]map[string]any, 0, 2)
		switch mode {
		case detachResultFailed:
			failedResult := result(vrfName, switchID, "failed")
			failedResult["message"] = networkDetachMessage
			results = append(results, failedResult)
		case detachResultMissing:
		case detachResultDuplicate:
			results = append(results,
				result(vrfName, switchID, "success"),
				result(vrfName, switchID, "success"),
			)
		case detachResultUnexpected:
			results = append(results,
				result(vrfName, switchID, "success"),
				result("TF_ACC_UNEXPECTED_VRF", switchID, "success"),
			)
		}
		body, err := json.Marshal(map[string]any{"results": results})
		if err != nil {
			return err
		}
		injectedResponses.Add(1)
		replaceVRFsProxyResponse(resp, http.StatusMultiStatus, body)
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	attachedModel := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, false)
	detachedModel := vrfsAttachmentModel(fabric, vrfName, switchID, false, "", false, false)
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	attached := vrfsConfigForStep(t, &stepCount, configMap, attachedModel)
	detached := vrfsConfigForStep(t, &stepCount, configMap, detachedModel)
	steps := []resource.TestStep{{
		Config: attached,
		Check:  checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "pending"),
	}}
	for _, mode := range []int32{detachResultFailed, detachResultMissing, detachResultDuplicate, detachResultUnexpected} {
		mode := mode
		expectCleanup := mode == detachResultUnexpected
		requested := fmt.Sprintf(
			"[attachment:cleanup:%s/%s attachment:detach:%s/%s]",
			vrfName, switchID, vrfName, switchID,
		)
		accepted := "[]"
		failed := fmt.Sprintf("[attachment:detach:%s/%s]", vrfName, switchID)
		notAttempted := fmt.Sprintf("[attachment:cleanup:%s/%s]", vrfName, switchID)
		if expectCleanup {
			accepted = requested
			failed = "[]"
			notAttempted = "[]"
		}
		progress := fmt.Sprintf(
			"partial remote state may remain: requested=%s accepted=%s failed=%s not-attempted=%s",
			requested, accepted, failed, notAttempted,
		)
		expectedPattern := `(?s)VRF\s+attachment\s+detach\s+results\s+were\s+incomplete.*`
		if mode == detachResultFailed {
			expectedPattern += vrfsWrappedDiagnosticPattern(networkDetachMessage) + `.*`
		}
		expectedError := regexp.MustCompile(expectedPattern + vrfsWrappedDiagnosticPattern(progress))
		steps = append(steps,
			resource.TestStep{
				PreConfig: func() {
					detachWrites.Store(0)
					cleanupPreviews.Store(0)
					cleanupDeploys.Store(0)
					laterWrites.Store(0)
					rejectionWindow.Store(true)
					resultMode.Store(mode)
				},
				Config:      detached,
				ExpectError: expectedError,
			},
			resource.TestStep{
				PreConfig: func() {
					rejectionWindow.Store(false)
					resultMode.Store(detachResultNormal)
					if count := detachWrites.Load(); count != 1 {
						t.Fatalf("invalid detach result sent %d detach writes; expected one", count)
					}
					if count := laterWrites.Load(); count != 0 {
						t.Fatalf("invalid detach result allowed %d later mutating requests", count)
					}
					previews := cleanupPreviews.Load()
					deploys := cleanupDeploys.Load()
					if expectCleanup {
						if (previews == 0) != (deploys == 0) {
							t.Fatalf("safety cleanup submitted an incomplete preview/deploy pair: previews=%d deploys=%d", previews, deploys)
						}
					} else if previews != 0 || deploys != 0 {
						t.Fatalf("invalid detach readback was treated as controller acceptance: previews=%d deploys=%d", previews, deploys)
					}
				},
				Config: attached,
				Check:  checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "pending"),
			},
		)
	}
	steps = append(steps, resource.TestStep{
		Config: detached,
		Check: resource.ComposeTestCheckFunc(
			func(_ *terraform.State) error {
				if count := injectedResponses.Load(); count != 4 {
					return fmt.Errorf("injected %d invalid detach multi-status responses; expected four", count)
				}
				return nil
			},
			resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list.%", "0"),
			checkVRFAttachment(client, fabric, vrfName, switchID, false, "", "notApplicable"),
		),
	})

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps:                    steps,
	})
}

func TestAccVrfsResourceRemoveResultClassification(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF remove-result acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_REMOVE_207_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	removePath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/vrfActions/remove"
	const (
		removeResultNormal int32 = iota
		removeResultGenericFailure
		removeResultAlreadyMissing
	)
	var resultMode atomic.Int32
	var injectedResponses atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(http.ResponseWriter, *http.Request) bool { return false }, func(resp *http.Response) error {
		mode := resultMode.Swap(removeResultNormal)
		if mode == removeResultNormal || resp.Request.Method != http.MethodPost ||
			resp.Request.URL.EscapedPath() != removePath ||
			resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			if mode != removeResultNormal {
				resultMode.Store(mode)
			}
			return nil
		}
		message := "injected generic remove failure"
		if mode == removeResultAlreadyMissing {
			message = "Specified VRF does not exist"
		}
		body, err := json.Marshal(map[string]any{"results": []map[string]any{{
			"vrfName": vrfName, "status": "failed", "message": message,
		}}})
		if err != nil {
			return err
		}
		injectedResponses.Add(1)
		replaceVRFsProxyResponse(resp, resp.StatusCode, body)
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	model := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Remove result classification"})
	emptyModel := vrfsDefinitionModel(fabric, map[string]string{})
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	configured := vrfsConfigForStep(t, &stepCount, configMap, model)
	empty := vrfsConfigForStep(t, &stepCount, configMap, emptyModel)
	removeFailureError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF remove results were incomplete: accepted=[] failed=[%s] missing=[] duplicate=[] unexpected=[]",
		vrfName,
	)))
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{Config: configured, Check: checkVRFDefinition(client, fabric, vrfName, "Remove result classification")},
			{
				PreConfig:   func() { resultMode.Store(removeResultGenericFailure) },
				Config:      empty,
				ExpectError: removeFailureError,
			},
			{
				PreConfig: func() {
					if err := checkVRFsAbsent(client, fabric, vrfName)(nil); err != nil {
						t.Fatal(err)
					}
				},
				Config: configured,
				Check:  checkVRFDefinition(client, fabric, vrfName, "Remove result classification"),
			},
			{
				PreConfig: func() { resultMode.Store(removeResultAlreadyMissing) },
				Config:    empty,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						if count := injectedResponses.Load(); count != 2 {
							return fmt.Errorf("injected %d remove-result responses; expected two", count)
						}
						return nil
					},
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs.%", "0"),
					checkVRFsAbsent(client, fabric, vrfName),
				),
			},
			{Config: empty, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceCreateReadbackFailureOwnership(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF create-readback acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_CREATE_READ_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	definitionPath := createPath + "/" + url.PathEscape(vrfName)
	var injectReadbackFailure atomic.Bool
	var createAccepted atomic.Bool
	var collisionWindow atomic.Bool
	var collisionMutations atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if collisionWindow.Load() && (req.Method == http.MethodPut || req.Method == http.MethodDelete ||
			(req.Method == http.MethodPost && !strings.HasSuffix(req.URL.EscapedPath(), "/vrfAttachments/query"))) {
			collisionMutations.Add(1)
		}
		return false
	}, func(resp *http.Response) error {
		if resp.Request.Method == http.MethodPost && resp.Request.URL.EscapedPath() == createPath &&
			resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
			createAccepted.Store(true)
			return nil
		}
		if injectReadbackFailure.Load() && createAccepted.Load() && resp.Request.Method == http.MethodGet &&
			resp.Request.URL.EscapedPath() == definitionPath {
			injectReadbackFailure.Store(false)
			replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"injected post-create readback failure"}`))
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	model := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Create readback ownership safety"})
	var stepCount int
	config := vrfsConfigForStep(t, &stepCount, map[string]string{
		"RscName": "definition_crud", "UseProviderVariables": "true",
	}, model)
	readbackFailureError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q read failed: HTTP Request failed: StatusCode 503",
		vrfName,
	)))
	createCollisionError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q already exists in fabric %q; import it instead of creating it",
		vrfName, fabric,
	)))
	t.Cleanup(func() {
		if err := checkVRFsAbsent(client, fabric, vrfName)(nil); err != nil {
			removeVRFDefinitionsForTest(t, client, fabric, vrfName)
		}
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					createAccepted.Store(false)
					injectReadbackFailure.Store(true)
				},
				Config:      config,
				ExpectError: readbackFailureError,
			},
			{
				PreConfig: func() {
					if !createAccepted.Load() {
						t.Fatal("controller did not accept the create before the readback failure")
					}
					collisionMutations.Store(0)
					collisionWindow.Store(true)
				},
				Config:      config,
				ExpectError: createCollisionError,
			},
			{
				PreConfig: func() {
					collisionWindow.Store(false)
					if count := collisionMutations.Load(); count != 0 {
						t.Fatalf("post-readback collision sent %d mutating requests", count)
					}
				},
				ResourceName:       vrfsAcceptanceResourceName,
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateId:      fabric + "/[" + vrfName + "]",
				ImportStateCheck:   checkVRFsDefinitionOnlyImportState(fabric, vrfName),
			},
			{
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

type vrfsCreateResultBoundaryCase struct {
	mode            string
	expectRollback  bool
	expectedFailure func(string, string) *regexp.Regexp
}

func TestAccVrfsResourceCreateResultMissingResult(t *testing.T) {
	testAccVrfsResourceCreateResultOwnershipBoundary(t, vrfsCreateResultBoundaryCase{
		mode: "missing",
		expectedFailure: func(name, _ string) *regexp.Regexp {
			return regexp.MustCompile(`(?s)VRF create results were incomplete:.*missing=\[` + regexp.QuoteMeta(name) + `\]`)
		},
	})
}

func TestAccVrfsResourceCreateResultDuplicateResult(t *testing.T) {
	testAccVrfsResourceCreateResultOwnershipBoundary(t, vrfsCreateResultBoundaryCase{
		mode: "duplicate",
		expectedFailure: func(name, _ string) *regexp.Regexp {
			return regexp.MustCompile(`(?s)VRF create results were incomplete:.*duplicate=\[` + regexp.QuoteMeta(name) + `\]`)
		},
	})
}

func TestAccVrfsResourceCreateResultUnexpectedResult(t *testing.T) {
	testAccVrfsResourceCreateResultOwnershipBoundary(t, vrfsCreateResultBoundaryCase{
		mode:           "unexpected",
		expectRollback: true,
		expectedFailure: func(name, unexpected string) *regexp.Regexp {
			rollbackSummary := fmt.Sprintf(
				"VRF create rollback summary: created=[%s] rolled_back=[%s] failed=[] survivors=[]",
				name, name,
			)
			return regexp.MustCompile(
				`(?s)VRF create results were incomplete:.*unexpected=\[` + regexp.QuoteMeta(unexpected) + `\].*` +
					vrfsWrappedDiagnosticPattern(rollbackSummary),
			)
		},
	})
}

func TestAccVrfsResourceCreateResultLostOutcome(t *testing.T) {
	testAccVrfsResourceCreateResultOwnershipBoundary(t, vrfsCreateResultBoundaryCase{
		mode: "lost",
		expectedFailure: func(_, _ string) *regexp.Regexp {
			return regexp.MustCompile(`(?s)VRF create request failed:.*StatusCode\s+503`)
		},
	})
}

func testAccVrfsResourceCreateResultOwnershipBoundary(t *testing.T, testCase vrfsCreateResultBoundaryCase) {
	t.Helper()
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, _ := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_VRF_CB_" + suffix
	unexpectedName := "TF_ACC_VRF_CB_X_" + suffix
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	removePath := fabricPath + "/vrfActions/remove"
	var inject atomic.Bool
	var createWrites atomic.Int32
	var removeMu sync.Mutex
	removePayloads := make([][]string, 0, 1)
	removeCaptureErrors := make([]string, 0, 1)
	resetRemovePayloads := func() {
		removeMu.Lock()
		defer removeMu.Unlock()
		removePayloads = removePayloads[:0]
		removeCaptureErrors = removeCaptureErrors[:0]
	}
	checkRemovePayloads := func(expected int) error {
		removeMu.Lock()
		defer removeMu.Unlock()
		if len(removeCaptureErrors) != 0 {
			return fmt.Errorf("create ownership boundary could not decode remove payloads: %s", strings.Join(removeCaptureErrors, "; "))
		}
		if len(removePayloads) != expected {
			return fmt.Errorf("create ownership boundary sent %d remove requests; expected %d", len(removePayloads), expected)
		}
		for _, payload := range removePayloads {
			if !slices.Equal(payload, []string{vrfName}) {
				return fmt.Errorf("create ownership boundary removed %v; expected only %q", payload, vrfName)
			}
		}
		return nil
	}
	rejectRemoveCapture := func(w http.ResponseWriter, reason string) bool {
		removeMu.Lock()
		removeCaptureErrors = append(removeCaptureErrors, reason)
		removeMu.Unlock()
		http.Error(w, "create boundary fixture rejected remove request", http.StatusInternalServerError)
		return true
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if req.Method == http.MethodPost && req.URL.EscapedPath() == createPath {
			createWrites.Add(1)
		}
		if req.Method == http.MethodPost && req.URL.EscapedPath() == removePath {
			body, err := io.ReadAll(req.Body)
			if err != nil {
				return rejectRemoveCapture(w, "remove request body read failed")
			}
			var payload struct {
				VRFNames []string `json:"vrfNames"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				return rejectRemoveCapture(w, "remove request body JSON decode failed")
			}
			if !slices.Equal(payload.VRFNames, []string{vrfName}) {
				return rejectRemoveCapture(w, "remove request identity was not exact")
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			removeMu.Lock()
			removePayloads = append(removePayloads, slices.Clone(payload.VRFNames))
			removeMu.Unlock()
		}
		return false
	}, func(resp *http.Response) error {
		if !inject.Load() || resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != createPath ||
			!inject.CompareAndSwap(true, false) {
			return nil
		}
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return fmt.Errorf("create boundary fixture expected an upstream HTTP success, got %d", resp.StatusCode)
		}
		err := mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != 1 {
				return fmt.Errorf("create boundary fixture expected one upstream result")
			}
			result, ok := results[0].(map[string]any)
			if !ok || result["vrfName"] != vrfName || result["status"] != "success" {
				return fmt.Errorf("create boundary fixture expected one exact successful result for %q", vrfName)
			}
			switch testCase.mode {
			case "missing":
				envelope["results"] = []any{}
			case "duplicate":
				envelope["results"] = []any{results[0], results[0]}
			case "unexpected":
				envelope["results"] = append(results, map[string]any{
					"vrfName": unexpectedName, "status": "success",
				})
			case "lost":
			default:
				return fmt.Errorf("create boundary fixture received unknown mode %q", testCase.mode)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if testCase.mode == "lost" {
			replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"injected lost create outcome"}`))
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	model := vrfsDefinitionModel(fabric, map[string]string{vrfName: "Create ownership boundary"})
	var stepCount int
	config := vrfsConfigForStep(t, &stepCount, map[string]string{
		"RscName": "definition_crud", "UseProviderVariables": "true",
	}, model)
	t.Cleanup(func() {
		if err := checkVRFsAbsent(client, fabric, vrfName)(nil); err != nil {
			removeVRFDefinitionsForTest(t, client, fabric, vrfName)
		}
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					inject.Store(true)
					createWrites.Store(0)
					resetRemovePayloads()
				},
				Config:      config,
				ExpectError: testCase.expectedFailure(vrfName, unexpectedName),
			},
			{
				PreConfig: func() {
					if creates := createWrites.Load(); creates != 1 {
						t.Fatalf("create ownership boundary sent %d create requests; expected one", creates)
					}
					expectedRollbackRemoves := 0
					if testCase.expectRollback {
						expectedRollbackRemoves = 1
					}
					if err := checkRemovePayloads(expectedRollbackRemoves); err != nil {
						t.Fatal(err)
					}
					if testCase.expectRollback {
						if err := checkVRFsAbsent(client, fabric, vrfName)(nil); err != nil {
							t.Fatalf("decoded successful create was not rolled back: %v", err)
						}
					} else if err := checkVRFDefinition(client, fabric, vrfName, "Create ownership boundary")(nil); err != nil {
						t.Fatalf("ambiguous create outcome was not preserved as a survivor: %v", err)
					}
					createWrites.Store(0)
					resetRemovePayloads()
				},
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						expectedRemoves := 1
						if testCase.expectRollback {
							expectedRemoves = 0
						}
						if creates := createWrites.Load(); creates != 1 {
							return fmt.Errorf("create ownership replacement sent %d create requests; expected one", creates)
						}
						return checkRemovePayloads(expectedRemoves)
					},
					checkVRFDefinition(client, fabric, vrfName, "Create ownership boundary"),
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourcePartialFailureAccounting(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	acceptedName := "TF_ACC_VRF_PARTIAL_A_" + suffix
	failedName := "TF_ACC_VRF_PARTIAL_B_" + suffix
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	attachmentPath := fabricPath + "/vrfAttachments"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	removePath := fabricPath + "/vrfActions/remove"
	var injectCreateResult atomic.Bool
	var injectAttachmentResult atomic.Bool
	var injectRollbackRemoveFailure atomic.Bool
	var accountingWindow atomic.Bool
	var injectedResponses atomic.Int32
	var injectedAttachmentResponses atomic.Int32
	var injectedRollbackRemoveFailures atomic.Int32
	var syntheticFailedDefinition atomic.Bool
	var attachmentWrites atomic.Int32
	var deploymentPreviews atomic.Int32
	var deploymentWrites atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if !accountingWindow.Load() || req.Method != http.MethodPost {
			return false
		}
		if req.URL.EscapedPath() == removePath && injectRollbackRemoveFailure.CompareAndSwap(true, false) {
			injectedRollbackRemoveFailures.Add(1)
			http.Error(w, "injected rollback definition removal failure", http.StatusServiceUnavailable)
			return true
		}
		switch req.URL.EscapedPath() {
		case attachmentPath:
			attachmentWrites.Add(1)
		case previewPath:
			deploymentPreviews.Add(1)
		case deployPath:
			deploymentWrites.Add(1)
		}
		return false
	}, func(resp *http.Response) error {
		if injectAttachmentResult.Load() && resp.Request.Method == http.MethodPost &&
			resp.Request.URL.EscapedPath() == attachmentPath && resp.StatusCode >= http.StatusOK &&
			resp.StatusCode < http.StatusMultipleChoices && injectAttachmentResult.CompareAndSwap(true, false) {
			return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
				results, ok := envelope["results"].([]any)
				if !ok {
					return fmt.Errorf("bulk VRF attachment response omitted results")
				}
				for _, raw := range results {
					result, _ := raw.(map[string]any)
					if result == nil || result["vrfName"] != failedName || result["switchId"] != switchID {
						continue
					}
					if result["status"] != "success" {
						return fmt.Errorf("controller did not accept rollback attachment before failure injection")
					}
					result["status"] = "failed"
					result["message"] = "injected new-VRF attachment failure"
					injectedAttachmentResponses.Add(1)
					return nil
				}
				return fmt.Errorf("bulk VRF attachment response omitted the rollback target")
			})
		}
		if !injectCreateResult.Load() || resp.Request.Method != http.MethodPost ||
			resp.Request.URL.EscapedPath() != createPath || resp.StatusCode < http.StatusOK ||
			resp.StatusCode >= http.StatusMultipleChoices {
			return nil
		}
		if !injectCreateResult.CompareAndSwap(true, false) {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != 2 {
				return fmt.Errorf("bulk VRF create response did not contain exactly two results")
			}
			seenAccepted := false
			seenFailed := false
			for _, raw := range results {
				result, _ := raw.(map[string]any)
				if result == nil {
					continue
				}
				name, _ := result["vrfName"].(string)
				if name != acceptedName && name != failedName {
					continue
				}
				if result["status"] != "success" {
					return fmt.Errorf("controller did not accept VRF %q before partial-result injection", name)
				}
				if name == acceptedName {
					seenAccepted = true
					continue
				}
				seenFailed = true
				result["status"] = "failed"
				result["message"] = "injected partial create failure"
			}
			if !seenAccepted || !seenFailed {
				return fmt.Errorf("bulk VRF create response did not contain both requested results")
			}
			injectedResponses.Add(1)
			syntheticFailedDefinition.Store(true)
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	t.Cleanup(func() {
		if !syntheticFailedDefinition.CompareAndSwap(true, false) {
			return
		}
		accountingWindow.Store(false)
		removeVRFDefinitionsForTest(t, client, fabric, failedName)
	})

	emptyModel := vrfsDefinitionModel(fabric, map[string]string{})
	attachments := map[string]resource_vrfs.NDFCAttachListValue{
		switchID: {FreeformConfig: ""},
	}
	var configuredModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&configuredModel, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		acceptedName: {
			CoreData:   resource_vrfs.NDFCCoreDataValue{VrfDescription: "Partial failure accepted definition"},
			Deploy:     true,
			AttachList: attachments,
		},
		failedName: {
			CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: "Partial failure rejected result"},
			Deploy:   true,
			AttachList: map[string]resource_vrfs.NDFCAttachListValue{
				switchID: {FreeformConfig: ""},
			},
		},
	})
	var stepCount int
	configMap := map[string]string{"RscName": "partial_failure_accounting", "UseProviderVariables": "true"}
	empty := vrfsConfigForStep(t, &stepCount, configMap, emptyModel)
	configured := vrfsConfigForStep(t, &stepCount, configMap, configuredModel)
	rollbackRemoveFailure := "rollback definition removal failed: VRF remove request failed: HTTP Request failed: StatusCode 503"
	rollbackSurvivorSummary := fmt.Sprintf(
		"VRF create rollback summary: created=[%s %s] rolled_back=[] failed=[%s %s] survivors=[%s %s]",
		acceptedName, failedName, acceptedName, failedName, acceptedName, failedName,
	)
	createResult := fmt.Sprintf(
		"VRF create results were incomplete: accepted=[%s] failed=[%s] missing=[] duplicate=[] unexpected=[]",
		acceptedName, failedName,
	)
	rollbackSummary := fmt.Sprintf(
		"VRF create rollback summary: created=[%s] rolled_back=[%s] failed=[] survivors=[]",
		acceptedName, acceptedName,
	)
	attachmentRollbackSummary := fmt.Sprintf(
		"VRF create rollback summary: created=[%s %s] rolled_back=[%s %s] failed=[] survivors=[]",
		acceptedName, failedName, acceptedName, failedName,
	)
	expectedFailure := regexp.MustCompile(
		`(?s)` + vrfsWrappedDiagnosticPattern(createResult) + `.*` +
			vrfsWrappedDiagnosticPattern("injected partial create failure") + `.*` +
			vrfsWrappedDiagnosticPattern(rollbackSummary),
	)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, acceptedName, failedName),
		Steps: []resource.TestStep{
			{Config: empty},
			{
				PreConfig: func() {
					attachmentWrites.Store(0)
					deploymentPreviews.Store(0)
					deploymentWrites.Store(0)
					injectedResponses.Store(0)
					accountingWindow.Store(true)
					injectCreateResult.Store(true)
				},
				Config:      configured,
				ExpectError: expectedFailure,
			},
			{
				PreConfig: func() {
					if count := injectedResponses.Load(); count != 1 {
						t.Fatalf("injected %d partial create responses; expected one", count)
					}
					if count := attachmentWrites.Load(); count != 0 {
						t.Fatalf("partial create failure sent %d attachment writes", count)
					}
					if previews, deploys := deploymentPreviews.Load(), deploymentWrites.Load(); previews != 0 || deploys != 0 {
						t.Fatalf("partial create failure reached deployment: previews=%d deploys=%d", previews, deploys)
					}
					if err := checkVRFsAbsent(client, fabric, acceptedName)(nil); err != nil {
						t.Fatalf("accepted create was not rolled back: %v", err)
					}
					// The proxy changed a controller success for failedName into an
					// authoritative failed result. The provider must neither adopt nor
					// roll it back, so remove that synthetic foreign fixture explicitly.
					if err := checkVRFDefinition(client, fabric, failedName, "Partial failure rejected result")(nil); err != nil {
						t.Fatalf("decoded failed definition was unexpectedly managed: %v", err)
					}
					removeVRFDefinitionsForTest(t, client, fabric, failedName)
					syntheticFailedDefinition.Store(false)
					attachmentWrites.Store(0)
					deploymentPreviews.Store(0)
					deploymentWrites.Store(0)
					injectCreateResult.Store(false)
					accountingWindow.Store(true)
				},
				Config: configured,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						accountingWindow.Store(false)
						if count := attachmentWrites.Load(); count == 0 {
							return fmt.Errorf("partial create recovery did not reconcile attachments")
						}
						if previews, deploys := deploymentPreviews.Load(), deploymentWrites.Load(); previews == 0 || deploys == 0 {
							return fmt.Errorf("partial create recovery did not deploy attachments: previews=%d deploys=%d", previews, deploys)
						}
						return nil
					},
					checkVRFAttachment(client, fabric, acceptedName, switchID, true, "", "deployed"),
					checkVRFAttachment(client, fabric, failedName, switchID, true, "", "deployed"),
				),
			},
			{Config: configured, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: empty,
				Check:  checkVRFsAbsent(client, fabric, acceptedName, failedName),
			},
			{
				PreConfig: func() {
					injectedAttachmentResponses.Store(0)
					attachmentWrites.Store(0)
					deploymentPreviews.Store(0)
					deploymentWrites.Store(0)
					injectAttachmentResult.Store(true)
					accountingWindow.Store(true)
				},
				Config: configured,
				ExpectError: regexp.MustCompile(
					`(?s)` + vrfsWrappedDiagnosticPattern("VRF attachment reconcile results were incomplete:") + `.*` +
						regexp.QuoteMeta(failedName) + `.*` +
						vrfsWrappedDiagnosticPattern(attachmentRollbackSummary),
				),
			},
			{
				PreConfig: func() {
					if count := injectedAttachmentResponses.Load(); count != 1 {
						t.Fatalf("injected %d attachment responses; expected one", count)
					}
					if err := checkVRFsAbsent(client, fabric, acceptedName, failedName)(nil); err != nil {
						t.Fatalf("new definitions were not rolled back after attachment failure: %v", err)
					}
					injectAttachmentResult.Store(false)
					attachmentWrites.Store(0)
					deploymentPreviews.Store(0)
					deploymentWrites.Store(0)
					accountingWindow.Store(true)
				},
				Config: configured,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						accountingWindow.Store(false)
						if count := attachmentWrites.Load(); count == 0 {
							return fmt.Errorf("attachment rollback recovery did not reconcile attachments")
						}
						return nil
					},
					checkVRFAttachment(client, fabric, acceptedName, switchID, true, "", "deployed"),
					checkVRFAttachment(client, fabric, failedName, switchID, true, "", "deployed"),
				),
			},
			{Config: configured, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: empty,
				Check:  checkVRFsAbsent(client, fabric, acceptedName, failedName),
			},
			{
				PreConfig: func() {
					injectedAttachmentResponses.Store(0)
					injectedRollbackRemoveFailures.Store(0)
					injectAttachmentResult.Store(true)
					injectRollbackRemoveFailure.Store(true)
					accountingWindow.Store(true)
				},
				Config: configured,
				ExpectError: regexp.MustCompile(
					`(?s)` + vrfsWrappedDiagnosticPattern("VRF attachment reconcile results were incomplete:") + `.*` +
						vrfsWrappedDiagnosticPattern(rollbackRemoveFailure) + `.*` +
						vrfsWrappedDiagnosticPattern(rollbackSurvivorSummary),
				),
			},
			{
				PreConfig: func() {
					if count := injectedAttachmentResponses.Load(); count != 1 {
						t.Fatalf("injected %d survivor attachment responses; expected one", count)
					}
					if count := injectedRollbackRemoveFailures.Load(); count != 1 {
						t.Fatalf("injected %d rollback remove failures; expected one", count)
					}
					if err := checkVRFDefinition(client, fabric, acceptedName, "Partial failure accepted definition")(nil); err != nil {
						t.Fatalf("rollback survivor %q was not preserved: %v", acceptedName, err)
					}
					if err := checkVRFDefinition(client, fabric, failedName, "Partial failure rejected result")(nil); err != nil {
						t.Fatalf("rollback survivor %q was not preserved: %v", failedName, err)
					}
					injectAttachmentResult.Store(false)
					injectRollbackRemoveFailure.Store(false)
				},
				Config: configured,
				Check: resource.ComposeTestCheckFunc(
					checkVRFAttachment(client, fabric, acceptedName, switchID, true, "", "deployed"),
					checkVRFAttachment(client, fabric, failedName, switchID, true, "", "deployed"),
				),
			},
			{Config: configured, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceAttachmentReconcilePartialFailure(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	convergedName := "TF_ACC_VRF_RECONCILE_A_" + suffix
	changedName := "TF_ACC_VRF_RECONCILE_B_" + suffix
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	changedDefinitionPath := fabricPath + "/vrfs/" + url.PathEscape(changedName)
	initialSecret := "TfInitial" + acctest.RandStringFromCharSet(20, acctest.CharSetAlphaNum)
	updatedSecret := "TfUpdated" + acctest.RandStringFromCharSet(20, acctest.CharSetAlphaNum)
	t.Setenv("TF_VAR_vrf_bgp_password", initialSecret)
	diagnosticLogMask := filepath.Join(t.TempDir(), "%s.log")
	diagnosticLogPath := fmt.Sprintf(diagnosticLogMask, strings.ReplaceAll(t.Name(), "/", "__"))
	t.Setenv("TF_ACC_LOG", "ERROR")
	t.Setenv("TF_LOG", "ERROR")
	t.Setenv("TF_LOG_PATH_MASK", diagnosticLogMask)
	registerVRFSecretLogScan(t, diagnosticLogPath, initialSecret, updatedSecret)
	var injectFailure atomic.Bool
	var failRecoveryRead atomic.Bool
	var concealRetryCredential atomic.Bool
	var accountingWindow atomic.Bool
	var attachmentWrites atomic.Int32
	var definitionPUTs atomic.Int32
	var injectedResponses atomic.Int32
	var injectedRecoveryReads atomic.Int32
	var concealedRetryReads atomic.Int32
	var capturedWrite atomic.Value
	capturedWrite.Store([]byte{})
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if !accountingWindow.Load() {
			return false
		}
		if req.Method == http.MethodPut && req.URL.EscapedPath() == changedDefinitionPath {
			definitionPUTs.Add(1)
			return false
		}
		if req.Method == http.MethodPost && req.URL.EscapedPath() == attachmentPath {
			body, err := io.ReadAll(req.Body)
			if err != nil {
				return false
			}
			attachmentWrites.Add(1)
			capturedWrite.Store(append([]byte(nil), body...))
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
		}
		return false
	}, func(resp *http.Response) error {
		if failRecoveryRead.Load() && resp.Request.Method == http.MethodGet &&
			resp.Request.URL.EscapedPath() == changedDefinitionPath &&
			failRecoveryRead.CompareAndSwap(true, false) {
			injectedRecoveryReads.Add(1)
			replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"injected definition recovery outage"}`))
			return nil
		}
		if concealRetryCredential.Load() && resp.StatusCode == http.StatusOK &&
			resp.Request.Method == http.MethodGet && resp.Request.URL.EscapedPath() == changedDefinitionPath {
			// The retry can preserve S2 only from failed-apply state. A stale S1
			// state sees the same concealed type and must issue a detectable S2 PUT.
			concealedRetryReads.Add(1)
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				fabricData, _ := definition["fabricData"].(map[string]any)
				if fabricData == nil {
					return errors.New("definition response omitted fabricData")
				}
				fabricData["bgpPassword"] = ""
				fabricData["bgpPasswordKeyType"] = "type6"
				return nil
			})
		}
		if !injectFailure.Load() || resp.Request.Method != http.MethodPost ||
			resp.Request.URL.EscapedPath() != attachmentPath || resp.StatusCode < http.StatusOK ||
			resp.StatusCode >= http.StatusMultipleChoices || !injectFailure.CompareAndSwap(true, false) {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok {
				return fmt.Errorf("attachment reconcile response omitted results")
			}
			seenChanged := false
			for _, raw := range results {
				result, _ := raw.(map[string]any)
				if result == nil {
					continue
				}
				name, _ := result["vrfName"].(string)
				if name == convergedName {
					return fmt.Errorf("no-op attachment %q was incorrectly submitted", convergedName)
				}
				if name != changedName || result["switchId"] != switchID {
					continue
				}
				if result["status"] != "success" {
					return fmt.Errorf("controller did not accept changed attachment before failure injection")
				}
				seenChanged = true
				result["status"] = "failed"
				result["message"] = "injected attachment reconcile failure"
			}
			if !seenChanged {
				return fmt.Errorf("attachment reconcile response omitted the changed pair")
			}
			injectedResponses.Add(1)
			failRecoveryRead.Store(true)
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	buildModel := func(description, password, changedFreeform string) *resource_vrfs.NDFCVrfsModel {
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
			convergedName: {
				CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: "Converged attachment accounting"},
				AttachList: map[string]resource_vrfs.NDFCAttachListValue{
					switchID: {FreeformConfig: ""},
				},
			},
			changedName: {
				CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: description},
				FabricData: resource_vrfs.NDFCFabricDataValue{
					BgpPassword:     password,
					BgpPasswordType: "type6",
				},
				AttachList: map[string]resource_vrfs.NDFCAttachListValue{
					switchID: {FreeformConfig: changedFreeform},
				},
			},
		})
		return model
	}
	initialModel := buildModel("Attachment recovery S1", initialSecret, "")
	updatedModel := buildModel("Attachment recovery S2", updatedSecret, "! changed attachment payload")
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	initial := vrfsConfigForStep(t, &stepCount, configMap, initialModel)
	updated := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	if strings.Contains(initial, initialSecret) || strings.Contains(initial, updatedSecret) ||
		strings.Contains(updated, initialSecret) || strings.Contains(updated, updatedSecret) {
		t.Fatal("partial-reconcile configuration rendered a BGP password instead of the sensitive variable")
	}
	expectedFailure := regexp.MustCompile(
		`(?s)VRF\s+attachment\s+reconcile\s+results\s+were\s+incomplete.*StatusCode\s+503`,
	)
	checkSubmittedPair := func() error {
		body, _ := capturedWrite.Load().([]byte)
		var payload struct {
			Attachments []map[string]any `json:"attachments"`
		}
		if len(body) == 0 || json.Unmarshal(body, &payload) != nil || len(payload.Attachments) != 1 {
			return fmt.Errorf("captured partial reconcile payload was malformed")
		}
		row := payload.Attachments[0]
		if row["vrfName"] != changedName || row["switchId"] != switchID ||
			row["extraConfig"] != "! changed attachment payload" {
			return fmt.Errorf("partial reconcile submitted an unexpected attachment pair")
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, convergedName, changedName),
		Steps: []resource.TestStep{
			{
				Config: initial,
				Check: resource.ComposeTestCheckFunc(
					checkVRFDefinition(client, fabric, changedName, "Attachment recovery S1"),
					checkVRFBGPCredential(client, fabric, changedName, initialSecret),
					checkVRFAttachment(client, fabric, convergedName, switchID, true, "", "pending"),
					checkVRFAttachment(client, fabric, changedName, switchID, true, "", "pending"),
				),
			},
			{
				PreConfig: func() {
					attachmentWrites.Store(0)
					definitionPUTs.Store(0)
					injectedResponses.Store(0)
					injectedRecoveryReads.Store(0)
					capturedWrite.Store([]byte{})
					accountingWindow.Store(true)
					injectFailure.Store(true)
					t.Setenv("TF_VAR_vrf_bgp_password", updatedSecret)
				},
				Config:      updated,
				ExpectError: expectedFailure,
			},
			{
				PreConfig: func() {
					if count := injectedResponses.Load(); count != 1 {
						t.Fatalf("injected %d reconcile failures; expected one", count)
					}
					if count := injectedRecoveryReads.Load(); count != 1 {
						t.Fatalf("injected %d definition recovery failures; expected one", count)
					}
					if count := definitionPUTs.Load(); count != 1 {
						t.Fatalf("partial reconciliation sent %d definition PUTs; expected one", count)
					}
					if count := attachmentWrites.Load(); count != 1 {
						t.Fatalf("partial reconciliation sent %d attachment writes; expected one", count)
					}
					if err := checkSubmittedPair(); err != nil {
						t.Fatal(err)
					}
					concealedRetryReads.Store(0)
					concealRetryCredential.Store(true)
					injectFailure.Store(false)
				},
				Config: updated,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						concealRetryCredential.Store(false)
						accountingWindow.Store(false)
						if count := concealedRetryReads.Load(); count == 0 {
							return errors.New("partial reconcile recovery did not exercise concealed same-type credential readback")
						}
						if count := definitionPUTs.Load(); count != 1 {
							return fmt.Errorf("partial reconcile recovery repeated the completed definition PUT: total=%d", count)
						}
						if count := attachmentWrites.Load(); count != 1 {
							return fmt.Errorf("partial reconcile recovery repeated the completed attachment write: total=%d", count)
						}
						return nil
					},
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+changedName+".vrf_description", "Attachment recovery S2"),
					checkVRFBGPCredentialState(changedName, updatedSecret),
					checkVRFDefinition(client, fabric, changedName, "Attachment recovery S2"),
					checkVRFBGPCredential(client, fabric, changedName, updatedSecret),
					checkVRFAttachment(client, fabric, convergedName, switchID, true, "", "pending"),
					checkVRFAttachment(client, fabric, changedName, switchID, true, "! changed attachment payload", "pending"),
				),
			},
			{Config: updated, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceFabricPathEscaping(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, and nd.pwd must be set for the VRF fabric-path acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	fabric := "TF_ACC/FABRIC_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName := "TF_ACC_VRF_PATH_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	switchID := "TF_ACC_PATH_SWITCH"
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	inventoryPath := fabricPath + "/switches"
	var fabricReads atomic.Int32
	var inventoryReads atomic.Int32
	var writes atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		if req.Method == http.MethodGet && requestPath == fabricPath {
			fabricReads.Add(1)
			writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
				"name": fabric, "category": "fabric",
				"management": map[string]any{"type": "vxlanIbgp", "l3VniNoVlanDefaultOption": false},
			})
			return true
		}
		if req.Method == http.MethodGet && requestPath == inventoryPath {
			inventoryReads.Add(1)
			writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"switches": []any{}})
			return true
		}
		if strings.HasPrefix(requestPath, "/api/v1/manage/fabrics/") &&
			(req.Method == http.MethodPost || req.Method == http.MethodPut || req.Method == http.MethodDelete) {
			writes.Add(1)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	model := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, false)
	var stepCount int
	config := vrfsConfigForStep(t, &stepCount, map[string]string{
		"RscName": "fabric_path_escaping", "UseProviderVariables": "true",
	}, model)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      config,
			ExpectError: regexp.MustCompile(`does\s+not\s+identify\s+a switch`),
		}},
	})
	if fabricReads.Load() == 0 || inventoryReads.Load() == 0 {
		t.Fatalf("escaped fabric path was not used for both fabric and inventory reads: fabric=%d inventory=%d", fabricReads.Load(), inventoryReads.Load())
	}
	if count := writes.Load(); count != 0 {
		t.Fatalf("fabric-path validation sent %d mutating requests", count)
	}
}

func TestAccVrfsResourceHostValidation(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF host-validation acceptance test")
	}
	if len(cfg.ND.Switches) == 0 || cfg.ND.Switches[0] == "" {
		t.Skip("nd.switches must contain an independent switch serial for the VRF host-validation acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	t.Setenv("TF_VAR_vrf_bgp_password", "TfAccResolvedValidatorSecret")
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	switchID := cfg.ND.Switches[0]
	vrfName := "TF_ACC_VRF_HOST_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/"
	var writes atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		mutatingPost := req.Method == http.MethodPost && !strings.HasSuffix(requestPath, "/vrfAttachments/query")
		if strings.HasPrefix(requestPath, fabricPath) &&
			(mutatingPost || req.Method == http.MethodPut || req.Method == http.MethodDelete) {
			writes.Add(1)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	var stepCount int
	render := func(model *resource_vrfs.NDFCVrfsModel, options map[string]string) string {
		configMap := map[string]string{"RscName": "host_validation", "UseProviderVariables": "true"}
		for key, value := range options {
			configMap[key] = value
		}
		return vrfsConfigForStep(t, &stepCount, configMap, model)
	}
	definitionModel := func(update func(*resource_vrfs.NDFCFabricDataTrmDataValue)) *resource_vrfs.NDFCVrfsModel {
		model := vrfsDefinitionModel(fabric, map[string]string{vrfName: "VRF host validation"})
		if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
			update(&vrf.FabricData.TrmData)
		}) {
			t.Fatal("failed to configure the VRF host-validation model")
		}
		return model
	}
	attachmentModel := func(update func(*resource_vrfs.NDFCInstanceValuesValue)) *resource_vrfs.NDFCVrfsModel {
		model := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, false)
		if !helper.UpdateVrfAttachment(&model, vrfName, switchID, func(attachment *resource_vrfs.NDFCAttachListValue) {
			update(&attachment.InstanceValues)
		}) {
			t.Fatal("failed to configure the VRF attachment host-validation model")
		}
		return model
	}

	invalidIPv4 := definitionModel(func(trm *resource_vrfs.NDFCFabricDataTrmDataValue) {
		trm.RpAddress = "not-an-ipv4-host"
	})
	invalidMulticast := definitionModel(func(trm *resource_vrfs.NDFCFabricDataTrmDataValue) {
		trm.UnderlayMulticastAddress = "192.0.2.10"
	})
	invalidIPv6 := definitionModel(func(trm *resource_vrfs.NDFCFabricDataTrmDataValue) {
		trm.Ipv6RpAddress = "192.0.2.11"
	})
	invalidLoopback4 := attachmentModel(func(values *resource_vrfs.NDFCInstanceValuesValue) {
		values.LoopbackIpv4 = "2001:db8::10"
	})
	invalidLoopback6 := attachmentModel(func(values *resource_vrfs.NDFCInstanceValuesValue) {
		values.LoopbackIpv6 = "192.0.2.12"
	})
	base := vrfsDefinitionModel(fabric, map[string]string{vrfName: "VRF host validation"})
	unknownDefinition := render(base, map[string]string{
		"VrfHostExpressionField": "rp_address", "VrfHostExpressionName": vrfName,
		"VrfHostExpressionValue": "not-an-ipv4-host",
	})
	unknownAttachmentBase := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, false)
	unknownAttachment := render(unknownAttachmentBase, map[string]string{
		"VrfHostExpressionField": "loopback_ipv4", "VrfHostExpressionName": vrfName,
		"VrfHostExpressionSelector": switchID, "VrfHostExpressionValue": "2001:db8::10",
	})
	bgpModel := vrfsDefinitionModel(fabric, map[string]string{vrfName: "VRF resolved schema validation"})
	if !helper.UpdateVrf(&bgpModel, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.BgpPassword = "configured-through-sensitive-variable"
		vrf.FabricData.BgpPasswordType = "type6"
	}) {
		t.Fatal("failed to configure the resolved BGP validation model")
	}
	unknownEmptyBGPPair := render(bgpModel, map[string]string{
		"VrfHostExpressionField": "bgp_pair", "VrfHostExpressionName": vrfName,
		"VrfHostExpressionValue": "",
	})
	unknownBGPType := render(bgpModel, map[string]string{
		"VrfHostExpressionField": "bgp_password_type", "VrfHostExpressionName": vrfName,
		"VrfHostExpressionValue": "invalid-key-type",
	})
	unknownMTU := render(base, map[string]string{
		"VrfHostExpressionField": "mtu", "VrfHostExpressionName": vrfName,
		"VrfHostExpressionValue": "67",
	})
	unknownRouteTarget := render(base, map[string]string{
		"VrfHostExpressionField": "route_target_import", "VrfHostExpressionName": vrfName,
		"VrfHostExpressionValue": "not-a-route-target",
	})
	unknownVRFName := render(base, map[string]string{
		"VrfHostExpressionField": "vrf_name", "VrfHostExpressionName": vrfName,
		"VrfHostExpressionValue": " invalid resolved VRF ",
	})
	baseline := render(base, nil)

	type rejectedConfig struct {
		config string
		error  *regexp.Regexp
	}
	rejected := []rejectedConfig{
		{render(invalidIPv4, nil), regexp.MustCompile(`(?i)(invalid IP host|IP host address)`)},
		{render(invalidMulticast, nil), regexp.MustCompile(`(?i)(multicast.*address|multicast.*host)`)},
		{render(invalidIPv6, nil), regexp.MustCompile(`(?i)(IPv6.*host|host.*IPv6)`)},
		{render(invalidLoopback4, nil), regexp.MustCompile(`(?i)(IPv4.*host|host.*IPv4)`)},
		{render(invalidLoopback6, nil), regexp.MustCompile(`(?i)(IPv6.*host|host.*IPv6)`)},
		{render(base, map[string]string{
			"VrfExplicitEmptyField": "overlay_multicast_groups", "VrfExplicitEmptyName": vrfName,
		}), regexp.MustCompile(`(?i)(at least 1|must not be empty|explicit empty)`)},
		{render(base, map[string]string{
			"VrfExplicitEmptyField": "ipv6_overlay_multicast_group", "VrfExplicitEmptyName": vrfName,
		}), regexp.MustCompile(`(?i)(at least 1|must not be empty|explicit empty)`)},
		{unknownDefinition, regexp.MustCompile(`(?i)(invalid IP host|IP host address)`)},
		{unknownAttachment, regexp.MustCompile(`(?i)(IPv4.*host|host.*IPv4)`)},
		{unknownEmptyBGPPair, regexp.MustCompile(`(?i)(at least 1|must not be empty|bgp_password must not be empty)`)},
		{unknownBGPType, regexp.MustCompile(`(?i)(one of|invalid-key-type)`)},
		{unknownMTU, regexp.MustCompile(`(?i)(between\s+68\s+and\s+9216|outside\s+the\s+valid\s+range)`)},
		{unknownRouteTarget, regexp.MustCompile(`(?i)(route target|two-part numeric)`)},
		{unknownVRFName, regexp.MustCompile(`(?i)(leading\s+or\s+trailing\s+whitespace|VRF\s+name)`)},
	}
	steps := make([]resource.TestStep, 0, len(rejected)+1)
	for _, testCase := range rejected {
		testCase := testCase
		steps = append(steps, resource.TestStep{
			PreConfig: func() {
				if count := writes.Swap(0); count != 0 {
					t.Fatalf("rejected host configuration sent %d mutating VRF requests", count)
				}
			},
			Config:      testCase.config,
			ExpectError: testCase.error,
		})
	}
	// The expression-backed cases above exercise Create. Establish a valid
	// resource, then repeat representative definition and attachment failures
	// through Update so both mutation entry points recheck apply-time values.
	steps = append(steps, resource.TestStep{
		PreConfig: func() {
			if count := writes.Swap(0); count != 0 {
				t.Fatalf("rejected host configuration sent %d mutating VRF requests", count)
			}
		},
		Config: baseline,
		Check: func(_ *terraform.State) error {
			if count := writes.Swap(0); count == 0 {
				return fmt.Errorf("host-validation baseline sent no mutating VRF request")
			}
			return nil
		},
	})
	steps = append(steps,
		resource.TestStep{
			Config:      unknownEmptyBGPPair,
			ExpectError: regexp.MustCompile(`(?i)(at least 1|must not be empty|bgp_password must not be empty)`),
		},
		resource.TestStep{
			PreConfig: func() {
				if count := writes.Swap(0); count != 0 {
					t.Fatalf("rejected unknown BGP credential update sent %d mutating VRF requests", count)
				}
			},
			Config:      unknownDefinition,
			ExpectError: regexp.MustCompile(`(?i)(invalid IP host|IP host address)`),
		},
		resource.TestStep{
			PreConfig: func() {
				if count := writes.Swap(0); count != 0 {
					t.Fatalf("rejected unknown definition host update sent %d mutating VRF requests", count)
				}
			},
			Config:      unknownAttachment,
			ExpectError: regexp.MustCompile(`(?i)(IPv4.*host|host.*IPv4)`),
		},
		resource.TestStep{
			PreConfig: func() {
				if count := writes.Swap(0); count != 0 {
					t.Fatalf("rejected unknown attachment host update sent %d mutating VRF requests", count)
				}
			},
			Config: baseline,
			Check: func(_ *terraform.State) error {
				if count := writes.Swap(0); count != 0 {
					return fmt.Errorf("attachment host-validation recovery sent %d mutating VRF requests", count)
				}
				return nil
			},
		},
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps:                    steps,
	})
}

func mutateVRFsProxyJSON(response *http.Response, mutate func(map[string]any) error) error {
	originalBody := response.Body
	body, err := io.ReadAll(originalBody)
	if err != nil {
		_ = originalBody.Close()
		return err
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		_ = originalBody.Close()
		return err
	}
	if err := mutate(decoded); err != nil {
		_ = originalBody.Close()
		return err
	}
	body, err = json.Marshal(decoded)
	if err != nil {
		_ = originalBody.Close()
		return err
	}
	if err := originalBody.Close(); err != nil {
		return err
	}
	response.Body = io.NopCloser(bytes.NewReader(body))
	response.ContentLength = int64(len(body))
	response.Header.Set("Content-Type", "application/json")
	response.Header.Set("Content-Length", strconv.Itoa(len(body)))
	response.Header.Del("Content-Encoding")
	return nil
}

func registerVRFSecretLogScan(t *testing.T, logPath string, secrets ...string) {
	t.Helper()
	values := append([]string(nil), secrets...)
	t.Cleanup(func() {
		logData, err := os.ReadFile(logPath)
		if errors.Is(err, os.ErrNotExist) {
			return
		}
		if err != nil {
			t.Errorf("read VRF credential diagnostic log: %v", err)
			return
		}
		for _, secret := range values {
			if secret != "" && bytes.Contains(logData, []byte(secret)) {
				t.Error("VRF credential diagnostic log contained a configured password")
			}
		}
	})
}

func vrfsWrappedDiagnosticPattern(value string) string {
	return strings.ReplaceAll(regexp.QuoteMeta(value), " ", `\s+`)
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

func writeVRFsProxyJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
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
	prefix := "vrfs." + vrfName + ".attach_list." + switchID
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrfName+".attach_list.%", "1"),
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
		attribute := "vrfs." + vrfName + ".attach_list." + selector + ".vlan"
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
	attachmentPrefix := definitionPrefix + ".attach_list." + selector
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
	return checkVRFsDefinitionOnlyImportStateValues(fabricName, "", "", names...)
}

func checkVRFsDefinitionOnlyImportStateWithCredential(fabricName, name, password, passwordType string) resource.ImportStateCheckFunc {
	return checkVRFsDefinitionOnlyImportStateValues(fabricName, password, passwordType, name)
}

func checkVRFsDefinitionOnlyImportStateValues(fabricName, expectedPassword, expectedPasswordType string, names ...string) resource.ImportStateCheckFunc {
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
		if state.Attributes["deploy"] != "false" {
			return fmt.Errorf("expected imported deploy=false")
		}
		if state.Attributes["vrfs.%"] != strconv.Itoa(len(sortedNames)) {
			return fmt.Errorf("expected %d imported VRFs", len(sortedNames))
		}
		for _, name := range sortedNames {
			prefix := "vrfs." + name
			if count := state.Attributes[prefix+".attach_list.%"]; count != "" && count != "0" {
				return fmt.Errorf("expected imported VRF %q to have an empty definition-only attachment map", name)
			}
			for attribute := range state.Attributes {
				if strings.HasPrefix(attribute, prefix+".attach_list.") && attribute != prefix+".attach_list.%" {
					return fmt.Errorf("expected imported VRF %q not to adopt attachment state", name)
				}
			}
			password := state.Attributes[prefix+".bgp_password"]
			passwordType := state.Attributes[prefix+".bgp_password_type"]
			if expectedPassword == "" {
				if password != "" || passwordType != "" {
					return fmt.Errorf("expected imported VRF %q to omit the BGP credential pair", name)
				}
				continue
			}
			if password != expectedPassword || passwordType != expectedPasswordType {
				return fmt.Errorf("expected imported VRF %q to retain the complete BGP credential pair", name)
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
	if cfg.ND.Domain != "" {
		t.Setenv("ND_DOMAIN", cfg.ND.Domain)
	}

	// Register the shared controller hygiene check before case-specific cleanup.
	// Testing cleanup runs in LIFO order, so exact-name sweepers and Terraform
	// destroy finish before this read-only check examines the two active leaves.
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" || len(cfg.ND.Switches) < 2 {
		return
	}
	switches := append([]string(nil), cfg.ND.Switches[:2]...)
	if switches[0] == "" || switches[1] == "" || switches[0] == switches[1] {
		return
	}
	client := newVRFsAcceptanceClient(t, cfg)
	t.Cleanup(func() {
		defer client.HttpClient.CloseIdleConnections()
		verifyVRFsSwitchesCleanAfterTest(t, client, cfg.ND.Fabric, switches)
	})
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
		cfg.ND.Domain,
		insecure,
		nd.MaxRetries(0),
		nd.RequestTimeout(30),
	)
	if err != nil {
		t.Fatalf("failed to create VRF acceptance client: %v", err)
	}
	return &client
}

func unusedVRFIDForTest(t *testing.T, client *nd.Client, fabricName string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	used := make(map[int64]struct{})
	const pageSize = 100
	for offset := 0; ; {
		query := url.Values{
			"offset": {strconv.Itoa(offset)},
			"max":    {strconv.Itoa(pageSize)},
		}
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		response, err := client.GetRawJson(
			"/manage/fabrics/"+url.PathEscape(fabricName)+"/vrfs?"+query.Encode(),
			opts.Mods(nil)...,
		)
		if err != nil {
			t.Fatalf("VRF inventory read for collision-free ID failed: %v", err)
		}
		var page struct {
			VRFs []struct {
				VRFID *int64 `json:"vrfId"`
			} `json:"vrfs"`
			Meta struct {
				Counts struct {
					Remaining int `json:"remaining"`
					Total     int `json:"total"`
				} `json:"counts"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(response, &page); err != nil {
			t.Fatalf("VRF inventory read for collision-free ID was malformed: %v", err)
		}
		for _, vrf := range page.VRFs {
			if vrf.VRFID != nil {
				used[*vrf.VRFID] = struct{}{}
			}
		}
		offset += len(page.VRFs)
		if page.Meta.Counts.Remaining == 0 {
			break
		}
		if len(page.VRFs) == 0 || offset >= page.Meta.Counts.Total {
			t.Fatal("VRF inventory pagination did not expose every ID")
		}
	}
	start := int64(acctest.RandIntRange(1000000, 16000000))
	for candidate := start; candidate <= 16777214; candidate++ {
		if _, found := used[candidate]; !found {
			return candidate
		}
	}
	for candidate := int64(1); candidate < start; candidate++ {
		if _, found := used[candidate]; !found {
			return candidate
		}
	}
	t.Fatal("Nexus Dashboard has no free VRF ID")
	return 0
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
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric != fabricName || len(cfg.ND.Switches) < 2 {
		t.Fatalf("VRF acceptance readiness requires the first two switches for fabric %q", fabricName)
	}
	switchIDs := append([]string(nil), cfg.ND.Switches[:2]...)
	if !slices.Contains(switchIDs, switchID) {
		t.Fatalf("VRF acceptance switch %q is not one of the first two testbed switches", switchID)
	}
	requireVRFsSwitchesClean(t, client, fabricName, switchIDs)
}

func requireVRFsSwitchesClean(t *testing.T, client *nd.Client, fabricName string, switchIDs []string) {
	t.Helper()
	cleanPending, err := waitVRFsSwitchesClean(client, fabricName, switchIDs)
	if err != nil {
		t.Fatalf("VRF acceptance readiness did not converge within twelve minutes: %v", err)
	}
	logVRFsCleanPending(t, "readiness", cleanPending)
}

func verifyVRFsSwitchesCleanAfterTest(t *testing.T, client *nd.Client, fabricName string, switchIDs []string) {
	t.Helper()
	cleanPending, err := waitVRFsSwitchesClean(client, fabricName, switchIDs)
	if err != nil {
		t.Errorf("VRF acceptance cleanup did not leave the first two switches clean within twelve minutes: %v", err)
		return
	}
	logVRFsCleanPending(t, "post-case hygiene", cleanPending)
}

func logVRFsCleanPending(t *testing.T, stage string, switchIDs []string) {
	t.Helper()
	if len(switchIDs) == 0 {
		return
	}
	t.Logf("VRF acceptance %s accepted clean-pending config sync for switches %v; discovery, modes, freeze, and pending configuration are healthy", stage, switchIDs)
}

func waitVRFsSwitchesClean(client *nd.Client, fabricName string, switchIDs []string) ([]string, error) {
	var lastErr error
	var cleanPending []string
	if err := utils.PollUntil(context.Background(), 7*time.Second, 12*time.Minute, func(ctx context.Context) (bool, error) {
		cleanPending, lastErr = checkVRFsSwitchesClean(ctx, client, fabricName, switchIDs)
		return lastErr == nil, nil
	}); err != nil {
		return nil, lastErr
	}
	return cleanPending, nil
}

func checkVRFsSwitchesClean(ctx context.Context, client *nd.Client, fabricName string, switchIDs []string) ([]string, error) {
	if len(switchIDs) != 2 {
		return nil, fmt.Errorf("VRF acceptance cleanup requires exactly two switch identities")
	}
	if switchIDs[0] == "" || switchIDs[1] == "" || switchIDs[0] == switchIDs[1] {
		return nil, fmt.Errorf("VRF acceptance cleanup requires two distinct nonempty switch identities")
	}
	fabricPath := url.PathEscape(fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	inventory := api.NewInventoryAPI(client, fabricName).SetOperation(api.OpGetAllSwitches).WithFabric(fabricPath)
	body, err := inventory.Get(opts.Mods(nil)...)
	if err != nil {
		return nil, fmt.Errorf("could not read switches: %w", err)
	}
	var response vrfsSwitchReadinessResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("switch inventory was malformed")
	}
	bySwitch := make(map[string]struct {
		DiscoveryStatus       string
		DiscoveryStatusDetail string
		ConfigSyncStatus      string
		SystemMode            string
		DiscoveredSystemMode  string
		IntendedSystemMode    string
	}, len(response.Switches))
	wanted := map[string]struct{}{switchIDs[0]: {}, switchIDs[1]: {}}
	for _, item := range response.Switches {
		if _, requested := wanted[item.SerialNumber]; requested {
			if _, duplicate := bySwitch[item.SerialNumber]; duplicate {
				return nil, fmt.Errorf("switch %q matched duplicate inventory records", item.SerialNumber)
			}
			bySwitch[item.SerialNumber] = struct {
				DiscoveryStatus       string
				DiscoveryStatusDetail string
				ConfigSyncStatus      string
				SystemMode            string
				DiscoveredSystemMode  string
				IntendedSystemMode    string
			}{
				DiscoveryStatus:       item.AdditionalData.DiscoveryStatus,
				DiscoveryStatusDetail: item.AdditionalData.DiscoveryStatusDetail,
				ConfigSyncStatus:      item.AdditionalData.ConfigSyncStatus,
				SystemMode:            item.AdditionalData.SystemMode,
				DiscoveredSystemMode:  item.AdditionalData.DiscoveredSystemMode,
				IntendedSystemMode:    item.AdditionalData.IntendedSystemMode,
			}
		}
	}
	cleanPending := make([]string, 0, len(switchIDs))
	for _, switchID := range switchIDs {
		status, found := bySwitch[switchID]
		if !found {
			return nil, fmt.Errorf("switch %q was absent from inventory", switchID)
		}
		if !strings.EqualFold(status.DiscoveryStatus, "ok") || !strings.EqualFold(status.DiscoveryStatusDetail, "ok") ||
			status.SystemMode != "normal" ||
			status.DiscoveredSystemMode != "normal" || status.IntendedSystemMode != "normal" {
			return nil, fmt.Errorf(
				"VRF acceptance switch %q is not ready: discovery=%q detail=%q config_sync=%q modes=%q/%q/%q",
				switchID, status.DiscoveryStatus, status.DiscoveryStatusDetail, status.ConfigSyncStatus,
				status.SystemMode, status.DiscoveredSystemMode, status.IntendedSystemMode,
			)
		}
		switch status.ConfigSyncStatus {
		case "inSync":
		case "pending":
			cleanPending = append(cleanPending, switchID)
		default:
			return nil, fmt.Errorf("VRF acceptance switch %q has unsupported config sync status %q", switchID, status.ConfigSyncStatus)
		}
		pendingPath := "/manage/fabrics/" + fabricPath + "/switches/" + url.PathEscape(switchID) + "/pendingConfig"
		pending, err := client.GetRawJson(pendingPath, opts.Mods(nil)...)
		if err != nil {
			return nil, fmt.Errorf("switch %q pending configuration could not be read: %w", switchID, err)
		}
		var envelope struct {
			PendingConfigs json.RawMessage `json:"pendingConfigs"`
		}
		if err := json.Unmarshal(pending, &envelope); err != nil || envelope.PendingConfigs == nil {
			return nil, fmt.Errorf("switch %q pending configuration response was malformed", switchID)
		}
		var pendingConfigs []json.RawMessage
		if err := json.Unmarshal(envelope.PendingConfigs, &pendingConfigs); err != nil || pendingConfigs == nil {
			return nil, fmt.Errorf("switch %q pending configuration evidence was malformed", switchID)
		}
		if bytes.Contains(bytes.ToUpper(envelope.PendingConfigs), []byte("TF_ACC")) {
			return nil, fmt.Errorf("switch %q pending configuration still references a TF_ACC fixture", switchID)
		}
	}
	body, err = client.GetRawJson("/manage/fabrics/"+fabricPath+"/deploymentFreeze", opts.Mods(nil)...)
	if err != nil {
		return nil, fmt.Errorf("could not read deployment freeze: %w", err)
	}
	var freeze vrfsDeploymentFreezeResponse
	if err := json.Unmarshal(body, &freeze); err != nil || freeze.DeploymentFreeze == nil {
		return nil, fmt.Errorf("deployment freeze response was invalid")
	}
	if *freeze.DeploymentFreeze {
		return nil, fmt.Errorf("fabric %q has deployment freeze enabled", fabricName)
	}
	return cleanPending, nil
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

func requireVRFAttachmentsTerminalForTest(t *testing.T, client *nd.Client, fabricName string, vrfNames []string, switchID string, attached bool, status string) {
	t.Helper()
	var lastErr error
	if err := utils.PollUntil(context.Background(), 5*time.Second, 2*time.Minute, func(context.Context) (bool, error) {
		for _, vrfName := range vrfNames {
			rows, err := readVRFAttachmentsForTest(client, fabricName, vrfName, switchID)
			if err != nil {
				lastErr = err
				return false, nil
			}
			if len(rows) != 1 || rows[0].Attach == nil || *rows[0].Attach != attached || rows[0].Status != status {
				lastErr = fmt.Errorf("VRF %q attachment did not reach attached=%t status=%q", vrfName, attached, status)
				return false, nil
			}
		}
		return true, nil
	}); err != nil {
		t.Fatalf("VRF attachment terminal-state barrier did not converge: %v", lastErr)
	}
}

// sweepVRFsByPrefixForTest is an emergency cleanup for the multi-VRF case.
// It is intentionally limited to the run-specific prefix and the first two
// testbed switches; it never recalculates the fabric or deploys a switch.
func sweepVRFsByPrefixForTest(t *testing.T, client *nd.Client, fabricName, prefix string, switchIDs []string) {
	t.Helper()
	const namespace = "TF_ACC_VRF_CLEAN_"
	runID := strings.TrimSuffix(strings.TrimPrefix(prefix, namespace), "_")
	validRunID := len(runID) == 7
	for _, character := range runID {
		validRunID = validRunID && (character >= 'A' && character <= 'Z' || character >= '0' && character <= '9')
	}
	if !strings.HasPrefix(prefix, namespace) || !strings.HasSuffix(prefix, "_") || !validRunID {
		t.Errorf("refusing unsafe VRF cleanup prefix %q", prefix)
		return
	}
	names, err := vrfNamesWithPrefixForTest(client, fabricName, prefix)
	if err != nil {
		t.Errorf("list VRFs for %q cleanup: %v", prefix, err)
		return
	}
	if len(names) == 0 {
		return
	}
	if len(switchIDs) != 2 {
		t.Errorf("VRF prefix cleanup requires exactly the first two testbed switches")
		return
	}

	for _, vrfName := range names {
		attachments := make([]map[string]any, 0, len(switchIDs))
		cleanupSwitches := make([]string, 0, len(switchIDs))
		for _, switchID := range switchIDs {
			rows, err := readVRFAttachmentsForTest(client, fabricName, vrfName, switchID)
			if err != nil {
				t.Errorf("query VRF %q during prefix cleanup: %v", vrfName, err)
				return
			}
			if len(rows) == 0 {
				continue
			}
			if len(rows) != 1 || rows[0].SwitchID != switchID || rows[0].Attach == nil {
				t.Errorf("VRF %q prefix cleanup found an invalid attachment identity on switch %q", vrfName, switchID)
				return
			}
			if !*rows[0].Attach && rows[0].Status == "notApplicable" {
				continue
			}
			cleanupSwitches = append(cleanupSwitches, switchID)
			if *rows[0].Attach {
				attachments = append(attachments, map[string]any{
					"vrfName": vrfName, "switchId": switchID, "attach": false,
				})
			}
		}
		if len(attachments) != 0 {
			payload, err := json.Marshal(map[string]any{"attachments": attachments})
			if err != nil {
				t.Errorf("encode VRF %q prefix detach: %v", vrfName, err)
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			request := api.NewVrfAPI(client, fabricName).Attachments()
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			result, requestErr := request.Post(payload, &opts)
			requestErr = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), requestErr)
			cancel()
			if requestErr != nil {
				t.Errorf("detach VRF %q during prefix cleanup: %v", vrfName, requestErr)
				return
			}
		}
		if len(cleanupSwitches) == 0 {
			continue
		}
		scope, err := json.Marshal(map[string]any{"vrfNames": []string{vrfName}, "switchIds": cleanupSwitches})
		if err != nil {
			t.Errorf("encode VRF %q cleanup deployment scope: %v", vrfName, err)
			return
		}
		guard := ndapi.Acquire(fabricName, "", ndapi.LockDeploy)
		deploymentErr := func() error {
			defer guard.Release()
			for _, request := range []*api.VrfAPI{
				api.NewVrfAPI(client, fabricName).Preview(),
				api.NewVrfAPI(client, fabricName).Deploy(),
			} {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
				result, requestErr := request.DeployPost(scope, &opts)
				requestErr = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), requestErr)
				cancel()
				if requestErr != nil {
					return requestErr
				}
			}
			return nil
		}()
		if deploymentErr != nil {
			t.Errorf("deploy VRF %q prefix cleanup: %v", vrfName, deploymentErr)
			return
		}
		var lastErr error
		if err := utils.PollUntil(context.Background(), 5*time.Second, 2*time.Minute, func(context.Context) (bool, error) {
			for _, switchID := range cleanupSwitches {
				rows, err := readVRFAttachmentsForTest(client, fabricName, vrfName, switchID)
				if err != nil {
					lastErr = err
					return false, nil
				}
				if len(rows) == 0 {
					continue
				}
				if len(rows) != 1 || rows[0].Attach == nil || *rows[0].Attach || rows[0].Status != "notApplicable" {
					lastErr = fmt.Errorf("VRF %q switch %q cleanup attachment is not terminal", vrfName, switchID)
					return false, nil
				}
			}
			return true, nil
		}); err != nil {
			t.Errorf("VRF %q prefix cleanup did not converge: %v", vrfName, lastErr)
			return
		}
	}

	removeVRFDefinitionsForTest(t, client, fabricName, names...)
}

func vrfNamesWithPrefixForTest(client *nd.Client, fabricName, prefix string) ([]string, error) {
	const pageSize = 100
	names := make([]string, 0)
	for offset := 0; ; {
		query := url.Values{"offset": {strconv.Itoa(offset)}, "max": {strconv.Itoa(pageSize)}}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		body, err := client.GetRawJson("/manage/fabrics/"+url.PathEscape(fabricName)+"/vrfs?"+query.Encode(), opts.Mods(nil)...)
		cancel()
		if err != nil {
			return nil, err
		}
		var page struct {
			VRFs []struct {
				VRFName string `json:"vrfName"`
			} `json:"vrfs"`
			Meta struct {
				Counts struct {
					Remaining int `json:"remaining"`
					Total     int `json:"total"`
				} `json:"counts"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("malformed VRF inventory: %w", err)
		}
		for _, vrf := range page.VRFs {
			if strings.HasPrefix(vrf.VRFName, prefix) {
				names = append(names, vrf.VRFName)
			}
		}
		offset += len(page.VRFs)
		if page.Meta.Counts.Remaining == 0 {
			break
		}
		if len(page.VRFs) == 0 || offset >= page.Meta.Counts.Total {
			return nil, fmt.Errorf("VRF inventory pagination stopped before all prefix rows were read")
		}
	}
	sort.Strings(names)
	return names, nil
}

func externalAttachVRFAttachmentForTest(t *testing.T, client *nd.Client, fabricName, vrfName, switchID string) {
	t.Helper()
	definition, err := readVRFDefinitionForTest(client, fabricName, vrfName)
	if err != nil {
		t.Fatalf("read VRF before out-of-band attachment: %v", err)
	}
	attachment := map[string]any{
		"vrfName": vrfName, "switchId": switchID, "attach": true, "extraConfig": "",
	}
	if definition.VLANID != nil {
		attachment["vlanId"] = *definition.VLANID
	}
	payload, err := json.Marshal(map[string]any{"attachments": []map[string]any{attachment}})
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
		t.Fatalf("attach out-of-band VRF attachment fixture: %v", err)
	}

	var lastErr error
	if err := utils.PollUntil(context.Background(), time.Second, 30*time.Second, func(context.Context) (bool, error) {
		attachments, err := readVRFAttachmentsForTest(client, fabricName, vrfName, switchID)
		if err != nil {
			lastErr = err
			return false, nil
		}
		if len(attachments) != 1 || attachments[0].Attach == nil {
			lastErr = fmt.Errorf("VRF %q out-of-band attach returned %d invalid rows", vrfName, len(attachments))
			return false, nil
		}
		if *attachments[0].Attach {
			return true, nil
		}
		lastErr = fmt.Errorf("VRF %q attachment remained detached", vrfName)
		return false, nil
	}); err != nil {
		t.Fatalf("out-of-band attachment did not become visible: %v", lastErr)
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
