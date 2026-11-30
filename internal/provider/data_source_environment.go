package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.admiral.io/sdk/client"
	environmentv1 "go.admiral.io/sdk/proto/admiral/api/environment/v1"
)

var (
	_ datasource.DataSource              = &environmentDataSource{}
	_ datasource.DataSourceWithConfigure = &environmentDataSource{}
)

type environmentDataSource struct {
	client client.AdmiralClient
}

type environmentDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	ProjectID    types.String `tfsdk:"project_id"`
	Name         types.String `tfsdk:"name"`
	ResourceName types.String `tfsdk:"resource_name"`
	DisplayName  types.String `tfsdk:"display_name"`
	Description  types.String `tfsdk:"description"`
	Labels       types.Map    `tfsdk:"labels"`
}

func NewEnvironmentDataSource() datasource.DataSource {
	return &environmentDataSource{}
}

func (d *environmentDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment"
}

func (d *environmentDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Use this data source to read an Admiral environment, either by `id` or by `project_id` and `name`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The environment's uid, such as `env-01je3n6r1k8w`. Either `id`, or both `project_id` and `name`, must be specified.",
			},
			"project_id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The uid of the project the environment belongs to. Required with `name`; a name is only unique within its project.",
			},
			"name": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The environment's name, such as `staging`, the last segment of its resource name. Requires `project_id`.",
			},
			"resource_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The environment's resource name, `projects/{project}/environments/{name}`.",
			},
			"display_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "A label for people, such as `Staging`.",
			},
			"description": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "A description of the environment.",
			},
			"labels": schema.MapAttribute{
				ElementType:         types.StringType,
				Computed:            true,
				MarkdownDescription: "Key-value labels for the environment.",
			},
		},
	}
}

func (d *environmentDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T.", req.ProviderData),
		)

		return
	}

	d.client = c
}

func (d *environmentDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config environmentDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)

	if resp.Diagnostics.HasError() {
		return
	}

	name, ok := environmentLookupName(config.ID, config.ProjectID, config.Name, &resp.Diagnostics)
	if !ok {
		return
	}

	result, err := d.client.Environment().GetEnvironment(ctx, &environmentv1.GetEnvironmentRequest{ResourceName: name})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Environment",
			"Could not read environment "+name+": "+err.Error(),
		)

		return
	}

	env := result.GetEnvironment()

	config.ID = types.StringValue(env.GetUid())
	config.ProjectID = types.StringValue(env.GetProjectId())
	config.ResourceName = types.StringValue(env.GetResourceName())
	config.Name = types.StringValue(env.GetName())
	config.DisplayName = flattenString(env.GetDisplayName(), types.StringNull())
	config.Description = flattenString(env.GetDescription(), types.StringNull())
	config.Labels = flattenLabels(ctx, env.GetLabels(), types.MapNull(types.StringType), &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

// environmentLookupName names the environment a data source reads: by uid
// under any project, or by name under the project's uid.
func environmentLookupName(id, projectID, name types.String, diags *diag.Diagnostics) (string, bool) {
	known := func(v types.String) bool { return !v.IsNull() && !v.IsUnknown() }
	hasID, hasProject, hasName := known(id), known(projectID), known(name)

	switch {
	case hasID && (hasProject || hasName):
		diags.AddError("Conflicting Attributes", "Specify either `id`, or `project_id` and `name`, not both.")
		return "", false
	case hasID:
		return environmentResourceNameByUID(id.ValueString()), true
	case hasProject && hasName:
		return environmentResourceName(projectID.ValueString(), name.ValueString()), true
	default:
		diags.AddError("Missing Attribute", "Specify either `id`, or both `project_id` and `name`.")
		return "", false
	}
}
