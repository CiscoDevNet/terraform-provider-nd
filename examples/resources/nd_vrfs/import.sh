
# Format of ID used for import:
# Import reads VRF definitions and saves eligible switch attachments by serial number. Match those entries in `attach_list` to keep them.
# Import sets resource-level and per-VRF `deploy` to `false` in Terraform state.
# Import saves blank attachment `freeform_config` as null. Omit the setting in HCL to match that state. An explicit empty string on an already blank attachment plans a state update without writing the attachment to Nexus Dashboard.
# If the configuration sets resource-level `deploy = true`, the first plan proposes an in-place change from `false` to `true`, even when the imported attachments already show `deployed`.
# For simple names: fabric_name/[comma-separated VRF names].
# For literal names, pass a JSON object with fabric_name and a vrfs array. Each array entry is one complete VRF name.
# terraform import nd_vrfs.test_resource_vrfs_1 '{"fabric_name":"DC_FABRIC","vrfs":["BLUE"]}'
terraform import nd_vrfs.test_resource_vrfs_1 'DC_FABRIC/[BLUE]'
