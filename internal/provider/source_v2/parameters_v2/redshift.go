package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var redshift = SourceType[sifflet.RedshiftInformation]{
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
		// Unlike credentialsAttribute, optional: Redshift also supports IAM authentication, without credentials.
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
		"schedule": scheduleAttribute,
	},
}
