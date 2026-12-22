package resource_interface_vpc

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"reflect"
	"sort"
	"strings"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/manage/api"
	"terraform-provider-nd/internal/manage/resource_interface_common"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/netascode/go-nd"
)

type vpcAction struct {
	InterfaceName string `json:"interfaceName"`
	SwitchId      string `json:"switchId"`
}

type vpcPolicy resource_interface_common.NDFCNetworkOSPolicyValue

type vpcWireInterface struct {
	InterfaceName string `json:"interfaceName,omitempty"`
	InterfaceType string `json:"interfaceType,omitempty"`
	SwitchId      string `json:"switchId,omitempty"`
	ConfigData    struct {
		Mode      string `json:"mode,omitempty"`
		NetworkOS struct {
			NetworkOsType string    `json:"networkOSType,omitempty"`
			Policy        vpcPolicy `json:"policy,omitempty"`
		} `json:"networkOS,omitempty"`
	} `json:"configData,omitempty"`
}

func vpcWireEntry(entry resource_interface_common.NDFCInterfacesValue) vpcWireInterface {
	var result vpcWireInterface
	result.InterfaceName = entry.InterfaceName
	result.InterfaceType = entry.InterfaceType
	result.SwitchId = entry.SwitchId
	result.ConfigData.Mode = entry.ConfigData.Mode
	result.ConfigData.NetworkOS.NetworkOsType = entry.ConfigData.NetworkOS.NetworkOsType
	result.ConfigData.NetworkOS.Policy = vpcPolicy(entry.ConfigData.NetworkOS.Policy)
	return result
}

// vpcBulkResponse represents per-interface results returned by ND bulk
// operations, where an HTTP-success response can still contain item failures.
type vpcBulkResponse struct {
	Results []struct {
		Name    string `json:"name"`
		Status  string `json:"status"`
		Message string `json:"message"`
	} `json:"results"`
}

// vpcFabricSwitchesResponse contains identifiers used to verify that configured
// local and peer switches belong to the selected fabric.
type vpcFabricSwitchesResponse struct {
	Switches []struct {
		SerialNumber       string `json:"serialNumber"`
		IPAddress          string `json:"ip"`
		FabricManagementIP string `json:"fabricManagementIp"`
	} `json:"switches"`
}

// vpcAPI builds an interface endpoint with the fabric, switch, interface, and
// operation required by the common ND interface API client.
func vpcAPI(client *nd.Client, fabric, switchID, name string, operation api.InterfaceOperation) *api.InterfaceAPI {
	endpoint := api.NewInterfaceAPI(client, fabric)
	endpoint.FabricName = fabric
	endpoint.SwitchId = switchID
	endpoint.InterfaceName = name
	endpoint.Operation = operation
	return endpoint
}

// vpcValidateFabricAndSwitches verifies the fabric exists and every configured
// local and peer switch identifier is present in that fabric's inventory.
func vpcValidateFabricAndSwitches(ctx context.Context, client *nd.Client, model *resource_interface_common.NDFCInterfaceCommonModel) error {
	fabricName := strings.TrimSpace(model.FabricName)
	if fabricName == "" {
		return fmt.Errorf("fabric_name is required to validate VPC interface targets")
	}
	fabricAPI := api.NewFabricAPI(client, ndapi.DefaultFabric)
	fabricAPI.FabricName = fabricName
	if _, err := fabricAPI.Get(); err != nil {
		if strings.Contains(err.Error(), "StatusCode 404") {
			return fmt.Errorf("fabric %q does not exist or is not accessible; check fabric_name", fabricName)
		}
		return fmt.Errorf("could not validate fabric %q: %w", fabricName, err)
	}

	requested := make(map[string][]string)
	requestedPeers := make(map[string][]string)
	for name, entry := range model.Interfaces {
		peerSwitchID := strings.TrimSpace(entry.ConfigData.NetworkOS.Policy.PeerSwitchId)
		if err := validateVPCPeerSwitchID(peerSwitchID); err != nil {
			return fmt.Errorf("interface %q: %w", name, err)
		}
		switchID := strings.TrimSpace(entry.SwitchId)
		if switchID == "" {
			switchID = strings.TrimSpace(model.SwitchId)
		}
		if switchID == "" {
			return fmt.Errorf("interface %q has no switch_id; set switch_id on the resource or interface", name)
		}
		requested[switchID] = append(requested[switchID], name)
		if peerSwitchID == switchID {
			return fmt.Errorf("interface %q has peer_switch_id equal to its local switch_id %q; a VPC pair requires two different switches", name, switchID)
		}
		requestedPeers[peerSwitchID] = append(requestedPeers[peerSwitchID], name)
	}
	if len(requested) == 0 {
		return nil
	}

	inventoryAPI := api.NewInventoryAPI(client, ndapi.DefaultFabric)
	inventoryAPI.FabricName = fabricName
	inventoryAPI.Operation = api.OpGetAllSwitches
	response, err := inventoryAPI.Get()
	if err != nil {
		return fmt.Errorf("could not validate switch_id values for fabric %q: %w", fabricName, err)
	}
	var inventory vpcFabricSwitchesResponse
	if err := json.Unmarshal(response, &inventory); err != nil {
		return fmt.Errorf("could not decode switch inventory for fabric %q: %w", fabricName, err)
	}

	known := make(map[string]int, len(inventory.Switches)*3)
	for index, switchEntry := range inventory.Switches {
		for _, id := range []string{switchEntry.SerialNumber, switchEntry.IPAddress, switchEntry.FabricManagementIP} {
			if id != "" {
				known[id] = index
			}
		}
	}
	for switchID, interfaceNames := range requested {
		if _, ok := known[switchID]; ok {
			continue
		}
		sort.Strings(interfaceNames)
		return fmt.Errorf("switch_id %q was not found in fabric %q (used by interface(s): %s); use a switch serial number or IP from that fabric", switchID, fabricName, strings.Join(interfaceNames, ", "))
	}
	for peerSwitchID, interfaceNames := range requestedPeers {
		if _, ok := known[peerSwitchID]; ok {
			continue
		}
		sort.Strings(interfaceNames)
		return fmt.Errorf("peer_switch_id %q was not found in fabric %q (used by interface(s): %s); set the peer switch serial number or IP from the selected VPC pair", peerSwitchID, fabricName, strings.Join(interfaceNames, ", "))
	}
	for name, entry := range model.Interfaces {
		switchID := strings.TrimSpace(entry.SwitchId)
		if switchID == "" {
			switchID = strings.TrimSpace(model.SwitchId)
		}
		peerSwitchID := strings.TrimSpace(entry.ConfigData.NetworkOS.Policy.PeerSwitchId)
		if known[switchID] == known[peerSwitchID] {
			return fmt.Errorf("interface %q has peer_switch_id %q identifying the same switch as local switch_id %q; a VPC pair requires two different switches", name, peerSwitchID, switchID)
		}
	}
	return nil
}

// vpcEntries resolves each interface's switch target, converts IP targets to
// serial numbers when needed, and fills the API identity fields on each entry.
func vpcEntries(ctx context.Context, dg *diag.Diagnostics, model *resource_interface_common.NDFCInterfaceCommonModel) map[string]resource_interface_common.NDFCInterfacesValue {
	entries := make(map[string]resource_interface_common.NDFCInterfacesValue, len(model.Interfaces))
	for name, entry := range model.Interfaces {
		switchID := strings.TrimSpace(entry.SwitchId)
		if switchID == "" {
			switchID = strings.TrimSpace(model.SwitchId)
		}
		if net.ParseIP(switchID) != nil {
			serial, ok := manage.GetSwitchDBInstance().GetSerialByIP(ctx, model.FabricName, switchID)
			if !ok || serial == "" {
				dg.AddError("Switch IP resolution failed", fmt.Sprintf("Could not resolve switch_id %q for interface %q in fabric %q.", switchID, name, model.FabricName))
				return nil
			}
			switchID = serial
		}
		if switchID == "" {
			dg.AddError("Missing switch ID", fmt.Sprintf("Interface %q has no switch_id.", name))
			return nil
		}
		entry.InterfaceName = name
		entry.InterfaceType = "vpc"
		entry.SwitchId = switchID
		entries[name] = entry
	}
	return entries
}

// vpcNames returns interface map keys in lexical order for deterministic API
// operations and deterministic first-failure behavior.
func vpcNames(entries map[string]resource_interface_common.NDFCInterfacesValue) []string {
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// vpcCheckBulk turns a non-success item status into an error. Responses without
// the expected results envelope are treated as having no item-level failure;
// transport and HTTP failures are handled by the API client.
func vpcCheckBulk(raw string) error {
	var response vpcBulkResponse
	if json.Unmarshal([]byte(raw), &response) != nil {
		return nil
	}
	for _, result := range response.Results {
		if result.Status != "" && !strings.EqualFold(result.Status, "success") {
			return fmt.Errorf("interface %q: %s (%s)", result.Name, result.Message, result.Status)
		}
	}
	return nil
}

// vpcValidateCreate applies create-specific policy rules, including policies
// that ND allows only when updating an existing interface.
func vpcValidateCreate(entries map[string]resource_interface_common.NDFCInterfacesValue) error {
	for name, entry := range entries {
		if err := validateVPCPeerSwitchID(entry.ConfigData.NetworkOS.Policy.PeerSwitchId); err != nil {
			return fmt.Errorf("interface %q: %w", name, err)
		}
		policy := entry.ConfigData.NetworkOS.Policy.PolicyType
		if !isSupportedVPCPolicy(entry.ConfigData.Mode, entry.ConfigData.NetworkOS.NetworkOsType, policy) {
			return fmt.Errorf("unsupported VPC policy %q for interface %q", policy, name)
		}
		if policy == "vpcUplink" || policy == "trunkVpcHostInternal" || policy == "accessVpcHostInternal" || policy == "freeform" {
			return fmt.Errorf("VPC policy %q for interface %q is update-only", policy, name)
		}
	}
	return nil
}

// vpcCreate groups interfaces by local switch and policy type, then submits
// groups in sorted order because ND's bulk-create endpoint accepts one group
// per request.
func vpcCreate(ctx context.Context, client *nd.Client, fabric string, entries map[string]resource_interface_common.NDFCInterfacesValue) error {
	if err := vpcValidateCreate(entries); err != nil {
		return err
	}
	type groupKey struct{ switchID, policy string }
	groups := make(map[groupKey][]resource_interface_common.NDFCInterfacesValue)
	for _, name := range vpcNames(entries) {
		entry := entries[name]
		key := groupKey{entry.SwitchId, entry.ConfigData.NetworkOS.Policy.PolicyType}
		groups[key] = append(groups[key], entry)
	}
	keys := make([]groupKey, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(left, right int) bool {
		if keys[left].switchID != keys[right].switchID {
			return keys[left].switchID < keys[right].switchID
		}
		return keys[left].policy < keys[right].policy
	})
	for _, key := range keys {
		wireEntries := make([]vpcWireInterface, 0, len(groups[key]))
		for _, entry := range groups[key] {
			wireEntries = append(wireEntries, vpcWireEntry(entry))
		}
		body, err := json.Marshal(struct {
			Interfaces []vpcWireInterface `json:"interfaces"`
		}{wireEntries})
		if err != nil {
			return fmt.Errorf("marshal create request: %w", err)
		}
		response, err := vpcAPI(client, fabric, key.switchID, "", api.OpInterfaceCreatePerSwitch).Post(body, nil)
		if err != nil {
			return fmt.Errorf("create on switch %q policy %q: %v: %s", key.switchID, key.policy, err, response.String())
		}
		if err := vpcCheckBulk(response.Raw); err != nil {
			return fmt.Errorf("create on switch %q: %w", key.switchID, err)
		}
	}
	return nil
}

// vpcGet reads one interface. A 404 is returned as found=false so callers can
// distinguish absence from API and decoding failures.
func vpcGet(client *nd.Client, fabric, name string, entry resource_interface_common.NDFCInterfacesValue) (resource_interface_common.NDFCInterfacesValue, bool, error) {
	response, err := vpcAPI(client, fabric, entry.SwitchId, name, api.OpInterfaceGetOne).Get()
	if err != nil {
		if strings.Contains(err.Error(), "StatusCode 404") {
			return resource_interface_common.NDFCInterfacesValue{}, false, nil
		}
		return resource_interface_common.NDFCInterfacesValue{}, false, fmt.Errorf("GET %s/%s/%s: %v: %s", fabric, entry.SwitchId, name, err, response)
	}
	var result resource_interface_common.NDFCInterfacesValue
	if err := unmarshalVPCInterfaceResponse(response, &result); err != nil {
		return result, false, fmt.Errorf("decode GET %s/%s/%s: %w", fabric, entry.SwitchId, name, err)
	}
	return result, true, nil
}

// vpcDelete deletes interfaces in deterministic order and treats 404 responses
// as success, making repeated deletion safe.
func vpcDelete(client *nd.Client, fabric string, entries map[string]resource_interface_common.NDFCInterfacesValue) error {
	for _, name := range vpcNames(entries) {
		entry := entries[name]
		response, err := vpcAPI(client, fabric, entry.SwitchId, name, api.OpInterfaceDeleteOne).Delete()
		if err != nil && !strings.Contains(err.Error(), "StatusCode 404") {
			return fmt.Errorf("DELETE %s/%s/%s: %v: %s", fabric, entry.SwitchId, name, err, response.String())
		}
	}
	return nil
}

// vpcMergePolicy fills fields omitted from both plan and prior state with their
// live ND values, but only when the policy type is unchanged. This prevents an
// update from clearing remote defaults that the configuration did not specify.
func vpcMergePolicy(plan, state, live resource_interface_common.NDFCNetworkOSPolicyValue) resource_interface_common.NDFCNetworkOSPolicyValue {
	if plan.PolicyType != live.PolicyType || plan.PolicyType != state.PolicyType {
		return plan
	}
	merged := reflect.ValueOf(&plan).Elem()
	previous := reflect.ValueOf(state)
	current := reflect.ValueOf(live)
	for index := 0; index < merged.NumField(); index++ {
		field := merged.Field(index)
		if field.IsZero() && previous.Field(index).IsZero() {
			field.Set(current.Field(index))
		}
	}
	return plan
}

// vpcDeploy submits interface actions under the fabric deploy lock so deploys
// from concurrent provider operations do not overlap.
func vpcDeploy(client *nd.Client, fabric string, entries map[string]resource_interface_common.NDFCInterfacesValue) error {
	if len(entries) == 0 {
		return nil
	}
	actions := make([]vpcAction, 0, len(entries))
	for _, name := range vpcNames(entries) {
		actions = append(actions, vpcAction{name, entries[name].SwitchId})
	}
	body, err := json.Marshal(struct {
		Interfaces []vpcAction `json:"interfaces"`
	}{actions})
	if err != nil {
		return err
	}
	guard := ndapi.Acquire(fabric, "", ndapi.LockDeploy)
	defer guard.Release()
	response, err := vpcAPI(client, fabric, "", "", api.OpInterfaceDeploy).DeployPost(body, nil)
	if err != nil {
		return fmt.Errorf("deploy fabric %q: %v: %s", fabric, err, response.String())
	}
	return vpcCheckBulk(response.Raw)
}

// RscCreateInterfaces creates the planned interfaces, optionally deploys them,
// and refreshes the model from ND. Interfaces are rolled back when deployment
// fails, where ND permits deletion.
func RscCreateInterfaces(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model *resource_interface_common.NDFCInterfaceCommonModel) {
	entries := vpcEntries(ctx, dg, model)
	if dg.HasError() {
		return
	}
	if err := vpcValidateCreate(entries); err != nil {
		dg.AddError("Error Creating VPC Interfaces", err.Error())
		return
	}
	if err := vpcCreate(ctx, client, model.FabricName, entries); err != nil {
		dg.AddError("Error Creating VPC Interfaces", err.Error())
		var readDiagnostics diag.Diagnostics
		RscGetInterfaces(ctx, client, &readDiagnostics, model)
		return
	}
	if model.Deploy {
		if err := vpcDeploy(client, model.FabricName, entries); err != nil {
			dg.AddError("Error Deploying VPC Interfaces", err.Error())
			if rollbackErr := vpcDelete(client, model.FabricName, entries); rollbackErr != nil {
				dg.AddError("Error Rolling Back VPC Interfaces", rollbackErr.Error())
				return
			}
			model.Interfaces = make(map[string]resource_interface_common.NDFCInterfacesValue)
			return
		}
	}
	if len(entries) > 0 && !RscGetInterfaces(ctx, client, dg, model) && !dg.HasError() {
		dg.AddError("Error Creating VPC Interfaces", "No interfaces found after create.")
	}
}

// RscGetInterfaces refreshes the requested interface set and replaces the
// model's map with only the interfaces found in ND.
func RscGetInterfaces(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model *resource_interface_common.NDFCInterfaceCommonModel) bool {
	entries := vpcEntries(ctx, dg, model)
	if dg.HasError() {
		return false
	}
	fresh := make(map[string]resource_interface_common.NDFCInterfacesValue, len(entries))
	for _, name := range vpcNames(entries) {
		entry, found, err := vpcGet(client, model.FabricName, name, entries[name])
		if err != nil {
			dg.AddError("Error Reading VPC Interface", err.Error())
			return false
		}
		if found {
			entry.SwitchId = model.Interfaces[name].SwitchId
			fresh[name] = entry
		}
	}
	model.Interfaces = fresh
	return len(fresh) > 0
}

// RscUpdateInterfaces computes removals, additions, and per-interface updates
// against prior state and live ND data. PUTs are sequential and fail-fast;
// earlier remote changes are not rolled back if a later request fails.
func RscUpdateInterfaces(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, state, plan *resource_interface_common.NDFCInterfaceCommonModel) {
	oldEntries := vpcEntries(ctx, dg, state)
	if dg.HasError() {
		return
	}
	newEntries := vpcEntries(ctx, dg, plan)
	if dg.HasError() {
		return
	}
	if state.FabricName != plan.FabricName {
		dg.AddError("Error Updating VPC Interfaces", "Changing fabric requires replacement.")
		return
	}
	remove := make(map[string]resource_interface_common.NDFCInterfacesValue)
	add := make(map[string]resource_interface_common.NDFCInterfacesValue)
	update := make(map[string]resource_interface_common.NDFCInterfacesValue)
	for name, old := range oldEntries {
		if _, ok := newEntries[name]; !ok {
			remove[name] = old
		}
	}
	for _, name := range vpcNames(newEntries) {
		entry := newEntries[name]
		old, existed := oldEntries[name]
		if existed && (old.SwitchId != entry.SwitchId || old.ConfigData.Mode != entry.ConfigData.Mode || old.ConfigData.NetworkOS.NetworkOsType != entry.ConfigData.NetworkOS.NetworkOsType) {
			remove[name] = old
			add[name] = entry
			continue
		}
		live, found, err := vpcGet(client, plan.FabricName, name, entry)
		if err != nil {
			dg.AddError("Error Reading VPC Interface", err.Error())
			return
		}
		if !found {
			add[name] = entry
			continue
		}
		live.InterfaceName = name
		live.InterfaceType = "vpc"
		live.SwitchId = entry.SwitchId
		if !existed {
			old.ConfigData.NetworkOS.Policy.PolicyType = entry.ConfigData.NetworkOS.Policy.PolicyType
		}
		entry.ConfigData.NetworkOS.Policy = vpcMergePolicy(entry.ConfigData.NetworkOS.Policy, old.ConfigData.NetworkOS.Policy, live.ConfigData.NetworkOS.Policy)
		if !reflect.DeepEqual(entry, live) {
			update[name] = entry
		}
	}
	if err := vpcValidateCreate(add); err != nil {
		dg.AddError("Error Updating VPC Interfaces", err.Error())
		return
	}
	if err := vpcDelete(client, plan.FabricName, remove); err != nil {
		dg.AddError("Error Updating VPC Interfaces", err.Error())
		return
	}
	if plan.Deploy && len(remove) > 0 {
		if err := vpcDeploy(client, plan.FabricName, remove); err != nil {
			dg.AddError("Error Deploying VPC Interfaces", err.Error())
			return
		}
	}
	if err := vpcCreate(ctx, client, plan.FabricName, add); err != nil {
		dg.AddError("Error Updating VPC Interfaces", err.Error())
		return
	}
	for _, name := range vpcNames(update) {
		entry := update[name]
		body, err := json.Marshal(vpcWireEntry(entry))
		if err != nil {
			dg.AddError("Error Updating VPC Interface", err.Error())
			return
		}
		response, err := vpcAPI(client, plan.FabricName, entry.SwitchId, name, api.OpInterfaceUpdateOne).Put(body, nil)
		if err != nil {
			dg.AddError("Error Updating VPC Interface", fmt.Sprintf("PUT %s/%s: %v: %s", entry.SwitchId, name, err, response.String()))
			return
		}
	}
	if plan.Deploy && (len(add) > 0 || len(update) > 0 || !state.Deploy) {
		if err := vpcDeploy(client, plan.FabricName, newEntries); err != nil {
			dg.AddError("Error Deploying VPC Interfaces", err.Error())
			return
		}
	}
	if len(newEntries) > 0 && !RscGetInterfaces(ctx, client, dg, plan) && !dg.HasError() {
		dg.AddError("Error Updating VPC Interfaces", "No interfaces found after update.")
	}
}

// RscDeleteInterfaces removes all managed interfaces and optionally deploys
// the resulting configuration.
func RscDeleteInterfaces(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model *resource_interface_common.NDFCInterfaceCommonModel) {
	entries := vpcEntries(ctx, dg, model)
	if dg.HasError() {
		return
	}
	if err := vpcDelete(client, model.FabricName, entries); err != nil {
		dg.AddError("Error Deleting VPC Interfaces", err.Error())
		return
	}
	if model.Deploy {
		if err := vpcDeploy(client, model.FabricName, entries); err != nil {
			dg.AddError("Error Deploying VPC Interfaces", err.Error())
		}
	}
}

// RscDeployInterfaces explicitly deploys the interfaces in the model without
// creating, updating, or deleting them.
func RscDeployInterfaces(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model *resource_interface_common.NDFCInterfaceCommonModel) {
	entries := vpcEntries(ctx, dg, model)
	if dg.HasError() {
		return
	}
	if err := vpcDeploy(client, model.FabricName, entries); err != nil {
		dg.AddError("Error Deploying VPC Interfaces", err.Error())
	}
}
