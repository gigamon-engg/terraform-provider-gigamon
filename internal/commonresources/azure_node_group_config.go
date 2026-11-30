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

const azureNodeGroupConfigBasePath = "api/v1.3/cloud/azure/nodeGroup/configs"

var _ resource.Resource = &AzureNodeGroupConfig{}
var _ resource.ResourceWithValidateConfig = &AzureNodeGroupConfig{}

func NewAzureNodeGroupConfig() resource.Resource {
	return &AzureNodeGroupConfig{}
}

type AzureNodeGroupConfig struct {
	fmClient *fmclient.FmClient
}

type AzureNodeGroupConfigModel struct {
	ID                 types.String                    `tfsdk:"id"`
	MonitoringDomainID types.String                    `tfsdk:"monitoring_domain_id"`
	LoadBalancerName   types.String                    `tfsdk:"load_balancer_name"`
	LoadBalancerID     types.String                    `tfsdk:"load_balancer_id"`
	ConnectionID       types.String                    `tfsdk:"connection_id"`
	NodeGroups         []AzureNodeGroupConfigNodeGroup `tfsdk:"node_groups"`
	ResourceGroupName  types.String                    `tfsdk:"resource_group_name"`
	ResourceGroupID    types.String                    `tfsdk:"resource_group_id"`
}

type AzureNodeGroupConfigNodeGroup struct {
	Alias                      types.String `tfsdk:"alias"`
	VirtualMachineScaleSetName types.String `tfsdk:"virtual_machine_scale_set_name"`
	VirtualMachineScaleSetID   types.String `tfsdk:"virtual_machine_scale_set_id"`
	Inline                     types.Bool   `tfsdk:"inline"`
}

type fmAzureNodeGroupConfigVirtDomain struct {
	Type string `json:"type,omitempty"`
	ID   string `json:"id,omitempty"`
}

type fmAzureNodeGroupConfig struct {
	ID                 string                           `json:"id,omitempty"`
	VirtDomainID       fmAzureNodeGroupConfigVirtDomain `json:"virtDomainId,omitempty"`
	LoadBalancerName   string                           `json:"loadBalancerName,omitempty"`
	LoadBalancerID     string                           `json:"loadBalancerId,omitempty"`
	MonitoringDomainID string                           `json:"monitoringDomainId,omitempty"`
	ConnectionID       string                           `json:"connectionId,omitempty"`
	NodeGroups         []fmAzureNodeGroupConfigNode     `json:"nodeGroups,omitempty"`
	ResourceGroupName  string                           `json:"resourceGroupName,omitempty"`
	ResourceGroupID    string                           `json:"resourceGroupId,omitempty"`
}

type fmAzureNodeGroupConfigNode struct {
	ID                         string `json:"id,omitempty"`
	Alias                      string `json:"alias,omitempty"`
	VirtualMachineScaleSetName string `json:"virtualMachineScaleSetName,omitempty"`
	VirtualMachineScaleSetID   string `json:"virtualMachineScaleSetId,omitempty"`
	Inline                     bool   `json:"inline"`
}

func (r *AzureNodeGroupConfig) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_azure_node_group_config"
}

func (r *AzureNodeGroupConfig) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Azure node group configuration for a monitoring domain load balancer.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Typed ID of this Azure node group configuration.",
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
				MarkdownDescription: "Azure load balancer name.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"load_balancer_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Azure load balancer resource ID.",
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
						"virtual_machine_scale_set_name": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Azure virtual machine scale set name.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"virtual_machine_scale_set_id": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Azure virtual machine scale set resource ID.",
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
			"resource_group_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Azure resource group name.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"resource_group_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Azure resource group resource ID.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
		},
	}
}

func (r *AzureNodeGroupConfig) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *AzureNodeGroupConfig) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data AzureNodeGroupConfigModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateAzureNodeGroupConfig(data, true); err != nil {
		resp.Diagnostics.AddError("Invalid Azure node group configuration", err.Error())
	}
}

func (r *AzureNodeGroupConfig) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data AzureNodeGroupConfigModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawMDID, payload, err := buildAzureNodeGroupConfigCreatePayload(data)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Azure node group configuration", err.Error())
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Azure node group config payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"POST",
		fmt.Sprintf("%s/%s", azureNodeGroupConfigBasePath, rawMDID),
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		if isAzureNodeGroupConfigAlreadyExistsError(err) {
			existing, getErr := r.getAzureNodeGroupConfig(ctx, rawMDID)
			if getErr != nil {
				resp.Diagnostics.AddError("Unable to read existing Azure node group config", getErr.Error())
				return
			}

			patchPayload, patchErr := buildAzureNodeGroupConfigPatchPayload(data, rawMDID, existing)
			if patchErr != nil {
				resp.Diagnostics.AddError("Unable to create Azure node group config patch payload", patchErr.Error())
				return
			}

			patchBody, patchBodyErr := json.Marshal(patchPayload)
			if patchBodyErr != nil {
				resp.Diagnostics.AddError("Unable to encode Azure node group config patch payload", patchBodyErr.Error())
				return
			}

			_, err = r.fmClient.DoRequest(
				ctx,
				"PATCH",
				fmt.Sprintf("%s/%s", azureNodeGroupConfigBasePath, rawMDID),
				nil,
				nil,
				bytes.NewBuffer(patchBody),
				"application/json",
			)
			if err != nil {
				resp.Diagnostics.AddError("Unable to update existing Azure node group config", err.Error())
				return
			}
		} else {
			resp.Diagnostics.AddError("Unable to create Azure node group config", err.Error())
			return
		}
	}

	if err := r.readIntoState(ctx, &data); err != nil {
		resp.Diagnostics.AddError("Unable to read Azure node group config after create", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AzureNodeGroupConfig) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AzureNodeGroupConfigModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.readIntoState(ctx, &data); err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && (fmErr.ErrorCode() == fmclient.ObjectNotFound || isDeletedAzureNodeGroupConfigError(err)) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read Azure node group config", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AzureNodeGroupConfig) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan AzureNodeGroupConfigModel
	var state AzureNodeGroupConfigModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	planRawMDID, _, err := buildAzureNodeGroupConfigCreatePayload(plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Azure node group configuration", err.Error())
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

	existing, err := r.getAzureNodeGroupConfig(ctx, planRawMDID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Azure node group config before update", err.Error())
		return
	}

	payload, err := buildAzureNodeGroupConfigPatchPayload(plan, planRawMDID, existing)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Azure node group config payload", err.Error())
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to encode Azure node group config payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"PATCH",
		fmt.Sprintf("%s/%s", azureNodeGroupConfigBasePath, planRawMDID),
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update Azure node group config", err.Error())
		return
	}

	if err := r.readIntoState(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Unable to read Azure node group config after update", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *AzureNodeGroupConfig) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AzureNodeGroupConfigModel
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

	existing, err := r.getAzureNodeGroupConfig(ctx, rawMDID)
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && (fmErr.ErrorCode() == fmclient.ObjectNotFound || isDeletedAzureNodeGroupConfigError(err)) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read Azure node group config before delete", err.Error())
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

func (r *AzureNodeGroupConfig) readIntoState(ctx context.Context, data *AzureNodeGroupConfigModel) error {
	rawMDID, err := normalizeMaybeTypedID(data.MonitoringDomainID.ValueString())
	if err != nil {
		return fmt.Errorf("invalid monitoring_domain_id: %w", err)
	}

	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", azureNodeGroupConfigBasePath, rawMDID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return err
	}

	return setAzureNodeGroupConfigState(data, rawMDID, respBytes)
}

func (r *AzureNodeGroupConfig) getAzureNodeGroupConfig(ctx context.Context, rawMDID string) (fmAzureNodeGroupConfig, error) {
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", azureNodeGroupConfigBasePath, rawMDID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return fmAzureNodeGroupConfig{}, err
	}

	return parseAzureNodeGroupConfigResponse(respBytes)
}

func isAzureNodeGroupConfigAlreadyExistsError(err error) bool {
	var fmErr *fmclient.FMErrors
	if !errors.As(err, &fmErr) {
		return false
	}

	msg := strings.ToLower(fmErr.Message)
	return strings.Contains(msg, "already exists") || strings.Contains(msg, "already exist")
}

func isDeletedAzureNodeGroupConfigError(err error) bool {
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

func validateAzureNodeGroupConfig(data AzureNodeGroupConfigModel, allowUnknowns bool) error {
	if isMissingRequiredString(data.MonitoringDomainID, allowUnknowns) {
		return fmt.Errorf("monitoring_domain_id is required")
	}
	if isMissingRequiredString(data.LoadBalancerName, allowUnknowns) {
		return fmt.Errorf("load_balancer_name is required")
	}
	if isMissingRequiredString(data.LoadBalancerID, allowUnknowns) {
		return fmt.Errorf("load_balancer_id is required")
	}
	if isMissingRequiredString(data.ConnectionID, allowUnknowns) {
		return fmt.Errorf("connection_id is required")
	}
	if isMissingRequiredString(data.ResourceGroupName, allowUnknowns) {
		return fmt.Errorf("resource_group_name is required")
	}
	if isMissingRequiredString(data.ResourceGroupID, allowUnknowns) {
		return fmt.Errorf("resource_group_id is required")
	}
	if len(data.NodeGroups) == 0 {
		return fmt.Errorf("node_groups must contain at least one node group")
	}

	inlineCount := 0
	for idx, nodeGroup := range data.NodeGroups {
		if isMissingRequiredString(nodeGroup.Alias, allowUnknowns) {
			return fmt.Errorf("node_groups[%d].alias is required", idx)
		}
		if isMissingRequiredString(nodeGroup.VirtualMachineScaleSetName, allowUnknowns) {
			return fmt.Errorf("node_groups[%d].virtual_machine_scale_set_name is required", idx)
		}
		if isMissingRequiredString(nodeGroup.VirtualMachineScaleSetID, allowUnknowns) {
			return fmt.Errorf("node_groups[%d].virtual_machine_scale_set_id is required", idx)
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

func buildAzureNodeGroupConfigCreatePayload(data AzureNodeGroupConfigModel) (string, fmAzureNodeGroupConfig, error) {
	if err := validateAzureNodeGroupConfig(data, false); err != nil {
		return "", fmAzureNodeGroupConfig{}, err
	}

	rawMDID, err := normalizeMaybeTypedID(data.MonitoringDomainID.ValueString())
	if err != nil {
		return "", fmAzureNodeGroupConfig{}, fmt.Errorf("invalid monitoring_domain_id: %w", err)
	}
	connectionID, err := normalizeMaybeTypedID(data.ConnectionID.ValueString())
	if err != nil {
		return "", fmAzureNodeGroupConfig{}, fmt.Errorf("invalid connection_id: %w", err)
	}

	payload := fmAzureNodeGroupConfig{
		LoadBalancerName:  strings.TrimSpace(data.LoadBalancerName.ValueString()),
		LoadBalancerID:    strings.TrimSpace(data.LoadBalancerID.ValueString()),
		ConnectionID:      connectionID,
		NodeGroups:        make([]fmAzureNodeGroupConfigNode, 0, len(data.NodeGroups)),
		ResourceGroupName: strings.TrimSpace(data.ResourceGroupName.ValueString()),
		ResourceGroupID:   strings.TrimSpace(data.ResourceGroupID.ValueString()),
	}

	for _, nodeGroup := range data.NodeGroups {
		payload.NodeGroups = append(payload.NodeGroups, fmAzureNodeGroupConfigNode{
			Alias:                      strings.TrimSpace(nodeGroup.Alias.ValueString()),
			VirtualMachineScaleSetName: strings.TrimSpace(nodeGroup.VirtualMachineScaleSetName.ValueString()),
			VirtualMachineScaleSetID:   strings.TrimSpace(nodeGroup.VirtualMachineScaleSetID.ValueString()),
			Inline:                     nodeGroup.Inline.ValueBool(),
		})
	}

	return rawMDID, payload, nil
}

func buildAzureNodeGroupConfigPatchPayload(data AzureNodeGroupConfigModel, rawMDID string, existing fmAzureNodeGroupConfig) (fmAzureNodeGroupConfig, error) {
	_, createPayload, err := buildAzureNodeGroupConfigCreatePayload(data)
	if err != nil {
		return fmAzureNodeGroupConfig{}, err
	}

	patchPayload := createPayload
	patchPayload.ID = strings.TrimSpace(existing.ID)
	patchPayload.MonitoringDomainID = rawMDID
	patchPayload.VirtDomainID = existing.VirtDomainID

	if strings.TrimSpace(patchPayload.VirtDomainID.Type) == "" {
		patchPayload.VirtDomainID.Type = string(commonutils.TypeAzure)
	}
	if strings.TrimSpace(patchPayload.VirtDomainID.ID) == "" {
		patchPayload.VirtDomainID.ID = createPayload.ConnectionID
	}
	if strings.TrimSpace(existing.ConnectionID) != "" {
		patchPayload.ConnectionID = strings.TrimSpace(existing.ConnectionID)
	}

	patchPayload.NodeGroups = make([]fmAzureNodeGroupConfigNode, 0, len(data.NodeGroups))
	for idx, nodeGroup := range data.NodeGroups {
		patchPayload.NodeGroups = append(patchPayload.NodeGroups, fmAzureNodeGroupConfigNode{
			ID:                         matchAzureNodeGroupID(existing.NodeGroups, nodeGroup, idx),
			Alias:                      strings.TrimSpace(nodeGroup.Alias.ValueString()),
			VirtualMachineScaleSetName: strings.TrimSpace(nodeGroup.VirtualMachineScaleSetName.ValueString()),
			VirtualMachineScaleSetID:   strings.TrimSpace(nodeGroup.VirtualMachineScaleSetID.ValueString()),
			Inline:                     nodeGroup.Inline.ValueBool(),
		})
	}

	return patchPayload, nil
}

func matchAzureNodeGroupID(existing []fmAzureNodeGroupConfigNode, desired AzureNodeGroupConfigNodeGroup, idx int) string {
	desiredAlias := strings.TrimSpace(desired.Alias.ValueString())
	desiredVMSSID := strings.TrimSpace(desired.VirtualMachineScaleSetID.ValueString())
	for _, current := range existing {
		if desiredVMSSID != "" && strings.TrimSpace(current.VirtualMachineScaleSetID) == desiredVMSSID {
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

func setAzureNodeGroupConfigState(data *AzureNodeGroupConfigModel, rawMDID string, respBytes []byte) error {
	fmData, err := parseAzureNodeGroupConfigResponse(respBytes)
	if err != nil {
		return err
	}

	fmData.LoadBalancerName = strings.TrimSpace(fmData.LoadBalancerName)
	fmData.LoadBalancerID = strings.TrimSpace(fmData.LoadBalancerID)
	fmData.ConnectionID = strings.TrimSpace(fmData.ConnectionID)
	fmData.ResourceGroupName = strings.TrimSpace(fmData.ResourceGroupName)
	fmData.ResourceGroupID = strings.TrimSpace(fmData.ResourceGroupID)
	for idx := range fmData.NodeGroups {
		fmData.NodeGroups[idx].Alias = strings.TrimSpace(fmData.NodeGroups[idx].Alias)
		fmData.NodeGroups[idx].VirtualMachineScaleSetName = strings.TrimSpace(fmData.NodeGroups[idx].VirtualMachineScaleSetName)
		fmData.NodeGroups[idx].VirtualMachineScaleSetID = strings.TrimSpace(fmData.NodeGroups[idx].VirtualMachineScaleSetID)
	}

	if fmData.LoadBalancerName == "" {
		return fmt.Errorf("Azure node group config response missing loadBalancerName")
	}
	if fmData.LoadBalancerID == "" {
		return fmt.Errorf("Azure node group config response missing loadBalancerId")
	}
	if fmData.ConnectionID == "" {
		return fmt.Errorf("Azure node group config response missing connectionId")
	}
	if fmData.ResourceGroupName == "" {
		return fmt.Errorf("Azure node group config response missing resourceGroupName")
	}
	if fmData.ResourceGroupID == "" {
		return fmt.Errorf("Azure node group config response missing resourceGroupId")
	}

	typedID, err := commonutils.MakeTypedID(commonutils.ModuleNodeGroupConfig, commonutils.TypeAzure, rawMDID)
	if err != nil {
		return err
	}

	data.ID = types.StringValue(typedID)
	if strings.TrimSpace(data.MonitoringDomainID.ValueString()) == "" {
		monitoringDomainTypedID, typedErr := commonutils.MakeTypedID(commonutils.ModuleMonitoringDomain, commonutils.TypeAzure, rawMDID)
		if typedErr == nil {
			data.MonitoringDomainID = types.StringValue(monitoringDomainTypedID)
		} else {
			data.MonitoringDomainID = types.StringValue(rawMDID)
		}
	}
	data.LoadBalancerName = types.StringValue(fmData.LoadBalancerName)
	data.LoadBalancerID = types.StringValue(fmData.LoadBalancerID)
	if typedConnectionID, typedErr := commonutils.MakeTypedID(commonutils.ModuleConnection, commonutils.TypeAzure, fmData.ConnectionID); typedErr == nil {
		data.ConnectionID = types.StringValue(typedConnectionID)
	} else {
		data.ConnectionID = types.StringValue(fmData.ConnectionID)
	}
	data.ResourceGroupName = types.StringValue(fmData.ResourceGroupName)
	data.ResourceGroupID = types.StringValue(fmData.ResourceGroupID)
	data.NodeGroups = make([]AzureNodeGroupConfigNodeGroup, 0, len(fmData.NodeGroups))
	for _, nodeGroup := range fmData.NodeGroups {
		data.NodeGroups = append(data.NodeGroups, AzureNodeGroupConfigNodeGroup{
			Alias:                      types.StringValue(nodeGroup.Alias),
			VirtualMachineScaleSetName: types.StringValue(nodeGroup.VirtualMachineScaleSetName),
			VirtualMachineScaleSetID:   types.StringValue(nodeGroup.VirtualMachineScaleSetID),
			Inline:                     types.BoolValue(nodeGroup.Inline),
		})
	}

	return nil
}

func parseAzureNodeGroupConfigResponse(respBytes []byte) (fmAzureNodeGroupConfig, error) {
	var direct fmAzureNodeGroupConfig
	if err := json.Unmarshal(respBytes, &direct); err == nil {
		if direct.LoadBalancerName != "" || direct.LoadBalancerID != "" || direct.ConnectionID != "" || len(direct.NodeGroups) > 0 || direct.ResourceGroupName != "" || direct.ResourceGroupID != "" {
			return direct, nil
		}
	}

	var wrapped struct {
		NodeGroupConfig    fmAzureNodeGroupConfig `json:"nodeGroupConfig"`
		AzureNodeGroupSpec fmAzureNodeGroupConfig `json:"azureNodeGroupSpec"`
	}
	if err := json.Unmarshal(respBytes, &wrapped); err == nil {
		if wrapped.NodeGroupConfig.LoadBalancerName != "" || wrapped.NodeGroupConfig.LoadBalancerID != "" || wrapped.NodeGroupConfig.ConnectionID != "" || len(wrapped.NodeGroupConfig.NodeGroups) > 0 || wrapped.NodeGroupConfig.ResourceGroupName != "" || wrapped.NodeGroupConfig.ResourceGroupID != "" {
			return wrapped.NodeGroupConfig, nil
		}
		if wrapped.AzureNodeGroupSpec.LoadBalancerName != "" || wrapped.AzureNodeGroupSpec.LoadBalancerID != "" || wrapped.AzureNodeGroupSpec.ConnectionID != "" || len(wrapped.AzureNodeGroupSpec.NodeGroups) > 0 || wrapped.AzureNodeGroupSpec.ResourceGroupName != "" || wrapped.AzureNodeGroupSpec.ResourceGroupID != "" {
			return wrapped.AzureNodeGroupSpec, nil
		}
	}

	var listWrapped struct {
		NodeGroupConfigs []fmAzureNodeGroupConfig `json:"nodeGroupConfigs"`
	}
	if err := json.Unmarshal(respBytes, &listWrapped); err == nil {
		if len(listWrapped.NodeGroupConfigs) == 1 {
			return listWrapped.NodeGroupConfigs[0], nil
		}
	}

	return fmAzureNodeGroupConfig{}, fmt.Errorf("unable to parse Azure node group config response: %s", string(respBytes))
}
