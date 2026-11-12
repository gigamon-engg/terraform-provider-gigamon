---
page_title: "Monitoring Domain"
subcategory: "Common"
description: "Read monitoring domain details from Gigamon FM by ID."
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

## Data Source: `gigamon_monitoring_domain`

Use this data source to read monitoring domain details by ID, regardless of platform.

## Example Usage

```hcl
data "gigamon_monitoring_domain" "inline" {
  id = "monitoringDomain::aws::8c0aa3cc-1050-4edd-b447-e1e614c7ba3b"
}
```

## Endpoint

* `GET /api/v1.3/cloud/monitoringDomains/{id}`

## Argument Reference (User-provided)

* `id (String)` - Typed ID or raw UUID of the monitoring domain to read.

## Attributes Reference (Read-only)

* `alias (String)` - Monitoring domain alias.
* `centralized_node_conn_id (String)` - Typed ID of the centralized node connection.
* `user_launched (Bool)` - Whether the monitoring domain is user launched.
* `use_load_balancer (Bool)` - Whether the monitoring domain uses a load balancer.
* `uniform_traffic_policy (Bool)` - Whether uniform traffic policy is enabled.
* `mtu (Number)` - Monitoring domain MTU.
* `platform (String)` - Monitoring domain platform, for example `aws`, `vmware`, or `anyCloud`.
* `uctv_filtering_enabled (Bool)` - Whether UCTV filtering is enabled.
* `dual_stack_prefer_ipv6 (Bool)` - Whether IPv6 is preferred when dual stack is available.
* `connections (List of Object)` - Connection references attached to the monitoring domain.
* `connections.id (String)` - Typed ID of the connection.
* `connections.alias (String)` - Connection alias.