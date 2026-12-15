package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var synapseSource = sourceType{
	apiType:        "SYNAPSE",
	informationKey: "synapseInformation",
	information: mapper.Fields{
		"host": mapper.Attr(schema.StringAttribute{
			Description: "Synapse server host name",
			Required:    true,
		}),
		"port": mapper.Attr(schema.Int32Attribute{
			Description: "Synapse server port",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
