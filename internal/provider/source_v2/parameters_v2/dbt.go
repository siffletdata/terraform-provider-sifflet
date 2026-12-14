package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type dbtParams struct {
	ProjectName types.String `tfsdk:"project_name"`
	Target      types.String `tfsdk:"target"`
}

var dbt = SourceType[dbtParams]{
	Name:    "dbt",
	InfoKey: "dbtInformation",
	Attributes: map[string]schema.Attribute{
		"project_name": schema.StringAttribute{
			Description: "Your dbt project name (the 'name' value in your dbt_project.yml file)",
			Required:    true,
		},
		"target": schema.StringAttribute{
			Description: "Your dbt target name (the 'target' value in your profiles.yml file)",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p dbtParams) (any, diag.Diagnostics) {
		return sifflet.DbtInformation{
			ProjectName: p.ProjectName.ValueString(),
			Target:      p.Target.ValueString(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*dbtParams, diag.Diagnostics) {
		d := dto.PublicGetDbtSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &dbtParams{
			ProjectName: types.StringValue(d.DbtInformation.ProjectName),
			Target:      types.StringValue(d.DbtInformation.Target),
		}, nil
	},
}
