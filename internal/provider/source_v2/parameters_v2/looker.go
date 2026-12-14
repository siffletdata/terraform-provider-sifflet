package parameters_v2

import (
	"context"
	"fmt"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type lookerParams struct {
	WithCredentials
	WithSchedule
	// A Go slice can't hold an unknown list, but the registry only loads the parameters to send them to the API,
	// once they are all known.
	GitConnections []gitConnection `tfsdk:"git_connections"`
	Host           types.String    `tfsdk:"host"`
}

type gitConnection struct {
	AuthType types.String `tfsdk:"auth_type"`
	Branch   types.String `tfsdk:"branch"`
	SecretId types.String `tfsdk:"secret_id"`
	Url      types.String `tfsdk:"url"`
}

var looker = SourceType[lookerParams]{
	Name:    "looker",
	InfoKey: "lookerInformation",
	Attributes: map[string]schema.Attribute{
		"git_connections": schema.ListNestedAttribute{
			Description:         "Configuration for the repositories storing LookML code. See https://docs.siffletdata.com/docs/looker for details. If you don't use LookML, pass an empty list.",
			MarkdownDescription: "Configuration for the repositories storing LookML code. See [the Sifflet documentation](https://docs.siffletdata.com/docs/looker) for details. If you don't use LookML, pass an empty list.",
			Required:            true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"auth_type": schema.StringAttribute{
						Description: "Authentication type for the Git connection. Valid values are 'HTTP_AUTHORIZATION_HEADER', 'USER_PASSWORD' or 'SSH'. See the Sifflet docs for the meaning of each value.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("HTTP_AUTHORIZATION_HEADER", "USER_PASSWORD", "SSH"),
						},
					},
					"branch": schema.StringAttribute{
						Description: "Branch of the Git repository to use. If omitted, the default branch is used.",
						Optional:    true,
						Computed:    true,
						// If we don't send a branch, the API will set it to an empty string. To be consistent with the plan, we change nil values to empty strings.
						Default: stringdefault.StaticString(""),
					},
					"secret_id": schema.StringAttribute{
						Description: "Secret (credential) ID to use for authentication. The secret contents must match the chosen authentication type: access token for 'HTTP_AUTHORIZATION_HEADER' or 'USER_PASSWORD', or private SSH key for 'SSH'. See the Sifflet docs for more details.",
						Required:    true,
					},
					"url": schema.StringAttribute{
						Description: "URL of the Git repository containing the LookML code.",
						Required:    true,
					},
				},
			},
		},
		"host": schema.StringAttribute{
			Description: "URL of the Looker API for your instance. If your Looker instance is hosted at https://mycompany.looker.com, the API URL is https://mycompany.looker.com/api/4.0",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p lookerParams) (any, diag.Diagnostics) {
		gitConnections := make([]sifflet.GitConnection, len(p.GitConnections))
		for i, c := range p.GitConnections {
			authType, err := parseGitConnectionAuthType(c.AuthType.ValueString())
			if err != nil {
				return nil, diag.Diagnostics{diag.NewErrorDiagnostic("Unable to create Looker source", err.Error())}
			}
			gitConnections[i] = sifflet.GitConnection{
				AuthType: authType,
				Branch:   c.Branch.ValueStringPointer(),
				SecretId: c.SecretId.ValueString(),
				Url:      c.Url.ValueString(),
			}
		}
		return sifflet.LookerInformation{
			GitConnections: &gitConnections,
			Host:           p.Host.ValueString(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*lookerParams, diag.Diagnostics) {
		d := dto.PublicGetLookerSourceV2Dto
		if d == nil {
			return nil, nil
		}
		// The API omits gitConnections when there are none: they are then read as null.
		var gitConnections []gitConnection
		if d.LookerInformation.GitConnections != nil {
			gitConnections = make([]gitConnection, len(*d.LookerInformation.GitConnections))
			for i, c := range *d.LookerInformation.GitConnections {
				authType, err := gitConnectionAuthTypeToString(c.AuthType)
				if err != nil {
					return nil, diag.Diagnostics{diag.NewErrorDiagnostic("Unable to read Looker source", err.Error())}
				}
				gitConnections[i] = gitConnection{
					AuthType: types.StringValue(authType),
					Branch:   types.StringPointerValue(c.Branch),
					SecretId: types.StringValue(c.SecretId),
					Url:      types.StringValue(c.Url),
				}
			}
		}
		return &lookerParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			GitConnections:  gitConnections,
			Host:            types.StringValue(d.LookerInformation.Host),
		}, nil
	},
}

func parseGitConnectionAuthType(s string) (sifflet.GitConnectionAuthType, error) {
	switch s {
	case "HTTP_AUTHORIZATION_HEADER":
		return sifflet.HTTPAUTHORIZATIONHEADER, nil
	case "USER_PASSWORD":
		return sifflet.USERPASSWORD, nil
	case "SSH":
		return sifflet.SSH, nil
	default:
		return sifflet.GitConnectionAuthType(""), fmt.Errorf("invalid Git connection auth type: %s", s)
	}
}

func gitConnectionAuthTypeToString(t sifflet.GitConnectionAuthType) (string, error) {
	switch t {
	case sifflet.HTTPAUTHORIZATIONHEADER:
		return "HTTP_AUTHORIZATION_HEADER", nil
	case sifflet.USERPASSWORD:
		return "USER_PASSWORD", nil
	case sifflet.SSH:
		return "SSH", nil
	default:
		return "", fmt.Errorf("invalid Git connection auth type: %s", t)
	}
}
