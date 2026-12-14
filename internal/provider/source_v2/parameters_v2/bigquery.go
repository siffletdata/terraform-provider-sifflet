package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var bigQuery = SourceType[sifflet.BigQueryInformation]{
	Name:    "bigquery",
	InfoKey: "bigQueryInformation",
	Attributes: map[string]schema.Attribute{
		"project_id": schema.StringAttribute{
			Description: "GCP project ID containing the BigQuery dataset.",
			Required:    true,
		},
		"billing_project_id": schema.StringAttribute{
			Description: "GCP billing project ID",
			Optional:    true,
		},
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
