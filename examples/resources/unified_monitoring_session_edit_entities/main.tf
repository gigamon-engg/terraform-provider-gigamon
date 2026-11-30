terraform {
  required_providers {
    gigamon = {
      source = "local/gigamon/gigamon"
    }
  }
}

provider "gigamon" {
  fm_address  = "54.214.88.110"
  skip_verify = true
  api_token   = "eyJhbGciOiJIUzI1NiJ9.eyJ0b2tlbklkIjoiNTAxNDk0MjEzNDM2ODQ1NCIsInN1YiI6Im11c3RhcVRva2VuIiwiaWF0IjoxNzg5MDE4Nzk2LCJleHAiOjE3OTE2MTA3OTZ9.nkxHm2VoiW3kw2R1UzZHLfv-v107lXaB6_PhA99zMsY"
}

# Reference the existing UMS by alias and keep auto split disabled.
resource "gigamon_unified_monitoring_session" "existing" {
  alias                = "ums-canvas-entities"
  monitoring_domain_id = "monitoringDomain::aws::c05e09b2-1aeb-4a9d-808d-5070dd5825a2"
  connection_id        = "connection::aws::8e5a8985-f3a5-4c87-b2e6-3979d97baab3"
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
      node_group   = "inlineNodeGroup"
      egress_iface = "ens5"
    }

    destination {
      entity_id     = gigamon_app_viz.appviz_edit.id
      node_group    = "oobNodeGroup"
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
