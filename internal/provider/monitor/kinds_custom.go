package monitor

import (
	"strings"

	"terraform-provider-sifflet/internal/mapper"
	"terraform-provider-sifflet/internal/mapper/mapperutil"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// Custom monitor kinds.

var logicalOperator = mapper.Attr(schema.StringAttribute{
	Description: "Logical operator combining the conditions: `AND` or `OR`. Required when there are several conditions.",
	Optional:    true,
})

var conditionField = fieldReference(schema.SingleNestedAttribute{Description: "Field the condition applies to.", Required: true})

// condition is a condition on the value of a field. There's one variant per operator.
var condition = func() mapper.Union {
	variants := map[string]mapper.Variant{}
	comparison := mapper.Object{Fields: mapper.Fields{
		"field": conditionField,
		"compared_to": mapper.Union{
			Schema: schema.SingleNestedAttribute{
				Description: "What the field is compared to: exactly one of the nested attributes must be set.",
				Required:    true,
			},
			Discriminator: "kind",
			Variants: map[string]mapper.Variant{
				"value": {Value: "VALUE", Object: mapper.Object{
					Schema: schema.SingleNestedAttribute{Description: "A constant value."},
					Fields: mapper.Fields{"value": mapper.Attr(schema.StringAttribute{Description: "Value compared to.", Required: true})},
				}},
				"column": {Value: "COLUMN", Object: mapper.Object{
					Schema: schema.SingleNestedAttribute{Description: "Another field."},
					Fields: mapper.Fields{"field": fieldReference(schema.SingleNestedAttribute{Description: "Field compared to.", Required: true})},
				}},
			},
		},
	}}
	for _, kind := range []string{"EQUALS", "NOT_EQUALS", "GREATER_THAN", "GREATER_THAN_OR_EQUALS", "LESS_THAN", "LESS_THAN_OR_EQUALS", "CONTAINS", "NOT_CONTAINS"} {
		variants[strings.ToLower(kind)] = mapper.Variant{Value: kind, Object: comparison}
	}
	unary := mapper.Object{Fields: mapper.Fields{"field": conditionField}}
	for _, kind := range []string{"IS_NULL", "IS_NOT_NULL", "IS_TRUE", "IS_FALSE"} {
		variants[strings.ToLower(kind)] = mapper.Variant{Value: kind, Object: unary}
	}
	timePeriod := mapper.Object{Fields: mapper.Fields{
		"field": conditionField,
		"period": mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "Time period elapsed since the value of the field.", Required: true},
			Fields: mapper.Fields{
				"value": mapper.Attr(schema.Int64Attribute{Description: "Duration.", Required: true}),
				"unit":  mapper.Attr(schema.StringAttribute{Description: "Unit of the duration: `MINUTES`, `HOURS` or `DAYS`.", Required: true}),
			},
		},
	}}
	for _, kind := range []string{"IS_A_TIME_PERIOD_GREATER_THAN", "IS_A_TIME_PERIOD_LOWER_THAN"} {
		variants[strings.ToLower(kind)] = mapper.Variant{Value: kind, Object: timePeriod}
	}
	return mapper.Union{Discriminator: "kind", Variants: variants}
}()

var noCodeConditionsKind = monitorKind{
	apiKind:     "NO_CODE_CONDITIONS",
	description: "Monitors the rows matching a condition.",
	fields: mapperutil.WithFields(timeseriesWithThresholdFields(), mapper.Fields{
		"condition": mapper.Object{
			Schema: schema.SingleNestedAttribute{Description: "Condition the rows must match: groups of conditions, combined with a logical operator.", Required: true},
			Fields: mapper.Fields{
				"logical_operator": mapper.Attr(schema.StringAttribute{
					Description: "Logical operator combining the groups: `AND` or `OR`. Required when there are several groups.",
					Optional:    true,
				}),
				"condition_groups": mapper.List{
					Schema: schema.ListNestedAttribute{Description: "Groups of conditions.", Required: true},
					Element: mapper.Object{Fields: mapper.Fields{
						"logical_operator": logicalOperator,
						"conditions": mapper.List{
							Schema: schema.ListNestedAttribute{
								Description: "Conditions of the group. For each condition, exactly one of the nested attributes, named after the operator, must be set.",
								Required:    true,
							},
							Element: condition,
						},
					}},
				},
			},
		},
	}),
}

var sqlConditionKind = monitorKind{
	apiKind:     "SQL_CONDITION",
	description: "Monitors the rows matching a SQL condition.",
	fields: mapperutil.WithFields(timeseriesWithThresholdFields(), mapper.Fields{
		"sql": mapper.Attr(schema.StringAttribute{
			Description: "SQL condition the rows must match, without the `WHERE` keyword. A column can be prefixed by the ID of its dataset, as `<datasetId>:<column>`, to reference a column of a joined dataset.",
			Required:    true,
		}),
	}),
}

var sqlQueryKind = monitorKind{
	apiKind:     "SQL_QUERY",
	description: "Monitors the number of rows returned by a SQL query.",
	fields: mapper.Fields{
		"sql": mapper.Attr(schema.StringAttribute{
			Description: "SQL query run on the data source. The threshold applies to the number of rows it returns.",
			Required:    true,
		}),
		"threshold": defaultThreshold,
	},
}
