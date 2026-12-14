package asset

import (
	"context"
	"net/http"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/crud"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

var (
	_ datasource.DataSource              = &assetDataSource{}
	_ datasource.DataSourceWithConfigure = &assetDataSource{}
)

func newAssetDataSource() datasource.DataSource {
	return &assetDataSource{crud.NewDataSource(crud.DataSourceDefinition[assetModel]{
		TypeName:        "asset",
		Schema:          AssetDataSourceSchema,
		ReadFromSifflet: readAsset,
	})}
}

type assetDataSource struct {
	crud.DataSource[assetModel]
}

func AssetDataSourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "Read a Sifflet asset by its URI.",
		Attributes: map[string]schema.Attribute{
			"uri": schema.StringAttribute{
				Description: "URI string identifying the asset. More about URIs here: https://docs.siffletdata.com/docs/uris.",
				Required:    true,
			},
			"id": schema.StringAttribute{
				Description: "Id of the asset.",
				Computed:    true,
			},
			"name": schema.StringAttribute{
				Description: "Name of the asset.",
				Computed:    true,
			},
			"type": schema.StringAttribute{
				Description: "Type of the asset.",
				Computed:    true,
			},
			"description": schema.StringAttribute{
				Description: "Description of the asset.",
				Computed:    true,
			},
			"tags": schema.ListNestedAttribute{
				Description: "List of tags associated with this source.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Description: "Tag ID.",
							Computed:    true,
						},
						"name": schema.StringAttribute{
							Description: "Tag name.",
							Computed:    true,
						},
						"kind": schema.StringAttribute{
							Description: "Tag kind (such as 'Tag' or 'Classification').",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func readAsset(ctx context.Context, clients *apiclients.HttpClients, data assetModel) (assetModel, diag.Diagnostics) {
	uri := data.Uri.ValueString()

	request := sifflet.PublicGetAssetRequestDto{Uri: uri}

	asset, _, diags := apicall.Do[sifflet.PublicGetAssetDto](ctx, "Unable to read asset",
		func() (*http.Response, error) { return clients.Client.PublicGetAsset(ctx, request) })
	if diags.HasError() {
		return data, diags
	}

	diags.Append(data.FromDto(ctx, asset)...)
	return data, diags
}
