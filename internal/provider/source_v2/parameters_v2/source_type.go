package parameters_v2

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// SourceType defines a source type. I is the type of the source type's settings in the API (e.g.
// sifflet.AirflowInformation).
//
// The source type's block is converted to and from the API by naming convention (see [jsonName]):
//   - the "credentials" and "schedule" attributes map to the top-level fields of the same name;
//   - every other attribute maps to the field of the settings whose JSON name is the attribute name in camelCase
//     (e.g. "billing_project_id" maps to "billingProjectId"). Nested attributes follow the same convention.
//
// Building a request fails if an attribute has no matching field in I, so the tests of the request bodies catch any
// mismatch.
type SourceType[I any] struct {
	// Name is the key of the source type's block in the "parameters" attribute (e.g "bigquery").
	// The type of the source in the API is the same name in uppercase.
	Name string
	// InfoKey is the key of the source type's settings in the API requests and responses (e.g "bigQueryInformation").
	InfoKey string
	// Attributes are the attributes of the source type's block. Use [credentialsAttribute] and [scheduleAttribute]
	// for the attributes that most source types share.
	Attributes map[string]schema.Attribute
}

// topLevelAttributes map to top-level fields of the API requests and responses, rather than to fields of the source
// type's settings.
var topLevelAttributes = []string{"credentials", "schedule"}

var credentialsAttribute = schema.StringAttribute{
	Description: "Name of the credentials used to connect to the source.",
	Required:    true,
}

var scheduleAttribute = schema.StringAttribute{
	Description: "Schedule for the source. Must be a valid cron expression. If empty, the source will only be refreshed when manually triggered.",
	Optional:    true,
}

func (t SourceType[I]) name() string {
	return t.Name
}

func (t SourceType[I]) schema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:   true,
		Attributes: t.Attributes,
	}
}

func (t SourceType[I]) requestBody(ctx context.Context, block types.Object, sourceName string) (any, diag.Diagnostics) {
	settings, err := objectToJSON(ctx, block)
	if err != nil {
		return nil, tfutils.ErrToDiags("Cannot read source parameters", err)
	}

	body := map[string]any{
		"name": sourceName,
		"type": strings.ToUpper(t.Name),
	}
	for _, name := range topLevelAttributes {
		if value, ok := settings[name]; ok {
			body[name] = value
			delete(settings, name)
		}
	}
	// Decoding the settings into I applies the API's JSON conventions (e.g. omitted optional fields), and checks that
	// every attribute matches a field of the API.
	info, err := decodeStrict[I](settings)
	if err != nil {
		return nil, tfutils.ErrToDiags("Cannot build the "+t.Name+" source settings, this is a bug in the provider", err)
	}
	body[t.InfoKey] = info
	return body, nil
}

func (t SourceType[I]) paramsFromDto(ctx context.Context, source sifflet.PublicGetSourceV2) (types.Object, diag.Diagnostics) {
	var fields map[string]any
	if err := decodeJSON(source, &fields); err != nil {
		return types.Object{}, tfutils.ErrToDiags("Cannot read source", err)
	}

	settings, _ := fields[t.InfoKey].(map[string]any)
	values := make(map[string]any, len(settings)+len(topLevelAttributes))
	maps.Copy(values, settings)
	for _, name := range topLevelAttributes {
		if _, ok := t.Attributes[name]; ok {
			values[name] = fields[name]
		}
	}

	block, err := objectFromJSON(ctx, types.ObjectType{AttrTypes: attributeTypes(t.schema())}, values)
	if err != nil {
		return types.Object{}, tfutils.ErrToDiags(fmt.Sprintf("Cannot read %s source", t.Name), err)
	}
	return block, nil
}

// decodeStrict converts v to a T through JSON, and fails if v has a field that T doesn't have.
func decodeStrict[T any](v any) (T, error) {
	var out T
	data, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&out)
	return out, err
}

// decodeJSON converts v to out through JSON, keeping numbers as [json.Number] to avoid losing precision.
func decodeJSON(v any, out any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(out)
}
