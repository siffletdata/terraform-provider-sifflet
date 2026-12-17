package monitor

import (
	"context"

	"terraform-provider-sifflet/internal/mapper"
	"terraform-provider-sifflet/internal/mapper/mapperutil"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// This file describes the top-level attributes of sifflet_monitor that are converted with the mapper package
// (all of them but the ID and the timeouts). Each attribute maps to the JSON field with the same name in
// camelCase.

var nameAttribute = mapper.Attr(schema.StringAttribute{Description: "Name of the monitor.", Required: true})

var descriptionAttribute = mapper.Attr(schema.StringAttribute{Description: "Description of the monitor.", Optional: true})

var severityAttribute = mapperutil.OptionalString("Severity of the monitor: `LOW`, `MODERATE`, `HIGH` or `CRITICAL`.", "LOW")

var datasetsAttribute = datasetReference.setNode(schema.SetNestedAttribute{
	Description: "Datasets used by the monitor: the monitored dataset, and every dataset referenced in the parameters or in the joins. " +
		"Defaults to the datasets referenced in the parameters and in the joins: it must be set when the parameters don't reference the monitored dataset (e.g. for a `volume` monitor). " +
		"When it's omitted, reference each dataset in the same way (by ID or by URI) everywhere.",
	Optional: true,
	Computed: true,
})

var joinsAttribute = mapper.Object{
	Schema: schema.SingleNestedAttribute{
		Description: "Joins of the datasets, for monitors computed on several joined datasets. If `datasets` is set, the joined datasets must be listed there.",
		Optional:    true,
	},
	Fields: mapper.Fields{
		"base_dataset": datasetReference.node(schema.SingleNestedAttribute{Description: "Dataset the other datasets are joined to.", Required: true}),
		"join_steps": mapper.List{
			Schema: schema.ListNestedAttribute{Description: "Datasets joined to the base dataset.", Required: true},
			Element: mapper.Object{Fields: mapper.Fields{
				"dataset":   datasetReference.node(schema.SingleNestedAttribute{Description: "Dataset to join.", Required: true}),
				"join_type": mapper.Attr(schema.StringAttribute{Description: "Type of join: `INNER`, `LEFT`, `RIGHT` or `OUTER`.", Required: true}),
				"field_pairs": mapper.List{
					Schema: schema.ListNestedAttribute{Description: "Pairs of fields that must be equal for rows to be joined.", Required: true},
					Element: mapper.Object{Fields: mapper.Fields{
						"left_field":  fieldReference(schema.SingleNestedAttribute{Description: "Field of a dataset already joined (or of the base dataset).", Required: true}),
						"right_field": fieldReference(schema.SingleNestedAttribute{Description: "Field of the joined dataset.", Required: true}),
					}},
				},
			}},
		},
	},
}

var scheduleAttribute = mapper.Object{
	Schema: schema.SingleNestedAttribute{
		Description: "Schedule of the monitor. If omitted, the monitor only runs when triggered manually.",
		Optional:    true,
	},
	Fields: mapper.Fields{
		"cron_expression": mapper.Attr(schema.StringAttribute{Description: "Cron expression of the schedule, e.g. `0 0 * * *`.", Required: true}),
		"timezone":        mapperutil.OptionalString("Timezone of the schedule, e.g. `Europe/Paris`.", "UTC"),
	},
}

var mutingAttribute = mapperutil.ObjectWithDefault(mapper.Object{
	Schema: schema.SingleNestedAttribute{Description: "Muting of the monitor. Defaults to not muted."},
	Fields: mapper.Fields{
		"mode": mapper.Attr(schema.StringAttribute{
			Description: "Muting mode: `NOT_MUTED`, `INDEFINITE`, `UNTIL_DATE` or `UNTIL_NEXT_STATUS_IMPROVES`.",
			Required:    true,
		}),
		"until": mapper.Attr(schema.StringAttribute{
			Description: "Date until which the monitor is muted, in the RFC 3339 format with the UTC timezone (e.g. `2030-12-31T23:59:59Z`). Required with the `UNTIL_DATE` mode, and can't be set with other modes.",
			Optional:    true,
		}),
	},
}, `{"mode": "NOT_MUTED"}`)

var incidentSettingsAttribute = mapperutil.ObjectWithDefault(mapper.Object{
	Schema: schema.SingleNestedAttribute{Description: "Incident settings of the monitor."},
	Fields: mapper.Fields{
		"create_on_failure": mapperutil.OptionalBool("Whether the failures of the monitor create incidents.", true),
	},
}, `{"createOnFailure": true}`)

var notificationDestination = mapper.Union{
	Discriminator: "type",
	Variants: map[string]mapper.Variant{
		"slack": {Value: "SLACK", Object: mapper.Object{Fields: mapper.Fields{
			"channel_name": mapper.Attr(schema.StringAttribute{Description: "Name of the Slack channel.", Required: true}),
		}}},
		"mail": {Value: "MAIL", Object: mapper.Object{Fields: mapper.Fields{
			"email": mapper.Attr(schema.StringAttribute{Description: "Email address.", Required: true}),
		}}},
		"ms_teams": {Value: "MS_TEAMS", Object: mapper.Object{Fields: mapper.Fields{
			"ms_teams_name": mapper.Attr(schema.StringAttribute{Description: "Name of the Microsoft Teams channel.", Required: true}),
		}}},
		"webhook": {Value: "WEBHOOK", Object: mapper.Object{Fields: mapper.Fields{
			"webhook_name": mapper.Attr(schema.StringAttribute{Description: "Name of the webhook.", Required: true}),
		}}},
	},
}

func ticketingFields(withType bool) mapper.List {
	fields := mapper.Fields{
		"key":   mapper.Attr(schema.StringAttribute{Description: "Key of the field.", Required: true}),
		"value": mapper.Attr(schema.StringAttribute{Description: "Value of the field.", Optional: true}),
	}
	if withType {
		fields["type"] = mapper.Attr(schema.StringAttribute{Description: "Type of the field.", Required: true})
	}
	return mapperutil.ListWithEmptyDefault(mapper.List{
		Schema:  schema.ListNestedAttribute{Description: "Values of the custom fields of the template."},
		Element: mapper.Object{Fields: fields},
	})
}

var ticketingDestination = mapper.Union{
	Discriminator: "type",
	Variants: map[string]mapper.Variant{
		"jira": {Value: "JIRA", Object: mapper.Object{Fields: mapper.Fields{
			"template_name": mapper.Attr(schema.StringAttribute{Description: "Name of the Jira template.", Required: true}),
			"fields":        ticketingFields(true),
		}}},
		"servicenow": {Value: "SERVICENOW", Object: mapper.Object{Fields: mapper.Fields{
			"template_name": mapper.Attr(schema.StringAttribute{Description: "Name of the ServiceNow template.", Required: true}),
			"fields":        ticketingFields(false),
		}}},
	},
}

var customNotifications = mapper.Object{
	Schema: schema.SingleNestedAttribute{
		Description: "Notifications of the monitor, used instead of the global notification rules. Can only be set when `disables_global_notifications` is true.",
		Optional:    true,
	},
	Fields: mapper.Fields{
		"notification_destinations": mapperutil.ListWithEmptyDefault(mapper.List{
			Schema:  schema.ListNestedAttribute{Description: "Destinations of the notifications. For each destination, exactly one of the nested attributes must be set."},
			Element: notificationDestination,
		}),
		"ticketing_destinations": mapperutil.ListWithEmptyDefault(mapper.List{
			Schema:  schema.ListNestedAttribute{Description: "Ticketing tools where tickets are created, at most one per tool. For each destination, exactly one of the nested attributes must be set."},
			Element: ticketingDestination,
		}),
		"message":              mapper.Attr(schema.StringAttribute{Description: "Message included in the notifications.", Optional: true}),
		"custom_email_subject": mapper.Attr(schema.StringAttribute{Description: "Subject of the email notifications.", Optional: true}),
	},
}

// customNotificationsAttribute wraps customNotifications: when global notifications are disabled, the API
// returns custom notifications with no destination even if they were omitted from the request. They're read
// as null if the user didn't set them.
var customNotificationsAttribute = mapper.Custom{
	Schema: customNotifications.SchemaAttribute(),
	Encode: func(ctx context.Context, value attr.Value) (any, diag.Diagnostics) {
		return mapperutil.Encode(ctx, customNotifications, value)
	},
	Decode: func(ctx context.Context, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
		// Without notification destinations nor message, the API returns an empty object: it's read as null, unless
		// the configuration has an empty object. Without prior value (e.g. on import), it's read as null too.
		if (prior == nil || prior.IsNull()) && isEmptyCustomNotifications(data) {
			data = nil
		}
		return mapperutil.Decode(ctx, customNotifications, data, prior)
	},
}

func isEmptyCustomNotifications(data any) bool {
	fields, ok := data.(map[string]any)
	if !ok {
		return false
	}
	for _, value := range fields {
		if items, ok := value.([]any); ok && len(items) > 0 {
			return false
		}
		if s, ok := value.(string); ok && s != "" {
			return false
		}
	}
	return true
}

var notificationSettingsAttribute = mapperutil.ObjectWithDefault(mapper.Object{
	Schema: schema.SingleNestedAttribute{Description: "Notification settings of the monitor. Defaults to using the global notification rules."},
	Fields: mapper.Fields{
		"disables_global_notifications": mapperutil.OptionalBool("Whether the global notification rules are disabled for this monitor, in favor of `custom_notifications`.", false),
		"custom_notifications":          customNotificationsAttribute,
	},
}, `{"disablesGlobalNotifications": false}`)

var tagsAttribute = tagReference.setNode(schema.SetNestedAttribute{
	Description: "Tags of the monitor.",
	Optional:    true,
	Computed:    true,
	Default:     tagReference.emptySetDefault(),
})

var businessTermsAttribute = businessTermReference.setNode(schema.SetNestedAttribute{
	Description: "Business glossary terms of the monitor.",
	Optional:    true,
	Computed:    true,
	Default:     businessTermReference.emptySetDefault(),
})

func customMetadataVariant(valueAttribute, description string) mapper.Variant {
	return mapper.Variant{Object: mapper.Object{Fields: mapper.Fields{
		"custom_metadata_name": mapper.Attr(schema.StringAttribute{Description: "Name of the custom metadata.", Required: true}),
		valueAttribute:         mapper.Attr(schema.StringAttribute{Description: description, Required: true}),
	}}}
}

var customMetadataAttribute = func() mapper.Set {
	variants := map[string]mapper.Variant{
		"string": customMetadataVariant("string_value", "Value of the custom metadata."),
		"label":  customMetadataVariant("label_value", "Label of the custom metadata. To set several labels of the same custom metadata, add one entry per label."),
		"user":   customMetadataVariant("email", "Email of the user."),
		"team":   customMetadataVariant("name", "Name of the team."),
	}
	for name, value := range map[string]string{"string": "STRING", "label": "LABEL", "user": "USER", "team": "TEAM"} {
		variant := variants[name]
		variant.Value = value
		variants[name] = variant
	}
	element := mapper.Union{Discriminator: "type", Variants: variants}
	return mapperutil.SetWithEmptyDefault(mapper.Set{
		Schema: schema.SetNestedAttribute{
			Description: "Custom metadata of the monitor. For each entry, exactly one of the nested attributes, named after the type of the custom metadata, must be set.",
		},
		Element: element,
	})
}()

// monitorAttributes are the attributes converted with the mapper package, by name.
var monitorAttributes = mapper.Fields{
	"name":                  nameAttribute,
	"description":           descriptionAttribute,
	"severity":              severityAttribute,
	"datasets":              datasetsAttribute,
	"joins":                 joinsAttribute,
	"parameters":            parameters,
	"schedule":              scheduleAttribute,
	"muting":                mutingAttribute,
	"incident_settings":     incidentSettingsAttribute,
	"notification_settings": notificationSettingsAttribute,
	"tags":                  tagsAttribute,
	"business_terms":        businessTermsAttribute,
	"custom_metadata":       customMetadataAttribute,
}
