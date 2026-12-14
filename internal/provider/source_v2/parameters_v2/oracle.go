package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var oracle = SourceType[sifflet.OracleInformation]{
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
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
