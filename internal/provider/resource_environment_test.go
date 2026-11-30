package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/admiral-io/terraform-provider-admiral/internal/admiraltest"
	environmentv1 "go.admiral.io/sdk/proto/admiral/api/environment/v1"
)

// As for projects: state keys on the environment's uid, so renaming it or
// its project keeps the same environment, and writes carry request_id and
// the last-read etag.

func TestAccEnvironmentResource_basic(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccEnvironmentResourceConfig("test-env-project", "staging", "A test environment")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("admiral_environment.test", "id", environmentUID),
					resource.TestCheckResourceAttrPair("admiral_environment.test", "project_id", "admiral_project.test", "id"),
					resource.TestCheckResourceAttr("admiral_environment.test", "name", "staging"),
					resource.TestCheckResourceAttr("admiral_environment.test", "resource_name", "projects/test-env-project/environments/staging"),
					resource.TestCheckResourceAttr("admiral_environment.test", "description", "A test environment"),
					resource.TestCheckResourceAttrSet("admiral_environment.test", "etag"),
				),
			},
			{
				ResourceName:      "admiral_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "admiral_environment.test",
				ImportState:       true,
				ImportStateId:     "projects/test-env-project/environments/staging",
				ImportStateVerify: true,
			},
			{
				ResourceName:  "admiral_environment.test",
				ImportState:   true,
				ImportStateId: "staging",
				ExpectError:   regexp.MustCompile(`not an environment uid or name`),
			},
		},
	})
}

func TestAccEnvironmentResource_renameKeepsUID(t *testing.T) {
	env := newTestEnv(t)

	var uid string

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccEnvironmentResourceConfig("test-env-project-rename", "staging", "Initial description")),
				Check:  captureID("admiral_environment.test", &uid),
			},
			// Rename and change the description in one apply.
			{
				Config: env.config(testAccEnvironmentResourceConfig("test-env-project-rename", "staging-2", "Updated description")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("admiral_environment.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					idEquals("admiral_environment.test", &uid),
					resource.TestCheckResourceAttr("admiral_environment.test", "name", "staging-2"),
					resource.TestCheckResourceAttr("admiral_environment.test", "resource_name", "projects/test-env-project-rename/environments/staging-2"),
					resource.TestCheckResourceAttr("admiral_environment.test", "description", "Updated description"),
				),
			},
			// Renaming the project keeps the environment and moves its name.
			{
				Config: env.config(testAccEnvironmentResourceConfig("test-env-project-renamed", "staging-2", "Updated description")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("admiral_environment.test", plancheck.ResourceActionNoop),
					},
				},
			},
			{
				Config: env.config(testAccEnvironmentResourceConfig("test-env-project-renamed", "staging-2", "Updated description")),
				Check: resource.ComposeAggregateTestCheckFunc(
					idEquals("admiral_environment.test", &uid),
					resource.TestCheckResourceAttr("admiral_environment.test", "resource_name", "projects/test-env-project-renamed/environments/staging-2"),
				),
			},
		},
	})
}

func TestAccEnvironmentResource_writesCarryRequestIDAndEtag(t *testing.T) {
	env := newTestEnv(t)
	env.requireFake(t)

	var uid string

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccEnvironmentResourceConfig("test-env-project-writes", "staging", "")),
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID("admiral_environment.test", &uid),
					func(*terraform.State) error {
						req := admiraltest.Requests[*environmentv1.CreateEnvironmentRequest](env.fake, "CreateEnvironment")[0]
						if !projectUID.MatchString(req.GetParent()[len("projects/"):]) || req.GetEnvironment().GetName() != "staging" {
							return fmt.Errorf("CreateEnvironment got parent=%q environment.name=%q, want the project uid and staging", req.GetParent(), req.GetEnvironment().GetName())
						}

						if _, err := uuid.Parse(req.GetRequestId()); err != nil {
							return fmt.Errorf("CreateEnvironment request_id %q is not a UUID", req.GetRequestId())
						}

						return nil
					},
				),
			},
			{
				Config: env.config(testAccEnvironmentResourceConfig("test-env-project-writes", "prod", "")),
				Check: func(*terraform.State) error {
					rename := admiraltest.Requests[*environmentv1.RenameEnvironmentRequest](env.fake, "RenameEnvironment")
					if len(rename) != 1 {
						return fmt.Errorf("RenameEnvironment called %d times, want 1", len(rename))
					}

					r := rename[0]
					if r.GetResourceName() != "projects/-/environments/"+uid || r.GetNewName() != "prod" || r.GetEtag() == "" {
						return fmt.Errorf("RenameEnvironment got resource_name=%q new_name=%q etag=%q", r.GetResourceName(), r.GetNewName(), r.GetEtag())
					}

					update := admiraltest.Requests[*environmentv1.UpdateEnvironmentRequest](env.fake, "UpdateEnvironment")
					u := update[len(update)-1]

					if u.GetEnvironment().GetResourceName() != "projects/-/environments/"+uid || u.GetEnvironment().GetEtag() == "" {
						return fmt.Errorf("UpdateEnvironment got resource_name=%q etag=%q", u.GetEnvironment().GetResourceName(), u.GetEnvironment().GetEtag())
					}

					return nil
				},
			},
		},
		CheckDestroy: func(*terraform.State) error {
			calls := admiraltest.Requests[*environmentv1.DeleteEnvironmentRequest](env.fake, "DeleteEnvironment")
			if len(calls) != 1 {
				return fmt.Errorf("DeleteEnvironment called %d times, want 1", len(calls))
			}

			req := calls[0]
			if req.GetResourceName() != "projects/-/environments/"+uid || req.GetEtag() == "" {
				return fmt.Errorf("DeleteEnvironment got resource_name=%q etag=%q", req.GetResourceName(), req.GetEtag())
			}

			return nil
		},
	})
}

func TestAccEnvironmentResource_projectIDMustBeUID(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(`
resource "admiral_environment" "test" {
  project_id = "payments-api"
  name       = "staging"
}
`),
				ExpectError: regexp.MustCompile(`is not a project uid`),
			},
		},
	})
}

func TestAccEnvironmentResource_labels(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccEnvironmentResourceConfigWithLabels("test-env-project-labels", "staging", map[string]string{
					"tier": "critical",
					"team": "platform",
				})),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("admiral_environment.test", "labels.tier", "critical"),
					resource.TestCheckResourceAttr("admiral_environment.test", "labels.team", "platform"),
				),
			},
			{
				Config: env.config(testAccEnvironmentResourceConfigWithLabels("test-env-project-labels", "staging", map[string]string{
					"tier": "standard",
				})),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("admiral_environment.test", "labels.tier", "standard"),
					resource.TestCheckNoResourceAttr("admiral_environment.test", "labels.team"),
				),
			},
			{
				Config: env.config(testAccEnvironmentResourceConfig("test-env-project-labels", "staging", "")),
				Check:  resource.TestCheckNoResourceAttr("admiral_environment.test", "labels.%"),
			},
		},
	})
}

// See TestAccProjectResource_emptyValues.
func TestAccEnvironmentResource_emptyValues(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: env.config(testAccEnvironmentResourceConfigEmptyValues("test-project-env-empty", "staging")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("admiral_environment.test", "description", ""),
					resource.TestCheckResourceAttr("admiral_environment.test", "labels.%", "0"),
				),
			},
			{
				Config: env.config(testAccEnvironmentResourceConfigWithLabels("test-project-env-empty", "staging", map[string]string{"env": "staging"})),
			},
			{
				Config: env.config(testAccEnvironmentResourceConfigEmptyValues("test-project-env-empty", "staging")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("admiral_environment.test", "description", ""),
					resource.TestCheckResourceAttr("admiral_environment.test", "labels.%", "0"),
				),
			},
		},
	})
}

func testAccEnvironmentResourceConfig(project, environment, description string) string {
	desc := ""
	if description != "" {
		desc = fmt.Sprintf("  description = %q\n", description)
	}

	return fmt.Sprintf(`
resource "admiral_project" "test" {
  name = %[1]q
}

resource "admiral_environment" "test" {
  project_id = admiral_project.test.id
  name       = %[2]q
%[3]s}
`, project, environment, desc)
}

func testAccEnvironmentResourceConfigWithLabels(project, environment string, labels map[string]string) string {
	labelEntries := ""
	for k, v := range labels {
		labelEntries += fmt.Sprintf("    %q = %q\n", k, v)
	}

	return fmt.Sprintf(`
resource "admiral_project" "test" {
  name = %[1]q
}

resource "admiral_environment" "test" {
  project_id = admiral_project.test.id
  name       = %[2]q
  labels = {
%[3]s  }
}
`, project, environment, labelEntries)
}

func testAccEnvironmentResourceConfigEmptyValues(project, environment string) string {
	return fmt.Sprintf(`
resource "admiral_project" "test" {
  name = %[1]q
}

resource "admiral_environment" "test" {
  project_id  = admiral_project.test.id
  name        = %[2]q
  description = ""
  labels      = {}
}
`, project, environment)
}
