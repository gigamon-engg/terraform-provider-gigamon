package commondatasources

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
)

func TestUnifiedMonitoringSessionsSetStateFromResponse(t *testing.T) {
	data := UnifiedMonitoringSessionsDataSourceModel{
		Platform: stringValueForTest("aws"),
	}
	resp := []byte(`{
		"context": {"totalItems": 1},
		"cloudLandingPageData": [{
			"monitorSessionId": "f4d60951-c8d4-40ab-b1b5-b5aed946bf69",
			"monitoringSessionAlias": "inlineMs",
			"alarms": "0",
			"tools": "T-out2(enabled), t-out1(enabled)",
			"monitoringDomainId": "7afd3d9c-bdcc-49a1-bf08-62914f785de2",
			"monitoringDomainAlias": "inline-domain",
			"deployStatus": "deploymentSuccess",
			"platform": "aws",
			"healthStatus": "red",
			"noOfHealthyVseriesNodes": "4",
			"totalNoOfVseriesNodes": "4",
			"uctVFilteringEnabled": false,
			"uctVPrecryptionEnabled": false,
			"uctVPrecryptionFilteringEnabled": false,
			"vseriesNodeIds": "node-1,node-2",
			"distributeTraffic": false,
			"uctVMirrorTrafficEnabled": false,
			"connectionIds": "22b6a826-4003-4042-b6eb-4919ee9a3bc1",
			"connectionAliases": "ApplianceVPC",
			"noOfHealthyTargetSources": "0",
			"totalNoOfTargetSources": "0",
			"monitoringSessionStatusResponse": {
				"monitoringSessionId": "f4d60951-c8d4-40ab-b1b5-b5aed946bf69",
				"alias": "inlineMs",
				"monitoringDomainId": "7afd3d9c-bdcc-49a1-bf08-62914f785de2",
				"monitoringDomainAlias": "inline-domain",
				"status": "deploymentSuccess",
				"monitoringSessionStatusByConnection": [{
					"connId": "22b6a826-4003-4042-b6eb-4919ee9a3bc1",
					"connAlias": "ApplianceVPC",
					"uctVFilteringEnabled": false,
					"platform": "aws",
					"alias": "inlineMs",
					"deploymentStartTime": 1790244844514,
					"deploymentEndTime": 1790245516412,
					"operation": "deploy",
					"deploymentStatus": "deploymentSuccess",
					"numTargetsDeployedSuccess": 0,
					"numTargetsDeployedFailure": 0,
					"numVseriesDeployedSuccess": 4,
					"numVseriesDeployedFailure": 0,
					"numTargetsUndeployedSuccess": 0,
					"numTargetsUndeployedFailure": 0,
					"numVseriesUndeployedSuccess": 0,
					"numVseriesUndeployedFailure": 0,
					"targetsDeployedFailure": [],
					"vseriesDeployedSuccess": [{
						"id": "7c31348f88f252aeda6d30c0361301df94d05c98382d0ba0abd63fdf8082609e",
						"name": "V-series_Tier2",
						"ipAddress": "32.188.197.92"
					}],
					"vseriesDeployedFailure": [],
					"targetsUndeployedFailure": [],
					"vseriesUndeployedFailure": [],
					"targetsAndNodesSynced": [{
						"id": "7c31348f88f252aeda6d30c0361301df94d05c98382d0ba0abd63fdf8082609e",
						"name": "V-series_Tier2",
						"ipAddress": "32.188.197.92"
					}],
					"numOfUnlicensedNics": 0,
					"numOfUnlicensedTargets": 0,
					"monSessionUnlicensedNics": [],
					"failureMessages": [],
					"numberOfHealthyVSeriesMonitoringSessions": 4,
					"totalVseriesMonitoringSessions": 4,
					"numberOfHealthyTargetMonitoringSessions": 0,
					"totalTargetMonitoringSessions": 0,
					"displayNumTargets": false
				}]
			},
			"monitoringSessionIds": ["2b38d60a-ade0-4c1f-a709-0fc265116faf", "013b43e3-a9b8-4af2-a506-117f800cec6d"],
			"noOfDeploySuccessTargetSources": 0,
			"noOfDeployFailedTargetSources": 0,
			"noOfDeploySuccessVseriesNodes": 4,
			"noOfDeployFailedVseriesNodes": 0,
			"centralizedNodeConnId": "22b6a826-4003-4042-b6eb-4919ee9a3bc1",
			"sbiLoggingEnabled": false,
			"gvhttp2LoggingEnabled": false,
			"cloud5gLoggingEnabled": false,
			"uniformTrafficPolicy": true
		}]
	}`)

	if err := (&UnifiedMonitoringSessionsDataSource{}).setStateFromResponse(&data, resp); err != nil {
		t.Fatalf("unexpected error setting state: %v", err)
	}

	if data.TotalItems.ValueInt64() != 1 {
		t.Fatalf("expected total_items 1, got %d", data.TotalItems.ValueInt64())
	}
	if len(data.CloudLandingPageData) != 1 {
		t.Fatalf("expected 1 session, got %d", len(data.CloudLandingPageData))
	}

	expectedSessionID, err := commonutils.MakeTypedID(commonutils.ModuleUnifiedMonitoringSess, commonutils.TypeAWS, "f4d60951-c8d4-40ab-b1b5-b5aed946bf69")
	if err != nil {
		t.Fatalf("unexpected error building expected session id: %v", err)
	}
	if data.CloudLandingPageData[0].MonitorSessionID.ValueString() != expectedSessionID {
		t.Fatalf("expected session id %q, got %q", expectedSessionID, data.CloudLandingPageData[0].MonitorSessionID.ValueString())
	}
	if len(data.CloudLandingPageData[0].ConnectionIDs) != 1 {
		t.Fatalf("expected 1 connection id, got %d", len(data.CloudLandingPageData[0].ConnectionIDs))
	}
	if len(data.CloudLandingPageData[0].MonitoringSessionIDs) != 2 {
		t.Fatalf("expected 2 child monitoring session ids, got %d", len(data.CloudLandingPageData[0].MonitoringSessionIDs))
	}
	if len(data.CloudLandingPageData[0].MonitoringSessionStatusResponse.MonitoringSessionStatusByConnection) != 1 {
		t.Fatalf("expected 1 connection status, got %d", len(data.CloudLandingPageData[0].MonitoringSessionStatusResponse.MonitoringSessionStatusByConnection))
	}
	if len(data.CloudLandingPageData[0].MonitoringSessionStatusResponse.MonitoringSessionStatusByConnection[0].VSeriesDeployedSuccess) != 1 {
		t.Fatalf("expected 1 deployed vseries node, got %d", len(data.CloudLandingPageData[0].MonitoringSessionStatusResponse.MonitoringSessionStatusByConnection[0].VSeriesDeployedSuccess))
	}
	if len(data.CloudLandingPageData[0].VSeriesNodeIDs) != 2 {
		t.Fatalf("expected 2 vseries node ids, got %d", len(data.CloudLandingPageData[0].VSeriesNodeIDs))
	}
	if !data.CloudLandingPageData[0].UniformTrafficPolicy.ValueBool() {
		t.Fatal("expected uniform_traffic_policy to be true")
	}
}

func TestUnifiedMonitoringSessionsSchema(t *testing.T) {
	var resp datasource.SchemaResponse
	(&UnifiedMonitoringSessionsDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if _, ok := resp.Schema.Attributes["platform"].(schema.StringAttribute); !ok {
		t.Fatal("expected platform attribute")
	}
	if _, ok := resp.Schema.Attributes["cloud_landing_page_data"].(schema.ListNestedAttribute); !ok {
		t.Fatal("expected cloud_landing_page_data attribute")
	}
	if _, ok := resp.Schema.Attributes["total_items"].(schema.Int64Attribute); !ok {
		t.Fatal("expected total_items attribute")
	}
}

func stringValueForTest(value string) types.String {
	return types.StringValue(value)
}
