---
page_title: "UCT-V Advanced Settings"
subcategory: "Monitoring"
description: "Manage advanced UCT-V runtime tuning for a monitoring domain in Gigamon FM."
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

# gigamon_uctv_advanced_settings

Manages the UCT-V advanced settings stored at `api/v1.3/cloud/uctvs/config/<monitoring-domain-id>`.

This resource tunes the ring-buffer memory, precryption flush timing, and path MTU used by UCT-V processing on a monitoring domain. FM does not expose a dedicated delete API for this endpoint, so Terraform destroy resets the settings back to FM defaults instead of removing the resource.

## Example Usage

```hcl
resource "gigamon_uctv_advanced_settings" "example" {
  monitoring_domain_id = "monitoringDomain::aws::11111111-1111-1111-1111-111111111111"

  secure_tunnel_ring_buffer_memory_mb = 128
  precryption_ring_buffer_memory_mb   = 128
  precryption_buffer_flush_timeout    = 250
  precryption_path_mtu                = 9000
}
```

## Argument Reference

### Required

- `monitoring_domain_id` - Monitoring domain ID used in the request URL. This can be a raw UUID or a typed ID such as `monitoringDomain::aws::...`.

### Optional

- `secure_tunnel_ring_buffer_memory_mb` - Ring buffer memory for secure tunnel processing, in MB. Valid range is `4` to `256`. Default is `64`.
- `precryption_ring_buffer_memory_mb` - Ring buffer memory for precryption processing, in MB. Valid range is `4` to `256`. Default is `64`.
- `precryption_buffer_flush_timeout` - Flush timeout in milliseconds for the precryption buffer. `0` disables the timeout. Valid values are `0` or any value from `100` to `1000`. Default is `250`.
- `precryption_path_mtu` - Path MTU used by precryption. Valid range is `512` to `9000`. Default is `9000`.

## Behavior Notes

- The provider validates all values during planning. Invalid values fail before FM receives the request.
- FM does not support a delete API for these settings. Destroy sends the default values back to FM so the monitoring-domain config is restored to its default advanced-setting state.
- The resource is scoped to a single monitoring domain. One resource should manage one UCT-V advanced-settings configuration.

## Attributes Reference

- `id` - The raw monitoring domain UUID used as the resource identifier.

## Import

```bash
terraform import gigamon_uctv_advanced_settings.example "monitoringDomain::aws::11111111-1111-1111-1111-111111111111"
```
