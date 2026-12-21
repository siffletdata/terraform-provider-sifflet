// Package mapperutil holds helpers to declare the nodes of the mapper package: optional attributes with a
// default value, and wrappers to customize the conversion of a node.
package mapperutil

import (
	"context"
	"fmt"
	"maps"

	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// When an API replaces a whole object on update, the fields omitted from the request are reset to their
// default value, which the API then returns. To keep the Terraform plan consistent with what the API returns,
// the optional attributes that have a default value in the API declare the same default value in their
// schema, with the helpers below.

// OptionalString is an optional string attribute with a default value.
func OptionalString(description, defaultValue string) mapper.Node {
	return mapper.Attr(schema.StringAttribute{
		Description: description + fmt.Sprintf(" Defaults to `%s`.", defaultValue),
		Optional:    true,
		Computed:    true,
		Default:     stringdefault.StaticString(defaultValue),
	})
}

// OptionalBool is an optional boolean attribute with a default value.
func OptionalBool(description string, defaultValue bool) mapper.Node {
	return mapper.Attr(schema.BoolAttribute{
		Description: description + fmt.Sprintf(" Defaults to `%t`.", defaultValue),
		Optional:    true,
		Computed:    true,
		Default:     booldefault.StaticBool(defaultValue),
	})
}

// OptionalInt is an optional integer attribute with a default value.
func OptionalInt(description string, defaultValue int64) mapper.Node {
	return mapper.Attr(schema.Int64Attribute{
		Description: description + fmt.Sprintf(" Defaults to `%d`.", defaultValue),
		Optional:    true,
		Computed:    true,
		Default:     int64default.StaticInt64(defaultValue),
	})
}

// UnionWithDefault makes a union optional, with the default value given as JSON, in the form returned by the
// API.
func UnionWithDefault(u mapper.Union, raw string) mapper.Union {
	u.Schema.Optional = true
	u.Schema.Computed = true
	u.Schema.Required = false
	u.Schema.Default = objectdefault.StaticValue(valueFromJSON[types.Object](u, raw))
	return u
}

// ObjectWithDefault makes an object optional, with the default value given as JSON, in the form returned by
// the API.
func ObjectWithDefault(o mapper.Object, raw string) mapper.Object {
	o.Schema.Optional = true
	o.Schema.Computed = true
	o.Schema.Required = false
	o.Schema.Default = objectdefault.StaticValue(valueFromJSON[types.Object](o, raw))
	return o
}

// ListWithEmptyDefault makes a list optional, with an empty list as default value.
func ListWithEmptyDefault(l mapper.List) mapper.List {
	l.Schema.Optional = true
	l.Schema.Computed = true
	l.Schema.Required = false
	l.Schema.Default = listdefault.StaticValue(types.ListValueMust(l.Element.SchemaAttribute().GetType(), []attr.Value{}))
	return l
}

// SetWithEmptyDefault makes a set optional, with an empty set as default value.
func SetWithEmptyDefault(s mapper.Set) mapper.Set {
	s.Schema.Optional = true
	s.Schema.Computed = true
	s.Schema.Required = false
	s.Schema.Default = setdefault.StaticValue(types.SetValueMust(s.Element.SchemaAttribute().GetType(), []attr.Value{}))
	return s
}

// WithRequired makes an object required or optional.
func WithRequired(o mapper.Object, required bool) mapper.Object {
	o.Schema.Required = required
	o.Schema.Optional = !required
	return o
}

// WithFields returns the union of several sets of fields.
func WithFields(fields ...mapper.Fields) mapper.Fields {
	out := mapper.Fields{}
	for _, f := range fields {
		maps.Copy(out, f)
	}
	return out
}

// Encode converts the value of a node to JSON. It's meant for the Encode function of a [mapper.Custom] node
// that wraps another node.
func Encode(ctx context.Context, node mapper.Node, value attr.Value) (any, diag.Diagnostics) {
	body := map[string]any{}
	diags := mapper.EncodeField(ctx, "value", node, value, body)
	return body["value"], diags
}

// Decode converts JSON to the value of a node. It's meant for the Decode function of a [mapper.Custom] node
// that wraps another node.
func Decode(ctx context.Context, node mapper.Node, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
	return mapper.DecodeField(ctx, "value", node, map[string]any{"value": data}, prior)
}

// valueFromJSON converts the JSON representation of a value to the Terraform value of a node. It panics on
// invalid input, since it's only called with constants of the provider.
func valueFromJSON[T attr.Value](node mapper.Node, raw string) T {
	data, err := mapper.ParseObject([]byte(`{"value": ` + raw + `}`))
	if err != nil {
		panic(fmt.Sprintf("invalid default value %s: %s", raw, err))
	}
	value, diags := Decode(context.Background(), node, data["value"], nil)
	if diags.HasError() {
		panic(fmt.Sprintf("invalid default value %s: %v", raw, diags))
	}
	typed, ok := value.(T)
	if !ok {
		panic(fmt.Sprintf("invalid default value %s: unexpected type %T", raw, value))
	}
	return typed
}
