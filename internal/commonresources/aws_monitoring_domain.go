//  Copyright (c) 2017-2026 Gigamon, Inc. All rights reserved.
//
//  Author: Gigamon Terraform Team (gigamon-terraform-team@gigamon.com)
//
//  This program is free software: you can redistribute it and/or modify
//  it under the terms of the GNU General Public License as published by
//  the Free Software Foundation, version 3 of the License.
//
//  This program is distributed in the hope that it will be useful,
//  but WITHOUT ANY WARRANTY; without even the implied warranty of
//  MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
//  GNU General Public License for more details.
//
//  You should have received a copy of the GNU General Public License
//  along with this program. If not, see <https://www.gnu.org/licenses/>

package commonresources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	stdpath "path"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commondatasources"
	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

const awsVisibilityDomainBasePath = "api/v1.3/cloud/aws/visibilityDomain"

var awsVisibilityDomainNameRegex = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &AWSMonitoringDomain{}
var _ resource.ResourceWithImportState = &AWSMonitoringDomain{}
var _ resource.ResourceWithValidateConfig = &AWSMonitoringDomain{}

// NewAWSMonitoringDomain manages AWS visibility domains in inline mode.
func NewAWSMonitoringDomain() resource.Resource {
	return &AWSMonitoringDomain{}
}

type AWSMonitoringDomain struct {
	fmClient *fmclient.FmClient
}

type AWSMonitoringDomainModel struct {
	ID                          types.String                         `tfsdk:"id"`
	Name                        types.String                         `tfsdk:"name"`
	TappingMethod               types.String                         `tfsdk:"tapping_method"`
	UseLoadBalancer             types.Bool                           `tfsdk:"use_load_balancer"`
	UserLaunched                types.Bool                           `tfsdk:"user_launched"`
	UsePublicIPForNotifications types.Bool                           `tfsdk:"use_public_ip_for_notifications"`
	DualStackPreferIPv6         types.Bool                           `tfsdk:"dual_stack_prefer_ipv6"`
	Connections                 []AWSMonitoringDomainConnectionModel `tfsdk:"connections"`
}

type AWSMonitoringDomainConnectionModel struct {
	ID           types.String                  `tfsdk:"id"`
	Alias        types.String                  `tfsdk:"alias"`
	RegionName   types.String                  `tfsdk:"region_name"`
	CredentialID types.String                  `tfsdk:"credential_id"`
	VPCs         []AWSMonitoringDomainVPCModel `tfsdk:"vpcs"`
}

type AWSMonitoringDomainVPCModel struct {
	OwnerID types.String `tfsdk:"owner_id"`
	ID      types.String `tfsdk:"id"`
	Name    types.String `tfsdk:"name"`
}

type fmAWSVisibilityDomainVPC struct {
	OwnerID string `json:"ownerId"`
	ID      string `json:"id"`
	Name    string `json:"name"`
}

type fmAWSVisibilityDomainConnection struct {
	ID                  string                     `json:"id,omitempty"`
	Alias               string                     `json:"alias"`
	RegionName          string                     `json:"regionName"`
	AuthType            string                     `json:"authType,omitempty"`
	TappingMethod       string                     `json:"tappingMethod,omitempty"`
	MonitoringDomainID  string                     `json:"monitoringDomainId,omitempty"`
	SecureMirrorTraffic bool                       `json:"secureMirrorTraffic,omitempty"`
	CredentialID        string                     `json:"credentialId"`
	VPCs                []fmAWSVisibilityDomainVPC `json:"vpcs"`
}

type fmAWSVisibilityDomain struct {
	ID                          string                            `json:"id,omitempty"`
	Name                        string                            `json:"name,omitempty"`
	TappingMethod               string                            `json:"tappingMethod,omitempty"`
	MTU                         int32                             `json:"mtu,omitempty"`
	UserLaunched                bool                              `json:"userLaunched,omitempty"`
	UseLoadBalancer             bool                              `json:"useLoadBalancer,omitempty"`
	Connections                 []fmAWSVisibilityDomainConnection `json:"connections,omitempty"`
	GVTapFilteringEnabled       bool                              `json:"gvTapFilteringEnabled,omitempty"`
	DualStackPreferIPv6         bool                              `json:"dualStackPreferIPv6,omitempty"`
	UsePublicIPForNotifications bool                              `json:"usePublicIpForNotifications,omitempty"`
	UCTVFilteringEnabled        bool                              `json:"uctVFilteringEnabled,omitempty"`
}

type fmAWSVisibilityDomainResponse struct {
	AWSVisibilityDomain fmAWSVisibilityDomain `json:"awsVisibilityDomain"`
}

type fmAWSVisibilityDomainPayload struct {
	ID                          string                            `json:"id,omitempty"`
	Name                        string                            `json:"name"`
	TappingMethod               string                            `json:"tappingMethod"`
	UseLoadBalancer             bool                              `json:"useLoadBalancer"`
	UserLaunched                bool                              `json:"userLaunched"`
	UsePublicIPForNotifications *bool                             `json:"usePublicIpForNotifications,omitempty"`
	DualStackPreferIPv6         bool                              `json:"dualStackPreferIPv6"`
	Connections                 []fmAWSVisibilityDomainConnection `json:"connections"`
}

func (r *AWSMonitoringDomain) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_aws_monitoring_domain"
}

func (r *AWSMonitoringDomain) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Gigamon AWS Monitoring Domain in inline mode.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Typed ID of this AWS monitoring domain.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the monitoring domain.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(
						awsVisibilityDomainNameRegex,
						`Only alphanumeric, "-" and "_" are allowed`,
					),
				},
			},
			"tapping_method": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Tapping method for the monitoring domain. Only inline is supported.",
				Validators: []validator.String{
					stringvalidator.OneOf("inline"),
				},
			},
			"use_load_balancer": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Must be true for inline monitoring domains.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"user_launched": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Controls payload behavior when creating or updating the monitoring domain.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"use_public_ip_for_notifications": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether notifications should use a public IP address.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"dual_stack_prefer_ipv6": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Prefer IPv6 when both stacks are available.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"connections": schema.ListNestedAttribute{
				Required:            true,
				MarkdownDescription: "At least one AWS connection is required.",
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Typed ID of the AWS connection created or associated with this monitoring domain connection entry.",
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"alias": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Connection alias.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
								stringvalidator.RegexMatches(
									awsVisibilityDomainNameRegex,
									`Only alphanumeric, "-" and "_" are allowed`,
								),
							},
						},
						"region_name": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "AWS region name.",
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.RequiresReplace(),
							},
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
								stringvalidator.RegexMatches(
									awsVisibilityDomainNameRegex,
									`Only alphanumeric, "-" and "_" are allowed`,
								),
							},
						},
						"credential_id": schema.StringAttribute{
							Optional:            true,
							Computed:            true,
							MarkdownDescription: "AWS credential ID, raw UUID or typed ID. The provider preserves the configured value in state.",
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.RequiresReplace(),
							},
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"vpcs": schema.ListNestedAttribute{
							Required:            true,
							MarkdownDescription: "At least one VPC is required.",
							Validators: []validator.List{
								listvalidator.SizeAtLeast(1),
							},
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"owner_id": schema.StringAttribute{
										Required:            true,
										MarkdownDescription: "AWS account owner ID.",
										Validators: []validator.String{
											stringvalidator.LengthAtLeast(1),
										},
									},
									"id": schema.StringAttribute{
										Required:            true,
										MarkdownDescription: "AWS VPC ID.",
										Validators: []validator.String{
											stringvalidator.LengthAtLeast(1),
										},
									},
									"name": schema.StringAttribute{
										Required:            true,
										MarkdownDescription: "AWS VPC name.",
										Validators: []validator.String{
											stringvalidator.LengthAtLeast(1),
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (r *AWSMonitoringDomain) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	fmClient, ok := req.ProviderData.(*fmclient.FmClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *fmclient.FmClient, got: %T. Report the issue to Gigamon", req.ProviderData),
		)
		return
	}

	r.fmClient = fmClient
}

func (r *AWSMonitoringDomain) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data AWSMonitoringDomainModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateAWSMonitoringDomainConfig(data, true); err != nil {
		resp.Diagnostics.AddError("Invalid AWS monitoring domain configuration", err.Error())
	}
}

func (r *AWSMonitoringDomain) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data AWSMonitoringDomainModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload, err := buildAWSMonitoringDomainPayload(data, true)
	if err != nil {
		resp.Diagnostics.AddError("Invalid AWS monitoring domain configuration", err.Error())
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create AWS monitoring domain payload", err.Error())
		return
	}

	respBytes, responseHeaders, err := r.fmClient.DoRequestWithHeaders(
		ctx,
		"POST",
		awsVisibilityDomainBasePath,
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		r.addCreateRollbackError(resp, ctx, "", data.Name.ValueString(), "Unable to create AWS monitoring domain", err, false)
		return
	}

	rawID := extractAWSMonitoringDomainID(respBytes)
	if rawID == "" {
		rawID = extractAWSMonitoringDomainIDFromLocation(responseHeaders.Get("Location"))
	}
	if rawID == "" {
		rawID, err = r.findAWSMonitoringDomainIDByName(ctx, data.Name.ValueString())
		if err != nil {
			r.addCreateRollbackError(resp, ctx, "", data.Name.ValueString(), "Unable to locate AWS monitoring domain after create", err, true)
			return
		}
	}

	respBytes, err = r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", awsVisibilityDomainBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		r.addCreateRollbackError(resp, ctx, rawID, data.Name.ValueString(), "Unable to read AWS monitoring domain after create", err, true)
		return
	}

	if err := r.setStateFromResponse(&data, respBytes); err != nil {
		r.addCreateRollbackError(resp, ctx, rawID, data.Name.ValueString(), "Unable to read AWS monitoring domain after create", err, true)
		return
	}

	stateDiags := resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(stateDiags...)
	if stateDiags.HasError() {
		r.addCreateRollbackError(resp, ctx, rawID, data.Name.ValueString(), "Unable to persist AWS monitoring domain state after create", fmt.Errorf("state update failed after FM created the monitoring domain"), true)
	}
}

func (r *AWSMonitoringDomain) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AWSMonitoringDomainModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeMaybeTypedID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", awsVisibilityDomainBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		if isDeletedAWSMonitoringDomainError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read AWS monitoring domain", err.Error())
		return
	}

	if err := r.setStateFromResponse(&data, respBytes); err != nil {
		resp.Diagnostics.AddError("Unable to set AWS monitoring domain state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AWSMonitoringDomain) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data AWSMonitoringDomainModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeMaybeTypedID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	payload, err := buildAWSMonitoringDomainPayload(data, false)
	if err != nil {
		resp.Diagnostics.AddError("Invalid AWS monitoring domain configuration", err.Error())
		return
	}
	payload.ID = rawID

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create AWS monitoring domain payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"PUT",
		fmt.Sprintf("%s/%s", awsVisibilityDomainBasePath, rawID),
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update AWS monitoring domain", err.Error())
		return
	}

	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", awsVisibilityDomainBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read AWS monitoring domain after update", err.Error())
		return
	}

	if err := r.setStateFromResponse(&data, respBytes); err != nil {
		resp.Diagnostics.AddError("Unable to set AWS monitoring domain state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AWSMonitoringDomain) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AWSMonitoringDomainModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeMaybeTypedID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"DELETE",
		fmt.Sprintf("%s/%s", awsVisibilityDomainBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		if isDeletedAWSMonitoringDomainError(err) {
			return
		}
		resp.Diagnostics.AddError("Unable to delete AWS monitoring domain", err.Error())
	}
}

func (r *AWSMonitoringDomain) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func validateAWSMonitoringDomainConfig(data AWSMonitoringDomainModel, allowUnknowns bool) error {
	if isMissingRequiredString(data.TappingMethod, allowUnknowns) {
		return fmt.Errorf("tapping_method is required")
	}
	if !data.TappingMethod.IsUnknown() && data.TappingMethod.ValueString() != "inline" {
		return fmt.Errorf("tapping_method must be inline")
	}

	if !data.UseLoadBalancer.IsNull() && !data.UseLoadBalancer.IsUnknown() && !data.UseLoadBalancer.ValueBool() {
		return fmt.Errorf("use_load_balancer must be true for inline monitoring domains")
	}

	if len(data.Connections) == 0 {
		return fmt.Errorf("connections must contain at least one connection")
	}

	for connIdx, conn := range data.Connections {
		if err := validateAWSVisibilityDomainNameField("connections[%d].alias", connIdx, conn.Alias, allowUnknowns); err != nil {
			return err
		}
		if err := validateAWSVisibilityDomainNameField("connections[%d].region_name", connIdx, conn.RegionName, allowUnknowns); err != nil {
			return err
		}
		if isMissingRequiredString(conn.CredentialID, allowUnknowns) {
			return fmt.Errorf("connections[%d].credential_id is required", connIdx)
		}
		if len(conn.VPCs) == 0 {
			return fmt.Errorf("connections[%d].vpcs must contain at least one VPC", connIdx)
		}
		for vpcIdx, vpc := range conn.VPCs {
			if isMissingRequiredString(vpc.OwnerID, allowUnknowns) {
				return fmt.Errorf("connections[%d].vpcs[%d].owner_id is required", connIdx, vpcIdx)
			}
			if isMissingRequiredString(vpc.ID, allowUnknowns) {
				return fmt.Errorf("connections[%d].vpcs[%d].id is required", connIdx, vpcIdx)
			}
			if isMissingRequiredString(vpc.Name, allowUnknowns) {
				return fmt.Errorf("connections[%d].vpcs[%d].name is required", connIdx, vpcIdx)
			}
		}
	}

	if isMissingRequiredString(data.Name, allowUnknowns) {
		return fmt.Errorf("name is required")
	}
	if !data.Name.IsUnknown() && !awsVisibilityDomainNameRegex.MatchString(data.Name.ValueString()) {
		return fmt.Errorf("name may contain only alphanumeric characters, hyphen, and underscore")
	}

	return nil
}

func validateAWSVisibilityDomainNameField(fieldName string, index int, value types.String, allowUnknowns bool) error {
	if isMissingRequiredString(value, allowUnknowns) {
		return fmt.Errorf("%s is required", fmt.Sprintf(fieldName, index))
	}
	if !value.IsUnknown() && !awsVisibilityDomainNameRegex.MatchString(value.ValueString()) {
		return fmt.Errorf("%s may contain only alphanumeric characters, hyphen, and underscore", fmt.Sprintf(fieldName, index))
	}
	return nil
}

func buildAWSMonitoringDomainPayload(data AWSMonitoringDomainModel, includeRequestOnlyFields bool) (fmAWSVisibilityDomainPayload, error) {
	if err := validateAWSMonitoringDomainConfig(data, false); err != nil {
		return fmAWSVisibilityDomainPayload{}, err
	}

	useLoadBalancer := boolValueOrDefault(data.UseLoadBalancer, true)
	userLaunched := boolValueOrDefault(data.UserLaunched, false)
	dualStackPreferIPv6 := boolValueOrDefault(data.DualStackPreferIPv6, false)

	connections := make([]fmAWSVisibilityDomainConnection, 0, len(data.Connections))
	for _, conn := range data.Connections {
		connectionID := ""
		if !conn.ID.IsNull() && !conn.ID.IsUnknown() && strings.TrimSpace(conn.ID.ValueString()) != "" {
			var err error
			connectionID, err = normalizeMaybeTypedID(conn.ID.ValueString())
			if err != nil {
				return fmAWSVisibilityDomainPayload{}, fmt.Errorf("invalid connection id for connection %q: %w", conn.Alias.ValueString(), err)
			}
		}

		credentialID, err := normalizeMaybeTypedID(conn.CredentialID.ValueString())
		if err != nil {
			return fmAWSVisibilityDomainPayload{}, fmt.Errorf("invalid credential_id for connection %q: %w", conn.Alias.ValueString(), err)
		}

		vpcs := make([]fmAWSVisibilityDomainVPC, 0, len(conn.VPCs))
		for _, vpc := range conn.VPCs {
			vpcs = append(vpcs, fmAWSVisibilityDomainVPC{
				OwnerID: strings.TrimSpace(vpc.OwnerID.ValueString()),
				ID:      strings.TrimSpace(vpc.ID.ValueString()),
				Name:    strings.TrimSpace(vpc.Name.ValueString()),
			})
		}

		connections = append(connections, fmAWSVisibilityDomainConnection{
			ID:           connectionID,
			Alias:        strings.TrimSpace(conn.Alias.ValueString()),
			RegionName:   strings.TrimSpace(conn.RegionName.ValueString()),
			CredentialID: credentialID,
			VPCs:         vpcs,
		})
	}

	payload := fmAWSVisibilityDomainPayload{
		Name:                strings.TrimSpace(data.Name.ValueString()),
		TappingMethod:       strings.TrimSpace(data.TappingMethod.ValueString()),
		UseLoadBalancer:     useLoadBalancer,
		UserLaunched:        userLaunched,
		DualStackPreferIPv6: dualStackPreferIPv6,
		Connections:         connections,
	}

	if includeRequestOnlyFields {
		if !data.UserLaunched.IsNull() && !data.UserLaunched.IsUnknown() && data.UserLaunched.ValueBool() {
			payload.UsePublicIPForNotifications = nil
		} else if data.UsePublicIPForNotifications.IsNull() || data.UsePublicIPForNotifications.IsUnknown() {
			defaultFalse := false
			payload.UsePublicIPForNotifications = &defaultFalse
		} else {
			value := data.UsePublicIPForNotifications.ValueBool()
			payload.UsePublicIPForNotifications = &value
		}
	}

	return payload, nil
}

func (r *AWSMonitoringDomain) setStateFromResponse(data *AWSMonitoringDomainModel, respBytes []byte) error {
	var fmResp fmAWSVisibilityDomainResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return fmt.Errorf("unable to parse AWS monitoring domain response: %w", err)
	}

	if strings.TrimSpace(fmResp.AWSVisibilityDomain.ID) == "" {
		return fmt.Errorf("AWS monitoring domain response missing id")
	}

	typedID, err := commonutils.MakeTypedID(commonutils.ModuleMonitoringDomain, commonutils.TypeAWS, fmResp.AWSVisibilityDomain.ID)
	if err != nil {
		return err
	}

	data.ID = types.StringValue(typedID)
	data.Name = types.StringValue(fmResp.AWSVisibilityDomain.Name)
	data.TappingMethod = types.StringValue(fmResp.AWSVisibilityDomain.TappingMethod)
	data.UseLoadBalancer = types.BoolValue(fmResp.AWSVisibilityDomain.UseLoadBalancer)
	data.UserLaunched = types.BoolValue(fmResp.AWSVisibilityDomain.UserLaunched)
	data.DualStackPreferIPv6 = types.BoolValue(fmResp.AWSVisibilityDomain.DualStackPreferIPv6)
	data.UsePublicIPForNotifications = types.BoolValue(fmResp.AWSVisibilityDomain.UsePublicIPForNotifications)

	existingConnections := data.Connections
	orderedConnections := reorderAWSMonitoringDomainConnections(existingConnections, fmResp.AWSVisibilityDomain.Connections)
	data.Connections = make([]AWSMonitoringDomainConnectionModel, 0, len(fmResp.AWSVisibilityDomain.Connections))

	for _, conn := range orderedConnections {
		existingConn := findMatchingAWSConnectionModel(existingConnections, conn)
		resolvedCredentialID := conn.CredentialID
		if existingConn != nil {
			configuredValue := existingConn.CredentialID.ValueString()
			if strings.TrimSpace(configuredValue) != "" {
				resolvedCredentialID = configuredValue
			}
		}
		resolvedConnectionID := types.StringNull()
		if strings.TrimSpace(conn.ID) != "" {
			typedConnID, typedErr := commonutils.MakeTypedID(commonutils.ModuleConnection, commonutils.TypeAWS, conn.ID)
			if typedErr != nil {
				return fmt.Errorf("unable to build typed AWS connection id from response: %w", typedErr)
			}
			resolvedConnectionID = types.StringValue(typedConnID)
		}
		connModel := AWSMonitoringDomainConnectionModel{
			ID:           resolvedConnectionID,
			Alias:        types.StringValue(conn.Alias),
			RegionName:   types.StringValue(conn.RegionName),
			CredentialID: types.StringValue(resolvedCredentialID),
			VPCs:         make([]AWSMonitoringDomainVPCModel, 0, len(conn.VPCs)),
		}
		orderedVPCs := reorderAWSMonitoringDomainVPCs(nil, conn.VPCs)
		if existingConn != nil {
			orderedVPCs = reorderAWSMonitoringDomainVPCs(existingConn.VPCs, conn.VPCs)
		}
		for _, vpc := range orderedVPCs {
			connModel.VPCs = append(connModel.VPCs, AWSMonitoringDomainVPCModel{
				OwnerID: types.StringValue(vpc.OwnerID),
				ID:      types.StringValue(vpc.ID),
				Name:    types.StringValue(vpc.Name),
			})
		}
		data.Connections = append(data.Connections, connModel)
	}

	return nil
}

func reorderAWSMonitoringDomainConnections(existing []AWSMonitoringDomainConnectionModel, actual []fmAWSVisibilityDomainConnection) []fmAWSVisibilityDomainConnection {
	if len(actual) <= 1 || len(existing) == 0 {
		return actual
	}

	used := make([]bool, len(actual))
	ordered := make([]fmAWSVisibilityDomainConnection, 0, len(actual))

	for _, existingConn := range existing {
		matchIdx := findMatchingAWSConnectionIndex(actual, used, existingConn)
		if matchIdx == -1 {
			continue
		}
		ordered = append(ordered, actual[matchIdx])
		used[matchIdx] = true
	}

	for idx, conn := range actual {
		if used[idx] {
			continue
		}
		ordered = append(ordered, conn)
	}

	return ordered
}

func findMatchingAWSConnectionIndex(actual []fmAWSVisibilityDomainConnection, used []bool, existing AWSMonitoringDomainConnectionModel) int {
	existingAlias := strings.TrimSpace(existing.Alias.ValueString())
	existingRegion := strings.TrimSpace(existing.RegionName.ValueString())
	for idx, conn := range actual {
		if used[idx] {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(conn.Alias), existingAlias) && strings.EqualFold(strings.TrimSpace(conn.RegionName), existingRegion) {
			return idx
		}
	}
	return -1
}

func findMatchingAWSConnectionModel(existing []AWSMonitoringDomainConnectionModel, actual fmAWSVisibilityDomainConnection) *AWSMonitoringDomainConnectionModel {
	for idx := range existing {
		if strings.EqualFold(strings.TrimSpace(existing[idx].Alias.ValueString()), strings.TrimSpace(actual.Alias)) &&
			strings.EqualFold(strings.TrimSpace(existing[idx].RegionName.ValueString()), strings.TrimSpace(actual.RegionName)) {
			return &existing[idx]
		}
	}
	return nil
}

func reorderAWSMonitoringDomainVPCs(existing []AWSMonitoringDomainVPCModel, actual []fmAWSVisibilityDomainVPC) []fmAWSVisibilityDomainVPC {
	if len(actual) <= 1 || len(existing) == 0 {
		return actual
	}

	used := make([]bool, len(actual))
	ordered := make([]fmAWSVisibilityDomainVPC, 0, len(actual))

	for _, existingVPC := range existing {
		matchIdx := findMatchingAWSVPCIndex(actual, used, existingVPC)
		if matchIdx == -1 {
			continue
		}
		ordered = append(ordered, actual[matchIdx])
		used[matchIdx] = true
	}

	for idx, vpc := range actual {
		if used[idx] {
			continue
		}
		ordered = append(ordered, vpc)
	}

	return ordered
}

func findMatchingAWSVPCIndex(actual []fmAWSVisibilityDomainVPC, used []bool, existing AWSMonitoringDomainVPCModel) int {
	existingID := strings.TrimSpace(existing.ID.ValueString())
	existingOwnerID := strings.TrimSpace(existing.OwnerID.ValueString())
	existingName := strings.TrimSpace(existing.Name.ValueString())

	for idx, vpc := range actual {
		if used[idx] {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(vpc.ID), existingID) {
			return idx
		}
	}

	for idx, vpc := range actual {
		if used[idx] {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(vpc.OwnerID), existingOwnerID) && strings.EqualFold(strings.TrimSpace(vpc.Name), existingName) {
			return idx
		}
	}

	return -1
}

func normalizeMaybeTypedID(id string) (string, error) {
	s := strings.TrimSpace(id)
	if s == "" {
		return "", fmt.Errorf("id is empty")
	}

	if strings.Contains(s, commonutils.TypedIDDelim) {
		rawID, err := commonutils.UUIDFromTypedID(s)
		if err != nil {
			return "", fmt.Errorf("unable to parse typed id %q: %w", s, err)
		}
		if strings.TrimSpace(rawID) == "" {
			return "", fmt.Errorf("typed id %q contains empty raw id", s)
		}
		return rawID, nil
	}

	return s, nil
}

func (r *AWSMonitoringDomain) findAWSMonitoringDomainIDByName(ctx context.Context, name string) (string, error) {
	matching, err := r.findAWSMonitoringDomainIDsByName(ctx, name)
	if err != nil {
		return "", err
	}
	if len(matching) == 0 {
		return "", fmt.Errorf("created AWS monitoring domain %q was not found in list response", name)
	}
	if len(matching) > 1 {
		return "", fmt.Errorf("multiple AWS monitoring domains matched name %q; cannot determine unique id", name)
	}

	return matching[0], nil
}

func (r *AWSMonitoringDomain) findAWSMonitoringDomainIDsByName(ctx context.Context, name string) ([]string, error) {
	return commondatasources.FindMonitoringDomainIDsByAliasAndPlatform(ctx, r.fmClient, name, "aws")
}

func (r *AWSMonitoringDomain) addCreateRollbackError(resp *resource.CreateResponse, ctx context.Context, rawID string, name string, summary string, cause error, requireExisting bool) {
	if cleanupErr := r.cleanupCreatedAWSMonitoringDomain(ctx, rawID, name, requireExisting); cleanupErr != nil {
		resp.Diagnostics.AddWarning(
			"AWS monitoring domain rollback failed",
			fmt.Sprintf("FM may still contain a stale AWS monitoring domain after create failed: %v", cleanupErr),
		)
	}
	resp.Diagnostics.AddError(summary, cause.Error())
}

func (r *AWSMonitoringDomain) cleanupCreatedAWSMonitoringDomain(ctx context.Context, rawID string, name string, requireExisting bool) error {
	resolvedID := strings.TrimSpace(rawID)
	resolvedIDs := make([]string, 0, 1)
	if resolvedID != "" {
		resolvedIDs = append(resolvedIDs, resolvedID)
	} else {
		matching, err := r.findAWSMonitoringDomainIDsByName(ctx, name)
		if err != nil {
			return fmt.Errorf("unable to determine created AWS monitoring domain id for rollback: %w", err)
		}
		if len(matching) == 0 {
			if requireExisting {
				return fmt.Errorf("created AWS monitoring domain %q was not found in list response during rollback", name)
			}
			return nil
		}
		resolvedIDs = append(resolvedIDs, matching...)
	}

	for _, id := range resolvedIDs {
		_, err := r.fmClient.DoRequest(
			ctx,
			"DELETE",
			fmt.Sprintf("%s/%s", awsVisibilityDomainBasePath, id),
			nil,
			nil,
			nil,
			"",
		)
		if err != nil && !isDeletedAWSMonitoringDomainError(err) {
			return fmt.Errorf("unable to delete AWS monitoring domain %q during rollback: %w", id, err)
		}
	}

	return nil
}

func extractAWSMonitoringDomainID(respBytes []byte) string {
	if len(respBytes) == 0 {
		return ""
	}

	type responseWithID struct {
		ID string `json:"id"`
	}

	type responseWithSingle struct {
		AWSVisibilityDomain responseWithID `json:"awsVisibilityDomain"`
	}

	type responseWithList struct {
		AWSVisibilityDomains []responseWithID `json:"awsVisibilityDomains"`
	}

	var byID responseWithID
	if err := json.Unmarshal(respBytes, &byID); err == nil && strings.TrimSpace(byID.ID) != "" {
		return strings.TrimSpace(byID.ID)
	}

	var single responseWithSingle
	if err := json.Unmarshal(respBytes, &single); err == nil && strings.TrimSpace(single.AWSVisibilityDomain.ID) != "" {
		return strings.TrimSpace(single.AWSVisibilityDomain.ID)
	}

	var list responseWithList
	if err := json.Unmarshal(respBytes, &list); err == nil && len(list.AWSVisibilityDomains) == 1 {
		return strings.TrimSpace(list.AWSVisibilityDomains[0].ID)
	}

	return ""
}

func extractAWSMonitoringDomainIDFromLocation(location string) string {
	trimmed := strings.TrimSpace(location)
	if trimmed == "" {
		return ""
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}

	id := stdpath.Base(parsed.Path)
	if strings.TrimSpace(id) == "" || strings.TrimSpace(id) == "." || strings.TrimSpace(id) == "/" {
		return ""
	}
	return strings.TrimSpace(id)
}

func boolValueOrDefault(value types.Bool, defaultValue bool) bool {
	if value.IsNull() || value.IsUnknown() {
		return defaultValue
	}
	return value.ValueBool()
}

func isDeletedAWSMonitoringDomainError(err error) bool {
	var fmErr *fmclient.FMErrors
	if !errors.As(err, &fmErr) {
		return false
	}
	if fmErr.ErrorCode() == fmclient.ObjectNotFound {
		return true
	}
	if fmErr.ErrorCode() == 400 && strings.Contains(strings.ToLower(fmErr.Message), "invalid monitoring domain id") {
		return true
	}
	return false
}

func isMissingRequiredString(value types.String, allowUnknowns bool) bool {
	if value.IsNull() {
		return true
	}
	if value.IsUnknown() {
		return !allowUnknowns
	}
	return strings.TrimSpace(value.ValueString()) == ""
}
