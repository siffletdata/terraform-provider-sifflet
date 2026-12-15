package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
)

var tableauSource = sourceType{
	apiType:        "TABLEAU",
	informationKey: "tableauInformation",
	information: mapper.Fields{
		"host": mapper.Attr(schema.StringAttribute{
			Description: "Tableau Server hostname",
			Required:    true,
		}),
		"site": mapper.Attr(schema.StringAttribute{
			Description: "Tableau Server site. Leave empty if your Tableau environment is using the Default Site.",
			Optional:    true,
			Computed:    true,
			// If we don't send a branch, the API will set it to an empty string. To be consistent with the plan, we change nil values to empty strings.
			Default: stringdefault.StaticString(""),
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
