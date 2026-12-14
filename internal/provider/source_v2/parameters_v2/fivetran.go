package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
)

var fivetran = SourceType[sifflet.FivetranInformation]{
	Name:    "fivetran",
	InfoKey: "fivetranInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Fivetran host. Defaults to https://api.fivetran.com.",
			Optional:    true,
			Default:     stringdefault.StaticString("https://api.fivetran.com"),
			Computed:    true,
		},
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
