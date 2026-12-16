package monitor

import (
	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// This file describes the "parameters" attribute of sifflet_monitor, whose content depends on the kind of the
// monitor (volume, freshness, nulls...). It's declared with the mapper package, which converts it to and from
// the API representation: there's no conversion code per monitor kind.
//
// In Terraform, parameters holds one nested attribute per monitor kind, and exactly one must be set. The
// thresholds, time windows, metrics... that are themselves polymorphic follow the same pattern:
//
//	parameters = {
//	  nulls = {
//	    field     = { dataset = { uri = "..." }, column = "email" }
//	    threshold = { static = { max = 10 } }
//	  }
//	}
//
// In the API, the parameters are a JSON object whose "kind" field gives the monitor kind, next to the
// parameters of this kind:
//
//	"parameters": {
//	  "kind": "NULLS",
//	  "field": {"dataset": {"uri": "..."}, "column": "email"},
//	  "threshold": {"kind": "STATIC", "max": 10}
//	}
//
// To add support for a new monitor kind:
//   - declare a [monitorKind] in one of the kinds_*.go files (grouped like the monitor templates in the UI);
//   - add it to [monitorKinds];
//   - add an example to the unit tests in parameters_test.go, and to the acceptance tests if possible.

// monitorKind describes the parameters of one kind of monitor.
type monitorKind struct {
	// apiKind is the value of the "kind" field of the parameters in the API, e.g. "VOLUME".
	apiKind string

	description string

	// fields are the parameters of this kind. Each attribute maps to the JSON field with the same name in
	// camelCase.
	fields mapper.Fields
}

func (k monitorKind) variant() mapper.Variant {
	return mapper.Variant{Value: k.apiKind, Object: mapper.Object{
		Schema: schema.SingleNestedAttribute{Description: k.description},
		Fields: k.fields,
	}}
}

// monitorKinds are the supported monitor kinds, by name of their attribute in parameters.
// DBT monitors are left out: they're created by the dbt integration, and can't be created through the API.
var monitorKinds = map[string]monitorKind{
	// Table-level monitors
	"volume":                    volumeKind,
	"row_level_duplicates":      rowLevelDuplicatesKind,
	"freshness":                 freshnessKind,
	"schema_change":             schemaChangeKind,
	"freshness_update_time_gap": freshnessUpdateTimeGapKind,
	// Metrics
	"metrics":            metricsKind,
	"correlated_metrics": correlatedMetricsKind,
	"custom_metrics":     customMetricsKind,
	// Field profiling
	"distribution_change":   distributionChangeKind,
	"unique":                uniqueKind,
	"referential_integrity": referentialIntegrityKind,
	"value_list_validation": valueListValidationKind,
	"duplicates":            duplicatesKind,
	"nulls":                 nullsKind,
	"value_range":           valueRangeKind,
	// Format validation
	"is_email":        isEmailKind,
	"is_phone_number": isPhoneNumberKind,
	"is_uuid":         isUuidKind,
	"matches_regex":   matchesRegexKind,
	// Custom
	"no_code_conditions": noCodeConditionsKind,
	"sql_condition":      sqlConditionKind,
	"sql_query":          sqlQueryKind,
}

// parameters describes the "parameters" attribute.
var parameters = newParameters()

func newParameters() mapper.Union {
	variants := make(map[string]mapper.Variant, len(monitorKinds))
	for name, kind := range monitorKinds {
		variants[name] = kind.variant()
	}
	return mapper.Union{
		Schema: schema.SingleNestedAttribute{
			Description: "Parameters of the monitor. Provide exactly one nested attribute, named after the kind of the monitor.",
			Required:    true,
		},
		Discriminator:          "kind",
		Variants:               variants,
		VariantNameAttribute:   "kind",
		VariantNameDescription: "Kind of the monitor (e.g. volume, nulls...). This attribute is automatically set depending on which nested attribute is set.",
		// The API rejects a change of monitor kind.
		RequiresReplaceOnVariantChange: true,
	}
}
