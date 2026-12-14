package domain

import (
	"context"
	"net/http"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/crud"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &domainDataSource{}
	_ datasource.DataSourceWithConfigure = &domainDataSource{}
)

func newDomainDataSource() datasource.DataSource {
	return &domainDataSource{crud.NewDataSource(crud.DataSourceDefinition[domainDataSourceModel]{
		TypeName:        "domain",
		Schema:          DomainDataSourceSchema,
		ReadFromSifflet: readDomainDataSource,
	})}
}

type domainDataSource struct {
	crud.DataSource[domainDataSourceModel]
}

func DomainDataSourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "Read a Sifflet domain by its ID. A domain represents a subset of assets. Domains are used to provide a view of specific business areas, and provide different access to different teams.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the domain.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The name of the domain.",
				Computed:    true,
			},
			"description": schema.StringAttribute{
				Description: "The description of the domain.",
				Computed:    true,
			},
		},
	}
}

type domainDataSourceModel struct {
	Id          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
}

func readDomainDataSource(ctx context.Context, clients *apiclients.HttpClients, data domainDataSourceModel) (domainDataSourceModel, diag.Diagnostics) {
	idStr := data.Id.ValueString()
	id, err := uuid.Parse(idStr)
	if err != nil {
		return data, diag.Diagnostics{diag.NewErrorDiagnostic(
			"Unable to parse domain ID",
			err.Error(),
		)}
	}

	domainResponse, _, diags := apicall.Do[sifflet.PublicGetDomainDto](ctx, "Unable to read domain",
		func() (*http.Response, error) { return clients.Client.PublicGetDomain(ctx, id) })
	if diags.HasError() {
		return data, diags
	}

	data.Name = types.StringValue(domainResponse.Name)
	data.Description = types.StringPointerValue(domainResponse.Description)
	return data, diags
}
