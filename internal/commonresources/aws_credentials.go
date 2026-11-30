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

const awsCredentialsBasePath = "api/v1.3/cloud/aws/credentials"

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &AWSCredential{}
var _ resource.ResourceWithImportState = &AWSCredential{}
var _ resource.ResourceWithModifyPlan = &AWSCredential{}
var _ resource.ResourceWithValidateConfig = &AWSCredential{}

func NewAWSCredential() resource.Resource {
	return &AWSCredential{}
}

type AWSCredential struct {
	fmClient *fmclient.FmClient
}

type AWSCredentialModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	CredentialState types.String `tfsdk:"credential_state"`
	AccessKey       types.String `tfsdk:"access_key"`
	SecretKey       types.String `tfsdk:"secret_key"`
	AuthType        types.String `tfsdk:"auth_type"`
}

type fmAWSCredential struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	CredentialState string `json:"credentialState"`
	AccessKey       string `json:"accessKey"`
	AuthType        string `json:"authType"`
}

type fmAWSCredentialByIDResponse struct {
	AWSCredential fmAWSCredential `json:"awsCredential"`
}

type fmAWSCredentialsResponse struct {
	AWSCredentials []fmAWSCredential `json:"awsCredentials"`
}

type fmAWSCredentialCreatePayload struct {
	Name      string `json:"name"`
	AccessKey string `json:"accessKey"`
	SecretKey string `json:"secretKey"`
}

type fmAWSCredentialUpdatePayload struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AccessKey string `json:"accessKey"`
	SecretKey string `json:"secretKey"`
}

func (r *AWSCredential) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_aws_credential"
}

func (r *AWSCredential) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Gigamon AWS credential resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Typed ID of this AWS credential.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "AWS credential display name.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"credential_state": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Credential validation state in FM.",
			},
			"access_key": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "AWS access key.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"secret_key": schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				WriteOnly:           true,
				MarkdownDescription: "AWS secret key. This is write-only and never stored in Terraform state.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"auth_type": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Authentication type returned by FM.",
			},
		},
	}
}

func (r *AWSCredential) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *AWSCredential) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data AWSCredentialModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateAWSCredentialConfig(data, true); err != nil {
		resp.Diagnostics.AddError("Invalid AWS credential configuration", err.Error())
	}
}

func (r *AWSCredential) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.fmClient == nil {
		return
	}

	var planData AWSCredentialModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planData)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if planData.Name.IsNull() || planData.Name.IsUnknown() {
		return
	}

	currentRawID := ""
	if !req.State.Raw.IsNull() {
		var stateData AWSCredentialModel
		resp.Diagnostics.Append(req.State.Get(ctx, &stateData)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if !stateData.ID.IsNull() && !stateData.ID.IsUnknown() {
			var err error
			currentRawID, err = normalizeAWSCredentialID(stateData.ID.ValueString())
			if err != nil {
				resp.Diagnostics.AddError("Invalid AWS credential ID", err.Error())
				return
			}
		}
	}

	if err := r.validateUniqueCredentialName(ctx, planData.Name.ValueString(), currentRawID); err != nil {
		resp.Diagnostics.AddError("Duplicate AWS credential name", err.Error())
	}
}

func (r *AWSCredential) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data, cfgData AWSCredentialModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfgData)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if cfgData.SecretKey.IsUnknown() || cfgData.SecretKey.IsNull() || strings.TrimSpace(cfgData.SecretKey.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(path.Root("secret_key"), "Missing secret key", "secret_key must be provided and non-empty")
		return
	}

	payload := fmAWSCredentialCreatePayload{
		Name:      data.Name.ValueString(),
		AccessKey: data.AccessKey.ValueString(),
		SecretKey: cfgData.SecretKey.ValueString(),
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create AWS credential payload", err.Error())
		return
	}

	postResp, err := r.fmClient.DoRequest(
		ctx,
		"POST",
		awsCredentialsBasePath,
		nil,
		nil,
		bytes.NewBuffer(payloadBytes),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create AWS credential", err.Error())
		return
	}

	rawID := extractAWSCredentialID(postResp)
	if rawID == "" {
		rawID, err = r.findCredentialIDByNameAndAccessKey(ctx, data.Name.ValueString(), data.AccessKey.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Unable to determine created AWS credential ID", err.Error())
			return
		}
	}

	fmData, _, err := r.readCredential(ctx, rawID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read AWS credential after create", err.Error())
		return
	}

	if err := setAWSCredentialState(&data, fmData); err != nil {
		resp.Diagnostics.AddError("Unable to set AWS credential state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AWSCredential) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AWSCredentialModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeAWSCredentialID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	fmData, fromList, err := r.readCredential(ctx, rawID)
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("Unable to read AWS credential", err.Error())
		return
	}
	if fromList {
		resp.Diagnostics.AddWarning(
			"FM returned an empty AWS credential response",
			fmt.Sprintf("GET %s/%s returned HTTP 200 with an empty body for credential %q; state was refreshed from the AWS credentials list instead.", awsCredentialsBasePath, rawID, data.ID.ValueString()),
		)
	}

	if err := setAWSCredentialState(&data, fmData); err != nil {
		resp.Diagnostics.AddError("Unable to set AWS credential state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AWSCredential) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, cfgData AWSCredentialModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfgData)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeAWSCredentialID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	if cfgData.SecretKey.IsUnknown() || cfgData.SecretKey.IsNull() || strings.TrimSpace(cfgData.SecretKey.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(path.Root("secret_key"), "Missing secret key", "secret_key must be provided and non-empty")
		return
	}

	payload := fmAWSCredentialUpdatePayload{
		ID:        rawID,
		Name:      data.Name.ValueString(),
		AccessKey: data.AccessKey.ValueString(),
		SecretKey: cfgData.SecretKey.ValueString(),
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create AWS credential payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"PATCH",
		fmt.Sprintf("%s/%s", awsCredentialsBasePath, rawID),
		nil,
		nil,
		bytes.NewBuffer(payloadBytes),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update AWS credential", err.Error())
		return
	}

	fmData, _, err := r.readCredential(ctx, rawID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read AWS credential after update", err.Error())
		return
	}

	if err := setAWSCredentialState(&data, fmData); err != nil {
		resp.Diagnostics.AddError("Unable to set AWS credential state", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AWSCredential) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AWSCredentialModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeAWSCredentialID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"DELETE",
		fmt.Sprintf("%s/%s", awsCredentialsBasePath, rawID),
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
		resp.Diagnostics.AddError("Unable to delete AWS credential", err.Error())
	}
}

func (r *AWSCredential) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *AWSCredential) getCredentialByID(ctx context.Context, rawID string) (fmAWSCredential, error) {
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", awsCredentialsBasePath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return fmAWSCredential{}, err
	}

	return parseAWSCredentialByIDResponse(rawID, respBytes)
}

// readCredential falls back to the list endpoint when FM answers GET-by-id with an empty object.
// The bool result reports whether the data came from that fallback.
func (r *AWSCredential) readCredential(ctx context.Context, rawID string) (fmAWSCredential, bool, error) {
	fmData, err := r.getCredentialByID(ctx, rawID)
	if !errors.Is(err, errAWSCredentialEmptyResponse) {
		return fmData, false, err
	}

	credentials, listErr := r.listCredentials(ctx)
	if listErr != nil {
		return fmAWSCredential{}, false, fmt.Errorf("%w; unable to verify whether the credential still exists: %v", err, listErr)
	}
	for _, cred := range credentials {
		if strings.TrimSpace(cred.ID) == rawID {
			return cred, true, nil
		}
	}

	return fmAWSCredential{}, false, fmclient.NewFMError(
		fmclient.ObjectNotFound,
		fmt.Sprintf("AWS credential %q no longer exists in FM", rawID),
		err,
	)
}

var errAWSCredentialEmptyResponse = errors.New("FM returned HTTP 200 with an empty AWS credential response")

func parseAWSCredentialByIDResponse(rawID string, respBytes []byte) (fmAWSCredential, error) {
	var fmResp fmAWSCredentialByIDResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return fmAWSCredential{}, fmt.Errorf("unable to parse AWS credential %q response: %w", rawID, err)
	}

	if strings.TrimSpace(fmResp.AWSCredential.ID) == "" {
		return fmAWSCredential{}, fmt.Errorf("%w for credential %q", errAWSCredentialEmptyResponse, rawID)
	}

	return fmResp.AWSCredential, nil
}

func (r *AWSCredential) findCredentialIDByNameAndAccessKey(ctx context.Context, name, accessKey string) (string, error) {
	matching, err := r.findCredentialsByNameAndAccessKey(ctx, name, accessKey)
	if err != nil {
		return "", err
	}

	if len(matching) == 0 {
		return "", fmt.Errorf("no AWS credential matched name %q and access key", name)
	}
	if len(matching) > 1 {
		return "", fmt.Errorf("multiple AWS credentials matched name %q and access key; cannot determine unique id", name)
	}

	return matching[0].ID, nil
}

func (r *AWSCredential) validateUniqueCredentialName(ctx context.Context, name string, currentRawID string) error {
	matching, err := r.findCredentialsByName(ctx, name)
	if err != nil {
		return err
	}

	return validateUniqueAWSCredentialNameAgainstMatches(name, currentRawID, matching)
}

func (r *AWSCredential) findCredentialsByName(ctx context.Context, name string) ([]fmAWSCredential, error) {
	credentials, err := r.listCredentials(ctx)
	if err != nil {
		return nil, err
	}

	return findAWSCredentialsByName(credentials, name), nil
}

func (r *AWSCredential) findCredentialsByNameAndAccessKey(ctx context.Context, name, accessKey string) ([]fmAWSCredential, error) {
	credentials, err := r.listCredentials(ctx)
	if err != nil {
		return nil, err
	}

	matching := make([]fmAWSCredential, 0)
	for _, cred := range credentials {
		if cred.Name == name && cred.AccessKey == accessKey {
			matching = append(matching, cred)
		}
	}

	return matching, nil
}

func (r *AWSCredential) listCredentials(ctx context.Context) ([]fmAWSCredential, error) {
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		awsCredentialsBasePath,
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return nil, err
	}

	var fmResp fmAWSCredentialsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return nil, fmt.Errorf("unable to parse AWS credentials list response: %w", err)
	}

	return fmResp.AWSCredentials, nil
}

func findAWSCredentialsByName(credentials []fmAWSCredential, name string) []fmAWSCredential {
	matching := make([]fmAWSCredential, 0)
	for _, cred := range credentials {
		if strings.EqualFold(strings.TrimSpace(cred.Name), strings.TrimSpace(name)) {
			matching = append(matching, cred)
		}
	}
	return matching
}

func validateUniqueAWSCredentialNameAgainstMatches(name string, currentRawID string, matching []fmAWSCredential) error {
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

func extractAWSCredentialID(respBytes []byte) string {
	if len(respBytes) == 0 {
		return ""
	}

	type responseWithID struct {
		ID string `json:"id"`
	}

	type responseWithSingle struct {
		AWSCredential responseWithID `json:"awsCredential"`
	}

	type responseWithList struct {
		AWSCredentials []responseWithID `json:"awsCredentials"`
	}

	var byID responseWithID
	if err := json.Unmarshal(respBytes, &byID); err == nil && strings.TrimSpace(byID.ID) != "" {
		return byID.ID
	}

	var single responseWithSingle
	if err := json.Unmarshal(respBytes, &single); err == nil && strings.TrimSpace(single.AWSCredential.ID) != "" {
		return single.AWSCredential.ID
	}

	var list responseWithList
	if err := json.Unmarshal(respBytes, &list); err == nil && len(list.AWSCredentials) == 1 {
		return strings.TrimSpace(list.AWSCredentials[0].ID)
	}

	return ""
}

func normalizeAWSCredentialID(id string) (string, error) {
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

func validateAWSCredentialConfig(data AWSCredentialModel, allowUnknowns bool) error {
	if isMissingRequiredStringValue(data.Name, allowUnknowns) {
		return fmt.Errorf("name must be provided and contain non-whitespace characters")
	}
	if isMissingRequiredStringValue(data.AccessKey, allowUnknowns) {
		return fmt.Errorf("access_key must be provided and contain non-whitespace characters")
	}
	if isMissingRequiredStringValue(data.SecretKey, allowUnknowns) {
		return fmt.Errorf("secret_key must be provided and contain non-whitespace characters")
	}

	return nil
}

func isMissingRequiredStringValue(value types.String, allowUnknowns bool) bool {
	if value.IsNull() {
		return true
	}
	if value.IsUnknown() {
		return !allowUnknowns
	}
	return strings.TrimSpace(value.ValueString()) == ""
}

func setAWSCredentialState(data *AWSCredentialModel, fmData fmAWSCredential) error {
	typedID, err := commonutils.MakeTypedID(commonutils.ModuleAWSCredential, commonutils.TypeAWS, fmData.ID)
	if err != nil {
		return err
	}

	data.ID = types.StringValue(typedID)
	if strings.TrimSpace(fmData.Name) != "" || data.Name.IsNull() || data.Name.IsUnknown() {
		data.Name = types.StringValue(fmData.Name)
	}
	data.CredentialState = types.StringValue(fmData.CredentialState)
	if !isOmittedOrMaskedAWSAccessKey(fmData.AccessKey) || data.AccessKey.IsNull() || data.AccessKey.IsUnknown() {
		data.AccessKey = types.StringValue(fmData.AccessKey)
	}
	data.AuthType = types.StringValue(fmData.AuthType)
	data.SecretKey = types.StringNull()

	return nil
}

func isOmittedOrMaskedAWSAccessKey(v string) bool {
	v = strings.TrimSpace(v)
	return v == "" || strings.Contains(v, "*")
}
