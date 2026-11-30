---
page_title: "Unified Monitoring Sessions"
subcategory: "Unified Monitoring Sessions"
description: "Read cloud landing page unified monitoring sessions from Gigamon FM."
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

## Data Source: `gigamon_unified_monitoring_sessions`

Use this data source to fetch the unified monitoring sessions shown on the FM cloud landing page for a specific platform.

## Example Usage

```hcl
data "gigamon_unified_monitoring_sessions" "aws" {
  platform = "aws"
}

output "landing_page_sessions" {
  value = data.gigamon_unified_monitoring_sessions.aws.cloud_landing_page_data
}
```

## Endpoint

* `GET /api/v1.3/cloud/unitedMonitoringSessions/getUnitedMonitoringSessionForCloudLandingPage?platform=<platform>`

Supported platform values:

* `aws`
* `azure`

## Notes

* `monitor_session_id` is returned as a typed unified monitoring session ID.
* `monitoring_domain_id`, `connection_ids`, and `centralized_node_conn_id` are returned as typed IDs.
* `monitoring_session_ids` are returned as typed monitoring session IDs.
* FM returns some landing page counters as strings; the provider preserves those fields as strings where FM does.

## Attributes Reference

* `platform (String)` Required cloud platform.
* `total_items (Number)` Total number of unified monitoring sessions returned by FM.
* `cloud_landing_page_data (List of Object)` Unified monitoring sessions returned by the landing page endpoint.

## Nested Attributes

### `cloud_landing_page_data`

* `monitor_session_id (String)` Typed ID of the parent unified monitoring session.
* `monitoring_session_alias (String)` Unified monitoring session alias.
* `alarms (String)` Alarm count as reported by FM.
* `tools (String)` Tool summary string reported by FM.
* `monitoring_domain_id (String)` Typed ID of the monitoring domain.
* `monitoring_domain_alias (String)` Monitoring domain alias.
* `deploy_status (String)` Deployment status from FM.
* `platform (String)` Platform for this unified monitoring session.
* `health_status (String)` Health status from FM.
* `no_of_healthy_vseries_nodes (String)` Healthy V-Series node count reported by FM.
* `total_no_of_vseries_nodes (String)` Total V-Series node count reported by FM.
* `uctv_filtering_enabled (Boolean)` Whether UCTV filtering is enabled.
* `uctv_precryption_enabled (Boolean)` Whether UCTV precryption is enabled.
* `uctv_precryption_filtering_enabled (Boolean)` Whether UCTV precryption filtering is enabled.
* `vseries_node_ids (List of String)` V-Series node identifiers returned by FM.
* `distribute_traffic (Boolean)` Whether traffic distribution is enabled.
* `uctv_mirror_traffic_enabled (Boolean)` Whether UCTV mirror traffic is enabled.
* `connection_ids (List of String)` Typed connection IDs attached to the unified monitoring session.
* `connection_aliases (List of String)` Connection aliases returned by FM.
* `no_of_healthy_target_sources (String)` Healthy target source count reported by FM.
* `total_no_of_target_sources (String)` Total target source count reported by FM.
* `monitoring_session_ids (List of String)` Typed child monitoring session IDs.
* `no_of_deploy_success_target_sources (Number)` Number of successfully deployed target sources.
* `no_of_deploy_failed_target_sources (Number)` Number of failed target source deployments.
* `no_of_deploy_success_vseries_nodes (Number)` Number of successfully deployed V-Series nodes.
* `no_of_deploy_failed_vseries_nodes (Number)` Number of failed V-Series node deployments.
* `centralized_node_conn_id (String)` Typed centralized node connection ID.
* `sbi_logging_enabled (Boolean)` Whether SBI logging is enabled.
* `gvhttp2_logging_enabled (Boolean)` Whether GVHTTP2 logging is enabled.
* `cloud5g_logging_enabled (Boolean)` Whether Cloud 5G logging is enabled.
* `uniform_traffic_policy (Boolean)` Whether uniform traffic policy is enabled.
* `monitoring_session_status_response (Object)` Deployment and health details grouped by connection.

### `monitoring_session_status_response`

* `monitoring_session_id (String)` Typed unified monitoring session ID.
* `alias (String)` Alias returned by FM.
* `monitoring_domain_id (String)` Typed monitoring domain ID.
* `monitoring_domain_alias (String)` Monitoring domain alias.
* `status (String)` Overall status for the unified monitoring session.
* `monitoring_session_status_by_connection (List of Object)` Per-connection deployment details.

### `monitoring_session_status_by_connection`

* `conn_id (String)` Typed connection ID.
* `conn_alias (String)` Connection alias.
* `uctv_filtering_enabled (Boolean)` Whether UCTV filtering is enabled for this connection.
* `platform (String)` Connection platform.
* `alias (String)` Alias returned by FM.
* `deployment_start_time (Number)` Deployment start time in epoch milliseconds.
* `deployment_end_time (Number)` Deployment end time in epoch milliseconds.
* `operation (String)` Operation name, such as `deploy`.
* `deployment_status (String)` Deployment status for this connection.
* `num_targets_deployed_success (Number)` Number of successfully deployed target sources.
* `num_targets_deployed_failure (Number)` Number of failed target source deployments.
* `num_vseries_deployed_success (Number)` Number of successfully deployed V-Series nodes.
* `num_vseries_deployed_failure (Number)` Number of failed V-Series node deployments.
* `num_targets_undeployed_success (Number)` Number of successfully undeployed target sources.
* `num_targets_undeployed_failure (Number)` Number of failed target source undeployments.
* `num_vseries_undeployed_success (Number)` Number of successfully undeployed V-Series nodes.
* `num_vseries_undeployed_failure (Number)` Number of failed V-Series node undeployments.
* `targets_deployed_failure (List of Object)` Failed deployed targets.
* `vseries_deployed_success (List of Object)` Successfully deployed V-Series nodes.
* `vseries_deployed_failure (List of Object)` Failed V-Series deployments.
* `targets_undeployed_failure (List of Object)` Failed target undeployments.
* `vseries_undeployed_failure (List of Object)` Failed V-Series undeployments.
* `targets_and_nodes_synced (List of Object)` Synced targets and V-Series nodes.
* `num_of_unlicensed_nics (Number)` Number of unlicensed NICs.
* `num_of_unlicensed_targets (Number)` Number of unlicensed targets.
* `mon_session_unlicensed_nics (List of Object)` Unlicensed NIC details when FM returns them.
* `failure_messages (List of String)` Failure messages reported by FM.
* `number_of_healthy_vseries_monitoring_sessions (Number)` Healthy V-Series monitoring session count.
* `total_vseries_monitoring_sessions (Number)` Total V-Series monitoring session count.
* `number_of_healthy_target_monitoring_sessions (Number)` Healthy target monitoring session count.
* `total_target_monitoring_sessions (Number)` Total target monitoring session count.
* `display_num_targets (Boolean)` Whether FM indicates target counts should be displayed.

### Shared Node Objects

The nested lists such as `vseries_deployed_success` and `targets_and_nodes_synced` use a common object shape:

* `id (String)` Node or target identifier.
* `name (String)` Node or target name.
* `ip_address (String)` IP address returned by FM.