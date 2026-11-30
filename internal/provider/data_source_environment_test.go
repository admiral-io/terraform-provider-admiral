package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccEnvironmentDataSource_byName(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(`
resource "admiral_project" "test" {
  name = "test-env-ds-name"
}

resource "admiral_environment" "test" {
  project_id  = admiral_project.test.id
  name        = "staging"
  description = "Looked up by name"
}

data "admiral_environment" "test" {
  project_id = admiral_project.test.id
  name       = admiral_environment.test.name
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.admiral_environment.test", "id", "admiral_environment.test", "id"),
					resource.TestCheckResourceAttr("data.admiral_environment.test", "resource_name", "projects/test-env-ds-name/environments/staging"),
					resource.TestCheckResourceAttr("data.admiral_environment.test", "description", "Looked up by name"),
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
  name = "test-env-ds-id"
}

resource "admiral_environment" "test" {
  project_id = admiral_project.test.id
  name       = "staging"
}

data "admiral_environment" "test" {
  id = admiral_environment.test.id
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.admiral_environment.test", "id", "admiral_environment.test", "id"),
					resource.TestCheckResourceAttrPair("data.admiral_environment.test", "project_id", "admiral_project.test", "id"),
					resource.TestCheckResourceAttr("data.admiral_environment.test", "name", "staging"),
				),
			},
		},
	})
}
