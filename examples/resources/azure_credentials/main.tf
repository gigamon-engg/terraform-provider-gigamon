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


resource "gigamon_azure_credential" "example" {
  name                   = "CRED12"
  azure_environment      = "Azure"
  application_client_id  = "ae6f3942-a30d-48f7-9309-f99f6c6b8bc9"
  application_secret_key = "Ldz8Q~geufrrLF1puUp~vzVVgfswGxIdZmzlwb1d"
  tenant_id              = "ad46cbb4-441b-4e7d-a40e-c08ff7dedaf0"
}

output "azure_credential_id" {
  value = gigamon_azure_credential.example.id
}