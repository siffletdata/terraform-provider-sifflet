package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var redshiftSource = sourceType{
	apiType:        "REDSHIFT",
	informationKey: "redshiftInformation",
	information: mapper.Fields{
		"default_database": mapper.Attr(schema.StringAttribute{
			Description: "Name of a database of your Redshift cluster or workgroup. Sifflet connects to this database to list the other databases of the cluster or workgroup.",
			Required:    true,
		}),
		"host": mapper.Attr(schema.StringAttribute{
			Description: "Redshift server hostname",
			Required:    true,
		}),
		"port": mapper.Attr(schema.Int32Attribute{
			Description: "Redshift server port",
			Required:    true,
		}),
		"ssl": mapper.Attr(schema.BoolAttribute{
			Description: "Whether to use SSL to connect to your Redshift server",
			Optional:    true,
			Computed:    true,
			Default:     booldefault.StaticBool(true),
		}),
		"role_arn": mapper.Attr(schema.StringAttribute{
			Description: "ARN of the AWS IAM role Sifflet assumes to connect to Redshift (IAM authentication). Exactly one of `credentials` or `role_arn` must be set.",
			Optional:    true,
		}),
		"region": mapper.Attr(schema.StringAttribute{
			Description: "AWS region of the Redshift Serverless workgroup. Only used with IAM authentication, and required when `host` is not a standard Redshift Serverless hostname.",
			Optional:    true,
			Validators: []validator.String{
				stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("role_arn")),
			},
		}),
		"workgroup_name": mapper.Attr(schema.StringAttribute{
			Description: "Redshift Serverless workgroup name. Only used with IAM authentication, and required when `host` is not a standard Redshift Serverless hostname.",
			Optional:    true,
			Validators: []validator.String{
				stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("role_arn")),
			},
		}),
	},
	topLevel: mapper.Fields{
		"credentials": mapper.Attr(schema.StringAttribute{
			Description: "Name of the credentials used to connect to the source (password authentication). Exactly one of `credentials` or `role_arn` must be set.",
			Optional:    true,
			Validators: []validator.String{
				stringvalidator.ExactlyOneOf(path.MatchRelative().AtParent().AtName("role_arn")),
			},
			// The API keeps the existing credentials when they are omitted from an update: switching from
			// password authentication to IAM authentication requires sending an explicit `"credentials": null`.
		}, mapper.SendNull()),
		"schedule": scheduleAttribute,
	},
}
