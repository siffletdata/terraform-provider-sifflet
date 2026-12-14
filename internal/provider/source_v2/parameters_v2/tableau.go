package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tableauParams struct {
	WithCredentials
	WithSchedule
	Host types.String `tfsdk:"host"`
	Site types.String `tfsdk:"site"`
}

var tableau = SourceType[tableauParams]{
	Name:    "tableau",
	InfoKey: "tableauInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Tableau Server hostname",
			Required:    true,
		},
		"site": schema.StringAttribute{
			Description: "Tableau Server site. Leave empty if your Tableau environment is using the Default Site.",
			Optional:    true,
			Computed:    true,
			// If we don't send a branch, the API will set it to an empty string. To be consistent with the plan, we change nil values to empty strings.
			Default: stringdefault.StaticString(""),
		},
	},
	ToInfo: func(_ context.Context, p tableauParams) (any, diag.Diagnostics) {
		return sifflet.TableauInformation{
			Host: p.Host.ValueString(),
			Site: p.Site.ValueString(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*tableauParams, diag.Diagnostics) {
		d := dto.PublicGetTableauSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &tableauParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			Host:            types.StringValue(d.TableauInformation.Host),
			Site:            types.StringValue(d.TableauInformation.Site),
		}, nil
	},
}
