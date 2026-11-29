package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccProjectDataSource_bySlug(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(`
resource "admiral_project" "test" {
  slug         = "test-ds-slug"
  display_name = "Looked Up"
}

data "admiral_project" "test" {
  slug = admiral_project.test.slug
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.admiral_project.test", "id", "admiral_project.test", "id"),
					resource.TestCheckResourceAttr("data.admiral_project.test", "name", "projects/test-ds-slug"),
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
  slug = "test-ds-id"
}

data "admiral_project" "test" {
  id = admiral_project.test.id
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.admiral_project.test", "id", "admiral_project.test", "id"),
					resource.TestCheckResourceAttr("data.admiral_project.test", "slug", "test-ds-id"),
					resource.TestCheckResourceAttr("data.admiral_project.test", "name", "projects/test-ds-id"),
				),
			},
		},
	})
}
