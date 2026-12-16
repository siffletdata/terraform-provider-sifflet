package mapper_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"terraform-provider-sifflet/internal/mapper"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The nodes below describe a made-up monitor, with the kinds of polymorphism of the Sifflet API: a union
// nested in a union, a list of unions, discriminators with different names, renamed and relocated fields.

var threshold = mapper.Union{
	Schema:        schema.SingleNestedAttribute{Optional: true},
	Discriminator: "kind",
	Variants: map[string]mapper.Variant{
		"static": {Value: "STATIC", Object: mapper.Object{Fields: mapper.Fields{
			"max":              mapper.Attr(schema.Float64Attribute{Optional: true}),
			"is_max_inclusive": mapper.Attr(schema.BoolAttribute{Optional: true}),
		}}},
		"dynamic": {Value: "DYNAMIC", Object: mapper.Object{Fields: mapper.Fields{
			"sensitivity": mapper.Attr(schema.Int32Attribute{Optional: true}),
		}}},
	},
}

// Two discriminator values that share the same fields are two variants with the same object.
var comparison = mapper.Object{Fields: mapper.Fields{
	"value": mapper.Attr(schema.StringAttribute{Required: true}),
}}

var conditions = mapper.List{
	Schema: schema.ListNestedAttribute{Optional: true},
	Element: mapper.Union{
		Discriminator: "operator",
		Variants: map[string]mapper.Variant{
			"equals":     {Value: "EQUALS", Object: comparison},
			"not_equals": {Value: "NOT_EQUALS", Object: comparison},
			"is_null":    {Value: "IS_NULL", Object: mapper.Object{}},
		},
	},
}

// timeField is either the string "auto" or an object in JSON, and always a string in Terraform.
var timeField = mapper.Custom{
	Schema: schema.StringAttribute{Optional: true},
	Encode: func(_ context.Context, value attr.Value) (any, diag.Diagnostics) {
		column := must[types.String](value).ValueString()
		if column == "auto" {
			return "auto", nil
		}
		return map[string]any{"column": column}, nil
	},
	Decode: func(_ context.Context, data any, _ attr.Value) (attr.Value, diag.Diagnostics) {
		if object, ok := data.(map[string]any); ok {
			return types.StringValue(must[string](object["column"])), nil
		}
		return types.StringValue(must[string](data)), nil
	},
	Options: []mapper.Option{mapper.JSONName("field")},
}

var parameters = mapper.Union{
	Schema:                         schema.SingleNestedAttribute{Required: true},
	Discriminator:                  "type",
	VariantNameAttribute:           "selected",
	RequiresReplaceOnVariantChange: true,
	Variants: map[string]mapper.Variant{
		"volume": {Value: "VOLUME", Object: mapper.Object{Fields: mapper.Fields{
			"threshold":  threshold,
			"conditions": conditions,
			"time_field": timeField,
			"tags":       mapper.Attr(schema.ListAttribute{ElementType: types.StringType, Optional: true}),
			"owner":      mapper.Attr(schema.StringAttribute{Optional: true}, mapper.SendNull()),
			"created_by": mapper.Attr(schema.StringAttribute{Computed: true}, mapper.ReadOnly()),
			"renamed":    mapper.Attr(schema.StringAttribute{Optional: true}, mapper.JSONName("otherName")),
			"window":     mapper.With(mapper.Attr(schema.Int64Attribute{Optional: true}), mapper.Under("settings")),
			"partition": mapper.Object{
				Schema: schema.SingleNestedAttribute{Optional: true},
				Fields: mapper.Fields{"column_name": mapper.Attr(schema.StringAttribute{Required: true})},
			},
		}}},
		"freshness": {Value: "FRESHNESS", Object: mapper.Object{Fields: mapper.Fields{
			"threshold": threshold,
		}}},
	},
	Options: []mapper.Option{mapper.Inline()},
}

// must asserts the type of a value that the test knows.
func must[T any](value any) T {
	typed, ok := value.(T)
	if !ok {
		panic(fmt.Sprintf("expected %T, got %T", typed, value))
	}
	return typed
}

// null returns the null value of a type.
func null(t *testing.T, typ attr.Type) attr.Value {
	t.Helper()
	value, err := typ.ValueFromTerraform(context.Background(), tftypes.NewValue(typ.TerraformType(context.Background()), nil))
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// object builds a value of an object type. The attributes that aren't given are null.
func object(t *testing.T, typ attr.Type, attributes map[string]attr.Value) types.Object {
	t.Helper()
	attributeTypes := must[types.ObjectType](typ).AttrTypes
	all := make(map[string]attr.Value, len(attributeTypes))
	for name, attributeType := range attributeTypes {
		if value, ok := attributes[name]; ok {
			all[name] = value
		} else {
			all[name] = null(t, attributeType)
		}
	}
	value, diags := types.ObjectValue(attributeTypes, all)
	if diags.HasError() {
		t.Fatalf("invalid object: %v", diags)
	}
	return value
}

// variantOf builds a value of a union with one variant set.
func variantOf(t *testing.T, union mapper.Union, variant string, attributes map[string]attr.Value) types.Object {
	t.Helper()
	unionType := union.SchemaAttribute().GetType()
	variantType := must[types.ObjectType](unionType).AttrTypes[variant]
	return object(t, unionType, map[string]attr.Value{variant: object(t, variantType, attributes)})
}

func parametersType() types.ObjectType {
	return must[types.ObjectType](parameters.SchemaAttribute().GetType())
}

func volumeType() types.ObjectType {
	return must[types.ObjectType](parametersType().AttrTypes["volume"])
}

// fullVolume returns a value of the parameters union that uses every kind of node.
func fullVolume(t *testing.T) types.Object {
	t.Helper()
	volume := volumeType().AttrTypes
	conditionsType := must[types.ListType](volume["conditions"])
	condition := must[mapper.Union](conditions.Element)

	return variantOf(t, parameters, "volume", map[string]attr.Value{
		"threshold": variantOf(t, threshold, "static", map[string]attr.Value{
			"max":              types.Float64Value(1.5),
			"is_max_inclusive": types.BoolValue(true),
		}),
		"conditions": types.ListValueMust(conditionsType.ElemType, []attr.Value{
			variantOf(t, condition, "not_equals", map[string]attr.Value{"value": types.StringValue("a")}),
			variantOf(t, condition, "is_null", nil),
		}),
		"time_field": types.StringValue("created_at"),
		"tags":       types.ListValueMust(types.StringType, []attr.Value{types.StringValue("x"), types.StringValue("y")}),
		"created_by": types.StringUnknown(),
		"renamed":    types.StringValue("r"),
		"window":     types.Int64Value(3600),
		"partition":  object(t, volume["partition"], map[string]attr.Value{"column_name": types.StringValue("day")}),
	})
}

const fullVolumeJSON = `{
	"name": "my monitor",
	"type": "VOLUME",
	"threshold": {"kind": "STATIC", "max": 1.5, "isMaxInclusive": true},
	"conditions": [{"operator": "NOT_EQUALS", "value": "a"}, {"operator": "IS_NULL"}],
	"field": {"column": "created_at"},
	"tags": ["x", "y"],
	"owner": null,
	"otherName": "r",
	"settings": {"window": 3600},
	"partition": {"columnName": "day"}
}`

func encode(t *testing.T, value attr.Value) map[string]any {
	t.Helper()
	body := map[string]any{"name": "my monitor"}
	diags := mapper.EncodeField(context.Background(), "parameters", parameters, value, body)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return body
}

func decode(t *testing.T, body string) (attr.Value, diag.Diagnostics) {
	t.Helper()
	parsed, err := mapper.ParseObject([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return mapper.DecodeField(context.Background(), "parameters", parameters, parsed, nil)
}

func assertJSON(t *testing.T, got any, want string) {
	t.Helper()
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var wantValue any
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	wantJSON, _ := json.Marshal(wantValue)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("unexpected JSON\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
}

func TestEncode(t *testing.T) {
	assertJSON(t, encode(t, fullVolume(t)), fullVolumeJSON)
}

func TestEncodeLeavesOutNullAndUnknownValues(t *testing.T) {
	value := variantOf(t, parameters, "freshness", map[string]attr.Value{
		"threshold": types.ObjectUnknown(must[types.ObjectType](threshold.SchemaAttribute().GetType()).AttrTypes),
	})
	assertJSON(t, encode(t, value), `{"name": "my monitor", "type": "FRESHNESS"}`)

	// The object of an Under option is written even when the attributes under it are null. A SendNull
	// attribute is written as null.
	value = variantOf(t, parameters, "volume", nil)
	assertJSON(t, encode(t, value), `{"name": "my monitor", "type": "VOLUME", "owner": null, "settings": {}}`)
}

func TestEncodeRequiresExactlyOneVariant(t *testing.T) {
	value := object(t, parametersType(), nil)
	diags := mapper.EncodeField(context.Background(), "parameters", parameters, value, map[string]any{})
	if !diags.HasError() || !strings.Contains(diags[0].Detail(), "Exactly one of these attributes must be configured") {
		t.Errorf("expected an error about the missing variant, got %v", diags)
	}
}

func TestDecode(t *testing.T) {
	body := strings.Replace(fullVolumeJSON, `"owner": null,`, `"createdBy": "someone", "ignoredField": {"a": 1},`, 1)
	got, diags := decode(t, body)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	// Same as the encoded value, plus what only the API knows.
	want := fullVolume(t).Attributes()
	volume := must[types.Object](want["volume"]).Attributes()
	volume["created_by"] = types.StringValue("someone")
	want["volume"] = types.ObjectValueMust(volumeType().AttrTypes, volume)
	want["selected"] = types.StringValue("volume")

	if wantValue := types.ObjectValueMust(parametersType().AttrTypes, want); !got.Equal(wantValue) {
		t.Errorf("unexpected value\n got: %s\nwant: %s", got, wantValue)
	}
}

func TestDecodeReadsMissingFieldsAsNull(t *testing.T) {
	got, diags := decode(t, `{"type": "FRESHNESS"}`)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := variantOf(t, parameters, "freshness", nil).Attributes()
	want["selected"] = types.StringValue("freshness")
	if wantValue := types.ObjectValueMust(parametersType().AttrTypes, want); !got.Equal(wantValue) {
		t.Errorf("unexpected value\n got: %s\nwant: %s", got, wantValue)
	}

	// Without discriminator, the union itself is null.
	got, diags = decode(t, `{}`)
	if diags.HasError() || !got.IsNull() {
		t.Errorf("expected a null value, got %s (%v)", got, diags)
	}
}

func TestDecodeErrors(t *testing.T) {
	tests := map[string]struct {
		body       string
		wantPath   path.Path
		wantDetail string
	}{
		"unsupported discriminator value": {
			body:       `{"type": "NEW_KIND"}`,
			wantPath:   path.Root("parameters"),
			wantDetail: `"type" = NEW_KIND, which this version of the provider doesn't support. Supported values: FRESHNESS, VOLUME.`,
		},
		"wrong type in a nested union": {
			body:       `{"type": "VOLUME", "threshold": {"kind": "STATIC", "max": "high"}}`,
			wantPath:   path.Root("parameters").AtName("volume").AtName("threshold").AtName("static").AtName("max"),
			wantDetail: "expected a number, got a string",
		},
		"wrong type in a list": {
			body:       `{"type": "VOLUME", "conditions": [{"operator": "EQUALS", "value": 1}]}`,
			wantPath:   path.Root("parameters").AtName("volume").AtName("conditions").AtListIndex(0).AtName("equals").AtName("value"),
			wantDetail: "expected a string, got a number",
		},
		"number out of range": {
			body:       `{"type": "VOLUME", "threshold": {"kind": "DYNAMIC", "sensitivity": 3000000000}}`,
			wantPath:   path.Root("parameters").AtName("volume").AtName("threshold").AtName("dynamic").AtName("sensitivity"),
			wantDetail: "",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, diags := decode(t, test.body)
			if !diags.HasError() {
				t.Fatal("expected an error")
			}
			withPath, ok := diags[0].(diag.DiagnosticWithPath)
			if !ok || !withPath.Path().Equal(test.wantPath) {
				t.Errorf("unexpected path: %v", diags[0])
			}
			if !strings.Contains(diags[0].Detail(), test.wantDetail) {
				t.Errorf("unexpected detail: %s", diags[0].Detail())
			}
		})
	}
}

func TestCustomDecodeReceivesPriorValue(t *testing.T) {
	// A reference that the user writes as a name, while the API returns an ID: the prior value is kept.
	reference := mapper.Custom{
		Schema: schema.StringAttribute{Optional: true},
		Encode: func(_ context.Context, value attr.Value) (any, diag.Diagnostics) { return value, nil },
		Decode: func(_ context.Context, _ any, prior attr.Value) (attr.Value, diag.Diagnostics) {
			return prior, nil
		},
	}
	list := mapper.List{
		Schema: schema.ListNestedAttribute{Optional: true},
		Element: mapper.Union{Discriminator: "kind", Variants: map[string]mapper.Variant{
			"dataset": {Value: "DATASET", Object: mapper.Object{Fields: mapper.Fields{"reference": reference}}},
		}},
	}
	element := must[mapper.Union](list.Element)
	elementType := element.SchemaAttribute().GetType()
	prior := types.ListValueMust(elementType, []attr.Value{
		variantOf(t, element, "dataset", map[string]attr.Value{"reference": types.StringValue("by-name")}),
	})

	got, diags := mapper.DecodeField(context.Background(), "datasets", list,
		map[string]any{"datasets": []any{map[string]any{"kind": "DATASET", "reference": "0000-id"}}}, prior)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !got.Equal(prior) {
		t.Errorf("expected the prior value, got %s", got)
	}
}

func TestUnionSchema(t *testing.T) {
	attribute := must[schema.SingleNestedAttribute](parameters.SchemaAttribute())

	for _, name := range []string{"volume", "freshness"} {
		if variant := attribute.Attributes[name]; !variant.IsOptional() || variant.IsRequired() {
			t.Errorf("the variant %s should be optional", name)
		}
	}
	if selected := attribute.Attributes["selected"]; !selected.IsComputed() || selected.IsOptional() {
		t.Errorf("the variant name attribute should be computed")
	}
	if len(attribute.Validators) != 1 || len(attribute.PlanModifiers) != 1 {
		t.Errorf("expected one validator and one plan modifier, got %d and %d", len(attribute.Validators), len(attribute.PlanModifiers))
	}
	// Not required to replace: no plan modifier.
	if nested := must[schema.SingleNestedAttribute](threshold.SchemaAttribute()); len(nested.PlanModifiers) != 0 {
		t.Errorf("expected no plan modifier, got %d", len(nested.PlanModifiers))
	}
}

func TestUnionValidator(t *testing.T) {
	thresholdType := must[types.ObjectType](parametersType().AttrTypes["freshness"]).AttrTypes["threshold"]
	validators := must[schema.SingleNestedAttribute](threshold.SchemaAttribute()).Validators
	static := variantOf(t, threshold, "static", nil)
	both := static.Attributes()
	both["dynamic"] = variantOf(t, threshold, "dynamic", nil).Attributes()["dynamic"]
	unknown := static.Attributes()
	unknown["dynamic"] = types.ObjectUnknown(must[types.Object](both["dynamic"]).AttributeTypes(context.Background()))

	tests := map[string]struct {
		value     types.Object
		wantError bool
	}{
		"one variant":     {value: static},
		"no variant":      {value: object(t, thresholdType, nil), wantError: true},
		"two variants":    {value: object(t, thresholdType, both), wantError: true},
		"unknown variant": {value: object(t, thresholdType, unknown)},
		"null union":      {value: types.ObjectNull(static.AttributeTypes(context.Background()))},
		"unknown union":   {value: types.ObjectUnknown(static.AttributeTypes(context.Background()))},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var resp validator.ObjectResponse
			validators[0].ValidateObject(context.Background(), validator.ObjectRequest{Path: path.Root("threshold"), ConfigValue: test.value}, &resp)
			if resp.Diagnostics.HasError() != test.wantError {
				t.Errorf("unexpected diagnostics: %v", resp.Diagnostics)
			}
		})
	}
}

func TestSelectedVariantAndReplacement(t *testing.T) {
	ctx := context.Background()
	volume := variantOf(t, parameters, "volume", nil)
	freshness := variantOf(t, parameters, "freshness", nil)
	unknown := types.ObjectUnknown(parametersType().AttrTypes)

	if name, ok := parameters.SelectedVariant(ctx, volume); !ok || name != "volume" {
		t.Errorf("unexpected selected variant: %q, %v", name, ok)
	}
	if _, ok := parameters.SelectedVariant(ctx, unknown); ok {
		t.Errorf("an unknown value has no selected variant")
	}

	modifier := must[schema.SingleNestedAttribute](parameters.SchemaAttribute()).PlanModifiers[0]
	tests := map[string]struct {
		state, plan types.Object
		want        bool
	}{
		"same variant":    {state: volume, plan: fullVolume(t), want: false},
		"another variant": {state: volume, plan: freshness, want: true},
		"unknown plan":    {state: volume, plan: unknown, want: false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			// The framework only runs RequiresReplaceIf for updates: the request needs a state and a plan.
			raw := tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})
			req := planmodifier.ObjectRequest{StateValue: test.state, PlanValue: test.plan, ConfigValue: test.plan}
			req.State.Raw, req.Plan.Raw = raw, raw
			resp := planmodifier.ObjectResponse{PlanValue: test.plan}
			modifier.PlanModifyObject(ctx, req, &resp)
			if resp.Diagnostics.HasError() || resp.RequiresReplace != test.want {
				t.Errorf("RequiresReplace = %v, want %v (%v)", resp.RequiresReplace, test.want, resp.Diagnostics)
			}
		})
	}
}

func TestSet(t *testing.T) {
	set := mapper.Set{
		Schema:  schema.SetNestedAttribute{Optional: true},
		Element: must[mapper.Union](conditions.Element),
	}
	element := must[mapper.Union](set.Element)
	elementType := element.SchemaAttribute().GetType()
	value := types.SetValueMust(elementType, []attr.Value{
		variantOf(t, element, "equals", map[string]attr.Value{"value": types.StringValue("a")}),
		variantOf(t, element, "is_null", nil),
	})

	body := map[string]any{}
	if diags := mapper.EncodeField(context.Background(), "conditions", set, value, body); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := len(must[[]any](body["conditions"])); got != 2 {
		t.Fatalf("expected 2 encoded elements, got %d", got)
	}

	// The API returns the elements in another order: the set is still equal.
	parsed, err := mapper.ParseObject([]byte(`{"conditions": [{"operator": "IS_NULL"}, {"operator": "EQUALS", "value": "a"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got, diags := mapper.DecodeField(context.Background(), "conditions", set, parsed, nil)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !got.Equal(value) {
		t.Errorf("unexpected set\n got: %s\nwant: %s", got, value)
	}
}
