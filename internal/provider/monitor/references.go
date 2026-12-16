package monitor

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"terraform-provider-sifflet/internal/mapper"
	"terraform-provider-sifflet/internal/mapper/mapperutil"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// This file describes references to other Sifflet objects (datasets, tags, business terms...).
//
// The user references an object by one of its keys (e.g. a dataset by ID or by URI), while the API returns
// all of them (both the ID and the URI of the dataset). When a reference is read back, only the keys that the
// user wrote are kept, so that Terraform doesn't report a difference with the configuration.

// reference describes the keys of a reference to an object. Every key is a string attribute, whose JSON
// field has the same name.
type reference struct {
	// keys are the attributes that identify the object, e.g. ["id", "uri"].
	keys []string

	// descriptions of each key.
	descriptions map[string]string

	// validators of the reference object, e.g. "exactly one of id or uri".
	validators []validator.Object
}

func (r reference) attributes() map[string]schema.Attribute {
	attributes := make(map[string]schema.Attribute, len(r.keys))
	for _, key := range r.keys {
		attributes[key] = schema.StringAttribute{Optional: true, Description: r.descriptions[key]}
	}
	return attributes
}

func (r reference) objectType() types.ObjectType {
	attributeTypes := make(map[string]attr.Type, len(r.keys))
	for _, key := range r.keys {
		attributeTypes[key] = types.StringType
	}
	return types.ObjectType{AttrTypes: attributeTypes}
}

// node returns a node for a single reference.
func (r reference) node(s schema.SingleNestedAttribute) mapper.Node {
	s.Attributes = r.attributes()
	s.Validators = append(slices.Clone(s.Validators), r.validators...)
	return mapper.Custom{
		Schema: s,
		Encode: r.encode,
		Decode: func(ctx context.Context, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
			return r.decode(ctx, data, prior, false)
		},
	}
}

// setNode returns a node for a set of references.
func (r reference) setNode(s schema.SetNestedAttribute, options ...mapper.Option) mapper.Node {
	s.NestedObject = schema.NestedAttributeObject{Attributes: r.attributes(), Validators: r.validators}
	return mapper.Custom{
		Schema: s,
		Encode: func(ctx context.Context, value attr.Value) (any, diag.Diagnostics) {
			elements, diags := setElements(ctx, value)
			out := make([]any, 0, len(elements))
			for _, element := range elements {
				encoded, ds := r.encode(ctx, element)
				diags.Append(ds...)
				out = append(out, encoded)
			}
			return out, diags
		},
		Decode: func(ctx context.Context, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
			return r.decode(ctx, data, prior, true)
		},
		Options: options,
	}
}

// emptySetDefault is the default value of a set of references that the API returns as an empty array
// when it's omitted.
func (r reference) emptySetDefault() defaults.Set {
	return setdefault.StaticValue(types.SetValueMust(r.objectType(), []attr.Value{}))
}

func (r reference) encode(ctx context.Context, value attr.Value) (any, diag.Diagnostics) {
	attributes, diags := objectAttributes(ctx, value)
	out := map[string]any{}
	for _, key := range r.keys {
		if s, ok := attributes[key].(types.String); ok && !s.IsNull() && !s.IsUnknown() {
			out[key] = s.ValueString()
		}
	}
	return out, diags
}

// decode reads a reference, or a set of references, returned by the API. Each reference keeps the keys of the
// reference that the user wrote for the same object, i.e. with the same value for one of its keys. If there's
// none (e.g. after an import), all the keys are kept.
func (r reference) decode(ctx context.Context, data any, prior attr.Value, isSet bool) (attr.Value, diag.Diagnostics) {
	// The references written by the user.
	var written []map[string]attr.Value
	if prior != nil && !prior.IsNull() && !prior.IsUnknown() {
		elements := []attr.Value{prior}
		if isSet {
			var diags diag.Diagnostics
			if elements, diags = setElements(ctx, prior); diags.HasError() {
				return nil, diags
			}
		}
		for _, element := range elements {
			attributes, diags := objectAttributes(ctx, element)
			if diags.HasError() {
				return nil, diags
			}
			written = append(written, attributes)
		}
	}

	items := []any{data}
	if isSet {
		var ok bool
		if items, ok = data.([]any); !ok {
			return nil, unexpectedJSON(fmt.Sprintf("expected an array, got %T", data))
		}
	}
	var diags diag.Diagnostics
	references := make([]attr.Value, 0, len(items))
	for _, item := range items {
		fields, ok := item.(map[string]any)
		if !ok {
			return nil, unexpectedJSON(fmt.Sprintf("expected an object, got %T", item))
		}
		form := r.sameObject(written, fields)
		attributes := make(map[string]attr.Value, len(r.keys))
		for _, key := range r.keys {
			value, ok := fields[key].(string)
			if ok && (form == nil || !form[key].IsNull()) {
				attributes[key] = types.StringValue(value)
			} else {
				attributes[key] = types.StringNull()
			}
		}
		reference, ds := types.ObjectValue(r.objectType().AttrTypes, attributes)
		diags.Append(ds...)
		references = append(references, reference)
	}
	if diags.HasError() || !isSet {
		return references[0], diags
	}
	set, ds := types.SetValue(r.objectType(), references)
	diags.Append(ds...)
	return set, diags
}

// sameObject returns the reference written by the user that has the same value as the API for one of its keys,
// or nil.
func (r reference) sameObject(written []map[string]attr.Value, fields map[string]any) map[string]attr.Value {
	for _, attributes := range written {
		for _, key := range r.keys {
			if s, ok := attributes[key].(types.String); ok && !s.IsNull() && !s.IsUnknown() && fields[key] == s.ValueString() {
				return attributes
			}
		}
	}
	return nil
}

func objectAttributes(ctx context.Context, value attr.Value) (map[string]attr.Value, diag.Diagnostics) {
	valuable, ok := value.(basetypes.ObjectValuable)
	if !ok {
		return nil, bug(fmt.Sprintf("expected an object value, got %T", value))
	}
	object, diags := valuable.ToObjectValue(ctx)
	return object.Attributes(), diags
}

func setElements(ctx context.Context, value attr.Value) ([]attr.Value, diag.Diagnostics) {
	valuable, ok := value.(basetypes.SetValuable)
	if !ok {
		return nil, bug(fmt.Sprintf("expected a set value, got %T", value))
	}
	set, diags := valuable.ToSetValue(ctx)
	return set.Elements(), diags
}

func bug(detail string) diag.Diagnostics {
	return diag.Diagnostics{diag.NewErrorDiagnostic("Unexpected error when converting a value for the Sifflet API",
		detail+". This is a bug in the provider, please report it to the provider developers.")}
}

func unexpectedJSON(detail string) diag.Diagnostics {
	return diag.Diagnostics{diag.NewErrorDiagnostic("Unexpected response from the Sifflet API", detail)}
}

// exactlyOneOf validates that exactly one of the keys of a reference is set.
//
// It reads the attributes of the object itself rather than using objectvalidator.ExactlyOneOf: the
// framework resolves relative paths through the parent set by value, which doesn't work for the
// elements of a set (both attributes are reported as set).
func exactlyOneOf(keys ...string) validator.Object {
	return exactlyOneOfValidator{keys: keys}
}

type exactlyOneOfValidator struct {
	keys []string
}

func (v exactlyOneOfValidator) Description(context.Context) string {
	return fmt.Sprintf("exactly one of %s must be set", strings.Join(v.keys, ", "))
}

func (v exactlyOneOfValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v exactlyOneOfValidator) ValidateObject(ctx context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	var set []string
	for _, key := range v.keys {
		value, ok := req.ConfigValue.Attributes()[key]
		if !ok {
			continue
		}
		if value.IsUnknown() {
			return // can't be validated yet
		}
		if !value.IsNull() {
			set = append(set, key)
		}
	}
	if len(set) != 1 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Attribute Combination",
			fmt.Sprintf("Exactly one of %s must be set, got %d.", strings.Join(v.keys, ", "), len(set)))
	}
}

// datasetReference is a reference to a dataset, by ID or URI.
var datasetReference = reference{
	keys: []string{"id", "uri"},
	descriptions: map[string]string{
		"id":  "ID of the dataset. Exactly one of `id` or `uri` must be set.",
		"uri": "URI of the dataset, e.g. `bigquery://my-project.my_dataset.my_table`. Exactly one of `id` or `uri` must be set.",
	},
	validators: []validator.Object{exactlyOneOf("id", "uri")},
}

// tagReference is a reference to a tag, by ID, by name, or by name and kind.
var tagReference = reference{
	keys: []string{"id", "name", "kind"},
	descriptions: map[string]string{
		"id":   "ID of the tag. Either `id` or `name` must be set.",
		"name": "Name of the tag. Either `id` or `name` must be set.",
		"kind": "Kind of the tag (e.g. `TAG` or `CLASSIFICATION`). Only needed to tell apart tags with the same name, along with `name`.",
	},
	validators: []validator.Object{exactlyOneOf("id", "name")},
}

// businessTermReference is a reference to a business glossary term, by ID or name.
var businessTermReference = reference{
	keys: []string{"id", "name"},
	descriptions: map[string]string{
		"id":   "ID of the business term. Exactly one of `id` or `name` must be set.",
		"name": "Name of the business term. Exactly one of `id` or `name` must be set.",
	},
	validators: []validator.Object{exactlyOneOf("id", "name")},
}

// fieldReference describes a column of a dataset.
func fieldReference(s schema.SingleNestedAttribute) mapper.Object {
	return mapper.Object{
		Schema: s,
		Fields: mapper.Fields{
			"dataset": datasetReference.node(schema.SingleNestedAttribute{
				Description: "Dataset of the column. It must be listed in the `datasets` of the monitor.",
				Required:    true,
			}),
			"column": mapper.Attr(schema.StringAttribute{Description: "Name of the column.", Required: true}),
		},
	}
}

// fieldReferenceList describes a list of columns.
func fieldReferenceList(s schema.ListNestedAttribute) mapper.List {
	return mapper.List{Schema: s, Element: fieldReference(schema.SingleNestedAttribute{})}
}

// fieldReferenceOrAuto describes a column that Sifflet can choose automatically. In the API, it's either a
// field reference or the string "auto". In Terraform, it's a field reference, or null for "auto".
func fieldReferenceOrAuto(s schema.SingleNestedAttribute) mapper.Node {
	s.Optional = true
	field := fieldReference(s)
	return mapper.Custom{
		Schema: field.SchemaAttribute(),
		Encode: func(ctx context.Context, value attr.Value) (any, diag.Diagnostics) {
			return mapperutil.Encode(ctx, field, value)
		},
		Decode: func(ctx context.Context, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
			if data == "auto" {
				data = nil
			}
			return mapperutil.Decode(ctx, field, data, prior)
		},
	}
}
