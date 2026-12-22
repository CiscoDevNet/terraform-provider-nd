// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_networks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/registry"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type networkOperationStatsContextKey struct{}

type networkOperationStats struct {
	created      int
	updated      int
	replaced     int
	removed      int
	rolledBack   int
	attached     int
	detached     int
	deployed     int
	pairs        int
	imported     int
	failures     int
	updatedNames map[string]struct{}
}

func withNetworkOperationStats(ctx context.Context) (context.Context, *networkOperationStats) {
	stats := &networkOperationStats{}
	return context.WithValue(ctx, networkOperationStatsContextKey{}, stats), stats
}

func recordNetworkOperationStat(ctx context.Context, field string, amount int) {
	stats, ok := ctx.Value(networkOperationStatsContextKey{}).(*networkOperationStats)
	if !ok || stats == nil || amount <= 0 {
		return
	}
	switch field {
	case "created":
		stats.created += amount
	case "updated":
		stats.updated += amount
	case "replaced":
		stats.replaced += amount
	case "removed":
		stats.removed += amount
	case "rolled_back":
		stats.rolledBack += amount
	case "attached":
		stats.attached += amount
	case "detached":
		stats.detached += amount
	case "deployed":
		stats.deployed += amount
	case "pairs":
		stats.pairs += amount
	case "imported":
		stats.imported += amount
	case "failures":
		stats.failures += amount
	}
}

func recordNetworkUpdatedNetwork(ctx context.Context, name string) {
	stats, ok := ctx.Value(networkOperationStatsContextKey{}).(*networkOperationStats)
	if !ok || stats == nil || name == "" {
		return
	}
	if stats.updatedNames == nil {
		stats.updatedNames = make(map[string]struct{})
	}
	if _, exists := stats.updatedNames[name]; exists {
		return
	}
	stats.updatedNames[name] = struct{}{}
	stats.updated++
}

func (stats *networkOperationStats) summary() map[string]int {
	return map[string]int{
		"created_count": stats.created, "updated_count": stats.updated, "replaced_count": stats.replaced,
		"removed_count": stats.removed, "rolled_back_count": stats.rolledBack, "pair_count": stats.pairs,
		"attached_count": stats.attached, "detached_count": stats.detached, "deployed_count": stats.deployed,
		"imported_count": stats.imported, "failure_count": stats.failures,
	}
}

const (
	ModuleKey               = "manage"
	resourceLogName         = "nd_networks"
	maxFabricNameCharacters = 64
)

var networkNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var (
	_ resource.Resource                   = &networksResource{}
	_ resource.ResourceWithConfigure      = &networksResource{}
	_ resource.ResourceWithModifyPlan     = &networksResource{}
	_ resource.ResourceWithValidateConfig = &networksResource{}
	_ resource.ResourceWithImportState    = &networksResource{}
)

func NewNetworksResource() resource.Resource {
	return &networksResource{}
}

type networksResource struct {
	manageClient *manage.NexusDashboardManage
}

func (r *networksResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_networks"
}

func (r *networksResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = NetworksResourceSchema(ctx)
}

func (r *networksResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(registry.ClientProvider)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected registry.ClientProvider, got %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	module := client.GetModule(ModuleKey)
	if module == nil {
		resp.Diagnostics.AddError("Manage Module Not Found", "The manage module was not registered with the provider.")
		return
	}
	manageClient, ok := module.(*manage.NexusDashboardManage)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Manage Module Type", fmt.Sprintf("Expected *manage.NexusDashboardManage, got %T.", module))
		return
	}
	r.manageClient = manageClient
}

func (r *networksResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config NetworksModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateNetworksConfig(ctx, config, &resp.Diagnostics)
}

func (r *networksResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var config, plan, state NetworksModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if config.Networks.IsUnknown() || plan.Networks.IsUnknown() {
		return
	}
	retryRecord, err := readNetworkDeployRetryRecord(ctx, req.Private)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Private Network Retry State", err.Error())
		return
	}
	selectorRecord, err := readNetworkSelectorIdentityRecord(ctx, req.Private)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Private Network Selector State", err.Error())
		return
	}
	for _, pair := range retryRecord.Pairs {
		if switchID, found := selectorIdentityLookup(selectorRecord, pair.NetworkName, pair.Selector); found && switchID != pair.SwitchID {
			resp.Diagnostics.AddError("Inconsistent Private Network Identity", fmt.Sprintf("Retry state for Network %q selector %q conflicts with its canonical switch identity.", pair.NetworkName, pair.Selector))
			return
		}
	}
	configured, err := terraformNetworkValues(ctx, config)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Network Configuration", err.Error())
		return
	}
	planned, err := terraformNetworkValues(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Network Plan", err.Error())
		return
	}
	prior := make(map[string]NetworksValue)
	if !req.State.Raw.IsNull() {
		prior, err = terraformNetworkValues(ctx, state)
		if err != nil {
			resp.Diagnostics.AddError("Invalid Network State", err.Error())
			return
		}
		if err := validateDeployPolicyTransition(config, state, configured, prior); err != nil {
			resp.Diagnostics.AddError("Network Deployment Policy Cannot Be Disabled", err.Error())
			return
		}
	}
	ctx = networksLogContext(ctx, config.FabricName.ValueString())
	changed := false
	for _, name := range slices.Sorted(maps.Keys(configured)) {
		configuredValue := configured[name]
		plannedValue, ok := planned[name]
		if !ok || !knownObject(configuredValue) || !knownObject(plannedValue) {
			continue
		}
		previous, hadPrevious := prior[name]
		basePath := path.Root("networks").AtMapKey(name)
		change := identityChange{}
		if hadPrevious {
			var err error
			change, err = classifyIdentityChange(ctx, configuredValue, previous)
			if err != nil {
				resp.Diagnostics.AddAttributeError(basePath, "Invalid Network State", err.Error())
			}
		}
		updated, networkChanged := planNetwork(ctx, name, configuredValue, plannedValue, previous, hadPrevious, change.Replace, selectorRecord, r.manageClient, config.FabricName.ValueString(), basePath, &resp.Diagnostics)
		definitionWillWrite := change.Replace || hadPrevious && networkDefinitionNeedsUpdate(name, configuredValue, previous)
		if definitionWillWrite {
			networkChanged = planComputedNetworkDefinitionAfterWrite(configuredValue, &updated) || networkChanged
		}
		if networkChanged {
			planned[name] = updated
			changed = true
		}
		if !hadPrevious {
			continue
		}
		deploySelected := deployEnabled(plan.Deploy) || deployEnabled(updated.Deploy)
		addIdentityChangeWarnings(name, change, configuredValue, previous, deploySelected, basePath, &resp.Diagnostics)
		if change.Replace || change.VRFChange {
			tflog.Debug(ctx, "Planned nd_networks identity change", map[string]any{
				"network_name": name,
				"replacement":  change.Replace,
				"vrf_change":   change.VRFChange,
			})
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	networks, diagnostics := types.MapValueFrom(ctx, NetworksValue{}.Type(ctx), planned)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.Networks = networks
	retryChanged, err := markNetworkRetryPlan(ctx, &plan, retryRecord)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Network Deploy Retry Plan", err.Error())
		return
	}
	changed = changed || retryChanged
	if !changed {
		return
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func (r *networksResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config NetworksModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !req.Config.Raw.IsFullyKnown() {
		resp.Diagnostics.AddError("Unresolved Network Configuration", "All Network configuration values must resolve before writing to Nexus Dashboard.")
		return
	}
	// ValidateConfig and ModifyPlan can receive unknown expressions during
	// planning. Re-run the generated schema validators and every cross-field
	// rule after apply resolves them, before any controller request.
	validateResolvedNetworksSchema(ctx, req.Config, config, &resp.Diagnostics)
	validateNetworksConfig(ctx, config, &resp.Diagnostics)
	validateNetworksEffectiveRules(ctx, config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx = networksLogContext(ctx, config.FabricName.ValueString())
	ctx, operationStats := withNetworkOperationStats(ctx)
	tflog.Debug(ctx, "Creating nd_networks")
	started := time.Now()
	summaryCounts := newNetworkSummaryCounts()
	defer func() {
		summaryCounts = operationStats.summary()
		if resp.Diagnostics.HasError() {
			summaryCounts["failure_count"] = max(1, summaryCounts["failure_count"])
		}
		logNetworkOperationSummary(ctx, "create", started, !resp.Diagnostics.HasError(), len(plan.Networks.Elements()), summaryCounts)
	}()
	retry := networkDeployRetryRecord{Version: networkDeployRetryVersion}
	selectorRecord := networkSelectorIdentityRecord{Version: networkSelectorVersion}
	originalSelectorRecord := selectorRecord
	state, err := r.createNetworks(ctx, plan, config, &retry, &selectorRecord)
	if state != nil {
		values, valuesErr := terraformNetworkValues(ctx, *state)
		if valuesErr != nil {
			selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
			resp.Diagnostics.AddError("Unable to Reconcile Network Selector Identity", valuesErr.Error())
		} else {
			pairs, pairsErr := r.resolveNetworkAttachments(ctx, config.FabricName.ValueString(), values, true, selectorRecord)
			if pairsErr == nil {
				selectorRecord = authoritativeSelectorIdentityRecord(pairs)
			} else {
				selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
				resp.Diagnostics.AddError("Unable to Reconcile Network Selector Identity", pairsErr.Error())
			}
		}
	} else if err != nil {
		selectorRecord = originalSelectorRecord
	}
	if state != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
	resp.Diagnostics.Append(writeNetworkDeployRetryRecord(ctx, resp.Private, retry)...)
	if selectorErr := writeNetworkSelectorIdentityRecord(ctx, resp.Private, selectorRecord); selectorErr != nil {
		resp.Diagnostics.AddError("Unable to Save Network Selector Identity", selectorErr.Error())
	}
	if err != nil {
		var warnings []string
		err, warnings = unwrapNetworkWarnings(err)
		for _, warning := range warnings {
			resp.Diagnostics.AddWarning("Pending VRF Changes May Be Applied", warning)
		}
		var deployFailure *networkDeployOnlyFailure
		if errors.As(err, &deployFailure) {
			// First Create reports deploy-only non-convergence as a warning and
			// persists its retry scope; the operation summary must reflect that
			// warning outcome rather than a failed lifecycle action.
			operationStats.failures = 0
			resp.Diagnostics.AddWarning("Network Deployment Did Not Converge", deployFailure.Error())
		} else if err != nil && !addNetworkVRFPrerequisiteDiagnostic(&resp.Diagnostics, err) {
			resp.Diagnostics.AddError("Unable to Create Networks", err.Error())
		}
	}
}

func (r *networksResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state NetworksModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx = networksLogContext(ctx, state.FabricName.ValueString())
	selectorRecord, err := readNetworkSelectorIdentityRecord(ctx, req.Private)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Private Network Selector State", err.Error())
		return
	}
	initialImportRead, err := readNetworkInitialImportMarker(ctx, req.Private)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Network Import State", err.Error())
		return
	}
	var refreshed *NetworksModel
	var remove bool
	var warnings []string
	if initialImportRead {
		previous, readErr := terraformNetworkValues(ctx, state)
		if readErr == nil {
			refreshed, warnings, err = r.importNetworks(ctx, state.FabricName.ValueString(), slices.Sorted(maps.Keys(previous)), previous, selectorRecord)
			remove = err == nil && len(previous) > 0 && len(refreshed.Networks.Elements()) == 0
		} else {
			err = readErr
		}
	} else {
		refreshed, remove, warnings, err = r.readNetworksCollect(ctx, state, selectorRecord)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Networks", err.Error())
		return
	}
	for _, warning := range warnings {
		resp.Diagnostics.AddWarning("Foreign Case-Variant Network", warning)
	}
	if remove {
		resp.State.RemoveResource(ctx)
		if err := writeNetworkSelectorIdentityRecord(ctx, resp.Private, networkSelectorIdentityRecord{Version: networkSelectorVersion}); err != nil {
			resp.Diagnostics.AddError("Unable to Clear Network Selector Identity", err.Error())
		}
		if initialImportRead {
			if err := writeNetworkInitialImportMarker(ctx, resp.Private, false); err != nil {
				resp.Diagnostics.AddError("Unable to Clear Network Import State", err.Error())
			}
		}
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, refreshed)...)
	values, err := terraformNetworkValues(ctx, *refreshed)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Save Network Selector Identity", err.Error())
		return
	}
	pairs, err := r.resolveNetworkAttachments(ctx, state.FabricName.ValueString(), values, true, selectorRecord)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Save Network Selector Identity", err.Error())
		return
	}
	selectorRecord = authoritativeSelectorIdentityRecord(pairs)
	if err := writeNetworkSelectorIdentityRecord(ctx, resp.Private, selectorRecord); err != nil {
		resp.Diagnostics.AddError("Unable to Save Network Selector Identity", err.Error())
	}
	if initialImportRead && !resp.Diagnostics.HasError() {
		if err := writeNetworkInitialImportMarker(ctx, resp.Private, false); err != nil {
			resp.Diagnostics.AddError("Unable to Clear Network Import State", err.Error())
		}
	}
}

func (r *networksResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, config, state NetworksModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !req.Config.Raw.IsFullyKnown() {
		resp.Diagnostics.AddError("Unresolved Network Configuration", "All Network configuration values must resolve before writing to Nexus Dashboard.")
		return
	}
	// Values that were unknown during planning must pass the generated schema,
	// cross-field and deploy-policy rules once Terraform resolves them, before
	// any detach begins.
	validateResolvedNetworksSchema(ctx, req.Config, config, &resp.Diagnostics)
	validateNetworksConfig(ctx, config, &resp.Diagnostics)
	validateNetworksEffectiveRules(ctx, config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	configured, err := terraformNetworkValues(ctx, config)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Network Configuration", err.Error())
		return
	}
	prior, err := terraformNetworkValues(ctx, state)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Network State", err.Error())
		return
	}
	if err := validateDeployPolicyTransition(config, state, configured, prior); err != nil {
		resp.Diagnostics.AddError("Network Deployment Policy Cannot Be Disabled", err.Error())
		return
	}
	ctx = networksLogContext(ctx, config.FabricName.ValueString())
	ctx, operationStats := withNetworkOperationStats(ctx)
	tflog.Debug(ctx, "Updating nd_networks")
	started := time.Now()
	summaryCounts := newNetworkSummaryCounts()
	defer func() {
		summaryCounts = operationStats.summary()
		if resp.Diagnostics.HasError() {
			summaryCounts["failure_count"] = max(1, summaryCounts["failure_count"])
		}
		logNetworkOperationSummary(ctx, "update", started, !resp.Diagnostics.HasError(), len(plan.Networks.Elements()), summaryCounts)
	}()
	selectorRecord, err := readNetworkSelectorIdentityRecord(ctx, req.Private)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Private Network Selector State", err.Error())
		return
	}
	retry, err := readNetworkDeployRetryRecord(ctx, req.Private)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Private Network Retry State", err.Error())
		return
	}
	originalSelectorRecord := selectorRecord
	refreshed, err := r.updateNetworks(ctx, plan, config, state, &retry, &selectorRecord)
	if refreshed != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, refreshed)...)
		values, valuesErr := terraformNetworkValues(ctx, *refreshed)
		if valuesErr == nil {
			pairs, pairsErr := r.resolveNetworkAttachments(ctx, config.FabricName.ValueString(), values, true, selectorRecord)
			if pairsErr == nil {
				selectorRecord = authoritativeSelectorIdentityRecord(pairs)
			} else {
				selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
				resp.Diagnostics.AddError("Unable to Reconcile Network Selector Identity", pairsErr.Error())
			}
		} else {
			selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
			resp.Diagnostics.AddError("Unable to Reconcile Network Selector Identity", valuesErr.Error())
		}
	} else if err != nil {
		selectorRecord = originalSelectorRecord
	}
	resp.Diagnostics.Append(writeNetworkDeployRetryRecord(ctx, resp.Private, retry)...)
	if selectorErr := writeNetworkSelectorIdentityRecord(ctx, resp.Private, selectorRecord); selectorErr != nil {
		resp.Diagnostics.AddError("Unable to Save Network Selector Identity", selectorErr.Error())
	}
	if err != nil {
		var warnings []string
		err, warnings = unwrapNetworkWarnings(err)
		for _, warning := range warnings {
			resp.Diagnostics.AddWarning("Pending VRF Changes May Be Applied", warning)
		}
		if err != nil {
			var targetErr *networkRouteTargetClearError
			if errors.As(err, &targetErr) {
				resp.Diagnostics.AddAttributeError(targetErr.Path, targetErr.Summary, targetErr.Detail)
			} else if !addNetworkVRFPrerequisiteDiagnostic(&resp.Diagnostics, err) {
				resp.Diagnostics.AddError("Unable to Update Networks", err.Error())
			}
		}
	}
}

func addNetworkVRFPrerequisiteDiagnostic(diagnostics *diag.Diagnostics, err error) bool {
	var prerequisite *networkVRFPrerequisiteError
	if !errors.As(err, &prerequisite) {
		return false
	}
	summary := "Attach the VRF before attaching the Network"
	if prerequisite.deploy {
		summary = "Attach and deploy the VRF before deploying the Network"
	}
	pair := prerequisite.pair
	diagnostics.AddAttributeError(path.Root("networks").AtMapKey(pair.NetworkName).AtName("attachments").AtMapKey(pair.Selector), summary, prerequisite.Error())
	return true
}

func (r *networksResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state NetworksModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx = networksLogContext(ctx, state.FabricName.ValueString())
	ctx, operationStats := withNetworkOperationStats(ctx)
	tflog.Debug(ctx, "Deleting nd_networks")
	started := time.Now()
	summaryCounts := newNetworkSummaryCounts()
	defer func() {
		summaryCounts = operationStats.summary()
		if resp.Diagnostics.HasError() {
			summaryCounts["failure_count"] = max(1, summaryCounts["failure_count"])
		}
		logNetworkOperationSummary(ctx, "delete", started, !resp.Diagnostics.HasError(), len(state.Networks.Elements()), summaryCounts)
	}()
	selectorRecord, err := readNetworkSelectorIdentityRecord(ctx, req.Private)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Private Network Selector State", err.Error())
		return
	}
	survivors, err := r.deleteNetworks(ctx, state, selectorRecord)
	if survivors != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, survivors)...)
		values, valuesErr := terraformNetworkValues(ctx, *survivors)
		if valuesErr == nil {
			pairs, pairsErr := r.resolveNetworkAttachments(ctx, state.FabricName.ValueString(), values, true, selectorRecord)
			if pairsErr == nil {
				selectorRecord = authoritativeSelectorIdentityRecord(pairs)
			} else {
				selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
				resp.Diagnostics.AddError("Unable to Reconcile Network Selector Identity", pairsErr.Error())
			}
		} else {
			selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
			resp.Diagnostics.AddError("Unable to Reconcile Network Selector Identity", valuesErr.Error())
		}
	}
	if survivors == nil && err == nil {
		selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
	}
	if identityErr := writeNetworkSelectorIdentityRecord(ctx, resp.Private, selectorRecord); identityErr != nil {
		resp.Diagnostics.AddError("Unable to Save Network Selector Identity", identityErr.Error())
	}
	if err != nil {
		var warnings []string
		err, warnings = unwrapNetworkWarnings(err)
		for _, warning := range warnings {
			resp.Diagnostics.AddWarning("Network Cleanup Warning", warning)
		}
		if err != nil {
			resp.Diagnostics.AddError("Unable to Delete Networks", err.Error())
		}
	}
}

func (r *networksResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fabricName, names, err := parseNetworksImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Import Networks", err.Error())
		return
	}
	ctx = networksLogContext(ctx, fabricName)
	tflog.Debug(ctx, "Importing nd_networks", map[string]any{"network_count": len(names)})
	started := time.Now()
	summaryCounts := newNetworkSummaryCounts()
	ctx, operationStats := withNetworkOperationStats(ctx)
	defer func() {
		summaryCounts = operationStats.summary()
		if resp.Diagnostics.HasError() {
			summaryCounts["failure_count"] = max(1, summaryCounts["failure_count"])
		}
		logNetworkOperationSummary(ctx, "import", started, !resp.Diagnostics.HasError(), len(names), summaryCounts)
	}()
	state, _, err := r.importNetworks(ctx, fabricName, names, nil, networkSelectorIdentityRecord{Version: networkSelectorVersion})
	if err != nil {
		resp.Diagnostics.AddError("Unable to Import Networks", err.Error())
		return
	}
	values, err := terraformNetworkValues(ctx, *state)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Import Networks", err.Error())
		return
	}
	pairs, err := r.resolveNetworkAttachments(ctx, fabricName, values, true)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Save Network Selector Identity", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	recordNetworkOperationStat(ctx, "imported", len(values))
	if err := writeNetworkSelectorIdentityRecord(ctx, resp.Private, authoritativeSelectorIdentityRecord(pairs)); err != nil {
		resp.Diagnostics.AddError("Unable to Save Network Selector Identity", err.Error())
		return
	}
	if err := writeNetworkInitialImportMarker(ctx, resp.Private, true); err != nil {
		resp.Diagnostics.AddError("Unable to Save Network Import State", err.Error())
	}
}

// Every adapter and shared-runner line of one operation carries these fields
// and never a configured or returned field value.
func networksLogContext(ctx context.Context, fabricName string) context.Context {
	ctx = tflog.SetField(ctx, "fabric_name", fabricName)
	return tflog.SetField(ctx, "resource", resourceLogName)
}

func logNetworkOperationSummary(ctx context.Context, operation string, started time.Time, success bool, networkCount int, details ...map[string]int) {
	fields := map[string]any{
		"operation":      operation,
		"network_count":  networkCount,
		"elapsed_millis": time.Since(started).Milliseconds(),
		"success":        success,
	}
	if len(details) > 0 {
		for key, value := range details[0] {
			fields[key] = value
		}
	}
	tflog.Info(ctx, "Completed nd_networks operation", fields)
}

func newNetworkSummaryCounts() map[string]int {
	return map[string]int{"created_count": 0, "updated_count": 0, "replaced_count": 0, "removed_count": 0, "rolled_back_count": 0, "pair_count": 0, "attached_count": 0, "detached_count": 0, "deployed_count": 0, "failure_count": 0}
}

func networkModelPairCount(ctx context.Context, model NetworksModel) int {
	total, _, _ := networkModelPairStatusCounts(ctx, model)
	return total
}

func networkModelPairStatusCounts(ctx context.Context, model NetworksModel) (total, attached, deployed int) {
	values, err := terraformNetworkValues(ctx, model)
	if err != nil {
		return 0, 0, 0
	}
	for _, value := range values {
		attachments, err := terraformAttachmentValues(ctx, value)
		if err == nil {
			for _, attachment := range attachments {
				total++
				if isKnownBool(attachment.Attached) && attachment.Attached.ValueBool() {
					attached++
					if !attachment.AttachState.IsNull() && !attachment.AttachState.IsUnknown() && attachment.AttachState.ValueString() == "deployed" {
						deployed++
					}
				}
			}
		}
	}
	return total, attached, deployed
}

func validateNetworksConfig(ctx context.Context, config NetworksModel, diagnostics *diag.Diagnostics) {
	if config.Networks.IsNull() || config.Networks.IsUnknown() {
		return
	}
	values, err := terraformNetworkValues(ctx, config)
	if err != nil {
		diagnostics.AddAttributeError(path.Root("networks"), "Invalid Network Configuration", err.Error())
		return
	}
	names := slices.Sorted(maps.Keys(values))
	validateNetworkNameCase(names, diagnostics)
	rootDeploy := deployEnabled(config.Deploy)
	conflictingNetworks := make([]string, 0)
	for _, name := range names {
		if rootDeploy && deployEnabled(values[name].Deploy) {
			conflictingNetworks = append(conflictingNetworks, name)
		}
	}
	if len(conflictingNetworks) != 0 {
		diagnostics.AddAttributeError(path.Root("deploy"), "Conflicting Network Deploy Scopes", "root deploy=true cannot be combined with per-Network deploy=true.")
		for _, name := range conflictingNetworks {
			diagnostics.AddAttributeError(path.Root("networks").AtMapKey(name).AtName("deploy"), "Conflicting Network Deploy Scopes", "per-Network deploy=true cannot be combined with root deploy=true.")
		}
	}
	for _, name := range names {
		value := values[name]
		basePath := path.Root("networks").AtMapKey(name)
		if value.IsNull() {
			diagnostics.AddAttributeError(basePath, "Invalid Network Configuration", "Network values must be known objects.")
			continue
		}
		if value.IsUnknown() {
			continue
		}
		validateConfiguredGateway(name, 4, value.GatewayIpv4Address, value.SecondaryGatewayIpv4Addresses, basePath, diagnostics)
		validateConfiguredGateway(name, 6, value.GatewayIpv6Address, value.SecondaryGatewayIpv6Addresses, basePath, diagnostics)
		if value.Attachments.IsUnknown() {
			continue
		}
		attachments, err := terraformAttachmentValues(ctx, value)
		if err != nil {
			diagnostics.AddAttributeError(basePath.AtName("attachments"), "Invalid Network Attachment Configuration", err.Error())
			continue
		}
		for _, selector := range slices.Sorted(maps.Keys(attachments)) {
			attachment := attachments[selector]
			attachmentPath := basePath.AtName("attachments").AtMapKey(selector)
			if strings.TrimSpace(selector) == "" || strings.TrimSpace(selector) != selector {
				diagnostics.AddAttributeError(attachmentPath, "Invalid Network Attachment Selector", fmt.Sprintf("Network %q attachment selector %q must not be empty or contain leading or trailing whitespace.", name, selector))
			}
			if parsed := net.ParseIP(selector); parsed != nil && parsed.To4() == nil {
				diagnostics.AddAttributeError(attachmentPath, "Invalid Network Attachment Selector", fmt.Sprintf("Network %q attachment selector %q must be a switch serial number or management IPv4 address.", name, selector))
			}
			if attachment.IsNull() || attachment.IsUnknown() {
				diagnostics.AddAttributeError(attachmentPath, "Invalid Network Attachment Configuration", "Attachment values must be known objects.")
				continue
			}
			validateConfiguredAttachmentPorts(name, selector, attachment, attachmentPath, diagnostics)
		}
	}
}

func validateNetworkNameCase(names []string, diagnostics *diag.Diagnostics) {
	byFoldedName := make(map[string][]string)
	for _, name := range names {
		folded := strings.ToLower(name)
		byFoldedName[folded] = append(byFoldedName[folded], name)
	}
	for _, folded := range slices.Sorted(maps.Keys(byFoldedName)) {
		spellings := byFoldedName[folded]
		if len(spellings) < 2 {
			continue
		}
		sort.Strings(spellings)
		quoted := make([]string, len(spellings))
		for index, spelling := range spellings {
			quoted[index] = fmt.Sprintf("%q", spelling)
		}
		diagnostics.AddAttributeError(path.Root("networks"), "Duplicate Network Name", fmt.Sprintf("Network names %s differ only in letter case. Nexus Dashboard treats Network names case-insensitively, so each name must be unique regardless of letter case.", strings.Join(quoted, ", ")))
	}
}

func validateConfiguredGateway(name string, family int, gateway basetypes.StringValue, secondaries basetypes.SetValue, basePath path.Path, diagnostics *diag.Diagnostics) {
	if !isKnownString(gateway) || gateway.ValueString() != "" {
		return
	}
	entries, known := setStrings(secondaries)
	if !known || len(entries) == 0 {
		return
	}
	gatewayAttribute, secondaryAttribute := gatewayAttributes(family)
	diagnostics.AddAttributeError(basePath.AtName(gatewayAttribute), "Invalid Network Gateway Configuration", fmt.Sprintf("Network %q clears %s while %s is not empty. Clear both together, or keep the gateway, because %s.", name, gatewayAttribute, secondaryAttribute, secondaryGatewayReason(family)))
}

func gatewayAttributes(family int) (string, string) {
	if family == 6 {
		return "gateway_ipv6_address", "secondary_gateway_ipv6_addresses"
	}
	return "gateway_ipv4_address", "secondary_gateway_ipv4_addresses"
}

func secondaryGatewayReason(family int) string {
	if family == 6 {
		return "Nexus Dashboard would promote the first secondary IPv6 gateway to the gateway"
	}
	return "Nexus Dashboard rejects secondary IPv4 gateways without a gateway"
}

func validateConfiguredAttachmentPorts(name, selector string, attachment AttachmentsValue, attachmentPath path.Path, diagnostics *diag.Diagnostics) {
	switchEntries, switchKnown := setStrings(attachment.SwitchPorts)
	accessEntries, accessKnown := setStrings(attachment.AccessPorts)
	nativeEntries, nativeKnown := setStrings(attachment.NativeVlanPorts)
	switchPorts := parseEthernetPortSet(switchEntries)
	accessPorts := parseEthernetPortSet(accessEntries)
	nativePorts := parseEthernetPortSet(nativeEntries)
	for _, set := range []struct {
		attribute string
		ports     []ethernetPorts
	}{{"switch_ports", switchPorts}, {"access_ports", accessPorts}, {"native_vlan_ports", nativePorts}} {
		if overlap, found := firstOverlapWithin(set.ports); found {
			diagnostics.AddAttributeError(attachmentPath.AtName(set.attribute), "Overlapping Network Attachment Ports", fmt.Sprintf("Network %q attachment %q: %s entries %q and %q overlap at %s.", name, selector, set.attribute, overlap.Left, overlap.Right, overlap.Port))
		}
	}
	if switchKnown && accessKnown {
		reportSwitchAccessOverlap(name, selector, switchPorts, accessPorts, attachmentPath, diagnostics)
	}
	if nativeKnown && accessKnown {
		if overlap, found := firstOverlapAcross(nativePorts, accessPorts); found {
			diagnostics.AddAttributeError(attachmentPath.AtName("native_vlan_ports"), "Invalid Network Native VLAN Ports", fmt.Sprintf("Network %q attachment %q: native_vlan_ports entry %q includes access port %s from access_ports entry %q. Native VLAN ports must be trunk ports in switch_ports.", name, selector, overlap.Left, overlap.Port, overlap.Right))
		}
	}
	if nativeKnown && switchKnown {
		reportNativeOutsideSwitch(name, selector, nativePorts, switchPorts, attachmentPath, diagnostics)
	}
	if switchKnown && accessKnown && len(switchEntries)+len(accessEntries) == 0 {
		reportInstanceValuesWithoutPorts(name, selector, attachment, attachmentPath, diagnostics)
	}
}

func reportSwitchAccessOverlap(name, selector string, switchPorts, accessPorts []ethernetPorts, attachmentPath path.Path, diagnostics *diag.Diagnostics) {
	if overlap, found := firstOverlapAcross(switchPorts, accessPorts); found {
		diagnostics.AddAttributeError(attachmentPath.AtName("access_ports"), "Overlapping Network Attachment Ports", fmt.Sprintf("Network %q attachment %q: port %s is in switch_ports entry %q and access_ports entry %q. A port can be in only one of them.", name, selector, overlap.Port, overlap.Left, overlap.Right))
	}
}

func reportNativeOutsideSwitch(name, selector string, nativePorts, switchPorts []ethernetPorts, attachmentPath path.Path, diagnostics *diag.Diagnostics) {
	if entry, port, outside := firstPortOutside(nativePorts, switchPorts); outside {
		diagnostics.AddAttributeError(attachmentPath.AtName("native_vlan_ports"), "Invalid Network Native VLAN Ports", fmt.Sprintf("Network %q attachment %q: port %s of native_vlan_ports entry %q is not in switch_ports. Every native VLAN port must be a trunk port in switch_ports.", name, selector, port, entry))
	}
}

func reportInstanceValuesWithoutPorts(name, selector string, attachment AttachmentsValue, attachmentPath path.Path, diagnostics *diag.Diagnostics) {
	fields := make([]string, 0, 3)
	if isKnownBool(attachment.SviEnabled) {
		fields = append(fields, "svi_enabled")
	}
	if values, known := setStrings(attachment.RouteTargetImport); known && len(values) > 0 {
		fields = append(fields, "route_target_import")
	}
	if values, known := setStrings(attachment.RouteTargetExport); known && len(values) > 0 {
		fields = append(fields, "route_target_export")
	}
	if len(fields) == 0 {
		return
	}
	diagnostics.AddAttributeError(attachmentPath, "Attachment Instance Values Require Ports", fmt.Sprintf("Network %q attachment %q configures %s without any port in switch_ports or access_ports. Nexus Dashboard stores no attachment instance values without ports, so configure at least one port or remove these attributes.", name, selector, strings.Join(fields, ", ")))
}

// validateNetworksEffectiveRules runs cross-field rules after expressions
// resolve, before Create or Update submits any request.
func validateNetworksEffectiveRules(ctx context.Context, config NetworksModel, diagnostics *diag.Diagnostics) {
	if config.Networks.IsNull() || config.Networks.IsUnknown() {
		return
	}
	configured, err := terraformNetworkValues(ctx, config)
	if err != nil {
		diagnostics.AddAttributeError(path.Root("networks"), "Invalid Network Configuration", err.Error())
		return
	}
	for _, name := range slices.Sorted(maps.Keys(configured)) {
		value := configured[name]
		if !knownObject(value) {
			continue
		}
		basePath := path.Root("networks").AtMapKey(name)
		validateEffectiveGateway(name, 4, value.GatewayIpv4Address, value.SecondaryGatewayIpv4Addresses, basePath, diagnostics)
		validateEffectiveGateway(name, 6, value.GatewayIpv6Address, value.SecondaryGatewayIpv6Addresses, basePath, diagnostics)
		if value.Attachments.IsUnknown() {
			continue
		}
		attachments, err := terraformAttachmentValues(ctx, value)
		if err != nil {
			diagnostics.AddAttributeError(basePath.AtName("attachments"), "Invalid Network Attachment Configuration", err.Error())
			continue
		}
		for _, selector := range slices.Sorted(maps.Keys(attachments)) {
			attachment := attachments[selector]
			if attachment.IsNull() || attachment.IsUnknown() {
				continue
			}
			ports := resolveAttachmentPorts(attachment)
			validateEffectiveAttachment(name, selector, attachment, ports, basePath.AtName("attachments").AtMapKey(selector), diagnostics)
		}
	}
}

// Non-empty secondary gateways require a primary gateway after this apply.
func validateEffectiveGateway(name string, family int, gateway basetypes.StringValue, secondaries basetypes.SetValue, basePath path.Path, diagnostics *diag.Diagnostics) {
	if !gateway.IsNull() {
		return
	}
	entries, known := setStrings(secondaries)
	if !known || len(entries) == 0 {
		return
	}
	gatewayAttribute, secondaryAttribute := gatewayAttributes(family)
	diagnostics.AddAttributeError(basePath.AtName(secondaryAttribute), "Invalid Network Gateway Configuration", fmt.Sprintf("Network %q configures %s but has no %s. Configure %s, because %s.", name, secondaryAttribute, gatewayAttribute, gatewayAttribute, secondaryGatewayReason(family)))
}

// effectiveSet is a port set as the next apply writes it: the configured
// entries, or the prior state's entries when the configuration is null.
type effectiveSet struct {
	Entries    []string
	Known      bool
	Configured bool
}

type attachmentPorts struct {
	Switch effectiveSet
	Access effectiveSet
	Native effectiveSet
}

func resolveEffectiveSet(configured basetypes.SetValue) effectiveSet {
	if configured.IsUnknown() {
		return effectiveSet{}
	}
	if !configured.IsNull() {
		entries, known := setStrings(configured)
		return effectiveSet{Entries: entries, Known: known, Configured: true}
	}
	return effectiveSet{Known: true}
}

// Null port sets relinquish their override and therefore have no effective
// ports. Clearing native_vlan_ports emits nativeVlan=false for retained
// trunk ports.
func resolveAttachmentPorts(configured AttachmentsValue) attachmentPorts {
	return attachmentPorts{
		Switch: resolveEffectiveSet(configured.SwitchPorts),
		Access: resolveEffectiveSet(configured.AccessPorts),
		Native: resolveEffectiveSet(configured.NativeVlanPorts),
	}
}

// The rules here cover combinations where at least one set comes from prior
// state or is null without prior state; validateConfiguredAttachmentPorts
// covers sets that are all configured.
func validateEffectiveAttachment(name, selector string, configured AttachmentsValue, ports attachmentPorts, attachmentPath path.Path, diagnostics *diag.Diagnostics) {
	if ports.Switch.Known && ports.Access.Known && !(ports.Switch.Configured && ports.Access.Configured) &&
		len(ports.Switch.Entries)+len(ports.Access.Entries) == 0 {
		reportInstanceValuesWithoutPorts(name, selector, configured, attachmentPath, diagnostics)
	}
	if ports.Native.Configured && ports.Native.Known && ports.Switch.Known && !ports.Switch.Configured {
		reportNativeOutsideSwitch(name, selector, parseEthernetPortSet(ports.Native.Entries), parseEthernetPortSet(ports.Switch.Entries), attachmentPath, diagnostics)
	}
	if ports.Switch.Known && ports.Access.Known && ports.Switch.Configured != ports.Access.Configured {
		reportSwitchAccessOverlap(name, selector, parseEthernetPortSet(ports.Switch.Entries), parseEthernetPortSet(ports.Access.Entries), attachmentPath, diagnostics)
	}
}

// planNetwork checks plan-time constraints and retained attachment recovery.
func planNetwork(ctx context.Context, name string, configured, planned, previous NetworksValue, hadPrevious, replacing bool, identities networkSelectorIdentityRecord, manageClient *manage.NexusDashboardManage, fabricName string, basePath path.Path, diagnostics *diag.Diagnostics) (NetworksValue, bool) {
	changed := false
	validateEffectiveGateway(name, 4, configured.GatewayIpv4Address, configured.SecondaryGatewayIpv4Addresses, basePath, diagnostics)
	validateEffectiveGateway(name, 6, configured.GatewayIpv6Address, configured.SecondaryGatewayIpv6Addresses, basePath, diagnostics)

	if configured.Attachments.IsUnknown() {
		return planned, changed
	}
	configuredAttachments, err := terraformAttachmentValues(ctx, configured)
	if err != nil {
		diagnostics.AddAttributeError(basePath.AtName("attachments"), "Invalid Network Attachment Configuration", err.Error())
		return planned, changed
	}
	if len(configuredAttachments) == 0 || planned.Attachments.IsNull() || planned.Attachments.IsUnknown() {
		return planned, changed
	}
	var plannedAttachments map[string]AttachmentsValue
	if decodeDiagnostics := planned.Attachments.ElementsAs(ctx, &plannedAttachments, false); decodeDiagnostics.HasError() {
		diagnostics.AddAttributeError(basePath.AtName("attachments"), "Invalid Network Plan", "The planned attachment map could not be decoded.")
		return planned, changed
	}
	priorAttachments := make(map[string]AttachmentsValue)
	if hadPrevious {
		priorAttachments, err = terraformAttachmentValues(ctx, previous)
		if err != nil {
			diagnostics.AddAttributeError(basePath.AtName("attachments"), "Invalid Network State", err.Error())
			return planned, changed
		}
	}
	attachmentsChanged := false
	for _, selector := range slices.Sorted(maps.Keys(configuredAttachments)) {
		configuredAttachment := configuredAttachments[selector]
		plannedAttachment, ok := plannedAttachments[selector]
		if !ok || configuredAttachment.IsNull() || configuredAttachment.IsUnknown() || plannedAttachment.IsNull() || plannedAttachment.IsUnknown() {
			continue
		}
		previousAttachment, hasPreviousAttachment := priorAttachments[selector]
		if hasPreviousAttachment && !replacing {
			addRouteTargetClearDiagnostics(name, selector, configuredAttachment, previousAttachment, basePath, diagnostics)
		} else if hadPrevious && !replacing && manageClient != nil && manageClient.SwitchDB != nil {
			// A selector alias can change between plans. Use the persisted
			// selector-to-serial record when possible so clearing a populated
			// target is still rejected before Terraform submits writes.
			serial, found := selectorIdentityLookup(identities, name, selector)
			if !found && net.ParseIP(selector) == nil {
				serial, found = selector, true
			}
			if !found {
				serial, found = manageClient.SwitchDB.ResolveVXLANSerial(ctx, fabricName, selector, true)
			}
			if found {
				if oldAttachment, present := priorAttachments[serial]; present {
					addRouteTargetClearDiagnostics(name, selector, configuredAttachment, oldAttachment, basePath, diagnostics)
				} else if oldSelector, oldFound := selectorForNetworkSerial(identities, name, serial); oldFound {
					if oldAttachment, present := priorAttachments[oldSelector]; present {
						addRouteTargetClearDiagnostics(name, selector, configuredAttachment, oldAttachment, basePath, diagnostics)
					}
				}
			}
		}
		ports := resolveAttachmentPorts(configuredAttachment)
		validateEffectiveAttachment(name, selector, configuredAttachment, ports, basePath.AtName("attachments").AtMapKey(selector), diagnostics)
		updated, attachmentChanged := planAttachment(plannedAttachment, previousAttachment, hasPreviousAttachment)
		if attachmentChanged {
			plannedAttachments[selector] = updated
			attachmentsChanged = true
		}
	}
	if !attachmentsChanged {
		return planned, changed
	}
	attachments, mapDiagnostics := types.MapValueFrom(ctx, AttachmentsValue{}.Type(ctx), plannedAttachments)
	diagnostics.Append(mapDiagnostics...)
	if mapDiagnostics.HasError() {
		return planned, changed
	}
	planned.Attachments = attachments
	return planned, true
}

// A config-complete definition write can change computed controller values
// omitted from HCL. Leave those values unknown in the plan and let the exact
// post-write read supply state instead of synthesizing defaults.
func planComputedNetworkDefinitionAfterWrite(configured NetworksValue, planned *NetworksValue) bool {
	changed := false
	if configured.ArpSuppression.IsNull() && !planned.ArpSuppression.IsUnknown() {
		planned.ArpSuppression = types.BoolUnknown()
		changed = true
	}
	if configured.DisplayName.IsNull() && !planned.DisplayName.IsUnknown() {
		planned.DisplayName = types.StringUnknown()
		changed = true
	}
	if configured.GatewayOnBorder.IsNull() && !planned.GatewayOnBorder.IsUnknown() {
		planned.GatewayOnBorder = types.BoolUnknown()
		changed = true
	}
	if configured.IgmpVersion.IsNull() && !planned.IgmpVersion.IsUnknown() {
		planned.IgmpVersion = types.Int64Unknown()
		changed = true
	}
	if configured.MulticastGroup.IsNull() && !planned.MulticastGroup.IsUnknown() {
		planned.MulticastGroup = types.StringUnknown()
		changed = true
	}
	if configured.Netflow.IsNull() && !planned.Netflow.IsUnknown() {
		planned.Netflow = types.BoolUnknown()
		changed = true
	}
	if configured.NetworkId.IsNull() && !planned.NetworkId.IsUnknown() {
		planned.NetworkId = types.Int64Unknown()
		changed = true
	}
	if configured.Trm.IsNull() && !planned.Trm.IsUnknown() {
		planned.Trm = types.BoolUnknown()
		changed = true
	}
	if configured.VlanId.IsNull() && !planned.VlanId.IsUnknown() {
		planned.VlanId = types.Int64Unknown()
		changed = true
	}
	if !planned.NetworkStatus.IsUnknown() {
		planned.NetworkStatus = types.StringUnknown()
		changed = true
	}
	return changed
}

func addRouteTargetClearDiagnostics(name, selector string, desired, previous AttachmentsValue, basePath path.Path, diagnostics *diag.Diagnostics) {
	for _, field := range []struct {
		name string
		want basetypes.SetValue
		old  basetypes.SetValue
	}{{"route_target_import", desired.RouteTargetImport, previous.RouteTargetImport}, {"route_target_export", desired.RouteTargetExport, previous.RouteTargetExport}} {
		if field.want.IsUnknown() || !field.want.IsNull() && len(field.want.Elements()) != 0 {
			continue
		}
		targetErr := newNetworkRouteTargetClearError(name, selector, field.name, field.old)
		if targetErr == nil {
			continue
		}
		diagnostics.AddAttributeError(basePath.AtName("attachments").AtMapKey(selector).AtName(field.name), targetErr.Summary, targetErr.Detail)
	}
}

type networkRouteTargetClearError struct {
	Path    path.Path
	Summary string
	Detail  string
}

func (e *networkRouteTargetClearError) Error() string { return e.Detail }

func newNetworkRouteTargetClearError(name, selector, field string, previous basetypes.SetValue) *networkRouteTargetClearError {
	oldValues, known := setStrings(previous)
	if !known || len(oldValues) == 0 {
		return nil
	}
	verb := "import"
	if field == "route_target_export" {
		verb = "export"
	}
	detail := fmt.Sprintf("Network %q attachment %q cannot clear %s in place. Nexus Dashboard retains the configured %s route targets. Keep %s configured with its current values, or remove the attachment if you intend to detach this Network from the switch.", name, selector, field, verb, field)
	return &networkRouteTargetClearError{Path: path.Root("networks").AtMapKey(name).AtName("attachments").AtMapKey(selector).AtName(field), Summary: "Cannot clear Network attachment route target", Detail: detail}
}

// planAttachment retains the provider-owned status fields when a desired
// attachment reappears while an earlier detach is still converging.
func planAttachment(planned, previous AttachmentsValue, hasPrevious bool) (AttachmentsValue, bool) {
	changed := false
	if hasPrevious && hasUnfinishedDetach(previous) {
		// The selector is desired again, but ND has already detached it.
		planned.Attached = types.BoolValue(true)
		planned.AttachState = types.StringUnknown()
		planned.SwitchName = types.StringUnknown()
		planned.Vlan = types.Int64Unknown()
		changed = true
	}
	return planned, changed
}

func hasUnfinishedDetach(attachment AttachmentsValue) bool {
	return isKnownBool(attachment.Attached) && !attachment.Attached.ValueBool() &&
		isKnownString(attachment.AttachState) && attachment.AttachState.ValueString() != "notApplicable"
}

type identityChange struct {
	Replace        bool
	ReplaceReasons []string
	VRFChange      bool
}

// A network_id change always replaces the Network. A definition vlan_id
// change replaces it only while state holds an attached or unfinished
// attachment, because ND would not move existing attachments to the new VLAN.
// Configuring exactly the allocated network_id in state is no change.
func classifyIdentityChange(ctx context.Context, configured, previous NetworksValue) (identityChange, error) {
	var change identityChange
	if isKnownInt64(configured.NetworkId) && (!isKnownInt64(previous.NetworkId) || configured.NetworkId.ValueInt64() != previous.NetworkId.ValueInt64()) {
		change.Replace = true
		change.ReplaceReasons = append(change.ReplaceReasons, "network_id")
	}
	if isKnownInt64(configured.VlanId) && (!isKnownInt64(previous.VlanId) || configured.VlanId.ValueInt64() != previous.VlanId.ValueInt64()) {
		attached, err := hasStateAttachments(ctx, previous)
		if err != nil {
			return change, err
		}
		if attached {
			change.Replace = true
			change.ReplaceReasons = append(change.ReplaceReasons, "vlan_id")
		}
	}
	if isKnownString(configured.VrfName) && isKnownString(previous.VrfName) && configured.VrfName.ValueString() != previous.VrfName.ValueString() {
		change.VRFChange = true
	}
	return change, nil
}

func hasStateAttachments(ctx context.Context, previous NetworksValue) (bool, error) {
	attachments, err := terraformAttachmentValues(ctx, previous)
	if err != nil {
		return false, err
	}
	for _, attachment := range attachments {
		if isKnownBool(attachment.Attached) && attachment.Attached.ValueBool() || hasUnfinishedDetach(attachment) {
			return true, nil
		}
	}
	return false, nil
}

func addIdentityChangeWarnings(name string, change identityChange, configured, previous NetworksValue, deploySelected bool, basePath path.Path, diagnostics *diag.Diagnostics) {
	if change.Replace {
		detail := fmt.Sprintf("Changing %s replaces Network %q within this resource: it is detached from every switch, cleaned up and removed, then recreated with the same name, reattached and deployed under the deploy policy, with a traffic interruption on its switches.", strings.Join(change.ReplaceReasons, " and "), name)
		if !deploySelected {
			detail += " Neither deploy control selects this Network, so the mandatory cleanup still removes its switch configuration and the reattached attachments stay pending: traffic stays interrupted until a later deploy."
		}
		diagnostics.AddAttributeWarning(basePath, "Network Will Be Replaced", detail)
	}
	if change.VRFChange {
		detail := fmt.Sprintf("Changing vrf_name of Network %q from %q to %q updates it in place: its SVI moves from the old VRF to the new one when the Network's attachments are redeployed.", name, previous.VrfName.ValueString(), configured.VrfName.ValueString())
		if !deploySelected {
			detail += " Neither deploy control selects this Network, so the SVI stays in the old VRF until a later deploy."
		}
		diagnostics.AddAttributeWarning(basePath.AtName("vrf_name"), "Network VRF Will Change", detail)
	}
}

func validateDeployPolicyTransition(config, state NetworksModel, configured, prior map[string]NetworksValue) error {
	if config.Deploy.IsUnknown() || deployEnabled(config.Deploy) {
		// Root deployment covers any previously enabled per-Network scope.
		return nil
	}
	rootDisabled := deployEnabled(state.Deploy)
	if rootDisabled {
		for _, current := range configured {
			if current.IsUnknown() || current.Deploy.IsUnknown() || deployEnabled(current.Deploy) {
				rootDisabled = false
				break
			}
		}
	}
	disabledNetworks := make([]string, 0)
	for name, previous := range prior {
		current, remainsManaged := configured[name]
		if !remainsManaged || current.IsNull() || current.IsUnknown() || current.Deploy.IsUnknown() || !deployEnabled(previous.Deploy) {
			continue
		}
		if !deployEnabled(current.Deploy) {
			disabledNetworks = append(disabledNetworks, name)
		}
	}
	if !rootDisabled && len(disabledNetworks) == 0 {
		return nil
	}
	sort.Strings(disabledNetworks)
	controls := make([]string, 0, 2)
	if rootDisabled {
		controls = append(controls, "`deploy`")
	}
	if len(disabledNetworks) != 0 {
		for _, name := range disabledNetworks {
			controls = append(controls, fmt.Sprintf("`networks[%q].deploy`", name))
		}
	}
	return fmt.Errorf(
		"%s cannot change from true to false without enabling deployment at the other level. Keep the control true, or remove entries from `attachments` to detach them",
		strings.Join(controls, " and "),
	)
}

func deployEnabled(value basetypes.BoolValue) bool {
	return isKnownBool(value) && value.ValueBool()
}

func terraformNetworkValues(ctx context.Context, model NetworksModel) (map[string]NetworksValue, error) {
	values := make(map[string]NetworksValue)
	if model.Networks.IsNull() {
		return values, nil
	}
	if model.Networks.IsUnknown() {
		return nil, fmt.Errorf("Network map is unknown")
	}
	diagnostics := model.Networks.ElementsAs(ctx, &values, false)
	if diagnostics.HasError() {
		return nil, fmt.Errorf("Network map could not be decoded")
	}
	return values, nil
}

func terraformAttachmentValues(ctx context.Context, value NetworksValue) (map[string]AttachmentsValue, error) {
	attachments := make(map[string]AttachmentsValue)
	if value.Attachments.IsNull() {
		return attachments, nil
	}
	if value.Attachments.IsUnknown() {
		return nil, fmt.Errorf("attachment map is unknown")
	}
	diagnostics := value.Attachments.ElementsAs(ctx, &attachments, false)
	if diagnostics.HasError() {
		return nil, fmt.Errorf("attachment map could not be decoded")
	}
	return attachments, nil
}

func knownObject(value NetworksValue) bool {
	return !value.IsNull() && !value.IsUnknown()
}

// setStrings returns the sorted elements of a known set, or false while the
// set or any element is null or unknown.
func setStrings(value basetypes.SetValue) ([]string, bool) {
	if value.IsNull() || value.IsUnknown() {
		return nil, false
	}
	entries := make([]string, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		text, ok := element.(basetypes.StringValue)
		if !ok || text.IsNull() || text.IsUnknown() {
			return nil, false
		}
		entries = append(entries, text.ValueString())
	}
	slices.Sort(entries)
	return entries, true
}

func stringValues(entries []string) []attr.Value {
	values := make([]attr.Value, len(entries))
	for index, entry := range entries {
		values[index] = types.StringValue(entry)
	}
	return values
}

func isKnownBool(value basetypes.BoolValue) bool {
	return !value.IsNull() && !value.IsUnknown()
}

func isKnownInt64(value basetypes.Int64Value) bool {
	return !value.IsNull() && !value.IsUnknown()
}

func isKnownString(value basetypes.StringValue) bool {
	return !value.IsNull() && !value.IsUnknown()
}

// Terraform can leave expression-backed configuration unknown during schema
// validation and resolve it only when Create or Update begins. Re-run the
// validators from the generated schema against those resolved values so YAML
// remains the single source of truth and no invalid value reaches ND.
func validateResolvedNetworksSchema(ctx context.Context, config tfsdk.Config, model NetworksModel, diagnostics *diag.Diagnostics) {
	definition := NetworksResourceSchema(ctx)
	validateResolvedNetworksAttribute(ctx, config, definition.Attributes["fabric_name"], model.FabricName, path.Root("fabric_name"), diagnostics)
	validateResolvedNetworksAttribute(ctx, config, definition.Attributes["networks"], model.Networks, path.Root("networks"), diagnostics)
}

func validateResolvedNetworksAttribute(ctx context.Context, config tfsdk.Config, definition resourceschema.Attribute, value attr.Value, attributePath path.Path, diagnostics *diag.Diagnostics) {
	switch typed := definition.(type) {
	case resourceschema.StringAttribute:
		configured, ok := value.(basetypes.StringValue)
		if !ok {
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved Network Configuration", fmt.Sprintf("Expected a string value, got %T.", value))
			return
		}
		for _, schemaValidator := range typed.Validators {
			response := &validator.StringResponse{}
			schemaValidator.ValidateString(ctx, validator.StringRequest{
				Path: attributePath, PathExpression: attributePath.Expression(), Config: config, ConfigValue: configured,
			}, response)
			diagnostics.Append(response.Diagnostics...)
		}
	case resourceschema.Int64Attribute:
		configured, ok := value.(basetypes.Int64Value)
		if !ok {
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved Network Configuration", fmt.Sprintf("Expected an integer value, got %T.", value))
			return
		}
		for _, schemaValidator := range typed.Validators {
			response := &validator.Int64Response{}
			schemaValidator.ValidateInt64(ctx, validator.Int64Request{
				Path: attributePath, PathExpression: attributePath.Expression(), Config: config, ConfigValue: configured,
			}, response)
			diagnostics.Append(response.Diagnostics...)
		}
	case resourceschema.BoolAttribute:
		configured, ok := value.(basetypes.BoolValue)
		if !ok {
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved Network Configuration", fmt.Sprintf("Expected a boolean value, got %T.", value))
			return
		}
		for _, schemaValidator := range typed.Validators {
			response := &validator.BoolResponse{}
			schemaValidator.ValidateBool(ctx, validator.BoolRequest{
				Path: attributePath, PathExpression: attributePath.Expression(), Config: config, ConfigValue: configured,
			}, response)
			diagnostics.Append(response.Diagnostics...)
		}
	case resourceschema.SetAttribute:
		configured, ok := value.(basetypes.SetValue)
		if !ok {
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved Network Configuration", fmt.Sprintf("Expected a set value, got %T.", value))
			return
		}
		for _, schemaValidator := range typed.Validators {
			response := &validator.SetResponse{}
			schemaValidator.ValidateSet(ctx, validator.SetRequest{
				Path: attributePath, PathExpression: attributePath.Expression(), Config: config, ConfigValue: configured,
			}, response)
			diagnostics.Append(response.Diagnostics...)
		}
	case resourceschema.ListNestedAttribute:
		configured, ok := value.(basetypes.ListValue)
		if !ok {
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved Network Configuration", fmt.Sprintf("Expected a list value, got %T.", value))
			return
		}
		for _, schemaValidator := range typed.Validators {
			response := &validator.ListResponse{}
			schemaValidator.ValidateList(ctx, validator.ListRequest{
				Path: attributePath, PathExpression: attributePath.Expression(), Config: config, ConfigValue: configured,
			}, response)
			diagnostics.Append(response.Diagnostics...)
		}
		if configured.IsNull() || configured.IsUnknown() {
			return
		}
		for index, element := range configured.Elements() {
			validateResolvedNestedObject(ctx, config, typed.NestedObject.Attributes, element, attributePath.AtListIndex(index), diagnostics)
		}
	case resourceschema.MapNestedAttribute:
		configured, ok := value.(basetypes.MapValue)
		if !ok {
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved Network Configuration", fmt.Sprintf("Expected a map value, got %T.", value))
			return
		}
		for _, schemaValidator := range typed.Validators {
			response := &validator.MapResponse{}
			schemaValidator.ValidateMap(ctx, validator.MapRequest{
				Path: attributePath, PathExpression: attributePath.Expression(), Config: config, ConfigValue: configured,
			}, response)
			diagnostics.Append(response.Diagnostics...)
		}
		if configured.IsNull() || configured.IsUnknown() {
			return
		}
		for _, key := range slices.Sorted(maps.Keys(configured.Elements())) {
			validateResolvedNestedObject(ctx, config, typed.NestedObject.Attributes, configured.Elements()[key], attributePath.AtMapKey(key), diagnostics)
		}
	}
}

func validateResolvedNestedObject(ctx context.Context, config tfsdk.Config, definitions map[string]resourceschema.Attribute, element attr.Value, attributePath path.Path, diagnostics *diag.Diagnostics) {
	object, ok := element.(basetypes.ObjectValuable)
	if !ok {
		diagnostics.AddAttributeError(attributePath, "Invalid Resolved Network Configuration", fmt.Sprintf("Expected an object value, got %T.", element))
		return
	}
	objectValue, objectDiagnostics := object.ToObjectValue(ctx)
	diagnostics.Append(objectDiagnostics...)
	if objectDiagnostics.HasError() || objectValue.IsNull() || objectValue.IsUnknown() {
		return
	}
	attributes := objectValue.Attributes()
	for _, name := range slices.Sorted(maps.Keys(definitions)) {
		nestedValue, exists := attributes[name]
		if !exists {
			continue
		}
		validateResolvedNetworksAttribute(ctx, config, definitions[name], nestedValue, attributePath.AtName(name), diagnostics)
	}
}

// parseNetworksImportID accepts FABRIC/[NET_A,NET_B] with canonical percent
// encoding, or the literal JSON {"fabric_name":"FABRIC","networks":[...]}.
func parseNetworksImportID(id string) (string, []string, error) {
	var fabricName string
	var names []string
	var err error
	if strings.HasPrefix(strings.TrimSpace(id), "{") {
		fabricName, names, err = decodeLiteralNetworksImportID(id)
	} else {
		fabricName, names, err = decodeBracketedNetworksImportID(id)
	}
	if err != nil {
		return "", nil, err
	}
	if len(names) == 0 {
		return "", nil, fmt.Errorf("import requires at least one Network name")
	}
	if err := validateNetworksIdentity(fabricName, names); err != nil {
		return "", nil, err
	}
	sort.Strings(names)
	return fabricName, names, nil
}

func decodeLiteralNetworksImportID(id string) (string, []string, error) {
	if !utf8.ValidString(id) || !json.Valid([]byte(id)) {
		return "", nil, fmt.Errorf("invalid Network import JSON: expected an object with fabric_name and networks")
	}
	decoder := json.NewDecoder(strings.NewReader(id))
	if _, err := decoder.Token(); err != nil {
		return "", nil, fmt.Errorf("invalid Network import JSON: %w", err)
	}
	var fabricName *string
	var names []string
	seen := make(map[json.Token]bool, 2)
	for decoder.More() {
		field, err := decoder.Token()
		if err != nil {
			return "", nil, fmt.Errorf("invalid Network import JSON: %w", err)
		}
		if seen[field] {
			return "", nil, fmt.Errorf("invalid Network import JSON: duplicate field %q", field)
		}
		seen[field] = true
		switch field {
		case "fabric_name":
			err = decoder.Decode(&fabricName)
		case "networks":
			err = decoder.Decode(&names)
		default:
			return "", nil, fmt.Errorf("invalid Network import JSON: unknown field %q", field)
		}
		if err != nil {
			return "", nil, fmt.Errorf("invalid Network import JSON field %q: %w", field, err)
		}
	}
	if fabricName == nil || names == nil {
		return "", nil, fmt.Errorf("invalid Network import JSON: fabric_name and networks are required")
	}
	return *fabricName, names, nil
}

func decodeBracketedNetworksImportID(id string) (string, []string, error) {
	separator := strings.Index(id, "/[")
	if separator <= 0 || !strings.HasSuffix(id, "]") {
		return "", nil, fmt.Errorf("invalid Network import ID: expected <fabric>/[<network-name>,...] or JSON with fabric_name and networks")
	}
	fabricName, err := decodeIdentityComponent(id[:separator])
	if err != nil {
		return "", nil, fmt.Errorf("invalid fabric name encoding: %w", err)
	}
	encodedNames := id[separator+2 : len(id)-1]
	if encodedNames == "" {
		return fabricName, []string{}, nil
	}
	parts := strings.Split(encodedNames, ",")
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		name, err := decodeIdentityComponent(part)
		if err != nil {
			return "", nil, fmt.Errorf("invalid Network name encoding: %w", err)
		}
		names = append(names, name)
	}
	return fabricName, names, nil
}

func validateNetworksIdentity(fabricName string, names []string) error {
	if err := validateIdentityComponent("fabric name", fabricName, maxFabricNameCharacters); err != nil {
		return err
	}
	seen := make(map[string]string, len(names))
	for _, name := range names {
		if !networkNamePattern.MatchString(name) {
			return fmt.Errorf("Network name %q must be 1 to 64 letters, digits, underscores, or hyphens", name)
		}
		folded := strings.ToLower(name)
		if previous, exists := seen[folded]; exists {
			if previous == name {
				return fmt.Errorf("Network names must be unique: %q is repeated", name)
			}
			return fmt.Errorf("Network names %q and %q differ only in letter case; Nexus Dashboard treats Network names case-insensitively", previous, name)
		}
		seen[folded] = name
	}
	return nil
}

func buildNetworksID(fabricName string, names []string) (string, error) {
	if err := validateNetworksIdentity(fabricName, names); err != nil {
		return "", err
	}
	sortedNames := slices.Clone(names)
	slices.Sort(sortedNames)
	encodedNames := make([]string, len(sortedNames))
	for index, name := range sortedNames {
		encodedNames[index] = encodeIdentityComponent(name)
	}
	return encodeIdentityComponent(fabricName) + "/[" + strings.Join(encodedNames, ",") + "]", nil
}

func validateIdentityComponent(label, value string, maxCharacters int) error {
	if !utf8.ValidString(value) {
		return fmt.Errorf("%s must be valid UTF-8", label)
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("%s must not be blank", label)
	}
	if trimmed != value {
		return fmt.Errorf("%s must not have leading or trailing whitespace", label)
	}
	if utf8.RuneCountInString(value) > maxCharacters {
		return fmt.Errorf("%s must contain at most %d characters", label, maxCharacters)
	}
	return nil
}

func encodeIdentityComponent(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

func decodeIdentityComponent(value string) (string, error) {
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return "", err
	}
	if !utf8.ValidString(decoded) {
		return "", fmt.Errorf("decoded value is not valid UTF-8")
	}
	if encodeIdentityComponent(decoded) != value {
		return "", fmt.Errorf("expected canonical percent encoding for reserved and non-ASCII bytes")
	}
	return decoded, nil
}

const (
	networkDeployRetryPrivateKey   = "nd_networks_deploy_retry_v1"
	networkDeployRetryVersion      = 1
	networkInitialImportPrivateKey = "nd_networks_definition_only_import_v1"
)

// A retry pair is identified canonically by switch serial. Selector is kept as
// an index into Terraform's attachment map so ModifyPlan can mark only the
// affected attachment unknown without doing inventory I/O during planning.
type networkDeployRetryPair struct {
	NetworkName string `json:"network_name"`
	SwitchID    string `json:"switch_id"`
	Selector    string `json:"selector"`
	NetworkID   int64  `json:"network_id,omitempty"`
}

type networkDeployRetryRecord struct {
	Version int                      `json:"version"`
	Pairs   []networkDeployRetryPair `json:"pairs"`
}

type networkPrivateReader interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
}

type networkPrivateWriter interface {
	SetKey(context.Context, string, []byte) diag.Diagnostics
}

func readNetworkInitialImportMarker(ctx context.Context, private networkPrivateReader) (bool, error) {
	if private == nil {
		return false, nil
	}
	raw, diagnostics := private.GetKey(ctx, networkInitialImportPrivateKey)
	if diagnostics.HasError() {
		return false, fmt.Errorf("private Network initial import marker could not be read")
	}
	if len(raw) == 0 {
		return false, nil
	}
	if string(raw) != "true" {
		return false, fmt.Errorf("private Network initial import marker is invalid")
	}
	return true, nil
}

func writeNetworkInitialImportMarker(ctx context.Context, private networkPrivateWriter, enabled bool) error {
	if private == nil {
		return fmt.Errorf("Terraform did not provide writable private state for the Network import marker")
	}
	var value []byte
	if enabled {
		value = []byte("true")
	}
	diagnostics := private.SetKey(ctx, networkInitialImportPrivateKey, value)
	if diagnostics.HasError() {
		return fmt.Errorf("private Network initial import marker could not be written")
	}
	return nil
}

func readNetworkDeployRetryRecord(ctx context.Context, private networkPrivateReader) (networkDeployRetryRecord, error) {
	if private == nil {
		return networkDeployRetryRecord{}, nil
	}
	data, diagnostics := private.GetKey(ctx, networkDeployRetryPrivateKey)
	if diagnostics.HasError() {
		return networkDeployRetryRecord{}, fmt.Errorf("private Network deploy retry record could not be read")
	}
	return decodeNetworkDeployRetryRecord(data)
}

func decodeNetworkDeployRetryRecord(data []byte) (networkDeployRetryRecord, error) {
	var record networkDeployRetryRecord
	if len(data) == 0 {
		return record, nil
	}
	if err := json.Unmarshal(data, &record); err != nil {
		return record, fmt.Errorf("private Network deploy retry record is malformed")
	}
	if record.Version != networkDeployRetryVersion {
		return record, fmt.Errorf("private Network deploy retry record has unsupported version %d", record.Version)
	}
	for _, pair := range record.Pairs {
		if pair.NetworkName == "" || pair.SwitchID == "" || pair.Selector == "" || pair.NetworkID < 0 || pair.NetworkID > 16777214 {
			return record, fmt.Errorf("private Network deploy retry record contains an incomplete identity")
		}
	}
	slices.SortFunc(record.Pairs, func(a, b networkDeployRetryPair) int {
		if a.NetworkName != b.NetworkName {
			return cmpString(a.NetworkName, b.NetworkName)
		}
		return cmpString(a.SwitchID, b.SwitchID)
	})
	return record, nil
}

func cmpString(a, b string) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func normalizeNetworkDeployRetryRecord(record networkDeployRetryRecord) networkDeployRetryRecord {
	record.Version = networkDeployRetryVersion
	unique := make(map[string]networkDeployRetryPair, len(record.Pairs))
	for _, pair := range record.Pairs {
		unique[pair.NetworkName+"\x00"+pair.SwitchID] = pair
	}
	record.Pairs = slices.Collect(maps.Values(unique))
	slices.SortFunc(record.Pairs, func(a, b networkDeployRetryPair) int {
		if a.NetworkName != b.NetworkName {
			return cmpString(a.NetworkName, b.NetworkName)
		}
		return cmpString(a.SwitchID, b.SwitchID)
	})
	return record
}

func encodeNetworkDeployRetryRecord(record networkDeployRetryRecord) ([]byte, error) {
	record = normalizeNetworkDeployRetryRecord(record)
	if len(record.Pairs) == 0 {
		return nil, nil
	}
	return json.Marshal(record)
}

func writeNetworkDeployRetryRecord(ctx context.Context, private networkPrivateWriter, record networkDeployRetryRecord) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if private == nil {
		diagnostics.AddError("Private Network Retry State Unavailable", "Terraform did not provide writable private state for the Networks deployment retry record.")
		return diagnostics
	}
	data, err := encodeNetworkDeployRetryRecord(record)
	if err != nil {
		diagnostics.AddError("Private Network Retry State Could Not Be Encoded", err.Error())
		return diagnostics
	}
	diagnostics.Append(private.SetKey(ctx, networkDeployRetryPrivateKey, data)...)
	return diagnostics
}

func markNetworkRetryPlan(ctx context.Context, model *NetworksModel, record networkDeployRetryRecord) (bool, error) {
	values, err := terraformNetworkValues(ctx, *model)
	if err != nil {
		return false, err
	}
	rootDeploy := deployEnabled(model.Deploy)
	changed := false
	for _, pair := range record.Pairs {
		value, ok := values[pair.NetworkName]
		if !ok || !knownObject(value) || value.Attachments.IsUnknown() || (!rootDeploy && !deployEnabled(value.Deploy)) {
			continue
		}
		attachments, err := terraformAttachmentValues(ctx, value)
		if err != nil {
			return false, fmt.Errorf("Network %q retry attachment state is invalid: %w", pair.NetworkName, err)
		}
		attachment, ok := attachments[pair.Selector]
		if !ok || attachment.IsNull() || attachment.IsUnknown() {
			continue
		}
		attachment.AttachState = types.StringUnknown()
		attachments[pair.Selector] = attachment
		attachmentMap, diagnostics := types.MapValueFrom(ctx, AttachmentsValue{}.Type(ctx), attachments)
		if diagnostics.HasError() {
			return false, fmt.Errorf("Network %q retry attachment plan could not be encoded", pair.NetworkName)
		}
		value.Attachments = attachmentMap
		value.NetworkStatus = types.StringUnknown()
		values[pair.NetworkName] = value
		changed = true
	}
	if !changed {
		return false, nil
	}
	updated, diagnostics := types.MapValueFrom(ctx, NetworksValue{}.Type(ctx), values)
	if diagnostics.HasError() {
		return false, fmt.Errorf("Network retry plan could not be encoded")
	}
	model.Networks = updated
	return true, nil
}

const (
	networkSelectorPrivateKey = "nd_networks_selector_identity_v1"
	networkSelectorVersion    = 1
)

type networkSelectorIdentity struct {
	NetworkName string `json:"network_name"`
	Selector    string `json:"selector"`
	SwitchID    string `json:"switch_id"`
}

type networkSelectorIdentityRecord struct {
	Version   int                       `json:"version"`
	Selectors []networkSelectorIdentity `json:"selectors"`
}

func selectorIdentityKey(networkName, selector string) string {
	return networkName + "\x00" + selector
}

func readNetworkSelectorIdentityRecord(ctx context.Context, private networkPrivateReader) (networkSelectorIdentityRecord, error) {
	if private == nil {
		return networkSelectorIdentityRecord{Version: networkSelectorVersion}, nil
	}
	data, diagnostics := private.GetKey(ctx, networkSelectorPrivateKey)
	if diagnostics.HasError() {
		return networkSelectorIdentityRecord{}, fmt.Errorf("private Network selector identity record could not be read")
	}
	return decodeNetworkSelectorIdentityRecord(data)
}

func decodeNetworkSelectorIdentityRecord(data []byte) (networkSelectorIdentityRecord, error) {
	var record networkSelectorIdentityRecord
	if len(data) == 0 {
		return networkSelectorIdentityRecord{Version: networkSelectorVersion}, nil
	}
	if err := json.Unmarshal(data, &record); err != nil {
		return record, fmt.Errorf("private Network selector identity record is malformed")
	}
	if record.Version != networkSelectorVersion {
		return record, fmt.Errorf("private Network selector identity record has unsupported version %d", record.Version)
	}
	seen := make(map[string]string)
	reverse := make(map[string]string)
	for _, identity := range record.Selectors {
		if identity.NetworkName == "" || identity.Selector == "" || identity.SwitchID == "" {
			return record, fmt.Errorf("private Network selector identity record contains an incomplete identity")
		}
		key := selectorIdentityKey(identity.NetworkName, identity.Selector)
		if ip := net.ParseIP(identity.Selector); ip != nil {
			if ip.To4() == nil || net.ParseIP(identity.SwitchID) != nil {
				return record, fmt.Errorf("private Network selector identity record has an invalid IPv4-to-serial mapping")
			}
		} else if identity.Selector != identity.SwitchID {
			return record, fmt.Errorf("private Network selector identity record does not map a serial selector to itself")
		}
		if previous, exists := seen[key]; exists && previous != identity.SwitchID {
			return record, fmt.Errorf("private Network selector identity record maps one selector to multiple switches")
		}
		seen[key] = identity.SwitchID
		reverseKey := selectorIdentityKey(identity.NetworkName, identity.SwitchID)
		if previous, exists := reverse[reverseKey]; exists && previous != identity.Selector {
			return record, fmt.Errorf("private Network selector identity record has ambiguous reverse switch identity")
		}
		reverse[reverseKey] = identity.Selector
	}
	return normalizeNetworkSelectorIdentityRecord(record), nil
}

func normalizeNetworkSelectorIdentityRecord(record networkSelectorIdentityRecord) networkSelectorIdentityRecord {
	record.Version = networkSelectorVersion
	unique := make(map[string]networkSelectorIdentity, len(record.Selectors))
	for _, identity := range record.Selectors {
		unique[selectorIdentityKey(identity.NetworkName, identity.Selector)] = identity
	}
	record.Selectors = slices.Collect(maps.Values(unique))
	slices.SortFunc(record.Selectors, func(a, b networkSelectorIdentity) int {
		if a.NetworkName != b.NetworkName {
			return cmpString(a.NetworkName, b.NetworkName)
		}
		return cmpString(a.Selector, b.Selector)
	})
	return record
}

func encodeNetworkSelectorIdentityRecord(record networkSelectorIdentityRecord) ([]byte, error) {
	encoded, err := json.Marshal(record)
	if err != nil {
		return nil, fmt.Errorf("private Network selector identity record could not be encoded")
	}
	validated, err := decodeNetworkSelectorIdentityRecord(encoded)
	if err != nil {
		return nil, err
	}
	record = validated
	if len(record.Selectors) == 0 {
		return nil, nil
	}
	return json.Marshal(record)
}

func writeNetworkSelectorIdentityRecord(ctx context.Context, private networkPrivateWriter, record networkSelectorIdentityRecord) error {
	if private == nil {
		return fmt.Errorf("Terraform did not provide writable private state for Networks selector identity")
	}
	data, err := encodeNetworkSelectorIdentityRecord(record)
	if err != nil {
		return err
	}
	diagnostics := private.SetKey(ctx, networkSelectorPrivateKey, data)
	if diagnostics.HasError() {
		return fmt.Errorf("private Network selector identity record could not be written")
	}
	return nil
}

func selectorIdentityLookup(record networkSelectorIdentityRecord, networkName, selector string) (string, bool) {
	result := ""
	for _, identity := range record.Selectors {
		if identity.NetworkName == networkName && identity.Selector == selector {
			if result != "" && result != identity.SwitchID {
				return "", false
			}
			result = identity.SwitchID
		}
	}
	return result, result != ""
}

func selectorForNetworkSerial(record networkSelectorIdentityRecord, networkName, switchID string) (string, bool) {
	result := ""
	for _, identity := range record.Selectors {
		if identity.NetworkName == networkName && identity.SwitchID == switchID {
			if result != "" && result != identity.Selector {
				return "", false
			}
			result = identity.Selector
		}
	}
	return result, result != ""
}

func selectorIdentityRecordForPairs(record networkSelectorIdentityRecord, pairs map[string]networkAttachmentIdentity) networkSelectorIdentityRecord {
	identities := make([]networkSelectorIdentity, 0, len(record.Selectors)+len(pairs))
	for _, identity := range record.Selectors {
		if _, desired := pairs[networkPairKey(identity.NetworkName, identity.SwitchID)]; !desired {
			// Keep the old alias for a pair that may still need cleanup.
			identities = append(identities, identity)
		}
	}
	for _, pair := range pairs {
		identities = append(identities, networkSelectorIdentity{NetworkName: pair.NetworkName, Selector: pair.Selector, SwitchID: pair.SwitchID})
	}
	return normalizeNetworkSelectorIdentityRecord(networkSelectorIdentityRecord{Version: networkSelectorVersion, Selectors: identities})
}

func authoritativeSelectorIdentityRecord(pairs map[string]networkAttachmentIdentity) networkSelectorIdentityRecord {
	var identities []networkSelectorIdentity
	for _, pair := range pairs {
		identities = append(identities, networkSelectorIdentity{NetworkName: pair.NetworkName, Selector: pair.Selector, SwitchID: pair.SwitchID})
	}
	return normalizeNetworkSelectorIdentityRecord(networkSelectorIdentityRecord{Version: networkSelectorVersion, Selectors: identities})
}

var (
	singleEthernetPortPattern = regexp.MustCompile(`^(?i:ethernet|eth)([0-9]+)/([0-9]+)$`)
	ethernetPortRangePattern  = regexp.MustCompile(`^(?i:ethernet)([0-9]+)/([0-9]+)-([0-9]+)$`)
)

type hostStringValidator struct {
	family    int
	multicast bool
}

var _ validator.String = hostStringValidator{}

func ipHostValidator() validator.String {
	return hostStringValidator{}
}

func ipv4MulticastHostValidator() validator.String {
	return hostStringValidator{family: 4, multicast: true}
}

func (v hostStringValidator) Description(_ context.Context) string {
	if v.multicast {
		return "value must be an IPv4 multicast host address without a prefix"
	}
	if v.family == 0 {
		return "value must be an IPv4 or IPv6 host address without a prefix"
	}
	return fmt.Sprintf("value must be an IPv%d host address without a prefix", v.family)
}

func (v hostStringValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v hostStringValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	validateHost(req.ConfigValue, v.family, v.multicast, req.Path, &resp.Diagnostics)
}

func validateHost(value basetypes.StringValue, family int, multicast bool, attributePath path.Path, diagnostics *diag.Diagnostics) {
	if !isKnownString(value) {
		return
	}
	ip := net.ParseIP(value.ValueString())
	if ip == nil {
		diagnostics.AddAttributeError(attributePath, "Invalid IP Host", "Value must be an IP host address without a prefix.")
		return
	}
	if family == 4 && ip.To4() == nil {
		diagnostics.AddAttributeError(attributePath, "Invalid IPv4 Host", "Value must be an IPv4 host address without a prefix.")
		return
	}
	if multicast && !ip.IsMulticast() {
		diagnostics.AddAttributeError(attributePath, "Invalid Multicast Address", "Value must be a multicast IP host address.")
	}
}

type gatewayStringValidator struct {
	family     int
	allowEmpty bool
}

var _ validator.String = gatewayStringValidator{}

func ipv4GatewayValidator() validator.String {
	return gatewayStringValidator{family: 4, allowEmpty: true}
}

func ipv6GatewayValidator() validator.String {
	return gatewayStringValidator{family: 6, allowEmpty: true}
}

func ipv4SecondaryGatewayValidator() validator.String {
	return gatewayStringValidator{family: 4}
}

func ipv6SecondaryGatewayValidator() validator.String {
	return gatewayStringValidator{family: 6}
}

func (v gatewayStringValidator) Description(_ context.Context) string {
	if v.allowEmpty {
		return fmt.Sprintf("value must be an IPv%d address with a prefix length, or an empty string to clear it", v.family)
	}
	return fmt.Sprintf("value must be an IPv%d address with a prefix length", v.family)
}

func (v gatewayStringValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gatewayStringValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !isKnownString(req.ConfigValue) {
		return
	}
	value := req.ConfigValue.ValueString()
	if value == "" && v.allowEmpty {
		return
	}
	if !validGatewayAddress(value, v.family) {
		example := "192.0.2.1/24"
		if v.family == 6 {
			example = "2001:db8::1/64"
		}
		detail := fmt.Sprintf("Value must be an IPv%d address with a prefix length, such as %s.", v.family, example)
		if v.allowEmpty {
			detail = fmt.Sprintf("Value must be an IPv%d address with a prefix length, such as %s, or an empty string to clear it.", v.family, example)
		}
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Invalid IPv%d Gateway", v.family), detail)
	}
}

// Nexus Dashboard stores the gateway exactly as written, host bits included,
// so the prefix is validated without masking.
func validGatewayAddress(value string, family int) bool {
	prefix, err := netip.ParsePrefix(value)
	if err != nil {
		return false
	}
	address := prefix.Addr()
	if family == 4 {
		return address.Is4()
	}
	return address.Is6() && !address.Is4In6()
}

type ethernetPortStringValidator struct{}

var _ validator.String = ethernetPortStringValidator{}

func ethernetPortValidator() validator.String {
	return ethernetPortStringValidator{}
}

func (ethernetPortStringValidator) Description(_ context.Context) string {
	return "value must be an Ethernet port such as Ethernet1/9, ethernet1/9 or eth1/9, or an ascending port range within one module with the full Ethernet prefix, such as Ethernet1/8-9"
}

func (v ethernetPortStringValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (ethernetPortStringValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !isKnownString(req.ConfigValue) {
		return
	}
	if _, err := parseEthernetPort(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Ethernet Port", err.Error())
	}
}

// ethernetPorts is one accepted port entry: a single port when First equals
// Last, otherwise an ascending range within one module.
type ethernetPorts struct {
	Entry string
	Slot  int
	First int
	Last  int
}

func parseEthernetPort(value string) (ethernetPorts, error) {
	invalid := fmt.Errorf("%q is not an accepted Ethernet port: use Ethernet1/9, ethernet1/9 or eth1/9, or an ascending range within one module with the full Ethernet prefix, such as Ethernet1/8-9; other interface types are not supported", value)
	if match := singleEthernetPortPattern.FindStringSubmatch(value); match != nil {
		slot, slotErr := strconv.Atoi(match[1])
		port, portErr := strconv.Atoi(match[2])
		if slotErr != nil || portErr != nil {
			return ethernetPorts{}, invalid
		}
		return ethernetPorts{Entry: value, Slot: slot, First: port, Last: port}, nil
	}
	if match := ethernetPortRangePattern.FindStringSubmatch(value); match != nil {
		slot, slotErr := strconv.Atoi(match[1])
		first, firstErr := strconv.Atoi(match[2])
		last, lastErr := strconv.Atoi(match[3])
		if slotErr != nil || firstErr != nil || lastErr != nil {
			return ethernetPorts{}, invalid
		}
		if first >= last {
			return ethernetPorts{}, fmt.Errorf("%q is not an ascending port range: the first port must be lower than the last", value)
		}
		return ethernetPorts{Entry: value, Slot: slot, First: first, Last: last}, nil
	}
	return ethernetPorts{}, invalid
}

func canonicalEthernetPort(slot, port int) string {
	return fmt.Sprintf("Ethernet%d/%d", slot, port)
}

func canonicalEthernetPorts(slot, first, last int) string {
	if first == last {
		return canonicalEthernetPort(slot, first)
	}
	return fmt.Sprintf("Ethernet%d/%d-%d", slot, first, last)
}

// parseEthernetPortSet parses every entry of a port set. Entries that fail the
// schema validator are skipped so cross-field rules report only real overlaps.
func parseEthernetPortSet(entries []string) []ethernetPorts {
	parsed := make([]ethernetPorts, 0, len(entries))
	for _, entry := range entries {
		ports, err := parseEthernetPort(entry)
		if err != nil {
			continue
		}
		parsed = append(parsed, ports)
	}
	slices.SortFunc(parsed, compareEthernetPorts)
	return parsed
}

func compareEthernetPorts(left, right ethernetPorts) int {
	if left.Slot != right.Slot {
		return left.Slot - right.Slot
	}
	if left.First != right.First {
		return left.First - right.First
	}
	if left.Last != right.Last {
		return left.Last - right.Last
	}
	if left.Entry < right.Entry {
		return -1
	}
	if left.Entry > right.Entry {
		return 1
	}
	return 0
}

// Equivalent spellings and ranges describe the same controller ports. Use
// intervals so comparing a range does not enumerate ports or hide a malformed
// value supplied by the controller.
func equivalentNetworkPortSets(left, right basetypes.SetValue) bool {
	if left.Equal(right) {
		return true
	}
	normalize := func(set basetypes.SetValue) ([]ethernetPorts, bool) {
		entries, known := setStrings(set)
		if !known {
			return nil, false
		}
		ports := parseEthernetPortSet(entries)
		if len(ports) != len(entries) {
			return nil, false
		}
		merged := make([]ethernetPorts, 0, len(ports))
		for _, port := range ports {
			if n := len(merged); n > 0 && merged[n-1].Slot == port.Slot && port.First-1 <= merged[n-1].Last {
				merged[n-1].Last = max(merged[n-1].Last, port.Last)
			} else {
				port.Entry = ""
				merged = append(merged, port)
			}
		}
		return merged, true
	}
	normalizedLeft, leftKnown := normalize(left)
	normalizedRight, rightKnown := normalize(right)
	return leftKnown && rightKnown && slices.Equal(normalizedLeft, normalizedRight)
}

// portOverlap names the first canonical port that two entries share.
type portOverlap struct {
	Left  string
	Right string
	Port  string
}

func firstOverlapWithin(ports []ethernetPorts) (portOverlap, bool) {
	sorted := slices.Clone(ports)
	slices.SortFunc(sorted, compareEthernetPorts)
	var widest ethernetPorts
	for index, current := range sorted {
		if index > 0 && widest.Slot == current.Slot {
			if overlap, found := overlapOf(widest, current); found {
				return overlap, true
			}
			if current.Last > widest.Last {
				widest = current
			}
			continue
		}
		widest = current
	}
	return portOverlap{}, false
}

func firstOverlapAcross(left, right []ethernetPorts) (portOverlap, bool) {
	for _, l := range left {
		for _, r := range right {
			if overlap, found := overlapOf(l, r); found {
				return overlap, true
			}
		}
	}
	return portOverlap{}, false
}

func overlapOf(left, right ethernetPorts) (portOverlap, bool) {
	if left.Slot != right.Slot || left.Last < right.First || right.Last < left.First {
		return portOverlap{}, false
	}
	return portOverlap{Left: left.Entry, Right: right.Entry, Port: canonicalEthernetPort(left.Slot, max(left.First, right.First))}, true
}

// firstPortOutside returns the first canonical port of inner that no entry of
// outer covers.
func firstPortOutside(inner, outer []ethernetPorts) (string, string, bool) {
	for _, entry := range inner {
		if remaining := uncoveredPorts(entry, outer); len(remaining) != 0 {
			return entry.Entry, canonicalEthernetPort(entry.Slot, remaining[0].First), true
		}
	}
	return "", "", false
}

// uncoveredPorts returns the parts of entry that outer does not cover, as
// ascending ranges on the entry's module.
func uncoveredPorts(entry ethernetPorts, outer []ethernetPorts) []ethernetPorts {
	covering := make([]ethernetPorts, 0, len(outer))
	for _, candidate := range outer {
		if candidate.Slot == entry.Slot && candidate.Last >= entry.First && candidate.First <= entry.Last {
			covering = append(covering, candidate)
		}
	}
	slices.SortFunc(covering, compareEthernetPorts)
	remaining := make([]ethernetPorts, 0)
	next := entry.First
	for _, candidate := range covering {
		if candidate.First > next {
			remaining = append(remaining, ethernetPorts{Slot: entry.Slot, First: next, Last: min(candidate.First-1, entry.Last)})
		}
		if candidate.Last >= next {
			next = candidate.Last + 1
		}
		if next > entry.Last {
			return remaining
		}
	}
	if next <= entry.Last {
		remaining = append(remaining, ethernetPorts{Slot: entry.Slot, First: next, Last: entry.Last})
	}
	return remaining
}

// portsInside keeps the entries of candidates that lie inside outer. An entry
// only partly inside is reduced to its covered ports, written canonically.
func portsInside(candidates, outer []ethernetPorts) []string {
	kept := make([]string, 0, len(candidates))
	for _, entry := range candidates {
		uncovered := uncoveredPorts(entry, outer)
		if len(uncovered) == 0 {
			kept = append(kept, entry.Entry)
			continue
		}
		next := entry.First
		for _, gap := range uncovered {
			if gap.First > next {
				kept = append(kept, canonicalEthernetPorts(entry.Slot, next, gap.First-1))
			}
			next = gap.Last + 1
		}
		if next <= entry.Last {
			kept = append(kept, canonicalEthernetPorts(entry.Slot, next, entry.Last))
		}
	}
	slices.Sort(kept)
	return slices.Compact(kept)
}
