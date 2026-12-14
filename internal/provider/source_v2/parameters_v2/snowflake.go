package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var snowflake = SourceType[sifflet.SnowflakeInformation]{
	Name:    "snowflake",
	InfoKey: "snowflakeInformation",
	Attributes: map[string]schema.Attribute{
		"account_identifier": schema.StringAttribute{
			Description: "Snowflake account identifier",
			Required:    true,
		},
		"warehouse": schema.StringAttribute{
			Description: "Snowflake warehouse name",
			Required:    true,
		},
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
