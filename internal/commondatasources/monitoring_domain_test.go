package commondatasources

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"terraform-provider-gigamon/internal/commonutils"
)

func TestMonitoringDomainSetStateFromResponse(t *testing.T) {
	data := MonitoringDomainDataSourceModel{}
	resp := []byte(`{"monitoringDomain":{"id":"8c0aa3cc-1050-4edd-b447-e1e614c7ba3b","alias":"inlineMD","centralizedNodeConnId":"9e0b609c-48dd-406f-b9bf-cb78c9884baa","userLaunched":true,"useLoadBalancer":true,"uniformTrafficPolicy":true,"mtu":1500,"platform":"aws","uctVFilteringEnabled":false,"connections":[{"id":"9e0b609c-48dd-406f-b9bf-cb78c9884baa","alias":"Mustaq-vpc"}],"dualStackPreferIPv6":false}}`)

	if err := (&MonitoringDomainDataSource{}).setStateFromResponse(&data, resp); err != nil {
		t.Fatalf("unexpected error setting state: %v", err)
	}

	expectedID, err := commonutils.MakeTypedID(commonutils.ModuleMonitoringDomain, commonutils.TypeAWS, "8c0aa3cc-1050-4edd-b447-e1e614c7ba3b")
	if err != nil {
		t.Fatalf("unexpected error building expected typed id: %v", err)
	}
	if data.ID.ValueString() != expectedID {
		t.Fatalf("expected typed id %q, got %q", expectedID, data.ID.ValueString())
	}
	if data.Platform.ValueString() != "aws" {
		t.Fatalf("expected platform aws, got %q", data.Platform.ValueString())
	}
	if data.UserLaunched.IsNull() || !data.UserLaunched.ValueBool() {
		t.Fatalf("expected user_launched to be true, got %v", data.UserLaunched)
	}
	if data.CentralizedNodeConnID.IsNull() {
		t.Fatal("expected centralized_node_conn_id to be set")
	}
	if len(data.Connections) != 1 {
		t.Fatalf("expected 1 connection, got %d", len(data.Connections))
	}
	if data.Connections[0].Alias.ValueString() != "Mustaq-vpc" {
		t.Fatalf("expected connection alias Mustaq-vpc, got %q", data.Connections[0].Alias.ValueString())
	}
}

func TestMonitoringDomainSchema(t *testing.T) {
	var resp datasource.SchemaResponse
	(&MonitoringDomainDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if _, ok := resp.Schema.Attributes["id"].(schema.StringAttribute); !ok {
		t.Fatal("expected id attribute")
	}
	if _, ok := resp.Schema.Attributes["platform"].(schema.StringAttribute); !ok {
		t.Fatal("expected platform attribute")
	}
	if _, ok := resp.Schema.Attributes["connections"].(schema.ListNestedAttribute); !ok {
		t.Fatal("expected connections attribute")
	}
}