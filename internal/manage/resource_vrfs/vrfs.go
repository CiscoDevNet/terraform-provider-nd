// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_vrfs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"time"

	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/registry"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	concealedBGPPrivateKey        = "nd_vrfs_concealed_bgp_v1"
	deployRetryPairsPrivateKey    = "nd_vrfs_deploy_retry_pairs_v1"
	attachmentSwitchIDsPrivateKey = "nd_vrfs_attachment_switch_ids_v1"
	confirmedCreatesPrivateKey    = "nd_vrfs_confirmed_creates_v1"
)

// Keep the persisted key for state written before import included attachments.
const initialImportReadPrivateKey = "nd_vrfs_definition_only_import_v1"

const deployRetryPairsPrivateVersion = 1

// attachmentSwitchIDs preserves the controller identity behind each public
// attachment selector. Inventory can change after an attachment is created;
// cleanup must continue to address the original canonical switch rather than
// fail or silently bind a management-IP selector to a different switch.
type attachmentSwitchIDs map[string]map[string]string

// confirmedVRFCreates retains only name and VNI evidence from exact accepted
// Update additions whose definition is not represented in saved public state.
type confirmedVRFCreates map[string]*int64

// A retry may bind the pair to an already observed VNI so an attachment is
// never redeployed after its identity changes.
type deployRetryIntent struct {
	vni *int64
}

type deployRetryPairs map[attachmentID]deployRetryIntent

type deployRetryPairPrivateValue struct {
	VRFName        string `json:"vrf_name"`
	SwitchID       string `json:"switch_id"`
	VRFID          *int64 `json:"vrf_id,omitempty"`
	SwitchSyncOnly bool   `json:"switch_sync_only,omitempty"` // legacy v1 marker; never emitted
}

type deployRetryPairsPrivateValue struct {
	Version int                           `json:"version"`
	Pairs   []deployRetryPairPrivateValue `json:"pairs"`
}

type privateStateReader interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
}

type privateStateWriter interface {
	SetKey(context.Context, string, []byte) diag.Diagnostics
}

const ModuleKey = "manage"

var (
	_ resource.Resource                   = &vrfsResource{}
	_ resource.ResourceWithConfigure      = &vrfsResource{}
	_ resource.ResourceWithModifyPlan     = &vrfsResource{}
	_ resource.ResourceWithValidateConfig = &vrfsResource{}
	_ resource.ResourceWithImportState    = &vrfsResource{}
)

func NewVrfsResource() resource.Resource {
	return &vrfsResource{}
}

type vrfsResource struct {
	manageClient *manage.NexusDashboardManage
}

func (r *vrfsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vrfs"
}

func (r *vrfsResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = VrfsResourceSchema(ctx)
}

func (r *vrfsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *vrfsResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config VrfsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateVRFsConfig(ctx, config, true, &resp.Diagnostics)
}

func (r *vrfsResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var config, plan, state VrfsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if config.Vrfs.IsUnknown() || plan.Vrfs.IsUnknown() {
		return
	}
	configured, err := terraformVRFValues(ctx, config)
	if err != nil {
		resp.Diagnostics.AddError("Invalid VRF Configuration", err.Error())
		return
	}
	planned, err := terraformVRFValues(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid VRF Plan", err.Error())
		return
	}
	prior := make(map[string]VrfsValue)
	retryPairs := make(deployRetryPairs)
	attachmentIDs := make(attachmentSwitchIDs)
	if !req.State.Raw.IsNull() {
		prior, err = terraformVRFValues(ctx, state)
		if err != nil {
			resp.Diagnostics.AddError("Invalid VRF State", err.Error())
			return
		}
		var diagnostics diag.Diagnostics
		retryPairs, diagnostics = readDeployRetryPairs(ctx, req.Private)
		resp.Diagnostics.Append(diagnostics...)
		attachmentIDs, diagnostics = readAttachmentSwitchIDs(ctx, req.Private)
		resp.Diagnostics.Append(diagnostics...)
		if resp.Diagnostics.HasError() {
			return
		}
		if err := validateDeployPolicyTransition(config, state, configured, prior); err != nil {
			resp.Diagnostics.AddError("VRF Deployment Policy Cannot Be Disabled", err.Error())
			return
		}
	}
	changed := false
	for name, configuredValue := range configured {
		plannedValue, ok := planned[name]
		if !ok {
			continue
		}
		if configuredValue.IsUnknown() {
			// The framework can apply the nested deploy default before the
			// containing object resolves. Keep the whole member unknown so
			// planning cannot commit to a value for any of its fields yet.
			if !plannedValue.IsUnknown() {
				planned[name] = configuredValue
				changed = true
			}
			continue
		}
		previous := prior[name]
		attachments, diagnostics := planReattachment(ctx, plannedValue.AttachList, configuredValue.AttachList, previous.AttachList)
		resp.Diagnostics.Append(diagnostics...)
		if resp.Diagnostics.HasError() {
			return
		}
		if !attachments.Equal(plannedValue.AttachList) {
			plannedValue.AttachList = attachments
			planned[name] = plannedValue
			changed = true
		}
		if planTRMReadback(&plannedValue, configuredValue, previous) {
			planned[name] = plannedValue
			changed = true
		}
		if isKnownBool(configuredValue.L3vniWithoutVlan) && configuredValue.L3vniWithoutVlan.ValueBool() &&
			!hasExplicitSVIIntent(configuredValue) && !hasUnknownSVIIntent(configuredValue) {
			plannedValue.VlanId = types.Int64Null()
			plannedValue.VlanName = types.StringNull()
			plannedValue.InterfaceDescription = types.StringNull()
			plannedValue.Mtu = types.Int64Null()
			plannedValue.Ipv6LinkLocal = types.BoolNull()
			planned[name] = plannedValue
			changed = true
		}
	}
	if !req.State.Raw.IsNull() && len(retryPairs) != 0 {
		var retryChanged bool
		planned, retryPairs, retryChanged, err = planDeployRetries(ctx, planned, attachmentIDs, retryPairs)
		if err != nil {
			resp.Diagnostics.AddError("Invalid VRF Deploy Retry State", err.Error())
			return
		}
		changed = changed || retryChanged
		resp.Diagnostics.Append(writeDeployRetryPairs(ctx, resp.Private, retryPairs)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if resp.Diagnostics.HasError() || !changed {
		return
	}
	vrfs, diagnostics := types.MapValueFrom(ctx, VrfsValue{}.Type(ctx), planned)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.Vrfs = vrfs
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func planTRMReadback(planned *VrfsValue, configured, previous VrfsValue) bool {
	changed := false
	unknownString := func(planned *types.String, configured types.String) {
		if configured.IsNull() && !planned.IsNull() && !planned.IsUnknown() {
			*planned = types.StringUnknown()
			changed = true
		}
	}
	unknownBool := func(planned *types.Bool, configured types.Bool) {
		if configured.IsNull() && !planned.IsNull() && !planned.IsUnknown() {
			*planned = types.BoolUnknown()
			changed = true
		}
	}
	canTurnOff := func(configured, previous types.Bool) bool {
		return previous.ValueBool() && !configured.IsNull() && !configured.ValueBool()
	}
	ipv4CanTurnOff := canTurnOff(configured.Trm, previous.Trm)
	ipv6CanTurnOff := canTurnOff(configured.Ipv6Trm, previous.Ipv6Trm)
	// A no-RP or disable transition can clear omitted fields. Keep their plan
	// values unknown if a configured enable flag may resolve to false at apply.
	if ipv4CanTurnOff || configured.NoRp.ValueBool() {
		unknownString(&planned.RpAddress, configured.RpAddress)
		unknownBool(&planned.RpExternal, configured.RpExternal)
	}
	if ipv6CanTurnOff || configured.Ipv6NoRp.ValueBool() {
		unknownString(&planned.Ipv6RpAddress, configured.Ipv6RpAddress)
		unknownBool(&planned.Ipv6RpExternal, configured.Ipv6RpExternal)
	}
	if ipv4CanTurnOff {
		unknownBool(&planned.NoRp, configured.NoRp)
	}
	if ipv6CanTurnOff {
		unknownBool(&planned.Ipv6NoRp, configured.Ipv6NoRp)
		unknownString(&planned.Ipv6OverlayMulticastGroup, configured.Ipv6OverlayMulticastGroup)
	}
	familyDefinitelyOn := func(configured, previous types.Bool) bool {
		if configured.IsNull() {
			return previous.ValueBool()
		}
		return configured.ValueBool()
	}
	if (ipv4CanTurnOff || ipv6CanTurnOff) && !familyDefinitelyOn(configured.Trm, previous.Trm) && !familyDefinitelyOn(configured.Ipv6Trm, previous.Ipv6Trm) {
		unknownString(&planned.UnderlayMulticastAddress, configured.UnderlayMulticastAddress)
	}
	return changed
}

func planReattachment(ctx context.Context, planned, configured, previous types.Map) (types.Map, diag.Diagnostics) {
	selectors := configured.Elements()
	if len(selectors) == 0 || len(previous.Elements()) == 0 || planned.IsNull() || planned.IsUnknown() {
		return planned, nil
	}
	var prior map[string]AttachListValue
	diagnostics := previous.ElementsAs(ctx, &prior, false)
	if diagnostics.HasError() {
		return planned, diagnostics
	}
	var reattach []string
	for selector, attachment := range prior {
		if _, configured := selectors[selector]; configured && hasUnfinishedDetach(attachment) {
			reattach = append(reattach, selector)
		}
	}
	if len(reattach) == 0 {
		return planned, nil
	}
	var values map[string]AttachListValue
	diagnostics = planned.ElementsAs(ctx, &values, false)
	if diagnostics.HasError() {
		return planned, diagnostics
	}
	for _, selector := range reattach {
		attachment, found := values[selector]
		if !found || attachment.IsNull() || attachment.IsUnknown() {
			continue
		}
		// The selector is desired again, but ND has already detached it.
		attachment.Attached = types.BoolValue(true)
		attachment.AttachState = types.StringUnknown()
		attachment.SwitchName = types.StringUnknown()
		attachment.Vlan = types.Int64Unknown()
		values[selector] = attachment
	}
	return types.MapValueFrom(ctx, AttachListValue{}.Type(ctx), values)
}

// planDeployRetries exposes private retry intent as a computed-only plan
// change. Public deploy controls remain exactly as configured; only the
// affected VRF and attachment status fields become unknown for the retry.
func planDeployRetries(ctx context.Context, planned map[string]VrfsValue, identities attachmentSwitchIDs, retryPairs deployRetryPairs) (map[string]VrfsValue, deployRetryPairs, bool, error) {
	byVRF := make(map[string]deployRetryPairs)
	for id, vni := range retryPairs {
		candidates := byVRF[id.VRFName]
		if candidates == nil {
			candidates = make(deployRetryPairs)
			byVRF[id.VRFName] = candidates
		}
		candidates[id] = vni
	}
	retained := make(deployRetryPairs)
	changed := false
	for _, name := range slices.Sorted(maps.Keys(byVRF)) {
		value, exists := planned[name]
		if !exists {
			continue
		}
		candidates := byVRF[name]
		if value.IsUnknown() || value.AttachList.IsUnknown() {
			// Retain every unresolved retry until Apply can verify exact intent.
			maps.Copy(retained, candidates)
			if !value.IsUnknown() && !value.VrfStatus.IsUnknown() {
				value.VrfStatus = types.StringUnknown()
				planned[name] = value
				changed = true
			}
			continue
		}
		if value.AttachList.IsNull() {
			continue
		}

		attachments, err := terraformAttachmentValues(ctx, value)
		if err != nil {
			return nil, nil, false, err
		}
		matched := false
		unresolvedSelector := false
		attachmentChanged := false
		selectors := identities[name]
		for selector, attachment := range attachments {
			switchID := selectors[selector]
			if switchID == "" && net.ParseIP(selector) == nil {
				switchID = selector
			}
			if switchID == "" {
				unresolvedSelector = true
				continue
			}
			id := attachmentID{VRFName: name, SwitchID: switchID}
			vni, pending := candidates[id]
			if !pending {
				continue
			}
			retained[id] = vni
			matched = true
			if !attachment.IsNull() && !attachment.IsUnknown() && !attachment.AttachState.IsUnknown() {
				attachment.AttachState = types.StringUnknown()
				attachments[selector] = attachment
				attachmentChanged = true
				changed = true
			}
		}
		if !matched && !unresolvedSelector {
			continue
		}
		if unresolvedSelector {
			maps.Copy(retained, candidates)
		}
		if !value.VrfStatus.IsUnknown() {
			value.VrfStatus = types.StringUnknown()
			changed = true
		}
		if attachmentChanged {
			attachmentMap, diagnostics := types.MapValueFrom(ctx, AttachListValue{}.Type(ctx), attachments)
			if diagnostics.HasError() {
				return nil, nil, false, fmt.Errorf("VRF %q deploy retry attachment plan could not be encoded", name)
			}
			value.AttachList = attachmentMap
		}
		planned[name] = value
	}
	return planned, retained, changed, nil
}

func (r *vrfsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config VrfsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx = vrfLogContext(ctx, config.FabricName.ValueString())
	started := time.Now()
	defer logVRFCRUDCompletion(ctx, "create", len(config.Vrfs.Elements()), started, func() bool { return resp.Diagnostics.HasError() })
	// ValidateConfig can receive unknown expressions during planning. Re-run the
	// generated schema validators and cross-field rules after apply resolves them,
	// before any controller request can mutate ND.
	validateResolvedVRFsSchema(ctx, req.Config, config, &resp.Diagnostics)
	validateVRFsConfig(ctx, config, false, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	concealed := make(map[string]struct{})
	deployRetryPairs := make(deployRetryPairs)
	attachmentIDs := make(attachmentSwitchIDs)
	state, err := r.createVRFs(ctx, plan, config, attachmentIDs, &concealed, &deployRetryPairs)
	if state != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
		resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
		resp.Diagnostics.Append(writeDeployRetryPairs(ctx, resp.Private, deployRetryPairs)...)
		resp.Diagnostics.Append(writeAttachmentSwitchIDs(ctx, resp.Private, attachmentIDs)...)
	}
	if err != nil {
		var deployWarning *vrfCreateDeployWarning
		var credentialWarning *vrfCreateCredentialWarning
		switch {
		case errors.As(err, &deployWarning):
			tflog.Warn(ctx, "VRF attachment deployment did not converge", map[string]any{
				"operation": "create",
			})
			resp.Diagnostics.AddWarning("VRF Attachment Deployment Did Not Converge", deployWarning.Error())
		case errors.As(err, &credentialWarning):
			tflog.Warn(ctx, "VRF BGP credential readback was concealed after create", map[string]any{
				"operation": "create",
			})
			resp.Diagnostics.AddWarning("VRF BGP Credential Readback Was Concealed", credentialWarning.Error())
		default:
			resp.Diagnostics.AddError("Unable to Create VRFs", err.Error())
		}
	}
}

func (r *vrfsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state VrfsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx = vrfLogContext(ctx, state.FabricName.ValueString())
	started := time.Now()
	defer logVRFCRUDCompletion(ctx, "read", len(state.Vrfs.Elements()), started, func() bool { return resp.Diagnostics.HasError() })
	priorConcealed, diagnostics := readConcealedBGPMarkers(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	initialImportRead, diagnostics := readInitialImportMarker(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	attachmentIDs, diagnostics := readAttachmentSwitchIDs(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	confirmedCreates, diagnostics := readConfirmedVRFCreates(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	var committed *VrfsModel
	confirmedAliases := copyConfirmedCreateAliases(attachmentIDs, confirmedCreates)
	if len(confirmedCreates) != 0 {
		defer func() {
			resp.Diagnostics.Append(writeConfirmedVRFCreates(ctx, resp.Private, confirmedCreates, committed)...)
		}()
	}
	concealed := make(map[string]struct{})
	// Import refreshes the attachments while retaining strict credential readback.
	refreshed, remove, caseVariants, err := r.readVRFs(ctx, state, attachmentIDs, priorConcealed, &concealed, confirmedCreates, "", !initialImportRead)
	addVRFCaseVariantWarnings(&resp.Diagnostics, caseVariants)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read VRFs", err.Error())
		return
	}
	if remove {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, refreshed)...)
	if !resp.Diagnostics.HasError() {
		committed = refreshed
	}
	retainOutstandingCreateAliases(attachmentIDs, confirmedAliases, confirmedCreates, committed)
	resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
	resp.Diagnostics.Append(writeAttachmentSwitchIDs(ctx, resp.Private, attachmentIDs)...)
	if initialImportRead && !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(writeInitialImportMarker(ctx, resp.Private, false)...)
	}
}

func (r *vrfsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, config, state VrfsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx = vrfLogContext(ctx, config.FabricName.ValueString())
	started := time.Now()
	defer logVRFCRUDCompletion(ctx, "update", len(config.Vrfs.Elements()), started, func() bool { return resp.Diagnostics.HasError() })
	// Values that were unknown during planning must pass the generated schema and
	// cross-field validation once Terraform resolves them, before any detach begins.
	validateResolvedVRFsSchema(ctx, req.Config, config, &resp.Diagnostics)
	validateVRFsConfig(ctx, config, false, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	priorConcealed, diagnostics := readConcealedBGPMarkers(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	priorDeployRetryPairs, diagnostics := readDeployRetryPairs(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	attachmentIDs, diagnostics := readAttachmentSwitchIDs(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	confirmedCreates, diagnostics := readConfirmedVRFCreates(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	hadConfirmedCreates := len(confirmedCreates) != 0
	confirmedAliases := copyConfirmedCreateAliases(attachmentIDs, confirmedCreates)
	concealed := make(map[string]struct{})
	deployRetryPairs := make(deployRetryPairs)
	refreshed, err := r.updateVRFs(ctx, plan, config, state, attachmentIDs, priorConcealed, priorDeployRetryPairs, confirmedCreates, confirmedAliases, &concealed, &deployRetryPairs)
	var committed *VrfsModel
	if refreshed != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, refreshed)...)
		if !resp.Diagnostics.HasError() {
			committed = refreshed
		}
	} else if len(confirmedCreates) != 0 {
		maps.Copy(concealed, priorConcealed)
	}
	if refreshed != nil || len(confirmedCreates) != 0 {
		retainOutstandingCreateAliases(attachmentIDs, confirmedAliases, confirmedCreates, committed)
		resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
		resp.Diagnostics.Append(writeAttachmentSwitchIDs(ctx, resp.Private, attachmentIDs)...)
	}
	if hadConfirmedCreates || len(confirmedCreates) != 0 {
		resp.Diagnostics.Append(writeConfirmedVRFCreates(ctx, resp.Private, confirmedCreates, committed)...)
	}
	// Retry intent is independent of whether recovery produced new public state.
	resp.Diagnostics.Append(writeDeployRetryPairs(ctx, resp.Private, deployRetryPairs)...)
	if err == nil {
		resp.Diagnostics.Append(writeInitialImportMarker(ctx, resp.Private, false)...)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update VRFs", err.Error())
	}
}

func (r *vrfsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state VrfsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx = vrfLogContext(ctx, state.FabricName.ValueString())
	started := time.Now()
	defer logVRFCRUDCompletion(ctx, "delete", len(state.Vrfs.Elements()), started, func() bool { return resp.Diagnostics.HasError() })
	priorConcealed, diagnostics := readConcealedBGPMarkers(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	attachmentIDs, diagnostics := readAttachmentSwitchIDs(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	confirmedCreates, diagnostics := readConfirmedVRFCreates(ctx, req.Private)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	hadConfirmedCreates := len(confirmedCreates) != 0
	confirmedAliases := copyConfirmedCreateAliases(attachmentIDs, confirmedCreates)
	concealed := make(map[string]struct{})
	survivors, caseVariants, err := r.deleteVRFs(ctx, state, attachmentIDs, priorConcealed, confirmedCreates, &concealed)
	addVRFCaseVariantWarnings(&resp.Diagnostics, caseVariants)
	var committed *VrfsModel
	if survivors != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, survivors)...)
		if !resp.Diagnostics.HasError() {
			committed = survivors
		}
		retainOutstandingCreateAliases(attachmentIDs, confirmedAliases, confirmedCreates, committed)
		resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
		resp.Diagnostics.Append(writeAttachmentSwitchIDs(ctx, resp.Private, attachmentIDs)...)
	}
	if hadConfirmedCreates {
		resp.Diagnostics.Append(writeConfirmedVRFCreates(ctx, resp.Private, confirmedCreates, committed)...)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Delete VRFs", err.Error())
	}
}

func vrfLogContext(ctx context.Context, fabricName string) context.Context {
	ctx = tflog.SetField(ctx, "fabric_name", fabricName)
	return tflog.SetField(ctx, "resource", "nd_vrfs")
}

func logVRFCRUDCompletion(ctx context.Context, operation string, vrfCount int, started time.Time, hasError func() bool) {
	result := "success"
	if hasError() {
		result = "error"
	}
	tflog.Info(ctx, "Completed nd_vrfs CRUD operation", map[string]any{
		"operation": operation,
		"vrf_count": vrfCount,
		"elapsed":   time.Since(started).String(),
		"result":    result,
	})
}

func addVRFCaseVariantWarnings(diagnostics *diag.Diagnostics, variants []vrfCaseVariant) {
	for _, variant := range variants {
		diagnostics.AddWarning(
			"Case-Variant VRF Was Not Managed",
			fmt.Sprintf(
				"Terraform expected VRF %q, but Nexus Dashboard returned foreign VRF %q, whose name differs only by case. The foreign VRF was left untouched; import its exact spelling or rename one of the VRFs.",
				variant.Requested,
				variant.Returned,
			),
		)
	}
}

func (r *vrfsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	concealed := make(map[string]struct{})
	attachmentIDs := make(attachmentSwitchIDs)
	state, err := r.importVRFs(ctx, req.ID, attachmentIDs, &concealed)
	if state != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
		resp.Diagnostics.Append(writeConcealedBGPMarkers(ctx, resp.Private, concealed)...)
		resp.Diagnostics.Append(writeAttachmentSwitchIDs(ctx, resp.Private, attachmentIDs)...)
		resp.Diagnostics.Append(writeInitialImportMarker(ctx, resp.Private, true)...)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Import VRFs", err.Error())
	}
}

func readAttachmentSwitchIDs(ctx context.Context, private privateStateReader) (attachmentSwitchIDs, diag.Diagnostics) {
	identities := make(attachmentSwitchIDs)
	var diagnostics diag.Diagnostics
	if private == nil {
		return identities, diagnostics
	}
	raw, getDiagnostics := private.GetKey(ctx, attachmentSwitchIDsPrivateKey)
	diagnostics.Append(getDiagnostics...)
	if diagnostics.HasError() || len(raw) == 0 {
		return identities, diagnostics
	}
	if err := json.Unmarshal(raw, &identities); err != nil || identities == nil {
		diagnostics.AddError("Invalid VRF Private State", "The attachment switch identity map could not be decoded. Restore a valid state backup before changing or deleting this resource.")
		return make(attachmentSwitchIDs), diagnostics
	}
	for vrfName, selectors := range identities {
		if vrfName == "" || selectors == nil {
			diagnostics.AddError("Invalid VRF Private State", "The attachment switch identity map contained an invalid VRF entry. Restore a valid state backup before changing or deleting this resource.")
			return make(attachmentSwitchIDs), diagnostics
		}
		for selector, switchID := range selectors {
			if err := validateAttachmentSwitchIdentity(selector, switchID); err != nil {
				diagnostics.AddError("Invalid VRF Private State", "The attachment switch identity map contained an invalid selector-to-serial entry. Restore a valid state backup before changing or deleting this resource.")
				return make(attachmentSwitchIDs), diagnostics
			}
		}
	}
	return identities, diagnostics
}

func readConfirmedVRFCreates(ctx context.Context, private privateStateReader) (confirmedVRFCreates, diag.Diagnostics) {
	creates := make(confirmedVRFCreates)
	if private == nil {
		return creates, nil
	}
	raw, diagnostics := private.GetKey(ctx, confirmedCreatesPrivateKey)
	if diagnostics.HasError() || len(raw) == 0 {
		return creates, diagnostics
	}
	if err := json.Unmarshal(raw, &creates); err != nil || creates == nil {
		diagnostics.AddError("Invalid VRF Private State", "The confirmed create identities could not be decoded. Restore a valid state backup before changing or deleting this resource.")
		return nil, diagnostics
	}
	for name, id := range creates {
		if err := validateIdentityComponent("VRF name", name, maxVRFNameCharacters); err != nil ||
			id != nil && (*id < 1 || *id > 16777214) {
			diagnostics.AddError("Invalid VRF Private State", "The confirmed create marker contained an invalid VRF identity. Restore a valid state backup before changing or deleting this resource.")
			return nil, diagnostics
		}
	}
	if _, _, duplicate := caseInsensitiveVRFDuplicate(slices.Collect(maps.Keys(creates))); duplicate {
		diagnostics.AddError("Invalid VRF Private State", "The confirmed create marker contained case-variant VRF identities. Restore a valid state backup before changing or deleting this resource.")
		return nil, diagnostics
	}
	return creates, diagnostics
}

func writeConfirmedVRFCreates(ctx context.Context, private privateStateWriter, creates confirmedVRFCreates, committed *VrfsModel) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if private == nil {
		diagnostics.AddError("Unable to Store VRF Private State", "Terraform did not initialize provider private state for nd_vrfs.")
		return diagnostics
	}
	if committed != nil {
		for name := range committed.Vrfs.Elements() {
			delete(creates, name)
		}
	}
	if len(creates) == 0 {
		return private.SetKey(ctx, confirmedCreatesPrivateKey, nil)
	}
	payload, err := json.Marshal(creates)
	if err != nil {
		diagnostics.AddError("Unable to Store VRF Private State", "The confirmed create identities could not be encoded.")
		return diagnostics
	}
	return private.SetKey(ctx, confirmedCreatesPrivateKey, payload)
}

func copyConfirmedCreateAliases(identities attachmentSwitchIDs, creates confirmedVRFCreates) attachmentSwitchIDs {
	confirmed := make(attachmentSwitchIDs)
	for name := range creates {
		confirmed[name] = maps.Clone(identities[name])
	}
	return confirmed
}

// Until public state saves a receipt's VRF, keep only already-proved aliases.
// Selector resolution can add working entries before any attachment write.
func retainOutstandingCreateAliases(identities, confirmed attachmentSwitchIDs, creates confirmedVRFCreates, committed *VrfsModel) {
	var saved map[string]attr.Value
	if committed != nil {
		saved = committed.Vrfs.Elements()
	}
	for name := range creates {
		if saved[name] != nil {
			continue
		}
		if len(confirmed[name]) == 0 {
			delete(identities, name)
		} else {
			identities[name] = confirmed[name]
		}
	}
}

func validateAttachmentSwitchIdentity(selector, switchID string) error {
	if selector == "" || switchID == "" {
		return fmt.Errorf("selector and canonical switch identity must be nonempty")
	}
	if selectorIP := net.ParseIP(selector); selectorIP != nil {
		if selectorIP.To4() == nil {
			return fmt.Errorf("selector must be a management IPv4 address or switch serial number")
		}
		if net.ParseIP(switchID) != nil {
			return fmt.Errorf("canonical switch identity must be a serial number")
		}
		return nil
	}
	if switchID != selector {
		return fmt.Errorf("serial selector must equal its canonical switch identity")
	}
	return nil
}

func writeAttachmentSwitchIDs(ctx context.Context, private privateStateWriter, identities attachmentSwitchIDs) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if private == nil {
		diagnostics.AddError("Unable to Store VRF Private State", "Terraform did not initialize provider private state for nd_vrfs.")
		return diagnostics
	}
	if len(identities) == 0 {
		return private.SetKey(ctx, attachmentSwitchIDsPrivateKey, nil)
	}
	payload, err := json.Marshal(identities)
	if err != nil {
		diagnostics.AddError("Unable to Store VRF Private State", "The attachment switch identity map could not be encoded.")
		return diagnostics
	}
	diagnostics.Append(private.SetKey(ctx, attachmentSwitchIDsPrivateKey, payload)...)
	return diagnostics
}

func readDeployRetryPairs(ctx context.Context, private privateStateReader) (deployRetryPairs, diag.Diagnostics) {
	pairs := make(deployRetryPairs)
	var diagnostics diag.Diagnostics
	if private == nil {
		return pairs, diagnostics
	}
	raw, getDiagnostics := private.GetKey(ctx, deployRetryPairsPrivateKey)
	diagnostics.Append(getDiagnostics...)
	if diagnostics.HasError() || len(raw) == 0 {
		return pairs, diagnostics
	}
	var stored deployRetryPairsPrivateValue
	if err := json.Unmarshal(raw, &stored); err != nil || stored.Version != deployRetryPairsPrivateVersion {
		diagnostics.AddError("Invalid VRF Private State", "The deployment retry marker could not be decoded. Restore a valid state backup before changing this resource.")
		return pairs, diagnostics
	}
	seen := make(map[attachmentID]struct{}, len(stored.Pairs))
	for _, pair := range stored.Pairs {
		if pair.VRFName == "" || validateAttachmentSwitchIdentity(pair.SwitchID, pair.SwitchID) != nil ||
			pair.VRFID != nil && (*pair.VRFID < 1 || *pair.VRFID > 16777214) {
			diagnostics.AddError("Invalid VRF Private State", "The deployment retry marker contained an invalid VRF or switch identity. Restore a valid state backup before changing this resource.")
			return nil, diagnostics
		}
		id := attachmentID{VRFName: pair.VRFName, SwitchID: pair.SwitchID}
		if _, duplicate := seen[id]; duplicate {
			diagnostics.AddError("Invalid VRF Private State", "The deployment retry marker contained a duplicate VRF and switch pair. Restore a valid state backup before changing this resource.")
			return nil, diagnostics
		}
		seen[id] = struct{}{}
		// Version 1 also stored switch_sync_only entries for a separate
		// post-deployment inventory check. That check is no longer part of
		// attachment convergence, so validate the legacy entry fully above and
		// then discard it from active retry intent.
		if pair.SwitchSyncOnly {
			continue
		}
		pairs[id] = deployRetryIntent{vni: pair.VRFID}
	}
	return pairs, diagnostics
}

func writeDeployRetryPairs(ctx context.Context, private privateStateWriter, pairs deployRetryPairs) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if private == nil {
		diagnostics.AddError("Unable to Store VRF Private State", "Terraform did not initialize provider private state for nd_vrfs.")
		return diagnostics
	}
	if len(pairs) == 0 {
		return private.SetKey(ctx, deployRetryPairsPrivateKey, nil)
	}
	stored := deployRetryPairsPrivateValue{
		Version: deployRetryPairsPrivateVersion,
		Pairs:   make([]deployRetryPairPrivateValue, 0, len(pairs)),
	}
	for _, id := range sortedAttachmentIDs(pairs) {
		intent := pairs[id]
		stored.Pairs = append(stored.Pairs, deployRetryPairPrivateValue{
			VRFName: id.VRFName, SwitchID: id.SwitchID, VRFID: intent.vni,
		})
	}
	payload, err := json.Marshal(stored)
	if err != nil {
		diagnostics.AddError("Unable to Store VRF Private State", "The deployment retry marker could not be encoded.")
		return diagnostics
	}
	diagnostics.Append(private.SetKey(ctx, deployRetryPairsPrivateKey, payload)...)
	return diagnostics
}

func readInitialImportMarker(ctx context.Context, private privateStateReader) (bool, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if private == nil {
		return false, diagnostics
	}
	raw, getDiagnostics := private.GetKey(ctx, initialImportReadPrivateKey)
	diagnostics.Append(getDiagnostics...)
	if diagnostics.HasError() || len(raw) == 0 {
		return false, diagnostics
	}
	if string(raw) != "true" {
		diagnostics.AddError("Invalid VRF Private State", "The initial import read marker was invalid. Import the resource again or restore a valid state backup.")
		return false, diagnostics
	}
	return true, diagnostics
}

func writeInitialImportMarker(ctx context.Context, private privateStateWriter, enabled bool) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if private == nil {
		diagnostics.AddError("Unable to Store VRF Private State", "Terraform did not initialize provider private state for nd_vrfs.")
		return diagnostics
	}
	if !enabled {
		return private.SetKey(ctx, initialImportReadPrivateKey, nil)
	}
	return private.SetKey(ctx, initialImportReadPrivateKey, []byte("true"))
}

func readConcealedBGPMarkers(ctx context.Context, private privateStateReader) (map[string]struct{}, diag.Diagnostics) {
	markers := make(map[string]struct{})
	var diagnostics diag.Diagnostics
	if private == nil {
		return markers, diagnostics
	}
	raw, getDiagnostics := private.GetKey(ctx, concealedBGPPrivateKey)
	diagnostics.Append(getDiagnostics...)
	if diagnostics.HasError() || len(raw) == 0 {
		return markers, diagnostics
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		diagnostics.AddError("Invalid VRF Private State", "The concealed BGP credential marker could not be decoded. Import the resource again or restore a valid state backup.")
		return markers, diagnostics
	}
	for _, name := range names {
		if name == "" {
			diagnostics.AddError("Invalid VRF Private State", "The concealed BGP credential marker contained an empty VRF name.")
			return markers, diagnostics
		}
		markers[name] = struct{}{}
	}
	return markers, diagnostics
}

func writeConcealedBGPMarkers(ctx context.Context, private privateStateWriter, markers map[string]struct{}) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if private == nil {
		diagnostics.AddError("Unable to Store VRF Private State", "Terraform did not initialize provider private state for nd_vrfs.")
		return diagnostics
	}
	if len(markers) == 0 {
		return private.SetKey(ctx, concealedBGPPrivateKey, nil)
	}
	names := slices.Sorted(maps.Keys(markers))
	payload, err := json.Marshal(names)
	if err != nil {
		diagnostics.AddError("Unable to Store VRF Private State", "The concealed BGP credential marker could not be encoded.")
		return diagnostics
	}
	diagnostics.Append(private.SetKey(ctx, concealedBGPPrivateKey, payload)...)
	return diagnostics
}
