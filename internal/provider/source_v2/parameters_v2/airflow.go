package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var airflow = SourceType[sifflet.AirflowInformation]{
	Name:    "airflow",
	InfoKey: "airflowInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Airflow server hostname",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "Airflow server port",
			Required:    true,
		},
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
