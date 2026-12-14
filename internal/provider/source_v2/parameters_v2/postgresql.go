package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var postgresql = SourceType[sifflet.PostgresqlInformation]{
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
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
