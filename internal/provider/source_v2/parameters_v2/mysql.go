package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var mysql = SourceType[sifflet.MysqlInformation]{
	Name:    "mysql",
	InfoKey: "mysqlInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "MySQL server hostname",
			Required:    true,
		},
		"database": schema.StringAttribute{
			Description: "Database name",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "MySQL server port",
			Required:    true,
		},
		"mysql_tls_version": schema.StringAttribute{
			Description: "TLS version to use for MySQL connection. One of TLS_V_1_2 or TLS_V_1_3.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.OneOf("TLS_V_1_2", "TLS_V_1_3"),
			},
		},
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
