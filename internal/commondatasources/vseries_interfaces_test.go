package commondatasources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

func TestVSeriesInterfacesReadAWS(t *testing.T) {
	ctx := context.Background()
	for _, empty := range []bool{false, true} {
		name := "registered nodes"
		if empty {
			name = "empty inventory"
		}
		t.Run(name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if strings.Contains(request.URL.Path, "/terraform/version/") {
					_, _ = writer.Write([]byte(`{"compatible":true}`))
					return
				}
				if request.Method != http.MethodGet || request.URL.Path != "/api/v1.3/cloud/aws/fabricDeployment/vseriesNodes" || request.URL.Query().Get("connId") != "conn-1" {
					t.Errorf("unexpected AWS inventory request: %s %s", request.Method, request.URL)
				}
				if empty {
					_, _ = writer.Write([]byte(`{"vseriesNodes":[]}`))
					return
				}
				_, _ = writer.Write([]byte(`{"vseriesNodes":[{"nodeId":"node-1","connId":"conn-1","platform":"aws","name":"vseries-1","mgmtIp":"10.0.0.10","interfaces":[{"name":"ens5","ipAddress":"10.0.1.10","ipv6Address":"2001:db8::10","macAddress":"00:11:22:33:44:55"},{"name":"ens6","macAddress":"00:11:22:33:44:66"}]}]}`))
			}))
			defer server.Close()
			client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.10")
			if err != nil {
				t.Fatal(err)
			}
			connID, err := commonutils.MakeTypedID(commonutils.ModuleConnection, commonutils.TypeAWS, "conn-1")
			if err != nil {
				t.Fatal(err)
			}
			dataSource := &VSeriesInterfaces{fmClient: client}
			var schemaResponse datasource.SchemaResponse
			dataSource.Schema(ctx, datasource.SchemaRequest{}, &schemaResponse)
			model := vSeriesInterfacesModel{
				ConnID: types.StringValue(connID),
				Nodes:  types.MapNull(schemaResponse.Schema.Attributes["nodes"].GetType().(types.MapType).ElemType),
			}
			state := tfsdk.State{Schema: schemaResponse.Schema}
			if diagnostics := state.Set(ctx, &model); diagnostics.HasError() {
				t.Fatal(diagnostics)
			}
			response := datasource.ReadResponse{State: state}
			dataSource.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResponse.Schema, Raw: state.Raw}}, &response)
			if response.Diagnostics.HasError() {
				t.Fatal(response.Diagnostics)
			}
			if diagnostics := response.State.Get(ctx, &model); diagnostics.HasError() {
				t.Fatal(diagnostics)
			}
			if model.ConnID.ValueString() != connID || model.Nodes.IsNull() || model.Nodes.IsUnknown() {
				t.Fatalf("unexpected data source state: %+v", model)
			}
			if empty {
				if len(model.Nodes.Elements()) != 0 {
					t.Fatal("expected a known empty nodes map")
				}
				return
			}
			if len(model.Nodes.Elements()) != 1 {
				t.Fatalf("unexpected nodes map: %v", model.Nodes)
			}
			node, ok := model.Nodes.Elements()["node-1"].(types.Object)
			if !ok {
				t.Fatal("nodes map was not keyed by FM nodeId")
			}
			attributes := node.Attributes()
			for key, expected := range map[string]attr.Value{
				"name": types.StringValue("vseries-1"), "platform": types.StringValue("aws"), "mgmt_ip": types.StringValue("10.0.0.10"),
				"interface_name_to_ipv4": types.MapValueMust(types.ListType{ElemType: types.StringType}, map[string]attr.Value{"ens5": types.ListValueMust(types.StringType, []attr.Value{types.StringValue("10.0.1.10")})}),
				"interface_name_to_ipv6": types.MapValueMust(types.ListType{ElemType: types.StringType}, map[string]attr.Value{"ens5": types.ListValueMust(types.StringType, []attr.Value{types.StringValue("2001:db8::10")})}),
				"ipv4_to_interface_name": types.MapValueMust(types.StringType, map[string]attr.Value{"10.0.1.10": types.StringValue("ens5")}),
				"ipv6_to_interface_name": types.MapValueMust(types.StringType, map[string]attr.Value{"2001:db8::10": types.StringValue("ens5")}),
				"interface_name_to_mac":  types.MapValueMust(types.StringType, map[string]attr.Value{"ens5": types.StringValue("00:11:22:33:44:55"), "ens6": types.StringValue("00:11:22:33:44:66")}),
				"mac_to_interface_name":  types.MapValueMust(types.StringType, map[string]attr.Value{"00:11:22:33:44:55": types.StringValue("ens5"), "00:11:22:33:44:66": types.StringValue("ens6")}),
			} {
				if !attributes[key].Equal(expected) {
					t.Errorf("%s: expected %v, got %v", key, expected, attributes[key])
				}
			}
		})
	}
}

func TestGetVSeriesNodesForConn(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name     string
		platform commonutils.Type
		path     string
		status   int
		body     string
		wantErr  bool
	}{
		{name: "AWS", platform: commonutils.TypeAWS, path: "/api/v1.3/cloud/aws/fabricDeployment/vseriesNodes", status: http.StatusOK},
		{name: "anyCloud", platform: commonutils.TypeThirdPartyOrchestration, path: "/api/v1.3/cloud/anyCloud/fabricNodes/vseriesNodes", status: http.StatusOK},
		{name: "VMware", platform: commonutils.TypeVMWareESXi, path: "/api/v1.3/cloud/vmware/fabricDeployment/vseriesNodes", status: http.StatusOK},
		{name: "empty AWS inventory", platform: commonutils.TypeAWS, path: "/api/v1.3/cloud/aws/fabricDeployment/vseriesNodes", status: http.StatusOK, body: `{"vseriesNodes":[]}`},
		{name: "AWS server error", platform: commonutils.TypeAWS, path: "/api/v1.3/cloud/aws/fabricDeployment/vseriesNodes", status: http.StatusInternalServerError, body: `{"message":"failure"}`, wantErr: true},
		{name: "AWS malformed JSON", platform: commonutils.TypeAWS, path: "/api/v1.3/cloud/aws/fabricDeployment/vseriesNodes", status: http.StatusOK, body: `not json`, wantErr: true},
		{name: "unsupported platform", platform: commonutils.Type("unsupported"), wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if strings.Contains(request.URL.Path, "/terraform/version/") {
					_, _ = writer.Write([]byte(`{"compatible":true}`))
					return
				}
				calls++
				if request.Method != http.MethodGet || request.URL.Path != test.path || request.URL.Query().Get("connId") != "conn-1" {
					t.Errorf("unexpected request: %s %s", request.Method, request.URL)
				}
				writer.WriteHeader(test.status)
				if test.body != "" {
					_, _ = writer.Write([]byte(test.body))
					return
				}
				_ = json.NewEncoder(writer).Encode(map[string]any{
					"vseriesNodes": []VSeriesNode{{
						NodeID: "node-1", ConnID: "conn-1", Platform: string(test.platform), MgmtIP: "10.0.0.10", Name: "vseries-1",
						Interfaces: []VSeriesInterface{{Name: "ens5", IPAddress: "10.0.1.10", IPv6Address: "2001:db8::10", MacAddress: "00:11:22:33:44:55"}},
					}},
				})
			}))
			defer server.Close()
			client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.10")
			if err != nil {
				t.Fatal(err)
			}
			connID, err := commonutils.MakeTypedID(commonutils.ModuleConnection, test.platform, "conn-1")
			if err != nil {
				t.Fatal(err)
			}
			nodes, err := getVSeriesNodesForConn(ctx, connID, client)
			if (err != nil) != test.wantErr {
				t.Fatalf("expected error=%t, got %v", test.wantErr, err)
			}
			if test.path == "" {
				if calls != 0 {
					t.Fatal("unsupported platform made an API request")
				}
				return
			}
			if calls != 1 {
				t.Fatalf("expected one inventory call, got %d", calls)
			}
			if test.body == "" {
				if len(nodes) != 1 || nodes[0].NodeID != "node-1" || nodes[0].Platform != string(test.platform) || len(nodes[0].Interfaces) != 1 {
					t.Fatalf("unexpected normalized nodes: %+v", nodes)
				}
				if nodes[0].Interfaces[0].IPv6Address != "2001:db8::10" || nodes[0].Interfaces[0].MacAddress != "00:11:22:33:44:55" {
					t.Fatalf("interface fields were lost: %+v", nodes[0].Interfaces)
				}
			} else if !test.wantErr && len(nodes) != 0 {
				t.Fatalf("expected empty inventory, got %+v", nodes)
			}
		})
	}
}
