package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type postgresqlParams struct {
	WithCredentials
	WithSchedule
	Host     types.String `tfsdk:"host"`
	Database types.String `tfsdk:"database"`
	Port     types.Int32  `tfsdk:"port"`
}

var postgresql = SourceType[postgresqlParams]{
	Name:    "postgresql",
	InfoKey: "postgresqlInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "PostgreSQL server host",
			Required:    true,
		},
		"database": schema.StringAttribute{
			Description: "PostgreSQL database name",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "PostgreSQL server port",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p postgresqlParams) (any, diag.Diagnostics) {
		return sifflet.PostgresqlInformation{
			Host:     p.Host.ValueString(),
			Database: p.Database.ValueString(),
			Port:     p.Port.ValueInt32(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*postgresqlParams, diag.Diagnostics) {
		d := dto.PublicGetPostgresqlSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &postgresqlParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			Host:            types.StringValue(d.PostgresqlInformation.Host),
			Database:        types.StringValue(d.PostgresqlInformation.Database),
			Port:            types.Int32Value(d.PostgresqlInformation.Port),
		}, nil
	},
}
