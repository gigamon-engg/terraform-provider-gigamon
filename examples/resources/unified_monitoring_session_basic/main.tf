# Minimal unified monitoring session example for inline V-Series workflows.
# This example assumes the referenced monitoring domain and connection already exist.

terraform {
  required_providers {
    gigamon = {
      source = "local/gigamon/gigamon"
    }
  }
}

provider "gigamon" {
  fm_address  = "35.89.205.44"
  skip_verify = true
  api_token   = "eyJhbGciOiJIUzI1NiJ9.eyJ0b2tlbklkIjoiNTYwNDM4NTk5MTI1MDQyOCIsInN1YiI6IlJlZ3Jlc3Npb24iLCJpYXQiOjE3ODM0OTE2MzcsImV4cCI6MTc4NjA4MzYzN30.T3DMYCknt6kBh10YDPROlJwoUObz6LMGXLBhSiNJipM"
}

locals {
  monitoring_domain_id = "monitoringDomain::aws::be658940-9e43-49a4-911b-1029ea0debca"
  connection_id        = "connection::aws::5417112f-7b5d-49a6-8ecf-71a47d15401d"
}

resource "gigamon_unified_monitoring_session" "minimal" {
  alias                = "ums-inline-basic"
  monitoring_domain_id = local.monitoring_domain_id
  connection_id        = local.connection_id
  description          = "Unified monitoring session for inline V-Series"
  auto_split           = true
}
