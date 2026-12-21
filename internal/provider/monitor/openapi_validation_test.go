package monitor

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// This file validates the request bodies built by the resource against the OpenAPI schema of the Sifflet API.
//
// The mapper package gives up the compile-time checks of the generated client types (see the mapper package
// documentation). The generated types can't check the bodies either: their polymorphic fields are kept as raw
// JSON. Instead, the bodies are checked against the OpenAPI schema itself, more strictly than the API does:
// unknown fields are rejected, so that a misnamed attribute is caught.

var loadSpec = sync.OnceValues(func() (*openapi3.T, error) {
	return openapi3.NewLoader().LoadFromFile("../../client/openapi.yaml")
})

// knownSpecErrors are the fields whose OpenAPI schema doesn't match what the API actually accepts, with the
// reason. They're not checked.
var knownSpecErrors = map[string]string{
	// The OpenAPI spec says it's an int64, but the API reads and writes an ISO 8601 string
	// (@JsonFormat(shape = STRING) on PublicMonitorV2MutingDto.until).
	"$.muting.until": "documented as an integer, but the API expects an ISO 8601 string",
}

// validateAgainstSchema checks a JSON value against a schema of the components of the OpenAPI spec.
func validateAgainstSchema(t *testing.T, raw []byte, schemaName string) {
	t.Helper()
	spec, err := loadSpec()
	if err != nil {
		t.Fatalf("could not load the OpenAPI spec: %s", err)
	}
	schema, ok := spec.Components.Schemas[schemaName]
	if !ok {
		t.Fatalf("no schema %s in the OpenAPI spec", schemaName)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	if errs := checkSchema("$", value, schema); len(errs) > 0 {
		t.Errorf("the request body doesn't match the OpenAPI schema %s:\n  %s\nbody: %s", schemaName, strings.Join(errs, "\n  "), raw)
	}
}

// checkSchema returns the reasons why value doesn't match the schema.
func checkSchema(at string, value any, ref *openapi3.SchemaRef) []string {
	schema := ref.Value
	if _, known := knownSpecErrors[at]; known {
		return nil
	}

	if len(schema.OneOf) > 0 || len(schema.AnyOf) > 0 {
		options := append(slices.Clone(schema.OneOf), schema.AnyOf...)
		var all []string
		for _, option := range options {
			errs := checkSchema(at, value, option)
			if len(errs) == 0 {
				return nil
			}
			all = append(all, fmt.Sprintf("[%s] %s", optionName(option), strings.Join(errs, "; ")))
		}
		return []string{fmt.Sprintf("%s: matches none of the options:\n    %s", at, strings.Join(all, "\n    "))}
	}

	if value == nil {
		return nil
	}

	switch v := value.(type) {
	case map[string]any:
		properties, required := objectProperties(schema)
		if properties == nil {
			return []string{fmt.Sprintf("%s: unexpected object", at)}
		}
		var errs []string
		for _, name := range sortedKeys(v) {
			property, known := properties[name]
			if !known {
				errs = append(errs, fmt.Sprintf("%s: unknown field %q", at, name))
				continue
			}
			if property.Value.ReadOnly {
				errs = append(errs, fmt.Sprintf("%s: read-only field %q", at, name))
				continue
			}
			errs = append(errs, checkSchema(at+"."+name, v[name], property)...)
		}
		for _, name := range required {
			if v[name] == nil {
				errs = append(errs, fmt.Sprintf("%s: missing required field %q", at, name))
			}
		}
		return errs
	case []any:
		if schema.Items == nil {
			return []string{fmt.Sprintf("%s: unexpected array", at)}
		}
		var errs []string
		for i, item := range v {
			errs = append(errs, checkSchema(fmt.Sprintf("%s[%d]", at, i), item, schema.Items)...)
		}
		return errs
	default:
		typ := schemaType(schema)
		number, isNumber := v.(float64)
		valid := map[string]bool{
			"string":  isType[string](v),
			"number":  isNumber,
			"integer": isNumber && number == float64(int64(number)),
			"boolean": isType[bool](v),
		}
		if typ == "" || !valid[typ] {
			return []string{fmt.Sprintf("%s: unexpected value %v for type %q", at, v, typ)}
		}
		if len(schema.Enum) > 0 && !slices.Contains(schema.Enum, value) {
			return []string{fmt.Sprintf("%s: %v is not one of %v", at, v, schema.Enum)}
		}
		return nil
	}
}

func isType[T any](v any) bool {
	_, ok := v.(T)
	return ok
}

func schemaType(schema *openapi3.Schema) string {
	if schema.Type != nil && len(*schema.Type) > 0 {
		return (*schema.Type)[0]
	}
	for _, part := range schema.AllOf {
		if typ := schemaType(part.Value); typ != "" {
			return typ
		}
	}
	return ""
}

// objectProperties returns the properties and the required properties of an object schema, including the
// ones inherited with allOf. It returns nil properties if the schema isn't an object.
func objectProperties(schema *openapi3.Schema) (openapi3.Schemas, []string) {
	var properties openapi3.Schemas
	required := slices.Clone(schema.Required)
	if schema.Properties != nil || schemaType(schema) == "object" {
		properties = openapi3.Schemas{}
		for name, property := range schema.Properties {
			properties[name] = property
		}
	}
	for _, part := range schema.AllOf {
		partProperties, partRequired := objectProperties(part.Value)
		if partProperties == nil {
			continue
		}
		if properties == nil {
			properties = openapi3.Schemas{}
		}
		for name, property := range partProperties {
			properties[name] = property
		}
		required = append(required, partRequired...)
	}
	return properties, required
}

func optionName(ref *openapi3.SchemaRef) string {
	if ref.Ref != "" {
		return ref.Ref[strings.LastIndex(ref.Ref, "/")+1:]
	}
	return schemaType(ref.Value)
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func TestValidateAgainstSchemaRejectsInvalidBodies(t *testing.T) {
	spec, err := loadSpec()
	if err != nil {
		t.Fatal(err)
	}
	schema := spec.Components.Schemas["PublicCreateMonitorV2Dto"]
	tests := map[string]string{
		"unknown field":        `{"name": "n", "severity": "HIGH", "datasets": [{"id": "x"}], "parameters": {"kind": "SCHEMA_CHANGE"}, "unknown": 1}`,
		"missing required":     `{"name": "n", "severity": "HIGH", "parameters": {"kind": "SCHEMA_CHANGE"}}`,
		"invalid enum":         `{"name": "n", "severity": "VERY_HIGH", "datasets": [{"id": "x"}], "parameters": {"kind": "SCHEMA_CHANGE"}}`,
		"unknown nested field": `{"name": "n", "severity": "HIGH", "datasets": [{"id": "x"}], "parameters": {"kind": "VOLUME", "threshold": {"kind": "STATIC", "maximum": 3}, "timeWindow": {"kind": "FULL_SCAN"}}}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			var value any
			if err := json.Unmarshal([]byte(body), &value); err != nil {
				t.Fatal(err)
			}
			if errs := checkSchema("$", value, schema); len(errs) == 0 {
				t.Errorf("expected the body to be rejected: %s", body)
			}
		})
	}
}
