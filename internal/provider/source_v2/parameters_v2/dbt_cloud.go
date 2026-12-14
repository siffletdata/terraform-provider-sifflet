package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type dbtCloudParams struct {
	WithCredentials
	WithSchedule
	AccountId types.String `tfsdk:"account_id"`
	BaseUrl   types.String `tfsdk:"base_url"`
}

var dbtCloud = SourceType[dbtCloudParams]{
	Name:    "dbtcloud",
	InfoKey: "dbtCloudInformation",
	Attributes: map[string]schema.Attribute{
		"account_id": schema.StringAttribute{
			Description: "Your dbt Cloud account ID",
			Required:    true,
		},
		"base_url": schema.StringAttribute{
			Description: "Your dbt Cloud base URL",
			Required:    true,
		},
	},
	ToInfo: func(_ context.Context, p dbtCloudParams) (any, diag.Diagnostics) {
		return sifflet.DbtCloudInformation{
			AccountId: p.AccountId.ValueString(),
			BaseUrl:   p.BaseUrl.ValueString(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*dbtCloudParams, diag.Diagnostics) {
		d := dto.PublicGetDbtCloudSourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &dbtCloudParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			AccountId:       types.StringValue(d.DbtCloudInformation.AccountId),
			BaseUrl:         types.StringValue(d.DbtCloudInformation.BaseUrl),
		}, nil
	},
}
