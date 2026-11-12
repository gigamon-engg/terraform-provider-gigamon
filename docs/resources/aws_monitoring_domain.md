---
page_title: "AWS Monitoring Domain"
subcategory: "AWS"
description: "Manage AWS inline monitoring domains in Gigamon FM."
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

# gigamon_aws_monitoring_domain

Manages an AWS inline monitoring domain through `api/v1.3/cloud/aws/visibilityDomain`.

## Example Usage

```hcl
resource "gigamon_aws_monitoring_domain" "inline" {
  name                   = "inlineMD"
  tapping_method         = "inline"
  use_load_balancer      = true
  user_launched          = true
  dual_stack_prefer_ipv6 = false

  connections = [
    {
      alias         = "conn_inline"
      region_name   = "us-west-2"
      credential_id = "6aab69a05f29620dda380381"

      vpcs = [
        {
          owner_id = "244919184467"
          id       = "vpc-0f3f346103394d560"
          name     = "Mustaq-vpc"
        }
      ]
    }
  ]
}

resource "gigamon_aws_node_group_config" "inline_ng" {
  monitoring_domain_id = gigamon_aws_monitoring_domain.inline.id
  connection_id        = gigamon_aws_monitoring_domain.inline.connections[0].id
  load_balancer_name   = "mustaq-GWLB-inline-auto-mustaq"
  load_balancer_arn    = "arn:aws:elasticloadbalancing:us-west-2:244919184467:loadbalancer/gwy/mustaq-GWLB-inline-auto-mustaq/f0ceaeda33e2882d"

  node_groups = [
    {
      alias                   = "IN-node-1"
      auto_scaling_group_name = "mustaq-inline-ASG-auto-mustaq"
      auto_scaling_group_arn  = "arn:aws:autoscaling:us-west-2:244919184467:autoScalingGroup:f059f38d-b163-4a1c-849b-d62bd8984a29:autoScalingGroupName/mustaq-inline-ASG-auto-mustaq"
      inline                  = true
    }
  ]
}
```

## Argument Reference

- `name` - (Required) Monitoring domain name.
- `tapping_method` - (Required) Must be `inline`.
- `use_load_balancer` - (Optional) Must be `true` when configured.
- `user_launched` - (Optional, write-only) Request-only flag controlling FM create and update behavior.
- `use_public_ip_for_notifications` - (Optional) Whether notifications should use a public IP address. Not configurable when `user_launched = true`.
- `dual_stack_prefer_ipv6` - (Optional) Prefer IPv6 when dual stack is available.
- `connections` - (Required) List of connection objects. At least one connection is required.

Each `connections` object supports:

- `alias` - (Required) Connection alias.
- `region_name` - (Required) AWS region name.
- `credential_id` - (Required) AWS credential ID. Raw or typed ID is accepted.
- `vpcs` - (Required) List of VPC objects for this connection.

Each `vpcs` object supports:

- `owner_id` - (Required) AWS account owner ID.
- `id` - (Required) AWS VPC ID.
- `name` - (Required) AWS VPC name.

## Attribute Reference

- `id` - Typed ID of the monitoring domain.
- `connections[*].id` - Typed ID of the AWS connection returned by FM for the corresponding connection entry.

## Notes

- FM currently rejects the `awsVisibilityDomain.connections[*].id` value when it is sent as `gigamon_aws_node_group_config.connection_id`, even though the visibility-domain GET response returns that identifier.
- Until FM accepts that identifier for the node group config API, use a separately validated connection ID value for `gigamon_aws_node_group_config.connection_id`.
