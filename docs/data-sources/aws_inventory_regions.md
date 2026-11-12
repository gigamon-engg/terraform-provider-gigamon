---
page_title: "AWS Inventory Regions"
subcategory: "AWS"
description: "Read AWS inventory regions from Gigamon FM."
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

## Data Source: `gigamon_aws_inventory_regions`

Use this data source to fetch the AWS region inventory visible to Fabric Manager.

## Example Usage

```hcl
data "gigamon_aws_inventory_regions" "all" {}

output "aws_regions" {
  value = data.gigamon_aws_inventory_regions.all.aws_regions
}
```

## Endpoint

* `GET /api/v1.3/cloud/aws/inventory/regions`

## Response Shape

```json
{
  "awsRegions": [
    {
      "name": "ap-south-2",
      "alias": "Asia Pacific (Hyderabad)"
    },
    {
      "name": "ca-central-1",
      "alias": "Canada (Central)"
    }
  ]
}
```

## Attributes Reference (Read-only)

* `aws_regions (List of Object)` - AWS regions returned by FM.
* `aws_regions.name (String)` - Region code (for example, `ap-south-2`).
* `aws_regions.alias (String)` - Human-readable AWS region name.
