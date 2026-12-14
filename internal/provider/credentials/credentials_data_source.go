package credentials

import (
	"context"
	"net/http"
	"time"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/crud"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &credentialsDataSource{}
	_ datasource.DataSourceWithConfigure = &credentialsDataSource{}
)

func newCredentialDataSource() datasource.DataSource {
	return &credentialsDataSource{crud.NewDataSource(crud.DataSourceDefinition[CredentialsDataSourceModel]{
		TypeName:        "credentials",
		Schema:          CredentialDataSourceSchema,
		ReadFromSifflet: readCredentialsDataSource,
	})}
}

type credentialsDataSource struct {
	crud.DataSource[CredentialsDataSourceModel]
}

func CredentialDataSourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "Read Sifflet credentials. This data source doesn't return the credentials value.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Description: "Name of the credentials.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Description of the credentials",
				Computed:    true,
			},
		},
	}
}

type CredentialsDataSourceModel struct {
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
}

func readCredentialsDataSource(ctx context.Context, clients *apiclients.HttpClients, data CredentialsDataSourceModel) (CredentialsDataSourceModel, diag.Diagnostics) {
	name := data.Name.ValueString()

	maxAttempts := 20
	var credentialsResponse sifflet.PublicCredentialsGetDto
	var diags diag.Diagnostics
	for range maxAttempts {
		var status int
		credentialsResponse, status, diags = apicall.Do[sifflet.PublicCredentialsGetDto](ctx, "Unable to read credentials",
			func() (*http.Response, error) { return clients.Client.PublicGetCredentials(ctx, name) })
		if status != http.StatusNotFound {
			break
		}
		// Retry a few times, as there's a delay in the API (eventual consistency)
		time.Sleep(200 * time.Millisecond)
	}
	if diags.HasError() {
		return data, diags
	}

	data.Name = types.StringValue(credentialsResponse.Name)
	data.Description = types.StringPointerValue(credentialsResponse.Description)
	return data, diags
}
