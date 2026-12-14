package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var quickSight = SourceType[sifflet.QuicksightInformation]{
	Name:    "quicksight",
	InfoKey: "quicksightInformation",
	Attributes: map[string]schema.Attribute{
		"account_id": schema.StringAttribute{
			Description: "Your AWS account ID",
			Required:    true,
		},
		"aws_region": schema.StringAttribute{
			Description: "Your AWS region",
			Required:    true,
		},
		"role_arn": schema.StringAttribute{
			Description: "The ARN for your QuickSight role",
			Required:    true,
		},
		"schedule": scheduleAttribute,
	},
}
