package datasource_interface

import (
	"context"
	"encoding/json"
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

func TestSupportedInterfaceTypes(t *testing.T) {
	for _, test := range []struct {
		name string
		want bool
	}{
		{"ethernet", true}, {"vpc", true}, {"portChannel", false},
		{"loopback", false}, {"svi", false}, {"management", false},
		{"nve", false}, {"subInterface", false}, {"tunnel", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := isSupportedInterfaceType(test.name); got != test.want {
				t.Fatalf("supported = %t, want %t", got, test.want)
			}
		})
	}
}

func TestInheritedModelMapsVpcResponse(t *testing.T) {
	entries := []json.RawMessage{json.RawMessage(`{"interfaceName":"vpc52","interfaceType":"vpc","switchId":"serial","operData":{"mtu":"invalid"},"configData":{"mode":"access","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"accessVpcHost","peerSwitchId":"peer","accessVlan":"100","adminState":"true","mtu":"jumbo","peer1PortChannelId":52}}}}`)}
	interfaces, err := selectInterfaces(entries, "vpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	data := resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", SwitchId: "serial", InterfaceType: "vpc", Interfaces: interfaces}
	var model InterfaceModel
	if diagnostics := setInterfaceModelData(context.Background(), &model, &data); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	var values map[string]InterfacesValue
	if diagnostics := model.Interfaces.ElementsAs(context.Background(), &values, false); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	entry := values["vpc52"]
	if entry.Mode.ValueString() != "access" || entry.PolicyType.ValueString() != "accessVpcHost" || entry.PeerSwitchId.ValueString() != "peer" || entry.AccessVlan.ValueInt64() != 100 || !entry.AdminState.ValueBool() || entry.Mtu.ValueString() != "jumbo" || entry.Peer1PortChannelId.ValueInt64() != 52 {
		t.Fatalf("unexpected mapped interface: %+v", entry)
	}
	if model.InterfaceType.ValueString() != "vpc" || model.FabricName.ValueString() != "fab" {
		t.Fatalf("datasource filters were not preserved: %+v", model)
	}
}

func TestSelectInterfacesSkipsUnselectedResponses(t *testing.T) {
	entries := []json.RawMessage{
		json.RawMessage(`{"interfaceName":"loopback0","interfaceType":"loopback","configData":{"networkOS":{"policy":{"accessVlan":{}}}}}`),
		json.RawMessage(`{"interfaceName":"vpc1","interfaceType":"vpc","configData":{"networkOS":{"policy":{"accessVlan":"100"}}}}`),
		json.RawMessage(`{"interfaceName":"vpc2","interfaceType":"vpc","configData":{"networkOS":{"policy":{"accessVlan":{}}}}}`),
	}
	selected, err := selectInterfaces(entries, "vpc", map[string]struct{}{"vpc1": {}})
	if err != nil || len(selected) != 1 {
		t.Fatalf("select interfaces: selected=%v error=%v", selected, err)
	}
	if _, ok := selected["vpc1"]; !ok {
		t.Fatal("selected interface missing")
	}
}

func TestSelectInterfacesRejectsInvalidSelectedResponses(t *testing.T) {
	tests := []struct {
		name    string
		entries []json.RawMessage
	}{
		{"invalid field", []json.RawMessage{json.RawMessage(`{"interfaceName":"vpc1","interfaceType":"vpc","configData":{"networkOS":{"policy":{"accessVlan":{}}}}}`)}},
		{"missing name", []json.RawMessage{json.RawMessage(`{"interfaceType":"vpc"}`)}},
		{"duplicate", []json.RawMessage{json.RawMessage(`{"interfaceName":"vpc1","interfaceType":"vpc"}`), json.RawMessage(`{"interfaceName":"vpc1","interfaceType":"vpc"}`)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := selectInterfaces(test.entries, "vpc", nil); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
