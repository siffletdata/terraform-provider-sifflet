package mapper

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// ObjectNode is a node whose Terraform value is an object: an [Object] or a [Union].
// These are the nodes that can be the element of a [List].
type ObjectNode interface {
	Node

	// nestedObject returns the schema of the node when it's the element of a list.
	nestedObject() schema.NestedAttributeObject
}

// Object describes a nested object: a schema.SingleNestedAttribute in Terraform, a JSON object in the API.
type Object struct {
	// Schema holds everything but the nested attributes (Required, Description, Validators...).
	// Leave Attributes empty: it's filled from Fields. CustomType isn't supported.
	//
	// When the object is the element of a [List] or a variant of a [Union], only Validators and PlanModifiers
	// are used (and the descriptions, for a variant).
	Schema schema.SingleNestedAttribute

	// Fields are the attributes of the object.
	Fields Fields

	Options []Option
}

var _ ObjectNode = Object{}

func (o Object) SchemaAttribute() schema.Attribute {
	s := o.Schema
	s.Attributes = o.Fields.attributes()
	return s
}

func (o Object) nestedObject() schema.NestedAttributeObject {
	return schema.NestedAttributeObject{
		Attributes:    o.Fields.attributes(),
		Validators:    o.Schema.Validators,
		PlanModifiers: o.Schema.PlanModifiers,
	}
}

func (o Object) placement() placement { return newPlacement(o.Options) }

func (o Object) encode(ctx context.Context, at path.Path, value attr.Value) (any, diag.Diagnostics) {
	attributes, diags := objectAttributes(ctx, at, value)
	if diags.HasError() {
		return nil, diags
	}
	out := map[string]any{}
	diags.Append(encodeFields(ctx, at, o.Fields, attributes, out)...)
	return out, diags
}

func (o Object) decode(ctx context.Context, at path.Path, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
	fields, ok := data.(map[string]any)
	if !ok {
		return nil, diag.Diagnostics{unexpectedJSON(at, fmt.Sprintf("expected an object, got %s", describeJSON(data)))}
	}
	attributes, diags := decodeFields(ctx, at, o.Fields, fields, priorAttributes(ctx, prior))
	if diags.HasError() {
		return nil, diags
	}
	value, ds := newObject(at, o, attributes)
	diags.Append(ds...)
	return value, diags
}

// objectAttributes returns the attributes of a known, non-null object value.
func objectAttributes(ctx context.Context, at path.Path, value attr.Value) (map[string]attr.Value, diag.Diagnostics) {
	valuable, ok := value.(basetypes.ObjectValuable)
	if !ok {
		return nil, diag.Diagnostics{bug(at, fmt.Sprintf("expected an object value, got %T", value))}
	}
	object, diags := valuable.ToObjectValue(ctx)
	return object.Attributes(), diags
}

// priorAttributes returns the attributes of a prior value, or nothing if there's no usable prior value.
func priorAttributes(ctx context.Context, prior attr.Value) map[string]attr.Value {
	if prior == nil || prior.IsNull() || prior.IsUnknown() {
		return nil
	}
	valuable, ok := prior.(basetypes.ObjectValuable)
	if !ok {
		return nil
	}
	object, diags := valuable.ToObjectValue(ctx)
	if diags.HasError() {
		return nil
	}
	return object.Attributes()
}

// objectType returns the Terraform type of the values of an object node.
func objectType(at path.Path, node Node) (types.ObjectType, diag.Diagnostics) {
	typ, ok := node.SchemaAttribute().GetType().(types.ObjectType)
	if !ok {
		return types.ObjectType{}, diag.Diagnostics{bug(at, "custom object types are not supported")}
	}
	return typ, nil
}

// newObject builds the value of an object node from its attributes.
func newObject(at path.Path, node Node, attributes map[string]attr.Value) (attr.Value, diag.Diagnostics) {
	typ, diags := objectType(at, node)
	if diags.HasError() {
		return nil, diags
	}
	return types.ObjectValue(typ.AttrTypes, attributes)
}
