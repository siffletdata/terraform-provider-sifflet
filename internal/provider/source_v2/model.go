package source_v2

import (
	"context"
	"encoding/json"
	"fmt"

	"terraform-provider-sifflet/internal/crud"
	"terraform-provider-sifflet/internal/mapper"
	"terraform-provider-sifflet/internal/model"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// sourceV2Model is the model of the sifflet_source_v2 resource.
//
// Unlike the models of simpler resources, it isn't converted to and from the DTOs of the generated client:
// the API representation of a source depends on its type (polymorphism), so the conversion is done with JSON objects and the
// mapper package (see parameters.go, and "Converting between Terraform and the API" in CODING.md).
type sourceV2Model struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	// Parameters is described by the [parameters] union.
	Parameters types.Object `tfsdk:"parameters"`
	// TestConnection only exists in Terraform: the API doesn't store it.
	TestConnection types.Bool     `tfsdk:"test_connection"`
	Timeouts       timeouts.Value `tfsdk:"timeouts"`
}

var (
	_ model.ModelWithId[uuid.UUID] = sourceV2Model{}
	_ crud.WithTimeouts            = &sourceV2Model{}
)

func (m sourceV2Model) GetTimeouts() timeouts.Value {
	return m.Timeouts
}

func (m *sourceV2Model) SetTimeouts(t timeouts.Value) {
	m.Timeouts = t
}

func (m sourceV2Model) ModelId() (uuid.UUID, diag.Diagnostics) {
	id, err := uuid.Parse(m.ID.ValueString())
	if err != nil {
		return uuid.Nil, tfutils.ErrToDiags("Could not parse ID as UUID", err)
	}
	return id, diag.Diagnostics{}
}

// requestBody returns the JSON body of the requests that create or update the source (both have the same
// content).
func (m sourceV2Model) requestBody(ctx context.Context) ([]byte, diag.Diagnostics) {
	body := map[string]any{
		"name": m.Name.ValueString(),
	}
	// Adds the "type" of the source and the parameters of this type.
	diags := mapper.EncodeField(ctx, "parameters", parameters, m.Parameters, body)
	if diags.HasError() {
		return nil, diags
	}

	raw, err := json.Marshal(body)
	diags.Append(tfutils.ErrToDiags("Could not encode source", err)...)
	return raw, diags
}

// sourceV2ModelFromResponse builds the model of a source from the JSON body that the API returns when
// creating, reading or updating a source. prior is the plan or the prior state of the source.
func sourceV2ModelFromResponse(ctx context.Context, response []byte, prior sourceV2Model) (sourceV2Model, diag.Diagnostics) {
	body, err := mapper.ParseObject(response)
	if err != nil {
		return sourceV2Model{}, tfutils.ErrToDiags("Could not decode source", err)
	}

	id, hasId := body["id"].(string)
	name, hasName := body["name"].(string)
	if !hasId || !hasName {
		return sourceV2Model{}, tfutils.ErrToDiags("Could not decode source", fmt.Errorf("the API response has no id or no name"))
	}

	parametersValue, diags := mapper.DecodeField(ctx, "parameters", parameters, body, prior.Parameters)
	if diags.HasError() {
		return sourceV2Model{}, diags
	}
	parametersObject, ok := parametersValue.(types.Object)
	if !ok {
		diags.AddError("Could not decode source", fmt.Sprintf("Expected an object for parameters, got %T. This is a bug in the provider.", parametersValue))
		return sourceV2Model{}, diags
	}

	// test_connection isn't returned by the API: keep the planned or prior value (false after an import).
	testConnection := prior.TestConnection
	if testConnection.IsNull() || testConnection.IsUnknown() {
		testConnection = types.BoolValue(false)
	}

	return sourceV2Model{
		ID:             types.StringValue(id),
		Name:           types.StringValue(name),
		Parameters:     parametersObject,
		TestConnection: testConnection,
	}, diags
}
