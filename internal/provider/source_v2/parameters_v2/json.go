package parameters_v2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// jsonName returns the name of the API field that an attribute maps to: the attribute name in camelCase (e.g.
// "billing_project_id" maps to "billingProjectId").
func jsonName(attributeName string) string {
	words := strings.Split(attributeName, "_")
	for i := 1; i < len(words); i++ {
		if words[i] != "" {
			words[i] = strings.ToUpper(words[i][:1]) + words[i][1:]
		}
	}
	return strings.Join(words, "")
}

// objectToJSON converts an object to a JSON object, keyed by the [jsonName] of its attributes.
func objectToJSON(ctx context.Context, object types.Object) (map[string]any, error) {
	value, err := object.ToTerraformValue(ctx)
	if err != nil {
		return nil, err
	}
	converted, err := toJSON(value)
	if err != nil {
		return nil, err
	}
	fields, ok := converted.(map[string]any)
	if !ok {
		return nil, errors.New("expected a non-null object")
	}
	return fields, nil
}

func toJSON(value tftypes.Value) (any, error) {
	if !value.IsKnown() {
		return nil, errors.New("value is unknown")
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
			if out[i], err = toJSON(element); err != nil {
				return nil, err
			}
		}
		return out, nil
	case typ.Is(tftypes.Object{}):
		var attributes map[string]tftypes.Value
		if err := value.As(&attributes); err != nil {
			return nil, err
		}
		out := make(map[string]any, len(attributes))
		for name, attribute := range attributes {
			converted, err := toJSON(attribute)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			out[jsonName(name)] = converted
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported type %s", typ)
	}
}

// objectFromJSON converts a JSON object, keyed by the [jsonName] of the attributes of typ, to an object of type typ.
// Missing fields are converted to null values, and fields that don't match an attribute are ignored.
func objectFromJSON(ctx context.Context, typ types.ObjectType, fields map[string]any) (types.Object, error) {
	tfValue, err := fromJSON(fields, typ.TerraformType(ctx))
	if err != nil {
		return types.Object{}, err
	}
	value, err := typ.ValueFromTerraform(ctx, tfValue)
	if err != nil {
		return types.Object{}, err
	}
	object, ok := value.(types.Object)
	if !ok {
		return types.Object{}, fmt.Errorf("expected an object, got %T", value)
	}
	return object, nil
}

func fromJSON(value any, typ tftypes.Type) (tftypes.Value, error) {
	if value == nil {
		return tftypes.NewValue(typ, nil), nil
	}

	switch typ := typ.(type) {
	case tftypes.List:
		return elementsFromJSON(value, typ, typ.ElementType)
	case tftypes.Set:
		return elementsFromJSON(value, typ, typ.ElementType)
	case tftypes.Object:
		fields, ok := value.(map[string]any)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("expected a JSON object, got %T", value)
		}
		attributes := make(map[string]tftypes.Value, len(typ.AttributeTypes))
		for name, attributeType := range typ.AttributeTypes {
			attribute, err := fromJSON(fields[jsonName(name)], attributeType)
			if err != nil {
				return tftypes.Value{}, fmt.Errorf("%s: %w", name, err)
			}
			attributes[name] = attribute
		}
		return tftypes.NewValue(typ, attributes), nil
	}

	switch {
	case typ.Is(tftypes.String):
		s, ok := value.(string)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("expected a string, got %T", value)
		}
		return tftypes.NewValue(typ, s), nil
	case typ.Is(tftypes.Bool):
		b, ok := value.(bool)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("expected a boolean, got %T", value)
		}
		return tftypes.NewValue(typ, b), nil
	case typ.Is(tftypes.Number):
		n, ok := value.(json.Number)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("expected a number, got %T", value)
		}
		f, ok := new(big.Float).SetString(string(n))
		if !ok {
			return tftypes.Value{}, fmt.Errorf("invalid number %s", n)
		}
		return tftypes.NewValue(typ, f), nil
	default:
		return tftypes.Value{}, fmt.Errorf("unsupported type %s", typ)
	}
}

func elementsFromJSON(value any, typ tftypes.Type, elementType tftypes.Type) (tftypes.Value, error) {
	elements, ok := value.([]any)
	if !ok {
		return tftypes.Value{}, fmt.Errorf("expected a JSON array, got %T", value)
	}
	out := make([]tftypes.Value, len(elements))
	for i, element := range elements {
		var err error
		if out[i], err = fromJSON(element, elementType); err != nil {
			return tftypes.Value{}, err
		}
	}
	return tftypes.NewValue(typ, out), nil
}
