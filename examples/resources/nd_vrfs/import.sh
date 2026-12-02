
# Format of ID used for import:
# Import reads VRF definitions only. Configure switch attachments explicitly after import.
# For simple names: fabric_name/[comma-separated VRF names].
# For literal names, pass a JSON object with fabric_name and a vrfs array. Each array entry is one complete VRF name.
# terraform import nd_vrfs.test_resource_vrfs_1 '{"fabric_name":"DC_FABRIC","vrfs":["BLUE"]}'
terraform import nd_vrfs.test_resource_vrfs_1 'DC_FABRIC/[BLUE]'
