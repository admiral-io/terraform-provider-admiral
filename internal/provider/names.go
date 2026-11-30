package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// State holds a resource's uid and addresses it by uid, so renaming it never
// loses track of it.

var (
	projectUIDPattern     = regexp.MustCompile(`^prj-[0-9a-z]+$`)
	environmentUIDPattern = regexp.MustCompile(`^env-[0-9a-z]+$`)
)

func projectName(projectRef string) string {
	return "projects/" + projectRef
}

func environmentNameByUID(uid string) string {
	return "projects/-/environments/" + uid
}

func environmentName(projectRef, environmentRef string) string {
	return "projects/" + projectRef + "/environments/" + environmentRef
}

// shortName returns the last segment of a resource name.
func shortName(name string) string {
	return name[strings.LastIndex(name, "/")+1:]
}

// projectImportName reads an import id as a project uid, a project name or
// a short name.
func projectImportName(id string) (string, error) {
	switch {
	case strings.HasPrefix(id, "projects/"):
		if strings.Count(id, "/") != 1 {
			return "", fmt.Errorf("%q is not a project name; expected projects/{project}", id)
		}

		return id, nil
	case id == "" || strings.Contains(id, "/"):
		return "", fmt.Errorf("%q is not a project uid or name", id)
	default:
		return projectName(id), nil
	}
}

// environmentImportName reads an import id as an environment uid or an
// environment name. A short name is refused: it is only unique within a
// project.
func environmentImportName(id string) (string, error) {
	if environmentUIDPattern.MatchString(id) {
		return environmentNameByUID(id), nil
	}

	parts := strings.Split(id, "/")
	if len(parts) != 4 || parts[0] != "projects" || parts[2] != "environments" || parts[1] == "" || parts[3] == "" {
		return "", fmt.Errorf("%q is not an environment uid or name; expected env-... or projects/{project}/environments/{environment}", id)
	}

	return id, nil
}

// resourceNameFollowsName keeps the computed `resource_name` from state while
// `name` stays the same, and leaves it unknown when `name` changes, since a
// rename changes the resource name.
type resourceNameFollowsName struct{}

func (resourceNameFollowsName) Description(context.Context) string {
	return "Keeps the resource name from state unless the name changes."
}

func (m resourceNameFollowsName) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (resourceNameFollowsName) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || !req.PlanValue.IsUnknown() {
		return
	}

	var planName, stateName types.String

	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, req.Path.ParentPath().AtName("name"), &planName)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, req.Path.ParentPath().AtName("name"), &stateName)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if planName.Equal(stateName) {
		resp.PlanValue = req.StateValue
	}
}

// uidValidator refuses a value that is not a uid. A short name would work on
// create but read back as the uid, and plan a replacement on every run.
type uidValidator struct {
	pattern *regexp.Regexp
	noun    string
}

func (v uidValidator) Description(context.Context) string {
	return "Must be the " + v.noun + "'s uid."
}

func (v uidValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v uidValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if !v.pattern.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid "+v.noun+" uid",
			fmt.Sprintf("%q is not a %s uid. Pass the %s's `id`, such as admiral_%s.example.id, not its name.", req.ConfigValue.ValueString(), v.noun, v.noun, v.noun),
		)
	}
}

// displayNameValue maps the optional display_name to the API's pointer.
func displayNameValue(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}

	s := v.ValueString()

	return &s
}
