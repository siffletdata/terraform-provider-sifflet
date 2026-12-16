package mapper

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Attr describes a leaf attribute: a string, a number, a boolean, or a list or set of these. Pass the
// framework attribute as usual:
//
//	mapper.Attr(schema.StringAttribute{Required: true, Description: "Server hostname"})
//
// The JSON value has the same shape as the Terraform value: a JSON string, number, boolean or array.
// Attributes with a custom type work too, as long as their Terraform type is one of the above (for instance
// a RFC 3339 timestamp, which is a string).
func Attr(attribute schema.Attribute, options ...Option) Node {
	return leaf{attribute: attribute, place: newPlacement(options)}
}

type leaf struct {
	attribute schema.Attribute
	place     placement
}

func (l leaf) SchemaAttribute() schema.Attribute { return l.attribute }

func (l leaf) placement() placement { return l.place }

func (l leaf) encode(ctx context.Context, at path.Path, value attr.Value) (any, diag.Diagnostics) {
	tfValue, err := value.ToTerraformValue(ctx)
	if err != nil {
		return nil, diag.Diagnostics{bug(at, err.Error())}
	}
	encoded, err := leafToJSON(tfValue)
	if err != nil {
		return nil, diag.Diagnostics{bug(at, err.Error())}
	}
	return encoded, nil
}

func (l leaf) decode(ctx context.Context, at path.Path, data any, _ attr.Value) (attr.Value, diag.Diagnostics) {
	typ := l.attribute.GetType()
	tfValue, err := leafFromJSON(data, typ.TerraformType(ctx))
	if err != nil {
		return nil, diag.Diagnostics{unexpectedJSON(at, err.Error())}
	}
	value, err := typ.ValueFromTerraform(ctx, tfValue)
	if err != nil {
		return nil, diag.Diagnostics{unexpectedJSON(at, err.Error())}
	}
	return value, nil
}

func leafToJSON(value tftypes.Value) (any, error) {
	if !value.IsKnown() {
		return nil, fmt.Errorf("the value is unknown")
	}
	if value.IsNull() {
		return nil, nil
	}

	switch typ := value.Type(); {
	case typ.Is(tftypes.String):
		var s string
		err := value.As(&s)
		return s, err
	case typ.Is(tftypes.Bool):
		var b bool
		err := value.As(&b)
		return b, err
	case typ.Is(tftypes.Number):
		var n big.Float
		if err := value.As(&n); err != nil {
			return nil, err
		}
		if n.IsInt() {
			i, _ := n.Int(nil)
			return json.Number(i.String()), nil
		}
		return json.Number(n.Text('g', -1)), nil
	case typ.Is(tftypes.List{}), typ.Is(tftypes.Set{}):
		var elements []tftypes.Value
		if err := value.As(&elements); err != nil {
			return nil, err
		}
		out := make([]any, len(elements))
		for i, element := range elements {
			var err error
			if out[i], err = leafToJSON(element); err != nil {
				return nil, err
			}
		}
		return out, nil
	default:
		return nil, fmt.Errorf("mapper.Attr doesn't support the type %s", typ)
	}
}

func leafFromJSON(data any, typ tftypes.Type) (tftypes.Value, error) {
	if data == nil {
		return tftypes.NewValue(typ, nil), nil
	}

	switch typ := typ.(type) {
	case tftypes.List:
		return leafElementsFromJSON(data, typ, typ.ElementType)
	case tftypes.Set:
		return leafElementsFromJSON(data, typ, typ.ElementType)
	}

	switch {
	case typ.Is(tftypes.String):
		s, ok := data.(string)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("expected a string, got %s", describeJSON(data))
		}
		return tftypes.NewValue(typ, s), nil
	case typ.Is(tftypes.Bool):
		b, ok := data.(bool)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("expected a boolean, got %s", describeJSON(data))
		}
		return tftypes.NewValue(typ, b), nil
	case typ.Is(tftypes.Number):
		var text string
		switch n := data.(type) {
		case json.Number:
			text = string(n)
		case float64: // JSON parsed without ParseObject
			text = big.NewFloat(n).Text('g', -1)
		default:
			return tftypes.Value{}, fmt.Errorf("expected a number, got %s", describeJSON(data))
		}
		f, ok := new(big.Float).SetString(text)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("invalid number %q", text)
		}
		return tftypes.NewValue(typ, f), nil
	default:
		return tftypes.Value{}, fmt.Errorf("mapper.Attr doesn't support the type %s", typ)
	}
}

func leafElementsFromJSON(data any, typ tftypes.Type, elementType tftypes.Type) (tftypes.Value, error) {
	elements, ok := data.([]any)
	if !ok {
		return tftypes.Value{}, fmt.Errorf("expected an array, got %s", describeJSON(data))
	}
	out := make([]tftypes.Value, len(elements))
	for i, element := range elements {
		var err error
		if out[i], err = leafFromJSON(element, elementType); err != nil {
			return tftypes.Value{}, err
		}
	}
	return tftypes.NewValue(typ, out), nil
}

// describeJSON names the JSON type of a value, for error messages.
func describeJSON(data any) string {
	switch data.(type) {
	case nil:
		return "null"
	case string:
		return "a string"
	case bool:
		return "a boolean"
	case json.Number, float64:
		return "a number"
	case []any:
		return "an array"
	case map[string]any:
		return "an object"
	default:
		return fmt.Sprintf("%T", data)
	}
}
