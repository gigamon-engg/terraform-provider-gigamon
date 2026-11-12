terraform {
  required_providers {
    gigamon = {
      source = "local/gigamon/gigamon"
    }
  }
}

locals {

  fm_ip_address = "10.114.50.15"
  api_token     = "eyJhbGciOiJIUzI1NiJ9.eyJ0b2tlbklkIjoiNDA4OTk2NDUwNTEzMzc3OCIsInN1YiI6Ik11c3RhcSIsImlhdCI6MTc4OTk5NzY2MywiZXhwIjoxNzkyNTg5NjYzfQ.rMJ-NaP188kTgTxAinDNDGO8P5gsrRtCLW3w8cRO774"

}


provider "gigamon" {
  fm_address  = local.fm_ip_address
  skip_verify = true
  api_token   = local.api_token
}

resource "gigamon_azure_monitoring_domain" "inline" {
  name                   = "md_inlie_2"
  tapping_method         = "inline"
  use_load_balancer      = true
  user_launched          = true
  dual_stack_prefer_ipv6 = false

  connections = [
    {
      alias                = "c1"
      region_name          = "westus2"
      credential_id        = "6ab134694f5e79b1dec81129"
      subscription_id      = "6447eb55-9d09-481b-89bc-52e96bb52823"
      resource_group_names = ["Shared-Marketplance-images"]
    }
  ]
}

output "azure_monitoring_domain_id" {
  value = gigamon_azure_monitoring_domain.inline.id
}

output "azure_connection_ids" {
  value = [for conn in gigamon_azure_monitoring_domain.inline.connections : conn.id]
}