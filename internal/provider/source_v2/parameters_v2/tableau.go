package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
)

var tableau = SourceType[sifflet.TableauInformation]{
	Name:    "tableau",
	InfoKey: "tableauInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Tableau Server hostname",
			Required:    true,
		},
		"site": schema.StringAttribute{
			Description: "Tableau Server site. Leave empty if your Tableau environment is using the Default Site.",
			Optional:    true,
			Computed:    true,
			// If we don't send a branch, the API will set it to an empty string. To be consistent with the plan, we change nil values to empty strings.
			Default: stringdefault.StaticString(""),
		},
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
