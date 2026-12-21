package monitor

import (
	"context"

	"terraform-provider-sifflet/internal/mapper"
	"terraform-provider-sifflet/internal/mapper/mapperutil"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// Table-level monitor kinds.

var volumeKind = monitorKind{
	apiKind:     "VOLUME",
	description: "Monitors the number of rows of the dataset.",
	fields: mapperutil.WithFields(timeseriesWithThresholdFields(), mapper.Fields{
		"metadata_based": mapperutil.OptionalBool("Only supported for Oracle tables: whether the rows are counted from the metadata of the dataset instead of querying it.", false),
	}),
}

var rowLevelDuplicatesKind = monitorKind{
	apiKind:     "ROW_LEVEL_DUPLICATES",
	description: "Monitors the rows having the same values on all their fields.",
	fields:      timeseriesWithThresholdFields(),
}

var freshnessKind = monitorKind{
	apiKind:     "FRESHNESS",
	description: "Checks that each period of the time window received new rows.",
	fields: mapperutil.WithFields(timeseriesFields(), mapper.Fields{
		"threshold": mapperutil.UnionWithDefault(mapper.Union{
			Schema:        schema.SingleNestedAttribute{Description: "Threshold of the monitor: exactly one of the nested attributes must be set. Defaults to a static threshold."},
			Discriminator: "kind",
			Variants: map[string]mapper.Variant{
				"static": {Value: "STATIC", Object: mapper.Object{
					Schema: schema.SingleNestedAttribute{Description: "An anomaly is raised for each period which received no new rows."},
				}},
				"dynamic": {Value: "DYNAMIC", Object: mapper.Object{
					Schema: schema.SingleNestedAttribute{Description: "Sifflet learns which periods usually receive new rows. `bounds` must be `MIN_AND_MAX`."},
					Fields: dynamicThreshold.Object.Fields,
				}},
			},
		}, `{"kind": "STATIC"}`),
		"where_statement": monitoredWhereStatement,
		"group_by":        groupBy,
	}),
}

var schemaChangeKind = monitorKind{
	apiKind:     "SCHEMA_CHANGE",
	description: "Raises an anomaly when a field of the dataset is created, deleted, or changes type. It has no parameters: write `schema_change = {}`.",
	fields:      mapper.Fields{},
}

var freshnessUpdateTimeGapKind = monitorKind{
	apiKind:     "FRESHNESS_UPDATE_TIME_GAP",
	description: "Checks the time elapsed since the last update of the dataset, read from the metadata of the data source.",
	fields: mapper.Fields{
		"threshold":          updateTimeGapThreshold(),
		"excluded_calendars": excludedCalendars,
	},
}

// updateTimeGapThreshold is the threshold of freshness_update_time_gap monitors. The API only accepts the COUNT
// value mode, and the MIN_AND_MAX bounds for a dynamic threshold: they're left out of the schema, and always
// sent to the API.
func updateTimeGapThreshold() mapper.Node {
	staticFields := boundsFields()
	delete(staticFields, "value_mode")
	union := threshold(map[string]mapper.Variant{
		"static": {Value: "STATIC", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "An anomaly is raised when the time elapsed since the last update, in seconds, is out of the bounds. At least one of `min` or `max` must be set."},
			Fields: staticFields,
		}},
		"dynamic": {Value: "DYNAMIC", Object: mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "Sifflet learns the usual time between updates, and raises an anomaly when the time elapsed since the last update is unusual."},
			Fields: mapper.Fields{"sensitivity": dynamicThreshold.Object.Fields["sensitivity"]},
		}},
	})
	return mapper.Custom{
		Schema: union.SchemaAttribute(),
		Encode: func(ctx context.Context, value attr.Value) (any, diag.Diagnostics) {
			data, diags := mapperutil.Encode(ctx, union, value)
			if threshold, ok := data.(map[string]any); ok {
				threshold["valueMode"] = "COUNT"
				if threshold["kind"] == "DYNAMIC" {
					threshold["bounds"] = "MIN_AND_MAX"
				}
			}
			return data, diags
		},
		Decode: func(ctx context.Context, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
			return mapperutil.Decode(ctx, union, data, prior)
		},
	}
}
