# Look up a project by slug
data "admiral_project" "example" {
  slug = "my-project"
}

# Look up a project by uid
data "admiral_project" "by_id" {
  id = "prj-3k9x2m7qpl0a"
}
