package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type synapseParams struct {
	WithCredentials
	WithSchedule
	Host types.String `tfsdk:"host"`
	Port types.Int32  `tfsdk:"port"`
}

var synapse = SourceType[synapseParams]{
	Name:    "synapse",
	InfoKey: "synapseInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "Synapse server host name",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "Synapse server port",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p synapseParams) (any, diag.Diagnostics) {
		return sifflet.SynapseInformation{
			Host: p.Host.ValueString(),
			Port: p.Port.ValueInt32(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*synapseParams, diag.Diagnostics) {
		d := dto.PublicGetSynapseSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &synapseParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			Host:            types.StringValue(d.SynapseInformation.Host),
			Port:            types.Int32Value(d.SynapseInformation.Port),
		}, nil
	},
}
