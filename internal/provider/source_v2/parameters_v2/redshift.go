package parameters_v2

import (
	"context"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type RedshiftParametersModel struct {
	DefaultDatabase types.String `tfsdk:"default_database"`
	Host            types.String `tfsdk:"host"`
	Port            types.Int32  `tfsdk:"port"`
	Ssl             types.Bool   `tfsdk:"ssl"`
	Credentials     types.String `tfsdk:"credentials"`
	RoleArn         types.String `tfsdk:"role_arn"`
	Region          types.String `tfsdk:"region"`
	WorkgroupName   types.String `tfsdk:"workgroup_name"`
	Schedule        types.String `tfsdk:"schedule"`
}

// redshiftUpdateDto always serializes credentials, even when null. The API keeps the existing
// secret when credentials is omitted from an update, so switching from password authentication
// to IAM authentication requires sending an explicit `"credentials": null`.
type redshiftUpdateDto struct {
	sifflet.PublicUpdateRedshiftSourceV2Dto
	Credentials *string `json:"credentials"`
}

func (m RedshiftParametersModel) SchemaSourceType() string {
	return "redshift"
}

func (m RedshiftParametersModel) TerraformSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional: true,
		Attributes: map[string]schema.Attribute{
			"default_database": schema.StringAttribute{
				Description: "Name of a database of your Redshift cluster or workgroup. Sifflet connects to this database to list the other databases of the cluster or workgroup.",
				Required:    true,
			},
			"host": schema.StringAttribute{
				Description: "Redshift server hostname",
				Required:    true,
			},
			"port": schema.Int32Attribute{
				Description: "Redshift server port",
				Required:    true,
			},
			"ssl": schema.BoolAttribute{
				Description: "Whether to use SSL to connect to your Redshift server",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"credentials": schema.StringAttribute{
				Description: "Name of the credentials used to connect to the source (password authentication). Exactly one of `credentials` or `role_arn` must be set.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(path.MatchRelative().AtParent().AtName("role_arn")),
				},
			},
			"role_arn": schema.StringAttribute{
				Description: "ARN of the AWS IAM role Sifflet assumes to connect to Redshift (IAM authentication). Exactly one of `credentials` or `role_arn` must be set.",
				Optional:    true,
			},
			"region": schema.StringAttribute{
				Description: "AWS region of the Redshift Serverless workgroup. Only used with IAM authentication, and required when `host` is not a standard Redshift Serverless hostname.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("role_arn")),
				},
			},
			"workgroup_name": schema.StringAttribute{
				Description: "Redshift Serverless workgroup name. Only used with IAM authentication, and required when `host` is not a standard Redshift Serverless hostname.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("role_arn")),
				},
			},
			"schedule": schema.StringAttribute{
				Description: "Schedule for the source. Must be a valid cron expression. If empty, the source will only be refreshed when manually triggered.",
				Optional:    true,
			},
		},
	}
}

func (m RedshiftParametersModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"default_database": types.StringType,
		"host":             types.StringType,
		"port":             types.Int32Type,
		"ssl":              types.BoolType,
		"credentials":      types.StringType,
		"role_arn":         types.StringType,
		"region":           types.StringType,
		"workgroup_name":   types.StringType,
		"schedule":         types.StringType,
	}
}

func (m RedshiftParametersModel) AsParametersModel(ctx context.Context) (ParametersModel, diag.Diagnostics) {
	redshiftParams, diags := types.ObjectValueFrom(ctx, m.AttributeTypes(), m)
	if diags.HasError() {
		return ParametersModel{}, diags
	}
	o := NewParametersModel()
	o.Redshift = redshiftParams
	return o, diag.Diagnostics{}
}

func (m RedshiftParametersModel) ToCreateDto(ctx context.Context, name string) (sifflet.PublicCreateSourceV2JSONBody, diag.Diagnostics) {
	redshiftInformation := sifflet.RedshiftInformation{
		DefaultDatabase: m.DefaultDatabase.ValueString(),
		Host:            m.Host.ValueString(),
		Port:            m.Port.ValueInt32(),
		Ssl:             m.Ssl.ValueBool(),
		RoleArn:         m.RoleArn.ValueStringPointer(),
		Region:          m.Region.ValueStringPointer(),
		WorkgroupName:   m.WorkgroupName.ValueStringPointer(),
	}

	redshiftCreateDto := &sifflet.PublicCreateRedshiftSourceV2Dto{
		Name:                name,
		Type:                sifflet.PublicCreateRedshiftSourceV2DtoTypeREDSHIFT,
		RedshiftInformation: redshiftInformation,
		Credentials:         m.Credentials.ValueStringPointer(),
		Schedule:            m.Schedule.ValueStringPointer(),
	}

	var createSourceJsonBody sifflet.PublicCreateSourceV2JSONBody
	err := createSourceJsonBody.FromAny(redshiftCreateDto)
	if err != nil {
		return sifflet.PublicCreateSourceV2JSONBody{}, tfutils.ErrToDiags("Cannot create Redshift source", err)
	}

	return createSourceJsonBody, diag.Diagnostics{}
}

func (m RedshiftParametersModel) ToUpdateDto(ctx context.Context, name string) (sifflet.PublicEditSourceV2JSONBody, diag.Diagnostics) {
	redshiftInformation := sifflet.RedshiftInformation{
		DefaultDatabase: m.DefaultDatabase.ValueString(),
		Host:            m.Host.ValueString(),
		Port:            m.Port.ValueInt32(),
		Ssl:             m.Ssl.ValueBool(),
		RoleArn:         m.RoleArn.ValueStringPointer(),
		Region:          m.Region.ValueStringPointer(),
		WorkgroupName:   m.WorkgroupName.ValueStringPointer(),
	}

	updateDto := &redshiftUpdateDto{
		PublicUpdateRedshiftSourceV2Dto: sifflet.PublicUpdateRedshiftSourceV2Dto{
			Name:                &name,
			Type:                sifflet.PublicUpdateRedshiftSourceV2DtoTypeREDSHIFT,
			RedshiftInformation: redshiftInformation,
			Schedule:            m.Schedule.ValueStringPointer(),
		},
		Credentials: m.Credentials.ValueStringPointer(),
	}

	var editSourceJsonBody sifflet.PublicEditSourceV2JSONBody
	err := editSourceJsonBody.FromAny(updateDto)
	if err != nil {
		return sifflet.PublicEditSourceV2JSONBody{}, tfutils.ErrToDiags("Cannot update Redshift source", err)
	}

	return editSourceJsonBody, diag.Diagnostics{}
}

func (m *RedshiftParametersModel) ModelFromDto(ctx context.Context, d sifflet.SiffletPublicGetSourceV2Dto) diag.Diagnostics {
	redshiftDto := d.PublicGetRedshiftSourceV2Dto
	if redshiftDto == nil {
		return diag.Diagnostics{diag.NewErrorDiagnostic("Cannot read Redshift source", "Source does not contain Redshift params but was interpreted as a Redshift source")}
	}

	m.DefaultDatabase = types.StringValue(redshiftDto.RedshiftInformation.DefaultDatabase)
	m.Host = types.StringValue(redshiftDto.RedshiftInformation.Host)
	m.Port = types.Int32Value(redshiftDto.RedshiftInformation.Port)
	m.Ssl = types.BoolValue(redshiftDto.RedshiftInformation.Ssl)
	m.Credentials = types.StringPointerValue(redshiftDto.Credentials)
	m.RoleArn = types.StringPointerValue(redshiftDto.RedshiftInformation.RoleArn)
	m.Region = types.StringPointerValue(redshiftDto.RedshiftInformation.Region)
	m.WorkgroupName = types.StringPointerValue(redshiftDto.RedshiftInformation.WorkgroupName)
	m.Schedule = types.StringPointerValue(redshiftDto.Schedule)
	return diag.Diagnostics{}
}
