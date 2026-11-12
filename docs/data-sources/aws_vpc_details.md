---
page_title: "AWS VPC Details"
subcategory: "AWS"
description: "Fetch AWS VPC details from Gigamon FM by region and credential."
---

<!--
Copyright (c) 2017-2026 Gigamon, Inc. All rights reserved.

Author: Gigamon Terraform Team (gigamon-terraform-team@gigamon.com)

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, version 3 of the License.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>
-->

## Data Source: `gigamon_aws_vpc_details`

Use this data source to fetch AWS VPC information for a required AWS region and AWS credential.

## Example Usage

```hcl
data "gigamon_aws_vpc_details" "west2" {
  region_name   = "us-west-2"
  credential_id = "6a9fa1b74f5e79b1dec810ce"
}

output "vpcs" {
  value = data.gigamon_aws_vpc_details.west2.vpcs
}
```

## Endpoint

* `POST /api/v1.3/cloud/aws/fabricDeployment/vpcs`

## Request Payload

```json
{
  "regionName": "us-west-2",
  "credentialId": "6a9fa1b74f5e79b1dec810ce"
}
```

Both `regionName` and `credentialId` are required by FM.

## Response Shape

```json
{
  "awsVpcResponse": {
    "vpcs": [
      {
        "ownerId": "244919184467",
        "discovered": true,
        "id": "vpc-07eb1fad087768834",
        "name": "Regression_Test_Upgrade"
      },
      {
        "ownerId": "244919184467",
        "discovered": true,
        "id": "vpc-0dd5517e887ef838c",
        "name": "devtest_FQA-c089"
      }
    ]
  }
}
```

## Argument Reference (User-provided)

* `region_name (String)` - AWS region to query, for example `us-west-2`.
* `credential_id (String)` - AWS credential raw ID.

## Attributes Reference (Read-only)

* `vpcs (List of Object)` - VPC details returned by FM.
* `vpcs.owner_id (String)` - AWS account owner ID for the VPC.
* `vpcs.discovered (Bool)` - Whether the VPC is discovered by FM.
* `vpcs.id (String)` - AWS VPC ID.
* `vpcs.name (String)` - VPC name.
