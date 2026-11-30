---
page_title: "Getting started"
subcategory: ""
description: |-
  Configure the provider, create a project with its environments, and bring existing ones under management.
---

# Getting started

This guide configures the provider, creates a project with three
environments, and shows how to bring a project created elsewhere under
Terraform.

## Configure the provider

Create an API key in the Admiral console or with the
[Admiral CLI](https://github.com/admiral-io/admiral-cli), and export it:

```shell
export ADMIRAL_API_KEY="admp_..."
```

Then declare the provider:

```terraform
terraform {
  required_providers {
    admiral = {
      source  = "admiral-io/admiral"
      version = "~> 0.2"
    }
  }
}

provider "admiral" {}
```

## Create a project and its environments

A project is what a team owns in Admiral. Its environments are where
its components are deployed. Create the environments from one list so adding
one is a one-line change:

```terraform
resource "admiral_project" "billing" {
  name        = "billing-api"
  description = "Handles billing"

  labels = {
    team = "payments"
  }
}

resource "admiral_environment" "billing" {
  for_each = toset(["dev", "staging", "production"])

  name       = each.key
  project_id = admiral_project.billing.id
}
```

Run `terraform plan` to review the changes, then `terraform apply`.

The `name` is the last segment of the resource name, `resource_name`, as in
`projects/billing-api/environments/dev`. Changing it renames the resource in
place; its `id`, the uid, stays the same.

## Read what another team manages

Use the data sources to refer to a project or environment without
managing it:

```terraform
data "admiral_project" "platform" {
  name = "platform"
}

data "admiral_environment" "platform_production" {
  name       = "production"
  project_id = data.admiral_project.platform.id
}
```

## Manage an existing project

A project created in the console or with the CLI can be brought under
Terraform with an `import` block (Terraform 1.5 and later). The `id` may be
the project's uid, its resource name or its name:

```terraform
import {
  to = admiral_project.billing
  id = "projects/billing-api"
}
```

Terraform stores the uid, so the project keeps its state when it is
renamed.

`terraform plan` shows the import and any difference between the
configuration and the project as it exists.

## Next steps

- The [Admiral documentation](https://admiral.io/docs?utm_source=terraform-registry&utm_medium=referral&utm_campaign=terraform-provider-admiral)
  explains projects, environments and components.
- Report a bug in the provider in its
  [issue tracker](https://github.com/admiral-io/terraform-provider-admiral/issues/new/choose).
