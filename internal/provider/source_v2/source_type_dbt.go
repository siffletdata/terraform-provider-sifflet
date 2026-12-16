package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var dbtSource = sourceType{
	apiType:        "DBT",
	informationKey: "dbtInformation",
	information: mapper.Fields{
		"project_name": mapper.Attr(schema.StringAttribute{
			Description: "Your dbt project name (the 'name' value in your dbt_project.yml file)",
			Required:    true,
		}),
		"target": mapper.Attr(schema.StringAttribute{
			Description: "Your dbt target name (the 'target' value in your profiles.yml file)",
			Required:    true,
		}),
	},
}
