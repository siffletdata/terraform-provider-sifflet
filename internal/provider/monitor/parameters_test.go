package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"terraform-provider-sifflet/internal/mapper"
	"terraform-provider-sifflet/internal/mapper/mapperutil"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// The examples below are request bodies of the monitor API, mostly taken from the tests of the API. For each
// example, the tests check that:
//   - it matches the OpenAPI schema of the API (see openapi_validation_test.go);
//   - converting it to the Terraform value of the resource and back gives the same JSON: every field of the
//     example is described by an attribute;
//   - all together, the examples set every attribute of the schema at least once.

const (
	datasetID  = "0199a8a5-0000-7000-8000-000000000001"
	datasetURI = "bigquery:my-project.my_dataset.orders"
	calendarID = "0199a8a5-0000-7000-8000-0000000000ca"
)

var (
	byID  = fmt.Sprintf(`{"id": %q}`, datasetID)
	byURI = fmt.Sprintf(`{"uri": %q}`, datasetURI)
)

func field(column string) string {
	return fmt.Sprintf(`{"dataset": %s, "column": %q}`, byID, column)
}

const (
	staticThresholdJSON   = `{"kind": "STATIC", "valueMode": "PERCENTAGE", "min": 0.5, "max": 100, "isMinInclusive": true, "isMaxInclusive": false}`
	dynamicThresholdJSON  = `{"kind": "DYNAMIC", "valueMode": "COUNT", "sensitivity": 50, "bounds": "MAX_ONLY"}`
	relativeThresholdJSON = `{"kind": "RELATIVE", "valueMode": "COUNT", "comparisonMode": "DIFFERENCE", "min": -10, "max": 10, "isMinInclusive": false, "isMaxInclusive": true}`
	fullScanJSON          = `{"kind": "FULL_SCAN", "excludedCalendars": [{"id": "` + calendarID + `"}]}`
	partitionJSON         = `{"kind": "INGESTION_TIME", "interval": {"value": 2, "unit": "DAYS"}}`
)

var (
	incrementalScanJSON = `{
		"kind": "INCREMENTAL_SCAN",
		"field": ` + field("created_at") + `,
		"basePeriod": "HOURLY",
		"firstRunTimeWindow": {"value": 30, "unit": "DAYS"},
		"offsetPeriods": 2,
		"lookbackPeriods": 3,
		"rollingAggregationTimeWindow": {"value": 7, "unit": "DAYS"},
		"excludedCalendars": [{"id": "` + calendarID + `"}]
	}`
	groupByJSON = `{"kind": "FLAT", "fields": [` + field("country") + `]}`
)

// fieldMonitor returns the parameters of a field monitor, with the given additional fields.
func fieldMonitor(kind string, additional string) string {
	if additional != "" {
		additional = ", " + additional
	}
	return fmt.Sprintf(`{
		"kind": %q,
		"field": %s,
		"threshold": %s,
		"groupBy": %s,
		"whereStatement": "amount > 0",
		"timeWindow": %s,
		"partition": %s
		%s
	}`, kind, field("email"), staticThresholdJSON, groupByJSON, incrementalScanJSON, partitionJSON, additional)
}

type parametersExample struct {
	name string
	json string
}

func parametersExamples() []parametersExample {
	examples := []parametersExample{
		{"volume", `{
			"kind": "VOLUME",
			"threshold": ` + dynamicThresholdJSON + `,
			"metadataBased": false,
			"whereStatement": "amount > 0",
			"groupBy": ` + groupByJSON + `,
			"timeWindow": ` + incrementalScanJSON + `,
			"partition": {"kind": "TIME_UNIT_COLUMN", "interval": {"value": 1, "unit": "HOURS"}}
		}`},
		{"volume with relative threshold", `{
			"kind": "VOLUME",
			"threshold": ` + relativeThresholdJSON + `,
			"metadataBased": true,
			"timeWindow": ` + fullScanJSON + `,
			"partition": {"kind": "INTEGER_RANGE", "startValue": 0, "endValue": 1000}
		}`},
		{"row_level_duplicates", `{"kind": "ROW_LEVEL_DUPLICATES", "threshold": ` + staticThresholdJSON + `, "timeWindow": ` + fullScanJSON + `, "whereStatement": "a = 1", "groupBy": ` + groupByJSON + `, "partition": ` + partitionJSON + `}`},
		{"freshness", `{"kind": "FRESHNESS", "threshold": {"kind": "STATIC"}, "whereStatement": "a = 1", "groupBy": ` + groupByJSON + `, "timeWindow": ` + incrementalScanJSON + `, "partition": ` + partitionJSON + `}`},
		{"freshness with dynamic threshold", `{"kind": "FRESHNESS", "threshold": {"kind": "DYNAMIC", "valueMode": "COUNT", "sensitivity": 50, "bounds": "MIN_AND_MAX"}, "timeWindow": ` + fullScanJSON + `}`},
		{"schema_change", `{"kind": "SCHEMA_CHANGE"}`},
		{"freshness_update_time_gap", `{"kind": "FRESHNESS_UPDATE_TIME_GAP", "threshold": {"kind": "STATIC", "valueMode": "COUNT", "min": 60, "max": 86400, "isMinInclusive": true, "isMaxInclusive": false}, "excludedCalendars": [{"id": "` + calendarID + `"}]}`},
		{"freshness_update_time_gap with dynamic threshold", `{"kind": "FRESHNESS_UPDATE_TIME_GAP", "threshold": {"kind": "DYNAMIC", "valueMode": "COUNT", "sensitivity": 50, "bounds": "MIN_AND_MAX"}, "excludedCalendars": []}`},
		{"custom_metrics", `{"kind": "CUSTOM_METRICS", "sql": "SELECT day, SUM(amount) FROM orders GROUP BY 1", "threshold": ` + staticThresholdJSON + `, "emptyMeansZero": true, "timeWindow": {"offsetPeriods": 2, "excludedCalendars": [{"id": "` + calendarID + `"}]}}`},
		{"distribution_change", `{
			"kind": "DISTRIBUTION_CHANGE",
			"fields": [` + field("country") + `, ` + field("city") + `],
			"alertIfNewCategory": false,
			"alertIfCategoryDisappeared": true,
			"threshold": {"kind": "RELATIVE", "comparisonMode": "DIFFERENCE", "max": 10},
			"whereStatement": "a = 1",
			"timeWindow": ` + incrementalScanJSON + `,
			"partition": ` + partitionJSON + `
		}`},
		{"distribution_change with static threshold", `{"kind": "DISTRIBUTION_CHANGE", "fields": [` + field("country") + `], "threshold": ` + staticThresholdJSON + `, "timeWindow": ` + fullScanJSON + `}`},
		{"distribution_change with dynamic threshold", `{"kind": "DISTRIBUTION_CHANGE", "fields": [` + field("country") + `], "threshold": ` + dynamicThresholdJSON + `, "timeWindow": ` + fullScanJSON + `}`},
		{"unique", `{"kind": "UNIQUE", "fields": [` + field("id") + `], "whereStatement": "a = 1", "groupBy": ` + groupByJSON + `, "timeWindow": ` + incrementalScanJSON + `, "partition": ` + partitionJSON + `}`},
		{"referential_integrity", `{
			"kind": "REFERENTIAL_INTEGRITY",
			"matchType": "LEFT_ON_RIGHT",
			"left": {"dataset": ` + byID + `, "columns": ["customer_id"], "whereStatement": "a = 1"},
			"right": {"dataset": ` + byURI + `, "columns": ["id"], "whereStatement": "b = 2"},
			"threshold": ` + staticThresholdJSON + `,
			"groupBy": ` + groupByJSON + `,
			"timeWindow": ` + incrementalScanJSON + `,
			"partition": ` + partitionJSON + `
		}`},
		{"value_list_validation", fieldMonitor("VALUE_LIST_VALIDATION", `"values": ["ACTIVE", "INACTIVE"]`)},
		{"duplicates", `{"kind": "DUPLICATES", "fields": [` + field("id") + `], "threshold": ` + staticThresholdJSON + `, "groupBy": ` + groupByJSON + `, "whereStatement": "a = 1", "timeWindow": ` + fullScanJSON + `, "partition": ` + partitionJSON + `}`},
		{"nulls", fieldMonitor("NULLS", `"nullValues": "NULL_AND_EMPTY"`)},
		{"value_range", fieldMonitor("VALUE_RANGE", `"range": {"min": 0, "max": 100.5, "isMinInclusive": true, "isMaxInclusive": false}`)},
		{"is_email", fieldMonitor("IS_EMAIL", "")},
		{"is_phone_number", fieldMonitor("IS_PHONE_NUMBER", "")},
		{"is_uuid", fieldMonitor("IS_UUID", "")},
		{"matches_regex", fieldMonitor("MATCHES_REGEX", `"regex": "^[A-Z]{2}-[0-9]{4}$"`)},
		{"sql_condition", `{"kind": "SQL_CONDITION", "sql": "amount < 0", "threshold": ` + staticThresholdJSON + `, "groupBy": ` + groupByJSON + `, "whereStatement": "a = 1", "timeWindow": ` + fullScanJSON + `, "partition": ` + partitionJSON + `}`},
		{"sql_query", `{"kind": "SQL_QUERY", "sql": "SELECT * FROM orders WHERE amount < 0", "threshold": ` + staticThresholdJSON + `}`},
	}

	// One METRICS monitor per aggregation.
	for _, aggregation := range append(slices.Clone(fieldAggregations), "QUANTILE") {
		metric := fmt.Sprintf(`{"aggregation": %q, "field": %s}`, aggregation, field("amount"))
		if aggregation == "QUANTILE" {
			metric = fmt.Sprintf(`{"aggregation": "QUANTILE", "field": %s, "quantile": 0.9}`, field("amount"))
		}
		examples = append(examples, parametersExample{"metrics " + aggregation, `{
			"kind": "METRICS",
			"metric": ` + metric + `,
			"threshold": ` + staticThresholdJSON + `,
			"groupBy": ` + groupByJSON + `,
			"whereStatement": "a = 1",
			"timeWindow": ` + incrementalScanJSON + `,
			"partition": ` + partitionJSON + `
		}`})
	}

	// CORRELATED_METRICS monitors, using all the aggregations.
	correlatedMetric := func(aggregation string) string {
		subject := `"field": ` + field("amount")
		switch aggregation {
		case "QUANTILE":
			subject += `, "quantile": 0.5`
		case "COUNT_ALL_ROWS":
			subject = `"dataset": ` + byURI
		}
		return fmt.Sprintf(`{
			"aggregation": %q,
			"name": "metric",
			"whereStatement": "a = 1",
			"timeWindowField": %s,
			"groupBy": %s,
			"partition": %s,
			%s
		}`, aggregation, field("created_at"), groupByJSON, partitionJSON, subject)
	}
	correlatedAggregations := append(slices.Clone(fieldAggregations), "QUANTILE", "COUNT_ALL_ROWS")
	for i := 0; i < len(correlatedAggregations); i += 2 {
		threshold := []string{staticThresholdJSON, dynamicThresholdJSON, `{"kind": "EXACT"}`}[i/2%3]
		examples = append(examples, parametersExample{"correlated_metrics " + correlatedAggregations[i], `{
			"kind": "CORRELATED_METRICS",
			"metrics": [` + correlatedMetric(correlatedAggregations[i]) + `, ` + correlatedMetric(correlatedAggregations[i+1]) + `],
			"threshold": ` + threshold + `,
			"metadataBased": false,
			"timeWindow": {
				"kind": "INCREMENTAL_SCAN",
				"basePeriod": "DAILY",
				"firstRunTimeWindow": {"value": 30, "unit": "DAYS"},
				"offsetPeriods": 1,
				"lookbackPeriods": 0,
				"rollingAggregationTimeWindow": {"value": 7, "unit": "DAYS"},
				"excludedCalendars": []
			}
		}`})
	}
	examples = append(examples, parametersExample{"correlated_metrics with full scan", `{
		"kind": "CORRELATED_METRICS",
		"metrics": [{"aggregation": "COUNT_ALL_ROWS", "dataset": ` + byID + `}, {"aggregation": "COUNT_ALL_ROWS", "dataset": ` + byURI + `}],
		"timeWindow": ` + fullScanJSON + `
	}`})

	// NO_CODE_CONDITIONS monitors, using all the operators.
	var conditions []string
	for _, operator := range sortedKeysOf(condition.Variants) {
		kind := condition.Variants[operator].Value
		switch {
		case strings.HasPrefix(kind, "IS_A_TIME_PERIOD"):
			conditions = append(conditions, fmt.Sprintf(`{"kind": %q, "field": %s, "period": {"value": 3, "unit": "DAYS"}}`, kind, field("updated_at")))
		case strings.HasPrefix(kind, "IS_"):
			conditions = append(conditions, fmt.Sprintf(`{"kind": %q, "field": %s}`, kind, field("flag")))
		case len(conditions)%2 == 0:
			conditions = append(conditions, fmt.Sprintf(`{"kind": %q, "field": %s, "comparedTo": {"kind": "VALUE", "value": "FR"}}`, kind, field("country")))
		default:
			conditions = append(conditions, fmt.Sprintf(`{"kind": %q, "field": %s, "comparedTo": {"kind": "COLUMN", "field": %s}}`, kind, field("country"), field("other_country")))
		}
	}
	examples = append(examples, parametersExample{"no_code_conditions", `{
		"kind": "NO_CODE_CONDITIONS",
		"condition": {
			"logicalOperator": "OR",
			"conditionGroups": [
				{"logicalOperator": "AND", "conditions": [` + strings.Join(conditions, ", ") + `]},
				{"conditions": [{"kind": "IS_NULL", "field": ` + field("country") + `}]}
			]
		},
		"threshold": ` + staticThresholdJSON + `,
		"groupBy": ` + groupByJSON + `,
		"whereStatement": "a = 1",
		"timeWindow": ` + fullScanJSON + `,
		"partition": ` + partitionJSON + `
	}`})

	return examples
}

// monitorBody returns a request body with every top-level attribute set, and the given parameters.
func monitorBody(parameters string) string {
	return `{
		"name": "my monitor",
		"description": "my description",
		"severity": "HIGH",
		"datasets": [` + byID + `, ` + byURI + `],
		"joins": {
			"baseDataset": ` + byURI + `,
			"joinSteps": [{
				"dataset": ` + byURI + `,
				"joinType": "LEFT",
				"fieldPairs": [{"leftField": ` + field("id") + `, "rightField": {"dataset": ` + byURI + `, "column": "order_id"}}]
			}]
		},
		"parameters": ` + parameters + `,
		"schedule": {"cronExpression": "0 0 * * *", "timezone": "Europe/Paris"},
		"muting": {"mode": "UNTIL_DATE", "until": "2099-12-31T23:59:59Z"},
		"incidentSettings": {"createOnFailure": false},
		"notificationSettings": {
			"disablesGlobalNotifications": true,
			"customNotifications": {
				"notificationDestinations": [
					{"type": "SLACK", "channelName": "alerts"},
					{"type": "MAIL", "email": "alerts@example.com"},
					{"type": "MS_TEAMS", "msTeamsName": "teams-channel"},
					{"type": "WEBHOOK", "webhookName": "my-webhook"}
				],
				"ticketingDestinations": [
					{"type": "JIRA", "templateName": "jira-template", "fields": [{"key": "priority", "value": "High", "type": "select"}]},
					{"type": "SERVICENOW", "templateName": "servicenow-template", "fields": [{"key": "urgency", "value": "1"}]}
				],
				"message": "Something is wrong",
				"customEmailSubject": "Alert"
			}
		},
		"tags": [{"id": "0199a8a5-0000-7000-8000-0000000000aa"}, {"name": "pii", "kind": "CLASSIFICATION"}],
		"businessTerms": [{"id": "0199a8a5-0000-7000-8000-0000000000bb"}, {"name": "revenue"}],
		"customMetadata": [
			{"type": "STRING", "customMetadataName": "owner-team", "stringValue": "backend"},
			{"type": "LABEL", "customMetadataName": "priority", "labelValue": "P1"},
			{"type": "USER", "customMetadataName": "owner", "email": "jane@example.com"},
			{"type": "TEAM", "customMetadataName": "responsible", "name": "data"}
		]
	}`
}

// modelFromJSON reads a monitor model from a JSON body, as if the API returned it.
func modelFromJSON(t *testing.T, body string) monitorModel {
	t.Helper()
	withID := strings.Replace(body, "{", `{"id": "0199a8a5-0000-7000-8000-0000000000ff",`, 1)
	m, diags := monitorModelFromResponse(context.Background(), []byte(withID), monitorModel{})
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return m
}

func requestBodyOf(t *testing.T, m monitorModel) []byte {
	t.Helper()
	body, diags := m.requestBody(context.Background())
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return body
}

// assertSameJSON checks that two JSON documents are equal, ignoring the order of the elements of the
// arrays of sets.
func assertSameJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	for _, set := range []string{"datasets", "tags", "businessTerms", "customMetadata"} {
		sortArray(as[map[string]any](t, gotValue), set)
		sortArray(as[map[string]any](t, wantValue), set)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		gotJSON, _ := json.Marshal(gotValue)
		wantJSON, _ := json.Marshal(wantValue)
		t.Errorf("the request body differs from the example\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
}

func sortArray(object map[string]any, key string) {
	items, ok := object[key].([]any)
	if !ok {
		return
	}
	slices.SortFunc(items, func(a, b any) int {
		aJSON, _ := json.Marshal(a)
		bJSON, _ := json.Marshal(b)
		return strings.Compare(string(aJSON), string(bJSON))
	})
}

func TestExamplesMatchTheApi(t *testing.T) {
	for _, example := range parametersExamples() {
		t.Run(example.name, func(t *testing.T) {
			body := monitorBody(example.json)
			validateAgainstSchema(t, []byte(body), "PublicCreateMonitorV2Dto")

			got := requestBodyOf(t, modelFromJSON(t, body))
			assertSameJSON(t, got, body)
			validateAgainstSchema(t, got, "PublicCreateMonitorV2Dto")
		})
	}
}

func TestEveryMonitorKindHasAnExample(t *testing.T) {
	covered := map[string]bool{}
	for _, example := range parametersExamples() {
		var parameters map[string]any
		if err := json.Unmarshal([]byte(example.json), &parameters); err != nil {
			t.Fatalf("%s: %s", example.name, err)
		}
		covered[as[string](t, parameters["kind"])] = true
	}
	for name, kind := range monitorKinds {
		if !covered[kind.apiKind] {
			t.Errorf("no example for the monitor kind %s", name)
		}
	}
}

// TestExamplesSetEveryAttribute checks that every attribute of the schema is set by at least one example.
//
// Many structures are shared by several monitor kinds or variants (thresholds, partitions, field
// references...): they only need to be set once. To do so, the attributes are compared on the last two
// segments of their path (e.g. "static.min" for "parameters.volume.threshold.static.min"): each variant of
// a union, and each attribute of each variant, must still be set at least once. The attributes of each
// monitor kind are also checked individually ("parameters.volume.threshold").
func TestExamplesSetEveryAttribute(t *testing.T) {
	set := map[string]bool{}
	for i, example := range parametersExamples() {
		body := monitorBody(example.json)
		if i%2 == 1 {
			// Also set the other form of dataset reference.
			body = strings.Replace(body, `"baseDataset": `+byURI, `"baseDataset": `+byID, 1)
		}
		m := modelFromJSON(t, body)
		for name, pointer := range m.attributes() {
			collectSetPaths(name, value(pointer), set)
		}
	}

	all := map[string]bool{}
	for name, node := range monitorAttributes {
		collectAllPaths(name, node.SchemaAttribute().GetType(), all)
	}
	for _, path := range sortedKeysOf(all) {
		if path == "parameters.kind" {
			continue // computed
		}
		if !set[path] {
			t.Errorf("no example sets the attribute %s", path)
		}
	}
}

// keys returns the keys under which an attribute path is compared, see TestExamplesSetEveryAttribute.
func keys(path string, add func(string)) {
	parts := strings.Split(path, ".")
	if parts[0] == "parameters" && len(parts) >= 3 {
		add(strings.Join(parts[:3], "."))
		parts = parts[2:]
	}
	add(strings.Join(parts[max(0, len(parts)-2):], "."))
}

func collectSetPaths(path string, value attr.Value, set map[string]bool) {
	if value == nil || value.IsNull() || value.IsUnknown() {
		return
	}
	keys(path, func(p string) { set[p] = true })
	switch v := value.(type) {
	case basetypes.ObjectValue:
		for name, attribute := range v.Attributes() {
			collectSetPaths(path+"."+name, attribute, set)
		}
	case basetypes.ListValue:
		for _, element := range v.Elements() {
			collectSetPaths(path+"[]", element, set)
		}
	case basetypes.SetValue:
		for _, element := range v.Elements() {
			collectSetPaths(path+"[]", element, set)
		}
	}
}

func collectAllPaths(path string, typ attr.Type, all map[string]bool) {
	keys(path, func(p string) { all[p] = true })
	switch typ := typ.(type) {
	case types.ObjectType:
		for name, attributeType := range typ.AttrTypes {
			collectAllPaths(path+"."+name, attributeType, all)
		}
	case types.ListType:
		if _, ok := typ.ElemType.(types.ObjectType); ok {
			collectAllPaths(path+"[]", typ.ElemType, all)
		}
	case types.SetType:
		if _, ok := typ.ElemType.(types.ObjectType); ok {
			collectAllPaths(path+"[]", typ.ElemType, all)
		}
	}
}

func sortedKeysOf[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// --- Behaviours specific to some attributes ---

func TestMinimalMonitorUsesTheDefaultsOfTheApi(t *testing.T) {
	// The response of the API to a request with only the required fields, from the tests of the API.
	response := `{
		"id": "0199a8a5-0000-7000-8000-0000000000ff",
		"name": "Row count",
		"severity": "HIGH",
		"parameters": {
			"kind": "VOLUME",
			"threshold": {"kind": "DYNAMIC", "sensitivity": 25, "valueMode": "COUNT", "bounds": "MIN_AND_MAX"},
			"metadataBased": false,
			"whereStatement": null,
			"groupBy": null,
			"timeWindow": {"kind": "FULL_SCAN", "excludedCalendars": []},
			"partition": null
		},
		"datasets": [{"id": "` + datasetID + `", "uri": "` + datasetURI + `", "name": "orders", "source": {"id": "0199a8a5-0000-7000-8000-0000000000dd", "uri": null}}],
		"schedule": null,
		"description": null,
		"incidentSettings": {"createOnFailure": true},
		"tags": [],
		"businessTerms": [],
		"joins": null,
		"notificationSettings": {"disablesGlobalNotifications": false, "customNotifications": null, "globalNotificationRules": []},
		"muting": {"mode": "NOT_MUTED", "until": null},
		"customMetadata": [],
		"lastIncident": null,
		"metadata": {"creationMethod": "API"}
	}`
	got, diags := monitorModelFromResponse(context.Background(), []byte(response), monitorModel{})
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	// The defaults of the schema must give the values returned by the API, otherwise Terraform would report
	// inconsistent results after applying a minimal configuration.
	checks := map[string]struct {
		node  mapper.Node
		value attr.Value
	}{
		"muting":                {mutingAttribute, got.Muting},
		"incident_settings":     {incidentSettingsAttribute, got.IncidentSettings},
		"notification_settings": {notificationSettingsAttribute, got.NotificationSettings},
		"tags":                  {tagsAttribute, got.Tags},
		"business_terms":        {businessTermsAttribute, got.BusinessTerms},
		"custom_metadata":       {customMetadataAttribute, got.CustomMetadata},
	}
	for name, check := range checks {
		if want := schemaDefault(t, check.node); !check.value.Equal(want) {
			t.Errorf("%s: the default value differs from the API\n got: %s\nwant: %s", name, want, check.value)
		}
	}

	volume, _ := objectAttributes(context.Background(), got.Parameters.Attributes()["volume"])
	for name, node := range volumeKind.fields {
		if want := schemaDefault(t, node); want != nil && !volume[name].Equal(want) {
			t.Errorf("parameters.volume.%s: the default value differs from the API\n got: %s\nwant: %s", name, want, volume[name])
		}
	}
}

// schemaDefault returns the default value of a node, or nil if it has none.
func schemaDefault(t *testing.T, node mapper.Node) attr.Value {
	t.Helper()
	ctx := context.Background()
	switch s := node.SchemaAttribute().(type) {
	case schema.SingleNestedAttribute:
		if s.Default != nil {
			var resp defaults.ObjectResponse
			s.Default.DefaultObject(ctx, defaults.ObjectRequest{}, &resp)
			return resp.PlanValue
		}
	case schema.SetNestedAttribute:
		if s.Default != nil {
			var resp defaults.SetResponse
			s.Default.DefaultSet(ctx, defaults.SetRequest{}, &resp)
			return resp.PlanValue
		}
	case schema.ListNestedAttribute:
		if s.Default != nil {
			var resp defaults.ListResponse
			s.Default.DefaultList(ctx, defaults.ListRequest{}, &resp)
			return resp.PlanValue
		}
	case schema.StringAttribute:
		if s.Default != nil {
			var resp defaults.StringResponse
			s.Default.DefaultString(ctx, defaults.StringRequest{}, &resp)
			return resp.PlanValue
		}
	case schema.BoolAttribute:
		if s.Default != nil {
			var resp defaults.BoolResponse
			s.Default.DefaultBool(ctx, defaults.BoolRequest{}, &resp)
			return resp.PlanValue
		}
	case schema.Int64Attribute:
		if s.Default != nil {
			var resp defaults.Int64Response
			s.Default.DefaultInt64(ctx, defaults.Int64Request{}, &resp)
			return resp.PlanValue
		}
	}
	return nil
}

func TestReferencesKeepTheFormWrittenByTheUser(t *testing.T) {
	written := types.SetValueMust(datasetReference.objectType(), []attr.Value{
		types.ObjectValueMust(datasetReference.objectType().AttrTypes, map[string]attr.Value{"id": types.StringNull(), "uri": types.StringValue(datasetURI)}),
		types.ObjectValueMust(datasetReference.objectType().AttrTypes, map[string]attr.Value{"id": types.StringValue("other-id"), "uri": types.StringNull()}),
	})
	response := map[string]any{"datasets": []any{
		map[string]any{"id": "other-id", "uri": "bigquery:other", "name": "other"},
		map[string]any{"id": datasetID, "uri": datasetURI, "name": "orders"},
	}}
	got, diags := mapper.DecodeField(context.Background(), "datasets", datasetsAttribute, response, written)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !got.Equal(written) {
		t.Errorf("expected the references as written\n got: %s\nwant: %s", got, written)
	}

	// Without prior value (e.g. after an import), all the keys are read.
	got, diags = mapper.DecodeField(context.Background(), "datasets", datasetsAttribute, response, nil)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	for _, element := range as[types.Set](t, got).Elements() {
		for key, value := range as[types.Object](t, element).Attributes() {
			if value.IsNull() {
				t.Errorf("expected %s to be read, got %s", key, element)
			}
		}
	}
}

func TestAutoTimeWindowFieldIsNull(t *testing.T) {
	m := modelFromJSON(t, monitorBody(`{"kind": "VOLUME", "timeWindow": {"kind": "INCREMENTAL_SCAN", "field": "auto", "basePeriod": "DAILY", "firstRunTimeWindow": {"value": 365, "unit": "DAYS"}, "offsetPeriods": 1, "lookbackPeriods": 0, "excludedCalendars": []}}`))
	volume, _ := objectAttributes(context.Background(), m.Parameters.Attributes()["volume"])
	timeWindow, _ := objectAttributes(context.Background(), volume["time_window"])
	incremental, _ := objectAttributes(context.Background(), timeWindow["incremental_scan"])
	if !incremental["field"].IsNull() {
		t.Errorf("expected a null field for \"auto\", got %s", incremental["field"])
	}
	body := string(requestBodyOf(t, m))
	if strings.Contains(body, `"field"`) {
		t.Errorf("expected the field to be omitted, so that the API uses \"auto\": %s", body)
	}
}

func TestEmptyCustomNotificationsAreReadAsNull(t *testing.T) {
	response := map[string]any{"customNotifications": map[string]any{
		"notificationDestinations": []any{}, "ticketingDestinations": []any{}, "message": nil, "customEmailSubject": nil,
	}}
	nullPrior := types.ObjectNull(as[types.ObjectType](t, customNotifications.SchemaAttribute().GetType()).AttrTypes)
	emptyPrior, diags := mapperutil.Decode(context.Background(), customNotifications, map[string]any{"notificationDestinations": []any{}, "ticketingDestinations": []any{}}, nil)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	tests := []struct {
		name     string
		prior    attr.Value
		wantNull bool
	}{
		{"not set by the user", nullPrior, true},
		{"no prior value (import)", nil, true},
		{"empty object set by the user", emptyPrior, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, diags := mapper.DecodeField(context.Background(), "custom_notifications", customNotificationsAttribute, response, test.prior)
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if got.IsNull() != test.wantNull {
				t.Errorf("got %s, want null: %t", got, test.wantNull)
			}
		})
	}
}

func TestReadUnsupportedMonitorKind(t *testing.T) {
	_, diags := monitorModelFromResponse(context.Background(), []byte(`{"id": "id", "name": "n", "parameters": {"kind": "DBT"}}`), monitorModel{})
	if !diags.HasError() || !strings.Contains(diags[0].Detail(), `"kind" = DBT, which this version of the provider doesn't support`) {
		t.Errorf("expected an error about the unsupported monitor kind, got %v", diags)
	}
}

// as converts a value to the given type, and fails the test if it has another type.
func as[T any](t *testing.T, value any) T {
	t.Helper()
	typed, ok := value.(T)
	if !ok {
		t.Fatalf("expected a %T, got %T", typed, value)
	}
	return typed
}
