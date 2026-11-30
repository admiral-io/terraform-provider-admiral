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
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"go.admiral.io/sdk/client"
	environmentv1 "go.admiral.io/sdk/proto/admiral/api/environment/v1"
)

var (
	_ resource.Resource                = &environmentResource{}
	_ resource.ResourceWithConfigure   = &environmentResource{}
	_ resource.ResourceWithImportState = &environmentResource{}
)

type environmentResource struct {
	client client.AdmiralClient
}

type environmentResourceModel struct {
	ID           types.String `tfsdk:"id"`
	ProjectID    types.String `tfsdk:"project_id"`
	Name         types.String `tfsdk:"name"`
	ResourceName types.String `tfsdk:"resource_name"`
	DisplayName  types.String `tfsdk:"display_name"`
	Description  types.String `tfsdk:"description"`
	Labels       types.Map    `tfsdk:"labels"`
	Etag         types.String `tfsdk:"etag"`
}

func NewEnvironmentResource() resource.Resource {
	return &environmentResource{}
}

func (r *environmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment"
}

func (r *environmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an Admiral environment. An environment belongs to a project and is where its components are deployed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The environment's uid, such as `env-01je3n6r1k8w`. It never changes, including when the environment is renamed.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The uid of the project this environment belongs to, such as `admiral_project.example.id`. Changing it replaces the environment.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					uidValidator{pattern: projectUIDPattern, noun: "project"},
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The environment's name, such as `staging`, unique within the project and the last segment of its resource name. Lowercase letters, digits and hyphens, starting with a letter and ending with a letter or digit, 1-63 characters. Changing it renames the environment in place.",
			},
			"resource_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The environment's resource name, `projects/{project}/environments/{name}`, such as `projects/payments-api/environments/staging`. It changes when either name does.",
			},
			"display_name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "A label for people, such as `Staging`. Clients show the name when it is unset.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "A description of the environment.",
			},
			"labels": schema.MapAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Key-value labels for the environment.",
			},
			"etag": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Changes whenever the environment does. The provider sends it back on update, rename and delete.",
			},
		},
	}
}

func (r *environmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *environmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan environmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	labels := expandLabels(ctx, plan.Labels, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.Environment().CreateEnvironment(ctx, &environmentv1.CreateEnvironmentRequest{
		Parent: projectResourceName(plan.ProjectID.ValueString()),
		Environment: &environmentv1.Environment{
			Name:        plan.Name.ValueString(),
			DisplayName: displayNameValue(plan.DisplayName),
			Description: plan.Description.ValueString(),
			Labels:      labels,
		},
		RequestId: uuid.NewString(),
	})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Environment",
			"Could not create environment: "+err.Error(),
		)

		return
	}

	mapEnvironmentToState(ctx, result.GetEnvironment(), &plan, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *environmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state environmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.Environment().GetEnvironment(ctx, &environmentv1.GetEnvironmentRequest{
		ResourceName: environmentResourceNameByUID(state.ID.ValueString()),
	})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError(
			"Error Reading Environment",
			"Could not read environment "+state.ID.ValueString()+": "+err.Error(),
		)

		return
	}

	mapEnvironmentToState(ctx, result.GetEnvironment(), &state, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *environmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state environmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	resourceName := environmentResourceNameByUID(state.ID.ValueString())
	etag := state.Etag.ValueString()

	// A name change renames in place, so the uid, what the environment runs
	// and its change sets survive it.
	if !plan.Name.Equal(state.Name) {
		renamed, err := r.client.Environment().RenameEnvironment(ctx, &environmentv1.RenameEnvironmentRequest{
			ResourceName: resourceName,
			NewName:      plan.Name.ValueString(),
			Etag:         etag,
		})
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Renaming Environment",
				"Could not rename environment "+state.Name.ValueString()+" to "+plan.Name.ValueString()+": "+err.Error(),
			)

			return
		}

		etag = renamed.GetEnvironment().GetEtag()
	}

	labels := expandLabels(ctx, plan.Labels, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// The plan is the whole desired state, so every field the provider
	// manages goes in the mask: a field removed from the configuration is
	// cleared on the server rather than left as it was. Agents, approval and
	// tracking are not in it, so they are left alone.
	result, err := r.client.Environment().UpdateEnvironment(ctx, &environmentv1.UpdateEnvironmentRequest{
		Environment: &environmentv1.Environment{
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
			"Error Updating Environment",
			"Could not update environment: "+err.Error(),
		)

		return
	}

	mapEnvironmentToState(ctx, result.GetEnvironment(), &plan, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *environmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state environmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.Environment().DeleteEnvironment(ctx, &environmentv1.DeleteEnvironmentRequest{
		ResourceName: environmentResourceNameByUID(state.ID.ValueString()),
		Etag:         state.Etag.ValueString(),
	})
	if err != nil && status.Code(err) != codes.NotFound {
		resp.Diagnostics.AddError(
			"Error Deleting Environment",
			"Could not delete environment: "+err.Error(),
		)

		return
	}
}

// ImportState takes a uid or a resource name, and stores the uid.
func (r *environmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	name, err := environmentImportName(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}

	result, err := r.client.Environment().GetEnvironment(ctx, &environmentv1.GetEnvironmentRequest{ResourceName: name})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Importing Environment",
			"Could not read environment "+name+": "+err.Error(),
		)

		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), result.GetEnvironment().GetUid())...)
}

func mapEnvironmentToState(ctx context.Context, env *environmentv1.Environment, model *environmentResourceModel, diags *diag.Diagnostics) {
	model.ID = types.StringValue(env.GetUid())
	model.ProjectID = types.StringValue(env.GetProjectId())
	model.ResourceName = types.StringValue(env.GetResourceName())
	model.Name = types.StringValue(env.GetName())
	model.Etag = types.StringValue(env.GetEtag())

	model.DisplayName = flattenString(env.GetDisplayName(), model.DisplayName)
	model.Description = flattenString(env.GetDescription(), model.Description)
	model.Labels = flattenLabels(ctx, env.GetLabels(), model.Labels, diags)
}
