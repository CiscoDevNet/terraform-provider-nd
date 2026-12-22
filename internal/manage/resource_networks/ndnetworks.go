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
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/deployment"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type networkDeployOnlyFailure struct{ cause error }

func (e *networkDeployOnlyFailure) Error() string { return e.cause.Error() }
func (e *networkDeployOnlyFailure) Unwrap() error { return e.cause }

func (r *networksResource) createNetworks(ctx context.Context, plan, config NetworksModel, retryOut *networkDeployRetryRecord, selectorRecord *networkSelectorIdentityRecord) (*NetworksModel, error) {
	fabricName := config.FabricName.ValueString()
	fabric, err := r.readNetworkFabric(ctx, fabricName)
	if err != nil {
		return nil, err
	}
	readConservative := func(state NetworksModel) (*NetworksModel, bool, error) {
		return r.readNetworksConservative(ctx, fabric, state, *selectorRecord)
	}
	values, err := terraformNetworkValues(ctx, plan)
	if err != nil {
		return nil, err
	}
	configuredValues, err := terraformNetworkValues(ctx, config)
	if err != nil {
		return nil, err
	}
	names := slices.Sorted(maps.Keys(values))
	if len(names) == 0 {
		model, err := networksModelValue(ctx, fabricName, plan.Deploy, map[string]NetworksValue{})
		return &model, err
	}
	pairs, err := r.resolveNetworkAttachments(ctx, fabricName, values, false)
	if err != nil {
		return nil, err
	}
	*selectorRecord = selectorIdentityRecordForPairs(*selectorRecord, pairs)
	retryOut.Pairs = nil
	recordUnattemptedNetworkDeploys(retryOut, plan, values, pairs)
	warningState := make(map[string]networkVRFWarningState)
	if err := r.validateNetworkVRFPrerequisites(ctx, fabricName, plan, values, pairs, warningState); err != nil {
		return nil, err
	}
	if err := r.validateNetworkPortPolicies(ctx, fabricName, pairs); err != nil {
		return nil, err
	}
	for _, name := range names {
		remote, _, found, err := r.readNetworkDefinition(ctx, fabricName, name)
		if err != nil {
			return nil, err
		}
		if found {
			if remote.NetworkName != name {
				return nil, fmt.Errorf("Network %q conflicts with existing case-variant Network %q", name, remote.NetworkName)
			}
			return nil, fmt.Errorf("Network %q already exists in fabric %q; import it before managing it", name, fabricName)
		}
	}
	candidateNames := make(map[string]struct{}, len(names))
	for _, name := range names {
		candidateNames[name] = struct{}{}
	}
	if err := r.validateNetworkIdentityConflicts(ctx, fabricName, values, candidateNames, pairs, nil, nil); err != nil {
		return nil, err
	}
	targetsForWarnings := make(map[string][]networkAttachmentIdentity)
	for _, pair := range pairs {
		if deploySelected(plan, pair.NetworkName, values[pair.NetworkName]) {
			targetsForWarnings[pair.NetworkName] = append(targetsForWarnings[pair.NetworkName], pair)
		}
	}
	warningState = r.collectNetworkVRFWarningStateWithSeed(ctx, fabricName, warningState, targetsForWarnings)
	definitions := make([]map[string]any, 0, len(names))
	for _, name := range names {
		configured, ok := configuredValues[name]
		if !ok {
			return nil, fmt.Errorf("Network %q is missing from resolved configuration", name)
		}
		definition, err := networkDefinitionFromValue(ctx, fabricName, fabric.Management.Type, name, configured)
		if err != nil {
			return nil, err
		}
		definitions = append(definitions, definition)
	}
	createBody, err := json.Marshal(map[string]any{"networks": definitions})
	if err != nil {
		return nil, fmt.Errorf("Network definitions could not be encoded")
	}
	client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName).Definitions()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, requestErr := client.Post(createBody, &opts)
	response := []byte(result.Raw)
	requestErr = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), response, requestErr)
	if requestErr != nil {
		if networkCollectionRequestRejected(requestErr) {
			// A terminal collection rejection is authoritative for this request.
			// Do not parse a response body or read/adopt names that were rejected.
			retryOut.Pairs = nil
			return nil, fmt.Errorf("Network definition create failed: %w", requestErr)
		}
		collection := collectNetworkResults(response, names, nil)
		logNetworkBulkResultWarning(ctx, "definition_create", collection)
		recordNetworkOperationStat(ctx, "created", len(collection.Successes))
		survivors, reconcileErr := r.reconcileBulkCreateFailure(ctx, fabricName, names, collection, warningState, *selectorRecord)
		reconcileErr, warningMessages := unwrapNetworkWarnings(reconcileErr)
		if len(survivors) == 0 && reconcileErr == nil {
			retryOut.Pairs = nil
			*selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
			return nil, withNetworkWarnings(warningMessages, fmt.Errorf("Network definition create failed and confirmed creations were rolled back: %w", requestErr))
		}
		recordUnattemptedNetworkDeploys(retryOut, plan, values, pairs)
		refreshed, _, refreshErr := readConservative(networkModelForSurvivors(ctx, fabricName, plan.Deploy, values, survivors))
		return refreshed, withNetworkWarnings(warningMessages, errors.Join(fmt.Errorf("Network definition create failed: %w", requestErr), reconcileErr, refreshErr))
	}
	collection := collectNetworkResults(response, names, nil)
	created := collection.Successes
	recordNetworkOperationStat(ctx, "created", len(created))
	if createErr := collection.Error(); createErr != nil {
		logNetworkBulkResultWarning(ctx, "definition_create", collection)
		recordUnattemptedNetworkDeploys(retryOut, plan, values, pairs)
		survivors, reconcileErr := r.reconcileBulkCreateFailure(ctx, fabricName, names, collection, warningState, *selectorRecord)
		reconcileErr, warningMessages := unwrapNetworkWarnings(reconcileErr)
		if len(survivors) == 0 && reconcileErr == nil {
			retryOut.Pairs = nil
			*selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
			return nil, withNetworkWarnings(warningMessages, fmt.Errorf("Network definition create had incomplete results and confirmed creations were rolled back: %w", createErr))
		}
		refreshed, _, refreshErr := readConservative(networkModelForSurvivors(ctx, fabricName, plan.Deploy, values, survivors))
		return refreshed, withNetworkWarnings(warningMessages, errors.Join(fmt.Errorf("Network definition create had incomplete results: %w", createErr), reconcileErr, refreshErr))
	}
	definitionsByName := make(map[string]networkDefinitionResponse, len(names))
	definitionSurvivors := make(map[string]bool)
	var definitionReadErrors []error
	for _, name := range names {
		remote, _, found, err := r.readNetworkDefinition(ctx, fabricName, name)
		if err != nil {
			definitionSurvivors[name] = true
			definitionReadErrors = append(definitionReadErrors, fmt.Errorf("Network %q exact definition read failed: %w", name, err))
			continue
		}
		if !found || remote.NetworkName != name {
			definitionReadErrors = append(definitionReadErrors, fmt.Errorf("created Network %q could not be read back with its exact identity", name))
			continue
		}
		definitionSurvivors[name] = true
		definitionsByName[name] = remote
	}
	if len(definitionReadErrors) > 0 {
		recordUnattemptedNetworkDeploys(retryOut, plan, values, pairs)
		refreshed, _, refreshErr := readConservative(networkModelForSurvivors(ctx, fabricName, plan.Deploy, values, definitionSurvivors))
		return refreshed, errors.Join(errors.Join(definitionReadErrors...), refreshErr)
	}
	attachmentPayloads := make([]map[string]any, 0, len(pairs))
	for _, key := range slices.Sorted(maps.Keys(pairs)) {
		pair := pairs[key]
		value := pair.Value
		var vlan *int64
		if id := definitionsByName[pair.NetworkName].VlanId; id != nil {
			vlan = id
		}
		payload, err := networkAttachmentPayload(ctx, pair.NetworkName, pair.SwitchID, vlan, value, true)
		if err != nil {
			recordUnattemptedNetworkDeploys(retryOut, plan, values, pairs)
			refreshed, _, refreshErr := readConservative(plan)
			return refreshed, errors.Join(err, refreshErr)
		}
		attachmentPayloads = append(attachmentPayloads, payload)
	}
	if len(attachmentPayloads) > 0 {
		body, err := json.Marshal(map[string]any{"attachments": attachmentPayloads})
		if err != nil {
			recordUnattemptedNetworkDeploys(retryOut, plan, values, pairs)
			refreshed, _, refreshErr := readConservative(plan)
			return refreshed, errors.Join(fmt.Errorf("Network attachment request could not be encoded"), refreshErr)
		}
		attachAPI := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName).Attachments()
		expected := make(map[string]struct{}, len(pairs))
		for _, pair := range pairs {
			expected[networkPairKey(pair.NetworkName, pair.SwitchID)] = struct{}{}
		}
		recordNetworkOperationStat(ctx, "pairs", len(pairs))
		result, requestErr := attachAPI.Post(body, &opts)
		response := []byte(result.Raw)
		requestErr = ndapi.ClassifyRequestError(http.MethodPost, attachAPI.PostUrl(), response, requestErr)
		if requestErr != nil {
			collection := collectNetworkResults(response, nil, expected)
			logNetworkBulkResultWarning(ctx, "attachment_create", collection)
			recordNetworkAttachmentResultStats(ctx, collection, attachmentPayloads, pairs)
			failedWrite := networkResultCollection{Successes: created}
			survivors, rollbackErr := r.reconcileBulkCreateFailure(ctx, fabricName, names, failedWrite, warningState, *selectorRecord)
			rollbackErr, warningMessages := unwrapNetworkWarnings(rollbackErr)
			if len(survivors) == 0 && rollbackErr == nil {
				retryOut.Pairs = nil
				*selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
				return nil, withNetworkWarnings(warningMessages, fmt.Errorf("Network attachment write failed and created Networks were rolled back: %w", requestErr))
			}
			recordUnattemptedNetworkDeploys(retryOut, plan, values, pairs)
			refreshed, _, refreshErr := readConservative(networkModelForSurvivors(ctx, fabricName, plan.Deploy, values, survivors))
			return refreshed, withNetworkWarnings(warningMessages, errors.Join(fmt.Errorf("Network attachment write failed: %w", requestErr), rollbackErr, refreshErr))
		}
		if _, err := decodeNetworkResults(response, nil, expected); err != nil {
			collection := collectNetworkResults(response, nil, expected)
			logNetworkBulkResultWarning(ctx, "attachment_create", collection)
			recordNetworkAttachmentResultStats(ctx, collection, attachmentPayloads, pairs)
			failedWrite := networkResultCollection{Successes: created}
			survivors, rollbackErr := r.reconcileBulkCreateFailure(ctx, fabricName, names, failedWrite, warningState, *selectorRecord)
			rollbackErr, warningMessages := unwrapNetworkWarnings(rollbackErr)
			if len(survivors) == 0 && rollbackErr == nil {
				retryOut.Pairs = nil
				*selectorRecord = networkSelectorIdentityRecord{Version: networkSelectorVersion}
				return nil, withNetworkWarnings(warningMessages, fmt.Errorf("Network attachment write results were incomplete and created Networks were rolled back: %w", err))
			}
			recordUnattemptedNetworkDeploys(retryOut, plan, values, pairs)
			refreshed, _, refreshErr := readConservative(networkModelForSurvivors(ctx, fabricName, plan.Deploy, values, survivors))
			return refreshed, withNetworkWarnings(warningMessages, errors.Join(fmt.Errorf("Network attachment write results were incomplete: %w", err), rollbackErr, refreshErr))
		}
		recordNetworkAttachmentResultStats(ctx, collectNetworkResults(response, nil, expected), attachmentPayloads, pairs)
	}
	targets := make(map[string][]networkAttachmentIdentity)
	for _, pair := range pairs {
		if deploySelected(plan, pair.NetworkName, values[pair.NetworkName]) {
			targets[pair.NetworkName] = append(targets[pair.NetworkName], pair)
		}
	}
	if len(targets) > 0 {
		allocations := make(map[string]int64, len(targets))
		for name := range targets {
			if id := definitionsByName[name].NetworkId; id != nil {
				allocations[name] = *id
			}
		}
		deployErrors, incomplete, warnings := r.runNetworkDeployGroups(ctx, fabricName, targets, false, warningState, allocations, nil)
		retryOut.Pairs = incomplete
		refreshed, _, refreshErr := readConservative(plan)
		if deployErr := errors.Join(deployErrors...); deployErr != nil {
			if refreshErr != nil {
				return refreshed, withNetworkWarnings(warnings, errors.Join(deployErr, refreshErr))
			}
			return refreshed, withNetworkWarnings(warnings, &networkDeployOnlyFailure{cause: deployErr})
		}
		return refreshed, withNetworkWarnings(warnings, refreshErr)
	}
	retryOut.Pairs = nil
	refreshed, _, err := readConservative(plan)
	return refreshed, err
}

func networkCollectionRequestRejected(err error) bool {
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

func removeNetworkDeployRetries(record *networkDeployRetryRecord, names []string) {
	if record == nil || len(record.Pairs) == 0 || len(names) == 0 {
		return
	}
	rejected := make(map[string]struct{}, len(names))
	for _, name := range names {
		rejected[name] = struct{}{}
	}
	retained := record.Pairs[:0]
	for _, pair := range record.Pairs {
		if _, wasRejected := rejected[pair.NetworkName]; !wasRejected {
			retained = append(retained, pair)
		}
	}
	record.Pairs = retained
	*record = normalizeNetworkDeployRetryRecord(*record)
}

func deploySelected(root NetworksModel, name string, value NetworksValue) bool {
	return deployEnabled(root.Deploy) || deployEnabled(value.Deploy)
}

func recordUnattemptedNetworkDeploys(record *networkDeployRetryRecord, root NetworksModel, values map[string]NetworksValue, pairs map[string]networkAttachmentIdentity) {
	for _, pair := range pairs {
		if deploySelected(root, pair.NetworkName, values[pair.NetworkName]) {
			record.Pairs = append(record.Pairs, networkDeployRetryPair{NetworkName: pair.NetworkName, SwitchID: pair.SwitchID, Selector: pair.Selector})
		}
	}
	record.Pairs = normalizeNetworkDeployRetryRecord(*record).Pairs
}

func confirmedAdditions(confirmed map[string]bool, prior map[string]NetworksValue) map[string]bool {
	additions := make(map[string]bool)
	for name, success := range confirmed {
		if success {
			if _, existed := prior[name]; !existed {
				additions[name] = true
			}
		}
	}
	return additions
}

func additionsOnlyResultCollection(collection networkResultCollection, prior map[string]NetworksValue) networkResultCollection {
	filtered := networkResultCollection{
		Successes:  confirmedAdditions(collection.Successes, prior),
		Failures:   make(map[string]string),
		Duplicates: make(map[string]bool),
		Issues:     append([]string(nil), collection.Issues...),
	}
	for name, message := range collection.Failures {
		if _, existed := prior[name]; !existed {
			filtered.Failures[name] = message
		}
	}
	for name := range collection.Duplicates {
		if _, existed := prior[name]; !existed {
			filtered.Duplicates[name] = true
		}
	}
	for _, name := range collection.Missing {
		if _, existed := prior[name]; !existed {
			filtered.Missing = append(filtered.Missing, name)
		}
	}
	return filtered
}

func recoveryModelForAdditions(ctx context.Context, fabricName string, deploy types.Bool, prior, desired map[string]NetworksValue, survivors map[string]bool) NetworksModel {
	values := maps.Clone(prior)
	for name, survivor := range survivors {
		if survivor {
			values[name] = desired[name]
		}
	}
	model, _ := networksModelValue(ctx, fabricName, deploy, values)
	return model
}

func networkModelForSurvivors(ctx context.Context, fabricName string, deploy types.Bool, desired map[string]NetworksValue, survivors map[string]bool) NetworksModel {
	values := make(map[string]NetworksValue)
	for name, survives := range survivors {
		if survives {
			values[name] = desired[name]
		}
	}
	model, _ := networksModelValue(ctx, fabricName, deploy, values)
	return model
}

func wrapNetworkRollbackError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("Network create rollback failed: %w", err)
}

func (r *networksResource) reconcileBulkCreateFailure(ctx context.Context, fabricName string, requested []string, collection networkResultCollection, warningState map[string]networkVRFWarningState, identities networkSelectorIdentityRecord) (map[string]bool, error) {
	rollbackErr := r.rollbackCreatedNetworks(ctx, fabricName, collection.Successes, warningState, identities)
	rollbackErr, warningMessages := unwrapNetworkWarnings(rollbackErr)
	survivors := make(map[string]bool)
	var verificationErrors []error
	for _, name := range requested {
		if _, failed := collection.Failures[name]; failed {
			// A decoded failure or duplicate row cannot establish ownership. Never
			// adopt that name, even if its exact read is inconclusive.
			continue
		}
		definition, _, found, err := r.readNetworkDefinition(ctx, fabricName, name)
		if err != nil {
			survivors[name] = true
			if collection.Duplicates[name] {
				verificationErrors = append(verificationErrors, fmt.Errorf("Network %q had duplicate create result rows; exact-case survivor retained conservatively", name))
			}
			verificationErrors = append(verificationErrors, fmt.Errorf("Network %q exact survivor read failed: %w", name, err))
			continue
		}
		if found {
			if definition.NetworkName != name {
				verificationErrors = append(verificationErrors, fmt.Errorf("Network %q has foreign case-variant survivor %q", name, definition.NetworkName))
				continue
			}
			survivors[name] = true
		}
	}
	if len(survivors) > 0 {
		verificationErrors = append(verificationErrors, fmt.Errorf("Networks remain after create reconciliation: %v", slices.Sorted(maps.Keys(survivors))))
	}
	if rollbackErr != nil {
		verificationErrors = append(verificationErrors, fmt.Errorf("confirmed Network rollback failed: %w", rollbackErr))
	}
	if len(verificationErrors) > 0 {
		return survivors, withNetworkWarnings(warningMessages, errors.Join(verificationErrors...))
	}
	return survivors, withNetworkWarnings(warningMessages, nil)
}

// rollbackCreatedNetworks removes only exact definitions confirmed successful
// by this apply's bulk create response. A name absent at readback is already
// gone; a case-variant match remains foreign and is never mutated.
func (r *networksResource) rollbackCreatedNetworks(ctx context.Context, fabricName string, confirmed map[string]bool, warningState map[string]networkVRFWarningState, identities networkSelectorIdentityRecord) (returnErr error) {
	removedCount := 0
	var warningMessages []string
	defer func() {
		underlyingErr, nestedWarnings := unwrapNetworkWarnings(returnErr)
		warningMessages = append(warningMessages, nestedWarnings...)
		returnErr = withNetworkWarnings(warningMessages, underlyingErr)
		failed := 0
		if underlyingErr != nil {
			failed = 1
		}
		tflog.Info(networksLogContext(ctx, fabricName), "Network create rollback completed", map[string]any{"attempted_count": len(confirmed), "rolled_back_count": removedCount, "failure_count": failed})
	}()
	names := make([]string, 0, len(confirmed))
	for name, success := range confirmed {
		if success {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	if len(names) == 0 {
		return nil
	}
	var detach []map[string]any
	targets := make(map[string][]networkAttachmentIdentity)
	vrfNames := make(map[string]string)
	eligibleNames := make([]string, 0, len(names))
	var ownershipErrors []error
	for _, name := range names {
		definition, _, found, err := r.readNetworkDefinition(ctx, fabricName, name)
		if err != nil {
			ownershipErrors = append(ownershipErrors, fmt.Errorf("Network %q rollback identity could not be read: %w", name, err))
			continue
		}
		if !found {
			continue
		}
		if definition.NetworkName != name {
			ownershipErrors = append(ownershipErrors, fmt.Errorf("Network %q rollback encountered foreign case-variant Network %q", name, definition.NetworkName))
			continue
		}
		rows, err := r.queryNetworkAttachments(ctx, fabricName, name, nil)
		if err != nil {
			ownershipErrors = append(ownershipErrors, fmt.Errorf("Network %q rollback attachment rows could not be read: %w", name, err))
			continue
		}
		classified := true
		for _, switchID := range slices.Sorted(maps.Keys(rows)) {
			row := rows[switchID]
			if !networkPeerRowClassified(name, row, identities, nil) {
				ownershipErrors = append(ownershipErrors, fmt.Errorf("Network %q rollback has an unclassified peer-bearing attachment row %q/%q; writes for this Network were stopped", name, row.SwitchID, row.PeerSwitchID))
				classified = false
			}
		}
		if !classified {
			continue
		}
		eligibleNames = append(eligibleNames, name)
		vrfNames[name] = definition.VrfName
		for _, switchID := range slices.Sorted(maps.Keys(rows)) {
			row := rows[switchID]
			attached := row.Attached != nil && *row.Attached
			if attached {
				detach = append(detach, networkDetachPayload(name, switchID, row.VLAN))
			}
			if attached || row.Status != "notApplicable" {
				targets[name] = append(targets[name], networkAttachmentIdentity{NetworkName: name, VRFName: vrfNames[name], Selector: switchID, SwitchID: switchID})
			}
		}
	}
	var operationErrors []error
	cleanupAlreadyRun := false
	if len(detach) > 0 {
		expected := make(map[string]networkAttachmentIdentity, len(detach))
		for _, payload := range detach {
			name, switchID := payload["networkName"].(string), payload["switchId"].(string)
			key := networkPairKey(name, switchID)
			expected[key] = networkAttachmentIdentity{NetworkName: name, VRFName: vrfNames[name], Selector: switchID, SwitchID: switchID}
		}
		if err := r.writeNetworkAttachments(ctx, fabricName, detach, expected); err != nil {
			acceptedCleanup := make(map[string][]networkAttachmentIdentity)
			confirmed := make(map[string]bool)
			var confirmationErrors []error
			var writeError *networkAttachmentWriteError
			confirmedAll := false
			if errors.As(err, &writeError) {
				confirmed = maps.Clone(writeError.Results.Successes)
				if len(writeError.AmbiguousPairs) > 0 {
					ambiguousTargets := make(map[string]networkAttachmentIdentity, len(writeError.AmbiguousPairs))
					for key := range writeError.AmbiguousPairs {
						if pair, ok := expected[key]; ok {
							ambiguousTargets[key] = pair
						}
					}
					readConfirmed, readErrors := r.confirmNetworkDetaches(ctx, fabricName, ambiguousTargets)
					maps.Copy(confirmed, readConfirmed)
					confirmationErrors = append(confirmationErrors, readErrors...)
					confirmedAll = !hasExplicitNetworkResultIssues(writeError.Results) && len(confirmed) == len(expected) && len(confirmationErrors) == 0
				}
			}
			for _, pairs := range targets {
				for _, pair := range pairs {
					key := networkPairKey(pair.NetworkName, pair.SwitchID)
					_, wasAttempted := expected[key]
					if !wasAttempted || confirmed[key] {
						acceptedCleanup[pair.NetworkName] = append(acceptedCleanup[pair.NetworkName], pair)
					}
				}
			}
			cleanupAlreadyRun = true
			if len(acceptedCleanup) > 0 {
				failures, _, cleanupWarnings := r.runNetworkDeployGroups(ctx, fabricName, acceptedCleanup, true, warningState, nil, nil)
				warningMessages = append(warningMessages, cleanupWarnings...)
				operationErrors = append(operationErrors, failures...)
			}
			if !confirmedAll {
				operationErrors = append(operationErrors, err)
			}
			operationErrors = append(operationErrors, confirmationErrors...)
		}
	}
	if len(targets) > 0 && !cleanupAlreadyRun {
		failures, _, cleanupWarnings := r.runNetworkDeployGroups(ctx, fabricName, targets, true, warningState, nil, nil)
		warningMessages = append(warningMessages, cleanupWarnings...)
		operationErrors = append(operationErrors, failures...)
	}
	removableNames := make([]string, 0, len(eligibleNames))
	for _, name := range eligibleNames {
		rows, err := r.queryNetworkAttachments(ctx, fabricName, name, nil)
		if err != nil {
			verificationErr := fmt.Errorf("Network %q rollback cleanup could not be confirmed: %w", name, err)
			var foreign *networkAttachmentFabricMismatch
			if errors.As(err, &foreign) {
				ownershipErrors = append(ownershipErrors, verificationErr)
			} else {
				operationErrors = append(operationErrors, verificationErr)
			}
			continue
		}
		classified := true
		for _, switchID := range slices.Sorted(maps.Keys(rows)) {
			row := rows[switchID]
			if !networkPeerRowClassified(name, row, identities, nil) {
				ownershipErrors = append(ownershipErrors, fmt.Errorf("Network %q rollback final read has an unclassified peer-bearing attachment row %q/%q; removal was stopped", name, switchID, row.PeerSwitchID))
				classified = false
			}
			if row.Attached != nil && *row.Attached || row.Status != "notApplicable" {
				operationErrors = append(operationErrors, fmt.Errorf("Network %q rollback cleanup remains incomplete on switch %q", name, switchID))
			}
		}
		if classified {
			removableNames = append(removableNames, name)
		}
	}
	if err := errors.Join(operationErrors...); err != nil {
		return fmt.Errorf("Network rollback detach or mandatory cleanup failed: %w", errors.Join(err, errors.Join(ownershipErrors...)))
	}
	if len(removableNames) > 0 {
		if _, err := r.removeNetworkDefinitions(ctx, fabricName, removableNames); err != nil {
			cause, messages := unwrapNetworkWarnings(err)
			warningMessages = append(warningMessages, messages...)
			if cause != nil {
				return errors.Join(cause, errors.Join(ownershipErrors...))
			}
		}
	}
	removedCount = len(removableNames)
	if stats, ok := ctx.Value(networkOperationStatsContextKey{}).(*networkOperationStats); ok && stats != nil {
		stats.rolledBack += removedCount
	}
	return errors.Join(ownershipErrors...)
}

func decodeNetworkResults(response []byte, requestedNames []string, requestedPairs map[string]struct{}) (map[string]bool, error) {
	collection := collectNetworkResults(response, requestedNames, requestedPairs)
	return collection.Successes, collection.Error()
}

type networkResultCollection struct {
	Successes  map[string]bool
	Failures   map[string]string
	Duplicates map[string]bool
	Missing    []string
	Unexpected []string
	Issues     []string
	Malformed  bool
}

func (c networkResultCollection) Error() error {
	if len(c.Issues) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(c.Issues, "; "))
}

func logNetworkBulkResultWarning(ctx context.Context, operation string, collection networkResultCollection) {
	if len(collection.Issues) == 0 {
		return
	}
	tflog.Warn(ctx, "Network bulk operation returned partial or ambiguous results", map[string]any{
		"operation":           operation,
		"accepted_count":      len(collection.Successes),
		"failed_count":        len(collection.Failures),
		"duplicate_count":     len(collection.Duplicates),
		"missing_count":       len(collection.Missing),
		"unexpected_count":    len(collection.Unexpected),
		"accepted":            slices.Sorted(maps.Keys(collection.Successes)),
		"failed":              slices.Sorted(maps.Keys(collection.Failures)),
		"not_attempted":       collection.Missing,
		"duplicate_identity":  slices.Sorted(maps.Keys(collection.Duplicates)),
		"unexpected_identity": collection.Unexpected,
	})
}

func collectNetworkResults(response []byte, requestedNames []string, requestedPairs map[string]struct{}) networkResultCollection {
	collection := networkResultCollection{Successes: make(map[string]bool), Failures: make(map[string]string), Duplicates: make(map[string]bool)}
	var envelope networkOperationResponse
	if err := json.Unmarshal(response, &envelope); err != nil || envelope.Results == nil {
		collection.Malformed = true
		collection.Issues = append(collection.Issues, "operation response was malformed")
		if requestedPairs != nil {
			for key := range requestedPairs {
				collection.Missing = append(collection.Missing, key)
			}
		} else {
			collection.Missing = append(collection.Missing, requestedNames...)
		}
		slices.Sort(collection.Missing)
		return collection
	}
	expected := make(map[string]struct{})
	if requestedPairs != nil {
		for key := range requestedPairs {
			expected[key] = struct{}{}
		}
	} else {
		for _, name := range requestedNames {
			expected[name] = struct{}{}
		}
	}
	seen := make(map[string]int)
	statuses := make(map[string]networkOperationResult)
	for _, result := range envelope.Results {
		key := result.NetworkName
		if requestedPairs != nil {
			key = networkPairKey(result.NetworkName, result.SwitchID)
			if _, ok := requestedPairs[key]; !ok {
				collection.Unexpected = append(collection.Unexpected, fmt.Sprintf("%s/%s", result.NetworkName, result.SwitchID))
				collection.Issues = append(collection.Issues, fmt.Sprintf("unexpected Network/switch identity %q/%q", result.NetworkName, result.SwitchID))
				continue
			}
		} else if _, ok := expected[key]; !ok {
			collection.Unexpected = append(collection.Unexpected, result.NetworkName)
			collection.Issues = append(collection.Issues, fmt.Sprintf("unexpected Network identity %q", result.NetworkName))
			continue
		}
		seen[key]++
		if seen[key] > 1 {
			collection.Duplicates[key] = true
			collection.Issues = append(collection.Issues, fmt.Sprintf("duplicate result identity %q", key))
			continue
		}
		statuses[key] = result
	}
	for key := range expected {
		count := seen[key]
		if count == 0 {
			collection.Missing = append(collection.Missing, key)
			collection.Issues = append(collection.Issues, fmt.Sprintf("missing result identity %q", key))
			continue
		}
		if count > 1 {
			continue
		}
		result := statuses[key]
		if result.Status == "success" {
			collection.Successes[key] = true
		} else {
			collection.Failures[key] = result.Message
			collection.Issues = append(collection.Issues, fmt.Sprintf("operation failed for %s: %s", key, result.Message))
		}
	}
	slices.Sort(collection.Missing)
	slices.Sort(collection.Unexpected)
	slices.Sort(collection.Issues)
	return collection
}

func (r *networksResource) runNetworkDeployGroups(ctx context.Context, fabricName string, targets map[string][]networkAttachmentIdentity, cleanup bool, warningState map[string]networkVRFWarningState, expectedAllocations map[string]int64, resumePairs map[deployment.AttachmentPair]bool) ([]error, []networkDeployRetryPair, []string) {
	names := slices.Sorted(maps.Keys(targets))
	if len(names) == 0 {
		return nil, nil, nil
	}
	var warnings []string
	var selected []deployment.AttachmentPair
	var deployGuard *ndapi.LockGuard
	for _, name := range names {
		pairs := slices.Clone(targets[name])
		slices.SortFunc(pairs, func(a, b networkAttachmentIdentity) int { return cmpString(a.SwitchID, b.SwitchID) })
		for _, pair := range pairs {
			selected = append(selected, deployment.AttachmentPair{Name: name, SwitchID: pair.SwitchID})
			if pair.VRFName != "" && warningState != nil {
				state, observed := warningState[networkVRFPairKey(pair.VRFName, pair.SwitchID)]
				if !observed || state.Err != nil {
					detail := "preflight row was unavailable"
					if state.Err != nil {
						detail = state.Err.Error()
					}
					warnings = append(warnings, fmt.Sprintf("Could not inspect VRF %q on switch %q before Network convergence: %s", pair.VRFName, pair.SwitchID, detail))
					continue
				}
				row := state.Row
				if !state.Found {
					warnings = append(warnings, fmt.Sprintf("No exact prerequisite VRF %q attachment row was observed on switch %q during Network convergence.", pair.VRFName, pair.SwitchID))
					continue
				}
				if row.Status == "deployed" {
					continue
				}
				if cleanup && row.Attached != nil && !*row.Attached && row.Status == "pending" {
					warnings = append(warnings, fmt.Sprintf("Network cleanup on switch %q may also apply pending removal of VRF %q.", pair.SwitchID, pair.VRFName))
				} else {
					warnings = append(warnings, fmt.Sprintf("Network convergence on switch %q may also apply pending VRF %q changes (status %q).", pair.SwitchID, pair.VRFName, row.Status))
				}
			}
		}
	}
	mode := deployment.AttachmentDeploy
	if cleanup {
		mode = deployment.AttachmentCleanup
	}
	allocations := make(map[string]int64, len(names))
	request := deployment.AttachmentConvergenceRequest{
		Kind: "Network", Mode: mode, Pairs: selected, Resume: resumePairs,
		Observe: func(ctx context.Context, names, switches []string) (map[deployment.AttachmentPair]deployment.AttachmentObservation, error) {
			rows, err := r.queryNetworkAttachmentRows(ctx, fabricName, names, switches, deployGuard)
			if err != nil {
				return nil, err
			}
			observations := make(map[deployment.AttachmentPair]deployment.AttachmentObservation, len(rows))
			for pair, row := range rows {
				if row.Attached == nil {
					return nil, fmt.Errorf("Network attachment %s has no attach flag", pair)
				}
				verified := false
				if row.NetworkID != nil {
					known, found := allocations[pair.Name]
					expected, checkExpected := expectedAllocations[pair.Name]
					if *row.NetworkID <= 0 || found && known != *row.NetworkID || checkExpected && expected != *row.NetworkID {
						return nil, fmt.Errorf("Network attachment %s changed its allocation identity", pair)
					}
					allocations[pair.Name] = *row.NetworkID
					verified = checkExpected
				}
				status := row.Status
				if !knownNetworkAttachmentStatus(status) {
					status = "unrecognized"
				}
				observations[pair] = deployment.AttachmentObservation{
					Attached: *row.Attached, Status: status, HasError: row.ErrorMessage != "", IdentityVerified: verified,
				}
			}
			return observations, nil
		},
		Submit: func(ctx context.Context, names, switches []string) (deployment.AttachmentSubmitOutcome, error) {
			payload, err := json.Marshal(map[string][]string{"networkNames": names, "switchIds": switches})
			if err != nil {
				return deployment.AttachmentSubmitRejected, fmt.Errorf("Network deployment scope could not be encoded")
			}
			request := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName).Deploy()
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			result, err := request.DeployPost(payload, &opts)
			err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err)
			if err != nil {
				if deployment.RetryableAttachmentError(ctx, err) || ctx.Err() != nil {
					return deployment.AttachmentSubmitAmbiguous, deployment.AttachmentRequestError("Network deployment failed", err)
				}
				return deployment.AttachmentSubmitRejected, deployment.AttachmentRequestError("Network deployment failed", err)
			}
			return deployment.AttachmentSubmitAccepted, nil
		},
		Preview: func(ctx context.Context, names, switches []string) error {
			payload, err := json.Marshal(map[string][]string{"networkNames": names, "switchIds": switches})
			if err != nil {
				return fmt.Errorf("Network preview scope could not be encoded")
			}
			request := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName).Preview()
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			result, err := request.PostWithDeployLock(deployGuard, payload, &opts)
			err = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), []byte(result.Raw), err)
			if err != nil {
				return deployment.AttachmentRequestError("Network attachment preview failed", err)
			}
			return nil
		},
	}
	var results map[deployment.AttachmentPair]deployment.AttachmentConvergenceResult
	lockErr := deployment.WithAttachmentDeployLock(networksLogContext(ctx, fabricName), fabricName, func(guard *ndapi.LockGuard, converge func(deployment.AttachmentConvergenceRequest) map[deployment.AttachmentPair]deployment.AttachmentConvergenceResult) {
		deployGuard = guard
		results = converge(request)
	})
	var failures []error
	var incomplete []networkDeployRetryPair
	for _, name := range names {
		var accepted, failed, notAttempted []string
		serials := make([]string, 0, len(targets[name]))
		var groupErrors []error
		for _, pair := range targets[name] {
			serials = append(serials, pair.SwitchID)
			id := deployment.AttachmentPair{Name: name, SwitchID: pair.SwitchID}
			result, found := results[id]
			if !found && lockErr != nil {
				result.Err = fmt.Errorf("%w: Network attachment %s: %w", deployment.ErrNotAdmitted, id, lockErr)
			} else if !found {
				result.Err = fmt.Errorf("%w: Network attachment %s has no convergence result", deployment.ErrNotAdmitted, id)
			}
			if result.Attempts > 0 {
				recordNetworkOperationStat(ctx, "pairs", 1)
			}
			if result.Err == nil {
				accepted = append(accepted, id.String())
				if result.Attempts > 0 {
					recordNetworkOperationStat(ctx, "deployed", 1)
				}
				continue
			}
			groupErrors = append(groupErrors, result.Err)
			allocation := allocations[name]
			if expected, known := expectedAllocations[name]; known {
				allocation = expected
			}
			incomplete = append(incomplete, networkDeployRetryPair{
				NetworkName: name, SwitchID: pair.SwitchID, Selector: pair.Selector, NetworkID: allocation,
			})
			if errors.Is(result.Err, deployment.ErrNotAdmitted) {
				notAttempted = append(notAttempted, id.String())
			} else {
				failed = append(failed, result.Err.Error())
			}
		}
		if err := errors.Join(groupErrors...); err != nil {
			recordNetworkOperationStat(ctx, "failures", 1)
			failures = append(failures, err)
			tflog.Warn(networksLogContext(ctx, fabricName), "Network convergence group did not complete", map[string]any{
				"network_name": name, "switch_ids": serials,
				"accepted": accepted, "accepted_count": len(accepted),
				"failed": failed, "failed_count": len(failed),
				"not_attempted": notAttempted, "not_attempted_count": len(notAttempted), "error": err.Error(),
			})
		}
	}
	return failures, normalizeNetworkDeployRetryRecord(networkDeployRetryRecord{Pairs: incomplete}).Pairs, slices.Compact(warnings)
}

func (r *networksResource) updateNetworks(ctx context.Context, plan, config, state NetworksModel, retry *networkDeployRetryRecord, selectorRecord *networkSelectorIdentityRecord) (result *NetworksModel, resultErr error) {
	storedRetryPairs := slices.Clone(retry.Pairs)
	rootToSelective := deployEnabled(state.Deploy) && !deployEnabled(plan.Deploy)
	deployPhaseStarted := false
	retryRebuilt := false
	fabricName := config.FabricName.ValueString()
	fabric, err := r.readNetworkFabric(ctx, fabricName)
	if err != nil {
		return nil, err
	}
	prior, err := terraformNetworkValues(ctx, state)
	if err != nil {
		return nil, err
	}
	desired, err := terraformNetworkValues(ctx, plan)
	if err != nil {
		return nil, err
	}
	configured, err := terraformNetworkValues(ctx, config)
	if err != nil {
		return nil, err
	}
	recoveryValues := maps.Clone(prior)
	for name, value := range desired {
		if _, owned := prior[name]; owned {
			recoveryValues[name] = value
		}
	}
	recoveryState := networksModelWithValues(ctx, fabricName, plan.Deploy, recoveryValues)
	current := make(map[string]NetworksValue, len(prior))
	bases := make(map[string]map[string]any, len(prior))
	for _, name := range slices.Sorted(maps.Keys(prior)) {
		value, base, found, err := r.readNetworkSnapshot(ctx, fabricName, fabric.Management.Type, name, prior[name], *selectorRecord)
		if err != nil {
			return nil, err
		}
		if found {
			current[name] = value
			bases[name] = base
		}
	}
	for _, name := range slices.Sorted(maps.Keys(desired)) {
		if _, managed := current[name]; managed {
			continue
		}
		remote, _, found, err := r.readNetworkDefinition(ctx, fabricName, name)
		if err != nil {
			return nil, err
		}
		if found {
			if remote.NetworkName != name {
				return nil, fmt.Errorf("Network %q conflicts with foreign case-variant Network %q", name, remote.NetworkName)
			}
			return nil, fmt.Errorf("Network %q already exists in fabric %q but is not owned by this resource; import it before managing it", name, fabricName)
		}
	}
	priorPairs, err := r.resolveNetworkAttachments(ctx, fabricName, current, true, *selectorRecord)
	if err != nil {
		return nil, err
	}
	desiredPairs, err := r.resolveNetworkAttachments(ctx, fabricName, desired, false, *selectorRecord)
	if err != nil {
		return nil, err
	}
	preflightValues := make(map[string]NetworksValue)
	changes := make(map[string]identityChange)
	replace := make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(current)) {
		before := current[name]
		if after, ok := desired[name]; ok {
			change, err := classifyIdentityChange(ctx, configured[name], before)
			if err != nil {
				return nil, fmt.Errorf("Network %q identity could not be classified: %w", name, err)
			}
			if change.Replace && (before.NetworkMode.ValueString() != "layer3" || before.VrfName.ValueString() == "NA") {
				return nil, fmt.Errorf("Network %q is not a writable layer3 Network in an ordinary VRF", name)
			}
			changes[name] = change
			replace[name] = change.Replace
			if change.VRFChange {
				preflightValues[name] = after
			}
		}
	}
	for _, pending := range storedRetryPairs {
		pair, retained := desiredPairs[networkPairKey(pending.NetworkName, pending.SwitchID)]
		observed, found := current[pending.NetworkName]
		if !retained || !found || replace[pending.NetworkName] || pending.NetworkID == 0 ||
			!deploySelected(plan, pair.NetworkName, desired[pair.NetworkName]) {
			continue
		}
		if observed.NetworkId.ValueInt64() != pending.NetworkID {
			return nil, fmt.Errorf("Network %q on switch %q changed allocation identity since its deployment was recorded for retry",
				pending.NetworkName, pending.SwitchID)
		}
	}
	if rootToSelective {
		defer func() {
			if resultErr == nil || deployPhaseStarted {
				return
			}
			returnedState := result != nil
			returnedSelectors := make(map[string]map[string]struct{})
			if result != nil {
				values, valueErr := terraformNetworkValues(ctx, *result)
				if valueErr != nil {
					result = nil
					resultErr = errors.Join(resultErr, fmt.Errorf("failed Network scope switch could not preserve observed state: %w", valueErr))
				} else {
					for name, value := range values {
						if previous, retained := prior[name]; retained {
							value.Deploy = previous.Deploy
						} else {
							value.Deploy = types.BoolValue(false)
						}
						values[name] = value
						if !value.Attachments.IsNull() && !value.Attachments.IsUnknown() {
							selectors := make(map[string]struct{}, len(value.Attachments.Elements()))
							for selector := range value.Attachments.Elements() {
								selectors[selector] = struct{}{}
							}
							returnedSelectors[name] = selectors
						}
					}
					priorPolicyState, stateErr := networksModelValue(ctx, fabricName, state.Deploy, values)
					if stateErr != nil {
						result = nil
						resultErr = errors.Join(resultErr, fmt.Errorf("failed Network scope switch could not preserve prior deploy policy: %w", stateErr))
					} else {
						result = &priorPolicyState
					}
				}
			}
			retained := make([]networkDeployRetryPair, 0, len(retry.Pairs)+len(storedRetryPairs))
			if retryRebuilt {
				for _, pending := range retry.Pairs {
					if pair, stillDesired := desiredPairs[networkPairKey(pending.NetworkName, pending.SwitchID)]; stillDesired {
						pending.Selector = pair.Selector
						retained = append(retained, pending)
					}
				}
			}
			// If a root-to-selective scope switch fails before the new policy is
			// saved, keep prior retry evidence for still-desired, observed pending
			// pairs excluded by the proposed selective scope. Match canonical
			// Network/switch identity and use a selector present in returned state.
			for _, previous := range storedRetryPairs {
				key := networkPairKey(previous.NetworkName, previous.SwitchID)
				pair, stillDesired := desiredPairs[key]
				if !stillDesired || (retryRebuilt && deploySelected(plan, pair.NetworkName, desired[pair.NetworkName])) {
					continue
				}
				if !networkRetryPairAttached(priorPairs, pair) {
					continue
				}
				selector := previous.Selector
				candidates := []string{selector}
				if priorPair, found := priorPairs[key]; found {
					selector = priorPair.Selector
					candidates = append(candidates, priorPair.Selector)
				}
				candidates = append(candidates, pair.Selector)
				if returnedState {
					selectors, decoded := returnedSelectors[pair.NetworkName]
					if !decoded {
						continue
					}
					selectorFound := false
					for _, candidate := range candidates {
						if _, exists := selectors[candidate]; exists {
							selector = candidate
							selectorFound = true
							break
						}
					}
					if !selectorFound {
						continue
					}
				} else if priorPair, found := priorPairs[key]; found {
					selector = priorPair.Selector
				}
				previous.Selector = selector
				retained = append(retained, previous)
			}
			retry.Pairs = retained
			retry.Pairs = normalizeNetworkDeployRetryRecord(*retry).Pairs
		}()
	}
	*selectorRecord = selectorIdentityRecordForPairs(*selectorRecord, desiredPairs)
	for _, key := range slices.Sorted(maps.Keys(desiredPairs)) {
		pair := desiredPairs[key]
		if replace[pair.NetworkName] {
			continue
		}
		if previous, retained := priorPairs[key]; retained {
			for _, field := range []struct {
				name string
				want basetypes.SetValue
				old  basetypes.SetValue
			}{{"route_target_import", pair.Value.RouteTargetImport, previous.Value.RouteTargetImport}, {"route_target_export", pair.Value.RouteTargetExport, previous.Value.RouteTargetExport}} {
				if field.want.IsUnknown() || !field.want.IsNull() && len(field.want.Elements()) != 0 {
					continue
				}
				if targetErr := newNetworkRouteTargetClearError(pair.NetworkName, pair.Selector, field.name, field.old); targetErr != nil {
					return nil, targetErr
				}
			}
		}
	}
	preflightPairs := make(map[string]networkAttachmentIdentity)
	for _, key := range slices.Sorted(maps.Keys(desiredPairs)) {
		pair := desiredPairs[key]
		if _, existing := current[pair.NetworkName]; !existing || replace[pair.NetworkName] || changes[pair.NetworkName].VRFChange || attachmentPairChanged(pair, priorPairs[key]) {
			preflightPairs[key] = pair
			preflightValues[pair.NetworkName] = desired[pair.NetworkName]
		}
	}
	for _, name := range slices.Sorted(maps.Keys(desired)) {
		value := desired[name]
		if _, exists := current[name]; !exists || replace[name] {
			preflightValues[name] = value
		}
	}
	prerequisiteWarningState := make(map[string]networkVRFWarningState)
	if len(preflightValues) > 0 || len(preflightPairs) > 0 {
		if err := r.validateNetworkVRFPrerequisites(ctx, fabricName, plan, preflightValues, preflightPairs, prerequisiteWarningState); err != nil {
			return nil, err
		}
	}
	if len(preflightPairs) > 0 {
		if err := r.validateNetworkPortPolicies(ctx, fabricName, preflightPairs); err != nil {
			return nil, err
		}
	}
	deletedOrReplaced := make(map[string]struct{})
	for name := range current {
		if _, ok := desired[name]; !ok || replace[name] {
			deletedOrReplaced[name] = struct{}{}
		}
	}
	detachPairs := make(map[string]networkAttachmentIdentity)
	cleanupTargets := make(map[string][]networkAttachmentIdentity)
	for key, pair := range priorPairs {
		old := current[pair.NetworkName]
		attachment, _ := terraformAttachmentValues(ctx, old)
		remote := attachment[pair.Selector]
		if _, removing := deletedOrReplaced[pair.NetworkName]; removing || !hasDesiredNetworkPair(desiredPairs, pair.NetworkName, pair.SwitchID) {
			if isKnownBool(remote.Attached) && remote.Attached.ValueBool() {
				detachPairs[key] = pair
				cleanupTargets[pair.NetworkName] = append(cleanupTargets[pair.NetworkName], pair)
			} else if hasUnfinishedDetach(remote) {
				// The row is already detached but pending cleanup. Never submit a
				// second detach; converge the accepted detach directly.
				cleanupTargets[pair.NetworkName] = append(cleanupTargets[pair.NetworkName], pair)
			}
		}
	}
	candidateNames := make(map[string]struct{})
	for _, name := range slices.Sorted(maps.Keys(desired)) {
		if _, exists := current[name]; !exists || replace[name] {
			candidateNames[name] = struct{}{}
		}
	}
	candidatePairs := make(map[string]networkAttachmentIdentity)
	for key, pair := range desiredPairs {
		_, existed := current[pair.NetworkName]
		if !existed || replace[pair.NetworkName] || !hasDesiredNetworkPair(priorPairs, pair.NetworkName, pair.SwitchID) || attachmentPairChanged(pair, priorPairs[key]) {
			candidatePairs[key] = pair
		}
	}
	removablePairs := make(map[string]struct{}, len(detachPairs))
	for key := range detachPairs {
		removablePairs[key] = struct{}{}
	}
	if err := r.validateNetworkIdentityConflicts(ctx, fabricName, desired, candidateNames, candidatePairs, deletedOrReplaced, removablePairs); err != nil {
		return nil, err
	}
	var operationWarnings []string
	warningTargets := make(map[string][]networkAttachmentIdentity)
	retryTargets := make(map[string]networkAttachmentIdentity)
	laterPairs := make(map[string]networkAttachmentIdentity)
	rootBecameTrueForWarning := !deployEnabled(state.Deploy) && deployEnabled(plan.Deploy)
	definitionWillChange := make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(desired)) {
		if _, exists := current[name]; !exists || replace[name] || bases[name] == nil {
			continue
		}
		definitionWillChange[name] = networkDefinitionNeedsUpdate(name, configured[name], current[name])
	}
	for _, pair := range desiredPairs {
		name := pair.NetworkName
		_, exists := current[name]
		attachmentMutationNeeded := !exists || replace[name] || !hasDesiredNetworkPair(priorPairs, name, pair.SwitchID) || attachmentPairChanged(pair, priorPairs[networkPairKey(name, pair.SwitchID)])
		mutationNeeded := attachmentMutationNeeded || changes[name].VRFChange
		if definitionWillChange[name] {
			mutationNeeded = true
		}
		if attachmentMutationNeeded {
			laterPairs[networkPairKey(name, pair.SwitchID)] = pair
		}
		perNetworkDeployBecameTrue := !deployEnabled(state.Deploy) && !deployEnabled(prior[name].Deploy) && deployEnabled(desired[name].Deploy)
		needsConvergence := mutationNeeded || rootBecameTrueForWarning || perNetworkDeployBecameTrue
		if deploySelected(plan, name, desired[name]) && needsConvergence {
			warningTargets[name] = append(warningTargets[name], pair)
			retryTargets[networkPairKey(name, pair.SwitchID)] = pair
		}
	}
	for _, retryPair := range storedRetryPairs {
		if pair, ok := desiredPairs[networkPairKey(retryPair.NetworkName, retryPair.SwitchID)]; ok &&
			deploySelected(plan, pair.NetworkName, desired[pair.NetworkName]) && networkRetryPairAttached(priorPairs, pair) {
			warningTargets[pair.NetworkName] = appendUniqueNetworkPair(warningTargets[pair.NetworkName], pair)
			retryTargets[networkPairKey(pair.NetworkName, pair.SwitchID)] = pair
		}
	}
	for name, pairs := range cleanupTargets {
		warningTargets[name] = append(warningTargets[name], pairs...)
	}
	warningState := r.collectNetworkVRFWarningStateWithSeed(ctx, fabricName, prerequisiteWarningState, warningTargets)
	// From the first possible mutation onward, retain the actual operation and
	// stored-retry scope that has not yet been attempted. This is recovery scope,
	// separate from the stored pairs selected below for retry deployment.
	retry.Pairs = nil
	retryRebuilt = true
	for _, pair := range retryTargets {
		var allocation int64
		if !replace[pair.NetworkName] {
			allocation = current[pair.NetworkName].NetworkId.ValueInt64()
		}
		retry.Pairs = append(retry.Pairs, networkDeployRetryPair{
			NetworkName: pair.NetworkName, SwitchID: pair.SwitchID, Selector: pair.Selector,
			NetworkID: allocation,
		})
	}
	retry.Pairs = normalizeNetworkDeployRetryRecord(*retry).Pairs
	postMutationFailure := func(cause error) (*NetworksModel, error) {
		refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, recoveryState, *selectorRecord)
		return refreshed, withNetworkWarnings(operationWarnings, errors.Join(cause, refreshErr))
	}
	cleanupAlreadyRun := false
	if len(detachPairs) > 0 {
		payloads := make([]map[string]any, 0, len(detachPairs))
		for _, key := range slices.Sorted(maps.Keys(detachPairs)) {
			pair := detachPairs[key]
			old := current[pair.NetworkName]
			attachments, _ := terraformAttachmentValues(ctx, old)
			attachment := attachments[pair.Selector]
			payload := networkDetachPayload(pair.NetworkName, pair.SwitchID, intValuePointer(attachment.Vlan))
			payloads = append(payloads, payload)
		}
		if err := r.writeNetworkAttachments(ctx, fabricName, payloads, detachPairs); err != nil {
			acceptedCleanup := make(map[string][]networkAttachmentIdentity)
			var confirmationErrors []error
			confirmedAll := false
			var writeError *networkAttachmentWriteError
			confirmed := make(map[string]bool)
			if errors.As(err, &writeError) {
				confirmed = maps.Clone(writeError.Results.Successes)
				if len(writeError.AmbiguousPairs) > 0 {
					ambiguousTargets := make(map[string]networkAttachmentIdentity, len(writeError.AmbiguousPairs))
					for key := range writeError.AmbiguousPairs {
						if pair, ok := detachPairs[key]; ok {
							ambiguousTargets[key] = pair
						}
					}
					readConfirmed, readErrors := r.confirmNetworkDetaches(ctx, fabricName, ambiguousTargets)
					maps.Copy(confirmed, readConfirmed)
					confirmationErrors = append(confirmationErrors, readErrors...)
					confirmedAll = !hasExplicitNetworkResultIssues(writeError.Results) && len(confirmed) == len(detachPairs) && len(confirmationErrors) == 0
				}
			}
			for _, pairs := range cleanupTargets {
				for _, pair := range pairs {
					key := networkPairKey(pair.NetworkName, pair.SwitchID)
					_, wasAttempted := detachPairs[key]
					if !wasAttempted || confirmed[key] {
						acceptedCleanup[pair.NetworkName] = append(acceptedCleanup[pair.NetworkName], pair)
					}
				}
			}
			var cleanupErrors []error
			if len(acceptedCleanup) > 0 {
				failures, _, cleanupWarnings := r.runNetworkDeployGroups(ctx, fabricName, acceptedCleanup, true, warningState, nil, nil)
				operationWarnings = append(operationWarnings, cleanupWarnings...)
				cleanupErrors = append(cleanupErrors, failures...)
			}
			if !confirmedAll || len(cleanupErrors) > 0 || len(confirmationErrors) > 0 {
				refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, recoveryState, *selectorRecord)
				return refreshed, withNetworkWarnings(operationWarnings, errors.Join(err, errors.Join(cleanupErrors...), errors.Join(confirmationErrors...), refreshErr))
			}
			cleanupAlreadyRun = true
		}
	}
	if len(cleanupTargets) > 0 && !cleanupAlreadyRun {
		failures, _, warnings := r.runNetworkDeployGroups(ctx, fabricName, cleanupTargets, true, warningState, nil, nil)
		operationWarnings = append(operationWarnings, warnings...)
		if err := errors.Join(failures...); err != nil {
			refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, recoveryState, *selectorRecord)
			return refreshed, withNetworkWarnings(operationWarnings, errors.Join(err, refreshErr))
		}
	}
	if len(cleanupTargets) > 0 {
		cleanedSwitches := make(map[string]struct{})
		for _, cleaned := range cleanupTargets {
			for _, pair := range cleaned {
				cleanedSwitches[pair.SwitchID] = struct{}{}
			}
		}
		cleanedPairs := make(map[string]networkAttachmentIdentity)
		for key, pair := range laterPairs {
			if _, cleanedSwitch := cleanedSwitches[pair.SwitchID]; cleanedSwitch {
				cleanedPairs[key] = pair
			}
		}
		if len(cleanedPairs) > 0 {
			valuesToCheck := make(map[string]NetworksValue)
			for _, pair := range cleanedPairs {
				valuesToCheck[pair.NetworkName] = desired[pair.NetworkName]
			}
			if err := r.validateNetworkVRFAttachmentRows(ctx, fabricName, valuesToCheck, cleanedPairs); err != nil {
				refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, recoveryState, *selectorRecord)
				return refreshed, withNetworkWarnings(operationWarnings, errors.Join(fmt.Errorf("post-cleanup VRF recheck failed before further Network mutation: %w", err), refreshErr))
			}
		}
	}
	removeNames := slices.Sorted(maps.Keys(deletedOrReplaced))
	if len(removeNames) > 0 {
		confirmedAbsent, removeErr := r.removeNetworkDefinitions(ctx, fabricName, removeNames)
		if removeErr != nil {
			var removeWarnings []string
			removeErr, removeWarnings = unwrapNetworkWarnings(removeErr)
			operationWarnings = append(operationWarnings, removeWarnings...)
			if removeErr != nil {
				refreshed, refreshErr := r.refreshNetworksAfterRemovalError(ctx, recoveryState, &fabric, confirmedAbsent, *selectorRecord)
				return refreshed, withNetworkWarnings(operationWarnings, errors.Join(removeErr, refreshErr))
			}
		}
		for _, name := range removeNames {
			if replace[name] {
				recordNetworkOperationStat(ctx, "replaced", 1)
			}
			delete(current, name)
			if _, wasReplaced := replace[name]; !wasReplaced {
				delete(bases, name)
			}
		}
	}
	var createNames []string
	definitionUpdated := make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(desired)) {
		if _, exists := current[name]; !exists {
			createNames = append(createNames, name)
		}
	}
	definitions := make([]map[string]any, 0, len(createNames))
	for _, name := range createNames {
		configuredValue, ok := configured[name]
		if !ok {
			return postMutationFailure(fmt.Errorf("Network %q is missing from resolved configuration", name))
		}
		definition, err := networkDefinitionFromValue(ctx, fabricName, fabric.Management.Type, name, configuredValue)
		if err != nil {
			return postMutationFailure(err)
		}
		definitions = append(definitions, definition)
	}
	createdAdditions := make(map[string]bool)
	var additionNames []string
	for _, name := range createNames {
		if _, existed := prior[name]; !existed {
			additionNames = append(additionNames, name)
		}
	}
	if len(definitions) > 0 {
		body, err := json.Marshal(map[string]any{"networks": definitions})
		if err != nil {
			return postMutationFailure(fmt.Errorf("Network definitions could not be encoded"))
		}
		client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName).Definitions()
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		result, requestErr := client.Post(body, &opts)
		response := []byte(result.Raw)
		requestErr = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), response, requestErr)
		if requestErr != nil {
			if len(additionNames) > 0 && networkCollectionRequestRejected(requestErr) {
				// The controller rejected the entire create collection. Keep the
				// exact prior-state recovery path for owned names and replacements,
				// but never claim or retry newly added names from this request.
				removeNetworkDeployRetries(retry, additionNames)
				refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(
					ctx,
					fabric,
					recoveryModelForAdditions(ctx, fabricName, plan.Deploy, prior, desired, nil),
					*selectorRecord,
				)
				return refreshed, withNetworkWarnings(operationWarnings, errors.Join(fmt.Errorf("Network definition create failed: %w", requestErr), refreshErr))
			}
			rawCollection := collectNetworkResults(response, createNames, nil)
			logNetworkBulkResultWarning(ctx, "definition_create", rawCollection)
			collection := additionsOnlyResultCollection(rawCollection, prior)
			recordNetworkOperationStat(ctx, "created", len(collection.Successes))
			survivors, rollbackErr := r.reconcileBulkCreateFailure(ctx, fabricName, additionNames, collection, warningState, *selectorRecord)
			refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, recoveryModelForAdditions(ctx, fabricName, plan.Deploy, prior, desired, survivors), *selectorRecord)
			var rollbackWarnings []string
			rollbackErr, rollbackWarnings = unwrapNetworkWarnings(rollbackErr)
			operationWarnings = append(operationWarnings, rollbackWarnings...)
			return refreshed, withNetworkWarnings(operationWarnings, errors.Join(fmt.Errorf("Network definition create failed: %w", requestErr), wrapNetworkRollbackError(rollbackErr), refreshErr))
		}
		collection := collectNetworkResults(response, createNames, nil)
		if err := collection.Error(); err != nil {
			logNetworkBulkResultWarning(ctx, "definition_create", collection)
			collection = additionsOnlyResultCollection(collection, prior)
			recordNetworkOperationStat(ctx, "created", len(collection.Successes))
			survivors, rollbackErr := r.reconcileBulkCreateFailure(ctx, fabricName, additionNames, collection, warningState, *selectorRecord)
			refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, recoveryModelForAdditions(ctx, fabricName, plan.Deploy, prior, desired, survivors), *selectorRecord)
			var rollbackWarnings []string
			rollbackErr, rollbackWarnings = unwrapNetworkWarnings(rollbackErr)
			operationWarnings = append(operationWarnings, rollbackWarnings...)
			return refreshed, withNetworkWarnings(operationWarnings, errors.Join(fmt.Errorf("Network definition create results were incomplete: %w", err), wrapNetworkRollbackError(rollbackErr), refreshErr))
		}
		for name := range collection.Successes {
			if _, existed := prior[name]; !existed {
				createdAdditions[name] = true
				recoveryValues[name] = desired[name]
			}
		}
		recoveryState = networksModelWithValues(ctx, fabricName, plan.Deploy, recoveryValues)
		recordNetworkOperationStat(ctx, "created", len(createdAdditions))
	}
	for _, name := range slices.Sorted(maps.Keys(desired)) {
		if _, created := slices.BinarySearch(createNames, name); created {
			continue
		}
		base := bases[name]
		if base == nil {
			continue
		}
		remote := current[name]
		if remote.NetworkMode.ValueString() != "layer3" || remote.VrfName.ValueString() == "NA" {
			return postMutationFailure(fmt.Errorf("Network %q is not a writable layer3 Network in an ordinary VRF", name))
		}
		observedDefinition := remote
		for key := range detachPairs {
			if detachPairs[key].NetworkName != name {
				continue
			}
			fresh, raw, found, readErr := r.readNetworkDefinition(ctx, fabricName, name)
			if readErr != nil || !found || fresh.NetworkName != name {
				return postMutationFailure(errors.Join(fmt.Errorf("Network %q lost its exact identity before update", name), readErr))
			}
			if fresh.NetworkMode != "layer3" || fresh.VrfName == "NA" {
				return postMutationFailure(fmt.Errorf("Network %q is not a writable layer3 Network in an ordinary VRF", name))
			}
			if err := json.Unmarshal(raw, &base); err != nil {
				return postMutationFailure(fmt.Errorf("Network %q PUT base was malformed", name))
			}
			observedDefinition, err = networkResponseValue(fresh, fabric.Management.Type)
			if err != nil {
				return postMutationFailure(err)
			}
			observedDefinition = preserveConfirmedNetworkClears(observedDefinition, remote)
			break
		}
		if !networkDefinitionNeedsUpdate(name, configured[name], observedDefinition) {
			continue
		}
		configuredValue, ok := configured[name]
		if !ok {
			return postMutationFailure(fmt.Errorf("Network %q is missing from resolved configuration", name))
		}
		definition, err := networkDefinitionForPut(ctx, base, fabricName, fabric.Management.Type, name, configuredValue)
		if err != nil {
			return postMutationFailure(err)
		}
		body, err := json.Marshal(definition)
		if err != nil {
			return postMutationFailure(fmt.Errorf("Network %q update could not be encoded", name))
		}
		client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName).Definition(name)
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		result, requestErr := client.Put(body, &opts)
		requestErr = ndapi.ClassifyRequestError(http.MethodPut, client.PutUrl(), []byte(result.Raw), requestErr)
		if requestErr != nil {
			refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, recoveryState, *selectorRecord)
			return refreshed, withNetworkWarnings(operationWarnings, errors.Join(fmt.Errorf("Network %q definition update failed: %w", name, requestErr), refreshErr))
		}
		definitionUpdated[name] = true
		recordNetworkUpdatedNetwork(ctx, name)
	}
	for _, name := range createNames {
		remote, _, found, err := r.readNetworkDefinition(ctx, fabricName, name)
		if err != nil || !found || remote.NetworkName != name {
			refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, recoveryState, *selectorRecord)
			return refreshed, withNetworkWarnings(operationWarnings, errors.Join(fmt.Errorf("created Network %q could not be read back with its exact identity", name), err, refreshErr))
		}
	}
	// Read the latest attachment snapshot after definition and cleanup phases.
	refreshed, _, err := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, networksModelWithValues(ctx, fabricName, plan.Deploy, desired), *selectorRecord)
	if err != nil {
		return refreshed, withNetworkWarnings(operationWarnings, err)
	}
	refreshedValues, err := terraformNetworkValues(ctx, *refreshed)
	if err != nil {
		return refreshed, withNetworkWarnings(operationWarnings, err)
	}
	currentPairs, err := r.resolveNetworkAttachments(ctx, fabricName, refreshedValues, true, *selectorRecord)
	if err != nil {
		return refreshed, withNetworkWarnings(operationWarnings, err)
	}
	writes := make(map[string]map[string]any)
	writePairs := make(map[string]networkAttachmentIdentity)
	for _, key := range slices.Sorted(maps.Keys(desiredPairs)) {
		pair := desiredPairs[key]
		if pairNeedsNetworkWrite(pair, currentPairs[key]) {
			definition := refreshedValues[pair.NetworkName]
			vlan := intValuePointer(definition.VlanId)
			currentAttachment, hasCurrent := currentPairs[key]
			payloadValue := pair.Value
			if hasCurrent {
				payloadValue = preserveAttachmentNulls(pair.Value, currentAttachment.Value)
			}
			if hasCurrent && !currentAttachment.Value.Vlan.IsNull() {
				vlan = intValuePointer(currentAttachment.Value.Vlan)
			}
			payload, err := networkAttachmentPayload(ctx, pair.NetworkName, pair.SwitchID, vlan, payloadValue, true)
			if err != nil {
				return refreshed, withNetworkWarnings(operationWarnings, err)
			}
			previousPair, hadPrevious := priorPairs[key]
			// With no desired ports, the complete desired body clears every
			// interface. A second write would repeat that same action.
			clearThenWrite := hadPrevious && attachmentHasPorts(payloadValue) && networkPortsDropped(previousPair.Value, payloadValue)
			if clearThenWrite {
				clearBody := maps.Clone(payload)
				clearBody["interfaces"] = []map[string]any{}
				clearErr := r.writeNetworkAttachments(ctx, fabricName, []map[string]any{clearBody}, map[string]networkAttachmentIdentity{key: pair})
				if clearErr != nil {
					rows, readErr := r.queryNetworkAttachments(ctx, fabricName, pair.NetworkName, []string{pair.SwitchID})
					var reconcileErr error
					if readErr != nil {
						reconcileErr = fmt.Errorf("Network %q clear-then-write clear outcome could not be observed: %w", pair.NetworkName, readErr)
					} else if row, found := exactNetworkAttachmentRow(rows, pair); !found || !networkAttachmentRowMatchesPayload(row, pair, vlan, clearBody) {
						previousBody, previousErr := networkAttachmentPayload(ctx, pair.NetworkName, pair.SwitchID, vlan, previousPair.Value, true)
						if previousErr == nil && found && networkAttachmentRowMatchesPayload(row, pair, vlan, previousBody) {
							reconcileErr = fmt.Errorf("Network %q clear-then-write clear was rejected before mutation", pair.NetworkName)
						} else {
							reconcileErr = fmt.Errorf("Network %q clear-then-write clear outcome is inconclusive", pair.NetworkName)
						}
					} else {
						reconcileErr = r.restoreNetworkAttachment(ctx, fabricName, pair, previousPair.Value, vlan, fmt.Errorf("Network %q clear-then-write clear was applied despite an error", pair.NetworkName))
					}
					latest, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, *refreshed, *selectorRecord)
					return latest, withNetworkWarnings(operationWarnings, errors.Join(clearErr, reconcileErr, refreshErr))
				}
				if !createdAdditions[pair.NetworkName] {
					recordNetworkUpdatedNetwork(ctx, pair.NetworkName)
				}
			}
			if clearThenWrite {
				writeErr := r.writeNetworkAttachments(ctx, fabricName, []map[string]any{payload}, map[string]networkAttachmentIdentity{key: pair})
				rows, readErr := r.queryNetworkAttachments(ctx, fabricName, pair.NetworkName, []string{pair.SwitchID})
				if writeErr != nil {
					writeErr = r.recoverNetworkClearThenWrite(ctx, fabricName, pair, previousPair.Value, payload, vlan, rows, readErr, writeErr)
					if writeErr != nil {
						refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, *refreshed, *selectorRecord)
						return refreshed, withNetworkWarnings(operationWarnings, errors.Join(writeErr, refreshErr))
					}
				} else if readErr != nil {
					writeErr = fmt.Errorf("Network %q clear-then-write desired outcome could not be observed: %w", pair.NetworkName, readErr)
				} else if row, found := exactNetworkAttachmentRow(rows, pair); !found || !networkAttachmentRowMatchesPayload(row, pair, vlan, payload) {
					clearPayload := maps.Clone(payload)
					clearPayload["interfaces"] = []map[string]any{}
					if found && networkAttachmentRowMatchesPayload(row, pair, vlan, clearPayload) {
						writeErr = r.restoreNetworkAttachment(ctx, fabricName, pair, previousPair.Value, vlan,
							fmt.Errorf("Network %q clear-then-write acknowledged but exact readback remained cleared", pair.NetworkName))
					} else {
						writeErr = fmt.Errorf("Network %q clear-then-write desired outcome did not match the exact attachment readback", pair.NetworkName)
					}
				}
				if writeErr != nil {
					refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, *refreshed, *selectorRecord)
					return refreshed, withNetworkWarnings(operationWarnings, errors.Join(writeErr, refreshErr))
				}
				if !createdAdditions[pair.NetworkName] {
					recordNetworkUpdatedNetwork(ctx, pair.NetworkName)
				}
			} else {
				writes[key] = payload
			}
			writePairs[key] = pair
		}
	}
	var existingWrites []map[string]any
	var existingWritePairs = make(map[string]networkAttachmentIdentity)
	for _, key := range slices.Sorted(maps.Keys(writes)) {
		pair := writePairs[key]
		if createdAdditions[pair.NetworkName] {
			if err := r.writeNetworkAttachments(ctx, fabricName, []map[string]any{writes[key]}, map[string]networkAttachmentIdentity{key: pair}); err != nil {
				rollbackErr := r.rollbackCreatedNetworks(ctx, fabricName, createdAdditions, warningState, *selectorRecord)
				var rollbackWarnings []string
				rollbackErr, rollbackWarnings = unwrapNetworkWarnings(rollbackErr)
				operationWarnings = append(operationWarnings, rollbackWarnings...)
				refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, *refreshed, *selectorRecord)
				return refreshed, withNetworkWarnings(operationWarnings, errors.Join(fmt.Errorf("new Network %q attachment write failed: %w", pair.NetworkName, err), wrapNetworkRollbackError(rollbackErr), refreshErr))
			}
			continue
		}
		existingWrites = append(existingWrites, writes[key])
		existingWritePairs[key] = pair
	}
	if len(existingWrites) > 0 {
		if err := r.writeNetworkAttachments(ctx, fabricName, existingWrites, existingWritePairs); err != nil {
			refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, *refreshed, *selectorRecord)
			return refreshed, withNetworkWarnings(operationWarnings, errors.Join(err, refreshErr))
		}
		for _, pair := range existingWritePairs {
			recordNetworkUpdatedNetwork(ctx, pair.NetworkName)
		}
	}
	targets := make(map[string][]networkAttachmentIdentity)
	rootBecameTrue := !deployEnabled(state.Deploy) && deployEnabled(plan.Deploy)
	for _, key := range slices.Sorted(maps.Keys(desiredPairs)) {
		pair := desiredPairs[key]
		previousDeploy := prior[pair.NetworkName].Deploy
		perNetworkDeployBecameTrue := !deployEnabled(state.Deploy) && !deployEnabled(previousDeploy) && deployEnabled(desired[pair.NetworkName].Deploy)
		if rootBecameTrue || perNetworkDeployBecameTrue || deploySelected(plan, pair.NetworkName, desired[pair.NetworkName]) && (slices.Contains(createNames, pair.NetworkName) || definitionUpdated[pair.NetworkName] || changes[pair.NetworkName].VRFChange || changes[pair.NetworkName].Replace || writePairExists(writePairs, pair.NetworkName, pair.SwitchID)) {
			targets[pair.NetworkName] = append(targets[pair.NetworkName], pair)
		}
	}
	retryOnly := make(map[deployment.AttachmentPair]bool)
	retryAllocations := make(map[string]int64)
	for _, retryPair := range storedRetryPairs {
		key := networkPairKey(retryPair.NetworkName, retryPair.SwitchID)
		pair, desiredPair := desiredPairs[key]
		if !desiredPair || !deploySelected(plan, pair.NetworkName, desired[pair.NetworkName]) || !networkRetryPairAttached(currentPairs, pair) {
			continue
		}
		name := pair.NetworkName
		allocation := refreshedValues[name].NetworkId
		if retryPair.NetworkID > 0 && !replace[name] {
			if !isKnownInt64(allocation) || allocation.ValueInt64() != retryPair.NetworkID {
				return postMutationFailure(fmt.Errorf("Network %q on switch %q changed allocation identity before deployment retry", name, pair.SwitchID))
			}
			retryAllocations[name] = retryPair.NetworkID
		}
		selection := targets[name]
		if isKnownInt64(allocation) && currentPairs[key].Value.AttachState.ValueString() == "inProgress" &&
			!slices.ContainsFunc(selection, func(selected networkAttachmentIdentity) bool { return selected.SwitchID == pair.SwitchID }) {
			retryOnly[deployment.AttachmentPair{Name: name, SwitchID: pair.SwitchID}] = true
		}
		targets[name] = appendUniqueNetworkPair(selection, pair)
	}
	deployPhaseStarted = true
	if len(targets) > 0 {
		allocations := make(map[string]int64, len(targets))
		for name := range targets {
			if id := refreshedValues[name].NetworkId; isKnownInt64(id) {
				allocations[name] = id.ValueInt64()
			}
		}
		maps.Copy(allocations, retryAllocations)
		failures, incomplete, warnings := r.runNetworkDeployGroups(ctx, fabricName, targets, false, warningState, allocations, retryOnly)
		operationWarnings = append(operationWarnings, warnings...)
		retry.Pairs = incomplete
		if err := errors.Join(failures...); err != nil {
			refreshed, _, refreshErr := r.refreshNetworksAfterMutationWithFabric(ctx, fabric, *refreshed, *selectorRecord)
			if refreshErr == nil && refreshed != nil {
				refreshErr = restoreConfirmedNetworkAttachmentIntent(ctx, refreshed, desired)
			}
			return refreshed, withNetworkWarnings(operationWarnings, errors.Join(err, refreshErr))
		}
	} else {
		retry.Pairs = nil
	}
	refreshed, _, err = r.refreshNetworksAfterMutationWithFabric(ctx, fabric, *refreshed, *selectorRecord)
	if err == nil && refreshed != nil {
		if err := restoreConfirmedNetworkAttachmentIntent(ctx, refreshed, desired); err != nil {
			return refreshed, withNetworkWarnings(operationWarnings, err)
		}
		refreshedValues, valueErr := terraformNetworkValues(ctx, *refreshed)
		if valueErr == nil {
			refreshedPairs, pairErr := r.resolveNetworkAttachments(ctx, fabricName, refreshedValues, true, *selectorRecord)
			if pairErr == nil {
				*selectorRecord = authoritativeSelectorIdentityRecord(refreshedPairs)
			}
		}
	}
	return refreshed, withNetworkWarnings(operationWarnings, err)
}

// A retry needs the exact attachment to still be present. A deployed row can
// predate the failed intent, so only the runner can establish completion.
func networkRetryPairAttached(observed map[string]networkAttachmentIdentity, expected networkAttachmentIdentity) bool {
	key := networkPairKey(expected.NetworkName, expected.SwitchID)
	pair, found := observed[key]
	return found && pair.NetworkName == expected.NetworkName && pair.SwitchID == expected.SwitchID &&
		isKnownBool(pair.Value.Attached) && pair.Value.Attached.ValueBool()
}

func (r *networksResource) recoverNetworkClearThenWrite(ctx context.Context, fabricName string, pair networkAttachmentIdentity, previous AttachmentsValue, desiredPayload map[string]any, vlan *int64, rows map[string]networkAttachmentRow, readErr, writeErr error) error {
	var mutationErr *networkAttachmentWriteError
	key := networkPairKey(pair.NetworkName, pair.SwitchID)
	matchedWriteError := errors.As(writeErr, &mutationErr)
	if matchedWriteError && mutationErr.Results.Successes[key] {
		if readErr != nil {
			return errors.Join(writeErr, fmt.Errorf("clear-then-write outcome could not be observed: %w", readErr))
		}
		row, found := exactNetworkAttachmentRow(rows, pair)
		if !found {
			return errors.Join(writeErr, fmt.Errorf("clear-then-write outcome did not match the exact attachment readback"))
		}
		if networkAttachmentRowMatchesPayload(row, pair, vlan, desiredPayload) {
			if mutationErr.Results.Duplicates[key] || hasNetworkResultIssuesExcept(mutationErr.Results, key) {
				return writeErr
			}
			return nil
		}
		clearedPayload := maps.Clone(desiredPayload)
		clearedPayload["interfaces"] = []map[string]any{}
		if networkAttachmentRowMatchesPayload(row, pair, vlan, clearedPayload) {
			return r.restoreNetworkAttachment(ctx, fabricName, pair, previous, vlan, writeErr)
		}
		// A success for this requested identity is authoritative even when the
		// response also contains unrelated or otherwise inconsistent rows.
		// Preserve the response error, but never restore over a confirmed final
		// write or mutate a row that does not match either known payload.
		return errors.Join(writeErr, fmt.Errorf("clear-then-write outcome did not match the exact attachment readback"))
	}
	ambiguous := matchedWriteError && mutationErr.AmbiguousPairs[key]
	if ambiguous {
		if readErr != nil {
			return errors.Join(writeErr, fmt.Errorf("clear-then-write outcome could not be observed: %w", readErr))
		}
		row, found := exactNetworkAttachmentRow(rows, pair)
		if !found {
			return errors.Join(writeErr, fmt.Errorf("clear-then-write outcome is inconclusive because exact attachment readback was absent or mismatched"))
		}
		if networkAttachmentRowMatchesPayload(row, pair, vlan, desiredPayload) {
			if matchedWriteError && (mutationErr.Results.Duplicates[key] || hasNetworkResultIssuesExcept(mutationErr.Results, key)) {
				return writeErr
			}
			return nil
		}
		clearedPayload := maps.Clone(desiredPayload)
		clearedPayload["interfaces"] = []map[string]any{}
		if networkAttachmentRowMatchesPayload(row, pair, vlan, clearedPayload) {
			return r.restoreNetworkAttachment(ctx, fabricName, pair, previous, vlan, writeErr)
		}
		return errors.Join(writeErr, fmt.Errorf("clear-then-write outcome is inconclusive; attachment was not restored"))
	}
	return r.restoreNetworkAttachment(ctx, fabricName, pair, previous, vlan, writeErr)
}

func hasNetworkResultIssuesExcept(collection networkResultCollection, identity string) bool {
	// An undecodable response has no decoded result items to contradict
	// an exact readback. Retain any actual conflicting response identities.
	if len(collection.Unexpected) > 0 {
		return true
	}
	for key := range collection.Failures {
		if key != identity {
			return true
		}
	}
	for key := range collection.Duplicates {
		if key != identity {
			return true
		}
	}
	for _, key := range collection.Missing {
		if key != identity {
			return true
		}
	}
	return false
}

func exactNetworkAttachmentRow(rows map[string]networkAttachmentRow, pair networkAttachmentIdentity) (networkAttachmentRow, bool) {
	if len(rows) != 1 {
		return networkAttachmentRow{}, false
	}
	row, found := rows[pair.SwitchID]
	if !found || row.NetworkName != pair.NetworkName || row.SwitchID != pair.SwitchID {
		return networkAttachmentRow{}, false
	}
	return row, true
}

func networkAttachmentRowMatchesPayload(row networkAttachmentRow, pair networkAttachmentIdentity, vlan *int64, payload map[string]any) bool {
	if row.NetworkName != pair.NetworkName || row.SwitchID != pair.SwitchID || row.Attached == nil || !*row.Attached {
		return false
	}
	if vlan != nil && (row.VLAN == nil || *row.VLAN != *vlan) {
		return false
	}
	observed, err := row.toTerraformValue()
	return err == nil && attachmentMatchesPayload(observed, payload)
}

func (r *networksResource) restoreNetworkAttachment(ctx context.Context, fabricName string, pair networkAttachmentIdentity, previous AttachmentsValue, vlan *int64, cause error) error {
	payload, err := networkAttachmentPayload(ctx, pair.NetworkName, pair.SwitchID, vlan, previous, true)
	if err != nil {
		return errors.Join(cause, fmt.Errorf("pre-clear attachment could not be encoded: %w", err))
	}
	writeErr := r.writeNetworkAttachments(ctx, fabricName, []map[string]any{payload}, map[string]networkAttachmentIdentity{networkPairKey(pair.NetworkName, pair.SwitchID): pair})
	rows, readErr := r.queryNetworkAttachments(ctx, fabricName, pair.NetworkName, []string{pair.SwitchID})
	if readErr != nil {
		return errors.Join(cause, fmt.Errorf("pre-clear attachment restore readback failed: %w", readErr), writeErr)
	}
	row, found := exactNetworkAttachmentRow(rows, pair)
	if !found {
		return errors.Join(cause, fmt.Errorf("pre-clear attachment restore readback was absent"), writeErr)
	}
	if !networkAttachmentRowMatchesPayload(row, pair, vlan, payload) {
		return errors.Join(cause, fmt.Errorf("pre-clear attachment restore was not confirmed"), writeErr)
	}
	if writeErr != nil {
		return errors.Join(cause, fmt.Errorf("pre-clear attachment restore returned an error despite matching readback: %w", writeErr))
	}
	return cause
}

func attachmentMatchesPayload(observed AttachmentsValue, payload map[string]any) bool {
	interfaces, _ := payload["interfaces"].([]map[string]any)
	expectedModes := make(map[string]string, len(interfaces))
	expectedNative := make(map[string]struct{})
	for _, intf := range interfaces {
		port, _ := intf["interfaceRange"].(string)
		mode, _ := intf["mode"].(string)
		if port == "" || mode == "" {
			return false
		}
		expectedModes[port] = mode
		if native, _ := intf["nativeVlan"].(bool); native {
			expectedNative[port] = struct{}{}
		}
	}
	if !reflect.DeepEqual(expectedModes, networkPortModes(observed)) {
		return false
	}
	observedNative := make(map[string]struct{})
	if ports, known := setStrings(observed.NativeVlanPorts); known {
		for _, port := range ports {
			expanded, err := expandNetworkInterfaceRange(port)
			if err != nil {
				return false
			}
			for _, canonical := range expanded {
				observedNative[canonical] = struct{}{}
			}
		}
	}
	if !reflect.DeepEqual(expectedNative, observedNative) {
		return false
	}
	if extraConfig, present := payload["extraConfig"]; present {
		value, ok := extraConfig.(string)
		if !ok || observed.FreeformConfig.IsNull() || observed.FreeformConfig.IsUnknown() || observed.FreeformConfig.ValueString() != value {
			return false
		}
	} else if isKnownString(observed.FreeformConfig) && observed.FreeformConfig.ValueString() != "" {
		return false
	}
	instance, _ := payload["instanceValues"].(map[string]any)
	if svi, present := instance["sviEnabled"]; present {
		value, ok := svi.(bool)
		if !ok || observed.SviEnabled.IsNull() || observed.SviEnabled.IsUnknown() || observed.SviEnabled.ValueBool() != value {
			return false
		}
	} else if !observed.SviEnabled.IsNull() {
		return false
	}
	for _, field := range []struct {
		name  string
		value basetypes.SetValue
	}{{"switchRouteTargetImport", observed.RouteTargetImport}, {"switchRouteTargetExport", observed.RouteTargetExport}} {
		want, present := instance[field.name]
		if !present {
			continue
		}
		wantValues, ok := want.([]string)
		if !ok {
			return false
		}
		gotValues, known := setStrings(field.value)
		if !known {
			return false
		}
		slices.Sort(wantValues)
		slices.Sort(gotValues)
		if !slices.Equal(wantValues, gotValues) {
			return false
		}
	}
	for _, field := range []struct {
		name  string
		value basetypes.SetValue
	}{{"switchRouteTargetImport", observed.RouteTargetImport}, {"switchRouteTargetExport", observed.RouteTargetExport}} {
		if _, expected := instance[field.name]; expected {
			continue
		}
		values, known := setStrings(field.value)
		if known && len(values) > 0 {
			return false
		}
	}
	return true
}

func attachmentHasPorts(value AttachmentsValue) bool {
	for _, set := range []basetypes.SetValue{value.SwitchPorts, value.AccessPorts} {
		if !set.IsNull() && !set.IsUnknown() && len(set.Elements()) > 0 {
			return true
		}
	}
	return false
}

func networkPortsDropped(previous, desired AttachmentsValue) bool {
	before := networkPortModes(previous)
	after := networkPortModes(desired)
	for port, mode := range before {
		if after[port] != mode {
			return true
		}
	}
	return false
}

func networkPortModes(value AttachmentsValue) map[string]string {
	result := make(map[string]string)
	for _, group := range []struct {
		set  basetypes.SetValue
		mode string
	}{{value.SwitchPorts, "trunk"}, {value.AccessPorts, "access"}} {
		entries, known := setStrings(group.set)
		if !known {
			continue
		}
		for _, entry := range entries {
			ports, err := expandNetworkInterfaceRange(entry)
			if err != nil {
				continue
			}
			for _, port := range ports {
				result[port] = group.mode
			}
		}
	}
	return result
}

func networksModelWithValues(ctx context.Context, fabricName string, deploy types.Bool, values map[string]NetworksValue) NetworksModel {
	model, _ := networksModelValue(ctx, fabricName, deploy, values)
	return model
}

func intValuePointer(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := value.ValueInt64()
	return &result
}

func hasDesiredNetworkPair(pairs map[string]networkAttachmentIdentity, name, switchID string) bool {
	_, ok := pairs[networkPairKey(name, switchID)]
	return ok
}

func attachmentPairChanged(desired, previous networkAttachmentIdentity) bool {
	if desired.NetworkName == "" || previous.NetworkName == "" {
		return true
	}
	return !networkAttachmentValuesEqual(desired.Value, previous.Value)
}

func networkAttachmentValuesEqual(a, b AttachmentsValue) bool {
	if !equalPortOverride(a.SwitchPorts, b.SwitchPorts) ||
		!equalPortOverride(a.AccessPorts, b.AccessPorts) ||
		!equalPortOverride(a.NativeVlanPorts, b.NativeVlanPorts) {
		return false
	}
	if a.FreeformConfig.IsUnknown() || b.FreeformConfig.IsUnknown() {
		return false
	}
	if a.FreeformConfig.IsNull() {
		if isKnownString(b.FreeformConfig) && b.FreeformConfig.ValueString() != "" {
			return false
		}
	} else if a.FreeformConfig.ValueString() != b.FreeformConfig.ValueString() {
		return false
	}
	if a.SviEnabled.IsUnknown() || b.SviEnabled.IsUnknown() {
		return false
	}
	if !a.SviEnabled.Equal(b.SviEnabled) {
		return false
	}
	if !equalRouteTargetOverride(a.RouteTargetImport, b.RouteTargetImport) || !equalRouteTargetOverride(a.RouteTargetExport, b.RouteTargetExport) {
		return false
	}
	return true
}

func equalPortOverride(desired, current basetypes.SetValue) bool {
	if desired.IsUnknown() || current.IsUnknown() {
		return false
	}
	if desired.IsNull() {
		return currentPortSetEmpty(current)
	}
	entries, known := setStrings(desired)
	if known && len(entries) == 0 {
		return currentPortSetEmpty(current)
	}
	return equivalentNetworkPortSets(desired, current)
}

func currentPortSetEmpty(value basetypes.SetValue) bool {
	entries, known := setStrings(value)
	return known && len(entries) == 0 || value.IsNull()
}

func equalRouteTargetOverride(desired, current basetypes.SetValue) bool {
	if desired.IsUnknown() || current.IsUnknown() {
		return false
	}
	if desired.IsNull() {
		values, known := setStrings(current)
		return !known || len(values) == 0
	}
	values, known := setStrings(desired)
	if known && len(values) == 0 {
		currentValues, currentKnown := setStrings(current)
		return current.IsNull() || currentKnown && len(currentValues) == 0
	}
	return sameSet(desired, current)
}

func setIsConfigured(value basetypes.SetValue) bool { return !value.IsNull() && !value.IsUnknown() }

func preserveAttachmentNulls(desired, current AttachmentsValue) AttachmentsValue {
	if desired.SwitchPorts.IsUnknown() {
		desired.SwitchPorts = current.SwitchPorts
	}
	if desired.AccessPorts.IsUnknown() {
		desired.AccessPorts = current.AccessPorts
	}
	if desired.NativeVlanPorts.IsUnknown() {
		desired.NativeVlanPorts = current.NativeVlanPorts
	}
	if desired.FreeformConfig.IsUnknown() {
		desired.FreeformConfig = current.FreeformConfig
	}
	if desired.SviEnabled.IsUnknown() {
		desired.SviEnabled = current.SviEnabled
	}
	if desired.RouteTargetImport.IsUnknown() {
		desired.RouteTargetImport = current.RouteTargetImport
	}
	if desired.RouteTargetExport.IsUnknown() {
		desired.RouteTargetExport = current.RouteTargetExport
	}
	return desired
}

func sameSet(a, b basetypes.SetValue) bool {
	left, leftKnown := setStrings(a)
	right, rightKnown := setStrings(b)
	if !leftKnown || !rightKnown {
		return !leftKnown && !rightKnown
	}
	slices.Sort(left)
	slices.Sort(right)
	return slices.Equal(left, right)
}

func pairNeedsNetworkWrite(desired, current networkAttachmentIdentity) bool {
	if current.NetworkName == "" {
		return true
	}
	effective := preserveAttachmentNulls(desired.Value, current.Value)
	return !networkAttachmentValuesEqual(effective, current.Value) || !isKnownBool(current.Value.Attached) || !current.Value.Attached.ValueBool()
}

func writePairExists(pairs map[string]networkAttachmentIdentity, name, switchID string) bool {
	_, ok := pairs[networkPairKey(name, switchID)]
	return ok
}

func appendUniqueNetworkPair(pairs []networkAttachmentIdentity, pair networkAttachmentIdentity) []networkAttachmentIdentity {
	for _, existing := range pairs {
		if existing.SwitchID == pair.SwitchID && existing.NetworkName == pair.NetworkName {
			return pairs
		}
	}
	return append(pairs, pair)
}

func (r *networksResource) deleteNetworks(ctx context.Context, state NetworksModel, identities networkSelectorIdentityRecord) (*NetworksModel, error) {
	fabricName := state.FabricName.ValueString()
	values, err := terraformNetworkValues(ctx, state)
	if err != nil {
		return nil, err
	}
	names := slices.Sorted(maps.Keys(values))
	owned := make(map[string]networkDefinitionResponse)
	allRows := make(map[string]map[string]networkAttachmentRow)
	var warnings []string
	for _, name := range names {
		definition, _, found, err := r.readNetworkDefinition(ctx, fabricName, name)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		if definition.NetworkName != name {
			if strings.EqualFold(definition.NetworkName, name) {
				warnings = append(warnings, (&networkForeignCaseTwin{Managed: name, Remote: definition.NetworkName}).Error())
				continue
			}
			return nil, fmt.Errorf("Network %q lookup returned unexpected Network %q", name, definition.NetworkName)
		}
		owned[name] = definition
		rows, err := r.queryNetworkAttachments(ctx, fabricName, name, nil)
		if err != nil {
			return nil, err
		}
		allRows[name] = rows
		previousAttachments, err := terraformAttachmentValues(ctx, values[name])
		if err != nil {
			return nil, err
		}
		for switchID, row := range rows {
			if !networkPeerRowClassified(name, row, identities, previousAttachments) {
				return nil, fmt.Errorf("Network %q has unclassified peer-bearing attachment row %q/%q; delete is blocked", name, switchID, row.PeerSwitchID)
			}
		}
	}
	var detachPayloads []map[string]any
	cleanupTargets := make(map[string][]networkAttachmentIdentity)
	for _, name := range names {
		for _, switchID := range slices.Sorted(maps.Keys(allRows[name])) {
			row := allRows[name][switchID]
			attached := row.Attached != nil && *row.Attached
			if attached {
				detachPayloads = append(detachPayloads, networkDetachPayload(name, switchID, row.VLAN))
			}
			if attached || row.Status != "notApplicable" {
				cleanupTargets[name] = append(cleanupTargets[name], networkAttachmentIdentity{NetworkName: name, VRFName: owned[name].VrfName, Selector: switchID, SwitchID: switchID})
			}
		}
	}
	warningState := r.collectNetworkVRFWarningState(ctx, fabricName, cleanupTargets)
	cleanupAlreadyRun := false
	if len(detachPayloads) > 0 {
		expected := make(map[string]networkAttachmentIdentity, len(detachPayloads))
		attempted := make(map[string]struct{}, len(detachPayloads))
		for _, payload := range detachPayloads {
			name, switchID := payload["networkName"].(string), payload["switchId"].(string)
			key := networkPairKey(name, switchID)
			attempted[key] = struct{}{}
			for _, pair := range cleanupTargets[name] {
				if pair.SwitchID == switchID {
					expected[key] = pair
					break
				}
			}
		}
		if err := r.writeNetworkAttachments(ctx, fabricName, detachPayloads, expected); err != nil {
			acceptedCleanup := make(map[string][]networkAttachmentIdentity)
			var confirmationErrors []error
			confirmedAll := false
			var writeError *networkAttachmentWriteError
			confirmed := make(map[string]bool)
			if errors.As(err, &writeError) {
				confirmed = maps.Clone(writeError.Results.Successes)
				if len(writeError.AmbiguousPairs) > 0 {
					ambiguousTargets := make(map[string]networkAttachmentIdentity, len(writeError.AmbiguousPairs))
					for key := range writeError.AmbiguousPairs {
						if pair, ok := expected[key]; ok {
							ambiguousTargets[key] = pair
						}
					}
					readConfirmed, readErrors := r.confirmNetworkDetaches(ctx, fabricName, ambiguousTargets)
					maps.Copy(confirmed, readConfirmed)
					confirmationErrors = append(confirmationErrors, readErrors...)
					confirmedAll = !hasExplicitNetworkResultIssues(writeError.Results) && len(confirmed) == len(expected) && len(confirmationErrors) == 0
				}
			}
			for _, targets := range cleanupTargets {
				for _, pair := range targets {
					key := networkPairKey(pair.NetworkName, pair.SwitchID)
					_, wasAttempted := attempted[key]
					if !wasAttempted || confirmed[key] {
						acceptedCleanup[pair.NetworkName] = append(acceptedCleanup[pair.NetworkName], pair)
					}
				}
			}
			var cleanupErrors []error
			if len(acceptedCleanup) > 0 {
				failures, _, pendingVRFWarnings := r.runNetworkDeployGroups(ctx, fabricName, acceptedCleanup, true, warningState, nil, nil)
				warnings = append(warnings, pendingVRFWarnings...)
				cleanupErrors = append(cleanupErrors, failures...)
			}
			if !confirmedAll || len(cleanupErrors) > 0 || len(confirmationErrors) > 0 {
				refreshed, _, refreshErr := r.refreshNetworksAfterMutation(ctx, state, identities)
				return refreshed, withNetworkWarnings(warnings, errors.Join(fmt.Errorf("Network detach failed: %w", err), errors.Join(cleanupErrors...), errors.Join(confirmationErrors...), refreshErr))
			}
			cleanupAlreadyRun = true
		}
	}
	if len(cleanupTargets) > 0 && !cleanupAlreadyRun {
		failures, _, pendingVRFWarnings := r.runNetworkDeployGroups(ctx, fabricName, cleanupTargets, true, warningState, nil, nil)
		warnings = append(warnings, pendingVRFWarnings...)
		if err := errors.Join(failures...); err != nil {
			refreshed, _, refreshErr := r.refreshNetworksAfterMutation(ctx, state, identities)
			return refreshed, withNetworkWarnings(warnings, errors.Join(err, refreshErr))
		}
	}
	removeNames := make([]string, 0, len(owned))
	for _, name := range names {
		if _, exists := owned[name]; exists {
			removeNames = append(removeNames, name)
		}
	}
	if len(removeNames) == 0 {
		return nil, withNetworkWarnings(warnings, nil)
	}
	confirmedAbsent, removeErr := r.removeNetworkDefinitions(ctx, fabricName, removeNames)
	if removeErr != nil {
		var removeWarnings []string
		removeErr, removeWarnings = unwrapNetworkWarnings(removeErr)
		warnings = append(warnings, removeWarnings...)
		if removeErr != nil {
			refreshed, refreshErr := r.refreshNetworksAfterRemovalError(ctx, state, nil, confirmedAbsent, identities)
			return refreshed, withNetworkWarnings(warnings, errors.Join(removeErr, refreshErr))
		}
	}
	return nil, withNetworkWarnings(warnings, nil)
}

const networkAttachmentPageSize = 500

type networkFabricResponse struct {
	Name       string `json:"name"`
	Category   string `json:"category"`
	Management struct {
		Type string `json:"type"`
	} `json:"management"`
}

type networkDefinitionResponse struct {
	NDFCNetworksValue
	L2Data         networkDefinitionL2Data `json:"l2Data"`
	NetworkStatus  string                  `json:"networkStatus"`
	MulticastGroup *string                 `json:"multicastGroup"`
}

type networkDefinitionL2Data struct {
	NDFCL2DataValue
	FabricData struct {
		MulticastGroup *string `json:"multicastGroup"`
	} `json:"fabricData"`
}

type networkAttachmentEnvelope struct {
	Attachments *[]networkAttachmentRow `json:"attachments"`
	Meta        *networkAttachmentMeta  `json:"meta"`
	Metadata    *networkAttachmentMeta  `json:"metadata"`
}

type networkAttachmentFabricMismatch struct {
	name, switchID, reportedFabric, expectedFabric string
}

func (e *networkAttachmentFabricMismatch) Error() string {
	return fmt.Sprintf("Network %q attachment on switch %q returned switch fabric %q, expected %q", e.name, e.switchID, e.reportedFabric, e.expectedFabric)
}

type networkAttachmentMeta struct {
	Counts *networkWireAttachmentCounts `json:"counts"`
}

type networkWireAttachmentCounts struct {
	Total     *int `json:"total"`
	Remaining *int `json:"remaining"`
}

type networkAttachmentCounts struct {
	Total     int
	Remaining int
}

type networkAttachmentRow struct {
	NetworkName    string                     `json:"networkName"`
	SwitchID       string                     `json:"switchId"`
	SwitchFabric   string                     `json:"switchFabricName"`
	NetworkID      *int64                     `json:"networkId"`
	PeerSwitchID   string                     `json:"peerSwitchId"`
	Attached       *bool                      `json:"attach"`
	Status         string                     `json:"status"`
	SwitchName     string                     `json:"switchName"`
	VLAN           *int64                     `json:"vlanId"`
	FreeformConfig *string                    `json:"extraConfig"`
	InstanceValues networkAttachmentInstances `json:"instanceValues"`
	Interfaces     []networkAttachmentPort    `json:"interfaces"`
	ErrorMessage   string                     `json:"errorMessage"`
}

type networkAttachmentInstances struct {
	SVIEnabled        *bool    `json:"sviEnabled"`
	RouteTargetImport []string `json:"switchRouteTargetImport"`
	RouteTargetExport []string `json:"switchRouteTargetExport"`
}

type networkAttachmentPort struct {
	Mode           string `json:"mode"`
	InterfaceRange string `json:"interfaceRange"`
	NativeVLAN     *bool  `json:"nativeVlan"`
}

func (r *networksResource) readNetworkFabric(ctx context.Context, fabricName string) (networkFabricResponse, error) {
	var fabric networkFabricResponse
	fabricAPI := api.NewFabricAPI(r.manageClient.ApiClient, ndapi.DefaultFabric)
	fabricAPI.FabricName = url.PathEscape(fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := fabricAPI.Get(opts.Mods(nil)...)
	if err != nil {
		return fabric, fmt.Errorf("fabric %q lookup failed: %w", fabricName, err)
	}
	if err := json.Unmarshal(response, &fabric); err != nil {
		return fabric, fmt.Errorf("fabric %q response was malformed", fabricName)
	}
	if err := validateNetworkFabricResponse(fabric, fabricName); err != nil {
		return fabric, err
	}
	return fabric, nil
}

func validateNetworkFabricResponse(fabric networkFabricResponse, fabricName string) error {
	if fabric.Name != fabricName || fabric.Category != "fabric" {
		return fmt.Errorf("fabric %q is not a standalone fabric", fabricName)
	}
	if fabric.Management.Type != "vxlanIbgp" && fabric.Management.Type != "vxlanEbgp" {
		return fmt.Errorf("fabric %q has unsupported management type %q", fabricName, fabric.Management.Type)
	}
	return nil
}

func (r *networksResource) readNetworkDefinition(ctx context.Context, fabricName, name string) (networkDefinitionResponse, []byte, bool, error) {
	var definition networkDefinitionResponse
	client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName).Definition(name)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	response, err := client.Get(opts.Mods(nil)...)
	err = ndapi.ClassifyRequestError(http.MethodGet, client.GetUrl(), response, err)
	if errors.Is(err, ndapi.ErrNotFound) {
		return definition, nil, false, nil
	}
	if err != nil {
		return definition, nil, false, fmt.Errorf("Network %q read failed: %w", name, err)
	}
	if err := json.Unmarshal(response, &definition); err != nil {
		return definition, nil, false, fmt.Errorf("Network %q response was malformed", name)
	}
	if definition.FabricName != fabricName || definition.NetworkName == "" {
		return definition, nil, false, fmt.Errorf("Network %q response identity did not match the requested fabric", name)
	}
	return definition, response, true, nil
}

func (r *networksResource) queryNetworkAttachments(ctx context.Context, fabricName, networkName string, switchIDs []string) (map[string]networkAttachmentRow, error) {
	rows, err := r.queryNetworkAttachmentRows(ctx, fabricName, []string{networkName}, switchIDs, nil)
	if err != nil {
		return nil, err
	}
	result := make(map[string]networkAttachmentRow, len(rows))
	for pair, row := range rows {
		result[pair.SwitchID] = row
	}
	return result, nil
}

func (r *networksResource) queryNetworkAttachmentRows(ctx context.Context, fabricName string, names, switchIDs []string, guard *ndapi.LockGuard) (map[deployment.AttachmentPair]networkAttachmentRow, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("Network attachment query requires an exact name scope")
	}
	query := map[string]any{"networkNames": names}
	label := "Network"
	if len(names) == 1 {
		label = fmt.Sprintf("Network %q", names[0])
	}
	expectedNames := make(map[string]bool, len(names))
	for _, name := range names {
		expectedNames[name] = true
	}
	expectedSwitches := make(map[string]struct{}, len(switchIDs))
	if len(switchIDs) > 0 {
		query["switchIds"] = switchIDs
		for _, switchID := range switchIDs {
			expectedSwitches[switchID] = struct{}{}
		}
	}
	payload, err := json.Marshal(query)
	if err != nil {
		return nil, fmt.Errorf("%s attachment query payload could not be encoded", label)
	}
	client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	rows := make(map[deployment.AttachmentPair]networkAttachmentRow)
	offset, total := 0, -1
	for {
		request := client.AttachmentQuery(offset, networkAttachmentPageSize)
		var response []byte
		var requestErr error
		if guard == nil {
			result, err := request.Post(payload, &opts)
			response, requestErr = []byte(result.Raw), err
		} else {
			result, err := request.PostWithDeployLock(guard, payload, &opts)
			response, requestErr = []byte(result.Raw), err
		}
		requestErr = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), response, requestErr)
		if requestErr != nil {
			if guard != nil {
				return nil, deployment.AttachmentRequestError(label+" attachment query failed", requestErr)
			}
			return nil, fmt.Errorf("%s attachment query failed: %w", label, requestErr)
		}
		var envelope networkAttachmentEnvelope
		if err := json.Unmarshal(response, &envelope); err != nil || envelope.Attachments == nil {
			return nil, fmt.Errorf("%s attachment query response was malformed", label)
		}
		counts, err := networkCounts(envelope.Meta, envelope.Metadata)
		if err != nil {
			return nil, fmt.Errorf("%s attachment query pagination was invalid: %w", label, err)
		}
		if total == -1 {
			total = counts.Total
		} else if total != counts.Total {
			return nil, fmt.Errorf("%s attachment query total changed during pagination", label)
		}
		for _, row := range *envelope.Attachments {
			if !expectedNames[row.NetworkName] || row.SwitchID == "" {
				return nil, fmt.Errorf("%s attachment query returned an unexpected identity", label)
			}
			if row.SwitchFabric != "" && row.SwitchFabric != fabricName {
				return nil, &networkAttachmentFabricMismatch{
					name: row.NetworkName, switchID: row.SwitchID,
					reportedFabric: row.SwitchFabric, expectedFabric: fabricName,
				}
			}
			if len(expectedSwitches) > 0 {
				if _, expected := expectedSwitches[row.SwitchID]; !expected {
					return nil, fmt.Errorf("%s attachment query returned unexpected switch %q", label, row.SwitchID)
				}
			}
			pair := deployment.AttachmentPair{Name: row.NetworkName, SwitchID: row.SwitchID}
			if _, exists := rows[pair]; exists {
				if len(names) == 1 {
					return nil, fmt.Errorf("%s attachment query returned duplicate switch %q", label, pair.SwitchID)
				}
				return nil, fmt.Errorf("%s attachment query returned duplicate pair %s", label, pair)
			}
			rows[pair] = row
		}
		offset += len(*envelope.Attachments)
		if offset > total || counts.Remaining != total-offset {
			return nil, fmt.Errorf("%s attachment query counts did not match returned rows", label)
		}
		if counts.Remaining == 0 {
			return rows, nil
		}
		if len(*envelope.Attachments) == 0 || offset >= total {
			return nil, fmt.Errorf("%s attachment query did not make pagination progress", label)
		}
	}
}

func networkCounts(meta, metadata *networkAttachmentMeta) (networkAttachmentCounts, error) {
	var selected *networkWireAttachmentCounts
	if meta != nil {
		selected = meta.Counts
	}
	if metadata != nil {
		if selected != nil && metadata.Counts != nil && !equalNetworkAttachmentCounts(selected, metadata.Counts) {
			return networkAttachmentCounts{}, fmt.Errorf("meta and metadata counts disagree")
		}
		if selected == nil {
			selected = metadata.Counts
		}
	}
	if selected == nil || selected.Total == nil || selected.Remaining == nil || *selected.Total < 0 || *selected.Remaining < 0 || *selected.Remaining > *selected.Total {
		return networkAttachmentCounts{}, fmt.Errorf("counts are missing or invalid")
	}
	return networkAttachmentCounts{Total: *selected.Total, Remaining: *selected.Remaining}, nil
}

func equalNetworkAttachmentCounts(a, b *networkWireAttachmentCounts) bool {
	return a.Total != nil && a.Remaining != nil && b.Total != nil && b.Remaining != nil &&
		*a.Total == *b.Total && *a.Remaining == *b.Remaining
}

func (row networkAttachmentRow) toTerraformValue() (AttachmentsValue, error) {
	var result AttachmentsValue
	base := NDFCAttachmentsValue{
		NetworkName: row.NetworkName, SwitchId: row.SwitchID, PeerSwitchId: row.PeerSwitchID,
		Attached: row.Attached, AttachState: row.Status, SwitchName: row.SwitchName,
		Vlan: row.VLAN,
		InstanceValues: NDFCInstanceValuesValue{
			SviEnabled:        row.InstanceValues.SVIEnabled,
			RouteTargetImport: row.InstanceValues.RouteTargetImport,
			RouteTargetExport: row.InstanceValues.RouteTargetExport,
		},
	}
	for _, intf := range row.Interfaces {
		portSet, err := expandNetworkInterfaceRange(intf.InterfaceRange)
		if err != nil {
			return result, err
		}
		switch intf.Mode {
		case "trunk":
			base.SwitchPorts = append(base.SwitchPorts, portSet...)
			if intf.NativeVLAN != nil && *intf.NativeVLAN {
				base.NativeVlanPorts = append(base.NativeVlanPorts, portSet...)
			}
		case "access":
			base.AccessPorts = append(base.AccessPorts, portSet...)
		default:
			return result, fmt.Errorf("Network %q switch %q returned unsupported interface mode %q", row.NetworkName, row.SwitchID, intf.Mode)
		}
	}
	if diagnostics := result.SetValue(&base); diagnostics.HasError() {
		return result, fmt.Errorf("Network %q switch %q attachment values were malformed", row.NetworkName, row.SwitchID)
	}
	// The generated decoder treats an empty string as null. ND returns an
	// explicit empty value for cleared and default attachment configuration.
	if row.FreeformConfig != nil {
		result.FreeformConfig = types.StringValue(*row.FreeformConfig)
	}
	result.state = attr.ValueStateKnown
	return result, nil
}

func expandNetworkInterfaceRange(value string) ([]string, error) {
	port, err := parseEthernetPort(value)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, port.Last-port.First+1)
	for number := port.First; number <= port.Last; number++ {
		result = append(result, fmt.Sprintf("Ethernet%d/%d", port.Slot, number))
	}
	slices.Sort(result)
	return result, nil
}

func setStringSet(values []string) (basetypes.SetValue, error) {
	slices.Sort(values)
	values = slices.Compact(values)
	if len(values) == 0 {
		return types.SetNull(types.StringType), nil
	}
	entries := make([]attr.Value, len(values))
	for index, value := range values {
		entries[index] = types.StringValue(value)
	}
	result, diagnostics := types.SetValue(types.StringType, entries)
	if diagnostics.HasError() {
		return types.SetNull(types.StringType), fmt.Errorf("string set could not be encoded")
	}
	return result, nil
}

type networkForeignCaseTwin struct {
	Managed string
	Remote  string
}

func (e *networkForeignCaseTwin) Error() string {
	return fmt.Sprintf("managed Network %q is absent and foreign case-variant Network %q exists", e.Managed, e.Remote)
}

type networkForeignCaseWarnings struct{ Messages []string }

func (e *networkForeignCaseWarnings) Error() string { return strings.Join(e.Messages, "; ") }

type networkWarningsResult struct {
	Messages []string
	Cause    error
}

type networkWarningFilteredError struct {
	message string
	cause   error
}

func (e *networkWarningFilteredError) Error() string { return e.message }
func (e *networkWarningFilteredError) Unwrap() error { return e.cause }

func (e *networkWarningsResult) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return strings.Join(e.Messages, "; ")
}

func (e *networkWarningsResult) Unwrap() error { return e.Cause }

func withNetworkWarnings(warnings []string, cause error) error {
	if len(warnings) == 0 {
		return cause
	}
	slices.Sort(warnings)
	warnings = slices.Compact(warnings)
	return &networkWarningsResult{Messages: warnings, Cause: cause}
}

func unwrapNetworkWarnings(err error) (error, []string) {
	if err == nil {
		return nil, nil
	}
	if warnings, ok := err.(*networkWarningsResult); ok {
		cause, nested := unwrapNetworkWarnings(warnings.Cause)
		return cause, append(append([]string(nil), warnings.Messages...), nested...)
	}
	if multiple, ok := err.(interface{ Unwrap() []error }); ok {
		var causes []error
		var messages []string
		for _, child := range multiple.Unwrap() {
			cause, childMessages := unwrapNetworkWarnings(child)
			messages = append(messages, childMessages...)
			if cause != nil {
				causes = append(causes, cause)
			}
		}
		return errors.Join(causes...), messages
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		cause, messages := unwrapNetworkWarnings(wrapped.Unwrap())
		if cause == nil {
			return nil, messages
		}
		if len(messages) > 0 {
			return &networkWarningFilteredError{message: err.Error(), cause: cause}, messages
		}
		return err, nil
	}
	return err, nil
}

func (r *networksResource) readNetworks(ctx context.Context, state NetworksModel, identities ...networkSelectorIdentityRecord) (*NetworksModel, bool, error) {
	model, remove, warnings, err := r.readNetworksCollect(ctx, state, identities...)
	if err != nil {
		return nil, false, err
	}
	if len(warnings) > 0 {
		return model, remove, &networkForeignCaseWarnings{Messages: warnings}
	}
	return model, remove, nil
}

func (r *networksResource) readNetworksCollect(ctx context.Context, state NetworksModel, identities ...networkSelectorIdentityRecord) (*NetworksModel, bool, []string, error) {
	if state.FabricName.IsNull() || state.FabricName.IsUnknown() {
		return nil, false, nil, fmt.Errorf("fabric_name must be known when reading nd_networks")
	}
	fabricName := state.FabricName.ValueString()
	fabric, err := r.readNetworkFabric(ctx, fabricName)
	if err != nil {
		return nil, false, nil, err
	}
	previous, err := terraformNetworkValues(ctx, state)
	if err != nil {
		return nil, false, nil, err
	}
	refreshed := make(map[string]NetworksValue, len(previous))
	var warnings []string
	for _, name := range slices.Sorted(maps.Keys(previous)) {
		value, _, found, err := r.readNetworkSnapshot(ctx, fabricName, fabric.Management.Type, name, previous[name], identities...)
		if err != nil {
			var twin *networkForeignCaseTwin
			if errors.As(err, &twin) {
				warnings = append(warnings, twin.Error())
				continue
			}
			return nil, false, nil, err
		}
		if !found {
			continue
		}
		refreshed[name] = value
	}
	model, err := networksModelValue(ctx, fabricName, state.Deploy, refreshed)
	if err != nil {
		return nil, false, nil, err
	}
	return &model, len(previous) > 0 && len(refreshed) == 0, warnings, nil
}

// readNetworksConservative refreshes names independently. A failed read keeps
// that name with computed fields unknown so Terraform does not forget a
// resource that may still exist, while an exact foreign case twin is omitted.
func (r *networksResource) readNetworksConservative(ctx context.Context, fabric networkFabricResponse, state NetworksModel, identities ...networkSelectorIdentityRecord) (*NetworksModel, bool, error) {
	if state.FabricName.IsNull() || state.FabricName.IsUnknown() {
		return nil, false, fmt.Errorf("fabric_name must be known when reading nd_networks")
	}
	fabricName := state.FabricName.ValueString()
	if err := validateNetworkFabricResponse(fabric, fabricName); err != nil {
		return nil, false, err
	}
	previous, err := terraformNetworkValues(ctx, state)
	if err != nil {
		return nil, false, err
	}
	refreshed := make(map[string]NetworksValue, len(previous))
	var readErrors []error
	for _, name := range slices.Sorted(maps.Keys(previous)) {
		value, _, found, readErr := r.readNetworkSnapshot(ctx, fabricName, fabric.Management.Type, name, previous[name], identities...)
		if readErr != nil {
			var twin *networkForeignCaseTwin
			if errors.As(readErr, &twin) {
				continue
			}
			fallback := previous[name]
			fallback.NetworkStatus = types.StringUnknown()
			attachments, attachmentErr := terraformAttachmentValues(ctx, fallback)
			if attachmentErr == nil {
				for selector, attachment := range attachments {
					attachment.AttachState = types.StringUnknown()
					attachments[selector] = attachment
				}
				fallback.Attachments, _ = types.MapValueFrom(ctx, AttachmentsValue{}.Type(ctx), attachments)
			}
			refreshed[name] = fallback
			readErrors = append(readErrors, fmt.Errorf("Network %q state was retained conservatively after read failure: %w", name, readErr))
			continue
		}
		if found {
			refreshed[name] = value
		}
	}
	model, err := networksModelValue(ctx, fabricName, state.Deploy, refreshed)
	if err != nil {
		return nil, false, errors.Join(err, errors.Join(readErrors...))
	}
	remove := len(previous) > 0 && len(refreshed) == 0 && len(readErrors) == 0
	return &model, remove, errors.Join(readErrors...)
}

// refreshNetworksAfterMutation always returns a conservative model after a
// mutation. If even the fabric-level refresh fails, computed attachment state
// is marked unknown so Terraform retains the actual configured identities.
func (r *networksResource) refreshNetworksAfterMutation(ctx context.Context, state NetworksModel, identities ...networkSelectorIdentityRecord) (*NetworksModel, bool, error) {
	if state.FabricName.IsNull() || state.FabricName.IsUnknown() {
		return r.refreshNetworksAfterMutationWithReadError(ctx, state, fmt.Errorf("fabric_name must be known when reading nd_networks"))
	}
	fabric, err := r.readNetworkFabric(ctx, state.FabricName.ValueString())
	if err != nil {
		return r.refreshNetworksAfterMutationWithReadError(ctx, state, err)
	}
	return r.refreshNetworksAfterMutationWithFabric(ctx, fabric, state, identities...)
}

func (r *networksResource) refreshNetworksAfterMutationWithFabric(ctx context.Context, fabric networkFabricResponse, state NetworksModel, identities ...networkSelectorIdentityRecord) (*NetworksModel, bool, error) {
	refreshed, remove, err := r.readNetworksConservative(ctx, fabric, state, identities...)
	if refreshed != nil {
		return refreshed, remove, err
	}
	return r.refreshNetworksAfterMutationWithReadError(ctx, state, err)
}

// refreshNetworksAfterRemovalError uses exact 404s from the removal that just
// failed. This refresh runs before any definition could be recreated by Update.
func (r *networksResource) refreshNetworksAfterRemovalError(ctx context.Context, state NetworksModel, fabric *networkFabricResponse, confirmedAbsent map[string]struct{}, identities networkSelectorIdentityRecord) (*NetworksModel, error) {
	if len(confirmedAbsent) != 0 {
		values, err := terraformNetworkValues(ctx, state)
		if err != nil {
			return nil, err
		}
		for name := range confirmedAbsent {
			delete(values, name)
		}
		state, err = networksModelValue(ctx, state.FabricName.ValueString(), state.Deploy, values)
		if err != nil {
			return nil, err
		}
	}
	if fabric == nil {
		refreshed, _, err := r.refreshNetworksAfterMutation(ctx, state, identities)
		return refreshed, err
	}
	refreshed, _, err := r.refreshNetworksAfterMutationWithFabric(ctx, *fabric, state, identities)
	return refreshed, err
}

func (r *networksResource) refreshNetworksAfterMutationWithReadError(ctx context.Context, state NetworksModel, err error) (*NetworksModel, bool, error) {
	values, valueErr := terraformNetworkValues(ctx, state)
	if valueErr != nil {
		return nil, false, errors.Join(err, valueErr)
	}
	for name, value := range values {
		value.NetworkStatus = types.StringUnknown()
		attachments, attachmentErr := terraformAttachmentValues(ctx, value)
		if attachmentErr == nil {
			for selector, attachment := range attachments {
				attachment.Attached = types.BoolUnknown()
				attachment.AttachState = types.StringUnknown()
				attachments[selector] = attachment
			}
			value.Attachments, _ = types.MapValueFrom(ctx, AttachmentsValue{}.Type(ctx), attachments)
		}
		values[name] = value
	}
	fallback, fallbackErr := networksModelValue(ctx, state.FabricName.ValueString(), state.Deploy, values)
	if fallbackErr != nil {
		return nil, false, errors.Join(err, fallbackErr)
	}
	return &fallback, false, err
}

func (r *networksResource) readNetworkSnapshot(ctx context.Context, fabricName, networkType, name string, previous NetworksValue, identities ...networkSelectorIdentityRecord) (NetworksValue, map[string]any, bool, error) {
	remote, raw, found, err := r.readNetworkDefinition(ctx, fabricName, name)
	if err != nil || !found {
		return NetworksValue{}, nil, found, err
	}
	if remote.NetworkName != name {
		if strings.EqualFold(remote.NetworkName, name) {
			return NetworksValue{}, nil, false, &networkForeignCaseTwin{Managed: name, Remote: remote.NetworkName}
		}
		return NetworksValue{}, nil, false, fmt.Errorf("Network %q lookup returned unexpected Network %q", name, remote.NetworkName)
	}
	value, err := networkResponseValue(remote, networkType)
	if err != nil {
		return NetworksValue{}, nil, false, err
	}
	value = preserveConfirmedNetworkClears(value, previous)
	value.Deploy = previous.Deploy
	attachmentMap, err := r.readNetworkAttachmentState(ctx, fabricName, name, previous, false, identities...)
	if err != nil {
		return NetworksValue{}, nil, false, err
	}
	value.Attachments = attachmentMap
	value.state = attr.ValueStateKnown
	var base map[string]any
	if err := json.Unmarshal(raw, &base); err != nil {
		return NetworksValue{}, nil, false, fmt.Errorf("Network %q raw definition was malformed", name)
	}
	return value, base, true, nil
}

// Read and import use the same attachment query and ownership correlation.
func (r *networksResource) readNetworkAttachmentState(ctx context.Context, fabricName, name string, previous NetworksValue, importing bool, identities ...networkSelectorIdentityRecord) (types.Map, error) {
	rows, err := r.queryNetworkAttachments(ctx, fabricName, name, nil)
	if err != nil {
		return types.Map{}, err
	}
	oldAttachments, err := terraformAttachmentValues(ctx, previous)
	if err != nil {
		return types.Map{}, err
	}
	identityRecord := networkSelectorIdentityRecord{Version: networkSelectorVersion}
	if len(identities) > 0 {
		identityRecord = identities[0]
	}
	attachments := make(map[string]AttachmentsValue)
	for _, switchID := range slices.Sorted(maps.Keys(rows)) {
		row := rows[switchID]
		if !knownNetworkAttachmentStatus(row.Status) {
			return types.Map{}, fmt.Errorf("Network %q switch %q returned unsupported attach_state %q", name, switchID, row.Status)
		}
		if importing {
			if row.Attached == nil {
				return types.Map{}, fmt.Errorf("Network %q switch %q has no attachment ownership evidence", name, switchID)
			}
			if !*row.Attached && row.Status == "notApplicable" {
				continue
			}
			selector := r.networkSelectorForSerial(ctx, name, oldAttachments, switchID, identityRecord)
			if _, explicit := oldAttachments[selector]; !*row.Attached && !explicit {
				return types.Map{}, fmt.Errorf("Network %q switch %q has an unfinished detach without known attachment ownership", name, switchID)
			}
			if strings.TrimSpace(switchID) != switchID || net.ParseIP(switchID) != nil {
				return types.Map{}, fmt.Errorf("Network %q returned a nonserial switch identity", name)
			}
		}
		if !networkPeerRowClassified(name, row, identityRecord, oldAttachments) {
			return types.Map{}, fmt.Errorf("Network %q returned unclassified peer-bearing attachment row %q/%q; mutation is blocked", name, switchID, row.PeerSwitchID)
		}
		attached := row.Attached != nil && *row.Attached
		unfinishedDetach := !attached && row.Status != "notApplicable"
		if !attached && !unfinishedDetach {
			continue
		}
		attachment, err := row.toTerraformValue()
		if err != nil {
			return types.Map{}, err
		}
		selector := r.networkSelectorForSerial(ctx, name, oldAttachments, switchID, identities...)
		attachments[selector] = preserveConfirmedAttachmentIntent(attachment, oldAttachments[selector])
	}
	if len(attachments) == 0 && !previous.Attachments.IsNull() && !previous.Attachments.IsUnknown() && len(previous.Attachments.Elements()) == 0 {
		// An explicitly configured empty attachment map is distinct from the
		// null map used by import and must survive refresh when the exact
		// controller query is also empty.
		empty, diagnostics := types.MapValueFrom(ctx, AttachmentsValue{}.Type(ctx), map[string]AttachmentsValue{})
		if diagnostics.HasError() {
			return types.Map{}, fmt.Errorf("empty Network attachment map could not be encoded")
		}
		return empty, nil
	}
	return attachmentMapValue(ctx, attachments)
}

// An absent freeform configuration or set can confirm an earlier clear.
// The attachment decoder also canonicalizes port names.
func preserveConfirmedAttachmentIntent(value, previous AttachmentsValue) AttachmentsValue {
	if !value.FreeformConfig.IsUnknown() && value.FreeformConfig.ValueString() == "" {
		// Blank remote config remains null until Terraform records an
		// explicit clear. An omitted field alone does not preserve nonblank drift.
		value.FreeformConfig = types.StringNull()
		if isKnownString(previous.FreeformConfig) && previous.FreeformConfig.ValueString() == "" {
			value.FreeformConfig = previous.FreeformConfig
		}
	}
	for _, fields := range []struct {
		current *types.Set
		prior   types.Set
	}{
		{&value.SwitchPorts, previous.SwitchPorts},
		{&value.AccessPorts, previous.AccessPorts},
		{&value.NativeVlanPorts, previous.NativeVlanPorts},
	} {
		if equivalentNetworkPortSets(*fields.current, fields.prior) {
			*fields.current = fields.prior
		}
	}
	for _, fields := range []struct {
		current *types.Set
		prior   types.Set
	}{
		{&value.SwitchPorts, previous.SwitchPorts},
		{&value.AccessPorts, previous.AccessPorts},
		{&value.NativeVlanPorts, previous.NativeVlanPorts},
		{&value.RouteTargetImport, previous.RouteTargetImport},
		{&value.RouteTargetExport, previous.RouteTargetExport},
	} {
		if fields.current.IsNull() && !fields.prior.IsNull() && !fields.prior.IsUnknown() && len(fields.prior.Elements()) == 0 {
			*fields.current = fields.prior
		}
	}
	return value
}

// Reapply planned spelling and explicit empties after an exact readback. A
// failed read keeps the earlier observation.
func restoreConfirmedNetworkAttachmentIntent(ctx context.Context, refreshed *NetworksModel, desired map[string]NetworksValue) error {
	values, err := terraformNetworkValues(ctx, *refreshed)
	if err != nil {
		return err
	}
	stateChanged := false
	for name, value := range values {
		if value.Attachments.IsNull() || value.Attachments.IsUnknown() || len(value.Attachments.Elements()) == 0 {
			continue
		}
		planned, ok := desired[name]
		if !ok || planned.Attachments.IsNull() || planned.Attachments.IsUnknown() {
			continue
		}
		observed, err := terraformAttachmentValues(ctx, value)
		if err != nil {
			return err
		}
		configured, err := terraformAttachmentValues(ctx, planned)
		if err != nil {
			return err
		}
		changed := false
		for selector, attachment := range observed {
			updated := preserveConfirmedAttachmentIntent(attachment, configured[selector])
			if !updated.Equal(attachment) {
				observed[selector] = updated
				changed = true
			}
		}
		if changed {
			value.Attachments, err = attachmentMapValue(ctx, observed)
			if err != nil {
				return err
			}
			values[name] = value
			stateChanged = true
		}
	}
	if !stateChanged {
		return nil
	}
	networks, diagnostics := types.MapValueFrom(ctx, NetworksValue{}.Type(ctx), values)
	if diagnostics.HasError() {
		return fmt.Errorf("Network attachment clear state could not be encoded")
	}
	refreshed.Networks = networks
	return nil
}

// preserveConfirmedNetworkClears retains explicit empty values after an exact
// definition read confirms the controller omitted the cleared field. The
// generated wire decoder represents omitted strings and empty collections as
// null, which otherwise makes Terraform report inconsistent apply results.
func preserveConfirmedNetworkClears(value, previous NetworksValue) NetworksValue {
	preserveEmptyString := func(current *types.String, prior types.String) {
		if current.IsNull() && isKnownString(prior) && prior.ValueString() == "" {
			*current = prior
		}
	}
	preserveEmptyString(&value.GatewayIpv4Address, previous.GatewayIpv4Address)
	preserveEmptyString(&value.GatewayIpv6Address, previous.GatewayIpv6Address)
	preserveEmptyString(&value.VlanName, previous.VlanName)
	preserveEmptyString(&value.InterfaceDescription, previous.InterfaceDescription)
	preserveEmptyString(&value.L2NetflowMonitor, previous.L2NetflowMonitor)
	preserveEmptyString(&value.L3NetflowMonitor, previous.L3NetflowMonitor)
	if value.SecondaryGatewayIpv4Addresses.IsNull() && !previous.SecondaryGatewayIpv4Addresses.IsNull() && !previous.SecondaryGatewayIpv4Addresses.IsUnknown() && len(previous.SecondaryGatewayIpv4Addresses.Elements()) == 0 {
		value.SecondaryGatewayIpv4Addresses = previous.SecondaryGatewayIpv4Addresses
	}
	if value.SecondaryGatewayIpv6Addresses.IsNull() && !previous.SecondaryGatewayIpv6Addresses.IsNull() && !previous.SecondaryGatewayIpv6Addresses.IsUnknown() && len(previous.SecondaryGatewayIpv6Addresses.Elements()) == 0 {
		value.SecondaryGatewayIpv6Addresses = previous.SecondaryGatewayIpv6Addresses
	}
	if value.DhcpServers.IsNull() && !previous.DhcpServers.IsNull() && !previous.DhcpServers.IsUnknown() && len(previous.DhcpServers.Elements()) == 0 {
		value.DhcpServers = previous.DhcpServers
	}
	return value
}

func networkPeerRowClassified(networkName string, row networkAttachmentRow, identities networkSelectorIdentityRecord, previous map[string]AttachmentsValue) bool {
	if row.PeerSwitchID == "" {
		return true
	}
	if _, found := selectorForNetworkSerial(identities, networkName, row.SwitchID); found {
		return true
	}
	_, found := previous[row.SwitchID]
	return found
}

func (r *networksResource) networkSelectorForSerial(_ context.Context, networkName string, previous map[string]AttachmentsValue, switchID string, identities ...networkSelectorIdentityRecord) string {
	if len(identities) > 0 {
		if selector, found := selectorForNetworkSerial(identities[0], networkName, switchID); found {
			return selector
		}
	}
	for selector := range previous {
		if selector == switchID {
			return selector
		}
	}
	return switchID
}

func knownNetworkAttachmentStatus(status string) bool {
	switch status {
	case "deployed", "deploymentInProgress", "failed", "inProgress", "inSync", "notApplicable", "outOfSync", "pending", "previewInProgress", "success":
		return true
	default:
		return false
	}
}

// importNetworks runs a strict import. When previous is supplied, it is the
// first refresh of imported state, so disappeared or foreign case-variant
// definitions are omitted as in an ordinary Read.
func (r *networksResource) importNetworks(ctx context.Context, fabricName string, names []string, previous map[string]NetworksValue, identities networkSelectorIdentityRecord) (*NetworksModel, []string, error) {
	fabric, err := r.readNetworkFabric(ctx, fabricName)
	if err != nil {
		return nil, nil, err
	}
	var warnings []string
	values := make(map[string]NetworksValue, len(names))
	verifiedVRFs := make(map[string]struct{}, len(names))
	for _, name := range names {
		remote, _, found, err := r.readNetworkDefinition(ctx, fabricName, name)
		if err != nil {
			return nil, nil, err
		}
		if !found {
			if previous != nil {
				continue
			}
			return nil, nil, fmt.Errorf("Network %q does not exist in fabric %q", name, fabricName)
		}
		if remote.NetworkName != name {
			if previous != nil && strings.EqualFold(remote.NetworkName, name) {
				warnings = append(warnings, (&networkForeignCaseTwin{Managed: name, Remote: remote.NetworkName}).Error())
				continue
			}
			return nil, nil, fmt.Errorf("Network %q resolves to foreign case-variant Network %q", name, remote.NetworkName)
		}
		if remote.NetworkMode != "layer3" || remote.VrfName == "" || remote.VrfName == "NA" {
			return nil, nil, fmt.Errorf("Network %q cannot be imported because it is not layer3 in an ordinary VRF", name)
		}
		if _, verified := verifiedVRFs[remote.VrfName]; !verified {
			vrfClient := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Definition(remote.VrfName)
			vrfOptions := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			vrfResponse, vrfErr := vrfClient.Get(vrfOptions.Mods(nil)...)
			vrfErr = ndapi.ClassifyRequestError(http.MethodGet, vrfClient.GetUrl(), vrfResponse, vrfErr)
			if vrfErr != nil {
				return nil, nil, fmt.Errorf("Network %q cannot be imported because prerequisite VRF %q lookup failed: %w", name, remote.VrfName, vrfErr)
			}
			var vrf networkVRFResponse
			if err := json.Unmarshal(vrfResponse, &vrf); err != nil || vrf.FabricName != fabricName || vrf.VrfName != remote.VrfName {
				return nil, nil, fmt.Errorf("Network %q cannot be imported because prerequisite VRF %q is not an exact same-fabric match", name, remote.VrfName)
			}
			verifiedVRFs[remote.VrfName] = struct{}{}
		}
		value, err := networkResponseValue(remote, fabric.Management.Type)
		if err != nil {
			return nil, nil, err
		}
		value.Deploy = types.BoolValue(false)
		value.Attachments, err = r.readNetworkAttachmentState(ctx, fabricName, name, previous[name], true, identities)
		if err != nil {
			return nil, nil, err
		}
		value.state = attr.ValueStateKnown
		values[name] = value
	}
	model, err := networksModelValue(ctx, fabricName, types.BoolValue(false), values)
	if err != nil {
		return nil, nil, err
	}
	return &model, warnings, nil
}

func networkResponseValue(remote networkDefinitionResponse, networkType string) (NetworksValue, error) {
	var value NetworksValue
	if remote.NetworkType != networkType {
		return value, fmt.Errorf("Network %q returned unsupported discriminator %q for fabric type %q", remote.NetworkName, remote.NetworkType, networkType)
	}
	base := remote.NDFCNetworksValue
	base.L2Data = remote.L2Data.NDFCL2DataValue
	base.NetworkType = networkType
	base.NetworkName = remote.NetworkName
	base.NetworkStatus = remote.NetworkStatus
	if remote.L2Data.FabricData.MulticastGroup != nil {
		base.MulticastGroup = *remote.L2Data.FabricData.MulticastGroup
	} else if remote.MulticastGroup != nil {
		// Accept legacy definition responses while the supported controller
		// wire path is l2Data.fabricData.multicastGroup.
		base.MulticastGroup = *remote.MulticastGroup
	}
	if diagnostics := value.SetValue(&base); diagnostics.HasError() {
		return value, fmt.Errorf("Network %q definition fields were malformed", remote.NetworkName)
	}
	// The generated decoder treats every zero-length DHCP slice as null.
	// Preserve the distinction between an omitted field and an explicit []
	// from the controller response, especially during import when there is no
	// previous Terraform value to restore.
	if base.L3Data.FabricData.DhcpServers != nil && len(base.L3Data.FabricData.DhcpServers) == 0 {
		empty, diagnostics := types.ListValueFrom(context.Background(), DhcpServersValue{}.Type(context.Background()), []DhcpServersValue{})
		if diagnostics.HasError() {
			return value, fmt.Errorf("Network %q empty DHCP relay list could not be encoded", remote.NetworkName)
		}
		value.DhcpServers = empty
	}
	value.NetworkStatus = types.StringValue(remote.NetworkStatus)
	value.NetworkMode = types.StringValue(remote.NetworkMode)
	value.VrfName = types.StringValue(remote.VrfName)
	value.state = attr.ValueStateKnown
	return value, nil
}

func attachmentMapValue(ctx context.Context, attachments map[string]AttachmentsValue) (types.Map, error) {
	if len(attachments) == 0 {
		return types.MapNull(AttachmentsValue{}.Type(ctx)), nil
	}
	for selector, value := range attachments {
		value.state = attr.ValueStateKnown
		attachments[selector] = value
	}
	result, diagnostics := types.MapValueFrom(ctx, AttachmentsValue{}.Type(ctx), attachments)
	if diagnostics.HasError() {
		return types.MapNull(AttachmentsValue{}.Type(ctx)), fmt.Errorf("Network attachments could not be encoded")
	}
	return result, nil
}

func networksModelValue(ctx context.Context, fabricName string, deploy types.Bool, values map[string]NetworksValue) (NetworksModel, error) {
	var model NetworksModel
	model.FabricName = types.StringValue(fabricName)
	model.Deploy = deploy
	id, err := buildNetworksID(fabricName, slices.Sorted(maps.Keys(values)))
	if err != nil {
		return model, err
	}
	model.Id = types.StringValue(id)
	if len(values) == 0 {
		empty, diagnostics := types.MapValueFrom(ctx, NetworksValue{}.Type(ctx), map[string]NetworksValue{})
		if diagnostics.HasError() {
			return model, fmt.Errorf("empty Networks map could not be encoded")
		}
		model.Networks = empty
		return model, nil
	}
	for name, value := range values {
		value.state = attr.ValueStateKnown
		values[name] = value
	}
	result, diagnostics := types.MapValueFrom(ctx, NetworksValue{}.Type(ctx), values)
	if diagnostics.HasError() {
		return model, fmt.Errorf("Networks values could not be encoded")
	}
	model.Networks = result
	return model, nil
}

type networkOperationResponse struct {
	Results []networkOperationResult `json:"results"`
}

type networkOperationResult struct {
	NetworkName string `json:"networkName"`
	SwitchID    string `json:"switchId"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	NetworkID   *int64 `json:"networkId"`
}

type networkAttachmentWriteError struct {
	Ambiguous      bool
	AmbiguousPairs map[string]bool
	Results        networkResultCollection
	Cause          error
}

func (e *networkAttachmentWriteError) Error() string { return e.Cause.Error() }
func (e *networkAttachmentWriteError) Unwrap() error { return e.Cause }

func networkDefinitionFromValue(ctx context.Context, fabricName, networkType, name string, value NetworksValue) (map[string]any, error) {
	if !isKnownString(value.NetworkMode) || value.NetworkMode.ValueString() != "layer3" {
		return nil, fmt.Errorf("Network %q requires network_mode to be configured as layer3", name)
	}
	model := NetworksModel{
		FabricName: types.StringValue(fabricName),
		Deploy:     types.BoolValue(false),
	}
	model.Networks, _ = types.MapValueFrom(ctx, NetworksValue{}.Type(ctx), map[string]NetworksValue{name: value})
	wire := model.GetModelData().Networks[name]
	wire.FabricName = fabricName
	wire.NetworkName = name
	wire.NetworkType = networkType
	wire.NetworkMode = value.NetworkMode.ValueString()
	wire.NetworkStatus = ""
	wire.Deploy = false
	wire.Attachments = nil
	data, err := json.Marshal(wire)
	if err != nil {
		return nil, fmt.Errorf("Network %q definition could not be encoded", name)
	}
	var definition map[string]any
	if err := json.Unmarshal(data, &definition); err != nil {
		return nil, fmt.Errorf("Network %q definition could not be encoded", name)
	}
	if !value.MulticastGroup.IsNull() && !value.MulticastGroup.IsUnknown() {
		setNetworkNestedMulticastGroup(definition, value.MulticastGroup.ValueString())
	}
	if emptyObject(definition["l2Data"]) {
		delete(definition, "l2Data")
	}
	if nested, ok := definition["l3Data"].(map[string]any); ok {
		if fabricData, ok := nested["fabricData"].(map[string]any); ok && len(fabricData) == 0 {
			delete(nested, "fabricData")
		}
		if len(nested) == 0 {
			delete(definition, "l3Data")
		}
	}
	if !value.DhcpServers.IsNull() && !value.DhcpServers.IsUnknown() && len(value.DhcpServers.Elements()) == 0 {
		ensureNetworkFabricData(definition)["dhcpServers"] = []any{}
	}
	return definition, nil
}

func emptyObject(value any) bool {
	object, ok := value.(map[string]any)
	return ok && len(object) == 0
}

// setNetworkNestedMulticastGroup writes the controller's supported wire path
// while preserving every unrelated l2Data/fabricData field already present.
func setNetworkNestedMulticastGroup(definition map[string]any, value string) {
	l2Data, ok := definition["l2Data"].(map[string]any)
	if !ok {
		l2Data = make(map[string]any)
		definition["l2Data"] = l2Data
	}
	fabricData, ok := l2Data["fabricData"].(map[string]any)
	if !ok {
		fabricData = make(map[string]any)
		l2Data["fabricData"] = fabricData
	}
	fabricData["multicastGroup"] = value
	delete(definition, "multicastGroup")
}

func networkDefinitionForPut(ctx context.Context, base map[string]any, fabricName, networkType, name string, value NetworksValue) (map[string]any, error) {
	definition, err := networkDefinitionFromValue(ctx, fabricName, networkType, name, value)
	if err != nil {
		return nil, err
	}
	if err := preserveNetworkOpaquePutFields(definition, base); err != nil {
		return nil, err
	}
	return definition, nil
}

func preserveNetworkOpaquePutFields(definition, base map[string]any) error {
	rawL2, exists := base["l2Data"]
	if !exists {
		return nil
	}
	baseL2, ok := rawL2.(map[string]any)
	if !ok {
		return fmt.Errorf("Network PUT base had malformed l2Data")
	}
	if value, present := baseL2["rtAuto"]; present {
		networkWireObject(definition, "l2Data")["rtAuto"] = value
	}
	if rawFabricData, present := baseL2["fabricData"]; present {
		baseFabricData, ok := rawFabricData.(map[string]any)
		if !ok {
			return fmt.Errorf("Network PUT base had malformed l2Data.fabricData")
		}
		if value, present := baseFabricData["enableIr"]; present {
			l2Data := networkWireObject(definition, "l2Data")
			networkWireObject(l2Data, "fabricData")["enableIr"] = value
		}
	}
	return nil
}

func ensureNetworkFabricData(definition map[string]any) map[string]any {
	return networkWireObject(networkWireObject(definition, "l3Data"), "fabricData")
}

func networkWireObject(parent map[string]any, name string) map[string]any {
	object, ok := parent[name].(map[string]any)
	if !ok {
		object = make(map[string]any)
		parent[name] = object
	}
	return object
}

// Write selection compares exposed settings. A missing configurable-only
// value clears an existing setting. An omitted optional-computed value is
// left to ND when another setting selects the definition for a full PUT.
func networkDefinitionNeedsUpdate(name string, configured, observed NetworksValue) bool {
	changed := func(want, have attr.Value) bool {
		return !want.IsUnknown() && !want.Equal(have)
	}
	configuredChange := func(want, have attr.Value) bool {
		return !want.IsNull() && changed(want, have)
	}
	return configuredChange(configured.ArpSuppression, observed.ArpSuppression) ||
		changed(configured.DhcpRelayLoopbackId, observed.DhcpRelayLoopbackId) ||
		changed(configured.DhcpServers, observed.DhcpServers) ||
		networkDisplayNameNeedsUpdate(name, configured.DisplayName, observed.DisplayName) ||
		changed(configured.GatewayIpv4Address, observed.GatewayIpv4Address) ||
		changed(configured.GatewayIpv6Address, observed.GatewayIpv6Address) ||
		configuredChange(configured.GatewayOnBorder, observed.GatewayOnBorder) ||
		configuredChange(configured.IgmpVersion, observed.IgmpVersion) ||
		changed(configured.InterfaceDescription, observed.InterfaceDescription) ||
		changed(configured.L2NetflowMonitor, observed.L2NetflowMonitor) ||
		changed(configured.L3NetflowMonitor, observed.L3NetflowMonitor) ||
		changed(configured.Mtu, observed.Mtu) ||
		configuredChange(configured.MulticastGroup, observed.MulticastGroup) ||
		configuredChange(configured.Netflow, observed.Netflow) ||
		configuredChange(configured.NetworkId, observed.NetworkId) ||
		changed(configured.NetworkMode, observed.NetworkMode) ||
		changed(configured.RoutingTag, observed.RoutingTag) ||
		changed(configured.SecondaryGatewayIpv4Addresses, observed.SecondaryGatewayIpv4Addresses) ||
		changed(configured.SecondaryGatewayIpv6Addresses, observed.SecondaryGatewayIpv6Addresses) ||
		configuredChange(configured.Trm, observed.Trm) ||
		configuredChange(configured.VlanId, observed.VlanId) ||
		changed(configured.VlanName, observed.VlanName) ||
		changed(configured.VrfName, observed.VrfName)
}

// ND returns the Network key after a display-name override is removed. Use
// that observation to detect a reset without assigning a value to the plan.
func networkDisplayNameNeedsUpdate(name string, configured, observed types.String) bool {
	if configured.IsNull() {
		return isKnownString(observed) && observed.ValueString() != name
	}
	return !configured.IsUnknown() && !configured.Equal(observed)
}

func networkAttachmentPayload(ctx context.Context, name, switchID string, vlan *int64, value AttachmentsValue, attach bool) (map[string]any, error) {
	attachment := map[string]any{
		"networkName": name,
		"switchId":    switchID,
		"attach":      attach,
	}
	if vlan != nil {
		attachment["vlanId"] = *vlan
	}
	interfaces := make([]map[string]any, 0)
	nativePorts := make(map[string]struct{})
	if native, known := setStrings(value.NativeVlanPorts); known {
		for _, configured := range native {
			expanded, err := expandNetworkInterfaceRange(configured)
			if err != nil {
				return nil, fmt.Errorf("Network %q switch %q native VLAN port %q is invalid: %w", name, switchID, configured, err)
			}
			for _, port := range expanded {
				nativePorts[port] = struct{}{}
			}
		}
	}
	for _, group := range []struct {
		mode  string
		ports basetypes.SetValue
	}{
		{mode: "trunk", ports: value.SwitchPorts},
		{mode: "access", ports: value.AccessPorts},
	} {
		ports, known := setStrings(group.ports)
		if !known {
			continue
		}
		for _, configured := range ports {
			expanded, err := expandNetworkInterfaceRange(configured)
			if err != nil {
				return nil, fmt.Errorf("Network %q switch %q port %q is invalid: %w", name, switchID, configured, err)
			}
			for _, port := range expanded {
				entry := map[string]any{"mode": group.mode, "interfaceRange": port}
				if group.mode == "trunk" {
					_, native := nativePorts[port]
					entry["nativeVlan"] = native
				}
				interfaces = append(interfaces, entry)
			}
		}
	}
	slices.SortFunc(interfaces, func(a, b map[string]any) int {
		return cmpString(a["interfaceRange"].(string), b["interfaceRange"].(string))
	})
	attachment["interfaces"] = interfaces
	instance := make(map[string]any)
	if !value.SviEnabled.IsNull() && !value.SviEnabled.IsUnknown() {
		instance["sviEnabled"] = value.SviEnabled.ValueBool()
	}
	if values, known := setStrings(value.RouteTargetImport); known && len(values) > 0 {
		slices.Sort(values)
		instance["switchRouteTargetImport"] = values
	}
	if values, known := setStrings(value.RouteTargetExport); known && len(values) > 0 {
		slices.Sort(values)
		instance["switchRouteTargetExport"] = values
	}
	if len(instance) > 0 {
		attachment["instanceValues"] = instance
	}
	if !value.FreeformConfig.IsNull() && !value.FreeformConfig.IsUnknown() {
		attachment["extraConfig"] = value.FreeformConfig.ValueString()
	}
	return attachment, nil
}

func networkDetachPayload(name, switchID string, vlan *int64) map[string]any {
	payload := map[string]any{"networkName": name, "switchId": switchID, "attach": false}
	if vlan != nil {
		payload["vlanId"] = *vlan
	}
	return payload
}

func setContains(ctx context.Context, value basetypes.SetValue, target string) bool {
	values, known := setStrings(value)
	if !known {
		return false
	}
	for _, candidate := range values {
		if candidate == target {
			return true
		}
	}
	return false
}

func (r *networksResource) writeNetworkAttachments(ctx context.Context, fabricName string, payloads []map[string]any, expected map[string]networkAttachmentIdentity) error {
	if len(payloads) == 0 {
		return nil
	}
	recordNetworkOperationStat(ctx, "pairs", len(expected))
	body, err := json.Marshal(map[string]any{"attachments": payloads})
	if err != nil {
		return fmt.Errorf("Network attachment request could not be encoded")
	}
	client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName).Attachments()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	result, requestErr := client.Post(body, &opts)
	response := []byte(result.Raw)
	requestErr = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), response, requestErr)
	if requestErr != nil {
		collection := collectNetworkResults(response, nil, keysOfNetworkPairs(expected))
		logNetworkBulkResultWarning(ctx, "attachment_write", collection)
		recordNetworkAttachmentResultStats(ctx, collection, payloads, expected)
		ambiguousPairs := networkAmbiguousAttachmentPairs(collection, requestErr, expected)
		return &networkAttachmentWriteError{Ambiguous: networkAttachmentOutcomeAmbiguous(collection, requestErr), AmbiguousPairs: ambiguousPairs, Results: collection, Cause: fmt.Errorf("Network attachment request failed: %w", requestErr)}
	}
	requested := make(map[string]struct{}, len(expected))
	for key := range expected {
		requested[key] = struct{}{}
	}
	_, err = decodeNetworkResults(response, nil, requested)
	if err != nil {
		collection := collectNetworkResults(response, nil, requested)
		logNetworkBulkResultWarning(ctx, "attachment_write", collection)
		recordNetworkAttachmentResultStats(ctx, collection, payloads, expected)
		ambiguousPairs := networkAmbiguousAttachmentPairs(collection, nil, expected)
		return &networkAttachmentWriteError{Ambiguous: len(ambiguousPairs) > 0, AmbiguousPairs: ambiguousPairs, Results: collection, Cause: fmt.Errorf("Network attachment results were incomplete: %w", err)}
	}
	recordNetworkAttachmentResultStats(ctx, collectNetworkResults(response, nil, requested), payloads, expected)
	return nil
}

func networkAttachmentOutcomeAmbiguous(collection networkResultCollection, requestErr error) bool {
	if collection.Malformed {
		if requestErr == nil {
			return true
		}
		return networkTransportOutcomeAmbiguous(requestErr)
	}
	return requestErr != nil && networkTransportOutcomeAmbiguous(requestErr)
}

func networkTransportOutcomeAmbiguous(err error) bool {
	var classified *ndapi.RequestError
	if errors.As(err, &classified) && classified.StatusCode >= 400 && classified.StatusCode < 500 && classified.StatusCode != http.StatusRequestTimeout && classified.StatusCode != http.StatusConflict && classified.StatusCode != http.StatusTooEarly && classified.StatusCode != http.StatusTooManyRequests {
		return false
	}
	return true
}

func networkAmbiguousAttachmentPairs(collection networkResultCollection, requestErr error, expected map[string]networkAttachmentIdentity) map[string]bool {
	ambiguous := make(map[string]bool)
	if collection.Malformed {
		for key := range expected {
			ambiguous[key] = true
		}
		return ambiguous
	}
	requestOutcomeAmbiguous := networkAttachmentOutcomeAmbiguous(collection, requestErr)
	for key := range expected {
		// Duplicate result identities cannot establish which result describes
		// the requested mutation, even when the response is otherwise readable.
		if collection.Duplicates[key] {
			ambiguous[key] = true
			continue
		}
		if !requestOutcomeAmbiguous {
			continue
		}
		_, failed := collection.Failures[key]
		if collection.Successes[key] || failed || slices.Contains(collection.Missing, key) {
			continue
		}
		ambiguous[key] = true
	}
	if len(ambiguous) == 0 {
		return nil
	}
	return ambiguous
}

func hasExplicitNetworkResultIssues(collection networkResultCollection) bool {
	return !collection.Malformed && (len(collection.Failures) > 0 || len(collection.Duplicates) > 0 || len(collection.Missing) > 0 || len(collection.Unexpected) > 0)
}

func (r *networksResource) confirmNetworkDetaches(ctx context.Context, fabricName string, expected map[string]networkAttachmentIdentity) (map[string]bool, []error) {
	confirmed := make(map[string]bool, len(expected))
	var failures []error
	for _, key := range slices.Sorted(maps.Keys(expected)) {
		pair := expected[key]
		rows, err := r.queryNetworkAttachments(ctx, fabricName, pair.NetworkName, []string{pair.SwitchID})
		if err != nil {
			failures = append(failures, fmt.Errorf("Network %q detach outcome for switch %q could not be observed: %w", pair.NetworkName, pair.SwitchID, err))
			continue
		}
		row, found := rows[pair.SwitchID]
		if !found || row.Attached != nil && !*row.Attached {
			confirmed[key] = true
			continue
		}
		if row.Attached == nil {
			failures = append(failures, fmt.Errorf("Network %q detach outcome for switch %q is inconclusive", pair.NetworkName, pair.SwitchID))
			continue
		}
		failures = append(failures, fmt.Errorf("Network %q remains attached to switch %q after detach request", pair.NetworkName, pair.SwitchID))
	}
	return confirmed, failures
}

func recordNetworkAttachmentResultStats(ctx context.Context, collection networkResultCollection, payloads []map[string]any, expected map[string]networkAttachmentIdentity) {
	payloadByPair := make(map[string]map[string]any, len(payloads))
	for _, payload := range payloads {
		name, _ := payload["networkName"].(string)
		switchID, _ := payload["switchId"].(string)
		payloadByPair[networkPairKey(name, switchID)] = payload
	}
	for key := range collection.Successes {
		pair, ok := expected[key]
		if !ok {
			continue
		}
		payload := payloadByPair[networkPairKey(pair.NetworkName, pair.SwitchID)]
		if attached, ok := payload["attach"].(bool); ok && attached {
			recordNetworkOperationStat(ctx, "attached", 1)
		} else {
			recordNetworkOperationStat(ctx, "detached", 1)
		}
	}
}

func keysOfNetworkPairs(pairs map[string]networkAttachmentIdentity) map[string]struct{} {
	keys := make(map[string]struct{}, len(pairs))
	for key := range pairs {
		keys[key] = struct{}{}
	}
	return keys
}

// removeNetworkDefinitions returns only the names confirmed absent by the final
// exact GET pass. The removal diagnostic stays independent of that readback.
func (r *networksResource) removeNetworkDefinitions(ctx context.Context, fabricName string, names []string) (map[string]struct{}, error) {
	if len(names) == 0 {
		return nil, nil
	}
	slices.Sort(names)
	allNames := slices.Clone(names)
	payload, err := json.Marshal(map[string]any{"networkNames": names})
	if err != nil {
		return nil, fmt.Errorf("Network removal request could not be encoded")
	}
	client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName).Remove()
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	var warnings []string
	var operationErrors []error
	var retryFailures []error
	removedNames := make(map[string]struct{}, len(allNames))
	alreadyAbsent := make(map[string]struct{})
	for attempt := 0; ; attempt++ {
		result, requestErr := client.Post(payload, &opts)
		response := []byte(result.Raw)
		requestErr = ndapi.ClassifyRequestError(http.MethodPost, client.PostUrl(), response, requestErr)
		if requestErr != nil {
			logNetworkBulkResultWarning(ctx, "definition_remove", collectNetworkResults(response, names, nil))
			operationErrors = append(operationErrors, fmt.Errorf("Network definition removal failed: %w", requestErr))
			break
		}
		var envelope networkOperationResponse
		if err := json.Unmarshal(response, &envelope); err != nil || envelope.Results == nil {
			collection := collectNetworkResults(response, names, nil)
			logNetworkBulkResultWarning(ctx, "definition_remove", collection)
			operationErrors = append(operationErrors, fmt.Errorf("Network definition removal response was malformed"))
			break
		}
		collection := collectNetworkResults(response, names, nil)
		logNetworkBulkResultWarning(ctx, "definition_remove", collection)
		retryFailures = nil
		canRetry := attempt < api.DefinitionRemoveMaxRetries &&
			len(collection.Missing) == 0 && len(collection.Duplicates) == 0 && len(collection.Unexpected) == 0
		requested := make(map[string]struct{}, len(names))
		for _, name := range names {
			requested[name] = struct{}{}
		}
		seen := make(map[string]struct{}, len(names))
		var retryNames []string
		for _, item := range envelope.Results {
			if _, ok := requested[item.NetworkName]; !ok {
				operationErrors = append(operationErrors, fmt.Errorf("Network removal returned unexpected identity %q", item.NetworkName))
				continue
			}
			if _, duplicate := seen[item.NetworkName]; duplicate {
				operationErrors = append(operationErrors, fmt.Errorf("Network removal returned duplicate identity %q", item.NetworkName))
				continue
			}
			seen[item.NetworkName] = struct{}{}
			if item.Status == "success" {
				removedNames[item.NetworkName] = struct{}{}
				continue
			}
			if canRetry && api.IsFabricResyncRemovalRejection(item.Status, item.Message) {
				retryNames = append(retryNames, item.NetworkName)
				retryFailures = append(retryFailures, fmt.Errorf("Network removal failed for %q: %s", item.NetworkName, item.Message))
				continue
			}
			if strings.EqualFold(item.Message, "Invalid network name") {
				_, _, found, readErr := r.readNetworkDefinition(ctx, fabricName, item.NetworkName)
				if readErr == nil && !found {
					alreadyAbsent[item.NetworkName] = struct{}{}
					warnings = append(warnings, fmt.Sprintf("Network %q was already absent when removal was requested.", item.NetworkName))
					continue
				}
				if readErr != nil {
					operationErrors = append(operationErrors, fmt.Errorf("Network %q exact absence check failed: %w", item.NetworkName, readErr))
					continue
				}
			}
			operationErrors = append(operationErrors, fmt.Errorf("Network removal failed for %q: %s", item.NetworkName, item.Message))
		}
		for _, name := range names {
			if _, exists := seen[name]; !exists {
				operationErrors = append(operationErrors, fmt.Errorf("Network removal response omitted requested identity %q", name))
			}
		}
		if len(retryNames) == 0 {
			break
		}
		slices.Sort(retryNames)
		names = retryNames
		if err := api.WaitForDefinitionRemoveRetry(ctx); err != nil {
			operationErrors = append(operationErrors, err)
			break
		}
		payload, err = json.Marshal(map[string]any{"networkNames": names})
		if err != nil {
			operationErrors = append(operationErrors, fmt.Errorf("Network removal retry request could not be encoded"))
			break
		}
	}
	operationErrors = append(operationErrors, retryFailures...)
	var confirmationErrors []error
	confirmedAbsent := make(map[string]struct{}, len(allNames))
	confirmedRemoved := 0
	for _, name := range allNames {
		_, _, found, readErr := r.readNetworkDefinition(ctx, fabricName, name)
		if readErr != nil {
			confirmationErrors = append(confirmationErrors, fmt.Errorf("Network %q removal absence could not be confirmed: %w", name, readErr))
			continue
		}
		if found {
			confirmationErrors = append(confirmationErrors, fmt.Errorf("Network %q removal was not confirmed by exact GET 404", name))
			continue
		}
		confirmedAbsent[name] = struct{}{}
		if _, wasReportedSuccess := removedNames[name]; wasReportedSuccess {
			if _, wasAlreadyAbsent := alreadyAbsent[name]; !wasAlreadyAbsent {
				confirmedRemoved++
			}
		}
	}
	recordNetworkOperationStat(ctx, "removed", confirmedRemoved)
	return confirmedAbsent, withNetworkWarnings(warnings, errors.Join(errors.Join(operationErrors...), errors.Join(confirmationErrors...)))
}
