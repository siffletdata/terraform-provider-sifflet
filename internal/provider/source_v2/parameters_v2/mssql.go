package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type mssqlParams struct {
	WithCredentials
	WithSchedule
	Host     types.String `tfsdk:"host"`
	Database types.String `tfsdk:"database"`
	Port     types.Int32  `tfsdk:"port"`
	Ssl      types.Bool   `tfsdk:"ssl"`
}

var mssql = SourceType[mssqlParams]{
	Name:    "mssql",
	InfoKey: "mssqlInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "MSSQL server hostname",
			Required:    true,
		},
		"database": schema.StringAttribute{
			Description: "MSSQL database name",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "MSSQL server port",
			Required:    true,
		},
		"ssl": schema.BoolAttribute{
			Description:        "Whether to use SSL to connect to Microsoft SQL Server.",
			Optional:           true,
			Computed:           true,
			Default:            booldefault.StaticBool(true),
			DeprecationMessage: "Turning TLS off is for very specific use cases only and strongly discouraged. This option may be removed in the future.",
		},
	},
	ToInfo: func(_ context.Context, p mssqlParams) (any, diag.Diagnostics) {
		return sifflet.MssqlInformation{
			Host:     p.Host.ValueString(),
			Database: p.Database.ValueString(),
			Port:     p.Port.ValueInt32(),
			Ssl:      p.Ssl.ValueBool(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*mssqlParams, diag.Diagnostics) {
		d := dto.PublicGetMssqlSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &mssqlParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			Host:            types.StringValue(d.MssqlInformation.Host),
			Database:        types.StringValue(d.MssqlInformation.Database),
			Port:            types.Int32Value(d.MssqlInformation.Port),
			Ssl:             types.BoolValue(d.MssqlInformation.Ssl),
		}, nil
	},
}
