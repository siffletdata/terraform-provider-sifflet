package mapper

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Union describes a polymorphic object: an object that takes one of several shapes (its variants), told
// apart in the API by a discriminator field.
//
// In Terraform, a union is an object with one optional nested attribute per variant, and exactly one of them
// must be set:
//
//	threshold = { static = { max = 3 } }
//
// In JSON, the fields of the variant that's set are written in a single object, next to the discriminator:
//
//	"threshold": {"kind": "STATIC", "max": 3}
//
// Unions can be nested at any depth, and be the element of a [List]. When several discriminator values
// share the same fields, declare one variant per value, with the same [Object].
type Union struct {
	// Schema holds everything but the nested attributes (Required, Description...).
	// Leave Attributes empty: it's filled from Variants. CustomType isn't supported.
	// The validator checking that exactly one variant is set is added automatically.
	Schema schema.SingleNestedAttribute

	// Discriminator is the name of the JSON field that tells the variants apart, e.g. "kind".
	Discriminator string

	// Variants are the variants of the union, by Terraform attribute name.
	Variants map[string]Variant

	// VariantNameAttribute, if set, adds a computed string attribute with this name to the union, holding
	// the name of the variant that's set (e.g. "source_type"). VariantNameDescription is its description.
	//
	// It's only known after apply, unless the resource sets it in ModifyPlan (see [Union.SelectedVariant]).
	VariantNameAttribute   string
	VariantNameDescription string

	// RequiresReplaceOnVariantChange forces the replacement of the resource when another variant gets set,
	// for APIs that can't change the discriminator of an existing object.
	RequiresReplaceOnVariantChange bool

	Options []Option
}

// Variant is one of the shapes of a [Union].
type Variant struct {
	// Value is the value of the discriminator for this variant, e.g. "STATIC".
	Value string

	// Object holds the fields of the variant. Its options are ignored: the fields are always written in the
	// JSON object of the union.
	Object Object
}

var _ ObjectNode = Union{}

func (u Union) SchemaAttribute() schema.Attribute {
	s := u.Schema
	nested := u.nestedObject()
	s.Attributes = nested.Attributes
	s.Validators = nested.Validators
	s.PlanModifiers = nested.PlanModifiers
	return s
}

func (u Union) nestedObject() schema.NestedAttributeObject {
	attributes := make(map[string]schema.Attribute, len(u.Variants)+1)
	for name, variant := range u.Variants {
		attributes[name] = variant.schemaAttribute()
	}
	if u.VariantNameAttribute != "" {
		variantName := schema.StringAttribute{
			Description: u.VariantNameDescription,
			Computed:    true,
		}
		if u.RequiresReplaceOnVariantChange {
			// As long as the resource isn't replaced, the variant is the same as in the state.
			variantName.PlanModifiers = []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
		}
		attributes[u.VariantNameAttribute] = variantName
	}

	validators := append(slices.Clone(u.Schema.Validators), exactlyOneVariant{variants: sortedNames(u.Variants)})

	planModifiers := slices.Clone(u.Schema.PlanModifiers)
	if u.RequiresReplaceOnVariantChange {
		description := "If another variant gets set, the resource must be replaced."
		planModifiers = append(planModifiers, objectplanmodifier.RequiresReplaceIf(u.variantChanged, description, description))
	}

	return schema.NestedAttributeObject{
		Attributes:    attributes,
		Validators:    validators,
		PlanModifiers: planModifiers,
	}
}

// schemaAttribute returns the schema of the nested attribute of the variant, which is always optional.
func (v Variant) schemaAttribute() schema.SingleNestedAttribute {
	s := v.Object.Schema
	s.Attributes = v.Object.Fields.attributes()
	s.Required = false
	s.Optional = true
	s.Computed = false
	return s
}

func (u Union) placement() placement { return newPlacement(u.Options) }

// SelectedVariant returns the name of the variant that's set in a value of the union. It returns false if the
// value is null or unknown, or if it doesn't have exactly one variant that's set and known.
func (u Union) SelectedVariant(ctx context.Context, value attr.Value) (string, bool) {
	selected := u.setVariants(priorAttributes(ctx, value))
	if len(selected) != 1 {
		return "", false
	}
	return selected[0], true
}

// setVariants returns the names of the variants that are set and known in the attributes of a union value.
func (u Union) setVariants(attributes map[string]attr.Value) []string {
	var set []string
	for _, name := range sortedNames(u.Variants) {
		if value := attributes[name]; value != nil && !value.IsNull() && !value.IsUnknown() {
			set = append(set, name)
		}
	}
	return set
}

func (u Union) variantChanged(ctx context.Context, req planmodifier.ObjectRequest, resp *objectplanmodifier.RequiresReplaceIfFuncResponse) {
	before, okBefore := u.SelectedVariant(ctx, req.StateValue)
	after, okAfter := u.SelectedVariant(ctx, req.PlanValue)
	// If the planned variant isn't known yet, the plan doesn't force a replacement: should the variant end up
	// being different, the API rejects the update.
	resp.RequiresReplace = okBefore && okAfter && before != after
}

func (u Union) encode(ctx context.Context, at path.Path, value attr.Value) (any, diag.Diagnostics) {
	attributes, diags := objectAttributes(ctx, at, value)
	if diags.HasError() {
		return nil, diags
	}

	set := u.setVariants(attributes)
	if len(set) != 1 {
		diags.Append(exactlyOneVariantDiagnostic(at, sortedNames(u.Variants)))
		return nil, diags
	}
	name := set[0]
	variant := u.Variants[name]
	variantPath := at.AtName(name)

	variantAttributes, ds := objectAttributes(ctx, variantPath, attributes[name])
	diags.Append(ds...)
	if diags.HasError() {
		return nil, diags
	}

	out := map[string]any{u.Discriminator: variant.Value}
	diags.Append(encodeFields(ctx, variantPath, variant.Object.Fields, variantAttributes, out)...)
	return out, diags
}

func (u Union) decode(ctx context.Context, at path.Path, data any, prior attr.Value) (attr.Value, diag.Diagnostics) {
	fields, ok := data.(map[string]any)
	if !ok {
		return nil, diag.Diagnostics{unexpectedJSON(at, fmt.Sprintf("expected an object, got %s", describeJSON(data)))}
	}

	discriminator, present := fields[u.Discriminator]
	if !present || discriminator == nil {
		return nullValue(ctx, at, u)
	}
	selected, found := u.variantWithValue(discriminator)
	if !found {
		return nil, diag.Diagnostics{diag.NewAttributeErrorDiagnostic(at, "Unsupported value from the Sifflet API", fmt.Sprintf(
			"The API returned %q = %v, which this version of the provider doesn't support. Supported values: %s.",
			u.Discriminator, discriminator, strings.Join(u.discriminatorValues(), ", "),
		))}
	}

	var diags diag.Diagnostics
	attributes := make(map[string]attr.Value, len(u.Variants)+1)
	for name, variant := range u.Variants {
		variantPath := at.AtName(name)
		variantNode := Object{Schema: variant.schemaAttribute(), Fields: variant.Object.Fields}
		typ, ds := objectType(variantPath, variantNode)
		diags.Append(ds...)
		if ds.HasError() {
			continue
		}
		if name != selected {
			attributes[name] = types.ObjectNull(typ.AttrTypes)
			continue
		}
		priorVariant := priorAttributes(ctx, priorAttributes(ctx, prior)[name])
		variantAttributes, ds := decodeFields(ctx, variantPath, variant.Object.Fields, fields, priorVariant)
		diags.Append(ds...)
		if ds.HasError() {
			continue
		}
		value, ds := types.ObjectValue(typ.AttrTypes, variantAttributes)
		diags.Append(ds...)
		attributes[name] = value
	}
	if diags.HasError() {
		return nil, diags
	}
	if u.VariantNameAttribute != "" {
		attributes[u.VariantNameAttribute] = types.StringValue(selected)
	}

	value, ds := newObject(at, u, attributes)
	diags.Append(ds...)
	return value, diags
}

// variantWithValue returns the name of the variant with this discriminator value.
func (u Union) variantWithValue(discriminator any) (string, bool) {
	for name, variant := range u.Variants {
		if variant.Value == discriminator {
			return name, true
		}
	}
	return "", false
}

func (u Union) discriminatorValues() []string {
	values := make([]string, 0, len(u.Variants))
	for _, variant := range u.Variants {
		values = append(values, variant.Value)
	}
	slices.Sort(values)
	return values
}

// exactlyOneVariant validates that exactly one variant of a union is set in the configuration.
type exactlyOneVariant struct {
	variants []string
}

var _ validator.Object = exactlyOneVariant{}

func (v exactlyOneVariant) Description(context.Context) string {
	return fmt.Sprintf("Exactly one of these attributes must be configured: [%s]", strings.Join(v.variants, ","))
}

func (v exactlyOneVariant) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v exactlyOneVariant) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	attributes := req.ConfigValue.Attributes()
	set := 0
	for _, name := range v.variants {
		value := attributes[name]
		if value == nil || value.IsNull() {
			continue
		}
		if value.IsUnknown() {
			// Can't tell before the value is known.
			return
		}
		set++
	}
	if set != 1 {
		resp.Diagnostics.Append(exactlyOneVariantDiagnostic(req.Path, v.variants))
	}
}

func exactlyOneVariantDiagnostic(at path.Path, variants []string) diag.Diagnostic {
	return diag.NewAttributeErrorDiagnostic(at, "Invalid Attribute Combination",
		fmt.Sprintf("Exactly one of these attributes must be configured: [%s]", strings.Join(variants, ",")))
}
