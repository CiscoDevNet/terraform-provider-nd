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
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

// One fixture per built-in policy + userDefined, in ND GET/POST wire shape
// (operData omitted).
var roundTripCases = []struct{ name, payload string }{
	{"nx-os loopback", `{"switchId":"9R518K2AT3R","interfaceName":"loopback200","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"loopback","adminState":true,"description":"tf probe","ip":"10.200.0.1","ipv6":"fd00::1","routeMapTag":12345,"vrfInterface":"default","extraConfig":"no shutdown"}}}}`},
	{"nx-os ipfmLoopback", `{"switchId":"9R518K2AT3R","interfaceName":"loopback201","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"ipfmLoopback","adminState":true,"advertiseLoopback":true,"ip":"10.201.0.1","isServiceReflect":false,"routingTag":"100","secondaryIpList":[{"ip":"10.201.1.1","prefix":30},{"ip":"10.201.0.9","prefix":31}],"vrfInterface":"default"}}}}`},
	{"ios-xe csr1kvLoopback", `{"switchId":"FDO1","interfaceName":"loopback1","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"ios-xe","policy":{"policyType":"csr1kvLoopback","adminState":true,"extraConfig":"ip ospf 1 area 0"}}}}`},
	{"ios-xe csrLoopback", `{"switchId":"FDO1","interfaceName":"loopback2","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"ios-xe","policy":{"policyType":"csrLoopback","adminState":true,"description":"csr","ip":"10.0.0.2","vrfInterface":"red"}}}}`},
	{"ios-xe iosXeInternalLoopback", `{"switchId":"FDO1","interfaceName":"loopback3","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"ios-xe","policy":{"policyType":"iosXeInternalLoopback","adminState":false,"description":"internal","enablePim":true,"ip":"10.0.0.3","ipv6":"2001:db8::3","vrfInterface":"blue"}}}}`},
	{"ios-xe iosXeLoopback", `{"switchId":"FDO1","interfaceName":"loopback4","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"ios-xe","policy":{"policyType":"iosXeLoopback","adminState":true,"description":"general","ip":"10.0.0.4","vrfInterface":"mgmt"}}}}`},
	{"ios-xe iosXeLoopbackShutNoshut", `{"switchId":"FDO1","interfaceName":"loopback5","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"ios-xe","policy":{"policyType":"iosXeLoopbackShutNoshut","adminState":false}}}}`},
	{"ios-xe iosXeUnderlayLoopback", `{"switchId":"FDO1","interfaceName":"loopback6","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"ios-xe","policy":{"policyType":"iosXeUnderlayLoopback","adminState":true,"description":"vtep","ip":"10.0.0.6","secondaryIp":"10.0.0.7"}}}}`},
	{"userDefined", `{"switchId":"9R518K2AT3R","interfaceName":"loopback7","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"userDefined","templateName":"tf_at_loopback","templateConfig":{"IP":"10.7.7.7","DESC":"x"}}}}}`},
}

func decode(t *testing.T, b []byte) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("decode: %v\n%s", err, b)
	}
	return m
}

// TestInterfaceLoopbackModelRoundTrip: ND JSON → common model → TF model →
// common model → PreMarshal → JSON must equal the original structurally.
// This exercises the generated SetValue/GetModelData for every attribute
// and proves mode is re-injected even though it is hidden from the schema.
func TestInterfaceLoopbackModelRoundTrip(t *testing.T) {
	ctx := context.Background()
	for _, tc := range roundTripCases {
		t.Run(tc.name, func(t *testing.T) {
			var entry resource_interface_common.NDFCInterfacesValue
			if err := json.Unmarshal([]byte(tc.payload), &entry); err != nil {
				t.Fatalf("unmarshal fixture: %v", err)
			}
			in := &resource_interface_common.NDFCInterfaceCommonModel{
				FabricName: "f1",
				Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{entry.InterfaceName: entry},
			}
			var tf InterfaceLoopbackModel
			if d := tf.SetModelData(in); d.HasError() {
				t.Fatalf("SetModelData: %v", d)
			}
			out := tf.GetModelData()
			if got := out.Interfaces[entry.InterfaceName].ConfigData.Mode; got != "" {
				t.Fatalf("mode should not survive the TF model (tf_hide), got %q", got)
			}
			tf.PreMarshal(ctx, out)
			raw, err := json.Marshal(out.Interfaces[entry.InterfaceName])
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if want, got := decode(t, []byte(tc.payload)), decode(t, raw); !reflect.DeepEqual(want, got) {
				t.Errorf("round trip mismatch\nwant: %v\n got: %v", want, got)
			}
		})
	}
}

// TestPreMarshalIpfmVrfDefault: ND rejects ipfmLoopback without vrfInterface,
// so PreMarshal sends "default" when unset — and only for ipfmLoopback.
func TestPreMarshalIpfmVrfDefault(t *testing.T) {
	ipfm := resource_interface_common.NDFCInterfacesValue{}
	ipfm.ConfigData.NetworkOS.Policy.PolicyType = "ipfmLoopback"
	lo := resource_interface_common.NDFCInterfacesValue{}
	lo.ConfigData.NetworkOS.Policy.PolicyType = "loopback"
	custom := resource_interface_common.NDFCInterfacesValue{}
	custom.ConfigData.NetworkOS.Policy.PolicyType = "ipfmLoopback"
	custom.ConfigData.NetworkOS.Policy.VrfInterface = "red"
	data := &resource_interface_common.NDFCInterfaceCommonModel{
		FabricName: "f1", SwitchId: "S1",
		Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"loopback1": ipfm, "loopback2": lo, "loopback3": custom},
	}
	(&InterfaceLoopbackModel{}).PreMarshal(context.Background(), data)
	for name, want := range map[string]string{"loopback1": "default", "loopback2": "", "loopback3": "red"} {
		e := data.Interfaces[name]
		if got := e.ConfigData.NetworkOS.Policy.VrfInterface; got != want {
			t.Errorf("%s vrfInterface: got %q want %q", name, got, want)
		}
		if e.ConfigData.Mode != "managed" || e.InterfaceType != "loopback" || e.InterfaceName != name || e.SwitchId != "S1" {
			t.Errorf("%s: fixed fields not injected: %+v", name, e)
		}
	}
	if data.Id != "f1/S1/loopback1,loopback2,loopback3" {
		t.Errorf("id: got %q", data.Id)
	}
}

// TestPreMarshalIdPerEntrySwitch: entries on a non-default switch are
// encoded as switch:name in the id.
func TestPreMarshalIdPerEntrySwitch(t *testing.T) {
	a := resource_interface_common.NDFCInterfacesValue{SwitchId: "S2"}
	data := &resource_interface_common.NDFCInterfaceCommonModel{
		FabricName: "f1",
		Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"loopback9": a, "loopback1": {SwitchId: "S2"}},
	}
	(&InterfaceLoopbackModel{}).PreMarshal(context.Background(), data)
	if data.Id != "f1//S2:loopback1,S2:loopback9" {
		t.Errorf("id: got %q", data.Id)
	}
}

// TestSecondaryIpListOrderPreserved: ND preserves order; so must the codec.
func TestSecondaryIpListOrderPreserved(t *testing.T) {
	var entry resource_interface_common.NDFCInterfacesValue
	if err := json.Unmarshal([]byte(roundTripCases[1].payload), &entry); err != nil {
		t.Fatal(err)
	}
	var tf InterfaceLoopbackModel
	tf.SetModelData(&resource_interface_common.NDFCInterfaceCommonModel{
		Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"loopback201": entry}})
	got := tf.GetModelData().Interfaces["loopback201"].ConfigData.NetworkOS.Policy.SecondaryIpList
	if len(got) != 2 || got[0].Ip != "10.201.1.1" || got[1].Ip != "10.201.0.9" || *got[1].Prefix != 31 {
		t.Errorf("order/content not preserved: %+v", got)
	}
}

// TestPostUnmarshalUserDefinedTemplateConfig verifies that internal template
// keys injected by ND on GET are stripped during PostUnmarshal.
func TestPostUnmarshalUserDefinedTemplateConfig(t *testing.T) {
	const got = `{"switchId":"S1","interfaceName":"loopback204","interfaceType":"loopback","configData":{"mode":"managed","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"userDefined","templateConfig":{"ADMIN_STATE":"true","DESC":"tf ud probe","FABRIC_NAME":"f1","INTF_NAME":"loopback204","IP":"10.204.0.1","POLICY_ID":"POLICY-942200","PRIORITY":"500"},"templateName":"tfatloopbackud"}}}}`
	fresh := func() *resource_interface_common.NDFCInterfaceCommonModel {
		var e resource_interface_common.NDFCInterfacesValue
		if err := json.Unmarshal([]byte(got), &e); err != nil {
			t.Fatal(err)
		}
		return &resource_interface_common.NDFCInterfaceCommonModel{Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"loopback204": e}}
	}
	// With prior config: keep only configured keys.
	priorEntry := resource_interface_common.NDFCInterfacesValue{}
	priorEntry.ConfigData.NetworkOS.Policy.PolicyType = "userDefined"
	priorEntry.ConfigData.NetworkOS.Policy.TemplateName = "tfatloopbackud"
	priorEntry.ConfigData.NetworkOS.Policy.TemplateConfig = map[string]string{"IP": "10.204.0.1", "DESC": "tf ud probe"}
	var tf InterfaceLoopbackModel
	tf.SetModelData(&resource_interface_common.NDFCInterfaceCommonModel{Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"loopback204": priorEntry}})
	data := fresh()
	tf.PostUnmarshal(context.Background(), data)
	if want := map[string]string{"IP": "10.204.0.1", "DESC": "tf ud probe"}; !reflect.DeepEqual(data.Interfaces["loopback204"].ConfigData.NetworkOS.Policy.TemplateConfig, want) {
		t.Errorf("filtered config: got %v", data.Interfaces["loopback204"].ConfigData.NetworkOS.Policy.TemplateConfig)
	}
	// Import (no prior): drop only ND-internal keys.
	data = fresh()
	(&InterfaceLoopbackModel{}).PostUnmarshal(context.Background(), data)
	if want := map[string]string{"ADMIN_STATE": "true", "IP": "10.204.0.1", "DESC": "tf ud probe"}; !reflect.DeepEqual(data.Interfaces["loopback204"].ConfigData.NetworkOS.Policy.TemplateConfig, want) {
		t.Errorf("import config: got %v", data.Interfaces["loopback204"].ConfigData.NetworkOS.Policy.TemplateConfig)
	}
}

// TestSecondaryIpListEmptyOmitted: an empty/absent list is omitted from the
// wire payload and reads back as null.
func TestSecondaryIpListEmptyOmitted(t *testing.T) {
	e := resource_interface_common.NDFCInterfacesValue{}
	e.ConfigData.NetworkOS.Policy.PolicyType = "ipfmLoopback"
	e.ConfigData.NetworkOS.Policy.SecondaryIpList = resource_interface_common.NDFCSecondaryIpListValues{}
	raw, err := json.Marshal(e)
	if err != nil || strings.Contains(string(raw), "secondaryIpList") {
		t.Fatalf("empty list should be omitted: %s %v", raw, err)
	}
	var tf InterfaceLoopbackModel
	tf.SetModelData(&resource_interface_common.NDFCInterfaceCommonModel{
		Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"loopback1": e}})
	if !tf.GetInterfacesMap(context.Background())["loopback1"].SecondaryIpList.IsNull() {
		t.Error("empty list should read back as null")
	}
}
