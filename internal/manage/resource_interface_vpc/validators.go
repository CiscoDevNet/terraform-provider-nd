package resource_interface_vpc

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

type vpcConfigValidator struct{}

// ValidateResource checks constraints that depend on multiple attributes or
// interface entries. Checks that need the interface map or mode/policy
// discriminators are deferred while those values are unknown; errors identify
// the corresponding attribute path.
func (vpcConfigValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config InterfaceVpcModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.Interfaces.IsNull() || config.Interfaces.IsUnknown() {
		return
	}

	entries := make(map[string]InterfacesValue, len(config.Interfaces.Elements()))
	resp.Diagnostics.Append(config.Interfaces.ElementsAs(ctx, &entries, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for name, entry := range entries {
		entryPath := path.Root("interfaces").AtMapKey(name)
		// A switch target must be set at exactly one level: on the resource or
		// on this interface, but not both or neither.
		if !config.SwitchId.IsUnknown() && !entry.SwitchId.IsUnknown() {
			resourceSwitch := !config.SwitchId.IsNull() && strings.TrimSpace(config.SwitchId.ValueString()) != ""
			entrySwitch := !entry.SwitchId.IsNull() && strings.TrimSpace(entry.SwitchId.ValueString()) != ""
			if resourceSwitch == entrySwitch {
				resp.Diagnostics.AddAttributeError(entryPath.AtName("switch_id"), "Invalid switch_id", "Set a non-empty switch_id either at the resource level or on each interface, but not both.")
			}
		}
		if !entry.PeerSwitchId.IsUnknown() {
			if err := validateVPCPeerSwitchID(entry.PeerSwitchId.ValueString()); err != nil {
				resp.Diagnostics.AddAttributeError(entryPath.AtName("peer_switch_id"), "Peer switch ID required", err.Error())
			}
		}

		if entry.Mode.IsNull() || entry.Mode.IsUnknown() || entry.NetworkOsType.IsNull() || entry.NetworkOsType.IsUnknown() || entry.PolicyType.IsNull() || entry.PolicyType.IsUnknown() {
			continue
		}
		if entry.PeerSwitchId.IsNull() || entry.PeerSwitchId.IsUnknown() || strings.TrimSpace(entry.PeerSwitchId.ValueString()) == "" {
			resp.Diagnostics.AddAttributeError(entryPath.AtName("peer_switch_id"), "Peer switch ID required", "peer_switch_id is required to create a VPC interface; set the other switch in the configured VPC pair.")
		}
		// Mode/policy validation requires known discriminator values and uses
		// the same policy matrix as the CRUD preflight checks.
		mode, networkOS, policy := entry.Mode.ValueString(), entry.NetworkOsType.ValueString(), entry.PolicyType.ValueString()
		if !isSupportedVPCPolicy(mode, networkOS, policy) {
			resp.Diagnostics.AddAttributeError(entryPath.AtName("policy_type"), "Invalid VPC policy", fmt.Sprintf("Policy type %q is not supported for mode %q and network_os_type %q.", policy, mode, networkOS))
		}
		if !entry.TemplateName.IsUnknown() {
			hasTemplate := !entry.TemplateName.IsNull() && strings.TrimSpace(entry.TemplateName.ValueString()) != ""
			if policy == "userDefined" && !hasTemplate {
				resp.Diagnostics.AddAttributeError(entryPath.AtName("template_name"), "Template name required", "template_name is required when policy_type is userDefined.")
			} else if policy != "userDefined" && hasTemplate {
				resp.Diagnostics.AddAttributeError(entryPath.AtName("template_name"), "Invalid template name", "template_name is only valid when policy_type is userDefined.")
			}
		}
		if policy != "userDefined" && !entry.TemplateConfig.IsNull() && !entry.TemplateConfig.IsUnknown() {
			resp.Diagnostics.AddAttributeError(entryPath.AtName("template_config"), "Invalid template configuration", "template_config is only valid when policy_type is userDefined.")
		}
	}
}
