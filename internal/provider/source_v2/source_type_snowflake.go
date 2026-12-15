package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var snowflakeSource = sourceType{
	apiType:        "SNOWFLAKE",
	informationKey: "snowflakeInformation",
	information: mapper.Fields{
		"account_identifier": mapper.Attr(schema.StringAttribute{
			Description: "Snowflake account identifier",
			Required:    true,
		}),
		"warehouse": mapper.Attr(schema.StringAttribute{
			Description: "Snowflake warehouse name",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
