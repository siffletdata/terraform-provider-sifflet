package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
)

var fivetranSource = sourceType{
	apiType:        "FIVETRAN",
	informationKey: "fivetranInformation",
	information: mapper.Fields{
		"host": mapper.Attr(schema.StringAttribute{
			Description: "Fivetran host. Defaults to https://api.fivetran.com.",
			Optional:    true,
			Default:     stringdefault.StaticString("https://api.fivetran.com"),
			Computed:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
