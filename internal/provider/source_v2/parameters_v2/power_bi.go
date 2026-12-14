package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type powerBiParams struct {
	WithCredentials
	WithSchedule
	ClientId types.String `tfsdk:"client_id"`
	TenantId types.String `tfsdk:"tenant_id"`
}

var powerBi = SourceType[powerBiParams]{
	Name:    "power_bi",
	InfoKey: "powerBiInformation",
	Attributes: map[string]schema.Attribute{
		"client_id": schema.StringAttribute{
			Description: "Your Azure AD client ID",
			Required:    true,
		},
		"tenant_id": schema.StringAttribute{
			Description: "Your Azure AD tenant ID",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p powerBiParams) (any, diag.Diagnostics) {
		return sifflet.PowerBiInformation{
			ClientId: p.ClientId.ValueString(),
			TenantId: p.TenantId.ValueString(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*powerBiParams, diag.Diagnostics) {
		d := dto.PublicGetPowerBiSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &powerBiParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			ClientId:        types.StringValue(d.PowerBiInformation.ClientId),
			TenantId:        types.StringValue(d.PowerBiInformation.TenantId),
		}, nil
	},
}
