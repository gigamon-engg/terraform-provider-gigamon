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
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

const azureCredentialsBasePath = "api/v1.3/cloud/azure/credentials"

var azureCredentialNameRegex = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var errAzureCredentialNotFound = errors.New("azure credential not found")

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &AzureCredential{}
var _ resource.ResourceWithImportState = &AzureCredential{}
var _ resource.ResourceWithModifyPlan = &AzureCredential{}
var _ resource.ResourceWithValidateConfig = &AzureCredential{}

func NewAzureCredential() resource.Resource {
	return &AzureCredential{}
}

type AzureCredential struct {
	fmClient *fmclient.FmClient
}

type AzureCredentialModel struct {
	ID                   types.String `tfsdk:"id"`
	Name                 types.String `tfsdk:"name"`
	AzureEnvironment     types.String `tfsdk:"azure_environment"`
	ApplicationSecretKey types.String `tfsdk:"application_secret_key"`
	ApplicationClientID  types.String `tfsdk:"application_client_id"`
	TenantID             types.String `tfsdk:"tenant_id"`
}

type fmAzureCredential struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	AzureEnvironment     string `json:"azureEnvironment"`
	ApplicationSecretKey string `json:"applicationSecretKey"`
	ApplicationClientID  string `json:"applicationClientId"`
	TenantID             string `json:"tenantId"`
}

type fmAzureCredentialResponse struct {
	AzureCredential fmAzureCredential `json:"azureCredential"`
}

type fmAzureCredentialsResponse struct {
	AzureCredentials []fmAzureCredential `json:"azureCredentials"`
}

type fmAzureCredentialCreatePayload struct {
	AzureEnvironment     string `json:"azureEnvironment"`
	Name                 string `json:"name"`
	ApplicationSecretKey string `json:"applicationSecretKey"`
	ApplicationClientID  string `json:"applicationClientId"`
	TenantID             string `json:"tenantId"`
}

type fmAzureCredentialUpdatePayload struct {
	ID                   string `json:"id"`
	AzureEnvironment     string `json:"azureEnvironment"`
	Name                 string `json:"name"`
	ApplicationSecretKey string `json:"applicationSecretKey"`
	ApplicationClientID  string `json:"applicationClientId"`
	TenantID             string `json:"tenantId"`
}

func (r *AzureCredential) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_azure_credential"
}

func (r *AzureCredential) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Gigamon Azure credential resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Typed ID of this Azure credential.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Azure credential display name.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(azureCredentialNameRegex, "only alphanumeric, '-' and '_' are allowed"),
				},
			},
			"azure_environment": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Azure cloud environment. Must be Azure or AZURE_US_GOVERNMENT.",
				Validators: []validator.String{
					stringvalidator.OneOf("Azure", "AZURE_US_GOVERNMENT"),
				},
			},
			"application_secret_key": schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				WriteOnly:           true,
				MarkdownDescription: "Azure application secret key. This value is write-only and never stored in Terraform state.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"application_client_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Azure application client ID.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"tenant_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Azure tenant ID.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
		},
	}
}

func (r *AzureCredential) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *AzureCredential) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data AzureCredentialModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateAzureCredentialConfig(data, true); err != nil {
		resp.Diagnostics.AddError("Invalid Azure credential configuration", err.Error())
	}
}

func (r *AzureCredential) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.fmClient == nil {
		return
	}

	var planData AzureCredentialModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planData)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if planData.Name.IsNull() || planData.Name.IsUnknown() {
		return
	}

	currentRawID := ""
	if !req.State.Raw.IsNull() {
		var stateData AzureCredentialModel
		resp.Diagnostics.Append(req.State.Get(ctx, &stateData)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if !stateData.ID.IsNull() && !stateData.ID.IsUnknown() {
			var err error
			currentRawID, err = normalizeAzureCredentialID(stateData.ID.ValueString())
			if err != nil {
				resp.Diagnostics.AddError("Invalid Azure credential ID", err.Error())
				return
			}
		}
	}

	if err := r.validateUniqueCredentialName(ctx, planData.Name.ValueString(), currentRawID); err != nil {
		resp.Diagnostics.AddError("Duplicate Azure credential name", err.Error())
	}
}

func (r *AzureCredential) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data, cfgData AzureCredentialModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfgData)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if cfgData.ApplicationSecretKey.IsUnknown() || cfgData.ApplicationSecretKey.IsNull() || strings.TrimSpace(cfgData.ApplicationSecretKey.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(path.Root("application_secret_key"), "Missing application secret key", "application_secret_key must be provided and non-empty")
		return
	}

	payload := fmAzureCredentialCreatePayload{
		AzureEnvironment:     data.AzureEnvironment.ValueString(),
		Name:                 data.Name.ValueString(),
		ApplicationSecretKey: cfgData.ApplicationSecretKey.ValueString(),
		ApplicationClientID:  data.ApplicationClientID.ValueString(),
		TenantID:             data.TenantID.ValueString(),
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Azure credential payload", err.Error())
		return
	}

	postResp, err := r.fmClient.DoRequest(
		ctx,
		"POST",
		azureCredentialsBasePath,
		nil,
		nil,
		bytes.NewBuffer(payloadBytes),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Azure credential", err.Error())
		return
	}

	rawID := extractAzureCredentialID(postResp)
	if rawID == "" {
		rawID, err = r.findAzureCredentialIDByFields(ctx, data.Name.ValueString(), data.AzureEnvironment.ValueString(), data.ApplicationClientID.ValueString(), data.TenantID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Unable to determine created Azure credential ID", err.Error())
			return
		}
	}

	fmData, err := r.getAzureCredentialByID(ctx, rawID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Azure credential after create", err.Error())
		return
	}

	if err := setAzureCredentialState(&data, fmData); err != nil {
		resp.Diagnostics.AddError("Unable to set Azure credential state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AzureCredential) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AzureCredentialModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeAzureCredentialID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	fmData, err := r.getAzureCredentialByID(ctx, rawID)
	if err != nil {
		if errors.Is(err, errAzureCredentialNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read Azure credential", err.Error())
		return
	}

	if err := setAzureCredentialState(&data, fmData); err != nil {
		resp.Diagnostics.AddError("Unable to set Azure credential state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AzureCredential) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, cfgData AzureCredentialModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfgData)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeAzureCredentialID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	if cfgData.ApplicationSecretKey.IsUnknown() || cfgData.ApplicationSecretKey.IsNull() || strings.TrimSpace(cfgData.ApplicationSecretKey.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(path.Root("application_secret_key"), "Missing application secret key", "application_secret_key must be provided and non-empty")
		return
	}

	payload := fmAzureCredentialUpdatePayload{
		ID:                   rawID,
		AzureEnvironment:     data.AzureEnvironment.ValueString(),
		Name:                 data.Name.ValueString(),
		ApplicationSecretKey: cfgData.ApplicationSecretKey.ValueString(),
		ApplicationClientID:  data.ApplicationClientID.ValueString(),
		TenantID:             data.TenantID.ValueString(),
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Azure credential payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"PATCH",
		fmt.Sprintf("%s/%s", azureCredentialsBasePath, rawID),
		nil,
		nil,
		bytes.NewBuffer(payloadBytes),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update Azure credential", err.Error())
		return
	}

	fmData, err := r.getAzureCredentialByID(ctx, rawID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Azure credential after update", err.Error())
		return
	}

	if err := setAzureCredentialState(&data, fmData); err != nil {
		resp.Diagnostics.AddError("Unable to set Azure credential state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AzureCredential) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AzureCredentialModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeAzureCredentialID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"DELETE",
		fmt.Sprintf("%s/%s", azureCredentialsBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			return
		}
		resp.Diagnostics.AddError("Unable to delete Azure credential", err.Error())
	}
}

func (r *AzureCredential) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *AzureCredential) validateUniqueCredentialName(ctx context.Context, name string, currentRawID string) error {
	matching, err := r.findAzureCredentialsByName(ctx, name)
	if err != nil {
		return err
	}
	return validateUniqueAzureCredentialNameAgainstMatches(name, currentRawID, matching)
}

func (r *AzureCredential) findAzureCredentialsByName(ctx context.Context, name string) ([]fmAzureCredential, error) {
	credentials, err := r.listAzureCredentials(ctx)
	if err != nil {
		return nil, err
	}
	return findAzureCredentialsByName(credentials, name), nil
}

func (r *AzureCredential) listAzureCredentials(ctx context.Context) ([]fmAzureCredential, error) {
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		azureCredentialsBasePath,
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return nil, err
	}

	var fmResp fmAzureCredentialsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return nil, fmt.Errorf("unable to parse Azure credentials list response: %w", err)
	}

	return fmResp.AzureCredentials, nil
}

func findAzureCredentialsByName(credentials []fmAzureCredential, name string) []fmAzureCredential {
	matching := make([]fmAzureCredential, 0)
	for _, cred := range credentials {
		if strings.EqualFold(strings.TrimSpace(cred.Name), strings.TrimSpace(name)) {
			matching = append(matching, cred)
		}
	}
	return matching
}

func validateUniqueAzureCredentialNameAgainstMatches(name string, currentRawID string, matching []fmAzureCredential) error {
	duplicateCount := 0
	for _, cred := range matching {
		if strings.TrimSpace(currentRawID) != "" && strings.TrimSpace(cred.ID) == strings.TrimSpace(currentRawID) {
			continue
		}
		duplicateCount++
	}

	if duplicateCount == 0 {
		return nil
	}

	return fmt.Errorf("credential name {%s} exists", strings.TrimSpace(name))
}

func (r *AzureCredential) getAzureCredentialByID(ctx context.Context, rawID string) (fmAzureCredential, error) {
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		azureCredentialsBasePath,
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return fmAzureCredential{}, err
	}

	var fmResp fmAzureCredentialsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return fmAzureCredential{}, fmt.Errorf("unable to parse Azure credentials list response: %w", err)
	}

	for _, cred := range fmResp.AzureCredentials {
		if strings.TrimSpace(cred.ID) == strings.TrimSpace(rawID) {
			return cred, nil
		}
	}

	return fmAzureCredential{}, errAzureCredentialNotFound
}

func (r *AzureCredential) findAzureCredentialIDByFields(ctx context.Context, name, azureEnvironment, applicationClientID, tenantID string) (string, error) {
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		azureCredentialsBasePath,
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return "", err
	}

	var fmResp fmAzureCredentialsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return "", fmt.Errorf("unable to parse Azure credentials list response: %w", err)
	}

	matching := make([]fmAzureCredential, 0)
	for _, cred := range fmResp.AzureCredentials {
		if credentialMatches(cred, name, azureEnvironment, applicationClientID, tenantID) {
			matching = append(matching, cred)
		}
	}

	if len(matching) == 0 {
		return "", fmt.Errorf("no Azure credential matched the provided fields")
	}
	if len(matching) > 1 {
		return "", fmt.Errorf("multiple Azure credentials matched the provided fields; cannot determine unique id")
	}

	return matching[0].ID, nil
}

func credentialMatches(cred fmAzureCredential, name, azureEnvironment, applicationClientID, tenantID string) bool {
	return strings.TrimSpace(cred.Name) == strings.TrimSpace(name) &&
		strings.TrimSpace(cred.AzureEnvironment) == strings.TrimSpace(azureEnvironment) &&
		strings.TrimSpace(cred.ApplicationClientID) == strings.TrimSpace(applicationClientID) &&
		strings.TrimSpace(cred.TenantID) == strings.TrimSpace(tenantID)
}

func extractAzureCredentialID(respBytes []byte) string {
	if len(respBytes) == 0 {
		return ""
	}

	type responseWithID struct {
		ID string `json:"id"`
	}

	type responseWithSingle struct {
		AzureCredential responseWithID `json:"azureCredential"`
	}

	type responseWithList struct {
		AzureCredentials []responseWithID `json:"azureCredentials"`
	}

	var byID responseWithID
	if err := json.Unmarshal(respBytes, &byID); err == nil && strings.TrimSpace(byID.ID) != "" {
		return byID.ID
	}

	var single responseWithSingle
	if err := json.Unmarshal(respBytes, &single); err == nil && strings.TrimSpace(single.AzureCredential.ID) != "" {
		return single.AzureCredential.ID
	}

	var list responseWithList
	if err := json.Unmarshal(respBytes, &list); err == nil && len(list.AzureCredentials) == 1 {
		return strings.TrimSpace(list.AzureCredentials[0].ID)
	}

	return ""
}

func normalizeAzureCredentialID(id string) (string, error) {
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

func validateAzureCredentialConfig(data AzureCredentialModel, allowUnknowns bool) error {
	if isMissingRequiredStringValue(data.Name, allowUnknowns) {
		return fmt.Errorf("name must be provided and contain non-whitespace characters")
	}
	if isMissingRequiredStringValue(data.AzureEnvironment, allowUnknowns) {
		return fmt.Errorf("azure_environment must be provided and contain non-whitespace characters")
	}
	if isMissingRequiredStringValue(data.ApplicationClientID, allowUnknowns) {
		return fmt.Errorf("application_client_id must be provided and contain non-whitespace characters")
	}
	if isMissingRequiredStringValue(data.TenantID, allowUnknowns) {
		return fmt.Errorf("tenant_id must be provided and contain non-whitespace characters")
	}
	if isMissingRequiredStringValue(data.ApplicationSecretKey, allowUnknowns) {
		return fmt.Errorf("application_secret_key must be provided and contain non-whitespace characters")
	}
	return nil
}

func setAzureCredentialState(data *AzureCredentialModel, fmData fmAzureCredential) error {
	typedID, err := commonutils.MakeTypedID(commonutils.ModuleAzureCredential, commonutils.TypeAzure, fmData.ID)
	if err != nil {
		return err
	}

	data.ID = types.StringValue(typedID)
	data.Name = types.StringValue(fmData.Name)
	data.AzureEnvironment = types.StringValue(fmData.AzureEnvironment)
	data.ApplicationClientID = types.StringValue(fmData.ApplicationClientID)
	data.TenantID = types.StringValue(fmData.TenantID)
	data.ApplicationSecretKey = types.StringNull()

	return nil
}
