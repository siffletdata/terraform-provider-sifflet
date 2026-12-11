package credentials

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/tfutils"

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
	return &credentialsDataSource{}
}

type credentialsDataSource struct {
	client *sifflet.ClientWithResponses
}

func (d *credentialsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	clients, ok := req.ProviderData.(*apiclients.HttpClients)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *HttpClients, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	d.client = clients.Client
}

func (d *credentialsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_credentials"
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

func (d *credentialsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = CredentialDataSourceSchema(ctx)
}

type CredentialsDataSourceModel struct {
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
}

func (d *credentialsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	ctx, cancel := tfutils.WithDefaultReadTimeout(ctx)
	defer cancel()

	var data CredentialsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := data.Name.ValueString()

	maxAttempts := 20
	var credentialsResponse sifflet.PublicCredentialsGetDto
	var diags diag.Diagnostics
	for range maxAttempts {
		var status int
		credentialsResponse, status, diags = apicall.Do[sifflet.PublicCredentialsGetDto](ctx, "Unable to read credentials",
			func() (*http.Response, error) { return d.client.PublicGetCredentials(ctx, name) })
		if status != http.StatusNotFound {
			break
		}
		// Retry a few times, as there's a delay in the API (eventual consistency)
		time.Sleep(200 * time.Millisecond)
	}
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.Name = types.StringValue(credentialsResponse.Name)
	data.Description = types.StringPointerValue(credentialsResponse.Description)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}
