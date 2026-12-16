package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var oracleSource = sourceType{
	apiType:        "ORACLE",
	informationKey: "oracleInformation",
	information: mapper.Fields{
		"host": mapper.Attr(schema.StringAttribute{
			Description: "Oracle server host name",
			Required:    true,
		}),
		"database": mapper.Attr(schema.StringAttribute{
			Description: "Oracle database name",
			Required:    true,
		}),
		"port": mapper.Attr(schema.Int32Attribute{
			Description: "Oracle server port",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
