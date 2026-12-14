package parameters_v2

import (
	"context"
	"encoding/json"

	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// SourceParameters is the interface implemented by source types that are not migrated to [SourceType] yet.
// TODO: remove once every source type is migrated.
type SourceParameters interface {
	TerraformSchema() schema.SingleNestedAttribute
	AttributeTypes() map[string]attr.Type
	ToCreateDto(ctx context.Context, name string) (sifflet.PublicCreateSourceV2JSONBody, diag.Diagnostics)
	ToUpdateDto(ctx context.Context, name string) (sifflet.PublicEditSourceV2JSONBody, diag.Diagnostics)
	ModelFromDto(ctx context.Context, d sifflet.SiffletPublicGetSourceV2Dto) diag.Diagnostics
	SchemaSourceType() string
}

// legacySourceType adapts a [SourceParameters] implementation to the registry.
type legacySourceType struct {
	newParams func() SourceParameters
}

func (l legacySourceType) name() string {
	return l.newParams().SchemaSourceType()
}

func (l legacySourceType) schema() schema.SingleNestedAttribute {
	return l.newParams().TerraformSchema()
}

// requestBody returns the body of the create request: for every source type, it's the same as the body of the update
// request (see TestRequestBodies).
func (l legacySourceType) requestBody(ctx context.Context, block types.Object, sourceName string) (any, diag.Diagnostics) {
	params := l.newParams()
	diags := block.As(ctx, params, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, diags
	}
	dto, diags := params.ToCreateDto(ctx, sourceName)
	if diags.HasError() {
		return nil, diags
	}
	body, err := dto.MarshalJSON()
	if err != nil {
		return nil, tfutils.ErrToDiags("Cannot create source", err)
	}
	return json.RawMessage(body), nil
}

func (l legacySourceType) paramsFromDto(ctx context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (types.Object, diag.Diagnostics) {
	params := l.newParams()
	diags := params.ModelFromDto(ctx, dto)
	if diags.HasError() {
		return types.Object{}, diags
	}
	return types.ObjectValueFrom(ctx, params.AttributeTypes(), params)
}
