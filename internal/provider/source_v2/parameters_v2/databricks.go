package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var databricks = SourceType[sifflet.DatabricksInformation]{
	Name:    "databricks",
	InfoKey: "databricksInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Databricks server host name",
			Required:    true,
		},
		"http_path": schema.StringAttribute{
			Description: "Databricks HTTP path",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "Databricks server port",
			Required:    true,
		},
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
