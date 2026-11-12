# Example AWS monitoring domain configuration for inline mode.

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


resource "gigamon_aws_monitoring_domain" "inline" {
  name                            = "inlineMD"
  tapping_method                  = "inline"
  use_load_balancer               = true
  user_launched                   = true
  dual_stack_prefer_ipv6          = false

  connections = [
    {
      alias       = "conn_inline"
      region_name = "us-west-2"
      credential_id = "6aab69a05f29620dda380381"
      vpcs = [
        {
          owner_id = "244919184467"
          id       = "vpc-0f3f346103394d560"
          name     = "Mustaq-vpc"
        }
      ]
    }
  ]

}


data "gigamon_monitoring_domain" "inline_md" {
  id = gigamon_aws_monitoring_domain.inline.id
}

output "md_output" {
  value= data.gigamon_monitoring_domain.inline_md.connections[0].id
}


resource "gigamon_aws_node_group_config" "example" {
  monitoring_domain_id = gigamon_aws_monitoring_domain.inline.id
  load_balancer_name   = "mustaq-GWLB-inline-auto-mustaq"
  load_balancer_arn    = "arn:aws:elasticloadbalancing:us-west-2:244919184467:loadbalancer/gwy/mustaq-GWLB-inline-auto-mustaq/f0ceaeda33e2882d"
  connection_id        =  data.gigamon_monitoring_domain.inline_md.connections[0].id

  node_groups = [
    {
      alias                   = "IN-node-1"
      auto_scaling_group_name = "mustaq-inline-ASG-auto-mustaq"
      auto_scaling_group_arn  = "arn:aws:autoscaling:us-west-2:244919184467:autoScalingGroup:f059f38d-b163-4a1c-849b-d62bd8984a29:autoScalingGroupName/mustaq-inline-ASG-auto-mustaq"
      inline                  = true
    },
    {
      alias                   = "OOB-2"
      auto_scaling_group_name = "mustaq-oob-ASG-auto-mustaq"
      auto_scaling_group_arn  = "arn:aws:autoscaling:us-west-2:244919184467:autoScalingGroup:20a153e2-3d18-448c-90f3-f160741b315c:autoScalingGroupName/mustaq-oob-ASG-auto-mustaq"
      inline                  = false
    }
  ]
}