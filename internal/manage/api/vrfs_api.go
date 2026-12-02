// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"net/url"
	"strconv"

	"terraform-provider-nd/internal/common/ndapi"

	"github.com/netascode/go-nd"
)

const RscNameVrfs = "vrfs"

// VrfAPI selects endpoints for one fabric. The embedded common API supplies
// the standard locked CRUD methods.
type VrfAPI struct {
	ndapi.NexusDashboardAPICommon
	fabricPath string
	path       string
}

func NewVrfAPI(client *nd.Client, fabric string) *VrfAPI {
	api := &VrfAPI{fabricPath: "/manage/fabrics/" + url.PathEscape(fabric)}
	api.Client = client
	api.Fabric = fabric
	return api
}

func (c VrfAPI) endpoint(path string) *VrfAPI {
	c.path = c.fabricPath + path
	c.NexusDashboardAPI = &c
	return &c
}

func (c *VrfAPI) Definitions() *VrfAPI {
	return c.endpoint("/vrfs")
}

func (c *VrfAPI) Definition(name string) *VrfAPI {
	return c.endpoint("/vrfs/" + url.PathEscape(name))
}

func (c *VrfAPI) Remove() *VrfAPI {
	return c.endpoint("/vrfActions/remove")
}

func (c *VrfAPI) Attachments() *VrfAPI {
	return c.endpoint("/vrfAttachments")
}

func (c *VrfAPI) AttachmentQuery(offset, max int) *VrfAPI {
	query := url.Values{
		"offset":     {strconv.Itoa(offset)},
		"max":        {strconv.Itoa(max)},
		"includeAll": {"true"},
	}
	return c.endpoint("/vrfAttachments/query?" + query.Encode())
}

func (c *VrfAPI) Preview() *VrfAPI {
	return c.endpoint("/vrfActions/preview")
}

func (c *VrfAPI) Deploy() *VrfAPI {
	return c.endpoint("/vrfActions/deploy")
}

func (c *VrfAPI) RscName() string {
	return RscNameVrfs
}

func (c *VrfAPI) GetQueryParams() []string {
	return nil
}

func (c *VrfAPI) GetUrl() string {
	return c.path
}

func (c *VrfAPI) PostUrl() string {
	return c.path
}

func (c *VrfAPI) PutUrl() string {
	return c.path
}

func (c *VrfAPI) DeleteUrl() string {
	return c.path
}
