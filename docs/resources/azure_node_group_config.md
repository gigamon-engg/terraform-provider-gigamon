---
page_title: "Azure Node Group Config"
subcategory: "Azure"
description: "Manage Azure node group configuration for a monitoring domain load balancer."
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

# gigamon_azure_node_group_config

Manages the Azure node group configuration stored at `api/v1.3/cloud/azure/nodeGroup/configs/<monitoring-domain-id>`.

This resource supports `GET`, `POST`, and `PATCH`. Delete is not supported by FM through this API.

## Example Usage

```hcl
resource "gigamon_azure_node_group_config" "example" {
  monitoring_domain_id = gigamon_azure_monitoring_domain.inline.id
  load_balancer_name   = "engg_gwlb"
  load_balancer_id     = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Network/loadBalancers/engg_gwlb"
  connection_id        = "connection::azure::8bc3acb0-0766-4c42-9274-59f5aaad93ae"
  resource_group_name  = "Auto-RG3-d168"
  resource_group_id    = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168"

  node_groups = [
    {
      alias                          = "tier1_ng"
      virtual_machine_scale_set_name = "VSeries-tier1-vmss"
      virtual_machine_scale_set_id   = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Compute/virtualMachineScaleSets/VSeries-tier1-vmss"
      inline                         = true
    },
    {
      alias                          = "tier2_ng"
      virtual_machine_scale_set_name = "VSeries-tier2-vmss"
      virtual_machine_scale_set_id   = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Compute/virtualMachineScaleSets/VSeries-tier2-vmss"
      inline                         = false
    }
  ]
}
```

## Argument Reference

- `monitoring_domain_id` - (Required) Monitoring domain ID used in the request URL. A raw UUID or typed ID is accepted.
- `load_balancer_name` - (Required) Azure load balancer name.
- `load_balancer_id` - (Required) Azure load balancer resource ID.
- `connection_id` - (Required) Connection ID. A raw UUID or typed ID is accepted.
- `resource_group_name` - (Required) Azure resource group name.
- `resource_group_id` - (Required) Azure resource group resource ID.
- `node_groups` - (Required) List of node group objects. At least one object is required, and exactly one object must set `inline = true`.

Each `node_groups` object supports:

- `alias` - (Required) Node group alias.
- `virtual_machine_scale_set_name` - (Required) Azure virtual machine scale set name.
- `virtual_machine_scale_set_id` - (Required) Azure virtual machine scale set resource ID.
- `inline` - (Required) Whether this node group is the inline node group.

## Behavior Notes

- Terraform plan fails if any required field is empty.
- Terraform plan fails if `node_groups` does not contain exactly one entry with `inline = true`.
- Destroy is intentionally blocked and returns this message:
  `Delete operation is not supported, Unregister the node group from the load balancer to delete the node group config`