package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var dbtCloud = SourceType[sifflet.DbtCloudInformation]{
	Name:    "dbtcloud",
	InfoKey: "dbtCloudInformation",
	Attributes: map[string]schema.Attribute{
		"account_id": schema.StringAttribute{
			Description: "Your dbt Cloud account ID",
			Required:    true,
		},
		"base_url": schema.StringAttribute{
			Description: "Your dbt Cloud base URL",
			Required:    true,
		},
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
