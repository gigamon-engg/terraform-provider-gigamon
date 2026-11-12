terraform {
  required_providers {
    gigamon = {
      source = "local/gigamon/gigamon"
    }
  }
}


locals {

  fm_ip_address = "44.255.189.168"
  api_token     = "eyJhbGciOiJIUzI1NiJ9.eyJ0b2tlbklkIjoiNzA1MDY0NTYyMzUzMDQxMiIsInN1YiI6Ik11c3RhcSIsImlhdCI6MTc4OTYyNTYyMiwiZXhwIjoxNzkyMjE3NjIyfQ.WaRxT46H_MCezNwP5fzhCpN6bbRZYbaDgW_fZY-B1oA"

}


provider "gigamon" {
  fm_address  = local.fm_ip_address
  skip_verify = true
  api_token   = local.api_token
}


data "gigamon_monitoring_domain" "inline_md" {
  id = "monitoringDomain::aws::09567408-caeb-4544-8703-b68a36d95b22"
}


# Reference the existing UMS by alias and keep auto split disabled.
resource "gigamon_unified_monitoring_session" "existing" {
  alias                = "ums-canvas-entities"
  monitoring_domain_id = data.gigamon_monitoring_domain.inline_md.id
  connection_id        = data.gigamon_monitoring_domain.inline_md.connections[0].id
  description          = "Unified monitoring session edits staged via updateEntities MANUAL before deploy"
  inline               = true
}

resource "gigamon_app_viz" "appviz_edit" {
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

// resource "gigamon_app_masking" "masking" {
//   alias                 = "masking-main"
//   monitoring_session_id = gigamon_unified_monitoring_session.existing.id

//   protocol = "tcp"
//   offset   = 64
//   length   = 8
//   pattern  = "0xFF"
// }


# Final-step orchestrator: the provider creates the tunnel pair, links, and
# interface mappings from the tunnel_link metadata, then deploys.
resource "gigamon_inline_vseries_deployment" "existing" {
  monitoring_session_id  = gigamon_unified_monitoring_session.existing.id

  tunnel_link {
    source {
      node_group   = "IN-node-1"
      egress_iface = "ens5"
    }

    destination {
      entity_id     = gigamon_app_viz.appviz_edit.id
      node_group    = "OOB-2"
      ingress_iface = "ens6"
      egress_iface  = "ens7"
    }
  }

  // tunnel_link {
  //   source {
  //     entity_id     = gigamon_app_viz.appviz_edit.id
  //     node_group    = "oobNodeGroup"
  //     egress_iface  = "ens7"
  //   }

  //   destination {
  //     entity_id     = gigamon_app_masking.masking.id
  //     node_group    = "maskingNodeGroup"
  //     ingress_iface = "ens8"
  //     egress_iface  = "ens9"
  //   }
  // }

  depends_on = [
    gigamon_unified_monitoring_session.existing,
    gigamon_app_viz.appviz_edit
    // gigamon_app_masking.masking
  ]
}
