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
	"bytes"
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

const awsVpcDetailsPath = "api/v1.3/cloud/aws/fabricDeployment/vpcs"

// Ensure provider defined types fully satisfy framework interfaces.
var _ datasource.DataSource = &AWSVpcDetailsDataSource{}
var _ datasource.DataSourceWithConfigure = &AWSVpcDetailsDataSource{}

func NewAWSVpcDetailsDataSource() datasource.DataSource {
	return &AWSVpcDetailsDataSource{}
}

type AWSVpcDetailsDataSource struct {
	fmClient *fmclient.FmClient
}

type AWSVpcDetailsDataSourceModel struct {
	RegionName   types.String            `tfsdk:"region_name"`
	CredentialID types.String            `tfsdk:"credential_id"`
	Vpcs         []AWSVpcDetailsVPCModel `tfsdk:"vpcs"`
}

type AWSVpcDetailsVPCModel struct {
	OwnerID    types.String `tfsdk:"owner_id"`
	Discovered types.Bool   `tfsdk:"discovered"`
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
}

type fmAwsVpcDetailsRequest struct {
	RegionName   string `json:"regionName"`
	CredentialID string `json:"credentialId"`
}

type fmAwsVpcDetailsResponse struct {
	AWSVpcResponse fmAwsVpcResponse `json:"awsVpcResponse"`
}

type fmAwsVpcResponse struct {
	Vpcs []fmAwsVpc `json:"vpcs"`
}

type fmAwsVpc struct {
	OwnerID    string `json:"ownerId"`
	Discovered bool   `json:"discovered"`
	ID         string `json:"id"`
	Name       string `json:"name"`
}

func (d *AWSVpcDetailsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_aws_vpc_details"
}

func (d *AWSVpcDetailsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Data source to fetch AWS VPC details from FM for a required region and credential.",
		Attributes: map[string]schema.Attribute{
			"region_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "AWS region name, for example us-west-2.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"credential_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "AWS credential raw ID.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"vpcs": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "List of VPCs returned by FM.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"owner_id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "AWS owner account ID of the VPC.",
						},
						"discovered": schema.BoolAttribute{
							Computed:            true,
							MarkdownDescription: "Whether FM discovered this VPC.",
						},
						"id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "AWS VPC ID.",
						},
						"name": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "VPC display name.",
						},
					},
				},
			},
		},
	}
}

func (d *AWSVpcDetailsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *AWSVpcDetailsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data AWSVpcDetailsDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	regionName := strings.TrimSpace(data.RegionName.ValueString())
	if regionName == "" {
		resp.Diagnostics.AddError("Missing region_name", "region_name must not be empty")
		return
	}

	rawCredentialID, err := normalizeID(data.CredentialID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to parse credential_id", err.Error())
		return
	}

	payload := fmAwsVpcDetailsRequest{
		RegionName:   regionName,
		CredentialID: rawCredentialID,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to marshal VPC request payload", err.Error())
		return
	}

	respBytes, err := d.fmClient.DoRequest(
		ctx,
		"POST",
		awsVpcDetailsPath,
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to fetch AWS VPC details",
			fmt.Sprintf("POST %s failed: %v", awsVpcDetailsPath, err),
		)
		return
	}

	var fmResp fmAwsVpcDetailsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		resp.Diagnostics.AddError("Unable to parse AWS VPC details response", err.Error())
		return
	}

	data.RegionName = types.StringValue(regionName)
	data.Vpcs = make([]AWSVpcDetailsVPCModel, 0, len(fmResp.AWSVpcResponse.Vpcs))
	for _, vpc := range fmResp.AWSVpcResponse.Vpcs {
		data.Vpcs = append(data.Vpcs, AWSVpcDetailsVPCModel{
			OwnerID:    types.StringValue(vpc.OwnerID),
			Discovered: types.BoolValue(vpc.Discovered),
			ID:         types.StringValue(vpc.ID),
			Name:       types.StringValue(vpc.Name),
		})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
