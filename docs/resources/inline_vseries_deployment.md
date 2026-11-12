---
page_title: "Inline V-Series Deployment"
subcategory: "Unified Monitoring Sessions"
description: "Manage inline V-Series deployment orchestration for a unified monitoring session in Gigamon FM."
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

## Resource: `gigamon_inline_vseries_deployment`

The `gigamon_inline_vseries_deployment` resource is the **final orchestration step** for an **inline-enabled Unified Monitoring Session**.

It is designed for workflows where you first create or update entities inside the Unified Monitoring Session, then ask the provider to:

- split the Unified Monitoring Session when needed,
- derive or apply V-Series endpoint-to-interface mappings,
- create the tunnel and link relationships required by the inline topology, and
- trigger the deployment in Fabric Manager.

Unlike application or map resources, this resource does not represent a single topology object inside the monitoring graph. It represents the **deployment intent** for the parent Unified Monitoring Session.

### Prerequisites and Constraints

- Use this resource with `gigamon_unified_monitoring_session` configured for **inline workflows**. In practice, the session should remain `inline = true` and should normally leave `auto_split = false`, because split orchestration is handled here.
- `monitoring_session_id` must be the **typed ID of the parent Unified Monitoring Session**, not one of the split child Monitoring Sessions.
- Each `tunnel_link` block must describe one unique logical source-to-destination connection. Duplicate logical connections are rejected during validation.
- For a non-inline source, at least one of `source.entity_id` or `source.entity_alias` must be set.
- For every destination, at least one of `destination.entity_id` or `destination.entity_alias` must be set.
- `destination.ingress_iface` is required when the destination is not the inline source itself.

The provider can infer `entity_type` in common cases, especially when you pass a typed `entity_id`. If you are wiring by alias or mixing entity kinds, set `entity_type` explicitly to avoid ambiguity.

## Example Usage

### Deploy an inline Unified Monitoring Session with provider-derived tunnel pairs

This is the most common pattern. You stage the Unified Monitoring Session and application resources first, then describe the logical inline path with `tunnel_link` blocks.

```hcl
resource "gigamon_unified_monitoring_session" "existing" {
  alias                = "ums-inline-main"
  monitoring_domain_id = gigamon_aws_monitoring_domain.domain.id
  connection_id        = gigamon_third_party_orchestration_connection.conn.id
  description          = "Inline deployment orchestrated by Terraform"
  inline               = true
}

resource "gigamon_app_viz" "appviz" {
  monitoring_session_id = gigamon_unified_monitoring_session.existing.id
  alias                 = "AppViz-Edit"
  action                = true
  mgmt_interface        = "internal"

  exporter_config = {
    monitor = {
      timeout = 300
    }
  }
}

resource "gigamon_inline_vseries_deployment" "deploy" {
  monitoring_session_id = gigamon_unified_monitoring_session.existing.id

  tunnel_link {
    source {
      node_group   = "inlineNodeGroup"
      egress_iface = "ens5"
    }

    destination {
      entity_id     = gigamon_app_viz.appviz.id
      node_group    = "oobNodeGroup"
      ingress_iface = "ens6"
      egress_iface  = "ens7"
    }
  }
}
```

In this pattern, omitting `source.entity_id` and `source.entity_alias` tells the provider to use the Unified Monitoring Session's inline source raw endpoint. The default alias used for that lookup is `FmAuto-inline-source` unless you override it.

### Chain multiple entity hops in one inline deployment

Use multiple `tunnel_link` blocks when traffic should move across more than one processing stage.

```hcl
resource "gigamon_inline_vseries_deployment" "deploy" {
  monitoring_session_id = gigamon_unified_monitoring_session.existing.id

  tunnel_link {
    source {
      node_group   = "inlineNodeGroup"
      egress_iface = "ens5"
    }

    destination {
      entity_id     = gigamon_app_viz.appviz.id
      node_group    = "oobNodeGroup"
      ingress_iface = "ens6"
      egress_iface  = "ens7"
    }
  }

  tunnel_link {
    source {
      entity_id    = gigamon_app_viz.appviz.id
      node_group   = "oobNodeGroup"
      egress_iface = "ens7"
    }

    destination {
      entity_id     = gigamon_app_masking.masking.id
      node_group    = "maskingNodeGroup"
      ingress_iface = "ens8"
      egress_iface  = "ens9"
    }
  }
}
```

### Provide explicit split-session interface mappings

`vm_endpoint_iface_mapping` is an advanced override for cases where you already know the split-session and V-Series mapping details and want to supply them directly instead of relying entirely on provider-derived mappings.

```hcl
resource "gigamon_inline_vseries_deployment" "deploy" {
  monitoring_session_id = gigamon_unified_monitoring_session.existing.id

  vm_endpoint_iface_mapping {
    monitoring_session_id = "monitoringSession::aws::11111111-2222-3333-4444-555555555555"
    node_group_ids        = ["nodeGroup-1"]
    vseries_node_ids      = ["vsn-01"]

    monitoring_session_endpoint_iface_mapping {
      iface       = "ens6"
      endpoint_id = gigamon_raw_endpoint.ingress.id
    }

    monitoring_session_endpoint_iface_mapping {
      iface       = "ens7"
      endpoint_id = gigamon_raw_endpoint.egress.id
      remote_ip   = "10.20.30.40"
    }
  }
}
```

## Argument Reference

### Required

- **`monitoring_session_id`** (String)  
  Typed ID of the parent `gigamon_unified_monitoring_session` that this deployment should orchestrate. This is the anchor for all split, mapping, and deployment operations. Changing this value replaces the resource because the deployment state is tied to a different Unified Monitoring Session.

### Optional

- **`existing_raw_ref_alias`** (String)  
  Alias used when the provider needs to locate the existing inline source raw endpoint inside the Unified Monitoring Session topology. If omitted, the provider defaults this value to `FmAuto-inline-source`. Override it only when your topology uses a different raw endpoint alias as the inline source reference.

- **`deployment_trigger`** (String)  
  Terraform-only trigger value used to force the deployment logic to run again even when the rest of the configuration is unchanged. A common pattern is `deployment_trigger = timestamp()` when you intentionally want the orchestration step to execute on every apply.

- **`tunnel_link`** (Block List)  
  Optional at the schema level, but required for the most common inline deployment workflow where the provider must derive split-session assignments, create tunnel and link relationships, and generate interface mappings from topology intent. Use one block per logical connection.

- **`vm_endpoint_iface_mapping`** (Block List)  
  Advanced mapping input for split-session endpoint-to-interface assignments. Most inline workflows can rely on provider-derived mappings from `tunnel_link`, but this block is available when you need to provide explicit mapping details.

### `tunnel_link` (Optional in schema, commonly required for topology-driven deployment)

Use `tunnel_link` to describe how traffic should move from one node group to the next.

If your goal is for Terraform to build the inline traffic path from high-level topology intent, you should treat this block as required. Without `tunnel_link`, the resource can still run in two narrower modes:

- deploy using explicitly supplied `vm_endpoint_iface_mapping` blocks, or
- rerun deployment logic using `deployment_trigger` against an already prepared topology.

If `tunnel_link`, `vm_endpoint_iface_mapping`, and `deployment_trigger` are all omitted, the resource does not perform deployment orchestration and only refreshes topology state.

Each block must contain exactly one `source` block and one `destination` block.

#### `source`

All fields inside `source` are optional at the schema level except `node_group` and `egress_iface`. In common inline deployments, `entity_id`, `entity_alias`, and `entity_type` may all be omitted so the provider can target the inline source raw endpoint automatically.

- **`node_group`** (String)  
  Node group alias for the source side of the logical connection. This is required because split-session resolution is based on node-group placement.

- **`egress_iface`** (String)  
  Source-side V-Series interface that sends traffic toward the next hop.

- **`entity_id`** (String)  
  Optional typed or raw ID for the source entity. This is usually the clearest option when the source is an existing application, map, tunnel, or raw endpoint.

- **`entity_alias`** (String)  
  Optional alias for the source entity. Use this when the entity is easier to identify by alias than by ID.

- **`entity_type`** (String, Optional)  
  Entity kind for the source side. Allowed values are `raw`, `tunnel`, `application`, `trafficMap`, `inclusionMap`, `exclusionMap`, and `map`.

  If you omit both `entity_id` and `entity_alias`, the provider treats the source as the inline raw endpoint and infers `entity_type = "raw"`. For non-inline sources, one of `entity_id` or `entity_alias` is required.

#### `destination`

Inside `destination`, `node_group` and `egress_iface` are always required. `entity_id`, `entity_alias`, and `entity_type` are optional individually, but you must provide at least one of `entity_id` or `entity_alias` so the provider can resolve the destination object.

- **`node_group`** (String)  
  Node group alias for the destination side of the logical connection.

- **`egress_iface`** (String)  
  Destination-side V-Series interface used after the traffic reaches the destination entity.

- **`ingress_iface`** (String)  
  Destination-side ingress interface. This is required for non-inline destinations because the provider needs both entry and exit attachment points to build the mapping and deployable topology.

- **`entity_id`** (String)  
  Optional typed or raw ID for the destination entity.

- **`entity_alias`** (String)  
  Optional alias for the destination entity.

- **`entity_type`** (String, Optional)  
  Entity kind for the destination side. Allowed values are `raw`, `tunnel`, `application`, `trafficMap`, `inclusionMap`, `exclusionMap`, and `map`.

  At least one of `entity_id` or `entity_alias` must be supplied for every destination.

### `vm_endpoint_iface_mapping` (Optional)

This block lets you provide endpoint/interface mappings for the Monitoring Sessions created by split.

You do not need to set this block for standard inline workflows. It is an optional advanced override when you want to provide explicit mapping details instead of relying on provider-derived mappings from `tunnel_link`.

- **`monitoring_session_id`** (String)  
  Typed ID of the split child Monitoring Session that should receive this mapping group. This is not the parent Unified Monitoring Session ID.

- **`node_group_ids`** (List of String)  
  Node group IDs selected for this mapping group. These should correspond to the split-session topology returned by Fabric Manager.

- **`vseries_node_ids`** (List of String)  
  Optional V-Series node IDs that the mapping group applies to. Supply these when you need to pin the mapping to specific nodes instead of letting the resolved topology drive the association.

- **`monitoring_session_endpoint_iface_mapping`** (Block List)  
  One or more endpoint/interface pairs for the selected split Monitoring Session.

### `vm_endpoint_iface_mapping.monitoring_session_endpoint_iface_mapping`

- **`iface`** (String)  
  Interface name on the V-Series node, such as `ens6` or `ens7`.

- **`endpoint_id`** (String)  
  Typed raw endpoint ID to attach to the interface. In most cases this comes from `gigamon_raw_endpoint.<name>.id`.

- **`remote_ip`** (String)  
  Optional remote IP associated with the mapping. Use this when the split-session endpoint selection depends on remote IP-specific resolution.

## Attributes Reference

In addition to the arguments above, `gigamon_inline_vseries_deployment` exports:

- **`id`** (String)  
  Computed typed ID for the deployment resource itself.

- **`deployment_status`** (String)  
  Deployment status reported by Fabric Manager for the Unified Monitoring Session after the provider refreshes state.

- **`cloud_platform`** (String)  
  Platform derived from the Unified Monitoring Session, such as the cloud type associated with the deployment.

- **`resolved_topology`** (String)  
  Best-effort JSON snapshot of the Unified Monitoring Session returned by Fabric Manager after orchestration. This is useful for troubleshooting split output, derived mappings, and deployment state.

## Behavior Notes

- If `tunnel_link`, `vm_endpoint_iface_mapping`, and `deployment_trigger` are all omitted, the resource behaves as a topology/state reader for the target Unified Monitoring Session and refreshes computed values without forcing a deploy.
- If you previously used `tunnel_link` blocks and then remove them from configuration, the provider attempts to undeploy and clean up provider-generated inline entities before refreshing state.
- Import expects the **parent Unified Monitoring Session ID**, not the deployment resource ID.

## Import

Import an existing inline deployment state by using the typed ID of the parent Unified Monitoring Session:

```bash
terraform import gigamon_inline_vseries_deployment.deploy unifiedMonitoringSession::aws::12345678-1234-1234-1234-123456789abc
```

After import, run `terraform plan` to compare the imported topology state with your configured `tunnel_link` and `vm_endpoint_iface_mapping` blocks.
