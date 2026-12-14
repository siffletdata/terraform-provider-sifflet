package parameters_v2

import (
	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var powerBi = SourceType[sifflet.PowerBiInformation]{
	Name:    "power_bi",
	InfoKey: "powerBiInformation",
	Attributes: map[string]schema.Attribute{
		"client_id": schema.StringAttribute{
			Description: "Your Azure AD client ID",
			Required:    true,
		},
		"tenant_id": schema.StringAttribute{
			Description: "Your Azure AD tenant ID",
			Required:    true,
		},
		"credentials": credentialsAttribute,
		"schedule":    scheduleAttribute,
	},
}
