// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_policy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"terraform-provider-nd/internal/common/templates"
	"terraform-provider-nd/internal/manage"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	nd "github.com/netascode/go-nd"
)

const pendingDeployPolicyID = "POLICY-26910"

func TestPolicyReadRetriesPushAfterDeployFailure(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	var pushed []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/manage/inventory/switches":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"switches": []map[string]string{{
					"serialNumber":       "FDO245206N5",
					"ip":                 "10.0.0.5",
					"fabricManagementIp": "10.0.0.5",
					"fabricName":         "fab1",
					"hostname":           "leaf1",
					"switchRole":         "leaf",
					"model":              "N9K",
				}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/manage/configTemplates/feature_enable/parameters":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"templateName": "feature_enable",
				"parameters": []map[string]any{{
					"name":          "featureName",
					"parameterType": "string",
					"optional":      true,
				}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/manage/fabrics/fab1/policies/"+pendingDeployPolicyID:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"policyId":        pendingDeployPolicyID,
				"entityName":      "SWITCH",
				"entityType":      "switch",
				"description":     "Enable LACP",
				"templateName":    "feature_enable",
				"source":          "UNDERLAY",
				"priority":        500,
				"switchId":        "FDO245206N5",
				"templateInputs":  map[string]string{"featureName": "lacp"},
				"generatedConfig": "feature lacp",
			})
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/manage/fabrics/fab1/policies/"+pendingDeployPolicyID:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/manage/fabrics/fab1/policyActions/pushConfig":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read pushConfig body: %v", err)
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var payload struct {
				PolicyIDs []string `json:"policyIds"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Errorf("decode pushConfig body: %v", err)
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			pushed = append(pushed, payload.PolicyIDs...)
			attempt := len(pushed)
			mu.Unlock()
			if attempt == 1 {
				_, _ = w.Write([]byte(`{"status":"failed","message":"switch push failed"}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"success"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := nd.NewClient(server.URL, "/api/v1", "", "", "", false, nd.MaxRetries(0))
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	client.Token = "test-token"
	client.AuthTimeStamp = time.Now()
	client.AuthTokenTimeout = time.Hour

	templates.ResetForTest()
	t.Cleanup(templates.ResetForTest)
	templates.InitInstance(&client)
	manage.ResetSwitchDBForTest()
	t.Cleanup(manage.ResetSwitchDBForTest)

	rsc := &policyResource{
		manageClient: &manage.NexusDashboardManage{
			ApiClient: &client,
			SwitchDB:  manage.NewSwitchDB(&client),
		},
	}

	schema := PolicyResourceSchema(ctx)
	plan := tfsdk.Plan{Schema: schema}
	planModel := pendingDeployPolicyModel(t, true)
	if diags := plan.Set(ctx, &planModel); diags.HasError() {
		t.Fatalf("set plan: %s", diagnosticText(diags))
	}

	prior := pendingDeployPolicyModel(t, true)
	prior.Description = types.StringValue("original")
	firstResp := &resource.UpdateResponse{State: tfsdk.State{Schema: schema}}
	if diags := firstResp.State.Set(ctx, &prior); diags.HasError() {
		t.Fatalf("set prior state: %s", diagnosticText(diags))
	}
	setEmptyPrivate(t, reflect.ValueOf(firstResp).Elem().FieldByName("Private"))

	rsc.Update(ctx, resource.UpdateRequest{Plan: plan, State: firstResp.State}, firstResp)
	if !hasDiagnosticSummary(firstResp.Diagnostics, "Error Deploying Policy") {
		t.Fatalf("expected deploy error, got %s", diagnosticText(firstResp.Diagnostics))
	}

	var afterFailure PolicyModel
	if diags := firstResp.State.Get(ctx, &afterFailure); diags.HasError() {
		t.Fatalf("decode state after failed deploy: %s", diagnosticText(diags))
	}
	if afterFailure.Description.ValueString() != "original" || !afterFailure.Deploy.ValueBool() {
		t.Fatalf("failed push updated state: description=%s deploy=%v", afterFailure.Description.ValueString(), afterFailure.Deploy.ValueBool())
	}
	if got := pendingDeployID(ctx, resource.ReadRequest{Private: firstResp.Private}); got != pendingDeployPolicyID {
		t.Fatalf("pending deployment = %q, want %s", got, pendingDeployPolicyID)
	}

	readReq := resource.ReadRequest{
		State:   tfsdk.State{Schema: schema},
		Private: firstResp.Private,
	}
	if diags := readReq.State.Set(ctx, &afterFailure); diags.HasError() {
		t.Fatalf("set refresh state: %s", diagnosticText(diags))
	}
	readResp := resource.ReadResponse{State: tfsdk.State{Schema: schema}}
	rsc.Read(ctx, readReq, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("refresh after failed deploy: %s", diagnosticText(readResp.Diagnostics))
	}
	var afterRead PolicyModel
	if diags := readResp.State.Get(ctx, &afterRead); diags.HasError() {
		t.Fatalf("decode refreshed state: %s", diagnosticText(diags))
	}
	if afterRead.Id.ValueString() != pendingDeployPolicyID {
		t.Fatalf("refresh changed policy ID to %s", afterRead.Id.ValueString())
	}
	if afterRead.Deploy.ValueBool() {
		t.Fatal("refresh kept deploy=true after the switch push failed")
	}
	if afterRead.Description.ValueString() != "Enable LACP" {
		t.Fatalf("refresh description = %s, want controller value Enable LACP", afterRead.Description.ValueString())
	}

	secondResp := &resource.UpdateResponse{
		State:   tfsdk.State{Schema: schema},
		Private: firstResp.Private,
	}
	rsc.Update(ctx, resource.UpdateRequest{Plan: plan, State: readResp.State}, secondResp)
	if secondResp.Diagnostics.HasError() {
		t.Fatalf("retry deploy: %s", diagnosticText(secondResp.Diagnostics))
	}
	var afterRetry PolicyModel
	if diags := secondResp.State.Get(ctx, &afterRetry); diags.HasError() {
		t.Fatalf("decode state after retry: %s", diagnosticText(diags))
	}
	if afterRetry.Id.ValueString() != pendingDeployPolicyID || !afterRetry.Deploy.ValueBool() {
		t.Fatalf("retry state id=%s deploy=%v", afterRetry.Id.ValueString(), afterRetry.Deploy.ValueBool())
	}
	if got := pendingDeployID(ctx, resource.ReadRequest{Private: secondResp.Private}); got != "" {
		t.Fatalf("pending deployment %q remained after a successful push", got)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(pushed) != 2 || pushed[0] != pendingDeployPolicyID || pushed[1] != pendingDeployPolicyID {
		t.Fatalf("pushConfig policy IDs = %v, want two pushes of %s", pushed, pendingDeployPolicyID)
	}
}

func pendingDeployPolicyModel(t *testing.T, deploy bool) PolicyModel {
	t.Helper()
	switchIDs, diags := types.SetValue(types.StringType, []attr.Value{types.StringValue("FDO245206N5")})
	if diags.HasError() {
		t.Fatalf("switch_ids: %s", diagnosticText(diags))
	}
	params, diags := types.MapValue(types.StringType, map[string]attr.Value{
		"featureName": types.StringValue("lacp"),
	})
	if diags.HasError() {
		t.Fatalf("policy_parameters: %s", diagnosticText(diags))
	}
	return PolicyModel{
		Deploy:              types.BoolValue(deploy),
		Description:         types.StringValue("Enable LACP"),
		EntityName:          types.StringValue("SWITCH"),
		EntityType:          types.StringValue("switch"),
		GeneratedConfig:     types.StringNull(),
		Id:                  types.StringValue(pendingDeployPolicyID),
		IsPolicyGroup:       types.BoolValue(false),
		PolicyParameters:    params,
		Priority:            types.Int64Value(500),
		SecondaryEntityName: types.StringNull(),
		SecondaryEntityType: types.StringNull(),
		Source:              types.StringValue("UNDERLAY"),
		SwitchIds:           switchIDs,
		TemplateName:        types.StringValue("feature_enable"),
	}
}

func setEmptyPrivate(t *testing.T, field reflect.Value) {
	t.Helper()
	if !field.CanSet() {
		t.Fatal("private state field is not settable")
	}
	if !field.IsNil() {
		return
	}
	field.Set(reflect.New(field.Type().Elem()))
}

func hasDiagnosticSummary(diags diag.Diagnostics, summary string) bool {
	for _, d := range diags {
		if d.Summary() == summary {
			return true
		}
	}
	return false
}

func diagnosticText(diags diag.Diagnostics) string {
	var b strings.Builder
	for _, d := range diags {
		b.WriteString(d.Summary())
		b.WriteString(": ")
		b.WriteString(d.Detail())
		b.WriteString("\n")
	}
	return b.String()
}
