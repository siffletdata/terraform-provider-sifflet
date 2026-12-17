package crud

import (
	"context"
	"testing"
	"time"

	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// plainModel has no timeouts attribute: the base uses the default timeouts.
type plainModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

// timeoutsModel has a timeouts attribute and implements WithTimeouts.
type timeoutsModel struct {
	ID       types.String   `tfsdk:"id"`
	Name     types.String   `tfsdk:"name"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (m timeoutsModel) GetTimeouts() timeouts.Value   { return m.Timeouts }
func (m *timeoutsModel) SetTimeouts(t timeouts.Value) { m.Timeouts = t }

var _ WithTimeouts = &timeoutsModel{}

func plainSchema(context.Context) schema.Schema {
	return schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true},
			"name": schema.StringAttribute{Required: true},
		},
	}
}

func timeoutsSchema(ctx context.Context) schema.Schema {
	s := plainSchema(ctx)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{Create: true, Read: true, Update: true, Delete: true})
	return s
}

// timeoutsValue returns a timeouts value where every operation has the given timeout ("" for null).
func timeoutsValue(t *testing.T, timeout string) timeouts.Value {
	t.Helper()
	attrTypes := map[string]attr.Type{
		"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType,
	}
	value := types.StringNull()
	if timeout != "" {
		value = types.StringValue(timeout)
	}
	obj, diags := types.ObjectValue(attrTypes, map[string]attr.Value{
		"create": value, "read": value, "update": value, "delete": value,
	})
	requireNoError(t, diags)
	return timeouts.Value{Object: obj}
}

func emptyState(ctx context.Context, s schema.Schema) tfsdk.State {
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
}

// stateOf returns a state holding m.
func stateOf(t *testing.T, ctx context.Context, s schema.Schema, m any) tfsdk.State {
	t.Helper()
	state := emptyState(ctx, s)
	requireNoError(t, state.Set(ctx, m))
	return state
}

func planOf(t *testing.T, ctx context.Context, s schema.Schema, m any) tfsdk.Plan {
	t.Helper()
	return tfsdk.Plan{Schema: s, Raw: stateOf(t, ctx, s, m).Raw}
}

func requireNoError(t *testing.T, diags diag.Diagnostics) {
	t.Helper()
	if diags.HasError() {
		t.Fatalf("unexpected error diagnostics: %v", diags)
	}
}

func requireError(t *testing.T, diags diag.Diagnostics, summary string) {
	t.Helper()
	for _, d := range diags.Errors() {
		if d.Summary() == summary {
			return
		}
	}
	t.Fatalf("expected an error diagnostic %q, got: %v", summary, diags)
}

// remaining returns how long until the context deadline. It fails the test if ctx has no deadline.
func remaining(t *testing.T, ctx context.Context) time.Duration {
	t.Helper()
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("expected the context to have a deadline")
	}
	return time.Until(deadline)
}

func requireTimeoutAround(t *testing.T, got time.Duration, want time.Duration) {
	t.Helper()
	if got > want || got < want-10*time.Second {
		t.Fatalf("expected a timeout of about %s, got %s", want, got)
	}
}

func TestMetadataSchemaAndConfigure(t *testing.T) {
	ctx := context.Background()
	r := NewResource(ResourceDefinition[plainModel]{TypeName: "thing", Schema: plainSchema})

	metadata := &resource.MetadataResponse{}
	r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "sifflet"}, metadata)
	if metadata.TypeName != "sifflet_thing" {
		t.Errorf("unexpected type name %q", metadata.TypeName)
	}

	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)
	if _, ok := schemaResp.Schema.Attributes["name"]; !ok {
		t.Errorf("unexpected schema %v", schemaResp.Schema)
	}

	// Configure is called without provider data before the provider is configured.
	configure := &resource.ConfigureResponse{}
	r.Configure(ctx, resource.ConfigureRequest{}, configure)
	requireNoError(t, configure.Diagnostics)
	if r.Clients() != nil {
		t.Error("expected no clients")
	}

	configure = &resource.ConfigureResponse{}
	r.Configure(ctx, resource.ConfigureRequest{ProviderData: "unexpected"}, configure)
	requireError(t, configure.Diagnostics, "Unexpected Resource Configure Type")

	clients := &apiclients.HttpClients{}
	configure = &resource.ConfigureResponse{}
	r.Configure(ctx, resource.ConfigureRequest{ProviderData: clients}, configure)
	requireNoError(t, configure.Diagnostics)
	if r.Clients() != clients {
		t.Error("expected the configured clients")
	}
}

func TestCreate(t *testing.T) {
	ctx := context.Background()
	clients := &apiclients.HttpClients{}

	t.Run("stores the result with the plan timeouts, using the create timeout", func(t *testing.T) {
		s := timeoutsSchema(ctx)
		plan := timeoutsModel{ID: types.StringUnknown(), Name: types.StringValue("a"), Timeouts: timeoutsValue(t, "5m")}

		var gotTimeout time.Duration
		r := NewResource(ResourceDefinition[timeoutsModel]{CreateInSifflet: func(ctx context.Context, c *apiclients.HttpClients, p timeoutsModel) (timeoutsModel, diag.Diagnostics) {
			if c != clients {
				t.Error("expected the configured clients")
			}
			if p.Name.ValueString() != "a" {
				t.Errorf("unexpected plan %v", p)
			}
			gotTimeout = remaining(t, ctx)
			// The returned model has no timeouts: the base copies them from the plan.
			return timeoutsModel{ID: types.StringValue("new-id"), Name: p.Name}, nil
		}})
		r.clients = clients

		resp := &resource.CreateResponse{State: emptyState(ctx, s)}
		r.Create(ctx, resource.CreateRequest{Plan: planOf(t, ctx, s, plan)}, resp)
		requireNoError(t, resp.Diagnostics)
		requireTimeoutAround(t, gotTimeout, 5*time.Minute)

		var got timeoutsModel
		requireNoError(t, resp.State.Get(ctx, &got))
		if got.ID.ValueString() != "new-id" || got.Name.ValueString() != "a" || !got.Timeouts.Equal(plan.Timeouts) {
			t.Errorf("unexpected state %v", got)
		}
	})

	t.Run("uses the default timeout when the model has no timeouts", func(t *testing.T) {
		s := plainSchema(ctx)
		var gotTimeout time.Duration
		r := NewResource(ResourceDefinition[plainModel]{CreateInSifflet: func(ctx context.Context, _ *apiclients.HttpClients, p plainModel) (plainModel, diag.Diagnostics) {
			gotTimeout = remaining(t, ctx)
			return plainModel{ID: types.StringValue("new-id"), Name: p.Name}, nil
		}})

		resp := &resource.CreateResponse{State: emptyState(ctx, s)}
		r.Create(ctx, resource.CreateRequest{Plan: planOf(t, ctx, s, plainModel{ID: types.StringUnknown(), Name: types.StringValue("a")})}, resp)
		requireNoError(t, resp.Diagnostics)
		requireTimeoutAround(t, gotTimeout, tfutils.DefaultTimeouts.Create)
	})

	t.Run("uses the default timeout when the timeouts attribute is null", func(t *testing.T) {
		s := timeoutsSchema(ctx)
		plan := timeoutsModel{ID: types.StringUnknown(), Name: types.StringValue("a"), Timeouts: timeoutsValue(t, "")}
		var gotTimeout time.Duration
		r := NewResource(ResourceDefinition[timeoutsModel]{CreateInSifflet: func(ctx context.Context, _ *apiclients.HttpClients, p timeoutsModel) (timeoutsModel, diag.Diagnostics) {
			gotTimeout = remaining(t, ctx)
			return timeoutsModel{ID: types.StringValue("new-id"), Name: p.Name}, nil
		}})

		resp := &resource.CreateResponse{State: emptyState(ctx, s)}
		r.Create(ctx, resource.CreateRequest{Plan: planOf(t, ctx, s, plan)}, resp)
		requireNoError(t, resp.Diagnostics)
		requireTimeoutAround(t, gotTimeout, tfutils.DefaultTimeouts.Create)
	})

	t.Run("uses the default create timeout of the definition when the timeouts attribute is null", func(t *testing.T) {
		s := timeoutsSchema(ctx)
		plan := timeoutsModel{ID: types.StringUnknown(), Name: types.StringValue("a"), Timeouts: timeoutsValue(t, "")}
		var gotTimeout time.Duration
		r := NewResource(ResourceDefinition[timeoutsModel]{
			DefaultTimeouts: Timeouts{Create: 2 * time.Hour},
			CreateInSifflet: func(ctx context.Context, _ *apiclients.HttpClients, p timeoutsModel) (timeoutsModel, diag.Diagnostics) {
				gotTimeout = remaining(t, ctx)
				return timeoutsModel{ID: types.StringValue("new-id"), Name: p.Name}, nil
			},
		})

		resp := &resource.CreateResponse{State: emptyState(ctx, s)}
		r.Create(ctx, resource.CreateRequest{Plan: planOf(t, ctx, s, plan)}, resp)
		requireNoError(t, resp.Diagnostics)
		requireTimeoutAround(t, gotTimeout, 2*time.Hour)
	})

	t.Run("leaves the state untouched on error", func(t *testing.T) {
		s := plainSchema(ctx)
		r := NewResource(ResourceDefinition[plainModel]{CreateInSifflet: func(context.Context, *apiclients.HttpClients, plainModel) (plainModel, diag.Diagnostics) {
			return plainModel{ID: types.StringValue("new-id")}, diag.Diagnostics{diag.NewErrorDiagnostic("boom", "")}
		}})

		resp := &resource.CreateResponse{State: emptyState(ctx, s)}
		r.Create(ctx, resource.CreateRequest{Plan: planOf(t, ctx, s, plainModel{ID: types.StringUnknown(), Name: types.StringValue("a")})}, resp)
		requireError(t, resp.Diagnostics, "boom")
		if !resp.State.Raw.IsNull() {
			t.Errorf("expected the state to stay null, got %v", resp.State.Raw)
		}
	})

	t.Run("reports a missing operation", func(t *testing.T) {
		s := plainSchema(ctx)
		r := NewResource(ResourceDefinition[plainModel]{})
		resp := &resource.CreateResponse{State: emptyState(ctx, s)}
		r.Create(ctx, resource.CreateRequest{Plan: planOf(t, ctx, s, plainModel{ID: types.StringUnknown(), Name: types.StringValue("a")})}, resp)
		requireError(t, resp.Diagnostics, "Operation not implemented")
	})
}

func TestRead(t *testing.T) {
	ctx := context.Background()

	t.Run("stores the result with the prior state timeouts, using the read timeout", func(t *testing.T) {
		s := timeoutsSchema(ctx)
		prior := timeoutsModel{ID: types.StringValue("id"), Name: types.StringValue("old"), Timeouts: timeoutsValue(t, "7m")}

		var gotTimeout time.Duration
		r := NewResource(ResourceDefinition[timeoutsModel]{ReadFromSifflet: func(ctx context.Context, _ *apiclients.HttpClients, st timeoutsModel) (timeoutsModel, bool, diag.Diagnostics) {
			if st.ID.ValueString() != "id" {
				t.Errorf("unexpected state %v", st)
			}
			gotTimeout = remaining(t, ctx)
			return timeoutsModel{ID: st.ID, Name: types.StringValue("new")}, true, nil
		}})

		resp := &resource.ReadResponse{State: stateOf(t, ctx, s, prior)}
		r.Read(ctx, resource.ReadRequest{State: stateOf(t, ctx, s, prior)}, resp)
		requireNoError(t, resp.Diagnostics)
		requireTimeoutAround(t, gotTimeout, 7*time.Minute)

		var got timeoutsModel
		requireNoError(t, resp.State.Get(ctx, &got))
		if got.Name.ValueString() != "new" || !got.Timeouts.Equal(prior.Timeouts) {
			t.Errorf("unexpected state %v", got)
		}
	})

	t.Run("removes the resource when not found", func(t *testing.T) {
		s := plainSchema(ctx)
		prior := plainModel{ID: types.StringValue("id"), Name: types.StringValue("old")}
		r := NewResource(ResourceDefinition[plainModel]{ReadFromSifflet: func(context.Context, *apiclients.HttpClients, plainModel) (plainModel, bool, diag.Diagnostics) {
			return plainModel{}, false, nil
		}})

		resp := &resource.ReadResponse{State: stateOf(t, ctx, s, prior)}
		r.Read(ctx, resource.ReadRequest{State: stateOf(t, ctx, s, prior)}, resp)
		requireNoError(t, resp.Diagnostics)
		if !resp.State.Raw.IsNull() {
			t.Errorf("expected the resource to be removed, got %v", resp.State.Raw)
		}
	})

	t.Run("keeps the prior state on error", func(t *testing.T) {
		s := plainSchema(ctx)
		prior := plainModel{ID: types.StringValue("id"), Name: types.StringValue("old")}
		r := NewResource(ResourceDefinition[plainModel]{ReadFromSifflet: func(context.Context, *apiclients.HttpClients, plainModel) (plainModel, bool, diag.Diagnostics) {
			return plainModel{}, false, diag.Diagnostics{diag.NewErrorDiagnostic("boom", "")}
		}})

		resp := &resource.ReadResponse{State: stateOf(t, ctx, s, prior)}
		r.Read(ctx, resource.ReadRequest{State: stateOf(t, ctx, s, prior)}, resp)
		requireError(t, resp.Diagnostics, "boom")
		var got plainModel
		requireNoError(t, resp.State.Get(ctx, &got))
		if got != prior {
			t.Errorf("expected the prior state, got %v", got)
		}
	})
}

func TestUpdate(t *testing.T) {
	ctx := context.Background()
	s := timeoutsSchema(ctx)
	plan := timeoutsModel{ID: types.StringValue("id"), Name: types.StringValue("new"), Timeouts: timeoutsValue(t, "3m")}

	var gotTimeout time.Duration
	r := NewResource(ResourceDefinition[timeoutsModel]{UpdateInSifflet: func(ctx context.Context, _ *apiclients.HttpClients, p timeoutsModel) (timeoutsModel, diag.Diagnostics) {
		gotTimeout = remaining(t, ctx)
		return timeoutsModel{ID: p.ID, Name: p.Name}, nil
	}})

	resp := &resource.UpdateResponse{State: emptyState(ctx, s)}
	r.Update(ctx, resource.UpdateRequest{Plan: planOf(t, ctx, s, plan)}, resp)
	requireNoError(t, resp.Diagnostics)
	requireTimeoutAround(t, gotTimeout, 3*time.Minute)

	var got timeoutsModel
	requireNoError(t, resp.State.Get(ctx, &got))
	if got.Name.ValueString() != "new" || !got.Timeouts.Equal(plan.Timeouts) {
		t.Errorf("unexpected state %v", got)
	}
}

func TestUpdateDefaultTimeoutOfTheDefinition(t *testing.T) {
	ctx := context.Background()
	s := timeoutsSchema(ctx)
	plan := timeoutsModel{ID: types.StringValue("id"), Name: types.StringValue("new"), Timeouts: timeoutsValue(t, "")}

	var gotTimeout time.Duration
	r := NewResource(ResourceDefinition[timeoutsModel]{
		DefaultTimeouts: Timeouts{Update: 7 * time.Minute},
		UpdateInSifflet: func(ctx context.Context, _ *apiclients.HttpClients, p timeoutsModel) (timeoutsModel, diag.Diagnostics) {
			gotTimeout = remaining(t, ctx)
			return timeoutsModel{ID: p.ID, Name: p.Name}, nil
		},
	})

	resp := &resource.UpdateResponse{State: emptyState(ctx, s)}
	r.Update(ctx, resource.UpdateRequest{Plan: planOf(t, ctx, s, plan)}, resp)
	requireNoError(t, resp.Diagnostics)
	requireTimeoutAround(t, gotTimeout, 7*time.Minute)
}

func TestDelete(t *testing.T) {
	ctx := context.Background()
	s := timeoutsSchema(ctx)
	prior := timeoutsModel{ID: types.StringValue("id"), Name: types.StringValue("a"), Timeouts: timeoutsValue(t, "2m")}

	var gotTimeout time.Duration
	var gotID string
	r := NewResource(ResourceDefinition[timeoutsModel]{DeleteFromSifflet: func(ctx context.Context, _ *apiclients.HttpClients, st timeoutsModel) diag.Diagnostics {
		gotTimeout = remaining(t, ctx)
		gotID = st.ID.ValueString()
		return diag.Diagnostics{diag.NewErrorDiagnostic("boom", "")}
	}})

	resp := &resource.DeleteResponse{State: stateOf(t, ctx, s, prior)}
	r.Delete(ctx, resource.DeleteRequest{State: stateOf(t, ctx, s, prior)}, resp)
	requireError(t, resp.Diagnostics, "boom")
	requireTimeoutAround(t, gotTimeout, 2*time.Minute)
	if gotID != "id" {
		t.Errorf("unexpected ID %q", gotID)
	}
}

func TestImportState(t *testing.T) {
	ctx := context.Background()
	s := plainSchema(ctx)

	for _, tc := range []struct {
		attribute string
		want      path.Path
	}{
		{attribute: "", want: path.Root("id")},
		{attribute: "name", want: path.Root("name")},
	} {
		r := NewResource(ResourceDefinition[plainModel]{ImportIDAttribute: tc.attribute})
		resp := &resource.ImportStateResponse{State: emptyState(ctx, s)}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "imported"}, resp)
		requireNoError(t, resp.Diagnostics)

		var got types.String
		requireNoError(t, resp.State.GetAttribute(ctx, tc.want, &got))
		if got.ValueString() != "imported" {
			t.Errorf("expected the ID in %s, got %v", tc.want, got)
		}
	}
}
