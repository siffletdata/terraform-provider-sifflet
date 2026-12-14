package parameters_v2

import (
	"context"
	"fmt"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type mysqlParams struct {
	WithCredentials
	WithSchedule
	Host            types.String `tfsdk:"host"`
	Database        types.String `tfsdk:"database"`
	Port            types.Int32  `tfsdk:"port"`
	MysqlTlsVersion types.String `tfsdk:"mysql_tls_version"`
}

var mysql = SourceType[mysqlParams]{
	Name:    "mysql",
	InfoKey: "mysqlInformation",
	Attributes: map[string]schema.Attribute{
		"host": schema.StringAttribute{
			Description: "MySQL server hostname",
			Required:    true,
		},
		"database": schema.StringAttribute{
			Description: "Database name",
			Required:    true,
		},
		"port": schema.Int32Attribute{
			Description: "MySQL server port",
			Required:    true,
		},
		"mysql_tls_version": schema.StringAttribute{
			Description: "TLS version to use for MySQL connection. One of TLS_V_1_2 or TLS_V_1_3.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.OneOf("TLS_V_1_2", "TLS_V_1_3"),
			},
		},
	},
	ToInfo: func(_ context.Context, p mysqlParams) (any, diag.Diagnostics) {
		mysqlTlsVersion, err := parseMysqlTlsVersion(p.MysqlTlsVersion.ValueString())
		if err != nil {
			return nil, diag.Diagnostics{diag.NewErrorDiagnostic("Unable to create source", err.Error())}
		}
		return sifflet.MysqlInformation{
			Host:            p.Host.ValueString(),
			Database:        p.Database.ValueString(),
			Port:            p.Port.ValueInt32(),
			MysqlTlsVersion: mysqlTlsVersion,
		}, nil
	},
	FromDto: func(_ context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*mysqlParams, diag.Diagnostics) {
		d := dto.PublicGetMysqlSourceV2Dto
		if d == nil {
			return nil, nil
		}
		mysqlTlsVersion, err := mysqlTlsVersionToString(d.MysqlInformation.MysqlTlsVersion)
		if err != nil {
			return nil, diag.Diagnostics{diag.NewErrorDiagnostic("Cannot read Mysql source", err.Error())}
		}
		return &mysqlParams{
			WithCredentials: WithCredentials{types.StringValue(d.Credentials)},
			WithSchedule:    WithSchedule{types.StringPointerValue(d.Schedule)},
			Host:            types.StringValue(d.MysqlInformation.Host),
			Database:        types.StringValue(d.MysqlInformation.Database),
			Port:            types.Int32Value(d.MysqlInformation.Port),
			MysqlTlsVersion: types.StringValue(mysqlTlsVersion),
		}, nil
	},
}

func parseMysqlTlsVersion(v string) (sifflet.MysqlInformationMysqlTlsVersion, error) {
	switch v {
	case "TLS_V_1_2":
		return sifflet.MysqlInformationMysqlTlsVersionTLSV12, nil
	case "TLS_V_1_3":
		return sifflet.MysqlInformationMysqlTlsVersionTLSV13, nil
	default:
		return "", fmt.Errorf("unsupported value for MySQL TLS version: %s", v)
	}
}

func mysqlTlsVersionToString(v sifflet.MysqlInformationMysqlTlsVersion) (string, error) {
	switch v {
	case sifflet.MysqlInformationMysqlTlsVersionTLSV12:
		return "TLS_V_1_2", nil
	case sifflet.MysqlInformationMysqlTlsVersionTLSV13:
		return "TLS_V_1_3", nil
	default:
		return "", fmt.Errorf("unsupported value for MySQL TLS version: %s", v)
	}
}
