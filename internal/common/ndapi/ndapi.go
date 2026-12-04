// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package ndapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/netascode/go-nd"

	"github.com/tidwall/gjson"
)

type NexusDashboardAPI interface {
	GetUrl() string
	PostUrl() string
	PutUrl() string
	DeleteUrl() string
	GetQueryParams() []string
	RscName() string
}

type NexusDashboardAPICommon struct {
	NexusDashboardAPI
	Client *nd.Client
	Fabric string // Fabric scope for locking; defaults to DefaultFabric if empty
}

// APIOptions encapsulates optional settings for API calls.
type APIOptions struct {
	// DisablePayloadLog suppresses SDK logging of request and response bodies.
	DisablePayloadLog bool

	// Context is the optional operation context for the SDK request.
	Context context.Context
}

// Mods builds the request modifier list from the options and payload.
// Returns nil if the receiver is nil and the payload is valid JSON.
// Payload is given just in case there are payload based options, eg. Json here
func (o *APIOptions) Mods(payload []byte) []func(*nd.Req) {
	var mods []func(*nd.Req)
	if o != nil && o.DisablePayloadLog {
		mods = append(mods, nd.NoLogPayload)
	}
	// Apply the operation deadline to in-flight requests. WithContext returns
	// a copy, so replace the request the SDK will send.
	if o != nil && o.Context != nil {
		mods = append(mods, func(req *nd.Req) {
			req.HttpReq = req.HttpReq.WithContext(o.Context)
		})
	}
	if !json.Valid(payload) {
		mods = append(mods, nd.RemoveContentType)
	}
	return mods
}

// FabricScope returns the fabric name used for lock scoping.
// Returns DefaultFabric ("global") when Fabric is not set.
func (c NexusDashboardAPICommon) FabricScope() string {
	return fabricOrDefault(c.Fabric)
}

// Get reads under the standard CRUD lock and forwards request modifiers such
// as payload-log suppression and operation context.
func (c NexusDashboardAPICommon) Get(mods ...func(*nd.Req)) ([]byte, error) {
	return c.GetWithOptions(nil)
}

// GetWithOptions executes the usual CRUD GET with optional request settings.
func (c NexusDashboardAPICommon) GetWithOptions(opts *APIOptions) ([]byte, error) {
	guard := Acquire(c.FabricScope(), c.NexusDashboardAPI.RscName(), LockCRUD)
	defer guard.Release()
	return c.get(mods...)
}

// GetWithDeployLock reads status during deployment using the caller's active
// fabric write lock. Taking the normal CRUD lock here would deadlock.
func (c NexusDashboardAPICommon) GetWithDeployLock(guard *LockGuard, mods ...func(*nd.Req)) ([]byte, error) {
	if !guard.holdsDeployLock(c.FabricScope()) {
		return nil, fmt.Errorf("active deploy lock required for fabric %q", c.FabricScope())
	}
	return c.get(mods...)
}

func (c NexusDashboardAPICommon) get(mods ...func(*nd.Req)) ([]byte, error) {
	url := c.NexusDashboardAPI.GetUrl()
	// Append query parameters (e.g. configOnly=true) if the resource provides them.
	if qp := c.NexusDashboardAPI.GetQueryParams(); len(qp) > 0 {
		sep := "?"
		if strings.Contains(url, "?") {
			sep = "&"
		}
		url += sep + strings.Join(qp, "&")
	}
	log.Printf("Get URL: %s\n", url)
	if c.Client == nil {
		log.Printf("************Client is nil********************")
	}

	res, err := c.Client.GetRawJson(url, mods...)
	if err != nil {
		return nil, err
	}

	log.Printf("Finished GET: %s\n", url)
	return res, nil
}

// Post executes a CRUD POST with hierarchical locking.
func (c NexusDashboardAPICommon) Post(payload []byte, opts *APIOptions) (gjson.Result, error) {
	guard := Acquire(c.FabricScope(), c.NexusDashboardAPI.RscName(), LockCRUD)
	defer guard.Release()
	return c.post(payload, opts)
}

// PostWithDeployLock runs a POST, such as a status query or preview, while
// the caller holds the fabric write lock. Deployment submissions use DeployPost.
func (c NexusDashboardAPICommon) PostWithDeployLock(guard *LockGuard, payload []byte, opts *APIOptions) (gjson.Result, error) {
	if !guard.holdsDeployLock(c.FabricScope()) {
		return gjson.Result{}, fmt.Errorf("active deploy lock required for fabric %q", c.FabricScope())
	}
	return c.post(payload, opts)
}

func (c NexusDashboardAPICommon) post(payload []byte, opts *APIOptions) (gjson.Result, error) {
	url := c.NexusDashboardAPI.PostUrl()
	path, _, _ := strings.Cut(url, "?")
	// Match the operation segment so fabric names containing "deploy" work.
	if strings.HasSuffix(path, "/deploy") {
		panic("Deploy URL detected in Post call. Use DeployPost method for deployments")
	}

	return c.Client.Post(url, string(payload), opts.Mods(payload)...)
}

// Put executes a CRUD PUT with hierarchical locking.
func (c NexusDashboardAPICommon) Put(payload []byte, opts *APIOptions) (gjson.Result, error) {
	guard := Acquire(c.FabricScope(), c.NexusDashboardAPI.RscName(), LockCRUD)
	defer guard.Release()

	url := c.NexusDashboardAPI.PutUrl()
	path, _, _ := strings.Cut(url, "?")
	if parent, deploy := strings.CutSuffix(path, "/deploy"); deploy {
		// Restrict the guard to Manage action collections so a CRUD item can
		// use the literal name "deploy".
		switch parent[strings.LastIndexByte(parent, '/')+1:] {
		case "actions", "switchActions", "interfaceActions", "networkActions", "tenantActions", "vrfActions":
			panic("Deploy URL detected in Put call. Use DeployPost method for deployments")
		}
	}

	return c.Client.Put(url, string(payload), opts.Mods(payload)...)
}

func (c NexusDashboardAPICommon) Delete(payload ...[]byte) (gjson.Result, error) {
	guard := Acquire(c.FabricScope(), c.NexusDashboardAPI.RscName(), LockCRUD)
	defer guard.Release()

	body := ""
	if len(payload) > 0 && payload[0] != nil {
		body = string(payload[0])
	}

	qp := c.NexusDashboardAPI.GetQueryParams()
	var res nd.Res
	var err error
	if qp != nil && body == "" {
		res, err = c.Client.Delete(c.NexusDashboardAPI.DeleteUrl(), "", func(req *nd.Req) {
			q := req.HttpReq.URL.Query()
			for _, s := range qp {
				keys := strings.Split(s, "=")
				q.Add(keys[0], keys[1])
			}
			req.HttpReq.URL.RawQuery = q.Encode()
		})
	} else {
		res, err = c.Client.Delete(c.NexusDashboardAPI.DeleteUrl(), body)
	}
	return res, err
}

// DeployPost performs a caller-locked deployment POST and forwards SDK options.
// It does not acquire a CRUD lock.
func (c NexusDashboardAPICommon) DeployPost(payload []byte, opts *APIOptions) (gjson.Result, error) {
	url := c.NexusDashboardAPI.PostUrl()
	log.Printf("Deploy Post URL: %s\n", url)

	return c.Client.Post(url, string(payload), opts.Mods(payload)...)
}

func (c NexusDashboardAPICommon) GetUrl() string {
	panic("GetUrl() not implemented")
}

func (c NexusDashboardAPICommon) PostUrl() string {
	panic("PostUrl() not implemented")
}

func (c NexusDashboardAPICommon) PutUrl() string {
	panic("PutUrl() not implemented")
}

func (c NexusDashboardAPICommon) DeleteUrl() string {
	panic("DeleteUrl() not implemented")
}
