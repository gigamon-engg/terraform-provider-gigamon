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

const awsCredentialsPath = "api/v1.3/cloud/aws/credentials"

// Ensure provider defined types fully satisfy framework interfaces.
var _ datasource.DataSource = &AWSCredentialsDataSource{}
var _ datasource.DataSourceWithConfigure = &AWSCredentialsDataSource{}
var _ datasource.DataSource = &AWSCredentialDataSource{}
var _ datasource.DataSourceWithConfigure = &AWSCredentialDataSource{}

func NewAWSCredentialsDataSource() datasource.DataSource {
	return &AWSCredentialsDataSource{}
}

func NewAWSCredentialDataSource() datasource.DataSource {
	return &AWSCredentialDataSource{}
}

type AWSCredentialsDataSource struct {
	fmClient *fmclient.FmClient
}

type AWSCredentialDataSource struct {
	fmClient *fmclient.FmClient
}

type fmAWSCredentialsResponse struct {
	AWSCredentials []fmAWSCredential `json:"awsCredentials"`
}

type fmAWSCredentialByIDResponse struct {
	AWSCredential fmAWSCredential `json:"awsCredential"`
}

type fmAWSCredential struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	CredentialState string `json:"credentialState"`
	AccessKey       string `json:"accessKey"`
	AuthType        string `json:"authType"`
}

type AWSCredentialsDataSourceModel struct {
	AWSCredentials []AWSCredentialsDataSourceItem `tfsdk:"aws_credentials"`
}

type AWSCredentialsDataSourceItem struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	CredentialState types.String `tfsdk:"credential_state"`
	AccessKey       types.String `tfsdk:"access_key"`
	AuthType        types.String `tfsdk:"auth_type"`
}

type AWSCredentialDataSourceModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	CredentialState types.String `tfsdk:"credential_state"`
	AccessKey       types.String `tfsdk:"access_key"`
	AuthType        types.String `tfsdk:"auth_type"`
}

func (d *AWSCredentialsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_aws_credentials"
}

func (d *AWSCredentialsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Data source to read all AWS credentials from FM.",
		Attributes: map[string]schema.Attribute{
			"aws_credentials": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "List of AWS credentials.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Typed ID of the AWS credential.",
						},
						"name": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Credential name.",
						},
						"credential_state": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Credential state.",
						},
						"access_key": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "AWS access key.",
						},
						"auth_type": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Authentication type.",
						},
					},
				},
			},
		},
	}
}

func (d *AWSCredentialsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *AWSCredentialsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data AWSCredentialsDataSourceModel

	respBytes, err := d.fmClient.DoRequest(
		ctx,
		"GET",
		awsCredentialsPath,
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read AWS credentials", err.Error())
		return
	}

	var fmResp fmAWSCredentialsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		resp.Diagnostics.AddError("Unable to parse AWS credentials response", err.Error())
		return
	}

	data.AWSCredentials = make([]AWSCredentialsDataSourceItem, 0, len(fmResp.AWSCredentials))
	for _, cred := range fmResp.AWSCredentials {
		typedID, err := commonutils.MakeTypedID(commonutils.ModuleAWSCredential, commonutils.TypeAWS, cred.ID)
		if err != nil {
			resp.Diagnostics.AddError("Unable to create AWS credential typed id", err.Error())
			return
		}

		item := AWSCredentialsDataSourceItem{
			ID:              types.StringValue(typedID),
			Name:            types.StringValue(cred.Name),
			CredentialState: types.StringValue(cred.CredentialState),
			AccessKey:       types.StringValue(cred.AccessKey),
			AuthType:        types.StringValue(cred.AuthType),
		}
		data.AWSCredentials = append(data.AWSCredentials, item)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (d *AWSCredentialDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_aws_credential"
}

func (d *AWSCredentialDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Data source to read one AWS credential by id from FM.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Typed ID (or raw ID) of the AWS credential.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Credential name.",
			},
			"credential_state": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Credential state.",
			},
			"access_key": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "AWS access key.",
			},
			"auth_type": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Authentication type.",
			},
		},
	}
}

func (d *AWSCredentialDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *AWSCredentialDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data AWSCredentialDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := normalizeID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse ID", err.Error())
		return
	}

	respBytes, err := d.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", awsCredentialsPath, rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read AWS credential", err.Error())
		return
	}

	var fmResp fmAWSCredentialByIDResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		resp.Diagnostics.AddError("Unable to parse AWS credential response", err.Error())
		return
	}

	typedID, err := commonutils.MakeTypedID(commonutils.ModuleAWSCredential, commonutils.TypeAWS, fmResp.AWSCredential.ID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create AWS credential typed id", err.Error())
		return
	}

	data.ID = types.StringValue(typedID)
	data.Name = types.StringValue(fmResp.AWSCredential.Name)
	data.CredentialState = types.StringValue(fmResp.AWSCredential.CredentialState)
	data.AccessKey = types.StringValue(fmResp.AWSCredential.AccessKey)
	data.AuthType = types.StringValue(fmResp.AWSCredential.AuthType)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func normalizeID(id string) (string, error) {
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
