// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"context"
	"strings"
	"time"
)

const DefinitionRemoveMaxRetries = 3

// IsFabricResyncRemovalRejection identifies an explicit per-definition rejection.
// Callers must first establish exact result identity and complete accounting.
func IsFabricResyncRemovalRejection(status, message string) bool {
	message = strings.ReplaceAll(strings.ToLower(message), "fabric resync", "fabric re-sync")
	return status == "failed" && (strings.Contains(message, "fabric re-sync is in progress") ||
		strings.Contains(message, "please do a fabric re-sync and try again"))
}

func WaitForDefinitionRemoveRetry(ctx context.Context) error {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
	return ctx.Err()
}
