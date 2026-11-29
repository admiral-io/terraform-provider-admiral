package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccEnvironmentDataSource_bySlug(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(`
resource "admiral_project" "test" {
  slug = "test-env-ds-slug"
}

resource "admiral_environment" "test" {
  project_id  = admiral_project.test.id
  slug        = "staging"
  description = "Looked up by slug"
}

data "admiral_environment" "test" {
  project_id = admiral_project.test.id
  slug       = admiral_environment.test.slug
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.admiral_environment.test", "id", "admiral_environment.test", "id"),
					resource.TestCheckResourceAttr("data.admiral_environment.test", "name", "projects/test-env-ds-slug/environments/staging"),
					resource.TestCheckResourceAttr("data.admiral_environment.test", "description", "Looked up by slug"),
				),
			},
		},
	})
}

func TestAccEnvironmentDataSource_byID(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(`
resource "admiral_project" "test" {
  slug = "test-env-ds-id"
}

resource "admiral_environment" "test" {
  project_id = admiral_project.test.id
  slug       = "staging"
}

data "admiral_environment" "test" {
  id = admiral_environment.test.id
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.admiral_environment.test", "id", "admiral_environment.test", "id"),
					resource.TestCheckResourceAttrPair("data.admiral_environment.test", "project_id", "admiral_project.test", "id"),
					resource.TestCheckResourceAttr("data.admiral_environment.test", "slug", "staging"),
				),
			},
		},
	})
}
