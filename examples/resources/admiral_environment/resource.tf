resource "admiral_project" "example" {
  slug = "my-project"
}

resource "admiral_environment" "production" {
  project_id  = admiral_project.example.id
  slug        = "production"
  description = "Customer-facing environment"

  labels = {
    tier = "critical"
  }
}
