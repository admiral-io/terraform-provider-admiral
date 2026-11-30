package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccProjectDataSource_byName(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(`
resource "admiral_project" "test" {
  name         = "test-ds-name"
  display_name = "Looked Up"
}

data "admiral_project" "test" {
  name = admiral_project.test.name
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.admiral_project.test", "id", "admiral_project.test", "id"),
					resource.TestCheckResourceAttr("data.admiral_project.test", "resource_name", "projects/test-ds-name"),
					resource.TestCheckResourceAttr("data.admiral_project.test", "display_name", "Looked Up"),
				),
			},
		},
	})
}

func TestAccProjectDataSource_byID(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(`
resource "admiral_project" "test" {
  name = "test-ds-id"
}

data "admiral_project" "test" {
  id = admiral_project.test.id
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.admiral_project.test", "id", "admiral_project.test", "id"),
					resource.TestCheckResourceAttr("data.admiral_project.test", "name", "test-ds-id"),
					resource.TestCheckResourceAttr("data.admiral_project.test", "resource_name", "projects/test-ds-id"),
				),
			},
		},
	})
}
