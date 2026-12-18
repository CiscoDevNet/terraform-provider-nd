
# Format of ID used for import:
# Import reads each named Network, its actual DHCP server list, and eligible explicit attachments. The saved state uses canonical switch serials as attachment keys. Both deploy flags start false. Blank imported attachment freeform configuration is saved as null.
# Import skips completed detached rows and fails when peer ownership or ownership of an unfinished detach cannot be established.
# Match the imported serial-keyed attachments in HCL to retain them. With matching HCL and deploy off, the first normal plan is empty. Enabling deploy in HCL plans a policy change even when the imported attachments are already deployed.
# Destroy reads current Nexus Dashboard attachment rows for the imported Network definitions, detaches eligible explicit attachments, and completes eligible pending detach cleanup before removing each definition. Cleanup stops for a Network when ownership of a peer row is unclear. Declare the dependency on nd_vrfs so Terraform destroys Networks before their VRFs.
# For simple names: fabric_name/[comma-separated Network names].
# For literal names, pass a JSON object with fabric_name and a networks array. Each array entry is one complete Network name.
# terraform import nd_networks.test_resource_networks_1 '{"fabric_name":"DC_FABRIC","networks":["WEB"]}'
terraform import nd_networks.test_resource_networks_1 'DC_FABRIC/[WEB]'
