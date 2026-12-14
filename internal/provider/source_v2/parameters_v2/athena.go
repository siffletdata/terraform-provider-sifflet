package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type athenaParams struct {
	WithSchedule
	Datasource       types.String `tfsdk:"datasource"`
	Region           types.String `tfsdk:"region"`
	RoleArn          types.String `tfsdk:"role_arn"`
	S3OutputLocation types.String `tfsdk:"s3_output_location"`
	VpcUrl           types.String `tfsdk:"vpc_url"`
	Workgroup        types.String `tfsdk:"workgroup"`
}

var athena = SourceType[athenaParams]{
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
	},
	ToInfo: func(_ context.Context, p athenaParams) (any, diag.Diagnostics) {
		return sifflet.AthenaInformation{
			Datasource:       p.Datasource.ValueString(),
			Region:           p.Region.ValueString(),
			RoleArn:          p.RoleArn.ValueString(),
			S3OutputLocation: p.S3OutputLocation.ValueStringPointer(),
			VpcUrl:           p.VpcUrl.ValueStringPointer(),
			Workgroup:        p.Workgroup.ValueString(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*athenaParams, diag.Diagnostics) {
		d := dto.PublicGetAthenaSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &athenaParams{
			WithSchedule:     WithSchedule{types.StringPointerValue(d.Schedule)},
			Datasource:       types.StringValue(d.AthenaInformation.Datasource),
			Region:           types.StringValue(d.AthenaInformation.Region),
			RoleArn:          types.StringValue(d.AthenaInformation.RoleArn),
			S3OutputLocation: types.StringPointerValue(d.AthenaInformation.S3OutputLocation),
			VpcUrl:           types.StringPointerValue(d.AthenaInformation.VpcUrl),
			Workgroup:        types.StringValue(d.AthenaInformation.Workgroup),
		}, nil
	},
}
