package parameters_v2

import (
	"context"
	"maps"
	"strings"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// SourceType defines a source type. P is the Go model of the source type's block in the "parameters" attribute.
//
// Embed [WithCredentials] and [WithSchedule] in P to add the credentials and schedule attributes that most source
// types share: the registry adds them to the schema and to the request body.
type SourceType[P any] struct {
	// Name is the key of the source type's block in the "parameters" attribute (e.g "bigquery").
	// The type of the source in the API is the same name in uppercase.
	Name string
	// InfoKey is the key of the type-specific settings in the API requests and responses (e.g "bigQueryInformation").
	InfoKey string
	// Attributes are the type-specific attributes of the source type's block. The attributes of the embedded
	// [WithCredentials] and [WithSchedule] are added automatically, unless Attributes overrides them.
	Attributes map[string]schema.Attribute
	// ToInfo returns the type-specific settings sent to the API (e.g a sifflet.BigQueryInformation).
	ToInfo func(ctx context.Context, params P) (any, diag.Diagnostics)
	// FromDto returns the parameters of a source returned by the API, or nil if the source isn't of this type.
	FromDto func(ctx context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (*P, diag.Diagnostics)
}

// WithCredentials adds the "credentials" attribute to a source type, when embedded in its parameters model.
type WithCredentials struct {
	Credentials types.String `tfsdk:"credentials"`
}

func (w WithCredentials) credentials() types.String { return w.Credentials }

// WithSchedule adds the "schedule" attribute to a source type, when embedded in its parameters model.
type WithSchedule struct {
	Schedule types.String `tfsdk:"schedule"`
}

func (w WithSchedule) schedule() types.String { return w.Schedule }

type hasCredentials interface{ credentials() types.String }
type hasSchedule interface{ schedule() types.String }

var credentialsAttribute = schema.StringAttribute{
	Description: "Name of the credentials used to connect to the source.",
	Required:    true,
}

var scheduleAttribute = schema.StringAttribute{
	Description: "Schedule for the source. Must be a valid cron expression. If empty, the source will only be refreshed when manually triggered.",
	Optional:    true,
}

func (t SourceType[P]) name() string {
	return t.Name
}

func (t SourceType[P]) schema() schema.SingleNestedAttribute {
	attributes := make(map[string]schema.Attribute, len(t.Attributes)+2)
	maps.Copy(attributes, t.Attributes)
	var params P
	if _, ok := any(params).(hasCredentials); ok {
		if _, overridden := attributes["credentials"]; !overridden {
			attributes["credentials"] = credentialsAttribute
		}
	}
	if _, ok := any(params).(hasSchedule); ok {
		attributes["schedule"] = scheduleAttribute
	}
	return schema.SingleNestedAttribute{
		Optional:   true,
		Attributes: attributes,
	}
}

func (t SourceType[P]) requestBody(ctx context.Context, block types.Object, sourceName string) (any, diag.Diagnostics) {
	var params P
	diags := block.As(ctx, &params, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, diags
	}
	info, ds := t.ToInfo(ctx, params)
	diags.Append(ds...)
	if diags.HasError() {
		return nil, diags
	}

	body := map[string]any{
		"name":    sourceName,
		"type":    strings.ToUpper(t.Name),
		t.InfoKey: info,
	}
	// Optional values are sent as null rather than omitted: the API keeps the current value of omitted fields.
	if p, ok := any(params).(hasCredentials); ok {
		body["credentials"] = p.credentials().ValueStringPointer()
	}
	if p, ok := any(params).(hasSchedule); ok {
		body["schedule"] = p.schedule().ValueStringPointer()
	}
	return body, diags
}

func (t SourceType[P]) paramsFromDto(ctx context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (types.Object, diag.Diagnostics) {
	params, diags := t.FromDto(ctx, dto)
	if diags.HasError() {
		return types.Object{}, diags
	}
	if params == nil {
		diags.AddError("Cannot read source", "The source was interpreted as a "+t.Name+" source but doesn't contain "+t.Name+" parameters, this is a bug in the provider")
		return types.Object{}, diags
	}
	block, ds := types.ObjectValueFrom(ctx, attributeTypes(t.schema()), params)
	diags.Append(ds...)
	return block, diags
}
