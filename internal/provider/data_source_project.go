package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.admiral.io/sdk/client"
	projectv1 "go.admiral.io/sdk/proto/admiral/api/project/v1"
)

var (
	_ datasource.DataSource              = &projectDataSource{}
	_ datasource.DataSourceWithConfigure = &projectDataSource{}
)

type projectDataSource struct {
	client client.AdmiralClient
}

type projectDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	ResourceName types.String `tfsdk:"resource_name"`
	DisplayName  types.String `tfsdk:"display_name"`
	Description  types.String `tfsdk:"description"`
	Labels       types.Map    `tfsdk:"labels"`
}

func NewProjectDataSource() datasource.DataSource {
	return &projectDataSource{}
}

func (d *projectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (d *projectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Use this data source to read an Admiral project, by `id` or by `name`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The project's uid, such as `prj-01jd8x4q2m7a`. Exactly one of `id` or `name` must be specified.",
			},
			"name": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The project's name, such as `payments-api`, the last segment of its resource name. Exactly one of `id` or `name` must be specified.",
			},
			"resource_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The project's resource name, `projects/{name}`.",
			},
			"display_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "A label for people, such as `Payments API`.",
			},
			"description": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "A description of the project.",
			},
			"labels": schema.MapAttribute{
				ElementType:         types.StringType,
				Computed:            true,
				MarkdownDescription: "Key-value labels for the project.",
			},
		},
	}
}

func (d *projectDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *projectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config projectDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)

	if resp.Diagnostics.HasError() {
		return
	}

	name, ok := projectLookupName(config.ID, config.Name, &resp.Diagnostics)
	if !ok {
		return
	}

	result, err := d.client.Project().GetProject(ctx, &projectv1.GetProjectRequest{ResourceName: name})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Project",
			"Could not read project "+name+": "+err.Error(),
		)

		return
	}

	project := result.GetProject()

	config.ID = types.StringValue(project.GetUid())
	config.ResourceName = types.StringValue(project.GetResourceName())
	config.Name = types.StringValue(project.GetName())
	config.DisplayName = flattenString(project.GetDisplayName(), types.StringNull())
	config.Description = flattenString(project.GetDescription(), types.StringNull())
	config.Labels = flattenLabels(ctx, project.GetLabels(), types.MapNull(types.StringType), &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

// projectLookupName names the project a data source reads. A uid and a
// name both address a project as `projects/{segment}`, so neither needs a
// filter.
func projectLookupName(id, name types.String, diags *diag.Diagnostics) (string, bool) {
	hasID := !id.IsNull() && !id.IsUnknown()
	hasName := !name.IsNull() && !name.IsUnknown()

	switch {
	case hasID && hasName:
		diags.AddError("Conflicting Attributes", "Only one of `id` or `name` may be specified, not both.")
		return "", false
	case hasID:
		return projectResourceName(id.ValueString()), true
	case hasName:
		return projectResourceName(name.ValueString()), true
	default:
		diags.AddError("Missing Attribute", "Exactly one of `id` or `name` must be specified.")
		return "", false
	}
}
