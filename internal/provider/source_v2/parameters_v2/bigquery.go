package parameters_v2

import (
	"context"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type bigQueryParams struct {
	WithCredentials
	WithSchedule
	ProjectId        types.String `tfsdk:"project_id"`
	BillingProjectId types.String `tfsdk:"billing_project_id"`
}

var bigQuery = SourceType[bigQueryParams]{
	Name:    "bigquery",
	InfoKey: "bigQueryInformation",
	Attributes: map[string]schema.Attribute{
		"project_id": schema.StringAttribute{
			Description: "GCP project ID containing the BigQuery dataset.",
			Required:    true,
		},
		"billing_project_id": schema.StringAttribute{
			Description: "GCP billing project ID",
			Optional:    true,
		},
	},
	ToInfo: func(_ context.Context, p bigQueryParams) (any, diag.Diagnostics) {
		return sifflet.BigQueryInformation{
			ProjectId:        p.ProjectId.ValueString(),
			BillingProjectId: p.BillingProjectId.ValueStringPointer(),
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*bigQueryParams, diag.Diagnostics) {
		d := dto.PublicGetBigQuerySourceV2Dto
		if d == nil {
			return nil, nil
		}
		return &bigQueryParams{
			WithCredentials:  WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:     WithSchedule{types.StringPointerValue(d.Schedule)},
			ProjectId:        types.StringValue(d.BigQueryInformation.ProjectId),
			BillingProjectId: types.StringPointerValue(d.BigQueryInformation.BillingProjectId),
		}, nil
	},
}
