// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package manage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sync"

	"terraform-provider-nd/internal/common/ndapi"
	"terraform-provider-nd/internal/manage/api"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	nd "github.com/netascode/go-nd"
)

// SwitchEntry represents essential switch information cached from the inventory API.
type SwitchEntry struct {
	SerialNumber       string
	SwitchID           string
	IPAddress          string
	FabricManagementIp string
	FabricName         string
	Hostname           string
	SwitchRole         string
	Model              string
}

// switchInventoryResponse is shared by the global and fabric-scoped switch
// inventory endpoints.
type switchInventoryResponse struct {
	Switches []switchInventoryItem `json:"switches,omitempty"`
}

// switchInventoryItem represents a single switch in the inventory API response.
type switchInventoryItem struct {
	SerialNumber       string          `json:"serialNumber,omitempty"`
	SwitchID           json.RawMessage `json:"switchId,omitempty"`
	IPAddress          string          `json:"ip,omitempty"`
	FabricManagementIp string          `json:"fabricManagementIp,omitempty"`
	FabricName         string          `json:"fabricName,omitempty"`
	Hostname           string          `json:"hostname,omitempty"`
	SwitchRole         string          `json:"switchRole,omitempty"`
	Model              string          `json:"model,omitempty"`
}

// SwitchDB is a thread-safe, lazily-populated cache of switch information
// indexed by fabric name and IP address. Serial lookups scan the unique-IP map
// and fall back to the collision index when an IP is ambiguous.
//
// The cache is populated on first access per fabric via the inventory API
// (GET /manage/fabrics/{fabric}/switches). The write lock is held during
// the API call to prevent duplicate concurrent loads for the same fabric.
//
// Duplicate IP safety: if different switch serials report the same IP, that
// IP is deliberately omitted from the cache. SwitchDB consumers must then
// fail IP resolution. The entries remain available by serial number.
//
// Invalidation: callers must call ClearFabric after inventory mutations
// (switch add/remove/update) so subsequent lookups see fresh data.
type SwitchDB struct {
	mu                    sync.RWMutex
	byIP                  map[string]map[string]*SwitchEntry // fabric → IP → entry
	collidingBySerial     map[string]map[string]*SwitchEntry
	switchesWithoutSerial map[string][]*SwitchEntry
	globalBySerial        map[string]*SwitchEntry
	globalByIP            map[string]*SwitchEntry
	globalLoaded          bool
	client                *nd.Client
}

// switchDBInstance is the process-wide singleton, initialised once in
// InitSwitchDBInstance (called from manage.NewManage). Any package that
// needs IP→serial resolution can call GetSwitchDBInstance() instead of
// threading a *SwitchDB argument through the call chain.
var switchDBInstance *SwitchDB

// InitSwitchDBInstance creates the singleton SwitchDB with the given API
// client. Safe to call multiple times; only the first call takes effect.
func InitSwitchDBInstance(client *nd.Client) {
	if switchDBInstance == nil {
		switchDBInstance = NewSwitchDB(client)
	}
}

// GetSwitchDBInstance returns the singleton SwitchDB. Panics if
// InitSwitchDBInstance has not been called (provider misconfiguration).
func GetSwitchDBInstance() *SwitchDB {
	if switchDBInstance == nil {
		panic("manage.GetSwitchDBInstance called before InitSwitchDBInstance")
	}
	return switchDBInstance
}

// ResetSwitchDBForTest tears down the singleton so unit tests can
// re-initialise with a fresh instance. Production code must not call this.
func ResetSwitchDBForTest() {
	switchDBInstance = nil
}

// NewSwitchDB creates a new SwitchDB backed by the given API client.
func NewSwitchDB(client *nd.Client) *SwitchDB {
	return &SwitchDB{
		byIP:                  make(map[string]map[string]*SwitchEntry),
		collidingBySerial:     make(map[string]map[string]*SwitchEntry),
		switchesWithoutSerial: make(map[string][]*SwitchEntry),
		globalBySerial:        make(map[string]*SwitchEntry),
		globalByIP:            make(map[string]*SwitchEntry),
		client:                client,
	}
}

// GetSwitchByID returns a switch from the global inventory using its serial
// number or IP address. It loads GET /manage/inventory/switches on first use.
func (db *SwitchDB) GetSwitchByID(ctx context.Context, switchID string) (*SwitchEntry, bool) {
	db.mu.RLock()
	if db.globalLoaded {
		entry := db.globalBySerial[switchID]
		if entry == nil {
			entry = db.globalByIP[switchID]
		}
		db.mu.RUnlock()
		return entry, entry != nil
	}
	db.mu.RUnlock()

	db.mu.Lock()
	defer db.mu.Unlock()
	if !db.globalLoaded {
		if err := db.loadGlobalInventoryLocked(ctx); err != nil {
			tflog.Warn(ctx, "SwitchDB: failed to load global switch inventory", map[string]interface{}{
				"error": err.Error(),
			})
			return nil, false
		}
	}
	entry := db.globalBySerial[switchID]
	if entry == nil {
		entry = db.globalByIP[switchID]
	}
	return entry, entry != nil
}

// GetFabricName returns the fabric associated with a switch identified by
// serial number or IP address in the global inventory.
func (db *SwitchDB) GetFabricName(ctx context.Context, switchID string) (string, bool) {
	entry, ok := db.GetSwitchByID(ctx, switchID)
	if !ok || entry.FabricName == "" {
		return "", false
	}
	return entry.FabricName, true
}

// GetSerialByIP returns the serial number for a switch identified by IP address.
// Auto-loads the fabric's switch data on first access.
func (db *SwitchDB) GetSerialByIP(ctx context.Context, fabricName, ipAddress string) (string, bool) {
	entry, ok := db.GetSwitchByIP(ctx, fabricName, ipAddress)
	if !ok {
		return "", false
	}
	return entry.SerialNumber, true
}

// GetSwitchByIP returns the full SwitchEntry for a switch identified by IP address.
// Auto-loads the fabric's switch data on first access.
func (db *SwitchDB) GetSwitchByIP(ctx context.Context, fabricName, ipAddress string) (*SwitchEntry, bool) {
	return db.lookup(ctx, fabricName, func(fabricMap map[string]*SwitchEntry) (*SwitchEntry, bool) {
		entry, ok := fabricMap[ipAddress]
		return entry, ok
	})
}

// GetIPBySerial returns the IP address for a switch identified by serial number.
// Auto-loads the fabric's switch data on first access. The common path scans
// the fabric's unique-IP entries and ambiguous-IP entries use the serial index.
func (db *SwitchDB) GetIPBySerial(ctx context.Context, fabricName, serialNumber string) (string, bool) {
	entry, ok := db.GetSwitchBySerial(ctx, fabricName, serialNumber)
	if !ok {
		return "", false
	}
	ip := entry.FabricManagementIp
	if ip == "" {
		ip = entry.IPAddress
	}
	return ip, ip != ""
}

// GetSwitchBySerial returns the full SwitchEntry for a switch identified by serial number.
// Auto-loads the fabric's switch data on first access. The common path scans
// the fabric's unique-IP entries and ambiguous-IP entries use the serial index.
func (db *SwitchDB) GetSwitchBySerial(ctx context.Context, fabricName, serialNumber string) (*SwitchEntry, bool) {
	return db.lookup(ctx, fabricName, func(fabricMap map[string]*SwitchEntry) (*SwitchEntry, bool) {
		return db.findBySerialLocked(fabricName, fabricMap, serialNumber)
	})
}

func (db *SwitchDB) findBySerialLocked(fabricName string, fabricMap map[string]*SwitchEntry, serialNumber string) (*SwitchEntry, bool) {
	for _, entry := range fabricMap {
		if entry.SerialNumber == serialNumber {
			return entry, true
		}
	}
	entry, ok := db.collidingBySerial[fabricName][serialNumber]
	return entry, ok
}

// ResolveVXLANSerial is for callers that have verified a standalone VXLAN
// fabric. Its inventory can omit serialNumber and return the serial as
// switchId. Other consumers keep using the existing serial-only lookups.
func (db *SwitchDB) ResolveVXLANSerial(ctx context.Context, fabricName, selector string, byIP bool) (string, bool) {
	if selector == "" {
		return "", false
	}
	entry, found := db.lookup(ctx, fabricName, func(fabricMap map[string]*SwitchEntry) (*SwitchEntry, bool) {
		withoutSerial := db.switchesWithoutSerial[fabricName]
		if byIP {
			entry, ok := fabricMap[selector]
			if !ok || entry.SerialNumber != "" {
				return entry, ok
			}
			// The legacy IP index treats blank serials as equal. Check their
			// switch IDs before using an IP to resolve a VXLAN attachment.
			for _, candidate := range withoutSerial {
				if (candidate.IPAddress == selector || candidate.FabricManagementIp == selector) && candidate.SwitchID != entry.SwitchID {
					return nil, false
				}
			}
			return entry, true
		}
		if entry, ok := db.findBySerialLocked(fabricName, fabricMap, selector); ok {
			return entry, true
		}
		for _, candidate := range withoutSerial {
			if candidate.SwitchID == selector {
				return candidate, true
			}
		}
		return nil, false
	})
	if !found {
		return "", false
	}
	if entry.SerialNumber != "" {
		return entry.SerialNumber, true
	}
	return entry.SwitchID, entry.SwitchID != ""
}

// lookup searches a fabric's switch map using the provided match function.
// If the fabric is not yet loaded, it acquires a write lock, loads the data,
// and searches under the same lock scope — eliminating any race window where
// a concurrent ClearFabric could invalidate the just-loaded data.
func (db *SwitchDB) lookup(ctx context.Context, fabricName string, match func(map[string]*SwitchEntry) (*SwitchEntry, bool)) (*SwitchEntry, bool) {
	// Fast path: read lock — covers the common case where fabric is already loaded
	db.mu.RLock()
	if fabricMap, ok := db.byIP[fabricName]; ok {
		entry, found := match(fabricMap)
		db.mu.RUnlock()
		return entry, found
	}
	db.mu.RUnlock()

	// Slow path: write lock — load and search atomically
	db.mu.Lock()
	defer db.mu.Unlock()

	// Double-check: another goroutine may have loaded while we waited for the write lock
	if fabricMap, ok := db.byIP[fabricName]; ok {
		return match(fabricMap)
	}

	// Load the fabric inventory (still under write lock)
	if err := db.loadFabricLocked(ctx, fabricName); err != nil {
		tflog.Warn(ctx, "SwitchDB: failed to load fabric", map[string]interface{}{
			"fabric": fabricName,
			"error":  err.Error(),
		})
		return nil, false
	}

	// Search the just-loaded data (still under write lock — no race gap)
	if fabricMap, ok := db.byIP[fabricName]; ok {
		return match(fabricMap)
	}
	return nil, false
}

// ClearFabric removes cached switch data for a fabric, forcing a reload on next access.
// Call this after inventory mutations (switch add, remove, or update).
func (db *SwitchDB) ClearFabric(fabricName string) {
	db.mu.Lock()
	defer db.mu.Unlock()
	delete(db.byIP, fabricName)
	delete(db.collidingBySerial, fabricName)
	delete(db.switchesWithoutSerial, fabricName)
	// Global inventory includes fabric membership, so any per-fabric mutation
	// can make that cache stale as well.
	db.globalBySerial = make(map[string]*SwitchEntry)
	db.globalByIP = make(map[string]*SwitchEntry)
	db.globalLoaded = false
}

// loadGlobalInventoryLocked fetches GET /manage/inventory/switches and builds
// serial and IP indexes. MUST be called with db.mu held in write mode.
func (db *SwitchDB) loadGlobalInventoryLocked(ctx context.Context) error {
	if db.client == nil {
		return fmt.Errorf("SwitchDB: no API client configured")
	}

	const url = "/manage/inventory/switches"
	tflog.Debug(ctx, "SwitchDB: loading global switch inventory", map[string]interface{}{
		"url": url,
	})
	jsonData, err := db.client.GetRawJson(url)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	var resp switchInventoryResponse
	if err := json.Unmarshal(jsonData, &resp); err != nil {
		return fmt.Errorf("decode global switch inventory response: %w", err)
	}

	bySerial := make(map[string]*SwitchEntry, len(resp.Switches))
	byIP := make(map[string]*SwitchEntry, len(resp.Switches)*2)
	for _, sw := range resp.Switches {
		var switchID string
		if len(sw.SwitchID) != 0 {
			_ = json.Unmarshal(sw.SwitchID, &switchID)
		}
		entry := &SwitchEntry{
			SerialNumber:       sw.SerialNumber,
			SwitchID:           switchID,
			IPAddress:          sw.IPAddress,
			FabricManagementIp: sw.FabricManagementIp,
			FabricName:         sw.FabricName,
			Hostname:           sw.Hostname,
			SwitchRole:         sw.SwitchRole,
			Model:              sw.Model,
		}
		if sw.SerialNumber != "" {
			bySerial[sw.SerialNumber] = entry
		}
		if sw.FabricManagementIp != "" {
			byIP[sw.FabricManagementIp] = entry
		}
		if sw.IPAddress != "" && sw.IPAddress != sw.FabricManagementIp {
			byIP[sw.IPAddress] = entry
		}
	}

	db.globalBySerial = bySerial
	db.globalByIP = byIP
	db.globalLoaded = true
	tflog.Debug(ctx, "SwitchDB: loaded global switch inventory", map[string]interface{}{
		"switches": len(bySerial),
	})
	return nil
}

// IsFabricLoaded returns true if the fabric's switch data has been loaded.
func (db *SwitchDB) IsFabricLoaded(fabricName string) bool {
	db.mu.RLock()
	defer db.mu.RUnlock()
	_, ok := db.byIP[fabricName]
	return ok
}

// loadFabricLocked fetches the fabric's switch inventory and populates the cache.
// MUST be called with db.mu held in write mode — does not acquire any lock itself.
func (db *SwitchDB) loadFabricLocked(ctx context.Context, fabricName string) error {
	if db.client == nil {
		return fmt.Errorf("SwitchDB: no API client configured")
	}

	tflog.Debug(ctx, "SwitchDB: loading fabric inventory", map[string]interface{}{
		"fabric": fabricName,
	})

	jsonData, err := db.fetchSwitches(ctx, fabricName)
	if err != nil {
		return fmt.Errorf("SwitchDB: failed to fetch switches for fabric %s: %w", fabricName, err)
	}

	var resp switchInventoryResponse
	if err := json.Unmarshal(jsonData, &resp); err != nil {
		return fmt.Errorf("SwitchDB: failed to parse switches response for fabric %s: %w", fabricName, err)
	}

	fabricMap := make(map[string]*SwitchEntry, len(resp.Switches)*2)
	// SwitchDB is shared by config-deploy, interfaces, VRFs, and future manage
	// resources. Keep an ambiguous IP unavailable to every caller rather than
	// relying on inventory order and silently choosing the last matching row.
	ambiguousIPs := make(map[string]struct{})
	colliding := make(map[string]*SwitchEntry)
	indexIP := func(ipAddress string, entry *SwitchEntry) {
		if ipAddress == "" {
			return
		}
		if _, ambiguous := ambiguousIPs[ipAddress]; ambiguous {
			colliding[entry.SerialNumber] = entry
			return
		}
		if existing, found := fabricMap[ipAddress]; found && existing.SerialNumber != entry.SerialNumber {
			delete(fabricMap, ipAddress)
			ambiguousIPs[ipAddress] = struct{}{}
			colliding[existing.SerialNumber] = existing
			colliding[entry.SerialNumber] = entry
			tflog.Warn(ctx, "SwitchDB: duplicate switch IP omitted from lookup", map[string]interface{}{
				"fabric": fabricName,
				"ip":     ipAddress,
			})
			return
		}
		fabricMap[ipAddress] = entry
	}
	var withoutSerial []*SwitchEntry
	for _, sw := range resp.Switches {
		var switchID string
		// Legacy inventory consumers never needed switchId. Decode the
		// optional fallback independently so it cannot invalidate a serial row.
		if len(sw.SwitchID) != 0 {
			_ = json.Unmarshal(sw.SwitchID, &switchID)
		}
		entry := &SwitchEntry{
			SerialNumber:       sw.SerialNumber,
			SwitchID:           switchID,
			IPAddress:          sw.IPAddress,
			FabricManagementIp: sw.FabricManagementIp,
			Hostname:           sw.Hostname,
			SwitchRole:         sw.SwitchRole,
			Model:              sw.Model,
		}
		if entry.SerialNumber == "" {
			withoutSerial = append(withoutSerial, entry)
		}

		// Index under both IP addresses so lookups work regardless of
		// which address the user specifies. Both point to the same entry.
		indexIP(sw.FabricManagementIp, entry)
		if sw.IPAddress != "" && sw.IPAddress != sw.FabricManagementIp {
			indexIP(sw.IPAddress, entry)
		}
	}

	db.byIP[fabricName] = fabricMap
	db.collidingBySerial[fabricName] = colliding
	db.switchesWithoutSerial[fabricName] = withoutSerial

	tflog.Debug(ctx, "SwitchDB: loaded fabric inventory", map[string]interface{}{
		"fabric":         fabricName,
		"unique_ip_keys": len(fabricMap),
		"collisions":     len(colliding),
	})

	return nil
}

// fetchSwitches calls the inventory API to get all switches for a fabric.
// Uses CRUD lock scoping to participate in the provider's lock hierarchy.
func (db *SwitchDB) fetchSwitches(ctx context.Context, fabricName string) ([]byte, error) {
	invAPI := api.NewInventoryAPI(db.client, ndapi.DefaultFabric)
	// SwitchDB keeps raw fabric names as cache keys, but InventoryAPI formats its
	// path directly. Escape here so every consumer of the shared cache sends the
	// fabric as one URL segment without changing other InventoryAPI call sites.
	invAPI.FabricName = url.PathEscape(fabricName)
	invAPI.SetOperation(api.OpGetAllSwitches)

	// SwitchDB is shared by multiple manage resources. Forward the caller's
	// context through the existing common API path so a cache-miss read observes
	// Terraform cancellation, while keeping inventory response bodies out of logs.
	opts := ndapi.APIOptions{DisablePayloadLog: true, Context: ctx}
	respData, err := invAPI.Get(opts.Mods(nil)...)
	if err != nil {
		return nil, fmt.Errorf("inventory API error: %w", err)
	}

	return respData, nil
}
