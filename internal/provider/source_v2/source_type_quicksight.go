package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var quickSightSource = sourceType{
	apiType:        "QUICKSIGHT",
	informationKey: "quicksightInformation",
	information: mapper.Fields{
		"account_id": mapper.Attr(schema.StringAttribute{
			Description: "Your AWS account ID",
			Required:    true,
		}),
		"aws_region": mapper.Attr(schema.StringAttribute{
			Description: "Your AWS region",
			Required:    true,
		}),
		"role_arn": mapper.Attr(schema.StringAttribute{
			Description: "The ARN for your QuickSight role",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"schedule": scheduleAttribute,
	},
}
