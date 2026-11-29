resource "admiral_project" "example" {
  slug         = "my-project"
  display_name = "My Project"
  description  = "An example project managed by Terraform"

  labels = {
    team = "platform"
    tier = "critical"
  }
}
