package monitor

import (
	"terraform-provider-sifflet/internal/mapper"
	"terraform-provider-sifflet/internal/mapper/mapperutil"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// This file describes the attributes shared by several monitor kinds: thresholds, time windows, group by,
// partitions...

// --- Thresholds ---

var (
	staticThreshold = mapper.Variant{Value: "STATIC", Object: mapper.Object{
		Schema: schema.SingleNestedAttribute{Description: "Static threshold: an anomaly is raised when the value is out of the bounds. At least one of `min` or `max` must be set."},
		Fields: boundsFields(),
	}}

	dynamicThreshold = mapper.Variant{Value: "DYNAMIC", Object: mapper.Object{
		Schema: schema.SingleNestedAttribute{Description: "Dynamic threshold: Sifflet learns the expected values from the history of the monitored data."},
		Fields: mapper.Fields{
			"value_mode":  valueModeAttribute,
			"sensitivity": mapperutil.OptionalInt("Sensitivity, from 0 (least sensitive) to 100 (most sensitive).", 25),
			"bounds":      mapperutil.OptionalString("Which bounds of the expected range raise an anomaly: `MIN_AND_MAX`, `MIN_ONLY` or `MAX_ONLY`.", "MIN_AND_MAX"),
		},
	}}

	relativeThreshold = mapper.Variant{Value: "RELATIVE", Object: mapper.Object{
		Schema: schema.SingleNestedAttribute{Description: "Relative threshold: an anomaly is raised when the variation of the value since the previous period is out of the bounds. At least one of `min` or `max` must be set."},
		Fields: mapperutil.WithFields(boundsFields(), mapper.Fields{
			"comparison_mode": comparisonModeAttribute,
		}),
	}}

	exactThreshold = mapper.Variant{Value: "EXACT", Object: mapper.Object{
		Schema: schema.SingleNestedAttribute{Description: "The compared metrics must be equal."},
	}}

	valueModeAttribute      = mapperutil.OptionalString("Whether the threshold applies to a number of rows (`COUNT`) or to a percentage of the rows (`PERCENTAGE`). Not all monitor kinds support `PERCENTAGE`.", "COUNT")
	comparisonModeAttribute = mapperutil.OptionalString("How the value is compared to the value of the previous period: `DIFFERENCE` or `PERCENTAGE_DIFFERENCE`.", "PERCENTAGE_DIFFERENCE")
)

// boundsFields are the fields of thresholds with a min and a max.
func boundsFields() mapper.Fields {
	return mapper.Fields{
		"value_mode":       valueModeAttribute,
		"min":              mapper.Attr(schema.Float64Attribute{Description: "Minimum expected value.", Optional: true}),
		"max":              mapper.Attr(schema.Float64Attribute{Description: "Maximum expected value.", Optional: true}),
		"is_min_inclusive": mapperutil.OptionalBool("Whether the minimum value itself is an expected value. Can only be set with `min`.", false),
		"is_max_inclusive": mapperutil.OptionalBool("Whether the maximum value itself is an expected value. Can only be set with `max`.", false),
	}
}

// dynamicThresholdDefault is the threshold of most monitor kinds when it's omitted.
const dynamicThresholdDefault = `{"kind": "DYNAMIC", "sensitivity": 25, "valueMode": "COUNT", "bounds": "MIN_AND_MAX"}`

const thresholdDescription = "Threshold of the monitor: exactly one of the nested attributes must be set. Defaults to a dynamic threshold."

// threshold returns a threshold union with the given variants, which defaults to a dynamic threshold.
func threshold(variants map[string]mapper.Variant) mapper.Union {
	return mapperutil.UnionWithDefault(mapper.Union{
		Schema:        schema.SingleNestedAttribute{Description: thresholdDescription},
		Discriminator: "kind",
		Variants:      variants,
	}, dynamicThresholdDefault)
}

// defaultThreshold is the threshold of most monitor kinds.
var defaultThreshold = threshold(map[string]mapper.Variant{
	"static":   staticThreshold,
	"dynamic":  dynamicThreshold,
	"relative": relativeThreshold,
})

// --- Time windows ---

var (
	excludedCalendars = mapperutil.ListWithEmptyDefault(mapper.List{
		Schema: schema.ListNestedAttribute{Description: "Calendars whose dates are excluded from the monitoring."},
		Element: mapper.Object{Fields: mapper.Fields{
			"id": mapper.Attr(schema.StringAttribute{Description: "ID of the calendar.", Required: true}),
		}},
	})

	firstRunTimeWindow = mapperutil.ObjectWithDefault(mapper.Object{
		Schema: schema.SingleNestedAttribute{Description: "Time window scanned by the first run of the monitor. Defaults to 365 days."},
		Fields: mapper.Fields{
			"value": mapper.Attr(schema.Int64Attribute{Description: "Duration.", Required: true}),
			"unit":  mapper.Attr(schema.StringAttribute{Description: "Unit of the duration: `MINUTES`, `HOURS` or `DAYS`.", Required: true}),
		},
	}, `{"value": 365, "unit": "DAYS"}`)

	rollingAggregationTimeWindow = mapper.Object{
		Schema: schema.SingleNestedAttribute{Description: "If set, each datapoint aggregates the data over this duration, instead of a single period.", Optional: true},
		Fields: mapper.Fields{
			"value": mapper.Attr(schema.Int64Attribute{Description: "Duration.", Required: true}),
			"unit":  mapper.Attr(schema.StringAttribute{Description: "Unit of the duration: `SECONDS`, `MINUTES`, `HOURS`, `DAYS`, `WEEKS`, `MONTHS` or `YEARS`.", Required: true}),
		},
	}
)

// incrementalScanFields are the fields of an incremental scan time window, except its time field.
func incrementalScanFields() mapper.Fields {
	return mapper.Fields{
		"base_period":                     mapperutil.OptionalString("Period of each datapoint: `EVERY_10_MINUTES`, `EVERY_15_MINUTES`, `EVERY_20_MINUTES`, `EVERY_30_MINUTES`, `HOURLY`, `DAILY`, `WEEKLY` or `MONTHLY`.", "DAILY"),
		"first_run_time_window":           firstRunTimeWindow,
		"offset_periods":                  mapperutil.OptionalInt("Number of periods between the current time and the last scanned period.", 1),
		"lookback_periods":                mapperutil.OptionalInt("Number of periods before the last scanned period that are scanned again on each run, to take late data into account.", 0),
		"rolling_aggregation_time_window": rollingAggregationTimeWindow,
		"excluded_calendars":              excludedCalendars,
	}
}

const timeWindowDescription = "Time window of the data scanned by each run: exactly one of the nested attributes must be set. Defaults to a full scan."

// timeWindow is the time window of most monitor kinds: the incremental scan has a time field.
var timeWindow = mapperutil.UnionWithDefault(mapper.Union{
	Schema:        schema.SingleNestedAttribute{Description: timeWindowDescription},
	Discriminator: "kind",
	Variants: map[string]mapper.Variant{
		"full_scan": {Value: "FULL_SCAN", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "Each run scans the whole dataset."},
			Fields: mapper.Fields{"excluded_calendars": excludedCalendars},
		}},
		"incremental_scan": {Value: "INCREMENTAL_SCAN", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "Each run scans the periods since the previous run, based on a time field of the dataset."},
			Fields: mapperutil.WithFields(incrementalScanFields(), mapper.Fields{
				"field": fieldReferenceOrAuto(schema.SingleNestedAttribute{
					Description: "Time field used to split the data into periods. If omitted, Sifflet chooses it automatically.",
				}),
			}),
		}},
	},
}, `{"kind": "FULL_SCAN", "excludedCalendars": []}`)

// timeWindowWithoutField is the time window of the monitor kinds that set the time field elsewhere.
var timeWindowWithoutField = mapperutil.UnionWithDefault(mapper.Union{
	Schema:        schema.SingleNestedAttribute{Description: timeWindowDescription},
	Discriminator: "kind",
	Variants: map[string]mapper.Variant{
		"full_scan": {Value: "FULL_SCAN", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "Each run scans the whole datasets."},
			Fields: mapper.Fields{"excluded_calendars": excludedCalendars},
		}},
		"incremental_scan": {Value: "INCREMENTAL_SCAN", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "Each run scans the periods since the previous run."},
			Fields: incrementalScanFields(),
		}},
	},
}, `{"kind": "FULL_SCAN", "excludedCalendars": []}`)

// --- Group by, partitions, filters ---

// groupBy splits the results of a monitor into groups.
var groupBy = mapper.Union{
	Schema: schema.SingleNestedAttribute{
		Description: "Splits the monitored data into groups, monitored separately: exactly one of the nested attributes must be set.",
		Optional:    true,
	},
	Discriminator: "kind",
	Variants: map[string]mapper.Variant{
		"flat": {Value: "FLAT", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "One group per combination of values of the fields."},
			Fields: mapper.Fields{
				"fields": fieldReferenceList(schema.ListNestedAttribute{Description: "Fields to group the data by.", Required: true}),
			},
		}},
	},
}

var partitionInterval = mapper.Object{
	Schema: schema.SingleNestedAttribute{Description: "Duration of each partition."},
	Fields: mapper.Fields{
		"value": mapper.Attr(schema.Int64Attribute{Description: "Duration.", Required: true}),
		"unit":  mapper.Attr(schema.StringAttribute{Description: "Unit of the duration: `HOURS`, `DAYS`, `MONTHS` or `YEARS`.", Required: true}),
	},
}

// partition restricts the queries to the partitions of the monitored dataset matching the time window.
var partition = mapper.Union{
	Schema: schema.SingleNestedAttribute{
		Description: "Partitioning of the monitored dataset, used to only scan the partitions matching the time window: exactly one of the nested attributes must be set. The partition field is the one of the dataset.",
		Optional:    true,
	},
	Discriminator: "kind",
	Variants: map[string]mapper.Variant{
		"ingestion_time": {Value: "INGESTION_TIME", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "The dataset is partitioned by ingestion time."},
			Fields: mapper.Fields{"interval": mapperutil.WithRequired(partitionInterval, true)},
		}},
		"time_unit_column": {Value: "TIME_UNIT_COLUMN", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "The dataset is partitioned by a time column."},
			Fields: mapper.Fields{"interval": mapperutil.WithRequired(partitionInterval, false)},
		}},
		"integer_range": {Value: "INTEGER_RANGE", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "The dataset is partitioned by ranges of an integer column."},
			Fields: mapper.Fields{
				"start_value": mapper.Attr(schema.Int64Attribute{Description: "Start of the range.", Required: true}),
				"end_value":   mapper.Attr(schema.Int64Attribute{Description: "End of the range.", Required: true}),
			},
		}},
	},
}

func whereStatement(description string) mapper.Node {
	return mapper.Attr(schema.StringAttribute{Description: description, Optional: true})
}

var monitoredWhereStatement = whereStatement("SQL condition filtering the monitored data, without the `WHERE` keyword, e.g. `country = 'FR'`.")

// --- Kinds ---

// timeseriesFields are the fields of the monitor kinds computed on periods of time.
func timeseriesFields() mapper.Fields {
	return mapper.Fields{
		"time_window": timeWindow,
		"partition":   partition,
	}
}

// timeseriesWithThresholdFields add a threshold, a group by and a where statement to timeseriesFields.
func timeseriesWithThresholdFields() mapper.Fields {
	return mapperutil.WithFields(timeseriesFields(), mapper.Fields{
		"threshold":       defaultThreshold,
		"group_by":        groupBy,
		"where_statement": monitoredWhereStatement,
	})
}

// fieldMonitorFields add the monitored field to timeseriesWithThresholdFields.
func fieldMonitorFields() mapper.Fields {
	return mapperutil.WithFields(timeseriesWithThresholdFields(), mapper.Fields{
		"field": fieldReference(schema.SingleNestedAttribute{Description: "Monitored field.", Required: true}),
	})
}
