package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var airflowSource = sourceType{
	apiType:        "AIRFLOW",
	informationKey: "airflowInformation",
	information: mapper.Fields{
		"host": mapper.Attr(schema.StringAttribute{
			Description: "Airflow server hostname",
			Required:    true,
		}),
		"port": mapper.Attr(schema.Int32Attribute{
			Description: "Airflow server port",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
