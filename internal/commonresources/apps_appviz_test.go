package commonresources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

func TestAppVizReadRemoteDeletion(t *testing.T) {
	ctx := context.Background()
	parentID, err := commonutils.MakeTypedID(commonutils.ModuleUnifiedMonitoringSess, commonutils.TypeAzure, "ums-1")
	if err != nil {
		t.Fatal(err)
	}
	appID, err := commonutils.MakeTypedID(commonutils.ModuleApp, commonutils.Type("appviz"), "app-1")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name        string
		status      int
		body        string
		wantRemoved bool
		wantError   bool
	}{
		{name: "deleted app", status: http.StatusOK, body: `{"unitedMonitoringSession":{"id":"ums-1","applications":[]}}`, wantRemoved: true},
		{name: "other app remains", status: http.StatusOK, body: `{"unitedMonitoringSession":{"id":"ums-1","applications":[{"id":"other","name":"appviz"}]}}`, wantRemoved: true},
		{name: "applications omitted", status: http.StatusOK, body: `{"unitedMonitoringSession":{"id":"ums-1"}}`, wantRemoved: true},
		{name: "missing parent", status: http.StatusNotFound, body: `{"message":"not found"}`, wantRemoved: true},
		{name: "existing app", status: http.StatusOK, body: `{"unitedMonitoringSession":{"id":"ums-1","applications":[{"id":"app-1","name":"appviz","alias":"AppViz","action":true,"mgmtInterface":"internal","exporterConfig":{"monitor":{"timeout":300}}}]}}`},
		{name: "server error", status: http.StatusInternalServerError, body: `{"message":"failure"}`, wantError: true},
		{name: "unauthorized", status: http.StatusUnauthorized, body: `{"message":"unauthorized"}`, wantError: true},
		{name: "invalid JSON", status: http.StatusOK, body: `not json`, wantError: true},
		{name: "missing parent empty response", status: http.StatusOK, body: `{ }`, wantRemoved: true},
		{name: "missing parent empty object", status: http.StatusOK, body: `{"unitedMonitoringSession":{}}`, wantRemoved: true},
		{name: "invalid UMS object", status: http.StatusOK, body: `{"unitedMonitoringSession":[]}`, wantError: true},
		{name: "invalid applications list", status: http.StatusOK, body: `{"unitedMonitoringSession":{"id":"ums-1","applications":{}}}`, wantError: true},
		{name: "invalid application object", status: http.StatusOK, body: `{"unitedMonitoringSession":{"id":"ums-1","applications":[null]}}`, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if strings.Contains(request.URL.Path, "/terraform/version/") {
					_, _ = writer.Write([]byte(`{"compatible":true}`))
					return
				}
				if request.Method != http.MethodGet || request.URL.Path != "/api/v1.3/cloud/unitedMonitoringSessions/ums-1" {
					t.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
					writer.WriteHeader(http.StatusInternalServerError)
					return
				}
				writer.WriteHeader(test.status)
				_, _ = writer.Write([]byte(test.body))
			}))
			defer server.Close()
			client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.9")
			if err != nil {
				t.Fatal(err)
			}
			app := &AppViz{fmClient: client}
			var schemaResponse resource.SchemaResponse
			app.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
			model := mapUMSFMAppVizToState(ctx, FMAppViz{
				Id: "app-1", Alias: "AppViz", Action: true, MgmtInterface: "internal",
				ExporterConfig: &FMAppVizExporterConfig{Monitor: &FMAppVizMonitor{Timeout: 300}},
			}, parentID, appID)
			state := tfsdk.State{Schema: schemaResponse.Schema}
			if diagnostics := state.Set(ctx, &model); diagnostics.HasError() {
				t.Fatal(diagnostics)
			}
			response := resource.ReadResponse{State: state}
			app.Read(ctx, resource.ReadRequest{State: state}, &response)
			if response.Diagnostics.HasError() != test.wantError {
				t.Fatalf("expected error=%t, got %v", test.wantError, response.Diagnostics)
			}
			if response.State.Raw.IsNull() != test.wantRemoved {
				t.Fatalf("expected resource removed=%t, got state %v", test.wantRemoved, response.State.Raw)
			}
			if test.wantError && !response.State.Raw.Equal(state.Raw) {
				t.Fatal("state changed after a read error")
			}
			if !test.wantRemoved && !test.wantError {
				if diagnostics := response.State.Get(ctx, &model); diagnostics.HasError() {
					t.Fatal(diagnostics)
				}
				if model.Id.ValueString() != appID || model.Alias.ValueString() != "AppViz" {
					t.Fatalf("unexpected refreshed AppViz: %+v", model)
				}
			}
		})
	}
}
