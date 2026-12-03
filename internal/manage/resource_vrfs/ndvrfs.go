// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_vrfs

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"terraform-provider-nd/internal/common/ndapi"
	commontypes "terraform-provider-nd/internal/common/types"
	"terraform-provider-nd/internal/manage/api"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

const (
	defaultVRFMTU               int64 = 9216
	defaultVRFRoutingTag        int64 = 12345
	defaultVRFRouteMap                = "FABRIC-RMAP-REDIST-SUBNET"
	defaultVRFMaxBGPPaths       int64 = 1
	defaultVRFMaxIBGPPaths      int64 = 2
	defaultVRFAllowAsInNum      int64 = 3
	maxFabricNameCharacters           = 64
	maxVRFNameCharacters              = 94
	attachmentPageSize                = 500
	attachmentPollInterval            = 7 * time.Second
	attachmentDeployTimeout           = 2 * time.Minute
	attachmentDeployMaxAttempts       = 3
	attachmentNoProgressPolls         = 3
)

type vrfFabricResponse struct {
	Name       string `json:"name"`
	Category   string `json:"category"`
	Management struct {
		Type                    string `json:"type"`
		L3VNIWithoutVLANDefault *bool  `json:"l3VniNoVlanDefaultOption"`
	} `json:"management"`
}

type vrfOperationResponse struct {
	Results []vrfOperationResult `json:"results"`
}

type vrfOperationResult struct {
	VRFName string `json:"vrfName"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type vrfOperationSummary struct {
	Accepted       []string
	Failed         []string
	FailedMessages map[string]string
	Missing        []string
	Duplicate      []string
	Unexpected     []string
}

type attachmentID struct {
	VRFName  string
	SwitchID string
}

type resolvedAttachment struct {
	ID       attachmentID
	Selector string
	Config   AttachmentsValue
}

type remoteAttachment struct {
	ID       attachmentID
	Value    NDFCAttachmentsValue
	Base     map[string]any
	Attached bool
}

type attachmentOperationResponse struct {
	Results []attachmentOperationResult `json:"results"`
}

type attachmentOperationResult struct {
	VRFName  string `json:"vrfName"`
	SwitchID string `json:"switchId"`
	Status   string `json:"status"`
}

type attachmentSubmitOutcome uint8

const (
	attachmentSubmitRejected attachmentSubmitOutcome = iota
	attachmentSubmitNotSent
	attachmentSubmitAmbiguous
	attachmentSubmitAccepted
)

type attachmentCounts struct {
	Remaining *int `json:"remaining"`
	Total     *int `json:"total"`
}

type normalizedCounts struct {
	Remaining int
	Total     int
}

type attachmentMetadata struct {
	Counts *attachmentCounts `json:"counts"`
}

type attachmentQueryEnvelope struct {
	Attachments *[]json.RawMessage  `json:"attachments"`
	Meta        *attachmentMetadata `json:"meta"`
	Metadata    *attachmentMetadata `json:"metadata"`
}

func (r *vrfsResource) createVRFs(ctx context.Context, plan, config VrfsModel, concealedOut *map[string]struct{}) (*VrfsModel, error) {
	configured, err := terraformVRFValues(ctx, config)
	if err != nil {
		return nil, err
	}
	definitionValues := make(map[string]VrfsValue, len(configured))
	for name, value := range configured {
		effective, err := effectiveBGPCredentials(value, VrfsValue{}, false)
		if err != nil {
			return nil, fmt.Errorf("VRF %q: %w", name, err)
		}
		definitionValues[name] = effective
	}
	fabricName := config.FabricName.ValueString()
	names := slices.Sorted(maps.Keys(configured))
	if len(names) == 0 {
		return refreshVRFModel(ctx, r, plan, nil, true, nil, concealedOut)
	}
	fabric, vrfType, err := r.readVRFFabric(ctx, fabricName)
	if err != nil {
		return nil, err
	}
	desiredAttachments, err := r.resolveAttachmentSelectors(ctx, fabricName, configured, false)
	if err != nil {
		return nil, err
	}

	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	for _, name := range names {
		request := client.Definition(name)
		response, err := request.Get(opts.Mods(nil)...)
		err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), response, err)
		if err == nil {
			return nil, fmt.Errorf("VRF %q already exists in fabric %q; import it instead of creating it", name, fabricName)
		}
		if !errors.Is(err, ndapi.ErrNotFound) {
			return nil, fmt.Errorf("VRF %q read failed: %w", name, err)
		}
	}

	definitions, err := prepareVRFCreateRequests(ctx, fabricName, vrfType, fabric.Management.L3VNIWithoutVLANDefault, names, definitionValues)
	if err != nil {
		return nil, err
	}
	mutationErr := r.createVRFDefinitions(ctx, fabricName, definitions)
	if mutationErr == nil && len(desiredAttachments) != 0 {
		_, _, mutationErr = r.reconcileDesiredAttachments(ctx, fabricName, vrfType, desiredAttachments)
	}

	deployTargets := make(map[attachmentID]struct{})
	deployFailed := false
	if mutationErr == nil {
		deployTargets = configuredDeployTargets(config, configured, desiredAttachments)
		if err := r.deployVRFAttachments(ctx, fabricName, deployTargets, false); err != nil {
			mutationErr = err
			deployFailed = true
		}
	}
	refreshed, refreshErr := refreshVRFModel(ctx, r, plan, names, true, nil, concealedOut)
	var retryStateErr error
	if deployFailed && refreshed != nil {
		retryStateErr = preserveDeployRetryState(ctx, refreshed, config, configured, deployTargets)
	}
	return refreshed, errors.Join(mutationErr, refreshErr, retryStateErr)
}

func (r *vrfsResource) readVRFs(ctx context.Context, state VrfsModel, readAttachments bool, priorConcealed map[string]struct{}, concealedOut *map[string]struct{}) (*VrfsModel, bool, error) {
	values, err := terraformVRFValues(ctx, state)
	if err != nil {
		return nil, false, err
	}
	names := slices.Sorted(maps.Keys(values))
	refreshed, err := refreshVRFModel(ctx, r, state, names, readAttachments, priorConcealed, concealedOut)
	if err != nil {
		return nil, false, err
	}
	if len(names) != 0 && len(refreshed.Vrfs.Elements()) == 0 {
		return nil, true, nil
	}
	return refreshed, false, nil
}

func (r *vrfsResource) updateVRFs(ctx context.Context, plan, config, state VrfsModel, priorConcealed map[string]struct{}, concealedOut *map[string]struct{}) (*VrfsModel, error) {
	configured, err := terraformVRFValues(ctx, config)
	if err != nil {
		return nil, err
	}
	prior, err := terraformVRFValues(ctx, state)
	if err != nil {
		return nil, err
	}
	if err := validateDeployPolicyTransition(config, state, configured, prior); err != nil {
		return nil, err
	}
	definitionValues := make(map[string]VrfsValue, len(configured))
	for name, value := range configured {
		previous, hadPrevious := prior[name]
		effective, err := effectiveBGPCredentials(value, previous, hadPrevious)
		if err != nil {
			return nil, fmt.Errorf("VRF %q: %w", name, err)
		}
		definitionValues[name] = effective
	}
	planData := plan.GetModelData()
	stateData := state.GetModelData()

	adds, deletes, updates := classifyVRFChanges(configured, prior, planData, stateData)
	for _, name := range updates {
		if _, marked := priorConcealed[name]; marked && !hasCompleteBGPCredentials(definitionValues[name]) {
			return nil, fmt.Errorf("VRF %q has a concealed BGP credential; configure both bgp_password and bgp_password_type before changing its definition", name)
		}
		if !configured[name].VrfId.IsNull() && !configured[name].VrfId.IsUnknown() &&
			!prior[name].VrfId.IsNull() && configured[name].VrfId.ValueInt64() != prior[name].VrfId.ValueInt64() {
			return nil, fmt.Errorf("VRF %q vrf_id is immutable after creation", name)
		}
	}

	fabricName := config.FabricName.ValueString()
	fabric, vrfType, err := r.readVRFFabric(ctx, fabricName)
	if err != nil {
		return nil, err
	}
	desiredAttachments, err := r.resolveAttachmentSelectors(ctx, fabricName, configured, false)
	if err != nil {
		return nil, err
	}
	pendingCleanup, err := r.resolveAttachmentSelectors(ctx, fabricName, prior, true)
	if err != nil {
		return nil, err
	}
	var createDefinitions []map[string]any
	var removeNames []string
	removedAttachments := make(map[attachmentID]struct{})
	detachedAttachments := make(map[attachmentID]struct{})
	var touchedAttachments map[attachmentID]struct{}
	var attachmentWriteAttempted bool
	var attemptedCreates []string
	refreshFailedUpdate := func(cause error) (*VrfsModel, error) {
		names := sortedUniqueStrings(append(slices.Sorted(maps.Keys(prior)), attemptedCreates...))
		var newAliases map[attachmentID]resolvedAttachment
		if attachmentWriteAttempted {
			newAliases = desiredAttachments
		}
		// Base recovery on prior state so an unapplied deployment policy is not recorded.
		refreshed, err := refreshVRFModelWithAliases(ctx, r, state, names, true, priorConcealed, concealedOut, newAliases, detachedAttachments)
		return refreshed, errors.Join(cause, err)
	}
	mutationStarted := false
	preflightErr := func() error {
		existingUpdates := make([]string, 0, len(updates))
		for _, name := range updates {
			current, base, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
			if err != nil {
				return err
			}
			if !found {
				adds = append(adds, name)
				continue
			}
			if err := prepareDefinitionUpdate(ctx, base, definitionValues[name], current); err != nil {
				return fmt.Errorf("VRF %q: %w", name, err)
			}
			existingUpdates = append(existingUpdates, name)
		}
		updates = existingUpdates

		removeNames = make([]string, 0, len(deletes))
		for _, name := range deletes {
			_, _, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			removeNames = append(removeNames, name)
		}

		adds = sortedUniqueStrings(adds)
		for _, name := range adds {
			_, _, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
			if err != nil {
				return err
			}
			if found {
				return fmt.Errorf("VRF %q already exists in fabric %q; import it instead of adding it", name, fabricName)
			}
		}
		var err error
		createDefinitions, err = prepareVRFCreateRequests(ctx, fabricName, vrfType, fabric.Management.L3VNIWithoutVLANDefault, adds, definitionValues)
		if err != nil {
			return err
		}
		managedAttachments, err := r.queryManagedAttachments(ctx, fabricName, vrfType, slices.Sorted(maps.Keys(prior)), pendingCleanup)
		if err != nil {
			return err
		}
		for id, attachment := range managedAttachments {
			if _, keep := desiredAttachments[id]; keep {
				continue
			}
			if attachment.Attached {
				removedAttachments[id] = struct{}{}
			} else {
				detachedAttachments[id] = struct{}{}
			}
		}
		if len(removedAttachments) != 0 {
			mutationStarted = true
			accepted, err := r.detachVRFAttachments(ctx, fabricName, removedAttachments)
			maps.Copy(detachedAttachments, accepted)
			return err
		}
		return nil
	}()
	if preflightErr != nil {
		var cleanupErr error
		if len(detachedAttachments) != 0 {
			cleanupErr = r.deployVRFAttachments(ctx, fabricName, detachedAttachments, true)
		}
		if !mutationStarted {
			return nil, errors.Join(preflightErr, cleanupErr)
		}
		return refreshFailedUpdate(errors.Join(preflightErr, cleanupErr))
	}
	if len(detachedAttachments) != 0 {
		if err := r.deployVRFAttachments(ctx, fabricName, detachedAttachments, true); err != nil {
			return refreshFailedUpdate(err)
		}
	}

	mutationErr := func() error {
		if len(removeNames) != 0 {
			mutationStarted = true
			if err := r.removeVRFDefinitions(ctx, fabricName, removeNames); err != nil {
				return err
			}
		}
		for _, name := range updates {
			current, base, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("VRF %q disappeared before its update could be applied", name)
			}
			if err := prepareDefinitionUpdate(ctx, base, definitionValues[name], current); err != nil {
				return fmt.Errorf("VRF %q: %w", name, err)
			}
			mutationStarted = true
			if err := r.replaceVRFDefinition(ctx, fabricName, name, pruneDefinition(base)); err != nil {
				return err
			}
		}

		attemptedCreates = adds
		mutationStarted = mutationStarted || len(attemptedCreates) != 0
		if err := r.createVRFDefinitions(ctx, fabricName, createDefinitions); err != nil {
			return err
		}
		var err error
		touchedAttachments, attachmentWriteAttempted, err = r.reconcileDesiredAttachments(ctx, fabricName, vrfType, desiredAttachments)
		mutationStarted = mutationStarted || attachmentWriteAttempted
		return err
	}()

	deployTargets := make(map[attachmentID]struct{})
	deployFailed := false
	if mutationErr != nil && !mutationStarted {
		return nil, mutationErr
	}
	if mutationErr == nil {
		definitionChanges := make(map[string]struct{})
		for _, name := range adds {
			definitionChanges[name] = struct{}{}
		}
		for _, name := range updates {
			definitionChanges[name] = struct{}{}
		}
		for _, name := range removeNames {
			definitionChanges[name] = struct{}{}
		}
		deployTargets = updateDeployTargets(config, state, configured, prior, desiredAttachments, definitionChanges, touchedAttachments)
		if err := r.deployVRFAttachments(ctx, fabricName, deployTargets, false); err != nil {
			mutationErr = err
			deployFailed = true
		}
	}
	if mutationErr != nil {
		refreshed, err := refreshFailedUpdate(mutationErr)
		if deployFailed && refreshed != nil {
			err = errors.Join(err, preserveDeployRetryState(ctx, refreshed, config, configured, deployTargets))
		}
		return refreshed, err
	}
	return refreshVRFModel(ctx, r, plan, slices.Sorted(maps.Keys(configured)), true, priorConcealed, concealedOut)
}

func (r *vrfsResource) deleteVRFs(ctx context.Context, state VrfsModel, priorConcealed map[string]struct{}, concealedOut *map[string]struct{}) (*VrfsModel, error) {
	values, err := terraformVRFValues(ctx, state)
	if err != nil {
		return nil, err
	}
	names := slices.Sorted(maps.Keys(values))
	if len(names) == 0 {
		return nil, nil
	}
	fabricName := state.FabricName.ValueString()
	_, vrfType, err := r.readVRFFabric(ctx, fabricName)
	if err != nil {
		return nil, err
	}
	pendingCleanup, err := r.resolveAttachmentSelectors(ctx, fabricName, values, true)
	if err != nil {
		return nil, err
	}

	mutationStarted := false
	var existing []string
	attachments := make(map[attachmentID]struct{})
	detachedAttachments := make(map[attachmentID]struct{})
	preflightErr := func() error {
		existing = make([]string, 0, len(names))
		for _, name := range names {
			_, _, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			existing = append(existing, name)
		}
		managedAttachments, err := r.queryManagedAttachments(ctx, fabricName, vrfType, existing, pendingCleanup)
		if err != nil {
			return err
		}
		for id, attachment := range managedAttachments {
			if attachment.Attached {
				attachments[id] = struct{}{}
			} else {
				detachedAttachments[id] = struct{}{}
			}
		}
		if len(attachments) != 0 {
			mutationStarted = true
			accepted, err := r.detachVRFAttachments(ctx, fabricName, attachments)
			maps.Copy(detachedAttachments, accepted)
			return err
		}
		return nil
	}()
	if preflightErr != nil {
		var cleanupErr error
		if len(detachedAttachments) != 0 {
			cleanupErr = r.deployVRFAttachments(ctx, fabricName, detachedAttachments, true)
		}
		if !mutationStarted {
			return nil, errors.Join(preflightErr, cleanupErr)
		}
		survivors, refreshErr := refreshVRFModelWithAliases(ctx, r, state, names, true, priorConcealed, concealedOut, nil, detachedAttachments)
		return survivors, errors.Join(preflightErr, cleanupErr, refreshErr)
	}
	if len(detachedAttachments) != 0 {
		if err := r.deployVRFAttachments(ctx, fabricName, detachedAttachments, true); err != nil {
			survivors, refreshErr := refreshVRFModelWithAliases(ctx, r, state, names, true, priorConcealed, concealedOut, nil, detachedAttachments)
			return survivors, errors.Join(err, refreshErr)
		}
	}
	if len(existing) == 0 {
		return nil, nil
	}
	mutationErr := r.removeVRFDefinitions(ctx, fabricName, existing)
	if mutationErr == nil {
		return nil, nil
	}
	survivors, refreshErr := refreshVRFModel(ctx, r, state, names, true, priorConcealed, concealedOut)
	return survivors, errors.Join(mutationErr, refreshErr)
}

func (r *vrfsResource) importVRFs(ctx context.Context, id string, concealedOut *map[string]struct{}) (*VrfsModel, error) {
	fabricName, names, err := parseVRFsImportID(id)
	if err != nil {
		return nil, err
	}
	base, err := importSkeleton(ctx, fabricName, names)
	if err != nil {
		return nil, err
	}
	suppressImportedCredentials := make(map[string]struct{}, len(names))
	for _, name := range names {
		suppressImportedCredentials[name] = struct{}{}
	}
	refreshed, err := refreshVRFModel(ctx, r, *base, names, false, suppressImportedCredentials, concealedOut)
	if err != nil {
		return nil, err
	}
	// Import requires every requested VRF in the same readback used for state.
	observed := refreshed.Vrfs.Elements()
	var missing []string
	for _, name := range names {
		if _, found := observed[name]; !found {
			missing = append(missing, name)
		}
	}
	if len(missing) != 0 {
		return nil, fmt.Errorf("cannot import missing VRFs: %s", strings.Join(missing, ", "))
	}
	return refreshed, nil
}

func (r *vrfsResource) readVRFFabric(ctx context.Context, fabricName string) (vrfFabricResponse, string, error) {
	var fabric vrfFabricResponse
	fabricAPI := api.NewFabricAPI(r.manageClient.ApiClient, ndapi.DefaultFabric)
	fabricAPI.FabricName = url.PathEscape(fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := fabricAPI.Get(opts.Mods(nil)...)
	if err != nil {
		return fabric, "", fmt.Errorf("fabric %q lookup failed: %w", fabricName, err)
	}
	if err := json.Unmarshal(response, &fabric); err != nil {
		return fabric, "", fmt.Errorf("fabric %q response was malformed", fabricName)
	}
	if fabric.Name != fabricName || fabric.Category != "fabric" {
		return fabric, "", fmt.Errorf("fabric %q is not a standalone fabric", fabricName)
	}
	vrfType := ""
	switch fabric.Management.Type {
	case "vxlanIbgp", "vxlanEbgp":
		vrfType = fabric.Management.Type
	default:
		return fabric, "", fmt.Errorf("fabric %q has unsupported management type %q", fabricName, fabric.Management.Type)
	}
	return fabric, vrfType, nil
}

func (r *vrfsResource) readVRFDefinition(ctx context.Context, fabricName, name, vrfType string) (NDFCVrfsValue, map[string]any, bool, error) {
	var value NDFCVrfsValue
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).
		Definition(name)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := client.Get(opts.Mods(nil)...)
	err = ndapi.ClassifyRequestError(http.MethodGet, client.GetUrl(), response, err)
	if errors.Is(err, ndapi.ErrNotFound) {
		return value, nil, false, nil
	}
	if err != nil {
		return value, nil, false, fmt.Errorf("VRF %q read failed: %w", name, err)
	}
	base, err := definitionWriteBase(response)
	if err != nil {
		return value, nil, false, err
	}
	if err := json.Unmarshal(response, &value); err != nil {
		return value, nil, false, fmt.Errorf("VRF %q response was malformed", name)
	}
	var status struct {
		VRFStatus string `json:"vrfStatus"`
	}
	_ = json.Unmarshal(response, &status)
	value.VrfStatus = status.VRFStatus
	if value.FabricName != fabricName || value.VrfName != name || value.VrfType != vrfType {
		return value, nil, false, fmt.Errorf("VRF %q response identity did not match the request", name)
	}
	canonicalizeDefinition(&value)
	return value, base, true, nil
}

func (r *vrfsResource) createVRFDefinitions(ctx context.Context, fabricName string, definitions []map[string]any) error {
	if len(definitions) == 0 {
		return nil
	}
	requested := make([]string, 0, len(definitions))
	for _, definition := range definitions {
		name, _ := definition["vrfName"].(string)
		requested = append(requested, name)
	}
	payload, err := json.Marshal(map[string]any{"vrfs": definitions})
	if err != nil {
		return fmt.Errorf("VRF create payload could not be encoded")
	}
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Definitions()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := client.Post(payload, &opts)
	response := []byte(result.Raw)
	err = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), response, err)
	if err != nil {
		return fmt.Errorf("VRF create request failed: %w", err)
	}
	summary, err := validateVRFOperationResults(requested, response)
	if err != nil {
		return fmt.Errorf("VRF create response was malformed")
	}
	for _, definition := range definitions {
		fabricData, _ := definition["fabricData"].(map[string]any)
		if password, _ := fabricData["bgpPassword"].(string); password != "" {
			// ND can include request data in an error message.
			summary.FailedMessages = nil
			break
		}
	}
	return summary.err("create")
}

func (r *vrfsResource) replaceVRFDefinition(ctx context.Context, fabricName, name string, definition map[string]any) error {
	payload, err := json.Marshal(definition)
	if err != nil {
		return fmt.Errorf("VRF %q update payload could not be encoded", name)
	}
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).
		Definition(name)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := client.Put(payload, &opts)
	err = ndapi.ClassifyRequestError(http.MethodPut, client.PutUrl(), []byte(result.Raw), err)
	if err != nil {
		return fmt.Errorf("VRF %q update request failed: %w", name, err)
	}
	return nil
}

func (r *vrfsResource) removeVRFDefinitions(ctx context.Context, fabricName string, names []string) error {
	sort.Strings(names)
	payload, err := json.Marshal(map[string]any{"vrfNames": names})
	if err != nil {
		return fmt.Errorf("VRF remove payload could not be encoded")
	}
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Remove()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := client.Post(payload, &opts)
	response := []byte(result.Raw)
	err = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), response, err)
	if err != nil {
		return fmt.Errorf("VRF remove request failed: %w", err)
	}
	summary, err := validateVRFOperationResults(names, response)
	if err != nil {
		return fmt.Errorf("VRF remove response was malformed")
	}
	remainingFailed := make([]string, 0, len(summary.Failed))
	for _, name := range summary.Failed {
		client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).
			Definition(name)
		response, err := client.Get(opts.Mods(nil)...)
		err = ndapi.ClassifyRequestError(http.MethodGet, client.GetUrl(), response, err)
		if errors.Is(err, ndapi.ErrNotFound) {
			summary.Accepted = append(summary.Accepted, name)
			continue
		}
		if err != nil {
			return errors.Join(summary.err("remove"), fmt.Errorf("VRF %q failed-result verification failed: %w", name, err))
		}
		remainingFailed = append(remainingFailed, name)
	}
	summary.Failed = remainingFailed
	if err := summary.err("remove"); err != nil {
		return err
	}
	for _, name := range names {
		client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).
			Definition(name)
		response, err := client.Get(opts.Mods(nil)...)
		err = ndapi.ClassifyRequestError(http.MethodGet, client.GetUrl(), response, err)
		if errors.Is(err, ndapi.ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("VRF %q post-remove check failed: %w", name, err)
		}
		return fmt.Errorf("VRF %q still exists after remove", name)
	}
	return nil
}

func validateVRFOperationResults(requested []string, body []byte) (vrfOperationSummary, error) {
	var summary vrfOperationSummary
	var decoded vrfOperationResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return summary, err
	}
	expected := make(map[string]struct{}, len(requested))
	for _, name := range requested {
		expected[name] = struct{}{}
	}
	results := make(map[string][]vrfOperationResult, len(decoded.Results))
	for _, result := range decoded.Results {
		if _, ok := expected[result.VRFName]; !ok {
			summary.Unexpected = append(summary.Unexpected, result.VRFName)
			continue
		}
		results[result.VRFName] = append(results[result.VRFName], result)
	}
	for _, name := range requested {
		matches := results[name]
		switch len(matches) {
		case 0:
			summary.Missing = append(summary.Missing, name)
		case 1:
			if matches[0].Status == "success" {
				summary.Accepted = append(summary.Accepted, name)
			} else {
				summary.Failed = append(summary.Failed, name)
				if message := strings.TrimSpace(matches[0].Message); message != "" {
					if summary.FailedMessages == nil {
						summary.FailedMessages = make(map[string]string)
					}
					summary.FailedMessages[name] = message
				}
			}
		default:
			summary.Duplicate = append(summary.Duplicate, name)
		}
	}
	return summary, nil
}

func (summary vrfOperationSummary) err(operation string) error {
	sort.Strings(summary.Accepted)
	sort.Strings(summary.Failed)
	sort.Strings(summary.Missing)
	sort.Strings(summary.Duplicate)
	sort.Strings(summary.Unexpected)
	if len(summary.Failed) != 0 || len(summary.Missing) != 0 || len(summary.Duplicate) != 0 || len(summary.Unexpected) != 0 {
		err := fmt.Errorf("VRF %s results were incomplete: accepted=%v failed=%v missing=%v duplicate=%v unexpected=%v", operation, summary.Accepted, summary.Failed, summary.Missing, summary.Duplicate, summary.Unexpected)
		for _, name := range summary.Failed {
			if message := summary.FailedMessages[name]; message != "" {
				err = errors.Join(err, fmt.Errorf("Nexus Dashboard, VRF %q: %s", name, message))
			}
		}
		return err
	}
	return nil
}

func terraformAttachmentValues(ctx context.Context, value VrfsValue) (map[string]AttachmentsValue, error) {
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

// A SwitchDB cache miss resolves selectors through the shared inventory API.
func (r *vrfsResource) resolveAttachmentSelectors(ctx context.Context, fabricName string, values map[string]VrfsValue, cleanupOnly bool) (map[attachmentID]resolvedAttachment, error) {
	resolved := make(map[attachmentID]resolvedAttachment)
	for _, vrfName := range slices.Sorted(maps.Keys(values)) {
		attachments, err := terraformAttachmentValues(ctx, values[vrfName])
		if err != nil {
			return nil, fmt.Errorf("VRF %q: %w", vrfName, err)
		}
		for _, selector := range slices.Sorted(maps.Keys(attachments)) {
			configured := attachments[selector]
			if cleanupOnly && !hasUnfinishedDetach(configured) {
				continue
			}
			if configured.IsNull() || configured.IsUnknown() {
				return nil, fmt.Errorf("VRF %q attachment selector %q must have a known object value", vrfName, selector)
			}
			var entryFound bool
			var switchID string
			if parsed := net.ParseIP(selector); parsed != nil {
				if parsed.To4() == nil {
					return nil, fmt.Errorf("VRF %q attachment selector %q must be a switch serial number or management IPv4 address", vrfName, selector)
				}
				switchID, entryFound = r.manageClient.SwitchDB.GetSerialByIP(ctx, fabricName, selector)
			} else {
				entry, ok := r.manageClient.SwitchDB.GetSwitchBySerial(ctx, fabricName, selector)
				if ok && entry != nil {
					switchID = entry.SerialNumber
					entryFound = true
				}
			}
			if !entryFound || switchID == "" {
				return nil, fmt.Errorf("VRF %q attachment selector %q does not identify a switch in fabric %q", vrfName, selector, fabricName)
			}
			id := attachmentID{VRFName: vrfName, SwitchID: switchID}
			if previous, duplicate := resolved[id]; duplicate {
				return nil, fmt.Errorf("VRF %q attachment selectors %q and %q resolve to the same switch %q", vrfName, previous.Selector, selector, switchID)
			}
			resolved[id] = resolvedAttachment{ID: id, Selector: selector, Config: configured}
		}
	}
	return resolved, nil
}

func (r *vrfsResource) queryVRFAttachments(ctx context.Context, fabricName, vrfName string) (map[attachmentID]remoteAttachment, error) {
	payload, err := json.Marshal(map[string]any{"vrfNames": []string{vrfName}})
	if err != nil {
		return nil, fmt.Errorf("VRF %q attachment query payload could not be encoded", vrfName)
	}
	result := make(map[attachmentID]remoteAttachment)
	offset := 0
	total := -1
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	for {
		request := client.AttachmentQuery(offset, attachmentPageSize)
		responseResult, requestErr := request.Post(payload, &opts)
		response := []byte(responseResult.Raw)
		err = requestErr
		err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), response, err)
		if err != nil {
			return nil, fmt.Errorf("VRF %q attachment query failed: %w", vrfName, err)
		}
		var envelope attachmentQueryEnvelope
		if err := json.Unmarshal(response, &envelope); err != nil {
			return nil, fmt.Errorf("VRF %q attachment query response was malformed", vrfName)
		}
		if envelope.Attachments == nil {
			return nil, fmt.Errorf("VRF %q attachment query response omitted attachments", vrfName)
		}
		counts, err := normalizedAttachmentCounts(envelope.Meta, envelope.Metadata)
		if err != nil {
			return nil, fmt.Errorf("VRF %q attachment query pagination was invalid: %w", vrfName, err)
		}
		if total == -1 {
			total = counts.Total
		} else if total != counts.Total {
			return nil, fmt.Errorf("VRF %q attachment query total changed during pagination", vrfName)
		}
		for _, raw := range *envelope.Attachments {
			attachment, err := filterAttachmentRow(raw, vrfName)
			if err != nil {
				return nil, err
			}
			if _, duplicate := result[attachment.ID]; duplicate {
				return nil, fmt.Errorf("VRF %q attachment query returned duplicate switch %q", vrfName, attachment.ID.SwitchID)
			}
			result[attachment.ID] = attachment
		}
		offset += len(*envelope.Attachments)
		if offset > total || counts.Remaining != total-offset {
			return nil, fmt.Errorf("VRF %q attachment query counts did not match returned rows", vrfName)
		}
		if counts.Remaining == 0 {
			return result, nil
		}
		if len(*envelope.Attachments) == 0 || offset >= total {
			return nil, fmt.Errorf("VRF %q attachment query did not make pagination progress", vrfName)
		}
	}
}

func normalizedAttachmentCounts(meta, metadata *attachmentMetadata) (normalizedCounts, error) {
	var result normalizedCounts
	var selected *attachmentCounts
	if meta != nil {
		selected = meta.Counts
	}
	if metadata != nil && metadata.Counts != nil {
		if selected != nil && !equalAttachmentCounts(selected, metadata.Counts) {
			return result, fmt.Errorf("meta and metadata counts conflict")
		}
		selected = metadata.Counts
	}
	if selected == nil || selected.Total == nil || selected.Remaining == nil {
		return result, fmt.Errorf("counts are missing")
	}
	result = normalizedCounts{Total: *selected.Total, Remaining: *selected.Remaining}
	if result.Total < 0 || result.Remaining < 0 || result.Remaining > result.Total {
		return result, fmt.Errorf("counts are out of range")
	}
	return result, nil
}

func equalAttachmentCounts(left, right *attachmentCounts) bool {
	if left == nil || right == nil || left.Total == nil || right.Total == nil || left.Remaining == nil || right.Remaining == nil {
		return left == right
	}
	return *left.Total == *right.Total && *left.Remaining == *right.Remaining
}

func filterAttachmentRow(raw json.RawMessage, expectedVRF string) (remoteAttachment, error) {
	var attachment remoteAttachment
	var source map[string]json.RawMessage
	if err := json.Unmarshal(raw, &source); err != nil {
		return attachment, fmt.Errorf("VRF %q attachment response row was malformed", expectedVRF)
	}
	var identity struct {
		VRFName  string `json:"vrfName"`
		SwitchID string `json:"switchId"`
		Attach   *bool  `json:"attach"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal(raw, &identity); err != nil || identity.VRFName != expectedVRF || identity.SwitchID == "" || identity.Attach == nil {
		return attachment, fmt.Errorf("VRF %q attachment response identity was invalid", expectedVRF)
	}
	if !knownVRFStatus(identity.Status) {
		return attachment, fmt.Errorf("VRF %q attachment %q returned unknown status %q", expectedVRF, identity.SwitchID, identity.Status)
	}
	attachment.ID = attachmentID{VRFName: identity.VRFName, SwitchID: identity.SwitchID}
	attachment.Attached = *identity.Attach
	attachment.Value.AttachState = identity.Status
	attachment.Value.Attached = identity.Attach
	if !attachment.Attached {
		return attachment, nil
	}

	allowedTop := stringSet(
		"vrfName", "switchId", "peerSwitchId", "switchName", "vlanId", "status", "attach",
		"extraConfig", "instanceValues", "errorMessage", "showVlan", "switchFabricName", "switchRole", "vrfId",
	)
	unsupported := make([]string, 0)
	for key := range source {
		if _, ok := allowedTop[key]; !ok {
			unsupported = append(unsupported, key)
		}
	}
	var value NDFCAttachmentsValue
	if err := json.Unmarshal(raw, &value); err != nil {
		return attachment, fmt.Errorf("VRF %q attachment %q response was malformed", expectedVRF, identity.SwitchID)
	}
	if value.PeerSwitchId != "" {
		unsupported = append(unsupported, "peerSwitchId")
	}
	base := map[string]any{
		"vrfName":  identity.VRFName,
		"switchId": identity.SwitchID,
	}
	for _, key := range []string{"vlanId", "extraConfig"} {
		if field, ok := source[key]; ok {
			decoded, err := decodeJSONValue(field)
			if err != nil {
				return attachment, fmt.Errorf("VRF %q attachment %q field %s was malformed", expectedVRF, identity.SwitchID, key)
			}
			base[key] = decoded
		}
	}
	if field, ok := source["instanceValues"]; ok && !bytes.Equal(bytes.TrimSpace(field), []byte("null")) {
		filtered, paths, err := filterWireObject(field, attachmentInstanceWireKeys(), "instanceValues")
		if err != nil {
			return attachment, fmt.Errorf("VRF %q attachment %q: %w", expectedVRF, identity.SwitchID, err)
		}
		unsupported = append(unsupported, paths...)
		if len(filtered) != 0 {
			base["instanceValues"] = filtered
		}
	}
	if len(unsupported) != 0 {
		sort.Strings(unsupported)
		return attachment, fmt.Errorf("VRF %q attachment %q contains unsupported remote fields: %s", expectedVRF, identity.SwitchID, strings.Join(unsupported, ", "))
	}
	canonicalizeAttachment(&value)
	attachment.Value = value
	attachment.Base = base
	return attachment, nil
}

func attachmentInstanceWireKeys() map[string]struct{} {
	return stringSet(
		"loopbackId", "loopbackIpv4Address", "loopbackIpv6Address", "routeTargetImport",
		"routeTargetExport", "evpnRouteTargetImport", "evpnRouteTargetExport", "enableVrfVpnRouteLeaking",
	)
}

func knownVRFStatus(status string) bool {
	switch status {
	case "deployed", "deploymentInProgress", "failed", "inProgress", "inSync", "notApplicable", "outOfSync", "pending", "previewInProgress", "success":
		return true
	default:
		return false
	}
}

func canonicalizeAttachment(value *NDFCAttachmentsValue) {
	value.InstanceValues.RouteTargetImport = canonicalStrings(value.InstanceValues.RouteTargetImport)
	value.InstanceValues.RouteTargetExport = canonicalStrings(value.InstanceValues.RouteTargetExport)
	value.InstanceValues.RouteTargetImportEvpn = canonicalStrings(value.InstanceValues.RouteTargetImportEvpn)
	value.InstanceValues.RouteTargetExportEvpn = canonicalStrings(value.InstanceValues.RouteTargetExportEvpn)
}

func (r *vrfsResource) writeVRFAttachments(ctx context.Context, fabricName, operation string, payloads map[attachmentID]map[string]any) (map[attachmentID]struct{}, error) {
	accepted := make(map[attachmentID]struct{})
	if len(payloads) == 0 {
		return accepted, nil
	}
	ids := sortedAttachmentIDs(payloads)
	attachments := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		attachments = append(attachments, payloads[id])
	}
	payload, err := json.Marshal(map[string]any{"attachments": attachments})
	if err != nil {
		return accepted, fmt.Errorf("VRF attachment %s payload could not be encoded", operation)
	}
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Attachments()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := client.Post(payload, &opts)
	response := []byte(result.Raw)
	err = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), response, err)
	if err != nil {
		return accepted, fmt.Errorf("VRF attachment %s request failed: %w", operation, err)
	}
	return validateAttachmentOperationResults(operation, ids, response)
}

func validateAttachmentOperationResults(operation string, requested []attachmentID, body []byte) (map[attachmentID]struct{}, error) {
	accepted := make(map[attachmentID]struct{})
	var decoded attachmentOperationResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return accepted, fmt.Errorf("VRF attachment %s response was malformed", operation)
	}
	expected := make(map[attachmentID]struct{}, len(requested))
	for _, id := range requested {
		expected[id] = struct{}{}
	}
	results := make(map[attachmentID][]attachmentOperationResult, len(decoded.Results))
	failed := make([]string, 0)
	unexpected := make([]string, 0)
	for _, result := range decoded.Results {
		id := attachmentID{VRFName: result.VRFName, SwitchID: result.SwitchID}
		if _, ok := expected[id]; !ok {
			unexpected = append(unexpected, attachmentLabel(id))
			continue
		}
		results[id] = append(results[id], result)
	}
	missing := make([]string, 0)
	duplicate := make([]string, 0)
	for _, id := range requested {
		matches := results[id]
		switch len(matches) {
		case 0:
			missing = append(missing, attachmentLabel(id))
		case 1:
			if matches[0].Status == "success" {
				accepted[id] = struct{}{}
			} else {
				failed = append(failed, attachmentLabel(id))
			}
		default:
			duplicate = append(duplicate, attachmentLabel(id))
		}
	}
	acceptedLabels := make([]string, 0, len(accepted))
	for id := range accepted {
		acceptedLabels = append(acceptedLabels, attachmentLabel(id))
	}
	sort.Strings(acceptedLabels)
	sort.Strings(duplicate)
	sort.Strings(failed)
	sort.Strings(unexpected)
	sort.Strings(missing)
	if len(failed) != 0 || len(unexpected) != 0 || len(missing) != 0 || len(duplicate) != 0 {
		return accepted, fmt.Errorf("VRF attachment %s results were incomplete: accepted=%v failed=%v missing=%v duplicate=%v unexpected=%v", operation, acceptedLabels, failed, missing, duplicate, unexpected)
	}
	return accepted, nil
}

func attachmentLabel(id attachmentID) string {
	return fmt.Sprintf("%q/%q", id.VRFName, id.SwitchID)
}

func sortedAttachmentIDs[T any](values map[attachmentID]T) []attachmentID {
	return slices.SortedFunc(maps.Keys(values), func(left, right attachmentID) int {
		if byName := cmp.Compare(left.VRFName, right.VRFName); byName != 0 {
			return byName
		}
		return cmp.Compare(left.SwitchID, right.SwitchID)
	})
}

func buildAttachmentPayload(ctx context.Context, desired resolvedAttachment, current remoteAttachment, definition NDFCVrfsValue) (map[string]any, error) {
	payload := maps.Clone(current.Base)
	if payload == nil {
		payload = make(map[string]any)
	}
	payload["vrfName"] = desired.ID.VRFName
	payload["switchId"] = desired.ID.SwitchID
	payload["attach"] = true
	if definition.VlanId == nil {
		delete(payload, "vlanId")
	} else {
		payload["vlanId"] = *definition.VlanId
	}

	setStringValue(payload, "extraConfig", desired.Config.FreeformConfig)
	instance, _ := payload["instanceValues"].(map[string]any)
	if instance != nil {
		instance = maps.Clone(instance)
	} else {
		instance = make(map[string]any)
	}
	setInt64Value(instance, "loopbackId", desired.Config.LoopbackId)
	setStringValue(instance, "loopbackIpv4Address", desired.Config.LoopbackIpv4)
	setStringValue(instance, "loopbackIpv6Address", desired.Config.LoopbackIpv6)
	if err := setStringSet(ctx, instance, "routeTargetImport", desired.Config.RouteTargetImport); err != nil {
		return nil, err
	}
	if err := setStringSet(ctx, instance, "routeTargetExport", desired.Config.RouteTargetExport); err != nil {
		return nil, err
	}
	if err := setStringSet(ctx, instance, "evpnRouteTargetImport", desired.Config.RouteTargetImportEvpn); err != nil {
		return nil, err
	}
	if err := setStringSet(ctx, instance, "evpnRouteTargetExport", desired.Config.RouteTargetExportEvpn); err != nil {
		return nil, err
	}
	setBoolValue(instance, "enableVrfVpnRouteLeaking", desired.Config.EnableVrfVpnRouteLeaking)
	if len(instance) != 0 {
		payload["instanceValues"] = instance
	} else {
		delete(payload, "instanceValues")
	}
	return payload, nil
}

func attachmentNeedsWrite(ctx context.Context, desired resolvedAttachment, current remoteAttachment, definition NDFCVrfsValue) (bool, error) {
	if !current.Attached {
		return true, nil
	}
	// ND can assign an attachment VLAN while the definition omits it.
	if pointerBool(definition.FabricData.L3vniWithoutVlan) {
		if current.Value.Vlan != nil {
			return true, nil
		}
	} else if definition.VlanId != nil && !equalConfiguredInt64(*definition.VlanId, current.Value.Vlan) {
		return true, nil
	}
	config := desired.Config
	if isKnownString(config.FreeformConfig) && config.FreeformConfig.ValueString() != current.Value.FreeformConfig {
		return true, nil
	}
	if isKnownInt64(config.LoopbackId) && !equalConfiguredInt64(config.LoopbackId.ValueInt64(), current.Value.InstanceValues.LoopbackId) {
		return true, nil
	}
	if isKnownString(config.LoopbackIpv4) && config.LoopbackIpv4.ValueString() != current.Value.InstanceValues.LoopbackIpv4 {
		return true, nil
	}
	if isKnownString(config.LoopbackIpv6) && config.LoopbackIpv6.ValueString() != current.Value.InstanceValues.LoopbackIpv6 {
		return true, nil
	}
	setComparisons := []struct {
		configured basetypes.SetValue
		current    []string
	}{
		{config.RouteTargetImport, current.Value.InstanceValues.RouteTargetImport},
		{config.RouteTargetExport, current.Value.InstanceValues.RouteTargetExport},
		{config.RouteTargetImportEvpn, current.Value.InstanceValues.RouteTargetImportEvpn},
		{config.RouteTargetExportEvpn, current.Value.InstanceValues.RouteTargetExportEvpn},
	}
	for _, comparison := range setComparisons {
		equal, err := configuredStringSetEqual(ctx, comparison.configured, comparison.current)
		if err != nil {
			return false, err
		}
		if !equal {
			return true, nil
		}
	}
	if isKnownBool(config.EnableVrfVpnRouteLeaking) && !equalConfiguredBool(config.EnableVrfVpnRouteLeaking.ValueBool(), current.Value.InstanceValues.EnableVrfVpnRouteLeaking) {
		return true, nil
	}
	return false, nil
}

func configuredStringSetEqual(ctx context.Context, configured basetypes.SetValue, current []string) (bool, error) {
	if configured.IsNull() || configured.IsUnknown() {
		return true, nil
	}
	values := make([]string, 0, len(configured.Elements()))
	if diagnostics := configured.ElementsAs(ctx, &values, false); diagnostics.HasError() {
		return false, fmt.Errorf("attachment route targets could not be decoded")
	}
	return slices.Equal(canonicalStrings(values), canonicalStrings(current)), nil
}

func equalConfiguredInt64(configured int64, current *int64) bool {
	return current != nil && configured == *current
}

func equalConfiguredBool(configured bool, current *bool) bool {
	return current != nil && configured == *current
}

func (r *vrfsResource) reconcileDesiredAttachments(ctx context.Context, fabricName, vrfType string, desired map[attachmentID]resolvedAttachment) (accepted map[attachmentID]struct{}, writeAttempted bool, err error) {
	if len(desired) == 0 {
		return nil, false, nil
	}
	byVRF := make(map[string][]attachmentID)
	for _, id := range sortedAttachmentIDs(desired) {
		byVRF[id.VRFName] = append(byVRF[id.VRFName], id)
	}
	payloads := make(map[attachmentID]map[string]any)
	vrfNames := slices.Sorted(maps.Keys(byVRF))
	for _, vrfName := range vrfNames {
		definition, _, found, err := r.readVRFDefinition(ctx, fabricName, vrfName, vrfType)
		if err != nil {
			return nil, false, err
		}
		if !found {
			return nil, false, fmt.Errorf("VRF %q was absent before attachment reconciliation", vrfName)
		}
		remote, err := r.queryVRFAttachments(ctx, fabricName, vrfName)
		if err != nil {
			return nil, false, err
		}
		for _, id := range byVRF[vrfName] {
			current := remote[id]
			changed, err := attachmentNeedsWrite(ctx, desired[id], current, definition)
			if err != nil {
				return nil, false, fmt.Errorf("VRF attachment %s: %w", attachmentLabel(id), err)
			}
			if !changed {
				continue
			}
			payload, err := buildAttachmentPayload(ctx, desired[id], current, definition)
			if err != nil {
				return nil, false, fmt.Errorf("VRF attachment %s: %w", attachmentLabel(id), err)
			}
			payloads[id] = payload
		}
	}
	accepted, err = r.writeVRFAttachments(ctx, fabricName, "reconcile", payloads)
	return accepted, len(payloads) != 0, err
}

func (r *vrfsResource) queryManagedAttachments(ctx context.Context, fabricName, vrfType string, names []string, pendingCleanup map[attachmentID]resolvedAttachment) (map[attachmentID]remoteAttachment, error) {
	managed := make(map[attachmentID]remoteAttachment)
	for _, name := range sortedUniqueStrings(names) {
		_, _, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		attachments, err := r.queryVRFAttachments(ctx, fabricName, name)
		if err != nil {
			return nil, err
		}
		for id, attachment := range attachments {
			_, needsCleanup := pendingCleanup[id]
			if attachment.Attached || needsCleanup && attachment.Value.AttachState != "notApplicable" {
				managed[id] = attachment
			}
		}
	}
	return managed, nil
}

func hasUnfinishedDetach(attachment AttachmentsValue) bool {
	return isKnownBool(attachment.Attached) && !attachment.Attached.ValueBool() &&
		isKnownString(attachment.AttachState) && attachment.AttachState.ValueString() != "notApplicable"
}

func (r *vrfsResource) detachVRFAttachments(ctx context.Context, fabricName string, ids map[attachmentID]struct{}) (map[attachmentID]struct{}, error) {
	payloads := make(map[attachmentID]map[string]any, len(ids))
	for _, id := range sortedAttachmentIDs(ids) {
		payloads[id] = map[string]any{
			"vrfName":  id.VRFName,
			"switchId": id.SwitchID,
			"attach":   false,
		}
	}
	accepted, detachErr := r.writeVRFAttachments(ctx, fabricName, "detach", payloads)
	if detachErr == nil {
		return accepted, nil
	}

	// A lost or malformed detach response does not prove that ND rejected the
	// write. Recover exact pairs from readback so accepted detaches still receive
	// their mandatory cleanup deployment during this Terraform operation.
	unknownByVRF := make(map[string][]attachmentID)
	for _, id := range sortedAttachmentIDs(ids) {
		if _, known := accepted[id]; !known {
			unknownByVRF[id.VRFName] = append(unknownByVRF[id.VRFName], id)
		}
	}
	vrfNames := slices.Sorted(maps.Keys(unknownByVRF))
	recoveryErrors := make([]error, 0)
	for _, vrfName := range vrfNames {
		attachments, err := r.queryVRFAttachments(ctx, fabricName, vrfName)
		if err != nil {
			recoveryErrors = append(recoveryErrors, fmt.Errorf("VRF %q detach readback failed: %w", vrfName, err))
			continue
		}
		for _, id := range unknownByVRF[vrfName] {
			attachment, found := attachments[id]
			if !found || !attachment.Attached {
				accepted[id] = struct{}{}
			}
		}
	}
	if len(accepted) == len(ids) && len(recoveryErrors) == 0 {
		return accepted, nil
	}
	return accepted, errors.Join(detachErr, errors.Join(recoveryErrors...))
}

func (r *vrfsResource) deployVRFAttachments(ctx context.Context, fabricName string, ids map[attachmentID]struct{}, cleanup bool) error {
	if len(ids) == 0 {
		return nil
	}
	byVRF := make(map[string][]string)
	for _, id := range sortedAttachmentIDs(ids) {
		byVRF[id.VRFName] = append(byVRF[id.VRFName], id.SwitchID)
	}
	vrfNames := slices.Sorted(maps.Keys(byVRF))

	groupErrors := make([]error, 0)
	for _, vrfName := range vrfNames {
		switchIDs := byVRF[vrfName]
		scope := map[string]any{"vrfNames": []string{vrfName}, "switchIds": switchIDs}
		payload, err := json.Marshal(scope)
		if err != nil {
			groupErrors = append(groupErrors, fmt.Errorf("VRF %q deploy scope could not be encoded", vrfName))
			continue
		}
		group := make(map[attachmentID]struct{}, len(switchIDs))
		for _, switchID := range switchIDs {
			group[attachmentID{VRFName: vrfName, SwitchID: switchID}] = struct{}{}
		}
		if err := r.convergeVRFAttachmentDeployment(ctx, fabricName, vrfName, group, payload, cleanup); err != nil {
			groupErrors = append(groupErrors, err)
			if ctx.Err() != nil {
				break
			}
		}
	}
	return errors.Join(groupErrors...)
}

func (r *vrfsResource) convergeVRFAttachmentDeployment(ctx context.Context, fabricName, vrfName string, ids map[attachmentID]struct{}, payload []byte, cleanup bool) error {
	operationCtx, cancel := context.WithTimeout(ctx, attachmentDeployTimeout)
	defer cancel()
	attempts := 0
	lastSignature := ""
	unchangedPolls := 0
	haveSignature := false
	lastUnresolved := attachmentLabels(ids)
	acceptedSubmission := false
	acceptedPollElapsed := false
	ambiguousSubmission := false
	sawNonConvergedDeploymentState := false
	var lastTransientErr error
	for {
		attachments, err := r.queryVRFAttachments(operationCtx, fabricName, vrfName)
		if err != nil {
			if operationCtx.Err() != nil {
				return attachmentDeploymentContextError(ctx, operationCtx, vrfName, attempts, lastUnresolved, lastTransientErr)
			}
			if !retryableVRFDeploymentError(operationCtx, err) {
				return fmt.Errorf("VRF %q attachment deployment polling failed: %w", vrfName, err)
			}
			lastTransientErr = err
		} else {
			converged, signature, unresolved := attachmentDeploymentObservation(ids, attachments, cleanup)
			lastUnresolved = unresolved
			if converged {
				if cleanup || acceptedSubmission && acceptedPollElapsed || ambiguousSubmission && sawNonConvergedDeploymentState {
					return nil
				}
			} else if acceptedSubmission || ambiguousSubmission {
				sawNonConvergedDeploymentState = true
			}
			if haveSignature && signature == lastSignature {
				unchangedPolls++
			} else {
				lastSignature = signature
				unchangedPolls = 0
				haveSignature = true
			}

			shouldSubmit := attempts == 0 || unchangedPolls >= attachmentNoProgressPolls && attempts < attachmentDeployMaxAttempts
			if shouldSubmit {
				attempts++
				outcome, submitErr := r.submitVRFAttachmentDeployment(operationCtx, fabricName, vrfName, payload)
				if operationCtx.Err() != nil {
					return attachmentDeploymentContextError(ctx, operationCtx, vrfName, attempts, lastUnresolved, lastTransientErr)
				}
				if submitErr != nil && outcome == attachmentSubmitRejected {
					return submitErr
				}
				if submitErr != nil {
					lastTransientErr = submitErr
				}
				acceptedSubmission = acceptedSubmission || outcome == attachmentSubmitAccepted
				ambiguousSubmission = ambiguousSubmission || outcome == attachmentSubmitAmbiguous
				if outcome == attachmentSubmitAmbiguous && !converged {
					sawNonConvergedDeploymentState = true
				}
				// Establish a fresh observation baseline after every submission so
				// retries require three complete unchanged seven-second intervals.
				haveSignature = false
				unchangedPolls = 0
				continue
			}
		}
		pollTimer := time.NewTimer(attachmentPollInterval)
		select {
		case <-operationCtx.Done():
			pollTimer.Stop()
			return attachmentDeploymentContextError(ctx, operationCtx, vrfName, attempts, lastUnresolved, lastTransientErr)
		case <-pollTimer.C:
			if acceptedSubmission {
				acceptedPollElapsed = true
			}
		}
	}
}

func attachmentDeploymentContextError(parentCtx, operationCtx context.Context, vrfName string, attempts int, unresolved []string, lastTransientErr error) error {
	if parentCtx.Err() != nil {
		return fmt.Errorf("VRF %q attachment deployment was cancelled: %w", vrfName, parentCtx.Err())
	}
	if errors.Is(operationCtx.Err(), context.DeadlineExceeded) {
		if lastTransientErr != nil {
			return fmt.Errorf("VRF %q attachments did not converge within %s after %d submission attempts; unresolved=%v; last transient error: %v", vrfName, attachmentDeployTimeout, attempts, unresolved, lastTransientErr)
		}
		return fmt.Errorf("VRF %q attachments did not converge within %s after %d submission attempts; unresolved=%v", vrfName, attachmentDeployTimeout, attempts, unresolved)
	}
	return fmt.Errorf("VRF %q attachment deployment was cancelled: %w", vrfName, operationCtx.Err())
}

func (r *vrfsResource) submitVRFAttachmentDeployment(ctx context.Context, fabricName, vrfName string, payload []byte) (attachmentSubmitOutcome, error) {
	// Serialize only the preview and deploy submission. ND convergence is
	// asynchronous; polling calls the shared Common.Post path, which acquires
	// the provider's LockCRUD per request instead of blocking the fabric until
	// devices settle.
	guard := ndapi.Acquire(fabricName, "", ndapi.LockDeploy)
	defer guard.Release()

	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Preview()
	result, err := client.DeployPost(payload, &opts)
	err = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), []byte(result.Raw), err)
	if err != nil {
		wrapped := fmt.Errorf("VRF %q attachment preview failed: %w", vrfName, err)
		if retryableVRFDeploymentError(ctx, err) {
			return attachmentSubmitNotSent, wrapped
		}
		return attachmentSubmitRejected, wrapped
	}

	client = api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Deploy()
	result, err = client.DeployPost(payload, &opts)
	err = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), []byte(result.Raw), err)
	if err != nil {
		wrapped := fmt.Errorf("VRF %q attachment deploy failed: %w", vrfName, err)
		if retryableVRFDeploymentError(ctx, err) {
			return attachmentSubmitAmbiguous, wrapped
		}
		return attachmentSubmitRejected, wrapped
	}
	return attachmentSubmitAccepted, nil
}

func retryableVRFDeploymentError(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	var requestErr *ndapi.RequestError
	if errors.As(err, &requestErr) {
		switch requestErr.StatusCode {
		case http.StatusRequestTimeout, http.StatusConflict, http.StatusLocked, http.StatusTooEarly, http.StatusTooManyRequests:
			return true
		default:
			return requestErr.StatusCode >= http.StatusInternalServerError
		}
	}
	var networkErr net.Error
	return errors.As(err, &networkErr)
}

func attachmentDeploymentObservation(ids map[attachmentID]struct{}, attachments map[attachmentID]remoteAttachment, cleanup bool) (bool, string, []string) {
	converged := true
	states := make([]string, 0, len(ids))
	unresolved := make([]string, 0)
	for _, id := range sortedAttachmentIDs(ids) {
		attachment, found := attachments[id]
		if !found {
			states = append(states, attachmentLabel(id)+"=absent")
			if !cleanup {
				converged = false
				unresolved = append(unresolved, attachmentLabel(id)+"(absent)")
			}
			continue
		}
		state := fmt.Sprintf("%s=attach:%t,status:%s", attachmentLabel(id), attachment.Attached, attachment.Value.AttachState)
		states = append(states, state)
		resolved := cleanup && !attachment.Attached && attachment.Value.AttachState == "notApplicable" ||
			!cleanup && attachment.Attached && attachment.Value.AttachState == "deployed"
		if !resolved {
			converged = false
			unresolved = append(unresolved, state)
		}
	}
	return converged, strings.Join(states, ";"), unresolved
}

func attachmentLabels(ids map[attachmentID]struct{}) []string {
	labels := make([]string, 0, len(ids))
	for _, id := range sortedAttachmentIDs(ids) {
		labels = append(labels, attachmentLabel(id))
	}
	return labels
}

func sortedUniqueStrings(values []string) []string {
	result := append(make([]string, 0, len(values)), values...)
	slices.Sort(result)
	return slices.Compact(result)
}

func configuredDeployTargets(config VrfsModel, values map[string]VrfsValue, desired map[attachmentID]resolvedAttachment) map[attachmentID]struct{} {
	targets := make(map[attachmentID]struct{})
	if deployEnabled(config.DeployAllAttachments) {
		addDeployScope(targets, desired, "")
		return targets
	}
	for name, value := range values {
		if deployEnabled(value.DeployAttachments) {
			addDeployScope(targets, desired, name)
		}
	}
	return targets
}

func validateDeployPolicyTransition(config, state VrfsModel, configured, prior map[string]VrfsValue) error {
	rootDisabled := deployEnabled(state.DeployAllAttachments) &&
		!config.DeployAllAttachments.IsUnknown() && !deployEnabled(config.DeployAllAttachments)
	disabledVRFs := make([]string, 0)
	for name, previous := range prior {
		current, remainsManaged := configured[name]
		if !remainsManaged || !deployEnabled(previous.DeployAttachments) || current.DeployAttachments.IsUnknown() {
			continue
		}
		if !deployEnabled(current.DeployAttachments) {
			disabledVRFs = append(disabledVRFs, name)
		}
	}
	if !rootDisabled && len(disabledVRFs) == 0 {
		return nil
	}
	sort.Strings(disabledVRFs)
	controls := make([]string, 0, 2)
	if rootDisabled {
		controls = append(controls, "deploy_all_attachments")
	}
	if len(disabledVRFs) != 0 {
		controls = append(controls, fmt.Sprintf("deploy_attachments for VRFs [%s]", strings.Join(disabledVRFs, ", ")))
	}
	return fmt.Errorf(
		"%s cannot change from true to false; deployment controls are one-way policies and false does not undeploy. Keep the control true, or remove entries from attachments to detach them",
		strings.Join(controls, " and "),
	)
}

func updateDeployTargets(config, state VrfsModel, configured, prior map[string]VrfsValue, desired map[attachmentID]resolvedAttachment, definitionChanges map[string]struct{}, touched map[attachmentID]struct{}) map[attachmentID]struct{} {
	targets := make(map[attachmentID]struct{})
	rootEnabled := deployEnabled(config.DeployAllAttachments)
	rootWasEnabled := deployEnabled(state.DeployAllAttachments)
	if rootEnabled {
		if !rootWasEnabled || len(definitionChanges) != 0 || len(touched) != 0 {
			addDeployScope(targets, desired, "")
		}
		return targets
	}
	touchedVRFs := make(map[string]struct{})
	for id := range touched {
		touchedVRFs[id.VRFName] = struct{}{}
	}
	for name, value := range configured {
		if !deployEnabled(value.DeployAttachments) {
			continue
		}
		previous := prior[name]
		_, definitionChanged := definitionChanges[name]
		_, attachmentChanged := touchedVRFs[name]
		if !deployEnabled(previous.DeployAttachments) || definitionChanged || attachmentChanged {
			addDeployScope(targets, desired, name)
		}
	}
	return targets
}

func preserveDeployRetryState(ctx context.Context, state *VrfsModel, config VrfsModel, configured map[string]VrfsValue, targets map[attachmentID]struct{}) error {
	if deployEnabled(config.DeployAllAttachments) {
		state.DeployAllAttachments = types.BoolValue(false)
		return nil
	}
	failedVRFs := make(map[string]struct{})
	for id := range targets {
		failedVRFs[id.VRFName] = struct{}{}
	}
	if len(failedVRFs) == 0 {
		return nil
	}
	values, err := terraformVRFValues(ctx, *state)
	if err != nil {
		return err
	}
	for name := range failedVRFs {
		value, ok := values[name]
		if !ok || !deployEnabled(configured[name].DeployAttachments) {
			continue
		}
		value.DeployAttachments = types.BoolValue(false)
		values[name] = value
	}
	vrfs, diagnostics := types.MapValueFrom(ctx, VrfsValue{}.Type(ctx), values)
	if diagnostics.HasError() {
		return fmt.Errorf("failed VRF deploy retry state could not be encoded")
	}
	state.Vrfs = vrfs
	return nil
}

func addDeployScope(targets map[attachmentID]struct{}, desired map[attachmentID]resolvedAttachment, vrfName string) {
	for id := range desired {
		if vrfName == "" || id.VRFName == vrfName {
			targets[id] = struct{}{}
		}
	}
}

func deployEnabled(value basetypes.BoolValue) bool {
	return isKnownBool(value) && value.ValueBool()
}

func refreshVRFModel(ctx context.Context, r *vrfsResource, base VrfsModel, names []string, readAttachments bool, priorConcealed map[string]struct{}, concealedOut *map[string]struct{}) (*VrfsModel, error) {
	return refreshVRFModelWithAliases(ctx, r, base, names, readAttachments, priorConcealed, concealedOut, nil, nil)
}

func refreshVRFModelWithAliases(ctx context.Context, r *vrfsResource, base VrfsModel, names []string, readAttachments bool, priorConcealed map[string]struct{}, concealedOut *map[string]struct{}, newAliases map[attachmentID]resolvedAttachment, pendingCleanup map[attachmentID]struct{}) (*VrfsModel, error) {
	concealed := make(map[string]struct{})
	if concealedOut != nil {
		*concealedOut = concealed
	}
	fabricName := base.FabricName.ValueString()
	baseValues, err := terraformVRFValues(ctx, base)
	if err != nil {
		return nil, err
	}
	_, vrfType, err := r.readVRFFabric(ctx, fabricName)
	if err != nil {
		return nil, err
	}
	selectors := make(map[attachmentID]string)
	unfinished := make(map[attachmentID]struct{})
	maps.Copy(unfinished, pendingCleanup)
	if readAttachments {
		resolved, err := r.resolveAttachmentSelectors(ctx, fabricName, baseValues, false)
		if err != nil {
			return nil, err
		}
		for id, attachment := range resolved {
			selectors[id] = attachment.Selector
			if hasUnfinishedDetach(attachment.Config) {
				unfinished[id] = struct{}{}
			}
		}
		for id, attachment := range newAliases {
			if _, exists := selectors[id]; !exists {
				selectors[id] = attachment.Selector
			}
		}
	}
	baseData := base.GetModelData()
	remote := make(map[string]NDFCVrfsValue, len(names))
	for _, name := range names {
		value, _, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		previous, hadPrevious := baseData.Vrfs[name]
		if err := normalizeBGPCredentials(name, &value, previous, hadPrevious, priorConcealed, concealed); err != nil {
			return nil, err
		}
		normalizeTRMReadState(&value)
		if hadPrevious {
			value.DeployAttachments = previous.DeployAttachments
		}
		value.Attachments = make(map[string]NDFCAttachmentsValue)
		if readAttachments {
			attachments, err := r.queryVRFAttachments(ctx, fabricName, name)
			if err != nil {
				return nil, err
			}
			for _, id := range sortedAttachmentIDs(attachments) {
				attachment := attachments[id]
				// Keep only known unfinished detaches visible to Terraform so a
				// failed apply still plans their removal and retries cleanup.
				_, needsCleanup := unfinished[id]
				if !attachment.Attached && (!needsCleanup || attachment.Value.AttachState == "notApplicable") {
					continue
				}
				selector := id.SwitchID
				if previous, ok := selectors[id]; ok {
					selector = previous
				}
				value.Attachments[selector] = attachment.Value
			}
		}
		remote[name] = value
	}

	model := &VrfsModel{}
	diagnostics := model.SetModelData(&NDFCVrfsModel{
		FabricName:           fabricName,
		DeployAllAttachments: base.DeployAllAttachments.ValueBool(),
		Vrfs:                 remote,
	})
	if diagnostics.HasError() {
		return nil, fmt.Errorf("refreshed VRF state could not be decoded")
	}
	if len(remote) == 0 {
		empty, err := emptyVRFMap(ctx)
		if err != nil {
			return nil, err
		}
		model.Vrfs = empty
	} else if err := normalizeRefreshedState(ctx, &base, model); err != nil {
		return nil, err
	}
	id, err := buildVRFsID(fabricName, slices.Collect(maps.Keys(remote)))
	if err != nil {
		return nil, err
	}
	model.Id = types.StringValue(id)
	return model, nil
}

func importSkeleton(ctx context.Context, fabricName string, names []string) (*VrfsModel, error) {
	values := make(map[string]NDFCVrfsValue, len(names))
	for _, name := range names {
		values[name] = NDFCVrfsValue{Attachments: make(map[string]NDFCAttachmentsValue)}
	}
	model := &VrfsModel{}
	diagnostics := model.SetModelData(&NDFCVrfsModel{FabricName: fabricName, Vrfs: values})
	if diagnostics.HasError() {
		return nil, fmt.Errorf("import state could not be initialized")
	}
	if len(names) == 0 {
		empty, err := emptyVRFMap(ctx)
		if err != nil {
			return nil, err
		}
		model.Vrfs = empty
	}
	model.DeployAllAttachments = types.BoolValue(false)
	return model, nil
}

func emptyVRFMap(ctx context.Context) (types.Map, error) {
	value, diagnostics := types.MapValue(VrfsValue{}.Type(ctx), map[string]attr.Value{})
	if diagnostics.HasError() {
		return types.Map{}, fmt.Errorf("empty VRF map could not be constructed")
	}
	return value, nil
}

func normalizeRefreshedState(ctx context.Context, prior *VrfsModel, refreshed *VrfsModel) error {
	priorValues, err := terraformVRFValues(ctx, *prior)
	if err != nil {
		return err
	}
	refreshedValues, err := terraformVRFValues(ctx, *refreshed)
	if err != nil {
		return err
	}
	for name, current := range refreshedValues {
		previous, ok := priorValues[name]
		if !ok {
			continue
		}
		preserveKnownFalseTRMState(&current, previous)
		if current.RouteTargetImport.IsNull() && knownEmptySet(previous.RouteTargetImport) {
			current.RouteTargetImport = previous.RouteTargetImport
		}
		if current.RouteTargetExport.IsNull() && knownEmptySet(previous.RouteTargetExport) {
			current.RouteTargetExport = previous.RouteTargetExport
		}
		currentAttachments, err := terraformAttachmentValues(ctx, current)
		if err != nil {
			return err
		}
		if len(currentAttachments) == 0 && previous.Attachments.IsNull() {
			current.Attachments = previous.Attachments
			refreshedValues[name] = current
			continue
		}
		previousAttachments, err := terraformAttachmentValues(ctx, previous)
		if err != nil {
			return err
		}
		for selector, attachment := range currentAttachments {
			priorAttachment, ok := previousAttachments[selector]
			if !ok {
				continue
			}
			if attachment.FreeformConfig.IsNull() && knownEmptyString(priorAttachment.FreeformConfig) {
				attachment.FreeformConfig = priorAttachment.FreeformConfig
			}
			if attachment.RouteTargetImport.IsNull() && knownEmptySet(priorAttachment.RouteTargetImport) {
				attachment.RouteTargetImport = priorAttachment.RouteTargetImport
			}
			if attachment.RouteTargetExport.IsNull() && knownEmptySet(priorAttachment.RouteTargetExport) {
				attachment.RouteTargetExport = priorAttachment.RouteTargetExport
			}
			currentAttachments[selector] = attachment
		}
		attachmentMap, diagnostics := types.MapValueFrom(ctx, AttachmentsValue{}.Type(ctx), currentAttachments)
		if diagnostics.HasError() {
			return fmt.Errorf("normalized VRF attachment state could not be encoded")
		}
		current.Attachments = attachmentMap
		refreshedValues[name] = current
	}
	value, diagnostics := types.MapValueFrom(ctx, VrfsValue{}.Type(ctx), refreshedValues)
	if diagnostics.HasError() {
		return fmt.Errorf("normalized VRF state could not be encoded")
	}
	refreshed.Vrfs = value
	return nil
}

func preserveKnownFalseTRMState(current *VrfsValue, previous VrfsValue) {
	preserveKnownFalse := func(observed *basetypes.BoolValue, prior basetypes.BoolValue) {
		if observed.IsNull() && isKnownBool(prior) && !prior.ValueBool() {
			*observed = prior
		}
	}
	preserveKnownFalse(&current.Trm, previous.Trm)
	preserveKnownFalse(&current.NoRp, previous.NoRp)
	preserveKnownFalse(&current.RpExternal, previous.RpExternal)
	preserveKnownFalse(&current.MvpnInterAs, previous.MvpnInterAs)
	preserveKnownFalse(&current.Ipv6Trm, previous.Ipv6Trm)
	preserveKnownFalse(&current.Ipv6NoRp, previous.Ipv6NoRp)
	preserveKnownFalse(&current.Ipv6RpExternal, previous.Ipv6RpExternal)
}

func normalizeTRMReadState(value *NDFCVrfsValue) {
	trm := value.FabricData.TrmData
	if pointerBool(trm.Trm) || pointerBool(trm.Ipv6Trm) ||
		pointerBool(trm.NoRp) || pointerBool(trm.RpExternal) ||
		pointerBool(trm.Ipv6NoRp) || pointerBool(trm.Ipv6RpExternal) ||
		pointerBool(trm.MvpnInterAs) || trm.RpAddress != "" ||
		trm.RpLoopbackId != nil || trm.UnderlayMulticastAddress != "" ||
		trm.OverlayMulticastGroups != "" || trm.Ipv6RpAddress != "" ||
		trm.Ipv6OverlayMulticastGroup != "" || len(trm.RouteTargetImportMvpn) != 0 ||
		len(trm.RouteTargetExportMvpn) != 0 {
		return
	}
	value.FabricData.TrmData = NDFCFabricDataTrmDataValue{}
}

func pointerBool(value *bool) bool {
	return value != nil && *value
}

func knownEmptySet(value basetypes.SetValue) bool {
	return !value.IsNull() && !value.IsUnknown() && len(value.Elements()) == 0
}

func knownEmptyString(value basetypes.StringValue) bool {
	return isKnownString(value) && value.ValueString() == ""
}

func normalizeBGPCredentials(name string, current *NDFCVrfsValue, previous NDFCVrfsValue, hadPrevious bool, priorConcealed, concealed map[string]struct{}) error {
	password := current.FabricData.BgpPassword
	passwordType := current.FabricData.BgpPasswordType
	previousComplete := hadPrevious && previous.FabricData.BgpPassword != "" && previous.FabricData.BgpPasswordType != ""
	if _, suppress := priorConcealed[name]; suppress && !previousComplete && (password != "" || passwordType != "") {
		current.FabricData.BgpPassword = ""
		current.FabricData.BgpPasswordType = ""
		concealed[name] = struct{}{}
		return nil
	}
	if password != "" && passwordType == "" {
		return fmt.Errorf("VRF %q returned a BGP password without its key type", name)
	}
	if password == "" && passwordType != "" {
		if previousComplete {
			current.FabricData.BgpPassword = previous.FabricData.BgpPassword
			current.FabricData.BgpPasswordType = previous.FabricData.BgpPasswordType
			return nil
		}
		current.FabricData.BgpPassword = ""
		current.FabricData.BgpPasswordType = ""
		concealed[name] = struct{}{}
		return nil
	}
	if password == "" && passwordType == "" {
		if previousComplete {
			current.FabricData.BgpPassword = previous.FabricData.BgpPassword
			current.FabricData.BgpPasswordType = previous.FabricData.BgpPasswordType
			return nil
		}
		if _, marked := priorConcealed[name]; marked {
			concealed[name] = struct{}{}
		}
	}
	return nil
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

func effectiveBGPCredentials(configured, previous VrfsValue, hasPrevious bool) (VrfsValue, error) {
	passwordSet := isKnownString(configured.BgpPassword)
	typeSet := isKnownString(configured.BgpPasswordType)
	if !passwordSet && hasPrevious && isKnownString(previous.BgpPassword) {
		configured.BgpPassword = previous.BgpPassword
		passwordSet = true
	}
	if !typeSet && hasPrevious && isKnownString(previous.BgpPasswordType) {
		configured.BgpPasswordType = previous.BgpPasswordType
		typeSet = true
	}
	if passwordSet != typeSet {
		return configured, fmt.Errorf("bgp_password and bgp_password_type must form a complete effective pair")
	}
	return configured, nil
}

func hasCompleteBGPCredentials(value VrfsValue) bool {
	return isKnownString(value.BgpPassword) && isKnownString(value.BgpPasswordType)
}

func terraformVRFValues(ctx context.Context, model VrfsModel) (map[string]VrfsValue, error) {
	values := make(map[string]VrfsValue)
	if model.Vrfs.IsNull() {
		return values, nil
	}
	if model.Vrfs.IsUnknown() {
		return nil, fmt.Errorf("VRF map is unknown")
	}
	diagnostics := model.Vrfs.ElementsAs(ctx, &values, false)
	if diagnostics.HasError() {
		return nil, fmt.Errorf("VRF map could not be decoded")
	}
	return values, nil
}

func classifyVRFChanges(configured, prior map[string]VrfsValue, planData, stateData *NDFCVrfsModel) (adds, deletes, updates []string) {
	for name := range configured {
		if _, ok := prior[name]; !ok {
			adds = append(adds, name)
			continue
		}
		planned := planData.Vrfs[name]
		current := stateData.Vrfs[name]
		canonicalizeDefinition(&planned)
		canonicalizeDefinition(&current)
		plannedPassword := planned.FabricData.BgpPassword
		currentPassword := current.FabricData.BgpPassword
		planned.FabricData.BgpPassword = ""
		current.FabricData.BgpPassword = ""
		controlChanged := false
		action := planned.CreatePlan(current, &controlChanged)
		if action == commontypes.RequiresUpdate ||
			plannedPassword != currentPassword ||
			!definitionRouteTargetsEqual(planned, current) {
			updates = append(updates, name)
		}
	}
	for name := range prior {
		if _, ok := configured[name]; !ok {
			deletes = append(deletes, name)
		}
	}
	sort.Strings(adds)
	sort.Strings(deletes)
	sort.Strings(updates)
	return adds, deletes, updates
}

func effectiveNoVLAN(value VrfsValue, fabricDefault *bool) (bool, error) {
	explicitMode := !value.L3vniWithoutVlan.IsNull() && !value.L3vniWithoutVlan.IsUnknown()
	if explicitMode {
		mode := value.L3vniWithoutVlan.ValueBool()
		if mode && hasExplicitSVIIntent(value) {
			return false, fmt.Errorf("l3vni_without_vlan=true conflicts with VLAN, SVI, MTU, or IPv6 link-local intent")
		}
		return mode, nil
	}
	if hasExplicitVLANIdentity(value) {
		return false, nil
	}
	if fabricDefault == nil {
		return false, fmt.Errorf("fabric did not report l3VniNoVlanDefaultOption")
	}
	if *fabricDefault && hasExplicitSVIIntent(value) {
		return false, fmt.Errorf("fabric-default l3vni_without_vlan=true conflicts with explicit MTU or IPv6 link-local intent; set l3vni_without_vlan=false to select VLAN-backed mode")
	}
	return *fabricDefault, nil
}

func hasExplicitVLANIdentity(value VrfsValue) bool {
	return isKnownInt64(value.VlanId) || isKnownString(value.VlanName) || isKnownString(value.InterfaceDescription)
}

func hasExplicitSVIIntent(value VrfsValue) bool {
	return hasExplicitVLANIdentity(value) || isKnownInt64(value.Mtu) || isKnownBool(value.Ipv6LinkLocal)
}

func hasUnknownSVIIntent(value VrfsValue) bool {
	return value.VlanId.IsUnknown() || value.VlanName.IsUnknown() || value.InterfaceDescription.IsUnknown() ||
		value.Mtu.IsUnknown() || value.Ipv6LinkLocal.IsUnknown()
}

// Prepare every definition before a create, detach, or delete can change ND.
func prepareVRFCreateRequests(ctx context.Context, fabricName, vrfType string, fabricDefault *bool, names []string, values map[string]VrfsValue) ([]map[string]any, error) {
	definitions := make([]map[string]any, 0, len(names))
	for _, name := range names {
		value := values[name]
		noVLAN, err := effectiveNoVLAN(value, fabricDefault)
		if err != nil {
			return nil, fmt.Errorf("VRF %q: %w", name, err)
		}
		request, err := buildCreateDefinition(ctx, fabricName, name, vrfType, value, noVLAN)
		if err != nil {
			return nil, fmt.Errorf("VRF %q: %w", name, err)
		}
		definitions = append(definitions, request)
	}
	return definitions, nil
}

func buildCreateDefinition(ctx context.Context, fabricName, name, vrfType string, value VrfsValue, noVLAN bool) (map[string]any, error) {
	request := map[string]any{
		"fabricName": fabricName,
		"vrfName":    name,
		"vrfType":    vrfType,
	}
	if err := overlayDefinitionConfig(ctx, request, value); err != nil {
		return nil, err
	}
	fabricData := ensureObject(request, "fabricData")
	fabricData["l3VniWithoutVlan"] = noVLAN
	if noVLAN {
		delete(request, "vlanId")
	}
	applyDefinitionCreateDefaults(request, noVLAN)
	if err := normalizeAndValidateTRM(request); err != nil {
		return nil, err
	}
	return pruneDefinition(request), nil
}

func applyDefinitionCreateDefaults(request map[string]any, noVLAN bool) {
	coreData := ensureObject(request, "coreData")
	if !noVLAN {
		setDefault(coreData, "mtu", defaultVRFMTU)
		setDefault(coreData, "ipv6LinkLocal", true)
	}
	setDefault(coreData, "routingTag", defaultVRFRoutingTag)
	setDefault(coreData, "vrfRouteMap", defaultVRFRouteMap)
	setDefault(coreData, "v6VrfRouteMap", coreData["vrfRouteMap"])
	setDefault(coreData, "maxBgpPaths", defaultVRFMaxBGPPaths)
	setDefault(coreData, "maxIbgpPaths", defaultVRFMaxIBGPPaths)
	setDefault(coreData, "disableRtAuto", false)

	fabricData := ensureObject(request, "fabricData")
	setDefault(fabricData, "advertiseHostRoute", false)
	setDefault(fabricData, "advertiseDefaultRoute", true)
	setDefault(fabricData, "configureStaticDefaultRoute", true)
	setDefault(fabricData, "bgpBestPathRelax", false)
	setDefault(fabricData, "bgpLogNeighborChange", false)
	setDefault(fabricData, "bgpAllowAsIn", false)
	setDefault(fabricData, "bgpAllowAsInNum", defaultVRFAllowAsInNum)
	setDefault(fabricData, "bgpAsOverride", false)
	setDefault(fabricData, "bgpDisablePeerAsCheck", false)
	setDefault(fabricData, "bgpSoftReconfigAlways", false)
	setDefault(fabricData, "netflow", false)

	if trmData, ok := fabricData["trmData"].(map[string]any); ok {
		ipv4Enabled, _ := trmData["ipv4Trm"].(bool)
		ipv6Enabled, _ := trmData["ipv6Trm"].(bool)
		if ipv4Enabled || ipv6Enabled {
			setDefault(trmData, "ipv4Trm", false)
			setDefault(trmData, "v4RpAbsent", false)
			setDefault(trmData, "v4RpExternal", false)
			setDefault(trmData, "mvpnInterAs", false)
			setDefault(trmData, "ipv6Trm", false)
			setDefault(trmData, "v6RpAbsent", false)
			setDefault(trmData, "v6RpExternal", false)
		}
	}

	if noVLAN {
		delete(coreData, "vrfVlanName")
		delete(coreData, "vrfInterfaceDescription")
		delete(coreData, "mtu")
		delete(coreData, "ipv6LinkLocal")
	}
}

func definitionRouteTargetsEqual(left, right NDFCVrfsValue) bool {
	return slices.Equal(left.CoreData.RouteTargetImport, right.CoreData.RouteTargetImport) &&
		slices.Equal(left.CoreData.RouteTargetExport, right.CoreData.RouteTargetExport) &&
		slices.Equal(left.CoreData.RouteTargetImportEvpn, right.CoreData.RouteTargetImportEvpn) &&
		slices.Equal(left.CoreData.RouteTargetExportEvpn, right.CoreData.RouteTargetExportEvpn) &&
		slices.Equal(left.FabricData.TrmData.RouteTargetImportMvpn, right.FabricData.TrmData.RouteTargetImportMvpn) &&
		slices.Equal(left.FabricData.TrmData.RouteTargetExportMvpn, right.FabricData.TrmData.RouteTargetExportMvpn)
}

func prepareDefinitionUpdate(ctx context.Context, request map[string]any, configured VrfsValue, current NDFCVrfsValue) error {
	if err := overlayDefinitionConfig(ctx, request, configured); err != nil {
		return err
	}
	if err := normalizeDisabledTRMUpdate(request, configured); err != nil {
		return err
	}
	coreData := ensureObject(request, "coreData")
	if !isKnownString(configured.Ipv6RedistributeDirectRouteMap) && current.CoreData.Ipv6RedistributeDirectRouteMap == "" && isKnownString(configured.RedistributeDirectRouteMap) {
		coreData["v6VrfRouteMap"] = configured.RedistributeDirectRouteMap.ValueString()
	}
	currentNoVLAN := current.FabricData.L3vniWithoutVlan != nil && *current.FabricData.L3vniWithoutVlan
	desiredNoVLAN := currentNoVLAN
	explicitMode := isKnownBool(configured.L3vniWithoutVlan)
	if explicitMode {
		desiredNoVLAN = configured.L3vniWithoutVlan.ValueBool()
	} else if hasExplicitVLANIdentity(configured) {
		desiredNoVLAN = false
	}

	fabricData := ensureObject(request, "fabricData")
	if explicitMode || hasExplicitVLANIdentity(configured) || desiredNoVLAN != currentNoVLAN {
		fabricData["l3VniWithoutVlan"] = desiredNoVLAN
	}
	if desiredNoVLAN {
		if hasExplicitSVIIntent(configured) {
			return fmt.Errorf("effective l3vni_without_vlan=true conflicts with VLAN, SVI, MTU, or IPv6 link-local intent")
		}
		delete(request, "vlanId")
		delete(coreData, "vrfVlanName")
		delete(coreData, "vrfInterfaceDescription")
		delete(coreData, "mtu")
		delete(coreData, "ipv6LinkLocal")
		return normalizeAndValidateTRM(request)
	}
	if currentNoVLAN {
		if !isKnownInt64(configured.VlanId) {
			return fmt.Errorf("changing l3vni_without_vlan from true to false requires an explicit vlan_id until allocation-on-transition is verified")
		}
		setDefault(coreData, "mtu", defaultVRFMTU)
		setDefault(coreData, "ipv6LinkLocal", true)
	}
	return normalizeAndValidateTRM(request)
}

func normalizeDisabledTRMUpdate(request map[string]any, configured VrfsValue) error {
	fabricData, ok := request["fabricData"].(map[string]any)
	if !ok {
		return nil
	}
	trmData, ok := fabricData["trmData"].(map[string]any)
	if !ok {
		return nil
	}
	ipv4Disabled := isKnownBool(configured.Trm) && !configured.Trm.ValueBool()
	ipv6Disabled := isKnownBool(configured.Ipv6Trm) && !configured.Ipv6Trm.ValueBool()
	if ipv4Disabled {
		if configuredIPv4TRMIntent(configured) {
			return fmt.Errorf("trm=false cannot be combined with active IPv4 RP or overlay multicast intent")
		}
		deleteWireKeys(trmData, "v4RpAbsent", "v4RpExternal", "v4RpAddress", "v4MulticastGroup")
	}
	if ipv6Disabled {
		if configuredIPv6TRMIntent(configured) {
			return fmt.Errorf("ipv6_trm=false cannot be combined with active IPv6 RP or overlay multicast intent")
		}
		deleteWireKeys(trmData, "v6RpAbsent", "v6RpExternal", "v6RpAddress", "v6MulticastGroup")
	}
	if (ipv4Disabled || ipv6Disabled) && !wireBool(trmData, "ipv4Trm") && !wireBool(trmData, "ipv6Trm") {
		if configuredSharedTRMIntent(configured) {
			return fmt.Errorf("disabling both TRM families cannot be combined with underlay, loopback, MVPN route-target, or inter-AS intent")
		}
		deleteWireKeys(
			trmData,
			"loopbackNumber",
			"l3VniMulticastGroup",
			"mvpnRouteTargetImport",
			"mvpnRouteTargetExport",
			"mvpnInterAs",
		)
	}
	return nil
}

func configuredIPv4TRMIntent(value VrfsValue) bool {
	return isKnownBool(value.NoRp) && value.NoRp.ValueBool() ||
		isKnownBool(value.RpExternal) && value.RpExternal.ValueBool() ||
		isKnownString(value.RpAddress) && value.RpAddress.ValueString() != "" ||
		isKnownString(value.OverlayMulticastGroups) && value.OverlayMulticastGroups.ValueString() != ""
}

func configuredIPv6TRMIntent(value VrfsValue) bool {
	return isKnownBool(value.Ipv6NoRp) && value.Ipv6NoRp.ValueBool() ||
		isKnownBool(value.Ipv6RpExternal) && value.Ipv6RpExternal.ValueBool() ||
		isKnownString(value.Ipv6RpAddress) && value.Ipv6RpAddress.ValueString() != "" ||
		isKnownString(value.Ipv6OverlayMulticastGroup) && value.Ipv6OverlayMulticastGroup.ValueString() != ""
}

func configuredSharedTRMIntent(value VrfsValue) bool {
	return isKnownInt64(value.RpLoopbackId) ||
		isKnownString(value.UnderlayMulticastAddress) && value.UnderlayMulticastAddress.ValueString() != "" ||
		knownNonemptySet(value.RouteTargetImportMvpn) ||
		knownNonemptySet(value.RouteTargetExportMvpn) ||
		isKnownBool(value.MvpnInterAs) && value.MvpnInterAs.ValueBool()
}

func knownNonemptySet(value basetypes.SetValue) bool {
	return !value.IsNull() && !value.IsUnknown() && len(value.Elements()) != 0
}

func deleteWireKeys(values map[string]any, keys ...string) {
	for _, key := range keys {
		delete(values, key)
	}
}

func normalizeAndValidateTRM(request map[string]any) error {
	fabricData, ok := request["fabricData"].(map[string]any)
	if !ok {
		return nil
	}
	if wireBool(fabricData, "netflow") && !wireNonemptyString(fabricData, "netflowMonitor") {
		return fmt.Errorf("netflow_monitor is required when netflow=true")
	}
	passwordSet := wireNonemptyString(fabricData, "bgpPassword")
	passwordTypeSet := wireNonemptyString(fabricData, "bgpPasswordKeyType")
	if passwordSet != passwordTypeSet {
		return fmt.Errorf("bgp_password and bgp_password_type must form a complete pair")
	}
	trmData, ok := fabricData["trmData"].(map[string]any)
	if !ok {
		return nil
	}
	ipv4Enabled := wireBool(trmData, "ipv4Trm")
	ipv6Enabled := wireBool(trmData, "ipv6Trm")
	if !ipv4Enabled && !ipv6Enabled {
		if trmDependentIntent(trmData) {
			return fmt.Errorf("TRM-dependent RP, group, loopback, MVPN, or inter-AS intent requires trm=true or ipv6_trm=true")
		}
		delete(fabricData, "trmData")
		return nil
	}
	if !wireNonemptyString(trmData, "l3VniMulticastGroup") {
		return fmt.Errorf("underlay_multicast_address is required when either TRM family is enabled")
	}
	if !ipv4Enabled && (wireBool(trmData, "v4RpAbsent") || wireBool(trmData, "v4RpExternal") || wireNonemptyString(trmData, "v4RpAddress") || wireNonemptyString(trmData, "v4MulticastGroup")) {
		return fmt.Errorf("IPv4 RP and overlay multicast intent requires trm=true")
	}
	if !ipv6Enabled && (wireBool(trmData, "v6RpAbsent") || wireBool(trmData, "v6RpExternal") || wireNonemptyString(trmData, "v6RpAddress") || wireNonemptyString(trmData, "v6MulticastGroup")) {
		return fmt.Errorf("IPv6 RP and overlay multicast intent requires ipv6_trm=true")
	}
	if ipv4Enabled {
		noRP := wireBool(trmData, "v4RpAbsent")
		external := wireBool(trmData, "v4RpExternal")
		if noRP {
			if external || wireNonemptyString(trmData, "v4RpAddress") {
				return fmt.Errorf("no_rp=true cannot be combined with rp_external or rp_address")
			}
		} else {
			if !wireNonemptyString(trmData, "v4RpAddress") {
				return fmt.Errorf("rp_address is required for IPv4 TRM unless no_rp=true")
			}
			if !external && !wireNumberPresent(trmData, "loopbackNumber") {
				return fmt.Errorf("rp_loopback_id is required for internal IPv4 TRM")
			}
		}
	}
	if ipv6Enabled {
		noRP := wireBool(trmData, "v6RpAbsent")
		external := wireBool(trmData, "v6RpExternal")
		if noRP {
			if external || wireNonemptyString(trmData, "v6RpAddress") {
				return fmt.Errorf("ipv6_no_rp=true cannot be combined with ipv6_rp_external or ipv6_rp_address")
			}
		} else {
			if !wireNonemptyString(trmData, "v6RpAddress") {
				return fmt.Errorf("ipv6_rp_address is required for IPv6 TRM unless ipv6_no_rp=true")
			}
			if !external && !wireNumberPresent(trmData, "loopbackNumber") {
				return fmt.Errorf("rp_loopback_id is required for internal IPv6 TRM")
			}
		}
	}
	return nil
}

func trmDependentIntent(values map[string]any) bool {
	for _, key := range []string{"v4RpAbsent", "v4RpExternal", "v6RpAbsent", "v6RpExternal", "mvpnInterAs"} {
		if wireBool(values, key) {
			return true
		}
	}
	for _, key := range []string{"v4RpAddress", "l3VniMulticastGroup", "v4MulticastGroup", "v6RpAddress", "v6MulticastGroup"} {
		if wireNonemptyString(values, key) {
			return true
		}
	}
	if wireNumberPresent(values, "loopbackNumber") {
		return true
	}
	for _, key := range []string{"mvpnRouteTargetImport", "mvpnRouteTargetExport"} {
		if wireNonemptyCollection(values, key) {
			return true
		}
	}
	return false
}

func wireBool(values map[string]any, key string) bool {
	value, _ := values[key].(bool)
	return value
}

func wireNonemptyString(values map[string]any, key string) bool {
	value, _ := values[key].(string)
	return value != ""
}

func wireNumberPresent(values map[string]any, key string) bool {
	value, ok := values[key]
	if !ok || value == nil {
		return false
	}
	switch value.(type) {
	case int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64,
		float32, float64, json.Number:
		return true
	default:
		return false
	}
}

func wireNonemptyCollection(values map[string]any, key string) bool {
	switch value := values[key].(type) {
	case []any:
		return len(value) != 0
	case []string:
		return len(value) != 0
	default:
		return false
	}
}

func overlayDefinitionConfig(ctx context.Context, request map[string]any, value VrfsValue) error {
	setInt64Value(request, "vrfId", value.VrfId)
	setInt64Value(request, "vlanId", value.VlanId)
	coreData := ensureObject(request, "coreData")
	setInt64Value(coreData, "routeDistinguisherId", value.RouteDistinguisherId)
	setStringValue(coreData, "vrfVlanName", value.VlanName)
	setStringValue(coreData, "vrfInterfaceDescription", value.InterfaceDescription)
	setStringValue(coreData, "vrfDescription", value.VrfDescription)
	setInt64Value(coreData, "mtu", value.Mtu)
	setInt64Value(coreData, "routingTag", value.LoopbackRoutingTag)
	setStringValue(coreData, "vrfRouteMap", value.RedistributeDirectRouteMap)
	setStringValue(coreData, "v6VrfRouteMap", value.Ipv6RedistributeDirectRouteMap)
	setInt64Value(coreData, "maxBgpPaths", value.MaxBgpPaths)
	setInt64Value(coreData, "maxIbgpPaths", value.MaxIbgpPaths)
	setBoolValue(coreData, "ipv6LinkLocal", value.Ipv6LinkLocal)
	setBoolValue(coreData, "disableRtAuto", value.DisableRtAuto)
	if err := setStringSet(ctx, coreData, "routeTargetImport", value.RouteTargetImport); err != nil {
		return err
	}
	if err := setStringSet(ctx, coreData, "routeTargetExport", value.RouteTargetExport); err != nil {
		return err
	}
	if err := setStringSet(ctx, coreData, "evpnRouteTargetImport", value.RouteTargetImportEvpn); err != nil {
		return err
	}
	if err := setStringSet(ctx, coreData, "evpnRouteTargetExport", value.RouteTargetExportEvpn); err != nil {
		return err
	}

	fabricData := ensureObject(request, "fabricData")
	setBoolValue(fabricData, "l3VniWithoutVlan", value.L3vniWithoutVlan)
	setBoolValue(fabricData, "advertiseHostRoute", value.AdvertiseHostRoutes)
	setBoolValue(fabricData, "advertiseDefaultRoute", value.AdvertiseDefaultRoute)
	setBoolValue(fabricData, "configureStaticDefaultRoute", value.ConfigureStaticDefaultRoute)
	setBoolValue(fabricData, "enableVrfVpnRouteLeaking", value.EnableVrfVpnRouteLeaking)
	setBoolValue(fabricData, "bgpBestPathRelax", value.BgpBestPathRelax)
	setBoolValue(fabricData, "bgpLogNeighborChange", value.BgpLogNeighborChange)
	setBoolValue(fabricData, "bgpAllowAsIn", value.BgpAllowAsIn)
	setInt64Value(fabricData, "bgpAllowAsInNum", value.BgpAllowAsInNum)
	setBoolValue(fabricData, "bgpAsOverride", value.BgpAsOverride)
	setBoolValue(fabricData, "bgpDisablePeerAsCheck", value.BgpDisablePeerAsCheck)
	setBoolValue(fabricData, "bgpSoftReconfigAlways", value.BgpSoftReconfigAlways)
	setStringValue(fabricData, "bgpPassword", value.BgpPassword)
	setStringValue(fabricData, "bgpPasswordKeyType", value.BgpPasswordType)
	setBoolValue(fabricData, "netflow", value.Netflow)
	setStringValue(fabricData, "netflowMonitor", value.NetflowMonitor)

	trmData := ensureObject(fabricData, "trmData")
	setBoolValue(trmData, "ipv4Trm", value.Trm)
	setBoolValue(trmData, "v4RpAbsent", value.NoRp)
	setBoolValue(trmData, "v4RpExternal", value.RpExternal)
	setStringValue(trmData, "v4RpAddress", value.RpAddress)
	setInt64Value(trmData, "loopbackNumber", value.RpLoopbackId)
	setStringValue(trmData, "l3VniMulticastGroup", value.UnderlayMulticastAddress)
	setStringValue(trmData, "v4MulticastGroup", value.OverlayMulticastGroups)
	if err := setStringSet(ctx, trmData, "mvpnRouteTargetImport", value.RouteTargetImportMvpn); err != nil {
		return err
	}
	if err := setStringSet(ctx, trmData, "mvpnRouteTargetExport", value.RouteTargetExportMvpn); err != nil {
		return err
	}
	setBoolValue(trmData, "mvpnInterAs", value.MvpnInterAs)
	setBoolValue(trmData, "ipv6Trm", value.Ipv6Trm)
	setBoolValue(trmData, "v6RpAbsent", value.Ipv6NoRp)
	setBoolValue(trmData, "v6RpExternal", value.Ipv6RpExternal)
	setStringValue(trmData, "v6RpAddress", value.Ipv6RpAddress)
	setStringValue(trmData, "v6MulticastGroup", value.Ipv6OverlayMulticastGroup)
	return nil
}

func definitionWriteBase(body []byte) (map[string]any, error) {
	var source map[string]json.RawMessage
	if err := json.Unmarshal(body, &source); err != nil {
		return nil, fmt.Errorf("definition response was malformed")
	}
	result := make(map[string]any)
	unsupported := make([]string, 0)
	for key, raw := range source {
		switch key {
		case "fabricName", "vrfName", "vrfType", "vrfId", "vlanId":
			value, err := decodeJSONValue(raw)
			if err != nil {
				return nil, fmt.Errorf("definition field %s was malformed", key)
			}
			result[key] = value
		case "coreData":
			value, paths, err := filterWireObject(raw, coreDataWireKeys(), "coreData")
			if err != nil {
				return nil, err
			}
			unsupported = append(unsupported, paths...)
			if value != nil {
				result[key] = value
			}
		case "fabricData":
			value, paths, err := filterFabricData(raw)
			if err != nil {
				return nil, err
			}
			unsupported = append(unsupported, paths...)
			if value != nil {
				result[key] = value
			}
		case "vrfStatus":
			// Read-only response metadata.
		default:
			unsupported = append(unsupported, key)
		}
	}
	if len(unsupported) != 0 {
		sort.Strings(unsupported)
		return nil, fmt.Errorf("definition contains unsupported remote fields: %s", strings.Join(unsupported, ", "))
	}
	return result, nil
}

func filterFabricData(raw json.RawMessage) (map[string]any, []string, error) {
	var source map[string]json.RawMessage
	if err := json.Unmarshal(raw, &source); err != nil {
		return nil, nil, fmt.Errorf("fabricData was malformed")
	}
	if source == nil {
		return nil, nil, nil
	}
	allowed := fabricDataWireKeys()
	result := make(map[string]any)
	unsupported := make([]string, 0)
	for key, value := range source {
		if key == "trmData" {
			filtered, paths, err := filterTRMData(value)
			if err != nil {
				return nil, nil, err
			}
			unsupported = append(unsupported, paths...)
			if filtered != nil {
				result[key] = filtered
			}
			continue
		}
		if _, ok := allowed[key]; !ok {
			unsupported = append(unsupported, "fabricData."+key)
			continue
		}
		decoded, err := decodeJSONValue(value)
		if err != nil {
			return nil, nil, fmt.Errorf("fabricData.%s was malformed", key)
		}
		result[key] = decoded
	}
	return result, unsupported, nil
}

func filterTRMData(raw json.RawMessage) (map[string]any, []string, error) {
	var source map[string]json.RawMessage
	if err := json.Unmarshal(raw, &source); err != nil {
		return nil, nil, fmt.Errorf("fabricData.trmData was malformed")
	}
	if source == nil {
		return nil, nil, nil
	}
	allowed := trmDataWireKeys()
	result := make(map[string]any)
	unsupported := make([]string, 0)
	for key, value := range source {
		if key == "trmOnBgw" {
			var enabled bool
			if err := json.Unmarshal(value, &enabled); err != nil {
				return nil, nil, fmt.Errorf("fabricData.trmData.trmOnBgw was malformed")
			}
			if enabled {
				unsupported = append(unsupported, "fabricData.trmData.trmOnBgw")
			}
			continue
		}
		if _, ok := allowed[key]; !ok {
			unsupported = append(unsupported, "fabricData.trmData."+key)
			continue
		}
		decoded, err := decodeJSONValue(value)
		if err != nil {
			return nil, nil, fmt.Errorf("fabricData.trmData.%s was malformed", key)
		}
		result[key] = decoded
	}
	return result, unsupported, nil
}

func filterWireObject(raw json.RawMessage, allowed map[string]struct{}, prefix string) (map[string]any, []string, error) {
	var source map[string]json.RawMessage
	if err := json.Unmarshal(raw, &source); err != nil {
		return nil, nil, fmt.Errorf("%s was malformed", prefix)
	}
	if source == nil {
		return nil, nil, nil
	}
	result := make(map[string]any)
	unsupported := make([]string, 0)
	for key, value := range source {
		if _, ok := allowed[key]; !ok {
			unsupported = append(unsupported, prefix+"."+key)
			continue
		}
		decoded, err := decodeJSONValue(value)
		if err != nil {
			return nil, nil, fmt.Errorf("%s.%s was malformed", prefix, key)
		}
		result[key] = decoded
	}
	return result, unsupported, nil
}

func decodeJSONValue(raw json.RawMessage) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

func coreDataWireKeys() map[string]struct{} {
	return stringSet(
		"routeDistinguisherId", "vrfVlanName", "vrfInterfaceDescription", "vrfDescription",
		"mtu", "routingTag", "vrfRouteMap", "v6VrfRouteMap", "maxBgpPaths", "maxIbgpPaths",
		"ipv6LinkLocal", "disableRtAuto", "routeTargetImport", "routeTargetExport",
		"evpnRouteTargetImport", "evpnRouteTargetExport",
	)
}

func fabricDataWireKeys() map[string]struct{} {
	return stringSet(
		"l3VniWithoutVlan", "advertiseHostRoute", "advertiseDefaultRoute", "configureStaticDefaultRoute",
		"enableVrfVpnRouteLeaking", "bgpBestPathRelax", "bgpLogNeighborChange", "bgpAllowAsIn",
		"bgpAllowAsInNum", "bgpAsOverride", "bgpDisablePeerAsCheck", "bgpSoftReconfigAlways",
		"bgpPassword", "bgpPasswordKeyType", "netflow", "netflowMonitor",
	)
}

func trmDataWireKeys() map[string]struct{} {
	return stringSet(
		"ipv4Trm", "v4RpAbsent", "v4RpExternal", "v4RpAddress", "loopbackNumber",
		"l3VniMulticastGroup", "v4MulticastGroup", "mvpnRouteTargetImport", "mvpnRouteTargetExport",
		"mvpnInterAs", "ipv6Trm", "v6RpAbsent", "v6RpExternal", "v6RpAddress", "v6MulticastGroup",
	)
}

func stringSet(values ...string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

func ensureObject(parent map[string]any, key string) map[string]any {
	if existing, ok := parent[key].(map[string]any); ok {
		return existing
	}
	value := make(map[string]any)
	parent[key] = value
	return value
}

func setDefault(target map[string]any, key string, value any) {
	if _, exists := target[key]; !exists {
		target[key] = value
	}
}

func setStringValue(target map[string]any, key string, value basetypes.StringValue) {
	if isKnownString(value) {
		target[key] = value.ValueString()
	}
}

func setInt64Value(target map[string]any, key string, value basetypes.Int64Value) {
	if isKnownInt64(value) {
		target[key] = value.ValueInt64()
	}
}

func setBoolValue(target map[string]any, key string, value basetypes.BoolValue) {
	if isKnownBool(value) {
		target[key] = value.ValueBool()
	}
}

func setStringSet(ctx context.Context, target map[string]any, key string, value basetypes.SetValue) error {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	items := make([]string, 0, len(value.Elements()))
	diagnostics := value.ElementsAs(ctx, &items, false)
	if diagnostics.HasError() {
		return fmt.Errorf("%s could not be decoded", key)
	}
	for index := range items {
		items[index] = strings.TrimSpace(items[index])
	}
	sort.Strings(items)
	target[key] = items
	return nil
}

func pruneDefinition(value map[string]any) map[string]any {
	for _, key := range []string{"coreData", "fabricData"} {
		child, ok := value[key].(map[string]any)
		if !ok {
			continue
		}
		if key == "fabricData" {
			if trm, ok := child["trmData"].(map[string]any); ok && len(trm) == 0 {
				delete(child, "trmData")
			}
		}
		if len(child) == 0 {
			delete(value, key)
		}
	}
	return value
}

func canonicalizeDefinition(value *NDFCVrfsValue) {
	value.CoreData.RouteTargetImport = canonicalStrings(value.CoreData.RouteTargetImport)
	value.CoreData.RouteTargetExport = canonicalStrings(value.CoreData.RouteTargetExport)
	value.CoreData.RouteTargetImportEvpn = canonicalStrings(value.CoreData.RouteTargetImportEvpn)
	value.CoreData.RouteTargetExportEvpn = canonicalStrings(value.CoreData.RouteTargetExportEvpn)
	value.FabricData.TrmData.RouteTargetImportMvpn = canonicalStrings(value.FabricData.TrmData.RouteTargetImportMvpn)
	value.FabricData.TrmData.RouteTargetExportMvpn = canonicalStrings(value.FabricData.TrmData.RouteTargetExportMvpn)
}

func canonicalStrings(values []string) []string {
	if len(values) == 0 {
		return values
	}
	result := make([]string, len(values))
	for index, value := range values {
		result[index] = strings.TrimSpace(value)
	}
	slices.Sort(result)
	return slices.Compact(result)
}

func validateVRFsConfig(ctx context.Context, config VrfsModel, diagnostics *diag.Diagnostics) {
	if config.Vrfs.IsNull() || config.Vrfs.IsUnknown() {
		return
	}
	values, err := terraformVRFValues(ctx, config)
	if err != nil {
		diagnostics.AddError("Invalid VRF Configuration", err.Error())
		return
	}
	rootDeploy := isKnownBool(config.DeployAllAttachments) && config.DeployAllAttachments.ValueBool()
	conflictingVRFs := make([]string, 0)
	for name, value := range values {
		if rootDeploy && deployEnabled(value.DeployAttachments) {
			conflictingVRFs = append(conflictingVRFs, name)
		}
	}
	sort.Strings(conflictingVRFs)
	if len(conflictingVRFs) != 0 {
		diagnostics.AddAttributeError(path.Root("deploy_all_attachments"), "Conflicting VRF Deploy Scopes", "deploy_all_attachments=true cannot be combined with per-VRF deploy_attachments=true.")
		for _, name := range conflictingVRFs {
			diagnostics.AddAttributeError(path.Root("vrfs").AtMapKey(name).AtName("deploy_attachments"), "Conflicting VRF Deploy Scopes", "deploy_attachments=true cannot be combined with deploy_all_attachments=true.")
		}
	}
	for name, value := range values {
		basePath := path.Root("vrfs").AtMapKey(name)
		if isKnownBool(value.L3vniWithoutVlan) && value.L3vniWithoutVlan.ValueBool() && hasExplicitSVIIntent(value) {
			diagnostics.AddAttributeError(basePath.AtName("l3vni_without_vlan"), "Invalid No-VLAN Configuration", "l3vni_without_vlan=true cannot be combined with vlan_id, vlan_name, interface_description, mtu, or ipv6_link_local.")
		}
		validateHost(value.RpAddress, 4, false, basePath.AtName("rp_address"), diagnostics)
		validateHost(value.UnderlayMulticastAddress, 4, true, basePath.AtName("underlay_multicast_address"), diagnostics)
		validateHost(value.Ipv6RpAddress, 6, false, basePath.AtName("ipv6_rp_address"), diagnostics)
		attachments, err := terraformAttachmentValues(ctx, value)
		if err != nil {
			diagnostics.AddAttributeError(basePath.AtName("attachments"), "Invalid VRF Attachment Configuration", err.Error())
			continue
		}
		for selector, attachment := range attachments {
			attachmentPath := basePath.AtName("attachments").AtMapKey(selector)
			if attachment.IsNull() || attachment.IsUnknown() {
				diagnostics.AddAttributeError(attachmentPath, "Invalid VRF Attachment Configuration", "Attachment values must be known objects.")
				continue
			}
			validateHost(attachment.LoopbackIpv4, 4, false, attachmentPath.AtName("loopback_ipv4"), diagnostics)
			validateHost(attachment.LoopbackIpv6, 6, false, attachmentPath.AtName("loopback_ipv6"), diagnostics)
		}
	}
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
	if family == 6 && ip.To4() != nil {
		diagnostics.AddAttributeError(attributePath, "Invalid IPv6 Host", "Value must be an IPv6 host address without a prefix.")
		return
	}
	if multicast && !ip.IsMulticast() {
		diagnostics.AddAttributeError(attributePath, "Invalid Multicast Address", "Value must be a multicast IP host address.")
	}
}

func buildVRFsID(fabricName string, vrfNames []string) (string, error) {
	if err := validateVRFsIdentity(fabricName, vrfNames); err != nil {
		return "", err
	}
	names := append([]string(nil), vrfNames...)
	sort.Strings(names)
	encodedNames := make([]string, len(names))
	for index, name := range names {
		encodedNames[index] = encodeIdentityComponent(name)
	}
	return encodeIdentityComponent(fabricName) + "/[" + strings.Join(encodedNames, ",") + "]", nil
}

func validateVRFsIdentity(fabricName string, names []string) error {
	if err := validateIdentityComponent("fabric name", fabricName, maxFabricNameCharacters); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		if err := validateIdentityComponent("VRF name", name, maxVRFNameCharacters); err != nil {
			return err
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("VRF names must be unique")
		}
		seen[name] = struct{}{}
	}
	return nil
}

func parseVRFsImportID(id string) (string, []string, error) {
	var fabricName string
	var names []string
	var err error
	if strings.HasPrefix(strings.TrimSpace(id), "{") {
		fabricName, names, err = decodeLiteralVRFsImportID(id)
	} else {
		fabricName, names, err = decodeBracketedVRFsImportID(id)
	}
	if err != nil {
		return "", nil, err
	}
	if err := validateVRFsIdentity(fabricName, names); err != nil {
		return "", nil, err
	}
	sort.Strings(names)
	return fabricName, names, nil
}

func decodeLiteralVRFsImportID(id string) (string, []string, error) {
	if !utf8.ValidString(id) || !json.Valid([]byte(id)) {
		return "", nil, fmt.Errorf("invalid VRF import JSON: expected an object with fabric_name and vrfs")
	}
	decoder := json.NewDecoder(strings.NewReader(id))
	if _, err := decoder.Token(); err != nil {
		return "", nil, fmt.Errorf("invalid VRF import JSON: %w", err)
	}
	var fabricName *string
	var names []string
	seen := make(map[json.Token]bool, 2)
	for decoder.More() {
		field, err := decoder.Token()
		if err != nil {
			return "", nil, fmt.Errorf("invalid VRF import JSON: %w", err)
		}
		if seen[field] {
			return "", nil, fmt.Errorf("invalid VRF import JSON: duplicate field %q", field)
		}
		seen[field] = true
		switch field {
		case "fabric_name":
			err = decoder.Decode(&fabricName)
		case "vrfs":
			err = decoder.Decode(&names)
		default:
			return "", nil, fmt.Errorf("invalid VRF import JSON: unknown field %q", field)
		}
		if err != nil {
			return "", nil, fmt.Errorf("invalid VRF import JSON field %q: %w", field, err)
		}
	}
	if fabricName == nil || names == nil {
		return "", nil, fmt.Errorf("invalid VRF import JSON: fabric_name and vrfs are required")
	}
	return *fabricName, names, nil
}

func decodeBracketedVRFsImportID(id string) (string, []string, error) {
	separator := strings.Index(id, "/[")
	if separator <= 0 || !strings.HasSuffix(id, "]") {
		return "", nil, fmt.Errorf("invalid VRF import ID: expected <fabric>/[<vrf-name>,...] or JSON with fabric_name and vrfs")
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
			return "", nil, fmt.Errorf("invalid VRF name encoding: %w", err)
		}
		names = append(names, name)
	}
	return fabricName, names, nil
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
