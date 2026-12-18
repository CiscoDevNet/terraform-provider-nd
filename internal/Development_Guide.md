# Terraform Provider ND Development Guide

## Code Structure Overview

This Terraform provider manages Cisco Nexus Dashboard resources using a modular architecture that supports multiple ND services while avoiding cyclic imports.

### Project Structure

```
terraform-provider-nd/
├── main.go                    # Provider entry point
├── go.mod                     # Go module definition
├── docs/                      # Documentation
└── internal/                  # Internal packages
    ├── registry/              # Shared interfaces and registration
    │   └── registry.go        # ClientProvider interface, resource registry
    ├── provider/              # Core provider logic
    │   ├── provider.go        # Main provider implementation
    │   └── client.go          # NDClient with shared API client
    └── manage/                # Manage module
        ├── manage.go          # Module client implementation
        ├── register.go        # Resource/datasource registry access
        ├── api/               # Manage API
        │   ├── api.go         # API client wrapper
        │   └── fabric_api.go  # Fabric-specific API
        └── resource_*/        # Individual resources
            ├── init.go        # Auto-registration
            └── *.go           # Resource implementation
```

### Key Architectural Patterns

#### 1. **Registry Pattern**
- Resources self-register via `init()` functions
- No direct imports between modules
- Clean separation of concerns

#### 2. **Shared API Client**
- Single `*nd.Client` instance shared across all modules
- Connection pooling and rate limiting work correctly
- Efficient resource usage

#### 3. **Eager Initialization**
- All modules created during provider configuration
- Early error detection
- Simple, predictable code path

#### 4. **Interface-Based Communication**
- `registry.ClientProvider` interface breaks cyclic dependencies
- Resources access modules through interfaces, not concrete types

### How It Works

1. **Provider Startup**: Creates shared API client and all modules
2. **Resource Registration**: Resources auto-register via `init()` functions
3. **Resource Access**: Resources get module clients through `ClientProvider` interface
4. **API Calls**: All modules use the same shared API client

### Benefits

- ✅ **No Cyclic Imports**: Registry pattern prevents import cycles
- ✅ **Shared Resources**: Single API client for efficiency
- ✅ **Modular Design**: Easy to add new modules
- ✅ **Clean Architecture**: Clear separation of concerns

---

# Adding a New Module to Terraform Provider ND

This guide explains how to add a new submodule (like `onemanage`, `insights`, etc.) to the Terraform Provider using the registry pattern with shared API client.

## Architecture Overview

The provider uses a **registry pattern with shared API client**:

1. **Registry Pattern**: Resources self-register via `init()` functions
2. **Shared API Client**: All modules share the same `*nd.Client` instance
3. **Eager Initialization**: Modules are created during provider configuration
4. **No Cyclic Imports**: Clean separation of concerns via the `registry` package

### Component Structure

```
internal/
├── registry/           # Shared interfaces (no domain imports)
│   └── registry.go     # ClientProvider interface, registration functions
├── provider/           # Provider configuration
│   ├── provider.go     # Main provider logic
│   └── client.go       # NDClient with shared API client
├── manage/             # Example module
│   ├── manage.go       # Module client
│   ├── register.go     # Returns registered resources
│   ├── api/            # Manage API
│   │   ├── api.go     # API client wrapper
│   │   └── fabric_api.go # Fabric-specific API
│   └── resource_*/     # Individual resources
│       ├── init.go     # Auto-registration
│       └── *.go        # Resource implementation
└── onemanage/          # Your new module (to be created)
```

## Step-by-Step Guide

### Step 1: Create Module Package Structure

Create the following directory structure:

```
internal/onemanage/
├── manage.go           # Module client and initialization
├── register.go         # Resource/datasource retrieval
└── resource_*/         # Your resources
    ├── init.go
    └── *.go
```

### Step 2: Implement Module Client (`onemanage/manage.go`)

```go
package onemanage

import (
	nd "github.com/netascode/go-nd"
)

const ModuleKey = "onemanage"

type OneManageClient struct {
	ApiClient *nd.Client
}

var onemanageInstance *OneManageClient

// NewClient creates the onemanage module with the shared API client
func NewClient(client *nd.Client) *OneManageClient {
	if onemanageInstance == nil {
		onemanageInstance = &OneManageClient{
			ApiClient: client,
		}
	}
	return onemanageInstance
}
```

**Key Points:**
- Module key should be unique across all modules
- Client receives the shared `*nd.Client` instance
- Singleton pattern prevents multiple instances
- No error handling needed (client already created by provider)

### Step 3: Create Registry Integration (`onemanage/register.go`)

```go
package onemanage

import (
	"terraform-provider-nd/internal/registry"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// GetResources returns all resources for the onemanage module.
// Resources auto-register via init() in their packages.
func GetResources() []func() resource.Resource {
	return registry.GetResources(ModuleKey)
}

// GetDataSources returns all data sources for the onemanage module.
// Data sources auto-register via init() in their packages.
func GetDataSources() []func() datasource.DataSource {
	return registry.GetDataSources(ModuleKey)
}
```

### Step 4: Create a Resource with Auto-Registration

Example: `onemanage/resource_example/init.go`

```go
package resource_example

import (
	"terraform-provider-nd/internal/registry"
)

const ModuleKey = "onemanage"

func init() {
	registry.RegisterResource(ModuleKey, NewExampleResource)
}
```

Example: `onemanage/resource_example/example.go`

```go
package resource_example

import (
	"context"
	"fmt"

	"terraform-provider-nd/internal/onemanage"
	"terraform-provider-nd/internal/registry"

	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var (
	_ resource.Resource              = &exampleResource{}
	_ resource.ResourceWithConfigure = &exampleResource{}
)

type exampleResource struct {
	client *onemanage.OneManageClient
}

func NewExampleResource() resource.Resource {
	return &exampleResource{}
}

func (r *exampleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(registry.ClientProvider)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected registry.ClientProvider, got: %T.", req.ProviderData),
		)
		return
	}

	module := client.GetModule(ModuleKey)
	if module == nil {
		resp.Diagnostics.AddError(
			"OneManage Module Not Found",
			"The onemanage module was not registered with the provider.",
		)
		return
	}

	r.client = module.(*onemanage.OneManageClient)
}

// Implement Metadata, Schema, Create, Read, Update, Delete methods...
```

### Step 5: Register Module in Provider (`provider/provider.go`)

Add your module to the module registration in `Configure()`:

```go
// Register module-specific clients (eager initialization)
// Each team adds one line here for their module
ndClient.NDModules[manage.ModuleKey] = manage.NewManage(&client)
ndClient.NDModules[onemanage.ModuleKey] = onemanage.NewClient(&client)
```

### Step 6: Register Resources/DataSources in Provider

In `provider.go`, add your module's resources and data sources:

```go
// DataSources
func (p *NexusDashboardProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	dataSources := []func() datasource.DataSource{}
	dataSources = append(dataSources, manage.GetDataSources()...)
	dataSources = append(dataSources, onemanage.GetDataSources()...)  // Add this line
	return dataSources
}

// Resources
func (p *NexusDashboardProvider) Resources(_ context.Context) []func() resource.Resource {
	resources := []func() resource.Resource{}
	resources = append(resources, manage.GetResources()...)
	resources = append(resources, onemanage.GetResources()...)  // Add this line
	return resources
}
```

### Step 7: Generate the Side-Effect Import

Resource registration imports are generated. Add the resource to the generator
definitions and run `go generate`; do not hand-edit `provider.go`. Generation
creates a small file under `internal/provider/` that imports the resource
package for its `init()` side effect:

```go
package provider

import _ "terraform-provider-nd/internal/onemanage/resource_example"
```

## Important Concepts

### 1. Shared API Client

All modules receive the **same** `*nd.Client` instance:

```go
// Provider creates one client
client, err := nd.NewClient(url, basePath, username, password, ...)

// All modules receive the same client
ndClient.NDModules[manage.ModuleKey] = manage.NewManage(&client)
ndClient.NDModules[onemanage.ModuleKey] = onemanage.NewClient(&client)
```

**Benefits:**
- Connection pooling works correctly
- Rate limiting is shared across modules
- Authentication state is shared
- More efficient resource usage

### 2. Registry Pattern

A **registry** stores resource factories:

```go
// Resource factory function
type ResourceFactory = func() resource.Resource

// Example factory
func NewExampleResource() resource.Resource {
	return &exampleResource{}  // Creates new instance
}

// Auto-registration
func init() {
	registry.RegisterResource("onemanage", NewExampleResource)
}
```

The factory function is **stored** in the registry and **called** when needed.

### 3. Eager Initialization

Modules are created **during provider configuration**:

```go
// Provider.Configure() creates all modules upfront
ndClient.NDModules[manage.ModuleKey] = manage.NewManage(&client)
ndClient.NDModules[onemanage.ModuleKey] = onemanage.NewClient(&client)
```

**Benefits:**
- Simple code path
- Early error detection
- All modules available immediately
- Predictable startup time

### 4. Avoiding Cyclic Imports

**❌ DON'T:**
```go
// In onemanage/manage.go
import "terraform-provider-nd/internal/provider"  // Creates cycle!

type OneManageClient struct {
	ProviderClient *provider.NDClient  // Bad!
}
```

**✅ DO:**
```go
// In resource file
import "terraform-provider-nd/internal/registry"

// Use interface, not concrete type
client, ok := req.ProviderData.(registry.ClientProvider)
```

## Checklist

- [ ] Created `internal/onemanage/manage.go` with `NewClient(*nd.Client)`
- [ ] Created `internal/onemanage/register.go`
- [ ] Created resource packages with `init.go`
- [ ] Implemented resources using `registry.ClientProvider`
- [ ] Added module to `provider.go` Configure method
- [ ] Added module to `DataSources()` and `Resources()` functions
- [ ] Generated and inspected the side-effect import under `internal/provider/`
- [ ] Tested that resources work correctly
- [ ] Verified shared client is used by all modules


Run Terraform and check that all modules log the **same pointer address**.

## Common Pitfalls

1. **Forgetting `init.go`**: Resources won't auto-register
2. **Wrong ModuleKey**: Must match between resource and module
3. **Missing generated side-effect import**: Resource `init()` never runs
4. **Importing provider package**: Creates cyclic import
5. **Creating separate clients**: Defeats shared client benefits

## Example: Complete Module

See `internal/manage/` for a complete working example of this pattern.

---

# Concurrency: Hierarchical Locking

The provider uses a **three-level hierarchical locking** system implemented in `internal/common/ndapi/` to ensure safe concurrent API calls and coordinated deploy operations. All locks are acquired top-down and released bottom-up (LIFO) to prevent deadlocks.

## Lock Hierarchy

```
Global RWMutex        (single, always exists)               ← sync.RWMutex
  └─ Fabric RWMutex   (one per fabric, lazily created)      ← sync.RWMutex
       └─ Resource Mutex (one per fabric:resource, lazily)   ← sync.Mutex
```

All three levels live as package-level variables in `locks.go`:

```go
var (
    globalMu   sync.RWMutex                     // single, always exists
    fabricMu   = make(map[string]*sync.RWMutex) // lazy per fabric
    resourceMu = make(map[string]*sync.Mutex)   // lazy per fabric:resource
    muInit     sync.Mutex                       // protects map creation
)
```

### Level 1 — Global RWMutex

A single provider-wide lock. CRUD and fabric-scoped deploy operations acquire
it as a **read lock**. Provider-wide deployment coordination uses `LockGlobal`
to acquire it as a **write lock**.

### Level 2 — Per-Fabric RWMutex

One per fabric, keyed by fabric name. When no fabric is specified the constant `DefaultFabric = "global"` is used. CRUD operations acquire it as a **read lock** (multiple CRUD ops on the same fabric run in parallel). Deploy operations acquire it as a **write lock** (blocks all CRUD on that fabric, waits for in-flight CRUD to finish).

### Level 3 — Per-Resource Mutex

One per (fabric, resource) pair — e.g. `"global:fabric"`, `"global:inventory_switch"`. Serialises all API calls for the same resource type within a fabric. Different resource types on the same fabric run in parallel.

## Lock Modes

| Mode | Global | Fabric | Resource | Used by |
|---|---|---|---|---|
| **`LockCRUD`** | `RLock` | `RLock` | `Lock` | `Get`, `Post`, `Put`, `Delete` on a specific resource |
| **`LockDeploy`** | `RLock` | **`WLock`** | — | Resource-scoped deployment for one fabric |
| **`LockGlobal`** | **`WLock`** | — | — | Provider-wide config-save and deployment coordination |

## The `Acquire` / `LockGuard` API

All locking is done through a single function — `ndapi.Acquire(fabric, resource, mode)` — which returns a `*LockGuard`. The guard is released via `defer guard.Release()`.

```go
guard := ndapi.Acquire(fabricScope, resourceName, ndapi.LockCRUD)
defer guard.Release()
```

- Locks are acquired top-down (global → fabric → resource).
- `Release()` unlocks in LIFO order (resource → fabric → global).
- Mutexes are **lazily created** on first access — no upfront registration in `provider.go` is needed.
- Detailed acquire/release logging is built in (`[NDAPI] Acquiring locks: CRUD global:inventory_switch`).

## How CRUD Methods Use Locking

The standard HTTP methods in `NexusDashboardAPICommon` (`Get`, `Post`, `Put`, `Delete`) **automatically** acquire `LockCRUD` using the API instance's `FabricScope()` and `RscName()`. Callers never need to lock manually:

```go
// From ndapi.go — Post acquires locks automatically
func (c NexusDashboardAPICommon) Post(payload []byte, opts *APIOptions) (gjson.Result, error) {
    guard := Acquire(c.FabricScope(), c.NexusDashboardAPI.RscName(), LockCRUD)
    defer guard.Release()

    url := c.NexusDashboardAPI.PostUrl()
    // Panic guard: deploy URLs must use DeployPost, not Post
    path, _, _ := strings.Cut(url, "?")
    if strings.HasSuffix(path, "/deploy") {
        panic("Deploy URL detected in Post call. Use DeployPost method for deployments")
    }
    // ... HTTP call ...
}
```

`DeployPost` is the exception — it acquires **no locks** because the caller
already holds the appropriate `LockDeploy` or `LockGlobal` guard.

## Adding a New Resource — Step by Step

### Step 1: Define a Resource Name Constant

Define a resource name constant **in your own API file** (not in `common/ndapi/`). The common `ndapi` package must stay resource-agnostic — resource developers should never need to edit it.

```go
// manage/api/my_new_resource_api.go
const RscNameMyNewResource = "my_new_resource"
```

Existing examples:
- `manage/api/inventory_api.go` → `const RscNameInventorySwitch = "inventory_switch"`
- `manage/api/fabric_api.go` → `const RscNameFabric = "fabric"`
- `manage/api/config_api.go` → `const RscNameConfig = "config"`
- `infra/api/multi_cluster_connectivity_api.go` → `const RscNameMultiClusterConnectivity = "multi_cluster_connectivity"`

No registration call or edit to `locks.go` is needed — the mutex is lazily created on first `Acquire`.

### Step 2: Create the API Struct

Embed `ndapi.NexusDashboardAPICommon` and implement the `NexusDashboardAPI` interface.

**Interface contract** (from `ndapi.go`):
```go
type NexusDashboardAPI interface {
    GetUrl() string
    PostUrl() string
    PutUrl() string
    DeleteUrl() string
    GetQueryParams() []string
    RscName() string
}
```

**Real example — `InventoryAPI`** (from `manage/api/inventory_api.go`):
```go
package api

import (
    "fmt"
    "terraform-provider-nd/internal/common/ndapi"
    nd "github.com/netascode/go-nd"
)

const RscNameInventorySwitch = "inventory_switch"

type InventoryAPI struct {
    ndapi.NexusDashboardAPICommon           // embeds Client, Fabric, and all HTTP methods
    FabricName   string
    SerialNumber string
    Operation    InventoryOperation          // enum for URL dispatch
}

func NewInventoryAPI(client *nd.Client, fabric string) *InventoryAPI {
    papi := new(InventoryAPI)
    papi.Client = client
    papi.Fabric = fabric
    papi.NexusDashboardAPI = papi            // self-reference for interface dispatch
    return papi
}

func (c *InventoryAPI) RscName() string      { return RscNameInventorySwitch }
func (c *InventoryAPI) GetQueryParams() []string { return nil }

// PostUrl dispatches to the correct endpoint based on the current operation:
func (c *InventoryAPI) PostUrl() string {
    switch c.Operation {
    case OpAddSwitches:
        return fmt.Sprintf("/manage/fabrics/%s/switches", c.FabricName)
    case OpShallowDiscovery:
        return fmt.Sprintf("/manage/fabrics/%s/actions/shallowDiscovery", c.FabricName)
    case OpBootstrap:
        return fmt.Sprintf("/manage/fabrics/%s/inventory/poap", c.FabricName)
    // ... other operations
    }
}
```

**Key constructor points:**
- Takes `(client *nd.Client, fabric string)` — `Fabric` is used by `FabricScope()` for lock scoping.
- Before common CRUD dispatch, `NexusDashboardAPI` must reference the concrete
  API value that owns the selected endpoint. Constructors normally bind this
  self-reference. An immutable endpoint selector binds it on the returned copy.
- No `mutex` field or `GetLock()` method — locking is handled internally by `Acquire`.

### Step 3: The `SetOperation` Pattern

When a single API struct handles multiple endpoints, use an operation enum + setter:

```go
type InventoryOperation int

const (
    OpGetSwitch InventoryOperation = iota
    OpGetAllSwitches
    OpAddSwitches
    OpRemoveSwitches
    OpShallowDiscovery
    OpBootstrap
    // ...
)

func (c *InventoryAPI) SetOperation(op InventoryOperation) *InventoryAPI {
    c.Operation = op
    return c
}
```

Usage in resource code:
```go
invAPI := api.NewInventoryAPI(r.manageClient.ApiClient, ndapi.DefaultFabric)
invAPI.FabricName = fabricName

// Discover
invAPI.SetOperation(api.OpShallowDiscovery)
opts := &ndapi.APIOptions{DisablePayloadLog: true}
resp, err := invAPI.Post(discoveryPayload, opts)

// Add switches
invAPI.SetOperation(api.OpAddSwitches)
resp, err = invAPI.Post(addPayload, nil)

// Remove switches
invAPI.SetOperation(api.OpRemoveSwitches)
resp, err = invAPI.Post(removePayload, nil)
```

Each `Post()` call automatically acquires `LockCRUD` for `inventory_switch` — no manual locking needed.

For an API with dynamic path segments, an immutable endpoint selector is also
valid. Each selector returns a copied API value bound to one concrete endpoint
and sets the self-reference on that copy before common CRUD dispatch. Use one
selection pattern consistently; do not create separate API structs for each
operation.

### Step 4: Use in Resource CRUD Methods

Locking is **automatic** — just create the API instance and call methods:

```go
func (r *myResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
    myApi := api.NewMyResourceAPI(r.manageClient.ApiClient, ndapi.DefaultFabric)
    // Post() automatically acquires Global.RLock → Fabric.RLock → Resource.Lock
    result, err := myApi.Post(payload, nil)
    // ...
}
```

You do **not** need to manually call `Acquire` in resource CRUD methods — the API `Get`/`Post`/`Put`/`Delete` methods handle this.

### Step 5: Suppress Payload Logging for Sensitive Data

`Post()` and `Put()` accept `APIOptions`:

```go
// Credentials payload — suppress logging
opts := &ndapi.APIOptions{DisablePayloadLog: true}
resp, err := invAPI.Post(credentialPayload, opts)
```

Use this whenever the payload contains passwords or other sensitive data.

## Deploy Operations — Critical Section

**Deploy operations require special handling.** Resource-scoped deploys acquire
`LockDeploy` for one fabric. Provider-wide config-save and deployment
coordination uses `LockGlobal`. Both prevent conflicting CRUD while the
deployment operation is active.

### Why This Matters

Without the fabric write lock:
- A Create could POST new config while a deploy is in progress, causing the deploy to operate on stale or inconsistent state.
- A Delete could remove config that the deploy expects to exist.
- Race conditions between CRUD and deploy lead to non-deterministic failures on the NDFC appliance.

### Reference Implementation

From `internal/manage/deployment/deployment.go`:

```go
func ConfigSaveAndDeployWithOpts(ctx context.Context, client *nd.Client,
    fabricName string, recalculate bool, deploy bool, opts *DeployOptions,
    dg *diag.Diagnostics) *DeployResult {
    // Current config-save/deploy spans resources with different lock scopes.
    guard := ndapi.Acquire("", "", ndapi.LockGlobal)
    result := &DeployResult{}
    var deployErr error

    if recalculate {
        if _, err := doConfigSave(ctx, client, fabricName, opts); err != nil {
            guard.Release()
            dg.AddError("Error Saving Config", err.Error())
            return result
        }
    }
    if deploy {
        _, deployErr = doDeploy(ctx, client, fabricName, opts)
    }

    // Deployment-history lookup takes the common CRUD lock.
    guard.Release()
    if deployErr != nil {
        history := fetchDeploymentFailures(client, fabricName, 5)
        // ... add the combined diagnostic
    }
    return result
}
```

Inside `doConfigSave` and `doDeploy`:
```go
func doConfigSave(ctx context.Context, client *nd.Client, fabricName string, opts *DeployOptions) (string, error) {
    configAPI := api.NewConfigAPI(client, ndapi.DefaultFabric)
    configAPI.FabricName = fabricName
    configAPI.SetOperation(api.OpConfigSave)
    resp, err := configAPI.DeployPost(nil, nil) // DeployPost — no CRUD locks
    // ...
}
```

### Rules for Deploy

1. **Acquire the appropriate deploy or global guard before calling `DeployPost()`** — `DeployPost()` intentionally acquires no locks; the caller controls the scope via `Acquire`.
2. **Release the guard on every exit path.** Use `defer` when all remaining work belongs inside the guard. Release explicitly before any follow-up call that acquires a common CRUD lock, and release on earlier returns.
3. **Never call `Post()` for deploy URLs** — `Post()` has a **panic guard** that detects deploy URLs and crashes immediately. Always use `DeployPost()` instead.
4. **Use caller-locked methods while a deploy guard is held.** Submit with
   `DeployPost()`. To observe deployment under a fabric guard, use
   `GetWithDeployLock` or `PostWithDeployLock` with that active guard. Ordinary
   CRUD methods acquire `LockCRUD` and would deadlock under the deploy guard.

### Deadlock Prevention

The key invariant: **never acquire `LockCRUD` while holding an overlapping
`LockDeploy` or `LockGlobal` guard**. This is why deployment paths use
`DeployPost()` instead of `Post()`.

## Custom API Methods

If your resource needs a custom API method beyond `Get`/`Post`/`Put`/`Delete`, use `Acquire` directly.

**Real example — `PostDelete` for multi-cluster connectivity** (from `infra/api/multi_cluster_connectivity_api.go`):

```go
func (c *ClusterAPI) PostDelete(payload []byte) (nd.Res, error) {
    guard := ndapi.Acquire(c.FabricScope(), c.RscName(), ndapi.LockCRUD)
    defer guard.Release()

    res, err := c.Client.Post(
        fmt.Sprintf(UrlClusterRemoveByName, c.ClusterName), string(payload),
    )
    return res, err
}
```

This uses a POST to a `/remove` endpoint for deletion — the standard `Delete()` method doesn't fit, so manual `Acquire` is required.

## FSM and Long-Running Operations

The `InventoryFSM` (in `inventory_fsm.go`) drives multi-step workflows like discovery → add → wait → credentials → roles → config-save → deploy. Each step calls the API methods which acquire and release locks independently per call.

Inventory steps release their request locks before waiting or polling.

The FSM handles deploy via `ConfigSaveAndDeploy`, which acquires `LockGlobal`
only for the config-save and deploy steps.

VRF and Network attachment deployment reuse
`internal/manage/deployment/attachment_convergence.go`. The shared runner owns
the fixed polling, deadline, retry, and submission-outcome workflow. It also
holds a context-cancellable per-fabric workflow reservation from admission
through convergence. Separate VRF and Network workflows on the same fabric
take turns. Different fabrics can converge concurrently. Waiting for the
reservation occurs before group deadlines start. Each adapter owns its exact
attachment query and deployment payloads.

The VRF workflow acquires the per-fabric `LockDeploy` after reserving the
workflow. It holds the guard during preview, deployment, attachment polling,
and the final switch sync check. Cleanup releases the guard after attachment
convergence. The workflow's own status requests use the active guard, and
other CRUD requests for that fabric wait until it is released. The workflow
serializes its HTTP observations and preview/deploy pairs while disjoint
groups schedule their polling and retries independently.

## Source Files

| File | Contents |
|---|---|
| `internal/common/ndapi/locks.go` | Lock hierarchy (`globalMu`, `fabricMu`, `resourceMu`), `LockMode`, `LockGuard`, `Acquire()`, `DefaultFabric` |
| `internal/common/ndapi/ndapi.go` | `NexusDashboardAPI` interface, `NexusDashboardAPICommon` with `Get`/`Post`/`Put`/`Delete`/`DeployPost`, `FabricScope()` |
| `internal/manage/deployment/deployment.go` | Reference config-save and deploy implementation using `Acquire("", "", LockGlobal)` |
| `internal/manage/deployment/attachment_convergence.go` | Shared attachment convergence runner, workflow reservation, and VRF deployment guard scope |
| `internal/manage/api/inventory_api.go` | Real example: `InventoryAPI` with `SetOperation` pattern |
| `internal/manage/api/config_api.go` | `ConfigAPI` used by deploy (`DeployPost`) |
| `internal/manage/api/fabric_api.go` | `FabricAPI` — simple single-endpoint example |
| `internal/infra/api/multi_cluster_connectivity_api.go` | `ClusterAPI` with custom `PostDelete` using manual `Acquire` |

## Checklist for New Resources

- [ ] Defined resource name constant in your own API file (never in `common/ndapi/`)
- [ ] API struct embeds `ndapi.NexusDashboardAPICommon`
- [ ] Constructor takes `(client *nd.Client, fabric string)` and sets `papi.Fabric = fabric`
- [ ] `NexusDashboardAPI` is bound to the concrete endpoint value before common CRUD dispatch
- [ ] `RscName()` returns the resource name constant
- [ ] All interface methods implemented: `GetUrl`, `PostUrl`, `PutUrl`, `DeleteUrl`, `GetQueryParams`
- [ ] Multi-endpoint API consistently uses `SetOperation` or immutable endpoint selectors (not multiple API structs)
- [ ] Sensitive payloads use `APIOptions{DisablePayloadLog: true}`
- [ ] Any custom mutating methods use `ndapi.Acquire(..., ndapi.LockCRUD)`
- [ ] Deploy operations use `ndapi.Acquire(..., ndapi.LockDeploy)` + `DeployPost()`
- [ ] No `Post()`/`Put()`/`Delete()` calls inside a `LockDeploy` scope (deadlock risk)
- [ ] If concurrent same-fabric instances are supported, acceptance coverage verifies no deadlocks or races

---

# Fabric CRUD Handler Pattern (Strategy Registry)

The provider supports multiple fabric types (`vxlan`, `vxlanIbgp`, `vxlanEbgp`, etc.) that share a common CRUD flow. The **Fabric Handler** pattern allows any fabric type to selectively override Create, Read, Update, or Delete without modifying the shared CRUD code or other fabric types.

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│  Fabric Resource (e.g. resource_fabric_vxlan_ebgp)      │
│    calls RscCreateFabric / RscGetFabric / etc.          │
└──────────────────────┬──────────────────────────────────┘
                       │
                       ▼
┌─────────────────────────────────────────────────────────┐
│  resource_fabric_common/fabric_crud.go                  │
│    RscCreateFabric → fabricHandler(type).Create(...)       │
│    RscGetFabric    → fabricHandler(type).Read(...)         │
│    RscUpdateFabric → fabricHandler(type).Update(...)       │
│    RscDeleteFabric → fabricHandler(type).Delete(...)       │
└──────────────────────┬──────────────────────────────────┘
                       │
            ┌──────────┴──────────┐
            ▼                     ▼
   DefaultFabricHandler    Custom handler (registered)
   (common CRUD flow)      (overrides specific methods)
```

## Key Interfaces and Types

All defined in `resource_fabric_common/fabric_handlers.go` and `resource_fabric_common/fabric_crud.go`.

### FabricModel

Every fabric type model must implement this interface:

```go
type FabricModel interface {
    GetModelData() *NDFCFabricCommonModel
    SetModelData(*NDFCFabricCommonModel) diag.Diagnostics
    GetFabricName() string
    GetFabricType() string   // e.g. "vxlan", "vxlanIbgp", "vxlanEbgp"
}
```

`GetFabricType()` is defined in each fabric's `resource_custom_codec.go` and returns a constant string used for handler dispatch.

### FabricPreMarshal / FabricPostUnmarshal (optional)

These are **data-level hooks** on the model, called within the default CRUD flow:

```go
type FabricPreMarshal interface {
    PreMarshal(ctx context.Context, data *NDFCFabricCommonModel)
}
type FabricPostUnmarshal interface {
    PostUnmarshal(ctx context.Context, data *NDFCFabricCommonModel)
}
```

- **PreMarshal** — adjust model data before POST/PUT (e.g. inject `FabricType` field).
- **PostUnmarshal** — adjust model data after GET unmarshal (e.g. normalize API quirks).

These are independent from the handler pattern and apply regardless of which handler is active.

### FabricHandler

The strategy interface for CRUD operations:

```go
type FabricHandler interface {
    Create(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model FabricModel)
    Read(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model FabricModel)
    Update(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model FabricModel)
    Delete(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model FabricModel)
}
```

### DefaultFabricHandler

Implements `FabricHandler` by delegating to the existing common CRUD logic (`createDefault`, `readDefault`, `updateDefault`, `deleteDefault`):

```go
type DefaultFabricHandler struct{}

func (DefaultFabricHandler) Create(ctx, client, dg, model) { createDefault(ctx, client, dg, model) }
func (DefaultFabricHandler) Read(ctx, client, dg, model)   { readDefault(ctx, client, dg, model) }
func (DefaultFabricHandler) Update(ctx, client, dg, model) { updateDefault(ctx, client, dg, model) }
func (DefaultFabricHandler) Delete(ctx, client, dg, model) { deleteDefault(ctx, client, dg, model) }
```

## How Dispatch Works

The public `Rsc*` functions are thin dispatchers:

```go
func RscCreateFabric(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model FabricModel) {
    fabricHandler(model.GetFabricType()).Create(ctx, client, dg, model)
}
// same for RscGetFabric, RscUpdateFabric, RscDeleteFabric
```

`fabricHandler()` looks up the fabric type in a thread-safe registry. If no custom handler is registered, it returns `DefaultFabricHandler{}`.

## Handler Registry

```go
var (
    handlersMu sync.RWMutex
    handlers   = map[string]FabricHandler{}
)

func RegisterFabricHandler(fabricType string, h FabricHandler) { ... }
func fabricHandler(fabricType string) FabricHandler { ... }
```

The registry exists to **break the import cycle**: custom handlers live in per-fabric packages (e.g. `resource_fabric_vxlan_ebgp`) that already import `resource_fabric_common`. A factory switch inside `resource_fabric_common` would create a circular dependency. The registry lets fabric packages self-register without common code knowing about them.

## Default Behavior (No Custom Handler)

If a fabric type does **not** register a custom handler, all CRUD operations use the default common flow. This is the current behavior for all existing fabric types — no changes needed.

## Creating a Custom Handler

To override CRUD operations for a specific fabric type, create a handler in the fabric-specific package.

### Example: Override only Create for vxlanEbgp

```go
// internal/manage/resource_fabric_vxlan_ebgp/fabric_handler.go
package resource_fabric_vxlan_ebgp

import (
    "context"

    "github.com/hashicorp/terraform-plugin-framework/diag"
    "github.com/netascode/go-nd"
    "terraform-provider-nd/internal/manage/resource_fabric_common"
)

func init() {
    resource_fabric_common.RegisterFabricHandler("vxlanEbgp", vxlanEbgpHandler{})
}

type vxlanEbgpHandler struct {
    resource_fabric_common.DefaultFabricHandler // Read, Update, Delete inherited
}

// Only Create is overridden — Read/Update/Delete use DefaultFabricHandler.
func (h vxlanEbgpHandler) Create(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model resource_fabric_common.FabricModel) {
    // custom pre-create logic here
    h.DefaultFabricHandler.Create(ctx, client, dg, model) // delegate to default
    // custom post-create logic here
}
```

### Example: Fully replace Delete

```go
func (h vxlanEbgpHandler) Delete(ctx context.Context, client *nd.Client, dg *diag.Diagnostics, model resource_fabric_common.FabricModel) {
    // completely custom delete — does NOT call DefaultFabricHandler.Delete
    fabricName := model.GetFabricName()
    // ... custom API calls, cleanup, etc.
}
```

### Key Points

- **Embed `DefaultFabricHandler`** — you only override methods you need. Unoverridden methods automatically use the default common flow (Go struct embedding).
- **Register in `init()`** — the handler self-registers when the package is loaded. Since the provider already imports the fabric package (for resource registration), no additional wiring is needed.
- **One handler per fabric type** — the registry key is the fabric type string returned by `GetFabricType()`.
- **Full flexibility** — an overridden method can call the default (`h.DefaultFabricHandler.Create(...)`) for pre/post wrapping, or skip it entirely for a full replacement.

## Two Levels of Customization

| Level | Mechanism | Scope | When to use |
|---|---|---|---|
| **Data hooks** | `PreMarshal` / `PostUnmarshal` on model | Runs within default CRUD | Inject fields, normalize data |
| **CRUD override** | Custom `FabricHandler` | Replaces or wraps entire operation | Custom API calls, multi-step flows, skip default |

Most fabric types only need `PreMarshal` (e.g. to inject `FabricType`). The handler pattern is for cases where the **operation itself** needs to change.

## Source Files

| File | Contents |
|---|---|
| `resource_fabric_common/fabric_handlers.go` | `FabricHandler` interface, `DefaultFabricHandler`, registry (`RegisterFabricHandler`, `fabricHandler`) |
| `resource_fabric_common/fabric_crud.go` | `FabricModel` interface, `Rsc*` dispatch functions, `createDefault`/`readDefault`/`updateDefault`/`deleteDefault` |
| `resource_fabric_vxlan/resource_custom_codec.go` | `GetFabricType() → "vxlan"` |
| `resource_fabric_vxlan_ibgp/resource_custom_codec.go` | `GetFabricType() → "vxlanIbgp"` |
| `resource_fabric_vxlan_ebgp/resource_custom_codec.go` | `GetFabricType() → "vxlanEbgp"` |

## Checklist for Adding a Custom Handler

- [ ] Created `fabric_handler.go` in the fabric-specific package
- [ ] Embedded `resource_fabric_common.DefaultFabricHandler`
- [ ] Overridden only the CRUD methods that need custom behavior
- [ ] Called `resource_fabric_common.RegisterFabricHandler` in `init()`
- [ ] Fabric type string matches `GetFabricType()` return value
- [ ] Verified build passes (`go build ./...`)
- [ ] Tested that non-overridden operations still use default flow
- [ ] Tested that overridden operations execute custom logic

---

# SwitchDB — Shared Switch IP/Serial Resolution

The provider includes a **SwitchDB** — a lazily-loaded, thread-safe, per-fabric cache of switch information (serial number, IP address, hostname, role, model). All `manage` resources that need to resolve switch IP addresses to serial numbers (or vice versa) **must use SwitchDB** instead of making ad-hoc API calls and building throwaway maps.

## Architecture

```
NexusDashboardManage
  └── SwitchDB                          ← internal/manage/switch_db.go
        ├── byIP map[fabric]map[IP]*SwitchEntry   ← primary index (O(1) by IP)
        ├── collidingBySerial map[fabric]map[serial]*SwitchEntry
        │                                          ← serial fallback for ambiguous IPs
        ├── client *nd.Client                      ← for lazy loading
        └── sync.RWMutex                           ← thread safety
```

SwitchDB is initialized in `NexusDashboardManage` (`manage.go`) and is available to all manage resources via `r.manageClient.SwitchDB`.

## SwitchEntry

```go
type SwitchEntry struct {
    SerialNumber      string
    IPAddress         string
    FabricManagementIp string
    Hostname          string
    SwitchRole        string
    Model             string
}
```

## API

All lookups accept `(ctx context.Context, fabricName string, ...)` and return `(result, bool)`.

### Unique IP → Serial (O(1))

```go
serial, ok := r.manageClient.SwitchDB.GetSerialByIP(ctx, fabricName, ipAddress)
```

### Serial → IP (O(n) scan with collision fallback)

```go
ip, ok := r.manageClient.SwitchDB.GetIPBySerial(ctx, fabricName, serialNumber)
```

### Full Entry Lookups

```go
entry, ok := r.manageClient.SwitchDB.GetSwitchByIP(ctx, fabricName, ipAddress)
entry, ok := r.manageClient.SwitchDB.GetSwitchBySerial(ctx, fabricName, serialNumber)
```

### Cache Management

```go
r.manageClient.SwitchDB.ClearFabric(fabricName)        // invalidate one fabric
r.manageClient.SwitchDB.IsFabricLoaded(fabricName)      // check if cached
```

## Key Behaviors

### Lazy Initialization

The first lookup for a given fabric triggers `GET /manage/fabrics/{fabric}/switches` via `InventoryAPI` with `OpGetAllSwitches`. The response is parsed and cached. Subsequent lookups for the same fabric reuse the cache — no additional API calls.

### Thread Safety

- **Read lock** (`RLock`) for lookups when the fabric is already loaded.
- **Write lock** (`Lock`) during fabric loading — prevents duplicate concurrent API calls for the same fabric.
- The `lookup` helper uses a read-try/load-retry pattern: attempt the lookup under RLock; if the fabric isn't loaded, acquire a write lock, load the fabric, then retry.

### IP Indexing

Switches are indexed under both `FabricManagementIp` and `IPAddress` when
the values are present and distinct. If different serial numbers report the
same IP, that IP is omitted because it is ambiguous. Both switches remain
available through exact serial-number lookup.

### Cache Invalidation

Call `ClearFabric(fabricName)` after any operation that adds, removes, or
modifies switches in a fabric. This drops both indexes for that fabric; the
next lookup will trigger a fresh API fetch.

## Usage in Resources

### Example: `config_deploy` — IP-to-Serial Resolution

The `config_deploy` resource accepts both IP addresses and serial numbers in `switch_ids`. Before calling the deploy API, it resolves any IPs to serials:

```go
func (r *configDeployResource) resolveSwitchIds(ctx context.Context, dg *diag.Diagnostics, fabricName string, ids []string) []string {
    resolved := make([]string, 0, len(ids))
    for _, id := range ids {
        if strings.EqualFold(id, "ALL") {
            resolved = append(resolved, id)
            continue
        }
        if net.ParseIP(id) != nil {
            serial, ok := r.manageClient.SwitchDB.GetSerialByIP(ctx, fabricName, id)
            if !ok {
                dg.AddAttributeError(path.Root("switch_ids"), "Switch Not Found",
                    fmt.Sprintf("Could not resolve IP %q in fabric %q.", id, fabricName))
                return nil
            }
            resolved = append(resolved, serial)
        } else {
            resolved = append(resolved, id) // serial — pass through
        }
    }
    return resolved
}
```

State preserves the original user input (IPs stay as IPs), so there is no plan drift.

### Pattern: Detect IP vs Serial

Use `net.ParseIP(id) != nil` from the standard library to distinguish IP addresses from serial numbers. This handles both IPv4 and IPv6.

## Exception: `inventory_switch` Resource

The `inventory_switch` resource is the **source of truth** for switch inventory. It **must NOT use SwitchDB** for its own lookups because:

1. It needs to see the freshest data immediately after its own mutations (add/remove/modify), not a cached snapshot.
2. It is responsible for **invalidating** SwitchDB after Create, Update, and Delete by calling `r.manageClient.SwitchDB.ClearFabric(fabricName)`.

The `inventory_switch` resource continues to use its own direct `getAllSwitchesByFabric` API calls.

## Adding SwitchDB Usage to a New Resource

1. **Access SwitchDB** via `r.manageClient.SwitchDB` (available on any manage resource).
2. **Use `GetSerialByIP` / `GetSwitchByIP`** for IP lookups, `GetSwitchBySerial` / `GetIPBySerial` for serial lookups.
3. **Do NOT build your own switch maps** by fetching `/manage/fabrics/{fabric}/switches` — use SwitchDB instead.
4. **If your resource modifies inventory**, add `r.manageClient.SwitchDB.ClearFabric(fabricName)` after successful Create, Update, and Delete.

## Source Files

| File | Contents |
|---|---|
| `internal/manage/switch_db.go` | `SwitchDB` struct, `SwitchEntry`, lookup/clear methods, and `loadFabricLocked` with API fetch |
| `internal/manage/manage.go` | `NexusDashboardManage.SwitchDB` field, initialized in `NewManage()` |
| `internal/manage/resource_inventory_switch/inventory_switch_crud.go` | `ClearFabric` calls after Create/Update/Delete |
| `internal/manage/resource_config_deploy/config_deploy_crud.go` | `resolveSwitchIds` — reference implementation of IP-to-serial resolution |

## Checklist

- [ ] Using `r.manageClient.SwitchDB` for all IP↔serial lookups (not ad-hoc API calls)
- [ ] Using `net.ParseIP(id)` to detect IP addresses vs serial numbers
- [ ] Calling `ClearFabric(fabricName)` after any operation that changes the fabric inventory
- [ ] Not using SwitchDB from `inventory_switch` (it's the exception)
- [ ] Relevant resource acceptance cases cover the required lookup behavior

# Vrf/Network Attachment Deployment

`nd_vrfs` and `nd_networks` share a runner for ordinary deployment and
mandatory detach cleanup. Each resource selects the exact object and switch
pairs and supplies its Nexus Dashboard requests and readback validation.
The runner batches eligible pairs and decides when each pair has completed
or can be retried.

## How deployment runs

1. **Reserve the fabric and read attachment status.** The provider acquires
   the fabric reservation, then the deploy lock, and holds both through
   convergence or failure. An initial batched attachment query reads the
   selected pairs. Cleanup already confirmed by that read needs no deploy.
   Other operations using the same fabric lock wait within the provider
   process. Other fabrics can proceed independently.
2. **Submit ready pairs in exact batches.** The runner builds a ready object
   list for each switch and groups only switches with identical lists. Each
   deploy covers exactly those object and switch pairs. Eligible work on
   disjoint switches can proceed while other batches are active. Later work
   on a switch waits while earlier work on that switch is active.
3. **Preview accepted deploys and query their attachments.** If the workflow
   is still running, each accepted deploy gets one action preview with the
   same names and switches. After dispatch, the runner immediately queries
   the accepted pairs together and evaluates only those pairs, even if the
   response contains other valid combinations of the requested names and
   switches. A preview error is recorded and the runner still queries
   attachment status. Ambiguous and rejected submissions skip preview.
4. **Poll unfinished pairs.** The runner waits between subsequent batched
   status checks for unresolved pairs. Attachments that report `inProgress`,
   `deploymentInProgress`, or `previewInProgress` are polled without another
   deploy while active. A retry can submit only exact eligible pairs that
   remain unresolved and idle through the no-progress window. A transient
   read failure permits another status check within the budget and cannot
   authorize a deploy. A permanent status-query failure or invalid readback
   stops the workflow.

## Completion and retries

An ordinary deployment completes when the selected pair reports
`attach=true` and `status=deployed` with evidence of the intended work. If a
pair already reported `deployed` before an accepted submission, the runner
waits until a later poll to use that same status as evidence. After an
ambiguous submission, a pre-existing deployed row alone cannot confirm new
work. When a later apply retries an unfinished pair and finds it active with
the saved allocation, it can continue polling that work through completion.

Mandatory detach cleanup runs independently of the deploy policy. It
completes when a validated attachment query confirms the exact pair is absent
or reports `attach=false` and `status=notApplicable`. The resource verifies
cleanup of its selected pairs before removing the definition.

One status-check budget covers the workflow, including immediate readback,
ordinary polls, and checks after retries. A permanent deploy rejection fails
the affected pairs. An exhausted budget reports the unresolved pairs. A
later apply checks the exact unfinished scope before considering another
submission.

## What each resource checks

| Resource | Deploy and preview | Attachment status query |
| --- | --- | --- |
| `nd_vrfs` | `vrfActions/deploy`, then `vrfActions/preview` | `vrfAttachments/query` |
| `nd_networks` | `networkActions/deploy`, then `networkActions/preview` | `networkAttachments/query` |

Whole-switch inventory sync and pending configuration cover other components
on a switch; they do not determine provider completion, failure, timeout, or
retry. They may be checked separately for Nexus Dashboard troubleshooting.

## Troubleshooting

| What you see | What to check |
| --- | --- |
| A batch is waiting to start | Look for another workflow holding the fabric lock or unfinished work on a shared switch. |
| An accepted deploy is still polling | Check the exact attachment status, submission history, and any preview warning. |
| A batch is being retried | Check the unresolved names and switches in the provider logs and their deployment history in Nexus Dashboard. |
| Terraform reports a rejection or timeout | Check the resource and switch named in the diagnostic. Review the next plan before applying again. |
