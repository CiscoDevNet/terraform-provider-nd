// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package testing

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/template"
	"time"

	"terraform-provider-nd/internal/infra/resource_backup"
	"terraform-provider-nd/internal/infra/resource_change_control"
	"terraform-provider-nd/internal/infra/resource_local_user"
	"terraform-provider-nd/internal/infra/resource_multi_cluster_connectivity"
	"terraform-provider-nd/internal/infra/resource_tenant"
	"terraform-provider-nd/internal/infra/resource_tenant_domain"
	"terraform-provider-nd/internal/manage/resource_config_deploy"
	"terraform-provider-nd/internal/manage/resource_fabric_aci"
	"terraform-provider-nd/internal/manage/resource_fabric_common"
	"terraform-provider-nd/internal/manage/resource_interface_common"
	"terraform-provider-nd/internal/manage/resource_inventory_switch"
	"terraform-provider-nd/internal/manage/resource_networks"
	"terraform-provider-nd/internal/manage/resource_policy"
	"terraform-provider-nd/internal/manage/resource_vpc_pair"
	"terraform-provider-nd/internal/manage/resource_vrfs"
)

// FabricTestResource pairs a fabric model with the template metadata needed
// by GetTFConfigWithSingleResource to select the correct .gotmpl template.
type FabricTestResource struct {
	TemplateName string
	TemplateKey  string
	Model        *resource_fabric_common.NDFCFabricCommonModel
}

// VxlanResource wraps a fabric model for VXLAN template dispatch.
func VxlanResource(m *resource_fabric_common.NDFCFabricCommonModel) *FabricTestResource {
	return &FabricTestResource{TemplateName: "ND_FABRIC_VXLAN_RSC", TemplateKey: "FabricVxlan", Model: m}
}

// EbgpResource wraps a fabric model for eBGP template dispatch.
func EbgpResource(m *resource_fabric_common.NDFCFabricCommonModel) *FabricTestResource {
	return &FabricTestResource{TemplateName: "ND_FABRIC_VXLAN_EBGP_RSC", TemplateKey: "FabricEbgp", Model: m}
}

// IbgpResource wraps a fabric model for iBGP template dispatch.
func IbgpResource(m *resource_fabric_common.NDFCFabricCommonModel) *FabricTestResource {
	return &FabricTestResource{TemplateName: "ND_FABRIC_VXLAN_IBGP_RSC", TemplateKey: "FabricIbgp", Model: m}
}

// ExternalResource wraps a fabric model for External Connectivity template dispatch.
func ExternalResource(m *resource_fabric_common.NDFCFabricCommonModel) *FabricTestResource {
	return &FabricTestResource{TemplateName: "ND_FABRIC_EXTERNAL_RSC", TemplateKey: "FabricExternal", Model: m}
}

var testOutputDir string

func init() {
	ts := time.Now().Format("2006_01_02_15-04-05")
	testOutputDir = filepath.Join("/tmp", fmt.Sprintf("tftest_%s", ts))
}

// GetTFConfigWithSingleResource generates a complete Terraform HCL config string
// from Go model objects using .gotmpl templates.
//
// Parameters:
//   - tt: test step name (used for snapshot filename)
//   - cfg: provider config map with keys: User, Password, Host, Insecure, RscType, RscName
//   - rscs: slice of resource or datasource test model pointers
//   - out: output pointer that receives the generated HCL string
func GetTFConfigWithSingleResource(tt string, cfg map[string]string, rscs []interface{}, out **string) {
	// Find the directory containing templates (same directory as this file)
	_, filename, _, _ := runtime.Caller(0)
	tmplDir := filepath.Dir(filename)

	// Load all .gotmpl files
	tmplFiles, err := filepath.Glob(filepath.Join(tmplDir, "*.gotmpl"))
	if err != nil || len(tmplFiles) == 0 {
		panic(fmt.Sprintf("Failed to find .gotmpl files in %s: %v", tmplDir, err))
	}

	// Custom template functions
	functions := template.FuncMap{
		"add": func(a, b int) int { return a + b },
		"deref_bool": func(a *bool) bool {
			if a == nil {
				return false
			}
			return *a
		},
		"deref_int64": func(a *int64) int64 {
			if a == nil {
				return 0
			}
			return *a
		},
		"deref_float64": func(a *float64) float64 {
			if a == nil {
				return 0
			}
			return *a
		},
		"trimSuffix": func(s, suffix string) string {
			return strings.TrimSuffix(s, suffix)
		},
		"quote_list": func(items []string) string {
			quoted := make([]string, 0, len(items))
			for _, item := range items {
				quoted = append(quoted, fmt.Sprintf("%q", item))
			}
			return fmt.Sprintf("[%s]", strings.Join(quoted, ", "))
		},
	}

	// Parse all templates
	t, err := template.New("").Funcs(functions).ParseFiles(tmplFiles...)
	if err != nil {
		panic(fmt.Sprintf("Failed to parse templates: %v", err))
	}

	var output bytes.Buffer

	// Note: We do NOT render the HEADER (required_providers) block because
	// ProtoV6ProviderFactories injects the provider directly. Including
	// required_providers causes "Inconsistent dependency lock file" errors.

	// Execute the ND provider template. UseProviderVariables is deliberately
	// opt-in so existing acceptance modules retain their current rendering.
	// Modules that enable it keep controller credentials out of the HCL debug
	// snapshots written by this package and provide values through TF_VAR_*.
	providerTemplate := "ND"
	if cfg["UseProviderVariables"] == "true" {
		providerTemplate = "ND_VARIABLES"
	}
	providerArgs := map[string]string{
		"User":     cfg["User"],
		"Password": cfg["Password"],
		"Host":     cfg["Host"],
		"Insecure": cfg["Insecure"],
	}
	err = t.ExecuteTemplate(&output, providerTemplate, providerArgs)
	if err != nil {
		panic(fmt.Sprintf("Failed to execute %s template: %v", providerTemplate, err))
	}

	// Split resource names by comma
	rscNames := strings.Split(cfg["RscName"], ",")

	// Split DependsOn by semicolon to support per-resource depends_on.
	// If a single value is provided, all inventory switch resources share it.
	// If multiple values are provided (semicolon-separated), each inventory
	// switch resource gets the corresponding entry by index.
	var dependsOnList []string
	if dep, ok := cfg["DependsOn"]; ok && dep != "" {
		dependsOnList = strings.Split(dep, ";")
		for i := range dependsOnList {
			dependsOnList[i] = strings.TrimSpace(dependsOnList[i])
		}
	}

	// Execute resource-specific and datasource-specific templates
	invSwitchIdx := 0
	for i, rsc := range rscs {
		args := make(map[string]interface{})
		rscName := ""
		if i < len(rscNames) {
			rscName = strings.TrimSpace(rscNames[i])
		}

		switch v := rsc.(type) {
		case *FabricGroupVxlanAciTestResource:
			args["FabricGroupVxlanAci"] = v.Model
			args["RscName"] = rscName
			args["RenderEmptyRouteServerCollection"] = v.RenderEmptyRouteServerCollection
			args["AdditionalAttributes"] = v.AdditionalAttributes
			err = t.ExecuteTemplate(&output, "ND_FABRIC_GROUP_VXLAN_ACI_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_FABRIC_GROUP_VXLAN_ACI_RSC template: %v", err))
			}

		case *FabricGroupVxlanAciDataSourceTestData:
			err = t.ExecuteTemplate(&output, "ND_FABRIC_GROUP_VXLAN_ACI_DS", v)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_FABRIC_GROUP_VXLAN_ACI_DS template: %v", err))
			}

		case *FabricTestResource:
			args[v.TemplateKey] = v.Model
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, v.TemplateName, args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute %s template: %v", v.TemplateName, err))
			}

		case *resource_inventory_switch.NDFCInventorySwitchModel:
			args["InventorySwitch"] = v
			args["RscName"] = rscName
			// Assign per-resource depends_on
			if len(dependsOnList) > 0 {
				idx := invSwitchIdx
				if idx >= len(dependsOnList) {
					idx = len(dependsOnList) - 1
				}
				if dependsOnList[idx] != "" {
					args["DependsOn"] = dependsOnList[idx]
				}
			}
			invSwitchIdx++
			err = t.ExecuteTemplate(&output, "ND_INVENTORY_SWITCH_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_INVENTORY_SWITCH_RSC template: %v", err))
			}

		case *resource_vpc_pair.NDFCVpcPairModel:
			args["VpcPair"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_VPC_PAIR_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_VPC_PAIR_RSC template: %v", err))
			}

		// Acceptance-only dispatch shared by the VRF test scenarios.
		case *resource_vrfs.NDFCVrfsModel:
			args["Vrfs"] = v
			args["RscName"] = rscName
			// An immutable-ID test supplies the changed VNI after reading ND.
			args["VrfIdFromVariable"] = cfg["VrfIdFromVariable"]
			// VRF validation tests use named template switches so their HCL is
			// still produced by the shared acceptance-test renderer.
			args["VrfHostExpressionField"] = cfg["VrfHostExpressionField"]
			args["VrfHostExpressionName"] = cfg["VrfHostExpressionName"]
			args["VrfHostExpressionSelector"] = cfg["VrfHostExpressionSelector"]
			args["VrfHostExpressionValue"] = cfg["VrfHostExpressionValue"]
			args["VrfExplicitEmptyField"] = cfg["VrfExplicitEmptyField"]
			args["VrfExplicitEmptyName"] = cfg["VrfExplicitEmptyName"]
			args["OmitEmptyVrfFreeformConfig"] = cfg["OmitEmptyVrfFreeformConfig"] == "true"
			err = t.ExecuteTemplate(&output, "ND_VRFS_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_VRFS_RSC template: %v", err))
			}

		case *resource_policy.NDFCPolicyModel:
			args["Policy"] = v
			args["RscName"] = rscName
			if i < len(dependsOnList) && dependsOnList[i] != "" {
				args["DependsOn"] = dependsOnList[i]
			}
			err = t.ExecuteTemplate(&output, "ND_POLICY_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_POLICY_RSC template: %v", err))
			}

		case *resource_networks.NDFCNetworksModel:
			args["Networks"] = v
			args["RscName"] = rscName
			args["DependsOn"] = cfg["NetworksDependsOn"]
			args["NetworkVrfFromExpression"] = cfg["NetworkVrfFromExpression"]
			args["NetworkAttachmentSelectorFromExpression"] = cfg["NetworkAttachmentSelectorFromExpression"]
			args["NetworkAttachmentSelectorExpressionValue"] = cfg["NetworkAttachmentSelectorExpressionValue"]
			args["NetworkExplicitEmptyName"] = cfg["NetworkExplicitEmptyName"]
			args["NetworkExplicitEmptyField"] = cfg["NetworkExplicitEmptyField"]
			err = t.ExecuteTemplate(&output, "ND_NETWORKS_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_NETWORKS_RSC template: %v", err))
			}

		case *resource_local_user.NDFCLocalUserModel:
			args["LocalUser"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_LOCAL_USER_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_LOCAL_USER_RSC template: %v", err))
			}

		case *resource_tenant.NDFCTenantModel:
			args["Tenant"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_TENANT_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_TENANT_RSC template: %v", err))
			}

		case *LocalUserDataSourceTestData:
			args["LocalUserDataSource"] = v
			err = t.ExecuteTemplate(&output, "ND_LOCAL_USER_DS", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_LOCAL_USER_DS template: %v", err))
			}

		case *FabricAciDataSourceTestData:
			args["FabricAciDataSource"] = v
			err = t.ExecuteTemplate(&output, "ND_FABRIC_ACI_DS", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_FABRIC_ACI_DS template: %v", err))
			}

		case *TenantDataSourceTestData:
			args["TenantDataSource"] = v
			err = t.ExecuteTemplate(&output, "ND_TENANT_DS", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_TENANT_DS template: %v", err))
			}

		case *SwitchConfigDataSourceTestData:
			args["SwitchConfigDataSource"] = v
			err = t.ExecuteTemplate(&output, "ND_SWITCH_CONFIG_DS", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_SWITCH_CONFIG_DS template: %v", err))
			}

		case *DeployHistoryDataSourceTestData:
			args["DeployHistoryDataSource"] = v
			err = t.ExecuteTemplate(&output, "ND_DEPLOY_HISTORY_DS", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_DEPLOY_HISTORY_DS template: %v", err))
			}

		case *InterfaceDataSourceTestData:
			args["InterfaceDataSource"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_INTERFACE_DS", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_INTERFACE_DS template: %v", err))
			}

		case *resource_multi_cluster_connectivity.NDFCMultiClusterConnectivityModel:
			args["MultiClusterConnectivity"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_MULTI_CLUSTER_CONNECTIVITY_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_MULTI_CLUSTER_CONNECTIVITY_RSC template: %v", err))
			}

		case *resource_tenant_domain.NDFCTenantDomainModel:
			args["TenantDomain"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_TENANT_DOMAIN_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_TENANT_DOMAIN_RSC template: %v", err))
			}

		case *TenantDomainTestResource:
			args["TenantDomain"] = v.Model
			args["RscName"] = rscName
			args["DependsOn"] = v.DependsOn
			err = t.ExecuteTemplate(&output, "ND_TENANT_DOMAIN_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_TENANT_DOMAIN_RSC template: %v", err))
			}

		case *TenantDomainDataSourceTestData:
			args["TenantDomainDataSource"] = v
			err = t.ExecuteTemplate(&output, "ND_TENANT_DOMAIN_DS", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_TENANT_DOMAIN_DS template: %v", err))
			}

		case *resource_backup.NDFCBackupModel:
			args["Backup"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_BACKUP_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_BACKUP_RSC template: %v", err))
			}

		case *resource_change_control.NDFCChangeControlModel:
			args["ChangeControl"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_CHANGE_CONTROL_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_CHANGE_CONTROL_RSC template: %v", err))
			}

		case *ChangeControlDataSourceTestData:
			args["ChangeControlDataSource"] = v
			err = t.ExecuteTemplate(&output, "ND_CHANGE_CONTROL_DS", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_CHANGE_CONTROL_DS template: %v", err))
			}

		case *NDFCRemoteStorageLocationTestData:
			args["RemoteStorage"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_REMOTE_STORAGE_LOCATION_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_REMOTE_STORAGE_LOCATION_RSC template: %v", err))
			}

		case *RemoteStorageLocationDataSourceTestData:
			args["RemoteStorageLocationDataSource"] = v
			err = t.ExecuteTemplate(&output, "ND_REMOTE_STORAGE_LOCATION_DS", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_REMOTE_STORAGE_LOCATION_DS template: %v", err))
			}

		case *resource_config_deploy.NDFCConfigDeployModel:
			args["ConfigDeploy"] = v
			args["RscName"] = rscName
			if len(dependsOnList) > 0 {
				// Config deploy depends on the last entry (typically the inventory switch)
				idx := len(dependsOnList) - 1
				if dependsOnList[idx] != "" {
					args["DependsOn"] = dependsOnList[idx]
				}
			}
			err = t.ExecuteTemplate(&output, "ND_CONFIG_DEPLOY_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_CONFIG_DEPLOY_RSC template: %v", err))
			}

		case *resource_fabric_aci.NDFCFabricAciModel:
			args["FabricAci"] = v
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_FABRIC_ACI_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_FABRIC_ACI_RSC template: %v", err))
			}

		case *InterfacePortChannelTestResource:
			args["InterfacePortChannel"] = v.Model
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_INTERFACE_PORT_CHANNEL_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_INTERFACE_PORT_CHANNEL_RSC template: %v", err))
			}

		case *resource_interface_common.NDFCInterfaceCommonModel:
			args["InterfaceEthernet"] = v
			args["RscName"] = rscName
			args["RscType"] = cfg["RscType"]
			err = t.ExecuteTemplate(&output, "ND_INTERFACE_ETHERNET_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_INTERFACE_ETHERNET_RSC template: %v", err))
			}

		case *InterfaceLoopbackTestResource:
			args["InterfaceLoopback"] = v.Model
			args["RscName"] = rscName
			err = t.ExecuteTemplate(&output, "ND_INTERFACE_LOOPBACK_RSC", args)
			if err != nil {
				panic(fmt.Sprintf("Failed to execute ND_INTERFACE_LOOPBACK_RSC template: %v", err))
			}

		default:
			panic(fmt.Sprintf("Unknown resource type: %T", rsc))
		}
	}

	result := output.String()
	*out = &result

	// Write snapshot to temp directory for debugging.
	// Logging of the snapshot path / rendered HCL is deferred to the test
	// step's PreConfig hook (see LogStep) so it appears next to the actual
	// API calls instead of all at once at test setup time.
	writeSnapshot(tt, result)
}

// writeSnapshot writes the generated HCL to a temp file for post-test debugging.
// Returns the absolute path of the snapshot file. Errors are logged but not
// fatal; an empty string is returned when the snapshot could not be written.
func writeSnapshot(testName, content string) {
	if err := os.MkdirAll(testOutputDir, 0755); err != nil {
		log.Printf("Warning: failed to create snapshot dir %s: %v", testOutputDir, err)
		return
	}

	// Sanitize test name for filename
	safeName := strings.ReplaceAll(testName, "/", "_")
	safeName = strings.ReplaceAll(safeName, " ", "_")
	filePath := SnapshotPath(testName)

	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		log.Printf("Warning: failed to write snapshot %s: %v", filePath, err)
		return
	}
}

// SnapshotPath returns the file path that writeSnapshot would use for the
// given test/step name. Tests may call this from PreConfig to log the path
// next to the actual API execution.
func SnapshotPath(testName string) string {
	safeName := strings.ReplaceAll(testName, "/", "_")
	safeName = strings.ReplaceAll(safeName, " ", "_")
	return filepath.Join(testOutputDir, safeName+".tf")
}
