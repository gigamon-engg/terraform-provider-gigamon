terraform {
  required_providers {
    gigamon = {
      source = "local/gigamon/gigamon"
    }
  }
}

locals {
  fm_ip_address        = "32.184.135.79"
  api_token            = "eyJhbGciOiJIUzI1NiJ9.eyJ0b2tlbklkIjoiOTI2NTQxOTk5MDY4MjMyOCIsInN1YiI6InIiLCJpYXQiOjE3OTI2NDg0NDYsImV4cCI6MTc5NTI0MDQ0Nn0.89nsKJPF-4vTDM4VpxfI5UJ4Xdk-SnLrOnJw28rCwJs"
  monitoring_domain_id = "monitoringDomain::anyCloud::35fd1dc0-a7aa-4f2b-873b-ee4f31c73537"
}

provider "gigamon" {
  fm_address  = local.fm_ip_address
  skip_verify = true
  api_token   = local.api_token
}

resource "gigamon_uctv_advanced_settings" "example" {
  monitoring_domain_id = local.monitoring_domain_id

  secure_tunnel_ring_buffer_memory_mb = 64
  precryption_ring_buffer_memory_mb   = 64
  precryption_buffer_flush_timeout    = 251
  precryption_path_mtu                = 9000
}
