package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
)

var mssql = SourceType[sifflet.MssqlInformation]{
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
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
