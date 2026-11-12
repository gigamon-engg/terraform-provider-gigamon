---
page_title: "Azure Monitoring Domain"
subcategory: "Azure"
description: "Manage Azure inline monitoring domains in Gigamon FM."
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

# gigamon_azure_monitoring_domain

Manages an Azure inline monitoring domain through `api/v1.3/cloud/azure/visibilityDomain`.

Only `inline` tapping is supported. `use_load_balancer` must be `true`.

Updates are limited to:

- appending new `connections` entries
- changing `resource_group_names` on existing connections

Changes to other fields replace the monitoring domain.

## Example Usage

```hcl
resource "gigamon_azure_monitoring_domain" "inline" {
  name                   = var.azure_monitoring_domain_name
  tapping_method         = "inline"
  use_load_balancer      = true
  user_launched          = var.user_launched
  dual_stack_prefer_ipv6 = var.dual_stack_prefer_ipv6

  connections = [
    {
      alias                = var.connection_alias
      region_name          = var.region_name
      credential_id        = var.azure_credential_id
      subscription_id      = var.subscription_id
      resource_group_names = var.resource_group_names
    }
  ]
}

resource "gigamon_azure_node_group_config" "inline_ng" {
  monitoring_domain_id = gigamon_azure_monitoring_domain.inline.id
  connection_id        = "connection::azure::8bc3acb0-0766-4c42-9274-59f5aaad93ae"
  load_balancer_name   = "engg_gwlb"
  load_balancer_id     = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Network/loadBalancers/engg_gwlb"
  resource_group_name  = "Auto-RG3-d168"
  resource_group_id    = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168"

  node_groups = [
    {
      alias                          = "tier1_ng"
      virtual_machine_scale_set_name = "VSeries-tier1-vmss"
      virtual_machine_scale_set_id   = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Compute/virtualMachineScaleSets/VSeries-tier1-vmss"
      inline                         = true
    }
  ]
}
```

See the full runnable example in `examples/resources/azure_monitoring_domain`.

## Argument Reference

- `name` - (Required) Monitoring domain name.
- `tapping_method` - (Required) Must be `inline`.
- `use_load_balancer` - (Required) Must be `true`.
- `user_launched` - (Required) Whether the monitoring domain is user launched.
- `dual_stack_prefer_ipv6` - (Required) Prefer IPv6 when dual stack is available.
- `connections` - (Required) List of connection objects. At least one connection is required.

Each `connections` object supports:

- `alias` - (Required) Connection alias.
- `region_name` - (Required) Azure region name.
- `credential_id` - (Required) Azure credential ID. Raw or typed ID is accepted.
- `subscription_id` - (Required) Azure subscription ID.
- `resource_group_names` - (Required) List of Azure resource group names. At least one value is required.

## Attribute Reference

- `id` - Typed ID of the monitoring domain.
- `connections[*].id` - Typed ID of the Azure connection returned by FM for the corresponding connection entry.

## Notes

- Use [docs/resources/azure_node_group_config.md](docs/resources/azure_node_group_config.md) to manage the Azure load balancer node group configuration attached to this monitoring domain.

## Import

This resource supports Terraform import. The import `id` can be either the raw monitoring domain ID or the typed ID returned by Terraform.

```hcl
import {
  to = gigamon_azure_monitoring_domain.inline
  id = "monitoringDomain::azure::6ab0fd414f5e79b1dec81120"
}
```