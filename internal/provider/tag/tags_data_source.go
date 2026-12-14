package tag

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	sifflet "terraform-provider-sifflet/internal/alphaclient"
	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/crud"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &tagDataSource{}
	_ datasource.DataSourceWithConfigure = &tagDataSource{}
)

func newTagDataSource() datasource.DataSource {
	return &tagDataSource{crud.NewDataSource(crud.DataSourceDefinition[SearchCollectionTagDto]{
		TypeName:        "tags",
		Schema:          func(context.Context) schema.Schema { return tagDataSourceSchema() },
		ReadFromSifflet: readTags,
	})}
}

type tagDataSource struct {
	crud.DataSource[SearchCollectionTagDto]
}

// readTags ignores the configuration: this data source has no arguments.
func readTags(ctx context.Context, clients *apiclients.HttpClients, _ SearchCollectionTagDto) (SearchCollectionTagDto, diag.Diagnostics) {
	var state SearchCollectionTagDto

	ItemsPerPage := int32(-1)

	params := sifflet.GetAllTagParams{
		ItemsPerPage: &ItemsPerPage,
	}

	result, _, diags := apicall.Do[sifflet.SearchCollectionTagDto](ctx, "Unable to read tags",
		func() (*http.Response, error) { return clients.AlphaClient.GetAllTag(ctx, &params) })
	if diags.HasError() {
		return state, diags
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

	return state, diags
}
