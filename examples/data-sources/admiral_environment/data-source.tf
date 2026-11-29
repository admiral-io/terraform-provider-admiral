# Look up an environment by slug within a project
data "admiral_project" "example" {
  slug = "my-project"
}

data "admiral_environment" "production" {
  project_id = data.admiral_project.example.id
  slug       = "production"
}

# Look up an environment by uid
data "admiral_environment" "by_id" {
  id = "env-8w2n5r1tqz4c"
}
