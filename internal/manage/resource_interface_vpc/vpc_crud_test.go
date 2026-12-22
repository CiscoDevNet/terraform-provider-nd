package resource_interface_vpc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/manage/resource_interface_common"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/netascode/go-nd"
)

func vpcTestClient(test *testing.T, handler http.HandlerFunc) *nd.Client {
	test.Helper()
	server := httptest.NewServer(handler)
	test.Cleanup(server.Close)
	client, err := nd.NewClient(server.URL, "/api/v1", "", "", "", false, nd.MaxRetries(0))
	if err != nil {
		test.Fatal(err)
	}
	client.Token = "test-token"
	client.AuthTimeStamp = time.Now()
	client.AuthTokenTimeout = time.Hour
	return &client
}

func vpcTestEntry(switchID, mode, policy string) resource_interface_common.NDFCInterfacesValue {
	return resource_interface_common.NDFCInterfacesValue{SwitchId: switchID, ConfigData: resource_interface_common.NDFCConfigDataValue{Mode: mode, NetworkOS: resource_interface_common.NDFCConfigDataNetworkOSValue{NetworkOsType: "nx-os", Policy: resource_interface_common.NDFCNetworkOSPolicyValue{PolicyType: policy, PeerSwitchId: "peer-serial"}}}}
}

func TestVPCPreflightRejectsUnknownFabric(test *testing.T) {
	calls := 0
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		calls++
		if !strings.HasSuffix(request.URL.Path, "/manage/fabrics/missing-fabric") {
			test.Errorf("unexpected preflight request: %s", request.URL.Path)
		}
		http.Error(writer, "fabric not found", http.StatusNotFound)
	})
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "missing-fabric", SwitchId: "serial1", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": vpcTestEntry("", "trunk", "trunkVpcHost")}}
	err := vpcValidateFabricAndSwitches(context.Background(), client, model)
	if err == nil || !strings.Contains(err.Error(), `fabric "missing-fabric" does not exist`) || calls != 1 {
		test.Fatalf("expected specific fabric error after one request, got err=%v calls=%d", err, calls)
	}
}

func TestVpcGetNormalizesQuotedPolicyValues(test *testing.T) {
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		fmt.Fprint(writer, `{"interfaceName":"vpc52","interfaceType":"vpc","switchId":"serial","configData":{"mode":"access","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"accessVpcHost","peerSwitchId":"peer","accessVlan":"100","adminState":"true","mtu":9216,"stormControlBroadcastLevel":"10.5","borderRouter":"not-a-bool","ip":"192.0.2.1"}}}}`)
	})

	entry := vpcTestEntry("serial", "access", "accessVpcHost")
	got, found, err := vpcGet(client, "fab", "vpc52", entry)
	if err != nil || !found {
		test.Fatalf("VPC GET failed: found=%t err=%v", found, err)
	}
	policy := got.ConfigData.NetworkOS.Policy
	if policy.AccessVlan == nil || *policy.AccessVlan != 100 {
		test.Errorf("accessVlan = %v, want 100", policy.AccessVlan)
	}
	if policy.AdminState == nil || !*policy.AdminState {
		test.Errorf("adminState = %v, want true", policy.AdminState)
	}
	if policy.Mtu != "9216" {
		test.Errorf("mtu = %q, want \"9216\"", policy.Mtu)
	}
	if policy.StormControlBroadcastLevel == nil || *policy.StormControlBroadcastLevel != 10.5 {
		test.Errorf("stormControlBroadcastLevel = %v, want 10.5", policy.StormControlBroadcastLevel)
	}
	if policy.BorderRouter != nil || policy.Ip != "" {
		test.Errorf("non-VPC policy fields should be ignored: %+v", policy)
	}
}

func TestVpcHandlerDispatchPreservesValidation(test *testing.T) {
	called := false
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		called = true
	})
	data := &resource_interface_common.NDFCInterfaceCommonModel{
		FabricName: "fab",
		Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{
			"po1": vpcTestEntry("serial", "trunk", "vpcUplink"),
		},
	}
	var model InterfaceVpcModel
	if diagnostics := model.SetModelData(data); diagnostics.HasError() {
		test.Fatal(diagnostics)
	}
	var diagnostics diag.Diagnostics
	resource_interface_common.RscCreateInterfaces(context.Background(), client, &diagnostics, &model)
	if !diagnostics.HasError() || called {
		test.Fatalf("expected update-only policy rejection without requests: called=%t diagnostics=%v", called, diagnostics)
	}
}

func TestVpcHandlerDispatchNormalizesRead(test *testing.T) {
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		fmt.Fprint(writer, `{"interfaceName":"po1","switchId":"serial","configData":{"mode":"access","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"accessVpcHost","peerSwitchId":"peer","accessVlan":"100","mtu":9216}}}}`)
	})
	data := &resource_interface_common.NDFCInterfaceCommonModel{
		Id: "fab/serial/po1", FabricName: "fab", SwitchId: "serial",
		Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{
			"po1": vpcTestEntry("", "access", "accessVpcHost"),
		},
	}
	var model InterfaceVpcModel
	if diagnostics := model.SetModelData(data); diagnostics.HasError() {
		test.Fatal(diagnostics)
	}
	var diagnostics diag.Diagnostics
	if !resource_interface_common.RscGetInterfaces(context.Background(), client, &diagnostics, &model) || diagnostics.HasError() {
		test.Fatalf("read failed: %v", diagnostics)
	}
	result := model.GetModelData()
	policy := result.Interfaces["po1"].ConfigData.NetworkOS.Policy
	if model.Id.ValueString() != data.Id || result.Interfaces["po1"].SwitchId != "" || policy.AccessVlan == nil || *policy.AccessVlan != 100 || policy.Mtu != "9216" {
		test.Fatalf("unexpected normalized read: %+v policy=%+v", result, policy)
	}
}

func TestVPCPreflightRejectsUnknownSwitchInFabric(test *testing.T) {
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(request.URL.Path, "/manage/fabrics/fab"):
			fmt.Fprint(writer, `{}`)
		case strings.HasSuffix(request.URL.Path, "/manage/fabrics/fab/switches"):
			fmt.Fprint(writer, `{"switches":[{"serialNumber":"SER001","ip":"10.0.0.1","fabricManagementIp":"10.0.0.2"},{"serialNumber":"peer-serial","ip":"10.0.0.3"}]}`)
		default:
			test.Errorf("unexpected preflight request: %s", request.URL.Path)
		}
	})
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", SwitchId: "UNKNOWN", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": vpcTestEntry("", "trunk", "trunkVpcHost")}}
	err := vpcValidateFabricAndSwitches(context.Background(), client, model)
	if err == nil || !strings.Contains(err.Error(), `switch_id "UNKNOWN" was not found in fabric "fab"`) || !strings.Contains(err.Error(), "po1") {
		test.Fatalf("expected switch-specific error, got %v", err)
	}
}

func TestVPCPreflightAcceptsSwitchSerialAndIPs(test *testing.T) {
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(request.URL.Path, "/manage/fabrics/fab"):
			fmt.Fprint(writer, `{}`)
		case strings.HasSuffix(request.URL.Path, "/manage/fabrics/fab/switches"):
			fmt.Fprint(writer, `{"switches":[{"serialNumber":"SER001","ip":"10.0.0.1","fabricManagementIp":"10.0.0.2"},{"serialNumber":"peer-serial","ip":"10.0.0.3"}]}`)
		default:
			test.Errorf("unexpected preflight request: %s", request.URL.Path)
		}
	})
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{
		"po1": vpcTestEntry("SER001", "trunk", "trunkVpcHost"),
		"po2": vpcTestEntry("10.0.0.1", "trunk", "trunkVpcHost"),
		"po3": vpcTestEntry("10.0.0.2", "trunk", "trunkVpcHost"),
	}}
	if err := vpcValidateFabricAndSwitches(context.Background(), client, model); err != nil {
		test.Fatalf("expected valid switch identifiers, got %v", err)
	}
}

func TestVPCPreflightRejectsSameSwitchByDifferentIdentifiers(test *testing.T) {
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case strings.HasSuffix(request.URL.Path, "/manage/fabrics/fab"):
			fmt.Fprint(writer, `{}`)
		case strings.HasSuffix(request.URL.Path, "/manage/fabrics/fab/switches"):
			fmt.Fprint(writer, `{"switches":[{"serialNumber":"SER001","ip":"10.0.0.1","fabricManagementIp":"10.0.0.2"},{"serialNumber":"peer-serial","ip":"10.0.0.3"}]}`)
		default:
			test.Errorf("unexpected preflight request: %s", request.URL.Path)
		}
	})
	for _, ids := range [][2]string{{"SER001", "10.0.0.1"}, {"10.0.0.1", "10.0.0.2"}, {"10.0.0.2", "SER001"}} {
		test.Run(ids[0]+"-"+ids[1], func(test *testing.T) {
			entry := vpcTestEntry(ids[0], "trunk", "trunkVpcHost")
			entry.ConfigData.NetworkOS.Policy.PeerSwitchId = ids[1]
			model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": entry}}
			if err := vpcValidateFabricAndSwitches(context.Background(), client, model); err == nil || !strings.Contains(err.Error(), "same switch") {
				test.Fatalf("expected same-switch rejection, got %v", err)
			}
		})
	}
}

func TestVpcCRUDCreateGroupsAndPreservesPolicy(test *testing.T) {
	flag := true
	entry := vpcTestEntry("", "trunk", "trunkVpcHost")
	entry.ConfigData.NetworkOS.Policy.CopyDescription = &flag
	entry.ConfigData.NetworkOS.Policy.Peer1MemberPorts = []string{"Ethernet1/1"}
	entry.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription = "peer description"
	entry.ConfigData.NetworkOS.Policy.Mtu = "9216"
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", SwitchId: "serial1", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{
		"po1": entry, "po2": vpcTestEntry("serial1", "access", "accessVpcHost"), "po3": vpcTestEntry("serial2", "trunk", "trunkVpcHost"), "po4": vpcTestEntry("serial1", "trunk", "trunkVpcHost"),
	}}
	posts := make(map[string]resource_interface_common.NDFCInterfacesValue)
	groups := 0
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.Method {
		case http.MethodPost:
			var payload struct {
				Interfaces []resource_interface_common.NDFCInterfacesValue `json:"interfaces"`
			}
			if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || len(payload.Interfaces) == 0 {
				test.Errorf("invalid group: %v %+v", err, payload)
				return
			}
			groups++
			for _, got := range payload.Interfaces {
				posts[got.InterfaceName] = got
				if !strings.Contains(request.URL.Path, "/switches/"+got.SwitchId+"/interfaces") || got.InterfaceType != "vpc" || got.ConfigData.NetworkOS.Policy.PolicyType != payload.Interfaces[0].ConfigData.NetworkOS.Policy.PolicyType {
					test.Errorf("wrong create group or type: %s %+v", request.URL.Path, got)
				}
			}
			writer.WriteHeader(http.StatusMultiStatus)
			fmt.Fprint(writer, `{"results":[{"status":"success"}]}`)
		case http.MethodGet:
			parts := strings.Split(request.URL.Path, "/")
			_ = json.NewEncoder(writer).Encode(posts[parts[len(parts)-1]])
		default:
			test.Errorf("unexpected method %s", request.Method)
		}
	})
	var diagnostics diag.Diagnostics
	RscCreateInterfaces(context.Background(), client, &diagnostics, model)
	if diagnostics.HasError() || len(posts) != 4 || groups != 3 {
		test.Fatalf("create failed: groups=%d posts=%v diagnostics=%v", groups, posts, diagnostics)
	}
	policy := posts["po1"].ConfigData.NetworkOS.Policy
	if !reflect.DeepEqual(policy, entry.ConfigData.NetworkOS.Policy) {
		test.Fatalf("policy was lost: %+v", policy)
	}
	if model.SwitchId != "serial1" || model.Interfaces["po1"].SwitchId != "" || model.Interfaces["po3"].SwitchId != "serial2" {
		test.Fatalf("configured identifiers changed: %+v", model)
	}
}

func TestVpcWireEntryPreservesUserDefinedPeerAndStringMTU(test *testing.T) {
	entry := vpcTestEntry("serial", "trunk", "userDefined")
	entry.ConfigData.NetworkOS.Policy.TemplateName = "custom"
	entry.ConfigData.NetworkOS.Policy.Mtu = "9216"
	body, err := json.Marshal(vpcWireEntry(entry))
	if err != nil {
		test.Fatal(err)
	}
	var payload struct {
		ConfigData struct {
			NetworkOS struct {
				Policy map[string]any `json:"policy"`
			} `json:"networkOS"`
		} `json:"configData"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		test.Fatal(err)
	}
	policy := payload.ConfigData.NetworkOS.Policy
	if policy["peerSwitchId"] != "peer-serial" || policy["mtu"] != "9216" || policy["templateName"] != "custom" {
		test.Fatalf("VPC policy fields changed: %s", body)
	}
}

func TestVpcCRUDUpdatePreservesServerPolicy(test *testing.T) {
	flag := true
	live := vpcTestEntry("serial", "trunk", "trunkVpcHost")
	live.InterfaceName, live.InterfaceType = "po1", "vpc"
	live.ConfigData.NetworkOS.Policy.CopyDescription = &flag
	live.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription = "keep me"
	planEntry := live
	planEntry.ConfigData.NetworkOS.Policy.Description = "new"
	planEntry.ConfigData.NetworkOS.Policy.CopyDescription = nil
	planEntry.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription = ""
	stateEntry := live
	stateEntry.ConfigData.NetworkOS.Policy.CopyDescription = nil
	stateEntry.ConfigData.NetworkOS.Policy.Peer2PortChannelDescription = ""
	state := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": stateEntry}}
	plan := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": planEntry}}
	var put resource_interface_common.NDFCInterfacesValue
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.Method {
		case http.MethodGet:
			_ = json.NewEncoder(writer).Encode(live)
		case http.MethodPut:
			if err := json.NewDecoder(request.Body).Decode(&put); err != nil {
				test.Error(err)
			}
			fmt.Fprint(writer, `{}`)
		default:
			test.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
		}
	})
	var diagnostics diag.Diagnostics
	RscUpdateInterfaces(context.Background(), client, &diagnostics, state, plan)
	if diagnostics.HasError() {
		test.Fatal(diagnostics)
	}
	policy := put.ConfigData.NetworkOS.Policy
	if policy.Description != "new" || policy.CopyDescription == nil || !*policy.CopyDescription || policy.Peer2PortChannelDescription != "keep me" {
		test.Fatalf("PUT lost policy fields: %+v", policy)
	}
}

func TestVpcCRUDPolicyMerge(test *testing.T) {
	flag := true
	state := resource_interface_common.NDFCNetworkOSPolicyValue{PolicyType: "trunkVpcHost", Description: "old"}
	plan := resource_interface_common.NDFCNetworkOSPolicyValue{PolicyType: "trunkVpcHost"}
	live := resource_interface_common.NDFCNetworkOSPolicyValue{PolicyType: "trunkVpcHost", Description: "old", CopyDescription: &flag}
	got := vpcMergePolicy(plan, state, live)
	if got.Description != "" || got.CopyDescription == nil || !*got.CopyDescription {
		test.Fatalf("merge did not preserve defaults and explicit removal: %+v", got)
	}
	plan.PolicyType = "vpcUplink"
	if got := vpcMergePolicy(plan, state, live); got.CopyDescription != nil {
		test.Fatalf("merge copied fields across policy types: %+v", got)
	}
}

func TestVpcCRUDCreateRejectsUpdateOnlyBeforeRequests(test *testing.T) {
	called := false
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) { called = true })
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{
		"po1": vpcTestEntry("serial", "trunk", "trunkVpcHost"), "po2": vpcTestEntry("serial", "trunk", "vpcUplink"),
	}}
	var diagnostics diag.Diagnostics
	RscCreateInterfaces(context.Background(), client, &diagnostics, model)
	if !diagnostics.HasError() || called {
		test.Fatalf("expected rejection before requests: called=%v diagnostics=%v", called, diagnostics)
	}
}

func TestVpcCRUDReadAndDeploy(test *testing.T) {
	manage.ResetSwitchDBForTest()
	test.Cleanup(manage.ResetSwitchDBForTest)
	deploys := 0
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.URL.Path == "/api/v1/manage/fabrics/fab/switches":
			fmt.Fprint(writer, `{"switches":[{"serialNumber":"serial","ip":"10.0.0.1"}]}`)
		case strings.HasSuffix(request.URL.Path, "/interfaceActions/deploy"):
			deploys++
			var payload struct {
				Interfaces []vpcAction `json:"interfaces"`
			}
			_ = json.NewDecoder(request.Body).Decode(&payload)
			if len(payload.Interfaces) != 1 || payload.Interfaces[0].SwitchId != "serial" {
				test.Errorf("wrong deploy payload: %+v", payload)
			}
			writer.WriteHeader(http.StatusMultiStatus)
			fmt.Fprint(writer, `{"results":[{"name":"po1","status":"failed","message":"bad"}]}`)
		case strings.HasSuffix(request.URL.Path, "/po1"):
			if !strings.Contains(request.URL.Path, "/switches/serial/") {
				test.Errorf("switch not resolved: %s", request.URL.Path)
			}
			fmt.Fprint(writer, `{"switchId":"serial","configData":{"mode":"trunk","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"trunkVpcHost","peer1PortChannelDescription":"kept"}}}}`)
		default:
			writer.WriteHeader(http.StatusNotFound)
			fmt.Fprint(writer, `{}`)
		}
	})
	manage.InitSwitchDBInstance(client)
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", SwitchId: "10.0.0.1", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": vpcTestEntry("", "trunk", "trunkVpcHost"), "gone": vpcTestEntry("", "trunk", "trunkVpcHost")}}
	var diagnostics diag.Diagnostics
	if !RscGetInterfaces(context.Background(), client, &diagnostics, model) || diagnostics.HasError() || len(model.Interfaces) != 1 {
		test.Fatalf("read: model=%+v diagnostics=%v", model, diagnostics)
	}
	if model.SwitchId != "10.0.0.1" || model.Interfaces["po1"].SwitchId != "" || model.Interfaces["po1"].ConfigData.NetworkOS.Policy.Peer1PortChannelDescription != "kept" {
		test.Fatalf("read lost data: %+v", model)
	}
	RscDeployInterfaces(context.Background(), client, &diagnostics, model)
	if !diagnostics.HasError() || deploys != 1 {
		test.Fatalf("expected deploy result error: %v, calls=%d", diagnostics, deploys)
	}
}

func TestVpcCRUDNumericMTUReadNormalizesStringField(test *testing.T) {
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		fmt.Fprint(writer, `{"configData":{"networkOS":{"policy":{"mtu":9216}}}}`)
	})
	entry := vpcTestEntry("serial", "trunk", "trunkVpcHost")
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": entry}}
	var diagnostics diag.Diagnostics
	if !RscGetInterfaces(context.Background(), client, &diagnostics, model) || diagnostics.HasError() {
		test.Fatalf("read should normalize numeric MTU: %v", diagnostics)
	}
	if got := model.Interfaces["po1"].ConfigData.NetworkOS.Policy.Mtu; got != "9216" {
		test.Fatalf("MTU = %q, want \"9216\"", got)
	}
}

func TestVpcCRUDUpdateAndDeleteSequence(test *testing.T) {
	old := vpcTestEntry("serial", "trunk", "trunkVpcHost")
	updated := old
	updated.ConfigData.NetworkOS.Policy.Description = "changed"
	added := vpcTestEntry("serial", "access", "accessVpcHost")
	state := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"old": old, "keep": old}}
	plan := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Deploy: true, Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"keep": updated, "new": added}}
	live := map[string]resource_interface_common.NDFCInterfacesValue{"old": old, "keep": old}
	var actions []string
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		parts := strings.Split(request.URL.Path, "/")
		name := parts[len(parts)-1]
		switch {
		case request.Method == http.MethodGet:
			entry, found := live[name]
			if !found {
				writer.WriteHeader(http.StatusNotFound)
				fmt.Fprint(writer, `{}`)
				return
			}
			_ = json.NewEncoder(writer).Encode(entry)
		case request.Method == http.MethodDelete:
			actions = append(actions, "delete:"+name)
			delete(live, name)
			fmt.Fprint(writer, `{}`)
		case request.Method == http.MethodPut:
			actions = append(actions, "put:"+name)
			var entry resource_interface_common.NDFCInterfacesValue
			_ = json.NewDecoder(request.Body).Decode(&entry)
			live[name] = entry
			fmt.Fprint(writer, `{}`)
		case request.Method == http.MethodPost && name == "deploy":
			var payload struct {
				Interfaces []vpcAction `json:"interfaces"`
			}
			_ = json.NewDecoder(request.Body).Decode(&payload)
			actions = append(actions, "deploy:"+payload.Interfaces[0].InterfaceName)
			fmt.Fprint(writer, `{"results":[{"status":"success"}]}`)
		case request.Method == http.MethodPost && name == "interfaces":
			var payload struct {
				Interfaces []resource_interface_common.NDFCInterfacesValue `json:"interfaces"`
			}
			_ = json.NewDecoder(request.Body).Decode(&payload)
			for _, entry := range payload.Interfaces {
				actions = append(actions, "create:"+entry.InterfaceName)
				live[entry.InterfaceName] = entry
			}
			fmt.Fprint(writer, `{"results":[{"status":"success"}]}`)
		default:
			test.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
		}
	})
	var diagnostics diag.Diagnostics
	RscUpdateInterfaces(context.Background(), client, &diagnostics, state, plan)
	if diagnostics.HasError() {
		test.Fatal(diagnostics)
	}
	want := []string{"delete:old", "deploy:old", "create:new", "put:keep", "deploy:keep"}
	if !reflect.DeepEqual(actions, want) {
		test.Fatalf("update actions = %v, want %v", actions, want)
	}
	actions = nil
	RscDeleteInterfaces(context.Background(), client, &diagnostics, plan)
	if diagnostics.HasError() || !reflect.DeepEqual(actions, []string{"delete:keep", "delete:new", "deploy:keep"}) {
		test.Fatalf("delete actions = %v, diagnostics = %v", actions, diagnostics)
	}
}

func TestVpcCRUDLatePutFailureStopsWithoutRollback(test *testing.T) {
	stateEntry := vpcTestEntry("serial", "trunk", "trunkVpcHost")
	planEntry := stateEntry
	planEntry.ConfigData.NetworkOS.Policy.Description = "updated"
	state := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{
		"po1": stateEntry, "po2": stateEntry,
	}}
	plan := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{
		"po1": planEntry, "po2": planEntry,
	}}
	var actions []string
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		name := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		switch request.Method {
		case http.MethodGet:
			_ = json.NewEncoder(writer).Encode(stateEntry)
		case http.MethodPut:
			actions = append(actions, "put:"+name)
			if name == "po2" {
				http.Error(writer, "last update failed", http.StatusInternalServerError)
				return
			}
			fmt.Fprint(writer, `{}`)
		default:
			test.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
		}
	})
	var diagnostics diag.Diagnostics
	RscUpdateInterfaces(context.Background(), client, &diagnostics, state, plan)
	if !diagnostics.HasError() || !reflect.DeepEqual(actions, []string{"put:po1", "put:po2"}) {
		test.Fatalf("expected first PUT to remain and last PUT to fail without rollback: actions=%v diagnostics=%v", actions, diagnostics)
	}
}

func TestVpcCRUDLateDeleteFailureStopsWithoutRecreating(test *testing.T) {
	entry := vpcTestEntry("serial", "trunk", "trunkVpcHost")
	var actions []string
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		name := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		if request.Method != http.MethodDelete {
			test.Errorf("unexpected compensating or non-delete request: %s %s", request.Method, request.URL.Path)
			return
		}
		actions = append(actions, "delete:"+name)
		if name == "po2" {
			http.Error(writer, "last delete failed", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(writer, `{}`)
	})
	err := vpcDelete(client, "fab", map[string]resource_interface_common.NDFCInterfacesValue{"po1": entry, "po2": entry})
	if err == nil || !reflect.DeepEqual(actions, []string{"delete:po1", "delete:po2"}) {
		test.Fatalf("expected second delete to fail without recreating first: actions=%v err=%v", actions, err)
	}
}

func TestVpcCRUDPartialDeleteFailureKeepsRemainingStateEntries(test *testing.T) {
	entry := vpcTestEntry("serial", "trunk", "trunkVpcHost")
	var actions []string
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		name := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		if request.Method != http.MethodDelete {
			test.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
			return
		}
		actions = append(actions, "delete:"+name)
		if name == "po2" {
			http.Error(writer, "last delete failed", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(writer, `{}`)
	})
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": entry, "po2": entry}}
	var diagnostics diag.Diagnostics
	RscDeleteInterfaces(context.Background(), client, &diagnostics, model)
	if !diagnostics.HasError() || len(model.Interfaces) != 2 || !reflect.DeepEqual(actions, []string{"delete:po1", "delete:po2"}) {
		test.Fatalf("delete failure should leave Terraform model unchanged: actions=%v model=%+v diagnostics=%v", actions, model, diagnostics)
	}
}

func TestVpcCRUDCreatePartialFailureReadback(test *testing.T) {
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{
		"po1": vpcTestEntry("serial", "trunk", "trunkVpcHost"), "po2": vpcTestEntry("serial", "trunk", "trunkVpcHost"),
	}}
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.Method == http.MethodPost {
			writer.WriteHeader(http.StatusMultiStatus)
			fmt.Fprint(writer, `{"results":[{"name":"po1","status":"success"},{"name":"po2","status":"failed","message":"invalid"}]}`)
		} else if strings.HasSuffix(request.URL.Path, "/po1") {
			_ = json.NewEncoder(writer).Encode(model.Interfaces["po1"])
		} else {
			writer.WriteHeader(http.StatusNotFound)
			fmt.Fprint(writer, `{}`)
		}
	})
	var diagnostics diag.Diagnostics
	RscCreateInterfaces(context.Background(), client, &diagnostics, model)
	if !diagnostics.HasError() || len(model.Interfaces) != 1 || model.Interfaces["po1"].SwitchId != "serial" {
		test.Fatalf("partial create: model=%+v diagnostics=%v", model, diagnostics)
	}
}

func TestVpcCRUDCreateDeployFailureRollsBack(test *testing.T) {
	var actions []string
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.Method == http.MethodPost && strings.HasSuffix(request.URL.Path, "/deploy"):
			actions = append(actions, "deploy")
			writer.WriteHeader(http.StatusMultiStatus)
			fmt.Fprint(writer, `{"results":[{"status":"failed","message":"bad"}]}`)
		case request.Method == http.MethodPost:
			actions = append(actions, "create")
			fmt.Fprint(writer, `{"results":[{"status":"success"}]}`)
		case request.Method == http.MethodDelete:
			actions = append(actions, "delete")
			fmt.Fprint(writer, `{}`)
		default:
			test.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
		}
	})
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Deploy: true, Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": vpcTestEntry("serial", "trunk", "trunkVpcHost")}}
	var diagnostics diag.Diagnostics
	RscCreateInterfaces(context.Background(), client, &diagnostics, model)
	if !diagnostics.HasError() || len(model.Interfaces) != 0 || !reflect.DeepEqual(actions, []string{"create", "deploy", "delete"}) {
		test.Fatalf("deploy rollback: actions=%v model=%+v diagnostics=%v", actions, model, diagnostics)
	}
}

func TestVpcCRUDResolutionFailurePreservesModel(test *testing.T) {
	manage.ResetSwitchDBForTest()
	test.Cleanup(manage.ResetSwitchDBForTest)
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) {
		if !strings.HasSuffix(request.URL.Path, "/switches") {
			test.Errorf("unexpected request: %s", request.URL.Path)
		}
		fmt.Fprint(writer, `{"switches":[]}`)
	})
	manage.InitSwitchDBInstance(client)
	entry := vpcTestEntry("10.0.0.1", "trunk", "trunkVpcHost")
	model := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": entry}}
	var diagnostics diag.Diagnostics
	RscDeleteInterfaces(context.Background(), client, &diagnostics, model)
	if !diagnostics.HasError() || !reflect.DeepEqual(model.Interfaces["po1"], entry) {
		test.Fatalf("resolution failure: model=%+v diagnostics=%v", model, diagnostics)
	}
}

func TestVpcCRUDReplacementRejectsUpdateOnlyBeforeDelete(test *testing.T) {
	called := false
	client := vpcTestClient(test, func(writer http.ResponseWriter, request *http.Request) { called = true })
	state := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": vpcTestEntry("old", "trunk", "trunkVpcHost")}}
	plan := &resource_interface_common.NDFCInterfaceCommonModel{FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": vpcTestEntry("new", "trunk", "vpcUplink")}}
	var diagnostics diag.Diagnostics
	RscUpdateInterfaces(context.Background(), client, &diagnostics, state, plan)
	if !diagnostics.HasError() || called {
		test.Fatalf("expected preflight rejection: called=%v diagnostics=%v", called, diagnostics)
	}
}
