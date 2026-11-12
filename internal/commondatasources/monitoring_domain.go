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

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

const monitoringDomainBasePath = "api/v1.3/cloud/monitoringDomains"
const monitoringDomainByIDPath = "api/v1.3/cloud/monitoringDomains/%s"

var _ datasource.DataSource = &MonitoringDomainDataSource{}
var _ datasource.DataSourceWithConfigure = &MonitoringDomainDataSource{}

func NewMonitoringDomainDataSource() datasource.DataSource {
	return &MonitoringDomainDataSource{}
}

type MonitoringDomainDataSource struct {
	fmClient *fmclient.FmClient
}

type MonitoringDomainDataSourceModel struct {
	ID                    types.String                      `tfsdk:"id"`
	Alias                 types.String                      `tfsdk:"alias"`
	CentralizedNodeConnID types.String                      `tfsdk:"centralized_node_conn_id"`
	UserLaunched          types.Bool                        `tfsdk:"user_launched"`
	UseLoadBalancer       types.Bool                        `tfsdk:"use_load_balancer"`
	UniformTrafficPolicy  types.Bool                        `tfsdk:"uniform_traffic_policy"`
	MTU                   types.Int32                       `tfsdk:"mtu"`
	Platform              types.String                      `tfsdk:"platform"`
	UCTVFilteringEnabled  types.Bool                        `tfsdk:"uctv_filtering_enabled"`
	DualStackPreferIPv6   types.Bool                        `tfsdk:"dual_stack_prefer_ipv6"`
	Connections           []MonitoringDomainConnectionModel `tfsdk:"connections"`
}

type MonitoringDomainConnectionModel struct {
	ID    types.String `tfsdk:"id"`
	Alias types.String `tfsdk:"alias"`
}

type fmMonitoringDomainResponse struct {
	MonitoringDomain fmMonitoringDomain `json:"monitoringDomain"`
}

type fmMonitoringDomain struct {
	ID                    string                         `json:"id"`
	Alias                 string                         `json:"alias"`
	CentralizedNodeConnID string                         `json:"centralizedNodeConnId,omitempty"`
	UserLaunched          bool                           `json:"userLaunched"`
	UseLoadBalancer       bool                           `json:"useLoadBalancer"`
	UniformTrafficPolicy  bool                           `json:"uniformTrafficPolicy"`
	MTU                   int32                          `json:"mtu"`
	Platform              string                         `json:"platform"`
	UCTVFilteringEnabled  bool                           `json:"uctVFilteringEnabled"`
	DualStackPreferIPv6   bool                           `json:"dualStackPreferIPv6"`
	Connections           []fmMonitoringDomainConnection `json:"connections"`
}

type fmMonitoringDomainsResponse struct {
	MonitoringDomains []fmMonitoringDomain `json:"monitoringDomains"`
}

type fmMonitoringDomainConnection struct {
	ID    string `json:"id"`
	Alias string `json:"alias"`
}

func (d *MonitoringDomainDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_monitoring_domain"
}

func (d *MonitoringDomainDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Read-only data source for a monitoring domain fetched by ID, regardless of platform.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Typed ID or raw UUID of the monitoring domain to read.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"alias": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Monitoring domain alias.",
			},
			"centralized_node_conn_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Typed ID of the centralized node connection.",
			},
			"user_launched": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether the monitoring domain is user launched.",
			},
			"use_load_balancer": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether the monitoring domain uses a load balancer.",
			},
			"uniform_traffic_policy": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether uniform traffic policy is enabled.",
			},
			"mtu": schema.Int32Attribute{
				Computed:            true,
				MarkdownDescription: "MTU of the monitoring domain.",
			},
			"platform": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Platform for the monitoring domain.",
			},
			"uctv_filtering_enabled": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether UCTV filtering is enabled.",
			},
			"dual_stack_prefer_ipv6": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether IPv6 is preferred when dual stack is available.",
			},
			"connections": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Connection references attached to the monitoring domain.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Typed ID of the connection.",
						},
						"alias": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Connection alias.",
						},
					},
				},
			},
		},
	}
}

func (d *MonitoringDomainDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *MonitoringDomainDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data MonitoringDomainDataSourceModel

	if d.fmClient == nil {
		resp.Diagnostics.AddError("Provider not configured", "FM client is nil.")
		return
	}

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeMonitoringDomainID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	respBytes, err := d.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf(monitoringDomainByIDPath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read monitoring domain", err.Error())
		return
	}

	if err := d.setStateFromResponse(&data, respBytes); err != nil {
		resp.Diagnostics.AddError("Unable to parse monitoring domain response", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (d *MonitoringDomainDataSource) setStateFromResponse(data *MonitoringDomainDataSourceModel, respBytes []byte) error {
	var fmResp fmMonitoringDomainResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return fmt.Errorf("unable to parse monitoring domain response: %w", err)
	}

	if strings.TrimSpace(fmResp.MonitoringDomain.ID) == "" {
		return fmt.Errorf("monitoring domain response missing id")
	}

	platformType, err := monitoringDomainTypeForPlatform(fmResp.MonitoringDomain.Platform)
	if err != nil {
		return err
	}

	typedID, err := commonutils.MakeTypedID(commonutils.ModuleMonitoringDomain, platformType, fmResp.MonitoringDomain.ID)
	if err != nil {
		return err
	}

	data.ID = types.StringValue(typedID)
	data.Alias = types.StringValue(fmResp.MonitoringDomain.Alias)
	data.CentralizedNodeConnID = types.StringNull()
	data.UserLaunched = types.BoolValue(fmResp.MonitoringDomain.UserLaunched)
	data.UseLoadBalancer = types.BoolValue(fmResp.MonitoringDomain.UseLoadBalancer)
	data.UniformTrafficPolicy = types.BoolValue(fmResp.MonitoringDomain.UniformTrafficPolicy)
	data.MTU = types.Int32Value(fmResp.MonitoringDomain.MTU)
	data.Platform = types.StringValue(fmResp.MonitoringDomain.Platform)
	data.UCTVFilteringEnabled = types.BoolValue(fmResp.MonitoringDomain.UCTVFilteringEnabled)
	data.DualStackPreferIPv6 = types.BoolValue(fmResp.MonitoringDomain.DualStackPreferIPv6)

	if strings.TrimSpace(fmResp.MonitoringDomain.CentralizedNodeConnID) != "" {
		connTypedID, err := commonutils.MakeTypedID(commonutils.ModuleConnection, platformType, fmResp.MonitoringDomain.CentralizedNodeConnID)
		if err != nil {
			return err
		}
		data.CentralizedNodeConnID = types.StringValue(connTypedID)
	}

	data.Connections = make([]MonitoringDomainConnectionModel, 0, len(fmResp.MonitoringDomain.Connections))
	for _, conn := range fmResp.MonitoringDomain.Connections {
		connModel := MonitoringDomainConnectionModel{
			ID:    types.StringNull(),
			Alias: types.StringValue(conn.Alias),
		}
		if strings.TrimSpace(conn.ID) != "" {
			connTypedID, err := commonutils.MakeTypedID(commonutils.ModuleConnection, platformType, conn.ID)
			if err != nil {
				return err
			}
			connModel.ID = types.StringValue(connTypedID)
		}
		data.Connections = append(data.Connections, connModel)
	}

	return nil
}

func FindMonitoringDomainIDsByAliasAndPlatform(ctx context.Context, client *fmclient.FmClient, alias string, platform string) ([]string, error) {
	trimmedAlias := strings.TrimSpace(alias)
	if trimmedAlias == "" {
		return nil, fmt.Errorf("alias is empty")
	}
	if client == nil {
		return nil, fmt.Errorf("fm client is nil")
	}

	query := map[string]string{}
	if strings.TrimSpace(platform) != "" {
		query["platform"] = strings.TrimSpace(platform)
	}

	respBytes, err := client.DoRequest(
		ctx,
		"GET",
		monitoringDomainBasePath,
		query,
		nil,
		nil,
		"",
	)
	if err != nil {
		return nil, err
	}

	var fmResp fmMonitoringDomainsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return nil, fmt.Errorf("unable to parse monitoring domain list response: %w", err)
	}

	matching := make([]string, 0)
	for _, md := range fmResp.MonitoringDomains {
		if strings.EqualFold(strings.TrimSpace(md.Alias), trimmedAlias) && strings.TrimSpace(md.ID) != "" {
			matching = append(matching, strings.TrimSpace(md.ID))
		}
	}

	return matching, nil
}

func normalizeMonitoringDomainID(id string) (string, error) {
	s := strings.TrimSpace(id)
	if s == "" {
		return "", fmt.Errorf("id is empty")
	}

	if strings.Contains(s, commonutils.TypedIDDelim) {
		rawID, err := commonutils.UUIDFromTypedID(s)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(rawID) == "" {
			return "", fmt.Errorf("typed id %q has empty raw id", s)
		}
		return rawID, nil
	}

	return s, nil
}

func monitoringDomainTypeForPlatform(platform string) (commonutils.Type, error) {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "aws":
		return commonutils.TypeAWS, nil
	case "azure":
		return commonutils.TypeAzure, nil
	case "vmware", "vmwareesxi":
		return commonutils.TypeVMWareESXi, nil
	case "anycloud", "thirdpartyorchestration":
		return commonutils.TypeThirdPartyOrchestration, nil
	default:
		return "", fmt.Errorf("unsupported monitoring domain platform %q", platform)
	}
}
