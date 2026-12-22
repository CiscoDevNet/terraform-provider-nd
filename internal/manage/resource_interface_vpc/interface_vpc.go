package resource_interface_vpc

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"terraform-provider-nd/internal/manage"
	"terraform-provider-nd/internal/manage/resource_interface_common"
	"terraform-provider-nd/internal/registry"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const ModuleKey = "manage"

var (
	_ resource.Resource                   = &interfaceVpcResource{}
	_ resource.ResourceWithConfigure      = &interfaceVpcResource{}
	_ resource.ResourceWithValidateConfig = &interfaceVpcResource{}
	_ resource.ResourceWithImportState    = &interfaceVpcResource{}
)

// interfaceVpcResource implements the Terraform lifecycle for one or more VPC
// interfaces. Entries can target a resource-level switch or specify a switch
// individually; the resolved targets are used for API requests and state IDs.
type interfaceVpcResource struct {
	manageClient *manage.NexusDashboardManage
}

// NewInterfaceVpcResource constructs the provider resource registered for
// nd_interface_vpc.
func NewInterfaceVpcResource() resource.Resource { return &interfaceVpcResource{} }

// Metadata derives the resource type name from the configured provider name.
func (r *interfaceVpcResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_interface_vpc"
}

// Schema supplies the generated Terraform schema for the VPC resource.
func (r *interfaceVpcResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = InterfaceVpcResourceSchema(ctx)
}

// Configure obtains the manage API client from provider configuration and
// reports a diagnostic if the expected provider module is unavailable.
func (r *interfaceVpcResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	provider, ok := req.ProviderData.(registry.ClientProvider)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected registry.ClientProvider, got %T.", req.ProviderData))
		return
	}
	module := provider.GetModule(ModuleKey)
	client, ok := module.(*manage.NexusDashboardManage)
	if !ok || client == nil {
		resp.Diagnostics.AddError("Manage Module Not Available", fmt.Sprintf("Expected *manage.NexusDashboardManage, got %T.", module))
		return
	}
	r.manageClient = client
}

// ValidateConfig checks cross-attribute and mode/policy constraints before
// Terraform invokes Create or Update.
func (r *interfaceVpcResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	vpcConfigValidator{}.ValidateResource(ctx, req, resp)
}

// configured guards lifecycle operations that require an initialized API
// configured guards lifecycle operations that require an initialized manage
// API client and reports a diagnostic when that client is unavailable.
func (r *interfaceVpcResource) configured(diagnostics *diag.Diagnostics) bool {
	if r.manageClient == nil || r.manageClient.ApiClient == nil {
		diagnostics.AddError("Manage Client Not Configured", "The manage client must be configured before managing VPC interfaces.")
		return false
	}
	return true
}

// vpcResourceID creates a stable import/state identifier from the fabric,
// resource-level switch, and sorted interface targets. Per-interface switch
// IDs are included when they differ from the resource-level switch.
func vpcResourceID(data *resource_interface_common.NDFCInterfaceCommonModel) string {
	names := make([]string, 0, len(data.Interfaces))
	for name, entry := range data.Interfaces {
		if entry.SwitchId != "" && entry.SwitchId != data.SwitchId {
			names = append(names, entry.SwitchId+":"+name)
		} else {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return data.FabricName + "/" + data.SwitchId + "/" + strings.Join(names, ",")
}

// Create validates the requested fabric and switches, creates the interfaces,
// optionally deploys them, and writes state only after the operation succeeds.
func (r *interfaceVpcResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var model InterfaceVpcModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() || !r.configured(&resp.Diagnostics) {
		return
	}
	data := model.GetModelData()
	data.Id = vpcResourceID(data)
	if err := vpcValidateFabricAndSwitches(ctx, r.manageClient.ApiClient, data); err != nil {
		resp.Diagnostics.AddError("Invalid VPC Fabric or Switch", err.Error())
		return
	}
	model.Id = types.StringValue(data.Id)
	resource_interface_common.RscCreateInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &model)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

// Read refreshes the configured interfaces from ND. If none of the requested
// interfaces remain, the resource is removed from Terraform state.
func (r *interfaceVpcResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state InterfaceVpcModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !r.configured(&resp.Diagnostics) {
		return
	}
	tflog.Debug(ctx, "Reading VPC interfaces", map[string]interface{}{
		"fabric_name": state.FabricName.ValueString(),
		"switch_id":   state.SwitchId.ValueString(),
	})

	found := resource_interface_common.RscGetInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &state)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update reconciles planned interfaces with prior state and live ND data.
// State is written only on success; ND may already have accepted earlier
// per-interface updates if a later request returns an error.
func (r *interfaceVpcResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state InterfaceVpcModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.configured(&resp.Diagnostics) {
		return
	}
	planData := plan.GetModelData()
	planData.Id = vpcResourceID(planData)
	if err := vpcValidateFabricAndSwitches(ctx, r.manageClient.ApiClient, planData); err != nil {
		resp.Diagnostics.AddError("Invalid VPC Fabric or Switch", err.Error())
		return
	}
	plan.Id = types.StringValue(planData.Id)
	resource_interface_common.RscUpdateInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &state, &plan)
	if resp.Diagnostics.HasError() {
		return
	}
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

// Delete removes the managed interfaces and deploys the removal when requested.
func (r *interfaceVpcResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state InterfaceVpcModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.configured(&resp.Diagnostics) {
		return
	}
	resource_interface_common.RscDeleteInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &state)
}

// ImportState accepts fabric_name/switch_id/interface1,interface2,..., reads
// those interfaces from ND, and stores the resulting configuration in state.
func (r *interfaceVpcResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "Expected fabric_name/switch_id/interface1,interface2,...")
		return
	}
	if !r.configured(&resp.Diagnostics) {
		return
	}
	entries := make(map[string]attr.Value)
	for _, name := range strings.Split(parts[2], ",") {
		name = strings.TrimSpace(name)
		if name != "" {
			entries[name] = NewInterfacesValueUnknown()
		}
	}
	if len(entries) == 0 {
		resp.Diagnostics.AddError("Invalid Import ID", "At least one interface name is required.")
		return
	}
	interfaceMap, diagnostics := types.MapValue(InterfacesValue{}.Type(ctx), entries)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	model := InterfaceVpcModel{Id: types.StringValue(req.ID), FabricName: types.StringValue(parts[0]), SwitchId: types.StringValue(parts[1]), Deploy: types.BoolValue(false), Interfaces: interfaceMap}
	if !resource_interface_common.RscGetInterfaces(ctx, r.manageClient.ApiClient, &resp.Diagnostics, &model) {
		if !resp.Diagnostics.HasError() {
			resp.Diagnostics.AddError("Import Failed", fmt.Sprintf("No interfaces found for %q.", req.ID))
		}
		return
	}
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
	}
}
