package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var postgresqlSource = sourceType{
	apiType:        "POSTGRESQL",
	informationKey: "postgresqlInformation",
	information: mapper.Fields{
		"host": mapper.Attr(schema.StringAttribute{
			Description: "PostgreSQL server host",
			Required:    true,
		}),
		"database": mapper.Attr(schema.StringAttribute{
			Description: "PostgreSQL database name",
			Required:    true,
		}),
		"port": mapper.Attr(schema.Int32Attribute{
			Description: "PostgreSQL server port",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
