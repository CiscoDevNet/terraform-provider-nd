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
	"slices"
	"strings"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/manage/api"

	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

type networkAttachmentIdentity struct {
	NetworkName string
	VRFName     string
	Selector    string
	SwitchID    string
	Value       AttachmentsValue
}

type networkVRFResponse struct {
	FabricName string `json:"fabricName"`
	VrfName    string `json:"vrfName"`
	VrfType    string `json:"vrfType"`
}

type networkVRFAttachmentRow struct {
	VRFName      string `json:"vrfName"`
	SwitchID     string `json:"switchId"`
	SwitchFabric string `json:"switchFabricName"`
	VLAN         *int64 `json:"vlanId"`
	Attached     *bool  `json:"attach"`
	Status       string `json:"status"`
}

type networkVRFAttachmentEnvelope struct {
	Attachments *[]networkVRFAttachmentRow `json:"attachments"`
	Meta        *networkAttachmentMeta     `json:"meta"`
	Metadata    *networkAttachmentMeta     `json:"metadata"`
}

type networkVRFWarningState struct {
	Row   networkVRFAttachmentRow
	Found bool
	Err   error
}

type networkVRFPrerequisiteError struct {
	pair   networkAttachmentIdentity
	deploy bool
}

func (e *networkVRFPrerequisiteError) Error() string {
	action, effect := "Attaching", "attach"
	instruction := "Apply the VRF attachment on this switch first"
	if e.deploy {
		action, effect = "Attaching and deploying", "attach and deploy"
		instruction = "Apply the VRF attachment with deployment enabled on this switch first"
	}
	return fmt.Sprintf("%s Network %q on switch %q would cause Nexus Dashboard to %s VRF %q implicitly, causing VRF drift in Terraform. %s, then rerun Terraform apply.", action, e.pair.NetworkName, e.pair.SwitchID, effect, e.pair.VRFName, instruction)
}

func (r *networksResource) collectNetworkVRFWarningState(ctx context.Context, fabricName string, groups ...map[string][]networkAttachmentIdentity) map[string]networkVRFWarningState {
	return r.collectNetworkVRFWarningStateWithSeed(ctx, fabricName, nil, groups...)
}

func (r *networksResource) collectNetworkVRFWarningStateWithSeed(ctx context.Context, fabricName string, seed map[string]networkVRFWarningState, groups ...map[string][]networkAttachmentIdentity) map[string]networkVRFWarningState {
	vrfsBySwitch := make(map[string]map[string]struct{})
	for _, group := range groups {
		for _, pairs := range group {
			for _, pair := range pairs {
				if pair.VRFName == "" {
					continue
				}
				key := networkVRFPairKey(pair.VRFName, pair.SwitchID)
				if _, alreadyRead := seed[key]; alreadyRead {
					continue
				}
				if vrfsBySwitch[pair.SwitchID] == nil {
					vrfsBySwitch[pair.SwitchID] = make(map[string]struct{})
				}
				vrfsBySwitch[pair.SwitchID][pair.VRFName] = struct{}{}
			}
		}
	}

	type warningBatch struct {
		vrfNames  []string
		switchIDs []string
	}
	var batches []warningBatch
	batchByNames := make(map[string]int)
	for _, switchID := range slices.Sorted(maps.Keys(vrfsBySwitch)) {
		names := slices.Sorted(maps.Keys(vrfsBySwitch[switchID]))
		// Quote each name so different sets cannot share a key. Equal name
		// sets can share one request without querying extra VRF/switch pairs.
		key := fmt.Sprintf("%q", names)
		if index, ok := batchByNames[key]; ok {
			batches[index].switchIDs = append(batches[index].switchIDs, switchID)
			continue
		}
		batchByNames[key] = len(batches)
		batches = append(batches, warningBatch{vrfNames: names, switchIDs: []string{switchID}})
	}

	state := maps.Clone(seed)
	if state == nil {
		state = make(map[string]networkVRFWarningState)
	}
	for _, batch := range batches {
		rows, err := r.queryNetworkVRFAttachmentRows(ctx, fabricName, batch.vrfNames, batch.switchIDs)
		for _, switchID := range batch.switchIDs {
			for _, vrfName := range batch.vrfNames {
				key := networkVRFPairKey(vrfName, switchID)
				row, found := rows[key]
				state[key] = networkVRFWarningState{Row: row, Found: found, Err: err}
			}
		}
	}
	return state
}

func networkVRFPairKey(vrfName, switchID string) string { return vrfName + "\x00" + switchID }

func networkAttachmentGroupsByName(pairs map[string]networkAttachmentIdentity) map[string][]networkAttachmentIdentity {
	groups := make(map[string][]networkAttachmentIdentity)
	for _, pair := range pairs {
		groups[pair.NetworkName] = append(groups[pair.NetworkName], pair)
	}
	return groups
}

func (r *networksResource) resolveNetworkAttachments(ctx context.Context, fabricName string, values map[string]NetworksValue, trustSerial bool, identities ...networkSelectorIdentityRecord) (map[string]networkAttachmentIdentity, error) {
	resolved := make(map[string]networkAttachmentIdentity)
	byPair := make(map[string]string)
	for _, name := range slices.Sorted(maps.Keys(values)) {
		attachments, err := terraformAttachmentValues(ctx, values[name])
		if err != nil {
			return nil, fmt.Errorf("Network %q: %w", name, err)
		}
		for _, selector := range slices.Sorted(maps.Keys(attachments)) {
			if selector == "" || strings.TrimSpace(selector) != selector {
				return nil, fmt.Errorf("Network %q attachment selector %q must not be empty or padded with whitespace", name, selector)
			}
			if parsed := net.ParseIP(selector); parsed != nil && parsed.To4() == nil {
				return nil, fmt.Errorf("Network %q attachment selector %q must be a switch serial number or management IPv4 address", name, selector)
			}
			var switchID string
			var found bool
			if len(identities) > 0 {
				switchID, found = selectorIdentityLookup(identities[0], name, selector)
			}
			if found {
				// A previously resolved selector is a stable identity even if
				// inventory has lost or rebound its management address.
			} else if ip := net.ParseIP(selector); ip != nil {
				switchID, found = r.manageClient.SwitchDB.ResolveVXLANSerial(ctx, fabricName, selector, true)
			} else if trustSerial {
				// State contains canonical serials for rows without a stored alias.
				switchID, found = selector, true
			} else {
				switchID, found = r.manageClient.SwitchDB.ResolveVXLANSerial(ctx, fabricName, selector, false)
			}
			if !found || switchID == "" {
				return nil, fmt.Errorf("Network %q attachment selector %q does not identify a switch in fabric %q", name, selector, fabricName)
			}
			key := name + "\x00" + switchID
			if previous, duplicate := byPair[key]; duplicate {
				return nil, fmt.Errorf("Network %q attachment selectors %q and %q identify the same switch %q", name, previous, selector, switchID)
			}
			byPair[key] = selector
			resolved[key] = networkAttachmentIdentity{NetworkName: name, VRFName: values[name].VrfName.ValueString(), Selector: selector, SwitchID: switchID, Value: attachments[selector]}
		}
	}
	return resolved, nil
}

func (r *networksResource) validateNetworkVRFPrerequisites(ctx context.Context, fabricName string, plan NetworksModel, values map[string]NetworksValue, pairs map[string]networkAttachmentIdentity, snapshot map[string]networkVRFWarningState) error {
	pairsByVRF := make(map[string]map[string]networkAttachmentIdentity)
	for _, key := range slices.Sorted(maps.Keys(pairs)) {
		pair := pairs[key]
		if pairsByVRF[pair.VRFName] == nil {
			pairsByVRF[pair.VRFName] = make(map[string]networkAttachmentIdentity)
		}
		if _, seen := pairsByVRF[pair.VRFName][pair.SwitchID]; !seen {
			pairsByVRF[pair.VRFName][pair.SwitchID] = pair
		}
	}
	missingAttachment := func(pair networkAttachmentIdentity) error {
		return &networkVRFPrerequisiteError{pair: pair, deploy: deploySelected(plan, pair.NetworkName, values[pair.NetworkName])}
	}
	checkedVRFs := make(map[string]struct{})
	for _, name := range slices.Sorted(maps.Keys(values)) {
		value := values[name]
		if value.VrfName.IsNull() || value.VrfName.IsUnknown() {
			return fmt.Errorf("Network %q has no known vrf_name", name)
		}
		vrfName := value.VrfName.ValueString()
		if _, ok := checkedVRFs[vrfName]; !ok {
			client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName).Definition(vrfName)
			opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
			response, err := client.Get(opts.Mods(nil)...)
			err = ndapi.ClassifyRequestError(http.MethodGet, client.GetUrl(), response, err)
			if err != nil {
				if isNotFound(err) {
					vrfPairs := pairsByVRF[vrfName]
					if switchIDs := slices.Sorted(maps.Keys(vrfPairs)); len(switchIDs) > 0 {
						return missingAttachment(vrfPairs[switchIDs[0]])
					}
				}
				return fmt.Errorf("Network %q prerequisite VRF %q lookup failed: %w", name, vrfName, err)
			}
			var vrf networkVRFResponse
			if err := json.Unmarshal(response, &vrf); err != nil || vrf.VrfName == "" {
				return fmt.Errorf("Network %q prerequisite VRF %q response was malformed", name, vrfName)
			}
			if vrf.FabricName != fabricName || vrf.VrfName != vrfName {
				return fmt.Errorf("Network %q prerequisite VRF %q resolved to a different fabric or case-variant VRF %q", name, vrfName, vrf.VrfName)
			}
			checkedVRFs[vrfName] = struct{}{}
		}
	}
	for _, vrfName := range slices.Sorted(maps.Keys(pairsByVRF)) {
		vrfPairs := pairsByVRF[vrfName]
		switchIDs := slices.Sorted(maps.Keys(vrfPairs))
		payload, err := json.Marshal(map[string]any{"vrfNames": []string{vrfName}, "switchIds": switchIDs})
		if err != nil {
			return fmt.Errorf("VRF %q attachment query could not be encoded", vrfName)
		}
		client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName)
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		rows := make(map[string]networkVRFAttachmentRow)
		offset, total := 0, -1
		for {
			request := client.AttachmentQuery(offset, networkAttachmentPageSize)
			result, requestErr := request.Post(payload, &opts)
			response := []byte(result.Raw)
			requestErr = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), response, requestErr)
			if requestErr != nil {
				return fmt.Errorf("VRF %q prerequisite attachment query failed: %w", vrfName, requestErr)
			}
			var envelope networkVRFAttachmentEnvelope
			if err := json.Unmarshal(response, &envelope); err != nil || envelope.Attachments == nil {
				return fmt.Errorf("VRF %q prerequisite attachment response was malformed", vrfName)
			}
			counts, err := networkCounts(envelope.Meta, envelope.Metadata)
			if err != nil {
				return fmt.Errorf("VRF %q prerequisite attachment counts were invalid", vrfName)
			}
			if total == -1 {
				total = counts.Total
			} else if total != counts.Total {
				return fmt.Errorf("VRF %q prerequisite attachment total changed during pagination", vrfName)
			}
			for _, row := range *envelope.Attachments {
				if row.VRFName != vrfName || row.SwitchID == "" {
					return fmt.Errorf("VRF %q prerequisite attachment query returned an unexpected identity", vrfName)
				}
				if row.SwitchFabric != "" && row.SwitchFabric != fabricName {
					return fmt.Errorf("VRF %q attachment on switch %q returned switch fabric %q, expected %q", row.VRFName, row.SwitchID, row.SwitchFabric, fabricName)
				}
				if _, expected := vrfPairs[row.SwitchID]; !expected {
					return fmt.Errorf("VRF %q prerequisite attachment query returned unexpected switch %q", vrfName, row.SwitchID)
				}
				if _, duplicate := rows[row.SwitchID]; duplicate {
					return fmt.Errorf("VRF %q prerequisite attachment query returned duplicate switch %q", vrfName, row.SwitchID)
				}
				rows[row.SwitchID] = row
			}
			offset += len(*envelope.Attachments)
			if offset > total || counts.Remaining != total-offset {
				return fmt.Errorf("VRF %q prerequisite attachment counts did not match returned rows", vrfName)
			}
			if counts.Remaining == 0 {
				break
			}
			if len(*envelope.Attachments) == 0 || offset >= total {
				return fmt.Errorf("VRF %q prerequisite attachment query did not make pagination progress", vrfName)
			}
		}
		for _, switchID := range switchIDs {
			row, ok := rows[switchID]
			if ok && row.Attached == nil {
				return fmt.Errorf("VRF %q prerequisite attachment response was malformed for switch %q", vrfName, switchID)
			}
			if !ok || !*row.Attached {
				return missingAttachment(vrfPairs[switchID])
			}
			snapshot[networkVRFPairKey(vrfName, switchID)] = networkVRFWarningState{Row: row, Found: true}
		}
	}
	return nil
}

// validateNetworkVRFAttachmentRows rechecks only the attachment rows after a
// mandatory cleanup; the VRF definition was already checked during preflight.
func (r *networksResource) validateNetworkVRFAttachmentRows(ctx context.Context, fabricName string, values map[string]NetworksValue, pairs map[string]networkAttachmentIdentity) error {
	checked := make(map[string]bool)
	for _, key := range slices.Sorted(maps.Keys(pairs)) {
		pair := pairs[key]
		value, ok := values[pair.NetworkName]
		if !ok || value.VrfName.IsNull() || value.VrfName.IsUnknown() {
			return fmt.Errorf("Network %q has no known VRF for post-cleanup prerequisite check", pair.NetworkName)
		}
		vrfName := value.VrfName.ValueString()
		vrfPair := networkVRFPairKey(vrfName, pair.SwitchID)
		if checked[vrfPair] {
			continue
		}
		rows, err := r.queryNetworkVRFAttachments(ctx, fabricName, vrfName, pair.SwitchID)
		if err != nil {
			return fmt.Errorf("Network %q post-cleanup VRF %q attachment recheck failed on switch %q: %w", pair.NetworkName, vrfName, pair.SwitchID, err)
		}
		row, found := rows[pair.SwitchID]
		if !found || row.Attached == nil || !*row.Attached {
			return fmt.Errorf("Network %q requires VRF %q to remain attached on switch %q after cleanup", pair.NetworkName, vrfName, pair.SwitchID)
		}
		checked[vrfPair] = true
	}
	return nil
}

func (r *networksResource) validateNetworkPortPolicies(ctx context.Context, fabricName string, pairs map[string]networkAttachmentIdentity) error {
	type portPolicy struct{ switchID, port, expected string }
	checks := make(map[string]portPolicy)
	for _, pair := range pairs {
		for _, group := range []struct {
			set      basetypes.SetValue
			expected string
		}{
			{set: pair.Value.SwitchPorts, expected: "trunk"},
			{set: pair.Value.AccessPorts, expected: "accessHost"},
		} {
			configured, known := setStrings(group.set)
			if !known {
				continue
			}
			for _, entry := range configured {
				ports, err := expandNetworkInterfaceRange(entry)
				if err != nil {
					return fmt.Errorf("Network %q switch %q port %q is invalid: %w", pair.NetworkName, pair.SwitchID, entry, err)
				}
				for _, port := range ports {
					key := pair.SwitchID + "\x00" + port + "\x00" + group.expected
					checks[key] = portPolicy{switchID: pair.SwitchID, port: port, expected: group.expected}
				}
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(checks)) {
		check := checks[key]
		client := api.NewInterfaceAPI(r.manageClient.ApiClient, fabricName)
		client.FabricName = url.PathEscape(fabricName)
		client.SwitchId = url.PathEscape(check.switchID)
		client.InterfaceName = check.port
		client.Operation = api.OpInterfaceGetOne
		opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
		response, err := client.Get(opts.Mods(nil)...)
		err = ndapi.ClassifyRequestError(http.MethodGet, client.GetUrl(), response, err)
		if err != nil {
			return fmt.Errorf("switch %q port %q policy lookup failed: %w", check.switchID, check.port, err)
		}
		var detail struct {
			ConfigData struct {
				Mode      string `json:"mode"`
				NetworkOS struct {
					Policy struct {
						PolicyType string `json:"policyType"`
					} `json:"policy"`
				} `json:"networkOS"`
			} `json:"configData"`
		}
		if err := json.Unmarshal(response, &detail); err != nil || detail.ConfigData.Mode == "" || detail.ConfigData.NetworkOS.Policy.PolicyType == "" {
			return fmt.Errorf("switch %q port %q policy response was malformed", check.switchID, check.port)
		}
		mode := strings.ToLower(detail.ConfigData.Mode)
		policy := strings.ToLower(detail.ConfigData.NetworkOS.Policy.PolicyType)
		expected := strings.ToLower(check.expected)
		if (check.expected == "trunk" && (mode != "trunk" || policy != expected)) || (check.expected == "accessHost" && (mode != "access" || policy != expected)) {
			return fmt.Errorf("switch %q port %q has mode %q and policy %q; Network attachment requires %q", check.switchID, check.port, detail.ConfigData.Mode, detail.ConfigData.NetworkOS.Policy.PolicyType, check.expected)
		}
	}
	return nil
}

func networkPairKey(name, switchID string) string { return name + "\x00" + switchID }

func isNotFound(err error) bool { return errors.Is(err, ndapi.ErrNotFound) }

func classifyNetworkRequest(method, requestURL string, response []byte, err error) error {
	return ndapi.ClassifyRequestError(method, requestURL, response, err)
}

func escapedNetworkPath(name string) string { return url.PathEscape(name) }

const networkIdentityPageSize = 500

type networkDefinitionListEnvelope struct {
	Networks *[]NDFCNetworksValue   `json:"networks"`
	Meta     *networkAttachmentMeta `json:"meta"`
	Metadata *networkAttachmentMeta `json:"metadata"`
}

type vrfIdentityListValue struct {
	FabricName string `json:"fabricName"`
	VrfName    string `json:"vrfName"`
	VrfID      *int64 `json:"vrfId"`
}

type vrfIdentityListEnvelope struct {
	VRFs     *[]vrfIdentityListValue `json:"vrfs"`
	Meta     *networkAttachmentMeta  `json:"meta"`
	Metadata *networkAttachmentMeta  `json:"metadata"`
}

// validateNetworkIdentityConflicts performs the list and attachment checks for
// candidate Network IDs and definition VLANs before mutation.
func (r *networksResource) validateNetworkIdentityConflicts(ctx context.Context, fabricName string, values map[string]NetworksValue, candidateNames map[string]struct{}, candidatePairs map[string]networkAttachmentIdentity, removable map[string]struct{}, detaching map[string]struct{}) error {
	idNames := make([]string, 0, len(candidateNames))
	for name := range candidateNames {
		if value, exists := values[name]; exists && isKnownInt64(value.NetworkId) {
			idNames = append(idNames, name)
		}
	}
	vlanPairs := make(map[string]networkAttachmentIdentity)
	for key, pair := range candidatePairs {
		if value, exists := values[pair.NetworkName]; exists && isKnownInt64(value.VlanId) {
			vlanPairs[key] = pair
		}
	}
	if len(idNames) == 0 && len(vlanPairs) == 0 {
		return nil
	}
	networks, err := r.listNetworkDefinitions(ctx, fabricName)
	if err != nil {
		return err
	}
	vrfs, err := r.listVRFIdentities(ctx, fabricName)
	if err != nil {
		return err
	}
	requestedIDs := make(map[int64]string, len(idNames))
	slices.Sort(idNames)
	for _, name := range idNames {
		id := values[name].NetworkId.ValueInt64()
		if previous, duplicate := requestedIDs[id]; duplicate && previous != name {
			return fmt.Errorf("Network %q network_id %d conflicts with Network %q configured in this apply", name, id, previous)
		}
		requestedIDs[id] = name
		for _, remote := range networks {
			if remote.NetworkName == name {
				continue
			}
			if _, removed := removable[remote.NetworkName]; removed {
				continue
			}
			if remote.NetworkId != nil && *remote.NetworkId == id {
				return fmt.Errorf("Network %q network_id %d is already used by Network %q in fabric %q", name, id, remote.NetworkName, fabricName)
			}
		}
		for _, vrf := range vrfs {
			if vrf.VrfID != nil && *vrf.VrfID == id {
				return fmt.Errorf("Network %q network_id %d conflicts with VRF %q in fabric %q", name, id, vrf.VrfName, fabricName)
			}
		}
	}
	return r.validateNetworkVLANConflicts(ctx, fabricName, values, vlanPairs, removable, detaching, networks, vrfs)
}

func (r *networksResource) listNetworkDefinitions(ctx context.Context, fabricName string) ([]NDFCNetworksValue, error) {
	client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	var values []NDFCNetworksValue
	seen := make(map[string]struct{})
	offset, total := 0, -1
	for {
		request := client.ListPage(offset, networkIdentityPageSize)
		response, err := request.Get(opts.Mods(nil)...)
		err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), response, err)
		if err != nil {
			return nil, fmt.Errorf("fabric %q Network identity list failed: %w", fabricName, err)
		}
		var envelope networkDefinitionListEnvelope
		if err := json.Unmarshal(response, &envelope); err != nil || envelope.Networks == nil {
			return nil, fmt.Errorf("fabric %q Network identity list response was malformed", fabricName)
		}
		counts, err := networkCounts(envelope.Meta, envelope.Metadata)
		if err != nil {
			return nil, fmt.Errorf("fabric %q Network identity list counts were invalid", fabricName)
		}
		if total == -1 {
			total = counts.Total
		} else if total != counts.Total {
			return nil, fmt.Errorf("fabric %q Network identity list total changed during pagination", fabricName)
		}
		for _, value := range *envelope.Networks {
			if value.FabricName != fabricName || value.NetworkName == "" {
				return nil, fmt.Errorf("fabric %q Network identity list returned an unexpected identity", fabricName)
			}
			if _, duplicate := seen[value.NetworkName]; duplicate {
				return nil, fmt.Errorf("fabric %q Network identity list returned duplicate Network %q", fabricName, value.NetworkName)
			}
			seen[value.NetworkName] = struct{}{}
			values = append(values, value)
		}
		offset += len(*envelope.Networks)
		if offset > total || counts.Remaining != total-offset {
			return nil, fmt.Errorf("fabric %q Network identity list counts did not match returned rows", fabricName)
		}
		if counts.Remaining == 0 {
			break
		}
		if len(*envelope.Networks) == 0 || offset >= total {
			return nil, fmt.Errorf("fabric %q Network identity list did not make pagination progress", fabricName)
		}
	}
	return values, nil
}

func (r *networksResource) listVRFIdentities(ctx context.Context, fabricName string) ([]vrfIdentityListValue, error) {
	client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	var values []vrfIdentityListValue
	seen := make(map[string]struct{})
	offset, total := 0, -1
	for {
		request := client.VRFIdentityListPage(offset, networkIdentityPageSize)
		response, err := request.Get(opts.Mods(nil)...)
		err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), response, err)
		if err != nil {
			return nil, fmt.Errorf("fabric %q VRF identity list failed: %w", fabricName, err)
		}
		var envelope vrfIdentityListEnvelope
		if err := json.Unmarshal(response, &envelope); err != nil || envelope.VRFs == nil {
			return nil, fmt.Errorf("fabric %q VRF identity list response was malformed", fabricName)
		}
		counts, err := networkCounts(envelope.Meta, envelope.Metadata)
		if err != nil {
			return nil, fmt.Errorf("fabric %q VRF identity list counts were invalid", fabricName)
		}
		if total == -1 {
			total = counts.Total
		} else if total != counts.Total {
			return nil, fmt.Errorf("fabric %q VRF identity list total changed during pagination", fabricName)
		}
		for _, value := range *envelope.VRFs {
			if value.FabricName != fabricName || value.VrfName == "" {
				return nil, fmt.Errorf("fabric %q VRF identity list returned an unexpected identity", fabricName)
			}
			if _, duplicate := seen[value.VrfName]; duplicate {
				return nil, fmt.Errorf("fabric %q VRF identity list returned duplicate VRF %q", fabricName, value.VrfName)
			}
			seen[value.VrfName] = struct{}{}
			values = append(values, value)
		}
		offset += len(*envelope.VRFs)
		if offset > total || counts.Remaining != total-offset {
			return nil, fmt.Errorf("fabric %q VRF identity list counts did not match returned rows", fabricName)
		}
		if counts.Remaining == 0 {
			break
		}
		if len(*envelope.VRFs) == 0 || offset >= total {
			return nil, fmt.Errorf("fabric %q VRF identity list did not make pagination progress", fabricName)
		}
	}
	return values, nil
}

func (r *networksResource) validateNetworkVLANConflicts(ctx context.Context, fabricName string, values map[string]NetworksValue, pairs map[string]networkAttachmentIdentity, removable, detaching map[string]struct{}, networks []NDFCNetworksValue, vrfs []vrfIdentityListValue) error {
	if len(pairs) == 0 {
		return nil
	}
	// Preflight does no writes. Reuse complete exact observations, including
	// empty results, only across candidates in this validation call.
	type attachmentScope struct {
		name, switchID string
	}
	type observedVLAN struct {
		id    int64
		inUse bool
	}
	networkVLANs := make(map[attachmentScope]observedVLAN)
	vrfVLANs := make(map[attachmentScope]observedVLAN)
	keys := slices.Sorted(maps.Keys(pairs))
	type vlanScope struct {
		switchID string
		vlan     int64
	}
	firstPair := make(map[vlanScope]string)
	configuredConflicts := make(map[string]string)
	for _, key := range keys {
		pair := pairs[key]
		vlanID := values[pair.NetworkName].VlanId.ValueInt64()
		for _, network := range networks {
			if network.NetworkName == pair.NetworkName {
				continue
			}
			if _, removed := removable[network.NetworkName]; removed {
				continue
			}
			identity := attachmentScope{name: network.NetworkName, switchID: pair.SwitchID}
			observed, cached := networkVLANs[identity]
			if !cached {
				rows, err := r.queryNetworkAttachments(ctx, fabricName, network.NetworkName, []string{pair.SwitchID})
				if err != nil {
					return fmt.Errorf("Network %q VLAN conflict query for Network %q on switch %q failed: %w", pair.NetworkName, network.NetworkName, pair.SwitchID, err)
				}
				row := rows[pair.SwitchID]
				if row.VLAN != nil && (row.Attached != nil && *row.Attached || row.Status != "notApplicable") {
					observed = observedVLAN{id: *row.VLAN, inUse: true}
				}
				networkVLANs[identity] = observed
			}
			if !observed.inUse || observed.id != vlanID {
				continue
			}
			if _, willDetach := detaching[networkPairKey(network.NetworkName, pair.SwitchID)]; willDetach {
				continue
			}
			return fmt.Errorf("Network %q vlan_id %d conflicts with Network %q attachment on switch %q", pair.NetworkName, vlanID, network.NetworkName, pair.SwitchID)
		}
		for _, vrf := range vrfs {
			identity := attachmentScope{name: vrf.VrfName, switchID: pair.SwitchID}
			observed, cached := vrfVLANs[identity]
			if !cached {
				rows, err := r.queryNetworkVRFAttachments(ctx, fabricName, vrf.VrfName, pair.SwitchID)
				if err != nil {
					return fmt.Errorf("Network %q VLAN conflict query for VRF %q on switch %q failed: %w", pair.NetworkName, vrf.VrfName, pair.SwitchID, err)
				}
				row := rows[pair.SwitchID]
				if row.VLAN != nil && row.Attached != nil && *row.Attached {
					observed = observedVLAN{id: *row.VLAN, inUse: true}
				}
				vrfVLANs[identity] = observed
			}
			if observed.inUse && observed.id == vlanID {
				return fmt.Errorf("Network %q vlan_id %d conflicts with VRF %q attachment on switch %q", pair.NetworkName, vlanID, vrf.VrfName, pair.SwitchID)
			}
		}

		scope := vlanScope{switchID: pair.SwitchID, vlan: vlanID}
		if first, seen := firstPair[scope]; !seen {
			firstPair[scope] = key
		} else if _, recorded := configuredConflicts[first]; !recorded && pairs[first].NetworkName != pair.NetworkName {
			configuredConflicts[first] = pair.NetworkName
		}
	}
	// Report the first candidate conflict in sorted order, after checking ND.
	for _, key := range keys {
		if other, found := configuredConflicts[key]; found {
			pair := pairs[key]
			return fmt.Errorf("Networks %q and %q configure vlan_id %d on switch %q", pair.NetworkName, other, values[pair.NetworkName].VlanId.ValueInt64(), pair.SwitchID)
		}
	}
	return nil
}

func (r *networksResource) queryNetworkVRFAttachments(ctx context.Context, fabricName, vrfName, switchID string) (map[string]networkVRFAttachmentRow, error) {
	rows, err := r.queryNetworkVRFAttachmentRows(ctx, fabricName, []string{vrfName}, []string{switchID})
	if err != nil {
		return nil, err
	}
	if row, found := rows[networkVRFPairKey(vrfName, switchID)]; found {
		return map[string]networkVRFAttachmentRow{switchID: row}, nil
	}
	return nil, nil
}

func (r *networksResource) queryNetworkVRFAttachmentRows(ctx context.Context, fabricName string, vrfNames, switchIDs []string) (map[string]networkVRFAttachmentRow, error) {
	label := "VRF"
	if len(vrfNames) == 1 {
		label = fmt.Sprintf("VRF %q", vrfNames[0])
	}
	if len(vrfNames) == 0 || len(switchIDs) == 0 {
		return nil, fmt.Errorf("%s attachment query requires VRF and switch identities", label)
	}
	expectedVRFs := make(map[string]struct{}, len(vrfNames))
	for _, name := range vrfNames {
		expectedVRFs[name] = struct{}{}
	}
	expectedSwitches := make(map[string]struct{}, len(switchIDs))
	for _, serial := range switchIDs {
		expectedSwitches[serial] = struct{}{}
	}
	payload, err := json.Marshal(map[string][]string{"vrfNames": vrfNames, "switchIds": switchIDs})
	if err != nil {
		return nil, fmt.Errorf("VRF attachment query could not be encoded")
	}
	client := api.NewVrfAPI(r.manageClient.ApiClient, fabricName)
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	rows := make(map[string]networkVRFAttachmentRow)
	offset, total := 0, -1
	for {
		request := client.AttachmentQuery(offset, networkAttachmentPageSize)
		result, requestErr := request.Post(payload, &opts)
		response := []byte(result.Raw)
		requestErr = ndapi.ClassifyRequestError(http.MethodPost, request.PostUrl(), response, requestErr)
		if requestErr != nil {
			return nil, fmt.Errorf("%s attachment query failed: %w", label, requestErr)
		}
		var envelope networkVRFAttachmentEnvelope
		if err := json.Unmarshal(response, &envelope); err != nil || envelope.Attachments == nil {
			return nil, fmt.Errorf("%s attachment query response was malformed", label)
		}
		counts, err := networkCounts(envelope.Meta, envelope.Metadata)
		if err != nil {
			return nil, fmt.Errorf("%s attachment query counts were invalid", label)
		}
		if total == -1 {
			total = counts.Total
		} else if total != counts.Total {
			return nil, fmt.Errorf("%s attachment query total changed during pagination", label)
		}
		for _, row := range *envelope.Attachments {
			_, expectedVRF := expectedVRFs[row.VRFName]
			_, expectedSwitch := expectedSwitches[row.SwitchID]
			if !expectedVRF || !expectedSwitch {
				return nil, fmt.Errorf("%s attachment query returned an unexpected identity", label)
			}
			if row.SwitchFabric != "" && row.SwitchFabric != fabricName {
				return nil, fmt.Errorf("VRF %q attachment on switch %q returned switch fabric %q, expected %q", row.VRFName, row.SwitchID, row.SwitchFabric, fabricName)
			}
			key := networkVRFPairKey(row.VRFName, row.SwitchID)
			if _, duplicate := rows[key]; duplicate {
				return nil, fmt.Errorf("VRF %q attachment query returned duplicate switch %q", row.VRFName, row.SwitchID)
			}
			rows[key] = row
		}
		offset += len(*envelope.Attachments)
		if offset > total || counts.Remaining != total-offset {
			return nil, fmt.Errorf("%s attachment query counts did not match rows", label)
		}
		if counts.Remaining == 0 {
			break
		}
		if len(*envelope.Attachments) == 0 || offset >= total {
			return nil, fmt.Errorf("%s attachment query did not make pagination progress", label)
		}
	}
	return rows, nil
}
