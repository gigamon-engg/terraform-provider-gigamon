---
page_title: "Azure Credential"
subcategory: "Cloud"
description: "Manage Azure credentials in Gigamon FM."
---

<!--
Copyright (c) 2017-2026 Gigamon, Inc. All rights reserved.

Author: Gigamon Terraform Team (gigamon-terraform-team@gigamon.com)

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, version 3 of the License.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>
-->

# gigamon_azure_credential

Manages Azure credentials through `api/v1.3/cloud/azure/credentials`.

The application secret key is write-only. Terraform requires it for create and update operations, but it is not stored in state.

## Example Usage

```hcl
resource "gigamon_azure_credential" "example" {
  name                   = var.azure_credential_name
  azure_environment      = var.azure_environment
  application_client_id  = var.azure_application_client_id
  application_secret_key = var.azure_application_secret_key
  tenant_id              = var.azure_tenant_id
}
```

See the full runnable example in `examples/resources/azure_credentials`.

## Argument Reference

- `name` - (Required) Credential name. Only alphanumeric characters, `-`, and `_` are allowed.
- `azure_environment` - (Required) Must be `Azure` or `AZURE_US_GOVERNMENT`.
- `application_client_id` - (Required) Azure application client ID.
- `application_secret_key` - (Required, write-only) Azure application secret key. This value must be provided for create and update operations.
- `tenant_id` - (Required) Azure tenant ID.

## Attribute Reference

- `id` - Typed ID of the Azure credential.

## Import

This resource supports Terraform import. The import `id` can be either the raw credential ID or the typed ID returned by Terraform.

```hcl
import {
  to = gigamon_azure_credential.example
  id = "azureCredential::azure::6ab0fd414f5e79b1dec81120"
}
```
