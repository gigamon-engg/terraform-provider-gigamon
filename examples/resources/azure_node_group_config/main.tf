terraform {
  required_providers {
    gigamon = {
      source = "local/gigamon/gigamon"
    }
  }
}

locals {
  fm_ip_address        = "20.245.1.174"
  api_token            = "eyJhbGciOiJIUzI1NiJ9.eyJ0b2tlbklkIjoiNzY2MDk5Mzk0NDMwODM1MyIsInN1YiI6Ik11c3RhcSIsImlhdCI6MTc5MDU5MTQ2MiwiZXhwIjoxNzkzMTgzNDYyfQ.7jjBeUTz5BG9jrmrCbtL4YxIvPl_egHg9lnE_PUsPH4"
  monitoring_domain_id = "monitoringDomain::azure::d4c906f7-0fa7-469f-baed-7b9fd1a61ca5"
  connection_id        = "connection::azure::8bc3acb0-0766-4c42-9274-59f5aaad93ae"
}

provider "gigamon" {
  fm_address  = local.fm_ip_address
  skip_verify = true
  api_token   = local.api_token
}

resource "gigamon_azure_node_group_config" "example" {
  monitoring_domain_id = local.monitoring_domain_id
  load_balancer_name   = "engg_gwlb"
  load_balancer_id     = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Network/loadBalancers/engg_gwlb"
  connection_id        = local.connection_id
  resource_group_name  = "Auto-RG3-d168"
  resource_group_id    = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168"

  node_groups = [
    {
      alias                          = "tier1_ng"
      virtual_machine_scale_set_name = "VSeries-tier1-vmss"
      virtual_machine_scale_set_id   = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Compute/virtualMachineScaleSets/VSeries-tier1-vmss"
      inline                         = true
    },
    {
      alias                          = "tier2_ng"
      virtual_machine_scale_set_name = "VSeries-tier2-vmss"
      virtual_machine_scale_set_id   = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Compute/virtualMachineScaleSets/VSeries-tier2-vmss"
      inline                         = false
    },
    {
      alias                          = "tier3_ng"
      virtual_machine_scale_set_name = "VSeries-tier3-vmss",
      virtual_machine_scale_set_id   = "/subscriptions/6447eb55-9d09-481b-89bc-52e96bb52823/resourceGroups/Auto-RG3-d168/providers/Microsoft.Compute/virtualMachineScaleSets/VSeries-tier3-vmss",
      inline                         = false
    }
  ]
}


