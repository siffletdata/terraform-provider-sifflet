package source_v2

import (
	"context"
	"terraform-provider-sifflet/internal/crud"
	"terraform-provider-sifflet/internal/model"
	parameters "terraform-provider-sifflet/internal/provider/source_v2/parameters_v2"
	"terraform-provider-sifflet/internal/tfutils"

	"terraform-provider-sifflet/internal/client"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type baseSourceV2Model struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	Parameters types.Object `tfsdk:"parameters"`
}

type sourceV2Model struct {
	baseSourceV2Model
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

var (
	_ model.FullModel[client.SiffletPublicGetSourceV2Dto, client.PublicCreateSourceV2JSONBody, client.PublicEditSourceV2JSONBody] = &sourceV2Model{}
	_ model.ModelWithId[uuid.UUID]                                                                                                = sourceV2Model{}
)

var _ crud.WithTimeouts = &sourceV2Model{}

func (m sourceV2Model) GetTimeouts() timeouts.Value {
	return m.Timeouts
}

func (m *sourceV2Model) SetTimeouts(t timeouts.Value) {
	m.Timeouts = t
}

func (m sourceV2Model) ModelId() (uuid.UUID, diag.Diagnostics) {
	id, err := uuid.Parse(m.ID.ValueString())
	if err != nil {
		return uuid.Nil, tfutils.ErrToDiags("Could not parse ID as UUID", err)
	}
	return id, diag.Diagnostics{}
}

func (m *baseSourceV2Model) FromDto(ctx context.Context, dto client.SiffletPublicGetSourceV2Dto) diag.Diagnostics {
	params, diags := parameters.FromDto(ctx, dto)
	if diags.HasError() {
		return diags
	}
	m.Parameters = params

	sourceDto, err := dto.GetSourceDto()
	if err != nil {
		return tfutils.ErrToDiags("Cannot read source", err)
	}
	m.ID = types.StringValue(sourceDto.GetId().String())
	m.Name = types.StringValue(sourceDto.GetName())

	return diag.Diagnostics{}
}

func (m *sourceV2Model) FromDto(ctx context.Context, dto client.SiffletPublicGetSourceV2Dto) diag.Diagnostics {
	return m.baseSourceV2Model.FromDto(ctx, dto)
}

func (m sourceV2Model) ToCreateDto(ctx context.Context) (client.PublicCreateSourceV2JSONBody, diag.Diagnostics) {
	return parameters.CreateBody(ctx, m.Parameters, m.Name.ValueString())
}

func (m sourceV2Model) ToUpdateDto(ctx context.Context) (client.PublicEditSourceV2JSONBody, diag.Diagnostics) {
	return parameters.UpdateBody(ctx, m.Parameters, m.Name.ValueString())
}
