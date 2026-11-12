---
page_title: "AWS Node Group Config"
subcategory: "AWS"
description: "Manage AWS node group configuration for a monitoring domain load balancer."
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

# gigamon_aws_node_group_config

Manages the AWS node group configuration stored at `api/v1.3/cloud/aws/nodeGroup/configs/<monitoring-domain-id>`.

This resource supports `GET`, `POST`, and `PATCH`. Delete is not supported by FM through this API.

## Example Usage

```hcl
resource "gigamon_aws_node_group_config" "example" {
  monitoring_domain_id = gigamon_aws_monitoring_domain.inline_md.id
  load_balancer_name   = "prod-inline-nlb"
  load_balancer_arn    = "arn:aws:elasticloadbalancing:us-west-2:123456789012:loadbalancer/net/prod-inline-nlb/50dc6c495c0c9188"
  connection_id        = "connection::aws::11111111-2222-3333-4444-555555555555"

  node_groups = [
    {
      alias                   = "inline-node-group"
      auto_scaling_group_name = "inline-asg"
      auto_scaling_group_arn  = "arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/inline-asg"
      inline                  = true
    },
    {
      alias                   = "tool-node-group"
      auto_scaling_group_name = "tool-asg"
      auto_scaling_group_arn  = "arn:aws:autoscaling:us-west-2:123456789012:autoScalingGroup:*:autoScalingGroupName/tool-asg"
      inline                  = false
    }
  ]
}
```

## Argument Reference

- `monitoring_domain_id` - (Required) Monitoring domain ID used in the request URL. A raw UUID or typed ID is accepted.
- `load_balancer_name` - (Required) Load balancer name.
- `load_balancer_arn` - (Required) Load balancer ARN.
- `connection_id` - (Required) Connection ID. A raw UUID or typed ID is accepted.
- `node_groups` - (Required) List of node group objects. At least one object is required, and exactly one object must set `inline = true`.

Each `node_groups` object supports:

- `alias` - (Required) Node group alias.
- `auto_scaling_group_name` - (Required) Auto Scaling group name.
- `auto_scaling_group_arn` - (Required) Auto Scaling group ARN.
- `inline` - (Required) Whether this node group is the inline node group.

## Behavior Notes

- Terraform plan fails if any required field is empty.
- Terraform plan fails if `node_groups` does not contain exactly one entry with `inline = true`.
- Destroy is intentionally blocked and returns this message:
  `Delete operation is not supported, Unregister the node group from the load balancer to delete the node group config`