package crud

import (
	"context"
	"testing"
	"time"

	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func dataSourceSchema(context.Context) schema.Schema {
	return schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Required: true},
			"name": schema.StringAttribute{Computed: true},
		},
	}
}

func dataSourceConfig(t *testing.T, ctx context.Context, s schema.Schema, m plainModel) tfsdk.Config {
	t.Helper()
	state := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	requireNoError(t, state.Set(ctx, m))
	return tfsdk.Config{Schema: s, Raw: state.Raw}
}

func TestDataSourceMetadataAndConfigure(t *testing.T) {
	ctx := context.Background()
	d := NewDataSource(DataSourceDefinition[plainModel]{TypeName: "thing", Schema: dataSourceSchema})

	metadata := &datasource.MetadataResponse{}
	d.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "sifflet"}, metadata)
	if metadata.TypeName != "sifflet_thing" {
		t.Errorf("unexpected type name %q", metadata.TypeName)
	}

	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	if _, ok := schemaResp.Schema.Attributes["name"]; !ok {
		t.Errorf("unexpected schema %v", schemaResp.Schema)
	}

	configure := &datasource.ConfigureResponse{}
	d.Configure(ctx, datasource.ConfigureRequest{}, configure)
	requireNoError(t, configure.Diagnostics)

	configure = &datasource.ConfigureResponse{}
	d.Configure(ctx, datasource.ConfigureRequest{ProviderData: "unexpected"}, configure)
	requireError(t, configure.Diagnostics, "Unexpected Data Source Configure Type")

	clients := &apiclients.HttpClients{}
	configure = &datasource.ConfigureResponse{}
	d.Configure(ctx, datasource.ConfigureRequest{ProviderData: clients}, configure)
	requireNoError(t, configure.Diagnostics)
	if d.clients != clients {
		t.Error("expected the configured clients")
	}
}

func TestDataSourceRead(t *testing.T) {
	ctx := context.Background()
	s := dataSourceSchema(ctx)
	config := plainModel{ID: types.StringValue("id"), Name: types.StringNull()}

	t.Run("stores the result, using the default read timeout", func(t *testing.T) {
		var gotTimeout time.Duration
		d := NewDataSource(DataSourceDefinition[plainModel]{ReadFromSifflet: func(ctx context.Context, _ *apiclients.HttpClients, c plainModel) (plainModel, diag.Diagnostics) {
			if c != config {
				t.Errorf("unexpected config %v", c)
			}
			gotTimeout = remaining(t, ctx)
			c.Name = types.StringValue("name")
			return c, nil
		}})

		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
		d.Read(ctx, datasource.ReadRequest{Config: dataSourceConfig(t, ctx, s, config)}, resp)
		requireNoError(t, resp.Diagnostics)
		requireTimeoutAround(t, gotTimeout, tfutils.DefaultTimeouts.Read)

		var got plainModel
		requireNoError(t, resp.State.Get(ctx, &got))
		if got.ID.ValueString() != "id" || got.Name.ValueString() != "name" {
			t.Errorf("unexpected state %v", got)
		}
	})

	t.Run("leaves the state untouched on error", func(t *testing.T) {
		d := NewDataSource(DataSourceDefinition[plainModel]{ReadFromSifflet: func(_ context.Context, _ *apiclients.HttpClients, c plainModel) (plainModel, diag.Diagnostics) {
			return c, diag.Diagnostics{diag.NewErrorDiagnostic("boom", "")}
		}})

		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
		d.Read(ctx, datasource.ReadRequest{Config: dataSourceConfig(t, ctx, s, config)}, resp)
		requireError(t, resp.Diagnostics, "boom")
		if !resp.State.Raw.IsNull() {
			t.Errorf("expected the state to stay null, got %v", resp.State.Raw)
		}
	})
}
