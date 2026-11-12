package commonresources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestValidateAzureMonitoringDomainConfigRequiresLoadBalancer(t *testing.T) {
	data := AzureMonitoringDomainModel{
		Name:                types.StringValue("azure-md"),
		TappingMethod:       types.StringValue("inline"),
		UseLoadBalancer:     types.BoolValue(false),
		UserLaunched:        types.BoolValue(true),
		DualStackPreferIPv6: types.BoolValue(false),
		Connections: []AzureMonitoringDomainConnectionModel{
			{
				Alias:              types.StringValue("conn-1"),
				RegionName:         types.StringValue("eastus"),
				CredentialID:       types.StringValue("azureCredential::azure::abc"),
				SubscriptionID:     types.StringValue("sub-1"),
				ResourceGroupNames: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("rg-1")}),
			},
		},
	}

	err := validateAzureMonitoringDomainConfig(data, false)
	if err == nil || err.Error() != "use_load_balancer must be true for Azure inline monitoring domains" {
		t.Fatalf("expected use_load_balancer validation error, got %v", err)
	}
}

func TestAzureMonitoringDomainReplacementPathsAllowedUpdates(t *testing.T) {
	state := testAzureMonitoringDomainModel([]testAzureConnection{{
		alias:          "conn-1",
		region:         "eastus",
		credentialID:   "azureCredential::azure::cred-1",
		subscriptionID: "sub-1",
		resourceGroups: []string{"rg-1"},
	}})

	planResourceGroupsChanged := testAzureMonitoringDomainModel([]testAzureConnection{{
		alias:          "conn-1",
		region:         "eastus",
		credentialID:   "azureCredential::azure::cred-1",
		subscriptionID: "sub-1",
		resourceGroups: []string{"rg-1", "rg-2"},
	}})

	if paths := azureMonitoringDomainReplacementPaths(state, planResourceGroupsChanged); len(paths) != 0 {
		t.Fatalf("expected no replacement for resource group updates, got %d paths", len(paths))
	}

	planConnectionAppended := testAzureMonitoringDomainModel([]testAzureConnection{
		{
			alias:          "conn-1",
			region:         "eastus",
			credentialID:   "azureCredential::azure::cred-1",
			subscriptionID: "sub-1",
			resourceGroups: []string{"rg-1"},
		},
		{
			alias:          "conn-2",
			region:         "westus2",
			credentialID:   "azureCredential::azure::cred-2",
			subscriptionID: "sub-2",
			resourceGroups: []string{"rg-3"},
		},
	})

	if paths := azureMonitoringDomainReplacementPaths(state, planConnectionAppended); len(paths) != 0 {
		t.Fatalf("expected no replacement for appended connections, got %d paths", len(paths))
	}
}

func TestAzureMonitoringDomainReplacementPathsRequireReplace(t *testing.T) {
	state := testAzureMonitoringDomainModel([]testAzureConnection{{
		id:             "connection::azure::conn-1-id",
		alias:          "conn-1",
		region:         "eastus",
		credentialID:   "azureCredential::azure::cred-1",
		subscriptionID: "sub-1",
		resourceGroups: []string{"rg-1"},
	}})

	planChangedSubscription := testAzureMonitoringDomainModel([]testAzureConnection{{
		alias:          "conn-1",
		region:         "eastus",
		credentialID:   "azureCredential::azure::cred-1",
		subscriptionID: "sub-2",
		resourceGroups: []string{"rg-1"},
	}})

	if paths := azureMonitoringDomainReplacementPaths(state, planChangedSubscription); len(paths) == 0 {
		t.Fatalf("expected replacement when existing connection identity changes")
	}

	planRemovedConnection := testAzureMonitoringDomainModel(nil)
	if paths := azureMonitoringDomainReplacementPaths(state, planRemovedConnection); len(paths) == 0 {
		t.Fatalf("expected replacement when a connection is removed")
	}
}

type testAzureConnection struct {
	id             string
	alias          string
	region         string
	credentialID   string
	subscriptionID string
	resourceGroups []string
}

func TestBuildAzureMonitoringDomainPayloadIncludesExistingConnectionID(t *testing.T) {
	model := testAzureMonitoringDomainModel([]testAzureConnection{{
		id:             "connection::azure::0b36d0c5-0a73-4bdc-b89a-8474c923aaeb",
		alias:          "conn-1",
		region:         "westus2",
		credentialID:   "azureCredential::azure::cred-1",
		subscriptionID: "sub-1",
		resourceGroups: []string{"rg-1", "rg-2"},
	}})

	payload, err := buildAzureMonitoringDomainPayload(model)
	if err != nil {
		t.Fatalf("unexpected error building payload: %v", err)
	}
	if len(payload.Connections) != 1 {
		t.Fatalf("expected exactly one connection in payload, got %d", len(payload.Connections))
	}
	if payload.Connections[0].ID != "0b36d0c5-0a73-4bdc-b89a-8474c923aaeb" {
		t.Fatalf("expected raw connection id in payload, got %q", payload.Connections[0].ID)
	}
}

func testAzureMonitoringDomainModel(connections []testAzureConnection) AzureMonitoringDomainModel {
	modelConnections := make([]AzureMonitoringDomainConnectionModel, 0, len(connections))
	for _, conn := range connections {
		values := make([]attr.Value, 0, len(conn.resourceGroups))
		for _, resourceGroup := range conn.resourceGroups {
			values = append(values, types.StringValue(resourceGroup))
		}
		modelConnections = append(modelConnections, AzureMonitoringDomainConnectionModel{
			ID:                 types.StringValue(conn.id),
			Alias:              types.StringValue(conn.alias),
			RegionName:         types.StringValue(conn.region),
			CredentialID:       types.StringValue(conn.credentialID),
			SubscriptionID:     types.StringValue(conn.subscriptionID),
			ResourceGroupNames: types.ListValueMust(types.StringType, values),
		})
	}

	return AzureMonitoringDomainModel{
		Name:                types.StringValue("azure-md"),
		TappingMethod:       types.StringValue("inline"),
		UseLoadBalancer:     types.BoolValue(true),
		UserLaunched:        types.BoolValue(true),
		DualStackPreferIPv6: types.BoolValue(false),
		Connections:         modelConnections,
	}
}
