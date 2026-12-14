package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type fivetranParams struct {
	WithCredentials
	WithSchedule
	Host types.String `tfsdk:"host"`
}

var fivetran = SourceType[fivetranParams]{
	Name:    "fivetran",
	InfoKey: "fivetranInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Fivetran host. Defaults to https://api.fivetran.com.",
			Optional:    true,
			Default:     stringdefault.StaticString("https://api.fivetran.com"),
			Computed:    true,
		},
	},
	ToInfo: func(_ context.Context, p fivetranParams) (any, diag.Diagnostics) {
		return sifflet.FivetranInformation{
			Host: p.Host.ValueString(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*fivetranParams, diag.Diagnostics) {
		d := dto.PublicGetFivetranSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &fivetranParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			Host:            types.StringValue(d.FivetranInformation.Host),
		}, nil
	},
}
