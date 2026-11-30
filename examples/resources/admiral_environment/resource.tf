resource "admiral_project" "example" {
  name = "my-project"
}

resource "admiral_environment" "production" {
  name        = "production"
  description = "Customer-facing environment"
  project_id  = admiral_project.example.id

  labels = {
    tier = "critical"
  }
}
