package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var databricksSource = sourceType{
	apiType:        "DATABRICKS",
	informationKey: "databricksInformation",
	information: mapper.Fields{
		"host": mapper.Attr(schema.StringAttribute{
			Description: "Databricks server host name",
			Required:    true,
		}),
		"http_path": mapper.Attr(schema.StringAttribute{
			Description: "Databricks HTTP path",
			Required:    true,
		}),
		"port": mapper.Attr(schema.Int32Attribute{
			Description: "Databricks server port",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
