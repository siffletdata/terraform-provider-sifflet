package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type redshiftParams struct {
	WithCredentials
	WithSchedule
	DefaultDatabase types.String `tfsdk:"default_database"`
	Host            types.String `tfsdk:"host"`
	Port            types.Int32  `tfsdk:"port"`
	Ssl             types.Bool   `tfsdk:"ssl"`
	RoleArn         types.String `tfsdk:"role_arn"`
	Region          types.String `tfsdk:"region"`
	WorkgroupName   types.String `tfsdk:"workgroup_name"`
}

var redshift = SourceType[redshiftParams]{
	Name:    "redshift",
	InfoKey: "redshiftInformation",
	Attributes: map[string]schema.Attribute{
		"default_database": schema.StringAttribute{
			Description: "Name of a database of your Redshift cluster or workgroup. Sifflet connects to this database to list the other databases of the cluster or workgroup.",
			Required:    true,
		},
		"host": schema.StringAttribute{
			Description: "Redshift server hostname",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "Redshift server port",
			Required:    true,
		},
		"ssl": schema.BoolAttribute{
			Description: "Whether to use SSL to connect to your Redshift server",
			Optional:    true,
			Computed:    true,
			Default:     booldefault.StaticBool(true),
		},
		// Overrides the default credentials attribute: Redshift also supports IAM authentication, without credentials.
		"credentials": schema.StringAttribute{
			Description: "Name of the credentials used to connect to the source (password authentication). Exactly one of `credentials` or `role_arn` must be set.",
			Optional:    true,
			Validators: []validator.String{
				stringvalidator.ExactlyOneOf(path.MatchRelative().AtParent().AtName("role_arn")),
			},
		},
		"role_arn": schema.StringAttribute{
			Description: "ARN of the AWS IAM role Sifflet assumes to connect to Redshift (IAM authentication). Exactly one of `credentials` or `role_arn` must be set.",
			Optional:    true,
		},
		"region": schema.StringAttribute{
			Description: "AWS region of the Redshift Serverless workgroup. Only used with IAM authentication, and required when `host` is not a standard Redshift Serverless hostname.",
			Optional:    true,
			Validators: []validator.String{
				stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("role_arn")),
			},
		},
		"workgroup_name": schema.StringAttribute{
			Description: "Redshift Serverless workgroup name. Only used with IAM authentication, and required when `host` is not a standard Redshift Serverless hostname.",
			Optional:    true,
			Validators: []validator.String{
				stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("role_arn")),
			},
		},
	},
	ToInfo: func(_ context.Context, p redshiftParams) (any, diag.Diagnostics) {
		return sifflet.RedshiftInformation{
			DefaultDatabase: p.DefaultDatabase.ValueString(),
			Host:            p.Host.ValueString(),
			Port:            p.Port.ValueInt32(),
			Ssl:             p.Ssl.ValueBool(),
			RoleArn:         p.RoleArn.ValueStringPointer(),
			Region:          p.Region.ValueStringPointer(),
			WorkgroupName:   p.WorkgroupName.ValueStringPointer(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*redshiftParams, diag.Diagnostics) {
		d := dto.PublicGetRedshiftSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &redshiftParams{
			WithCredentials: WithCredentials{types.StringPointerValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			DefaultDatabase: types.StringValue(d.RedshiftInformation.DefaultDatabase),
			Host:            types.StringValue(d.RedshiftInformation.Host),
			Port:            types.Int32Value(d.RedshiftInformation.Port),
			Ssl:             types.BoolValue(d.RedshiftInformation.Ssl),
			RoleArn:         types.StringPointerValue(d.RedshiftInformation.RoleArn),
			Region:          types.StringPointerValue(d.RedshiftInformation.Region),
			WorkgroupName:   types.StringPointerValue(d.RedshiftInformation.WorkgroupName),
		}, nil
	},
}
