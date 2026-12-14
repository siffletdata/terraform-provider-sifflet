package crud

import (
	"context"
	"fmt"

	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

var (
	_ datasource.DataSource              = &DataSource[struct{}]{}
	_ datasource.DataSourceWithConfigure = &DataSource[struct{}]{}
)

// DataSourceDefinition holds everything that is specific to a data source. M is the data source model
// (see CODING.md and the model package).
//
// This follows the same ideas as [ResourceDefinition], see there for detailed docs.
type DataSourceDefinition[M any] struct {
	// TypeName is the data source type name without the provider name, e.g. "domain" for sifflet_domain.
	TypeName string

	// Schema returns the data source schema.
	Schema func(ctx context.Context) schema.Schema

	// ReadFromSifflet fetches the data from Sifflet, starting from the configuration, and returns the
	// data source state.
	//
	// It follows the same contract as the functions of [ResourceDefinition]: it receives a context with a
	// timeout and the API clients, reports every failure as an error diagnostic (the state is then left
	// unset), and doesn't read or write the configuration, state or response. On success, it returns the
	// complete state: the configured attributes unchanged, and every computed attribute known.
	ReadFromSifflet func(ctx context.Context, clients *apiclients.HttpClients, config M) (M, diag.Diagnostics)
}

// DataSource implements the framework interface datasource.DataSource from a [DataSourceDefinition].
// Build it with [NewDataSource], and embed it in the data source struct (the Go type that the provider
// registers for the data source).
//
// Read loads the configuration into M, derives a context with the default read timeout from
// [tfutils.DefaultTimeouts], calls ReadFromSifflet and, unless it returns an error, stores its result as the
// state.
type DataSource[M any] struct {
	definition DataSourceDefinition[M]
	clients    *apiclients.HttpClients
}

// NewDataSource returns a [DataSource] for the given definition.
// This follows the same ideas as [Resource], see there for detailed docs.
func NewDataSource[M any](definition DataSourceDefinition[M]) DataSource[M] {
	return DataSource[M]{definition: definition}
}

func (d *DataSource[M]) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.definition.TypeName
}

func (d *DataSource[M]) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = d.definition.Schema(ctx)
}

func (d *DataSource[M]) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	clients, ok := req.ProviderData.(*apiclients.HttpClients)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *HttpClients, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	d.clients = clients
}

func (d *DataSource[M]) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.definition.ReadFromSifflet == nil {
		resp.Diagnostics.Append(notImplemented("Read"))
		return
	}

	ctx, cancel := tfutils.WithDefaultReadTimeout(ctx)
	defer cancel()

	var config M
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	state, diags := d.definition.ReadFromSifflet(ctx, d.clients, config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
