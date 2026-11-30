package provider

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/admiral-io/terraform-provider-admiral/internal/admiraltest"
	projectv1 "go.admiral.io/sdk/proto/admiral/api/project/v1"
)

// What is worth proving here is that state keys on the uid: a name change
// renames in place and keeps the uid, import takes any form that addresses
// the project, and every write carries what the API asks for (a request_id
// on create, the last-read etag on update and delete).

func TestAccProjectResource_basic(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccProjectResourceConfig("test-project", "A test project")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("admiral_project.test", "id", projectUID),
					resource.TestCheckResourceAttr("admiral_project.test", "name", "test-project"),
					resource.TestCheckResourceAttr("admiral_project.test", "resource_name", "projects/test-project"),
					resource.TestCheckResourceAttr("admiral_project.test", "description", "A test project"),
					resource.TestCheckResourceAttrSet("admiral_project.test", "etag"),
				),
			},
			{
				ResourceName:      "admiral_project.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "admiral_project.test",
				ImportState:       true,
				ImportStateId:     "projects/test-project",
				ImportStateVerify: true,
			},
			{
				ResourceName:      "admiral_project.test",
				ImportState:       true,
				ImportStateId:     "test-project",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccProjectResource_displayName(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(`
resource "admiral_project" "test" {
  name         = "test-project-display"
  display_name = "Test Project"
}
`),
				Check: resource.TestCheckResourceAttr("admiral_project.test", "display_name", "Test Project"),
			},
			{
				Config: env.config(testAccProjectResourceConfig("test-project-display", "")),
				Check:  resource.TestCheckNoResourceAttr("admiral_project.test", "display_name"),
			},
		},
	})
}

func TestAccProjectResource_renameKeepsUID(t *testing.T) {
	env := newTestEnv(t)

	var uid string

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccProjectResourceConfig("test-project-rename", "Renamed later")),
				Check:  captureID("admiral_project.test", &uid),
			},
			{
				Config: env.config(testAccProjectResourceConfig("test-project-renamed", "Renamed later")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("admiral_project.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					idEquals("admiral_project.test", &uid),
					resource.TestCheckResourceAttr("admiral_project.test", "name", "test-project-renamed"),
					resource.TestCheckResourceAttr("admiral_project.test", "resource_name", "projects/test-project-renamed"),
				),
			},
		},
	})
}

func TestAccProjectResource_renameCallsRename(t *testing.T) {
	env := newTestEnv(t)
	env.requireFake(t)

	var uid string

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccProjectResourceConfig("before", "")),
				Check:  captureID("admiral_project.test", &uid),
			},
			{
				Config: env.config(testAccProjectResourceConfig("after", "")),
				Check: func(*terraform.State) error {
					calls := admiraltest.Requests[*projectv1.RenameProjectRequest](env.fake, "RenameProject")
					if len(calls) != 1 {
						return fmt.Errorf("RenameProject called %d times, want 1", len(calls))
					}

					req := calls[0]
					if req.GetResourceName() != "projects/"+uid || req.GetNewName() != "after" || req.GetEtag() == "" {
						return fmt.Errorf("RenameProject got resource_name=%q new_name=%q etag=%q, want projects/%s, after and an etag", req.GetResourceName(), req.GetNewName(), req.GetEtag(), uid)
					}

					return nil
				},
			},
		},
	})
}

func TestAccProjectResource_createSendsRequestID(t *testing.T) {
	env := newTestEnv(t)
	env.requireFake(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccProjectResourceConfig("test-project-request-id", "")),
				Check: func(*terraform.State) error {
					calls := admiraltest.Requests[*projectv1.CreateProjectRequest](env.fake, "CreateProject")
					if len(calls) != 1 {
						return fmt.Errorf("CreateProject called %d times, want 1", len(calls))
					}

					req := calls[0]
					if req.GetProject().GetName() != "test-project-request-id" {
						return fmt.Errorf("CreateProject project.name = %q", req.GetProject().GetName())
					}

					if _, err := uuid.Parse(req.GetRequestId()); err != nil {
						return fmt.Errorf("CreateProject request_id %q is not a UUID: %w", req.GetRequestId(), err)
					}

					return nil
				},
			},
		},
	})
}

// The etag sent is the one the refresh read, so a change made elsewhere
// between applies does not leave the provider sending a stale one.
func TestAccProjectResource_sendsLastReadEtag(t *testing.T) {
	env := newTestEnv(t)
	env.requireFake(t)

	var uid, outOfBand string

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccProjectResourceConfig("test-project-etag", "First")),
				Check:  captureID("admiral_project.test", &uid),
			},
			{
				PreConfig: func() {
					env.fake.UpdateProjectOutOfBand(uid, func(p *projectv1.Project) {
						p.Labels = map[string]string{"set": "elsewhere"}
					})
					outOfBand = env.fake.Project(uid).GetEtag()
				},
				Config: env.config(testAccProjectResourceConfig("test-project-etag", "Second")),
				Check: func(*terraform.State) error {
					calls := admiraltest.Requests[*projectv1.UpdateProjectRequest](env.fake, "UpdateProject")
					if len(calls) == 0 {
						return errors.New("UpdateProject was not called")
					}

					req := calls[len(calls)-1]
					if req.GetProject().GetResourceName() != "projects/"+uid {
						return fmt.Errorf("UpdateProject resource_name = %q, want projects/%s", req.GetProject().GetResourceName(), uid)
					}

					if req.GetProject().GetEtag() != outOfBand {
						return fmt.Errorf("UpdateProject etag = %q, want the refreshed %q", req.GetProject().GetEtag(), outOfBand)
					}

					return nil
				},
			},
		},
		CheckDestroy: func(*terraform.State) error {
			calls := admiraltest.Requests[*projectv1.DeleteProjectRequest](env.fake, "DeleteProject")
			if len(calls) != 1 {
				return fmt.Errorf("DeleteProject called %d times, want 1", len(calls))
			}

			req := calls[0]
			if req.GetResourceName() != "projects/"+uid || req.GetEtag() == "" {
				return fmt.Errorf("DeleteProject got resource_name=%q etag=%q, want projects/%s and an etag", req.GetResourceName(), req.GetEtag(), uid)
			}

			return nil
		},
	})
}

func TestAccProjectResource_update(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccProjectResourceConfig("test-project-update", "Initial description")),
				Check:  resource.TestCheckResourceAttr("admiral_project.test", "description", "Initial description"),
			},
			{
				Config: env.config(testAccProjectResourceConfig("test-project-update", "Updated description")),
				Check:  resource.TestCheckResourceAttr("admiral_project.test", "description", "Updated description"),
			},
			{
				Config: env.config(testAccProjectResourceConfig("test-project-update", "")),
				Check:  resource.TestCheckNoResourceAttr("admiral_project.test", "description"),
			},
		},
	})
}

func TestAccProjectResource_labels(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccProjectResourceConfigWithLabels("test-project-labels", map[string]string{
					"env":  "staging",
					"team": "platform",
				})),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("admiral_project.test", "labels.env", "staging"),
					resource.TestCheckResourceAttr("admiral_project.test", "labels.team", "platform"),
				),
			},
			{
				Config: env.config(testAccProjectResourceConfigWithLabels("test-project-labels", map[string]string{
					"env": "production",
				})),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("admiral_project.test", "labels.env", "production"),
					resource.TestCheckNoResourceAttr("admiral_project.test", "labels.team"),
				),
			},
			{
				Config: env.config(testAccProjectResourceConfig("test-project-labels", "")),
				Check:  resource.TestCheckNoResourceAttr("admiral_project.test", "labels.%"),
			},
		},
	})
}

// An explicit `labels = {}` or `description = ""` must round-trip as-is:
// the framework rejects an apply whose result differs from the plan, and
// the API returns both as empty.
func TestAccProjectResource_emptyValues(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccProjectResourceConfigEmptyValues("test-project-empty")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("admiral_project.test", "description", ""),
					resource.TestCheckResourceAttr("admiral_project.test", "labels.%", "0"),
				),
			},
			{
				Config: env.config(testAccProjectResourceConfigWithLabels("test-project-empty", map[string]string{"env": "staging"})),
			},
			{
				Config: env.config(testAccProjectResourceConfigEmptyValues("test-project-empty")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("admiral_project.test", "description", ""),
					resource.TestCheckResourceAttr("admiral_project.test", "labels.%", "0"),
				),
			},
		},
	})
}

func testAccProjectResourceConfig(name, description string) string {
	if description != "" {
		return fmt.Sprintf(`
resource "admiral_project" "test" {
  name        = %[1]q
  description = %[2]q
}
`, name, description)
	}

	return fmt.Sprintf(`
resource "admiral_project" "test" {
  name = %[1]q
}
`, name)
}

func testAccProjectResourceConfigWithLabels(name string, labels map[string]string) string {
	labelEntries := ""
	for k, v := range labels {
		labelEntries += fmt.Sprintf("    %q = %q\n", k, v)
	}

	return fmt.Sprintf(`
resource "admiral_project" "test" {
  name = %[1]q
  labels = {
%[2]s  }
}
`, name, labelEntries)
}

func testAccProjectResourceConfigEmptyValues(name string) string {
	return fmt.Sprintf(`
resource "admiral_project" "test" {
  name        = %[1]q
  description = ""
  labels      = {}
}
`, name)
}
