// Copyright (c) 2017-2026 Gigamon, Inc. All rights reserved.
//
// Author: Gigamon Terraform Team (gigamon-terraform-team@gigamon.com)
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>

package commondatasources

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
)

func TestVSeriesNodesSetStateFromResponse(t *testing.T) {
	data := VSeriesNodesDataSourceModel{}
	resp := []byte(`{
		"vseriesNodes":[{
			"nodeId":"abcd",
			"name":"V-series_Tier3",
			"mgmtIp":"1.1.1.1",
			"connId":"22b6a826-4003-4042-b6eb-4919ee9a3bc1",
			"connAlias":"ApplianceVPC",
			"platform":"aws",
			"status":"OK",
			"version":"6.15.00",
			"defaultPort":"443",
			"backupPort":"8889",
			"activePort":"443",
			"usePublicIpForNotifications":false,
			"sslCertCheckEnabled":false,
			"dataIps":["2.2.2.2","3.3.3.3"],
			"nodeGroupId":"group-1",
			"nodeGroupName":"oob-vseries-ng-tier3",
			"interfaces":[{
				"name":"ens5",
				"ipAddress":"4.4.4.4",
				"publicIpAddress":"1.1.1.1",
				"macAddress":"06:ff:f2:23:87:59",
				"role":"MGMT",
				"ipv6Address":"2001:db8::1",
				"subnetId":"subnet-1",
				"subnetCidr":"1.1.1.1/24",
				"ipv6SubnetCidr":"2001:db8::/64"
			}]
		}]
	}`)

	if err := (&VSeriesNodesDataSource{}).setStateFromResponse(&data, resp); err != nil {
		t.Fatalf("unexpected error setting state: %v", err)
	}

	if data.Platform.ValueString() != "aws" {
		t.Fatalf("expected platform aws, got %q", data.Platform.ValueString())
	}
	if len(data.Nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(data.Nodes))
	}
	if data.Nodes[0].Name.ValueString() != "V-series_Tier3" {
		t.Fatalf("expected node name to be set, got %q", data.Nodes[0].Name.ValueString())
	}
	if len(data.Nodes[0].Interfaces) != 1 {
		t.Fatalf("expected 1 interface, got %d", len(data.Nodes[0].Interfaces))
	}
	if len(data.Nodes[0].DataIPs) != 2 {
		t.Fatalf("expected 2 data IPs, got %d", len(data.Nodes[0].DataIPs))
	}
}

func TestVSeriesNodesSchema(t *testing.T) {
	var resp datasource.SchemaResponse
	(&VSeriesNodesDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if _, ok := resp.Schema.Attributes["platform"].(schema.StringAttribute); !ok {
		t.Fatal("expected platform attribute")
	}
	if _, ok := resp.Schema.Attributes["nodes"].(schema.ListNestedAttribute); !ok {
		t.Fatal("expected nodes attribute")
	}
}
