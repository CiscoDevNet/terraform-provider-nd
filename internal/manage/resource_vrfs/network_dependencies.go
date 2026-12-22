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
	"net/http"
	"slices"
	"strings"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/manage/api"

	"github.com/netascode/go-nd"
)

const networkDependencyPageSize = 500
const maxNetworkReferenceNameCharacters = 128

type networkVRFReference struct {
	FabricName  string `json:"fabricName"`
	NetworkName string `json:"networkName"`
	NetworkMode string `json:"networkMode"`
	VRFName     string `json:"vrfName"`
}

type networkVRFReferencePage struct {
	Networks *[]networkVRFReference `json:"networks"`
	Meta     *attachmentMetadata    `json:"meta"`
	Metadata *attachmentMetadata    `json:"metadata"`
}

// checkVRFNetworkDependencies runs before any part of a definition removal.
// Network definitions outside Terraform state can still prevent removal.
func (r *vrfsResource) checkVRFNetworkDependencies(ctx context.Context, fabricName string, names []string) error {
	if len(names) == 0 {
		return nil
	}

	targets := make(map[string]string, len(names))
	for _, name := range names {
		targets[foldDefinitionName(name)] = name
	}
	client := api.NewNetworkAPI(r.manageClient.ApiClient, fabricName)
	mods := (&ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}).Mods(nil)
	matches, err := listNetworkVRFReferences(client, fabricName, targets, mods)
	if err != nil {
		return fmt.Errorf("Cannot verify Network references for VRFs scheduled for removal from fabric %q. %w", fabricName, err)
	}

	// The collection may still list a Network Terraform removed or reassigned.
	// Confirm only the possible blockers with exact definition reads.
	var blockers []string
	for _, name := range matches {
		request := client.Definition(name)
		response, err := request.Get(mods...)
		err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), response, err)
		if errors.Is(err, ndapi.ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("Cannot verify Network references for VRFs scheduled for removal from fabric %q. %w",
				fabricName, networkDependencyReadError(err, fmt.Sprintf("Network %q", name)))
		}
		var reference networkVRFReference
		if json.Unmarshal(response, &reference) != nil || !reference.validForFabric(fabricName) || reference.NetworkName != name {
			return fmt.Errorf("Cannot verify Network references for VRFs scheduled for removal from fabric %q. The exact response for Network %q was invalid or returned a different identity.", fabricName, name)
		}
		if target, ok := reference.targetVRF(targets); ok {
			if reference.VRFName == target {
				blockers = append(blockers, fmt.Sprintf("Cannot remove VRF %q from fabric %q because Network %q still references it.", target, fabricName, name))
			} else {
				blockers = append(blockers, fmt.Sprintf("Cannot remove VRF %q from fabric %q because Network %q references it as %q with different letter case.", target, fabricName, name, reference.VRFName))
			}
		}
	}
	if len(blockers) == 0 {
		return nil
	}
	if len(blockers) == 1 {
		return errors.New(blockers[0] + " Remove the Network or move it to another VRF first, then retry.")
	}
	sample, remaining := sampleVRFDiagnosticItems(blockers)
	detail := strings.Join(sample, "\n")
	if remaining != "" {
		detail += "\nAdditional Network references " + remaining + "."
	}
	return errors.New(detail + " Remove the Networks or move them to other VRFs first, then retry.")
}

func listNetworkVRFReferences(client *api.NetworkAPI, fabricName string, targets map[string]string, mods []func(*nd.Req)) ([]string, error) {
	var matches []string
	seen := make(map[string]struct{})
	total := -1
	for offset := 0; ; {
		request := client.ListPageByName(offset, networkDependencyPageSize)
		response, err := request.Get(mods...)
		if err = ndapi.ClassifyRequestError(http.MethodGet, request.GetUrl(), response, err); err != nil {
			return nil, networkDependencyReadError(err, "the Network list")
		}
		var page networkVRFReferencePage
		if json.Unmarshal(response, &page) != nil || page.Networks == nil {
			return nil, fmt.Errorf("Nexus Dashboard returned a malformed Network list.")
		}
		counts, err := normalizedAttachmentCounts(page.Meta, page.Metadata)
		if err != nil {
			return nil, fmt.Errorf("Nexus Dashboard returned invalid Network list counts.")
		}
		if total == -1 {
			total = counts.Total
		}
		rows := *page.Networks
		nextOffset := offset + len(rows)
		if counts.Total != total || nextOffset > total || counts.Remaining != total-nextOffset ||
			(counts.Remaining != 0 && len(rows) == 0) {
			return nil, fmt.Errorf("Nexus Dashboard returned inconsistent Network list pagination.")
		}
		for _, reference := range rows {
			if !reference.validForFabric(fabricName) {
				return nil, fmt.Errorf("The Network list contained an invalid identity or a row from another fabric.")
			}
			key := foldDefinitionName(reference.NetworkName)
			if _, duplicate := seen[key]; duplicate {
				return nil, fmt.Errorf("The Network list returned duplicate Network identity %q.", reference.NetworkName)
			}
			seen[key] = struct{}{}
			if _, matchesVRF := reference.targetVRF(targets); matchesVRF {
				matches = append(matches, reference.NetworkName)
			}
		}
		if counts.Remaining == 0 {
			slices.Sort(matches)
			return matches, nil
		}
		offset = nextOffset
	}
}

func (reference networkVRFReference) validForFabric(fabricName string) bool {
	return reference.FabricName == fabricName &&
		reference.NetworkName != "." && reference.NetworkName != ".." &&
		validateIdentityComponent("Network name", reference.NetworkName, maxNetworkReferenceNameCharacters) == nil &&
		validateIdentityComponent("VRF name", reference.VRFName, maxVRFNameCharacters) == nil
}

func (reference networkVRFReference) targetVRF(targets map[string]string) (string, bool) {
	if reference.NetworkMode == "layer2" && reference.VRFName == "NA" {
		return "", false
	}
	target, ok := targets[foldDefinitionName(reference.VRFName)]
	return target, ok
}

func networkDependencyReadError(err error, endpoint string) error {
	var requestErr *ndapi.RequestError
	switch {
	case errors.As(err, &requestErr):
		if requestErr.StatusCode == http.StatusForbidden {
			return fmt.Errorf("Nexus Dashboard denied access to %s (HTTP 403).", endpoint)
		}
		return fmt.Errorf("Nexus Dashboard could not read %s (HTTP %d).", endpoint, requestErr.StatusCode)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	default:
		return fmt.Errorf("The request for %s failed.", endpoint)
	}
}
