package source_v2

import (
	"maps"

	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// This file describes the "parameters" attribute of sifflet_source_v2, whose content depends on the source
// type (BigQuery, dbt, Airflow...). It's declared with the mapper package, which converts it to and from the
// API representation: there's no conversion code per source type.
//
// In Terraform, parameters holds one nested attribute per source type, and exactly one must be set:
//
//	parameters = {
//	  bigquery = {
//	    project_id  = "my-project"
//	    credentials = "my-credentials"
//	  }
//	}
//
// In the API, a source is a single JSON object. Its "type" field gives the source type, the settings
// specific to the type are in a nested object (e.g. "bigQueryInformation"), and a few settings are at the
// top level:
//
//	{
//	  "name": "my source",
//	  "type": "BIGQUERY",
//	  "bigQueryInformation": {"projectId": "my-project"},
//	  "credentials": "my-credentials"
//	}
//
// To add support for a new source type:
//   - create a file named after the source type (e.g. "source_type_bigquery.go") declaring a [sourceType];
//   - add it to [sourceTypes];
//   - add it to the unit tests in parameters_test.go and to the acceptance tests in source_v2_resource_test.go.

// sourceType describes the parameters of one type of source.
type sourceType struct {
	// apiType is the value of the "type" field of the source in the API, e.g. "BIGQUERY".
	apiType string

	// informationKey is the name of the JSON object holding the settings specific to this source type,
	// e.g. "bigQueryInformation".
	informationKey string

	// information are the attributes that the API expects inside the informationKey object.
	// Each attribute maps to the JSON field with the same name in camelCase.
	information mapper.Fields

	// topLevel are the attributes that the API expects at the top level of the source, next to its name:
	// in practice, "credentials" and "schedule", for the source types that have them.
	topLevel mapper.Fields
}

// variant returns the variant of the parameters union for this source type.
func (t sourceType) variant() mapper.Variant {
	fields := mapper.Fields{}
	for name, node := range t.information {
		fields[name] = mapper.With(node, mapper.Under(t.informationKey))
	}
	maps.Copy(fields, t.topLevel)
	return mapper.Variant{Value: t.apiType, Object: mapper.Object{Fields: fields}}
}

// sourceTypes are the supported source types, by name of their attribute in parameters.
var sourceTypes = map[string]sourceType{
	"airflow":    airflowSource,
	"athena":     athenaSource,
	"bigquery":   bigQuerySource,
	"databricks": databricksSource,
	"dbt":        dbtSource,
	"dbtcloud":   dbtCloudSource,
	"fivetran":   fivetranSource,
	"looker":     lookerSource,
	"mssql":      mssqlSource,
	"mysql":      mysqlSource,
	"oracle":     oracleSource,
	"postgresql": postgresqlSource,
	"power_bi":   powerBiSource,
	"quicksight": quickSightSource,
	"redshift":   redshiftSource,
	"snowflake":  snowflakeSource,
	"synapse":    synapseSource,
	"tableau":    tableauSource,
}

// parameters describes the "parameters" attribute.
var parameters = newParameters()

func newParameters() mapper.Union {
	variants := make(map[string]mapper.Variant, len(sourceTypes))
	for name, sourceType := range sourceTypes {
		variants[name] = sourceType.variant()
	}

	return mapper.Union{
		Schema: schema.SingleNestedAttribute{
			Description: "Connection parameters. Provide only one nested block depending on the source type.",
			Required:    true,
		},
		Discriminator:          "type",
		Variants:               variants,
		VariantNameAttribute:   "source_type",
		VariantNameDescription: "Source type (e.g bigquery, dbt, ...). This attribute is automatically set depending on which connection parameters are set.",
		// The API rejects a change of source type.
		RequiresReplaceOnVariantChange: true,
		// The fields of the source type are written directly in the JSON object of the source.
		Options: []mapper.Option{mapper.Inline()},
	}
}

// Attributes shared by most source types.
var (
	credentialsAttribute = mapper.Attr(schema.StringAttribute{
		Description: "Name of the credentials used to connect to the source.",
		Required:    true,
	})

	// The API keeps the existing schedule when it's omitted from an update: removing the schedule requires
	// sending an explicit `"schedule": null`.
	scheduleAttribute = mapper.Attr(schema.StringAttribute{
		Description: "Schedule for the source. Must be a valid cron expression. If empty, the source will only be refreshed when manually triggered.",
		Optional:    true,
	}, mapper.SendNull())
)
