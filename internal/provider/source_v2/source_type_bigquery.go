package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var bigQuerySource = sourceType{
	apiType:        "BIGQUERY",
	informationKey: "bigQueryInformation",
	information: mapper.Fields{
		"project_id": mapper.Attr(schema.StringAttribute{
			Description: "GCP project ID containing the BigQuery dataset.",
			Required:    true,
		}),
		"billing_project_id": mapper.Attr(schema.StringAttribute{
			Description: "GCP billing project ID",
			Optional:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
