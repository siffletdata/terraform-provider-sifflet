package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var dbt = SourceType[sifflet.DbtInformation]{
	Name:    "dbt",
	InfoKey: "dbtInformation",
	Attributes: map[string]schema.Attribute{
		"project_name": schema.StringAttribute{
			Description: "Your dbt project name (the 'name' value in your dbt_project.yml file)",
			Required:    true,
		},
		"target": schema.StringAttribute{
			Description: "Your dbt target name (the 'target' value in your profiles.yml file)",
			Required:    true,
		},
	},
}
