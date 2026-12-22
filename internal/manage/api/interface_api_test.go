// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package api

import "testing"

// TestInterfaceUrlEscapesName: "/" in ethernet names must be escaped.
func TestInterfaceUrlEscapesName(t *testing.T) {
	c := &InterfaceAPI{FabricName: "f1", SwitchId: "S1", InterfaceName: "Ethernet1/21"}
	want := "/manage/fabrics/f1/switches/S1/interfaces/Ethernet1%2F21"
	for _, op := range []InterfaceOperation{OpInterfaceGetOne, OpInterfaceUpdateOne} {
		c.Operation = op
		if got := c.GetUrl(); got != want {
			t.Errorf("GetUrl(op=%d) = %q, want %q", op, got, want)
		}
	}
	if c.PutUrl() != want || c.DeleteUrl() != want {
		t.Errorf("Put/Delete URL not escaped: %q %q", c.PutUrl(), c.DeleteUrl())
	}
	c.InterfaceName = "loopback100"
	if got := c.PutUrl(); got != "/manage/fabrics/f1/switches/S1/interfaces/loopback100" {
		t.Errorf("loopback URL changed: %q", got)
	}
}
