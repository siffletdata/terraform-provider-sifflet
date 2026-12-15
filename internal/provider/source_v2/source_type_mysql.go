package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var mysqlSource = sourceType{
	apiType:        "MYSQL",
	informationKey: "mysqlInformation",
	information: mapper.Fields{
		"host": mapper.Attr(schema.StringAttribute{
			Description: "MySQL server hostname",
			Required:    true,
		}),
		"database": mapper.Attr(schema.StringAttribute{
			Description: "Database name",
			Required:    true,
		}),
		"port": mapper.Attr(schema.Int32Attribute{
			Description: "MySQL server port",
			Required:    true,
		}),
		"mysql_tls_version": mapper.Attr(schema.StringAttribute{
			Description: "TLS version to use for MySQL connection. One of TLS_V_1_2 or TLS_V_1_3.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.OneOf("TLS_V_1_2", "TLS_V_1_3"),
			},
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
