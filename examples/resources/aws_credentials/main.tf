terraform {
  required_providers {
    gigamon = {
       source = "local/gigamon/gigamon"
    }
  }
}


locals {
  monitoring_session_id = "monitoringSession::<platform>::6f11601d-c168-4e73-8ec5-5f8a9b533ab0"
  fm_ip_address         = "10.114.50.15"
  api_token             = "eyJhbGciOiJIUzI1NiJ9.eyJ0b2tlbklkIjoiOTEzNTc0NzI4NDgwNDc4NyIsInN1YiI6Imdtb2hhbiIsImlhdCI6MTc4NzM4OTE3MiwiZXhwIjoxNzg5OTgxMTcyfQ.r213PfYcCxvJwDU9TnlXJLNPMNx3mmiwd68heceQyMM"
  monitoring_domain_id  = "monitoringDomain::anyCloud::528c50b7-d22d-490a-89c6-45132bbfe747"
  connection_id         = "connection::anyCloud::12f21dba-36c6-427e-814c-c7a22348a392"
}

provider "gigamon" {
  fm_address  = local.fm_ip_address
  skip_verify = true
  api_token   = local.api_token
}

resource "gigamon_aws_credential" "example" {
  name       = "mustaq-aws"
  access_key = "AKIATSBSSFRJ5XJOI6W6"
  secret_key = "p8jHzvUm/4IljCwwPNmlP/jcF3U5UBA3Nuq0EtDP"
}

data "gigamon_aws_credential" "by_id" {
  id = gigamon_aws_credential.example.id
}

data "gigamon_aws_credentials" "all" {}

output "aws_credential_id" {
  value = gigamon_aws_credential.example.id
}

output "aws_credential_state" {
  value = data.gigamon_aws_credential.by_id.credential_state
}

output "all_aws_credential_names" {
  value = [for c in data.gigamon_aws_credentials.all.aws_credentials : c.name]
}


data "gigamon_aws_vpc_details" "west2" {
  region_name   = "us-west-2"
  credential_id = "6a9fa1b74f5e79b1dec810ce"
}

output "vpcs" {
  value = data.gigamon_aws_vpc_details.west2.vpcs
}
