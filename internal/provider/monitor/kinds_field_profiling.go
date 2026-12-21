package monitor

import (
	"terraform-provider-sifflet/internal/mapper"
	"terraform-provider-sifflet/internal/mapper/mapperutil"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Field profiling monitor kinds.

var distributionChangeKind = monitorKind{
	apiKind:     "DISTRIBUTION_CHANGE",
	description: "Monitors the number of rows of each category, a category being a combination of values of the given fields.",
	fields: mapperutil.WithFields(timeseriesFields(), mapper.Fields{
		"fields":                        fieldReferenceList(schema.ListNestedAttribute{Description: "Fields whose combined values are the categories of the distribution.", Required: true}),
		"alert_if_new_category":         mapperutil.OptionalBool("Whether a new category raises an anomaly.", true),
		"alert_if_category_disappeared": mapperutil.OptionalBool("Whether a category that disappeared raises an anomaly.", false),
		"threshold": threshold(map[string]mapper.Variant{
			"static":  staticThreshold,
			"dynamic": dynamicThreshold,
			"relative": {Value: "RELATIVE", Object: mapper.Object{
				Schema: schema.SingleNestedAttribute{Description: "An anomaly is raised when the variation of the number of rows of a category is strictly greater than `max`, in either direction."},
				Fields: mapper.Fields{
					"comparison_mode": comparisonModeAttribute,
					"max":             mapper.Attr(schema.Float64Attribute{Description: "Maximum variation of the number of rows of a category.", Required: true}),
				},
			}},
		}),
		"where_statement": monitoredWhereStatement,
	}),
}

var uniqueKind = monitorKind{
	apiKind:     "UNIQUE",
	description: "Checks that the combined values of the given fields are unique. It fails as soon as there is one duplicate, so it has no threshold.",
	fields: mapperutil.WithFields(timeseriesFields(), mapper.Fields{
		"fields":          fieldReferenceList(schema.ListNestedAttribute{Description: "Fields whose combined values must be unique.", Required: true}),
		"where_statement": monitoredWhereStatement,
		"group_by":        groupBy,
	}),
}

var referentialIntegritySide = mapper.Object{
	Fields: mapper.Fields{
		"dataset": datasetReference.node(schema.SingleNestedAttribute{Description: "Dataset of this side.", Required: true}),
		"columns": mapper.Attr(schema.ListAttribute{
			Description: "Columns of the dataset of this side, compared by position with the columns of the other side.",
			ElementType: types.StringType,
			Required:    true,
		}),
		"where_statement": whereStatement("SQL condition filtering the rows of this side, without the `WHERE` keyword."),
	},
}

func referentialIntegritySideAttribute(description string) mapper.Object {
	side := referentialIntegritySide
	side.Schema = schema.SingleNestedAttribute{Description: description, Required: true}
	return side
}

var referentialIntegrityKind = monitorKind{
	apiKind:     "REFERENTIAL_INTEGRITY",
	description: "Checks that the values of the left columns are found in the right columns, or the other way around. The time window, group by and partition apply to the left dataset.",
	fields: mapperutil.WithFields(timeseriesFields(), mapper.Fields{
		"threshold": defaultThreshold,
		"group_by":  groupBy,
		"match_type": mapper.Attr(schema.StringAttribute{
			Description: "`LEFT_ON_RIGHT`: the left values must be found in the right columns. `RIGHT_ON_LEFT`: the right values must be found in the left columns. `FULL`: both.",
			Required:    true,
		}),
		"left":  referentialIntegritySideAttribute("Left side of the check."),
		"right": referentialIntegritySideAttribute("Right side of the check."),
	}),
}

var valueListValidationKind = monitorKind{
	apiKind:     "VALUE_LIST_VALIDATION",
	description: "Monitors the values of a field which are not in a list of accepted values.",
	fields: mapperutil.WithFields(fieldMonitorFields(), mapper.Fields{
		"values": mapper.Attr(schema.ListAttribute{Description: "Accepted values of the field.", ElementType: types.StringType, Required: true}),
	}),
}

var duplicatesKind = monitorKind{
	apiKind:     "DUPLICATES",
	description: "Monitors the rows having the same values on the given fields.",
	fields: mapperutil.WithFields(timeseriesWithThresholdFields(), mapper.Fields{
		"fields": fieldReferenceList(schema.ListNestedAttribute{Description: "Fields whose combined values are checked for duplicates.", Required: true}),
	}),
}

var nullsKind = monitorKind{
	apiKind:     "NULLS",
	description: "Monitors the null values of a field.",
	fields: mapperutil.WithFields(fieldMonitorFields(), mapper.Fields{
		"null_values": mapperutil.OptionalString("Values counted as nulls: `NULL` (only NULL values), `NULL_AND_EMPTY` (NULL values and empty strings) or `NULL_EMPTY_AND_WHITESPACES` (NULL values, empty strings and strings made of whitespaces only).", "NULL"),
	}),
}

var valueRangeKind = monitorKind{
	apiKind:     "VALUE_RANGE",
	description: "Monitors the values of a field which are out of a range.",
	fields: mapperutil.WithFields(fieldMonitorFields(), mapper.Fields{
		"range": mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "Range of accepted values. At least one of `min` or `max` must be set.", Required: true},
			Fields: mapper.Fields{
				"min":              mapper.Attr(schema.Float64Attribute{Description: "Minimum accepted value.", Optional: true}),
				"max":              mapper.Attr(schema.Float64Attribute{Description: "Maximum accepted value.", Optional: true}),
				"is_min_inclusive": mapperutil.OptionalBool("Whether the minimum value is accepted. Can only be set with `min`.", false),
				"is_max_inclusive": mapperutil.OptionalBool("Whether the maximum value is accepted. Can only be set with `max`.", false),
			},
		},
	}),
}

// Format validation monitor kinds.

var isEmailKind = monitorKind{
	apiKind:     "IS_EMAIL",
	description: "Monitors the values of a field which are not valid email addresses.",
	fields:      fieldMonitorFields(),
}

var isPhoneNumberKind = monitorKind{
	apiKind:     "IS_PHONE_NUMBER",
	description: "Monitors the values of a field which are not valid phone numbers.",
	fields:      fieldMonitorFields(),
}

var isUuidKind = monitorKind{
	apiKind:     "IS_UUID",
	description: "Monitors the values of a field which are not valid UUIDs.",
	fields:      fieldMonitorFields(),
}

var matchesRegexKind = monitorKind{
	apiKind:     "MATCHES_REGEX",
	description: "Monitors the values of a field which do not match a regular expression.",
	fields: mapperutil.WithFields(fieldMonitorFields(), mapper.Fields{
		"regex": mapper.Attr(schema.StringAttribute{Description: "Regular expression the values of the field must match, in the syntax of the data source.", Required: true}),
	}),
}
