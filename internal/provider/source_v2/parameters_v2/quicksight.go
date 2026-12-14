package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type quickSightParams struct {
	WithSchedule
	AccountId types.String `tfsdk:"account_id"`
	AwsRegion types.String `tfsdk:"aws_region"`
	RoleArn   types.String `tfsdk:"role_arn"`
}

var quickSight = SourceType[quickSightParams]{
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
	},
	ToInfo: func(_ context.Context, p quickSightParams) (any, diag.Diagnostics) {
		return sifflet.QuicksightInformation{
			AccountId: p.AccountId.ValueString(),
			AwsRegion: p.AwsRegion.ValueString(),
			RoleArn:   p.RoleArn.ValueString(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*quickSightParams, diag.Diagnostics) {
		d := dto.PublicGetQuicksightSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &quickSightParams{
			WithSchedule: WithSchedule{types.StringPointerValue(d.Schedule)},
			AccountId:    types.StringValue(d.QuicksightInformation.AccountId),
			AwsRegion:    types.StringValue(d.QuicksightInformation.AwsRegion),
			RoleArn:      types.StringValue(d.QuicksightInformation.RoleArn),
		}, nil
	},
}
