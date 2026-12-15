package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var dbtCloudSource = sourceType{
	apiType:        "DBTCLOUD",
	informationKey: "dbtCloudInformation",
	information: mapper.Fields{
		"account_id": mapper.Attr(schema.StringAttribute{
			Description: "Your dbt Cloud account ID",
			Required:    true,
		}),
		"base_url": mapper.Attr(schema.StringAttribute{
			Description: "Your dbt Cloud base URL",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
