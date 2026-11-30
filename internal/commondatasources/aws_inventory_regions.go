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

// Implements the Data Source for reading AWS inventory regions from FM.

package commondatasources

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/fmclient"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ datasource.DataSource = &AwsInventoryRegions{}
var _ datasource.DataSourceWithConfigure = &AwsInventoryRegions{}

// NewAwsInventoryRegions returns a new AWS inventory regions data source instance.
func NewAwsInventoryRegions() datasource.DataSource {
	return &AwsInventoryRegions{}
}

// AwsInventoryRegions lists regions available from FM AWS inventory endpoint.
type AwsInventoryRegions struct {
	fmClient *fmclient.FmClient
}

type awsInventoryRegionsModel struct {
	AwsRegions types.List `tfsdk:"aws_regions"`
}

type fmAwsInventoryRegionsResponse struct {
	AwsRegions []fmAwsRegion `json:"awsRegions"`
}

type fmAwsRegion struct {
	Name  string `json:"name"`
	Alias string `json:"alias"`
}

var awsRegionObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"name":  types.StringType,
		"alias": types.StringType,
	},
}

func (d *AwsInventoryRegions) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_aws_inventory_regions"
}

func (d *AwsInventoryRegions) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Read AWS inventory regions from Gigamon FM.",
		Attributes: map[string]schema.Attribute{
			"aws_regions": schema.ListNestedAttribute{
				MarkdownDescription: "AWS region list returned by FM inventory endpoint.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							MarkdownDescription: "AWS region code, for example ap-south-2.",
							Computed:            true,
						},
						"alias": schema.StringAttribute{
							MarkdownDescription: "AWS region display name from FM.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *AwsInventoryRegions) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *AwsInventoryRegions) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.fmClient == nil {
		resp.Diagnostics.AddError("Provider not configured", "FM client is nil.")
		return
	}

	var data awsInventoryRegionsModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	respBytes, err := d.fmClient.DoRequest(
		ctx,
		"GET",
		"api/v1.3/cloud/aws/inventory/regions",
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read AWS inventory regions",
			fmt.Sprintf("GET api/v1.3/cloud/aws/inventory/regions failed: %v", err),
		)
		return
	}

	var fmResp fmAwsInventoryRegionsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		resp.Diagnostics.AddError(
			"Unable to parse AWS inventory regions response",
			fmt.Sprintf("Response parse error: %v", err),
		)
		return
	}

	regionElems := make([]attr.Value, 0, len(fmResp.AwsRegions))
	for _, region := range fmResp.AwsRegions {
		regionObj, diags := types.ObjectValue(
			awsRegionObjectType.AttrTypes,
			map[string]attr.Value{
				"name":  types.StringValue(region.Name),
				"alias": types.StringValue(region.Alias),
			},
		)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		regionElems = append(regionElems, regionObj)
	}

	awsRegions, diags := types.ListValue(awsRegionObjectType, regionElems)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.AwsRegions = awsRegions

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
