package commonresources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"terraform-provider-gigamon/internal/fmclient"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestAzureNodeGroupConfigSchemaRequiresReplacementForMonitoringDomainID(t *testing.T) {
	var resp resource.SchemaResponse
	(&AzureNodeGroupConfig{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)

	monitoringDomainID, ok := resp.Schema.Attributes["monitoring_domain_id"].(schema.StringAttribute)
	if !ok {
		t.Fatal("expected monitoring_domain_id to be a string attribute")
	}
	if !hasRequiresReplaceStringModifier(monitoringDomainID.PlanModifiers) {
		t.Fatal("expected monitoring_domain_id to require replacement")
	}
}

func TestIsDeletedAzureNodeGroupConfigError(t *testing.T) {
	if !isDeletedAzureNodeGroupConfigError(fmclient.NewFMError(400, "6aa0b78e-9f38-4a6a-b4d7-7f9c3c4f4c2a is an invalid monitoring domain id", nil)) {
		t.Fatal("expected invalid monitoring-domain-id response to be treated as deleted")
	}
	if isDeletedAzureNodeGroupConfigError(fmclient.NewFMError(500, "some other error", nil)) {
		t.Fatal("expected unrelated FM errors to remain errors")
	}
}

func TestValidateAzureNodeGroupConfigRequiresExactlyOneInlineNodeGroup(t *testing.T) {
	data := AzureNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::azure::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerID:     types.StringValue("/subscriptions/123/resourceGroups/example/providers/Microsoft.Network/loadBalancers/example"),
		ConnectionID:       types.StringValue("connection::azure::22222222-2222-2222-2222-222222222222"),
		ResourceGroupName:  types.StringValue("example-rg"),
		ResourceGroupID:    types.StringValue("/subscriptions/123/resourceGroups/example-rg"),
		NodeGroups: []AzureNodeGroupConfigNodeGroup{
			{
				Alias:                      types.StringValue("group-a"),
				VirtualMachineScaleSetName: types.StringValue("vmss-a"),
				VirtualMachineScaleSetID:   types.StringValue("/subscriptions/123/resourceGroups/example-rg/providers/Microsoft.Compute/virtualMachineScaleSets/vmss-a"),
				Inline:                     types.BoolValue(false),
			},
			{
				Alias:                      types.StringValue("group-b"),
				VirtualMachineScaleSetName: types.StringValue("vmss-b"),
				VirtualMachineScaleSetID:   types.StringValue("/subscriptions/123/resourceGroups/example-rg/providers/Microsoft.Compute/virtualMachineScaleSets/vmss-b"),
				Inline:                     types.BoolValue(false),
			},
		},
	}

	err := validateAzureNodeGroupConfig(data, false)
	if err == nil || err.Error() != "node_groups must contain exactly one node group with inline set to true" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBuildAzureNodeGroupConfigCreatePayloadNormalizesTypedIDs(t *testing.T) {
	data := AzureNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::azure::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerID:     types.StringValue("/subscriptions/123/resourceGroups/example/providers/Microsoft.Network/loadBalancers/example"),
		ConnectionID:       types.StringValue("connection::azure::22222222-2222-2222-2222-222222222222"),
		ResourceGroupName:  types.StringValue("example-rg"),
		ResourceGroupID:    types.StringValue("/subscriptions/123/resourceGroups/example-rg"),
		NodeGroups: []AzureNodeGroupConfigNodeGroup{
			{
				Alias:                      types.StringValue("group-a"),
				VirtualMachineScaleSetName: types.StringValue("vmss-a"),
				VirtualMachineScaleSetID:   types.StringValue("/subscriptions/123/resourceGroups/example-rg/providers/Microsoft.Compute/virtualMachineScaleSets/vmss-a"),
				Inline:                     types.BoolValue(true),
			},
		},
	}

	rawMDID, payload, err := buildAzureNodeGroupConfigCreatePayload(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rawMDID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected monitoring domain id: %s", rawMDID)
	}
	if payload.ConnectionID != "22222222-2222-2222-2222-222222222222" {
		t.Fatalf("unexpected connection id: %s", payload.ConnectionID)
	}
	if len(payload.NodeGroups) != 1 || !payload.NodeGroups[0].Inline {
		t.Fatalf("unexpected node groups: %#v", payload.NodeGroups)
	}
}

func TestBuildAzureNodeGroupConfigPatchPayloadPreservesExistingIDs(t *testing.T) {
	data := AzureNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::azure::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerID:     types.StringValue("/subscriptions/123/resourceGroups/example/providers/Microsoft.Network/loadBalancers/example"),
		ConnectionID:       types.StringValue("connection::azure::22222222-2222-2222-2222-222222222222"),
		ResourceGroupName:  types.StringValue("example-rg"),
		ResourceGroupID:    types.StringValue("/subscriptions/123/resourceGroups/example-rg"),
		NodeGroups: []AzureNodeGroupConfigNodeGroup{
			{
				Alias:                      types.StringValue("group-a"),
				VirtualMachineScaleSetName: types.StringValue("vmss-a"),
				VirtualMachineScaleSetID:   types.StringValue("/subscriptions/123/resourceGroups/example-rg/providers/Microsoft.Compute/virtualMachineScaleSets/vmss-a"),
				Inline:                     types.BoolValue(true),
			},
		},
	}

	existing := fmAzureNodeGroupConfig{
		ID:                 "cfg-1",
		VirtDomainID:       fmAzureNodeGroupConfigVirtDomain{Type: "azure", ID: "22222222-2222-2222-2222-222222222222"},
		MonitoringDomainID: "11111111-1111-1111-1111-111111111111",
		ConnectionID:       "22222222-2222-2222-2222-222222222222",
		NodeGroups: []fmAzureNodeGroupConfigNode{
			{
				ID:                         "node-1",
				Alias:                      "group-a",
				VirtualMachineScaleSetName: "vmss-a",
				VirtualMachineScaleSetID:   "/subscriptions/123/resourceGroups/example-rg/providers/Microsoft.Compute/virtualMachineScaleSets/vmss-a",
				Inline:                     true,
			},
		},
	}

	payload, err := buildAzureNodeGroupConfigPatchPayload(data, "11111111-1111-1111-1111-111111111111", existing)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if payload.ID != "cfg-1" {
		t.Fatalf("unexpected config id: %s", payload.ID)
	}
	if payload.VirtDomainID.ID != "22222222-2222-2222-2222-222222222222" {
		t.Fatalf("unexpected virtDomainId id: %s", payload.VirtDomainID.ID)
	}
	if len(payload.NodeGroups) != 1 || payload.NodeGroups[0].ID != "node-1" {
		t.Fatalf("unexpected node group ids: %#v", payload.NodeGroups)
	}
}

func TestIsAzureNodeGroupConfigAlreadyExistsError(t *testing.T) {
	err := fmclient.NewFMError(fmclient.RequestConflict, "Node group spec already exists for monitoring domain Id 11111111-1111-1111-1111-111111111111", nil)
	if !isAzureNodeGroupConfigAlreadyExistsError(err) {
		t.Fatalf("expected already-exists conflict to be detected")
	}
}

func TestParseAzureNodeGroupConfigResponseSupportsAzureNodeGroupSpecWrapper(t *testing.T) {
	resp := []byte(`{
		"azureNodeGroupSpec": {
			"id": "49719899-6024-41d2-8610-cd0d5ebe2467",
			"virtDomainId": {
				"type": "azure",
				"id": "8bc3acb0-0766-4c42-9274-59f5aaad93ae"
			},
			"loadBalancerName": "engg_gwlb",
			"loadBalancerId": "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Network/loadBalancers/engg_gwlb",
			"monitoringDomainId": "d4c906f7-0fa7-469f-baed-7b9fd1a61ca5",
			"connectionId": "8bc3acb0-0766-4c42-9274-59f5aaad93ae",
			"nodeGroups": [{
				"id": "2a93deb9-c71b-4019-a9cb-cae86d537c70",
				"alias": "tier1_ng",
				"virtualMachineScaleSetName": "VSeries-tier1-vmss",
				"virtualMachineScaleSetId": "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Compute/virtualMachineScaleSets/VSeries-tier1-vmss",
				"inline": true
			}],
			"resourceGroupName": "Auto-RG3-d168",
			"resourceGroupId": "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168"
		}
	}`)

	parsed, err := parseAzureNodeGroupConfigResponse(resp)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if parsed.LoadBalancerName != "engg_gwlb" {
		t.Fatalf("unexpected load balancer name: %s", parsed.LoadBalancerName)
	}
	if len(parsed.NodeGroups) != 1 || !parsed.NodeGroups[0].Inline {
		t.Fatalf("unexpected node groups: %#v", parsed.NodeGroups)
	}
}

func TestSetAzureNodeGroupConfigStateUsesTypedConnectionID(t *testing.T) {
	data := &AzureNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::azure::11111111-1111-1111-1111-111111111111"),
		ConnectionID:       types.StringValue("connection::azure::22222222-2222-2222-2222-222222222222"),
	}
	resp := []byte(`{
		"azureNodeGroupSpec": {
			"loadBalancerName": "engg_gwlb",
			"loadBalancerId": "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Network/loadBalancers/engg_gwlb",
			"connectionId": "22222222-2222-2222-2222-222222222222",
			"nodeGroups": [{
				"alias": "tier1_ng",
				"virtualMachineScaleSetName": "VSeries-tier1-vmss",
				"virtualMachineScaleSetId": "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Compute/virtualMachineScaleSets/VSeries-tier1-vmss",
				"inline": true
			}],
			"resourceGroupName": "Auto-RG3-d168",
			"resourceGroupId": "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168"
		}
	}`)

	if err := setAzureNodeGroupConfigState(data, "11111111-1111-1111-1111-111111111111", resp); err != nil {
		t.Fatalf("unexpected state error: %v", err)
	}
	if data.ConnectionID.ValueString() != "connection::azure::22222222-2222-2222-2222-222222222222" {
		t.Fatalf("unexpected connection id in state: %s", data.ConnectionID.ValueString())
	}
}

func TestSetAzureNodeGroupConfigStateTrimsWhitespace(t *testing.T) {
	data := &AzureNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::azure::11111111-1111-1111-1111-111111111111"),
	}
	resp := []byte(`{
		"azureNodeGroupSpec": {
			"loadBalancerName": " engg_gwlb ",
			"loadBalancerId": " /subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Network/loadBalancers/engg_gwlb ",
			"connectionId": " 22222222-2222-2222-2222-222222222222 ",
			"nodeGroups": [{
				"alias": " tier1_ng ",
				"virtualMachineScaleSetName": " VSeries-tier1-vmss ",
				"virtualMachineScaleSetId": " /subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Compute/virtualMachineScaleSets/VSeries-tier1-vmss ",
				"inline": true
			}],
			"resourceGroupName": "Auto-RG3-d168 ",
			"resourceGroupId": "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168 "
		}
	}`)

	if err := setAzureNodeGroupConfigState(data, "11111111-1111-1111-1111-111111111111", resp); err != nil {
		t.Fatalf("unexpected state error: %v", err)
	}
	if data.ResourceGroupName.ValueString() != "Auto-RG3-d168" {
		t.Fatalf("unexpected trimmed resource group name: %q", data.ResourceGroupName.ValueString())
	}
	if data.ResourceGroupID.ValueString() != "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168" {
		t.Fatalf("unexpected trimmed resource group id: %q", data.ResourceGroupID.ValueString())
	}
	if data.LoadBalancerName.ValueString() != "engg_gwlb" {
		t.Fatalf("unexpected trimmed load balancer name: %q", data.LoadBalancerName.ValueString())
	}
	if len(data.NodeGroups) != 1 || data.NodeGroups[0].Alias.ValueString() != "tier1_ng" {
		t.Fatalf("unexpected trimmed node groups: %#v", data.NodeGroups)
	}
}

func TestAzureNodeGroupConfigDeleteRequiresNodeGroupUnregister(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/terraform/version/") {
			_, _ = w.Write([]byte(`{"compatible":true}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"azureNodeGroupSpec": map[string]any{
				"loadBalancerName": "lb-name",
				"loadBalancerId":   "/subscriptions/123/resourceGroups/example/providers/Microsoft.Network/loadBalancers/example",
				"connectionId":     "22222222-2222-2222-2222-222222222222",
				"resourceGroupName": "example-rg",
				"resourceGroupId":   "/subscriptions/123/resourceGroups/example-rg",
				"nodeGroups": []map[string]any{{
					"alias":                      "group-a",
					"virtualMachineScaleSetName": "vmss-a",
					"virtualMachineScaleSetId":   "/subscriptions/123/resourceGroups/example-rg/providers/Microsoft.Compute/virtualMachineScaleSets/vmss-a",
					"inline":                     true,
				}},
			},
		})
	}))
	defer server.Close()

	client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.9")
	if err != nil {
		t.Fatal(err)
	}

	resourceInst := &AzureNodeGroupConfig{fmClient: client}
	var schemaResp resource.SchemaResponse
	resourceInst.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	model := AzureNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::azure::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerID:     types.StringValue("/subscriptions/123/resourceGroups/example/providers/Microsoft.Network/loadBalancers/example"),
		ConnectionID:       types.StringValue("connection::azure::22222222-2222-2222-2222-222222222222"),
		ResourceGroupName:  types.StringValue("example-rg"),
		ResourceGroupID:    types.StringValue("/subscriptions/123/resourceGroups/example-rg"),
		NodeGroups: []AzureNodeGroupConfigNodeGroup{{
			Alias:                      types.StringValue("group-a"),
			VirtualMachineScaleSetName: types.StringValue("vmss-a"),
			VirtualMachineScaleSetID:   types.StringValue("/subscriptions/123/resourceGroups/example-rg/providers/Microsoft.Compute/virtualMachineScaleSets/vmss-a"),
			Inline:                     types.BoolValue(true),
		}},
	}
	if diagnostics := state.Set(ctx, &model); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}

	resp := resource.DeleteResponse{State: state}
	resourceInst.Delete(ctx, resource.DeleteRequest{State: state}, &resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected delete to fail while node groups remain attached")
	}
	if got := resp.Diagnostics[0].Summary(); !strings.Contains(got, "Delete operation can be done only after unregistering node group") && !strings.Contains(got, "Unregister the node group from the load balancer") {
		t.Fatalf("unexpected delete diagnostic: %q", got)
	}
}

func TestAzureNodeGroupConfigDeleteRemovesStateWithoutDeleteCallWhenNoNodeGroups(t *testing.T) {
	ctx := context.Background()
	deleteCalls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/terraform/version/") {
			_, _ = w.Write([]byte(`{"compatible":true}`))
			return
		}
		if r.Method == http.MethodDelete {
			deleteCalls++
			w.WriteHeader(http.StatusOK)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"azureNodeGroupSpec": map[string]any{
				"loadBalancerName": "lb-name",
				"loadBalancerId":   "/subscriptions/123/resourceGroups/example/providers/Microsoft.Network/loadBalancers/example",
				"connectionId":     "22222222-2222-2222-2222-222222222222",
				"resourceGroupName": "example-rg",
				"resourceGroupId":   "/subscriptions/123/resourceGroups/example-rg",
				"nodeGroups":       []any{},
			},
		})
	}))
	defer server.Close()

	client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.9")
	if err != nil {
		t.Fatal(err)
	}

	resourceInst := &AzureNodeGroupConfig{fmClient: client}
	var schemaResp resource.SchemaResponse
	resourceInst.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	model := AzureNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::azure::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerID:     types.StringValue("/subscriptions/123/resourceGroups/example/providers/Microsoft.Network/loadBalancers/example"),
		ConnectionID:       types.StringValue("connection::azure::22222222-2222-2222-2222-222222222222"),
		ResourceGroupName:  types.StringValue("example-rg"),
		ResourceGroupID:    types.StringValue("/subscriptions/123/resourceGroups/example-rg"),
		NodeGroups:         []AzureNodeGroupConfigNodeGroup{},
	}
	if diagnostics := state.Set(ctx, &model); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}

	resp := resource.DeleteResponse{State: state}
	resourceInst.Delete(ctx, resource.DeleteRequest{State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("expected no delete diagnostic when no node groups remain: %v", resp.Diagnostics)
	}
	if deleteCalls != 0 {
		t.Fatalf("did not expect delete API to be called when no node groups remain, got %d calls", deleteCalls)
	}
}
