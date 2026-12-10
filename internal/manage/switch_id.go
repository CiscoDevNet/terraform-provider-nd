// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package manage

import "context"

// PreserveSwitchIDs keeps each configured identifier when inventory shows it
// is the same switch as a member returned by the controller. A management IP
// therefore stays in Terraform state after the API returns that switch's
// serial. Returned members that no configured identifier resolves to are
// kept as the controller sent them, so a switch change remains visible.
func PreserveSwitchIDs(ctx context.Context, db *SwitchDB, configured, returned []string) []string {
	if len(configured) == 0 {
		return append([]string(nil), returned...)
	}

	returnedSet := make(map[string]bool, len(returned))
	for _, id := range returned {
		returnedSet[id] = true
	}

	matched := make(map[string]bool, len(returned))
	preserved := make([]string, 0, len(configured)+len(returned))
	seen := make(map[string]bool, len(configured))
	for _, id := range configured {
		serial := canonicalSwitchSerial(ctx, db, id)
		if serial == "" || !returnedSet[serial] {
			continue
		}
		if !seen[id] {
			preserved = append(preserved, id)
			seen[id] = true
		}
		matched[serial] = true
	}
	for _, id := range returned {
		if matched[id] || seen[id] {
			continue
		}
		preserved = append(preserved, id)
		seen[id] = true
	}
	return preserved
}

// canonicalSwitchSerial returns the inventory serial for a configured serial
// or management IP. An identifier that is not in inventory is returned unchanged
// so an exact serial match can still be preserved.
func canonicalSwitchSerial(ctx context.Context, db *SwitchDB, id string) string {
	if db == nil || id == "" {
		return id
	}
	entry, ok := db.GetSwitchByID(ctx, id)
	if !ok || entry.SerialNumber == "" {
		return id
	}
	return entry.SerialNumber
}
