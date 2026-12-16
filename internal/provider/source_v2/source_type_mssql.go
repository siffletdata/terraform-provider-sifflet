package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
)

var mssqlSource = sourceType{
	apiType:        "MSSQL",
	informationKey: "mssqlInformation",
	information: mapper.Fields{
		"host": mapper.Attr(schema.StringAttribute{
			Description: "MSSQL server hostname",
			Required:    true,
		}),
		"database": mapper.Attr(schema.StringAttribute{
			Description: "MSSQL database name",
			Required:    true,
		}),
		"port": mapper.Attr(schema.Int32Attribute{
			Description: "MSSQL server port",
			Required:    true,
		}),
		"ssl": mapper.Attr(schema.BoolAttribute{
			Description:        "Whether to use SSL to connect to Microsoft SQL Server.",
			Optional:           true,
			Computed:           true,
			Default:            booldefault.StaticBool(true),
			DeprecationMessage: "Turning TLS off is for very specific use cases only and strongly discouraged. This option may be removed in the future.",
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
