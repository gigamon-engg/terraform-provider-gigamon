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
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/fmclient"
)

var _ datasource.DataSource = &VSeriesNodesDataSource{}
var _ datasource.DataSourceWithConfigure = &VSeriesNodesDataSource{}

func NewVSeriesNodesDataSource() datasource.DataSource {
	return &VSeriesNodesDataSource{}
}

type VSeriesNodesDataSource struct {
	fmClient *fmclient.FmClient
}

type VSeriesNodesDataSourceModel struct {
	Platform   types.String       `tfsdk:"platform"`
	TotalItems types.Int64        `tfsdk:"total_items"`
	Nodes      []VSeriesNodeModel `tfsdk:"nodes"`
}

type VSeriesNodeModel struct {
	NodeID                      types.String            `tfsdk:"node_id"`
	Name                        types.String            `tfsdk:"name"`
	MgmtIP                      types.String            `tfsdk:"mgmt_ip"`
	ConnID                      types.String            `tfsdk:"conn_id"`
	ConnAlias                   types.String            `tfsdk:"conn_alias"`
	Platform                    types.String            `tfsdk:"platform"`
	Status                      types.String            `tfsdk:"status"`
	Version                     types.String            `tfsdk:"version"`
	DefaultPort                 types.String            `tfsdk:"default_port"`
	BackupPort                  types.String            `tfsdk:"backup_port"`
	ActivePort                  types.String            `tfsdk:"active_port"`
	UsePublicIPForNotifications types.Bool              `tfsdk:"use_public_ip_for_notifications"`
	SSLCertCheckEnabled         types.Bool              `tfsdk:"ssl_cert_check_enabled"`
	NodeGroupID                 types.String            `tfsdk:"node_group_id"`
	NodeGroupName               types.String            `tfsdk:"node_group_name"`
	CreatedAt                   types.String            `tfsdk:"created_at"`
	LastOnAt                    types.String            `tfsdk:"last_on_at"`
	CreatedAtUTC                types.Int64             `tfsdk:"created_at_utc"`
	LastOnAtUTC                 types.Int64             `tfsdk:"last_on_at_utc"`
	DataIPs                     []types.String          `tfsdk:"data_ips"`
	Interfaces                  []VSeriesInterfaceModel `tfsdk:"interfaces"`
}

type VSeriesInterfaceModel struct {
	Name            types.String `tfsdk:"name"`
	IPAddress       types.String `tfsdk:"ip_address"`
	PublicIPAddress types.String `tfsdk:"public_ip_address"`
	MacAddress      types.String `tfsdk:"mac_address"`
	Role            types.String `tfsdk:"role"`
	IPv6Address     types.String `tfsdk:"ipv6_address"`
	SubnetID        types.String `tfsdk:"subnet_id"`
	SubnetCIDR      types.String `tfsdk:"subnet_cidr"`
	IPv6SubnetCIDR  types.String `tfsdk:"ipv6_subnet_cidr"`
}

type vSeriesInventoryResponse struct {
	Context      vSeriesInventoryContext `json:"context"`
	VSeriesNodes []vSeriesInventoryNode  `json:"vseriesNodes"`
}

type vSeriesInventoryContext struct {
	TotalItems int64 `json:"totalItems"`
}

type vSeriesInventoryNode struct {
	NodeID                      string                      `json:"nodeId"`
	Name                        string                      `json:"name"`
	MgmtIP                      string                      `json:"mgmtIp"`
	ConnID                      string                      `json:"connId"`
	ConnAlias                   string                      `json:"connAlias"`
	Platform                    string                      `json:"platform"`
	Status                      string                      `json:"status"`
	Version                     string                      `json:"version"`
	DefaultPort                 string                      `json:"defaultPort"`
	BackupPort                  string                      `json:"backupPort"`
	ActivePort                  string                      `json:"activePort"`
	UsePublicIPForNotifications bool                        `json:"usePublicIpForNotifications"`
	SSLCertCheckEnabled         bool                        `json:"sslCertCheckEnabled"`
	NodeGroupID                 string                      `json:"nodeGroupId"`
	NodeGroupName               string                      `json:"nodeGroupName"`
	CreatedAt                   string                      `json:"createdAt"`
	LastOnAt                    string                      `json:"lastOnAt"`
	CreatedAtUTC                int64                       `json:"createdAtUtc"`
	LastOnAtUTC                 int64                       `json:"lastOnAtUtc"`
	DataIPs                     []string                    `json:"dataIps"`
	Interfaces                  []vSeriesInventoryInterface `json:"interfaces"`
}

type vSeriesInventoryInterface struct {
	Name            string `json:"name"`
	IPAddress       string `json:"ipAddress,omitempty"`
	PublicIPAddress string `json:"publicIpAddress,omitempty"`
	MacAddress      string `json:"macAddress,omitempty"`
	Role            string `json:"role,omitempty"`
	IPv6Address     string `json:"ipv6Address,omitempty"`
	SubnetID        string `json:"subnetId,omitempty"`
	SubnetCIDR      string `json:"subnetCidr,omitempty"`
	IPv6SubnetCIDR  string `json:"ipv6SubnetCidr,omitempty"`
}

func (d *VSeriesNodesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vseries_nodes"
}

func (d *VSeriesNodesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Return all vSeries nodes for a cloud platform (aws, azure, or openstack).",
		Attributes: map[string]schema.Attribute{
			"platform": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Cloud platform for the vSeries node inventory endpoint. Valid values are aws, azure, and openstack.",
				Validators: []validator.String{
					stringvalidator.OneOf("aws", "azure", "openstack"),
				},
			},
			"total_items": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "Total number of vSeries nodes returned by FM.",
			},
			"nodes": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "List of vSeries nodes returned for the selected platform.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"node_id":                         schema.StringAttribute{Computed: true},
						"name":                            schema.StringAttribute{Computed: true},
						"mgmt_ip":                         schema.StringAttribute{Computed: true},
						"conn_id":                         schema.StringAttribute{Computed: true},
						"conn_alias":                      schema.StringAttribute{Computed: true},
						"platform":                        schema.StringAttribute{Computed: true},
						"status":                          schema.StringAttribute{Computed: true},
						"version":                         schema.StringAttribute{Computed: true},
						"default_port":                    schema.StringAttribute{Computed: true},
						"backup_port":                     schema.StringAttribute{Computed: true},
						"active_port":                     schema.StringAttribute{Computed: true},
						"use_public_ip_for_notifications": schema.BoolAttribute{Computed: true},
						"ssl_cert_check_enabled":          schema.BoolAttribute{Computed: true},
						"node_group_id":                   schema.StringAttribute{Computed: true},
						"node_group_name":                 schema.StringAttribute{Computed: true},
						"created_at":                      schema.StringAttribute{Computed: true},
						"last_on_at":                      schema.StringAttribute{Computed: true},
						"created_at_utc":                  schema.Int64Attribute{Computed: true},
						"last_on_at_utc":                  schema.Int64Attribute{Computed: true},
						"data_ips":                        schema.ListAttribute{ElementType: types.StringType, Computed: true},
						"interfaces": schema.ListNestedAttribute{
							Computed: true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"name":              schema.StringAttribute{Computed: true},
									"ip_address":        schema.StringAttribute{Computed: true},
									"public_ip_address": schema.StringAttribute{Computed: true},
									"mac_address":       schema.StringAttribute{Computed: true},
									"role":              schema.StringAttribute{Computed: true},
									"ipv6_address":      schema.StringAttribute{Computed: true},
									"subnet_id":         schema.StringAttribute{Computed: true},
									"subnet_cidr":       schema.StringAttribute{Computed: true},
									"ipv6_subnet_cidr":  schema.StringAttribute{Computed: true},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *VSeriesNodesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	fmClient, ok := req.ProviderData.(*fmclient.FmClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *fmclient.FmClient, got: %T. Report the issue to Gigamon", req.ProviderData),
		)
		return
	}

	d.fmClient = fmClient
}

func (d *VSeriesNodesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.fmClient == nil {
		resp.Diagnostics.AddError("Provider not configured", "FM client is nil.")
		return
	}

	var data VSeriesNodesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	platform, err := normalizeVSeriesPlatform(data.Platform.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid platform", err.Error())
		return
	}

	data.Platform = types.StringValue(platform)

	responseBytes, err := d.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("api/v1.3/cloud/%s/fabricDeployment/vseriesNodes", platform),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read vSeries nodes", err.Error())
		return
	}

	if err := d.setStateFromResponse(&data, responseBytes); err != nil {
		resp.Diagnostics.AddError("Unable to parse vSeries nodes response", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (d *VSeriesNodesDataSource) setStateFromResponse(data *VSeriesNodesDataSourceModel, respBytes []byte) error {
	var fmResp vSeriesInventoryResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return fmt.Errorf("unable to parse vSeries nodes response: %w", err)
	}

	platform := strings.TrimSpace(data.Platform.ValueString())
	if platform == "" && len(fmResp.VSeriesNodes) > 0 {
		platform = strings.TrimSpace(fmResp.VSeriesNodes[0].Platform)
	}
	if platform == "" {
		platform = "aws"
	}
	platform, err := normalizeVSeriesPlatform(platform)
	if err != nil {
		return err
	}

	data.Platform = types.StringValue(platform)
	data.TotalItems = types.Int64Value(fmResp.Context.TotalItems)
	data.Nodes = make([]VSeriesNodeModel, 0, len(fmResp.VSeriesNodes))

	for _, node := range fmResp.VSeriesNodes {
		item := VSeriesNodeModel{
			NodeID:                      types.StringValue(node.NodeID),
			Name:                        types.StringValue(node.Name),
			MgmtIP:                      types.StringValue(node.MgmtIP),
			ConnID:                      types.StringValue(node.ConnID),
			ConnAlias:                   types.StringValue(node.ConnAlias),
			Platform:                    types.StringValue(node.Platform),
			Status:                      types.StringValue(node.Status),
			Version:                     types.StringValue(node.Version),
			DefaultPort:                 types.StringValue(node.DefaultPort),
			BackupPort:                  types.StringValue(node.BackupPort),
			ActivePort:                  types.StringValue(node.ActivePort),
			UsePublicIPForNotifications: types.BoolValue(node.UsePublicIPForNotifications),
			SSLCertCheckEnabled:         types.BoolValue(node.SSLCertCheckEnabled),
			NodeGroupID:                 types.StringValue(node.NodeGroupID),
			NodeGroupName:               types.StringValue(node.NodeGroupName),
			CreatedAt:                   types.StringValue(node.CreatedAt),
			LastOnAt:                    types.StringValue(node.LastOnAt),
			CreatedAtUTC:                types.Int64Value(node.CreatedAtUTC),
			LastOnAtUTC:                 types.Int64Value(node.LastOnAtUTC),
			DataIPs:                     make([]types.String, 0, len(node.DataIPs)),
			Interfaces:                  make([]VSeriesInterfaceModel, 0, len(node.Interfaces)),
		}

		for _, ip := range node.DataIPs {
			item.DataIPs = append(item.DataIPs, types.StringValue(ip))
		}

		for _, iface := range node.Interfaces {
			item.Interfaces = append(item.Interfaces, VSeriesInterfaceModel{
				Name:            types.StringValue(iface.Name),
				IPAddress:       types.StringValue(iface.IPAddress),
				PublicIPAddress: types.StringValue(iface.PublicIPAddress),
				MacAddress:      types.StringValue(iface.MacAddress),
				Role:            types.StringValue(iface.Role),
				IPv6Address:     types.StringValue(iface.IPv6Address),
				SubnetID:        types.StringValue(iface.SubnetID),
				SubnetCIDR:      types.StringValue(iface.SubnetCIDR),
				IPv6SubnetCIDR:  types.StringValue(iface.IPv6SubnetCIDR),
			})
		}

		data.Nodes = append(data.Nodes, item)
	}

	return nil
}

func normalizeVSeriesPlatform(platform string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "aws", "azure", "openstack":
		return strings.ToLower(strings.TrimSpace(platform)), nil
	default:
		return "", fmt.Errorf("invalid platform %q: expected one of aws, azure, openstack", platform)
	}
}
