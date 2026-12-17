// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_loopback

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"terraform-provider-nd/internal/common/templates"
	"terraform-provider-nd/internal/manage/resource_interface_common"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

const (
	interfaceTypeLoopback = "loopback"
	// modeManaged is the only mode loopback interfaces support. `mode` is
	// tf_hide in the schema, so it is injected here before every payload.
	modeManaged = "managed"
	// defaultVrf is sent for ipfmLoopback when vrf_interface is unset:
	// ND rejects ipfmLoopback without vrfInterface even though the OpenAPI
	// schema documents "default" as its default.
	defaultVrf = "default"
)

// GetFabricName returns the fabric name from the Terraform model.
func (v *InterfaceLoopbackModel) GetFabricName() string {
	return v.FabricName.ValueString()
}

// GetInterfaceType returns the discriminator used for handler dispatch and
// payload interfaceType injection.
func (v *InterfaceLoopbackModel) GetInterfaceType() string {
	return interfaceTypeLoopback
}

// PreMarshal injects per-entry fields that are fixed per resource
// (interfaceType, mode), derived from the map key (interfaceName), defaulted
// from the resource level (switchId), or required by ND (vrfInterface for
// ipfmLoopback). It also recomputes the resource id. The common CRUD backend
// calls this before any POST/PUT marshalling and before reads.
func (v *InterfaceLoopbackModel) PreMarshal(_ context.Context, data *resource_interface_common.NDFCInterfaceCommonModel) {
	if data == nil {
		return
	}
	defaultSwitch := strings.TrimSpace(data.SwitchId)
	names := make([]string, 0, len(data.Interfaces))
	for name, entry := range data.Interfaces {
		entry.InterfaceName = name
		entry.InterfaceType = interfaceTypeLoopback
		entry.ConfigData.Mode = modeManaged
		if strings.TrimSpace(entry.SwitchId) == "" && defaultSwitch != "" {
			entry.SwitchId = defaultSwitch
		}
		p := &entry.ConfigData.NetworkOS.Policy
		if p.PolicyType == "ipfmLoopback" && p.VrfInterface == "" {
			p.VrfInterface = defaultVrf
		}
		data.Interfaces[name] = entry
		names = append(names, name)
	}
	// Resource id: `<fabric>/<switch_id>/<csv of [switch:]name>`, sorted by
	// name so it is deterministic across adds/removes.
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, n := range names {
		if sid := data.Interfaces[n].SwitchId; sid != "" && sid != defaultSwitch {
			parts = append(parts, sid+":"+n)
		} else {
			parts = append(parts, n)
		}
	}
	data.Id = data.FabricName + "/" + defaultSwitch + "/" + strings.Join(parts, ",")
}

// ndInternalTemplateKeys are injected by ND into a userDefined
// templateConfig on GET and are never user input.
var ndInternalTemplateKeys = map[string]bool{
	"FABRIC_NAME": true, "INTF_NAME": true, "POLICY_ID": true, "PRIORITY": true, "SERIAL_NUMBER": true,
}

// PostUnmarshal trims the ND GET response before it is written to state.
// For userDefined entries ND echoes back every template variable (including
// defaults and internal keys), which would otherwise show as drift against
// the user's template_config. Keep only the keys the user configured; when
// there is no prior config (import) drop just the ND-internal keys. Runs
// before SetModelData, so the receiver still holds the prior TF values.
func (v *InterfaceLoopbackModel) PostUnmarshal(_ context.Context, data *resource_interface_common.NDFCInterfaceCommonModel) {
	prior := v.GetModelData().Interfaces
	for name, entry := range data.Interfaces {
		p := &entry.ConfigData.NetworkOS.Policy
		if p.PolicyType != policyUserDefined || p.TemplateConfig == nil {
			continue
		}
		want := prior[name].ConfigData.NetworkOS.Policy.TemplateConfig
		kept := make(map[string]string, len(p.TemplateConfig))
		for k, val := range p.TemplateConfig {
			if (want == nil && !ndInternalTemplateKeys[k]) || (want != nil && hasKey(want, k)) {
				kept[k] = val
			}
		}
		p.TemplateConfig = kept
		data.Interfaces[name] = entry
	}
}

func hasKey(m map[string]string, k string) bool {
	_, ok := m[k]
	return ok
}

// GetInterfacesMap extracts the typed InterfacesValue map from the TF
// model's Interfaces attribute. Returns nil if the map is null/unknown
// or conversion fails.
func (v *InterfaceLoopbackModel) GetInterfacesMap(ctx context.Context) map[string]InterfacesValue {
	if v.Interfaces.IsNull() || v.Interfaces.IsUnknown() {
		return nil
	}
	entries := make(map[string]InterfacesValue, len(v.Interfaces.Elements()))
	if diags := v.Interfaces.ElementsAs(ctx, &entries, false); diags.HasError() {
		return nil
	}
	return entries
}

// validateAttrsAgainstTemplate queries the live ND Template Library for
// each unique policyType in the plan and warns about attributes that are
// not declared in the template's parameter list. Warnings only: ND is the
// final authority.
func validateAttrsAgainstTemplate(ctx context.Context, dg *diag.Diagnostics, model *InterfaceLoopbackModel) {
	tdb := templates.GetInstance()
	for name, entry := range model.GetInterfacesMap(ctx) {
		pt := entry.PolicyType.ValueString()
		if pt == "" || pt == policyUserDefined {
			continue
		}
		allowed := tdb.AllowedTFNamesForPolicy(ctx, pt)
		if allowed == nil {
			// Template not reachable — the plan-time allow-list already ran.
			continue
		}
		for attr := range configuredPolicyAttrs(entry) {
			if !allowed[attr] {
				dg.AddWarning(
					"Attribute may not be valid for this policy_type (live check)",
					fmt.Sprintf("Interface %q uses policy_type=%q whose ND template does not "+
						"declare attribute %q. ND may reject or ignore this value.", name, pt, attr),
				)
			}
		}
	}
}
