# Look up an environment by name within a project
data "admiral_project" "example" {
  name = "my-project"
}

data "admiral_environment" "production" {
  project_id = data.admiral_project.example.id
  name       = "production"
}

# Look up an environment by uid
data "admiral_environment" "by_id" {
  id = "env-8w2n5r1tqz4c"
}
