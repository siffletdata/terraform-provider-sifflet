package mapper

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// Custom describes an attribute converted by hand-written functions. Use it for the rare field that the other
// nodes can't describe: a JSON value that's either a string or an object, a reference that the user can write
// in several forms ({id} or {uri}) while the API always returns the same one, and so on.
type Custom struct {
	// Schema is the complete Terraform schema of the attribute.
	Schema schema.Attribute

	// Encode converts a Terraform value to JSON: a string, a bool, a json.Number, a []any or a map[string]any.
	// The value is never null or unknown.
	Encode func(ctx context.Context, value attr.Value) (any, diag.Diagnostics)

	// Decode converts JSON, as returned by [ParseObject], to a Terraform value of the type of Schema.
	// The JSON value is never nil. prior is the value of the attribute in the plan or the prior state
	// (it can be nil, null or unknown): return it to keep what the user wrote.
	Decode func(ctx context.Context, data any, prior attr.Value) (attr.Value, diag.Diagnostics)

	Options []Option
}

var _ Node = Custom{}

func (c Custom) SchemaAttribute() schema.Attribute { return c.Schema }

func (c Custom) placement() placement { return newPlacement(c.Options) }

func (c Custom) encode(ctx context.Context, _ path.Path, value attr.Value) (any, diag.Diagnostics) {
	return c.Encode(ctx, value)
}

func (c Custom) decode(ctx context.Context, _ path.Path, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
	return c.Decode(ctx, data, prior)
}
