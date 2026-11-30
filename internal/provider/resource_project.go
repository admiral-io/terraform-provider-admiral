package provider

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"go.admiral.io/sdk/client"
	projectv1 "go.admiral.io/sdk/proto/admiral/api/project/v1"
)

var (
	_ resource.Resource                = &projectResource{}
	_ resource.ResourceWithConfigure   = &projectResource{}
	_ resource.ResourceWithImportState = &projectResource{}
)

type projectResource struct {
	client client.AdmiralClient
}

type projectResourceModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	ResourceName types.String `tfsdk:"resource_name"`
	DisplayName  types.String `tfsdk:"display_name"`
	Description  types.String `tfsdk:"description"`
	Labels       types.Map    `tfsdk:"labels"`
	Etag         types.String `tfsdk:"etag"`
}

func NewProjectResource() resource.Resource {
	return &projectResource{}
}

func (r *projectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (r *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an Admiral project. A project is the unit a team owns, and it holds the environments its components are deployed to.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The project's uid, such as `prj-01jd8x4q2m7a`. It never changes, including when the project is renamed.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The project's name, such as `payments-api`, the last segment of its resource name. Lowercase letters, digits and hyphens, starting with a letter and ending with a letter or digit, 1-63 characters. Changing it renames the project in place.",
			},
			"resource_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The project's resource name, `projects/{name}`, such as `projects/payments-api`.",
				PlanModifiers: []planmodifier.String{
					resourceNameFollowsName{},
				},
			},
			"display_name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "A label for people, such as `Payments API`. Clients show the name when it is unset.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "A description of the project.",
			},
			"labels": schema.MapAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Key-value labels for the project.",
			},
			"etag": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Changes whenever the project does. The provider sends it back on update, rename and delete.",
			},
		},
	}
}

func (r *projectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T.", req.ProviderData),
		)

		return
	}

	r.client = c
}

func (r *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	labels := expandLabels(ctx, plan.Labels, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.Project().CreateProject(ctx, &projectv1.CreateProjectRequest{
		Project: &projectv1.Project{
			Name:        plan.Name.ValueString(),
			DisplayName: displayNameValue(plan.DisplayName),
			Description: plan.Description.ValueString(),
			Labels:      labels,
		},
		RequestId: uuid.NewString(),
	})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Project",
			"Could not create project: "+err.Error(),
		)

		return
	}

	mapProjectToState(ctx, result.GetProject(), &plan, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *projectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.Project().GetProject(ctx, &projectv1.GetProjectRequest{
		ResourceName: projectResourceName(state.ID.ValueString()),
	})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError(
			"Error Reading Project",
			"Could not read project "+state.ID.ValueString()+": "+err.Error(),
		)

		return
	}

	mapProjectToState(ctx, result.GetProject(), &state, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *projectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state projectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	resourceName := projectResourceName(state.ID.ValueString())
	etag := state.Etag.ValueString()

	// A name change renames in place, so the uid and the project's
	// environments survive it.
	if !plan.Name.Equal(state.Name) {
		renamed, err := r.client.Project().RenameProject(ctx, &projectv1.RenameProjectRequest{
			ResourceName: resourceName,
			NewName:      plan.Name.ValueString(),
			Etag:         etag,
		})
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Renaming Project",
				"Could not rename project "+state.Name.ValueString()+" to "+plan.Name.ValueString()+": "+err.Error(),
			)

			return
		}

		etag = renamed.GetProject().GetEtag()
	}

	labels := expandLabels(ctx, plan.Labels, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// The plan is the whole desired state, so every mutable field goes in
	// the mask: a field removed from the configuration is cleared on the
	// server rather than left as it was.
	result, err := r.client.Project().UpdateProject(ctx, &projectv1.UpdateProjectRequest{
		Project: &projectv1.Project{
			ResourceName: resourceName,
			DisplayName:  displayNameValue(plan.DisplayName),
			Description:  plan.Description.ValueString(),
			Labels:       labels,
			Etag:         etag,
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name", "description", "labels"}},
	})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Project",
			"Could not update project: "+err.Error(),
		)

		return
	}

	mapProjectToState(ctx, result.GetProject(), &plan, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *projectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.Project().DeleteProject(ctx, &projectv1.DeleteProjectRequest{
		ResourceName: projectResourceName(state.ID.ValueString()),
		Etag:         state.Etag.ValueString(),
	})
	if err != nil && status.Code(err) != codes.NotFound {
		resp.Diagnostics.AddError(
			"Error Deleting Project",
			"Could not delete project: "+err.Error(),
		)

		return
	}
}

// ImportState takes a uid, a resource name or a name, and stores the uid.
func (r *projectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	name, err := projectImportName(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}

	result, err := r.client.Project().GetProject(ctx, &projectv1.GetProjectRequest{ResourceName: name})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Importing Project",
			"Could not read project "+name+": "+err.Error(),
		)

		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), result.GetProject().GetUid())...)
}

func mapProjectToState(ctx context.Context, project *projectv1.Project, model *projectResourceModel, diags *diag.Diagnostics) {
	model.ID = types.StringValue(project.GetUid())
	model.ResourceName = types.StringValue(project.GetResourceName())
	model.Name = types.StringValue(project.GetName())
	model.Etag = types.StringValue(project.GetEtag())

	model.DisplayName = flattenString(project.GetDisplayName(), model.DisplayName)
	model.Description = flattenString(project.GetDescription(), model.Description)
	model.Labels = flattenLabels(ctx, project.GetLabels(), model.Labels, diags)
}
