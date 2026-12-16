// Package mapper describes Terraform attributes together with their JSON representation in the Sifflet API,
// and converts values between the two.
//
// It exists for API payloads with heavy polymorphism (objects whose fields depend on a discriminator, possibly
// nested), where converting by hand through the generated client types requires a lot of repetitive code. Simple
// resources should keep using the generated client types, see CODING.md.
//
// # Simple example
//
//	var owner = mapper.Object{
//		Schema: schema.SingleNestedAttribute{Required: true, Description: "Owner of the monitor."},
//		Fields: mapper.Fields{
//			"display_name": mapper.Attr(schema.StringAttribute{Required: true}),
//		},
//	}
//
// owner.SchemaAttribute() is the Terraform schema of the "owner" attribute. [EncodeField] converts the
// Terraform value `owner = { display_name = "Jane" }` to the JSON `"owner": {"displayName": "Jane"}`, and
// [DecodeField] converts this JSON back to the Terraform value.
//
// # Nodes
//
// A [Node] describes one Terraform attribute: its schema, and how it maps to JSON. Nodes wrap the regular
// schema types of the plugin framework, so everything the framework offers (validators, defaults, plan
// modifiers, sensitive values...) can still be used.
//
//   - [Attr] is a leaf: a string, a number, a boolean, or a list or set of these.
//   - [Object] is a nested object, made of named nodes ([Fields]).
//   - [List] is a list of objects or unions, and [Set] a set of objects or unions.
//   - [Union] is a polymorphic object: one nested attribute per variant, of which exactly one is set. In JSON,
//     the fields of that variant are written next to a discriminator field.
//   - [Custom] is an attribute converted by hand-written functions, for the rare irregular field.
//
// # JSON mapping (field placement)
//
// By default:
//   - Terraform attributes are snake_case and mapped to the camelCase field name expected by the API. For
//     instance, the Terraform attribute "billing_project_id" is mapped to the "billingProjectId" JSON field.
//   - the JSON follows the nesting of the Terraform attributes: the field of an attribute is placed in the
//     JSON object of the attribute that contains it. For instance, with the Terraform value
//     `owner = { display_name = "Jane" }`, "display_name" is nested in "owner", so its JSON field
//     "displayName" is placed in the JSON object of "owner": `"owner": {"displayName": "Jane"}`.
//   - null values are left out of requests, and fields missing from a response are read as null.
//
// Use [Option] to change this for one node: [JSONName], [Under], [Inline], [SendNull] and [ReadOnly].
//
// # More Complex Example
//
//	var threshold = mapper.Union{
//		Schema:        schema.SingleNestedAttribute{Optional: true, Description: "Threshold of the monitor."},
//		Discriminator: "kind",
//		Variants: map[string]mapper.Variant{
//			"static": {Value: "STATIC", Object: mapper.Object{Fields: mapper.Fields{
//				"max":              mapper.Attr(schema.Float64Attribute{Optional: true}),
//				"is_max_inclusive": mapper.Attr(schema.BoolAttribute{Optional: true}),
//			}}},
//			"dynamic": {Value: "DYNAMIC", Object: mapper.Object{Fields: mapper.Fields{
//				"sensitivity": mapper.Attr(schema.Int32Attribute{Optional: true}),
//			}}},
//		},
//	}
//
// The Terraform value `threshold = { static = { max = 3 } }` is then mapped to JSON as `"threshold": {"kind": "STATIC", "max": 3}`.
//
// # Using nodes in a resource
//
// To build a request body from a resource, call [EncodeField]. To read a response, parse the body with
// [ParseObject] and call [DecodeField].
//
// Bodies are then sent and received as raw JSON (using the WithBody functions of the generated client), not
// through the generated types. Since this package gives up the compile-time checks of the generated types,
// each resource using it must have unit tests that decode its request bodies into the generated types,
// rejecting unknown fields (see `parameters_test.go` in `source_v2` for an example).
package mapper

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Node describes one Terraform attribute and its JSON representation.
// The implementations are [Attr], [Object], [List], [Set], [Union] and [Custom].
type Node interface {
	// SchemaAttribute returns the Terraform schema of the attribute.
	SchemaAttribute() schema.Attribute

	// placement tells where the node is written in the JSON object of its parent.
	placement() placement

	// encode converts a Terraform value to JSON.
	//
	// Precondition: value is known and not null. Null and unknown values are handled once, by the callers
	// (encodeField and List.encode), which then don't call encode: implementations don't have to check for
	// them, and what they return for such a value is unspecified.
	encode(ctx context.Context, at path.Path, value attr.Value) (any, diag.Diagnostics)

	// decode converts JSON to a Terraform value.
	//
	// Precondition: data is not nil. A missing or null JSON value is handled once, by the callers
	// (decodeField and List.decode), which then don't call decode.
	//
	// prior is the value of the same attribute in the plan or the prior state. It has no precondition: it
	// can be nil, null or unknown.
	decode(ctx context.Context, at path.Path, data any, prior attr.Value) (attr.Value, diag.Diagnostics)
}

// Fields are the nodes of an object, by Terraform attribute name.
type Fields map[string]Node

// attributes returns the Terraform schema of the fields.
func (f Fields) attributes() map[string]schema.Attribute {
	attributes := make(map[string]schema.Attribute, len(f))
	for name, node := range f {
		attributes[name] = node.SchemaAttribute()
	}
	return attributes
}

// Option changes where a node is written in the JSON object of its parent.
type Option func(*placement)

type placement struct {
	jsonName string
	under    string
	inline   bool
	sendNull bool
	readOnly bool
}

// JSONName sets the name of the JSON field, when it isn't the attribute name in camelCase.
func JSONName(name string) Option {
	return func(p *placement) { p.jsonName = name }
}

// Under writes the node inside the JSON object found at this key of the parent, instead of directly in
// the parent. That JSON object has no Terraform counterpart.
// For instance, Under("bigQueryInformation") on the attribute
// "project_id" maps it to `"bigQueryInformation": {"projectId": ...}`. The JSON object is always written,
// even if all the attributes under it are null.
func Under(key string) Option {
	return func(p *placement) { p.under = key }
}

// Inline merges the JSON fields of the node (an [Object] or a [Union]) into the JSON object of its parent,
// instead of nesting them under a key.
//
// For instance, take a monitor with an attribute `schedule = { cron = "@daily", timezone = "UTC" }`.
// By default, it's written as a nested JSON object:
//
//	{"name": "my monitor", "schedule": {"cron": "@daily", "timezone": "UTC"}}
//
// With Inline() on the "schedule" node, its fields are written next to the other fields of the monitor:
//
//	{"name": "my monitor", "cron": "@daily", "timezone": "UTC"}
func Inline() Option {
	return func(p *placement) { p.inline = true }
}

// SendNull writes an explicit JSON null when the attribute is null, instead of leaving the field out.
// Use it when the API treats a missing field as "keep the current value".
func SendNull() Option {
	return func(p *placement) { p.sendNull = true }
}

// ReadOnly never writes the attribute in requests. It's still read from responses.
func ReadOnly() Option {
	return func(p *placement) { p.readOnly = true }
}

func newPlacement(options []Option) placement {
	var p placement
	for _, option := range options {
		option(&p)
	}
	return p
}

// key returns the name of the JSON field for the attribute with this name.
func (p placement) key(attributeName string) string {
	if p.jsonName != "" {
		return p.jsonName
	}
	return camelCase(attributeName)
}

// camelCase converts an attribute name to the default name of its JSON field.
func camelCase(attributeName string) string {
	words := strings.Split(attributeName, "_")
	for i := 1; i < len(words); i++ {
		if words[i] != "" {
			words[i] = strings.ToUpper(words[i][:1]) + words[i][1:]
		}
	}
	return strings.Join(words, "")
}

// With returns the node with additional options. It allows helper functions to place nodes they didn't build.
func With(node Node, options ...Option) Node {
	return withOptions{Node: node, options: options}
}

type withOptions struct {
	Node
	options []Option
}

func (w withOptions) placement() placement {
	p := w.Node.placement()
	for _, option := range w.options {
		option(&p)
	}
	return p
}

// EncodeField converts the value of one Terraform attribute to JSON, and writes it into the JSON object
// of a request.
//
//   - name is the name of the Terraform attribute, e.g. "parameters". It gives the name of the JSON field
//     (in camelCase, unless the node has the [JSONName] option), and it's the root of the attribute paths
//     of the returned diagnostics.
//   - node describes the attribute. Its options tell where the value is written in body.
//   - value is the value of the attribute, as stored in the model of the resource: a types.Object for an
//     [Object] or a [Union], a types.List for a [List], a types.String for a string [Attr], and so on. It
//     must have the type of node.SchemaAttribute(). It's usually read from the plan. If it's null or
//     unknown, nothing is written and the API applies its own default (unless the node has the [SendNull]
//     option, which writes a JSON null for a null value). The same goes for null and unknown values nested
//     inside value.
//   - body is the JSON object of the request. EncodeField adds fields to it, and leaves the other fields as
//     they are.
func EncodeField(ctx context.Context, name string, node Node, value attr.Value, body map[string]any) diag.Diagnostics {
	return encodeField(ctx, path.Root(name), name, node, value, body)
}

// DecodeField reads the value of the attribute called name from body, the JSON object of a response
// (see [ParseObject]), following the options of the node. Fields of the body that no node describes are
// ignored, and fields that are missing or null are read as null.
//
// prior is the value of the attribute in the plan or the prior state. Only [Custom] nodes use it, for
// instance to keep the form in which the user wrote a reference. It can be nil.
func DecodeField(ctx context.Context, name string, node Node, body map[string]any, prior attr.Value) (attr.Value, diag.Diagnostics) {
	return decodeField(ctx, path.Root(name), name, node, body, prior)
}

// ParseObject parses the JSON object of an API response. Numbers are kept as [json.Number], so that they
// are converted without loss of precision.
func ParseObject(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var object map[string]any
	err := decoder.Decode(&object)
	return object, err
}

func encodeField(ctx context.Context, at path.Path, name string, node Node, value attr.Value, out map[string]any) diag.Diagnostics {
	p := node.placement()
	if p.readOnly {
		return nil
	}

	target := out
	if p.under != "" {
		child, ok := out[p.under].(map[string]any)
		if !ok {
			child = map[string]any{}
			out[p.under] = child
		}
		target = child
	}

	if value == nil || value.IsUnknown() {
		return nil
	}
	if value.IsNull() {
		if p.sendNull {
			target[p.key(name)] = nil
		}
		return nil
	}

	encoded, diags := node.encode(ctx, at, value)
	if diags.HasError() {
		return diags
	}
	if !p.inline {
		target[p.key(name)] = encoded
		return diags
	}
	fields, ok := encoded.(map[string]any)
	if !ok {
		diags.Append(bug(at, "only objects and unions can use the Inline option"))
		return diags
	}
	maps.Copy(target, fields)
	return diags
}

func decodeField(ctx context.Context, at path.Path, name string, node Node, data map[string]any, prior attr.Value) (attr.Value, diag.Diagnostics) {
	p := node.placement()

	source := data
	if p.under != "" {
		source, _ = data[p.under].(map[string]any)
	}

	var raw any
	switch {
	case source == nil:
	case p.inline:
		raw = source
	default:
		raw = source[p.key(name)]
	}

	if raw == nil {
		return nullValue(ctx, at, node)
	}
	return node.decode(ctx, at, raw, prior)
}

// encodeFields writes the attributes of an object into the JSON object out.
func encodeFields(ctx context.Context, at path.Path, fields Fields, attributes map[string]attr.Value, out map[string]any) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, name := range sortedNames(fields) {
		diags.Append(encodeField(ctx, at.AtName(name), name, fields[name], attributes[name], out)...)
	}
	return diags
}

// decodeFields reads the attributes of an object from the JSON object data.
func decodeFields(ctx context.Context, at path.Path, fields Fields, data map[string]any, prior map[string]attr.Value) (map[string]attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics
	attributes := make(map[string]attr.Value, len(fields))
	for _, name := range sortedNames(fields) {
		value, ds := decodeField(ctx, at.AtName(name), name, fields[name], data, prior[name])
		diags.Append(ds...)
		attributes[name] = value
	}
	return attributes, diags
}

// sortedNames returns the keys of m in a stable order, so that diagnostics always come in the same order.
func sortedNames[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// nullValue returns the null value of the type of the node.
func nullValue(ctx context.Context, at path.Path, node Node) (attr.Value, diag.Diagnostics) {
	typ := node.SchemaAttribute().GetType()
	value, err := typ.ValueFromTerraform(ctx, tftypes.NewValue(typ.TerraformType(ctx), nil))
	if err != nil {
		return nil, diag.Diagnostics{bug(at, err.Error())}
	}
	return value, nil
}

// bug reports a mistake in the declaration of the nodes, or a value that the framework should never pass.
func bug(at path.Path, detail string) diag.Diagnostic {
	return diag.NewAttributeErrorDiagnostic(at, "Unexpected error when converting a value for the Sifflet API",
		detail+". This is a bug in the provider, please report it to the provider developers.")
}

// unexpectedJSON reports a response of the API that doesn't have the expected shape.
func unexpectedJSON(at path.Path, detail string) diag.Diagnostic {
	return diag.NewAttributeErrorDiagnostic(at, "Unexpected response from the Sifflet API", detail)
}
