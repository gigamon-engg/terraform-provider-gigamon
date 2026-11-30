package commonresources

import (
	"context"
	"fmt"
	"strings"
	"terraform-provider-gigamon/internal/fmclient"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestAWSMonitoringDomainSchemaRequiresReplacementForImmutableFields(t *testing.T) {
	var resp resource.SchemaResponse
	(&AWSMonitoringDomain{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)

	userLaunched, ok := resp.Schema.Attributes["user_launched"].(schema.BoolAttribute)
	if !ok {
		t.Fatal("expected user_launched to be a bool attribute")
	}
	if !hasRequiresReplaceBoolModifier(userLaunched.PlanModifiers) {
		t.Fatal("expected user_launched to require replacement")
	}

	connections, ok := resp.Schema.Attributes["connections"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatal("expected connections to be a list nested attribute")
	}

	regionName, ok := connections.NestedObject.Attributes["region_name"].(schema.StringAttribute)
	if !ok {
		t.Fatal("expected region_name to be a string attribute")
	}
	if !hasRequiresReplaceStringModifier(regionName.PlanModifiers) {
		t.Fatal("expected region_name to require replacement")
	}

	credentialID, ok := connections.NestedObject.Attributes["credential_id"].(schema.StringAttribute)
	if !ok {
		t.Fatal("expected credential_id to be a string attribute")
	}
	if !hasRequiresReplaceStringModifier(credentialID.PlanModifiers) {
		t.Fatal("expected credential_id to require replacement")
	}

	dualStackPreferIPv6, ok := resp.Schema.Attributes["dual_stack_prefer_ipv6"].(schema.BoolAttribute)
	if !ok {
		t.Fatal("expected dual_stack_prefer_ipv6 to be a bool attribute")
	}
	if !hasRequiresReplaceBoolModifier(dualStackPreferIPv6.PlanModifiers) {
		t.Fatal("expected dual_stack_prefer_ipv6 to require replacement")
	}
}

func hasRequiresReplaceBoolModifier(modifiers []planmodifier.Bool) bool {
	for _, modifier := range modifiers {
		if strings.Contains(strings.ToLower(fmt.Sprintf("%T", modifier)), "requiresreplace") {
			return true
		}
	}
	return false
}

func hasRequiresReplaceStringModifier(modifiers []planmodifier.String) bool {
	for _, modifier := range modifiers {
		if strings.Contains(strings.ToLower(fmt.Sprintf("%T", modifier)), "requiresreplace") {
			return true
		}
	}
	return false
}

func TestValidateAWSMonitoringDomainConfigRejectsNonInlineTappingMethod(t *testing.T) {
	data := validAWSMonitoringDomainTestModel()
	data.TappingMethod = types.StringValue("uctv")

	if err := validateAWSMonitoringDomainConfig(data, false); err == nil {
		t.Fatal("expected non-inline tapping_method to be rejected")
	}
}

func TestValidateAWSMonitoringDomainConfigRejectsFalseLoadBalancer(t *testing.T) {
	data := validAWSMonitoringDomainTestModel()
	data.UseLoadBalancer = types.BoolValue(false)

	if err := validateAWSMonitoringDomainConfig(data, false); err == nil {
		t.Fatal("expected false use_load_balancer to be rejected")
	}
}



func TestValidateAWSMonitoringDomainConfigAllowsUnknownVPCFieldsInConfig(t *testing.T) {
	data := validAWSMonitoringDomainTestModel()
	data.Connections[0].VPCs[0].OwnerID = types.StringUnknown()
	data.Connections[0].VPCs[0].ID = types.StringUnknown()
	data.Connections[0].VPCs[0].Name = types.StringUnknown()

	if err := validateAWSMonitoringDomainConfig(data, true); err != nil {
		t.Fatalf("expected unknown VPC fields to be allowed during config validation: %v", err)
	}
}

func TestExtractAWSMonitoringDomainIDFromLocationHeader(t *testing.T) {
	location := "https://10.114.50.15/api/v1.3/cloud/aws/visibilityDomain/2a8e9139-12b3-4835-ac7b-2b3dece64f9f"
	id := extractAWSMonitoringDomainIDFromLocation(location)
	if id != "2a8e9139-12b3-4835-ac7b-2b3dece64f9f" {
		t.Fatalf("expected parsed location id, got %q", id)
	}
}

func TestIsDeletedAWSMonitoringDomainError(t *testing.T) {
	if !isDeletedAWSMonitoringDomainError(fmclient.NewFMError(400, "cdf9d864-200d-4d08-864c-82b38964509b is an invalid monitoring domain id", nil)) {
		t.Fatal("expected invalid monitoring-domain-id response to be treated as deleted")
	}
	if isDeletedAWSMonitoringDomainError(fmclient.NewFMError(500, "some other error", nil)) {
		t.Fatal("expected unrelated FM errors to remain errors")
	}
}

func TestBuildAWSMonitoringDomainPayloadNormalizesTypedCredentialID(t *testing.T) {
	data := validAWSMonitoringDomainTestModel()
	data.Connections[0].ID = types.StringValue("connection::aws::5fd4858d-739f-4a63-9029-97f140f80855")
	data.Connections[0].CredentialID = types.StringValue("awsCredential::aws::6a9fa1b74f5e79b1dec810ce")
	data.UsePublicIPForNotifications = types.BoolValue(true)
	data.UserLaunched = types.BoolValue(false)

	payload, err := buildAWSMonitoringDomainPayload(data, true)
	if err != nil {
		t.Fatalf("unexpected error building payload: %v", err)
	}

	if payload.Connections[0].CredentialID != "6a9fa1b74f5e79b1dec810ce" {
		t.Fatalf("expected raw credential id, got %q", payload.Connections[0].CredentialID)
	}
	if payload.Connections[0].ID != "5fd4858d-739f-4a63-9029-97f140f80855" {
		t.Fatalf("expected raw connection id, got %q", payload.Connections[0].ID)
	}
	if payload.UsePublicIPForNotifications == nil || !*payload.UsePublicIPForNotifications {
		t.Fatal("expected usePublicIpForNotifications to be included in payload")
	}
	if !payload.UseLoadBalancer {
		t.Fatal("expected useLoadBalancer to default to true")
	}
}

func TestBuildAWSMonitoringDomainPayloadOmitsPublicIPWhenUserLaunched(t *testing.T) {
	data := validAWSMonitoringDomainTestModel()
	data.UserLaunched = types.BoolValue(true)
	data.UsePublicIPForNotifications = types.BoolNull()

	payload, err := buildAWSMonitoringDomainPayload(data, true)
	if err != nil {
		t.Fatalf("unexpected error building payload: %v", err)
	}

	if payload.UsePublicIPForNotifications != nil {
		t.Fatal("expected usePublicIpForNotifications to be omitted when user_launched is true")
	}
}

func TestSetStateFromResponsePreservesConfiguredCredentialID(t *testing.T) {
	data := validAWSMonitoringDomainTestModel()
	data.Connections[0].CredentialID = types.StringValue("awsCredential::aws::6a9fa1b74f5e79b1dec810ce")

	resp := []byte(`{"awsVisibilityDomain":{"id":"b63a0c7a-26df-45e3-a4d8-d766ec7d2a2a","name":"md_inline_01","tappingMethod":"inline","userLaunched":true,"useLoadBalancer":true,"usePublicIpForNotifications":false,"dualStackPreferIPv6":false,"connections":[{"alias":"conn_1","regionName":"us-west-2","credentialId":"6a9fa1b74f5e79b1dec810ce","vpcs":[{"ownerId":"244919184467","id":"vpc-0b6be93911e1bde74","name":"source-sriram-vpc"}]}]}}`)

	if err := (&AWSMonitoringDomain{}).setStateFromResponse(&data, resp); err != nil {
		t.Fatalf("unexpected error setting state: %v", err)
	}

	if data.Connections[0].CredentialID.ValueString() != "awsCredential::aws::6a9fa1b74f5e79b1dec810ce" {
		t.Fatalf("expected configured credential id to be preserved, got %q", data.Connections[0].CredentialID.ValueString())
	}
	if data.UserLaunched.IsNull() || !data.UserLaunched.ValueBool() {
		t.Fatalf("expected user_launched to be preserved as true, got %v", data.UserLaunched)
	}
}

func TestSetStateFromResponsePreservesConfiguredVPCOrder(t *testing.T) {
	data := AWSMonitoringDomainModel{
		Connections: []AWSMonitoringDomainConnectionModel{
			{
				Alias:        types.StringValue("conn_1"),
				RegionName:   types.StringValue("us-west-2"),
				CredentialID: types.StringValue("awsCredential::aws::6a9fa1b74f5e79b1dec810ce"),
				VPCs: []AWSMonitoringDomainVPCModel{
					{
						OwnerID: types.StringValue("244919184467"),
						ID:      types.StringValue("vpc-014abd2893bda1141"),
						Name:    types.StringValue("Sriram-VPC"),
					},
					{
						OwnerID: types.StringValue("244919184467"),
						ID:      types.StringValue("vpc-0dc84a63a4b3fe739"),
						Name:    types.StringValue("radhika-vpc-1"),
					},
				},
			},
		},
	}

	resp := []byte(`{"awsVisibilityDomain":{"id":"b63a0c7a-26df-45e3-a4d8-d766ec7d2a2a","name":"md_inline_01","tappingMethod":"inline","userLaunched":true,"useLoadBalancer":true,"usePublicIpForNotifications":false,"dualStackPreferIPv6":false,"connections":[{"alias":"conn_1","regionName":"us-west-2","credentialId":"6a9fa1b74f5e79b1dec810ce","vpcs":[{"ownerId":"244919184467","id":"vpc-0dc84a63a4b3fe739","name":"radhika-vpc-1"},{"ownerId":"244919184467","id":"vpc-014abd2893bda1141","name":"Sriram-VPC"}]}]}}`)

	if err := (&AWSMonitoringDomain{}).setStateFromResponse(&data, resp); err != nil {
		t.Fatalf("unexpected error setting state: %v", err)
	}

	if got := data.Connections[0].VPCs[0].ID.ValueString(); got != "vpc-014abd2893bda1141" {
		t.Fatalf("expected first VPC id to preserve configured order, got %q", got)
	}
	if got := data.Connections[0].VPCs[1].ID.ValueString(); got != "vpc-0dc84a63a4b3fe739" {
		t.Fatalf("expected second VPC id to preserve configured order, got %q", got)
	}
	if got := data.Connections[0].VPCs[0].Name.ValueString(); got != "Sriram-VPC" {
		t.Fatalf("expected first VPC name to preserve configured order, got %q", got)
	}
	if got := data.Connections[0].VPCs[1].Name.ValueString(); got != "radhika-vpc-1" {
		t.Fatalf("expected second VPC name to preserve configured order, got %q", got)
	}
}

func TestExtractAWSMonitoringDomainID(t *testing.T) {
	testCases := []struct {
		name     string
		payload  string
		expected string
	}{
		{
			name:     "top-level id",
			payload:  `{"id":"abc123"}`,
			expected: "abc123",
		},
		{
			name:     "nested awsVisibilityDomain",
			payload:  `{"awsVisibilityDomain":{"id":"def456"}}`,
			expected: "def456",
		},
		{
			name:     "single-item list",
			payload:  `{"awsVisibilityDomains":[{"id":"ghi789"}]}`,
			expected: "ghi789",
		},
		{
			name:     "empty body",
			payload:  "",
			expected: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := extractAWSMonitoringDomainID([]byte(tc.payload))
			if actual != tc.expected {
				t.Fatalf("expected %q, got %q", tc.expected, actual)
			}
		})
	}
}

func validAWSMonitoringDomainTestModel() AWSMonitoringDomainModel {
	return AWSMonitoringDomainModel{
		Name:          types.StringValue("md_inline_01"),
		TappingMethod: types.StringValue("inline"),
		Connections: []AWSMonitoringDomainConnectionModel{
			{
				Alias:        types.StringValue("conn_1"),
				RegionName:   types.StringValue("us-west-2"),
				CredentialID: types.StringValue("6a9fa1b74f5e79b1dec810ce"),
				VPCs: []AWSMonitoringDomainVPCModel{
					{
						OwnerID: types.StringValue("244919184467"),
						ID:      types.StringValue("vpc-0b6be93911e1bde74"),
						Name:    types.StringValue("source-sriram-vpc"),
					},
				},
			},
		},
	}
}
