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

// List describes a list of objects or unions: a schema.ListNestedAttribute in Terraform, a JSON array of
// objects in the API. For a list of strings or numbers, use [Attr] with a schema.ListAttribute.
type List struct {
	// Schema holds everything but the nested object (Required, Description, Validators...).
	// Leave NestedObject empty: it's filled from Element. CustomType isn't supported.
	Schema schema.ListNestedAttribute

	// Element describes each element of the list.
	Element ObjectNode

	Options []Option
}

var _ Node = List{}

func (l List) SchemaAttribute() schema.Attribute {
	s := l.Schema
	s.NestedObject = l.Element.nestedObject()
	return s
}

func (l List) placement() placement { return newPlacement(l.Options) }

func (l List) encode(ctx context.Context, at path.Path, value attr.Value) (any, diag.Diagnostics) {
	valuable, ok := value.(basetypes.ListValuable)
	if !ok {
		return nil, diag.Diagnostics{bug(at, fmt.Sprintf("expected a list value, got %T", value))}
	}
	list, diags := valuable.ToListValue(ctx)
	if diags.HasError() {
		return nil, diags
	}

	out := make([]any, 0, len(list.Elements()))
	for i, element := range list.Elements() {
		elementPath := at.AtListIndex(i)
		if element.IsNull() || element.IsUnknown() {
			diags.Append(bug(elementPath, "list elements can't be null or unknown"))
			continue
		}
		encoded, ds := l.Element.encode(ctx, elementPath, element)
		diags.Append(ds...)
		out = append(out, encoded)
	}
	return out, diags
}

func (l List) decode(ctx context.Context, at path.Path, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
	items, ok := data.([]any)
	if !ok {
		return nil, diag.Diagnostics{unexpectedJSON(at, fmt.Sprintf("expected an array, got %s", describeJSON(data)))}
	}
	priorElements := priorListElements(ctx, prior)

	var diags diag.Diagnostics
	elements := make([]attr.Value, 0, len(items))
	for i, item := range items {
		elementPath := at.AtListIndex(i)
		if item == nil {
			diags.Append(unexpectedJSON(elementPath, "expected an object, got null"))
			continue
		}
		var priorElement attr.Value
		if i < len(priorElements) {
			priorElement = priorElements[i]
		}
		element, ds := l.Element.decode(ctx, elementPath, item, priorElement)
		diags.Append(ds...)
		elements = append(elements, element)
	}
	if diags.HasError() {
		return nil, diags
	}

	value, ds := types.ListValue(l.Element.SchemaAttribute().GetType(), elements)
	diags.Append(ds...)
	return value, diags
}

// priorListElements returns the elements of a prior value, or nothing if there's no usable prior value.
func priorListElements(ctx context.Context, prior attr.Value) []attr.Value {
	if prior == nil || prior.IsNull() || prior.IsUnknown() {
		return nil
	}
	valuable, ok := prior.(basetypes.ListValuable)
	if !ok {
		return nil
	}
	list, diags := valuable.ToListValue(ctx)
	if diags.HasError() {
		return nil
	}
	return list.Elements()
}
