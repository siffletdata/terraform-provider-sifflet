package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var synapse = SourceType[sifflet.SynapseInformation]{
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
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
