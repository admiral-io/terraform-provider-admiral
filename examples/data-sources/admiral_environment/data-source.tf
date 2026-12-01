# Look up an environment by name within a project
data "admiral_project" "example" {
  name = "my-project"
}

data "admiral_environment" "production" {
  name       = "production"
  project_id = data.admiral_project.example.id
}

# Look up an environment by ID
data "admiral_environment" "by_id" {
  id = "env-8w2n5r1tqz4c"
}
