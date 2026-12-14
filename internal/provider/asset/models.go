package asset

import (
	"context"
	"terraform-provider-sifflet/internal/model"
	"terraform-provider-sifflet/internal/provider/tag"
	"terraform-provider-sifflet/internal/tfutils"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type assetModel struct {
	Id          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Type        types.String `tfsdk:"type"`
	Uri         types.String `tfsdk:"uri"`
	Description types.String `tfsdk:"description"`
	Tags        types.List   `tfsdk:"tags"`
}

var (
	_ model.ReadableModel[sifflet.PublicGetAssetDto] = &assetModel{}
)

// tagObjectType returns the type of the tag objects, derived from the schema.
func tagObjectType(ctx context.Context) types.ObjectType {
	return tfutils.ObjectTypeOf(AssetDataSourceSchema(ctx).Attributes["tags"].GetType())
}

func (m *assetModel) FromDto(ctx context.Context, dto sifflet.PublicGetAssetDto) diag.Diagnostics {
	tags, diags := model.NewModelListFromDto(ctx, tagObjectType(ctx), *dto.Tags,
		func() model.InnerModel[sifflet.PublicTagReferenceDto] { return &tag.PublicApiTagModel{} },
	)
	if diags.HasError() {
		return diags
	}

	m.Id = types.StringValue(dto.Id.String())
	m.Name = types.StringValue(dto.Name)
	m.Description = types.StringPointerValue(dto.Description)
	m.Type = types.StringValue(string(dto.Type))
	m.Uri = types.StringValue(dto.Uri)
	m.Tags = tags
	return diag.Diagnostics{}
}

func (m *assetModel) FromListDto(ctx context.Context, dto sifflet.PublicGetAssetListDto) diag.Diagnostics {
	tags, diags := model.NewModelListFromDto(ctx, tagObjectType(ctx), *dto.Tags,
		func() model.InnerModel[sifflet.PublicTagReferenceDto] { return &tag.PublicApiTagModel{} },
	)
	if diags.HasError() {
		return diags
	}

	m.Id = types.StringValue(dto.Id.String())
	m.Name = types.StringValue(dto.Name)
	m.Description = types.StringPointerValue(dto.Description)
	m.Type = types.StringValue(string(dto.Type))
	m.Uri = types.StringValue(dto.Uri)
	m.Tags = tags
	return diag.Diagnostics{}
}
