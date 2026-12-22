// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_common

import (
	"context"
	"encoding/json"
	"strings"

	"terraform-provider-nd/internal/common/templates"
)

// resolveCollisionTypeFromTemplateDB queries the live ND TemplateDB for
// the declared parameterType of fieldName under the given policyType.
// Returns "number" or "string" when deterministic, or "" when the
// TemplateDB singleton is not yet initialised (e.g. unit tests) or the
// template/field is unknown.
func resolveCollisionTypeFromTemplateDB(policyType, fieldName string) string {
	// Guard: TemplateDB may not be initialised in unit tests.
	defer func() { recover() }() //nolint:errcheck

	tdb := templates.GetInstance()
	pt := tdb.GetParamTypeForPolicy(context.Background(), policyType, fieldName)
	if pt == "" {
		return ""
	}
	pt = strings.ToLower(pt)
	switch {
	case pt == "integer" || pt == "long" || pt == "float" || pt == "number":
		return "number"
	case pt == "string" || pt == "enum":
		return "string"
	default:
		return ""
	}
}

// collisionFieldDefaults maps (policyType, fieldName) to the default
// value ND expects when the field is omitted. Only required fields are
// listed — optional fields that ND handles gracefully are absent. This
// mirrors the collisionFieldJSONType map in resource_custom_codec.go.
var collisionFieldDefaults = map[string]map[string]string{
	// nx-os L3: mtu defaults to 9216 for routed interfaces.
	"routedHost":       {"mtu": "9216"},
	"endPointLocator":  {"mtu": "9216"},
	"dataBrokerL3Host": {"mtu": "9216"},
	"ipfmL3Port":       {"mtu": "9216"},
	// ios-xe L3: default MTU is 1500.
	"iosXeRoutedHost": {"mtu": "1500"},
	"iosXeNumbered":   {"mtu": "1500"},
}

// fillCollisionFieldDefaults fills empty collision fields (mtu, prefix,
// routingTag) with sensible defaults for templates that require them.
// Some templates (e.g. int_routed_host) require these fields and ND
// rejects requests that omit them. Uses a static map first, then falls
// back to the live TemplateDB. Safe to call when TemplateDB is not
// initialised (no-op for the dynamic path).
func fillCollisionFieldDefaults(ctx context.Context, policy *NDFCNetworkOSPolicyValue) {
	type collisionField struct {
		goField *string
		jsonKey string
	}
	fields := []collisionField{
		{&policy.Mtu, "mtu"},
		{&policy.Prefix, "prefix"},
		{&policy.RoutingTag, "routingTag"},
	}

	// 1. Static defaults — covers the most common required fields.
	if defaults, ok := collisionFieldDefaults[policy.PolicyType]; ok {
		for _, cf := range fields {
			if *cf.goField == "" {
				if val, ok := defaults[cf.jsonKey]; ok {
					*cf.goField = val
				}
			}
		}
	}

	// 2. TemplateDB fallback — covers unknown/new templates dynamically.
	func() {
		defer func() { recover() }() //nolint:errcheck
		tdb := templates.GetInstance()
		info := tdb.GetTemplateForPolicy(ctx, policy.PolicyType)
		if info == nil {
			return
		}
		for _, cf := range fields {
			if *cf.goField != "" {
				continue // already set (by user or static default)
			}
			p, ok := info.ParamByName(cf.jsonKey)
			if !ok || len(p.DefaultValue) == 0 {
				continue
			}
			// The template API returns defaults as JSON strings or numbers.
			var value string
			if err := json.Unmarshal(p.DefaultValue, &value); err != nil {
				var number json.Number
				if err := json.Unmarshal(p.DefaultValue, &number); err != nil {
					continue
				}
				value = number.String()
			}
			if value != "" {
				*cf.goField = value
			}
		}
	}()
}

// copyCollisionFieldsFromServer copies empty collision fields (mtu,
// prefix, routingTag) from the server entry to the plan entry. This
// preserves server values that the user did not explicitly change,
// preventing ND validation errors on PUT when the template requires them.
func copyCollisionFieldsFromServer(plan, server *NDFCNetworkOSPolicyValue) {
	if plan.Mtu == "" && server.Mtu != "" {
		plan.Mtu = server.Mtu
	}
	if plan.Prefix == "" && server.Prefix != "" {
		plan.Prefix = server.Prefix
	}
	if plan.RoutingTag == "" && server.RoutingTag != "" {
		plan.RoutingTag = server.RoutingTag
	}
}
