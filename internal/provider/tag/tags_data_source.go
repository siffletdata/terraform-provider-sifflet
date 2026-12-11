package tag

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	sifflet "terraform-provider-sifflet/internal/alphaclient"
	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &tagDataSource{}
	_ datasource.DataSourceWithConfigure = &tagDataSource{}
)

func newTagDataSource() datasource.DataSource {
	return &tagDataSource{}
}

type tagDataSource struct {
	client *sifflet.ClientWithResponses
}

func (d *tagDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = clients.AlphaClient
}

func (d *tagDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tags"
}

func (d *tagDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = tagDataSourceSchema()
}

func (d *tagDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	ctx, cancel := tfutils.WithDefaultReadTimeout(ctx)
	defer cancel()

	var state SearchCollectionTagDto

	ItemsPerPage := int32(-1)

	params := sifflet.GetAllTagParams{
		ItemsPerPage: &ItemsPerPage,
	}

	result, _, diags := apicall.Do[sifflet.SearchCollectionTagDto](ctx, "Unable to read tags",
		func() (*http.Response, error) { return d.client.GetAllTag(ctx, &params) })
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("TotalElements: %d\n", *result.TotalElements))

	state.TotalElements = result.TotalElements

	if state.Data == nil {
		state.Data = &[]TagDto{}
	}

	for _, data := range result.Data {

		idString := data.Id.String()
		yType := TagDtoType(data.Type)

		var lmd basetypes.StringValue
		if data.LastModifiedDate == nil {
			lmd = types.StringValue("")
		} else {
			lmd = types.StringValue(strconv.FormatInt(*data.LastModifiedDate, 10))
		}

		var cd basetypes.StringValue
		if data.CreatedDate == nil {
			cd = types.StringValue("")
		} else {
			cd = types.StringValue(strconv.FormatInt(*data.CreatedDate, 10))
		}

		var mb basetypes.StringValue
		if data.ModifiedBy == nil {
			mb = types.StringValue("")
		} else {
			mb = types.StringValue(*data.ModifiedBy)
		}

		data_source_catalog_asset := TagDto{
			CreatedBy:        types.StringValue(*data.CreatedBy),
			CreatedDate:      cd,
			Description:      data.Description,
			Editable:         types.BoolValue(*data.Editable),
			LastModifiedDate: lmd,
			ModifiedBy:       mb,
			Name:             &data.Name,
			Type:             &yType,
			Id:               types.StringValue(idString),
		}

		*state.Data = append(*state.Data, data_source_catalog_asset)

	}

	// Set state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}
