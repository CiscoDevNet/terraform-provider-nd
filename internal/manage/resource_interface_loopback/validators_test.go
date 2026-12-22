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
	"strings"
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func entry(os, policy string) InterfacesValue {
	return InterfacesValue{NetworkOsType: types.StringValue(os), PolicyType: types.StringValue(policy)}
}

func secondaryList(t *testing.T, ips ...string) types.List {
	t.Helper()
	elems := make([]attr.Value, 0, len(ips))
	for _, ip := range ips {
		v, d := NewSecondaryIpListValue(SecondaryIpListValue{}.AttributeTypes(context.Background()),
			map[string]attr.Value{"ip": types.StringValue(ip), "prefix": types.Int64Value(30)})
		if d.HasError() {
			t.Fatal(d)
		}
		elems = append(elems, v)
	}
	l, d := types.ListValue(SecondaryIpListValue{}.Type(context.Background()), elems)
	if d.HasError() {
		t.Fatal(d)
	}
	return l
}

func run(e InterfacesValue) diag.Diagnostics {
	var dg diag.Diagnostics
	validateEntry(context.Background(), &dg, path.Root("interfaces").AtMapKey("lo"), "lo", e)
	return dg
}

func wantErr(t *testing.T, dg diag.Diagnostics, substr string) {
	t.Helper()
	for _, d := range dg.Errors() {
		if strings.Contains(d.Summary()+d.Detail(), substr) {
			return
		}
	}
	t.Errorf("expected error containing %q, got %v", substr, dg)
}

func TestLoopbackValidEntries(t *testing.T) {
	for os, policies := range loopbackDiscriminatorMatrix {
		for _, p := range policies {
			e := entry(os, p)
			e.AdminState = types.BoolValue(true)
			if dg := run(e); dg.HasError() {
				t.Errorf("(%s,%s) unexpectedly rejected: %v", os, p, dg)
			}
		}
	}
	e := entry("nx-os", "loopback")
	e.Ip, e.Ipv6, e.RouteMapTag = types.StringValue("10.1.1.1"), types.StringValue("fd00::1"), types.Int64Value(100)
	e.VrfInterface, e.Description = types.StringValue("default"), types.StringValue("x")
	if dg := run(e); dg.HasError() {
		t.Errorf("full loopback entry rejected: %v", dg)
	}
	ipfm := entry("nx-os", "ipfmLoopback")
	ipfm.RoutingTag, ipfm.SecondaryIpList = types.StringValue("100"), secondaryList(t, "10.0.0.1", "10.0.0.2")
	if dg := run(ipfm); dg.HasError() {
		t.Errorf("ipfm entry rejected: %v", dg)
	}
}

func TestLoopbackMatrixRejects(t *testing.T) {
	wantErr(t, run(entry("ios-xe", "loopback")), "not valid for network_os_type")
	wantErr(t, run(entry("nx-os", "iosXeLoopback")), "not valid for network_os_type")
}

func TestLoopbackAllowList(t *testing.T) {
	e := entry("nx-os", "loopback")
	e.EnablePim = types.BoolValue(true)
	wantErr(t, run(e), `"enable_pim"`)
	e = entry("ios-xe", "iosXeLoopbackShutNoshut")
	e.Description = types.StringValue("x")
	wantErr(t, run(e), `"description"`)
	e = entry("nx-os", "loopback")
	e.RoutingTag = types.StringValue("100")
	wantErr(t, run(e), `"routing_tag"`)
}

func TestLoopbackUserDefinedContract(t *testing.T) {
	cfg := types.MapValueMust(types.StringType, map[string]attr.Value{"IP": types.StringValue("1.1.1.1")})
	ok := entry("nx-os", "userDefined")
	ok.TemplateName, ok.TemplateConfig = types.StringValue("t"), cfg
	if dg := run(ok); dg.HasError() {
		t.Errorf("valid userDefined rejected: %v", dg)
	}
	e := ok
	e.TemplateName = types.StringNull()
	wantErr(t, run(e), "template_name is required")
	e = ok
	e.TemplateConfig = types.MapNull(types.StringType)
	wantErr(t, run(e), "template_config is required")
	e = ok
	e.TemplateConfig = types.MapValueMust(types.StringType, map[string]attr.Value{})
	wantErr(t, run(e), "template_config is required")
	e = ok
	e.TemplateConfig = types.MapUnknown(types.StringType)
	if dg := run(e); dg.HasError() {
		t.Errorf("unknown template_config must not error at plan time: %v", dg)
	}
	e = ok
	e.Ip = types.StringValue("10.1.1.1")
	wantErr(t, run(e), "not valid for policy_type=userDefined")
	b := entry("nx-os", "loopback")
	b.TemplateName = types.StringValue("t")
	wantErr(t, run(b), "template_name is only valid")
	b = entry("nx-os", "loopback")
	b.TemplateConfig = cfg
	wantErr(t, run(b), "template_config is only valid")
}

func TestLoopbackFormatsAndLengths(t *testing.T) {
	e := entry("nx-os", "loopback")
	e.Ip = types.StringValue("10.1.1.1/32")
	wantErr(t, run(e), "Invalid IPv4")
	e = entry("nx-os", "loopback")
	e.Ipv6 = types.StringValue("10.1.1.1")
	wantErr(t, run(e), "Invalid IPv6")
	e = entry("ios-xe", "iosXeUnderlayLoopback")
	e.SecondaryIp = types.StringValue("300.1.1.1")
	wantErr(t, run(e), "Invalid IPv4")
	e = entry("ios-xe", "iosXeLoopback")
	e.Description = types.StringValue(strings.Repeat("a", 201))
	wantErr(t, run(e), "at most 200")
	e = entry("nx-os", "loopback")
	e.Description = types.StringValue(strings.Repeat("a", 254))
	if dg := run(e); dg.HasError() {
		t.Errorf("254-char nx-os description rejected: %v", dg)
	}
	ipfm := entry("nx-os", "ipfmLoopback")
	ipfm.SecondaryIpList = secondaryList(t, "10.0.0.1", "bad")
	wantErr(t, run(ipfm), "Invalid IPv4")
	ipfm.SecondaryIpList = secondaryList(t, "10.0.0.1", "10.0.0.1")
	if dg := run(ipfm); dg.HasError() || dg.WarningsCount() != 1 {
		t.Errorf("duplicate secondary IP should warn once, got %v", dg)
	}
}

func TestLoopbackSwitchIdExclusion(t *testing.T) {
	withSw := entry("nx-os", "loopback")
	withSw.SwitchId = types.StringValue("S1")
	noSw := entry("nx-os", "loopback")
	blankSw := entry("nx-os", "loopback")
	blankSw.SwitchId = types.StringValue("")
	cases := []struct {
		name    string
		rsc     types.String
		entries map[string]InterfacesValue
		ok      bool
	}{
		{"both levels", types.StringValue("S1"), map[string]InterfacesValue{"a": withSw}, false},
		{"neither", types.StringNull(), map[string]InterfacesValue{"a": noSw}, false},
		{"resource only", types.StringValue("S1"), map[string]InterfacesValue{"a": noSw}, true},
		{"per-entry only", types.StringNull(), map[string]InterfacesValue{"a": withSw}, true},
		{"blank resource level", types.StringValue("  "), map[string]InterfacesValue{"a": noSw}, false},
		{"blank entry level", types.StringNull(), map[string]InterfacesValue{"a": blankSw}, false},
		{"unknown resource level", types.StringUnknown(), map[string]InterfacesValue{"a": noSw}, true},
	}
	for _, tc := range cases {
		var dg diag.Diagnostics
		if got := validateSwitchIds(&dg, tc.rsc, tc.entries); got != tc.ok || dg.HasError() == tc.ok {
			t.Errorf("%s: ok=%v diags=%v", tc.name, got, dg)
		}
	}
}

func TestImportFilterSystemManaged(t *testing.T) {
	mk := func(pt string) resource_interface_common.NDFCInterfacesValue {
		v := resource_interface_common.NDFCInterfacesValue{}
		v.ConfigData.NetworkOS.Policy.PolicyType = pt
		return v
	}
	data := &resource_interface_common.NDFCInterfaceCommonModel{Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{
		"loopback0": mk("underlayLoopback"), "loopback100": mk("loopback"), "loopback1": mk("vrfLoopback")}}
	var dg diag.Diagnostics
	if !filterImportable(&dg, data) || dg.WarningsCount() != 1 || len(data.Interfaces) != 1 {
		t.Errorf("expected only loopback100 kept with one warning: %v %v", data.Interfaces, dg)
	}
	for pt := range systemManagedPolicyTypes {
		data = &resource_interface_common.NDFCInterfaceCommonModel{Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"x": mk(pt)}}
		dg = nil
		if filterImportable(&dg, data) || !dg.HasError() {
			t.Errorf("%s should be rejected on import", pt)
		}
	}
	data = &resource_interface_common.NDFCInterfaceCommonModel{Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"e": mk("accessHost")}}
	dg = nil
	if filterImportable(&dg, data) {
		t.Error("non-loopback policy should be rejected on import")
	}
}

func TestWarnPolicyMismatch(t *testing.T) {
	var dg diag.Diagnostics
	warnPolicyMismatch(&dg, map[string]string{"a": "loopback", "b": "loopback"}, map[string]string{"a": "underlayLoopback", "b": "loopback"})
	if dg.WarningsCount() != 1 || dg.HasError() {
		t.Errorf("expected one warning, got %v", dg)
	}
}
