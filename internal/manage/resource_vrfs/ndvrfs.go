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
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"terraform-provider-nd/internal/common/ndapi"
	commontypes "terraform-provider-nd/internal/common/types"
	"terraform-provider-nd/internal/common/utils"
	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/deployment"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	maxFabricNameCharacters  = 64
	maxVRFNameCharacters     = 94
	attachmentPageSize       = 500
	vrfAlreadyMissingMessage = "Specified VRF does not exist"
)

var errInvalidAttachmentOperationResults = errors.New("invalid VRF attachment operation results")

type vrfCreateDeployWarning struct {
	err error
}

func (e *vrfCreateDeployWarning) Error() string { return e.err.Error() }
func (e *vrfCreateDeployWarning) Unwrap() error { return e.err }

type vrfCreateCredentialWarning struct {
	err error
}

func (e *vrfCreateCredentialWarning) Error() string { return e.err.Error() }
func (e *vrfCreateCredentialWarning) Unwrap() error { return e.err }

type vrfAcceptedCredentialOmissionError struct {
	name string
}

func (e *vrfAcceptedCredentialOmissionError) Error() string {
	return fmt.Sprintf(
		"VRF %q returned neither BGP credential field after an accepted write; configure both `bgp_password` and `bgp_password_type` to reconcile",
		e.name,
	)
}

func onlyAcceptedCredentialOmissionErrors(err error) bool {
	if err == nil {
		return false
	}
	if _, ok := err.(*vrfAcceptedCredentialOmissionError); ok {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		children := joined.Unwrap()
		if len(children) == 0 {
			return false
		}
		for _, child := range children {
			if !onlyAcceptedCredentialOmissionErrors(child) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return onlyAcceptedCredentialOmissionErrors(wrapped.Unwrap())
	}
	return false
}

type vrfCaseVariant struct {
	Requested string
	Returned  string
}

type vrfCaseVariantError struct {
	variant vrfCaseVariant
}

func (e *vrfCaseVariantError) Error() string {
	return fmt.Sprintf(
		"VRF %q resolves to existing VRF %q, whose name differs only by case; import the exact controller spelling or rename one of the VRFs",
		e.variant.Requested,
		e.variant.Returned,
	)
}

type vrfResponseIdentity struct {
	FabricName string `json:"fabricName"`
	VRFName    string `json:"vrfName"`
	VRFType    string `json:"vrfType"`
}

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

type vrfCreateRollbackResult struct {
	RolledBack     []string
	Survivors      []string
	Aliases        map[attachmentID]resolvedAttachment
	PendingCleanup map[attachmentID]struct{}
	BeforeRemove   map[string]NDFCVrfsValue
}

type vrfDefinitionRecovery struct {
	beforeRemove           map[string]NDFCVrfsValue
	confirmedCreates       confirmedVRFCreates
	confirmedAliases       attachmentSwitchIDs
	unavailableDefinitions map[string]struct{}
	retryCreateReads       bool
	allowConcealedDrift    bool
}

type attachmentID struct {
	VRFName  string
	SwitchID string
}

type resolvedAttachment struct {
	ID       attachmentID
	Selector string
	Config   AttachListValue
}

type remoteAttachment struct {
	ID           attachmentID
	Value        NDFCAttachListValue
	Base         map[string]any
	Attached     bool
	PeerSwitchID string
	ErrorMessage string
}

type attachmentOperationResponse struct {
	Results []attachmentOperationResult `json:"results"`
}

type attachmentOperationResult struct {
	VRFName  string `json:"vrfName"`
	SwitchID string `json:"switchId"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

type attachmentDeploymentEvidence struct {
	acceptedSubmission    bool
	observedAfterAccepted bool
	unresolved            map[attachmentID]struct{}
}

type attachmentCounts struct {
	Remaining *int `json:"remaining"`
	Total     *int `json:"total"`
}

type normalizedCounts struct {
	Remaining int
	Total     int
}

type vrfMutationProgress struct {
	requested map[string]struct{}
	accepted  map[string]struct{}
	failed    map[string]struct{}
}

func newVRFMutationProgress() *vrfMutationProgress {
	return &vrfMutationProgress{
		requested: make(map[string]struct{}),
		accepted:  make(map[string]struct{}),
		failed:    make(map[string]struct{}),
	}
}

func (p *vrfMutationProgress) request(labels ...string) {
	for _, label := range labels {
		p.requested[label] = struct{}{}
	}
}

func (p *vrfMutationProgress) accept(labels ...string) {
	for _, label := range labels {
		p.requested[label] = struct{}{}
		p.accepted[label] = struct{}{}
		delete(p.failed, label)
	}
}

func (p *vrfMutationProgress) fail(labels ...string) {
	for _, label := range labels {
		p.requested[label] = struct{}{}
		if _, accepted := p.accepted[label]; !accepted {
			p.failed[label] = struct{}{}
		}
	}
}

func (p *vrfMutationProgress) failUnaccepted(labels []string) {
	for _, label := range labels {
		if _, accepted := p.accepted[label]; !accepted {
			p.fail(label)
		}
	}
}

func (p *vrfMutationProgress) unrequest(labels ...string) {
	for _, label := range labels {
		delete(p.requested, label)
	}
}

func (p *vrfMutationProgress) wrap(ctx context.Context, cause error) error {
	if cause == nil {
		return nil
	}
	notAttempted := make(map[string]struct{})
	for label := range p.requested {
		if _, accepted := p.accepted[label]; accepted {
			continue
		}
		if _, failed := p.failed[label]; failed {
			continue
		}
		notAttempted[label] = struct{}{}
	}
	requestedLabels := slices.Sorted(maps.Keys(p.requested))
	acceptedLabels := slices.Sorted(maps.Keys(p.accepted))
	failedLabels := slices.Sorted(maps.Keys(p.failed))
	notAttemptedLabels := slices.Sorted(maps.Keys(notAttempted))
	tflog.Warn(ctx, "VRF mutation completed with partial remote progress", map[string]any{
		"requested":     len(requestedLabels),
		"accepted":      len(acceptedLabels),
		"failed":        len(failedLabels),
		"not_attempted": len(notAttemptedLabels),
	})
	return errors.Join(cause, fmt.Errorf(
		"partial remote state may remain: requested=%v accepted=%v failed=%v not-attempted=%v",
		vrfDiagnosticList(requestedLabels),
		vrfDiagnosticList(acceptedLabels),
		vrfDiagnosticList(failedLabels),
		vrfDiagnosticList(notAttemptedLabels),
	))
}

const (
	maxVRFDiagnosticItems         = 8
	maxVRFDiagnosticIdentityBytes = 512
	maxVRFDiagnosticMessageBytes  = 1024
)

type vrfDiagnosticList []string

func (items vrfDiagnosticList) String() string {
	sample, remaining := sampleVRFDiagnosticItems(items)
	rendered := make([]string, len(sample))
	for i, identity := range sample {
		rendered[i] = excerptVRFDiagnosticItem(identity, maxVRFDiagnosticIdentityBytes, "identity")
	}
	if remaining == "" {
		return fmt.Sprint(rendered)
	}
	return fmt.Sprintf("%v %s", rendered, remaining)
}

// Callers keep sorting and accounting for every identity. Only diagnostic
// output uses the sample.
func sampleVRFDiagnosticItems(sortedItems []string) ([]string, string) {
	if len(sortedItems) <= maxVRFDiagnosticItems {
		return sortedItems, ""
	}
	return sortedItems[:maxVRFDiagnosticItems], fmt.Sprintf("(total=%d, omitted=%d)",
		len(sortedItems), len(sortedItems)-maxVRFDiagnosticItems)
}

func excerptVRFDiagnosticItem(value string, maxBytes int, kind string) string {
	if len(value) <= maxBytes {
		return value
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end] + "... (" + kind + " truncated)"
}

func definitionProgressLabels(operation string, names []string) []string {
	labels := make([]string, 0, len(names))
	for _, name := range sortedUniqueStrings(names) {
		labels = append(labels, fmt.Sprintf("definition:%s:%s", operation, name))
	}
	return labels
}

func attachmentProgressLabels[T any](operation string, ids map[attachmentID]T) []string {
	labels := make([]string, 0, len(ids))
	for _, id := range sortedAttachmentIDs(ids) {
		labels = append(labels, fmt.Sprintf("attachment:%s:%s/%s", operation, id.VRFName, id.SwitchID))
	}
	return labels
}

func mergeAttachmentIDSets(groups ...map[attachmentID]struct{}) map[attachmentID]struct{} {
	size := 0
	for _, group := range groups {
		size += len(group)
	}
	merged := make(map[attachmentID]struct{}, size)
	for _, group := range groups {
		maps.Copy(merged, group)
	}
	return merged
}

func attachmentsIncludeVRFs[T any](attachments map[attachmentID]T, names map[string]struct{}) bool {
	for id := range attachments {
		if _, included := names[id.VRFName]; included {
			return true
		}
	}
	return false
}

func attachmentsMissingForVRFs[T, U any](attempted map[attachmentID]T, accepted map[attachmentID]U, names map[string]struct{}) bool {
	for id := range attempted {
		if _, relevant := names[id.VRFName]; !relevant {
			continue
		}
		if _, succeeded := accepted[id]; !succeeded {
			return true
		}
	}
	return false
}

type attachmentMetadata struct {
	Counts *attachmentCounts `json:"counts"`
}

type attachmentQueryEnvelope struct {
	Attachments *[]json.RawMessage  `json:"attachments"`
	Meta        *attachmentMetadata `json:"meta"`
	Metadata    *attachmentMetadata `json:"metadata"`
}

func (r *vrfsResource) createVRFs(ctx context.Context, plan, config VrfsModel, attachmentIDs attachmentSwitchIDs, concealedOut *map[string]struct{}, deployRetryOut *deployRetryPairs) (*VrfsModel, error) {
	if deployRetryOut != nil {
		*deployRetryOut = make(deployRetryPairs)
	}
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
	if err := validateVRFsIdentity(fabricName, names); err != nil {
		return nil, err
	}
	if len(names) == 0 {
		// An empty bulk resource still validates that its fabric exists, but no
		// definition decoding needs a VRF type during the empty-state refresh.
		_, vrfType, err := r.readVRFFabric(ctx, fabricName)
		if err != nil {
			return nil, err
		}
		return refreshVRFModel(ctx, r, plan, nil, attachmentIDs, nil, concealedOut, nil, vrfType)
	}
	fabric, vrfType, err := r.readVRFFabric(ctx, fabricName)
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
			if err := validateVRFResponseIdentity(response, fabricName, name, vrfType); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("VRF %q already exists in fabric %q; import it instead of creating it", name, fabricName)
		}
		if !errors.Is(err, ndapi.ErrNotFound) {
			return nil, fmt.Errorf("VRF %q read failed: %w", name, err)
		}
	}
	desiredAttachments, err := r.resolveAttachmentSelectors(ctx, fabricName, configured, attachmentIDs, false)
	if err != nil {
		return nil, err
	}

	definitions, err := prepareVRFCreateRequests(ctx, fabricName, vrfType, fabric.Management.L3VNIWithoutVLANDefault, names, definitionValues)
	if err != nil {
		return nil, err
	}
	progress := newVRFMutationProgress()
	definitionLabels := definitionProgressLabels("create", names)
	attachmentLabels := attachmentProgressLabels("reconcile", desiredAttachments)
	deployTargets := configuredDeployTargets(config, configured, desiredAttachments)
	deployLabels := attachmentProgressLabels("deploy", deployTargets)
	progress.request(definitionLabels...)
	progress.request(attachmentLabels...)
	progress.request(deployLabels...)

	var credentialRefresh bgpCredentialRefreshBaselines
	createSummary, mutationErr := r.createVRFDefinitions(ctx, fabricName, definitions)
	definitionCreateFailed := mutationErr != nil
	acceptedCreates := recordCreateCredentialOutcomes(&credentialRefresh, names, definitionValues, createSummary.Accepted, mutationErr)
	progress.accept(definitionProgressLabels("create", createSummary.Accepted)...)
	if mutationErr != nil {
		progress.failUnaccepted(definitionLabels)
	}
	rollbackNeeded := definitionCreateFailed && len(acceptedCreates) != 0
	reconcileEvidence := make(map[attachmentID]vrfAttachmentReconcileEvidence)
	if mutationErr == nil && len(desiredAttachments) != 0 {
		accepted, attempted, converged, writeAttempted, reconcileErr := r.reconcileDesiredAttachments(ctx, fabricName, vrfType, desiredAttachments, nil, nil, nil, nil, reconcileEvidence)
		progress.accept(attachmentProgressLabels("reconcile", accepted)...)
		progress.accept(attachmentProgressLabels("reconcile", converged)...)
		if reconcileErr != nil {
			progress.failUnaccepted(attachmentProgressLabels("reconcile", attempted))
			rollbackNeeded = writeAttempted && attachmentsIncludeVRFs(attempted, acceptedCreates)
		}
		mutationErr = reconcileErr
	} else if mutationErr == nil {
		progress.accept(attachmentLabels...)
	}

	deployFailed := false
	failedDeploy := make(map[attachmentID]struct{})
	retryDeploy := make(map[attachmentID]struct{})
	var retrySwitchSync map[attachmentID]struct{}
	if mutationErr == nil {
		deployed := r.runVRFAttachmentDeployment(ctx, fabricName, deployTargets, nil, false)
		failedDeploy = deployed.failed
		retryDeploy = deployed.retryDeploy
		retrySwitchSync = deployed.retrySync
		progress.accept(attachmentProgressLabels("deploy", deployed.accepted)...)
		progress.fail(attachmentProgressLabels("deploy", failedDeploy)...)
		if deployed.deployErr != nil {
			mutationErr = deployed.deployErr
			deployFailed = true
		} else {
			mutationErr = deployed.syncErr
		}
	}

	recoveryNames := slices.Clone(names)
	rollbackResult := vrfCreateRollbackResult{}
	var rollbackErr error
	if definitionCreateFailed {
		recovery := make(map[string]struct{})
		authoritativeFailures := stringSet(createSummary.Failed...)
		for _, name := range names {
			if _, failed := authoritativeFailures[name]; !failed {
				recovery[name] = struct{}{}
			}
		}
		recoveryNames = slices.Sorted(maps.Keys(recovery))
	}
	if mutationErr != nil && rollbackNeeded {
		rollbackResult, rollbackErr = r.rollbackCreatedVRFs(ctx, fabricName, vrfType, acceptedCreates, desiredAttachments, attachmentIDs, nil)
		recovery := stringSet(recoveryNames...)
		for name := range acceptedCreates {
			delete(recovery, name)
		}
		for _, name := range rollbackResult.Survivors {
			recovery[name] = struct{}{}
		}
		recoveryNames = slices.Sorted(maps.Keys(recovery))
		mutationErr = errors.Join(mutationErr, rollbackErr)
	}
	if !rollbackNeeded || len(rollbackResult.Survivors) != 0 {
		mutationErr = progress.wrap(ctx, mutationErr)
	}
	if mutationErr != nil && len(recoveryNames) == 0 {
		return nil, mutationErr
	}
	var refreshed *VrfsModel
	var refreshErr error
	if rollbackNeeded {
		recovery := vrfDefinitionRecovery{beforeRemove: rollbackResult.BeforeRemove}
		refreshed, refreshErr = refreshVRFModelWithAliases(ctx, r, plan, recoveryNames, attachmentIDs, nil, concealedOut, rollbackResult.Aliases, rollbackResult.PendingCleanup, recovery, &credentialRefresh, nil, vrfType)
	} else {
		refreshed, refreshErr = refreshVRFModel(ctx, r, plan, recoveryNames, attachmentIDs, nil, concealedOut, &credentialRefresh, vrfType)
	}
	if refreshed != nil && deployRetryOut != nil {
		for id := range retryDeploy {
			(*deployRetryOut)[id] = deployRetryIntent{}
		}
		for id := range retrySwitchSync {
			(*deployRetryOut)[id] = reconcileEvidence[id].switchSyncRetry(nil)
		}
	}
	if deployFailed && refreshErr == nil {
		return refreshed, &vrfCreateDeployWarning{err: mutationErr}
	}
	// Framework Create errors taint otherwise valid state. An exact accepted
	// create followed only by credential omission has authoritative ownership,
	// so preserve the concealed observed state and require explicit credentials
	// on the next mutation without forcing a destructive replacement.
	if mutationErr == nil && refreshed != nil && onlyAcceptedCredentialOmissionErrors(refreshErr) {
		return refreshed, &vrfCreateCredentialWarning{err: refreshErr}
	}
	return refreshed, errors.Join(mutationErr, refreshErr)
}

func (r *vrfsResource) readVRFs(ctx context.Context, state VrfsModel, attachmentIDs attachmentSwitchIDs, priorConcealed map[string]struct{}, concealedOut *map[string]struct{}, confirmedCreates confirmedVRFCreates, vrfType string, allowConcealedDrift bool) (*VrfsModel, bool, []vrfCaseVariant, error) {
	values, err := terraformVRFValues(ctx, state)
	if err != nil {
		return nil, false, nil, err
	}
	names := vrfNamesWithConfirmedCreates(values, confirmedCreates)
	caseVariants := make([]vrfCaseVariant, 0)
	recovery := vrfDefinitionRecovery{confirmedCreates: confirmedCreates, confirmedAliases: attachmentIDs, allowConcealedDrift: allowConcealedDrift}
	refreshed, err := refreshVRFModelWithAliases(ctx, r, state, names, attachmentIDs, priorConcealed, concealedOut, nil, nil, recovery, nil, &caseVariants, vrfType)
	if err != nil {
		return nil, false, caseVariants, err
	}
	return refreshed, len(values) != 0 && len(refreshed.Vrfs.Elements()) == 0, caseVariants, nil
}

func vrfNamesWithConfirmedCreates(values map[string]VrfsValue, confirmedCreates confirmedVRFCreates) []string {
	names := slices.Collect(maps.Keys(values))
	names = slices.AppendSeq(names, maps.Keys(confirmedCreates))
	slices.Sort(names)
	return slices.Compact(names)
}

func confirmedCreateAttachmentAliases(identities attachmentSwitchIDs, confirmedCreates confirmedVRFCreates) map[attachmentID]resolvedAttachment {
	aliases := make(map[attachmentID]resolvedAttachment)
	for name := range confirmedCreates {
		for _, selector := range slices.Sorted(maps.Keys(identities[name])) {
			id := attachmentID{VRFName: name, SwitchID: identities[name][selector]}
			if _, exists := aliases[id]; !exists {
				aliases[id] = resolvedAttachment{ID: id, Selector: selector}
			}
		}
	}
	return aliases
}

func (r *vrfsResource) updateVRFs(ctx context.Context, plan, config, state VrfsModel, attachmentIDs attachmentSwitchIDs, priorConcealed map[string]struct{}, priorDeployRetry deployRetryPairs, confirmedCreates confirmedVRFCreates, confirmedAliases attachmentSwitchIDs, concealedOut *map[string]struct{}, deployRetryOut *deployRetryPairs) (result *VrfsModel, resultErr error) {
	if deployRetryOut != nil {
		*deployRetryOut = maps.Clone(priorDeployRetry)
	}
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
	fabricName := config.FabricName.ValueString()
	if err := validateVRFsIdentity(fabricName, slices.Sorted(maps.Keys(configured))); err != nil {
		return nil, err
	}
	fabric, vrfType, err := r.readVRFFabric(ctx, fabricName)
	if err != nil {
		return nil, err
	}
	if len(confirmedCreates) != 0 {
		// A saved plan can run without refresh. Reconcile confirmed adds as
		// observed prior state before classifying another mutation.
		refreshed, _, _, err := r.readVRFs(ctx, state, attachmentIDs, priorConcealed, concealedOut, confirmedCreates, vrfType, false)
		if err != nil {
			return nil, err
		}
		state = *refreshed
		priorConcealed = *concealedOut
		prior, err = terraformVRFValues(ctx, state)
		if err != nil {
			return nil, err
		}
		if err := validateDeployPolicyTransition(config, state, configured, prior); err != nil {
			return nil, err
		}
	}
	createDefinitionValues := make(map[string]VrfsValue)
	credentialBaselines := make(map[string]NDFCVrfsValue)
	definitionUpdates := make(map[string]map[string]any)
	credentialRefresh := bgpCredentialRefreshBaselines{omittedUpdates: make(map[string]struct{})}
	planData := plan.GetModelData()
	stateData := state.GetModelData()
	adds, deletes, updates := classifyVRFChanges(configured, prior, planData, stateData)
	for _, name := range updates {
		if isKnownInt64(configured[name].VrfId) && !prior[name].VrfId.IsNull() &&
			configured[name].VrfId.ValueInt64() != prior[name].VrfId.ValueInt64() {
			return nil, fmt.Errorf("VRF %q `vrf_id` is immutable after creation", name)
		}
	}
	// Resolve prior identities first. Existing serial-keyed state can seed the
	// private map without inventory, and every previously recorded selector uses
	// its original canonical switch even if current inventory has drifted.
	priorAttachments, err := r.resolveAttachmentSelectors(ctx, fabricName, prior, attachmentIDs, true)
	if err != nil {
		return nil, err
	}
	desiredAttachments, err := r.resolveAttachmentSelectors(ctx, fabricName, configured, attachmentIDs, false)
	if err != nil {
		return nil, err
	}
	retainedDeployRetry := deployRetryTargets(config, configured, desiredAttachments, priorDeployRetry)
	if deployRetryOut != nil {
		*deployRetryOut = maps.Clone(retainedDeployRetry)
		if deployEnabled(state.Deploy) && !deployEnabled(config.Deploy) {
			defer func() {
				if resultErr == nil || (result != nil && !deployEnabled(result.Deploy)) {
					return
				}
				// A failed scope switch can leave the root policy in state.
				// Preserve still-desired retries excluded by the proposed scope.
				for id, intent := range priorDeployRetry {
					if _, desired := desiredAttachments[id]; desired && !deployEnabled(configured[id.VRFName].Deploy) {
						(*deployRetryOut)[id] = intent
					}
				}
			}()
		}
	}
	for _, id := range sortedAttachmentIDs(retainedDeployRetry) {
		intent := retainedDeployRetry[id]
		if intent.switchSyncOnly && intent.vni == nil {
			return nil, fmt.Errorf("VRF attachment %s switch sync retry has no previously verified VNI", attachmentLabel(id))
		}
	}
	knownExplicitAttachments := make(map[attachmentID]struct{}, len(priorAttachments)+len(desiredAttachments))
	for id := range priorAttachments {
		knownExplicitAttachments[id] = struct{}{}
	}
	for id := range desiredAttachments {
		knownExplicitAttachments[id] = struct{}{}
	}
	potentialDefinitionChanges := make(map[string]struct{}, len(adds)+len(updates)+len(deletes))
	for _, names := range [][]string{adds, updates, deletes} {
		for _, name := range names {
			potentialDefinitionChanges[name] = struct{}{}
		}
	}
	plannedAttachmentWrites, err := plannedAttachmentWriteTargets(ctx, desiredAttachments, priorAttachments, stateData)
	if err != nil {
		return nil, err
	}
	potentialDeployTargets := updateDeployTargets(config, state, configured, prior, desiredAttachments, potentialDefinitionChanges, plannedAttachmentWrites)
	for id := range retainedDeployRetry {
		potentialDeployTargets[id] = struct{}{}
	}
	potentialDeployLabels := attachmentProgressLabels("deploy", potentialDeployTargets)
	var createDefinitions []map[string]any
	var removeNames []string
	removedAttachments := make(map[attachmentID]struct{})
	detachedAttachments := make(map[attachmentID]struct{})
	observedDetachedAttachments := make(map[attachmentID]struct{})
	var touchedAttachments map[attachmentID]struct{}
	var attemptedAttachmentWrites map[attachmentID]struct{}
	var attachmentWriteAttempted bool
	var attachmentReconcileFailed bool
	var definitionCreateFailed bool
	var rollbackNeeded, deployFailed bool
	createRecoveryNames := make([]string, 0)
	rollbackEligible := make(map[string]struct{})
	acceptedUpdates := make(map[string]*int64)
	attachmentPreflight := make(map[string]vrfAttachmentPreflight)
	reconcileEvidence := make(map[attachmentID]vrfAttachmentReconcileEvidence)
	guardedRetryVNIs := make(map[string]*int64)
	var beforeMutationAttachments map[attachmentID]remoteAttachment
	rollbackResult := vrfCreateRollbackResult{}
	progress := newVRFMutationProgress()
	credentialSafeRecovery := func(refreshed *VrfsModel, recoveryErr error) (*VrfsModel, error) {
		if refreshed != nil || !credentialRefresh.hasOutcomes() {
			return refreshed, recoveryErr
		}
		fallback, fallbackErr := credentialSafeUpdateFallback(ctx, state, priorConcealed, &credentialRefresh, concealedOut)
		if fallback != nil {
			// The fallback intentionally retains prior public attachment state;
			// keep its private selector identities on the same boundary.
			fallbackErr = errors.Join(fallbackErr, retainAttachmentSwitchIDs(ctx, attachmentIDs, prior))
		}
		return fallback, errors.Join(recoveryErr, fallbackErr)
	}
	refreshFailedUpdate := func(cause error) (*VrfsModel, error) {
		names := sortedUniqueStrings(append(slices.Sorted(maps.Keys(prior)), createRecoveryNames...))
		newAliases := make(map[attachmentID]resolvedAttachment)
		if attachmentWriteAttempted {
			maps.Copy(newAliases, desiredAttachments)
		}
		maps.Copy(newAliases, rollbackResult.Aliases)
		if len(newAliases) == 0 {
			newAliases = nil
		}
		// Base recovery on prior state so an unapplied deployment policy is not recorded.
		pendingRefresh := mergeAttachmentIDSets(detachedAttachments, observedDetachedAttachments, rollbackResult.PendingCleanup)
		unavailableDefinitions := make(map[string]struct{})
		recovery := vrfDefinitionRecovery{
			beforeRemove: rollbackResult.BeforeRemove, confirmedCreates: confirmedCreates,
			confirmedAliases: confirmedAliases, unavailableDefinitions: unavailableDefinitions, retryCreateReads: true,
		}
		refreshed, refreshErr := refreshVRFModelWithAliases(ctx, r, state, names, attachmentIDs, priorConcealed, concealedOut, newAliases, pendingRefresh, recovery, &credentialRefresh, nil, vrfType)
		if !deployFailed && deployRetryOut != nil {
			skipped := mergeAttachmentIDSets(attemptedAttachmentWrites)
			for id := range desiredAttachments {
				if _, accepted := acceptedUpdates[id.VRFName]; accepted {
					skipped[id] = struct{}{}
				}
			}
			alreadyEnabled := deployRetryTargets(config, configured, desiredAttachments, skipped)
			if !deployEnabled(state.Deploy) {
				alreadyEnabled = deployRetryTargets(state, prior, desiredAttachments, alreadyEnabled)
			}
			if refreshed != nil && len(alreadyEnabled) != 0 {
				refreshErr = errors.Join(refreshErr, retainSkippedAttachmentDeploys(ctx, *refreshed, alreadyEnabled, desiredAttachments, attachmentIDs, *deployRetryOut))
			}
			for id := range alreadyEnabled {
				// A completed PUT can be followed by an unavailable recovery
				// GET. Retain the pre-write identity for fresh verification on
				// retry, without publishing a new definition or attachment model.
				vni := acceptedUpdates[id.VRFName]
				_, unavailable := unavailableDefinitions[id.VRFName]
				if unavailable && vni != nil && beforeMutationAttachments[id].Attached {
					(*deployRetryOut)[id] = deployRetryIntent{vni: vni}
				}
			}
			if !rollbackNeeded && deployEnabled(state.Deploy) && deployEnabled(config.Deploy) {
				// An exact attachment acknowledgement can retain deploy intent for
				// a confirmed new VRF while its definition GET is unavailable.
				for id := range touchedAttachments {
					_, newlyCreated := rollbackEligible[id.VRFName]
					_, unavailable := unavailableDefinitions[id.VRFName]
					_, tracked := confirmedCreates[id.VRFName]
					attachment, desired := desiredAttachments[id]
					if newlyCreated && unavailable && tracked && desired &&
						confirmedAliases[id.VRFName][attachment.Selector] == id.SwitchID {
						if _, alreadyPending := (*deployRetryOut)[id]; !alreadyPending {
							(*deployRetryOut)[id] = deployRetryIntent{}
						}
					}
				}
			}
		}
		refreshed, refreshErr = credentialSafeRecovery(refreshed, refreshErr)
		return refreshed, errors.Join(cause, refreshErr)
	}
	mutationStarted := false
	preflightErr := func() error {
		existingUpdates := make([]string, 0, len(updates))
		for _, name := range updates {
			current, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
			if err != nil {
				return err
			}
			if !found {
				adds = append(adds, name)
				continue
			}
			if configuredVNI := configured[name].VrfId; isKnownInt64(configuredVNI) {
				if err := verifyVRFUpdateVNI(name, configuredVNI.ValueInt64Pointer(), current.VrfId); err != nil {
					return err
				}
			}
			previous, hadPrevious := stateData.Vrfs[name]
			if err := verifyVRFUpdateVNI(name, previous.VrfId, current.VrfId); err != nil {
				return err
			}
			_, wasConcealed := priorConcealed[name]
			desired := configured[name]
			if err := validateDefinitionUpdate(name, desired, previous, hadPrevious, current, wasConcealed); err != nil {
				return err
			}
			payload, err := buildDefinitionPayload(ctx, fabricName, name, vrfType, desired)
			if err != nil {
				return fmt.Errorf("VRF %q: %w", name, err)
			}
			credentialBaselines[name] = current
			definitionUpdates[name] = payload
			existingUpdates = append(existingUpdates, name)
		}
		updates = existingUpdates

		removeNames = make([]string, 0, len(deletes))
		for _, name := range deletes {
			_, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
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
			_, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
			if err != nil {
				return err
			}
			if found {
				return fmt.Errorf("VRF %q already exists in fabric %q; import it instead of adding it", name, fabricName)
			}
			previous, hadPrevious := prior[name]
			effective, err := effectiveBGPCredentials(configured[name], previous, hadPrevious)
			if err != nil {
				return fmt.Errorf("VRF %q: %w", name, err)
			}
			createDefinitionValues[name] = effective
		}
		var err error
		createDefinitions, err = prepareVRFCreateRequests(ctx, fabricName, vrfType, fabric.Management.L3VNIWithoutVLANDefault, adds, createDefinitionValues)
		if err != nil {
			return err
		}
		managedAttachments, err := r.queryManagedAttachments(ctx, fabricName, vrfType, slices.Sorted(maps.Keys(prior)), knownExplicitAttachments, confirmedCreates, attachmentPreflight)
		if err != nil {
			return err
		}
		for _, name := range updates {
			observed, found := attachmentPreflight[name]
			if !found {
				return fmt.Errorf("VRF %q disappeared from Nexus Dashboard during attachment preflight", name)
			}
			baseline := credentialBaselines[name]
			if err := verifyVRFUpdateVNI(name, baseline.VrfId, observed.vni); err != nil {
				return err
			}
			if baseline.VrfId == nil && observed.vni != nil {
				// Keep the first available VNI from the existing preflight reads.
				baseline.VrfId = observed.vni
				credentialBaselines[name] = baseline
			}
		}
		// Empty and absent sets can require no PUT. Validate the configured
		// intent against the fresh definition even when no PUT was selected.
		for _, name := range slices.Sorted(maps.Keys(configured)) {
			observed, found := attachmentPreflight[name]
			if !found {
				continue
			}
			desired := configured[name]
			ipv4Enabled, ipv6Enabled := observed.ipv4TRM, observed.ipv6TRM
			if isKnownBool(desired.Trm) {
				ipv4Enabled = desired.Trm.ValueBool()
			}
			if isKnownBool(desired.Ipv6Trm) {
				ipv6Enabled = desired.Ipv6Trm.ValueBool()
			}
			if err := validateMVPNRouteTargetIntent(desired, ipv4Enabled || ipv6Enabled); err != nil {
				return fmt.Errorf("VRF %q: %w", name, err)
			}
		}
		beforeMutationAttachments = managedAttachments
		for _, id := range sortedAttachmentIDs(retainedDeployRetry) {
			intent := retainedDeployRetry[id]
			expected := intent.vni
			if expected == nil {
				continue
			}
			actual, found := attachmentPreflight[id.VRFName]
			if !found && intent.switchSyncOnly {
				return fmt.Errorf("VRF attachment %s switch sync retry could not verify the current VNI", attachmentLabel(id))
			}
			if found {
				if err := verifyDeployRetryVNI(id.VRFName, expected, actual.vni); err != nil {
					return err
				}
			}
			if intent.switchSyncOnly || managedAttachments[id].Attached {
				guardedRetryVNIs[id.VRFName] = expected
			} else {
				delete(retainedDeployRetry, id)
				if deployRetryOut != nil {
					delete(*deployRetryOut, id)
				}
			}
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
		progress.request(definitionProgressLabels("remove", removeNames)...)
		progress.request(definitionProgressLabels("update", updates)...)
		progress.request(definitionProgressLabels("create", adds)...)
		progress.request(attachmentProgressLabels("reconcile", desiredAttachments)...)
		progress.request(attachmentProgressLabels("detach", removedAttachments)...)
		cleanupCandidates := make(map[attachmentID]struct{}, len(removedAttachments)+len(detachedAttachments))
		maps.Copy(cleanupCandidates, removedAttachments)
		maps.Copy(cleanupCandidates, detachedAttachments)
		progress.request(attachmentProgressLabels("cleanup", cleanupCandidates)...)
		// Register deployment before mutation so a failure in an earlier phase
		// reports the skipped scope as not attempted.
		progress.request(potentialDeployLabels...)
		if len(removedAttachments) != 0 {
			mutationStarted = true
			accepted, observed, err := r.detachVRFAttachments(ctx, fabricName, removedAttachments)
			progress.accept(attachmentProgressLabels("detach", accepted)...)
			if err != nil {
				progress.failUnaccepted(attachmentProgressLabels("detach", removedAttachments))
			}
			maps.Copy(detachedAttachments, accepted)
			maps.Copy(observedDetachedAttachments, observed)
			return err
		}
		return nil
	}()
	if preflightErr != nil {
		var cleanupErr error
		if len(detachedAttachments) != 0 {
			acceptedCleanup, failedCleanup, err := r.deployVRFCleanup(ctx, fabricName, detachedAttachments)
			cleanupErr = err
			progress.accept(attachmentProgressLabels("cleanup", acceptedCleanup)...)
			progress.fail(attachmentProgressLabels("cleanup", failedCleanup)...)
		}
		if !mutationStarted {
			return nil, errors.Join(preflightErr, cleanupErr)
		}
		return refreshFailedUpdate(progress.wrap(ctx, errors.Join(preflightErr, cleanupErr)))
	}
	if len(detachedAttachments) != 0 {
		mutationStarted = true
		acceptedCleanup, failedCleanup, err := r.deployVRFCleanup(ctx, fabricName, detachedAttachments)
		progress.accept(attachmentProgressLabels("cleanup", acceptedCleanup)...)
		progress.fail(attachmentProgressLabels("cleanup", failedCleanup)...)
		if err != nil {
			return refreshFailedUpdate(progress.wrap(ctx, err))
		}
	}
	mutationErr := func() error {
		if len(removeNames) != 0 {
			mutationStarted = true
			summary, _, err := r.removeVRFDefinitions(ctx, fabricName, removeNames)
			progress.accept(definitionProgressLabels("remove", summary.Accepted)...)
			if err != nil {
				progress.failUnaccepted(definitionProgressLabels("remove", removeNames))
				return err
			}
		}
		for _, name := range updates {
			current, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("VRF %q disappeared before its update could be applied", name)
			}
			if err := verifyConfirmedVRFID(name, confirmedCreates[name], current.VrfId); err != nil {
				return err
			}
			if err := verifyDeployRetryVNI(name, guardedRetryVNIs[name], current.VrfId); err != nil {
				return err
			}
			previous, hadPrevious := credentialBaselines[name]
			if !hadPrevious {
				return fmt.Errorf("VRF %q credential preflight baseline was not prepared", name)
			}
			if err := verifyVRFUpdateVNI(name, previous.VrfId, current.VrfId); err != nil {
				return err
			}
			_, wasConcealed := priorConcealed[name]
			desired := configured[name]
			if err := validateDefinitionUpdate(name, desired, previous, hadPrevious, current, wasConcealed); err != nil {
				return err
			}
			mutationStarted = true
			if err := r.replaceVRFDefinition(ctx, fabricName, name, definitionUpdates[name]); err != nil {
				var requestErr *ndapi.RequestError
				if !errors.As(err, &requestErr) || requestErr.StatusCode == http.StatusRequestTimeout || requestErr.StatusCode >= http.StatusInternalServerError {
					// A transport or server failure does not prove whether ND applied the
					// request. Keep only an uncertainty marker, never the attempted secret.
					credentialRefresh.markUnconfirmed(name, desired)
				}
				progress.fail(definitionProgressLabels("update", []string{name})...)
				return err
			}
			credentialRefresh.confirm(name, desired)
			if bgpCredentialsOmitted(desired) {
				credentialRefresh.omittedUpdates[name] = struct{}{}
			}
			acceptedUpdates[name] = nil
			if observed := attachmentPreflight[name].vni; observed != nil && *observed >= 1 && *observed <= 16777214 &&
				current.VrfId != nil && *observed == *current.VrfId {
				acceptedUpdates[name] = observed
			}
			progress.accept(definitionProgressLabels("update", []string{name})...)
		}

		mutationStarted = mutationStarted || len(adds) != 0
		createSummary, err := r.createVRFDefinitions(ctx, fabricName, createDefinitions)
		definitionCreateFailed = err != nil
		acceptedCreates := recordCreateCredentialOutcomes(&credentialRefresh, adds, createDefinitionValues, createSummary.Accepted, err)
		// A recreated prior-state name remains owned by its existing state.
		// Record only new names before the pre-attachment GET can observe a VNI.
		for name := range acceptedCreates {
			if _, previouslyOwned := prior[name]; !previouslyOwned {
				rollbackEligible[name] = struct{}{}
				value := createDefinitionValues[name].VrfId
				confirmedCreates[name] = nil
				if isKnownInt64(value) {
					confirmedCreates[name] = value.ValueInt64Pointer()
				}
			}
		}
		progress.accept(definitionProgressLabels("create", createSummary.Accepted)...)
		if err != nil {
			authoritativeFailures := stringSet(createSummary.Failed...)
			for _, name := range adds {
				if _, failed := authoritativeFailures[name]; !failed {
					createRecoveryNames = append(createRecoveryNames, name)
				}
			}
			progress.failUnaccepted(definitionProgressLabels("create", adds))
			return err
		}
		createRecoveryNames = slices.Clone(adds)
		var convergedAttachments map[attachmentID]struct{}
		touchedAttachments, attemptedAttachmentWrites, convergedAttachments, attachmentWriteAttempted, err = r.reconcileDesiredAttachments(
			ctx, fabricName, vrfType, desiredAttachments, knownExplicitAttachments, detachedAttachments, confirmedCreates, guardedRetryVNIs, reconcileEvidence,
		)
		for id := range touchedAttachments {
			if _, tracked := confirmedCreates[id.VRFName]; tracked {
				err = errors.Join(err, recordAttachmentSwitchID(confirmedAliases, id.VRFName, desiredAttachments[id].Selector, id.SwitchID))
			}
		}
		progress.accept(attachmentProgressLabels("reconcile", touchedAttachments)...)
		progress.accept(attachmentProgressLabels("reconcile", convergedAttachments)...)
		if err != nil {
			attachmentReconcileFailed = true
			progress.failUnaccepted(attachmentProgressLabels("reconcile", attemptedAttachmentWrites))
		} else {
			// A successful reconciliation includes desired pairs that were already
			// converged and therefore required no write.
			progress.accept(attachmentProgressLabels("reconcile", desiredAttachments)...)
		}
		mutationStarted = mutationStarted || attachmentWriteAttempted
		return err
	}()
	if len(rollbackEligible) != 0 {
		defer func() {
			var observed map[string]attr.Value
			if result != nil {
				observed = result.Vrfs.Elements()
			}
			for name := range rollbackEligible {
				if _, tracked := confirmedCreates[name]; !tracked || observed[name] != nil {
					continue
				}
				if _, sentCredential := credentialRefresh.confirmed[name]; sentCredential {
					(*concealedOut)[name] = struct{}{}
				}
			}
		}()
	}
	rollbackNeeded = definitionCreateFailed && len(rollbackEligible) != 0 ||
		attachmentReconcileFailed && attachmentWriteAttempted && attachmentsMissingForVRFs(attemptedAttachmentWrites, touchedAttachments, rollbackEligible)
	if mutationErr != nil && rollbackNeeded {
		var rollbackErr error
		rollbackResult, rollbackErr = r.rollbackCreatedVRFs(ctx, fabricName, vrfType, rollbackEligible, desiredAttachments, attachmentIDs, confirmedCreates)
		for _, name := range rollbackResult.RolledBack {
			delete(confirmedCreates, name)
		}
		recovery := stringSet(createRecoveryNames...)
		for name := range rollbackEligible {
			delete(recovery, name)
		}
		for _, name := range rollbackResult.Survivors {
			recovery[name] = struct{}{}
		}
		createRecoveryNames = slices.Sorted(maps.Keys(recovery))
		mutationErr = errors.Join(mutationErr, rollbackErr)
	}

	deployTargets := make(map[attachmentID]struct{})
	failedDeploy := make(map[attachmentID]struct{})
	retryDeploy := make(map[attachmentID]struct{})
	if mutationErr != nil {
		// Reconciliation can discover controller drift that was not visible in
		// prior state. Keep any newly touched deployment scope in the skipped set.
		progress.request(attachmentProgressLabels("deploy", updateDeployTargets(config, state, configured, prior, desiredAttachments, potentialDefinitionChanges, touchedAttachments))...)
	}
	if mutationErr != nil && !mutationStarted {
		return nil, mutationErr
	}
	if mutationErr == nil {
		actualDefinitionChanges := make(map[string]struct{}, len(adds)+len(updates)+len(removeNames))
		for _, names := range [][]string{adds, updates, removeNames} {
			for _, name := range names {
				actualDefinitionChanges[name] = struct{}{}
			}
		}
		deployTargets = updateDeployTargets(config, state, configured, prior, desiredAttachments, actualDefinitionChanges, touchedAttachments)
		verifyTargets := make(map[attachmentID]struct{})
		for id, intent := range retainedDeployRetry {
			current := reconcileEvidence[id]
			if _, needsDeploy := deployTargets[id]; !needsDeploy && intent.switchSyncOnly && current.stillDeployed &&
				current.vni != nil && intent.vni != nil && *current.vni == *intent.vni {
				verifyTargets[id] = struct{}{}
				continue
			}
			deployTargets[id] = struct{}{}
		}
		deployLabels := attachmentProgressLabels("deploy", deployTargets)
		progress.unrequest(potentialDeployLabels...)
		progress.request(deployLabels...)
		deployed := r.runVRFAttachmentDeployment(ctx, fabricName, deployTargets, verifyTargets, false)
		failedDeploy = deployed.failed
		retryDeploy = deployed.retryDeploy
		progress.accept(attachmentProgressLabels("deploy", deployed.accepted)...)
		progress.fail(attachmentProgressLabels("deploy", failedDeploy)...)
		verifyTargets = deployed.retrySync
		err := errors.Join(deployed.deployErr, deployed.syncErr)
		if err != nil {
			mutationErr = err
			deployFailed = true
			if deployRetryOut != nil {
				*deployRetryOut = make(deployRetryPairs, len(retryDeploy)+len(verifyTargets))
				added := stringSet(adds...)
				for id := range verifyTargets {
					var priorVNI *int64
					if _, addedDefinition := added[id.VRFName]; !addedDefinition {
						priorVNI = retainedDeployRetry[id].vni
						if priorVNI == nil {
							priorVNI = attachmentPreflight[id.VRFName].vni
						}
					}
					(*deployRetryOut)[id] = reconcileEvidence[id].switchSyncRetry(priorVNI)
				}
				for id := range retryDeploy {
					(*deployRetryOut)[id] = deployRetryIntent{vni: retainedDeployRetry[id].vni}
				}
			}
		} else if deployRetryOut != nil {
			*deployRetryOut = make(deployRetryPairs)
		}
	}
	if mutationErr != nil {
		if !rollbackNeeded || len(rollbackResult.Survivors) != 0 {
			mutationErr = progress.wrap(ctx, mutationErr)
		}
		refreshed, err := refreshFailedUpdate(mutationErr)
		if deployFailed && refreshed != nil {
			err = errors.Join(err, retainPlannedDeployControls(ctx, refreshed, plan))
		}
		return refreshed, err
	}
	recovery := vrfDefinitionRecovery{confirmedCreates: confirmedCreates, confirmedAliases: confirmedAliases, retryCreateReads: true}
	refreshed, refreshErr := refreshVRFModelWithAliases(ctx, r, plan, slices.Sorted(maps.Keys(configured)), attachmentIDs, priorConcealed, concealedOut, nil, nil, recovery, &credentialRefresh, nil, vrfType)
	refreshed, refreshErr = credentialSafeRecovery(refreshed, refreshErr)
	if refreshErr == nil {
		refreshErr = retainAttachmentSwitchIDs(ctx, attachmentIDs, configured)
	}
	return refreshed, refreshErr
}

func (r *vrfsResource) deleteVRFs(ctx context.Context, state VrfsModel, attachmentIDs attachmentSwitchIDs, priorConcealed map[string]struct{}, confirmedCreates confirmedVRFCreates, concealedOut *map[string]struct{}) (*VrfsModel, []vrfCaseVariant, error) {
	values, err := terraformVRFValues(ctx, state)
	if err != nil {
		return nil, nil, err
	}
	names := vrfNamesWithConfirmedCreates(values, confirmedCreates)
	if len(names) == 0 {
		return nil, nil, nil
	}
	fabricName := state.FabricName.ValueString()
	_, vrfType, err := r.readVRFFabric(ctx, fabricName)
	if err != nil {
		return nil, nil, err
	}
	caseVariants := make([]vrfCaseVariant, 0)
	existing := make([]string, 0, len(names))
	existingValues := make(map[string]VrfsValue, len(names))
	recovery := vrfDefinitionRecovery{confirmedCreates: confirmedCreates, confirmedAliases: attachmentIDs}
	for _, name := range names {
		_, found, err := r.readVRFDefinitionForRecovery(ctx, fabricName, name, vrfType, recovery)
		if err != nil {
			var caseVariant *vrfCaseVariantError
			if errors.As(err, &caseVariant) {
				caseVariants = append(caseVariants, caseVariant.variant)
				continue
			}
			return nil, caseVariants, err
		}
		if found {
			existing = append(existing, name)
			if value, saved := values[name]; saved {
				existingValues[name] = value
			}
		}
	}
	if len(existing) == 0 {
		return nil, caseVariants, nil
	}
	priorAttachments, err := r.resolveAttachmentSelectors(ctx, fabricName, existingValues, attachmentIDs, true)
	if err != nil {
		return nil, caseVariants, err
	}
	knownExplicitAttachments := make(map[attachmentID]struct{}, len(priorAttachments))
	for id := range priorAttachments {
		knownExplicitAttachments[id] = struct{}{}
	}
	for id := range confirmedCreateAttachmentAliases(attachmentIDs, confirmedCreates) {
		knownExplicitAttachments[id] = struct{}{}
	}

	mutationStarted := false
	attachments := make(map[attachmentID]struct{})
	detachedAttachments := make(map[attachmentID]struct{})
	observedDetachedAttachments := make(map[attachmentID]struct{})
	progress := newVRFMutationProgress()
	preflightErr := func() error {
		managedAttachments, err := r.queryManagedAttachments(ctx, fabricName, vrfType, existing, knownExplicitAttachments, confirmedCreates, nil)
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
		progress.request(definitionProgressLabels("remove", existing)...)
		progress.request(attachmentProgressLabels("detach", attachments)...)
		cleanupCandidates := make(map[attachmentID]struct{}, len(attachments)+len(detachedAttachments))
		maps.Copy(cleanupCandidates, attachments)
		maps.Copy(cleanupCandidates, detachedAttachments)
		progress.request(attachmentProgressLabels("cleanup", cleanupCandidates)...)
		if len(attachments) != 0 {
			mutationStarted = true
			accepted, observed, err := r.detachVRFAttachments(ctx, fabricName, attachments)
			progress.accept(attachmentProgressLabels("detach", accepted)...)
			if err != nil {
				progress.failUnaccepted(attachmentProgressLabels("detach", attachments))
			}
			maps.Copy(detachedAttachments, accepted)
			maps.Copy(observedDetachedAttachments, observed)
			return err
		}
		return nil
	}()
	refreshSurvivors := func(pending map[attachmentID]struct{}) (*VrfsModel, error) {
		names := vrfNamesWithConfirmedCreates(values, confirmedCreates)
		return refreshVRFModelWithAliases(ctx, r, state, names, attachmentIDs, priorConcealed, concealedOut, nil, pending, recovery, nil, nil, vrfType)
	}
	if preflightErr != nil {
		var cleanupErr error
		if len(detachedAttachments) != 0 {
			acceptedCleanup, failedCleanup, err := r.deployVRFCleanup(ctx, fabricName, detachedAttachments)
			cleanupErr = err
			progress.accept(attachmentProgressLabels("cleanup", acceptedCleanup)...)
			progress.fail(attachmentProgressLabels("cleanup", failedCleanup)...)
		}
		if !mutationStarted {
			return nil, caseVariants, errors.Join(preflightErr, cleanupErr)
		}
		pendingRefresh := mergeAttachmentIDSets(detachedAttachments, observedDetachedAttachments)
		survivors, refreshErr := refreshSurvivors(pendingRefresh)
		return survivors, caseVariants, errors.Join(progress.wrap(ctx, errors.Join(preflightErr, cleanupErr)), refreshErr)
	}
	if len(detachedAttachments) != 0 {
		mutationStarted = true
		acceptedCleanup, failedCleanup, err := r.deployVRFCleanup(ctx, fabricName, detachedAttachments)
		progress.accept(attachmentProgressLabels("cleanup", acceptedCleanup)...)
		progress.fail(attachmentProgressLabels("cleanup", failedCleanup)...)
		if err != nil {
			pendingRefresh := mergeAttachmentIDSets(detachedAttachments, observedDetachedAttachments)
			survivors, refreshErr := refreshSurvivors(pendingRefresh)
			return survivors, caseVariants, errors.Join(progress.wrap(ctx, err), refreshErr)
		}
	}
	if len(existing) == 0 {
		return nil, caseVariants, nil
	}
	removeSummary, confirmedAbsent, mutationErr := r.removeVRFDefinitions(ctx, fabricName, existing)
	for _, name := range confirmedAbsent {
		delete(confirmedCreates, name)
	}
	progress.accept(definitionProgressLabels("remove", removeSummary.Accepted)...)
	if mutationErr == nil {
		return nil, caseVariants, nil
	}
	progress.failUnaccepted(definitionProgressLabels("remove", existing))
	survivors, refreshErr := refreshSurvivors(nil)
	return survivors, caseVariants, errors.Join(progress.wrap(ctx, mutationErr), refreshErr)
}

func (r *vrfsResource) importVRFs(ctx context.Context, id string, attachmentIDs attachmentSwitchIDs, concealedOut *map[string]struct{}) (*VrfsModel, error) {
	fabricName, names, err := parseVRFsImportID(id)
	if err != nil {
		return nil, err
	}
	base, err := importSkeleton(ctx, fabricName, names)
	if err != nil {
		return nil, err
	}
	refreshed, err := refreshVRFModel(ctx, r, *base, names, attachmentIDs, nil, concealedOut, nil, "")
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

func (r *vrfsResource) readVRFDefinition(ctx context.Context, fabricName, name, vrfType string) (NDFCVrfsValue, bool, error) {
	var value NDFCVrfsValue
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).
		Definition(name)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := client.Get(opts.Mods(nil)...)
	err = ndapi.ClassifyRequestError(http.MethodGet, client.GetUrl(), response, err)
	if errors.Is(err, ndapi.ErrNotFound) {
		return value, false, nil
	}
	if err != nil {
		return value, false, fmt.Errorf("VRF %q read failed: %w", name, err)
	}
	if err := json.Unmarshal(response, &value); err != nil {
		return value, false, fmt.Errorf("VRF %q response was malformed", name)
	}
	if err := validateVRFResponseIdentity(response, fabricName, name, vrfType); err != nil {
		return value, false, err
	}
	var status struct {
		VRFStatus string `json:"vrfStatus"`
	}
	if err := json.Unmarshal(response, &status); err != nil {
		return value, false, fmt.Errorf("VRF %q response field vrfStatus was malformed", name)
	}
	if !knownVRFStatus(status.VRFStatus) {
		return value, false, fmt.Errorf("VRF %q returned unsupported vrfStatus %q", name, status.VRFStatus)
	}
	value.VrfStatus = status.VRFStatus
	if err := validateDefinitionWireFields(response); err != nil {
		return value, false, err
	}
	canonicalizeDefinition(&value)
	return value, true, nil
}

func (r *vrfsResource) readVRFDefinitionForRecovery(ctx context.Context, fabricName, name, vrfType string, recovery vrfDefinitionRecovery) (NDFCVrfsValue, bool, error) {
	value, found, err := r.readVRFDefinition(ctx, fabricName, name, vrfType)
	expected, tracked := recovery.confirmedCreates[name]
	if !tracked {
		return value, found, err
	}
	if recovery.retryCreateReads && definitionReadUnavailable(err) {
		value, found, err = r.readVRFDefinition(ctx, fabricName, name, vrfType)
	}
	if err != nil {
		var caseVariant *vrfCaseVariantError
		if errors.As(err, &caseVariant) {
			delete(recovery.confirmedCreates, name)
		}
		return value, false, err
	}
	if !found {
		delete(recovery.confirmedCreates, name)
		return value, false, nil
	}
	if err := verifyConfirmedVRFID(name, expected, value.VrfId); err != nil {
		return value, false, err
	}
	if expected == nil && value.VrfId != nil {
		recovery.confirmedCreates[name] = value.VrfId
	}
	return value, true, nil
}

func verifyConfirmedVRFID(name string, expected, observed *int64) error {
	if expected != nil && (observed == nil || *expected != *observed) {
		return fmt.Errorf("VRF %q readback VNI did not match its confirmed create identity", name)
	}
	return nil
}

func verifyVRFUpdateVNI(name string, expected, observed *int64) error {
	if expected != nil && (observed == nil || *expected != *observed) {
		return fmt.Errorf("VRF %q readback VNI did not match its update identity", name)
	}
	return nil
}

func validateVRFResponseIdentity(response []byte, fabricName, name, vrfType string) error {
	var identity vrfResponseIdentity
	if err := json.Unmarshal(response, &identity); err != nil {
		return fmt.Errorf("VRF %q response identity was malformed", name)
	}
	if identity.FabricName != fabricName || identity.VRFType != vrfType {
		return fmt.Errorf("VRF %q response identity did not match the request", name)
	}
	if identity.VRFName == name {
		return nil
	}
	if strings.EqualFold(identity.VRFName, name) {
		return &vrfCaseVariantError{variant: vrfCaseVariant{Requested: name, Returned: identity.VRFName}}
	}
	return fmt.Errorf("VRF %q response identity did not match the request", name)
}

func classifyPostRemoveResponse(response []byte, fabricName, name string) (caseVariant bool, err error) {
	var identity vrfResponseIdentity
	if err := json.Unmarshal(response, &identity); err != nil {
		return false, fmt.Errorf("VRF %q post-remove response identity was malformed", name)
	}
	if identity.FabricName != fabricName {
		return false, fmt.Errorf("VRF %q post-remove response identity did not match the request", name)
	}
	if identity.VRFName == name {
		return false, nil
	}
	if strings.EqualFold(identity.VRFName, name) {
		return true, nil
	}
	return false, fmt.Errorf("VRF %q post-remove response identity did not match the request", name)
}

func (r *vrfsResource) createVRFDefinitions(ctx context.Context, fabricName string, definitions []map[string]any) (vrfOperationSummary, error) {
	var summary vrfOperationSummary
	if len(definitions) == 0 {
		return summary, nil
	}
	tflog.Info(ctx, "Creating VRF definitions", map[string]any{
		"fabric_name": fabricName,
		"count":       len(definitions),
	})
	requested := make([]string, 0, len(definitions))
	for _, definition := range definitions {
		name, _ := definition["vrfName"].(string)
		requested = append(requested, name)
	}
	payload, err := json.Marshal(map[string]any{"vrfs": definitions})
	if err != nil {
		return summary, fmt.Errorf("VRF create payload could not be encoded")
	}
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Definitions()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := client.Post(payload, &opts)
	response := []byte(result.Raw)
	err = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), response, err)
	if err != nil {
		if vrfCollectionRequestRejected(err) {
			// The whole collection was rejected. A requested name could
			// belong to another actor by the time recovery reads it.
			summary.Failed = requested
		}
		return summary, fmt.Errorf("VRF create request failed: %w", err)
	}
	summary, err = validateVRFOperationResults(requested, response)
	if err != nil {
		return summary, fmt.Errorf("VRF create response was malformed")
	}
	for _, definition := range definitions {
		fabricData, _ := definition["fabricData"].(map[string]any)
		if password, _ := fabricData["bgpPassword"].(string); password != "" {
			// ND can include request data in an error message.
			summary.FailedMessages = nil
			break
		}
	}
	return summary, summary.err("create")
}

func vrfCollectionRequestRejected(err error) bool {
	var requestErr *ndapi.RequestError
	if !errors.As(err, &requestErr) {
		return false
	}
	switch requestErr.StatusCode {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return true
	default:
		return false
	}
}

func (r *vrfsResource) replaceVRFDefinition(ctx context.Context, fabricName, name string, definition map[string]any) error {
	tflog.Info(ctx, "Updating VRF definition", map[string]any{
		"fabric_name": fabricName,
		"vrf_name":    name,
	})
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

// removeVRFDefinitions returns acknowledgement and verified absence separately.
// Rollback uses only verified absence to decide which names can leave recovery.
func (r *vrfsResource) removeVRFDefinitions(ctx context.Context, fabricName string, names []string) (summary vrfOperationSummary, confirmedAbsent []string, err error) {
	sort.Strings(names)
	tflog.Info(ctx, "Removing VRF definitions", map[string]any{
		"fabric_name": fabricName,
		"count":       len(names),
	})
	payload, err := json.Marshal(map[string]any{"vrfNames": names})
	if err != nil {
		return summary, nil, fmt.Errorf("VRF remove payload could not be encoded")
	}
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Remove()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, err := client.Post(payload, &opts)
	response := []byte(result.Raw)
	err = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), response, err)
	if err != nil {
		return summary, nil, fmt.Errorf("VRF remove request failed: %w", err)
	}
	summary, err = validateVRFOperationResults(names, response)
	if err != nil {
		return summary, nil, fmt.Errorf("VRF remove response was malformed")
	}
	acceptedResults := slices.Clone(summary.Accepted)
	var verificationErrors []error
	remainingFailed := make([]string, 0, len(summary.Failed))
	for _, name := range summary.Failed {
		if summary.FailedMessages[name] != vrfAlreadyMissingMessage {
			remainingFailed = append(remainingFailed, name)
			continue
		}
		client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).
			Definition(name)
		response, err := client.Get(opts.Mods(nil)...)
		err = ndapi.ClassifyRequestError(http.MethodGet, client.GetUrl(), response, err)
		if errors.Is(err, ndapi.ErrNotFound) {
			summary.Accepted = append(summary.Accepted, name)
			confirmedAbsent = append(confirmedAbsent, name)
			continue
		}
		if err != nil {
			verificationErrors = append(verificationErrors, fmt.Errorf("VRF %q failed-result verification failed: %w", name, err))
			remainingFailed = append(remainingFailed, name)
			continue
		}
		caseVariant, identityErr := classifyPostRemoveResponse(response, fabricName, name)
		if identityErr != nil {
			verificationErrors = append(verificationErrors, identityErr)
		}
		if caseVariant {
			tflog.Warn(ctx, "Ignored case-variant VRF during remove verification", map[string]any{
				"fabric_name": fabricName,
				"vrf_name":    name,
			})
			summary.Accepted = append(summary.Accepted, name)
			confirmedAbsent = append(confirmedAbsent, name)
			continue
		}
		remainingFailed = append(remainingFailed, name)
	}
	summary.Failed = remainingFailed
	resultErr := summary.err("remove")
	for _, name := range acceptedResults {
		client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).
			Definition(name)
		response, err := client.Get(opts.Mods(nil)...)
		err = ndapi.ClassifyRequestError(http.MethodGet, client.GetUrl(), response, err)
		if errors.Is(err, ndapi.ErrNotFound) {
			confirmedAbsent = append(confirmedAbsent, name)
			continue
		}
		if err != nil {
			verificationErrors = append(verificationErrors, fmt.Errorf("VRF %q post-remove check failed: %w", name, err))
			continue
		}
		caseVariant, identityErr := classifyPostRemoveResponse(response, fabricName, name)
		if identityErr != nil {
			verificationErrors = append(verificationErrors, identityErr)
			continue
		}
		if caseVariant {
			tflog.Warn(ctx, "Ignored case-variant VRF during post-remove check", map[string]any{
				"fabric_name": fabricName,
				"vrf_name":    name,
			})
			confirmedAbsent = append(confirmedAbsent, name)
			continue
		}
		verificationErrors = append(verificationErrors, fmt.Errorf("VRF %q still exists after remove", name))
	}
	return summary, confirmedAbsent, errors.Join(resultErr, errors.Join(verificationErrors...))
}

// rollbackCreatedVRFs removes only definitions whose create result explicitly
// reported success in this operation. Failed, missing, duplicate, ambiguous,
// prior-state, and case-variant identities must never enter eligible.
func (r *vrfsResource) rollbackCreatedVRFs(ctx context.Context, fabricName, vrfType string, eligible map[string]struct{}, desired map[attachmentID]resolvedAttachment, identities attachmentSwitchIDs, confirmedCreates confirmedVRFCreates) (vrfCreateRollbackResult, error) {
	result := vrfCreateRollbackResult{
		Aliases:        make(map[attachmentID]resolvedAttachment),
		PendingCleanup: make(map[attachmentID]struct{}),
		BeforeRemove:   make(map[string]NDFCVrfsValue),
	}
	created := slices.Sorted(maps.Keys(eligible))
	if len(created) == 0 {
		return result, nil
	}
	tflog.Warn(ctx, "Rolling back definitions created by the failed VRF operation", map[string]any{
		"fabric_name": fabricName,
		"count":       len(created),
	})

	knownExplicit := make(map[attachmentID]struct{})
	for id := range desired {
		if _, created := eligible[id.VRFName]; created {
			knownExplicit[id] = struct{}{}
		}
	}
	queryOwnedAttachments := func(name string) (map[attachmentID]remoteAttachment, error) {
		attachments, err := r.queryVRFAttachments(ctx, fabricName, name, nil)
		if err != nil {
			return nil, err
		}
		return selectManagedAttachments(attachments, knownExplicit, result.PendingCleanup)
	}

	blocked := make(map[string]struct{})
	attached := make(map[attachmentID]struct{})
	cleanupTargets := make(map[attachmentID]struct{})
	errorsSeen := make([]error, 0)
	markBlocked := func(name string, err error) {
		blocked[name] = struct{}{}
		if err != nil {
			errorsSeen = append(errorsSeen, err)
		}
	}
	recovery := vrfDefinitionRecovery{confirmedCreates: confirmedCreates}
	for _, name := range created {
		_, found, err := r.readVRFDefinitionForRecovery(ctx, fabricName, name, vrfType, recovery)
		if err != nil {
			var caseVariant *vrfCaseVariantError
			if errors.As(err, &caseVariant) {
				result.RolledBack = append(result.RolledBack, name)
				errorsSeen = append(errorsSeen, fmt.Errorf("rollback left foreign case-variant VRF %q untouched while exact VRF %q was absent", caseVariant.variant.Returned, name))
				continue
			}
			markBlocked(name, fmt.Errorf("VRF %q rollback preflight failed: %w", name, err))
			continue
		}
		if !found {
			result.RolledBack = append(result.RolledBack, name)
			continue
		}
		attachments, err := queryOwnedAttachments(name)
		if err != nil {
			markBlocked(name, fmt.Errorf("VRF %q rollback attachment preflight failed: %w", name, err))
			continue
		}
		for id, attachment := range attachments {
			if attachment.Attached {
				attached[id] = struct{}{}
			} else {
				// The ownership filter only returns unfinished detached rows
				// when the pair matches an explicit selector.
				result.PendingCleanup[id] = struct{}{}
				cleanupTargets[id] = struct{}{}
			}
		}
	}

	if len(attached) != 0 {
		accepted, observed, err := r.detachVRFAttachments(ctx, fabricName, attached)
		// An accepted detach can prove unfinished cleanup without proving
		// explicit ownership of a peer-bearing or still-attached row.
		for _, id := range sortedAttachmentIDs(accepted) {
			_, inferred := observed[id]
			_, explicit := knownExplicit[id]
			if inferred && !explicit {
				markBlocked(id.VRFName, fmt.Errorf("VRF attachment %s rollback detach was not acknowledged", attachmentLabel(id)))
				continue
			}
			result.PendingCleanup[id] = struct{}{}
			cleanupTargets[id] = struct{}{}
		}
		for id := range observed {
			if _, explicit := knownExplicit[id]; explicit {
				result.PendingCleanup[id] = struct{}{}
			}
		}
		if err != nil {
			errorsSeen = append(errorsSeen, fmt.Errorf("rollback detach failed: %w", err))
			for id := range attached {
				if _, accepted := accepted[id]; !accepted {
					markBlocked(id.VRFName, nil)
				}
			}
		}
	}

	if len(cleanupTargets) != 0 {
		accepted, _, err := r.deployVRFCleanup(ctx, fabricName, cleanupTargets)
		if err != nil {
			errorsSeen = append(errorsSeen, fmt.Errorf("rollback cleanup deployment failed: %w", err))
			for id := range cleanupTargets {
				if _, converged := accepted[id]; !converged {
					markBlocked(id.VRFName, nil)
				}
			}
		}
	}

	removalCandidates := make([]string, 0, len(created))
	alreadyRolledBack := stringSet(result.RolledBack...)
	for _, name := range created {
		if _, alreadyAbsent := alreadyRolledBack[name]; alreadyAbsent {
			continue
		}
		value, found, err := r.readVRFDefinitionForRecovery(ctx, fabricName, name, vrfType, recovery)
		if err != nil {
			var caseVariant *vrfCaseVariantError
			if errors.As(err, &caseVariant) {
				result.RolledBack = append(result.RolledBack, name)
				errorsSeen = append(errorsSeen, fmt.Errorf("rollback left foreign case-variant VRF %q untouched while exact VRF %q was absent", caseVariant.variant.Returned, name))
				continue
			}
			markBlocked(name, fmt.Errorf("VRF %q rollback verification failed: %w", name, err))
			continue
		}
		if !found {
			result.RolledBack = append(result.RolledBack, name)
			continue
		}
		attachments, err := queryOwnedAttachments(name)
		if err != nil {
			markBlocked(name, fmt.Errorf("VRF %q rollback attachment verification failed: %w", name, err))
			continue
		}
		for id := range attachments {
			markBlocked(name, fmt.Errorf("VRF attachment %s was not cleanup-safe during rollback", attachmentLabel(id)))
			if _, explicit := knownExplicit[id]; !explicit {
				continue
			}
			if err := recordAttachmentSwitchID(identities, id.VRFName, id.SwitchID, id.SwitchID); err != nil {
				markBlocked(name, err)
				continue
			}
			result.Aliases[id] = resolvedAttachment{ID: id, Selector: id.SwitchID}
			result.PendingCleanup[id] = struct{}{}
		}
		if _, unsafe := blocked[name]; !unsafe {
			removalCandidates = append(removalCandidates, name)
			// If a later GET is unavailable, retain this exact observation.
			// The complete attachment read has verified cleanup for this VRF.
			result.BeforeRemove[name] = value
		}
	}

	if len(removalCandidates) != 0 {
		_, confirmedAbsent, err := r.removeVRFDefinitions(ctx, fabricName, removalCandidates)
		result.RolledBack = append(result.RolledBack, confirmedAbsent...)
		for _, name := range confirmedAbsent {
			delete(result.BeforeRemove, name)
		}
		if err != nil {
			errorsSeen = append(errorsSeen, fmt.Errorf("rollback definition removal failed: %w", err))
		}
	}

	rolledBack := stringSet(result.RolledBack...)
	for _, name := range created {
		if _, removed := rolledBack[name]; !removed {
			result.Survivors = append(result.Survivors, name)
		}
	}
	result.RolledBack = sortedUniqueStrings(result.RolledBack)
	// The originating mutation error is incomplete without the ownership
	// outcome. Emit the summary even for a complete rollback, where failed and
	// survivors are empty and no partial remote state remains.
	errorsSeen = append(errorsSeen, fmt.Errorf(
		"VRF create rollback summary: created=%v rolled_back=%v failed=%v survivors=%v",
		vrfDiagnosticList(created),
		vrfDiagnosticList(result.RolledBack),
		vrfDiagnosticList(result.Survivors),
		vrfDiagnosticList(result.Survivors),
	))
	return result, errors.Join(errorsSeen...)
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
		err := fmt.Errorf("VRF %s results were incomplete: accepted=%v failed=%v missing=%v duplicate=%v unexpected=%v",
			operation, vrfDiagnosticList(summary.Accepted), vrfDiagnosticList(summary.Failed),
			vrfDiagnosticList(summary.Missing), vrfDiagnosticList(summary.Duplicate), vrfDiagnosticList(summary.Unexpected))
		failedWithMessages := make([]string, 0, len(summary.FailedMessages))
		for _, name := range summary.Failed {
			if summary.FailedMessages[name] != "" {
				failedWithMessages = append(failedWithMessages, name)
			}
		}
		sample, remaining := sampleVRFDiagnosticItems(failedWithMessages)
		for _, name := range sample {
			message := excerptVRFDiagnosticItem(summary.FailedMessages[name], maxVRFDiagnosticMessageBytes, "message")
			err = errors.Join(err, fmt.Errorf("Nexus Dashboard, VRF %q: %s", name, message))
		}
		if remaining != "" {
			err = errors.Join(err, fmt.Errorf("additional controller messages %s", remaining))
		}
		return err
	}
	return nil
}

func terraformAttachmentValues(ctx context.Context, value VrfsValue) (map[string]AttachListValue, error) {
	attachments := make(map[string]AttachListValue)
	if value.AttachList.IsNull() {
		return attachments, nil
	}
	if value.AttachList.IsUnknown() {
		return nil, fmt.Errorf("attachment map is unknown")
	}
	diagnostics := value.AttachList.ElementsAs(ctx, &attachments, false)
	if diagnostics.HasError() {
		return nil, fmt.Errorf("attachment map could not be decoded")
	}
	return attachments, nil
}

// Existing selectors use their private canonical identity so inventory drift
// cannot block refresh or cleanup. SwitchDB is consulted only for selectors
// that this resource has not resolved before.
func (r *vrfsResource) resolveAttachmentSelectors(ctx context.Context, fabricName string, values map[string]VrfsValue, identities attachmentSwitchIDs, trustPriorSerial bool) (map[attachmentID]resolvedAttachment, error) {
	resolved := make(map[attachmentID]resolvedAttachment)
	for _, vrfName := range slices.Sorted(maps.Keys(values)) {
		attachments, err := terraformAttachmentValues(ctx, values[vrfName])
		if err != nil {
			return nil, fmt.Errorf("VRF %q: %w", vrfName, err)
		}
		for _, selector := range slices.Sorted(maps.Keys(attachments)) {
			configured := attachments[selector]
			if configured.IsNull() || configured.IsUnknown() {
				return nil, fmt.Errorf("VRF %q attachment selector %q must have a known object value", vrfName, selector)
			}
			parsed := net.ParseIP(selector)
			if parsed != nil && parsed.To4() == nil {
				return nil, fmt.Errorf("VRF %q attachment selector %q must be a switch serial number or management IPv4 address", vrfName, selector)
			}
			var entryFound bool
			var switchID string
			if bySelector := identities[vrfName]; bySelector != nil && bySelector[selector] != "" {
				switchID = bySelector[selector]
				entryFound = true
			} else if parsed == nil && trustPriorSerial {
				// A serial-number map key is already the canonical controller identity.
				// Trust it only for prior provider state; new desired selectors still
				// require current-fabric validation through SwitchDB.
				switchID = selector
				entryFound = true
			} else {
				// VRF operations verify the standalone VXLAN fabric before
				// resolving selectors, so switchId can supply an omitted serial.
				switchID, entryFound = r.manageClient.SwitchDB.ResolveVXLANSerial(ctx, fabricName, selector, parsed != nil)
			}
			if !entryFound || switchID == "" {
				return nil, fmt.Errorf("VRF %q attachment selector %q does not identify a switch in fabric %q", vrfName, selector, fabricName)
			}
			if err := recordAttachmentSwitchID(identities, vrfName, selector, switchID); err != nil {
				return nil, err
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

func recordAttachmentSwitchID(identities attachmentSwitchIDs, vrfName, selector, switchID string) error {
	if identities == nil {
		return fmt.Errorf("VRF attachment canonical identity store was not initialized")
	}
	if err := validateAttachmentSwitchIdentity(selector, switchID); err != nil {
		return fmt.Errorf("VRF %q attachment selector %q has an invalid canonical switch identity: %w", vrfName, selector, err)
	}
	bySelector := identities[vrfName]
	if bySelector == nil {
		bySelector = make(map[string]string)
		identities[vrfName] = bySelector
	}
	if previous := bySelector[selector]; previous != "" && previous != switchID {
		return fmt.Errorf("VRF %q attachment selector %q has conflicting canonical switch identities", vrfName, selector)
	}
	bySelector[selector] = switchID
	return nil
}

func retainAttachmentSwitchIDs(ctx context.Context, identities attachmentSwitchIDs, values map[string]VrfsValue) error {
	retained := make(attachmentSwitchIDs)
	for _, vrfName := range slices.Sorted(maps.Keys(values)) {
		attachments, err := terraformAttachmentValues(ctx, values[vrfName])
		if err != nil {
			return fmt.Errorf("VRF %q: %w", vrfName, err)
		}
		for _, selector := range slices.Sorted(maps.Keys(attachments)) {
			switchID := ""
			if bySelector := identities[vrfName]; bySelector != nil {
				switchID = bySelector[selector]
			}
			if switchID == "" {
				return fmt.Errorf("VRF %q attachment selector %q has no canonical switch identity", vrfName, selector)
			}
			if retained[vrfName] == nil {
				retained[vrfName] = make(map[string]string)
			}
			retained[vrfName][selector] = switchID
		}
	}
	clear(identities)
	maps.Copy(identities, retained)
	return nil
}

func (r *vrfsResource) queryVRFAttachments(ctx context.Context, fabricName, vrfName string, guard *ndapi.LockGuard) (map[attachmentID]remoteAttachment, error) {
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
		var response []byte
		if guard == nil {
			result, requestErr := request.Post(payload, &opts)
			response, err = []byte(result.Raw), requestErr
		} else {
			result, requestErr := request.PostWithDeployLock(guard, payload, &opts)
			response, err = []byte(result.Raw), requestErr
		}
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
		VRFName      string `json:"vrfName"`
		SwitchID     string `json:"switchId"`
		PeerSwitchID string `json:"peerSwitchId"`
		Attach       *bool  `json:"attach"`
		Status       string `json:"status"`
		ErrorMessage string `json:"errorMessage"`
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
	attachment.PeerSwitchID = identity.PeerSwitchID
	attachment.ErrorMessage = identity.ErrorMessage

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
	var filteredInstanceValues map[string]any
	if field, ok := source["instanceValues"]; ok && !bytes.Equal(bytes.TrimSpace(field), []byte("null")) {
		filtered, paths, err := filterWireObject(field, attachmentInstanceWireKeys(), "instanceValues")
		if err != nil {
			return attachment, fmt.Errorf("VRF %q attachment %q: %w", expectedVRF, identity.SwitchID, err)
		}
		unsupported = append(unsupported, paths...)
		filteredInstanceValues = filtered
	}
	if len(unsupported) != 0 {
		sort.Strings(unsupported)
		return attachment, fmt.Errorf("VRF %q attachment %q contains unsupported remote fields: %s", expectedVRF, identity.SwitchID, strings.Join(unsupported, ", "))
	}
	if !attachment.Attached {
		return attachment, nil
	}

	var value NDFCAttachListValue
	if err := json.Unmarshal(raw, &value); err != nil {
		return attachment, fmt.Errorf("VRF %q attachment %q response was malformed", expectedVRF, identity.SwitchID)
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
	if len(filteredInstanceValues) != 0 {
		base["instanceValues"] = filteredInstanceValues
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

func canonicalizeAttachment(value *NDFCAttachListValue) {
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
	tflog.Info(ctx, "Writing VRF attachments", map[string]any{
		"fabric_name": fabricName,
		"operation":   operation,
		"count":       len(payloads),
	})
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
	controllerFailures := make([]string, 0)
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
				// Preserve only the one controller refusal whose exact shape is known
				// and useful; all other item messages remain suppressed as untrusted.
				if operation == "detach" && matches[0].Status == "failed" && validNetworkDetachRefusal(matches[0].Message, id) {
					controllerFailures = append(controllerFailures, matches[0].Message)
				}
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
	sort.Strings(controllerFailures)
	if len(failed) != 0 || len(unexpected) != 0 || len(missing) != 0 || len(duplicate) != 0 {
		err := fmt.Errorf("%w: VRF attachment %s results were incomplete: accepted=%v failed=%v missing=%v duplicate=%v unexpected=%v",
			errInvalidAttachmentOperationResults, operation, vrfDiagnosticList(acceptedLabels), vrfDiagnosticList(failed),
			vrfDiagnosticList(missing), vrfDiagnosticList(duplicate), vrfDiagnosticList(unexpected))
		sample, remaining := sampleVRFDiagnosticItems(controllerFailures)
		for _, message := range sample {
			err = errors.Join(err, errors.New(message))
		}
		if remaining != "" {
			err = errors.Join(err, fmt.Errorf("additional controller messages %s", remaining))
		}
		return accepted, err
	}
	return accepted, nil
}

func validNetworkDetachRefusal(message string, id attachmentID) bool {
	const suffix = "]. Please detach these networks before proceeding."
	prefix := fmt.Sprintf("Networks associated with VRF %s are still attached to switch [%s/", id.VRFName, id.SwitchID)
	if !strings.HasPrefix(message, prefix) || !strings.HasSuffix(message, suffix) {
		return false
	}
	hostname := strings.TrimSuffix(strings.TrimPrefix(message, prefix), suffix)
	if len(hostname) == 0 || len(hostname) > 253 {
		return false
	}
	for _, char := range hostname {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' ||
			char == '_' || char == '.' || char == '-' {
			continue
		}
		return false
	}
	return true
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

	if desired.Config.FreeformConfig.IsNull() {
		if current.Value.FreeformConfig == "" {
			delete(payload, "extraConfig")
		} else {
			// Send the controller's explicit clear for a removed setting.
			payload["extraConfig"] = ""
		}
	} else {
		setStringValue(payload, "extraConfig", desired.Config.FreeformConfig)
	}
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
	removeOmittedWireFields(instance, map[string]attr.Value{
		"loopbackId":               desired.Config.LoopbackId,
		"loopbackIpv4Address":      desired.Config.LoopbackIpv4,
		"loopbackIpv6Address":      desired.Config.LoopbackIpv6,
		"routeTargetImport":        desired.Config.RouteTargetImport,
		"routeTargetExport":        desired.Config.RouteTargetExport,
		"evpnRouteTargetImport":    desired.Config.RouteTargetImportEvpn,
		"evpnRouteTargetExport":    desired.Config.RouteTargetExportEvpn,
		"enableVrfVpnRouteLeaking": desired.Config.EnableVrfVpnRouteLeaking,
	})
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
	if !config.FreeformConfig.IsUnknown() && config.FreeformConfig.ValueString() != current.Value.FreeformConfig {
		return true, nil
	}
	observed := current.Value.InstanceValues
	if config.LoopbackId.IsNull() && observed.LoopbackId != nil ||
		isKnownInt64(config.LoopbackId) && !equalConfiguredInt64(config.LoopbackId.ValueInt64(), observed.LoopbackId) {
		return true, nil
	}
	if !config.LoopbackIpv4.IsUnknown() && config.LoopbackIpv4.ValueString() != observed.LoopbackIpv4 {
		return true, nil
	}
	if !config.LoopbackIpv6.IsUnknown() && config.LoopbackIpv6.ValueString() != observed.LoopbackIpv6 {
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
	if config.EnableVrfVpnRouteLeaking.IsNull() && observed.EnableVrfVpnRouteLeaking != nil ||
		isKnownBool(config.EnableVrfVpnRouteLeaking) && !equalConfiguredBool(config.EnableVrfVpnRouteLeaking.ValueBool(), observed.EnableVrfVpnRouteLeaking) {
		return true, nil
	}
	return false, nil
}

func configuredStringSetEqual(ctx context.Context, configured basetypes.SetValue, current []string) (bool, error) {
	if configured.IsUnknown() {
		return true, nil
	}
	if configured.IsNull() {
		return current == nil, nil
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

func plannedAttachmentWriteTargets(ctx context.Context, desired, prior map[attachmentID]resolvedAttachment, state *NDFCVrfsModel) (map[attachmentID]struct{}, error) {
	targets := make(map[attachmentID]struct{})
	for _, id := range sortedAttachmentIDs(desired) {
		previous, existed := prior[id]
		definition, definitionExists := state.Vrfs[id.VRFName]
		if !existed || !definitionExists {
			targets[id] = struct{}{}
			continue
		}
		attachment, attachmentExists := definition.AttachList[previous.Selector]
		if !attachmentExists {
			targets[id] = struct{}{}
			continue
		}
		attached := attachment.Attached != nil && *attachment.Attached
		changed, err := attachmentNeedsWrite(ctx, desired[id], remoteAttachment{Attached: attached, Value: attachment}, definition)
		if err != nil {
			return nil, fmt.Errorf("VRF attachment %s: %w", attachmentLabel(id), err)
		}
		if changed {
			targets[id] = struct{}{}
		}
	}
	return targets, nil
}

// Keep evidence from reconciliation's last exact lookup. Preflight can see a
// deployed row that has become pending by the time we decide what to write.
type vrfAttachmentReconcileEvidence struct {
	vni           *int64
	stillDeployed bool
}

func (e vrfAttachmentReconcileEvidence) switchSyncRetry(priorVNI *int64) deployRetryIntent {
	for _, vni := range []*int64{e.vni, priorVNI} {
		if vni != nil && *vni >= 1 && *vni <= 16777214 {
			return deployRetryIntent{vni: vni, switchSyncOnly: true}
		}
	}
	// A deployed attachment without verified identity still needs switch
	// verification, but neither verification nor redeploy is safe on retry.
	return deployRetryIntent{switchSyncOnly: true}
}

func (r *vrfsResource) reconcileDesiredAttachments(
	ctx context.Context, fabricName, vrfType string,
	desired map[attachmentID]resolvedAttachment, knownExplicit, pendingCleanup map[attachmentID]struct{},
	confirmedCreates confirmedVRFCreates, guardedRetryVNIs map[string]*int64,
	evidence map[attachmentID]vrfAttachmentReconcileEvidence,
) (accepted, attempted, converged map[attachmentID]struct{}, writeAttempted bool, err error) {
	if len(desired) == 0 {
		return nil, nil, nil, false, nil
	}
	if knownExplicit == nil {
		// Create starts with only the exact configured pairs.
		knownExplicit = make(map[attachmentID]struct{}, len(desired))
		for id := range desired {
			knownExplicit[id] = struct{}{}
		}
	}
	converged = make(map[attachmentID]struct{})
	byVRF := make(map[string][]attachmentID)
	for _, id := range sortedAttachmentIDs(desired) {
		byVRF[id.VRFName] = append(byVRF[id.VRFName], id)
	}
	payloads := make(map[attachmentID]map[string]any)
	vrfNames := slices.Sorted(maps.Keys(byVRF))
	recovery := vrfDefinitionRecovery{confirmedCreates: confirmedCreates}
	for _, vrfName := range vrfNames {
		definition, found, err := r.readVRFDefinitionForRecovery(ctx, fabricName, vrfName, vrfType, recovery)
		if err != nil {
			return nil, nil, converged, false, err
		}
		if !found {
			return nil, nil, converged, false, fmt.Errorf("VRF %q was absent before attachment reconciliation", vrfName)
		}
		if err := verifyDeployRetryVNI(vrfName, guardedRetryVNIs[vrfName], definition.VrfId); err != nil {
			return nil, nil, converged, false, err
		}
		remote, err := r.queryVRFAttachments(ctx, fabricName, vrfName, nil)
		if err != nil {
			return nil, nil, converged, false, err
		}
		// The earlier preflight cannot classify rows first seen on this query.
		if _, err := selectManagedAttachments(remote, knownExplicit, pendingCleanup); err != nil {
			return nil, nil, converged, false, err
		}
		for _, id := range byVRF[vrfName] {
			current := remote[id]
			changed, err := attachmentNeedsWrite(ctx, desired[id], current, definition)
			if err != nil {
				return nil, nil, converged, false, fmt.Errorf("VRF attachment %s: %w", attachmentLabel(id), err)
			}
			evidence[id] = vrfAttachmentReconcileEvidence{
				vni: definition.VrfId, stillDeployed: !changed && current.Attached && current.Value.AttachState == "deployed",
			}
			if !changed {
				converged[id] = struct{}{}
				continue
			}
			payload, err := buildAttachmentPayload(ctx, desired[id], current, definition)
			if err != nil {
				return nil, nil, converged, false, fmt.Errorf("VRF attachment %s: %w", attachmentLabel(id), err)
			}
			payloads[id] = payload
		}
	}
	attempted = make(map[attachmentID]struct{}, len(payloads))
	for id := range payloads {
		attempted[id] = struct{}{}
	}
	accepted, err = r.writeVRFAttachments(ctx, fabricName, "reconcile", payloads)
	return accepted, attempted, converged, len(payloads) != 0, err
}

type vrfAttachmentPreflight struct {
	vni     *int64
	ipv4TRM bool
	ipv6TRM bool
}

func (r *vrfsResource) queryManagedAttachments(ctx context.Context, fabricName, vrfType string, names []string, knownExplicit map[attachmentID]struct{}, confirmedCreates confirmedVRFCreates, observed map[string]vrfAttachmentPreflight) (map[attachmentID]remoteAttachment, error) {
	managed := make(map[attachmentID]remoteAttachment)
	recovery := vrfDefinitionRecovery{confirmedCreates: confirmedCreates}
	for _, name := range sortedUniqueStrings(names) {
		_, tracked := confirmedCreates[name]
		definition, found, err := r.readVRFDefinitionForRecovery(ctx, fabricName, name, vrfType, recovery)
		if err != nil {
			return nil, err
		}
		if !found {
			if tracked {
				return nil, fmt.Errorf("VRF %q disappeared from Nexus Dashboard during attachment preflight", name)
			}
			continue
		}
		if observed != nil {
			trm := definition.FabricData.TrmData
			observed[name] = vrfAttachmentPreflight{vni: definition.VrfId, ipv4TRM: pointerBool(trm.Trm), ipv6TRM: pointerBool(trm.Ipv6Trm)}
		}
		attachments, err := r.queryVRFAttachments(ctx, fabricName, name, nil)
		if err != nil {
			return nil, err
		}
		selected, err := selectManagedAttachments(attachments, knownExplicit, nil)
		if err != nil {
			return nil, err
		}
		maps.Copy(managed, selected)
	}
	return managed, nil
}

func hasUnfinishedDetach(attachment AttachListValue) bool {
	return isKnownBool(attachment.Attached) && !attachment.Attached.ValueBool() &&
		isKnownString(attachment.AttachState) && attachment.AttachState.ValueString() != "notApplicable"
}

// Peer rows are not public attachment intent. A row matching configured or
// prior state is known explicit even when ND includes response-only peer
// metadata. Pending cleanup can retain an observed detached row without peer
// metadata, but it does not prove explicit attachment ownership.
func selectManagedAttachments(attachments map[attachmentID]remoteAttachment, knownExplicit, pendingCleanup map[attachmentID]struct{}) (map[attachmentID]remoteAttachment, error) {
	managed := make(map[attachmentID]remoteAttachment)
	for _, id := range sortedAttachmentIDs(attachments) {
		attachment := attachments[id]
		_, explicit := knownExplicit[id]
		if attachment.Attached {
			if !explicit && attachment.PeerSwitchID != "" {
				return nil, fmt.Errorf("VRF attachment %s is an unclassified peer row for switch %q; explicit and implicit ownership cannot be distinguished safely", attachmentLabel(id), attachment.PeerSwitchID)
			}
			managed[id] = attachment
			continue
		}
		if attachment.Value.AttachState == "notApplicable" {
			continue
		}
		_, pending := pendingCleanup[id]
		if !explicit && (!pending || attachment.PeerSwitchID != "") {
			return nil, fmt.Errorf("VRF attachment %s is detached with unfinished status %q but is not a known explicit attachment", attachmentLabel(id), attachment.Value.AttachState)
		}
		managed[id] = attachment
	}
	return managed, nil
}

func (r *vrfsResource) detachVRFAttachments(ctx context.Context, fabricName string, ids map[attachmentID]struct{}) (accepted, observedDetached map[attachmentID]struct{}, err error) {
	payloads := make(map[attachmentID]map[string]any, len(ids))
	for _, id := range sortedAttachmentIDs(ids) {
		payloads[id] = map[string]any{
			"vrfName":  id.VRFName,
			"switchId": id.SwitchID,
			"attach":   false,
		}
	}
	accepted, detachErr := r.writeVRFAttachments(ctx, fabricName, "detach", payloads)
	observedDetached = make(map[attachmentID]struct{})
	if detachErr == nil {
		return accepted, observedDetached, nil
	}
	rejected := errors.Is(detachErr, errInvalidAttachmentOperationResults) || vrfCollectionRequestRejected(detachErr)

	// Readback can recover a lost or malformed response. For a terminal
	// rejection or invalid decoded results, retain observations only as state
	// evidence and run cleanup only for explicitly accepted pairs.
	unknownByVRF := make(map[string][]attachmentID)
	for _, id := range sortedAttachmentIDs(ids) {
		if _, known := accepted[id]; !known {
			unknownByVRF[id.VRFName] = append(unknownByVRF[id.VRFName], id)
		}
	}
	vrfNames := slices.Sorted(maps.Keys(unknownByVRF))
	recoveryErrors := make([]error, 0)
	for _, vrfName := range vrfNames {
		attachments, err := r.queryVRFAttachments(ctx, fabricName, vrfName, nil)
		if err != nil {
			recoveryErrors = append(recoveryErrors, fmt.Errorf("VRF %q detach readback failed: %w", vrfName, err))
			continue
		}
		for _, id := range unknownByVRF[vrfName] {
			attachment, found := attachments[id]
			if !found || !attachment.Attached {
				observedDetached[id] = struct{}{}
			}
		}
	}
	if !rejected {
		maps.Copy(accepted, observedDetached)
		if len(accepted) == len(ids) && len(recoveryErrors) == 0 {
			return accepted, observedDetached, nil
		}
	}
	return accepted, observedDetached, errors.Join(detachErr, errors.Join(recoveryErrors...))
}

type vrfAttachmentDeploymentResult struct {
	accepted    map[attachmentID]struct{}
	failed      map[attachmentID]struct{}
	retryDeploy map[attachmentID]struct{}
	retrySync   map[attachmentID]struct{}
	deployErr   error
	syncErr     error
}

func (r *vrfsResource) deployVRFCleanup(ctx context.Context, fabricName string, ids map[attachmentID]struct{}) (accepted, failed map[attachmentID]struct{}, err error) {
	result := r.runVRFAttachmentDeployment(ctx, fabricName, ids, nil, true)
	return result.accepted, result.failed, result.deployErr
}

func (r *vrfsResource) runVRFAttachmentDeployment(ctx context.Context, fabricName string, ids, verifyOnly map[attachmentID]struct{}, cleanup bool) (result vrfAttachmentDeploymentResult) {
	if len(ids) == 0 && len(verifyOnly) == 0 {
		return result
	}
	result.retrySync = verifyOnly
	// Keep the fabric lock through attachment convergence and the final switch
	// sync check so other writes to this fabric wait until verification finishes.
	// Detach cleanup releases the lock after attachment convergence.
	err := deployment.WithAttachmentDeployLock(ctx, fabricName, func(guard *ndapi.LockGuard, converge func([]deployment.AttachmentConvergenceRequest) []error) {
		result.accepted, result.failed, result.retryDeploy, result.deployErr = r.convergeVRFAttachments(fabricName, ids, cleanup, guard, converge)
		if !cleanup {
			result.retrySync = mergeAttachmentIDSets(verifyOnly, result.accepted)
			if result.deployErr == nil {
				result.retrySync, result.syncErr = r.waitForVRFSwitchSync(ctx, fabricName, result.retrySync, guard)
			}
		}
	})
	if err != nil {
		if len(ids) != 0 {
			result.retryDeploy = ids
			result.deployErr = fmt.Errorf("%w: attachment deployment cancelled before admission: %w", deployment.ErrNotAdmitted, err)
		} else {
			result.syncErr = fmt.Errorf("switch sync could not be verified: %w", err)
		}
	}
	return result
}

func (r *vrfsResource) convergeVRFAttachments(fabricName string, ids map[attachmentID]struct{}, cleanup bool, guard *ndapi.LockGuard, converge func([]deployment.AttachmentConvergenceRequest) []error) (accepted, failed, retry map[attachmentID]struct{}, err error) {
	accepted = make(map[attachmentID]struct{})
	failed = make(map[attachmentID]struct{})
	retry = make(map[attachmentID]struct{})
	if len(ids) == 0 {
		return accepted, failed, retry, nil
	}
	byVRF := make(map[string][]string)
	for _, id := range sortedAttachmentIDs(ids) {
		byVRF[id.VRFName] = append(byVRF[id.VRFName], id.SwitchID)
	}
	vrfNames := slices.Sorted(maps.Keys(byVRF))

	groups := make([]map[attachmentID]struct{}, 0, len(vrfNames))
	evidence := make([]*attachmentDeploymentEvidence, 0, len(vrfNames))
	requests := make([]deployment.AttachmentConvergenceRequest, 0, len(vrfNames))
	groupErrors := make([]error, 0)
	// Admitted groups schedule independently. Serialize their requests so
	// observations cannot interrupt a preview/deploy pair, including retries.
	var requestMu sync.Mutex
	for _, vrfName := range vrfNames {
		switchIDs := byVRF[vrfName]
		scope := map[string]any{"vrfNames": []string{vrfName}, "switchIds": switchIDs}
		payload, err := json.Marshal(scope)
		if err != nil {
			groupErrors = append(groupErrors, fmt.Errorf("VRF %q deploy scope could not be encoded", vrfName))
			for _, switchID := range switchIDs {
				id := attachmentID{VRFName: vrfName, SwitchID: switchID}
				failed[id] = struct{}{}
				retry[id] = struct{}{}
			}
			continue
		}
		group := make(map[attachmentID]struct{}, len(switchIDs))
		for _, switchID := range switchIDs {
			group[attachmentID{VRFName: vrfName, SwitchID: switchID}] = struct{}{}
		}
		groupEvidence := &attachmentDeploymentEvidence{unresolved: maps.Clone(group)}
		groups = append(groups, group)
		evidence = append(evidence, groupEvidence)
		requests = append(requests, r.vrfAttachmentConvergenceRequest(fabricName, vrfName, group, payload, cleanup, groupEvidence, guard, &requestMu))
	}
	convergenceErrors := converge(requests)
	for index, convergenceErr := range convergenceErrors {
		if convergenceErr != nil {
			groupErrors = append(groupErrors, convergenceErr)
			// A cancelled group was never admitted, so mutation progress remains
			// not attempted. Private retry state still retains its exact pairs.
			if deployment.AttachmentConvergenceNeedsRetry(convergenceErr) {
				retryGroup := groups[index]
				// After an accepted submit, observation can prove which individual
				// pairs converged. A pre-submit deployed row is not submit evidence.
				if !cleanup && evidence[index].acceptedSubmission && evidence[index].observedAfterAccepted {
					retryGroup = evidence[index].unresolved
					for id := range groups[index] {
						if _, unresolved := retryGroup[id]; !unresolved {
							accepted[id] = struct{}{}
						}
					}
				}
				maps.Copy(retry, retryGroup)
			}
			if deployment.AttachmentConvergenceFailed(convergenceErr) {
				maps.Copy(failed, groups[index])
			}
			continue
		}
		maps.Copy(accepted, groups[index])
	}
	return accepted, failed, retry, errors.Join(groupErrors...)
}

func (r *vrfsResource) vrfAttachmentConvergenceRequest(fabricName, vrfName string, ids map[attachmentID]struct{}, payload []byte, cleanup bool, evidence *attachmentDeploymentEvidence, guard *ndapi.LockGuard, requestMu *sync.Mutex) deployment.AttachmentConvergenceRequest {
	mode := deployment.AttachmentDeploy
	if cleanup {
		mode = deployment.AttachmentCleanup
	}
	return deployment.AttachmentConvergenceRequest{
		GroupLabel:        fmt.Sprintf("VRF %q", vrfName),
		SwitchIDs:         slices.Clone(byAttachmentSwitchIDs(ids)),
		InitialUnresolved: attachmentLabels(ids),
		Mode:              mode,
		Observe: func(operationCtx context.Context) (deployment.AttachmentObservation, error) {
			requestMu.Lock()
			if err := operationCtx.Err(); err != nil {
				requestMu.Unlock()
				return deployment.AttachmentObservation{}, err
			}
			attachments, err := r.queryVRFAttachments(operationCtx, fabricName, vrfName, guard)
			requestMu.Unlock()
			if err != nil {
				return deployment.AttachmentObservation{}, err
			}
			terminal, signature, unresolved, unresolvedIDs, detail := attachmentDeploymentObservation(ids, attachments, cleanup)
			if evidence != nil {
				evidence.unresolved = unresolvedIDs
				evidence.observedAfterAccepted = evidence.observedAfterAccepted || evidence.acceptedSubmission
			}
			return deployment.AttachmentObservation{
				Terminal:   terminal,
				Signature:  signature,
				Unresolved: unresolved,
				Detail:     detail,
			}, nil
		},
		Submit: func(operationCtx context.Context) (deployment.AttachmentSubmitOutcome, error) {
			requestMu.Lock()
			defer requestMu.Unlock()
			if err := operationCtx.Err(); err != nil {
				return deployment.AttachmentSubmitNotSent, err
			}
			outcome, err := r.submitVRFAttachmentDeployment(operationCtx, fabricName, vrfName, payload)
			if evidence != nil && outcome == deployment.AttachmentSubmitAccepted {
				evidence.acceptedSubmission = true
			}
			return outcome, err
		},
	}
}

// Inventory can retain an out-of-sync status until ND reads the pending
// configuration. Refresh the exact affected switches before looking for
// inSync while retaining the workflow's deploy lock.
func (r *vrfsResource) waitForVRFSwitchSync(ctx context.Context, fabricName string, ids map[attachmentID]struct{}, guard *ndapi.LockGuard) (map[attachmentID]struct{}, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	switches := make(map[string]struct{})
	for id := range ids {
		switches[id.SwitchID] = struct{}{}
	}
	serials := slices.Sorted(maps.Keys(switches))
	unresolved := maps.Clone(switches)
	statuses := make(map[string]string, len(switches))
	pendingCounts := make(map[string]int, len(switches))
	fabricPath := url.PathEscape(fabricName)
	err := utils.PollUntil(ctx, 7*time.Second, 2*time.Minute, func(pollCtx context.Context) (bool, error) {
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: pollCtx}
		for _, serial := range serials {
			if _, pending := unresolved[serial]; !pending {
				continue
			}
			pending := api.NewInventoryAPI(r.manageClient.ApiClient, fabricName).
				SetOperation(api.OpGetSwitchPendingConfig).WithFabric(fabricPath).WithSerial(url.PathEscape(serial))
			var configuration struct {
				PendingConfigs []string `json:"pendingConfigs"`
			}
			body, err := pending.GetWithDeployLock(guard, opts.Mods(nil)...)
			if err != nil {
				if deployment.RetryableAttachmentError(pollCtx, ndapi.ClassifyRequestError(http.MethodGet, pending.GetUrl(), body, err)) {
					return false, nil
				}
				return false, fmt.Errorf("pending configuration could not be read for switch %q", serial)
			}
			if err := json.Unmarshal(body, &configuration); err != nil || configuration.PendingConfigs == nil {
				return false, fmt.Errorf("pending configuration response was malformed for switch %q", serial)
			}
			pendingCounts[serial] = len(configuration.PendingConfigs)
		}

		inventory := api.NewInventoryAPI(r.manageClient.ApiClient, fabricName).
			SetOperation(api.OpGetAllSwitches).WithFabric(fabricPath)
		body, err := inventory.GetWithDeployLock(guard, opts.Mods(nil)...)
		if err != nil {
			if deployment.RetryableAttachmentError(pollCtx, ndapi.ClassifyRequestError(http.MethodGet, inventory.GetUrl(), body, err)) {
				return false, nil
			}
			return false, fmt.Errorf("switch inventory could not be read")
		}
		var response struct {
			Switches []struct {
				SerialNumber   string `json:"serialNumber"`
				SwitchID       string `json:"switchId"`
				AdditionalData struct {
					ConfigSyncStatus string `json:"configSyncStatus"`
				} `json:"additionalData"`
			} `json:"switches"`
		}
		if err := json.Unmarshal(body, &response); err != nil || response.Switches == nil {
			return false, fmt.Errorf("switch inventory response was malformed")
		}
		observed := make(map[string]struct{}, len(switches))
		next := maps.Clone(switches)
		clear(statuses)
		for _, row := range response.Switches {
			serial := row.SerialNumber
			if serial == "" {
				serial = row.SwitchID
			}
			if _, selected := switches[serial]; !selected {
				continue
			}
			if _, duplicate := observed[serial]; duplicate {
				return false, fmt.Errorf("switch inventory contained duplicate rows for switch %q", serial)
			}
			observed[serial] = struct{}{}
			switch row.AdditionalData.ConfigSyncStatus {
			case "inSync":
				delete(next, serial)
			case "outOfSync", "pending", "inProgress", "failed", "notApplicable":
				statuses[serial] = row.AdditionalData.ConfigSyncStatus
			default:
				statuses[serial] = "unrecognized"
			}
		}
		unresolved = next
		return len(unresolved) == 0, nil
	})
	if err == nil {
		return nil, nil
	}
	retry := make(map[attachmentID]struct{})
	for id := range ids {
		if _, pending := unresolved[id.SwitchID]; pending {
			retry[id] = struct{}{}
		}
	}
	details := make(vrfDiagnosticList, 0, len(unresolved))
	for _, serial := range slices.Sorted(maps.Keys(unresolved)) {
		status, checked := statuses[serial]
		if !checked {
			status = "unobserved"
		}
		detail := fmt.Sprintf("%q status=%s", serial, status)
		if count, found := pendingCounts[serial]; found {
			detail += fmt.Sprintf(" pending_entries=%d", count)
		}
		details = append(details, detail)
	}
	return retry, fmt.Errorf("switch sync could not be verified for affected switches %v: %w", details, err)
}

func (r *vrfsResource) submitVRFAttachmentDeployment(ctx context.Context, fabricName, vrfName string, payload []byte) (deployment.AttachmentSubmitOutcome, error) {
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Preview()
	result, err := client.DeployPost(payload, &opts)
	err = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), []byte(result.Raw), err)
	if err != nil {
		wrapped := fmt.Errorf("VRF %q attachment preview failed: %w", vrfName, err)
		if deployment.RetryableAttachmentError(ctx, err) {
			return deployment.AttachmentSubmitNotSent, wrapped
		}
		return deployment.AttachmentSubmitRejected, wrapped
	}

	client = api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Deploy()
	result, err = client.DeployPost(payload, &opts)
	err = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), []byte(result.Raw), err)
	if err != nil {
		wrapped := fmt.Errorf("VRF %q attachment deploy failed: %w", vrfName, err)
		if deployment.RetryableAttachmentError(ctx, err) {
			return deployment.AttachmentSubmitAmbiguous, wrapped
		}
		return deployment.AttachmentSubmitRejected, wrapped
	}
	return deployment.AttachmentSubmitAccepted, nil
}

func attachmentDeploymentObservation(ids map[attachmentID]struct{}, attachments map[attachmentID]remoteAttachment, cleanup bool) (bool, string, []string, map[attachmentID]struct{}, string) {
	converged := true
	states := make([]string, 0, len(ids))
	unresolved := make([]string, 0)
	unresolvedIDs := make(map[attachmentID]struct{})
	detail := ""
	for _, id := range sortedAttachmentIDs(ids) {
		attachment, found := attachments[id]
		if !found {
			states = append(states, attachmentLabel(id)+"=absent")
			if !cleanup {
				converged = false
				unresolved = append(unresolved, attachmentLabel(id)+"(absent)")
				unresolvedIDs[id] = struct{}{}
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
			unresolvedIDs[id] = struct{}{}
			if attachment.ErrorMessage != "" {
				// ND error text can include device configuration. Report the
				// controller error without carrying its text into diagnostics.
				detail = "Nexus Dashboard reported an attachment error"
			}
		}
	}
	return converged, strings.Join(states, ";"), unresolved, unresolvedIDs, detail
}

func byAttachmentSwitchIDs(ids map[attachmentID]struct{}) []string {
	switchIDs := make([]string, 0, len(ids))
	for _, id := range sortedAttachmentIDs(ids) {
		switchIDs = append(switchIDs, id.SwitchID)
	}
	return switchIDs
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
	rootEnabled := deployEnabled(config.Deploy)
	for id := range desired {
		if rootEnabled || deployEnabled(values[id.VRFName].Deploy) {
			targets[id] = struct{}{}
		}
	}
	return targets
}

func validateDeployPolicyTransition(config, state VrfsModel, configured, prior map[string]VrfsValue) error {
	if config.Deploy.IsUnknown() || deployEnabled(config.Deploy) {
		// Root deployment covers any previously enabled per-VRF scope.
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
	disabledVRFs := make([]string, 0)
	for name, previous := range prior {
		current, remainsManaged := configured[name]
		if !remainsManaged || current.IsNull() || current.IsUnknown() || !deployEnabled(previous.Deploy) || current.Deploy.IsUnknown() {
			continue
		}
		if !deployEnabled(current.Deploy) {
			disabledVRFs = append(disabledVRFs, name)
		}
	}
	if !rootDisabled && len(disabledVRFs) == 0 {
		return nil
	}
	sort.Strings(disabledVRFs)
	controls := make([]string, 0, 2)
	if rootDisabled {
		controls = append(controls, "`deploy`")
	}
	if len(disabledVRFs) != 0 {
		controls = append(controls, fmt.Sprintf("`deploy` for VRFs [%s]", strings.Join(disabledVRFs, ", ")))
	}
	return fmt.Errorf(
		"%s cannot change from true to false without enabling deployment at the other level. Keep the control true, or remove entries from `attach_list` to detach them",
		strings.Join(controls, " and "),
	)
}

func updateDeployTargets(config, state VrfsModel, configured, prior map[string]VrfsValue, desired map[attachmentID]resolvedAttachment, definitionChanges map[string]struct{}, touched map[attachmentID]struct{}) map[attachmentID]struct{} {
	if deployEnabled(config.Deploy) {
		if !deployEnabled(state.Deploy) || len(definitionChanges) != 0 || len(touched) != 0 {
			return configuredDeployTargets(config, configured, desired)
		}
		return make(map[attachmentID]struct{})
	}
	targets := make(map[attachmentID]struct{})
	touchedVRFs := make(map[string]struct{})
	for id := range touched {
		touchedVRFs[id.VRFName] = struct{}{}
	}
	previousRootDeploy := deployEnabled(state.Deploy)
	for id := range desired {
		name := id.VRFName
		if !deployEnabled(configured[name].Deploy) {
			continue
		}
		_, definitionChanged := definitionChanges[name]
		_, attachmentChanged := touchedVRFs[name]
		previouslyEnabled := previousRootDeploy || deployEnabled(prior[name].Deploy)
		if !previouslyEnabled || definitionChanged || attachmentChanged {
			targets[id] = struct{}{}
		}
	}
	return targets
}

func deployRetryTargets[T any](config VrfsModel, configured map[string]VrfsValue, desired map[attachmentID]resolvedAttachment, stored map[attachmentID]T) map[attachmentID]T {
	targets := make(map[attachmentID]T)
	for id, evidence := range stored {
		value, managed := configured[id.VRFName]
		if !managed || !deployEnabled(config.Deploy) && !deployEnabled(value.Deploy) {
			continue
		}
		if _, desired := desired[id]; desired {
			targets[id] = evidence
		}
	}
	return targets
}

func verifyDeployRetryVNI(name string, expected, observed *int64) error {
	if expected != nil && (observed == nil || *expected != *observed) {
		return fmt.Errorf("VRF %q readback VNI did not match its deployment retry identity", name)
	}
	return nil
}

// Recovery preserves deploy intent only for exact candidate pairs whose
// desired attachment values are confirmed by ND readback.
func retainSkippedAttachmentDeploys(ctx context.Context, refreshed VrfsModel, candidates map[attachmentID]struct{}, desired map[attachmentID]resolvedAttachment, identities attachmentSwitchIDs, retry deployRetryPairs) error {
	observed, err := terraformVRFValues(ctx, refreshed)
	if err != nil {
		return err
	}
	data := refreshed.GetModelData()
	for _, id := range sortedAttachmentIDs(candidates) {
		definition := data.Vrfs[id.VRFName]
		for selector, element := range observed[id.VRFName].AttachList.Elements() {
			if identities[id.VRFName][selector] != id.SwitchID {
				continue
			}
			attachment, ok := element.(AttachListValue)
			if !ok || !attachment.Attached.ValueBool() {
				continue
			}
			// The generated payload model omits these computed readback fields.
			value := definition.AttachList[selector]
			value.Vlan = attachment.Vlan.ValueInt64Pointer()
			changed, err := attachmentNeedsWrite(ctx, desired[id], remoteAttachment{Attached: true, Value: value}, definition)
			if err != nil {
				return fmt.Errorf("VRF attachment %s: %w", attachmentLabel(id), err)
			}
			if !changed {
				if _, alreadyPending := retry[id]; !alreadyPending {
					retry[id] = deployRetryIntent{}
				}
			}
		}
	}
	return nil
}

func retainPlannedDeployControls(ctx context.Context, state *VrfsModel, plan VrfsModel) error {
	planned, err := terraformVRFValues(ctx, plan)
	if err != nil {
		return err
	}
	values, err := terraformVRFValues(ctx, *state)
	if err != nil {
		return err
	}
	state.Deploy = plan.Deploy
	for name, value := range values {
		plannedValue, exists := planned[name]
		if !exists {
			continue
		}
		value.Deploy = plannedValue.Deploy
		values[name] = value
	}
	vrfs, diagnostics := types.MapValueFrom(ctx, VrfsValue{}.Type(ctx), values)
	if diagnostics.HasError() {
		return fmt.Errorf("VRF `deploy` controls could not be retained in retry state")
	}
	state.Vrfs = vrfs
	return nil
}

func deployEnabled(value basetypes.BoolValue) bool {
	return isKnownBool(value) && value.ValueBool()
}

type bgpCredentialPair struct {
	Password     string
	PasswordType string
}

type bgpCredentialRefreshBaselines struct {
	confirmed      map[string]bgpCredentialPair
	unconfirmed    map[string]struct{}
	omittedUpdates map[string]struct{}
}

func (b *bgpCredentialRefreshBaselines) hasOutcomes() bool {
	return b != nil && (len(b.confirmed) != 0 || len(b.unconfirmed) != 0 || len(b.omittedUpdates) != 0)
}

func (b *bgpCredentialRefreshBaselines) confirm(name string, value VrfsValue) {
	pair, ok := completeBGPCredentialPair(value)
	if !ok {
		return
	}
	if b.confirmed == nil {
		b.confirmed = make(map[string]bgpCredentialPair)
	}
	b.confirmed[name] = pair
	delete(b.unconfirmed, name)
}

func (b *bgpCredentialRefreshBaselines) markUnconfirmed(name string, value VrfsValue) {
	if _, ok := completeBGPCredentialPair(value); !ok {
		return
	}
	if b.unconfirmed == nil {
		b.unconfirmed = make(map[string]struct{})
	}
	b.unconfirmed[name] = struct{}{}
}

func recordCreateCredentialOutcomes(refresh *bgpCredentialRefreshBaselines, requested []string, values map[string]VrfsValue, acceptedNames []string, operationErr error) map[string]struct{} {
	accepted := stringSet(acceptedNames...)
	for name := range accepted {
		refresh.confirm(name, values[name])
	}
	if operationErr != nil {
		for _, name := range requested {
			if _, confirmed := accepted[name]; !confirmed {
				refresh.markUnconfirmed(name, values[name])
			}
		}
	}
	return accepted
}

// credentialSafeUpdateFallback changes only credentials on entries already in
// prior state. It never creates an entry from planned data when recovery GETs
// cannot establish the rest of the controller object.
func credentialSafeUpdateFallback(ctx context.Context, state VrfsModel, priorConcealed map[string]struct{}, baselines *bgpCredentialRefreshBaselines, concealedOut *map[string]struct{}) (*VrfsModel, error) {
	if !baselines.hasOutcomes() {
		return nil, nil
	}
	values, err := terraformVRFValues(ctx, state)
	if err != nil {
		return nil, err
	}
	concealed := make(map[string]struct{}, len(priorConcealed)+len(baselines.unconfirmed))
	maps.Copy(concealed, priorConcealed)
	changed := false
	for name, pair := range baselines.confirmed {
		value, exists := values[name]
		if !exists {
			continue
		}
		value.BgpPassword = types.StringValue(pair.Password)
		value.BgpPasswordType = types.StringValue(pair.PasswordType)
		values[name] = value
		delete(concealed, name)
		changed = true
	}
	for name := range baselines.unconfirmed {
		value, exists := values[name]
		if !exists {
			continue
		}
		value.BgpPassword = types.StringNull()
		value.BgpPasswordType = types.StringNull()
		values[name] = value
		concealed[name] = struct{}{}
		changed = true
	}
	for name := range baselines.omittedUpdates {
		value, exists := values[name]
		if !exists || bgpCredentialsOmitted(value) {
			continue
		}
		value.BgpPassword = types.StringNull()
		value.BgpPasswordType = types.StringNull()
		values[name] = value
		changed = true
	}
	if !changed {
		return nil, nil
	}
	vrfs, diagnostics := types.MapValueFrom(ctx, VrfsValue{}.Type(ctx), values)
	if diagnostics.HasError() {
		return nil, fmt.Errorf("credential-safe VRF recovery state could not be encoded")
	}
	state.Vrfs = vrfs
	if concealedOut != nil {
		*concealedOut = concealed
	}
	return &state, nil
}

func refreshVRFModel(ctx context.Context, r *vrfsResource, base VrfsModel, names []string, identities attachmentSwitchIDs, priorConcealed map[string]struct{}, concealedOut *map[string]struct{}, credentialBaselines *bgpCredentialRefreshBaselines, verifiedVRFType string) (*VrfsModel, error) {
	return refreshVRFModelWithAliases(ctx, r, base, names, identities, priorConcealed, concealedOut, nil, nil, vrfDefinitionRecovery{}, credentialBaselines, nil, verifiedVRFType)
}

func refreshVRFModelWithAliases(ctx context.Context, r *vrfsResource, base VrfsModel, names []string, identities attachmentSwitchIDs, priorConcealed map[string]struct{}, concealedOut *map[string]struct{}, newAliases map[attachmentID]resolvedAttachment, pendingCleanup map[attachmentID]struct{}, recovery vrfDefinitionRecovery, credentialBaselines *bgpCredentialRefreshBaselines, caseVariants *[]vrfCaseVariant, verifiedVRFType string) (*VrfsModel, error) {
	concealed := make(map[string]struct{})
	if concealedOut != nil {
		*concealedOut = concealed
	}
	fabricName := base.FabricName.ValueString()
	baseValues, err := terraformVRFValues(ctx, base)
	if err != nil {
		return nil, err
	}
	vrfType := verifiedVRFType
	if vrfType == "" && len(names) != 0 {
		_, vrfType, err = r.readVRFFabric(ctx, fabricName)
		if err != nil {
			return nil, err
		}
	}
	definitions := make(map[string]NDFCVrfsValue, len(names))
	exactBaseValues := make(map[string]VrfsValue, len(names))
	fromRollback := make(map[string]struct{})
	var refreshErrors []error
	for _, name := range names {
		expected, tracked := recovery.confirmedCreates[name]
		value, found, err := r.readVRFDefinitionForRecovery(ctx, fabricName, name, vrfType, recovery)
		if err != nil {
			unavailable := definitionReadUnavailable(err)
			if unavailable && recovery.unavailableDefinitions != nil {
				recovery.unavailableDefinitions[name] = struct{}{}
			}
			var caseVariant *vrfCaseVariantError
			snapshot, hasSnapshot := recovery.beforeRemove[name]
			switch {
			case caseVariants != nil && errors.As(err, &caseVariant):
				*caseVariants = append(*caseVariants, caseVariant.variant)
				continue
			case (hasSnapshot || tracked) && errors.As(err, &caseVariant):
				// A fresh case variant proves the exact rollback identity is absent.
				refreshErrors = append(refreshErrors, err)
				continue
			case hasSnapshot && unavailable:
				if idErr := verifyConfirmedVRFID(name, expected, snapshot.VrfId); idErr != nil {
					return nil, errors.Join(err, idErr)
				}
				definitions[name] = snapshot
				fromRollback[name] = struct{}{}
				refreshErrors = append(refreshErrors, err)
				continue
			case tracked && recovery.retryCreateReads && unavailable:
				// Persist the receipt and the other observed definitions. There
				// is no controller model to save for this newly created name.
				refreshErrors = append(refreshErrors, err)
				continue
			default:
				return nil, err
			}
		}
		if !found {
			continue
		}
		definitions[name] = value
		if configured, exists := baseValues[name]; exists {
			exactBaseValues[name] = configured
		}
	}
	selectors := make(map[attachmentID]string)
	knownExplicit := make(map[attachmentID]struct{})
	resolved, err := r.resolveAttachmentSelectors(ctx, fabricName, exactBaseValues, identities, true)
	if err != nil {
		return nil, err
	}
	for id, attachment := range resolved {
		selectors[id] = attachment.Selector
		knownExplicit[id] = struct{}{}
	}
	for id, attachment := range newAliases {
		if _, tracked := recovery.confirmedCreates[id.VRFName]; tracked {
			continue
		}
		knownExplicit[id] = struct{}{}
		if _, exists := selectors[id]; !exists {
			selectors[id] = attachment.Selector
		}
	}
	for id, attachment := range confirmedCreateAttachmentAliases(recovery.confirmedAliases, recovery.confirmedCreates) {
		knownExplicit[id] = struct{}{}
		if _, exists := selectors[id]; !exists {
			selectors[id] = attachment.Selector
		}
	}
	baseData := base.GetModelData()
	remote := make(map[string]NDFCVrfsValue, len(names))
	for _, name := range names {
		value, found := definitions[name]
		if !found {
			continue
		}
		previous, hadPrevious := baseData.Vrfs[name]
		_, usedRollbackObservation := fromRollback[name]
		credentialPrevious := previous
		hadCredentialPrevious := hadPrevious && !usedRollbackObservation
		uncertainCredential := false
		confirmedCredential := false
		if credentialBaselines != nil {
			if _, omitted := credentialBaselines.omittedUpdates[name]; omitted {
				// The replacement omitted both members. A stale plan or state
				// pair cannot normalize the controller's post-write readback.
				hadCredentialPrevious = false
			}
			if _, uncertain := credentialBaselines.unconfirmed[name]; uncertain &&
				(value.FabricData.BgpPassword == "" || value.FabricData.BgpPasswordType == "") {
				// The write might have succeeded, so neither the attempted pair nor
				// prior state is safe. Persist the resource's concealed marker and let
				// a later complete read or explicit replacement resolve the outcome.
				value.FabricData.BgpPassword = ""
				value.FabricData.BgpPasswordType = ""
				concealed[name] = struct{}{}
				uncertainCredential = true
			}
			if pair, ok := credentialBaselines.confirmed[name]; ok {
				confirmedCredential = true
				if !usedRollbackObservation {
					credentialPrevious.FabricData.BgpPassword = pair.Password
					credentialPrevious.FabricData.BgpPasswordType = pair.PasswordType
					hadCredentialPrevious = true
				}
			}
		}
		if confirmedCredential && value.FabricData.BgpPassword == "" && value.FabricData.BgpPasswordType == "" {
			// The definition exists and the write was accepted, but ND omitted both
			// credential members. Preserve the observed object without publishing or
			// reusing the attempted secret, and keep the ambiguity fail-closed.
			concealed[name] = struct{}{}
			uncertainCredential = true
			refreshErrors = append(refreshErrors, &vrfAcceptedCredentialOmissionError{name: name})
		}
		if !uncertainCredential {
			if err := normalizeBGPCredentials(name, &value, credentialPrevious, hadCredentialPrevious, priorConcealed, concealed, recovery.allowConcealedDrift); err != nil {
				return nil, err
			}
		}
		normalizeTRMReadState(&value)
		if hadPrevious && !usedRollbackObservation {
			value.Deploy = previous.Deploy
		}
		value.AttachList = make(map[string]NDFCAttachListValue)
		if !usedRollbackObservation {
			attachments, err := r.queryVRFAttachments(ctx, fabricName, name, nil)
			if err != nil {
				return nil, err
			}
			managedAttachments, err := selectManagedAttachments(attachments, knownExplicit, pendingCleanup)
			if err != nil {
				return nil, err
			}
			for _, id := range sortedAttachmentIDs(managedAttachments) {
				attachment := managedAttachments[id]
				selector := id.SwitchID
				if previous, ok := selectors[id]; ok {
					selector = previous
				}
				// A read can discover an out-of-band explicit attachment that was
				// not present in prior state. Record its serial in the same refresh
				// that publishes the selector so a second refresh does not need
				// inventory and does not change private state unexpectedly.
				if err := recordAttachmentSwitchID(identities, name, selector, id.SwitchID); err != nil {
					return nil, err
				}
				value.AttachList[selector] = attachment.Value
			}
		}
		remote[name] = value
	}

	model := &VrfsModel{}
	diagnostics := model.SetModelData(&NDFCVrfsModel{
		FabricName: fabricName,
		Deploy:     base.Deploy.ValueBool(),
		Vrfs:       remote,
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
	} else if err := normalizeRefreshedState(ctx, &base, model, remote, fromRollback); err != nil {
		return nil, err
	}
	id, err := buildVRFsID(fabricName, slices.Collect(maps.Keys(remote)))
	if err != nil {
		return nil, err
	}
	model.Id = types.StringValue(id)
	return model, errors.Join(refreshErrors...)
}

func definitionReadUnavailable(err error) bool {
	var requestErr *ndapi.RequestError
	if errors.As(err, &requestErr) {
		switch requestErr.StatusCode {
		case http.StatusRequestTimeout, http.StatusTooManyRequests:
			return true
		default:
			return requestErr.StatusCode >= http.StatusInternalServerError
		}
	}
	var networkErr net.Error
	return errors.As(err, &networkErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func importSkeleton(ctx context.Context, fabricName string, names []string) (*VrfsModel, error) {
	values := make(map[string]NDFCVrfsValue, len(names))
	for _, name := range names {
		values[name] = NDFCVrfsValue{AttachList: make(map[string]NDFCAttachListValue)}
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
	model.Deploy = types.BoolValue(false)
	return model, nil
}

func emptyVRFMap(ctx context.Context) (types.Map, error) {
	value, diagnostics := types.MapValue(VrfsValue{}.Type(ctx), map[string]attr.Value{})
	if diagnostics.HasError() {
		return types.Map{}, fmt.Errorf("empty VRF map could not be constructed")
	}
	return value, nil
}

func normalizeRefreshedState(ctx context.Context, prior *VrfsModel, refreshed *VrfsModel, observed map[string]NDFCVrfsValue, fromRollback map[string]struct{}) error {
	priorValues, err := terraformVRFValues(ctx, *prior)
	if err != nil {
		return err
	}
	refreshedValues, err := terraformVRFValues(ctx, *refreshed)
	if err != nil {
		return err
	}
	emptyRouteTargets := types.SetValueMust(types.StringType, nil)
	restoreObservedEmpty := func(value *basetypes.SetValue, wire []string) {
		// The generated codec maps both omitted slices and explicit [] to null.
		// A non-nil empty slice preserves ND's explicit empty-array readback.
		if wire != nil && len(wire) == 0 {
			*value = emptyRouteTargets
		}
	}
	for name, current := range refreshedValues {
		wire := observed[name]
		restoreObservedEmpty(&current.RouteTargetImportEvpn, wire.CoreData.RouteTargetImportEvpn)
		restoreObservedEmpty(&current.RouteTargetExportEvpn, wire.CoreData.RouteTargetExportEvpn)
		trm := wire.FabricData.TrmData
		if pointerBool(trm.Trm) || pointerBool(trm.Ipv6Trm) {
			restoreObservedEmpty(&current.RouteTargetImportMvpn, trm.RouteTargetImportMvpn)
			restoreObservedEmpty(&current.RouteTargetExportMvpn, trm.RouteTargetExportMvpn)
		}
		previous, hadPrevious := priorValues[name]
		_, observedBeforeRemove := fromRollback[name]
		// An unresolved rollback retains only the controller observation.
		preservePrior := hadPrevious && !observedBeforeRemove
		if preservePrior {
			preserveKnownFalseTRMState(&current, previous)
			if current.RouteTargetImport.IsNull() && knownEmptySet(previous.RouteTargetImport) {
				current.RouteTargetImport = previous.RouteTargetImport
			}
			if current.RouteTargetExport.IsNull() && knownEmptySet(previous.RouteTargetExport) {
				current.RouteTargetExport = previous.RouteTargetExport
			}
		}
		currentAttachments, err := terraformAttachmentValues(ctx, current)
		if err != nil {
			return err
		}
		if len(currentAttachments) == 0 && (!preservePrior || previous.AttachList.IsNull()) {
			refreshedValues[name] = current
			continue
		}
		var previousAttachments map[string]AttachListValue
		if preservePrior {
			previousAttachments, err = terraformAttachmentValues(ctx, previous)
			if err != nil {
				return err
			}
		}
		for selector, attachment := range currentAttachments {
			instance := wire.AttachList[selector].InstanceValues
			restoreObservedEmpty(&attachment.RouteTargetImportEvpn, instance.RouteTargetImportEvpn)
			restoreObservedEmpty(&attachment.RouteTargetExportEvpn, instance.RouteTargetExportEvpn)
			if priorAttachment, ok := previousAttachments[selector]; ok {
				// The codec maps empty wire strings to null. Preserve an explicit
				// empty value from the plan or prior state, including after refresh.
				if attachment.FreeformConfig.IsNull() && knownEmptyString(priorAttachment.FreeformConfig) {
					attachment.FreeformConfig = priorAttachment.FreeformConfig
				}
				if attachment.RouteTargetImport.IsNull() && knownEmptySet(priorAttachment.RouteTargetImport) {
					attachment.RouteTargetImport = priorAttachment.RouteTargetImport
				}
				if attachment.RouteTargetExport.IsNull() && knownEmptySet(priorAttachment.RouteTargetExport) {
					attachment.RouteTargetExport = priorAttachment.RouteTargetExport
				}
			}
			currentAttachments[selector] = attachment
		}
		attachmentMap, diagnostics := types.MapValueFrom(ctx, AttachListValue{}.Type(ctx), currentAttachments)
		if diagnostics.HasError() {
			return fmt.Errorf("normalized VRF attachment state could not be encoded")
		}
		current.AttachList = attachmentMap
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
	// ND can return the inactive external-RP flags as false in no-RP mode.
	// Treat those implied defaults as absent unless Terraform previously owned
	// an explicit false value, which normalizeRefreshedState preserves below.
	if pointerBool(trm.NoRp) && trm.RpExternal != nil && !*trm.RpExternal {
		trm.RpExternal = nil
	}
	if pointerBool(trm.Ipv6NoRp) && trm.Ipv6RpExternal != nil && !*trm.Ipv6RpExternal {
		trm.Ipv6RpExternal = nil
	}
	value.FabricData.TrmData = trm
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

func normalizeBGPCredentials(name string, current *NDFCVrfsValue, previous NDFCVrfsValue, hadPrevious bool, priorConcealed, concealed map[string]struct{}, allowConcealedDrift bool) error {
	if allowConcealedDrift && hadPrevious && previous.FabricData.BgpPassword != "" && previous.FabricData.BgpPasswordType != "" &&
		current.FabricData.BgpPassword == "" && current.FabricData.BgpPasswordType != previous.FabricData.BgpPasswordType {
		// Read drops the old pair when its type changes or disappears. Mark a
		// returned type as concealed. An ordinary both-absent read needs no new
		// marker, and the checks below still preserve any existing marker.
		if current.FabricData.BgpPasswordType != "" {
			concealed[name] = struct{}{}
		}
		current.FabricData.BgpPasswordType = ""
		hadPrevious = false
	}
	newlyConcealed, err := reconcileBGPCredentialRead(name, current, previous, hadPrevious, false)
	if err != nil {
		return err
	}
	if newlyConcealed {
		concealed[name] = struct{}{}
		return nil
	}
	if current.FabricData.BgpPassword == "" && current.FabricData.BgpPasswordType == "" {
		if _, marked := priorConcealed[name]; marked {
			concealed[name] = struct{}{}
		}
	}
	return nil
}

// reconcileBGPCredentialRead applies the same controller-read safety rules to
// refresh and mutation preflight. allowExplicitReplacement is true only when
// raw Terraform configuration supplies both nonempty credential fields.
func reconcileBGPCredentialRead(name string, current *NDFCVrfsValue, previous NDFCVrfsValue, hadPrevious, allowExplicitReplacement bool) (bool, error) {
	password := current.FabricData.BgpPassword
	passwordType := current.FabricData.BgpPasswordType
	previousComplete := hadPrevious && previous.FabricData.BgpPassword != "" && previous.FabricData.BgpPasswordType != ""
	if password != "" && passwordType == "" {
		return false, fmt.Errorf("VRF %q returned a BGP password without its key type", name)
	}
	if password == "" && passwordType != "" {
		if previousComplete {
			if passwordType != previous.FabricData.BgpPasswordType {
				if allowExplicitReplacement {
					return false, nil
				}
				return false, fmt.Errorf("VRF %q BGP password key type changed while Nexus Dashboard concealed the password; configure both `bgp_password` and `bgp_password_type` to reconcile the credential", name)
			}
			current.FabricData.BgpPassword = previous.FabricData.BgpPassword
			return false, nil
		}
		if allowExplicitReplacement {
			return false, nil
		}
		current.FabricData.BgpPassword = ""
		current.FabricData.BgpPasswordType = ""
		return true, nil
	}
	if password == "" && passwordType == "" {
		if previousComplete {
			if allowExplicitReplacement {
				return false, nil
			}
			return false, fmt.Errorf("VRF %q returned neither BGP credential field for an existing credential; Nexus Dashboard concealment is ambiguous with remote credential drift, so configure both `bgp_password` and `bgp_password_type` to reconcile", name)
		}
	}
	return false, nil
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
	if passwordSet && configured.BgpPassword.ValueString() == "" {
		return configured, fmt.Errorf("`bgp_password` must not be empty")
	}
	if typeSet && configured.BgpPasswordType.ValueString() == "" {
		return configured, fmt.Errorf("`bgp_password_type` must not be empty")
	}
	if !passwordSet && hasPrevious && isKnownString(previous.BgpPassword) {
		configured.BgpPassword = previous.BgpPassword
		passwordSet = true
	}
	if !typeSet && hasPrevious && isKnownString(previous.BgpPasswordType) {
		configured.BgpPasswordType = previous.BgpPasswordType
		typeSet = true
	}
	if passwordSet != typeSet {
		return configured, fmt.Errorf("`bgp_password` and `bgp_password_type` must form a complete effective pair")
	}
	return configured, nil
}

func completeBGPCredentialPair(value VrfsValue) (bgpCredentialPair, bool) {
	if !isKnownString(value.BgpPassword) || value.BgpPassword.ValueString() == "" ||
		!isKnownString(value.BgpPasswordType) || value.BgpPasswordType.ValueString() == "" {
		return bgpCredentialPair{}, false
	}
	return bgpCredentialPair{
		Password:     value.BgpPassword.ValueString(),
		PasswordType: value.BgpPasswordType.ValueString(),
	}, true
}

func bgpCredentialsOmitted(value VrfsValue) bool {
	return value.BgpPassword.IsNull() && value.BgpPasswordType.IsNull()
}

func validateDefinitionUpdate(name string, configured VrfsValue, previous NDFCVrfsValue, hadPrevious bool, current NDFCVrfsValue, priorConcealed bool) error {
	if pointerBool(current.FabricData.L3vniWithoutVlan) {
		if isKnownBool(configured.L3vniWithoutVlan) && !configured.L3vniWithoutVlan.ValueBool() {
			if !isKnownInt64(configured.VlanId) {
				return fmt.Errorf("VRF %q: changing `l3vni_without_vlan` from true to false requires an explicit `vlan_id` until allocation-on-transition is verified", name)
			}
		} else if hasExplicitSVIIntent(configured) {
			return fmt.Errorf("VRF %q: set `l3vni_without_vlan=false` to configure VLAN, SVI, MTU, or IPv6 link-local settings on a no-VLAN VRF", name)
		}
	}
	if bgpCredentialsOmitted(configured) && !priorConcealed &&
		current.FabricData.BgpPassword == "" && current.FabricData.BgpPasswordType == "" {
		return nil
	}
	_, explicitPair := completeBGPCredentialPair(configured)
	concealed := current.FabricData.BgpPassword == "" &&
		(current.FabricData.BgpPasswordType != "" || priorConcealed)
	// Apply the credential read guards to a copy. Only raw configuration
	// supplies the password and key type sent by the replacement.
	if _, err := reconcileBGPCredentialRead(name, &current, previous, hadPrevious, explicitPair); err != nil {
		return err
	}
	if !explicitPair && concealed {
		return fmt.Errorf("VRF %q has a concealed BGP credential that cannot be preserved from fresh controller state; configure both `bgp_password` and `bgp_password_type` before changing its definition", name)
	}
	if _, err := effectiveBGPCredentials(configured, VrfsValue{}, false); err != nil {
		return fmt.Errorf("VRF %q: %w", name, err)
	}
	return nil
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
	for name, desired := range configured {
		previous, ok := prior[name]
		if !ok {
			adds = append(adds, name)
			continue
		}
		planned := planData.Vrfs[name]
		current := stateData.Vrfs[name]
		preserveOmittedVRFDefinitionStrings(desired, &planned, current)
		// Omitted optional+computed credentials are unknown during an update so
		// fresh ND readback can replace stale state. Keep them out of the generated
		// comparison and detect only explicit Terraform credential changes below.
		planned.FabricData.BgpPassword = ""
		current.FabricData.BgpPassword = ""
		planned.FabricData.BgpPasswordType = ""
		current.FabricData.BgpPasswordType = ""
		credentialChanged := explicitlyConfiguredBGPCredentialChanged(desired, previous)
		controlChanged := false
		action := planned.CreatePlan(current, &controlChanged)
		if action == commontypes.RequiresUpdate ||
			credentialChanged || omittedDefinitionFieldChanged(desired, previous) ||
			configuredDefinitionRouteTargetsChanged(desired, previous) {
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

// The generated numeric and boolean comparator retains prior values when the
// plan has nil. For optional-only fields, a configured null removes the value.
func omittedDefinitionFieldChanged(configured, previous VrfsValue) bool {
	omitted := func(configured, previous attr.Value) bool {
		return configured.IsNull() && !previous.IsNull() && !previous.IsUnknown()
	}
	return omitted(configured.RouteDistinguisherId, previous.RouteDistinguisherId) ||
		omitted(configured.Mtu, previous.Mtu) ||
		omitted(configured.LoopbackRoutingTag, previous.LoopbackRoutingTag) ||
		omitted(configured.MaxBgpPaths, previous.MaxBgpPaths) ||
		omitted(configured.MaxIbgpPaths, previous.MaxIbgpPaths) ||
		omitted(configured.Ipv6LinkLocal, previous.Ipv6LinkLocal) ||
		omitted(configured.DisableRtAuto, previous.DisableRtAuto) ||
		omitted(configured.RpLoopbackId, previous.RpLoopbackId) ||
		omitted(configured.MvpnInterAs, previous.MvpnInterAs)
}

// The generated model represents both omitted and explicitly empty strings
// as "". Preserve omitted fields only in the comparison used to select PUTs.
func preserveOmittedVRFDefinitionStrings(config VrfsValue, planned *NDFCVrfsValue, current NDFCVrfsValue) {
	preserve := func(configured types.String, planned *string, current string) {
		if !isKnownString(configured) {
			*planned = current
		}
	}
	plannedTRM, currentTRM := &planned.FabricData.TrmData, current.FabricData.TrmData
	preserve(config.RpAddress, &plannedTRM.RpAddress, currentTRM.RpAddress)
	preserve(config.UnderlayMulticastAddress, &plannedTRM.UnderlayMulticastAddress, currentTRM.UnderlayMulticastAddress)
	preserve(config.Ipv6RpAddress, &plannedTRM.Ipv6RpAddress, currentTRM.Ipv6RpAddress)
	preserve(config.Ipv6OverlayMulticastGroup, &plannedTRM.Ipv6OverlayMulticastGroup, currentTRM.Ipv6OverlayMulticastGroup)
}

func explicitlyConfiguredBGPCredentialChanged(configured, prior VrfsValue) bool {
	passwordChanged := isKnownString(configured.BgpPassword) && !configured.BgpPassword.Equal(prior.BgpPassword)
	passwordTypeChanged := isKnownString(configured.BgpPasswordType) && !configured.BgpPasswordType.Equal(prior.BgpPasswordType)
	return passwordChanged || passwordTypeChanged
}

func hasExplicitSVIIntent(value VrfsValue) bool {
	return isKnownInt64(value.VlanId) || isKnownString(value.VlanName) || isKnownString(value.InterfaceDescription) ||
		isKnownInt64(value.Mtu) || isKnownBool(value.Ipv6LinkLocal)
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
		if hasExplicitSVIIntent(value) {
			if isKnownBool(value.L3vniWithoutVlan) && value.L3vniWithoutVlan.ValueBool() {
				return nil, fmt.Errorf("VRF %q: `l3vni_without_vlan=true` conflicts with VLAN, SVI, MTU, or IPv6 link-local intent", name)
			}
			if !isKnownBool(value.L3vniWithoutVlan) && fabricDefault != nil && *fabricDefault {
				return nil, fmt.Errorf("VRF %q: fabric default is no-VLAN; set `l3vni_without_vlan=false` to configure VLAN, SVI, MTU, or IPv6 link-local settings", name)
			}
		}
		request, err := buildDefinitionPayload(ctx, fabricName, name, vrfType, value)
		if err != nil {
			return nil, fmt.Errorf("VRF %q: %w", name, err)
		}
		definitions = append(definitions, request)
	}
	return definitions, nil
}

func buildDefinitionPayload(ctx context.Context, fabricName, name, vrfType string, value VrfsValue) (map[string]any, error) {
	request := map[string]any{
		"fabricName": fabricName,
		"vrfName":    name,
		"vrfType":    vrfType,
	}
	if err := overlayDefinitionConfig(ctx, request, value); err != nil {
		return nil, err
	}
	if err := normalizeAndValidateTRM(request, value); err != nil {
		return nil, err
	}
	return pruneDefinition(request), nil
}

func configuredDefinitionRouteTargetsChanged(configured, previous VrfsValue) bool {
	changed := func(configured, observed basetypes.SetValue) bool {
		// A configured target can be unknown until the apply resolves it.
		if configured.IsUnknown() {
			return false
		}
		if configured.IsNull() {
			return !observed.IsNull() && !observed.IsUnknown()
		}
		targets := configured.Elements()
		if len(targets) == 0 && len(observed.Elements()) == 0 {
			// Clearing an already absent or empty target set needs no PUT.
			return false
		}
		for _, target := range targets {
			if target.IsUnknown() {
				return false
			}
		}
		// Readback canonicalizes the observed values and set equality ignores order.
		return !configured.Equal(observed)
	}
	return changed(configured.RouteTargetImport, previous.RouteTargetImport) ||
		changed(configured.RouteTargetExport, previous.RouteTargetExport) ||
		changed(configured.RouteTargetImportEvpn, previous.RouteTargetImportEvpn) ||
		changed(configured.RouteTargetExportEvpn, previous.RouteTargetExportEvpn) ||
		changed(configured.RouteTargetImportMvpn, previous.RouteTargetImportMvpn) ||
		changed(configured.RouteTargetExportMvpn, previous.RouteTargetExportMvpn)
}

// Optional-only fields use null to omit the key from a controller update.
func removeOmittedWireFields(values map[string]any, fields map[string]attr.Value) {
	for key, value := range fields {
		if value.IsNull() {
			delete(values, key)
		}
	}
}

func validateMVPNRouteTargetIntent(configured VrfsValue, trmEnabled bool) error {
	if !trmEnabled && (!configured.RouteTargetImportMvpn.IsNull() && !configured.RouteTargetImportMvpn.IsUnknown() ||
		!configured.RouteTargetExportMvpn.IsNull() && !configured.RouteTargetExportMvpn.IsUnknown()) {
		return fmt.Errorf("`route_target_import_mvpn` and `route_target_export_mvpn` must be omitted when neither TRM family is enabled")
	}
	return nil
}

func normalizeAndValidateTRM(request map[string]any, configured VrfsValue) error {
	fabricData, ok := request["fabricData"].(map[string]any)
	if !ok {
		return nil
	}
	passwordSet := wireNonemptyString(fabricData, "bgpPassword")
	passwordTypeSet := wireNonemptyString(fabricData, "bgpPasswordKeyType")
	if passwordSet != passwordTypeSet {
		return fmt.Errorf("`bgp_password` and `bgp_password_type` must form a complete pair")
	}
	trmData, ok := fabricData["trmData"].(map[string]any)
	if !ok {
		return nil
	}
	ipv4Enabled := wireBool(trmData, "ipv4Trm")
	ipv6Enabled := wireBool(trmData, "ipv6Trm")
	if err := validateMVPNRouteTargetIntent(configured, ipv4Enabled || ipv6Enabled); err != nil {
		return err
	}
	if !ipv4Enabled && !ipv6Enabled {
		if trmDependentIntent(trmData) {
			return fmt.Errorf("TRM-dependent RP, group, loopback, MVPN, or inter-AS intent requires `trm=true` or `ipv6_trm=true`")
		}
		delete(fabricData, "trmData")
		return nil
	}
	if !wireNonemptyString(trmData, "l3VniMulticastGroup") {
		return fmt.Errorf("`underlay_multicast_address` is required when either TRM family is enabled")
	}
	if !ipv4Enabled && (wireBool(trmData, "v4RpAbsent") || wireBool(trmData, "v4RpExternal") || wireNonemptyString(trmData, "v4RpAddress") || wireNonemptyString(trmData, "v4MulticastGroup")) {
		return fmt.Errorf("IPv4 RP and overlay multicast intent requires `trm=true`")
	}
	if !ipv6Enabled && (wireBool(trmData, "v6RpAbsent") || wireBool(trmData, "v6RpExternal") || wireNonemptyString(trmData, "v6RpAddress") || wireNonemptyString(trmData, "v6MulticastGroup")) {
		return fmt.Errorf("IPv6 RP and overlay multicast intent requires `ipv6_trm=true`")
	}
	if ipv4Enabled {
		noRP := wireBool(trmData, "v4RpAbsent")
		external := wireBool(trmData, "v4RpExternal")
		if noRP {
			if external || wireNonemptyString(trmData, "v4RpAddress") {
				return fmt.Errorf("`no_rp=true` cannot be combined with `rp_external` or `rp_address`")
			}
		} else {
			if !wireNonemptyString(trmData, "v4RpAddress") {
				return fmt.Errorf("`rp_address` is required for IPv4 TRM unless `no_rp=true`")
			}
			if !external && !wireNumberPresent(trmData, "loopbackNumber") {
				return fmt.Errorf("`rp_loopback_id` is required for internal IPv4 TRM")
			}
		}
	}
	if ipv6Enabled {
		noRP := wireBool(trmData, "v6RpAbsent")
		external := wireBool(trmData, "v6RpExternal")
		if noRP {
			if external || wireNonemptyString(trmData, "v6RpAddress") {
				return fmt.Errorf("`ipv6_no_rp=true` cannot be combined with `ipv6_rp_external` or `ipv6_rp_address`")
			}
		} else {
			if !wireNonemptyString(trmData, "v6RpAddress") {
				return fmt.Errorf("`ipv6_rp_address` is required for IPv6 TRM unless `ipv6_no_rp=true`")
			}
			if !external && !wireNumberPresent(trmData, "loopbackNumber") {
				return fmt.Errorf("`rp_loopback_id` is required for internal IPv6 TRM")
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

func validateDefinitionWireFields(body []byte) error {
	var source map[string]json.RawMessage
	if err := json.Unmarshal(body, &source); err != nil {
		return fmt.Errorf("definition response was malformed")
	}
	unsupported := make([]string, 0)
	for key, raw := range source {
		switch key {
		case "fabricName", "vrfName", "vrfType", "vrfId", "vlanId", "vrfStatus":
			// The typed response validates known scalars and read-only status.
		case "coreData":
			_, paths, err := filterWireObject(raw, coreDataWireKeys(), "coreData")
			if err != nil {
				return err
			}
			unsupported = append(unsupported, paths...)
		case "fabricData":
			_, paths, err := filterFabricData(raw)
			if err != nil {
				return err
			}
			unsupported = append(unsupported, paths...)
		default:
			unsupported = append(unsupported, key)
		}
	}
	if len(unsupported) != 0 {
		sort.Strings(unsupported)
		return fmt.Errorf("definition contains unsupported remote fields: %s", strings.Join(unsupported, ", "))
	}
	return nil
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
			decoded, err := decodeJSONValue(value)
			trmOnBgw, ok := decoded.(bool)
			if err != nil || !ok {
				return nil, nil, fmt.Errorf("fabricData.trmData.trmOnBgw was malformed")
			}
			// Manage emits false for ordinary standalone VRFs even when the field
			// was never configured. It is border-gateway multisite intent, so keep
			// it out of Terraform and out of full-object PUTs. A remote true value
			// is writable excluded state and must block mutation rather than being
			// silently cleared or opaque-forwarded.
			if trmOnBgw {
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

func validateVRFsConfig(ctx context.Context, config VrfsModel, allowUnknown bool, diagnostics *diag.Diagnostics) {
	if config.Vrfs.IsNull() || config.Vrfs.IsUnknown() {
		return
	}
	values, err := terraformVRFValues(ctx, config)
	if err != nil {
		diagnostics.AddError("Invalid VRF Configuration", err.Error())
		return
	}
	if first, second, duplicate := caseInsensitiveVRFDuplicate(slices.Sorted(maps.Keys(values))); duplicate {
		diagnostics.AddAttributeError(
			path.Root("vrfs"),
			"VRF Names Differ Only By Case",
			fmt.Sprintf("VRF names must be unique without regard to letter case; %q and %q identify the same Nexus Dashboard VRF.", first, second),
		)
	}
	rootDeploy := isKnownBool(config.Deploy) && config.Deploy.ValueBool()
	conflictingVRFs := make([]string, 0)
	for name, value := range values {
		if rootDeploy && !value.IsNull() && !value.IsUnknown() && deployEnabled(value.Deploy) {
			conflictingVRFs = append(conflictingVRFs, name)
		}
	}
	sort.Strings(conflictingVRFs)
	if len(conflictingVRFs) != 0 {
		diagnostics.AddAttributeError(path.Root("deploy"), "Conflicting VRF Deploy Scopes", "root `deploy=true` cannot be combined with per-VRF `deploy=true`.")
		for _, name := range conflictingVRFs {
			diagnostics.AddAttributeError(path.Root("vrfs").AtMapKey(name).AtName("deploy"), "Conflicting VRF Deploy Scopes", "per-VRF `deploy=true` cannot be combined with root `deploy=true`.")
		}
	}
	for name, value := range values {
		basePath := path.Root("vrfs").AtMapKey(name)
		if value.IsNull() || value.IsUnknown() {
			if value.IsNull() || !allowUnknown {
				diagnostics.AddAttributeError(basePath, "Invalid VRF Configuration", "VRF values must be known objects.")
			}
			continue
		}
		if isKnownBool(value.L3vniWithoutVlan) && value.L3vniWithoutVlan.ValueBool() && hasExplicitSVIIntent(value) {
			diagnostics.AddAttributeError(basePath.AtName("l3vni_without_vlan"), "Invalid No-VLAN Configuration", "`l3vni_without_vlan=true` cannot be combined with `vlan_id`, `vlan_name`, `interface_description`, `mtu`, or `ipv6_link_local`.")
		}
		if allowUnknown && value.AttachList.IsUnknown() {
			continue
		}
		attachments, err := terraformAttachmentValues(ctx, value)
		if err != nil {
			diagnostics.AddAttributeError(basePath.AtName("attach_list"), "Invalid VRF Attachment Configuration", err.Error())
			continue
		}
		for selector, attachment := range attachments {
			attachmentPath := basePath.AtName("attach_list").AtMapKey(selector)
			if attachment.IsNull() || !allowUnknown && attachment.IsUnknown() {
				diagnostics.AddAttributeError(attachmentPath, "Invalid VRF Attachment Configuration", "Attachment values must be known objects.")
				continue
			}
		}
	}
}

// Terraform can leave expression-backed configuration unknown during schema
// validation and resolve it only when Create or Update begins. Re-run the
// validators from the generated schema against those resolved values so YAML
// remains the single source of truth and no invalid value reaches ND.
func validateResolvedVRFsSchema(ctx context.Context, config tfsdk.Config, model VrfsModel, diagnostics *diag.Diagnostics) {
	definition := VrfsResourceSchema(ctx)
	validateResolvedVRFsAttribute(ctx, config, definition.Attributes["fabric_name"], model.FabricName, path.Root("fabric_name"), diagnostics)
	validateResolvedVRFsAttribute(ctx, config, definition.Attributes["vrfs"], model.Vrfs, path.Root("vrfs"), diagnostics)
}

func validateResolvedVRFsAttribute(ctx context.Context, config tfsdk.Config, definition resourceschema.Attribute, value attr.Value, attributePath path.Path, diagnostics *diag.Diagnostics) {
	switch typed := definition.(type) {
	case resourceschema.StringAttribute:
		configured, ok := value.(basetypes.StringValue)
		if !ok {
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved VRF Configuration", fmt.Sprintf("Expected a string value, got %T.", value))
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
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved VRF Configuration", fmt.Sprintf("Expected an integer value, got %T.", value))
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
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved VRF Configuration", fmt.Sprintf("Expected a boolean value, got %T.", value))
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
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved VRF Configuration", fmt.Sprintf("Expected a set value, got %T.", value))
			return
		}
		for _, schemaValidator := range typed.Validators {
			response := &validator.SetResponse{}
			schemaValidator.ValidateSet(ctx, validator.SetRequest{
				Path: attributePath, PathExpression: attributePath.Expression(), Config: config, ConfigValue: configured,
			}, response)
			diagnostics.Append(response.Diagnostics...)
		}
	case resourceschema.MapNestedAttribute:
		configured, ok := value.(basetypes.MapValue)
		if !ok {
			diagnostics.AddAttributeError(attributePath, "Invalid Resolved VRF Configuration", fmt.Sprintf("Expected a map value, got %T.", value))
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
			element := configured.Elements()[key]
			object, ok := element.(basetypes.ObjectValuable)
			if !ok {
				diagnostics.AddAttributeError(attributePath.AtMapKey(key), "Invalid Resolved VRF Configuration", fmt.Sprintf("Expected an object value, got %T.", element))
				continue
			}
			objectValue, objectDiagnostics := object.ToObjectValue(ctx)
			diagnostics.Append(objectDiagnostics...)
			if objectDiagnostics.HasError() || objectValue.IsNull() || objectValue.IsUnknown() {
				continue
			}
			attributes := objectValue.Attributes()
			for _, name := range slices.Sorted(maps.Keys(typed.NestedObject.Attributes)) {
				nestedValue, exists := attributes[name]
				if !exists {
					continue
				}
				validateResolvedVRFsAttribute(ctx, config, typed.NestedObject.Attributes[name], nestedValue, attributePath.AtMapKey(key).AtName(name), diagnostics)
			}
		}
	}
}

type hostStringValidator struct {
	family    int
	multicast bool
}

var _ validator.String = hostStringValidator{}

func ipv4HostValidator() validator.String {
	return hostStringValidator{family: 4}
}

func ipv4MulticastHostValidator() validator.String {
	return hostStringValidator{family: 4, multicast: true}
}

func ipv6HostValidator() validator.String {
	return hostStringValidator{family: 6}
}

func (v hostStringValidator) Description(_ context.Context) string {
	if v.multicast {
		return "value must be an IPv4 multicast host address without a prefix"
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
	for _, name := range names {
		if err := validateIdentityComponent("VRF name", name, maxVRFNameCharacters); err != nil {
			return err
		}
	}
	if first, second, duplicate := caseInsensitiveVRFDuplicate(names); duplicate {
		return fmt.Errorf("VRF names must be unique without regard to letter case; %q and %q identify the same Nexus Dashboard VRF", first, second)
	}
	return nil
}

func caseInsensitiveVRFDuplicate(names []string) (string, string, bool) {
	firstByFold := make(map[string]int, len(names))
	first, second := len(names), 0
	for index, name := range names {
		key := strings.Map(func(r rune) rune {
			// SimpleFold advances around EqualFold's orbit, wrapping to its minimum.
			next := unicode.SimpleFold(r)
			for next > r {
				r, next = next, unicode.SimpleFold(next)
			}
			return next
		}, name)
		previous, exists := firstByFold[key]
		if !exists {
			firstByFold[key] = index
		} else if previous < first {
			// Match the previous pair order: earliest first index, then earliest second.
			first, second = previous, index
		}
	}
	if first < len(names) {
		return names[first], names[second], true
	}
	return "", "", false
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
		return "", nil, fmt.Errorf("invalid VRF import JSON: expected an object with `fabric_name` and `vrfs`")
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
			return "", nil, fmt.Errorf("invalid VRF import JSON: duplicate field `%s`", field)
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
			return "", nil, fmt.Errorf("invalid VRF import JSON field `%s`: %w", field, err)
		}
	}
	if fabricName == nil || names == nil {
		return "", nil, fmt.Errorf("invalid VRF import JSON: `fabric_name` and `vrfs` are required")
	}
	return *fabricName, names, nil
}

func decodeBracketedVRFsImportID(id string) (string, []string, error) {
	separator := strings.Index(id, "/[")
	if separator <= 0 || !strings.HasSuffix(id, "]") {
		return "", nil, fmt.Errorf("invalid VRF import ID: expected <fabric>/[<vrf-name>,...] or JSON with `fabric_name` and `vrfs`")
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
