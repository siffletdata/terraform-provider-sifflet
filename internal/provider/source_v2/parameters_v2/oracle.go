package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type oracleParams struct {
	WithCredentials
	WithSchedule
	Host     types.String `tfsdk:"host"`
	Database types.String `tfsdk:"database"`
	Port     types.Int32  `tfsdk:"port"`
}

var oracle = SourceType[oracleParams]{
	Name:    "oracle",
	InfoKey: "oracleInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Oracle server host name",
			Required:    true,
		},
		"database": schema.StringAttribute{
			Description: "Oracle database name",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "Oracle server port",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p oracleParams) (any, diag.Diagnostics) {
		return sifflet.OracleInformation{
			Host:     p.Host.ValueString(),
			Database: p.Database.ValueString(),
			Port:     p.Port.ValueInt32(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*oracleParams, diag.Diagnostics) {
		d := dto.PublicGetOracleSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &oracleParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			Host:            types.StringValue(d.OracleInformation.Host),
			Database:        types.StringValue(d.OracleInformation.Database),
			Port:            types.Int32Value(d.OracleInformation.Port),
		}, nil
	},
}
