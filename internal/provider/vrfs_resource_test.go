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
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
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
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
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
		Description          string   `json:"vrfDescription"`
		InterfaceDescription string   `json:"vrfInterfaceDescription"`
		RouteTargetImport    []string `json:"routeTargetImport"`
		RouteTargetExport    []string `json:"routeTargetExport"`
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

func checkVRFWireFields(section string, actual map[string]json.RawMessage, expected map[string]any) error {
	for key, value := range expected {
		raw, present := actual[key]
		if value == nil {
			if present {
				return fmt.Errorf("ND still returned cleared %s.%s", section, key)
			}
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil || !present || !bytes.Equal(bytes.TrimSpace(raw), encoded) {
			return fmt.Errorf("ND returned an unexpected value for %s.%s", section, key)
		}
	}
	return nil
}

func vrfOmittedFieldChecks(resourceName string, parent tfjsonpath.Path, fields ...string) (resource.ConfigPlanChecks, []statecheck.StateCheck) {
	planChecks := []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)}
	stateChecks := make([]statecheck.StateCheck, 0, len(fields))
	for _, field := range fields {
		path := parent.AtMapKey(field)
		planChecks = append(planChecks, plancheck.ExpectKnownValue(resourceName, path, knownvalue.Null()))
		stateChecks = append(stateChecks, statecheck.ExpectKnownValue(resourceName, path, knownvalue.Null()))
	}
	return resource.ConfigPlanChecks{PreApply: planChecks}, stateChecks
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

	createPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric) + "/vrfs"
	firstPath, secondPath := createPath+"/"+url.PathEscape(firstName), createPath+"/"+url.PathEscape(secondName)
	var initialCreateChecked, expectConfiguredPUT, configuredPUTChecked atomic.Bool
	var expectedPUTCore map[string]any
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		if req.Method == http.MethodPut && requestPath == secondPath {
			http.Error(w, "A definition PUT targeted the unchanged VRF", http.StatusBadRequest)
			return true
		}
		if req.Method == http.MethodPut && requestPath == firstPath && expectConfiguredPUT.Load() {
			body, err := io.ReadAll(req.Body)
			var payload map[string]json.RawMessage
			var core map[string]json.RawMessage
			if err != nil || json.Unmarshal(body, &payload) != nil || len(payload) != 4 ||
				payload["fabricName"] == nil || payload["vrfName"] == nil || payload["vrfType"] == nil ||
				json.Unmarshal(payload["coreData"], &core) != nil {
				http.Error(w, "The definition PUT must contain only identity and configured core fields", http.StatusBadRequest)
				return true
			}
			if err := checkVRFWireFields("coreData", core, expectedPUTCore); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return true
			}
			configuredPUTChecked.Store(true)
			req.Body = io.NopCloser(bytes.NewReader(body))
			return false
		}
		if initialCreateChecked.Load() || req.Method != http.MethodPost || requestPath != createPath {
			return false
		}
		body, err := io.ReadAll(req.Body)
		var request struct {
			VRFs []map[string]json.RawMessage `json:"vrfs"`
		}
		if err != nil || json.Unmarshal(body, &request) != nil {
			http.Error(w, "Could not decode the VRF create request", http.StatusBadRequest)
			return true
		}
		for _, vrf := range request.VRFs {
			var name string
			if json.Unmarshal(vrf["vrfName"], &name) != nil {
				http.Error(w, "Could not decode the VRF create name", http.StatusBadRequest)
				return true
			}
			if name != firstName {
				continue
			}
			if len(vrf) != 4 || vrf["fabricName"] == nil || vrf["vrfType"] == nil ||
				!bytes.Equal(vrf["coreData"], []byte(`{"vrfDescription":"Terraform VRF acceptance create"}`)) {
				http.Error(w, "The VRF create request must contain only identity and the configured description", http.StatusBadRequest)
				return true
			}
			initialCreateChecked.Store(true)
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	var model *resource_vrfs.NDFCVrfsModel
	var allocatedVNI int64
	const (
		rd             = int64(10)
		vlanName       = "TF_VRF_OPTIONAL_CLEAR"
		sviDescription = "Terraform SVI description"
		routeMap       = "FABRIC-RMAP-REDIST-SUBNET"
	)
	type coreOptions struct {
		rd, text, targets, pathsAndSVI bool
	}
	checkCoreFields := func(expected map[string]any) resource.TestCheckFunc {
		return func(state *terraform.State) error {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			request := api.NewVrfAPI(client, cfg.ND.Fabric).Definition(firstName)
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			body, err := request.Get(opts.Mods(nil)...)
			if err := ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), body, err); err != nil {
				return err
			}
			var definition struct {
				FabricName string                     `json:"fabricName"`
				VRFName    string                     `json:"vrfName"`
				VRFID      int64                      `json:"vrfId"`
				CoreData   map[string]json.RawMessage `json:"coreData"`
				FabricData map[string]json.RawMessage `json:"fabricData"`
			}
			if err := json.Unmarshal(body, &definition); err != nil {
				return fmt.Errorf("VRF definition returned malformed JSON")
			}
			if definition.FabricName != cfg.ND.Fabric || definition.VRFName != firstName ||
				definition.VRFID <= 0 {
				return fmt.Errorf("VRF %q returned an unexpected identity", firstName)
			}
			if allocatedVNI == 0 {
				if !initialCreateChecked.Load() {
					return fmt.Errorf("the initial VRF create request was not checked")
				}
				if err := checkVRFWireFields("fabricData", definition.FabricData, map[string]any{
					"advertiseDefaultRoute": true, "advertiseHostRoute": false, "bgpAllowAsInNum": 3,
				}); err != nil {
					return fmt.Errorf("VRF %q: %w", firstName, err)
				}
				allocatedVNI = definition.VRFID
			}
			if definition.VRFID != allocatedVNI {
				return fmt.Errorf("VRF %q did not retain its allocated VNI", firstName)
			}
			if err := checkVRFWireFields("coreData", definition.CoreData, expected); err != nil {
				return fmt.Errorf("VRF %q: %w", firstName, err)
			}
			return resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+firstName+".vrf_id", strconv.FormatInt(allocatedVNI, 10))(state)
		}
	}
	checkRemoval := func(config string, expected map[string]any, fields ...string) resource.TestStep {
		vrfPath := tfjsonpath.New("vrfs").AtMapKey(firstName)
		planChecks, stateChecks := vrfOmittedFieldChecks(vrfsAcceptanceResourceName, vrfPath, fields...)
		return resource.TestStep{
			Config:            config,
			ConfigPlanChecks:  planChecks,
			ConfigStateChecks: stateChecks,
			Check: resource.ComposeTestCheckFunc(
				checkCoreFields(expected),
				checkVRFDefinition(client, cfg.ND.Fabric, secondName, "Terraform VRF acceptance second"),
			),
		}
	}

	coreFields := func(options coreOptions) map[string]any {
		fields := map[string]any{
			"routeDistinguisherId": nil, "vrfVlanName": nil, "vrfInterfaceDescription": nil, "vrfDescription": nil,
			"routeTargetImport": nil, "routeTargetExport": nil, "evpnRouteTargetImport": nil, "evpnRouteTargetExport": nil,
			"mtu": nil, "routingTag": nil, "vrfRouteMap": nil, "v6VrfRouteMap": nil, "maxBgpPaths": nil,
			"maxIbgpPaths": nil, "ipv6LinkLocal": nil, "disableRtAuto": nil,
		}
		if options.rd {
			fields["routeDistinguisherId"] = rd
		}
		if options.text {
			fields["vrfVlanName"] = vlanName
			fields["vrfInterfaceDescription"] = sviDescription
			fields["vrfDescription"] = "Terraform VRF acceptance update"
		}
		if options.targets {
			fields["routeTargetImport"] = []string{"65000:501"}
			fields["routeTargetExport"] = []string{"65000:502"}
			fields["evpnRouteTargetImport"] = []string{"65000:503"}
			fields["evpnRouteTargetExport"] = []string{"65000:504"}
		}
		if options.pathsAndSVI {
			fields["mtu"], fields["routingTag"] = 9216, 12345
			fields["vrfRouteMap"], fields["v6VrfRouteMap"] = routeMap, routeMap
			fields["maxBgpPaths"], fields["maxIbgpPaths"] = 1, 2
			fields["ipv6LinkLocal"], fields["disableRtAuto"] = true, false
		}
		return fields
	}
	configWithFields := func(options coreOptions) string {
		first := resource_vrfs.NDFCVrfsValue{}
		if options.rd {
			first.CoreData.RouteDistinguisherId = int64Ptr(rd)
		}
		if options.pathsAndSVI {
			first.CoreData.Mtu, first.CoreData.LoopbackRoutingTag = int64Ptr(9216), int64Ptr(12345)
			first.CoreData.RedistributeDirectRouteMap, first.CoreData.Ipv6RedistributeDirectRouteMap = routeMap, routeMap
			first.CoreData.MaxBgpPaths, first.CoreData.MaxIbgpPaths = int64Ptr(1), int64Ptr(2)
			first.CoreData.Ipv6LinkLocal, first.CoreData.DisableRtAuto = boolPtr(true), boolPtr(false)
		}
		if options.text {
			first.CoreData.VlanName = vlanName
			first.CoreData.InterfaceDescription = sviDescription
			first.CoreData.VrfDescription = "Terraform VRF acceptance update"
		}
		if options.targets {
			first.CoreData.RouteTargetImport = []string{"65000:501"}
			first.CoreData.RouteTargetExport = []string{"65000:502"}
			first.CoreData.RouteTargetImportEvpn = []string{"65000:503"}
			first.CoreData.RouteTargetExportEvpn = []string{"65000:504"}
		}
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, cfg.ND.Fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
			firstName:  first,
			secondName: {CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: "Terraform VRF acceptance second"}},
		})
		return vrfsConfigForStep(t, &stepCount, configMap, model)
	}

	withAll := coreOptions{rd: true, text: true, targets: true, pathsAndSVI: true}
	withoutRD := coreOptions{text: true, targets: true, pathsAndSVI: true}
	withoutSettings := coreOptions{text: true, targets: true}
	targetsOnly := coreOptions{targets: true}
	bare := coreOptions{}
	initialCore := coreFields(bare)
	initialCore["vrfDescription"] = "Terraform VRF acceptance create"
	initialVRF := tfjsonpath.New("vrfs").AtMapKey(firstName)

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
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, initialVRF.AtMapKey("advertise_default_route"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, initialVRF.AtMapKey("advertise_host_routes"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, initialVRF.AtMapKey("bgp_allow_as_in_num"), knownvalue.Int64Exact(3)),
				},
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
					checkCoreFields(initialCore),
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
				Config: configWithFields(withAll),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, tfjsonpath.New("vrfs").AtMapKey(firstName).AtMapKey("route_distinguisher_id"), knownvalue.Int64Exact(rd)),
					statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, tfjsonpath.New("vrfs").AtMapKey(firstName).AtMapKey("vlan_name"), knownvalue.StringExact(vlanName)),
					statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, tfjsonpath.New("vrfs").AtMapKey(firstName).AtMapKey("interface_description"), knownvalue.StringExact(sviDescription)),
					statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, tfjsonpath.New("vrfs").AtMapKey(firstName).AtMapKey("vrf_description"), knownvalue.StringExact("Terraform VRF acceptance update")),
				},
				Check: checkCoreFields(coreFields(withAll)),
			},
			func() resource.TestStep {
				expectedPUTCore = coreFields(withoutRD)
				step := checkRemoval(configWithFields(withoutRD), expectedPUTCore, "route_distinguisher_id")
				step.PreConfig = func() { expectConfiguredPUT.Store(true) }
				step.Check = resource.ComposeTestCheckFunc(step.Check, func(_ *terraform.State) error {
					expectConfiguredPUT.Store(false)
					if !configuredPUTChecked.Load() {
						return fmt.Errorf("the configured replacement PUT was not checked")
					}
					return nil
				})
				return step
			}(),
			checkRemoval(configWithFields(withoutSettings), coreFields(withoutSettings),
				"mtu", "loopback_routing_tag", "redistribute_direct_route_map", "ipv6_redistribute_direct_route_map",
				"max_bgp_paths", "max_ibgp_paths", "ipv6_link_local", "disable_rt_auto"),
			checkRemoval(configWithFields(targetsOnly), coreFields(targetsOnly), "vlan_name", "interface_description", "vrf_description"),
			checkRemoval(configWithFields(bare), coreFields(bare), "route_target_import", "route_target_export", "route_target_import_evpn", "route_target_export_evpn"),
			{Config: configWithFields(bare), PlanOnly: true, ExpectNonEmptyPlan: false},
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

func TestAccVrfsResourceDefinitionNamedDeploy(t *testing.T) {
	cfg, client, _ := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	const name = "deploy"
	const initialDescription = "Terraform literal deploy VRF"
	const updatedDescription = "Terraform literal deploy VRF updated"
	var ownedID int64
	t.Cleanup(func() {
		if ownedID == 0 {
			return
		}
		actual, err := readVRFDefinitionForTest(client, fabric, name)
		if errors.Is(err, ndapi.ErrNotFound) {
			return
		}
		if err != nil || actual.VRFName != name || actual.FabricName != fabric || actual.VRFID == nil || *actual.VRFID != ownedID ||
			(actual.CoreData.Description != initialDescription && actual.CoreData.Description != updatedDescription) {
			t.Errorf("cannot verify ownership of literal VRF %q for cleanup: %v", name, err)
			return
		}
		removeVRFDefinitionsForTest(t, client, fabric, name)
	})
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	initial := vrfsDefinitionModel(fabric, map[string]string{name: initialDescription})
	updated := vrfsDefinitionModel(fabric, map[string]string{name: updatedDescription})
	initialConfig := vrfsConfigForStep(t, &stepCount, configMap, initial)
	updatedConfig := vrfsConfigForStep(t, &stepCount, configMap, updated)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			if err := checkVRFsAbsent(client, fabric, name)(nil); err != nil {
				t.Fatalf("literal VRF fixture requires an unused name: %v", err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, name),
		Steps: []resource.TestStep{
			{
				Config: initialConfig,
				Check: composeVRFsChecks(VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *initial, path.Empty()),
					func(_ *terraform.State) error {
						actual, err := readVRFDefinitionForTest(client, fabric, name)
						if err != nil {
							return err
						}
						if actual.VRFName != name || actual.FabricName != fabric || actual.VRFID == nil || *actual.VRFID < 1 ||
							actual.CoreData.Description != initialDescription {
							return fmt.Errorf("created literal VRF %q returned an unexpected identity or description", name)
						}
						ownedID = *actual.VRFID
						return nil
					}),
			},
			{
				Config: updatedConfig,
				Check: composeVRFsChecks(VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *updated, path.Empty()),
					checkVRFDefinition(client, fabric, name, updatedDescription)),
			},
			{Config: updatedConfig, PlanOnly: true, ExpectNonEmptyPlan: false},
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

func TestAccVrfsResourceImportWithAttachments(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF import acceptance test")
	}
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[0] == "" || cfg.ND.Switches[1] == "" || cfg.ND.Switches[0] == cfg.ND.Switches[1] {
		t.Skip("nd.switches must begin with two distinct switch serials for the VRF import acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)

	workDir := t.TempDir()
	terraformPath := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if terraformPath == "" && os.Getenv("TF_ACC_TERRAFORM_VERSION") == "" {
		terraformPath, _ = exec.LookPath("terraform")
	}
	var terraformInstallDir string
	if terraformPath == "" {
		// Let the acceptance harness install the configured version or its
		// default, and keep the installed binary in a test-private location.
		terraformInstallDir = t.TempDir()
		t.Setenv("TF_ACC_TEMP_DIR", terraformInstallDir)
	}

	client := newVRFsAcceptanceClient(t, cfg)
	attachmentPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric) + "/vrfAttachments"
	var attachmentWrites atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(_ http.ResponseWriter, req *http.Request) bool {
		if req.Method == http.MethodPost && req.URL.EscapedPath() == attachmentPath {
			attachmentWrites.Add(1)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	firstName := "TF_ACC_VRF_IMPORT_A_" + suffix
	secondName := "TF_ACC_VRF_IMPORT_B_" + suffix
	definitions := map[string]string{
		firstName:  "Terraform VRF import first",
		secondName: "Terraform VRF import second",
	}
	switchIDs := cfg.ND.Switches[:2]
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	model := vrfsDefinitionModel(cfg.ND.Fabric, definitions)
	for _, switchID := range switchIDs {
		if !helper.AddVrfAttachment(&model, firstName, switchID, resource_vrfs.NDFCAttachListValue{}) {
			t.Fatal("failed to add the import-source attachment to the typed VRF model")
		}
	}
	configMap["OmitEmptyVrfFreeformConfig"] = "true"
	config := vrfsConfigForStep(t, &stepCount, configMap, model)
	delete(configMap, "OmitEmptyVrfFreeformConfig")
	explicitEmptyConfig := vrfsConfigForStep(t, &stepCount, configMap, model)
	var omittedFreeformChecks, explicitFreeformChecks []statecheck.StateCheck
	for _, switchID := range switchIDs {
		field := tfjsonpath.New("vrfs").AtMapKey(firstName).AtMapKey("attach_list").AtMapKey(switchID).AtMapKey("freeform_config")
		omittedFreeformChecks = append(omittedFreeformChecks, statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, field, knownvalue.Null()))
		explicitFreeformChecks = append(explicitFreeformChecks, statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, field, knownvalue.StringExact("")))
	}
	var writesBeforeAlignment int32
	importID := cfg.ND.Fabric + "/[" + firstName + "," + secondName + "]"
	literalImportID, err := json.Marshal(map[string]any{
		"fabric_name": cfg.ND.Fabric,
		"vrfs":        []string{secondName, firstName},
	})
	if err != nil {
		t.Fatalf("could not encode JSON import ID: %v", err)
	}
	missingName := "TF_ACC_VRF_IMPORT_MISSING_" + suffix
	names := []string{firstName, secondName}
	checkImported := checkVRFsImportState(cfg.ND.Fabric, map[string][]string{firstName: switchIDs}, names...)
	appliedVNIs := make(map[string]string, len(names))
	checkApplied := composeVRFsChecks(
		VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *model, path.Empty()),
		checkVRFDefinition(client, cfg.ND.Fabric, firstName, definitions[firstName]),
		checkVRFDefinition(client, cfg.ND.Fabric, secondName, definitions[secondName]),
		checkVRFAttachment(client, cfg.ND.Fabric, firstName, switchIDs[0], true, "", ""),
		checkVRFAttachment(client, cfg.ND.Fabric, firstName, switchIDs[1], true, "", ""),
	)
	var stateRemovalAttempted bool
	t.Cleanup(func() {
		if !stateRemovalAttempted {
			return
		}
		var owned []string
		for _, name := range names {
			response, err := readVRFDefinitionForTest(client, cfg.ND.Fabric, name)
			if errors.Is(err, ndapi.ErrNotFound) {
				continue
			}
			if err != nil {
				t.Errorf("read import fixture %q for cleanup: %v", name, err)
				continue
			}
			if response.FabricName != cfg.ND.Fabric || response.VRFName != name || response.CoreData.Description != definitions[name] ||
				response.VRFID == nil || strconv.FormatInt(*response.VRFID, 10) != appliedVNIs[name] {
				t.Errorf("could not verify ownership of import fixture %q for cleanup", name)
				continue
			}
			owned = append(owned, name)
		}
		if len(owned) != 0 {
			cleanupVRFTestFixtures(t, client, cfg.ND.Fabric, owned, switchIDs)
		}
	})

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchesClean(t, client, cfg.ND.Fabric, switchIDs)
			if err := checkVRFsAbsent(client, cfg.ND.Fabric, firstName, secondName, missingName)(nil); err != nil {
				t.Fatal(err)
			}
		},
		WorkingDir:               workDir,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, firstName, secondName),
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: omittedFreeformChecks,
				Check: func(state *terraform.State) error {
					if err := checkApplied(state); err != nil {
						return err
					}
					attributes := state.RootModule().Resources[vrfsAcceptanceResourceName].Primary.Attributes
					for _, name := range names {
						vni := attributes["vrfs."+name+".vrf_id"]
						if vni == "" {
							return fmt.Errorf("VRF %q has no applied VNI to verify cleanup ownership", name)
						}
						appliedVNIs[name] = vni
					}
					return nil
				},
			},
			{
				PreConfig: func() {
					// The harness creates one work subdirectory for the applied
					// state. The persisted CLI import reuses that directory.
					statePaths, err := filepath.Glob(filepath.Join(workDir, "work*", "terraform.tfstate"))
					if err != nil || len(statePaths) != 1 {
						t.Fatalf("expected one private import state file, found %d: %v", len(statePaths), err)
					}
					binary := terraformPath
					if binary == "" {
						executable := "terraform"
						if runtime.GOOS == "windows" {
							executable += ".exe"
						}
						binaries, err := filepath.Glob(filepath.Join(terraformInstallDir, "plugintest-terraform*", executable))
						if err != nil || len(binaries) != 1 {
							t.Fatalf("expected one Terraform binary installed by the acceptance harness, found %d: %v", len(binaries), err)
						}
						binary = binaries[0]
					}
					binary, err = filepath.Abs(binary)
					if err != nil {
						t.Fatalf("resolve the acceptance Terraform binary: %v", err)
					}
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					cmd := exec.CommandContext(ctx, binary, "state", "rm", "-state="+statePaths[0], vrfsAcceptanceResourceName)
					cmd.Dir = filepath.Dir(statePaths[0])
					cmd.Env = []string{"CHECKPOINT_DISABLE=1", "TF_IN_AUTOMATION=1"}
					stateRemovalAttempted = true
					if err := cmd.Run(); err != nil {
						t.Fatalf("remove the import fixture from local Terraform state: %v", err)
					}
				},
				ResourceName:       vrfsAcceptanceResourceName,
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateId:      importID,
				ImportStateCheck:   checkImported,
			},
			{
				// Check the first refresh-enabled plan before the harness applies
				// it, so a regression cannot write either attachment.
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: omittedFreeformChecks,
				Check:             checkApplied,
			},
			{
				// Explicit empty config aligns state with the user's chosen value.
				// The imported attachments are already empty on the controller.
				PreConfig: func() { writesBeforeAlignment = attachmentWrites.Load() },
				Config:    explicitEmptyConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(vrfsAcceptanceResourceName, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: explicitFreeformChecks,
				Check: func(state *terraform.State) error {
					if attachmentWrites.Load() != writesBeforeAlignment {
						return fmt.Errorf("explicit empty freeform state alignment wrote an attachment")
					}
					return checkApplied(state)
				},
			},
			{Config: explicitEmptyConfig, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				ResourceName:     vrfsAcceptanceResourceName,
				ImportState:      true,
				ImportStateId:    string(literalImportID),
				ImportStateCheck: checkImported,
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
				ImportStateCheck: checkVRFsImportState(
					cfg.ND.Fabric, nil, vrfName,
				),
			},
			{
				Config: concealedProbeConfig,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
					"VRF %q has a concealed BGP credential that cannot be preserved from fresh controller state; configure both `bgp_password` and `bgp_password_type` before changing its definition",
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
				ImportStateCheck: checkVRFsImportStateWithCredential(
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
	vlanModel := func(interfaceDescription string, mode *bool) *resource_vrfs.NDFCVrfsModel {
		model := vrfsDefinitionModel(cfg.ND.Fabric, map[string]string{vrfName: "Terraform VLAN-backed transition"})
		if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
			vrf.VlanId = int64Ptr(vlanID)
			vrf.FabricData.L3vniWithoutVlan = mode
			vrf.CoreData.InterfaceDescription = interfaceDescription
		}) {
			t.Fatal("failed to configure the VLAN-backed test model")
		}
		return model
	}
	const interfaceDescription = "Terraform VRF interface"
	const updatedInterfaceDescription = "Terraform VRF interface updated"
	implicitVLANModel := vlanModel(interfaceDescription, nil)
	vlanBackedModel := vlanModel(interfaceDescription, boolPtr(false))
	updatedVLANBackedModel := vlanModel(updatedInterfaceDescription, boolPtr(false))
	firstConfig := vrfsConfigForStep(t, &stepCount, configMap, firstModel)
	updatedConfig := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	implicitVLANConfig := vrfsConfigForStep(t, &stepCount, configMap, implicitVLANModel)
	vlanBackedConfig := vrfsConfigForStep(t, &stepCount, configMap, vlanBackedModel)
	updatedVLANBackedConfig := vrfsConfigForStep(t, &stepCount, configMap, updatedVLANBackedModel)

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
				Config:      implicitVLANConfig,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern("set `l3vni_without_vlan=false` to configure VLAN")),
			},
			{
				Config: vlanBackedConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *vlanBackedModel, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".l3vni_without_vlan", "false"),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vlan_id", strconv.FormatInt(vlanID, 10)),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".mtu"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".ipv6_link_local"),
					checkVRFVLANBacked(client, cfg.ND.Fabric, vrfName, vlanID, interfaceDescription),
				),
			},
			{
				Config:             vlanBackedConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: updatedVLANBackedConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *updatedVLANBackedModel, path.Empty()),
					checkVRFVLANBacked(client, cfg.ND.Fabric, vrfName, vlanID, updatedInterfaceDescription),
				),
			},
			{
				Config: updatedConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *updatedModel, path.Empty()),
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".l3vni_without_vlan", "true"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vlan_id"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".mtu"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".ipv6_link_local"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".interface_description"),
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
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	vrfName, sibling := "TF_ACC_VRF_RT_"+suffix, "TF_ACC_VRF_RT_B_"+suffix
	switchID := cfg.ND.Switches[0]
	const targetDescription = "VPN route-target clear fixture"
	const siblingDescription = "VPN route-target omission fixture"
	definitionImport := []string{"65000:102", "65000:101"}
	definitionExport := []string{"65000:202", "65000:201"}
	attachmentImport := []string{"65000:302", "65000:301"}
	attachmentExport := []string{"65000:402", "65000:401"}
	siblingImport, siblingExport := []string{"65000:501"}, []string{"65000:601"}
	type fixtureDefinition struct {
		description string
		accepted    atomic.Bool
		id          atomic.Int64
	}
	fixtures := map[string]*fixtureDefinition{
		vrfName: {description: targetDescription}, sibling: {description: siblingDescription},
	}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath, removePath := fabricPath+"/vrfs", fabricPath+"/vrfActions/remove"
	attachmentPath := fabricPath + "/vrfAttachments"
	previewPath, deployPath := fabricPath+"/vrfActions/preview", fabricPath+"/vrfActions/deploy"
	var clearing, cleanupAllowed atomic.Bool
	var targetPUTs, unexpectedPUTs atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if req.Method == http.MethodGet || !strings.HasPrefix(path, "/api/v1/manage/fabrics/") ||
			req.Method == http.MethodPost && path == attachmentPath+"/query" {
			return false
		}
		body, err := io.ReadAll(req.Body)
		if req.Method == http.MethodPut {
			var definition vrfsDefinitionResponse
			if clearing.Load() && path == createPath+"/"+url.PathEscape(vrfName) && err == nil && json.Unmarshal(body, &definition) == nil &&
				definition.FabricName == fabric && definition.VRFName == vrfName && definition.VRFID == nil &&
				fixtures[vrfName].id.Load() > 0 && definition.CoreData.Description == targetDescription &&
				definition.CoreData.RouteTargetImport != nil && len(definition.CoreData.RouteTargetImport) == 0 &&
				definition.CoreData.RouteTargetExport != nil && len(definition.CoreData.RouteTargetExport) == 0 && targetPUTs.Add(1) == 1 {
				req.Body = io.NopCloser(bytes.NewReader(body))
				req.ContentLength = int64(len(body))
				return false
			}
			unexpectedPUTs.Add(1)
			http.Error(w, "VPN route-target fixture blocked an unexpected definition PUT", http.StatusBadRequest)
			return true
		}
		var scope struct {
			VRFs        []vrfsDefinitionResponse     `json:"vrfs"`
			Attachments []vrfsAttachmentResponseItem `json:"attachments"`
			VRFNames    []string                     `json:"vrfNames"`
			SwitchIDs   []string                     `json:"switchIds"`
		}
		valid := req.Method == http.MethodPost && err == nil && json.Unmarshal(body, &scope) == nil
		if valid {
			switch path {
			case createPath:
				valid = len(scope.VRFs) == len(fixtures) && scope.VRFs[0].VRFName != scope.VRFs[1].VRFName
				for _, definition := range scope.VRFs {
					fixture := fixtures[definition.VRFName]
					valid = valid && fixture != nil && !fixture.accepted.Load() && definition.FabricName == fabric && definition.CoreData.Description == fixture.description
				}
			case attachmentPath:
				valid = len(scope.Attachments) == 1 && scope.Attachments[0].VRFName == vrfName && scope.Attachments[0].SwitchID == switchID &&
					scope.Attachments[0].Attach != nil && (*scope.Attachments[0].Attach || cleanupAllowed.Load())
			case previewPath, deployPath:
				valid = cleanupAllowed.Load() && slices.Equal(scope.VRFNames, []string{vrfName}) && slices.Equal(scope.SwitchIDs, []string{switchID})
			case removePath:
				valid = cleanupAllowed.Load() && len(scope.VRFNames) > 0 && len(scope.VRFNames) == len(canonicalTestStrings(scope.VRFNames))
				for _, name := range scope.VRFNames {
					fixture := fixtures[name]
					valid = valid && fixture != nil && fixture.id.Load() > 0
				}
			default:
				valid = false
			}
		}
		if !valid {
			http.Error(w, "VPN route-target fixture blocked an unexpected mutation or scope", http.StatusBadRequest)
			return true
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		if resp.StatusCode != http.StatusMultiStatus || resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != createPath {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(payload map[string]any) error {
			results, _ := payload["results"].([]any)
			counts := make(map[string]int)
			for _, raw := range results {
				result, _ := raw.(map[string]any)
				name, _ := result["vrfName"].(string)
				counts[name]++
			}
			for _, raw := range results {
				result, _ := raw.(map[string]any)
				name, _ := result["vrfName"].(string)
				if fixture := fixtures[name]; fixture != nil && counts[name] == 1 && result["status"] == "success" {
					if id, ok := result["vrfId"].(float64); ok && id > 0 && id == float64(int64(id)) {
						fixture.id.CompareAndSwap(0, int64(id))
					}
					fixture.accepted.Store(true)
				}
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}

	routeTargetModel := func(definitionIn, definitionOut, attachmentIn, attachmentOut []string, routeLeaking *bool) *resource_vrfs.NDFCVrfsModel {
		model := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, false)
		if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
			vrf.CoreData.VrfDescription = targetDescription
			vrf.CoreData.RouteTargetImport = definitionIn
			vrf.CoreData.RouteTargetExport = definitionOut
			vrf.FabricData.EnableVrfVpnRouteLeaking = boolPtr(false)
		}) || !helper.UpdateVrfAttachment(&model, vrfName, switchID, func(attachment *resource_vrfs.NDFCAttachListValue) {
			attachment.InstanceValues.RouteTargetImport = attachmentIn
			attachment.InstanceValues.RouteTargetExport = attachmentOut
			attachment.InstanceValues.EnableVrfVpnRouteLeaking = routeLeaking
		}) {
			t.Fatal("failed to configure the VPN route-target test model")
		}
		siblingCore := resource_vrfs.NDFCCoreDataValue{VrfDescription: siblingDescription}
		siblingCore.RouteTargetImport = siblingImport
		siblingCore.RouteTargetExport = siblingExport
		model.Vrfs[sibling] = resource_vrfs.NDFCVrfsValue{
			CoreData:   siblingCore,
			FabricData: resource_vrfs.NDFCFabricDataValue{EnableVrfVpnRouteLeaking: boolPtr(false)},
		}
		return model
	}

	configuredModel := routeTargetModel(definitionImport, definitionExport, attachmentImport, attachmentExport, boolPtr(true))
	clearedModel := routeTargetModel([]string{}, []string{}, []string{}, []string{}, boolPtr(true))
	omittedModel := routeTargetModel([]string{}, []string{}, []string{}, []string{}, nil)
	configured := vrfsConfigForStep(t, &stepCount, configMap, configuredModel)
	cleared := vrfsConfigForStep(t, &stepCount, configMap, clearedModel)
	omitted := vrfsConfigForStep(t, &stepCount, configMap, omittedModel)
	attachment := tfjsonpath.New("vrfs").AtMapKey(vrfName).AtMapKey("attach_list").AtMapKey(switchID)
	omittedPlan, omittedState := vrfOmittedFieldChecks(vrfsAttachmentResourceName, attachment, "enable_vrf_vpn_route_leaking")
	configuredStateChecks := checkVRFRouteTargetState(vrfName, switchID, definitionImport, definitionExport, attachmentImport, attachmentExport)
	clearedStateChecks := checkVRFRouteTargetState(vrfName, switchID, nil, nil, nil, nil)
	siblingStateChecks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(vrfsAttachmentResourceName, tfjsonpath.New("vrfs").AtMapKey(sibling).AtMapKey("route_target_import"),
			knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(siblingImport[0])})),
		statecheck.ExpectKnownValue(vrfsAttachmentResourceName, tfjsonpath.New("vrfs").AtMapKey(sibling).AtMapKey("route_target_export"),
			knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(siblingExport[0])})),
	}
	readFixture := func(name string) (vrfsDefinitionResponse, error) {
		actual, err := readVRFDefinitionForTest(client, fabric, name)
		if err != nil {
			return actual, err
		}
		fixture := fixtures[name]
		if !fixture.accepted.Load() || actual.FabricName != fabric || actual.VRFName != name || actual.CoreData.Description != fixture.description ||
			actual.VRFID == nil || *actual.VRFID < 1 {
			return actual, fmt.Errorf("VPN route-target fixture could not verify ownership of %q", name)
		}
		fixture.id.CompareAndSwap(0, *actual.VRFID)
		if fixture.id.Load() != *actual.VRFID {
			return actual, fmt.Errorf("VPN route-target fixture observed a different VRF ID for %q", name)
		}
		return actual, nil
	}
	checkSibling := func(_ *terraform.State) error {
		actual, err := readFixture(sibling)
		if err != nil {
			return err
		}
		if !slices.Equal(actual.CoreData.RouteTargetImport, siblingImport) || !slices.Equal(actual.CoreData.RouteTargetExport, siblingExport) {
			return fmt.Errorf("VPN route-target fixture changed the retained targets on %q", sibling)
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
			if err := checkVRFsAbsent(client, fabric, vrfName, sibling)(nil); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				var owned []string
				for _, name := range []string{vrfName, sibling} {
					if !fixtures[name].accepted.Load() {
						continue
					}
					_, err := readFixture(name)
					if err == nil {
						owned = append(owned, name)
					} else if !errors.Is(err, ndapi.ErrNotFound) {
						t.Errorf("cannot verify ownership of VPN route-target fixture %q for cleanup: %v", name, err)
					}
				}
				if len(owned) != 0 {
					cleanupVRFTestFixtures(t, client, fabric, owned, []string{switchID})
				}
			})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName, sibling),
		Steps: []resource.TestStep{
			{
				Config:            configured,
				ConfigStateChecks: siblingStateChecks,
				Check: composeVRFsChecks(
					append(VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *configuredModel, path.Empty()), configuredStateChecks...),
					func(_ *terraform.State) error {
						_, err := readFixture(vrfName)
						return err
					},
					checkSibling,
					checkVRFRouteTargets(client, fabric, vrfName, switchID, definitionImport, definitionExport, attachmentImport, attachmentExport),
					checkVRFDefinitionRouteLeaking(client, fabric, vrfName, false),
					checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "", true),
				),
			},
			{Config: configured, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig:         func() { clearing.Store(true) },
				Config:            cleared,
				ConfigStateChecks: siblingStateChecks,
				Check: composeVRFsChecks(
					append(VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *clearedModel, path.Empty()), clearedStateChecks...),
					func(_ *terraform.State) error {
						if targetPUTs.Load() != 1 || unexpectedPUTs.Load() != 0 {
							return fmt.Errorf("expected one target definition PUT and no other PUTs, got target=%d unexpected=%d", targetPUTs.Load(), unexpectedPUTs.Load())
						}
						return nil
					},
					checkSibling,
					checkVRFRouteTargets(client, fabric, vrfName, switchID, nil, nil, nil, nil),
					checkVRFDefinitionRouteLeaking(client, fabric, vrfName, false),
					checkVRFAttachment(client, fabric, vrfName, switchID, true, "", "", true),
				),
			},
			{
				PreConfig: func() {
					clearing.Store(false)
					cleanupAllowed.Store(true)
				},
				Config:             cleared,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config:            omitted,
				ConfigPlanChecks:  omittedPlan,
				ConfigStateChecks: omittedState,
				Check: resource.ComposeTestCheckFunc(
					checkSibling,
					checkVRFDefinitionRouteLeaking(client, fabric, vrfName, false),
					func(_ *terraform.State) error {
						rows, err := readVRFAttachmentsForTest(client, fabric, vrfName, switchID)
						if err != nil {
							return err
						}
						if len(rows) != 1 || rows[0].VRFName != vrfName || rows[0].SwitchID != switchID ||
							rows[0].Attach == nil || !*rows[0].Attach || rows[0].InstanceValues.EnableVrfVPNRouteLeaking != nil {
							return fmt.Errorf("expected the VRF attachment to remain attached with VPN route leaking absent")
						}
						return nil
					},
				),
			},
			{Config: omitted, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceExplicitEmptyRouteTargets(t *testing.T) {
	cfg, client, serial := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	name := "TF_ACC_VRF_EMPTY_RT_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	description := "Explicit empty route targets " + name
	const underlay = "239.1.1.20"
	evpnKeys := []string{"evpnRouteTargetImport", "evpnRouteTargetExport"}
	mvpnKeys := []string{"mvpnRouteTargetImport", "mvpnRouteTargetExport"}
	seed := []string{"65000:30101", "65000:30102"}
	const fabricsPath = "/api/v1/manage/fabrics/"
	fabricPath := fabricsPath + url.PathEscape(fabric) + "/"
	createPath := fabricPath + "vrfs"
	definitionPath := createPath + "/" + url.PathEscape(name)
	attachmentPath := fabricPath + "vrfAttachments"
	queryPath, removePath := attachmentPath+"/query", fabricPath+"vrfActions/remove"
	previewPath, deployPath := fabricPath+"vrfActions/preview", fabricPath+"vrfActions/deploy"
	var clearing, omitReadback atomic.Bool
	var createAccepted atomic.Bool
	var creates, puts, attaches atomic.Int32
	var ownedID atomic.Int64
	bindFixtureVNI := func(id int64) bool {
		if id < 1 {
			return false
		}
		ownedID.CompareAndSwap(0, id)
		return ownedID.Load() == id
	}
	stripTargets := func(object map[string]any, keys []string, empty bool) bool {
		for index, key := range keys {
			values, ok := object[key].([]any)
			if !ok || (empty && len(values) != 0) || (!empty && (len(values) != 1 || values[0] != seed[index])) {
				return false
			}
			delete(object, key)
		}
		return true
	}
	stripDefinition := func(definition map[string]any, empty bool) bool {
		core, _ := definition["coreData"].(map[string]any)
		fabricData, _ := definition["fabricData"].(map[string]any)
		trm, _ := fabricData["trmData"].(map[string]any)
		if definition["fabricName"] != fabric || definition["vrfName"] != name || core["vrfDescription"] != description || trm["ipv4Trm"] != true ||
			trm["v4RpAbsent"] != true || trm["l3VniMulticastGroup"] != underlay ||
			!stripTargets(core, evpnKeys, empty) || !stripTargets(trm, mvpnKeys, empty) {
			return false
		}
		// The proxy exercises these fields without requiring TRM/EVPN support
		// on the real fixture switches. Forward only the base VRF or attachment.
		delete(fabricData, "trmData")
		return true
	}
	addReadback := func(object map[string]any, keys []string, empty bool) {
		for index, key := range keys {
			switch {
			case omitReadback.Load():
				delete(object, key)
				if index == 1 {
					object[key] = nil
				}
			case empty:
				object[key] = []string{}
			default:
				object[key] = []string{seed[index]}
			}
		}
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if !strings.HasPrefix(path, fabricsPath) || req.Method == http.MethodGet {
			return false
		}
		if !strings.HasPrefix(path, fabricPath) {
			http.Error(w, "route-target fixture blocked a request to another fabric", http.StatusBadRequest)
			return true
		}
		if req.Method == http.MethodPost && path == queryPath {
			return false
		}
		body, err := io.ReadAll(req.Body)
		var payload map[string]any
		valid := err == nil && json.Unmarshal(body, &payload) == nil
		if valid {
			switch {
			case req.Method == http.MethodPost && path == createPath:
				vrfs, _ := payload["vrfs"].([]any)
				valid = false
				if len(vrfs) == 1 && !clearing.Load() {
					definition, _ := vrfs[0].(map[string]any)
					valid = stripDefinition(definition, false)
				}
				if valid {
					creates.Add(1)
				}
			case req.Method == http.MethodPut && path == definitionPath:
				valid = clearing.Load() && !omitReadback.Load() && stripDefinition(payload, true)
				if valid {
					puts.Add(1)
				}
			case req.Method == http.MethodPost && path == attachmentPath:
				rows, _ := payload["attachments"].([]any)
				valid = false
				if len(rows) == 1 {
					row, _ := rows[0].(map[string]any)
					attached, hasAttach := row["attach"].(bool)
					valid = hasAttach && row["vrfName"] == name && row["switchId"] == serial
					if valid && attached {
						instance, _ := row["instanceValues"].(map[string]any)
						valid = !omitReadback.Load() && stripTargets(instance, evpnKeys, clearing.Load())
						if valid {
							attaches.Add(1)
						}
					}
				}
			case req.Method == http.MethodPost && (path == removePath || path == previewPath || path == deployPath):
				names, _ := payload["vrfNames"].([]any)
				switches, _ := payload["switchIds"].([]any)
				valid = slices.Equal(names, []any{name})
				if path == removePath {
					valid = valid && len(switches) == 0
				} else {
					valid = valid && slices.Equal(switches, []any{serial})
				}
			default:
				valid = false
			}
		}
		if !valid {
			http.Error(w, "route-target fixture rejected an unexpected payload or scope", http.StatusBadRequest)
			return true
		}
		body, err = json.Marshal(payload)
		if err != nil {
			http.Error(w, "route-target fixture could not encode the safe payload", http.StatusInternalServerError)
			return true
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		path := resp.Request.URL.EscapedPath()
		if resp.Request.Method == http.MethodPost && path == createPath && resp.StatusCode == http.StatusMultiStatus {
			return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
				results, _ := envelope["results"].([]any)
				if len(results) != 1 {
					return nil
				}
				result, _ := results[0].(map[string]any)
				if result["vrfName"] != name || result["status"] != "success" {
					return nil
				}
				if raw := result["vrfId"]; raw != nil {
					id, ok := raw.(float64)
					if !ok || id != float64(int64(id)) || !bindFixtureVNI(int64(id)) {
						return fmt.Errorf("route-target fixture received an invalid create VNI")
					}
				}
				createAccepted.Store(true)
				return nil
			})
		}
		if resp.StatusCode != http.StatusOK {
			return nil
		}
		switch {
		case resp.Request.Method == http.MethodGet && path == definitionPath && createAccepted.Load():
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				core, coreOK := definition["coreData"].(map[string]any)
				fabricData, fabricOK := definition["fabricData"].(map[string]any)
				id, idOK := definition["vrfId"].(float64)
				if definition["vrfName"] != name || definition["fabricName"] != fabric || !coreOK || !fabricOK ||
					core["vrfDescription"] != description || !idOK || id != float64(int64(id)) || !bindFixtureVNI(int64(id)) {
					return fmt.Errorf("route-target fixture did not receive its base definition")
				}
				trm := map[string]any{"ipv4Trm": true, "v4RpAbsent": true, "l3VniMulticastGroup": underlay}
				addReadback(core, evpnKeys, puts.Load() != 0)
				addReadback(trm, mvpnKeys, puts.Load() != 0)
				fabricData["trmData"] = trm
				return nil
			})
		case resp.Request.Method == http.MethodPost && path == queryPath && attaches.Load() != 0:
			return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
				rows, _ := envelope["attachments"].([]any)
				for _, raw := range rows {
					row, _ := raw.(map[string]any)
					if row["vrfName"] != name || row["switchId"] != serial || row["attach"] != true {
						continue
					}
					instance, _ := row["instanceValues"].(map[string]any)
					if instance == nil {
						instance = make(map[string]any)
						row["instanceValues"] = instance
					}
					addReadback(instance, evpnKeys, attaches.Load() > 1)
				}
				return nil
			})
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	var stepCount int
	render := func(imports, exports []string) string {
		vrf := vrfsLifecycleValue(description, serial, "", false)
		vrf.CoreData.RouteTargetImportEvpn, vrf.CoreData.RouteTargetExportEvpn = imports, exports
		vrf.FabricData.TrmData = resource_vrfs.NDFCFabricDataTrmDataValue{
			Trm: boolPtr(true), NoRp: boolPtr(true), UnderlayMulticastAddress: underlay,
			RouteTargetImportMvpn: imports, RouteTargetExportMvpn: exports,
		}
		attachment := vrf.AttachList[serial]
		attachment.InstanceValues.RouteTargetImportEvpn, attachment.InstanceValues.RouteTargetExportEvpn = imports, exports
		vrf.AttachList[serial] = attachment
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{name: vrf})
		return vrfsConfigForStep(t, &stepCount, map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}, model)
	}
	configured := render(seed[:1], seed[1:])
	cleared := render([]string{}, []string{})
	omitted := render(nil, nil)
	checkState := func(imports, exports knownvalue.Check) []statecheck.StateCheck {
		vrf := tfjsonpath.New("vrfs").AtMapKey(name)
		attachment := vrf.AtMapKey("attach_list").AtMapKey(serial)
		var checks []statecheck.StateCheck
		for _, group := range []struct {
			scope  tfjsonpath.Path
			suffix string
		}{{vrf, "evpn"}, {vrf, "mvpn"}, {attachment, "evpn"}} {
			checks = append(checks,
				statecheck.ExpectKnownValue(vrfsAttachmentResourceName, group.scope.AtMapKey("route_target_import_"+group.suffix), imports),
				statecheck.ExpectKnownValue(vrfsAttachmentResourceName, group.scope.AtMapKey("route_target_export_"+group.suffix), exports),
			)
		}
		return checks
	}
	checkFixture := func(_ *terraform.State) error {
		actual, err := readVRFDefinitionForTest(client, fabric, name)
		if err != nil {
			return err
		}
		if !createAccepted.Load() || actual.FabricName != fabric || actual.VRFName != name || actual.VRFID == nil ||
			actual.CoreData.Description != description || !bindFixtureVNI(*actual.VRFID) {
			return fmt.Errorf("route-target fixture could not verify ownership of its base definition")
		}
		return nil
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, serial)
			if err := checkVRFsAbsent(client, fabric, name)(nil); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if !createAccepted.Load() {
					return
				}
				err := checkFixture(nil)
				if errors.Is(err, ndapi.ErrNotFound) {
					return
				}
				if err != nil {
					t.Errorf("cannot verify ownership of route-target fixture %q for cleanup: %v", name, err)
					return
				}
				cleanupVRFTestFixtures(t, client, fabric, []string{name}, []string{serial})
			})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, name),
		Steps: []resource.TestStep{
			{
				Config: configured,
				ConfigStateChecks: checkState(knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(seed[0])}),
					knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(seed[1])})),
				Check: checkFixture,
			},
			{
				PreConfig:         func() { clearing.Store(true) },
				Config:            cleared,
				ConfigStateChecks: checkState(knownvalue.SetExact(nil), knownvalue.SetExact(nil)),
				Check: func(_ *terraform.State) error {
					if creates.Load() != 1 || puts.Load() != 1 || attaches.Load() != 2 {
						return fmt.Errorf("route-target fixture did not send one create, one clear PUT and two exact attachment writes")
					}
					return nil
				},
			},
			{Config: cleared, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig:         func() { omitReadback.Store(true) },
				Config:            omitted,
				ConfigStateChecks: checkState(knownvalue.Null(), knownvalue.Null()),
			},
			{Config: omitted, PlanOnly: true, ExpectNonEmptyPlan: false},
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
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	runPrefix := "TF_ACC_VRF_CLEAN_" + suffix + "_"
	names := []string{runPrefix + "A", runPrefix + "B"}
	t.Cleanup(func() { sweepVRFsByPrefixForTest(t, client, fabric, runPrefix, []string{switchID}) })
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	queryPath, previewPath := fabricPath+"/vrfAttachments/query", fabricPath+"/vrfActions/preview"
	deployPath, removePath := fabricPath+"/vrfActions/deploy", fabricPath+"/vrfActions/remove"
	type queryScopeKey struct{}
	var trace struct {
		sync.Mutex
		cleanup                bool
		active                 bool
		previews, deploys      [][]string
		deployTimes            []time.Time
		pendingAfterDeployment bool
		terminalAfterPending   bool
		removed                bool
		problems               []string
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		trace.Lock()
		defer trace.Unlock()
		if !trace.active || req.Method != http.MethodPost {
			return false
		}
		switch req.URL.EscapedPath() {
		case removePath:
			if trace.cleanup {
				trace.removed = true
				if !trace.terminalAfterPending {
					trace.problems = append(trace.problems, "definition removal preceded terminal detach observation")
					http.Error(w, "fixture requires terminal cleanup", http.StatusConflict)
					return true
				}
			}
		case previewPath, deployPath, queryPath:
			scope, leaves, err := readVRFDeploymentScopeForTest(req)
			if req.URL.EscapedPath() == queryPath && len(leaves) == 0 {
				return false // Keep normal discovery and refresh authoritative.
			}
			slices.Sort(scope)
			if err != nil || !slices.Equal(leaves, []string{switchID}) ||
				(!slices.Equal(scope, names) && !slices.Equal(scope, names[:1]) && !slices.Equal(scope, names[1:])) {
				trace.problems = append(trace.problems, "query, preview or deploy requested an invalid scope")
				return false
			}
			switch req.URL.EscapedPath() {
			case queryPath:
				*req = *req.WithContext(context.WithValue(req.Context(), queryScopeKey{}, scope))
			case previewPath:
				trace.previews = append(trace.previews, scope)
			case deployPath:
				trace.deploys = append(trace.deploys, scope)
				trace.deployTimes = append(trace.deployTimes, time.Now())
			}
		}
		return false
	}, func(resp *http.Response) error {
		scope, tracked := resp.Request.Context().Value(queryScopeKey{}).([]string)
		if !tracked || resp.StatusCode != http.StatusOK {
			return nil
		}
		trace.Lock()
		defer trace.Unlock()
		return mutateVRFsProxyJSON(resp, func(body map[string]any) error {
			rows, ok := body["attachments"].([]any)
			if !ok {
				return fmt.Errorf("VRF batch query omitted rows")
			}
			if trace.cleanup && (len(trace.deploys) == 0 || !trace.pendingAfterDeployment) {
				// ND can remove an attachment that never reached the device
				// before a cleanup deploy. Model a real pending removal.
				rows = make([]any, 0, len(scope))
				for _, name := range scope {
					rows = append(rows, map[string]any{"vrfName": name, "switchId": switchID, "attach": false, "status": "pending"})
				}
				body["attachments"] = rows
				body["meta"] = map[string]any{"counts": map[string]int{"total": len(rows), "remaining": 0}}
				delete(body, "metadata")
				trace.pendingAfterDeployment = len(trace.deploys) != 0
				return nil
			}
			terminal := trace.cleanup
			for _, raw := range rows {
				row, ok := raw.(map[string]any)
				if !ok {
					return fmt.Errorf("VRF batch query returned a malformed row")
				}
				if !trace.cleanup && len(trace.deploys) == 1 && row["vrfName"] == names[0] && row["switchId"] == switchID {
					row["status"] = "pending"
				}
				if row["attach"] != false || row["status"] != "notApplicable" {
					terminal = false
				}
			}
			if terminal && trace.pendingAfterDeployment && slices.Equal(scope, names) {
				trace.terminalAfterPending = true
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true") // The loopback proxy uses its ephemeral test certificate.

	begin := func(cleanup bool) func() {
		return func() {
			trace.Lock()
			defer trace.Unlock()
			trace.active, trace.cleanup = true, cleanup
			trace.previews, trace.deploys, trace.deployTimes, trace.problems = nil, nil, nil, nil
		}
	}
	verify := func(cleanup bool) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			trace.Lock()
			defer trace.Unlock()
			trace.active = false
			expected := [][]string{names}
			if !cleanup {
				expected = append(expected, names[:1])
			}
			if len(trace.problems) != 0 || !slices.EqualFunc(trace.previews, expected, slices.Equal[[]string]) ||
				!slices.EqualFunc(trace.deploys, expected, slices.Equal[[]string]) {
				return fmt.Errorf("unexpected VRF batch actions: previews=%v deploys=%v problems=%v", trace.previews, trace.deploys, trace.problems)
			}
			if !cleanup && trace.deployTimes[1].Sub(trace.deployTimes[0]) < 49*time.Second {
				return fmt.Errorf("VRF batch retried before the idle interval")
			}
			if cleanup && (!trace.pendingAfterDeployment || !trace.terminalAfterPending || !trace.removed) {
				return fmt.Errorf("VRF batch delete skipped pending or terminal cleanup evidence")
			}
			return nil
		}
	}
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	attachedModel := vrfsMultiAttachmentModel(fabric, names, switchID, true)
	var emptyModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&emptyModel, fabric, true, map[string]resource_vrfs.NDFCVrfsValue{})
	attached := vrfsConfigForStep(t, &stepCount, configMap, attachedModel)
	empty := vrfsConfigForStep(t, &stepCount, configMap, emptyModel)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, names...),
		Steps: []resource.TestStep{
			{Config: attached, PreConfig: begin(false), Check: resource.ComposeTestCheckFunc(
				verify(false),
				checkVRFAttachment(client, fabric, names[0], switchID, true, "", "deployed"),
				checkVRFAttachment(client, fabric, names[1], switchID, true, "", "deployed"),
			)},
			{Config: empty, PreConfig: begin(true), Check: resource.ComposeTestCheckFunc(verify(true), checkVRFsAbsent(client, fabric, names...))},
			{Config: empty, PlanOnly: true},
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
	ownerTerminalAt := time.Time{}
	ownerObservations := 0
	scopeErrors := make([]string, 0)
	previewCounts := make(map[string]int)
	deployCounts := make(map[string]int)
	attachmentWriteAt := make(map[string]time.Time)
	firstPreviewAt := make(map[string]time.Time)

	// These contenders run through the ordinary provider API wrappers in the
	// same process. Their HTTP destination is a local server, so neither write
	// can modify the controller even if the fabric guard releases too early.
	const probeVRF = "TF_ACC_VRF_LOCK_PROBE"
	otherFabric := cfg.ND.Fabric + "_LOCK_PROBE"
	otherFabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(otherFabric)
	probeWrites := make(map[string]time.Time)
	probeResults := make(chan error, 3)
	probeServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var operation string
		switch {
		case req.Method == http.MethodPut && req.URL.EscapedPath() == fabricPath+"/vrfs/"+probeVRF:
			operation = "same-fabric PUT"
		case req.Method == http.MethodPost && req.URL.EscapedPath() == fabricPath+"/vrfs":
			operation = "same-fabric POST"
		case req.Method == http.MethodPut && req.URL.EscapedPath() == otherFabricPath+"/vrfs/"+probeVRF:
			operation = "other-fabric PUT"
		default:
			http.NotFound(w, req)
			return
		}
		observationMu.Lock()
		probeWrites[operation] = time.Now()
		observationMu.Unlock()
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
	startWrite := func(fabric, method string) {
		started := make(chan struct{})
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			apiClient := api.NewVrfAPI(&probeClient, fabric)
			close(started)
			if method == http.MethodPut {
				_, err := apiClient.Definition(probeVRF).Put([]byte(`{}`), &opts)
				probeResults <- err
				return
			}
			_, err := apiClient.Definitions().Post([]byte(`{}`), &opts)
			probeResults <- err
		}()
		<-started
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
		if !proxyEnabled.Load() {
			return false
		}
		requestPath := req.URL.EscapedPath()
		if req.Method != http.MethodPost {
			return false
		}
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
				ownerObservations++
				first := ownerObservations == 1
				status := "pending"
				if ownerObservations >= 3 {
					status = "deployed"
					if ownerTerminalAt.IsZero() {
						ownerTerminalAt = time.Now()
					}
				}
				observationMu.Unlock()
				if first {
					startWrite(cfg.ND.Fabric, http.MethodPut)
					startWrite(cfg.ND.Fabric, http.MethodPost)
					startWrite(otherFabric, http.MethodPut)
				}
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
		timeout := time.NewTimer(10 * time.Second)
		defer timeout.Stop()
		for range 3 {
			select {
			case err := <-probeResults:
				if err != nil {
					return fmt.Errorf("lock probe request failed: %w", err)
				}
			case <-timeout.C:
				return errors.New("the lock probes did not complete during or after deployment")
			}
		}
		observationMu.Lock()
		defer observationMu.Unlock()
		if len(scopeErrors) != 0 {
			return errors.New(strings.Join(scopeErrors, "; "))
		}
		if workflowOwner == "" {
			return errors.New("no attachment workflow acquired the fabric reservation")
		}
		if ownerObservations < 3 || ownerTerminalAt.IsZero() {
			return fmt.Errorf("the first workflow did not poll the exact attachment from pending to deployed: observations=%d", ownerObservations)
		}
		for _, operation := range []string{"same-fabric PUT", "same-fabric POST"} {
			if written := probeWrites[operation]; written.IsZero() || written.Before(ownerTerminalAt) {
				return fmt.Errorf("%s must reach the controller after terminal attachment convergence", operation)
			}
		}
		if written := probeWrites["other-fabric PUT"]; written.IsZero() || !written.Before(ownerTerminalAt) {
			return errors.New("the other-fabric PUT did not reach the controller while deployment was in progress")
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
			return errors.New("the second workflow preview preceded terminal attachment convergence of the first workflow")
		}
		if written := attachmentWriteAt[otherName]; written.IsZero() || (!written.Before(firstPreviewAt[workflowOwner]) && written.Before(ownerTerminalAt)) {
			return errors.New("the second resource attachment write overlapped the first workflow's deployment")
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

func TestAccVrfsResourceInventorySwitchIDFallback(t *testing.T) {
	cfg, client, serial := vrfsLifecycleSetup(t)
	if len(cfg.ND.SwitchIP) == 0 || net.ParseIP(cfg.ND.SwitchIP[0]).To4() == nil {
		t.Skip("nd.switch_ip must contain the first switch's management IPv4 address")
	}
	fabric, switchIP := cfg.ND.Fabric, cfg.ND.SwitchIP[0]
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	bySerial, byIP := "TF_ACC_VRF_SWID_SER_"+suffix, "TF_ACC_VRF_SWID_IP_"+suffix
	const description, alternateID = "VXLAN inventory switch ID fixture", "TFACCSWITCHIDALT"
	const (
		inventoryDuplicate int32 = iota
		inventoryDifferentID
		inventorySwitchIDOnly
	)
	type fixtureAttachment struct {
		accepted atomic.Bool
		vni      atomic.Int64
		attaches atomic.Int32
		detaches atomic.Int32
	}
	fixtures := map[string]*fixtureAttachment{bySerial: {}, byIP: {}}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	inventoryPath, attachmentPath := fabricPath+"/switches", fabricPath+"/vrfAttachments"
	createPath, removePath := fabricPath+"/vrfs", fabricPath+"/vrfActions/remove"
	previewPath, deployPath := fabricPath+"/vrfActions/preview", fabricPath+"/vrfActions/deploy"
	var mode, rewrites, blockedWrites atomic.Int32
	var allowCleanup atomic.Bool
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if req.Method == http.MethodGet || !strings.HasPrefix(path, "/api/v1/manage/fabrics/") || path == attachmentPath+"/query" && req.Method == http.MethodPost {
			return false
		}
		body, err := io.ReadAll(req.Body)
		var scope struct {
			VRFs        []vrfsDefinitionResponse     `json:"vrfs"`
			Attachments []vrfsAttachmentResponseItem `json:"attachments"`
			VRFNames    []string                     `json:"vrfNames"`
			SwitchIDs   []string                     `json:"switchIds"`
		}
		valid := mode.Load() == inventorySwitchIDOnly && req.Method == http.MethodPost && err == nil && json.Unmarshal(body, &scope) == nil
		if valid {
			switch path {
			case createPath:
				valid = len(scope.VRFs) == len(fixtures) && scope.VRFs[0].VRFName != scope.VRFs[1].VRFName
				for _, definition := range scope.VRFs {
					fixture := fixtures[definition.VRFName]
					valid = valid && fixture != nil && !fixture.accepted.Load() && definition.FabricName == fabric && definition.CoreData.Description == description
				}
			case attachmentPath:
				seen := make(map[string]struct{})
				for _, row := range scope.Attachments {
					fixture := fixtures[row.VRFName]
					_, duplicate := seen[row.VRFName]
					valid = valid && !duplicate && fixture != nil && fixture.accepted.Load() && row.SwitchID == serial && row.Attach != nil &&
						(*row.Attach && !allowCleanup.Load() || !*row.Attach && allowCleanup.Load())
					seen[row.VRFName] = struct{}{}
				}
				valid = valid && len(seen) > 0
				if valid {
					for _, row := range scope.Attachments {
						if *row.Attach {
							fixtures[row.VRFName].attaches.Add(1)
						} else {
							fixtures[row.VRFName].detaches.Add(1)
						}
					}
				}
			case previewPath, deployPath, removePath:
				valid = len(scope.VRFNames) > 0 && len(scope.VRFNames) == len(canonicalTestStrings(scope.VRFNames))
				if path == removePath {
					// A partial create can roll back its acknowledged names before normal teardown.
					valid = valid && len(scope.SwitchIDs) == 0
				} else {
					valid = valid && allowCleanup.Load() && len(scope.VRFNames) == 1 && slices.Equal(scope.SwitchIDs, []string{serial})
				}
				for _, name := range scope.VRFNames {
					fixture := fixtures[name]
					valid = valid && fixture != nil && fixture.accepted.Load() && fixture.vni.Load() > 0
				}
			default:
				valid = false
			}
		}
		if !valid {
			blockedWrites.Add(1)
			http.Error(w, "inventory switch ID fixture blocked an unexpected write or scope", http.StatusBadRequest)
			return true
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		path := resp.Request.URL.EscapedPath()
		switch {
		case resp.Request.Method == http.MethodGet && path == inventoryPath && resp.StatusCode == http.StatusOK:
			return mutateVRFsProxyJSON(resp, func(payload map[string]any) error {
				rows, _ := payload["switches"].([]any)
				var target map[string]any
				for _, raw := range rows {
					row, _ := raw.(map[string]any)
					primary, _ := row["serialNumber"].(string)
					id, _ := row["switchId"].(string)
					if primary == serial || primary == "" && id == serial {
						if target != nil || id != "" && id != serial || row["ip"] != switchIP && row["fabricManagementIp"] != switchIP {
							return fmt.Errorf("inventory fixture could not verify its real switch ID and management IP")
						}
						target = row
					}
				}
				if target == nil {
					return fmt.Errorf("inventory fixture did not receive its real switch")
				}
				if mode.Load() == inventoryDifferentID {
					target["serialNumber"], target["switchId"] = serial, alternateID
				} else {
					delete(target, "serialNumber")
					target["switchId"] = serial
					if mode.Load() == inventoryDuplicate {
						payload["switches"] = append(rows, map[string]any{"switchId": alternateID, "ip": switchIP})
					}
				}
				rewrites.Add(1)
				return nil
			})
		case resp.Request.Method == http.MethodPost && path == createPath && resp.StatusCode == http.StatusMultiStatus:
			return mutateVRFsProxyJSON(resp, func(payload map[string]any) error {
				results, _ := payload["results"].([]any)
				counts := make(map[string]int)
				for _, raw := range results {
					row, _ := raw.(map[string]any)
					name, _ := row["vrfName"].(string)
					counts[name]++
				}
				for _, raw := range results {
					row, _ := raw.(map[string]any)
					name, _ := row["vrfName"].(string)
					if fixture := fixtures[name]; fixture != nil && counts[name] == 1 && row["status"] == "success" {
						if id, ok := row["vrfId"].(float64); ok && id > 0 && id == float64(int64(id)) {
							fixture.vni.CompareAndSwap(0, int64(id))
						}
						fixture.accepted.Store(true)
					}
				}
				return nil
			})
		case resp.Request.Method == http.MethodGet && strings.HasPrefix(path, createPath+"/") && resp.StatusCode == http.StatusOK:
			name := strings.TrimPrefix(path, createPath+"/")
			fixture := fixtures[name]
			if fixture == nil || !fixture.accepted.Load() {
				return nil
			}
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				core, _ := definition["coreData"].(map[string]any)
				id, ok := definition["vrfId"].(float64)
				if definition["vrfName"] != name || definition["fabricName"] != fabric || core["vrfDescription"] != description ||
					!ok || id < 1 || id != float64(int64(id)) {
					return fmt.Errorf("inventory switch ID fixture received a mismatched definition for %q", name)
				}
				fixture.vni.CompareAndSwap(0, int64(id))
				if fixture.vni.Load() != int64(id) {
					return fmt.Errorf("inventory switch ID fixture observed a different VNI for %q", name)
				}
				return nil
			})
		default:
			return nil
		}
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	readOwned := func(name string) error {
		actual, err := readVRFDefinitionForTest(client, fabric, name)
		if err != nil {
			return err
		}
		fixture := fixtures[name]
		if !fixture.accepted.Load() || actual.FabricName != fabric || actual.VRFName != name || actual.CoreData.Description != description ||
			actual.VRFID == nil || *actual.VRFID < 1 {
			return fmt.Errorf("inventory switch ID fixture could not verify ownership of %q", name)
		}
		fixture.vni.CompareAndSwap(0, *actual.VRFID)
		if fixture.vni.Load() != *actual.VRFID {
			return fmt.Errorf("inventory switch ID fixture observed a different VNI for %q", name)
		}
		return nil
	}
	advance := func(next int32) func() {
		return func() {
			if rewrites.Load() == 0 || blockedWrites.Load() != 0 {
				t.Fatalf("expected rewritten inventory and no invalid writes, got rewrites=%d blocked=%d", rewrites.Load(), blockedWrites.Load())
			}
			mode.Store(next)
			rewrites.Store(0)
			manage.GetSwitchDBInstance().ClearFabric(fabric)
		}
	}
	var stepCount int
	options := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	build := func(selectors map[string]string) string {
		values := make(map[string]resource_vrfs.NDFCVrfsValue, len(selectors))
		for name, selector := range selectors {
			values[name] = vrfsLifecycleValue(description, selector, "", false)
		}
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, fabric, false, values)
		return vrfsConfigForStep(t, &stepCount, options, model)
	}
	ambiguous := build(map[string]string{byIP: switchIP})
	invalidAlias := build(map[string]string{bySerial: alternateID})
	valid := build(map[string]string{bySerial: serial, byIP: switchIP})
	expectedRejection := func(selector string) *regexp.Regexp {
		return regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf("attachment selector %q does not identify a switch", selector)))
	}
	checkWrites := func(cleanup bool) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			if rewrites.Load() == 0 || blockedWrites.Load() != 0 {
				return fmt.Errorf("expected switchId-only inventory and no out-of-scope writes")
			}
			for _, name := range []string{bySerial, byIP} {
				fixture := fixtures[name]
				if fixture.attaches.Load() != 1 || cleanup && fixture.detaches.Load() != 1 {
					return fmt.Errorf("expected exact canonical attachment operations for VRF %q, got attaches=%d detaches=%d", name, fixture.attaches.Load(), fixture.detaches.Load())
				}
			}
			return nil
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, serial)
			if err := checkVRFsAbsent(client, fabric, bySerial, byIP)(nil); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				var owned []string
				for _, name := range []string{bySerial, byIP} {
					if !fixtures[name].accepted.Load() {
						continue
					}
					if err := readOwned(name); err == nil {
						owned = append(owned, name)
					} else if !errors.Is(err, ndapi.ErrNotFound) {
						t.Errorf("cannot verify ownership of inventory switch ID fixture %q for cleanup: %v", name, err)
					}
				}
				if len(owned) != 0 {
					cleanupVRFTestFixtures(t, client, fabric, owned, []string{serial})
				}
			})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             resource.ComposeTestCheckFunc(checkVRFsAbsent(client, fabric, bySerial, byIP), checkWrites(true)),
		Steps: []resource.TestStep{
			{Config: ambiguous, ExpectError: expectedRejection(switchIP)},
			{PreConfig: advance(inventoryDifferentID), Config: invalidAlias, ExpectError: expectedRejection(alternateID)},
			{
				PreConfig: advance(inventorySwitchIDOnly),
				Config:    valid,
				Check: composeVRFsChecks(vrfsParityRowChecks(client, fabric, bySerial, serial, serial, "", "pending"),
					func(_ *terraform.State) error { return errors.Join(readOwned(bySerial), readOwned(byIP)) },
					checkWrites(false),
					resource.ComposeTestCheckFunc(vrfsParityRowChecks(client, fabric, byIP, switchIP, serial, "", "pending")...),
				),
			},
			{PreConfig: func() { allowCleanup.Store(true) }, Config: valid, PlanOnly: true},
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
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(
					fmt.Sprintf("VRF %q `vrf_id` is immutable after creation", immutableName),
				)),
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
	expected := map[string]any{"loopbackId": id, "loopbackIpv4Address": nil, "loopbackIpv6Address": nil}
	if ipv4 != "" {
		expected["loopbackIpv4Address"] = ipv4
	}
	if ipv6 != "" {
		expected["loopbackIpv6Address"] = ipv6
	}
	return checkVRFAttachmentInstanceFields(client, fabric, vrf, serial, expected)
}

func checkVRFAttachmentInstanceFields(client *nd.Client, fabric, vrf, serial string, expected map[string]any) resource.TestCheckFunc {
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
			return fmt.Errorf("VRF %q instance fields readback failed: %w", vrf, err)
		}
		response := []byte(result.Raw)
		var decoded struct {
			Attachments []struct {
				SwitchID       string                     `json:"switchId"`
				InstanceValues map[string]json.RawMessage `json:"instanceValues"`
			} `json:"attachments"`
		}
		if json.Unmarshal(response, &decoded) != nil || len(decoded.Attachments) != 1 {
			return fmt.Errorf("VRF %q instance fields readback was not one valid attachment row", vrf)
		}
		got := decoded.Attachments[0]
		if got.SwitchID != serial {
			return fmt.Errorf("VRF %q returned unexpected attachment identity", vrf)
		}
		return checkVRFWireFields("instanceValues", got.InstanceValues, expected)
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
	vpnImport, vpnExport := []string{"65000:601"}, []string{"65000:602"}
	evpnImport, evpnExport := []string{"65000:603"}, []string{"65000:604"}
	instanceFields := map[string]any{
		"loopbackId": loopID, "loopbackIpv4Address": loopIPv4, "loopbackIpv6Address": loopIPv6,
		"routeTargetImport": vpnImport, "routeTargetExport": vpnExport,
		"evpnRouteTargetImport": evpnImport, "evpnRouteTargetExport": evpnExport,
	}
	omittedInstanceFields := make(map[string]any, len(instanceFields))
	for key := range instanceFields {
		omittedInstanceFields[key] = nil
	}

	cases := []struct {
		freeform      string
		secondConfig  string
		omitFreeform  bool
		removeSecond  bool
		instance      bool
		clearInstance bool
	}{
		{secondConfig: sibling},
		{freeform: "! Terraform first freeform line\n! Terraform second freeform line", secondConfig: sibling},
		{freeform: "! Terraform updated first line\n! Terraform updated second line", secondConfig: updatedSibling},
		{secondConfig: updatedSibling, omitFreeform: true},
		{freeform: "! Terraform subsequently configured", secondConfig: updatedSibling},
		{secondConfig: updatedSibling}, // explicit empty string clears the preceding value
		{removeSecond: true},
		{secondConfig: updatedSibling}, // reattach the second switch using the same management-IP selector
		{secondConfig: updatedSibling, instance: true},
		{secondConfig: updatedSibling, clearInstance: true},
	}
	steps := make([]resource.TestStep, 0, len(cases)+1)
	var lastConfig string
	for _, testCase := range cases {
		first := resource_vrfs.NDFCAttachListValue{FreeformConfig: testCase.freeform}
		if testCase.instance {
			first.InstanceValues.RouteTargetImport, first.InstanceValues.RouteTargetExport = vpnImport, vpnExport
			first.InstanceValues.RouteTargetImportEvpn, first.InstanceValues.RouteTargetExportEvpn = evpnImport, evpnExport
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
		configMap["OmitEmptyVrfFreeformConfig"] = strconv.FormatBool(testCase.omitFreeform)
		lastConfig = vrfsConfigForStep(t, &stepCount, configMap, model)
		checks := VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty())
		checks = append(checks, resource.TestCheckResourceAttr(vrfsAttachmentResourceName, "vrfs."+vrf+".attach_list.%", strconv.Itoa(len(attachments))))
		if testCase.omitFreeform {
			checks = append(checks, checkVRFAttachment(client, cfg.ND.Fabric, vrf, serialA, true, "", "pending"))
		} else {
			checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, vrf, serialA, serialA, testCase.freeform, "pending")...)
		}
		if testCase.removeSecond {
			checks = append(checks, checkVRFAttachment(client, cfg.ND.Fabric, vrf, serialB, false, "", "notApplicable"))
		} else {
			checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, vrf, ipB, serialB, testCase.secondConfig, "pending")...)
		}
		if testCase.instance {
			checks = append(checks, checkVRFAttachmentInstanceFields(client, cfg.ND.Fabric, vrf, serialA, instanceFields))
		}
		step := resource.TestStep{Config: lastConfig}
		attachment := tfjsonpath.New("vrfs").AtMapKey(vrf).AtMapKey("attach_list").AtMapKey(serialA)
		if testCase.omitFreeform {
			step.ConfigPlanChecks, step.ConfigStateChecks = vrfOmittedFieldChecks(vrfsAttachmentResourceName, attachment, "freeform_config")
		}
		if testCase.clearInstance {
			checks = append(checks, checkVRFAttachmentInstanceFields(client, cfg.ND.Fabric, vrf, serialA, omittedInstanceFields))
			step.ConfigPlanChecks, step.ConfigStateChecks = vrfOmittedFieldChecks(vrfsAttachmentResourceName, attachment,
				"loopback_id", "loopback_ipv4", "loopback_ipv6", "route_target_import", "route_target_export",
				"route_target_import_evpn", "route_target_export_evpn")
		}
		step.Check = resource.ComposeTestCheckFunc(checks...)
		steps = append(steps, step)
		if testCase.omitFreeform {
			steps = append(steps, resource.TestStep{Config: lastConfig, PlanOnly: true, ExpectNonEmptyPlan: false})
		}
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
	cfg := helper.GetConfig("global")
	serialA, ipA, serialB, ipB := vrfsParitySwitchPair(t, cfg)
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(cfg.ND.Fabric)
	previewPath, deployPath := fabricPath+"/vrfActions/preview", fabricPath+"/vrfActions/deploy"
	var scopeMu sync.Mutex
	var expectedScopes map[string][]string
	var seenScopes map[[3]string]struct{}
	var rejectedScope bool
	var pendingConfigReads int
	var rejectDeploy, rejectDefinition string
	var rejectedDefinitionWrites int
	var retryOnly bool
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		endpoint := req.URL.EscapedPath()
		scopeMu.Lock()
		defer scopeMu.Unlock()
		if expectedScopes == nil {
			return false
		}
		if req.Method == http.MethodPut && endpoint == rejectDefinition {
			rejectedDefinitionWrites++
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]any{"message": "injected VRF definition rejection during deploy scope switch"})
			return true
		}
		if retryOnly && strings.HasPrefix(endpoint, fabricPath+"/") && req.Method != http.MethodGet && endpoint != fabricPath+"/vrfAttachments/query" &&
			endpoint != fabricPath+"/vrfAttachments" && endpoint != previewPath && endpoint != deployPath {
			rejectedScope = true
			http.Error(w, "scope switch retry fixture blocked an unexpected write", http.StatusBadRequest)
			return true
		}
		if req.Method == http.MethodGet && strings.HasPrefix(endpoint, fabricPath+"/switches/") && strings.HasSuffix(endpoint, "/pendingConfig") {
			pendingConfigReads++
		}
		if req.Method != http.MethodPost || endpoint != previewPath && endpoint != deployPath && endpoint != fabricPath+"/vrfAttachments" {
			return false
		}
		var scope struct {
			VRFNames    []string                     `json:"vrfNames"`
			SwitchIDs   []string                     `json:"switchIds"`
			Attachments []vrfsAttachmentResponseItem `json:"attachments"`
		}
		body, err := io.ReadAll(req.Body)
		if err != nil || json.Unmarshal(body, &scope) != nil {
			rejectedScope = true
			http.Error(w, "deploy scope fixture could not decode request", http.StatusBadRequest)
			return true
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		if endpoint == fabricPath+"/vrfAttachments" {
			for _, row := range scope.Attachments {
				if row.Attach != nil && !*row.Attach {
					// Let Terraform destroy fixtures even if Apply fails before checks run.
					expectedScopes = nil
					break
				}
			}
			if retryOnly && expectedScopes != nil {
				rejectedScope = true
				http.Error(w, "scope switch retry fixture blocked an attachment write", http.StatusBadRequest)
				return true
			}
			return false
		}
		if len(scope.VRFNames) == 0 || len(scope.SwitchIDs) == 0 {
			rejectedScope = true
			http.Error(w, "deploy scope fixture blocked an unexpected VRF or switch set", http.StatusBadRequest)
			return true
		}
		for _, name := range scope.VRFNames {
			for _, serial := range scope.SwitchIDs {
				key := [3]string{endpoint, name, serial}
				_, duplicate := seenScopes[key]
				if duplicate || !slices.Contains(expectedScopes[name], serial) {
					rejectedScope = true
					http.Error(w, "deploy scope fixture blocked a duplicate or unselected pair", http.StatusBadRequest)
					return true
				}
				seenScopes[key] = struct{}{}
			}
		}
		if endpoint == deployPath && slices.Contains(scope.VRFNames, rejectDeploy) {
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]any{"message": "injected VRF deploy rejection"})
			return true
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	checkScopes := func(_ *terraform.State) error {
		scopeMu.Lock()
		defer scopeMu.Unlock()
		expected := expectedScopes
		expectedScopes = nil
		if expected == nil {
			return fmt.Errorf("deploy scope fixture stopped tracking before its check")
		}
		if rejectedScope {
			return fmt.Errorf("deploy scope fixture received an invalid or duplicate submission")
		}
		if pendingConfigReads != 0 {
			return fmt.Errorf("deploy scope made %d pending configuration reads", pendingConfigReads)
		}
		for name, serials := range expected {
			for _, endpoint := range []string{previewPath, deployPath} {
				if name == rejectDeploy && endpoint == previewPath {
					continue
				}
				for _, serial := range serials {
					if _, found := seenScopes[[3]string{endpoint, name, serial}]; !found {
						return fmt.Errorf("expected %s for VRF %q and switch %q", endpoint, name, serial)
					}
				}
			}
		}
		return nil
	}
	withScopes := func(step resource.TestStep, expected map[string][]string) resource.TestStep {
		step.PreConfig = func() {
			scopeMu.Lock()
			defer scopeMu.Unlock()
			expectedScopes = expected
			seenScopes = make(map[[3]string]struct{})
			rejectedScope = false
			rejectDeploy, rejectDefinition = "", ""
			rejectedDefinitionWrites = 0
			retryOnly = false
			pendingConfigReads = 0
		}
		step.Check = resource.ComposeTestCheckFunc(checkScopes, step.Check)
		return step
	}
	targetSerials := []string{serialA, serialB}
	slices.Sort(targetSerials)
	for _, scope := range []struct {
		name string
		root bool
	}{{name: "per_vrf"}, {name: "root", root: true}} {
		t.Run(scope.name, func(t *testing.T) {
			t.Cleanup(func() {
				scopeMu.Lock()
				defer scopeMu.Unlock()
				expectedScopes = nil
			})
			suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
			target, sibling := "TF_ACC_VRF_DEP_A_"+suffix, "TF_ACC_VRF_DEP_B_"+suffix
			changed, unchanged := "TF_ACC_VRF_DEP_C_"+suffix, "TF_ACC_VRF_DEP_D_"+suffix
			names := []string{target, sibling}
			if !scope.root {
				names = append(names, changed, unchanged)
			}
			var stepCount int
			configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
			build := func(rootDeploy, added bool) *resource_vrfs.NDFCVrfsModel {
				targetAttachments := map[string]resource_vrfs.NDFCAttachListValue{ipA: {FreeformConfig: ""}}
				if added {
					targetAttachments[ipB] = resource_vrfs.NDFCAttachListValue{FreeformConfig: ""}
				}
				values := map[string]resource_vrfs.NDFCVrfsValue{
					target:  {Deploy: !scope.root, AttachList: targetAttachments},
					sibling: {Deploy: !scope.root && added, AttachList: map[string]resource_vrfs.NDFCAttachListValue{ipB: {FreeformConfig: ""}}},
				}
				if !scope.root {
					description := "Per-VRF deploy scope baseline"
					if added {
						description = "Per-VRF deploy scope definition changed"
					}
					values[changed] = vrfsLifecycleValue(description, ipA, "", true)
					values[unchanged] = vrfsLifecycleValue("Per-VRF deploy scope unchanged", ipA, "", true)
				}
				var model *resource_vrfs.NDFCVrfsModel
				helper.GenerateVrfsObject(&model, cfg.ND.Fabric, rootDeploy, values)
				return model
			}
			step := func(model *resource_vrfs.NDFCVrfsModel, added bool, targetStatus, siblingStatus string) resource.TestStep {
				checks := VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty())
				checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, target, ipA, serialA, "", targetStatus)...)
				checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, sibling, ipB, serialB, "", siblingStatus)...)
				if !scope.root {
					checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, changed, ipA, serialA, "", "deployed")...)
					checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, unchanged, ipA, serialA, "", "deployed")...)
				}
				if added {
					checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, target, ipB, serialB, "", targetStatus)...)
				}
				return resource.TestStep{Config: vrfsConfigForStep(t, &stepCount, configMap, model), Check: resource.ComposeTestCheckFunc(checks...)}
			}
			initial := build(false, false)
			steps := make([]resource.TestStep, 0, 5)
			if scope.root {
				initialStep := withScopes(step(initial, false, "pending", "pending"), map[string][]string{})
				enabled := build(true, false)
				enabledStep := withScopes(step(enabled, false, "deployed", "deployed"), map[string][]string{target: {serialA}, sibling: {serialB}})
				added := build(true, true)
				addedStep := withScopes(step(added, true, "deployed", "deployed"), map[string][]string{target: targetSerials, sibling: {serialB}})
				disabled := build(false, true)
				selective := build(false, true)
				selected := selective.Vrfs[target]
				selected.Deploy = true
				selective.Vrfs[target] = selected
				// Stage a sibling attachment on a switch also used by the selected VRF.
				selective.Vrfs[sibling].AttachList[ipA] = resource_vrfs.NDFCAttachListValue{}
				selectiveStep := step(selective, true, "deployed", "deployed")
				selectiveStep.Check = resource.ComposeTestCheckFunc(append(
					[]resource.TestCheckFunc{selectiveStep.Check},
					vrfsParityRowChecks(client, cfg.ND.Fabric, sibling, ipA, serialA, "", "pending")...,
				)...)
				selectiveStep = withScopes(selectiveStep, map[string][]string{})

				restored := build(true, true)
				restored.Vrfs[sibling].AttachList[ipA] = resource_vrfs.NDFCAttachListValue{}
				restoredStep := step(restored, true, "deployed", "deployed")
				restoredStep.Check = resource.ComposeTestCheckFunc(append(
					[]resource.TestCheckFunc{restoredStep.Check},
					vrfsParityRowChecks(client, cfg.ND.Fabric, sibling, ipA, serialA, "", "deployed")...,
				)...)
				restoredStep = withScopes(restoredStep, map[string][]string{target: targetSerials, sibling: targetSerials})

				steps = append(steps,
					initialStep,
					enabledStep,
					addedStep, // add a management-IP attachment while root deployment remains enabled
					resource.TestStep{Config: addedStep.Config, PlanOnly: true, ExpectNonEmptyPlan: false},
					resource.TestStep{
						Config:      vrfsConfigForStep(t, &stepCount, configMap, disabled),
						ExpectError: regexp.MustCompile(`VRF Deployment Policy Cannot Be Disabled`),
					},
					selectiveStep,
					resource.TestStep{Config: selectiveStep.Config, PlanOnly: true, ExpectNonEmptyPlan: false},
					restoredStep,
					resource.TestStep{Config: restoredStep.Config, PlanOnly: true, ExpectNonEmptyPlan: false},
				)
			} else {
				initialStep := withScopes(step(initial, false, "deployed", "pending"), map[string][]string{target: {serialA}, changed: {serialA}, unchanged: {serialA}})
				added := build(false, true)
				addedStep := withScopes(step(added, true, "deployed", "deployed"), map[string][]string{target: targetSerials, sibling: {serialB}, changed: {serialA}})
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
					if err := checkVRFsAbsent(client, cfg.ND.Fabric, names...)(nil); err != nil {
						t.Fatal(err)
					}
				},
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, names...),
				Steps:                    steps,
			})
		})
	}
	t.Run("scope_switch_retry", func(t *testing.T) {
		suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
		selected, excluded := "TF_ACC_VRF_SCOPE_RETRY_A_"+suffix, "TF_ACC_VRF_SCOPE_RETRY_B_"+suffix
		const baselineDescription = "Terraform deploy scope retry baseline"
		var stepCount int
		configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
		build := func(rootDeploy bool, description string) *resource_vrfs.NDFCVrfsModel {
			var model *resource_vrfs.NDFCVrfsModel
			helper.GenerateVrfsObject(&model, cfg.ND.Fabric, rootDeploy, map[string]resource_vrfs.NDFCVrfsValue{
				selected: vrfsLifecycleValue(description, ipA, "", !rootDeploy),
				excluded: vrfsLifecycleValue(baselineDescription, ipB, "", false),
			})
			return model
		}
		baseline := build(true, baselineDescription)
		rootConfig := vrfsConfigForStep(t, &stepCount, configMap, baseline)
		switchConfig := vrfsConfigForStep(t, &stepCount, configMap, build(false, "Terraform deploy scope switch rejected"))
		checkRootState := func(excludedStatus string) resource.TestCheckFunc {
			checks := VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *baseline, path.Empty())
			checks = append(checks, checkVRFDefinition(client, cfg.ND.Fabric, selected, baselineDescription))
			checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, selected, ipA, serialA, "", "deployed")...)
			checks = append(checks, vrfsParityRowChecks(client, cfg.ND.Fabric, excluded, ipB, serialB, "", excludedStatus)...)
			return resource.ComposeTestCheckFunc(checks...)
		}
		// Keep a real retry for the excluded attachment in the root policy's state.
		seed := withScopes(resource.TestStep{Config: rootConfig, ExpectNonEmptyPlan: true, Check: checkRootState("pending")},
			map[string][]string{selected: {serialA}, excluded: {serialB}})
		startSeed := seed.PreConfig
		seed.PreConfig = func() {
			startSeed()
			scopeMu.Lock()
			defer scopeMu.Unlock()
			rejectDeploy = excluded
		}
		// Reject the definition update before a new deployment policy is saved.
		failedSwitch := withScopes(resource.TestStep{
			Config:      switchConfig,
			ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf("VRF %q update request failed: HTTP Request failed: StatusCode 400", selected))),
		}, map[string][]string{})
		startSwitch := failedSwitch.PreConfig
		failedSwitch.PreConfig = func() {
			startSwitch()
			scopeMu.Lock()
			defer scopeMu.Unlock()
			rejectDefinition = fabricPath + "/vrfs/" + url.PathEscape(selected)
		}
		retry := withScopes(resource.TestStep{
			Config: rootConfig,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(vrfsAttachmentResourceName, plancheck.ResourceActionUpdate),
			}},
			Check: checkRootState("deployed"),
		}, map[string][]string{excluded: {serialB}})
		startRetry := retry.PreConfig
		retry.PreConfig = func() {
			if err := checkScopes(nil); err != nil {
				t.Fatal(err)
			}
			scopeMu.Lock()
			rejectedWrites := rejectedDefinitionWrites
			scopeMu.Unlock()
			if rejectedWrites != 1 {
				t.Fatalf("scope switch rejected %d definition writes, expected one", rejectedWrites)
			}
			startRetry()
			scopeMu.Lock()
			defer scopeMu.Unlock()
			retryOnly = true

		}

		resource.Test(t, resource.TestCase{
			PreCheck: func() {
				testAccPreCheck(t, "vrfs")
				requireVRFsSwitchesClean(t, client, cfg.ND.Fabric, targetSerials)
				if err := checkVRFsAbsent(client, cfg.ND.Fabric, selected, excluded)(nil); err != nil {
					t.Fatal(err)
				}
			},
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
			CheckDestroy:             checkVRFsAbsent(client, cfg.ND.Fabric, selected, excluded),
			Steps: []resource.TestStep{
				seed,
				failedSwitch,
				retry,
				{Config: rootConfig, PlanOnly: true, ExpectNonEmptyPlan: false},
			},
		})
	})
}

func writeVRFSyncInventory(w http.ResponseWriter, statuses map[string]string) {
	switches := make([]map[string]any, 0, len(statuses))
	for serial, status := range statuses {
		switches = append(switches, map[string]any{"serialNumber": serial, "additionalData": map[string]string{"configSyncStatus": status}})
	}
	writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"switches": switches})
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
	foldPrefix := "TF_ACC_VRF_FOLD_" + suffix + "_"
	firstFold, secondFold := foldPrefix+"S", foldPrefix+"ſ"
	// T/t repeats earlier in the sorted keys, but S/ſ has the earlier first key.
	unicodeTwins := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{
		firstFold: caseDescription, secondFold: caseDescription,
		foldPrefix + "T": caseDescription, foldPrefix + "t": caseDescription,
	}))
	expectUnicodeTwins := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf("%q and %q identify the same Nexus Dashboard VRF.", firstFold, secondFold)))
	checkNoValidationRequests := func() {
		if count := configValidationRequests.Load(); count != 0 {
			t.Fatalf("case-colliding configuration sent %d controller requests", count)
		}
	}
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
			{PreConfig: checkNoValidationRequests, Config: unicodeTwins, ExpectError: expectUnicodeTwins},
			{
				PreConfig: func() {
					checkNoValidationRequests()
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
			TrmData:          resource_vrfs.NDFCFabricDataTrmDataValue{Trm: boolPtr(true), NoRp: boolPtr(true)},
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
	expectedError := regexp.MustCompile(vrfsWrappedDiagnosticPattern("`underlay_multicast_address` is required when either TRM family is enabled"))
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
	deployPath := fabricPath + "/vrfActions/deploy"
	previewPath, attachmentPath := fabricPath+"/vrfActions/preview", fabricPath+"/vrfAttachments"
	var previewFailures atomic.Int32
	var detachCount, cleanupDeploys, cleanupPreviews, wantDeploys atomic.Int32
	var holdDetachStatus atomic.Bool
	failPreview := func(count int32) {
		previewFailures.Store(count)
		detachCount.Store(0)
		cleanupDeploys.Store(0)
		cleanupPreviews.Store(0)
		wantDeploys.Store(count + 1)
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
		if req.Method != http.MethodPost || !holdDetachStatus.Load() || detachCount.Load() == 0 {
			return false
		}
		if req.URL.Path == deployPath {
			cleanupDeploys.Add(1)
		}
		if req.URL.Path != previewPath {
			return false
		}
		cleanupPreviews.Add(1)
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
			if previewFailures.Load() != 0 || detachCount.Load() != 1 ||
				cleanupDeploys.Load() != wantDeploys.Load() || cleanupPreviews.Load() != cleanupDeploys.Load() {
				return fmt.Errorf("cleanup must preview each accepted deploy without repeating detach: deploys=%d previews=%d detaches=%d",
					cleanupDeploys.Load(), cleanupPreviews.Load(), detachCount.Load())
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
				// Keep the detach pending through each accepted deploy's preview
				// failure. The next apply can recover from the retained state.
				PreConfig:   func() { failPreview(3) },
				Config:      detached,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern("did not converge within 60 status checks")),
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
	testAccVrfsResourceOutOfBandDetachRecovery(t, false)
}

func TestAccVrfsResourceDetachTerminalRejection(t *testing.T) {
	testAccVrfsResourceOutOfBandDetachRecovery(t, true)
}

func testAccVrfsResourceOutOfBandDetachRecovery(t *testing.T, terminalRejection bool) {
	t.Helper()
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
	var failureStatus, rejectionObservations atomic.Int32
	var observedAbsence atomic.Bool
	var rejectionWindow atomic.Bool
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
	allowFixtureWrite := func(req *http.Request, requestPath string) bool {
		if rejectionWindow.Load() {
			if req.Method != http.MethodPost || requestPath != attachmentPath ||
				detachWrites.Load() != 1 || !injectInvalidResult.Load() {
				return false
			}
		} else if req.Method == http.MethodPut {
			return requestPath == definitionPath && failureStatus.Load() == http.StatusBadRequest
		} else if req.Method != http.MethodPost || (requestPath != previewPath && requestPath != deployPath && requestPath != removePath) {
			return false
		}
		var scope struct {
			Attachments []vrfsAttachmentResponseItem `json:"attachments"`
			VRFNames    []string                     `json:"vrfNames"`
			SwitchIDs   []string                     `json:"switchIds"`
		}
		body, err := io.ReadAll(req.Body)
		if err != nil || json.Unmarshal(body, &scope) != nil {
			return false
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		switch requestPath {
		case attachmentPath:
			if len(scope.Attachments) != 1 {
				return false
			}
			row := scope.Attachments[0]
			return row.VRFName == vrfName && row.SwitchID == switchID && row.Attach != nil && !*row.Attach
		case removePath:
			return failureStatus.Load() == http.StatusForbidden &&
				slices.Equal(scope.VRFNames, []string{vrfName}) && len(scope.SwitchIDs) == 0
		default:
			return slices.Equal(scope.VRFNames, []string{vrfName}) && slices.Equal(scope.SwitchIDs, []string{switchID})
		}
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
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
		case req.Method == http.MethodPost && requestPath == queryPath:
		case req.Method == http.MethodPost && requestPath == attachmentPath:
			detachWrites.Add(1)
		case req.Method == http.MethodPost && requestPath == previewPath:
			cleanupPreviews.Add(1)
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
		if terminalRejection && strings.HasPrefix(requestPath, fabricPath+"/") &&
			!(req.Method == http.MethodPost && requestPath == queryPath) &&
			!allowFixtureWrite(req, requestPath) {
			unexpectedWrites.Add(1)
			http.Error(w, "fixture blocked an unexpected detach recovery write", http.StatusBadRequest)
			return true
		}
		if req.Method == http.MethodPost {
			switch requestPath {
			case attachmentPath:
				detachSubmitted.Store(true)
			case previewPath:
				holdPending.Store(false)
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
			if terminalRejection {
				invalidResponses.Add(1)
				replaceVRFsProxyResponse(resp, int(failureStatus.Load()), []byte(`{"message":"injected terminal detach rejection"}`))
				return nil
			}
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
				if terminalRejection && rejectionObservations.Add(1) == 1 && failureStatus.Load() == http.StatusForbidden {
					// The first Delete readback omits the pair. Later reads
					// reveal its observed pending cleanup for the next apply.
					observedAbsence.Store(true)
					replaceVRFsProxyResponse(resp, http.StatusOK, emptyBody)
					return nil
				}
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
	progressError := func(operation string, status int) *regexp.Regexp {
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
		prefix := `(?s)VRF\s+attachment\s+detach\s+results\s+were\s+incomplete.*`
		if terminalRejection {
			prefix = fmt.Sprintf(`(?s)VRF\s+attachment\s+detach\s+request\s+failed:.*StatusCode\s+%d.*`, status)
		}
		return regexp.MustCompile(prefix + vrfsWrappedDiagnosticPattern(progress))
	}
	startFailure := func(status int) {
		externalAttachVRFAttachmentForTest(t, client, fabric, vrfName, switchID)
		resetCounters()
		invalidResponses.Store(0)
		failureStatus.Store(int32(status))
		rejectionObservations.Store(0)
		observedAbsence.Store(false)
		detachSubmitted.Store(false)
		holdPending.Store(true)
		hideAttachedQueries.Store(1)
		injectInvalidResult.Store(true)
		preHandlerAttachmentQueries.Store(1)
		rejectionWindow.Store(true)
		operationWindow.Store(true)
	}
	assertFailedDetach := func(expectAbsence bool) {
		operationWindow.Store(false)
		rejectionWindow.Store(false)
		if remaining := preHandlerAttachmentQueries.Load(); remaining != 0 || !mutationPhaseReady.Load() {
			t.Fatalf("failed mutation did not consume its pre-handler attachment-query boundary: remaining=%d ready=%t", remaining, mutationPhaseReady.Load())
		}
		if count := invalidResponses.Load(); count != 1 {
			t.Fatalf("injected %d invalid detach responses; expected one", count)
		}
		if terminalRejection && (rejectionObservations.Load() < 2 || observedAbsence.Load() != expectAbsence) {
			t.Fatal("terminal detach did not exercise the expected recovery observations")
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
			if err := checkVRFsAbsent(client, fabric, vrfName)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{Config: base, Check: checkVRFDefinition(client, fabric, vrfName, "Out-of-band detach baseline")},
			{
				PreConfig:   func() { startFailure(http.StatusBadRequest) },
				Config:      updated,
				ExpectError: progressError("update", http.StatusBadRequest),
			},
			{
				PreConfig: func() {
					assertFailedDetach(false)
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
				PreConfig:   func() { startFailure(http.StatusForbidden) },
				Config:      updated,
				Destroy:     true,
				ExpectError: progressError("remove", http.StatusForbidden),
			},
			{
				PreConfig: func() {
					assertFailedDetach(true)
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
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || cfg.ND.Switches[1] == switchID {
		t.Skip("nd.switches must contain two distinct serials for independent VRF batch rejection")
	}
	siblingSwitch := cfg.ND.Switches[1]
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
	var rejectedDeploys atomic.Int32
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
		if req.URL.EscapedPath() == deployPath && name == failedName && rejectFailedScope.CompareAndSwap(true, false) {
			rejectedDeploys.Add(1)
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
			AttachList: map[string]resource_vrfs.NDFCAttachListValue{siblingSwitch: {FreeformConfig: freeformSentinel}},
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
		if rejectedDeploys.Load() != 1 {
			return fmt.Errorf("first create rejected %d target deploys; expected one", rejectedDeploys.Load())
		}
		if previewCounts[failedName] != 0 || deployCounts[failedName] != 1 {
			return fmt.Errorf("failed create scope submitted preview/deploy %d/%d; expected 0/1", previewCounts[failedName], deployCounts[failedName])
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
			"Submitted attachment deployment batch",
			"Acquired attachment workflow deploy lock",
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
			requireVRFsSwitchesClean(t, client, fabric, []string{switchID, siblingSwitch})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, failedName, siblingName),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					resetCounts()
					rejectedDeploys.Store(0)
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
	t.Helper()
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || cfg.ND.Switches[1] == switchID {
		t.Skip("nd.switches must contain two distinct serials for deployment timeout recovery")
	}
	switchIDs := []string{switchID, cfg.ND.Switches[1]}
	slices.Sort(switchIDs)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_DEP_TIMEOUT_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	configSentinel := "TF_ACC_DEVICE_CONFIG_" + acctest.RandStringFromCharSet(12, acctest.CharSetAlphaNum)
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := attachmentPath + "/query"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	var holdPending atomic.Bool
	var timeoutWindow atomic.Bool
	var recoveryWindow atomic.Bool
	var checkedDiagnostic atomic.Bool
	var previewCount atomic.Int32
	var deployCount atomic.Int32
	var pollCount atomic.Int32
	var invalidScopes atomic.Int32
	var recoveryPreviewCount atomic.Int32
	var recoveryDeployCount atomic.Int32
	var recoveryInvalidScopes atomic.Int32

	pendingRows := make([]map[string]any, 0, len(switchIDs))
	for _, serial := range switchIDs {
		pendingRows = append(pendingRows, map[string]any{
			"vrfName": vrfName, "switchId": serial, "attach": true, "status": "pending",
			"errorMessage": "interface Vlan3000\n  description " + configSentinel,
			"extraConfig":  "", "instanceValues": map[string]any{},
		})
	}
	pendingBody, err := json.Marshal(map[string]any{
		"attachments": pendingRows,
		"meta":        map[string]any{"counts": map[string]int{"remaining": 0, "total": len(pendingRows)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		requestPath := req.URL.EscapedPath()
		if req.Method == http.MethodPost && requestPath == attachmentPath {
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
					if attachment.VRFName == vrfName && slices.Contains(switchIDs, attachment.SwitchID) &&
						attachment.Attach != nil && !*attachment.Attach {
						holdPending.Store(false)
						timeoutWindow.Store(false)
						recoveryWindow.Store(false)
						break
					}
				}
			}
		}
		if req.Method == http.MethodPost && requestPath == queryPath && holdPending.Load() {
			replace := true
			var query struct {
				VRFNames  []string `json:"vrfNames"`
				SwitchIDs []string `json:"switchIds"`
			}
			body, readErr := io.ReadAll(req.Body)
			if readErr != nil || json.Unmarshal(body, &query) != nil || len(query.VRFNames) != 1 || query.VRFNames[0] != vrfName {
				replace = false
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			if replace {
				if len(query.SwitchIDs) != 0 {
					pollCount.Add(1)
				}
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
			!slices.Equal(scope.SwitchIDs, switchIDs)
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
		if invalidScope {
			http.Error(w, "fixture rejected a non-exact deployment scope", http.StatusBadRequest)
			return true
		}
		if timeoutActive {
			// Keep submission latency independent from the actual fabric. The
			// Exact scoped submissions still share the real poll budget.
			// The healthy retry later forwards its preview and deploy to ND.
			status := http.StatusOK
			if requestPath == deployPath {
				status = http.StatusAccepted
			}
			writeVRFsProxyJSON(w, status, map[string]any{})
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

	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	pendingModel := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, false)
	deployedModel := vrfsAttachmentModel(fabric, vrfName, switchID, true, "", false, true)
	var pendingChecks, deployedChecks []resource.TestCheckFunc
	vrfPath := tfjsonpath.New("vrfs").AtMapKey(vrfName)
	retryChecks := []plancheck.PlanCheck{plancheck.ExpectUnknownValue(vrfsAttachmentResourceName, vrfPath.AtMapKey("vrf_status"))}
	for _, serial := range switchIDs {
		pendingModel.Vrfs[vrfName].AttachList[serial] = resource_vrfs.NDFCAttachListValue{FreeformConfig: ""}
		deployedModel.Vrfs[vrfName].AttachList[serial] = resource_vrfs.NDFCAttachListValue{FreeformConfig: ""}
		pendingChecks = append(pendingChecks, vrfsParityRowChecks(client, fabric, vrfName, serial, serial, "", "pending")...)
		deployedChecks = append(deployedChecks, vrfsParityRowChecks(client, fabric, vrfName, serial, serial, "", "deployed")...)
		retryChecks = append(retryChecks, plancheck.ExpectUnknownValue(vrfsAttachmentResourceName, vrfPath.AtMapKey("attach_list").AtMapKey(serial).AtMapKey("attach_state")))
	}
	pending := vrfsConfigForStep(t, &stepCount, configMap, pendingModel)
	deployed := vrfsConfigForStep(t, &stepCount, configMap, deployedModel)
	timeoutDiagnostic := regexp.MustCompile(`(?s)` +
		regexp.QuoteMeta(vrfName) + `.*` +
		vrfsWrappedDiagnosticPattern("controller error present") + `.*` +
		vrfsWrappedDiagnosticPattern("did not converge within 60 status checks"))

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		ErrorCheck: func(err error) error {
			if timeoutWindow.Load() && strings.Contains(err.Error(), configSentinel) {
				return fmt.Errorf("Terraform exposed controller configuration in a deployment timeout diagnostic")
			}
			if timeoutWindow.Load() && timeoutDiagnostic.MatchString(err.Error()) {
				checkedDiagnostic.Store(true)
				return nil
			}
			return err
		},
		Steps: []resource.TestStep{
			{
				Config: pending,
				Check:  resource.ComposeTestCheckFunc(pendingChecks...),
			},
			{
				PreConfig: func() {
					previewCount.Store(0)
					deployCount.Store(0)
					pollCount.Store(0)
					invalidScopes.Store(0)
					holdPending.Store(true)
					timeoutWindow.Store(true)
				},
				Config: deployed,
			},
			{
				PreConfig: func() {
					if !checkedDiagnostic.Load() {
						t.Fatal("Terraform did not report the expected sanitized deployment timeout")
					}
					logData, err := os.ReadFile(diagnosticLogPath)
					if err != nil {
						t.Fatalf("read deployment timeout log: %v", err)
					}
					if !bytes.Contains(logData, []byte("Attachment deployment convergence completed")) {
						t.Fatal("deployment timeout marker was missing from the test log")
					}
					if bytes.Contains(logData, []byte(configSentinel)) {
						t.Fatal("deployment timeout log exposed controller configuration")
					}
					if previews, deploys := previewCount.Load(), deployCount.Load(); previews != 3 || deploys != 3 {
						t.Fatalf("deployment timeout submitted preview/deploy %d/%d times; expected 3/3", previews, deploys)
					}
					if polls := pollCount.Load(); polls != 60 {
						t.Fatalf("deployment timeout did %d guarded status checks; expected a shared budget of 60", polls)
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
				Config:           deployed,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: retryChecks},
				Check: composeVRFsChecks([]resource.TestCheckFunc{func(_ *terraform.State) error {
					recoveryWindow.Store(false)
					if previews, deploys := recoveryPreviewCount.Load(), recoveryDeployCount.Load(); previews != 1 || deploys != 1 || recoveryInvalidScopes.Load() != 0 {
						return fmt.Errorf("attachment timeout retry sent preview/deploy %d/%d or an inexact scope", previews, deploys)
					}
					return nil
				}}, deployedChecks...),
			},
			{Config: deployed, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func readVRFDeploymentScopeForTest(req *http.Request) (vrfNames, switchIDs []string, err error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, nil, err
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.ContentLength = int64(len(body))
	var scope struct {
		VRFNames  []string `json:"vrfNames"`
		SwitchIDs []string `json:"switchIds"`
	}
	if err := json.Unmarshal(body, &scope); err != nil {
		return nil, nil, err
	}
	return scope.VRFNames, scope.SwitchIDs, nil
}

func TestAccVrfsResourceCreateAttachmentConvergenceIgnoresSwitchSync(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, serial := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	name := "TF_ACC_VRF_SYNC_CREATE_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	previewPath, deployPath := fabricPath+"/vrfActions/preview", fabricPath+"/vrfActions/deploy"
	var active, rejectedScope atomic.Bool
	var previews, deploys, switchReads atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if !active.Load() {
			return false
		}
		endpoint := req.URL.EscapedPath()
		if req.Method == http.MethodGet && deploys.Load() > 0 {
			switch endpoint {
			case fabricPath + "/switches":
				switchReads.Add(1)
				writeVRFSyncInventory(w, map[string]string{serial: "outOfSync"})
				return true
			case fabricPath + "/switches/" + url.PathEscape(serial) + "/pendingConfig":
				switchReads.Add(1)
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"pendingConfigs": []string{"description unrelated fixture config"}})
				return true
			}
		}
		if req.Method != http.MethodPost || (endpoint != previewPath && endpoint != deployPath) {
			return false
		}
		names, switches, err := readVRFDeploymentScopeForTest(req)
		if err != nil || !slices.Equal(names, []string{name}) || !slices.Equal(switches, []string{serial}) {
			rejectedScope.Store(true)
			http.Error(w, "fixture received an unexpected VRF deployment scope", http.StatusBadRequest)
			return true
		}
		if endpoint == previewPath {
			previews.Add(1)
		} else {
			deploys.Add(1)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	config := vrfsConfigForStep(t, new(int), map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"},
		vrfsAttachmentModel(fabric, name, serial, true, "", false, true))
	check := func(_ *terraform.State) error {
		active.Store(false)
		if previews.Load() != 1 || deploys.Load() != 1 || rejectedScope.Load() {
			return fmt.Errorf("Create did not send one exact VRF preview and deploy")
		}
		if reads := switchReads.Load(); reads != 0 {
			return fmt.Errorf("Create made %d post-deployment switch verification reads", reads)
		}
		return nil
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, serial)
			if err := checkVRFsAbsent(client, fabric, name)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, name),
		Steps: []resource.TestStep{
			{Config: config, PreConfig: func() { active.Store(true) },
				Check: composeVRFsChecks([]resource.TestCheckFunc{check}, vrfsParityRowChecks(client, fabric, name, serial, serial, "", "deployed")...)},
			{Config: config, PlanOnly: true},
		},
	})
}

func TestAccVrfsResourceObsoleteSwitchSyncRetryMarkers(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, serial := vrfsLifecycleSetup(t)
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || cfg.ND.Switches[1] == serial {
		t.Skip("nd.switches must contain two distinct serials for independent VRF batch rejection")
	}
	failedSerial := cfg.ND.Switches[1]
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	withVNI, withoutVNI, failed := "TF_ACC_VRF_OLD_A_"+suffix, "TF_ACC_VRF_OLD_B_"+suffix, "TF_ACC_VRF_OLD_C_"+suffix
	names := []string{withVNI, withoutVNI, failed}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	previewPath, deployPath := fabricPath+"/vrfActions/preview", fabricPath+"/vrfActions/deploy"
	const (
		seeding = iota + 1
		retrying
	)
	var phase atomic.Int32
	legacyNames := []string{withVNI, withoutVNI}
	var rejectedDeploys, attempts, previews, deploys, switchReads, unexpectedWrites atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		endpoint := req.URL.EscapedPath()
		state := phase.Load()
		if state == 0 {
			return false
		}
		if req.Method == http.MethodPost && (endpoint == previewPath || endpoint == deployPath) {
			names, switches, err := readVRFDeploymentScopeForTest(req)
			if state == retrying {
				attempts.Add(1)
			}
			legacyScope := state == seeding && slices.Equal(names, legacyNames) && slices.Equal(switches, []string{serial})
			failedScope := slices.Equal(names, []string{failed}) && slices.Equal(switches, []string{failedSerial})
			if err != nil || !legacyScope && !failedScope {
				http.Error(w, "invalid deployment scope", http.StatusBadRequest)
				return true
			}
			if state == seeding && failedScope && endpoint == deployPath {
				rejectedDeploys.Add(1)
				http.Error(w, "seed real attachment recovery", http.StatusBadRequest)
				return true
			}
			if state == retrying {
				if endpoint == previewPath {
					previews.Add(1)
				} else {
					deploys.Add(1)
				}
			}
			return false
		}
		if state == retrying && req.Method == http.MethodGet {
			switch endpoint {
			case fabricPath + "/switches/" + url.PathEscape(serial) + "/pendingConfig":
				switchReads.Add(1)
				writeVRFsProxyJSON(w, http.StatusOK, map[string]any{"pendingConfigs": []string{"description unrelated fixture config"}})
				return true
			case fabricPath + "/switches":
				if deploys.Load() > 0 {
					switchReads.Add(1)
					writeVRFSyncInventory(w, map[string]string{serial: "outOfSync", failedSerial: "outOfSync"})
					return true
				}
			}
		}
		if state == retrying && strings.HasPrefix(endpoint, fabricPath+"/") && req.Method != http.MethodGet &&
			endpoint != fabricPath+"/vrfAttachments/query" {
			unexpectedWrites.Add(1)
		}
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	values := make(map[string]resource_vrfs.NDFCVrfsValue, len(names))
	for _, name := range legacyNames {
		values[name] = vrfsLifecycleValue("VRF deploy retry compatibility", serial, "", true)
	}
	values[failed] = vrfsLifecycleValue("VRF deploy retry compatibility", failedSerial, "", true)
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabric, false, values)
	config := vrfsConfigForStep(t, new(int), map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}, model)
	attachmentStatePath := func(name, switchID string) tfjsonpath.Path {
		return tfjsonpath.New("vrfs").AtMapKey(name).AtMapKey("attach_list").AtMapKey(switchID).AtMapKey("attach_state")
	}
	workDir := t.TempDir()
	var recordedVNI int64
	checkSeed := resource.ComposeTestCheckFunc(
		resource.ComposeTestCheckFunc(vrfsParityRowChecks(client, fabric, withVNI, serial, serial, "", "deployed")...),
		resource.ComposeTestCheckFunc(vrfsParityRowChecks(client, fabric, withoutVNI, serial, serial, "", "deployed")...),
		resource.ComposeTestCheckFunc(vrfsParityRowChecks(client, fabric, failed, failedSerial, failedSerial, "", "pending")...),
		func(_ *terraform.State) error {
			if rejectedDeploys.Load() != 1 {
				return fmt.Errorf("legacy retry fixture did not seed a genuine attachment retry")
			}
			row, err := readVRFDefinitionForTest(client, fabric, withVNI)
			if err != nil {
				return err
			}
			if row.VRFID == nil || row.FabricName != fabric || row.VRFName != withVNI {
				return fmt.Errorf("the deployed legacy marker fixture has no verified exact VNI")
			}
			recordedVNI = *row.VRFID
			return nil
		},
	)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, serial)
			requireVRFsSwitchReady(t, client, fabric, failedSerial)
		},
		WorkingDir:               workDir,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, names...),
		ErrorCheck: func(err error) error {
			phase.Store(0)
			return err
		},
		Steps: []resource.TestStep{
			{Config: config, PreConfig: func() { phase.Store(seeding) }, Check: checkSeed, ExpectNonEmptyPlan: true},
			{Config: config, PreConfig: func() {
				if err := seedLegacyVRFSwitchSyncRetryMarkers(workDir, withVNI, withoutVNI, failed, serial, failedSerial, recordedVNI); err != nil {
					t.Fatal(err)
				}
				phase.Store(retrying)
			}, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(vrfsAttachmentResourceName, plancheck.ResourceActionUpdate),
				plancheck.ExpectUnknownValue(vrfsAttachmentResourceName, attachmentStatePath(failed, failedSerial)),
				plancheck.ExpectKnownValue(vrfsAttachmentResourceName, attachmentStatePath(withVNI, serial), knownvalue.StringExact("deployed")),
				plancheck.ExpectKnownValue(vrfsAttachmentResourceName, attachmentStatePath(withoutVNI, serial), knownvalue.StringExact("deployed")),
			}}, Check: resource.ComposeTestCheckFunc(
				func(_ *terraform.State) error {
					phase.Store(0)
					if attempts.Load() != 2 || previews.Load() != 1 || deploys.Load() != 1 || switchReads.Load() != 0 || unexpectedWrites.Load() != 0 {
						return fmt.Errorf("legacy markers perturbed the real retry: requests=%d preview=%d deploy=%d switch reads=%d other writes=%d",
							attempts.Load(), previews.Load(), deploys.Load(), switchReads.Load(), unexpectedWrites.Load())
					}
					return nil
				},
				resource.ComposeTestCheckFunc(vrfsParityRowChecks(client, fabric, withVNI, serial, serial, "", "deployed")...),
				resource.ComposeTestCheckFunc(vrfsParityRowChecks(client, fabric, withoutVNI, serial, serial, "", "deployed")...),
				resource.ComposeTestCheckFunc(vrfsParityRowChecks(client, fabric, failed, failedSerial, failedSerial, "", "deployed")...),
			)},
			{Config: config, PlanOnly: true},
		},
	})
}

// Append both historical sync-only forms to the genuine retry persisted by
// Terraform. Change only this fixture resource's private state payload.
func seedLegacyVRFSwitchSyncRetryMarkers(workDir, withVNI, withoutVNI, failed, serial, failedSerial string, vni int64) error {
	paths, err := filepath.Glob(filepath.Join(workDir, "work*", "terraform.tfstate"))
	if err != nil || len(paths) != 1 {
		return fmt.Errorf("expected one isolated VRF acceptance state file, found %d", len(paths))
	}
	raw, err := os.ReadFile(paths[0])
	if err != nil {
		return fmt.Errorf("could not read isolated VRF acceptance state")
	}
	var snapshot map[string]json.RawMessage
	var resources []map[string]json.RawMessage
	if json.Unmarshal(raw, &snapshot) != nil || json.Unmarshal(snapshot["resources"], &resources) != nil || len(resources) != 1 ||
		string(resources[0]["type"]) != `"nd_vrfs"` || string(resources[0]["name"]) != `"attachment_crud"` {
		return fmt.Errorf("unexpected resource in isolated VRF acceptance state")
	}
	var instances []map[string]json.RawMessage
	if json.Unmarshal(resources[0]["instances"], &instances) != nil || len(instances) != 1 {
		return fmt.Errorf("expected one instance of the exact VRF fixture")
	}
	var private []byte
	var records map[string][]byte
	if json.Unmarshal(instances[0]["private"], &private) != nil || json.Unmarshal(private, &records) != nil {
		return fmt.Errorf("could not decode the private VRF fixture data")
	}
	const retryKey = "nd_vrfs_deploy_retry_pairs_v1"
	type retryPair struct {
		VRFName        string `json:"vrf_name"`
		SwitchID       string `json:"switch_id"`
		VRFID          *int64 `json:"vrf_id,omitempty"`
		SwitchSyncOnly bool   `json:"switch_sync_only,omitempty"`
	}
	var retry struct {
		Version int         `json:"version"`
		Pairs   []retryPair `json:"pairs"`
	}
	if json.Unmarshal(records[retryKey], &retry) != nil || retry.Version != 1 || len(retry.Pairs) != 1 || retry.Pairs[0].VRFName != failed ||
		retry.Pairs[0].SwitchID != failedSerial || retry.Pairs[0].SwitchSyncOnly {
		return fmt.Errorf("expected the exact stored genuine VRF attachment deploy retry")
	}
	retry.Pairs = append(retry.Pairs,
		retryPair{VRFName: withVNI, SwitchID: serial, VRFID: &vni, SwitchSyncOnly: true},
		retryPair{VRFName: withoutVNI, SwitchID: serial, SwitchSyncOnly: true},
	)
	setJSON := func(object map[string]json.RawMessage, key string, value any) error {
		encoded, err := json.Marshal(value)
		if err == nil {
			object[key] = encoded
		}
		return err
	}
	records[retryKey], err = json.Marshal(retry)
	if err != nil {
		return err
	}
	private, err = json.Marshal(records)
	if err != nil {
		return err
	}
	if err := setJSON(instances[0], "private", private); err != nil {
		return err
	}
	if err := setJSON(resources[0], "instances", instances); err != nil {
		return err
	}
	if err := setJSON(snapshot, "resources", resources); err != nil {
		return err
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	return os.WriteFile(paths[0], encoded, 0600)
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
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	definitionPath := createPath + "/" + url.PathEscape(vrfName)
	removePath := fabricPath + "/vrfActions/remove"
	queryPath := fabricPath + "/vrfAttachments/query"
	const baselineDescription = "TRM safety baseline"
	const noRPDescription = "TRM safety no-RP update"
	const monitor = "TF_ACC_VRF_REPLAY_MONITOR"
	descriptions := []string{baselineDescription, noRPDescription, noRPDescription, "TRM safety IPv4 disabled", "TRM safety both disabled"}
	const (
		trmProxyNormal int32 = iota
		trmProxyActiveRP
		trmProxyNoRP
		trmProxyOptionalFieldsOmitted
		trmProxyIPv6Only
		trmProxyDisabled
	)
	var proxyMode atomic.Int32
	var putRequests atomic.Int32
	var createAccepted atomic.Bool
	var fixtureVNI atomic.Int64
	var rejectMVPNWrites atomic.Bool
	var unexpectedMVPNWrites atomic.Int32
	var capturedPUT atomic.Value
	capturedPUT.Store([]byte{})
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if req.Method == http.MethodGet || !strings.HasPrefix(path, "/api/v1/manage/fabrics/") || req.Method == http.MethodPost && path == queryPath {
			return false
		}
		if rejectMVPNWrites.Load() {
			unexpectedMVPNWrites.Add(1)
			http.Error(w, "TRM safety fixture blocked a write for invalid MVPN intent", http.StatusBadRequest)
			return true
		}
		body, err := io.ReadAll(req.Body)
		var payload map[string]any
		if err != nil || json.Unmarshal(body, &payload) != nil {
			http.Error(w, "TRM safety fixture could not decode the write", http.StatusBadRequest)
			return true
		}
		valid := false
		switch {
		case req.Method == http.MethodPost && path == createPath && proxyMode.Load() == trmProxyNormal && !createAccepted.Load():
			definitions, _ := payload["vrfs"].([]any)
			if len(definitions) == 1 {
				definition, _ := definitions[0].(map[string]any)
				core, _ := definition["coreData"].(map[string]any)
				fabricData, _ := definition["fabricData"].(map[string]any)
				valid = definition["vrfName"] == vrfName && definition["fabricName"] == fabric && core["vrfDescription"] == baselineDescription && fabricData["trmData"] == nil
			}
		case req.Method == http.MethodPost && path == removePath && fixtureVNI.Load() > 0:
			names, _ := payload["vrfNames"].([]any)
			valid = slices.Equal(names, []any{vrfName})
		case req.Method == http.MethodPut && path == definitionPath:
			count := putRequests.Add(1)
			mode := proxyMode.Load()
			core, _ := payload["coreData"].(map[string]any)
			if count == mode && count >= 1 && int(count) < len(descriptions) && payload["vrfName"] == vrfName && payload["fabricName"] == fabric &&
				fixtureVNI.Load() > 0 && payload["vrfId"] == nil && core["vrfDescription"] == descriptions[count] {
				// Exercise active TRM transitions locally while keeping the real VRF at its baseline.
				capturedPUT.Store(append([]byte(nil), body...))
				proxyMode.Store(mode + 1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{}`))
				return true
			}
		}
		if !valid {
			http.Error(w, "TRM safety fixture rejected an unexpected write or scope", http.StatusBadRequest)
			return true
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		mode := proxyMode.Load()
		if resp.StatusCode == http.StatusMultiStatus && resp.Request.Method == http.MethodPost && resp.Request.URL.EscapedPath() == createPath {
			return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
				results, _ := envelope["results"].([]any)
				if len(results) == 1 {
					result, _ := results[0].(map[string]any)
					if result["vrfName"] == vrfName && result["status"] == "success" {
						createAccepted.Store(true)
					}
				}
				return nil
			})
		}
		if !createAccepted.Load() || resp.StatusCode != http.StatusOK ||
			resp.Request.Method != http.MethodGet || resp.Request.URL.EscapedPath() != definitionPath {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			core, _ := definition["coreData"].(map[string]any)
			id, hasID := definition["vrfId"].(float64)
			if definition["vrfName"] != vrfName || definition["fabricName"] != fabric || core["vrfDescription"] != baselineDescription || !hasID || id < 1 || id != float64(int64(id)) {
				return fmt.Errorf("TRM safety fixture received an unexpected base definition")
			}
			fixtureVNI.CompareAndSwap(0, int64(id))
			if fixtureVNI.Load() != int64(id) {
				return fmt.Errorf("TRM safety fixture received a different VRF ID")
			}
			if mode == trmProxyNormal {
				return nil
			}
			fabricData, _ := definition["fabricData"].(map[string]any)
			if fabricData == nil {
				fabricData = make(map[string]any)
				definition["fabricData"] = fabricData
			}
			core["vrfDescription"] = descriptions[mode-1]
			if mode != trmProxyActiveRP {
				fabricData["netflow"] = true
			}
			if mode == trmProxyNoRP {
				fabricData["netflowMonitor"] = monitor
			}
			if mode == trmProxyDisabled {
				delete(fabricData, "trmData")
				return nil
			}
			trmData := map[string]any{
				"loopbackNumber": 77, "l3VniMulticastGroup": "239.1.1.20", "mvpnInterAs": true,
				"mvpnRouteTargetImport": []string{"65000:771"}, "mvpnRouteTargetExport": []string{"65000:772"},
				"ipv6Trm": true,
			}
			switch mode {
			case trmProxyActiveRP:
				trmData["v6MulticastGroup"] = "ff3e::21"
				trmData["ipv4Trm"] = true
				trmData["v4RpAbsent"] = false
				trmData["v4RpExternal"] = true
				trmData["v4RpAddress"] = "192.0.2.20"
				trmData["v4MulticastGroup"] = "239.1.1.21"
				trmData["v6RpAbsent"] = false
				trmData["v6RpExternal"] = true
				trmData["v6RpAddress"] = "2001:db8::20"
			case trmProxyNoRP, trmProxyOptionalFieldsOmitted:
				trmData["ipv4Trm"] = true
				trmData["v4RpAbsent"] = true
				trmData["v4RpExternal"] = false
				trmData["v6RpAbsent"] = true
				if mode == trmProxyNoRP {
					trmData["v4MulticastGroup"] = "239.1.1.21"
				} else {
					delete(trmData, "loopbackNumber")
					delete(trmData, "mvpnInterAs")
					delete(trmData, "mvpnRouteTargetImport")
					delete(trmData, "mvpnRouteTargetExport")
				}
			case trmProxyIPv6Only:
				trmData["v6RpAbsent"] = true
				trmData["v6MulticastGroup"] = "ff3e::21"
			}
			fabricData["trmData"] = trmData
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	baseModel := vrfsDefinitionModel(fabric, map[string]string{vrfName: baselineDescription})
	invalidCreateModel := vrfsDefinitionModel(fabric, map[string]string{vrfName: baselineDescription})
	if !helper.UpdateVrf(&invalidCreateModel, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.TrmData.RouteTargetImportMvpn = []string{}
	}) {
		t.Fatal("failed to configure the inactive MVPN create model")
	}
	noRPModel := func(withOptionalFields bool) *resource_vrfs.NDFCVrfsModel {
		model := vrfsDefinitionModel(fabric, map[string]string{vrfName: noRPDescription})
		if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
			vrf.FabricData.Netflow = boolPtr(true)
			trm := &vrf.FabricData.TrmData
			trm.Trm = boolPtr(true)
			trm.NoRp = boolPtr(true)
			trm.Ipv6Trm = boolPtr(true)
			trm.Ipv6NoRp = boolPtr(true)
			trm.UnderlayMulticastAddress = "239.1.1.20"
			if withOptionalFields {
				vrf.FabricData.NetflowMonitor = monitor
				trm.OverlayMulticastGroups = "239.1.1.21"
				trm.RpLoopbackId = int64Ptr(77)
				trm.MvpnInterAs = boolPtr(true)
				trm.RouteTargetImportMvpn = []string{"65000:771"}
				trm.RouteTargetExportMvpn = []string{"65000:772"}
			}
		}) {
			t.Fatal("failed to configure the no-RP transition model")
		}
		return model
	}
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	invalidCreate := vrfsConfigForStep(t, &stepCount, configMap, invalidCreateModel)
	base := vrfsConfigForStep(t, &stepCount, configMap, baseModel)
	withOptionalFields := noRPModel(true)
	noRP := vrfsConfigForStep(t, &stepCount, configMap, withOptionalFields)
	withoutOptionalFields := vrfsConfigForStep(t, &stepCount, configMap, noRPModel(false))
	configureDisabled := func(description, ipv6Expression string, emptyMVPNExport bool) string {
		model := vrfsDefinitionModel(fabric, map[string]string{vrfName: description})
		if !helper.UpdateVrf(&model, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
			vrf.FabricData.Netflow = boolPtr(true)
			vrf.FabricData.TrmData.Trm = boolPtr(false)
			vrf.FabricData.TrmData.RpExternal = boolPtr(false)
			if ipv6Expression != "false" {
				vrf.FabricData.TrmData.Ipv6Trm = boolPtr(true)
				vrf.FabricData.TrmData.Ipv6NoRp = boolPtr(true)
				vrf.FabricData.TrmData.Ipv6OverlayMulticastGroup = "ff3e::21"
				vrf.FabricData.TrmData.UnderlayMulticastAddress = "239.1.1.20"
				vrf.FabricData.TrmData.RpLoopbackId = int64Ptr(77)
				vrf.FabricData.TrmData.MvpnInterAs = boolPtr(true)
				vrf.FabricData.TrmData.RouteTargetImportMvpn = []string{"65000:771"}
				vrf.FabricData.TrmData.RouteTargetExportMvpn = []string{"65000:772"}
			}
			if emptyMVPNExport {
				vrf.FabricData.TrmData.RouteTargetExportMvpn = []string{}
			}
		}) {
			t.Fatal("failed to configure the TRM disable transition model")
		}
		options := maps.Clone(configMap)
		if ipv6Expression != "" {
			options["VrfHostExpressionName"] = vrfName
			options["VrfHostExpressionField"] = "ipv6_trm"
			options["VrfHostExpressionValue"] = ipv6Expression
		}
		return vrfsConfigForStep(t, &stepCount, options, model)
	}
	ipv4Disabled := configureDisabled(descriptions[3], "", false)
	computedEnabled := configureDisabled(descriptions[3], "true", false)
	bothDisabled := configureDisabled(descriptions[4], "false", false)
	invalidDisabled := configureDisabled(descriptions[4], "false", true)
	expectMVPNError := regexp.MustCompile(vrfsWrappedDiagnosticPattern("`route_target_import_mvpn` and `route_target_export_mvpn` must be omitted when neither TRM family is enabled"))
	assertNoMVPNWrites := func(expectedPUTs int32) {
		rejectMVPNWrites.Store(false)
		if unexpectedMVPNWrites.Load() != 0 || putRequests.Load() != expectedPUTs {
			t.Fatalf("TRM safety fixture saw a write for rejected MVPN intent: blocked=%d PUTs=%d", unexpectedMVPNWrites.Load(), putRequests.Load())
		}
	}
	checkStillEnabled := func(_ *terraform.State) error {
		if putRequests.Load() != 3 {
			return fmt.Errorf("computed IPv6 true changed an already enabled definition")
		}
		return nil
	}
	checkTRMPayload := func(count int32, expected map[string]string, excluded ...string) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			if putRequests.Load() != count {
				return fmt.Errorf("expected %d intercepted TRM definition PUTs, got %d", count, putRequests.Load())
			}
			body, _ := capturedPUT.Load().([]byte)
			var request map[string]any
			if len(body) == 0 || json.Unmarshal(body, &request) != nil {
				return fmt.Errorf("captured TRM definition PUT was malformed")
			}
			fabricData, _ := request["fabricData"].(map[string]any)
			if count <= 2 {
				value, present := fabricData["netflowMonitor"]
				if fabricData["netflow"] != true || count == 1 && value != monitor || count == 2 && present {
					return fmt.Errorf("captured definition PUT did not apply the NetFlow monitor change with NetFlow enabled")
				}
			}
			raw, present := fabricData["trmData"]
			if expected == nil {
				if present {
					return fmt.Errorf("captured definition PUT retained trmData after disabling both families")
				}
				return nil
			}
			trmData, _ := raw.(map[string]any)
			for _, field := range excluded {
				if _, exists := trmData[field]; exists {
					return fmt.Errorf("captured TRM definition PUT retained stale field %s", field)
				}
			}
			for field, value := range expected {
				if fmt.Sprint(trmData[field]) != value {
					return fmt.Errorf("captured TRM definition PUT did not preserve %s", field)
				}
			}
			return nil
		}
	}
	checkDisabledState := func(both bool) []statecheck.StateCheck {
		vrf := tfjsonpath.New("vrfs").AtMapKey(vrfName)
		fields := map[string]knownvalue.Check{
			"trm": knownvalue.Bool(false), "rp_external": knownvalue.Bool(false),
			"no_rp": knownvalue.Null(), "rp_address": knownvalue.Null(), "overlay_multicast_groups": knownvalue.Null(),
			"ipv6_trm":   knownvalue.Bool(!both),
			"ipv6_no_rp": knownvalue.Bool(true), "ipv6_overlay_multicast_group": knownvalue.StringExact("ff3e::21"),
			"rp_loopback_id": knownvalue.Int64Exact(77), "underlay_multicast_address": knownvalue.StringExact("239.1.1.20"),
			"mvpn_inter_as":            knownvalue.Bool(true),
			"route_target_import_mvpn": knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("65000:771")}),
			"route_target_export_mvpn": knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("65000:772")}),
		}
		if both {
			for _, field := range []string{"ipv6_no_rp", "ipv6_overlay_multicast_group", "rp_loopback_id", "underlay_multicast_address", "mvpn_inter_as", "route_target_import_mvpn", "route_target_export_mvpn"} {
				fields[field] = knownvalue.Null()
			}
		}
		checks := make([]statecheck.StateCheck, 0, len(fields))
		for _, field := range slices.Sorted(maps.Keys(fields)) {
			checks = append(checks, statecheck.ExpectKnownValue(vrfsAcceptanceResourceName, vrf.AtMapKey(field), fields[field]))
		}
		return checks
	}
	computedIPv6Plan := func(fields ...string) resource.ConfigPlanChecks {
		vrf := tfjsonpath.New("vrfs").AtMapKey(vrfName)
		checks := []plancheck.PlanCheck{
			plancheck.ExpectUnknownValue("terraform_data.vrf_host_validation", tfjsonpath.New("output")),
			plancheck.ExpectUnknownValue(vrfsAcceptanceResourceName, vrf.AtMapKey("ipv6_trm")),
		}
		for _, field := range fields {
			checks = append(checks, plancheck.ExpectUnknownValue(vrfsAcceptanceResourceName, vrf.AtMapKey(field)))
		}
		return resource.ConfigPlanChecks{PreApply: checks}
	}

	omittedPlan, omittedState := vrfOmittedFieldChecks(vrfsAcceptanceResourceName, tfjsonpath.New("vrfs").AtMapKey(vrfName),
		"netflow_monitor", "overlay_multicast_groups", "rp_loopback_id", "mvpn_inter_as", "route_target_import_mvpn", "route_target_export_mvpn")

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			if err := checkVRFsAbsent(client, fabric, vrfName)(nil); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if !createAccepted.Load() {
					return
				}
				actual, err := readVRFDefinitionForTest(client, fabric, vrfName)
				if errors.Is(err, ndapi.ErrNotFound) {
					return
				}
				if err != nil || actual.FabricName != fabric || actual.VRFName != vrfName || actual.CoreData.Description != baselineDescription || actual.VRFID == nil ||
					(fixtureVNI.Load() != 0 && *actual.VRFID != fixtureVNI.Load()) {
					t.Errorf("cannot verify ownership of TRM safety fixture %q for cleanup: %v", vrfName, err)
					return
				}
				removeVRFDefinitionsForTest(t, client, fabric, vrfName)
			})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{PreConfig: func() { rejectMVPNWrites.Store(true) }, Config: invalidCreate, ExpectError: expectMVPNError},
			{
				PreConfig: func() {
					assertNoMVPNWrites(0)
					if err := checkVRFsAbsent(client, fabric, vrfName)(nil); err != nil {
						t.Fatal(err)
					}
				},
				Config: base,
				Check:  checkVRFDefinition(client, fabric, vrfName, baselineDescription),
			},
			{
				PreConfig: func() {
					proxyMode.Store(trmProxyActiveRP)
				},
				Config: noRP,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *withOptionalFields, path.Empty()),
					checkTRMPayload(1, map[string]string{
						"v4RpAbsent": "true", "v6RpAbsent": "true", "loopbackNumber": "77", "l3VniMulticastGroup": "239.1.1.20",
						"v4MulticastGroup": "239.1.1.21", "mvpnInterAs": "true",
						"mvpnRouteTargetImport": "[65000:771]", "mvpnRouteTargetExport": "[65000:772]",
					}, "v4RpAddress", "v4RpExternal", "v6RpAddress", "v6RpExternal", "v6MulticastGroup"),
				),
			},
			{Config: noRP, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: withoutOptionalFields,
				Check: checkTRMPayload(2, map[string]string{
					"ipv4Trm": "true", "v4RpAbsent": "true", "ipv6Trm": "true", "v6RpAbsent": "true", "l3VniMulticastGroup": "239.1.1.20",
				}, "v4MulticastGroup", "v6MulticastGroup", "loopbackNumber", "mvpnInterAs", "mvpnRouteTargetImport", "mvpnRouteTargetExport"),
				ConfigPlanChecks:  omittedPlan,
				ConfigStateChecks: omittedState,
			},
			{Config: withoutOptionalFields, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: ipv4Disabled,
				Check: checkTRMPayload(3, map[string]string{
					"ipv4Trm": "false", "v4RpExternal": "false", "ipv6Trm": "true", "v6RpAbsent": "true", "v6MulticastGroup": "ff3e::21",
					"loopbackNumber": "77", "l3VniMulticastGroup": "239.1.1.20", "mvpnInterAs": "true",
					"mvpnRouteTargetImport": "[65000:771]", "mvpnRouteTargetExport": "[65000:772]",
				}, "v4RpAbsent", "v4RpAddress", "v4MulticastGroup"),
				ConfigStateChecks: checkDisabledState(false),
			},
			{Config: ipv4Disabled, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config:            computedEnabled,
				ConfigPlanChecks:  computedIPv6Plan(),
				Check:             checkStillEnabled,
				ConfigStateChecks: checkDisabledState(false),
			},
			{
				PreConfig:        func() { rejectMVPNWrites.Store(true) },
				Config:           invalidDisabled,
				ConfigPlanChecks: computedIPv6Plan(),
				ExpectError:      expectMVPNError,
			},
			{
				PreConfig:         func() { assertNoMVPNWrites(3) },
				Config:            computedEnabled,
				Check:             checkStillEnabled,
				ConfigStateChecks: checkDisabledState(false),
			},
			{
				Config:            bothDisabled,
				ConfigPlanChecks:  computedIPv6Plan("ipv6_no_rp", "ipv6_overlay_multicast_group", "underlay_multicast_address"),
				Check:             checkTRMPayload(4, nil),
				ConfigStateChecks: checkDisabledState(true),
			},
			{
				PreConfig: func() { rejectMVPNWrites.Store(true) },
				Config:    invalidDisabled,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(vrfsAcceptanceResourceName, plancheck.ResourceActionUpdate),
				}},
				ExpectError: expectMVPNError,
			},
			{PreConfig: func() { assertNoMVPNWrites(4) }, Config: bothDisabled, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceAttachmentResponseSafety(t *testing.T) {
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	vrfName := "TF_ACC_VRF_ATTACH_SAFE_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := attachmentPath + "/query"
	createPath, removePath := fabricPath+"/vrfs", fabricPath+"/vrfActions/remove"
	previewPath, deployPath := fabricPath+"/vrfActions/preview", fabricPath+"/vrfActions/deploy"
	const description = "Attachment response safety fixture"
	const firstEdit, lastEdit = "! response metadata update", "! reconcile response safety"
	const (
		attachmentProxyNormal int32 = iota
		attachmentProxyPeerMetadata
		attachmentProxyUnclassifiedPeer
		attachmentProxyDetachedUnknown
		attachmentProxyReconcilePeer
		attachmentProxyReconcileDetached
	)
	var proxyMode, blockedWrites, reconcileQueries, recoveryWrites atomic.Int32
	var createAccepted, allowCleanup, recovering, reconcileFaultReturned atomic.Bool
	var fixtureVNI atomic.Int64
	var capturedAttachmentWrite atomic.Value
	capturedAttachmentWrite.Store([]byte{})
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		mode := proxyMode.Load()
		path := req.URL.EscapedPath()
		if req.Method == http.MethodGet || !strings.HasPrefix(path, "/api/v1/manage/fabrics/") || path == queryPath && req.Method == http.MethodPost {
			return false
		}
		body, err := io.ReadAll(req.Body)
		var scope struct {
			VRFs        []vrfsDefinitionResponse     `json:"vrfs"`
			Attachments []vrfsAttachmentResponseItem `json:"attachments"`
			VRFNames    []string                     `json:"vrfNames"`
			SwitchIDs   []string                     `json:"switchIds"`
		}
		valid := mode <= attachmentProxyPeerMetadata && req.Method == http.MethodPost && err == nil && json.Unmarshal(body, &scope) == nil
		if valid {
			switch path {
			case createPath:
				valid = !createAccepted.Load() && len(scope.VRFs) == 1 && scope.VRFs[0].VRFName == vrfName &&
					scope.VRFs[0].FabricName == fabric && scope.VRFs[0].CoreData.Description == description
			case attachmentPath:
				wantAttached := !allowCleanup.Load()
				valid = createAccepted.Load() && len(scope.Attachments) == 1 && scope.Attachments[0].VRFName == vrfName &&
					scope.Attachments[0].SwitchID == switchID && scope.Attachments[0].Attach != nil && *scope.Attachments[0].Attach == wantAttached
				if valid && mode == attachmentProxyPeerMetadata {
					capturedAttachmentWrite.Store(append([]byte(nil), body...))
				}
				if valid && recovering.Load() && *scope.Attachments[0].Attach {
					recoveryWrites.Add(1)
				}
			case removePath, previewPath, deployPath:
				valid = allowCleanup.Load() && fixtureVNI.Load() > 0 && slices.Equal(scope.VRFNames, []string{vrfName})
				if path == removePath {
					valid = valid && len(scope.SwitchIDs) == 0
				} else {
					valid = valid && slices.Equal(scope.SwitchIDs, []string{switchID})
				}
			default:
				valid = false
			}
		}
		if !valid {
			blockedWrites.Add(1)
			http.Error(w, "attachment response fixture blocked an unexpected write or scope", http.StatusBadRequest)
			return true
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		mode := proxyMode.Load()
		if resp.Request.Method == http.MethodPost && resp.Request.URL.EscapedPath() == createPath && resp.StatusCode == http.StatusMultiStatus {
			return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
				results, _ := envelope["results"].([]any)
				if len(results) == 1 {
					result, _ := results[0].(map[string]any)
					if result["vrfName"] == vrfName && result["status"] == "success" {
						if id, ok := result["vrfId"].(float64); ok && id > 0 && id == float64(int64(id)) {
							fixtureVNI.CompareAndSwap(0, int64(id))
						}
						createAccepted.Store(true)
					}
				}
				return nil
			})
		}
		if mode == attachmentProxyNormal || resp.StatusCode != http.StatusOK ||
			resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != queryPath {
			return nil
		}
		late := mode == attachmentProxyReconcilePeer || mode == attachmentProxyReconcileDetached
		// After planning, Update queries genuine rows during preflight and again
		// while preparing the attachment writes. Inject only in the latter read.
		if late && reconcileQueries.Add(1) != 2 {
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
				case attachmentProxyUnclassifiedPeer, attachmentProxyReconcilePeer, attachmentProxyReconcileDetached:
					unmatched := map[string]any{
						"vrfName": vrfName, "switchId": "TF_ACC_UNCLASSIFIED_SWITCH", "status": "pending",
						"instanceValues": map[string]any{},
						"attach":         mode != attachmentProxyReconcileDetached,
					}
					if mode != attachmentProxyReconcileDetached {
						unmatched["peerSwitchId"] = switchID
					}
					rows = append(rows, unmatched)
					envelope["attachments"] = rows
					for _, metadataKey := range []string{"meta", "metadata"} {
						metadata, _ := envelope[metadataKey].(map[string]any)
						counts, _ := metadata["counts"].(map[string]any)
						if counts != nil {
							counts["total"] = len(rows)
							counts["remaining"] = 0
						}
					}
					if late {
						reconcileFaultReturned.Store(true)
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

	build := func(freeform string) *resource_vrfs.NDFCVrfsModel {
		var model *resource_vrfs.NDFCVrfsModel
		helper.GenerateVrfsObject(&model, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
			vrfName: vrfsLifecycleValue(description, switchID, freeform, false),
		})
		return model
	}
	model, updatedModel, retryModel := build(""), build(firstEdit), build(lastEdit)
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	config := vrfsConfigForStep(t, &stepCount, configMap, model)
	updatedConfig := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	retryConfig := vrfsConfigForStep(t, &stepCount, configMap, retryModel)
	checkFixture := func(_ *terraform.State) error {
		actual, err := readVRFDefinitionForTest(client, fabric, vrfName)
		if err != nil {
			return err
		}
		if !createAccepted.Load() || actual.FabricName != fabric || actual.VRFName != vrfName || actual.CoreData.Description != description ||
			actual.VRFID == nil || *actual.VRFID < 1 {
			return fmt.Errorf("attachment response fixture could not verify ownership of %q", vrfName)
		}
		fixtureVNI.CompareAndSwap(0, *actual.VRFID)
		if fixtureVNI.Load() != *actual.VRFID {
			return fmt.Errorf("attachment response fixture observed a different VNI for %q", vrfName)
		}
		return nil
	}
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
	armReconcileFault := func(mode int32) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(vrfsAttachmentResourceName, plancheck.ResourceActionUpdate),
			vrfsPlanCheckFunc(func() {
				reconcileQueries.Store(0)
				reconcileFaultReturned.Store(false)
				proxyMode.Store(mode)
			}),
		}}
	}
	checkRejectedReconcile := func() {
		proxyMode.Store(attachmentProxyNormal)
		if !reconcileFaultReturned.Load() || reconcileQueries.Load() < 2 || blockedWrites.Load() != 0 {
			t.Fatalf("expected a rejected second attachment query and zero writes, got query reads=%d fault=%t blocked=%d",
				reconcileQueries.Load(), reconcileFaultReturned.Load(), blockedWrites.Load())
		}
		if err := checkVRFAttachment(client, fabric, vrfName, switchID, true, firstEdit, "pending")(nil); err != nil {
			t.Fatal(err)
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
			if err := checkVRFsAbsent(client, fabric, vrfName)(nil); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if !createAccepted.Load() {
					return
				}
				if err := checkFixture(nil); err != nil {
					if !errors.Is(err, ndapi.ErrNotFound) {
						t.Errorf("cannot verify ownership of attachment response fixture %q for cleanup: %v", vrfName, err)
					}
					return
				}
				cleanupVRFTestFixtures(t, client, fabric, []string{vrfName}, []string{switchID})
			})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *model, path.Empty()),
					checkFixture,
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
					checkVRFAttachment(client, fabric, vrfName, switchID, true, firstEdit, "pending"),
				),
			},
			{
				PreConfig:   func() { proxyMode.Store(attachmentProxyUnclassifiedPeer) },
				Config:      updatedConfig,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`unclassified peer row`),
			},
			{
				PreConfig: func() {
					if count := blockedWrites.Load(); count != 0 {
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
			{
				Config:           retryConfig,
				ConfigPlanChecks: armReconcileFault(attachmentProxyReconcilePeer),
				ExpectError:      regexp.MustCompile(vrfsWrappedDiagnosticPattern("unclassified peer row")),
			},
			{
				PreConfig:        checkRejectedReconcile,
				Config:           retryConfig,
				ConfigPlanChecks: armReconcileFault(attachmentProxyReconcileDetached),
				ExpectError:      regexp.MustCompile(vrfsWrappedDiagnosticPattern(`is detached with unfinished status "pending"`)),
			},
			{
				PreConfig: func() {
					checkRejectedReconcile()
					recovering.Store(true)
				},
				Config: retryConfig,
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAttachmentResourceName, *retryModel, path.Empty()),
					checkVRFAttachment(client, fabric, vrfName, switchID, true, lastEdit, "pending"),
					func(_ *terraform.State) error {
						if recoveryWrites.Load() != 1 || blockedWrites.Load() != 0 {
							return fmt.Errorf("expected one canonical attachment write on retry and no unexpected writes")
						}
						return nil
					},
				),
			},
			{PreConfig: func() { allowCleanup.Store(true) }, Config: retryConfig, PlanOnly: true},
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
	secretSentinels := []string{secret, remoteSecret, siblingRemoteSecret, sparseSecret, rotatedSecret, timeoutSecret}
	registerVRFSecretLogScan(t, diagnosticLogPath, secretSentinels...)
	t.Cleanup(func() {
		logData, err := os.ReadFile(diagnosticLogPath)
		if err != nil || len(logData) == 0 {
			t.Errorf("BGP credential diagnostic log was not captured: %v", err)
		}
	})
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
		credentialMutationBothAbsentFromRefresh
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
	var omittedPUTValidated atomic.Bool
	var omittedPostPUTInjected atomic.Bool
	var failOmittedReadback atomic.Bool
	var replacementPUTValidated atomic.Bool
	var replacementPlanReads atomic.Int32
	var expectConcealmentError atomic.Bool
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
		if req.Method == http.MethodPut && strings.HasPrefix(req.URL.EscapedPath(), "/api/v1/manage/fabrics/") &&
			req.URL.EscapedPath() != definitionPath {
			writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]any{"message": "fixture blocked a PUT outside the target definition"})
			return true
		}
		if req.Method == http.MethodPut && req.URL.EscapedPath() == definitionPath {
			putRequests.Add(1)
			omittedMutation := mode == credentialMutationBothAbsentFromRefresh || mode == credentialMutationBothAbsent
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
			if mode == credentialMutationAuthoritativeBaseline || mode == credentialMutationSparsePassword || mode == credentialMutationExplicitReplacement ||
				mode == credentialMutationRequestTimeout || omittedMutation {
				body, err := io.ReadAll(req.Body)
				if err != nil {
					if mode == credentialMutationAuthoritativeBaseline || mode == credentialMutationExplicitReplacement || omittedMutation {
						writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]any{"message": "fixture could not verify credential PUT"})
						return true
					}
					return false
				}
				req.Body = io.NopCloser(bytes.NewReader(body))
				req.ContentLength = int64(len(body))
				var payload struct {
					VRFName    string                     `json:"vrfName"`
					FabricName string                     `json:"fabricName"`
					FabricData map[string]json.RawMessage `json:"fabricData"`
				}
				decoded := json.Unmarshal(body, &payload) == nil
				wirePassword, hasPassword := payload.FabricData["bgpPassword"]
				wireType, hasType := payload.FabricData["bgpPasswordKeyType"]
				if mode == credentialMutationAuthoritativeBaseline {
					if !decoded || payload.VRFName != vrfName || payload.FabricName != fabric || hasPassword || hasType {
						writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]any{"message": "fixture blocked a PUT that replayed a readback credential"})
						return true
					}
					authoritativePayloadMatched.Store(true)
					return false
				}
				if omittedMutation {
					if !decoded || payload.VRFName != vrfName || payload.FabricName != fabric || hasPassword || hasType ||
						!omittedPUTValidated.CompareAndSwap(false, true) {
						writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]any{"message": "fixture blocked a PUT that failed to omit both credentials"})
						return true
					}
					return false
				}
				var password, passwordType string
				pairDecoded := decoded && json.Unmarshal(wirePassword, &password) == nil && json.Unmarshal(wireType, &passwordType) == nil
				if mode == credentialMutationExplicitReplacement &&
					(!pairDecoded || payload.VRFName != vrfName || payload.FabricName != fabric ||
						password != rotatedSecret || passwordType != "type6" ||
						!replacementPUTValidated.CompareAndSwap(false, true)) {
					writeVRFsProxyJSON(w, http.StatusBadRequest, map[string]any{"message": "fixture blocked an invalid credential replacement PUT"})
					return true
				}
				if pairDecoded {
					switch mode {
					case credentialMutationSparsePassword:
						sparsePayloadMatched.Store(password == sparseSecret && passwordType == "type6")
					case credentialMutationRequestTimeout:
						timeoutPayloadMatched.Store(password == timeoutSecret && passwordType == "type6")
					}
				}
			}
			if mode == credentialReadConcealedSameType || mode == credentialReadChangedType || mode == credentialReadBothAbsent {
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
		replacementApplyRead := false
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
		case credentialMutationChangedType, credentialMutationBothAbsent:
			// PreApply excludes ordinary Refresh. Seeing both query payloads then
			// distinguishes this final mutation re-read from Update's preflight scan.
			if mutationReadArmed.CompareAndSwap(true, false) {
				mutationApplyPhase.Store(false)
				mutationInjectionRequired.Store(false)
				injectedMutationReads.Add(1)
			} else if mode != credentialMutationBothAbsent || !omittedPUTValidated.Load() || !omittedPostPUTInjected.CompareAndSwap(false, true) {
				return nil
			} else if failOmittedReadback.Swap(false) {
				replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"injected post-update readback failure"}`))
				return nil
			}
		case credentialMutationBothAbsentFromRefresh:
			if omittedPUTValidated.Load() {
				omittedPostPUTInjected.Store(true)
			}
		case credentialMutationExplicitReplacement:
			if replacementPUTValidated.Load() {
				return nil
			}
			replacementApplyRead = mutationApplyPhase.Load()
			if !replacementApplyRead {
				replacementPlanReads.Add(1)
			} else if mutationReadArmed.CompareAndSwap(true, false) {
				mutationApplyPhase.Store(false)
				mutationInjectionRequired.Store(false)
				injectedMutationReads.Add(1)
			}
		}
		return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			fabricData, _ := definition["fabricData"].(map[string]any)
			if fabricData == nil {
				fabricData = make(map[string]any)
				definition["fabricData"] = fabricData
			}
			switch mode {
			case credentialMutationAuthoritativeBaseline:
				if authoritativePrePUTInjected.Load() && !authoritativePostPUTInjected.Load() {
					fabricData["bgpPassword"] = remoteSecret
					fabricData["bgpPasswordKeyType"] = "type6"
				} else {
					delete(fabricData, "bgpPassword")
					delete(fabricData, "bgpPasswordKeyType")
				}
			case credentialReadConcealedSameType:
				fabricData["bgpPassword"] = ""
				fabricData["bgpPasswordKeyType"] = "type6"
			case credentialReadChangedType, credentialMutationChangedType:
				fabricData["bgpPassword"] = ""
				fabricData["bgpPasswordKeyType"] = "type7"
			case credentialReadBothAbsent, credentialMutationBothAbsentFromRefresh:
				delete(fabricData, "bgpPassword")
				delete(fabricData, "bgpPasswordKeyType")
			case credentialMutationBothAbsent:
				// ND can return empty credential members. The replacement
				// request must omit both unconfigured credential fields.
				fabricData["bgpPassword"] = ""
				fabricData["bgpPasswordKeyType"] = nil
			case credentialMutationExplicitReplacement:
				if replacementApplyRead {
					delete(fabricData, "bgpPassword")
					delete(fabricData, "bgpPasswordKeyType")
				} else {
					fabricData["bgpPassword"] = ""
					fabricData["bgpPasswordKeyType"] = "type7"
				}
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
	completeModel := vrfsDefinitionModel(fabric, withSibling("BGP configured credential change"))
	if !helper.UpdateVrf(&completeModel, vrfName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.FabricData.BgpPassword = sparseSecret
		vrf.FabricData.BgpPasswordType = "type6"
	}) {
		t.Fatal("failed to configure the complete BGP credential model")
	}
	completeConfig := vrfsConfigForStep(t, &stepCount, configMap, completeModel)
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
	if strings.Contains(completeConfig, sparseSecret) {
		t.Fatal("BGP complete credential configuration rendered the password instead of the sensitive variable")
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
			if expectConcealmentError.Load() {
				t.Fatalf("%s did not return the required concealment diagnostic", precedingScenario)
			}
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
			omittedPUTValidated.Store(false)
			omittedPostPUTInjected.Store(false)
			authoritativePrePUTInjected.Store(false)
			authoritativePostPUTPending.Store(false)
			authoritativePostPUTInjected.Store(false)
			proxyMode.Store(mode)
		}
	}
	changedTypeError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q BGP password key type changed while Nexus Dashboard concealed the password; configure both `bgp_password` and `bgp_password_type` to reconcile the credential",
		vrfName,
	)))
	incompleteCredentialError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q: `bgp_password` and `bgp_password_type` must form a complete effective pair",
		vrfName,
	)))
	updateTimeoutError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q update request failed: HTTP Request failed: StatusCode 408",
		vrfName,
	)))
	omittedReadbackError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q read failed: HTTP Request failed: StatusCode 503",
		vrfName,
	)))
	concealedCredentialError := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf(
		"VRF %q has a concealed BGP credential that cannot be preserved from fresh controller state; configure both `bgp_password` and `bgp_password_type` before changing its definition",
		vrfName,
	)))
	concealedRefreshState := resource.ComposeTestCheckFunc(
		resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".bgp_password"),
		resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".bgp_password_type"),
		resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vrf_description", "BGP credential read safety"),
		checkVRFBGPCredentialState(siblingName, secret),
	)
	omittedCredentialState := resource.ComposeTestCheckFunc(
		resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".bgp_password"),
		resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".bgp_password_type"),
		resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vrf_description", "BGP credential mutation safety"),
	)
	omittedUpdateState := resource.ComposeTestCheckFunc(
		omittedCredentialState,
		func(_ *terraform.State) error {
			if !omittedPUTValidated.Load() || !omittedPostPUTInjected.Load() {
				return errors.New("credential omission update did not send the required PUT and use fresh readback")
			}
			return nil
		},
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, vrfName, siblingName),
		ErrorCheck: func(err error) error {
			if !expectConcealmentError.Load() {
				return err
			}
			for _, sentinel := range secretSentinels {
				if strings.Contains(err.Error(), sentinel) {
					return fmt.Errorf("Terraform exposed a BGP credential in a concealment diagnostic")
				}
			}
			if !concealedCredentialError.MatchString(err.Error()) {
				return err
			}
			expectConcealmentError.Store(false)
			return nil
		},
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
				PreConfig:    setProxyMode(credentialReadConcealedSameType, "baseline", 0, 0),
				RefreshState: true,
				Check:        checkVRFBGPCredentialState(vrfName, secret),
			},
			{
				PreConfig:   setProxyMode(credentialReadConcealedSameType, "same-type concealment refresh", 0, 0),
				Config:      omittedConfig,
				ExpectError: concealedCredentialError,
			},
			{
				PreConfig:          setProxyMode(credentialReadChangedType, "same-type concealment with omitted configuration", 0, 0),
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				Check:              concealedRefreshState,
			},
			{
				PreConfig: func() {
					setProxyMode(credentialReadChangedType, "key-type drift refresh", 0, 0)()
					expectConcealmentError.Store(true)
				},
				Config: omittedConfig,
			},
			{
				PreConfig: setProxyMode(credentialReadNormal, "key-type drift omitted update", 0, 0),
				Config:    config,
				Check:     checkVRFBGPCredentialState(vrfName, secret),
			},
			{
				PreConfig:          setProxyMode(credentialReadBothAbsent, "credential key-type recovery", 0, 0),
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				Check:              concealedRefreshState,
			},
			{
				PreConfig: setProxyMode(credentialMutationBothAbsentFromRefresh, "both-absent credential refresh", 0, 0),
				Config:    omittedConfig,
				Check:     omittedUpdateState,
			},
			{
				PreConfig: func() {
					setProxyMode(credentialReadBothAbsent, "both-absent omitted update", 1, 0)()
					t.Setenv("TF_VAR_vrf_bgp_password", sparseSecret)
				},
				Config:      sparseConfig,
				ExpectError: incompleteCredentialError,
			},
			{
				PreConfig: func() {
					setProxyMode(credentialReadNormal, "both-absent sparse update", 0, 0)()
					t.Setenv("TF_VAR_vrf_bgp_password", secret)
				},
				Config: config,
				Check:  checkVRFBGPCredentialState(vrfName, secret),
			},
			{
				PreConfig: func() {
					authoritativePayloadMatched.Store(false)
					setProxyMode(credentialMutationAuthoritativeBaseline, "both-absent credential recovery", 1, 0)()
				},
				Config: authoritativeConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{armMutationRead},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vrf_description", "BGP authoritative preflight credential"),
					func(_ *terraform.State) error {
						if !authoritativePayloadMatched.Load() {
							return errors.New("definition PUT did not omit the readback-only BGP credential")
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
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".bgp_password"),
					resource.TestCheckNoResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".bgp_password_type"),
					checkVRFBGPCredentialState(siblingName, siblingRemoteSecret),
					checkVRFDefinition(client, fabric, vrfName, "BGP authoritative preflight credential"),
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
				Config: completeConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+vrfName+".vrf_description", "BGP configured credential change"),
					func(_ *terraform.State) error {
						if !sparsePayloadMatched.Load() {
							return errors.New("definition PUT did not send the complete configured BGP credential pair")
						}
						return nil
					},
					checkVRFBGPCredentialState(vrfName, sparseSecret),
					checkVRFBGPCredential(client, fabric, vrfName, sparseSecret),
				),
			},
			{
				PreConfig:          setProxyMode(credentialReadNormal, "complete credential update", 1, 0),
				Config:             completeConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				PreConfig: setProxyMode(credentialMutationChangedType, "complete credential stable plan", 0, 0),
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
				Check: omittedUpdateState,
			},
			{
				PreConfig: func() {
					setProxyMode(credentialMutationExplicitReplacement, "mutation-time both-absent credential", 1, 1)()
					replacementPUTValidated.Store(false)
					replacementPlanReads.Store(0)
					t.Setenv("TF_VAR_vrf_bgp_password", rotatedSecret)
				},
				Config: replacementConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{armMutationRead},
				},
				Check: composeVRFsChecks(
					VrfsModelHelperStateCheck(vrfsAcceptanceResourceName, *replacementModel, path.Empty()),
					func(_ *terraform.State) error {
						if !replacementPUTValidated.Load() || replacementPlanReads.Load() == 0 {
							return fmt.Errorf("credential replacement did not use concealment from the first plan read and the exact replacement PUT")
						}
						return nil
					},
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
					setProxyMode(credentialMutationBothAbsent, "explicit replacement stable plan", 0, 0)()
					failOmittedReadback.Store(true)
				},
				Config: omittedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{armMutationRead},
				},
				ExpectError: omittedReadbackError,
			},
			{
				PreConfig: func() {
					if !omittedPUTValidated.Load() || !omittedPostPUTInjected.Load() || failOmittedReadback.Load() {
						t.Fatal("fixture did not inject readback failure after the credential omission PUT")
					}
					// A matching visible type would restore the old password if the
					// failed Update had retained that pair in Terraform state.
					setProxyMode(credentialReadConcealedSameType, "post-omission readback failure", 1, 1)()
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				Check:              omittedCredentialState,
			},
			{
				PreConfig: func() {
					timeoutPayloadMatched.Store(false)
					setProxyMode(credentialMutationRequestTimeout, "post-omission credential recovery", 0, 0)()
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
				PreConfig:   setProxyMode(credentialReadBothAbsent, "persisted request-timeout marker with visible type", 0, 0),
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
				ImportStateCheck:   checkVRFsImportState(fabric, nil, vrfName),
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

func TestAccVrfsResourceUpdateCollectionRejectionOwnership(t *testing.T) {
	testAccVrfsResourceUpdateCollectionRejectionOwnership(t, false)
}

func TestAccVrfsResourceUpdateCollectionRetryRejectionOwnership(t *testing.T) {
	testAccVrfsResourceUpdateCollectionRejectionOwnership(t, true)
}

func testAccVrfsResourceUpdateCollectionRejectionOwnership(t *testing.T, loseFirstResponse bool) {
	t.Helper()
	expectedPosts := 1
	if loseFirstResponse {
		expectedPosts = 2
	}
	t.Setenv("ND_MAX_RETRIES", strconv.Itoa(expectedPosts-1))
	cfg, client, _ := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	owned := "TF_ACC_VRF_REJECT_A_" + suffix
	competing := "TF_ACC_VRF_REJECT_B_" + suffix
	added := "TF_ACC_VRF_REJECT_C_" + suffix
	const ownedDescription = "Prior Terraform VRF"
	const competingDescription = "VRF owned outside Terraform"
	requested := []string{competing}
	competingConfigDescription := competingDescription
	if !loseFirstResponse {
		requested = append(requested, added)
		competingConfigDescription = "Terraform addition collides with the fixture"
	}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	competingPath, addedPath := createPath+"/"+url.PathEscape(competing), createPath+"/"+url.PathEscape(added)
	attachmentQueryPath := fabricPath + "/vrfAttachments/query"
	const (
		rejectionPhase int32 = iota + 1
		collisionPhase
	)
	var phase atomic.Int32
	var hidden, rejected, upstreamAccepted atomic.Bool
	var recoveryReads, collisionReads, unexpectedWrites, collectionPosts atomic.Int32
	var upstreamID atomic.Int64
	readAcceptedID := func(body []byte) (*int64, error) {
		var outcome struct {
			Results []struct {
				Name   string `json:"vrfName"`
				Status string `json:"status"`
				ID     *int64 `json:"vrfId"`
			} `json:"results"`
		}
		if err := json.Unmarshal(body, &outcome); err != nil || len(outcome.Results) != 1 ||
			outcome.Results[0].Name != competing || outcome.Results[0].Status != "success" {
			return nil, fmt.Errorf("controller did not confirm creation of the exact competing fixture")
		}
		return outcome.Results[0].ID, nil
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		current := phase.Load()
		if current == 0 {
			return false
		}
		path := req.URL.EscapedPath()
		if req.Method == http.MethodGet && (path == competingPath || path == addedPath) {
			if current == rejectionPhase && collectionPosts.Load() != 0 {
				recoveryReads.Add(1)
			}
			if !loseFirstResponse && path == competingPath && current == rejectionPhase && !rejected.Load() && hidden.CompareAndSwap(false, true) {
				http.Error(w, "fixture hides the competing name from preflight", http.StatusNotFound)
				return true
			}
			if path == competingPath && current == collisionPhase {
				collisionReads.Add(1)
			}
		}
		if req.Method == http.MethodPost && path == createPath && current == rejectionPhase {
			attempt := collectionPosts.Add(1)
			var body struct {
				VRFs []struct {
					Name string `json:"vrfName"`
				} `json:"vrfs"`
			}
			payload, err := io.ReadAll(req.Body)
			names := make([]string, 0, len(requested))
			if err == nil && json.Unmarshal(payload, &body) == nil {
				for _, vrf := range body.VRFs {
					names = append(names, vrf.Name)
				}
			}
			if !slices.Equal(names, requested) || attempt > int32(expectedPosts) || !loseFirstResponse && !hidden.Load() {
				unexpectedWrites.Add(1)
				http.Error(w, "fixture rejected unexpected collection payload", http.StatusInternalServerError)
				return true
			}
			if loseFirstResponse && attempt == 1 {
				req.Body = io.NopCloser(bytes.NewReader(payload))
				req.ContentLength = int64(len(payload))
				return false
			}
			rejected.Store(true)
			http.Error(w, "fixture rejects the whole collection", http.StatusBadRequest)
			return true
		}
		if strings.HasPrefix(path, fabricPath+"/") && (req.Method == http.MethodPut || req.Method == http.MethodDelete ||
			req.Method == http.MethodPost && path != attachmentQueryPath) {
			unexpectedWrites.Add(1)
			http.Error(w, "fixture blocked an unexpected write during collection rejection recovery", http.StatusBadRequest)
			return true
		}
		return false
	}, func(resp *http.Response) error {
		if !loseFirstResponse || phase.Load() != rejectionPhase || resp.Request.Method != http.MethodPost ||
			resp.Request.URL.EscapedPath() != createPath {
			return nil
		}
		if resp.StatusCode != http.StatusMultiStatus {
			return fmt.Errorf("first collection POST did not receive the upstream multi-status response")
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		id, err := readAcceptedID(body)
		if err != nil {
			return err
		}
		if id != nil {
			upstreamID.Store(*id)
		}
		upstreamAccepted.Store(true)
		replaceVRFsProxyResponse(resp, http.StatusServiceUnavailable, []byte(`{"message":"injected outage after accepted collection create"}`))
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	var ownedID, competingID int64
	readFixtureID := func(name, description string) (int64, error) {
		actual, err := readVRFDefinitionForTest(client, fabric, name)
		if err != nil {
			return 0, err
		}
		if actual.VRFName != name || actual.FabricName != fabric || actual.VRFID == nil ||
			*actual.VRFID < 1 || actual.CoreData.Description != description {
			return 0, fmt.Errorf("collection rejection fixture %q returned an unexpected identity or description", name)
		}
		return *actual.VRFID, nil
	}
	readLostFixtureID := func() (int64, error) {
		id, err := readFixtureID(competing, competingDescription)
		if expected := upstreamID.Load(); err == nil && expected != 0 && id != expected {
			return 0, fmt.Errorf("competing fixture did not match the VNI in the upstream acknowledgement")
		}
		return id, err
	}
	t.Cleanup(func() {
		if competingID == 0 && upstreamAccepted.Load() {
			id, err := readLostFixtureID()
			if err != nil && !errors.Is(err, ndapi.ErrNotFound) {
				t.Error(err)
			}
			competingID = id
		}
		for _, fixture := range []struct {
			name, description string
			id                int64
		}{{owned, ownedDescription, ownedID}, {competing, competingDescription, competingID}} {
			if fixture.id == 0 {
				continue
			}
			actualID, err := readFixtureID(fixture.name, fixture.description)
			if errors.Is(err, ndapi.ErrNotFound) {
				continue
			}
			if err != nil || actualID != fixture.id {
				t.Errorf("cannot verify ownership for cleanup of VRF %q: id=%d, expected=%d, error=%v", fixture.name, actualID, fixture.id, err)
				continue
			}
			removeVRFDefinitionsForTest(t, client, fabric, fixture.name)
		}
	})

	checkCompeting := func(_ *terraform.State) error {
		actualID, err := readFixtureID(competing, competingDescription)
		if err != nil {
			return err
		}
		if actualID != competingID {
			return fmt.Errorf("collection rejection changed the competing VRF")
		}
		return nil
	}
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	initial := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{owned: ownedDescription}))
	definitions := map[string]string{owned: ownedDescription, competing: competingConfigDescription}
	if !loseFirstResponse {
		definitions[added] = "Another addition in the rejected collection"
	}
	updated := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, definitions))
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			if err := checkVRFsAbsent(client, fabric, owned, competing, added)(nil); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			checkVRFsAbsent(client, fabric, owned, added),
			checkCompeting,
		),
		Steps: []resource.TestStep{
			{
				Config: initial,
				Check: func(_ *terraform.State) error {
					id, err := readFixtureID(owned, ownedDescription)
					ownedID = id
					return err
				},
			},
			{
				PreConfig: func() {
					if err := checkVRFsAbsent(client, fabric, competing, added)(nil); err != nil {
						t.Fatal(err)
					}
					if loseFirstResponse {
						phase.Store(rejectionPhase)
						return
					}
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
					fabricAPI.FabricName = url.PathEscape(fabric)
					var remote struct {
						Management struct {
							Type string `json:"type"`
						} `json:"management"`
					}
					raw, err := fabricAPI.Get(nd.NoLogPayload)
					if err != nil || json.Unmarshal(raw, &remote) != nil || remote.Management.Type == "" {
						t.Fatal("fixture could not read the fabric management type")
					}
					payload, err := json.Marshal(map[string]any{"vrfs": []map[string]any{{
						"fabricName": fabric, "vrfName": competing, "vrfType": remote.Management.Type,
						"coreData": map[string]any{"vrfDescription": competingDescription},
					}}})
					if err != nil {
						t.Fatal(err)
					}
					opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
					response, err := api.NewVrfAPI(client, fabric).Definitions().Post(payload, &opts)
					if err != nil {
						t.Fatal(err)
					}
					expected, err := readAcceptedID([]byte(response.Raw))
					if err != nil {
						t.Fatal(err)
					}
					id, err := readFixtureID(competing, competingDescription)
					if err != nil || expected != nil && id != *expected {
						t.Fatalf("competing fixture did not return its expected VRF identity: %v", err)
					}
					competingID = id
					phase.Store(rejectionPhase)
				},
				Config:      updated,
				ExpectError: regexp.MustCompile(`(?s)VRF\s+create\s+request\s+failed:.*StatusCode\s+400`),
			},
			{
				PreConfig: func() {
					if (!loseFirstResponse && !hidden.Load()) || !rejected.Load() || collectionPosts.Load() != int32(expectedPosts) ||
						recoveryReads.Load() != 0 || unexpectedWrites.Load() != 0 {
						t.Fatal("terminal collection rejection did not exclude the additions from recovery")
					}
					if loseFirstResponse {
						if !upstreamAccepted.Load() {
							t.Fatal("fixture did not observe the actual upstream accepted create")
						}
						id, err := readLostFixtureID()
						if err != nil {
							t.Fatal(err)
						}
						competingID = id
					}
					if err := checkCompeting(nil); err != nil {
						t.Fatal(err)
					}
					phase.Store(collisionPhase)
				},
				Config: updated,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(
					fmt.Sprintf("VRF %q already exists in fabric %q; import it instead of adding it", competing, fabric))),
			},
			{
				PreConfig: func() {
					phase.Store(0)
					if collisionReads.Load() == 0 || unexpectedWrites.Load() != 0 {
						t.Fatal("retry did not stop at the competing name before mutation")
					}
					if err := checkCompeting(nil); err != nil {
						t.Fatal(err)
					}
				},
				Config: initial, PlanOnly: true, ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccVrfsResourceRollbackRemoveVerification(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, _ := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	presentName := "TF_ACC_VRF_RV_A_" + suffix
	failedReadName := "TF_ACC_VRF_RV_B_" + suffix
	removedName := "TF_ACC_VRF_RV_C_" + suffix
	unexpectedName := "TF_ACC_VRF_RV_X_" + suffix
	names := []string{presentName, failedReadName, removedName}
	survivors := []string{presentName, failedReadName}
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	removePath := fabricPath + "/vrfActions/remove"
	var injectCreate, narrowRemoval, injectRemoveResults, replacing atomic.Bool
	var failVerification, failRecovery atomic.Bool
	var replacementRemoves, replacementCreates atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if req.Method == http.MethodGet && path == createPath+"/"+url.PathEscape(failedReadName) {
			if failVerification.CompareAndSwap(true, false) {
				http.Error(w, "injected rollback verification failure", http.StatusServiceUnavailable)
				return true
			}
			if failRecovery.CompareAndSwap(true, false) {
				// Advertise one more byte to simulate an interrupted response body.
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Length", "3")
				_, _ = io.WriteString(w, "{}")
				return true
			}
		}
		if req.Method == http.MethodPost && path == createPath && replacing.Load() {
			replacementCreates.Add(1)
		}
		if req.Method != http.MethodPost || path != removePath {
			return false
		}
		narrow := narrowRemoval.CompareAndSwap(true, false)
		if !narrow && !replacing.Load() {
			return false
		}
		var payload struct {
			VRFNames []string `json:"vrfNames"`
		}
		expected := survivors
		if narrow {
			expected = names
		}
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || !slices.Equal(payload.VRFNames, expected) {
			http.Error(w, "rollback verification fixture received an unexpected removal scope", http.StatusInternalServerError)
			return true
		}
		if narrow {
			// Return an acknowledgement for all names while removing only the
			// sibling that sorts after both unsuccessful verification checks.
			payload.VRFNames = []string{removedName}
			injectRemoveResults.Store(true)
		} else {
			replacementRemoves.Add(1)
		}
		body, err := json.Marshal(payload)
		if err != nil {
			http.Error(w, "rollback verification fixture could not encode the removal scope", http.StatusInternalServerError)
			return true
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		if resp.Request.Method != http.MethodPost || resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return nil
		}
		switch resp.Request.URL.EscapedPath() {
		case createPath:
			if injectCreate.CompareAndSwap(true, false) {
				return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
					results, ok := envelope["results"].([]any)
					if !ok || len(results) != len(names) {
						return fmt.Errorf("rollback verification fixture did not receive all create results")
					}
					envelope["results"] = append(results, map[string]any{"vrfName": unexpectedName, "status": "success"})
					return nil
				})
			}
		case removePath:
			if injectRemoveResults.CompareAndSwap(true, false) {
				return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
					results, ok := envelope["results"].([]any)
					if !ok || len(results) != 1 {
						return fmt.Errorf("rollback verification fixture did not receive one remove result")
					}
					result, ok := results[0].(map[string]any)
					if !ok || result["vrfName"] != removedName || result["status"] != "success" {
						return fmt.Errorf("rollback verification fixture could not remove the expected sibling")
					}
					for _, name := range survivors {
						results = append(results, map[string]any{"vrfName": name, "status": "success"})
					}
					envelope["results"] = results
					failVerification.Store(true)
					failRecovery.Store(true)
					return nil
				})
			}
		}
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	t.Cleanup(func() {
		if err := checkVRFsAbsent(client, fabric, names...)(nil); err != nil {
			removeVRFDefinitionsForTest(t, client, fabric, names...)
		}
	})

	const description = "Rollback removal verification"
	model := vrfsDefinitionModel(fabric, map[string]string{
		presentName: description, failedReadName: description, removedName: description,
	})
	var stepCount int
	config := vrfsConfigForStep(t, &stepCount, map[string]string{
		"RscName": "definition_crud", "UseProviderVariables": "true",
	}, model)
	rollbackSummary := fmt.Sprintf("VRF create rollback summary: created=%v rolled_back=[%s] failed=%v survivors=%v",
		names, removedName, survivors, survivors)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, names...),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					injectCreate.Store(true)
					narrowRemoval.Store(true)
				},
				Config: config,
				ExpectError: regexp.MustCompile(`(?s)` +
					vrfsWrappedDiagnosticPattern(fmt.Sprintf("VRF %q still exists after remove", presentName)) + `.*` +
					vrfsWrappedDiagnosticPattern(fmt.Sprintf("VRF %q post-remove check failed", failedReadName)) + `.*` +
					vrfsWrappedDiagnosticPattern(rollbackSummary) + `.*` +
					vrfsWrappedDiagnosticPattern(fmt.Sprintf("VRF %q read failed: %s", failedReadName, io.ErrUnexpectedEOF))),
			},
			{
				PreConfig: func() {
					if failVerification.Load() || failRecovery.Load() {
						t.Fatal("rollback fixture did not exercise both failed reads")
					}
					for _, name := range survivors {
						if err := checkVRFDefinition(client, fabric, name, description)(nil); err != nil {
							t.Fatal(err)
						}
					}
					if err := checkVRFsAbsent(client, fabric, removedName)(nil); err != nil {
						t.Fatal(err)
					}
					replacing.Store(true)
				},
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						replacing.Store(false)
						if removes, creates := replacementRemoves.Load(), replacementCreates.Load(); removes != 1 || creates != 1 {
							return fmt.Errorf("rollback recovery sent %d remove and %d create requests; expected one each", removes, creates)
						}
						return nil
					},
					checkVRFDefinition(client, fabric, presentName, description),
					checkVRFDefinition(client, fabric, failedReadName, description),
					checkVRFDefinition(client, fabric, removedName, description),
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceRollbackPreservesPriorState(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, _ := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	priorName := "TF_ACC_VRF_RP_A_" + suffix
	addedName := "TF_ACC_VRF_RP_B_" + suffix
	unexpectedName := "TF_ACC_VRF_RP_X_" + suffix
	names := []string{priorName, addedName}
	createPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/vrfs"
	removePath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/vrfActions/remove"
	var injectCreate, checkingRollback, checkingRetry atomic.Bool
	var rollbackRemoves, retryCreates atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if req.Method != http.MethodPost || !(path == removePath && checkingRollback.Load() || path == createPath && checkingRetry.Load()) {
			return false
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			http.Error(w, "rollback fixture could not read the request", http.StatusInternalServerError)
			return true
		}
		if path == removePath {
			var payload struct {
				VRFNames []string `json:"vrfNames"`
			}
			if err := json.Unmarshal(body, &payload); err != nil || !slices.Equal(payload.VRFNames, []string{addedName}) {
				http.Error(w, "rollback fixture expected removal of only the new VRF", http.StatusInternalServerError)
				return true
			}
			rollbackRemoves.Add(1)
		} else {
			var payload struct {
				VRFs []struct {
					Name string `json:"vrfName"`
				} `json:"vrfs"`
			}
			if err := json.Unmarshal(body, &payload); err != nil || len(payload.VRFs) != 1 || payload.VRFs[0].Name != addedName {
				http.Error(w, "rollback fixture expected the retry to create only the new VRF", http.StatusInternalServerError)
				return true
			}
			retryCreates.Add(1)
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		if resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != createPath ||
			resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices || !injectCreate.CompareAndSwap(true, false) {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != len(names) {
				return fmt.Errorf("rollback fixture did not receive both VRF create results")
			}
			envelope["results"] = append(results, map[string]any{"vrfName": unexpectedName, "status": "success"})
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	t.Cleanup(func() {
		if err := checkVRFsAbsent(client, fabric, names...)(nil); err != nil {
			removeVRFDefinitionsForTest(t, client, fabric, names...)
		}
	})

	const baselineDescription = "Prior-state rollback baseline"
	const recreatedDescription = "Recreated prior-state VRF"
	const addedDescription = "New VRF eligible for rollback"
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	baseline := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{priorName: baselineDescription}))
	configured := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{
		priorName: recreatedDescription, addedName: addedDescription,
	}))
	resultSummary := fmt.Sprintf("VRF create results were incomplete: accepted=%v failed=[] missing=[] duplicate=[] unexpected=[%s]", names, unexpectedName)
	rollbackSummary := fmt.Sprintf("VRF create rollback summary: created=[%s] rolled_back=[%s] failed=[] survivors=[]", addedName, addedName)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, names...),
		Steps: []resource.TestStep{
			{Config: baseline, Check: checkVRFDefinition(client, fabric, priorName, baselineDescription)},
			{
				Config: configured,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{vrfsPlanCheckFunc(func() {
						// Delete after plan refresh so Update still owns the name in prior state.
						removeVRFDefinitionsForTest(t, client, fabric, priorName)
						injectCreate.Store(true)
						checkingRollback.Store(true)
					})},
				},
				ExpectError: regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern(resultSummary) + `.*` + vrfsWrappedDiagnosticPattern(rollbackSummary)),
			},
			{
				PreConfig: func() {
					checkingRollback.Store(false)
					if removes := rollbackRemoves.Load(); removes != 1 {
						t.Fatalf("expected one rollback remove for the new VRF, got %d", removes)
					}
					if err := checkVRFDefinition(client, fabric, priorName, recreatedDescription)(nil); err != nil {
						t.Fatal(err)
					}
					if err := checkVRFsAbsent(client, fabric, addedName)(nil); err != nil {
						t.Fatal(err)
					}
					checkingRetry.Store(true)
				},
				Config: configured,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						checkingRetry.Store(false)
						if creates := retryCreates.Load(); creates != 1 {
							return fmt.Errorf("expected one retry create for the new VRF, got %d", creates)
						}
						return nil
					},
					checkVRFDefinition(client, fabric, priorName, recreatedDescription),
					checkVRFDefinition(client, fabric, addedName, addedDescription),
				),
			},
			{Config: configured, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceRollbackAttachmentOwnership(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, _ := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	peerName := "TF_ACC_VRF_RA_A_" + suffix
	unfinishedName := "TF_ACC_VRF_RA_B_" + suffix
	removedName := "TF_ACC_VRF_RA_C_" + suffix
	pendingName := "TF_ACC_VRF_RA_D_" + suffix
	unexpectedName := "TF_ACC_VRF_RA_X_" + suffix
	names := []string{peerName, unfinishedName, removedName, pendingName}
	survivors := []string{peerName, unfinishedName, pendingName}
	const pendingSwitch = "TF_ACC_RA_PENDING"
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	attachmentPath := fabricPath + "/vrfAttachments"
	queryPath := attachmentPath + "/query"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	removePath := fabricPath + "/vrfActions/remove"
	var injectCreate, checkingRollback, replacing, cleanupFinished atomic.Bool
	var peerQueries, unfinishedQueries, unsafeWrites, rollbackRemoves, replacementRemoves atomic.Int32
	var detachRequests, failedDeploys, retryPreviews, retryDeploys atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		rollback, retry := checkingRollback.Load(), replacing.Load()
		if req.Method != http.MethodPost || !rollback && !retry {
			return false
		}
		path := req.URL.EscapedPath()
		switch path {
		case attachmentPath, queryPath, previewPath, deployPath, removePath:
		default:
			return false
		}
		body, err := io.ReadAll(req.Body)
		var payload struct {
			VRFNames    []string `json:"vrfNames"`
			SwitchIDs   []string `json:"switchIds"`
			Attachments []struct {
				VRFName  string `json:"vrfName"`
				SwitchID string `json:"switchId"`
				Attach   *bool  `json:"attach"`
			} `json:"attachments"`
		}
		if err != nil || json.Unmarshal(body, &payload) != nil {
			http.Error(w, "rollback fixture could not decode the request scope", http.StatusInternalServerError)
			return true
		}
		switch path {
		case attachmentPath:
			if !rollback || len(payload.Attachments) != 1 || payload.Attachments[0].VRFName != pendingName ||
				payload.Attachments[0].SwitchID != pendingSwitch || payload.Attachments[0].Attach == nil || *payload.Attachments[0].Attach {
				unsafeWrites.Add(1)
				http.Error(w, "rollback fixture rejected a write for an unproven attachment", http.StatusInternalServerError)
				return true
			}
			detachRequests.Add(1)
			writeVRFsProxyJSON(w, http.StatusMultiStatus, map[string]any{"results": []map[string]string{{
				"vrfName": pendingName, "switchId": pendingSwitch, "status": "success",
			}}})
			return true
		case previewPath, deployPath:
			if !slices.Equal(payload.VRFNames, []string{pendingName}) || !slices.Equal(payload.SwitchIDs, []string{pendingSwitch}) ||
				path == previewPath && rollback {
				unsafeWrites.Add(1)
				http.Error(w, "rollback fixture rejected an unexpected cleanup scope", http.StatusInternalServerError)
				return true
			}
			if rollback {
				failedDeploys.Add(1)
				http.Error(w, "injected rollback cleanup deploy failure", http.StatusBadRequest)
				return true
			}
			if path == previewPath {
				retryPreviews.Add(1)
			} else {
				retryDeploys.Add(1)
				cleanupFinished.Store(true)
			}
			writeVRFsProxyJSON(w, http.StatusOK, map[string]any{})
			return true
		case removePath:
			expected := []string{removedName}
			if retry {
				expected = survivors
			}
			if !slices.Equal(payload.VRFNames, expected) {
				http.Error(w, "rollback fixture received an unexpected removal scope", http.StatusInternalServerError)
				return true
			}
			if retry {
				replacementRemoves.Add(1)
			} else {
				rollbackRemoves.Add(1)
			}
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		if path == removePath {
			return false
		}
		var rows []map[string]any
		if slices.Equal(payload.VRFNames, []string{pendingName}) && !cleanupFinished.Load() {
			rows = []map[string]any{{"vrfName": pendingName, "switchId": pendingSwitch, "attach": detachRequests.Load() == 0, "status": "pending"}}
		} else if rollback && slices.Equal(payload.VRFNames, []string{peerName}) && peerQueries.Add(1) == 1 {
			// The ordinary row must not be queued either when another row in
			// the same snapshot has unproven peer ownership.
			rows = []map[string]any{
				{"vrfName": peerName, "switchId": "TF_ACC_RA_ORDINARY", "attach": true, "status": "pending"},
				{"vrfName": peerName, "switchId": "TF_ACC_RA_PEER", "peerSwitchId": "TF_ACC_RA_ORDINARY", "attach": true, "status": "pending"},
			}
		} else if rollback && slices.Equal(payload.VRFNames, []string{unfinishedName}) && unfinishedQueries.Add(1) == 2 {
			rows = []map[string]any{{"vrfName": unfinishedName, "switchId": "TF_ACC_RA_UNFINISHED", "attach": false, "status": "pending"}}
		}
		if len(rows) == 0 {
			return false
		}
		writeVRFsProxyJSON(w, http.StatusOK, map[string]any{
			"attachments": rows,
			"meta":        map[string]any{"counts": map[string]int{"total": len(rows), "remaining": 0}},
		})
		return true
	}, func(resp *http.Response) error {
		if resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != createPath ||
			resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices || !injectCreate.CompareAndSwap(true, false) {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != len(names) {
				return fmt.Errorf("rollback fixture did not receive all create results")
			}
			envelope["results"] = append(results, map[string]any{"vrfName": unexpectedName, "status": "success"})
			checkingRollback.Store(true)
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	t.Cleanup(func() {
		if err := checkVRFsAbsent(client, fabric, names...)(nil); err != nil {
			removeVRFDefinitionsForTest(t, client, fabric, names...)
		}
	})

	const description = "Rollback attachment ownership"
	model := vrfsDefinitionModel(fabric, map[string]string{
		peerName: description, unfinishedName: description, removedName: description, pendingName: description,
	})
	var stepCount int
	config := vrfsConfigForStep(t, &stepCount, map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}, model)
	rollbackSummary := fmt.Sprintf("VRF create rollback summary: created=%v rolled_back=[%s] failed=%v survivors=%v",
		names, removedName, survivors, survivors)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, names...),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { injectCreate.Store(true) },
				Config:    config,
				ExpectError: regexp.MustCompile(`(?s)` +
					vrfsWrappedDiagnosticPattern("unclassified peer row") + `.*` +
					vrfsWrappedDiagnosticPattern("rollback cleanup deployment failed") + `.*` +
					vrfsWrappedDiagnosticPattern("is not a known explicit attachment") + `.*` +
					vrfsWrappedDiagnosticPattern(rollbackSummary)),
			},
			{
				PreConfig: func() {
					checkingRollback.Store(false)
					if writes, removes := unsafeWrites.Load(), rollbackRemoves.Load(); writes != 0 || removes != 1 {
						t.Fatalf("rollback sent %d unsafe writes and %d eligible removes; expected zero and one", writes, removes)
					}
					if detaches, deploys := detachRequests.Load(), failedDeploys.Load(); detaches != 1 || deploys != 1 {
						t.Fatalf("rollback sent %d detaches and %d deploys for the ordinary attachment; expected one each", detaches, deploys)
					}
					for _, name := range survivors {
						if err := checkVRFDefinition(client, fabric, name, description)(nil); err != nil {
							t.Fatal(err)
						}
					}
					if err := checkVRFsAbsent(client, fabric, removedName)(nil); err != nil {
						t.Fatal(err)
					}
					replacing.Store(true)
				},
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					func(_ *terraform.State) error {
						replacing.Store(false)
						if writes, detaches, previews, deploys := unsafeWrites.Load(), detachRequests.Load(), retryPreviews.Load(), retryDeploys.Load(); writes != 0 || detaches != 1 || previews != 1 || deploys != 1 {
							return fmt.Errorf("rollback recovery sent %d unsafe writes, %d total detaches, %d retry previews and %d retry deploys; expected zero, one, one and one", writes, detaches, previews, deploys)
						}
						if removes := replacementRemoves.Load(); removes != 1 {
							return fmt.Errorf("expected one replacement remove for the blocked VRFs, got %d", removes)
						}
						return nil
					},
					checkVRFDefinition(client, fabric, peerName, description),
					checkVRFDefinition(client, fabric, unfinishedName, description),
					checkVRFDefinition(client, fabric, removedName, description),
					checkVRFDefinition(client, fabric, pendingName, description),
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
	largeDescription := "Partial failure bulk accounting survivor " + suffix
	const omittedMessage = "injected detail beyond display limit"
	oversizedSwitchID := strings.Repeat("界", 200)
	syntheticNames := make([]string, 10)
	syntheticPaths := make(map[string]struct{}, len(syntheticNames))
	for i := range syntheticNames {
		syntheticNames[i] = fmt.Sprintf("TF_ACC_VRF_PARTIAL_C_%s_%02d", suffix, i)
		syntheticPaths[createPath+"/"+url.PathEscape(syntheticNames[i])] = struct{}{}
	}
	var largeWindow, largeCreated, checkedLargeDiagnostic atomic.Bool
	var largeCreatePosts, largeRemovePosts, unexpectedLargeRequests atomic.Int32
	var largeCreatedVNI atomic.Int64
	var fixtureFabricType atomic.Value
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
		path := req.URL.EscapedPath()
		if largeWindow.Load() {
			if _, synthetic := syntheticPaths[path]; synthetic && req.Method == http.MethodGet {
				if largeCreatePosts.Load() != 0 {
					unexpectedLargeRequests.Add(1)
				}
				http.Error(w, "synthetic VRF is absent", http.StatusNotFound)
				return true
			}
			if req.Method == http.MethodPost && path == createPath && largeCreatePosts.Add(1) == 1 {
				var payload struct{ VRFs []map[string]any }
				if json.NewDecoder(req.Body).Decode(&payload) == nil && len(payload.VRFs) == len(syntheticNames)+1 {
					remaining := maps.Clone(syntheticPaths)
					var realDefinition map[string]any
					for _, definition := range payload.VRFs {
						name, _ := definition["vrfName"].(string)
						coreData, _ := definition["coreData"].(map[string]any)
						if name == acceptedName && definition["fabricName"] == fabric && definition["vrfType"] == fixtureFabricType.Load() &&
							coreData["vrfDescription"] == largeDescription {
							realDefinition = definition
						}
						delete(remaining, createPath+"/"+url.PathEscape(name))
					}
					if len(remaining) == 0 && realDefinition != nil {
						body, err := json.Marshal(map[string]any{"vrfs": []map[string]any{realDefinition}})
						if err == nil {
							req.Body.Close()
							req.Body = io.NopCloser(bytes.NewReader(body))
							req.ContentLength = int64(len(body))
							return false
						}
					}
				}
			}
			if req.Method == http.MethodPost && path == removePath && largeCreatedVNI.Load() != 0 {
				var payload struct{ VRFNames []string }
				body, err := io.ReadAll(req.Body)
				if err == nil && json.Unmarshal(body, &payload) == nil && slices.Equal(payload.VRFNames, []string{acceptedName}) {
					switch largeRemovePosts.Add(1) {
					case 1:
						http.Error(w, "injected rollback definition removal failure", http.StatusServiceUnavailable)
						return true
					case 2:
						if checkedLargeDiagnostic.Load() {
							req.Body.Close()
							req.Body = io.NopCloser(bytes.NewReader(body))
							return false
						}
					}
				}
			}
			if strings.HasPrefix(path, "/api/v1/manage/fabrics/") && req.Method != http.MethodGet &&
				!(req.Method == http.MethodPost && path == attachmentPath+"/query") {
				unexpectedLargeRequests.Add(1)
				http.Error(w, "unexpected mutation during large partial failure", http.StatusConflict)
				return true
			}
		}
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
		if largeWindow.Load() && largeCreated.Load() && resp.Request.Method == http.MethodGet &&
			resp.Request.URL.EscapedPath() == createPath+"/"+url.PathEscape(acceptedName) && resp.StatusCode == http.StatusOK {
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				coreData, _ := definition["coreData"].(map[string]any)
				vni, _ := definition["vrfId"].(float64)
				if definition["vrfName"] != acceptedName || definition["fabricName"] != fabric || definition["vrfType"] != fixtureFabricType.Load() ||
					coreData["vrfDescription"] != largeDescription || vni <= 0 ||
					!largeCreatedVNI.CompareAndSwap(0, int64(vni)) && largeCreatedVNI.Load() != int64(vni) {
					return fmt.Errorf("large bulk fixture definition identity was not verified")
				}
				return nil
			})
		}
		if largeWindow.Load() && resp.Request.Method == http.MethodPost && resp.Request.URL.EscapedPath() == createPath && resp.StatusCode == http.StatusMultiStatus {
			return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
				results, _ := envelope["results"].([]any)
				if len(results) != 1 {
					return fmt.Errorf("large bulk fixture did not receive one real definition result")
				}
				result, _ := results[0].(map[string]any)
				if result["vrfName"] != acceptedName || result["status"] != "success" {
					return fmt.Errorf("controller did not accept the exact large bulk fixture")
				}
				largeCreated.Store(true)
				for i := len(syntheticNames) - 1; i >= 0; i-- {
					message := "injected bulk create rejection"
					if i == 0 {
						message += ": " + strings.Repeat("界", 350) + omittedMessage
					}
					results = append(results, map[string]any{"vrfName": syntheticNames[i], "status": "failed", "message": message})
				}
				envelope["results"] = results
				return nil
			})
		}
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
					for i := len(syntheticNames) - 1; i >= 0; i-- {
						unexpectedSwitchID := switchID
						if i == 0 {
							unexpectedSwitchID = oversizedSwitchID
						}
						results = append(results, map[string]any{"vrfName": syntheticNames[i], "switchId": unexpectedSwitchID, "status": "failed"})
					}
					envelope["results"] = results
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
		if largeCreatedVNI.Load() == 0 {
			return
		}
		definition, err := readVRFDefinitionForTest(client, fabric, acceptedName)
		if err == nil && definition.FabricName == fabric && definition.VRFName == acceptedName &&
			definition.CoreData.Description == largeDescription && definition.VRFID != nil && *definition.VRFID == largeCreatedVNI.Load() {
			removeVRFDefinitionsForTest(t, client, fabric, acceptedName)
		}
	})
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
	largeValues := make(map[string]resource_vrfs.NDFCVrfsValue, len(syntheticNames)+1)
	for _, name := range syntheticNames {
		largeValues[name] = resource_vrfs.NDFCVrfsValue{Deploy: true, AttachList: attachments}
	}
	largeValues[acceptedName] = resource_vrfs.NDFCVrfsValue{
		CoreData: resource_vrfs.NDFCCoreDataValue{VrfDescription: largeDescription}, Deploy: true, AttachList: attachments,
	}
	var largeModel *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&largeModel, fabric, false, largeValues)
	large := vrfsConfigForStep(t, &stepCount, configMap, largeModel)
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
	var deploySample, failedSample, unexpectedAttachmentSample []string
	for _, name := range append([]string{acceptedName}, syntheticNames[:7]...) {
		deploySample = append(deploySample, fmt.Sprintf("attachment:deploy:%s/%s", name, switchID))
	}
	for _, name := range syntheticNames[:8] {
		failedSample = append(failedSample, "definition:create:"+name)
		unexpectedAttachmentSample = append(unexpectedAttachmentSample, fmt.Sprintf("%q/%q", name, switchID))
	}
	oversizedIdentityPrefix := fmt.Sprintf("%q/\"", syntheticNames[0])
	unexpectedAttachmentSample[0] = oversizedIdentityPrefix + strings.Repeat("界", (512-len(oversizedIdentityPrefix))/len("界")) + "... (identity truncated)"
	largeResult := fmt.Sprintf("VRF create results were incomplete: accepted=[%s] failed=%v (total=10, omitted=2) missing=[] duplicate=[] unexpected=[]",
		acceptedName, syntheticNames[:8])
	largeProgress := fmt.Sprintf("partial remote state may remain: requested=%v (total=33, omitted=25) accepted=[definition:create:%s] failed=%v (total=10, omitted=2) not-attempted=%v (total=22, omitted=14)",
		deploySample, acceptedName, failedSample, deploySample)
	largeDiagnostic := regexp.MustCompile(`(?s)` + vrfsWrappedDiagnosticPattern(largeResult) + `.*` +
		vrfsWrappedDiagnosticPattern("(message truncated)") + `.*` +
		vrfsWrappedDiagnosticPattern("additional controller messages (total=10, omitted=2)") + `.*` +
		vrfsWrappedDiagnosticPattern(rollbackRemoveFailure) + `.*` +
		vrfsWrappedDiagnosticPattern(largeProgress))
	unexpectedAttachmentResult := vrfsWrappedDiagnosticPattern(fmt.Sprintf("unexpected=%v (total=10, omitted=2)", unexpectedAttachmentSample))

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, switchID)
			if err := checkVRFsAbsent(client, fabric, acceptedName, failedName)(nil); err != nil {
				t.Fatal(err)
			}
			fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
			fabricAPI.FabricName = url.PathEscape(fabric)
			response, err := fabricAPI.Get(nd.NoLogPayload)
			var remote struct {
				Name       string `json:"name"`
				Category   string `json:"category"`
				Management struct {
					Type string `json:"type"`
				} `json:"management"`
			}
			if err != nil || json.Unmarshal(response, &remote) != nil || remote.Name != fabric || remote.Category != "fabric" ||
				(remote.Management.Type != "vxlanIbgp" && remote.Management.Type != "vxlanEbgp") {
				t.Fatal("large bulk fixture could not verify the standalone VXLAN fabric identity")
			}
			fixtureFabricType.Store(remote.Management.Type)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, acceptedName, failedName),
		ErrorCheck: func(err error) error {
			if !largeWindow.Load() || checkedLargeDiagnostic.Load() || !largeDiagnostic.MatchString(err.Error()) {
				return err
			}
			for _, omitted := range append(slices.Clone(syntheticNames[8:]), omittedMessage, "\ufffd") {
				if strings.Contains(err.Error(), omitted) {
					return fmt.Errorf("large bulk diagnostic exposed omitted detail or malformed text")
				}
			}
			checkedLargeDiagnostic.Store(true)
			return nil
		},
		Steps: []resource.TestStep{
			{Config: empty},
			{PreConfig: func() { largeWindow.Store(true) }, Config: large},
			{
				PreConfig: func() {
					if !checkedLargeDiagnostic.Load() || largeCreatePosts.Load() != 1 || largeRemovePosts.Load() != 1 || unexpectedLargeRequests.Load() != 0 {
						t.Fatal("large bulk failure did not preserve exact create, rollback, and unsent mutation outcomes")
					}
					if err := checkVRFDefinition(client, fabric, acceptedName, largeDescription)(nil); err != nil {
						t.Fatalf("large bulk failure lost the exact surviving definition: %v", err)
					}
				},
				Config: empty,
				Check: resource.ComposeTestCheckFunc(
					checkVRFsAbsent(client, fabric, acceptedName, failedName),
					func(_ *terraform.State) error {
						largeWindow.Store(false)
						if largeRemovePosts.Load() != 2 || unexpectedLargeRequests.Load() != 0 {
							return fmt.Errorf("large bulk recovery did not remove only the exact survivor")
						}
						largeCreatedVNI.Store(0)
						return nil
					},
				),
			},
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
						unexpectedAttachmentResult + `.*` +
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

func TestAccVrfsResourceAttachmentReconcileSkippedDeploy(t *testing.T) {
	testAccVrfsResourceAttachmentReconcileSkippedDeploy(t, false, false)
}

func TestAccVrfsResourceAttachmentReconcileSkippedRootDeploy(t *testing.T) {
	testAccVrfsResourceAttachmentReconcileSkippedDeploy(t, true, false)
}

func TestAccVrfsResourceAttachmentReconcileSkippedRootDeployReceipt(t *testing.T) {
	testAccVrfsResourceAttachmentReconcileSkippedDeploy(t, true, true)
}

func testAccVrfsResourceAttachmentReconcileSkippedDeploy(t *testing.T, rootDeploy, failAddedReadback bool) {
	t.Helper()
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, target := vrfsLifecycleSetup(t)
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || cfg.ND.Switches[1] == target {
		t.Skip("nd.switches must contain two distinct switch serials for the skipped deployment test")
	}
	sibling := cfg.ND.Switches[1]
	fabric := cfg.ND.Fabric
	prefix := "TF_ACC_VRF_CLEAN_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum)) + "_"
	name, addedName := prefix+"A", prefix+"B"
	names := []string{name}
	if rootDeploy {
		names = append(names, addedName)
	}
	const changed = "! skipped deployment fixture"
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	definitionPath := fabricPath + "/vrfs"
	removePath := fabricPath + "/vrfActions/remove"
	attachmentPath := fabricPath + "/vrfAttachments"
	previewPath := fabricPath + "/vrfActions/preview"
	deployPath := fabricPath + "/vrfActions/deploy"
	var counting, injectFailure, injectedFailure, retrying atomic.Bool
	var failedReads, readBudget atomic.Int32
	var attachmentWrites, definitionCreates, definitionPUTs, definitionRemoves, invalidScopes atomic.Int32
	type deployCounts struct{ previews, deploys atomic.Int32 }
	counts := make(map[string]*deployCounts)
	for _, vrfName := range names {
		counts[vrfName] = new(deployCounts)
	}
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if !counting.Load() {
			return false
		}
		path := req.URL.EscapedPath()
		switch {
		case req.Method == http.MethodGet && path == definitionPath+"/"+url.PathEscape(addedName):
			if remaining := readBudget.Load(); remaining > 0 && readBudget.CompareAndSwap(remaining, remaining-1) {
				failedReads.Add(1)
				http.Error(w, "injected readback outage for the attached VRF", http.StatusServiceUnavailable)
				return true
			}
		case req.Method == http.MethodPost && path == definitionPath:
			definitionCreates.Add(1)
		case req.Method == http.MethodPut && strings.HasPrefix(path, definitionPath+"/"):
			definitionPUTs.Add(1)
		case req.Method == http.MethodPost && path == removePath:
			definitionRemoves.Add(1)
		case req.Method == http.MethodPost && path == attachmentPath:
			attachmentWrites.Add(1)
		case req.Method == http.MethodPost && (path == previewPath || path == deployPath):
			var scope struct {
				VRFNames  []string `json:"vrfNames"`
				SwitchIDs []string `json:"switchIds"`
			}
			body, err := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			if !retrying.Load() || err != nil || json.Unmarshal(body, &scope) != nil ||
				len(scope.VRFNames) == 0 || !slices.Equal(scope.SwitchIDs, []string{target}) {
				invalidScopes.Add(1)
				http.Error(w, "skipped deployment fixture rejected an unexpected scope", http.StatusBadRequest)
				return true
			}
			seen := make(map[string]bool)
			for _, name := range scope.VRFNames {
				scopeCounts := counts[name]
				if scopeCounts == nil || seen[name] {
					invalidScopes.Add(1)
					http.Error(w, "skipped deployment fixture rejected a duplicate or unexpected VRF", http.StatusBadRequest)
					return true
				}
				seen[name] = true
				if path == previewPath {
					scopeCounts.previews.Add(1)
				} else {
					scopeCounts.deploys.Add(1)
				}
			}
		}
		return false
	}, func(resp *http.Response) error {
		if resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != attachmentPath ||
			resp.StatusCode != http.StatusMultiStatus || !injectFailure.CompareAndSwap(true, false) {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != len(names) {
				return fmt.Errorf("skipped deployment fixture expected %d attachment results", len(names))
			}
			seen := make(map[string]bool)
			for _, raw := range results {
				result, _ := raw.(map[string]any)
				vrfName, _ := result["vrfName"].(string)
				if counts[vrfName] == nil || seen[vrfName] || result["switchId"] != target || result["status"] != "success" {
					return fmt.Errorf("skipped deployment fixture expected successful results for the exact target pairs")
				}
				seen[vrfName] = true
				if vrfName == name {
					result["status"] = "failed"
				}
			}
			injectedFailure.Store(true)
			if failAddedReadback {
				readBudget.Store(2)
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	t.Cleanup(func() {
		if err := checkVRFsAbsent(client, fabric, names...)(nil); err != nil {
			sweepVRFsByPrefixForTest(t, client, fabric, prefix, []string{target, sibling})
		}
	})

	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabric, rootDeploy, map[string]resource_vrfs.NDFCVrfsValue{
		name: {
			Deploy: !rootDeploy,
			AttachList: map[string]resource_vrfs.NDFCAttachListValue{
				target: {}, sibling: {},
			},
		},
	})
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	initial := vrfsConfigForStep(t, &stepCount, configMap, model)
	if !helper.UpdateVrf(&model, name, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.AttachList[target] = resource_vrfs.NDFCAttachListValue{FreeformConfig: changed}
	}) {
		t.Fatal("failed to configure attachment edit for the skipped deployment test")
	}
	if rootDeploy {
		model.Vrfs[addedName] = vrfsLifecycleValue("Pending new VRF under root deploy", target, "", false)
	}
	updated := vrfsConfigForStep(t, &stepCount, configMap, model)
	expectedCreates := int32(len(names) - 1)
	checkRetry := func(_ *terraform.State) error {
		counting.Store(false)
		if writes, creates, puts, removes := attachmentWrites.Load(), definitionCreates.Load(), definitionPUTs.Load(), definitionRemoves.Load(); writes != 1 || creates != expectedCreates || puts != 0 || removes != 0 {
			return fmt.Errorf("recovery repeated attachment or definition writes: attachments=%d creates=%d puts=%d removes=%d", writes, creates, puts, removes)
		}
		if invalid := invalidScopes.Load(); invalid != 0 {
			return fmt.Errorf("recovery sent %d invalid deployment scopes", invalid)
		}
		for _, vrfName := range names {
			scope := counts[vrfName]
			if preview, deploy := scope.previews.Load(), scope.deploys.Load(); preview != 1 || deploy != 1 {
				return fmt.Errorf("recovery sent %d previews and %d deployments for %q; expected one each", preview, deploy, vrfName)
			}
		}
		return nil
	}
	checks := []resource.TestCheckFunc{checkRetry}
	checks = append(checks, vrfsParityRowChecks(client, fabric, name, target, target, changed, "deployed")...)
	checks = append(checks, checkVRFAttachment(client, fabric, name, sibling, true, "", "deployed"))
	if rootDeploy {
		checks = append(checks, vrfsParityRowChecks(client, fabric, addedName, target, target, "", "deployed")...)
	}
	failurePattern := `VRF\s+attachment\s+reconcile\s+results\s+were\s+incomplete`
	if failAddedReadback {
		failurePattern = `(?s)` + failurePattern + `.*` + vrfsWrappedDiagnosticPattern(fmt.Sprintf("VRF %q read failed: HTTP Request failed: StatusCode 503", addedName))
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, target)
			requireVRFsSwitchReady(t, client, fabric, sibling)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, names...),
		Steps: []resource.TestStep{
			{
				Config: initial,
				Check: resource.ComposeTestCheckFunc(
					checkVRFAttachment(client, fabric, name, target, true, "", "deployed"),
					checkVRFAttachment(client, fabric, name, sibling, true, "", "deployed"),
				),
			},
			{
				PreConfig: func() {
					counting.Store(true)
					injectFailure.Store(true)
				},
				Config:      updated,
				ExpectError: regexp.MustCompile(failurePattern),
			},
			{
				PreConfig: func() {
					if !injectedFailure.Load() || attachmentWrites.Load() != 1 || definitionCreates.Load() != expectedCreates ||
						definitionPUTs.Load() != 0 || definitionRemoves.Load() != 0 || invalidScopes.Load() != 0 {
						t.Fatal("failed reconcile did not write the exact target pairs and skip deployment")
					}
					if failAddedReadback && failedReads.Load() != 2 {
						t.Fatal("receipt fixture did not fail the final GET and its bounded repeat")
					}
					if err := checkVRFAttachment(client, fabric, name, target, true, changed, "pending")(nil); err != nil {
						t.Fatal(err)
					}
					if err := checkVRFAttachment(client, fabric, name, sibling, true, "", "deployed")(nil); err != nil {
						t.Fatal(err)
					}
					if rootDeploy {
						if err := checkVRFAttachment(client, fabric, addedName, target, true, "", "pending")(nil); err != nil {
							t.Fatal(err)
						}
					}
					retrying.Store(true)
				},
				Config: updated,
				Check:  resource.ComposeTestCheckFunc(checks...),
			},
			{Config: updated, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceDefinitionUpdateVNIIdentity(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF update identity acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	name := "TF_ACC_VRF_VNI_UPDATE_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	const initialDescription, editedDescription = "VRF update identity baseline", "VRF update identity edit"
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath, removePath := fabricPath+"/vrfs", fabricPath+"/vrfActions/remove"
	definitionPath, queryPath := createPath+"/"+url.PathEscape(name), fabricPath+"/vrfAttachments/query"
	var createAccepted, allowPUT, allowRemove, faultReturned, faultNotFound atomic.Bool
	var vni atomic.Int64
	var faultAt, reads, puts, unexpectedWrites atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if req.Method == http.MethodGet || !strings.HasPrefix(path, "/api/v1/manage/fabrics/") || path == queryPath && req.Method == http.MethodPost {
			return false
		}
		body, err := io.ReadAll(req.Body)
		valid := err == nil && faultAt.Load() == 0
		if valid {
			switch {
			case req.Method == http.MethodPost && path == createPath && !createAccepted.Load():
				var payload struct {
					VRFs []vrfsDefinitionResponse `json:"vrfs"`
				}
				valid = json.Unmarshal(body, &payload) == nil && len(payload.VRFs) == 1
				if valid {
					definition := payload.VRFs[0]
					valid = definition.VRFName == name && definition.FabricName == fabric && definition.VRFID == nil && definition.CoreData.Description == initialDescription
				}
			case req.Method == http.MethodPut && path == definitionPath && allowPUT.Load():
				var definition vrfsDefinitionResponse
				valid = json.Unmarshal(body, &definition) == nil && definition.VRFName == name && definition.FabricName == fabric && definition.VRFID != nil &&
					*definition.VRFID == vni.Load() && definition.CoreData.Description == editedDescription && puts.Add(1) == 1
			case req.Method == http.MethodPost && path == removePath && allowRemove.Load():
				var payload struct {
					Names []string `json:"vrfNames"`
				}
				valid = vni.Load() > 0 && json.Unmarshal(body, &payload) == nil && slices.Equal(payload.Names, []string{name})
			default:
				valid = false
			}
		}
		if !valid {
			unexpectedWrites.Add(1)
			http.Error(w, "VRF update identity fixture blocked an unexpected mutation", http.StatusBadRequest)
			return true
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		path := resp.Request.URL.EscapedPath()
		if resp.Request.Method == http.MethodPost && path == createPath && resp.StatusCode == http.StatusMultiStatus {
			return mutateVRFsProxyJSON(resp, func(payload map[string]any) error {
				results, _ := payload["results"].([]any)
				if len(results) == 1 {
					result, _ := results[0].(map[string]any)
					if result["vrfName"] == name && result["status"] == "success" {
						if id, ok := result["vrfId"].(float64); ok && id > 0 && id == float64(int64(id)) {
							vni.CompareAndSwap(0, int64(id))
						}
						createAccepted.Store(true)
					}
				}
				return nil
			})
		}
		faultRead := faultAt.Load()
		if faultRead == 0 || resp.Request.Method != http.MethodGet || path != definitionPath || resp.StatusCode != http.StatusOK || reads.Add(1) != faultRead {
			return nil
		}
		notFound := faultNotFound.Load()
		err := mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
			id := vni.Load()
			if id < 1 || definition["vrfName"] != name || definition["fabricName"] != fabric || definition["vrfId"] != float64(id) {
				return fmt.Errorf("VRF update identity fixture received an unexpected definition before injecting a read fault")
			}
			if notFound {
				return nil
			}
			if faultRead == 2 {
				delete(definition, "vrfId")
			} else if id == 16777214 {
				definition["vrfId"] = id - 1
			} else {
				definition["vrfId"] = id + 1
			}
			return nil
		})
		if err != nil {
			return err
		}
		if notFound {
			replaceVRFsProxyResponse(resp, http.StatusNotFound, []byte(`{"message":"fixture definition not found during attachment preflight"}`))
		}
		faultReturned.Store(true)
		return nil
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	readFixture := func() (vrfsDefinitionResponse, error) {
		actual, err := readVRFDefinitionForTest(client, fabric, name)
		if err != nil {
			return actual, err
		}
		if !createAccepted.Load() || actual.FabricName != fabric || actual.VRFName != name || actual.VRFID == nil || *actual.VRFID < 1 ||
			(actual.CoreData.Description != initialDescription && actual.CoreData.Description != editedDescription) {
			return actual, fmt.Errorf("VRF update identity fixture could not verify ownership of %q", name)
		}
		vni.CompareAndSwap(0, *actual.VRFID)
		if vni.Load() != *actual.VRFID {
			return actual, fmt.Errorf("VRF update identity fixture received a different real VNI")
		}
		return actual, nil
	}
	checkRejected := func() {
		faultAt.Store(0)
		if !faultReturned.Load() || puts.Load() != 0 || unexpectedWrites.Load() != 0 {
			t.Fatalf("expected injected VNI evidence and zero writes, got fault=%t PUTs=%d unexpected=%d", faultReturned.Load(), puts.Load(), unexpectedWrites.Load())
		}
		actual, err := readFixture()
		if err != nil || actual.CoreData.Description != initialDescription {
			t.Fatalf("rejected update changed the original VRF definition: %v", err)
		}
	}
	armFault := func(afterPlanRead int32, notFound bool) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(vrfsAcceptanceResourceName, plancheck.ResourceActionUpdate),
			vrfsPlanCheckFunc(func() {
				reads.Store(0)
				faultReturned.Store(false)
				faultNotFound.Store(notFound)
				faultAt.Store(afterPlanRead)
			}),
		}}
	}
	var stepCount int
	build := func(description string, explicit bool) string {
		options := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
		if explicit {
			options["VrfIdFromVariable"] = name
		}
		return vrfsConfigForStep(t, &stepCount, options, vrfsDefinitionModel(fabric, map[string]string{name: description}))
	}
	baseline, explicit, omitted := build(initialDescription, false), build(editedDescription, true), build(editedDescription, false)
	variables := make(config.Variables)
	expectMismatch := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf("VRF %q readback VNI did not match its update identity", name)))
	expectDisappearance := regexp.MustCompile(vrfsWrappedDiagnosticPattern(fmt.Sprintf("VRF %q disappeared from Nexus Dashboard during attachment preflight", name)))
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			if err := checkVRFsAbsent(client, fabric, name)(nil); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if !createAccepted.Load() {
					return
				}
				if _, err := readFixture(); err != nil {
					if !errors.Is(err, ndapi.ErrNotFound) {
						t.Errorf("cannot verify ownership of update identity fixture %q for cleanup: %v", name, err)
					}
					return
				}
				removeVRFDefinitionsForTest(t, client, fabric, name)
			})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, name),
		Steps: []resource.TestStep{
			{
				Config: baseline,
				Check: func(_ *terraform.State) error {
					actual, err := readFixture()
					if err != nil {
						return err
					}
					if actual.CoreData.Description != initialDescription {
						return fmt.Errorf("VRF update identity fixture did not receive its baseline definition")
					}
					variables["vrf_parity_mutated_id"] = config.IntegerVariable(vni.Load())
					return nil
				},
			},
			{Config: explicit, ConfigVariables: variables, ConfigPlanChecks: armFault(1, false), ExpectError: expectMismatch},
			{PreConfig: checkRejected, Config: omitted, ConfigPlanChecks: armFault(1, false), ExpectError: expectMismatch},
			{PreConfig: checkRejected, Config: explicit, ConfigVariables: variables, ConfigPlanChecks: armFault(2, false), ExpectError: expectMismatch},
			{PreConfig: checkRejected, Config: explicit, ConfigVariables: variables, ConfigPlanChecks: armFault(2, true), ExpectError: expectDisappearance},
			{PreConfig: checkRejected, Config: omitted, ConfigPlanChecks: armFault(3, false), ExpectError: expectMismatch},
			{
				PreConfig: func() {
					checkRejected()
					allowPUT.Store(true)
				},
				Config:          explicit,
				ConfigVariables: variables,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+name+".vrf_description", editedDescription),
					resource.TestCheckResourceAttrWith(vrfsAcceptanceResourceName, "vrfs."+name+".vrf_id", func(value string) error {
						if value != strconv.FormatInt(vni.Load(), 10) {
							return fmt.Errorf("Terraform state did not retain the allocated VNI")
						}
						return nil
					}),
					func(_ *terraform.State) error {
						actual, err := readFixture()
						if err != nil {
							return err
						}
						if actual.CoreData.Description != editedDescription || puts.Load() != 1 || unexpectedWrites.Load() != 0 {
							return fmt.Errorf("valid update did not send exactly one PUT and retain its original VNI")
						}
						return nil
					},
				),
			},
			{
				PreConfig: func() {
					allowPUT.Store(false)
					allowRemove.Store(true)
				},
				Config:          explicit,
				ConfigVariables: variables,
				PlanOnly:        true,
			},
		},
	})
}

func TestAccVrfsResourceDefinitionUpdateSkippedDeploy(t *testing.T) {
	testAccVrfsResourceDefinitionUpdateSkippedDeploy(t, false)
}

func TestAccVrfsResourceDefinitionUpdateSkippedDeployReadFailure(t *testing.T) {
	testAccVrfsResourceDefinitionUpdateSkippedDeploy(t, true)
}

func testAccVrfsResourceDefinitionUpdateSkippedDeploy(t *testing.T, failReadback bool) {
	t.Helper()
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, target := vrfsLifecycleSetup(t)
	if len(cfg.ND.Switches) < 2 || cfg.ND.Switches[1] == "" || cfg.ND.Switches[1] == target {
		t.Skip("nd.switches must contain two distinct switch serials for definition deploy recovery")
	}
	sibling := cfg.ND.Switches[1]
	fabric := cfg.ND.Fabric
	prefix := "TF_ACC_VRF_CLEAN_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum)) + "_"
	name, blockedName := prefix+"A", prefix+"B"
	const changedDefinition = "Accepted definition edit with skipped deployment"
	const changedAttachment = "! deploy disabled on this VRF"
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	definitionsPath := fabricPath + "/vrfs"
	definitionPath := definitionsPath + "/" + url.PathEscape(name)
	attachmentPath := fabricPath + "/vrfAttachments"
	previewPath, deployPath := fabricPath+"/vrfActions/preview", fabricPath+"/vrfActions/deploy"
	var checking, retrying, injectFailure, injectedFailure atomic.Bool
	var injectReadFailure, wrongVNI, lateVNI, lateVNIReturned atomic.Bool
	var failedReads, wrongVNIReads, lateDefinitionReads atomic.Int32
	var puts, attachmentWrites, previews, deploys, unexpected atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		if !checking.Load() {
			return false
		}
		path := req.URL.EscapedPath()
		switch {
		case lateVNI.Load() && req.Method == http.MethodGet && path == fabricPath:
			lateDefinitionReads.Store(0)
		case req.Method == http.MethodGet && path == definitionPath && injectReadFailure.CompareAndSwap(true, false):
			failedReads.Add(1)
			http.Error(w, "injected definition recovery outage after the accepted PUT", http.StatusServiceUnavailable)
			return true
		case (wrongVNI.Load() || lateVNI.Load()) && (req.Method == http.MethodPut || req.Method == http.MethodPost &&
			(path == attachmentPath || path == previewPath || path == deployPath || path == definitionsPath || path == fabricPath+"/vrfActions/remove")):
			unexpected.Add(1)
			http.Error(w, "fixture blocked a mutation after the deployment retry VNI changed", http.StatusBadRequest)
			return true
		case req.Method == http.MethodPut && path == definitionPath:
			puts.Add(1)
		case req.Method == http.MethodPost && path == attachmentPath:
			attachmentWrites.Add(1)
		case req.Method == http.MethodPost && (path == previewPath || path == deployPath):
			var scope struct {
				VRFs     []string `json:"vrfNames"`
				Switches []string `json:"switchIds"`
			}
			body, err := io.ReadAll(req.Body)
			if !retrying.Load() || err != nil || json.Unmarshal(body, &scope) != nil ||
				!slices.Equal(scope.VRFs, []string{name}) || !slices.Equal(scope.Switches, []string{target}) {
				unexpected.Add(1)
				http.Error(w, "definition deploy fixture rejected an unexpected scope", http.StatusBadRequest)
				return true
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			if path == previewPath {
				previews.Add(1)
			} else {
				deploys.Add(1)
			}
		case req.Method == http.MethodPut || req.Method == http.MethodPost && (path == definitionsPath || path == fabricPath+"/vrfActions/remove"):
			unexpected.Add(1)
			http.Error(w, "definition deploy fixture rejected an unexpected write", http.StatusBadRequest)
			return true
		}
		return false
	}, func(resp *http.Response) error {
		if resp.Request.Method == http.MethodGet && resp.Request.URL.EscapedPath() == definitionPath && resp.StatusCode == http.StatusOK {
			// Update reads the definition during update preparation, during
			// attachment preflight, and again immediately before its PUT.
			lateMismatch := lateVNI.Load() && lateDefinitionReads.Add(1) == 3
			if wrongVNI.Load() || lateMismatch {
				return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
					vni, _ := definition["vrfId"].(float64)
					if vni < 1 {
						return fmt.Errorf("definition deploy fixture did not observe an allocated VNI")
					}
					definition["vrfId"] = vni + 1
					if lateMismatch {
						lateVNIReturned.Store(true)
					} else {
						wrongVNIReads.Add(1)
					}
					return nil
				})
			}
		}
		if resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != attachmentPath ||
			resp.StatusCode != http.StatusMultiStatus || !injectFailure.CompareAndSwap(true, false) {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != 1 {
				return fmt.Errorf("definition deploy fixture expected one attachment result")
			}
			result, _ := results[0].(map[string]any)
			if result["vrfName"] != blockedName || result["switchId"] != sibling || result["status"] != "success" {
				return fmt.Errorf("definition deploy fixture expected a successful edit on the deploy-disabled VRF")
			}
			result["status"] = "failed"
			injectedFailure.Store(true)
			if failReadback {
				injectReadFailure.Store(true)
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	t.Cleanup(func() {
		if err := checkVRFsAbsent(client, fabric, name, blockedName)(nil); err != nil {
			sweepVRFsByPrefixForTest(t, client, fabric, prefix, []string{target, sibling})
		}
	})
	var model *resource_vrfs.NDFCVrfsModel
	routeTargets := []string{"65000:30417"}
	initialDefinition := vrfsLifecycleValue("Before definition edit", target, "", true)
	initialDefinition.CoreData.RouteTargetImport = routeTargets
	helper.GenerateVrfsObject(&model, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		name:        initialDefinition,
		blockedName: vrfsLifecycleValue("Deployment disabled", sibling, "", false),
	})
	var stepCount int
	configMap := map[string]string{"RscName": "attachment_crud", "UseProviderVariables": "true"}
	initial := vrfsConfigForStep(t, &stepCount, configMap, model)
	model.Vrfs[name] = vrfsLifecycleValue(changedDefinition, target, "", true)
	model.Vrfs[blockedName] = vrfsLifecycleValue("Deployment disabled", sibling, changedAttachment, false)
	updated := vrfsConfigForStep(t, &stepCount, configMap, model)
	verifyWrites := func() error {
		if put, attach, extras := puts.Load(), attachmentWrites.Load(), unexpected.Load(); put != 1 || attach != 1 || extras != 0 {
			return fmt.Errorf("expected one definition PUT and one attachment POST without other writes, got %d, %d and %d", put, attach, extras)
		}
		return nil
	}
	verifyDefinition := checkVRFDefinition(client, fabric, name, changedDefinition)
	verifyDisabled := checkVRFAttachment(client, fabric, blockedName, sibling, true, changedAttachment, "pending")
	verifyRouteTargets := checkVRFRouteTargets(client, fabric, name, target, routeTargets, nil, nil, nil)
	verifyFailedApply := func() {
		if !injectedFailure.Load() || failReadback && failedReads.Load() != 1 {
			t.Fatal("fixture did not inject the expected recovery failures")
		}
		if err := errors.Join(verifyWrites(), verifyDefinition(nil), verifyDisabled(nil), verifyRouteTargets(nil)); err != nil {
			t.Fatal(err)
		}
	}
	failurePattern := `VRF\s+attachment\s+reconcile\s+results\s+were\s+incomplete`
	if failReadback {
		failurePattern = `(?s)` + failurePattern + `.*` + vrfsWrappedDiagnosticPattern(fmt.Sprintf("VRF %q read failed: HTTP Request failed: StatusCode 503", name))
	}
	acc := resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, target)
			requireVRFsSwitchReady(t, client, fabric, sibling)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, name, blockedName),
		Steps: []resource.TestStep{
			{
				Config: initial,
				Check: resource.ComposeTestCheckFunc(
					checkVRFAttachment(client, fabric, name, target, true, "", "deployed"),
					verifyRouteTargets,
				),
			},
			{
				PreConfig: func() {
					checking.Store(true)
					injectFailure.Store(true)
				},
				Config:      updated,
				ExpectError: regexp.MustCompile(failurePattern),
			},
		},
	}
	if failReadback {
		vniFailure := regexp.MustCompile(vrfsWrappedDiagnosticPattern(
			fmt.Sprintf("VRF %q readback VNI did not match its deployment retry identity", name)))
		model.Vrfs[name] = vrfsLifecycleValue("Definition edit attempted during retry", target, "", true)
		edited := vrfsConfigForStep(t, &stepCount, configMap, model)
		acc.Steps = append(acc.Steps, resource.TestStep{
			PreConfig: func() {
				verifyFailedApply()
				wrongVNI.Store(true)
			},
			Config:      updated,
			ExpectError: vniFailure,
		}, resource.TestStep{
			PreConfig: func() {
				wrongVNI.Store(false)
				if wrongVNIReads.Load() < 2 {
					t.Fatal("fixture did not exercise the changed VNI during refresh and retry verification")
				}
				verifyFailedApply()
				lateVNI.Store(true)
			},
			Config:      edited,
			ExpectError: vniFailure,
		})
	}
	acc.Steps = append(acc.Steps, resource.TestStep{
		PreConfig: func() {
			lateVNI.Store(false)
			if failReadback && !lateVNIReturned.Load() {
				t.Fatal("fixture did not exercise a changed VNI immediately before PUT")
			}
			verifyFailedApply()
			retrying.Store(true)
		},
		Config: updated,
		Check: resource.ComposeTestCheckFunc(
			func(_ *terraform.State) error {
				checking.Store(false)
				if preview, deploy := previews.Load(), deploys.Load(); preview != 1 || deploy != 1 {
					return fmt.Errorf("definition retry sent %d previews and %d deployments; expected one each", preview, deploy)
				}
				return verifyWrites()
			},
			verifyDefinition,
			verifyDisabled,
			verifyRouteTargets,
			checkVRFAttachment(client, fabric, name, target, true, "", "deployed"),
		),
	}, resource.TestStep{Config: updated, PlanOnly: true, ExpectNonEmptyPlan: false})
	resource.Test(t, acc)
}

func TestAccVrfsResourceConfirmedUpdateCreateReadRecovery(t *testing.T) {
	testAccVrfsResourceConfirmedUpdateCreateReadRecovery(t, false)
}

func TestAccVrfsResourceConfirmedUpdateCreateDirectDestroy(t *testing.T) {
	testAccVrfsResourceConfirmedUpdateCreateReadRecovery(t, true)
}

func testAccVrfsResourceConfirmedUpdateCreateReadRecovery(t *testing.T, directDestroy bool) {
	t.Helper()
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, switchID := vrfsLifecycleSetup(t)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	priorName, addedName := "TF_ACC_VRF_RECEIPT_A_"+suffix, "TF_ACC_VRF_RECEIPT_B_"+suffix
	names := []string{priorName, addedName}
	const priorDescription = "VRF present before the failed Update"
	const addedDescription = "Confirmed VRF added during Update"
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath := fabricPath + "/vrfs"
	addedPath := createPath + "/" + url.PathEscape(addedName)
	removePath := fabricPath + "/vrfActions/remove"
	attachmentPath := fabricPath + "/vrfAttachments"
	var accounting, inject, destroying atomic.Bool
	var observeVNI, mismatchWindow, mismatchReturned atomic.Bool
	var observedVNI atomic.Int64
	var readBudget, failedReads, createWrites, definitionPUTs, destroyRemoves atomic.Int32
	var unexpectedMutations atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		switch {
		case mismatchWindow.Load() && strings.HasPrefix(path, fabricPath+"/") &&
			req.Method != http.MethodGet && path != attachmentPath+"/query":
			unexpectedMutations.Add(1)
			http.Error(w, "fixture blocked a mutation after a mismatched VNI", http.StatusBadRequest)
			return true
		case req.Method == http.MethodGet && path == addedPath:
			if remaining := readBudget.Load(); remaining > 0 && readBudget.CompareAndSwap(remaining, remaining-1) {
				failedReads.Add(1)
				http.Error(w, "injected Update create readback outage", http.StatusServiceUnavailable)
				return true
			}
		case req.Method == http.MethodPost && path == createPath && accounting.Load():
			createWrites.Add(1)
		case req.Method == http.MethodPut && strings.HasPrefix(path, createPath+"/") && accounting.Load():
			definitionPUTs.Add(1)
		case directDestroy && req.Method == http.MethodPost && path == attachmentPath:
			var payload struct {
				Attachments []vrfsAttachmentResponseItem `json:"attachments"`
			}
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || len(payload.Attachments) != 1 ||
				payload.Attachments[0].VRFName != addedName || payload.Attachments[0].SwitchID != switchID ||
				payload.Attachments[0].Attach == nil || !*payload.Attachments[0].Attach || observedVNI.Load() == 0 {
				http.Error(w, "fixture expected the exact attachment after an observed VRF allocation", http.StatusBadRequest)
				return true
			}
			// Keep the attachment acknowledgement local. The definition and its
			// assigned VNI are real ND observations and are the destroy target.
			readBudget.Store(2)
			writeVRFsProxyJSON(w, http.StatusMultiStatus, map[string]any{
				"results": []map[string]any{{"vrfName": addedName, "switchId": switchID, "status": "success"}},
			})
			return true
		case req.Method == http.MethodPost && path == removePath && destroying.Load():
			var removal struct {
				Names []string `json:"vrfNames"`
			}
			body, err := io.ReadAll(req.Body)
			if err != nil || json.Unmarshal(body, &removal) != nil || !slices.Equal(removal.Names, names) {
				http.Error(w, "direct destroy must remove both known VRF names", http.StatusBadRequest)
				return true
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			destroyRemoves.Add(1)
		}
		return false
	}, func(resp *http.Response) error {
		if resp.Request.Method == http.MethodGet && resp.Request.URL.EscapedPath() == addedPath &&
			resp.StatusCode == http.StatusOK && (mismatchWindow.Load() || observeVNI.CompareAndSwap(true, false)) {
			return mutateVRFsProxyJSON(resp, func(definition map[string]any) error {
				vni, _ := definition["vrfId"].(float64)
				if vni < 1 {
					return fmt.Errorf("confirmed create fixture did not observe an allocated VNI")
				}
				if mismatchWindow.Load() {
					definition["vrfId"] = vni + 1
					mismatchReturned.Store(true)
				} else {
					observedVNI.Store(int64(vni))
				}
				return nil
			})
		}
		if resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != createPath ||
			resp.StatusCode != http.StatusMultiStatus || !inject.CompareAndSwap(true, false) {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, ok := envelope["results"].([]any)
			if !ok || len(results) != 1 {
				return fmt.Errorf("confirmed create fixture expected one Update addition")
			}
			result, _ := results[0].(map[string]any)
			if result["vrfName"] != addedName || result["status"] != "success" {
				return fmt.Errorf("confirmed create fixture expected ND to accept the new VRF")
			}
			if directDestroy {
				observeVNI.Store(true)
			} else {
				readBudget.Store(2)
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")
	t.Cleanup(func() {
		if err := checkVRFsAbsent(client, fabric, names...)(nil); err != nil {
			removeVRFDefinitionsForTest(t, client, fabric, names...)
		}
	})
	var stepCount int
	configMap := map[string]string{"RscName": "definition_crud", "UseProviderVariables": "true"}
	initial := vrfsConfigForStep(t, &stepCount, configMap, vrfsDefinitionModel(fabric, map[string]string{priorName: priorDescription}))
	updatedModel := vrfsDefinitionModel(fabric, map[string]string{priorName: priorDescription, addedName: addedDescription})
	if directDestroy && !helper.UpdateVrf(&updatedModel, addedName, func(vrf *resource_vrfs.NDFCVrfsValue) {
		vrf.AttachList = map[string]resource_vrfs.NDFCAttachListValue{switchID: {}}
	}) {
		t.Fatal("failed to configure the pre-attachment read for direct destroy")
	}
	updated := vrfsConfigForStep(t, &stepCount, configMap, updatedModel)
	checkReadFailure := func() {
		if reads, creates, puts := failedReads.Load(), createWrites.Load(), definitionPUTs.Load(); reads != 2 || creates != 1 || puts != 0 {
			t.Fatalf("failed Update sent %d failed reads, %d creates and %d PUTs; expected 2, 1 and 0", reads, creates, puts)
		}
		if err := checkVRFDefinition(client, fabric, addedName, addedDescription)(nil); err != nil {
			t.Fatal(err)
		}
	}
	acc := resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t, "vrfs") },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, names...),
		Steps: []resource.TestStep{
			{Config: initial, Check: checkVRFDefinition(client, fabric, priorName, priorDescription)},
			{
				PreConfig: func() {
					accounting.Store(true)
					inject.Store(true)
				},
				Config: updated,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(
					fmt.Sprintf("VRF %q read failed: HTTP Request failed: StatusCode 503", addedName))),
			},
		},
	}
	if directDestroy {
		acc.AdditionalCLIOptions = &resource.AdditionalCLIOptions{Plan: resource.PlanOptions{NoRefresh: true}}
		acc.Steps = append(acc.Steps, resource.TestStep{
			PreConfig: func() {
				checkReadFailure()
				mismatchWindow.Store(true)
			},
			Config:  updated,
			Destroy: true,
			ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern(
				fmt.Sprintf("VRF %q readback VNI did not match its confirmed create identity", addedName))),
		}, resource.TestStep{
			PreConfig: func() {
				mismatchWindow.Store(false)
				if !mismatchReturned.Load() || unexpectedMutations.Load() != 0 {
					t.Fatal("mismatched observed VNI must stop direct destroy before mutation")
				}
				if err := checkVRFDefinition(client, fabric, addedName, addedDescription)(nil); err != nil {
					t.Fatal(err)
				}
				destroying.Store(true)
			},
			Config:  updated,
			Destroy: true,
			PostApplyFunc: func() {
				if removes := destroyRemoves.Load(); removes != 1 {
					t.Fatalf("direct destroy submitted %d exact removals; expected one", removes)
				}
				if err := checkVRFsAbsent(client, fabric, names...)(nil); err != nil {
					t.Fatal(err)
				}
			},
		})
	} else {
		acc.Steps = append(acc.Steps, resource.TestStep{
			PreConfig: checkReadFailure,
			Config:    updated,
			Check: resource.ComposeTestCheckFunc(
				func(_ *terraform.State) error {
					if creates, puts := createWrites.Load(), definitionPUTs.Load(); creates != 1 || puts != 0 {
						return fmt.Errorf("unchanged retry repeated a definition write: creates=%d puts=%d", creates, puts)
					}
					return nil
				},
				resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+addedName+".vrf_description", addedDescription),
				resource.TestCheckResourceAttrSet(vrfsAcceptanceResourceName, "vrfs."+addedName+".vrf_id"),
				checkVRFDefinition(client, fabric, addedName, addedDescription),
			),
		}, resource.TestStep{Config: updated, PlanOnly: true, ExpectNonEmptyPlan: false})
	}
	resource.Test(t, acc)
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

func TestAccVrfsResourceAttachmentExpressions(t *testing.T) {
	t.Setenv("ND_MAX_RETRIES", "0")
	cfg, client, serial := vrfsLifecycleSetup(t)
	if len(cfg.ND.SwitchIP) == 0 || net.ParseIP(cfg.ND.SwitchIP[0]).To4() == nil {
		t.Skip("nd.switch_ip must contain the first switch's management IPv4 address")
	}
	fabric, selector := cfg.ND.Fabric, cfg.ND.SwitchIP[0]
	name := "TF_ACC_VRF_EXPR_" + strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	const description = "Expression-backed VRF attachment"
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric) + "/"
	createPath, removePath := fabricPath+"vrfs", fabricPath+"vrfActions/remove"
	attachmentPath := fabricPath + "vrfAttachments"
	previewPath, deployPath := fabricPath+"vrfActions/preview", fabricPath+"vrfActions/deploy"
	var blockWrites, failDeploy atomic.Bool
	var unexpectedWrites, rejectedDeploys, attachments, deploys atomic.Int32
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if !strings.HasPrefix(path, fabricPath) || (req.Method == http.MethodPost && path == attachmentPath+"/query") ||
			(req.Method != http.MethodPost && req.Method != http.MethodPut && req.Method != http.MethodDelete) {
			return false
		}
		if blockWrites.Load() || req.Method != http.MethodPost {
			unexpectedWrites.Add(1)
			http.Error(w, "fixture blocked an unexpected mutation", http.StatusBadRequest)
			return true
		}
		var scope struct {
			VRFs []struct {
				VRFName    string `json:"vrfName"`
				FabricName string `json:"fabricName"`
			} `json:"vrfs"`
			Attachments []vrfsAttachmentResponseItem `json:"attachments"`
			VRFNames    []string                     `json:"vrfNames"`
			SwitchIDs   []string                     `json:"switchIds"`
		}
		body, err := io.ReadAll(req.Body)
		valid := err == nil && json.Unmarshal(body, &scope) == nil
		switch path {
		case createPath:
			valid = valid && len(scope.VRFs) == 1 && scope.VRFs[0].VRFName == name && scope.VRFs[0].FabricName == fabric
		case removePath:
			valid = valid && slices.Equal(scope.VRFNames, []string{name}) && len(scope.SwitchIDs) == 0
		case attachmentPath:
			valid = valid && len(scope.Attachments) == 1 && scope.Attachments[0].VRFName == name &&
				scope.Attachments[0].SwitchID == serial && scope.Attachments[0].Attach != nil
		case previewPath, deployPath:
			valid = valid && slices.Equal(scope.VRFNames, []string{name}) && slices.Equal(scope.SwitchIDs, []string{serial})
		default:
			valid = false
		}
		if !valid {
			unexpectedWrites.Add(1)
			http.Error(w, "fixture expected the exact canonical attachment pair", http.StatusBadRequest)
			return true
		}
		switch path {
		case attachmentPath:
			if *scope.Attachments[0].Attach {
				attachments.Add(1)
			}
		case deployPath:
			if failDeploy.CompareAndSwap(true, false) {
				rejectedDeploys.Add(1)
				http.Error(w, "injected deploy failure for retry", http.StatusBadRequest)
				return true
			}
			deploys.Add(1)
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, nil)
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	var ownedID int64
	var model *resource_vrfs.NDFCVrfsModel
	helper.GenerateVrfsObject(&model, fabric, false, map[string]resource_vrfs.NDFCVrfsValue{
		name: vrfsLifecycleValue(description, selector, "", true),
	})
	var stepsRendered int
	render := func(field, value string) string {
		return vrfsConfigForStep(t, &stepsRendered, map[string]string{
			"RscName": "attachment_crud", "UseProviderVariables": "true",
			"VrfHostExpressionField": field, "VrfHostExpressionValue": value,
			"VrfHostExpressionName": name, "VrfHostExpressionSelector": selector,
		}, model)
	}
	badSelector := render("attachment_selector", "2001:db8::10")
	computedSelector := render("attachment_selector", selector)
	computedVRF := render("vrf_object", "true")
	computedObject := render("attachment_object", "")
	nullAttachment := render("attachment_null", "")
	attachPath := tfjsonpath.New("vrfs").AtMapKey(name).AtMapKey("attach_list")
	mapUnknown := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{plancheck.ExpectUnknownValue(vrfsAttachmentResourceName, attachPath)},
	}
	badSelectorError := regexp.MustCompile(vrfsWrappedDiagnosticPattern("must be a switch serial number or management IPv4 address"))
	allowFixtureWrites := func() {
		blockWrites.Store(false)
		if count := unexpectedWrites.Load(); count != 0 {
			t.Fatalf("expression fixture attempted %d unexpected writes", count)
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			requireVRFsSwitchReady(t, client, fabric, serial)
			if err := checkVRFsAbsent(client, fabric, name)(nil); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if ownedID == 0 {
					return
				}
				actual, err := readVRFDefinitionForTest(client, fabric, name)
				if errors.Is(err, ndapi.ErrNotFound) {
					return
				}
				if err != nil || actual.VRFName != name || actual.FabricName != fabric || actual.VRFID == nil ||
					*actual.VRFID != ownedID || actual.CoreData.Description != description {
					t.Errorf("cannot verify ownership of expression fixture %q for cleanup: %v", name, err)
					return
				}
				cleanupVRFTestFixtures(t, client, fabric, []string{name}, []string{serial})
			})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, name),
		Steps: []resource.TestStep{
			{
				PreConfig:        func() { blockWrites.Store(true) },
				Config:           badSelector,
				ConfigPlanChecks: mapUnknown,
				ExpectError:      badSelectorError,
			},
			{
				PreConfig: func() {
					allowFixtureWrites()
					failDeploy.Store(true)
				},
				Config:             computedSelector,
				ConfigPlanChecks:   mapUnknown,
				ExpectNonEmptyPlan: true,
				Check: composeVRFsChecks([]resource.TestCheckFunc{
					func(_ *terraform.State) error {
						actual, err := readVRFDefinitionForTest(client, fabric, name)
						if err != nil {
							return err
						}
						if actual.VRFName != name || actual.FabricName != fabric || actual.VRFID == nil ||
							*actual.VRFID < 1 || actual.CoreData.Description != description {
							return fmt.Errorf("expression fixture returned an unexpected VRF identity or description")
						}
						ownedID = *actual.VRFID
						if attachments.Load() != 1 || rejectedDeploys.Load() != 1 || deploys.Load() != 0 {
							return fmt.Errorf("selector fixture did not attach the resolved pair and leave one deploy retry")
						}
						return nil
					},
				}, vrfsParityRowChecks(client, fabric, name, selector, serial, "", "pending")...),
			},
			{
				PreConfig: func() { failDeploy.Store(true) },
				Config:    computedVRF,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectUnknownValue("terraform_data.vrf_host_validation", tfjsonpath.New("output")),
					plancheck.ExpectUnknownValue(vrfsAttachmentResourceName, tfjsonpath.New("vrfs").AtMapKey(name)),
					plancheck.ExpectResourceAction(vrfsAttachmentResourceName, plancheck.ResourceActionUpdate),
				}},
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern("attachment deploy failed")),
			},
			{
				PreConfig: func() {
					if attachments.Load() != 1 || rejectedDeploys.Load() != 2 || deploys.Load() != 0 {
						t.Fatal("unknown VRF expression did not keep the pending deploy retry without repeating attachment")
					}
				},
				Config: computedObject,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					// Terraform represents the nested attachment as an attribute
					// mask. Check both the unresolved source and its mapped field.
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("terraform_data.vrf_host_validation", tfjsonpath.New("output")),
						plancheck.ExpectUnknownValue(vrfsAttachmentResourceName, attachPath.AtMapKey(selector).AtMapKey("freeform_config")),
					},
				},
				Check: composeVRFsChecks(vrfsParityRowChecks(client, fabric, name, selector, serial, "", "deployed"),
					func(_ *terraform.State) error {
						if attachments.Load() != 1 || deploys.Load() != 1 {
							return fmt.Errorf("object fixture did not recover the exact pending deploy without repeating attachment")
						}
						return nil
					}),
			},
			{Config: computedObject, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				PreConfig:   func() { blockWrites.Store(true) },
				Config:      nullAttachment,
				ExpectError: regexp.MustCompile(vrfsWrappedDiagnosticPattern("Attachment values must be known objects")),
			},
			{
				PreConfig: func() {
					allowFixtureWrites()
					blockWrites.Store(true)
				},
				Config:           badSelector,
				ConfigPlanChecks: mapUnknown,
				ExpectError:      badSelectorError,
			},
			{
				PreConfig: allowFixtureWrites,
				Config:    computedObject,
				Check:     resource.ComposeTestCheckFunc(vrfsParityRowChecks(client, fabric, name, selector, serial, "", "deployed")...),
			},
			{Config: computedObject, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVrfsResourceNullDefinitionValues(t *testing.T) {
	cfg := helper.GetConfig("global")
	if cfg.ND.Fabric == "" || cfg.ND.URL == "" || cfg.ND.User == "" || cfg.ND.Password == "" {
		t.Fatal("nd.url, nd.user, nd.pwd, and nd.fabric must be set for the VRF null-definition acceptance test")
	}
	setVRFsAcceptanceEnv(t, cfg)
	client := newVRFsAcceptanceClient(t, cfg)
	fabric := cfg.ND.Fabric
	suffix := strings.ToUpper(acctest.RandStringFromCharSet(7, acctest.CharSetAlphaNum))
	retained, invalid := "TF_ACC_VRF_NULL_KEEP_"+suffix, "TF_ACC_VRF_NULL_BAD_"+suffix
	const description = "VRF null-definition validation baseline"
	fabricPath := "/api/v1/manage/fabrics/" + url.PathEscape(fabric)
	createPath, removePath := fabricPath+"/vrfs", fabricPath+"/vrfActions/remove"
	queryPath := fabricPath + "/vrfAttachments/query"
	var rejectWrites, createAccepted atomic.Bool
	var unexpectedWrites atomic.Int32
	var ownedID atomic.Int64
	proxy := vrfsAcceptanceProxy(t, cfg, func(w http.ResponseWriter, req *http.Request) bool {
		path := req.URL.EscapedPath()
		if !strings.HasPrefix(path, "/api/v1/manage/fabrics/") || req.Method == http.MethodGet || path == queryPath && req.Method == http.MethodPost {
			return false
		}
		var scope struct {
			VRFs     []vrfsDefinitionResponse `json:"vrfs"`
			VRFNames []string                 `json:"vrfNames"`
		}
		body, err := io.ReadAll(req.Body)
		valid := !rejectWrites.Load() && req.Method == http.MethodPost && err == nil && json.Unmarshal(body, &scope) == nil
		if valid {
			switch path {
			case createPath:
				valid = !createAccepted.Load() && len(scope.VRFs) == 1 && scope.VRFs[0].VRFName == retained &&
					scope.VRFs[0].FabricName == fabric && scope.VRFs[0].CoreData.Description == description
			case removePath:
				valid = ownedID.Load() != 0 && slices.Equal(scope.VRFNames, []string{retained})
			default:
				valid = false
			}
		}
		if !valid {
			unexpectedWrites.Add(1)
			http.Error(w, "null-definition fixture blocked an unexpected mutation", http.StatusBadRequest)
			return true
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		return false
	}, func(resp *http.Response) error {
		if resp.StatusCode != http.StatusMultiStatus || resp.Request.Method != http.MethodPost || resp.Request.URL.EscapedPath() != createPath {
			return nil
		}
		return mutateVRFsProxyJSON(resp, func(envelope map[string]any) error {
			results, _ := envelope["results"].([]any)
			if len(results) == 1 {
				result, _ := results[0].(map[string]any)
				if result["vrfName"] == retained && result["status"] == "success" {
					if id, ok := result["vrfId"].(float64); ok && id > 0 && id == float64(int64(id)) {
						ownedID.CompareAndSwap(0, int64(id))
					}
					createAccepted.Store(true)
				}
			}
			return nil
		})
	})
	t.Setenv("TF_VAR_nd_url", proxy.URL)
	t.Setenv("TF_VAR_nd_insecure", "true")

	checkRetained := func(_ *terraform.State) error {
		actual, err := readVRFDefinitionForTest(client, fabric, retained)
		if err != nil {
			return err
		}
		if !createAccepted.Load() || actual.FabricName != fabric || actual.VRFName != retained || actual.CoreData.Description != description ||
			actual.VRFID == nil || *actual.VRFID < 1 {
			return fmt.Errorf("null-definition fixture received an unexpected baseline definition")
		}
		ownedID.CompareAndSwap(0, *actual.VRFID)
		if *actual.VRFID != ownedID.Load() {
			return fmt.Errorf("null-definition fixture received a different baseline VRF ID")
		}
		return nil
	}
	endInvalidPhase := func() {
		rejectWrites.Store(false)
		if attempted := unexpectedWrites.Load(); attempted != 0 {
			t.Fatalf("null-definition validation attempted %d unexpected ND writes", attempted)
		}
		if err := checkVRFsAbsent(client, fabric, invalid)(nil); err != nil {
			t.Fatal(err)
		}
	}
	var stepCount int
	render := func(target, field string, model *resource_vrfs.NDFCVrfsModel) string {
		return vrfsConfigForStep(t, &stepCount, map[string]string{
			"RscName": "definition_crud", "UseProviderVariables": "true",
			"VrfHostExpressionName": target, "VrfHostExpressionField": field, "VrfHostExpressionValue": "true",
		}, model)
	}
	baselineModel := vrfsDefinitionModel(fabric, map[string]string{retained: description})
	if !helper.UpdateVrf(&baselineModel, retained, func(vrf *resource_vrfs.NDFCVrfsValue) { vrf.Deploy = true }) {
		t.Fatal("failed to enable deployment policy for the retained definition")
	}
	baseline := render("", "", baselineModel)
	literalNull := render(invalid, "vrf_null", vrfsDefinitionModel(fabric, map[string]string{invalid: "Invalid definition"}))
	computeNullOnCreate := render(invalid, "vrf_object_null", vrfsDefinitionModel(fabric, map[string]string{retained: "Unapplied description", invalid: "Invalid definition"}))
	computeNullOnUpdate := render(retained, "vrf_object_null", baselineModel)
	checkBaseline := resource.ComposeTestCheckFunc(checkRetained,
		resource.TestCheckResourceAttr(vrfsAcceptanceResourceName, "vrfs."+retained+".deploy", "true"))
	expectNull := regexp.MustCompile(vrfsWrappedDiagnosticPattern("VRF values must be known objects."))
	computedPlan := func(target string, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectUnknownValue("terraform_data.vrf_host_validation", tfjsonpath.New("output")),
			plancheck.ExpectUnknownValue(vrfsAcceptanceResourceName, tfjsonpath.New("vrfs").AtMapKey(target)),
			plancheck.ExpectResourceAction(vrfsAcceptanceResourceName, action),
		}}
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t, "vrfs")
			if err := checkVRFsAbsent(client, fabric, retained, invalid)(nil); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if !createAccepted.Load() {
					return
				}
				if err := checkRetained(nil); err != nil {
					if !errors.Is(err, ndapi.ErrNotFound) {
						t.Errorf("cannot verify ownership of null-definition fixture %q for cleanup: %v", retained, err)
					}
					return
				}
				removeVRFDefinitionsForTest(t, client, fabric, retained)
			})
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkVRFsAbsent(client, fabric, retained, invalid),
		Steps: []resource.TestStep{
			{PreConfig: func() { rejectWrites.Store(true) }, Config: literalNull, PlanOnly: true, ExpectError: expectNull},
			{
				Config:           computeNullOnCreate,
				ConfigPlanChecks: computedPlan(invalid, plancheck.ResourceActionCreate),
				ExpectError:      expectNull,
			},
			{PreConfig: endInvalidPhase, Config: baseline, Check: checkBaseline},
			{
				PreConfig:        func() { rejectWrites.Store(true) },
				Config:           computeNullOnUpdate,
				ConfigPlanChecks: computedPlan(retained, plancheck.ResourceActionUpdate),
				ExpectError:      expectNull,
			},
			{PreConfig: endInvalidPhase, Config: baseline, Check: checkBaseline},
			{Config: baseline, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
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
		{unknownEmptyBGPPair, regexp.MustCompile("(?i)(at least 1|must not be empty|`bgp_password` must not be empty)")},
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
			ExpectError: regexp.MustCompile("(?i)(at least 1|must not be empty|`bgp_password` must not be empty)"),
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

func checkVRFsImportState(fabricName string, expectedAttachments map[string][]string, names ...string) resource.ImportStateCheckFunc {
	return checkVRFsImportStateValues(fabricName, expectedAttachments, "", "", names...)
}

func checkVRFsImportStateWithCredential(fabricName, name, password, passwordType string) resource.ImportStateCheckFunc {
	return checkVRFsImportStateValues(fabricName, nil, password, passwordType, name)
}

func checkVRFsImportStateValues(fabricName string, expectedAttachments map[string][]string, expectedPassword, expectedPasswordType string, names ...string) resource.ImportStateCheckFunc {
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
			if state.Attributes[prefix+".deploy"] != "false" {
				return fmt.Errorf("expected imported VRF %q to have deploy=false", name)
			}
			attachmentPrefix := prefix + ".attach_list."
			expectedSwitches := expectedAttachments[name]
			count := state.Attributes[attachmentPrefix+"%"]
			if count == "" {
				count = "0"
			}
			if count != strconv.Itoa(len(expectedSwitches)) {
				return fmt.Errorf("expected imported VRF %q to have %d attachments, got %s", name, len(expectedSwitches), count)
			}
			for _, switchID := range expectedSwitches {
				switchPrefix := attachmentPrefix + switchID + "."
				if state.Attributes[switchPrefix+"attached"] != "true" {
					return fmt.Errorf("expected imported VRF %q to be attached to switch %q", name, switchID)
				}
				if _, exists := state.Attributes[switchPrefix+"freeform_config"]; exists {
					return fmt.Errorf("expected imported VRF %q switch %q to have null freeform_config", name, switchID)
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
	var outOfSync []string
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
		case "outOfSync":
			outOfSync = append(outOfSync, switchID)
		default:
			return nil, fmt.Errorf("VRF acceptance switch %q has unsupported config sync status %q", switchID, status.ConfigSyncStatus)
		}
		pendingAPI := inventory.SetOperation(api.OpGetSwitchPendingConfig).WithSerial(url.PathEscape(switchID))
		pending, err := pendingAPI.Get(opts.Mods(nil)...)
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
	if len(outOfSync) != 0 {
		return nil, fmt.Errorf("VRF acceptance switches %q still report outOfSync after refreshing pending configuration", outOfSync)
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
		if response.CoreData.InterfaceDescription != "" {
			return fmt.Errorf("VRF %q no-VLAN readback retained an interface description", name)
		}
		return nil
	}
}

func checkVRFVLANBacked(client *nd.Client, fabricName, name string, expectedVLAN int64, expectedInterfaceDescription ...string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		response, err := readVRFDefinitionForTest(client, fabricName, name)
		if err != nil {
			return err
		}
		if response.FabricData.L3VNIWithoutVLAN == nil || *response.FabricData.L3VNIWithoutVLAN ||
			response.VLANID == nil || *response.VLANID != expectedVLAN {
			return fmt.Errorf("VRF %q VLAN-backed readback did not match configured intent", name)
		}
		if len(expectedInterfaceDescription) != 0 && response.CoreData.InterfaceDescription != expectedInterfaceDescription[0] {
			return fmt.Errorf("VRF %q `interface_description` readback did not match configured intent", name)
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
	cleanupVRFTestFixtures(t, client, fabricName, names, switchIDs)
}

func cleanupVRFTestFixtures(t *testing.T, client *nd.Client, fabricName string, names, switchIDs []string) {
	t.Helper()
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

func TestAccVrfsResourceAttachmentFabricSafety(t *testing.T) {
	testAccResourceAttachmentFabricSafety(t, "vrf", false)
}

func TestAccVrfsResourceAttachmentFabricRollback(t *testing.T) {
	testAccResourceAttachmentFabricSafety(t, "vrf", true)
}

func TestAccVrfsResourceDefinitionRemovalRetry(t *testing.T) {
	testAccDefinitionRemovalRetry(t, "vrf")
}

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
