terraform {
  required_providers {
    gigamon = {
      source = "local/gigamon/gigamon"
    }
  }
}

locals {
  fm_ip_address        = "54.244.58.192"
  api_token            = "eyJhbGciOiJIUzI1NiJ9.eyJ0b2tlbklkIjoiNzg2MDU2ODcxNzY4OTk5MyIsInN1YiI6Im11c3RhcVRva2VuIiwiaWF0IjoxNzg5NTMzNzQ2LCJleHAiOjE3OTIxMjU3NDV9.4Q5DPDJaTSj-hkATjCGsKrhAXNcJ5uVQSmRaTJZa6Ek"
  monitoring_domain_id = "monitoringDomain::aws::e78632d1-cfa3-474e-b21c-d9297900a6b2"
  connection_id        = "connection::aws::93012196-a4e0-4578-9e9d-d0aefbb3ff04"
}

provider "gigamon" {
  fm_address  = local.fm_ip_address
  skip_verify = true
  api_token   = local.api_token
}

resource "gigamon_aws_node_group_config" "example" {
  monitoring_domain_id = local.monitoring_domain_id
  load_balancer_name   = "mustaq-GWLB-inline-auto-mustaq"
  load_balancer_arn    = "arn:aws:elasticloadbalancing:us-west-2:244919184467:loadbalancer/gwy/mustaq-GWLB-inline-auto-mustaq/f0ceaeda33e2882d"
  connection_id        = local.connection_id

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

