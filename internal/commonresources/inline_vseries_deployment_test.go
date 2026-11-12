// Copyright (c) Gigamon, Inc.

package commonresources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

func TestInlineDeploymentReadMissingParent(t *testing.T) {
	ctx := context.Background()
	parentID, err := commonutils.MakeTypedID(commonutils.ModuleUnifiedMonitoringSess, commonutils.TypeAzure, "ums-1")
	if err != nil {
		t.Fatal(err)
	}
	deploymentID, err := commonutils.MakeTypedID(commonutils.ModuleInlineVSeriesDeployment, commonutils.TypeAzure, "ums-1")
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
		{name: "missing parent 404", status: http.StatusNotFound, body: `{"message":"not found"}`, wantRemoved: true},
		{name: "missing parent empty response", status: http.StatusOK, body: `{ }`, wantRemoved: true},
		{name: "missing parent empty object", status: http.StatusOK, body: `{"unitedMonitoringSession":{}}`, wantRemoved: true},
		{name: "existing parent", status: http.StatusOK, body: `{"unitedMonitoringSession":{"id":"ums-1","platform":"azure","deploymentStatus":"deployed"}}`},
		{name: "server error", status: http.StatusInternalServerError, body: `{"message":"failure"}`, wantError: true},
		{name: "unauthorized", status: http.StatusUnauthorized, body: `{"message":"unauthorized"}`, wantError: true},
		{name: "invalid JSON", status: http.StatusOK, body: `not json`, wantError: true},
		{name: "invalid UMS object", status: http.StatusOK, body: `{"unitedMonitoringSession":[]}`, wantError: true},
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
			client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.10")
			if err != nil {
				t.Fatal(err)
			}
			deployment := &InlineVSeriesDeployment{fmClient: client}
			var schemaResponse resource.SchemaResponse
			deployment.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
			model := InlineVSeriesDeploymentModel{
				MonitoringSessionId: types.StringValue(parentID), Id: types.StringValue(deploymentID),
				CloudPlatform: types.StringValue("azure"), DeploymentStatus: types.StringValue("deployed"),
			}
			state := tfsdk.State{Schema: schemaResponse.Schema}
			if diagnostics := state.Set(ctx, &model); diagnostics.HasError() {
				t.Fatal(diagnostics)
			}
			response := resource.ReadResponse{State: state}
			deployment.Read(ctx, resource.ReadRequest{State: state}, &response)
			if response.Diagnostics.HasError() != test.wantError {
				t.Fatalf("expected error=%t, got %v", test.wantError, response.Diagnostics)
			}
			if response.State.Raw.IsNull() != test.wantRemoved {
				t.Fatalf("expected removed=%t, got %v", test.wantRemoved, response.State.Raw)
			}
			if test.wantError && !response.State.Raw.Equal(state.Raw) {
				t.Fatal("state changed after a read error")
			}
			if !test.wantRemoved && !test.wantError {
				if diagnostics := response.State.Get(ctx, &model); diagnostics.HasError() {
					t.Fatal(diagnostics)
				}
				if model.Id.ValueString() != deploymentID || model.CloudPlatform.ValueString() != "azure" {
					t.Fatalf("existing Azure deployment changed identity: %+v", model)
				}
			}
		})
	}
}

func TestInlineDeploymentDuplicateGuard(t *testing.T) {
	ctx := context.Background()
	parentID, err := commonutils.MakeTypedID(commonutils.ModuleUnifiedMonitoringSess, commonutils.TypeAWS, "ums-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"duplicate plan", "duplicate create", "existing resource", "unknown parent", "destroy", "undeployed", "split only", "empty response", "API error"} {
		t.Run(scenario, func(t *testing.T) {
			gets, mutations := 0, 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if strings.Contains(request.URL.Path, "/terraform/version/") {
					_, _ = writer.Write([]byte(`{"compatible":true}`))
					return
				}
				if request.Method != http.MethodGet {
					mutations++
					writer.WriteHeader(http.StatusInternalServerError)
					return
				}
				gets++
				switch scenario {
				case "API error":
					writer.WriteHeader(http.StatusInternalServerError)
				case "empty response":
					_, _ = writer.Write([]byte(`{}`))
				case "undeployed":
					_, _ = writer.Write([]byte(`{"unitedMonitoringSession":{"id":"ums-1","deploymentStatus":"notDeployed"}}`))
				case "split only":
					_, _ = writer.Write([]byte(`{"unitedMonitoringSession":{"id":"ums-1","deploymentStatus":"notDeployed","monitoringSessionIds":["sub-1"]}}`))
				default:
					_, _ = writer.Write([]byte(`{"unitedMonitoringSession":{"id":"ums-1","deploymentStatus":"deployed"}}`))
				}
			}))
			defer server.Close()
			client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.9")
			if err != nil {
				t.Fatal(err)
			}
			deployment := &InlineVSeriesDeployment{fmClient: client}
			var schemaResponse resource.SchemaResponse
			deployment.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
			model := InlineVSeriesDeploymentModel{
				MonitoringSessionId: types.StringValue(parentID), TunnelLinks: appVizTunnelLinksForTest(),
			}
			if scenario == "unknown parent" {
				model.MonitoringSessionId = types.StringUnknown()
			}
			state := tfsdk.State{Schema: schemaResponse.Schema}
			if diagnostics := state.Set(ctx, &model); diagnostics.HasError() {
				t.Fatal(diagnostics)
			}
			plan := tfsdk.Plan{Schema: schemaResponse.Schema, Raw: state.Raw}
			nullState := tfsdk.State{Schema: schemaResponse.Schema, Raw: tftypes.NewValue(state.Raw.Type(), nil)}
			if scenario == "duplicate create" {
				response := resource.CreateResponse{State: nullState}
				deployment.Create(ctx, resource.CreateRequest{Plan: plan}, &response)
				if !response.Diagnostics.HasError() || !strings.Contains(response.Diagnostics.Errors()[0].Detail(), "second gigamon_inline_vseries_deployment") {
					t.Fatalf("expected duplicate diagnostic, got %v", response.Diagnostics)
				}
			} else {
				request := resource.ModifyPlanRequest{Plan: plan, State: nullState}
				if scenario == "existing resource" {
					request.State = state
				}
				if scenario == "destroy" {
					request.Plan.Raw = nullState.Raw
				}
				response := resource.ModifyPlanResponse{Plan: request.Plan}
				deployment.ModifyPlan(ctx, request, &response)
				wantError := scenario == "duplicate plan" || scenario == "empty response" || scenario == "API error"
				if response.Diagnostics.HasError() != wantError {
					t.Fatalf("want error=%t, got %v", wantError, response.Diagnostics)
				}
				if scenario == "duplicate plan" && !strings.Contains(response.Diagnostics.Errors()[0].Detail(), "second gigamon_inline_vseries_deployment") {
					t.Fatalf("expected duplicate diagnostic, got %v", response.Diagnostics)
				}
			}
			if mutations != 0 {
				t.Fatalf("duplicate checking made %d mutation requests", mutations)
			}
			if (scenario == "existing resource" || scenario == "unknown parent" || scenario == "destroy") && gets != 0 {
				t.Fatalf("expected no FM calls, got %d", gets)
			}
		})
	}
}

func appVizTunnelLinksForTest() []InlineVSeriesTunnelLinkModel {
	return []InlineVSeriesTunnelLinkModel{
		{
			Source: &InlineVSeriesTunnelLinkSourceModel{
				EntityType:  types.StringValue("raw"),
				NodeGroup:   types.StringValue("inline-node-group"),
				EgressIface: types.StringValue("ens5"),
			},
			Destination: &InlineVSeriesTunnelLinkDestinationModel{
				EntityType:   types.StringValue("application"),
				EntityAlias:  types.StringValue("appviz"),
				NodeGroup:    types.StringValue("OOB-node-group"),
				IngressIface: types.StringValue("ens6"),
				EgressIface:  types.StringValue("ens7"),
			},
		},
	}
}

func TestInlineDeploymentSplitUndeploysBeforeSplit(t *testing.T) {
	ctx := context.Background()
	var undeployCalled bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.Contains(request.URL.Path, "/terraform/version/") {
			_, _ = writer.Write([]byte(`{"compatible":true}`))
			return
		}
		switch {
		case request.Method == http.MethodGet && request.URL.Path == "/api/v1.3/cloud/unitedMonitoringSessions/ums-1":
			if undeployCalled {
				_, _ = writer.Write([]byte(`{"unitedMonitoringSession":{"id":"ums-1","deploymentStatus":"notDeployed"}}`))
				return
			}
			_, _ = writer.Write([]byte(`{"unitedMonitoringSession":{"id":"ums-1","deploymentStatus":"deployed"}}`))
		case request.Method == http.MethodPost && request.URL.Path == "/api/v1.3/cloud/unitedMonitoringSessions/ums-1/undeploy":
			undeployCalled = true
			writer.WriteHeader(http.StatusOK)
			_, _ = writer.Write([]byte(`{"success":true}`))
		case request.Method == http.MethodPost && request.URL.Path == "/api/v1.3/cloud/unitedMonitoringSessions/ums-1/split":
			if !undeployCalled {
				writer.WriteHeader(http.StatusBadRequest)
				_, _ = writer.Write([]byte(`{"errors":[{"code":"400","msg":"Monitoring session [inline-session-Y65] can't be deleted as it is deployed."}]}`))
				return
			}
			_, _ = writer.Write([]byte(`{"monitoringSessions":[{"id":"sub-1"}]}`))
		case request.Method == http.MethodGet && request.URL.Path == "/api/v1.3/cloud/unitedMonitoringSessions/ums-1/monitoringSessions":
			_, _ = writer.Write([]byte(`{"monitoringSessions":[{"id":"sub-1"}]}`))
		default:
			t.Fatalf("unexpected request: %s %s", request.Method, request.URL.Path)
		}
	}))
	defer server.Close()
	client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.10")
	if err != nil {
		t.Fatal(err)
	}
	deployment := &InlineVSeriesDeployment{fmClient: client}
	payload, err := deployment.splitAndFetchMonitoringSessionsPayload(ctx, "ums-1", nil, "")
	if err != nil {
		t.Fatalf("expected deployed UMS to be undeployed before split, got error: %v", err)
	}
	if !undeployCalled {
		t.Fatal("expected undeploy to be called before split")
	}
	if !strings.Contains(payload, "sub-1") {
		t.Fatalf("expected split payload to include generated monitoring sessions, got %q", payload)
	}
}

func TestCheckTunnelLinkNodeGroups(t *testing.T) {
	links := appVizTunnelLinksForTest()

	if err := checkTunnelLinkNodeGroups(map[string]string{"inline-node-group": "1", "OOB-node-group": "2"}, links); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err := checkTunnelLinkNodeGroups(map[string]string{"inline-node-group": "1"}, links)
	if err == nil {
		t.Fatal("expected error for unknown destination node group")
	}
	if !strings.Contains(err.Error(), `tunnel_link[0].destination.node_group "OOB-node-group"`) || !strings.Contains(err.Error(), `"inline-node-group"`) {
		t.Fatalf("error should name the missing and known node groups: %v", err)
	}
}

func TestNewUnsupportedApplicationError(t *testing.T) {
	fmErr := fmclient.NewFMError(http.StatusNotAcceptable, "FM request POST split failed with error\n Not Acceptable\nerror content\n Application [appviz] is not supported on this V Series node", nil)

	err := newUnsupportedApplicationError(appVizTunnelLinksForTest(), fmErr)
	if err.Application != "appviz" {
		t.Fatalf("expected application appviz, got %q", err.Application)
	}
	if len(err.NodeGroups) != 1 || err.NodeGroups[0] != "OOB-node-group" {
		t.Fatalf("expected node group OOB-node-group, got %v", err.NodeGroups)
	}
	if !strings.Contains(err.Error(), `application "appviz" is not supported on V-Series node group(s) ["OOB-node-group"]`) {
		t.Fatalf("unexpected message: %v", err)
	}
	var unwrapped *fmclient.FMErrors
	if !errors.As(err, &unwrapped) || unwrapped.ErrorCode() != http.StatusNotAcceptable {
		t.Fatal("expected the FM error to remain unwrappable")
	}

	// Unrecognised FM wording still names every application destination node group.
	generic := newUnsupportedApplicationError(appVizTunnelLinksForTest(), fmclient.NewFMError(http.StatusNotAcceptable, "Not Acceptable", nil))
	if generic.Application != "" || len(generic.NodeGroups) != 1 || generic.NodeGroups[0] != "OOB-node-group" {
		t.Fatalf("unexpected generic error fields: %+v", generic)
	}
}

func TestAutoGeneratedTunnelPairRequiresMappingPayload(t *testing.T) {
	data := &InlineVSeriesDeploymentModel{
		TunnelLinks: []InlineVSeriesTunnelLinkModel{
			{
				Source: &InlineVSeriesTunnelLinkSourceModel{
					EntityType:  types.StringValue("raw"),
					NodeGroup:   types.StringValue("inlineNodeGroup"),
					EgressIface: types.StringValue("ens5"),
				},
				Destination: &InlineVSeriesTunnelLinkDestinationModel{
					EntityType:   types.StringValue("application"),
					NodeGroup:    types.StringValue("oobNodeGroup"),
					IngressIface: types.StringValue("ens6"),
					EgressIface:  types.StringValue("ens7"),
					EntityId:     types.StringValue("app::appviz::abc"),
				},
			},
		},
	}

	if !hasAutoGeneratedTunnelPairMappingIntent(data) {
		t.Fatal("auto-generated tunnel pairs should still require mapping payload generation")
	}
}

func TestEnsureGeneratedLinkRetriesAppEnvCoreReservationError(t *testing.T) {
	ctx := context.Background()
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.Contains(request.URL.Path, "/terraform/version/") {
			_, _ = writer.Write([]byte(`{"compatible":true}`))
			return
		}
		if request.Method == http.MethodPost && strings.Contains(request.URL.Path, "/api/v1.3/cloud/unitedMonitoringSessions/ums-1/updateEntities") {
			calls++
			if calls < 3 {
				writer.WriteHeader(http.StatusBadRequest)
				_, _ = writer.Write([]byte(`{"errors":[{"msg":"Failure: AppEnv core reservation failed"}]}`))
				return
			}
			writer.WriteHeader(http.StatusOK)
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
			return
		}
		t.Fatalf("unexpected request: %s %s", request.Method, request.URL.Path)
	}))
	defer server.Close()

	client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.10")
	if err != nil {
		t.Fatal(err)
	}
	deployment := &InlineVSeriesDeployment{fmClient: client}
	topology := map[string]any{"links": []any{}}

	if err := deployment.ensureGeneratedLink(ctx, "ums-1", topology, "src-1", "dest-1", "generated-link", "raw", "tunnel"); err != nil {
		t.Fatalf("expected generated link retry to succeed, got error: %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 generated-link attempts, got %d", calls)
	}
}

func TestFindDestinationSessionForApplicationEntity(t *testing.T) {
	rawSessions := []any{
		map[string]any{
			"applications": []any{
				map[string]any{"id": "app::appviz::9a0effc6-d808-42bd-9e98-012f8c1edcfe", "alias": "AppViz-Edit"},
			},
			"tunnels": []any{
				map[string]any{"id": "tun-123", "alias": "tun-out-app", "trafficDirection": "out"},
				map[string]any{"id": "tun-456", "alias": "tun-in-app", "trafficDirection": "in"},
			},
			"links": []any{
				map[string]any{
					"source": map[string]any{"id": "tun-456", "type": "tunnel"},
					"dest":   map[string]any{"id": "app::appviz::9a0effc6-d808-42bd-9e98-012f8c1edcfe", "type": "application"},
				},
				map[string]any{
					"source": map[string]any{"id": "app::appviz::9a0effc6-d808-42bd-9e98-012f8c1edcfe", "type": "application"},
					"dest":   map[string]any{"id": "tun-123", "type": "tunnel"},
				},
			},
		},
	}

	session, err := findDestinationSession(rawSessions, &InlineVSeriesTunnelLinkDestinationModel{
		EntityType: types.StringValue("application"),
		EntityId:   types.StringValue("app::appviz::9a0effc6-d808-42bd-9e98-012f8c1edcfe"),
	})
	if err != nil {
		t.Fatalf("expected application destination session to resolve, got error: %v", err)
	}
	if session == nil {
		t.Fatal("expected destination session to be non-nil")
	}
}

func TestFindDestinationSessionForApplicationEntityByLinkFallback(t *testing.T) {
	rawSessions := []any{
		map[string]any{
			"links": []any{
				map[string]any{
					"id":     "src-fmauto-inline-source-to-tun-out-fmauto-inline-source-to-app-appviz-12f8aae7-eae1-4773-a061-773cb31c4922",
					"alias":  "src-fmauto-inline-source-to-tun-out-fmauto-inline-source-to-app-appviz-12f8aae7-eae1-4773-a061-773cb31c4922",
					"source": map[string]any{"id": "cc6c9b0d-a741-4087-8a70-f10df4d1dd09", "type": "raw"},
					"dest":   map[string]any{"id": "62a63f6c-f927-4ebf-90b7-766a969940e5", "type": "tunnel"},
				},
			},
			"tunnels": []any{
				map[string]any{"id": "62a63f6c-f927-4ebf-90b7-766a969940e5", "alias": "tun-out-fmauto-inline-source-to-app-appviz-12f8aae7-eae1-4773-a061-773cb31c4922", "trafficDirection": "out"},
			},
		},
		map[string]any{
			"applications": []any{
				map[string]any{"id": "2c2b1480-9a14-48fe-848d-dcd7428675b9", "alias": "AppViz-Edit"},
			},
			"links": []any{
				map[string]any{
					"id":     "c2f0787d-7e03-4b81-b2f7-f67e1a94139b",
					"alias":  "dst-tun-in-fmauto-inline-source-to-app-appviz-12f8aae7-eae1-4773-a061-773cb31c4922-to-app-appviz-12f8aae7-eae1-4773-a061-773cb31c4922",
					"source": map[string]any{"id": "768223f0-1548-4b25-8b21-a2695a2abd95", "type": "tunnel"},
					"dest":   map[string]any{"id": "2c2b1480-9a14-48fe-848d-dcd7428675b9", "type": "application"},
				},
			},
			"tunnels": []any{
				map[string]any{"id": "768223f0-1548-4b25-8b21-a2695a2abd95", "alias": "tun-in-fmauto-inline-source-to-app-appviz-12f8aae7-eae1-4773-a061-773cb31c4922", "trafficDirection": "in"},
			},
		},
	}

	session, err := findDestinationSession(rawSessions, &InlineVSeriesTunnelLinkDestinationModel{
		EntityType: types.StringValue("application"),
		EntityId:   types.StringValue("app::appviz::12f8aae7-eae1-4773-a061-773cb31c4922"),
	})
	if err != nil {
		t.Fatalf("expected application destination session to resolve to the application-typed split session, got error: %v", err)
	}
	if session == nil {
		t.Fatal("expected destination session to be non-nil for the application-typed split session")
	}
	if _, ok := session["applications"].([]any); !ok {
		t.Fatal("expected application-typed split session to contain applications")
	}
}

func TestFindSourceSessionForInlineRawSource(t *testing.T) {
	rawSessions := []any{
		map[string]any{
			"id": "d4367a22-ae2f-43ae-80ec-9acb9cd307c9",
			"rawEndPoints": []any{
				map[string]any{"id": "d0205404-a22b-4c58-b517-468171ecba01", "alias": "FmAuto-inline-source"},
			},
			"tunnels": []any{
				map[string]any{"id": "1bc93b18-f0b3-4893-81d3-d65732090b98", "alias": "tun-out-fmauto-inline-source-to-app-appviz-12f8aae7-eae1-4773-a061-773cb31c4922", "trafficDirection": "out"},
			},
		},
		map[string]any{
			"id": "b06c5be0-3f53-4725-932c-3b1d20f4f80e",
			"applications": []any{
				map[string]any{"id": "2c2b1480-9a14-48fe-848d-dcd7428675b9", "alias": "AppViz-Edit"},
			},
			"tunnels": []any{
				map[string]any{"id": "768223f0-1548-4b25-8b21-a2695a2abd95", "alias": "tun-in-fmauto-inline-source-to-app-appviz-12f8aae7-eae1-4773-a061-773cb31c4922", "trafficDirection": "in"},
			},
		},
	}

	sourceSession, err := findSourceSession(rawSessions, &InlineVSeriesTunnelLinkSourceModel{
		EntityType: types.StringValue("raw"),
		NodeGroup: types.StringValue("inlineNodeGroup"),
		EgressIface: types.StringValue("ens5"),
	}, "FmAuto-inline-source", "cc6c9b0d-a741-4087-8a70-f10df4d1dd09", "tun-out-fmauto-inline-source-to-app-appviz-12f8aae7-eae1-4773-a061-773cb31c4922")
	if err != nil {
		t.Fatalf("expected raw source session to resolve, got error: %v", err)
	}
	if sourceSession == nil {
		t.Fatal("expected raw source session to be non-nil")
	}
	if got := candidateField(sourceSession, "id"); got != "d4367a22-ae2f-43ae-80ec-9acb9cd307c9" {
		t.Fatalf("expected raw source session id d4367a22..., got %q", got)
	}
}

func TestResolveDestinationEgressIDFallsBackToInTunnelForApplicationSession(t *testing.T) {
	session := map[string]any{
		"applications": []any{
			map[string]any{"id": "2c2b1480-9a14-48fe-848d-dcd7428675b9", "alias": "AppViz-Edit"},
		},
		"links": []any{
			map[string]any{
				"alias":  "dst-tun-in-fmauto-inline-source-to-app-appviz-4880b95b-8287-489e-a773-6dc8e26c0189-to-app-appviz-4880b95b-8287-489e-a773-6dc8e26c0189",
				"source": map[string]any{"id": "768223f0-1548-4b25-8b21-a2695a2abd95", "type": "tunnel"},
				"dest":   map[string]any{"id": "2c2b1480-9a14-48fe-848d-dcd7428675b9", "type": "application"},
			},
		},
		"tunnels": []any{
			map[string]any{"id": "768223f0-1548-4b25-8b21-a2695a2abd95", "alias": "tun-in-fmauto-inline-source-to-app-appviz-4880b95b-8287-489e-a773-6dc8e26c0189", "trafficDirection": "in"},
		},
	}

	id, err := resolveDestinationEgressID(session, &InlineVSeriesTunnelLinkDestinationModel{
		EntityType:  types.StringValue("application"),
		EntityId:    types.StringValue("app::appviz::4880b95b-8287-489e-a773-6dc8e26c0189"),
		NodeGroup:   types.StringValue("oobNodeGroup"),
		EgressIface: types.StringValue("ens7"),
	})
	if err != nil {
		t.Fatalf("expected fallback in tunnel id for app session, got error: %v", err)
	}
	if id != "768223f0-1548-4b25-8b21-a2695a2abd95" {
		t.Fatalf("expected in tunnel id fallback, got %q", id)
	}
}

func TestFindSourceSessionForApplicationEntity(t *testing.T) {
	rawSessions := []any{
		map[string]any{
			"id": "raw-session-1",
			"rawEndPoints": []any{
				map[string]any{"id": "raw-endpoint-1", "alias": "FmAuto-inline-source"},
			},
		},
		map[string]any{
			"id": "app-session-1",
			"applications": []any{
				map[string]any{"id": "app::appviz::b1c667eb-6392-4374-a22b-a4139a1b3b10", "alias": "AppViz-Edit"},
			},
			"links": []any{
				map[string]any{
					"source": map[string]any{"id": "app::appviz::b1c667eb-6392-4374-a22b-a4139a1b3b10", "type": "application"},
					"dest":   map[string]any{"id": "tun-app-out", "type": "tunnel"},
				},
			},
			"tunnels": []any{
				map[string]any{"id": "tun-app-out", "alias": "tun-out-appviz-edit", "trafficDirection": "out"},
			},
		},
	}

	session, err := findSourceSession(rawSessions, &InlineVSeriesTunnelLinkSourceModel{
		EntityType:  types.StringValue("application"),
		EntityId:    types.StringValue("app::appviz::b1c667eb-6392-4374-a22b-a4139a1b3b10"),
		NodeGroup:   types.StringValue("oobNodeGroup"),
		EgressIface: types.StringValue("ens7"),
	}, "", "", "")
	if err != nil {
		t.Fatalf("expected application source session to resolve, got error: %v", err)
	}
	if session == nil {
		t.Fatal("expected application source session to be non-nil")
	}
	if got := candidateField(session, "id"); got != "app-session-1" {
		t.Fatalf("expected app-session-1, got %q", got)
	}
}

func TestResolveSourceEgressIDPrefersGeneratedAlias(t *testing.T) {
	session := map[string]any{
		"tunnels": []any{
			map[string]any{"id": "old-out", "alias": "legacy-src-egress", "trafficDirection": "out"},
			map[string]any{"id": "new-out", "alias": "tun-out-fmauto-inline-source-to-appviz-edit", "trafficDirection": "out"},
		},
	}

	id, err := resolveSourceEgressID(
		session,
		&InlineVSeriesTunnelLinkSourceModel{EntityType: types.StringValue("raw")},
		"tun-out-fmauto-inline-source-to-appviz-edit",
		"legacy-src-egress",
	)
	if err != nil {
		t.Fatalf("expected source egress tunnel to resolve, got error: %v", err)
	}
	if id != "new-out" {
		t.Fatalf("expected generated tunnel mapping to win, got %q", id)
	}
}

func TestExtractMonitoringSessionIDsFromUnifiedPayload(t *testing.T) {
	root := map[string]any{
		"unitedMonitoringSession": map[string]any{
			"monitoringSessionIds": []any{"11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"},
		},
	}

	ids := extractMonitoringSessionIDs(root)
	if len(ids) != 2 {
		t.Fatalf("expected 2 monitoring session ids, got %d", len(ids))
	}
	if ids[0] != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected first monitoring session id %q", ids[0])
	}
	if ids[1] != "22222222-2222-2222-2222-222222222222" {
		t.Fatalf("unexpected second monitoring session id %q", ids[1])
	}
}

func TestInlineVSeriesDeploymentSchemaMarksProviderDefaultedFieldsComputed(t *testing.T) {
	res := NewInlineVSeriesDeployment()
	resp := &resource.SchemaResponse{}
	res.Schema(context.Background(), resource.SchemaRequest{}, resp)

	if !resp.Schema.Attributes["existing_raw_ref_alias"].(schema.StringAttribute).IsComputed() {
		t.Fatal("expected existing_raw_ref_alias to be computed because the provider defaults it during apply")
	}

	tunnelBlock := resp.Schema.Blocks["tunnel_link"].(schema.ListNestedBlock)
	sourceBlock := tunnelBlock.NestedObject.Blocks["source"].(schema.SingleNestedBlock)
	sourceAttr := sourceBlock.Attributes["entity_type"].(schema.StringAttribute)
	if !sourceAttr.IsComputed() {
		t.Fatal("expected source.entity_type to be computed because provider infers it during apply")
	}

	destBlock := tunnelBlock.NestedObject.Blocks["destination"].(schema.SingleNestedBlock)
	destAttr := destBlock.Attributes["entity_type"].(schema.StringAttribute)
	if !destAttr.IsComputed() {
		t.Fatal("expected destination.entity_type to be computed because provider infers it during apply")
	}
}

func TestNormalizeInlineDeploymentInputDefaultsInfersCommonValues(t *testing.T) {
	data := &InlineVSeriesDeploymentModel{
		TunnelLinks: []InlineVSeriesTunnelLinkModel{
			{
				Source: &InlineVSeriesTunnelLinkSourceModel{
					NodeGroup:   types.StringValue("inlineNodeGroup"),
					EgressIface: types.StringValue("ens5"),
				},
				Destination: &InlineVSeriesTunnelLinkDestinationModel{
					EntityId:     types.StringValue("app::appviz::12345678-1234-1234-1234-123456789012"),
					NodeGroup:    types.StringValue("oobNodeGroup"),
					IngressIface: types.StringValue("ens6"),
					EgressIface:  types.StringValue("ens7"),
				},
			},
		},
	}

	normalizeInlineDeploymentInputDefaults(data)

	if got := data.ExistingRawRefAlias.ValueString(); got != "FmAuto-inline-source" {
		t.Fatalf("expected default raw ref alias, got %q", got)
	}
	if got := data.TunnelLinks[0].Source.EntityType.ValueString(); got != "raw" {
		t.Fatalf("expected implicit raw source type, got %q", got)
	}
	if got := data.TunnelLinks[0].Destination.EntityType.ValueString(); got != "application" {
		t.Fatalf("expected application destination type from typed id, got %q", got)
	}
}

func TestInferEntityTypeFromTypedID(t *testing.T) {
	tests := map[string]string{
		"app::masking::12345678-1234-1234-1234-123456789012":        "application",
		"rawEndpoint::raw::12345678-1234-1234-1234-123456789012":   "raw",
		"tunnelOut::vxlan::12345678-1234-1234-1234-123456789012":   "tunnel",
		"map::trafficMap::12345678-1234-1234-1234-123456789012":    "trafficMap",
		"map::inclusionMap::12345678-1234-1234-1234-123456789012":  "inclusionMap",
		"map::exclusionMap::12345678-1234-1234-1234-123456789012":  "exclusionMap",
	}

	for input, expected := range tests {
		if got := inferEntityTypeFromTypedID(input); got != expected {
			t.Fatalf("expected %q for %q, got %q", expected, input, got)
		}
	}
}
