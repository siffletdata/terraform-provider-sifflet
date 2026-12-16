package source_v2_metadata_refresh

import (
	"context"
	"time"

	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/crud"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource              = &metadataRefreshResource{}
	_ resource.ResourceWithConfigure = &metadataRefreshResource{}
)

const defaultCreateTimeout = 10 * time.Minute

type metadataRefreshModel struct {
	ID                types.String      `tfsdk:"id"`
	SourceID          types.String      `tfsdk:"source_id"`
	Triggers          types.Map         `tfsdk:"triggers"`
	RefreshedAfter    timetypes.RFC3339 `tfsdk:"refreshed_after"`
	WaitForCompletion types.Bool        `tfsdk:"wait_for_completion"`
	LastRunStatus     types.String      `tfsdk:"last_run_status"`
	LastRunStartedAt  types.String      `tfsdk:"last_run_started_at"`
	Timeouts          timeouts.Value    `tfsdk:"timeouts"`
}

var _ crud.WithTimeouts = &metadataRefreshModel{}

func (m metadataRefreshModel) GetTimeouts() timeouts.Value {
	return m.Timeouts
}

func (m *metadataRefreshModel) SetTimeouts(t timeouts.Value) {
	m.Timeouts = t
}

func (m metadataRefreshModel) sourceUUID() (uuid.UUID, diag.Diagnostics) {
	id, err := uuid.Parse(m.SourceID.ValueString())
	if err != nil {
		return uuid.Nil, tfutils.ErrToDiags("Could not parse source_id as UUID", err)
	}
	return id, nil
}

// refreshedAfter returns the parsed refreshed_after attribute, or nil when it's not set.
func (m metadataRefreshModel) refreshedAfter() (*time.Time, diag.Diagnostics) {
	if m.RefreshedAfter.IsNull() || m.RefreshedAfter.IsUnknown() {
		return nil, nil
	}
	t, diags := m.RefreshedAfter.ValueRFC3339Time()
	if diags.HasError() {
		return nil, diags
	}
	return &t, nil
}

// withLastRun returns a copy of the model holding run as its last run attributes.
func (m metadataRefreshModel) withLastRun(run *lastRun) metadataRefreshModel {
	if run == nil {
		m.LastRunStatus = types.StringNull()
		m.LastRunStartedAt = types.StringNull()
	} else {
		m.LastRunStatus = types.StringValue(run.Status)
		m.LastRunStartedAt = types.StringValue(run.StartedAt.UTC().Format(time.RFC3339))
	}
	return m
}

type metadataRefreshResource struct {
	crud.Resource[metadataRefreshModel]
}

func newMetadataRefreshResource() resource.Resource {
	return &metadataRefreshResource{crud.NewResource(crud.ResourceDefinition[metadataRefreshModel]{
		TypeName:          "source_v2_metadata_refresh",
		Schema:            metadataRefreshResourceSchema,
		CreateInSifflet:   createMetadataRefresh,
		ReadFromSifflet:   readMetadataRefresh,
		UpdateInSifflet:   updateMetadataRefresh,
		DeleteFromSifflet: deleteMetadataRefresh,
		DefaultTimeouts:   crud.Timeouts{Create: defaultCreateTimeout},
	})}
}

func metadataRefreshResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "Ensures that a Sifflet source (sifflet_source_v2) has had a metadata refresh.",
		MarkdownDescription: `Ensures that a Sifflet source (` + "`sifflet_source_v2`" + `) has had a metadata refresh.

A metadata refresh (also called a source run) collects the metadata of the source: assets, schemas, lineage, and so on.

This resource doesn't correspond to an object in Sifflet. A successful creation means the source has had a successful metadata refresh, which either finished after
the resource was created, or (when ` + "`refreshed_after`" + ` is set) started after ` + "`refreshed_after`" + `. Destroying the resource does nothing in Sifflet.

This resource checks that a recent metadata refresh was completed, no matter how it started. This includes scheduled refreshes. It will start a refresh only when needed.

To refresh the metadata of a source periodically, set ` + "`refreshed_after`" + ` to the ` + "`rfc3339`" + ` attribute of a
[` + "`time_rotating`" + `](https://registry.terraform.io/providers/hashicorp/time/latest/docs/resources/rotating) resource (see the example below).

When ` + "`wait_for_completion`" + ` is true, a failed metadata refresh is reported as an error. For the cause of the failure, check the **Source Details** of the source, in **Integrations > Sources** in the Sifflet UI.

~> If Sifflet can't load the list of assets of a source that was never refreshed successfully (for example, because the credentials are invalid), the
metadata refresh never starts, and the resource times out. See the documentation of ` + "`sifflet_source_v2`" + ` for details.`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "A random value, set each time the resource is created or replaced. It doesn't correspond to any object in Sifflet.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"source_id": schema.StringAttribute{
				Description: "ID of the source to refresh.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"refreshed_after": schema.StringAttribute{
				MarkdownDescription: "An RFC 3339 timestamp, typically the `rfc3339` attribute of a `time_rotating` resource. When set, a successful metadata refresh " +
					"of the source that started after this time satisfies the resource, and no new metadata refresh is needed. Changing it checks this again.",
				CustomType: timetypes.RFC3339Type{},
				Optional:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"triggers": schema.MapAttribute{
				Description: "Arbitrary values that refresh the metadata of the source again when they change.",
				ElementType: types.StringType,
				Optional:    true,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.RequiresReplace(),
				},
			},
			"wait_for_completion": schema.BoolAttribute{
				Description: "Whether to wait for the metadata refresh to finish. Defaults to true. " +
					"When false, the resource is created as soon as the metadata refresh has started, and errors during the refresh aren't reported by this resource.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"last_run_status": schema.StringAttribute{
				Description: "Status of the last metadata refresh of the source: RUNNING, SUCCESS or FAILURE. Null if the source has never been refreshed. " +
					"When the resource is created with wait_for_completion set to true, this always reports SUCCESS (resource creation fails on error).",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"last_run_started_at": schema.StringAttribute{
				Description: "When the last metadata refresh of the source started (RFC 3339 timestamp). Null if the source has never been refreshed.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create:            true,
				Read:              true,
				CreateDescription: "How long to wait for the metadata refresh to finish. Defaults to 10m.",
			}),
		},
	}
}

func createMetadataRefresh(ctx context.Context, clients *apiclients.HttpClients, plan metadataRefreshModel) (metadataRefreshModel, diag.Diagnostics) {
	sourceID, diags := plan.sourceUUID()
	if diags.HasError() {
		return metadataRefreshModel{}, diags
	}

	refreshedAfter, ds := plan.refreshedAfter()
	diags.Append(ds...)
	if diags.HasError() {
		return metadataRefreshModel{}, diags
	}

	run, ds := refreshSource(ctx, clients, sourceID, refreshedAfter, plan.WaitForCompletion.ValueBool())
	diags.Append(ds...)
	if diags.HasError() {
		return metadataRefreshModel{}, diags
	}

	newState := plan.withLastRun(run)
	newState.ID = types.StringValue(uuid.New().String())
	return newState, diags
}

func readMetadataRefresh(ctx context.Context, clients *apiclients.HttpClients, state metadataRefreshModel) (metadataRefreshModel, bool, diag.Diagnostics) {
	sourceID, diags := state.sourceUUID()
	if diags.HasError() {
		return metadataRefreshModel{}, true, diags
	}
	run, found, ds := getLastRun(ctx, clients, sourceID)
	diags.Append(ds...)
	if diags.HasError() {
		return metadataRefreshModel{}, true, diags
	}
	if !found {
		// The source was deleted: remove the resource from the state, so that it's planned for re-creation.
		return metadataRefreshModel{}, false, diags
	}
	return state.withLastRun(run), true, diags
}

// updateMetadataRefresh only handles changes to attributes that don't require a new metadata refresh
// (wait_for_completion, timeouts): nothing to do in Sifflet, apart from reading the last run again.
func updateMetadataRefresh(ctx context.Context, clients *apiclients.HttpClients, plan metadataRefreshModel) (metadataRefreshModel, diag.Diagnostics) {
	newState, _, diags := readMetadataRefresh(ctx, clients, plan)
	if diags.HasError() {
		return metadataRefreshModel{}, diags
	}
	return newState, diags
}

func deleteMetadataRefresh(context.Context, *apiclients.HttpClients, metadataRefreshModel) diag.Diagnostics {
	return nil
}
