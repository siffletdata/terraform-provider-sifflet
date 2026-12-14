package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type databricksParams struct {
	WithCredentials
	WithSchedule
	Host     types.String `tfsdk:"host"`
	HttpPath types.String `tfsdk:"http_path"`
	Port     types.Int32  `tfsdk:"port"`
}

var databricks = SourceType[databricksParams]{
	Name:    "databricks",
	InfoKey: "databricksInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Databricks server host name",
			Required:    true,
		},
		"http_path": schema.StringAttribute{
			Description: "Databricks HTTP path",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "Databricks server port",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p databricksParams) (any, diag.Diagnostics) {
		return sifflet.DatabricksInformation{
			Host:     p.Host.ValueString(),
			HttpPath: p.HttpPath.ValueString(),
			Port:     p.Port.ValueInt32(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*databricksParams, diag.Diagnostics) {
		d := dto.PublicGetDatabricksSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &databricksParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			Host:            types.StringValue(d.DatabricksInformation.Host),
			HttpPath:        types.StringValue(d.DatabricksInformation.HttpPath),
			Port:            types.Int32Value(d.DatabricksInformation.Port),
		}, nil
	},
}
