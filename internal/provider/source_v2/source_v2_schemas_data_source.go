package source_v2

import (
	"context"
	"net/http"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/crud"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &sourceV2SchemasDataSource{}
	_ datasource.DataSourceWithConfigure = &sourceV2SchemasDataSource{}
)

func newSourceV2SchemasDataSource() datasource.DataSource {
	return &sourceV2SchemasDataSource{crud.NewDataSource(crud.DataSourceDefinition[sourceV2SchemasModel]{
		TypeName:        "source_v2_schemas",
		Schema:          SourceV2SchemasDataSourceSchema,
		ReadFromSifflet: readSourceV2Schemas,
	})}
}

type sourceV2SchemasDataSource struct {
	crud.DataSource[sourceV2SchemasModel]
}

func SourceV2SchemasDataSourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: `Get all schemas for a given source.

"Schemas" here is used broadly to refer to all underlying schemas/workspaces/databases/instances/... contained in a Sifflet source.

This will return the URIs of the schemas for the source. Read more about URIs here: https://docs.siffletdata.com/docs/uri.

For example:
- For an Airflow source, this will return the URIs of the Airflow instances contained in the source: https://docs.siffletdata.com/docs/airflow-uri-format.
- For an Athena source, this will return the URIs of the databases contained in the source: https://docs.siffletdata.com/docs/athena-uri-format.
- For a MySQL source, this will return the URIs of the schemas contained in the source: https://docs.siffletdata.com/docs/mysql-uri-format.

~> Note that the schemas are not immediately available after the Sifflet source is created. You need to wait for the initial metadata refresh of the source (also called a source run) to finish before the schemas are available, for instance with a ` + "`sifflet_source_v2_metadata_refresh`" + ` resource that this data source depends on.`,
		Attributes: map[string]schema.Attribute{
			"source_id": schema.StringAttribute{
				Description: "Id of the Sifflet source.",
				Required:    true,
			},
			"schemas": schema.ListNestedAttribute{
				Description: "List of schemas/workspaces/databases/instances/... contained in the Sifflet source.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"uri": schema.StringAttribute{
							Description: "URI of the schema.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

type sourceV2SchemasModel struct {
	SourceId types.String `tfsdk:"source_id"`
	Schemas  types.List   `tfsdk:"schemas"`
}

type schemaModel struct {
	Uri types.String `tfsdk:"uri"`
}

func (m schemaModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"uri": types.StringType,
	}
}

func readSourceV2Schemas(ctx context.Context, clients *apiclients.HttpClients, data sourceV2SchemasModel) (sourceV2SchemasModel, diag.Diagnostics) {
	sourceId, err := uuid.Parse(data.SourceId.ValueString())
	diags := tfutils.ErrToDiags("Could not parse ID as UUID", err)
	if diags.HasError() {
		return data, diags
	}

	schemaList, _, ds := apicall.Do[sifflet.PublicGetSourceSchemaListDto](ctx, "Unable to read source schemas",
		func() (*http.Response, error) { return clients.Client.PublicGetSourceSchemaList(ctx, sourceId) })
	diags.Append(ds...)
	if diags.HasError() {
		return data, diags
	}

	results := make([]schemaModel, 0, len(schemaList.Schemas))
	for _, schema := range schemaList.Schemas {
		results = append(results, schemaModel{Uri: types.StringValue(schema.Uri)})
	}

	data.Schemas, ds = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemaModel{}.AttributeTypes()}, results)
	diags.Append(ds...)
	return data, diags
}
