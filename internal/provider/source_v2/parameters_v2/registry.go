// Package parameters_v2 handles the "parameters" attribute of the sifflet_source_v2 resource, whose schema depends on
// the source type (BigQuery, dbt, Airflow, ...).
//
// The sourceTypes list in this file is the only place that knows the list of source types.
// The rest of the provider manipulates the "parameters" attribute as a [types.Object] through the functions of this
// package ([Schema], [AllTypes], [TypeOf], [CreateBody], [UpdateBody], [FromDto]).
package parameters_v2

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// sourceType is what the registry needs to know about a source type.
type sourceType interface {
	// name is the key of the source type's block in the "parameters" attribute (e.g "bigquery").
	// The type of the source in the API is the same name in uppercase.
	name() string
	// schema is the schema of the source type's block.
	schema() schema.SingleNestedAttribute
	// requestBody returns the body of a request that creates or updates a source with the given parameters.
	// params is the source type's block.
	requestBody(ctx context.Context, params types.Object, sourceName string) (any, diag.Diagnostics)
	// paramsFromDto returns the source type's block for a source returned by the API.
	paramsFromDto(ctx context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (types.Object, diag.Diagnostics)
}

// sourceTypes lists every source type.
var sourceTypes = []sourceType{
	legacySourceType{func() SourceParameters { return &AirflowParametersModel{} }},
	legacySourceType{func() SourceParameters { return &AthenaParametersModel{} }},
	legacySourceType{func() SourceParameters { return &BigQueryParametersModel{} }},
	legacySourceType{func() SourceParameters { return &DatabricksParametersModel{} }},
	legacySourceType{func() SourceParameters { return &DbtParametersModel{} }},
	legacySourceType{func() SourceParameters { return &DbtCloudParametersModel{} }},
	legacySourceType{func() SourceParameters { return &FivetranParametersModel{} }},
	legacySourceType{func() SourceParameters { return &LookerParametersModel{} }},
	legacySourceType{func() SourceParameters { return &MssqlParametersModel{} }},
	legacySourceType{func() SourceParameters { return &MysqlParametersModel{} }},
	legacySourceType{func() SourceParameters { return &OracleParametersModel{} }},
	legacySourceType{func() SourceParameters { return &PostgresqlParametersModel{} }},
	legacySourceType{func() SourceParameters { return &PowerBiParametersModel{} }},
	legacySourceType{func() SourceParameters { return &QuickSightParametersModel{} }},
	legacySourceType{func() SourceParameters { return &RedshiftParametersModel{} }},
	legacySourceType{func() SourceParameters { return &SnowflakeParametersModel{} }},
	legacySourceType{func() SourceParameters { return &SynapseParametersModel{} }},
	legacySourceType{func() SourceParameters { return &TableauParametersModel{} }},
}

// registry indexes sourceTypes by name.
var registry = indexByName(sourceTypes)

func indexByName(sourceTypes []sourceType) map[string]sourceType {
	registry := make(map[string]sourceType, len(sourceTypes))
	for _, t := range sourceTypes {
		if _, ok := registry[t.name()]; ok {
			panic(fmt.Sprintf("source type %s is listed twice", t.name()))
		}
		registry[t.name()] = t
	}
	return registry
}

// AllTypes returns the names of all source types, sorted.
func AllTypes() []string {
	return slices.Sorted(maps.Keys(registry))
}

// Schema returns the schema of the "parameters" attribute.
func Schema() schema.SingleNestedAttribute {
	attributes := map[string]schema.Attribute{
		"source_type": schema.StringAttribute{
			Description: "Source type (e.g bigquery, dbt, ...). This attribute is automatically set depending on which connection parameters are set.",
			Computed:    true,
			PlanModifiers: []planmodifier.String{
				// The parent "parameters" attribute has a plan modifier that ensures that the source will be recreated
				// if the source type changes. Thus, if the source type doesn't change, we can keep the existing state value,
				// and if it does, the whole resource will be recreated anyway.
				stringplanmodifier.UseStateForUnknown(),
			},
		},
	}
	for name, t := range registry {
		// A resource-level validator ensures that only one type of parameters is provided.
		attributes[name] = t.schema()
	}

	return schema.SingleNestedAttribute{
		Description: "Connection parameters. Provide only one nested block depending on the source type.",
		Required:    true,
		Attributes:  attributes,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.RequiresReplaceIf(
				func(ctx context.Context, req planmodifier.ObjectRequest, resp *objectplanmodifier.RequiresReplaceIfFuncResponse) {
					// If the source type changes, the resource must be replaced (the API will reject a type change).
					previousType, previousOk := TypeOf(req.StateValue)
					nextType, nextOk := TypeOf(req.PlanValue)
					if !previousOk || !nextOk {
						resp.Diagnostics.Append(undeterminedTypeDiag())
						return
					}
					resp.RequiresReplace = previousType != nextType
				},
				"If the source type changes, the resource must be replaced.",
				"If the source type changes, the resource must be replaced.",
			),
		},
	}
}

// TypeOf returns the type of the source whose block is set in params, a value of the "parameters" attribute.
// ok is false when no block is set, or when the block is unknown.
func TypeOf(params types.Object) (sourceType string, ok bool) {
	attributes := params.Attributes()
	for _, name := range AllTypes() {
		block, present := attributes[name]
		if !present || block.IsNull() {
			continue
		}
		return name, !block.IsUnknown()
	}
	return "", false
}

// CreateBody returns the body of the request that creates a source with the given name and parameters.
func CreateBody(ctx context.Context, params types.Object, sourceName string) (sifflet.PublicCreateSourceV2JSONBody, diag.Diagnostics) {
	var body sifflet.PublicCreateSourceV2JSONBody
	content, diags := requestBody(ctx, params, sourceName)
	if diags.HasError() {
		return body, diags
	}
	if err := body.FromAny(content); err != nil {
		return body, tfutils.ErrToDiags("Cannot create source", err)
	}
	return body, diags
}

// UpdateBody returns the body of the request that updates a source with the given name and parameters.
func UpdateBody(ctx context.Context, params types.Object, sourceName string) (sifflet.PublicEditSourceV2JSONBody, diag.Diagnostics) {
	var body sifflet.PublicEditSourceV2JSONBody
	content, diags := requestBody(ctx, params, sourceName)
	if diags.HasError() {
		return body, diags
	}
	if err := body.FromAny(content); err != nil {
		return body, tfutils.ErrToDiags("Cannot update source", err)
	}
	return body, diags
}

func requestBody(ctx context.Context, params types.Object, sourceName string) (any, diag.Diagnostics) {
	name, ok := TypeOf(params)
	if !ok {
		return nil, diag.Diagnostics{undeterminedTypeDiag()}
	}
	block, ok := params.Attributes()[name].(types.Object)
	if !ok {
		return nil, diag.Diagnostics{diag.NewErrorDiagnostic("Invalid source parameters", fmt.Sprintf("parameters.%s is not an object, this is a bug in the provider", name))}
	}
	return registry[name].requestBody(ctx, block, sourceName)
}

// FromDto returns the value of the "parameters" attribute for a source returned by the API.
func FromDto(ctx context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (types.Object, diag.Diagnostics) {
	source, err := dto.GetSourceDto()
	if err != nil {
		return types.Object{}, tfutils.ErrToDiags("Unable to read source", err)
	}
	name := strings.ToLower(source.GetType())
	t, ok := registry[name]
	if !ok {
		return types.Object{}, tfutils.ErrToDiags("Unsupported source type", fmt.Errorf("unknown source type %s", name))
	}

	block, diags := t.paramsFromDto(ctx, dto)
	if diags.HasError() {
		return types.Object{}, diags
	}

	values := map[string]attr.Value{"source_type": types.StringValue(name)}
	for otherName, other := range registry {
		values[otherName] = types.ObjectNull(attributeTypes(other.schema()))
	}
	values[name] = block
	params, ds := types.ObjectValue(attributeTypes(Schema()), values)
	diags.Append(ds...)
	return params, diags
}

func attributeTypes(s schema.SingleNestedAttribute) map[string]attr.Type {
	out := make(map[string]attr.Type, len(s.Attributes))
	for name, a := range s.Attributes {
		out[name] = a.GetType()
	}
	return out
}

func undeterminedTypeDiag() diag.Diagnostic {
	return diag.NewErrorDiagnostic("Could not determine source parameters", "Could not determine source parameters from the provided configuration (the parameters don't match any known type), this is a bug in the provider")
}
