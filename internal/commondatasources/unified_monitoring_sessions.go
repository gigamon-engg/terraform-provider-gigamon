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
// along with this program. If not, see <https://www.gnu.org/licenses/>.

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

const unifiedMonitoringSessionsLandingPagePath = "api/v1.3/cloud/unitedMonitoringSessions/getUnitedMonitoringSessionForCloudLandingPage"

var _ datasource.DataSource = &UnifiedMonitoringSessionsDataSource{}
var _ datasource.DataSourceWithConfigure = &UnifiedMonitoringSessionsDataSource{}

func NewUnifiedMonitoringSessionsDataSource() datasource.DataSource {
	return &UnifiedMonitoringSessionsDataSource{}
}

type UnifiedMonitoringSessionsDataSource struct {
	fmClient *fmclient.FmClient
}

type UnifiedMonitoringSessionsDataSourceModel struct {
	Platform             types.String                           `tfsdk:"platform"`
	TotalItems           types.Int64                            `tfsdk:"total_items"`
	CloudLandingPageData []UnifiedMonitoringSessionSummaryModel `tfsdk:"cloud_landing_page_data"`
}

type UnifiedMonitoringSessionSummaryModel struct {
	MonitorSessionID                types.String                                `tfsdk:"monitor_session_id"`
	MonitoringSessionAlias          types.String                                `tfsdk:"monitoring_session_alias"`
	Alarms                          types.String                                `tfsdk:"alarms"`
	Tools                           types.String                                `tfsdk:"tools"`
	MonitoringDomainID              types.String                                `tfsdk:"monitoring_domain_id"`
	MonitoringDomainAlias           types.String                                `tfsdk:"monitoring_domain_alias"`
	DeployStatus                    types.String                                `tfsdk:"deploy_status"`
	Platform                        types.String                                `tfsdk:"platform"`
	HealthStatus                    types.String                                `tfsdk:"health_status"`
	NoOfHealthyVSeriesNodes         types.String                                `tfsdk:"no_of_healthy_vseries_nodes"`
	TotalNoOfVSeriesNodes           types.String                                `tfsdk:"total_no_of_vseries_nodes"`
	UCTVFilteringEnabled            types.Bool                                  `tfsdk:"uctv_filtering_enabled"`
	UCTVPrecryptionEnabled          types.Bool                                  `tfsdk:"uctv_precryption_enabled"`
	UCTVPrecryptionFilteringEnabled types.Bool                                  `tfsdk:"uctv_precryption_filtering_enabled"`
	VSeriesNodeIDs                  []types.String                              `tfsdk:"vseries_node_ids"`
	DistributeTraffic               types.Bool                                  `tfsdk:"distribute_traffic"`
	UCTVMirrorTrafficEnabled        types.Bool                                  `tfsdk:"uctv_mirror_traffic_enabled"`
	ConnectionIDs                   []types.String                              `tfsdk:"connection_ids"`
	ConnectionAliases               []types.String                              `tfsdk:"connection_aliases"`
	NoOfHealthyTargetSources        types.String                                `tfsdk:"no_of_healthy_target_sources"`
	TotalNoOfTargetSources          types.String                                `tfsdk:"total_no_of_target_sources"`
	MonitoringSessionStatusResponse UnifiedMonitoringSessionStatusResponseModel `tfsdk:"monitoring_session_status_response"`
	MonitoringSessionIDs            []types.String                              `tfsdk:"monitoring_session_ids"`
	NoOfDeploySuccessTargetSources  types.Int64                                 `tfsdk:"no_of_deploy_success_target_sources"`
	NoOfDeployFailedTargetSources   types.Int64                                 `tfsdk:"no_of_deploy_failed_target_sources"`
	NoOfDeploySuccessVSeriesNodes   types.Int64                                 `tfsdk:"no_of_deploy_success_vseries_nodes"`
	NoOfDeployFailedVSeriesNodes    types.Int64                                 `tfsdk:"no_of_deploy_failed_vseries_nodes"`
	CentralizedNodeConnID           types.String                                `tfsdk:"centralized_node_conn_id"`
	SBILoggingEnabled               types.Bool                                  `tfsdk:"sbi_logging_enabled"`
	GVHTTP2LoggingEnabled           types.Bool                                  `tfsdk:"gvhttp2_logging_enabled"`
	Cloud5GLoggingEnabled           types.Bool                                  `tfsdk:"cloud5g_logging_enabled"`
	UniformTrafficPolicy            types.Bool                                  `tfsdk:"uniform_traffic_policy"`
}

type UnifiedMonitoringSessionStatusResponseModel struct {
	MonitoringSessionID                 types.String                                    `tfsdk:"monitoring_session_id"`
	Alias                               types.String                                    `tfsdk:"alias"`
	MonitoringDomainID                  types.String                                    `tfsdk:"monitoring_domain_id"`
	MonitoringDomainAlias               types.String                                    `tfsdk:"monitoring_domain_alias"`
	Status                              types.String                                    `tfsdk:"status"`
	MonitoringSessionStatusByConnection []UnifiedMonitoringSessionConnectionStatusModel `tfsdk:"monitoring_session_status_by_connection"`
}

type UnifiedMonitoringSessionConnectionStatusModel struct {
	ConnID                                   types.String                              `tfsdk:"conn_id"`
	ConnAlias                                types.String                              `tfsdk:"conn_alias"`
	UCTVFilteringEnabled                     types.Bool                                `tfsdk:"uctv_filtering_enabled"`
	Platform                                 types.String                              `tfsdk:"platform"`
	Alias                                    types.String                              `tfsdk:"alias"`
	DeploymentStartTime                      types.Int64                               `tfsdk:"deployment_start_time"`
	DeploymentEndTime                        types.Int64                               `tfsdk:"deployment_end_time"`
	Operation                                types.String                              `tfsdk:"operation"`
	DeploymentStatus                         types.String                              `tfsdk:"deployment_status"`
	NumTargetsDeployedSuccess                types.Int64                               `tfsdk:"num_targets_deployed_success"`
	NumTargetsDeployedFailure                types.Int64                               `tfsdk:"num_targets_deployed_failure"`
	NumVSeriesDeployedSuccess                types.Int64                               `tfsdk:"num_vseries_deployed_success"`
	NumVSeriesDeployedFailure                types.Int64                               `tfsdk:"num_vseries_deployed_failure"`
	NumTargetsUndeployedSuccess              types.Int64                               `tfsdk:"num_targets_undeployed_success"`
	NumTargetsUndeployedFailure              types.Int64                               `tfsdk:"num_targets_undeployed_failure"`
	NumVSeriesUndeployedSuccess              types.Int64                               `tfsdk:"num_vseries_undeployed_success"`
	NumVSeriesUndeployedFailure              types.Int64                               `tfsdk:"num_vseries_undeployed_failure"`
	TargetsDeployedFailure                   []UnifiedMonitoringSessionNodeStatusModel `tfsdk:"targets_deployed_failure"`
	VSeriesDeployedSuccess                   []UnifiedMonitoringSessionNodeStatusModel `tfsdk:"vseries_deployed_success"`
	VSeriesDeployedFailure                   []UnifiedMonitoringSessionNodeStatusModel `tfsdk:"vseries_deployed_failure"`
	TargetsUndeployedFailure                 []UnifiedMonitoringSessionNodeStatusModel `tfsdk:"targets_undeployed_failure"`
	VSeriesUndeployedFailure                 []UnifiedMonitoringSessionNodeStatusModel `tfsdk:"vseries_undeployed_failure"`
	TargetsAndNodesSynced                    []UnifiedMonitoringSessionNodeStatusModel `tfsdk:"targets_and_nodes_synced"`
	NumOfUnlicensedNICs                      types.Int64                               `tfsdk:"num_of_unlicensed_nics"`
	NumOfUnlicensedTargets                   types.Int64                               `tfsdk:"num_of_unlicensed_targets"`
	MonSessionUnlicensedNICs                 []UnifiedMonitoringSessionNodeStatusModel `tfsdk:"mon_session_unlicensed_nics"`
	FailureMessages                          []types.String                            `tfsdk:"failure_messages"`
	NumberOfHealthyVSeriesMonitoringSessions types.Int64                               `tfsdk:"number_of_healthy_vseries_monitoring_sessions"`
	TotalVSeriesMonitoringSessions           types.Int64                               `tfsdk:"total_vseries_monitoring_sessions"`
	NumberOfHealthyTargetMonitoringSessions  types.Int64                               `tfsdk:"number_of_healthy_target_monitoring_sessions"`
	TotalTargetMonitoringSessions            types.Int64                               `tfsdk:"total_target_monitoring_sessions"`
	DisplayNumTargets                        types.Bool                                `tfsdk:"display_num_targets"`
}

type UnifiedMonitoringSessionNodeStatusModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	IPAddress types.String `tfsdk:"ip_address"`
}

type fmUnifiedMonitoringSessionsLandingPageResponse struct {
	Context              fmUnifiedMonitoringSessionsLandingPageContext `json:"context"`
	CloudLandingPageData []fmUnifiedMonitoringSessionLandingPageData   `json:"cloudLandingPageData"`
}

type fmUnifiedMonitoringSessionsLandingPageContext struct {
	TotalItems int64 `json:"totalItems"`
}

type fmUnifiedMonitoringSessionLandingPageData struct {
	MonitorSessionID                string                                   `json:"monitorSessionId"`
	MonitoringSessionAlias          string                                   `json:"monitoringSessionAlias"`
	Alarms                          string                                   `json:"alarms"`
	Tools                           string                                   `json:"tools"`
	MonitoringDomainID              string                                   `json:"monitoringDomainId"`
	MonitoringDomainAlias           string                                   `json:"monitoringDomainAlias"`
	DeployStatus                    string                                   `json:"deployStatus"`
	Platform                        string                                   `json:"platform"`
	HealthStatus                    string                                   `json:"healthStatus"`
	NoOfHealthyVSeriesNodes         string                                   `json:"noOfHealthyVseriesNodes"`
	TotalNoOfVSeriesNodes           string                                   `json:"totalNoOfVseriesNodes"`
	UCTVFilteringEnabled            bool                                     `json:"uctVFilteringEnabled"`
	UCTVPrecryptionEnabled          bool                                     `json:"uctVPrecryptionEnabled"`
	UCTVPrecryptionFilteringEnabled bool                                     `json:"uctVPrecryptionFilteringEnabled"`
	VSeriesNodeIDs                  string                                   `json:"vseriesNodeIds"`
	DistributeTraffic               bool                                     `json:"distributeTraffic"`
	UCTVMirrorTrafficEnabled        bool                                     `json:"uctVMirrorTrafficEnabled"`
	ConnectionIDs                   string                                   `json:"connectionIds"`
	ConnectionAliases               string                                   `json:"connectionAliases"`
	NoOfHealthyTargetSources        string                                   `json:"noOfHealthyTargetSources"`
	TotalNoOfTargetSources          string                                   `json:"totalNoOfTargetSources"`
	MonitoringSessionStatusResponse fmUnifiedMonitoringSessionStatusResponse `json:"monitoringSessionStatusResponse"`
	MonitoringSessionIDs            []string                                 `json:"monitoringSessionIds"`
	NoOfDeploySuccessTargetSources  int64                                    `json:"noOfDeploySuccessTargetSources"`
	NoOfDeployFailedTargetSources   int64                                    `json:"noOfDeployFailedTargetSources"`
	NoOfDeploySuccessVSeriesNodes   int64                                    `json:"noOfDeploySuccessVseriesNodes"`
	NoOfDeployFailedVSeriesNodes    int64                                    `json:"noOfDeployFailedVseriesNodes"`
	CentralizedNodeConnID           string                                   `json:"centralizedNodeConnId"`
	SBILoggingEnabled               bool                                     `json:"sbiLoggingEnabled"`
	GVHTTP2LoggingEnabled           bool                                     `json:"gvhttp2LoggingEnabled"`
	Cloud5GLoggingEnabled           bool                                     `json:"cloud5gLoggingEnabled"`
	UniformTrafficPolicy            bool                                     `json:"uniformTrafficPolicy"`
}

type fmUnifiedMonitoringSessionStatusResponse struct {
	MonitoringSessionID                 string                                       `json:"monitoringSessionId"`
	Alias                               string                                       `json:"alias"`
	MonitoringDomainID                  string                                       `json:"monitoringDomainId"`
	MonitoringDomainAlias               string                                       `json:"monitoringDomainAlias"`
	Status                              string                                       `json:"status"`
	MonitoringSessionStatusByConnection []fmUnifiedMonitoringSessionConnectionStatus `json:"monitoringSessionStatusByConnection"`
}

type fmUnifiedMonitoringSessionConnectionStatus struct {
	ConnID                                   string                                 `json:"connId"`
	ConnAlias                                string                                 `json:"connAlias"`
	UCTVFilteringEnabled                     bool                                   `json:"uctVFilteringEnabled"`
	Platform                                 string                                 `json:"platform"`
	Alias                                    string                                 `json:"alias"`
	DeploymentStartTime                      int64                                  `json:"deploymentStartTime"`
	DeploymentEndTime                        int64                                  `json:"deploymentEndTime"`
	Operation                                string                                 `json:"operation"`
	DeploymentStatus                         string                                 `json:"deploymentStatus"`
	NumTargetsDeployedSuccess                int64                                  `json:"numTargetsDeployedSuccess"`
	NumTargetsDeployedFailure                int64                                  `json:"numTargetsDeployedFailure"`
	NumVSeriesDeployedSuccess                int64                                  `json:"numVseriesDeployedSuccess"`
	NumVSeriesDeployedFailure                int64                                  `json:"numVseriesDeployedFailure"`
	NumTargetsUndeployedSuccess              int64                                  `json:"numTargetsUndeployedSuccess"`
	NumTargetsUndeployedFailure              int64                                  `json:"numTargetsUndeployedFailure"`
	NumVSeriesUndeployedSuccess              int64                                  `json:"numVseriesUndeployedSuccess"`
	NumVSeriesUndeployedFailure              int64                                  `json:"numVseriesUndeployedFailure"`
	TargetsDeployedFailure                   []fmUnifiedMonitoringSessionNodeStatus `json:"targetsDeployedFailure"`
	VSeriesDeployedSuccess                   []fmUnifiedMonitoringSessionNodeStatus `json:"vseriesDeployedSuccess"`
	VSeriesDeployedFailure                   []fmUnifiedMonitoringSessionNodeStatus `json:"vseriesDeployedFailure"`
	TargetsUndeployedFailure                 []fmUnifiedMonitoringSessionNodeStatus `json:"targetsUndeployedFailure"`
	VSeriesUndeployedFailure                 []fmUnifiedMonitoringSessionNodeStatus `json:"vseriesUndeployedFailure"`
	TargetsAndNodesSynced                    []fmUnifiedMonitoringSessionNodeStatus `json:"targetsAndNodesSynced"`
	NumOfUnlicensedNICs                      int64                                  `json:"numOfUnlicensedNics"`
	NumOfUnlicensedTargets                   int64                                  `json:"numOfUnlicensedTargets"`
	MonSessionUnlicensedNICs                 []fmUnifiedMonitoringSessionNodeStatus `json:"monSessionUnlicensedNics"`
	FailureMessages                          []string                               `json:"failureMessages"`
	NumberOfHealthyVSeriesMonitoringSessions int64                                  `json:"numberOfHealthyVSeriesMonitoringSessions"`
	TotalVSeriesMonitoringSessions           int64                                  `json:"totalVseriesMonitoringSessions"`
	NumberOfHealthyTargetMonitoringSessions  int64                                  `json:"numberOfHealthyTargetMonitoringSessions"`
	TotalTargetMonitoringSessions            int64                                  `json:"totalTargetMonitoringSessions"`
	DisplayNumTargets                        bool                                   `json:"displayNumTargets"`
}

type fmUnifiedMonitoringSessionNodeStatus struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IPAddress string `json:"ipAddress"`
}

func (d *UnifiedMonitoringSessionsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_unified_monitoring_sessions"
}

func (d *UnifiedMonitoringSessionsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Read-only data source for cloud unified monitoring sessions shown on the FM landing page for aws or azure.",
		Attributes: map[string]schema.Attribute{
			"platform": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Cloud platform for the unified monitoring session landing page endpoint. Valid values are aws and azure.",
				Validators: []validator.String{
					stringvalidator.OneOf("aws", "azure"),
				},
			},
			"total_items": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "Total number of unified monitoring sessions returned by FM.",
			},
			"cloud_landing_page_data": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Unified monitoring sessions returned by the cloud landing page endpoint.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"monitor_session_id":                 schema.StringAttribute{Computed: true},
						"monitoring_session_alias":           schema.StringAttribute{Computed: true},
						"alarms":                             schema.StringAttribute{Computed: true},
						"tools":                              schema.StringAttribute{Computed: true},
						"monitoring_domain_id":               schema.StringAttribute{Computed: true},
						"monitoring_domain_alias":            schema.StringAttribute{Computed: true},
						"deploy_status":                      schema.StringAttribute{Computed: true},
						"platform":                           schema.StringAttribute{Computed: true},
						"health_status":                      schema.StringAttribute{Computed: true},
						"no_of_healthy_vseries_nodes":        schema.StringAttribute{Computed: true},
						"total_no_of_vseries_nodes":          schema.StringAttribute{Computed: true},
						"uctv_filtering_enabled":             schema.BoolAttribute{Computed: true},
						"uctv_precryption_enabled":           schema.BoolAttribute{Computed: true},
						"uctv_precryption_filtering_enabled": schema.BoolAttribute{Computed: true},
						"vseries_node_ids":                   schema.ListAttribute{ElementType: types.StringType, Computed: true},
						"distribute_traffic":                 schema.BoolAttribute{Computed: true},
						"uctv_mirror_traffic_enabled":        schema.BoolAttribute{Computed: true},
						"connection_ids":                     schema.ListAttribute{ElementType: types.StringType, Computed: true},
						"connection_aliases":                 schema.ListAttribute{ElementType: types.StringType, Computed: true},
						"no_of_healthy_target_sources":       schema.StringAttribute{Computed: true},
						"total_no_of_target_sources":         schema.StringAttribute{Computed: true},
						"monitoring_session_status_response": schema.SingleNestedAttribute{
							Computed: true,
							Attributes: map[string]schema.Attribute{
								"monitoring_session_id":   schema.StringAttribute{Computed: true},
								"alias":                   schema.StringAttribute{Computed: true},
								"monitoring_domain_id":    schema.StringAttribute{Computed: true},
								"monitoring_domain_alias": schema.StringAttribute{Computed: true},
								"status":                  schema.StringAttribute{Computed: true},
								"monitoring_session_status_by_connection": schema.ListNestedAttribute{
									Computed: true,
									NestedObject: schema.NestedAttributeObject{
										Attributes: map[string]schema.Attribute{
											"conn_id":                                       schema.StringAttribute{Computed: true},
											"conn_alias":                                    schema.StringAttribute{Computed: true},
											"uctv_filtering_enabled":                        schema.BoolAttribute{Computed: true},
											"platform":                                      schema.StringAttribute{Computed: true},
											"alias":                                         schema.StringAttribute{Computed: true},
											"deployment_start_time":                         schema.Int64Attribute{Computed: true},
											"deployment_end_time":                           schema.Int64Attribute{Computed: true},
											"operation":                                     schema.StringAttribute{Computed: true},
											"deployment_status":                             schema.StringAttribute{Computed: true},
											"num_targets_deployed_success":                  schema.Int64Attribute{Computed: true},
											"num_targets_deployed_failure":                  schema.Int64Attribute{Computed: true},
											"num_vseries_deployed_success":                  schema.Int64Attribute{Computed: true},
											"num_vseries_deployed_failure":                  schema.Int64Attribute{Computed: true},
											"num_targets_undeployed_success":                schema.Int64Attribute{Computed: true},
											"num_targets_undeployed_failure":                schema.Int64Attribute{Computed: true},
											"num_vseries_undeployed_success":                schema.Int64Attribute{Computed: true},
											"num_vseries_undeployed_failure":                schema.Int64Attribute{Computed: true},
											"targets_deployed_failure":                      unifiedMonitoringSessionNodeStatusListAttribute(),
											"vseries_deployed_success":                      unifiedMonitoringSessionNodeStatusListAttribute(),
											"vseries_deployed_failure":                      unifiedMonitoringSessionNodeStatusListAttribute(),
											"targets_undeployed_failure":                    unifiedMonitoringSessionNodeStatusListAttribute(),
											"vseries_undeployed_failure":                    unifiedMonitoringSessionNodeStatusListAttribute(),
											"targets_and_nodes_synced":                      unifiedMonitoringSessionNodeStatusListAttribute(),
											"num_of_unlicensed_nics":                        schema.Int64Attribute{Computed: true},
											"num_of_unlicensed_targets":                     schema.Int64Attribute{Computed: true},
											"mon_session_unlicensed_nics":                   unifiedMonitoringSessionNodeStatusListAttribute(),
											"failure_messages":                              schema.ListAttribute{ElementType: types.StringType, Computed: true},
											"number_of_healthy_vseries_monitoring_sessions": schema.Int64Attribute{Computed: true},
											"total_vseries_monitoring_sessions":             schema.Int64Attribute{Computed: true},
											"number_of_healthy_target_monitoring_sessions":  schema.Int64Attribute{Computed: true},
											"total_target_monitoring_sessions":              schema.Int64Attribute{Computed: true},
											"display_num_targets":                           schema.BoolAttribute{Computed: true},
										},
									},
								},
							},
						},
						"monitoring_session_ids":              schema.ListAttribute{ElementType: types.StringType, Computed: true},
						"no_of_deploy_success_target_sources": schema.Int64Attribute{Computed: true},
						"no_of_deploy_failed_target_sources":  schema.Int64Attribute{Computed: true},
						"no_of_deploy_success_vseries_nodes":  schema.Int64Attribute{Computed: true},
						"no_of_deploy_failed_vseries_nodes":   schema.Int64Attribute{Computed: true},
						"centralized_node_conn_id":            schema.StringAttribute{Computed: true},
						"sbi_logging_enabled":                 schema.BoolAttribute{Computed: true},
						"gvhttp2_logging_enabled":             schema.BoolAttribute{Computed: true},
						"cloud5g_logging_enabled":             schema.BoolAttribute{Computed: true},
						"uniform_traffic_policy":              schema.BoolAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *UnifiedMonitoringSessionsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *UnifiedMonitoringSessionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.fmClient == nil {
		resp.Diagnostics.AddError("Provider not configured", "FM client is nil.")
		return
	}

	var data UnifiedMonitoringSessionsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	platform, err := normalizeUnifiedMonitoringPlatform(data.Platform.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid platform", err.Error())
		return
	}
	data.Platform = types.StringValue(platform)

	responseBytes, err := d.fmClient.DoRequest(
		ctx,
		"GET",
		unifiedMonitoringSessionsLandingPagePath,
		map[string]string{"platform": platform},
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read unified monitoring sessions", err.Error())
		return
	}

	if err := d.setStateFromResponse(&data, responseBytes); err != nil {
		resp.Diagnostics.AddError("Unable to parse unified monitoring sessions response", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (d *UnifiedMonitoringSessionsDataSource) setStateFromResponse(data *UnifiedMonitoringSessionsDataSourceModel, respBytes []byte) error {
	var fmResp fmUnifiedMonitoringSessionsLandingPageResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return fmt.Errorf("unable to parse unified monitoring sessions response: %w", err)
	}

	platform := strings.TrimSpace(data.Platform.ValueString())
	if platform == "" && len(fmResp.CloudLandingPageData) > 0 {
		platform = strings.TrimSpace(fmResp.CloudLandingPageData[0].Platform)
	}
	platform, err := normalizeUnifiedMonitoringPlatform(platform)
	if err != nil {
		return err
	}

	platformType, err := unifiedMonitoringPlatformType(platform)
	if err != nil {
		return err
	}

	data.Platform = types.StringValue(platform)
	data.TotalItems = types.Int64Value(fmResp.Context.TotalItems)
	data.CloudLandingPageData = make([]UnifiedMonitoringSessionSummaryModel, 0, len(fmResp.CloudLandingPageData))

	for _, item := range fmResp.CloudLandingPageData {
		itemPlatform := platform
		if strings.TrimSpace(item.Platform) != "" {
			normalizedPlatform, err := normalizeUnifiedMonitoringPlatform(item.Platform)
			if err != nil {
				return err
			}
			itemPlatform = normalizedPlatform
		}

		itemPlatformType, err := unifiedMonitoringPlatformType(itemPlatform)
		if err != nil {
			return err
		}

		monitorSessionID, err := typedIDOrNull(commonutils.ModuleUnifiedMonitoringSess, itemPlatformType, item.MonitorSessionID)
		if err != nil {
			return err
		}
		monitoringDomainID, err := typedIDOrNull(commonutils.ModuleMonitoringDomain, itemPlatformType, item.MonitoringDomainID)
		if err != nil {
			return err
		}
		centralizedNodeConnID, err := typedIDOrNull(commonutils.ModuleConnection, itemPlatformType, item.CentralizedNodeConnID)
		if err != nil {
			return err
		}
		connectionIDs, err := typedIDListFromCSV(commonutils.ModuleConnection, itemPlatformType, item.ConnectionIDs)
		if err != nil {
			return err
		}
		monitoringSessionIDs, err := typedIDListFromSlice(commonutils.ModuleMonitoringSess, itemPlatformType, item.MonitoringSessionIDs)
		if err != nil {
			return err
		}
		statusResponse, err := buildUnifiedMonitoringSessionStatusResponseModel(item.MonitoringSessionStatusResponse, itemPlatformType)
		if err != nil {
			return err
		}

		data.CloudLandingPageData = append(data.CloudLandingPageData, UnifiedMonitoringSessionSummaryModel{
			MonitorSessionID:                monitorSessionID,
			MonitoringSessionAlias:          types.StringValue(item.MonitoringSessionAlias),
			Alarms:                          types.StringValue(item.Alarms),
			Tools:                           types.StringValue(item.Tools),
			MonitoringDomainID:              monitoringDomainID,
			MonitoringDomainAlias:           types.StringValue(item.MonitoringDomainAlias),
			DeployStatus:                    types.StringValue(item.DeployStatus),
			Platform:                        types.StringValue(itemPlatform),
			HealthStatus:                    types.StringValue(item.HealthStatus),
			NoOfHealthyVSeriesNodes:         types.StringValue(item.NoOfHealthyVSeriesNodes),
			TotalNoOfVSeriesNodes:           types.StringValue(item.TotalNoOfVSeriesNodes),
			UCTVFilteringEnabled:            types.BoolValue(item.UCTVFilteringEnabled),
			UCTVPrecryptionEnabled:          types.BoolValue(item.UCTVPrecryptionEnabled),
			UCTVPrecryptionFilteringEnabled: types.BoolValue(item.UCTVPrecryptionFilteringEnabled),
			VSeriesNodeIDs:                  stringListValues(splitCSV(item.VSeriesNodeIDs)),
			DistributeTraffic:               types.BoolValue(item.DistributeTraffic),
			UCTVMirrorTrafficEnabled:        types.BoolValue(item.UCTVMirrorTrafficEnabled),
			ConnectionIDs:                   connectionIDs,
			ConnectionAliases:               stringListValues(splitCSV(item.ConnectionAliases)),
			NoOfHealthyTargetSources:        types.StringValue(item.NoOfHealthyTargetSources),
			TotalNoOfTargetSources:          types.StringValue(item.TotalNoOfTargetSources),
			MonitoringSessionStatusResponse: statusResponse,
			MonitoringSessionIDs:            monitoringSessionIDs,
			NoOfDeploySuccessTargetSources:  types.Int64Value(item.NoOfDeploySuccessTargetSources),
			NoOfDeployFailedTargetSources:   types.Int64Value(item.NoOfDeployFailedTargetSources),
			NoOfDeploySuccessVSeriesNodes:   types.Int64Value(item.NoOfDeploySuccessVSeriesNodes),
			NoOfDeployFailedVSeriesNodes:    types.Int64Value(item.NoOfDeployFailedVSeriesNodes),
			CentralizedNodeConnID:           centralizedNodeConnID,
			SBILoggingEnabled:               types.BoolValue(item.SBILoggingEnabled),
			GVHTTP2LoggingEnabled:           types.BoolValue(item.GVHTTP2LoggingEnabled),
			Cloud5GLoggingEnabled:           types.BoolValue(item.Cloud5GLoggingEnabled),
			UniformTrafficPolicy:            types.BoolValue(item.UniformTrafficPolicy),
		})
	}

	if data.TotalItems.IsNull() || data.TotalItems.ValueInt64() == 0 {
		data.TotalItems = types.Int64Value(int64(len(data.CloudLandingPageData)))
	}

	_ = platformType
	return nil
}

func unifiedMonitoringSessionNodeStatusListAttribute() schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Computed: true,
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"id":         schema.StringAttribute{Computed: true},
				"name":       schema.StringAttribute{Computed: true},
				"ip_address": schema.StringAttribute{Computed: true},
			},
		},
	}
}

func buildUnifiedMonitoringSessionStatusResponseModel(fmStatus fmUnifiedMonitoringSessionStatusResponse, platformType commonutils.Type) (UnifiedMonitoringSessionStatusResponseModel, error) {
	monitoringSessionID, err := typedIDOrNull(commonutils.ModuleUnifiedMonitoringSess, platformType, fmStatus.MonitoringSessionID)
	if err != nil {
		return UnifiedMonitoringSessionStatusResponseModel{}, err
	}
	monitoringDomainID, err := typedIDOrNull(commonutils.ModuleMonitoringDomain, platformType, fmStatus.MonitoringDomainID)
	if err != nil {
		return UnifiedMonitoringSessionStatusResponseModel{}, err
	}

	model := UnifiedMonitoringSessionStatusResponseModel{
		MonitoringSessionID:                 monitoringSessionID,
		Alias:                               types.StringValue(fmStatus.Alias),
		MonitoringDomainID:                  monitoringDomainID,
		MonitoringDomainAlias:               types.StringValue(fmStatus.MonitoringDomainAlias),
		Status:                              types.StringValue(fmStatus.Status),
		MonitoringSessionStatusByConnection: make([]UnifiedMonitoringSessionConnectionStatusModel, 0, len(fmStatus.MonitoringSessionStatusByConnection)),
	}

	for _, connStatus := range fmStatus.MonitoringSessionStatusByConnection {
		connID, err := typedIDOrNull(commonutils.ModuleConnection, platformType, connStatus.ConnID)
		if err != nil {
			return UnifiedMonitoringSessionStatusResponseModel{}, err
		}

		model.MonitoringSessionStatusByConnection = append(model.MonitoringSessionStatusByConnection, UnifiedMonitoringSessionConnectionStatusModel{
			ConnID:                                   connID,
			ConnAlias:                                types.StringValue(connStatus.ConnAlias),
			UCTVFilteringEnabled:                     types.BoolValue(connStatus.UCTVFilteringEnabled),
			Platform:                                 types.StringValue(connStatus.Platform),
			Alias:                                    types.StringValue(connStatus.Alias),
			DeploymentStartTime:                      types.Int64Value(connStatus.DeploymentStartTime),
			DeploymentEndTime:                        types.Int64Value(connStatus.DeploymentEndTime),
			Operation:                                types.StringValue(connStatus.Operation),
			DeploymentStatus:                         types.StringValue(connStatus.DeploymentStatus),
			NumTargetsDeployedSuccess:                types.Int64Value(connStatus.NumTargetsDeployedSuccess),
			NumTargetsDeployedFailure:                types.Int64Value(connStatus.NumTargetsDeployedFailure),
			NumVSeriesDeployedSuccess:                types.Int64Value(connStatus.NumVSeriesDeployedSuccess),
			NumVSeriesDeployedFailure:                types.Int64Value(connStatus.NumVSeriesDeployedFailure),
			NumTargetsUndeployedSuccess:              types.Int64Value(connStatus.NumTargetsUndeployedSuccess),
			NumTargetsUndeployedFailure:              types.Int64Value(connStatus.NumTargetsUndeployedFailure),
			NumVSeriesUndeployedSuccess:              types.Int64Value(connStatus.NumVSeriesUndeployedSuccess),
			NumVSeriesUndeployedFailure:              types.Int64Value(connStatus.NumVSeriesUndeployedFailure),
			TargetsDeployedFailure:                   buildUnifiedMonitoringSessionNodeStatusModels(connStatus.TargetsDeployedFailure),
			VSeriesDeployedSuccess:                   buildUnifiedMonitoringSessionNodeStatusModels(connStatus.VSeriesDeployedSuccess),
			VSeriesDeployedFailure:                   buildUnifiedMonitoringSessionNodeStatusModels(connStatus.VSeriesDeployedFailure),
			TargetsUndeployedFailure:                 buildUnifiedMonitoringSessionNodeStatusModels(connStatus.TargetsUndeployedFailure),
			VSeriesUndeployedFailure:                 buildUnifiedMonitoringSessionNodeStatusModels(connStatus.VSeriesUndeployedFailure),
			TargetsAndNodesSynced:                    buildUnifiedMonitoringSessionNodeStatusModels(connStatus.TargetsAndNodesSynced),
			NumOfUnlicensedNICs:                      types.Int64Value(connStatus.NumOfUnlicensedNICs),
			NumOfUnlicensedTargets:                   types.Int64Value(connStatus.NumOfUnlicensedTargets),
			MonSessionUnlicensedNICs:                 buildUnifiedMonitoringSessionNodeStatusModels(connStatus.MonSessionUnlicensedNICs),
			FailureMessages:                          stringListValues(connStatus.FailureMessages),
			NumberOfHealthyVSeriesMonitoringSessions: types.Int64Value(connStatus.NumberOfHealthyVSeriesMonitoringSessions),
			TotalVSeriesMonitoringSessions:           types.Int64Value(connStatus.TotalVSeriesMonitoringSessions),
			NumberOfHealthyTargetMonitoringSessions:  types.Int64Value(connStatus.NumberOfHealthyTargetMonitoringSessions),
			TotalTargetMonitoringSessions:            types.Int64Value(connStatus.TotalTargetMonitoringSessions),
			DisplayNumTargets:                        types.BoolValue(connStatus.DisplayNumTargets),
		})
	}

	return model, nil
}

func buildUnifiedMonitoringSessionNodeStatusModels(items []fmUnifiedMonitoringSessionNodeStatus) []UnifiedMonitoringSessionNodeStatusModel {
	models := make([]UnifiedMonitoringSessionNodeStatusModel, 0, len(items))
	for _, item := range items {
		models = append(models, UnifiedMonitoringSessionNodeStatusModel{
			ID:        types.StringValue(item.ID),
			Name:      types.StringValue(item.Name),
			IPAddress: types.StringValue(item.IPAddress),
		})
	}
	return models
}

func typedIDOrNull(mod commonutils.Module, typ commonutils.Type, rawID string) (types.String, error) {
	trimmed := strings.TrimSpace(rawID)
	if trimmed == "" {
		return types.StringNull(), nil
	}

	typedID, err := commonutils.MakeTypedID(mod, typ, trimmed)
	if err != nil {
		return types.StringNull(), err
	}
	return types.StringValue(typedID), nil
}

func typedIDListFromSlice(mod commonutils.Module, typ commonutils.Type, rawIDs []string) ([]types.String, error) {
	items := make([]types.String, 0, len(rawIDs))
	for _, rawID := range rawIDs {
		trimmed := strings.TrimSpace(rawID)
		if trimmed == "" {
			continue
		}
		typedID, err := commonutils.MakeTypedID(mod, typ, trimmed)
		if err != nil {
			return nil, err
		}
		items = append(items, types.StringValue(typedID))
	}
	return items, nil
}

func typedIDListFromCSV(mod commonutils.Module, typ commonutils.Type, rawIDs string) ([]types.String, error) {
	return typedIDListFromSlice(mod, typ, splitCSV(rawIDs))
}

func stringListValues(items []string) []types.String {
	values := make([]types.String, 0, len(items))
	for _, item := range items {
		values = append(values, types.StringValue(item))
	}
	return values
}

func splitCSV(input string) []string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return []string{}
	}

	parts := strings.Split(trimmed, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			items = append(items, part)
		}
	}
	return items
}

func normalizeUnifiedMonitoringPlatform(platform string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "aws", "azure":
		return strings.ToLower(strings.TrimSpace(platform)), nil
	default:
		return "", fmt.Errorf("invalid platform %q: expected one of aws, azure", platform)
	}
}

func unifiedMonitoringPlatformType(platform string) (commonutils.Type, error) {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "aws":
		return commonutils.TypeAWS, nil
	case "azure":
		return commonutils.TypeAzure, nil
	default:
		return "", fmt.Errorf("unsupported unified monitoring session platform %q", platform)
	}
}
