package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type snowflakeParams struct {
	WithCredentials
	WithSchedule
	AccountIdentifier types.String `tfsdk:"account_identifier"`
	Warehouse         types.String `tfsdk:"warehouse"`
}

var snowflake = SourceType[snowflakeParams]{
	Name:    "snowflake",
	InfoKey: "snowflakeInformation",
	Attributes: map[string]schema.Attribute{
		"account_identifier": schema.StringAttribute{
			Description: "Snowflake account identifier",
			Required:    true,
		},
		"warehouse": schema.StringAttribute{
			Description: "Snowflake warehouse name",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p snowflakeParams) (any, diag.Diagnostics) {
		return sifflet.SnowflakeInformation{
			AccountIdentifier: p.AccountIdentifier.ValueString(),
			Warehouse:         p.Warehouse.ValueString(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*snowflakeParams, diag.Diagnostics) {
		d := dto.PublicGetSnowflakeSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &snowflakeParams{
			WithCredentials:   WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:      WithSchedule{types.StringPointerValue(d.Schedule)},
			AccountIdentifier: types.StringValue(d.SnowflakeInformation.AccountIdentifier),
			Warehouse:         types.StringValue(d.SnowflakeInformation.Warehouse),
		}, nil
	},
}
