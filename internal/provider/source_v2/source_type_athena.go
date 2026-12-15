package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var athenaSource = sourceType{
	apiType:        "ATHENA",
	informationKey: "athenaInformation",
	information: mapper.Fields{
		"datasource": mapper.Attr(schema.StringAttribute{
			Description: "Athena datasource name",
			Required:    true,
		}),
		"region": mapper.Attr(schema.StringAttribute{
			Description: "AWS region in which the Athena instance is located",
			Required:    true,
		}),
		"role_arn": mapper.Attr(schema.StringAttribute{
			Description: "AWS IAM role ARN to use for Athena queries",
			Required:    true,
		}),
		"s3_output_location": mapper.Attr(schema.StringAttribute{
			Description: "The S3 location where Athena query results are stored. Leave it empty to use the workgroup's settings, for instance with Athena managed query results.",
			Optional:    true,
		}),
		"vpc_url": mapper.Attr(schema.StringAttribute{
			Description: "VPC URL for Athena connection",
			Optional:    true,
		}),
		"workgroup": mapper.Attr(schema.StringAttribute{
			Description: "Athena workgroup name",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"schedule": scheduleAttribute,
	},
}
