package monitor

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
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// monitorModel is the model of the sifflet_monitor resource.
//
// Unlike the models of simpler resources, it isn't converted to and from the DTOs of the generated client:
// most attributes of a monitor are polymorphic (the parameters depend on the monitor kind, thresholds
// and time windows have several kinds...), so all the attributes but the ID are converted with JSON objects
// and the mapper package (see [monitorAttributes], and "Converting between Terraform and the API" in
// CODING.md).
type monitorModel struct {
	ID                   types.String   `tfsdk:"id"`
	Name                 types.String   `tfsdk:"name"`
	Description          types.String   `tfsdk:"description"`
	Severity             types.String   `tfsdk:"severity"`
	Datasets             types.Set      `tfsdk:"datasets"`
	Joins                types.Object   `tfsdk:"joins"`
	Parameters           types.Object   `tfsdk:"parameters"`
	Schedule             types.Object   `tfsdk:"schedule"`
	Muting               types.Object   `tfsdk:"muting"`
	IncidentSettings     types.Object   `tfsdk:"incident_settings"`
	NotificationSettings types.Object   `tfsdk:"notification_settings"`
	Tags                 types.Set      `tfsdk:"tags"`
	BusinessTerms        types.Set      `tfsdk:"business_terms"`
	CustomMetadata       types.Set      `tfsdk:"custom_metadata"`
	Timeouts             timeouts.Value `tfsdk:"timeouts"`
}

var (
	_ model.ModelWithId[uuid.UUID] = monitorModel{}
	_ crud.WithTimeouts            = &monitorModel{}
)

func (m monitorModel) GetTimeouts() timeouts.Value {
	return m.Timeouts
}

func (m *monitorModel) SetTimeouts(t timeouts.Value) {
	m.Timeouts = t
}

func (m monitorModel) ModelId() (uuid.UUID, diag.Diagnostics) {
	id, err := uuid.Parse(m.ID.ValueString())
	if err != nil {
		return uuid.Nil, tfutils.ErrToDiags("Could not parse ID as UUID", err)
	}
	return id, diag.Diagnostics{}
}

// attributes returns pointers to the attributes of the model described by [monitorAttributes], by name.
func (m *monitorModel) attributes() map[string]any {
	return map[string]any{
		"name":                  &m.Name,
		"description":           &m.Description,
		"severity":              &m.Severity,
		"datasets":              &m.Datasets,
		"joins":                 &m.Joins,
		"parameters":            &m.Parameters,
		"schedule":              &m.Schedule,
		"muting":                &m.Muting,
		"incident_settings":     &m.IncidentSettings,
		"notification_settings": &m.NotificationSettings,
		"tags":                  &m.Tags,
		"business_terms":        &m.BusinessTerms,
		"custom_metadata":       &m.CustomMetadata,
	}
}

// value returns the value of an attribute of the model.
func value(pointer any) attr.Value {
	switch p := pointer.(type) {
	case *types.String:
		return *p
	case *types.Set:
		return *p
	case *types.Object:
		return *p
	default:
		panic(fmt.Sprintf("unexpected attribute type %T", pointer))
	}
}

// setValue sets an attribute of the model.
func setValue(pointer any, value attr.Value) diag.Diagnostics {
	ok := false
	switch p := pointer.(type) {
	case *types.String:
		*p, ok = value.(types.String)
	case *types.Set:
		*p, ok = value.(types.Set)
	case *types.Object:
		*p, ok = value.(types.Object)
	}
	if !ok {
		return diag.Diagnostics{diag.NewErrorDiagnostic("Could not decode monitor",
			fmt.Sprintf("Unexpected value of type %T for an attribute of type %T. This is a bug in the provider.", value, pointer))}
	}
	return nil
}

// requestBody returns the JSON body of the requests that create or update the monitor (both have the same
// content).
func (m monitorModel) requestBody(ctx context.Context) ([]byte, diag.Diagnostics) {
	body := map[string]any{}
	var diags diag.Diagnostics
	for name, pointer := range m.attributes() {
		diags.Append(mapper.EncodeField(ctx, name, monitorAttributes[name], value(pointer), body)...)
	}
	if diags.HasError() {
		return nil, diags
	}

	raw, err := json.Marshal(body)
	diags.Append(tfutils.ErrToDiags("Could not encode monitor", err)...)
	return raw, diags
}

// monitorModelFromResponse builds the model of a monitor from the JSON body that the API returns when
// creating, reading or updating a monitor. prior is the plan or the prior state of the monitor.
func monitorModelFromResponse(ctx context.Context, response []byte, prior monitorModel) (monitorModel, diag.Diagnostics) {
	body, err := mapper.ParseObject(response)
	if err != nil {
		return monitorModel{}, tfutils.ErrToDiags("Could not decode monitor", err)
	}

	id, hasId := body["id"].(string)
	if !hasId {
		return monitorModel{}, tfutils.ErrToDiags("Could not decode monitor", fmt.Errorf("the API response has no id"))
	}

	m := monitorModel{ID: types.StringValue(id), Timeouts: prior.Timeouts}
	priorAttributes := prior.attributes()
	var diags diag.Diagnostics
	for name, pointer := range m.attributes() {
		decoded, ds := mapper.DecodeField(ctx, name, monitorAttributes[name], body, value(priorAttributes[name]))
		diags.Append(ds...)
		if ds.HasError() {
			continue
		}
		diags.Append(setValue(pointer, decoded)...)
	}
	if diags.HasError() {
		return monitorModel{}, diags
	}
	return m, diags
}
