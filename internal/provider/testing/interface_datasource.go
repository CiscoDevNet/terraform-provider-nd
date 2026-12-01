// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package testing

// InterfaceDataSourceTestData contains the inputs rendered into one
// nd_interface data-source block in an acceptance-test configuration.
type InterfaceDataSourceTestData struct {
	RscName               string
	FabricName            string
	SwitchID              string
	InterfaceType         string
	InterfaceNames        []string
	IncludeFabricName     bool
	IncludeSwitchID       bool
	IncludeInterfaceType  bool
	IncludeInterfaceNames bool
}

// InterfaceDataSource creates a fully specified interface datasource test case.
func InterfaceDataSource(name, fabricName, switchID, interfaceType string) *InterfaceDataSourceTestData {
	return &InterfaceDataSourceTestData{
		RscName:              name,
		FabricName:           fabricName,
		SwitchID:             switchID,
		InterfaceType:        interfaceType,
		IncludeFabricName:    true,
		IncludeSwitchID:      true,
		IncludeInterfaceType: true,
	}
}
