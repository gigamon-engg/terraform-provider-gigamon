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
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

const awsNodeGroupConfigBasePath = "api/v1.3/cloud/aws/nodeGroup/configs"

var _ resource.Resource = &AWSNodeGroupConfig{}
var _ resource.ResourceWithValidateConfig = &AWSNodeGroupConfig{}

func NewAWSNodeGroupConfig() resource.Resource {
	return &AWSNodeGroupConfig{}
}

type AWSNodeGroupConfig struct {
	fmClient *fmclient.FmClient
}

type AWSNodeGroupConfigModel struct {
	ID                 types.String                  `tfsdk:"id"`
	MonitoringDomainID types.String                  `tfsdk:"monitoring_domain_id"`
	LoadBalancerName   types.String                  `tfsdk:"load_balancer_name"`
	LoadBalancerArn    types.String                  `tfsdk:"load_balancer_arn"`
	ConnectionID       types.String                  `tfsdk:"connection_id"`
	NodeGroups         []AWSNodeGroupConfigNodeGroup `tfsdk:"node_groups"`
}

type AWSNodeGroupConfigNodeGroup struct {
	Alias                types.String `tfsdk:"alias"`
	AutoScalingGroupName types.String `tfsdk:"auto_scaling_group_name"`
	AutoScalingGroupArn  types.String `tfsdk:"auto_scaling_group_arn"`
	Inline               types.Bool   `tfsdk:"inline"`
}

type fmAWSNodeGroupConfig struct {
	ID                 string                     `json:"id,omitempty"`
	MonitoringDomainID string                     `json:"monitoringDomainId,omitempty"`
	LoadBalancerName   string                     `json:"loadBalancerName,omitempty"`
	LoadBalancerArn    string                     `json:"loadBalancerArn,omitempty"`
	ConnectionID       string                     `json:"connectionId,omitempty"`
	NodeGroups         []fmAWSNodeGroupConfigNode `json:"nodeGroups,omitempty"`
}

type fmAWSNodeGroupConfigNode struct {
	ID                   string `json:"id,omitempty"`
	Alias                string `json:"alias,omitempty"`
	AutoScalingGroupName string `json:"autoScalingGroupName,omitempty"`
	AutoScalingGroupArn  string `json:"autoScalingGroupArn,omitempty"`
	Inline               bool   `json:"inline"`
}

func (r *AWSNodeGroupConfig) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_aws_node_group_config"
}

func (r *AWSNodeGroupConfig) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "AWS node group configuration for a monitoring domain load balancer.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Typed ID of this AWS node group configuration.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"monitoring_domain_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Monitoring domain ID used in the request URL.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"load_balancer_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Load balancer name.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"load_balancer_arn": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Load balancer ARN.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"connection_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Connection ID, raw UUID or typed ID.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"node_groups": schema.ListNestedAttribute{
				Required:            true,
				MarkdownDescription: "Node groups associated with the load balancer. Exactly one entry must set inline to true.",
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"alias": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Node group alias.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"auto_scaling_group_name": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "AWS Auto Scaling group name.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"auto_scaling_group_arn": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "AWS Auto Scaling group ARN.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"inline": schema.BoolAttribute{
							Required:            true,
							MarkdownDescription: "Whether this node group is the inline node group. Exactly one node group must set this to true.",
						},
					},
				},
			},
		},
	}
}

func (r *AWSNodeGroupConfig) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *AWSNodeGroupConfig) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data AWSNodeGroupConfigModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateAWSNodeGroupConfig(data, true); err != nil {
		resp.Diagnostics.AddError("Invalid AWS node group configuration", err.Error())
	}
}

func (r *AWSNodeGroupConfig) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data AWSNodeGroupConfigModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawMDID, payload, err := buildAWSNodeGroupConfigPayload(data)
	if err != nil {
		resp.Diagnostics.AddError("Invalid AWS node group configuration", err.Error())
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create AWS node group config payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"POST",
		fmt.Sprintf("%s/%s", awsNodeGroupConfigBasePath, rawMDID),
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		if isAWSNodeGroupConfigAlreadyExistsError(err) {
			existing, getErr := r.getAWSNodeGroupConfig(ctx, rawMDID)
			if getErr != nil {
				resp.Diagnostics.AddError("Unable to read existing AWS node group config", getErr.Error())
				return
			}

			patchPayload, patchErr := buildAWSNodeGroupConfigPatchPayload(data, rawMDID, existing)
			if patchErr != nil {
				resp.Diagnostics.AddError("Unable to create AWS node group config patch payload", patchErr.Error())
				return
			}

			patchBody, patchBodyErr := json.Marshal(patchPayload)
			if patchBodyErr != nil {
				resp.Diagnostics.AddError("Unable to encode AWS node group config patch payload", patchBodyErr.Error())
				return
			}

			_, err = r.fmClient.DoRequest(
				ctx,
				"PATCH",
				fmt.Sprintf("%s/%s", awsNodeGroupConfigBasePath, rawMDID),
				nil,
				nil,
				bytes.NewBuffer(patchBody),
				"application/json",
			)
			if err != nil {
				resp.Diagnostics.AddError("Unable to update existing AWS node group config", err.Error())
				return
			}
		} else {
			resp.Diagnostics.AddError("Unable to create AWS node group config", err.Error())
			return
		}
	}

	if err := r.readIntoState(ctx, &data); err != nil {
		resp.Diagnostics.AddError("Unable to read AWS node group config after create", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AWSNodeGroupConfig) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AWSNodeGroupConfigModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.readIntoState(ctx, &data); err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && (fmErr.ErrorCode() == fmclient.ObjectNotFound || isDeletedAWSNodeGroupConfigError(err)) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read AWS node group config", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AWSNodeGroupConfig) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan AWSNodeGroupConfigModel
	var state AWSNodeGroupConfigModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	planRawMDID, _, err := buildAWSNodeGroupConfigPayload(plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid AWS node group configuration", err.Error())
		return
	}

	stateRawMDID, err := normalizeMaybeTypedID(state.MonitoringDomainID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse monitoring_domain_id", err.Error())
		return
	}
	if planRawMDID != stateRawMDID {
		resp.Diagnostics.AddError(
			"monitoring_domain_id cannot be changed",
			"monitoring_domain_id identifies the URL target for this resource and cannot be updated in place.",
		)
		return
	}

	existing, err := r.getAWSNodeGroupConfig(ctx, planRawMDID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read AWS node group config before update", err.Error())
		return
	}

	payload, err := buildAWSNodeGroupConfigPatchPayload(plan, planRawMDID, existing)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create AWS node group config payload", err.Error())
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to encode AWS node group config payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"PATCH",
		fmt.Sprintf("%s/%s", awsNodeGroupConfigBasePath, planRawMDID),
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update AWS node group config", err.Error())
		return
	}

	if err := r.readIntoState(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Unable to read AWS node group config after update", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *AWSNodeGroupConfig) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AWSNodeGroupConfigModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if data.MonitoringDomainID.IsNull() || data.MonitoringDomainID.IsUnknown() {
		resp.State.RemoveResource(ctx)
		return
	}

	rawMDID, err := normalizeMaybeTypedID(data.MonitoringDomainID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse monitoring_domain_id", err.Error())
		return
	}

	existing, err := r.getAWSNodeGroupConfig(ctx, rawMDID)
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && (fmErr.ErrorCode() == fmclient.ObjectNotFound || isDeletedAWSNodeGroupConfigError(err)) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read AWS node group config before delete", err.Error())
		return
	}

	if len(existing.NodeGroups) > 0 {
		resp.Diagnostics.AddError(
			"Delete operation can be done only after unregistering node group",
			"Unregister the node group from the load balancer to delete the node group config",
		)
		return
	}

	resp.State.RemoveResource(ctx)
}

func (r *AWSNodeGroupConfig) readIntoState(ctx context.Context, data *AWSNodeGroupConfigModel) error {
	rawMDID, err := normalizeMaybeTypedID(data.MonitoringDomainID.ValueString())
	if err != nil {
		return fmt.Errorf("invalid monitoring_domain_id: %w", err)
	}

	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", awsNodeGroupConfigBasePath, rawMDID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return err
	}

	return setAWSNodeGroupConfigState(data, rawMDID, respBytes)
}

func (r *AWSNodeGroupConfig) getAWSNodeGroupConfig(ctx context.Context, rawMDID string) (fmAWSNodeGroupConfig, error) {
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", awsNodeGroupConfigBasePath, rawMDID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return fmAWSNodeGroupConfig{}, err
	}

	return parseAWSNodeGroupConfigResponse(respBytes)
}

func isAWSNodeGroupConfigAlreadyExistsError(err error) bool {
	var fmErr *fmclient.FMErrors
	if !errors.As(err, &fmErr) {
		return false
	}

	msg := strings.ToLower(fmErr.Message)
	return strings.Contains(msg, "already exists") || strings.Contains(msg, "already exist")
}

func isDeletedAWSNodeGroupConfigError(err error) bool {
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

func validateAWSNodeGroupConfig(data AWSNodeGroupConfigModel, allowUnknowns bool) error {
	if isMissingRequiredString(data.MonitoringDomainID, allowUnknowns) {
		return fmt.Errorf("monitoring_domain_id is required")
	}
	if isMissingRequiredString(data.LoadBalancerName, allowUnknowns) {
		return fmt.Errorf("load_balancer_name is required")
	}
	if isMissingRequiredString(data.LoadBalancerArn, allowUnknowns) {
		return fmt.Errorf("load_balancer_arn is required")
	}
	if isMissingRequiredString(data.ConnectionID, allowUnknowns) {
		return fmt.Errorf("connection_id is required")
	}
	if len(data.NodeGroups) == 0 {
		return fmt.Errorf("node_groups must contain at least one node group")
	}

	inlineCount := 0
	for idx, nodeGroup := range data.NodeGroups {
		if isMissingRequiredString(nodeGroup.Alias, allowUnknowns) {
			return fmt.Errorf("node_groups[%d].alias is required", idx)
		}
		if isMissingRequiredString(nodeGroup.AutoScalingGroupName, allowUnknowns) {
			return fmt.Errorf("node_groups[%d].auto_scaling_group_name is required", idx)
		}
		if isMissingRequiredString(nodeGroup.AutoScalingGroupArn, allowUnknowns) {
			return fmt.Errorf("node_groups[%d].auto_scaling_group_arn is required", idx)
		}
		if nodeGroup.Inline.IsNull() || (!allowUnknowns && nodeGroup.Inline.IsUnknown()) {
			return fmt.Errorf("node_groups[%d].inline is required", idx)
		}
		if !nodeGroup.Inline.IsUnknown() && nodeGroup.Inline.ValueBool() {
			inlineCount++
		}
	}

	if !allowUnknowns && inlineCount != 1 {
		return fmt.Errorf("node_groups must contain exactly one node group with inline set to true")
	}
	if allowUnknowns && inlineCount > 1 {
		return fmt.Errorf("node_groups must contain exactly one node group with inline set to true")
	}

	return nil
}

func buildAWSNodeGroupConfigPayload(data AWSNodeGroupConfigModel) (string, fmAWSNodeGroupConfig, error) {
	if err := validateAWSNodeGroupConfig(data, false); err != nil {
		return "", fmAWSNodeGroupConfig{}, err
	}

	rawMDID, err := normalizeMaybeTypedID(data.MonitoringDomainID.ValueString())
	if err != nil {
		return "", fmAWSNodeGroupConfig{}, fmt.Errorf("invalid monitoring_domain_id: %w", err)
	}
	connectionID, err := normalizeMaybeTypedID(data.ConnectionID.ValueString())
	if err != nil {
		return "", fmAWSNodeGroupConfig{}, fmt.Errorf("invalid connection_id: %w", err)
	}

	payload := fmAWSNodeGroupConfig{
		MonitoringDomainID: rawMDID,
		LoadBalancerName:   strings.TrimSpace(data.LoadBalancerName.ValueString()),
		LoadBalancerArn:    strings.TrimSpace(data.LoadBalancerArn.ValueString()),
		ConnectionID:       connectionID,
		NodeGroups:         make([]fmAWSNodeGroupConfigNode, 0, len(data.NodeGroups)),
	}

	for _, nodeGroup := range data.NodeGroups {
		payload.NodeGroups = append(payload.NodeGroups, fmAWSNodeGroupConfigNode{
			Alias:                strings.TrimSpace(nodeGroup.Alias.ValueString()),
			AutoScalingGroupName: strings.TrimSpace(nodeGroup.AutoScalingGroupName.ValueString()),
			AutoScalingGroupArn:  strings.TrimSpace(nodeGroup.AutoScalingGroupArn.ValueString()),
			Inline:               nodeGroup.Inline.ValueBool(),
		})
	}

	return rawMDID, payload, nil
}

func buildAWSNodeGroupConfigPatchPayload(data AWSNodeGroupConfigModel, rawMDID string, existing fmAWSNodeGroupConfig) (fmAWSNodeGroupConfig, error) {
	_, createPayload, err := buildAWSNodeGroupConfigPayload(data)
	if err != nil {
		return fmAWSNodeGroupConfig{}, err
	}

	patchPayload := createPayload
	patchPayload.ID = strings.TrimSpace(existing.ID)
	patchPayload.MonitoringDomainID = rawMDID
	if strings.TrimSpace(existing.ConnectionID) != "" {
		patchPayload.ConnectionID = strings.TrimSpace(existing.ConnectionID)
	}

	patchPayload.NodeGroups = make([]fmAWSNodeGroupConfigNode, 0, len(data.NodeGroups))
	for idx, nodeGroup := range data.NodeGroups {
		patchPayload.NodeGroups = append(patchPayload.NodeGroups, fmAWSNodeGroupConfigNode{
			ID:                   matchAWSNodeGroupID(existing.NodeGroups, nodeGroup, idx),
			Alias:                strings.TrimSpace(nodeGroup.Alias.ValueString()),
			AutoScalingGroupName: strings.TrimSpace(nodeGroup.AutoScalingGroupName.ValueString()),
			AutoScalingGroupArn:  strings.TrimSpace(nodeGroup.AutoScalingGroupArn.ValueString()),
			Inline:               nodeGroup.Inline.ValueBool(),
		})
	}

	return patchPayload, nil
}

func matchAWSNodeGroupID(existing []fmAWSNodeGroupConfigNode, desired AWSNodeGroupConfigNodeGroup, idx int) string {
	desiredARN := strings.TrimSpace(desired.AutoScalingGroupArn.ValueString())
	desiredName := strings.TrimSpace(desired.AutoScalingGroupName.ValueString())
	desiredAlias := strings.TrimSpace(desired.Alias.ValueString())
	for _, current := range existing {
		if desiredARN != "" && strings.TrimSpace(current.AutoScalingGroupArn) == desiredARN {
			return strings.TrimSpace(current.ID)
		}
	}
	for _, current := range existing {
		if desiredName != "" && strings.TrimSpace(current.AutoScalingGroupName) == desiredName {
			return strings.TrimSpace(current.ID)
		}
	}
	for _, current := range existing {
		if desiredAlias != "" && strings.TrimSpace(current.Alias) == desiredAlias {
			return strings.TrimSpace(current.ID)
		}
	}
	if idx >= 0 && idx < len(existing) {
		return strings.TrimSpace(existing[idx].ID)
	}
	return ""
}

func setAWSNodeGroupConfigState(data *AWSNodeGroupConfigModel, rawMDID string, respBytes []byte) error {
	fmData, err := parseAWSNodeGroupConfigResponse(respBytes)
	if err != nil {
		return err
	}

	if strings.TrimSpace(fmData.LoadBalancerName) == "" {
		return fmt.Errorf("AWS node group config response missing loadBalancerName")
	}
	if strings.TrimSpace(fmData.LoadBalancerArn) == "" {
		return fmt.Errorf("AWS node group config response missing loadBalancerArn")
	}
	if strings.TrimSpace(fmData.ConnectionID) == "" {
		return fmt.Errorf("AWS node group config response missing connectionId")
	}

	typedID, err := commonutils.MakeTypedID(commonutils.ModuleNodeGroupConfig, commonutils.TypeAWS, rawMDID)
	if err != nil {
		return err
	}

	data.ID = types.StringValue(typedID)
	if strings.TrimSpace(data.MonitoringDomainID.ValueString()) == "" {
		monitoringDomainTypedID, typedErr := commonutils.MakeTypedID(commonutils.ModuleMonitoringDomain, commonutils.TypeAWS, rawMDID)
		if typedErr == nil {
			data.MonitoringDomainID = types.StringValue(monitoringDomainTypedID)
		} else {
			data.MonitoringDomainID = types.StringValue(rawMDID)
		}
	}
	data.LoadBalancerName = types.StringValue(fmData.LoadBalancerName)
	data.LoadBalancerArn = types.StringValue(fmData.LoadBalancerArn)
	if typedConnectionID, typedErr := commonutils.MakeTypedID(commonutils.ModuleConnection, commonutils.TypeAWS, fmData.ConnectionID); typedErr == nil {
		data.ConnectionID = types.StringValue(typedConnectionID)
	} else {
		data.ConnectionID = types.StringValue(fmData.ConnectionID)
	}
	data.NodeGroups = make([]AWSNodeGroupConfigNodeGroup, 0, len(fmData.NodeGroups))
	for _, nodeGroup := range fmData.NodeGroups {
		data.NodeGroups = append(data.NodeGroups, AWSNodeGroupConfigNodeGroup{
			Alias:                types.StringValue(nodeGroup.Alias),
			AutoScalingGroupName: types.StringValue(nodeGroup.AutoScalingGroupName),
			AutoScalingGroupArn:  types.StringValue(nodeGroup.AutoScalingGroupArn),
			Inline:               types.BoolValue(nodeGroup.Inline),
		})
	}

	return nil
}

func parseAWSNodeGroupConfigResponse(respBytes []byte) (fmAWSNodeGroupConfig, error) {
	var direct fmAWSNodeGroupConfig
	if err := json.Unmarshal(respBytes, &direct); err == nil {
		if direct.LoadBalancerName != "" || direct.LoadBalancerArn != "" || direct.ConnectionID != "" || len(direct.NodeGroups) > 0 {
			return direct, nil
		}
	}

	var wrapped struct {
		NodeGroupConfig  fmAWSNodeGroupConfig `json:"nodeGroupConfig"`
		AWSNodeGroupSpec fmAWSNodeGroupConfig `json:"awsNodeGroupSpec"`
	}
	if err := json.Unmarshal(respBytes, &wrapped); err == nil {
		if wrapped.NodeGroupConfig.LoadBalancerName != "" || wrapped.NodeGroupConfig.LoadBalancerArn != "" || wrapped.NodeGroupConfig.ConnectionID != "" || len(wrapped.NodeGroupConfig.NodeGroups) > 0 {
			return wrapped.NodeGroupConfig, nil
		}
		if wrapped.AWSNodeGroupSpec.LoadBalancerName != "" || wrapped.AWSNodeGroupSpec.LoadBalancerArn != "" || wrapped.AWSNodeGroupSpec.ConnectionID != "" || len(wrapped.AWSNodeGroupSpec.NodeGroups) > 0 {
			return wrapped.AWSNodeGroupSpec, nil
		}
	}

	var listWrapped struct {
		NodeGroupConfigs []fmAWSNodeGroupConfig `json:"nodeGroupConfigs"`
	}
	if err := json.Unmarshal(respBytes, &listWrapped); err == nil {
		if len(listWrapped.NodeGroupConfigs) == 1 {
			return listWrapped.NodeGroupConfigs[0], nil
		}
	}

	return fmAWSNodeGroupConfig{}, fmt.Errorf("unable to parse AWS node group config response: %s", string(respBytes))
}
