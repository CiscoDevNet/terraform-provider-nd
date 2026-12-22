package datasource_interface

import (
	"context"
	"encoding/json"
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

func TestLoopbackInterfaceTypeSupported(t *testing.T) {
	if !isSupportedInterfaceType("loopback") {
		t.Fatal("loopback interface type should be supported")
	}
}

func TestSelectLoopbackInterfaceMapsCommonPolicyFields(t *testing.T) {
	responses := []json.RawMessage{json.RawMessage(`{"interfaceName":"loopback100","interfaceType":"loopback","switchId":"serial","configData":{"mode":"loopback","networkOS":{"networkOSType":"nx-os","policy":{"policyType":"ipfmLoopback","routeMapTag":"12345","enablePim":"true","secondaryIp":"10.3.0.2","advertiseLoopback":"true","isServiceReflect":"false","secondaryIpList":[{"ip":"10.100.0.2","prefix":"30"}]}}}}`)}

	interfaces, err := selectInterfaces(responses, "loopback", nil)
	if err != nil {
		t.Fatalf("select Loopback interface: %v", err)
	}
	entry, ok := interfaces["loopback100"]
	if !ok {
		t.Fatal("Loopback interface missing from selected results")
	}
	policy := entry.ConfigData.NetworkOS.Policy
	if policy.PolicyType != "ipfmLoopback" || policy.RouteMapTag == nil || *policy.RouteMapTag != 12345 {
		t.Fatalf("unexpected Loopback policy identity or route-map tag: %+v", policy)
	}
	if policy.EnablePim == nil || !*policy.EnablePim || policy.SecondaryIp != "10.3.0.2" || policy.AdvertiseLoopback == nil || !*policy.AdvertiseLoopback || policy.IsServiceReflect == nil || *policy.IsServiceReflect {
		t.Fatalf("unexpected Loopback scalar policy fields: %+v", policy)
	}
	if len(policy.SecondaryIpList) != 1 || policy.SecondaryIpList[0].Ip != "10.100.0.2" || policy.SecondaryIpList[0].Prefix == nil || *policy.SecondaryIpList[0].Prefix != 30 {
		t.Fatalf("unexpected Loopback secondary IP list: %+v", policy.SecondaryIpList)
	}

	result := resource_interface_common.NDFCInterfaceCommonModel{
		FabricName:    "fab",
		SwitchId:      "serial",
		InterfaceType: "loopback",
		Interfaces:    interfaces,
	}
	var model InterfaceModel
	if diagnostics := setInterfaceModelData(context.Background(), &model, &result); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	var values map[string]InterfacesValue
	if diagnostics := model.Interfaces.ElementsAs(context.Background(), &values, false); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	modelEntry := values["loopback100"]
	if modelEntry.RouteMapTag.ValueInt64() != 12345 || modelEntry.SecondaryIp.ValueString() != "10.3.0.2" || !modelEntry.EnablePim.ValueBool() || !modelEntry.AdvertiseLoopback.ValueBool() || modelEntry.IsServiceReflect.ValueBool() {
		t.Fatalf("Loopback scalar fields were not preserved in datasource model: %+v", modelEntry)
	}
	var secondaryIPs []SecondaryIpListValue
	if diagnostics := modelEntry.SecondaryIpList.ElementsAs(context.Background(), &secondaryIPs, false); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	if len(secondaryIPs) != 1 || secondaryIPs[0].Ip.ValueString() != "10.100.0.2" || secondaryIPs[0].Prefix.ValueInt64() != 30 {
		t.Fatalf("Loopback secondary IP list was not preserved in datasource model: %+v", secondaryIPs)
	}
}
