package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type airflowParams struct {
	WithCredentials
	WithSchedule
	Host types.String `tfsdk:"host"`
	Port types.Int32  `tfsdk:"port"`
}

var airflow = SourceType[airflowParams]{
	Name:    "airflow",
	InfoKey: "airflowInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Airflow server hostname",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "Airflow server port",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p airflowParams) (any, diag.Diagnostics) {
		return sifflet.AirflowInformation{
			Host: p.Host.ValueString(),
			Port: p.Port.ValueInt32(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*airflowParams, diag.Diagnostics) {
		d := dto.PublicGetAirflowSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &airflowParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			Host:            types.StringValue(d.AirflowInformation.Host),
			Port:            types.Int32Value(d.AirflowInformation.Port),
		}, nil
	},
}
