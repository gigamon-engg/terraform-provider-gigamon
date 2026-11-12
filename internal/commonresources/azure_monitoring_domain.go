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

package commonresources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	stdpath "path"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

const azureVisibilityDomainBasePath = "api/v1.3/cloud/azure/visibilityDomain"

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &AzureMonitoringDomain{}
var _ resource.ResourceWithImportState = &AzureMonitoringDomain{}
var _ resource.ResourceWithValidateConfig = &AzureMonitoringDomain{}
var _ resource.ResourceWithModifyPlan = &AzureMonitoringDomain{}

func NewAzureMonitoringDomain() resource.Resource {
	return &AzureMonitoringDomain{}
}

type AzureMonitoringDomain struct {
	fmClient *fmclient.FmClient
}

type AzureMonitoringDomainModel struct {
	ID                  types.String                           `tfsdk:"id"`
	Name                types.String                           `tfsdk:"name"`
	TappingMethod       types.String                           `tfsdk:"tapping_method"`
	UseLoadBalancer     types.Bool                             `tfsdk:"use_load_balancer"`
	UserLaunched        types.Bool                             `tfsdk:"user_launched"`
	DualStackPreferIPv6 types.Bool                             `tfsdk:"dual_stack_prefer_ipv6"`
	Connections         []AzureMonitoringDomainConnectionModel `tfsdk:"connections"`
}

type AzureMonitoringDomainConnectionModel struct {
	ID                 types.String `tfsdk:"id"`
	Alias              types.String `tfsdk:"alias"`
	RegionName         types.String `tfsdk:"region_name"`
	CredentialID       types.String `tfsdk:"credential_id"`
	SubscriptionID     types.String `tfsdk:"subscription_id"`
	ResourceGroupNames types.List   `tfsdk:"resource_group_names"`
}

type fmAzureVisibilityDomainConnection struct {
	ID                 string   `json:"id,omitempty"`
	Alias              string   `json:"alias"`
	RegionName         string   `json:"regionName"`
	CredentialID       string   `json:"credentialId"`
	SubscriptionID     string   `json:"subscriptionId"`
	ResourceGroupNames []string `json:"resourceGroupNames"`
}

type fmAzureVisibilityDomain struct {
	ID                  string                              `json:"id,omitempty"`
	Name                string                              `json:"name,omitempty"`
	TappingMethod       string                              `json:"tappingMethod,omitempty"`
	UseLoadBalancer     bool                                `json:"useLoadBalancer,omitempty"`
	UserLaunched        bool                                `json:"userLaunched,omitempty"`
	DualStackPreferIPv6 bool                                `json:"dualStackPreferIPv6,omitempty"`
	Connections         []fmAzureVisibilityDomainConnection `json:"connections,omitempty"`
}

type fmAzureVisibilityDomainResponse struct {
	AzureVisibilityDomain fmAzureVisibilityDomain `json:"azureVisibilityDomain"`
}

type fmAzureVisibilityDomainsResponse struct {
	AzureVisibilityDomains []fmAzureVisibilityDomain `json:"azureVisibilityDomains"`
}

type fmAzureVisibilityDomainPayload struct {
	ID                  string                              `json:"id,omitempty"`
	Name                string                              `json:"name"`
	TappingMethod       string                              `json:"tappingMethod"`
	UserLaunched        bool                                `json:"userLaunched"`
	DualStackPreferIPv6 bool                                `json:"dualStackPreferIPv6"`
	Connections         []fmAzureVisibilityDomainConnection `json:"connections"`
	UseLoadBalancer     bool                                `json:"useLoadBalancer"`
}

func (r *AzureMonitoringDomain) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_azure_monitoring_domain"
}

func (r *AzureMonitoringDomain) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Gigamon Azure Monitoring Domain in inline mode.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Typed ID of this Azure monitoring domain.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the Azure monitoring domain.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"tapping_method": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Tapping method for the monitoring domain. Only inline is supported.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("inline"),
				},
			},
			"use_load_balancer": schema.BoolAttribute{
				Required:            true,
				MarkdownDescription: "Must be true for Azure inline monitoring domains.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"user_launched": schema.BoolAttribute{
				Required:            true,
				MarkdownDescription: "Whether the monitoring domain is user launched.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"dual_stack_prefer_ipv6": schema.BoolAttribute{
				Required:            true,
				MarkdownDescription: "Prefer IPv6 when dual stack is available.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"connections": schema.ListNestedAttribute{
				Required:            true,
				MarkdownDescription: "List of Azure connections attached to this visibility domain.",
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Typed ID of the Azure connection returned by FM for this entry.",
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"alias": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Connection alias.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"region_name": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Azure region name.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"credential_id": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Azure credential ID, raw UUID or typed ID. The provider preserves the configured value in state.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"subscription_id": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Azure subscription ID.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"resource_group_names": schema.ListAttribute{
							Required:            true,
							ElementType:         types.StringType,
							MarkdownDescription: "List of Azure resource group names. At least one is required.",
							Validators: []validator.List{
								listvalidator.SizeAtLeast(1),
								listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
							},
						},
					},
				},
			},
		},
	}
}

func (r *AzureMonitoringDomain) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *AzureMonitoringDomain) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data AzureMonitoringDomainModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateAzureMonitoringDomainConfig(data, true); err != nil {
		resp.Diagnostics.AddError("Invalid Azure monitoring domain configuration", err.Error())
	}
}

func (r *AzureMonitoringDomain) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var stateData, planData AzureMonitoringDomainModel
	resp.Diagnostics.Append(req.State.Get(ctx, &stateData)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planData)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.RequiresReplace.Append(azureMonitoringDomainReplacementPaths(stateData, planData)...)
}

func (r *AzureMonitoringDomain) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data AzureMonitoringDomainModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload, err := buildAzureMonitoringDomainPayload(data)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Azure monitoring domain configuration", err.Error())
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Azure monitoring domain payload", err.Error())
		return
	}

	respBytes, responseHeaders, err := r.fmClient.DoRequestWithHeaders(
		ctx,
		"POST",
		azureVisibilityDomainBasePath,
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Azure monitoring domain", err.Error())
		return
	}

	rawID := extractAzureMonitoringDomainID(respBytes)
	if rawID == "" {
		rawID = extractAzureMonitoringDomainIDFromLocation(responseHeaders.Get("Location"))
	}
	if rawID == "" {
		rawID, err = r.findAzureMonitoringDomainIDByName(ctx, data.Name.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Unable to locate Azure monitoring domain after create", err.Error())
			return
		}
	}

	respBytes, err = r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", azureVisibilityDomainBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Azure monitoring domain after create", err.Error())
		return
	}

	if err := r.setStateFromResponse(&data, respBytes); err != nil {
		resp.Diagnostics.AddError("Unable to read Azure monitoring domain after create", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AzureMonitoringDomain) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AzureMonitoringDomainModel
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
		fmt.Sprintf("%s/%s", azureVisibilityDomainBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		if isDeletedAzureMonitoringDomainError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read Azure monitoring domain", err.Error())
		return
	}

	if err := r.setStateFromResponse(&data, respBytes); err != nil {
		resp.Diagnostics.AddError("Unable to set Azure monitoring domain state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AzureMonitoringDomain) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data AzureMonitoringDomainModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeMaybeTypedID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	payload, err := buildAzureMonitoringDomainPayload(data)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Azure monitoring domain configuration", err.Error())
		return
	}
	payload.ID = rawID

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Azure monitoring domain payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"PUT",
		fmt.Sprintf("%s/%s", azureVisibilityDomainBasePath, rawID),
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update Azure monitoring domain", err.Error())
		return
	}

	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", azureVisibilityDomainBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Azure monitoring domain after update", err.Error())
		return
	}

	if err := r.setStateFromResponse(&data, respBytes); err != nil {
		resp.Diagnostics.AddError("Unable to set Azure monitoring domain state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AzureMonitoringDomain) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AzureMonitoringDomainModel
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
		fmt.Sprintf("%s/%s", azureVisibilityDomainBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		if isDeletedAzureMonitoringDomainError(err) {
			return
		}
		resp.Diagnostics.AddError("Unable to delete Azure monitoring domain", err.Error())
	}
}

func (r *AzureMonitoringDomain) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func validateAzureMonitoringDomainConfig(data AzureMonitoringDomainModel, allowUnknowns bool) error {
	if isMissingRequiredString(data.Name, allowUnknowns) {
		return fmt.Errorf("name is required")
	}
	if isMissingRequiredString(data.TappingMethod, allowUnknowns) {
		return fmt.Errorf("tapping_method is required")
	}
	if !data.TappingMethod.IsUnknown() && data.TappingMethod.ValueString() != "inline" {
		return fmt.Errorf("tapping_method must be inline")
	}
	if data.UseLoadBalancer.IsNull() {
		return fmt.Errorf("use_load_balancer is required")
	}
	if !data.UseLoadBalancer.IsUnknown() && !data.UseLoadBalancer.ValueBool() {
		return fmt.Errorf("use_load_balancer must be true for Azure inline monitoring domains")
	}
	if data.UserLaunched.IsNull() {
		return fmt.Errorf("user_launched is required")
	}
	if data.DualStackPreferIPv6.IsNull() {
		return fmt.Errorf("dual_stack_prefer_ipv6 is required")
	}
	if len(data.Connections) == 0 {
		return fmt.Errorf("connections must contain at least one connection")
	}

	for connIdx, conn := range data.Connections {
		if isMissingRequiredString(conn.Alias, allowUnknowns) {
			return fmt.Errorf("connections[%d].alias is required", connIdx)
		}
		if isMissingRequiredString(conn.RegionName, allowUnknowns) {
			return fmt.Errorf("connections[%d].region_name is required", connIdx)
		}
		if isMissingRequiredString(conn.CredentialID, allowUnknowns) {
			return fmt.Errorf("connections[%d].credential_id is required", connIdx)
		}
		if isMissingRequiredString(conn.SubscriptionID, allowUnknowns) {
			return fmt.Errorf("connections[%d].subscription_id is required", connIdx)
		}
		if conn.ResourceGroupNames.IsNull() {
			return fmt.Errorf("connections[%d].resource_group_names is required", connIdx)
		}
		if conn.ResourceGroupNames.IsUnknown() {
			if !allowUnknowns {
				return fmt.Errorf("connections[%d].resource_group_names is required", connIdx)
			}
			continue
		}
		var resourceGroups []string
		if diags := conn.ResourceGroupNames.ElementsAs(context.Background(), &resourceGroups, false); diags.HasError() {
			return fmt.Errorf("connections[%d].resource_group_names is invalid", connIdx)
		}
		if len(resourceGroups) == 0 {
			return fmt.Errorf("connections[%d].resource_group_names must contain at least one resource group name", connIdx)
		}
		for rgIdx, resourceGroupName := range resourceGroups {
			if strings.TrimSpace(resourceGroupName) == "" {
				return fmt.Errorf("connections[%d].resource_group_names[%d] must be non-empty", connIdx, rgIdx)
			}
		}
	}

	return nil
}

func buildAzureMonitoringDomainPayload(data AzureMonitoringDomainModel) (fmAzureVisibilityDomainPayload, error) {
	if err := validateAzureMonitoringDomainConfig(data, false); err != nil {
		return fmAzureVisibilityDomainPayload{}, err
	}

	connections := make([]fmAzureVisibilityDomainConnection, 0, len(data.Connections))
	for _, conn := range data.Connections {
		connectionID := ""
		if !conn.ID.IsNull() && !conn.ID.IsUnknown() && strings.TrimSpace(conn.ID.ValueString()) != "" {
			normalizedConnectionID, err := normalizeMaybeTypedID(conn.ID.ValueString())
			if err != nil {
				return fmAzureVisibilityDomainPayload{}, fmt.Errorf("invalid connection id for connection %q: %w", conn.Alias.ValueString(), err)
			}
			connectionID = normalizedConnectionID
		}

		credentialID, err := normalizeMaybeTypedID(conn.CredentialID.ValueString())
		if err != nil {
			return fmAzureVisibilityDomainPayload{}, fmt.Errorf("invalid credential_id for connection %q: %w", conn.Alias.ValueString(), err)
		}

		var resourceGroups []string
		if diags := conn.ResourceGroupNames.ElementsAs(context.Background(), &resourceGroups, false); diags.HasError() {
			return fmAzureVisibilityDomainPayload{}, fmt.Errorf("invalid resource_group_names for connection %q", conn.Alias.ValueString())
		}

		connections = append(connections, fmAzureVisibilityDomainConnection{
			ID:                 connectionID,
			Alias:              strings.TrimSpace(conn.Alias.ValueString()),
			RegionName:         strings.TrimSpace(conn.RegionName.ValueString()),
			CredentialID:       credentialID,
			SubscriptionID:     strings.TrimSpace(conn.SubscriptionID.ValueString()),
			ResourceGroupNames: trimNonEmptyStrings(resourceGroups),
		})
	}

	return fmAzureVisibilityDomainPayload{
		Name:                strings.TrimSpace(data.Name.ValueString()),
		TappingMethod:       strings.TrimSpace(data.TappingMethod.ValueString()),
		UserLaunched:        data.UserLaunched.ValueBool(),
		DualStackPreferIPv6: data.DualStackPreferIPv6.ValueBool(),
		Connections:         connections,
		UseLoadBalancer:     data.UseLoadBalancer.ValueBool(),
	}, nil
}

func (r *AzureMonitoringDomain) setStateFromResponse(data *AzureMonitoringDomainModel, respBytes []byte) error {
	var fmResp fmAzureVisibilityDomainResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return fmt.Errorf("unable to parse Azure monitoring domain response: %w", err)
	}

	if strings.TrimSpace(fmResp.AzureVisibilityDomain.ID) == "" {
		return fmt.Errorf("Azure monitoring domain response missing id")
	}

	typedID, err := commonutils.MakeTypedID(commonutils.ModuleMonitoringDomain, commonutils.TypeAzure, fmResp.AzureVisibilityDomain.ID)
	if err != nil {
		return err
	}

	data.ID = types.StringValue(typedID)
	data.Name = types.StringValue(fmResp.AzureVisibilityDomain.Name)
	data.TappingMethod = types.StringValue(fmResp.AzureVisibilityDomain.TappingMethod)
	data.UseLoadBalancer = types.BoolValue(fmResp.AzureVisibilityDomain.UseLoadBalancer)
	data.UserLaunched = types.BoolValue(fmResp.AzureVisibilityDomain.UserLaunched)
	data.DualStackPreferIPv6 = types.BoolValue(fmResp.AzureVisibilityDomain.DualStackPreferIPv6)

	configuredCredentialsByIndex := map[int]string{}
	for idx, existingConn := range data.Connections {
		configuredCredentialsByIndex[idx] = existingConn.CredentialID.ValueString()
	}

	data.Connections = make([]AzureMonitoringDomainConnectionModel, 0, len(fmResp.AzureVisibilityDomain.Connections))
	for idx, conn := range fmResp.AzureVisibilityDomain.Connections {
		resolvedCredentialID := conn.CredentialID
		if configuredValue, ok := configuredCredentialsByIndex[idx]; ok && strings.TrimSpace(configuredValue) != "" {
			resolvedCredentialID = configuredValue
		}

		resolvedConnectionID := types.StringNull()
		if strings.TrimSpace(conn.ID) != "" {
			typedConnID, typedErr := commonutils.MakeTypedID(commonutils.ModuleConnection, commonutils.TypeAzure, conn.ID)
			if typedErr != nil {
				return fmt.Errorf("unable to build typed Azure connection id from response: %w", typedErr)
			}
			resolvedConnectionID = types.StringValue(typedConnID)
		}

		resourceGroupValues := make([]attr.Value, 0, len(conn.ResourceGroupNames))
		for _, resourceGroupName := range conn.ResourceGroupNames {
			resourceGroupValues = append(resourceGroupValues, types.StringValue(resourceGroupName))
		}
		resourceGroupList, diags := types.ListValue(types.StringType, resourceGroupValues)
		if diags.HasError() {
			return fmt.Errorf("unable to build resource_group_names list for connection %q", conn.Alias)
		}

		data.Connections = append(data.Connections, AzureMonitoringDomainConnectionModel{
			ID:                 resolvedConnectionID,
			Alias:              types.StringValue(conn.Alias),
			RegionName:         types.StringValue(conn.RegionName),
			CredentialID:       types.StringValue(resolvedCredentialID),
			SubscriptionID:     types.StringValue(conn.SubscriptionID),
			ResourceGroupNames: resourceGroupList,
		})
	}

	return nil
}

func (r *AzureMonitoringDomain) findAzureMonitoringDomainIDByName(ctx context.Context, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("name is empty")
	}

	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		azureVisibilityDomainBasePath,
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return "", err
	}

	var fmResp fmAzureVisibilityDomainsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return "", fmt.Errorf("unable to parse Azure monitoring domain list response: %w", err)
	}

	matching := make([]string, 0)
	for _, md := range fmResp.AzureVisibilityDomains {
		if strings.EqualFold(strings.TrimSpace(md.Name), strings.TrimSpace(name)) && strings.TrimSpace(md.ID) != "" {
			matching = append(matching, strings.TrimSpace(md.ID))
		}
	}

	if len(matching) == 0 {
		return "", fmt.Errorf("created Azure monitoring domain %q was not found in list response", name)
	}
	if len(matching) > 1 {
		return "", fmt.Errorf("multiple Azure monitoring domains matched name %q; cannot determine unique id", name)
	}

	return matching[0], nil
}

func extractAzureMonitoringDomainID(respBytes []byte) string {
	if len(respBytes) == 0 {
		return ""
	}

	type responseWithID struct {
		ID string `json:"id"`
	}

	type responseWithSingle struct {
		AzureVisibilityDomain responseWithID `json:"azureVisibilityDomain"`
	}

	type responseWithList struct {
		AzureVisibilityDomains []responseWithID `json:"azureVisibilityDomains"`
	}

	var byID responseWithID
	if err := json.Unmarshal(respBytes, &byID); err == nil && strings.TrimSpace(byID.ID) != "" {
		return strings.TrimSpace(byID.ID)
	}

	var single responseWithSingle
	if err := json.Unmarshal(respBytes, &single); err == nil && strings.TrimSpace(single.AzureVisibilityDomain.ID) != "" {
		return strings.TrimSpace(single.AzureVisibilityDomain.ID)
	}

	var list responseWithList
	if err := json.Unmarshal(respBytes, &list); err == nil && len(list.AzureVisibilityDomains) == 1 {
		return strings.TrimSpace(list.AzureVisibilityDomains[0].ID)
	}

	return ""
}

func extractAzureMonitoringDomainIDFromLocation(location string) string {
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

func isDeletedAzureMonitoringDomainError(err error) bool {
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

func azureMonitoringDomainReplacementPaths(stateData, planData AzureMonitoringDomainModel) path.Paths {
	var replace path.Paths

	if !stateData.Name.Equal(planData.Name) {
		replace.Append(path.Root("name"))
	}
	if !stateData.TappingMethod.Equal(planData.TappingMethod) {
		replace.Append(path.Root("tapping_method"))
	}
	if !stateData.UseLoadBalancer.Equal(planData.UseLoadBalancer) {
		replace.Append(path.Root("use_load_balancer"))
	}
	if !stateData.UserLaunched.Equal(planData.UserLaunched) {
		replace.Append(path.Root("user_launched"))
	}
	if !stateData.DualStackPreferIPv6.Equal(planData.DualStackPreferIPv6) {
		replace.Append(path.Root("dual_stack_prefer_ipv6"))
	}

	if len(planData.Connections) < len(stateData.Connections) {
		replace.Append(path.Root("connections"))
		return replace
	}

	for idx, stateConn := range stateData.Connections {
		if idx >= len(planData.Connections) {
			replace.Append(path.Root("connections"))
			return replace
		}
		planConn := planData.Connections[idx]
		if !stateConn.Alias.Equal(planConn.Alias) ||
			!stateConn.RegionName.Equal(planConn.RegionName) ||
			!stateConn.CredentialID.Equal(planConn.CredentialID) ||
			!stateConn.SubscriptionID.Equal(planConn.SubscriptionID) {
			replace.Append(path.Root("connections").AtListIndex(idx))
		}
	}

	return replace
}

func trimNonEmptyStrings(values []string) []string {
	trimmed := make([]string, 0, len(values))
	for _, value := range values {
		candidate := strings.TrimSpace(value)
		if candidate != "" {
			trimmed = append(trimmed, candidate)
		}
	}
	return trimmed
}
