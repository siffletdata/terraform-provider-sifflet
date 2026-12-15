package source_v2

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var powerBiSource = sourceType{
	apiType:        "POWER_BI",
	informationKey: "powerBiInformation",
	information: mapper.Fields{
		"client_id": mapper.Attr(schema.StringAttribute{
			Description: "Your Azure AD client ID",
			Required:    true,
		}),
		"tenant_id": mapper.Attr(schema.StringAttribute{
			Description: "Your Azure AD tenant ID",
			Required:    true,
		}),
	},
	topLevel: mapper.Fields{
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
