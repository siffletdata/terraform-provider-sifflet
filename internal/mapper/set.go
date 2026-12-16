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

// Set describes a set of objects or unions: a schema.SetNestedAttribute in Terraform, a JSON array of objects
// in the API. Use it rather than a [List] when the API doesn't keep the order of the elements. For a set of
// strings or numbers, use [Attr] with a schema.SetAttribute.
//
// Since the elements of a set have no position, they are decoded without a prior value: [Custom] nodes inside
// the elements receive a nil prior value.
type Set struct {
	// Schema holds everything but the nested object (Required, Description, Validators...).
	// Leave NestedObject empty: it's filled from Element. CustomType isn't supported.
	Schema schema.SetNestedAttribute

	// Element describes each element of the set.
	Element ObjectNode

	Options []Option
}

var _ Node = Set{}

func (s Set) SchemaAttribute() schema.Attribute {
	a := s.Schema
	a.NestedObject = s.Element.nestedObject()
	return a
}

func (s Set) placement() placement { return newPlacement(s.Options) }

func (s Set) encode(ctx context.Context, at path.Path, value attr.Value) (any, diag.Diagnostics) {
	valuable, ok := value.(basetypes.SetValuable)
	if !ok {
		return nil, diag.Diagnostics{bug(at, fmt.Sprintf("expected a set value, got %T", value))}
	}
	set, diags := valuable.ToSetValue(ctx)
	if diags.HasError() {
		return nil, diags
	}

	out := make([]any, 0, len(set.Elements()))
	for _, element := range set.Elements() {
		elementPath := at.AtSetValue(element)
		if element.IsNull() || element.IsUnknown() {
			diags.Append(bug(elementPath, "set elements can't be null or unknown"))
			continue
		}
		encoded, ds := s.Element.encode(ctx, elementPath, element)
		diags.Append(ds...)
		out = append(out, encoded)
	}
	return out, diags
}

func (s Set) decode(ctx context.Context, at path.Path, data any, _ attr.Value) (attr.Value, diag.Diagnostics) {
	items, ok := data.([]any)
	if !ok {
		return nil, diag.Diagnostics{unexpectedJSON(at, fmt.Sprintf("expected an array, got %s", describeJSON(data)))}
	}

	var diags diag.Diagnostics
	elements := make([]attr.Value, 0, len(items))
	for i, item := range items {
		// The element has no value yet to build its set path from: use its position in the JSON array.
		elementPath := at.AtListIndex(i)
		if item == nil {
			diags.Append(unexpectedJSON(elementPath, "expected an object, got null"))
			continue
		}
		element, ds := s.Element.decode(ctx, elementPath, item, nil)
		diags.Append(ds...)
		elements = append(elements, element)
	}
	if diags.HasError() {
		return nil, diags
	}

	value, ds := types.SetValue(s.Element.SchemaAttribute().GetType(), elements)
	diags.Append(ds...)
	return value, diags
}
