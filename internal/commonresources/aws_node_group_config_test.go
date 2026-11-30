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

func TestAWSNodeGroupConfigSchemaRequiresReplacementForMonitoringDomainID(t *testing.T) {
	var resp resource.SchemaResponse
	(&AWSNodeGroupConfig{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)

	monitoringDomainID, ok := resp.Schema.Attributes["monitoring_domain_id"].(schema.StringAttribute)
	if !ok {
		t.Fatal("expected monitoring_domain_id to be a string attribute")
	}
	if !hasRequiresReplaceStringModifier(monitoringDomainID.PlanModifiers) {
		t.Fatal("expected monitoring_domain_id to require replacement")
	}
}

func TestIsDeletedAWSNodeGroupConfigError(t *testing.T) {
	if !isDeletedAWSNodeGroupConfigError(fmclient.NewFMError(400, "c56efc6a-9b63-49ce-874c-4e0ba1d3614e is an invalid monitoring domain id", nil)) {
		t.Fatal("expected invalid monitoring-domain-id response to be treated as deleted")
	}
	if isDeletedAWSNodeGroupConfigError(fmclient.NewFMError(500, "some other error", nil)) {
		t.Fatal("expected unrelated FM errors to remain errors")
	}
}

func TestValidateAWSNodeGroupConfigRequiresExactlyOneInlineNodeGroup(t *testing.T) {
	data := AWSNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::aws::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerArn:    types.StringValue("arn:aws:elasticloadbalancing:us-west-2:123456789012:loadbalancer/net/example/123"),
		ConnectionID:       types.StringValue("connection::aws::22222222-2222-2222-2222-222222222222"),
		NodeGroups: []AWSNodeGroupConfigNodeGroup{
			{
				Alias:                types.StringValue("group-a"),
				AutoScalingGroupName: types.StringValue("asg-a"),
				AutoScalingGroupArn:  types.StringValue("arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/asg-a"),
				Inline:               types.BoolValue(false),
			},
			{
				Alias:                types.StringValue("group-b"),
				AutoScalingGroupName: types.StringValue("asg-b"),
				AutoScalingGroupArn:  types.StringValue("arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/asg-b"),
				Inline:               types.BoolValue(false),
			},
		},
	}

	err := validateAWSNodeGroupConfig(data, false)
	if err == nil || err.Error() != "node_groups must contain exactly one node group with inline set to true" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBuildAWSNodeGroupConfigPayloadNormalizesTypedIDs(t *testing.T) {
	data := AWSNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::aws::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerArn:    types.StringValue("arn:aws:elasticloadbalancing:us-west-2:123456789012:loadbalancer/net/example/123"),
		ConnectionID:       types.StringValue("connection::aws::22222222-2222-2222-2222-222222222222"),
		NodeGroups: []AWSNodeGroupConfigNodeGroup{
			{
				Alias:                types.StringValue("group-a"),
				AutoScalingGroupName: types.StringValue("asg-a"),
				AutoScalingGroupArn:  types.StringValue("arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/asg-a"),
				Inline:               types.BoolValue(true),
			},
		},
	}

	rawMDID, payload, err := buildAWSNodeGroupConfigPayload(data)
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

func TestBuildAWSNodeGroupConfigPatchPayloadPreservesExistingIDs(t *testing.T) {
	data := AWSNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::aws::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerArn:    types.StringValue("arn:aws:elasticloadbalancing:us-west-2:123456789012:loadbalancer/net/example/123"),
		ConnectionID:       types.StringValue("connection::aws::22222222-2222-2222-2222-222222222222"),
		NodeGroups: []AWSNodeGroupConfigNodeGroup{
			{
				Alias:                types.StringValue("IN-node-100"),
				AutoScalingGroupName: types.StringValue("asg-a"),
				AutoScalingGroupArn:  types.StringValue("arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/asg-a"),
				Inline:               types.BoolValue(true),
			},
		},
	}

	existing := fmAWSNodeGroupConfig{
		ID:                 "cfg-1",
		MonitoringDomainID: "11111111-1111-1111-1111-111111111111",
		ConnectionID:       "22222222-2222-2222-2222-222222222222",
		NodeGroups: []fmAWSNodeGroupConfigNode{
			{
				ID:                   "node-1",
				Alias:                "IN-node-1",
				AutoScalingGroupName: "asg-a",
				AutoScalingGroupArn:  "arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/asg-a",
				Inline:               true,
			},
		},
	}

	payload, err := buildAWSNodeGroupConfigPatchPayload(data, "11111111-1111-1111-1111-111111111111", existing)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if payload.ID != "cfg-1" {
		t.Fatalf("unexpected config id: %s", payload.ID)
	}
	if len(payload.NodeGroups) != 1 || payload.NodeGroups[0].ID != "node-1" {
		t.Fatalf("unexpected node group ids: %#v", payload.NodeGroups)
	}
}

func TestIsAWSNodeGroupConfigAlreadyExistsError(t *testing.T) {
	err := fmclient.NewFMError(fmclient.RequestConflict, "Node group spec already exists for monitoring domain Id 11111111-1111-1111-1111-111111111111", nil)
	if !isAWSNodeGroupConfigAlreadyExistsError(err) {
		t.Fatalf("expected already-exists conflict to be detected")
	}
}

func TestParseAWSNodeGroupConfigResponseSupportsAWSNodeGroupSpecWrapper(t *testing.T) {
	resp := []byte(`{
		"awsNodeGroupSpec": {
			"loadBalancerName": "mustaq-GWLB-inline-auto-mustaq",
			"loadBalancerArn": "arn:aws:elasticloadbalancing:us-west-2:244919184467:loadbalancer/gwy/mustaq-GWLB-inline-auto-mustaq/cd7062aa30c0793c",
			"connectionId": "93012196-a4e0-4578-9e9d-d0aefbb3ff04",
			"nodeGroups": [{
				"alias": "IN-node-1",
				"autoScalingGroupName": "mustaq-inline-ASG-auto-mustaq",
				"autoScalingGroupArn": "arn:aws:autoscaling:us-west-2:244919184467:autoScalingGroup:6ac70588-bb85-40f0-a246-665fb610b359:autoScalingGroupName/mustaq-inline-ASG-auto-mustaq",
				"inline": true
			}]
		}
	}`)

	parsed, err := parseAWSNodeGroupConfigResponse(resp)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if parsed.LoadBalancerName != "mustaq-GWLB-inline-auto-mustaq" {
		t.Fatalf("unexpected load balancer name: %s", parsed.LoadBalancerName)
	}
	if len(parsed.NodeGroups) != 1 || !parsed.NodeGroups[0].Inline {
		t.Fatalf("unexpected node groups: %#v", parsed.NodeGroups)
	}
}

func TestSetAWSNodeGroupConfigStateUsesTypedConnectionID(t *testing.T) {
	data := &AWSNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::aws::11111111-1111-1111-1111-111111111111"),
		ConnectionID:       types.StringValue("connection::aws::22222222-2222-2222-2222-222222222222"),
	}
	resp := []byte(`{
		"awsNodeGroupSpec": {
			"loadBalancerName": "lb-name",
			"loadBalancerArn": "arn:aws:elasticloadbalancing:us-west-2:123456789012:loadbalancer/net/example/123",
			"connectionId": "22222222-2222-2222-2222-222222222222",
			"nodeGroups": [{
				"alias": "group-a",
				"autoScalingGroupName": "asg-a",
				"autoScalingGroupArn": "arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/asg-a",
				"inline": true
			}]
		}
	}`)

	if err := setAWSNodeGroupConfigState(data, "11111111-1111-1111-1111-111111111111", resp); err != nil {
		t.Fatalf("unexpected state error: %v", err)
	}
	if data.ConnectionID.ValueString() != "connection::aws::22222222-2222-2222-2222-222222222222" {
		t.Fatalf("unexpected connection id in state: %s", data.ConnectionID.ValueString())
	}
}

func TestAWSNodeGroupConfigDeleteRequiresNodeGroupUnregister(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/terraform/version/") {
			_, _ = w.Write([]byte(`{"compatible":true}`))
			return
		}
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected method %s", r.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"awsNodeGroupSpec": map[string]any{
				"loadBalancerName":   "lb-name",
				"loadBalancerArn":    "arn:aws:elasticloadbalancing:us-west-2:123456789012:loadbalancer/net/example/123",
				"connectionId":       "22222222-2222-2222-2222-222222222222",
				"nodeGroups": []map[string]any{{
					"alias":                "group-a",
					"autoScalingGroupName": "asg-a",
					"autoScalingGroupArn":  "arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/asg-a",
					"inline":               true,
				}},
			},
		})
	}))
	defer server.Close()

	client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.9")
	if err != nil {
		t.Fatal(err)
	}

	resourceInst := &AWSNodeGroupConfig{fmClient: client}
	var schemaResp resource.SchemaResponse
	resourceInst.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	model := AWSNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::aws::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerArn:    types.StringValue("arn:aws:elasticloadbalancing:us-west-2:123456789012:loadbalancer/net/example/123"),
		ConnectionID:       types.StringValue("connection::aws::22222222-2222-2222-2222-222222222222"),
		NodeGroups: []AWSNodeGroupConfigNodeGroup{{
			Alias:                types.StringValue("group-a"),
			AutoScalingGroupName: types.StringValue("asg-a"),
			AutoScalingGroupArn:  types.StringValue("arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/asg-a"),
			Inline:               types.BoolValue(true),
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

func TestAWSNodeGroupConfigDeleteRemovesStateWithoutDeleteCallWhenNoNodeGroups(t *testing.T) {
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
			"awsNodeGroupSpec": map[string]any{
				"loadBalancerName":   "lb-name",
				"loadBalancerArn":    "arn:aws:elasticloadbalancing:us-west-2:123456789012:loadbalancer/net/example/123",
				"connectionId":       "22222222-2222-2222-2222-222222222222",
				"nodeGroups":         []any{},
			},
		})
	}))
	defer server.Close()

	client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.9")
	if err != nil {
		t.Fatal(err)
	}

	resourceInst := &AWSNodeGroupConfig{fmClient: client}
	var schemaResp resource.SchemaResponse
	resourceInst.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	model := AWSNodeGroupConfigModel{
		MonitoringDomainID: types.StringValue("monitoringDomain::aws::11111111-1111-1111-1111-111111111111"),
		LoadBalancerName:   types.StringValue("lb-name"),
		LoadBalancerArn:    types.StringValue("arn:aws:elasticloadbalancing:us-west-2:123456789012:loadbalancer/net/example/123"),
		ConnectionID:       types.StringValue("connection::aws::22222222-2222-2222-2222-222222222222"),
		NodeGroups:         []AWSNodeGroupConfigNodeGroup{},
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
