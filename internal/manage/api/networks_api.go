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

const RscNameNetworks = "networks"

// NetworkAPI selects the Manage endpoints for one fabric. The embedded
// common API provides the standard CRUD and deployment request methods.
type NetworkAPI struct {
	ndapi.NexusDashboardAPICommon
	fabricPath string
	path       string
}

func NewNetworkAPI(client *nd.Client, fabric string) *NetworkAPI {
	api := &NetworkAPI{fabricPath: "/manage/fabrics/" + url.PathEscape(fabric)}
	api.Client = client
	api.Fabric = fabric
	return api
}

func (c NetworkAPI) endpoint(path string) *NetworkAPI {
	c.path = c.fabricPath + path
	c.NexusDashboardAPI = &c
	return &c
}

func (c *NetworkAPI) Definitions() *NetworkAPI { return c.endpoint("/networks") }

func (c *NetworkAPI) Definition(name string) *NetworkAPI {
	return c.endpoint("/networks/" + url.PathEscape(name))
}

func (c *NetworkAPI) Remove() *NetworkAPI { return c.endpoint("/networkActions/remove") }

func (c *NetworkAPI) Attachments() *NetworkAPI { return c.endpoint("/networkAttachments") }

func (c *NetworkAPI) AttachmentQuery(offset, max int) *NetworkAPI {
	query := url.Values{
		"offset":     {strconv.Itoa(offset)},
		"max":        {strconv.Itoa(max)},
		"includeAll": {"true"},
	}
	return c.endpoint("/networkAttachments/query?" + query.Encode())
}

func (c *NetworkAPI) ListPage(offset, max int) *NetworkAPI {
	return c.listPage(offset, max, "")
}

func (c *NetworkAPI) ListPageByName(offset, max int) *NetworkAPI {
	return c.listPage(offset, max, "networkName:asc")
}

func (c *NetworkAPI) listPage(offset, max int, sort string) *NetworkAPI {
	query := url.Values{"offset": {strconv.Itoa(offset)}, "max": {strconv.Itoa(max)}}
	if sort != "" {
		query.Set("sort", sort)
	}
	return c.endpoint("/networks?" + query.Encode())
}

// VRFIdentityListPage selects a read-only VRF definition page for Networks'
// cross-resource identity checks without depending on a newer VRF API helper.
func (c *NetworkAPI) VRFIdentityListPage(offset, max int) *NetworkAPI {
	query := url.Values{"offset": {strconv.Itoa(offset)}, "max": {strconv.Itoa(max)}}
	return c.endpoint("/vrfs?" + query.Encode())
}

func (c *NetworkAPI) Deploy() *NetworkAPI { return c.endpoint("/networkActions/deploy") }

func (c *NetworkAPI) Preview() *NetworkAPI { return c.endpoint("/networkActions/preview") }

func (c *NetworkAPI) List() *NetworkAPI { return c.endpoint("/networks") }

func (c *NetworkAPI) RscName() string { return RscNameNetworks }

func (c *NetworkAPI) GetQueryParams() []string { return nil }

func (c *NetworkAPI) GetUrl() string { return c.path }

func (c *NetworkAPI) PostUrl() string { return c.path }

func (c *NetworkAPI) PutUrl() string { return c.path }

func (c *NetworkAPI) DeleteUrl() string { return c.path }
