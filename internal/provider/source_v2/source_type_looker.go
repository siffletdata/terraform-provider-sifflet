package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var lookerSource = sourceType{
	apiType:        "LOOKER",
	informationKey: "lookerInformation",
	information: mapper.Fields{
		"git_connections": mapper.List{
			Schema: schema.ListNestedAttribute{
				Description:         "Configuration for the repositories storing LookML code. See https://docs.siffletdata.com/docs/looker for details. If you don't use LookML, pass an empty list.",
				MarkdownDescription: "Configuration for the repositories storing LookML code. See [the Sifflet documentation](https://docs.siffletdata.com/docs/looker) for details. If you don't use LookML, pass an empty list.",
				Required:            true,
			},
			Element: mapper.Object{Fields: mapper.Fields{
				"auth_type": mapper.Attr(schema.StringAttribute{
					Description: "Authentication type for the Git connection. Valid values are 'HTTP_AUTHORIZATION_HEADER', 'USER_PASSWORD' or 'SSH'. See the Sifflet docs for the meaning of each value.",
					Required:    true,
					Validators: []validator.String{
						stringvalidator.OneOf("HTTP_AUTHORIZATION_HEADER", "USER_PASSWORD", "SSH"),
					},
				}),
				"branch": mapper.Attr(schema.StringAttribute{
					Description: "Branch of the Git repository to use. If omitted, the default branch is used.",
					Optional:    true,
					Computed:    true,
					// If we don't send a branch, the API will set it to an empty string. To be consistent with the plan, we change nil values to empty strings.
					Default: stringdefault.StaticString(""),
				}),
				"secret_id": mapper.Attr(schema.StringAttribute{
					Description: "Secret (credential) ID to use for authentication. The secret contents must match the chosen authentication type: access token for 'HTTP_AUTHORIZATION_HEADER' or 'USER_PASSWORD', or private SSH key for 'SSH'. See the Sifflet docs for more details.",
					Required:    true,
				}),
				"url": mapper.Attr(schema.StringAttribute{
					Description: "URL of the Git repository containing the LookML code.",
					Required:    true,
				}),
			}},
		},
		"host": mapper.Attr(schema.StringAttribute{
			Description: "URL of the Looker API for your instance. If your Looker instance is hosted at https://mycompany.looker.com, the API URL is https://mycompany.looker.com/api/4.0",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
