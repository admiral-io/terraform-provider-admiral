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
	ID          types.String `tfsdk:"id"`
	Slug        types.String `tfsdk:"slug"`
	Name        types.String `tfsdk:"name"`
	DisplayName types.String `tfsdk:"display_name"`
	Description types.String `tfsdk:"description"`
	Labels      types.Map    `tfsdk:"labels"`
}

func NewProjectDataSource() datasource.DataSource {
	return &projectDataSource{}
}

func (d *projectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (d *projectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Use this data source to read an Admiral project, by `id` or by `slug`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The project's uid, such as `prj-01jd8x4q2m7a`. Exactly one of `id` or `slug` must be specified.",
			},
			"slug": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The last segment of the project's name, such as `payments-api`. Exactly one of `id` or `slug` must be specified.",
			},
			"name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The project's resource name, `projects/{slug}`.",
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

	name, ok := projectLookupName(config.ID, config.Slug, &resp.Diagnostics)
	if !ok {
		return
	}

	result, err := d.client.Project().GetProject(ctx, &projectv1.GetProjectRequest{Name: name})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Project",
			"Could not read project "+name+": "+err.Error(),
		)

		return
	}

	project := result.GetProject()

	config.ID = types.StringValue(project.GetUid())
	config.Name = types.StringValue(project.GetName())
	config.Slug = types.StringValue(slugOf(project.GetName()))
	config.DisplayName = flattenString(project.GetDisplayName(), types.StringNull())
	config.Description = flattenString(project.GetDescription(), types.StringNull())
	config.Labels = flattenLabels(ctx, project.GetLabels(), types.MapNull(types.StringType), &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

// projectLookupName names the project a data source reads. A uid and a
// slug both address a project as `projects/{segment}`, so neither needs a
// filter.
func projectLookupName(id, slug types.String, diags *diag.Diagnostics) (string, bool) {
	hasID := !id.IsNull() && !id.IsUnknown()
	hasSlug := !slug.IsNull() && !slug.IsUnknown()

	switch {
	case hasID && hasSlug:
		diags.AddError("Conflicting Attributes", "Only one of `id` or `slug` may be specified, not both.")
		return "", false
	case hasID:
		return projectName(id.ValueString()), true
	case hasSlug:
		return projectName(slug.ValueString()), true
	default:
		diags.AddError("Missing Attribute", "Exactly one of `id` or `slug` must be specified.")
		return "", false
	}
}
