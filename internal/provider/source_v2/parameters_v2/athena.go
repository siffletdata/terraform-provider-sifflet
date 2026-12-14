package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var athena = SourceType[sifflet.AthenaInformation]{
	Name:    "athena",
	InfoKey: "athenaInformation",
	Attributes: map[string]schema.Attribute{
		"datasource": schema.StringAttribute{
			Description: "Athena datasource name",
			Required:    true,
		},
		"region": schema.StringAttribute{
			Description: "AWS region in which the Athena instance is located",
			Required:    true,
		},
		"role_arn": schema.StringAttribute{
			Description: "AWS IAM role ARN to use for Athena queries",
			Required:    true,
		},
		"s3_output_location": schema.StringAttribute{
			Description: "The S3 location where Athena query results are stored. Leave it empty to use the workgroup's settings, for instance with Athena managed query results.",
			Optional:    true,
		},
		"vpc_url": schema.StringAttribute{
			Description: "VPC URL for Athena connection",
			Optional:    true,
		},
		"workgroup": schema.StringAttribute{
			Description: "Athena workgroup name",
			Required:    true,
		},
		"schedule": scheduleAttribute,
	},
}
